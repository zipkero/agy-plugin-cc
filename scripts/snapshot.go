package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// project는 스냅샷을 만들 프로젝트다.
type project struct {
	root string
	// inGit은 git이 무시하지 않는 파일만 볼지다. 검토 중 .git이나 .gitignore가 바뀌어도
	// 전후 스냅샷이 같은 규칙을 쓰도록 한 번만 정한다.
	inGit bool
	// repository는 root나 그 위에 .git이 있는지다.
	repository bool
}

// snapshot은 프로젝트 루트 기준 `/` 경로마다 그 파일의 상태를 담는다.
type snapshot map[string]fileState

type fileState struct {
	kind    fs.FileMode
	link    string
	hash    [sha256.Size]byte
	hashed  bool
	size    int64
	modTime time.Time
}

func openProject(ctx context.Context, root string) project {
	// git은 링크를 푼 작업 폴더에서 저장소를 찾는다.
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	for dir := root; ; dir = filepath.Dir(dir) {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return project{root: root, inGit: !gitListsNothing(ctx, root), repository: true}
		}
		if dir == filepath.Dir(dir) {
			return project{root: root}
		}
	}
}

// gitListsNothing은 git이 비교할 파일을 하나도 내지 않는지다. 홈 폴더를 `*`로 무시하며 관리하는 저장소
// 아래의 프로젝트가 그렇고, 이때 git의 목록만 보면 바뀐 파일을 놓친다.
func gitListsNothing(ctx context.Context, root string) bool {
	files, err := listGitFiles(ctx, root)
	// 실패를 빈 목록으로 보지 않아야, 스냅샷을 만들 때 같은 실패가 이유와 함께 드러난다.
	return err == nil && files == ""
}

// gitPaths는 작업 폴더의 최상위, git 폴더, 공용 git 폴더의 절대 경로를 돌려준다. git 저장소가 아니면 비어 있다.
func (p project) gitPaths(ctx context.Context) ([]string, error) {
	if !p.repository {
		return nil, nil
	}
	out, err := runGit(ctx, p.root, "rev-parse", "--path-format=absolute", "--show-toplevel", "--absolute-git-dir", "--git-common-dir")
	if err != nil {
		return nil, err
	}
	paths := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(paths) != 3 {
		return nil, fmt.Errorf("git rev-parse의 출력이 세 줄이 아니다: %q", out)
	}
	return paths, nil
}

func (p project) snapshot(ctx context.Context) (snapshot, error) {
	s := scanner{root: p.root, files: snapshot{}, realDirs: map[string]bool{".": true}}
	var err error
	if p.inGit {
		err = s.addRepository(ctx, ".")
	} else {
		err = s.addTree(".")
	}
	if err != nil {
		return nil, err
	}
	return s.files, nil
}

// withinSnapshotLimit은 take가 제한 안에 끝나지 않으면 기다리기를 그만둔다.
// 운영체제에서 멈춘 파일 읽기는 취소할 수 없어, 그때 take의 goroutine은 래퍼가 끝날 때까지 남는다.
func withinSnapshotLimit(ctx context.Context, take func(context.Context) (snapshot, error)) (snapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, snapshotLimit)
	defer cancel()
	type outcome struct {
		files snapshot
		err   error
	}
	taken := make(chan outcome, 1)
	go func() {
		files, err := take(ctx)
		taken <- outcome{files, err}
	}()
	select {
	case got := <-taken:
		// ctx가 끝나 git이 종료된 스냅샷은 오류 없이 끝나도 내용이 틀린 경우가 있다.
		if ctx.Err() == nil {
			return got.files, got.err
		}
	case <-ctx.Done():
		// 실행 중인 git이 끝난 것을 확인한다. ctx가 끝났으므로 새로 실행되지는 않는다.
		gitRunning.Lock()
		defer gitRunning.Unlock()
	}
	return nil, fmt.Errorf("시간 초과: %g분 안에 끝나지 않았다", snapshotLimit.Minutes())
}

// scanner의 메서드는 프로젝트 루트 기준 `/` 경로를 받고, 루트는 "."이다.
type scanner struct {
	root     string
	files    snapshot
	realDirs map[string]bool
}

func (s *scanner) abs(rel string) string {
	return filepath.Join(s.root, filepath.FromSlash(rel))
}

// addTree는 dir 아래의 파일을 모두 더한다.
func (s *scanner) addTree(dir string) error {
	entries, err := os.ReadDir(s.abs(dir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		rel := path.Join(dir, entry.Name())
		if entry.IsDir() {
			err = s.addTree(rel)
		} else {
			err = s.addFile(rel)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// addRepository는 git 저장소 안의 폴더인 dir에서 git이 무시하지 않는 파일을 더한다.
func (s *scanner) addRepository(ctx context.Context, dir string) error {
	out, err := listGitFiles(ctx, s.abs(dir))
	if err != nil {
		return err
	}
	for name := range strings.SplitSeq(out, "\x00") {
		if name == "" {
			continue
		}
		rel := path.Join(dir, name)
		if rel == dir {
			// 초기화하지 않은 submodule 안에서는 git이 작업 폴더 자신만 내놓는다.
			return s.addTree(dir)
		}
		// 추적하던 폴더가 링크로 바뀌면 git은 여전히 그 안의 파일을 내놓는다.
		real, err := s.isRealDir(path.Dir(rel))
		if err != nil {
			return err
		}
		if !real {
			continue
		}
		info, err := os.Lstat(s.abs(rel))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			return err
		case info.IsDir():
			err = s.addNested(ctx, rel)
		default:
			err = s.addFile(rel)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// addNested는 git이 파일 대신 내놓은 폴더를 더한다. 자체 저장소가 아니면 초기화하지 않은 submodule이다.
func (s *scanner) addNested(ctx context.Context, dir string) error {
	prefix, err := runGit(ctx, s.abs(dir), "rev-parse", "--show-prefix")
	if err == nil && strings.TrimRight(prefix, "\r\n") == "" {
		return s.addRepository(ctx, dir)
	}
	return s.addTree(dir)
}

// isRealDir은 dir이 링크를 거치지 않고 닿는 폴더인지 본다. 링크를 만나면 그 링크를 비교 대상에 더한다.
func (s *scanner) isRealDir(dir string) (bool, error) {
	if real, ok := s.realDirs[dir]; ok {
		return real, nil
	}
	real, err := s.isRealDir(path.Dir(dir))
	if err != nil {
		return false, err
	}
	if real {
		info, err := os.Lstat(s.abs(dir))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, err
		}
		real = err == nil && info.IsDir()
		if err == nil && !real && !info.Mode().IsRegular() {
			if err := s.addFile(dir); err != nil {
				return false, err
			}
		}
	}
	s.realDirs[dir] = real
	return real, nil
}

func (s *scanner) addFile(rel string) error {
	full := s.abs(rel)
	info, err := os.Lstat(full)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	state := fileState{kind: info.Mode().Type(), size: info.Size(), modTime: info.ModTime()}
	if info.Mode().IsRegular() {
		state.hash, err = hashFile(full)
		state.hashed = err == nil
	} else if target, err := os.Readlink(full); err == nil {
		// Windows junction은 symbolic link로 표시되지 않지만 Readlink로 읽힌다.
		state.link = target
	}
	s.files[rel] = state
	return nil
}

// openFile은 돌아오지 않는 파일 읽기를 테스트가 흉내 낼 수 있게 변수로 둔다.
var openFile = os.Open

func hashFile(name string) (sum [sha256.Size]byte, err error) {
	f, err := openFile(name)
	if err != nil {
		return sum, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return sum, err
	}
	h.Sum(sum[:0])
	return sum, nil
}

func (a fileState) same(b fileState) bool {
	if a.kind != b.kind || a.link != b.link {
		return false
	}
	if !a.kind.IsRegular() {
		return true
	}
	if a.hashed && b.hashed {
		return a.hash == b.hash
	}
	return a.size == b.size && a.modTime.Equal(b.modTime)
}

// paths는 스냅샷의 경로를 순서대로 돌려준다.
func (s snapshot) paths() []string {
	return slices.Sorted(maps.Keys(s))
}

const (
	changeAdded    = "추가"
	changeDeleted  = "삭제"
	changeModified = "변경"
)

type change struct{ kind, path string }

// changesBetween은 바뀐 파일을 추가, 삭제, 변경 순서로 돌려준다.
func changesBetween(before, after snapshot) []change {
	var added, deleted, modified []change
	for name, now := range after {
		if was, ok := before[name]; !ok {
			added = append(added, change{changeAdded, name})
		} else if !was.same(now) {
			modified = append(modified, change{changeModified, name})
		}
	}
	for name := range before {
		if _, ok := after[name]; !ok {
			deleted = append(deleted, change{changeDeleted, name})
		}
	}
	for _, group := range [][]change{added, deleted, modified} {
		slices.SortFunc(group, func(a, b change) int { return cmp.Compare(a.path, b.path) })
	}
	return slices.Concat(added, deleted, modified)
}

// quotedPath는 줄 단위로 적으면 뜻이 바뀌는 경로만 Go 문자열 표기로 바꾼다.
func quotedPath(name string) string {
	if !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl) ||
		strings.TrimSpace(name) != name || strings.HasPrefix(name, `"`) {
		return strconv.Quote(name)
	}
	return name
}

// repositoryEnv는 git이 작업 폴더가 아닌 다른 저장소를 보게 하는 환경 변수다. git hook에서 물려받는 경우가 있다.
var repositoryEnv = []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_PREFIX"}

// quietGitEnv는 읽기만 하는 git 명령이 프로젝트에 파일을 쓰지 않게 한다.
var quietGitEnv = []string{
	// trace2.*Target 설정은 기록을 파일로 남기고, -c로는 꺼지지 않는다.
	"GIT_TRACE2=0", "GIT_TRACE2_EVENT=0", "GIT_TRACE2_PERF=0",
	// partial clone에서 받지 않은 .gitignore를 읽으려고 원격에서 받아 .git에 저장하는 것을 막는다.
	"GIT_NO_LAZY_FETCH=1",
}

// listGitFiles는 dir 아래에서 git이 무시하지 않는 파일을 NUL로 끝나는 이름으로 돌려준다.
func listGitFiles(ctx context.Context, dir string) (string, error) {
	return runGit(ctx, dir, "ls-files", "--cached", "--others", "--exclude-standard", "-z")
}

// gitRunning은 git을 실행하는 동안 잠긴다.
var gitRunning sync.Mutex

func runGit(ctx context.Context, dir string, args ...string) (string, error) {
	gitRunning.Lock()
	defer gitRunning.Unlock()
	// core.fsmonitor가 켜져 있으면 git이 hook을 실행하거나, .git에 파일을 쓰는 감시 daemon을 띄워 남긴다.
	cmd := exec.Command("git", append([]string{"-c", "core.fsmonitor=false"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(slices.DeleteFunc(cmd.Environ(), func(kv string) bool {
		key, _, _ := strings.Cut(kv, "=")
		key = strings.ToUpper(key)
		return slices.Contains(repositoryEnv, key) || strings.HasPrefix(key, "GIT_TRACE")
	}), quietGitEnv...)
	stdout, stderr, err := runCommand(ctx, cmd)
	if errors.Is(err, exec.ErrNotFound) {
		return "", fmt.Errorf("git을 찾을 수 없다: %w", err)
	}
	if err != nil {
		return "", errors.New(withStderr(fmt.Sprintf("git %s가 실패했다: %v", args[0], err), "git", stderr))
	}
	return stdout, nil
}
