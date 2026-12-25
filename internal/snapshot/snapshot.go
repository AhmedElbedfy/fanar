package snapshot

import (
	"archive/zip"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"

	"fanar/internal/core"
	"fanar/internal/secrets"
)

const (
	magic      = "FANARBK1"
	argonTime  = 3
	argonMem   = 64 * 1024 // KiB
	argonLanes = 4
	MinPass    = 12
	MaxBytes   = 256 << 20 // the whole file, and what it holds once opened
	maxFiles   = 20000
	Pending    = "restore-pending" // a checked restore waits here for the next start
	before     = "before-restore-" // the data as it was, kept after a restore
	ready      = ".ready"
)

// For tests: how keys are sealed and opened.
var (
	isSealed = secrets.Sealed
	open     = secrets.Open
	seal     = secrets.Seal
)

// skip says which files never go into a backup: temporary files, the
// one-time setup code, earlier restores, the log of the server itself and
// what it wrote about this start (server-info.json).
func skip(rel string) bool {
	base := path.Base(rel)
	top := strings.SplitN(rel, "/", 2)[0]
	return top == Pending || strings.HasPrefix(top, before) || base == ".write-test" || base == "setup-code.txt" || base == "server-info.json" ||
		strings.HasSuffix(base, ".tmp") || strings.HasSuffix(base, ".damaged") || base == "fanar.log"
}

// Manifest describes a backup file.
type Manifest struct {
	App      string   `json:"app"` // Fanar's version that made it
	Made     int64    `json:"made"`
	Host     string   `json:"host"`
	Files    int      `json:"files"`
	Bytes    int64    `json:"bytes"`
	Opened   []Opened `json:"opened"`   // keys that were sealed on the PC that made it
	Unsealed int      `json:"unsealed"` // keys that stayed sealed because they would not open
}

// Opened points at one key, by file and JSON path.
type Opened struct {
	File string `json:"file"`
	Path []any  `json:"path"` // object keys (strings) and list places (numbers)
}

// Export writes the whole data folder, encrypted with pass, to w.
func Export(dir, pass, version string, w io.Writer) (Manifest, error) {
	if len([]rune(pass)) < MinPass {
		return Manifest{}, fmt.Errorf("Use a passphrase of at least %d characters.", MinPass)
	}
	host, _ := os.Hostname()
	man := Manifest{App: version, Made: time.Now().Unix(), Host: host, Opened: []Opened{}}
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if skip(rel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if strings.HasSuffix(rel, ".json") {
			b, err = unseal(rel, b, &man)
			if err != nil {
				return err
			}
		}
		man.Files++
		man.Bytes += int64(len(b))
		if man.Bytes > MaxBytes || man.Files > maxFiles {
			return errors.New("the data folder is larger than a backup can hold (256 MB)")
		}
		f, err := zw.Create(rel)
		if err != nil {
			return err
		}
		_, err = f.Write(b)
		return err
	})
	if err != nil {
		return Manifest{}, err
	}
	mb, _ := json.MarshalIndent(man, "", " ")
	f, _ := zw.Create("manifest.json")
	f.Write(mb)
	if err := zw.Close(); err != nil {
		return Manifest{}, err
	}
	return man, encrypt(pass, zb.Bytes(), w)
}

// unseal opens every DPAPI-sealed string in a JSON file and notes where it was.
func unseal(file string, b []byte, man *Manifest) ([]byte, error) {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var v any
	if d.Decode(&v) != nil {
		return b, nil // not JSON after all: kept as it is
	}
	changed := false
	var walk func(x any, at []any) any
	walk = func(x any, at []any) any {
		switch t := x.(type) {
		case map[string]any:
			for k, c := range t {
				t[k] = walk(c, append(slices.Clone(at), k))
			}
		case []any:
			for i, c := range t {
				t[i] = walk(c, append(slices.Clone(at), i))
			}
		case string:
			if isSealed(t) {
				plain, err := open(t)
				if err != nil {
					man.Unsealed++
					return t
				}
				man.Opened = append(man.Opened, Opened{File: file, Path: at})
				changed = true
				return plain
			}
		}
		return x
	}
	v = walk(v, nil)
	if !changed {
		return b, nil
	}
	return json.MarshalIndent(v, "", " ")
}

func encrypt(pass string, plain []byte, w io.Writer) error {
	salt, nonce := make([]byte, 16), make([]byte, 12)
	rand.Read(salt)
	rand.Read(nonce)
	head := header(argonTime, argonMem, argonLanes, salt, nonce)
	g, err := aead(pass, salt, argonTime, argonMem, argonLanes)
	if err != nil {
		return err
	}
	if _, err := w.Write(head); err != nil {
		return err
	}
	_, err = w.Write(g.Seal(nil, nonce, plain, head))
	return err
}

func header(t, m uint32, p uint8, salt, nonce []byte) []byte {
	h := []byte(magic)
	h = binary.BigEndian.AppendUint32(h, t)
	h = binary.BigEndian.AppendUint32(h, m)
	h = append(h, p)
	h = append(h, salt...)
	return append(h, nonce...)
}

const headLen = len(magic) + 4 + 4 + 1 + 16 + 12

func aead(pass string, salt []byte, t, m uint32, p uint8) (cipher.AEAD, error) {
	key := argon2.IDKey([]byte(pass), salt, t, m, p, 32)
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

// Backup is an opened, checked backup file.
type Backup struct {
	Manifest Manifest
	files    map[string][]byte
}

// Open decrypts and checks a backup file. Nothing on disk changes.
func Open(data []byte, pass string) (*Backup, error) {
	if len(data) < headLen+16 || string(data[:len(magic)]) != magic {
		return nil, errors.New("That is not a Fanar backup file.")
	}
	if len(data) > MaxBytes+headLen+16 {
		return nil, errors.New("That file is larger than a Fanar backup can be.")
	}
	h := data[:headLen]
	t := binary.BigEndian.Uint32(h[8:12])
	m := binary.BigEndian.Uint32(h[12:16])
	p := h[16]
	if t < 1 || t > 10 || m < 8*1024 || m > 1024*1024 || p < 1 || p > 16 {
		return nil, errors.New("That backup file is damaged.")
	}
	g, err := aead(pass, h[17:33], t, m, p)
	if err != nil {
		return nil, err
	}
	plain, err := g.Open(nil, h[33:45], data[headLen:], h)
	if err != nil {
		return nil, ErrWrongPassphrase
	}
	zr, err := zip.NewReader(bytes.NewReader(plain), int64(len(plain)))
	if err != nil || len(zr.File) > maxFiles+1 {
		return nil, errors.New("That backup file is damaged.")
	}
	bk := &Backup{files: map[string][]byte{}}
	var total int64
	for _, f := range zr.File {
		name := f.Name
		if !safeName(name) {
			return nil, fmt.Errorf("The backup holds a file with a name Fanar does not accept: %q.", name)
		}
		if f.UncompressedSize64 > MaxBytes {
			return nil, errors.New("A file in the backup is too large.")
		}
		rc, err := f.Open()
		if err != nil {
			return nil, errors.New("That backup file is damaged.")
		}
		b, err := io.ReadAll(io.LimitReader(rc, MaxBytes+1))
		rc.Close()
		if err != nil {
			return nil, errors.New("That backup file is damaged.")
		}
		if total += int64(len(b)); total > MaxBytes {
			return nil, errors.New("The backup is larger than Fanar can restore (256 MB).")
		}
		bk.files[name] = b
	}
	mb, ok := bk.files["manifest.json"]
	if !ok || json.Unmarshal(mb, &bk.Manifest) != nil || bk.Manifest.App == "" {
		return nil, errors.New("The backup has no list of its contents.")
	}
	delete(bk.files, "manifest.json")
	if err := bk.check(); err != nil {
		return nil, err
	}
	return bk, nil
}

// safeName accepts plain relative paths inside the data folder only.
func safeName(n string) bool {
	if n == "" || len(n) > 200 || strings.ContainsAny(n, "\\:\x00") || strings.HasPrefix(n, "/") || path.Clean(n) != n || strings.HasPrefix(n, "../") || n == ".." {
		return false
	}
	return n == "manifest.json" || !skip(n)
}

// check makes sure the backup would give a Fanar that starts: the map, when
// there is one, loads and passes its own checks, and every JSON file is JSON.
func (b *Backup) check() error {
	if fb, ok := b.files["fanar.json"]; ok { // a Fanar that never saved its map has none
		c := core.DefaultConfig()
		if err := json.Unmarshal(fb, c); err != nil {
			return errors.New("The map in the backup can't be read.")
		}
		if err := c.Clean(); err != nil {
			return fmt.Errorf("The map in the backup is not valid: %v", err)
		}
	}
	for name, f := range b.files {
		if strings.HasSuffix(name, ".json") && !json.Valid(f) {
			return fmt.Errorf("%s in the backup is damaged.", name)
		}
	}
	return nil
}

// ErrWrongPassphrase is a passphrase that does not open the file. The
// server counts these, like wrong passwords.
var ErrWrongPassphrase = errors.New("The passphrase is wrong, or the file was changed or damaged.")

// HasAdmin reports whether the backup's accounts include a local admin that
// can sign in (not one from the directory, not turned off).
func (b *Backup) HasAdmin() bool {
	var v any
	if json.Unmarshal(b.files["users.json"], &v) != nil {
		return false
	}
	found := false
	var walk func(x any)
	walk = func(x any) {
		switch t := x.(type) {
		case map[string]any:
			if t["role"] == "admin" && t["source"] == nil && t["disabled"] != true {
				found = true
			}
			for _, c := range t {
				walk(c)
			}
		case []any:
			for _, c := range t {
				walk(c)
			}
		}
	}
	walk(v)
	return found
}

// Has reports whether the backup holds a file.
func (b *Backup) Has(name string) bool { _, ok := b.files[name]; return ok }

// Files lists what the backup holds, with sizes.
func (b *Backup) Files() map[string]int {
	out := map[string]int{}
	for n, f := range b.files {
		out[n] = len(f)
	}
	return out
}

// Stage writes the backup into <dir>/restore-pending, with keys sealed
// again for this PC. The data folder itself is changed only at the next
// start, by Apply, so nothing running sees half a restore.
func (b *Backup) Stage(dir string) error {
	pd := filepath.Join(dir, Pending)
	if err := os.RemoveAll(pd); err != nil {
		return err
	}
	byFile := map[string][][]any{}
	for _, o := range b.Manifest.Opened {
		byFile[o.File] = append(byFile[o.File], o.Path)
	}
	for name, data := range b.files {
		if paths := byFile[name]; len(paths) > 0 {
			var err error
			if data, err = reseal(data, paths); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
		p := filepath.Join(pd, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			return err
		}
		if err := core.WriteAtomic(p, data); err != nil {
			return err
		}
	}
	mb, _ := json.Marshal(b.Manifest)
	return core.WriteAtomic(filepath.Join(pd, ready), mb) // last: only a complete stage is applied
}

func reseal(b []byte, paths [][]any) ([]byte, error) {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return nil, err
	}
	for _, p := range paths {
		if len(p) == 0 {
			continue
		}
		var at any = v
		for i, k := range p {
			last := i == len(p)-1
			switch c := at.(type) {
			case map[string]any:
				ks, ok := k.(string)
				if !ok {
					return nil, errors.New("a key's place does not match")
				}
				if last {
					if s, ok := c[ks].(string); ok {
						c[ks] = seal(s)
					}
				} else {
					at = c[ks]
				}
			case []any:
				n, ok := index(k)
				if !ok || n < 0 || n >= len(c) {
					return nil, errors.New("a key's place does not match")
				}
				if last {
					if s, ok := c[n].(string); ok {
						c[n] = seal(s)
					}
				} else {
					at = c[n]
				}
			default:
				return nil, errors.New("a key's place does not match")
			}
		}
	}
	return json.MarshalIndent(v, "", " ")
}

func index(k any) (int, bool) {
	switch n := k.(type) {
	case float64:
		return int(n), n == float64(int(n))
	case json.Number:
		i, err := n.Int64()
		return int(i), err == nil
	case int:
		return n, true
	}
	return 0, false
}

// Apply finishes a staged restore. Call it at start, before anything opens
// the data folder. The data as it was moves to before-restore-<time>; it
// returns that folder's name, or "" when there was nothing to apply.
func Apply(dir string) (string, error) {
	pd := filepath.Join(dir, Pending)
	if _, err := os.Stat(filepath.Join(pd, ready)); err != nil {
		os.RemoveAll(pd) // an unfinished stage is never applied
		return "", nil
	}
	keep := before + time.Now().Format("2006-01-02-150405")
	kd := filepath.Join(dir, keep)
	if err := os.MkdirAll(kd, 0o700); err != nil {
		return "", err
	}
	es, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, e := range es {
		n := e.Name()
		if n == Pending || strings.HasPrefix(n, before) {
			continue
		}
		if err := os.Rename(filepath.Join(dir, n), filepath.Join(kd, n)); err != nil {
			return "", fmt.Errorf("moving %s aside: %w", n, err)
		}
	}
	ps, err := os.ReadDir(pd)
	if err != nil {
		return "", err
	}
	for _, e := range ps {
		if e.Name() == ready {
			continue
		}
		if err := os.Rename(filepath.Join(pd, e.Name()), filepath.Join(dir, e.Name())); err != nil {
			return "", fmt.Errorf("restoring %s: %w", e.Name(), err)
		}
	}
	// The server's log and the audit log carry on: who did what, including
	// this restore, is never replaced by an older copy. The backup's audit
	// log is kept beside it.
	if _, err := os.Stat(filepath.Join(dir, "audit.jsonl")); err == nil {
		os.Rename(filepath.Join(dir, "audit.jsonl"), filepath.Join(dir, "audit-from-backup.jsonl"))
	}
	for _, n := range []string{"fanar.log", "audit.jsonl"} {
		os.Rename(filepath.Join(kd, n), filepath.Join(dir, n))
	}
	return keep, os.RemoveAll(pd)
}
