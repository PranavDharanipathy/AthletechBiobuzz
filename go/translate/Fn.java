import com.sun.source.tree.*;
import com.sun.source.util.TreeScanner;
import java.util.*;
import java.util.function.Supplier;
import javax.lang.model.element.*;
import javax.lang.model.type.*;

//one function body: statements. Every statement method says whether Go sees it as ending the function
final class Fn extends Exprs {

    TypeMirror ret;             //null or void: nothing to return
    String bare = "return";     //what a plain return is (constructors return the object)
    private final Deque<Frame> frames = new ArrayDeque<>();
    private Trap trap;          //the closure a try body is in
    private int depth;
    private final Set<Element> hoisted = new HashSet<>();

    Fn(Model m, Unit u) { super(m, u); }

    private static final class Frame {
        final Tree tree;
        final String label;
        final boolean loop;
        final int depth;
        boolean broken, labelled;
        int at;                 //where its for or switch starts

        Frame(Tree tree, String label, boolean loop, int depth) {
            this.tree = tree;
            this.label = label;
            this.loop = loop;
            this.depth = depth;
        }
    }

    private static final class Trap {
        Trap outer;
        String value, flag;
        boolean returns, whole;                 //whole: the body always returns, no flag needed
        final List<Object[]> jumps = new ArrayList<>();
    }

    //---- blocks

    boolean body(Tree block) {
        List<? extends StatementTree> l = block instanceof BlockTree b ? b.getStatements() : List.of((StatementTree) block);
        boolean end = stmts(l, true);
        if (block instanceof BlockTree) u.rest(this, block, l);
        return end;
    }

    private boolean inner(StatementTree t, boolean tail) {

        Set<String> names = new HashSet<>(taken);   //temporaries of this block, free again after it
        indent++;
        boolean end;
        if (t instanceof BlockTree b) {
            end = stmts(b.getStatements(), tail);
            u.rest(this, b, b.getStatements());
        }
        else end = stmts(List.of(t), tail);
        indent--;
        taken.retainAll(names);
        return end;
    }

    boolean stmts(List<? extends StatementTree> l, boolean tail) {

        for (int i = 0; i < l.size(); i++) {
            StatementTree s = l.get(i);
            boolean more = i > 0 && s instanceof VariableTree a && l.get(i - 1) instanceof VariableTree b && u.start(a.getType()) == u.start(b.getType());
            if (!more) u.before(this, s, i == 0);
            int n = same(l, i);
            if (n == 0) n = together(l, i);
            boolean end;
            if (n > 1) {
                end = false;
                i += n - 1;
            }
            else end = stmt(s, tail && i == l.size() - 1);
            u.after(this, l.get(i));
            if (end) return true;
        }
        return false;
    }

    //if (!(x instanceof T)) return ..; T o = (T) x;
    private int same(List<? extends StatementTree> l, int i) {

        if (i + 1 >= l.size() || !(l.get(i) instanceof IfTree f) || f.getElseStatement() != null || !(l.get(i + 1) instanceof VariableTree v) || !(v.getInitializer() instanceof TypeCastTree c)) return 0;
        if (!(Model.strip(f.getCondition()) instanceof UnaryTree not) || not.getKind() != Tree.Kind.LOGICAL_COMPLEMENT || !(Model.strip(not.getExpression()) instanceof InstanceOfTree is) || completes(f.getThenStatement())) return 0;
        Element x = m.element(Model.strip(is.getExpression())), o = m.element(v);
        TypeMirror t = m.type(is.getType());
        if (!Model.isLocal(x) || !x.equals(m.element(Model.strip(c.getExpression()))) || !go(x.asType()).equals("any") || captured.containsKey(x) || !m.read.contains(o)) return 0;
        if (Model.el(t) == null || !m.isOurs(Model.el(t)) || Model.el(t).getKind() == ElementKind.INTERFACE || m.isThrowable(t) || !go(t).equals(go(o.asType())) || !go(t).equals(go(m.type(c)))) return 0;
        String ok = temp("ok");
        line(name(o) + ", " + ok + " := " + name(x) + ".(" + go(t) + ")");
        line("if !" + ok + " {");
        inner(f.getThenStatement(), false);
        line("}");
        return 2;
    }

    //double a = 0, b = 0; as one line. Returns how many it took
    private int together(List<? extends StatementTree> l, int i) {

        if (!(l.get(i) instanceof VariableTree a)) return 0;
        List<VariableTree> vs = new ArrayList<>();
        for (int j = i; j < l.size() && l.get(j) instanceof VariableTree v && u.start(v.getType()) == u.start(a.getType()) && go(m.element(v).asType()).equals(go(m.element(a).asType())); j++) vs.add(v);
        if (vs.size() < 2) return 0;
        String g = go(m.element(a).asType());
        List<String> n = new ArrayList<>(), e = new ArrayList<>();
        for (VariableTree v : vs) {
            if (hoisted.contains(m.element(v)) || !m.read.contains(m.element(v)) || (v.getInitializer() == null) != (a.getInitializer() == null)) return 0;
            n.add(name(m.element(v)));
        }
        if (a.getInitializer() == null) {
            line("var " + String.join(", ", n) + " " + g);
            return vs.size();
        }
        int length = 0;
        for (VariableTree v : vs) {
            ExpressionTree x = Model.strip(v.getInitializer());
            length += u.text(x).length();
            Fx.Eff f = eff(x);
            if (x instanceof ConditionalExpressionTree || x instanceof NewArrayTree || x instanceof LambdaExpressionTree || f.acts()) return 0;
            for (VariableTree w : vs) if (f.reads.contains(m.element(w))) return 0;
            if (x.getKind() == Tree.Kind.NULL_LITERAL) return 0;
        }
        if (length > 90) return 0;
        int mark = out.length();
        for (VariableTree v : vs) {
            Ex x = to(v.getInitializer(), m.element(v).asType());
            if (out.length() > mark || !fits(x, g)) {
                out.setLength(mark);
                return 0;
            }
            e.add(typed(x, g));
        }
        line(String.join(", ", n) + " := " + String.join(", ", e));
        return vs.size();
    }

    private boolean fits(Ex x, String g) { return x.untyped() || g.equals(x.go) || g.equals("int32") && "int".equals(x.go); }

    boolean stmt(StatementTree t, boolean tail) {

        try {
            return stmt0(t, tail, null);
        }
        catch (Model.Unsupported e) {
            if (e.at == null) e.at = t;
            throw e;
        }
    }

    private boolean stmt0(StatementTree t, boolean tail, String label) {

        switch (t.getKind()) {
            case BLOCK: {
                line("{");
                boolean end = inner(t, tail);
                line("}");
                return end;
            }
            case VARIABLE: declare((VariableTree) t); return false;
            case EXPRESSION_STATEMENT: run(((ExpressionStatementTree) t).getExpression()); return false;
            case IF: return when((IfTree) t, tail);
            case RETURN: return giveBack((ReturnTree) t, tail);
            case THROW: {
                line("panic(" + expr(((ThrowTree) t).getExpression()).s + ")");
                return true;
            }
            case BREAK: {
                Name n = ((BreakTree) t).getLabel();
                jump(find(n, false), "break", n != null);
                return false;
            }
            case CONTINUE: {
                Name n = ((ContinueTree) t).getLabel();
                jump(find(n, true), "continue", n != null);
                return false;
            }
            case LABELED_STATEMENT: {
                LabeledStatementTree l = (LabeledStatementTree) t;
                return stmt0(l.getStatement(), tail, l.getLabel().toString());
            }
            case FOR_LOOP: return loop((ForLoopTree) t, label);
            case WHILE_LOOP: return loop((WhileLoopTree) t, label);
            case DO_WHILE_LOOP: return loop((DoWhileLoopTree) t, label);
            case ENHANCED_FOR_LOOP: return loop((EnhancedForLoopTree) t, label);
            case SWITCH: return choice((SwitchTree) t, tail, label);
            case TRY: return attempt((TryTree) t, tail);
            case SYNCHRONIZED: {
                //the sims run the robot's code on one goroutine
                u.warn("synchronized left out");
                line("{");
                boolean end = inner(((SynchronizedTree) t).getBlock(), tail);
                line("}");
                return end;
            }
            case ASSERT: {
                AssertTree a = (AssertTree) t;
                line("if " + condition(a.getCondition()).negated().s + " {");
                indent++;
                line("panic(jrt.NewAssertionError(" + (a.getDetail() == null ? "nil" : conv(expr(a.getDetail()), m.elements.getTypeElement("java.lang.Object").asType()).s) + "))");
                indent--;
                line("}");
                return false;
            }
            case EMPTY_STATEMENT: return false;
            case CLASS: {
                u.local((ClassTree) t);
                return false;
            }
            default: throw no(t, t.getKind().toString());
        }
    }

    @Override
    boolean trying() { return trap != null; }

    //runs with x++ allowed after it
    private void settle(Tree t, Runnable r) {

        List<String> keep = post;
        Tree was = statement;
        post = new ArrayList<>();
        statement = t;
        r.run();
        for (String s : post) line(s);
        post = keep;
        statement = was;
    }

    //---- variables and assignments

    private void declare(VariableTree v) {

        Element e = m.element(v);
        TypeMirror t = e.asType();
        String n = name(e), g = go(t);
        ExpressionTree in = v.getInitializer();
        if (hoisted.contains(e)) {
            if (in != null) settle(v, () -> line(n + " = " + to(in, t).s));
            return;
        }
        if (in == null) line("var " + n + " " + g);
        else if (Model.strip(in) instanceof ConditionalExpressionTree c && !cheap(c)) {
            ExpressionTree no = Model.strip(c.getFalseExpression());
            if (cheap(no, new int[]{4}) && !(no instanceof ConditionalExpressionTree) && !m.fx.clash(eff(no), eff(c.getCondition())) && no.getKind() != Tree.Kind.NULL_LITERAL && !(Model.isPrim(t) && !Model.isPrim(m.type(no)))) {
                begin(n, g, to(no, t));
                line("if " + condition(c.getCondition()).s + " {");
                indent++;
                choose(c.getTrueExpression(), t, x -> line(n + " = " + x.s));
                indent--;
                line("}");
            }
            else {
                line("var " + n + " " + g);
                choose(c, t, x -> fill(n, g, x));
            }
        }
        else settle(v, () -> begin(n, g, in instanceof NewArrayTree a ? array(a, t) : to(in, t)));
        if (!m.read.contains(e)) line("_ = " + n);
    }

    private void begin(String n, String g, Ex x) {

        if (x.s.equals("nil") || x.s.equals(zero(g))) line("var " + n + " " + g);
        else if (fits(x, g)) line(n + " := " + typed(x, g));
        else line("var " + n + " " + g + " = " + x.s);
    }

    //an assignment target, its parts evaluated in order with what follows
    private record Place(List<Tree> trees, List<Supplier<Ex>> parts, java.util.function.Function<List<Ex>, String> text) {}

    private Place place(ExpressionTree v) {

        if (v instanceof ArrayAccessTree a) return new Place(List.of(a.getExpression(), a.getIndex()), List.of(() -> expr(a.getExpression()), () -> index(a.getIndex())), r -> r.get(0).at(Ex.PRIMARY) + "[" + r.get(1).s + "]");
        Element e = m.element(v);
        if (v instanceof MemberSelectTree s && !Model.isStatic(e)) return new Place(List.of(s.getExpression()), List.of(() -> expr(s.getExpression())), r -> member(r.get(0), e));
        return new Place(List.of(), List.of(), r -> expr(v).s);
    }

    //the target with everything in it evaluated once, now
    @Override
    String hold(ExpressionTree v) {

        Place p = place(v);
        List<Ex> r = new ArrayList<>();
        for (Ex x : ordered(p.trees, p.parts)) r.add(x.konst() ? x : fix(x));
        return p.text.apply(r);
    }

    @Override
    void compoundOn(String l, CompoundAssignmentTree t) {

        TypeMirror type = m.type(t.getVariable()), other = m.type(t.getExpression());
        String op = op(t.getKind());
        Ex old = fix(new Ex(l, Ex.PRIMARY, type, go(type)));
        Ex b = expr(t.getExpression());
        if (Model.isString(type)) line(l + " = " + string(old).s + " + " + string(b).at(Ex.ADD));
        else if (type.getKind() == TypeKind.BOOLEAN) line(l + " = " + arith(op, old, simple(t.getExpression()) ? b : fix(b), type).s);
        else {
            TypeMirror w = m.types.getPrimitiveType(op.contains("<") || op.contains(">") ? promoted(type, null) : promoted(type, other));
            line(l + " = " + conv(num(arith(op, old, b, w), m.unboxed(type).getKind()), type).s);
        }
    }

    private static boolean constant(Ex x) { return x.konst() || x.value != null || x.s.equals("nil") || x.s.matches("jrt\\.[A-Za-z_]+(\\{\\})?"); }

    @Override
    void assign(AssignmentTree t, boolean asValue) {

        ExpressionTree v = Model.strip(t.getVariable()), in = Model.strip(t.getExpression());
        TypeMirror type = m.type(v);
        if (in instanceof AssignmentTree) {
            List<ExpressionTree> to = new ArrayList<>(List.of(v));
            while (in instanceof AssignmentTree a) {
                to.add(Model.strip(a.getVariable()));
                in = Model.strip(a.getExpression());
            }
            if (!to.stream().allMatch(this::simple)) {
                List<String> l = new ArrayList<>();
                for (ExpressionTree x : to) l.add(hold(x));
                Ex x = expr(in);
                for (int i = to.size() - 1; i >= 0; i--) {
                    x = conv(x, m.type(to.get(i)));
                    if (!constant(x)) x = fix(x);
                    line(l.get(i) + " = " + x.s);
                }
                return;
            }
            ExpressionTree last = to.get(to.size() - 1);
            Ex x = to(in, m.type(last));
            List<String> l = new ArrayList<>(), r = new ArrayList<>();
            boolean even = constant(x);
            for (ExpressionTree p : to) {
                l.add(expr(p).s);
                r.add(even ? conv(x, m.type(p)).s : "");
            }
            if (even) line(String.join(", ", l) + " = " + String.join(", ", r));
            else {
                line(l.get(l.size() - 1) + " = " + x.s);
                for (int i = to.size() - 2; i >= 0; i--) line(l.get(i) + " = " + conv(expr(to.get(i + 1)), m.type(to.get(i))).s);
            }
            return;
        }
        ExpressionTree from = in;
        Place p = place(v);
        if (from instanceof ConditionalExpressionTree c && !cheap(c) && simple(v) && p.trees.stream().noneMatch(x -> m.fx.clash(eff(x), eff(c)))) {
            String l = p.text.apply(p.parts.stream().map(Supplier::get).toList());
            choose(c, type, x -> {
                if (!x.s.equals(l)) line(l + " = " + x.s);
            });
            return;
        }
        List<Tree> ts = new ArrayList<>(p.trees);
        List<Supplier<Ex>> ps = new ArrayList<>(p.parts);
        ts.add(from);
        ps.add(() -> from instanceof NewArrayTree a ? array(a, type) : to(from, type));
        List<Ex> r = ordered(ts, ps);
        line(p.text.apply(r) + " = " + r.get(r.size() - 1).s);
    }

    //does x op= y stay one Go statement, with x written (and evaluated) once
    private boolean inPlace(String op, ExpressionTree v, TypeMirror type, TypeMirror other) {

        if (Model.isString(type)) return m.nulls.never(v);
        if (!Model.isPrim(type) || type.getKind() == TypeKind.BOOLEAN || op.contains("<") || op.contains(">")) return false;
        boolean ring = "+-*&|^".contains(op) && !Model.isFloating(m.unboxed(other)) && !Model.isFloating(type);
        return (promoted(type, other) == type.getKind() || ring) && !(op.equals("%") && Model.isFloating(type));
    }

    @Override
    void compound(CompoundAssignmentTree t) {

        ExpressionTree v = Model.strip(t.getVariable());
        TypeMirror type = m.type(v), other = m.type(t.getExpression());
        String op = op(t.getKind());
        Place p = place(v);
        List<Tree> ts = new ArrayList<>(p.trees);
        List<Supplier<Ex>> ps = new ArrayList<>(p.parts);
        int at = ts.size();
        //the old value is read before the right side runs
        boolean held = m.fx.clash(eff(v), eff(t.getExpression()));
        if (!simple(v) && (held || !inPlace(op, v, type, other))) {
            compoundOn(hold(v), t);
            return;
        }
        if (held) {
            ts.add(v);
            ps.add(() -> expr(v));
        }
        ts.add(t.getExpression());
        ps.add(() -> expr(t.getExpression()));
        List<Ex> r = ordered(ts, ps);
        String l = p.text.apply(r);
        Ex b = r.get(r.size() - 1);
        Ex old = held ? r.get(at) : new Ex(l, Ex.PRIMARY, type, ints.contains(m.element(v)) ? "int" : go(type));
        if (Model.isString(type)) {
            Ex s = string(b);
            boolean safe = m.nulls.never(v);
            if (held || !safe) line(l + " = " + (safe ? old.s : "jrt.Str(" + old.s + ")") + " + " + s.at(Ex.ADD));
            else line(l + " += " + s.s);
            return;
        }
        TypeKind k = type.getKind();
        if (k == TypeKind.BOOLEAN) {
            if (Model.isBox(b.t)) b = unbox(b);
            if (op.equals("^")) line(l + " = " + old.s + " != " + b.at(Ex.CMP + 1));
            else {
                String o = op.equals("&") ? " && " : " || ";
                int pr = op.equals("&") ? Ex.AND : Ex.OR;
                boolean calls = b.s.contains("(") || b.s.contains("[");
                line(l + " = " + (calls ? b.at(pr) + o + old.s : old.s + o + b.at(pr + 1)));
            }
            return;
        }
        if (!Model.isPrim(type)) {
            TypeKind of = m.unboxed(type).getKind();
            TypeMirror w = m.types.getPrimitiveType(op.contains("<") || op.contains(">") ? promoted(type, null) : promoted(type, other));
            line(l + " = " + conv(num(arith(op, old, b, w), of), type).s);
            return;
        }
        boolean shift = op.contains("<") || op.contains(">");
        TypeKind wide = shift ? promoted(type, null) : promoted(type, other);
        boolean whole = !Model.isFloating(m.unboxed(other)) && !Model.isFloating(type), ring = "+-*&|^".contains(op) && whole;
        if (!held && !shift && (wide == k || ring) && !(op.equals("%") && Model.isFloating(type)) && !"int".equals(old.go)) {
            Ex x = num(Model.isBox(b.t) ? unbox(b) : b, k);
            line(l + " " + op + "= " + x.s);
            return;
        }
        if (!held && "int".equals(old.go) && b.untyped()) {
            line(l + " " + op + "= " + b.s);
            return;
        }
        Ex x = num(arith(op, old, b, m.types.getPrimitiveType(wide)), k);
        line(l + " = " + x.s);
    }

    private void run(ExpressionTree e0) {

        ExpressionTree e = Model.strip(e0);
        settle(e, () -> {
            if (e instanceof AssignmentTree a) assign(a, false);
            else if (e instanceof CompoundAssignmentTree c) compound(c);
            else if (Fx.isStep(e)) {
                ExpressionTree v = Model.strip(((UnaryTree) e).getExpression());
                Place p = place(v);
                boolean up = e.getKind() == Tree.Kind.PREFIX_INCREMENT || e.getKind() == Tree.Kind.POSTFIX_INCREMENT;
                String l = p.text.apply(ordered(p.trees, p.parts));
                if (!Model.isPrim(m.type(v))) line(l + " = " + conv(arith(up ? "+" : "-", unbox(plain(l, Ex.PRIMARY, m.type(v))), Ex.literal(1, m.types.getPrimitiveType(TypeKind.INT)), m.unboxed(m.type(v))), m.type(v)).s);
                else line(l + (up ? "++" : "--"));
            }
            else line(expr(e).s);
        });
    }

    //---- if, return

    private boolean when(IfTree t, boolean tail) {

        line("if " + condition(t.getCondition()).s + " {");
        boolean a = inner(t.getThenStatement(), tail);
        StatementTree e = t.getElseStatement();
        if (e == null) {
            line("}");
            return false;
        }
        boolean[] b = new boolean[1];
        otherwise(() -> {
            if (e instanceof BlockTree x) {
                b[0] = stmts(x.getStatements(), tail);
                u.rest(this, x, x.getStatements());
            }
            else b[0] = stmts(List.of(e), tail);
        });
        return a && b[0];
    }

    private boolean giveBack(ReturnTree t, boolean tail) {

        ExpressionTree e = t.getExpression();
        if (e == null) {
            back(null, tail);
            return true;
        }
        ExpressionTree x = Model.strip(e);
        if (ret == null || ret.getKind() == TypeKind.VOID) {
            run(x);
            back(null, tail);
            return true;
        }
        result(x, tail);
        return true;
    }

    //return x, a ? : as ifs
    private void result(ExpressionTree x, boolean tail) {

        while (x instanceof ConditionalExpressionTree c && !cheap(c)) {
            line("if " + condition(c.getCondition()).s + " {");
            indent++;
            choose(c.getTrueExpression(), ret, v -> back(v, false));
            indent--;
            line("}");
            x = Model.strip(c.getFalseExpression());
        }
        back(x instanceof NewArrayTree a ? array(a, ret) : to(x, ret), tail);
    }

    private void back(Ex v, boolean tail) {

        if (trap == null) {
            line(v == null ? bare : "return " + v.s);
            return;
        }
        trap.returns = true;
        if (v != null) line(trap.value + " = " + v.s);
        if (trap.flag != null) line(trap.flag + " = 1");
        if (!tail || trap.flag == null && v == null) line("return");
    }

    //---- jumps

    private Frame find(Name label, boolean loop) {

        for (Frame f : frames) if (label == null ? !loop || f.loop : label.contentEquals(f.label == null ? "" : f.label)) return f;
        throw no(null, "a break out of a labelled block that is no loop (" + label + ")");
    }

    private void jump(Frame f, String how, boolean named) {

        if (how.equals("break")) f.broken = true;
        if (f.depth == depth) {
            if (named) f.labelled = true;
            line(how + (named ? " " + f.label : ""));
            return;
        }
        int k = 0;
        for (int i = 0; i < trap.jumps.size(); i++) if (trap.jumps.get(i)[0] == f && trap.jumps.get(i)[1].equals(how)) k = i + 2;
        if (k == 0) {
            trap.jumps.add(new Object[]{f, how, named});
            k = trap.jumps.size() + 1;
        }
        line(trap.flag + " = " + k);
        line("return");
    }

    //---- loops

    private boolean assigned(Element e, Tree... in) {

        boolean[] hit = {false};
        for (Tree t : in) if (t != null) new TreeScanner<Void, Void>() {
            void see(ExpressionTree x) {
                if (e.equals(m.element(Model.strip(x)))) hit[0] = true;
            }

            @Override
            public Void visitAssignment(AssignmentTree x, Void v) {
                see(x.getVariable());
                return super.visitAssignment(x, v);
            }

            @Override
            public Void visitCompoundAssignment(CompoundAssignmentTree x, Void v) {
                see(x.getVariable());
                return super.visitCompoundAssignment(x, v);
            }

            @Override
            public Void visitUnary(UnaryTree x, Void v) {
                if (Fx.isStep(x)) see(x.getExpression());
                return super.visitUnary(x, v);
            }
        }.scan(t, null);
        return hit[0];
    }

    //an int or array expression that can't change while the loop runs
    private boolean steady(ExpressionTree t0, Tree body) {

        ExpressionTree t = Model.strip(t0);
        if (t instanceof LiteralTree) return true;
        if (t instanceof MemberSelectTree s && s.getIdentifier().contentEquals("length") && m.type(s.getExpression()) instanceof ArrayType) return steady(s.getExpression(), body);
        Element e = t instanceof IdentifierTree || t instanceof MemberSelectTree ? m.element(t) : null;
        if (!(e instanceof VariableElement v)) return false;
        if (v.getConstantValue() != null) return true;
        if (Model.isLocal(e)) return !assigned(e, body);
        if (!Model.isFinal(e)) return false;
        return Model.isStatic(e) || t instanceof IdentifierTree || steady(((MemberSelectTree) t).getExpression(), body);
    }

    private boolean hasLength(Tree t) {

        t = t instanceof ExpressionTree x ? Model.strip(x) : t;
        if (t instanceof MemberSelectTree s) return s.getIdentifier().contentEquals("length") && m.type(s.getExpression()) instanceof ArrayType;
        if (t instanceof BinaryTree b && (b.getKind() == Tree.Kind.PLUS || b.getKind() == Tree.Kind.MINUS)) {
            boolean l = hasLength(b.getLeftOperand()), r = hasLength(b.getRightOperand());
            return l && (r || b.getRightOperand() instanceof LiteralTree) || r && b.getLeftOperand() instanceof LiteralTree;
        }
        return false;
    }

    //is e only ever an array index (or index +- a number) in there
    private boolean onlyIndex(Element e, Tree body) {

        boolean[] ok = {true};
        new TreeScanner<Void, Void>() {
            boolean index(ExpressionTree x0) {
                ExpressionTree x = Model.strip(x0);
                if (x instanceof IdentifierTree) return e.equals(m.element(x));
                if (x instanceof BinaryTree b && (b.getKind() == Tree.Kind.PLUS || b.getKind() == Tree.Kind.MINUS) && b.getRightOperand() instanceof LiteralTree) return index(b.getLeftOperand());
                return false;
            }

            @Override
            public Void visitArrayAccess(ArrayAccessTree x, Void v) {
                scan(x.getExpression(), v);
                if (!index(x.getIndex())) scan(x.getIndex(), v);
                return null;
            }

            @Override
            public Void visitIdentifier(IdentifierTree x, Void v) {
                if (e.equals(m.element(x))) ok[0] = false;
                return null;
            }
        }.scan(body, null);
        return ok[0];
    }

    private Frame enter(Tree t, String label, boolean loop) {
        Frame f = new Frame(t, label, loop, depth);
        frames.push(f);
        return f;
    }

    private void open(Frame f, String s) {
        f.at = out.length();
        line(s);
    }

    private void leave(Frame f) {
        frames.pop();
        if (f.labelled) out.insert(f.at, tabs() + f.label + ":\n");
    }

    private boolean loop(ForLoopTree t, String label) {

        int mark = out.length();
        List<? extends StatementTree> in = t.getInitializer();
        List<? extends ExpressionStatementTree> up = t.getUpdate();
        StatementTree body = t.getStatement();
        ExpressionTree cond = t.getCondition() == null ? null : Model.strip(t.getCondition());
        VariableTree one = in.size() == 1 && in.get(0) instanceof VariableTree v && m.element(v).asType().getKind() == TypeKind.INT ? v : null;
        Element i = one == null ? null : m.element(one);
        if (i != null && cond instanceof BinaryTree c && up.size() == 1 && !assigned(i, body)) {
            boolean plus = up.get(0).getExpression().getKind() == Tree.Kind.POSTFIX_INCREMENT || up.get(0).getExpression().getKind() == Tree.Kind.PREFIX_INCREMENT;
            boolean mine = Model.strip(c.getLeftOperand()) instanceof IdentifierTree x && i.equals(m.element(x));
            boolean zero = one.getInitializer() instanceof LiteralTree l && Integer.valueOf(0).equals(l.getValue());
            ExpressionTree end = Model.strip(c.getRightOperand());
            if (plus && mine && zero && c.getKind() == Tree.Kind.LESS_THAN && m.type(end).getKind() == TypeKind.INT && steady(end, body)) {
                Frame f = enter(t, label, true);
                boolean used = m.read.contains(i) && uses(i, body);
                String over;
                if (end instanceof MemberSelectTree s && hasLength(end)) {
                    over = expr(s.getExpression()).s;
                    ints.add(i);
                }
                else {
                    Ex e = expr(end);
                    if (e.untyped() && onlyIndex(i, body)) {
                        over = e.s;
                        ints.add(i);
                    }
                    else over = typed(e, "int32");
                }
                open(f, "for " + (used ? name(i) + " := " : "") + "range " + over + " {");
                inner(body, false);
                line("}");
                leave(f);
                return false;
            }
            boolean step = Fx.isStep(up.get(0).getExpression()) || up.get(0).getExpression() instanceof CompoundAssignmentTree a && a.getExpression() instanceof LiteralTree;
            boolean start = one.getInitializer() instanceof LiteralTree || hasLength(one.getInitializer());
            if (step && start && (hasLength(end) && (mine || hasOnly(c.getLeftOperand(), i)) || hasLength(one.getInitializer()) && mine && end instanceof LiteralTree)) ints.add(i);
        }
        Frame f = enter(t, label, true);
        List<String> n = new ArrayList<>(), v = new ArrayList<>();
        String init = "";
        boolean vars = !in.isEmpty() && in.get(0) instanceof VariableTree;
        if (vars) {
            for (StatementTree s : in) {
                VariableTree x = (VariableTree) s;
                Element e = m.element(x);
                n.add(name(e));
                if (x.getInitializer() == null) throw no(x, "loop variable without a value");
                Ex y = to(x.getInitializer(), e.asType());
                String g = ints.contains(e) ? "int" : go(e.asType());
                if (ints.contains(e)) y = expr(x.getInitializer());
                v.add(y.s.equals("nil") ? "(" + g + ")(nil)" : typed(y, g));
            }
            init = String.join(", ", n) + " := " + String.join(", ", v);
        }
        else if (in.size() == 1) {
            int m0 = out.length();
            run(((ExpressionStatementTree) in.get(0)).getExpression());
            String s = cut(m0);
            if (s.indexOf('\n') == s.length() - 1) init = s.trim();
            else out.append(s);
        }
        else for (StatementTree s : in) run(((ExpressionStatementTree) s).getExpression());

        String post = update(up);
        int m1 = out.length();
        indent++;
        String c = cond == null ? "" : condition(cond).s;
        indent--;
        String early = cut(m1);
        boolean forever = cond == null || Boolean.TRUE.equals(constantValue(cond));
        if (forever) c = "";
        String head = init.isEmpty() && post.isEmpty() ? early.isEmpty() ? c : "" : init + "; " + (early.isEmpty() ? c : "") + (post.isEmpty() ? ";" : "; " + post);
        open(f, "for " + head + (head.isEmpty() ? "" : " ") + "{");
        if (!early.isEmpty()) stop(early, c);
        inner(body, false);
        line("}");
        leave(f);
        return forever && !f.broken;
    }

    private Object constantValue(ExpressionTree t) { return t instanceof LiteralTree l ? l.getValue() : null; }

    private boolean hasOnly(ExpressionTree t0, Element i) {
        ExpressionTree t = Model.strip(t0);
        return t instanceof BinaryTree b && (b.getKind() == Tree.Kind.PLUS || b.getKind() == Tree.Kind.MINUS) && b.getRightOperand() instanceof LiteralTree && Model.strip(b.getLeftOperand()) instanceof IdentifierTree x && i.equals(m.element(x));
    }

    private boolean uses(Element e, Tree in) {

        boolean[] hit = {false};
        new TreeScanner<Void, Void>() {
            @Override
            public Void visitIdentifier(IdentifierTree x, Void v) {
                if (e.equals(m.element(x))) hit[0] = true;
                return null;
            }
        }.scan(in, null);
        return hit[0];
    }

    //the condition needed lines of its own
    private void stop(String early, String c) {
        out.append(early);
        indent++;
        line("if !(" + c + ") {");
        line("\tbreak");
        line("}");
        indent--;
    }

    private String update(List<? extends ExpressionStatementTree> up) {

        if (up.isEmpty()) return "";
        int m0 = out.length();
        for (ExpressionStatementTree s : up) run(s.getExpression());
        String s = cut(m0);
        String[] l = s.split("\n");
        if (l.length == 1) return l[0].trim();
        List<String> a = new ArrayList<>(), b = new ArrayList<>();
        for (String x : l) {
            x = x.trim();
            String[] p;
            if (x.matches("\\w+(\\+\\+|--)")) p = new String[]{x.substring(0, x.length() - 2), x.substring(0, x.length() - 2) + " " + x.charAt(x.length() - 1) + " 1"};
            else if (x.matches("\\w+ [-+*/]= [\\w.]+")) p = new String[]{x.substring(0, x.indexOf(' ')), x.substring(0, x.indexOf(' ')) + " " + x.charAt(x.indexOf('=') - 1) + " " + x.substring(x.indexOf('=') + 2)};
            else if (x.matches("\\w+ = [\\w.+\\- ]+")) p = x.split(" = ", 2);
            else return "func() { " + s.trim().replaceAll("\\s*\n\\s*", "; ") + " }()";
            for (String done : a) if ((" " + p[1] + " ").matches(".*\\W" + done + "\\W.*")) return "func() { " + s.trim().replaceAll("\\s*\n\\s*", "; ") + " }()";
            a.add(p[0]);
            b.add(p[1]);
        }
        return String.join(", ", a) + " = " + String.join(", ", b);
    }

    private boolean loop(WhileLoopTree t, String label) {

        Frame f = enter(t, label, true);
        ExpressionTree cond = Model.strip(t.getCondition());
        boolean forever = Boolean.TRUE.equals(constantValue(cond));
        int m1 = out.length();
        indent++;
        String c = condition(cond).s;
        indent--;
        String early = cut(m1);
        open(f, forever || !early.isEmpty() ? "for {" : "for " + c + " {");
        if (!early.isEmpty()) stop(early, c);
        inner(t.getStatement(), false);
        line("}");
        leave(f);
        return forever && !f.broken;
    }

    private boolean loop(DoWhileLoopTree t, String label) {

        Frame f = enter(t, label, true);
        int m1 = out.length();
        String c = condition(t.getCondition()).s;
        String early = cut(m1);
        if (!early.isEmpty()) {
            indent++;
            c = "func() bool {\n" + deeper(deeper(early)) + tabs() + "return " + c + "\n";
            indent--;
            c += tabs() + "}()";
        }
        String again = temp("again");
        open(f, "for " + again + " := true; " + again + "; " + again + " = " + c + " {");
        inner(t.getStatement(), false);
        line("}");
        leave(f);
        return false;
    }

    private boolean loop(EnhancedForLoopTree t, String label) {

        int mark = out.length();
        Element e = m.element(t.getVariable());
        TypeMirror over = m.type(t.getExpression()), type = e.asType(), item;
        Ex x = expr(t.getExpression());
        Frame f = enter(t, label, true);
        boolean list = !(over instanceof ArrayType);
        if (!list) item = ((ArrayType) over).getComponentType();
        else {
            item = null;
            DeclaredType it = iterable(over);
            if (it != null && !it.getTypeArguments().isEmpty()) item = Model.bound(it.getTypeArguments().get(0));
            if (item == null) item = m.elements.getTypeElement("java.lang.Object").asType();
        }
        String s = list ? x.at(Ex.PRIMARY) + ".All()" : x.s, n = name(e);
        boolean used = m.read.contains(e);
        String was = go(item);
        String inside = null;
        String raw = n;
        if (used && !was.equals(go(type))) {
            raw = temp(n + "_");
            Ex y = conv(new Ex(raw, Ex.PRIMARY, item, was), type);
            inside = go(type).equals(y.go) ? n + " := " + y.s : "var " + n + " " + go(type) + " = " + y.s;
        }
        //by index where nothing in the loop can change a list: no iterator, and no exception for changing it to miss
        Fx.Eff inner = eff(t.getStatement());
        if (x.go.startsWith("*jrt.List[") && used && !inner.wild && !inner.writes.contains(Fx.JDK)) {
            Ex on = simple(t.getExpression()) && steady(t.getExpression(), t.getStatement()) ? x : fix(x);
            String i = temp("i");
            open(f, "for " + i + " := range " + on.at(Ex.PRIMARY) + ".Size() {");
            line("\t" + (inside == null ? raw + " := " + on.at(Ex.PRIMARY) + ".Get(" + i + ")" : inside.replaceFirst("\\b" + raw + "\\b(?! :=| " + java.util.regex.Pattern.quote(go(type)) + " =)", java.util.regex.Matcher.quoteReplacement(on.at(Ex.PRIMARY) + ".Get(" + i + ")"))));
            inner(t.getStatement(), false);
            line("}");
            leave(f);
            taken.remove(i);
            return false;
        }
        if (!used) open(f, "for range " + s + " {");
        else open(f, "for " + (list ? "" : "_, ") + raw + " := range " + s + " {");
        if (inside != null) line("\t" + inside);
        inner(t.getStatement(), false);
        line("}");
        leave(f);
        return false;
    }

    private DeclaredType iterable(TypeMirror t) {

        if (Model.qn(t).equals("java.lang.Iterable")) return (DeclaredType) t;
        for (TypeMirror s : m.types.directSupertypes(t)) {
            DeclaredType r = iterable(s);
            if (r != null) return r;
        }
        return null;
    }

    //---- switch

    private boolean choice(SwitchTree t, boolean tail, String label) {

        int mark = out.length();
        Ex on = expr(t.getExpression());
        TypeMirror type = on.t;
        if (Model.isBox(type)) {
            on = unbox(on);
            type = on.t;
        }
        boolean isEnum = Model.el(type) != null && Model.el(type).getKind() == ElementKind.ENUM;
        List<List<CaseTree>> groups = new ArrayList<>();
        List<CaseTree> g = new ArrayList<>();
        for (CaseTree c : t.getCases()) {
            if (c.getStatements() == null) throw no(c, "case ->");
            g.add(c);
            if (!c.getStatements().isEmpty()) {
                groups.add(g);
                g = new ArrayList<>();
            }
        }
        if (!g.isEmpty()) groups.add(g);
        hoist(groups);
        if (m.strict && isEnum && !on.nonNull) on = on.with("jrt.NotNull(" + on.s + ")", Ex.PRIMARY, on.go);
        Frame f = enter(t, label, false);
        open(f, "switch " + on.s + " {");
        boolean all = true, otherwise = false;
        for (int i = 0; i < groups.size(); i++) {
            List<String> keys = new ArrayList<>();
            boolean def = false;
            for (CaseTree c : groups.get(i)) {
                if (c.getExpressions().isEmpty()) def = true;
                for (ExpressionTree k : c.getExpressions()) keys.add(isEnum ? enumKey(type, k) : num0(expr(k), type));
            }
            otherwise |= def;
            CaseTree last = groups.get(i).get(groups.get(i).size() - 1);
            u.before(this, groups.get(i).get(0), true);
            line(def ? "default:" : "case " + String.join(", ", keys) + ":");
            List<? extends StatementTree> l = last.getStatements();
            if (l.size() == 1 && l.get(0) instanceof BlockTree b) l = b.getStatements();
            else if (l.size() == 2 && l.get(0) instanceof BlockTree b && plainBreak(l.get(1))) l = b.getStatements();
            boolean stop = !l.isEmpty() && plainBreak(l.get(l.size() - 1));
            if (stop) l = l.subList(0, l.size() - 1);
            indent++;
            boolean end = stmts(l, tail);
            boolean falls = !end && !stop && i < groups.size() - 1 && completes(l) && !last.getStatements().isEmpty();
            if (falls) line("fallthrough");
            all &= end || falls;
            indent--;
        }
        line("}");
        leave(f);
        return all && otherwise && !f.broken;
    }

    private String num0(Ex e, TypeMirror type) { return Model.isPrim(type) ? num(e, type.getKind()).s : e.s; }

    private String enumKey(TypeMirror type, ExpressionTree k) {

        String n = k instanceof MemberSelectTree s ? s.getIdentifier().toString() : k.toString();
        for (Element e : Model.el(type).getEnclosedElements()) if (e.getKind() == ElementKind.ENUM_CONSTANT && e.getSimpleName().contentEquals(n)) return u.ref(Model.el(type)) + m.member(e);
        throw no(k, "enum constant " + n);
    }

    private static boolean plainBreak(StatementTree s) { return s instanceof BreakTree b && b.getLabel() == null; }

    //a variable declared in one case and used in a later one
    private void hoist(List<List<CaseTree>> groups) {

        for (int i = 0; i < groups.size(); i++) for (CaseTree c : groups.get(i)) for (StatementTree s : c.getStatements()) {
            if (!(s instanceof VariableTree v)) continue;
            Element e = m.element(v);
            boolean later = false;
            for (int j = i + 1; j < groups.size(); j++) for (CaseTree d : groups.get(j)) for (StatementTree x : d.getStatements()) later |= uses(e, x);
            if (!later) continue;
            hoisted.add(e);
            line("var " + name(e) + " " + go(e.asType()));
        }
    }

    //---- try

    private boolean attempt(TryTree t, boolean tail) {

        boolean catches = !t.getCatches().isEmpty(), last = t.getFinallyBlock() != null;
        if (last && (!completes(t.getFinallyBlock()) || leaves(t.getFinallyBlock()))) throw no(t.getFinallyBlock(), "finally that leaves the function");
        if (!catches) {
            if (tail) {
                if (last) atEnd(t.getFinallyBlock());
                resources(t);
                boolean end = stmts(t.getBlock().getStatements(), true);
                u.rest(this, t.getBlock(), t.getBlock().getStatements());
                return end;
            }
            return closure(List.of(t.getBlock()), "func() {", "}()", () -> {
                if (last) atEnd(t.getFinallyBlock());
                resources(t);
                stmts(t.getBlock().getStatements(), true);
                u.rest(this, t.getBlock(), t.getBlock().getStatements());
            });
        }
        if (!last) return caught(t);
        if (tail) {
            atEnd(t.getFinallyBlock());
            return caught(t);
        }
        List<Tree> parts = new ArrayList<>(List.of(t.getBlock()));
        for (CatchTree c : t.getCatches()) parts.add(c.getBlock());
        return closure(parts, "func() {", "}()", () -> {
            atEnd(t.getFinallyBlock());
            caught(t);
        });
    }

    private void atEnd(BlockTree b) {

        int mark = out.length();
        line("defer func() {");
        TypeMirror r = ret;
        Trap was = trap;
        trap = null;
        ret = null;
        depth++;
        inner(b, true);
        depth--;
        trap = was;
        ret = r;
        line("}()");
        oneLine(mark);
    }

    //func() {\n x \n}() on one line when it's short
    private void oneLine(int mark) {

        String s = out.substring(mark);
        String[] l = s.split("\n");
        if (l.length != 3 || l[1].contains("//") || l[0].length() + l[1].length() > 150) return;
        out.setLength(mark);
        out.append(l[0]).append(' ').append(l[1].trim()).append(' ').append(l[2].trim()).append('\n');
    }

    private void resources(TryTree t) {

        for (Tree r : t.getResources()) {
            if (r instanceof VariableTree v) {
                declareQuiet(v);
                line("defer " + name(m.element(v)) + ".Close()");
            }
            else line("defer " + expr(r).at(Ex.PRIMARY) + ".Close()");
        }
    }

    private void declareQuiet(VariableTree v) {
        Element e = m.element(v);
        settle(v, () -> begin(name(e), go(e.asType()), to(v.getInitializer(), e.asType())));
    }

    private boolean caught(TryTree t) {

        boolean falls = false;
        for (CatchTree c : t.getCatches()) falls |= completes(c.getBlock());
        List<? extends CatchTree> cs = t.getCatches();
        CatchTree first = cs.get(0);
        Element p = m.element(first.getParameter());
        boolean mine = cs.size() == 1 && (first.getParameter().getType() instanceof UnionTypeTree || Model.el(p.asType()) != null && !m.isOurs(Model.el(p.asType())));
        String e = mine ? name(p) : temp("thrown");
        return closure(List.of(t.getBlock()), "if " + e + " := jrt.Try(func() {", "}); " + e + " != nil {", falls, () -> {
            resources(t);
            stmts(t.getBlock().getStatements(), true);
            u.rest(this, t.getBlock(), t.getBlock().getStatements());
        }, () -> {
            boolean all = true;
            indent++;
            if (cs.size() == 1) {
                String is = matches(first, e);
                if (is != null) {
                    line("if " + is.replaceFirst("^", cs.get(0).getParameter().getType() instanceof UnionTypeTree ? "!(" : "!") + (first.getParameter().getType() instanceof UnionTypeTree ? ")" : "") + " {");
                    line("\tpanic(" + e + ")");
                    line("}");
                }
                indent--;
                all = handler(first, e);
            }
            else {
                for (int i = 0; i < cs.size(); i++) {
                    String is = matches(cs.get(i), e);
                    String text = "if " + (is == null ? "true" : is) + " {";
                    if (i == 0) line(text);
                    else out.setLength(out.length() - 1);
                    if (i > 0) out.append(" else ").append(text).append('\n');
                    all &= handler(cs.get(i), e);
                    line("}");
                }
                out.setLength(out.length() - 1);
                out.append(" else {\n");
                line("\tpanic(" + e + ")");
                line("}");
                indent--;
            }
            line("}");
            return all;
        });
    }

    private String matches(CatchTree c, String e) {

        Tree type = c.getParameter().getType();
        List<? extends Tree> l = type instanceof UnionTypeTree x ? x.getTypeAlternatives() : List.of(type);
        List<String> s = new ArrayList<>();
        for (Tree x : l) {
            if (Model.qn(m.type(x)).equals("java.lang.Throwable")) return null;
            s.add(e + ".Is(" + u.exceptionClass(Model.el(m.type(x))) + ")");
        }
        return String.join(" || ", s);
    }

    private boolean handler(CatchTree c, String e) {

        Element p = m.element(c.getParameter());
        indent++;
        if (m.read.contains(p) && !name(p).equals(e)) {
            if (Model.el(p.asType()) != null && m.isOurs(Model.el(p.asType()))) line(name(p) + " := " + e + ".Self.(" + go(p.asType()) + ")");
            else line(name(p) + " := " + e);
        }
        indent--;
        return inner(c.getBlock(), false);
    }

    private boolean closure(List<Tree> bodies, String open, String close, Runnable inside) { return closure(bodies, open, close, false, inside, () -> true); }

    private boolean closure(List<Tree> bodies, String open, String close, boolean falls, Runnable inside, Supplier<Boolean> after) {

        Trap tr = new Trap();
        boolean returns = false, jumps = false, done = true;
        for (Tree b : bodies) {
            boolean[] x = exits(b);
            returns |= x[0];
            jumps |= x[1];
            done &= !completes(b);
        }
        boolean value = returns && ret != null && ret.getKind() != TypeKind.VOID;
        tr.whole = returns && !jumps && done && !falls;
        if (value) {
            tr.value = temp("result");
            line("var " + tr.value + " " + go(ret));
        }
        if ((returns || jumps) && !tr.whole) {
            tr.flag = temp("exit");
            line(tr.flag + " := 0");
        }
        int mark = out.length();
        line(open);
        tr.outer = trap;
        trap = tr;
        depth++;
        indent++;
        inside.run();
        indent--;
        depth--;
        trap = tr.outer;
        line(close);
        oneLine(mark);
        boolean end = after.get();
        if (tr.whole) {
            back(value ? plain(tr.value, Ex.PRIMARY, ret) : null, false);
            return true;
        }
        if (tr.returns) {
            line("if " + tr.flag + " == 1 {");
            indent++;
            back(value ? plain(tr.value, Ex.PRIMARY, ret) : null, false);
            indent--;
            line("}");
        }
        for (int i = 0; i < tr.jumps.size(); i++) {
            Object[] j = tr.jumps.get(i);
            line("if " + tr.flag + " == " + (i + 2) + " {");
            indent++;
            Frame f = (Frame) j[0];
            boolean nearest = find(null, j[1].equals("continue")) == f;
            if (!nearest && f.label == null) throw no(f.tree, "a jump out of try into this loop needs a label");
            jump(f, (String) j[1], !nearest);
            indent--;
            line("}");
        }
        return false;
    }

    private boolean leaves(Tree t) {
        boolean[] x = exits(t);
        return x[0] || x[1];
    }

    //returns, and breaks or continues that leave t
    private boolean[] exits(Tree body) {

        boolean[] r = new boolean[2];
        new TreeScanner<Void, Void>() {
            int loops, breaks;
            final Set<String> labels = new HashSet<>();

            @Override
            public Void visitLambdaExpression(LambdaExpressionTree t, Void v) { return null; }

            @Override
            public Void visitClass(ClassTree t, Void v) { return null; }

            @Override
            public Void visitReturn(ReturnTree t, Void v) {
                r[0] = true;
                return null;
            }

            @Override
            public Void visitBreak(BreakTree t, Void v) {
                if (t.getLabel() == null ? breaks == 0 : !labels.contains(t.getLabel().toString())) r[1] = true;
                return null;
            }

            @Override
            public Void visitContinue(ContinueTree t, Void v) {
                if (t.getLabel() == null ? loops == 0 : !labels.contains(t.getLabel().toString())) r[1] = true;
                return null;
            }

            @Override
            public Void visitLabeledStatement(LabeledStatementTree t, Void v) {
                labels.add(t.getLabel().toString());
                return super.visitLabeledStatement(t, v);
            }

            @Override
            public Void scan(Tree t, Void v) {
                boolean loop = t instanceof ForLoopTree || t instanceof EnhancedForLoopTree || t instanceof WhileLoopTree || t instanceof DoWhileLoopTree, sw = t instanceof SwitchTree;
                if (loop) loops++;
                if (loop || sw) breaks++;
                super.scan(t, v);
                if (loop) loops--;
                if (loop || sw) breaks--;
                return null;
            }
        }.scan(body, null);
        return r;
    }

    //---- can it complete normally (JLS 14.22)

    static boolean completes(List<? extends StatementTree> l) {
        for (StatementTree s : l) if (!completes(s)) return false;
        return true;
    }

    static boolean completes(Tree t) {

        switch (t.getKind()) {
            case RETURN, THROW, BREAK, CONTINUE: return false;
            case BLOCK: return completes(((BlockTree) t).getStatements());
            case IF: {
                IfTree i = (IfTree) t;
                return i.getElseStatement() == null || completes(i.getThenStatement()) || completes(i.getElseStatement());
            }
            case WHILE_LOOP: return !(Model.strip(((WhileLoopTree) t).getCondition()) instanceof LiteralTree) || breaksOut(t);
            case FOR_LOOP: return ((ForLoopTree) t).getCondition() != null || breaksOut(t);
            case LABELED_STATEMENT: return completes(((LabeledStatementTree) t).getStatement()) || breaksOut(t);
            case TRY: {
                TryTree y = (TryTree) t;
                if (y.getFinallyBlock() != null && !completes(y.getFinallyBlock())) return false;
                if (completes(y.getBlock())) return true;
                for (CatchTree c : y.getCatches()) if (completes(c.getBlock())) return true;
                return false;
            }
            case SWITCH: {
                boolean def = false;
                List<? extends CaseTree> cs = ((SwitchTree) t).getCases();
                for (CaseTree c : cs) def |= c.getExpressions().isEmpty();
                return !def || breaksOut(t) || cs.isEmpty() || completes(cs.get(cs.size() - 1).getStatements());
            }
            default: return true;
        }
    }

    private static boolean breaksOut(Tree t) {

        boolean[] r = {false};
        String label = t instanceof LabeledStatementTree l ? l.getLabel().toString() : null;
        new TreeScanner<Void, Void>() {
            int in = -1;

            @Override
            public Void visitLambdaExpression(LambdaExpressionTree x, Void v) { return null; }

            @Override
            public Void visitClass(ClassTree x, Void v) { return null; }

            @Override
            public Void visitBreak(BreakTree b, Void v) {
                if (b.getLabel() == null ? in == 0 && label == null : b.getLabel().contentEquals(label == null ? "" : label)) r[0] = true;
                return null;
            }

            @Override
            public Void scan(Tree x, Void v) {
                boolean k = x instanceof ForLoopTree || x instanceof EnhancedForLoopTree || x instanceof WhileLoopTree || x instanceof DoWhileLoopTree || x instanceof SwitchTree;
                if (k) in++;
                super.scan(x, v);
                if (k) in--;
                return null;
            }
        }.scan(t, null);
        return r[0];
    }

    //---- functions in functions

    static String params(List<String> names, List<String> types) {

        StringBuilder b = new StringBuilder();
        for (int i = 0; i < names.size(); i++) {
            b.append(i == 0 ? "" : ", ").append(names.get(i));
            if (i == names.size() - 1 || !types.get(i).equals(types.get(i + 1))) b.append(' ').append(types.get(i));
        }
        return b.toString();
    }

    @Override
    Ex lambda(LambdaExpressionTree t) {

        TypeMirror target = m.type(t);
        Model.Sig sig = m.sig((DeclaredType) Model.bound(target));
        List<String> n = new ArrayList<>();
        for (VariableTree p : t.getParameters()) n.add(name(m.element(p)));
        String head = "func(" + params(n, sig.params()) + ")" + (sig.ret().isEmpty() ? "" : " " + sig.ret()) + " {";

        StringBuilder was = out;
        TypeMirror r = ret;
        String b = bare;
        Trap tr = trap;
        List<String> p = post;
        Tree s = statement;
        List<Frame> fr = new ArrayList<>(frames);
        int d = depth;
        out = new StringBuilder();
        ret = sig.retType();
        bare = "return";
        trap = null;
        post = null;
        frames.clear();
        depth = 0;
        indent++;
        if (t.getBodyKind() == LambdaExpressionTree.BodyKind.STATEMENT) {
            boolean end = body(t.getBody());
            if (!end && !sig.ret().isEmpty()) line("panic(\"unreachable\")");
        }
        else {
            ExpressionTree e = (ExpressionTree) t.getBody();
            if (sig.ret().isEmpty()) run(e);
            else result(Model.strip(e), true);
        }
        indent--;
        String text = out.toString();
        out = was;
        ret = r;
        bare = b;
        trap = tr;
        post = p;
        statement = s;
        frames.addAll(fr);
        depth = d;

        String done;
        if (text.isEmpty()) done = head + "}";
        else if (text.indexOf('\n') == text.length() - 1 && !text.contains("//") && text.length() < 170) done = head + " " + text.trim() + " }";
        else done = head + "\n" + text + tabs() + "}";
        TypeElement te = Model.el(Model.bound(target));
        if (m.isOurs(te) && !m.functional(te)) return new Ex("&" + u.ref(te) + m.typeName(te) + "_func{" + done + "}", Ex.UNARY, target, "*" + u.ref(te) + m.typeName(te) + "_func").nn();
        return new Ex(done, Ex.PRIMARY, target, go(target)).nn();
    }

    @Override
    Ex anonymous(NewClassTree t) { return u.anonymous(this, t); }
}
