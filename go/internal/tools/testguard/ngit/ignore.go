package ngit

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"
)

// .gitignore: the last matching line wins, and nothing inside an ignored folder comes back

type rule struct {
	pat                 string
	not, dirOnly, whole bool
}

type rules struct {
	at   string // the folder it applies from: "" or "a/b/"
	list []rule
}

// core.ignorecase is what git init picks on these
var foldCase = runtime.GOOS == "windows" || runtime.GOOS == "darwin"

func parseRules(at, text string) *rules {
	rs := &rules{at: at}
	for l := range strings.Lines(strings.TrimPrefix(text, "\ufeff")) {
		l = strings.TrimSuffix(strings.TrimSuffix(l, "\n"), "\r")
		for strings.HasSuffix(l, " ") && !strings.HasSuffix(l, `\ `) {
			l = l[:len(l)-1]
		}
		if l == "" || l[0] == '#' {
			continue
		}
		var r rule
		if l[0] == '!' {
			r.not = true
			l = l[1:]
		}
		if strings.HasSuffix(l, "/") {
			r.dirOnly = true
			l = l[:len(l)-1]
		}
		r.whole = strings.Contains(l, "/")
		l = strings.TrimPrefix(l, "/")
		if l == "" {
			continue
		}
		if foldCase {
			l = strings.ToLower(l)
		}
		r.pat = l
		rs.list = append(rs.list, r)
	}
	return rs
}

func (r *Repo) globalRules() []*rules {
	var out []*rules
	home, _ := os.UserHomeDir()
	global := os.Getenv("XDG_CONFIG_HOME")
	if global == "" {
		global = home + "/.config"
	}
	global += "/git/ignore"
	for _, f := range []string{home + "/.gitconfig", r.common + "/config"} {
		if v := excludesFile(f); v != "" {
			global = v
			if rest, ok := strings.CutPrefix(v, "~/"); ok {
				global = home + "/" + rest
			}
		}
	}
	for _, f := range []string{global, r.common + "/info/exclude"} {
		if b, err := os.ReadFile(f); err == nil {
			out = append(out, parseRules("", string(b)))
		}
	}
	return out
}

func excludesFile(config string) string {
	b, err := os.ReadFile(config)
	if err != nil {
		return ""
	}
	section, v := "", ""
	for l := range strings.Lines(string(b)) {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") {
			section = strings.ToLower(l)
			continue
		}
		k, val, ok := strings.Cut(l, "=")
		if ok && section == "[core]" && strings.EqualFold(strings.TrimSpace(k), "excludesfile") {
			v = strings.Trim(strings.TrimSpace(val), `"`)
		}
	}
	return filepath.ToSlash(strings.ReplaceAll(v, `\\`, `\`))
}

func ignored(stack []*rules, path string, dir bool) bool {
	if foldCase {
		path = strings.ToLower(path)
	}
	base := path[strings.LastIndexByte(path, '/')+1:]
	for i := len(stack) - 1; i >= 0; i-- {
		rs := stack[i]
		for j := len(rs.list) - 1; j >= 0; j-- {
			r := &rs.list[j]
			if r.dirOnly && !dir {
				continue
			}
			p := base
			if r.whole {
				p = path[len(rs.at):]
			}
			if wild(r.pat, p, r.whole, true) {
				return !r.not
			}
		}
	}
	return false
}

// git's wildmatch. whole: * and ? stop at a slash, and ** crosses folders when it stands alone between slashes
func wild(p, s string, whole, afterSlash bool) bool {
	for len(p) > 0 {
		c := p[0]
		switch c {
		case '*':
			n := 1
			for n < len(p) && p[n] == '*' {
				n++
			}
			rest := p[n:]
			if whole && n == 2 && afterSlash && (rest == "" || rest[0] == '/') {
				if rest == "" {
					return true
				}
				for i := 0; i <= len(s); i++ {
					if (i == 0 || s[i-1] == '/') && wild(rest[1:], s[i:], whole, true) {
						return true
					}
				}
				return false
			}
			for i := 0; ; i++ {
				if wild(rest, s[i:], whole, false) {
					return true
				}
				if i >= len(s) || whole && s[i] == '/' {
					return false
				}
			}
		case '?':
			if s == "" || whole && s[0] == '/' {
				return false
			}
			_, n := utf8.DecodeRuneInString(s)
			p, s = p[1:], s[n:]
		case '[':
			if s == "" || whole && s[0] == '/' {
				return false
			}
			ok, n := class(p, s[0])
			if !ok {
				return false
			}
			p, s = p[n:], s[1:]
		default:
			if c == '\\' && len(p) > 1 {
				p = p[1:]
				c = p[0]
			}
			if s == "" || s[0] != c {
				return false
			}
			p, s = p[1:], s[1:]
		}
		afterSlash = c == '/'
	}
	return s == ""
}

func class(p string, c byte) (match bool, n int) {
	i := 1
	not := i < len(p) && (p[i] == '!' || p[i] == '^')
	if not {
		i++
	}
	for first := true; i < len(p) && (first || p[i] != ']'); first = false {
		if strings.HasPrefix(p[i:], "[:") {
			if end := strings.Index(p[i:], ":]"); end > 0 {
				match = match || posix(p[i+2:i+end], c)
				i += end + 2
				continue
			}
		}
		if p[i] == '\\' && i+1 < len(p) {
			i++
		}
		lo, hi := p[i], p[i]
		i++
		if i+1 < len(p) && p[i] == '-' && p[i+1] != ']' {
			i++
			if p[i] == '\\' && i+1 < len(p) {
				i++
			}
			hi = p[i]
			i++
		}
		match = match || lo <= c && c <= hi
	}
	if i >= len(p) {
		return false, 0
	}
	return match != not, i + 1
}

func posix(name string, c byte) bool {
	digit := c >= '0' && c <= '9'
	lower, upper := c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z'
	switch name {
	case "digit":
		return digit
	case "alpha":
		return lower || upper
	case "alnum":
		return digit || lower || upper
	case "lower":
		return lower
	case "upper":
		return upper || lower && foldCase
	case "space":
		return c == ' ' || c >= 9 && c <= 13
	case "xdigit":
		return digit || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
	case "punct":
		return c > ' ' && c < 0x7f && !digit && !lower && !upper
	}
	return false
}
