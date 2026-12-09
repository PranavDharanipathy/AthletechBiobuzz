package org.firstinspires.ftc.teamcode.Constants;

import com.qualcomm.robotcore.hardware.DcMotorSimple;

public class IntakeConstants {

    public static DcMotorSimple.Direction LEFT_INTAKE_MOTOR_DIRECTION = DcMotorSimple.Direction.REVERSE;
    public static DcMotorSimple.Direction RIGHT_INTAKE_MOTOR_DIRECTION = DcMotorSimple.Direction.FORWARD;

    public static double INTAKE_VELOCITY = 2300;
    public static double REVERSE_INTAKE_VELOCITY = -1000;

    public static double[] INTAKE_PDF_COEFFICIENTS = {0.001, 0.00002, 0.00044};

    public static double[] DROPDOWN_DOWN = {0.5, 0.5};
    public static double DROPDOWN_RAISE_SERVO_DEGREES = 55, DROPDOWN_SERVO_RANGE_DEGREES = 355;

    public static double FIARM_DEPLOY = 0.5;
    public static double FIARM_RAISE_SERVO_DEGREES = 150, FIARM_SERVO_RANGE_DEGREES = 300;

}
