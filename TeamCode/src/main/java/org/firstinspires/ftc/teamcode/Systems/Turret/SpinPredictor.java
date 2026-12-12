package org.firstinspires.ftc.teamcode.Systems.Turret;

//the robot's spin follows the drive's turn command after a delay, then a first-order lag (fitted on 3 TeleOps 2028-06-11/12: 0.06 s,
//0.13 s, 300-375 deg/s at full turn). The turret moves ~0.1 s after it's told, so it aims from where the stick says the robot will be
public final class SpinPredictor {

    private static final int SIZE = 64;
    private final double[] times = new double[SIZE], commands = new double[SIZE];
    private int head, count;

    public double headingChange, futureOmega;

    public void record(double t, double command) {

        //same sample again (read twice in a loop): no duplicate
        if (count > 0 && t <= times[head]) {
            commands[head] = command;
            return;
        }
        head = (head + 1) % SIZE;
        times[head] = t;
        commands[head] = command;
        if (count < SIZE) count++;
    }

    public void reset() {
        count = 0;
    }

    public boolean has(double t, double maxAgeSeconds) {
        return count > 0 && t - times[head] <= maxAgeSeconds;
    }

    private double commandAt(double t) {

        for (int k = 0; k < count; k++) {
            int i = (head - k + SIZE) % SIZE;
            if (times[i] <= t) return commands[i];
        }
        return commands[(head - count + 1 + SIZE) % SIZE];
    }

    //rad and rad/s: heading change over the next lookahead s and the spin then, from the measured spin now
    public void predict(double t, double omegaNow, double lookahead, double fullSpin, double tau, double delay) {

        int steps = 8;
        double dt = lookahead / steps, w = omegaNow, change = 0, decay = 1 - Math.exp(-dt / tau);
        for (int s = 0; s < steps; s++) {
            w += (fullSpin * commandAt(t + s * dt - delay) - w) * decay;
            change += w * dt;
        }
        headingChange = change;
        futureOmega = w;
    }
}
