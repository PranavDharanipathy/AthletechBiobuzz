package org.firstinspires.ftc.teamcode.Utility;

import com.pedropathing.follower.Follower;
import com.pedropathing.math.Pose;
import com.pedropathing.math.Velocity;

import org.firstinspires.ftc.teamcode.Utility.Recording.Recorder;

import java.util.Locale;

//Pedro's setPose is one unchecked Pinpoint setPosition = 3 separate I2C writes (x, y, heading). One lost write leaves part of the old pose
//(in TeleOp without an auto: drift from START_POSE, off the field) and the turret aims there all run long. Read it back, re-send if wrong
public final class PoseGuard {

    public static int CHECK_AFTER_LOOPS = 2, MAX_RESENDS = 5;
    public static double TOLERANCE_INCHES = 2, TOLERANCE_DEGREES = 2;

    private static Pose target;
    private static Follower owner;
    private static double setAt, lastCheck = Double.NEGATIVE_INFINITY;
    private static int loops, resends, failures;

    private PoseGuard() {}

    public static void set(Follower follower, Pose pose) {

        follower.setPose(pose);
        owner = follower;
        target = pose;
        setAt = Clock.seconds();
        loops = 0;
        resends = 0;
    }

    //once a loop, after follower.update()
    public static void check(Follower follower) {

        //autos call it from Drive and Shooter: count each loop once
        double nowSeconds = Clock.seconds();
        if (nowSeconds - lastCheck < 0.005) return;
        lastCheck = nowSeconds;
        //another OpMode's follower: never re-send its target into this one
        if (target == null || follower != owner || ++loops < CHECK_AFTER_LOOPS) return;
        Pose now = follower.pose();
        Velocity v = follower.velocity();
        double elapsed = Clock.seconds() - setAt;
        //it may have started driving since: allow what it could have covered
        double allowedInches = TOLERANCE_INCHES + Math.hypot(v.vx, v.vy) * elapsed;
        double allowedDegrees = TOLERANCE_DEGREES + Math.abs(Math.toDegrees(v.omega)) * elapsed;
        double turned = Math.toDegrees(Math.abs(Math.atan2(Math.sin(now.heading() - target.heading()), Math.cos(now.heading() - target.heading()))));
        double off = now.distance(target);
        if (off <= allowedInches && turned <= allowedDegrees) {
            target = null;
            return;
        }
        if (resends >= MAX_RESENDS) {
            failures++;
            Recorder.note("pose", String.format(Locale.US, "pose write never took: reads (%.1f, %.1f, %.0f) not (%.1f, %.1f, %.0f)", now.x(), now.y(), Math.toDegrees(now.heading()), target.x(), target.y(), Math.toDegrees(target.heading())));
            target = null;
            return;
        }
        resends++;
        Recorder.note("pose", String.format(Locale.US, "pose write didn't take (%.1f in, %.0f deg off): re-sent", off, turned), resends);
        follower.setPose(target);
        setAt = Clock.seconds();
        loops = 0;
    }

    public static boolean isChecking() {
        return target != null;
    }

    public static int failures() {
        return failures;
    }
}
