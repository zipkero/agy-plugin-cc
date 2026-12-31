package main

import (
	"strings"
	"testing"
)

func TestExplainDoesNotRunOnWindows(t *testing.T) {
	e := newEnv(t, passResponse)
	e.useFakeGit()
	e.stdin = strings.NewReader("MODEL:\n대상\n")
	got := e.run("explain", e.project, "--input")
	checkOutput(t, got, "EXPLAIN: FAILED\n\n이유:\n- macOS만 지원한다. Windows에서 agy의 샌드박스가 프로젝트에 쓰는 것을 막는지 확인하지 않았다\n")
	if n := len(e.calls()) + len(e.commands()); n != 0 {
		t.Errorf("agy를 %d번 실행했다", n)
	}
	if e.pid("git-1") != 0 {
		t.Error("git을 실행했다")
	}
}
