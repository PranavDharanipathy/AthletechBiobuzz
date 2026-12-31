package matchreview

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"biobuzz/internal/tools/matchreview/pyfmt"
)

// testdata/cases.json: what tools/match_review.py (python 3.14) answered and wrote, case after case in one tree
type golden struct {
	File, Text string
	Args       []string
	Code       int
	Out        string
	Err        *string // null: python only had a traceback
	Files      map[string]string
}

func plain(s, root string) string {
	for _, r := range []string{strings.ReplaceAll(root, `\`, `\\`), root, filepath.ToSlash(root)} {
		s = strings.ReplaceAll(s, r, "ROOT")
	}
	return strings.ReplaceAll(s, "\r\n", "\n")
}

func readTree(base string) map[string]string {
	out := map[string]string{}
	filepath.Walk(base, func(p string, st os.FileInfo, err error) error {
		if err == nil && !st.IsDir() {
			data, _ := os.ReadFile(p)
			rel, _ := filepath.Rel(base, p)
			out[filepath.ToSlash(rel)] = string(data)
		}
		return nil
	})
	return out
}

func TestGoldenCases(t *testing.T) {
	data, err := os.ReadFile("testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []golden
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.CopyFS(filepath.Join(root, "run"), os.DirFS("testdata/run")); err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(root, "tuning-data", "match-reviews")
	before := map[string]string{}
	ran := 0
	for _, c := range cases {
		if c.Args == nil {
			p := filepath.Join(base, filepath.FromSlash(c.File))
			os.MkdirAll(filepath.Dir(p), 0o755)
			if err := os.WriteFile(p, []byte(c.Text), 0o644); err != nil {
				t.Fatal(err)
			}
			before[c.File] = c.Text
			continue
		}
		ran++
		args := make([]string, len(c.Args))
		for i, a := range c.Args {
			args[i] = strings.ReplaceAll(a, "ROOT", root)
		}
		var o, e bytes.Buffer
		code := run(env{&o, &e, root}, args)
		name := strings.Join(c.Args, " ")
		if code != c.Code {
			t.Errorf("%s: exit %d, python %d\n%s", name, code, c.Code, e.String())
		}
		slash := func(b *bytes.Buffer) string { return strings.ReplaceAll(plain(b.String(), root), `\`, "/") }
		if out := slash(&o); out != c.Out {
			t.Errorf("%s: stdout %s", name, firstDiff(c.Out, out))
		}
		if errs := slash(&e); c.Err != nil && errs != *c.Err {
			t.Errorf("%s: stderr %s", name, firstDiff(*c.Err, errs))
		}
		now := readTree(base)
		for k, v := range now {
			want, wrote := c.Files[k]
			if old, was := before[k]; was && old == v && !wrote {
				continue
			}
			if got := plain(v, root); !wrote {
				t.Errorf("%s: wrote %s, python didn't", name, k)
			} else if got != plain(want, root) {
				t.Errorf("%s: %s %s", name, k, firstDiff(want, got))
			}
		}
		for k := range c.Files {
			if _, ok := now[k]; !ok {
				t.Errorf("%s: %s is missing", name, k)
			}
		}
		before = now
	}
	if ran < 90 {
		t.Fatal("only", ran, "cases ran")
	}
}

// python wrote a found match over one added by hand when the numbers met
func TestMatchesKeepsHandAddedOnes(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "tuning-data", "match-reviews", "x")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "review.json"), []byte(`{"team": 1, "videos": [], "overlay": {}, "matches": {"2": {"label": "by hand"}}}`), 0o644)
	os.WriteFile(filepath.Join(dir, "overlay-0.csv"), fakeOverlay(), 0o644)
	var first string
	for range 20 {
		var o, e bytes.Buffer
		if code := run(env{&o, &e, root}, []string{"matches", "x"}); code != 0 {
			t.Fatal(e.String())
		}
		data, _ := os.ReadFile(filepath.Join(dir, "review.json"))
		if first == "" {
			first = string(data)
		}
		// again finds the same matches, so nothing may move
		if string(data) != first {
			t.Fatal("not the same twice: ", firstDiff(first, string(data)))
		}
	}
	v, err := pyfmt.Loads(first)
	if err != nil {
		t.Fatal(err)
	}
	m := v.(*pyfmt.Obj).Get("matches").(*pyfmt.Obj)
	if got := fmt.Sprint(m.Keys) + pyfmt.Repr(m.Get("2")); got != "[2 3 4]{'label': 'by hand'}" {
		t.Fatal(got)
	}
}
