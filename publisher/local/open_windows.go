//go:build windows

package main

import (
	"path/filepath"
	"syscall"
	"unsafe"
)

func openBrowser(url string) {
	var dir [32768]uint16
	n, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&dir[0])), uintptr(len(dir)))
	if n == 0 || n >= uintptr(len(dir)) {
		return
	}
	proc := syscall.NewLazyDLL(filepath.Join(syscall.UTF16ToString(dir[:]), "shell32.dll")).NewProc("ShellExecuteW")
	verb, _ := syscall.UTF16PtrFromString("open")
	u, _ := syscall.UTF16PtrFromString(url)
	proc.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(u)), 0, 0, 1)
}
