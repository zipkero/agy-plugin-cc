package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// tuningEnv는 테스트 실행 파일을 제한 시간을 바꾼 래퍼로 쓰게 한다. 빌드한 래퍼는 이 값을 모른다.
const tuningEnv = "AGY_WRAPPER_TEST_TUNING"

// tuning에서 비운 값은 기본값을 쓴다.
type tuning struct {
	Agy, Snapshot, Grace time.Duration
	// HangingFile은 읽기가 돌아오지 않는 파일의 이름이다.
	HangingFile string
}

func runTunedWrapper(value string) int {
	var tune tuning
	if err := json.Unmarshal([]byte(value), &tune); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 97
	}
	for limit, tuned := range map[*time.Duration]time.Duration{
		&agyLimit: tune.Agy, &snapshotLimit: tune.Snapshot, &terminationGrace: tune.Grace,
	} {
		if tuned != 0 {
			*limit = tuned
		}
	}
	openFile = func(name string) (*os.File, error) {
		if filepath.Base(name) == tune.HangingFile {
			select {}
		}
		return os.Open(name)
	}
	os.Unsetenv(tuningEnv)
	return run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
}

func (e *env) useFakeGit(settings ...string) {
	e.t.Helper()
	if err := os.Mkdir(filepath.Join(e.project, ".git"), 0o755); err != nil {
		e.t.Fatal(err)
	}
	e.path = fakeAgyDir + string(os.PathListSeparator) + fakeGitDir
	e.extraEnv = append(settings, "FAKE_GIT_DIR="+e.fake)
}

// pid는 가짜 프로세스가 남긴 번호를 읽는다. 아직 남기지 않았으면 0이다.
func (e *env) pid(name string) int {
	e.t.Helper()
	data, err := os.ReadFile(filepath.Join(e.fake, name+".pid"))
	if errors.Is(err, fs.ErrNotExist) {
		return 0
	}
	if err != nil {
		e.t.Fatal(err)
	}
	pid, err := strconv.Atoi(string(data))
	if err != nil {
		e.t.Fatal(err)
	}
	return pid
}

func (e *env) waitForPID(name string) {
	e.t.Helper()
	// Windows에서는 이름을 바꾸는 중인 파일을 열면 실패하므로, 읽지 않고 있는지만 본다.
	started := func() bool {
		_, err := os.Stat(filepath.Join(e.fake, name+".pid"))
		return err == nil
	}
	if !waitUntil(30*time.Second, started) {
		e.t.Fatalf("%s가 시작되지 않았다", name)
	}
}

// checkEnded는 이름이 names인 가짜 프로세스가 실행됐고 지금은 남지 않았는지 본다.
func (e *env) checkEnded(names ...string) {
	e.t.Helper()
	for _, name := range names {
		pid := e.pid(name)
		if pid == 0 {
			e.t.Errorf("%s가 실행되지 않았다", name)
			continue
		}
		// 부모를 잃은 프로세스는 끝난 뒤에도 운영체제가 거둘 때까지 잠깐 보인다.
		if !waitUntil(500*time.Millisecond, func() bool { return !processAlive(pid) }) {
			e.t.Errorf("%s가 남았다: %d", name, pid)
			if p, err := os.FindProcess(pid); err == nil {
				p.Kill()
			}
		}
	}
}

func with(base object, more object) object {
	full := object{}
	for _, fields := range []object{base, more} {
		for key, value := range fields {
			full[key] = value
		}
	}
	return full
}

var hanging = with(passing, object{"hang": true, "stderr": "agy 진행"})

func TestDefaultLimits(t *testing.T) {
	if agyLimit != 10*time.Minute || snapshotLimit != 2*time.Minute || terminationGrace != 5*time.Second {
		t.Errorf("기본 제한이 다르다: agy %v, 스냅샷 %v, 종료 대기 %v", agyLimit, snapshotLimit, terminationGrace)
	}
}

const agyTimeoutReasons = "- 시간 초과: agy가 0.05분 안에 끝나지 않아 종료했다\n  agy stderr:\n  agy 진행\n"

func TestAgyTimeout(t *testing.T) {
	const limit, grace = 3 * time.Second, time.Second
	for name, tc := range map[string]struct {
		response object
		ended    []string
		// ignores는 SIGTERM을 무시하는 프로세스가 있어 종료 대기를 다 쓰는지다.
		ignores bool
	}{
		"agy만":                {hanging, []string{"agy"}, false},
		"자식이 있음":              {with(hanging, object{"child": ""}), []string{"agy", "child"}, false},
		"SIGTERM을 무시함":        {with(hanging, object{"on_term": "ignore"}), []string{"agy"}, true},
		"자식만 SIGTERM을 무시함":    {with(hanging, object{"child": "ignore"}), []string{"agy", "child"}, true},
		"SIGTERM을 받고 정상으로 끝남": {with(hanging, object{"on_term": "exit"}), []string{"agy"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, encode(tc.response), passResponse)
			e.tuning = &tuning{Agy: limit, Grace: grace}
			start := time.Now()
			got := e.run("design", e.project, "f1")
			elapsed := time.Since(start)
			checkOutput(t, got, "VERDICT: BLOCKED\n\n이유:\n"+agyTimeoutReasons)
			e.checkEnded(tc.ended...)
			e.onlyCall()

			if elapsed < limit {
				t.Errorf("제한 전에 끝났다: %v", elapsed)
			}
			if runtime.GOOS == "windows" {
				t.Log("Windows에는 SIGTERM이 없어 종료 신호의 순서를 보지 않는다")
				return
			}
			if tc.ignores && elapsed < limit+grace {
				t.Errorf("종료 대기를 다 쓰지 않았다: %v", elapsed)
			}
			if tc.response["on_term"] == "exit" {
				if _, err := os.Stat(filepath.Join(e.fake, "agy.terminated")); err != nil {
					t.Errorf("agy가 SIGTERM을 받지 않았다: %v", err)
				}
			}
		})
	}
}

func TestTimeoutReportsChangedFiles(t *testing.T) {
	t.Parallel()
	e := newEnv(t, changing(hanging, writes("a.txt", "a")))
	e.tuning = &tuning{Agy: 3 * time.Second}
	checkOutput(t, e.runChangingProject("design", e.project, "f1"),
		changedReason+agyTimeoutReasons+"\n바뀐 파일:\n- 추가: a.txt\n")
	e.checkEnded("agy")
}

func TestEndsChildrenLeftByAgy(t *testing.T) {
	for name, tc := range map[string]struct {
		onTerm string
		tuning *tuning
	}{
		"SIGTERM으로 끝남": {"", nil},
		"SIGTERM을 무시함": {"ignore", &tuning{Grace: time.Second}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, encode(with(passing, object{"child": tc.onTerm})))
			e.tuning = tc.tuning
			checkOutput(t, e.run("design", e.project, "f1"), e.passOutput())
			e.checkEnded("agy", "child")
		})
	}
}

func TestSnapshotTimeout(t *testing.T) {
	const timeout = "시간 초과: 0.05분 안에 끝나지 않았다\n"
	const before = "- 검토 전 프로젝트 파일의 상태를 확인하지 못했다: " + timeout
	const after = "- 검토 뒤 프로젝트 파일의 상태를 확인하지 못해 바뀐 파일이 있는지 알 수 없다: " + timeout
	hangAt := func(n string) func(e *env) {
		return func(e *env) { e.useFakeGit("FAKE_GIT_HANG_AT=" + n) }
	}
	for name, tc := range map[string]struct {
		setup    func(e *env)
		response object
		want     string
		calls    int
		ended    []string
	}{
		"저장소를 확인하는 git이 멈춤": {hangAt("1"), passing, before, 0, []string{"git-1"}},
		"첫 스냅샷의 git이 멈춤":    {hangAt("2"), passing, before, 0, []string{"git-2"}},
		"둘째 스냅샷의 git이 멈춤":   {hangAt("3"), passing, after, 1, []string{"git-3"}},
		"둘을 합쳐야 제한을 넘김":     {func(e *env) { e.useFakeGit("FAKE_GIT_DELAY=2s") }, passing, before, 0, []string{"git-1", "git-2"}},
		"첫 스냅샷의 파일 읽기가 멈춤":  {func(e *env) { write(e.t, filepath.Join(e.project, "hang"), "a") }, passing, before, 0, nil},
		"둘째 스냅샷의 파일 읽기가 멈춤": {func(e *env) {}, with(passing, object{"changes": []object{writes("hang", "a")}}), after, 1, nil},
		"agy도 실패함":          {hangAt("3"), object{"exit_code": 3}, after + "- agy가 exit code 3로 끝났다\n", 1, []string{"git-3"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, encode(tc.response))
			tc.setup(e)
			e.tuning = &tuning{Snapshot: 3 * time.Second, Grace: time.Second, HangingFile: "hang"}
			checkOutput(t, e.runChangingProject("design", e.project, "f1"), "VERDICT: BLOCKED\n\n이유:\n"+tc.want)
			e.checkEnded(tc.ended...)
			if n := len(e.calls()); n != tc.calls {
				t.Errorf("agy를 %d번 실행했다, %d번이어야 한다", n, tc.calls)
			}
		})
	}
}

func checkInterrupted(t *testing.T, got outcome) {
	t.Helper()
	if got.exitCode != 1 || got.stdout != "" {
		t.Errorf("exit code = %d, stdout = %q", got.exitCode, got.stdout)
	}
	if !strings.Contains(got.stderr, "중단돼") {
		t.Errorf("stderr에 중단됐다는 말이 없다: %q", got.stderr)
	}
}

func TestInterrupt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows에는 다른 프로세스에 SIGTERM, SIGINT, SIGHUP을 보내는 기능이 없다. 중단은 TestInterruptByCtrlBreak이 본다")
	}
	quickKill := &tuning{Grace: time.Second}
	hangAt := func(n string) func(e *env) {
		return func(e *env) { e.useFakeGit("FAKE_GIT_HANG_AT=" + n) }
	}
	for name, tc := range map[string]struct {
		signal   syscall.Signal
		setup    func(e *env)
		response object
		tuning   *tuning
		// ready가 시작되면 신호를 보낸다.
		ready string
		ended []string
	}{
		"SIGTERM":            {syscall.SIGTERM, nil, with(hanging, object{"child": ""}), nil, "agy", []string{"agy", "child"}},
		"SIGINT":             {syscall.SIGINT, nil, with(hanging, object{"child": ""}), nil, "agy", []string{"agy", "child"}},
		"SIGHUP":             {syscall.SIGHUP, nil, with(hanging, object{"child": ""}), nil, "agy", []string{"agy", "child"}},
		"SIGTERM을 무시하는 agy":  {syscall.SIGTERM, nil, with(hanging, object{"on_term": "ignore", "child": "ignore"}), quickKill, "agy", []string{"agy", "child"}},
		"신호를 받고 PASS로 끝남":    {syscall.SIGTERM, nil, with(hanging, object{"on_term": "exit"}), nil, "agy", []string{"agy"}},
		"agy가 끝난 뒤 자식을 정리함":  {syscall.SIGTERM, nil, with(passing, object{"child": "ignore"}), quickKill, "agy", []string{"agy", "child"}},
		"첫 스냅샷":              {syscall.SIGTERM, hangAt("2"), passing, quickKill, "git-2", []string{"git-2"}},
		"PASS가 나온 뒤의 둘째 스냅샷": {syscall.SIGTERM, hangAt("3"), passing, quickKill, "git-3", []string{"agy", "git-3"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, encode(tc.response))
			if tc.setup != nil {
				tc.setup(e)
			}
			e.tuning = tc.tuning
			r := e.start("design", e.project, "f1")
			e.waitForPID(tc.ready)
			if err := r.cmd.Process.Signal(tc.signal); err != nil {
				t.Fatal(err)
			}
			checkInterrupted(t, r.wait())
			e.checkEnded(tc.ended...)
		})
	}
}

// 금방 끝나는 프로세스는 묶음에 넣거나 끝내려 할 때 이미 없는 경우가 있다.
func TestShortLivedCommands(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FAKE_GIT_DIR", dir)
	for i := range 100 {
		if err := os.RemoveAll(filepath.Join(dir, "git-1.pid")); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(filepath.Join(fakeGitDir, "git"+exeSuffix()))
		stdout, stderr, err := runCommand(t.Context(), cmd)
		if err != nil || stdout != "features/f1/design.md\x00features/f1/spec.md\x00" {
			t.Fatalf("%d번째: err = %v, stdout = %q, stderr = %q", i+1, err, stdout, stderr)
		}
	}
	for i := range 20 {
		cmd := exec.Command(filepath.Join(fakeAgyDir, "agy"+exeSuffix()))
		cmd.Env = append(cmd.Environ(), "FAKE_AGY_DIR=")
		_, stderr, err := runCommand(t.Context(), cmd)
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.ExitCode() != 97 || !strings.Contains(stderr, "FAKE_AGY_DIR이 없다") {
			t.Fatalf("%d번째: err = %v, stderr = %q", i+1, err, stderr)
		}
	}
}

func TestKillingWrapperEndsGroup(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("macOS에는 래퍼와 함께 끝나는 프로세스 묶음이 없다")
	}
	e := newEnv(t, encode(with(hanging, object{"child": ""})))
	r := e.start("design", e.project, "f1")
	e.waitForPID("agy")
	if err := r.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	r.cmd.Wait()
	e.checkEnded("agy", "child")
}
