package service

import (
	"runtime"
	"strings"
	"testing"
)

func TestOtherSystemsSayWhatToDo(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Windows service needs an admin terminal to test")
	}
	if _, err := Install(Options{}); err == nil || !strings.Contains(err.Error(), "fanar -server") {
		t.Errorf("install: %v", err)
	}
	if IsService() {
		t.Error("not a service here")
	}
	if DefaultData() == "" {
		t.Error("no data folder")
	}
}

func TestServiceFromTheInstaller(t *testing.T) {
	for path, want := range map[string]bool{
		`"C:\Program Files\Fanar\Server\fanar.exe" -server -data "C:\ProgramData\Fanar"`: true,
		`"c:\program files\fanar\server\FANAR.EXE" -server`:                              true,
		`"C:\Program Files\Fanar\fanar.exe" -server -data C:\ProgramData\Fanar`:          false, // fanar service install
		`D:\Tools\fanar.exe -server`:                                                     false,
	} {
		if got := fromInstaller(path); got != want {
			t.Errorf("%s: got %v", path, got)
		}
	}
}
