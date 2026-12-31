package main

import (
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

// changing은 response를 내기 전에 프로젝트의 파일을 files의 내용으로 쓰는 가짜 agy의 응답이다.
func changing(response object, files map[string]string) string {
	return encode(with(response, object{"writes": files}))
}

var passing = object{"structured_output": object{"verdict": "PASS", "findings": []any{}, "questions": []any{}, "reason": ""}}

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

func TestFileList(t *testing.T) {
	type testCase struct {
		name  string
		setup func(t *testing.T, e *env)
		// want는 newEnv가 만드는 feature 문서를 뺀 목록이다.
		want []string
	}
	files := func(names ...string) func(t *testing.T, e *env) {
		return func(t *testing.T, e *env) {
			for _, name := range names {
				write(t, filepath.Join(e.project, name), name)
			}
		}
	}
	inGit := func(setup func(t *testing.T, e *env)) func(t *testing.T, e *env) {
		return func(t *testing.T, e *env) {
			e.useGit(e.project)
			setup(t, e)
		}
	}
	// ignoring은 dir을 ignore만큼 무시하는 저장소로 만든다.
	ignoring := func(t *testing.T, e *env, dir, ignore string) {
		write(t, filepath.Join(dir, ".gitignore"), ignore)
		e.useGit(dir)
	}
	remove := func(t *testing.T, path string) {
		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
	}
	// 가리키는 폴더는 프로젝트 밖에 둬서, 링크를 따라가야만 그 안의 파일이 보이게 한다.
	linked := func(t *testing.T, e *env) {
		write(t, filepath.Join(filepath.Dir(e.project), "out", "a.txt"), "a")
		if err := os.Symlink(filepath.FromSlash("../out"), filepath.Join(e.project, "link")); err != nil {
			t.Fatal(err)
		}
	}

	cases := []testCase{
		{"git 저장소가 아님", func(t *testing.T, e *env) {
			files("a.log", "nested/b.log", "src-a", "src/a.txt")(t, e)
			write(t, filepath.Join(e.project, ".gitignore"), "*.log\n")
		}, []string{".gitignore", "a.log", "nested/b.log", "src-a", "src/a.txt"}},
		{"git: 추적하는 파일과 새 파일", func(t *testing.T, e *env) {
			ignoring(t, e, e.project, "*.log\n")
			files("src/a.txt", "src/gone.txt", "dir/a.txt")(t, e)
			runTestGit(t, e.project, "add", ".")
			remove(t, filepath.Join(e.project, "src", "gone.txt"))
			remove(t, filepath.Join(e.project, "dir"))
			files("dir", "new.txt", "old.log", "src/new.log")(t, e)
		}, []string{".gitignore", "dir", "new.txt", "src/a.txt"}},
		{"git: 저장소의 하위 폴더인 프로젝트 루트", func(t *testing.T, e *env) {
			ignoring(t, e, filepath.Dir(e.project), "*.log\n")
			files("a.log", "a.txt")(t, e)
		}, []string{"a.txt"}},
		{"git: 안에 든 저장소와 submodule", inGit(func(t *testing.T, e *env) {
			files("a.txt")(t, e)
			newNested(t, filepath.Join(e.project, "nested"))
			newNested(t, filepath.Join(e.project, "sub"))
			runTestGit(t, e.project, "add", "sub")
		}), []string{"a.txt"}},
		{"git: 모두 무시하는 상위 저장소", func(t *testing.T, e *env) {
			ignoring(t, e, filepath.Dir(e.project), "*\n")
			files(".DS_Store", "src/a.txt")(t, e)
		}, []string{".DS_Store", "src/a.txt"}},
		{"git: 폴더만 빼고 무시하는 상위 저장소", func(t *testing.T, e *env) {
			ignoring(t, e, filepath.Dir(e.project), "*\n!*/\n")
			files(".DS_Store", "src/a.txt")(t, e)
		}, []string{".DS_Store", "src/a.txt"}},
		{"git: 모두 무시하고 일부만 허용", func(t *testing.T, e *env) {
			ignoring(t, e, e.project, "*\n!*/\n!*.md\n")
			files("src/a.md", "src/a.log")(t, e)
		}, []string{"src/a.md"}},
		{"git: 모두 무시하고 일부만 추적", func(t *testing.T, e *env) {
			ignoring(t, e, e.project, "*\n")
			files("src/a.md", "src/a.log")(t, e)
			runTestGit(t, e.project, "add", "-f", "src/a.md", "features")
		}, []string{"src/a.md"}},
		{"git: 프로젝트 루트가 초기화하지 않은 submodule", func(t *testing.T, e *env) {
			outer := filepath.Dir(e.project)
			e.useGit(outer)
			runTestGit(t, outer, "update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("1", 40)+","+filepath.Base(e.project))
			files("a.txt")(t, e)
		}, []string{"a.txt"}},
		{"git: 상속한 GIT_DIR", func(t *testing.T, e *env) {
			ignoring(t, e, e.project, "*.log\n")
			files("a.log", "a.txt")(t, e)
			t.Setenv("GIT_DIR", filepath.Join(e.temp, "none"))
		}, []string{".gitignore", "a.txt"}},
		{"링크", linked, []string{"link"}},
		{"git: 링크", inGit(linked), []string{"link"}},
	}

	names := []string{"한글 이름.txt", " 앞 공백.txt"}
	displayed := []string{"한글 이름.txt", `" 앞 공백.txt"`}
	if runtime.GOOS == "windows" {
		cases = append(cases, testCase{"junction", func(t *testing.T, e *env) {
			target := filepath.Join(filepath.Dir(e.project), "out")
			write(t, filepath.Join(target, "a.txt"), "a")
			if out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(e.project, "junction"), target).CombinedOutput(); err != nil {
				t.Fatalf("mklink: %v\n%s", err, out)
			}
		}, []string{"junction"}})
	} else {
		t.Log("junction은 Windows에만 있어 건너뛴다")
		// Windows는 파일 이름에 줄바꿈을 허용하지 않는다.
		names = append(names, "줄\n바꿈.txt")
		displayed = append(displayed, `"줄\n바꿈.txt"`)
	}
	cases = append(cases,
		testCase{"특이한 이름", files(names...), displayed},
		testCase{"git: 특이한 이름", inGit(files(names...)), displayed},
	)

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, passResponse)
			tc.setup(t, e)
			checkOutput(t, e.run("design", e.project, "f1"), e.passOutput())
			want := slices.Concat(tc.want, []string{"features/f1/design.md", "features/f1/implement.md", "features/f1/spec.md"})
			checkFileList(t, e.onlyCall(), want)
		})
	}
}

// checkFileList는 차례와 관계없이 목록의 줄이 want와 같은지 본다.
func checkFileList(t *testing.T, c call, want []string) {
	t.Helper()
	got := strings.Split(strings.TrimSuffix(c.FileList, "\n"), "\n")
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("파일 목록이 다르다\n받음: %q\n기대: %q", got, want)
	}
}

func TestFileListThroughLinkedRoot(t *testing.T) {
	e := newEnv(t, passResponse)
	write(t, filepath.Join(e.project, ".gitignore"), "*.log\n")
	write(t, filepath.Join(e.project, "a.log"), "a")
	e.useGit(filepath.Dir(e.project))
	// 링크의 상위 폴더에는 .git이 없다.
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(e.project, link); err != nil {
		t.Fatal(err)
	}
	feature := filepath.Join(link, "features", "f1")
	checkOutput(t, e.run("design", link, "f1"), passOutput(filepath.Join(feature, "design.md"), filepath.Join(feature, "spec.md")))
	checkFileList(t, e.onlyCall(), []string{".gitignore", "features/f1/design.md", "features/f1/implement.md", "features/f1/spec.md"})
}

func TestKeepsVerdictWhenProjectChanges(t *testing.T) {
	e := newEnv(t, changing(passing, map[string]string{"new.txt": "new", "features/f1/spec.md": "바뀜"}))
	checkOutput(t, e.runChangingProject("design", e.project, "f1"), e.passOutput())
	e.checkProjectChanged("features/f1/spec.md")
}

// checkProjectChanged는 가짜 agy가 name을 실제로 "바뀜"으로 바꿨는지 본다.
func (e *env) checkProjectChanged(name string) {
	e.t.Helper()
	if data, err := os.ReadFile(filepath.Join(e.project, name)); err != nil || string(data) != "바뀜" {
		e.t.Errorf("파일이 바뀌지 않아 확인할 수 없다: %q, %v", data, err)
	}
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

func TestBlocksWhenFileListFails(t *testing.T) {
	check := func(t *testing.T, e *env, wants ...string) {
		t.Helper()
		checkBlocked(t, e.run("design", e.project, "f1"), append(wants, "프로젝트의 파일 목록을 만들지 못했다")...)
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

func TestBlocksWhenRunDirFails(t *testing.T) {
	e := newEnv(t, passResponse)
	e.temp = filepath.Join(e.temp, "file")
	write(t, e.temp, "폴더가 아니다")
	checkBlocked(t, e.run("design", e.project, "f1"), "임시 실행 폴더를 만들지 못했다")
	if n := len(e.calls()); n != 0 {
		t.Errorf("agy를 %d번 실행했다", n)
	}
}
