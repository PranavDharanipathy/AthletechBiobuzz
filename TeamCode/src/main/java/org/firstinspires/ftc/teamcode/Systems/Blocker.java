package org.firstinspires.ftc.teamcode.Systems;

import com.qualcomm.robotcore.hardware.Servo;

import org.firstinspires.ftc.teamcode.Constants.BlockerConstants;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Constants.GeneralConstants;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FeedGate;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.Flywheel;
import org.firstinspires.ftc.teamcode.Constants.TurretConstants;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.ShotGate;
import org.firstinspires.ftc.teamcode.Systems.Turret.TurretBase;
import org.firstinspires.ftc.teamcode.Utility.BetterGamepad;
import org.firstinspires.ftc.teamcode.Utility.Clock;
import org.firstinspires.ftc.teamcode.Utility.Subsystem;
import org.firstinspires.ftc.teamcode.Utility.HubRecovery;

public class Blocker extends Subsystem {

    private boolean isSubsystem;

    private Object blocker;

    private BetterGamepad controller1;

    public Blocker(Servo blocker) {

        isSubsystem = false;

        blocker.setDirection(BlockerConstants.BLOCKER_SERVO_DIRECTION);
        this.blocker = blocker;
    }
    public Blocker() {}

    public Blocker asSubsystem() {

        isSubsystem = true;
        return this;
    }

    public enum BlockerState {
        CLEAR, BLOCK;

        public double getPosition() {
            return this == BLOCK ? BlockerConstants.BLOCKER_BLOCK_POSITION : BlockerConstants.BLOCKER_CLEAR_POSITION;
        }
    }

    private BlockerState state;
    private int resets = HubRecovery.count;

    public void setState(BlockerState state) {

        if (this.state == state && resets == HubRecovery.count) return;

        resets = HubRecovery.count;
        this.state = state;

        if (isSubsystem) {

            ((Blocker) blocker).setState(state);
        }
        else {
            ((Servo) blocker).setPosition(this.state.getPosition());
        }
    }

    public BlockerState getState() {
        return state;
    }

    public void provideComponents(Blocker blocker, BetterGamepad controller1) {

        this.blocker = blocker;

        this.controller1 = controller1;
    }

    private Flywheel flywheel;
    private ShotGate shotGate;
    public final FeedGate feedGate = new FeedGate();
    public boolean feedGateOn = FlywheelConstants.FEED_GATE;
    private FeedGate.Predictor predictor;

    public void provideComponents(Blocker blocker, BetterGamepad controller1, Flywheel flywheel) {

        provideComponents(blocker, controller1);

        this.flywheel = flywheel;
        predictor = flywheel::predictVelocity;

        shotGate = new ShotGate(
                FlywheelConstants.SHOT_GATE_ENTER_BAND_BELOW, FlywheelConstants.SHOT_GATE_ENTER_BAND_ABOVE,
                FlywheelConstants.SHOT_GATE_HOLD_BAND_BELOW, FlywheelConstants.SHOT_GATE_HOLD_BAND_ABOVE,
                FlywheelConstants.SHOT_GATE_DWELL,
                FlywheelConstants.SHOT_GATE_MIN_OPEN,
                FlywheelConstants.SHOT_GATE_PULSE
        );
    }

    private TurretBase turret;

    public void provideComponents(Blocker blocker, BetterGamepad controller1, Flywheel flywheel, TurretBase turret) {

        provideComponents(blocker, controller1, flywheel);
        this.turret = turret;
    }

    public boolean isAimReady() {
        return turret == null || !TurretConstants.TURRET_AIM_GATE_ENABLED || turret.isOnTarget();
    }

    private double pressedSince = Double.NaN;

    //a burst starts only once the turret is on target (or after TURRET_AIM_GATE_MAX_WAIT_SECONDS); open, it stays open while held.
    //2028-06-11 TeleOps: 16 of 29 shots fed with the turret not on target, 9 over 2 deg off
    private boolean aimGate(boolean pressed, double now) {

        if (!pressed) {
            pressedSince = Double.NaN;
            return false;
        }
        if (pressedSince != pressedSince) pressedSince = now;
        if (state == BlockerState.CLEAR || isAimReady()) return true;
        double waited = now - pressedSince;
        if (turret.isEncoderFrozen() || waited >= TurretConstants.TURRET_AIM_GATE_GIVE_UP_SECONDS) return true;
        //2-6 deg off fed at 0.4 s in most LM3 presses, some 15-70 deg off: past MAX_ERROR it can't go in, keep waiting
        return waited >= TurretConstants.TURRET_AIM_GATE_MAX_WAIT_SECONDS && !turret.aimBlocked && Math.abs(turret.getAimErrorDegrees()) <= TurretConstants.TURRET_AIM_GATE_MAX_ERROR_DEGREES;
    }

    public boolean isFlywheelReady() {

        if (shotGate == null || !FlywheelConstants.SHOT_GATE_ENABLED) return true;

        return shotGate.isReady();
    }

    @Override
    public void update() {

        if (shotGate != null) {
            shotGate.update(System.nanoTime() * 1e-9, flywheel.getTargetVelocity(), flywheel.getBallSpeed(), state == BlockerState.CLEAR);
            flywheel.setFeeding(state == BlockerState.CLEAR);
        }

        boolean pressed = controller1.right_trigger(GeneralConstants.TRIGGER_THRESHOLD);
        boolean shoot = aimGate(pressed, Clock.seconds());
        //no speed reading: the prediction is meaningless and would hold every ball
        if (feedGateOn && flywheel != null && !flywheel.isEncoderDead()) {
            feedGate.maxHold = FlywheelConstants.FEED_GATE_MAX_HOLD_SECONDS;
            feedGate.commit = FlywheelConstants.FEED_GATE_COMMIT;
            feedGate.early = FlywheelConstants.FEED_GATE_EARLY;
            shoot = feedGate.update(Clock.seconds(), shoot, flywheel.getTargetVelocity(), predictor, flywheel.expectedContact, flywheel.firstContactSeconds, flywheel.ballIntervalSeconds, flywheel.windowBelow, flywheel.windowAbove);
        }
        if (shoot) {
            setState(BlockerState.CLEAR);
        }
        else {
            setState(BlockerState.BLOCK);
        }
    }
}