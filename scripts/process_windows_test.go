package main

import (
	"syscall"
	"testing"
)

func processAlive(pid int) bool {
	process, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(process)
	event, _ := syscall.WaitForSingleObject(process, 0)
	return event == syscall.WAIT_TIMEOUT
}

func TestInterruptByCtrlBreak(t *testing.T) {
	// Ctrl+Break는 그룹 전체가 받으므로, agy와 자식은 이를 무시해 래퍼가 끝내야만 끝나게 한다.
	e := newEnv(t, encode(with(hanging, object{"on_term": "ignore", "child": "ignore"})))
	e.sysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
	r := e.start("design", e.project, "f1")
	e.waitForPID("agy")
	if ok, _, err := kernel32.NewProc("GenerateConsoleCtrlEvent").Call(
		syscall.CTRL_BREAK_EVENT, uintptr(r.cmd.Process.Pid)); ok == 0 {
		r.cmd.Process.Kill()
		r.cmd.Wait()
		t.Fatalf("Ctrl+Break를 보내지 못했다: %v", err)
	}
	checkInterrupted(t, r.wait())
	e.checkEnded("agy", "child")
}
