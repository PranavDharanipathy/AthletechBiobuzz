package org.firstinspires.ftc.teamcode.Systems;

import com.pedropathing.follower.Follower;
import com.pedropathing.math.Pose;
import com.pedropathing.math.Velocity;

import org.firstinspires.ftc.teamcode.Constants.FieldConstants;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Constants.GeneralConstants;
import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Constants.TurretConstants;
import org.firstinspires.ftc.teamcode.Field.Garden;
import org.firstinspires.ftc.teamcode.Field.Goal;
import org.firstinspires.ftc.teamcode.Systems.Alliance.Alliance;
import org.firstinspires.ftc.teamcode.Systems.Alliance.AllianceState;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.CellGeometry;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.Flywheel;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelVelocityModel;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.ShotRange;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.ShotSolver;
import org.firstinspires.ftc.teamcode.Systems.Turret.TurretBase;
import org.firstinspires.ftc.teamcode.Systems.Turret.TurretRoute;
import org.firstinspires.ftc.teamcode.Utility.BetterGamepad;
import org.firstinspires.ftc.teamcode.Utility.Clock;
import org.firstinspires.ftc.teamcode.Utility.MathUtil;
import org.firstinspires.ftc.teamcode.Utility.PoseGuard;
import org.firstinspires.ftc.teamcode.Utility.SoftPoseLocalizer;
import org.firstinspires.ftc.teamcode.Utility.WallFix;
import org.firstinspires.ftc.teamcode.Utility.Recording.Recorder;
import org.firstinspires.ftc.teamcode.Utility.Subsystem;

import static org.firstinspires.ftc.teamcode.Constants.ShooterConstants.FLYWHEEL_DISTANCES;
import static org.firstinspires.ftc.teamcode.Constants.ShooterConstants.FLYWHEEL_VELOCITIES;

public class Shooter extends Subsystem {

    private BetterGamepad controller1, controller2;

    public Flywheel flywheel;

    public TurretBase turret;

    private Follower follower;

    public void provideComponents(Flywheel flywheel, TurretBase turret, Follower follower, BetterGamepad controller1, BetterGamepad controller2) {

        this.flywheel = flywheel;

        this.turret = turret;

        this.follower = follower;

        this.controller1 = controller1;
        this.controller2 = controller2;
        poseKnown = !ShooterConstants.TURRET_WAIT_FOR_POSE || org.firstinspires.ftc.teamcode.Utility.AutoHandoff.poseFresh();
    }

    //TeleOp without an auto starts at START_POSE, not where the robot is: aiming from there points the turret anywhere. So it holds
    //home until the pose is real (handed from the auto, or relocalized)
    private boolean poseKnown = true;

    public boolean isPoseKnown() {
        return poseKnown;
    }


    private Goal goal;

    public Goal accessGoal() {
        return goal;
    }

    private AllianceState alliance;

    public void switchAlliance(Alliance alliance) {
        this.alliance.setAlliance(alliance);
    }

    public void start(AllianceState alliance) {

        this.alliance = alliance;

        Goal.RED.resetOffsets();
        Goal.BLUE.resetOffsets();

        goal = Goal.forAlliance(alliance.getAlliance());

        turretAimPosition = 0;

        flywheel.reset();
    }


    private double turretAimPosition;
    private final TurretRoute turretRoute = new TurretRoute();
    private final org.firstinspires.ftc.teamcode.Systems.Turret.SpinPredictor spin = new org.firstinspires.ftc.teamcode.Systems.Turret.SpinPredictor();
    private static final double STICK_MAX_AGE_SECONDS = 0.2;

    public double tt;
    public double rawAimDegrees = Double.NaN, aimRateDegrees;

    public double turretAimVelocity;

    public Pose goalCoordinate;

    public Pose currentRobotPose;
    public Pose turretPose;

    public double distanceToGoal;
    public Pose virtualGoal;

    public double flywheelTargetVelocity;
    public double manualFlywheelVelocity = Double.NaN;
    public double tableOffset;
    public double turretRateScale = Double.NaN;

    private boolean autoAim = true;
    private boolean turretLocked;
    private boolean scoringSideCell, cellChosen;
    private int swings;

    @Override
    public void update() {

        goal = Goal.forAlliance(alliance.getAlliance());

        if (controller1.main_buttonHasJustBeenPressed) relocalizeRequestedAt = Clock.seconds();
        relocalizeWhenStill();

        PoseGuard.check(follower);
        fixAtWalls();
        currentRobotPose = follower.pose();
        goalAimUpdate();
        if (controller2.right_bumperHasJustBeenPressed) {
            autoAim = !autoAim;
            Recorder.note("driver", autoAim ? "auto aim on" : "auto aim off");
            controller2.rumble(autoAim ? GeneralConstants.NORMAL_CONTROLLER_RUMBLE_TIME : 3 * GeneralConstants.NORMAL_CONTROLLER_RUMBLE_TIME);
        }
        if (controller1.yHasJustBeenPressed && turret.isEncoderFrozen()) {
            //cut off (jam or encoder): Y re-arms it once the driver sees it free, instead of toggling the lock
            if (turret.rearm()) Recorder.note("driver", "turret re-armed after a cutoff");
            else controller1.rumble(3 * GeneralConstants.NORMAL_CONTROLLER_RUMBLE_TIME);
        }
        else if (controller1.yHasJustBeenPressed) {
            turretLocked = !turretLocked;
            Recorder.note("driver", turretLocked ? "turret locked at 0" : "turret aiming");
        }
        if (!poseKnown && controller1.right_triggerHasJustBeenPressed) {
            Recorder.note("driver", "shot with the pose unknown: relocalize first");
            controller1.rumble(3 * GeneralConstants.NORMAL_CONTROLLER_RUMBLE_TIME);
        }
        updateMechanisms(true, autoAim && !turretLocked && poseKnown);
        if (poseKnown && controller1.right_triggerHasJustBeenPressed && !shotProblem().isEmpty()) {
            Recorder.note("driver", "shot that can't go in: " + shotProblem(), shotDistance);
            controller1.rumble(3 * GeneralConstants.NORMAL_CONTROLLER_RUMBLE_TIME);
        }
    }

    //"" when a shot from here can go in (or nobody knows where here is)
    public String shotProblem() {

        if (!poseKnown || manualFlywheelVelocity == manualFlywheelVelocity || !ShooterConstants.FLYWHEEL_DISTANCE_FIT || !FLYWHEEL_MODEL.isValid()) return "";
        return ShotRange.problem(shotDistance, FLYWHEEL_MODEL.minDistance(), FLYWHEEL_MODEL.maxDistance(), ShooterConstants.FLYWHEEL_FIT_EXTRAPOLATE_INCHES, cell.open);
    }

    public void provideComponents(Flywheel flywheel, TurretBase turret, Follower follower) {
        provideComponents(flywheel, turret, follower, null, null);
    }

    public void updateAutonomous(boolean rampUp) {
        updateAutonomous(rampUp, true);
    }

    public void updateAutonomous(boolean rampUp, boolean aim) {

        goal = Goal.forAlliance(alliance.getAlliance());
        PoseGuard.check(follower);
        currentRobotPose = follower.pose();
        updateMechanisms(rampUp, aim);
    }

    public boolean isAimSolutionUsable() {
        return goalCoordinate != null && Goal.isSet(goalCoordinate) && MathUtil.isFinite(turretAimPosition) && !turretRoute.isOutside(ShooterConstants.MIN_TURRET_POSITION_IN_DEGREES, ShooterConstants.MAX_TURRET_POSITION_IN_DEGREES) && !turretRoute.hasSwung();
    }

    private void updateMechanisms(boolean rampUp, boolean aimEnabled) {

        Velocity robotVelocity = follower.velocity();

        turretPose = getTurretPoseFromBotPose(currentRobotPose);

        double y = currentRobotPose.y(), line = FieldConstants.HIVE_CENTER_Y, band = ShooterConstants.CELL_SWITCH_BAND_INCHES;
        boolean wasScoringSide = scoringSideCell;
        if (y > line + band) scoringSideCell = true;
        else if (y < line - band) scoringSideCell = false;
        else if (!cellChosen) scoringSideCell = y > line;
        if (cellChosen && wasScoringSide != scoringSideCell) Recorder.note("shooter", scoringSideCell ? "cell SCORING side" : "cell AUDIENCE side", y);
        cellChosen = true;
        goalCoordinate = goal.getCellCoordinate(scoringSideCell);
        boolean goalSet = Goal.isSet(goalCoordinate);

        double vx = robotVelocity.vx - robotVelocity.omega * offsetY(turretPose.heading());
        double vy = robotVelocity.vy + robotVelocity.omega * offsetX(turretPose.heading());

        if (goalSet) {
            Pose lead = getTurretPoseFromBotPose(getFutureBotPose(ShooterConstants.FLYWHEEL_SOTM_LEAD_SECONDS, currentRobotPose, robotVelocity));
            shotDistance = shot.equivalentDistance(goalCoordinate.x() - lead.x(), goalCoordinate.y() - lead.y(), vx, vy);
        }
        else shotDistance = Double.NaN;
        double fitted = goalSet && ShooterConstants.FLYWHEEL_DISTANCE_FIT ? getFlywheelTargetVelocityFromInterpolation(shotDistance) : Double.NaN;
        flywheelTargetVelocity = fitted == fitted ? fitted + tableOffset : ShooterConstants.FLYWHEEL_DEFAULT_SHOOT_VELOCITY;
        if (manualFlywheelVelocity == manualFlywheelVelocity) flywheelTargetVelocity = manualFlywheelVelocity;
        shotWindow(goalSet);

        double gx = goalSet ? goalCoordinate.x() - turretPose.x() : 0;
        double gy = goalSet ? goalCoordinate.y() - turretPose.y() : 0;
        if (goalSet) shot.equivalentDistance(gx, gy, vx, vy);
        ballSpeed = flywheel.getBallSpeed();
        boolean near = Math.abs(ballSpeed - flywheelTargetVelocity) <= ShooterConstants.SOTM_ACTUAL_SPEED_BAND;
        shotMissInches = goalSet && near ? shot.missInches(gx, gy, vx, vy, ballSpeed, ShooterConstants.FLYWHEEL_FIT_EXTRAPOLATE_INCHES) : Double.NaN;
        shotTime = shot.time;
        double extrapolate = ShooterConstants.FLYWHEEL_FIT_EXTRAPOLATE_INCHES;
        boolean covered = FLYWHEEL_MODEL.isValid() && Math.abs(FLYWHEEL_MODEL.evaluate(FLYWHEEL_MODEL.maxDistance()) - FLYWHEEL_MODEL.evaluate(FLYWHEEL_MODEL.minDistance())) > 1 && shotDistance >= FLYWHEEL_MODEL.minDistance() - extrapolate && shotDistance <= FLYWHEEL_MODEL.maxDistance() + extrapolate;
        publishMiss(shotMissInches, covered);
        virtualGoal = goalSet ? new Pose(turretPose.x() + shot.aimX, turretPose.y() + shot.aimY) : goalCoordinate;
        distanceToGoal = goalSet ? turretPose.distance(virtualGoal) : Double.NaN;

        if (rampUp) flywheel.setVelocity(flywheelTargetVelocity, false);
        else flywheel.setVelocity(0, true);

        if (aimEnabled && goalSet) {

            Pose aimBotPose = getFutureBotPose(ShooterConstants.TURRET_AIM_LEAD_TIME, currentRobotPose, robotVelocity);
            Pose aimTurretPose = getTurretPoseFromBotPose(aimBotPose);

            double angleToGoal = Math.toDegrees(Math.atan2(virtualGoal.y() - aimTurretPose.y(), virtualGoal.x() - aimTurretPose.x()));

            double rawtt = MathUtil.normalizeAngleDeg(angleToGoal - Math.toDegrees(aimBotPose.heading()) - ShooterConstants.TURRET_HOME_HEADING_DEGREES + aimTrimDegrees);
            double turretNow = ShooterConstants.TURRET_AIM_DIRECTION * turret.getPosition() / ShooterConstants.TURRET_TICKS_PER_DEGREE;
            double now = Clock.seconds();
            boolean stick = TurretConstants.TURRET_STICK_LEAD && now - org.firstinspires.ftc.teamcode.Systems.Drivetrain.Drivetrain.lastTurnCommandAt <= STICK_MAX_AGE_SECONDS;
            Velocity rateVelocity = robotVelocity;
            if (stick) {
                spin.record(org.firstinspires.ftc.teamcode.Systems.Drivetrain.Drivetrain.lastTurnCommandAt, org.firstinspires.ftc.teamcode.Systems.Drivetrain.Drivetrain.lastTurnCommand);
                spin.predict(now, robotVelocity.omega, TurretConstants.TURRET_STICK_LEAD_SECONDS, Math.toRadians(TurretConstants.TURRET_STICK_FULL_SPIN_DEGREES_PER_SECOND), TurretConstants.TURRET_STICK_SPIN_TAU_SECONDS, TurretConstants.TURRET_STICK_SPIN_DELAY_SECONDS);
                //rate only: the aim's feedforward uses the spin the stick says comes in TURRET_STICK_LEAD_SECONDS (TurretStickLeadReplay)
                rateVelocity = new Velocity(robotVelocity.vx, robotVelocity.vy, spin.futureOmega);
            }
            turret.rateLeadOff = stick && !TurretConstants.TURRET_STICK_LEAD_KEEPS_RATE_LEAD;
            double aimRate = getTurretAimRate(aimBotPose, rateVelocity, virtualGoal);
            double min = ShooterConstants.MIN_TURRET_POSITION_IN_DEGREES, max = ShooterConstants.MAX_TURRET_POSITION_IN_DEGREES;
            tt = turretRoute.update(rawtt, aimRate, turretNow, min, max, ShooterConstants.TURRET_SWING_MARGIN_DEGREES, Clock.seconds());
            turret.aimBlocked = turretRoute.isOutside(min, max) || turretRoute.hasSwung();
            rawAimDegrees = rawtt;
            aimRateDegrees = aimRate;
            if (turretRoute.hasSwung()) {
                swings++;
                Recorder.note("turret", "swing a full turn to", tt);
            }

            turretAimPosition = ShooterConstants.TURRET_AIM_DIRECTION * tt * ShooterConstants.TURRET_TICKS_PER_DEGREE;

            turretAimVelocity = turretRoute.isOutside(min, max) ? 0 : ShooterConstants.TURRET_AIM_DIRECTION * (turretRateScale == turretRateScale ? turretRateScale : TurretConstants.TURRET_RATE_FEEDFORWARD_SCALE) * aimRate * ShooterConstants.TURRET_TICKS_PER_DEGREE;
        }
        else {
            turretRoute.reset();
            turret.aimBlocked = false;
            tt = 0;
            rawAimDegrees = Double.NaN;
            aimRateDegrees = 0;
            turretAimPosition = 0;
            turretAimVelocity = 0;
        }

        turret.setPosition(turretAimPosition);
        turret.setTargetVelocity(turretAimVelocity);

        flywheel.update();
        turret.update();
    }

    public final ShotSolver shot = new ShotSolver(FLYWHEEL_MODEL);
    public final CellGeometry cell = new CellGeometry(shot.flight);

    private void shotWindow(boolean goalSet) {

        double exit = CellGeometry.aimZ() - ShooterConstants.SHOT_RISE_INCHES;
        if (goalSet) cell.update(goalCoordinate.x(), goalCoordinate.y(), scoringSideCell, turretPose.x(), turretPose.y(), exit, ShooterConstants.SHOT_LAUNCH_ANGLE_DEGREES);
        flywheel.windowBelow = goalSet ? cell.bandBelow(flywheelTargetVelocity) : FlywheelConstants.FEED_GATE_DEFAULT_BELOW;
        flywheel.windowAbove = goalSet ? cell.bandAbove(flywheelTargetVelocity) : FlywheelConstants.FEED_GATE_DEFAULT_ABOVE;
    }

    private static final FlywheelVelocityModel FLYWHEEL_MODEL = new FlywheelVelocityModel();
    public double shotDistance, shotTime, shotMissInches = Double.NaN, ballSpeed = Double.NaN;

    private static double lastMiss = Double.NaN;
    private static long lastMissNs = Long.MIN_VALUE / 2;

    private static boolean lastMissCovered;

    private static void publishMiss(double miss, boolean covered) {

        lastMiss = miss;
        lastMissCovered = covered;
        lastMissNs = System.nanoTime();
    }

    public static boolean shotWillScore() {

        if (!ShooterConstants.SHOT_MISS_GATE || !lastMissCovered || System.nanoTime() - lastMissNs > 200_000_000L) return true;
        return Math.abs(lastMiss) <= ShooterConstants.SHOT_MISS_TOLERANCE_INCHES;
    }

    public static double getFlywheelTargetVelocityFromInterpolation(double distanceToGoal) {
        return FLYWHEEL_MODEL.velocity(FLYWHEEL_DISTANCES, FLYWHEEL_VELOCITIES, ShooterConstants.FLYWHEEL_FIT_DEGREE, ShooterConstants.FLYWHEEL_FIT_EXTRAPOLATE_INCHES, distanceToGoal);
    }

    public static FlywheelVelocityModel flywheelModel() {
        return FLYWHEEL_MODEL;
    }

    private static double offsetX(double heading) {
        return ShooterConstants.TURRET_POSITIONAL_OFFSET * Math.cos(heading);
    }

    private static double offsetY(double heading) {
        return ShooterConstants.TURRET_POSITIONAL_OFFSET * Math.sin(heading);
    }

    public static Pose getTurretPoseFromBotPose(Pose botPose) {
        return new Pose(botPose.x() + offsetX(botPose.heading()), botPose.y() + offsetY(botPose.heading()), botPose.heading());
    }

    public static Pose getFutureBotPose(double t, Pose botPose, Velocity robotVelocity) {
        return new Pose(botPose.x() + robotVelocity.vx * t, botPose.y() + robotVelocity.vy * t, botPose.heading() + robotVelocity.omega * t);
    }

    public static double getTurretAimRate(Pose botPose, Velocity robotVelocity, Pose goalCoordinate) {

        double ox = offsetX(botPose.heading()), oy = offsetY(botPose.heading());

        double turretVx = robotVelocity.vx - robotVelocity.omega * oy;
        double turretVy = robotVelocity.vy + robotVelocity.omega * ox;

        double dx = goalCoordinate.x() - (botPose.x() + ox);
        double dy = goalCoordinate.y() - (botPose.y() + oy);
        double distanceSquared = dx * dx + dy * dy;

        double bearingRate = distanceSquared < 1 ? 0 : (dy * turretVx - dx * turretVy) / distanceSquared;

        return Math.toDegrees(bearingRate - robotVelocity.omega);
    }

    private void goalAimUpdate() {

        double up = (controller2.dpad_upHasJustBeenPressed ? 1 : 0) - (controller2.dpad_downHasJustBeenPressed ? 1 : 0);
        double right = (controller2.dpad_rightHasJustBeenPressed ? 1 : 0) - (controller2.dpad_leftHasJustBeenPressed ? 1 : 0);
        boolean side = cellChosen ? scoringSideCell : Goal.onScoringSide(currentRobotPose);
        if (up != 0 || right != 0) goal.nudgeFromDriver(side, up * ShooterConstants.GOAL_NUDGE_INCHES, right * ShooterConstants.GOAL_NUDGE_INCHES);
    }

    //+ = more counterclockwise (left). WIPTest's aim marks set it; the match never does
    public double aimTrimDegrees;

    private int relocalizations;
    private double relocalizeRequestedAt = Double.NaN;
    private final WallFix walls = new WallFix(FieldConstants.FIELD_SIZE, FieldConstants.FIELD_WALL_INSET, FieldConstants.ROBOT_CENTER_TO_FRONT, FieldConstants.ROBOT_CENTER_TO_BACK, FieldConstants.ROBOT_CENTER_TO_SIDE);

    //a press while still driving into the corner set a wrong pose (2028-06-11 21:39: 18-52 in/s, x off 7-12 in): wait for the robot to stop
    private void relocalizeWhenStill() {

        if (relocalizeRequestedAt != relocalizeRequestedAt) return;
        Velocity v = follower.velocity();
        double speed = Math.hypot(v.vx, v.vy), spin = Math.abs(Math.toDegrees(v.omega));
        if (speed <= ShooterConstants.RELOCALIZE_STILL_INCHES_PER_SECOND && spin <= ShooterConstants.RELOCALIZE_STILL_DEGREES_PER_SECOND) {
            relocalizeRequestedAt = Double.NaN;
            relocalization(Garden.forAlliance(alliance.getAlliance()).relocalizationPose());
        }
        else if (Clock.seconds() - relocalizeRequestedAt > ShooterConstants.RELOCALIZE_WAIT_SECONDS) {
            relocalizeRequestedAt = Double.NaN;
            Recorder.note("driver", "relocalize ignored: still moving", speed);
            controller1.rumble(3 * GeneralConstants.NORMAL_CONTROLLER_RUMBLE_TIME);
        }
    }

    private void relocalization(Pose reZeroPose) {

        PoseGuard.set(follower, reZeroPose);
        poseKnown = true;
        relocalizations++;
        Recorder.note("driver", "relocalized", relocalizations);
        controller1.rumble(GeneralConstants.NORMAL_CONTROLLER_RUMBLE_TIME);
    }

    //off where A does something else (FlywheelInterpolationTuner)
    public boolean wallSnapButton = true;
    private double wallShift;

    private void fixAtWalls() {

        if (!FieldConstants.WALL_FIX_ENABLED) return;
        Pose p = follower.pose();
        if (wallSnapButton && controller1.aHasJustBeenPressed) {
            Velocity v = follower.velocity();
            boolean slow = Math.hypot(v.vx, v.vy) <= 3 * ShooterConstants.RELOCALIZE_STILL_INCHES_PER_SECOND;
            if (poseKnown && slow && walls.snap(p.x(), p.y(), p.heading(), Math.toRadians(FieldConstants.WALL_SNAP_MAX_TILT_DEGREES), FieldConstants.WALL_SNAP_MAX_GAP_INCHES)) {
                Recorder.note("driver", String.format(java.util.Locale.US, "wall snap: moved (%.1f, %.1f) in, %.1f deg", walls.x - p.x(), walls.y - p.y(), Math.toDegrees(walls.heading - p.heading())));
                relocalization(new Pose(walls.x, walls.y, walls.heading));
            }
            else {
                Recorder.note("driver", "wall snap refused: moving, not square, no wall near or pose unknown");
                controller1.rumble(3 * GeneralConstants.NORMAL_CONTROLLER_RUMBLE_TIME);
            }
            return;
        }
        if (!poseKnown) return;
        double dx = walls.shiftX(p.x(), p.heading()), dy = walls.shiftY(p.y(), p.heading()), tolerance = FieldConstants.WALL_FIX_TOLERANCE_INCHES;
        dx = Math.abs(dx) > tolerance ? dx - Math.signum(dx) * tolerance : 0;
        dy = Math.abs(dy) > tolerance ? dy - Math.signum(dy) * tolerance : 0;
        if (dx == 0 && dy == 0) return;
        SoftPoseLocalizer.shift(dx, dy);
        wallShift += Math.hypot(dx, dy);
        if (wallShift < 1) return;
        Recorder.note("pose", "was through a wall: moved back in", wallShift);
        wallShift = 0;
    }

    public boolean isAutoAimOn() {
        return autoAim;
    }

    public boolean isScoringSideCell() {
        return scoringSideCell;
    }

    public int getSwings() {
        return swings;
    }

    public boolean isTurretLocked() {
        return turretLocked;
    }

    public int getRelocalizations() {
        return relocalizations;
    }

    public boolean isShooterOn() {
        return true;
    }
}
