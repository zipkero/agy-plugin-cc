package main

import (
	"errors"
	"fmt"
	"os/exec"
	"syscall"
	"time"
	"unsafe"
)

var (
	kernel32                  = syscall.NewLazyDLL("kernel32.dll")
	createJobObject           = kernel32.NewProc("CreateJobObjectW")
	setInformationJobObject   = kernel32.NewProc("SetInformationJobObject")
	queryInformationJobObject = kernel32.NewProc("QueryInformationJobObject")
	assignProcessToJobObject  = kernel32.NewProc("AssignProcessToJobObject")
	terminateJobObject        = kernel32.NewProc("TerminateJobObject")
)

const (
	jobObjectBasicAccountingInformation = 1
	jobObjectExtendedLimitInformation   = 9
	jobObjectLimitKillOnJobClose        = 0x2000

	// 끝나는 중인 프로세스는 job에 넣지 못하는데 아직 끝났다고 보이지도 않는 틈이 있다.
	exitingProcessWait = time.Second
)

// jobLimits는 JOBOBJECT_EXTENDED_LIMIT_INFORMATION이다.
type jobLimits struct {
	perProcessUserTimeLimit int64
	perJobUserTimeLimit     int64
	limitFlags              uint32
	minimumWorkingSetSize   uintptr
	maximumWorkingSetSize   uintptr
	activeProcessLimit      uint32
	affinity                uintptr
	priorityClass           uint32
	schedulingClass         uint32
	ioCounters              [6]uint64
	processMemoryLimit      uintptr
	jobMemoryLimit          uintptr
	peakProcessMemoryUsed   uintptr
	peakJobMemoryUsed       uintptr
}

// jobAccounting은 JOBOBJECT_BASIC_ACCOUNTING_INFORMATION이다.
type jobAccounting struct {
	times                    [4]int64
	totalPageFaultCount      uint32
	totalProcesses           uint32
	activeProcesses          uint32
	totalTerminatedProcesses uint32
}

// processGroup은 cmd와 그 자식이 든 Job Object다.
type processGroup struct{ job syscall.Handle }

// startGroup은 cmd를 새 프로세스 묶음으로 시작한다.
func startGroup(cmd *exec.Cmd) (*processGroup, error) {
	job, err := newJob()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		syscall.CloseHandle(job)
		return nil, err
	}
	var assignErr error
	if err := cmd.Process.WithHandle(func(process uintptr) {
		assignErr = assign(job, syscall.Handle(process))
	}); err != nil {
		assignErr = err
	}
	if assignErr != nil {
		killErr := cmd.Process.Kill()
		if killErr == nil {
			cmd.Wait()
		}
		syscall.CloseHandle(job)
		return nil, errors.Join(assignErr, killErr)
	}
	return &processGroup{job: job}, nil
}

func newJob() (syscall.Handle, error) {
	r, _, err := createJobObject.Call(0, 0)
	if r == 0 {
		return 0, fmt.Errorf("Job Object를 만들지 못했다: %w", err)
	}
	job := syscall.Handle(r)
	limits := jobLimits{limitFlags: jobObjectLimitKillOnJobClose}
	if r, _, err := setInformationJobObject.Call(uintptr(job), jobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), unsafe.Sizeof(limits)); r == 0 {
		syscall.CloseHandle(job)
		return 0, fmt.Errorf("Job Object를 설정하지 못했다: %w", err)
	}
	return job, nil
}

// assign은 process를 job에 넣는다. 넣기 전에 이미 끝난 프로세스는 넣지 않아도 성공으로 본다.
func assign(job, process syscall.Handle) error {
	r, _, err := assignProcessToJobObject.Call(uintptr(job), uintptr(process))
	if r != 0 {
		return nil
	}
	if event, _ := syscall.WaitForSingleObject(process, uint32(exitingProcessWait.Milliseconds())); event == syscall.WAIT_OBJECT_0 {
		return nil
	}
	return fmt.Errorf("프로세스를 Job Object에 넣지 못했다: %w", err)
}

// end는 묶음에 남은 프로세스를 모두 끝낸다.
func (g *processGroup) end() {
	terminateJobObject.Call(uintptr(g.job), 1)
	// TerminateJobObject는 프로세스가 끝나기를 기다리지 않는다.
	waitUntil(terminationGrace, g.gone)
	syscall.CloseHandle(g.job)
}

func (g *processGroup) gone() bool {
	var info jobAccounting
	r, _, _ := queryInformationJobObject.Call(uintptr(g.job), jobObjectBasicAccountingInformation,
		uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info), 0)
	return r == 0 || info.activeProcesses == 0
}
