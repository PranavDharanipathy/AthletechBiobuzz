package org.firstinspires.ftc.teamcode.Utility.ShotLink;

import java.util.HashMap;
import java.util.HashSet;
import java.util.Map;
import java.util.Set;

//one flat object, plain ASCII: numbers, texts, null and lists of numbers. Anything else is refused
public final class FlatJson {

    private static final int MAX_LIST = 64;

    private final Map<String, Double> numbers = new HashMap<>();
    private final Map<String, String> texts = new HashMap<>();
    private final Map<String, double[]> lists = new HashMap<>();
    private final Set<String> nothing = new HashSet<>();
    private final byte[] b;
    private final int end;
    private int at;

    private FlatJson(byte[] b, int from, int end) {

        this.b = b;
        this.at = from;
        this.end = end;
    }

    //null if it isn't one
    public static FlatJson parse(byte[] b, int from, int length) {

        FlatJson j = new FlatJson(b, from, from + length);
        return j.object() ? j : null;
    }

    public double number(String key) {
        return numbers.containsKey(key) ? numbers.get(key) : Double.NaN;
    }

    public String text(String key) {
        return texts.containsKey(key) ? texts.get(key) : "";
    }

    public boolean hasText(String key) {
        return texts.containsKey(key);
    }

    //null if it has none
    public double[] list(String key) {
        return lists.containsKey(key) ? lists.get(key) : null;
    }

    //-1 unless it's a whole number from 0 to 2^53
    public long whole(String key) {

        double v = number(key);
        return v >= 0 && v <= 9007199254740992.0 && v - Math.floor(v) <= 0 ? (long) v : -1;
    }

    private boolean has(String key) {
        return numbers.containsKey(key) || texts.containsKey(key) || lists.containsKey(key) || nothing.contains(key);
    }

    private int peek() {

        while (at < end && (b[at] == ' ' || b[at] == '\n' || b[at] == '\r' || b[at] == '\t')) at++;
        return at < end ? b[at] : -1;
    }

    private boolean take(int c) {

        if (peek() != c) return false;
        at++;
        return true;
    }

    private boolean object() {

        if (!take('{')) return false;
        if (take('}')) return peek() == -1;
        while (true) {
            String key = string();
            if (key == null || has(key) || !take(':') || !value(key)) return false;
            if (take(',')) continue;
            return take('}') && peek() == -1;
        }
    }

    private boolean value(String key) {

        int c = peek();
        if (c == '"') {
            String s = string();
            if (s == null) return false;
            texts.put(key, s);
            return true;
        }
        if (c == '[') return numerals(key);
        if (word("null")) nothing.add(key);
        else {
            double v = numeral();
            if (Double.isNaN(v)) return false;
            numbers.put(key, v);
        }
        return true;
    }

    private boolean numerals(String key) {

        double[] v = new double[MAX_LIST];
        int n = 0;
        at++;
        if (!take(']')) {
            while (true) {
                double x = numeral();
                if (Double.isNaN(x) || n == v.length) return false;
                v[n++] = x;
                if (take(',')) continue;
                if (take(']')) break;
                return false;
            }
        }
        double[] exact = new double[n];
        System.arraycopy(v, 0, exact, 0, n);
        lists.put(key, exact);
        return true;
    }

    private boolean word(String w) {

        if (end - at < w.length()) return false;
        for (int k = 0; k < w.length(); k++) if (b[at + k] != w.charAt(k)) return false;
        at += w.length();
        return true;
    }

    private String string() {

        if (!take('"')) return null;
        StringBuilder s = new StringBuilder();
        while (at < end) {
            int c = b[at++];
            if (c == '"') return s.toString();
            if (c == '\\') {
                if (at >= end) return null;
                c = b[at++];
                if (c == 'n' || c == 't' || c == 'r' || c == 'b' || c == 'f') c = ' ';
                else if (c == 'u' && hex4()) c = '?';
                else if (c != '"' && c != '\\' && c != '/') return null;
            }
            if (c < ' ' || c > '~') return null;
            s.append((char) c);
        }
        return null;
    }

    private boolean hex4() {

        if (end - at < 4) return false;
        for (int k = 0; k < 4; k++) if ("0123456789abcdefABCDEF".indexOf((char) b[at + k]) < 0) return false;
        at += 4;
        return true;
    }

    //NaN if it isn't one. parseDouble alone takes "NaN", "1d" and hex too
    private double numeral() {

        peek();
        int from = at;
        boolean digit = false;
        StringBuilder s = new StringBuilder();
        while (at < end && at - from < 32) {
            int c = b[at];
            boolean isDigit = c >= '0' && c <= '9';
            if (!isDigit && c != '-' && c != '+' && c != '.' && c != 'e' && c != 'E') break;
            if (isDigit) digit = true;
            s.append((char) c);
            at++;
        }
        if (!digit) return Double.NaN;
        try {
            double v = Double.parseDouble(s.toString());
            return Double.isInfinite(v) ? Double.NaN : v;
        }
        catch (NumberFormatException e) {
            return Double.NaN;
        }
    }

    public static StringBuilder quote(StringBuilder to, String s) {

        to.append('"');
        for (int k = 0; k < s.length(); k++) {
            char c = s.charAt(k);
            if (c == '"' || c == '\\') to.append('\\');
            if (c < ' ' || c > '~') to.append('?');
            else to.append(c);
        }
        return to.append('"');
    }
}
