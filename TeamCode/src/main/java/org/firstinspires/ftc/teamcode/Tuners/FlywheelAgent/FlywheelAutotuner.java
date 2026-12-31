package org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent;

import com.acmerobotics.dashboard.FtcDashboard;
import com.acmerobotics.dashboard.config.Config;
import com.acmerobotics.dashboard.telemetry.MultipleTelemetry;
import com.qualcomm.robotcore.eventloop.opmode.OpMode;
import com.qualcomm.robotcore.eventloop.opmode.TeleOp;

import org.firstinspires.ftc.robotcore.external.Telemetry;
import org.firstinspires.ftc.robotcore.external.navigation.CurrentUnit;
import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Systems.Blocker;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.Flywheel;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelModel;
import org.firstinspires.ftc.teamcode.Utility.BetterGamepad;
import org.firstinspires.ftc.teamcode.Utility.Clock;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredDcMotorEx;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredServo;
import org.firstinspires.ftc.teamcode.Utility.Monitoring.HardwareMonitor;
import org.firstinspires.ftc.teamcode.Utility.Recording.RobotRecording;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;

//wheel only, no balls. No match load, the turret and intake are never built: the wheel is identified on a quiet robot
@Config
@TeleOp(name = "Flywheel Autotuner", group = "tuning")
public class FlywheelAutotuner extends OpMode {

    //off: a silent encoder stops the tune and names the cable
    public static boolean ALLOW_ONE_ENCODER = false;

    private static final double LOW_BATTERY_VOLTS = 12.3, STILL_SPEED = 30, SCREEN_SECONDS = 0.2;
    private static final String STOPPED = "stopped by you";

    private Flywheel flywheel;
    private MonitoredDcMotorEx first, second;
    private Blocker blocker;
    //made once the wheel is still
    private WheelTuneEngine engine;
    private WheelTuneEngine.Stage stage;
    private FlywheelSession session;
    private BetterGamepad controller1;
    private Telemetry telemetry;
    private double volts = Double.NaN, startVolts = Double.NaN, began = Double.NaN, ended = Double.NaN, nextScreen;
    private boolean over, passed, stillTurning;
    private String why = "", saveProblem = "", slow = "";
    private Map<String, String> result;

    @Override
    public void init() {

        telemetry = new MultipleTelemetry(super.telemetry, FtcDashboard.getInstance().getTelemetry());
        controller1 = new BetterGamepad(gamepad1);
        first = new MonitoredDcMotorEx(hardwareMap, DeviceConstants.flywheelMotorDeviceName, false);
        second = new MonitoredDcMotorEx(hardwareMap, DeviceConstants.flywheelMotor2DeviceName, false);
        flywheel = new Flywheel(first, second);
        flywheel.initVoltageSensor(hardwareMap);
        flywheel.setVelocityPIDVSCoefficients(FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS);
        blocker = new Blocker(new MonitoredServo(hardwareMap, DeviceConstants.blockerServoDeviceName, false));
        blocker.setState(Blocker.BlockerState.BLOCK);
        session = new FlywheelSession("FlywheelAutotuner", "agent", this);
        RobotRecording.flywheel(session.recorder, flywheel);
        RobotRecording.blocker(session.recorder, blocker, false);
        session.recorder.channel("agent", "stage", "", "WheelTuneEngine.Stage ordinal, -1 before it begins", () -> engine == null ? -1 : engine.stage.ordinal());
        session.recorder.watch("agent", "status", () -> engine == null ? "waiting for a still wheel" : engine.status);
        session.recorder.watch("agent", "failure", () -> why);
        session.recorder.channel("model", "accel_per_volt", "ticks/s^2/V", "", () -> model() == null ? Double.NaN : model().accelPerVolt);
        session.recorder.channel("model", "kv", "V/(tick/s)", "", () -> model() == null ? Double.NaN : model().kv);
        session.recorder.channel("model", "ks", "V", "", () -> model() == null ? Double.NaN : model().ks);
        session.recorder.channel("model", "friction_f0", "V", "", () -> model() == null ? Double.NaN : model().f0);
        session.recorder.channel("model", "friction_f1", "V", "", () -> model() == null ? Double.NaN : model().f1);
        session.recorder.channel("model", "friction_f2", "V", "", () -> model() == null ? Double.NaN : model().f2);
        session.recorder.channel("model", "softness", "V", "", () -> model() == null ? Double.NaN : model().softness);
    }

    private FlywheelModel model() {
        return engine == null ? null : engine.model;
    }

    @Override
    public void init_loop() {

        idleWheel();
        volts = flywheel.getVoltageSensor().getVoltage();
        showIntro();
    }

    @Override
    public void start() {
        nextScreen = 0;
    }

    @Override
    public void loop() {

        session.beginLoop();
        HardwareMonitor.get().update();
        controller1.getInformation();
        double now = Clock.seconds();
        if (!over && engine != null && controller1.bHasJustBeenPressed) {
            idleWheel();
            finish(false, STOPPED);
        }
        if (over) {
            idleWheel();
            showResult();
        }
        else if (engine == null) waitForStill(now);
        else run(now);
        blocker.setState(Blocker.BlockerState.BLOCK);
        session.endLoop();
    }

    private void idleWheel() {

        flywheel.runMotor(Flywheel.RunningMotor.DISABLE);
        flywheel.setPower(0);
        flywheel.update();
    }

    //begins by itself once the wheel has stopped
    private void waitForStill(double now) {

        idleWheel();
        volts = flywheel.getVoltageSensor().getVoltage();
        stillTurning = Math.abs(flywheel.getRawVelocity()) > STILL_SPEED;
        if (stillTurning) {
            showIntro();
            return;
        }
        startVolts = volts;
        began = now;
        engine = new WheelTuneEngine(flywheel, FlywheelModel.fromConstants(), ShotTuneEngine.wholeSpeeds(ShooterConstants.FLYWHEEL_DISTANCES, ShooterConstants.FLYWHEEL_VELOCITIES));
        engine.allowOneEncoder = ALLOW_ONE_ENCODER;
        engine.amps1 = () -> first.getCurrent(CurrentUnit.AMPS);
        engine.amps2 = () -> second.getCurrent(CurrentUnit.AMPS);
        session.mark("begin.volts", volts);
        nextScreen = 0;
    }

    private void run(double now) {

        engine.update(now);
        if (engine.stage != stage) {
            stage = engine.stage;
            session.mark("stage." + stage, stage.ordinal());
            if (stage != WheelTuneEngine.Stage.DONE && stage != WheelTuneEngine.Stage.FAILED) save(buildResult(false, "did not finish"));
        }
        if (stage == WheelTuneEngine.Stage.DONE || stage == WheelTuneEngine.Stage.FAILED) {
            idleWheel();
            if (stage == WheelTuneEngine.Stage.DONE && engine.valid) finish(true, engine.rough ? "it works, but the wheel catches or drags unevenly (belts). Tuned for how it is now: run this again after fixing it" : "every check passed");
            else if (engine.failure == null || engine.failure.isEmpty()) finish(false, "it ended without a valid result and gave no reason. Send the run folder to the agent");
            else finish(false, engine.failure);
            return;
        }
        if (now < nextScreen) return;
        nextScreen = now + SCREEN_SECONDS;
        double target = flywheel.getTargetVelocity();
        telemetry.addLine("RUNNING. KEEP CLEAR. B = STOP");
        if (!engine.encoderLine().isEmpty()) telemetry.addLine(engine.encoderLine());
        telemetry.addLine(String.format(Locale.US, "Stage: %s", engine.stage));
        telemetry.addLine(String.format(Locale.US, "Seconds: %.0f", now - began));
        telemetry.addLine(String.format(Locale.US, "Speed: %.0f   target: %s", flywheel.getRawVelocity(), target == 0 ? "-" : String.format(Locale.US, "%.0f", target)));
        telemetry.addLine(engine.status);
        telemetry.update();
    }

    private Map<String, String> buildResult(boolean valid, String failure) {

        Map<String, String> r = new LinkedHashMap<>();
        r.put("shooter", FlywheelSession.SHOOTER);
        r.put("kind", "wheel");
        r.put("valid", "false");
        r.put("failure", "");
        if (engine != null) r.putAll(engine.result());
        r.put("shooter", FlywheelSession.SHOOTER);
        r.put("kind", "wheel");
        r.put("valid", Boolean.toString(valid));
        r.put("failure", failure);
        r.put("run", session.folder.getName());
        return r;
    }

    private void save(Map<String, String> values) {

        List<String> lines = new ArrayList<>();
        if (engine != null) lines.addAll(engine.history);
        lines.add(String.format(Locale.US, "battery at start %.2f V", startVolts));
        if (over) lines.add((passed ? "PASS: " : "FAILED: ") + why);
        if (!slow.isEmpty()) lines.add(slow);
        saveProblem = session.save(lines, values);
    }

    private void finish(boolean pass, String reason) {

        over = true;
        passed = pass;
        why = reason;
        ended = Clock.seconds();
        nextScreen = 0;
        result = buildResult(pass, pass ? "" : reason);
        slow = pass && engine != null ? engine.shortOf(ShooterConstants.FLYWHEEL_DISTANCES, ShooterConstants.FLYWHEEL_VELOCITIES) : "";
        save(result);
        if (pass && !FlywheelSession.saveLatestWheel(result) && saveProblem.isEmpty()) saveProblem = "couldn't write " + FlywheelSession.LATEST_WHEEL.getPath();
        session.mark("result.pass", pass ? 1 : 0);
    }

    private void showIntro() {

        double now = Clock.seconds();
        if (now < nextScreen) return;
        nextScreen = now + SCREEN_SECONDS;
        telemetry.addLine("FLYWHEEL AUTOTUNER");
        telemetry.addLine("START SPINS THE WHEEL BY ITSELF, UP TO FULL SPEED.");
        telemetry.addLine("KEEP HANDS, HAIR AND CABLES CLEAR.");
        telemetry.addLine("THE WHEEL MUST BE EMPTY (no balls) AND STILL.");
        telemetry.addLine("Nothing to press after START. About 1 to 2 minutes, then PASS or FAILED.");
        if (ALLOW_ONE_ENCODER) telemetry.addLine("ALLOW_ONE_ENCODER is ON: a silent encoder won't stop it.");
        telemetry.addLine(String.format(Locale.US, "BATTERY: %.2f V", volts));
        if (volts < LOW_BATTERY_VOLTS) telemetry.addLine(String.format(Locale.US, "WARNING: UNDER %.1f V. PUT IN A CHARGED BATTERY FIRST.", LOW_BATTERY_VOLTS));
        if (stillTurning) telemetry.addLine("THE WHEEL IS STILL TURNING. It begins once the wheel stops.");
        telemetry.addLine("B stops everything at any time.");
        telemetry.update();
    }

    private void showResult() {

        double now = Clock.seconds();
        if (now < nextScreen) return;
        nextScreen = now + SCREEN_SECONDS;
        telemetry.addLine(passed && saveProblem.isEmpty() ? "PASS" : "FAILED");
        telemetry.addLine("Why: " + (passed && !saveProblem.isEmpty() ? "the checks passed but the result was not saved" : why));
        if (!slow.isEmpty()) telemetry.addLine(slow);
        if (!saveProblem.isEmpty()) telemetry.addLine("NOT SAVED: " + saveProblem + ". Fix that and run Flywheel Autotuner again.");
        else if (passed) telemetry.addLine("Next: OpMode Flywheel Shot Tuner. To use it in matches: connect the robot to the computer and build.");
        else if (why.equals(STOPPED)) telemetry.addLine("Next: run Flywheel Autotuner again when ready. Nothing from this run is used.");
        else telemetry.addLine("Next: fix what it says, then run Flywheel Autotuner again. Nothing from this run is used.");
        if (startVolts < LOW_BATTERY_VOLTS) telemetry.addLine(String.format(Locale.US, "Note: the battery was low at the start (%.2f V).", startVolts));
        if (!Double.isNaN(began)) telemetry.addLine(String.format(Locale.US, "Took %.0f s", ended - began));
        if (model() != null) {
            telemetry.addLine(passed ? "Numbers:" : "Numbers (NOT to be used):");
            telemetry.addLine(model().describe());
        }
        for (Map.Entry<String, String> e : result.entrySet()) {
            String key = e.getKey();
            if (key.equals("shooter") || key.equals("kind") || key.equals("valid") || key.equals("failure") || key.equals("run")) continue;
            telemetry.addLine(key + " = " + e.getValue());
        }
        telemetry.update();
    }

    @Override
    public void stop() {

        idleWheel();
        blocker.setState(Blocker.BlockerState.BLOCK);
        if (!over && engine != null) finish(false, "the OpMode was stopped before it finished");
        session.close();
    }
}
