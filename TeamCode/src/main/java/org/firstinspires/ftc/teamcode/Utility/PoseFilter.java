package org.firstinspires.ftc.teamcode.Utility;

//the Pinpoint's pose, cleaned: lone zero / jumped reads are held over, a rebooted Pinpoint (starts again from 0) carries on from the
//last good pose, and the pods' measured skew is taken out. Pure, the Sim tests it (PoseFilterTest), REALITY.md has the numbers
public final class PoseFilter {

    //acceleration it could have had between two reads, before a move counts as a jump
    private static final double SLACK_INCHES = 3, SLACK_RADIANS = Math.toRadians(10), ACCEL = 135, TURN_ACCEL = Math.toRadians(1350);
    private static final double REBASE_SECONDS = 0.25, START_SECONDS = 1, COAST_SECONDS = 0.15;
    private static final int REBASE_READS = 5;

    //true left = read left + leftPerForward x read forward, true forward = read forward + forwardPerLeft x read left
    private final double leftPerForward, forwardPerLeft;

    private boolean started, bad, lost;
    private double startedAt, x, y, heading, vx, vy, omega;
    private double goodX, goodY, goodHeading, goodAt, goodSpeed, goodOmega;
    private double tryX, tryY, tryHeading, tryAt, trySince, trySpeed, tryOmega;
    private int tryReads, glitches, rebases;

    public PoseFilter(double leftPerForward, double forwardPerLeft) {

        this.leftPerForward = leftPerForward;
        this.forwardPerLeft = forwardPerLeft;
    }

    public void clear() {

        started = false;
        bad = false;
        lost = false;
        x = 0;
        y = 0;
        heading = 0;
        vx = 0;
        vy = 0;
        omega = 0;
    }

    public void update(double rx, double ry, double rh, double rvx, double rvy, double rOmega, double now) {

        double speed = Math.hypot(rvx, rvy);
        boolean finite = isFinite(rx) && isFinite(ry) && isFinite(rh) && isFinite(speed) && isFinite(rOmega);
        if (!started) {
            if (!finite) return;
            started = true;
            startedAt = now;
            x = rx;
            y = ry;
            heading = rh;
            keep(rx, ry, rh, speed, rOmega, now);
            setVelocity(rvx, rvy, rOmega, rh);
            return;
        }

        if (finite && !isZeroed(rx, ry, rh) && !isJump(goodX, goodY, goodHeading, goodAt, goodSpeed, goodOmega, rx, ry, rh, speed, rOmega, now, true) && isSure(rx, ry, rh, speed, rOmega, now)) {
            advance(rx, ry, rh);
            keep(rx, ry, rh, speed, rOmega, now);
            setVelocity(rvx, rvy, rOmega, rh);
            bad = false;
            tryReads = 0;
            return;
        }

        if (!bad) glitches++;
        bad = true;
        if (now - goodAt > COAST_SECONDS) {
            vx = 0;
            vy = 0;
            omega = 0;
        }
        //all zeros = not answering (or rebooted and not moved yet): nothing to carry on from. At the start it's just the reset landing
        boolean starting = now - startedAt < START_SECONDS;
        if (!finite || (rx == 0 && ry == 0 && rh == 0 && !starting)) {
            tryReads = 0;
            return;
        }
        if (tryReads == 0 || isJump(tryX, tryY, tryHeading, tryAt, trySpeed, tryOmega, rx, ry, rh, speed, rOmega, now, true)) {
            tryReads = 0;
            trySince = now;
        }
        tryReads++;
        tryX = rx;
        tryY = ry;
        tryHeading = rh;
        tryAt = now;
        trySpeed = speed;
        tryOmega = rOmega;
        if (tryReads < REBASE_READS || now - trySince < REBASE_SECONDS) return;
        keep(rx, ry, rh, speed, rOmega, now);
        setVelocity(rvx, rvy, rOmega, rh);
        bad = false;
        tryReads = 0;
        if (starting) return;
        lost = true;
        rebases++;
    }

    //a relocalization: the pose is known again
    public void found() {
        lost = false;
    }

    public double x() {
        return x;
    }

    public double y() {
        return y;
    }

    public double heading() {
        return heading;
    }

    public double vx() {
        return vx;
    }

    public double vy() {
        return vy;
    }

    public double omega() {
        return omega;
    }

    //this read was thrown away
    public boolean isBad() {
        return bad;
    }

    public double badSeconds(double now) {
        return bad ? now - goodAt : 0;
    }

    //the Pinpoint restarted while driving: the pose is off by whatever it moved meanwhile
    public boolean isLost() {
        return lost;
    }

    public int glitches() {
        return glitches;
    }

    public int rebases() {
        return rebases;
    }

    private void keep(double rx, double ry, double rh, double speed, double rOmega, double now) {

        goodX = rx;
        goodY = ry;
        goodHeading = rh;
        goodSpeed = speed;
        goodOmega = rOmega;
        goodAt = now;
    }

    private void advance(double rx, double ry, double rh) {

        double turned = wrap(rh - goodHeading);
        double rawMid = goodHeading + turned / 2, mid = heading + turned / 2;
        double dx = rx - goodX, dy = ry - goodY;
        double forward = Math.cos(rawMid) * dx + Math.sin(rawMid) * dy;
        double left = -Math.sin(rawMid) * dx + Math.cos(rawMid) * dy;
        double f = forward + forwardPerLeft * left, l = left + leftPerForward * forward;
        x += Math.cos(mid) * f - Math.sin(mid) * l;
        y += Math.sin(mid) * f + Math.cos(mid) * l;
        heading += turned;
    }

    private void setVelocity(double rvx, double rvy, double rOmega, double rh) {

        double forward = Math.cos(rh) * rvx + Math.sin(rh) * rvy;
        double left = -Math.sin(rh) * rvx + Math.cos(rh) * rvy;
        double f = forward + forwardPerLeft * left, l = left + leftPerForward * forward;
        vx = Math.cos(heading) * f - Math.sin(heading) * l;
        vy = Math.sin(heading) * f + Math.cos(heading) * l;
        omega = rOmega;
    }

    //an axis exactly 0 that wasn't near it: a failed I2C read (each axis is read on its own)
    private boolean isZeroed(double rx, double ry, double rh) {
        return (rx == 0 && Math.abs(goodX) > 0.5) || (ry == 0 && Math.abs(goodY) > 0.5) || (rh == 0 && Math.abs(wrap(goodHeading)) > Math.toRadians(1));
    }

    //after a dropout it could have accelerated to nearly anywhere: a read its speed doesn't explain needs a second one that agrees
    private boolean isSure(double rx, double ry, double rh, double speed, double rOmega, double now) {

        if (now - goodAt <= COAST_SECONDS || !isJump(goodX, goodY, goodHeading, goodAt, goodSpeed, goodOmega, rx, ry, rh, speed, rOmega, now, false)) return true;
        return tryReads > 0 && !isJump(tryX, tryY, tryHeading, tryAt, trySpeed, tryOmega, rx, ry, rh, speed, rOmega, now, true);
    }

    private static boolean isJump(double fromX, double fromY, double fromHeading, double fromAt, double fromSpeed, double fromOmega, double rx, double ry, double rh, double speed, double rOmega, double now, boolean accelerating) {

        double dt = Math.max(0, now - fromAt), grow = accelerating ? dt * dt : 0;
        double inches = SLACK_INCHES + 1.5 * Math.max(fromSpeed, speed) * dt + ACCEL * grow;
        double radians = SLACK_RADIANS + 1.5 * Math.max(Math.abs(fromOmega), Math.abs(rOmega)) * dt + TURN_ACCEL * grow;
        return Math.hypot(rx - fromX, ry - fromY) > inches || Math.abs(wrap(rh - fromHeading)) > radians;
    }

    private static double wrap(double radians) {
        return Math.atan2(Math.sin(radians), Math.cos(radians));
    }

    private static boolean isFinite(double v) {
        return !Double.isNaN(v) && !Double.isInfinite(v);
    }
}
