// Command fakegit는 정해 준 목록을 내고, 정해 준 호출에서 느려지거나 멈추는 가짜 git이다.
//
// 환경 변수를 쓴다.
//   - FAKE_GIT_DIR: 호출마다 git-<n>.pid를 남기는 폴더
//   - FAKE_GIT_DELAY: 호출마다 끝나기 전에 기다리는 시간
//   - FAKE_GIT_HANG_AT: SIGTERM을 무시하고 멈출 호출의 번호
package main

import (
	"errors"
	"fmt"
	"io/fs"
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
	n := 1
	for ; ; n++ {
		_, err := os.Stat(pidFile(dir, n))
		if errors.Is(err, fs.ErrNotExist) {
			break
		}
		if err != nil {
			return err
		}
	}
	hang := os.Getenv("FAKE_GIT_HANG_AT") == strconv.Itoa(n)
	if hang {
		signal.Ignore(syscall.SIGTERM)
	}
	// 테스트가 쓰다 만 파일을 읽지 않게 이름을 나중에 붙인다.
	temp := filepath.Join(dir, "git.tmp")
	if err := os.WriteFile(temp, []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		return err
	}
	if err := os.Rename(temp, pidFile(dir, n)); err != nil {
		return err
	}
	if hang {
		time.Sleep(time.Minute)
	}
	if delay := os.Getenv("FAKE_GIT_DELAY"); delay != "" {
		d, err := time.ParseDuration(delay)
		if err != nil {
			return err
		}
		time.Sleep(d)
	}
	fmt.Print("features/f1/design.md\x00features/f1/spec.md\x00")
	return nil
}

func pidFile(dir string, n int) string {
	return filepath.Join(dir, fmt.Sprintf("git-%d.pid", n))
}
