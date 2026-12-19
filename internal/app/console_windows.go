package app

import (
	"os"

	"golang.org/x/sys/windows"
)

// console makes "fanar service ..." and "fanar user ..." print in the
// terminal they were typed in. fanar.exe is built as a window app, so
// Windows gives it no console of its own. When its output is piped (as with
// "| Out-Host" in PowerShell, which also makes PowerShell wait for it) there
// is nothing to do.
var attach = windows.NewLazySystemDLL("kernel32.dll").NewProc("AttachConsole")

func console() {
	if h, err := windows.GetStdHandle(windows.STD_OUTPUT_HANDLE); err == nil && h != 0 && h != windows.InvalidHandle {
		return
	}
	const attachParent = ^uintptr(0) // ATTACH_PARENT_PROCESS
	if r, _, _ := attach.Call(attachParent); r == 0 {
		return
	}
	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout, os.Stderr = f, f
	}
}
