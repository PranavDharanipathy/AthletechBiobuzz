package org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent;

import org.firstinspires.ftc.teamcode.Utility.MathUtil;

public final class FlywheelModelCheck {

    public final FlywheelPlant plant;
    public double predicted = Double.NaN, residual = Double.NaN, residualRms = Double.NaN, modelAccel = Double.NaN;
    public double quietRms = Double.NaN, burstRms = Double.NaN;
    private double lastTime = Double.NaN, lastSpeed, lastVolts, sq, n, quietSq, quietN, burstSq, burstN;

    public FlywheelModelCheck(FlywheelPlant plant) {
        this.plant = plant;
    }

    public void update(double now, double volts, double rawSpeed, boolean ballPossible) {

        if (!MathUtil.isFinite(rawSpeed) || !MathUtil.isFinite(volts)) return;
        if (MathUtil.isFinite(lastTime) && now > lastTime && now - lastTime < 0.3) {
            double dt = now - lastTime;
            modelAccel = plant.acceleration(lastSpeed, lastVolts);
            predicted = lastSpeed + modelAccel * dt;
            residual = rawSpeed - predicted;
            sq += residual * residual;
            n++;
            residualRms = Math.sqrt(sq / n);
            if (ballPossible) {
                burstSq += residual * residual;
                burstN++;
                burstRms = Math.sqrt(burstSq / burstN);
            }
            else {
                quietSq += residual * residual;
                quietN++;
                quietRms = Math.sqrt(quietSq / quietN);
            }
        }
        lastTime = now;
        lastSpeed = rawSpeed;
        lastVolts = volts;
    }
}
