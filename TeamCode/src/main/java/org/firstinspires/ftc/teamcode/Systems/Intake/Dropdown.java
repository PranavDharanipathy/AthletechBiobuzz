package org.firstinspires.ftc.teamcode.Systems.Intake;

import com.qualcomm.robotcore.hardware.HardwareMap;
import com.qualcomm.robotcore.hardware.Servo;

import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;
import org.firstinspires.ftc.teamcode.Constants.IntakeConstants;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredServo;

public class Dropdown {

    public static final int LEFT = 0, RIGHT = 1;

    public enum DropdownState {
        DOWN, UP
    }

    private final Servo[] servos;
    private DropdownState state;

    public Dropdown(Servo left, Servo right) {
        servos = new Servo[] {left, right};
    }

    public Dropdown(HardwareMap hardwareMap) {
        this(new MonitoredServo(hardwareMap, DeviceConstants.dropdownLeftServoDeviceName, false), new MonitoredServo(hardwareMap, DeviceConstants.dropdownRightServoDeviceName, false));
    }

    public static double position(DropdownState state, int servo) {

        double down = IntakeConstants.DROPDOWN_DOWN[servo];
        if (state == DropdownState.DOWN) return down;
        return Math.max(0, Math.min(1, down + IntakeConstants.DROPDOWN_RAISE_SERVO_DEGREES / IntakeConstants.DROPDOWN_SERVO_RANGE_DEGREES));
    }

    public void setState(DropdownState state) {

        if (this.state == state) return;
        this.state = state;
        for (int k = 0; k < servos.length; k++) servos[k].setPosition(position(state, k));
    }

    public DropdownState getState() {
        return state;
    }
}
