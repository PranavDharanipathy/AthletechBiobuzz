package ngit

import (
	"bytes"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"sort"
	"strconv"
	"strings"
)

type OID [20]byte

func (o OID) String() string { return hex.EncodeToString(o[:]) }

func ParseOID(s string) (o OID, ok bool) {
	if len(s) != 40 {
		return o, false
	}
	_, err := hex.Decode(o[:], []byte(s))
	return o, err == nil
}

const Gitlink = 0o160000

type Entry struct {
	Path  string
	OID   OID
	Mode  uint32
	Stage int
	ITA   bool // git add -N: not in the next commit yet
}

// cached tree ids the index keeps for folders that haven't changed since they were last written
type cacheTree struct {
	valid bool
	oid   OID
	sub   map[string]*cacheTree
}

type index struct {
	entries []Entry // sorted by path
	trees   *cacheTree
}

var errIndex = errors.New("index format ngit doesn't read")

func parseIndex(b []byte) (*index, error) {
	if len(b) < 32 || string(b[:4]) != "DIRC" {
		return nil, errIndex
	}
	body, sum := b[:len(b)-20], b[len(b)-20:]
	if h := sha1.Sum(body); !bytes.Equal(h[:], sum) && !bytes.Equal(sum, make([]byte, 20)) {
		return nil, errors.New("index checksum is wrong")
	}
	version, count := binary.BigEndian.Uint32(b[4:]), int(binary.BigEndian.Uint32(b[8:]))
	if version < 2 || version > 4 {
		return nil, errIndex
	}
	ix := &index{entries: make([]Entry, 0, min(count, len(b)/62))}
	p, last := 12, ""
	for range count {
		if p+62 > len(body) {
			return nil, errIndex
		}
		start := p
		e := Entry{Mode: binary.BigEndian.Uint32(b[p+24:])}
		copy(e.OID[:], b[p+40:])
		flags := binary.BigEndian.Uint16(b[p+60:])
		e.Stage = int(flags >> 12 & 3)
		p += 62
		if flags&0x4000 != 0 {
			if p+2 > len(body) {
				return nil, errIndex
			}
			e.ITA = binary.BigEndian.Uint16(b[p:])&0x2000 != 0
			p += 2
		}
		if version == 4 {
			strip, n := varint(body[p:])
			p += n
			end := bytes.IndexByte(body[p:], 0)
			if n == 0 || end < 0 || strip > len(last) {
				return nil, errIndex
			}
			e.Path = last[:len(last)-strip] + string(b[p:p+end])
			p += end + 1
		} else {
			end := bytes.IndexByte(body[p:], 0)
			if end < 0 {
				return nil, errIndex
			}
			e.Path = string(b[p : p+end])
			p = start + (p+end-start)/8*8 + 8
		}
		if e.Mode == 0o40000 {
			return nil, errIndex
		}
		last = e.Path
		ix.entries = append(ix.entries, e)
	}
	for p+8 <= len(body) {
		sig, n := string(b[p:p+4]), int(binary.BigEndian.Uint32(b[p+4:]))
		p += 8
		if n > len(body)-p {
			return nil, errIndex
		}
		switch {
		case sig == "TREE":
			ix.trees, _ = parseCacheTree(body[p : p+n])
		case sig[0] >= 'a': // link, sdir: needed to read the entries right
			return nil, errIndex
		}
		p += n
	}
	return ix, nil
}

// the pack format's offset varint
func varint(b []byte) (v, n int) {
	for n < len(b) {
		c := b[n]
		n++
		v = v<<7 | int(c&0x7f)
		if c&0x80 == 0 {
			return v, n
		}
		v++
	}
	return 0, 0
}

func parseCacheTree(b []byte) (*cacheTree, []byte) {
	end := bytes.IndexByte(b, 0)
	if end < 0 {
		return nil, nil
	}
	b = b[end+1:]
	line, rest, ok := bytes.Cut(b, []byte{'\n'})
	if !ok {
		return nil, nil
	}
	a, c, _ := strings.Cut(string(line), " ")
	count, err1 := strconv.Atoi(a)
	subs, err2 := strconv.Atoi(c)
	if err1 != nil || err2 != nil {
		return nil, nil
	}
	t := &cacheTree{valid: count >= 0, sub: map[string]*cacheTree{}}
	if t.valid {
		if len(rest) < 20 {
			return nil, nil
		}
		copy(t.oid[:], rest)
		rest = rest[20:]
	}
	for range subs {
		name, _, _ := bytes.Cut(rest, []byte{0})
		var s *cacheTree
		if s, rest = parseCacheTree(rest); s == nil {
			return nil, nil
		}
		t.sub[string(name)] = s
	}
	return t, rest
}

func (ix *index) under(prefix string) []Entry {
	lo := sort.Search(len(ix.entries), func(i int) bool { return ix.entries[i].Path >= prefix })
	hi := lo + sort.Search(len(ix.entries)-lo, func(i int) bool { return !strings.HasPrefix(ix.entries[lo+i].Path, prefix) })
	return ix.entries[lo:hi]
}

// Tracked is git ls-files -s, from the index a running commit uses when there is one.
func (r *Repo) Tracked() ([]Entry, error) {
	ix, err := r.index()
	if err != nil {
		return nil, err
	}
	return ix.entries, nil
}

func (r *Repo) loadIndex() (*index, error) {
	path := r.dir + "/index"
	if f := os.Getenv("GIT_INDEX_FILE"); f != "" {
		path = r.abs(f)
	}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return &index{}, nil
	}
	if err == nil && !r.sha256 {
		if ix, err := parseIndex(b); err == nil {
			return ix, nil
		}
	}
	return r.indexFromGit()
}

func (r *Repo) indexFromGit() (*index, error) {
	out, err := r.git("ls-files", "-s", "-z")
	if err != nil {
		return nil, err
	}
	ix := &index{}
	for _, l := range strings.Split(string(out), "\x00") {
		meta, path, ok := strings.Cut(l, "\t")
		f := strings.Fields(meta)
		if !ok || len(f) != 3 {
			continue
		}
		mode, _ := strconv.ParseUint(f[0], 8, 32)
		oid, ok := ParseOID(f[1])
		if !ok {
			return nil, errIndex
		}
		stage, _ := strconv.Atoi(f[2])
		ix.entries = append(ix.entries, Entry{Path: path, OID: oid, Mode: uint32(mode), Stage: stage})
	}
	return ix, nil
}
