package org.firstinspires.ftc.teamcode.Systems.Flywheel;

import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;

import java.util.Locale;

//the wheel, one model for the observer, the feedforward, the tuner and the Sim. Fitted on real runs (evolution/flywheel.md F42-F45).
//Speeds in wheel ticks/s, friction and load in volts
public final class FlywheelModel {

    public static final double REFERENCE_SPEED = 1500;
    private static final double STANDSTILL = 20, LEAST_FRICTION = 0.02;

    public double accelPerVolt, kv, ks, f0, f1, f2, softness = 1;

    public static FlywheelModel fromConstants() {

        FlywheelModel m = new FlywheelModel();
        m.accelPerVolt = FlywheelConstants.FLYWHEEL_ACCEL_PER_VOLT;
        m.kv = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.kv;
        m.ks = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.ks;
        m.f0 = FlywheelConstants.FLYWHEEL_FRICTION_F0;
        m.f1 = FlywheelConstants.FLYWHEEL_FRICTION_F1;
        m.f2 = FlywheelConstants.FLYWHEEL_FRICTION_F2;
        m.softness = FlywheelConstants.FLYWHEEL_SOFTNESS;
        return m;
    }

    public FlywheelModel set(FlywheelModel o) {

        accelPerVolt = o.accelPerVolt;
        kv = o.kv;
        ks = o.ks;
        f0 = o.f0;
        f1 = o.f1;
        f2 = o.f2;
        softness = o.softness;
        return this;
    }

    public FlywheelModel copy() {
        return new FlywheelModel().set(this);
    }

    //volts that turn into torque. Power on: a PWM'd motor can't pull current backward, so it fades out instead of braking. Power
    //exactly 0: coasts. Any negative power: the hub brakes with the full back-EMF
    public double drive(double speed, double power, double volts, double load) {

        if (power == 0) return 0; //exact ok: a command compared to 0
        if (power < 0) return power * volts - kv * speed;
        double x = (power * volts - ks - load - kv * speed) / softness;
        return softness * (x > 0 ? x + Math.log1p(Math.exp(-x)) : Math.log1p(Math.exp(x)));
    }

    public double friction(double speed) {

        double r = speed / REFERENCE_SPEED;
        return (f0 + (f1 + f2 * r) * r) * Math.max(0, Math.min(1, speed / STANDSTILL));
    }

    public double acceleration(double speed, double power, double volts, double load) {
        return accelPerVolt * (drive(speed, power, volts, load) - friction(speed));
    }

    //volts (power x battery) that hold this speed
    public double holdVolts(double speed, double load) {

        if (!(speed > 0)) return 0;
        double r = speed / REFERENCE_SPEED, f = Math.max(LEAST_FRICTION, f0 + (f1 + f2 * r) * r) / softness;
        return kv * speed + ks + load + softness * (f > 20 ? f : Math.log(Math.expm1(f)));
    }

    public boolean usable() {
        return accelPerVolt > 0 && kv > 0 && softness > 0 && f0 >= 0 && f1 >= 0 && f2 >= 0 && accelPerVolt < 1e6 && ks < 1e6 && f0 < 1e6 && f1 < 1e6 && f2 < 1e6;
    }

    public String describe() {
        return String.format(Locale.US, "accel %.0f/V, kv %.5f, ks %.2f V, friction %.2f + %.2f + %.2f V, softness %.2f, holds 1500 at %.2f V", accelPerVolt, kv, ks, f0, f1, f2, softness, holdVolts(1500, 0));
    }
}
