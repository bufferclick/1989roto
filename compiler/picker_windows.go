//go:build windows

// Only Windows system DLLs and standard picker dialogs. No scripts, network, or game process access.
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

func isLink(i os.FileInfo) bool {
	d, _ := i.Sys().(*syscall.Win32FileAttributeData)
	return i.Mode()&os.ModeSymlink != 0 || d != nil && d.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
}
func systemDLL(name string) *syscall.LazyDLL {
	var path [32768]uint16
	n, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&path[0])), uintptr(len(path)))
	if n == 0 || n >= uintptr(len(path)) {
		panic("Windows system directory unavailable")
	}
	return syscall.NewLazyDLL(filepath.Join(syscall.UTF16ToString(path[:]), name))
}

var shell = systemDLL("shell32.dll")
var com = systemDLL("ole32.dll")
var dialog = systemDLL("comdlg32.dll")
var user32 = systemDLL("user32.dll")

func wide(s string) *uint16 {
	p, e := syscall.UTF16PtrFromString(s)
	if e != nil {
		panic(e)
	}
	return p
}
func message(s string, flags uintptr) {
	user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(wide(s))), uintptr(unsafe.Pointer(wide("1989 / ROTO compiler"))), flags)
}
func report(s string) { message(s, 0x10) }

type browseInfo struct {
	owner, root     uintptr
	display, title  *uint16
	flags           uint32
	callback, param uintptr
	image           int32
}
type openFileName struct {
	size                uint32
	owner, instance     uintptr
	filter, custom      *uint16
	maxCustom, index    uint32
	file                *uint16
	maxFile             uint32
	fileTitle           *uint16
	maxTitle            uint32
	initial, title      *uint16
	flags               uint32
	offset, extension   uint16
	defExt              *uint16
	data, hook          uintptr
	template            *uint16
	reserved            uintptr
	dwReserved, flagsEx uint32
}

func pick() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := com.NewProc("CoInitializeEx").Call(0, 2)
	if int32(hr) < 0 {
		return errors.New("could not initialize Windows dialogs")
	}
	defer com.NewProc("CoUninitialize").Call()
	var display [260]uint16
	bi := browseInfo{display: &display[0], title: wide("Select the folder containing roto.json and overlay/"), flags: 0x41}
	pid, _, _ := shell.NewProc("SHBrowseForFolderW").Call(uintptr(unsafe.Pointer(&bi)))
	if pid == 0 {
		return nil
	}
	defer com.NewProc("CoTaskMemFree").Call(pid)
	var buf [32768]uint16
	ok, _, _ := shell.NewProc("SHGetPathFromIDListEx").Call(pid, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0)
	if ok == 0 {
		return errors.New("choose a local filesystem folder")
	}
	source := syscall.UTF16ToString(buf[:])
	var out [32768]uint16
	copy(out[:], utf16.Encode([]rune(filepath.Base(source)+".roto")))
	filter := utf16.Encode([]rune("ROTO packages (*.roto)\x00*.roto\x00\x00"))
	of := openFileName{filter: &filter[0], index: 1, file: &out[0], maxFile: uint32(len(out)), initial: wide(filepath.Dir(source)), title: wide("Save a new ROTO package"), flags: 0x800 | 0x8, defExt: wide("roto")}
	of.size = uint32(unsafe.Sizeof(of))
	ok, _, _ = dialog.NewProc("GetSaveFileNameW").Call(uintptr(unsafe.Pointer(&of)))
	if ok == 0 {
		code, _, _ := dialog.NewProc("CommDlgExtendedError").Call()
		if code != 0 {
			return fmt.Errorf("save dialog error %x", code)
		}
		return nil
	}
	dest := syscall.UTF16ToString(out[:])
	n, err := compile(source, dest)
	if err != nil {
		return err
	}
	message(fmt.Sprintf("Compiled %d file(s).\n%s", n, dest), 0x40)
	return nil
}
