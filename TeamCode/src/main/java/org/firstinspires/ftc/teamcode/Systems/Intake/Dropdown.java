package org.firstinspires.ftc.teamcode.Systems.Intake;

import com.qualcomm.robotcore.hardware.HardwareMap;
import com.qualcomm.robotcore.hardware.Servo;

import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;
import org.firstinspires.ftc.teamcode.Constants.IntakeConstants;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredServo;
import org.firstinspires.ftc.teamcode.Utility.HubRecovery;

public class Dropdown {

    public enum DropdownState {
        DOWN, UP
    }

    private final Servo[] servos;
    private DropdownState state;
    private int resets = HubRecovery.count;

    public Dropdown(Servo left, Servo right) {

        left.setDirection(IntakeConstants.DROPDOWN_LEFT_DIRECTION);
        right.setDirection(IntakeConstants.DROPDOWN_RIGHT_DIRECTION);
        servos = new Servo[] {left, right};
    }

    public Dropdown(HardwareMap hardwareMap) {
        this(new MonitoredServo(hardwareMap, DeviceConstants.dropdownLeftServoDeviceName, false), new MonitoredServo(hardwareMap, DeviceConstants.dropdownRightServoDeviceName, false));
    }

    //Pranav 2026-12-11: always down, up only while the FIArm is down taking from a FLOWER (so the robot drives deep into it)
    public static DropdownState stateFor(boolean fiArmDeployed) {
        return fiArmDeployed ? DropdownState.UP : DropdownState.DOWN;
    }

    public static double position(DropdownState state) {
        return state == DropdownState.DOWN ? IntakeConstants.DROPDOWN_DOWN : IntakeConstants.DROPDOWN_UP;
    }

    public void setState(DropdownState state) {

        if (this.state == state && resets == HubRecovery.count) return;
        resets = HubRecovery.count;
        this.state = state;
        for (int k = 0; k < servos.length; k++) servos[k].setPosition(position(state));
    }

    public DropdownState getState() {
        return state;
    }
}
