package org.firstinspires.ftc.teamcode.Tuners;

import org.firstinspires.ftc.teamcode.Systems.Drivetrain.DriveController;

import java.util.LinkedHashMap;
import java.util.Locale;
import java.util.Map;

public class DriveAutotuneEngine {

    public double travelLimit = 30, safetyRadius = 72, runaway = 15, safetyHeading = Math.toRadians(45);
    public double rampRate = 0.2, rampMost = 0.3, stepTime = 0.8, burstTime = 0.2, stillTime = 0.3, stillPatience = 10;
    public final double[] stepPowers = {0.3, 0.6};
    public double kickPower = 0.45, kickTime = 0.12, watchTime = 1.3;
    public double maxOvershoot = 0.15, maxChatter = 0.05, bandwidthMargin = 0.85;
    public final double[] bandwidthTrials = {2, 2.8, 4, 5, 6.25, 7.8, 9.8, 12.2, 15.3};
    //the same power one way and the other: a wall or a dead motor otherwise ended as a finished tune (Sim: strafe kV 10x too big)
    public double maxLopsided = 0.25;
    //in/s, in/s, rad/s at full power: outside these it isn't this robot driving freely
    public final double[] slowest = {40, 30, 3}, fastest = {160, 160, 20};

    private enum Stage { STATIC, STEP, BURST, BRAKE, CENTER, HOLD, DONE, FAULT }

    private static final int SAMPLES = 256;
    private static final double STOP_SECONDS = 0.28;

    private final DriveController controller = new DriveController();
    private final double[] power = new double[3], command = new double[3];
    private final Map<String, String> results = new LinkedHashMap<>();
    private final double[][] staticPower = new double[3][2], steadySpeed = new double[3][4], endSpeed = new double[3][4], stepVolts = new double[3][4];
    private double voltsSum, voltsN, settlingSince = Double.NaN;
    private final double[] tau = new double[3], good = new double[3];
    private final double[] sampleT = new double[SAMPLES], sampleV = new double[SAMPLES];
    private int samples;
    private double fitSpeed, fitTau;

    private Stage stage = Stage.STATIC;
    private int axis, dir = 1, step, trial, kickDir = 1;
    private double startX = Double.NaN, startY, axisX, axisY, axisH, stageStart, stillSince = Double.NaN;
    private double burstAccel, burstAt, lastPower, chatterSum, chatterN, peak, overshoot, smooth;
    private double lastT = Double.NaN, unwrapped, lastHeading, lastX = Double.NaN, lastY = Double.NaN, readAt, changedAt;
    private boolean same;
    private static final double FROZEN_SECONDS = 0.3;
    private boolean settling = true, newAxis = true, retried;
    private String status = "starting", fault = "", unproven = "";

    public DriveAutotuneEngine() {

        for (int a = 0; a < 3; a++) {
            good[a] = Double.NaN;
            tau[a] = Double.NaN;
        }
    }

    public double[] getPower() {
        return power;
    }

    public boolean isDone() {
        return stage == Stage.DONE;
    }

    public boolean isFaulted() {
        return stage == Stage.FAULT;
    }

    public String getStatus() {
        return stage == Stage.FAULT ? "FAULT: " + fault : status;
    }

    public Map<String, String> getResults() {
        return results;
    }

    public DriveController getController() {
        return controller;
    }

    public void stop(String why) {

        stage = Stage.FAULT;
        fault = why;
        for (int a = 0; a < 3; a++) power[a] = 0;
    }

    public void update(double now, double x, double y, double heading, double vx, double vy, double omega, double volts) {

        double pushed = Math.abs(power[axis]);
        for (int a = 0; a < 3; a++) power[a] = 0;
        if (stage == Stage.DONE || stage == Stage.FAULT) return;
        double dt = Double.isNaN(lastT) ? 0.02 : Math.max(now - lastT, 1e-3);
        lastT = now;
        if (Double.isNaN(startX)) {
            startX = x;
            startY = y;
            lastHeading = heading;
        }
        //a dead Pinpoint keeps its last pose: the full-power burst and the brake drove 129 in on it (Sim)
        same = x == lastX && y == lastY && heading == lastHeading; //exact ok: a live one never reads the same on the move
        if (!same) changedAt = now;
        if (!same || pushed < stepPowers[0]) readAt = now;
        lastX = x;
        lastY = y;
        unwrapped += wrap(heading - lastHeading);
        lastHeading = heading;
        if (now - readAt > FROZEN_SECONDS) {
            poseFroze();
            return;
        }
        double fromStart = Math.hypot(x - startX, y - startY);
        if (fromStart > safetyRadius) {
            stop(String.format(Locale.US, "drove %.0f in from the start (limit %.0f): give it more room or lower travelLimit", fromStart, safetyRadius));
            return;
        }
        double ch = Math.cos(heading), sh = Math.sin(heading);
        double speed = axis == DriveController.FORWARD ? ch * vx + sh * vy : axis == DriveController.LEFT ? -sh * vx + ch * vy : omega;
        double moving = axis == DriveController.TURN ? 0.1 : 2;
        smooth += (speed - smooth) * Math.min(1, dt / 0.08);
        if (Math.abs(smooth) < moving) {
            if (Double.isNaN(stillSince)) stillSince = now;
        }
        else stillSince = Double.NaN;
        if (settling) {
            if (Double.isNaN(settlingSince)) settlingSince = now;
            else if (now - settlingSince > stillPatience) {
                stop(String.format(Locale.US, "won't stand still with no power (%s): the Pinpoint reads motion that isn't there, or something pushes it", name(axis)));
                return;
            }
            if (!Double.isNaN(stillSince) && now - stillSince > stillTime) {
                settling = false;
                settlingSince = Double.NaN;
                stageStart = now;
                samples = 0;
                voltsSum = voltsN = 0;
                peak = overshoot = chatterSum = chatterN = 0;
                axisX = x;
                axisY = y;
                axisH = axis == DriveController.TURN ? unwrapped : heading;
                if (stage == Stage.HOLD) controller.reset();
                newAxis = false;
            }
            return;
        }
        if (axis != DriveController.TURN && Math.abs(wrap(heading - axisH)) > safetyHeading && stage != Stage.HOLD) {
            stop(String.format(Locale.US, "turned %.0f deg while testing %s: check motor directions", Math.toDegrees(wrap(heading - axisH)), name(axis)));
            return;
        }
        double sideways = axis == DriveController.LEFT ? Math.PI / 2 : 0;
        double along = axis == DriveController.TURN ? unwrapped - axisH : Math.cos(axisH + sideways) * (x - axisX) + Math.sin(axisH + sideways) * (y - axisY);
        boolean far = axis != DriveController.TURN && Math.abs(along) + STOP_SECONDS * Math.abs(speed) > travelLimit;
        double elapsed = now - stageStart;
        switch (stage) {
            case STATIC: {
                double p = dir * rampRate * elapsed;
                status = String.format(Locale.US, "%s: static friction %s, %.2f power", name(axis), dir > 0 ? "+" : "-", Math.abs(p));
                if (smooth * dir < -2.5 * moving) stop(name(axis) + (dir > 0 ? " +" : " -") + " power reads as the other way: motor directions, or that Pinpoint pod's direction");
                else if (smooth * dir > moving) {
                    staticPower[axis][dir > 0 ? 0 : 1] = Math.abs(p);
                    if (dir > 0) next(Stage.STATIC, -1);
                    else next(Stage.STEP, 1);
                }
                else if (Math.abs(p) > rampMost) stop(String.format(Locale.US, "%s: the pose doesn't change at %.1f power. If the robot MOVED, the Pinpoint is dead (cable); if not, motors or wiring", name(axis), rampMost));
                else power[axis] = p;
                break;
            }
            case STEP: {
                status = String.format(Locale.US, "%s: step %.2f %s", name(axis), stepPowers[step], dir > 0 ? "+" : "-");
                power[axis] = dir * stepPowers[step];
                sample(elapsed, Math.abs(speed));
                if (volts > 1) {
                    voltsSum += volts;
                    voltsN++;
                }
                if (far || elapsed > stepTime) {
                    int k = 2 * step + (dir > 0 ? 0 : 1);
                    fitStep(Math.abs(smooth));
                    steadySpeed[axis][k] = fitSpeed;
                    endSpeed[axis][k] = Math.abs(smooth);
                    stepVolts[axis][k] = voltsN > 0 ? voltsSum / voltsN : controller.nominalVolts;
                    if (dir < 0 && lopsided(axis, k)) return;
                    if (step == 0) tau[axis] = Double.isNaN(tau[axis]) ? fitTau : 0.5 * (tau[axis] + fitTau);
                    if (dir > 0) next(Stage.STEP, -1);
                    else if (step + 1 < stepPowers.length) {
                        step++;
                        next(Stage.STEP, 1);
                    }
                    else next(Stage.BURST, 1);
                }
                break;
            }
            case BURST: {
                status = name(axis) + ": full power burst (traction)";
                power[axis] = dir;
                sample(elapsed, speed * dir);
                if (Double.isNaN(burstAt) && speed * dir > moving) burstAt = elapsed;
                if (elapsed - burstAt > burstTime || elapsed > burstTime + 0.5 || far) {
                    burstAccel = slope(false);
                    samples = 0;
                    stage = Stage.BRAKE;
                    stageStart = now;
                }
                break;
            }
            case BRAKE: {
                status = name(axis) + ": full reverse brake";
                power[axis] = -dir;
                sample(elapsed, speed * dir);
                if (speed * dir <= 0 || elapsed > 1) {
                    if (!record(axis, burstAccel, -slope(true))) return;
                    trial = 0;
                    kickDir = 1;
                    next(axis == DriveController.TURN ? Stage.HOLD : Stage.CENTER, 1);
                }
                break;
            }
            case CENTER: {
                //back to the start line, so the next axis doesn't begin at the edge of its room
                status = name(axis) + ": back to the middle";
                double off = Math.cos(heading + sideways) * (startX - x) + Math.sin(heading + sideways) * (startY - y) - STOP_SECONDS * speed;
                if (elapsed < 2 && Math.abs(off) > 2 && off * dir >= 0) power[axis] = dir * stepPowers[0];
                else if (elapsed < 0.05 && Math.abs(off) > 2) {
                    dir = -dir;
                    power[axis] = dir * stepPowers[0];
                }
                else next(Stage.HOLD, 1);
                break;
            }
            case HOLD:
                hold(dt, x, y, heading, vx, vy, omega, volts, along, elapsed);
                break;
            default:
                break;
        }
    }

    private void hold(double dt, double x, double y, double heading, double vx, double vy, double omega, double volts, double along, double elapsed) {

        double side = -Math.sin(axisH) * (x - axisX) + Math.cos(axisH) * (y - axisY), ahead = Math.cos(axisH) * (x - axisX) + Math.sin(axisH) * (y - axisY);
        if (axis != DriveController.TURN && Math.max(Math.abs(side), Math.abs(ahead)) > runaway) {
            stop(String.format(Locale.US, "holding still it ran off %s: that Pinpoint pod's direction, or motor directions", Math.abs(side) > Math.abs(ahead) ? "sideways" : "forward or back"));
            return;
        }
        double bw = bandwidthTrials[trial];
        controller.bandwidth[axis] = bw;
        status = String.format(Locale.US, "%s: hold at %.1f rad/s, shove %s", name(axis), bw, kickDir > 0 ? "+" : "-");
        controller.update(dt, command, x, y, heading, vx, vy, omega, volts);
        for (int a = 0; a < 3; a++) power[a] = controller.power[a];
        if (elapsed < kickTime) power[axis] = clamp(power[axis] + kickDir * kickPower, -1, 1);
        double offset = along * kickDir;
        if (elapsed >= kickTime) {
            peak = Math.max(peak, offset);
            overshoot = Math.max(overshoot, -offset);
        }
        if (elapsed > watchTime - 0.4) {
            double change = power[axis] - lastPower;
            chatterSum += change * change;
            chatterN++;
        }
        lastPower = power[axis];
        if (elapsed < watchTime) return;
        //dead in the last axis' hold it ended as done
        if (changedAt <= stageStart) {
            poseFroze();
            return;
        }
        double chatter = chatterN > 0 ? Math.sqrt(chatterSum / chatterN) : 0;
        boolean ok = peak > 0 && overshoot <= maxOvershoot * peak && chatter <= maxChatter;
        results.put(name(axis) + "_trial_" + fmt(bw) + (kickDir > 0 ? "_plus" : "_minus"), String.format(Locale.US, "peak %.3f overshoot %.3f chatter %.3f %s", peak, overshoot, chatter, ok ? "ok" : "no"));
        if (!ok && !retried) {
            //one bad shove can be noise or a tile seam: it only counts if it happens again
            retried = true;
            settling = true;
            return;
        }
        retried = false;
        if (!ok) finishAxis();
        else if (kickDir > 0) {
            kickDir = -1;
            settling = true;
        }
        else {
            good[axis] = bw;
            kickDir = 1;
            if (trial + 1 < bandwidthTrials.length) {
                trial++;
                settling = true;
            }
            else finishAxis();
        }
    }

    private void finishAxis() {

        double bw = (Double.isNaN(good[axis]) ? bandwidthTrials[0] : good[axis]) * bandwidthMargin;
        if (Double.isNaN(good[axis])) {
            unproven += (unproven.isEmpty() ? "" : ", ") + name(axis);
            results.put(key(axis, "hold_unproven"), "1");
        }
        controller.bandwidth[axis] = bw;
        results.put(key(axis, "bandwidth"), fmt(bw));
        if (axis == DriveController.TURN) {
            stage = Stage.DONE;
            status = unproven.isEmpty() ? "done" : "done, but the hold (" + unproven + ") rang or shook even at its softest: leave the pose hold off. Is the Pinpoint noisy, a wheel loose?";
            return;
        }
        axis++;
        step = 0;
        newAxis = true;
        next(Stage.STATIC, 1);
    }

    private void next(Stage s, int direction) {

        stage = s;
        dir = direction;
        settling = true;
        settlingSince = Double.NaN;
        burstAt = Double.NaN;
    }

    private void poseFroze() {
        stop("the pose stopped changing with the motors on: the Pinpoint died (its cable), or the robot is pressed hard against something");
    }

    private boolean lopsided(int a, int k) {

        double plus = endSpeed[a][k - 1], minus = endSpeed[a][k];
        if (Math.min(plus, minus) >= (1 - maxLopsided) * Math.max(plus, minus)) return false;
        if (same) {
            poseFroze();
            return true;
        }
        String slow = a == DriveController.FORWARD ? (plus < minus ? "forward" : "backward") : a == DriveController.LEFT ? (plus < minus ? "left" : "right") : plus < minus ? "turning left" : "turning right";
        stop(String.format(Locale.US, "%s: %.3g one way, %.3g the other at %.1f power. Something was in the way going %s, or a motor is weak", name(a), plus, minus, stepPowers[k / 2], slow));
        return true;
    }

    private void sample(double t, double v) {

        if (samples >= SAMPLES) return;
        sampleT[samples] = t;
        sampleV[samples++] = v;
    }

    //only while the speed really changes: the command lands ~0.12 s late, and that wait isn't acceleration
    private double slope(boolean braking) {

        int top = 0;
        for (int k = 1; k < samples; k++) if (sampleV[k] > sampleV[top]) top = k;
        double max = samples > 0 ? sampleV[top] : 0, n = 0, t1 = 0, v1 = 0, tt = 0, tv = 0;
        for (int k = braking ? top : 0; k < (braking ? samples : top + 1); k++) {
            if (sampleV[k] < 0.1 * max || sampleV[k] > 0.9 * max) continue;
            n++;
            t1 += sampleT[k];
            v1 += sampleV[k];
            tt += sampleT[k] * sampleT[k];
            tv += sampleT[k] * sampleV[k];
        }
        double det = n * tt - t1 * t1;
        return n >= 3 && det > 1e-9 ? (n * tv - t1 * v1) / det : Double.NaN;
    }

    //v = V - C * e^(-t / tau) from half speed on: a fast robot runs out of travelLimit before it reaches V, and slips off the line
    private void fitStep(double last) {

        fitSpeed = last;
        fitTau = 0.15;
        int from = 0;
        while (from < samples && sampleV[from] < 0.5 * last) from++;
        int n = samples - from;
        if (n < 6) return;
        double best = Double.POSITIVE_INFINITY;
        for (double tc = 0.03; tc <= 0.5; tc += 0.01) {
            double e1 = 0, ee = 0, v1 = 0, ve = 0;
            for (int k = from; k < samples; k++) {
                double e = Math.exp(-(sampleT[k] - sampleT[from]) / tc);
                e1 += e;
                ee += e * e;
                v1 += sampleV[k];
                ve += sampleV[k] * e;
            }
            double det = n * ee - e1 * e1;
            if (det < 1e-6) continue;
            double steady = (v1 * ee - ve * e1) / det, c = (n * ve - e1 * v1) / det, miss = 0;
            for (int k = from; k < samples; k++) {
                double r = sampleV[k] - steady - c * Math.exp(-(sampleT[k] - sampleT[from]) / tc);
                miss += r * r;
            }
            if (miss < best && steady > 0.8 * last && steady < 1.5 * last) {
                best = miss;
                fitSpeed = steady;
                fitTau = tc;
            }
        }
    }

    private boolean record(int a, double accel, double decel) {

        double s1 = 0.5 * (steadySpeed[a][0] + steadySpeed[a][1]), s2 = 0.5 * (steadySpeed[a][2] + steadySpeed[a][3]);
        //DriveController's model is at 12 V: what the steps got from the battery as it was
        double nominal = controller.nominalVolts, p1 = stepPowers[0] * 0.5 * (stepVolts[a][0] + stepVolts[a][1]) / nominal, p2 = stepPowers[1] * 0.5 * (stepVolts[a][2] + stepVolts[a][3]) / nominal;
        double kv = (p2 - p1) / Math.max(s2 - s1, 1e-6);
        double ks = clamp(p1 - kv * s1, 0, 0.3), top = (1 - ks) / kv;
        if (top < slowest[a] || top > fastest[a]) {
            stop(String.format(Locale.US, "%s: full power would be %.3g %s, this robot does %.0f-%.0f. Against a wall, wheels slipping, or a pod off the tile?", name(a), top, a == DriveController.TURN ? "rad/s" : "in/s", slowest[a], fastest[a]));
            return false;
        }
        double ka = (Double.isNaN(tau[a]) ? 0.15 : tau[a]) * kv;
        controller.kS[a] = ks;
        controller.kV[a] = kv;
        controller.kA[a] = ka;
        controller.maxAccel[a] = Double.isNaN(accel) ? Double.POSITIVE_INFINITY : accel;
        controller.maxDecel[a] = Double.isNaN(decel) ? controller.maxAccel[a] : decel;
        results.put(key(a, "ks"), fmt(ks));
        results.put(key(a, "static_ks"), fmt(0.5 * (staticPower[a][0] + staticPower[a][1])));
        results.put(key(a, "kv"), fmt(kv));
        results.put(key(a, "ka"), fmt(ka));
        results.put(key(a, "time_constant"), fmt(tau[a]));
        results.put(key(a, "max_accel"), fmt(accel));
        results.put(key(a, "max_decel"), fmt(decel));
        results.put(key(a, "max_speed"), fmt(top));
        return true;
    }

    static String name(int a) {
        return a == DriveController.FORWARD ? "forward" : a == DriveController.LEFT ? "strafe" : "turn";
    }

    static String key(int a, String what) {
        return name(a) + "_" + what;
    }

    static String fmt(double v) {
        return String.format(Locale.US, "%.6g", v);
    }

    static double wrap(double angle) {
        return Math.atan2(Math.sin(angle), Math.cos(angle));
    }

    static double clamp(double x, double lo, double hi) {
        return Math.max(lo, Math.min(hi, x));
    }
}
