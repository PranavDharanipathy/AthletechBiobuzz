package jrt

import (
	"strings"
	"unicode"
)

// java.nio.file.Path
type Path struct {
	path string
	root int //length of the root part
}

func badPath(input, why string, at, skew int) {
	if at >= 0 {
		why += " at index " + Str_int(u16Len(input[:at])+int32(skew))
	}
	panic(NewInvalidPathException_String(why + ": " + input))
}

func newPath(s string) *Path {
	nn(s)
	if onWindows {
		return winPath(s)
	}
	if strings.IndexByte(s, 0) >= 0 {
		badPath(s, "Nul character not allowed", -1, 0)
	}
	s = fileNormalize(s)
	if strings.HasPrefix(s, "/") {
		return &Path{s, 1}
	}
	return &Path{s, 0}
}

func slash(c byte) bool { return c == '\\' || c == '/' }

func winPath(s string) *Path {
	root, off := "", 0
	part := func(missing string) string {
		for off < len(s) && slash(s[off]) {
			off++
		}
		i := off
		for off < len(s) && !slash(s[off]) {
			if badChar(s[off]) {
				badPath(s, "Illegal character ["+s[off:off+1]+"] in path", off, 0)
			}
			off++
		}
		if i == off {
			badPath(s, missing, -1, 0)
		}
		return s[i:off]
	}
	switch {
	case len(s) > 1 && slash(s[0]) && slash(s[1]):
		root = `\\` + part("UNC path is missing hostname") + `\`
		root += part("UNC path is missing sharename") + `\`
	case len(s) > 2 && letter(s[0]) && s[1] == ':' && slash(s[2]):
		root, off = s[:2]+`\`, 3
	case len(s) > 1 && letter(s[0]) && s[1] == ':':
		root, off = s[:2], 2
	case s != "" && slash(s[0]):
		root = `\`
	}
	skew := len(root) - off //Java's message counts from the root it made
	b := append(make([]byte, 0, len(s)+1), root...)
	for off < len(s) {
		if slash(s[off]) {
			off++
			continue
		}
		i := off
		for off < len(s) && !slash(s[off]) {
			if badChar(s[off]) {
				badPath(s, "Illegal char <"+s[off:off+1]+">", off, skew)
			}
			off++
		}
		if s[off-1] == ' ' {
			badPath(s, "Trailing char < >", off-1, skew)
		}
		if len(b) > len(root) {
			b = append(b, '\\')
		}
		b = append(b, s[i:off]...)
	}
	return &Path{string(b), len(root)}
}

func badChar(c byte) bool { return c < 0x20 || strings.IndexByte(`<>:"|?*`, c) >= 0 }

func Paths_get(first string, more ...string) *Path {
	nn(first)
	p := first
	for _, m := range more {
		nn(m)
		if m != "" && p != "" {
			p += sepStr
		}
		p += m
	}
	return newPath(p)
}

func Path_of(first string, more ...string) *Path { return Paths_get(first, more...) }

func (p *Path) ToString() string { return p.path }
func (p *Path) ToFile() *File    { return &File{fileNormalize(p.path)} }

func (p *Path) JavaClass() string {
	if onWindows {
		return "sun.nio.fs.WindowsPath"
	}
	return "sun.nio.fs.UnixPath"
}

// Windows: "\x" has a root of 1 and "C:x" of 2, neither is absolute
func (p *Path) IsAbsolute() bool { return p.root > 2 || !onWindows && p.root == 1 }

func (p *Path) GetRoot() *Path {
	if p.root == 0 {
		return nil
	}
	return &Path{p.path[:p.root], p.root}
}

func (p *Path) GetParent() *Path {
	if p.root == len(p.path) {
		return nil
	}
	i := strings.LastIndexByte(p.path, sepChar)
	if i < p.root {
		return p.GetRoot()
	}
	return &Path{p.path[:i], p.root}
}

func (p *Path) GetFileName() *Path {
	if p.path == "" {
		return p
	}
	if p.root == len(p.path) {
		return nil
	}
	return &Path{p.path[max(strings.LastIndexByte(p.path, sepChar)+1, p.root):], 0}
}

func (p *Path) join(s string) *Path {
	if p.root == len(p.path) || s == "" {
		return &Path{p.path + s, p.root}
	}
	return &Path{p.path + sepStr + s, p.root}
}

func (p *Path) Resolve_Path(o *Path) *Path {
	NotNull(o)
	switch {
	case o.path == "":
		return p
	case o.IsAbsolute() || p.path == "":
		return o
	case o.root == 0:
		return p.join(o.path)
	case o.root == 1: //"\x": this path's root
		if p.root == 0 {
			return o
		}
		return newPath(strings.TrimSuffix(p.path[:p.root], `\`) + o.path)
	}
	if p.root < 3 || !strings.EqualFold(p.path[:p.root-1], o.path[:2]) { //"C:x"
		return o
	}
	return p.join(o.path[2:])
}

func (p *Path) ResolveSibling_Path(o *Path) *Path {
	NotNull(o)
	if d := p.GetParent(); d != nil {
		return d.Resolve_Path(o)
	}
	return o
}

func (p *Path) Resolve_String(s string) *Path { return p.Resolve_Path(newPath(s)) }
func (p *Path) ResolveSibling(s string) *Path { return p.ResolveSibling_Path(newPath(s)) }

func (p *Path) ToAbsolutePath() *Path {
	if p.IsAbsolute() {
		return p
	}
	return newPath(absolute(p.path, false, p.root == 0))
}

func (p *Path) names() []string {
	if p.root == len(p.path) && p.path != "" {
		return nil
	}
	return strings.Split(p.path[p.root:], sepStr)
}

func (p *Path) GetNameCount() int32 { return int32(len(p.names())) }

func (p *Path) Normalize() *Path {
	names := p.names()
	var out []string
	for _, n := range names {
		switch {
		case n == ".":
		case n == ".." && len(out) > 0 && out[len(out)-1] != "..":
			out = out[:len(out)-1]
		case n == ".." && len(out) == 0 && (p.IsAbsolute() || p.root == 1): //nothing above the root
		default:
			out = append(out, n)
		}
	}
	if len(out) == len(names) {
		return p
	}
	return &Path{p.path[:p.root] + strings.Join(out, sepStr), p.root}
}

func sameName(a, b string) bool {
	if onWindows {
		return compareUpper(a, b) == 0
	}
	return a == b
}

func (p *Path) StartsWith(o *Path) bool {
	NotNull(o)
	if o.path == "" || p.path == "" {
		return o.path == p.path
	}
	a, b := p.names(), o.names()
	if !sameName(p.path[:p.root], o.path[:o.root]) || len(b) > len(a) {
		return false
	}
	for i := range b {
		if !sameName(a[i], b[i]) {
			return false
		}
	}
	return true
}

func (p *Path) EndsWith(o *Path) bool {
	NotNull(o)
	if o.path == "" || p.path == "" {
		return o.path == p.path
	}
	a, b := p.names(), o.names()
	if len(b) > len(a) || o.root > 0 && (len(a) != len(b) || !sameName(p.path[:p.root], o.path[:o.root])) {
		return false
	}
	for i := 1; i <= len(b); i++ {
		if !sameName(a[len(a)-i], b[len(b)-i]) {
			return false
		}
	}
	return true
}

func (p *Path) EndsWith_String(s string) bool { return p.EndsWith(newPath(s)) }

func compareUpper(a, b string) int32 {
	for i := range min(len(a), len(b)) {
		x, y := a[i], b[i]
		if x|y >= 0x80 {
			return compareUpper16(a, b)
		}
		if x == y {
			continue
		}
		if x >= 'a' && x <= 'z' {
			x -= 32
		}
		if y >= 'a' && y <= 'z' {
			y -= 32
		}
		if x != y {
			return int32(x) - int32(y)
		}
	}
	if !isASCII(a) || !isASCII(b) {
		return compareUpper16(a, b)
	}
	return int32(len(a) - len(b))
}

func compareUpper16(a, b string) int32 {
	u, v := toUTF16(a), toUTF16(b)
	for i := range min(len(u), len(v)) {
		if u[i] != v[i] {
			if x, y := unicode.ToUpper(rune(u[i])), unicode.ToUpper(rune(v[i])); x != y {
				return x - y
			}
		}
	}
	return int32(len(u) - len(v))
}

func (p *Path) CompareTo(o *Path) int32 {
	NotNull(o)
	if onWindows {
		return compareUpper(p.path, o.path)
	}
	for i := range min(len(p.path), len(o.path)) {
		if p.path[i] != o.path[i] {
			return int32(p.path[i]) - int32(o.path[i])
		}
	}
	return int32(len(p.path) - len(o.path))
}

func (p *Path) Equals(o any) bool {
	x, ok := o.(*Path)
	return ok && x != nil && p.CompareTo(x) == 0
}

func (p *Path) HashCode() int32 {
	h := int32(0)
	if onWindows {
		for _, c := range toUTF16(p.path) {
			h = 31*h + unicode.ToUpper(rune(c))
		}
		return h
	}
	for i := range len(p.path) {
		h = 31*h + int32(p.path[i])
	}
	return h
}
