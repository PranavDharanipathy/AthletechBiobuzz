import java.io.PrintStream;
import java.math.BigDecimal;
import java.math.MathContext;
import java.nio.charset.StandardCharsets;
import java.util.Locale;
import java.util.Objects;
import java.util.Random;
import java.util.SplittableRandom;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import org.apache.commons.math3.util.FastMath;

// java -cp commons-math3-3.6.1.jar MathProbe.java hash > math.java.txt      (what math_java_test.go compares with)
// java -cp ... MathProbe.java dump <suite> <from> <to>                      (one line a case)
public class MathProbe {

    static final long GOLD = 0x9e3779b97f4a7c15L;
    static long s;

    static long mix(long z) {
        z = (z ^ (z >>> 30)) * 0xbf58476d1ce4e5b9L;
        z = (z ^ (z >>> 27)) * 0x94d049bb133111ebL;
        return z ^ (z >>> 31);
    }

    static long r() { return mix(s += GOLD); }
    static int pick(int n) { return (int) ((r() >>> 1) % n); }
    static double unit() { return (r() >>> 11) * 0x1.0p-53; }

    static final double[] EDGES = {0.0, -0.0, 1, -1, 0.5, -0.5, 2, 3, Math.PI, Math.PI / 2, Math.PI / 4, 3 * Math.PI / 4, -Math.PI, Double.MIN_VALUE, Double.MIN_NORMAL, Double.MAX_VALUE,
            Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY, Double.NaN, 1e-8, 0x1p-27, 0x1p-28, 0x1p-29, 0x1p-54, 0x1p-55, 0.6931471805599453, 0.34657359027997264, 1.0397207708399179, 22, 709.782712893384,
            745.1332191019411, -745.1332191019411, -708.3964185322641, 38.816242111356935, 0x1p52, 0x1p53, 0x1p63, 0x1p31, 0x1p32, 1e16, 1e22, 1e23, 1.4142135623730951, 0.4375, 0.6875, 1.1875, 2.4375, 0.41421356237309503,
            -0.2928932188134524, 1e300, 1e-300, 0x1p500, 0x1p-500, 0x1p-1000, 0x1p1000, 0.67434, 0.975, 0.3, 0.78125, 647099.3291652855, 1.1102230246251565E-16, 0x1p66, 0x1p-1022, 90, 180, 360, 9.5, 2.5, 0.05, 4.35};

    static double num() {
        switch (pick(10)) {
            case 0: return Double.longBitsToDouble(r());
            case 1: return unit() * 20 - 10;
            case 2: return unit() * 2000 - 1000;
            case 3: return unit() * 2 - 1;
            case 4: return near((pick(4001) - 2000) * (Math.PI / 4));
            case 5: return near(EDGES[pick(EDGES.length)]);
            case 6: return Double.longBitsToDouble((r() & 0x800fffffffffffffL) | ((long) (1023 - 30 + pick(61)) << 52));
            case 7: return (pick(2000001) - 1000000) / 100.0;
            case 8: return (pick(20001) - 10000) / 8.0;
            default: return (pick(2000001) - 1000000) * Math.pow(10, pick(9) - 6);
        }
    }

    static double near(double x) {
        int d = pick(7) - 3;
        if (x == 0 || Double.isNaN(x) || Double.isInfinite(x)) return x;
        return Double.longBitsToDouble(Double.doubleToLongBits(x) + d);
    }

    static final String[] UNARY = {"sin", "cos", "tan", "asin", "acos", "atan", "exp", "expm1", "log", "log1p", "log10", "sinh", "cosh", "tanh", "cbrt", "sqrt", "rint", "floor", "ceil", "round", "signum", "abs",
            "toRadians", "toDegrees", "ulp", "d2i", "d2l", "d2c", "d2s", "d2b", "d2f", "f2i", "roundf", "hash", "bits", "fsqrt"};
    static final String[] BINARY = {"atan2", "pow", "hypot", "rem", "mod", "max", "min", "copySign", "fatan2", "scalb", "compare", "modf"};

    static long unary(String f, double x) {
        switch (f) {
            case "sin": return bits(StrictMath.sin(x));
            case "cos": return bits(StrictMath.cos(x));
            case "tan": return bits(StrictMath.tan(x));
            case "asin": return bits(StrictMath.asin(x));
            case "acos": return bits(StrictMath.acos(x));
            case "atan": return bits(StrictMath.atan(x));
            case "exp": return bits(StrictMath.exp(x));
            case "expm1": return bits(StrictMath.expm1(x));
            case "log": return bits(StrictMath.log(x));
            case "log1p": return bits(StrictMath.log1p(x));
            case "log10": return bits(StrictMath.log10(x));
            case "sinh": return bits(StrictMath.sinh(x));
            case "cosh": return bits(StrictMath.cosh(x));
            case "tanh": return bits(StrictMath.tanh(x));
            case "cbrt": return bits(StrictMath.cbrt(x));
            case "sqrt": return bits(StrictMath.sqrt(x));
            case "rint": return bits(Math.rint(x));
            case "floor": return bits(Math.floor(x));
            case "ceil": return bits(Math.ceil(x));
            case "round": return Math.round(x);
            case "signum": return bits(Math.signum(x));
            case "abs": return bits(Math.abs(x));
            case "toRadians": return bits(Math.toRadians(x));
            case "toDegrees": return bits(Math.toDegrees(x));
            case "ulp": return bits(Math.ulp(x));
            case "d2i": return (int) x;
            case "d2l": return (long) x;
            case "d2c": return (char) x;
            case "d2s": return (short) x;
            case "d2b": return (byte) x;
            case "d2f": return Float.floatToIntBits((float) x);
            case "f2i": return (int) (float) x;
            case "roundf": return Math.round((float) x);
            case "hash": return Double.hashCode(x);
            case "bits": return Double.doubleToLongBits(x);
            case "fsqrt": return bits(FastMath.sqrt(x));
        }
        throw new IllegalArgumentException(f);
    }

    static long binary(String f, double x, double y) {
        switch (f) {
            case "atan2": return bits(StrictMath.atan2(x, y));
            case "pow": return bits(StrictMath.pow(x, y));
            case "hypot": return bits(StrictMath.hypot(x, y));
            case "rem": return bits(StrictMath.IEEEremainder(x, y));
            case "mod": return bits(x % y);
            case "max": return bits(Math.max(x, y));
            case "min": return bits(Math.min(x, y));
            case "copySign": return bits(StrictMath.copySign(x, y));
            case "fatan2": return bits(FastMath.atan2(x, y));
            case "scalb": return bits(Math.scalb(x, (int) y % 2200));
            case "compare": return Double.compare(x, y);
            case "modf": return Float.floatToIntBits((float) x % (float) y);
        }
        throw new IllegalArgumentException(f);
    }

    static long bits(double x) { return Double.doubleToLongBits(x); }

    static long number(String suite, long i) {
        seed(suite, i);
        for (String f : UNARY) if (f.equals(suite)) return unary(f, num());
        double x = num();
        double y;
        switch (pick(6)) {
            case 0: y = pick(41) - 20; break;
            case 1: y = near(x); break;
            case 2: y = (pick(41) - 20) / 2.0; break;
            case 3: y = x * (unit() * 4 - 2); break;
            default: y = num();
        }
        return binary(suite, x, y);
    }

    static void seed(String suite, long i) { s = mix(i * GOLD + suite.hashCode()); }

    // ---- text

    static final String[] BITS = {"a", "b", "Z", "0", "7", ".", ",", "-", " ", "\t", "\n", "_", "+", "E", "e", "x", "\u00e9", "\u00df", "\u0130", "\u03a9", "\u4e2d", "\ud83d\ude00", "\ud83d", "\ude00", "\u2028", "\u00a0", "ab", "NaN", "\u0660"};

    static String str(int max) {
        StringBuilder b = new StringBuilder();
        int wide = pick(3);
        for (int n = pick(max + 1); n > 0; n--) b.append(BITS[wide == 0 ? pick(BITS.length) : pick(16)]);
        return b.toString();
    }

    static Object arg() {
        switch (pick(14)) {
            case 0: return null;
            case 1: return (int) r();
            case 2: return pick(2001) - 1000;
            case 3: return r();
            case 4: return (long) (pick(2001) - 1000) * 1000;
            case 5: return str(6);
            case 6: return pick(2) == 0;
            case 7: return (char) (32 + pick(200));
            case 8: return (float) num();
            case 9: return (short) r();
            case 10: return (byte) r();
            case 11: return new BigDecimal(pick(200001) - 100000).movePointLeft(pick(12) - 3);
            default: return num();
        }
    }

    static Object fits(char c) {
        switch (c) {
            case 'd': case 'x': case 'X': case 'o': return pick(2) == 0 ? (Object) ((int) r() >> pick(32)) : (Object) (r() >> pick(64));
            case 'f': case 'e': case 'E': case 'g': case 'G': case 'a': case 'A': return num();
            default: return arg();
        }
    }

    static String spec(char c) {
        StringBuilder f = new StringBuilder("%");
        if (pick(30) == 0) f.append(pick(4)).append('$');
        for (char x : "-#+ 0,(".toCharArray()) if (pick(7) == 0) f.append(x);
        if (pick(60) == 0) f.append('<');
        if (pick(60) == 0) f.append('+');
        if (pick(2) == 0) f.append(1 + pick(pick(4) == 0 ? 90 : 20));
        if (pick(2) == 0) f.append('.').append(pick(pick(8) == 0 ? 40 : 7));
        return f.append(c).toString();
    }

    static final String CONV = "dddfffffffeegggsssxXocbEGSaAhBCH%nzq";

    static String format() {
        StringBuilder f = new StringBuilder();
        Object[] a = new Object[pick(3) + 1];
        for (int i = 0; i < a.length; i++) {
            char c = CONV.charAt(pick(CONV.length()));
            a[i] = pick(12) == 0 ? arg() : fits(c);
            f.append(BITS[pick(12)]).append(pick(3) == 0 ? "%" + c : spec(c));
        }
        if (pick(20) == 0) f.append("%s");
        if (pick(100) == 0) f.append("%");
        String t = f.toString();
        return pick(2) == 0 ? String.format(t, a) : String.format(Locale.ROOT, t, a);
    }

    static String simple() {
        char c = "fffffeg".charAt(pick(7));
        return String.format(Locale.US, "%" + (pick(3) == 0 ? "+" : "") + (pick(3) == 0 ? "" + (1 + pick(14)) : "") + "." + pick(8) + c, num());
    }

    static final String[] ATOMS = {"a", "b", "c", "ab", "1", "-", ".", "\\d", "\\w", "\\s", "\\W", "[ab]", "[^a]", "[a-c&&[^b]]", "[a[1-3]-]", "[^\\d,]", "^", "$", "\\b", "\\B", "\\1", "\\2", "\\.", "\\Qa.b\\E", "\u00e9", "\\n",
            "(?i)", "B", "(?m)", "(?s)", "\\R", "\\z", "\\Z", "\\A", "\\x41", "\\u0062", "\\p{Alpha}", "\\p{Lu}", "\\P{Punct}", "\\h", "[\\w.-]", "\\G", "[]a]", "a", "b", "(?x) a #c\n"};
    static final String[] TIMES = {"*", "+", "?", "*?", "+?", "??", "*+", "++", "?+", "{1,2}", "{2}", "{0,2}?", "{1,}", "{2,3}+", "{0,1}", "{,2}"};
    static final String[] GROUPS = {"(", "(", "(", "(?:", "(?:", "(?=", "(?!", "(?<=", "(?<!", "(?>", "(?i:", "(?-i:"};
    static final String[] INPUT = {"a", "b", "c", "a", "b", "A", "B", "1", "2", "-", ".", " ", "\n", "\r\n", "\u00e9", "_", ",", "ab", "\u4e2d"};

    static void regex(StringBuilder b, int depth) {
        for (int n = 1 + pick(3); n > 0; n--) {
            if (depth > 0 && pick(3) == 0) {
                b.append(GROUPS[pick(GROUPS.length)]);
                regex(b, depth - 1);
                b.append(')');
            } else b.append(ATOMS[pick(ATOMS.length)]);
            if (pick(3) == 0) b.append(TIMES[pick(TIMES.length)]);
            if (pick(7) == 0) b.append('|');
        }
    }

    static String find() {
        StringBuilder p = new StringBuilder(), in = new StringBuilder(), o = new StringBuilder();
        regex(p, 3);
        if (pick(60) == 0) p.append("([)]*{\\".charAt(pick(7)));
        for (int n = pick(12); n > 0; n--) in.append(INPUT[pick(INPUT.length)]);
        Matcher m = Pattern.compile(p.toString()).matcher(in);
        o.append(m.matches());
        groups(m, o);
        o.append(m.lookingAt());
        m.reset();
        for (int n = 0; n < 20 && m.find(); n++) groups(m, o.append(';'));
        o.append('|').append(in.toString().replaceAll(p.toString(), "<$0>")).append('|').append(in.toString().replaceFirst(p.toString(), "\\$"));
        int limit = pick(5) - 1;
        for (String x : in.toString().split(p.toString(), limit)) o.append('/').append(x);
        return o.toString();
    }

    static void groups(Matcher m, StringBuilder o) {
        try {
            for (int g = 0; g <= m.groupCount(); g++) o.append(m.start(g)).append(',').append(m.end(g)).append(',').append(m.group(g)).append(' ');
        } catch (IllegalStateException e) {
            o.append(e.getMessage());
        }
    }

    static String string() {
        String a = str(8), b = pick(3) == 0 || a.isEmpty() ? str(2) : a.substring(pick(a.length() + 1));
        if (pick(2) == 0) b = b.substring(0, Math.min(b.length(), 1 + pick(2)));
        int i = pick(a.length() + 3) - 1, j = pick(a.length() + 3) - 1;
        switch (pick(30)) {
            case 0: return a.substring(i);
            case 1: return a.substring(i, j);
            case 2: return "" + (int) a.charAt(i);
            case 3: return "" + a.indexOf(b);
            case 4: return "" + a.indexOf(b, i);
            case 5: return "" + a.indexOf(b.isEmpty() ? 'a' : b.charAt(0));
            case 6: return "" + a.lastIndexOf(b);
            case 7: return a.toUpperCase(Locale.ROOT);
            case 8: return a.toLowerCase(Locale.ROOT);
            case 9: return "" + a.compareTo(b);
            case 10: return "" + a.hashCode() + a.length();
            case 11: return a.replace(b, "xy");
            case 12: return a.replace(b.isEmpty() ? 'a' : b.charAt(0), 'q');
            case 13: return "[" + a.trim() + "][" + a.strip() + "]";
            case 14: return "" + a.contains(b) + a.startsWith(b) + a.endsWith(b) + a.startsWith(b, i);
            case 15: return "" + a.equalsIgnoreCase(b) + a.equalsIgnoreCase(a.toUpperCase(Locale.ROOT));
            case 16: return String.join("|", a.split(b.isEmpty() ? "," : Pattern.quote(b), pick(5) - 1));
            case 17: return String.join("|", a.split(",")) + a.split(",").length;
            case 18: return new String(a.getBytes(StandardCharsets.UTF_8), StandardCharsets.UTF_8) + a.getBytes(StandardCharsets.UTF_8).length;
            case 19: return new String(a.getBytes(StandardCharsets.UTF_8), StandardCharsets.ISO_8859_1) + new String(a.getBytes(StandardCharsets.ISO_8859_1), StandardCharsets.UTF_8);
            case 20: { byte[] x = new byte[pick(7)]; for (int k = 0; k < x.length; k++) x[k] = (byte) r(); return new String(x, StandardCharsets.UTF_8) + new String(x, StandardCharsets.US_ASCII); }
            case 21: { StringBuilder x = new StringBuilder(a); x.setLength(Math.max(0, i)); return x.append(b).append(j).toString() + x.length(); }
            case 22: return new StringBuilder(a).insert(i, b).toString();
            case 23: return new StringBuilder(a).delete(i, j).append(a.isEmpty() ? 'x' : a.charAt(0)).toString();
            case 24: return new StringBuilder(a).deleteCharAt(i).reverse().toString();
            case 25: { StringBuilder x = new StringBuilder(a); x.setCharAt(i, b.isEmpty() ? 'x' : b.charAt(0)); return x.toString() + (int) x.charAt(j); }
            case 26: return "" + Objects.hash(a, num(), (int) r(), r(), pick(2) == 0, null);
            case 27: return new StringBuilder(a).substring(i, j) + new StringBuilder(a).indexOf(b);
            case 28: { char c = (char) r(); return "" + Character.isDigit(c) + Character.isWhitespace(c) + Character.isLetterOrDigit(c) + (int) Character.toUpperCase(c) + "," + (int) Character.toLowerCase(c); }
            default: return "" + Boolean.parseBoolean(pick(2) == 0 ? "TrUe" : a) + a.isEmpty() + a.concat(b) + a.isBlank();
        }
    }

    static String numberText() {
        switch (pick(8)) {
            case 0: case 1: return Double.toString(num());
            case 2: return ("" + pick(100000)) + "." + pick(100000) + (pick(2) == 0 ? "" : "e" + (pick(700) - 350));
            case 3: return Integer.toString((int) r() >> pick(32), 2 + pick(35));
            case 4: return "" + (r() >> pick(64));
            case 5: { String[] p = {"0x1.8p3", "1d", "1.5f", " 2 ", "+3", "-Infinity", "NaN", "1e", ".", "", " ", "0x", "1_0", "--1", "2147483648", "-2147483648", "00012", "1.", ".5", "+", "1e400", "1e-400", "infinity", "0x1p-1074", "1D", "1e5d", "0x1.8"}; return p[pick(p.length)]; }
            case 6: { StringBuilder b = new StringBuilder(); for (int n = 1 + pick(30); n > 0; n--) b.append(pick(10)); return b.insert(pick(b.length()), ".").append("E").append(pick(40) - 30).toString(); }
            default: return str(4);
        }
    }

    static String text(String suite) {
        switch (suite) {
            case "dtoa": return Double.toString(num());
            case "ftoa": return Float.toString(pick(3) == 0 ? Float.intBitsToFloat((int) r()) : (float) num());
            case "append": return new StringBuilder().append(num()).append(' ').append((float) num()).append((int) r()).append(r()).append(pick(2) == 0).append((Object) null).append((String) null).toString() + num();
            case "hex": return Double.toHexString(num()) + Integer.toHexString((int) r()) + Long.toHexString(r()) + Integer.toBinaryString((int) r());
            case "format": return format();
            case "simple": return simple();
            case "regex": return find();
            case "string": return string();
            case "parse": return "" + Double.doubleToLongBits(Double.parseDouble(numberText()));
            case "parsef": return "" + Float.floatToIntBits(Float.parseFloat(numberText()));
            case "parseint": { String t = numberText(); int k = pick(3); return "" + (k == 0 ? Integer.parseInt(t) : k == 1 ? Integer.parseInt(t, 2 + pick(35)) : Long.parseLong(t)); }
            case "decimal": return decimal();
            case "random": return random();
            case "split": return split();
        }
        throw new IllegalArgumentException(suite);
    }

    static BigDecimal dec() {
        switch (pick(4)) {
            case 0: return new BigDecimal(num());
            case 1: return new BigDecimal(numberText());
            case 2: return new BigDecimal(Double.toString(num()));
            default: return new BigDecimal(pick(2000001) - 1000000).movePointLeft(pick(12) - 3);
        }
    }

    static String decimal() {
        BigDecimal a = dec();
        int p = 1 + pick(18);
        BigDecimal q = a.round(new MathContext(p));
        String t = q.stripTrailingZeros().toPlainString() + " " + q + " " + q.scale() + " " + q.signum() + " " + Double.doubleToLongBits(a.doubleValue());
        if (pick(2) == 0) return t;
        BigDecimal b = dec(), m = a.multiply(b);
        return t + " " + m + " " + a.add(b).toPlainString() + " " + a.subtract(b) + " " + a.compareTo(b) + a.equals(b) + " " + m.hashCode() + " " + a.precision() + " " + a.longValue() + " " + a.negate().abs();
    }

    static String random() {
        long seed = pick(2) == 0 ? r() : pick(1000);
        Random x = new Random(seed);
        SplittableRandom y = new SplittableRandom(seed);
        StringBuilder b = new StringBuilder();
        for (int i = 0; i < 40; i++) {
            int n = 1 + (int) (r() >>> 34), lo = (int) r();
            switch (pick(14)) {
                case 0: b.append(x.nextInt(n >>> pick(30) | 1)); break;
                case 1: b.append(x.nextInt()); break;
                case 2: b.append(x.nextLong()); break;
                case 3: b.append(x.nextDouble()); break;
                case 4: b.append(x.nextGaussian()); break;
                case 5: b.append(x.nextBoolean()).append(x.nextFloat()); break;
                case 6: b.append(x.nextInt(lo, lo + 1 + pick(1000))); break;
                case 7: b.append(y.nextLong()); break;
                case 8: b.append(y.nextInt(n >>> pick(30) | 1)); break;
                case 9: b.append(y.nextDouble()).append(y.nextInt()); break;
                case 10: b.append(y.nextBoolean()).append(y.nextInt(-5, n)); break;
                case 11: b.append(y.nextDouble(-3, 7)).append(x.nextDouble(2, 2.5)); break;
                case 12: y = y.split(); break;
                default: { byte[] t = new byte[pick(9)]; x.nextBytes(t); for (byte v : t) b.append(v); if (pick(20) == 0) x.setSeed(n); }
            }
            b.append(' ');
        }
        return b.toString();
    }

    static String split() {
        String[] by = {",", "\t", ";", "\\.", "\\|", "&", " ", "encoder ok", "\n"};
        String d = by[pick(by.length)], raw = d.startsWith("\\") ? d.substring(1) : d;
        StringBuilder b = new StringBuilder();
        for (int n = pick(8); n > 0; n--) b.append(pick(3) == 0 ? str(2) : "").append(raw);
        String[] p = b.toString().split(d, pick(6) - 1);
        return p.length + ":" + String.join("~", p);
    }

    static final String[] TEXT = {"dtoa", "ftoa", "append", "hex", "format", "simple", "regex", "string", "parse", "parsef", "parseint", "decimal", "random", "split"};

    static String line(String suite, long i) {
        for (String t : TEXT) {
            if (!t.equals(suite)) continue;
            seed(suite, i);
            try {
                return text(suite);
            } catch (RuntimeException e) {
                return e.toString();
            }
        }
        return Long.toHexString(number(suite, i));
    }

    public static void main(String[] a) throws Exception {
        PrintStream out = new PrintStream(new java.io.FileOutputStream(java.io.FileDescriptor.out), false, "UTF-8");
        if (a[0].equals("dump")) {
            for (long i = Long.parseLong(a[2]); i < Long.parseLong(a[3]); i++) {
                StringBuilder b = new StringBuilder();
                for (char c : line(a[1], i).toCharArray()) {
                    if (c >= 32 && c < 127 && c != '\\') b.append(c);
                    else b.append(String.format("\\u%04x", (int) c));
                }
                out.print(b.append('\n'));
            }
            out.flush();
            return;
        }
        long scale = a.length > 1 ? Long.parseLong(a[1]) : 1;
        long from = a.length > 2 ? Long.parseLong(a[2]) : 0;
        String only = a.length > 3 ? a[3] : "";
        for (String[] set : new String[][]{UNARY, BINARY}) {
            for (String f : set) {
                if (!only.isEmpty() && !only.contains("," + f + ",")) continue;
                for (long c = from; c < from + 10 * scale; c++) {
                    long h = 0;
                    for (long i = c * 50000; i < (c + 1) * 50000; i++) h = (h ^ number(f, i)) * 0x100000001b3L + (h >>> 29);
                    out.print(f + " " + c + " 50000 " + Long.toHexString(h) + "\n");
                }
            }
        }
        for (String f : TEXT) {
            if (!only.isEmpty() && !only.contains("," + f + ",")) continue;
            int n = f.equals("random") ? 500 : 5000;
            for (long c = from; c < from + 20 * scale; c++) {
                long h = 0;
                for (long i = c * n; i < (c + 1) * n; i++) {
                    String t = line(f, i);
                    for (int k = 0; k < t.length(); k++) h = (h ^ t.charAt(k)) * 0x100000001b3L + (h >>> 29);
                    h = (h ^ 0xffff) * 0x100000001b3L;
                }
                out.print(f + " " + c + " " + n + " " + Long.toHexString(h) + "\n");
            }
        }
        out.flush();
    }
}
