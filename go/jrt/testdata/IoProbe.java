import java.io.*; import java.nio.*; import java.nio.charset.*; import java.nio.file.*; import java.time.*; import java.time.temporal.*; import java.util.*; import java.util.zip.*;
import org.junit.*;
public class IoProbe {
    static PrintStream o;
    interface B { Object run() throws Exception; }
    static String root;
    static String clean(String s) { return s == null ? "null" : s.replace(root, "ROOT").replace("\r", "\\r").replace("\n", "\\n").replace("\0", "\\0"); }
    static void t(String n, B b) {
        String r;
        try { r = "=" + b.run(); } catch (Throwable e) { r = "!" + e.getClass().getSimpleName() + ": " + e.getMessage(); }
        o.print(n + "|" + clean(r) + "\n");
    }
    static Object v(Runnable r) { r.run(); return "ok"; }
    static final String[] PATHS = {"", ".", "..", "a", "a/b", "a\\b", "a//b/", "/a", "\\a", "C:", "C:/", "C:\\a\\..\\b", "C:a", "c:/A/b.txt", "a/./b", "a/../..", "../a", "//srv/share/x", "\\\\srv\\share\\x\\y", "a/b/c.tar.gz", "x ", "a b/c", "/", "h\u00e9/\u2603", "a/..", "./a", "C:/..", "a/b/..", "../../x", "/C:/x", "\\\\\\a"};
    static String esc(byte[] b) { StringBuilder s = new StringBuilder(); for (byte x : b) s.append(String.format("%02x", x)); return s.toString(); }
    static byte[] all(InputStream in) throws IOException { ByteArrayOutputStream out = new ByteArrayOutputStream(); byte[] b = new byte[7]; for (int n; (n = in.read(b)) > 0; ) out.write(b, 0, n); return out.toByteArray(); }
    static String lines(BufferedReader r) throws IOException { List<String> l = new ArrayList<>(); for (String s; (s = r.readLine()) != null; ) l.add("<" + s + ">"); r.close(); return l.toString(); }
    static byte[] gz(byte[] b) throws IOException { ByteArrayOutputStream out = new ByteArrayOutputStream(); try (GZIPOutputStream z = new GZIPOutputStream(out)) { z.write(b); } return out.toByteArray(); }
    static String props(String s) throws IOException { Properties p = new Properties(); p.load(new StringReader(s)); return new TreeMap<Object, Object>(p).toString(); }
    static String props8(byte[] b) throws IOException { Properties p = new Properties(); p.load(new ByteArrayInputStream(b)); return new TreeMap<Object, Object>(p).toString(); }

    public static void main(String[] a) throws Exception {
        o = new PrintStream(new FileOutputStream(a[1]), false, "UTF-8");
        Path r = Paths.get(a[0]).toAbsolutePath(); root = r.toString();
        Files.createDirectories(r);
        for (String s : PATHS) {
            t("path " + s, () -> { Path p = Paths.get(s); return p + " | " + p.getParent() + " | " + p.getFileName() + " | " + p.getRoot() + " | " + p.isAbsolute() + " | " + p.normalize() + " | " + p.getNameCount() + " | " + p.resolve("z") + " | " + p.resolveSibling("z") + " | " + p.toFile() + " | " + p.hashCode(); });
            t("file " + s, () -> { File f = new File(s); return f.getPath() + " | " + f.getName() + " | " + f.getParent() + " | " + f.isAbsolute() + " | " + new File(f, "k") + " | " + new File(f, "/k/") + " | " + f.hashCode() + " | " + new File(s, s); });
        }
        String[] q = {"a/b", "/x", "C:x", "D:/q", "", "..", "A\\B"};
        for (String x : new String[]{"a/b", "C:/m", "C:", "", "/r", "//s/h/", "c:\\a\\b"}) for (String y : q)
            t("resolve " + x + " " + y, () -> { Path p = Paths.get(x), z = Paths.get(y); return p.resolve(z) + " | " + p.resolveSibling(z) + " | " + p.endsWith(z) + " | " + p.startsWith(z) + " | " + p.equals(z) + " | " + Integer.signum(p.compareTo(z)) + " | " + Integer.signum(new File(x).compareTo(new File(y))); });
        for (String s : new String[]{"/a<b", "/ab:", "/C:x", "//s/h/a:b", "C:/a/b<c", "/:", "\\a\\b?", "a<b", "a:b", "ab?", "a\u0001", "a\"", "a|b", "C:/x:y", "//srv", "//", "a /b"}) t("bad " + clean(s), () -> Paths.get(s));
        t("get more", () -> Paths.get("a", "b", "", "c/d"));
        t("get null", () -> Paths.get((String) null));

        Path d = r.resolve("d");
        t("mk", () -> Files.createDirectories(d.resolve("x/y")));
        t("mk again", () -> Files.createDirectories(d.resolve("x/y")));
        t("write", () -> Files.write(d.resolve("f.txt"), "l1\nl2\r\nl3\rl4\n\nend".getBytes("UTF-8")));
        t("mk over file", () -> Files.createDirectories(d.resolve("f.txt")));
        t("mk under file", () -> Files.createDirectories(d.resolve("f.txt/sub/z")));
        t("size", () -> Files.size(d.resolve("f.txt")));
        t("size no", () -> Files.size(d.resolve("nope")));
        t("read no", () -> Files.readAllBytes(d.resolve("nope")));
        t("read no2", () -> Files.readAllBytes(d.resolve("no/nope")));
        t("read under file", () -> Files.readAllBytes(d.resolve("f.txt/nope")));
        t("read dir", () -> Files.readAllBytes(d));
        t("write dir", () -> Files.write(d, new byte[1]));
        t("write no", () -> Files.write(d.resolve("no/f"), new byte[1]));
        t("lines", () -> Files.readAllLines(d.resolve("f.txt"), StandardCharsets.UTF_8));
        t("lines size", () -> Files.readAllLines(d.resolve("f.txt"), StandardCharsets.UTF_8).size());
        t("lines no", () -> Files.readAllLines(d.resolve("nope"), StandardCharsets.UTF_8));
        t("empty", () -> { Files.write(d.resolve("e"), new byte[0]); return Files.readAllLines(d.resolve("e"), StandardCharsets.UTF_8).size(); });
        t("one nl", () -> { Files.write(d.resolve("e"), "\n".getBytes()); return Files.readAllLines(d.resolve("e"), StandardCharsets.UTF_8); });
        t("two cr", () -> { Files.write(d.resolve("e"), "\r\r\n\n\r".getBytes()); return Files.readAllLines(d.resolve("e"), StandardCharsets.UTF_8).size(); });
        byte[][] bad = {{(byte) 0xff}, {'a', (byte) 0xc3}, {(byte) 0xe2, (byte) 0x98, 'x'}, {(byte) 0xe2, (byte) 0x98, (byte) 0x83, 'k'}, {(byte) 0xf0, (byte) 0x9f, (byte) 0x98, (byte) 0x80}, {(byte) 0xf0, (byte) 0x9f, 'a'}, {(byte) 0xed, (byte) 0xa0, (byte) 0x80}, {(byte) 0xc0, (byte) 0x80}, {(byte) 0xe2, 'x', 'y', 'z'}, {(byte) 0xf5, 1, 2, 3}, {(byte) 0x80, '\n', 'b'}, {(byte) 0xe2, (byte) 0x98}, {(byte) 0xf0, (byte) 0x9f, (byte) 0x98}};
        for (int i = 0; i < bad.length; i++) {
            final byte[] x = bad[i];
            t("bad utf " + i, () -> { Files.write(d.resolve("e"), x); return Files.readAllLines(d.resolve("e"), StandardCharsets.UTF_8); });
            t("bad utf reader " + i, () -> { Files.write(d.resolve("e"), x); return lines(Files.newBufferedReader(d.resolve("e"), StandardCharsets.UTF_8)); });
            t("bad utf isr " + i, () -> lines(new BufferedReader(new InputStreamReader(new ByteArrayInputStream(x), StandardCharsets.UTF_8))));
            t("bad utf chars " + i, () -> { Reader g = new InputStreamReader(new ByteArrayInputStream(x), StandardCharsets.UTF_8); String s = ""; for (int c; (c = g.read()) >= 0; ) s += c + " "; return s; });
        }
        t("isr charset", () -> new InputStreamReader(new ByteArrayInputStream(new byte[0]), "nope-8"));
        t("bufreader", () -> lines(new BufferedReader(new FileReader(d.resolve("f.txt").toFile()))));
        t("mixed read", () -> { BufferedReader g = Files.newBufferedReader(d.resolve("f.txt"), StandardCharsets.UTF_8); String s = ""; s += (char) g.read(); s += g.readLine(); s += g.readLine(); s += g.readLine(); s += (char) g.read(); s += g.readLine(); s += g.readLine() + "/"; s += g.readLine() + g.readLine() + g.read(); return s; });
        t("writer", () -> { try (BufferedWriter w = Files.newBufferedWriter(d.resolve("w"), StandardCharsets.UTF_8)) { w.write("h\u00e9\ud83d\ude00"); w.write('\n'); w.write(0xd83d); w.write(0xde00); w.write(0xd83d); w.write("x"); } return esc(Files.readAllBytes(d.resolve("w"))); });
        t("writer closed", () -> { BufferedWriter w = Files.newBufferedWriter(d.resolve("w"), StandardCharsets.UTF_8); w.close(); w.close(); w.write("x"); w.flush(); return "?"; });
        t("writer null", () -> { try (BufferedWriter w = Files.newBufferedWriter(d.resolve("w"), StandardCharsets.UTF_8)) { w.write((String) null); } return "?"; });
        t("osw", () -> { try (Writer w = new OutputStreamWriter(new FileOutputStream(d.resolve("w").toFile()), Charset.forName("UTF-8"))) { for (int i = 0; i < 30000; i++) w.write("line " + i + "\n"); } return Files.size(d.resolve("w")); });
        t("fis no", () -> new FileInputStream(new File(d.toFile(), "nope")));
        t("fis no2", () -> new FileInputStream(new File(d.toFile(), "no/nope")));
        t("fis dir", () -> new FileInputStream(d.toFile()));
        t("fos dir", () -> new FileOutputStream(d.toFile()));
        t("fos no", () -> new FileOutputStream(new File(d.toFile(), "no/f")));
        t("nis no", () -> Files.newInputStream(d.resolve("nope")));
        t("nbr no", () -> Files.newBufferedReader(d.resolve("nope"), StandardCharsets.UTF_8));
        t("nbw no", () -> Files.newBufferedWriter(d.resolve("no/f"), StandardCharsets.UTF_8));
        t("append", () -> { Files.write(d.resolve("ap"), "a".getBytes(), StandardOpenOption.CREATE, StandardOpenOption.APPEND); Files.write(d.resolve("ap"), "b".getBytes(), StandardOpenOption.CREATE, StandardOpenOption.APPEND); return new String(Files.readAllBytes(d.resolve("ap"))); });
        t("create new", () -> Files.write(d.resolve("ap"), "a".getBytes(), StandardOpenOption.CREATE_NEW, StandardOpenOption.WRITE));
        t("copy", () -> Files.copy(d.resolve("f.txt"), d.resolve("g.txt")));
        t("copy again", () -> Files.copy(d.resolve("f.txt"), d.resolve("g.txt")));
        t("copy rep", () -> Files.copy(d.resolve("ap"), d.resolve("g.txt"), StandardCopyOption.REPLACE_EXISTING));
        t("copy rep size", () -> Files.size(d.resolve("g.txt")));
        t("copy time", () -> Files.getLastModifiedTime(d.resolve("g.txt")).equals(Files.getLastModifiedTime(d.resolve("ap"))));
        t("copy no", () -> Files.copy(d.resolve("nope"), d.resolve("g.txt"), StandardCopyOption.REPLACE_EXISTING));
        t("copy no dir", () -> Files.copy(d.resolve("ap"), d.resolve("no/g.txt"), StandardCopyOption.REPLACE_EXISTING));
        t("copy full dir", () -> Files.copy(d.resolve("ap"), d.resolve("x"), StandardCopyOption.REPLACE_EXISTING));
        t("empty file", () -> { File f = new File(""), w = new File(System.getProperty("user.dir")); return f.exists() + " " + f.isDirectory() + " " + f.isFile() + " " + (f.listFiles().length == w.listFiles().length) + " " + f.getAbsolutePath().equals(w.getPath()) + " " + f.getName() + "/" + f.getParent(); });
        t("list", () -> { StringBuilder s = new StringBuilder(); Files.list(d).forEach(p -> s.append(p).append(' ')); return s; });
        t("list no", () -> Files.list(d.resolve("nope")));
        t("list file", () -> Files.list(d.resolve("ap")));
        t("walk", () -> { StringBuilder s = new StringBuilder(); Files.walk(d).forEach(p -> s.append(p).append(' ')); return s; });
        t("walk no", () -> Files.walk(d.resolve("nope")));
        t("listFiles", () -> Arrays.toString(d.toFile().listFiles()));
        t("listFiles dirs", () -> Arrays.toString(d.toFile().listFiles(File::isDirectory)));
        t("listFiles no", () -> d.resolve("nope").toFile().listFiles() == null);
        t("listFiles file", () -> d.resolve("ap").toFile().listFiles() == null);
        t("mkdirs", () -> { File f = d.resolve("m/n/o").toFile(); return f.mkdirs() + " " + f.mkdirs() + " " + f.isDirectory() + " " + f.exists() + " " + f.isFile() + " " + f.delete() + " " + f.delete() + " " + d.toFile().delete() + " " + new File("").exists() + " " + new File("").mkdirs(); });
        t("is", () -> Files.isDirectory(d) + " " + Files.isRegularFile(d) + " " + Files.isRegularFile(d.resolve("ap")) + " " + Files.isDirectory(d.resolve("nope")) + " " + Files.isRegularFile(d.resolve("nope")) + " " + Files.exists(d));
        t("del", () -> Files.deleteIfExists(d.resolve("ap")) + " " + Files.deleteIfExists(d.resolve("ap")));
        t("del full", () -> Files.deleteIfExists(d.resolve("x")));
        t("abs", () -> Paths.get("q/r").toAbsolutePath().equals(Paths.get(System.getProperty("user.dir")).resolve("q/r")) + " " + new File("q").getAbsolutePath().equals(System.getProperty("user.dir") + File.separator + "q") + " " + new File("").getAbsolutePath().equals(System.getProperty("user.dir")));

        byte[] text = new byte[20000]; for (int i = 0; i < text.length; i++) text[i] = (byte) (i * i >> 3);
        o.print("gzdata|" + esc(gz(text)) + "\n"); byte[] z = gz(text), z2 = gz("two\n".getBytes()), both = Arrays.copyOf(z, z.length + z2.length); System.arraycopy(z2, 0, both, z.length, z2.length);
        t("gz", () -> Arrays.hashCode(all(new GZIPInputStream(new ByteArrayInputStream(z)))));
        t("gz two", () -> Arrays.hashCode(all(new GZIPInputStream(new ByteArrayInputStream(both)))));
        t("gz tail", () -> Arrays.hashCode(all(new GZIPInputStream(new ByteArrayInputStream(Arrays.copyOf(z, z.length + 30))))));
        t("gz cut", () -> all(new GZIPInputStream(new ByteArrayInputStream(Arrays.copyOf(z, z.length / 2)))).length);
        Path zf = d.resolve("z.gz"); Files.write(zf, z);
        for (int k : new int[]{1000, 3333, z.length - 20, z.length - 9, z.length - 8}) t("gz cut " + k, () -> { InputStream in = new GZIPInputStream(new ByteArrayInputStream(Arrays.copyOf(z, k))); int n = 0; String last = ""; try { byte[] c = new byte[1 << 16]; for (int j; (j = in.read(c)) > 0; ) { n += j; last = "" + c[j - 1]; } return n + " " + last; } catch (IOException e) { return n + " " + last + " " + e.getClass().getSimpleName() + ": " + e.getMessage(); } });
        t("gz cut trailer", () -> all(new GZIPInputStream(new ByteArrayInputStream(Arrays.copyOf(z, z.length - 3)))).length);
        t("gz cut head", () -> new GZIPInputStream(new ByteArrayInputStream(Arrays.copyOf(z, 5))));
        t("gz empty", () -> new GZIPInputStream(new ByteArrayInputStream(new byte[0])));
        t("gz not", () -> new GZIPInputStream(new ByteArrayInputStream("hello, not gzip".getBytes())));
        t("gz crc", () -> { byte[] c = z.clone(); c[c.length - 6] ^= 1; return all(new GZIPInputStream(new ByteArrayInputStream(c))).length; });
        t("gz size", () -> { byte[] c = z.clone(); c[c.length - 2] ^= 1; return all(new GZIPInputStream(new ByteArrayInputStream(c))).length; });
        t("sha", () -> esc(java.security.MessageDigest.getInstance("SHA-256").digest("abc".getBytes())));
        t("sha no", () -> java.security.MessageDigest.getInstance("SHA-999"));

        ByteBuffer b = ByteBuffer.wrap(new byte[]{1, 2, 3, 4, 5, 6, 7, 8, (byte) 0xf0, 0x3f});
        t("bb", () -> b.getInt(0) + " " + b.getLong(1) + " " + b.getDouble(2) + " " + b.getFloat(3) + " " + b.capacity());
        t("bb le", () -> { b.order(ByteOrder.LITTLE_ENDIAN); return b.getInt(0) + " " + b.getLong(1) + " " + b.getDouble(2) + " " + b.getFloat(3) + " " + b.order(); });
        t("bb over", () -> b.getDouble(3));
        t("bb neg", () -> b.getDouble(-1));
        t("bb far", () -> b.getInt(1000));

        long[][] is = {{0, 0}, {1, 1}, {1700000000L, 123000000}, {1700000000L, 123456000}, {1700000000L, 123456789}, {-1, 5}, {-1, 999999999}, {1830000000L, -1}, {253402300800L, 0}, {-62167219201L, 0}, {-62167219200L, 0}, {-99999999999L, 7}, {1700000000L, 1000}, {5, 1500000000L}};
        for (long[] i : is) t("instant " + i[0] + " " + i[1], () -> { Instant x = Instant.ofEpochSecond(i[0], i[1]); return x + " " + x.truncatedTo(ChronoUnit.SECONDS) + " " + x.truncatedTo(ChronoUnit.MILLIS) + " " + x.truncatedTo(ChronoUnit.MINUTES) + " " + x.truncatedTo(ChronoUnit.DAYS) + " " + x.toEpochMilli() + " " + x.hashCode() + " " + x.compareTo(Instant.EPOCH); });

        String[] ps = {"a=b", " a = b ", "a:b\nc d\ne\n", "# x\n! y\na=1\r\nb=2\rc=3", "a\\=b=c", "a=b\\\n   c", "a=b\\\\\nc=d", "a=\\u0041\\t\\n\\q", "a=\\u00zz", "a==b", "a : = b", "\\ a=b", "a\\:b c", "a=b\\", "a=1\\\n\\\n2", "a=1\\\n#not\nb=2", "=v", ":", "a\tb", "a=x\\\\\\\n y", "a\fb", "h\u00e9=\u2603", "a=1\na=2", "\n\n  \nz=1", "a=b\\\n\nc=d", "a=b\\\n", "a\\", "k=v\\\n\\\\\nx=1", "k=a\\\n\\", "a=\\u12"};
        for (int i = 0; i < ps.length; i++) { final String s = ps[i]; t("props " + i, () -> props(s)); }
        t("props bytes", () -> props8("a=h\u00e9".getBytes("UTF-8")));

        String L = "the quick brown fox jumps over the lazy dog";
        Object[][] eq = {{"abc", "abd"}, {L, L + "!"}, {L, L.replace("jumps", "leaps")}, {"", "x"}, {"x", ""}, {null, "x"}, {"x", null}, {"a", 1}, {1, 1L}, {1.0, 1}, {null, null}, {"aa", "a"}, {"abab", "ab"}, {0.0, -0.0}, {Double.NaN, Double.NaN}, {'a', "a"}, {true, false}, {"\ud83d\ude00", "\ud83d\ude01"}, {"null", null}, {2.5, 2.25}};
        for (int i = 0; i < eq.length; i++) { final Object[] x = eq[i];
            t("eq " + i, () -> v(() -> Assert.assertEquals(x[0], x[1]))); t("eq m " + i, () -> v(() -> Assert.assertEquals("msg", x[0], x[1]))); t("eq e " + i, () -> v(() -> Assert.assertEquals("", x[0], x[1])));
            t("ne " + i, () -> v(() -> Assert.assertNotEquals(x[0], x[1]))); t("ne m " + i, () -> v(() -> Assert.assertNotEquals("msg", x[0], x[1]))); }
        double[][] ds = {{1, 1.1, 0.05}, {1, 1.1, 0.2}, {0.0, -0.0, 0}, {Double.NaN, Double.NaN, 0}, {Double.NaN, 1, 9}, {1, Double.NaN, 9}, {1, 2, Double.NaN}, {Double.POSITIVE_INFINITY, Double.POSITIVE_INFINITY, 0}, {Double.POSITIVE_INFINITY, 1, Double.POSITIVE_INFINITY}, {1, 1, -1}, {1, 2, -1}, {0.0, -0.0, -1}, {1e20, 1.5e-7, 1}};
        for (int i = 0; i < ds.length; i++) { final double[] x = ds[i];
            t("eqd " + i, () -> v(() -> Assert.assertEquals(x[0], x[1], x[2]))); t("eqd m " + i, () -> v(() -> Assert.assertEquals("msg", x[0], x[1], x[2])));
            t("ned " + i, () -> v(() -> Assert.assertNotEquals(x[0], x[1], x[2]))); t("eqf " + i, () -> v(() -> Assert.assertEquals((float) x[0], (float) x[1], (float) x[2]))); }
        t("eql", () -> v(() -> Assert.assertEquals(3L, 4L))); t("eql m", () -> v(() -> Assert.assertEquals("m", 3L, 4L))); t("eql ok", () -> v(() -> Assert.assertEquals("m", 4L, 4L)));
        t("nel", () -> v(() -> Assert.assertNotEquals(4L, 4L)));
        t("true", () -> v(() -> Assert.assertTrue(false))); t("true m", () -> v(() -> Assert.assertTrue("m", false))); t("true null", () -> v(() -> Assert.assertTrue(null, false)));
        t("false", () -> v(() -> Assert.assertFalse(true))); t("false m", () -> v(() -> Assert.assertFalse("m", true)));
        t("nn", () -> v(() -> Assert.assertNotNull(null))); t("nn m", () -> v(() -> Assert.assertNotNull("m", null))); t("nn ok", () -> v(() -> Assert.assertNotNull("x")));
        t("null", () -> v(() -> Assert.assertNull("x"))); t("null m", () -> v(() -> Assert.assertNull("m", 2.0))); t("null e", () -> v(() -> Assert.assertNull("", 2.0))); t("null ok", () -> v(() -> Assert.assertNull(null)));
        t("fail", () -> v(() -> Assert.fail())); t("fail m", () -> v(() -> Assert.fail("m"))); t("fail null", () -> v(() -> Assert.fail(null)));
        t("assume", () -> v(() -> Assume.assumeTrue(false))); t("assume m", () -> v(() -> Assume.assumeTrue("m", false)));
        final Object s1 = Collections.singletonList(1), s2 = Collections.singletonList(1);
        double[][] as = {{1, 2, 3}, {1, 2}, {1, 2, 4}, {}, null, {1, 2.0000001, 3}};
        for (int i = 0; i < as.length; i++) for (int j = 0; j < as.length; j++) { final double[] x = as[i], y = as[j];
            t("arr " + i + " " + j, () -> v(() -> Assert.assertArrayEquals(x, y, 1e-3))); t("arr m " + i + " " + j, () -> v(() -> Assert.assertArrayEquals("msg", x, y, 1e-3))); }
        t("arr i", () -> v(() -> Assert.assertArrayEquals(new int[]{1, 2}, new int[]{1, 3}))); t("arr b", () -> v(() -> Assert.assertArrayEquals(new byte[]{1, -2}, new byte[]{1, 3})));
        t("arr s", () -> v(() -> Assert.assertArrayEquals(new String[]{"a", "bcd"}, new String[]{"a", "bxd"}))); t("arr s null", () -> v(() -> Assert.assertArrayEquals(new String[]{"a", null}, new String[]{"a", "bxd"}))); t("arr s ok", () -> v(() -> Assert.assertArrayEquals(new String[]{"a", null}, new String[]{"a", null})));
        t("arr l", () -> v(() -> Assert.assertArrayEquals(new long[]{1, 2}, new long[]{1, 3}))); t("arr z", () -> v(() -> Assert.assertArrayEquals(new boolean[]{true}, new boolean[]{false})));
        o.close();
    }
}
