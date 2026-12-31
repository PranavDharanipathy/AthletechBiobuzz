package org.firstinspires.ftc.teamcode.Systems.Turret;

//how far it turns on hard pushes against how far it should (TURRET.md): ~70% = one of its two servos is out (9 runs of 2028-06-11/12), backwards = the encoder counts the wrong way
public final class TurretSpeedCheck {

    //steady speed on these volts, bent as the logs have it (evolution/turret.md T38)
    private static final double[] VOLTS = {0.94, 2, 3, 4, 5, 6}, SPEED = {0, 151, 250, 324, 378, 405};
    private static final double MIN_VOLTS = 3, SETTLE_SECONDS = 0.2, LONG_LOOP_SECONDS = 0.15, STRETCH_DEGREES = 60, SLOW = 0.84, STUCK = 0.4, FASTEST = 900;
    //99 runs of 2028-06-11..16: 0.12 s into a push of 1.5 V or more it never went more than 6.8 deg the other way (braking, a fast robot turn)
    private static final double BACK_VOLTS = 1.5, BACK_SECONDS = 0.12, BACK_DEGREES = 20;
    private static final int SURE = 4;

    private double since = Double.NaN, pushSince = Double.NaN, sign, lastTime = Double.NaN, lastDegrees, moved, due, back;
    private int slow;
    public boolean slowTurret, backwards;
    //of the last stretch, 1 = as fast as it should
    public double share = Double.NaN;

    //backwards stays: wires don't swap back while it runs, and each Y drove it 60-80 deg further
    public void reset() {

        since = pushSince = lastTime = Double.NaN;
        moved = due = back = 0;
    }

    //volts = what went out last loop, degrees = where the encoder has it now (both the encoder's way round)
    public void update(double now, double volts, double degrees) {

        double dt = now - lastTime, step = degrees - lastDegrees, way = Math.signum(volts);
        lastTime = now;
        lastDegrees = degrees;
        boolean fresh = dt > 0 && dt <= LONG_LOOP_SECONDS, same = fresh && way == sign; //exact ok: +-1 signs
        sign = way;
        //a jump no turret makes is a bad count, not a turn
        if (Math.abs(step) > FASTEST * dt + 2) {
            since = pushSince = Double.NaN;
            moved = due = back = 0;
            return;
        }
        if (!same || Math.abs(volts) < BACK_VOLTS || Double.isNaN(pushSince)) {
            pushSince = fresh && Math.abs(volts) >= BACK_VOLTS ? now : Double.NaN;
            back = 0;
        }
        else if (now - pushSince >= BACK_SECONDS) {
            back -= way * step;
            if (back > BACK_DEGREES) backwards = true;
        }
        if (!same || Math.abs(volts) < MIN_VOLTS || Double.isNaN(since)) {
            since = fresh && Math.abs(volts) >= MIN_VOLTS ? now : Double.NaN;
            return;
        }
        if (now - since < SETTLE_SECONDS) return;
        moved += way * step;
        due += speed(Math.abs(volts)) * dt;
        if (due < STRETCH_DEGREES) return;
        double part = moved / due;
        moved = due = 0;
        if (part < STUCK) return; //a jam: the cutoff's job
        share = part;
        slow = part < SLOW ? Math.min(slow + 1, 2 * SURE) : Math.max(0, slow - 2);
        if (slow >= SURE) slowTurret = true;
        else if (slow == 0) slowTurret = false;
    }

    private static double speed(double volts) {

        for (int i = 1; i < VOLTS.length; i++) {
            if (volts < VOLTS[i]) return SPEED[i - 1] + (volts - VOLTS[i - 1]) / (VOLTS[i] - VOLTS[i - 1]) * (SPEED[i] - SPEED[i - 1]);
        }
        return SPEED[SPEED.length - 1];
    }
}
