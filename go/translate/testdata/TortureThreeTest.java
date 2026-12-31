package org.athletech.torture;

import static org.junit.Assert.assertEquals;

import java.util.ArrayList;
import java.util.Collections;
import java.util.Comparator;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.function.DoubleUnaryOperator;
import java.util.function.Function;
import java.util.function.Supplier;

import org.junit.Test;

//what the robot code doesn't use yet: classes that extend each other, abstract and local classes, and other things somebody could write
public class TortureThreeTest {

    static StringBuilder log = new StringBuilder();

    interface Named {
        String name();

        default String title() {
            return "<" + name() + ">";
        }
    }

    interface Moving {
        double speed(double t);

        default double twice(double t) {
            return 2 * speed(t);
        }
    }

    abstract static class Mechanism implements Named {

        static int made = 0;
        protected String label;
        protected double power = 0.5, limit;
        final int id;
        int its = 3;

        Mechanism(String label, double limit) {
            id = ++made;
            this.label = label;
            this.limit = limit;
            log.append("Mechanism ").append(label).append(' ').append(describe()).append('\n');
        }

        Mechanism(String label) {
            this(label, 1);
            log.append("short\n");
        }

        abstract double output(double in);

        String describe() {
            return "plain " + label + " " + limit;
        }

        @Override
        public String name() {
            return label;
        }

        final double clipped(double in) {
            return Math.max(-limit, Math.min(limit, output(in) * power));
        }

        private int secret() {
            return 1;
        }

        int secrets() {
            return secret() + id * 0;
        }

        double sum(double... xs) {
            double s = 0;
            for (double x : xs) s += output(x);
            return s;
        }

        static String kind() {
            return "mechanism";
        }

        Mechanism self() {
            return this;
        }
    }

    static class Motor extends Mechanism implements Moving {

        double gain = 2;
        String port = "p" + limit;
        double power = 9;
        private int count;

        {
            log.append("block ").append(gain).append(' ').append(port).append('\n');
            gain++;
        }

        Motor(String label, double gain) {
            super(label);
            this.gain += gain;
        }

        @Override
        double output(double in) {
            count++;
            return gain * in;
        }

        @Override
        String describe() {
            return "motor " + super.describe() + " gain " + gain + " port " + port;
        }

        private int secret() {
            return 7;
        }

        int both() {
            return secret() * 10 + secrets();
        }

        @Override
        public double speed(double t) {
            return t * super.power + power;
        }

        int count() {
            return count;
        }
    }

    static class Geared extends Motor {

        private final double ratio;

        Geared(String label, double ratio) {
            super(label + "/geared", 1);
            this.ratio = ratio;
            power = -1;
            super.power = -2;
            ((Mechanism) this).power = 0.25;
        }

        @Override
        double output(double in) {
            return super.output(in) / ratio;
        }

        @Override
        public String toString() {
            return "Geared(" + label + ", " + ratio + ")";
        }

        @Override
        public String title() {
            return "[" + super.title() + "]";
        }

        @Override
        public boolean equals(Object o) {
            return o instanceof Geared && ((Geared) o).ratio == ratio;
        }

        @Override
        public int hashCode() {
            return (int) (ratio * 100);
        }
    }

    static final class Fixed extends Mechanism {

        Fixed() {
            super("fixed", 0.3);
        }

        @Override
        double output(double in) {
            return Double.isNaN(in) ? 0 : 0.6;
        }

        @Override
        String describe() {
            return "none";
        }
    }

    static String what(Object o) {

        if (o instanceof Geared) return "geared " + ((Geared) o).ratio;
        if (o instanceof Motor) return "motor " + ((Motor) o).gain;
        if (o instanceof Mechanism) return "mechanism " + ((Mechanism) o).id;
        if (o instanceof Named) return "named " + ((Named) o).name();
        return "other " + o;
    }

    @Test
    public void inheritance() {

        Mechanism.made = 0;
        log.setLength(0);
        List<Mechanism> all = new ArrayList<>();
        Motor m = new Motor("m1", 0.5);
        Geared g = new Geared("g1", 4);
        all.add(m);
        all.add(g);
        all.add(new Fixed());
        System.out.print(log);
        for (Mechanism x : all) {
            System.out.println(x.name() + " " + x.title() + " " + x.describe() + " " + x.output(2) + " " + x.clipped(0.7) + " " + x.power + " " + x.id + " " + x.its + " " + x.secrets() + " " + x.sum(1, 2, 3) + " " + x.sum() + " " + what(x));
            if (x instanceof Moving) System.out.println(((Moving) x).speed(3) + " " + ((Moving) x).twice(3) + " " + ((Motor) x).both() + " " + ((Motor) x).power + " " + ((Motor) x).count());
        }
        System.out.println(all.get(1) + " " + all.subList(1, 2) + " " + all.get(1).equals(new Geared("g2", 4)) + " " + all.indexOf(new Geared("g3", 4)) + " " + all.get(1).hashCode() + " " + all.contains(m));
        System.out.println((all.get(0) == m) + " " + (m == all.get(1)) + " " + (g.self() == g) + " " + (g.self() == all.get(1)) + " " + (g != all.get(1).self()));
        System.out.println(Mechanism.kind() + " " + Motor.kind() + " " + Mechanism.made);
        Object o = all.get(1);
        System.out.println(o.equals(g) + " " + (o == g) + " " + o + " " + what(o) + " " + what("text") + " " + what(null) + " " + what(all.get(2)));
        Mechanism none = null;
        Motor no = (Motor) none;
        System.out.println(no == null ? "null" : "not");
        System.out.println(none instanceof Motor);
        try {
            Geared bad = (Geared) all.get(0);
            System.out.println("no exception " + bad);
        }
        catch (ClassCastException e) {
            System.out.println("ClassCastException");
        }
        try {
            System.out.println(none.name());
        }
        catch (NullPointerException e) {
            System.out.println("NullPointerException");
        }
        Map<Mechanism, String> names = new HashMap<>();
        names.put(g, "first");
        names.put(new Geared("other", 4), "second");
        names.put(m, "motor");
        System.out.println(names.size() + " " + names.get(all.get(1)) + " " + names.get(m));
        Named n = m.id > 0 ? g : m;
        Moving v = g;
        System.out.println(n.title() + " " + (n == (Object) all.get(1)) + " " + v.twice(1) + " " + what(n) + " " + what(v));
        Mechanism[] array = {m, g, null};
        for (Mechanism x : array) System.out.print((x == null ? "-" : x.label) + " ");
        array[0].label = "renamed";
        array[1].power *= 2;
        array[1].limit = array[0].limit += 0.5;
        System.out.println(m.label + " " + m.name() + " " + g.clipped(1) + " " + g.limit + " " + m.limit);
        Function<Mechanism, String> f = Mechanism::describe;
        Supplier<String> s = all.get(1)::describe;
        Comparator<Mechanism> by = Comparator.comparingDouble(x -> -x.output(1));
        System.out.println(f.apply(g) + " | " + s.get());
        Collections.sort(all, by);
        for (Mechanism x : all) System.out.print(x.name() + " ");
        System.out.println();
    }

    //the constructor of the class above runs the method of the class below, whose fields aren't set yet
    static class Early {
        int seen;

        Early() {
            seen = value();
        }

        int value() {
            return 1;
        }
    }

    static class Late extends Early {
        int x = 5, y;
        String s = "set";
        Integer box = 4;

        Late() {
            y = x + seen;
        }

        @Override
        int value() {
            y = 77;
            return x + 100 + (s == null ? 1 : 0) + (box == null ? 10 : 0);
        }
    }

    static class Implicit extends Late {
        boolean on = true;
    }

    @Test
    public void constructorOrder() {

        Late l = new Late();
        System.out.println(l.seen + " " + l.x + " " + l.y + " " + l.s + " " + l.box);
        Implicit i = new Implicit();
        System.out.println(i.seen + " " + i.on + " " + i.y + " " + i.value() + " " + new Early().seen);
    }

    static class Counter {
        protected int n;

        void add() { add(1); }

        void add(int k) { n += k; }

        int get() { return n; }
    }

    static class Doubled extends Counter {
        @Override
        void add(int k) { super.add(2 * k); }

        void add(double k) { n += (int) (10 * k); }
    }

    static class Tracked extends Doubled {
        final List<Integer> seen = new ArrayList<>();

        @Override
        void add() {
            seen.add(n);
            super.add();
        }

        @Override
        public String toString() {
            return "Tracked" + seen + n;
        }
    }

    @Test
    public void overloadsAndSuper() {

        Counter[] cs = {new Counter(), new Doubled(), new Tracked()};
        for (Counter c : cs) {
            c.add();
            c.add(5);
            c.add();
            System.out.print(c.get() + " ");
        }
        Tracked t = (Tracked) cs[2];
        t.add(1.5);
        t.add(3);
        System.out.println(t + " " + t.n + " " + cs[2] + " " + "x".concat("" + cs[2]));
    }

    private double base = 10;

    @Test
    public void anonymousOnes() {

        Mechanism.made = 0;
        log.setLength(0);
        final double k = 3;
        int[] calls = {0};
        Mechanism a = new Mechanism("anon", 50) {
            double extra = k + 1;

            @Override
            double output(double in) {
                calls[0]++;
                return in * k + extra + base;
            }

            @Override
            String describe() {
                return super.describe() + " extra " + extra;
            }
        };
        System.out.println(log + a.name() + " " + a.output(2) + " " + a.clipped(100) + " " + a.describe() + " " + calls[0] + " " + a.sum(1, 1));
        base = 20;
        System.out.println(a.output(2));
        Counter c = new Counter() {
            @Override
            int get() {
                Supplier<Integer> s = new Supplier<Integer>() {
                    @Override
                    public Integer get() {
                        return n * 100 + (int) base;
                    }
                };
                return s.get() + super.get();
            }
        };
        c.add(4);
        System.out.println(c.get());
    }

    @Test
    public void localClasses() {

        double scale = 2.5;
        String word = "w";
        class Point {
            double x, y;
            String name;

            Point(double x, double y) {
                this.x = x * scale;
                this.y = y;
            }

            Point plus(Point o) {
                Point p = new Point(0, y + o.y);
                p.x = x + o.x;
                p.name = word + base;
                return p;
            }

            double size() {
                return Math.hypot(x, y);
            }

            @Override
            public String toString() {
                return "(" + x + ", " + y + ", " + name + ")";
            }
        }
        class Weighted extends Point {
            final double weight;

            Weighted(double x, double weight) {
                super(x, 1);
                this.weight = weight;
            }

            @Override
            double size() {
                return weight * super.size() + scale;
            }
        }
        List<Point> ps = new ArrayList<>();
        for (int i = 0; i < 3; i++) ps.add(i == 1 ? new Weighted(i, 3) : new Point(i, i));
        Point sum = new Point(0, 0);
        for (Point p : ps) sum = sum.plus(p);
        System.out.println(sum + " " + ps + " " + ps.get(1).size() + " " + ps.get(2).size());
        Supplier<Point> f = () -> new Weighted(1, 1);
        System.out.println(f.get().size());
        System.out.println(fibonacci(12) + " " + counted("a,b,,c"));
    }

    static int fibonacci(int n) {

        class Memo {
            final int[] known = new int[n + 1];

            int of(int k) {
                if (k < 2) return k;
                if (known[k] == 0) known[k] = of(k - 1) + of(k - 2);
                return known[k];
            }
        }
        return new Memo().of(n);
    }

    static String counted(String text) {

        class Part implements Comparable<Part> {
            final String s;

            Part(String s) { this.s = s; }

            @Override
            public int compareTo(Part o) { return o.s.compareTo(s); }
        }
        List<Part> l = new ArrayList<>();
        for (String s : text.split(",")) l.add(new Part(s));
        Collections.sort(l);
        StringBuilder b = new StringBuilder();
        for (Part p : l) b.append('[').append(p.s).append(']');
        return b.toString();
    }

    class Sensor {
        double read() { return base; }
    }

    class Noisy extends Sensor {
        final double noise;

        Noisy(double noise) { this.noise = noise; }

        @Override
        double read() { return super.read() + noise * base; }
    }

    @Test
    public void innerOnes() {

        Sensor a = new Sensor(), b = new Noisy(0.5), c = this.new Noisy(2);
        base = 4;
        System.out.println(a.read() + " " + b.read() + " " + c.read());
        Function<Double, Sensor> f = Noisy::new;
        Supplier<Sensor> g = Sensor::new;
        System.out.println(f.apply(3.0).read() + " " + g.get().read());
    }

    static class Loud implements Named {
        @Override
        public String name() { return "loud"; }

        @Override
        public String title() { return Named.super.title() + "!"; }
    }

    static class Failure1 extends RuntimeException {
        Failure1(String s) { super(s + "!"); }

        Failure1(int code) { super("code " + code); }
    }

    static class Failure2 extends Failure1 {
        Failure2(int code) { super(code + 1); }

        Failure2() { super("none"); }
    }

    @Test
    public void exceptionsAndDefaults() {

        System.out.println(new Loud().title());
        for (int i = 0; i < 3; i++) {
            try {
                if (i == 0) throw new Failure2(4);
                if (i == 1) throw new Failure2();
                throw new Failure1("one");
            }
            catch (Failure2 e) {
                System.out.println("2 " + e.getMessage());
            }
            catch (RuntimeException e) {
                System.out.println("other " + e.getMessage());
            }
        }
    }

    static int hits;

    static boolean hit(boolean r) {
        hits++;
        return r;
    }

    static int bad(int[] a, int i) { return a[i]; }

    @Test
    public void oddities() {

        hits = 0;
        boolean x = false & hit(true), y = true | hit(false), z = hit(false) & hit(true) | hit(true);
        System.out.println(x + " " + y + " " + z + " " + hits);
        int i = 0, sum = 0;
        do {
            if (++i % 3 == 0) continue;
            sum += i;
        } while (i < 10 && (sum += 1) < 30);
        System.out.println(i + " " + sum);
        char c = 'a';
        c += 2;
        c++;
        char d = (char) (c + 1);
        int e = c + d;
        System.out.println(c + "" + d + " " + e + " " + (char) (d - 32) + " " + (int) c + ('a' + 'b') + (char) 98 + " " + (c > 'b' ? c : 0) + " " + (char) ('x' ^ 1));
        long big = Integer.MAX_VALUE + 1, right = Integer.MAX_VALUE + 1L;
        int wrap = Integer.MAX_VALUE;
        wrap += 2;
        short sh = (short) 70000;
        byte by = (byte) 200;
        by >>>= 1;
        sh *= 3;
        System.out.println(big + " " + right + " " + wrap + " " + sh + " " + by + " " + (5 / 2) + " " + (-5 / 2) + " " + (-5 % 3) + " " + (5 / 2.0) + " " + (int) 3.99e10 + " " + (long) -2.5 + " " + (int) Double.NaN);
        System.out.println(Integer.MIN_VALUE / -1 + " " + Math.abs(Integer.MIN_VALUE) + " " + (1 << 33) + " " + (1L << 33) + " " + (-8 >> 1) + " " + (-8 >>> 28) + " " + (0x7fffffff * 2));
        double lost = 1 / 3 * 3.0, kept = 1 / 3.0 * 3;
        System.out.println(lost + " " + kept + " " + 0.1f + " " + (double) 0.1f + " " + (0.1f + 0.2) + " " + 1e16 + " " + 100.0 + " " + 1.0E-5 + " " + -0.0 + " " + (0.0 == -0.0) + " " + Double.valueOf(0.0).equals(-0.0));
        int n = 7;
        String size = n < 3 ? "small" : n < 6 ? "middle" : n % 2 == 0 ? "even" : n == 7 ? "seven" : "large";
        n = n++ + ++n;
        int[] a = {1, 2, 3};
        int k = 0;
        a[k++] = a[k] + k;
        a[k] += k = 2;
        System.out.println(size + " " + n + " " + a[0] + a[1] + a[2] + " " + k);
        outer:
        for (int p = 0; p < 5; p++) {
            for (int q = 0; ; q++) {
                if (q == 3) continue outer;
                if (p == 3) break outer;
                switch (p * q) {
                    case 0: break;
                    case 1: System.out.print("one ");
                    case 2: System.out.print("two ");
                        break;
                    default: System.out.print(p * q + " ");
                }
            }
        }
        System.out.println();
        for (Object o : new Object[] {1, 2L, 'c', 1.5f, 2.5, "s", null, new int[2].length, true}) System.out.print((o instanceof Number ? ((Number) o).doubleValue() : -1) + " ");
        System.out.println();
        try {
            bad(a, 5);
        }
        catch (ArrayIndexOutOfBoundsException q) {
            System.out.println(q.getMessage());
        }
        try {
            System.out.println(1 / (n - n));
        }
        catch (ArithmeticException q) {
            System.out.println(q.getMessage());
        }
        assertEquals(1, 1);
    }

    static <T extends Comparable<T>> T most(List<? extends T> l) {
        T best = null;
        for (T t : l) if (best == null || t.compareTo(best) > 0) best = t;
        return best;
    }

    static final class Ring<T> {
        private final List<T> items = new ArrayList<>();
        private int head;

        static <A> Ring<A> of(List<A> l) {
            Ring<A> r = new Ring<>();
            for (A a : l) r.items.add(a);
            return r;
        }

        T next() { return items.get(head++ % items.size()); }

        <R> Ring<R> map(Function<? super T, ? extends R> f) {
            Ring<R> r = new Ring<>();
            for (T t : items) r.items.add(f.apply(t));
            return r;
        }
    }

    static double integrate(DoubleUnaryOperator f, double a, double b, int n) {
        double s = 0, h = (b - a) / n;
        for (int i = 0; i < n; i++) s += f.applyAsDouble(a + (i + 0.5) * h) * h;
        return s;
    }

    @Test
    public void generics() {

        List<Integer> l = new ArrayList<>();
        for (int i = 0; i < 5; i++) l.add(i * i % 7);
        System.out.println(most(l) + " " + l);
        Ring<String> r = Ring.of(l).map(x -> "n" + x);
        for (int i = 0; i < 7; i++) System.out.print(r.next() + " ");
        System.out.println(integrate(x -> x * x, 0, 3, 100) + " " + integrate(Math::sin, 0, Math.PI, 50));
        Map<String, List<Integer>> groups = new HashMap<>();
        for (int i : l) groups.computeIfAbsent(i % 2 == 0 ? "even" : "odd", k -> new ArrayList<>()).add(i);
        System.out.println(groups + " " + new HashSet<>(l).size());
    }

    interface One {
        int f(int n);

        default int next(int n) { return f(n) + 1; }
    }

    static class Knows {
        public int f(int n) { return n * 10; }
    }

    static class Says extends Knows implements One {
    }

    enum Sign implements One {
        PLUS {
            @Override
            public int f(int n) { return n; }
        }, MINUS {
            @Override
            public int f(int n) { return -n; }
        }
    }

    private int at;

    @Test
    public void foundByRandomPrograms() {

        One lambda = n -> n * 3;
        System.out.println(lambda.next(2) + " " + new Says().next(2) + " " + Sign.MINUS.next(4) + " " + Sign.PLUS.f(4));
        byte b = 5;
        b += (byte) 200;
        b *= 65535;
        int wide = b + (byte) -7;
        Object boxed = (byte) 200;
        float none = -0.0f;
        none = -(0.0f);
        double d = -7 / (double) '0';
        float g = (short) -0xffL * (float) (float) 1L;
        System.out.println(b + " " + wide + " " + boxed + " " + none + " " + d + " " + g + " " + (byte) -3);
        int i = 0;
        int[] a = {1, 0, 5};
        try {
            a[2] = a[i++] / a[i];
        }
        catch (ArithmeticException e) {
            System.out.println(e.getMessage() + " " + i + " " + a[2]);
        }
        at = 0;
        try {
            for (;;) a[at++] = at;
        }
        catch (ArrayIndexOutOfBoundsException e) {
            System.out.println(at + " " + a[0] + a[1] + a[2]);
        }
        try {
            i = i / 0 + 1 % 0;
        }
        catch (ArithmeticException e) {
            System.out.println("zero " + i);
        }
    }
}
