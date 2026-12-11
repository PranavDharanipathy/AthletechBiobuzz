package org.firstinspires.ftc.teamcode.Systems.Turret;

//the ELC Encoder V2's analog output: absolute shaft angle (0..max volts = 0..360 deg) on the 18T shaft, 4 turns per turret turn, so it
//pins the turret within each 90 deg. At INIT the turret is within +-45 deg of forward even by eye: that makes home exact every run
public final class TurretAbsolute {

    public static final double SHAFT_TURNS_PER_TURRET_TURN = 4;

    //turret degrees from forward at INIT, in (-45, 45]
    public static double turretDegrees(double volts, double maxVolts, double frontVolts, double sign) {

        double shaft = sign * (volts - frontVolts) / maxVolts * 360;
        return Math.IEEEremainder(shaft, 360) / SHAFT_TURNS_PER_TURRET_TURN;
    }

    //calibration: follows the analog shaft angle (unwrapped) against the quadrature count while the turret is jogged, then fits
    //shaft = k * ticks + b. k's sign is the analog's direction; |k| should be 360 / encoder CPR
    public static final class Tracker {

        private double last = Double.NaN, unwrapped, n, st, ss, stt, sts;

        public void update(double volts, double maxVolts, double ticks) {

            if (!(maxVolts > 0) || volts != volts || ticks != ticks) return; //exact ok: NaN test
            double deg = volts / maxVolts * 360;
            if (last == last) unwrapped += Math.IEEEremainder(deg - last, 360); //exact ok: NaN test
            else unwrapped = deg;
            last = deg;
            n++;
            st += ticks;
            ss += unwrapped;
            stt += ticks * ticks;
            sts += ticks * unwrapped;
        }

        public double slope() {

            double d = n * stt - st * st;
            return n >= 20 && d > 0 ? (n * sts - st * ss) / d : Double.NaN;
        }

        public double frontVolts(double frontTicks, double maxVolts) {

            double k = slope();
            if (k != k) return Double.NaN; //exact ok: NaN test
            double b = (ss - k * st) / n, shaft = k * frontTicks + b;
            double wrapped = shaft - 360 * Math.floor(shaft / 360);
            return wrapped / 360 * maxVolts;
        }

        public double samples() {
            return n;
        }
    }
}
