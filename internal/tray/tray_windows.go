package tray

import (
	"embed"
	"fanar/internal/core"
	"fanar/internal/monitor"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"unsafe"
)

//go:embed icons
var trayFS embed.FS

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pRegisterClass   = user32.NewProc("RegisterClassExW")
	pCreateWindow    = user32.NewProc("CreateWindowExW")
	pDefWindowProc   = user32.NewProc("DefWindowProcW")
	pGetMessage      = user32.NewProc("GetMessageW")
	pTranslate       = user32.NewProc("TranslateMessage")
	pDispatch        = user32.NewProc("DispatchMessageW")
	pPostQuit        = user32.NewProc("PostQuitMessage")
	pPostMessage     = user32.NewProc("PostMessageW")
	pRegisterMessage = user32.NewProc("RegisterWindowMessageW")
	pCreateMenu      = user32.NewProc("CreatePopupMenu")
	pAppendMenu      = user32.NewProc("AppendMenuW")
	pTrackMenu       = user32.NewProc("TrackPopupMenu")
	pDestroyMenu     = user32.NewProc("DestroyMenu")
	pDefaultItem     = user32.NewProc("SetMenuDefaultItem")
	pCursorPos       = user32.NewProc("GetCursorPos")
	pForeground      = user32.NewProc("SetForegroundWindow")
	pMetrics         = user32.NewProc("GetSystemMetrics")
	pIconFromRes     = user32.NewProc("CreateIconFromResourceEx")
	pMessageBox      = user32.NewProc("MessageBoxW")
	pNotifyIcon      = shell32.NewProc("Shell_NotifyIconW")
	pShellExecute    = shell32.NewProc("ShellExecuteW")
	pGetModule       = kernel32.NewProc("GetModuleHandleW")
)

const (
	wmDestroy      = 0x0002
	wmClose        = 0x0010
	wmQueryEnd     = 0x0011
	wmEndSession   = 0x0016
	wmLButtonUp    = 0x0202
	wmRButtonUp    = 0x0205
	wmTray         = 0x8001
	ninBalloonUser = 0x0405

	nifMessage, nifIcon, nifTip, nifInfo = 1, 2, 4, 0x10
	nimAdd, nimModify, nimDelete         = 0, 1, 2
)

type notifyIconData struct {
	Size            uint32
	Wnd             uintptr
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            uintptr
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	Version         uint32
	InfoTitle       [64]uint16
	InfoFlags       uint32
	GUID            [16]byte
	BalloonIcon     uintptr
}

type wndClass struct {
	Size, Style                        uint32
	WndProc                            uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
	IconSm                             uintptr
}

type point struct{ X, Y int32 }

type message struct {
	Wnd     uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

func u16p(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

// put copies s into a fixed field, always leaving the closing zero.
func put(dst []uint16, s string) {
	clear(dst)
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return
	}
	if len(u) > len(dst) {
		u = append(u[:len(dst)-2:len(dst)-2], '…', 0)
	}
	copy(dst, u)
}

type Tray struct {
	mu    sync.Mutex
	nid   notifyIconData
	icons map[string]uintptr
	big   map[string]uintptr
	ready bool
}

var tray = &Tray{icons: map[string]uintptr{}, big: map[string]uintptr{}}

func loadIcon(color string, want int) uintptr {
	size := 64
	for _, s := range []int{16, 20, 24, 32, 48} {
		if s >= want {
			size = s
			break
		}
	}
	b, err := trayFS.ReadFile("icons/" + color + "-" + core.Itoa(size) + ".png")
	if err != nil || len(b) == 0 {
		return 0
	}
	h, _, _ := pIconFromRes.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 1, 0x00030000, uintptr(want), uintptr(want), 0)
	return h
}

func (t *Tray) notify(op uintptr) bool {
	r, _, _ := pNotifyIcon.Call(op, uintptr(unsafe.Pointer(&t.nid)))
	return r != 0
}

func (t *Tray) tally(c monitor.Tally) {
	color, tip := "green", "Fanar\n"+core.Itoa(c.Up)+" up"
	total := c.Up + c.Warn + c.Down + c.Unreach + c.Unknown
	switch {
	case c.Blind:
		color, tip = "grey", "Fanar\nNo device answers. Check this PC's network"
	case c.Down > 0:
		color, tip = "red", "Fanar\n"+core.Itoa(c.Down)+" down"
		if c.Unreach > 0 {
			tip += ", " + core.Itoa(c.Unreach) + " unreachable"
		}
		tip += ", " + core.Itoa(c.Up) + " up"
	case c.Warn > 0:
		color, tip = "amber", "Fanar\n"+core.Itoa(c.Warn)+" with a warning, "+core.Itoa(c.Up)+" up"
	case total == 0 || c.Up == 0:
		color, tip = "grey", "Fanar"
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.nid.Icon = t.icons[color]
	put(t.nid.Tip[:], tip)
	if t.ready {
		t.nid.Flags = nifMessage | nifIcon | nifTip
		t.notify(nimModify)
	}
}

func (t *Tray) alert(title, text string, bad bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.ready {
		return
	}
	if text == "" {
		text = " "
	}
	put(t.nid.InfoTitle[:], title)
	put(t.nid.Info[:], text)
	t.nid.BalloonIcon = t.big[pick(bad, "red", "green")]
	t.nid.InfoFlags = 0x4 | 0x20 // our own icon, large
	t.nid.Flags = nifMessage | nifIcon | nifTip | nifInfo
	t.notify(nimModify)
	t.nid.Flags = nifMessage | nifIcon | nifTip
}

func QuitTray() {
	tray.mu.Lock()
	w := tray.nid.Wnd
	tray.mu.Unlock()
	pPostMessage.Call(w, wmClose, 0, 0)
}

func RunTray(e *monitor.Engine, url string, shutdown func()) {
	inst, _, _ := pGetModule.Call(0)
	class := u16p("FanarTray")
	restarted, _, _ := pRegisterMessage.Call(uintptr(unsafe.Pointer(u16p("TaskbarCreated"))))

	proc := syscall.NewCallback(func(wnd uintptr, msg uint32, wp, lp uintptr) uintptr {
		switch msg {
		case wmTray:
			switch uint32(lp) & 0xffff {
			case wmLButtonUp, ninBalloonUser:
				go OpenWindow(url)
			case wmRButtonUp:
				trayMenu(e, wnd, url)
			}
			return 0
		case wmQueryEnd:
			return 1
		case wmEndSession: // Windows is shutting down or signing out
			if wp != 0 {
				shutdown()
			}
			return 0
		case wmClose, wmDestroy:
			pPostQuit.Call(0)
			return 0
		case uint32(restarted): // Explorer came back, so the icon must be added again
			tray.mu.Lock()
			tray.notify(nimAdd)
			tray.mu.Unlock()
			return 0
		}
		r, _, _ := pDefWindowProc.Call(wnd, uintptr(msg), wp, lp)
		return r
	})
	wc := wndClass{WndProc: proc, Instance: inst, ClassName: class}
	wc.Size = uint32(unsafe.Sizeof(wc))
	pRegisterClass.Call(uintptr(unsafe.Pointer(&wc)))
	wnd, _, _ := pCreateWindow.Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(u16p("Fanar"))), 0, 0, 0, 0, 0, 0, 0, inst, 0)

	small, _, _ := pMetrics.Call(49) // SM_CXSMICON
	large, _, _ := pMetrics.Call(11) // SM_CXICON
	tray.mu.Lock()
	for _, c := range []string{"green", "amber", "red", "grey"} {
		tray.icons[c] = loadIcon(c, max(int(small), 16))
		tray.big[c] = loadIcon(c, max(int(large), 32))
	}
	tray.nid = notifyIconData{Wnd: wnd, ID: 1, Flags: nifMessage | nifIcon | nifTip, CallbackMessage: wmTray, Icon: tray.icons["grey"]}
	tray.nid.Size = uint32(unsafe.Sizeof(tray.nid))
	put(tray.nid.Tip[:], "Fanar")
	tray.ready = tray.notify(nimAdd)
	tray.mu.Unlock()

	tray.tally(e.Watch(func(c monitor.Tally) { go tray.tally(c) }, tray.alert))

	var m message
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslate.Call(uintptr(unsafe.Pointer(&m)))
		pDispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
	tray.mu.Lock()
	tray.notify(nimDelete)
	tray.ready = false
	tray.mu.Unlock()
}

func trayMenu(e *monitor.Engine, wnd uintptr, url string) {
	menu, _, _ := pCreateMenu.Call()
	add := func(id uintptr, text string) {
		pAppendMenu.Call(menu, 0, id, uintptr(unsafe.Pointer(u16p(text))))
	}
	add(1, "Open Fanar")
	add(2, "Check everything now")
	pAppendMenu.Call(menu, 0x800, 0, 0)
	add(3, "Quit and stop monitoring")
	pDefaultItem.Call(menu, 1, 0)

	var p point
	pCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	pForeground.Call(wnd)
	cmd, _, _ := pTrackMenu.Call(menu, 0x100|0x2|0x20, uintptr(p.X), uintptr(p.Y), 0, wnd, 0)
	pPostMessage.Call(wnd, 0, 0, 0)
	pDestroyMenu.Call(menu)
	switch cmd {
	case 1:
		go OpenWindow(url)
	case 2:
		e.CheckNow(nil)
	case 3:
		pPostMessage.Call(wnd, wmClose, 0, 0)
	}
}

// OpenWindow shows the map in its own Edge or Chrome window, or in the
// default browser when neither is installed.
func OpenWindow(url string) {
	for _, rel := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
		for _, root := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
			base := os.Getenv(root)
			if base == "" {
				continue
			}
			exe := filepath.Join(base, rel)
			if _, err := os.Stat(exe); err == nil {
				if cmd := exec.Command(exe, "--app="+url); cmd.Start() == nil {
					go cmd.Wait()
					return
				}
			}
		}
	}
	pShellExecute.Call(0, uintptr(unsafe.Pointer(u16p("open"))), uintptr(unsafe.Pointer(u16p(url))), 0, 0, 1)
}

func Fatal(msg string) {
	pMessageBox.Call(0, uintptr(unsafe.Pointer(u16p(msg))), uintptr(unsafe.Pointer(u16p("Fanar"))), 0x10)
	os.Exit(1)
}

func pick[T any](c bool, a, b T) T {
	if c {
		return a
	}
	return b
}
