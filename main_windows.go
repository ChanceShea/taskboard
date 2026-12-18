package main

import (
	"os"
	"syscall"
	"unsafe"
)

func checkDirWritable(dir string) error {
	f, err := os.CreateTemp(dir, ".taskboard-write-test-*")
	if err != nil {
		return err
	}
	name := f.Name()
	if err := f.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	return os.Remove(name)
}

func showError(message string) {
	user32 := syscall.NewLazyDLL("user32.dll")
	proc := user32.NewProc("MessageBoxW")
	text, err1 := syscall.UTF16PtrFromString(message)
	title, err2 := syscall.UTF16PtrFromString("任务看板")
	if err1 != nil || err2 != nil {
		return
	}
	proc.Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), uintptr(0x10))
}
