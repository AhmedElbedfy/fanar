package snmp

import (
	"net"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gosnmp/gosnmp"
)

// udpAgent is a small SNMP v2c agent on 127.0.0.1, so the real client is
// tested against real packets. It stays silent to a wrong community, as
// devices do.
type udpAgent struct {
	conn      *net.UDPConn
	community string
	vals      map[string]any
	keys      []string
}

func startAgent(t *testing.T, community string, vals map[string]any) *udpAgent {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Skip("no UDP here:", err)
	}
	a := &udpAgent{conn: c, community: community, vals: vals}
	for k := range vals {
		a.keys = append(a.keys, k)
	}
	sort.Slice(a.keys, func(i, j int) bool { return oidLess(a.keys[i], a.keys[j]) })
	t.Cleanup(func() { c.Close() })
	go a.serve()
	return a
}

func (a *udpAgent) port() int { return a.conn.LocalAddr().(*net.UDPAddr).Port }

func (a *udpAgent) pdu(oid string) gosnmp.SnmpPDU {
	switch v := a.vals[oid].(type) {
	case []byte:
		return gosnmp.SnmpPDU{Name: oid, Type: gosnmp.OctetString, Value: v}
	case string:
		return gosnmp.SnmpPDU{Name: oid, Type: gosnmp.ObjectIdentifier, Value: v}
	case uint64:
		return gosnmp.SnmpPDU{Name: oid, Type: gosnmp.Counter64, Value: v}
	case int64:
		if oid == OidSysUpTime {
			return gosnmp.SnmpPDU{Name: oid, Type: gosnmp.TimeTicks, Value: uint32(v)}
		}
		return gosnmp.SnmpPDU{Name: oid, Type: gosnmp.Integer, Value: int(v)}
	}
	return gosnmp.SnmpPDU{Name: oid, Type: gosnmp.NoSuchObject}
}

func (a *udpAgent) next(oid string) (string, bool) {
	i := sort.Search(len(a.keys), func(i int) bool { return oidLess(oid, a.keys[i]) })
	if i < len(a.keys) {
		return a.keys[i], true
	}
	return "", false
}

func (a *udpAgent) serve() {
	buf := make([]byte, 65535)
	dec := &gosnmp.GoSNMP{Version: gosnmp.Version2c}
	for {
		n, from, err := a.conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		req, err := dec.SnmpDecodePacket(append([]byte{}, buf[:n]...))
		if err != nil || req.Community != a.community {
			continue
		}
		res := &gosnmp.SnmpPacket{Version: req.Version, Community: req.Community, PDUType: gosnmp.GetResponse, RequestID: req.RequestID}
		for _, v := range req.Variables {
			name := dotted(v.Name)
			switch req.PDUType {
			case gosnmp.GetRequest:
				if _, ok := a.vals[name]; ok {
					res.Variables = append(res.Variables, a.pdu(name))
				} else {
					res.Variables = append(res.Variables, gosnmp.SnmpPDU{Name: name, Type: gosnmp.NoSuchObject})
				}
			case gosnmp.GetNextRequest, gosnmp.GetBulkRequest:
				reps := 1
				if req.PDUType == gosnmp.GetBulkRequest {
					reps = int(req.MaxRepetitions)
				}
				cur := name
				for range reps {
					nx, ok := a.next(cur)
					if !ok {
						res.Variables = append(res.Variables, gosnmp.SnmpPDU{Name: cur, Type: gosnmp.EndOfMibView})
						break
					}
					res.Variables = append(res.Variables, a.pdu(nx))
					cur = nx
				}
			}
		}
		b, err := res.MarshalMsg()
		if err == nil {
			a.conn.WriteToUDP(b, from)
		}
	}
}

func TestRealClientAgainstAnAgent(t *testing.T) {
	f := Fortigate()
	ag := startAgent(t, community, f.Vals)
	p := SnmpProfile{Version: "2c", Community: community, Port: ag.port()}
	a, err := DialSNMP("127.0.0.1", p, 800*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	h, err := poll(a, &pollState{}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if h.Name != "FGT-Branch-12" || h.Uptime != 3600 || h.CPU != 7 || h.Mem != 41 || len(h.Ifs) != 3 {
		t.Errorf("over UDP: %+v", h)
	}
	if w := ifByName(h, "wan1"); w.Speed != 1e9 || !w.Up || w.Alias != "WE fiber" {
		t.Errorf("wan1 over UDP: %+v", w)
	}

	// A wrong community gets silence, and the message says what to check.
	p.Community = "wrong-one"
	b, err := DialSNMP("127.0.0.1", p, 300*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	_, err = poll(b, &pollState{}, time.Now())
	if err == nil {
		t.Fatal("no error with a wrong community")
	}
	if s := SnmpError(err, "127.0.0.1", p); !strings.Contains(s, "No SNMP answer") || strings.Contains(s, "wrong-one") {
		t.Errorf("message: %s", s)
	}
}
