package swarm

import (
	"fmt"
	"strings"
	"testing"
)

const goContract = `package calc

import "fmt"

type Calc struct{ total float64 }

// @@part math
func (c *Calc) Add(x float64) error
func Mean(xs []float64) float64

// @@part show
func (c *Calc) Show() string

// @@end
var _ = fmt.Sprint
`

func TestWeaveGo(t *testing.T) {
	f := "weave/calc.go"
	ok(t, goContract, "parts", "wgo", f, "--contract", "--by", "lead")
	out := no(t, "not in yet: math, show", "", "weave", "wgo", f, "--by", "lead")
	_ = out
	ok(t, "", "claim", "wgo", "math", "--by", "ann")
	no(t, "part math is ann's", "x", "parts", "wgo", f, "--put", "math", "--by", "bob")
	no(t, "Mean is missing", "func (c *Calc) Add(x float64) error { return nil }\n", "parts", "wgo", f, "--put", "math", "--by", "ann")
	no(t, "the contract says", "func (c *Calc) Add(x float32) error { return nil }\n\nfunc Mean(v []float64) float64 { return 0 }\n", "parts", "wgo", f, "--put", "math", "--by", "ann")
	ok(t, "import (\n\t\"errors\"\n\t\"math\"\n\t\"os\"\n)\n\n// adds\nfunc (c *Calc) Add(value float64) error {\n  if math.IsNaN(value) { return errors.New(\"nan\") }\n\tc.total += value\n\treturn nil\n}\n\nfunc Mean(v []float64) float64 { return sum(v) / float64(len(v)) }\n\nfunc sum(v []float64) (s float64) {\n\tfor _, x := range v {\n\t\ts += x\n\t}\n\treturn\n}\n",
		"parts", "wgo", f, "--put", "math", "--by", "ann")
	no(t, "not in yet: show", "", "weave", "wgo", f, "--by", "lead")
	ok(t, "import (\n\t\"fmt\"\n\t\"math\"\n)\n\nfunc (c *Calc) Show() string { return fmt.Sprint(math.Round(c.total)) }\n\nfunc sum() {}\n", "parts", "wgo", f, "--put", "show", "--by", "bob")
	no(t, "sum is in part math and part show", "", "weave", "wgo", f, "--by", "lead")
	if fileThere(absPath(f)) {
		t.Fatal("written with a problem in it")
	}
	ok(t, "import (\n\t\"fmt\"\n\t\"math\"\n)\n\nfunc (c *Calc) Show() string { return fmt.Sprint(math.Round(c.total)) }\n", "parts", "wgo", f, "--put", "show", "--by", "bob")
	ok(t, "", "weave", "wgo", f, "--by", "lead", "--check")
	if fileThere(absPath(f)) {
		t.Fatal("--check wrote it")
	}
	if out := ok(t, "", "weave", "wgo", f, "--by", "lead"); !strings.Contains(out, `nothing uses the import "os"`) {
		t.Fatal(out)
	}
	same(t, get(t, f), `package calc

import (
	"errors"
	"fmt"
	"math"
)

type Calc struct{ total float64 }

// adds
func (c *Calc) Add(value float64) error {
	if math.IsNaN(value) {
		return errors.New("nan")
	}
	c.total += value
	return nil
}

func Mean(v []float64) float64 { return sum(v) / float64(len(v)) }

func sum(v []float64) (s float64) {
	for _, x := range v {
		s += x
	}
	return
}

func (c *Calc) Show() string { return fmt.Sprint(math.Round(c.total)) }

var _ = fmt.Sprint
`)
	// again is fine, over someone's change isn't
	ok(t, "", "weave", "wgo", f, "--by", "lead")
	put(t, f, get(t, f)+"\nfunc hand() {}\n")
	no(t, "--over", "", "weave", "wgo", f, "--by", "lead")
	ok(t, "", "weave", "wgo", f, "--by", "lead", "--over")
}

func TestWeaveJava(t *testing.T) {
	f := "weave/Arm.java"
	ok(t, `package x;

import java.util.List;

public class Arm {

    private double angle;

    // @@part move
    public void update(double dt);
    static int[] pair(List<Double> a, int b[]) throws Exception;
    // @@part tell
    public double get();
    // @@end
}
`, "parts", "wj", f, "--contract")
	no(t, "the contract says", "void update(double dt) {\n}\nstatic int[] pair(List<Double> a, int[] b) throws Exception { return null; }\n", "parts", "wj", f, "--put", "move", "--by", "a")
	no(t, "the contract says", "public void update(double dt) {\n}\nstatic int[] pair(List<Integer> a, int[] b) throws Exception { return null; }\n", "parts", "wj", f, "--put", "move", "--by", "a")
	ok(t, "import java.util.List;\nimport java.util.Map;\n\npublic void update(final double time) {\n\n    angle += time;\n}\n\npublic static final int NO = 1;\n\nstatic int[] pair(List<Double> a, int[] b) throws Exception { return null; }\n", "parts", "wj", f, "--put", "move", "--by", "a")
	ok(t, "@Override\npublic double get() {\n    return angle;\n}\n", "parts", "wj", f, "--put", "tell", "--by", "b")
	ok(t, "", "weave", "wj", f, "--by", "lead")
	same(t, get(t, f), `package x;

import java.util.List;
import java.util.Map;

public class Arm {

    private double angle;

    public void update(final double time) {

        angle += time;
    }

    public static final int NO = 1;

    static int[] pair(List<Double> a, int[] b) throws Exception { return null; }

    @Override
    public double get() {
        return angle;
    }
}
`)
}

func TestWeaveFromAPlan(t *testing.T) {
	f := put(t, "weave/Big.java", bigJava(6))
	ok(t, "", "plan", "wp", f, "--agents", "2")
	j, _, _ := loadJob("wp")
	want := bigJava(6)
	for _, s := range j.Slices {
		if s.Head {
			continue
		}
		c, err := readCurrent(f, "")
		if err != nil {
			t.Fatal(err)
		}
		var text []string
		for _, k := range s.Files[0].Keys {
			m := c.byKey()[k]
			text = append(text, strings.TrimSpace(c.text(m)))
		}
		body := strings.ReplaceAll(strings.Join(text, "\n\n    "), "return a +", "return 2 * a +")
		ok(t, "    "+body, "parts", "wp", f, "--put", s.ID, "--by", s.ID)
	}
	ok(t, "", "weave", "wp", f, "--by", "lead")
	same(t, get(t, f), strings.ReplaceAll(want, "return a +", "return 2 * a +"))
}

func TestPartsAtOnce(t *testing.T) {
	const n = 20
	f := "weave/many.go"
	var c strings.Builder
	c.WriteString("package many\n")
	for i := range n {
		fmt.Fprintf(&c, "\n// @@part p%d\nfunc F%d() int\n", i, i)
	}
	ok(t, c.String(), "parts", "wm", f, "--contract")
	var cs []*procCmd
	for i := range n {
		x := child("run", "parts", "wm", f, "--put", fmt.Sprintf("p%d", i), "--by", fmt.Sprintf("a%d", i))
		x.Stdin = strings.NewReader(fmt.Sprintf("import \"strconv\"\n\nfunc F%d() int { return len(strconv.Itoa(%d)) }\n", i, i))
		cs = append(cs, x)
	}
	startAll(t, cs)
	ok(t, "", "weave", "wm", f, "--by", "lead")
	got := get(t, f)
	same(t, strings.Count(got, "strconv\""), 1)
	at := 0
	for i := range n {
		k := strings.Index(got, fmt.Sprintf("func F%d()", i))
		if k <= at {
			t.Fatalf("F%d is missing or out of order", i)
		}
		at = k
	}
	j, _, _ := loadJob("wm")
	same(t, len(j.Claims), n)
}

func TestImportsGoBelowThePythonDocstring(t *testing.T) {
	got, bad := addImports(python, "#!x\n\n\"\"\"tool\nimport no\n\"\"\"\nX = 1\n", []string{"import os"})
	same(t, bad, "[]")
	same(t, got, "#!x\n\n\"\"\"tool\nimport no\n\"\"\"\nimport os\n\nX = 1\n")
}

func TestWeavePython(t *testing.T) {
	f := "weave/a.py"
	ok(t, "\"\"\"tool\"\"\"\nimport os\n\n# @@part one\ndef read(path): ...\n# @@part two\nclass Out:\n    def write(self, x): ...\n# @@end\nif __name__ == \"__main__\":\n    read(1)\n", "parts", "wpy", f, "--contract")
	ok(t, "import sys\nfrom a import b, c\n\ndef read(path):\n    return b(sys.argv)\n", "parts", "wpy", f, "--put", "one", "--by", "a")
	ok(t, "class Out:\n    def write(self, x):\n        print(x)\n", "parts", "wpy", f, "--put", "two", "--by", "b")
	ok(t, "", "weave", "wpy", f, "--by", "lead")
	same(t, get(t, f), "\"\"\"tool\"\"\"\nimport os\nfrom a import b\nfrom a import c\nimport sys\n\ndef read(path):\n    return b(sys.argv)\n\nclass Out:\n    def write(self, x):\n        print(x)\n\nif __name__ == \"__main__\":\n    read(1)\n")
}
