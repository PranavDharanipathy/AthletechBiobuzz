package tuningpull

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

func isFile(path string) bool {
	s, err := os.Stat(path)
	return err == nil && s.Mode().IsRegular()
}

func readText(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(b) {
		return "", errors.New(filepath.Base(path) + " isn't UTF-8")
	}
	return string(b), nil
}

func fileSum(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := md5.Sum(b)
	return hex.EncodeToString(sum[:]), nil
}

func readLines(path string) ([]string, error) {
	s, err := readText(path)
	return lines(s), err
}

func lines(s string) []string {
	if s == "" {
		return nil
	}
	if strings.IndexByte(s, '\r') >= 0 {
		s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// run folders, newest first
func runs(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Name())
	}
	sort.Slice(out, func(a, b int) bool {
		x, y := strings.ToLower(out[a]), strings.ToLower(out[b])
		if x != y {
			return x > y
		}
		return out[a] > out[b]
	})
	return out
}

func writeIfChanged(path, content string) (bool, error) {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, []byte(content)) {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	return true, os.WriteFile(path, []byte(content), 0o644)
}

type pairs struct {
	keys []string
	m    map[string]string
}

func newPairs() *pairs { return &pairs{m: map[string]string{}} }

func (p *pairs) has(k string) bool { _, ok := p.m[k]; return ok }

func (p *pairs) set(k, v string) {
	if !p.has(k) {
		p.keys = append(p.keys, k)
	}
	p.m[k] = v
}

// a missing key prints as Java's null
func (p *pairs) text(k string) string {
	if v, ok := p.m[k]; ok {
		return v
	}
	return "null"
}

func (p *pairs) number(k string) float64 { return parse(p.m[k]) }

// key,value lines
func readKeyValues(path string, lastWins bool) (*pairs, error) {
	lines, err := readLines(path)
	if err != nil {
		return nil, err
	}
	out := newPairs()
	for _, line := range lines {
		c := strings.IndexByte(line, ',')
		if c <= 0 {
			continue
		}
		if k := trim(line[:c]); lastWins || !out.has(k) {
			out.set(k, trim(line[c+1:]))
		}
	}
	return out, nil
}

// java.util.Properties' file format
func readProperties(path string) (*pairs, error) {
	s, err := readText(path)
	if err != nil {
		return nil, err
	}
	return parseProperties(s)
}

func parseProperties(text string) (*pairs, error) {
	lines := lines(text)
	out := newPairs()
	const blank = " \t\f"
	for i := 0; i < len(lines); i++ {
		line := strings.TrimLeft(lines[i], blank)
		if line == "" || line == "\\" || line[0] == '#' || line[0] == '!' {
			continue
		}
		for continues(line) {
			line = line[:len(line)-1]
			if i++; i >= len(lines) {
				break
			}
			line += strings.TrimLeft(lines[i], blank)
		}
		end := len(line)
		for j := 0; j < len(line); j++ {
			if line[j] == '\\' {
				j++
				continue
			}
			if strings.IndexByte("=: \t\f", line[j]) >= 0 {
				end = j
				break
			}
		}
		rest := strings.TrimLeft(line[end:], blank)
		if rest != "" && (rest[0] == '=' || rest[0] == ':') {
			rest = strings.TrimLeft(rest[1:], blank)
		}
		k, err := unescape(line[:end])
		if err != nil {
			return nil, err
		}
		v, err := unescape(rest)
		if err != nil {
			return nil, err
		}
		out.set(k, v)
	}
	return out, nil
}

// an odd number of backslashes at the end
func continues(line string) bool {
	return (len(line)-len(strings.TrimRight(line, "\\")))%2 == 1
}

func unescape(s string) (string, error) {
	if strings.IndexByte(s, '\\') < 0 {
		return s, nil
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			continue
		}
		if i++; i >= len(s) {
			break
		}
		switch s[i] {
		case 't':
			b.WriteByte('\t')
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 'f':
			b.WriteByte('\f')
		case 'u':
			if i+5 > len(s) {
				return "", errors.New("malformed \\uxxxx encoding")
			}
			u, err := strconv.ParseUint(s[i+1:i+5], 16, 16)
			if err != nil {
				return "", errors.New("malformed \\uxxxx encoding")
			}
			b.WriteRune(rune(u))
			i += 4
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String(), nil
}
