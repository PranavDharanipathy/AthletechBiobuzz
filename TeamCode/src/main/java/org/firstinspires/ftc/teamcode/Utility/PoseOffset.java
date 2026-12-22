package org.firstinspires.ftc.teamcode.Utility;

//field pose = the Pinpoint's own pose rotated by dTheta and shifted. A relocalization only moves this, so it can't be half lost (SoftPoseLocalizer)
public final class PoseOffset {

    private double dTheta, cos = 1, sin, tx, ty;

    public void clear() {

        dTheta = 0;
        cos = 1;
        sin = 0;
        tx = 0;
        ty = 0;
    }

    //after this, the raw pose (rx, ry, rh) maps exactly to the field pose (fx, fy, fh)
    public void set(double rx, double ry, double rh, double fx, double fy, double fh) {

        dTheta = fh - rh;
        cos = Math.cos(dTheta);
        sin = Math.sin(dTheta);
        tx = fx - (cos * rx - sin * ry);
        ty = fy - (sin * rx + cos * ry);
    }

    public void shift(double dx, double dy) {

        tx += dx;
        ty += dy;
    }

    public double x(double rx, double ry) {
        return cos * rx - sin * ry + tx;
    }

    public double y(double rx, double ry) {
        return sin * rx + cos * ry + ty;
    }

    public double heading(double rh) {
        return rh + dTheta;
    }

    //velocities only rotate
    public double vx(double vx, double vy) {
        return cos * vx - sin * vy;
    }

    public double vy(double vx, double vy) {
        return sin * vx + cos * vy;
    }

    public double dTheta() {
        return dTheta;
    }
}
