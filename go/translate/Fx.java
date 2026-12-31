import com.sun.source.tree.*;
import com.sun.source.util.*;
import java.util.*;
import javax.lang.model.element.*;
import javax.lang.model.type.*;

//what an expression or method reads and writes. Go runs calls left to right but plain reads after them, Java everything left to
//right: where a later operand writes what an earlier one read, the earlier one has to go in a temporary
final class Fx {

    static final class Eff {
        final Set<Object> reads = new HashSet<>(), writes = new HashSet<>();
        final Set<Object> deep = new HashSet<>();   //read inside the calls it makes, which Go keeps in order as long as they stay calls
        boolean wild, io;       //wild: calls code we can't see (callbacks), so any non-final field may change

        void add(Eff o) {
            reads.addAll(o.reads);
            writes.addAll(o.writes);
            deep.addAll(o.deep);
            wild |= o.wild;
            io |= o.io;
        }

        boolean acts() { return wild || io || !writes.isEmpty(); }
    }

    final Model m;
    private final Map<Element, Eff> methods = new HashMap<>();
    private final Map<Element, Set<Element>> calls = new HashMap<>();
    private static final Eff NONE = new Eff();

    Fx(Model m) { this.m = m; }

    void build() {

        for (Map.Entry<Element, Tree> e : m.decl.entrySet()) {
            Tree t = e.getValue();
            if (!(t instanceof MethodTree) && !(t instanceof VariableTree)) continue;
            Eff f = new Eff();
            Set<Element> out = new LinkedHashSet<>();
            new Scan(f, out).scan(t instanceof MethodTree x ? x.getBody() : ((VariableTree) t).getInitializer(), null);
            f.writes.removeIf(w -> w instanceof Element v && Model.isLocal(v));
            Set<Object> all = new HashSet<>(f.reads);
            all.addAll(f.writes);
            raw.put(e.getKey(), all);
            f.deep.addAll(f.reads);
            f.deep.removeIf(r -> r instanceof Element v && (Model.isLocal(v) || Model.isFinal(v)));
            f.reads.clear();
            methods.put(e.getKey(), f);
            calls.put(e.getKey(), out);
        }
        Map<Element, List<Element>> callers = new HashMap<>();
        for (Map.Entry<Element, Set<Element>> e : calls.entrySet()) for (Element c : e.getValue()) callers.computeIfAbsent(c, k -> new ArrayList<>()).add(e.getKey());
        Deque<Element> todo = new ArrayDeque<>(calls.keySet());
        Set<Element> waiting = new HashSet<>(todo);
        while (!todo.isEmpty()) {
            Element e = todo.poll();
            waiting.remove(e);
            Eff f = methods.get(e);
            int n = f.writes.size() + f.deep.size();
            boolean w = f.wild, io = f.io;
            for (Element c : calls.get(e)) if (!c.equals(e)) f.add(of(c));
            if (f.writes.size() + f.deep.size() == n && f.wild == w && f.io == io) continue;
            for (Element c : callers.getOrDefault(e, List.of())) if (waiting.add(c)) todo.add(c);
        }
    }

    private final Map<Element, Set<Object>> raw = new HashMap<>();

    //every field the calls in t reach, final ones too
    Set<Object> reached(Collection<? extends Tree> ts) {

        Set<Element> seen = new LinkedHashSet<>();
        for (Tree t : ts) new Scan(new Eff(), seen).scan(t, null);
        Set<Object> out = new HashSet<>();
        Deque<Element> todo = new ArrayDeque<>(seen);
        while (!todo.isEmpty()) {
            Element e = todo.poll();
            out.addAll(raw.getOrDefault(e, Set.of()));
            for (Element c : calls.getOrDefault(e, Set.of())) if (seen.add(c)) todo.add(c);
        }
        return out;
    }

    Eff of(Element method) {

        Eff f = methods.get(method);
        if (f != null) return f;
        String s = m.isOurs(method) ? m.importedFx.get(key(method)) : null;
        if (s == null) return NONE;
        Eff o = new Eff();
        if (s.contains("w")) o.writes.add("PKG");
        o.wild = s.contains("c");
        o.io = s.contains("i");
        if (s.contains("j")) o.writes.add(JDK);
        if (s.contains("r")) o.deep.add("PKG");
        return o;
    }

    String key(Element e) { return m.bin((TypeElement) e.getEnclosingElement()) + "." + e; }

    String summary(Element e) {
        Eff f = methods.get(e);
        return f == null ? "" : (f.writes.stream().allMatch(JDK::equals) ? "" : "w") + (f.writes.contains(JDK) ? "j" : "") + (f.deep.isEmpty() ? "" : "r") + (f.wild ? "c" : "") + (f.io ? "i" : "");
    }

    Eff of(Tree t) {

        Eff f = new Eff();
        Set<Element> c = new LinkedHashSet<>();
        new Scan(f, c).scan(t, null);
        for (Element x : c) f.add(of(x));
        return f;
    }

    static final String JDK = "JDK";    //some list, map, builder, random...

    //does running b change what a read
    boolean clash(Eff a, Eff b) { return clash(a.reads, b); }

    private boolean clash(Set<Object> reads, Eff b) {

        for (Object r : reads) {
            if (b.writes.contains(r)) return true;
            if (r instanceof Element v && Model.isField(v)) {
                if (Model.isFinal(v)) continue;
                if (b.wild || b.writes.contains("PKG") && !m.own.contains(Model.typeOf(v))) return true;
            }
            else if (r.equals("PKG")) {
                if (b.wild || !b.writes.isEmpty()) return true;
            }
            else if (r instanceof String && (b.wild || b.writes.contains("PKG"))) return true;
        }
        return false;
    }

    //can a run after b instead of before it
    boolean swaps(Eff a, Eff b) {

        if (a.acts() && b.acts()) return false;
        return !clash(a.reads, b) && !clash(a.deep, b) && !clash(b.reads, a) && !clash(b.deep, a);
    }

    static final Set<String> IO = Set.of("java.nio.file.Files", "java.io.File", "java.io.FileInputStream", "java.io.FileReader", "java.io.FileOutputStream", "java.sql.DriverManager", "java.sql.Connection",
            "java.sql.Statement", "java.sql.PreparedStatement");

    private static final Set<String> VALUES = Set.of("java.lang.Math", "java.lang.StrictMath", "java.lang.String", "java.lang.Double", "java.lang.Integer", "java.lang.Long", "java.lang.Float", "java.lang.Boolean", "java.lang.Character",
            "java.lang.Object", "java.lang.Number", "java.lang.Enum", "java.lang.Class", "java.util.Objects", "java.util.Locale", "java.nio.file.Path", "java.nio.file.Paths", "java.nio.charset.Charset", "java.util.Optional",
            "org.apache.commons.math3.util.FastMath");
    static final Set<String> LOOKS = Set.of("get", "getOrDefault", "size", "isEmpty", "contains", "containsKey", "containsValue", "indexOf", "lastIndexOf", "keySet", "values", "entrySet", "getKey", "getValue", "toString", "length",
            "charAt", "equals", "hashCode", "peek", "hasNext", "stream", "getMessage", "getName", "iterator", "toArray", "subList", "unmodifiableList", "firstKey", "lastKey", "getProperty");

    private final class Scan extends TreeScanner<Void, Void> {

        final Eff f;
        final Set<Element> calls;

        Scan(Eff f, Set<Element> calls) {
            this.f = f;
            this.calls = calls;
        }

        String cell(ExpressionTree array) { return "A:" + m.types.erasure(m.type(array)); }

        void write(ExpressionTree t) {

            t = Model.strip(t);
            if (t instanceof ArrayAccessTree a) f.writes.add(cell(a.getExpression()));
            else {
                Element e = m.element(t);
                if (e != null) f.writes.add(e);
            }
        }

        void read(Tree t) {
            Element e = m.element(t);
            if (e instanceof VariableElement x && x.getConstantValue() == null) f.reads.add(e);
        }

        @Override
        public Void visitIdentifier(IdentifierTree t, Void v) {
            read(t);
            return null;
        }

        @Override
        public Void visitMemberSelect(MemberSelectTree t, Void v) {
            read(t);
            return super.visitMemberSelect(t, v);
        }

        @Override
        public Void visitArrayAccess(ArrayAccessTree t, Void v) {
            f.reads.add(cell(t.getExpression()));
            return super.visitArrayAccess(t, v);
        }

        @Override
        public Void visitAssignment(AssignmentTree t, Void v) {
            write(t.getVariable());
            return super.visitAssignment(t, v);
        }

        @Override
        public Void visitCompoundAssignment(CompoundAssignmentTree t, Void v) {
            write(t.getVariable());
            return super.visitCompoundAssignment(t, v);
        }

        @Override
        public Void visitUnary(UnaryTree t, Void v) {
            if (isStep(t)) write(t.getExpression());
            return super.visitUnary(t, v);
        }

        @Override
        public Void visitClass(ClassTree t, Void v) { return null; }

        @Override
        public Void visitNewClass(NewClassTree t, Void v) {

            Element e = m.element(t);
            if (e != null) {
                call(e, t.getArguments());
                Tree c = m.decl.get(e.getEnclosingElement());
                if (c instanceof ClassTree x) for (Tree y : x.getMembers()) {
                    if (y instanceof VariableTree z && z.getInitializer() != null && !z.getModifiers().getFlags().contains(Modifier.STATIC) && m.element(y) != null) calls.add(m.element(y));
                }
            }
            hand(t.getArguments());
            return null;
        }

        //the local a chain of appends starts from, when it was made right there
        private Element builder(Tree t) {

            while (true) {
                if (t instanceof ParenthesizedTree p) t = p.getExpression();
                else if (t instanceof MethodInvocationTree i) t = i.getMethodSelect();
                else if (t instanceof MemberSelectTree s) t = s.getExpression();
                else break;
            }
            Element e = t instanceof IdentifierTree ? m.element(t) : null;
            if (e == null || e.getKind() != ElementKind.LOCAL_VARIABLE) return null;
            List<Tree> a = m.nulls.assigned.get(e);
            return a != null && a.size() == 1 && a.get(0) instanceof NewClassTree ? e : null;
        }

        private Tree on;

        void call(Element e, List<? extends ExpressionTree> args) {

            TypeElement c = Model.typeOf(e);
            String q = c.getQualifiedName().toString(), n = e.getSimpleName().toString();
            if (m.isOurs(e)) {
                calls.add(e);
                if (c.getKind() == ElementKind.INTERFACE || m.family.virtual(e) || e.getKind() == ElementKind.CONSTRUCTOR && m.family.has(c)) f.wild = true;
                return;
            }
            if (IO.contains(q)) f.io = true;
            else if (Set.of("java.util.Arrays", "java.util.Collections", "java.util.stream.Collectors").contains(q)) {
                if (Set.of("sort", "fill", "reverse", "shuffle", "addAll", "swap", "setAll", "rotate").contains(n)) f.writes.add(JDK);
            }
            else if (!VALUES.contains(q) && e.getKind() == ElementKind.METHOD) {
                Element own = q.endsWith("StringBuilder") ? builder(on) : null;
                (LOOKS.contains(n) ? f.deep : f.writes).add(own == null ? JDK : own);
            }
            if (c.getKind() == ElementKind.INTERFACE && m.functional(c)) f.wild = true;
            boolean fills = q.equals("java.util.Arrays") && (n.equals("fill") || n.equals("sort")) || q.equals("java.lang.System") && n.equals("arraycopy") || n.equals("read");
            if (fills) for (ExpressionTree a : args) if (m.type(a) instanceof ArrayType) f.writes.add(cell(a));
        }

        //making a function does nothing, handing it to a call may run it
        private boolean handed;

        private void hand(List<? extends ExpressionTree> args) {
            for (ExpressionTree a : args) {
                boolean was = handed;
                handed = true;
                scan(a, null);
                handed = was;
            }
        }

        @Override
        public Void visitLambdaExpression(LambdaExpressionTree t, Void v) {
            if (!handed) return null;
            return super.visitLambdaExpression(t, v);
        }

        @Override
        public Void visitMethodInvocation(MethodInvocationTree t, Void v) {
            Element e = m.element(t.getMethodSelect());
            on = t.getMethodSelect();
            if (e != null) call(e, t.getArguments());
            on = null;
            scan(t.getMethodSelect(), v);
            hand(t.getArguments());
            return null;
        }

        @Override
        public Void visitMemberReference(MemberReferenceTree t, Void v) {
            if (!handed) return super.visitMemberReference(t, v);
            Element e = m.element(t);
            if (e != null) call(e, Collections.emptyList());
            return super.visitMemberReference(t, v);
        }
    }

    static boolean isStep(Tree t) {
        return switch (t.getKind()) {
            case PREFIX_INCREMENT, PREFIX_DECREMENT, POSTFIX_INCREMENT, POSTFIX_DECREMENT -> true;
            default -> false;
        };
    }
}
