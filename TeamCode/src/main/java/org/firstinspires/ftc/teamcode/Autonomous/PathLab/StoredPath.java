package org.firstinspires.ftc.teamcode.Autonomous.PathLab;

//1 auto made in Huxstr Path Lab, as plain values: start pose, legs, waits and actions in order (docs/AUTOS.md "Path Lab").
//No parsing and no files on the Control Hub: the classes in Stored/ are generated Java, so a path loads with the OpMode, offline.
//Pure Java (no Pedro, no SDK) so the Sim compiles it too and checks every stored path against the field (StoredPathTest).
public final class StoredPath {

    public static final String LINEAR = "linear", CONSTANT = "constant", TANGENT = "tangent", REVERSE = "reverse";
    public static final String[] ACTIONS = {"rampUp", "shoot", "shootHere", "intake", "intakeStop", "deploy", "retract"};
    //each action's seconds in the time estimate when its step gives none (Huxstr Path Lab's table: shoot = feed 2 + settle 0.15)
    public static final double[] ACTION_SECONDS = {0, 2.15, 4, 0, 0, 0, 0};

    //1 step: a leg (to != null), a wait (seconds, no action), or an action (action != null, seconds = its own time or NaN)
    public static final class Step {

        public final String name, heading, touch, action;
        //controls {x1, y1, x2, y2, ...} (empty for a line); to {x, y, heading deg}: the heading the leg ends on
        public final double[] controls, to;
        public final double speed, seconds;

        Step(String name, double[] controls, double[] to, String heading, double speed, String touch, String action, double seconds) {

            this.name = name;
            this.controls = controls;
            this.to = to;
            this.heading = heading;
            this.speed = speed;
            this.touch = touch;
            this.action = action;
            this.seconds = seconds;
        }

        public boolean isLeg() {
            return to != null;
        }

        public boolean isWait() {
            return to == null && action == null;
        }
    }

    public static Step leg(String name, double[] controls, double[] to, String heading, double speed, String touch) {
        return new Step(name, controls, to, heading, speed, touch, null, Double.NaN);
    }

    public static Step waitFor(double seconds) {
        return new Step("", null, null, null, 0, null, null, seconds);
    }

    public static Step act(String action, double seconds) {
        return new Step(action, null, null, null, 0, null, action, seconds);
    }

    public final String id, name, alliance;
    public final double[] start;
    public final double limit;
    public final Step[] steps;
    //the planner's own numbers: seconds, closest HIVE, FLOWER and wall (in)
    public final double[] planned;
    //the robot model the planner used: front, rear, side, roller, roller half width, top speed, accel, decel
    public final double[] model;

    public StoredPath(String id, String name, String alliance, double[] start, double limit, Step[] steps, double[] planned, double[] model) {

        this.id = id;
        this.name = name;
        this.alliance = alliance;
        this.start = start;
        this.limit = limit;
        this.steps = steps;
        this.planned = planned;
        this.model = model;
    }

    public boolean shoots() {

        for (Step s : steps) {
            if (s.action != null && s.action.startsWith("shoot")) return true;
        }
        return false;
    }

    public static StoredPath find(StoredPath[] all, String id) {

        for (StoredPath p : all) {
            if (p.id.equals(id)) return p;
        }
        return all.length > 0 ? all[0] : null;
    }
}
