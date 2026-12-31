package pytext

// Python's idea of whitespace, words, lines and text files: the old checkers' rules were written against it

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"
)

func IsSpace(r rune) bool {
	switch {
	case r < 0x80:
		return r == ' ' || r >= 9 && r <= 13 || r >= 0x1c && r <= 0x1f
	case r == 0x85:
		return true
	}
	return unicode.Is(unicode.Z, r)
}

func IsWord(r rune) bool {
	if r < 0x80 {
		return r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
	}
	return unicode.IsLetter(r) || unicode.IsNumber(r)
}

func Strip(s string) string { return strings.TrimFunc(s, IsSpace) }

// Universal is open(..., errors='replace').read(): \r\n and \r become \n, bad bytes U+FFFD.
func Universal(b []byte) string {
	s := string(b)
	if strings.IndexByte(s, '\r') >= 0 {
		s = strings.ReplaceAll(s, "\r\n", "\n")
		s = strings.ReplaceAll(s, "\r", "\n")
	}
	if !utf8.ValidString(s) {
		s = replaceBad(s)
	}
	return s
}

// one U+FFFD for each start of a character that breaks off, one for any other bad byte
func replaceBad(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && n == 1 {
			for n < 4 && i+n < len(s) && s[i+n]&0xc0 == 0x80 && !utf8.FullRuneInString(s[i:i+n+1]) {
				n++
			}
		}
		b.WriteRune(r)
		i += n
	}
	return b.String()
}

func Read(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return Universal(b), nil
}

// SplitLines is str.splitlines().
func SplitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); {
		r, n := rune(s[i]), 1
		if r >= 0x80 {
			r, n = utf8.DecodeRuneInString(s[i:])
		}
		if r == '\r' && i+1 < len(s) && s[i+1] == '\n' {
			n = 2
		}
		switch r {
		case '\n', '\r', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
			out = append(out, s[start:i])
			start = i + n
		}
		i += n
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

// Cut is s[:n].
func Cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}

// Before is s.split(sep)[0].
func Before(s, sep string) string {
	a, _, _ := strings.Cut(s, sep)
	return a
}

// Join is os.path.join(base, rel) for a rel that may be absolute.
func Join(base, rel string) string {
	if filepath.IsAbs(rel) {
		return rel
	}
	if strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, `\`) {
		if runtime.GOOS == "windows" {
			return filepath.VolumeName(base) + rel
		}
	}
	return base + "/" + rel
}
