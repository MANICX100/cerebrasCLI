package main

import (
	"golang.org/x/sys/windows"
	"testing"
	"unsafe"
)

func resources(t *testing.T) int {
	var count uint32
	ok, _, err := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetProcessHandleCount").Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&count)))
	if ok == 0 {
		t.Fatal(err)
	}
	return int(count)
}
