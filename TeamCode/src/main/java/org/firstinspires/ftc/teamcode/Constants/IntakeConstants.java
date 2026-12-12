package org.firstinspires.ftc.teamcode.Constants;

import com.qualcomm.robotcore.hardware.DcMotorSimple;
import com.qualcomm.robotcore.hardware.Servo;

public class IntakeConstants {

    public static DcMotorSimple.Direction LEFT_INTAKE_MOTOR_DIRECTION = DcMotorSimple.Direction.REVERSE;
    public static DcMotorSimple.Direction RIGHT_INTAKE_MOTOR_DIRECTION = DcMotorSimple.Direction.FORWARD;

    public static double INTAKE_VELOCITY = 2300;
    //while shooting: slower spaces the balls so the flywheel recovers between them (Flywheel Autotuner feed stage sets it)
    //2300 sent balls 0.12-0.15 s apart: ball 1 on speed, balls 2-3 50-106 ticks/s slow (first high, last low). 1294 gave ~0.2 s; the
    //wheel needs ~0.3 s to win back a ball's ~75 ticks/s, so ~860 (2026-12-11). The Flywheel Autotuner's FEED refines it
    //Pranav 2028-06-11: feed as fast as it intakes; at 860 the last ball of a burst didn't make it
    public static double SHOOT_INTAKE_VELOCITY = 2300;
    public static double REVERSE_INTAKE_VELOCITY = -1000;

    //pushed this hard this long with no counts = dead encoder (unplugged): feedforward only, else the speed loop runs full power
    public static double INTAKE_DEAD_ENCODER_POWER = 0.4, INTAKE_DEAD_ENCODER_SECONDS = 0.5;

    public static double[] INTAKE_PDF_COEFFICIENTS = {0.001, 0.00002, 0.00044};

    public static Servo.Direction DROPDOWN_LEFT_DIRECTION = Servo.Direction.REVERSE;
    public static Servo.Direction DROPDOWN_RIGHT_DIRECTION = Servo.Direction.REVERSE;
    public static double DROPDOWN_DOWN = 0.0, DROPDOWN_UP = 0.13;

    public static Servo.Direction FIARM_DIRECTION = Servo.Direction.FORWARD;
    public static double FIARM_DEPLOY = 0.222, FIARM_SHOOT = 0.6, FIARM_RETRACT = 0.8;

}
