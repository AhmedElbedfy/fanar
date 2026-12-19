package ldap

import (
	"errors"
	"io"
)

// BER classes, as the first two bits of a tag byte.
const (
	universal   = 0x00
	application = 0x40
	context     = 0x80
)

// Universal tags LDAP uses.
const (
	tagBool   = 1
	tagInt    = 2
	tagOctets = 4
	tagEnum   = 10
	tagSeq    = 16
	tagSet    = 17
)

// maxMessage caps one LDAP message, so a bad server can't fill memory.
const maxMessage = 4 << 20

var errBER = errors.New("the directory sent a message Fanar could not read")

// Packet is one BER element. A constructed element has Kids; a primitive one
// has Value.
type Packet struct {
	Class byte
	Cons  bool
	Tag   int
	Value []byte
	Kids  []*Packet
}

// Seq, Set, Octets, Int, Enum, Bool and Ctx build packets.
func Seq(kids ...*Packet) *Packet {
	return &Packet{Class: universal, Cons: true, Tag: tagSeq, Kids: kids}
}
func Set(kids ...*Packet) *Packet {
	return &Packet{Class: universal, Cons: true, Tag: tagSet, Kids: kids}
}
func Octets(s string) *Packet { return &Packet{Class: universal, Tag: tagOctets, Value: []byte(s)} }
func Int(n int) *Packet       { return &Packet{Class: universal, Tag: tagInt, Value: intBytes(n)} }
func Enum(n int) *Packet      { return &Packet{Class: universal, Tag: tagEnum, Value: intBytes(n)} }
func Bool(b bool) *Packet {
	v := byte(0)
	if b {
		v = 0xff
	}
	return &Packet{Class: universal, Tag: tagBool, Value: []byte{v}}
}

// App is an application-class element, the LDAP operations.
func App(tag int, kids ...*Packet) *Packet {
	return &Packet{Class: application, Cons: true, Tag: tag, Kids: kids}
}

// Ctx is a primitive context-class element.
func Ctx(tag int, v string) *Packet { return &Packet{Class: context, Tag: tag, Value: []byte(v)} }

// CtxCons is a constructed context-class element.
func CtxCons(tag int, kids ...*Packet) *Packet {
	return &Packet{Class: context, Cons: true, Tag: tag, Kids: kids}
}

func intBytes(n int) []byte {
	var b []byte
	for {
		b = append([]byte{byte(n)}, b...)
		n >>= 8
		if (n == 0 && b[0]&0x80 == 0) || (n == -1 && b[0]&0x80 != 0) {
			return b
		}
	}
}

// IntValue reads an INTEGER or ENUMERATED value.
func (p *Packet) IntValue() int {
	if p == nil || len(p.Value) == 0 || len(p.Value) > 8 {
		return -1
	}
	n := int(int8(p.Value[0]))
	for _, c := range p.Value[1:] {
		n = n<<8 | int(c)
	}
	return n
}

// Text reads an OCTET STRING.
func (p *Packet) Text() string {
	if p == nil {
		return ""
	}
	return string(p.Value)
}

// Kid returns the i-th child, or nil.
func (p *Packet) Kid(i int) *Packet {
	if p == nil || i < 0 || i >= len(p.Kids) {
		return nil
	}
	return p.Kids[i]
}

// Bytes encodes the packet.
func (p *Packet) Bytes() []byte {
	v := p.Value
	if p.Cons {
		v = nil
		for _, k := range p.Kids {
			v = append(v, k.Bytes()...)
		}
	}
	id := p.Class | byte(p.Tag&0x1f)
	if p.Cons {
		id |= 0x20
	}
	out := []byte{id}
	n := len(v)
	switch {
	case n < 0x80:
		out = append(out, byte(n))
	case n < 0x100:
		out = append(out, 0x81, byte(n))
	case n < 0x10000:
		out = append(out, 0x82, byte(n>>8), byte(n))
	default:
		out = append(out, 0x84, byte(n>>24), byte(n>>16), byte(n>>8), byte(n))
	}
	return append(out, v...)
}

// Parse decodes one element from b and returns what is left.
func Parse(b []byte) (*Packet, []byte, error) { return parse(b, 0) }

func parse(b []byte, depth int) (*Packet, []byte, error) {
	if depth > 32 || len(b) < 2 {
		return nil, nil, errBER
	}
	id := b[0]
	if id&0x1f == 0x1f { // long tags are not used by LDAP
		return nil, nil, errBER
	}
	p := &Packet{Class: id & 0xc0, Cons: id&0x20 != 0, Tag: int(id & 0x1f)}
	n, head, err := length(b[1:])
	if err != nil {
		return nil, nil, err
	}
	b = b[1+head:]
	if n > len(b) {
		return nil, nil, errBER
	}
	v, rest := b[:n], b[n:]
	if !p.Cons {
		p.Value = v
		return p, rest, nil
	}
	for len(v) > 0 {
		k, more, err := parse(v, depth+1)
		if err != nil {
			return nil, nil, err
		}
		p.Kids = append(p.Kids, k)
		v = more
	}
	return p, rest, nil
}

// length reads a definite length and says how many bytes it took.
func length(b []byte) (n, used int, err error) {
	if len(b) == 0 {
		return 0, 0, errBER
	}
	if b[0] < 0x80 {
		return int(b[0]), 1, nil
	}
	k := int(b[0] & 0x7f)
	if k == 0 || k > 4 || len(b) < 1+k { // indefinite lengths are not LDAP
		return 0, 0, errBER
	}
	for _, c := range b[1 : 1+k] {
		n = n<<8 | int(c)
	}
	if n > maxMessage {
		return 0, 0, errBER
	}
	return n, 1 + k, nil
}

// Read reads one whole element from r.
func Read(r io.Reader) (*Packet, error) {
	head := make([]byte, 2)
	if _, err := io.ReadFull(r, head); err != nil {
		return nil, err
	}
	lenBytes := []byte{head[1]}
	if head[1] >= 0x80 {
		k := int(head[1] & 0x7f)
		if k == 0 || k > 4 {
			return nil, errBER
		}
		more := make([]byte, k)
		if _, err := io.ReadFull(r, more); err != nil {
			return nil, err
		}
		lenBytes = append(lenBytes, more...)
	}
	n, _, err := length(lenBytes)
	if err != nil {
		return nil, err
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, err
	}
	p, _, err := Parse(append(append([]byte{head[0]}, lenBytes...), body...))
	return p, err
}
