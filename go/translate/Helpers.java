import com.sun.source.tree.*;
import com.sun.source.util.TreeScanner;
import java.util.*;
import javax.lang.model.element.*;
import javax.lang.model.type.*;

//the small Go functions the output needs, and robot.Vars
final class Helpers {

    private static final Map<String, String> TEXT = new TreeMap<>(Map.ofEntries(
            Map.entry("either", """
                    // c ? a : b, for sides that may both run
                    func either[T any](c bool, a, b T) T {
                    	if c {
                    		return a
                    	}
                    	return b
                    }
                    """),
            Map.entry("hidden", """
                    // a constant the compiler doesn't look at
                    func hidden[T any](x T) T { return x }
                    """),
            Map.entry("both", """
                    // a & b, both sides run
                    func both(a, b bool) bool { return a && b }
                    """),
            Map.entry("eitherOne", """
                    // a | b
                    func eitherOne(a, b bool) bool { return a || b }
                    """),
            Map.entry("orNil", """
                    // a nil pointer as an interface that == nil
                    func orNil[I, P any](p *P) (i I) {
                    	if p != nil {
                    		i = any(p).(I)
                    	}
                    	return i
                    }
                    """),
            Map.entry("cast", """
                    // (T) x, null stays null
                    func cast[T any](x any) (t T) {
                    	if x != nil {
                    		t = x.(T)
                    	}
                    	return t
                    }
                    """),
            Map.entry("nullOf", """
                    // null as a T
                    func nullOf[T any]() (t T) {
                    	if s, ok := any(&t).(*string); ok {
                    		*s = jrt.NullString
                    	}
                    	return t
                    }
                    """),
            Map.entry("nulls", """
                    // new String[n]
                    func nulls(n int32) []string {
                    	a := make([]string, n)
                    	for i := range a {
                    		a[i] = jrt.NullString
                    	}
                    	return a
                    }
                    """),
            Map.entry("array2", """
                    // new T[n][k], in one block
                    func array2[T any](n, k int32) [][]T {
                    	a, all := make([][]T, n), make([]T, int(n)*int(k))
                    	for i := range a {
                    		a[i] = all[i*int(k) : (i+1)*int(k) : (i+1)*int(k)]
                    	}
                    	return a
                    }
                    """),
            Map.entry("array3", """
                    // new T[n][k][j]
                    func array3[T any](n, k, j int32) [][][]T {
                    	a := make([][][]T, n)
                    	for i := range a {
                    		a[i] = make([][]T, k)
                    		for h := range a[i] {
                    			a[i][h] = make([]T, j)
                    		}
                    	}
                    	return a
                    }
                    """),
            Map.entry("clone", """
                    // Object.clone
                    func clone[T any](p *T) *T {
                    	c := *p
                    	return &c
                    }
                    """),
            Map.entry("expectThrown", """
                    // @Test(expected = c)
                    func expectThrown(c *jrt.ThrowableClass, f func()) {
                    	e := jrt.Try(f)
                    	if e == nil {
                    		panic(jrt.NewAssertionError("Expected exception: " + c.Name))
                    	}
                    	if !e.Is(c) {
                    		panic(e)
                    	}
                    }
                    """),
            Map.entry("toObjects", """
                    // a T[] as an Object[], a copy
                    func toObjects[T any](a []T) []any {
                    	if a == nil {
                    		return nil
                    	}
                    	o := make([]any, len(a))
                    	for i, x := range a {
                    		o[i] = jrt.Obj(x)
                    	}
                    	return o
                    }
                    """),
            Map.entry("fmax", """
                    // Math.max, faster than Go's own on float64
                    func fmax(a, b float64) float64 { return jrt.Math_max_double_double(a, b) }
                    """),
            Map.entry("fmin", """
                    // Math.min
                    func fmin(a, b float64) float64 { return jrt.Math_min_double_double(a, b) }
                    """),
            Map.entry("nulls2", """
                    // new String[n][k]
                    func nulls2(n, k int32) [][]string {
                    	a := make([][]string, n)
                    	for i := range a {
                    		a[i] = nulls(k)
                    	}
                    	return a
                    }
                    """)));

    static String text(Set<String> used) {
        StringBuilder b = new StringBuilder();
        for (String n : used) b.append(TEXT.get(n)).append('\n');
        return b.toString();
    }

    //every public static non-final number, boolean and String of the Constants
    static String vars(Model m) {

        TreeMap<String, String> rows = new TreeMap<>();
        for (TypeElement c : m.own) {
            if (!m.elements.getPackageOf(c).getSimpleName().contentEquals("Constants") || c.getNestingKind() != NestingKind.TOP_LEVEL) continue;
            for (Element e : c.getEnclosedElements()) {
                if (e.getKind() != ElementKind.FIELD || !Model.isStatic(e) || Model.isFinal(e) || !e.getModifiers().contains(Modifier.PUBLIC)) continue;
                TypeMirror t = e.asType();
                if (!Model.isPrim(t) && !Model.isString(t)) continue;
                rows.put(c.getSimpleName() + "." + e.getSimpleName(), "&" + m.member(e));
            }
        }
        StringBuilder b = new StringBuilder("""
                // one tunable constant: Get gives its value, Set takes a value of the same type
                type Var struct {
                	Get func() any
                	Set func(any) error
                }

                func variable[T any](p *T) Var {
                	return Var{func() any { return *p }, func(v any) error {
                		x, ok := v.(T)
                		if !ok {
                			return fmt.Errorf("%T for a %T", v, *p)
                		}
                		*p = x
                		return nil
                	}}
                }

                // every public static non-final number, boolean and String of the Constants
                var Vars = func() map[string]Var {
                	m := make(map[string]Var, len(tunable))
                	for _, v := range tunable {
                		switch p := v.at.(type) {
                		case *float64:
                			m[v.name] = variable(p)
                		case *int32:
                			m[v.name] = variable(p)
                		case *bool:
                			m[v.name] = variable(p)
                		case *string:
                			m[v.name] = variable(p)
                		case *int64:
                			m[v.name] = variable(p)
                		case *float32:
                			m[v.name] = variable(p)
                		case *int16:
                			m[v.name] = variable(p)
                		case *uint16:
                			m[v.name] = variable(p)
                		case *byte:
                			m[v.name] = variable(p)
                		}
                	}
                	return m
                }()

                // plain data: as a map literal it was the longest function of the package to compile
                var tunable = []struct {
                	name string
                	at   any
                }{
                """);
        rows.forEach((k, v) -> b.append("\t{").append(Ex.quote(k)).append(", ").append(v).append("},\n"));
        b.append("}\n\n// static state the robot's methods change: two of its objects running at once would share it\nvar Shared = []string{");
        String gap = "";
        for (String s : shared(m)) {
            b.append(gap).append(Ex.quote(s));
            gap = ", ";
        }
        return b.append("}\n").toString();
    }

    //statics that some method sets, writes into or hands on where that could happen
    static TreeSet<String> shared(Model m) {

        TreeSet<String> out = new TreeSet<>();
        for (Map.Entry<Element, Tree> d : m.decl.entrySet()) if (d.getValue() instanceof MethodTree t && t.getBody() != null) new TreeScanner<Void, Void>() {

            //the static a chain like S.a[i].b starts from
            Element from(Tree t) {
                while (true) {
                    if (t instanceof ParenthesizedTree p) t = p.getExpression();
                    else if (t instanceof ArrayAccessTree a) t = a.getExpression();
                    else if (t instanceof MemberSelectTree s && Model.isField(m.element(s)) && !Model.isStatic(m.element(s))) t = s.getExpression();
                    else break;
                }
                Element e = t instanceof IdentifierTree || t instanceof MemberSelectTree ? m.element(t) : null;
                return Model.isField(e) && e.getKind() != ElementKind.ENUM_CONSTANT && Model.isStatic(e) && m.own.contains(Model.typeOf(e)) ? e : null;
            }

            void put(Tree t) {
                Element e = from(t);
                if (e != null) out.add(m.typeName(Model.typeOf(e)) + "." + e.getSimpleName());
            }

            //an array that gets another name can be written through it
            void hand(Tree t) {
                if (t instanceof ExpressionTree x && m.type(x) instanceof ArrayType) put(x);
            }

            @Override
            public Void visitAssignment(AssignmentTree t, Void v) {
                put(t.getVariable());
                hand(t.getExpression());
                return super.visitAssignment(t, v);
            }

            @Override
            public Void visitCompoundAssignment(CompoundAssignmentTree t, Void v) {
                put(t.getVariable());
                return super.visitCompoundAssignment(t, v);
            }

            @Override
            public Void visitUnary(UnaryTree t, Void v) {
                if (Fx.isStep(t)) put(t.getExpression());
                return super.visitUnary(t, v);
            }

            @Override
            public Void visitVariable(VariableTree t, Void v) {
                if (t.getInitializer() != null) hand(t.getInitializer());
                return super.visitVariable(t, v);
            }

            @Override
            public Void visitReturn(ReturnTree t, Void v) {
                if (t.getExpression() != null) hand(t.getExpression());
                return super.visitReturn(t, v);
            }

            @Override
            public Void visitNewClass(NewClassTree t, Void v) {
                for (ExpressionTree a : t.getArguments()) hand(a);
                return super.visitNewClass(t, v);
            }

            @Override
            public Void visitMethodInvocation(MethodInvocationTree t, Void v) {
                Element e = m.element(t.getMethodSelect());
                boolean looks = e != null && !m.isOurs(e) && Fx.LOOKS.contains(e.getSimpleName().toString());
                if (!looks) for (ExpressionTree a : t.getArguments()) hand(a);
                if (e != null && !Model.isStatic(e) && t.getMethodSelect() instanceof MemberSelectTree s && !Model.isString(m.type(s.getExpression())) && !m.isFunc(m.type(s.getExpression())) && (m.isOurs(e) ? m.fx.of(e).acts() : m.fx.of(t).acts())) put(s.getExpression());
                return super.visitMethodInvocation(t, v);
            }
        }.scan(t.getBody(), null);
        return out;
    }
}
