package org.firstinspires.ftc.teamcode.Constants;

import com.qualcomm.robotcore.hardware.DcMotorSimple;
import com.qualcomm.robotcore.hardware.Servo;

public class IntakeConstants {

    public static DcMotorSimple.Direction LEFT_INTAKE_MOTOR_DIRECTION = DcMotorSimple.Direction.REVERSE;
    public static DcMotorSimple.Direction RIGHT_INTAKE_MOTOR_DIRECTION = DcMotorSimple.Direction.FORWARD;

    public static double INTAKE_VELOCITY = 2300;
    public static double REVERSE_INTAKE_VELOCITY = -1000;

    public static double[] INTAKE_PDF_COEFFICIENTS = {0.001, 0.00002, 0.00044};

    public static Servo.Direction DROPDOWN_LEFT_DIRECTION = Servo.Direction.REVERSE;
    public static Servo.Direction DROPDOWN_RIGHT_DIRECTION = Servo.Direction.REVERSE;
    public static double DROPDOWN_DOWN = 0.0, DROPDOWN_UP = 0.13;

    public static Servo.Direction FIARM_DIRECTION = Servo.Direction.FORWARD;
    public static double FIARM_DEPLOY = 0.222, FIARM_SHOOT = 0.6, FIARM_RETRACT = 0.8;

}
