import com.sun.source.tree.*;
import java.util.*;
import javax.lang.model.element.*;
import javax.lang.model.type.*;

//JUnit classes: one Go test function per @Test method, run through jrt.RunTest
final class Tests {

    static AnnotationMirror annotation(Element e, String name) {
        for (AnnotationMirror a : e.getAnnotationMirrors()) if (((TypeElement) a.getAnnotationType().asElement()).getQualifiedName().contentEquals(name)) return a;
        return null;
    }

    static boolean has(ClassTree t, Model m) {
        for (Tree x : t.getMembers()) if (x instanceof MethodTree && annotation(m.element(x), "org.junit.Test") != null) return true;
        return false;
    }

    static void emit(Unit u, ClassTree t, TypeElement c, StringBuilder top) {

        Model m = u.m;
        if (!has(t, m)) return;
        String n = m.typeName(c), simple = c.getSimpleName().toString();
        StringBuilder b = new StringBuilder(), tests = new StringBuilder();
        //JUnit's own order (MethodSorters.DEFAULT): some tests leave a constant changed behind
        TreeMap<String, String> rows = new TreeMap<>(Comparator.comparingInt(String::hashCode).thenComparing(Comparator.naturalOrder()));
        String ctor = "New" + n;
        for (Tree x : t.getMembers()) {
            Element e = m.element(x);
            if (e == null) continue;
            if (annotation(e, "org.junit.Ignore") != null || annotation(e, "org.junit.ClassRule") != null) throw new Model.Unsupported(x, "@Ignore / @ClassRule");
            if (annotation(e, "org.junit.BeforeClass") != null) b.append("\t\tr.BeforeClass(").append(Ex.quote(simple)).append(", ").append(m.member(e)).append(")\n");
            if (annotation(e, "org.junit.AfterClass") != null) b.append("\t\tr.AfterClass(").append(Ex.quote(simple)).append(", ").append(m.member(e)).append(")\n");
            if (annotation(e, "org.junit.Rule") != null) b.append("\t\tr.Rule(c.").append(m.member(e)).append(")\n");
            if (annotation(e, "org.junit.Before") != null) b.append("\t\tr.Before(c.").append(m.member(e)).append(")\n");
            if (annotation(e, "org.junit.After") != null) b.append("\t\tr.After(c.").append(m.member(e)).append(")\n");
            AnnotationMirror a = annotation(e, "org.junit.Test");
            if (a == null) continue;
            for (Map.Entry<? extends ExecutableElement, ? extends AnnotationValue> v : a.getElementValues().entrySet()) {
                if (!v.getKey().getSimpleName().contentEquals("expected")) throw new Model.Unsupported(x, "@Test(" + v.getKey().getSimpleName() + ")");
            }
            String run = "(*" + n + ")." + m.member(e);
            for (AnnotationValue v : a.getElementValues().values()) {
                u.helper("expectThrown");
                run = "func(c *" + n + ") { expectThrown(" + u.exceptionClass(Model.el((TypeMirror) v.getValue())) + ", c." + m.member(e) + ") }";
            }
            rows.put(e.getSimpleName().toString(), "\nfunc Test" + simple + "_" + e.getSimpleName() + "(t *testing.T) { run" + n + "(t, " + Ex.quote(e.getSimpleName().toString()) + ", " + run + ") }\n");
        }
        rows.values().forEach(tests::append);
        top.append("\nfunc run").append(n).append("(t *testing.T, name string, test func(*").append(n).append(")) {\n\tt.Helper()\n\tjrt.RunTest(t, ").append(Ex.quote(simple + ".")).append("+name, func(r *jrt.TestRun) {\n\t\tc := ").append(ctor).append("()\n")
                .append(b).append("\t\tr.Test(func() { test(c) })\n\t})\n}\n").append(tests);
    }
}
