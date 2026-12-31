import java.math.BigDecimal;
import java.math.BigInteger;
import java.math.MathContext;
import javax.lang.model.type.*;

//a translated expression: Go text, how tight it binds, its Java type and the Go type the text really has
final class Ex {

    static final int OR = 1, AND = 2, CMP = 3, ADD = 4, MUL = 5, UNARY = 6, PRIMARY = 7;

    final String s;
    final int prec;
    final TypeMirror t;
    final String go;        //"untyped int", "untyped float", "untyped rune" for bare literals
    boolean nonNull;
    Object value;           //Java's value of a compile time constant
    Q exact;                //what Go's compiler makes of the same text
    boolean typed;          //a typed Go constant is rounded after every step, an untyped one never
    Ex not;                 //the opposite, when Go has a plain form for it
    boolean opaque;         //constant in Go, but don't build constant arithmetic on it

    Ex(String s, int prec, TypeMirror t, String go) {
        this.s = s;
        this.prec = prec;
        this.t = t;
        this.go = go;
    }

    Ex nn() {
        nonNull = true;
        return this;
    }

    Ex with(String s, int prec, String go) {
        Ex e = new Ex(s, prec, t, go);
        e.nonNull = nonNull;
        return e;
    }

    Ex as(TypeMirror t) {
        Ex e = new Ex(s, prec, t, go);
        e.nonNull = nonNull;
        e.value = value;
        e.exact = exact;
        e.typed = typed;
        e.opaque = opaque;
        return e;
    }

    Ex opposite(String s, int prec) {
        not = new Ex(s, prec, t, go);
        not.not = this;
        return this;
    }

    Ex negated() { return not != null ? not : new Ex("!" + at(UNARY), UNARY, t, go); }

    boolean konst() { return exact != null; }
    boolean untyped() { return go != null && go.startsWith("untyped"); }

    String at(int min) { return prec < min ? "(" + s + ")" : s; }

    //---- constants

    record Q(BigInteger n, BigInteger d) {

        static Q of(BigInteger n, BigInteger d) {
            if (d.signum() < 0) {
                n = n.negate();
                d = d.negate();
            }
            BigInteger g = n.gcd(d);
            return g.signum() == 0 || g.equals(BigInteger.ONE) ? new Q(n, d) : new Q(n.divide(g), d.divide(g));
        }

        static Q of(long x) { return new Q(BigInteger.valueOf(x), BigInteger.ONE); }

        static Q of(BigDecimal x) {
            BigInteger u = x.unscaledValue();
            return x.scale() >= 0 ? of(u, BigInteger.TEN.pow(x.scale())) : new Q(u.multiply(BigInteger.TEN.pow(-x.scale())), BigInteger.ONE);
        }

        Q add(Q o) { return of(n.multiply(o.d).add(o.n.multiply(d)), d.multiply(o.d)); }
        Q sub(Q o) { return of(n.multiply(o.d).subtract(o.n.multiply(d)), d.multiply(o.d)); }
        Q mul(Q o) { return of(n.multiply(o.n), d.multiply(o.d)); }
        Q div(Q o) { return of(n.multiply(o.d), d.multiply(o.n)); }
        Q neg() { return new Q(n.negate(), d); }
        boolean whole() { return d.equals(BigInteger.ONE); }

        double toDouble() { return d.equals(BigInteger.ONE) && n.bitLength() < 53 ? n.longValue() : Double.parseDouble(decimal().toString()); }
        float toFloat() { return Float.parseFloat(decimal().toString()); }
        private BigDecimal decimal() { return new BigDecimal(n).divide(new BigDecimal(d), new MathContext(120)); }
    }

    static Q exactOf(Object v) {

        if (v instanceof Double x) return Double.isNaN(x) || Double.isInfinite(x) || x == 0 && 1 / x < 0 ? null : Q.of(new BigDecimal(x));
        if (v instanceof Float x) return Float.isNaN(x) || Float.isInfinite(x) || x == 0 && 1 / x < 0 ? null : Q.of(new BigDecimal(x));
        if (v instanceof Character x) return Q.of(x);
        if (v instanceof Number x) return Q.of(x.longValue());
        return null;
    }

    //does Go's value, rounded to the Java type of v, equal v
    static boolean same(Q q, Object v) {

        if (q == null) return false;
        if (v instanceof Double x) return Double.compare(q.toDouble(), x) == 0;
        if (v instanceof Float x) return Float.compare(q.toFloat(), x) == 0;
        if (v instanceof Character x) return q.equals(Q.of(x));
        if (v instanceof Number x) return q.equals(Q.of(x.longValue()));
        return false;
    }

    static Object cast(Object v, TypeKind to) {

        if (v instanceof Boolean || v instanceof String || v == null) return v;
        Number n = v instanceof Character c ? (Number) (int) c : (Number) v;
        boolean fp = n instanceof Double || n instanceof Float;
        return switch (to) {
            case DOUBLE -> n.doubleValue();
            case FLOAT -> n.floatValue();
            case LONG -> n.longValue();
            case INT -> n.intValue();
            case SHORT -> (short) n.intValue();
            case BYTE -> (byte) n.intValue();
            case CHAR -> (char) (fp ? n.intValue() : (int) n.longValue());
            default -> v;
        };
    }

    //a op b in Java, both already promoted to the same type
    static Object calc(String op, Object a, Object b) {

        if (a instanceof Double x && b instanceof Double y) {
            return switch (op) {
                case "+" -> x + y;
                case "-" -> x - y;
                case "*" -> x * y;
                case "/" -> x / y;
                case "%" -> x % y;
                default -> null;
            };
        }
        if (a instanceof Float x && b instanceof Float y) {
            return switch (op) {
                case "+" -> x + y;
                case "-" -> x - y;
                case "*" -> x * y;
                case "/" -> x / y;
                case "%" -> x % y;
                default -> null;
            };
        }
        if (a instanceof Integer x && b instanceof Integer y) {
            if (y == 0 && (op.equals("/") || op.equals("%"))) return null;
            return switch (op) {
                case "+" -> x + y;
                case "-" -> x - y;
                case "*" -> x * y;
                case "/" -> x / y;
                case "%" -> x % y;
                case "&" -> x & y;
                case "|" -> x | y;
                case "^" -> x ^ y;
                default -> null;
            };
        }
        if (a instanceof Long x && b instanceof Long y) {
            if (y == 0 && (op.equals("/") || op.equals("%"))) return null;
            return switch (op) {
                case "+" -> x + y;
                case "-" -> x - y;
                case "*" -> x * y;
                case "/" -> x / y;
                case "%" -> x % y;
                case "&" -> x & y;
                case "|" -> x | y;
                case "^" -> x ^ y;
                default -> null;
            };
        }
        return null;
    }

    static Q goCalc(String op, Q a, Q b, boolean fp) {

        switch (op) {
            case "+": return a.add(b);
            case "-": return a.sub(b);
            case "*": return a.mul(b);
            case "/":
                if (b.n().signum() == 0) return null;
                return fp ? a.div(b) : new Q(a.n().divide(b.n()), BigInteger.ONE);
            case "%": return fp || b.n().signum() == 0 ? null : new Q(a.n().remainder(b.n()), BigInteger.ONE);
            case "&": return fp ? null : new Q(a.n().and(b.n()), BigInteger.ONE);
            case "|": return fp ? null : new Q(a.n().or(b.n()), BigInteger.ONE);
            case "^": return fp ? null : new Q(a.n().xor(b.n()), BigInteger.ONE);
            default: return null;
        }
    }

    //the value itself as a literal
    static Ex literal(Object v, TypeMirror t) {

        Ex e;
        if (v instanceof Double x) {
            if (Double.isNaN(x)) return new Ex("jrt.Double_NaN", PRIMARY, t, "float64");
            if (Double.isInfinite(x)) return new Ex(x > 0 ? "jrt.Double_POSITIVE_INFINITY" : "jrt.Double_NEGATIVE_INFINITY", PRIMARY, t, "float64");
            if (x == 0 && 1 / x < 0) return new Ex("math.Copysign(0, -1)", PRIMARY, t, "float64");
            String s = Double.toString(x).replace("E", "e");
            e = new Ex(s, x < 0 ? UNARY : PRIMARY, t, "untyped float");
            e.exact = Q.of(new BigDecimal(s));
        }
        else if (v instanceof Float x) {
            if (Float.isNaN(x) || Float.isInfinite(x) || x == 0 && 1 / x < 0) return new Ex("float32(" + literal((double) x, t).s + ")", PRIMARY, t, "float32");
            e = new Ex("float32(" + Float.toString(x).replace("E", "e") + ")", PRIMARY, t, "float32");
            e.exact = exactOf(x);
            e.typed = true;
        }
        else if (v instanceof Character x) {
            e = new Ex(quote(x), PRIMARY, t, "untyped rune");
            e.exact = Q.of(x);
        }
        else if (v instanceof Boolean x) {
            e = new Ex(x.toString(), PRIMARY, t, "bool");
        }
        else if (v instanceof String x) {
            e = new Ex(quote(x), PRIMARY, t, "string").nn();
        }
        else {
            long x = ((Number) v).longValue();
            e = new Ex(Long.toString(x), x < 0 ? UNARY : PRIMARY, t, "untyped int");
            e.exact = Q.of(x);
        }
        e.value = v;
        return e;
    }

    static String quote(char c) {
        if (c == '\'') return "'\\''";
        if (c == '"') return "'\"'";
        if (Character.isSurrogate(c)) return Integer.toString(c);
        return "'" + escape(c) + "'";
    }

    static String quote(String s) {

        StringBuilder b = new StringBuilder("\"");
        for (int i = 0; i < s.length(); i++) b.append(s.charAt(i) == '\'' ? "'" : escape(s.charAt(i)));
        return b.append('"').toString();
    }

    private static String escape(char c) {
        return switch (c) {
            case '\n' -> "\\n";
            case '\t' -> "\\t";
            case '\r' -> "\\r";
            case '\b' -> "\\b";
            case '\f' -> "\\f";
            case '\\' -> "\\\\";
            case '"' -> "\\\"";
            default -> c < 0x20 || c == 0x7f || c >= 0x80 && c < 0xa0 || c == 0xfeff || c == 0x2028 || c == 0x2029 ? String.format("\\u%04x", (int) c) : String.valueOf(c);
        };
    }
}
