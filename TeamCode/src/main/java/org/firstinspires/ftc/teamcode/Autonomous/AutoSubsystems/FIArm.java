package org.firstinspires.ftc.teamcode.Autonomous.AutoSubsystems;

import com.pedropathing.ivy.Command;
import com.qualcomm.robotcore.hardware.HardwareMap;

import org.firstinspires.ftc.teamcode.Systems.Intake.Dropdown;

import dev.nextftc.robot.Mechanism;

public final class FIArm implements Mechanism {

    public final org.firstinspires.ftc.teamcode.Systems.Intake.FIArm arm;
    public final Dropdown dropdown;

    public FIArm(HardwareMap hardwareMap) {
        this(hardwareMap, false);
    }

    //stowed: the first command at INIT is already up, so the dropdown never starts down
    public FIArm(HardwareMap hardwareMap, boolean stowed) {

        arm = new org.firstinspires.ftc.teamcode.Systems.Intake.FIArm(hardwareMap);
        dropdown = new Dropdown(hardwareMap);
        if (stowed) startStowed();
        else set(false);
    }

    public void set(boolean deployed) {

        arm.setState(deployed ? org.firstinspires.ftc.teamcode.Systems.Intake.FIArm.FIArmState.DEPLOY : org.firstinspires.ftc.teamcode.Systems.Intake.FIArm.FIArmState.RETRACT);
        dropdown.setState(Dropdown.stateFor(deployed));
    }

    //2 Tips: FIArm and dropdown both up at INIT so the robot starts inside 18 in; retract() puts the dropdown down once clear of the wall
    public void startStowed() {

        arm.setState(org.firstinspires.ftc.teamcode.Systems.Intake.FIArm.FIArmState.RETRACT);
        dropdown.setState(Dropdown.DropdownState.UP);
    }

    public Command deploy() {
        return instant(() -> set(true));
    }

    //autos shoot with the FIArm up: at the shot position (0.6) its four-bar puts the bar 10.4-11.4 in ahead at ~10 in high (CAD 12-11),
    //into the wall at the preload start and the FLOWER at the GARDEN shot, and the linkage drags the turret (evolution T23)

    //after a FLOWER (Pranav 12-12): dropdown down to intake what the FIArm brought out, FIArm stays down
    public Command dropdownDown() {
        return instant(() -> dropdown.setState(Dropdown.DropdownState.DOWN));
    }

    public Command retract() {
        return instant(() -> set(false));
    }

    public boolean isDeployed() {
        return arm.getState() == org.firstinspires.ftc.teamcode.Systems.Intake.FIArm.FIArmState.DEPLOY;
    }
}
