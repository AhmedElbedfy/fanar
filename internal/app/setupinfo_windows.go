package app

import (
	"os"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var messageBoxW = windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW")

// messageBox shows text in a Windows message box, on top of other windows.
func messageBox(title, text string, bad bool) bool {
	t, err1 := syscall.UTF16PtrFromString(text)
	c, err2 := syscall.UTF16PtrFromString(title)
	if err1 != nil || err2 != nil {
		return false
	}
	flags := uintptr(0x40 | 0x10000 | 0x40000) // MB_ICONINFORMATION | MB_SETFOREGROUND | MB_TOPMOST
	if bad {
		flags = 0x30 | 0x10000 | 0x40000 // MB_ICONWARNING
	}
	r, _, _ := messageBoxW.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), flags)
	return r != 0
}

// elevate starts "fanar setup-info" again as an administrator. Windows asks
// the person first (UAC); a no comes back as an error.
func elevate(args []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = syscall.EscapeArg(a)
	}
	verb, _ := syscall.UTF16PtrFromString("runas")
	file, _ := syscall.UTF16PtrFromString(exe)
	params, _ := syscall.UTF16PtrFromString("setup-info " + strings.Join(quoted, " "))
	return windows.ShellExecute(0, verb, file, params, nil, windows.SW_SHOWNORMAL)
}
