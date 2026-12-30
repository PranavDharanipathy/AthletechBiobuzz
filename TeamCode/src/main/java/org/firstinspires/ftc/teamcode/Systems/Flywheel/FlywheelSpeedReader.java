package org.firstinspires.ftc.teamcode.Systems.Flywheel;

//one wheel speed from both motors' encoders: the average reads finer, and either one can die mid match
public final class FlywheelSpeedReader {

    private static final double MOVING = 300, STILL = 15;
    private static final double AGREE = 80, AGREE_SHARE = 0.12;
    private static final double TRUST_SECONDS = 0.3, DEAD_SECONDS = 0.1;
    //turning this long without both in use: tell the driver
    private static final double WARN_SECONDS = 1;
    //one long loop can't count as the whole wait
    private static final double MAX_STEP = 0.1;
    private static final double SLACK = 1e-9;

    private boolean secondPresent, firstDead, secondDead, usingBoth;
    private double lastTime = Double.NaN;
    private double presentFor, firstStillFor, secondStillFor, backFor, silentFor, aloneFor;
    private boolean secondSilent;

    public double update(double now, double first, double second) {

        double dt = now - lastTime;
        dt = dt > 0 ? Math.min(dt, MAX_STEP) : 0;
        lastTime = now;
        usingBoth = false;
        double speed = combine(dt, first, second);
        if (usingBoth) aloneFor = 0;
        else if (Math.abs(first) > MOVING || Math.abs(second) > MOVING) {
            aloneFor += dt;
            secondSilent = !(Math.abs(second) >= STILL);
        }
        return speed;
    }

    private double combine(double dt, double first, double second) {

        boolean firstFinite = !Double.isNaN(first) && !Double.isInfinite(first);
        boolean secondFinite = !Double.isNaN(second) && !Double.isInfinite(second);
        if (!firstFinite) return secondFinite ? second : 0;
        if (!secondFinite) return first;

        double a = Math.abs(first), b = Math.abs(second);
        boolean agree = a > MOVING && b > MOVING && Math.abs(first - second) <= Math.max(AGREE, AGREE_SHARE * Math.max(a, b));

        if (!secondPresent) {

            if (agree) presentFor += dt;
            //the first silent from the very start. Never on a backward second one
            silentFor = a < STILL && second > MOVING ? silentFor + dt : 0;
            if (silentFor >= DEAD_SECONDS - SLACK) firstDead = true;
            else if (presentFor < TRUST_SECONDS - SLACK) return first;
            secondPresent = true;
        }

        if (a < STILL && b > MOVING) {

            secondDead = false;
            secondStillFor = 0;
            backFor = 0;
            if (firstStillFor >= DEAD_SECONDS - SLACK) firstDead = true;
            firstStillFor += dt;
            return second;
        }
        firstStillFor = 0;

        if (b < STILL && a > MOVING) {

            firstDead = false;
            backFor = 0;
            if (secondStillFor >= DEAD_SECONDS - SLACK) secondDead = true;
            secondStillFor += dt;
            return first;
        }
        secondStillFor = 0;

        if (firstDead || secondDead) {

            if (agree) backFor += dt;
            if (backFor < TRUST_SECONDS - SLACK) return firstDead ? second : first;
            firstDead = false;
            secondDead = false;
            backFor = 0;
        }

        //lost counts only ever read low, so the higher one is the wheel
        if (!agree) return Math.max(a, b) > MOVING ? Math.max(first, second) : first;
        usingBoth = true;
        return (first + second) / 2;
    }

    public boolean isSecondPresent() {
        return secondPresent;
    }

    public boolean isFirstDead() {
        return firstDead;
    }

    public boolean isSecondDead() {
        return secondDead;
    }

    //for the driver, "" while both are in use (or it hasn't turned long enough to tell)
    public String driverLine() {

        if (firstDead) return "FLYWHEEL: shooter encoder not reading, check its cable";
        if (secondDead) return "FLYWHEEL: shooter2 encoder not reading, check its cable";
        if (aloneFor < WARN_SECONDS - SLACK) return "";
        return secondSilent ? "FLYWHEEL: shooter2 encoder not reading, check its cable" : "FLYWHEEL: shooter and shooter2 encoders read different speeds, check both cables and directions";
    }

    public boolean usingBoth() {
        return usingBoth;
    }

    public void reset() {

        secondPresent = false;
        firstDead = false;
        secondDead = false;
        usingBoth = false;
        lastTime = Double.NaN;
        presentFor = 0;
        firstStillFor = 0;
        secondStillFor = 0;
        backFor = 0;
        silentFor = 0;
        aloneFor = 0;
        secondSilent = false;
    }
}
