package review

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"biobuzz/internal/repo"
)

func TestParseDiff(t *testing.T) {
	text := `diff --git a/A.java b/A.java
index 1..2 100644
--- a/A.java
+++ b/A.java
@@ -3 +3,2 @@ class A
--- old
+++ new
+two
@@ -9,2 +10,0 @@
-gone
-gone too
diff --git a/old/B.md b/new/B.md
similarity index 100%
rename from old/B.md
rename to new/B.md
diff --git a/C.java b/C.java
deleted file mode 100644
--- a/C.java
+++ /dev/null
@@ -1 +0,0 @@
-x
`
	d := parseDiff(text)
	a := d["A.java"]
	if a == nil || len(a.hunks) != 2 || a.hunks[0].old[0] != "-- old" || a.hunks[0].new[1] != "two" || a.size() != 5 {
		t.Fatalf("%+v", a)
	}
	if !a.touches(3, 3) || !a.touches(4, 9) || a.touches(5, 9) || !a.touches(10, 11) || a.touches(12, 20) {
		t.Error("touches is off")
	}
	if d["new/B.md"] == nil || d["new/B.md"].from != "old/B.md" || !d["C.java"].deleted {
		t.Error("rename or delete lost")
	}
}

// the tests of the robot's Java are Go now: a pack has to find them, or it says "untested" about everything
func TestPacksShowTheGoTests(t *testing.T) {
	k := &packer{dirs: map[string]*dirIndex{}, simtest: readTests()}
	if len(k.simtest) == 0 {
		t.Skip("no go/simtest here")
	}
	c := &class{name: "WallFix"}
	p := &page{seen: map[string]bool{}}
	k.tests(p, []*chunk{{file: tc + "Utility/WallFix.java", kind: "robot", c: c, defs: map[string]bool{"snap": true}}})
	if s := p.String(); !strings.Contains(s, "wall_fix_test.go") || !strings.Contains(s, ".Snap(") {
		t.Error(s)
	}
	p = &page{seen: map[string]bool{}}
	k.tests(p, []*chunk{{file: tc + "Utility/Nobody.java", kind: "robot", c: &class{name: "NobodyTestsThis"}, defs: map[string]bool{"snap": true}}})
	if s := p.String(); !strings.Contains(s, "untested") {
		t.Error(s)
	}
}

var shown = regexp.MustCompile(`^\+ *(\d+) \| `)

// every changed line of a real, big commit is in exactly one pack
func TestPacksHoldTheWholeDiff(t *testing.T) {
	const base = "d068102"
	if _, err := repo.Git("cat-file", "-e", base); err != nil {
		t.Skip("no history here")
	}
	dir := t.TempDir()
	only := []string{"TeamCode", "Sim/src/main", "Sim/src/test/java"}
	if err := pack(options{pack: dir, base: base, files: only}, io.Discard); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	var idx packIndex
	if err := json.Unmarshal(b, &idx); err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	minus := 0
	for _, p := range idx.Packs {
		b, err := os.ReadFile(p.Path)
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(string(b), "\n"); n != p.Lines {
			t.Errorf("%s has %d lines, the index says %d", p.Path, n, p.Lines)
		}
		at := ""
		for _, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(l, "## ") {
				at = strings.Fields(l)[1]
			}
			if m := shown.FindStringSubmatch(l); m != nil {
				got[at+":"+m[1]]++
			}
			if strings.HasPrefix(l, "-      | ") {
				minus++
			}
		}
	}
	d, err := readDiff(base, only)
	if err != nil {
		t.Fatal(err)
	}
	lines, old := 0, 0
	for _, p := range d.paths() {
		f := d.files[p]
		if skipPath(p) != "" || f.binary {
			continue
		}
		for _, h := range f.hunks {
			if f.deleted {
				old += min(len(h.old), 150)
				continue
			}
			old += len(h.old)
			for i := range h.new {
				lines++
				k := p + ":" + strconv.Itoa(h.a+i)
				if got[k] != 1 {
					t.Errorf("%s is in %d packs", k, got[k])
				}
				delete(got, k)
			}
		}
	}
	for k := range got {
		t.Errorf("%s isn't in the diff", k)
	}
	if minus < old {
		t.Errorf("%d of %d deleted lines shown", minus, old)
	}
	t.Logf("%d new lines, %d old, %d packs", lines, old, len(idx.Packs))
	if t.Failed() {
		t.FailNow()
	}
	for _, p := range idx.Packs {
		if p.Changed > 2*packLines {
			t.Errorf("pack %d has %d changed lines", p.ID, p.Changed)
		}
	}
}
