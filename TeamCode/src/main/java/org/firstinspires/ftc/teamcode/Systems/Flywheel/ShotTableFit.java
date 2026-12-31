package org.firstinspires.ftc.teamcode.Systems.Flywheel;

import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;

import java.util.Arrays;

//distance -> wheel ticks/s from counted balls: grid posterior over (launch angle, exit gain), same as tools/shot_table.py fit
public class ShotTableFit {

    private static final int ANGLES = ShotLaunchGrid.LAUNCH.length, DISTANCES = ShotLaunchGrid.LAUNCH[0].length, GAINS = 80;
    private static final double GAIN_MIN = 0.30, GAIN_STEP = 0.01, GAIN_PRIOR = 0.485, GAIN_PRIOR_SD = 0.05;
    private static final double SURFACE = 2 * Math.PI * (36 / 25.4) / 28; //in/s per wheel tick/s
    private static final double SIGMA = 0.02, MISCOUNT = 0.06, WIDE_SD = 0.035;
    //the best cell's mean log chance per ball: right counts give about -0.5, a ball it says can't happen -3.9
    private static final double UNEXPLAINED = -1.5;
    private static final int UNEXPLAINED_BALLS = 8;
    private static final double CACHE_STEP = 0.25, PAST_ENDS = 1.5;

    private final double cadAngle, cadAngleSd;
    private final double[][] logPrior = new double[ANGLES][GAINS];
    private final double[][] logPosterior = new double[ANGLES][GAINS];
    private int balls;
    private final double[] weight = new double[ANGLES * GAINS];
    private final double[] lo = new double[ANGLES * GAINS];
    private final double[] hi = new double[ANGLES * GAINS];
    private final double[] logGain = new double[GAINS];
    private final double[] speedCache;
    private final double[] sdCache;

    public ShotTableFit() {
        this(Double.NaN, Double.NaN);
    }

    //angle measured or from CAD, sd in degrees
    public ShotTableFit(double cadAngle, double cadAngleSd) {

        this.cadAngle = cadAngle;
        this.cadAngleSd = cadAngleSd;
        for (int j = 0; j < GAINS; j++) {
            logGain[j] = Math.log(GAIN_MIN) + j * GAIN_STEP;
        }
        int cached = (int) Math.round(((DISTANCES - 1) * ShotLaunchGrid.DISTANCE_STEP + 2 * PAST_ENDS) / CACHE_STEP) + 1;
        speedCache = new double[cached];
        sdCache = new double[cached];
        reset();
    }

    public void reset() {

        for (int a = 0; a < ANGLES; a++) {
            double angle = ShotLaunchGrid.ANGLE_MIN + a * ShotLaunchGrid.ANGLE_STEP;
            double anglePrior = Double.isNaN(cadAngle) ? 0 : -0.5 * square((angle - cadAngle) / cadAngleSd);
            for (int j = 0; j < GAINS; j++) {
                logPrior[a][j] = anglePrior - 0.5 * square((logGain[j] - Math.log(GAIN_PRIOR)) / (GAIN_PRIOR_SD / GAIN_PRIOR));
                logPosterior[a][j] = logPrior[a][j];
            }
        }
        balls = 0;
        place = new double[0][][];
        forget();
    }

    //out to 2.5 sd each way
    private static final double NODE_INCHES = 0.4, NODE_SDS = 2.5;
    private double[][] before;
    //[distance error][angle][gain], empty = the distances are right
    private double[][][] place = new double[0][][];
    private double[] nodeOff, nodeWeight;

    //relocalized: all bursts from here on share one unknown distance error, sd in inches (0 = none)
    public void newPosition(double sd) {

        int each = sd > 0 ? (int) Math.ceil(NODE_SDS * sd / NODE_INCHES) : 0;
        place = new double[each > 0 ? 2 * each + 1 : 0][ANGLES][GAINS];
        if (each == 0) return;
        before = new double[ANGLES][];
        for (int a = 0; a < ANGLES; a++) before[a] = logPosterior[a].clone();
        nodeOff = new double[place.length];
        nodeWeight = new double[place.length];
        double total = 0;
        for (int o = 0; o < place.length; o++) {
            nodeOff[o] = (o - each) * NODE_SDS * sd / each;
            nodeWeight[o] = Math.exp(-0.5 * square(nodeOff[o] / sd));
            total += nodeWeight[o];
        }
        for (int o = 0; o < place.length; o++) nodeWeight[o] /= total;
    }

    //distances a burst can be used from
    public static boolean covers(double distance) {

        double last = ShotLaunchGrid.DISTANCE_MIN + (DISTANCES - 1) * ShotLaunchGrid.DISTANCE_STEP;
        return distance >= ShotLaunchGrid.DISTANCE_MIN - PAST_ENDS && distance <= last + PAST_ENDS;
    }

    //one burst: wheelAtContact = measured wheel ticks/s as the balls left, not the target. false = not usable, nothing changed
    public boolean add(double distance, double wheelAtContact, int shortBalls, int in, int longBalls) {

        if (!covers(distance)) return false;
        if (!(wheelAtContact > 0 && wheelAtContact < 1e5)) return false;
        if (shortBalls < 0 || in < 0 || longBalls < 0 || shortBalls + in + longBalls == 0) return false;

        double logWheel = Math.log(wheelAtContact);
        int nodes = place.length;
        for (int a = 0; a < ANGLES; a++) {
            for (int o = 0; o < Math.max(1, nodes); o++) {
                double from = nodes == 0 ? distance : distance + nodeOff[o];
                double low = logEdge(a, from, 1);
                double high = logEdge(a, from, 2);
                for (int j = 0; j < GAINS; j++) {
                    //no window at this angle = it can't have gone in
                    double x = Double.isNaN(low) ? 0 : cdf((logWheel - (low - logGain[j])) / SIGMA);
                    double y = Double.isNaN(high) ? 0 : cdf((logWheel - (high - logGain[j])) / SIGMA);
                    //slow on the hub: only the logs that count
                    double l = 0;
                    if (shortBalls > 0) l += shortBalls * Math.log(chance(1 - x));
                    if (in > 0) l += in * Math.log(chance(x - y));
                    if (longBalls > 0) l += longBalls * Math.log(chance(y));
                    if (nodes == 0) logPosterior[a][j] += l;
                    else place[o][a][j] += l;
                }
            }
            if (nodes == 0) continue;
            for (int j = 0; j < GAINS; j++) {
                double most = -Double.MAX_VALUE, sum = 0;
                for (int o = 0; o < nodes; o++) most = Math.max(most, place[o][a][j]);
                for (int o = 0; o < nodes; o++) sum += nodeWeight[o] * Math.exp(place[o][a][j] - most);
                logPosterior[a][j] = before[a][j] + most + Math.log(sum);
            }
        }
        balls += shortBalls + in + longBalls;
        forget();
        return true;
    }

    //speed for the next burst there
    public double next(double distance) {
        return velocity(distance);
    }

    //wheel ticks/s: middle of the window while unsure, then the speed most likely to go in. NaN if no shot exists
    public double velocity(double distance) {

        int k = slot(distance);
        if (Double.isNaN(sdCache[k])) solve(k);
        return speedCache[k];
    }

    //how unsure the window middle is there, as a fraction of the speed (0.018 = 1.8%)
    public double sd(double distance) {

        int k = slot(distance);
        if (Double.isNaN(sdCache[k])) solve(k);
        return sdCache[k];
    }

    public double[] table(double[] distances) {

        double[] speeds = new double[distances.length];
        for (int i = 0; i < distances.length; i++) {
            speeds[i] = velocity(distances[i]);
        }
        return speeds;
    }

    //launch angle, degrees
    public double angle() {

        double top = top();
        double sum = 0, total = 0;
        for (int a = 0; a < ANGLES; a++) {
            for (int j = 0; j < GAINS; j++) {
                double p = Math.exp(logPosterior[a][j] - top);
                sum += p * (ShotLaunchGrid.ANGLE_MIN + a * ShotLaunchGrid.ANGLE_STEP);
                total += p;
            }
        }
        return sum / total;
    }

    //exit gain: launch speed / wheel surface speed
    public double gain() {

        double top = top();
        double sum = 0, total = 0;
        for (int a = 0; a < ANGLES; a++) {
            for (int j = 0; j < GAINS; j++) {
                double p = Math.exp(logPosterior[a][j] - top);
                sum += p * Math.exp(logGain[j]);
                total += p;
            }
        }
        return sum / total;
    }

    //true = the counts want an exit gain outside what this can fit, or nothing it can fit explains them: the shooter isn't what
    //the grid assumes, or the counts/speeds are wrong
    public boolean atEdge() {

        double top = top();
        double edge = 0, total = 0, explained = Double.NEGATIVE_INFINITY;
        for (int a = 0; a < ANGLES; a++) {
            for (int j = 0; j < GAINS; j++) {
                double p = Math.exp(logPosterior[a][j] - top);
                total += p;
                if (j < 2 || j >= GAINS - 2) edge += p;
                if (p == 1) explained = logPosterior[a][j] - logPrior[a][j];
            }
        }
        return edge > 0.2 * total || balls >= UNEXPLAINED_BALLS && explained < UNEXPLAINED * balls;
    }

    private void forget() {

        Arrays.fill(speedCache, Double.NaN);
        Arrays.fill(sdCache, Double.NaN);
    }

    private int slot(double distance) {

        int k = (int) Math.round((distance - ShotLaunchGrid.DISTANCE_MIN + PAST_ENDS) / CACHE_STEP);
        return Math.max(0, Math.min(speedCache.length - 1, k));
    }

    private void solve(int slot) {

        double distance = ShotLaunchGrid.DISTANCE_MIN - PAST_ENDS + slot * CACHE_STEP;
        double top = top();
        double total = 0, sum = 0;
        int n = 0;
        for (int a = 0; a < ANGLES; a++) {
            double low = logEdge(a, distance, 1);
            double high = logEdge(a, distance, 2);
            if (Double.isNaN(low) || Double.isNaN(high)) continue;
            for (int j = 0; j < GAINS; j++) {
                weight[n] = Math.exp(logPosterior[a][j] - top);
                lo[n] = low - logGain[j];
                hi[n] = high - logGain[j];
                total += weight[n];
                sum += weight[n] * 0.5 * (lo[n] + hi[n]);
                n++;
            }
        }
        if (!(total > 1e-12)) {
            speedCache[slot] = Double.NaN;
            sdCache[slot] = 1;
            return;
        }
        double mean = sum / total;
        double variance = 0;
        for (int i = 0; i < n; i++) {
            variance += weight[i] * square(0.5 * (lo[i] + hi[i]) - mean);
        }
        sdCache[slot] = Math.sqrt(variance / total);

        if (sdCache[slot] > WIDE_SD) {
            speedCache[slot] = Math.exp(median(n, total));
            return;
        }
        double best = mean, bestScore = -1;
        for (int c = 0; c <= 20; c++) {
            double x = mean - 0.06 + 0.006 * c;
            double score = 0;
            for (int i = 0; i < n; i++) {
                if (weight[i] < 1e-7) continue;
                score += weight[i] * chance(cdf((x - lo[i]) / SIGMA) - cdf((x - hi[i]) / SIGMA));
            }
            if (score > bestScore) {
                bestScore = score;
                best = x;
            }
        }
        speedCache[slot] = Math.exp(best);
    }

    private double median(int n, double total) {

        double low = 0, high = 12;
        for (int step = 0; step < 30; step++) {
            double mid = 0.5 * (low + high);
            double below = 0;
            for (int i = 0; i < n; i++) {
                if (0.5 * (lo[i] + hi[i]) <= mid) below += weight[i];
            }
            if (below >= 0.5 * total) high = mid;
            else low = mid;
        }
        return high;
    }

    //launch speed in the middle of what goes in with the hood in ShooterConstants, NaN if nothing does
    public static double straightOn(double distance) {

        int a = (int) Math.round((ShooterConstants.SHOT_LAUNCH_ANGLE_DEGREES - ShotLaunchGrid.ANGLE_MIN) / ShotLaunchGrid.ANGLE_STEP);
        a = Math.max(0, Math.min(ANGLES - 1, a));
        return 0.5 * (Math.exp(logEdge(a, distance, 1)) + Math.exp(logEdge(a, distance, 2)));
    }

    //ln(wheel ticks/s * gain) of the grid's aim (0), low (1) or high (2) launch speed
    private static double logEdge(int angle, double distance, int which) {

        double x = (distance - ShotLaunchGrid.DISTANCE_MIN) / ShotLaunchGrid.DISTANCE_STEP;
        double past = PAST_ENDS / ShotLaunchGrid.DISTANCE_STEP;
        x = Math.max(-past, Math.min(DISTANCES - 1 + past, x));
        int i = Math.max(0, Math.min((int) x, DISTANCES - 2));
        double u = x - i;
        double a = ShotLaunchGrid.LAUNCH[angle][i][which];
        double b = ShotLaunchGrid.LAUNCH[angle][i + 1][which];
        double speed = u == 0 ? a : u == 1 ? b : (1 - u) * a + u * b;
        return Math.log(speed / SURFACE);
    }

    private double top() {

        double top = -Double.MAX_VALUE;
        for (double[] row : logPosterior) {
            for (double v : row) {
                top = Math.max(top, v);
            }
        }
        return top;
    }

    private static double chance(double p) {
        return Math.max(0, p) * (1 - MISCOUNT) + MISCOUNT / 3;
    }

    private static double square(double x) {
        return x * x;
    }

    //normal cdf
    private static double cdf(double x) {

        double z = Math.abs(x) / Math.sqrt(2);
        double t = 1 / (1 + 0.5 * z);
        double tail = t * Math.exp(-z * z - 1.26551223 + t * (1.00002368 + t * (0.37409196 + t * (0.09678418 + t * (-0.18628806 + t * (0.27886807 + t * (-1.13520398 + t * (1.48851587 + t * (-0.82215223 + t * 0.17087277)))))))));
        return x >= 0 ? 1 - 0.5 * tail : 0.5 * tail;
    }
}
