import com.sun.source.tree.Tree;
import com.sun.source.util.JavacTask;
import com.sun.source.util.TaskEvent;
import com.sun.source.util.TaskListener;
import com.sun.source.util.Trees;
import com.sun.tools.javac.api.BasicJavacTask;
import com.sun.tools.javac.api.ClientCodeWrapper;
import com.sun.tools.javac.code.Attribute;
import com.sun.tools.javac.code.Flags;
import com.sun.tools.javac.code.Scope;
import com.sun.tools.javac.code.Symbol;
import com.sun.tools.javac.code.Symbol.ClassSymbol;
import com.sun.tools.javac.code.Symbol.MethodSymbol;
import com.sun.tools.javac.code.Symbol.VarSymbol;
import com.sun.tools.javac.code.Type;
import com.sun.tools.javac.code.Types;
import com.sun.tools.javac.tree.JCTree;
import com.sun.tools.javac.tree.TreeScanner;

import java.io.BufferedReader;
import java.io.BufferedWriter;
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.io.OutputStream;
import java.io.OutputStreamWriter;
import java.io.PrintStream;
import java.io.PrintWriter;
import java.io.StringWriter;
import java.io.Writer;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.net.URI;
import java.nio.ByteBuffer;
import java.nio.CharBuffer;
import java.nio.charset.CharsetDecoder;
import java.nio.charset.CoderResult;
import java.nio.charset.StandardCharsets;
import java.nio.file.FileVisitResult;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.Paths;
import java.nio.file.SimpleFileVisitor;
import java.nio.file.StandardCopyOption;
import java.nio.file.attribute.BasicFileAttributes;
import java.security.MessageDigest;
import java.security.SecureRandom;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.Collections;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.TreeMap;
import java.util.TreeSet;
import java.util.concurrent.atomic.AtomicInteger;

import javax.lang.model.element.TypeElement;
import javax.tools.Diagnostic;
import javax.tools.DiagnosticCollector;
import javax.tools.FileObject;
import javax.tools.ForwardingJavaFileManager;
import javax.tools.JavaCompiler;
import javax.tools.JavaFileManager;
import javax.tools.JavaFileObject;
import javax.tools.SimpleJavaFileObject;
import javax.tools.StandardJavaFileManager;
import javax.tools.StandardLocation;
import javax.tools.ToolProvider;

//hot javac for bb: checks TeamCode and runs the translator without a jvm start
public class Server {

    static final int HUB_API = 25;
    static final JavaCompiler JAVAC = ToolProvider.getSystemJavaCompiler();
    static final AtomicInteger busy = new AtomicInteger();
    static volatile long lastUse = System.nanoTime();

    public static void main(String[] args) throws Exception {

        Path bb = Paths.get(args[0]);
        String id = args[1];
        long idleNanos = (long) (Double.parseDouble(args[2]) * 60e9);
        byte[] random = new byte[24];
        new SecureRandom().nextBytes(random);
        String token = hex(random);
        ServerSocket socket = new ServerSocket(0, 64, InetAddress.getByName("127.0.0.1"));
        Path info = bb.resolve("server.txt");
        String text = socket.getLocalPort() + "\n" + token + "\n" + ProcessHandle.current().pid() + "\n" + id + "\n";
        Path tmp = bb.resolve("server.txt." + ProcessHandle.current().pid());
        Files.write(tmp, text.getBytes(StandardCharsets.UTF_8));
        Files.move(tmp, info, StandardCopyOption.REPLACE_EXISTING, StandardCopyOption.ATOMIC_MOVE);

        Thread idle = new Thread(() -> watchIdle(info, text, idleNanos), "idle");
        idle.setDaemon(true);
        idle.start();
        while (true) {
            Socket s = socket.accept();
            Thread t = new Thread(null, () -> serve(s, token), "request", 64L << 20);
            t.setDaemon(true);
            t.start();
        }
    }

    //gone after the idle time, or when another server took over
    static void watchIdle(Path info, String text, long idleNanos) {

        boolean trimmed = false;
        while (true) {
            try {
                Thread.sleep(Math.min(5000, idleNanos / 2000000 + 1));
            }
            catch (InterruptedException e) {
                return;
            }
            long quiet = System.nanoTime() - lastUse;
            boolean mine = false;
            try {
                mine = new String(Files.readAllBytes(info), StandardCharsets.UTF_8).equals(text);
            }
            catch (IOException ignored) {
            }
            if (busy.get() == 0 && (quiet > idleNanos || !mine)) {
                try {
                    if (mine) Files.deleteIfExists(info);
                }
                catch (IOException ignored) {
                }
                Runtime.getRuntime().halt(0);
            }
            if (quiet < 10e9) trimmed = false;
            else if (!trimmed && busy.get() == 0) {
                System.gc();
                trimmed = true;
            }
        }
    }

    static void serve(Socket s, String token) {

        busy.incrementAndGet();
        try {
            s.setTcpNoDelay(true);
            BufferedReader in = new BufferedReader(new InputStreamReader(s.getInputStream(), StandardCharsets.UTF_8));
            Reply out = new Reply(s.getOutputStream());
            String got = in.readLine();
            if (got == null || !MessageDigest.isEqual(got.getBytes(StandardCharsets.UTF_8), token.getBytes(StandardCharsets.UTF_8))) return;
            List<String> args = new ArrayList<>();
            for (String l = in.readLine(); l != null && !l.isEmpty(); l = in.readLine()) args.add(unescape(l));
            lastUse = System.nanoTime();
            int code = 3;
            try {
                code = run(args, out);
            }
            catch (Throwable t) {
                out.line("T", "server: " + trace(t));
            }
            out.line("X", String.valueOf(code));
            out.flush();
            if (args.get(0).equals("stop")) Runtime.getRuntime().halt(0);
        }
        catch (IOException ignored) {
        }
        finally {
            lastUse = System.nanoTime();
            busy.decrementAndGet();
            try {
                s.close();
            }
            catch (IOException ignored) {
            }
        }
    }

    static int run(List<String> args, Reply out) throws Exception {

        List<String> rest = args.subList(1, args.size());
        switch (args.get(0)) {
            case "ping":
                Runtime r = Runtime.getRuntime();
                out.line("N", "heap_mb=" + (r.totalMemory() - r.freeMemory() >> 20) + " of " + (r.totalMemory() >> 20));
                return 0;
            case "stop":
                return 0;
            case "check":
                return Checker.of(rest.get(0), rest.get(1), rest.get(2)).check(rest.subList(3, rest.size()), out);
            case "translate":
                return Translator.run(rest.get(0), rest.subList(1, rest.size()), out);
            default:
                out.line("T", "no such request: " + args.get(0));
                return 2;
        }
    }

    static String trace(Throwable t) {

        StringWriter w = new StringWriter();
        t.printStackTrace(new PrintWriter(w));
        return w.toString();
    }

    static class Reply {
        final Writer w;

        Reply(OutputStream o) {
            w = new BufferedWriter(new OutputStreamWriter(o, StandardCharsets.UTF_8));
        }

        synchronized void line(String kind, String... parts) throws IOException {

            w.write(kind);
            for (String p : parts) {
                w.write('\t');
                w.write(escape(p));
            }
            w.write('\n');
        }

        synchronized void flush() throws IOException {
            w.flush();
        }
    }

    static String escape(String s) {
        return s == null ? "" : s.replace("\\", "\\\\").replace("\r", "").replace("\n", "\\n").replace("\t", "\\t");
    }

    static String unescape(String s) {

        if (s.indexOf('\\') < 0) return s;
        StringBuilder b = new StringBuilder();
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            if (c != '\\' || i + 1 == s.length()) {
                b.append(c);
                continue;
            }
            char n = s.charAt(++i);
            b.append(n == 'n' ? '\n' : n == 't' ? '\t' : n);
        }
        return b.toString();
    }

    static String hex(byte[] b) {

        StringBuilder s = new StringBuilder();
        for (byte x : b) s.append(Character.forDigit(x >> 4 & 15, 16)).append(Character.forDigit(x & 15, 16));
        return s.toString();
    }

    static String sha(byte[] b) {

        try {
            return hex(MessageDigest.getInstance("SHA-256").digest(b));
        }
        catch (Exception e) {
            throw new IllegalStateException(e);
        }
    }

    //same size and mtime = same file, unless it was written within 2 s of the last look
    static class Sources {
        static class Entry {
            long size, mtime, seen;
            String hash;
            byte[] text;
        }

        private final Map<String, Entry> known = new HashMap<>();

        Map<String, Entry> scan(List<String> dirs) throws IOException {

            Map<String, Entry> now = new TreeMap<>();
            for (String d : dirs) {
                Path root = Paths.get(d);
                if (!Files.isDirectory(root)) continue;
                Files.walkFileTree(root, new SimpleFileVisitor<Path>() {
                    @Override
                    public FileVisitResult visitFile(Path p, BasicFileAttributes a) throws IOException {

                        if (!p.toString().endsWith(".java")) return FileVisitResult.CONTINUE;
                        String key = p.toString().replace('\\', '/');
                        long mtime = a.lastModifiedTime().toMillis();
                        Entry e = known.get(key);
                        if (e == null || e.size != a.size() || e.mtime != mtime || e.seen - mtime < 2000) {
                            e = new Entry();
                            e.seen = System.currentTimeMillis();
                            e.size = a.size();
                            e.mtime = mtime;
                            e.text = Files.readAllBytes(p);
                            e.hash = sha(e.text);
                            known.put(key, e);
                        }
                        now.put(key, e);
                        return FileVisitResult.CONTINUE;
                    }
                });
            }
            known.keySet().retainAll(now.keySet());
            return now;
        }
    }

    //Trusted: javac hands these back unwrapped
    @ClientCodeWrapper.Trusted
    static class TextSource extends SimpleJavaFileObject {
        final String path, text;

        TextSource(String path, byte[] text) {
            super(new File(path).toURI(), Kind.SOURCE);
            this.path = path;
            this.text = new String(text, StandardCharsets.UTF_8);
        }

        @Override
        public CharSequence getCharContent(boolean ignore) {
            return text;
        }

        int line(int pos) {

            int n = 1;
            for (int i = 0; i < pos; i++) if (text.charAt(i) == '\n') n++;
            return n;
        }
    }

    @ClientCodeWrapper.Trusted
    static class ClassObject extends SimpleJavaFileObject {
        final String name;
        byte[] bytes = new byte[0];

        ClassObject(String name) {
            super(URI.create("mem:///" + name.replace('.', '/') + ".class"), Kind.CLASS);
            this.name = name;
        }

        @Override
        public InputStream openInputStream() {
            return new ByteArrayInputStream(bytes);
        }

        @Override
        public OutputStream openOutputStream() {
            return new ByteArrayOutputStream() {
                @Override
                public void close() {
                    bytes = toByteArray();
                }
            };
        }
    }

    @ClientCodeWrapper.Trusted
    static class Memory extends ForwardingJavaFileManager<JavaFileManager> {
        final Map<String, List<ClassObject>> packages = new HashMap<>();
        final Map<String, List<ClassObject>> made = new HashMap<>();

        Memory(JavaFileManager base, Collection<ClassObject> classes) {

            super(base);
            for (ClassObject c : classes) {
                int dot = c.name.lastIndexOf('.');
                packages.computeIfAbsent(dot < 0 ? "" : c.name.substring(0, dot), k -> new ArrayList<>()).add(c);
            }
        }

        @Override
        public Iterable<JavaFileObject> list(Location where, String pkg, Set<JavaFileObject.Kind> kinds, boolean recurse) throws IOException {

            Iterable<JavaFileObject> base = super.list(where, pkg, kinds, recurse);
            List<ClassObject> mine = where == StandardLocation.CLASS_PATH && kinds.contains(JavaFileObject.Kind.CLASS) ? packages.get(pkg) : null;
            if (mine == null) return base;
            List<JavaFileObject> both = new ArrayList<>(mine);
            for (JavaFileObject o : base) both.add(o);
            return both;
        }

        @Override
        public String inferBinaryName(Location where, JavaFileObject o) {
            return o instanceof ClassObject ? ((ClassObject) o).name : super.inferBinaryName(where, o);
        }

        @Override
        public boolean isSameFile(FileObject a, FileObject b) {

            if (a instanceof SimpleJavaFileObject || b instanceof SimpleJavaFileObject) return a == b;
            return super.isSameFile(a, b);
        }

        @Override
        public synchronized JavaFileObject getJavaFileForOutput(Location where, String name, JavaFileObject.Kind kind, FileObject from) {

            ClassObject o = new ClassObject(name);
            made.computeIfAbsent(from instanceof TextSource ? ((TextSource) from).path : "", k -> new ArrayList<>()).add(o);
            return o;
        }
    }

    static List<File> readClasspath(String file, String kind) throws IOException {

        List<File> out = new ArrayList<>();
        for (String l : Files.readAllLines(Paths.get(file), StandardCharsets.UTF_8)) if (l.startsWith(kind + "\t")) out.add(new File(l.substring(kind.length() + 1)));
        return out;
    }

    static class Checker {
        private static final Map<String, Checker> all = new HashMap<>();

        private final StandardJavaFileManager files;
        private final Api api;
        private final Sources sources = new Sources();

        //the last tree that passed: hashes, classes and shapes per file
        private Map<String, String> good;
        private final Map<String, List<ClassObject>> classes = new HashMap<>();
        private final Map<String, String> shapes = new HashMap<>();

        Checker(String cpFile, String apiFile) throws IOException {

            files = JAVAC.getStandardFileManager(null, Locale.US, StandardCharsets.UTF_8);
            files.setLocation(StandardLocation.PLATFORM_CLASS_PATH, readClasspath(cpFile, "boot"));
            files.setLocation(StandardLocation.CLASS_PATH, readClasspath(cpFile, "cp"));
            api = new Api(apiFile);
        }

        //products: which Kotlin classes, R and library classes gradle has made; javac keeps what it has read of the old ones
        static synchronized Checker of(String cpFile, String apiFile, String products) throws IOException {

            String key = cpFile + sha(Files.readAllBytes(Paths.get(cpFile))) + apiFile + products;
            Checker c = all.get(key);
            if (c == null) {
                for (Checker old : all.values()) {
                    synchronized (old) {
                        old.files.close();
                    }
                }
                all.clear();
                c = new Checker(cpFile, apiFile);
                all.put(key, c);
            }
            return c;
        }

        synchronized int check(List<String> dirs, Reply out) throws IOException {

            long t0 = System.nanoTime();
            Map<String, Sources.Entry> now = sources.scan(dirs);
            boolean full = good == null || !good.keySet().equals(now.keySet());
            Set<String> changed = new TreeSet<>();
            for (Map.Entry<String, Sources.Entry> e : now.entrySet()) if (full || !e.getValue().hash.equals(good.get(e.getKey()))) changed.add(e.getKey());
            out.line("N", "files=" + now.size());
            if (now.isEmpty()) {
                out.line("E", String.valueOf(dirs), "0", "0", "no Java files here");
                return 1;
            }
            if (changed.isEmpty()) {
                out.line("N", "mode=unchanged");
                return 0;
            }

            //only the changed files, against the classes of the rest; if what others can see of them changed, everything
            Pass pass = null;
            if (!full && changed.size() <= now.size() / 3) {
                List<ClassObject> others = new ArrayList<>();
                for (Map.Entry<String, List<ClassObject>> e : classes.entrySet()) if (!changed.contains(e.getKey())) others.addAll(e.getValue());
                pass = new Pass(changed, now, others);
                boolean same = true;
                for (String f : changed) same &= !pass.shape(f).isEmpty() && pass.shape(f).equals(shapes.get(f));
                if (!same) pass = null;
                else out.line("N", "mode=" + changed.size() + " changed");
            }
            if (pass == null) {
                pass = new Pass(now.keySet(), now, Collections.<ClassObject>emptyList());
                out.line("N", "mode=all");
            }
            for (String[] e : pass.errors) out.line("E", e);
            out.line("N", "ms=" + (System.nanoTime() - t0) / 1000000);
            if (!pass.errors.isEmpty()) return 1;

            for (String f : pass.compiled) {
                classes.put(f, pass.memory.made.getOrDefault(f, Collections.<ClassObject>emptyList()));
                shapes.put(f, pass.shape(f));
            }
            classes.keySet().retainAll(now.keySet());
            shapes.keySet().retainAll(now.keySet());
            good = new HashMap<>();
            for (Map.Entry<String, Sources.Entry> e : now.entrySet()) good.put(e.getKey(), e.getValue().hash);
            return 0;
        }

        class Pass {
            final Set<String> compiled;
            final Memory memory;
            final List<String[]> errors = new ArrayList<>();
            private final Map<String, StringBuilder> shape = new HashMap<>();

            Pass(Set<String> paths, Map<String, Sources.Entry> now, List<ClassObject> others) {

                compiled = new TreeSet<>(paths);
                memory = new Memory(files, others);
                List<JavaFileObject> units = new ArrayList<>();
                for (String p : compiled) {
                    units.add(new TextSource(p, now.get(p).text));
                    int at = notUtf8(now.get(p).text);
                    if (at < 0) continue;
                    int line = 1;
                    for (int i = 0; i < at; i++) if (now.get(p).text[i] == '\n') line++;
                    errors.add(new String[]{p, String.valueOf(line), "0", String.format("unmappable character (0x%02X) for encoding UTF-8", now.get(p).text[at])});
                }
                DiagnosticCollector<JavaFileObject> seen = new DiagnosticCollector<>();
                List<String> options = Arrays.asList("-source", "8", "-target", "8", "-Xlint:-options", "-proc:none", "-implicit:none", "-g:none", "-nowarn", "-Xmaxerrs", "1000");
                StringWriter extra = new StringWriter();
                JavacTask task = (JavacTask) JAVAC.getTask(extra, memory, seen, options, null, units);
                Trees trees = Trees.instance(task);
                Types types = Types.instance(((BasicJavacTask) task).getContext());
                List<String[]> tooNew = new ArrayList<>();
                task.addTaskListener(new TaskListener() {
                    @Override
                    public void finished(TaskEvent e) {

                        TypeElement type = e.getTypeElement();
                        if (e.getKind() != TaskEvent.Kind.ANALYZE || type == null || !(e.getSourceFile() instanceof TextSource)) return;
                        Tree tree = trees.getTree(type);
                        if (!(tree instanceof JCTree.JCClassDecl)) return;
                        TextSource from = (TextSource) e.getSourceFile();
                        shapeOf((ClassSymbol) type, types, shape.computeIfAbsent(from.path, k -> new StringBuilder()));
                        api.scan((JCTree.JCClassDecl) tree, from, types, tooNew);
                    }
                });
                boolean ok = task.call();
                for (Diagnostic<? extends JavaFileObject> d : seen.getDiagnostics()) if (d.getKind() == Diagnostic.Kind.ERROR) errors.add(describe(d));
                errors.addAll(tooNew);
                if (!ok && errors.isEmpty()) errors.add(new String[]{"", "0", "0", "javac failed: " + extra});
            }

            String shape(String file) {

                StringBuilder b = shape.get(file);
                return b == null ? "" : sha(b.toString().getBytes(StandardCharsets.UTF_8));
            }
        }
    }

    //gradle's javac takes no other encoding. -1 if it's fine
    static int notUtf8(byte[] b) {

        ByteBuffer in = ByteBuffer.wrap(b);
        CharsetDecoder d = StandardCharsets.UTF_8.newDecoder();
        CharBuffer some = CharBuffer.allocate(8192);
        while (true) {
            CoderResult r = d.decode(in, some, true);
            if (r.isError()) return in.position();
            if (r.isUnderflow()) return -1;
            some.clear();
        }
    }

    static String[] describe(Diagnostic<? extends JavaFileObject> d) {

        JavaFileObject from = d.getSource();
        String path = from instanceof TextSource ? ((TextSource) from).path : from == null ? "" : from.getName();
        return new String[]{path, String.valueOf(Math.max(0, d.getLineNumber())), String.valueOf(Math.max(0, d.getColumnNumber())), d.getMessage(Locale.US)};
    }

    //everything another file can see of a class; method bodies and private members aren't in it
    static void shapeOf(ClassSymbol c, Types types, StringBuilder b) {

        long kinds = Flags.StandardFlags | Flags.VARARGS | Flags.DEFAULT | Flags.DEPRECATED | Flags.ENUM | Flags.INTERFACE | Flags.ANNOTATION;
        b.append("class ").append(c.flags() & kinds).append(' ').append(c.flatName());
        for (Type t : c.type.getTypeArguments()) b.append(" <").append(t).append(':').append(types.getBounds((Type.TypeVar) t));
        b.append(" extends ").append(types.supertype(c.type)).append(" implements ").append(types.interfaces(c.type));
        marks(c, b);
        for (Symbol s : c.members().getSymbols(Scope.LookupKind.NON_RECURSIVE)) {
            if ((s.flags() & Flags.PRIVATE) != 0 && !(s instanceof ClassSymbol)) continue;
            b.append('\n').append(s.flags() & kinds).append(' ').append(s.name);
            if (s instanceof ClassSymbol) {
                b.append(" {");
                shapeOf((ClassSymbol) s, types, b);
                b.append('}');
                continue;
            }
            if (s instanceof MethodSymbol) {
                for (Type t : s.type.getTypeArguments()) b.append(" <").append(t).append(':').append(types.getBounds((Type.TypeVar) t));
                b.append(((MethodSymbol) s).defaultValue);
            }
            b.append(' ').append(s.type).append(' ').append(s.type.getThrownTypes());
            Object v = s instanceof VarSymbol ? ((VarSymbol) s).getConstValue() : null;
            if (v != null) b.append(" = ").append(v.getClass().getSimpleName()).append(' ').append(v);
            marks(s, b);
        }
    }

    static void marks(Symbol s, StringBuilder b) {
        for (Attribute.Compound a : s.getAnnotationMirrors()) b.append(' ').append(a);
    }

    //the hub runs Android 7.1: android.jar also has newer calls (List.of, String.isBlank, java.nio.file) that compile here
    static class Api {
        private final Map<String, String> since = new HashMap<>();

        Api(String file) throws IOException {

            for (String l : Files.readAllLines(Paths.get(file), StandardCharsets.UTF_8)) {
                int tab = l.indexOf('\t');
                if (tab > 0) since.put(l.substring(tab + 1), l.substring(0, tab));
            }
        }

        void scan(JCTree.JCClassDecl tree, TextSource from, Types types, List<String[]> out) {

            new TreeScanner() {
                @Override
                public void visitIdent(JCTree.JCIdent t) {
                    look(t.sym, t.pos);
                }

                @Override
                public void visitSelect(JCTree.JCFieldAccess t) {

                    super.visitSelect(t);
                    look(t.sym, t.pos);
                }

                @Override
                public void visitNewClass(JCTree.JCNewClass t) {

                    super.visitNewClass(t);
                    look(t.constructor, t.pos);
                }

                @Override
                public void visitReference(JCTree.JCMemberReference t) {

                    super.visitReference(t);
                    look(t.sym, t.pos);
                }

                void look(Symbol s, int pos) {

                    if (s == null) return;
                    String key, shown;
                    if (s instanceof ClassSymbol) {
                        key = slashed((ClassSymbol) s);
                        shown = ((ClassSymbol) s).className();
                    }
                    else if (s.owner instanceof ClassSymbol && (s instanceof MethodSymbol || s instanceof VarSymbol)) {
                        String owner = slashed((ClassSymbol) s.owner);
                        if (!owner.startsWith("java") && !owner.startsWith("android/")) return;
                        shown = ((ClassSymbol) s.owner).className() + "." + s.name;
                        key = since.containsKey(owner) ? owner : owner + "#" + s.name + (s instanceof MethodSymbol ? descriptor(s, types) : "");
                    }
                    else return;
                    String level = since.get(key);
                    if (level != null) out.add(new String[]{from.path, String.valueOf(from.line(pos)), String.valueOf(pos - from.text.lastIndexOf('\n', pos)), shown + " needs Android API " + level + ", the Control Hub has " + HUB_API + " (Java 8 only, AGENTS.md)"});
                }
            }.scan(tree);
        }

        static String slashed(ClassSymbol c) {
            return c.flatName().toString().replace('.', '/');
        }

        static String descriptor(Symbol s, Types types) {

            StringBuilder b = new StringBuilder("(");
            for (Type p : s.type.getParameterTypes()) describe(types.erasure(p), b);
            b.append(')');
            describe(types.erasure(s.type.getReturnType()), b);
            return b.toString();
        }

        static void describe(Type t, StringBuilder b) {

            switch (t.getKind()) {
                case ARRAY:
                    b.append('[');
                    describe(((Type.ArrayType) t).elemtype, b);
                    break;
                case BOOLEAN:
                    b.append('Z');
                    break;
                case BYTE:
                    b.append('B');
                    break;
                case SHORT:
                    b.append('S');
                    break;
                case INT:
                    b.append('I');
                    break;
                case LONG:
                    b.append('J');
                    break;
                case CHAR:
                    b.append('C');
                    break;
                case FLOAT:
                    b.append('F');
                    break;
                case DOUBLE:
                    b.append('D');
                    break;
                case VOID:
                    b.append('V');
                    break;
                default:
                    b.append('L').append(slashed((ClassSymbol) t.tsym)).append(';');
            }
        }
    }

    //J2G.run(args, out), recompiled whenever a file of the translator changes
    static class Translator {
        private static String loaded = "";
        private static Method run;

        static synchronized int run(String dir, List<String> args, Reply out) throws Exception {

            long t0 = System.nanoTime();
            if (!load(dir, out)) return 1;
            ByteArrayOutputStream bytes = new ByteArrayOutputStream();
            PrintStream print = new PrintStream(bytes, true, "UTF-8");
            PrintWriter writer = new PrintWriter(new OutputStreamWriter(print, StandardCharsets.UTF_8), true);
            Class<?> sink = run.getParameterTypes()[1];
            Object from = run.getParameterTypes()[0] == String[].class ? args.toArray(new String[0]) : new ArrayList<>(args);
            int code = 0;
            try {
                Object r = run.invoke(null, from, sink.isAssignableFrom(PrintStream.class) ? print : writer);
                if (r instanceof Integer) code = (Integer) r;
                else if (r instanceof Boolean) code = (Boolean) r ? 0 : 1;
            }
            catch (InvocationTargetException e) {
                code = 1;
                writer.print(trace(e.getCause()));
            }
            writer.flush();
            String text = bytes.toString("UTF-8");
            if (!text.isEmpty()) out.line("T", text);
            out.line("N", "ms=" + (System.nanoTime() - t0) / 1000000);
            return code;
        }

        static boolean load(String dir, Reply out) throws Exception {

            File[] found = new File(dir).listFiles((d, n) -> n.endsWith(".java") && !n.equals("Server.java"));
            if (found == null || found.length == 0) {
                out.line("E", dir, "0", "0", "no translator here (J2G.java)");
                return false;
            }
            List<JavaFileObject> units = new ArrayList<>();
            StringBuilder key = new StringBuilder();
            Arrays.sort(found);
            for (File f : found) {
                byte[] text = Files.readAllBytes(f.toPath());
                key.append(f).append(sha(text));
                units.add(new TextSource(f.getPath().replace('\\', '/'), text));
            }
            if (key.toString().equals(loaded)) return true;

            List<String> options = new ArrayList<>(Arrays.asList("-proc:none", "-nowarn", "-g"));
            for (String p : new String[]{"api", "code", "comp", "file", "jvm", "main", "model", "parser", "processing", "resources", "tree", "util"}) options.addAll(Arrays.asList("--add-exports", "jdk.compiler/com.sun.tools.javac." + p + "=ALL-UNNAMED"));
            DiagnosticCollector<JavaFileObject> seen = new DiagnosticCollector<>();
            Map<String, byte[]> made = new HashMap<>();
            try (StandardJavaFileManager base = JAVAC.getStandardFileManager(null, Locale.US, StandardCharsets.UTF_8)) {
                Memory memory = new Memory(base, Collections.<ClassObject>emptyList());
                StringWriter extra = new StringWriter();
                boolean ok = JAVAC.getTask(extra, memory, seen, options, null, units).call();
                for (Diagnostic<? extends JavaFileObject> d : seen.getDiagnostics()) if (d.getKind() == Diagnostic.Kind.ERROR) out.line("E", describe(d));
                if (!ok) {
                    if (extra.getBuffer().length() > 0) out.line("T", extra.toString());
                    return false;
                }
                for (List<ClassObject> l : memory.made.values()) for (ClassObject c : l) made.put(c.name, c.bytes);
            }
            ClassLoader loader = new ClassLoader(Server.class.getClassLoader()) {
                @Override
                protected Class<?> findClass(String name) throws ClassNotFoundException {

                    byte[] b = made.get(name);
                    if (b == null) throw new ClassNotFoundException(name);
                    return defineClass(name, b, 0, b.length);
                }
            };
            Method found2 = null;
            for (Method m : loader.loadClass("J2G").getDeclaredMethods()) if (m.getName().equals("run") && m.getParameterTypes().length == 2 && java.lang.reflect.Modifier.isStatic(m.getModifiers())) found2 = m;
            if (found2 == null) {
                out.line("E", dir + "/J2G.java", "0", "0", "J2G has no static run(args, out)");
                return false;
            }
            found2.setAccessible(true);
            run = found2;
            loaded = key.toString();
            return true;
        }
    }
}
