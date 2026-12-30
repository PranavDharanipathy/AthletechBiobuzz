package org.firstinspires.ftc.teamcode.Systems.Intake;

import static org.firstinspires.ftc.teamcode.Constants.GeneralConstants.TRIGGER_THRESHOLD;

import org.firstinspires.ftc.teamcode.Constants.IntakeConstants;
import org.firstinspires.ftc.teamcode.Utility.BetterGamepad;
import org.firstinspires.ftc.teamcode.Utility.Subsystem;

public class Intake extends Subsystem {

    private boolean isSubsystem;

    private FIArm fiArm;

    private Dropdown dropdown;

    private Object intake;

    public Object getIntake() {
        return intake;
    }

    private BetterGamepad controller1;

    public Intake(IntakeMotor intake) {
        this(intake, null, null);
    }

    public Intake(IntakeMotor intake, FIArm fiArm, Dropdown dropdown) {

        isSubsystem = false;

        this.fiArm = fiArm;
        this.dropdown = dropdown;

        this.intake = intake;
    }
    public Intake() {}

    public Intake asSubsystem() {

        isSubsystem = true;
        return this;
    }

    public enum IntakeState {
        INTAKE(IntakeConstants.INTAKE_VELOCITY),
        SHOOT(Double.NaN),
        REVERSE_INTAKE(IntakeConstants.REVERSE_INTAKE_VELOCITY),
        IDLE(0);

        private double velocity;

        IntakeState(double velocity) {
            this.velocity = velocity;
        }

        public double getVelocity() {
            return this == SHOOT ? IntakeConstants.SHOOT_INTAKE_VELOCITY : velocity;
        }
    }

    private IntakeState state;

    //the shot tuner: right trigger alone shoots, no left trigger needed
    public boolean shootOnRightTrigger = false;

    public void setState(IntakeState state) {

        if (this.state == state) return;

        this.state = state;

        if (isSubsystem) {

            ((Intake) intake).setState(state);
        }
        else {
            ((IntakeMotor) intake).setVelocity(this.state.getVelocity());
        }
    }

    public IntakeState getState() {
        return state;
    }

    public FIArm getFIArm() {
        return fiArm;
    }

    public Dropdown getDropdown() {
        return dropdown;
    }

    public void provideComponents(Intake intake, BetterGamepad controller1) {

        this.intake = intake;

        this.controller1 = controller1;
    }

    @Override
    public void update() {

        if (controller1.left_trigger(TRIGGER_THRESHOLD)) {
            setState(controller1.right_trigger(TRIGGER_THRESHOLD) ? IntakeState.SHOOT : IntakeState.INTAKE);
        }
        else if (shootOnRightTrigger && controller1.right_trigger(TRIGGER_THRESHOLD)) {
            setState(IntakeState.SHOOT);
        }
        else if (controller1.right_bumper()) {
            setState(IntakeState.REVERSE_INTAKE);
        }
        else {
            setState(IntakeState.IDLE);
        }

        FIArm.FIArmState armState = FIArm.stateFor(controller1);
        Dropdown drop = ((Intake) intake).getDropdown();
        if (drop != null) drop.setState(Dropdown.stateFor(armState == FIArm.FIArmState.DEPLOY));

        FIArm arm = ((Intake) intake).getFIArm();
        if (arm != null) arm.setState(armState);

        ((IntakeMotor) ((Intake) intake).getIntake()).update();
    }
}