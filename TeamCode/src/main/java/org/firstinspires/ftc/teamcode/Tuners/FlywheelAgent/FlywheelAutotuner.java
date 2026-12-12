package org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent;

import com.acmerobotics.dashboard.FtcDashboard;
import com.acmerobotics.dashboard.config.Config;
import com.acmerobotics.dashboard.telemetry.MultipleTelemetry;
import com.qualcomm.robotcore.eventloop.opmode.OpMode;
import com.qualcomm.robotcore.eventloop.opmode.TeleOp;

import org.firstinspires.ftc.robotcore.external.Telemetry;
import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Constants.IntakeConstants;
import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Systems.Blocker;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.Flywheel;
import org.firstinspires.ftc.teamcode.Systems.Intake.Dropdown;
import org.firstinspires.ftc.teamcode.Systems.Intake.IntakeMotor;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.FlywheelAgentEngine.Counts;
import org.firstinspires.ftc.teamcode.Tuners.Load.MatchLoad;
import org.firstinspires.ftc.teamcode.Utility.BetterGamepad;
import org.firstinspires.ftc.teamcode.Utility.Clock;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredDcMotorEx;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredServo;
import org.firstinspires.ftc.teamcode.Utility.Monitoring.HardwareMonitor;
import org.firstinspires.ftc.teamcode.Utility.Recording.RobotRecording;

import java.util.ArrayList;
import java.util.List;
import java.util.Locale;

@Config
@TeleOp(name = "Flywheel Autotuner", group = "tuning")
public class FlywheelAutotuner extends OpMode {

    public static double SHOT_VELOCITY = ShooterConstants.FLYWHEEL_DEFAULT_SHOOT_VELOCITY;
    public static int BALLS = 4;
    public static boolean READY = false;
    public static int COUNT_IN = 0, COUNT_SHORT = 0, COUNT_LONG = 0, COUNT_WIDE = 0;
    public static boolean SUBMIT = false;
    public static boolean SKIP_IDENTIFY = false, SKIP_TUNE = false;
    public static int TUNE_ROUNDS = 2, LEVEL_BURSTS = 2, VERIFY_BURSTS = 3;
    public static double BAND = 25;
    //intake speed while shooting: FEED_TUNE searches down from here for the fastest that keeps every ball in BAND
    //where FEED starts: the kept feed, or ~1000 while it's still full speed (2028-06-11: balls 0.1-0.15 s apart at 2300, 1294 still
    //too close); it searches both ways from here
    public static double FEED_VELOCITY = IntakeConstants.SHOOT_INTAKE_VELOCITY < IntakeConstants.INTAKE_VELOCITY ? IntakeConstants.SHOOT_INTAKE_VELOCITY : 1000;
    public static boolean FEED_TUNE = true, LEVEL_TUNE = true;
    public static double FEED_MIN = 500;

    private Flywheel flywheel;
    private IntakeMotor intake;
    private Blocker blocker;
    private Dropdown dropdown;
    private MatchLoad load;
    private FlywheelAgentEngine engine;
    private FlywheelSession session;
    private FlywheelModelCheck check;
    private final FlywheelIdentifier sessionFit = new FlywheelIdentifier();
    private BetterGamepad controller1;
    private Telemetry telemetry;
    private boolean feeding;
    private double lastFeed = Double.NEGATIVE_INFINITY;
    private String saved = "";
    private boolean details;
    //null until picked at the start (X wheel only, Y full): nothing spins before that
    private Boolean wheelOnly;
    private boolean modeApplied;
    private int row;
    private final int[] counts = new int[4];
    private static final String[] ROWS = {"IN", "SHORT", "LONG", "WIDE (left/right)"};
    private static final String RULE = "----------------------------------------";

    @Override
    public void init() {

        super.telemetry.setDisplayFormat(Telemetry.DisplayFormat.MONOSPACE);
        telemetry = new MultipleTelemetry(super.telemetry, FtcDashboard.getInstance().getTelemetry());
        controller1 = new BetterGamepad(gamepad1);
        flywheel = new Flywheel(new MonitoredDcMotorEx(hardwareMap, DeviceConstants.flywheelMotorDeviceName, false));
        flywheel.initVoltageSensor(hardwareMap);
        flywheel.setVelocityPIDVSCoefficients(FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS);
        blocker = new Blocker(new MonitoredServo(hardwareMap, DeviceConstants.blockerServoDeviceName, false));
        intake = new IntakeMotor(hardwareMap);
        dropdown = new Dropdown(hardwareMap);
        load = MatchLoad.tuning(MatchLoad.Part.FLYWHEEL, MatchLoad.Part.BLOCKER, MatchLoad.Part.INTAKE, MatchLoad.Part.DROPDOWN).build(hardwareMap);
        FlywheelPlant plant = FlywheelPlant.load(FlywheelSession.LATEST_PLANT);
        check = new FlywheelModelCheck(FlywheelPlant.load(FlywheelSession.LATEST_PLANT));
        engine = new FlywheelAgentEngine(flywheel, FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS, plant, open -> feeding = open, SHOT_VELOCITY);
        engine.feedVelocity = FEED_VELOCITY;
        session = new FlywheelSession("FlywheelAutotuner", "agent", this);
        RobotRecording.flywheel(session.recorder, flywheel);
        RobotRecording.intakeMotor(session.recorder, intake);
        RobotRecording.dropdown(session.recorder, dropdown);
        RobotRecording.blocker(session.recorder, blocker, false);
        load.record(session.recorder);
        session.recorder.channel("agent", "stage", "", "FlywheelAgentEngine.Stage ordinal", () -> engine.stage.ordinal());
        session.recorder.channel("agent", "phase", "", "FEED 0, LEVEL 1, VERIFY 2, done -1", () -> engine.phase == null ? -1 : engine.phase.ordinal());
        session.recorder.channel("agent", "target", "ticks/s", "shot velocity + offset", engine::target);
        session.recorder.channel("agent", "offset", "ticks/s", "", () -> engine.targetOffset);
        session.recorder.channel("agent", "trial_cost", "", "step trial", () -> engine.trialCost);
        session.recorder.flag("agent", "feeding", "blocker open + intake on", () -> feeding);
        session.recorder.channel("agent", "feed_velocity", "ticks/s", "intake speed while shooting", () -> engine.feedVelocity);
        session.recorder.watch("agent", "status", () -> engine.status);
        session.recorder.channel("model", "predicted", "ticks/s", "one loop ahead from the stored model", () -> check.predicted);
        session.recorder.channel("model", "residual", "ticks/s", "measured - predicted", () -> check.residual);
        telemetry.addLine("FLYWHEEL AUTOTUNER. Clear of the flywheel; no balls until it asks.");
        telemetry.addLine("Gamepad 1 picks the mode (now or after START, nothing spins until you do): X = WHEEL ONLY (~4 min, no balls): identify, feedforward holds, PID steps. Y = FULL: those, then feed, target from your ball counts, verify.");
        telemetry.addLine("When it asks: load " + BALLS + " balls, press A. Then count where they went: DPAD up/down row, left/right count, Y submit.");
        telemetry.addData("Model from", plant.describe());
        telemetry.update();
    }

    @Override
    public void init_loop() {

        controller1.getInformation();
        pickMode();
        telemetry.addLine(modeLine());
        telemetry.update();
    }

    private void pickMode() {

        if (controller1.xHasJustBeenPressed) wheelOnly = true;
        if (controller1.yHasJustBeenPressed) wheelOnly = false;
    }

    private String modeLine() {
        return wheelOnly == null ? "MODE NOT PICKED: X = wheel only (no balls), Y = full (with balls + counting)" : wheelOnly ? "MODE: wheel only (identify, feedforward holds, PID steps; no balls)" : "MODE: full (wheel, then feed, target from counts, verify)";
    }

    @Override
    public void start() {

        engine.skipIdentify = SKIP_IDENTIFY;
        engine.skipTune = SKIP_TUNE;
        engine.tuneRounds = TUNE_ROUNDS;
        engine.ballsPerBurst = BALLS;
        engine.band = BAND;
        engine.tuneSpeeds = tableSpeeds();
        engine.feedTune = FEED_TUNE;
        engine.feedMin = FEED_MIN;
        engine.feedMax = IntakeConstants.INTAKE_VELOCITY;
        engine.feedVelocity = FEED_VELOCITY;
        engine.levelTune = LEVEL_TUNE;
        engine.levelBursts = LEVEL_BURSTS;
        engine.verifyBursts = VERIFY_BURSTS;
        load.start();
        session.mark("phase.start", 0);
    }

    private static double[] tableSpeeds() {

        double low = Double.POSITIVE_INFINITY, high = Double.NEGATIVE_INFINITY;
        for (double v : ShooterConstants.FLYWHEEL_VELOCITIES) {
            low = Math.min(low, v);
            high = Math.max(high, v);
        }
        if (!(high > low)) return new double[] {SHOT_VELOCITY};
        return new double[] {low, high};
    }

    @Override
    public void loop() {

        session.beginLoop();
        HardwareMonitor.get().update();
        controller1.getInformation();
        if (!modeApplied) {
            pickMode();
            if (wheelOnly == null) {
                flywheel.runMotor(Flywheel.RunningMotor.ENABLE);
                flywheel.setVelocity(0, true);
                flywheel.update();
                intake.setVelocity(0);
                intake.update();
                blocker.setState(Blocker.BlockerState.BLOCK);
                load.update();
                telemetry.addLine("Pick the mode first (nothing spins until then):");
                telemetry.addLine(modeLine());
                telemetry.update();
                session.endLoop();
                return;
            }
            engine.wheelOnly = wheelOnly;
            modeApplied = true;
            session.mark("mode.wheel_only", wheelOnly ? 1 : 0);
            engine.history.add(modeLine());
        }
        engine.shotVelocity = SHOT_VELOCITY;
        engine.ballsPerBurst = BALLS;
        if (controller1.xHasJustBeenPressed) details = !details;
        if (engine.waitsForCounts()) countInput();
        if (READY || controller1.aHasJustBeenPressed) {
            engine.ready();
            READY = false;
            session.mark("ready", engine.bursts + 1);
        }
        if (SUBMIT) {
            SUBMIT = false;
            submit(new Counts(COUNT_IN, COUNT_SHORT, COUNT_LONG, COUNT_WIDE));
            COUNT_IN = COUNT_SHORT = COUNT_LONG = COUNT_WIDE = 0;
        }
        int before = engine.history.size();
        FlywheelAgentEngine.Stage stage = engine.stage;
        engine.update(Clock.seconds());
        blocker.setState(feeding ? Blocker.BlockerState.CLEAR : Blocker.BlockerState.BLOCK);
        intake.setVelocity(feeding ? engine.feedVelocity : 0);
        intake.update();
        dropdown.setState(Dropdown.stateFor(false));
        load.update();
        double now = Clock.seconds(), sent = flywheel.getMotorPower() * flywheel.getFilteredVolts();
        if (feeding) lastFeed = now;
        boolean ballPossible = now - lastFeed <= FlywheelConstants.FLYWHEEL_CONTACT_AFTER_CLOSE;
        check.update(now, sent, flywheel.getRawVelocity(), ballPossible);
        sessionFit.add(now, sent, flywheel.getRawVelocity(), ballPossible);
        if (engine.stage != stage) session.mark("stage." + engine.stage, engine.stage.ordinal());
        if (engine.history.size() != before) saved = session.save(engine.plant, engine.history, result());
        show();
        session.endLoop();
    }

    //starts at zero every burst so nothing suggests an answer
    private void countInput() {

        if (controller1.dpad_upHasJustBeenPressed) row = (row + ROWS.length - 1) % ROWS.length;
        if (controller1.dpad_downHasJustBeenPressed) row = (row + 1) % ROWS.length;
        if (controller1.dpad_rightHasJustBeenPressed) counts[row] = Math.min(BALLS, counts[row] + 1);
        if (controller1.dpad_leftHasJustBeenPressed) counts[row] = Math.max(0, counts[row] - 1);
        if (controller1.yHasJustBeenPressed && counts[0] + counts[1] + counts[2] + counts[3] == BALLS) {
            submit(new Counts(counts[0], counts[1], counts[2], counts[3]));
            for (int k = 0; k < counts.length; k++) counts[k] = 0;
            row = 0;
        }
    }

    private void submit(Counts c) {

        session.mark("review.in", c.in);
        session.mark("review.short", c.shortBalls);
        session.mark("review.long", c.longBalls);
        session.mark("review.wide", c.wide);
        engine.review(c);
    }

    @Override
    public void stop() {

        flywheel.runMotor(Flywheel.RunningMotor.ENABLE);
        flywheel.setVelocity(0, true);
        flywheel.update();
        intake.setVelocity(0);
        intake.update();
        blocker.setState(Blocker.BlockerState.BLOCK);
        load.stop();
        FlywheelPlant fitted = FlywheelPlant.load(FlywheelSession.LATEST_PLANT);
        boolean fit = sessionFit.fit(fitted);
        List<String> lines = new ArrayList<>(engine.history);
        lines.add(String.format(Locale.US, "stored model vs the wheel all session: %.1f ticks/s rms quiet, %.1f in bursts", check.quietRms, check.burstRms));
        lines.add((fit ? "fitted from the whole session: " + fitted.describe() : "no whole-session fit") + " (" + sessionFit.status + ")");
        lines.add("saved plant: " + engine.plant.describe() + " (" + engine.plant.source + ")");
        saved = session.save(engine.plant, lines, result());
        session.close();
    }

    private String result() {

        StringBuilder b = new StringBuilder();
        b.append(String.format(Locale.US, "kp_far=%.6g%nkp_close=%.6g%nkd=%.6g%nmax_p=%.6g%nkv=%.6g%nks=%.6g%n", engine.gains.kpFar, engine.gains.kpClose, engine.gains.kd, engine.gains.maxP, engine.gains.kv, engine.gains.ks));
        boolean levelDone = !engine.wheelOnly && (engine.phase == null || engine.phase == FlywheelAgentEngine.Phase.VERIFY);
        b.append(String.format(Locale.US, "target_offset=%.6g%nlevel_done=%s%nshot_velocity=%.6g%n", engine.targetOffset, levelDone, engine.shotVelocity));
        b.append(String.format(Locale.US, "mode=%s%nhold_kv=%.6g%nhold_ks=%.6g%nhold_fit_rms=%.6g%nvolt_jitter=%.6g%n", wheelOnly == null ? "unpicked" : wheelOnly ? "wheel_only" : "full", engine.holdKv, engine.holdKs, engine.holdFitRms, engine.voltJitter));
        b.append(String.format(Locale.US, "accel_per_volt=%.6g%ncoast_volts=%.6g%nobserver_lag=%.6g%nbursts=%d%nstage=%s%n", engine.plant.accelPerVolt, engine.plant.coastVolts, engine.plant.lag, engine.bursts, engine.stage));
        b.append(String.format(Locale.US, "trial_noise=%.6g%nfeed_velocity=%.6g%nfeed_tuned=%s%nburst_seconds=%.6g%n", engine.trialNoise, engine.feedVelocity, engine.feedTuneDone, engine.burstSeconds));
        b.append(String.format(Locale.US, "verify_in=%d%nverify_balls=%d%nverify_short=%d%nverify_long=%d%nverify_wide=%d%n", engine.verifyIn, engine.verifyBalls, engine.verifyShort, engine.verifyLong, engine.verifyWide));
        return b.toString();
    }

    private String action() {

        switch (engine.stage) {
            case IDENTIFY:
                return "Hands off: identifying the wheel";
            case HOLDS:
                return "Hands off: holding speeds to measure the feedforward";
            case TUNE:
                return "Hands off: tuning on speed steps";
            case READY_WAIT:
                return engine.tuningFeed() ? String.format(Locale.US, "FEED %.0f: load %d balls, then [A]", engine.feedVelocity, engine.ballsPerBurst) : String.format(Locale.US, "%s: load %d balls, then [A]", engine.phase, engine.ballsPerBurst);
            case SPIN:
            case FIRE:
            case SETTLE:
                return "Shooting...";
            case REVIEW_WAIT:
                return String.format(Locale.US, "COUNT burst %d (%s): where did the %d balls go?", engine.bursts, engine.phase, engine.ballsPerBurst);
            default:
                return "Done. Stop the OpMode, then tell the agent";
        }
    }

    private void show() {

        if (details) {
            showDetails();
            return;
        }
        telemetry.addLine(String.format(Locale.US, "%-28s[X] details", "FLYWHEEL AUTOTUNER"));
        telemetry.addLine(RULE);
        telemetry.addLine(String.format(Locale.US, "Stage   %s%s", engine.stage, engine.phase != null && engine.stage != FlywheelAgentEngine.Stage.IDENTIFY && engine.stage != FlywheelAgentEngine.Stage.HOLDS && engine.stage != FlywheelAgentEngine.Stage.TUNE ? " / " + engine.phase : ""));
        telemetry.addLine(String.format(Locale.US, "Wheel   %.0f / %.0f ticks/s   feed %.0f", flywheel.getCurrentVelocity(), flywheel.getTargetVelocity(), engine.feedVelocity));
        if (intake.isEncoderDead()) telemetry.addLine("Intake encoder: NO COUNTS (leftintake cable), feed runs on feedforward only");
        if (engine.balls > 0) telemetry.addLine("Wheel dips " + engine.balls + ": " + engine.errorsText() + " (info; your count decides)");
        telemetry.addLine(RULE);
        telemetry.addLine(action());
        if (engine.waitsForCounts()) showCounts();
        else telemetry.addLine(engine.status);
        if (!engine.thinking.isEmpty()) {
            telemetry.addLine(RULE);
            telemetry.addLine(engine.thinking);
        }
        telemetry.update();
    }

    private void showCounts() {

        int sum = counts[0] + counts[1] + counts[2] + counts[3];
        for (int k = 0; k < ROWS.length; k++) telemetry.addLine(String.format(Locale.US, " %s %-18s < %d >", k == row ? ">>" : "  ", ROWS[k], counts[k]));
        telemetry.addLine(sum == BALLS ? "[Y] submit" : String.format(Locale.US, "total %d of %d: [Y] once they add up", sum, BALLS));
    }

    private void showDetails() {

        telemetry.addLine(String.format(Locale.US, "%-28s[X] back", "DETAILS"));
        telemetry.addLine(RULE);
        telemetry.addData("Stage", engine.stage + " / " + engine.phase);
        telemetry.addLine(engine.status);
        telemetry.addData("Wheel", "%.0f -> %.0f", flywheel.getCurrentVelocity(), flywheel.getTargetVelocity());
        if (engine.balls > 0) telemetry.addData("Last burst errors", engine.errorsText());
        telemetry.addData("Model vs wheel", "rms %.1f quiet / %.1f bursts", check.quietRms, check.burstRms);
        telemetry.addData("Gains", engine.gainsText());
        if (!engine.result.isEmpty()) telemetry.addData("Result", engine.result);
        int n = engine.history.size();
        for (int k = Math.max(0, n - 6); k < n; k++) telemetry.addLine(engine.history.get(k));
        telemetry.addData("Match load", load.describe());
        telemetry.addData("Files", saved);
        telemetry.update();
    }
}
