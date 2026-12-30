package org.firstinspires.ftc.teamcode.Tuners;

import com.acmerobotics.dashboard.FtcDashboard;
import com.acmerobotics.dashboard.config.Config;
import com.acmerobotics.dashboard.telemetry.MultipleTelemetry;
import com.pedropathing.math.Pose;
import com.pedropathing.math.Velocity;
import com.qualcomm.robotcore.eventloop.opmode.TeleOp;

import org.firstinspires.ftc.robotcore.external.Telemetry;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Constants.GeneralConstants;
import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Constants.TurretConstants;
import org.firstinspires.ftc.teamcode.Field.Garden;
import org.firstinspires.ftc.teamcode.Field.Goal;
import org.firstinspires.ftc.teamcode.Systems.Alliance.Alliance;
import org.firstinspires.ftc.teamcode.Systems.Blocker;
import org.firstinspires.ftc.teamcode.Systems.Drivetrain.Drivetrain;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelModel;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelPIDVSCoefficients;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelVelocityModel;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.ShotTableFit;
import org.firstinspires.ftc.teamcode.Systems.Intake.Intake;
import org.firstinspires.ftc.teamcode.Systems.Shooter;
import org.firstinspires.ftc.teamcode.TeleOp.TeleOpBaseOpMode;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.FlywheelSession;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.ShotTuneEngine;
import org.firstinspires.ftc.teamcode.Utility.Clock;
import org.firstinspires.ftc.teamcode.Utility.PoseGuard;
import org.firstinspires.ftc.teamcode.Utility.Recording.Recorder;
import org.firstinspires.ftc.teamcode.Utility.TemporalLog.TemporalLog;

import java.text.SimpleDateFormat;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Date;
import java.util.List;
import java.util.Locale;
import java.util.Map;

@Config
@TeleOp(name = "Flywheel Shot Tuner", group = "tuning")
public class FlywheelInterpolationTuner extends TeleOpBaseOpMode {

    public static Alliance ALLIANCE = Alliance.RED;
    public static boolean ALLOW_WITHOUT_WHEEL = false;
    public static double FLYWHEEL_VELOCITY = 1450;
    public static double VELOCITY_STEP = 10;
    public static double MAX_RECORD_SPEED = 2, MAX_RECORD_YAW = 5;
    public static double AT_SPEED_TICKS = 20;
    private static final double READY_TICKS = 60, UNDO_WAIT = 1.5;
    private double discardedAt = Double.NEGATIVE_INFINITY;

    private static final int PAGE_SHOTS = 0, PAGE_MANUAL = 1, PAGE_TABLE = 2;
    private static final String[] ROWS = {"IN", "SHORT / too low", "LONG / too high", "WIDE (left/right)", "STAYED in robot"};

    private final List<Double> distances = new ArrayList<>();
    private final List<Double> velocities = new ArrayList<>();
    private final FlywheelVelocityModel collected = new FlywheelVelocityModel();
    private final Shooter shooter = new Shooter();
    private final Intake intakeSystem = new Intake().asSubsystem();
    private final Blocker blockerSystem = new Blocker().asSubsystem();
    private final int[] counts = new int[ROWS.length];

    private Drivetrain drivetrain;
    private Telemetry telemetry;
    private ShotTuneEngine engine;
    private FlywheelSession session;
    private Map<String, String> wheel;
    private boolean localized, spinning = true, refused;
    private int page = PAGE_SHOTS, row = 1, seenContacts;
    private double distance = Double.NaN, target = Double.NaN;
    private String note = "";
    private String wheelText = "", wheelRun = "", saved = "";
    private String[] tableRows = new String[0];
    private String tableDistances = "", tableVelocities = "";

    @Override
    public void init() {

        super.telemetry.setDisplayFormat(Telemetry.DisplayFormat.MONOSPACE);
        telemetry = new MultipleTelemetry(super.telemetry, FtcDashboard.getInstance().getTelemetry());
        initializeComponents(ALLIANCE);
        applyComponentTraits();
        drivetrain = createDrivetrain();
        intakeSystem.provideComponents(new Intake(intake, fiArm, dropdown), controller1);
        intakeSystem.shootOnRightTrigger = true;
        blockerSystem.provideComponents(blocker, controller1, flywheel, turret);
        shooter.provideComponents(flywheel, turret, follower);
        turret.setVolts(0, 0);
        clearCounts();
        engine = new ShotTuneEngine(new ShotTableFit(), tableDistances());
        //only for saving the result: the run is recorded by this OpMode's own recorder, so its second one never starts
        session = new FlywheelSession("FlywheelShotTuner", "agent", this);
        TemporalLog.close();
        wheel = FlywheelSession.latestWheel();
        wheelText = applyWheel();
        recorder.channel("interp", "velocity", "ticks/s", "speed being run", () -> target);
        recorder.channel("interp", "points", "", "recorded by hand", () -> distances.size());
        recorder.channel("shot_tune", "phase", "", "station 0, verify 1, done 2, failed 3", () -> engine.phase().ordinal());
        recorder.channel("shot_tune", "step", "", "waiting 0, shooting 1, counting 2", () -> engine.step().ordinal());
        record(shooter, blockerSystem, intakeSystem, drivetrain);
        setUpLynxModule();
    }

    private static double[] tableDistances() {

        double[] d = new double[ShooterConstants.FLYWHEEL_DISTANCES.size()];
        for (int i = 0; i < d.length; i++) d[i] = ShooterConstants.FLYWHEEL_DISTANCES.get(i);
        return d;
    }

    //puts the newest wheel result on the live flywheel; wheel is null after if it can't be used
    private String applyWheel() {

        if (wheel == null) return "NO WHEEL RESULT on this robot";
        try {
            FlywheelModel m = new FlywheelModel();
            m.accelPerVolt = value("accel_per_volt");
            m.kv = value("kv");
            m.ks = value("ks");
            m.f0 = value("friction_f0");
            m.f1 = value("friction_f1");
            m.f2 = value("friction_f2");
            m.softness = value("softness");
            FlywheelPIDVSCoefficients b = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS;
            FlywheelPIDVSCoefficients c = new FlywheelPIDVSCoefficients(value("kp_far"), value("kp_close"), b.kiFar, b.kiClose, value("kd"), m.kv, m.ks, b.ksSignWidth, b.iSwitch, b.pSwitch, b.kISmash, b.minP, value("max_p"), b.minI, b.maxI, b.minD, b.maxD);
            if (!m.usable()) throw new IllegalArgumentException("model makes no sense");
            flywheel.setVelocityPIDVSCoefficients(c);
            flywheel.setModel(m);
            String top = wheel.get("top_speed");
            double reached = top == null ? Double.NaN : Double.parseDouble(top.trim());
            ShotTuneEngine.wheelTop = reached > 0 ? reached : Double.POSITIVE_INFINITY;
            String run = wheel.get("run");
            wheelRun = run != null ? run : new SimpleDateFormat("yyyyMMdd-HHmmss", Locale.US).format(new Date(FlywheelSession.LATEST_WHEEL.lastModified()));
            return "wheel result " + wheelRun + " on the flywheel";
        }
        catch (RuntimeException e) {
            wheel = null;
            return "WHEEL RESULT UNUSABLE: " + e.getMessage();
        }
    }

    private double value(String key) {

        String text = wheel.get(key);
        if (text == null) throw new IllegalArgumentException("it has no " + key);
        double v = Double.parseDouble(text.trim());
        if (Double.isNaN(v) || Double.isInfinite(v)) throw new IllegalArgumentException(key + " is " + text);
        return v;
    }

    @Override
    public void init_loop() {

        super.init_loop();
        controller1.getInformation();
        if (controller1.xHasJustBeenPressed) ALLIANCE = Alliance.BLUE;
        if (controller1.bHasJustBeenPressed) ALLIANCE = Alliance.RED;
        alliance.setAlliance(ALLIANCE);

        telemetry.addLine("FLYWHEEL SHOT TUNER");
        telemetry.addLine(wheelText);
        if (wheel == null) telemetry.addLine(ALLOW_WITHOUT_WHEEL ? "ALLOW_WITHOUT_WHEEL is on: using the built-in numbers" : "WILL NOT SHOOT. Run Flywheel Autotuner first (or dashboard ALLOW_WITHOUT_WHEEL)");
        telemetry.addLine();
        telemetry.addLine("Alliance:  " + ALLIANCE + "      (X = BLUE,  B = RED)");
        telemetry.addLine("Before START: turret straight forward, balls clear of the flywheel.");
        telemetry.addLine("After START: drive into the " + ALLIANCE + " GARDEN corner, press MAIN (PS / guide).");
        telemetry.update();
    }

    @Override
    public void start() {

        alliance.setAlliance(ALLIANCE);
        Recorder.note("interp", "alliance " + ALLIANCE);
        refused = wheel == null && !ALLOW_WITHOUT_WHEEL;
        flywheel.reset();
        seenContacts = flywheel.getContacts();
    }

    @Override
    public void loop() {

        clearCacheOfLynxModule();
        controller1.getInformation();
        follower.update();
        intakeSystem.update();
        drivetrain.update();

        if (controller1.main_buttonHasJustBeenPressed) localize();
        if (refused || !localized) {
            blockerSystem.setState(Blocker.BlockerState.BLOCK);
            flywheel.setVelocity(0, true);
            flywheel.update();
            if (refused) showRefused();
            else showLocalize();
            telemetry.update();
            return;
        }

        boolean still = still();
        handleButtons(still);
        target = runSpeed();
        boolean spin = spinning && !(page == PAGE_SHOTS && engine.phase() == ShotTuneEngine.Phase.FAILED);
        shooter.manualFlywheelVelocity = target;
        //a ball shot before the wheel is up would be fitted as if it was at the set speed: shut until it is, then the burst runs free
        boolean ready = page != PAGE_SHOTS || engine.phase() == ShotTuneEngine.Phase.DONE || engine.step() != ShotTuneEngine.Step.WAIT || !flywheel.isEncoderDead() && Math.abs(flywheel.getCurrentVelocity() - target) <= READY_TICKS;
        if (spin && ready) blockerSystem.update();
        else {
            blockerSystem.setState(Blocker.BlockerState.BLOCK);
            flywheel.setFeeding(false);
        }
        shooter.updateAutonomous(spin);
        distance = Goal.isSet(shooter.goalCoordinate) ? shooter.shotDistance : Double.NaN;

        if (page == PAGE_SHOTS && spin) watchBalls(still, ready);
        else seenContacts = flywheel.getContacts();

        if (page == PAGE_SHOTS) showShots(still);
        else if (page == PAGE_MANUAL) showManual(still);
        else showTable();
        telemetry.update();
    }

    private boolean still() {

        Velocity v = follower.velocity();
        return Math.hypot(v.vx, v.vy) <= MAX_RECORD_SPEED && Math.abs(Math.toDegrees(v.omega)) <= MAX_RECORD_YAW;
    }

    private double runSpeed() {

        double speed = page == PAGE_SHOTS ? engine.speed(distance) : FLYWHEEL_VELOCITY;
        //NaN would make the Shooter use the old table
        if (speed != speed) speed = FLYWHEEL_VELOCITY;
        return Math.max(0, Math.min(speed, ShotTuneEngine.maxSpeed()));
    }

    private void watchBalls(boolean still, boolean ready) {

        ShotTuneEngine.Step before = engine.step();
        engine.trigger(Clock.seconds(), ready && controller1.right_trigger(GeneralConstants.TRIGGER_THRESHOLD), distance, target, still);
        int contacts = flywheel.getContacts();
        if (contacts != seenContacts) engine.contact(flywheel.lastContactSpeed);
        seenContacts = contacts;
        if (engine.step() == ShotTuneEngine.Step.COUNT && before == ShotTuneEngine.Step.SHOOTING) controller1.rumble(GeneralConstants.NORMAL_CONTROLLER_RUMBLE_TIME);
    }

    private void handleButtons(boolean still) {

        if (controller1.optionsHasJustBeenPressed) {
            if (page == PAGE_SHOTS && target == target) FLYWHEEL_VELOCITY = Math.round(target);
            page = (page + 1) % 3;
            note = "";
        }
        if (controller1.bHasJustBeenPressed) {
            spinning = !spinning;
            note = spinning ? "flywheel ON" : "flywheel OFF";
        }
        if (controller1.yHasJustBeenPressed && turret.isEncoderFrozen()) {
            turret.rearm();
            Recorder.note("driver", "turret re-armed after a cutoff");
            note = "turret re-armed";
            return;
        }
        if (page == PAGE_SHOTS) shotButtons(still);
        else if (page == PAGE_MANUAL) manualButtons(still);
        else if (controller1.xHasJustBeenPressed) undoPoint();
    }

    private void shotButtons(boolean still) {

        if (engine.step() == ShotTuneEngine.Step.COUNT) {
            if (controller1.dpad_upHasJustBeenPressed) row = row <= 1 ? ROWS.length - 1 : row - 1;
            if (controller1.dpad_downHasJustBeenPressed) row = row >= ROWS.length - 1 ? 1 : row + 1;
            if (controller1.dpad_rightHasJustBeenPressed && counts[0] > 0) counts[row]++;
            if (controller1.dpad_leftHasJustBeenPressed) counts[row] = Math.max(0, counts[row] - 1);
            //only the misses are entered, the rest went in
            counts[0] = ShotTuneEngine.BALLS - counts[1] - counts[2] - counts[3] - counts[4];
            if (controller1.yHasJustBeenPressed) submit();
            if (controller1.xHasJustBeenPressed) {
                engine.discard();
                discardedAt = Clock.seconds();
                clearCounts();
                note = "";
            }
            return;
        }
        if (controller1.aHasJustBeenPressed && spinning) engine.countNow(distance, target, still);
        //a second X right after throwing a burst away would take the good one before it too
        if (controller1.xHasJustBeenPressed && engine.step() == ShotTuneEngine.Step.WAIT && Clock.seconds() - discardedAt > UNDO_WAIT && engine.undo()) {
            Recorder.note("shot_tune", "undo", engine.bursts().size());
            note = "";
            save();
        }
    }

    private void submit() {

        if (!engine.submit(counts[0], counts[1], counts[2], counts[3], counts[4])) {
            note = "counts must add up to " + ShotTuneEngine.BALLS;
            return;
        }
        ShotTuneEngine.Burst b = engine.bursts().get(engine.bursts().size() - 1);
        Recorder.note("shot_tune", "burst in " + b.in + " short " + b.shortBalls + " long " + b.longBalls + " wide " + b.wide + " stayed " + b.stayed, b.wheel);
        clearCounts();
        note = "";
        save();
    }

    private void clearCounts() {

        Arrays.fill(counts, 0);
        counts[0] = ShotTuneEngine.BALLS;
        row = 1;
    }

    private void save() {

        List<String> lines = new ArrayList<>();
        lines.add(wheelText);
        for (ShotTuneEngine.Burst b : engine.bursts()) lines.add(String.format(Locale.US, "%.1f in at %.0f: in %d short %d long %d wide %d stayed %d", b.distance, b.wheel, b.in, b.shortBalls, b.longBalls, b.wide, b.stayed));
        if (!engine.failure().isEmpty()) lines.add("FAILED: " + engine.failure());
        saved = session.save(lines, engine.result(wheelRun));
    }

    private void manualButtons(boolean still) {

        if (controller1.dpad_upHasJustBeenPressed) FLYWHEEL_VELOCITY += VELOCITY_STEP;
        if (controller1.dpad_downHasJustBeenPressed) FLYWHEEL_VELOCITY = Math.max(0, FLYWHEEL_VELOCITY - VELOCITY_STEP);
        if (controller1.yHasJustBeenPressed) {
            double table = Shooter.getFlywheelTargetVelocityFromInterpolation(distance);
            if (table == table) {
                FLYWHEEL_VELOCITY = Math.round(table);
                note = String.format(Locale.US, "speed set to the table's %.0f", FLYWHEEL_VELOCITY);
            }
            else note = "no table speed here (no goal)";
        }
        if (controller1.aHasJustBeenPressed) recordPoint(still);
        if (controller1.xHasJustBeenPressed) undoPoint();
    }

    private void localize() {

        if (!still()) {
            note = "NOT localized: stop the robot in the corner, press again";
            Recorder.note("interp", note);
            return;
        }
        PoseGuard.set(follower, Garden.forAlliance(alliance.getAlliance()).relocalizationPose());
        shooter.wallSnapButton = false;
        if (!localized) shooter.start(alliance);
        localized = true;
        note = "localized at " + poseText(follower.pose());
    }

    private void recordPoint(boolean still) {

        if (!still) {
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

    private void undoPoint() {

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

    private void showRefused() {

        telemetry.addLine("FLYWHEEL SHOT TUNER: NOT SHOOTING");
        telemetry.addLine(wheelText);
        telemetry.addLine();
        telemetry.addLine("Stop. Run 'Flywheel Autotuner' until it passes, then start this again.");
        telemetry.addLine("(Only if you know why: dashboard ALLOW_WITHOUT_WHEEL, then INIT again.)");
    }

    private void showLocalize() {

        telemetry.addLine("SHOT TUNER  |  " + ALLIANCE);
        telemetry.addLine();
        telemetry.addLine("1. Drive into the " + ALLIANCE + " GARDEN corner:");
        telemetry.addLine("    front on the GARDEN's wall, side on the other wall.");
        telemetry.addLine("2. Press MAIN (PS / guide). Then it aims and spins up.");
        telemetry.addLine();
        if (!note.isEmpty()) telemetry.addLine("> " + note);
        telemetry.addLine("Pose  " + poseText(follower.pose()));
    }

    private void alerts() {

        if (!TurretConstants.TURRET_ENABLED) telemetry.addLine("!! TURRET DISABLED (TurretConstants.TURRET_ENABLED)");
        else if (turret.isEncoderFrozen()) telemetry.addLine("!! TURRET CUT OFF (jam or encoder). Free it, then Y re-arms");
        if (flywheel.isEncoderDead()) telemetry.addLine("!! FLYWHEEL ENCODER NOT READING: don't shoot, fix the cable");
        if (!flywheel.getSpeedReader().driverLine().isEmpty()) telemetry.addLine(flywheel.getSpeedReader().driverLine());
        if (flywheel.isOverspeed()) telemetry.addLine("!! FLYWHEEL OVERSPEED: power cut");
        if (wheel == null) telemetry.addLine("!! NO WHEEL RESULT: built-in numbers");
        if (!saved.isEmpty()) telemetry.addLine("!! " + saved);
    }

    private void showShots(boolean still) {

        telemetry.addLine("SHOT TUNER  |  " + ALLIANCE + "  |  " + (engine.phase() == ShotTuneEngine.Phase.STATION ? String.format(Locale.US, "station %.0f in, burst %d of max %d", engine.wanted(), engine.stationBursts() + 1, ShotTuneEngine.MAX_BURSTS) : engine.phase().toString()));
        alerts();
        double fitSpeed = engine.speed(distance);
        if (fitSpeed != fitSpeed) telemetry.addLine("!! NO SPEED from the fit here: don't shoot, move to another spot");
        telemetry.addLine();
        telemetry.addLine(spinning ? engine.instruction(distance, still, turret.isOnTarget(), flywheel.getCurrentVelocity(), target, AT_SPEED_TICKS) : "FLYWHEEL OFF (B)");
        telemetry.addLine("The CELL on YOUR half must be UP (it tips after ~8 balls). If it is down, reset it or use the other half");
        if (!engine.note().isEmpty()) telemetry.addLine("> " + engine.note());
        if (!note.isEmpty()) telemetry.addLine("> " + note);
        telemetry.addLine();
        if (engine.step() == ShotTuneEngine.Step.COUNT) {
            for (int k = 0; k < ROWS.length; k++) {
                telemetry.addLine(String.format(Locale.US, k == 0 ? " %s %-18s   %d" : " %s %-18s < %d >", k == row ? ">>" : "  ", ROWS[k], counts[k]));
            }
            telemetry.addLine("Enter only the MISSES, then [Y]. All in = just [Y]");
            telemetry.addLine("^v row  <> count  X throw this burst away");
            return;
        }
        telemetry.addLine(String.format(Locale.US, "DISTANCE %.1f in   SPEED %.0f   ACTUAL %.0f", distance, target, flywheel.getCurrentVelocity()));
        if (engine.table() != null) showResultTable();
        telemetry.addLine();
        telemetry.addLine("A count now  X undo burst  START pages  B flywheel");
        telemetry.addLine("MAIN relocalize  RT shoot  LT intake  RB reverse  LB FIArm");
    }

    private void showResultTable() {

        double[] d = engine.tableDistances(), v = engine.table();
        telemetry.addLine();
        for (int i = 0; i < d.length; i++) telemetry.addLine(String.format(Locale.US, "  %3.0f in  %4.0f", d[i], v[i]));
        telemetry.addLine(engine.phase() == ShotTuneEngine.Phase.DONE ? "Connect to the computer and build to use it in matches." : "Not used until the check passes.");
    }

    private void showManual(boolean still) {

        double actual = flywheel.getCurrentVelocity();
        boolean atSpeed = spinning && Math.abs(actual - FLYWHEEL_VELOCITY) <= AT_SPEED_TICKS;
        double table = Shooter.getFlywheelTargetVelocityFromInterpolation(distance);
        double mine = collected.velocity(distances, velocities, ShooterConstants.FLYWHEEL_FIT_DEGREE, 0, distance);

        telemetry.addLine("BY HAND  |  " + ALLIANCE + "  |  " + distances.size() + " points");
        alerts();
        if (!note.isEmpty()) telemetry.addLine("> " + note);
        telemetry.addLine();
        telemetry.addLine(String.format(Locale.US, "DISTANCE   %.1f in   (%s cell)", distance, Goal.onScoringSide(follower.pose()) ? "scoring-side" : "audience-side"));
        telemetry.addLine(String.format(Locale.US, "SPEED      %.0f", FLYWHEEL_VELOCITY));
        telemetry.addLine(spinning ? String.format(Locale.US, "ACTUAL     %.0f   %s", actual, atSpeed ? "AT SPEED" : "spinning up") : "ACTUAL     flywheel OFF (B)");
        telemetry.addLine(String.format(Locale.US, "TABLE      %s%s", table == table ? String.format(Locale.US, "%.0f  (you %+.0f)", table, FLYWHEEL_VELOCITY - table) : "-", mine == mine ? String.format(Locale.US, "   your fit %.0f", mine) : ""));
        telemetry.addLine("READY      " + (still ? "still" : "MOVING") + "  |  turret " + (turret.isOnTarget() ? "on target" : "AIMING"));
        telemetry.addLine();
        telemetry.addLine("^v speed +/-" + Math.round(VELOCITY_STEP) + "  Y table speed  A record  X undo");
        telemetry.addLine("START pages  B flywheel  MAIN relocalize");
        telemetry.addLine("RT shoot  LT intake  RB reverse  LB FIArm");
    }

    private void showTable() {

        telemetry.addLine("HAND TABLE  |  " + distances.size() + " points, by distance  |  START next page");
        alerts();
        if (!note.isEmpty()) telemetry.addLine("> " + note);
        telemetry.addLine();
        if (tableRows.length == 0) telemetry.addLine("no points yet (BY HAND page, A records)");
        for (String line : tableRows) telemetry.addLine(line);
        telemetry.addLine();
        collected.velocity(distances, velocities, ShooterConstants.FLYWHEEL_FIT_DEGREE, 0, distance);
        telemetry.addLine("Your fit:  " + collected.describe());
        telemetry.addLine();
        telemetry.addLine("Copy into ShooterConstants:");
        telemetry.addLine("FLYWHEEL_DISTANCES = " + tableDistances);
        telemetry.addLine("FLYWHEEL_VELOCITIES = " + tableVelocities);
        telemetry.addLine("(or: python tools/robot_log.py interp <run>)");
        telemetry.addLine();
        telemetry.addLine("X undo last");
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
