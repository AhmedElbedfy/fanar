package service

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/eventlog"
	"golang.org/x/sys/windows/svc/mgr"
)

// account is the built-in LocalService account: no admin rights, no
// password, and only anonymous access to other PCs.
const account = `NT AUTHORITY\LocalService`

// IsService reports whether Windows started this process as a service.
func IsService() bool {
	ok, _ := svc.IsWindowsService()
	return ok
}

// DefaultData is the data folder of the service.
func DefaultData() string {
	base := os.Getenv("ProgramData")
	if base == "" {
		base = `C:\ProgramData`
	}
	return filepath.Join(base, "Fanar")
}

func admin() error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return errors.New("run this in a terminal opened with \"Run as administrator\"")
	}
	return nil
}

// Install copies fanar.exe to Program Files, makes the data folder that only
// SYSTEM, Administrators and LocalService can open, adds the service with
// automatic start and restart on failure, allows the port from the local
// subnet in Windows Firewall, and starts it.
func Install(o Options) (Installed, error) {
	if err := admin(); err != nil {
		return Installed{}, err
	}
	pf := os.Getenv("ProgramFiles")
	if pf == "" {
		pf = `C:\Program Files`
	}
	dst := filepath.Join(pf, "Fanar", "fanar.exe")
	if o.Data == "" {
		o.Data = DefaultData()
	}
	m, err := mgr.Connect()
	if err != nil {
		return Installed{}, err
	}
	defer m.Disconnect()
	if s, err := m.OpenService(Name); err == nil { // reinstall: stop it so the exe can be replaced
		if c, err := s.Config(); err == nil && fromInstaller(c.BinaryPathName) {
			s.Close()
			return Installed{}, errInstaller
		}
		err := stopAndWait(s)
		s.Close()
		if err != nil {
			return Installed{}, err
		}
	}
	if !strings.EqualFold(filepath.Clean(o.Exe), dst) {
		if err := copyFile(o.Exe, dst); err != nil {
			return Installed{}, fmt.Errorf("copying fanar.exe to %s: %w", dst, err)
		}
	}
	if err := os.MkdirAll(o.Data, 0o700); err != nil {
		return Installed{}, err
	}
	// Owners only: SYSTEM (S-1-5-18) and Administrators (S-1-5-32-544) full
	// control, LocalService (S-1-5-19) modify. No one else can read the keys.
	if out, err := exec.Command("icacls", o.Data, "/inheritance:r", "/grant:r",
		"*S-1-5-18:(OI)(CI)F", "*S-1-5-32-544:(OI)(CI)F", "*S-1-5-19:(OI)(CI)M").CombinedOutput(); err != nil {
		return Installed{}, fmt.Errorf("setting who can open %s: %v %s", o.Data, err, out)
	}
	args := []string{"-server", "-data", o.Data}
	s, err := m.OpenService(Name)
	if err == nil {
		c, _ := s.Config()
		c.BinaryPathName, c.StartType, c.ServiceStartName = quote(dst)+" "+strings.Join(quoteAll(args), " "), mgr.StartAutomatic, account
		err = s.UpdateConfig(c)
	} else {
		s, err = m.CreateService(Name, dst, mgr.Config{
			DisplayName:      "Fanar network monitor",
			Description:      "Checks the network and serves the Fanar window over HTTPS on the office network.",
			StartType:        mgr.StartAutomatic,
			ServiceStartName: account,
		}, args...)
	}
	if errors.Is(err, windows.ERROR_SERVICE_MARKED_FOR_DELETE) {
		return Installed{}, errPending
	}
	if err != nil {
		return Installed{}, fmt.Errorf("adding the service: %w", err)
	}
	defer s.Close()
	// Its own source in the Application log, so Event Viewer shows why it
	// stopped. Already there after a reinstall, which is fine.
	eventlog.InstallAsEventCreate(Name, eventlog.Error|eventlog.Warning|eventlog.Info)
	s.SetRecoveryActions([]mgr.RecoveryAction{{Type: mgr.ServiceRestart, Delay: 10 * time.Second}, {Type: mgr.ServiceRestart, Delay: time.Minute}}, 86400)
	firewall(o.Port)
	if err := s.Start(); err != nil {
		return Installed{}, fmt.Errorf("starting the service: %w", err)
	}
	return Installed{Exe: dst, Data: o.Data}, nil
}

// errPending is the plain answer when Windows has marked the service for
// deletion but can't finish yet.
var errPending = errors.New("Windows is still removing the old Fanar service. Close the Services window, Event Viewer and Task Manager, then try again. If it still says this, restart Windows")

// Uninstall stops and removes the service, its firewall rule and its event
// log source. The data folder stays. A service stuck in "Starting" that
// won't stop is ended, so Windows can finish removing it.
func Uninstall() error {
	if err := admin(); err != nil {
		return err
	}
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(Name)
	if err != nil {
		return errors.New("the Fanar service is not installed")
	}
	if c, err := s.Config(); err == nil && fromInstaller(c.BinaryPathName) {
		s.Close()
		return errInstaller
	}
	stopErr := stopAndWait(s)
	exec.Command("netsh", "advfirewall", "firewall", "delete", "rule", "name="+Name).Run()
	eventlog.Remove(Name)
	err = s.Delete()
	s.Close()
	if errors.Is(err, windows.ERROR_SERVICE_MARKED_FOR_DELETE) {
		return errPending
	}
	if err != nil {
		return err
	}
	if stopErr != nil {
		return fmt.Errorf("the service is marked for removal, but %w. Restart Windows to finish", stopErr)
	}
	// Windows removes it once nothing holds it open, such as the Services window.
	for range 10 {
		s2, err := m.OpenService(Name)
		if err != nil {
			return nil
		}
		s2.Close()
		time.Sleep(500 * time.Millisecond)
	}
	return errPending
}

// Start and Stop the installed service.
func Start() error { return control(func(s *mgr.Service) error { return s.Start() }) }
func Stop() error  { return control(stopAndWait) }

// Status says whether the service is installed and running.
func Status() (string, error) {
	m, err := mgr.Connect()
	if err != nil {
		return "", err
	}
	defer m.Disconnect()
	s, err := m.OpenService(Name)
	if err != nil {
		return "not installed", nil
	}
	defer s.Close()
	st, err := s.Query()
	if err != nil {
		return "", err
	}
	state := map[svc.State]string{svc.Running: "running", svc.Stopped: "stopped", svc.StartPending: "starting", svc.StopPending: "stopping"}[st.State]
	if st.ProcessId != 0 {
		state += fmt.Sprintf(" (process %d)", st.ProcessId)
	}
	return state, nil
}

// Report writes a line to the Application event log under the source
// Fanar, for a service that stops with an error. Best effort.
func Report(msg string) {
	if l, err := eventlog.Open(Name); err == nil {
		l.Error(1, msg)
		l.Close()
	}
}

// Run hands the process to Windows as the service. run gets a channel that
// closes when Windows asks the service to stop, and must return soon after.
func Run(run func(stop <-chan struct{}) error) error {
	return svc.Run(Name, handler(run))
}

type handler func(stop <-chan struct{}) error

func (h handler) Execute(_ []string, req <-chan svc.ChangeRequest, st chan<- svc.Status) (bool, uint32) {
	st <- svc.Status{State: svc.StartPending}
	stop := make(chan struct{})
	done := make(chan error, 1)
	go func() { done <- h(stop) }()
	st <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case err := <-done:
			if err != nil {
				Report("Fanar stopped: " + err.Error())
				return true, 1
			}
			return false, 0
		case c := <-req:
			switch c.Cmd {
			case svc.Interrogate:
				st <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				st <- svc.Status{State: svc.StopPending}
				close(stop)
				select {
				case <-done:
				case <-time.After(20 * time.Second):
				}
				return false, 0
			}
		}
	}
}

func control(fn func(*mgr.Service) error) error {
	if err := admin(); err != nil {
		return err
	}
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(Name)
	if err != nil {
		return errors.New("the Fanar service is not installed")
	}
	defer s.Close()
	return fn(s)
}

// stopAndWait asks the service to stop and waits up to 20 seconds. A
// service that doesn't stop, such as one stuck in "Starting" (which can't
// take a stop request), has its process ended.
func stopAndWait(s *mgr.Service) error {
	st, err := s.Query()
	if err != nil || st.State == svc.Stopped {
		return nil
	}
	if _, err := s.Control(svc.Stop); err == nil {
		for range 40 {
			if st, err = s.Query(); err != nil || st.State == svc.Stopped {
				return nil
			}
			time.Sleep(500 * time.Millisecond)
		}
	}
	if st, err = s.Query(); err != nil || st.State == svc.Stopped {
		return nil
	}
	if st.ProcessId == 0 || st.ProcessId == windows.GetCurrentProcessId() {
		return fmt.Errorf("the Fanar service did not stop (it is %s)", stateName(st.State))
	}
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, st.ProcessId)
	if err != nil {
		return fmt.Errorf("the Fanar service did not stop, and its process %d could not be ended: %w", st.ProcessId, err)
	}
	defer windows.CloseHandle(h)
	if err := windows.TerminateProcess(h, 1); err != nil {
		return fmt.Errorf("the Fanar service did not stop, and its process %d could not be ended: %w", st.ProcessId, err)
	}
	windows.WaitForSingleObject(h, 10000)
	return nil
}

func stateName(s svc.State) string {
	if n, ok := map[svc.State]string{svc.StartPending: "starting", svc.StopPending: "stopping", svc.Running: "running"}[s]; ok {
		return n
	}
	return "not stopped"
}

// firewall allows the port from the local subnet only, on domain and private
// networks. It replaces an older rule of the same name.
func firewall(port int) {
	if port == 0 {
		port = 8443
	}
	exec.Command("netsh", "advfirewall", "firewall", "delete", "rule", "name="+Name).Run()
	exec.Command("netsh", "advfirewall", "firewall", "add", "rule", "name="+Name, "dir=in", "action=allow",
		"protocol=TCP", "localport="+strconv.Itoa(port), "remoteip=localsubnet", "profile=domain,private").Run()
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".new"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

func quote(s string) string {
	if strings.ContainsAny(s, " \t") {
		return `"` + s + `"`
	}
	return s
}

func quoteAll(a []string) []string {
	out := make([]string, len(a))
	for i, s := range a {
		out[i] = quote(s)
	}
	return out
}
