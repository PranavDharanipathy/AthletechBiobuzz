import com.sun.source.tree.*;
import com.sun.source.util.TreeScanner;
import java.util.*;
import javax.lang.model.element.*;
import javax.lang.model.type.*;
import javax.lang.model.util.ElementFilter;

//classes that extend each other, abstract and local ones. A superclass is the field Super, its field Its points at the whole object:
//a method some subclass overrides is Foo (goes through Its) and Own_Foo (this class's own body)
final class Family {

    //one method through all the classes that have it
    static final class Slot {
        final TypeElement first;
        final Map<TypeElement, ExecutableElement> impl = new LinkedHashMap<>();
        boolean virtual;

        Slot(TypeElement first) { this.first = first; }

        ExecutableElement top() { return impl.get(first); }
    }

    //what a class made inside a method takes along
    static final class Needs {
        final Map<Element, String> held = new LinkedHashMap<>();
        boolean outer;
    }

    private final Model m;
    private final Map<TypeElement, TypeElement> up = new LinkedHashMap<>();
    private final Set<TypeElement> all = new LinkedHashSet<>(), extended = new HashSet<>();
    private final Map<TypeElement, List<Slot>> slots = new HashMap<>();
    private final Map<Element, Slot> of = new HashMap<>();
    private final Map<TypeElement, Set<String>> crowded = new HashMap<>();
    private final Map<TypeElement, Needs> needs = new HashMap<>();

    Family(Model m) { this.m = m; }

    static boolean local(TypeElement c) { return c.getNestingKind() == NestingKind.LOCAL; }

    void build() {

        for (TypeElement c : m.own) {
            if (c.getKind() != ElementKind.CLASS || m.isThrowable(c.asType())) continue;
            TypeElement s = Model.el(c.getSuperclass());
            if (s != null && s.getKind() == ElementKind.CLASS && m.isOurs(s)) {
                up.put(c, s);
                all.add(c);
                all.add(s);
                extended.add(s);
            }
            if (local(c) || Model.isAnonymous(c) && Model.el(c.getSuperclass()).getKind() == ElementKind.CLASS && builds(c)) all.add(c);
            if (c.getModifiers().contains(Modifier.ABSTRACT)) {
                all.add(c);
                extended.add(c);
            }
        }
        for (TypeElement c : all) slots(c);
        for (List<Slot> l : slots.values()) for (Slot s : l) {
            Set<ExecutableElement> x = new HashSet<>(s.impl.values());
            s.virtual = x.size() > 1 || x.stream().anyMatch(e -> e.getModifiers().contains(Modifier.ABSTRACT));
            for (ExecutableElement e : x) of.put(e, s);
        }
        for (TypeElement c : all) {
            Map<String, Set<String>> n = new HashMap<>();
            for (TypeElement d : all) if (root(d).equals(root(c))) for (Slot s : slots.get(d)) n.computeIfAbsent(s.top().getSimpleName().toString(), k -> new HashSet<>()).add(m.suffix(s.top()));
            Set<String> many = new HashSet<>();
            n.forEach((k, v) -> {
                if (v.size() > 1) many.add(k);
            });
            crowded.put(c, many);
        }
    }

    //an anonymous class with a block, or with a field made from another one
    private boolean builds(TypeElement c) {

        boolean[] hit = {false};
        for (Tree x : ((ClassTree) m.decl.get(c)).getMembers()) {
            if (x instanceof BlockTree) return true;
            if (x instanceof VariableTree v && v.getInitializer() != null) new TreeScanner<Void, Void>() {
                @Override
                public Void visitIdentifier(IdentifierTree i, Void p) {
                    Element e = m.element(i);
                    if (i.getName().contentEquals("this") || e != null && !Model.isLocal(e) && !(e instanceof TypeElement) && Model.typeOf(e).equals(c)) hit[0] = true;
                    return null;
                }
            }.scan(v.getInitializer(), null);
        }
        return hit[0];
    }

    private List<Slot> slots(TypeElement c) {

        List<Slot> known = slots.get(c);
        if (known != null) return known;
        List<Slot> l = new ArrayList<>(), above = up.containsKey(c) ? slots(up.get(c)) : List.of();
        slots.put(c, l);
        for (ExecutableElement x : ElementFilter.methodsIn(m.elements.getAllMembers(c))) {
            if (Model.isStatic(x) || x.getModifiers().contains(Modifier.PRIVATE) || !m.isOurs(x) || covered(x, c)) continue;
            Slot s = null;
            for (Slot o : above) {
                ExecutableElement y = o.impl.get(up.get(c));
                if (y.equals(x) || y.getSimpleName().equals(x.getSimpleName()) && m.elements.overrides(x, y, c)) s = o;
            }
            if (s == null) s = new Slot(c);
            s.impl.put(c, x);
            l.add(s);
        }
        return l;
    }

    //an interface's method that c has from elsewhere: a superclass that doesn't know the interface, or another interface
    private boolean covered(ExecutableElement x, TypeElement c) {

        if (Model.typeOf(x).getKind() != ElementKind.INTERFACE) return false;
        boolean before = true, none = x.getModifiers().contains(Modifier.ABSTRACT);
        for (ExecutableElement y : ElementFilter.methodsIn(m.elements.getAllMembers(c))) {
            if (y.equals(x)) {
                before = false;
                continue;
            }
            if (!y.getSimpleName().equals(x.getSimpleName()) || !m.types.isSubsignature((ExecutableType) y.asType(), (ExecutableType) x.asType())) continue;
            boolean y0 = y.getModifiers().contains(Modifier.ABSTRACT);
            if (Model.typeOf(y).getKind() == ElementKind.CLASS || none && !y0 || none == y0 && before) return true;
        }
        return false;
    }

    private TypeElement root(TypeElement c) {
        while (up.containsKey(c)) c = up.get(c);
        return c;
    }

    boolean has(Element c) { return c instanceof TypeElement && all.contains(c); }
    boolean extended(TypeElement c) { return c != null && extended.contains(c); }
    TypeElement up(TypeElement c) { return up.get(c); }
    boolean virtual(Element e) { return of.containsKey(e) && of.get(e).virtual; }
    Slot slot(Element e) { return of.get(e); }
    List<Slot> of(TypeElement c) { return slots.get(c); }
    boolean crowded(ExecutableElement e) { return crowded.getOrDefault(e.getEnclosingElement(), Set.of()).contains(e.getSimpleName().toString()); }

    //does a class below c have this method while c has none
    boolean below(TypeElement c, String name, int parameters) {

        for (Slot s : slots.get(c)) if (s.top().getSimpleName().contentEquals(name) && s.top().getParameters().size() == parameters) return false;
        for (TypeElement d : all) if (!d.equals(c) && under(d, c)) for (Slot s : slots.get(d)) if (s.top().getSimpleName().contentEquals(name) && s.top().getParameters().size() == parameters) return true;
        return false;
    }

    //c is d or extends it, both ours
    boolean under(TypeElement c, TypeElement d) {
        for (; c != null; c = up.get(c)) if (c.equals(d)) return true;
        return false;
    }

    //from an object of class c to the part of it that is d
    String chain(TypeElement c, Element d) {
        StringBuilder b = new StringBuilder();
        for (; c != null && !c.equals(d); c = up.get(c)) b.append(".Super");
        return c == null ? "" : b.toString();
    }

    //---- what an anonymous or local class uses of the method around it

    Needs needs(TypeElement c) {

        Needs known = needs.get(c);
        if (known != null) return known;
        Needs n = new Needs();
        needs.put(c, n);
        Tree body = m.decl.get(c);
        Set<Element> inside = new HashSet<>();
        new TreeScanner<Void, Void>() {
            @Override
            public Void visitVariable(VariableTree v, Void p) {
                inside.add(m.element(v));
                return super.visitVariable(v, p);
            }

            @Override
            public Void visitClass(ClassTree t, Void p) {
                inside.add(m.element(t));
                return super.visitClass(t, p);
            }
        }.scan(body, null);
        new TreeScanner<Void, Void>() {
            @Override
            public Void visitIdentifier(IdentifierTree i, Void p) {
                Element e = m.element(i);
                if (Model.isLocal(e)) {
                    if (!inside.contains(e)) n.held.put(e, "Its" + Model.cap(e.getSimpleName().toString()));
                }
                else if (e != null && !i.getName().contentEquals("this") && !i.getName().contentEquals("super") && (Model.isField(e) || e.getKind() == ElementKind.METHOD) && !Model.isStatic(e)) mine(Model.typeOf(e));
                return null;
            }

            private void mine(TypeElement of) {
                if (inside.contains(of)) return;
                for (Element x : inside) if (x instanceof TypeElement t && m.types.isSubtype(m.types.erasure(t.asType()), m.types.erasure(of.asType()))) return;
                n.outer = true;
            }

            @Override
            public Void visitMemberSelect(MemberSelectTree t, Void p) {
                if (t.getIdentifier().contentEquals("this") && !inside.contains(Model.el(m.type(t)))) n.outer = true;
                return super.visitMemberSelect(t, p);
            }

            @Override
            public Void visitNewClass(NewClassTree t, Void p) {
                TypeElement d = t.getClassBody() == null ? Model.el(m.type(t)) : null;
                if (d != null && m.isOurs(d)) {
                    if (local(d)) {
                        Needs o = needs(d);
                        for (Map.Entry<Element, String> h : o.held.entrySet()) if (!inside.contains(h.getKey())) n.held.put(h.getKey(), h.getValue());
                        if (!inside.contains(d)) n.outer |= o.outer;
                    }
                    else if (Exprs.inner(d) && !inside.contains(Model.typeOf(d.getEnclosingElement()))) n.outer = true;
                }
                return super.visitNewClass(t, p);
            }
        }.scan(body, null);
        TypeElement s = up.get(c);
        if (s != null && local(s)) {
            Needs o = needs(s);
            for (Map.Entry<Element, String> h : o.held.entrySet()) if (!inside.contains(h.getKey())) n.held.put(h.getKey(), h.getValue());
            n.outer |= o.outer;
        }
        if (s != null && Exprs.inner(s)) n.outer = true;
        return n;
    }

    //has a field Outer
    boolean outer(TypeElement c) { return local(c) || Model.isAnonymous(c) ? needs(c).outer : Exprs.inner(c); }
}
