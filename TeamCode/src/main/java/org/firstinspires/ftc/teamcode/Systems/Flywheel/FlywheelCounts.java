package org.firstinspires.ftc.teamcode.Systems.Flywheel;

//both encoders' counts against where the wheel must be. An encoder whose count makes a move the wheel can't (hub reset, lost
//connection, skipped or missing counts) is left out until it moves with the wheel again
public final class FlywheelCounts {

    //wheel ticks a count
    public double step = 2;
    private static final double AGREE_SECONDS = 0.1, RETURN_SECONDS = 0.3;
    private static final double OFFSET_SECONDS = 0.3;

    private final boolean[] in = new boolean[2];
    private final double[] offset = new double[2], miss = new double[2], anchorTime = new double[2], anchorCount = new double[2], anchorPosition = new double[2];
    private double lastTime;

    //encoders in the last answer
    public int used, rejected;
    //the speed both counts insist on when neither fits the model any more, NaN otherwise
    public double insisted = Double.NaN;

    public void start(double time, double first, double second, double position) {

        lastTime = time;
        begin(0, first, position);
        begin(1, second, position);
        insisted = Double.NaN;
    }

    private void begin(int k, double count, double position) {

        in[k] = count == count; //exact ok: NaN test
        offset[k] = count - position;
    }

    public boolean uses(int k) {
        return in[k];
    }

    //count - position, NaN when no encoder can be believed. room: how far off a healthy one can be
    public double update(double time, double first, double second, double position, double room) {

        double dt = time - lastTime;
        lastTime = time;
        insisted = Double.NaN;
        check(0, time, first, position, room);
        check(1, time, second, position, room);
        //lost counts only ever read low, so the higher one is the wheel
        if (in[0] && in[1] && Math.abs(miss[0] - miss[1]) > 3 * step) leave(miss[0] < miss[1] ? 0 : 1, time, miss[0] < miss[1] ? first : second, position);
        used = (in[0] ? 1 : 0) + (in[1] ? 1 : 0);
        if (used == 2) {
            double mean = 0.5 * (miss[0] + miss[1]), share = Math.min(1, dt / OFFSET_SECONDS);
            //the two belts creep a little
            offset[0] += share * (miss[0] - mean);
            offset[1] += share * (miss[1] - mean);
            return mean;
        }
        if (used == 1) return in[0] ? miss[0] : miss[1];
        //one that left a moment ago can't say anything yet, and alone the other one (dead: speed 0) would decide
        for (int k = 0; k < 2; k++) if (anchorCount[k] == anchorCount[k] && time - anchorTime[k] < AGREE_SECONDS) return Double.NaN; //exact ok: NaN test
        double a = insists(0, time, first), b = insists(1, time, second);
        if (a == a || b == b) insisted = !(b == b) || a > b ? a : b;
        return Double.NaN;
    }

    private void check(int k, double time, double count, double position, double room) {

        if (!(Math.abs(count) < 1e9)) {
            if (in[k]) leave(k, time, Double.NaN, position);
            anchorCount[k] = Double.NaN;
            return;
        }
        miss[k] = count - offset[k] - position;
        if (in[k]) {
            if (Math.abs(miss[k]) > room) leave(k, time, count, position);
            return;
        }
        if (!(anchorCount[k] == anchorCount[k])) {
            leave(k, time, count, position);
            return;
        }
        boolean alone = !in[1 - k];
        double moved = count - anchorCount[k], wheel = position - anchorPosition[k];
        //standing still says nothing about an encoder
        if (Math.abs(miss[k]) <= 2 * step && alone) in[k] = true;
        else if (Math.abs(moved - wheel) > Math.min(room, 4 * step)) {
            if (!alone || time - anchorTime[k] > 2 * AGREE_SECONDS) leave(k, time, count, position);
        }
        else if (time - anchorTime[k] >= (alone ? AGREE_SECONDS : RETURN_SECONDS) && (alone || wheel > 20 * step)) {
            in[k] = true;
            offset[k] = count - position;
            miss[k] = 0;
        }
    }

    private void leave(int k, double time, double count, double position) {

        if (in[k]) rejected++;
        in[k] = false;
        anchorTime[k] = time;
        anchorCount[k] = count;
        anchorPosition[k] = position;
    }

    private double insists(int k, double time, double count) {

        double span = time - anchorTime[k];
        return span >= AGREE_SECONDS ? (count - anchorCount[k]) / span : Double.NaN;
    }
}
