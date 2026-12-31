import java.io.*; import java.nio.charset.*; import java.nio.file.*; import java.util.*; import java.util.function.*;
public class Fuzz {
    static long x = 88172645463325252L;
    static int next(int n) { x ^= x << 13; x ^= x >>> 7; x ^= x << 17; return (int) ((x >>> 1) % n); }
    static String str(String abc, int max) { int n = next(max); StringBuilder b = new StringBuilder(); for (int i = 0; i < n; i++) b.append(abc.charAt(next(abc.length()))); return b.toString(); }
    static String t(java.util.concurrent.Callable<Object> c) { try { return "=" + c.call(); } catch (Throwable e) { return "!" + e.getClass().getSimpleName() + ": " + e.getMessage(); } }
    static String e(String s) { return s.replace("\\", "\\\\").replace("\n", "\\n").replace("\r", "\\r").replace("\t", "\\t").replace("\f", "\\f").replace("\0", "\\0"); }
    static String props(String s) throws IOException { Properties p = new Properties(); p.load(new StringReader(s)); StringBuilder b = new StringBuilder(); for (String k : new TreeSet<>(p.stringPropertyNames())) b.append(k).append('>').append(p.getProperty(k)).append(';'); return b.toString(); }
    static String lines(BufferedReader r) throws IOException { StringBuilder b = new StringBuilder(); for (String s; (s = r.readLine()) != null; ) b.append('<').append(s).append('>'); return b.toString(); }
    public static void main(String[] a) throws Exception {
        PrintStream o = new PrintStream(new BufferedOutputStream(new FileOutputStream(a[0])), false, "UTF-8");
        for (int i = 0; i < 60000; i++) { String s = str("ab=: \\\\\\\n\n\r#!u0041\t\f", 24); o.print("P" + e(t(() -> props(s))) + "\n"); }
        for (int i = 0; i < 60000; i++) {
            String s = str("abC::..//\\\\ ", 11), u = str("abC::..//\\\\ ", 9);
            o.print("N" + e(t(() -> { Path p = Paths.get(s); return p + "|" + p.getParent() + "|" + p.getFileName() + "|" + p.getRoot() + "|" + p.isAbsolute() + "|" + p.normalize() + "|" + p.getNameCount() + "|" + p.toFile() + "|" + p.hashCode(); })) + "\n");
            o.print("R" + e(t(() -> { Path p = Paths.get(s), q = Paths.get(u); return p.resolve(q) + "|" + p.resolveSibling(q) + "|" + p.endsWith(q) + "|" + p.startsWith(q) + "|" + p.compareTo(q) + "|" + p.equals(q); })) + "\n");
            o.print("F" + e(t(() -> { File p = new File(s), q = new File(p, u); return p + "|" + p.getName() + "|" + p.getParent() + "|" + p.isAbsolute() + "|" + q + "|" + q.getName() + "|" + q.getParent() + "|" + p.compareTo(new File(u)) + "|" + q.hashCode(); })) + "\n");
        }
        int[] bytes = {'a', '\n', '\r', 0x80, 0xbf, 0xc2, 0xc3, 0xa9, 0xe0, 0xe2, 0x98, 0x83, 0xed, 0xa0, 0xef, 0xf0, 0x90, 0x9f, 0x8f, 0xf4, 0xf5, 0xff, 0xc0, 'z'};
        for (int i = 0; i < 100000; i++) {
            byte[] b = new byte[next(9)]; for (int k = 0; k < b.length; k++) b[k] = (byte) bytes[next(bytes.length)];
            o.print("U" + e(t(() -> { StringBuilder s = new StringBuilder(); for (char c : new String(b, StandardCharsets.UTF_8).toCharArray()) s.append((int) c).append(' '); return s; })) + "\n");
            o.print("L" + e(t(() -> lines(new BufferedReader(new InputStreamReader(new ByteArrayInputStream(b), StandardCharsets.UTF_8))))) + "\n");
            o.print("C" + e(t(() -> { Reader r = new InputStreamReader(new ByteArrayInputStream(b), StandardCharsets.UTF_8); StringBuilder s = new StringBuilder(); for (int c; (c = r.read()) >= 0; ) s.append(c).append(' '); return s; })) + "\n");
        }
        Path f = Files.createTempFile("fuzz", ".txt");
        for (int i = 0; i < 6000; i++) {
            byte[] b = new byte[next(9)]; for (int k = 0; k < b.length; k++) b[k] = (byte) bytes[next(bytes.length)];
            Files.write(f, b);
            o.print("A" + e(t(() -> Files.readAllLines(f, StandardCharsets.UTF_8))) + "\n");
            o.print("B" + e(t(() -> { try (BufferedReader r = Files.newBufferedReader(f, StandardCharsets.UTF_8)) { return lines(r); } })) + "\n");
        }
        for (int i = 1; i < a.length; i++) { final String n = a[i]; o.print("Q" + e(t(() -> { Properties p = new Properties(); try (InputStream in = Files.newInputStream(Paths.get(n))) { p.load(in); } StringBuilder b = new StringBuilder(); for (String k : new TreeSet<>(p.stringPropertyNames())) b.append(k).append('>').append(p.getProperty(k)).append(';'); return b; })) + "\n"); }
        o.close();
    }
}
