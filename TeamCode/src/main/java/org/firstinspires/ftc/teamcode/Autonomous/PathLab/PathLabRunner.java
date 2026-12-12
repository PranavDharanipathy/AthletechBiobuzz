package org.firstinspires.ftc.teamcode.Autonomous.PathLab;

import com.pedropathing.api.Paths;
import com.pedropathing.ivy.Command;
import com.pedropathing.ivy.Scheduler;
import com.pedropathing.math.Pose;
import com.pedropathing.paths.Path;

import org.firstinspires.ftc.teamcode.Autonomous.AutoSubsystems.Drive;
import org.firstinspires.ftc.teamcode.Autonomous.PathLab.Stored.StoredPaths;
import org.firstinspires.ftc.teamcode.Systems.Alliance.Alliance;
import org.firstinspires.ftc.teamcode.Systems.AthletechRobot;

import java.util.ArrayList;
import java.util.List;

import dev.nextftc.robot.Telemetry;
import dev.nextftc.robot.opmode.NextAutonomous;
import dev.nextftc.robot.opmode.NextOpMode;

import static com.pedropathing.ivy.commands.Commands.waitMs;
import static org.firstinspires.ftc.teamcode.Autonomous.PathLab.PathLabConstants.*;

//runs 1 path made in Huxstr Path Lab (Stored/, docs/AUTOS.md "Path Lab"): dpad up / down in INIT picks it, START runs its legs, waits
//and actions in order with the same drive commands the match autos use. Added beside the 6 autos; it changes none of them
@NextAutonomous(name = "Path Lab Runner", group = "B_PathLab")
public final class PathLabRunner extends NextOpMode {

    private final AthletechRobot robot;
    private StoredPath path;
    private boolean upWas, downWas;

    public PathLabRunner(AthletechRobot robot) {

        super(robot);
        this.robot = robot;
        path = StoredPath.find(StoredPaths.ALL, PATH);
        robot.init(hardwareMap, Drive.pose(path.start));
        robot.configureAuto(path.limit, MAX_LOOP_SECONDS);
        robot.drive.configure(POSITION_ERROR_INCHES, HEADING_ERROR_DEGREES, PATH_TIMEOUT_SECONDS);
        robot.configureShots(SHOT_FEED_SECONDS, SHOT_SETTLE_SECONDS, SHOT_TIMEOUT_SECONDS, FLYWHEEL_ERROR_TICKS_PER_SECOND);
    }

    @Override
    public void disabledPeriodic() {

        boolean up = gamepad1.dpad_up, down = gamepad1.dpad_down;
        if (up && !upWas) pick(-1);
        if (down && !downWas) pick(1);
        upWas = up;
        downWas = down;
        robot.showInit("Path Lab: " + path.name, path.shoots());
        Telemetry.log("Path", path.name + " (" + path.alliance + ", planned " + String.format(java.util.Locale.US, "%.1f", path.planned[0]) + " s)");
        Telemetry.log("Pick", "dpad up / down: " + StoredPaths.ALL.length + " stored paths");
    }

    private void pick(int by) {

        StoredPath[] all = StoredPaths.ALL;
        int i = 0;
        while (i < all.length && all[i] != path) i++;
        path = all[((i + by) % all.length + all.length) % all.length];
    }

    @Override
    public void start() {

        robot.drive.follower.setPose(Drive.pose(path.start));
        robot.configureAuto(path.limit, MAX_LOOP_SECONDS);
        robot.handOffAs("Path Lab: " + path.name);
        if (path.shoots()) robot.start("blue".equals(path.alliance) ? Alliance.BLUE : Alliance.RED);
        else robot.shooter.lockHome();
        Scheduler.schedule(robot.autonomous(commands(path)));
    }

    //the path's steps as the robot's own commands: a leg from the last step's pose, a wait, an action
    private Command[] commands(StoredPath p) {

        List<Command> out = new ArrayList<>();
        Pose at = Drive.pose(p.start);
        for (StoredPath.Step s : p.steps) {
            if (s.isLeg()) {
                Pose to = Drive.pose(s.to);
                Path leg = build(at, s, to, p.model[5]);
                out.add(s.touch != null ? robot.drive.approach(leg, FLOWER_STILL_INCHES_PER_SECOND, FLOWER_STALL_SECONDS, FLOWER_TOUCH_SECONDS) : robot.drive.follow(leg));
                at = to;
            }
            else if (s.isWait()) out.add(waitMs(s.seconds * 1000));
            else out.add(action(s, at));
        }
        return out.toArray(new Command[0]);
    }

    //Pedro 3: a line or a Bezier through the controls, then the heading the planner used, then its speed cap (a leg slower than
    //the planner's top speed, the measured 89.31 in/s, gets Pedro's cap as Drive.slow; at the top speed it drives as the autos do)
    public static Path build(Pose from, StoredPath.Step s, Pose to, double topSpeed) {

        Pose[] points = new Pose[s.controls.length / 2 + 2];
        points[0] = from;
        for (int i = 0; i < s.controls.length / 2; i++) points[i + 1] = new Pose(s.controls[2 * i], s.controls[2 * i + 1]);
        points[points.length - 1] = to;
        Path path = points.length == 2 ? Paths.line(from, to) : Paths.curve(points);
        if (StoredPath.CONSTANT.equals(s.heading)) path = path.constant(to.heading());
        else if (StoredPath.TANGENT.equals(s.heading)) path = path.tangent();
        else if (StoredPath.REVERSE.equals(s.heading)) path = path.reverseTangent();
        else path = path.linear(from, to);
        return s.speed < topSpeed ? Drive.slow(path, s.speed) : path;
    }

    private Command action(StoredPath.Step s, Pose at) {

        switch (s.action) {
            case "rampUp": return robot.shooter.rampUp();
            case "shoot": return robot.shoot(at);
            case "shootHere": return robot.shootHere(s.seconds == s.seconds ? s.seconds : SHOOT_HERE_SECONDS);
            case "intake": return robot.intake.run();
            case "intakeStop": return robot.intake.stop();
            case "deploy": return robot.fiArm.deploy();
            case "retract": return robot.fiArm.retract();
            default: throw new IllegalArgumentException("Path Lab: unknown action " + s.action);
        }
    }

    @Override
    public void periodic() {
        robot.show();
    }

    @Override
    public void end() {
        robot.stopAll();
    }
}
