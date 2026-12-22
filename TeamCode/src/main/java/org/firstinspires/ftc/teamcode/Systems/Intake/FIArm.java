package org.firstinspires.ftc.teamcode.Systems.Intake;

import com.qualcomm.robotcore.hardware.HardwareMap;
import com.qualcomm.robotcore.hardware.Servo;

import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;
import org.firstinspires.ftc.teamcode.Constants.GeneralConstants;
import org.firstinspires.ftc.teamcode.Constants.IntakeConstants;
import org.firstinspires.ftc.teamcode.Utility.BetterGamepad;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredServo;
import org.firstinspires.ftc.teamcode.Utility.Subsystem;
import org.firstinspires.ftc.teamcode.Utility.HubRecovery;

public class FIArm extends Subsystem {

    private boolean isSubsystem;

    private Servo servo;

    private FIArm parent;

    private BetterGamepad controller1;

    public FIArm(Servo servo) {

        isSubsystem = false;
        servo.setDirection(IntakeConstants.FIARM_DIRECTION);
        this.servo = servo;
    }

    public FIArm(HardwareMap hardwareMap) {
        this(new MonitoredServo(hardwareMap, DeviceConstants.fiArmServoDeviceName, false));
    }

    public FIArm() {}

    public FIArm asSubsystem() {

        isSubsystem = true;
        return this;
    }

    public enum FIArmState {
        DEPLOY, SHOOT, RETRACT
    }

    public static double position(FIArmState state) {

        if (state == FIArmState.DEPLOY) return IntakeConstants.FIARM_DEPLOY;
        return state == FIArmState.SHOOT ? IntakeConstants.FIARM_SHOOT : IntakeConstants.FIARM_RETRACT;
    }

    private FIArmState state;
    private int resets = HubRecovery.count;

    public void setState(FIArmState state) {

        if (this.state == state && resets == HubRecovery.count) return;

        resets = HubRecovery.count;
        this.state = state;

        if (isSubsystem) {

            parent.setState(state);
        }
        else {
            servo.setPosition(position(state));
        }
    }

    public FIArmState getState() {
        return state;
    }

    public void provideComponents(FIArm fiArm, BetterGamepad controller1) {

        this.parent = fiArm;

        this.controller1 = controller1;
    }

    public static FIArmState stateFor(BetterGamepad controller1) {

        if (controller1.left_bumper()) return FIArmState.DEPLOY;
        return controller1.right_trigger(GeneralConstants.TRIGGER_THRESHOLD) ? FIArmState.SHOOT : FIArmState.RETRACT;
    }

    @Override
    public void update() {
        setState(stateFor(controller1));
    }
}
