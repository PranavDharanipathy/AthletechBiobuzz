package org.firstinspires.ftc.teamcode.Tuners;

import static android.os.SystemClock.sleep;

import com.acmerobotics.dashboard.FtcDashboard;
import com.acmerobotics.dashboard.config.Config;
import com.acmerobotics.dashboard.telemetry.MultipleTelemetry;
import com.qualcomm.robotcore.eventloop.opmode.OpMode;
import com.qualcomm.robotcore.eventloop.opmode.TeleOp;
import com.qualcomm.robotcore.hardware.DcMotor;
import com.qualcomm.robotcore.hardware.DcMotorEx;
import com.qualcomm.robotcore.hardware.DcMotorSimple;

import org.firstinspires.ftc.robotcore.external.Telemetry;
import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Tuners.Load.MatchLoad;
import org.firstinspires.ftc.teamcode.Utility.GeneralVeloMotor;

@Config
@TeleOp (group = "tuning")
public class GeneralVeloMotorTuner extends OpMode {

    public static long LOOP_TIME = 60;

    public static String motorName = "";

    private GeneralVeloMotor motor;

    public static DcMotorSimple.Direction DIRECTION = DcMotorSimple.Direction.FORWARD;

    public static double VELOCITY = 0;

    public static double KP = 0;
    public static double KD = 0;
    public static double KFF = 0;

    private Telemetry telemetry;

    private MatchLoad load;

    //the other flywheel motor: same wheel, so it gets the same power. null for any other motor
    private DcMotorEx partner;

    @Override
    public void init() {

        motor = new GeneralVeloMotor(hardwareMap, motorName);
        boolean intake = motorName.equals(DeviceConstants.leftIntakeMotorDeviceName) || motorName.equals(DeviceConstants.rightIntakeMotorDeviceName);
        boolean second = motorName.equals(DeviceConstants.flywheelMotor2DeviceName);
        boolean flywheel = second || motorName.equals(DeviceConstants.flywheelMotorDeviceName);
        partner = null;
        if (flywheel) {

            partner = hardwareMap.get(DcMotorEx.class, second ? DeviceConstants.flywheelMotorDeviceName : DeviceConstants.flywheelMotor2DeviceName);
            partner.setDirection(second ? FlywheelConstants.FLYWHEEL_MOTOR_DIRECTION : FlywheelConstants.FLYWHEEL_MOTOR_2_DIRECTION);
            partner.setMode(DcMotor.RunMode.RUN_WITHOUT_ENCODER);
            motor.getMotor().setDirection(second ? FlywheelConstants.FLYWHEEL_MOTOR_2_DIRECTION : FlywheelConstants.FLYWHEEL_MOTOR_DIRECTION);
            motor.getMotor().setMode(DcMotor.RunMode.RUN_WITHOUT_ENCODER);
        }
        load = (intake ? MatchLoad.tuning(MatchLoad.Part.INTAKE) : flywheel ? MatchLoad.tuning(MatchLoad.Part.FLYWHEEL) : MatchLoad.tuning()).build(hardwareMap);

        telemetry = new MultipleTelemetry(super.telemetry, FtcDashboard.getInstance().getTelemetry());

        telemetry.setMsTransmissionInterval(50);
        telemetry.addLine(load.warning("START"));
        telemetry.update();
    }

    @Override
    public void start() {
        load.start();
    }

    @Override
    public void loop() {

        long began = System.nanoTime();
        //flywheel: VELOCITY is wheel ticks/s, the directions come from FlywheelConstants
        double scale = partner == null ? 1 : FlywheelConstants.FLYWHEEL_MOTOR_TO_WHEEL;
        if (partner == null) motor.setDirection(DIRECTION);
        else {

            boolean over = Math.max(Math.abs(motor.getMotor().getVelocity()), Math.abs(partner.getVelocity())) / scale > FlywheelConstants.FLYWHEEL_MAX_SPEED;
            motor.setMotorActivity(over ? GeneralVeloMotor.MotorActivity.STOP : GeneralVeloMotor.MotorActivity.RUN);
        }
        motor.setVelocityPDFCoefficients(KP, KD, KFF);
        motor.setVelocity(VELOCITY * scale);
        motor.update();
        if (partner != null) partner.setPower(motor.getPower());
        load.update();

        telemetry.addData("velocity", motor.getVelocity() / scale);
        telemetry.addData("power", motor.getPower());
        telemetry.addData("p", motor.p);
        telemetry.addData("d", motor.d);
        telemetry.addData("ff", motor.ff);
        telemetry.addData("match load", load.describe());
        telemetry.update();

        sleep(Math.max(0, LOOP_TIME - (System.nanoTime() - began) / 1000000));
    }

    @Override
    public void stop() {
        load.stop();
    }
}
