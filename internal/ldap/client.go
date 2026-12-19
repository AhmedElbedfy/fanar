package ldap

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"strconv"
	"time"
)

// LDAP operations (application tags) and result codes Fanar uses.
const (
	opBind        = 0
	opBindResp    = 1
	opUnbind      = 2
	opSearch      = 3
	opEntry       = 4
	opDone        = 5
	opReference   = 19
	opExtended    = 23
	opExtendedRsp = 24

	codeOK            = 0
	codeSizeLimit     = 4
	codeBadCredential = 49

	startTLSOID = "1.3.6.1.4.1.1466.20037"
	inChainRule = "1.2.840.113556.1.4.1941" // Active Directory: member of, through nested groups
)

// timeout bounds one whole sign-in against the directory.
const timeout = 10 * time.Second

// conn is one connection to the directory.
type conn struct {
	c  net.Conn
	id int
}

// tlsConfig checks the server's certificate against the system's
// authorities and, when given, the PEM authority from the settings.
func tlsConfig(cfg *Config) (*tls.Config, error) {
	roots, err := x509.SystemCertPool()
	if err != nil || roots == nil {
		roots = x509.NewCertPool()
	}
	if cfg.CA != "" && !roots.AppendCertsFromPEM([]byte(cfg.CA)) {
		return nil, errors.New("The certificate authority is not a PEM certificate.")
	}
	return &tls.Config{ServerName: cfg.Host, RootCAs: roots, MinVersion: tls.VersionTLS12}, nil
}

// dial connects over LDAPS, or over plain LDAP and then StartTLS. There is
// no way to sign in without TLS.
func dial(cfg *Config) (*conn, error) {
	tc, err := tlsConfig(cfg)
	if err != nil {
		return nil, err
	}
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	d := &net.Dialer{Timeout: timeout}
	deadline := time.Now().Add(timeout)
	if cfg.Mode == ModeLDAPS {
		c, err := tls.DialWithDialer(d, "tcp", addr, tc)
		if err != nil {
			return nil, err
		}
		c.SetDeadline(deadline)
		return &conn{c: c}, nil
	}
	raw, err := d.Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	raw.SetDeadline(deadline)
	k := &conn{c: raw}
	rsp, err := k.call(App(opExtended, Ctx(0, startTLSOID)))
	if err != nil {
		raw.Close()
		return nil, err
	}
	if rsp.Tag != opExtendedRsp || rsp.Kid(0).IntValue() != codeOK {
		raw.Close()
		return nil, errors.New("the directory refused StartTLS")
	}
	t := tls.Client(raw, tc)
	if err := t.Handshake(); err != nil {
		raw.Close()
		return nil, err
	}
	k.c = t
	return k, nil
}

func (k *conn) send(op *Packet) error {
	k.id++
	_, err := k.c.Write(Seq(Int(k.id), op).Bytes())
	return err
}

// next reads the next message for our request and returns its operation.
func (k *conn) next() (*Packet, error) {
	for {
		m, err := Read(k.c)
		if err != nil {
			return nil, err
		}
		if m.Class != universal || m.Tag != tagSeq || len(m.Kids) < 2 {
			return nil, errBER
		}
		if m.Kid(0).IntValue() != k.id { // a notice of disconnection, or stale
			if m.Kid(0).IntValue() == 0 {
				return nil, errors.New("the directory closed the connection")
			}
			continue
		}
		op := m.Kid(1)
		if op.Class != application {
			return nil, errBER
		}
		return op, nil
	}
}

func (k *conn) call(op *Packet) (*Packet, error) {
	if err := k.send(op); err != nil {
		return nil, err
	}
	return k.next()
}

// errWrongPassword is a bind refused with invalidCredentials.
var errWrongPassword = errors.New("wrong password")

// bind signs in as dn. An empty password is refused here, because many
// directories treat it as an anonymous bind and say yes.
func (k *conn) bind(dn, pw string) error {
	if dn == "" || pw == "" {
		return errWrongPassword
	}
	rsp, err := k.call(App(opBind, Int(3), Octets(dn), Ctx(0, pw)))
	if err != nil {
		return err
	}
	if rsp.Tag != opBindResp {
		return errBER
	}
	switch rsp.Kid(0).IntValue() {
	case codeOK:
		return nil
	case codeBadCredential:
		return errWrongPassword
	default:
		return errors.New("the directory refused the sign-in (code " + strconv.Itoa(rsp.Kid(0).IntValue()) + ")")
	}
}

// entry is one search result.
type entry struct {
	DN    string
	Attrs map[string][]string // keys in lower case
}

// Scopes.
const (
	scopeBase = 0
	scopeSub  = 2
)

// search returns at most limit entries; more is an error.
func (k *conn) search(base string, scope int, filter *Packet, attrs []string, limit int) ([]entry, error) {
	list := Seq()
	for _, a := range attrs {
		list.Kids = append(list.Kids, Octets(a))
	}
	err := k.send(App(opSearch, Octets(base), Enum(scope), Enum(0), Int(limit), Int(int(timeout/time.Second)), Bool(false), filter, list))
	if err != nil {
		return nil, err
	}
	var out []entry
	for {
		op, err := k.next()
		if err != nil {
			return nil, err
		}
		switch op.Tag {
		case opEntry:
			e := entry{DN: op.Kid(0).Text(), Attrs: map[string][]string{}}
			for _, a := range op.Kid(1).Kids {
				name := lower(a.Kid(0).Text())
				for _, v := range a.Kid(1).Kids {
					e.Attrs[name] = append(e.Attrs[name], v.Text())
				}
			}
			out = append(out, e)
			if len(out) > limit {
				return nil, errTooMany
			}
		case opReference: // Active Directory points to other partitions; Fanar doesn't follow
		case opDone:
			switch op.Kid(0).IntValue() {
			case codeOK:
				return out, nil
			case codeSizeLimit:
				return nil, errTooMany
			default:
				return nil, errors.New("the directory refused the search (code " + strconv.Itoa(op.Kid(0).IntValue()) + ")")
			}
		default:
			return nil, errBER
		}
	}
}

var errTooMany = errors.New("more than one account has that name")

func (k *conn) close() {
	k.send(&Packet{Class: application, Tag: opUnbind})
	k.c.Close()
}

// Filters. Values go into the packet as they are, so no escaping is needed
// and a name can't change the filter.
func and(f ...*Packet) *Packet       { return CtxCons(0, f...) }
func equal(attr, v string) *Packet   { return CtxCons(3, Octets(attr), Octets(v)) }
func inChain(attr, v string) *Packet { return CtxCons(9, Ctx(1, inChainRule), Ctx(2, attr), Ctx(3, v)) }
