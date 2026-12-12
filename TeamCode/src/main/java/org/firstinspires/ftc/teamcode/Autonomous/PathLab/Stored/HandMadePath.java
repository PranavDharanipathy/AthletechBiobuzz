package org.firstinspires.ftc.teamcode.Autonomous.PathLab.Stored;

import org.firstinspires.ftc.teamcode.Autonomous.PathLab.StoredPath;

//made by Huxstr Path Lab from docs/autos/paths/hand_made.json: change it there or in Path Lab, then export again
//(node tools/ftc_path.mjs export <file> in Huxstr writes this class and lists it in StoredPaths)
public final class HandMadePath {

    public static final StoredPath PATH = new StoredPath("hand_made", "Hand Made", "red", new double[] {9.04, 64, 0}, 29.5,
            new StoredPath.Step[] {
                    StoredPath.leg("", new double[] {}, new double[] {24, 88, 0}, "linear", 89.31, null),
                    StoredPath.leg("", new double[] {21, 110.5, 18, 121.5}, new double[] {15, 108, 0}, "linear", 89.31, null)
            },
            //the planner's own numbers: seconds, closest HIVE, FLOWER and wall (in); the Sim test recomputes them
            new double[] {1.764, 10.28, 6.96, 0},
            //the robot model it used: front, rear, side, roller, roller half width, top speed, accel, decel
            new double[] {9.72, 7.62, 7.64, 12.19, 6.85, 89.31, 150, 170});

    private HandMadePath() {}
}
