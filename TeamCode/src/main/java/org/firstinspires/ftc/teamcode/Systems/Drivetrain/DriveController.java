package org.firstinspires.ftc.teamcode.Systems.Drivetrain;

public class DriveController {

    public static final int FORWARD = 0, LEFT = 1, TURN = 2;

    public final double[] kS = {0.06, 0.08, 0.07}, kV = {0.0107, 0.0131, 0.105}, kA = {0.0035, 0.0045, 0.03};
    public final double[] maxAccel = {Double.POSITIVE_INFINITY, Double.POSITIVE_INFINITY, Double.POSITIVE_INFINITY}, maxDecel = {Double.POSITIVE_INFINITY, Double.POSITIVE_INFINITY, Double.POSITIVE_INFINITY};
    public final double[] bandwidth = {6, 6, 6};
    public double damping = 1.6, integralRatio = 0.8;
    public final double[] maxIntegral = {0.3, 0.3, 0.3}, leash = {4, 4, Math.toRadians(20)};
    public double accelFraction = 0.9;
    public double maxCorrection = 1, nominalVolts = 12;
    //DrivetrainConstants.DRIVE_COMMAND_DELAY_SECONDS
    public double commandDelay = 0.06, pushFilter = 0.05, unwind = 6;
    public double jumpInches = 6, jumpRadians = Math.toRadians(20);

    public final double[] kP = new double[3], kD = new double[3], kI = new double[3];
    public final double[] error = new double[3], velocityError = new double[3], feedforward = new double[3], feedback = new double[3], power = new double[3];

    private double refX, refY, refH;
    private final double[] refV = new double[3], lastRefV = new double[3], integral = new double[3], refRobot = new double[3];
    private final boolean[] slowing = new boolean[3];
    //s since the sticks let go while it still rolls: holding where the reference stopped pulled it back 0.5-1 in (Sim)
    private final double[] rolling = {Double.NaN, Double.NaN, Double.NaN};
    private static final double ROLLED_OUT = 0.03, ROLL_SECONDS = 0.6;
    private double lastX, lastY, lastH;
    private boolean started;
    private static final int SENT = 32;
    private final double[][] sent = new double[SENT][3];
    private final double[] sentDt = new double[SENT], ahead = new double[3], aheadV = new double[3];
    private int sentAt;
    //what shoves it, in power: how far its speed is off the model
    public final double[] shove = new double[3];
    private final double[] lastV = new double[3];

    public void reset() {
        started = false;
    }

    public double maxVelocity(int axis) {
        return Math.max(0, 1 - kS[axis]) / kV[axis];
    }

    public void computeGains() {

        for (int a = 0; a < 3; a++) {
            double w = bandwidth[a], tau = kA[a] / kV[a], z = damping, r = integralRatio;
            kP[a] = (1 + 2 * z * r) * w * w * tau * kV[a];
            kD[a] = Math.max(0, ((2 * z + r) * w * tau - 1) * kV[a]);
            kI[a] = r * w * w * w * tau * kV[a];
        }
    }

    public boolean update(double dt, double[] command, double x, double y, double heading, double vx, double vy, double omega, double volts) {

        if (!(finite(x) && finite(y) && finite(heading) && finite(vx) && finite(vy) && finite(omega))) {
            for (int a = 0; a < 3; a++) power[a] = command[a];
            started = false;
            return false;
        }
        if (!(dt > 0) || dt > 0.25) dt = 0.02;
        if (!started) {
            refX = lastX = x;
            refY = lastY = y;
            refH = lastH = heading;
            for (int a = 0; a < 3; a++) refV[a] = lastRefV[a] = integral[a] = shove[a] = lastV[a] = 0;
            for (int a = 0; a < 3; a++) rolling[a] = Double.NaN;
            for (int k = 0; k < SENT; k++) sentDt[k] = sent[k][0] = sent[k][1] = sent[k][2] = 0;
            started = true;
        }
        double jumpX = x - lastX - vx * dt, jumpY = y - lastY - vy * dt, jumpH = wrap(heading - lastH - omega * dt);
        if (Math.hypot(jumpX, jumpY) > jumpInches || Math.abs(jumpH) > jumpRadians) {
            refX += x - lastX;
            refY += y - lastY;
            refH += wrap(heading - lastH);
        }
        lastX = x;
        lastY = y;
        lastH = heading;
        computeGains();
        lookAhead(dt, heading, vx, vy, omega);
        x += ahead[0];
        y += ahead[1];
        heading += ahead[2];
        double vF = aheadV[FORWARD], vL = aheadV[LEFT], vT = aheadV[TURN];

        for (int a = 0; a < 3; a++) {
            double want = clamp(command[a], -1, 1) * maxVelocity(a);
            double v = refV[a];
            boolean speedingUp = Math.abs(want) > Math.abs(v) && want * v >= 0;
            double headroom = speedingUp ? 1 - kS[a] - kV[a] * Math.abs(v) : 1 - kS[a] + kV[a] * Math.abs(v);
            double step = accelFraction * Math.min(Math.max(headroom, 0.05) / kA[a], speedingUp ? maxAccel[a] : maxDecel[a]) * dt;
            lastRefV[a] = v;
            refV[a] = v + clamp(want - v, -step, step);
            slowing[a] = want * v < 0 || Math.abs(want) < Math.abs(v) - 1e-9;
            if (Math.abs(command[a]) >= 1e-3) rolling[a] = Double.NaN;
            else if (slowing[a]) rolling[a] = 0;
            else if (rolling[a] == rolling[a]) { //exact ok: NaN test
                rolling[a] += dt;
                if (Math.abs(aheadV[a]) < ROLLED_OUT * maxVelocity(a) || rolling[a] > ROLL_SECONDS) rolling[a] = Double.NaN;
                else slowing[a] = true;
            }
        }
        refH += refV[TURN] * dt;
        double c = Math.cos(refH), s = Math.sin(refH);
        refX += (c * refV[FORWARD] - s * refV[LEFT]) * dt;
        refY += (s * refV[FORWARD] + c * refV[LEFT]) * dt;

        double ex = refX - x, ey = refY - y, distance = Math.hypot(ex, ey);
        double maxDistance = Math.min(leash[FORWARD], leash[LEFT]);
        if (distance > maxDistance) {
            refX = x + ex * maxDistance / distance;
            refY = y + ey * maxDistance / distance;
            ex = refX - x;
            ey = refY - y;
        }
        double eh = wrap(refH - heading);
        if (Math.abs(eh) > leash[TURN]) {
            refH = heading + Math.signum(eh) * leash[TURN];
            eh = refH - heading;
        }

        double ch = Math.cos(heading), sh = Math.sin(heading);
        error[FORWARD] = ch * ex + sh * ey;
        error[LEFT] = -sh * ex + ch * ey;
        error[TURN] = eh;
        if (slowing[FORWARD]) {
            refX -= ch * error[FORWARD];
            refY -= sh * error[FORWARD];
            error[FORWARD] = 0;
        }
        if (slowing[LEFT]) {
            refX += sh * error[LEFT];
            refY -= ch * error[LEFT];
            error[LEFT] = 0;
        }
        if (slowing[TURN]) {
            refH = heading;
            error[TURN] = 0;
        }
        double dh = refH - heading, cd = Math.cos(dh), sd = Math.sin(dh);
        double refForward = cd * refV[FORWARD] - sd * refV[LEFT], refLeft = sd * refV[FORWARD] + cd * refV[LEFT];
        velocityError[FORWARD] = refForward - vF;
        velocityError[LEFT] = refLeft - vL;
        velocityError[TURN] = refV[TURN] - vT;
        refRobot[FORWARD] = refForward;
        refRobot[LEFT] = refLeft;
        refRobot[TURN] = refV[TURN];

        double scale = volts > 1 ? nominalVolts / volts : 1;
        for (int a = 0; a < 3; a++) {
            double accel = (refV[a] - lastRefV[a]) / dt;
            feedforward[a] = kS[a] * smoothSign(refRobot[a] + bandwidth[a] * error[a], 0.05 * maxVelocity(a)) + kV[a] * refRobot[a] + kA[a] * accel;
            double pd = kP[a] * error[a] + kD[a] * velocityError[a];
            double unclamped = feedforward[a] + pd + kI[a] * integral[a];
            boolean saturated = Math.abs(unclamped) * scale >= 1 && Math.signum(unclamped) == Math.signum(error[a]);
            //let go of a shove fast, or it carries the robot back past where it was
            if (!saturated) integral[a] += error[a] * dt * (integral[a] * error[a] < 0 ? unwind : 1);
            if (kI[a] > 0) integral[a] = clamp(integral[a], -maxIntegral[a] / kI[a], maxIntegral[a] / kI[a]);
            feedback[a] = clamp(pd + kI[a] * integral[a], -maxCorrection, maxCorrection);
            power[a] = clamp((feedforward[a] + feedback[a]) * scale, -1, 1);
            //sticks let go: the motors' brake stops it. Reverse power lands ~0.12 s late, after it stopped, and rolls it back
            if (slowing[a] && Math.abs(command[a]) < 1e-3) power[a] = integral[a] = 0;
        }
        double onBattery = (volts > 1 ? volts / nominalVolts : 1) / divisor(power[FORWARD], power[LEFT], power[TURN]);
        for (int a = 0; a < 3; a++) sent[sentAt][a] = power[a] * onBattery;
        sentDt[sentAt] = dt;
        sentAt = (sentAt + 1) % SENT;
        return true;
    }

    //where it will be when this loop's power lands (commandDelay later), from the powers still on their way
    private void lookAhead(double dt, double heading, double vx, double vy, double omega) {

        double h = heading;
        aheadV[FORWARD] = Math.cos(h) * vx + Math.sin(h) * vy;
        aheadV[LEFT] = -Math.sin(h) * vx + Math.cos(h) * vy;
        aheadV[TURN] = omega;
        ahead[0] = ahead[1] = ahead[2] = 0;
        sentDt[(sentAt + SENT - 1) % SENT] = dt;
        int n = 0;
        double covered = 0;
        while (n < SENT && covered < commandDelay && sentDt[(sentAt + SENT - 1 - n) % SENT] > 0) covered += sentDt[(sentAt + SENT - 1 - n++) % SENT];
        for (int a = 0; a < 3; a++) {
            double model = coast(a, lastV[a], sent[(sentAt + SENT - Math.max(n, 1)) % SENT][a], dt);
            double off = clamp((aheadV[a] - model) / dt * kA[a], -0.6, 0.6);
            shove[a] = clamp(shove[a] + off * dt / (pushFilter + dt), -0.6, 0.6);
            lastV[a] = aheadV[a];
        }
        for (int k = n; k >= 1; k--) {
            int i = (sentAt + SENT - k) % SENT;
            double step = k == n && covered > commandDelay ? sentDt[i] - (covered - commandDelay) : sentDt[i];
            for (int a = 0; a < 3; a++) aheadV[a] = coast(a, aheadV[a], sent[i][a], step);
            h = heading + ahead[2];
            ahead[0] += (Math.cos(h) * aheadV[FORWARD] - Math.sin(h) * aheadV[LEFT]) * step;
            ahead[1] += (Math.sin(h) * aheadV[FORWARD] + Math.cos(h) * aheadV[LEFT]) * step;
            ahead[2] += aheadV[TURN] * step;
        }
    }

    private double coast(int a, double v, double sentPower, double step) {

        double u = sentPower + shove[a];
        double push = Math.abs(v) > 1e-6 ? Math.signum(v) : Math.signum(u);
        if (Math.abs(v) <= 1e-6 && Math.abs(u) <= kS[a]) return 0;
        double steady = (u - kS[a] * push) / kV[a];
        double next = steady + (v - steady) * Math.exp(-step * kV[a] / kA[a]);
        double most = (next * push > v * push ? maxAccel[a] : maxDecel[a]) * step;
        next = v + clamp(next - v, -most, most);
        return next * v < 0 && Math.abs(u) <= kS[a] ? 0 : next;
    }

    public double referenceX() {
        return refX;
    }

    public double referenceY() {
        return refY;
    }

    public double referenceHeading() {
        return refH;
    }

    public static double divisor(double forward, double left, double ccw) {
        return Math.max(1, Math.abs(forward) + Math.abs(left) + Math.abs(ccw));
    }

    public static void wheels(double forward, double left, double ccw, double[] out) {

        double lf = forward - left - ccw, rf = forward + left + ccw, lb = forward + left - ccw, rb = forward - left + ccw;
        double m = divisor(forward, left, ccw);
        out[0] = lf / m;
        out[1] = rf / m;
        out[2] = lb / m;
        out[3] = rb / m;
    }

    static double wrap(double angle) {
        return Math.atan2(Math.sin(angle), Math.cos(angle));
    }

    static double smoothSign(double x, double width) {
        return width > 0 ? Math.tanh(x / width) : Math.signum(x);
    }

    static double clamp(double x, double lo, double hi) {
        return Math.max(lo, Math.min(hi, x));
    }

    static boolean finite(double x) {
        return !Double.isNaN(x) && !Double.isInfinite(x);
    }
}
