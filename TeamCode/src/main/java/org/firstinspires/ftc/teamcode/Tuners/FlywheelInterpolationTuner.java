package org.firstinspires.ftc.teamcode.Tuners;

import com.acmerobotics.dashboard.FtcDashboard;
import com.acmerobotics.dashboard.config.Config;
import com.acmerobotics.dashboard.telemetry.MultipleTelemetry;
import com.pedropathing.math.Pose;
import com.pedropathing.math.Velocity;
import com.qualcomm.robotcore.eventloop.opmode.TeleOp;

import org.firstinspires.ftc.robotcore.external.Telemetry;
import org.firstinspires.ftc.robotcore.internal.system.AppUtil;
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
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.CameraBurst;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.CornerCheck;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.FlywheelSession;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.ShotTuneEngine;
import org.firstinspires.ftc.teamcode.Utility.Clock;
import org.firstinspires.ftc.teamcode.Utility.HubRecovery;
import org.firstinspires.ftc.teamcode.Utility.PoseGuard;
import org.firstinspires.ftc.teamcode.Utility.Recording.Recorder;
import org.firstinspires.ftc.teamcode.Utility.ShotLink.PadWatch;
import org.firstinspires.ftc.teamcode.Utility.ShotLink.ShotLink;
import org.firstinspires.ftc.teamcode.Utility.ShotLink.ShotWire;
import org.firstinspires.ftc.teamcode.Utility.TemporalLog.TemporalLog;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.text.SimpleDateFormat;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Date;
import java.util.LinkedHashMap;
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

    private static final int PAGE_SHOTS = 0, PAGE_MANUAL = 1, PAGE_TABLE = 2, PAGE_CAMERA = 3;
    private static final String[] ROWS = {"IN", "SHORT / too low", "LONG / too high", "WIDE (left/right)", "STAYED in robot"};

    private final List<Double> distances = new ArrayList<>();
    private final List<Double> velocities = new ArrayList<>();
    private final FlywheelVelocityModel collected = new FlywheelVelocityModel();
    private final Shooter shooter = new Shooter();
    private final Intake intakeSystem = new Intake().asSubsystem();
    private final Blocker blockerSystem = new Blocker().asSubsystem();
    private final int[] counts = new int[ROWS.length];
    private CornerCheck corner = new CornerCheck();
    private double drivenBefore;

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

    //Shot Cam (SHOTLINK.md). Until a laptop has spoken none of it changes what this tuner does
    private static final double MAX_POSE_AGE = 240, MAX_POSE_INCHES = 300, POSE_JUMP_INCHES = 3, HUB_FAULT_SECONDS = 2;
    private CameraBurst burst;
    private ShotLink link;
    private final PadWatch pads = new PadWatch();
    private final ShotWire.State state = new ShotWire.State();
    private ShotWire.Want want = new ShotWire.Want();
    private CameraBurst.Step lastStep = CameraBurst.Step.WAIT_LAPTOP;
    private String bigLine = "";
    private boolean cameraOpened, cameraSaved, poseJumped, wasPermitted, started;
    private double loopAt, lastLoopAt = Double.NaN, localizedAt = Double.NaN, driven, lastX = Double.NaN, lastY = Double.NaN, hubResetAt = Double.NEGATIVE_INFINITY, openedAt, publishSeconds;
    private int hubResets = HubRecovery.count;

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
        engine = new ShotTuneEngine(new ShotTableFit(), ShotTuneEngine.wholeTable(ShooterConstants.FLYWHEEL_DISTANCES));
        engine.relocalizes = true;
        //only for saving the result: the run is recorded by this OpMode's own recorder, so its second one never starts
        session = new FlywheelSession("FlywheelShotTuner", "agent", this);
        TemporalLog.close();
        wheel = FlywheelSession.latestWheel();
        wheelText = applyWheel();
        recorder.channel("interp", "velocity", "ticks/s", "speed being run", () -> target);
        recorder.channel("interp", "points", "", "recorded by hand", () -> distances.size());
        recorder.channel("shot_tune", "phase", "", "station 0, verify 1, done 2, failed 3", () -> engine.phase().ordinal());
        recorder.channel("shot_tune", "step", "", "waiting 0, shooting 1, counting 2", () -> engine.step().ordinal());
        recorder.channel("link", "publish_us", "us", "copying this loop's numbers for the laptop", () -> 1e6 * publishSeconds);
        recorder.channel("link", "permit", "0/1", "CAMERA page: the blocker may open", () -> burst.permit() ? 1 : 0);
        recorder.channel("link", "step", "", "CameraBurst.Step", () -> burst.step().ordinal());
        recorder.channel("link", "burst", "", "the laptop's burst number", () -> burst.burst());
        record(shooter, blockerSystem, intakeSystem, drivetrain);
        setUpLynxModule();
        burst = new CameraBurst(Long.toHexString(System.currentTimeMillis()) + Long.toHexString(System.nanoTime() & 0xffffff));
        link = new ShotLink(burst.session(), FlywheelInterpolationTuner::statusPage);
        pads.start();
        link.start();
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
        telemetry.addLine(link.problem().isEmpty() ? "Shot Cam: plug in the laptop, or leave it out and count by hand" : "Shot Cam: " + link.problem());
        telemetry.update();
        loopAt = Clock.seconds();
        pads.read();
        publish();
    }

    @Override
    public void start() {

        alliance.setAlliance(ALLIANCE);
        Recorder.note("interp", "alliance " + ALLIANCE);
        refused = wheel == null && !ALLOW_WITHOUT_WHEEL;
        flywheel.reset();
        seenContacts = flywheel.getContacts();
        started = true;
    }

    @Override
    public void loop() {

        clearCacheOfLynxModule();
        controller1.getInformation();
        follower.update();
        boolean feed = laptop();
        intakeSystem.shootOnRightTrigger = feed;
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
            publish();
            return;
        }

        boolean still = still();
        int before = page;
        handleButtons(still);
        if (cameraOpened && page != before) feed = false;
        target = runSpeed();
        boolean spin = page == PAGE_CAMERA ? burst.speed() > 0 : spinning && !(page == PAGE_SHOTS && engine.phase() == ShotTuneEngine.Phase.FAILED);
        shooter.manualFlywheelVelocity = target;
        //a ball shot before the wheel is up would be fitted as if it was at the set speed: shut until it is, then the burst runs free
        boolean ready = page != PAGE_SHOTS || engine.phase() == ShotTuneEngine.Phase.DONE || engine.step() != ShotTuneEngine.Step.WAIT || engine.mayShoot() && !flywheel.isEncoderDead() && Math.abs(flywheel.getCurrentVelocity() - target) <= READY_TICKS;
        if (spin && ready && feed) blockerSystem.update();
        else {
            blockerSystem.setState(Blocker.BlockerState.BLOCK);
            flywheel.setFeeding(false);
        }
        shooter.updateAutonomous(spin);
        distance = Goal.isSet(shooter.goalCoordinate) ? shooter.shotDistance : Double.NaN;

        //slow for want of a cable: plug it in, don't move the stations
        if (page == PAGE_SHOTS && spin && !flywheel.isEncoderDead() && flywheel.getPowerLine().isEmpty()) engine.reaching(Clock.seconds(), flywheel.getPower(), flywheel.getCurrentVelocity(), target);
        if (page == PAGE_SHOTS && spin) watchBalls(still, ready && feed);
        else seenContacts = flywheel.getContacts();

        if (page == PAGE_SHOTS) showShots(still);
        else if (page == PAGE_MANUAL) showManual(still);
        else if (page == PAGE_CAMERA) showCamera();
        else showTable();
        telemetry.update();
        publish();
    }

    private boolean still() {

        Velocity v = follower.velocity();
        return Math.hypot(v.vx, v.vy) <= MAX_RECORD_SPEED && Math.abs(Math.toDegrees(v.omega)) <= MAX_RECORD_YAW;
    }

    private double runSpeed() {

        if (page == PAGE_CAMERA) return Math.min(burst.speed(), ShotTuneEngine.maxSpeed());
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
            if (page == PAGE_CAMERA) burst.leavePage(loopAt);
            page = (page + 1) % (cameraOpened ? 4 : 3);
            note = "";
        }
        if (controller1.bHasJustBeenPressed && page != PAGE_CAMERA) {
            spinning = !spinning;
            note = spinning ? "flywheel ON" : "flywheel OFF";
        }
        if (controller1.yHasJustBeenPressed && turret.isEncoderFrozen()) {
            boolean testing = turret.rearm();
            if (testing) Recorder.note("driver", "turret: test push after a cutoff");
            note = testing ? "turret: one short test push, on again if its encoder counts" : turret.driverLine();
            return;
        }
        if (page == PAGE_SHOTS) shotButtons(still);
        else if (page == PAGE_MANUAL) manualButtons(still);
        else if (page == PAGE_TABLE && controller1.xHasJustBeenPressed) undoPoint();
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

        if (cameraSaved) {
            note = "not saved: the table Shot Cam checked is in this run's file. Start the OpMode again to save by hand";
            return;
        }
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
        Pose garden = Garden.forAlliance(alliance.getAlliance()).relocalizationPose();
        //the laptop checks the position in its own way
        boolean twice = page != PAGE_CAMERA;
        if (twice) {
            Pose at = follower.pose();
            if (corner.isDone()) drivenBefore = driven;
            if (!corner.press(at.x(), at.y(), at.heading(), garden.x(), garden.y(), garden.heading())) {
                note = corner.note();
                controller1.rumble(3 * GeneralConstants.NORMAL_CONTROLLER_RUMBLE_TIME);
                return;
            }
            garden = new Pose(corner.x, corner.y, corner.heading);
        }
        else corner = new CornerCheck();
        PoseGuard.set(follower, garden);
        shooter.wallSnapButton = false;
        if (!localized) shooter.start(alliance);
        localized = true;
        localizedAt = Clock.seconds();
        driven = 0;
        poseJumped = false;
        lastX = Double.NaN;
        if (!twice) {
            //the bursts by hand need one of their own
            engine.cornerBegun();
            note = "localized at " + poseText(follower.pose());
            return;
        }
        engine.cornerBegun();
        if (corner.isDone()) engine.relocalized(corner.jump, drivenBefore);
        note = corner.note();
        Recorder.note("interp", "corner: " + note, corner.jump);
        controller1.rumble((corner.isDone() ? 1 : 2) * GeneralConstants.NORMAL_CONTROLLER_RUMBLE_TIME);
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

    //---- Shot Cam. True = blocker and intake may feed, from this loop's own look at the pad, the laptop and the robot

    private boolean laptop() {

        loopAt = Clock.seconds();
        pads.read();
        watchPose();
        if (link.takeGone()) burst.gone();
        ShotWire.Want w = link.take();
        if (w != null) {
            want = w;
            burst.want(w.seen, w.session, w.burst, w.balls, w.distance, w.speed, w.eyes, w.stop);
        }
        //by itself once, and never into a burst by hand
        if (!cameraOpened && link.hasSpoken() && !refused && engine.step() == ShotTuneEngine.Step.WAIT && controller1.right_trigger() < CameraBurst.RELEASED) {
            cameraOpened = true;
            page = PAGE_CAMERA;
            burst.leavePage(loopAt);
            note = "";
        }
        if (page != PAGE_CAMERA) return !cameraOpened || burst.byHand(loopAt, pads.trigger, controller1.right_trigger());
        double turretError = turret.aimBlocked ? Double.NaN : turret.getAimErrorDegrees();
        boolean other = PadWatch.other(gamepad1, true) || PadWatch.other(gamepad2, false) || pads.otherAt > lastLoopAt;
        Pose p = follower.pose();
        burst.update(loopAt, pads.trigger, loopAt - pads.packetAt, pads.upUntil, other, still(), turret.isOnTarget(), turretError, distance, flywheel.getCurrentVelocity(), ShotTuneEngine.maxSpeed(), flywheel.getFilteredVolts(), p.x(), p.y(), Math.toDegrees(p.heading()), cameraFault());
        lastLoopAt = loopAt;
        if (want.d != null) burst.table(want.tableId, want.ok, want.d, want.s);
        if (burst.confirm(want.echoOk)) saveCameraTable();
        cameraNews();
        bigLine = burst.line();
        //the feed gate still remembers the last burst: it isn't updated while there's no permit
        if (burst.permit() && !wasPermitted) blockerSystem.feedGate.reset();
        wasPermitted = burst.permit();
        return burst.permit();
    }

    private void cameraNews() {

        int rumble = burst.takeRumble();
        if (rumble != CameraBurst.NONE) controller1.rumble(rumble * GeneralConstants.NORMAL_CONTROLLER_RUMBLE_TIME);
        if (burst.step() == lastStep) return;
        lastStep = burst.step();
        Recorder.note("shotcam", lastStep.name() + " burst " + burst.burst() + (lastStep == CameraBurst.Step.SETTLE ? " ended: " + burst.endReason() : "") + (lastStep == CameraBurst.Step.FAULT ? ": " + burst.fault() : ""), burst.speed());
    }

    private void watchPose() {

        Pose p = follower.pose();
        double moved = Math.hypot(p.x() - lastX, p.y() - lastY);
        if (moved == moved) {
            Velocity v = follower.velocity();
            if (!(moved <= POSE_JUMP_INCHES + 2 * Math.hypot(v.vx, v.vy) * (loopAt - lastLoopAt))) poseJumped = true;
            driven += moved;
        }
        corner.moved(p.x(), p.y());
        engine.driven(driven);
        lastX = p.x();
        lastY = p.y();
        if (page != PAGE_CAMERA) lastLoopAt = loopAt;
        if (hubResets == HubRecovery.count) return;
        hubResets = HubRecovery.count;
        hubResetAt = loopAt;
    }

    private String cameraFault() {

        if (!localized) return "DRIVE INTO THE GARDEN CORNER, press MAIN";
        if (!pads.problem.isEmpty()) return pads.problem;
        if (!TurretConstants.TURRET_ENABLED) return "TURRET DISABLED";
        if (turret.isEncoderFrozen()) return "TURRET CUT OFF: free it, then Y";
        if (flywheel.isEncoderDead()) return "FLYWHEEL ENCODER NOT READING: check the cable";
        if (flywheel.isOverspeed()) return "FLYWHEEL OVERSPEED";
        if (!flywheel.getWheelFault().isEmpty()) return flywheel.getWheelFault();
        if (loopAt - hubResetAt < HUB_FAULT_SECONDS) return "A HUB RESTARTED: check the battery";
        if (poseJumped) return "THE POSITION JUMPED: GARDEN corner, press MAIN";
        //too old is no reason to stop a burst
        boolean old = loopAt - localizedAt > MAX_POSE_AGE || driven > MAX_POSE_INCHES;
        return old && burst.step() != CameraBurst.Step.SHOOT ? "RELOCALIZE: GARDEN corner, press MAIN" : "";
    }

    private void saveCameraTable() {

        Map<String, String> m = new LinkedHashMap<>();
        m.put("shooter", FlywheelSession.SHOOTER);
        m.put("kind", "shots");
        m.put("valid", "true");
        m.put("failure", "");
        m.put("distances", list(burst.distances()));
        m.put("velocities", list(burst.speeds()));
        if (want.angle == want.angle) m.put("angle", String.format(Locale.US, "%.2f", want.angle));
        if (want.gain == want.gain) m.put("exit_gain", String.format(Locale.US, "%.4f", want.gain));
        m.put("shots", want.shots);
        m.put("verify_in", Integer.toString(want.verifyIn));
        m.put("verify_balls", Integer.toString(want.verifyBalls));
        m.put("wheel_run", wheelRun);
        m.put("source", "shotcam");
        String bad = session.save(Arrays.asList(wheelText, "Shot Cam table " + want.echoOk + ", check " + want.verifyIn + " of " + want.verifyBalls + " in"), m);
        if (bad.isEmpty()) cameraSaved = true;
        Recorder.note("shotcam", bad.isEmpty() ? "table saved" : bad, want.echoOk);
        burst.saved(want.echoOk, bad);
    }

    private static String list(List<Double> values) {

        StringBuilder b = new StringBuilder();
        for (double v : values) b.append(b.length() > 0 ? "," : "").append(String.format(Locale.US, "%.1f", v));
        return b.toString();
    }

    private static byte[] statusPage() throws IOException {

        InputStream in = AppUtil.getDefContext().getAssets().open("shotlink/index.html");
        try {
            ByteArrayOutputStream out = new ByteArrayOutputStream();
            byte[] b = new byte[4096];
            for (int n = in.read(b); n > 0; n = in.read(b)) out.write(b, 0, n);
            return out.toByteArray();
        }
        finally {
            in.close();
        }
    }

    //the end of every loop: only numbers that are already there
    private void publish() {

        double begin = Clock.seconds();
        Pose p = follower.pose();
        Velocity v = follower.velocity();
        boolean open = blockerSystem.getState() == Blocker.BlockerState.CLEAR;
        if (open && !state.blocker) openedAt = begin;
        state.alliance = ALLIANCE == Alliance.RED ? "RED" : "BLUE";
        state.step = !started ? "INIT" : refused ? "REFUSED" : cameraOpened && page != PAGE_CAMERA ? "BY_HAND" : burst.step().name();
        state.burst = burst.burst();
        state.spent = burst.spent();
        state.end = burst.endReason();
        state.fault = refused ? wheelText : page == PAGE_CAMERA ? burst.fault() : started && !localized ? "DRIVE INTO THE GARDEN CORNER, press MAIN" : "";
        state.line = page == PAGE_CAMERA ? bigLine : "";
        state.t = loopAt;
        state.x = p.x();
        state.y = p.y();
        state.heading = Math.toDegrees(p.heading());
        state.vx = v.vx;
        state.vy = v.vy;
        state.omega = Math.toDegrees(v.omega);
        state.turretX = shooter.turretPose != null ? shooter.turretPose.x() : Double.NaN;
        state.turretY = shooter.turretPose != null ? shooter.turretPose.y() : Double.NaN;
        state.turret = turret.getCurrentPosition() / ShooterConstants.TURRET_TICKS_PER_DEGREE;
        state.turretError = turret.getAimErrorDegrees();
        state.distance = localized ? distance : Double.NaN;
        state.phi = shooter.cell.approachDegrees;
        state.onTarget = turret.isOnTarget();
        state.still = still();
        state.target = flywheel.getTargetVelocity();
        state.wheel = flywheel.getCurrentVelocity();
        state.count1 = flywheel.getFirstCount();
        state.count2 = flywheel.getSecondCount();
        state.countTime = flywheel.getCountTime();
        state.power = flywheel.getMotorPower();
        state.contacts = flywheel.getContacts();
        state.permit = burst.permit();
        state.blocker = open;
        state.blockerTime = openedAt;
        state.trigger = pads.trigger;
        state.padMs = 1000 * (loopAt - pads.packetAt);
        state.battery = flywheel.getFilteredVolts();
        state.top = Math.min(CameraBurst.TOP_SPEED, ShotTuneEngine.maxSpeed());
        state.poseAge = loopAt - localizedAt;
        state.sinceRelocalized = localized ? driven : Double.NaN;
        state.loopMs = tickRate.getTimePerTick();
        state.tableSaved = burst.savedId();
        state.tableProblem = burst.tableProblem();
        state.echoId = burst.echoId();
        state.echo = burst.echo();
        link.publish(state);
        publishSeconds = Clock.seconds() - begin;
    }

    private void showCamera() {

        telemetry.addLine("SHOT CAM  |  " + ALLIANCE + "  |  burst " + burst.burst());
        telemetry.addLine();
        telemetry.addLine(bigLine);
        if (!want.line1.isEmpty()) telemetry.addLine(want.line1);
        if (!want.line2.isEmpty()) telemetry.addLine(want.line2);
        if (!burst.endReason().isEmpty()) telemetry.addLine("last burst: " + burst.endReason());
        if (!burst.tableProblem().isEmpty()) telemetry.addLine("!! table refused: " + burst.tableProblem());
        if (!note.isEmpty()) telemetry.addLine("> " + note);
        if (!link.problem().isEmpty()) telemetry.addLine("!! " + link.problem());
        telemetry.addLine();
        alerts();
        telemetry.addLine(String.format(Locale.US, "DISTANCE %.1f in   SPEED %.0f   ACTUAL %.0f   BATTERY %.1f", distance, target, flywheel.getCurrentVelocity(), flywheel.getFilteredVolts()));
        telemetry.addLine("Nobody behind the HIVE, eyes covered");
        telemetry.addLine("RT hold = shoot, let go = stop   START by hand   MAIN relocalize");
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
        telemetry.addLine("3. Drive OUT, square in again, MAIN: that checks the position.");
        telemetry.addLine();
        if (!note.isEmpty()) telemetry.addLine("> " + note);
        telemetry.addLine("Pose  " + poseText(follower.pose()));
    }

    private void alerts() {

        if (!TurretConstants.TURRET_ENABLED) telemetry.addLine("!! TURRET DISABLED (TurretConstants.TURRET_ENABLED)");
        else if (turret.isEncoderFrozen()) telemetry.addLine("!! TURRET CUT OFF (jam or encoder). Free it, then Y re-arms");
        if (flywheel.isEncoderDead()) telemetry.addLine("!! FLYWHEEL DOESN'T TURN OR ISN'T READ: don't shoot. Check both motors' power leads, then the encoder cables");
        if (!flywheel.getSpeedReader().driverLine().isEmpty()) telemetry.addLine(flywheel.getSpeedReader().driverLine());
        if (!flywheel.getPowerLine().isEmpty()) telemetry.addLine("!! " + flywheel.getPowerLine() + ". STOP and plug it in: on one motor the close shots get lost");
        if (flywheel.isOverspeed()) telemetry.addLine("!! FLYWHEEL OVERSPEED: power cut");
        if (!intake.driverLine().isEmpty()) telemetry.addLine("!! " + intake.driverLine() + ". Balls come too slowly for this");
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
        telemetry.addLine("(or on the computer: ./bb robotlog interp <run>)");
        telemetry.addLine();
        telemetry.addLine("X undo last");
    }

    private static String poseText(Pose p) {
        return String.format(Locale.US, "x %.1f  y %.1f  heading %.0f deg", p.x(), p.y(), Math.toDegrees(p.heading()));
    }

    @Override
    public void stop() {

        pads.stop();
        flywheel.setVelocity(0, true);
        flywheel.update();
        link.stop();
        super.stop();
    }
}
