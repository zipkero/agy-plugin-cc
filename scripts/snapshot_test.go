package main

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

type object = map[string]any

func writes(path, content string) object {
	return object{"op": "write", "path": path, "content": content}
}

func removes(path string) object {
	return object{"op": "remove", "path": path}
}

func links(path, target string) object {
	return object{"op": "link", "path": path, "target": filepath.FromSlash(target)}
}

// changing은 response를 내기 전에 프로젝트 파일을 바꾸는 가짜 agy의 응답이다.
func changing(response object, changes ...object) string {
	full := object{"changes": changes}
	maps.Copy(full, response)
	return encode(full)
}

var passing = object{"structured_output": object{"verdict": "PASS", "findings": []any{}, "questions": []any{}, "reason": ""}}

const changedReason = "VERDICT: BLOCKED\n\n이유:\n- 검토하는 동안 프로젝트 파일이 바뀌었다\n"

func changedOutput(changes ...string) string {
	return changedReason + "\n바뀐 파일:\n- " + strings.Join(changes, "\n- ") + "\n"
}

// useGit은 래퍼가 git을 찾을 수 있게 하고, dir을 저장소로 만든다.
func (e *env) useGit(dir string) {
	e.t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		e.t.Fatal(err)
	}
	e.path = fakeAgyDir + string(os.PathListSeparator) + filepath.Dir(git)
	runTestGit(e.t, dir, "init", "-q")
}

func runTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %q: %v\n%s", args, err, out)
	}
	return string(out)
}

func newNested(t *testing.T, dir string) {
	t.Helper()
	write(t, filepath.Join(dir, "a.txt"), "a")
	write(t, filepath.Join(dir, ".gitignore"), "*.log\n")
	runTestGit(t, dir, "init", "-q")
	runTestGit(t, dir, "add", ".")
	runTestGit(t, dir, "commit", "-q", "-m", "init")
}

func (e *env) passOutput() string {
	return passOutput(filepath.Join(e.feature, "design.md"), filepath.Join(e.feature, "spec.md"))
}

func TestBlocksOnChangedFiles(t *testing.T) {
	// want가 비면 agy의 PASS가 그대로 나와야 한다.
	type testCase struct {
		name    string
		setup   func(t *testing.T, e *env)
		changes []object
		want    []string
	}
	inGit := func(setup func(t *testing.T, e *env)) func(t *testing.T, e *env) {
		return func(t *testing.T, e *env) {
			e.useGit(e.project)
			if setup != nil {
				setup(t, e)
			}
		}
	}
	projectFile := func(name, content string) func(t *testing.T, e *env) {
		return func(t *testing.T, e *env) { write(t, filepath.Join(e.project, name), content) }
	}
	tracked := inGit(func(t *testing.T, e *env) {
		write(t, filepath.Join(e.project, ".gitignore"), "*.log\n")
		write(t, filepath.Join(e.project, "src", "a.txt"), "a")
		write(t, filepath.Join(e.project, "src", "b.txt"), "b")
		runTestGit(t, e.project, "add", ".")
		write(t, filepath.Join(e.project, "new.txt"), "new")
		write(t, filepath.Join(e.project, "old.log"), "old")
	})
	nested := func(register bool) func(t *testing.T, e *env) {
		return inGit(func(t *testing.T, e *env) {
			write(t, filepath.Join(e.project, ".gitignore"), "*.tmp\n")
			newNested(t, filepath.Join(e.project, "nested"))
			if register {
				runTestGit(t, e.project, "add", "nested")
			}
		})
	}
	nestedChanges := []object{writes("nested/a.txt", "b"), writes("nested/x.tmp", "x"), writes("nested/x.log", "x")}
	nestedWant := []string{"추가: nested/x.tmp", "변경: nested/a.txt"}
	unreadable := func(t *testing.T, e *env) {
		name := filepath.Join(e.project, "secret")
		write(t, name, "old")
		denyRead(t, name)
		if f, err := os.Open(name); err == nil {
			f.Close()
			t.Fatal("읽기를 막은 파일이 읽혀 확인할 수 없다")
		}
	}
	sameTime := writes("a.txt", "new")
	sameTime["keep_mod_time"] = true
	longerSecret := writes("secret", "longer")
	longerSecret["keep_mod_time"] = true

	cases := []testCase{
		{"추가, 삭제, 변경", func(t *testing.T, e *env) {
			for _, name := range []string{"a", "b", "c", "d"} {
				projectFile("src/"+name, name)(t, e)
			}
		}, []object{writes("z", ""), writes("src/new/f", ""), removes("src/a"), removes("src/c"), writes("src/b", "x"), writes("src/d", "x")},
			[]string{"추가: src/new/f", "추가: z", "삭제: src/a", "삭제: src/c", "변경: src/b", "변경: src/d"}},
		{"바뀐 파일 없음", projectFile("a.txt", "a"), nil, nil},
		{"같은 내용으로 다시 씀", projectFile("a.txt", "a"), []object{writes("a.txt", "a")}, nil},
		{"git 저장소가 아닐 때 .gitignore에 맞는 파일", projectFile(".gitignore", "*.log\n"),
			[]object{writes("a.log", "a")}, []string{"추가: a.log"}},
		{"git 저장소가 아니다가 .git이 생김", nil,
			[]object{writes(".git/config", "a")}, []string{"추가: .git/config"}},
		{"크기와 수정 시각이 같음", projectFile("a.txt", "old"), []object{sameTime}, []string{"변경: a.txt"}},
		{"읽을 수 없는 파일이 그대로임", unreadable, nil, nil},
		{"읽을 수 없는 파일의 수정 시각만 바뀜", unreadable, []object{writes("secret", "new")}, []string{"변경: secret"}},
		{"읽을 수 없는 파일의 크기만 바뀜", unreadable, []object{longerSecret}, []string{"변경: secret"}},

		{"git: 추적하는 파일과 새 파일", tracked,
			[]object{writes("src/a.txt", "x"), removes("src/b.txt"), writes("new.txt", "x"), writes("more.txt", "x")},
			[]string{"추가: more.txt", "삭제: src/b.txt", "변경: new.txt", "변경: src/a.txt"}},
		{"git: 새 파일 삭제", tracked, []object{removes("new.txt")}, []string{"삭제: new.txt"}},
		{"git: 무시하는 파일", tracked, []object{writes("old.log", "x"), writes("src/new.log", "x")}, nil},
		{"git: 추적하는 폴더가 파일로 바뀜", tracked, []object{removes("src"), writes("src", "x")},
			[]string{"추가: src", "삭제: src/a.txt", "삭제: src/b.txt"}},
		{"git: 저장소의 하위 폴더인 프로젝트 루트", func(t *testing.T, e *env) {
			outer := filepath.Dir(e.project)
			write(t, filepath.Join(outer, ".gitignore"), "*.log\n")
			e.useGit(outer)
		}, []object{writes("a.log", "x"), writes("a.txt", "x")}, []string{"추가: a.txt"}},
		{"git: 추적하지 않는 안쪽 저장소", nested(false), nestedChanges, nestedWant},
		{"git: 초기화한 submodule", nested(true), nestedChanges, nestedWant},
		{"git: 초기화하지 않은 submodule", inGit(func(t *testing.T, e *env) {
			write(t, filepath.Join(e.project, ".gitignore"), "*.log\n")
			write(t, filepath.Join(e.project, "sub", "a.txt"), "a")
			runTestGit(t, e.project, "update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("1", 40)+",sub")
		}), []object{writes("sub/a.txt", "b"), writes("sub/deep/x.log", "x")}, []string{"추가: sub/deep/x.log", "변경: sub/a.txt"}},
		{"git: 프로젝트 루트가 초기화하지 않은 submodule", func(t *testing.T, e *env) {
			outer := filepath.Dir(e.project)
			e.useGit(outer)
			runTestGit(t, outer, "update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("1", 40)+","+filepath.Base(e.project))
		}, []object{writes("a.txt", "x")}, []string{"추가: a.txt"}},
	}

	if runtime.GOOS == "windows" {
		t.Log("Windows에는 폴더 안에 만드는 FIFO가 없어 종류만 바뀌는 경우를 건너뛴다")
	} else {
		// 반대 방향은 크기와 수정 시각도 달라져, 종류를 비교하지 않아도 찾는다.
		cases = append(cases, testCase{"FIFO가 일반 파일로 바뀜", func(t *testing.T, e *env) {
			if out, err := exec.Command("mkfifo", filepath.Join(e.project, "pipe")).CombinedOutput(); err != nil {
				t.Fatalf("mkfifo: %v\n%s", err, out)
			}
		}, []object{removes("pipe"), writes("pipe", "")}, []string{"변경: pipe"}})
	}

	names := []string{"한글 이름.txt", " 앞 공백.txt"}
	displayed := []string{"한글 이름.txt", `" 앞 공백.txt"`}
	if runtime.GOOS != "windows" {
		// Windows는 파일 이름에 줄바꿈을 허용하지 않는다.
		names = append(names, "줄\n바꿈.txt")
		displayed = append(displayed, `"줄\n바꿈.txt"`)
	}
	for i, name := range names {
		for kind, setup := range map[string]func(t *testing.T, e *env){
			"": projectFile(name, "a"), "git: ": inGit(projectFile(name, "a")),
		} {
			cases = append(cases, testCase{fmt.Sprintf("%s이름이 %q", kind, name), setup,
				[]object{writes(name, "b")}, []string{"변경: " + displayed[i]}})
		}
	}

	// 가리키는 폴더는 프로젝트 밖에 둬서, 링크를 따라가야만 그 안의 변경이 보이게 한다.
	linked := func(t *testing.T, e *env) {
		for _, name := range []string{"out", "other"} {
			write(t, filepath.Join(filepath.Dir(e.project), name, "a.txt"), "a")
		}
		if err := os.Symlink(filepath.FromSlash("../out"), filepath.Join(e.project, "link")); err != nil {
			t.Fatal(err)
		}
	}
	replaced := inGit(func(t *testing.T, e *env) {
		write(t, filepath.Join(e.project, "link", "a.txt"), "a")
		runTestGit(t, e.project, "add", ".")
		if err := os.RemoveAll(filepath.Join(e.project, "link")); err != nil {
			t.Fatal(err)
		}
		linked(t, e)
	})
	for kind, setup := range map[string]func(t *testing.T, e *env){
		"": linked, "git: ": inGit(linked), "git: 추적하던 폴더가 ": replaced,
	} {
		cases = append(cases,
			testCase{kind + "링크: 가리키는 폴더 안이 바뀜", setup, []object{writes("../out/a.txt", "b"), writes("../out/b.txt", "b")}, nil},
			testCase{kind + "링크: 가리키는 경로가 바뀜", setup, []object{links("link", "../other")}, []string{"변경: link"}},
		)
	}

	if runtime.GOOS == "windows" {
		junction := func(t *testing.T, e *env) {
			target := filepath.Join(filepath.Dir(e.project), "out")
			write(t, filepath.Join(target, "a.txt"), "a")
			if out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(e.project, "junction"), target).CombinedOutput(); err != nil {
				t.Fatalf("mklink: %v\n%s", err, out)
			}
		}
		for kind, setup := range map[string]func(t *testing.T, e *env){"": junction, "git: ": inGit(junction)} {
			cases = append(cases,
				testCase{kind + "junction: 가리키는 폴더 안이 바뀜", setup, []object{writes("../out/a.txt", "b"), writes("../out/b.txt", "b")}, nil},
				testCase{kind + "junction: 지워짐", setup, []object{removes("junction")}, []string{"삭제: junction"}},
			)
		}
	} else {
		t.Log("junction은 Windows에만 있어 건너뛴다")
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, changing(passing, tc.changes...))
			if tc.setup != nil {
				tc.setup(t, e)
			}
			want := e.passOutput()
			if len(tc.want) > 0 {
				want = changedOutput(tc.want...)
			}
			checkOutput(t, e.runChangingProject("design", e.project, "f1"), want)
			e.onlyCall()
		})
	}
}

func TestChangedFilesThroughLinkedRoot(t *testing.T) {
	e := newEnv(t, changing(passing, writes("a.log", "x"), writes("a.txt", "x")))
	write(t, filepath.Join(e.project, ".gitignore"), "*.log\n")
	e.useGit(filepath.Dir(e.project))
	// 링크의 상위 폴더에는 .git이 없다.
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(e.project, link); err != nil {
		t.Fatal(err)
	}
	checkOutput(t, e.runChangingProject("design", link, "f1"), changedOutput("추가: a.txt"))
}

func TestIgnoresInheritedGitDir(t *testing.T) {
	e := newEnv(t, changing(passing, writes("a.log", "x"), writes("a.txt", "x")))
	write(t, filepath.Join(e.project, ".gitignore"), "*.log\n")
	e.useGit(e.project)
	t.Setenv("GIT_DIR", filepath.Join(e.temp, "none"))
	checkOutput(t, e.runChangingProject("design", e.project, "f1"), changedOutput("추가: a.txt"))
}

func TestGitDoesNotWriteToProject(t *testing.T) {
	for name, setup := range map[string]func(t *testing.T, e *env){
		// 감시 daemon은 OS와 git에 따라 없으므로, 같은 설정이 실행하는 hook으로 본다.
		"core.fsmonitor": func(t *testing.T, e *env) {
			hook := filepath.Join(filepath.Dir(e.project), "hook")
			if err := os.WriteFile(hook, []byte("#!/bin/sh\necho x >> .git/hooked\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			runTestGit(t, e.project, "config", "core.fsmonitor", filepath.ToSlash(hook))
		},
		"trace2 설정": func(t *testing.T, e *env) {
			runTestGit(t, e.project, "config", "--file", filepath.Join(e.home, ".gitconfig"),
				"trace2.eventTarget", filepath.Join(e.project, ".git", "trace"))
		},
		"GIT_TRACE": func(t *testing.T, e *env) {
			t.Setenv("GIT_TRACE", filepath.Join(e.project, ".git", "trace"))
		},
		"partial clone": func(t *testing.T, e *env) {
			outer := filepath.Dir(e.project)
			upstream, clone := filepath.Join(outer, "upstream"), filepath.Join(outer, "clone")
			newNested(t, filepath.Join(upstream, "d"))
			if err := os.Rename(filepath.Join(upstream, "d", ".git"), filepath.Join(upstream, ".git")); err != nil {
				t.Fatal(err)
			}
			runTestGit(t, upstream, "add", "-A")
			runTestGit(t, upstream, "commit", "-q", "-m", "move")
			runTestGit(t, upstream, "config", "uploadpack.allowFilter", "true")
			runTestGit(t, upstream, "config", "uploadpack.allowAnySHA1InWant", "true")
			url := "file:///" + strings.TrimPrefix(filepath.ToSlash(upstream), "/")
			runTestGit(t, outer, "clone", "-q", "--filter=blob:none", "--sparse", "-c", "maintenance.auto=false", url, clone)
			if err := os.RemoveAll(filepath.Join(e.project, ".git")); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(filepath.Join(clone, ".git"), filepath.Join(e.project, ".git")); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(e.project, "d", "new.txt"), "new")
		},
	} {
		t.Run(name, func(t *testing.T) {
			prepare := func() *env {
				e := newEnv(t, passResponse)
				e.useGit(e.project)
				setup(t, e)
				return e
			}

			// 막지 않은 git이 실제로 파일을 쓰는 상황인지 먼저 확인한다.
			control := prepare()
			before := tree(t, control.project)
			cmd := exec.Command("git", "ls-files", "--cached", "--others", "--exclude-standard", "-z")
			cmd.Dir, cmd.Env = control.project, control.environ()
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			if maps.Equal(before, tree(t, control.project)) {
				t.Fatal("막지 않은 git도 파일을 쓰지 않아 확인할 수 없다")
			}

			e := prepare()
			checkOutput(t, e.run("design", e.project, "f1"), e.passOutput())
		})
	}
}

func TestReportsChangesWithOtherProblems(t *testing.T) {
	blockedResponse := object{"structured_output": object{"verdict": "BLOCKED", "findings": []any{}, "questions": []any{}, "reason": "권한이 없다"}}
	for name, tc := range map[string]struct {
		response object
		reasons  string
	}{
		"agy 실패":       {object{"exit_code": 3, "stderr": "agy 오류"}, "- agy가 exit code 3로 끝났다\n  agy stderr:\n  agy 오류\n"},
		"빠진 키":         {object{"structured_output": object{"verdict": "PASS", "findings": []any{}, "reason": ""}}, "- agy의 응답에 필수 키가 없거나 값이 null이다: questions\n"},
		"agy의 BLOCKED": {blockedResponse, "- 권한이 없다\n"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, changing(tc.response, writes("a.txt", "a")))
			checkOutput(t, e.runChangingProject("design", e.project, "f1"),
				changedReason+tc.reasons+"\n바뀐 파일:\n- 추가: a.txt\n")
		})
	}
}

func TestBlocksWhenFirstSnapshotFails(t *testing.T) {
	check := func(t *testing.T, e *env, wants ...string) {
		t.Helper()
		checkBlocked(t, e.run("design", e.project, "f1"), append(wants, "검토 전 프로젝트 파일의 상태를 확인하지 못했다")...)
		if n := len(e.calls()); n != 0 {
			t.Errorf("agy를 %d번 실행했다", n)
		}
	}
	t.Run("git이 없음", func(t *testing.T) {
		e := newEnv(t, passResponse)
		e.useGit(e.project)
		e.path = fakeAgyDir
		check(t, e, "git을 찾을 수 없다")
	})
	t.Run("git ls-files 실패", func(t *testing.T) {
		e := newEnv(t, passResponse)
		e.useGit(e.project)
		if err := os.Remove(filepath.Join(e.project, ".git", "HEAD")); err != nil {
			t.Fatal(err)
		}
		check(t, e, "git ls-files가 실패했다", "git stderr:", "not a git repository")
	})
}

func TestBlocksWhenSecondSnapshotFails(t *testing.T) {
	for name, tc := range map[string]struct {
		response object
		reason   string
	}{
		"PASS":   {passing, ""},
		"agy 실패": {object{"exit_code": 3}, "\n- agy가 exit code 3로 끝났다\n"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, changing(tc.response, removes(".git/HEAD")))
			e.useGit(e.project)
			checkBlocked(t, e.runChangingProject("design", e.project, "f1"),
				"검토 뒤 프로젝트 파일의 상태를 확인하지 못해", "git ls-files가 실패했다", tc.reason)
			e.onlyCall()
		})
	}
}

func TestBlocksWhenRunDirFails(t *testing.T) {
	e := newEnv(t, passResponse)
	e.temp = filepath.Join(e.temp, "file")
	write(t, e.temp, "폴더가 아니다")
	checkBlocked(t, e.run("design", e.project, "f1"), "임시 실행 폴더를 만들지 못했다")
	if n := len(e.calls()); n != 0 {
		t.Errorf("agy를 %d번 실행했다", n)
	}
}

func TestFileList(t *testing.T) {
	features := []string{"features/f1/design.md", "features/f1/implement.md", "features/f1/spec.md"}
	files := func(t *testing.T, e *env) {
		for _, name := range []string{"src/한글 이름.go", "a.log", "nested/b.log"} {
			write(t, filepath.Join(e.project, name), name)
		}
		write(t, filepath.Join(e.project, ".gitignore"), "a.log\n")
	}
	for name, tc := range map[string]struct {
		setup func(t *testing.T, e *env)
		want  []string
	}{
		"git 저장소가 아님": {files, slices.Concat([]string{".gitignore", "a.log"}, features, []string{"nested/b.log", "src/한글 이름.go"})},
		"git 저장소": {func(t *testing.T, e *env) {
			files(t, e)
			newNested(t, filepath.Join(e.project, "nested"))
			e.useGit(e.project)
		}, slices.Concat([]string{".gitignore"}, features, []string{"nested/.gitignore", "nested/a.txt", "src/한글 이름.go"})},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, passResponse)
			tc.setup(t, e)
			checkOutput(t, e.run("design", e.project, "f1"), e.passOutput())
			if got, want := e.onlyCall().FileList, strings.Join(tc.want, "\n")+"\n"; got != want {
				t.Errorf("파일 목록이 다르다\n받음:\n%s\n기대:\n%s", got, want)
			}
		})
	}
}

func TestComparesAllFilesWhenGitListsNothing(t *testing.T) {
	const everyFile = ".DS_Store\nfeatures/f1/design.md\nfeatures/f1/implement.md\nfeatures/f1/spec.md\nsrc/a.txt\n"
	for name, ignore := range map[string]string{
		"모두 무시":     "*\n",
		"폴더만 빼고 무시": "*\n!*/\n",
	} {
		prepare := func(t *testing.T, response string) *env {
			e := newEnv(t, response)
			outer := filepath.Dir(e.project)
			write(t, filepath.Join(outer, ".gitignore"), ignore)
			for _, file := range []string{".DS_Store", "src/a.txt"} {
				write(t, filepath.Join(e.project, file), "a")
			}
			e.useGit(outer)
			return e
		}
		t.Run(name, func(t *testing.T) {
			e := prepare(t, passResponse)
			checkOutput(t, e.run("design", e.project, "f1"), e.passOutput())
			if got := e.onlyCall().FileList; got != everyFile {
				t.Errorf("파일 목록이 다르다\n받음:\n%s\n기대:\n%s", got, everyFile)
			}
		})
		t.Run(name+": 바뀐 파일", func(t *testing.T) {
			// 새 .gitignore가 무시를 풀어도 둘째 스냅샷은 모든 파일을 봐야 한다.
			e := prepare(t, changing(passing, writes(".gitignore", "!*.md\n"), writes("src/a.txt", "b"), removes(".DS_Store")))
			checkOutput(t, e.runChangingProject("design", e.project, "f1"),
				changedOutput("추가: .gitignore", "삭제: .DS_Store", "변경: src/a.txt"))
			e.onlyCall()
		})
	}
}

func TestIgnoreAllRepositoryWithExceptions(t *testing.T) {
	for name, tc := range map[string]struct {
		ignore  string
		tracked []string
	}{
		"일부만 허용": {"*\n!*/\n!*.md\n", nil},
		"일부만 추적": {"*\n", []string{"src/a.md"}},
	} {
		prepare := func(t *testing.T, changes ...object) *env {
			e := newEnv(t, changing(passing, changes...))
			write(t, filepath.Join(e.project, ".gitignore"), tc.ignore)
			write(t, filepath.Join(e.project, "src", "a.md"), "a")
			write(t, filepath.Join(e.project, "src", "a.log"), "a")
			e.useGit(e.project)
			for _, file := range tc.tracked {
				runTestGit(t, e.project, "add", "-f", file)
			}
			return e
		}
		ignored := []object{writes("src/a.log", "b"), writes("new.log", "b")}
		t.Run(name+": 무시하는 파일만 바뀜", func(t *testing.T) {
			e := prepare(t, ignored...)
			checkOutput(t, e.runChangingProject("design", e.project, "f1"), e.passOutput())
			e.onlyCall()
		})
		t.Run(name+": 비교하는 파일도 바뀜", func(t *testing.T) {
			e := prepare(t, append(ignored, writes("src/a.md", "b"))...)
			checkOutput(t, e.runChangingProject("design", e.project, "f1"), changedOutput("변경: src/a.md"))
			e.onlyCall()
		})
	}
}

func TestFileListQuotesNewline(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows는 파일 이름에 줄바꿈을 허용하지 않는다")
	}
	e := newEnv(t, passResponse)
	write(t, filepath.Join(e.project, "a\nb"), "a")
	e.run("design", e.project, "f1")
	if got := e.onlyCall().FileList; !strings.HasPrefix(got, "\"a\\nb\"\nfeatures/") {
		t.Errorf("줄바꿈이 든 경로가 한 줄이 아니다:\n%s", got)
	}
}
