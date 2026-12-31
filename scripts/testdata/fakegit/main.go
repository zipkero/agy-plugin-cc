// Command fakegit는 정해 준 목록을 내거나 멈추는 가짜 git이다.
//
// 환경 변수를 쓴다.
//   - FAKE_GIT_DIR: git.pid를 남기는 폴더
//   - FAKE_GIT_HANG: 있으면 SIGTERM을 무시하고 멈춘다
package main

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

func main() {
	if err := respond(); err != nil {
		fmt.Fprintf(os.Stderr, "fakegit: %v\n", err)
		os.Exit(97)
	}
}

func respond() error {
	dir := os.Getenv("FAKE_GIT_DIR")
	if dir == "" {
		return errors.New("FAKE_GIT_DIR이 없다")
	}
	hang := os.Getenv("FAKE_GIT_HANG") != ""
	if hang {
		signal.Ignore(syscall.SIGTERM)
	}
	// 테스트가 쓰다 만 파일을 읽지 않게 이름을 나중에 붙인다.
	temp := filepath.Join(dir, "git.tmp")
	if err := os.WriteFile(temp, []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		return err
	}
	if err := os.Rename(temp, filepath.Join(dir, "git.pid")); err != nil {
		return err
	}
	if hang {
		time.Sleep(time.Minute)
	}
	fmt.Print("features/f1/design.md\x00features/f1/spec.md\x00")
	return nil
}
