package org.athletech.torture;

import org.junit.Test;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Random;
import java.util.function.DoubleUnaryOperator;
import java.util.function.Function;
import java.util.function.Supplier;

//every Java rule that Go does differently. Runs in both, the outputs have to be the same bytes
public class TortureTest {

    static StringBuilder log = new StringBuilder();
    static int calls;

    static int tick(int v) {
        log.append(v).append(' ');
        calls++;
        return v;
    }

    static double say(String name, double v) {
        log.append(name).append(' ');
        return v;
    }

    static boolean yes(String name, boolean v) {
        log.append(name).append(' ');
        return v;
    }

    static void flush(String what) {
        System.out.println(what + ": " + log);
        log.setLength(0);
    }

    int field = 3;
    int[] arr = {5, 6, 7, 8};
    static double shared = 1;

    int bump() {
        field += 10;
        return field;
    }

    double grow() {
        shared *= 2;
        return shared;
    }

    @Test
    public void order() {

        int i = 1;
        int[] a = {10, 20, 30, 40, 50};
        a[i++] = i;
        System.out.println(Arrays.toString(a) + i);
        a[i] = i = 0;
        System.out.println(Arrays.toString(a) + i);
        i = 2;
        a[i] += i++ * 2 + a[i];
        System.out.println(Arrays.toString(a) + i);
        int k = i++ + ++i * i-- - --i;
        System.out.println(k + " " + i);
        System.out.println(field + bump() + field);
        System.out.println(bump() + field + bump());
        System.out.println(shared + grow() * shared + grow());
        field = 1;
        field += bump();
        System.out.println(field);
        arr[field & 3] += bump() + arr[field & 3];
        System.out.println(Arrays.toString(arr));
        int x, y, z;
        x = y = z = tick(4) + tick(5);
        System.out.println(x + y + z);
        flush("chain");
        double d = say("a", 1) + (yes("b", false) ? say("c", 2) : say("d", 3)) * say("e", 4);
        System.out.println(d);
        flush("ternary");
        System.out.println(sum(tick(1), tick(2) > 1 ? tick(3) : tick(4), tick(5)));
        flush("args");
        boolean b = yes("p", true) || yes("q", true) && yes("r", false);
        b &= yes("s", false);
        b |= yes("t", true);
        b ^= yes("u", true);
        System.out.println(b);
        flush("logic");
        int[][] grid = new int[3][4];
        int r = 0;
        grid[r++][r++] = r++;
        grid[tick(1)][tick(2)] = tick(3);
        System.out.println(Arrays.toString(grid[0]) + Arrays.toString(grid[1]) + r);
        flush("grid");
        String s = "x" + tick(1) + (tick(2) == 2 ? "y" + tick(3) : "z") + tick(4);
        System.out.println(s);
        flush("concat");
        Random one = new Random(5), two = new Random(5);
        double p = one.nextDouble() - (i > 100 ? 0 : 3 * one.nextDouble()) + one.nextGaussian();
        double q1 = two.nextDouble(), q2 = two.nextDouble(), q3 = two.nextGaussian();
        System.out.println(p == q1 - 3 * q2 + q3);
        List<Integer> l = new ArrayList<>();
        l.add(1);
        System.out.println(l.size() + (l.add(2) ? l.size() : 0) + l.size());
        int n = 0;
        while (n++ < 3 && (k = tick(n)) != 2) log.append("in ");
        System.out.println(n + " " + k);
        flush("while");
        for (int u = 0, v = 10; u < v; u++, v -= 2) log.append(u).append(v).append(' ');
        for (int u = 0, v = 1; u < 20; v = u + v, u = v - u) log.append(u).append(',').append(v).append(' ');
        flush("for");
    }

    static int sum(int... v) {
        int s = 0;
        for (int x : v) s = s * 10 + x;
        return s;
    }

    @Test
    public void integers() {

        int max = Integer.MAX_VALUE, min = Integer.MIN_VALUE;
        System.out.println((max + 1) + " " + (min - 1) + " " + max * 2 + " " + -min + " " + Math.abs(min) + " " + min / -1 + " " + min % -1);
        System.out.println((-7 / 2) + " " + (-7 % 2) + " " + (7 >> 1) + " " + (-7 >> 1) + " " + (-7 >>> 28) + " " + (1 << 33) + " " + (1L << 33) + " " + (-1L >>> 60));
        int sh = 35;
        System.out.println((1 << sh) + " " + (-100 >> sh) + " " + (-100 >>> sh) + " " + (5L << sh) + " " + (min >>> sh));
        long big = 0x7fffffffffffffffL;
        System.out.println((int) big + " " + (short) 70000 + " " + (byte) 200 + " " + (char) 65 + " " + (int) 'z' + " " + (byte) -129 + " " + (big + 1));
        System.out.println((int) 1e20 + " " + (int) -1e20 + " " + (int) Double.NaN + " " + (long) 1e30 + " " + (int) 3.99 + " " + (int) -3.99 + " " + (char) 97.5 + " " + (byte) 300.7 + " " + (short) 1e10);
        byte bb = 120;
        bb += 10;
        short ss = 32000;
        ss += 1000;
        char cc = 'a';
        cc += 1;
        cc++;
        int in = 5;
        in += 3.7;
        in *= 1.5;
        in -= 0.1;
        in /= 2;
        long lo = 7;
        lo += 2.9;
        int shift = 1;
        shift <<= 4;
        shift >>>= 1;
        shift |= 3;
        shift ^= 5;
        shift %= 7;
        System.out.println(bb + " " + ss + " " + cc + " " + in + " " + lo + " " + shift);
        byte[] raw = {(byte) 0xff, 127, -128, 1};
        int acc = 0;
        for (byte v : raw) acc = acc * 31 + v;
        System.out.println(acc + " " + (raw[0] & 0xff) + " " + raw[0] + " " + (raw[0] == -1) + " " + (raw[0] < raw[1]));
        int h = 17;
        for (int i = 0; i < 40; i++) h = 31 * h + i * i;
        System.out.println(h + " " + "hash me".hashCode() + " " + Integer.toHexString(h) + " " + (~h) + " " + (h ^ -1) + " " + +h);
        long seed = 1234567;
        seed = seed * 0x9E3779B97F4A7C15L + 0x5DEECE66DL;
        System.out.println(seed + " " + (seed ^ (seed >>> 32)) + " " + (int) (seed ^ (seed >>> 32)) + " " + 0xFFFFFFFF + " " + 0x80000000 + " " + 1_000_000);
        System.out.println(('a' + 1) + " " + (char) ('a' + 1) + " " + ('a' + 'b') + " " + "" + 'a' + 'b' + " " + (cc > 'b') + " " + (cc - 'a') + " " + 'a' / 2);
        System.out.println(5 / 2 + " " + 5 / 2.0 + " " + 5 / 2 * 2.0 + " " + 1 / 3 * 3 + " " + 1 / 3.0 * 3 + " " + (double) 1 / 3 + " " + 10 % 4.5 + " " + -10.5 % 3);
    }

    static final double TENTH = 0.1, THREE_TENTHS = TENTH + 0.2, SUM = 0.1 + 0.2 + 0.3, PRODUCT = 0.1 * 3 * 7, RATIO = 1 / 49.0 * 49, DEG = Math.PI / 180 * 33, INCH = 25.4 / 1000 * 39.37;
    static final int WRAP = Integer.MAX_VALUE + 2, SHIFTED = 1 << 31, HALF = 7 / 2;
    static final double MINUS_ZERO = -0.0, NOT = 0.0 / 0.0, INF = 1 / 0.0, TINY = 4.9e-324, MIXED = 1 / 2 + 1 / 2.0;
    static final float F = 0.1f, FF = F * 3;
    static final long BIG = 1L << 40;
    static final char LETTER = 'a' + 2;
    static final String TEXT = "v" + 1 + 2.0 + 'c' + true + null + 1e10 + 0.1f;

    @Test
    public void constants() {

        System.out.println(TENTH + " " + THREE_TENTHS + " " + SUM + " " + PRODUCT + " " + RATIO + " " + DEG + " " + INCH + " " + WRAP + " " + SHIFTED + " " + HALF);
        System.out.println(MINUS_ZERO + " " + NOT + " " + INF + " " + TINY + " " + MIXED + " " + F + " " + FF + " " + BIG + " " + LETTER + " " + TEXT);
        double x = 0.1;
        System.out.println((x + 0.2 + 0.3) + " " + (x + (0.2 + 0.3)) + " " + (x * 3 * 7) + " " + (0.1 * 3 * x) + " " + 1 / MINUS_ZERO + " " + -x * 0 + " " + (0.0 == -0.0));
        System.out.println(Math.max(0.0, -0.0) + " " + Math.min(0.0, -0.0) + " " + Math.max(Double.NaN, 1) + " " + Math.min(1, Double.NaN) + " " + Math.max(3, 4L) + " " + Math.max(1, 2.5) + " " + Math.abs(-0.0));
        System.out.println(1e7 + " " + 1.0E-3 + " " + 12345678.9 + " " + 100.0 + " " + 1e-5 + " " + (float) 1.1 + " " + (double) 1.1f + " " + 1e21 + " " + 123456789012L);
        final int seven = 7;
        final double half = 0.5;
        System.out.println(seven / 2 * half + " " + (seven + half) / 3);
        float f = 1.1f;
        f += 1.1;
        f *= 3;
        System.out.println(f + " " + f / 3 + " " + (f + 1.0) + " " + (int) f + " " + (long) f);
        System.out.println(Double.compare(0.0, -0.0) + " " + Double.valueOf(0.0).equals(-0.0) + " " + Double.valueOf(Double.NaN).equals(Double.NaN) + " " + (Double.NaN == Double.NaN) + " " + !(Double.NaN < 1));
    }

    static String kind(String s) {

        switch (s) {
            case "a":
            case "b":
                return "ab";
            case "c":
                s += "!";
            case "d":
                s += "?";
                break;
            default:
                return "other";
            case "e":
                break;
        }
        return s;
    }

    static int number(int n) {

        int r = 0;
        switch (n) {
            case 1: r += 1;
            case 2: {
                r += 10;
                if (n == 2) break;
                r += 100;
            }
            case 3:
                int late = 5;
                r += late;
                break;
            case 4:
                late = 7;
                r += late;
            default:
                r += 1000;
        }
        return r;
    }

    enum Shape {
        DOT, LINE(2), BOX(4, "box") {
            @Override
            double area(double s) {
                return s * s + corners;
            }
        }, ROUND(0, "round") {
            @Override
            double area(double s) {
                return 3 * s * s;
            }

            @Override
            public String toString() {
                return "(" + label + ")";
            }
        };

        final int corners;
        final String label;
        static final Shape FIRST = DOT;

        Shape() { this(1); }

        Shape(int corners) { this(corners, null); }

        Shape(int corners, String label) {
            this.corners = corners;
            this.label = label;
        }

        double area(double s) {
            return 0;
        }

        Shape next() {
            return values()[(ordinal() + 1) % values().length];
        }
    }

    @Test
    public void switches() {

        for (String s : new String[] {"a", "b", "c", "d", "e", "f"}) System.out.print(kind(s) + " ");
        for (int i = 0; i < 6; i++) System.out.print(number(i) + " ");
        System.out.println();
        for (Shape s : Shape.values()) {
            System.out.print(s + " " + s.name() + " " + s.ordinal() + " " + s.corners + " " + s.label + " " + s.area(2) + " " + s.next() + " | ");
            switch (s) {
                case DOT:
                    System.out.print("dot ");
                    continue;
                case BOX:
                    System.out.print("box ");
            }
            System.out.print("after ");
        }
        System.out.println(Shape.valueOf("LINE") == Shape.LINE);
        System.out.println(Shape.FIRST.compareTo(Shape.ROUND) + " " + Shape.FIRST.equals(Shape.DOT));
        try {
            Shape.valueOf("NOPE");
        }
        catch (IllegalArgumentException e) {
            System.out.println(e.getMessage());
        }
        Map<Shape, Integer> m = new java.util.EnumMap<>(Shape.class);
        m.put(Shape.ROUND, 1);
        m.put(Shape.DOT, 2);
        System.out.println(m);
        char c = 'q';
        switch (c) {
            case 'p': System.out.println("p"); break;
            case 'q': System.out.println("q " + (int) c); break;
        }
    }

    @Test
    public void loops() {

        outer:
        for (int i = 0; i < 5; i++) {
            for (int j = 0; ; j++) {
                if (j == 3) continue outer;
                if (i == 3) break outer;
                if (j == 1) continue;
                switch (i) {
                    case 1:
                        break;
                    case 2:
                        continue outer;
                    default:
                        System.out.print(i + "" + j + " ");
                }
                System.out.print("s ");
            }
        }
        int n = 0;
        do {
            n++;
            if (n == 2) continue;
            System.out.print(n + " ");
        } while (n < 4);
        double t = 0;
        for (; t < 0.5; t += 0.1) {}
        System.out.println(t);
        List<Double> l = new ArrayList<>(Arrays.asList(1.5, 2.5, 3.5));
        double total = 0;
        for (double d : l) total += d;
        for (Double d : l) total += d == null ? 0 : d;
        for (int i = l.size() - 1; i >= 0; i--) total = total * 2 + l.get(i);
        for (int i = 0; i < 3; i++) {
            if (i == 1) i++;
            total += i;
        }
        int[] a = {3, 1, 2};
        for (int i = 0; i < a.length; i++) total += a[i] * i + i / 2;
        for (int i = a.length - 1; i > 0; i--) total += a[i - 1] - i;
        for (int i = 1; i + 1 < a.length; i++) total += a[i + 1];
        for (int i = 0; i < a.length; i++) a[i] = i;
        System.out.println(total + Arrays.toString(a));
        List<Supplier<Integer>> fs = new ArrayList<>();
        for (int i = 0; i < 3; i++) {
            int j = i * i;
            fs.add(() -> j + field);
        }
        for (int v : a) fs.add(() -> v * 100);
        field = 7;
        for (Supplier<Integer> f : fs) System.out.print(f.get() + " ");
        System.out.println();
    }

    static class Boom extends RuntimeException {
        final int code;

        Boom(int code) {
            super("boom " + code);
            this.code = code;
        }

        Boom(String s, Throwable t) {
            super(s, t);
            code = -1;
        }
    }

    static int attempt(int n) {

        try {
            log.append("try ");
            if (n == 0) return tick(0);
            if (n == 1) throw new Boom(1);
            if (n == 2) throw new IllegalStateException("two");
            if (n == 3) return new int[2][n - 1].length + new int[1][1][n].length;
            if (n == 4) return n / (n - 4);
            if (n == 5) return Integer.parseInt("x5");
            if (n == 6) return ((String) null).length();
            if (n == 7) return (Integer) (Object) "seven";
            if (n == 8) throw new Boom("wrap", new Boom(8));
            log.append("end ");
        }
        catch (Boom e) {
            log.append(e.getMessage()).append(e.code).append(e.getCause() == null ? "" : e.getCause().getMessage()).append(' ');
            return 100 + e.code;
        }
        catch (IllegalStateException | ArithmeticException e) {
            log.append(e).append(' ');
            if (n == 4) return 44;
        }
        catch (RuntimeException e) {
            log.append(e.getClass().getSimpleName()).append(' ');
            return n;
        }
        finally {
            log.append("finally ");
        }
        return -1;
    }

    static class Res implements AutoCloseable {
        final String name;

        Res(String name) {
            this.name = name;
            log.append("open ").append(name).append(' ');
        }

        @Override
        public void close() {
            log.append("close ").append(name).append(' ');
        }
    }

    static String resources(int n) {

        for (int i = 0; i < 3; i++) {
            try (Res a = new Res("a" + i); Res b = new Res("b" + i)) {
                if (i == n) return a.name + b.name;
                if (n == 5) break;
                if (n == 6) continue;
                log.append("body ");
            }
            finally {
                log.append("fin ");
            }
            log.append("next ");
        }
        return "none";
    }

    @Test
    public void exceptions() {

        for (int i = 0; i < 10; i++) {
            System.out.print(attempt(i) + " ");
            flush("attempt " + i);
        }
        for (int i : new int[] {0, 1, 5, 6, 9}) {
            System.out.print(resources(i) + " ");
            flush("resources " + i);
        }
        int depth = 0;
        for (int i = 0; i < 4; i++) {
            try {
                try {
                    if (i == 1) continue;
                    if (i == 3) break;
                    if (i == 2) throw new Boom(i);
                    depth += 1;
                }
                finally {
                    depth += 10;
                }
                depth += 100;
            }
            catch (Boom b) {
                depth += 1000;
            }
        }
        System.out.println(depth);
        String[] none = new String[3];
        double[] nums = null;
        String msg;
        try {
            none[3] = "x";
            msg = "no";
        }
        catch (ArrayIndexOutOfBoundsException e) {
            msg = e.getMessage();
        }
        System.out.println(msg + none[1] + (nums == null));
        try {
            Object o = nums[0];
            System.out.println(o);
        }
        catch (RuntimeException e) { //Go can't tell a null array from an empty one: another exception than Java's
            System.out.println("npe");
        }
        try {
            throw new Error("bad");
        }
        catch (Throwable e) {
            System.out.println(e);
        }
        try {
            Double empty = null;
            double v = empty;
            System.out.println(v);
        }
        catch (NullPointerException e) {
            System.out.println("unbox");
        }
        try {
            System.out.println("abc".substring(5));
        }
        catch (StringIndexOutOfBoundsException e) {
            System.out.println("sub");
        }
    }

    interface Op {
        double run(double x);
    }

    interface Two {
        int a();
        default int b() { return a() * 2; }
        static int c() { return 9; }
    }

    static class Impl implements Two, Comparable<Impl> {
        final int v;

        Impl(int v) { this.v = v; }

        @Override
        public int a() { return v; }

        @Override
        public int compareTo(Impl o) { return Integer.compare(v, o.v); }

        @Override
        public boolean equals(Object o) { return o instanceof Impl && ((Impl) o).v == v; }

        @Override
        public int hashCode() { return v; }

        @Override
        public String toString() { return "I" + v; }
    }

    class Inner {
        int own = field * 2;

        int both() { return own + field + bump(); }
    }

    static double apply(Op o, double x) { return o == null ? -1 : o.run(x); }

    static double twice(double x) { return x * 2; }

    double plus(double x) { return x + field; }

    @Test
    public void objects() {

        double k = 3;
        Op cube = x -> x * x * x;
        Op anon = new Op() {
            int uses = 0;

            @Override
            public double run(double x) {
                uses++;
                return x * k + uses + field;
            }
        };
        System.out.println(apply(cube, 2) + " " + apply(anon, 2) + " " + apply(anon, 2) + " " + apply(null, 1) + " " + apply(TortureTest::twice, 4) + " " + apply(this::plus, 4) + " " + apply(Math::sqrt, 16));
        Two two = new Impl(4), one = new Two() {
            @Override
            public int a() { return field; }

            @Override
            public int b() { return -1; }
        };
        System.out.println(two.a() + " " + two.b() + " " + one.a() + " " + one.b() + " " + Two.c() + " " + two);
        Inner in = new Inner();
        field = 100;
        System.out.println(in.both() + " " + in.own + " " + new Inner().own);
        Impl nil = null;
        Two maybe = nil;
        Object any = nil;
        System.out.println((maybe == null) + " " + (any == null) + " " + nil + " " + new Impl(3).equals(new Impl(3)) + " " + (new Impl(3) == new Impl(3)) + " " + new Impl(3).equals(null));
        List<Impl> l = new ArrayList<>(Arrays.asList(new Impl(3), new Impl(1), new Impl(2)));
        Collections.sort(l);
        System.out.println(l + " " + l.indexOf(new Impl(2)) + " " + l.contains(new Impl(5)) + " " + Collections.max(l));
        Collections.sort(l, (a, b) -> b.v - a.v);
        System.out.println(l);
        Function<Integer, Function<Integer, Integer>> add = a -> b -> a + b;
        System.out.println(add.apply(3).apply(4));
        DoubleUnaryOperator sq = v -> {
            if (v < 0) return -1;
            double r = v;
            for (int i = 0; i < 20; i++) r = 0.5 * (r + v / r);
            return r;
        };
        System.out.println(sq.applyAsDouble(2) + " " + sq.applyAsDouble(-2));
    }

    String unset;
    static String none() { return null; }
    Double box;
    static String empty;

    static String text(String s) { return s == null ? null : s.isEmpty() ? "" : s.trim(); }

    @Test
    public void nulls() {

        String s = null;
        s += "x";
        System.out.println(s + null + unset + empty + box + text(null) + text(" y "));
        unset += 1;
        System.out.println(unset + new String[2][0].length + Arrays.toString(new String[2]) + Arrays.toString(new Double[2]));
        Integer i = null;
        Integer j = 5;
        j++;
        j += 2;
        int k = j;
        System.out.println(i + " " + j + " " + k + " " + (i == null) + " " + (j == 8) + " " + (j > 7) + " " + j / 3.0);
        boolean on = k > 100;
        Integer pick = on ? j : i;
        Object o = on ? 1 : "one";
        Object n = on ? 1 : 2.0;
        double w = on ? 1 : 2.5;
        long g = on ? 1 : 2L;
        System.out.println(pick + " " + o + " " + n + " " + w + " " + g + " " + (on ? 'a' : 98) + " " + (on ? 'a' : k) + " " + (on ? null : 0));
        Map<String, Integer> m = new HashMap<>();
        m.put("a", 1);
        m.put(null, 2);
        m.merge("a", 5, Integer::sum);
        System.out.println(m.get("a") + " " + m.get("b") + " " + m.get(null) + " " + m.getOrDefault("z", 9) + " " + m.containsKey("b") + " " + m);
        Map<Integer, List<String>> by = new LinkedHashMap<>();
        for (String x : "pear fig apple kiwi plum".split(" ")) by.computeIfAbsent(x.length(), q -> new ArrayList<>()).add(x);
        for (Map.Entry<Integer, List<String>> e : by.entrySet()) System.out.print(e.getKey() + "=" + e.getValue() + ";");
        System.out.println(by.get(4).get(0) + by.get(9));
        Map<String, Object> loose = new LinkedHashMap<>();
        loose.put("s", none());
        loose.put("d", box);
        loose.put("n", null);
        List<Object> objects = new ArrayList<>(Arrays.asList(none(), box, 1));
        objects.add(none());
        for (Object x : loose.values()) System.out.print((x == null) + " ");
        for (Object x : objects) System.out.print((x == null) + " ");
        System.out.println(loose + " " + objects + objects.indexOf(null));
        List<Integer> li = new ArrayList<>(Arrays.asList(5, 6, 7));
        li.remove(1);
        li.remove(Integer.valueOf(7));
        li.add(null);
        System.out.println(li + " " + li.indexOf(null) + " " + "é日本".length() + " " + "é日本".charAt(1) + (int) "é日本".charAt(1));
        Object[] mix = {1, 2.0, 'c', "s", null, 3L, true, 1.5f, new int[0].length};
        for (Object x : mix) System.out.print((x instanceof Integer ? "I" : x instanceof Number ? "N" : x == null ? "-" : "O") + x + " ");
        System.out.println(String.format(Locale.US, "%d %.1f %c %s %s %d %b %.2f", mix));
        System.out.println("a".equals(s) + " " + "a,b,,".split(",").length + " " + "Hello".replace('l', 'L') + " " + "x".compareTo("abc") + " " + "ab".equals("a" + "b"));
        StringBuilder sb = new StringBuilder("q");
        sb.append('c').append(1).append(2.5).append(true).append((String) null).append((Object) null).append(3L).append(new char[0].length);
        System.out.println(sb + " " + sb.length());
    }

    static class Start {
        static final List<String> SEEN = new ArrayList<>();
        static int a = note("a", 1);
        static final int B;
        static int c = 5;

        static {
            B = a + c;
            a = 40;
            note("block", 0);
        }

        static int d = note("d", a + B);
        final double x = 2, y = x * 3, z;
        double w = y + 1;

        {
            w *= 2;
        }

        Start() {
            z = w + c;
            c++;
        }

        Start(int n) {
            this();
            w = n;
        }

        static int note(String s, int v) {
            SEEN.add(s + v);
            return v;
        }
    }

    @Test
    public void starting() {

        System.out.println(Start.SEEN + " " + Start.a + " " + Start.B + " " + Start.c + " " + Start.d);
        Start s = new Start(), t = new Start(3);
        System.out.println(s.x + " " + s.y + " " + s.z + " " + s.w + " " + t.z + " " + t.w + " " + Start.c);
    }

    static <T extends Comparable<T>> T biggest(List<T> l) {

        T best = null;
        for (T x : l) if (best == null || x.compareTo(best) > 0) best = x;
        return best;
    }

    static class Pair<A, B> {
        final A a;
        final B b;

        Pair(A a, B b) {
            this.a = a;
            this.b = b;
        }

        <C> Pair<A, C> with(C c) { return new Pair<>(a, c); }

        static <X> Pair<X, X> same(X x) { return new Pair<>(x, x); }

        @Override
        public String toString() { return "<" + a + "," + b + ">"; }
    }

    @Test
    public void generics() {

        System.out.println(biggest(Arrays.asList(3, 9, 4)) + " " + biggest(Arrays.asList("b", "zz", "c")) + " " + biggest(new ArrayList<Double>()));
        Pair<String, Integer> p = new Pair<>("k", 3);
        System.out.println(p + " " + p.with(2.5) + " " + Pair.same("s") + " " + (p.b + 1) + p.a.length() + " " + p.<String>with(null));
        System.out.println(Arrays.asList(1.0, 2.0, 3.5).stream().mapToDouble(Double::doubleValue).filter(x -> x > 1).sum());
    }
}
