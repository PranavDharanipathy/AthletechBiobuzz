import com.sun.source.tree.*;
import com.sun.source.util.*;
import java.util.*;
import java.util.function.Supplier;
import javax.lang.model.element.*;
import javax.lang.model.type.*;

//one Java file -> one Go file: types, fields, constructors, methods, and the comments when the Go is for people
final class Unit {

    final Model m;
    final CompilationUnitTree cu;
    final Set<String> helpers;
    final List<String> warnings;
    private final String src;
    private final SourcePositions pos;
    private final StringBuilder top = new StringBuilder();
    private final Map<TypeElement, Map<Element, String>> captures = new HashMap<>();
    private final List<Runnable> later = new ArrayList<>();
    private final Map<String, String> literals = new LinkedHashMap<>();
    final String file;

    Unit(Model m, CompilationUnitTree cu, String src, String file, Set<String> helpers, List<String> warnings) {

        this.m = m;
        this.cu = cu;
        this.src = src;
        this.file = file;
        this.helpers = helpers;
        this.warnings = warnings;
        pos = m.trees.getSourcePositions();
        if (!m.strict) comments();
    }

    String text(Tree t) { return src.substring((int) start(t), (int) end(t)); }
    long start(Tree t) { return pos.getStartPosition(cu, t); }
    long end(Tree t) { return pos.getEndPosition(cu, t); }
    long line(Tree t) { return start(t) < 0 ? 0 : cu.getLineMap().getLineNumber(start(t)); }
    long endLine(Tree t) { return end(t) < 0 ? 0 : cu.getLineMap().getLineNumber(end(t)); }
    void helper(String n) { helpers.add(n); }
    void warn(String s) { warnings.add(file + ": " + s); }

    String ref(TypeElement c) { return m.ref(c); }

    String exceptionClass(TypeElement e) { return m.isOurs(e) ? ref(e) + m.typeName(e) + "_class" : "jrt." + e.getSimpleName() + "_class"; }

    //---- comments

    private record Note(int from, int to, String text) {}

    private final List<Note> notes = new ArrayList<>();
    private final Set<Note> done = new HashSet<>();

    private void comments() {

        for (int i = 0; i < src.length(); i++) {
            char c = src.charAt(i);
            if (c == '"' || c == '\'') {
                for (i++; src.charAt(i) != c; i++) if (src.charAt(i) == '\\') i++;
            }
            else if (src.startsWith("//", i)) {
                int e = src.indexOf('\n', i);
                if (e < 0) e = src.length();
                notes.add(new Note(i, e, src.substring(i, e).trim()));
                i = e;
            }
            else if (src.startsWith("/*", i)) {
                int e = src.indexOf("*/", i) + 2;
                notes.add(new Note(i, e, src.substring(i, e)));
                i = e - 1;
            }
        }
    }

    private static List<String> lines(Note n) {

        List<String> out = new ArrayList<>();
        if (n.text.startsWith("//")) {
            String s = n.text.substring(2).trim();
            out.add(s.isEmpty() ? "//" : "// " + s);
            return out;
        }
        for (String l : n.text.replaceFirst("^/\\*+", "").replaceFirst("\\*+/$", "").split("\n")) {
            l = l.trim().replaceFirst("^\\*+ ?", "").trim();
            if (!l.isEmpty()) out.add("// " + l);
        }
        return out;
    }

    //comments and the empty line that come before a tree
    private String lead(long at, String tabs, boolean first) {

        if (at < 0 || m.strict) return "";
        int p = (int) at;
        List<Note> got = new ArrayList<>();
        for (int k = notes.size() - 1; k >= 0; k--) {
            Note n = notes.get(k);
            if (n.from >= p) continue;
            if (!src.substring(n.to, p).isBlank() || done.contains(n)) break;
            got.add(0, n);
            p = n.from;
        }
        StringBuilder b = new StringBuilder();
        int gap = 0;
        for (int k = p - 1; k >= 0 && Character.isWhitespace(src.charAt(k)); k--) if (src.charAt(k) == '\n') gap++;
        if (gap > 1 && !first) b.append('\n');
        for (Note n : got) {
            done.add(n);
            for (String l : lines(n)) b.append(tabs).append(l).append('\n');
        }
        return b.toString();
    }

    private boolean commented(Tree t) {
        for (Note n : notes) if (n.from < start(t) && !done.contains(n) && n.to <= start(t) && src.substring(n.to, (int) start(t)).isBlank()) return true;
        return false;
    }

    private String trail(long at) {

        if (at < 0 || m.strict) return "";
        for (Note n : notes) {
            if (n.from < at || done.contains(n)) continue;
            String gap = src.substring((int) at, n.from);
            if (!gap.matches("[ \\t;,)}]*") || n.text.contains("\n")) return "";
            done.add(n);
            return " " + String.join(" ", lines(n));
        }
        return "";
    }

    void before(Fn f, Tree t, boolean first) { if (!m.strict) f.out.append(lead(start(t), f.tabs(), first)); }

    void after(Fn f, Tree t) {

        if (m.strict) return;
        String s = trail(end(t));
        if (s.isEmpty() || f.out.isEmpty()) return;
        f.out.setLength(f.out.length() - 1);
        f.out.append(s).append('\n');
    }

    //comments left at the end of a block
    void rest(Fn f, Tree block, List<? extends Tree> l) {

        if (m.strict) return;
        long from = l.isEmpty() ? start(block) : end(l.get(l.size() - 1)), to = end(block);
        for (Note n : notes) {
            if (n.from < from || n.to > to || done.contains(n)) continue;
            done.add(n);
            for (String s : lines(n)) f.line(s);
        }
    }

    //---- the file

    String make() {

        for (Tree t : cu.getTypeDecls()) if (t instanceof ClassTree c) type(c);
        for (int i = 0; i < later.size(); i++) later.get(i).run();
        for (String s : literals.values()) top.append(s).append('\n');
        return top.toString();
    }

    private void put(String s) { top.append(s); }

    private void gap() { if (!top.isEmpty() && !top.toString().endsWith("\n\n")) top.append('\n'); }

    //every complaint names a line: the closest member if nobody said which expression
    private void at(Tree t, Runnable r) {

        try {
            r.run();
        }
        catch (Model.Unsupported e) {
            if (e.at == null) e.at = t;
            throw e;
        }
    }

    private void type(ClassTree t) { at(t, () -> type0(t)); }

    private void type0(ClassTree t) {

        TypeElement c = (TypeElement) m.element(t);
        if (t.getKind() == Tree.Kind.ANNOTATION_TYPE) return;
        gap();
        put(lead(start(t), "", true));
        switch (t.getKind()) {
            case INTERFACE: facade(t, c); break;
            case ENUM: constants(t, c); break;
            default: struct(t, c);
        }
    }

    private String generics(TypeElement c, boolean decl) {

        if (c.getTypeParameters().isEmpty()) return "";
        List<String> n = new ArrayList<>();
        for (TypeParameterElement p : c.getTypeParameters()) n.add(p.getSimpleName().toString());
        return "[" + String.join(", ", n) + (decl ? " any" : "") + "]";
    }

    private void facade(ClassTree t, TypeElement c) {

        if (m.functional(c)) {
            ExecutableElement e = m.method(c);
            for (Tree x : t.getMembers()) if (x instanceof MethodTree y && m.element(y).equals(e)) put(lead(start(y), "", true));
            put("type " + m.typeName(c) + generics(c, true) + " = func(" + signature(e) + ")" + result(e.getReturnType()) + "\n");
            members(t, c, null);
            return;
        }
        put("type " + m.typeName(c) + generics(c, true) + " interface {\n");
        for (TypeMirror s : c.getInterfaces()) if (m.isOurs(Model.el(s))) put("\t" + m.goType(s) + "\n");
        for (Tree x : t.getMembers()) {
            if (!(x instanceof MethodTree y)) continue;
            ExecutableElement e = (ExecutableElement) m.element(y);
            if (Model.isStatic(e)) continue;
            if (!m.topmost(e).equals(e)) continue;
            put(lead(start(x), "\t", false));
            put("\t" + m.member(e) + "(" + signature(e) + ")" + result(e.getReturnType()) + "\n");
        }
        put("}\n");
        ExecutableElement one = m.single(c);
        if (one != null) {
            String n = m.typeName(c) + "_func", r = result(one.getReturnType());
            put("\n// a lambda as " + m.typeName(c) + "\ntype " + n + " struct {\n\tDo_ func(" + signature(one) + ")" + r + "\n}\n\nfunc (f *" + n + ") " + m.member(one) + "(" + signature(one) + ")" + r + " { " + (r.isEmpty() ? "" : "return ") + "f.Do_(" + given(one) + ") }\n");
            forward(c, c, n, "f");
        }
        members(t, c, receiver(t, c));
    }

    //the parameters handed on
    private String given(ExecutableElement e) {
        List<String> n = new ArrayList<>();
        for (VariableElement p : e.getParameters()) n.add(Exprs.clean(p.getSimpleName().toString()));
        return String.join(", ", n) + (e.isVarArgs() ? "..." : "");
    }

    //default methods c doesn't write itself, for the Go type n
    private void forward(TypeElement c, TypeElement of, String n, String self) {

        for (TypeMirror i : c.getInterfaces()) {
            String q = Model.qn(i), t = "*" + n + generics(c, false);
            boolean own = false;
            for (Element e : c.getEnclosedElements()) own |= e.getKind() == ElementKind.METHOD && e.getSimpleName().contentEquals("remove");
            if (q.equals("java.util.Iterator") && !own) put("\nfunc (" + self + " " + t + ") Remove() { panic(jrt.NewUnsupportedOperationException_String(\"remove\")) }\n");
            if (!q.equals("java.lang.Iterable")) continue;
            String g = m.args((DeclaredType) i, 1);
            put("\nfunc (" + self + " " + t + ") All() iter.Seq" + g + " {\n\treturn func(yield func(" + g.substring(1, g.length() - 1) + ") bool) {\n\t\tfor it := " + self + ".Iterator(); it.HasNext(); {\n\t\t\tif !yield(it.Next()) {\n\t\t\t\treturn\n\t\t\t}\n\t\t}\n\t}\n}\n");
        }

        if (!m.family.has(c)) for (ExecutableElement x : javax.lang.model.util.ElementFilter.methodsIn(m.elements.getAllMembers(of))) {
            TypeElement i = Model.typeOf(x);
            if (!x.isDefault() || !m.isOurs(i) || !x.equals(m.implementationOf(c, x))) continue;
            String r = result(x.getReturnType()), more = given(x);
            put("\nfunc (" + self + " *" + n + ") " + m.member(x) + "(" + signature(x) + ")" + r + " { " + (r.isEmpty() ? "" : "return ") + ref(i) + m.typeName(i) + "_" + m.member(x) + "(" + self + (more.isEmpty() ? "" : ", ") + more + ") }\n");
        }
    }

    private String signature(ExecutableElement e) {

        List<String> n = new ArrayList<>(), g = new ArrayList<>();
        for (VariableElement p : e.getParameters()) {
            n.add(Exprs.clean(p.getSimpleName().toString()));
            g.add(m.goType(p.asType()));
        }
        variadic(e, g);
        return Fn.params(n, g);
    }

    private static void variadic(ExecutableElement e, List<String> g) { if (e.isVarArgs()) g.set(g.size() - 1, "..." + g.get(g.size() - 1).substring(2)); }

    private String result(TypeMirror t) {
        String g = m.goType(t);
        return g.isEmpty() ? "" : " " + g;
    }

    //---- classes

    private static final Set<String> SKIP = Set.of("serialVersionUID");

    private boolean mandated(ExecutableElement e) { return m.elements.getOrigin(e) != javax.lang.model.util.Elements.Origin.EXPLICIT; }

    private List<MethodTree> constructors(ClassTree t) {
        List<MethodTree> l = new ArrayList<>();
        for (Tree x : t.getMembers()) if (x instanceof MethodTree y && m.element(y).getKind() == ElementKind.CONSTRUCTOR && !mandated((ExecutableElement) m.element(y))) l.add(y);
        return l;
    }

    private List<VariableTree> fields(ClassTree t, boolean still) {

        List<VariableTree> l = new ArrayList<>();
        for (Tree x : t.getMembers()) {
            if (!(x instanceof VariableTree v)) continue;
            Element e = m.element(v);
            if (e.getKind() == ElementKind.FIELD && Model.isStatic(e) == still && !SKIP.contains(e.getSimpleName().toString())) l.add(v);
        }
        return l;
    }

    private void struct(ClassTree t, TypeElement c) {

        if (m.family.has(c)) {
            hierarchy(t, c);
            return;
        }
        String n = m.typeName(c);
        if (Exprs.inner(c) && !around(c).getTypeParameters().isEmpty()) throw new Model.Unsupported(t, "a class inside one with type parameters: " + c.getSimpleName());
        boolean thrown = m.isThrowable(c.asType());
        List<VariableTree> fs = fields(t, false);
        boolean methods = false;
        for (Tree x : t.getMembers()) methods |= x instanceof MethodTree y && !Model.isStatic(m.element(y)) && m.element(y).getKind() == ElementKind.METHOD;
        boolean object = methods || !fs.isEmpty() || thrown || m.created.contains(c) || Exprs.inner(c);
        if (!object) for (MethodTree y : constructors(t)) object |= !m.element(y).getModifiers().contains(Modifier.PRIVATE);
        String self = null;
        if (object) {
            self = receiver(t, c);
            TypeElement above = Model.el(c.getSuperclass());
            if (thrown && m.isOurs(above)) for (Element x : above.getEnclosedElements()) if (!Model.isStatic(x) && (x.getKind() == ElementKind.FIELD || x.getKind() == ElementKind.METHOD)) throw new Model.Unsupported(t, "an exception that extends " + above.getSimpleName() + ", which has fields or methods of its own");
            if (thrown) put("var " + n + "_class = jrt.NewThrowableClass(" + Ex.quote(m.bin(c)) + ", " + exceptionClass(Model.el(c.getSuperclass())) + ")\n\n");
            else if (!Model.qn(c.getSuperclass()).equals("java.lang.Object")) throw new Model.Unsupported(t, "class " + c.getSimpleName() + " extends " + c.getSuperclass());
            put("type " + n + generics(c, true) + " struct {" + (fs.isEmpty() && !thrown && !Exprs.inner(c) ? "}\n" : "\n"));
            if (thrown) put("\tjrt.Throwable\n");
            if (Exprs.inner(c)) put("\tOuter *" + m.typeName(Model.typeOf(c.getEnclosingElement())) + "\n");
            layout(fs);
            if (!fs.isEmpty() || thrown || Exprs.inner(c)) put("}\n");
            make(t, c, self, thrown);
            forward(c, c, n, self);
        }
        members(t, c, self);
        if (m.testing) Tests.emit(this, t, c, top);
    }

    private void layout(List<VariableTree> fs) {

        for (int i = 0; i < fs.size(); i++) {
            VariableTree v = fs.get(i);
            put(lead(start(v), "\t", i == 0));
            List<String> n = new ArrayList<>(List.of(m.member(m.element(v))));
            String[] of = {""};
            at(v, () -> of[0] = m.goType(m.element(v).asType()));
            String g = of[0];
            while (i + 1 < fs.size() && start(fs.get(i + 1).getType()) == start(v.getType()) && m.goType(m.element(fs.get(i + 1)).asType()).equals(g)) n.add(m.member(m.element(fs.get(++i))));
            put("\t" + String.join(", ", n) + " " + g + trail(end(fs.get(i))) + "\n");
        }
    }

    private Set<String> locals(Tree t) {

        Set<String> l = new HashSet<>();
        new TreeScanner<Void, Void>() {
            @Override
            public Void visitVariable(VariableTree v, Void p) {
                l.add(v.getName().toString());
                return super.visitVariable(v, p);
            }
        }.scan(t, null);
        return l;
    }

    private String receiver(ClassTree t, TypeElement c) {

        Set<String> used = locals(t);
        String n = c.getSimpleName().length() == 0 ? "it" : c.getSimpleName().toString();
        String a = n.substring(0, 1).toLowerCase();
        StringBuilder caps = new StringBuilder();
        for (char x : n.toCharArray()) if (Character.isUpperCase(x)) caps.append(Character.toLowerCase(x));
        for (String s : new String[]{a, caps.toString(), n.toLowerCase(), "self", "this"}) if (!s.isEmpty() && s.length() < 12 && !used.contains(s) && !Exprs.RESERVED.contains(s)) return s;
        return "this";
    }

    Fn fn(TypeElement c, String self, Tree body) {

        Fn f = new Fn(m, this);
        f.cls = c;
        f.self = self;
        f.captured.putAll(captures.getOrDefault(c, Map.of()));
        if (body != null) for (String s : locals(body)) f.taken.add(Exprs.clean(s));
        if (self != null) f.taken.add(self);
        return f;
    }

    //does this initialiser need the object being built
    private boolean usesThis(Tree t, TypeElement c) {

        boolean[] hit = {false};
        new TreeScanner<Void, Void>() {
            @Override
            public Void visitIdentifier(IdentifierTree x, Void v) {
                Element e = m.element(x);
                if (x.getName().contentEquals("this")) hit[0] = true;
                if (e != null && (Model.isField(e) || e.getKind() == ElementKind.METHOD) && !Model.isStatic(e) && (x.getName().contentEquals("super") || Exprs.inner(c) || m.types.isSubtype(m.types.erasure(c.asType()), m.types.erasure(Model.typeOf(e).asType())))) hit[0] = true;
                return null;
            }

            @Override
            public Void visitNewClass(NewClassTree x, Void v) {
                if (Model.el(m.type(x)) != null && m.isOurs(Model.el(m.type(x))) && Exprs.inner(Model.el(m.type(x)))) hit[0] = true;
                return super.visitNewClass(x, v);
            }
        }.scan(t, null);
        return hit[0];
    }

    private boolean isZero(ExpressionTree t, TypeMirror type) {

        t = Model.strip(t);
        if (t.getKind() == Tree.Kind.NULL_LITERAL) return !Model.isString(type);
        if (!(t instanceof LiteralTree l) || !Model.isPrim(type)) return false;
        Object v = l.getValue();
        return v instanceof Boolean b ? !b : v instanceof Double d ? Double.doubleToRawLongBits(d) == 0 : v instanceof Float f ? Float.floatToRawIntBits(f) == 0 : v instanceof Number n && n.longValue() == 0;
    }

    private static boolean superCall(StatementTree s, String name) {
        return s instanceof ExpressionStatementTree e && e.getExpression() instanceof MethodInvocationTree i && i.getMethodSelect() instanceof IdentifierTree d && d.getName().contentEquals(name);
    }

    //the field a constructor statement assigns, when it's a plain this.f = x;
    private Element target(StatementTree s, TypeElement c) {

        if (!(s instanceof ExpressionStatementTree e) || !(Model.strip(e.getExpression()) instanceof AssignmentTree a)) return null;
        ExpressionTree v = Model.strip(a.getVariable());
        boolean mine = v instanceof IdentifierTree || v instanceof MemberSelectTree x && x.getExpression() instanceof IdentifierTree i && i.getName().contentEquals("this");
        Element f = m.element(v);
        return mine && Model.isField(f) && !Model.isStatic(f) && Model.typeOf(f).equals(c) ? f : null;
    }

    private record Init(List<String> literal, List<Tree> after) {}

    private void make(ClassTree t, TypeElement c, String self, boolean thrown) {

        List<MethodTree> cs = constructors(t);
        List<Tree> steps = new ArrayList<>();
        for (Tree x : t.getMembers()) {
            if (x instanceof VariableTree v && m.element(v).getKind() == ElementKind.FIELD && !Model.isStatic(m.element(v))) steps.add(v);
            if (x instanceof BlockTree b && !b.isStatic()) steps.add(b);
        }
        int own = 0, heavy = 0;
        for (MethodTree x : cs) if (x.getBody().getStatements().isEmpty() || !superCall(x.getBody().getStatements().get(0), "this")) own++;
        for (Tree x : steps) if (x instanceof BlockTree || ((VariableTree) x).getInitializer() != null && !isZero(((VariableTree) x).getInitializer(), m.element(x).asType())) heavy++;
        String shared = own > 1 && heavy > 2 ? "new" + m.typeName(c) : null;
        if (shared != null) {
            Fn f = fn(c, self, t);
            boolean end = build(f, t, c, self, thrown, steps, null, null);
            put("\nfunc " + shared + "() *" + m.typeName(c) + " {\n" + f.out + (end ? "" : "\treturn " + self + "\n") + "}\n");
        }
        if (cs.isEmpty()) {
            if (c.getKind() == ElementKind.ENUM && heavy == 0 || Model.isAnonymous(c)) return;
            boolean outer = Exprs.inner(c);
            Fn f = fn(c, self, t);
            f.indent = 1;
            boolean end = build(f, t, c, self, thrown, steps, null, null);
            String name = "New" + m.typeName(c);
            for (Element e : c.getEnclosedElements()) if (e.getKind() == ElementKind.CONSTRUCTOR) name = m.ctor((ExecutableElement) e);
            put("\nfunc " + name + generics(c, true) + "(" + (outer ? "outer *" + m.typeName(Model.typeOf(c.getEnclosingElement())) : "") + ") *" + m.typeName(c) + generics(c, false) + " {" + compact(f.out.toString(), end, self) + "}\n");
            return;
        }
        for (MethodTree x : cs) {
            gap();
            put(lead(start(x), "", true));
            ExecutableElement e = (ExecutableElement) m.element(x);
            Fn f = fn(c, self, t);
            f.bare = "return " + self;
            List<String> n = new ArrayList<>(), g = new ArrayList<>();
            if (Exprs.inner(c)) {
                n.add("outer");
                g.add("*" + m.typeName(Model.typeOf(c.getEnclosingElement())));
            }
            if (c.getKind() == ElementKind.ENUM) {
                n.addAll(List.of("name_", "ordinal_"));
                g.addAll(List.of("string", "int32"));
            }
            for (VariableTree p : x.getParameters()) {
                n.add(f.name(m.element(p)));
                g.add(m.goType(m.element(p).asType()));
            }
            variadic(e, g);
            f.indent = 1;
            boolean end = build(f, t, c, self, thrown, steps, x, shared);
            put("func " + m.ctor(e) + generics(c, true) + "(" + Fn.params(n, g) + ") *" + m.typeName(c) + generics(c, false) + " {" + compact(f.out.toString(), end, self) + "}\n");
        }
    }

    //x := &X{..}; return x  ->  return &X{..}
    private static String compact(String s, boolean end, String self) {

        if (end) return "\n" + s;
        String a = "\t" + self + " := ";
        if (s.startsWith(a) && s.indexOf("\n\t" + self) < 0 && !java.util.regex.Pattern.compile("\n\t[^\t}]").matcher(s).find()) {
            String one = s.substring(a.length());
            return one.indexOf('\n') == one.length() - 1 && one.length() < 150 ? " return " + one.trim() + " " : "\n\treturn " + one;
        }
        return "\n" + s + "\treturn " + self + "\n";
    }

    private boolean build(Fn f, ClassTree t, TypeElement c, String self, boolean thrown, List<Tree> steps, MethodTree ctor, String shared) {

        f.indent = 1;
        List<? extends StatementTree> body = ctor == null ? List.of() : ctor.getBody().getStatements();
        String n = m.typeName(c), g = n + generics(c, false);
        int at = 0;
        if (!body.isEmpty() && superCall(body.get(0), "this")) {
            String call = f.expr(((ExpressionStatementTree) body.get(0)).getExpression()).s;
            f.line(self + " := " + call);
            at = 1;
        }
        else {
            MethodInvocationTree up = null;
            if (!body.isEmpty() && superCall(body.get(0), "super")) {
                up = (MethodInvocationTree) ((ExpressionStatementTree) body.get(0)).getExpression();
                at = 1;
            }
            Set<Element> set = new HashSet<>();
            for (StatementTree s : body.subList(at, body.size())) if (target(s, c) != null) set.add(target(s, c));
            List<String> lit = new ArrayList<>();
            List<String> src = new ArrayList<>();
            List<Tree> after = new ArrayList<>();
            if (Exprs.inner(c)) lit.add("Outer: outer");
            if (c.getKind() == ElementKind.ENUM) lit.add("Enum: jrt.NewEnum(name_, ordinal_)");
            boolean late = false, acting = false;
            if (shared == null) for (Tree x : steps) {
                if (!(x instanceof VariableTree v)) {
                    after.add(x);
                    late = true;
                    continue;
                }
                Element e = m.element(v);
                TypeMirror type = e.asType();
                ExpressionTree in = v.getInitializer();
                if (in == null) {
                    if (Model.isString(type) && !set.contains(e) && !Model.isFinal(e)) lit.add(m.member(e) + ": jrt.NullString");
                    continue;
                }
                if (isZero(in, type)) continue;
                if (usesThis(in, c) || late && f.eff(in).acts()) {
                    after.add(x);
                    late = true;
                    continue;
                }
                f.indent = 2;
                int mark = f.out.length();
                Ex y = in instanceof NewArrayTree a ? f.array(a, type) : f.to(in, type);
                f.indent = 1;
                if (f.out.length() > mark && acting) throw new Model.Unsupported(v, "a field initialiser that has to run before earlier ones");
                acting |= f.eff(in).acts();
                lit.add(m.member(e) + ": " + y.s);
            }
            //leading this.x = x; go in the literal
            if (shared == null && after.isEmpty()) while (at < body.size()) {
                StatementTree s = body.get(at);
                Element e = target(s, c);
                if (e == null || usesThis(((AssignmentTree) Model.strip(((ExpressionStatementTree) s).getExpression())).getExpression(), c)) break;
                ExpressionTree in = Model.strip(((AssignmentTree) Model.strip(((ExpressionStatementTree) s).getExpression())).getExpression());
                String key = m.member(e) + ": ";
                if (in instanceof AssignmentTree || in instanceof ConditionalExpressionTree q && !f.cheap(q) || lit.stream().anyMatch(l -> l.startsWith(key)) || f.eff(in).acts() || commented(s)) break;
                f.indent = 2;
                lit.add(key + (in instanceof NewArrayTree a ? f.array(a, e.asType()) : f.to(in, e.asType())).s);
                f.indent = 1;
                at++;
            }
            if (shared != null) f.line(self + " := " + shared + "()");
            else {
                String all = String.join(", ", lit);
                if (all.length() < 150 && !all.contains("\n")) f.line(self + " := &" + g + "{" + all + "}");
                else {
                    f.line(self + " := &" + g + "{");
                    for (String l : lit) f.line("\t" + l + ",");
                    f.line("}");
                }
            }
            if (up != null && thrown) init(f, self, n, up);
            for (Tree x : after) {
                if (x instanceof BlockTree b) f.stmts(b.getStatements(), false);
                else {
                    VariableTree v = (VariableTree) x;
                    Element e = m.element(v);
                    Ex y = v.getInitializer() instanceof NewArrayTree a ? f.array(a, e.asType()) : f.to(v.getInitializer(), e.asType());
                    f.line(self + "." + m.member(e) + " = " + y.s);
                }
            }
        }
        boolean end = f.stmts(body.subList(at, body.size()), true);
        if (ctor != null) rest(f, ctor.getBody(), body);
        return end;
    }

    //super(...) of an exception
    private void init(Fn f, String self, String n, MethodInvocationTree up) {

        TypeElement above = Model.typeOf(m.element(up.getMethodSelect()));
        if (m.isOurs(above)) {
            String x = f.temp("above");
            f.line(x + " := New" + f.expr(up).s.substring(3));
            f.line(self + ".Throwable.Init(" + self + ", " + n + "_class, " + x + ".Message, " + x + ".Cause)");
            return;
        }
        String msg = "jrt.NullString", cause = "nil";
        for (ExpressionTree a : up.getArguments()) {
            Ex e = f.expr(a);
            if (Model.isString(e.t)) msg = e.s;
            else cause = e.s;
        }
        if (up.getArguments().size() == 1 && !cause.equals("nil")) msg = "jrt.ToString(" + cause + ")";
        f.line(self + ".Throwable.Init(" + self + ", " + n + "_class, " + msg + ", " + cause + ")");
    }

    //---- classes that extend each other, abstract and local ones (Family)

    //a class inside a method, written after the class around it
    void local(ClassTree t) {
        later.add(() -> {
            gap();
            put(lead(start(t), "", true));
            hierarchy(t, (TypeElement) m.element(t));
        });
    }

    private static TypeElement around(TypeElement c) { return Model.typeOf(c.getEnclosingElement()); }

    //what a constructor of c takes before Java's own arguments: the object around it and the variables it holds
    List<String> lead(Exprs f, TypeElement c) {

        List<String> l = new ArrayList<>();
        if (m.family.outer(c)) l.add(f.outer(c));
        for (Element x : held(c).keySet()) l.add(f.captured.containsKey(x) ? f.self + "." + f.captured.get(x) : f.name(x));
        return l;
    }

    private Map<Element, String> held(TypeElement c) { return Family.local(c) || Model.isAnonymous(c) ? m.family.needs(c).held : Map.of(); }

    ExecutableElement born(ClassTree t) {
        for (Tree x : t.getMembers()) if (x instanceof MethodTree y && m.element(y).getKind() == ElementKind.CONSTRUCTOR) return (ExecutableElement) m.element(y);
        throw new Model.Unsupported(t, "a class without a constructor");
    }

    //the name of the method's own code
    private String own(ExecutableElement e) { return (!Model.isStatic(e) && Model.typeOf(e).getKind() == ElementKind.CLASS && m.family.virtual(e) ? "Own_" : "") + m.member(e); }

    void hierarchy(ClassTree t, TypeElement c) {

        Family h = m.family;
        TypeElement up = h.up(c);
        String n = m.typeName(c), self = receiver(t, c);
        boolean open = h.extended(c), still = c.getModifiers().contains(Modifier.ABSTRACT);
        if (!c.getTypeParameters().isEmpty() || up != null && !up.getTypeParameters().isEmpty()) throw new Model.Unsupported(t, "a class with type parameters that is abstract, local or extended: " + c.getSimpleName());
        if (up == null && !Model.qn(c.getSuperclass()).equals("java.lang.Object")) throw new Model.Unsupported(t, (Model.isAnonymous(c) ? "an anonymous class that" : "class " + c.getSimpleName()) + " extends " + c.getSuperclass());
        Map<Element, String> held = held(c);
        captures.put(c, held);
        List<VariableTree> fs = fields(t, false);
        List<String> ln = new ArrayList<>(), lt = new ArrayList<>();
        put("type " + n + " struct {\n");
        if (up != null) put("\tSuper " + m.typeRef(up) + "\n");
        if (open) put("\tIts " + n + "_own // the whole object\n");
        if (h.outer(c)) {
            put("\tOuter *" + m.typeName(around(c)) + "\n");
            ln.add("outer");
            lt.add("*" + m.typeName(around(c)));
        }
        for (Map.Entry<Element, String> x : held.entrySet()) {
            put("\t" + x.getValue() + " " + m.goType(x.getKey().asType()) + "\n");
            ln.add("i" + x.getValue().substring(1));
            lt.add(m.goType(x.getKey().asType()));
        }
        layout(fs);
        put("}\n");
        if (open) {
            put("\n// what a class that extends " + n + " can replace\ntype " + n + "_own interface {\n");
            for (Family.Slot s : h.of(c)) if (s.virtual && s.first.equals(c)) put("\tOwn_" + m.member(s.top()) + "(" + signature(s.top()) + ")" + result(s.top().getReturnType()) + "\n");
            put("}\n");
        }
        for (Tree x : t.getMembers()) if (x instanceof MethodTree y && m.element(y).getKind() == ElementKind.CONSTRUCTOR) construct(t, c, y, self, ln, lt);
        blank(fs, c, n, self);
        parts(t, c, n, self);
        forward(c, c, n, self);
        for (Family.Slot s : h.of(c)) slot(t, s, c, n, self);
        members(t, c, self);
        if (m.testing) Tests.emit(this, t, c, top);
    }

    private void construct(ClassTree t, TypeElement c, MethodTree x, String self, List<String> ln, List<String> lt) {

        gap();
        put(lead(start(x), "", true));
        ExecutableElement e = (ExecutableElement) m.element(x);
        Fn f = fn(c, self, t);
        f.indent = 1;
        List<String> names = new ArrayList<>(ln), types = new ArrayList<>(lt);
        for (VariableTree p : x.getParameters()) {
            names.add(f.name(m.element(p)));
            types.add(m.goType(m.element(p).asType()));
        }
        variadic(e, types);
        List<? extends StatementTree> body = x.getBody().getStatements();
        int at = 0;
        if (!body.isEmpty() && superCall(body.get(0), "this")) f.line(f.expr(((ExpressionStatementTree) body.get(at++)).getExpression()).s);
        else {
            if (m.family.outer(c)) f.line(self + ".Outer = outer");
            for (String s : held(c).values()) f.line(self + "." + s + " = i" + s.substring(1));
            if (!body.isEmpty() && superCall(body.get(0), "super")) {
                Tree call = ((ExpressionStatementTree) body.get(at++)).getExpression();
                if (m.family.up(c) != null) f.line(f.expr(call).s);
            }
            for (Tree y : t.getMembers()) {
                if (y instanceof BlockTree b && !b.isStatic()) {
                    f.line("{");
                    f.indent++;
                    f.stmts(b.getStatements(), false);
                    f.indent--;
                    f.line("}");
                }
                if (!(y instanceof VariableTree v) || m.element(v).getKind() != ElementKind.FIELD || Model.isStatic(m.element(v)) || v.getInitializer() == null) continue;
                TypeMirror type = m.element(v).asType();
                f.line(self + "." + m.member(m.element(v)) + " = " + (v.getInitializer() instanceof NewArrayTree a ? f.array(a, type) : f.to(v.getInitializer(), type)).s);
            }
        }
        f.stmts(body.subList(at, body.size()), true);
        rest(f, x.getBody(), body);
        String sig = Fn.params(names, types), name = m.typeName(c), out = f.out.toString();
        put("func (" + self + " *" + name + ") Init_" + m.overload(e) + "(" + sig + ") {" + (out.isEmpty() ? "" : "\n" + out) + "}\n");
        if (c.getModifiers().contains(Modifier.ABSTRACT)) return;
        String o = names.contains("made") ? "made_" : "made";
        put("\nfunc " + m.ctor(e) + "(" + sig + ") *" + name + " {\n\t" + o + " := &" + name + "{}\n\t" + o + ".Blank_()\n");
        String part = o;
        for (TypeElement s = c; s != null; s = m.family.up(s), part += ".Super") if (m.family.extended(s)) put("\t" + part + ".Its = " + o + "\n");
        put("\t" + o + ".Init_" + m.overload(e) + "(" + String.join(", ", names) + (e.isVarArgs() ? "..." : "") + ")\n\treturn " + o + "\n}\n");
    }

    //String fields start as null, before any constructor runs
    private void blank(List<VariableTree> fs, TypeElement c, String n, String self) {

        StringBuilder b = new StringBuilder();
        if (m.family.up(c) != null) b.append("\t").append(self).append(".Super.Blank_()\n");
        for (VariableTree v : fs) if (Model.isString(m.element(v).asType())) b.append("\t").append(self).append('.').append(m.member(m.element(v))).append(" = jrt.NullString\n");
        put("\nfunc (" + self + " *" + n + ") Blank_() {" + (b.isEmpty() ? "" : "\n" + b) + "}\n");
    }

    //the object as each class it is
    private void parts(ClassTree t, TypeElement c, String n, String self) {

        boolean open = m.family.extended(c);
        String part = "";
        for (TypeElement s = c; s != null; s = m.family.up(s), part += ".Super") {
            if (s.equals(c) && !open) continue;
            put("\nfunc (" + self + " *" + n + ") As_" + m.typeName(s) + "() *" + m.typeRef(s) + " {" + (part.isEmpty() ? " return " + self + " }\n" : "\n\tif " + self + " == nil {\n\t\treturn nil\n\t}\n\treturn &" + self + part + "\n}\n"));
        }
        if (!open) return;
        put("\nfunc (" + self + " *" + n + ") Raw() any {\n\tif " + self + " == nil {\n\t\treturn nil\n\t}\n\treturn " + self + ".Its\n}\n");
        //a list or a map picks its way of comparing by this class
        if (m.family.below(c, "equals", 1)) put("\nfunc (" + self + " *" + n + ") Equals(o any) bool {\n\tif any(" + self + ".Its) == any(" + self + ") {\n\t\treturn jrt.Same(" + self + ", o)\n\t}\n\treturn jrt.Equals(" + self + ".Its, o)\n}\n");
        if (m.family.below(c, "hashCode", 0)) put("\nfunc (" + self + " *" + n + ") HashCode() int32 {\n\tif any(" + self + ".Its) == any(" + self + ") {\n\t\treturn jrt.IdentityHash(" + self + ")\n\t}\n\treturn jrt.HashCode(" + self + ".Its)\n}\n");
        put("\n// (" + n + ") x\nfunc " + n + "_of(x any) *" + n + " {\n\tif x = jrt.Obj(x); x == nil {\n\t\treturn nil\n\t}\n\treturn x.(interface{ As_" + n + "() *" + n + " }).As_" + n + "()\n}\n");
        put("\n// x instanceof " + n + "\nfunc " + n + "_is(x any) bool {\n\t_, ok := jrt.Obj(x).(interface{ As_" + n + "() *" + n + " })\n\treturn ok\n}\n");
    }

    private void slot(ClassTree t, Family.Slot s, TypeElement c, String n, String self) {

        ExecutableElement top = s.top(), e = s.impl.get(c);
        TypeElement up = m.family.up(c), of = Model.typeOf(e);
        String name = m.member(top), sig = signature(top), r = result(top.getReturnType()), given = given(top), back = r.isEmpty() ? "" : "return ";
        if (!types(e).equals(types(top)) || !result(e.getReturnType()).equals(r)) throw new Model.Unsupported(of.equals(c) ? m.decl.get(e) : t, "an override that takes or returns other types than " + Model.typeOf(top).getSimpleName() + "." + top + ": write the same types");
        if (!e.getTypeParameters().isEmpty()) {
            if (s.virtual) throw new Model.Unsupported(of.equals(c) ? m.decl.get(e) : t, "a method with type parameters that is replaced: " + e);
            return;
        }
        String head = "\nfunc (" + self + " *" + n + ") ";
        boolean first = s.first.equals(c), none = e.getModifiers().contains(Modifier.ABSTRACT), std = of.getKind() == ElementKind.INTERFACE;
        if (s.virtual) {
            put(head + name + "(" + sig + ")" + r + " { " + back + self + (first ? ".Its.Own_" : ".Super.") + name + "(" + given + ") }\n");
            if (none || of.equals(c)) return;
            if (std && (first || !s.impl.get(up).equals(e))) put(head + "Own_" + name + "(" + sig + ")" + r + " { " + back + ref(of) + m.typeName(of) + "_" + m.member(e) + "(" + self + (given.isEmpty() ? "" : ", ") + given + ") }\n");
            else put(head + "Own_" + name + "(" + sig + ")" + r + " { " + back + self + ".Super.Own_" + name + "(" + given + ") }\n");
            return;
        }
        if (of.equals(c)) return;
        if (first) put(head + name + "(" + sig + ")" + r + " { " + back + ref(of) + m.typeName(of) + "_" + m.member(e) + "(" + self + (given.isEmpty() ? "" : ", ") + given + ") }\n");
        else put(head + name + "(" + sig + ")" + r + " { " + back + self + ".Super." + name + "(" + given + ") }\n");
    }

    private List<String> types(ExecutableElement e) {
        List<String> l = new ArrayList<>();
        for (VariableElement p : e.getParameters()) l.add(m.goType(p.asType()));
        return l;
    }

    //---- enums

    private void constants(ClassTree t, TypeElement c) {

        String n = m.typeName(c), self = receiver(t, c);
        List<VariableTree> fs = fields(t, false);
        put("type " + n + " struct {\n\tjrt.Enum\n");
        layout(fs);
        for (ExecutableElement x : switched(c)) put("\tOwn" + m.member(x) + " func(" + self + " *" + n + (x.getParameters().isEmpty() ? "" : ", ") + signature(x) + ")" + result(x.getReturnType()) + "\n");
        put("}\n\nvar (\n");
        List<String> all = new ArrayList<>();
        List<VariableTree> bodies = new ArrayList<>();
        boolean own = !constructors(t).isEmpty() || !fs.isEmpty();
        Fn f = fn(c, null, t);
        for (Tree x : t.getMembers()) {
            if (!(x instanceof VariableTree v) || m.element(v).getKind() != ElementKind.ENUM_CONSTANT) continue;
            NewClassTree k = (NewClassTree) v.getInitializer();
            if (k.getClassBody() != null) bodies.add(v);
            String name = m.member(m.element(v)), id = Ex.quote(v.getName().toString()) + ", " + all.size();
            if (!own) put(lead(start(v), "\t", all.isEmpty()) + "\t" + name + " = &" + n + "{Enum: jrt.NewEnum(" + id + ")}" + trail(end(v)) + "\n");
            else {
                String call = k.getClassBody() == null ? f.expr(k).s : f.made(k);
                int p = call.indexOf('(');
                boolean none = constructors(t).isEmpty();
                put(lead(start(v), "\t", all.isEmpty()) + "\t" + name + " = " + (none ? "new" + n : call.substring(0, p)) + "(" + id + (call.charAt(p + 1) == ')' ? "" : ", ") + call.substring(p + 1) + trail(end(v)) + "\n");
            }
            all.add(name);
        }
        put(")\n");
        if (own && constructors(t).isEmpty()) put("\nfunc new" + n + "(name string, ordinal int32) *" + n + " { return &" + n + "{Enum: jrt.NewEnum(name, ordinal)} }\n");
        else if (own) make(t, c, self, false);
        put("\nfunc " + n + "_values() []*" + n + " {\n\treturn []*" + n + "{" + String.join(", ", all) + "}\n}\n");
        put("\nfunc " + n + "_valueOf(name string) *" + n + " {\n\tfor _, e := range " + n + "_values() {\n\t\tif e.Name() == name {\n\t\t\treturn e\n\t\t}\n\t}\n\tpanic(jrt.NewIllegalArgumentException(\"No enum constant " + c.getQualifiedName() + ".\" + name))\n}\n");
        for (VariableTree v : bodies) body(v, c, n, self);
        for (ExecutableElement x : switched(c)) if (Model.typeOf(x).getKind() == ElementKind.INTERFACE) {
            //every constant has its own
            if (x.isDefault()) throw new Model.Unsupported(t, "an enum constant that replaces the default method " + x);
            String r = result(x.getReturnType()), more = given(x);
            put("\nfunc (" + self + " *" + n + ") " + m.member(x) + "(" + signature(x) + ")" + r + " { " + (r.isEmpty() ? "" : "return ") + self + ".Own" + m.member(x) + "(" + self + (more.isEmpty() ? "" : ", ") + more + ") }\n");
        }
        else if (!Model.typeOf(x).equals(c)) put("\nfunc (" + self + " *" + n + ") " + m.member(x) + "() string {\n\tif " + self + ".Own" + m.member(x) + " != nil {\n\t\treturn " + self + ".Own" + m.member(x) + "(" + self + ")\n\t}\n\treturn " + self + ".Enum." + m.member(x) + "()\n}\n");
        forward(c, c, n, self);
        members(t, c, self);
    }

    private List<ExecutableElement> switched(TypeElement c) {

        List<ExecutableElement> l = new ArrayList<>();
        for (ExecutableElement x : javax.lang.model.util.ElementFilter.methodsIn(m.elements.getAllMembers(c))) if (m.switched.contains(x)) l.add(x);
        return l;
    }

    //the methods a constant overrides, set as fields once the constants exist
    private void body(VariableTree v, TypeElement c, String n, String self) {

        ClassTree t = ((NewClassTree) v.getInitializer()).getClassBody();
        put("\nfunc init() {\n");
        for (Tree x : t.getMembers()) {
            if (x instanceof MethodTree y && m.element(y).getKind() == ElementKind.CONSTRUCTOR) continue;
            ExecutableElement of = null, e = x instanceof MethodTree y ? (ExecutableElement) m.element(y) : null;
            if (e != null) for (ExecutableElement o : switched(c)) if (m.elements.overrides(e, o, (TypeElement) m.element(t))) of = o;
            if (of == null) throw new Model.Unsupported(x, "an enum constant with members of its own");
            Fn f = fn((TypeElement) m.element(t), self, x);
            f.indent = 2;
            f.ret = e.getReturnType();
            List<String> a = new ArrayList<>(List.of(self)), g = new ArrayList<>(List.of("*" + n));
            for (VariableTree p : ((MethodTree) x).getParameters()) {
                a.add(f.name(m.element(p)));
                g.add(m.goType(m.element(p).asType()));
            }
            variadic(e, g);
            boolean end = f.body(((MethodTree) x).getBody());
            if (!end && !result(e.getReturnType()).isEmpty()) f.line("panic(\"unreachable\")");
            put("\t" + m.member(m.element(v)) + ".Own" + m.member(of) + " = func(" + Fn.params(a, g) + ")" + result(e.getReturnType()) + " {\n" + f.out + "\t}\n");
        }
        put("}\n");
    }

    //---- static fields, methods, nested types, in the order of the source

    private void members(ClassTree t, TypeElement c, String self) {

        List<BlockTree> blocks = new ArrayList<>();
        for (Tree x : t.getMembers()) if (x instanceof BlockTree b && b.isStatic()) blocks.add(b);
        Set<Element> built = new LinkedHashSet<>();
        boolean once = !blocks.isEmpty() && starter(t, c, blocks, built);
        List<? extends Tree> l = t.getMembers();
        for (int i = 0; i < l.size(); i++) {
            Tree x = l.get(i);
            if (x instanceof VariableTree v && m.element(v).getKind() == ElementKind.FIELD && Model.isStatic(m.element(v))) {
                if (SKIP.contains(v.getName().toString()) || built.contains(m.element(v))) continue;
                List<VariableTree> run = new ArrayList<>(List.of(v));
                boolean k = Exprs.goConst(((VariableElement) m.element(v)).getConstantValue());
                while (i + 1 < l.size() && l.get(i + 1) instanceof VariableTree w && m.element(w).getKind() == ElementKind.FIELD && Model.isStatic(m.element(w)) && !built.contains(m.element(w))
                        && Exprs.goConst(((VariableElement) m.element(w)).getConstantValue()) == k && (m.strict || start(w.getType()) == start(run.get(run.size() - 1).getType()) || !blankBefore(w))) {
                    run.add(w);
                    i++;
                }
                statics(run, c, k);
            }
            else if (x instanceof MethodTree y) {
                if (m.element(y).getKind() == ElementKind.METHOD && (y.getBody() != null || m.switched.contains(m.element(y)) && c.getKind() == ElementKind.ENUM || m.element(y).getModifiers().contains(Modifier.NATIVE))) at(y, () -> method(y, c, self, once));
            }
            else if (x instanceof ClassTree y) type(y);
        }
    }

    private boolean blankBefore(Tree t) {

        int p = (int) start(t);
        for (int k = notes.size() - 1; k >= 0; k--) {
            Note n = notes.get(k);
            if (n.from >= p) continue;
            if (!src.substring(n.to, p).isBlank() || done.contains(n)) break;
            p = n.from;
        }
        int gap = 0;
        for (int k = p - 1; k >= 0 && Character.isWhitespace(src.charAt(k)); k--) if (src.charAt(k) == '\n') gap++;
        return gap > 1;
    }

    private void statics(List<VariableTree> run, TypeElement c, boolean k) {

        gap();
        boolean many = run.size() > 1;
        String word = k ? "const " : "var ";
        if (many) put(word.trim() + " (\n");
        for (int i = 0; i < run.size(); i++) {
            VariableTree v = run.get(i);
            VariableElement e = (VariableElement) m.element(v);
            TypeMirror type = e.asType();
            String[] of = {""};
            at(v, () -> of[0] = m.goType(type));
            String g = of[0], n = m.member(e);
            if (i == 0 || start(v.getType()) != start(run.get(i - 1).getType())) put(lead(start(v), many ? "\t" : "", i == 0));
            String s;
            if (v.getInitializer() == null) s = n + " " + g + (Model.isString(type) ? " = jrt.NullString" : "");
            else {
                Fn f = fn(c, null, v);
                f.indent = many ? 1 : 0;
                f.fold = k;
                Ex x = v.getInitializer() instanceof NewArrayTree a ? f.array(a, type) : f.to(v.getInitializer(), type);
                if (!f.out.isEmpty()) {
                    f = fn(c, null, v);
                    f.indent = many ? 2 : 1;
                    x = f.to(v.getInitializer(), type);
                    s = n + " = func() " + g + " {\n" + f.out + f.tabs() + "return " + f.typed(x, g) + "\n" + (many ? "\t" : "") + "}()";
                }
                else if (k && !Model.isPrim(type)) s = n + " = " + x.s;
                else if (k && type.getKind() == TypeKind.BOOLEAN) s = n + " = " + x.s;
                else if (!k && f.typed(x, g).equals(x.s) && !x.s.equals("nil") && (g.equals(x.go) || x.untyped())) s = n + " = " + x.s;
                else s = n + " " + g + " = " + x.s;
            }
            put((many ? "\t" : word) + s + trail(end(v)) + "\n");
        }
        if (many) put(")\n");
    }

    //static { }: the fields it fills come from one function, so Go orders them against other files. With file reads in it (or
    //when it only touches things that already exist) it runs at the first use, as in Java
    private boolean starter(ClassTree t, TypeElement c, List<BlockTree> blocks, Set<Element> built) {

        Set<Element> made = new LinkedHashSet<>();
        List<Tree> steps = new ArrayList<>();
        boolean io = false;
        for (BlockTree b : blocks) io |= m.fx.of(b).io;
        for (Tree x : t.getMembers()) {
            if (x instanceof BlockTree b && b.isStatic()) steps.add(b);
            if (!(x instanceof VariableTree v) || m.element(v).getKind() != ElementKind.FIELD || !Model.isStatic(m.element(v)) || Exprs.goConst(((VariableElement) m.element(v)).getConstantValue())) continue;
            for (BlockTree b : blocks) if (v.getInitializer() == null || changes(b, m.element(v))) made.add(m.element(v));
            if (made.contains(m.element(v)) && v.getInitializer() != null) steps.add(v);
        }
        boolean apart = Collections.disjoint(made, m.fx.reached(steps));
        String n = m.typeName(c);
        gap();
        if (!made.isEmpty() && !io && apart) {
            Fn f = fn(c, null, t);
            f.indent = 1;
            List<String> locals = new ArrayList<>(), types = new ArrayList<>(), names = new ArrayList<>();
            for (Element e : made) {
                String s = e.getSimpleName().toString(), low = s.equals(s.toUpperCase()) ? camel(s) : s;
                String x = f.temp(low.length() < 2 ? low + "s" : low);
                f.statics.put(e, x);
                locals.add(x);
                types.add(m.goType(e.asType()));
                names.add(m.member(e));
            }
            for (Tree x : steps) {
                if (x instanceof BlockTree b) {
                    f.stmts(b.getStatements(), false);
                    rest(f, b, b.getStatements());
                }
                else {
                    VariableTree v = (VariableTree) x;
                    TypeMirror type = m.element(v).asType();
                    f.line(f.statics.get(m.element(v)) + " = " + (v.getInitializer() instanceof NewArrayTree a ? f.array(a, type) : f.to(v.getInitializer(), type)).s);
                }
            }
            put("var " + String.join(", ", names) + " = " + n + "_static()\n\nfunc " + n + "_static() (" + Fn.params(locals, types) + ") {\n" + f.out + "\treturn\n}\n");
            built.addAll(made);
            return false;
        }
        for (VariableTree v : fields(t, true)) {
            VariableElement e = (VariableElement) m.element(v);
            if (!e.getModifiers().contains(Modifier.PRIVATE) && !Exprs.goConst(e.getConstantValue())) throw new Model.Unsupported(v, "a visible static field next to a static block that runs late");
        }
        Fn f = fn(c, null, t);
        f.indent = 1;
        for (BlockTree b : blocks) {
            f.stmts(b.getStatements(), true);
            rest(f, b, b.getStatements());
        }
        put("var " + n + "_static = sync.OnceFunc(func() {\n" + f.out + "})\n");
        return true;
    }

    private static String camel(String s) {
        StringBuilder b = new StringBuilder();
        for (String p : s.toLowerCase().split("_")) b.append(b.isEmpty() ? p : p.isEmpty() ? "" : Model.cap(p));
        return b.toString();
    }

    //does the block set e, or change what's in it
    private boolean changes(Tree b, Element e) {

        boolean[] hit = {false};
        new TreeScanner<Void, Void>() {
            boolean is(Tree x) {
                ExpressionTree y = x instanceof ExpressionTree z ? Model.strip(z) : null;
                while (y instanceof ArrayAccessTree a) y = Model.strip(a.getExpression());
                return y != null && e.equals(m.element(y));
            }

            @Override
            public Void visitAssignment(AssignmentTree a, Void v) {
                hit[0] |= is(a.getVariable());
                return super.visitAssignment(a, v);
            }

            @Override
            public Void visitCompoundAssignment(CompoundAssignmentTree a, Void v) {
                hit[0] |= is(a.getVariable());
                return super.visitCompoundAssignment(a, v);
            }

            @Override
            public Void visitUnary(UnaryTree a, Void v) {
                hit[0] |= Fx.isStep(a) && is(a.getExpression());
                return super.visitUnary(a, v);
            }

            @Override
            public Void visitMethodInvocation(MethodInvocationTree i, Void v) {
                if (i.getMethodSelect() instanceof MemberSelectTree s && is(s.getExpression()) && !Fx.LOOKS.contains(s.getIdentifier().toString())) hit[0] = true;
                for (ExpressionTree a : i.getArguments()) hit[0] |= is(a) && !Model.isPrim(m.type(a)) && !Model.isString(m.type(a));
                return super.visitMethodInvocation(i, v);
            }
        }.scan(b, null);
        return hit[0];
    }

    //---- methods

    private void method(MethodTree t, TypeElement c, String self, boolean once) {

        ExecutableElement e = (ExecutableElement) m.element(t);
        if (e.getModifiers().contains(Modifier.NATIVE)) throw new Model.Unsupported(t, "a native method: " + e);
        boolean still = Model.isStatic(e), generic = !e.getTypeParameters().isEmpty() || c.getKind() == ElementKind.INTERFACE;
        gap();
        put(lead(start(t), "", true));
        Fn f = fn(c, still ? null : self, t);
        f.indent = 1;
        f.ret = e.getReturnType();
        List<String> n = new ArrayList<>(), g = new ArrayList<>();
        for (VariableTree p : t.getParameters()) {
            n.add(f.name(m.element(p)));
            g.add(m.goType(m.element(p).asType()));
        }
        variadic(e, g);
        if (once && still && !e.getModifiers().contains(Modifier.PRIVATE)) f.line(m.typeName(c) + "_static()");
        String r = result(e.getReturnType());
        if (m.switched.contains(e)) {
            List<String> on = new ArrayList<>(n);
            on.add(0, self);
            String go = self + ".Own" + m.member(e) + "(" + String.join(", ", on) + (e.isVarArgs() ? "..." : "") + ")";
            if (t.getBody() != null) f.line("if " + self + ".Own" + m.member(e) + " != nil {");
            f.line((t.getBody() == null ? "" : "\t") + (r.isEmpty() ? "" : "return ") + go);
            if (t.getBody() != null) {
                if (r.isEmpty()) f.line("\treturn");
                f.line("}");
            }
        }
        boolean end = t.getBody() == null || f.body(t.getBody());
        if (!end && !r.isEmpty()) f.line("panic(\"unreachable\")");
        String head;
        if (still || generic) {
            List<String> tp = new ArrayList<>();
            for (TypeParameterElement p : e.getTypeParameters()) tp.add(p.getSimpleName().toString());
            String name = still ? m.member(e) : m.typeName(c) + "_" + m.member(e);
            if (!still) {
                n.add(0, self);
                g.add(0, (c.getKind() == ElementKind.INTERFACE ? "" : "*") + m.typeName(c) + generics(c, false));
                for (TypeParameterElement p : c.getTypeParameters()) tp.add(0, p.getSimpleName().toString());
            }
            head = "func " + name + (tp.isEmpty() ? "" : "[" + String.join(", ", tp) + " any]") + "(" + Fn.params(n, g) + ")" + r;
        }
        else head = "func (" + self + " *" + m.typeName(c) + generics(c, false) + ") " + own(e) + "(" + Fn.params(n, g) + ")" + r;
        String s = f.out.toString();
        boolean one = s.isEmpty() || line(t) == endLine(t) && s.indexOf('\n') == s.length() - 1 && s.length() + head.length() < 180 && !s.contains("//");
        put(head + (one ? s.isEmpty() ? " {}\n" : " { " + s.trim() + " }\n" : " {\n" + s + "}\n"));
        String tail = trail(end(t));
        if (!tail.isEmpty()) {
            top.setLength(top.length() - 1);
            put(tail + "\n");
        }
    }

    //---- anonymous classes: a named type with the variables it uses as fields

    Ex anonymous(Fn f, NewClassTree t) {

        ClassTree body = t.getClassBody();
        TypeElement c = (TypeElement) m.element(body);
        String n = m.typeName(c), self = receiver(body, c);
        if (Model.qn(c.getSuperclass()).length() > 0 && !Model.qn(c.getSuperclass()).equals("java.lang.Object")) throw new Model.Unsupported(t, "an anonymous class that extends " + c.getSuperclass());
        Map<Element, String> held = m.family.needs(c).held;
        boolean[] outer = {m.family.needs(c).outer};
        captures.put(c, held);
        List<String> lit = new ArrayList<>();
        if (outer[0]) lit.add("Outer: " + f.self);
        for (Map.Entry<Element, String> h : held.entrySet()) lit.add(h.getValue() + ": " + (f.captured.containsKey(h.getKey()) ? f.self + "." + f.captured.get(h.getKey()) : f.name(h.getKey())));
        for (Tree x : body.getMembers()) {
            if (x instanceof BlockTree) throw new Model.Unsupported(x, "initialiser block in an anonymous class");
            if (!(x instanceof VariableTree v) || Model.isStatic(m.element(v))) continue;
            TypeMirror type = m.element(v).asType();
            if (v.getInitializer() == null) {
                if (Model.isString(type)) lit.add(m.member(m.element(v)) + ": jrt.NullString");
                continue;
            }
            if (isZero(v.getInitializer(), type)) continue;
            if (usesThis(v.getInitializer(), c)) throw new Model.Unsupported(v, "a field of an anonymous class that uses another one");
            lit.add(m.member(m.element(v)) + ": " + f.to(v.getInitializer(), type).s);
        }
        String enclosing = f.cls == null ? null : m.typeName(f.cls);
        later.add(() -> {
            gap();
            List<VariableTree> fs = fields(body, false);
            put("type " + n + " struct {\n");
            if (outer[0]) put("\tOuter *" + enclosing + "\n");
            for (Map.Entry<Element, String> h : held.entrySet()) put("\t" + h.getValue() + " " + m.goType(h.getKey().asType()) + "\n");
            layout(fs);
            put("}\n");
            forward(c, c, n, self);
            members(body, c, self);
        });
        return new Ex("&" + n + "{" + String.join(", ", lit) + "}", Ex.UNARY, c.asType(), "*" + n).nn();
    }

    //---- X.class

    Ex classLiteral(TypeMirror of, TypeMirror type) {

        TypeElement c = Model.el(of);
        if (c == null) throw new Model.Unsupported(null, "class literal " + of);
        String n = m.typeName(c) + "_javaClass";
        if (m.isOurs(c)) literals.computeIfAbsent(n, k -> {
            boolean look = m.looked.contains(c);
            StringBuilder b = new StringBuilder("var " + n + " = jrt.NewClass(" + Ex.quote(m.bin(c)) + ", " + (look ? "func() []*jrt.Field {\n\treturn []*jrt.Field{\n" : "nil)\n"));
            if (!look) return b.toString();
            for (Element e : c.getEnclosedElements()) {
                if (e.getKind() != ElementKind.FIELD) continue;
                boolean st = Model.isStatic(e), open = e.getModifiers().contains(Modifier.PUBLIC);
                String g = m.goType(e.asType()), at = st ? ref(c) + m.member(e) : "o.(*" + ref(c) + m.typeName(c) + ")." + m.member(e);
                boolean prim = Model.isPrim(e.asType()), fixed = Model.isFinal(e);
                String get = prim || g.equals("any") ? at : "jrt.Obj(" + at + ")";
                String set = fixed ? "nil" : "func(o, v any) { " + at + " = " + (prim ? "v.(" + g + ")" : g.equals("string") ? "jrt.CastString(v)" : g.equals("any") ? "v" : "v.(" + g + ")") + " }";
                if (g.startsWith("jrt.") && !fixed) set = "func(o, v any) { " + at + " = jrt.CastBox[" + Model.prim(m.unboxed(e.asType()).getKind()) + "](v) }";
                String tn = e.asType() instanceof DeclaredType d ? d.asElement().getSimpleName().toString() : e.asType().toString().replaceAll("\\w+\\.", "");
                b.append("\t\tjrt.New" + (open ? "" : "Private") + "Field(" + Ex.quote(e.getSimpleName().toString()) + ", " + Ex.quote(tn) + ", func(o any) any { return " + get + " }, " + set + "),\n");
            }
            return b.append("\t}\n})\n").toString();
        });
        else return new Ex("jrt.NewClass(" + Ex.quote(m.bin(c)) + ", nil)", Ex.PRIMARY, type, "*jrt.Class").nn();
        return new Ex(n, Ex.PRIMARY, type, "*jrt.Class").nn();
    }
}
