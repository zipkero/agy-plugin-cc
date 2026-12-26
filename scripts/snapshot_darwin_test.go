package main

import (
	"os"
	"testing"
)

func denyRead(t *testing.T, name string) {
	t.Helper()
	if err := os.Chmod(name, 0); err != nil {
		t.Fatal(err)
	}
}
