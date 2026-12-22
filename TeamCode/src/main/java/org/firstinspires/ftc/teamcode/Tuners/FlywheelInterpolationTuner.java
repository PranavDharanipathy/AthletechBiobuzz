package org.firstinspires.ftc.teamcode.Tuners;

import com.acmerobotics.dashboard.FtcDashboard;
import com.acmerobotics.dashboard.config.Config;
import com.acmerobotics.dashboard.telemetry.MultipleTelemetry;
import com.pedropathing.math.Pose;
import com.pedropathing.math.Velocity;
import com.qualcomm.robotcore.eventloop.opmode.TeleOp;

import org.firstinspires.ftc.robotcore.external.Telemetry;
import org.firstinspires.ftc.teamcode.Constants.TurretConstants;
import org.firstinspires.ftc.teamcode.Utility.Recording.Recorder;
import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Field.Garden;
import org.firstinspires.ftc.teamcode.Field.Goal;
import org.firstinspires.ftc.teamcode.Systems.Alliance.Alliance;
import org.firstinspires.ftc.teamcode.Systems.Blocker;
import org.firstinspires.ftc.teamcode.Systems.Drivetrain.Drivetrain;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelVelocityModel;
import org.firstinspires.ftc.teamcode.Systems.Intake.Intake;
import org.firstinspires.ftc.teamcode.Systems.Shooter;
import org.firstinspires.ftc.teamcode.TeleOp.TeleOpBaseOpMode;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Locale;

@Config
@TeleOp(name = "Flywheel Interpolation Tuner", group = "tuning")
public class FlywheelInterpolationTuner extends TeleOpBaseOpMode {

    public static Alliance ALLIANCE = Alliance.RED;
    public static double FLYWHEEL_VELOCITY = 1450;
    public static double VELOCITY_STEP = 10;
    public static double MAX_RECORD_SPEED = 2, MAX_RECORD_YAW = 5;
    public static double AT_SPEED_TICKS = 20;

    private final List<Double> distances = new ArrayList<>();
    private final List<Double> velocities = new ArrayList<>();
    private final FlywheelVelocityModel collected = new FlywheelVelocityModel();
    private final Shooter shooter = new Shooter();
    private final Intake intakeSystem = new Intake().asSubsystem();
    private final Blocker blockerSystem = new Blocker().asSubsystem();

    private Drivetrain drivetrain;
    private Telemetry telemetry;
    private boolean localized, spinning = true, showTable;
    private double distance = Double.NaN;
    private String note = "drive to a spot, stop, tune the speed, A records";
    private String[] tableRows = new String[0];
    private String tableDistances = "", tableVelocities = "";

    @Override
    public void init() {

        telemetry = new MultipleTelemetry(super.telemetry, FtcDashboard.getInstance().getTelemetry());
        initializeComponents(ALLIANCE);
        applyComponentTraits();
        drivetrain = createDrivetrain();
        intakeSystem.provideComponents(new Intake(intake, fiArm, dropdown), controller1);
        blockerSystem.provideComponents(blocker, controller1, flywheel, turret);
        shooter.provideComponents(flywheel, turret, follower);
        turret.setVolts(0, 0);
        recorder.channel("interp", "velocity", "ticks/s", "speed being tried", () -> FLYWHEEL_VELOCITY);
        recorder.channel("interp", "points", "", "recorded so far", () -> distances.size());
        record(shooter, blockerSystem, intakeSystem, drivetrain);
        setUpLynxModule();
    }

    @Override
    public void init_loop() {

        super.init_loop();
        controller1.getInformation();
        if (controller1.xHasJustBeenPressed) ALLIANCE = Alliance.BLUE;
        if (controller1.bHasJustBeenPressed) ALLIANCE = Alliance.RED;
        alliance.setAlliance(ALLIANCE);

        telemetry.addLine("FLYWHEEL INTERPOLATION TUNER");
        telemetry.addLine();
        telemetry.addLine("Alliance:  " + ALLIANCE + "      (X = BLUE,  B = RED)");
        telemetry.addLine();
        telemetry.addLine("Before START: turret straight forward, balls clear of the flywheel.");
        telemetry.addLine("After START: drive into the " + ALLIANCE + " GARDEN corner, press MAIN (PS / guide).");
        telemetry.addLine("Everything else is on this gamepad; the controls are on screen.");
        telemetry.update();
    }

    @Override
    public void start() {

        alliance.setAlliance(ALLIANCE);
        Recorder.note("interp", "alliance " + ALLIANCE);
        flywheel.reset();
    }

    @Override
    public void loop() {

        clearCacheOfLynxModule();
        controller1.getInformation();
        follower.update();
        intakeSystem.update();
        drivetrain.update();

        if (controller1.main_buttonHasJustBeenPressed) localize();
        if (!localized) {
            blockerSystem.setState(Blocker.BlockerState.BLOCK);
            showLocalize();
            telemetry.update();
            return;
        }

        handleButtons();
        shooter.manualFlywheelVelocity = FLYWHEEL_VELOCITY;
        if (spinning) blockerSystem.update();
        else blockerSystem.setState(Blocker.BlockerState.BLOCK);
        shooter.updateAutonomous(spinning);
        distance = Goal.isSet(shooter.goalCoordinate) ? shooter.shotDistance : Double.NaN;

        if (controller1.aHasJustBeenPressed) record();
        if (controller1.xHasJustBeenPressed) undo();

        if (showTable) showTable();
        else showLive();
        telemetry.update();
    }

    private void handleButtons() {

        if (controller1.bHasJustBeenPressed) {
            spinning = !spinning;
            note = spinning ? "flywheel ON" : "flywheel OFF";
        }
        if (controller1.optionsHasJustBeenPressed) showTable = !showTable;
        if (controller1.dpad_upHasJustBeenPressed) FLYWHEEL_VELOCITY += VELOCITY_STEP;
        if (controller1.dpad_downHasJustBeenPressed) FLYWHEEL_VELOCITY = Math.max(0, FLYWHEEL_VELOCITY - VELOCITY_STEP);
        if (controller1.yHasJustBeenPressed) {
            if (turret.isEncoderFrozen()) {
                turret.rearm();
                Recorder.note("driver", "turret re-armed after a cutoff");
                note = "turret re-armed";
            }
            else {
                double table = Shooter.getFlywheelTargetVelocityFromInterpolation(distance);
                if (table == table) {
                    FLYWHEEL_VELOCITY = Math.round(table);
                    note = String.format(Locale.US, "speed set to the table's %.0f", FLYWHEEL_VELOCITY);
                }
                else note = "no table speed here (no goal)";
            }
        }
    }

    private void localize() {

        org.firstinspires.ftc.teamcode.Utility.PoseGuard.set(follower, Garden.forAlliance(alliance.getAlliance()).relocalizationPose());
        shooter.wallSnapButton = false;
        if (!localized) shooter.start(alliance);
        localized = true;
        note = "localized at " + poseText(follower.pose());
    }

    private void record() {

        Velocity v = follower.velocity();
        if (Math.hypot(v.vx, v.vy) > MAX_RECORD_SPEED || Math.abs(Math.toDegrees(v.omega)) > MAX_RECORD_YAW) {
            note = "NOT recorded: stop the robot first";
            return;
        }
        if (!spinning || distance != distance) {
            note = "NOT recorded: flywheel off or no goal";
            return;
        }
        distances.add(distance);
        velocities.add(FLYWHEEL_VELOCITY);
        Recorder.note("interp", "point " + Math.round(FLYWHEEL_VELOCITY), distance);
        note = String.format(Locale.US, "recorded %.1f in -> %.0f", distance, FLYWHEEL_VELOCITY);
        refreshTable();
    }

    private void undo() {

        if (distances.isEmpty()) {
            note = "nothing to undo";
            return;
        }
        double d = distances.remove(distances.size() - 1);
        double v = velocities.remove(velocities.size() - 1);
        Recorder.note("interp", "removed last", distances.size());
        note = String.format(Locale.US, "removed %.1f in -> %.0f", d, v);
        refreshTable();
    }

    private void refreshTable() {

        int n = distances.size();
        Integer[] order = new Integer[n];
        for (int i = 0; i < n; i++) order[i] = i;
        Arrays.sort(order, (a, b) -> Double.compare(distances.get(a), distances.get(b)));
        tableRows = new String[n];
        StringBuilder ds = new StringBuilder(), vs = new StringBuilder();
        for (int k = 0; k < n; k++) {
            int i = order[k];
            tableRows[k] = String.format(Locale.US, "%2d.   %5.1f in   ->   %4.0f", k + 1, distances.get(i), velocities.get(i));
            if (k > 0) {
                ds.append(", ");
                vs.append(", ");
            }
            ds.append(String.format(Locale.US, "%.1f", distances.get(i)));
            vs.append(String.format(Locale.US, "%.1f", velocities.get(i)));
        }
        tableDistances = ds.toString();
        tableVelocities = vs.toString();
    }

    private void showLocalize() {

        telemetry.addLine("INTERP TUNER  |  " + ALLIANCE);
        telemetry.addLine();
        telemetry.addLine("1. Drive into the " + ALLIANCE + " GARDEN corner:");
        telemetry.addLine("    front on the GARDEN's wall, side on the other wall.");
        telemetry.addLine("2. Press MAIN (PS / guide). Then it aims and spins up.");
        telemetry.addLine();
        telemetry.addLine("Pose  " + poseText(follower.pose()));
    }

    private void alerts() {

        if (!TurretConstants.TURRET_ENABLED) telemetry.addLine("!! TURRET DISABLED (TurretConstants.TURRET_ENABLED)");
        else if (turret.isEncoderFrozen()) telemetry.addLine("!! TURRET CUT OFF (jam or encoder). Free it, then Y re-arms");
        if (flywheel.isEncoderDead()) telemetry.addLine("!! FLYWHEEL ENCODER NOT READING: speeds are not real, don't record");
    }

    private void showLive() {

        double actual = flywheel.getCurrentVelocity();
        boolean atSpeed = spinning && Math.abs(actual - FLYWHEEL_VELOCITY) <= AT_SPEED_TICKS;
        Velocity v = follower.velocity();
        boolean still = Math.hypot(v.vx, v.vy) <= MAX_RECORD_SPEED && Math.abs(Math.toDegrees(v.omega)) <= MAX_RECORD_YAW;
        double table = Shooter.getFlywheelTargetVelocityFromInterpolation(distance);
        double mine = collected.velocity(distances, velocities, ShooterConstants.FLYWHEEL_FIT_DEGREE, 0, distance);

        telemetry.addLine("INTERP TUNER  |  " + ALLIANCE + "  |  " + distances.size() + " points");
        alerts();
        telemetry.addLine("> " + note);
        telemetry.addLine();
        telemetry.addLine(String.format(Locale.US, "DISTANCE   %.1f in   (%s cell)", distance, Goal.onScoringSide(follower.pose()) ? "scoring-side" : "audience-side"));
        telemetry.addLine(String.format(Locale.US, "SPEED      %.0f", FLYWHEEL_VELOCITY));
        telemetry.addLine(spinning ? String.format(Locale.US, "ACTUAL     %.0f   %s", actual, atSpeed ? "AT SPEED" : "spinning up") : "ACTUAL     flywheel OFF (B)");
        telemetry.addLine(String.format(Locale.US, "TABLE      %s%s", table == table ? String.format(Locale.US, "%.0f  (you %+.0f)", table, FLYWHEEL_VELOCITY - table) : "-", mine == mine ? String.format(Locale.US, "   your fit %.0f", mine) : ""));
        telemetry.addLine("READY      " + (still ? "still" : "MOVING") + "  |  turret " + (turret.isOnTarget() ? "on target" : "AIMING"));
        telemetry.addLine();
        telemetry.addLine("^v speed +/-" + Math.round(VELOCITY_STEP) + "  Y table speed");
        telemetry.addLine("A record  X undo  START table");
        telemetry.addLine("B flywheel  MAIN relocalize");
        telemetry.addLine("LT intake  RT shoot  RB reverse  LB FIArm");
    }

    private void showTable() {

        telemetry.addLine("TABLE  |  " + distances.size() + " points, by distance  |  START back");
        alerts();
        telemetry.addLine("> " + note);
        telemetry.addLine();
        if (tableRows.length == 0) telemetry.addLine("no points yet (A records)");
        for (String row : tableRows) telemetry.addLine(row);
        telemetry.addLine();
        collected.velocity(distances, velocities, ShooterConstants.FLYWHEEL_FIT_DEGREE, 0, distance);
        telemetry.addLine("Your fit:  " + collected.describe());
        telemetry.addLine();
        telemetry.addLine("Copy into ShooterConstants:");
        telemetry.addLine("FLYWHEEL_DISTANCES = " + tableDistances);
        telemetry.addLine("FLYWHEEL_VELOCITIES = " + tableVelocities);
        telemetry.addLine("(or: python tools/robot_log.py interp <run>)");
        telemetry.addLine();
        telemetry.addLine("X undo last  |  all controls still work here");
    }

    private static String poseText(Pose p) {
        return String.format(Locale.US, "x %.1f  y %.1f  heading %.0f deg", p.x(), p.y(), Math.toDegrees(p.heading()));
    }

    @Override
    public void stop() {

        flywheel.setVelocity(0, true);
        flywheel.update();
        super.stop();
    }
}
