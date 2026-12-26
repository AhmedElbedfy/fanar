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

func TestSystemdService(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has its own service")
	}
	t.Setenv("FANAR_SERVICE", "")
	if err := Run(func(<-chan struct{}) error { t.Error("ran outside systemd"); return nil }); err == nil {
		t.Error("Run outside systemd should say what to do")
	}
	t.Setenv("FANAR_SERVICE", "systemd")
	if !IsService() {
		t.Fatal("FANAR_SERVICE=systemd is the unit")
	}
	if err := Run(func(stop <-chan struct{}) error { return nil }); err != nil {
		t.Errorf("Run: %v", err)
	}
}

func TestAsDataOwnerLeavesOthersAlone(t *testing.T) {
	// As a normal account, or on a folder that isn't there, nothing changes.
	if err := AsDataOwner(t.TempDir()); err != nil {
		t.Error(err)
	}
	if err := AsDataOwner("/no/such/folder"); err != nil {
		t.Error(err)
	}
}

func TestHint(t *testing.T) {
	t.Setenv("FANAR_CONTAINER", "docker")
	if h := Hint("setup-info"); !strings.HasPrefix(h, "docker exec fanar fanar setup-info") {
		t.Errorf("container: %q", h)
	}
	t.Setenv("FANAR_CONTAINER", "")
	t.Setenv("FANAR_SERVICE", "systemd")
	if h := Hint("setup-info"); runtime.GOOS == "linux" && h != "sudo fanar-server info" {
		t.Errorf("systemd: %q", h)
	}
}
