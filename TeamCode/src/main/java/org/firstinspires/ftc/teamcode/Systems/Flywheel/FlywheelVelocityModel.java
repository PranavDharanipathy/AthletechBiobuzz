package org.firstinspires.ftc.teamcode.Systems.Flywheel;

import java.util.List;

public class FlywheelVelocityModel {

    public static final int MAX_DEGREE = 6;
    //over 20 points the table itself is the curve: PCHIP (Fritsch-Butland, as SciPy's) through every point, flat outside
    public static final int CURVE_POINTS = 21;
    private static final int SEGMENT_SAMPLES = 100;
    //2% of wheel speed ~ half the CELL's slow side (4-5% of launch speed at exit gain 0.8)
    private static final double DIP_TOLERANCE = 0.02;

    private double[] xs = new double[0], ys = new double[0];
    private int requested = -1, degree;
    private final double[] coeffs = new double[MAX_DEGREE + 1];
    private double mean, scale = 1, minX, maxX, rms = Double.NaN;
    private boolean valid, curve;
    private double[] slopes = new double[0];
    public int fits;

    public double velocity(List<Double> distances, List<Double> velocities, int degree, double extrapolate, double distance) {

        if (changed(distances, velocities, degree)) fit(distances, velocities, degree);
        if (!valid || distance != distance) return Double.NaN;
        return evaluate(Math.max(minX - extrapolate, Math.min(maxX + extrapolate, distance)));
    }

    public double evaluate(double x) {

        if (curve) return along(x);
        double u = (x - mean) / scale, y = 0;
        for (int k = degree; k >= 0; k--) y = y * u + coeffs[k];
        return y;
    }

    private boolean changed(List<Double> distances, List<Double> velocities, int degree) {

        int n = Math.min(distances.size(), velocities.size());
        if (degree != requested || n != xs.length) return true;
        for (int i = 0; i < n; i++) {
            //bit compare so NaN doesn't look changed
            if (Double.doubleToLongBits(distances.get(i)) != Double.doubleToLongBits(xs[i]) || Double.doubleToLongBits(velocities.get(i)) != Double.doubleToLongBits(ys[i])) return true;
        }
        return false;
    }

    public void fit(List<Double> distances, List<Double> velocities, int degree) {

        int n = Math.min(distances.size(), velocities.size());
        xs = new double[n];
        ys = new double[n];
        requested = degree;
        fits++;
        int used = 0;
        double sum = 0;
        minX = Double.POSITIVE_INFINITY;
        maxX = Double.NEGATIVE_INFINITY;
        for (int i = 0; i < n; i++) {
            xs[i] = distances.get(i);
            ys[i] = velocities.get(i);
            if (!finite(xs[i]) || !finite(ys[i])) continue;
            used++;
            sum += xs[i];
            minX = Math.min(minX, xs[i]);
            maxX = Math.max(maxX, xs[i]);
        }
        valid = false;
        curve = used == n && n >= CURVE_POINTS && rises(xs);
        if (curve) {
            slopes = slopes(xs, ys);
            this.degree = 3;
            rms = 0;
            valid = true;
            return;
        }
        if (used == 0) return;
        this.degree = Math.max(0, Math.min(Math.min(degree, MAX_DEGREE), used - 1));
        mean = sum / used;
        scale = Math.max(1e-9, (maxX - minX) / 2);
        int m = this.degree + 1;
        double[][] a = new double[m][m + 1];
        for (int i = 0; i < n; i++) {
            if (!finite(xs[i]) || !finite(ys[i])) continue;
            double u = (xs[i] - mean) / scale;
            double[] p = new double[2 * m - 1];
            p[0] = 1;
            for (int k = 1; k < p.length; k++) p[k] = p[k - 1] * u;
            for (int r = 0; r < m; r++) {
                for (int c = 0; c < m; c++) a[r][c] += p[r + c];
                a[r][m] += p[r] * ys[i];
            }
        }
        if (!solve(a, m)) return;
        for (int k = 0; k < m; k++) coeffs[k] = a[k][m];
        double e2 = 0;
        for (int i = 0; i < n; i++) {
            if (!finite(xs[i]) || !finite(ys[i])) continue;
            double e = ys[i] - evaluate(xs[i]);
            e2 += e * e;
        }
        rms = Math.sqrt(e2 / used);
        valid = true;
    }

    private static boolean rises(double[] x) {

        for (int i = 1; i < x.length; i++) if (!(x[i] > x[i - 1])) return false;
        return true;
    }

    private static double[] slopes(double[] x, double[] y) {

        int n = x.length;
        double[] m = new double[n];
        for (int i = 1; i < n - 1; i++) {
            double h0 = x[i] - x[i - 1], h1 = x[i + 1] - x[i], d0 = (y[i] - y[i - 1]) / h0, d1 = (y[i + 1] - y[i]) / h1;
            double w1 = 2 * h1 + h0, w2 = h1 + 2 * h0;
            m[i] = d0 * d1 > 0 ? (w1 + w2) / (w1 / d0 + w2 / d1) : 0;
        }
        m[0] = endSlope(x[1] - x[0], x[2] - x[1], (y[1] - y[0]) / (x[1] - x[0]), (y[2] - y[1]) / (x[2] - x[1]));
        m[n - 1] = endSlope(x[n - 1] - x[n - 2], x[n - 2] - x[n - 3], (y[n - 1] - y[n - 2]) / (x[n - 1] - x[n - 2]), (y[n - 2] - y[n - 3]) / (x[n - 2] - x[n - 3]));
        return m;
    }

    private static double endSlope(double h0, double h1, double d0, double d1) {

        double m = ((2 * h0 + h1) * d0 - h0 * d1) / (h0 + h1);
        if (Math.signum(m) * Math.signum(d0) <= 0) return 0;
        return Math.signum(d0) * Math.signum(d1) <= 0 && Math.abs(m) > 3 * Math.abs(d0) ? 3 * d0 : m;
    }

    private double along(double x) {

        int lo = 0, hi = xs.length - 1;
        if (!(x > xs[lo])) return x != x ? x : ys[lo];
        if (x >= xs[hi]) return ys[hi];
        while (hi - lo > 1) {
            int mid = (lo + hi) / 2;
            if (xs[mid] <= x) lo = mid;
            else hi = mid;
        }
        double h = xs[hi] - xs[lo], s = x - xs[lo], d = (ys[hi] - ys[lo]) / h, t = (slopes[lo] + slopes[hi] - 2 * d) / h;
        return ys[lo] + s * (slopes[lo] + s * ((d - slopes[lo]) / h - t + s * (t / h)));
    }

    private static boolean solve(double[][] a, int m) {

        for (int col = 0; col < m; col++) {
            int pivot = col;
            for (int r = col + 1; r < m; r++) {
                if (Math.abs(a[r][col]) > Math.abs(a[pivot][col])) pivot = r;
            }
            if (Math.abs(a[pivot][col]) < 1e-12) return false;
            double[] t = a[col];
            a[col] = a[pivot];
            a[pivot] = t;
            for (int r = 0; r < m; r++) {
                if (r == col) continue;
                double f = a[r][col] / a[col][col];
                for (int c = col; c <= m; c++) a[r][c] -= f * a[col][c];
            }
        }
        for (int r = 0; r < m; r++) a[r][m] /= a[r][r];
        return true;
    }

    private static boolean finite(double v) {
        return !Double.isNaN(v) && !Double.isInfinite(v);
    }

    public double distanceFor(double velocity, double extrapolate) {

        if (!valid || velocity != velocity) return Double.NaN;
        if (curve) extrapolate = 0;
        double lo = minX - extrapolate, hi = maxX + extrapolate, flo = evaluate(lo), fhi = evaluate(hi);
        boolean up = fhi >= flo;
        double low = Math.min(flo, fhi), high = Math.max(flo, fhi);
        if (velocity < low - 1 || velocity > high + 1) return Double.NaN;
        for (int k = 0; k < 50; k++) {
            double mid = 0.5 * (lo + hi);
            if ((evaluate(mid) < velocity) == up) lo = mid;
            else hi = mid;
        }
        return 0.5 * (lo + hi);
    }

    //the table dips (~42 in): a speed can be two distances, take the one on the same side as near
    public double distanceFor(double velocity, double extrapolate, double near) {

        if (!valid || velocity != velocity) return Double.NaN;
        if (near != near) return distanceFor(velocity, extrapolate);
        if (curve) extrapolate = 0;
        double lo = minX - extrapolate, hi = maxX + extrapolate;
        near = Math.max(lo, Math.min(hi, near));
        double a = lo, b = hi, step = (hi - lo) / SEGMENT_SAMPLES;
        boolean nearUp = evaluate(Math.min(hi, near + 1e-3)) >= evaluate(Math.max(lo, near - 1e-3));
        for (double x = near; x > lo; x -= step) {
            double x0 = Math.max(lo, x - step);
            if ((evaluate(x) >= evaluate(x0)) != nearUp) {
                a = x;
                break;
            }
        }
        for (double x = near; x < hi; x += step) {
            double x1 = Math.min(hi, x + step);
            if ((evaluate(x1) >= evaluate(x)) != nearUp) {
                b = x;
                break;
            }
        }
        double fa = evaluate(a), fb = evaluate(b), low = Math.min(fa, fb), high = Math.max(fa, fb);
        //a turning point inside: a ball a bit under the dip still lands about there
        boolean lowInside = (fa < fb ? a > lo : b < hi), highInside = (fa > fb ? a > lo : b < hi);
        double below = lowInside ? DIP_TOLERANCE * low : 1, above = highInside ? DIP_TOLERANCE * high : 1;
        if (velocity < low - below || velocity > high + above) return Double.NaN;
        velocity = Math.max(low, Math.min(high, velocity));
        boolean up = fb >= fa;
        for (int k = 0; k < 50; k++) {
            double mid = 0.5 * (a + b);
            if ((evaluate(mid) < velocity) == up) a = mid;
            else b = mid;
        }
        return 0.5 * (a + b);
    }

    public boolean isValid() {
        return valid;
    }

    public int degree() {
        return degree;
    }

    public double rms() {
        return rms;
    }

    public double minDistance() {
        return minX;
    }

    public double maxDistance() {
        return maxX;
    }

    public String describe() {

        if (!valid) return "no fit (need distance/velocity points)";
        if (curve) return String.format(java.util.Locale.US, "curve through all %d points, %.1f-%.1f in", xs.length, minX, maxX);
        StringBuilder sb = new StringBuilder();
        for (int k = 0; k <= degree; k++) {
            if (k > 0) sb.append(coeffs[k] < 0 ? " - " : " + ");
            sb.append(String.format(java.util.Locale.US, "%.1f", k > 0 ? Math.abs(coeffs[k]) : coeffs[k]));
            if (k == 1) sb.append(" u");
            if (k > 1) sb.append(" u^").append(k);
        }
        return sb.append(String.format(java.util.Locale.US, ", u = (d - %.1f) / %.1f, rms %.1f", mean, scale, rms)).toString();
    }
}
