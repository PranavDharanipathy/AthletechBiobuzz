package org.firstinspires.ftc.teamcode.Constants;

import com.qualcomm.robotcore.hardware.Servo;

public class BlockerConstants {

    //BLOCK = the stopper linkage's dead point (balls can't push it open); CLEAR turns the servo this far from it. The other way the
    //linkage locks after 32 deg and the servo stalls
    public static double BLOCKER_BLOCK_POSITION = 1;
    public static double BLOCKER_CLEAR_SERVO_DEGREES = 90, BLOCKER_SERVO_RANGE_DEGREES = 300;

    public static Servo.Direction BLOCKER_SERVO_DIRECTION = Servo.Direction.REVERSE;

}
