package build

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// what a build read: the names in its folders and the bytes of its files.
// Size and mtime stand in for the bytes, except for a file written less than 2 s before it was looked at, and once after each start
// of the PC: a power cut can leave a file with its size and time but without its bytes.
type Stamp struct {
	Dirs  map[string]string
	Files map[string]File
	At    int64
	// its line numbers are Spread's
	Padded bool
	// the bytes of what was built
	Exe string
}

// how executables are made; a new number when flags or steps change, or old ones would count as up to date
const recipe = "recipe 3"

type File struct {
	Size, Mtime int64
	Hash        string
}

const settle = int64(2 * time.Second)

func Absent(f File) bool { return f.Size < 0 }

func ReadFile(path string) File {
	i, err := os.Stat(path)
	if err != nil || i.IsDir() {
		return File{Size: -1}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return File{Size: -1}
	}
	return File{int64(len(b)), i.ModTime().UnixNano(), HashBytes(b)}
}

func HashBytes(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:16])
}

// which names in a folder count; editors drop odd files
type Kind byte

const (
	GoCode Kind = 'd' // tests don't go into a command
	GoAll  Kind = 't'
	Java   Kind = 'j' // and the folders in it
	All    Kind = 'a' // every file and folder
)

func (k Kind) counts(n string) bool {
	switch k {
	case All:
		return true
	case Java:
		return strings.HasSuffix(n, ".java")
	}
	return (strings.HasSuffix(n, ".go") || strings.HasSuffix(n, ".s")) && (k == GoAll || !strings.HasSuffix(n, "_test.go"))
}

func names(dir string, kind Kind) (string, map[string]os.FileInfo) {
	es, err := os.ReadDir(dir)
	if err != nil {
		return "missing", nil
	}
	infos := map[string]os.FileInfo{}
	var b strings.Builder
	for _, e := range es {
		n := e.Name()
		if strings.HasPrefix(n, ".") || strings.HasPrefix(n, "_") && kind != All {
			continue
		}
		if e.IsDir() && (kind == Java || kind == All) {
			b.WriteString(n + "//")
			continue
		}
		if e.IsDir() || !kind.counts(n) {
			continue
		}
		if i, err := e.Info(); err == nil {
			infos[n] = i
		}
		b.WriteString(n)
		b.WriteByte('/')
	}
	return b.String(), infos
}

// files: single ones (go.mod, embeds)
func Take(dirs map[string]Kind, files []string) *Stamp {
	s := &Stamp{Dirs: map[string]string{}, Files: map[string]File{}, At: time.Now().UnixNano()}
	all := append([]string(nil), files...)
	for d, kind := range dirs {
		n, infos := names(d, kind)
		s.Dirs[string(kind)+" "+filepath.ToSlash(d)] = n
		for n := range infos {
			all = append(all, filepath.Join(d, n))
		}
	}
	read := make([]File, len(all))
	Parallel(len(all), runtime.NumCPU(), func(i int) { read[i] = ReadFile(all[i]) })
	for i, p := range all {
		s.Files[filepath.ToSlash(p)] = read[i]
	}
	return s
}

// Join adds what another look found
func (s *Stamp) Join(o *Stamp) {
	for d, n := range o.Dirs {
		s.Dirs[d] = n
	}
	for p, f := range o.Files {
		s.Files[p] = f
	}
	s.At = min(s.At, o.At)
}

// Folders below root with root
func Folders(root string) []string {
	var l []string
	filepath.WalkDir(root, func(p string, e os.DirEntry, err error) error {
		if err == nil && e.IsDir() {
			l = append(l, filepath.ToSlash(p))
		}
		return nil
	})
	return l
}

// Of: the stamp is about this file, so not about the folder that this one was copied from
func (s *Stamp) Of(path string) bool {
	path = filepath.ToSlash(path)
	if _, ok := s.Files[path]; ok {
		return true
	}
	for p := range s.Files {
		if runtime.GOOS != "linux" && strings.EqualFold(p, path) {
			return true
		}
	}
	return false
}

// Same is without a clock: the names, sizes, times and bytes of two looks
func (s *Stamp) Same(o *Stamp) bool {
	return o != nil && maps.Equal(s.Dirs, o.Dirs) && maps.Equal(s.Files, o.Files)
}

// Untouched: nobody wrote any of it since the look, not even the same bytes (saved and undone while somebody else read it)
func (s *Stamp) Untouched() bool {
	for k, was := range s.Dirs {
		if now, _ := names(k[2:], Kind(k[0])); now != was {
			return false
		}
	}
	for p, f := range s.Files {
		i, err := os.Stat(p)
		if err != nil != Absent(f) || err == nil && (i.Size() != f.Size || i.ModTime().UnixNano() != f.Mtime) {
			return false
		}
	}
	return true
}

func (s *Stamp) Hash() string {
	var l []string
	for d, n := range s.Dirs {
		l = append(l, d+"\n"+n)
	}
	for p, f := range s.Files {
		l = append(l, p+"\n"+f.Hash)
	}
	if s.Padded {
		l = append(l, "padded")
	}
	l = append(l, recipe)
	sort.Strings(l)
	return HashBytes([]byte(strings.Join(l, "\n")))
}

// "" when everything still is what it was, else the first thing that changed.
// again: some files had to be read to be sure, so the stamp got new times and is worth saving
func (s *Stamp) Changed() (what string, again bool) {
	at := time.Now().UnixNano()
	var doubt []string
	listed := map[string]bool{}
	for k, was := range s.Dirs {
		d := k[2:]
		now, infos := names(d, Kind(k[0]))
		if now != was {
			return d, false
		}
		for n, i := range infos {
			p := d + "/" + n
			listed[p] = true
			if s.doubt(s.Files[p], i) {
				doubt = append(doubt, p)
			}
		}
	}
	for p, f := range s.Files {
		if listed[p] {
			continue
		}
		i, err := os.Stat(p)
		if err != nil != Absent(f) {
			return p, false
		}
		if err == nil && s.doubt(f, i) {
			doubt = append(doubt, p)
		}
	}
	if len(doubt) == 0 {
		return "", false
	}
	sort.Strings(doubt)
	now := make([]File, len(doubt))
	Parallel(len(doubt), runtime.NumCPU(), func(i int) { now[i] = ReadFile(doubt[i]) })
	for i, p := range doubt {
		if now[i].Hash != s.Files[p].Hash {
			return p, false
		}
		s.Files[p] = now[i]
	}
	s.At = at
	return "", true
}

func (s *Stamp) doubt(f File, i os.FileInfo) bool {
	return f.Size != i.Size() || f.Mtime != i.ModTime().UnixNano() || s.At-f.Mtime < settle || s.At < Booted()
}

func (s *Stamp) Bytes() []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "at\t%d\n", s.At)
	for _, d := range slices.Sorted(maps.Keys(s.Dirs)) {
		fmt.Fprintf(&b, "dir\t%s\t%s\n", d, s.Dirs[d])
	}
	for _, p := range slices.Sorted(maps.Keys(s.Files)) {
		f := s.Files[p]
		fmt.Fprintf(&b, "file\t%d\t%d\t%s\t%s\n", f.Size, f.Mtime, f.Hash, p)
	}
	if s.Padded {
		b.WriteString("padded\n")
	}
	if s.Exe != "" {
		b.WriteString("exe\t" + s.Exe + "\n")
	}
	b.WriteString(recipe + "\nend\n")
	return b.Bytes()
}

func ParseStamp(b []byte) (*Stamp, error) {
	s := &Stamp{Dirs: map[string]string{}, Files: map[string]File{}}
	text := string(b)
	if !strings.HasSuffix(text, "\n"+recipe+"\nend\n") {
		return nil, fmt.Errorf("cut short, or made another way")
	}
	for l := range strings.Lines(text) {
		p := strings.Split(strings.TrimSuffix(l, "\n"), "\t")
		switch {
		case p[0] == "at" && len(p) == 2:
			s.At, _ = strconv.ParseInt(p[1], 10, 64)
		case p[0] == "dir" && len(p) == 3:
			s.Dirs[p[1]] = p[2]
		case p[0] == "file" && len(p) == 5:
			size, _ := strconv.ParseInt(p[1], 10, 64)
			mtime, _ := strconv.ParseInt(p[2], 10, 64)
			s.Files[p[4]] = File{size, mtime, p[3]}
		case p[0] == "padded":
			s.Padded = true
		case p[0] == "exe" && len(p) == 2:
			s.Exe = p[1]
		case p[0] == "end", p[0] == recipe:
		default:
			return nil, fmt.Errorf("bad line %q", l)
		}
	}
	return s, nil
}

func Parallel(n, workers int, do func(int)) {
	workers = min(workers, n)
	if workers <= 1 {
		for i := range n {
			do(i)
		}
		return
	}
	next := make(chan int)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for i := range next {
				do(i)
			}
		})
	}
	for i := range n {
		next <- i
	}
	close(next)
	wg.Wait()
}
