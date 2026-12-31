package swarm

import (
	"go/ast"
	"go/parser"
	gotoken "go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func keysOf(src, lang string) string {
	var ks []string
	scan([]byte(src), lang).walk(func(m *member) { ks = append(ks, m.kind+" "+m.key) })
	return strings.Join(ks, "\n")
}

func TestJavaMembers(t *testing.T) {
	same(t, keysOf(`package a.b;
import java.util.*;
import static java.lang.Math.max; // m

/** { doc */
@Config
public class A<T extends Comparable<T>> extends B implements C {
    public static double K = 1, L = 2; // }
    private final Map<String, List<Double>> map = new HashMap<String, List<Double>>() {{ put("}", null); }};
    static { K = '"'; }
    @Override public <X> void run(final Map<String, X> a, double[]... b) throws E { if (a) { } }
    A() { this(1); }
    abstract int f(int x);
    int[] arr = {1, 2};
    Runnable r = () -> { go(); };
    enum Mode { ON("{") { void z() {} }, OFF; int v; Mode() {} }
    interface I { void go(); default int k() { return 1; } }
    @interface An { int v() default 3; }
}
class Z {}
`, java), `imports imports
type A
field A.K,L
field A.map
init A.init
method A.run(Map,double[]...)
method A.A()
method A.f(int)
field A.arr
field A.r
type A.Mode
field A.Mode.constants
field A.Mode.v
method A.Mode.Mode()
type A.I
method A.I.go()
method A.I.k()
type A.An
method A.An.v()
type Z`)
}

func TestKotlinMembers(t *testing.T) {
	same(t, keysOf(`package a
import b.c
import d.*

@Config
data class A(val x: Int = 3, private val y: () -> Unit) : B(), C {
    val s = "a ${if (x > 1) "}" else "{"} b"
    lateinit var q: List<Int>
    var g: Int = 0
        get() = field + 1
        set(v) { field = v }
    init { println("}") }
    constructor(z: String) : this(1, {})
    override fun go(a: Int, b: Map<String, Int> = mapOf()): Int = a +
        1
    companion object { const val K = 1 }
}
fun Double.near(o: Double) = this - o < 1
fun Int.near(o: Double) = true
val String.half: Int get() = length / 2
fun <T> List<T>.pick(): T? { return null }
enum class E { A, B; fun z() {} }
`, kotlin), `imports imports
type A
field A.s
field A.q
field A.g
init A.init
method A.constructor(String)
method A.go(Int,Map<String,Int>)
type A.companion
field A.companion.K
method near(this Double,Double)
method near(this Int,Double)
field half(this String)
method pick(this List)
type E
field E.constants
method E.z()`)
}

func TestPythonAndMarkdownMembers(t *testing.T) {
	same(t, keysOf(`"""doc
def no(): pass
"""
import os, sys
from a import (b,
    c)

X, Y = 1, 2
@dec(1)
def f(a, b={"x": 1}):
    """def g(): x"""
    return a
    # still f

class K(Base):
    z = 3
    @property
    def p(self): return 1
    @p.setter
    def p(self, v):
        self.v = v
if __name__ == "__main__":
    f(1)
`, python), `imports imports
field X,Y
method f
type K
field K.z
method K.p
method K.p#2
code code`)
	same(t, keysOf("hi\n# A\ntext\n## B\n```\n# not\n```\n## C\n# D\n", markdown), `code intro
section A
code A.intro
section A.B
section A.C
section D`)
}

func repoFiles(t *testing.T) []string {
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for !fileThere(filepath.Join(d, "settings.gradle")) {
		if up := filepath.Dir(d); up != d {
			d = up
		} else {
			t.Fatal("not in the repo")
		}
	}
	var out []string
	for _, top := range []string{"TeamCode/src", "Sim/src", "tools", "go", "docs"} {
		filepath.WalkDir(filepath.Join(d, top), func(p string, e fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if e.IsDir() && neverCopy[e.Name()] {
				return filepath.SkipDir
			}
			if !e.IsDir() && langOf(p) != plain {
				out = append(out, p)
			}
			return nil
		})
	}
	return out
}

// every real file: the members cover all of its code, in order, without overlap; keys are unique; Go's agree with Go's own parser
func TestMembersOfTheWholeRepo(t *testing.T) {
	n, methods := 0, 0
	for _, p := range repoFiles(t) {
		b, there, err := readFile(p)
		if err != nil || !there {
			continue
		}
		n++
		s := scan(b, langOf(p))
		var check func(ms []*member, from, to int)
		check = func(ms []*member, from, to int) {
			at := from
			for _, m := range ms {
				if m.start < at || m.end <= m.start || m.end > to || m.decl < m.start || m.decl >= m.end {
					t.Errorf("%s: %s is %d-%d (decl %d) after %d inside %d-%d", p, m.key, m.start, m.end, m.decl, at, from, to)
					return
				}
				if gap := s.mask[at:m.start]; !blankLine(gap) {
					t.Errorf("%s: nobody has %q before %s", p, strings.TrimSpace(string(gap)), m.key)
				}
				at = m.end
				if m.kind == "method" {
					methods++
				}
				if len(m.kids) > 0 && s.lang != markdown {
					check(m.kids, m.body, m.bodyTo)
				}
			}
			if gap := s.mask[at:to]; !blankLine(gap) {
				t.Errorf("%s: nobody has %q at the end", p, strings.TrimSpace(string(gap)))
			}
		}
		check(s.members, 0, len(b))
		all := 0
		s.walk(func(*member) { all++ })
		if all != len(s.byKey()) {
			t.Errorf("%s: two members share a key", p)
		}
		if s.lang == golang {
			goAgrees(t, p, b, s)
		}
	}
	if n < 300 || methods < 3000 {
		t.Fatalf("only %d files, %d methods", n, methods)
	}
	t.Logf("%d files, %d methods", n, methods)
}

func goAgrees(t *testing.T, p string, b []byte, s *scanned) {
	fset := gotoken.NewFileSet()
	f, err := parser.ParseFile(fset, "", b, parser.SkipObjectResolution|parser.ParseComments)
	if err != nil {
		return // someone is in the middle of writing it
	}
	var want, got []string
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok {
			n := fd.Name.Name
			if fd.Recv != nil {
				x := fd.Recv.List[0].Type
				if st, ok := x.(*ast.StarExpr); ok {
					x = st.X
				}
				switch g := x.(type) {
				case *ast.IndexExpr:
					x = g.X
				case *ast.IndexListExpr:
					x = g.X
				}
				n = x.(*ast.Ident).Name + "." + n
			}
			want = append(want, n+" "+string(b[fset.Position(fd.Pos()).Offset:fset.Position(fd.End()).Offset]))
		}
	}
	for _, m := range s.members {
		if m.kind == "method" {
			got = append(got, m.name+" "+strings.TrimRight(string(b[m.decl:m.end]), " \t\r\n"))
		}
	}
	sort.Strings(want)
	sort.Strings(got)
	if len(want) != len(got) {
		t.Errorf("%s: %d functions, Go says %d", p, len(got), len(want))
		return
	}
	for i := range want {
		if !strings.HasPrefix(got[i], want[i]) {
			t.Errorf("%s: got\n%s\nGo says\n%s", p, got[i], want[i])
			return
		}
	}
}
