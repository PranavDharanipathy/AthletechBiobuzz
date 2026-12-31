package pranavfmt

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestStyle(t *testing.T) {
	in := "class A {\r\n    void f() {\r\n        int x = g(a,\r\n            b) +\r\n            1; //why\r\n        if (x > 0) {\r\n        } else {\r\n        }\r\n    }\r\n}\r\n"
	want := "class A {\r\n    void f() {\r\n\r\n        int x = g(a, b) + 1; //why\r\n        if (x > 0) {\r\n        }\r\n        else {\r\n        }\r\n    }\r\n}\r\n"
	got, w := Format(in, "A.java")
	if got != want || len(w) != 0 {
		t.Fatalf("got %q %v", got, w)
	}
}

func TestRefusesNonJava(t *testing.T) {
	dir := t.TempDir()
	java, md := filepath.Join(dir, "A.java"), filepath.Join(dir, "a.md")
	text := "if (a) {\n} else {\n}\n"
	for _, p := range []string{java, md} {
		if err := os.WriteFile(p, []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	if code := run([]string{java, md}, io.Discard, io.Discard); code != 2 {
		t.Fatal("exit", code)
	}
	for _, p := range []string{java, md} {
		if b, _ := os.ReadFile(p); string(b) != text {
			t.Fatal("touched", p)
		}
	}
}

func TestSameFileTwice(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a b.java")
	if err := os.WriteFile(p, []byte("if (a) {\n} else {\n}\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if code := run([]string{p, p}, &out, io.Discard); code != 0 || !strings.HasSuffix(out.String(), "\n1 file(s) changed\n") {
		t.Fatal(code, out.String())
	}
}

// inputs with what pranavfmt.py made of them; PRANAVFMT_CORPUS names a bigger one
func TestCorpus(t *testing.T) {
	path := os.Getenv("PRANAVFMT_CORPUS")
	if path == "" {
		path = "testdata/corpus.json"
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Path, Label, Text, Want string
		Warnings                []string
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	bad := 0
	for _, c := range cases {
		got, w := Format(c.Text, c.Path)
		if got != c.Want || !slices.Equal(w, c.Warnings) {
			if bad++; bad < 6 {
				i := 0
				for i < min(len(got), len(c.Want)) && got[i] == c.Want[i] {
					i++
				}
				t.Errorf("%s %s: byte %d: got %q want %q; warnings %v / %v", c.Path, c.Label, i,
					got[max(0, i-60):min(len(got), i+60)], c.Want[max(0, i-60):min(len(c.Want), i+60)], w, c.Warnings)
			}
		}
	}
	t.Logf("%d cases, %d differ", len(cases), bad)
}
