package main

import (
	"syscall"
	"testing"
	"unsafe"
)

// denyRead는 name의 내용을 읽을 수 없게 한다. Windows의 os.Chmod는 읽기를 막지 못한다.
func denyRead(t *testing.T, name string) {
	t.Helper()
	const (
		// 모든 사용자에게 내용 읽기(FILE_READ_DATA)만 막고 나머지는 허용한다.
		descriptor              = "D:P(D;;0x1;;;WD)(A;;FA;;;WD)"
		sddlRevision1           = 1
		daclSecurityInformation = 4
	)
	text, err := syscall.UTF16PtrFromString(descriptor)
	if err != nil {
		t.Fatal(err)
	}
	path, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		t.Fatal(err)
	}
	advapi32 := syscall.NewLazyDLL("advapi32.dll")
	var security syscall.Handle
	if r, _, err := advapi32.NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW").Call(
		uintptr(unsafe.Pointer(text)), sddlRevision1, uintptr(unsafe.Pointer(&security)), 0); r == 0 {
		t.Fatalf("권한 설명을 읽지 못했다: %v", err)
	}
	defer syscall.LocalFree(security)
	if r, _, err := advapi32.NewProc("SetFileSecurityW").Call(
		uintptr(unsafe.Pointer(path)), daclSecurityInformation, uintptr(security)); r == 0 {
		t.Fatalf("파일 권한을 바꾸지 못했다: %v", err)
	}
}
