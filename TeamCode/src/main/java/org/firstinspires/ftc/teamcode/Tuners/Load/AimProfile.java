package org.firstinspires.ftc.teamcode.Tuners.Load;

import org.firstinspires.ftc.teamcode.Systems.Turret.TurretController;

import java.util.Random;

public final class AimProfile {

    private static final double MIN_SEGMENT_SECONDS = 0.001, FENCE_DEGREES = 5;

    private final long seed;
    private Random random;
    private double angle, rate, direction = 1, segmentEnd, last = Double.NaN;
    private boolean moving;

    public AimProfile(long seed) {

        this.seed = seed;
        random = new Random(seed);
    }

    //just past its swing the travel ends for the controller, which slows down for that (LOAD.md): one long loop threw it 60 deg past
    public static void fence(TurretController c, double center, double span, double tpd) {

        if (!(span > 0)) return;
        c.travelMin = Math.max(c.travelMin, (center - span - FENCE_DEGREES) * tpd);
        c.travelMax = Math.min(c.travelMax, (center + span + FENCE_DEGREES) * tpd);
    }

    public void reset(double now, double center) {

        random = new Random(seed);
        angle = center;
        rate = 0;
        direction = 1;
        moving = true;
        segmentEnd = now;
        last = now;
    }

    public void update(double now, double center, double span, double moveSeconds, double stillSeconds, double rateMedian, double rateSigma, double maxRate) {

        if (last != last) reset(now, center);
        if (!(moveSeconds > 0) || !(span > 0)) {
            angle = center;
            rate = 0;
            moving = false;
            segmentEnd = now;
            last = now;
            return;
        }
        double t = last;
        while (t < now) {
            if (t >= segmentEnd) next(t, center, span, moveSeconds, stillSeconds, rateMedian, rateSigma, maxRate);
            double end = Math.min(now, segmentEnd);
            if (moving) advance(end - t, center, span);
            t = end;
        }
        last = now;
    }

    private void next(double t, double center, double span, double moveSeconds, double stillSeconds, double rateMedian, double rateSigma, double maxRate) {

        moving = !moving;
        double mean = moving ? moveSeconds : stillSeconds;
        double length = mean > 0 ? Math.max(MIN_SEGMENT_SECONDS, -mean * Math.log(1 - random.nextDouble())) : 0;
        segmentEnd = t + length;
        if (!moving) {
            rate = 0;
            return;
        }
        rate = Math.min(maxRate, Math.max(0, rateMedian) * Math.exp(rateSigma * random.nextGaussian()));
        double goal = center + span * (2 * random.nextDouble() - 1);
        direction = goal >= angle ? 1 : -1;
    }

    private void advance(double dt, double center, double span) {

        angle += direction * rate * dt;
        double high = center + span, low = center - span;
        for (int k = 0; k < 4 && (angle > high || angle < low); k++) {
            if (angle > high) {
                angle = 2 * high - angle;
                direction = -1;
            }
            else if (angle < low) {
                angle = 2 * low - angle;
                direction = 1;
            }
        }
        angle = Math.max(low, Math.min(high, angle));
    }

    public double angle() {
        return angle;
    }

    public double rate() {
        return moving ? direction * rate : 0;
    }

    public boolean isMoving() {
        return moving;
    }
}
