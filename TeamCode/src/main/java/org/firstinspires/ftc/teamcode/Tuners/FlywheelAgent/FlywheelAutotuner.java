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
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.FlywheelAgentEngine.Review;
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
    public static Review REVIEW = Review.NONE;
    public static boolean SUBMIT = false;
    public static boolean SKIP_IDENTIFY = false, SKIP_TUNE = false, SKIP_BURST_TUNE = true;
    public static boolean AUTO_REVIEW = false;
    public static int TUNE_ROUNDS = 2, BURST_REPEATS = 2, GOODS_TO_FINISH = 4;
    public static double INTAKE_VELOCITY = IntakeConstants.INTAKE_VELOCITY;
    public static double BAND = 25;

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
    private int cursor;
    private static final Review[] CHOICES = {Review.GOOD, Review.TOO_HIGH, Review.TOO_LOW, Review.FIRST_BALL_TOO_HIGH, Review.LAST_BALL_TOO_LOW, Review.FIRST_HIGH_AND_LAST_LOW, Review.EVERYTHING_INACCURATE};
    private static final String[] LABELS = {"GOOD", "TOO HIGH", "TOO LOW", "FIRST BALL TOO HIGH", "LAST BALL TOO LOW", "FIRST HIGH + LAST LOW", "EVERYTHING INACCURATE"};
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
        session = new FlywheelSession("FlywheelAutotuner", "agent", this);
        RobotRecording.flywheel(session.recorder, flywheel);
        RobotRecording.intakeMotor(session.recorder, intake);
        RobotRecording.dropdown(session.recorder, dropdown);
        RobotRecording.blocker(session.recorder, blocker, false);
        load.record(session.recorder);
        session.recorder.channel("agent", "stage", "", "FlywheelAgentEngine.Stage ordinal", () -> engine.stage.ordinal());
        session.recorder.channel("agent", "target", "ticks/s", "shot velocity + offset", engine::target);
        session.recorder.channel("agent", "offset", "ticks/s", "", () -> engine.targetOffset);
        session.recorder.channel("agent", "trial_cost", "", "step trial", () -> engine.trialCost);
        session.recorder.channel("agent", "burst_cost", "", "last burst", () -> engine.burstCost);
        session.recorder.flag("agent", "feeding", "blocker open + intake on", () -> feeding);
        session.recorder.watch("agent", "status", () -> engine.status);
        session.recorder.watch("agent", "review", () -> engine.lastHumanReview + " / self " + engine.selfReview);
        session.recorder.channel("model", "predicted", "ticks/s", "one loop ahead from the stored model", () -> check.predicted);
        session.recorder.channel("model", "residual", "ticks/s", "measured - predicted", () -> check.residual);
        telemetry.addLine("FLYWHEEL AUTOTUNER. Clear of the flywheel; no balls until it asks.");
        telemetry.addLine("1) identifies the wheel 2) tunes the PID on steps at every table speed 3) tunes on real bursts 4) shoots and reviews itself until GOOD.");
        telemetry.addLine("When it asks: load " + BALLS + " balls, press A. After each review burst: DPAD to pick, Y to submit. X = details.");
        telemetry.addData("Model from", plant.describe());
        telemetry.update();
    }

    @Override
    public void start() {

        engine.skipIdentify = SKIP_IDENTIFY;
        engine.skipTune = SKIP_TUNE;
        engine.tuneRounds = TUNE_ROUNDS;
        engine.ballsPerBurst = BALLS;
        engine.band = BAND;
        engine.tuneSpeeds = tableSpeeds();
        engine.burstTune = !SKIP_BURST_TUNE;
        engine.burstRepeats = BURST_REPEATS;
        engine.autoReview = AUTO_REVIEW;
        engine.maxReviewBursts = 0;
        engine.goodToFinish = GOODS_TO_FINISH;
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
        engine.shotVelocity = SHOT_VELOCITY;
        engine.ballsPerBurst = BALLS;
        if (controller1.xHasJustBeenPressed) details = !details;
        if (engine.stage == FlywheelAgentEngine.Stage.REVIEW_WAIT) {
            if (controller1.dpad_upHasJustBeenPressed) cursor = (cursor + CHOICES.length - 1) % CHOICES.length;
            if (controller1.dpad_downHasJustBeenPressed) cursor = (cursor + 1) % CHOICES.length;
            if (controller1.yHasJustBeenPressed) {
                session.mark("review", CHOICES[cursor].ordinal());
                engine.review(CHOICES[cursor]);
            }
        }
        if (READY || controller1.aHasJustBeenPressed) {
            engine.ready();
            READY = false;
            session.mark("ready", engine.bursts + 1);
        }
        if (SUBMIT) {
            SUBMIT = false;
            if (REVIEW != Review.NONE) {
                session.mark("review", REVIEW.ordinal());
                engine.review(REVIEW);
                REVIEW = Review.NONE;
            }
        }
        int before = engine.history.size();
        FlywheelAgentEngine.Stage stage = engine.stage;
        engine.update(Clock.seconds());
        blocker.setState(feeding ? Blocker.BlockerState.CLEAR : Blocker.BlockerState.BLOCK);
        intake.setVelocity(feeding ? INTAKE_VELOCITY : 0);
        intake.update();
        dropdown.setState(feeding ? Dropdown.DropdownState.DOWN : Dropdown.DropdownState.UP);
        load.update();
        double now = Clock.seconds(), sent = flywheel.getMotorPower() * flywheel.getFilteredVolts();
        if (feeding) lastFeed = now;
        boolean ballPossible = now - lastFeed <= FlywheelConstants.FLYWHEEL_CONTACT_AFTER_CLOSE;
        check.update(now, sent, flywheel.getRawVelocity(), ballPossible);
        sessionFit.add(now, sent, flywheel.getRawVelocity(), ballPossible);
        if (engine.stage != stage) {
            session.mark("stage." + engine.stage, engine.stage.ordinal());
            if (engine.stage == FlywheelAgentEngine.Stage.REVIEW_WAIT) cursor = Math.max(0, indexOf(engine.selfReview));
        }
        if (engine.history.size() != before) saved = session.save(engine.plant, engine.history, result());
        show();
        session.endLoop();
    }

    @Override
    public void stop() {

        engine.review(Review.NONE);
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
        b.append(String.format(Locale.US, "pre_kick=%.6g%nburst_feed=%.6g%nburst_lift=%.6g%ntarget_offset=%.6g%nshot_velocity=%.6g%n", engine.preKickVolts, engine.burstFeedShare, engine.burstLiftShare, engine.targetOffset, engine.shotVelocity));
        b.append(String.format(Locale.US, "accel_per_volt=%.6g%ncoast_volts=%.6g%nobserver_lag=%.6g%nbursts=%d%nstage=%s%n", engine.plant.accelPerVolt, engine.plant.coastVolts, engine.plant.lag, engine.bursts, engine.stage));
        b.append(String.format(Locale.US, "burst_cost_baseline=%.6g%nburst_cost_best=%.6g%n", engine.burstBaseline, engine.burstBest));
        return b.toString();
    }

    private static int indexOf(Review r) {

        for (int k = 0; k < CHOICES.length; k++) if (CHOICES[k] == r) return k;
        return -1;
    }

    private String action() {

        switch (engine.stage) {
            case IDENTIFY:
                return "Hands off: identifying the wheel";
            case TUNE:
                return "Hands off: tuning on speed steps";
            case READY_WAIT:
                return "Load " + engine.ballsPerBurst + " balls, then [A]";
            case SPIN:
            case FIRE:
            case SETTLE:
                return "Shooting...";
            case REVIEW_WAIT:
                return engine.tuningBursts() ? String.format(Locale.US, "REVIEW burst %d (tuning: your review scores it)", engine.bursts) : String.format(Locale.US, "REVIEW burst %d   GOOD in a row %d/%d", engine.bursts, engine.goodStreak, engine.goodToFinish);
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
        telemetry.addLine(String.format(Locale.US, "Stage   %s%s", engine.stage, engine.bursts > 0 ? "  (burst " + engine.bursts + ")" : ""));
        telemetry.addLine(String.format(Locale.US, "Wheel   %.0f / %.0f ticks/s", flywheel.getCurrentVelocity(), flywheel.getTargetVelocity()));
        if (engine.balls > 0) telemetry.addLine("Balls   " + engine.errorsText() + "  (speed error)");
        telemetry.addLine(RULE);
        telemetry.addLine(action());
        if (engine.stage == FlywheelAgentEngine.Stage.REVIEW_WAIT) showMenu();
        else telemetry.addLine(engine.status);
        if (!engine.thinking.isEmpty()) {
            telemetry.addLine(RULE);
            telemetry.addLine("Thinking: " + engine.thinking);
        }
        telemetry.update();
    }

    private static final int WINDOW = 5;

    private void showMenu() {

        int top = Math.max(0, Math.min(cursor - WINDOW / 2, CHOICES.length - WINDOW));
        telemetry.addLine(top > 0 ? "     ^ more" : "");
        for (int k = top; k < Math.min(CHOICES.length, top + WINDOW); k++) {
            boolean on = k == cursor;
            telemetry.addLine(String.format(Locale.US, " %s %-23s%s", on ? ">>" : "  ", on ? "[ " + LABELS[k] + " ]" : LABELS[k], CHOICES[k] == engine.selfReview ? " <- speeds" : ""));
        }
        telemetry.addLine(top + WINDOW < CHOICES.length ? "     v more" : "");
        telemetry.addLine(String.format(Locale.US, "[%d/%d]  [DPAD] scroll   [Y] submit", cursor + 1, CHOICES.length));
    }

    private void showDetails() {

        telemetry.addLine(String.format(Locale.US, "%-28s[X] back", "DETAILS"));
        telemetry.addLine(RULE);
        telemetry.addData("Stage", engine.stage);
        telemetry.addLine(engine.status);
        telemetry.addData("Wheel", "%.0f -> %.0f", flywheel.getCurrentVelocity(), flywheel.getTargetVelocity());
        if (engine.balls > 0) telemetry.addData("Last burst errors", engine.errorsText());
        telemetry.addData("Self-review", engine.selfReview);
        telemetry.addData("Model vs wheel", "rms %.1f quiet / %.1f bursts", check.quietRms, check.burstRms);
        telemetry.addData("Gains", engine.gainsText());
        int n = engine.history.size();
        for (int k = Math.max(0, n - 6); k < n; k++) telemetry.addLine(engine.history.get(k));
        telemetry.addData("Match load", load.describe());
        telemetry.addData("Files", saved);
        telemetry.update();
    }
}
