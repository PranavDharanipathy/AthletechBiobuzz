package org.athletech.sim.field;

import org.firstinspires.ftc.teamcode.Autonomous.PathLab.StoredPath;

import java.util.ArrayList;
import java.util.List;

//a Huxstr Path Lab path (TeamCode Autonomous/PathLab) on AutoField's floor: any Bezier order and Pedro's 4 heading modes, the same
//400 samples, outline, clearances, touch stall and time model as AutoField, so its numbers can be held against the planner's own
public final class StoredPathField {

    //1 leg as poses along t: the start (the last leg's end, or where a touch stalled), controls, end, heading mode
    public static final class Shape {

        public final double[][] points;
        public final String heading, touch;
        public final double h0, h1, speed;
        public double stall = 1;

        Shape(double[][] points, String heading, double h0, double h1, double speed, String touch) {

            this.points = points;
            this.heading = heading;
            this.h0 = h0;
            this.h1 = h1;
            this.speed = speed;
            this.touch = touch;
        }

        public double[] at(double t) {

            double[] p = bez(points, t);
            double h;
            if (StoredPath.CONSTANT.equals(heading)) h = h1;
            else if (StoredPath.TANGENT.equals(heading)) h = tangent(points, t);
            else if (StoredPath.REVERSE.equals(heading)) h = Math.IEEEremainder(tangent(points, t) + 180, 360);
            else h = h0 + Math.IEEEremainder(h1 - h0, 360) * t;
            return new double[] {p[0], p[1], h};
        }

        public double length() {

            double sum = 0;
            double[] last = at(0);
            for (int i = 1; i <= AutoField.SAMPLES; i++) {
                double[] p = at(i / (double) AutoField.SAMPLES);
                sum += Math.hypot(p[0] - last[0], p[1] - last[1]);
                last = p;
            }
            return sum;
        }
    }

    static double[] bez(double[][] pts, double t) {

        if (pts.length == 2) return new double[] {pts[0][0] + (pts[1][0] - pts[0][0]) * t, pts[0][1] + (pts[1][1] - pts[0][1]) * t};
        double[][] p = new double[pts.length][];
        for (int i = 0; i < pts.length; i++) p[i] = new double[] {pts[i][0], pts[i][1]};
        for (int n = p.length - 1; n > 0; n--) {
            for (int i = 0; i < n; i++) p[i] = new double[] {p[i][0] + (p[i + 1][0] - p[i][0]) * t, p[i][1] + (p[i + 1][1] - p[i][1]) * t};
        }
        return p[0];
    }

    static double tangent(double[][] pts, double t) {

        int n = pts.length - 1;
        double[][] d = new double[n][];
        for (int i = 0; i < n; i++) d[i] = new double[] {pts[i + 1][0] - pts[i][0], pts[i + 1][1] - pts[i][1]};
        double[] v = n == 1 ? d[0] : bez(d, t);
        if (Math.hypot(v[0], v[1]) < 1e-9) v = new double[] {pts[n][0] - pts[0][0], pts[n][1] - pts[0][1]};
        return Math.toDegrees(Math.atan2(v[1], v[0]));
    }

    static double[] flower(String key) {

        if (key == null) return null;
        String[] keys = {"red", "blue", "audience", "scoring"};
        for (int f = 0; f < keys.length; f++) {
            if (keys[f].equals(key)) return AutoField.FLOWERS[f];
        }
        throw new IllegalArgumentException("unknown FLOWER " + key);
    }

    //every leg of a stored path, each starting where the last one ended (or stalled on its FLOWER)
    public static List<Shape> legs(StoredPath path) {

        List<Shape> out = new ArrayList<>();
        double[] at = path.start.clone();
        for (StoredPath.Step s : path.steps) {
            if (!s.isLeg()) continue;
            double[][] pts = new double[s.controls.length / 2 + 2][];
            pts[0] = new double[] {at[0], at[1]};
            for (int i = 0; i < s.controls.length / 2; i++) pts[i + 1] = new double[] {s.controls[2 * i], s.controls[2 * i + 1]};
            pts[pts.length - 1] = new double[] {s.to[0], s.to[1]};
            Shape leg = new Shape(pts, s.heading, at[2], s.to[2], s.speed, s.touch);
            double[] target = flower(s.touch);
            for (int i = 0; target != null && i <= AutoField.SAMPLES; i++) {
                double[] p = leg.at(i / (double) AutoField.SAMPLES);
                if (AutoField.toBox(AutoField.corner(p, AutoField.ROLLER, 0), target) <= 0 || AutoField.toBox(AutoField.corner(p, AutoField.ROLLER, AutoField.ROLLER_HALF), target) <= 0 || AutoField.toBox(AutoField.corner(p, AutoField.ROLLER, -AutoField.ROLLER_HALF), target) <= 0) {
                    leg.stall = i / (double) AutoField.SAMPLES;
                    break;
                }
            }
            out.add(leg);
            at = leg.stall < 1 ? leg.at(leg.stall) : new double[] {s.to[0], s.to[1], s.to[2]};
        }
        return out;
    }

    //what AutoField.check finds on 1 leg; faults name it by its number
    public static AutoField.Report check(Shape leg, int number) {

        AutoField.Report r = new AutoField.Report();
        double[] target = flower(leg.touch);
        for (int i = 0; i <= AutoField.SAMPLES; i++) {
            if (target != null && i / (double) AutoField.SAMPLES >= leg.stall) {
                r.stall = leg.stall;
                break;
            }
            double[] p = leg.at(i / (double) AutoField.SAMPLES);
            for (double[] q : AutoField.outline(p)) r.wall = Math.min(r.wall, Math.min(Math.min(q[0] - AutoField.WALL_LO, AutoField.WALL_HI - q[0]), Math.min(q[1] - AutoField.WALL_LO, AutoField.WALL_HI - q[1])));
            r.hive = Math.min(r.hive, AutoField.clearance(p, AutoField.HIVE));
            for (double[] f : AutoField.FLOWERS) {
                if (f != target) r.flower = Math.min(r.flower, AutoField.clearance(p, f));
            }
        }
        if (r.wall < -0.05) r.faults.add(String.format(java.util.Locale.US, "leg %d leaves the field by %.2f in", number, -r.wall));
        if (r.hive < 0) r.faults.add(String.format(java.util.Locale.US, "leg %d drives into the HIVE (%.2f in deep)", number, -r.hive));
        if (r.flower < 0) r.faults.add(String.format(java.util.Locale.US, "leg %d hits a FLOWER it was not sent to (%.2f in deep)", number, -r.flower));
        return r;
    }

    //the whole path: {seconds, closest HIVE, FLOWER, wall}, faults added to the list; the same time model as the planner
    public static double[] measure(StoredPath path, List<String> faults) {

        double seconds = 0, hive = Double.POSITIVE_INFINITY, flower = Double.POSITIVE_INFINITY, wall = Double.POSITIVE_INFINITY;
        List<Shape> legs = legs(path);
        int li = 0;
        for (StoredPath.Step s : path.steps) {
            if (s.isWait()) seconds += Math.max(0, s.seconds);
            else if (!s.isLeg()) seconds += s.seconds == s.seconds ? s.seconds : actionSeconds(s.action);
            else {
                Shape leg = legs.get(li++);
                AutoField.Report r = check(leg, li);
                faults.addAll(r.faults);
                double len = leg.length();
                seconds += leg.touch != null ? r.stall * len / leg.speed : AutoField.seconds(len, leg.speed);
                hive = Math.min(hive, r.hive);
                flower = Math.min(flower, r.flower);
                wall = Math.min(wall, r.wall);
            }
        }
        if (seconds > path.limit) faults.add(String.format(java.util.Locale.US, "over the auto time: %.2f s > %.1f s", seconds, path.limit));
        return new double[] {seconds, hive, flower, wall};
    }

    static double actionSeconds(String action) {

        for (int i = 0; i < StoredPath.ACTIONS.length; i++) {
            if (StoredPath.ACTIONS[i].equals(action)) return StoredPath.ACTION_SECONDS[i];
        }
        throw new IllegalArgumentException("unknown action " + action);
    }

    private StoredPathField() {}
}
