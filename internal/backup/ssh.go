package backup

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// The kinds of device Fanar can back up, and what it types on each. Nothing
// else is ever sent: no "configure", no "copy", no "write".
const (
	Forti = "fortigate"
	Cisco = "cisco"
)

var commands = map[string][]string{
	Forti: {"show"},
	Cisco: {"terminal length 0", "terminal width 0", "show running-config"},
}

// Login is how Fanar signs in: a password, or its own key (best, because
// the device never learns a secret it could reuse).
type Login struct {
	User     string
	Password string
	Key      ssh.Signer
}

// ErrHostKey means the device's SSH key is not the one Fanar saw before.
var ErrHostKey = errors.New("the device's SSH key changed since the last backup")

// fetch signs in, types the commands, and gives back what the device printed.
// want is the host key fingerprint seen before ("" on the first backup); got
// is the one the device has now.
func fetch(addr string, port int, kind string, lg Login, want string, timeout time.Duration) (out, got string, err error) {
	cmds, ok := commands[kind]
	if !ok {
		return "", "", errors.New("unknown kind of device")
	}
	var auths []ssh.AuthMethod
	if lg.Key != nil {
		auths = append(auths, ssh.PublicKeys(lg.Key))
	}
	if lg.Password != "" {
		pw := lg.Password
		auths = append(auths, ssh.Password(pw), ssh.KeyboardInteractive(func(_, _ string, qs []string, _ []bool) ([]string, error) {
			a := make([]string, len(qs))
			for i := range a {
				a[i] = pw
			}
			return a, nil
		}))
	}
	cfg := &ssh.ClientConfig{
		User: lg.User, Auth: auths, Timeout: timeout,
		HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
			got = ssh.FingerprintSHA256(k)
			if want != "" && got != want {
				return ErrHostKey
			}
			return nil
		},
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(addr, strconv.Itoa(port)), timeout)
	if err != nil {
		return "", "", err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Minute)) // a whole backup, at most
	c, chans, reqs, err := ssh.NewClientConn(conn, net.JoinHostPort(addr, strconv.Itoa(port)), cfg)
	if err != nil {
		if errors.Is(err, ErrHostKey) {
			return "", got, ErrHostKey
		}
		return "", got, plain(err)
	}
	client := ssh.NewClient(c, chans, reqs)
	defer client.Close()
	s, err := client.NewSession()
	if err != nil {
		return "", got, plain(err)
	}
	defer s.Close()
	// A terminal, so the device answers as to a person; a wide one so long
	// lines are not wrapped. The pager is answered below.
	if err := s.RequestPty("vt100", 0, 511, ssh.TerminalModes{ssh.ECHO: 0}); err != nil {
		return "", got, plain(err)
	}
	in, _ := s.StdinPipe()
	var buf pagerBuf
	buf.in = in
	s.Stdout, s.Stderr = &buf, &buf
	if err := s.Shell(); err != nil {
		return "", got, plain(err)
	}
	quietFor(&buf, 1500*time.Millisecond, 15*time.Second) // the banner and the first prompt
	for _, c := range cmds {
		fmt.Fprintf(in, "%s\n", c)
		quietFor(&buf, time.Second, 30*time.Second)
	}
	// Large configurations pause now and then: wait for the last "end".
	for end := time.Now().Add(2 * time.Minute); time.Now().Before(end); {
		if o := buf.String(); extract(kind, o) != "" && atPrompt(o) && buf.idle() >= 500*time.Millisecond {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	fmt.Fprint(in, "exit\n")
	done := make(chan error, 1)
	go func() { done <- s.Wait() }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
	}
	return buf.String(), got, nil
}

// pagerBuf keeps what the device prints, and presses space when it shows
// "--More--", for a device whose pager can't be turned off by a read-only
// login.
type pagerBuf struct {
	mu   sync.Mutex
	b    bytes.Buffer
	in   io.Writer
	last time.Time
}

func (p *pagerBuf) Write(x []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.b.Len()+len(x) > 32<<20 {
		return 0, errors.New("the configuration is larger than 32 MB")
	}
	p.b.Write(x)
	p.last = time.Now()
	tail := p.b.Bytes()[max(0, p.b.Len()-40):]
	if bytes.Contains(tail, []byte("--More--")) && !bytes.Contains(tail[bytes.LastIndex(tail, []byte("--More--")):], []byte("\n")) {
		p.in.Write([]byte(" "))
	}
	return len(x), nil
}

func (p *pagerBuf) String() string { p.mu.Lock(); defer p.mu.Unlock(); return p.b.String() }
func (p *pagerBuf) idle() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.last.IsZero() {
		return 0
	}
	return time.Since(p.last)
}

// quietFor waits until the device has printed nothing for gap, or until limit.
func quietFor(p *pagerBuf, gap, limit time.Duration) {
	end := time.Now().Add(limit)
	start := time.Now()
	for time.Now().Before(end) {
		time.Sleep(100 * time.Millisecond)
		if d := p.idle(); d >= gap || (d == 0 && time.Since(start) >= gap) {
			return
		}
	}
}

// plain turns SSH errors into words a person can act on.
func plain(err error) error {
	s := err.Error()
	switch {
	case strings.Contains(s, "unable to authenticate"):
		return errors.New("the device refused the user name, password or key")
	case strings.Contains(s, "i/o timeout"), strings.Contains(s, "deadline"):
		return errors.New("the device stopped answering")
	case strings.Contains(s, "no common algorithm"):
		return errors.New("the device only offers old SSH ciphers that Fanar does not use")
	}
	return err
}

// atPrompt reports whether the device is waiting for the next command, as
// "FGT-HQ # " or "SW-CORE#" at the end of what it printed.
func atPrompt(out string) bool {
	out = strings.TrimRight(tidy(out), " \n")
	l := out[strings.LastIndex(out, "\n")+1:]
	return len(l) > 1 && len(l) < 80 && (strings.HasSuffix(l, "#") || strings.HasSuffix(l, ">")) && !strings.HasPrefix(strings.TrimSpace(l), "#")
}
