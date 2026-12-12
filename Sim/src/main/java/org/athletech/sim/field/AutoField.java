package org.athletech.sim.field;

import java.util.ArrayList;
import java.util.List;

//the floor an auto drives on: walls, the HIVE Structure, the 4 FLOWERS, the robot's outline; checks 1 auto's legs (docs/AUTOS.md, docs/FIELD.md)
public final class AutoField {

    public static final double WALL_LO = 1.42, WALL_HI = 142.58;
    //robot outline from the drive center: bash bar 9.72 front, 7.62 back (START sits back on the wall), 7.64 a side (AUTOS.md)
    public static final double FRONT = 9.72, REAR = 7.62, SIDE = 7.64;
    //the whole HIVE with its CELLS as the Pedro visualizer draws it (AUTOS.md)
    public static final double[] HIVE = {44, 46, 100, 98};
    //FLOWER bases: wall to face, 2.4 in each way of the center (FIELD.md)
    public static final String RED_ALLIANCE = "Red Alliance FLOWER", BLUE_ALLIANCE = "Blue Alliance FLOWER", AUDIENCE_SIDE = "Audience-Side FLOWER", SCORING_SIDE = "Scoring-Side FLOWER";
    public static final String[] FLOWER_NAMES = {RED_ALLIANCE, BLUE_ALLIANCE, AUDIENCE_SIDE, SCORING_SIDE};
    public static final double[][] FLOWERS = {
            {WALL_LO, 47 - 2.4, 3.8, 47 + 2.4},
            {137.7, 94.75 - 2.4, WALL_HI, 94.75 + 2.4},
            {94.475 - 2.4, WALL_LO, 94.475 + 2.4, 3.8},
            {46.75 - 2.4, 137.7, 46.75 + 2.4, WALL_HI}
    };
    //the middle of each FLOWER's face: what a FLOWER stage or touch pose is set from (FIELD.md)
    public static final double[][] FACES = {{3.8, 47}, {137.7, 94.75}, {94.475, 3.8}, {46.75, 137.7}};
    //measured drive: Pedro's forward velocity tuner (DrivetrainConstants), accel / decel from TunedConstants' drive autotune
    public static final double TOP_SPEED = 89.31, ACCEL = 150, DECEL = 170;
    public static final int SAMPLES = 400;
    //the deployed dropdown roller: 12.19 in ahead of the drive center, 13.7 in wide (AUTOS.md, Onshape Main 2026-11-12)
    public static final double ROLLER = 12.19, ROLLER_HALF = 6.85;

    //1 path: a line (controls null) or Pedro's cubic curve, heading turned linearly start to end; touch = the FLOWER it may push into
    public static final class Leg {

        public final String name;
        public final double[] from, controls, to;
        public final String touch;
        public final double speed;

        public Leg(String name, double[] from, double[] controls, double[] to, String touch, double speed) {

            this.name = name;
            this.from = from;
            this.controls = controls;
            this.to = to;
            this.touch = touch;
            this.speed = speed;
        }

        public double[] at(double t) {

            double x, y;
            if (controls == null) {
                x = from[0] + (to[0] - from[0]) * t;
                y = from[1] + (to[1] - from[1]) * t;
            }
            else {
                double u = 1 - t;
                x = u * u * u * from[0] + 3 * u * u * t * controls[0] + 3 * u * t * t * controls[2] + t * t * t * to[0];
                y = u * u * u * from[1] + 3 * u * u * t * controls[1] + 3 * u * t * t * controls[3] + t * t * t * to[1];
            }
            double turn = Math.IEEEremainder(to[2] - from[2], 360);
            return new double[] {x, y, from[2] + turn * t};
        }

        public double length() {

            double sum = 0;
            double[] last = at(0);
            for (int i = 1; i <= SAMPLES; i++) {
                double[] p = at(i / (double) SAMPLES);
                sum += Math.hypot(p[0] - last[0], p[1] - last[1]);
                last = p;
            }
            return sum;
        }

        //a trapezoid at the measured accel, decel and top speed (or the leg's own cap), from rest to rest
        public double seconds() {
            return AutoField.seconds(length(), speed);
        }
    }

    //d inches from rest to rest at the measured accel, decel and top speed (or a lower cap)
    public static double seconds(double d, double speed) {

        double v = Math.min(TOP_SPEED, speed), ramp = v * v / (2 * ACCEL) + v * v / (2 * DECEL);
        if (d >= ramp) return d / v + v / (2 * ACCEL) + v / (2 * DECEL);
        double peak = Math.sqrt(2 * d / (1 / ACCEL + 1 / DECEL));
        return peak / ACCEL + peak / DECEL;
    }

    public static double[] corner(double[] p, double forward, double left) {

        double h = Math.toRadians(p[2]);
        return new double[] {p[0] + forward * Math.cos(h) - left * Math.sin(h), p[1] + forward * Math.sin(h) + left * Math.cos(h)};
    }

    //points around the robot's outline every quarter inch
    public static List<double[]> outline(double[] p) {

        List<double[]> out = new ArrayList<>();
        double[][] c = {corner(p, FRONT, SIDE), corner(p, FRONT, -SIDE), corner(p, -REAR, -SIDE), corner(p, -REAR, SIDE)};
        for (int i = 0; i < 4; i++) {
            double[] a = c[i], b = c[(i + 1) % 4];
            int n = (int) Math.ceil(Math.hypot(b[0] - a[0], b[1] - a[1]) / 0.25);
            for (int k = 0; k < n; k++) out.add(new double[] {a[0] + (b[0] - a[0]) * k / n, a[1] + (b[1] - a[1]) * k / n});
        }
        return out;
    }

    //signed distance from a point to a box: negative inside
    public static double toBox(double[] q, double[] box) {

        double dx = Math.max(box[0] - q[0], q[0] - box[2]), dy = Math.max(box[1] - q[1], q[1] - box[3]);
        if (dx <= 0 && dy <= 0) return Math.max(dx, dy);
        return Math.hypot(Math.max(dx, 0), Math.max(dy, 0));
    }

    public static boolean inRobot(double[] p, double[] q) {

        double h = Math.toRadians(p[2]), dx = q[0] - p[0], dy = q[1] - p[1];
        double f = dx * Math.cos(h) + dy * Math.sin(h), l = -dx * Math.sin(h) + dy * Math.cos(h);
        return f <= FRONT && f >= -REAR && Math.abs(l) <= SIDE;
    }

    //clearance from the robot at pose p to a box: negative = overlap (a box corner inside the robot counts too)
    public static double clearance(double[] p, double[] box) {

        double min = Double.POSITIVE_INFINITY;
        for (double[] q : outline(p)) min = Math.min(min, toBox(q, box));
        double[][] corners = {{box[0], box[1]}, {box[2], box[1]}, {box[2], box[3]}, {box[0], box[3]}};
        for (double[] q : corners) {
            if (inRobot(p, q)) min = Math.min(min, -0.01);
        }
        return min;
    }

    //what is wrong with 1 leg: off the field, into the HIVE, into a FLOWER it was not sent to touch; and the closest it came
    public static final class Report {

        public final List<String> faults = new ArrayList<>();
        //a touch leg: where along it the roller meets its FLOWER and stalls (1 = it never does: the robot reaches the target)
        public double stall = 1;
        public double hive = Double.POSITIVE_INFINITY, flower = Double.POSITIVE_INFINITY, wall = Double.POSITIVE_INFINITY;
    }

    public static Report check(Leg leg) {

        Report r = new Report();
        double[] target = null;
        for (int f = 0; f < FLOWERS.length; f++) {
            if (FLOWER_NAMES[f].equals(leg.touch)) target = FLOWERS[f];
        }
        for (int i = 0; i <= SAMPLES; i++) {
            double[] p = leg.at(i / (double) SAMPLES);
            //a touch leg ends where the roller meets its FLOWER: the drive stalls there and holds (drive.approach)
            if (target != null && toBox(corner(p, ROLLER, 0), target) <= 0 || target != null && (toBox(corner(p, ROLLER, ROLLER_HALF), target) <= 0 || toBox(corner(p, ROLLER, -ROLLER_HALF), target) <= 0)) {
                r.stall = i / (double) SAMPLES;
                break;
            }
            for (double[] q : outline(p)) r.wall = Math.min(r.wall, Math.min(Math.min(q[0] - WALL_LO, WALL_HI - q[0]), Math.min(q[1] - WALL_LO, WALL_HI - q[1])));
            r.hive = Math.min(r.hive, clearance(p, HIVE));
            for (int f = 0; f < FLOWERS.length; f++) {
                if (!FLOWER_NAMES[f].equals(leg.touch)) r.flower = Math.min(r.flower, clearance(p, FLOWERS[f]));
            }
        }
        if (r.wall < -0.05) r.faults.add(String.format(java.util.Locale.US, "%s leaves the field by %.2f in", leg.name, -r.wall));
        if (r.hive < 0) r.faults.add(String.format(java.util.Locale.US, "%s drives into the HIVE (%.2f in deep)", leg.name, -r.hive));
        if (r.flower < 0) r.faults.add(String.format(java.util.Locale.US, "%s hits a FLOWER it was not sent to (%.2f in deep)", leg.name, -r.flower));
        return r;
    }

    //red seen from blue: the field turned half a turn about its center, then shifted by how far the landmark the pose belongs to sits
    //off its own half-turn (the CAD's FLOWERS are not placed exactly half a turn apart)
    public static double[] mirror(double[] red, double[] shift) {

        double[] out = new double[red.length];
        for (int i = 0; i + 1 < red.length; i += red.length == 3 ? 3 : 2) {
            out[i] = 144 - red[i] + shift[0];
            out[i + 1] = 144 - red[i + 1] + shift[1];
        }
        if (red.length == 3) out[2] = Math.IEEEremainder(red[2] + 180, 360);
        return out;
    }

    //the landmark shift: blue's FLOWER minus red's FLOWER turned half a turn
    public static double[] shift(String red, String blue) {

        double[] r = center(red), b = center(blue);
        return new double[] {b[0] - (144 - r[0]), b[1] - (144 - r[1])};
    }

    static double[] center(String flower) {

        for (int f = 0; f < FLOWERS.length; f++) {
            if (FLOWER_NAMES[f].equals(flower)) return FACES[f];
        }
        throw new IllegalArgumentException(flower);
    }

    //how far blue sits from red's mirror: the worst point, inches
    public static double drift(double[] red, double[] blue, double[] shift) {

        double[] m = mirror(red, shift);
        double worst = 0;
        for (int i = 0; i + 1 < red.length; i += red.length == 3 ? 3 : 2) worst = Math.max(worst, Math.hypot(m[i] - blue[i], m[i + 1] - blue[i + 1]));
        return worst;
    }

    private AutoField() {}
}
