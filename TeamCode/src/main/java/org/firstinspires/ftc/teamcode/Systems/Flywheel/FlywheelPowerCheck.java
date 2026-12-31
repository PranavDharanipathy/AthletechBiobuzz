package org.firstinspires.ftc.teamcode.Systems.Flywheel;

import com.qualcomm.robotcore.hardware.DcMotorEx;

import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;
import org.firstinspires.ftc.teamcode.Utility.Hardware.ObservedCurrent;

//one flywheel motor draws nothing while the other one works: a power lead is off. On new belts the other one alone still gets the wheel to
//speed, so nothing else shows it. In 20280629-185133 one that isn't driven reads 0.01 A, both driven share at least 0.29 to 1
public class FlywheelPowerCheck {

    private static final double MIN_POWER = 0.25, SETTLE_SECONDS = 0.5, WORKING_AMPS = 0.7, NOTHING_AMPS = 0.1;
    //in a row, ~0.2 s each
    private static final int SAMPLES = 20;

    private double poweredSince = Double.NaN, usedFirst, usedSecond;
    private int firstNothing, secondNothing;

    //what HardwareMonitor last read, no reads of its own
    public void update(double now, double power, DcMotorEx first, DcMotorEx second) {

        if (!(first instanceof ObservedCurrent) || !(second instanceof ObservedCurrent)) return;
        ObservedCurrent a = (ObservedCurrent) first, b = (ObservedCurrent) second;
        update(now, power, a.getObservedCurrentAmps(), a.getObservedCurrentNs() / 1e9, b.getObservedCurrentAmps(), b.getObservedCurrentNs() / 1e9);
    }

    //power: what both get. Amps and when they were taken
    public void update(double now, double power, double firstAmps, double firstTime, double secondAmps, double secondTime) {

        if (!(power >= MIN_POWER)) poweredSince = Double.NaN;
        else if (Double.isNaN(poweredSince)) poweredSince = now;
        //both from this push, and both new
        if (!(Math.min(firstTime, secondTime) >= poweredSince + SETTLE_SECONDS) || firstTime <= usedFirst || secondTime <= usedSecond) return;
        double a = Math.abs(firstAmps), b = Math.abs(secondAmps);
        //plugged in again: holding on new belts takes too little to say who works, but one without power never reads this much
        if (!(Math.max(a, b) >= WORKING_AMPS) && !(Math.min(a, b) >= NOTHING_AMPS)) return;
        usedFirst = firstTime;
        usedSecond = secondTime;
        firstNothing = a < NOTHING_AMPS ? firstNothing + 1 : 0;
        secondNothing = b < NOTHING_AMPS ? secondNothing + 1 : 0;
    }

    //for the driver, "" when both pull
    public String line() {

        if (firstNothing < SAMPLES && secondNothing < SAMPLES) return "";
        return "FLYWHEEL MOTOR '" + (firstNothing >= SAMPLES ? DeviceConstants.flywheelMotorDeviceName : DeviceConstants.flywheelMotor2DeviceName) + "' GETS NO POWER: check its power cable";
    }
}
