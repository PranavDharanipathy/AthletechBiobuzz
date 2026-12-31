package org.firstinspires.ftc.teamcode.Tuners;

import com.acmerobotics.dashboard.FtcDashboard;
import com.acmerobotics.dashboard.config.Config;
import com.acmerobotics.dashboard.telemetry.MultipleTelemetry;
import com.qualcomm.robotcore.eventloop.opmode.LinearOpMode;
import com.qualcomm.robotcore.eventloop.opmode.TeleOp;
import com.qualcomm.robotcore.hardware.VoltageSensor;

import org.firstinspires.ftc.robotcore.external.Telemetry;
import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Constants.IntakeConstants;
import org.firstinspires.ftc.teamcode.Constants.TunedConstants;
import org.firstinspires.ftc.teamcode.Systems.Blocker;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.Flywheel;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelModel;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelPIDVSCoefficients;
import org.firstinspires.ftc.teamcode.Systems.Intake.Dropdown;
import org.firstinspires.ftc.teamcode.Systems.Intake.IntakeMotor;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.FlywheelSession;
import org.firstinspires.ftc.teamcode.Tuners.Load.MatchLoad;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredDcMotorEx;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredServo;
import org.firstinspires.ftc.teamcode.Utility.MathUtil;
import org.firstinspires.ftc.teamcode.Utility.Monitoring.HardwareMonitor;
import org.firstinspires.ftc.teamcode.Utility.Recording.Recorder;
import org.firstinspires.ftc.teamcode.Utility.Recording.RobotRecording;

import java.util.Map;

@Config
@TeleOp(name = "Flywheel Manual Tuner", group = "tuning")
public class FlywheelManualTuner extends LinearOpMode {

    public static boolean SHOOT = false;
    public static boolean RUN_INTAKE = true;

    public static int LOOP_TIME = (int) Math.round(TunedConstants.LOOP_TIME_MS);

    public enum TUNING_STAGES {

        PIDVS, STABILITY
    }

    public static TUNING_STAGES TUNING_STAGE = TUNING_STAGES.PIDVS;

    //the wheel model (FlywheelModel); these and the gains are loaded at INIT
    public static double ACCEL_PER_VOLT;
    public static double KV;
    public static double KS;
    public static double F0;
    public static double F1;
    public static double F2;
    public static double SOFTNESS;

    public static double KP_FAR;
    public static double KP_CLOSE;
    public static double KD;
    public static double KI_FAR = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.kiFar;
    public static double KI_CLOSE = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.kiClose;
    public static double KS_SIGN_WIDTH = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.ksSignWidth;
    public static double KI_SMASH = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.kISmash;
    public static double I_SWITCH = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.iSwitch;
    public static double P_SWITCH = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.pSwitch;

    public static double D_MIN = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.minD, D_MAX = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.maxD;
    public static double I_MIN = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.minI, I_MAX = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.maxI;
    public static double P_MIN = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.minP, P_MAX;

    public static double VOLTAGE_SAMPLE_PERIOD = FlywheelConstants.FLYWHEEL_VOLTAGE_SAMPLE_PERIOD;
    public static double VOLTAGE_FILTER_TAU = FlywheelConstants.FLYWHEEL_VOLTAGE_FILTER_TAU;

    //wheel ticks/s; 0 at every INIT, nothing spins until it's set
    public static double VELOCITY;

    //what the dashboard values were last loaded from: same source again keeps your edits
    private static String loadedFrom = "";

    private Flywheel flywheel;
    private IntakeMotor intake;
    private Blocker blocker;
    private Dropdown dropdown;
    private MatchLoad load;
    private FlywheelPIDVSCoefficients coefficients;
    private VoltageSensor batteryVoltageSensor;
    private final FlywheelModel model = new FlywheelModel();
    private String valuesFrom = "";

    @Override
    public void runOpMode() {

        Telemetry telemetry = new MultipleTelemetry(this.telemetry, FtcDashboard.getInstance().getTelemetry());

        telemetry.setMsTransmissionInterval(12);

        VELOCITY = 0;
        SHOOT = false;
        loadStartValues();

        intake = new IntakeMotor(hardwareMap);
        dropdown = new Dropdown(hardwareMap);
        blocker = new Blocker(new MonitoredServo(hardwareMap, DeviceConstants.blockerServoDeviceName, false));

        batteryVoltageSensor = hardwareMap.voltageSensor.iterator().next();

        flywheel = new Flywheel(new MonitoredDcMotorEx(hardwareMap, DeviceConstants.flywheelMotorDeviceName, false), new MonitoredDcMotorEx(hardwareMap, DeviceConstants.flywheelMotor2DeviceName, false));
        flywheel.initVoltageSensor(hardwareMap);

        //a copy: dashboard edits must not leak into the constants a TeleOp run later reads
        FlywheelPIDVSCoefficients c = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS;
        coefficients = new FlywheelPIDVSCoefficients(c.kpFar, c.kpClose, c.kiFar, c.kiClose, c.kd, c.kv, c.ks, c.ksSignWidth, c.iSwitch, c.pSwitch, c.kISmash, c.minP, c.maxP, c.minI, c.maxI, c.minD, c.maxD);
        //so there is always a usable set, whatever is on the dashboard
        flywheel.setVelocityPIDVSCoefficients(coefficients);
        applyValues();

        load = MatchLoad.tuning(MatchLoad.Part.FLYWHEEL, MatchLoad.Part.BLOCKER, MatchLoad.Part.INTAKE, MatchLoad.Part.DROPDOWN).build(hardwareMap);

        telemetry.addData("Start values from", valuesFrom);
        telemetry.addLine("VELOCITY is 0: the flywheel stands still until you set it in FTC Dashboard > FlywheelManualTuner");
        telemetry.addLine(load.warning("START"));
        telemetry.update();

        if (isStopRequested()) return;
        waitForStart();
        if (isStopRequested()) return;

        Recorder recorder = RobotRecording.open("FlywheelManualTuner");
        RobotRecording.loop(recorder);
        RobotRecording.flywheel(recorder, flywheel);
        load.record(recorder);
        recorder.meta("shooter", "two_motor_1_2");
        recorder.meta("flywheel_values_from", valuesFrom);

        flywheel.reset();
        load.start();

        try {

            while (opModeIsActive()) {

                long began = System.nanoTime();
                HardwareMonitor.get().update();

                boolean usable = applyValues();
                double target = usable && MathUtil.isFinite(VELOCITY) ? MathUtil.clamp(VELOCITY, 0, FlywheelConstants.FLYWHEEL_MAX_SPEED) : 0;

                flywheel.setVoltageFilter(VOLTAGE_SAMPLE_PERIOD, VOLTAGE_FILTER_TAU);
                flywheel.setVelocity(target, true);
                flywheel.setFeeding(SHOOT);
                flywheel.update();

                blocker.setState(SHOOT ? Blocker.BlockerState.CLEAR : Blocker.BlockerState.BLOCK);
                intake.setVelocity(RUN_INTAKE ? IntakeConstants.INTAKE_VELOCITY : 0);
                intake.update();
                dropdown.setState(Dropdown.stateFor(false));
                load.update();
                recorder.sample();

                if (!usable) telemetry.addLine("BAD MODEL VALUES (need ACCEL_PER_VOLT, KV, SOFTNESS > 0 and F0, F1, F2 >= 0): flywheel stopped");
                else if (VELOCITY == 0) telemetry.addLine("VELOCITY is 0: nothing spins until you set it in FTC Dashboard"); //exact ok: a command compared to 0
                else if (target != VELOCITY) telemetry.addData("VELOCITY out of range", "running %.0f (0 to %.0f)", target, FlywheelConstants.FLYWHEEL_MAX_SPEED); //exact ok: clamped or not
                if (flywheel.isOverspeed()) telemetry.addLine("OVERSPEED: power cut");
                if (flywheel.getMotorPower() > 0 && flywheel.getFirstRawVelocity() < -300) telemetry.addLine("shooter's ENCODER counts BACKWARDS: set VELOCITY to 0, then check FLYWHEEL_MOTOR_DIRECTION and its motor and encoder cables");
                if (flywheel.getMotorPower() > 0 && flywheel.getSecondRawVelocity() < -300) telemetry.addLine("shooter2's ENCODER counts BACKWARDS: set VELOCITY to 0, then check FLYWHEEL_MOTOR_2_DIRECTION and its motor and encoder cables");
                if (!flywheel.getWheelFault().isEmpty()) telemetry.addLine(flywheel.getWheelFault());
                if (!flywheel.getSpeedReader().driverLine().isEmpty()) telemetry.addLine(flywheel.getSpeedReader().driverLine());
                if (flywheel.isEncoderDead()) telemetry.addLine("NO ENCODER READING: feedforward only");

                telemetry.addData("Start values from", valuesFrom);
                telemetry.addData("Target Velocity", flywheel.getTargetVelocity());
                telemetry.addData("Current Velocity", flywheel.getCurrentVelocity());
                telemetry.addData("Encoder shooter", flywheel.getFirstRawVelocity());
                telemetry.addData("Encoder shooter2", flywheel.getSecondRawVelocity());
                telemetry.addData("Second encoder", flywheel.getSpeedReader().isSecondPresent() ? "yes" : "no (shows once the wheel turns)");
                telemetry.addData("Raw Velocity", flywheel.getRawVelocity());
                telemetry.addData("Error", flywheel.getError());
                telemetry.addData("Load (V)", flywheel.load);
                telemetry.addData("voltage", batteryVoltageSensor.getVoltage());
                telemetry.addData("filtered voltage", flywheel.getFilteredVolts());
                telemetry.addData("Flywheel motor power", flywheel.getMotorPower());
                telemetry.addData("p", flywheel.getPIDVS()[0]);
                telemetry.addData("i", flywheel.getPIDVS()[1]);
                telemetry.addData("d", flywheel.getPIDVS()[2]);
                telemetry.addData("v", flywheel.getPIDVS()[3]);

                if (TUNING_STAGE == TUNING_STAGES.STABILITY) {
                    telemetry.addData("Is At Velocity And Stable", flywheel.isAtVelocityAndStable(FlywheelConstants.FLYWHEEL_VELOCITY_MARGIN_OF_ERROR, FlywheelConstants.FLYWHEEL_STABILITY_MARGIN_OF_ERROR));
                }

                telemetry.addData("Match load", load.describe());
                telemetry.addData("Log", recorder.status());
                telemetry.update();

                sleep(Math.max(0, LOOP_TIME - (System.nanoTime() - began) / 1000000));
            }
        }
        finally {

            flywheel.setVelocity(0, true);
            flywheel.update();
            intake.setVelocity(0);
            intake.update();
            blocker.setState(Blocker.BlockerState.BLOCK);
            load.stop();
            recorder.close();
        }
    }

    //false = the model can't be used, the last good one stays
    private boolean applyValues() {

        coefficients.updateCoefficients(
                KP_FAR, KP_CLOSE,
                KI_FAR, KI_CLOSE,
                KD,
                KV,
                KS,
                KS_SIGN_WIDTH,
                I_SWITCH,
                P_SWITCH,
                KI_SMASH,
                P_MIN, P_MAX,
                I_MIN, I_MAX,
                D_MIN, D_MAX
        );

        model.accelPerVolt = ACCEL_PER_VOLT;
        model.kv = KV;
        model.ks = KS;
        model.f0 = F0;
        model.f1 = F1;
        model.f2 = F2;
        model.softness = SOFTNESS;
        if (!model.usable()) return false;
        flywheel.setVelocityPIDVSCoefficients(coefficients);
        flywheel.setModel(model);
        return true;
    }

    private void loadStartValues() {

        Map<String, String> wheel = FlywheelSession.latestWheel();
        boolean found = wheel != null && !wheel.isEmpty();
        String source = found ? "newest wheel run " + wheel : "constants";
        String problem = "";

        double[] values = null;
        if (found) {

            String[] keys = {"accel_per_volt", "kv", "ks", "friction_f0", "friction_f1", "friction_f2", "softness", "kp_far", "kp_close", "kd", "max_p"};
            values = new double[keys.length];
            for (int k = 0; k < keys.length; k++) {

                try {
                    values[k] = Double.parseDouble(wheel.get(keys[k]).trim());
                }
                catch (RuntimeException e) {
                    values = null;
                    problem = " (newest wheel run has no usable " + keys[k] + ", not used)";
                    break;
                }
            }
        }

        valuesFrom = (values != null ? "newest wheel run" : "constants") + problem;
        if (source.equals(loadedFrom)) {
            valuesFrom += ", with your dashboard edits since";
            return;
        }
        loadedFrom = source;

        if (values == null) {

            FlywheelModel m = FlywheelModel.fromConstants();
            FlywheelPIDVSCoefficients c = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS;
            values = new double[] {m.accelPerVolt, m.kv, m.ks, m.f0, m.f1, m.f2, m.softness, c.kpFar, c.kpClose, c.kd, c.maxP};
        }

        ACCEL_PER_VOLT = values[0];
        KV = values[1];
        KS = values[2];
        F0 = values[3];
        F1 = values[4];
        F2 = values[5];
        SOFTNESS = values[6];
        KP_FAR = values[7];
        KP_CLOSE = values[8];
        KD = values[9];
        P_MAX = values[10];
    }
}
