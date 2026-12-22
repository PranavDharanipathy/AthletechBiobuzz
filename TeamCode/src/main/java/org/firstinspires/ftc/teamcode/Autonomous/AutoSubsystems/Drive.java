package org.firstinspires.ftc.teamcode.Autonomous.AutoSubsystems;

import com.pedropathing.api.Paths;
import com.pedropathing.follower.Follower;
import com.pedropathing.ivy.Command;
import com.pedropathing.ivy.CommandBuilder;
import com.pedropathing.math.Pose;
import com.pedropathing.math.Velocity;
import com.pedropathing.paths.Path;
import com.qualcomm.robotcore.hardware.HardwareMap;

import org.firstinspires.ftc.teamcode.Constants.DrivetrainConstants;
import org.firstinspires.ftc.teamcode.Constants.FieldConstants;
import org.firstinspires.ftc.teamcode.Utility.Clock;
import org.firstinspires.ftc.teamcode.Utility.PoseGuard;
import org.firstinspires.ftc.teamcode.Utility.Recording.Recorder;
import org.firstinspires.ftc.teamcode.Utility.WallFix;

import dev.nextftc.robot.Mechanism;

public final class Drive implements Mechanism {

    public final Follower follower;
    private double positionTolerance = 1, headingTolerance = 3, timeout = 8;
    public String fault = "";
    public String status = "";
    //missed: the last path ended far from where it should. touched: the last creep ended against something
    private boolean missed, touched;
    private final WallFix walls = new WallFix(FieldConstants.FIELD_SIZE, FieldConstants.FIELD_WALL_INSET, FieldConstants.ROBOT_CENTER_TO_FRONT, FieldConstants.ROBOT_CENTER_TO_BACK, FieldConstants.ROBOT_CENTER_TO_SIDE);

    public Drive(HardwareMap hardwareMap, Pose start) {

        follower = DrivetrainConstants.createFollower(hardwareMap);
        follower.holdEnd.set(true);
        org.firstinspires.ftc.teamcode.Utility.PoseGuard.set(follower, start);
    }

    @Override
    public void periodic() {

        follower.update();
        org.firstinspires.ftc.teamcode.Utility.PoseGuard.check(follower);
    }

    private CommandBuilder start(final Path path) {
        return new CommandBuilder().setStart(() -> follower.follow(path));
    }

    public void configure(double positionInches, double headingDegrees, double timeoutSeconds) {

        positionTolerance = positionInches;
        headingTolerance = headingDegrees;
        timeout = timeoutSeconds;
    }

    public Pose pose() {
        return follower.pose();
    }

    public Command follow(final Path path) {
        return follow(path, Double.NaN);
    }

    //timeoutSeconds NaN = the configured one
    public Command follow(final Path path, final double timeoutSeconds) {

        final Pose end = path.endPose();
        final double[] started = {Double.NaN}, stillSince = {Double.NaN};
        return start(path)
                .requiring(this)
                .setExecute(() -> {
                    double now = Clock.seconds();
                    if (started[0] != started[0]) {
                        started[0] = now;
                        missed = false;
                        status = String.format(java.util.Locale.US, "to (%.0f, %.0f)", end.x(), end.y());
                    }
                    Velocity v = follower.velocity();
                    boolean still = Math.hypot(v.vx, v.vy) < DrivetrainConstants.AUTO_STILL_INCHES_PER_SECOND && Math.abs(Math.toDegrees(v.omega)) < DrivetrainConstants.AUTO_STILL_DEGREES_PER_SECOND;
                    if (follower.atParametricEnd() && still && isWithin(end, DrivetrainConstants.AUTO_ARRIVE_INCHES, DrivetrainConstants.AUTO_ARRIVE_DEGREES)) {
                        if (stillSince[0] != stillSince[0]) stillSince[0] = now;
                    }
                    else stillSince[0] = Double.NaN;
                })
                .setDone(() -> {
                    if (started[0] != started[0]) return false;
                    double now = Clock.seconds();
                    if (follower.atParametricEnd() && isAt(end)) return true;
                    if (stillSince[0] == stillSince[0] && now - stillSince[0] >= DrivetrainConstants.AUTO_STILL_SECONDS) {
                        Recorder.note("auto", String.format(java.util.Locale.US, "stopped %.1f in short of (%.0f, %.0f), going on", follower.pose().distance(end), end.x(), end.y()));
                        return true;
                    }
                    //it used to stop the whole auto here (no PARK, no second tip): go on with the next step instead
                    if (now - started[0] >= (timeoutSeconds == timeoutSeconds ? timeoutSeconds : timeout)) {
                        missed = follower.pose().distance(end) > DrivetrainConstants.AUTO_MISSED_INCHES;
                        Recorder.note("auto", String.format(java.util.Locale.US, "path timed out %.1f in from (%.0f, %.0f), going on", follower.pose().distance(end), end.x(), end.y()));
                        return true;
                    }
                    return false;
                })
                .setEnd(condition -> {
                    started[0] = Double.NaN;
                    stillSince[0] = Double.NaN;
                });
    }

    public Command approach(final Path path, final double stillInchesPerSecond, final double stallSeconds, final double maxSeconds) {

        final Pose end = path.endPose();
        final double[] started = {Double.NaN}, stillSince = {Double.NaN};
        return start(path)
                .requiring(this)
                .setExecute(() -> {
                    double now = Clock.seconds();
                    if (started[0] != started[0]) {
                        started[0] = now;
                        status = String.format(java.util.Locale.US, "touching (%.0f, %.0f)", end.x(), end.y());
                    }
                    double speed = Math.hypot(follower.velocity().vx, follower.velocity().vy);
                    if (now - started[0] > 0.3 && speed < stillInchesPerSecond) {
                        if (stillSince[0] != stillSince[0]) stillSince[0] = now;
                    }
                    else stillSince[0] = Double.NaN;
                })
                .setDone(() -> {
                    if (started[0] != started[0]) return false;
                    double now = Clock.seconds();
                    boolean there = follower.atParametricEnd() && follower.pose().distance(end) <= 0.3;
                    boolean stalled = stillSince[0] == stillSince[0] && now - stillSince[0] >= stallSeconds;
                    return there || stalled || now - started[0] >= maxSeconds;
                })
                .setEnd(condition -> {
                    follower.hold(follower.pose());
                    started[0] = Double.NaN;
                    stillSince[0] = Double.NaN;
                });
    }

    //straight forward (+) or back (-) at a set speed from wherever it is, until maxInches, a stall or maxSeconds. Pedro's path speed cap
    //doesn't hold on short paths (its end controller is a P on position): a 12 in/s GARDEN creep hit 42 in/s (2028-06-11 23:38)
    public Command creep(final double inchesPerSecond, final double maxInches, final double maxSeconds) {
        return creep(inchesPerSecond, 0, maxInches, maxSeconds);
    }

    //robot frame: forward +, strafe + = left (Pedro). Into the GARDEN corner: forward to the wall, then right to the side wall (strafe -)
    public Command creep(final double forwardInchesPerSecond, final double leftInchesPerSecond, final double maxInches, final double maxSeconds) {

        final double speed = Math.hypot(forwardInchesPerSecond, leftInchesPerSecond);
        final double uf = speed > 0 ? forwardInchesPerSecond / speed : 0, ul = speed > 0 ? leftInchesPerSecond / speed : 0;
        final double full = speed > 0 ? 1 / Math.hypot(uf / DrivetrainConstants.AUTO_CREEP_FULL_POWER_INCHES_PER_SECOND, ul / DrivetrainConstants.AUTO_CREEP_FULL_POWER_STRAFE_INCHES_PER_SECOND) : 1;
        final double[] started = {Double.NaN}, stillSince = {Double.NaN}, push = {0, 0};
        final Pose[] from = {null};
        return new CommandBuilder()
                .requiring(this)
                .setStart(() -> {
                    started[0] = Clock.seconds();
                    stillSince[0] = Double.NaN;
                    push[0] = 0;
                    push[1] = started[0];
                    from[0] = follower.pose();
                    touched = false;
                    status = String.format(java.util.Locale.US, "creeping %+.0f / %+.0f in/s", forwardInchesPerSecond, leftInchesPerSecond);
                })
                .setExecute(() -> {
                    if (missed) return;
                    double now = Clock.seconds();
                    double h = follower.pose().heading();
                    Velocity v = follower.velocity();
                    double vf = v.vx * Math.cos(h) + v.vy * Math.sin(h), vl = -v.vx * Math.sin(h) + v.vy * Math.cos(h);
                    double along = vf * uf + vl * ul;
                    double base = speed / full + DrivetrainConstants.AUTO_CREEP_KS + DrivetrainConstants.AUTO_CREEP_KP * (speed - along);
                    push[0] = Math.max(0, Math.min(DrivetrainConstants.AUTO_CREEP_MAX_POWER, push[0] + DrivetrainConstants.AUTO_CREEP_KI * (speed - along) * (now - push[1])));
                    push[1] = now;
                    double power = Math.max(0, Math.min(DrivetrainConstants.AUTO_CREEP_MAX_POWER, base + push[0]));
                    //nothing held the heading: one front corner touching first turned it
                    double off = Math.atan2(Math.sin(from[0].heading() - h), Math.cos(from[0].heading() - h));
                    double turn = Math.max(-DrivetrainConstants.AUTO_CREEP_MAX_TURN, Math.min(DrivetrainConstants.AUTO_CREEP_MAX_TURN, DrivetrainConstants.AUTO_CREEP_TURN_KP * off));
                    follower.manual(power * uf, power * ul, turn);
                    boolean pushingHard = power >= DrivetrainConstants.AUTO_CREEP_MAX_POWER - 1e-6;
                    if (now - started[0] > DrivetrainConstants.AUTO_CREEP_START_SECONDS && pushingHard && Math.abs(along) < DrivetrainConstants.AUTO_CREEP_STALL_INCHES_PER_SECOND) {
                        if (stillSince[0] != stillSince[0]) stillSince[0] = now;
                    }
                    else stillSince[0] = Double.NaN;
                })
                .setDone(() -> {
                    if (started[0] != started[0]) return false;
                    double now = Clock.seconds();
                    //from the wrong place it would creep into whatever is there
                    if (missed) return true;
                    boolean far = follower.pose().distance(from[0]) >= maxInches;
                    boolean stalled = stillSince[0] == stillSince[0] && now - stillSince[0] >= DrivetrainConstants.AUTO_CREEP_STALL_SECONDS;
                    touched = stalled;
                    if (stalled) Recorder.note("auto", String.format(java.util.Locale.US, "creep stalled after %.1f in", follower.pose().distance(from[0])));
                    return far || stalled || now - started[0] >= maxSeconds;
                })
                .setEnd(condition -> {
                    follower.hold(follower.pose());
                    started[0] = Double.NaN;
                    stillSince[0] = Double.NaN;
                });
    }

    //right after a creep that ended flat on a field wall with nothing in between: the wall fixes that axis and the heading
    public Command fixAtWall() {

        return instant(() -> {
            if (!touched || missed || !FieldConstants.WALL_FIX_ENABLED) return;
            Pose p = follower.pose();
            if (!walls.snap(p.x(), p.y(), p.heading(), Math.toRadians(FieldConstants.AUTO_WALL_SNAP_MAX_TILT_DEGREES), FieldConstants.AUTO_WALL_SNAP_MAX_GAP_INCHES)) {
                Recorder.note("auto", String.format(java.util.Locale.US, "no wall fix at (%.1f, %.1f, %.0f)", p.x(), p.y(), Math.toDegrees(p.heading())));
                return;
            }
            Pose fixed = new Pose(walls.x, walls.y, walls.heading);
            Recorder.note("auto", String.format(java.util.Locale.US, "wall fix: moved (%.1f, %.1f) in, %.1f deg", fixed.x() - p.x(), fixed.y() - p.y(), Math.toDegrees(fixed.heading() - p.heading())));
            PoseGuard.set(follower, fixed);
            follower.hold(fixed);
        });
    }

    public Command hold(final Pose pose) {
        return instant(() -> follower.hold(pose));
    }

    public boolean isAt(Pose target) {
        return isWithin(target, positionTolerance, headingTolerance);
    }

    private boolean isWithin(Pose target, double inches, double degrees) {

        Pose pose = follower.pose();
        double angle = pose.heading() - target.heading();
        return pose.distance(target) <= inches && Math.abs(Math.toDegrees(Math.atan2(Math.sin(angle), Math.cos(angle)))) <= degrees;
    }

    public void stop() {
        follower.stop();
    }

    public static Pose pose(double[] p) {

        if (p == null || p.length != 3) throw new IllegalArgumentException("Pose needs {x, y, heading deg}");
        for (double v : p) {
            if (!Double.isFinite(v)) throw new IllegalArgumentException("Pose isn't finite");
        }
        if (p[0] < 0 || p[0] > 144 || p[1] < 0 || p[1] > 144) throw new IllegalArgumentException("Pose is off the field");
        return new Pose(p[0], p[1], Math.toRadians(p[2]));
    }

    public static Path line(Pose from, Pose to) {
        return Paths.line(from, to).linear(from, to);
    }

    public static Path curve(Pose from, double[] controls, Pose to) {

        if (controls == null || controls.length != 4) throw new IllegalArgumentException("Controls need {x1, y1, x2, y2}");
        return Paths.curve(from, new Pose(controls[0], controls[1]), new Pose(controls[2], controls[3]), to).linear(from, to);
    }

    //one continuous path (no stop between the parts), each part keeping its own heading
    public static Path chain(Path... parts) {
        return Paths.path(parts);
    }

    public static Path slow(Path path, double inchesPerSecond) {
        return path.with(DrivetrainConstants.foresightConfig.maxPathSpeed.at(inchesPerSecond));
    }
}
