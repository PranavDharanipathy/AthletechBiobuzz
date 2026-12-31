// Package known reads go/simtest/known-failures.txt: tests that fail and stay failing, each with what it says.
package known

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

const File = "go/simtest/known-failures.txt"

type Failure struct {
	Test string // Class.method
	Says string
	Why  string // where the reason is written down
}

// Same: it fails as written down. Only spaces and line breaks don't count
func (f Failure) Same(message string) bool { return flat(message) == f.Says }

// Key is its TEST_LEDGER.md entry: another message is another entry
func (f Failure) Key() string {
	h := sha256.Sum256([]byte(f.Says))
	return File + "::" + f.Test + "@" + hex.EncodeToString(h[:4])
}

func flat(s string) string { return strings.Join(strings.Fields(s), " ") }

// Read: no file is no known failures
func Read(path string) ([]Failure, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return Parse(string(b))
}

func Parse(text string) ([]Failure, error) {
	var all []Failure
	seen := map[string]bool{}
	whole := func() error {
		if n := len(all); n > 0 && (all[n-1].Says == "" || all[n-1].Why == "") {
			return fmt.Errorf("%s: %s needs a says: and a why: line", File, all[n-1].Test)
		}
		return nil
	}
	n := 0
	for l := range strings.Lines(text) {
		n++
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		word, rest, _ := strings.Cut(l, ":")
		rest = flat(rest)
		switch {
		case word == "test" && rest != "":
			if err := whole(); err != nil {
				return nil, err
			}
			if seen[rest] {
				return nil, fmt.Errorf("%s:%d: %s is in it twice", File, n, rest)
			}
			seen[rest] = true
			all = append(all, Failure{Test: rest})
		case word == "says" && len(all) > 0 && all[len(all)-1].Says == "":
			all[len(all)-1].Says = rest
		case word == "why" && len(all) > 0 && all[len(all)-1].Why == "":
			all[len(all)-1].Why = rest
		default:
			return nil, fmt.Errorf("%s:%d: %q isn't test:, says: or why:", File, n, l)
		}
	}
	return all, whole()
}
