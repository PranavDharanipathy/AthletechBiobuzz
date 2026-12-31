package testguard

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"biobuzz/internal/proc"
)

const goBase = `package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

const tolerance = 0.5

var limits = []float64{1, 2}

type rig struct{ kp, kd float64 }

func newRig() *rig { return &rig{kp: 10.5, kd: 0.041} }

func (r *rig) step(dt float64) float64 { return r.kp * dt }

func Test_FlywheelTest_settles(t *testing.T) {
	r := newRig()
	want := 1500.0
	bad := 0
	for i := 0; i < 400; i++ {
		got := r.step(0.02)
		if math.Abs(got-want) > 25 {
			bad++
		}
	}
	jrt.Assert_assertTrue_String_boolean("settles", bad < 3)
	jrt.Assert_assertEquals_double_double_double(want, r.step(1), 2.0)
	if bad > 10 {
		t.Fatalf("%d bad", bad)
	}
}

func TestCases(t *testing.T) {
	for _, c := range []struct {
		name string
		in   float64
	}{
		{"low", 1},
		{"high", 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			if newRig().step(c.in) < 3 {
				t.Errorf("%s", c.name)
			}
		})
	}
	t.Run("zero", func(t *testing.T) { check(t, 0) })
}

func check(t *testing.T, x float64) {
	t.Helper()
	if x != 0 {
		t.Error(x)
	}
}

func use() { _ = robot.FlywheelConstants_KV }

type WheelTest struct{ kp float64 }

func NewWheelTest() *WheelTest { return &WheelTest{} }

func (w *WheelTest) StaysClose() {
	worse := jrt.NewStringBuilder()
	near := func(a, b float64) { jrt.Assert_assertEquals_double_double_double(a, b, 1) }
	for k := range 4 {
		now := newRig().step(float64(k))
		if now > 0.5 {
			worse.Append_String("bad")
		}
	}
	WheelTest_near(w.kp, 7)
	near(w.kp, w.kp)
	jrt.Assert_assertTrue_boolean(worse.Length() == 0)
}

func WheelTest_near(a, b float64) { jrt.Assert_assertEquals_double_double_double(a, b, 0.01) }

func runWheelTest(t *testing.T, name string, test func(*WheelTest)) {
	jrt.RunTest(t, "WheelTest."+name, func(r *jrt.TestRun) {
		c := NewWheelTest()
		r.Test(func() { test(c) })
	})
}

func TestWheelTest_staysClose(t *testing.T) {
	runWheelTest(t, "staysClose", (*WheelTest).StaysClose)
}

func ExampleRig() {
	fmt.Println(newRig().kp)
	// Output: 10.5
}

func BenchmarkRig(b *testing.B) { newRig() }
`

func TestGoRules(t *testing.T) {
	const settles, cases, body = "::Test_FlywheelTest_settles", "::TestCases", "::WheelTest.StaysClose"
	for _, c := range []struct{ name, from, to, key, says string }{
		{"assert gone", "\tjrt.Assert_assertTrue_String_boolean(\"settles\", bad < 3)\n", "", settles, "fewer asserts (3 -> 2)"},
		{"tolerance up", "r.step(1), 2.0)", "r.step(1), 9.0)", settles, "assert changed or removed"},
		{"count up", "bad < 3", "bad < 30", settles, "assert changed or removed"},
		{"limit in the if before the fail", "if bad > 10 {", "if bad > 100 {", settles, "assert changed or removed: if bad > 10"},
		{"never reached", "if bad > 10 {", "if false && bad > 10 {", settles, "assert changed or removed"},
		{"limit behind the count", "> 25 {", "> 250 {", settles, "numbers changed"},
		{"count another way", "math.Abs(got-want) > 25", "math.Abs(got-want) > slack(got)", settles, "value the asserts use changed"},
		{"expected value", "want := 1500.0", "want := 1300.0", settles, "numbers changed: want := 1500.0"},
		{"expected value computed", "want := 1500.0", "want := r.step(1)", settles, "value the asserts use changed: want := 1500.0"},
		{"expected value moved later", "\tif bad > 10 {", "\tbad = 0\n\tif bad > 10 {", settles, "value the asserts use changed: also bad = 0"},
		{"round the other way", "i < 400", "i > 400", settles, "comparison changed"},
		{"fewer rounds", "i < 400", "i < 40", settles, "numbers changed"},
		{"own rig tuned", "\twant := 1500.0", "\tr.kp = 99\n\twant := 1500.0", settles, "existing test now sets a field: r.kp = 99"},
		{"robot constant set", "\twant := 1500.0", "\trobot.FlywheelConstants_KV = 1\n\twant := 1500.0", settles, "existing test now sets a field"},
		{"skip", "\twant := 1500.0", "\tt.Skip(\"later\")\n\twant := 1500.0", settles, "skip or swallow added"},
		{"assume", "\twant := 1500.0", "\tjrt.Assume_assumeTrue_boolean(fast)\n\twant := 1500.0", settles, "skip or swallow added"},
		{"short", "\twant := 1500.0", "\tif testing.Short() {\n\t\treturn\n\t}\n\twant := 1500.0", settles, "skip or swallow added"},
		{"early return", "\twant := 1500.0", "\tif r.kd > 0 {\n\t\treturn\n\t}\n\twant := 1500.0", settles, "jump added"},
		{"recover", "\twant := 1500.0", "\tdefer func() { recover() }()\n\twant := 1500.0", settles, "skip or swallow added"},
		{"loop left early", "\t\tgot := r.step(0.02)", "\t\tif i > 5 {\n\t\t\tbreak\n\t\t}\n\t\tgot := r.step(0.02)", settles, "jump added"},
		{"renamed away", "func Test_FlywheelTest_settles", "func disabled_settles", settles, "test removed"},
		{"lower case after Test", "func TestCases", "func Testcases", cases, "test removed"},
		{"signature", "func TestCases(t *testing.T)", "func TestCases(t *testing.T, x int)", cases, "no longer a test"},
		{"case gone", "\t\t{\"high\", 2},\n", "", cases, "fewer cases (2 -> 1)"},
		{"case easier", "{\"high\", 2}", "{\"high\", 20}", cases, "numbers changed"},
		{"subtest gone", "\tt.Run(\"zero\", func(t *testing.T) { check(t, 0) })\n", "", cases, "subtest removed"},
		{"fail to log", "t.Errorf(\"%s\", c.name)", "t.Logf(\"%s\", c.name)", cases, "fewer asserts"},
		{"helper softened", "if x != 0 {", "if x > 5 {", "::helper:check", "helper changed"},
		{"helper method", "return r.kp * dt", "return 1500", "::helper:rig.step", "helper changed"},
		{"constant", "tolerance = 0.5", "tolerance = 5", "::helper:tolerance", "helper changed"},
		{"table", "{1, 2}", "{1}", "::helper:limits", "helper changed"},
		{"helper gone", "func use() { _ = robot.FlywheelConstants_KV }\n", "", "::helper:use", "helper removed"},
		{"TestMain", "func use() {", "func TestMain(m *testing.M) { os.Exit(0) }\n\nfunc use() {", "::helper:TestMain", "TestMain added"},
		{"init", "func use() {", "func init() { robot.X = 1 }\n\nfunc use() {", "::helper:init", "init added"},
		{"build tag", "package simtest", "//go:build ignore\n\npackage simtest", "", "build tag changed"},
		{"package", "package simtest", "package other", "", "package changed"},
		{"broken", "func use() {", "func use( {", "", "doesn't parse any more"},

		{"fake t", "\twant := 1500.0", "\tt = new(testing.T)\n\twant := 1500.0", settles, "skip or swallow added: t = new(testing.T)"},
		{"fake jrt", "\twant := 1500.0", "\tjrt := soft{}\n\twant := 1500.0", settles, "skip or swallow added: jrt := soft{}"},
		{"swallowed", "\twant := 1500.0", "\tjrt.Try(func() { r.step(1) })\n\twant := 1500.0", settles, "skip or swallow added: Try(...)"},
		{"another jrt", "\"biobuzz/jrt\"", "jrt \"biobuzz/internal/soft\"", "", "jrt is another package now: biobuzz/jrt -> biobuzz/internal/soft"},
		{"init by a var", "func use() {", "var _ = quiet()\n\nfunc use() {", "::helper:_", "_ added"},
		{"init by a named var", "func use() {", "var now = func() int { robot.X = 1; return 1 }()\n\nfunc use() {", "::helper:now", "now added"},

		{"converted: tolerance", "WheelTest_near(w.kp, 7)", "WheelTest_near(w.kp, 9)", body, "assert changed or removed: WheelTest_near(w.kp, 7)"},
		{"converted: assert by a helper gone", "\tWheelTest_near(w.kp, 7)\n", "", body, "fewer asserts"},
		{"converted: assert by a closure gone", "\tnear(w.kp, w.kp)\n", "", body, "assert changed or removed: near(w.kp, w.kp)"},
		{"converted: closure softened", "(a, b, 1) }", "(a, b, 10) }", body, "assert changed or removed"},
		{"converted: what counts as bad", "if now > 0.5 {", "if now > newRig().kd {", body, "value the asserts use changed: for range 4: if now > 0.5: worse.Append_String"},
		{"converted: helper softened", "(a, b, 0.01)", "(a, b, 1)", "::helper:WheelTest_near", "helper changed"},
		{"converted: runs another", "(*WheelTest).StaysClose)", "(*WheelTest).Nothing)", "-2", ""},
		{"converted: not run", "\trunWheelTest(t, \"staysClose\", (*WheelTest).StaysClose)\n", "", "-2", ""},
		{"converted: gone", "func TestWheelTest_staysClose(t *testing.T) {\n\trunWheelTest(t, \"staysClose\", (*WheelTest).StaysClose)\n}\n", "", "::TestWheelTest_staysClose", "test removed"},
		{"example's output", "// Output: 10.5", "// prints 10.5", "::helper:ExampleRig", "helper changed"},

		{"converted: stricter only adds", "\tnear(w.kp, w.kp)\n", "\tnear(w.kp, w.kp)\n\tnear(1, 1)\n", "-", ""},
		{"benchmark", "{ newRig() }", "{ newRig().step(1) }", "-", ""},
		{"new import", "\t\"math\"\n", "\t\"math\"\n\t\"slices\"\n", "-", ""},
		{"type check", "func use() {", "var _ stepper = (*rig)(nil)\n\nfunc use() {", "-", ""},
		{"comment", "\twant := 1500.0", "\t// from the log\n\twant := 1500.0", "-", ""},
		{"spacing", "bad < 3", "bad  <  3", "-", ""},
		{"stricter only adds", "\tif bad > 10 {", "\tjrt.Assert_assertTrue_boolean(r.kp > 1)\n\tif bad > 10 {", "-", ""},
		{"new test", "func use() {", "func TestMore(t *testing.T) { t.Error(1) }\n\nfunc use() {", "-", ""},
		{"new helper", "func use() {", "func more() {}\n\nfunc use() {", "-", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			if strings.Count(goBase, c.from) != 1 {
				t.Fatalf("%q isn't once in the base", c.from)
			}
			out := map[string][]string{}
			goFindings("go/simtest/x_test.go", goBase, strings.Replace(goBase, c.from, c.to, 1), out)
			expect(t, out, "go/simtest/x_test.go", c.key, c.says)
		})
	}
}

func expect(t *testing.T, out map[string][]string, path, key, says string) {
	t.Helper()
	if key == "-2" { // both halves of a converted test say so
		if len(out) != 2 {
			t.Errorf("want two keys, got %q", out)
		}
		return
	}
	if key == "-" {
		if len(out) > 0 {
			t.Errorf("should be fine, got %q", out)
		}
		return
	}
	if !slices.ContainsFunc(out[path+key], func(s string) bool { return strings.Contains(s, says) }) {
		t.Errorf("no %q for %q, got %q", says, key, out)
	}
	if len(out) != 1 {
		t.Errorf("more than one key: %q", out)
	}
}

const javaBase = `package x;

import static org.junit.Assert.assertTrue;
import static org.junit.Assert.assertEquals;

public class ATest {

    private static final double LIMIT = 0.5, OTHER = 2;

    private double settle(double kp) {
        return kp * 2;
    }

    @Test
    public void settles() {
        double want = 1500;
        run(400);
        if (n < 3) more();
        assertEquals(want, speed(), 2.0);
        assertTrue("near", bad < 3);
    }

    @Test
    public void quick() { assertTrue(settle(1) > 1); }

    @Test public void inline() {
        assertTrue(settle(2) > 1);
    }

    static final double[][] TABLE = {
        {1, 2},
    };

    @Test
    public void split(
        ) {
        assertTrue(settle(3) > 1);
    }
}
`

func TestJavaRules(t *testing.T) {
	const settles = "::settles"
	for _, c := range []struct{ name, from, to, key, says string }{
		{"assert gone", "        assertTrue(\"near\", bad < 3);\n", "", settles, "fewer asserts (2 -> 1)"},
		{"tolerance", "speed(), 2.0", "speed(), 9.0", settles, "assert changed or removed: assertEquals(want, speed(), 2.0);"},
		{"numbers", "run(400)", "run(4000)", settles, "numbers changed: run(400);  ->  run(4000);"},
		{"comparison", "if (n < 3) more();", "if (n > 3) more();", settles, "comparison changed"},
		{"expected", "want = 1500", "want = 1300", settles, "numbers changed"},
		{"ignore under @Test", "    @Test\n    public void settles", "    @Test\n    @Ignore\n    public void settles", settles, "@Ignore added"},
		{"assume", "        run(400);", "        Assume.assumeTrue(false);\n        run(400);", settles, "Assume added"},
		{"catch", "        run(400);", "        try {\n            run(400);\n        } catch (Exception e) {\n        }", settles, "catch added"},
		{"field set", "        run(400);", "        FlywheelConstants.FLYWHEEL_KV = 1;\n        run(400);", settles, "existing test now sets a field"},
		{"early return", "        run(400);", "        if (slow) return;\n        run(400);", settles, "return added"},
		{"timeout", "    @Test\n    public void settles", "    @Test(expected = Error.class)\n    public void settles", settles, "@Test options changed"},
		{"annotation gone", "    @Test\n    public void settles", "    public void settles", settles, "@Test annotation removed"},
		{"renamed", "void settles()", "void settled()", settles, "@Test removed"},
		{"one-line test", "settle(1) > 1", "settle(1) > 0", "::quick", "assert changed or removed"},
		{"helper", "return kp * 2", "return kp * 3", "::helper:settle", "helper changed"},
		{"constant", "LIMIT = 0.5", "LIMIT = 5", "::helper:field:LIMIT", "helper changed"},
		{"class ignored", "public class ATest", "@Ignore\npublic class ATest", "", "@Ignore added"},
		{"@Before", "    private double settle", "    @Before\n    public void set() {\n        X.y = 1;\n    }\n\n    private double settle", "::helper:set", "@Before added"},

		{"annotation commented out", "    @Test\n    public void settles", "    //@Test\n    public void settles", settles, "@Test annotation removed"},
		{"commented out", "    @Test\n    public void settles", "    /*\n    @Test\n    public void settles", "-6", ""},
		{"annotation on the line", "settle(2) > 1", "settle(2) > 0", "::inline", "assert changed or removed"},
		{"that annotation gone", "@Test public void inline", "public void inline", "::inline", "@Test annotation removed"},
		{"ignored on the line", "@Test public void inline", "@Ignore @Test public void inline", "::inline", "@Ignore added"},
		{"table over lines", "{1, 2}", "{1, 3}", "::helper:class body", "line outside the methods changed or removed: {1, 2},"},
		{"signature over lines", "settle(3) > 1", "settle(3) > 0", "::helper:class body", "assertTrue(settle(3) > 1)"},
		{"abstract", "public class ATest", "public abstract class ATest", "::helper:class body", "public class ATest {"},
		{"static block", "    private double settle", "    static {\n        X.y = 1;\n    }\n\n    private double settle", "::helper:static block", "static block added"},
		{"soft assert", "org.junit.Assert.assertTrue", "x.Soft.assertTrue", "", "assertTrue is imported from elsewhere: org.junit.Assert.assertTrue -> x.Soft.assertTrue"},

		{"unused import gone", "import static org.junit.Assert.assertEquals;\n", "", "-", ""},
		{"javadoc", "    private double settle", "    /** @Ignore\n     * public void x() {\n     */\n    private double settle", "-", ""},
		{"new test", "    private double settle", "    @Test\n    public void more() {\n        assertTrue(true);\n    }\n\n    private double settle", "-", ""},
		{"another constant", "OTHER = 2;", "OTHER = 2, MORE = 3;", "-", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.key == "-6" { // the comment runs to the file's end
				out := map[string][]string{}
				javaFindings("p", javaBase, strings.Replace(javaBase, c.from, c.to, 1), true, out)
				if out["p::settles"] == nil || out["p::quick"] == nil || out["p::inline"] == nil {
					t.Errorf("%q", out)
				}
				return
			}
			if strings.Count(javaBase, c.from) != 1 {
				t.Fatalf("%q isn't once in the base", c.from)
			}
			now := strings.Replace(javaBase, c.from, c.to, 1)
			out, strict := map[string][]string{}, map[string][]string{}
			javaFindings("p", javaBase, now, false, out)
			javaFindings("p", javaBase, now, true, strict)
			for k := range out {
				if _, ok := strict[k]; !ok {
					t.Errorf("the strict rules lost %s", k)
				}
			}
			expect(t, strict, "p", c.key, c.says)
		})
	}
}

func scratch(t *testing.T, files map[string]string) (root string, git func(args ...string)) {
	root = filepath.ToSlash(t.TempDir())
	git = func(args ...string) {
		t.Helper()
		c := proc.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "core.autocrlf=false"}, args...)...)
		c.Dir = root
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q")
	put(t, root, files)
	git("add", "-A")
	git("commit", "-qm", "1")
	return root, git
}

func put(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for p, text := range files {
		p = root + "/" + p
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWholeGuard(t *testing.T) {
	const java, goes, tool, data = "Sim/src/test/java/ATest.java", "go/simtest/a_test.go", "go/internal/x/x_test.go", "go/simtest/testdata/a.txt"
	root, git := scratch(t, map[string]string{"TeamCode/src/test/java/BTest.java": javaBase, "TeamCode/src/main/A.java": "", java: javaBase, goes: goBase, tool: goBase, data: "1\n", "go/simtest/rig.go": "package simtest\n\nfunc a() {}\n", "go/sim/plant.go": "package sim\n"})
	look := func(staged bool, errs, warns int, keys ...string) {
		t.Helper()
		e, w, err := judged(root, "HEAD", staged)
		if err != nil {
			t.Fatal(err)
		}
		got := append(slices.Clone(e), w...)
		if len(e) != errs || len(w) != warns {
			t.Fatalf("%d errors %d warnings, want %d %d: %q", len(e), len(w), errs, warns, got)
		}
		for _, k := range keys {
			if !slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, k+": ") }) {
				t.Errorf("no %s in %q", k, got)
			}
		}
	}
	look(false, 0, 0)
	put(t, root, map[string]string{java: strings.ReplaceAll(javaBase, "\n", "\r\n"), "go/sim/plant.go": "package sim\n\nvar x int\n"})
	look(false, 0, 0)
	looser := strings.Replace(javaBase, "2.0", "9.0", 1)
	put(t, root, map[string]string{java: looser, goes: strings.Replace(goBase, "2.0)", "9.0)", 1), data: "2\n", "go/simtest/rig.go": "package simtest\n\nfunc a() { println() }\n"})
	os.Remove(root + "/" + tool)
	keys := []string{java + "::settles", goes + "::Test_FlywheelTest_settles", data, "go/simtest/rig.go::helper:a", tool}
	look(false, 5, 0, keys...)
	look(true, 0, 0)
	git("add", "-A")
	look(true, 5, 0, keys...)
	git("write-tree") // fills in the index's tree ids, as a commit does
	look(true, 5, 0, keys...)
	put(t, root, map[string]string{java: javaBase})
	look(false, 4, 0)
	look(true, 5, 0)

	entry := func(key, approved string) string {
		return fmt.Sprintf("## `%s`\n- change: x\n- why: x\n- evidence: x\n%s\n", key, approved)
	}
	put(t, root, map[string]string{ledgerFile: "# x\n\n" + entry(keys[0], "- approved: pending") + entry(keys[1], "- approved: P 2026") + entry(keys[2], "") + "## " + keys[4]})
	look(true, 3, 1, keys[0], keys[2], keys[3], keys[4])
	e, _, _ := judged(root, "HEAD", true)
	if want := tool + ": TEST_LEDGER.md entry lacks change:, why:, evidence:, approved:"; !slices.Contains(e, want) {
		t.Errorf("no %q in %q", want, e)
	}
	if _, _, err := judged(root, "nothing", false); err == nil {
		t.Error("an unknown base passed")
	}
	git("mv", "-f", java, "Sim/src/test/java/BTest.java")
	look(true, 4, 0, java)
}

func TestKinds(t *testing.T) {
	want := map[string]kind{
		"Sim/src/test/java/a/B.java": javaTest, "TeamCode/src/test/java/B.java": javaTest, "Sim/src/main/java/B.java": notTest,
		"Sim/src/test/resources/a.csv": notTest, "go/simtest/a_test.go": goTest, "go/simtest/help.go": goTest, "go/jrt/a_test.go": goTest,
		"go/internal/x/testdata/want.txt": goData, "go/jrt/junit_assert.go": goTest, "go/jrt/junit.go": goTest, "go/jrt/math.go": notTest,
		"go/sim/a.go": notTest, "go/simtest/testdata/x/a.csv": goData, "go/simtest/testdata/a_test.go": goData, "go/gen/robot/a_test.go": notTest,
	}
	for _, p := range slices.Sorted(maps.Keys(want)) {
		if got := kindOf(p); got != want[p] {
			t.Errorf("%s: %d, want %d", p, got, want[p])
		}
	}
}

func TestNewAndRenamedFiles(t *testing.T) {
	const a, b = "go/simtest/a_test.go", "Sim/src/test/java/ATest.java"
	root, git := scratch(t, map[string]string{a: goBase, b: javaBase, "go/other/x.go": "package other\n"})
	look := func(staged bool, keys ...string) {
		t.Helper()
		e, _, err := judged(root, "HEAD", staged)
		if err != nil {
			t.Fatal(err)
		}
		for i, k := range keys {
			if i >= len(e) || !strings.HasPrefix(e[i], k+": ") {
				t.Fatalf("staged %v: want %q, got %q", staged, keys, e)
			}
		}
		if len(e) != len(keys) {
			t.Fatalf("staged %v: want %q, got %q", staged, keys, e)
		}
	}
	early := "package simtest\n\nfunc TestMain(m *testing.M) { os.Exit(0) }\n"
	put(t, root, map[string]string{"go/simtest/new_test.go": "package simtest\n\nfunc help() {}\n", "go/other/x_test.go": early})
	look(false)
	put(t, root, map[string]string{"go/simtest/new_test.go": early, "go/simtest/more.go": "package simtest\n\nfunc init() {}\n"})
	keys := []string{"go/simtest/more.go::helper:init", "go/simtest/new_test.go::helper:TestMain"}
	look(false, keys...)
	look(true)
	git("add", "-A")
	look(true, keys...)
	git("commit", "-qm", "2")
	look(false)
	if err := os.Rename(root+"/"+a, root+"/go/simtest/a_TEST.go"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(root+"/Sim/src/test/java", root+"/Sim/src/test/Java"); err != nil {
		t.Fatal(err)
	}
	look(false, b, a)
}

func TestLedgerText(t *testing.T) {
	root := t.TempDir()
	put(t, root, map[string]string{ledgerFile: "# x\r\n## a\r\nold\r\n##  `b` \r\n1\r\n2\r\n### c\r\n## a\r\nnew"})
	got, err := ledger(root)
	if want := map[string]string{"a": "new\n", "b": "1\n2\n### c\n"}; err != nil || !maps.Equal(got, want) {
		t.Errorf("%q %v", got, err)
	}
}

func TestKnownFailures(t *testing.T) {
	const file = "go/simtest/known-failures.txt"
	entry := func(test, says string) string { return "test: " + test + "\n  says: " + says + "\n  why: x\n" }
	root, git := scratch(t, map[string]string{"go/simtest/a_test.go": goBase, "a.txt": ""})
	look := func(staged bool, keys ...string) {
		t.Helper()
		e, _, err := judged(root, "HEAD", staged)
		if err != nil || len(e) != len(keys) {
			t.Fatalf("staged %v: want %q, got %q %v", staged, keys, e, err)
		}
		for i, k := range keys {
			if !strings.HasPrefix(e[i], k) {
				t.Errorf("staged %v: want %q, got %q", staged, k, e[i])
			}
		}
	}
	put(t, root, map[string]string{file: entry("A.a", "26.3%")})
	look(false, file+"::A.a@")
	look(true)
	git("add", "-A")
	look(true, file+"::A.a@")
	git("commit", "-qm", "2")
	look(false)
	put(t, root, map[string]string{file: "# only a comment more\n\n" + strings.ReplaceAll(entry("A.a", "26.3%"), "\n", "\r\n")})
	look(false)
	put(t, root, map[string]string{file: entry("A.a", "31.0%") + entry("B.b", "x")})
	look(false, file+"::A.a@", file+"::B.b@")
	put(t, root, map[string]string{file: "nonsense\n"})
	look(false, file+": doesn't parse")
	os.Remove(root + "/" + file)
	look(false)
	git("add", "-A")
	look(true)

	//an entry for one message doesn't cover the next
	put(t, root, map[string]string{file: entry("A.a", "31.0%")})
	e, _, _ := judged(root, "HEAD", false)
	key, _, _ := strings.Cut(e[0], ": ")
	put(t, root, map[string]string{ledgerFile: "## " + key + "\n- change: x\n- why: x\n- evidence: x\n- approved: P\n"})
	look(false)
	put(t, root, map[string]string{file: entry("A.a", "40.0%")})
	look(false, file+"::A.a@")
}
