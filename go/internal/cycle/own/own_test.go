package own

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"biobuzz/internal/cycle/build"
	"biobuzz/internal/repo"
)

func TestRead(t *testing.T) {
	r := read(`{"Action":"start","Package":"biobuzz/jrt"}
{"Action":"run","Package":"biobuzz/jrt","Test":"TestA"}
{"Action":"output","Package":"biobuzz/jrt","Test":"TestA","Output":"=== RUN   TestA\n"}
{"Action":"output","Package":"biobuzz/jrt","Test":"TestA/x","Output":"    a_test.go:3: 1 isn't 2\n"}
{"Action":"output","Package":"biobuzz/jrt","Test":"TestA/x","Output":"    --- FAIL: TestA/x (0.00s)\n"}
{"Action":"fail","Package":"biobuzz/jrt","Test":"TestA/x"}
{"Action":"fail","Package":"biobuzz/jrt","Test":"TestA"}
{"Action":"skip","Package":"biobuzz/jrt","Test":"TestB"}
{"Action":"output","Package":"biobuzz/jrt","Output":"FAIL\n"}
{"Action":"fail","Package":"biobuzz/jrt"}
{"Action":"output","Package":"biobuzz/internal/repo","Output":"ok  \tbiobuzz/internal/repo\t(cached)\n"}
{"Action":"pass","Package":"biobuzz/internal/repo"}
{"ImportPath":"biobuzz/internal/x [biobuzz/internal/x.test]","Action":"build-output","Output":"internal/x/x.go:4:2: undefined: y\n"}
{"Action":"fail","Package":"biobuzz/internal/x","FailedBuild":"biobuzz/internal/x [biobuzz/internal/x.test]"}
{"Action":"output","Package":"biobuzz/internal/z","Output":"panic: test timed out after 20m0s\n"}
{"Action":"fail","Package":"biobuzz/internal/z"}
{"Action":"run","Package":"biobuzz/internal/q","Test":"TestCut`)
	want := []string{
		"jrt TestA/x\n    a_test.go:3: 1 isn't 2\n    --- FAIL: TestA/x (0.00s)",
		"internal/x\ninternal/x/x.go:4:2: undefined: y",
		"internal/z\npanic: test timed out after 20m0s",
	}
	for i := range want {
		if i >= len(r.Failed) || strings.ReplaceAll(r.Failed[i], "\n    ", "\n") != strings.ReplaceAll(want[i], "\n    ", "\n") {
			t.Fatalf("%q\nwant %q", r.Failed, want)
		}
	}
	if strings.Join(r.late, " ") != "./internal/z" {
		t.Errorf("%q", r.late)
	}
	if len(r.Failed) != 3 || r.Packages != 4 || strings.Join(r.good, " ") != "./internal/repo" || strings.Join(r.bad, " ") != "./jrt ./internal/x ./internal/z" || r.Skipped != 1 {
		t.Errorf("%+v", r)
	}
}

// with real go commands on a module of two packages: what fails isn't remembered, not even when it passed with the same files before
func TestForgets(t *testing.T) {
	root := filepath.ToSlash(t.TempDir())
	names(t, root)
	put(t, root, map[string]string{
		"go.mod":             "module biobuzz\n\ngo 1.27\n",
		"jrt/a_test.go":      "package jrt\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n",
		"internal/b_test.go": "package internal\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestB(t *testing.T) {\n\tif _, err := os.Stat(\"../../outside\"); err == nil {\n\t\tt.Fatal(\"no\")\n\t}\n}\n",
	})
	os.MkdirAll(root+"/go/.bb", 0o755)
	for i, c := range []struct {
		fresh       bool
		ran         bool
		same, wrong int
	}{{false, true, 0, 0}, {false, false, 0, 0}, {true, true, 0, 1}, {false, true, 1, 1}} {
		if i == 2 {
			if err := os.WriteFile(root+"/outside", nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		last.of = "" //another process
		r, err := Run(t.Context(), c.fresh, true)
		if err != nil {
			t.Fatal(err)
		}
		if r.Ran != c.ran || r.Same != c.same || len(r.Failed) != c.wrong {
			t.Errorf("%d: %+v", i, r)
		}
	}
}

func TestStream(t *testing.T) {
	was := every
	every = 0
	defer func() { every = was }()
	var got []string
	s := &stream{passed: func(l []string) { got = append(got, l...) }}
	text := `{"Action":"pass","Package":"biobuzz/a","Test":"TestA"}
{"Action":"pass","Package":"biobuzz/a"}
{"Action":"fail","Package":"biobuzz/b"}
{"Action":"pass","Package":"biobuzz/c"}
`
	for _, b := range []byte(text) {
		s.Write([]byte{b})
	}
	if strings.Join(got, " ") != "./a ./c" || s.text.String() != text {
		t.Errorf("%q", got)
	}
}

func TestTwice(t *testing.T) {
	for _, c := range []struct {
		now    bool
		second *Report
		want   string
	}{
		{false, &Report{Packages: 1, good: []string{"./b"}}, "[a TestX\nno] [./c ./b] 3"},
		{false, &Report{Packages: 1, Failed: []string{"b TestSlow\nhangs"}, late: []string{"./b"}}, "[a TestX\nno b TestSlow\nhangs] [./c] 3"},
		{true, nil, "[a TestX\nno b TestSlow\nlate b/b\nno] [./c] 3"},
	} {
		n := 0
		r, err := twice([]string{"./a", "./b", "./c"}, c.now, func(l []string, now bool) (*Report, error) {
			if n++; n == 1 {
				r := &Report{Packages: 3, Failed: []string{"a TestX\nno", "b TestSlow\nlate"}, good: []string{"./c"}, late: []string{"./b"}}
				if c.now {
					r.Failed = append(r.Failed, "b/b\nno")
				}
				return r, nil
			}
			if strings.Join(l, " ") != "./b" || !now {
				t.Errorf("%v %v", l, now)
			}
			return c.second, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprint(r.Failed, r.good, r.Packages); strings.ReplaceAll(got, "  ", " ") != c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
}

func names(t *testing.T, root string) {
	was, wasRoot := folders, repo.Root
	repo.Root = func() string { return root }
	t.Cleanup(func() { folders, repo.Root = was, wasRoot })
}

func put(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for f, text := range files {
		f = filepath.Join(root, "go", f)
		os.MkdirAll(filepath.Dir(f), 0o755)
		if err := os.WriteFile(f, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// a change runs the tests of what it can reach, and nothing else
func TestReach(t *testing.T) {
	root := filepath.ToSlash(t.TempDir())
	names(t, root)
	put(t, root, map[string]string{
		"go.mod":                          "module biobuzz\n",
		"jrt/a.go":                        "package jrt\n",
		"sim/s.go":                        "package sim\n",
		"internal/tagged/t_test.go":       "//go:build other\n\npackage tagged\n",
		"internal/tagged/t.go":            "package tagged\n\nimport _ \"biobuzz/internal/low\"\n",
		"internal/runs/r_test.go":         "package runs\n\nvar x = \"./internal/tagged\"\n",
		"internal/uses/u_test.go":         "package uses\n\nimport _ \"biobuzz/sim\"\n",
		"jrt/a_test.go":                   "package jrt\n",
		"translate/T.java":                "class T {}\n",
		"translate/t_test.go":             "package translate\n\nimport _ \"biobuzz/jrt\"\n",
		"internal/low/l.go":               "package low\n",
		"internal/low/l_test.go":          "package low\n",
		"internal/mid/m.go":               "package mid\n\nimport _ \"biobuzz/internal/low\"\n\nvar x = \"go/translate/T.java\"\n",
		"internal/mid/help/x.txt":         "x",
		"internal/mid/testdata/w/want.go": "package w\n",
		"internal/low/LOW.md":             "# x\n",
		"internal/low/testdata/want.md":   "# x\n",
		"internal/top/t.go":               "package top\n\nimport _ \"biobuzz/internal/mid\"\n",
		"internal/top/t_test.go":          "package top\n\nvar f = \"../mid/testdata/w/want.go\"\n",
	})
	was := keys(look())
	if len(was) != 6 {
		t.Fatalf("%v", was)
	}
	for _, c := range []struct{ file, want string }{
		{"jrt/a.go", "./jrt ./translate"},
		{"jrt/a_test.go", "./jrt"},
		{"sim/s.go", "./internal/uses"},
		{"translate/T.java", "./internal/top ./translate"},
		{"internal/low/l.go", "./internal/low ./internal/runs ./internal/top"},
		{"internal/tagged/t.go", "./internal/runs"},
		{"internal/low/l_test.go", "./internal/low"},
		{"internal/mid/m.go", "./internal/top"},
		{"internal/mid/help/x.txt", "./internal/top"},
		{"internal/mid/testdata/w/want.go", "./internal/top"},
		{"internal/mid/testdata/other", ""},
		{"internal/low/LOW.md", ""},
		{"internal/low/testdata/want.md", "./internal/low"},
		{"internal/_x/new.go", ""},
		{"go.mod", "./internal/low ./internal/runs ./internal/top ./internal/uses ./jrt ./translate"},
	} {
		old, err := os.ReadFile(filepath.Join(root, "go", c.file))
		put(t, root, map[string]string{c.file: string(old) + "//\n"})
		var l []string
		for p, k := range keys(look()) {
			if was[p] != k {
				l = append(l, p)
			}
		}
		slices.Sort(l)
		if strings.Join(l, " ") != c.want {
			t.Errorf("%s: %v, want %s", c.file, l, c.want)
		}
		if err != nil {
			os.Remove(filepath.Join(root, "go", c.file))
		} else {
			put(t, root, map[string]string{c.file: string(old)})
		}
	}
}

// every package with tests is in it, as the go command names them
func TestAllOfThem(t *testing.T) {
	text, err := build.Go(t.Context(), repo.Path("go"), "list", "-f", "{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}", "./jrt", "./translate", "./internal/...", "./cmd/...").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	var want []string
	for _, p := range strings.Fields(string(text)) {
		want = append(want, "."+strings.TrimPrefix(p, "biobuzz"))
	}
	slices.Sort(want)
	if got := slices.Sorted(maps.Keys(keys(look()))); !slices.Equal(got, want) {
		t.Errorf("%v\nwant %v", got, want)
	}
}

// the hash is about the files, not about the folder they're in, and every kind of file counts
func TestContent(t *testing.T) {
	seen := map[string]bool{}
	for _, f := range []string{"", "a.go", "help.txt", "_simtest/x.go", "sub/testdata/want"} {
		var two []string
		for range 2 {
			root := filepath.ToSlash(t.TempDir())
			names(t, root)
			put(t, root, map[string]string{"go.mod": "", "jrt/x": ""})
			if f != "" {
				put(t, root, map[string]string{"jrt/" + f: "x"})
			}
			two = append(two, content(look()))
		}
		if two[0] != two[1] {
			t.Errorf("%q: another folder, another hash", f)
		}
		if seen[two[0]] {
			t.Errorf("%q changed nothing", f)
		}
		seen[two[0]] = true
	}
	root := filepath.ToSlash(t.TempDir())
	names(t, root)
	put(t, root, map[string]string{"go.mod": "", "jrt/API.md": "a"})
	was := content(look())
	put(t, root, map[string]string{"jrt/API.md": "b"})
	if content(look()) != was {
		t.Error("a doc counts")
	}
}
