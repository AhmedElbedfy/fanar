package snmp

import (
	"crypto/rand"
	"encoding/gob"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"fanar/internal/core"
	"fanar/internal/secrets"

	"github.com/gosnmp/gosnmp"
)

// SNMP: read-only questions to a device about its interfaces, uptime, CPU and
// memory. Fanar only reads (GET, GETNEXT and GETBULK). It never sends SET, so
// it cannot change anything on a device.
//
// A community string or an SNMPv3 password lets whoever has it read the
// device's management data. So, like the Telegram and Discord keys, they live
// in their own file, data/snmp.json, never in fanar.json, its daily backups or
// a downloaded map. A device in the map only names a profile by its id, and
// the window only ever gets the secrets back masked.

const (
	OidSysDescr    = ".1.3.6.1.2.1.1.1.0"
	OidSysObjectID = ".1.3.6.1.2.1.1.2.0"
	OidSysUpTime   = ".1.3.6.1.2.1.1.3.0"
	OidSysName     = ".1.3.6.1.2.1.1.5.0"

	OidIfDescr     = ".1.3.6.1.2.1.2.2.1.2"
	oidIfSpeed     = ".1.3.6.1.2.1.2.2.1.5"
	oidIfAdmin     = ".1.3.6.1.2.1.2.2.1.7"
	oidIfOper      = ".1.3.6.1.2.1.2.2.1.8"
	oidIfIn        = ".1.3.6.1.2.1.2.2.1.10"
	oidIfOut       = ".1.3.6.1.2.1.2.2.1.16"
	OidIfName      = ".1.3.6.1.2.1.31.1.1.1.1"
	oidIfHCIn      = ".1.3.6.1.2.1.31.1.1.1.6"
	oidIfHCOut     = ".1.3.6.1.2.1.31.1.1.1.10"
	oidIfHighSpeed = ".1.3.6.1.2.1.31.1.1.1.15"
	oidIfAlias     = ".1.3.6.1.2.1.31.1.1.1.18"
	oidIfLastChg   = ".1.3.6.1.2.1.2.2.1.9"  // sysUpTime when the port last went up or down
	oidIfInDisc    = ".1.3.6.1.2.1.2.2.1.13" // packets dropped coming in
	oidIfInErr     = ".1.3.6.1.2.1.2.2.1.14" // bad packets coming in (CRC, runts)
	oidIfOutDisc   = ".1.3.6.1.2.1.2.2.1.19"
	oidIfOutErr    = ".1.3.6.1.2.1.2.2.1.20"

	// FortiGate contracts (FORTINET-FORTIGATE-MIB fgLicContractTable): what is
	// licensed, and when it expires, as text like "Sun Feb 10 21:00:00 2030".
	oidFgLicDesc = ".1.3.6.1.4.1.12356.101.4.6.3.1.2.1.1"
	oidFgLicExp  = ".1.3.6.1.4.1.12356.101.4.6.3.1.2.1.2"

	// Hardware: ENTITY-MIB's chassis row, then the vendor's own values.
	oidEntClass    = ".1.3.6.1.2.1.47.1.1.1.1.5"  // 3 = chassis
	oidEntFirmware = ".1.3.6.1.2.1.47.1.1.1.1.9"  // entPhysicalFirmwareRev
	oidEntSoftware = ".1.3.6.1.2.1.47.1.1.1.1.10" // entPhysicalSoftwareRev
	oidEntSerial   = ".1.3.6.1.2.1.47.1.1.1.1.11"
	oidEntModel    = ".1.3.6.1.2.1.47.1.1.1.1.13"
	oidFnSerial    = ".1.3.6.1.4.1.12356.100.1.1.1.0" // FORTINET-CORE-MIB fnSysSerial
	oidFgVersion   = ".1.3.6.1.4.1.12356.101.4.1.1.0" // fgSysVersion, like v7.2.8,build1639,...

	oidHrCPU        = ".1.3.6.1.2.1.25.3.3.1.2"        // HOST-RESOURCES: load of each processor
	oidFgCPU        = ".1.3.6.1.4.1.12356.101.4.1.3.0" // FortiGate fgSysCpuUsage
	oidFgMem        = ".1.3.6.1.4.1.12356.101.4.1.4.0" // FortiGate fgSysMemUsage
	oidCiscoCPU     = ".1.3.6.1.4.1.9.9.109.1.1.1.1.7" // Cisco cpmCPUTotal1minRev
	oidCiscoMemUsed = ".1.3.6.1.4.1.9.9.48.1.1.1.5"    // ciscoMemoryPoolUsed
	oidCiscoMemFree = ".1.3.6.1.4.1.9.9.48.1.1.1.6"    // ciscoMemoryPoolFree
	entFortinet     = ".1.3.6.1.4.1.12356."            // sysObjectID prefixes
	entCisco        = ".1.3.6.1.4.1.9."

	snmpTimeout   = 2 * time.Second
	maxIfs        = 256 // interfaces listed for one device
	maxSeriesIfs  = 64  // interfaces with history, per device
	seriesRaw     = 120 // every poll: 2 hours at one a minute
	seriesAgg     = 288 // 5-minute averages: 24 hours
	seriesStep    = 300
	maxProfiles   = 20
	metaEvery     = 10 // re-read interface names and speeds every 10th poll
	snmpWorkers   = 8
	snmpSaveEvery = 10 * time.Minute
)

// ---------- Profiles: how to ask, and the secrets that go with it ----------

type SnmpProfile struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Version   string `json:"version"` // "2c" or "3"
	Community string `json:"community,omitempty"`
	User      string `json:"user,omitempty"`
	Level     string `json:"level,omitempty"` // noAuthNoPriv, authNoPriv, authPriv
	AuthProto string `json:"authProto,omitempty"`
	AuthPass  string `json:"authPass,omitempty"`
	PrivProto string `json:"privProto,omitempty"`
	PrivPass  string `json:"privPass,omitempty"`
	Port      int    `json:"port,omitempty"`
}

type SnmpConf struct {
	Profiles []SnmpProfile `json:"profiles"`
}

var (
	authProtos = map[string]gosnmp.SnmpV3AuthProtocol{"MD5": gosnmp.MD5, "SHA": gosnmp.SHA, "SHA224": gosnmp.SHA224, "SHA256": gosnmp.SHA256, "SHA384": gosnmp.SHA384, "SHA512": gosnmp.SHA512}
	privProtos = map[string]gosnmp.SnmpV3PrivProtocol{"DES": gosnmp.DES, "AES": gosnmp.AES, "AES192": gosnmp.AES192, "AES256": gosnmp.AES256, "AES192C": gosnmp.AES192C, "AES256C": gosnmp.AES256C}
	levels     = map[string]gosnmp.SnmpV3MsgFlags{"noAuthNoPriv": gosnmp.NoAuthNoPriv, "authNoPriv": gosnmp.AuthNoPriv, "authPriv": gosnmp.AuthPriv}
)

func printable(s string, lo, hi int) bool {
	if len(s) < lo || len(s) > hi {
		return false
	}
	for _, c := range s {
		if c < 0x21 || c > 0x7e {
			return false
		}
	}
	return true
}

// ProfileChange is what the window sends. A secret left empty keeps the
// saved one. Forget removes the whole profile.
type ProfileChange struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	Community string `json:"community"`
	User      string `json:"user"`
	Level     string `json:"level"`
	AuthProto string `json:"authProto"`
	AuthPass  string `json:"authPass"`
	PrivProto string `json:"privProto"`
	PrivPass  string `json:"privPass"`
	Port      int    `json:"port"`
	Forget    bool   `json:"forget"`
}

// apply merges a change into a profile and checks the result.
func (ch ProfileChange) apply(old SnmpProfile) (SnmpProfile, error) {
	p := old
	p.Name = core.Cut(ch.Name, 40)
	p.Version = ch.Version
	p.Port = ch.Port
	if p.Port == 0 {
		p.Port = 161
	}
	if p.Port < 1 || p.Port > 65535 {
		return p, errors.New("The port is a number from 1 to 65535. SNMP uses 161.")
	}
	keep := func(new, saved string) string {
		if new = strings.TrimSpace(new); new != "" {
			return new
		}
		return saved
	}
	switch p.Version {
	case "2c":
		if p.Name == "" {
			p.Name = "SNMP v2c"
		}
		p.Community = keep(ch.Community, old.Community)
		if old.Version != "2c" && strings.TrimSpace(ch.Community) == "" {
			p.Community = ""
		}
		p.User, p.Level, p.AuthProto, p.AuthPass, p.PrivProto, p.PrivPass = "", "", "", "", "", ""
		if !printable(p.Community, 1, 64) {
			return p, errors.New("Write the community string, as set on the device. It has no spaces.")
		}
	case "3":
		if old.Version != "3" {
			old = SnmpProfile{}
		}
		p.Community = ""
		p.User = strings.TrimSpace(ch.User)
		if p.Name == "" {
			p.Name = "SNMPv3 " + p.User
		}
		if !printable(p.User, 1, 32) {
			return p, errors.New("Write the SNMPv3 user name, as set on the device.")
		}
		p.Level = ch.Level
		if _, ok := levels[p.Level]; !ok {
			return p, errors.New("Pick a security level.")
		}
		p.AuthProto, p.AuthPass, p.PrivProto, p.PrivPass = "", "", "", ""
		if p.Level != "noAuthNoPriv" {
			if _, ok := authProtos[ch.AuthProto]; !ok {
				return p, errors.New("Pick how the password is checked, for example SHA.")
			}
			p.AuthProto, p.AuthPass = ch.AuthProto, keep(ch.AuthPass, old.AuthPass)
			if old.AuthProto != "" && old.AuthProto != ch.AuthProto && strings.TrimSpace(ch.AuthPass) == "" {
				return p, errors.New("You changed how the password is checked, so type the password again.")
			}
			if len(p.AuthPass) < 8 || len(p.AuthPass) > 64 {
				return p, errors.New("The authentication password has 8 to 64 characters.")
			}
		}
		if p.Level == "authPriv" {
			if _, ok := privProtos[ch.PrivProto]; !ok {
				return p, errors.New("Pick the encryption, for example AES.")
			}
			p.PrivProto, p.PrivPass = ch.PrivProto, keep(ch.PrivPass, old.PrivPass)
			if old.PrivProto != "" && old.PrivProto != ch.PrivProto && strings.TrimSpace(ch.PrivPass) == "" {
				return p, errors.New("You changed the encryption, so type the encryption password again.")
			}
			if len(p.PrivPass) < 8 || len(p.PrivPass) > 64 {
				return p, errors.New("The encryption password has 8 to 64 characters.")
			}
		}
	default:
		return p, errors.New("Pick SNMP v2c or SNMPv3.")
	}
	return p, nil
}

func newID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return "p" + hex.EncodeToString(b)
}

// ProfileView is a profile with every secret masked.
type ProfileView struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Version      string `json:"version"`
	User         string `json:"user,omitempty"`
	Level        string `json:"level,omitempty"`
	AuthProto    string `json:"authProto,omitempty"`
	PrivProto    string `json:"privProto,omitempty"`
	Port         int    `json:"port"`
	CommunitySet bool   `json:"communitySet"`
	CommunityEnd string `json:"communityEnd,omitempty"` // last 4 characters of a long one
	AuthSet      bool   `json:"authSet"`
	PrivSet      bool   `json:"privSet"`
}

type SnmpView struct {
	Profiles []ProfileView `json:"profiles"`
	File     string        `json:"file"`
}

func (p SnmpProfile) view() ProfileView {
	return ProfileView{ID: p.ID, Name: p.Name, Version: p.Version, User: p.User, Level: p.Level, AuthProto: p.AuthProto, PrivProto: p.PrivProto, Port: p.Port,
		CommunitySet: p.Community != "", CommunityEnd: core.Tail4(p.Community), AuthSet: p.AuthPass != "", PrivSet: p.PrivPass != ""}
}

// secrets lists what must never show up in an error message.
// sealed returns the profile with its secrets sealed for the file (DPAPI on
// Windows).
func (p SnmpProfile) sealed() SnmpProfile {
	p.Community, p.AuthPass, p.PrivPass = secrets.Seal(p.Community), secrets.Seal(p.AuthPass), secrets.Seal(p.PrivPass)
	return p
}

// opened reverses sealed. A secret sealed by another Windows account can't
// be opened, so it is left empty and the poll says the profile needs it.
func (p SnmpProfile) opened() SnmpProfile {
	open := func(s string) string { v, _ := secrets.Open(s); return v }
	p.Community, p.AuthPass, p.PrivPass = open(p.Community), open(p.AuthPass), open(p.PrivPass)
	return p
}

func (p SnmpProfile) secrets() []string { return []string{p.Community, p.AuthPass, p.PrivPass} }

// ---------- Asking a device ----------

type snmpVal struct {
	OID string
	V   any // int64, uint64, []byte, string (an OID or IP address), or nil
}

type Asker interface {
	Get(oids ...string) (map[string]any, error)
	Walk(root string, limit int) ([]snmpVal, error)
	Close()
}

type gsAsker struct{ g *gosnmp.GoSNMP }

func dotted(oid string) string {
	if strings.HasPrefix(oid, ".") {
		return oid
	}
	return "." + oid
}

func conv(v gosnmp.SnmpPDU) any {
	switch v.Type {
	case gosnmp.OctetString, gosnmp.Opaque, gosnmp.BitString:
		b, _ := v.Value.([]byte)
		return b
	case gosnmp.ObjectIdentifier, gosnmp.IPAddress:
		s, _ := v.Value.(string)
		return dotted(s)
	case gosnmp.Integer, gosnmp.Counter32, gosnmp.Gauge32, gosnmp.TimeTicks, gosnmp.Counter64, gosnmp.Uinteger32:
		n := gosnmp.ToBigInt(v.Value)
		if n.IsInt64() {
			return n.Int64()
		}
		if n.IsUint64() {
			return n.Uint64()
		}
		return nil
	}
	return nil
}

func (a gsAsker) Get(oids ...string) (map[string]any, error) {
	out := map[string]any{}
	for len(oids) > 0 {
		n := min(len(oids), 10)
		pkt, err := a.g.Get(oids[:n])
		if err != nil {
			return out, err
		}
		if pkt.Error != gosnmp.NoError && pkt.Error != gosnmp.NoSuchName {
			return out, fmt.Errorf("the device answered %s", pkt.Error)
		}
		for _, v := range pkt.Variables {
			if v.Type == gosnmp.NoSuchObject || v.Type == gosnmp.NoSuchInstance || v.Type == gosnmp.EndOfMibView || v.Type == gosnmp.Null {
				continue
			}
			out[dotted(v.Name)] = conv(v)
		}
		oids = oids[n:]
	}
	return out, nil
}

var errEnough = errors.New("enough")

func (a gsAsker) Walk(root string, limit int) ([]snmpVal, error) {
	var out []snmpVal
	err := a.g.BulkWalk(root, func(v gosnmp.SnmpPDU) error {
		if v.Type == gosnmp.NoSuchObject || v.Type == gosnmp.NoSuchInstance || v.Type == gosnmp.EndOfMibView {
			return nil
		}
		out = append(out, snmpVal{dotted(v.Name), conv(v)})
		if len(out) >= limit {
			return errEnough
		}
		return nil
	})
	if errors.Is(err, errEnough) {
		err = nil
	}
	return out, err
}

func (a gsAsker) Close() { a.g.Conn.Close() }

// dialSNMP opens an SNMP session. Tests replace it.
var DialSNMP = func(host string, p SnmpProfile, timeout time.Duration) (Asker, error) {
	g := &gosnmp.GoSNMP{Target: host, Port: uint16(p.Port), Timeout: timeout, Retries: 1, MaxOids: 10, MaxRepetitions: 20}
	if g.Port == 0 {
		g.Port = 161
	}
	switch p.Version {
	case "3":
		g.Version = gosnmp.Version3
		g.SecurityModel = gosnmp.UserSecurityModel
		g.MsgFlags = levels[p.Level]
		g.SecurityParameters = &gosnmp.UsmSecurityParameters{UserName: p.User,
			AuthenticationProtocol: authProtos[p.AuthProto], AuthenticationPassphrase: p.AuthPass,
			PrivacyProtocol: privProtos[p.PrivProto], PrivacyPassphrase: p.PrivPass}
		if p.Level == "noAuthNoPriv" || p.Level == "authNoPriv" {
			g.SecurityParameters.(*gosnmp.UsmSecurityParameters).PrivacyProtocol = gosnmp.NoPriv
		}
		if p.Level == "noAuthNoPriv" {
			g.SecurityParameters.(*gosnmp.UsmSecurityParameters).AuthenticationProtocol = gosnmp.NoAuth
		}
	default:
		g.Version = gosnmp.Version2c
		g.Community = p.Community
	}
	if err := g.Connect(); err != nil {
		return nil, err
	}
	return gsAsker{g}, nil
}

// snmpError turns a failure into a sentence, without any secret in it.
func SnmpError(err error, host string, p SnmpProfile) string {
	s := err.Error()
	for _, k := range p.secrets() {
		s = core.Scrub(s, k)
	}
	low := strings.ToLower(s)
	switch {
	case strings.Contains(low, "timeout") || strings.Contains(low, "i/o timeout"):
		if p.Version == "3" {
			return "No SNMP answer from " + host + ". Check that SNMP is on for the interface Fanar reaches, that this PC may ask, and the SNMPv3 user and passwords."
		}
		return "No SNMP answer from " + host + ". Check that SNMP is on for the interface Fanar reaches, that this PC may ask, and the community. A wrong community gets no answer at all."
	case strings.Contains(low, "unknown user") || strings.Contains(low, "wrong digest") || strings.Contains(low, "authentication") || strings.Contains(low, "decrypt") || strings.Contains(low, "unsupported security"):
		return host + " refused the SNMPv3 user or one of its passwords."
	case strings.Contains(low, "connection refused"):
		port := p.Port
		if port == 0 {
			port = 161
		}
		return host + " is there, but nothing answers SNMP on UDP port " + strconv.Itoa(port) + ". Check that SNMP is turned on for the interface Fanar reaches."
	case strings.Contains(low, "no such host") || strings.Contains(low, "lookup"):
		return "Fanar could not find " + host + " in DNS."
	}
	return "SNMP to " + host + " failed: " + core.CutRunes(s, 160)
}

func Num(v any) (float64, bool) {
	switch n := v.(type) {
	case int64:
		return float64(n), true
	case uint64:
		return float64(n), true
	}
	return 0, false
}

func u64(v any) (uint64, bool) {
	switch n := v.(type) {
	case int64:
		if n >= 0 {
			return uint64(n), true
		}
	case uint64:
		return n, true
	}
	return 0, false
}

// text shows an octet string as text when it is text.
func Text(v any) string {
	b, ok := v.([]byte)
	if !ok {
		if s, ok := v.(string); ok {
			return s
		}
		return ""
	}
	b = []byte(strings.TrimRight(string(b), "\x00"))
	for _, c := range b {
		if c < 0x20 && c != '\t' && c != '\r' && c != '\n' || c == 0x7f {
			return hexText(b)
		}
	}
	return strings.TrimSpace(string(b))
}

func hexText(b []byte) string {
	p := make([]string, len(b))
	for i, c := range b {
		p[i] = fmt.Sprintf("%02x", c)
	}
	return strings.Join(p, ":")
}

// index returns the last part of an OID under root, as numbers.
func Index(oid, root string) []int {
	rest, ok := strings.CutPrefix(oid, root+".")
	if !ok {
		return nil
	}
	var out []int
	for _, p := range strings.Split(rest, ".") {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil
		}
		out = append(out, n)
	}
	return out
}

// column walks one table column into ifIndex -> value.
func Column(a Asker, root string) (map[int]any, error) {
	vals, err := a.Walk(root, 4*maxIfs)
	out := map[int]any{}
	for _, v := range vals {
		if ix := Index(v.OID, root); len(ix) == 1 {
			out[ix[0]] = v.V
		}
	}
	return out, err
}

// ---------- One poll ----------

type Health struct {
	T      int64     `json:"t"`
	OK     bool      `json:"ok"`
	Error  string    `json:"error,omitempty"`
	Name   string    `json:"name,omitempty"`
	Descr  string    `json:"descr,omitempty"`
	Uptime int64     `json:"uptime"` // seconds since the device started its SNMP agent
	CPU    float64   `json:"cpu"`    // percent, -1 = the device does not say
	Mem    float64   `json:"mem"`
	Ifs    []IfNow   `json:"ifs"`
	Lics   []License `json:"lics,omitempty"` // FortiGate contracts
	Hw     *Hardware `json:"hw,omitempty"`   // serial, model, firmware, as the device says
}

// Hardware is what a device says about itself, for asset details.
type Hardware struct {
	Serial   string `json:"serial,omitempty"`
	Model    string `json:"model,omitempty"`
	Firmware string `json:"firmware,omitempty"`
}

// License is one contract a device reports, such as FortiGuard web filter.
type License struct {
	Name    string `json:"name"`
	Expires int64  `json:"expires"` // unix seconds, 0 = it gave no date
}

type IfNow struct {
	Idx   int     `json:"idx"`
	Name  string  `json:"name"`
	Alias string  `json:"alias,omitempty"`
	Up    bool    `json:"up"`            // the link is up
	Off   bool    `json:"off,omitempty"` // turned off by an admin
	Speed uint64  `json:"speed"`         // bit/s, 0 = not known
	In    float64 `json:"in"`            // bit/s, -1 = not known yet
	Out   float64 `json:"out"`
	Hist  bool    `json:"hist,omitempty"` // has a graph

	Err     float64 `json:"err"`               // errors in and out per minute, -1 = not known yet
	Disc    float64 `json:"disc"`              // dropped packets per minute, -1 = not known yet
	Flaps   int     `json:"flaps,omitempty"`   // times it went up or down in the last 24 hours, as Fanar saw
	Changed int64   `json:"changed,omitempty"` // when it last went up or down, unix seconds, 0 = not known
}

type ifMeta struct {
	name, alias string
	speed       uint64
	off         bool
}

type ctr struct{ in, out uint64 }

// pollState belongs to the one poll that runs for a device at a time.
type pollState struct {
	polls    int
	vendor   string
	hc       bool // 64-bit counters work
	meta     map[int]ifMeta
	prev     map[int]ctr
	prevAt   time.Time
	prevUp   int64
	cpuSince int
	errs     map[int][4]uint64 // in errors, out errors, in drops, out drops
	oper     map[int]bool      // up at the last poll
	flips    map[int][]int64   // when it went up or down, within 24 hours
	lics     []License
	hw       *Hardware
}

func (st *pollState) reset() { *st = pollState{} }

func vendorOf(oid string) string {
	switch {
	case strings.HasPrefix(oid, entFortinet):
		return "fortinet"
	case strings.HasPrefix(oid, entCisco):
		return "cisco"
	}
	return ""
}

// poll asks one device for everything on its graphs.
func poll(a Asker, st *pollState, now time.Time) (Health, error) {
	h := Health{T: now.Unix(), CPU: -1, Mem: -1}
	sys, err := a.Get(OidSysName, OidSysDescr, OidSysObjectID, OidSysUpTime)
	if err != nil {
		return h, err
	}
	if len(sys) == 0 {
		return h, errors.New("the device answered, but shares nothing in the system group")
	}
	h.OK = true
	h.Name = core.CutRunes(Text(sys[OidSysName]), 120)
	h.Descr = core.CutRunes(Text(sys[OidSysDescr]), 300)
	oid, _ := sys[OidSysObjectID].(string)
	ticks, _ := u64(sys[OidSysUpTime])
	h.Uptime = int64(ticks / 100)
	if v := vendorOf(oid); v != st.vendor {
		st.vendor = v
	}
	rebooted := st.prevUp > 0 && h.Uptime+60 < st.prevUp

	// Names, aliases and speeds change rarely: read them now and then.
	if st.meta == nil || st.polls%metaEvery == 0 || rebooted {
		meta := map[int]ifMeta{}
		names, err := Column(a, OidIfName)
		if err != nil {
			return h, err
		}
		if len(names) == 0 {
			if names, err = Column(a, OidIfDescr); err != nil {
				return h, err
			}
		}
		alias, _ := Column(a, oidIfAlias)
		speeds, _ := Column(a, oidIfHighSpeed)
		mbit := true
		if len(speeds) == 0 {
			speeds, _ = Column(a, oidIfSpeed)
			mbit = false
		}
		admin, _ := Column(a, oidIfAdmin)
		for ix, n := range names {
			m := ifMeta{name: core.CutRunes(Text(n), 64), alias: core.CutRunes(Text(alias[ix]), 64)}
			if m.name == "" {
				m.name = "if" + strconv.Itoa(ix)
			}
			if s, ok := u64(speeds[ix]); ok {
				m.speed = s
				if mbit {
					m.speed = s * 1_000_000
				}
			}
			if v, ok := Num(admin[ix]); ok && v == 2 {
				m.off = true
			}
			meta[ix] = m
		}
		st.meta = meta
	}
	oper, err := Column(a, oidIfOper)
	if err != nil {
		return h, err
	}
	errIn, _ := Column(a, oidIfInErr)
	errOut, _ := Column(a, oidIfOutErr)
	discIn, _ := Column(a, oidIfInDisc)
	discOut, _ := Column(a, oidIfOutDisc)
	lastChg, _ := Column(a, oidIfLastChg)
	in, _ := Column(a, oidIfHCIn)
	var out map[int]any
	if len(in) > 0 {
		out, _ = Column(a, oidIfHCOut)
		st.hc = true
	} else {
		in, _ = Column(a, oidIfIn)
		out, _ = Column(a, oidIfOut)
		st.hc = false
	}

	// Rates come from the change since the last poll.
	dt := now.Sub(st.prevAt).Seconds()
	cur := map[int]ctr{}
	curErr := map[int][4]uint64{}
	if st.oper == nil || rebooted {
		st.oper, st.flips = map[int]bool{}, map[int][]int64{}
	}
	dayAgo := now.Unix() - 86400
	idx := make([]int, 0, len(st.meta))
	for ix := range st.meta {
		idx = append(idx, ix)
	}
	sort.Ints(idx)
	for _, ix := range idx {
		if len(h.Ifs) >= maxIfs {
			break
		}
		m := st.meta[ix]
		f := IfNow{Idx: ix, Name: m.name, Alias: m.alias, Speed: m.speed, Off: m.off, In: -1, Out: -1, Err: -1, Disc: -1}
		if v, ok := Num(oper[ix]); ok {
			f.Up = v == 1
		}
		if was, seen := st.oper[ix]; seen && was != f.Up {
			st.flips[ix] = append(st.flips[ix], now.Unix())
		}
		st.oper[ix] = f.Up
		fl := st.flips[ix][:0]
		for _, t := range st.flips[ix] {
			if t > dayAgo {
				fl = append(fl, t)
			}
		}
		st.flips[ix], f.Flaps = fl, len(fl)
		if lc, ok := u64(lastChg[ix]); ok && lc > 0 && ticks >= lc {
			f.Changed = now.Unix() - int64((ticks-lc)/100)
		}
		e1, ok1 := u64(errIn[ix])
		e2, ok2 := u64(errOut[ix])
		e3, ok3 := u64(discIn[ix])
		e4, ok4 := u64(discOut[ix])
		if ok1 || ok2 || ok3 || ok4 {
			now4 := [4]uint64{e1, e2, e3, e4}
			curErr[ix] = now4
			if p, ok := st.errs[ix]; ok && dt >= 1 && !rebooted {
				f.Err = perMinute(p[0]+p[1], now4[0]+now4[1], dt)
				f.Disc = perMinute(p[2]+p[3], now4[2]+now4[3], dt)
			}
		}
		i, ok1 := u64(in[ix])
		o, ok2 := u64(out[ix])
		if ok1 && ok2 {
			cur[ix] = ctr{i, o}
			if p, ok := st.prev[ix]; ok && dt >= 1 && !rebooted {
				f.In, f.Out = rate(p.in, i, dt, st.hc, m.speed), rate(p.out, o, dt, st.hc, m.speed)
			}
		}
		h.Ifs = append(h.Ifs, f)
	}
	st.prev, st.prevAt, st.prevUp, st.errs = cur, now, h.Uptime, curErr

	h.CPU, h.Mem = health(a, st.vendor)
	if st.vendor == "fortinet" && (st.lics == nil || st.polls%metaEvery == 0) {
		st.lics = licenses(a)
	}
	h.Lics = st.lics
	if st.hw == nil || st.polls%(metaEvery*6) == 0 {
		st.hw = hardware(a, st.vendor, h.Descr)
	}
	h.Hw = st.hw
	st.polls++
	return h, nil
}

// rate is bits per second between two counter readings. A 32-bit counter
// that passed its top starts again at 0; a 64-bit one never does, so a lower
// reading means the counter was reset.
func rate(old, new uint64, dt float64, hc bool, speed uint64) float64 {
	var d uint64
	switch {
	case new >= old:
		d = new - old
	case !hc && old <= math.MaxUint32:
		d = new + (1 << 32) - old
	default:
		return -1
	}
	r := float64(d) * 8 / dt
	if speed > 0 && r > float64(speed)*1.5 { // more than the cable can carry: a reset
		return -1
	}
	return math.Round(r)
}

// perMinute is how much a 32-bit error counter grew per minute. A lower
// reading means the counter was reset, which gives -1.
func perMinute(old, new uint64, dt float64) float64 {
	if new < old {
		return -1
	}
	return math.Round(float64(new-old)*600/dt) / 10
}

// licenses reads a FortiGate's contracts and their expiry dates. A device
// that shares none gives an empty list.
func licenses(a Asker) []License {
	out := []License{}
	desc, err := Column(a, oidFgLicDesc)
	if err != nil {
		return out
	}
	exp, _ := Column(a, oidFgLicExp)
	idx := make([]int, 0, len(desc))
	for ix := range desc {
		idx = append(idx, ix)
	}
	sort.Ints(idx)
	for _, ix := range idx {
		if len(out) >= 40 {
			break
		}
		n := core.CutRunes(Text(desc[ix]), 80)
		if n == "" {
			continue
		}
		out = append(out, License{Name: n, Expires: ExpiryTime(Text(exp[ix]))})
	}
	return out
}

var versionRe = regexp.MustCompile(`(?i)\bversion\s+([0-9][0-9A-Za-z.()_-]{0,40})`)

// hardware reads the serial number, model and firmware: from the chassis row
// of ENTITY-MIB, then from FortiGate's own values, then the firmware from the
// system description ("... Version 15.2(7)E8, ..."). Missing values stay empty.
func hardware(a Asker, vendor, descr string) *Hardware {
	hw := &Hardware{}
	if cls, err := Column(a, oidEntClass); err == nil {
		idx := make([]int, 0, len(cls))
		for ix, v := range cls {
			if n, ok := Num(v); ok && n == 3 {
				idx = append(idx, ix)
			}
		}
		sort.Ints(idx)
		if len(idx) > 0 {
			i := "." + strconv.Itoa(idx[0])
			v, _ := a.Get(oidEntSerial+i, oidEntModel+i, oidEntSoftware+i, oidEntFirmware+i)
			hw.Serial = clean(Text(v[oidEntSerial+i]), 64)
			hw.Model = clean(Text(v[oidEntModel+i]), 64)
			hw.Firmware = clean(Text(v[oidEntSoftware+i]), 64)
			if hw.Firmware == "" {
				hw.Firmware = clean(Text(v[oidEntFirmware+i]), 64)
			}
		}
	}
	if vendor == "fortinet" {
		v, _ := a.Get(oidFnSerial, oidFgVersion)
		if s := clean(Text(v[oidFnSerial]), 64); s != "" {
			hw.Serial = s
		}
		if f := clean(Text(v[oidFgVersion]), 64); f != "" {
			hw.Firmware = strings.SplitN(f, ",", 2)[0] // "v7.2.8,build1639,..." -> v7.2.8
		}
	}
	if hw.Firmware == "" {
		if m := versionRe.FindStringSubmatch(descr); m != nil {
			hw.Firmware = strings.TrimRight(m[1], ",.")
		}
	}
	if *hw == (Hardware{}) {
		return &Hardware{}
	}
	return hw
}

// clean keeps one line of printable text.
func clean(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, s)
	return core.CutRunes(strings.TrimSpace(s), n)
}

// ExpiryTime reads a FortiGate expiry such as "Sun Feb 10 21:00:00 2030".
// It gives 0 for text it can't read, such as an empty value.
func ExpiryTime(s string) int64 {
	s = strings.Join(strings.Fields(s), " ")
	for _, f := range []string{"Mon Jan 2 15:04:05 2006", "2006-01-02 15:04:05", "2006-01-02", "Jan 2 2006"} {
		if t, err := time.ParseInLocation(f, s, time.Local); err == nil {
			return t.Unix()
		}
	}
	return 0
}

// health reads CPU and memory where the device shares them.
func health(a Asker, vendor string) (cpu, mem float64) {
	cpu, mem = -1, -1
	switch vendor {
	case "fortinet":
		v, _ := a.Get(oidFgCPU, oidFgMem)
		if n, ok := Num(v[oidFgCPU]); ok {
			cpu = n
		}
		if n, ok := Num(v[oidFgMem]); ok {
			mem = n
		}
	case "cisco":
		if c, _ := Column(a, oidCiscoCPU); len(c) > 0 {
			cpu = average(c)
		}
		used, _ := Column(a, oidCiscoMemUsed)
		free, _ := Column(a, oidCiscoMemFree)
		var u, f float64
		for ix, v := range used {
			x, ok1 := Num(v)
			y, ok2 := Num(free[ix])
			if ok1 && ok2 && (ix == 1 || len(used) == 1) {
				u, f = x, y
			}
		}
		if u+f > 0 {
			mem = math.Round(1000*u/(u+f)) / 10
		}
	}
	if cpu < 0 {
		if c, _ := Column(a, oidHrCPU); len(c) > 0 {
			cpu = average(c)
		}
	}
	if cpu > 100 {
		cpu = 100
	}
	return
}

func average(m map[int]any) float64 {
	var s, n float64
	for _, v := range m {
		if x, ok := Num(v); ok {
			s += x
			n++
		}
	}
	if n == 0 {
		return -1
	}
	return math.Round(10*s/n) / 10
}

// ---------- Short history ----------

type Pt struct {
	T    uint32
	A, B float32
}

// Series keeps the last polls one by one, and 24 hours of 5-minute averages.
type Series struct {
	Raw []Pt
	Agg []Pt
	Cur Pt
	N   int
}

func (s *Series) add(t time.Time, a, b float64) {
	at := uint32(t.Unix())
	s.Raw = append(s.Raw, Pt{at, float32(a), float32(b)})
	if len(s.Raw) > seriesRaw {
		s.Raw = s.Raw[len(s.Raw)-seriesRaw:]
	}
	bt := at - at%seriesStep
	if s.N > 0 && s.Cur.T != bt {
		s.close()
	}
	if s.N == 0 {
		s.Cur = Pt{T: bt}
	}
	s.Cur.A += float32(a)
	s.Cur.B += float32(b)
	s.N++
}

func (s *Series) close() {
	n := float32(s.N)
	s.Agg = append(s.Agg, Pt{s.Cur.T, s.Cur.A / n, s.Cur.B / n})
	if len(s.Agg) > seriesAgg {
		s.Agg = s.Agg[len(s.Agg)-seriesAgg:]
	}
	s.N = 0
}

// points gives [time, a, b] for the last hour (every poll) or 24 hours.
func (s *Series) points(rng string, now time.Time) [][3]float64 {
	out := [][3]float64{}
	if s == nil {
		return out
	}
	r := func(v float32) float64 { return math.Round(float64(v)*10) / 10 }
	if rng == "1h" {
		from := uint32(now.Unix() - 3600)
		for _, p := range s.Raw {
			if p.T >= from {
				out = append(out, [3]float64{float64(p.T), r(p.A), r(p.B)})
			}
		}
		return out
	}
	from := uint32(now.Unix() - 86400)
	for _, p := range s.Agg {
		if p.T >= from {
			out = append(out, [3]float64{float64(p.T), r(p.A), r(p.B)})
		}
	}
	if s.N > 0 {
		n := float32(s.N)
		out = append(out, [3]float64{float64(s.Cur.T), r(s.Cur.A / n), r(s.Cur.B / n)})
	}
	return out
}

// DevHist is what is saved for one device in snmp-history.bin.
type DevHist struct {
	Addr string
	CPU  Series             // A = CPU %, B = memory %
	Ifs  map[string]*Series // by interface name: A = in, B = out, bit/s
}

// ---------- The poller ----------

type snmpRun struct {
	id, addr, prof string
	next           time.Time
	busy           bool
	gen            int  // changes when the target changes
	fresh          bool // start the next poll from nothing
	st             pollState
	now            Health
	hist           *DevHist
}

type Poller struct {
	mu    sync.Mutex
	path  string // snmp.json
	hpath string // snmp-history.bin
	conf  SnmpConf
	runs  map[string]*snmpRun
	every time.Duration
	slots chan struct{}
	saved map[string]*DevHist // loaded at start, handed out as devices appear
	dirty bool
}

func NewPoller(path, hpath string) *Poller {
	p := &Poller{path: path, hpath: hpath, runs: map[string]*snmpRun{}, every: time.Minute, slots: make(chan struct{}, snmpWorkers), saved: map[string]*DevHist{}}
	if b, err := os.ReadFile(path); err == nil {
		var c SnmpConf
		if json.Unmarshal(b, &c) == nil {
			for i := range c.Profiles {
				c.Profiles[i] = c.Profiles[i].opened()
			}
			p.conf = c
		}
	}
	p.loadHistory()
	return p
}

// Profile returns a saved profile, secrets included, for discovery.
func (p *Poller) Profile(id string) (SnmpProfile, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.profile(id)
}

func (p *Poller) profile(id string) (SnmpProfile, bool) {
	for _, x := range p.conf.Profiles {
		if x.ID == id {
			return x, true
		}
	}
	return SnmpProfile{}, false
}

// Sync follows the map: which devices to ask, at which address, with which
// profile, and how often.
func (p *Poller) Sync(c *core.Config) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.every = time.Duration(c.Settings.SnmpEvery) * time.Second
	if p.every <= 0 {
		p.every = time.Minute
	}
	keep := map[string]bool{}
	now := time.Now()
	n := 0
	for _, d := range c.Devices {
		if d.Snmp == "" || d.Addr == "" || d.Paused {
			continue
		}
		keep[d.ID] = true
		r := p.runs[d.ID]
		if r == nil {
			r = &snmpRun{id: d.ID, addr: d.Addr, prof: d.Snmp, next: now.Add(time.Duration(n) * 150 * time.Millisecond)}
			n++
			if h := p.saved[d.ID]; h != nil && h.Addr == d.Addr {
				r.hist = h
			}
			delete(p.saved, d.ID)
			p.runs[d.ID] = r
		}
		if r.addr != d.Addr || r.prof != d.Snmp {
			if r.addr != d.Addr {
				r.hist = nil // another device: its graphs start clean
			}
			r.addr, r.prof = d.Addr, d.Snmp
			r.gen++
			r.fresh = true
			r.now = Health{}
			r.next = now
		}
		if r.hist == nil {
			r.hist = &DevHist{Addr: d.Addr, Ifs: map[string]*Series{}}
		}
		if lim := now.Add(p.every); r.next.After(lim) {
			r.next = lim
		}
	}
	for id := range p.runs {
		if !keep[id] {
			delete(p.runs, id)
		}
	}
}

// Loop runs until stop is closed.
func (p *Poller) Loop(stop <-chan struct{}) {
	t := time.NewTicker(time.Second)
	save := time.NewTicker(snmpSaveEvery)
	defer t.Stop()
	defer save.Stop()
	for {
		select {
		case <-stop:
			return
		case <-save.C:
			p.SaveHistory()
		case now := <-t.C:
			p.tick(now)
		}
	}
}

func (p *Poller) tick(now time.Time) {
	p.mu.Lock()
	var due []*snmpRun
	for _, r := range p.runs {
		if !r.busy && !now.Before(r.next) {
			r.busy = true
			r.next = now.Add(p.every)
			due = append(due, r)
		}
	}
	p.mu.Unlock()
	for _, r := range due {
		go p.run(r)
	}
}

// run polls one device. Only one poll runs for a device at a time, so its
// pollState needs no lock.
func (p *Poller) run(r *snmpRun) {
	p.slots <- struct{}{}
	defer func() { <-p.slots }()
	p.mu.Lock()
	prof, ok := p.profile(r.prof)
	addr, gen, fresh := r.addr, r.gen, r.fresh
	r.fresh = false
	p.mu.Unlock()
	if fresh {
		r.st.reset()
	}
	now := time.Now()
	var h Health
	if !ok {
		h = Health{T: now.Unix(), CPU: -1, Mem: -1, Error: "The SNMP profile for this device was removed. Pick another one in Edit."}
	} else {
		h = askOnce(addr, prof, &r.st, now)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	r.busy = false
	if p.runs[r.id] != r || r.gen != gen {
		return
	}
	p.store(r, h, now)
}

func askOnce(addr string, prof SnmpProfile, st *pollState, now time.Time) Health {
	a, err := DialSNMP(addr, prof, snmpTimeout)
	if err != nil {
		return Health{T: now.Unix(), CPU: -1, Mem: -1, Error: SnmpError(err, addr, prof)}
	}
	defer a.Close()
	h, err := poll(a, st, now)
	if err != nil {
		h.OK = false
		h.Error = SnmpError(err, addr, prof)
	}
	return h
}

// store keeps the result and adds it to the graphs.
func (p *Poller) store(r *snmpRun, h Health, now time.Time) {
	if !h.OK {
		// Keep showing the interfaces from the last good poll, without rates.
		h.Ifs = nil
		for _, f := range r.now.Ifs {
			f.In, f.Out, f.Err, f.Disc = -1, -1, -1, -1
			h.Ifs = append(h.Ifs, f)
		}
		h.Name, h.Descr, h.Lics, h.Hw = r.now.Name, r.now.Descr, r.now.Lics, r.now.Hw
		r.now = h
		return
	}
	if h.CPU >= 0 || h.Mem >= 0 {
		r.hist.CPU.add(now, h.CPU, h.Mem)
	}
	n := 0
	for i := range h.Ifs {
		f := &h.Ifs[i]
		s := r.hist.Ifs[f.Name]
		if s == nil && f.Up && n < maxSeriesIfs && len(r.hist.Ifs) < maxSeriesIfs {
			s = &Series{}
			r.hist.Ifs[f.Name] = s
		}
		if s != nil {
			n++
			f.Hist = true
			if f.In >= 0 && f.Out >= 0 {
				s.add(now, f.In, f.Out)
			}
		}
	}
	r.now = h
	p.dirty = true
}

// Ask runs one poll now, for the Test button. It changes nothing.
func (p *Poller) Ask(addr, profile string) (Health, error) {
	p.mu.Lock()
	prof, ok := p.profile(profile)
	p.mu.Unlock()
	if !ok {
		return Health{}, errors.New("Pick a saved SNMP profile.")
	}
	addr = strings.TrimSpace(addr)
	if addr == "" || strings.ContainsAny(addr, " \t\r\n/\\\"'<>|&;") {
		return Health{}, errors.New("Write the IP address of a device to ask.")
	}
	st := &pollState{}
	h := askOnce(addr, prof, st, time.Now())
	if !h.OK {
		return h, errors.New(h.Error)
	}
	return h, nil
}

// ---------- Saving the profiles ----------

func (p *Poller) View() SnmpView {
	if p == nil {
		return SnmpView{Profiles: []ProfileView{}}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	v := SnmpView{Profiles: []ProfileView{}, File: p.path}
	for _, x := range p.conf.Profiles {
		v.Profiles = append(v.Profiles, x.view())
	}
	return v
}

func (p *Poller) Change(ch ProfileChange) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	c := SnmpConf{Profiles: append([]SnmpProfile{}, p.conf.Profiles...)}
	at := -1
	for i, x := range c.Profiles {
		if x.ID == ch.ID {
			at = i
		}
	}
	id := ch.ID
	switch {
	case ch.Forget:
		if at < 0 {
			return "", errors.New("That profile is already gone.")
		}
		c.Profiles = append(c.Profiles[:at], c.Profiles[at+1:]...)
	case at >= 0:
		np, err := ch.apply(c.Profiles[at])
		if err != nil {
			return "", err
		}
		c.Profiles[at] = np
	default:
		if ch.ID != "" {
			return "", errors.New("That profile is gone. Reload the window.")
		}
		if len(c.Profiles) >= maxProfiles {
			return "", errors.New("Fanar keeps up to 20 SNMP profiles.")
		}
		np, err := ch.apply(SnmpProfile{})
		if err != nil {
			return "", err
		}
		np.ID = newID()
		id = np.ID
		c.Profiles = append(c.Profiles, np)
	}
	if len(c.Profiles) == 0 {
		if err := os.Remove(p.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	} else {
		file := SnmpConf{Profiles: make([]SnmpProfile, len(c.Profiles))}
		for i, pr := range c.Profiles {
			file.Profiles[i] = pr.sealed()
		}
		b, _ := json.MarshalIndent(file, "", " ")
		if err := core.WriteAtomic(p.path, b); err != nil { // created as 0600
			return "", err
		}
	}
	p.conf = c
	for _, r := range p.runs { // ask again soon with the new settings
		if r.prof == id {
			r.gen++
			r.fresh = true
			r.next = time.Now()
		}
	}
	return id, nil
}

// ---------- What the window sees ----------

type SnmpLive struct {
	T      int64             `json:"t"`
	OK     bool              `json:"ok"`
	Error  string            `json:"error,omitempty"`
	Uptime int64             `json:"uptime,omitempty"`
	CPU    float64           `json:"cpu"`
	Mem    float64           `json:"mem"`
	Ports  map[string][4]any `json:"ports,omitempty"` // name -> in, out, speed, up
}

// Live is a short summary of every device, for the map.
func (p *Poller) Live() map[string]SnmpLive {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := map[string]SnmpLive{}
	for id, r := range p.runs {
		h := r.now
		if h.T == 0 {
			continue
		}
		l := SnmpLive{T: h.T, OK: h.OK, Error: h.Error, Uptime: h.Uptime, CPU: h.CPU, Mem: h.Mem}
		if h.OK {
			l.Ports = map[string][4]any{}
			for _, f := range h.Ifs {
				if f.Up && f.In >= 0 {
					l.Ports[f.Name] = [4]any{f.In, f.Out, f.Speed, f.Up}
				}
			}
		}
		out[id] = l
	}
	return out
}

// Device gives everything for one device's panel.
func (p *Poller) Device(id string) (map[string]any, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	r := p.runs[id]
	if r == nil {
		return nil, false
	}
	prof, _ := p.profile(r.prof)
	h := r.now
	if h.Ifs == nil {
		h.Ifs = []IfNow{}
	}
	return map[string]any{"health": h, "profile": prof.Name, "every": int(p.every.Seconds()), "busy": r.busy, "next": r.next.Unix(), "now": time.Now().Unix()}, true
}

// Hardware gives what each device said about itself at its last good poll.
func (p *Poller) Hardware() map[string]Hardware {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := map[string]Hardware{}
	for id, r := range p.runs {
		if r.now.Hw != nil && *r.now.Hw != (Hardware{}) {
			out[id] = *r.now.Hw
		}
	}
	return out
}

// Licenses gives the contracts each device reported at its last good poll.
func (p *Poller) Licenses() map[string][]License {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := map[string][]License{}
	for id, r := range p.runs {
		if len(r.now.Lics) > 0 {
			out[id] = append([]License(nil), r.now.Lics...)
		}
	}
	return out
}

// Points gives a graph: "cpu" for CPU and memory, or an interface name.
func (p *Poller) Points(id, what, rng string) ([][3]float64, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	r := p.runs[id]
	if r == nil || r.hist == nil {
		return nil, false
	}
	if what == "cpu" {
		return r.hist.CPU.points(rng, time.Now()), true
	}
	s := r.hist.Ifs[what]
	if s == nil {
		return nil, false
	}
	return s.points(rng, time.Now()), true
}

// ---------- snmp-history.bin ----------

func (p *Poller) SaveHistory() {
	p.mu.Lock()
	if !p.dirty {
		p.mu.Unlock()
		return
	}
	all := map[string]*DevHist{}
	for id, r := range p.runs {
		if r.hist != nil {
			all[id] = r.hist
		}
	}
	var buf strings.Builder
	err := gob.NewEncoder(&buf).Encode(all)
	p.dirty = false
	p.mu.Unlock()
	if err == nil {
		core.WriteAtomic(p.hpath, []byte(buf.String()))
	}
}

func (p *Poller) loadHistory() {
	f, err := os.Open(p.hpath)
	if err != nil {
		return
	}
	defer f.Close()
	var all map[string]*DevHist
	if gob.NewDecoder(f).Decode(&all) != nil {
		f.Close()
		os.Rename(p.hpath, p.hpath+".damaged")
		return
	}
	for id, h := range all {
		if h != nil && h.Ifs != nil {
			p.saved[id] = h
		}
	}
}

// Public drops the last characters of saved secrets, for people who are not
// admins.
func (v SnmpView) Public() SnmpView {
	out := SnmpView{Profiles: make([]ProfileView, len(v.Profiles))}
	for i, p := range v.Profiles {
		p.CommunityEnd = ""
		out.Profiles[i] = p
	}
	return out
}
