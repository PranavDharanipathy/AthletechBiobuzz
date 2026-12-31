package org.firstinspires.ftc.teamcode.Systems.Intake;

//one of the two intake motors draws nothing while the other one works: a power lead is off. 20280629-185540: the left one did (0.02 A, the
//right one 5 A), balls came at half the rate and nothing said so, its encoder still turned
public class IntakePowerCheck {

    private static final double MIN_POWER = 0.5, SETTLE_SECONDS = 0.5, WORKING_AMPS = 1, NOTHING_AMPS = 0.1;
    //in a row: 93 of 93 that day, 10 at most in the 113 runs before with both working
    private static final int SAMPLES = 20;

    private double poweredSince = Double.NaN, lastPower, usedLeft, usedRight;
    private int leftNothing, rightNothing;

    //HardwareMonitor's own samples (amps, when they were taken), no reads of its own
    public void update(double now, double power, double leftAmps, double leftTime, double rightAmps, double rightTime) {

        if (Math.abs(power) < MIN_POWER || power * lastPower < 0) poweredSince = Double.NaN;
        else if (Double.isNaN(poweredSince)) poweredSince = now;
        lastPower = power;
        //both from this push, and both new
        if (!(Math.min(leftTime, rightTime) >= poweredSince + SETTLE_SECONDS) || leftTime <= usedLeft || rightTime <= usedRight) return;
        double left = Math.abs(leftAmps), right = Math.abs(rightAmps);
        if (!(Math.max(left, right) >= WORKING_AMPS)) return;
        usedLeft = leftTime;
        usedRight = rightTime;
        leftNothing = left < NOTHING_AMPS ? leftNothing + 1 : 0;
        rightNothing = right < NOTHING_AMPS ? rightNothing + 1 : 0;
    }

    //for the driver, "" when both pull
    public String line() {

        if (leftNothing < SAMPLES && rightNothing < SAMPLES) return "";
        return (leftNothing >= SAMPLES ? "LEFT" : "RIGHT") + " INTAKE MOTOR GETS NO POWER: check its power cable";
    }
}
