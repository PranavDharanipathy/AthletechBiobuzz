package swarm

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

type procCmd struct {
	*exec.Cmd
	out, err bytes.Buffer
}

func bigJava(n int) string {
	var b strings.Builder
	b.WriteString("package x;\n\nimport java.util.List;\n\nclass Big {\n\n    private int count = 0;\n")
	for i := range n {
		fmt.Fprintf(&b, "\n    int m%d(int a) {\n\n        return a + %d;\n    }\n", i, i)
	}
	b.WriteString("}\n")
	return b.String()
}

func startAll(t *testing.T, cs []*procCmd) {
	t.Helper()
	for i, c := range cs {
		if err := c.Start(); err != nil {
			t.Fatalf("process %d: %v", i, err)
		}
	}
	for i, c := range cs {
		if err := c.Wait(); err != nil {
			t.Errorf("process %d: %v\n%s%s", i, err, c.out.String(), c.err.String())
		}
	}
}

func TestFiftyProcessesEditOneFile(t *testing.T) {
	const n = 50
	f := put(t, "many/Big.java", bigJava(n))
	var cs []*procCmd
	for i := range n {
		c := child("run", "edit", f, "--by", fmt.Sprintf("agent%d", i), "--job", "many")
		// a change, a growth and a shared spot at the end of the class
		c.Stdin = strings.NewReader(edits(
			fmt.Sprintf("        return a + %d;\n", i), fmt.Sprintf("        int b%d = a * %d;\n        return b%d;\n", i, i+1, i),
			fmt.Sprintf("    int m%d(int a) {", i), fmt.Sprintf("    int extra%d() { return %d; }\n\n    int m%d(int a) {", i, i, i)))
		cs = append(cs, c)
	}
	startAll(t, cs)
	var want strings.Builder
	want.WriteString("package x;\n\nimport java.util.List;\n\nclass Big {\n\n    private int count = 0;\n")
	for i := range n {
		fmt.Fprintf(&want, "\n    int extra%d() { return %d; }\n\n    int m%d(int a) {\n\n        int b%d = a * %d;\n        return b%d;\n    }\n", i, i, i, i, i+1, i)
	}
	want.WriteString("}\n")
	if got := get(t, f); got != want.String() {
		t.Fatalf("an edit was lost:\n%s", got)
	}
	es, err := readJournal("many")
	if err != nil || len(es) != n {
		t.Fatalf("%d journal lines, %v", len(es), err)
	}
	for i := 1; i < n; i++ {
		if es[i].Before != es[i-1].After {
			t.Fatalf("journal line %d doesn't follow the one before", i)
		}
	}
	ok(t, "", "undo", "many", "--by", "lead")
	same(t, get(t, f), bigJava(n))
}

var counter = regexp.MustCompile(`count = (\d+);`)

// reads, adds one, and sends it as an edit; when someone was faster it's refused and tries again
func countUp(rel, by string) int {
	for range 20000 {
		b, _, err := readFile(absPath(rel))
		if err != nil {
			fmt.Println(err)
			return 1
		}
		g := counter.FindSubmatch(b)
		k, _ := strconv.Atoi(string(g[1]))
		n, out := sw(edits(string(g[0]), fmt.Sprintf("count = %d;", k+1)), "edit", rel, "--by", by, "--job", "counting")
		if n == 0 {
			return 0
		}
		if !strings.Contains(out, "isn't in the file now") {
			fmt.Println(out)
			return 1
		}
		nap(1)
	}
	return 1
}

func TestSameLineByManyLosesNothing(t *testing.T) {
	const n = 30
	f := put(t, "count/C.java", "class C {\n    int count = 0;\n}\n")
	var cs []*procCmd
	for i := range n {
		cs = append(cs, child("count", f, fmt.Sprintf("a%d", i)))
	}
	startAll(t, cs)
	same(t, get(t, f), fmt.Sprintf("class C {\n    int count = %d;\n}\n", n))
}

func TestManyClaimOneSlice(t *testing.T) {
	const n = 30
	f := put(t, "claims/Big.java", bigJava(40))
	ok(t, "", "plan", "claims", f, "--agents", "4")
	var cs []*procCmd
	for i := range n {
		c := child("run", "claim", "claims", "s2", "--by", fmt.Sprintf("a%d", i))
		cs = append(cs, c)
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
	}
	won := 0
	for _, c := range cs {
		if c.Wait() == nil {
			won++
		} else if !strings.Contains(c.err.String(), "claimed") {
			t.Errorf("%s", c.err.String())
		}
	}
	same(t, won, 1)
}

func holdLock(rel string) {
	l, err := lockFile(rel, "holder")
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	fmt.Println("held")
	time.Sleep(time.Minute)
	l.unlock()
}

func startHolder(t *testing.T, rel string) *exec.Cmd {
	t.Helper()
	c := child("hold", rel).Cmd
	c.Stdout, c.Stderr = nil, nil
	out, err := c.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Process.Kill(); c.Wait() })
	b := make([]byte, 4)
	if _, err := out.Read(b); err != nil || string(b) != "held" {
		t.Fatalf("%q %v", b, err)
	}
	return c
}

func TestKilledProcessLeavesNoLock(t *testing.T) {
	f := put(t, "dead/a.txt", "one\ntwo\n")
	c := startHolder(t, f)
	c.Process.Kill()
	c.Wait()
	begin := time.Now()
	ok(t, edits("two", "three"), "edit", f, "--by", "next")
	if d := time.Since(begin); d > 5*time.Second {
		t.Fatalf("waited %s for a dead process", d)
	}
	same(t, get(t, f), "one\nthree\n")
}

func TestLiveLockIsWaitedForThenNamed(t *testing.T) {
	f := put(t, "live/a.txt", "one\ntwo\n")
	was := lockWait
	defer func() { lockWait = was }()
	lockWait = 300 * time.Millisecond
	c := startHolder(t, f)
	no(t, "holder (pid", edits("two", "three"), "edit", f, "--by", "next")
	same(t, get(t, f), "one\ntwo\n")
	lockWait = 20 * time.Second
	time.AfterFunc(200*time.Millisecond, func() { c.Process.Kill() })
	ok(t, edits("two", "three"), "edit", f, "--by", "next")
	same(t, get(t, f), "one\nthree\n")
}

func TestOutsideWriteBetweenReadAndWrite(t *testing.T) {
	f := put(t, "outside/a.go", "package a\n\nfunc a() {}\n\nfunc b() {}\n")
	tries := 0
	_, _, _, err := commit(f, commitOpts{by: "x", kind: "edit"}, func(c *current) (change, error) {
		if tries++; tries <= 3 {
			// an editor saves while the tool is between its read and its write
			put(t, f, strings.Replace(get(t, f), "func b() {}", fmt.Sprintf("func b%d() {}\n\nfunc b() {}", tries), 1))
		}
		return c.apply([]edit{{Old: "func a() {}", New: "func a() { b() }"}})
	})
	if err != nil {
		t.Fatal(err)
	}
	same(t, get(t, f), "package a\n\nfunc a() { b() }\n\nfunc b1() {}\n\nfunc b2() {}\n\nfunc b3() {}\n\nfunc b() {}\n")
	same(t, tries, 4)
}

func TestOutsideWriteTakesTheAnchorAway(t *testing.T) {
	f := put(t, "outside/b.go", "package a\n\nfunc a() {}\n")
	_, _, _, err := commit(f, commitOpts{by: "x", kind: "edit"}, func(c *current) (change, error) {
		put(t, f, "package a\n\nfunc a() { other() }\n")
		return c.apply([]edit{{Old: "func a() {}", New: "func a() { mine() }"}})
	})
	if err == nil || !strings.Contains(err.Error(), "other()") {
		t.Fatal(err)
	}
	same(t, get(t, f), "package a\n\nfunc a() { other() }\n")
}

// readers never see half a file
func TestReadersSeeWholeFiles(t *testing.T) {
	x, y := strings.Repeat("x", 300_000)+"\n", strings.Repeat("y", 200_000)+"\n"
	f := put(t, "whole/a.txt", x)
	stop := make(chan bool)
	done := make(chan error, 1)
	go func() {
		for {
			select {
			case <-stop:
				done <- nil
				return
			default:
			}
			b, there, err := readFile(absPath(f))
			if err != nil || !there || string(b) != x && string(b) != y {
				done <- fmt.Errorf("saw %d bytes, there %v, %v", len(b), there, err)
				return
			}
		}
	}()
	for i := range 60 {
		from, to := x, y
		if i%2 == 1 {
			from, to = y, x
		}
		if err := writeOver(absPath(f), []byte(from), true, []byte(to)); err != nil {
			t.Error(err)
			break
		}
	}
	close(stop)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestOpenFileDelaysTheWrite(t *testing.T) {
	f := put(t, "open/a.txt", "one\n")
	h, err := os.OpenFile(absPath(f), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(300*time.Millisecond, func() { h.Close() })
	ok(t, edits("one", "two"), "edit", f, "--by", "x")
	same(t, get(t, f), "two\n")
}

// processes that die anywhere in an edit: each edit is in whole or not at all, nobody is stuck, and undo still finds the way back
func TestDyingMidEdit(t *testing.T) {
	const n = 40
	f := put(t, "dying/Big.java", bigJava(n))
	var cs []*procCmd
	for i := range n {
		c := child("run", "edit", f, "--by", fmt.Sprintf("a%d", i), "--job", "dying")
		c.Stdin = strings.NewReader(edits(fmt.Sprintf("return a + %d;", i), fmt.Sprintf("return a - %d;", i)))
		cs = append(cs, c)
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
	}
	died := 0
	for i, c := range cs {
		if i%2 == 0 {
			time.Sleep(time.Duration(i%7) * 5 * time.Millisecond)
			c.Process.Kill()
		}
	}
	for i, c := range cs {
		if c.Wait() != nil {
			died++
			if i%2 == 1 {
				t.Errorf("%d: %s", i, c.err.String())
			}
		}
	}
	got := get(t, f)
	in := 0
	for i := range n {
		is, was := strings.Contains(got, fmt.Sprintf("return a - %d;", i)), strings.Contains(got, fmt.Sprintf("return a + %d;", i))
		if is == was || i%2 == 1 && !is {
			t.Errorf("edit %d: in %v, old text there %v", i, is, was)
		}
		if is {
			in++
		}
	}
	t.Logf("%d died, %d edits in", died, in)
	same(t, strings.ReplaceAll(got, "return a - ", "return a + "), bigJava(n))
	ok(t, "", "undo", "dying", "--by", "lead")
	same(t, get(t, f), bigJava(n))
}
