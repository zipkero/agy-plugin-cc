// Command fakeagy는 정해 준 응답을 순서대로 내고 받은 호출을 기록하는 가짜 agy다.
//
// 환경 변수 FAKE_AGY_DIR이 가리키는 폴더를 쓴다.
//   - responses.json: 응답 배열. n번째 호출이 n번째 응답을 낸다.
//   - call-<n>.json: n번째 호출의 기록. 새로 시작하려면 지운다.
//   - commands.json: 모델을 부르지 않는 명령(/model, /permissions)마다 낼 응답. 없으면 진짜 agy처럼 답한다.
//   - command-<n>.json: 그런 명령의 n번째 호출 기록. responses.json의 순서에는 들지 않는다.
//   - agy.pid, child.pid: 응답을 낸 agy와 그 자식의 프로세스 번호
//   - agy.terminated: 응답의 on_term이 exit일 때 SIGTERM을 받았다는 표시
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type fakeResponse struct {
	// StructuredOutput이 있으면 agy의 JSON 응답 모양으로 감싸 stdout에 낸다.
	StructuredOutput json.RawMessage `json:"structured_output"`
	// Stdout은 StructuredOutput이 없을 때 그대로 낸다.
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
	ExitCode int    `json:"exit_code"`
	// Changes는 응답을 내기 전에 프로젝트의 파일을 바꾸는 순서다.
	Changes []change `json:"changes"`
	// Child는 agy가 끝나도 stdout과 stderr를 연 채 남는 자식을 띄운다. 값은 자식의 on_term이다.
	Child *string `json:"child"`
	// Hang이면 응답을 낸 뒤 끝나지 않는다.
	Hang bool `json:"hang"`
	// OnTerm은 SIGTERM을 받았을 때 할 일이다. ignore는 SIGTERM과 os.Interrupt(Windows의 Ctrl+Break 포함)를 무시하고, exit는 정상으로 끝나고, 비면 신호로 끝난다.
	OnTerm string `json:"on_term"`
}

// hangTime은 테스트가 끝내지 못한 프로세스도 스스로 끝나게 하는 시간이다.
const hangTime = time.Minute

const childEnv = "FAKE_AGY_CHILD"

// change는 --add-dir이나 agent 정의로 받은 프로젝트 기준 경로 하나를 바꾼다.
type change struct {
	Path string `json:"path"`
	// Op는 write, remove, link 중 하나다. remove는 폴더도 통째로 지운다.
	Op      string `json:"op"`
	Content string `json:"content"`
	Target  string `json:"target"`
	// KeepModTime이면 write가 원래 수정 시각을 되돌려 놓는다.
	KeepModTime bool `json:"keep_mod_time"`
}

type callRecord struct {
	Args            []string `json:"args"`
	Dir             string   `json:"dir"`
	AgentDefinition string   `json:"agent_definition"`
	Schema          string   `json:"schema"`
	// FileList는 agent 정의가 알려 준 파일 목록의 내용이다.
	FileList string `json:"file_list"`
}

func main() {
	if onTerm, ok := os.LookupEnv(childEnv); ok {
		if err := stay(os.Getenv("FAKE_AGY_DIR"), "child", onTerm); err != nil {
			fmt.Fprintf(os.Stderr, "fakeagy child: %v\n", err)
			os.Exit(97)
		}
		return
	}
	code, err := respond(os.Getenv("FAKE_AGY_DIR"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "fakeagy: %v\n", err)
		os.Exit(97)
	}
	os.Exit(code)
}

func respond(dir string) (int, error) {
	if dir == "" {
		return 0, errors.New("FAKE_AGY_DIR이 없다")
	}
	if command := argument("-p"); strings.HasPrefix(command, "/") {
		if _, _, err := record(dir, "command"); err != nil {
			return 0, err
		}
		resp, err := commandResponse(dir, command)
		if err != nil {
			return 0, err
		}
		return emit(dir, resp, "")
	}
	n, call, err := record(dir, "call")
	if err != nil {
		return 0, err
	}

	data, err := os.ReadFile(filepath.Join(dir, "responses.json"))
	if err != nil {
		return 0, err
	}
	var responses []fakeResponse
	if err := json.Unmarshal(data, &responses); err != nil {
		return 0, err
	}
	if n > len(responses) {
		return 0, fmt.Errorf("%d번째 호출에 낼 응답이 없다", n)
	}

	project := argument("--add-dir")
	for line := range strings.Lines(call.AgentDefinition) {
		if root, ok := strings.CutPrefix(line, "프로젝트 루트: "); ok && project == "" {
			project = strings.TrimSuffix(root, "\n")
		}
	}
	return emit(dir, responses[n-1], project)
}

func commandResponse(dir, command string) (fakeResponse, error) {
	data, err := os.ReadFile(filepath.Join(dir, "commands.json"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fakeResponse{}, err
	}
	if err == nil {
		var responses map[string]fakeResponse
		if err := json.Unmarshal(data, &responses); err != nil {
			return fakeResponse{}, err
		}
		if resp, ok := responses[command]; ok {
			return resp, nil
		}
	}

	var answer any
	switch command {
	case "/model":
		model := argument("--model")
		if model == "" {
			model = "Default Model"
		}
		answer = map[string]string{"id": strings.ReplaceAll(strings.ToLower(model), " ", "-"), "label": model}
	case "/permissions":
		var settings struct {
			Permissions json.RawMessage `json:"permissions"`
		}
		if err := json.Unmarshal([]byte(argument("--settings")), &settings); err != nil {
			return fakeResponse{}, err
		}
		global := map[string]any{}
		if err := json.Unmarshal(settings.Permissions, &global); err != nil {
			return fakeResponse{}, err
		}
		global["scope"] = "global"
		answer = map[string]any{"permissions": []any{map[string]any{"scope": "project"}, global}}
	default:
		return fakeResponse{}, fmt.Errorf("모르는 명령이다: %q", command)
	}
	stdout, err := json.Marshal(map[string]any{"status": "SUCCESS", "command": map[string]any{"data": answer}})
	return fakeResponse{Stdout: string(stdout)}, err
}

func emit(dir string, resp fakeResponse, project string) (int, error) {
	for _, c := range resp.Changes {
		if err := c.apply(project); err != nil {
			return 0, err
		}
	}
	stdout := resp.Stdout
	if resp.StructuredOutput != nil {
		wrapped, err := json.Marshal(map[string]any{"structured_output": resp.StructuredOutput})
		if err != nil {
			return 0, err
		}
		stdout = string(wrapped)
	}
	if resp.Child != nil {
		if err := startChild(dir, *resp.Child); err != nil {
			return 0, err
		}
	}
	fmt.Fprint(os.Stdout, stdout)
	fmt.Fprint(os.Stderr, resp.Stderr)
	if resp.Hang {
		return resp.ExitCode, stay(dir, "agy", resp.OnTerm)
	}
	return resp.ExitCode, writePID(dir, "agy")
}

// startChild는 자식을 띄우고, 자식이 SIGTERM을 다룰 준비를 마칠 때까지 기다린다.
func startChild(dir, onTerm string) error {
	child := exec.Command(os.Args[0])
	child.Env = append(os.Environ(), childEnv+"="+onTerm)
	child.Stdout, child.Stderr = os.Stdout, os.Stderr
	if err := child.Start(); err != nil {
		return err
	}
	for deadline := time.Now().Add(hangTime); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(dir, "child.pid")); err == nil {
			return nil
		}
	}
	return errors.New("자식이 준비되지 않았다")
}

// stay는 name.pid를 남기고 hangTime 동안 끝나지 않는다.
func stay(dir, name, onTerm string) error {
	terminated := make(chan os.Signal, 1)
	switch onTerm {
	case "ignore":
		signal.Ignore(syscall.SIGTERM)
		// Windows에서는 signal.Ignore를 해도 Ctrl+Break가 프로세스를 끝낸다.
		signal.Notify(make(chan os.Signal, 1), os.Interrupt)
	case "exit":
		signal.Notify(terminated, syscall.SIGTERM)
	}
	if err := writePID(dir, name); err != nil {
		return err
	}
	select {
	case <-terminated:
		return os.WriteFile(filepath.Join(dir, name+".terminated"), nil, 0o600)
	case <-time.After(hangTime):
		return nil
	}
}

func writePID(dir, name string) error {
	// 테스트가 쓰다 만 파일을 읽지 않게 이름을 나중에 붙인다.
	temp := filepath.Join(dir, name+".pid.tmp")
	if err := os.WriteFile(temp, []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		return err
	}
	return os.Rename(temp, filepath.Join(dir, name+".pid"))
}

func record(dir, name string) (int, callRecord, error) {
	wd, err := os.Getwd()
	if err != nil {
		return 0, callRecord{}, err
	}
	call := callRecord{Args: os.Args[1:], Dir: wd}
	for i := 0; i+1 < len(call.Args); i++ {
		var err error
		switch call.Args[i] {
		case "--agent":
			call.AgentDefinition, err = read(filepath.Join(wd, ".agents", "agents", call.Args[i+1]+".md"))
		case "--json-schema":
			call.Schema, err = read(call.Args[i+1])
		}
		if err != nil {
			return 0, callRecord{}, err
		}
	}
	for line := range strings.Lines(call.AgentDefinition) {
		if name, ok := strings.CutPrefix(strings.TrimSpace(line), "- 파일 목록: "); ok {
			if call.FileList, err = read(name); err != nil {
				return 0, callRecord{}, err
			}
		}
	}
	data, err := json.MarshalIndent(call, "", "  ")
	if err != nil {
		return 0, callRecord{}, err
	}

	for n := 1; ; n++ {
		f, err := os.OpenFile(filepath.Join(dir, fmt.Sprintf("%s-%d.json", name, n)), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return 0, callRecord{}, err
		}
		_, err = f.Write(data)
		return n, call, errors.Join(err, f.Close())
	}
}

func argument(name string) string {
	if i := slices.Index(os.Args, name); i >= 0 && i+1 < len(os.Args) {
		return os.Args[i+1]
	}
	return ""
}

func (c change) apply(root string) error {
	path := filepath.Join(root, filepath.FromSlash(c.Path))
	switch c.Op {
	case "write":
		return c.write(path)
	case "remove":
		return os.RemoveAll(path)
	case "link":
		if err := os.RemoveAll(path); err != nil {
			return err
		}
		return os.Symlink(c.Target, path)
	}
	return fmt.Errorf("모르는 op다: %q", c.Op)
}

func (c change) write(path string) error {
	before, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		return os.WriteFile(path, []byte(c.Content), 0o644)
	}
	if err != nil {
		return err
	}
	// 읽거나 쓸 수 없는 파일도 고칠 수 있게 권한을 잠시 푼다.
	if err := os.Chmod(path, 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(c.Content), 0o600); err != nil {
		return err
	}
	if c.KeepModTime {
		if err := os.Chtimes(path, time.Time{}, before.ModTime()); err != nil {
			return err
		}
	}
	return os.Chmod(path, before.Mode().Perm())
}

func read(path string) (string, error) {
	data, err := os.ReadFile(path)
	return string(data), err
}
