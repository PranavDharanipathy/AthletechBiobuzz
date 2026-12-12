package org.firstinspires.ftc.teamcode.Autonomous.PathLab.Stored;

import org.firstinspires.ftc.teamcode.Autonomous.PathLab.StoredPath;

//made by Huxstr Path Lab from docs/autos/paths/red_2_tip_flowers.json: change it there or in Path Lab, then export again
//(node tools/ftc_path.mjs export <file> in Huxstr writes this class and lists it in StoredPaths)
public final class Red2TipFlowersPath {

    public static final StoredPath PATH = new StoredPath("red_2_tip_flowers", "Red 2 Tip Flowers", "red", new double[] {59.25, 9.04, 90}, 29.5,
            new StoredPath.Step[] {
                    StoredPath.act("rampUp", Double.NaN),
                    StoredPath.act("shoot", Double.NaN),
                    StoredPath.act("intake", Double.NaN),
                    StoredPath.leg("to the alliance FLOWER", new double[] {48, 24, 24, 40}, new double[] {20.47, 48, 180}, "linear", 89.31, null),
                    StoredPath.act("deploy", Double.NaN),
                    StoredPath.waitFor(0.4),
                    StoredPath.leg("into the alliance FLOWER", new double[] {}, new double[] {12.49, 48, 180}, "linear", 6, "red"),
                    StoredPath.waitFor(1.2),
                    StoredPath.leg("back from the alliance FLOWER", new double[] {}, new double[] {20.47, 48, 180}, "linear", 6, null),
                    StoredPath.act("retract", Double.NaN),
                    StoredPath.leg("to the side FLOWER", new double[] {24, 116, 40, 108}, new double[] {48.75, 122.03, 90}, "linear", 89.31, null),
                    StoredPath.act("deploy", Double.NaN),
                    StoredPath.waitFor(0.4),
                    StoredPath.leg("to the side FLOWER shot", new double[] {}, new double[] {48.75, 124.51, 90}, "linear", 6, null),
                    StoredPath.act("shoot", Double.NaN),
                    StoredPath.act("intake", Double.NaN),
                    StoredPath.leg("into the side FLOWER", new double[] {}, new double[] {48.75, 131.01, 90}, "linear", 6, "scoring"),
                    StoredPath.act("shootHere", 4),
                    StoredPath.leg("back from the side FLOWER", new double[] {}, new double[] {48.75, 122.03, 90}, "linear", 6, null),
                    StoredPath.act("retract", Double.NaN),
                    StoredPath.leg("to the LOADING ZONE", new double[] {16, 108, 32, 116}, new double[] {15, 108, 0}, "linear", 89.31, null),
                    StoredPath.act("intakeStop", Double.NaN)
            },
            //the planner's own numbers: seconds, closest HIVE, FLOWER and wall (in); the Sim test recomputes them
            new double[] {16.691, 4.966, 2.461, 0},
            //the robot model it used: front, rear, side, roller, roller half width, top speed, accel, decel
            new double[] {9.72, 7.62, 7.64, 12.19, 6.85, 89.31, 150, 170});

    private Red2TipFlowersPath() {}
}
