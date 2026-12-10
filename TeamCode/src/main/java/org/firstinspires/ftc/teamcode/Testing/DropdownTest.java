package org.firstinspires.ftc.teamcode.Testing;

import com.acmerobotics.dashboard.config.Config;
import com.qualcomm.robotcore.eventloop.opmode.OpMode;
import com.qualcomm.robotcore.eventloop.opmode.TeleOp;
import com.qualcomm.robotcore.hardware.Servo;

import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;

@Config
@TeleOp(group = "testing")
public class DropdownTest extends OpMode {

    public static Servo.Direction LEFT_DIRECTION = Servo.Direction.FORWARD;
    public static Servo.Direction RIGHT_DIRECTION = Servo.Direction.FORWARD;

    public static boolean SAME = true; //SAME on: both go to POSITION; off: LEFT_POSITION / RIGHT_POSITION
    public static double POSITION = 0.0;
    public static double LEFT_POSITION = 0.0;
    public static double RIGHT_POSITION = 0.0;

    private Servo left, right;

    @Override
    public void init() {

        left = hardwareMap.servo.get(DeviceConstants.dropdownLeftServoDeviceName);
        right = hardwareMap.servo.get(DeviceConstants.dropdownRightServoDeviceName);
    }

    @Override
    public void loop() {

        left.setDirection(LEFT_DIRECTION);
        right.setDirection(RIGHT_DIRECTION);
        left.setPosition(SAME ? POSITION : LEFT_POSITION);
        right.setPosition(SAME ? POSITION : RIGHT_POSITION);

        telemetry.addData("Left", "%s %.3f (port %d)", LEFT_DIRECTION, left.getPosition(), left.getPortNumber());
        telemetry.addData("Right", "%s %.3f (port %d)", RIGHT_DIRECTION, right.getPosition(), right.getPortNumber());
        telemetry.update();
    }
}
