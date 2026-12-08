package org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent;

import org.firstinspires.ftc.teamcode.Utility.MathUtil;

import java.util.Locale;

public final class FlywheelIdentifier {

    private static final int N = 20000;
    private static final double SLOPE_SPAN = 0.05, MAX_LAG = 0.08, LAG_STEP = 0.005;

    private final double[] t = new double[N], u = new double[N], w = new double[N], a = new double[N];
    private int n;
    public String status = "no data";
    public double lag, rms = Double.NaN, coastSamples, poweredSamples;

    public void clear() {

        n = 0;
        status = "no data";
    }

    public int size() {
        return n;
    }

    public void add(double time, double volts, double rawSpeed, boolean ballPossible) {

        if (ballPossible || n >= N || !MathUtil.isFinite(time) || !MathUtil.isFinite(volts) || !MathUtil.isFinite(rawSpeed)) return;
        if (n > 0 && time <= t[n - 1]) return;
        t[n] = time;
        u[n] = volts;
        w[n] = rawSpeed;
        n++;
    }

    public boolean fit(FlywheelPlant out) {

        if (n < 200) {
            status = "only " + n + " samples";
            return false;
        }
        slopes();
        double bestRms = Double.POSITIVE_INFINITY;
        double[] best = null;
        double bestLag = 0;
        for (double l = 0; l <= MAX_LAG + 1e-9; l += LAG_STEP) {
            double[] c = regress(l);
            if (c != null && c[3] < bestRms) {
                bestRms = c[3];
                best = c;
                bestLag = l;
            }
        }
        if (best == null || !(best[0] > 0)) {
            status = "no usable powered spin (need steps at several powers)";
            return false;
        }
        double accel = best[0], kv = -best[1] / accel, ks = -best[2] / accel;
        if (!(kv > 0)) {
            status = String.format(Locale.US, "fit gave kv %.5f: not enough speed spread", kv);
            return false;
        }
        double coastSum = 0;
        int coastN = 0;
        for (int i = 0; i < n; i++) {
            if (Math.abs(volts(t[i] - bestLag)) < 0.05 && w[i] > 600 && MathUtil.isFinite(a[i])) {
                coastSum += a[i];
                coastN++;
            }
        }
        out.accelPerVolt = accel;
        out.kv = kv;
        out.ks = Math.max(0, ks);
        out.lag = bestLag;
        if (coastN > 20) out.coastVolts = Math.max(0.05, -coastSum / coastN / accel);
        out.fitRms = bestRms;
        out.samples = n;
        out.source = "identified";
        lag = bestLag;
        rms = bestRms;
        coastSamples = coastN;
        status = String.format(Locale.US, "fit %d samples, accel residual %.0f ticks/s^2 rms, %d coasting", (int) poweredSamples, bestRms, coastN);
        return true;
    }

    private void slopes() {

        int lo = 0, hi = 0;
        for (int i = 0; i < n; i++) {
            while (lo < i && t[i] - t[lo] > SLOPE_SPAN) lo++;
            while (hi < n - 1 && t[hi + 1] - t[i] <= SLOPE_SPAN) hi++;
            a[i] = hi > lo && t[hi] - t[lo] > 0.03 ? (w[hi] - w[lo]) / (t[hi] - t[lo]) : Double.NaN;
        }
    }

    private double volts(double time) {

        int lo = 0, hi = n - 1;
        if (time <= t[0]) return u[0];
        if (time >= t[hi]) return u[hi];
        while (hi - lo > 1) {
            int mid = (lo + hi) >>> 1;
            if (t[mid] <= time) lo = mid;
            else hi = mid;
        }
        return u[lo];
    }

    private double[] regress(double lagSeconds) {

        double[][] m = new double[3][4];
        int used = 0;
        for (int i = 0; i < n; i++) {
            double v = volts(t[i] - lagSeconds);
            if (v < 1 || !MathUtil.isFinite(a[i])) continue;
            double[] x = {v, w[i], 1};
            for (int r = 0; r < 3; r++) {
                for (int c = 0; c < 3; c++) m[r][c] += x[r] * x[c];
                m[r][3] += x[r] * a[i];
            }
            used++;
        }
        if (used < 100 || !solve(m)) return null;
        double c0 = m[0][3], c1 = m[1][3], c2 = m[2][3], sq = 0;
        for (int i = 0; i < n; i++) {
            double v = volts(t[i] - lagSeconds);
            if (v < 1 || !MathUtil.isFinite(a[i])) continue;
            double e = a[i] - (c0 * v + c1 * w[i] + c2);
            sq += e * e;
        }
        poweredSamples = used;
        return new double[] {c0, c1, c2, Math.sqrt(sq / used)};
    }

    private static boolean solve(double[][] m) {

        for (int col = 0; col < 3; col++) {
            int pivot = col;
            for (int r = col + 1; r < 3; r++) if (Math.abs(m[r][col]) > Math.abs(m[pivot][col])) pivot = r;
            if (Math.abs(m[pivot][col]) < 1e-12) return false;
            double[] tmp = m[col];
            m[col] = m[pivot];
            m[pivot] = tmp;
            for (int r = 0; r < 3; r++) {
                if (r == col) continue;
                double f = m[r][col] / m[col][col];
                for (int c = col; c < 4; c++) m[r][c] -= f * m[col][c];
            }
        }
        for (int r = 0; r < 3; r++) m[r][3] /= m[r][r];
        return true;
    }
}
