package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"
)

// 테스트만 이 값을 바꾼다.
var (
	agyLimit = 10 * time.Minute
	// lookupLimit은 agy를 실행하기 전에 프로젝트의 파일 목록이나 git 폴더를 찾는 시간이다.
	lookupLimit = 2 * time.Minute
	// terminationGrace는 끝내라고 한 프로세스가 끝나기를 기다리는 시간이다.
	terminationGrace = 5 * time.Second
)

// runCommand는 cmd를 프로세스 묶음으로 실행하고, cmd가 끝나거나 ctx가 끝나면 묶음에 남은 프로세스를 모두 끝낸다.
// ctx 때문에 끝냈으면 그때까지 나온 출력과 ctx.Err()를 돌려준다.
func runCommand(ctx context.Context, cmd *exec.Cmd) (stdout, stderr string, err error) {
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	// cmd에 버퍼를 바로 주면 Wait가 출력을 물려받은 자식까지 기다려, cmd가 끝난 때를 알 수 없다.
	out, err := newCapture()
	if err != nil {
		return "", "", err
	}
	errOut, err := newCapture()
	if err != nil {
		out.w.Close()
		return "", "", err
	}
	cmd.Stdout, cmd.Stderr = out.w, errOut.w
	group, err := startGroup(cmd)
	out.w.Close()
	errOut.w.Close()
	if err != nil {
		return "", "", err
	}

	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case err = <-exited:
	case <-ctx.Done():
		err = ctx.Err()
	}
	group.end()

	// 묶음에서 빠져나간 프로세스가 출력을 열어 두고 있어도 끝없이 기다리지 않는다.
	drain, cancel := context.WithTimeout(context.Background(), terminationGrace)
	defer cancel()
	return out.text(drain), errOut.text(drain), err
}

// capture는 프로세스가 w에 쓴 출력을 모은다. 읽는 goroutine은 w를 물려받은 프로세스가 모두 끝나면 끝난다.
type capture struct {
	w      *os.File
	closed chan struct{}
	mu     sync.Mutex
	data   bytes.Buffer
}

func newCapture() (*capture, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	c := &capture{w: w, closed: make(chan struct{})}
	go func() {
		defer close(c.closed)
		defer r.Close()
		io.Copy(c, r)
	}()
	return c, nil
}

func (c *capture) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.data.Write(p)
}

// text는 출력이 닫히거나 ctx가 끝날 때까지 나온 출력을 돌려준다.
func (c *capture) text(ctx context.Context) string {
	select {
	case <-c.closed:
	case <-ctx.Done():
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.data.String()
}

// waitUntil은 done이 참이 되거나 limit이 지날 때까지 기다리고, 마지막 done의 값을 돌려준다.
func waitUntil(limit time.Duration, done func() bool) bool {
	for deadline := time.Now().Add(limit); !done(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			return false
		}
	}
	return true
}
