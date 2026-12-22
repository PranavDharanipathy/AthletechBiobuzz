package org.athletech.sim.undeterminables;

import org.athletech.sim.utility.Rng;

public final class OdometryErrorModel {

    public static final class Params {
        private final double scaleStd;
        private final double slipStdPerSqrtM;
        private final double gyroBiasStdDps;
        private final double gyroNoiseDegPerSqrtS;
        private final double gyroScaleStd;
        private final double visionStdM;
        private final double visionIntervalS;
        private final double podLeakStd;

        public Params(double scaleStd, double slipStdPerSqrtM, double gyroBiasStdDps, double gyroNoiseDegPerSqrtS, double gyroScaleStd, double visionStdM, double visionIntervalS) {
            this(scaleStd, slipStdPerSqrtM, gyroBiasStdDps, gyroNoiseDegPerSqrtS, gyroScaleStd, visionStdM, visionIntervalS, 0);
        }

        public Params(double scaleStd, double slipStdPerSqrtM, double gyroBiasStdDps, double gyroNoiseDegPerSqrtS, double gyroScaleStd, double visionStdM, double visionIntervalS, double podLeakStd) {

            this.scaleStd = scaleStd;
            this.slipStdPerSqrtM = slipStdPerSqrtM;
            this.gyroBiasStdDps = gyroBiasStdDps;
            this.gyroNoiseDegPerSqrtS = gyroNoiseDegPerSqrtS;
            this.gyroScaleStd = gyroScaleStd;
            this.visionStdM = visionStdM;
            this.visionIntervalS = visionIntervalS;
            this.podLeakStd = podLeakStd;
        }

        public double scaleStd() { return scaleStd; }
        public double slipStdPerSqrtM() { return slipStdPerSqrtM; }
        public double gyroBiasStdDps() { return gyroBiasStdDps; }
        public double gyroNoiseDegPerSqrtS() { return gyroNoiseDegPerSqrtS; }
        public double gyroScaleStd() { return gyroScaleStd; }
        public double visionStdM() { return visionStdM; }
        public double visionIntervalS() { return visionIntervalS; }
        public double podLeakStd() { return podLeakStd; }

        @Override
        public boolean equals(Object other) {

            if (this == other) return true;
            if (!(other instanceof Params)) return false;
            Params o = (Params) other;
            return Double.compare(scaleStd, o.scaleStd) == 0 && Double.compare(slipStdPerSqrtM, o.slipStdPerSqrtM) == 0 && Double.compare(gyroBiasStdDps, o.gyroBiasStdDps) == 0 && Double.compare(gyroNoiseDegPerSqrtS, o.gyroNoiseDegPerSqrtS) == 0 && Double.compare(gyroScaleStd, o.gyroScaleStd) == 0 && Double.compare(visionStdM, o.visionStdM) == 0 && Double.compare(visionIntervalS, o.visionIntervalS) == 0 && Double.compare(podLeakStd, o.podLeakStd) == 0;
        }

        @Override
        public int hashCode() {
            return java.util.Objects.hash(scaleStd, slipStdPerSqrtM, gyroBiasStdDps, gyroNoiseDegPerSqrtS, gyroScaleStd, visionStdM, visionIntervalS, podLeakStd);
        }

        @Override
        public String toString() {
            return "Params[scaleStd=" + scaleStd + ", slipStdPerSqrtM=" + slipStdPerSqrtM + ", gyroBiasStdDps=" + gyroBiasStdDps + ", gyroNoiseDegPerSqrtS=" + gyroNoiseDegPerSqrtS + ", gyroScaleStd=" + gyroScaleStd + ", visionStdM=" + visionStdM + ", visionIntervalS=" + visionIntervalS + ", podLeakStd=" + podLeakStd + "]";
        }
    }

    private final Params p;
    private final Rng rng;
    private final double scaleF, scaleL, biasRadPerS, gyroScale, leakF, leakL;
    private double estX, estY, estH;
    private double sinceFix;

    public OdometryErrorModel(Params p, Rng rng, double x, double y, double heading) {

        this.p = p;
        this.rng = rng;
        this.scaleF = rng.gaussian(0, nz(p.scaleStd()));
        this.scaleL = rng.gaussian(0, nz(p.scaleStd()));
        this.biasRadPerS = Math.toRadians(rng.gaussian(0, nz(p.gyroBiasStdDps())));
        this.gyroScale = rng.gaussian(0, nz(p.gyroScaleStd()));
        //a pod a little off square reads some of the other direction
        this.leakF = p.podLeakStd() > 0 ? rng.gaussian(0, p.podLeakStd()) : 0;
        this.leakL = p.podLeakStd() > 0 ? rng.gaussian(0, p.podLeakStd()) : 0;
        estX = x;
        estY = y;
        estH = heading;
    }

    private static double nz(double v) {
        return Double.isNaN(v) ? 0 : v;
    }

    public void step(double dForward, double dLeft, double dYaw, double dt, double trueX, double trueY, double trueH) {

        double yaw = dYaw * (1 + gyroScale) + biasRadPerS * dt + Math.toRadians(nz(p.gyroNoiseDegPerSqrtS())) * Math.sqrt(dt) * rng.gaussian();
        double f = dForward * (1 + scaleF) + nz(p.slipStdPerSqrtM()) * Math.sqrt(Math.abs(dForward)) * rng.gaussian() + leakL * dLeft;
        double l = dLeft * (1 + scaleL) + nz(p.slipStdPerSqrtM()) * Math.sqrt(Math.abs(dLeft)) * rng.gaussian() + leakF * dForward;
        double mid = estH + yaw / 2;
        estX += f * Math.cos(mid) - l * Math.sin(mid);
        estY += f * Math.sin(mid) + l * Math.cos(mid);
        estH += yaw;
        sinceFix += dt;
        if (p.visionIntervalS() > 0 && !Double.isNaN(p.visionStdM()) && sinceFix >= p.visionIntervalS()) {
            estX = trueX + rng.gaussian(0, p.visionStdM());
            estY = trueY + rng.gaussian(0, p.visionStdM());
            estH = trueH;
            sinceFix = 0;
        }
    }

    public double estX() { return estX; }
    public double estY() { return estY; }
    public double estHeading() { return estH; }
}
