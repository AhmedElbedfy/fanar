package backup

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"fanar/internal/core"
	"fanar/internal/secrets"
)

const (
	keep     = 60 // versions kept for each device
	workers  = 4
	sshWait  = 15 * time.Second
	maxLogin = 20
)

// ---------- What is saved in backup.json (0600; secrets sealed) ----------

type Conf struct {
	Key     string             `json:"key"` // the AES-256 key for the files, sealed
	Logins  []LoginConf        `json:"logins"`
	Devices map[string]DevConf `json:"devices"`
	Night   string             `json:"night,omitempty"` // the last night that ran, 2006-01-02
}

type LoginConf struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	User     string `json:"user"`
	Password string `json:"password,omitempty"` // sealed
	Private  string `json:"private,omitempty"`  // Fanar's own key, PEM, sealed
	Public   string `json:"public,omitempty"`   // the line to put on the device
}

type DevConf struct {
	On      bool   `json:"on"`
	Login   string `json:"login"`
	Kind    string `json:"kind"` // fortigate or cisco
	Port    int    `json:"port"`
	HostKey string `json:"hostKey,omitempty"` // SHA256:... seen at the first backup
	Last    Result `json:"last"`
}

// Result is how the last backup went.
type Result struct {
	T       int64  `json:"t"`
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
	Changed bool   `json:"changed,omitempty"`
	Added   int    `json:"added,omitempty"`
	Removed int    `json:"removed,omitempty"`
}

// Manager keeps the settings, runs the backups and reads the versions.
type Manager struct {
	Report func(ev core.Event, alert bool) // the engine's Report
	Hour   func() int                      // the hour to run each night
	Fetch  func(addr string, port int, kind string, lg Login, want string, timeout time.Duration) (string, string, error)

	mu   sync.Mutex
	path string
	dir  string // where the versions are: <dir>/<device id>/<unix>.cfg
	conf Conf
	key  []byte
	devs map[string]core.Device
	busy map[string]bool
}

var idRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

// New loads backup.json, making a new key for the files the first time.
func New(path, dir string) (*Manager, error) {
	m := &Manager{path: path, dir: dir, Fetch: fetch, Hour: func() int { return 2 }, Report: func(core.Event, bool) {}, devs: map[string]core.Device{}, busy: map[string]bool{}}
	if b, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(b, &m.conf); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if m.conf.Devices == nil {
		m.conf.Devices = map[string]DevConf{}
	}
	if m.conf.Key != "" {
		k, err := secrets.Open(m.conf.Key)
		if err != nil {
			return nil, fmt.Errorf("the backup key in %s: %w", path, err)
		}
		if m.key, err = base64.StdEncoding.DecodeString(k); err != nil || len(m.key) != 32 {
			return nil, fmt.Errorf("the backup key in %s is damaged", path)
		}
	}
	return m, nil
}

func (m *Manager) save() error {
	if m.key == nil {
		m.key = make([]byte, 32)
		rand.Read(m.key)
		m.conf.Key = secrets.Seal(base64.StdEncoding.EncodeToString(m.key))
	}
	b, _ := json.MarshalIndent(m.conf, "", " ")
	return core.WriteAtomic(m.path, b)
}

// Sync gives the manager the devices as they are in the map.
func (m *Manager) Sync(c *core.Config) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.devs = map[string]core.Device{}
	for _, d := range c.Devices {
		m.devs[d.ID] = d
	}
}

// ---------- Logins ----------

// LoginChange is what the window sends. An empty password keeps the saved
// one; NewKey makes Fanar's own key; Forget removes the login.
type LoginChange struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	User     string `json:"user"`
	Password string `json:"password"`
	NewKey   bool   `json:"newKey"`
	NoPass   bool   `json:"noPassword"` // drop the saved password, keep the key
	Forget   bool   `json:"forget"`
}

var userRe = regexp.MustCompile(`^[A-Za-z0-9._@\\-]{1,64}$`)

func (m *Manager) SetLogin(ch LoginChange) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := slices.IndexFunc(m.conf.Logins, func(l LoginConf) bool { return l.ID == ch.ID })
	if ch.Forget {
		if i < 0 {
			return errors.New("There is no such login.")
		}
		for id, d := range m.conf.Devices {
			if d.Login == ch.ID {
				d.On, d.Login = false, ""
				m.conf.Devices[id] = d
			}
		}
		m.conf.Logins = slices.Delete(m.conf.Logins, i, i+1)
		return m.save()
	}
	var l LoginConf
	if i >= 0 {
		l = m.conf.Logins[i]
	} else {
		if len(m.conf.Logins) >= maxLogin {
			return errors.New("Fanar keeps up to 20 logins.")
		}
		b := make([]byte, 6)
		rand.Read(b)
		l.ID = "l" + base64.RawURLEncoding.EncodeToString(b)
	}
	l.Name = core.Cut(ch.Name, 40)
	if l.Name == "" {
		l.Name = "Backup login"
	}
	if !userRe.MatchString(ch.User) {
		return errors.New("Write the user name the device knows, like fanar-backup.")
	}
	l.User = ch.User
	if ch.Password != "" {
		if len(ch.Password) > 128 {
			return errors.New("The password can be up to 128 characters.")
		}
		l.Password = secrets.Seal(ch.Password)
	} else if ch.NoPass {
		l.Password = ""
	}
	if ch.NewKey {
		pub, priv, _ := ed25519.GenerateKey(rand.Reader)
		blk, err := ssh.MarshalPrivateKey(priv, "fanar")
		if err != nil {
			return err
		}
		sp, _ := ssh.NewPublicKey(pub)
		l.Private = secrets.Seal(string(pem.EncodeToMemory(blk)))
		l.Public = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sp))) + " fanar-backup"
	}
	if l.Password == "" && l.Private == "" {
		return errors.New("Give a password, or let Fanar make a key (better).")
	}
	if i >= 0 {
		m.conf.Logins[i] = l
	} else {
		m.conf.Logins = append(m.conf.Logins, l)
	}
	return m.save()
}

func (m *Manager) login(id string) (Login, error) {
	i := slices.IndexFunc(m.conf.Logins, func(l LoginConf) bool { return l.ID == id })
	if i < 0 {
		return Login{}, errors.New("its login was removed")
	}
	l := m.conf.Logins[i]
	out := Login{User: l.User}
	if l.Password != "" {
		p, err := secrets.Open(l.Password)
		if err != nil {
			return Login{}, err
		}
		out.Password = p
	}
	if l.Private != "" {
		p, err := secrets.Open(l.Private)
		if err != nil {
			return Login{}, err
		}
		if out.Key, err = ssh.ParsePrivateKey([]byte(p)); err != nil {
			return Login{}, errors.New("Fanar's key for this login is damaged; make a new one")
		}
	}
	return out, nil
}

// ---------- Devices ----------

// SetDevice turns backups on or off for a device, with a login and a kind.
func (m *Manager) SetDevice(id string, c DevConf) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !idRe.MatchString(id) {
		return errors.New("Say which device.")
	}
	if _, ok := m.devs[id]; !ok {
		return errors.New("There is no such device.")
	}
	old := m.conf.Devices[id]
	if c.Kind != Forti && c.Kind != Cisco {
		return errors.New("Pick FortiGate or Cisco.")
	}
	if c.Port == 0 {
		c.Port = 22
	}
	if c.Port < 1 || c.Port > 65535 {
		return errors.New("The SSH port is a number from 1 to 65535, usually 22.")
	}
	if c.On && !slices.ContainsFunc(m.conf.Logins, func(l LoginConf) bool { return l.ID == c.Login }) {
		return errors.New("Pick a login first.")
	}
	old.On, old.Login, old.Kind, old.Port = c.On, c.Login, c.Kind, c.Port
	m.conf.Devices[id] = old
	return m.save()
}

// Trust forgets the device's saved SSH key, so the next backup, started by
// an admin, saves the new one. For a device that was replaced or reinstalled.
func (m *Manager) Trust(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.conf.Devices[id]
	if !ok {
		return errors.New("Backups are not set up for this device.")
	}
	d.HostKey = ""
	m.conf.Devices[id] = d
	return m.save()
}

// Forget removes a device's settings and every saved version of it.
func (m *Manager) Forget(id string) error {
	if !idRe.MatchString(id) {
		return errors.New("Say which device.")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.conf.Devices, id)
	if err := os.RemoveAll(filepath.Join(m.dir, id)); err != nil {
		return err
	}
	return m.save()
}

// ---------- Running ----------

// Run backs up one device now. first allows saving the device's SSH key when
// none is saved yet; only an admin's own press does that, never the night.
func (m *Manager) Run(id string, first bool) Result {
	m.mu.Lock()
	c, ok := m.conf.Devices[id]
	d, okd := m.devs[id]
	if busy := m.busy[id]; !ok || !okd || busy {
		m.mu.Unlock()
		if busy {
			return Result{T: time.Now().Unix(), Error: "a backup of it is already running"}
		}
		return Result{T: time.Now().Unix(), Error: "backups are not set up for it"}
	}
	lg, err := m.login(c.Login)
	m.busy[id] = true
	m.mu.Unlock()
	defer func() { m.mu.Lock(); delete(m.busy, id); m.mu.Unlock() }()

	res := Result{T: time.Now().Unix()}
	var got, out string
	switch {
	case err != nil:
		res.Error = err.Error()
	case d.Addr == "":
		res.Error = "it has no address"
	case c.HostKey == "" && !first:
		res.Error = "its SSH key is not saved yet: an admin presses Back up now once"
	default:
		out, got, err = m.Fetch(d.Addr, c.Port, c.Kind, lg, c.HostKey, sshWait)
		if err != nil {
			res.Error = err.Error()
			if errors.Is(err, ErrHostKey) {
				res.Error = fmt.Sprintf("the device's SSH key changed (now %s). If the device was replaced, an admin presses Trust its new key; otherwise someone may be in between", got)
			}
		} else if text := extract(c.Kind, out); text == "" {
			res.Error = "the device printed no configuration; check that the login may run " + strings.Join(commands[c.Kind], " and ")
		} else {
			res, err = m.keep(id, text, res)
			if err != nil {
				res.Error = err.Error()
			}
		}
	}
	res.Error = core.Scrub(res.Error, lg.Password)
	res.OK = res.Error == ""

	m.mu.Lock()
	c = m.conf.Devices[id]
	failedBefore := c.Last.T > 0 && !c.Last.OK
	c.Last = res
	if res.OK && c.HostKey == "" && got != "" {
		c.HostKey = got
	}
	m.conf.Devices[id] = c
	m.save()
	m.mu.Unlock()

	switch {
	case !res.OK:
		m.Report(core.Event{T: res.T, Kind: "backup", Dev: id, Name: d.Name, To: "failed", Reason: res.Error}, !failedBefore)
	case res.Changed:
		m.Report(core.Event{T: res.T, Kind: "backup", Dev: id, Name: d.Name, To: "changed", Reason: fmt.Sprintf("%d lines added, %d removed", res.Added, res.Removed)}, false)
	case failedBefore:
		m.Report(core.Event{T: res.T, Kind: "backup", Dev: id, Name: d.Name, To: "ok", Reason: "backed up again"}, false)
	}
	return res
}

// keep saves text as a new version when it differs from the newest one.
func (m *Manager) keep(id, text string, res Result) (Result, error) {
	vs := m.versions(id)
	if len(vs) > 0 {
		old, err := m.read(id, vs[0])
		if err == nil && normal(old) == normal(text) {
			return res, nil
		}
		if err == nil {
			res.Added, res.Removed = Count(Diff(normal(old), normal(text)))
		}
	} else {
		res.Added = strings.Count(text, "\n")
	}
	res.Changed = true
	t := res.T
	if len(vs) > 0 && vs[0] >= t {
		t = vs[0] + 1
	}
	if err := m.write(id, t, text); err != nil {
		return res, err
	}
	if all := m.versions(id); len(all) > keep {
		for _, old := range all[keep:] {
			os.Remove(m.file(id, old))
		}
	}
	return res, nil
}

// Loop runs the night's backups at the chosen hour, once a night.
func (m *Manager) Loop(stop <-chan struct{}) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case now := <-t.C:
			m.Night(now)
		}
	}
}

// Night starts the backups if it is the hour and they have not run tonight.
func (m *Manager) Night(now time.Time) {
	day := now.Format("2006-01-02")
	m.mu.Lock()
	if now.Hour() != m.Hour() || m.conf.Night == day {
		m.mu.Unlock()
		return
	}
	m.conf.Night = day
	m.save()
	var ids []string
	for id, c := range m.conf.Devices {
		if c.On {
			ids = append(ids, id)
		}
	}
	m.mu.Unlock()
	slices.Sort(ids)
	q := make(chan string)
	var wg sync.WaitGroup
	for range min(workers, len(ids)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for id := range q {
				m.Run(id, false)
			}
		}()
	}
	for _, id := range ids {
		q <- id
	}
	close(q)
	wg.Wait()
}

// ---------- The files ----------

func (m *Manager) file(id string, t int64) string {
	return filepath.Join(m.dir, id, strconv.FormatInt(t, 10)+".cfg")
}

func (m *Manager) gcm() (cipher.AEAD, error) {
	if m.key == nil {
		return nil, errors.New("no backup key yet")
	}
	b, err := aes.NewCipher(m.key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

func (m *Manager) write(id string, t int64, text string) error {
	m.mu.Lock()
	if m.key == nil {
		m.save()
	}
	g, err := m.gcm()
	m.mu.Unlock()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(m.dir, id), 0o700); err != nil {
		return err
	}
	nonce := make([]byte, g.NonceSize())
	rand.Read(nonce)
	sealed := g.Seal(nonce, nonce, []byte(text), []byte(id+"/"+strconv.FormatInt(t, 10)))
	return core.WriteAtomic(m.file(id, t), sealed)
}

func (m *Manager) read(id string, t int64) (string, error) {
	b, err := os.ReadFile(m.file(id, t))
	if err != nil {
		return "", errors.New("that version is not there")
	}
	m.mu.Lock()
	g, err := m.gcm()
	m.mu.Unlock()
	if err != nil {
		return "", err
	}
	if len(b) < g.NonceSize() {
		return "", errors.New("that version is damaged")
	}
	out, err := g.Open(nil, b[:g.NonceSize()], b[g.NonceSize():], []byte(id+"/"+strconv.FormatInt(t, 10)))
	if err != nil {
		return "", errors.New("that version is damaged or was changed")
	}
	return string(out), nil
}

// versions lists the saved times, newest first.
func (m *Manager) versions(id string) []int64 {
	es, _ := os.ReadDir(filepath.Join(m.dir, id))
	var out []int64
	for _, e := range es {
		if t, err := strconv.ParseInt(strings.TrimSuffix(e.Name(), ".cfg"), 10, 64); err == nil && strings.HasSuffix(e.Name(), ".cfg") {
			out = append(out, t)
		}
	}
	slices.SortFunc(out, func(a, b int64) int { return int(b - a) })
	return out
}

// ---------- What the window sees ----------

type LoginView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	User     string `json:"user"`
	Password bool   `json:"password"` // a password is saved
	Key      bool   `json:"key"`      // Fanar has its own key
	Public   string `json:"public,omitempty"`
	Used     int    `json:"used"`
}

type DevView struct {
	ID       string `json:"id"`
	On       bool   `json:"on"`
	Login    string `json:"login"`
	Kind     string `json:"kind"`
	Port     int    `json:"port"`
	HostKey  string `json:"hostKey,omitempty"`
	Last     Result `json:"last"`
	Versions int    `json:"versions"`
	Newest   int64  `json:"newest,omitempty"`
	Busy     bool   `json:"busy,omitempty"`
}

type View struct {
	Logins  []LoginView `json:"logins"`
	Devices []DevView   `json:"devices"`
	Sealed  bool        `json:"sealed"` // keys are sealed with DPAPI here
}

func (m *Manager) View() View {
	m.mu.Lock()
	defer m.mu.Unlock()
	v := View{Logins: []LoginView{}, Devices: []DevView{}, Sealed: secrets.Available()}
	used := map[string]int{}
	for id, c := range m.conf.Devices {
		vs := m.versions(id)
		dv := DevView{ID: id, On: c.On, Login: c.Login, Kind: c.Kind, Port: c.Port, HostKey: c.HostKey, Last: c.Last, Versions: len(vs), Busy: m.busy[id]}
		if len(vs) > 0 {
			dv.Newest = vs[0]
		}
		v.Devices = append(v.Devices, dv)
		if c.On {
			used[c.Login]++
		}
	}
	slices.SortFunc(v.Devices, func(a, b DevView) int { return strings.Compare(a.ID, b.ID) })
	for _, l := range m.conf.Logins {
		v.Logins = append(v.Logins, LoginView{ID: l.ID, Name: l.Name, User: l.User, Password: l.Password != "", Key: l.Private != "", Public: l.Public, Used: used[l.ID]})
	}
	return v
}

// Version is one saved configuration.
type Version struct {
	T       int64 `json:"t"`
	Lines   int   `json:"lines"`
	Added   int   `json:"added"` // compared with the version before it
	Removed int   `json:"removed"`
}

// Versions lists a device's versions, newest first, with what changed.
func (m *Manager) Versions(id string) ([]Version, error) {
	if !idRe.MatchString(id) {
		return nil, errors.New("Say which device.")
	}
	ts := m.versions(id)
	out := make([]Version, 0, len(ts))
	var prev string
	for i := len(ts) - 1; i >= 0; i-- {
		text, err := m.read(id, ts[i])
		if err != nil {
			continue
		}
		v := Version{T: ts[i], Lines: strings.Count(text, "\n")}
		if prev != "" {
			v.Added, v.Removed = Count(Diff(normal(prev), normal(text)))
		} else {
			v.Added = v.Lines
		}
		prev = text
		out = append(out, v)
	}
	slices.Reverse(out)
	return out, nil
}

// Text gives one version, with secrets masked unless raw.
func (m *Manager) Text(id string, t int64, raw bool) (string, error) {
	if !idRe.MatchString(id) {
		return "", errors.New("Say which device.")
	}
	s, err := m.read(id, t)
	if err != nil || raw {
		return s, err
	}
	return Mask(s), nil
}

// Compare gives what changed from version a to version b, secrets masked.
func (m *Manager) Compare(id string, a, b int64) ([]Line, error) {
	x, err := m.Text(id, a, false)
	if err != nil {
		return nil, err
	}
	y, err := m.Text(id, b, false)
	if err != nil {
		return nil, err
	}
	return Diff(normal(x), normal(y)), nil
}
