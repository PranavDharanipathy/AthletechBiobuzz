package org.firstinspires.ftc.teamcode.Tuners.Load;

import com.acmerobotics.dashboard.config.Config;
import com.qualcomm.robotcore.eventloop.opmode.TeleOp;
import com.qualcomm.robotcore.hardware.VoltageSensor;

import org.firstinspires.ftc.robotcore.internal.system.AppUtil;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Constants.TurretConstants;
import org.firstinspires.ftc.teamcode.Systems.Alliance.Alliance;
import org.firstinspires.ftc.teamcode.Systems.Blocker;
import org.firstinspires.ftc.teamcode.Systems.Drivetrain.Drivetrain;
import org.firstinspires.ftc.teamcode.Systems.Intake.FIArm;
import org.firstinspires.ftc.teamcode.Systems.Intake.Intake;
import org.firstinspires.ftc.teamcode.Systems.Shooter;
import org.firstinspires.ftc.teamcode.TeleOp.TeleOpBaseOpMode;
import org.firstinspires.ftc.teamcode.Utility.Clock;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredVoltageSensor;
import org.firstinspires.ftc.teamcode.Utility.Monitoring.HardwareMonitor;

import java.io.File;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.OutputStreamWriter;
import java.io.Writer;
import java.nio.charset.Charset;
import java.text.SimpleDateFormat;
import java.util.Date;
import java.util.Locale;
import java.util.Map;

@Config
@TeleOp (name = "Match Load Tuner", group = "tuning")
public class MatchLoadTuner extends TeleOpBaseOpMode {

    public static final String FOLDER = "MatchLoadTuner";

    public static boolean RED = true;
    public static double TURRET_TOLERANCE_DEGREES = 1;

    private static final int MAX_SAMPLES = 60000;

    private final Intake intake = new Intake().asSubsystem();
    private final Blocker blocker = new Blocker().asSubsystem();
    private final Shooter shooter = new Shooter();

    private Drivetrain drivetrain;
    private VoltageSensor hubVoltage;
    private MatchLoadMeter meter;
    private File folder;
    private String saved;

    @Override
    public void init() {

        initializeComponents(RED ? Alliance.RED : Alliance.BLUE);
        applyComponentTraits();

        drivetrain = createDrivetrain();

        intake.provideComponents(new Intake(super.intake, fiArm, dropdown), controller1);
        blocker.provideComponents(super.blocker, controller1, flywheel, turret);
        shooter.provideComponents(flywheel, turret, follower, controller1, controller2);

        hubVoltage = new MonitoredVoltageSensor(flywheel.getVoltageSensor(), "matchLoadTuner", false);
        meter = new MatchLoadMeter(MAX_SAMPLES, FlywheelConstants.FLYWHEEL_VELOCITY_MARGIN_OF_ERROR, TURRET_TOLERANCE_DEGREES, FlywheelConstants.FLYWHEEL_VOLTAGE_SAMPLE_PERIOD, FlywheelConstants.FLYWHEEL_VOLTAGE_FILTER_TAU);

        addDriverTelemetry(shooter);
        addLoopTimeTelemetry();
        telemetry.addData("Match Load Tuner", () -> saved != null ? saved : (RED ? "RED" : "BLUE") + ": play a whole match like a match (intake, shoot, drive). STOP saves. " + meter.status());
        record(shooter, blocker, intake, drivetrain);

        setUpLynxModule();
    }

    @Override
    public void start() {

        shooter.start(alliance);
        folder = new File(new File(AppUtil.ROBOT_DATA_DIR, FOLDER), new SimpleDateFormat("yyyyMMdd-HHmmss", Locale.US).format(new Date()));
    }

    @Override
    public void loop() {

        clearCacheOfLynxModule();

        controller1.getInformation();
        controller2.getInformation();

        double readStart = Clock.seconds();
        double volts = hubVoltage.getVoltage();
        double now = Clock.seconds();

        blocker.update();
        follower.update();
        intake.update();
        shooter.update();
        drivetrain.update();

        measure(now, volts, now - readStart);
    }

    private void measure(double now, double volts, double readSeconds) {

        HardwareMonitor monitor = HardwareMonitor.get();
        double tpd = ShooterConstants.TURRET_TICKS_PER_DEGREE;
        meter.t = now;
        meter.loopMs = monitor.getLastLoopMs();
        meter.batteryVolts = monitor.getBatteryVoltage();
        meter.currentAmps = monitor.getTotalCurrentAmps();
        meter.flywheelTarget = flywheel.getTargetVelocity();
        meter.flywheelVelocity = flywheel.getCurrentVelocity();
        meter.hubVolts = volts;
        meter.hubReadSeconds = readSeconds;
        meter.turretActive = TurretConstants.TURRET_ENABLED && !turret.isEncoderFrozen();
        meter.turretTarget = turret.getTargetPosition() / tpd;
        meter.turretPosition = turret.getPosition() / tpd;
        meter.turretVelocity = turret.getVelocity() / tpd;
        meter.turretVolts = turret.getVolts();
        meter.intakeOn = super.intake.getTargetVelocity() > 0;
        meter.blockerOpen = super.blocker.getState() == Blocker.BlockerState.CLEAR;
        meter.fiArmDown = fiArm.getState() == FIArm.FIArmState.DEPLOY;
        meter.add();
    }

    @Override
    public void stop() {

        super.stop();
        if (meter == null || folder == null || saved != null) return;
        Map<String, String> results = meter.finish();
        StringBuilder b = new StringBuilder();
        b.append("opmode=").append(getClass().getSimpleName()).append('\n');
        b.append("alliance=").append(RED ? "RED" : "BLUE").append('\n');
        for (Map.Entry<String, String> e : results.entrySet()) b.append(e.getKey()).append('=').append(e.getValue()).append('\n');
        boolean ok = folder.isDirectory() || folder.mkdirs();
        ok = ok && write(new File(folder, "result.properties"), b.toString());
        ok = ok && write(new File(folder, "report.md"), meter.report("Match Load Tuner " + folder.getName()));
        saved = ok ? "saved " + folder.getPath() : "COULDN'T SAVE to " + folder.getPath();
        telemetry.addLine(saved);
        telemetry.update();
    }

    private static boolean write(File file, String text) {

        try (Writer w = new OutputStreamWriter(new FileOutputStream(file), Charset.forName("UTF-8"))) {
            w.write(text);
            return true;
        } catch (IOException e) {
            return false;
        }
    }
}
