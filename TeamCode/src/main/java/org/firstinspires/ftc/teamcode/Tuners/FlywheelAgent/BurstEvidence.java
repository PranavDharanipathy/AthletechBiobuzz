package org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent;

import java.util.Locale;

public final class BurstEvidence {

    public double preBias, spinOver, openError, sagDepth, farSeconds, clampSeconds, saturatedSeconds, fireSeconds, dipSeconds, dipArea;
    public int expected;
    public double iOpen = Double.NaN, iEnd, iPeak, settleOver, volts;
    public int settleFlips, balls;
    public final double[] errors = new double[16];
    private double biasSum, biasN, lastSettleSign;

    public void reset() {

        preBias = spinOver = openError = sagDepth = farSeconds = clampSeconds = saturatedSeconds = fireSeconds = dipSeconds = dipArea = 0;
        iOpen = Double.NaN;
        iEnd = iPeak = settleOver = volts = 0;
        settleFlips = balls = 0;
        biasSum = biasN = lastSettleSign = 0;
    }

    public void spin(double error, boolean lastQuarterSecond) {

        spinOver = Math.max(spinOver, error);
        if (lastQuarterSecond) {
            biasSum += error;
            biasN++;
            preBias = biasSum / biasN;
        }
    }

    public void fire(double error, double dt, double p, double maxP, double i, double power, double pSwitch, double volts) {

        if (Double.isNaN(iOpen)) {
            iOpen = i;
            openError = error;
        }
        sagDepth = Math.min(sagDepth, error);
        fireSeconds += dt;
        if (error > -15) return;
        dipSeconds += dt;
        dipArea += -error * dt;
        if (Math.abs(error) >= pSwitch) farSeconds += dt;
        if (p >= maxP - 1e-6) clampSeconds += dt;
        if (Math.abs(power) >= 0.98) saturatedSeconds += dt;
        iPeak = Math.max(iPeak, Math.abs(i));
        this.volts = volts;
    }

    public void settle(double error, double i) {

        settleOver = Math.max(settleOver, error);
        iEnd = i;
        if (Math.abs(error) > 5) {
            double sign = Math.signum(error);
            if (lastSettleSign != 0 && sign != lastSettleSign) settleFlips++;
            lastSettleSign = sign;
        }
    }

    public void ball(int k, double error) {

        if (k < errors.length) errors[k] = error;
        balls = Math.max(balls, Math.min(errors.length, k + 1));
    }

    public double first() {
        return balls > 0 ? errors[0] : 0;
    }

    public double last() {
        return balls > 0 ? errors[balls - 1] : 0;
    }

    public double mean() {

        double m = 0;
        for (int k = 0; k < balls; k++) m += errors[k] / balls;
        return m;
    }

    public double laterMean() {

        if (balls < 2) return mean();
        double m = 0;
        for (int k = 1; k < balls; k++) m += errors[k] / (balls - 1);
        return m;
    }

    public double spread() {

        double m = mean(), v = 0;
        for (int k = 0; k < balls; k++) v += (errors[k] - m) * (errors[k] - m) / Math.max(1, balls);
        return Math.sqrt(v);
    }

    //share of the dip (wheel more than 15 under), not of the whole firing window, which is mostly idle after the balls
    public double share(double seconds) {
        return dipSeconds > 0 ? seconds / dipSeconds : 0;
    }

    //every ball loaded was seen: per-ball speeds can be trusted (balls fed back to back merge into one dip)
    public boolean allSeen() {
        return expected <= 0 || balls >= expected;
    }

    public String describe() {
        return String.format(Locale.US, "%d/%d balls seen, dip %.2f s area %.0f, bias before %+.0f, spin overshoot %.0f, at open %+.0f, sag to %+.0f, beyond p_switch %.0f%%, p clamped %.0f%%, power maxed %.0f%%, i %.2f->%.2f V, after %+.0f (%d flips), %.1f V", balls, expected, dipSeconds, dipArea, preBias, spinOver, openError, sagDepth, 100 * share(farSeconds), 100 * share(clampSeconds), 100 * share(saturatedSeconds), Double.isNaN(iOpen) ? 0 : iOpen, iEnd, settleOver, settleFlips, volts);
    }
}
