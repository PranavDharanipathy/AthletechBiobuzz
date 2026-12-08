package org.firstinspires.ftc.teamcode.Systems.Flywheel

import com.qualcomm.robotcore.hardware.DcMotor
import com.qualcomm.robotcore.hardware.DcMotorEx
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants

class FlywheelActuator(motor: DcMotorEx?, motor2: DcMotorEx?) {

    val encoderMotor: DcMotorEx
    private val motor2: DcMotorEx
    private var power = 0.0

    init {
        require(motor != null && motor2 != null) { "the flywheel needs both motors (shooter and shooter2)" }
        require(motor !== motor2) { "shooter and shooter2 must be two different motors" }
        encoderMotor = motor
        this.motor2 = motor2
        encoderMotor.direction = FlywheelConstants.FLYWHEEL_MOTOR_DIRECTION
        this.motor2.direction = FlywheelConstants.FLYWHEEL_MOTOR_2_DIRECTION
        encoderMotor.mode = DcMotor.RunMode.RUN_WITHOUT_ENCODER
        this.motor2.mode = DcMotor.RunMode.RUN_WITHOUT_ENCODER
    }

    fun setPower(power: Double) {
        this.power = power
        encoderMotor.power = power
        motor2.power = power
    }

    fun getPower(): Double = power
}
