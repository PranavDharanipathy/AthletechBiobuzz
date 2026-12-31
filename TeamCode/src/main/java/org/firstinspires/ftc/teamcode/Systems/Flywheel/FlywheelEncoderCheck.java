package org.firstinspires.ftc.teamcode.Systems.Flywheel;

public class FlywheelEncoderCheck {

    public double maxDrop, stillReading, pushedPower, pushedSeconds, backShare, backSeconds;
    private double last = Double.NaN, lastTime = Double.NaN, pushedSince = Double.NaN, backSince = Double.NaN;
    private boolean dead;
    public int deaths;

    public FlywheelEncoderCheck(double maxDrop, double stillReading, double pushedPower, double pushedSeconds, double backShare, double backSeconds) {

        this.maxDrop = maxDrop;
        this.stillReading = stillReading;
        this.pushedPower = pushedPower;
        this.pushedSeconds = pushedSeconds;
        this.backShare = backShare;
        this.backSeconds = backSeconds;
    }

    public boolean update(double now, double reading, double power, double target) {

        double dt = now - lastTime;
        boolean zero = Math.abs(reading) < stillReading;
        if (!dead) {
            //the wheel only coasts down (~100 ticks/s^2): flying speed to ~0 within one reading is the sensor, not the wheel
            if (target != 0 && zero && Math.abs(last) > maxDrop && dt > 0 && dt < 0.25) die();
            if (zero && Math.abs(power) >= pushedPower) {
                if (Double.isNaN(pushedSince)) pushedSince = now;
                if (now - pushedSince >= pushedSeconds) die();
            }
            else pushedSince = Double.NaN;
        }
        else if (target != 0 && Math.abs(reading - target) <= backShare * Math.abs(target)) {
            if (Double.isNaN(backSince)) backSince = now;
            if (now - backSince >= backSeconds) dead = false;
        }
        else backSince = Double.NaN;
        last = reading;
        lastTime = now;
        return dead;
    }

    private void die() {

        dead = true;
        deaths++;
        pushedSince = Double.NaN;
        backSince = Double.NaN;
    }

    //forgets what it saw
    public void again() {

        dead = false;
        pushedSince = Double.NaN;
        backSince = Double.NaN;
    }

    public boolean isDead() {
        return dead;
    }
}
