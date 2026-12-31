package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Windows의 explain은 agy를 실행하기 전에 끝나므로, 아래 동작은 macOS에서만 있다.

const (
	explainInput       = "MODEL:\n커밋 HEAD를 설명해줘\n"
	explainDefaultLine = "모델: Default Model (default-model)\n"
)

func explaining(text string) object {
	return object{"stdout": encode(object{"status": "SUCCESS", "structured_output": object{"explanation": text}})}
}

func newExplainEnv(t *testing.T, responses ...string) *env {
	t.Helper()
	e := newEnv(t, responses...)
	e.stdin = strings.NewReader(explainInput)
	return e
}

func (e *env) setCommands(commands object) {
	e.t.Helper()
	write(e.t, filepath.Join(e.fake, "commands.json"), encode(commands))
}

func commandAnswer(data any) object {
	return object{"stdout": encode(object{"status": "SUCCESS", "command": object{"data": data}})}
}

func realPath(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func argumentOf(t *testing.T, c call, name string) string {
	t.Helper()
	i := slices.Index(c.Args, name)
	if i < 0 || i+1 >= len(c.Args) {
		t.Fatalf("인자에 %s가 없다: %q", name, c.Args)
	}
	return c.Args[i+1]
}

func allowedPaths(t *testing.T, c call) []string {
	t.Helper()
	var settings struct {
		Permissions struct {
			Allow []string `json:"allow"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal([]byte(argumentOf(t, c, "--settings")), &settings); err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, rule := range settings.Permissions.Allow {
		path, ok := strings.CutPrefix(rule, "read_file(")
		if !ok {
			t.Errorf("read_file이 아닌 허용 규칙이 있다: %q", rule)
		}
		paths = append(paths, strings.TrimSuffix(path, ")"))
	}
	return paths
}

func checkExplainFailed(t *testing.T, got outcome, wants ...string) {
	t.Helper()
	if !strings.HasPrefix(got.stdout, "EXPLAIN: FAILED\n\n이유:\n- ") || strings.Contains(got.stdout, "\n설명:\n") {
		t.Errorf("실패와 이유만 내지 않았다:\n%s", got.stdout)
	}
	for _, want := range wants {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("출력에 %q가 없다:\n%s", want, got.stdout)
		}
	}
	if got.exitCode != 0 {
		t.Errorf("exit code = %d, 0이어야 한다", got.exitCode)
	}
}

func TestExplainKeepsExplanation(t *testing.T) {
	for name, tc := range map[string]struct{ text, want string }{
		"출력 줄처럼 보이는 본문": {
			"  # 제목\n\nEXPLAIN: FAILED\n설명:\n바뀐 파일:\n- 추가: x\n끝  \n\n", "  # 제목\n\nEXPLAIN: FAILED\n설명:\n바뀐 파일:\n- 추가: x\n끝  \n\n"},
		"줄바꿈을 LF로 맞춤":   {"가\r\n나\r다", "가\n나\n다"},
		"줄바꿈 없이 끝나는 본문": {"한 줄", "한 줄"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newExplainEnv(t, encode(explaining(tc.text)))
			checkOutput(t, e.run("explain", e.project, "--input"), "EXPLAIN: OK\n\n"+explainDefaultLine+"설명:\n"+tc.want)
			e.onlyCall()
		})
	}
	t.Run("깨진 글자", func(t *testing.T) {
		broken := explanation{model: "m", text: "가\xff나"}
		if got, want := broken.render(), "EXPLAIN: OK\n\n모델: m\n설명:\n가\uFFFD나"; got != want {
			t.Errorf("받음 %q, 기대 %q", got, want)
		}
	})
}

func TestExplainRunsAgyInSandbox(t *testing.T) {
	e := newExplainEnv(t, encode(explaining("설명")), encode(explaining("다시")))
	e.run("explain", e.project, "--input")
	root := realPath(t, e.project)

	commands := e.commands()
	if len(commands) != 2 {
		t.Fatalf("모델을 부르지 않는 명령이 %d번이다", len(commands))
	}
	if want := []string{"-p", "/model", "--output-format", "json"}; !slices.Equal(commands[0].Args, want) {
		t.Errorf("모델을 묻는 인자가 다르다: %q", commands[0].Args)
	}

	c := e.onlyCall()
	settings, schemaPath := argumentOf(t, c, "--settings"), argumentOf(t, c, "--json-schema")
	prompt := c.Args[len(c.Args)-1]
	want := []string{
		"--agent", "agy-plugin-cc-explainer", "--sandbox", "--settings", settings, "--model", "default-model",
		"--output-format", "json", "--json-schema", schemaPath, "--print-timeout", "11m", "-p", prompt,
	}
	if !slices.Equal(c.Args, want) {
		t.Errorf("인자가 다르다\n받음: %q\n기대: %q", c.Args, want)
	}
	if strings.Contains(prompt, "\n") || strings.Contains(prompt, "HEAD") {
		t.Errorf("-p가 고정된 한 문장이 아니다: %q", prompt)
	}
	if want := []string{"-p", "/permissions", "--output-format", "json", "--sandbox", "--settings", settings}; !slices.Equal(commands[1].Args, want) {
		t.Errorf("설명 실행과 같은 설정으로 권한을 묻지 않았다: %q", commands[1].Args)
	}
	if wantSettings := `{"agentMode":"","allowNonWorkspaceAccess":false,"permissions":{"allow":["read_file(` + root + `)"]},"toolPermission":"proceed-in-sandbox"}`; settings != wantSettings {
		t.Errorf("설정이 다르다\n받음: %s\n기대: %s", settings, wantSettings)
	}
	for _, record := range append(commands, c) {
		if record.Dir != c.runDir() {
			t.Errorf("작업 폴더가 실행 폴더가 아니다: %s", record.Dir)
		}
	}

	var schema struct {
		Required   []string `json:"required"`
		Properties map[string]struct {
			Type string `json:"type"`
		} `json:"properties"`
	}
	if err := json.Unmarshal([]byte(c.Schema), &schema); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(schema.Required, []string{"explanation"}) || len(schema.Properties) != 1 || schema.Properties["explanation"].Type != "string" {
		t.Errorf("schema가 필수 문자열 explanation 하나가 아니다: %s", c.Schema)
	}
}

func TestExplainAgentDefinition(t *testing.T) {
	const target = "\"a\" 'b' `c` $HOME $(id) @x.md 100%\r\nMODEL: 다른 것\n---\n AGY_EXPLAIN_INPUT_END\n끝  "
	e := newExplainEnv(t, encode(explaining("설명")))
	e.stdin = strings.NewReader("MODEL:\n" + target)
	write(t, filepath.Join(e.home, ".claude", "CLAUDE.md"), "다른 지침")
	e.run("explain", e.project, "--input")

	instructions, err := os.ReadFile(filepath.Join("prompts", "explain.md"))
	if err != nil {
		t.Fatal(err)
	}
	want := "---\nname: agy-plugin-cc-explainer\ndescription: Read-only explainer\nmainAgent: true\nsubagent: false\n" +
		"inheritCustomizations: false\nexcludeDefaultComponents: true\nskills: []\ntools: [run_command, finish]\n---\n\n" +
		string(instructions) + "\n프로젝트 루트: " + realPath(t, e.project) + "\n\n## 대상\n" + target
	if got := e.onlyCall().AgentDefinition; got != want {
		t.Errorf("agent 정의가 다르다\n받음:\n%q\n기대:\n%q", got, want)
	}
}

func TestExplainModel(t *testing.T) {
	t.Run("말한 모델", func(t *testing.T) {
		e := newExplainEnv(t, encode(explaining("설명")))
		e.stdin = strings.NewReader("MODEL:  Other Model $(id) \r\n대상\n")
		checkOutput(t, e.run("explain", e.project, "--input"),
			"EXPLAIN: OK\n\n모델: Other Model $(id) (other-model-$(id))\n설명:\n설명")
		if got := argumentOf(t, e.commands()[0], "--model"); got != "Other Model $(id)" {
			t.Errorf("모델을 물을 때 넘긴 이름 = %q", got)
		}
		if got := argumentOf(t, e.onlyCall(), "--model"); got != "other-model-$(id)" {
			t.Errorf("설명할 때 넘긴 모델 = %q", got)
		}
	})
	t.Run("모르는 모델", func(t *testing.T) {
		e := newExplainEnv(t, encode(explaining("설명")))
		e.stdin = strings.NewReader("MODEL: nosuch\n대상\n")
		e.setCommands(object{"/model": object{
			"exit_code": 1, "stdout": `{"status":"ERROR"}`, "stderr": "error: invalid model\nAvailable models:\n  Model A\n  Model B\n",
		}})
		checkOutput(t, e.run("explain", e.project, "--input"),
			"EXPLAIN: FAILED\n\n이유:\n- 모델을 정하지 못했다: agy가 exit code 1로 끝났다\n  agy stderr:\n  error: invalid model\n  Available models:\n    Model A\n    Model B\n")
		if n := len(e.calls()); n != 0 {
			t.Errorf("agy에게 설명을 %d번 시켰다", n)
		}
	})
}

func TestExplainAllowsGitFolders(t *testing.T) {
	commit := func(t *testing.T, dir string) {
		write(t, filepath.Join(dir, "a.txt"), "a")
		runTestGit(t, dir, "add", ".")
		runTestGit(t, dir, "commit", "-q", "-m", "init")
	}
	for name, tc := range map[string]struct {
		// setup은 설명할 프로젝트와, 프로젝트 말고 읽을 수 있어야 하는 경로를 돌려준다.
		setup func(t *testing.T, e *env) (project string, others []string)
	}{
		"저장소의 최상위": {func(t *testing.T, e *env) (string, []string) {
			e.useGit(e.project)
			return e.project, []string{filepath.Join(e.project, ".git")}
		}},
		"저장소의 하위 폴더": {func(t *testing.T, e *env) (string, []string) {
			e.useGit(e.project)
			return e.feature, []string{e.project, filepath.Join(e.project, ".git")}
		}},
		"worktree": {func(t *testing.T, e *env) (string, []string) {
			e.useGit(e.project)
			commit(t, e.project)
			tree := filepath.Join(filepath.Dir(e.project), "tree")
			runTestGit(t, e.project, "worktree", "add", "-q", tree)
			return tree, []string{filepath.Join(e.project, ".git", "worktrees", "tree"), filepath.Join(e.project, ".git")}
		}},
		"submodule": {func(t *testing.T, e *env) (string, []string) {
			e.useGit(e.project)
			source := filepath.Join(filepath.Dir(e.project), "source")
			newNested(t, source)
			runTestGit(t, e.project, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", source, "sub")
			return filepath.Join(e.project, "sub"), []string{filepath.Join(e.project, ".git", "modules", "sub")}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			e := newExplainEnv(t, encode(explaining("설명")))
			project, others := tc.setup(t, e)
			checkOutput(t, e.run("explain", project, "--input"), "EXPLAIN: OK\n\n"+explainDefaultLine+"설명:\n설명")
			var want []string
			for _, path := range append([]string{project}, others...) {
				want = append(want, realPath(t, path))
			}
			if got := allowedPaths(t, e.onlyCall()); !slices.Equal(got, want) {
				t.Errorf("읽을 수 있는 경로가 다르다\n받음: %q\n기대: %q", got, want)
			}
		})
	}
}

func TestExplainRefusesSandboxEscapes(t *testing.T) {
	for name, tc := range map[string]struct {
		allow   []string
		escapes string
	}{
		"command":    {[]string{"read_file(/x)", "command(git push)"}, "`command(git push)`"},
		"write_file": {[]string{"write_file(/x)", "command(*)"}, "`write_file(/x)`, `command(*)`"},
		"그 밖의 규칙":    {[]string{"read_url(example.com)", "mcp(a/b)"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			e := newExplainEnv(t, encode(explaining("설명")))
			e.setCommands(object{"/permissions": commandAnswer(object{"permissions": []object{
				{"scope": "project", "allow": tc.allow}, {"scope": "global", "ask": []string{"command(rm)"}, "deny": []string{"command(curl)"}},
			}})})
			got := e.run("explain", e.project, "--input")
			if tc.escapes == "" {
				checkOutput(t, got, "EXPLAIN: OK\n\n"+explainDefaultLine+"설명:\n설명")
				return
			}
			checkOutput(t, got, "EXPLAIN: FAILED\n\n이유:\n- agy에 샌드박스를 벗어나게 할 수 있는 허용 규칙이 있어 실행하지 않았다: "+
				tc.escapes+"\n"+explainDefaultLine)
			if n := len(e.calls()); n != 0 {
				t.Errorf("agy에게 설명을 %d번 시켰다", n)
			}
		})
	}
}

func TestExplainStopsWhenChecksFail(t *testing.T) {
	for name, tc := range map[string]struct {
		commands object
		want     string
	}{
		"모델 응답이 JSON이 아님":      {object{"/model": object{"stdout": "Model A"}}, "모델을 정하지 못했다: agy의 응답을 읽지 못했다"},
		"모델 id가 없음":            {object{"/model": commandAnswer(object{"label": "Model A"})}, "모델 id가 없다"},
		"권한 명령이 실패함":           {object{"/permissions": object{"exit_code": 2, "stderr": "권한 오류"}}, "권한 규칙을 확인하지 못했다: agy가 exit code 2로 끝났다\n  agy stderr:\n  권한 오류"},
		"권한 응답에 data가 없음":      {object{"/permissions": object{"stdout": `{"status":"SUCCESS"}`}}, "권한 규칙을 확인하지 못했다: agy의 command.data를 읽지 못했다"},
		"권한 응답에 규칙 목록이 없음":     {object{"/permissions": commandAnswer(object{})}, "permissions가 없다"},
		"권한 응답의 status가 ERROR": {object{"/permissions": object{"stdout": `{"status":"ERROR"}`}}, "status가 SUCCESS가 아니다"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newExplainEnv(t, encode(explaining("설명")))
			e.setCommands(tc.commands)
			checkExplainFailed(t, e.run("explain", e.project, "--input"), tc.want)
			if n := len(e.calls()); n != 0 {
				t.Errorf("agy에게 설명을 %d번 시켰다", n)
			}
		})
	}
}

func TestExplainFailsWithoutExplanation(t *testing.T) {
	reply := func(v any) object { return object{"stdout": encode(v), "stderr": "agy 진단"} }
	for name, tc := range map[string]struct {
		response object
		want     string
	}{
		"exit code 3":    {with(explaining("설명"), object{"exit_code": 3, "stderr": strings.Repeat("앞", 2000) + "agy 진단"}), "agy가 exit code 3로 끝났다"},
		"JSON이 아님":       {object{"stdout": "설명", "stderr": "agy 진단"}, "agy의 응답을 읽지 못했다"},
		"status가 ERROR":  {reply(object{"status": "ERROR", "structured_output": object{"explanation": "설명"}}), "status가 SUCCESS가 아니다"},
		"status 없음":      {reply(object{"structured_output": object{"explanation": "설명"}}), "status가 SUCCESS가 아니다"},
		"권한이 거부돼 답이 빔":   {reply(object{"status": "SUCCESS", "response": ""}), "설명 없이 끝났다"},
		"explanation 없음": {reply(object{"status": "SUCCESS", "structured_output": object{}}), "설명 없이 끝났다"},
		"문자열이 아님":        {reply(object{"status": "SUCCESS", "structured_output": object{"explanation": []string{"a"}}}), "문자열이 아니다"},
		"공백뿐임":           {reply(object{"status": "SUCCESS", "structured_output": object{"explanation": " \n\t"}}), "설명 없이 끝났다"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newExplainEnv(t, encode(tc.response), encode(explaining("다시")))
			checkExplainFailed(t, e.run("explain", e.project, "--input"), tc.want, "agy stderr:\n", "agy 진단\n"+explainDefaultLine)
			e.onlyCall()
		})
	}
	t.Run("agy가 없음", func(t *testing.T) {
		e := newExplainEnv(t)
		e.path = t.TempDir()
		checkExplainFailed(t, e.run("explain", e.project, "--input"), "agy를 찾을 수 없다")
	})
}

func TestExplainReportsChangedFiles(t *testing.T) {
	change := writes("features/f1/spec.md", "바뀜")
	t.Run("설명을 받음", func(t *testing.T) {
		e := newExplainEnv(t, changing(explaining("설명"), change, writes("z.txt", "")))
		checkOutput(t, e.runChangingProject("explain", e.project, "--input"),
			"EXPLAIN: OK\n\n"+explainDefaultLine+"바뀐 파일:\n- 추가: z.txt\n- 변경: features/f1/spec.md\n설명:\n설명")
	})
	t.Run("설명을 받지 못함", func(t *testing.T) {
		e := newExplainEnv(t, changing(object{"exit_code": 3}, change))
		checkOutput(t, e.runChangingProject("explain", e.project, "--input"),
			"EXPLAIN: FAILED\n\n이유:\n- agy가 exit code 3로 끝났다\n"+explainDefaultLine+"바뀐 파일:\n- 변경: features/f1/spec.md\n")
	})
	t.Run("둘째 스냅샷이 실패함", func(t *testing.T) {
		e := newExplainEnv(t, changing(explaining("설명"), writes("hang", "a")))
		e.tuning = &tuning{Snapshot: 3 * time.Second, HangingFile: "hang"}
		checkOutput(t, e.runChangingProject("explain", e.project, "--input"), "EXPLAIN: OK\n\n"+explainDefaultLine+
			"알림:\n- 설명 뒤 프로젝트 파일의 상태를 확인하지 못해 바뀐 파일이 있는지 알 수 없다: 시간 초과: 0.05분 안에 끝나지 않았다\n설명:\n설명")
	})
}

func TestExplainStopsBeforeAgy(t *testing.T) {
	for name, tc := range map[string]struct {
		setup func(e *env)
		want  string
	}{
		"첫 스냅샷이 실패함": {func(e *env) {
			write(e.t, filepath.Join(e.project, "hang"), "a")
			e.tuning = &tuning{Snapshot: time.Second, HangingFile: "hang"}
		}, "설명 전 프로젝트 파일의 상태를 확인하지 못했다: 시간 초과"},
		"git 저장소를 읽지 못함": {func(e *env) {
			write(e.t, filepath.Join(e.project, ".git"), "gitdir: nowhere\n")
			git, err := exec.LookPath("git")
			if err != nil {
				e.t.Fatal(err)
			}
			e.path = fakeAgyDir + string(os.PathListSeparator) + filepath.Dir(git)
		}, "설명 전 프로젝트 파일의 상태를 확인하지 못했다: git rev-parse가 실패했다"},
		"실행 폴더를 만들지 못함": {func(e *env) {
			e.extraEnv = []string{"TMPDIR=" + filepath.Join(e.temp, "nope")}
		}, "임시 실행 폴더를 만들지 못했다"},
		"프로젝트 폴더가 없음": {func(e *env) { e.project = filepath.Join(filepath.Dir(e.project), "nope") }, "설명할 프로젝트 폴더가 없다"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newExplainEnv(t, encode(explaining("설명")))
			tc.setup(e)
			checkExplainFailed(t, e.runChangingProject("explain", e.project, "--input"), tc.want)
			if n := len(e.calls()) + len(e.commands()); n != 0 {
				t.Errorf("agy를 %d번 실행했다", n)
			}
		})
	}
}

func TestExplainTimeout(t *testing.T) {
	const timeout = "시간 초과: agy가 0.05분 안에 끝나지 않아 종료했다"
	limits := &tuning{Agy: 3 * time.Second, Grace: time.Second}
	t.Run("설명", func(t *testing.T) {
		t.Parallel()
		e := newExplainEnv(t, encode(with(explaining("설명"), object{"hang": true, "child": "", "stderr": "agy 진행"})))
		e.tuning = limits
		checkOutput(t, e.run("explain", e.project, "--input"),
			"EXPLAIN: FAILED\n\n이유:\n- "+timeout+"\n  agy stderr:\n  agy 진행\n"+explainDefaultLine)
		e.checkEnded("agy", "child")
	})
	t.Run("권한 확인", func(t *testing.T) {
		t.Parallel()
		e := newExplainEnv(t, encode(explaining("설명")))
		e.setCommands(object{"/permissions": object{"hang": true}})
		e.tuning = limits
		checkExplainFailed(t, e.run("explain", e.project, "--input"), timeout)
		e.checkEnded("agy")
		if n := len(e.calls()); n != 0 {
			t.Errorf("agy에게 설명을 %d번 시켰다", n)
		}
	})
}

func TestExplainInterrupt(t *testing.T) {
	e := newExplainEnv(t, encode(with(explaining("설명"), object{"hang": true, "on_term": "exit", "child": ""})))
	r := e.start("explain", e.project, "--input")
	// 앞선 /model과 /permissions 호출도 agy.pid를 남기므로, 자식이 생기는 설명 실행을 기다린다.
	e.waitForPID("child")
	if err := r.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	checkInterrupted(t, r.wait())
	e.checkEnded("agy", "child")
}

func TestExplainUsageErrors(t *testing.T) {
	e := newEnv(t, encode(explaining("설명")))
	for name, tc := range map[string]struct {
		stdin string
		args  []string
	}{
		"MODEL: 줄 없음":       {"대상\n", []string{e.project, "--input"}},
		"빈 입력":              {"", []string{e.project, "--input"}},
		"대상 없음":             {"MODEL: x", []string{e.project, "--input"}},
		"공백뿐인 대상":           {"MODEL:\n \t\r\n\n", []string{e.project, "--input"}},
		"--input 없음":        {explainInput, []string{e.project}},
		"상대 경로인 프로젝트 루트":    {explainInput, []string{".", "--input"}},
		"남는 인자":             {explainInput, []string{e.project, "more", "--input"}},
		"--input이 끝에 있지 않음": {explainInput, []string{"--input", e.project}},
	} {
		t.Run(name, func(t *testing.T) {
			e.stdin = strings.NewReader(tc.stdin)
			got := e.run(append([]string{"explain"}, tc.args...)...)
			if got.exitCode != 1 || got.stdout != "" || !strings.Contains(got.stderr, "사용법:") {
				t.Errorf("exit code = %d, stdout = %q, stderr = %q", got.exitCode, got.stdout, got.stderr)
			}
		})
	}
	if n := len(e.calls()) + len(e.commands()); n != 0 {
		t.Errorf("agy를 %d번 실행했다", n)
	}
}
