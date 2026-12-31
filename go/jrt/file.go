package jrt

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unicode"
)

const (
	onWindows = runtime.GOOS == "windows"
	sepChar   = byte(os.PathSeparator)
	sepStr    = string(os.PathSeparator)
)

type AutoCloseable interface{ Close() }

// java.io.File: a normalized path text
type File struct{ path string }

func letter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }

func fileNormalize(s string) string {
	keep := 0 //leading separators that stay
	if onWindows {
		s = strings.ReplaceAll(s, "/", `\`)
		lead := len(s) - len(strings.TrimLeft(s, `\`))
		if lead > 0 && len(s) >= lead+2 && letter(s[lead]) && s[lead+1] == ':' {
			s = s[lead:] //"\C:\x"
		} else if lead >= 2 {
			keep = 2
		}
	}
	if keep == 0 && !strings.Contains(s, sepStr+sepStr) && !strings.HasSuffix(s, sepStr) {
		return s
	}
	b := []byte(sepStr + sepStr)[:keep]
	for i := 0; i < len(s); i++ {
		if s[i] != sepChar || len(b) == 0 || b[len(b)-1] != sepChar {
			b = append(b, s[i])
		}
	}
	n := len(b)
	if n > 1 && b[n-1] == sepChar && !(onWindows && (n == 3 && b[1] == ':' || n == 2 && keep == 2)) {
		b = b[:n-1]
	}
	return string(b)
}

func fileResolve(parent, child string) string {
	if parent == "" {
		parent = sepStr
	}
	if child == "" {
		return parent
	}
	if !onWindows {
		if parent == "/" && child[0] == '/' {
			return child
		}
		if parent == "/" || child[0] == '/' {
			return parent + child
		}
		return parent + "/" + child
	}
	drive := len(parent) == 2 && letter(parent[0]) && parent[1] == ':'
	if child == `\` {
		r := strings.TrimSuffix(parent, `\`)
		if r == "" || r[len(r)-1] == ':' {
			r += `\`
		}
		return r
	}
	start := 0
	if len(child) > 1 && child[0] == '\\' {
		if child[1] == '\\' {
			start = 2
		} else if !drive {
			start = 1
		}
	}
	parent = strings.TrimSuffix(parent, `\`)
	if child = child[start:]; child == "" || child[0] == '\\' || drive {
		return parent + child
	}
	return parent + `\` + child
}

func NewFile_String(path string) *File {
	nn(path)
	return &File{fileNormalize(path)}
}

func NewFile_File_String(parent *File, child string) *File {
	nn(child)
	if parent == nil {
		return NewFile_String(child)
	}
	return &File{fileResolve(parent.path, fileNormalize(child))}
}

func NewFile_String_String(parent, child string) *File {
	if parent == NullString {
		return NewFile_String(child)
	}
	return NewFile_File_String(NewFile_String(parent), child)
}

// length of the root part
func (f *File) prefix() int {
	p := f.path
	switch {
	case !onWindows:
		if strings.HasPrefix(p, "/") {
			return 1
		}
	case strings.HasPrefix(p, `\\`):
		return 2
	case strings.HasPrefix(p, `\`):
		return 1
	case len(p) > 1 && letter(p[0]) && p[1] == ':':
		if len(p) > 2 && p[2] == '\\' {
			return 3
		}
		return 2
	}
	return 0
}

func (f *File) GetPath() string   { return f.path }
func (f *File) ToString() string  { return f.path }
func (f *File) JavaClass() string { return "java.io.File" }

func (f *File) GetName() string {
	return f.path[max(strings.LastIndexByte(f.path, sepChar)+1, f.prefix()):]
}

func (f *File) GetParent() string {
	i, n := strings.LastIndexByte(f.path, sepChar), f.prefix()
	if i >= n {
		return f.path[:i]
	}
	if n > 0 && len(f.path) > n {
		return f.path[:n]
	}
	return NullString
}

func (f *File) GetParentFile() *File {
	p := f.GetParent()
	if p == NullString {
		return nil
	}
	return &File{p}
}

func (f *File) IsAbsolute() bool {
	n := f.prefix()
	if !onWindows {
		return n == 1
	}
	return n == 3 || n == 2 && f.path[0] == '\\'
}

func (f *File) GetAbsolutePath() string { return absolute(f.path, f.IsAbsolute(), f.prefix() == 0) }

func absolute(p string, already, plain bool) string {
	if already {
		return p
	}
	if plain {
		d := cwd()
		switch {
		case p == "":
			return d
		case strings.HasSuffix(d, sepStr):
			return d + p
		}
		return d + sepStr + p
	}
	a, err := filepath.Abs(p) //"\x" and "C:x"
	if err != nil {
		panic(NewError_String(err.Error()))
	}
	return a
}

func (f *File) GetAbsoluteFile() *File { return &File{f.GetAbsolutePath()} }
func (f *File) ToPath() *Path          { return newPath(f.path) }

func cwd() string {
	d, err := os.Getwd()
	if err != nil {
		panic(NewError_String("no current directory: " + err.Error()))
	}
	return d
}

// the empty path is the current folder (since JDK 25)
func (f *File) here() string {
	if f.path == "" {
		return "."
	}
	return f.path
}

func (f *File) stat() os.FileInfo {
	s, err := os.Stat(f.here())
	if err != nil {
		return nil
	}
	return s
}

func (f *File) Exists() bool      { return f.stat() != nil }
func (f *File) IsFile() bool      { s := f.stat(); return s != nil && s.Mode().IsRegular() }
func (f *File) IsDirectory() bool { s := f.stat(); return s != nil && s.IsDir() }

func (f *File) Length() int64 {
	if s := f.stat(); s != nil {
		return s.Size()
	}
	return 0
}

func (f *File) LastModified() int64 {
	if s := f.stat(); s != nil {
		return s.ModTime().UnixMilli()
	}
	return 0
}

func (f *File) Delete() bool { return f.path != "" && os.Remove(f.path) == nil }
func (f *File) Mkdir() bool  { return f.path != "" && os.Mkdir(f.path, 0o777) == nil }

// true only when it made the folder itself, like Java
func (f *File) Mkdirs() bool {
	return f.path != "" && !f.Exists() && os.MkdirAll(f.path, 0o777) == nil
}

// in the order the disk gives them, like Java
func dirNames(p string) ([]string, error) {
	d, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer d.Close()
	return d.Readdirnames(-1)
}

func (f *File) ListFiles() []*File {
	names, err := dirNames(f.here())
	if err != nil {
		return nil
	}
	out := make([]*File, len(names))
	for i, n := range names {
		out[i] = &File{fileResolve(f.path, n)}
	}
	return out
}

type FileFilter func(*File) bool

func (ff FileFilter) Accept(f *File) bool { return ff(f) }

func (f *File) ListFiles_FileFilter(ff FileFilter) []*File {
	all := f.ListFiles()
	if all == nil || ff == nil {
		return all
	}
	out := make([]*File, 0, len(all))
	for _, x := range all {
		if ff(x) {
			out = append(out, x)
		}
	}
	return out
}

func (f *File) CompareTo(o *File) int32 {
	NotNull(o)
	if onWindows {
		return compareFold(f.path, o.path)
	}
	return String_compareTo(f.path, o.path)
}

func (f *File) Equals(o any) bool {
	x, ok := o.(*File)
	return ok && x != nil && f.CompareTo(x) == 0
}

func (f *File) HashCode() int32 {
	if onWindows {
		return String_hashCode(String_toLowerCase_(f.path)) ^ 1234321
	}
	return String_hashCode(f.path) ^ 1234321
}

// String.compareToIgnoreCase
func compareFold(a, b string) int32 {
	for i := range min(len(a), len(b)) {
		x, y := a[i], b[i]
		if x|y >= 0x80 {
			return compareFold16(a, b)
		}
		if x == y {
			continue
		}
		if x >= 'A' && x <= 'Z' {
			x |= 0x20
		}
		if y >= 'A' && y <= 'Z' {
			y |= 0x20
		}
		if x != y {
			return int32(x) - int32(y)
		}
	}
	if !isASCII(a) || !isASCII(b) {
		return compareFold16(a, b)
	}
	return int32(len(a) - len(b))
}

func compareFold16(a, b string) int32 {
	u, v := toUTF16(a), toUTF16(b)
	for i := range min(len(u), len(v)) {
		if u[i] == v[i] {
			continue
		}
		x, y := unicode.ToLower(unicode.ToUpper(rune(u[i]))), unicode.ToLower(unicode.ToUpper(rune(v[i])))
		if x != y {
			return x - y
		}
	}
	return int32(len(u) - len(v))
}

// what the system says, worded as Java gives it
func reason(err error) string {
	for {
		u, ok := err.(interface{ Unwrap() error })
		if !ok || u.Unwrap() == nil {
			break
		}
		err = u.Unwrap()
	}
	m := err.Error()
	if _, ok := err.(syscall.Errno); ok {
		m = strings.TrimSuffix(strings.TrimSpace(m), ".")
		if m != "" && !onWindows {
			m = strings.ToUpper(m[:1]) + m[1:]
		}
	}
	return m
}
