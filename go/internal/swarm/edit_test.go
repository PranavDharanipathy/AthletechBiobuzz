package swarm

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

const arm = `package x;

import java.util.List;

public class Arm {

    private double angle = 0;

    // moves it
    public void update(double dt) {

        angle += dt;
    }

    public double get() {
        return angle;
    }

    void stop() {
        angle = 0;
    }
}
`

func TestEditForms(t *testing.T) {
	f := put(t, "edit/a.txt", "one\ntwo\nthree\ntwo\n")
	no(t, "2 times (lines 2, 4)", edits("two", "2"), "edit", f, "--by", "x")
	ok(t, `[{"old":"two","new":"2","all":true},{"append":"four\n"}]`, "edit", f, "--by", "x")
	same(t, get(t, f), "one\n2\nthree\n2\nfour\n")
	ok(t, "@@old\none\n2\n@@new\n1\n@@end\n\n@@append\nfive \"quoted\" \\n\n@@end\n", "edit", f, "--by", "x")
	same(t, get(t, f), "1\nthree\n2\nfour\nfive \"quoted\" \\n\n")
	ok(t, "@@old\nthree\n@@new\n@@end\n", "edit", f, "--by", "x")
	same(t, get(t, f), "1\n2\nfour\nfive \"quoted\" \\n\n")
	ok(t, `{"old_string":"four","new_string":"4"}`, "edit", f, "--by", "x")
	no(t, "change the same text", edits("1\n2", "a", "2\n4", "b"), "edit", f, "--by", "x")
	no(t, "done before?", edits("four", "4"), "edit", f, "--by", "x")
	no(t, "unknown field", `[{"old":"4","neww":"5"}]`, "edit", f, "--by", "x")
	no(t, "say who you are", edits("4", "5"), "edit", f)
	no(t, "outside the repo", edits("4", "5"), "edit", "../../x.txt", "--by", "x")
	same(t, get(t, f), "1\n2\n4\nfive \"quoted\" \\n\n")
	ok(t, edits("", "new file\n"), "edit", "edit/new.txt", "--by", "x")
	same(t, get(t, "edit/new.txt"), "new file\n")
}

func TestAllOrNothing(t *testing.T) {
	f := put(t, "edit/b.txt", "one\ntwo\n")
	no(t, "nothing was written", edits("one", "1", "nine", "9"), "edit", f, "--by", "x")
	same(t, get(t, f), "one\ntwo\n")
}

func TestLineEndsStay(t *testing.T) {
	f := put(t, "edit/crlf.java", strings.ReplaceAll(arm, "\n", "\r\n"))
	ok(t, edits("        angle += dt;\n", "        angle += dt;\n        clamp();\n"), "edit", f, "--by", "x")
	ok(t, "void stop() {\n    angle = 1;\n}\n", "replace-member", f, "stop", "--by", "x")
	got := get(t, f)
	same(t, strings.Count(got, "\n"), strings.Count(got, "\r\n"))
	same(t, strings.ReplaceAll(got, "\r\n", "\n"), strings.NewReplacer("angle += dt;\n", "angle += dt;\n        clamp();\n", "stop() {\n        angle = 0;", "stop() {\n        angle = 1;").Replace(arm))
}

func TestMovedAnchorShowsWhatsThere(t *testing.T) {
	f := put(t, "edit/Arm.java", arm)
	ok(t, edits("angle += dt;", "angle += 2 * dt;"), "edit", f, "--by", "ann")
	out := no(t, "isn't in the file now", edits("        angle += dt;\n    }\n", "        angle -= dt;\n    }\n"), "edit", f, "--by", "bob")
	if !strings.Contains(out, "angle += 2 * dt;") || !strings.Contains(out, "changed by ann") {
		t.Fatal(out)
	}
}

func TestBrokenBracketsAndTwinsAreRefused(t *testing.T) {
	f := put(t, "edit/Arm2.java", arm)
	no(t, "never closed", edits("        angle += dt;\n    }", "        angle += dt;"), "edit", f, "--by", "x")
	no(t, "already there at line", edits("    void stop() {", "    public double get() {\n        return 1;\n    }\n\n    void stop() {"), "edit", f, "--by", "x")
	same(t, get(t, f), arm)
	ok(t, edits("    void stop() {", "    public double get(int unit) {\n        return 1;\n    }\n\n    void stop() {"), "edit", f, "--by", "x")
	g := put(t, "edit/i.go", "package p\n\nfunc init() { a() }\n\nvar _ = 1\n")
	ok(t, `[{"append":"\nfunc init() { b() }\n\nvar _ = 2\n"}]`, "edit", g, "--by", "x")
	p := put(t, "edit/p.py", "class A:\n    @property\n    def x(self):\n        return 1\n")
	ok(t, `[{"append":"\n    @x.setter\n    def x(self, v):\n        pass\n"}]`, "edit", p, "--by", "x")
}

func TestOwnership(t *testing.T) {
	f := put(t, "own/Arm.java", arm)
	ok(t, "", "plan", "own", f, "--agents", "2")
	out := ok(t, "", "status", "own", "--json")
	if !strings.Contains(out, "Arm.update(double)") {
		t.Fatal(out)
	}
	ok(t, "", "claim", "own", "s1", "--by", "ann")
	no(t, "is ann's", "", "claim", "own", "s1", "--by", "bob")
	ok(t, "", "claim", "own", "s2", "--by", "bob")
	no(t, "claimed by ann", edits("angle += dt;", "angle += 3 * dt;"), "edit", f, "--by", "bob")
	no(t, "claimed by ann", "public void update(double dt) {\n}", "replace-member", f, "update", "--by", "bob")
	ok(t, edits("angle += dt;", "angle += 3 * dt;"), "edit", f, "--by", "ann", "--job", "own")
	ok(t, edits("import java.util.List;", "import java.util.List;\nimport java.util.Map;"), "edit", f, "--by", "bob", "--job", "own")
	// a new method between two owners' methods is nobody's yet, then its maker's
	ok(t, edits("angle = 0;\n    }\n}", "angle = 0;\n    }\n\n    void more() {\n    }\n}"), "edit", f, "--by", "bob", "--job", "own")
	no(t, "claimed by bob", edits("void more() {\n", "void more() {\n        stop();\n"), "edit", f, "--by", "ann")
	st := ok(t, "", "status", "own")
	if !strings.Contains(st, "refused edits") || !strings.Contains(st, "3 edits by ann, bob") {
		t.Fatal(st)
	}
	put(t, f, strings.Replace(get(t, f), "return angle;", "return -angle;", 1))
	if st := ok(t, "", "status", "own"); !strings.Contains(st, "CONFLICT") || !strings.Contains(st, "changed outside bb swarm: Arm.get()") {
		t.Fatal(st)
	}
	no(t, "not yours", "", "release", "own", "s1", "--by", "bob")
	ok(t, "", "release", "own", "s1", "--by", "ann", "--done")
	ok(t, edits("angle += 3 * dt;", "angle += 4 * dt;"), "edit", f, "--by", "bob")
	ok(t, "", "claim", "own", "s2", "--by", "lead", "--force")
}

func TestInsertBetweenOwnedMethods(t *testing.T) {
	f := put(t, "own/B.java", "class B {\n    void a() {\n        x();\n    }\n\n    void b() {\n        x();\n    }\n}\n")
	ok(t, "", "plan", "ins", f, "--agents", "2")
	ok(t, "", "claim", "ins", "s1", "--by", "ann")
	ok(t, "", "claim", "ins", "s2", "--by", "bob")
	ok(t, edits("    void b() {", "    void c() {\n        x();\n    }\n\n    void b() {"), "edit", f, "--by", "eve")
	no(t, "claimed by", edits("void a() {\n        x();\n", "void a() {\n        x();\n        y();\n"), "edit", f, "--by", "eve")
}

func TestTwoJobsOneMethod(t *testing.T) {
	f := put(t, "own/Two.java", arm)
	ok(t, "", "plan", "two-a", f, "--agents", "2")
	ok(t, "", "plan", "two-b", f, "--agents", "2")
	ok(t, "", "claim", "two-a", "s1", "--by", "ann")
	no(t, "holds slice s1 of job two-a", "", "claim", "two-b", "s1", "--by", "bob")
	no(t, "already has a plan", "", "plan", "two-a", f)
}

var wasID = regexp.MustCompile(`--was ([0-9a-f]{8})`)

func TestReplaceMember(t *testing.T) {
	f := put(t, "rep/Arm.java", arm)
	ok(t, "public double get() {\n    return angle * 2;\n}\n", "replace-member", f, "Arm.get", "--by", "x")
	same(t, get(t, f), strings.Replace(arm, "return angle;", "return angle * 2;", 1))
	no(t, "rename with edit", "void halt() {\n}", "replace-member", f, "stop", "--by", "x")
	no(t, "has 2 members", "void stop() {\n}\nvoid b() {\n}", "replace-member", f, "stop", "--by", "x")
	no(t, "doesn't close", "void stop() {", "replace-member", f, "stop", "--by", "x")
	no(t, "has no member nope", "void nope() {}", "replace-member", f, "nope", "--by", "x")

	seen := wasID.FindStringSubmatch(ok(t, "", "read", f, "stop"))
	ok(t, "void stop() {\n    angle = 5;\n}", "replace-member", f, "stop", "--by", "ann")
	out := no(t, "changed since you read it", "void stop() {\n    angle = 6;\n}", "replace-member", f, "stop", "--by", "bob", "--was", seen[1])
	no(t, "was changed by ann", "void stop() {\n    angle = 6;\n}", "replace-member", f, "stop", "--by", "bob")
	ok(t, "void stop() {\n    angle = 6;\n}", "replace-member", f, "stop", "--by", "bob", "--was", wasID.FindStringSubmatch(out)[1])
	// the comment above goes only when the new text has its own
	ok(t, "public void update(double dt) {\n    angle -= dt;\n}", "replace-member", f, "update", "--by", "x")
	if !strings.Contains(get(t, f), "    // moves it\n    public void update(double dt) {\n        angle -= dt;\n    }\n") {
		t.Fatal(get(t, f))
	}
	g := put(t, "rep/a.go", "package a\n\ntype T struct{}\n\nfunc (t *T) A() int { return 1 }\n\nfunc A() {}\n")
	no(t, "could be", "func A() { b() }", "replace-member", g, "A", "--by", "x")
	ok(t, "func (t *T) A() int { return 2 }", "replace-member", g, "T.A", "--by", "x")
	m := put(t, "rep/a.md", "# A\n\none\n\n## B\n\ntwo\n\n# C\n\nthree\n")
	ok(t, "## B\n\nnew\n", "replace-member", m, "B", "--by", "x")
	same(t, get(t, m), "# A\n\none\n\n## B\n\nnew\n\n# C\n\nthree\n")
}

var numbered = regexp.MustCompile(`(?m)^ *\d+\t`)

// what read shows goes back in unchanged, and so does a member whose first line lost its indent
func TestReadThenReplaceKeepsTheIndent(t *testing.T) {
	py := "class A:\n    def b(self):\n        return 1\n\n    def c(self):\n        return 2\n"
	for _, x := range [][3]string{{"back/Arm.java", arm, "update"}, {"back/a.py", py, "b"}, {"back/Win.java", strings.ReplaceAll(arm, "\n", "\r\n"), "update"}} {
		f := put(t, x[0], x[1])
		_, text, _ := strings.Cut(ok(t, "", "read", f, x[2]), "\n")
		text = numbered.ReplaceAllString(text, "")
		ok(t, text, "replace-member", f, x[2], "--by", "x")
		same(t, get(t, f), x[1])
		ok(t, strings.TrimLeft(text, " "), "replace-member", f, x[2], "--by", "x")
		same(t, get(t, f), x[1])
	}
	f := put(t, "back/b.py", py)
	ok(t, "def b(self):\n    return 3\n", "replace-member", f, "b", "--by", "x")
	same(t, get(t, f), strings.Replace(py, "return 1", "return 3", 1))
}

// killed between the journal and the file: that edit never was, the agent's others still come out
func TestUndoAgentAfterACrash(t *testing.T) {
	f := put(t, "crashed/a.txt", "one\ntwo\nthree\n")
	ok(t, edits("one", "1"), "edit", f, "--by", "ann", "--job", "crashed")
	ok(t, edits("two", "2"), "edit", f, "--by", "bob", "--job", "crashed")
	is := hash([]byte(get(t, f)))
	if err := appendJournal("crashed", entry{At: now(), By: "ann", Kind: "edit", File: f, Before: is, After: "never", Hunks: []hunk{{Line: 3, Old: "three\n", New: "3\n"}}}); err != nil {
		t.Fatal(err)
	}
	ok(t, "", "undo", "crashed", "--by", "lead", "--agent", "ann")
	same(t, get(t, f), "one\n2\nthree\n")
}

func TestTextFromAFile(t *testing.T) {
	f := put(t, "from/a.txt", "one\n")
	e := put(t, "from/e.json", edits("one", "two"))
	ok(t, "", "edit", f, "--by", "x", "--from", absPath(e))
	same(t, get(t, f), "two\n")
}

func TestUndo(t *testing.T) {
	a := put(t, "undo/A.java", arm)
	b := put(t, "undo/b.txt", "one\n")
	ok(t, edits("angle += dt;", "angle += 9;"), "edit", a, "--by", "ann", "--job", "undo")
	ok(t, edits("one", "two"), "edit", b, "--by", "bob", "--job", "undo")
	ok(t, edits("", "made\n"), "edit", "undo/c.txt", "--by", "bob", "--job", "undo")
	ok(t, "", "undo", "undo", "--by", "lead")
	same(t, get(t, a), arm)
	same(t, get(t, b), "one\n")
	if _, err := os.Stat(absPath("undo/c.txt")); !os.IsNotExist(err) {
		t.Fatal("the new file is still there")
	}
	if out := ok(t, "", "undo", "undo", "--by", "lead"); !strings.Contains(out, "already is") {
		t.Fatal(out)
	}
	// work after the undo is a new start
	ok(t, edits("one", "1"), "edit", b, "--by", "bob", "--job", "undo")
	ok(t, "", "undo", "undo", "--by", "lead")
	same(t, get(t, b), "one\n")
}

func TestUndoLeavesOthersWork(t *testing.T) {
	a := put(t, "undo2/a.txt", "one\n")
	b := put(t, "undo2/b.txt", "one\n")
	ok(t, edits("one", "two"), "edit", a, "--by", "ann", "--job", "undo2")
	ok(t, edits("one", "two"), "edit", b, "--by", "ann", "--job", "undo2")
	put(t, a, "two\nhand\n")
	no(t, "undo2/a.txt: changed since the job's last edit", "", "undo", "undo2", "--by", "lead")
	same(t, get(t, b), "two\n")
	no(t, "left alone", "", "undo", "undo2", "--by", "lead", "--partial")
	same(t, get(t, a), "two\nhand\n")
	same(t, get(t, b), "one\n")
	c := put(t, "undo2/c.txt", "one\n")
	ok(t, edits("one", "two"), "edit", c, "--by", "ann", "--job", "undo3")
	ok(t, edits("two", "three"), "edit", c, "--by", "bob", "--job", "other")
	no(t, "by bob in job other", "", "undo", "undo3", "--by", "lead")
}

func TestUndoOneAgent(t *testing.T) {
	a := put(t, "undo4/A.java", arm)
	ok(t, edits("angle += dt;", "angle += 9;"), "edit", a, "--by", "ann", "--job", "undo4")
	ok(t, edits("return angle;", "return 7;"), "edit", a, "--by", "bob", "--job", "undo4")
	ok(t, edits("angle += 9;", "angle += 9;\n        go();"), "edit", a, "--by", "ann", "--job", "undo4")
	ok(t, "", "undo", "undo4", "--by", "lead", "--agent", "ann")
	same(t, get(t, a), strings.Replace(arm, "return angle;", "return 7;", 1))
}

// died after the journal line, before the file: undo has to see that it never happened
func TestUndoAfterACrash(t *testing.T) {
	f := put(t, "crash/a.txt", "one\n")
	ok(t, edits("one", "two"), "edit", f, "--by", "ann", "--job", "crash")
	es, err := readJournal("crash")
	if err != nil {
		t.Fatal(err)
	}
	lost := es[0]
	lost.Before, lost.After = es[0].After, hash([]byte("three\n"))
	if err := appendJournal("crash", lost); err != nil {
		t.Fatal(err)
	}
	h, _ := os.OpenFile(jobDir("crash", "journal.jsonl"), os.O_APPEND|os.O_WRONLY, 0)
	h.WriteString(`{"n":0,"at":17`)
	h.Close()
	ok(t, edits("two", "2"), "edit", f, "--by", "bob", "--job", "crash")
	ok(t, "", "undo", "crash", "--by", "lead")
	same(t, get(t, f), "one\n")
}

func TestPlan(t *testing.T) {
	f := put(t, "plan/Big.java", bigJava(80))
	out := ok(t, "", "plan", "plan1", f, "--agents", "5")
	if !strings.Contains(out, "6 slices") || !strings.Contains(out, "shared: imports and fields") {
		t.Fatal(out)
	}
	j, _, _ := loadJob("plan1")
	seen := map[string]bool{}
	for _, s := range j.Slices {
		if !s.Head && (s.Lines < 60 || s.Lines > 90) {
			t.Errorf("%s has %d of 400 lines", s.ID, s.Lines)
		}
		for _, k := range s.Files[0].Keys {
			if seen[k] {
				t.Errorf("%s is in two slices", k)
			}
			seen[k] = true
		}
	}
	same(t, len(seen), 82)

	var fs []string
	for _, n := range []string{"a", "b", "c", "d", "e", "f"} {
		fs = append(fs, put(t, "plan/"+n+".go", "package p\n\nfunc "+strings.ToUpper(n)+"x() {}\n\nfunc "+n+"() {\n\tAx()\n}\n"))
	}
	out = ok(t, "", append([]string{"plan", "plan2", "--agents", "3"}, fs...)...)
	if strings.Count(out, "whole file") != 6 || !strings.Contains(out, "uses s1: func Ax()") {
		t.Fatal(out)
	}
	h := put(t, "plan/H.java", "class H {\n    static class Arm {\n        private int hits;\n        int now;\n        void f(int now) {\n            hits = now;\n            g();\n        }\n        void g() {\n        }\n    }\n    static class B {\n        private int hits;\n        int then;\n        void f() {\n            hits = new Arm().now;\n            h();\n        }\n        private void h() {\n        }\n    }\n}\n")
	ok(t, "", "plan", "plan4", h, "--agents", "2")
	j, _, _ = loadJob("plan4")
	var uses []string
	for _, s := range j.Slices {
		for _, n := range s.Needs {
			uses = append(uses, s.ID+" uses "+n.From+" "+n.Sig)
		}
	}
	same(t, strings.Join(uses, "\n"), "s2 uses s1 static class Arm\ns2 uses s1 int now")
	no(t, "doesn't exist", "", "plan", "plan3", "plan/none.go")
	no(t, "bad job name", "", "plan", "a/b", f)
}
