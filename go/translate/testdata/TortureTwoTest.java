package org.athletech.torture;

import org.junit.After;
import org.junit.AfterClass;
import org.junit.Before;
import org.junit.BeforeClass;
import org.junit.Test;

import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Comparator;
import java.util.HashSet;
import java.util.Iterator;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.TreeMap;
import java.util.function.BiFunction;
import java.util.function.Consumer;
import java.util.function.DoubleSupplier;
import java.util.function.IntPredicate;
import java.util.function.Predicate;

import static org.athletech.torture.TortureTwoTest.Limits.*;
import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertTrue;
import static org.junit.Assert.fail;

//more of the same: names Go reserves, awkward assignments, jumps out of try, scopes
public class TortureTwoTest {

    interface Limits {
        int LOW = 1, HIGH = LOW + 9;
        double[] STEPS = {LOW, HIGH, 0.5};
        String NAME = "limits" + HIGH;
    }

    static int opened;
    private final List<String> order = new ArrayList<>();

    @BeforeClass
    public static void open() { opened = 5; }

    @AfterClass
    public static void close() { opened = 0; }

    @Before
    public void before() { order.add("before"); }

    @After
    public void after() { System.out.println(order + " " + opened); }

    static class Node {
        int n;
        double x, X;
        Node next;
        String type = "t", func;
        final int[] data = new int[4];

        Node(int n) { this.n = n; }

        Node next() { return next; }
        Node next(Node o) {
            next = o;
            return this;
        }
        void next(int k) { n += k; }
        void next(double k) { n += (int) (k * 100); }
        int n() { return n; }
        int x() { return (int) x; }
    }

    Node head = new Node(1);
    int looks;

    Node look() {
        looks++;
        return head;
    }

    int at() { return looks++ & 3; }

    @Test
    public void places() {

        look().n += 5;
        look().n++;
        look().data[at()] += look().n * at();
        look().data[at()]--;
        ++look().data[1];
        look().x = look().X = 2.5;
        look().type += look().func + look().n;
        look().next = new Node(9).next(look());
        System.out.println(head.n + " " + Arrays.toString(head.data) + " " + looks + " " + head.x + head.X + " " + head.type + " " + head.next().n() + head.next.next().x());
        head.next(3);
        head.next(3.5);
        head.next((long) 2 == 2 ? 1 : 0);
        System.out.println(head.n());
        int i = 0;
        int[] a = new int[6];
        a[i++] = a[i] + 1;
        a[i] = i++ + i;
        a[++i] += i;
        a[i -= 1] = 7;
        a[a[0] + 4] = a[1]++ + ++a[1];
        System.out.println(Arrays.toString(a) + i);
        int j = i++ + i++;
        j += j++ + ++j;
        j = j++;
        System.out.println(i + " " + j);
        long total = 0;
        total += i / 2.0 + 1.6;
        total -= 1;
        total *= 2.5;
        total <<= 2;
        double d = 5;
        d /= 2;
        d -= i;
        d %= 3;
        d++;
        System.out.println(total + " " + d);
        boolean ok = false, was;
        was = ok = !ok;
        if (ok = false) System.out.println("never");
        System.out.println(ok + " " + was);
    }

    @Test
    public void names() {

        int len = 1, max = 2, map = 3, func = 4, type = 5, range = 6, go = 7, select = 8, chan = 9, var = 10, nil = 11, copy = 12, string = 13, defer = 14, math = 15, jrt = 16, t = 17, append = 18, make = 19, error = 20, print = 21, any = 22, byteX = 23, cap = 24, iota = 25, real = 26, uint8 = 27, either = 28, v = 29, r = 30, e = 31, ok = 32, main = 33, init = 34, struct = 35, fallthrough = 36, sync = 37, testing = 38;
        double min = Math.min(len, max) + Math.max(map, func) + Math.abs(-type) + Math.sqrt(16);
        String s = "" + (len > max ? map : func) + range + go + select + chan + var + nil + copy + string + defer + math + jrt + t + append + make + error + print + any + byteX + cap + iota + real + uint8 + either + v + r + e + ok + main + init + struct + fallthrough + sync + testing;
        System.out.println(min + " " + s + " " + LOW + HIGH + STEPS[2] + NAME);
        int unused = 3, alsoUnused;
        final int neverRead = opened;
        alsoUnused = 4;
        ;
        {
            int inner = 1;
            System.out.println(inner);
        }
        {
            String inner = "two";
            System.out.println(inner);
        }
        for (int k = 0; k < 2; k++) ;
        for (String x : new String[] {"a"}) {}
        int hex = 0xFF + 010 + 0b101 + 1_0;
        System.out.println(hex + " tab\t quote\" back\\ uni\u00e9 bell\7 null" + (int) '\0' + '\'' + "'" + '"' + '\u0041');
    }

    static int nested(int n) {

        int x = 0;
        while (true) {
            try {
                x++;
                if (x > 6) return x * 100;
                try {
                    if (x == n) break;
                    if (x % 2 == 0) continue;
                    x += 1;
                }
                finally {
                    x += 1;
                    if (x == 50) System.out.println("no");
                }
            }
            finally {
                x += 0;
            }
        }
        return x;
    }

    static int found(int[][] m, int want) {

        int steps = 0;
        search:
        for (int[] row : m) {
            for (int v : row) {
                try {
                    steps++;
                    if (v < 0) continue search;
                    if (v == want) break search;
                    if (v == 99) throw new IllegalStateException();
                }
                catch (IllegalStateException e) {
                    steps += 1000;
                    if (want == 98) return -steps;
                    continue search;
                }
            }
            steps += 10;
        }
        return steps;
    }

    static double parse(String s) {
        try { return Double.parseDouble(s); }
        catch (NumberFormatException e) { return Double.NaN; }
    }

    static String quiet(String s) {
        String r = "?";
        try {
            r = s.trim();
            if (r.isEmpty()) return "empty";
        }
        catch (NullPointerException ignored) {
        }
        finally {
            opened++;
        }
        return r;
    }

    @Test
    public void jumps() {

        System.out.println(nested(1) + " " + nested(4) + " " + nested(5) + " " + nested(100));
        int[][] m = {{1, 2, -1, 3}, {4, 99, 5}, {6, 7}};
        System.out.println(found(m, 2) + " " + found(m, 7) + " " + found(m, 98) + " " + found(m, 4));
        System.out.println(parse("1.5e3") + " " + parse("x") + " " + parse(" 2 ") + " " + quiet(null) + quiet(" ") + quiet(" a "));
        opened = 5;
        StringBuilder sb = new StringBuilder();
        for (int i = 0; i < 4; i++) {
            switch (i) {
                case 0:
                    int k = 5;
                    sb.append(k);
                    break;
                case 1:
                    for (int q = 0; q < 5; q++) {
                        if (q == 2) break;
                        sb.append(q);
                    }
                    if (sb.length() > 100) break;
                    sb.append("one");
                case 2:
                    k = 8;
                    sb.append(k);
                    if (i == 2) continue;
                    break;
                default: {
                    sb.append("end");
                }
            }
            sb.append(';');
        }
        System.out.println(sb);
        int guard = 0;
        do {
            if (guard++ > 5) break;
            if (guard == 3) continue;
            sb.setLength(0);
            sb.append(guard);
        } while (sb.length() < 3 && guard < 10);
        System.out.println(sb + " " + guard);
        Predicate<String> p = s -> {
            for (char c : s.toCharArray()) {
                try {
                    if (c == 'x') return true;
                }
                finally {
                    opened += c;
                }
            }
            return false;
        };
        System.out.println(p.test("abxa") + " " + p.test("abc") + " " + opened);
        opened = 5;
        try {
            try {
                throw new IllegalArgumentException("first");
            }
            finally {
                System.out.println("in between");
            }
        }
        catch (RuntimeException e) {
            try {
                throw new IllegalStateException(e.getMessage() + " second", e);
            }
            catch (IllegalStateException f) {
                System.out.println(f.getMessage() + " " + (f.getCause() == e));
            }
        }
    }

    static class Range implements Iterable<Integer> {
        final int from, to;

        Range(int from, int to) {
            this.from = from;
            this.to = to;
        }

        @Override
        public Iterator<Integer> iterator() {
            return new Iterator<Integer>() {
                int at = from;

                @Override
                public boolean hasNext() { return at < to; }

                @Override
                public Integer next() { return at++; }
            };
        }
    }

    static String join(String sep, Object... parts) {
        StringBuilder b = new StringBuilder();
        for (Object o : parts) b.append(b.length() == 0 ? "" : sep).append(o);
        return b + "/" + parts.length;
    }

    static double mean(double... x) {
        double s = 0;
        for (double v : x) s += v;
        return x.length == 0 ? -1 : s / x.length;
    }

    @Test
    public void functions() {

        int total = 0;
        for (int v : new Range(2, 6)) total = total * 10 + v;
        System.out.println(total);
        System.out.println(join("-") + join("-", 1, 2.5, "x", null, 'c') + join("+", (Object[]) new String[] {"a", "b"}) + mean() + mean(1) + mean(1, 2.5) + mean(new double[] {4, 6}));
        int[] count = {0};
        Consumer<Integer> add = k -> count[0] += k;
        Arrays.asList(1, 2, 3).forEach(add);
        Runnable twice = () -> {
            add.accept(10);
            add.accept(10);
        };
        twice.run();
        BiFunction<Integer, Double, String> f = (a, b) -> a > b ? "more" : a == 2 ? "two" : null;
        DoubleSupplier now = () -> count[0] / 2.0;
        IntPredicate odd = n -> n % 2 != 0;
        System.out.println(count[0] + f.apply(3, 2.5) + f.apply(2, 2.5) + f.apply(1, 2.5) + now.getAsDouble() + odd.test(-3));
        List<String> l = new ArrayList<>(Arrays.asList("pear", "fig", "apple", "kiwi"));
        l.sort(Comparator.comparing(String::length));
        System.out.print(l);
        l.sort(null);
        System.out.print(l);
        l.removeIf(s -> s.length() == 4);
        System.out.println(l);
        ArrayDeque<int[]> q = new ArrayDeque<>();
        q.add(new int[] {1, 2});
        q.add(new int[] {3});
        int sum = 0;
        while (!q.isEmpty()) sum += q.poll().length;
        Set<String> set = new HashSet<>(l);
        set.add("fig");
        TreeMap<Double, String> tm = new TreeMap<>();
        for (double d = 1; d > 0.2; d /= 2) tm.put(-d, "k" + d);
        System.out.println(sum + " " + set.size() + tm + tm.firstKey());
        for (Map.Entry<Double, String> e : tm.entrySet()) if (e.getKey() < -0.4 && e.getValue() != null) total += e.getValue().length();
        System.out.println(total);
    }

    static class Cross {
        static final double SCALE = Other.BASE * 2;
        static double live = Other.live + 1;
        static final int[] TABLE = new int[Other.SIZE];

        static {
            for (int i = 0; i < TABLE.length; i++) TABLE[i] = i * i + Other.offset(i);
        }

        static int last() { return TABLE[TABLE.length - 1]; }
    }

    static class Other {
        static final double BASE = Math.sqrt(2);
        static double live = BASE + 1;
        static final int SIZE = 5;
        static final String[] LABELS = {"a", null};

        static int offset(int i) { return i > 2 ? SIZE : 0; }
    }

    static final class Config implements Cloneable {
        double a = 1, b = a * 2;
        String s = b > 1 ? "big" : null;
        int[] shared = {1, 2};

        Config copy() {
            try {
                return (Config) clone();
            }
            catch (CloneNotSupportedException e) {
                throw new IllegalStateException(e);
            }
        }
    }

    @Test
    public void state() {

        System.out.println(Cross.SCALE + " " + Cross.live + " " + Cross.last() + " " + Other.LABELS[1]);
        Config c = new Config(), d = c.copy();
        d.a = 9;
        d.shared[0] = 7;
        System.out.println(c.a + c.b + c.s + c.shared[0] + " " + d.a + d.b + d.s + (c.shared == d.shared) + (c == d));
        int[] x = {1, 2, 3}, y = x.clone(), z = x;
        y[0] = 5;
        z[1] = 6;
        System.out.println(Arrays.toString(x) + Arrays.toString(y) + (x == z) + (x != y) + Arrays.equals(x, z));
        double[][] grid = new double[2][3], jag = {{1}, {2, 3}, null};
        grid[1][2] = 4;
        for (double[] g : grid) for (int i = 0; i < g.length; i++) g[i] += i;
        System.out.println(Arrays.toString(grid[1]) + (jag[2] == null) + jag[1].length);
        Object o = grid;
        double[][] back = (double[][]) o;
        System.out.println(back[1][2] + " " + (o instanceof double[][]) + (o instanceof double[]));
        String same = "ab";
        System.out.println(same.equals(null) + " " + same.concat("c") + same.charAt(1) + same.indexOf('b') + same.indexOf("z") + "  x ".trim() + "a-b-c".split("-", 2)[1] + "abc".contains("") + String.join("|", Arrays.asList("p", "q")) + String.valueOf(3.0) + "Ab".toLowerCase() + "%d%%");
        System.out.println(String.format("%5d|%-5s|%05.1f|%+d|%x|%s|%,d|%e", 42, "ab", 3.14159, 7, 255, (Object) null, 1234567, 12345.678));
    }

    @Test
    public void failing() {

        assertEquals("sum", 0.3, 0.1 + 0.2, 1e-9);
        assertTrue(LOW < HIGH);
        synchronized (this) {
            looks++;
        }
        assert looks > 0 : "looks " + looks;
        assertEquals("words " + LOW, "a", LOW == 1 ? "b" : "a");
    }

    @Test(expected = IllegalStateException.class)
    public void expects() {
        throw new IllegalStateException();
    }

    @Test
    public void reaches() {

        try {
            fail("stop");
        }
        catch (AssertionError e) {
            System.out.println("caught " + e.getMessage());
        }
        int[] a = new int[2];
        a[2] = 1;
    }
}
