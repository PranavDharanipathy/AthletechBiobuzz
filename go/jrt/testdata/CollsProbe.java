import java.util.*;
import java.util.function.*;
import java.util.stream.*;

//the JVM's side of colls_java_test.go: the same cases from the same seeds. JDK 25, -XX:+UnlockDiagnosticVMOptions -XX:-UseLibmIntrinsic
//-Djava.util.concurrent.ForkJoinPool.common.parallelism=23. No arguments: one line per case (name, seed, length, hash of its text). name seed: that case's text. -Dtimes=20: 20 times the seeds
public class CollsProbe {

    static StringBuilder out;

    static void p(Object x) { out.append(x).append('\n'); }

    static void t(Runnable f) {
        try {
            f.run();
        }
        catch (RuntimeException x) {
            //a pool thread's exception comes back wrapped in another one of its class, or not, as the threads fall
            Throwable e = x;
            while (e.getCause() != null && e.getCause().getClass() == e.getClass()) e = e.getCause();
            //the JVM's own null messages name bytecode, only an NPE thrown with a text counts
            String m = e instanceof NullPointerException ? e.getMessage() : null;
            p(m != null && m.startsWith("Cannot ") ? e.getClass().getName() : e);
        }
    }

    enum Kind { A, B, C, D, E, F }

    static final class P implements Comparable<P> {
        final int a, b;
        P(int a, int b) { this.a = a; this.b = b; }
        public int hashCode() { return a % 5; }
        public boolean equals(Object o) { return o instanceof P && ((P) o).a == a && ((P) o).b == b; }
        public int compareTo(P o) { return a != o.a ? Integer.compare(a, o.a) : Integer.compare(b, o.b); }
        public String toString() { return a + "/" + b; }
    }

    static final String[] PAIRS = {"Aa", "BB", "C#"};

    static String str(Random r) { return "k" + r.nextInt(300); }
    static String words(Random r) {
        String s = "";
        for (int i = 0, n = 1 + r.nextInt(6); i < n; i++) s += PAIRS[r.nextInt(3)];
        return s;
    }
    static String nullable(Random r) { return r.nextInt(12) == 0 ? null : words(r); }
    static Integer ints(Random r) { return r.nextInt(2000) - 1000; }
    static Integer far(Random r) { return r.nextInt(400) * 65537; }
    static Double dbl(Random r) {
        int k = r.nextInt(300);
        return k == 0 ? Double.NaN : k == 1 ? -0.0 : k == 2 ? Double.POSITIVE_INFINITY : (k - 100) / 8.0;
    }
    static Long lng(Random r) { return (long) r.nextInt(500) * 4294967297L; }
    static P own(Random r) { return new P(r.nextInt(12), r.nextInt(30)); }
    static Kind kind(Random r) { return Kind.values()[r.nextInt(6)]; }

    interface Case { void run(Random r); }

    static final Map<String, Case> CASES = new LinkedHashMap<>();
    static final Map<String, Integer> TIMES = new HashMap<>();

    static void add(String name, int times, Case c) { CASES.put(name, c); TIMES.put(name, times); }

    static <K> void maps(String name, int times, Function<Random, K> g, boolean sorted) {

        add("hash_" + name, times, r -> map(r, g, new HashMap<>()));
        add("hashcap_" + name, times / 4, r -> map(r, g, new HashMap<>(r.nextInt(200))));
        add("linked_" + name, times / 4, r -> map(r, g, new LinkedHashMap<>()));
        if (sorted) add("tree_" + name, times / 2, r -> map(r, g, new TreeMap<>()));
        if (sorted) add("treeback_" + name, times / 4, r -> map(r, g, new TreeMap<>(Collections.reverseOrder())));
        add("set_" + name, times, r -> set(r, g, new HashSet<>()));
        add("linkedset_" + name, times / 4, r -> set(r, g, new LinkedHashSet<>()));
        if (sorted) add("treeset_" + name, times / 4, r -> set(r, g, new TreeSet<>()));
        add("list_" + name, times / 2, r -> list(r, g));
    }

    static <K> void map(Random r, Function<Random, K> g, Map<K, Integer> m) {

        int ops = 20 + r.nextInt(500);
        for (int i = 0; i < ops; i++) {
            K k = g.apply(r);
            int v = r.nextInt(1000);
            int op = r.nextInt(20);
            t(() -> {
                switch (op) {
                    case 0: case 1: case 2: case 3: case 4: case 5: case 6: p(m.put(k, v)); break;
                    case 7: case 8: p(m.remove(k)); break;
                    case 9: p(m.putIfAbsent(k, v)); break;
                    case 10: p(m.computeIfAbsent(k, x -> v % 7 == 0 ? null : v)); break;
                    case 11: p(m.merge(k, v, (a, b) -> (a + b) % 5 == 0 ? null : a + b)); break;
                    case 12: p(m.compute(k, (x, a) -> a == null ? v % 5 == 0 ? null : (Integer) v : a % 6 == 0 ? null : (Integer) (a + 1))); break;
                    case 13: p(m.computeIfPresent(k, (x, a) -> a % 4 == 0 ? null : a - 1)); break;
                    case 14:
                        if (v % 8 != 0) break;
                        for (Iterator<Map.Entry<K, Integer>> it = m.entrySet().iterator(); it.hasNext(); ) {
                            Map.Entry<K, Integer> e = it.next();
                            if (e.getValue() != null && e.getValue() % 7 == v % 7) it.remove();
                        }
                        break;
                    case 15: p(m.get(k) + " " + m.containsKey(k) + " " + m.getOrDefault(k, -5) + " " + m.containsValue(v)); break;
                    case 16: p(m.keySet().remove(k) + " " + m.values().remove(v)); break;
                    case 17: if (v % 10 == 0) p(m.values().removeIf(a -> a != null && a > 700)); break;
                    case 18: if (v % 4 == 0) p(m.put(k, null)); break;
                    case 19:
                        Map<K, Integer> more = new HashMap<>();
                        for (int j = 0; j < v % 40; j++) more.put(g.apply(r), j);
                        m.putAll(more);
                        break;
                }
            });
            if (i % 16 == 0) p(m);
            if (i % 97 == 96 && v < 100) m.clear();
        }
        p(m);
        p(m.size() + " " + m.isEmpty() + " " + m.keySet() + m.values() + m.entrySet());
        p(m.hashCode() + " " + m.keySet().hashCode() + " " + m.equals(new HashMap<>(m)) + " " + new HashMap<>(m).equals(m));
        p(new HashMap<>(m));
        p(new HashSet<>(m.keySet()));
        p(new HashSet<>(m.values()));
        p(m.keySet().stream().map(x -> "" + x).collect(Collectors.toList()));
        t(() -> {
            int n = 0;
            for (Map.Entry<K, Integer> e : m.entrySet()) {
                e.setValue(++n);
                if (n == 3) m.remove(e.getKey());
            }
            p(n);
        });
        p(m);
        m.replaceAll((k, v) -> v == null ? 1 : v * 2);
        StringBuilder s = new StringBuilder();
        m.forEach((k, v) -> s.append(k).append(':').append(v).append(';'));
        p(s);
        if (m instanceof TreeMap) {
            TreeMap<K, Integer> n = (TreeMap<K, Integer>) m;
            for (int i = 0; i < 20; i++) {
                K k = g.apply(r);
                p(n.floorKey(k) + " " + n.lowerKey(k) + " " + n.ceilingKey(k) + " " + n.higherKey(k) + " " + n.floorEntry(k) + " " + n.higherEntry(k));
            }
            t(() -> p(n.firstKey() + " " + n.lastKey() + " " + n.firstEntry() + n.lastEntry()));
            p(n.pollFirstEntry() + " " + n.pollLastEntry() + " " + n);
        }
    }

    static <K> List<K> some(Random r, Function<Random, K> g, int most) {
        List<K> l = new ArrayList<>();
        for (int i = 0, n = r.nextInt(most); i < n; i++) l.add(g.apply(r));
        return l;
    }

    static <K> void set(Random r, Function<Random, K> g, Set<K> s) {

        for (int i = 0, n = 10 + r.nextInt(150); i < n; i++) {
            K k = g.apply(r);
            int op = r.nextInt(16), v = r.nextInt(100);
            t(() -> {
                switch (op) {
                    case 9: case 10: p(s.remove(k)); break;
                    case 11: p(s.addAll(some(r, g, 60))); break;
                    case 12: if (v < 40) p(s.removeAll(some(r, g, 30))); break;
                    case 13: if (v < 20) p(s.retainAll(new HashSet<>(some(r, g, 200)))); break;
                    case 14: p(s.contains(k) + " " + s.containsAll(some(r, g, 3))); break;
                    case 15: if (v < 20) p(s.removeIf(x -> ("" + x).hashCode() % 3 == 0)); break;
                    default: p(s.add(k));
                }
            });
            if (i % 8 == 0) p(s);
        }
        p(s);
        p(s.hashCode() + " " + s.equals(new HashSet<>(s)) + " " + new HashSet<>(s) + new LinkedHashSet<>(s) + new ArrayList<>(s));
        HashSet<K> big = new HashSet<>(some(r, g, 400));
        p(big);
        p(Arrays.toString(s.toArray()) + Collections.unmodifiableSet(s));
        t(() -> { for (K k : s) if (s.size() > 1) s.remove(k); });
        p(s);
    }

    static <K> void list(Random r, Function<Random, K> g) {

        List<K> l = new ArrayList<>(some(r, g, 40));
        for (int i = 0, n = 10 + r.nextInt(100); i < n; i++) {
            K k = g.apply(r);
            int op = r.nextInt(18), at = r.nextInt(l.size() + 3) - 1, v = r.nextInt(100);
            t(() -> {
                switch (op) {
                    case 0: l.add(at, k); break;
                    case 1: p(l.set(at, k)); break;
                    case 2: p(l.remove(at)); break;
                    case 3: p(l.remove(k)); break;
                    case 4: p(l.indexOf(k) + " " + l.lastIndexOf(k) + " " + l.contains(k)); break;
                    case 5: p(l.addAll(at, some(r, g, 10))); break;
                    case 6: p(l.get(at)); break;
                    case 7: p(l.subList(at, at + v % 5)); break;
                    case 8:
                        List<K> sub = l.subList(at, Math.min(at + v % 9, l.size()));
                        sub.add(k);
                        p(sub.size() + " " + sub);
                        if (v % 3 == 0) sub.remove(v % 4);
                        if (v % 3 == 1) sub.clear();
                        if (v % 7 == 1) l.add(k);
                        p(sub + " " + sub.indexOf(k));
                        break;
                    case 9: if (v < 30) p(l.removeIf(x -> ("" + x).hashCode() % 4 == 0)); break;
                    case 10: if (v < 30) p(l.removeAll(some(r, g, 20))); break;
                    case 11: if (v < 10) p(l.retainAll(some(r, g, 300))); break;
                    case 12:
                        for (Iterator<K> it = l.iterator(); it.hasNext(); ) if (("" + it.next()).hashCode() % 9 == v % 9) it.remove();
                        break;
                    case 13: Collections.reverse(l); break;
                    case 14: Collections.shuffle(l, new Random(v)); break;
                    case 15: Collections.swap(l, at, v % 5); break;
                    default: p(l.add(k));
                }
            });
            if (i % 4 == 0) p(l);
        }
        p(l + " " + l.hashCode() + " " + l.equals(new ArrayList<>(l)));
        t(() -> { int n = 0; for (K k : l) { p(k); if (++n == 2) l.add(k); } });
        t(() -> l.forEach(k -> { p(k); if (l.size() < 40) l.add(k); }));
        t(() -> l.stream().forEach(k -> { p(k); if (l.size() < 44) l.add(k); }));
        t(() -> p(l.stream().anyMatch(k -> { p(k); if (l.size() < 48) l.add(k); return false; })));
        t(() -> { for (K k : l) if (l.size() > 1) l.remove(l.size() - 1); });
        p(l);
        p(l.stream().distinct().map(x -> x + "!").collect(Collectors.joining(",", "<", ">")));
        p(l.stream().skip(3).limit(5).collect(Collectors.toList()));
        p(l.stream().collect(Collectors.groupingBy(x -> ("" + x).length())));
        p(l.stream().collect(Collectors.groupingBy(x -> "" + x, Collectors.counting())));
        p(l.stream().collect(Collectors.toSet()));
        p(l.stream().collect(Collectors.toMap(x -> "" + x, x -> 1, Integer::sum)));
        t(() -> p(l.stream().collect(Collectors.toMap(x -> "" + x, x -> 1))));
        p(l.stream().collect(Collectors.partitioningBy(x -> ("" + x).length() > 4)));
        p(l.parallelStream().map(x -> "" + x).collect(Collectors.groupingBy(x -> x.length(), Collectors.mapping(x -> x + x, Collectors.joining("|")))));
        p(l.parallelStream().collect(Collectors.groupingBy(x -> "" + x, Collectors.counting())));
        p(l.parallelStream().collect(Collectors.toSet()));
    }

    static void errors(Random r) {

        for (List<String> l : Arrays.asList(Arrays.asList("a", "b", "c"), new ArrayList<>(Arrays.asList("a", "b", "c")), Collections.singletonList("a"), Collections.<String>emptyList(),
                Collections.unmodifiableList(new ArrayList<>(Arrays.asList("b", "a"))))) {
            t(() -> p(l.get(-1)));
            t(() -> p(l.get(3)));
            t(() -> p(l.set(0, "z")));
            t(() -> p(l.set(3, "z")));
            t(() -> p(l.remove(1)));
            t(() -> p(l.remove("a")));
            t(() -> p(l.remove("nope")));
            t(() -> p(l.add("q")));
            t(() -> l.add(1, "r"));
            t(() -> l.add(9, "r"));
            t(() -> p(l.addAll(Collections.<String>emptyList())));
            t(() -> p(l.addAll(Arrays.asList("m", "n"))));
            t(() -> p(l.subList(1, 2)));
            t(() -> p(l.subList(0, 9)));
            t(() -> p(l.subList(-1, 1)));
            t(() -> p(l.subList(1, 0)));
            t(() -> p(l.subList(0, 1).get(1)));
            t(() -> l.sort(null));
            t(() -> l.sort((a, b) -> b.compareTo(a)));
            t(() -> Collections.sort(l));
            t(() -> p(l.removeIf(x -> x.equals("m"))));
            t(() -> p(l.iterator().next()));
            t(() -> { Iterator<String> it = l.iterator(); it.next(); it.remove(); });
            t(() -> l.replaceAll(x -> x + "."));
            t(() -> p(l + " " + l.size() + " " + l.contains("a.") + " " + l.indexOf(null)));
            t(() -> l.clear());
            t(() -> p(l + " " + l.hashCode()));
        }
        String[] arr = {"x", "y"};
        List<String> view = Arrays.asList(arr);
        view.set(0, "w");
        arr[1] = "v";
        p(view + arr[0]);
        t(() -> new ArrayList<String>(-1));
        t(() -> new HashMap<String, String>(-3));
        t(() -> new ArrayList<String>().iterator().next());
        t(() -> new HashMap<String, String>().entrySet().iterator().next());
        t(() -> new ArrayList<String>().iterator().remove());
        t(() -> Collections.max(new ArrayList<Integer>()));
        t(() -> new TreeMap<String, String>().put(null, ""));
        t(() -> new TreeMap<String, String>().get(null));
        t(() -> new TreeMap<String, String>().firstKey());
        t(() -> new TreeSet<String>().first());
        t(() -> new ArrayDeque<String>().add(null));
        t(() -> new ArrayDeque<String>().pop());
        t(() -> new ArrayDeque<String>().getFirst());
        p(new ArrayDeque<String>().poll());
        t(() -> Collections.singletonMap("a", 1).put("b", 2));
        t(() -> Collections.singleton("a").add("b"));
        t(() -> Collections.unmodifiableMap(new HashMap<>(Collections.singletonMap("a", 1))).remove("a"));
        t(() -> Collections.unmodifiableMap(new HashMap<>(Collections.singletonMap("a", 1))).keySet().iterator().remove());
        t(() -> new HashMap<>(Collections.singletonMap("a", 1)).keySet().add("b"));
        p(Collections.singletonMap("a", null) + "" + Collections.singleton(null) + Collections.nCopies(3, "x") + Collections.emptyMap() + Collections.emptySet());
        EnumMap<Kind, String> em = new EnumMap<>(Kind.class);
        for (int i = 0; i < 9; i++) p(em.put(kind(r), "v" + i));
        p(em + " " + em.containsKey(Kind.C) + em.keySet() + em.values());
        t(() -> em.put(null, ""));
        p(em.get(null) + " " + em.remove(null));
        for (Kind k : em.keySet()) em.remove(k);
        p(em);
        t(() -> Arrays.copyOf(new double[3], -1));
        t(() -> Arrays.copyOfRange(new double[3], 2, 1));
        t(() -> Arrays.copyOfRange(new double[3], 4, 5));
        t(() -> Arrays.copyOfRange(new double[3], -1, 2));
        p(Arrays.toString(Arrays.copyOfRange(new double[]{1, 2, 3}, 1, 5)) + Arrays.toString(Arrays.copyOf(new String[]{"a"}, 3)));
        t(() -> Arrays.sort(new double[3], 2, 1));
        t(() -> Arrays.sort(new double[3], -1, 1));
        t(() -> Arrays.sort(new double[3], 0, 4));
        t(() -> Arrays.fill(new double[3], 0, 4, 1));
        t(() -> { Stream<String> s = Stream.of("a", "b"); s.map(x -> x); s.map(x -> x); });
        t(() -> Stream.of("a", null).max(Comparator.naturalOrder()));
        t(() -> Stream.of("b", "a").limit(-2));
        t(() -> p(Stream.of("b", null, "a").sorted(Comparator.nullsFirst(Comparator.reverseOrder())).collect(Collectors.toList())));
        t(() -> Optional.empty().get());
        t(() -> Optional.of(null));
        t(() -> DoubleStream.empty().max().getAsDouble());
        p(Optional.of("a") + "" + Optional.empty() + OptionalDouble.of(2) + OptionalInt.empty() + Optional.of(1).equals(Optional.of(1)) + Optional.of("a").hashCode());
        t(() -> IntStream.range(0, 9).parallel().forEach(i -> { if (i == 4) throw new IllegalStateException("four"); }));
        t(() -> Objects.requireNonNull(null));
    }

    static void laziness(Random r) {

        List<Integer> l = new ArrayList<>(Arrays.asList(5, 3, 8, 1, 9, 2));
        Stream<Integer> s = l.stream().peek(x -> p("a" + x)).filter(x -> x > 2).peek(x -> p("b" + x)).map(x -> x * 2);
        l.add(7);
        p("not yet");
        p(s.limit(3).collect(Collectors.toList()));
        p(l.stream().peek(x -> p("c" + x)).sorted().peek(x -> p("d" + x)).findFirst());
        p(l.stream().peek(x -> p("e" + x)).count());
        p(l.stream().peek(x -> p("f" + x)).filter(x -> x > 4).count());
        p(l.stream().peek(x -> p("g" + x)).skip(2).limit(2).count());
        p(Stream.iterate(1, x -> { p("i" + x); return x * 3; }).peek(x -> p("h" + x)).limit(4).reduce(0, Integer::sum));
        p(l.stream().flatMap(x -> l.stream().limit(x % 3).map(y -> x + "-" + y)).peek(x -> p("j" + x)).skip(1).limit(4).collect(Collectors.joining(" ")));
        p(l.stream().flatMap(x -> x > 5 ? null : Stream.of(x, x)).collect(Collectors.toList()));
        p(l.stream().noneMatch(x -> { p("k" + x); return x == 8; }));
        p(l.stream().allMatch(x -> { p("l" + x); return x != 1; }));
        p(IntStream.rangeClosed(1, 5).mapToObj(i -> "n" + i).collect(Collectors.toList()));
        p(IntStream.range(0, 5).map(i -> i * i).boxed().collect(Collectors.toList()));
        p(l.stream().mapToInt(x -> x).summaryStatistics());
        p(l.stream().mapToDouble(x -> x / 3.0).summaryStatistics());
        p(l.stream().mapToLong(x -> x).sum() + " " + l.stream().mapToInt(x -> x).average() + IntStream.range(3, 1).max());
        p(Stream.concat(l.stream(), Stream.of(100)).sorted(Comparator.reverseOrder()).collect(Collectors.toList()));
        p(l.stream().min(Comparator.comparing((Integer x) -> x % 4).thenComparing(Comparator.reverseOrder())));
        p(Arrays.toString(l.stream().toArray()) + Arrays.toString(l.stream().toArray(Integer[]::new)) + Arrays.toString(l.toArray(new Integer[9])));
        Iterator<Integer> it = l.stream().filter(x -> { p("m" + x); return x % 2 == 1; }).iterator();
        while (it.hasNext()) p(it.next());
        p("héλ".chars().boxed().collect(Collectors.toList()));
        p(l.stream().collect(Collectors.averagingDouble(x -> x * 0.1)) + " " + l.stream().collect(Collectors.summingDouble(x -> x * 0.1)) + " " + l.stream().collect(Collectors.averagingInt(x -> x)));
        p(l.stream().collect(Collectors.collectingAndThen(Collectors.toList(), Collections::unmodifiableList)));
        p(l.stream().collect(Collectors.minBy(Comparator.naturalOrder())) + " " + l.stream().collect(Collectors.reducing(1, (a, b) -> a * b)));
        p(l.stream().collect(Collectors.groupingBy(x -> x % 3, TreeMap::new, Collectors.mapping(x -> x * 2, Collectors.toList()))));
    }

    static double wide(Random r) { return (r.nextDouble() - 0.5) * Math.pow(10, r.nextInt(30) - 15); }

    static void sums(Random r) {

        double[] a = new double[r.nextInt(1000)];
        for (int i = 0; i < a.length; i++) a[i] = wide(r);
        p(Arrays.stream(a).sum() + " " + Arrays.stream(a).average() + " " + Arrays.stream(a).min() + " " + Arrays.stream(a).max());
        p(Arrays.stream(a).parallel().sum() + " " + Arrays.stream(a).parallel().average());
        p(Arrays.stream(a).reduce(0, Double::sum) + " " + Arrays.stream(a).parallel().reduce(0, Double::sum) + " " + Arrays.stream(a).parallel().filter(x -> x > 0).reduce(Double::sum));
        p(IntStream.range(0, a.length).parallel().mapToObj(i -> a[i]).reduce(0.5, Double::sum));
        p(IntStream.range(3, a.length).parallel().mapToObj(i -> new double[]{a[i]}).reduce(new double[1], (x, y) -> new double[]{x[0] + y[0]})[0]);
        List<Double> l = Arrays.stream(a).boxed().collect(Collectors.toList());
        p(l.parallelStream().mapToDouble(Double::doubleValue).sum() + " " + l.parallelStream().sorted().reduce(0.0, Double::sum) + " " + l.stream().collect(Collectors.summingDouble(x -> x)));
        p(l.parallelStream().flatMapToDouble(x -> DoubleStream.of(x, -x / 3)).sum());
        p(l.stream().mapToDouble(x -> x).summaryStatistics());
        double[] b = a.clone();
        Arrays.sort(b);
        p(Arrays.hashCode(b) + " " + Arrays.toString(Arrays.stream(b).limit(9).toArray()));
        int[] seen = new int[a.length];
        IntStream.range(0, a.length).parallel().forEach(i -> seen[i]++);
        p(Arrays.stream(seen).sum() + " " + Arrays.stream(a).filter(x -> x > 1).count());
        if (a.length > 3) {
            a[2] = Double.POSITIVE_INFINITY;
            p(Arrays.stream(a).sum() + " " + Arrays.stream(a).average());
            a[3] = r.nextBoolean() ? Double.NEGATIVE_INFINITY : Double.NaN;
            p(Arrays.stream(a).sum() + " " + Arrays.stream(a).max());
        }
    }

    static void sorts(Random r) {

        int n = r.nextInt(6) == 0 ? r.nextInt(5000) : r.nextInt(300), runs = r.nextInt(5);
        double[] a = new double[n];
        for (int i = 0; i < n; i++) {
            int k = r.nextInt(40);
            a[i] = k == 0 ? Double.NaN : k == 1 ? -0.0 : k == 2 ? 0.0 : k < 9 ? r.nextInt(7) - 3 : runs > 2 ? i / (1 + n / runs) * 50 + i % (1 + n / runs) * (runs % 2 * 2 - 1) : r.nextGaussian() * 1e3;
        }
        double[][] rows = new double[n][];
        for (int i = 0; i < n; i++) rows[i] = new double[]{a[i], i};
        List<Integer> order = new ArrayList<>();
        int[] calls = {0};
        for (int c = 0; c < 4; c++) {
            int how = c;
            double[][] x = rows.clone();
            Comparator<double[]> cmp = (u, v) -> {
                calls[0]++;
                switch (how) {
                    case 0: return Double.compare(u[0], v[0]);
                    case 1: return u[0] < v[0] ? -1 : 1;
                    case 2: return (int) (u[0] - v[0]);
                    default: return u[0] < v[0] ? -1 : u[0] > v[0] ? 1 : 0;
                }
            };
            t(() -> {
                Arrays.sort(x, cmp);
                int h = 0;
                for (double[] y : x) h = 31 * h + (int) y[1];
                p(how + " " + h);
            });
            p(calls[0]);
        }
        List<Double> l = new ArrayList<>();
        for (double v : a) l.add(v);
        Collections.sort(l);
        p(l.hashCode());
        l.sort(Collections.reverseOrder());
        p(l.hashCode());
        Double[] boxes = l.toArray(new Double[0]);
        Arrays.sort(boxes);
        p(Arrays.hashCode(boxes));
        double[] b = a.clone();
        int from = n == 0 ? 0 : r.nextInt(n), to = from + r.nextInt(n - from + 1);
        Arrays.sort(b, from, to);
        p(Arrays.hashCode(b));
        Arrays.sort(b);
        p(Arrays.hashCode(b));
        for (int i = 0; i < 20; i++) p(Arrays.binarySearch(b, r.nextInt(3) == 0 || n == 0 ? r.nextInt(400) - 200.0 : a[r.nextInt(n)]));
        for (int i = 0; i < 5; i++) p(Collections.binarySearch(new ArrayList<>(Arrays.asList(1, 4, 6, 9)), r.nextInt(11)));
    }

    static void deque(Random r) {

        ArrayDeque<Integer> d = new ArrayDeque<>();
        for (int i = 0, n = r.nextInt(300); i < n; i++) {
            int v = r.nextInt(50), op = r.nextInt(16);
            t(() -> {
                switch (op) {
                    case 0: case 1: case 2: d.add(v); break;
                    case 3: case 4: d.addFirst(v); break;
                    case 5: d.push(v); break;
                    case 6: p(d.poll()); break;
                    case 7: p(d.pollLast()); break;
                    case 8: p(d.peek() + " " + d.peekLast()); break;
                    case 9: p(d.removeFirstOccurrence(v)); break;
                    case 10: p(d.removeLastOccurrence(v)); break;
                    case 11: p(d.pop()); break;
                    case 12: if (v < 5) p(d.removeIf(x -> x % 3 == 0)); break;
                    case 13: for (Iterator<Integer> it = d.iterator(); it.hasNext(); ) if (it.next() % 10 == v % 10) it.remove(); break;
                    case 14: for (Iterator<Integer> it = d.descendingIterator(); it.hasNext(); ) if (it.next() % 10 == v % 10) it.remove(); break;
                    default: d.addAll(Arrays.asList(v, v + 1));
                }
            });
            if (i % 4 == 0) p(d + " " + d.size() + " " + d.contains(v));
        }
        p(new ArrayList<>(d) + " " + d.stream().map(x -> x + 1).collect(Collectors.toList()));
    }

    static void props(Random r) {

        Properties x = new Properties();
        int kind = r.nextInt(3), n = r.nextInt(500);
        for (int i = 0; i < n; i++) {
            String k = kind == 0 ? "key." + r.nextInt(2000) : kind == 1 ? words(r) : r.nextBoolean() ? words(r) : str(r);
            if (r.nextInt(3) == 0) x.setProperty(k, "v" + i);
            else x.put(k, "v" + i);
            if (i % 60 == 0) p(x + "" + x.stringPropertyNames());
        }
        p(x);
        p(x.stringPropertyNames());
        Properties y = new Properties(x);
        y.setProperty("only", "1");
        p(y + " " + y.stringPropertyNames().size() + y.getProperty("k1") + y.getProperty("none") + y.getProperty("none", "d") + y.size() + y.stringPropertyNames());
    }

    static void text(Random r) {

        p(Arrays.toString(new double[]{1, -0.0, 1e21}) + Arrays.toString(new int[]{1, -2}) + Arrays.toString(new byte[]{1, -2}) + Arrays.toString(new boolean[]{true}) + Arrays.toString((double[]) null));
        p(Arrays.hashCode(new byte[]{1, -2}) + " " + Arrays.hashCode(new long[]{1L << 40}) + " " + Arrays.hashCode(new String[]{"a", null}));
        p(Arrays.equals(new double[]{Double.NaN}, new double[]{Double.NaN}) + " " + Arrays.equals(new double[]{0.0}, new double[]{-0.0}));
        p(Arrays.asList(1.5, 2.0, null).equals(Arrays.asList(1.5, 2.0, null)) + " " + Arrays.asList(0.0).equals(Arrays.asList(-0.0)) + " " + Arrays.asList(1).equals(Arrays.asList(1L)));
        List<Object> self = new ArrayList<>();
        self.add(self);
        self.add(1.0);
        self.add("s");
        self.add(null);
        self.add(Arrays.asList(1L, true, 'c'));
        self.add(Collections.singletonMap("k", 2.5f));
        p(self);
        Map<String, List<Double>> m = new TreeMap<>();
        for (int i = 0; i < 20; i++) m.computeIfAbsent(str(r), k -> new ArrayList<>()).add(r.nextDouble());
        p(m + " " + m.hashCode());
        p(new HashMap<>(m).equals(m) + " " + new TreeSet<>(m.keySet()).equals(new HashSet<>(m.keySet())) + " " + new TreeMap<>(m).descendingMap().size());
        List<String> l = new ArrayList<>(m.keySet());
        l.sort(Comparator.comparing(String::length).thenComparing(Comparator.reverseOrder()));
        p(l);
        l.sort(Comparator.comparingInt(String::hashCode).reversed());
        p(l + Collections.max(l) + Collections.min(l, Comparator.comparing(String::length)) + Collections.frequency(l, "k1"));
        Collections.rotate(l, 3);
        p(l);
    }

    static long hash(String s) {
        long h = 0xcbf29ce484222325L;
        for (byte b : s.getBytes(java.nio.charset.StandardCharsets.UTF_8)) h = (h ^ (b & 255)) * 0x100000001b3L;
        return h;
    }

    static String text(String name, int seed) {
        out = new StringBuilder();
        CASES.get(name).run(new Random(seed * 7919L + name.hashCode()));
        return out.toString();
    }

    public static void main(String[] a) throws Exception {

        maps("str", 60, CollsProbe::str, true);
        maps("words", 200, CollsProbe::words, true);
        maps("null", 60, CollsProbe::nullable, false);
        maps("int", 60, CollsProbe::ints, true);
        maps("far", 200, CollsProbe::far, true);
        maps("double", 60, CollsProbe::dbl, true);
        maps("long", 60, CollsProbe::lng, true);
        maps("own", 200, CollsProbe::own, true);
        add("errors", 3, CollsProbe::errors);
        add("laziness", 1, CollsProbe::laziness);
        add("sums", 300, CollsProbe::sums);
        add("sorts", 400, CollsProbe::sorts);
        add("deque", 200, CollsProbe::deque);
        add("props", 200, CollsProbe::props);
        add("text", 5, CollsProbe::text);
        //ranges from 2^24 split 1:7
        add("big", 1, r -> p(IntStream.range(0, (1 << 24) + 12345).parallel().mapToDouble(i -> 1.0 / (i + 1)).reduce(0, Double::sum)));
        java.io.PrintStream o = new java.io.PrintStream(new java.io.FileOutputStream(java.io.FileDescriptor.out), false, "UTF-8");
        if (a.length == 2) o.print(text(a[0], Integer.parseInt(a[1])));
        else for (String n : CASES.keySet()) for (int i = 0; i < TIMES.get(n) * Integer.getInteger("times", 1); i++) {
            String s = text(n, i);
            o.print(n + " " + i + " " + s.length() + " " + Long.toHexString(hash(s)) + "\n");
        }
        o.flush();
    }
}
