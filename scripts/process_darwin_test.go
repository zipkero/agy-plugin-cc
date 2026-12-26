package main

import (
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func processAlive(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}

// Windows의 자식은 JOB_OBJECT_LIMIT_BREAKAWAY_OK를 주지 않은 Job Object를 빠져나가지 못해, 이 상황을 만들 수 없다.
func TestDoesNotWaitForEscapedProcess(t *testing.T) {
	defer func(grace time.Duration) { terminationGrace = grace }(terminationGrace)
	terminationGrace = 500 * time.Millisecond

	// set -m은 자식을 다른 프로세스 그룹에 넣는다. 자식은 stdout을 연 채 남는다.
	start := time.Now()
	stdout, stderr, err := runCommand(t.Context(), exec.Command("/bin/sh", "-c", "set -m; /bin/sleep 20 & echo $!"))
	elapsed := time.Since(start)
	pid, parseErr := strconv.Atoi(strings.TrimSpace(stdout))
	if err != nil || parseErr != nil {
		t.Fatalf("err = %v, stdout = %q, stderr = %q", err, stdout, stderr)
	}
	if !processAlive(pid) {
		t.Error("자식이 묶음을 빠져나가지 않아 확인할 수 없다")
	}
	syscall.Kill(pid, syscall.SIGKILL)
	if elapsed > 10*time.Second {
		t.Errorf("빠져나간 자식을 %v 동안 기다렸다", elapsed)
	}
}
