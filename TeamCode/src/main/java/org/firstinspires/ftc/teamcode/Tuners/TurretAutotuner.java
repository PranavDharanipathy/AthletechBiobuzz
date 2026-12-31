package org.firstinspires.ftc.teamcode.Tuners;

import com.acmerobotics.dashboard.FtcDashboard;
import com.acmerobotics.dashboard.config.Config;
import com.acmerobotics.dashboard.telemetry.MultipleTelemetry;
import com.qualcomm.robotcore.eventloop.opmode.TeleOp;
import com.qualcomm.robotcore.hardware.AnalogInput;

import org.firstinspires.ftc.robotcore.external.Telemetry;
import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Constants.TunedConstants;
import org.firstinspires.ftc.teamcode.Constants.TurretConstants;
import org.firstinspires.ftc.teamcode.Systems.Alliance.Alliance;
import org.firstinspires.ftc.teamcode.Systems.Turret.TurretAbsolute;
import org.firstinspires.ftc.teamcode.TeleOp.TeleOpBaseOpMode;
import org.firstinspires.ftc.teamcode.Tuners.Load.MatchLoad;
import org.firstinspires.ftc.teamcode.Utility.CsvLogger;
import org.firstinspires.ftc.teamcode.Utility.RunFolder;

import java.io.File;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.OutputStreamWriter;
import java.io.Writer;
import java.nio.charset.Charset;
import java.util.List;
import java.util.Locale;
import java.util.Map;

@Config
@TeleOp(name = "Turret Autotuner", group = "tuning")
public class TurretAutotuner extends TeleOpBaseOpMode {

    public static int ROUNDS = TurretAutotuneEngine.ROUNDS;
    public static boolean CALIBRATE = true;

    private static final String[] COLUMNS = {"t", "stage", "target", "position", "volts", "available_volts", "p", "i", "d", "f", "s", "v"};

    private TurretAutotuneEngine engine;
    private CsvLogger logger;
    private final double[] row = new double[COLUMNS.length];
    private File folder;
    private String lastStage = "";
    private int stageNumber = 0;
    private boolean saved = false, stopped = false;
    private double startTime, volts;
    private Telemetry telemetry;
    private MatchLoad load;
    private AnalogInput absolute, absoluteWired;
    //null until picked (X absolute + quadrature, Y quadrature only): nothing moves before that
    private Boolean useAbsolute;
    private final TurretAbsolute.Tracker absoluteTrack = new TurretAbsolute.Tracker();

    @Override
    public void init() {

        telemetry = new MultipleTelemetry(super.telemetry, FtcDashboard.getInstance().getTelemetry());
        initializeComponents(Alliance.BLUE);
        applyComponentTraits();
        recorder.channel("autotune", "target", "deg", "what the engine asks for", () -> engine != null ? engine.getTarget() / ShooterConstants.TURRET_TICKS_PER_DEGREE : Double.NaN);
        recorder.channel("autotune", "volts", "V", "", () -> engine != null ? engine.getVolts() : Double.NaN);
        recorder.watch("autotune", "stage", () -> engine != null ? engine.getStage() : null);
        record(null, null, null, null);
        //no wheel: held at 1450 for 17 min it takes most of a battery (8 A, two-motor shooter), and the turret's servos are on the hubs' regulated 5 V (LOAD.md)
        load = MatchLoad.tuning(MatchLoad.Part.TURRET, MatchLoad.Part.FLYWHEEL).from(this).build(hardwareMap);
        absoluteWired = hardwareMap.tryGet(AnalogInput.class, TurretConstants.TURRET_ABSOLUTE_DEVICE_NAME);
        recorder.channel("autotune", "absolute_mode", "0/1", "1 = absolute + quadrature, 0 = quadrature only, NaN = not picked", () -> useAbsolute == null ? Double.NaN : useAbsolute ? 1 : 0);
        load.record(recorder);
        setUpLynxModule();
    }

    @Override
    public void init_loop() {

        telemetry.addLine("TURRET AUTOTUNER");
        controller1.getInformation();
        pickMode();
        telemetry.addLine(modeLine());
        telemetry.addLine("Turret straight forward at INIT (that's 0). Robot still, hands and wires clear: it swings up to ~90 deg each way.");
        telemetry.addLine("First it twitches each way (encoder check), then CALIBRATE: DPAD left/right turns it, A marks: point it out the robot's LEFT side (A), RIGHT side (A), straight forward (A).");
        telemetry.addLine("Measures friction and speed per volt, tunes the gains with step moves, then runs a match course (ramps, wobble, nudges, holds) to tune out shake. About " + (8 + 5 * ROUNDS) + " minutes.");
        telemetry.addLine("B or STOP during the match course keeps what's tuned so far; before it, it throws the run away.");
        telemetry.addData("Rounds (dashboard ROUNDS)", ROUNDS);
        telemetry.addLine(load.warning("the encoder mode is picked"));
        telemetry.update();
    }

    private void pickMode() {

        if (controller1.xHasJustBeenPressed && absoluteWired != null) useAbsolute = true;
        if (controller1.yHasJustBeenPressed) useAbsolute = false;
    }

    private String modeLine() {

        String abs = absoluteWired == null ? "X: absolute + quadrature (not available: no " + TurretConstants.TURRET_ABSOLUTE_DEVICE_NAME + " analog input)" : "X: absolute + quadrature (home from the absolute encoder, calibrates it too)";
        String picked = useAbsolute == null ? "NOT PICKED: press X or Y (it waits after START until you do)" : useAbsolute ? "PICKED: absolute + quadrature" : "PICKED: quadrature only";
        return "Encoder mode, gamepad 1: " + abs + " / Y: quadrature only (home = where it points at INIT). " + picked;
    }

    private void begin() {

        load.start();
        if (useAbsolute) absolute = absoluteWired;
        else {
            absolute = null;
            turret.homeHereQuadratureOnly();
        }
        turret.setVoltageCompensation(TurretConstants.TURRET_VOLTAGE_COMPENSATION);
        double[] knobs = {TurretConstants.TURRET_KP_FAR, TurretConstants.TURRET_KP_CLOSE, TurretConstants.TURRET_KI_FAR, TurretConstants.TURRET_KI_CLOSE, TurretConstants.TURRET_KD_FAR, TurretConstants.TURRET_KD_CLOSE, TurretConstants.TURRET_K_HOLD_VOLTS, TurretConstants.TURRET_FRICTION_DEADBAND_DEGREES, TurretConstants.TURRET_MAX_I, TurretConstants.TURRET_STRIBECK_DEGREES_PER_SECOND};
        engine = new TurretAutotuneEngine(ShooterConstants.TURRET_TICKS_PER_DEGREE, knobs, TurretConstants.TURRET_GAIN, TurretConstants.TURRET_KINETIC_FRICTION, TurretConstants.TURRET_BREAKAWAY_FRICTION);
        engine.rounds = Math.max(1, ROUNDS);
        engine.calibrate = CALIBRATE;
        engine.codeAimDirection = ShooterConstants.TURRET_AIM_DIRECTION;
        engine.codeEncoderSign = TurretConstants.TURRET_ENCODER_DIRECTION.getMultiplier();
        folder = RunFolder.next("TurretAutotune", TunedConstants.TURRET_AUTOTUNE, TunedConstants.TURRET_CALIBRATION);
        logger = new CsvLogger(new File(folder, "samples.csv"), COLUMNS);
        startTime = System.nanoTime() * 1e-9;
    }

    private void stepTurret() {

        turret.readSensors();
        if (absolute != null) absoluteTrack.update(absolute.getVoltage(), absolute.getMaxVoltage(), turret.getPosition());
        double now = System.nanoTime() * 1e-9 - startTime;
        if (!stopped) engine.update(now, turret.getPosition());
        volts = stopped ? 0 : engine.getVolts();
        turret.setVolts(volts, volts);
    }

    @Override
    public void loop() {

        clearCacheOfLynxModule();
        controller1.getInformation();
        if (engine == null) {
            pickMode();
            turret.readSensors();
            turret.setVolts(0, 0);
            left_front.setPower(0);
            right_front.setPower(0);
            left_back.setPower(0);
            right_back.setPower(0);
            if (useAbsolute != null) begin();
            else {
                telemetry.addLine("Pick the encoder mode first (nothing moves until then):");
                telemetry.addLine(modeLine());
                telemetry.addLine(load.warning("you pick"));
                telemetry.update();
                return;
            }
        }
        //a finished or faulted run keeps its own screen
        if (controller1.bHasJustBeenPressed && !engine.isOver() && !engine.keepEarly() && !engine.isOver()) stopped = true;
        engine.input(controller1.curr_dpad_right ? 1 : controller1.curr_dpad_left ? -1 : 0, controller1.aHasJustBeenPressed);

        stepTurret();
        double now = System.nanoTime() * 1e-9 - startTime;

        left_front.setPower(0);
        right_front.setPower(0);
        left_back.setPower(0);
        right_back.setPower(0);
        load.update();

        if (!engine.getStage().equals(lastStage)) {
            lastStage = engine.getStage();
            stageNumber++;
        }
        log(now, volts);
        if ((engine.isDone() || engine.isFaulted() || engine.isCalibrationStop() || stopped) && !saved) save();
        if (saved) load.stop();
        show();
    }

    @Override
    public void stop() {

        //before the files: it kept pushing for as long as the SD card took
        turret.setVolts(0, 0);
        load.stop();
        //STOP on the Driver Station keeps what B would
        if (engine != null && !saved) {
            engine.keepEarly();
            save();
        }
        stopped = true;
        if (logger != null) logger.close();
        super.stop();
    }

    private void log(double now, double volts) {

        int k = 0;
        row[k++] = now;
        row[k++] = stageNumber;
        row[k++] = engine.getTarget();
        row[k++] = turret.getPosition();
        row[k++] = volts;
        row[k++] = turret.getCompensationVolts();
        row[k++] = engine.getController().p;
        row[k++] = engine.getController().i;
        row[k++] = engine.getController().d;
        row[k++] = engine.getController().f;
        row[k++] = engine.getController().s;
        row[k++] = engine.getController().v;
        logger.row(row);
    }

    private void show() {

        telemetry.addData("Encoder mode", useAbsolute ? "absolute + quadrature" : "quadrature only");
        telemetry.addData("Stage", engine.getStage());
        telemetry.addLine(stopped ? "STOPPED (B), not used: " + engine.whyNotKept() : engine.getStatus());
        telemetry.addData("Loop (ms)", "%.0f", 1000 * engine.loopSeconds());
        telemetry.addData("Absolute encoder", absolute == null ? (useAbsolute ? "not wired (" + TurretConstants.TURRET_ABSOLUTE_DEVICE_NAME + " analog input)" : "not used (quadrature only)") + ": home by eye" : String.format(Locale.US, "%.3f V, %.0f samples", absolute.getVoltage(), absoluteTrack.samples()));
        telemetry.addData("Turret (deg)", "%.1f -> %.1f", (turret.getPosition()) / engine.getTicksPerDegree(), engine.getTarget() / engine.getTicksPerDegree());
        List<String> history = engine.getHistory();
        for (int k = Math.max(0, history.size() - 8); k < history.size(); k++) telemetry.addLine(history.get(k));
        if (engine.isDone()) {
            telemetry.addLine("DONE. Saved to " + folder.getPath());
            telemetry.addLine("Plug in and build: it goes into TunedConstants.TURRET_* by itself.");
            for (Map.Entry<String, Double> e : engine.getResults().entrySet()) telemetry.addData(e.getKey(), "%.4g", e.getValue());
        }
        if (engine.isFaulted()) telemetry.addLine("FAULT: " + engine.getStatus());
        if (engine.isCalibrationStop()) telemetry.addLine("Saved to " + folder.getPath() + ". Plug in and build: the pull writes the calibration into TunedConstants.");
        telemetry.addData("Match load", load.describe());
        telemetry.update();
    }

    private void save() {

        saved = true;
        StringBuilder b = new StringBuilder("key,value\n");
        b.append("status,").append(engine.isDone() ? "done" : engine.isCalibrationStop() ? "calibrated" : engine.isFaulted() ? "fault" : "stopped").append('\n');
        b.append("message,").append((stopped ? "stopped: " + engine.whyNotKept() : engine.getStatus()).replace(',', ';')).append('\n');
        b.append("ticks_per_degree,").append(engine.getTicksPerDegree()).append('\n');
        b.append("rounds,").append(engine.rounds).append('\n');
        b.append("encoder_mode,").append(useAbsolute ? "absolute+quadrature" : "quadrature").append('\n');
        Map<String, Double> results = engine.getResults();
        Double front = results.get("calibrated_front_ticks"), aim = results.get("calibrated_aim_direction");
        if (absolute != null && front != null && aim != null && absoluteTrack.slope() == absoluteTrack.slope()) { //exact ok: NaN test
            results.put("absolute_front_volts", absoluteTrack.frontVolts(front, absolute.getMaxVoltage()));
            results.put("absolute_sign", Math.signum(absoluteTrack.slope()) * aim);
            results.put("absolute_shaft_degrees_per_tick", absoluteTrack.slope());
        }
        //stopped (B) right after CALIBRATE still keeps the calibration: Pranav stops there
        for (Map.Entry<String, Double> e : results.entrySet()) {
            boolean calibration = e.getKey().startsWith("calibrated_") || e.getKey().startsWith("absolute_") || e.getKey().startsWith("home_");
            if (engine.isDone() || engine.isCalibrationStop() || calibration) b.append(e.getKey()).append(',').append(e.getValue()).append('\n');
        }
        for (String h : engine.getHistory()) b.append("history,").append(h.replace(',', ';')).append('\n');
        folder.mkdirs();
        File file = new File(folder, "result.csv");
        try (Writer w = new OutputStreamWriter(new FileOutputStream(file), Charset.forName("UTF-8"))) {
            w.write(b.toString());
        } catch (IOException e) {
            telemetry.log().add("couldn't write " + file);
        }
    }
}
