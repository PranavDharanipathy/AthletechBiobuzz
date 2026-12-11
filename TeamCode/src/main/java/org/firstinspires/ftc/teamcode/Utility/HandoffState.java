package org.firstinspires.ftc.teamcode.Utility;

import java.util.Locale;

//what an auto leaves for TeleOp: the last believable pose, and the turret encoder's offset (the hub keeps counting quadrature
//across OpModes, so TeleOp = raw count now + this offset). Pure Java: the Sim tests it (HandoffTest)
public final class HandoffState {

    //the Pinpoint reads exactly 0 after Stop (2028-05-15: the auto handed TeleOp (0, 0, 0)); faster than any drive = a glitch
    public static final double MAX_SPEED_INCHES_PER_SECOND = 200, MAX_TURN_DEGREES_PER_SECOND = 1080;

    public double x = Double.NaN, y = Double.NaN, heading = Double.NaN, poseAt = Double.NaN;
    public int turretOffset, turretRaw;
    public double turretTicks = Double.NaN, turretAt = Double.NaN;
    public String auto = "";
    public int rejectedPoses;
    public String lastRejection = "";

    public void clear() {

        x = y = heading = poseAt = turretTicks = turretAt = Double.NaN;
        rejectedPoses = 0;
        lastRejection = "";
        auto = "";
    }

    public boolean offerPose(double px, double py, double ph, double now) {

        if (!MathUtil.isFinite(px) || !MathUtil.isFinite(py) || !MathUtil.isFinite(ph)) return reject("not finite");
        if (px == 0 && py == 0 && ph == 0) return reject("exactly (0, 0, 0): the Pinpoint after Stop");
        if (poseAt == poseAt) {
            double dt = Math.max(now - poseAt, 0.02);
            double jump = Math.hypot(px - x, py - y), turn = Math.abs(Math.toDegrees(Math.IEEEremainder(ph - heading, 2 * Math.PI)));
            if (jump > MAX_SPEED_INCHES_PER_SECOND * dt) return reject(String.format(Locale.US, "jumped %.0f in in %.2f s", jump, dt));
            if (turn > MAX_TURN_DEGREES_PER_SECOND * dt) return reject(String.format(Locale.US, "turned %.0f deg in %.2f s", turn, dt));
        }
        x = px;
        y = py;
        heading = ph;
        poseAt = now;
        return true;
    }

    private boolean reject(String why) {

        rejectedPoses++;
        lastRejection = why;
        return false;
    }

    public void offerTurret(double ticks, int raw, int offset, double now) {

        if (!MathUtil.isFinite(ticks)) return;
        turretTicks = ticks;
        turretRaw = raw;
        turretOffset = offset;
        turretAt = now;
    }

    public boolean hasPose(double now, double maxAge) {
        return poseAt == poseAt && now - poseAt >= 0 && now - poseAt <= maxAge;
    }

    public boolean hasTurret(double now, double maxAge) {
        return turretAt == turretAt && now - turretAt >= 0 && now - turretAt <= maxAge;
    }

    //the turret's angle (ticks) if TeleOp keeps the auto's offset, or NaN if that can't be right (a hub power cycle zeroes the raw
    //count; anything past the travel is impossible). direction = the encoder's multiplier
    public double turretTicksNow(int rawNow, int direction, double minTicks, double maxTicks) {

        double ticks = rawNow * (double) direction + turretOffset;
        return ticks >= minTicks && ticks <= maxTicks ? ticks : Double.NaN;
    }
}
