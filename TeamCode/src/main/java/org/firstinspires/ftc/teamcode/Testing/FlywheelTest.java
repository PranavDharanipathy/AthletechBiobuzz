package org.firstinspires.ftc.teamcode.Testing;

import com.acmerobotics.dashboard.FtcDashboard;
import com.acmerobotics.dashboard.config.Config;
import com.acmerobotics.dashboard.telemetry.MultipleTelemetry;
import com.qualcomm.robotcore.eventloop.opmode.OpMode;
import com.qualcomm.robotcore.eventloop.opmode.TeleOp;
import com.qualcomm.robotcore.hardware.DcMotor;
import com.qualcomm.robotcore.hardware.DcMotorEx;

import org.firstinspires.ftc.robotcore.external.Telemetry;
import org.firstinspires.ftc.robotcore.external.navigation.CurrentUnit;
import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelActuator;
import org.firstinspires.ftc.teamcode.Utility.Clock;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredDcMotorEx;
import org.firstinspires.ftc.teamcode.Utility.MathUtil;
import org.firstinspires.ftc.teamcode.Utility.Monitoring.HardwareMonitor;

//bring up check for the two motor shooter. gamepad 1 held: X = shooter, B = shooter2, A = both
@Config
@TeleOp(group = "testing")
public class FlywheelTest extends OpMode {

    public static double POWER = 0.12;

    //one motor alone may need this much to start the wheel: the push ramps up from POWER, and is off over FAST
    private static final double MAX_POWER = 0.7, RAMP = 0.3, FAST = 400;
    private static final double JUDGE_SECONDS = 2.5;
    //wheel ticks/s: under REST it was stopped when the button went down, over MOVING it counts as turning
    private static final double REST = 60, MOVING = 60;

    private static final int NONE = 0, FIRST = 1, SECOND = 2, BOTH = 3;

    private FlywheelActuator actuator;
    private DcMotorEx first, second;

    private int mode = NONE;
    private double heldSince, push;
    private boolean fromRest;

    private String firstVerdict, secondVerdict, firstEncoderVerdict, secondEncoderVerdict, bothVerdict;

    private Telemetry telemetry;

    @Override
    public void init() {

        telemetry = new MultipleTelemetry(super.telemetry, FtcDashboard.getInstance().getTelemetry());

        first = new MonitoredDcMotorEx(hardwareMap, DeviceConstants.flywheelMotorDeviceName, false);
        second = new MonitoredDcMotorEx(hardwareMap, DeviceConstants.flywheelMotor2DeviceName, false);
        actuator = new FlywheelActuator(first, second);
        //the idle one mustn't brake the wheel, and it has to turn by hand
        first.setZeroPowerBehavior(DcMotor.ZeroPowerBehavior.FLOAT);
        second.setZeroPowerBehavior(DcMotor.ZeroPowerBehavior.FLOAT);
    }

    @Override
    public void init_loop() {

        HardwareMonitor.get().update();
        telemetry.addLine("After START, hold X = shooter, B = shooter2, A = both. Start each from a stopped wheel.");
        telemetry.update();
    }

    @Override
    public void loop() {

        HardwareMonitor.get().update();

        int held = gamepad1.a || gamepad1.x && gamepad1.b ? BOTH : gamepad1.x ? FIRST : gamepad1.b ? SECOND : NONE;
        double firstSpeed = first.getVelocity() / FlywheelConstants.FLYWHEEL_MOTOR_TO_WHEEL;
        double secondSpeed = FlywheelActuator.secondEncoderSign() * second.getVelocity() / FlywheelConstants.FLYWHEEL_MOTOR_TO_WHEEL;
        double now = Clock.seconds();

        if (held != mode) {

            mode = held;
            heldSince = now;
            push = 0;
            fromRest = Math.abs(firstSpeed) < REST && Math.abs(secondSpeed) < REST;
        }
        double speed = Math.max(Math.abs(firstSpeed), Math.abs(secondSpeed));
        if (mode == NONE || speed > FAST) push = 0;
        else if (speed <= MOVING) push = MathUtil.clamp(POWER + RAMP * (now - heldSince), 0, MAX_POWER);
        actuator.setPowers(mode == FIRST || mode == BOTH ? push : 0, mode == SECOND || mode == BOTH ? push : 0);
        if (mode != NONE && fromRest && now - heldSince >= JUDGE_SECONDS) judge(firstSpeed, secondSpeed);

        if (mode != NONE && !fromRest) telemetry.addLine("Wheel was still turning: let go, wait for it to stop, hold again");
        addVerdict(firstVerdict);
        addVerdict(secondVerdict);
        addVerdict(firstEncoderVerdict);
        addVerdict(secondEncoderVerdict);
        addVerdict(bothVerdict);
        addMotor(DeviceConstants.flywheelMotorDeviceName, first, firstSpeed);
        addMotor(DeviceConstants.flywheelMotor2DeviceName, second, secondSpeed);
        telemetry.addData("Power now", "%.2f", push);
        telemetry.update();
    }

    private void judge(double firstSpeed, double secondSpeed) {

        boolean firstCounts = Math.abs(firstSpeed) > MOVING;
        boolean secondCounts = Math.abs(secondSpeed) > MOVING;
        boolean moving = firstCounts || secondCounts;

        if (mode == BOTH) {

            bothVerdict = moving ? "both: turning" : "both: no movement. They may be fighting: check X and B alone";
            return;
        }

        if (!moving) {

            if (mode == FIRST) firstVerdict = "shooter: no movement, check its config name and power cable";
            else secondVerdict = "shooter2: no movement, check its config name and power cable";
            return;
        }

        firstEncoderVerdict = firstCounts ? null : "shooter encoder not counting (cable?): fix this one before tuning";
        secondEncoderVerdict = secondCounts ? null : "shooter2 encoder not counting (cable?): fix its cable, the Autotuner won't run without it";

        if (mode == FIRST) {

            if (firstCounts && firstSpeed < 0) firstVerdict = "shooter counts BACKWARD: check its motor and encoder wiring";
            else firstVerdict = "shooter: turns. LOOK: it must turn the launching way, else flip BOTH directions";
            if (firstCounts && secondCounts && firstSpeed * secondSpeed < 0) secondVerdict = "shooter2 is BACKWARD: flip FLYWHEEL_MOTOR_2_DIRECTION";
        }
        else if (!firstCounts) secondVerdict = "shooter2: turns, but its direction needs shooter's encoder to judge";
        else if (firstSpeed < 0) secondVerdict = "shooter2 pushes the wheel BACKWARD: flip FLYWHEEL_MOTOR_2_DIRECTION";
        else secondVerdict = "shooter2: pushes the wheel the same way as shooter";
    }

    private void addVerdict(String verdict) {
        if (verdict != null) telemetry.addLine(verdict);
    }

    private void addMotor(String name, DcMotorEx motor, double speed) {

        double rpm = speed * 60 / FlywheelConstants.FLYWHEEL_TICKS_PER_REV;
        telemetry.addData(name, "%.0f wheel ticks/s, %.0f rpm, %.2f A", speed, rpm, motor.getCurrent(CurrentUnit.AMPS));
    }

    @Override
    public void stop() {
        actuator.setPower(0);
    }
}
