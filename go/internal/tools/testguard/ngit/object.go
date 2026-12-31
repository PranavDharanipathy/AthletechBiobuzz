package ngit

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"crypto/sha1"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
)

type pack struct {
	path  string
	idx   []byte
	count int
	open  func() (*os.File, error)
}

func (r *Repo) loadObjectDirs() []string {
	dirs := []string{r.common + "/objects"}
	if b, err := os.ReadFile(dirs[0] + "/info/alternates"); err == nil {
		for l := range strings.Lines(string(b)) {
			if l = strings.TrimSpace(l); l != "" && l[0] != '#' {
				if !filepath.IsAbs(l) {
					l = filepath.Join(dirs[0], l)
				}
				dirs = append(dirs, filepath.ToSlash(l))
			}
		}
	}
	return dirs
}

func (r *Repo) loadPacks() []*pack {
	var out []*pack
	for _, d := range r.stores() {
		names, _ := os.ReadDir(d + "/pack")
		for _, e := range names {
			if !strings.HasSuffix(e.Name(), ".idx") {
				continue
			}
			n := d + "/pack/" + e.Name()
			b, err := os.ReadFile(n)
			if err != nil || len(b) < 8+1024+40 || string(b[:4]) != "\xfftOc" || binary.BigEndian.Uint32(b[4:]) != 2 {
				continue
			}
			p := &pack{path: strings.TrimSuffix(n, ".idx") + ".pack", idx: b}
			p.count = int(binary.BigEndian.Uint32(b[8+255*4:]))
			if len(b) < 8+1024+p.count*28+40 {
				continue
			}
			p.open = sync.OnceValues(func() (*os.File, error) {
				f, err := os.Open(p.path)
				if err == nil {
					r.mu.Lock()
					r.opened = append(r.opened, f)
					r.mu.Unlock()
				}
				return f, err
			})
			out = append(out, p)
		}
	}
	return out
}

func (p *pack) find(o OID) (int64, bool) {
	at := func(i int) int { return int(binary.BigEndian.Uint32(p.idx[8+i*4:])) }
	lo, hi := 0, at(int(o[0]))
	if o[0] > 0 {
		lo = at(int(o[0]) - 1)
	}
	name := func(i int) []byte { return p.idx[8+1024+i*20:][:20] }
	i := lo + sort.Search(hi-lo, func(i int) bool { return bytes.Compare(name(lo+i), o[:]) >= 0 })
	if i >= hi || !bytes.Equal(name(i), o[:]) {
		return 0, false
	}
	offs := 8 + 1024 + p.count*24
	v := binary.BigEndian.Uint32(p.idx[offs+i*4:])
	if v&0x80000000 == 0 {
		return int64(v), true
	}
	big := offs + p.count*4 + int(v&0x7fffffff)*8
	if big+8 > len(p.idx) {
		return 0, false
	}
	return int64(binary.BigEndian.Uint64(p.idx[big:])), true
}

var kinds = [...]string{1: "commit", 2: "tree", 3: "blob", 4: "tag"}
var errObject = errors.New("damaged git object")

func (r *Repo) packed(p *pack, off int64) (string, []byte, error) {
	f, err := p.open()
	if err != nil {
		return "", nil, err
	}
	in := bufio.NewReader(io.NewSectionReader(f, off, 1<<62))
	c, err := in.ReadByte()
	if err != nil {
		return "", nil, err
	}
	kind, size, shift := int(c>>4&7), int64(c&15), 4
	for c&0x80 != 0 {
		if c, err = in.ReadByte(); err != nil {
			return "", nil, err
		}
		size |= int64(c&0x7f) << shift
		shift += 7
	}
	var name string
	var base []byte
	switch kind {
	case 1, 2, 3, 4:
		name = kinds[kind]
	case 6:
		var b []byte
		for c = 0x80; c&0x80 != 0; {
			if c, err = in.ReadByte(); err != nil {
				return "", nil, err
			}
			b = append(b, c)
		}
		back, _ := varint(b)
		if back <= 0 || int64(back) >= off {
			return "", nil, errObject
		}
		name, base, err = r.packed(p, off-int64(back))
	case 7:
		var o OID
		if _, err = io.ReadFull(in, o[:]); err == nil {
			name, base, err = r.object(o)
		}
	default:
		return "", nil, errObject
	}
	if err != nil {
		return "", nil, err
	}
	data, err := inflate(in, size)
	if err != nil || kind < 5 {
		return name, data, err
	}
	data, err = undelta(base, data)
	return name, data, err
}

func inflate(in io.Reader, size int64) ([]byte, error) {
	z, err := zlib.NewReader(in)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	out := make([]byte, size)
	_, err = io.ReadFull(z, out)
	return out, err
}

func undelta(base, d []byte) ([]byte, error) {
	le := func() int {
		v, s := 0, 0
		for len(d) > 0 {
			c := d[0]
			d = d[1:]
			v |= int(c&0x7f) << s
			s += 7
			if c&0x80 == 0 {
				break
			}
		}
		return v
	}
	if le() != len(base) {
		return nil, errObject
	}
	size := le()
	out := make([]byte, 0, size)
	for len(d) > 0 {
		op := d[0]
		d = d[1:]
		if op&0x80 == 0 {
			if op == 0 || int(op) > len(d) {
				return nil, errObject
			}
			out = append(out, d[:op]...)
			d = d[op:]
			continue
		}
		off, n := 0, 0
		for i := range 7 {
			if op>>i&1 == 0 {
				continue
			}
			if len(d) == 0 {
				return nil, errObject
			}
			if i < 4 {
				off |= int(d[0]) << (8 * i)
			} else {
				n |= int(d[0]) << (8 * (i - 4))
			}
			d = d[1:]
		}
		if n == 0 {
			n = 0x10000
		}
		if off+n > len(base) {
			return nil, errObject
		}
		out = append(out, base[off:off+n]...)
	}
	if len(out) != size {
		return nil, errObject
	}
	return out, nil
}

func (r *Repo) object(o OID) (string, []byte, error) {
	h := o.String()
	for _, d := range r.stores() {
		b, err := os.ReadFile(d + "/" + h[:2] + "/" + h[2:])
		if err != nil {
			continue
		}
		z, err := zlib.NewReader(bytes.NewReader(b))
		if err != nil {
			return "", nil, err
		}
		if b, err = io.ReadAll(z); err != nil {
			return "", nil, err
		}
		head, data, _ := bytes.Cut(b, []byte{0})
		kind, size, _ := strings.Cut(string(head), " ")
		if n, err := strconv.Atoi(size); err != nil || n != len(data) {
			return "", nil, errObject
		}
		return kind, data, nil
	}
	for _, p := range r.packs() {
		if off, ok := p.find(o); ok {
			return r.packed(p, off)
		}
	}
	return "", nil, fmt.Errorf("no object %s", h)
}

func (r *Repo) read(kind string, o OID) ([]byte, error) {
	if !r.sha256 {
		if k, data, err := r.object(o); err == nil && k == kind && hash(kind, data) == o {
			return data, nil
		}
	}
	return r.git("cat-file", kind, o.String())
}

func (r *Repo) Blob(o OID) ([]byte, error) { return r.read("blob", o) }

func hash(kind string, data []byte) (o OID) {
	h := sha1.New()
	fmt.Fprintf(h, "%s %d\x00", kind, len(data))
	h.Write(data)
	h.Sum(o[:0])
	return o
}

// Is says whether a work tree file still is that blob (line endings aside: autocrlf).
func (o OID) Is(data []byte) bool {
	if hash("blob", data) == o {
		return true
	}
	return bytes.IndexByte(data, '\r') >= 0 && hash("blob", bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))) == o
}

// FilesAt is git ls-tree -r of a commit, only the files under these prefixes ("" = all).
func (r *Repo) FilesAt(commit OID, prefixes ...string) (map[string]OID, error) {
	data, err := r.read("commit", commit)
	if err != nil {
		return nil, err
	}
	root, ok := ParseOID(field(data, "tree"))
	if !ok {
		return nil, errObject
	}
	ix, err := r.index()
	if err != nil {
		return nil, err
	}
	out := map[string]OID{}
	return out, r.tree(root, "", prefixes, ix, ix.trees, out)
}

func (r *Repo) tree(o OID, at string, prefixes []string, ix *index, c *cacheTree, out map[string]OID) error {
	if c != nil && c.valid && c.oid == o {
		for _, p := range prefixes {
			if strings.HasPrefix(at, p) {
				p = at
			} else if !strings.HasPrefix(p, at) {
				continue // the other prefixes' folders may well have changed
			}
			for _, e := range ix.under(p) {
				if e.Mode != Gitlink {
					out[e.Path] = e.OID
				}
			}
		}
		return nil
	}
	b, err := r.read("tree", o)
	if err != nil {
		return err
	}
	for len(b) > 0 {
		head, rest, ok := bytes.Cut(b, []byte{0})
		mode, name, ok2 := strings.Cut(string(head), " ")
		if !ok || !ok2 || len(rest) < 20 {
			return errObject
		}
		oid := OID(rest[:20])
		b = rest[20:]
		path := at + name
		isTree := mode == "40000"
		if isTree {
			path += "/"
		}
		wanted := false
		for _, p := range prefixes {
			wanted = wanted || strings.HasPrefix(path, p) || isTree && strings.HasPrefix(p, path)
		}
		switch {
		case !wanted || mode == "160000":
		case isTree:
			var sub *cacheTree
			if c != nil {
				sub = c.sub[name]
			}
			if err := r.tree(oid, path, prefixes, ix, sub, out); err != nil {
				return err
			}
		default:
			out[path] = oid
		}
	}
	return nil
}
