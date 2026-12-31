package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// resolveRoot는 링크를 푼 프로젝트 루트를 돌려준다. git은 링크를 푼 작업 폴더에서 저장소를 찾는다.
func resolveRoot(root string) string {
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		return resolved
	}
	return root
}

func inRepository(root string) bool {
	for dir := root; ; dir = filepath.Dir(dir) {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return true
		}
		if dir == filepath.Dir(dir) {
			return false
		}
	}
}

func withLookupLimit(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeoutCause(ctx, lookupLimit, fmt.Errorf("시간 초과: %g분 안에 끝나지 않았다", lookupLimit.Minutes()))
}

// projectFiles는 agy가 볼 파일을 root 기준 `/` 경로로 돌려준다.
func projectFiles(ctx context.Context, root string) ([]string, error) {
	ctx, cancel := withLookupLimit(ctx)
	defer cancel()
	root = resolveRoot(root)
	var files []string
	if inRepository(root) {
		out, err := runGit(ctx, root, "ls-files", "--cached", "--others", "--exclude-standard", "-z")
		if err != nil {
			return nil, err
		}
		for name := range strings.SplitSeq(out, "\x00") {
			// git은 지워진 파일과 submodule 폴더도 내놓는다.
			if info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name))); err == nil && !info.IsDir() {
				files = append(files, name)
			}
		}
	}
	// 홈 폴더를 `*`로 무시하며 관리하는 저장소 아래의 프로젝트에서는 git이 아무 파일도 내놓지 않는다.
	if len(files) == 0 {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return context.Cause(ctx)
			}
			if err != nil || entry.IsDir() {
				return err
			}
			rel, err := filepath.Rel(root, path)
			files = append(files, filepath.ToSlash(rel))
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	slices.Sort(files)
	return files, nil
}

// gitPaths는 작업 폴더의 최상위, git 폴더, 공용 git 폴더의 절대 경로를 돌려준다. git 저장소가 아니면 비어 있다.
func gitPaths(ctx context.Context, root string) ([]string, error) {
	if !inRepository(root) {
		return nil, nil
	}
	ctx, cancel := withLookupLimit(ctx)
	defer cancel()
	out, err := runGit(ctx, root, "rev-parse", "--path-format=absolute", "--show-toplevel", "--absolute-git-dir", "--git-common-dir")
	if err != nil {
		return nil, err
	}
	paths := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(paths) != 3 {
		return nil, fmt.Errorf("git rev-parse의 출력이 세 줄이 아니다: %q", out)
	}
	return paths, nil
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

func runGit(ctx context.Context, dir string, args ...string) (string, error) {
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
	if err != nil && ctx.Err() != nil {
		return "", context.Cause(ctx)
	}
	if err != nil {
		return "", errors.New(withStderr(fmt.Sprintf("git %s가 실패했다: %v", args[0], err), "git", stderr))
	}
	return stdout, nil
}
