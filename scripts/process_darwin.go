package main

import (
	"os/exec"
	"syscall"
)

// processGroup은 cmd와 그 자식이 든 프로세스 그룹이다.
type processGroup struct{ id int }

// startGroup은 cmd를 새 프로세스 묶음으로 시작한다.
func startGroup(cmd *exec.Cmd) (*processGroup, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &processGroup{id: cmd.Process.Pid}, nil
}

// end는 묶음에 남은 프로세스를 모두 끝낸다.
func (g *processGroup) end() {
	if !g.signal(syscall.SIGTERM) || waitUntil(terminationGrace, g.gone) {
		return
	}
	g.signal(syscall.SIGKILL)
	waitUntil(terminationGrace, g.gone)
}

func (g *processGroup) gone() bool {
	return !g.signal(0)
}

// signal은 신호를 받은 프로세스가 있는지 돌려준다. 끝난 프로세스만 남은 그룹에서는 kill이 EPERM을 낸다.
func (g *processGroup) signal(sig syscall.Signal) bool {
	return syscall.Kill(-g.id, sig) == nil
}
