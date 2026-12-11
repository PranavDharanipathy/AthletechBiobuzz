package org.firstinspires.ftc.teamcode.Autonomous.AutoSubsystems;

import com.pedropathing.ivy.Command;
import com.qualcomm.robotcore.hardware.HardwareMap;

import org.firstinspires.ftc.teamcode.Systems.Intake.Dropdown;

import dev.nextftc.robot.Mechanism;

public final class FIArm implements Mechanism {

    public final org.firstinspires.ftc.teamcode.Systems.Intake.FIArm arm;
    public final Dropdown dropdown;

    public FIArm(HardwareMap hardwareMap) {

        arm = new org.firstinspires.ftc.teamcode.Systems.Intake.FIArm(hardwareMap);
        dropdown = new Dropdown(hardwareMap);
        set(false);
    }

    public void set(boolean deployed) {

        arm.setState(deployed ? org.firstinspires.ftc.teamcode.Systems.Intake.FIArm.FIArmState.DEPLOY : org.firstinspires.ftc.teamcode.Systems.Intake.FIArm.FIArmState.RETRACT);
        dropdown.setState(Dropdown.stateFor(deployed));
    }

    public Command deploy() {
        return instant(() -> set(true));
    }

    public void clearShot() {
        if (!isDeployed()) arm.setState(org.firstinspires.ftc.teamcode.Systems.Intake.FIArm.FIArmState.SHOOT);
    }

    public Command retract() {
        return instant(() -> set(false));
    }

    public boolean isDeployed() {
        return arm.getState() == org.firstinspires.ftc.teamcode.Systems.Intake.FIArm.FIArmState.DEPLOY;
    }
}
