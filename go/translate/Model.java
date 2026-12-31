import com.sun.source.tree.*;
import com.sun.source.util.*;
import java.util.*;
import javax.lang.model.element.*;
import javax.lang.model.type.*;
import javax.lang.model.util.*;

//names, types and lookups shared by every file of one run
final class Model {

    final Trees trees;
    final Types types;
    final Elements elements;
    final String pkg;
    final boolean strict;
    final Map<String, String> imported = new HashMap<>();   //class -> Go package it already lives in
    final Map<String, String> importedFx = new HashMap<>(); //method -> what it touches (Fx.summary)
    final Set<TypeElement> own = new LinkedHashSet<>();
    final Map<Element, Tree> decl = new HashMap<>();
    final Map<String, String> goName = new HashMap<>();
    final Map<String, String> jdk = new HashMap<>();
    final Map<Tree, Fx.Eff> effects = new IdentityHashMap<>();
    TreePath anyRoot;
    Fx fx;
    Family family;
    Nulls nulls;
    boolean testing;
    final Set<Element> switched = new HashSet<>();  //enum methods some constant overrides
    final Set<Element> read = new HashSet<>();      //locals whose value is used
    final Set<Element> created = new HashSet<>();   //classes with a new somewhere
    final Set<Element> looked = new HashSet<>();    //classes whose fields are listed by reflection

    Model(JavacTask task, String pkg, boolean strict) {

        this.trees = Trees.instance(task);
        this.types = task.getTypes();
        this.elements = task.getElements();
        this.pkg = pkg;
        this.strict = strict;
    }

    static final class Unsupported extends RuntimeException {
        Tree at;

        Unsupported(Tree at, String what) {
            super(what);
            this.at = at;
        }
    }

    void loadJdk(String tsv) {

        for (String line : tsv.split("\r?\n")) {
            String[] c = line.split("\t");
            if (c.length < 3 || c[0].equals("uses")) continue;
            jdk.put(c[1].replaceFirst(" : .*", ""), c[2].replaceFirst("\\s*//.*", "").trim());
        }
    }

    //---- types

    static final Set<String> LIST = Set.of("java.util.List", "java.util.ArrayList", "java.util.Collection", "java.util.LinkedList", "java.util.AbstractList");
    static final Set<String> MAP = Set.of("java.util.Map", "java.util.HashMap", "java.util.LinkedHashMap", "java.util.TreeMap", "java.util.EnumMap", "java.util.SortedMap", "java.util.NavigableMap");
    static final Set<String> SET = Set.of("java.util.Set", "java.util.HashSet", "java.util.LinkedHashSet", "java.util.TreeSet", "java.util.SortedSet", "java.util.NavigableSet", "java.util.EnumSet");
    static final Set<String> DEQUE = Set.of("java.util.ArrayDeque", "java.util.Deque", "java.util.Queue");
    static final Set<String> GO_INTERFACES = Set.of("java.io.InputStream", "java.io.OutputStream", "java.io.Reader", "java.io.Writer", "java.lang.AutoCloseable", "java.io.Closeable");
    static final Map<String, String> BOX = Map.of("java.lang.Double", "Double", "java.lang.Integer", "Integer", "java.lang.Long", "Long", "java.lang.Boolean", "Boolean",
            "java.lang.Float", "Float", "java.lang.Short", "Short", "java.lang.Byte", "Byte", "java.lang.Character", "Character");
    static final Set<String> ANY = Set.of("java.lang.Object", "java.lang.Number", "java.lang.Comparable", "java.io.Serializable", "java.lang.Cloneable", "java.lang.constant.Constable");

    static String prim(TypeKind k) {
        return switch (k) {
            case BOOLEAN -> "bool";
            case BYTE -> "byte";
            case SHORT -> "int16";
            case INT -> "int32";
            case LONG -> "int64";
            case CHAR -> "uint16";
            case FLOAT -> "float32";
            case DOUBLE -> "float64";
            default -> null;
        };
    }

    static TypeElement el(TypeMirror t) {
        return t != null && (t.getKind() == TypeKind.DECLARED || t.getKind() == TypeKind.ERROR) ? (TypeElement) ((DeclaredType) t).asElement() : null;
    }

    static String qn(TypeMirror t) {
        TypeElement e = el(t);
        return e == null ? "" : e.getQualifiedName().toString();
    }

    static boolean isString(TypeMirror t) {
        String q = qn(t);
        return q.equals("java.lang.String") || q.equals("java.lang.CharSequence");
    }

    static boolean isBox(TypeMirror t) { return BOX.containsKey(qn(t)); }
    static boolean isPrim(TypeMirror t) { return t != null && t.getKind().isPrimitive(); }
    static boolean isFloating(TypeMirror t) { return t != null && (t.getKind() == TypeKind.DOUBLE || t.getKind() == TypeKind.FLOAT); }

    TypeMirror unboxed(TypeMirror t) {
        return isPrim(t) ? t : isBox(t) ? types.unboxedType(t) : null;
    }

    static TypeMirror bound(TypeMirror t) {

        if (t instanceof WildcardType w) return w.getExtendsBound() != null ? bound(w.getExtendsBound()) : w.getSuperBound() != null ? bound(w.getSuperBound()) : null;
        if (t instanceof TypeVariable v && v.toString().contains("capture")) {
            if (v.getLowerBound() != null && v.getLowerBound().getKind() != TypeKind.NULL) return bound(v.getLowerBound());
            return bound(v.getUpperBound());
        }
        return t;
    }

    String goType(TypeMirror t0) {

        TypeMirror t = bound(t0);
        if (t == null) return "any";
        String p = prim(t.getKind());
        if (p != null) return p;
        switch (t.getKind()) {
            case VOID: return "";
            case NULL: return "any";
            case ARRAY: return "[]" + goType(((ArrayType) t).getComponentType());
            case TYPEVAR: return t.toString().replaceAll("^.* ", "");
            case INTERSECTION: return "any";
            case UNION: return "*jrt.Throwable";
            default:
        }
        if (t.getKind() != TypeKind.DECLARED) throw new Unsupported(null, "type " + t + " (" + t.getKind() + ")");
        DeclaredType d = (DeclaredType) t;
        TypeElement e = el(t);
        String q = e.getQualifiedName().toString();
        if (q.equals("java.lang.String") || q.equals("java.lang.CharSequence")) return "string";
        if (BOX.containsKey(q)) return "jrt." + BOX.get(q);
        if (q.equals("java.lang.Void") || ANY.contains(q)) return "any";
        if (isOurs(e)) {
            String n = typeRef(e);
            if (functional(e)) return n + (e.getTypeParameters().isEmpty() ? "" : args(d, e.getTypeParameters().size()));
            List<? extends TypeMirror> a = d.getTypeArguments();
            if (!a.isEmpty()) n += "[" + String.join(", ", a.stream().map(this::goType).toList()) + "]";
            else if (!e.getTypeParameters().isEmpty()) n += "[" + String.join(", ", Collections.nCopies(e.getTypeParameters().size(), "any")) + "]";
            return e.getKind() == ElementKind.INTERFACE ? n : "*" + n;
        }
        if (LIST.contains(q)) return "*jrt.List" + args(d, 1);
        if (MAP.contains(q)) return "*jrt.Map" + args(d, 2);
        if (SET.contains(q)) return "*jrt.Set" + args(d, 1);
        if (DEQUE.contains(q)) return "*jrt.Deque" + args(d, 1);
        if (q.equals("java.util.Map.Entry")) return "*jrt.Entry" + args(d, 2);
        if (q.equals("java.util.Iterator")) return "jrt.Iterator" + args(d, 1);
        if (q.equals("java.lang.Iterable")) return "jrt.Iterable" + args(d, 1);
        if (q.equals("java.util.Optional")) return "*jrt.Optional" + args(d, 1);
        if (q.equals("java.util.stream.Stream")) return "*jrt.Stream" + args(d, 1);
        if (q.equals("java.util.stream.Collector")) return "*jrt.Collector[" + goType(d.getTypeArguments().get(0)) + ", " + goType(d.getTypeArguments().get(2)) + "]";
        if (q.equals("java.util.random.RandomGenerator")) return "*jrt.Random";
        if (isThrowable(t)) return "*jrt.Throwable";
        if (functional(e)) return funcType(d);
        return inJrt((GO_INTERFACES.contains(q) ? "jrt." : "*jrt.") + e.getSimpleName(), q);
    }

    boolean isThrowable(TypeMirror t) { return types.isAssignable(types.erasure(t), elements.getTypeElement("java.lang.Throwable").asType()); }

    String args(DeclaredType d, int n) {

        List<? extends TypeMirror> a = d.getTypeArguments();
        if (a.isEmpty()) return "[" + String.join(", ", Collections.nCopies(n, "any")) + "]";
        return "[" + String.join(", ", a.stream().map(this::goType).toList()) + "]";
    }

    //---- functional interfaces: always Go func types, a class that implements one passes its method value

    private final Map<TypeElement, Optional<ExecutableElement>> sam = new HashMap<>();

    ExecutableElement method(TypeElement e) {

        Optional<ExecutableElement> known = sam.get(e);
        if (known != null) return known.orElse(null);
        ExecutableElement one = null;
        TypeElement object = elements.getTypeElement("java.lang.Object");
        boolean ours = isOurs(e), more = e.getKind() != ElementKind.INTERFACE;
        if (!more) for (ExecutableElement m : ElementFilter.methodsIn(elements.getAllMembers(e))) {
            if (m.getEnclosingElement().equals(object)) continue;
            if (m.isDefault() && ours) more = true;
            if (!m.getModifiers().contains(Modifier.ABSTRACT) || (m.getSimpleName().contentEquals("equals") && m.getParameters().size() == 1)) continue;
            if (one != null) more = true;
            one = m;
        }
        if (more) one = null;
        sam.put(e, Optional.ofNullable(one));
        return one;
    }

    //the one abstract method of an interface of ours that also has default methods
    ExecutableElement single(TypeElement e) {

        ExecutableElement one = null;
        for (ExecutableElement x : ElementFilter.methodsIn(elements.getAllMembers(e))) {
            if (!x.getModifiers().contains(Modifier.ABSTRACT) || typeOf(x).getQualifiedName().contentEquals("java.lang.Object")) continue;
            if (one != null) return null;
            one = x;
        }
        return one;
    }

    boolean functional(TypeElement e) {
        String q = e.getQualifiedName().toString();
        if (LIST.contains(q) || GO_INTERFACES.contains(q) || ANY.contains(q) || q.equals("java.lang.Iterable") || q.equals("java.lang.CharSequence") || q.equals("java.util.random.RandomGenerator")) return false;
        return e.getKind() == ElementKind.INTERFACE && method(e) != null;
    }

    //the method of class c that implements the interface method i
    ExecutableElement implementationOf(TypeElement c, ExecutableElement i) {
        if (c == null) return null;
        for (ExecutableElement o : ElementFilter.methodsIn(elements.getAllMembers(c))) if (o.getSimpleName().equals(i.getSimpleName()) && (o.equals(i) || elements.overrides(o, i, c))) return o;
        return null;
    }

    boolean isFunc(TypeMirror t) {
        TypeElement e = el(bound(t));
        return e != null && functional(e);
    }

    record Sig(List<String> params, String ret, List<TypeMirror> paramTypes, TypeMirror retType) {
        String text() { return "func(" + String.join(", ", params) + ")" + (ret.isEmpty() ? "" : " " + ret); }
    }

    Sig sig(DeclaredType d) {

        ExecutableElement m = isOurs(el(d)) && !functional(el(d)) ? single(el(d)) : method(el(d));
        if (m == null) throw new Unsupported(null, "a lambda as " + d);
        DeclaredType plain = d;
        if (!d.getTypeArguments().isEmpty()) {
            TypeMirror[] a = new TypeMirror[d.getTypeArguments().size()];
            for (int i = 0; i < a.length; i++) {
                TypeMirror b = bound(d.getTypeArguments().get(i));
                a[i] = b == null ? elements.getTypeElement("java.lang.Object").asType() : b;
            }
            plain = types.getDeclaredType(el(d), a);
        }
        ExecutableType x = (ExecutableType) types.asMemberOf(plain, m);
        List<String> ps = new ArrayList<>();
        for (TypeMirror p : x.getParameterTypes()) ps.add(goType(p));
        return new Sig(ps, goType(x.getReturnType()), new ArrayList<>(x.getParameterTypes()), x.getReturnType());
    }

    //every word of go/jrt, so a JDK method it doesn't have is found here, with the Java line, and not by Go
    Set<String> jrt;

    private String inJrt(String go, Object what) {

        if (jrt == null) return go;
        java.util.regex.Matcher x = WORDS.matcher(go);
        if (x.find() && !jrt.contains(x.group(1))) throw new Unsupported(null, what + ": go/jrt has no " + x.group(1) + " yet. Write it there or use something else");
        return go;
    }

    private static final java.util.regex.Pattern WORDS = java.util.regex.Pattern.compile("jrt\\.(\\w+)");

    String funcType(DeclaredType d) { return sig(d).text(); }

    //---- names

    boolean isOurs(Element e) {
        TypeElement t = typeOf(e);
        return t != null && (own.contains(t) || imported.containsKey(bin(t)));
    }

    static TypeElement typeOf(Element e) {
        while (e != null && !(e instanceof TypeElement)) e = e.getEnclosingElement();
        return (TypeElement) e;
    }

    String bin(TypeElement t) { return elements.getBinaryName(t).toString(); }

    String typeName(TypeElement t) {
        return goName.computeIfAbsent(bin(t), b -> b.substring(b.lastIndexOf('.') + 1).replace('$', '_'));
    }

    String ref(TypeElement t) {
        String p = own.contains(t) ? null : imported.get(bin(t));
        return p == null ? "" : p.substring(p.lastIndexOf('/') + 1) + ".";
    }

    String typeRef(TypeElement t) { return ref(t) + typeName(t); }

    static String cap(String s) { return Character.toUpperCase(s.charAt(0)) + s.substring(1); }

    static final Set<String> ENUM_METHODS = Set.of("Name", "Ordinal", "ToString", "HashCode", "Equals", "CompareTo", "Enum");

    static final Set<String> FAMILY_NAMES = Set.of("Super", "Its", "Raw", "Blank_", "Init_");

    private final Map<Element, String> memberNames = new HashMap<>();

    //the member's own name: V, or Class_v for a static
    String member(Element e) {

        String known = memberNames.get(e);
        if (known == null) memberNames.put(e, known = member0(e));
        return known;
    }

    private String member0(Element k) {

        TypeElement c = (TypeElement) k.getEnclosingElement();
        String n = k.getSimpleName().toString();
        boolean st = isStatic(k);
        if (k instanceof ExecutableElement m) {
            if (st) return typeName(c) + "_" + n + overload(m);
            String g = cap(n) + overload(topmost(m));
            return family != null && family.has(c) && g.equals("Raw") ? "Raw_" : g;
        }
        if (st) {
            for (Element o : c.getEnclosedElements()) {
                if (!o.getSimpleName().contentEquals(n)) continue;
                if (o instanceof ExecutableElement m && isStatic(m) || o instanceof TypeElement) return typeName(c) + "_" + n + "_";
            }
            return typeName(c) + "_" + n;
        }
        String g = cap(n);
        if (c.getKind() == ElementKind.ENUM && ENUM_METHODS.contains(g) || g.equals("Throwable") || g.equals("Outer")) return g + "_";
        if (family != null && family.has(c) && FAMILY_NAMES.contains(g)) return g + "_";
        boolean method = false;
        for (Element o : elements.getAllMembers(c)) if (!isStatic(o) && o.getKind() == ElementKind.METHOD && cap(o.getSimpleName().toString()).equals(g) && !typeOf(o).getQualifiedName().contentEquals("java.lang.Object")) method = true;
        if (method) g += "_";
        //x and X in one class
        for (Element o : c.getEnclosedElements()) {
            if (o.equals(k)) break;
            if (o.getKind() == ElementKind.FIELD && !isStatic(o) && cap(o.getSimpleName().toString()).equals(cap(n))) g += "_";
        }
        return g;
    }

    ExecutableElement topmost(ExecutableElement m) {

        if (m.getKind() != ElementKind.METHOD) return m;
        TypeElement c = (TypeElement) m.getEnclosingElement();
        for (TypeElement s : supers(c)) {
            for (ExecutableElement o : ElementFilter.methodsIn(elements.getAllMembers(s))) if (!o.equals(m) && o.getSimpleName().equals(m.getSimpleName()) && elements.overrides(m, o, c)) return topmost(o);
        }
        return m;
    }

    List<TypeElement> supers(TypeElement c) {

        List<TypeElement> out = new ArrayList<>();
        for (TypeMirror t : types.directSupertypes(c.asType())) if (el(t) != null) out.add(el(t));
        return out;
    }

    //all overloads of a name get _ + erased parameter names
    String overload(ExecutableElement m) {

        TypeElement c = (TypeElement) m.getEnclosingElement();
        if (!isOurs(c)) return "";
        if (family != null && family.has(c) && m.getKind() == ElementKind.METHOD && !isStatic(m) && family.crowded(m)) return suffix(m);
        int same = 0;
        for (Element o : c.getEnclosedElements()) if (o.getKind() == m.getKind() && o.getSimpleName().equals(m.getSimpleName())) same++;
        return same > 1 ? suffix(m) : "";
    }

    String suffix(ExecutableElement m) {

        StringBuilder b = new StringBuilder();
        for (VariableElement p : m.getParameters()) b.append('_').append(simple(p.asType()));
        return b.toString();
    }

    String simple(TypeMirror t) {

        t = types.erasure(t);
        if (t instanceof ArrayType a) return simple(a.getComponentType()) + "Array";
        return el(t) != null ? el(t).getSimpleName().toString() : t.toString().replaceAll("^.* ", "");
    }

    String ctor(ExecutableElement m) {
        TypeElement c = (TypeElement) m.getEnclosingElement();
        return ref(c) + (c.getKind() == ElementKind.ENUM ? "new" : "New") + typeName(c) + overload(m);
    }

    static final Map<String, String> JDK_OWNER = Map.ofEntries(Map.entry("AbstractStringBuilder", "StringBuilder"), Map.entry("Collection", "List"), Map.entry("ArrayList", "List"),
            Map.entry("LinkedHashMap", "Map"), Map.entry("HashMap", "Map"), Map.entry("TreeMap", "Map"), Map.entry("EnumMap", "Map"), Map.entry("LinkedHashSet", "Set"), Map.entry("HashSet", "Set"),
            Map.entry("TreeSet", "Set"), Map.entry("RandomGenerator", "Random"));

    //what jrt's generic types have as methods. The rest are functions (jrt.List_sort): a method is compiled for every element type, used or not
    static final Map<String, Set<String>> METHODS = Map.of("List", Set.of("Size", "IsEmpty", "Get", "Set", "Add", "All"), "Map", Set.of("Size", "IsEmpty", "Get", "Put", "ContainsKey"),
            "Set", Set.of("Size", "IsEmpty", "Contains", "Add", "All"), "Deque", Set.of("Size", "IsEmpty", "Add", "All"), "Entry", Set.of("GetKey", "GetValue"),
            "Optional", Set.of("Get", "IsPresent"), "Box", Set.of("Unbox", "Raw", "IsNull"), "Stream", Set.of());

    private static final java.util.regex.Pattern JRT = java.util.regex.Pattern.compile("\\*?jrt\\.(\\w+)(\\[.*)?");

    //jrt.List_sort for a call of Sort on a *jrt.List[...], null where it is a method
    static String function(String go, String method) {

        java.util.regex.Matcher x = JRT.matcher(go);
        if (!x.matches()) return null;
        String o = BOX.containsValue(x.group(1)) ? "Box" : x.group(1);
        Set<String> stay = METHODS.get(o);
        return stay == null || stay.contains(method) ? null : "jrt." + o + "_" + Character.toLowerCase(method.charAt(0)) + method.substring(1);
    }

    private final Map<Element, String> jdkNames = new HashMap<>();

    //Go name of a JDK member as in jdk-go.tsv: jrt.X, recv.X or jrt.X(recv, ...)
    String jdkName(Element e) {

        String known = jdkNames.get(e);
        if (known == null) jdkNames.put(e, known = there(e, jdkName0(e)));
        return known;
    }

    private String there(Element e, String go) {

        String what = typeOf(e).getQualifiedName() + "." + e;
        if (isString(typeOf(e).asType()) && go.startsWith("recv.")) inJrt("jrt.String_" + Character.toLowerCase(go.charAt(5)) + go.substring(6), what);
        return inJrt(go, what);
    }

    private Set<String> taken;

    private String jdkName0(Element e) {

        TypeElement c = (TypeElement) e.getEnclosingElement();
        boolean st = isStatic(e);
        String text = e.toString();
        String g = jdk.get(c.getQualifiedName() + (st ? " static " : " ") + text);
        if (g == null && text.startsWith("<")) g = jdk.get(c.getQualifiedName() + (st ? " static " : " ") + text.substring(text.indexOf(e.getSimpleName() + "(")));
        if (g != null) return g;
        String cls = c.getSimpleName().toString(), n = e.getSimpleName().toString(), o = JDK_OWNER.getOrDefault(cls, cls);
        if (!(e instanceof ExecutableElement m)) return "jrt." + cls + "_" + n;
        int same = 0;
        for (Element x : c.getEnclosedElements()) if (x.getKind() == e.getKind() && x.getSimpleName().equals(e.getSimpleName()) && x.getModifiers().contains(Modifier.PUBLIC)) same++;
        String suf = same > 1 ? suffix(m) : "";
        if (taken == null) taken = new HashSet<>(jdk.values());
        if (same > 1 && suf.isEmpty() && (taken.contains("jrt." + cls + "_" + n) || taken.contains("recv." + cap(n)) || taken.contains("jrt.New" + cls))) suf = "_";
        if (m.getKind() == ElementKind.CONSTRUCTOR) return "jrt.New" + cls + suf;
        if (st) return "jrt." + cls + "_" + n + suf;
        if (!m.getTypeParameters().isEmpty()) return "jrt." + o + "_" + n + suf + "(recv, ...)";
        return "recv." + cap(n) + suf;
    }

    //---- trees

    Element element(Tree t) { return trees.getElement(new TreePath(anyRoot, t)); }

    TypeMirror type(Tree t) {
        while (t instanceof ParenthesizedTree p) t = p.getExpression();
        return trees.getTypeMirror(new TreePath(anyRoot, t));
    }

    static ExpressionTree strip(ExpressionTree t) {
        while (t instanceof ParenthesizedTree p) t = p.getExpression();
        return t;
    }

    static boolean isAnonymous(TypeElement c) { return c.getNestingKind() == NestingKind.ANONYMOUS; }
    static boolean isStatic(Element e) { return e.getModifiers().contains(Modifier.STATIC); }
    static boolean isFinal(Element e) { return e.getModifiers().contains(Modifier.FINAL); }
    static boolean isField(Element e) { return e != null && (e.getKind() == ElementKind.FIELD || e.getKind() == ElementKind.ENUM_CONSTANT); }

    static boolean isLocal(Element e) {
        return e != null && switch (e.getKind()) {
            case LOCAL_VARIABLE, PARAMETER, EXCEPTION_PARAMETER, RESOURCE_VARIABLE, BINDING_VARIABLE -> true;
            default -> false;
        };
    }
}
