package org.firstinspires.ftc.teamcode.Systems.Intake;

public class IntakeEncoderCheck {

    private final double minPower, seconds;
    private double since = Double.NaN;
    private boolean dead;

    public IntakeEncoderCheck(double minPower, double seconds) {

        this.minPower = minPower;
        this.seconds = seconds;
    }

    public boolean update(double now, double power, double velocity) {

        if (dead) return true;
        if (Math.abs(power) >= minPower && Math.abs(velocity) < 1) {
            if (Double.isNaN(since)) since = now;
            if (now - since >= seconds) dead = true;
        }
        else since = Double.NaN;
        return dead;
    }

    public boolean isDead() {
        return dead;
    }
}
