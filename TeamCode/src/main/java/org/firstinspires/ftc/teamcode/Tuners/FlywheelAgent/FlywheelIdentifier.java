package org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent;

import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelModel;
import org.firstinspires.ftc.teamcode.Utility.MathUtil;

import java.util.Locale;

//fits FlywheelModel to a spin from rest: free-runs the model and matches it to the encoder counts (Levenberg-Marquardt), a few
//simulations a loop
public final class FlywheelIdentifier {

    private static final int RAW = 4000, MAX = 600, Q = 7;
    private static final int LEAST_SAMPLES = 100, LEAST_WINDOWS = 30, ITERATIONS = 15, TRIES = 6;
    private static final double SPAN = 0.1, COMMAND_DELAY = 0.005, STEP_SECONDS = 0.0125, SIGMA = 12, HUBER = 4;
    private static final double MAX_RMS = 20, STEADY_RMS = 12, AGREE = 0.08, AGREE_VOLTS = 0.3, LEAST_PEAK = 1200, LEAST_RISE = 50, SPINNING = 150, JUMP = 150;

    //q = ln accel/V, ln kv, ks, f0, f1, f2, softness
    private static final double[] LOW = {Math.log(20), Math.log(0.0008), -0.3, 0, 0, 0, 0.4};
    private static final double[] HIGH = {Math.log(500), Math.log(0.009), 3, 6, 8, 6, 1.8};
    private static final double[] PRIOR = {0, 0, 0.6, 0.5, 0.2, 0.2, 1};
    private static final double[] PRIOR_SD = {0, 0, 0.4, 1.2, 1, 0.5, 0.2};
    private static final double[] DELTA = {0.01, 0.01, 0.02, 0.02, 0.02, 0.02, 0.03};

    private static final int IDLE = 0, BASE = 1, JACOBIAN = 2, TRIAL = 3, DONE = 4;

    private final double[] rawT = new double[RAW], rawP = new double[RAW], rawV = new double[RAW], rawY = new double[RAW];
    private int rawN;

    private final double[] t = new double[MAX], p = new double[MAX], v = new double[MAX], y = new double[MAX];
    private final int[] edge = new int[MAX];
    private final boolean[] use = new boolean[MAX];
    private int n, windows;
    //friction wanders +-0.25 V within seconds, ~50 ticks/s of speed: every RESTART the simulated wheel starts again from the counted
    //speed, so the fit isn't bent to follow it. NaN = no restart at that sample
    private static final double RESTART = 1.5, SLOPE_HALF = 0.12, SLOWEST_RESTART = 150;
    private final double[] seed = new double[MAX];

    private final double[] r = new double[MAX], rTrial = new double[MAX];
    private final double[][] jac = new double[Q][MAX];
    private final double[] q = new double[Q], z = new double[Q], g = new double[Q], d = new double[Q], first = new double[Q];
    private final double[][] m = new double[Q][Q], k = new double[Q][Q + 1];
    private final FlywheelModel sim = new FlywheelModel(), start = new FlywheelModel(), result = new FlywheelModel();

    private int phase = IDLE, pass, iteration, column, tries;
    private double cost, lambda, firstCost, firstRms;
    private boolean retried, good, restarting;
    //a wheel that catches (worn belts): a catch throws the speed off until the next restart, so stretches are short, far-off ones count
    //little, and quality is judged by the typical stretch instead of the mean
    public boolean rough;
    private static final double ROUGH_RESTART = 0.5, ROUGH_HUBER = 1.5, ROUGH_RMS = 30, ROUGH_AGREE = 0.15, ROUGH_AGREE_VOLTS = 0.6, ROUGH_PEAK = 800, KV_SD = 0.3;
    private final double[] sorted = new double[MAX];

    public String status = "no data";
    public double rms = Double.NaN;

    public void clear() {

        rawN = 0;
        n = 0;
        phase = IDLE;
        good = false;
        rms = Double.NaN;
        status = "no data";
    }

    public int size() {
        return rawN;
    }

    //battery volts, count in wheel ticks
    public void add(double time, double power, double volts, double wheelCount) {

        if (rawN >= RAW || !MathUtil.isFinite(time) || !MathUtil.isFinite(power) || !MathUtil.isFinite(volts) || !MathUtil.isFinite(wheelCount)) return;
        if (rawN > 0 && time <= rawT[rawN - 1]) return;
        rawT[rawN] = time;
        rawP[rawN] = power;
        rawV[rawN] = volts;
        rawY[rawN] = wheelCount;
        rawN++;
    }

    public void begin(FlywheelModel from) {

        start.set(from);
        result.set(from);
        good = false;
        retried = false;
        restarting = rough;
        rms = Double.NaN;
        phase = DONE;
        if (rawN < LEAST_SAMPLES) {
            status = "not enough data: " + rawN + " samples (need " + LEAST_SAMPLES + "), run the whole spin again";
            return;
        }
        decimate();
        makeWindows();
        makeSeeds();
        if (!dataUsable()) return;
        setQ(start.accelPerVolt, start.kv, start.ks, start.f0, start.f1, start.f2, start.softness);
        pass = 0;
        startPass();
        status = "fitting";
    }

    //true once finished
    public boolean step(int simulations) {

        for (int i = 0; i < simulations && phase != DONE && phase != IDLE; i++) advance();
        return phase == DONE;
    }

    public boolean ok() {
        return phase == DONE && good;
    }

    //the start model unless ok()
    public FlywheelModel model() {
        return result;
    }

    //free run from the first sample, ticks/s rms over the 0.1 s stretches inside the times
    public double rmsOver(FlywheelModel model, double fromTime, double toTime) {
        return rmsOver(model, fromTime, toTime, 0);
    }

    //the constant extra friction, in volts, that explains those times best (the load the observer would carry)
    public double loadOver(FlywheelModel model, double fromTime, double toTime) {

        double best = 0;
        for (double step = 0.4; step > 0.02; step /= 2) {
            double low = rmsOver(model, fromTime, toTime, best - step), middle = rmsOver(model, fromTime, toTime, best), high = rmsOver(model, fromTime, toTime, best + step);
            double bend = low - 2 * middle + high;
            double move = bend > 1e-9 ? 0.5 * (low - high) / bend * step : low < high ? -step : step;
            if (!MathUtil.isFinite(move)) return Double.NaN;
            best += Math.max(-2 * step, Math.min(2 * step, move));
        }
        return best;
    }

    public double rmsOver(FlywheelModel model, double fromTime, double toTime, double load) {

        double w = 0, x = 0, markX = 0, sum = 0;
        int mark = 0, count = 0;
        for (int i = 0; i + 1 < rawN && rawT[i + 1] <= toTime; i++) {
            double dt = rawT[i + 1] - rawT[i];
            double held = Math.min(COMMAND_DELAY, dt), extra = rawT[i] >= fromTime ? load : 0;
            for (int part = 0; part < 2; part++) {
                double length = part == 0 ? held : dt - held;
                double power = part == 0 ? (i > 0 ? rawP[i - 1] : 0) : rawP[i];
                if (!(length > 0)) continue;
                int steps = (int) (length / STEP_SECONDS) + 1;
                double h = length / steps;
                for (int s = 0; s < steps; s++) {
                    double a = model.acceleration(w, power, rawV[i], extra);
                    double b = model.acceleration(Math.max(0, w + 0.5 * h * a), power, rawV[i], extra);
                    double next = Math.max(0, w + h * b);
                    x += 0.5 * (w + next) * h;
                    w = next;
                }
            }
            double span = rawT[i + 1] - rawT[mark];
            if (span >= SPAN) {
                if (rawT[mark] >= fromTime) {
                    double e = (x - markX - (rawY[i + 1] - rawY[mark])) / span;
                    sum += e * e;
                    count++;
                }
                mark = i + 1;
                markX = x;
            }
        }
        return count > 0 ? Math.sqrt(sum / count) : Double.NaN;
    }

    //keeps every power change, thins the rest
    private void decimate() {

        for (int stride = 1; ; stride++) {
            n = 0;
            int last = 0;
            boolean full = false;
            for (int i = 0; i < rawN; i++) {
                boolean keep = i == 0 || i == rawN - 1 || i - last >= stride || Math.abs(rawP[i] - rawP[last]) > 0.02 * stride;
                if (!keep) continue;
                if (n >= MAX) {
                    full = true;
                    break;
                }
                t[n] = rawT[i];
                p[n] = rawP[i];
                v[n] = rawV[i];
                y[n] = rawY[i];
                n++;
                last = i;
            }
            if (!full) return;
        }
    }

    private void makeWindows() {

        windows = 0;
        edge[0] = 0;
        for (int i = 1; i < n; i++) {
            if (t[i] - t[edge[windows]] >= SPAN) {
                windows++;
                edge[windows] = i;
            }
        }
        for (int j = 0; j < windows; j++) use[j] = true;
    }

    private void makeSeeds() {

        double last = t[0], changed = t[0];
        for (int i = 0; i < n; i++) {
            seed[i] = Double.NaN;
            if (i > 0 && Math.abs(p[i] - p[i - 1]) > 0.1) changed = t[i];
            if (t[i] - last < (rough ? ROUGH_RESTART : RESTART) || t[i] - changed <= SLOPE_HALF) continue;
            boolean steady = true;
            for (int j = i + 1; j < n && t[j] - t[i] <= SLOPE_HALF; j++) steady &= Math.abs(p[j] - p[j - 1]) <= 0.1;
            double speed = steady ? countedSpeed(t[i]) : 0;
            if (!(speed > SLOWEST_RESTART)) continue;
            seed[i] = speed;
            last = t[i];
        }
    }

    //slope of a line through the counts around that time
    private double countedSpeed(double time) {

        double s = 0, st = 0, sy = 0, stt = 0, sty = 0, zero = 0;
        for (int i = 0; i < rawN; i++) {
            double x = rawT[i] - time;
            if (x < -SLOPE_HALF) continue;
            if (x > SLOPE_HALF) break;
            if (s == 0) zero = rawY[i]; //exact ok: a counter
            double c = rawY[i] - zero;
            s++;
            st += x;
            sy += c;
            stt += x * x;
            sty += x * c;
        }
        double bottom = s * stt - st * st;
        return s >= 4 && bottom > 1e-9 ? (s * sty - st * sy) / bottom : Double.NaN;
    }

    //what the controller needs of a model: each second foreseen from the counted speed at its start, with the drag the second before
    //showed (the observer carries that). ticks/s rms; foreseenLoad = the furthest that drag got from the model's
    public double foreseenLoad;

    public double foresee(FlywheelModel model, double fromTime, double toTime) {

        double sum = 0, load = Double.NaN, end = Math.min(toTime, rawT[rawN - 1]);
        int count = 0, size = 0;
        foreseenLoad = 0;
        for (double from = Math.max(fromTime, rawT[0]); from + SECOND <= end + 1e-9; from += SECOND) {
            double speed = countedSpeed(from);
            if (!(speed > SLOWEST_RESTART)) {
                load = Double.NaN;
                continue;
            }
            if (load == load) { //exact ok: NaN test
                double e = second(model, from, speed, load);
                sum += e * e;
                count++;
                if (size < MAX) sorted[size++] = e;
            }
            double best = load == load ? load : 0; //exact ok: NaN test
            for (double step = 0.4; step > 0.02; step /= 2) {
                double low = second(model, from, speed, best - step), middle = second(model, from, speed, best), high = second(model, from, speed, best + step);
                double bend = low * low - 2 * middle * middle + high * high;
                double move = bend > 1e-9 ? 0.5 * (low * low - high * high) / bend * step : low < high ? -step : step;
                best += Math.max(-2 * step, Math.min(2 * step, move));
            }
            load = best;
            if (Math.abs(load) > Math.abs(foreseenLoad)) foreseenLoad = load;
        }
        //the middle second, when catches make some of them hopeless
        if (rough && count > 0) {
            java.util.Arrays.sort(sorted, 0, size);
            return sorted[size / 2];
        }
        return count > 0 ? Math.sqrt(sum / count) : Double.NaN;
    }

    private static final double SECOND = 1;

    //one second of the model against the counts, ticks/s rms over 0.1 s stretches
    private double second(FlywheelModel model, double from, double speed, double load) {

        double w = speed, x = 0, markX = 0, sum = 0;
        int i = 0, count = 0;
        while (i < rawN - 1 && rawT[i] < from) i++;
        int mark = i;
        for (; i + 1 < rawN && rawT[i + 1] <= from + SECOND; i++) {
            double dt = rawT[i + 1] - rawT[i];
            double held = Math.min(COMMAND_DELAY, dt);
            for (int part = 0; part < 2; part++) {
                double length = part == 0 ? held : dt - held;
                double power = part == 0 ? (i > 0 ? rawP[i - 1] : 0) : rawP[i];
                if (!(length > 0)) continue;
                int steps = (int) (length / STEP_SECONDS) + 1;
                double h = length / steps;
                for (int s = 0; s < steps; s++) {
                    //drag, not lost volts: it has to slow a coasting wheel too
                    double a = model.acceleration(w, power, rawV[i], 0) - model.accelPerVolt * load;
                    double next = Math.max(0, w + h * a);
                    x += 0.5 * (w + next) * h;
                    w = next;
                }
            }
            if (rawT[i + 1] - rawT[mark] >= SPAN) {
                double e = (x - markX - (rawY[i + 1] - rawY[mark])) / (rawT[i + 1] - rawT[mark]);
                sum += e * e;
                count++;
                mark = i + 1;
                markX = x;
            }
        }
        return count > 0 ? Math.sqrt(sum / count) : 0;
    }

    private double windowSpeed(int j) {
        return (y[edge[j + 1]] - y[edge[j]]) / (t[edge[j + 1]] - t[edge[j]]);
    }

    private boolean dataUsable() {

        if (windows < LEAST_WINDOWS) {
            status = "not enough data: the spin was too short, run the whole spin again";
            return false;
        }
        int on = -1;
        for (int i = 0; i < rawN && on < 0; i++) if (rawP[i] > 0.05) on = i;
        if (on < 0) {
            status = "the motors never got power, so there is nothing to fit";
            return false;
        }
        int off = on;
        while (off < rawN - 1 && rawP[off] > 0.05) off++;
        double rise = rawY[off] - rawY[on];
        if (rise < -LEAST_RISE) {
            status = "encoder counts go DOWN under power: encoder or motor direction is reversed";
            return false;
        }
        if (rise < LEAST_RISE) {
            status = "encoder counts did not rise under power: check the encoder cable, the motor cables and the belt";
            return false;
        }
        if (windowSpeed(0) > SPINNING) {
            status = "the wheel was already spinning at the start: let it stop, then run again";
            return false;
        }
        double peak = 0;
        for (int j = 1; j + 1 < windows; j++) {
            //middle of three, so one count jump isn't a top speed
            double a = windowSpeed(j - 1), b = windowSpeed(j), c = windowSpeed(j + 1);
            peak = Math.max(peak, Math.max(Math.min(a, b), Math.min(Math.max(a, b), c)));
        }
        double needed = rough ? ROUGH_PEAK : LEAST_PEAK;
        if (peak < needed) {
            status = String.format(Locale.US, "top speed only %.0f ticks/s (need %.0f): charge the battery, check for rubbing", peak, needed);
            return false;
        }
        return true;
    }

    private void setQ(double accel, double kv, double ks, double f0, double f1, double f2, double softness) {

        q[0] = Math.log(accel);
        q[1] = Math.log(kv);
        q[2] = ks;
        q[3] = f0;
        q[4] = f1;
        q[5] = f2;
        q[6] = softness;
        for (int i = 0; i < Q; i++) {
            if (!MathUtil.isFinite(q[i])) q[i] = i < 2 ? (i == 0 ? Math.log(100) : Math.log(0.0021)) : PRIOR[i];
            q[i] = Math.max(LOW[i], Math.min(HIGH[i], q[i]));
        }
    }

    private void startPass() {

        phase = BASE;
        iteration = 0;
        lambda = 1e-2;
    }

    private void load(double[] from) {

        sim.accelPerVolt = Math.exp(from[0]);
        sim.kv = Math.exp(from[1]);
        sim.ks = from[2];
        sim.f0 = from[3];
        sim.f1 = from[4];
        sim.f2 = from[5];
        sim.softness = from[6];
    }

    //one simulation: model mean speed minus counted mean speed, per window
    private void residuals(double[] from, double[] out) {

        load(from);
        double w = 0, x = 0, markX = 0;
        int j = 0;
        for (int i = 0; i + 1 < n && j < windows; i++) {
            if (restarting && seed[i] == seed[i]) w = seed[i]; //exact ok: NaN test
            double dt = t[i + 1] - t[i];
            double held = Math.min(COMMAND_DELAY, dt);
            for (int part = 0; part < 2; part++) {
                double length = part == 0 ? held : dt - held;
                double power = part == 0 ? (i > 0 ? p[i - 1] : 0) : p[i];
                if (!(length > 0)) continue;
                int steps = (int) (length / STEP_SECONDS) + 1;
                double h = length / steps;
                for (int s = 0; s < steps; s++) {
                    double a = sim.acceleration(w, power, v[i], 0);
                    double b = sim.acceleration(Math.max(0, w + 0.5 * h * a), power, v[i], 0);
                    double next = Math.max(0, w + h * b);
                    x += 0.5 * (w + next) * h;
                    w = next;
                }
            }
            if (i + 1 == edge[j + 1]) {
                out[j] = (x - markX - (y[edge[j + 1]] - y[edge[j]])) / (t[edge[j + 1]] - t[edge[j]]);
                markX = x;
                j++;
            }
        }
    }

    private double cost(double[] at, double[] res) {

        double c = 0;
        for (int j = 0; j < windows; j++) {
            if (!use[j]) continue;
            double e = Math.abs(res[j]) / SIGMA;
            double huber = huber();
            c += e < huber ? 0.5 * e * e : huber * e - 0.5 * huber * huber;
        }
        if (rough) {
            double e = (at[1] - Math.log(start.kv)) / KV_SD;
            c += 0.5 * e * e;
        }
        for (int i = 2; i < Q; i++) {
            double e = (at[i] - PRIOR[i]) / PRIOR_SD[i];
            c += 0.5 * e * e;
        }
        return c;
    }

    private double huber() {
        return rough ? ROUGH_HUBER : HUBER;
    }

    //1.48 x the median size: the rms of the stretches without a catch
    private double typical(double[] sizes, int size) {

        java.util.Arrays.sort(sizes, 0, size);
        return size > 0 ? 1.48 * sizes[size / 2] : Double.NaN;
    }

    private double rmsOf(double[] res) {

        if (rough) {
            int size = 0;
            for (int j = 0; j < windows; j++) if (use[j]) sorted[size++] = Math.abs(res[j]);
            return typical(sorted, size);
        }

        double sum = 0;
        int count = 0;
        for (int j = 0; j < windows; j++) {
            if (!use[j]) continue;
            sum += res[j] * res[j];
            count++;
        }
        return Math.sqrt(sum / Math.max(1, count));
    }

    private void advance() {

        if (phase == BASE) {
            residuals(q, r);
            cost = cost(q, r);
            column = 0;
            phase = JACOBIAN;
        }
        else if (phase == JACOBIAN) {
            System.arraycopy(q, 0, z, 0, Q);
            double h = q[column] + DELTA[column] <= HIGH[column] ? DELTA[column] : -DELTA[column];
            z[column] += h;
            residuals(z, rTrial);
            for (int j = 0; j < windows; j++) jac[column][j] = (rTrial[j] - r[j]) / h;
            column++;
            if (column == Q) {
                normalEquations();
                tries = 0;
                if (propose()) phase = TRIAL;
                else finishPass();
            }
        }
        else if (phase == TRIAL) {
            residuals(z, rTrial);
            double trial = cost(z, rTrial);
            if (trial < cost) {
                double moved = 0;
                for (int i = 0; i < Q; i++) moved = Math.max(moved, Math.abs(z[i] - q[i]));
                boolean small = moved < 2e-3 || cost - trial < 1e-3 * cost;
                System.arraycopy(z, 0, q, 0, Q);
                System.arraycopy(rTrial, 0, r, 0, windows);
                cost = trial;
                lambda = Math.max(lambda / 5, 1e-5);
                iteration++;
                column = 0;
                if (small || iteration >= ITERATIONS) finishPass();
                else phase = JACOBIAN;
            }
            else {
                lambda *= 5;
                tries++;
                if (tries >= TRIES || !propose()) finishPass();
            }
        }
    }

    private void normalEquations() {

        for (int a = 0; a < Q; a++) {
            g[a] = 0;
            for (int b = 0; b < Q; b++) m[a][b] = 0;
        }
        for (int j = 0; j < windows; j++) {
            if (!use[j]) continue;
            double e = Math.abs(r[j]) / SIGMA;
            double weight = (e < huber() ? 1 : huber() / e) / (SIGMA * SIGMA);
            for (int a = 0; a < Q; a++) {
                g[a] += weight * jac[a][j] * r[j];
                for (int b = a; b < Q; b++) m[a][b] += weight * jac[a][j] * jac[b][j];
            }
        }
        for (int a = 2; a < Q; a++) {
            m[a][a] += 1 / (PRIOR_SD[a] * PRIOR_SD[a]);
            g[a] += (q[a] - PRIOR[a]) / (PRIOR_SD[a] * PRIOR_SD[a]);
        }
        if (rough) {
            //the motors' own kv is known, catches and drag are not
            m[1][1] += 1 / (KV_SD * KV_SD);
            g[1] += (q[1] - Math.log(start.kv)) / (KV_SD * KV_SD);
        }
        for (int a = 0; a < Q; a++) for (int b = 0; b < a; b++) m[a][b] = m[b][a];
    }

    //next point to try, into z
    private boolean propose() {

        while (!solve()) {
            lambda *= 10;
            tries++;
            if (tries >= TRIES) return false;
        }
        for (int i = 0; i < Q; i++) z[i] = Math.max(LOW[i], Math.min(HIGH[i], q[i] + Math.max(-0.7, Math.min(0.7, d[i]))));
        return true;
    }

    private boolean solve() {

        for (int a = 0; a < Q; a++) {
            for (int b = 0; b < Q; b++) k[a][b] = m[a][b] + (a == b ? lambda * m[a][a] : 0);
            k[a][Q] = -g[a];
        }
        for (int c = 0; c < Q; c++) {
            int pivot = c;
            for (int row = c + 1; row < Q; row++) if (Math.abs(k[row][c]) > Math.abs(k[pivot][c])) pivot = row;
            if (!(Math.abs(k[pivot][c]) >= 1e-12)) return false;
            double[] swap = k[c];
            k[c] = k[pivot];
            k[pivot] = swap;
            for (int row = 0; row < Q; row++) {
                if (row == c) continue;
                double f = k[row][c] / k[c][c];
                for (int b = c; b <= Q; b++) k[row][b] -= f * k[c][b];
            }
        }
        for (int i = 0; i < Q; i++) d[i] = k[i][Q] / k[i][i];
        return true;
    }

    private void finishPass() {

        if (pass == 0) {
            System.arraycopy(q, 0, first, 0, Q);
            firstCost = cost;
            firstRms = rmsOf(r);
            //second start from twice the accel and half the kv
            setQ(2 * Math.exp(first[0]), 0.5 * Math.exp(first[1]), start.ks, start.f0, start.f1, start.f2, start.softness);
            pass = 1;
            startPass();
            return;
        }
        double secondRms = rmsOf(r);
        load(first);
        double firstHold = sim.holdVolts(FlywheelModel.REFERENCE_SPEED, 0);
        load(q);
        double accelGap = Math.abs(Math.exp(q[0] - first[0]) - 1), holdGap = Math.abs(sim.holdVolts(FlywheelModel.REFERENCE_SPEED, 0) - firstHold);
        if (firstCost <= cost) {
            System.arraycopy(first, 0, q, 0, Q);
            secondRms = firstRms;
        }
        judge(secondRms, accelGap, holdGap);
    }

    private void judge(double fitRms, double accelGap, double holdGap) {

        rms = fitRms;
        load(q);
        String failure = null;
        if (!(fitRms <= (rough ? ROUGH_RMS : MAX_RMS))) failure = String.format(Locale.US, "the model does not match the wheel (%.0f ticks/s rms, limit %.0f): check for slipping, rubbing or a loose encoder", fitRms, rough ? ROUGH_RMS : MAX_RMS);
        else if (onBound(0)) failure = String.format(Locale.US, "accel per volt hit its limit (%.0f): counts per turn or gearing is wrong", sim.accelPerVolt);
        else if (onBound(1)) failure = String.format(Locale.US, "kv hit its limit (%.5f): counts per turn or gearing is wrong", sim.kv);
        else if (!(accelGap <= (rough ? ROUGH_AGREE : AGREE) && holdGap <= (rough ? ROUGH_AGREE_VOLTS : AGREE_VOLTS))) failure = String.format(Locale.US, "two starts disagree (accel %.0f%%, holding 1500 by %.2f V): the spin did not pin the wheel down, run it again", 100 * accelGap, holdGap);
        else if (!sim.usable()) failure = "the fit gave an unusable model, run it again";

        //a wheel whose drag holds still fits in one run from the start, which pins it down best; this one wanders
        if (!restarting && (failure != null || fitRms > STEADY_RMS)) {
            restarting = true;
            setQ(start.accelPerVolt, start.kv, start.ks, start.f0, start.f1, start.f2, start.softness);
            pass = 0;
            startPass();
            status = "the drag wanders, fitting in short stretches";
            return;
        }
        if (failure != null && !retried && dropJumps()) {
            retried = true;
            setQ(start.accelPerVolt, start.kv, start.ks, start.f0, start.f1, start.f2, start.softness);
            pass = 0;
            startPass();
            status = "count jumps found, fitting again without them";
            return;
        }
        phase = DONE;
        good = failure == null;
        if (good) {
            result.set(sim);
            status = String.format(Locale.US, "fit ok: %.0f ticks/s rms, %s", fitRms, sim.describe());
        }
        else status = failure;
    }

    private boolean onBound(int i) {
        return q[i] <= LOW[i] + 1e-3 || q[i] >= HIGH[i] - 1e-3;
    }

    //stretches far from both neighbours can't be the wheel
    private boolean dropJumps() {

        boolean any = false;
        for (int j = 1; j + 1 < windows; j++) {
            if (Math.abs(windowSpeed(j) - 0.5 * (windowSpeed(j - 1) + windowSpeed(j + 1))) <= JUMP) continue;
            use[j - 1] = false;
            use[j] = false;
            use[j + 1] = false;
            any = true;
        }
        return any;
    }
}
