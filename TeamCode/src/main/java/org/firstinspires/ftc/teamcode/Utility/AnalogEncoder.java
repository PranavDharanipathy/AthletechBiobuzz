package org.firstinspires.ftc.teamcode.Utility;

import com.qualcomm.robotcore.hardware.AnalogInput;

public class AnalogEncoder extends Encoder {

    private final AnalogInput input;
    private final double ticksPerRev;
    private final double minVolts, maxVolts, deadbandTicks;

    private double lastFraction = Double.NaN, turns, held, lastHeld, lastTime = Double.NaN, velocity;
    private int offset;

    public AnalogEncoder(AnalogInput input, double ticksPerRev, double minVolts, double maxVolts, double deadbandTicks) {

        super(null);
        this.input = input;
        this.ticksPerRev = ticksPerRev;
        this.minVolts = minVolts;
        this.maxVolts = maxVolts;
        this.deadbandTicks = deadbandTicks;
    }

    public double getFraction() {

        double f = (input.getVoltage() - minVolts) / (maxVolts - minVolts);
        return f - Math.floor(f);
    }

    public double getVoltage() {
        return input.getVoltage();
    }

    @Override
    public void reset(int position) {

        lastFraction = getFraction();
        turns = 0;
        held = lastHeld = 0;
        lastTime = Double.NaN;
        velocity = 0;
        offset = position;
        resetVelocityFilter();
    }

    public void resetAbsolute(double homeVolts) {

        double homeFraction = (homeVolts - minVolts) / (maxVolts - minVolts);
        double fromHome = getFraction() - homeFraction;
        fromHome -= Math.floor(fromHome + 0.5);
        double ticks = fromHome * ticksPerRev * getDirection().getMultiplier();
        reset((int) Math.round(ticks));
    }

    //unwraps by taking the shorter way round, so the shaft must turn under half a rev between reads
    private void read() {

        double f = getFraction();
        if (Double.isNaN(lastFraction)) lastFraction = f;
        double step = f - lastFraction;
        if (step > 0.5) step -= 1;
        else if (step < -0.5) step += 1;
        turns += step;
        lastFraction = f;

        double ticks = turns * ticksPerRev;
        if (Math.abs(ticks - held) > deadbandTicks) held = ticks;

        double now = Clock.seconds();
        if (Double.isNaN(lastTime)) {

            lastTime = now;
            lastHeld = held;
        }
        else if (now - lastTime >= 0.005) {

            velocity = (held - lastHeld) / (now - lastTime);
            lastTime = now;
            lastHeld = held;
        }
    }

    @Override
    public int getCurrentPosition() {

        read();
        return (int) Math.round(held) * getDirection().getMultiplier() + offset;
    }

    @Override
    public double getInternalVelocity() {
        return velocity * getDirection().getMultiplier();
    }
}
