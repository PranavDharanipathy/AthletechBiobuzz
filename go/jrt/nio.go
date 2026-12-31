package jrt

import (
	"errors"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

type CopyOption struct{ name string }

func (o *CopyOption) ToString() string { return o.name }

var (
	StandardCopyOption_REPLACE_EXISTING  = &CopyOption{"REPLACE_EXISTING"}
	StandardCopyOption_COPY_ATTRIBUTES   = &CopyOption{"COPY_ATTRIBUTES"}
	StandardOpenOption_READ              = &CopyOption{"READ"}
	StandardOpenOption_WRITE             = &CopyOption{"WRITE"}
	StandardOpenOption_APPEND            = &CopyOption{"APPEND"}
	StandardOpenOption_CREATE            = &CopyOption{"CREATE"}
	StandardOpenOption_CREATE_NEW        = &CopyOption{"CREATE_NEW"}
	StandardOpenOption_TRUNCATE_EXISTING = &CopyOption{"TRUNCATE_EXISTING"}
)

// the option may come alone, in a slice, or not at all
func hasOption(opts []any, o *CopyOption) bool {
	for _, x := range opts {
		switch v := x.(type) {
		case *CopyOption:
			if v == o {
				return true
			}
		case []*CopyOption:
			for _, y := range v {
				if y == o {
					return true
				}
			}
		}
	}
	return false
}

// the java.nio.file exception for err
func fsError(p *Path, err error) *Throwable {
	switch {
	case errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR):
		return NewNoSuchFileException_String(p.path)
	case errors.Is(err, fs.ErrExist):
		return NewFileAlreadyExistsException_String(p.path)
	case errors.Is(err, fs.ErrPermission):
		return NewAccessDeniedException_String(p.path)
	}
	return NewFileSystemException_String(p.path + ": " + reason(err))
}

func Files_exists(p *Path, _ ...any) bool { _, err := os.Stat(osName(p)); return err == nil }

func Files_isDirectory(p *Path, _ ...any) bool {
	s, err := os.Stat(osName(p))
	return err == nil && s.IsDir()
}

func Files_isRegularFile(p *Path, _ ...any) bool {
	s, err := os.Stat(osName(p))
	return err == nil && s.Mode().IsRegular()
}

func osName(p *Path) string {
	if p.path == "" {
		return "."
	}
	return p.path
}

func Files_size(p *Path) int64 {
	s, err := os.Stat(osName(p))
	if err != nil {
		panic(fsError(p, err))
	}
	return s.Size()
}

func Files_readAllBytes(p *Path) []byte {
	b, err := os.ReadFile(osName(p))
	if err != nil {
		if Files_isDirectory(p) {
			if onWindows {
				panic(NewAccessDeniedException_String(p.path))
			}
			panic(NewIOException("Is a directory"))
		}
		panic(fsError(p, err))
	}
	return b
}

func strictText(b []byte, c *Charset) string {
	switch c {
	case StandardCharsets_ISO_8859_1:
		return NewString(b, c)
	case StandardCharsets_US_ASCII:
		if isASCII(bstr(b)) {
			return bstr(b)
		}
		panic(NewMalformedInputException_String("Input length = 1"))
	}
	for i := asciiLen(bstr(b)); i < len(b); {
		n, ok := utf8Part(b[i:])
		if !ok {
			panic(NewMalformedInputException_String("Input length = " + strconv.Itoa(n)))
		}
		i += n
	}
	return bstr(b)
}

func Files_readAllLines(p *Path, cs *Charset) *List[string] {
	NotNull(cs)
	s := strictText(Files_readAllBytes(p), cs)
	out := NewArrayList[string]()
	for s != "" {
		i := strings.IndexByte(s, '\n')
		line, rest := s, ""
		if i >= 0 {
			line, rest = s[:i], s[i+1:]
		}
		if j := strings.IndexByte(line, '\r'); j >= 0 {
			if j < len(line)-1 || i < 0 { //a lone \r ends a line too
				line, rest = s[:j], s[j+1:]
			} else {
				line = line[:j]
			}
		}
		out.Add(line)
		s = rest
	}
	return out
}

func Files_readAllLines_(p *Path) *List[string] { return Files_readAllLines(p, StandardCharsets_UTF_8) }

func Files_readString(p *Path) string {
	return strictText(Files_readAllBytes(p), StandardCharsets_UTF_8)
}

func openOut(p *Path, opts []any) *os.File {
	flag := os.O_WRONLY
	switch {
	case hasOption(opts, StandardOpenOption_CREATE_NEW):
		flag |= os.O_CREATE | os.O_EXCL
	case hasOption(opts, StandardOpenOption_CREATE):
		flag |= os.O_CREATE
	}
	if hasOption(opts, StandardOpenOption_APPEND) {
		flag |= os.O_APPEND
	}
	if hasOption(opts, StandardOpenOption_TRUNCATE_EXISTING) {
		flag |= os.O_TRUNC
	}
	if flag == os.O_WRONLY && !hasOption(opts, StandardOpenOption_WRITE) {
		flag |= os.O_CREATE | os.O_TRUNC
	}
	f, err := os.OpenFile(osName(p), flag, 0o666)
	if err != nil {
		if onWindows && Files_isDirectory(p) {
			panic(NewAccessDeniedException_String(p.path))
		}
		panic(fsError(p, err))
	}
	return f
}

func Files_write(p *Path, b []byte, opts ...any) *Path {
	if b == nil {
		throwNull()
	}
	f := openOut(p, opts)
	_, err := f.Write(b)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		panic(NewIOException(reason(err)))
	}
	return p
}

func Files_copy(from, to *Path, opts ...any) *Path {
	NotNull(to)
	s, err := os.Stat(osName(from))
	if err != nil {
		panic(fsError(from, err))
	}
	t, err := os.Stat(osName(to))
	if err == nil && os.SameFile(s, t) {
		return to
	}
	if err == nil {
		if !hasOption(opts, StandardCopyOption_REPLACE_EXISTING) {
			panic(NewFileAlreadyExistsException_String(to.path))
		}
		if t.IsDir() || s.IsDir() {
			Files_delete(to)
		}
	}
	if s.IsDir() {
		if err := os.Mkdir(to.path, 0o777); err != nil {
			panic(fsError(to, err))
		}
		return to
	}
	both := &Path{path: from.path + " -> " + to.path}
	in, err := os.Open(from.path)
	if err != nil {
		panic(fsError(both, err))
	}
	defer in.Close()
	out, err := os.Create(to.path)
	if err != nil {
		panic(fsError(both, err))
	}
	_, err = io.Copy(out, in)
	if e := out.Close(); err == nil {
		err = e
	}
	if err != nil {
		panic(fsError(both, err))
	}
	os.Chtimes(to.path, s.ModTime(), s.ModTime()) //Windows copies the time too
	return to
}

func Files_createDirectories(p *Path, _ ...any) *Path {
	if Files_isDirectory(p) {
		return p
	}
	if err := os.MkdirAll(osName(p), 0o777); err != nil {
		if Files_exists(p) {
			panic(NewFileAlreadyExistsException_String(p.path))
		}
		//Java names the first folder it couldn't make
		for up := p.GetParent(); up != nil && !Files_exists(up); up = up.GetParent() {
			p = up
		}
		panic(fsError(p, err))
	}
	return p
}

func Files_createDirectory(p *Path, _ ...any) *Path {
	if err := os.Mkdir(osName(p), 0o777); err != nil {
		panic(fsError(p, err))
	}
	return p
}

func Files_delete(p *Path) {
	if err := os.Remove(osName(p)); err != nil {
		if n, e := dirNames(osName(p)); e == nil && len(n) > 0 {
			panic(NewDirectoryNotEmptyException_String(p.path))
		}
		panic(fsError(p, err))
	}
}

func Files_deleteIfExists(p *Path) bool {
	if _, err := os.Lstat(osName(p)); errors.Is(err, fs.ErrNotExist) {
		return false
	}
	Files_delete(p)
	return true
}

var tempMade struct {
	sync.Mutex
	paths []string
}

func tempPath(prefix, suffix string, make func(string) error) *Path {
	if prefix == NullString {
		prefix = ""
	}
	dir := newPath(os.TempDir())
	for {
		p := dir.Resolve_String(prefix + strconv.FormatUint(rand.Uint64(), 10) + suffix)
		err := make(p.path)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			panic(fsError(p, err))
		}
		tempMade.Lock()
		tempMade.paths = append(tempMade.paths, p.path)
		tempMade.Unlock()
		return p
	}
}

func Files_createTempDirectory(prefix string, _ ...any) *Path {
	return tempPath(prefix, "", func(p string) error { return os.Mkdir(p, 0o700) })
}

func Files_createTempFile(prefix, suffix string, _ ...any) *Path {
	if suffix == NullString {
		suffix = ".tmp"
	}
	return tempPath(prefix, suffix, func(p string) error {
		f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
		if err != nil {
			return err
		}
		return f.Close()
	})
}

// what createTempDirectory and createTempFile made since the start, gone. Java leaves them lying around, but a test cycle runs too often for that
func DeleteTempFiles() {
	tempMade.Lock()
	defer tempMade.Unlock()
	for _, p := range tempMade.paths {
		os.RemoveAll(p)
	}
	tempMade.paths = nil
}

func Files_list(p *Path) *Stream[*Path] {
	names, err := dirNames(osName(p))
	if err != nil {
		if s, e := os.Stat(osName(p)); e == nil && !s.IsDir() {
			panic(NewNotDirectoryException_String(p.path))
		}
		panic(fsError(p, err))
	}
	out := make([]*Path, len(names))
	for i, n := range names {
		out[i] = p.child(n)
	}
	return Arrays_stream_TArray(out)
}

func (p *Path) child(name string) *Path {
	if p.path == "" {
		return &Path{name, 0}
	}
	return p.join(name)
}

func Files_walk(p *Path, _ ...any) *Stream[*Path] {
	s, err := os.Lstat(osName(p))
	if err != nil {
		panic(fsError(p, err))
	}
	var out []*Path
	var walk func(p *Path, dir bool)
	walk = func(p *Path, dir bool) {
		out = append(out, p)
		if !dir {
			return
		}
		d, err := os.Open(osName(p))
		if err != nil {
			panic(NewUncheckedIOException_Throwable(fsError(p, err)))
		}
		es, err := d.ReadDir(-1)
		d.Close()
		if err != nil {
			panic(NewUncheckedIOException_Throwable(fsError(p, err)))
		}
		for _, e := range es {
			walk(p.child(e.Name()), e.IsDir())
		}
	}
	walk(p, s.IsDir())
	return Arrays_stream_TArray(out)
}

func Files_newInputStream(p *Path, _ ...any) InputStream {
	f, err := os.Open(osName(p))
	if err != nil {
		panic(fsError(p, err))
	}
	if s, err := f.Stat(); err == nil && s.IsDir() {
		f.Close()
		if onWindows {
			panic(NewAccessDeniedException_String(p.path))
		}
		panic(NewIOException("Is a directory"))
	}
	return &FileInputStream{goStream{r: f}}
}

func Files_newBufferedReader(p *Path, cs *Charset) *BufferedReader {
	NotNull(cs)
	return &BufferedReader{newTextIn(Files_newInputStream(p), cs, true)}
}

func Files_newBufferedWriter(p *Path, cs *Charset, opts ...any) *BufferedWriter {
	NotNull(cs)
	return &BufferedWriter{textOut{out: &FileOutputStream{openOut(p, opts)}, cs: cs, strict: true}}
}

// the folder the relative paths of a Java run of the Sim start from
func simFolder() string {
	d, err := os.Getwd()
	if err != nil {
		return ""
	}
	for {
		if s, err := os.Stat(filepath.Join(d, "Sim", "data")); err == nil && s.IsDir() {
			return filepath.Join(d, "Sim")
		}
		up := filepath.Dir(d)
		if up == d {
			return ""
		}
		d = up
	}
}
