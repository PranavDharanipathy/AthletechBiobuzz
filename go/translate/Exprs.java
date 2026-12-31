import com.sun.source.tree.*;
import java.math.BigDecimal;
import java.util.*;
import java.util.function.Supplier;
import javax.lang.model.element.*;
import javax.lang.model.type.*;

//expressions. A part that can't be a Go expression goes in lines ahead of the statement (out), operands that would then run in
//the wrong order go in temporaries
abstract class Exprs {

    final Model m;
    final Unit u;
    StringBuilder out = new StringBuilder();
    int indent;
    TypeElement cls;
    String self;
    final Map<Element, String> names = new HashMap<>();
    final Map<Element, String> captured = new HashMap<>();
    final Set<String> taken = new HashSet<>();
    final Set<Element> ints = new HashSet<>();   //loop counters kept as a Go int
    List<String> post;                           //x++ allowed after the statement, null: not here
    Tree statement;

    Exprs(Model m, Unit u) {
        this.m = m;
        this.u = u;
    }

    abstract Ex lambda(LambdaExpressionTree t);
    abstract Ex anonymous(NewClassTree t);
    abstract void assign(AssignmentTree t, boolean asValue);
    abstract void compound(CompoundAssignmentTree t);
    abstract String hold(ExpressionTree v);
    abstract boolean trying();
    abstract void compoundOn(String l, CompoundAssignmentTree t);

    //---- output

    String tabs() { return "\t".repeat(indent); }
    void line(String s) { out.append(tabs()).append(s).append('\n'); }

    String cut(int mark) {
        String s = out.substring(mark);
        out.setLength(mark);
        return s;
    }

    static String deeper(String lines) { return lines.isEmpty() ? "" : "\t" + lines.substring(0, lines.length() - 1).replace("\n", "\n\t") + "\n"; }

    static final Set<String> RESERVED = Set.of("break", "case", "chan", "const", "continue", "default", "defer", "else", "fallthrough", "for", "func", "go", "goto", "if", "import", "interface", "map", "package",
            "range", "return", "select", "struct", "switch", "type", "var", "append", "cap", "clear", "close", "complex", "copy", "delete", "imag", "len", "make", "max", "min", "new", "panic", "print", "println",
            "real", "recover", "any", "bool", "byte", "comparable", "error", "float32", "float64", "int", "int8", "int16", "int32", "int64", "rune", "string", "uint", "uint8", "uint16", "uint32", "uint64",
            "uintptr", "true", "false", "iota", "nil", "init", "_", "jrt", "math", "sync", "robot", "sim", "simtest", "testing", "either", "orNil", "cast", "nulls", "nulls2", "toObjects", "nullOf", "fmax", "fmin", "both", "eitherOne", "hidden", "outer", "expectThrown", "iter", "array2", "array3", "clone");

    static String clean(String n) { return RESERVED.contains(n) ? n + "_" : n; }

    String name(Element e) {

        String n = names.get(e);
        if (n == null) {
            n = clean(e.getSimpleName().toString());
            if (n.equals(self)) n += "_";
            names.put(e, n);
        }
        return n;
    }

    String temp(String base) {
        String n = base;
        for (int i = 2; !taken.add(n) || RESERVED.contains(n) || n.equals(self); i++) n = base + i;
        return n;
    }

    Model.Unsupported no(Tree t, String what) { return new Model.Unsupported(t, what); }

    //---- order of evaluation

    Fx.Eff eff(Tree t) { return m.effects.computeIfAbsent(t, m.fx::of); }

    List<Ex> ordered(List<? extends Tree> trees, List<Supplier<Ex>> parts) {

        List<Ex> r = new ArrayList<>();
        boolean[] fixed = new boolean[trees.size()];
        for (int j = 0; j < parts.size(); j++) {
            int mark = out.length();
            r.add(parts.get(j).get());
            boolean lifted = out.length() > mark;
            Tree tj = trees.get(j);
            if (j == 0 || tj == null) continue;
            Fx.Eff ej = eff(tj);
            if (!lifted && !ej.acts()) continue;
            boolean[] fix = before(j, trees, r, fixed, lifted);
            int n = 0;
            for (boolean x : fix) n += x ? 1 : 0;
            if (lifted && n > 2 && !inline) {
                //too many temporaries for one ? : , it goes in a func() instead
                String was = cut(mark);
                inline = true;
                Ex again = parts.get(j).get();
                inline = false;
                if (out.length() > mark) {
                    out.setLength(mark);
                    out.append(was);
                }
                else {
                    r.set(j, again);
                    fix = before(j, trees, r, fixed, false);
                }
            }
            boolean any = false;
            for (int i = 0; i < j; i++) if (fix[i]) fixed[i] = any = true;
            if (!any) continue;
            String late = cut(mark);
            for (int i = 0; i < j; i++) if (fix[i]) r.set(i, fix(r.get(i)));
            out.append(late);
        }
        return r;
    }

    private String hint;        //a name for the next ? : variable, the parameter it goes to
    private boolean inline;
    boolean fold;               //in a Go constant: no calls

    //which of the operands before j have to run ahead of it
    private boolean[] before(int j, List<? extends Tree> trees, List<Ex> r, boolean[] fixed, boolean lifted) {

        Fx.Eff ej = eff(trees.get(j)), ahead = null;
        if (lifted) (ahead = new Fx.Eff()).add(ej);
        boolean[] fix = new boolean[j];
        for (int i = j - 1; i >= 0; i--) {
            if (fixed[i] || trees.get(i) == null || r.get(i).konst()) continue;
            Fx.Eff ei = eff(trees.get(i));
            if (!m.fx.clash(ei, ej) && (ahead == null || m.fx.swaps(ei, ahead)) && !(lifted && ej.acts() && throwing(trees.get(i)))) continue;
            fix[i] = true;
            if (ahead == null) ahead = new Fx.Eff();
            ahead.add(ei);
        }
        return fix;
    }

    //can it throw: what comes after it must not have happened then
    private boolean throwing(Tree t) {

        boolean[] hit = {false};
        new com.sun.source.util.TreeScanner<Void, Void>() {
            @Override
            public Void visitArrayAccess(ArrayAccessTree x, Void v) {
                hit[0] = true;
                return null;
            }

            @Override
            public Void visitBinary(BinaryTree x, Void v) {
                if ((x.getKind() == Tree.Kind.DIVIDE || x.getKind() == Tree.Kind.REMAINDER) && !Model.isFloating(m.type(x))) hit[0] = true;
                return super.visitBinary(x, v);
            }

            @Override
            public Void visitMethodInvocation(MethodInvocationTree x, Void v) {
                hit[0] = true;
                return null;
            }

            @Override
            public Void visitLambdaExpression(LambdaExpressionTree x, Void v) { return null; }
        }.scan(t, null);
        return hit[0];
    }

    private final Set<String> temps = new HashSet<>();

    Ex fix(Ex e) {

        if (temps.contains(e.s)) return e;
        String n = temp("v");
        temps.add(n);
        String g = e.untyped() ? Model.prim(e.t.getKind()) : e.go;
        if (g == null || g.equals("nil")) return e;
        line(n + " := " + typed(e, g));
        return new Ex(n, Ex.PRIMARY, e.t, g).with(n, Ex.PRIMARY, g);
    }

    //---- conversions

    //the text with exactly this Go type
    String typed(Ex e, String g) {

        if (e.go == null || g.equals(e.go)) return e.s;
        if (e.untyped()) {
            if (e.go.equals("untyped float") && g.equals("float64")) return e.s;
            if (e.go.equals("untyped rune") && g.equals("int32")) return e.s;
            if (e.go.equals("untyped int") && g.equals("int")) return e.s;
            if (g.equals("float64") && e.s.matches("-?\\d+")) return e.s + ".0";
        }
        if (g.equals("float64") || g.equals("float32") || g.equals("byte") || g.startsWith("int") || g.startsWith("uint")) return g + "(" + e.s + ")";
        return e.s;
    }

    Ex num(Ex e, TypeKind to) {

        String g = Model.prim(to);
        TypeMirror t = m.types.getPrimitiveType(to);
        boolean fp = to == TypeKind.DOUBLE || to == TypeKind.FLOAT;
        if (to == TypeKind.BOOLEAN) return e;
        if ("byte".equals(e.go) && e.value instanceof Byte x && to != TypeKind.BYTE) return num(Ex.literal((int) x, m.types.getPrimitiveType(TypeKind.INT)), to);
        if (e.konst() && e.value != null) {
            Object v = Ex.cast(e.value, to);
            if (to == TypeKind.BYTE && ((Number) v).intValue() < 0) {
                Ex r = new Ex("byte(" + (((Number) v).intValue() & 255) + ")", Ex.PRIMARY, t, "byte");
                r.value = v;
                return r;
            }
            if (!Ex.same(e.exact, v) || !fp && e.go.equals("untyped float")) return Ex.literal(v, t);
            if (e.untyped() || g.equals(e.go)) {
                Ex r = e.as(t);
                r.value = v;
                return r;
            }
            Ex r = new Ex(g + "(" + e.s + ")", Ex.PRIMARY, t, g);
            r.value = v;
            r.exact = Ex.exactOf(v);
            r.typed = true;
            return r;
        }
        if (g.equals(e.go)) return e.as(t);
        boolean fromFp = "float64".equals(e.go) || "float32".equals(e.go);
        if (fromFp && !fp) {
            String k = switch (to) {
                case INT -> "I";
                case LONG -> "L";
                case CHAR -> "C";
                case SHORT -> "S";
                default -> "B";
            };
            if (e.go.equals("float32")) return new Ex(k.equals("I") || k.equals("L") || k.equals("C") ? "jrt.F2" + k + "(" + e.s + ")" : "jrt.D2" + k + "(float64(" + e.s + "))", Ex.PRIMARY, t, g);
            return new Ex("jrt.D2" + k + "(" + e.s + ")", Ex.PRIMARY, t, g);
        }
        if ("byte".equals(e.go)) return new Ex(g + "(int8(" + e.s + "))", Ex.PRIMARY, t, g);
        return new Ex(g + "(" + e.s + ")", Ex.PRIMARY, t, g);
    }

    //a Go byte as the signed one it is in Java
    private static String signed(Ex e) { return "int8(" + (e.value instanceof Number x ? "" + x.byteValue() : e.s) + ")"; }

    Ex nil(TypeMirror to) {

        String g = m.goType(to);
        if (g.equals("string")) return new Ex("jrt.NullString", Ex.PRIMARY, to, g);
        if (Model.isBox(to)) return new Ex(g + "{}", Ex.PRIMARY, to, g);
        if (Model.bound(to) != null && Model.bound(to).getKind() == TypeKind.TYPEVAR) {
            u.helper("nullOf");
            return new Ex("nullOf[" + g + "]()", Ex.PRIMARY, to, g);
        }
        return new Ex("nil", Ex.PRIMARY, to, "nil");
    }

    Ex unbox(Ex e) {
        TypeMirror p = m.unboxed(e.t);
        return Model.isPrim(e.t) ? e : new Ex(e.at(Ex.PRIMARY) + ".Unbox()", Ex.PRIMARY, p, Model.prim(p.getKind()));
    }

    Ex conv(Ex e, TypeMirror to) { return conv(e, to, false); }

    //assignment conversion. loose: a jrt parameter of type Object, which takes nulls of any shape
    Ex conv(Ex e, TypeMirror to0, boolean loose) {

        TypeMirror to = Model.bound(to0), from = Model.bound(e.t);
        if (to == null) to = m.elements.getTypeElement("java.lang.Object").asType();
        if (to.getKind() == TypeKind.VOID || from == null) return e;
        if (from.getKind() == TypeKind.NULL) return nil(to);
        if (Model.isPrim(to)) {
            if (Model.isPrim(from)) return num(e, to.getKind());
            if (!Model.isBox(from)) throw no(null, "unboxing " + from);
            return num(unbox(e), to.getKind());
        }
        String g = m.goType(to);
        if (Model.isPrim(from)) {
            if (Model.isBox(to)) {
                Ex p = num(e, m.unboxed(to).getKind());
                String c = Model.BOX.get(Model.qn(to));
                String text = p.go.equals("byte") ? signed(p) : p.s;
                return new Ex("jrt." + c + "_valueOf(" + text + ")", Ex.PRIMARY, to, g).nn();
            }
            if (g.equals("any")) {
                String p = Model.prim(from.getKind());
                return new Ex(p.equals("byte") ? signed(e) : typed(e, p), p.equals(e.go) ? e.prec : Ex.PRIMARY, to, loose ? "loose" : "any?" + p).nn();
            }
            TypeElement box = m.types.boxedClass((PrimitiveType) from);
            if (to.getKind() == TypeKind.TYPEVAR) return conv(e, box.asType(), loose);
            throw no(null, "boxing " + from + " to " + to);
        }
        if (g.equals(e.go)) {
            Ex r = e.as(to);
            return r;
        }
        if (g.equals("any")) {
            if (open(from)) return new Ex(raw(e), Ex.PRIMARY, to, "any");
            if (loose || e.nonNull || "any".equals(e.go)) return new Ex(e.s, e.prec, to, "any?" + e.go).nn();
            return new Ex("jrt.Obj(" + e.s + ")", Ex.PRIMARY, to, "any");
        }
        if (g.equals("string") && !"string".equals(e.go)) {
            if ("any".equals(e.go)) return new Ex("jrt.CastString(" + e.s + ")", Ex.PRIMARY, to, g);
            return new Ex(e.at(Ex.PRIMARY) + ".ToString()", Ex.PRIMARY, to, g).nn();
        }
        if (g.equals("[]any") && from instanceof ArrayType) {
            u.helper("toObjects");
            u.warn("a copy of " + e.s + " as an Object[]");
            return new Ex("toObjects(" + e.s + ")", Ex.PRIMARY, to, g);
        }
        TypeElement te = Model.el(to), fe = Model.el(from);
        if (m.isFunc(to)) {
            if (m.isFunc(from)) return e.as(to);
            ExecutableElement sam = m.implementationOf(fe, m.method(te));
            if (sam == null) throw no(null, from + " as " + to);
            return new Ex(e.at(Ex.PRIMARY) + "." + m.member(sam), Ex.PRIMARY, to, g).nn();
        }
        if (te != null && fe != null) {
            if (g.equals("*jrt.Throwable") && m.isOurs(fe)) return new Ex(e.at(Ex.PRIMARY) + ".AsThrowable()", Ex.PRIMARY, to, g).nn();
            if (m.isOurs(te) && te.getKind() == ElementKind.INTERFACE && open(from)) {
                u.helper("cast");
                return new Ex("cast[" + g + "](" + raw(e) + ")", Ex.PRIMARY, to, g);
            }
            if (m.family.has(fe) && !fe.equals(te) && m.family.under(fe, te)) {
                Ex r = new Ex(e.at(Ex.PRIMARY) + ".As_" + m.typeName(te) + "()", Ex.PRIMARY, to, g);
                r.nonNull = e.nonNull;
                return r;
            }
            if (m.isOurs(te) && te.getKind() == ElementKind.INTERFACE && fe.getKind() != ElementKind.INTERFACE && !e.nonNull) {
                u.helper("orNil");
                return new Ex("orNil[" + g + "](" + e.s + ")", Ex.PRIMARY, to, g);
            }
            String a = Model.qn(to), b = Model.qn(from);
            if (a.equals("java.util.Collection") && Model.SET.contains(b)) return loose ? e : new Ex("jrt.Set_asCollection(" + e.s + ")", Ex.PRIMARY, to, g);
            if (Model.LIST.contains(a) && Model.LIST.contains(b) && !loose && ((DeclaredType) to).getTypeArguments().size() == 1 && ((DeclaredType) from).getTypeArguments().size() == 1) {
                TypeMirror x = ((DeclaredType) from).getTypeArguments().get(0), y = ((DeclaredType) to).getTypeArguments().get(0);
                String el = conv(new Ex("x", Ex.PRIMARY, x, m.goType(x)), y).s;
                return new Ex("jrt.List_view[" + m.goType(y) + "](" + e.s + ", func(x " + m.goType(x) + ") " + m.goType(y) + " { return " + el + " })", Ex.PRIMARY, to, g);
            }
        }
        return e.as(to);
    }

    //---- expressions

    Ex expr(Tree t) {

        try {
            return expr0(t);
        }
        catch (Model.Unsupported e) {
            if (e.at == null) e.at = t;
            throw e;
        }
    }

    Ex to(Tree t, TypeMirror type) {

        try {
            return conv(expr(t), type);
        }
        catch (Model.Unsupported e) {
            if (e.at == null) e.at = t;
            throw e;
        }
    }

    String go(TypeMirror t) { return m.goType(t); }

    Ex plain(String s, int prec, TypeMirror t) { return new Ex(s, prec, t, go(t)); }

    private Ex expr0(Tree t) {

        switch (t.getKind()) {
            case PARENTHESIZED: return expr(((ParenthesizedTree) t).getExpression());
            case INT_LITERAL, LONG_LITERAL, FLOAT_LITERAL, DOUBLE_LITERAL, BOOLEAN_LITERAL, CHAR_LITERAL, STRING_LITERAL, NULL_LITERAL: return literal((LiteralTree) t);
            case IDENTIFIER: return identifier((IdentifierTree) t);
            case MEMBER_SELECT: return select((MemberSelectTree) t);
            case ARRAY_ACCESS: {
                ArrayAccessTree a = (ArrayAccessTree) t;
                List<Ex> p = ordered(List.of(a.getExpression(), a.getIndex()), List.of(() -> expr(a.getExpression()), () -> index(a.getIndex())));
                return plain(p.get(0).at(Ex.PRIMARY) + "[" + p.get(1).s + "]", Ex.PRIMARY, m.type(t));
            }
            case METHOD_INVOCATION: return invoke((MethodInvocationTree) t);
            case NEW_CLASS: return create((NewClassTree) t);
            case NEW_ARRAY: return array((NewArrayTree) t, m.type(t));
            case LAMBDA_EXPRESSION: return lambda((LambdaExpressionTree) t);
            case MEMBER_REFERENCE: return reference((MemberReferenceTree) t);
            case CONDITIONAL_EXPRESSION: return conditional((ConditionalExpressionTree) t);
            case TYPE_CAST: return cast((TypeCastTree) t);
            case INSTANCE_OF: return instance((InstanceOfTree) t);
            case ASSIGNMENT: {
                ExpressionTree v = Model.strip(((AssignmentTree) t).getVariable());
                if (!simple(v)) {
                    String l = hold(v);
                    Ex x = fix(to(((AssignmentTree) t).getExpression(), m.type(v)));
                    line(l + " = " + x.s);
                    return x;
                }
                assign((AssignmentTree) t, true);
                return expr(v);
            }
            case UNARY_MINUS, UNARY_PLUS, BITWISE_COMPLEMENT, LOGICAL_COMPLEMENT: return unary((UnaryTree) t);
            case PREFIX_INCREMENT, PREFIX_DECREMENT, POSTFIX_INCREMENT, POSTFIX_DECREMENT: return step((UnaryTree) t);
            case CONDITIONAL_AND, CONDITIONAL_OR: return shortCircuit((BinaryTree) t);
            default:
        }
        if (t instanceof BinaryTree b) return binary(b);
        if (t instanceof CompoundAssignmentTree c) {
            ExpressionTree v = Model.strip(c.getVariable());
            if (!simple(v)) {
                String l = hold(v);
                compoundOn(l, c);
                return plain(l, Ex.PRIMARY, m.type(v));
            }
            compound(c);
            return expr(v);
        }
        throw no(t, t.getKind().toString());
    }

    boolean simple(Tree t) {

        if (t instanceof ParenthesizedTree p) return simple(p.getExpression());
        if (t instanceof IdentifierTree) return true;
        if (t instanceof LiteralTree) return true;
        if (t instanceof MemberSelectTree s) return Model.isStatic(m.element(t)) || simple(s.getExpression());
        if (t instanceof ArrayAccessTree a) return simple(a.getExpression()) && simple(a.getIndex());
        return false;
    }

    Ex index(Tree t) {
        Ex e = expr(t);
        if (Model.isBox(e.t)) e = unbox(e);
        return "byte".equals(e.go) ? num(e, TypeKind.INT) : e;
    }

    private Ex literal(LiteralTree t) {

        Object v = t.getValue();
        if (v == null) return new Ex("nil", Ex.PRIMARY, m.types.getNullType(), "nil");
        TypeMirror type = m.type(t);
        if (v instanceof Double || v instanceof Integer || v instanceof Long) {
            String s = u.text(t).replace("_", "").replaceAll("[lL]$", "");
            boolean hex = s.startsWith("0x") || s.startsWith("0X");
            if (v instanceof Double) {
                s = s.replaceAll("[dDfF]$", "").replace("E", "e");
                if (s.endsWith(".")) s += "0";
                if (s.startsWith(".")) s = "0" + s;
                if (s.matches("\\d+")) s += ".0";
                if (!s.matches("[0-9.]+(e[-+]?\\d+)?")) return Ex.literal(v, type);
                Ex e = new Ex(s, Ex.PRIMARY, type, "untyped float");
                e.value = v;
                e.exact = Ex.Q.of(new BigDecimal(s));
                return e;
            }
            if (hex && ((Number) v).longValue() >= 0) {
                Ex e = new Ex(s, Ex.PRIMARY, type, "untyped int");
                e.value = v;
                e.exact = Ex.exactOf(v);
                return e;
            }
        }
        return Ex.literal(v, type);
    }

    static boolean goConst(Object v) { return v instanceof String || v instanceof Boolean || v != null && Ex.exactOf(v) != null; }

    Ex variable(VariableElement e, String text, TypeMirror t) {

        String g = go(t);
        Ex x = new Ex(text, Ex.PRIMARY, t, g);
        Object v = e.getConstantValue();
        if (Model.isField(e) && Model.isStatic(e) && goConst(v)) {
            x.value = v;
            if (v instanceof String) x.nonNull = true;
            else if (!(v instanceof Boolean)) {
                x.exact = Ex.exactOf(v);
                x.typed = true;
                if (!m.isOurs(e)) {
                    x.opaque = true;
                    if (text.equals("jrt.Math_PI") || text.equals("jrt.Math_E")) {
                        x = new Ex(text, Ex.PRIMARY, t, "untyped float");
                        x.value = v;
                        x.exact = Ex.Q.of(new BigDecimal(v.toString()));
                    }
                    else if (v instanceof Double) x = keep(new Ex(text, Ex.PRIMARY, t, "untyped float"), x);
                }
            }
        }
        if (e.getKind() == ElementKind.ENUM_CONSTANT) x.nonNull = true;
        if (!x.nonNull && !Model.isPrim(t) && m.nulls.never(e)) x.nonNull = true;
        return x;
    }

    private Ex keep(Ex x, Ex o) {
        x.value = o.value;
        x.exact = o.exact;
        x.opaque = true;
        return x;
    }

    //from the current receiver out to the object that owns e
    String path(Element e) {

        TypeElement owner = Model.typeOf(e);
        TypeElement c = cls;
        String s = self;
        while (c != null && !m.types.isSubtype(m.types.erasure(c.asType()), m.types.erasure(owner.asType()))) {
            s += ".Outer";
            c = Model.typeOf(c.getEnclosingElement());
        }
        if (s == null || c == null) throw no(null, "no receiver for " + e);
        return Model.isField(e) ? s + m.family.chain(c, owner) : s;
    }

    private Ex identifier(IdentifierTree t) {

        String n = t.getName().toString();
        Element e = m.element(t);
        TypeMirror type = m.type(t);
        if (n.equals("this")) return plain(self, Ex.PRIMARY, type).nn();
        if (n.equals("super")) return plain(self + ".Super", Ex.PRIMARY, type).nn();
        if (Model.isLocal(e)) {
            String c = captured.get(e);
            if (c != null) return variable((VariableElement) e, self + "." + c, e.asType());
            if (ints.contains(e)) return new Ex(name(e), Ex.PRIMARY, type, "int");
            return variable((VariableElement) e, name(e), e.asType());
        }
        if (Model.isField(e)) {
            if (Model.isStatic(e)) return field((VariableElement) e, type);
            return variable((VariableElement) e, path(e) + "." + m.member(e), type);
        }
        throw no(t, "name " + n);
    }

    private Ex field(VariableElement e, TypeMirror type) {

        if (!m.isOurs(e)) return variable(e, m.jdkName(e), type);
        String local = statics.get(e);
        if (local != null) return variable(e, local, type);
        TypeElement c = (TypeElement) e.getEnclosingElement();
        return variable(e, u.ref(c) + m.member(e), type);
    }

    final Map<Element, String> statics = new HashMap<>();   //statics a class initialiser is still building

    private Ex select(MemberSelectTree t) {

        String n = t.getIdentifier().toString();
        TypeMirror type = m.type(t);
        if (n.equals("class")) return u.classLiteral(m.type(t.getExpression()), type);
        if (n.equals("length") && m.type(t.getExpression()) instanceof ArrayType) return new Ex("len(" + expr(t.getExpression()).s + ")", Ex.PRIMARY, type, "int");
        Element e = m.element(t);
        if (n.equals("this")) {
            String s = self;
            for (TypeElement c = cls; !c.equals(Model.el(type)); c = Model.typeOf(c.getEnclosingElement())) s += ".Outer";
            return plain(s, Ex.PRIMARY, type).nn();
        }
        if (Model.isField(e)) {
            if (Model.isStatic(e)) return field((VariableElement) e, type);
            return variable((VariableElement) e, member(expr(t.getExpression()), e), type);
        }
        throw no(t, "selection of " + t);
    }

    //a field or method of an object, which may sit in the part of it that is a superclass
    String member(Ex on, Element e) { return on.at(Ex.PRIMARY) + (Model.isField(e) ? m.family.chain(Model.el(on.t), Model.typeOf(e)) : "") + "." + m.member(e); }

    private boolean open(TypeMirror t) { return m.family.extended(Model.el(Model.bound(t))); }

    //an object as Go's any, whatever part of it the pointer is
    private String raw(Ex e) { return open(e.t) ? e.at(Ex.PRIMARY) + ".Raw()" : e.s; }

    //---- operators

    private Ex unary(UnaryTree t) {

        Ex e = expr(t.getExpression());
        if (t.getKind() == Tree.Kind.LOGICAL_COMPLEMENT) {
            if (Model.isBox(e.t)) e = unbox(e);
            return m.strict || Model.strip(t.getExpression()) instanceof BinaryTree ? new Ex("!" + e.at(Ex.UNARY), Ex.UNARY, m.type(t), "bool").opposite(e.s, e.prec) : e.negated();
        }
        TypeMirror type = m.type(t);
        if (Model.isBox(e.t)) e = unbox(e);
        String was = e.go;
        if (!was.equals("int")) e = num(e, type.getKind());
        if (t.getKind() == Tree.Kind.UNARY_PLUS) return e;
        String op = t.getKind() == Tree.Kind.UNARY_MINUS ? "-" : "^";
        if (e.konst() && !e.opaque) {
            Object v = op.equals("-") ? e.value instanceof Double d ? (Object) (-d) : e.value instanceof Float f ? (Object) (-f) : e.value instanceof Long l ? (Object) (-l) : (Object) (-(Integer) e.value)
                    : e.value instanceof Long l ? (Object) (~l) : (Object) (~(Integer) e.value);
            Ex.Q q = op.equals("-") ? e.exact.neg() : e.exact.neg().sub(Ex.Q.of(1));
            if (!Ex.same(q, v) || e.s.startsWith("-")) return Ex.literal(v, type);
            Ex r = new Ex(op + e.at(Ex.UNARY), Ex.UNARY, type, e.go);
            r.value = v;
            r.exact = q;
            r.typed = e.typed;
            return r;
        }
        if (e.konst()) return Ex.literal(op.equals("-") ? Ex.calc("*", e.value, Ex.cast(-1, type.getKind())) : null, type);
        if (was.equals("int")) e = num(e, TypeKind.INT);
        return new Ex(op + (e.s.startsWith("-") || e.s.startsWith("^") ? "(" + e.s + ")" : e.at(Ex.UNARY)), Ex.UNARY, type, e.go);
    }

    private Ex step(UnaryTree t) {

        ExpressionTree v = Model.strip(t.getExpression());
        boolean up = t.getKind() == Tree.Kind.PREFIX_INCREMENT || t.getKind() == Tree.Kind.POSTFIX_INCREMENT;
        boolean before = t.getKind() == Tree.Kind.PREFIX_INCREMENT || t.getKind() == Tree.Kind.PREFIX_DECREMENT;
        Ex e = simple(v) ? expr(v) : plain(hold(v), Ex.PRIMARY, m.type(v));
        if (!Model.isPrim(e.t)) {
            Ex was = before ? e : fix(e);
            TypeMirror p = m.unboxed(e.t);
            line(e.s + " = " + conv(num(arith(up ? "+" : "-", was, Ex.literal(1, m.types.getPrimitiveType(TypeKind.INT)), m.types.getPrimitiveType(promoted(p, null))), p.getKind()), e.t).s);
            return was;
        }
        String s = e.s + (up ? "++" : "--");
        if (before) {
            line(s);
            return e;
        }
        if (post != null && statement != null && simple(v) && later(v)) {
            post.add(s);
            return e;
        }
        String n = temp(v instanceof IdentifierTree ? "at" : "v");
        temps.add(n);
        line(n + " := " + e.s);
        line(s);
        return new Ex(n, Ex.PRIMARY, e.t, e.go);
    }

    //can x++ wait until after the statement: nothing else in it looks at x
    private boolean later(ExpressionTree v) {

        Element x = m.element(v);
        //a statement that throws has done its x++, and a field or a try shows it
        if (x == null || v instanceof ArrayAccessTree || Model.isField(x) || trying()) return false;
        int[] seen = {0};
        new com.sun.source.util.TreeScanner<Void, Void>() {
            @Override
            public Void visitIdentifier(IdentifierTree i, Void p) {
                if (x.equals(m.element(i))) seen[0]++;
                return null;
            }

            @Override
            public Void visitMemberSelect(MemberSelectTree s, Void p) {
                if (x.equals(m.element(s))) seen[0]++;
                return super.visitMemberSelect(s, p);
            }
        }.scan(statement, null);
        return seen[0] == 1;
    }

    static String op(Tree.Kind k) {
        return switch (k) {
            case PLUS, PLUS_ASSIGNMENT -> "+";
            case MINUS, MINUS_ASSIGNMENT -> "-";
            case MULTIPLY, MULTIPLY_ASSIGNMENT -> "*";
            case DIVIDE, DIVIDE_ASSIGNMENT -> "/";
            case REMAINDER, REMAINDER_ASSIGNMENT -> "%";
            case AND, AND_ASSIGNMENT -> "&";
            case OR, OR_ASSIGNMENT -> "|";
            case XOR, XOR_ASSIGNMENT -> "^";
            case LEFT_SHIFT, LEFT_SHIFT_ASSIGNMENT -> "<<";
            case RIGHT_SHIFT, RIGHT_SHIFT_ASSIGNMENT -> ">>";
            case UNSIGNED_RIGHT_SHIFT, UNSIGNED_RIGHT_SHIFT_ASSIGNMENT -> ">>>";
            case EQUAL_TO -> "==";
            case NOT_EQUAL_TO -> "!=";
            case LESS_THAN -> "<";
            case LESS_THAN_EQUAL -> "<=";
            case GREATER_THAN -> ">";
            case GREATER_THAN_EQUAL -> ">=";
            default -> throw new Model.Unsupported(null, "operator " + k);
        };
    }

    TypeKind promoted(TypeMirror a, TypeMirror b) {

        TypeKind x = m.unboxed(a).getKind(), y = b == null ? TypeKind.INT : m.unboxed(b).getKind();
        for (TypeKind k : new TypeKind[]{TypeKind.DOUBLE, TypeKind.FLOAT, TypeKind.LONG}) if (x == k || y == k) return k;
        return x == TypeKind.BOOLEAN ? x : TypeKind.INT;
    }

    private Ex binary(BinaryTree t) {

        String op = op(t.getKind());
        TypeMirror type = m.type(t);
        if (op.equals("+") && Model.isString(type)) return concat(t);
        ExpressionTree l = t.getLeftOperand(), r = t.getRightOperand();
        List<Ex> p = ordered(List.of(l, r), List.of(() -> expr(l), () -> expr(r)));
        Ex a = p.get(0), b = p.get(1);
        boolean eq = op.equals("==") || op.equals("!=");
        if (eq && !(Model.isPrim(a.t) || Model.isPrim(b.t))) return same(a, b, op, type);
        return arith(op, a, b, type);
    }

    Ex arith(String op, Ex a, Ex b, TypeMirror type) {

        if (Model.isBox(a.t)) a = unbox(a);
        if (Model.isBox(b.t)) b = unbox(b);
        if (op.equals("<<") || op.equals(">>") || op.equals(">>>")) return shift(op, a, b, type);
        TypeKind k = promoted(a.t, b.t);
        boolean cmp = "== != < <= > >=".contains(op) && !op.equals("=");
        if (k == TypeKind.BOOLEAN) {
            if (op.equals("^")) op = "!=";
            if (op.equals("&") || op.equals("|")) {
                String o = op.equals("&") ? "&&" : "||";
                int pr = op.equals("&") ? Ex.AND : Ex.OR;
                if (!pure(b)) {
                    String f = op.equals("&") ? "both" : "eitherOne";
                    u.helper(f);
                    return new Ex(f + "(" + a.s + ", " + b.s + ")", Ex.PRIMARY, type, "bool");
                }
                return new Ex(a.at(pr) + " " + o + " " + b.at(pr + 1), pr, type, "bool");
            }
            return new Ex(a.at(Ex.CMP + 1) + " " + op + " " + b.at(Ex.CMP + 1), Ex.CMP, type, "bool");
        }
        if (cmp && chars(a, b)) return compare(a, op, b, type);
        boolean wide = k == TypeKind.INT && (a.go.equals("int") || b.go.equals("int"));
        String g = Model.prim(k);
        if (wide) {
            boolean both = (a.go.equals("int") || a.untyped()) && (b.go.equals("int") || b.untyped()), fits = cmp || op.equals("+") || op.equals("-") || (op.equals("/") || op.equals("%")) && b.untyped();
            if (both && fits) g = "int";
            else wide = false;
        }
        if (!wide) {
            a = num(a, k);
            b = num(b, k);
        }
        boolean fp = k == TypeKind.DOUBLE || k == TypeKind.FLOAT;
        if (!fp && (op.equals("/") || op.equals("%")) && b.konst() && b.exact.n().signum() == 0) {
            //Go won't compile it, Java throws
            u.helper("hidden");
            b = new Ex("hidden[" + g + "](0)", Ex.PRIMARY, b.t, g);
        }
        if (a.konst() && b.konst()) {
            if (cmp) return compare(a, op, b, type);
            Object v = Ex.calc(op, a.value, b.value);
            if (v == null) throw no(null, "constant " + a.s + " " + op + " " + b.s);
            if (fp && !a.go.contains("float") && !b.go.contains("float")) {
                //Go would divide them as integers
                boolean plain = a.s.matches("-?\\d+");
                Ex c = new Ex(plain ? a.s + ".0" : g + "(" + a.s + ")", Ex.PRIMARY, a.t, plain ? "untyped float" : g);
                c.typed = !plain;
                c.exact = plain ? a.exact : Ex.exactOf(Ex.cast(a.value, k));
                c.value = a.value;
                a = c;
            }
            Ex.Q q = a.opaque || b.opaque ? null : Ex.goCalc(op, a.exact, b.exact, fp);
            boolean ty = !a.untyped() || !b.untyped();
            if (q == null || !Ex.same(q, v)) return Ex.literal(v, type);
            int pr = "*/%&".contains(op) ? Ex.MUL : Ex.ADD;
            String kind = !a.untyped() ? a.go : !b.untyped() ? b.go : a.go.equals("untyped float") || b.go.equals("untyped float") ? "untyped float" : a.go.equals("untyped rune") || b.go.equals("untyped rune") ? "untyped rune" : "untyped int";
            Ex e = new Ex(a.at(pr) + " " + op + " " + b.at(pr + 1), pr, type, kind);
            e.value = v;
            e.exact = ty ? Ex.exactOf(v) : q;
            e.typed = ty;
            return e.exact == null ? Ex.literal(v, type) : e;
        }
        if (cmp) return compare(a, op, b, type);
        if (op.equals("%") && fp) return new Ex("jrt.Mod_" + (k == TypeKind.DOUBLE ? "double" : "float") + "(" + a.s + ", " + b.s + ")", Ex.PRIMARY, type, g);
        int pr = "*/%&".contains(op) ? Ex.MUL : Ex.ADD;
        String right = b.at(pr + 1);
        return new Ex(a.at(pr) + " " + op + " " + (right.startsWith("-") ? "(" + right + ")" : right), pr, type, g);
    }

    private Ex compare(Ex a, String op, Ex b, TypeMirror type) {
        String l = a.at(Ex.CMP + 1), r = b.at(Ex.CMP + 1);
        Ex e = new Ex(l + " " + op + " " + r, Ex.CMP, type, "bool");
        return op.equals("==") || op.equals("!=") ? e.opposite(l + (op.equals("==") ? " != " : " == ") + r, Ex.CMP) : e;
    }

    private static boolean chars(Ex a, Ex b) {
        boolean x = "uint16".equals(a.go), y = "uint16".equals(b.go);
        return x && y || x && fitsChar(b) || y && fitsChar(a);
    }

    private static boolean fitsChar(Ex e) {
        if (!e.konst() || !e.untyped() || e.go.equals("untyped float") || !e.exact.whole()) return false;
        return e.exact.n().signum() >= 0 && e.exact.n().bitLength() <= 16;
    }

    private boolean pure(Ex b) { return !b.s.contains("(") && !b.s.contains("["); }

    private Ex shift(String op, Ex a, Ex b, TypeMirror type) {

        boolean lng = type.getKind() == TypeKind.LONG;
        a = num(a, type.getKind());
        b = num(b, TypeKind.INT);
        if (a.konst() && b.konst()) {
            long x = ((Number) a.value).longValue();
            int n = ((Number) b.value).intValue();
            Object v = lng ? (Object) (op.equals("<<") ? x << n : op.equals(">>") ? x >> n : x >>> n) : (Object) (op.equals("<<") ? (int) x << n : op.equals(">>") ? (int) x >> n : (int) x >>> n);
            return Ex.literal(v, type);
        }
        String g = lng ? "int64" : "int32";
        int limit = lng ? 64 : 32;
        String f = op.equals("<<") ? "Shl_" : op.equals(">>") ? "Shr_" : "Ushr_";
        if (b.konst()) {
            int n = ((Number) b.value).intValue() & limit - 1;
            if (op.equals(">>>")) return new Ex(g + "(u" + g + "(" + a.s + ") >> " + n + ")", Ex.PRIMARY, type, g);
            return new Ex(a.at(Ex.MUL) + " " + op + " " + n, Ex.MUL, type, g);
        }
        return new Ex("jrt." + f + (lng ? "long" : "int") + "(" + a.s + ", " + (lng ? num(b, TypeKind.LONG) : b).s + ")", Ex.PRIMARY, type, g);
    }

    //== and != on references
    private Ex same(Ex a, Ex b, String op, TypeMirror type) {

        if (a.t.getKind() == TypeKind.NULL) {
            Ex x = a;
            a = b;
            b = x;
        }
        if (b.t.getKind() == TypeKind.NULL) {
            if (a.t.getKind() == TypeKind.NULL) return new Ex(op.equals("==") ? "true" : "false", Ex.PRIMARY, type, "bool");
            if (Model.isBox(a.t)) {
                Ex has = new Ex(a.at(Ex.PRIMARY) + ".Ok", Ex.PRIMARY, type, "bool").opposite("!" + a.at(Ex.PRIMARY) + ".Ok", Ex.UNARY);
                return op.equals("==") ? has.not : has;
            }
            if (Model.bound(a.t).getKind() == TypeKind.TYPEVAR) return new Ex((op.equals("==") ? "" : "!") + "jrt.IsNull(" + a.s + ")", Ex.UNARY, type, "bool");
            return compare(a, op, nil(a.t), type);
        }
        if (m.isFunc(a.t) || m.isFunc(b.t) || a.go.startsWith("[]") || b.go.startsWith("[]") || a.go.equals("any") && b.go.equals("any")) return new Ex((op.equals("==") ? "" : "!") + "jrt.Same(" + a.s + ", " + b.s + ")", Ex.UNARY, type, "bool");
        if ((open(a.t) || open(b.t)) && !a.go.equals(b.go)) return new Ex((op.equals("==") ? "" : "!") + "jrt.Same(" + a.s + ", " + b.s + ")", Ex.UNARY, type, "bool");
        if (Model.isString(a.t) || Model.isString(b.t)) u.warn("== on strings, which Go compares by value: " + a.s + " " + op + " " + b.s);
        return new Ex(a.at(Ex.CMP + 1) + " " + op + " " + b.at(Ex.CMP + 1), Ex.CMP, type, "bool");
    }

    private Ex shortCircuit(BinaryTree t) {

        boolean and = t.getKind() == Tree.Kind.CONDITIONAL_AND;
        int pr = and ? Ex.AND : Ex.OR;
        TypeMirror type = m.type(t);
        Ex a = expr(t.getLeftOperand());
        if (Model.isBox(a.t)) a = unbox(a);
        int mark = out.length();
        List<String> keep = post;
        post = null;
        Ex b = expr(t.getRightOperand());
        if (Model.isBox(b.t)) b = unbox(b);
        post = keep;
        if (out.length() == mark) return new Ex(a.at(pr) + (and ? " && " : " || ") + b.at(pr + 1), pr, type, "bool");
        String late = cut(mark), ok = temp("ok");
        line(ok + " := " + a.s);
        line("if " + (and ? "" : "!") + ok + " {");
        out.append(deeper(late));
        line("\t" + ok + " = " + b.s);
        line("}");
        return new Ex(ok, Ex.PRIMARY, type, "bool");
    }

    private void parts(Tree t, List<Tree> into) {

        if (t instanceof ParenthesizedTree p && Model.isString(m.type(p)) && Model.strip(p) instanceof BinaryTree) t = Model.strip(p);
        if (t instanceof BinaryTree b && b.getKind() == Tree.Kind.PLUS && Model.isString(m.type(b))) {
            parts(b.getLeftOperand(), into);
            parts(b.getRightOperand(), into);
        }
        else into.add(t);
    }

    private Ex concat(BinaryTree t) {

        List<Tree> ts = new ArrayList<>();
        parts(t, ts);
        List<Supplier<Ex>> ps = new ArrayList<>();
        for (Tree x : ts) ps.add(() -> string(expr(x)));
        List<Ex> r = ordered(ts, ps);
        StringBuilder b = new StringBuilder();
        for (int i = 0; i < r.size(); i++) {
            boolean fresh = i > 0 && !m.strict && !inline && u.line(ts.get(i)) > u.endLine(ts.get(i - 1));
            b.append(i == 0 ? "" : fresh ? " +\n" + tabs() + "\t" : " + ").append(r.get(i).at(Ex.ADD));
        }
        return new Ex(b.toString(), Ex.ADD, m.type(t), "string").nn();
    }

    //as string concatenation prints it
    Ex string(Ex e) {

        TypeMirror str = m.elements.getTypeElement("java.lang.String").asType();
        if (e.value != null && !(e.value instanceof String) && (m.strict || fold || !e.s.matches(".*[A-Za-z_]{2}.*") || e.value instanceof Boolean)) return Ex.literal(String.valueOf(e.value), str);
        String s;
        TypeMirror t = Model.bound(e.t);
        if (Model.isString(t)) s = e.nonNull ? null : "Str(" + e.s + ")";
        else if (!Model.isPrim(t)) s = "Str_Object(" + e.s + ")";
        else s = switch (t.getKind()) {
            case DOUBLE -> "Str_double(" + e.s + ")";
            case FLOAT -> "Str_float(" + e.s + ")";
            case LONG -> "Str_long(" + e.s + ")";
            case CHAR -> "Str_char(" + e.s + ")";
            case BOOLEAN -> "Str_boolean(" + e.s + ")";
            default -> "Str_int(" + num(e, TypeKind.INT).s + ")";
        };
        if (s == null) return e;
        return new Ex("jrt." + s, Ex.PRIMARY, str, "string").nn();
    }

    //---- ? :

    //both sides may run: no calls, nothing that can throw
    boolean cheap(Tree t, int[] left) {

        if (--left[0] < 0) return false;
        t = t instanceof ExpressionTree x ? Model.strip(x) : t;
        if (t instanceof LiteralTree) return true;
        if (t instanceof IdentifierTree || t instanceof MemberSelectTree) {
            Element e = m.element(t);
            if (t instanceof IdentifierTree i && i.getName().contentEquals("this")) return true;
            if (!(e instanceof VariableElement)) return false;
            if (Model.isLocal(e) || Model.isStatic(e)) return true;
            if (t instanceof IdentifierTree) return true;
            Element of = m.element(((MemberSelectTree) t).getExpression());
            if (Model.isField(e) && Model.isLocal(of) && m.nulls.never(of)) return true;
            return Model.isField(e) && of != null && ((MemberSelectTree) t).getExpression() instanceof IdentifierTree i && i.getName().contentEquals("this");
        }
        if (t instanceof UnaryTree v && !Fx.isStep(t)) return prims(v.getExpression()) && cheap(v.getExpression(), left);
        if (t instanceof BinaryTree b) {
            TypeMirror k = m.type(b);
            if (Model.isString(k) || !prims(b.getLeftOperand()) || !prims(b.getRightOperand())) return false;
            if ((b.getKind() == Tree.Kind.DIVIDE || b.getKind() == Tree.Kind.REMAINDER) && !(Model.isFloating(k) && b.getKind() == Tree.Kind.DIVIDE)) return false;
            return cheap(b.getLeftOperand(), left) && cheap(b.getRightOperand(), left);
        }
        return false;
    }

    private boolean prims(Tree t) { return Model.isPrim(m.type(t)); }

    boolean cheap(ConditionalExpressionTree t) {

        TypeMirror type = m.type(t);
        for (Tree x : List.of(t.getTrueExpression(), t.getFalseExpression())) {
            TypeMirror a = m.type(x);
            if (Model.isPrim(type) && Model.isBox(a) || !cheap(x, new int[]{6})) return false;
        }
        return true;
    }

    private Ex conditional(ConditionalExpressionTree t) {

        TypeMirror type = m.type(t);
        if (cheap(t)) {
            Ex c = condition(t.getCondition());
            Ex a = to(t.getTrueExpression(), type), b = to(t.getFalseExpression(), type);
            String g = go(type), ga = a.go.equals("nil") ? g : a.go, gb = b.go.equals("nil") ? g : b.go;
            boolean clear = (ga.equals(g) || a.untyped()) && (gb.equals(g) || b.untyped()) && !(a.untyped() && b.untyped()) || a.untyped() && b.untyped() && g.equals("float64") && (ga.equals("untyped float") || gb.equals("untyped float"));
            if ((a.s.equals("nil") || b.s.equals("nil")) || !clear) return either(c, a, b, "[" + g + "]", type);
            return either(c, a, b, "", type);
        }
        if (inline) {
            int mark = out.length();
            indent++;
            choose(t.getTrueExpression(), type, x -> line("return " + x.s));
            String yes = cut(mark);
            indent--;
            String c = condition(t.getCondition()).s;
            indent++;
            choose(t.getFalseExpression(), type, x -> line("return " + x.s));
            String no = cut(mark);
            indent--;
            boolean nested = Model.strip(t.getFalseExpression()) instanceof ConditionalExpressionTree f && !cheap(f);
            Ex e = plain("func() " + go(type) + " {\n" + tabs() + "\tif " + c + " {\n" + deeper(yes) + tabs() + "\t}\n" + no + (nested ? tabs() + "\tpanic(\"unreachable\")\n" : "") + tabs() + "}()", Ex.PRIMARY, type);
            e.nonNull = m.nulls.never(t);
            return e;
        }
        String n = temp(hint == null ? "v" : clean(hint));
        hint = null;
        temps.add(n);
        line("var " + n + " " + go(type));
        choose(t, type, e -> fill(n, go(type), e));
        Ex e = plain(n, Ex.PRIMARY, type);
        e.nonNull = m.nulls.never(t);
        return e;
    }

    private Ex either(Ex c, Ex a, Ex b, String args, TypeMirror type) {
        u.helper("either");
        Ex e = plain("either" + args + "(" + c.s + ", " + a.s + ", " + b.s + ")", Ex.PRIMARY, type);
        e.nonNull = a.nonNull && b.nonNull;
        return e;
    }

    Ex condition(Tree t) {
        Ex c = expr(t);
        return Model.isBox(c.t) ? unbox(c) : c;
    }

    //n = e, for an n just declared with var
    void fill(String n, String g, Ex e) {
        boolean zero = e.s.equals(zero(g)) || e.s.equals("nil") || g.equals("string") && e.s.equals("\"\"") || g.equals("bool") && e.s.equals("false") || g.equals("float64") && e.s.matches("0(\\.0)?") && e.konst();
        if (!zero) line(n + " = " + e.s);
    }

    static String zero(String g) { return g.equals("int32") || g.equals("int64") ? "0" : g.startsWith("jrt.") ? g + "{}" : "\0"; }

    interface Sink {
        void put(Ex e);
    }

    //if c { put(a) } else { put(b) }, each with its own lines
    void choose(ExpressionTree t0, TypeMirror type, Sink put) {

        ExpressionTree t = Model.strip(t0);
        if (!(t instanceof ConditionalExpressionTree c) || cheap(c)) {
            put.put(to(t, type));
            return;
        }
        List<String> keep = post;
        post = null;
        Ex on = condition(c.getCondition());
        int mark = out.length();
        indent++;
        choose(c.getTrueExpression(), type, put);
        indent--;
        String yes = cut(mark);
        if (yes.isEmpty()) {
            int m1 = out.length();
            indent++;
            choose(c.getFalseExpression(), type, put);
            indent--;
            String no = cut(m1);
            if (no.isEmpty()) {
                if (eff(c.getCondition()).acts()) line("_ = " + on.s);
            }
            else {
                line("if " + on.negated().s + " {");
                out.append(no);
                line("}");
            }
            post = keep;
            return;
        }
        line("if " + on.s + " {");
        out.append(yes);
        otherwise(() -> choose(c.getFalseExpression(), type, put));
        post = keep;
    }

    //else branch, "else if" when it is one bare if
    void otherwise(Runnable body) {

        int mark = out.length();
        body.run();
        String s = cut(mark);
        if (s.isEmpty()) {
            line("}");
            return;
        }
        if (s.startsWith(tabs() + "if ") && oneIf(s)) line("} else " + s.substring(indent, s.length() - 1));
        else {
            line("} else {");
            out.append(deeper(s));
            line("}");
        }
    }

    private boolean oneIf(String s) {

        String close = tabs() + "}";
        int at = 0, ends = 0;
        boolean raw = false;
        for (String l : s.split("\n")) {
            if (at > 0 && l.length() > indent && l.startsWith(tabs()) && l.charAt(indent) != '\t' && !l.startsWith(close)) return false;
            if (l.equals(close)) ends++;
            at++;
        }
        return ends == 1 && s.endsWith(close + "\n");
    }

    //---- casts

    private Ex cast(TypeCastTree t) {

        TypeMirror to = m.type(t.getType());
        Ex e = expr(t.getExpression());
        TypeMirror from = Model.bound(e.t);
        if (from.getKind() == TypeKind.NULL) return conv(e, to);
        if (Model.isPrim(to)) {
            if (Model.isPrim(from)) return num(e, to.getKind());
            if (Model.isBox(from)) return num(unbox(e), to.getKind());
            return new Ex("jrt.CastBox[" + boxed(to) + "](" + e.s + ").Unbox()", Ex.PRIMARY, to, go(to));
        }
        if (Model.isPrim(from)) return conv(e, to);
        String g = go(to), q = Model.qn(to);
        if (g.equals(e.go) || g.equals("any") || g.equals("[]any") && from instanceof ArrayType || m.isFunc(to)) return conv(e, to);
        if (g.equals("string")) return new Ex("jrt.CastString(" + e.s + ")", Ex.PRIMARY, to, g);
        if (Model.isBox(to)) return new Ex("jrt.CastBox[" + boxed(m.unboxed(to)) + "](" + e.s + ")", Ex.PRIMARY, to, g);
        if (e.go.startsWith("*jrt.") && g.equals(e.go)) return e.as(to);
        if (m.isThrowable(to) && e.go.equals("*jrt.Throwable")) return new Ex(e.at(Ex.PRIMARY) + ".Self.(" + g + ")", Ex.PRIMARY, to, g);
        TypeElement te = Model.el(to), fe = Model.el(from);
        if (m.family.has(te) && (fe == null || !m.family.under(fe, te)) || open(from) && m.isOurs(te) && te.getKind() == ElementKind.INTERFACE) {
            if (m.family.extended(te)) return new Ex(u.ref(te) + m.typeName(te) + "_of(" + raw(e) + ")", Ex.PRIMARY, to, g);
            u.helper("cast");
            return new Ex("cast[" + g + "](" + raw(e) + ")", Ex.PRIMARY, to, g);
        }
        if (m.family.has(te)) return conv(e, to);
        String kind = Model.MAP.contains(q) ? "Map" : Model.LIST.contains(q) ? "List" : Model.SET.contains(q) ? "Set" : null;
        if (kind != null) {
            boolean wild = ((DeclaredType) to).getTypeArguments().stream().allMatch(a -> a instanceof WildcardType);
            return new Ex("jrt." + kind + (wild ? "_wild(" : "_cast" + m.args((DeclaredType) to, 1) + "(") + e.s + ")", Ex.PRIMARY, to, g);
        }
        if (!e.go.startsWith("any") && !isInterface(from)) return e.as(to);
        u.helper("cast");
        return new Ex("cast[" + g + "](" + e.s + ")", Ex.PRIMARY, to, g);
    }

    private static String boxed(TypeMirror p) { return p.getKind() == TypeKind.BYTE ? "int8" : Model.prim(p.getKind()); }
    private boolean isInterface(TypeMirror t) { return Model.el(t) != null && Model.el(t).getKind() == ElementKind.INTERFACE && m.isOurs(Model.el(t)); }

    private Ex instance(InstanceOfTree t) {

        Ex e = expr(t.getExpression());
        TypeMirror to = m.type(t.getType()), type = m.type(t);
        String q = Model.qn(to), s;
        if (q.equals("java.lang.Number")) s = "jrt.IsNumber(" + e.s + ")";
        else if (Model.isBox(to)) s = "jrt.Is[" + boxed(m.unboxed(to)) + "](" + e.s + ")";
        else if (Model.MAP.contains(q)) s = "jrt.Map_is(" + e.s + ")";
        else if (q.equals("java.util.Collection")) s = "jrt.Collection_is(" + e.s + ")";
        else if (Model.LIST.contains(q)) s = "jrt.List_is(" + e.s + ")";
        else if (Model.SET.contains(q)) s = "jrt.Set_is(" + e.s + ")";
        else if (m.isThrowable(to)) s = e.at(Ex.PRIMARY) + ".Is(" + u.exceptionClass(Model.el(to)) + ")";
        else if (m.types.isSubtype(m.types.erasure(e.t), m.types.erasure(to)) && !e.go.startsWith("any")) return compare(e, "!=", nil(e.t), type);
        else if (m.family.extended(Model.el(to))) s = u.ref(Model.el(to)) + m.typeName(Model.el(to)) + "_is(" + raw(e) + ")";
        else if (!e.go.startsWith("any") && !isInterface(e.t) && !open(e.t)) return new Ex("false", Ex.PRIMARY, type, "bool");
        else s = "jrt.Is[" + go(to) + "](" + raw(e) + ")";
        return new Ex(s, Ex.PRIMARY, type, "bool");
    }

    //---- arrays

    Ex array(NewArrayTree t, TypeMirror type) {

        String g = go(type);
        if (t.getInitializers() != null) {
            TypeMirror c = ((ArrayType) type).getComponentType();
            List<? extends ExpressionTree> in = t.getInitializers();
            List<Supplier<Ex>> ps = new ArrayList<>();
            indent++;
            for (ExpressionTree x : in) ps.add(() -> x instanceof NewArrayTree a && a.getInitializers() != null ? array(a, c) : to(x, c));
            List<Ex> es;
            try {
                es = ordered(in, ps);
            }
            finally {
                indent--;
            }
            StringBuilder b = new StringBuilder(g).append('{');
            boolean broke = false;
            for (int i = 0; i < in.size(); i++) {
                boolean fresh = i == 0 ? u.line(in.get(0)) > u.line(t) && in.size() > 1 : u.line(in.get(i)) > u.endLine(in.get(i - 1));
                broke |= fresh;
                String s = es.get(i).s;
                if (in.get(i) instanceof NewArrayTree a && a.getInitializers() != null) s = s.substring(go(c).length());
                b.append(fresh ? (i == 0 ? "\n" : ",\n") + tabs() + "\t" : i == 0 ? "" : ", ").append(s);
            }
            if (broke) b.append(",\n").append(tabs());
            return new Ex(b.append('}').toString(), Ex.PRIMARY, type, g).nn();
        }
        List<? extends ExpressionTree> d = t.getDimensions();
        List<Supplier<Ex>> ps = new ArrayList<>();
        for (ExpressionTree x : d) ps.add(() -> index(x));
        List<Ex> n = ordered(d, ps);
        String el = g.substring(2 * d.size());
        boolean text = el.equals("string");
        if (d.size() == 1) {
            if (text) {
                u.helper("nulls");
                return new Ex("nulls(" + num(n.get(0), TypeKind.INT).s + ")", Ex.PRIMARY, type, g).nn();
            }
            return new Ex("make(" + g + ", " + n.get(0).s + ")", Ex.PRIMARY, type, g).nn();
        }
        if (text && d.size() == 2) {
            u.helper("nulls");
            u.helper("nulls2");
            return new Ex("nulls2(" + num(n.get(0), TypeKind.INT).s + ", " + num(n.get(1), TypeKind.INT).s + ")", Ex.PRIMARY, type, g).nn();
        }
        if (text || d.size() > 3) throw no(t, "new " + type + " of this shape");
        u.helper("array" + d.size());
        StringBuilder b = new StringBuilder("array" + d.size() + "[" + el + "](");
        for (int i = 0; i < n.size(); i++) b.append(i == 0 ? "" : ", ").append(num(n.get(i), TypeKind.INT).s);
        return new Ex(b.append(')').toString(), Ex.PRIMARY, type, g).nn();
    }

    //---- calls

    private static List<? extends TypeMirror> spread(ExecutableElement e, List<? extends TypeMirror> params, List<? extends ExpressionTree> args, Exprs x) {

        if (!e.isVarArgs()) return params;
        int n = params.size();
        TypeMirror last = params.get(n - 1);
        if (args.size() == n) {
            TypeMirror a = x.m.type(args.get(n - 1));
            if (a.getKind() == TypeKind.NULL || x.m.types.isAssignable(x.m.types.erasure(a), x.m.types.erasure(last))) return params;
        }
        List<TypeMirror> out = new ArrayList<>(params.subList(0, n - 1));
        while (out.size() < args.size()) out.add(((ArrayType) last).getComponentType());
        return out;
    }

    private Ex invoke(MethodInvocationTree t) {

        ExpressionTree sel = Model.strip(t.getMethodSelect());
        ExecutableElement e = (ExecutableElement) m.element(sel);
        ExecutableType mt = m.type(sel) instanceof ExecutableType x ? x : (ExecutableType) e.asType();
        List<? extends ExpressionTree> args = t.getArguments();
        List<? extends TypeMirror> ps = spread(e, mt.getParameterTypes(), args, this);
        boolean whole = e.isVarArgs() && ps == mt.getParameterTypes();
        ExpressionTree on0 = sel instanceof MemberSelectTree s && !Model.isStatic(e) ? s.getExpression() : null;
        //Limits.super.f(): the default method itself
        boolean theirs = on0 instanceof MemberSelectTree x && x.getIdentifier().contentEquals("super");
        up = on0 instanceof IdentifierTree x && x.getName().contentEquals("super");
        if (theirs && (Model.typeOf(e).getKind() != ElementKind.INTERFACE || !m.isOurs(e))) throw no(t, on0 + "." + e.getSimpleName());
        ExpressionTree on = theirs ? null : on0;
        boolean direct = up;
        boolean ours = m.isOurs(e);
        TypeMirror ret = m.type(t);

        List<Tree> trees = new ArrayList<>();
        List<Supplier<Ex>> parts = new ArrayList<>();
        if (on != null) {
            trees.add(on);
            parts.add(() -> expr(on));
        }
        DeclaredType recv = on != null && m.type(on) instanceof DeclaredType d ? d : null;
        for (int i = 0; i < args.size(); i++) {
            ExpressionTree a = args.get(i);
            boolean loose = !ours && loose(e, i);
            String called = ours && i < e.getParameters().size() && !(whole && i == args.size() - 1) ? e.getParameters().get(i).getSimpleName().toString() : null;
            TypeMirror p = Model.typeOf(e).getQualifiedName().contentEquals("java.util.Arrays") && go(ps.get(i)).equals("[]any") ? m.type(a) : key(e, i, ps.get(i), recv);
            trees.add(a);
            parts.add(() -> {
                try {
                    if (Model.strip(a) instanceof ConditionalExpressionTree && called != null && called.length() > 1 && !called.matches("arg\\d+")) hint = called;
                    Ex x = expr(a);
                    hint = null;
                    return conv(x, p, loose);
                }
                catch (Model.Unsupported x) {
                    if (x.at == null) x.at = a;
                    throw x;
                }
            });
        }
        List<Ex> r = ordered(trees, parts);
        Ex receiver = on == null ? null : r.get(0);
        List<String> texts = new ArrayList<>();
        for (int i = on == null ? 0 : 1; i < r.size(); i++) texts.add(r.get(i).s);
        if (whole) texts.set(texts.size() - 1, texts.get(texts.size() - 1) + "...");
        if (theirs) {
            texts.add(0, self);
            return done(e, u.ref(Model.typeOf(e)) + m.typeName(Model.typeOf(e)) + "_" + m.member(e) + "(" + String.join(", ", texts) + ")", ret, go(ret));
        }
        up = direct;
        Ex done = call(e, receiver, texts, ret, r.subList(on == null ? 0 : 1, r.size()));
        up = false;
        return done;
    }

    //a parameter written as Object (not a T that is one here): jrt sorts out nulls itself. Collections and arrays also go in as they are
    private boolean loose(ExecutableElement e, int i) {

        List<? extends VariableElement> l = e.getParameters();
        TypeMirror t = l.get(Math.min(i, l.size() - 1)).asType();
        if (e.isVarArgs() && i >= l.size() - 1) t = ((ArrayType) t).getComponentType();
        return t.getKind() != TypeKind.TYPEVAR;
    }

    //Map.get(Object) and friends take the key's own type in Go
    private TypeMirror key(ExecutableElement e, int i, TypeMirror p, DeclaredType recv) {

        if (recv == null || i != 0 || recv.getTypeArguments().isEmpty() || !Model.qn(p).equals("java.lang.Object")) return p;
        String q = Model.typeOf(e).getQualifiedName().toString(), n = e.getSimpleName().toString();
        if (!Model.LIST.contains(q) && !Model.MAP.contains(q) && !Model.SET.contains(q)) return p;
        if (!Set.of("get", "containsKey", "contains", "indexOf", "lastIndexOf", "remove", "getOrDefault").contains(n)) return p;
        TypeMirror k = Model.bound(recv.getTypeArguments().get(0));
        return k == null ? p : k;
    }

    private boolean up;         //super.f()

    static final Set<String> FIRST_ARG = Set.of("emptyList", "toList", "toSet", "reverseOrder", "naturalOrder", "emptySet", "empty");

    Ex call(ExecutableElement e, Ex on, List<String> args, TypeMirror ret, List<Ex> parts) {

        TypeElement c = (TypeElement) e.getEnclosingElement();
        String q = c.getQualifiedName().toString(), n = e.getSimpleName().toString(), all = String.join(", ", args);
        String g = go(ret);
        boolean ours = m.isOurs(c);
        if (ours) {
            if (e.getKind() == ElementKind.CONSTRUCTOR && m.family.has(c)) {
                List<String> a = u.lead(this, c);
                a.addAll(args);
                return new Ex(self + (c.equals(cls) ? "" : ".Super") + ".Init_" + m.overload(e) + "(" + String.join(", ", a) + ")", Ex.PRIMARY, ret, "");
            }
            if (e.getKind() == ElementKind.CONSTRUCTOR) {
                if (c.getKind() == ElementKind.ENUM) all = "name_, ordinal_" + (all.isEmpty() ? "" : ", " + all);
                else if (inner(c)) all = "outer" + (all.isEmpty() ? "" : ", " + all);
                return new Ex(m.ctor(e) + "(" + all + ")", Ex.PRIMARY, c.asType(), "*" + m.typeName(c)).nn();
            }
            if (Model.isStatic(e)) {
                if (c.getKind() == ElementKind.ENUM && (n.equals("values") || n.equals("valueOf"))) return new Ex(u.ref(c) + m.typeName(c) + "_" + n + "(" + all + ")", Ex.PRIMARY, ret, g).nn();
                return done(e, u.ref(c) + m.member(e) + "(" + all + ")", ret, g);
            }
            if (on == null) on = new Ex(path(e), Ex.PRIMARY, c.asType(), "*" + m.typeName(c));
            if (m.isFunc(c.asType())) return done(e, on.at(Ex.PRIMARY) + "(" + all + ")", ret, g);
            if (!e.getTypeParameters().isEmpty()) return done(e, u.ref(c) + m.typeName(c) + "_" + m.member(e) + "(" + on.s + (all.isEmpty() ? "" : ", ") + all + ")", ret, g);
            if (up) {
                if (!m.family.has(Model.el(on.t))) throw no(null, "super." + n);
                return new Ex(on.s + "." + (m.family.virtual(e) ? "Own_" : "") + m.member(e) + "(" + all + ")", Ex.PRIMARY, ret, g);
            }
            return done(e, on.at(Ex.PRIMARY) + "." + m.member(e) + "(" + all + ")", ret, g);
        }
        if (up) {
            if (n.equals("equals")) return new Ex("jrt.Same(" + self + ", " + all + ")", Ex.PRIMARY, ret, g);
            if (n.equals("hashCode")) return new Ex("jrt.IdentityHash(" + self + ")", Ex.PRIMARY, ret, g);
            throw no(null, "super." + n + " of " + q);
        }
        if (on == null && !Model.isStatic(e)) on = plain(path(e), Ex.PRIMARY, cls.asType()).nn();
        Ex short_ = plainGo(q, n, e, args, parts, ret, on);
        if (short_ != null) return short_;
        String name = m.jdkName(e);
        if (!Model.isStatic(e)) {
            if (Model.isString(on.t)) return new Ex("jrt.String_" + Character.toLowerCase(name.charAt(5)) + name.substring(6) + "(" + on.s + (all.isEmpty() ? "" : ", ") + all + ")", Ex.PRIMARY, ret, g).nn();
            if (name.startsWith("jrt.")) return new Ex(name.replaceFirst("\\(recv.*", "") + "(" + on.s + (all.isEmpty() ? "" : ", ") + all + ")", Ex.PRIMARY, ret, g);
            if (m.functional(c) && e.equals(m.method(c))) return new Ex(on.at(Ex.PRIMARY) + "(" + all + ")", Ex.PRIMARY, ret, g);
            String f = m.functional(c) && !c.getTypeParameters().isEmpty() ? "jrt." + c.getSimpleName() + "_" + Character.toLowerCase(name.charAt(5)) + name.substring(6)
                    : Model.function(on.go.contains("jrt.") && !on.go.startsWith("any") ? on.go : m.goType(on.t), name.substring(5));
            Ex r = new Ex(f != null ? f + "(" + on.s + (all.isEmpty() ? "" : ", ") + all + ")" : on.at(Ex.PRIMARY) + name.substring(4) + "(" + all + ")", Ex.PRIMARY, ret, g);
            r.nonNull = n.equals("toString");
            return r;
        }
        String ta = "";
        if (ret instanceof DeclaredType d && !d.getTypeArguments().isEmpty() && !e.getTypeParameters().isEmpty()) {
            if (FIRST_ARG.contains(n) || n.equals("asList") && (args.isEmpty() || vague(d.getTypeArguments().get(0), parts))) ta = "[" + go(d.getTypeArguments().get(0)) + "]";
            else if (n.equals("emptyMap") || n.equals("singletonMap")) ta = m.args(d, 2);
            else if (n.equals("singletonList") || n.equals("singleton")) ta = m.args(d, 1);
        }
        Ex r = new Ex(name + ta + "(" + all + ")", Ex.PRIMARY, ret, g);
        r.nonNull = !(q.equals("java.lang.System") && n.equals("getenv"));
        return r;
    }

    private boolean vague(TypeMirror el, List<Ex> parts) {
        String g = go(el);
        if (g.equals("any") || isInterface(el) || m.isFunc(el)) return true;
        for (Ex p : parts) if (p.s.equals("nil")) return true;
        return false;
    }

    private Ex done(ExecutableElement e, String s, TypeMirror ret, String g) {
        Ex r = new Ex(s, Ex.PRIMARY, ret, g);
        r.nonNull = !Model.isPrim(ret) && m.nulls.never(e);
        return r;
    }

    //the few JDK calls that are exactly a Go one
    private Ex plainGo(String q, String n, ExecutableElement e, List<String> args, List<Ex> parts, TypeMirror ret, Ex on) {

        String g = go(ret);
        if (q.equals("java.lang.Math")) {
            TypeKind k = ret.getKind();
            if ((n.equals("max") || n.equals("min")) && k == TypeKind.DOUBLE) {
                //Go's own max is branchless and a third slower in the sims' loops
                if (m.strict) return null;
                u.helper("f" + n);
                return new Ex("f" + n + "(" + args.get(0) + ", " + args.get(1) + ")", Ex.PRIMARY, ret, g);
            }
            if ((n.equals("max") || n.equals("min")) && parts.size() == 2 && !(parts.get(0).konst() && parts.get(1).konst())) return new Ex(n + "(" + args.get(0) + ", " + args.get(1) + ")", Ex.PRIMARY, ret, g);
            String f = k != TypeKind.DOUBLE || parts.isEmpty() || parts.get(0).konst() ? null : switch (n) {
                case "abs" -> "Abs";
                case "sqrt" -> "Sqrt";
                case "floor" -> "Floor";
                case "ceil" -> "Ceil";
                default -> null;
            };
            return f == null ? null : new Ex("math." + f + "(" + args.get(0) + ")", Ex.PRIMARY, ret, g);
        }
        if (q.equals("java.lang.Double") && Model.isStatic(e) && n.equals("isNaN") && simpleText(args.get(0))) return new Ex(args.get(0) + " != " + args.get(0), Ex.CMP, ret, g);
        if (Model.isBox(c(e)) && !Model.isStatic(e) && n.endsWith("Value") && m.unboxed(c(e)) != null && m.unboxed(c(e)).toString().equals(n.substring(0, n.length() - 5))) return unbox(on);
        if (q.equals("java.lang.String")) {
            if (n.equals("equals") && !Model.isStatic(e)) {
                Ex b = parts.get(0);
                if (on.nonNull && "string".equals(b.go.replace("any?", ""))) return new Ex(on.at(Ex.CMP + 1) + " == " + b.at(Ex.CMP + 1), Ex.CMP, ret, g);
                if (b.nonNull && "string".equals(b.go.replace("any?", ""))) return new Ex("jrt.String_equals_String(" + on.s + ", " + b.s + ")", Ex.PRIMARY, ret, g);
            }
            return null;
        }
        if (on == null) return null;
        TypeElement oe = Model.el(Model.bound(on.t));
        if (oe != null && oe.getKind() == ElementKind.ENUM || q.equals("java.lang.Enum")) {
            if (n.equals("equals")) return new Ex(on.at(Ex.CMP + 1) + " == " + args.get(0), Ex.CMP, ret, g);
            if (n.equals("compareTo")) return new Ex("jrt.Compare(" + on.s + ", " + args.get(0) + ")", Ex.PRIMARY, ret, g);
            return new Ex(on.at(Ex.PRIMARY) + "." + Model.cap(n) + "(" + String.join(", ", args) + ")", Ex.PRIMARY, ret, g).nn();
        }
        if (q.equals("java.lang.Number")) return new Ex("jrt.Number_" + n + "(" + on.s + ")", Ex.PRIMARY, ret, g);
        if (q.equals("java.lang.Comparable")) return new Ex("jrt.Compare(" + on.s + ", " + args.get(0) + ")", Ex.PRIMARY, ret, g);
        if (n.equals("clone")) {
            if (m.family.has(Model.el(on.t))) throw no(null, "clone of a class that extends or is extended");
            if (on.t instanceof ArrayType) return new Ex("jrt.Array_clone(" + on.s + ")", Ex.PRIMARY, on.t, on.go).nn();
            u.helper("clone");
            return new Ex("clone(" + on.s + ")", Ex.PRIMARY, ret, go(cls.asType())).nn();
        }
        if (q.equals("java.lang.Object")) {
            switch (n) {
                case "toString": return new Ex("jrt.ToString(" + on.s + ")", Ex.PRIMARY, ret, g).nn();
                case "hashCode": return new Ex("jrt.HashCode(" + on.s + ")", Ex.PRIMARY, ret, g);
                case "equals": return new Ex("jrt.Equals(" + on.s + ", " + args.get(0) + ")", Ex.PRIMARY, ret, g);
                case "getClass": return new Ex("jrt.NewClass(jrt.ClassName(" + raw(on) + "), nil)", Ex.PRIMARY, ret, g).nn();
                default: throw no(null, "Object." + n);
            }
        }
        return null;
    }

    private static TypeMirror c(Element e) { return Model.typeOf(e).asType(); }
    private static boolean simpleText(String s) { return s.matches("[A-Za-z_][A-Za-z_0-9.]*"); }

    private Ex create(NewClassTree t) {

        if (t.getClassBody() != null) {
            TypeElement c = (TypeElement) m.element(t.getClassBody());
            if (!m.family.has(c)) return anonymous(t);
            u.local(t.getClassBody());
            return make(t, c.asType(), u.born(t.getClassBody()));
        }
        return make(t, m.type(t), (ExecutableElement) m.element(t));
    }

    //the constructor call of an enum constant that has a body: the enum's own constructor
    String made(NewClassTree t) {

        TypeElement sub = (TypeElement) m.element(t.getClassBody()), c = Model.el(sub.getSuperclass());
        for (Tree x : t.getClassBody().getMembers()) {
            if (!(x instanceof MethodTree y) || m.element(y).getKind() != ElementKind.CONSTRUCTOR) continue;
            MethodInvocationTree up = (MethodInvocationTree) ((ExpressionStatementTree) y.getBody().getStatements().get(0)).getExpression();
            return make(t, c.asType(), (ExecutableElement) m.element(up.getMethodSelect())).s;
        }
        throw no(t, "enum constant without a constructor");
    }

    private Ex make(NewClassTree t, TypeMirror type, ExecutableElement e) {

        TypeElement c = Model.el(type);
        ExecutableType mt = (ExecutableType) m.types.asMemberOf((DeclaredType) type, e);
        boolean ours = m.isOurs(c);
        List<? extends ExpressionTree> args = t.getArguments();
        List<? extends TypeMirror> ps = spread(e, mt.getParameterTypes(), args, this);
        boolean whole = e.isVarArgs() && ps == mt.getParameterTypes();
        List<Supplier<Ex>> parts = new ArrayList<>();
        for (int i = 0; i < args.size(); i++) {
            ExpressionTree a = args.get(i);
            TypeMirror p = ps.get(i);
            boolean loose = !ours && loose(e, i);
            parts.add(() -> {
                try {
                    return conv(expr(a), p, loose);
                }
                catch (Model.Unsupported x) {
                    if (x.at == null) x.at = a;
                    throw x;
                }
            });
        }
        List<String> s = new ArrayList<>();
        for (Ex x : ordered(args, parts)) s.add(x.s);
        if (whole) s.set(s.size() - 1, s.get(s.size() - 1) + "...");
        if (ours && m.family.has(c)) s.addAll(0, u.lead(this, c));
        else if (ours && inner(c)) s.add(0, outer(c));
        String name = ours ? m.ctor(e) : m.jdkName(e);
        if (type instanceof DeclaredType d && !d.getTypeArguments().isEmpty()) name += m.args(d, d.getTypeArguments().size());
        else if (Model.LIST.contains(Model.qn(type)) || Model.SET.contains(Model.qn(type))) name += "[any]";
        return new Ex(name + "(" + String.join(", ", s) + ")", Ex.PRIMARY, type, go(type)).nn();
    }

    static boolean inner(TypeElement c) { return c.getNestingKind() == NestingKind.MEMBER && !Model.isStatic(c) && c.getKind() == ElementKind.CLASS && Model.typeOf(c.getEnclosingElement()).getKind() != ElementKind.INTERFACE; }

    String outer(TypeElement c) {
        TypeElement want = Model.typeOf(c.getEnclosingElement());
        String s = self;
        for (TypeElement x = cls; !x.equals(want); x = Model.typeOf(x.getEnclosingElement())) s += ".Outer";
        return s;
    }

    //---- method references

    private Ex reference(MemberReferenceTree t) {

        if (t.getQualifierExpression() instanceof IdentifierTree i && i.getName().contentEquals("super")) throw no(t, "super::" + t.getName());
        DeclaredType target = (DeclaredType) m.type(t);
        Model.Sig sig = m.sig(target);
        ExecutableElement e = (ExecutableElement) m.element(t);
        String want = sig.text();
        TypeElement c = Model.typeOf(e);
        boolean ours = m.isOurs(c), typeName = m.element(t.getQualifierExpression()) instanceof TypeElement || t.getQualifierExpression() instanceof ArrayTypeTree;
        List<String> ps = new ArrayList<>();
        for (VariableElement p : e.getParameters()) ps.add(e.isVarArgs() ? "..." : go(p.asType()));
        boolean made = e.getKind() == ElementKind.CONSTRUCTOR;
        String ret = made ? go(c.asType()) : go(e.getReturnType()), own = "func(" + String.join(", ", ps) + ")" + (ret.isEmpty() ? "" : " " + ret);
        boolean generic = !c.getTypeParameters().isEmpty() || !e.getTypeParameters().isEmpty();
        List<String> lead = made && ours && m.family.has(c) ? u.lead(this, c) : made && ours && inner(c) ? new ArrayList<>(List.of(outer(c))) : List.of();
        if (!generic && ours && !inner(c) && lead.isEmpty()) {
            if (made && own.equals(want)) return new Ex(m.ctor(e), Ex.PRIMARY, target, want).nn();
            if (Model.isStatic(e) && own.equals(want)) return new Ex(u.ref(c) + m.member(e), Ex.PRIMARY, target, want).nn();
            if (!made && !Model.isStatic(e) && typeName && c.getKind() != ElementKind.INTERFACE) {
                ps.add(0, "*" + u.ref(c) + m.typeName(c));
                if (("func(" + String.join(", ", ps) + ")" + (ret.isEmpty() ? "" : " " + ret)).equals(want)) return new Ex("(*" + u.ref(c) + m.typeName(c) + ")." + m.member(e), Ex.PRIMARY, target, want).nn();
            }
        }
        if (Model.isStatic(e) && !ours && !generic && own.equals(want)) return new Ex(m.jdkName(e), Ex.PRIMARY, target, want).nn();
        Ex on = null;
        if (!made && !Model.isStatic(e) && !typeName) {
            on = expr(t.getQualifierExpression());
            if (m.isFunc(on.t)) return on.as(target);
            if (ours && !generic && own.equals(want)) return new Ex(on.at(Ex.PRIMARY) + "." + m.member(e), Ex.PRIMARY, target, want).nn();
            if (!simple(t.getQualifierExpression())) on = fix(on);
        }
        List<String> params = new ArrayList<>();
        List<Ex> given = new ArrayList<>();
        String[] pick = {"x", "y", "z", "w"};
        for (int i = 0; i < sig.params().size(); i++) {
            String n = pick[i];
            params.add(n + " " + sig.params().get(i));
            given.add(new Ex(n, Ex.PRIMARY, sig.paramTypes().get(i), sig.params().get(i)));
        }
        if (!made && !Model.isStatic(e) && typeName) on = given.remove(0);
        List<Ex> conv = new ArrayList<>();
        List<String> texts = new ArrayList<>();
        List<? extends TypeMirror> formal = on != null && Model.bound(on.t) instanceof DeclaredType d && !d.getTypeArguments().isEmpty() ? ((ExecutableType) m.types.asMemberOf(d, e)).getParameterTypes()
                : ((ExecutableType) e.asType()).getParameterTypes();
        for (int i = 0; i < given.size(); i++) {
            TypeMirror f = formal.get(i);
            Ex x = Model.bound(f).getKind() == TypeKind.TYPEVAR ? given.get(i) : conv(given.get(i), f, !ours);
            conv.add(x);
            texts.add(x.s);
        }
        TypeMirror back = made ? c.asType() : e.getReturnType();
        texts.addAll(0, lead);
        if (back.getKind() == TypeKind.TYPEVAR) back = sig.retType();
        Ex r = made ? new Ex((ours ? m.ctor(e) : m.jdkName(e)) + "(" + String.join(", ", texts) + ")", Ex.PRIMARY, back, go(back)) : call(e, on, texts, back, conv);
        boolean nothing = sig.ret().isEmpty();
        String body = nothing ? r.s : "return " + typed(conv(r, sig.retType()), sig.ret());
        return new Ex("func(" + String.join(", ", params) + ")" + (nothing ? "" : " " + sig.ret()) + " { " + body + " }", Ex.PRIMARY, target, want).nn();
    }
}
