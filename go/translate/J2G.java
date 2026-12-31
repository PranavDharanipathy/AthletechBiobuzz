import com.sun.source.tree.*;
import com.sun.source.util.*;
import java.io.File;
import java.io.PrintStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.util.*;
import java.util.regex.*;
import java.util.stream.Stream;
import javax.lang.model.element.*;
import javax.lang.model.type.*;
import javax.tools.*;

//Java -> Go, on javac's own trees. See TRANSLATE.md
public class J2G {

    public static void main(String[] args) {
        int code = run(args, System.out);
        System.out.flush();
        System.exit(code);
    }

    private static final class Options {
        String cp = "", pkg = "robot", header, jdk, gofmt;
        Path out;
        boolean readable, tests, noFormat;
        final List<Path> src = new ArrayList<>();
        final Map<String, Path> imports = new LinkedHashMap<>();
    }

    private static Options parse(String[] a) throws Exception {

        Options o = new Options();
        for (int i = 0; i < a.length; i++) {
            switch (a[i]) {
                case "--cp": o.cp = a[++i]; break;
                case "--out": o.out = Paths.get(a[++i]); break;
                case "--pkg": o.pkg = a[++i]; break;
                case "--header": o.header = a[++i]; break;
                case "--jdk": o.jdk = a[++i]; break;
                case "--gofmt": o.gofmt = a[++i]; break;
                case "--no-gofmt": o.noFormat = true; break;
                case "--readable": o.readable = true; break;
                case "--tests": o.tests = true; break;
                case "--import": {
                    String[] p = a[++i].split("=", 2);
                    o.imports.put(p[0], Paths.get(p[1]));
                    break;
                }
                case "--src":
                    while (i + 1 < a.length && !a[i + 1].startsWith("--")) add(o.src, Paths.get(a[++i]));
                    break;
                default: throw new IllegalArgumentException("unknown argument " + a[i]);
            }
        }
        if (o.out == null || o.src.isEmpty()) throw new IllegalArgumentException("usage: --cp <classpath> --out <dir> --pkg <package> --src <files, folders or lists (.txt)> [--import <go package>=<manifest>] [--readable] [--tests] [--no-gofmt] [--gofmt <exe>] [--jdk <jdk-go.tsv>]");
        if (o.header == null && !o.readable) o.header = "Code generated from TeamCode by bb. DO NOT EDIT.";
        return o;
    }

    private static void add(List<Path> l, Path p) throws Exception {

        if (p.toString().endsWith(".txt")) {
            Path root = p.toAbsolutePath().getParent();
            for (; root != null && !Files.isDirectory(root.resolve("TeamCode")); root = root.getParent()) {}
            for (String s : Files.readAllLines(p)) if (!s.isBlank() && !s.startsWith("#")) l.add((root == null ? Paths.get("") : root).resolve(s.trim()));
        }
        else if (Files.isDirectory(p)) {
            try (Stream<Path> s = Files.walk(p)) {
                s.filter(x -> x.toString().endsWith(".java")).sorted().forEach(l::add);
            }
        }
        else l.add(p);
    }

    public static int run(String[] args, PrintStream out) {

        try {
            return translate(parse(args), out);
        }
        catch (IllegalArgumentException e) {
            out.println(e.getMessage());
            return 2;
        }
        catch (Exception e) {
            e.printStackTrace(out);
            return 1;
        }
    }

    private static long clock;

    private static void lap(PrintStream out, String what) {
        long t = System.nanoTime();
        if (System.getProperty("j2g.time") != null) out.println("time " + what + " " + (t - clock) / 100000 / 10.0 + " ms");
        clock = t;
    }

    private static int translate(Options o, PrintStream out) throws Exception {

        clock = System.nanoTime();
        JavaCompiler c = ToolProvider.getSystemJavaCompiler();
        DiagnosticCollector<JavaFileObject> seen = new DiagnosticCollector<>();
        try (StandardJavaFileManager fm = c.getStandardFileManager(seen, Locale.US, StandardCharsets.UTF_8)) {
            List<String> flags = new ArrayList<>(List.of("-proc:none", "-Xlint:none", "-implicit:none"));
            if (!o.cp.isEmpty()) flags.addAll(List.of("-cp", o.cp));
            JavacTask task = (JavacTask) c.getTask(null, fm, seen, flags, null, fm.getJavaFileObjectsFromPaths(o.src));
            List<CompilationUnitTree> units = new ArrayList<>();
            for (CompilationUnitTree u : task.parse()) units.add(u);
            lap(out, "parse");
            task.analyze();
            lap(out, "analyze");
            boolean bad = false;
            for (Diagnostic<? extends JavaFileObject> d : seen.getDiagnostics()) {
                if (d.getKind() != Diagnostic.Kind.ERROR) continue;
                bad = true;
                out.println((d.getSource() == null ? "" : d.getSource().getName() + ":" + d.getLineNumber() + ": ") + d.getMessage(Locale.US));
            }
            if (bad) return 1;
            return emit(o, task, units, out);
        }
    }

    //packages used as x. outside strings and comments
    private static Set<String> packages(Options o, String s) {

        Set<String> out = new TreeSet<>();
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            if (c == '"' || c == '\'') {
                for (i++; s.charAt(i) != c; i++) if (s.charAt(i) == '\\') i++;
            }
            else if (c == '/' && s.startsWith("//", i)) {
                while (i < s.length() && s.charAt(i) != '\n') i++;
            }
            else if (Character.isJavaIdentifierStart(c)) {
                int e = i;
                while (e < s.length() && Character.isJavaIdentifierPart(s.charAt(e))) e++;
                if (e < s.length() && s.charAt(e) == '.' && (i == 0 || s.charAt(i - 1) != '.')) {
                    String w = s.substring(i, e);
                    if (w.equals("jrt")) out.add("biobuzz/jrt");
                    for (String p : o.imports.keySet()) if (w.equals(p.substring(p.lastIndexOf('/') + 1))) out.add(p);
                    if (w.equals("math") || w.equals("sync") || w.equals("iter") || w.equals("testing")) out.add(w);
                }
                i = e - 1;
            }
        }
        return out;
    }

    private static int emit(Options o, JavacTask task, List<CompilationUnitTree> units, PrintStream out) throws Exception {

        Model m = new Model(task, o.pkg, !o.readable);
        m.testing = o.tests;
        m.anyRoot = new TreePath(units.get(0));
        try (java.io.InputStream in = o.jdk != null ? Files.newInputStream(Paths.get(o.jdk)) : jdkTable(o)) {
            m.loadJdk(new String(in.readAllBytes(), StandardCharsets.UTF_8));
        }
        m.jrt = words(jrtFolder(o));
        for (Map.Entry<String, Path> i : o.imports.entrySet()) manifest(m, i.getKey(), Files.readString(i.getValue()));
        m.nulls = new Nulls(m);
        Map<String, Integer> simple = new HashMap<>();
        for (CompilationUnitTree u : units) collect(m, u);
        for (TypeElement t : m.own) if (t.getNestingKind() == NestingKind.TOP_LEVEL) simple.merge(t.getSimpleName().toString(), 1, Integer::sum);
        for (TypeElement t : m.own) {
            TypeElement x = t;
            while (x.getNestingKind() != NestingKind.TOP_LEVEL) x = Model.typeOf(x.getEnclosingElement());
            if (simple.get(x.getSimpleName().toString()) < 2) continue;
            String p = m.elements.getPackageOf(x).getSimpleName().toString(), b = m.bin(t);
            m.goName.put(b, Model.cap(p) + b.substring(b.lastIndexOf('.') + 1).replace('$', '_'));
        }
        for (CompilationUnitTree u : units) m.nulls.scan(u);
        Family family = new Family(m);
        family.build();
        m.family = family;
        m.fx = new Fx(m);
        m.fx.build();

        lap(out, "index");
        Set<String> helpers = new TreeSet<>(), names = new HashSet<>();
        List<String> warnings = new ArrayList<>();
        TreeMap<String, String> files = new TreeMap<>();
        int errors = 0;
        for (CompilationUnitTree u : units) {
            Path p = Paths.get(u.getSourceFile().toUri());
            if (p.getFileName().toString().equals("package-info.java")) continue;
            String base = p.getFileName().toString().replace(".java", ""), file = fileName(base, o.tests);
            if (!names.add(file)) {
                file = fileName(Model.cap(p.getParent().getFileName().toString()) + base, o.tests);
                names.add(file);
            }
            Unit x = new Unit(m, u, u.getSourceFile().getCharContent(true).toString(), base + ".java", helpers, warnings);
            String body;
            try {
                body = x.make();
            }
            catch (Model.Unsupported e) {
                errors++;
                long line = e.at == null ? 0 : u.getLineMap().getLineNumber(Math.max(0, m.trees.getSourcePositions().getStartPosition(u, e.at)));
                out.println(p + ":" + line + ": can't translate " + e.getMessage() + (e.at == null ? "" : "   " + cut(e.at.toString())));
                continue;
            }
            if (body.isBlank()) continue;
            files.put(file, wrap(o, body, Set.of()));
        }
        lap(out, "write Go");
        for (String w : warnings) out.println("warning: " + w);
        if (errors > 0) return 1;

        if (!helpers.isEmpty()) files.put(o.tests ? "helpers_test.go" : "helpers.go", wrap(o, Helpers.text(helpers), Set.of()));
        if (o.tests) files.put("main_test.go", wrap(o, """
                func TestMain(m *testing.M) {
                	// many short processes at once: let the heap grow instead of collecting 4 MB at a time
                	if os.Getenv("GOGC") == "" {
                		debug.SetGCPercent(800)
                		debug.SetMemoryLimit(1 << 30)
                	}
                	os.Exit(jrt.RunMain(m))
                }
                """, Set.of("os", "runtime/debug")));
        if (o.pkg.equals("robot")) files.put("vars.go", wrap(o, Helpers.vars(m), Set.of("fmt")));
        int code = write(o, m, files, out);
        lap(out, "files");
        return code;
    }

    //go/translate/jdk-go.tsv, from wherever the sources, the output or this process are
    private static java.io.InputStream jdkTable(Options o) throws Exception {

        for (Path from : List.of(o.src.get(0).toAbsolutePath(), o.out.toAbsolutePath(), Paths.get("").toAbsolutePath())) {
            for (Path d = from; d != null; d = d.getParent()) if (Files.isRegularFile(d.resolve("go/translate/jdk-go.tsv"))) return Files.newInputStream(d.resolve("go/translate/jdk-go.tsv"));
        }
        throw new IllegalArgumentException("go/translate/jdk-go.tsv not found: give --jdk <file>");
    }

    private static Path jrtFolder(Options o) {

        for (Path from : List.of(Paths.get(o.jdk == null ? "" : o.jdk).toAbsolutePath(), o.src.get(0).toAbsolutePath(), o.out.toAbsolutePath())) {
            for (Path d = from; d != null; d = d.getParent()) if (Files.isRegularFile(d.resolve("jrt/box.go"))) return d.resolve("jrt");
            for (Path d = from; d != null; d = d.getParent()) if (Files.isRegularFile(d.resolve("go/jrt/box.go"))) return d.resolve("go/jrt");
        }
        return null;
    }

    private static Set<String> words(Path jrt) throws Exception {

        if (jrt == null) return null;
        Set<String> out = new HashSet<>();
        try (Stream<Path> s = Files.list(jrt)) {
            for (Path p : (Iterable<Path>) s::iterator) {
                if (!p.toString().endsWith(".go") || p.toString().endsWith("_test.go")) continue;
                String t = Files.readString(p);
                for (int i = 0, n = t.length(); i < n; i++) {
                    if (!Character.isJavaIdentifierStart(t.charAt(i))) continue;
                    int e = i + 1;
                    while (e < n && Character.isJavaIdentifierPart(t.charAt(e))) e++;
                    out.add(t.substring(i, e));
                    i = e;
                }
            }
        }
        return out;
    }

    private static String cut(String s) {
        s = s.replaceAll("\\s+", " ").trim();
        return s.length() > 120 ? s.substring(0, 120) + "..." : s;
    }

    private static String wrap(Options o, String body, Set<String> imports) {

        Set<String> use = new TreeSet<>(imports);
        use.addAll(packages(o, body));
        StringBuilder b = new StringBuilder(o.header == null ? "" : "// " + o.header + "\n\n").append("package ").append(o.pkg).append("\n\n");
        List<String> std = new ArrayList<>(), ours = new ArrayList<>();
        for (String s : use) (s.contains("biobuzz") ? ours : std).add(s);
        if (use.size() == 1) b.append("import \"").append(use.iterator().next()).append("\"\n\n");
        else if (use.size() > 1) {
            b.append("import (\n");
            for (String s : std) b.append("\t\"").append(s).append("\"\n");
            if (!std.isEmpty() && !ours.isEmpty()) b.append('\n');
            for (String s : ours) b.append("\t\"").append(s).append("\"\n");
            b.append(")\n\n");
        }
        return b.append(body.strip()).append('\n').toString();
    }

    private static final Set<String> GOOS = Set.of("test", "aix", "android", "darwin", "dragonfly", "freebsd", "illumos", "ios", "js", "linux", "netbsd", "openbsd", "plan9", "solaris", "wasip1", "windows", "unix", "386", "amd64", "arm", "arm64",
            "loong64", "mips", "mips64", "mips64le", "mipsle", "ppc64", "ppc64le", "riscv64", "s390x", "wasm");

    static String fileName(String base, boolean tests) {

        String s = base.replaceAll("([a-z0-9])([A-Z])", "$1_$2").replaceAll("([A-Z]+)([A-Z][a-z])", "$1_$2").toLowerCase();
        if (tests) s = s.replaceAll("_test$", "");
        int i = s.lastIndexOf('_');
        if (i > 0 && GOOS.contains(s.substring(i + 1))) s = s.substring(0, i) + s.substring(i + 1);
        return s + (tests ? "_test.go" : ".go");
    }

    private static void collect(Model m, CompilationUnitTree u) {

        new TreeScanner<Void, Void>() {
            @Override
            public Void visitClass(ClassTree t, Void v) {
                Element e = m.element(t);
                if (e instanceof TypeElement c) {
                    m.own.add(c);
                    m.decl.put(c, t);
                }
                return super.visitClass(t, v);
            }

            @Override
            public Void visitMethod(MethodTree t, Void v) {
                m.decl.put(m.element(t), t);
                return super.visitMethod(t, v);
            }

            @Override
            public Void visitVariable(VariableTree t, Void v) {
                Element e = m.element(t);
                if (Model.isField(e)) m.decl.put(e, t);
                if (e != null && e.getKind() == ElementKind.ENUM_CONSTANT && t.getInitializer() instanceof NewClassTree n && n.getClassBody() != null) {
                    for (Tree x : n.getClassBody().getMembers()) if (x instanceof MethodTree) {
                        for (ExecutableElement o : javax.lang.model.util.ElementFilter.methodsIn(m.elements.getAllMembers(Model.typeOf(e)))) {
                            if (m.elements.overrides((ExecutableElement) m.element(x), o, (TypeElement) m.element(n.getClassBody()))) m.switched.add(o);
                        }
                    }
                }
                return super.visitVariable(t, v);
            }

            @Override
            public Void visitNewClass(NewClassTree t, Void v) {
                Element e = m.element(t);
                if (e != null) m.created.add(Model.typeOf(e));
                return super.visitNewClass(t, v);
            }

            @Override
            public Void visitIdentifier(IdentifierTree t, Void v) {
                Element e = m.element(t);
                if (Model.isLocal(e)) m.read.add(e);
                return null;
            }

            @Override
            public Void visitAssignment(AssignmentTree t, Void v) {
                if (!(Model.strip(t.getVariable()) instanceof IdentifierTree)) scan(t.getVariable(), v);
                return scan(t.getExpression(), v);
            }

            @Override
            public Void visitMethodInvocation(MethodInvocationTree t, Void v) {
                if (t.getMethodSelect() instanceof MemberSelectTree s && s.getIdentifier().toString().matches("get(Declared)?Fields?") && s.getExpression() instanceof MemberSelectTree x && x.getIdentifier().contentEquals("class")) m.looked.add(m.element(x.getExpression()));
                return super.visitMethodInvocation(t, v);
            }
        }.scan(u, null);
    }

    //---- manifest and files

    private static String string(String s) { return "\"" + s.replace("\\", "\\\\").replace("\"", "\\\"") + "\""; }

    private static void manifest(Model m, String pkg, String json) {

        Matcher x = Pattern.compile("(?m)^\\s*\"([^\"]+)\": \"([^\"]*)\",?$").matcher(json);
        boolean effects = false;
        int fx = json.indexOf("\"effects\"");
        while (x.find()) {
            effects = fx >= 0 && x.start() > fx;
            if (effects) m.importedFx.put(x.group(1), x.group(2));
            else if (x.group(1).contains(".") && !x.group(1).endsWith(".go")) {
                m.imported.put(x.group(1), pkg);
                m.goName.put(x.group(1), x.group(2));
            }
        }
    }

    private static int write(Options o, Model m, TreeMap<String, String> files, PrintStream out) throws Exception {

        Files.createDirectories(o.out);
        Path list = o.out.resolve("manifest.json");
        Map<String, String> had = new HashMap<>();
        if (Files.isRegularFile(list)) {
            Matcher x = Pattern.compile("(?m)^\\s*\"([^\"]+\\.go)\": \"([0-9a-f]+)\",?$").matcher(Files.readString(list));
            while (x.find()) had.put(x.group(1), x.group(2));
        }
        TreeMap<String, String> now = new TreeMap<>();
        String[] listed = o.out.toFile().list();
        Set<String> there = new HashSet<>(listed == null ? List.of() : Arrays.asList(listed));
        List<String> changed = new ArrayList<>();
        for (Map.Entry<String, String> f : files.entrySet()) {
            byte[] b = f.getValue().getBytes(StandardCharsets.UTF_8);
            String h = hash(b);
            now.put(f.getKey(), h);
            Path p = o.out.resolve(f.getKey());
            if (h.equals(had.get(f.getKey())) && there.contains(f.getKey())) continue;
            Files.write(p, b);
            changed.add(f.getKey());
        }
        int gone = 0;
        for (String f : had.keySet()) if (!now.containsKey(f)) gone += Files.deleteIfExists(o.out.resolve(f)) ? 1 : 0;
        int code = o.noFormat || changed.isEmpty() ? 0 : format(o, changed, out);

        StringBuilder b = new StringBuilder("{\n  \"package\": ").append(string(o.pkg)).append(",\n  \"files\": {\n");
        join(b, now);
        b.append("  },\n  \"classes\": {\n");
        TreeMap<String, String> classes = new TreeMap<>(), effects = new TreeMap<>();
        for (TypeElement t : m.own) classes.put(m.bin(t), m.typeName(t));
        for (Element e : m.decl.keySet()) {
            if (!(e instanceof ExecutableElement)) continue;
            String s = m.fx.summary(e);
            if (!s.isEmpty()) effects.put(m.fx.key(e), s);
        }
        join(b, classes);
        b.append("  },\n  \"effects\": {\n");
        join(b, effects);
        String text = b.append("  }\n}\n").toString();
        if (!Files.isRegularFile(list) || !Files.readString(list).equals(text)) Files.writeString(list, text);
        out.println(o.pkg + ": " + files.size() + " files, " + changed.size() + " changed" + (gone > 0 ? ", " + gone + " removed" : ""));
        return code;
    }

    private static void join(StringBuilder b, TreeMap<String, String> x) {
        int n = 0;
        for (Map.Entry<String, String> e : x.entrySet()) b.append("    ").append(string(e.getKey())).append(": ").append(string(e.getValue())).append(++n < x.size() ? ",\n" : "\n");
    }

    private static String hash(byte[] b) throws Exception {
        byte[] h = java.security.MessageDigest.getInstance("SHA-256").digest(b);
        StringBuilder s = new StringBuilder();
        for (int i = 0; i < 12; i++) s.append(String.format("%02x", h[i]));
        return s.toString();
    }

    private static int format(Options o, List<String> files, PrintStream out) throws Exception {

        String exe = o.gofmt;
        if (exe == null) {
            for (String d : System.getenv("PATH").split(File.pathSeparator)) {
                for (String n : new String[]{"gofmt.exe", "gofmt"}) if (exe == null && new File(d, n).isFile()) exe = new File(d, n).getPath();
            }
            if (exe == null) {
                out.println("gofmt not found, files left as they are");
                return 0;
            }
        }
        for (int i = 0; i < files.size(); i += 100) {
            List<String> cmd = new ArrayList<>(List.of(exe, "-w"));
            cmd.addAll(files.subList(i, Math.min(files.size(), i + 100)));
            Process p = new ProcessBuilder(cmd).directory(o.out.toFile()).redirectErrorStream(true).start();
            p.getOutputStream().close();
            String s = new String(p.getInputStream().readAllBytes(), StandardCharsets.UTF_8);
            if (p.waitFor() != 0) {
                out.print(s);
                return 1;
            }
        }
        return 0;
    }
}
