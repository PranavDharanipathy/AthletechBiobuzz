package org.firstinspires.ftc.teamcode.Systems.Turret;

import com.qualcomm.hardware.lynx.LynxModule;
import com.qualcomm.robotcore.hardware.AnalogInput;
import com.qualcomm.robotcore.hardware.CRServo;
import com.qualcomm.robotcore.hardware.DcMotorEx;
import com.qualcomm.robotcore.hardware.HardwareMap;
import com.qualcomm.robotcore.hardware.VoltageSensor;
import com.qualcomm.robotcore.util.ElapsedTime;

import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;
import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Constants.TunedConstants;
import org.firstinspires.ftc.teamcode.Constants.TurretConstants;
import org.firstinspires.ftc.teamcode.Utility.Clock;
import org.firstinspires.ftc.teamcode.Utility.Encoder;
import org.firstinspires.ftc.teamcode.Utility.HubVoltage;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredCRServo;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredDcMotorEx;
import org.firstinspires.ftc.teamcode.Utility.MathUtil;
import org.firstinspires.ftc.teamcode.Utility.Recording.Recorder;
import org.firstinspires.ftc.teamcode.Utility.VoltageCompensator;
import org.firstinspires.ftc.teamcode.Utility.HubReads;
import org.firstinspires.ftc.teamcode.Utility.HubRecovery;

public class TurretBase {

    private final CRServo leftTurretBase;
    private final CRServo rightTurretBase;

    private final Encoder encoder;

    private final TurretController controller = new TurretController();

    public double p, i, d, f, v;

    private double targetVelocity = 0;

    public void setTargetVelocity(double targetVelocity) {
        this.targetVelocity = MathUtil.isFinite(targetVelocity) ? targetVelocity : 0;
    }

    public double getTargetVelocity() {
        return targetVelocity;
    }

    private double power = 0, leftPower = 0, rightPower = 0;

    private final VoltageSensor batteryVoltageSensor;

    private final VoltageCompensator voltageCompensator = new VoltageCompensator(TurretConstants.TURRET_VOLTAGE_SAMPLE_PERIOD, TurretConstants.TURRET_VOLTAGE_FILTER_TAU, TurretConstants.TURRET_NOMINAL_VOLTS);

    private boolean voltageCompensationEnabled = TurretConstants.TURRET_VOLTAGE_COMPENSATION;

    public void setVoltageCompensation(boolean enabled) {
        voltageCompensationEnabled = enabled;
    }

    public boolean isVoltageCompensationEnabled() {
        return voltageCompensationEnabled;
    }

    public VoltageSensor getVoltageSensor() {
        return batteryVoltageSensor;
    }

    public double getCompensationVolts() {
        return voltageCompensationEnabled ? voltageCompensator.volts() : TurretConstants.TURRET_NOMINAL_VOLTS;
    }

    public TurretBase(HardwareMap hardwareMap) {

        this(hardwareMap, leftServo(hardwareMap));
        homeFromAbsolute(hardwareMap);
    }

    //home from the encoder's analog output (if it's wired and calibrated) instead of "it points forward at INIT" by eye, which moved
    //5-10 deg run to run (2028-06-10/11: the same cable-chain stop at -177..-187 deg)
    private void homeFromAbsolute(HardwareMap hardwareMap) {

        double front = TunedConstants.TURRET_ABSOLUTE_FRONT_VOLTS, sign = TunedConstants.TURRET_ABSOLUTE_SIGN;
        AnalogInput analog = hardwareMap.tryGet(AnalogInput.class, TurretConstants.TURRET_ABSOLUTE_DEVICE_NAME);
        if (analog == null) {
            startedFrom = "home = where it pointed at INIT (no " + TurretConstants.TURRET_ABSOLUTE_DEVICE_NAME + " analog input)";
            return;
        }
        if (front != front || sign == 0) { //exact ok: NaN test / unset
            startedFrom = "home = where it pointed at INIT (absolute encoder wired, not calibrated: run the Turret Autotuner CALIBRATE)";
            return;
        }
        double sum = 0;
        int n = Math.max(1, TurretConstants.TURRET_ABSOLUTE_SAMPLES);
        for (int k = 0; k < n; k++) sum += analog.getVoltage();
        double deg = TurretAbsolute.turretDegrees(sum / n, analog.getMaxVoltage(), front, sign);
        long ticks = Math.round(ShooterConstants.TURRET_AIM_DIRECTION * deg * ShooterConstants.TURRET_TICKS_PER_DEGREE);
        encoder.setOffset(encoder.getOffset() + (int) ticks);
        double now = encoder.getCurrentPosition();
        lastCurrentPosition = currentPosition = lastTargetPosition = targetPosition = now;
        absoluteHomeDegrees = deg;
        startedFrom = String.format(java.util.Locale.US, "home from the absolute encoder: it pointed %+.1f deg from forward at INIT", deg);
    }

    //quadrature only (Turret Autotuner option): home = where it points now, whatever the absolute encoder said at INIT
    public void homeHereQuadratureOnly() {

        encoder.zero();
        double now = encoder.getCurrentPosition();
        lastCurrentPosition = currentPosition = lastTargetPosition = targetPosition = now;
        safety.rebase();
        controller.reset();
        absoluteHomeDegrees = Double.NaN;
        startedFrom = "home = where it pointed at INIT (quadrature only, absolute encoder not used)";
    }

    private double absoluteHomeDegrees = Double.NaN;
    private int lastRaw = Integer.MIN_VALUE, hubResets, rawBeforeReset = Integer.MIN_VALUE, offsetBeforeReset;
    private double resetAt;
    //the aim is past an end of the travel or swinging round: clamped, so its error says nothing (Shooter sets it)
    public boolean aimBlocked;

    public int getHubResets() {
        return hubResets;
    }

    public double getAbsoluteHomeDegrees() {
        return absoluteHomeDegrees;
    }

    private TurretBase(HardwareMap hardwareMap, CRServo left) {
        this(left, new MonitoredCRServo(hardwareMap, DeviceConstants.rightTurretCRServoDeviceName, false), new Encoder(new MonitoredDcMotorEx(hardwareMap.get(DcMotorEx.class, DeviceConstants.turretEncoderDeviceName), "turret_encoder", false)), HubVoltage.forDevice(hardwareMap, left));
    }

    private static CRServo leftServo(HardwareMap hardwareMap) {

        for (LynxModule hub : hardwareMap.getAll(LynxModule.class)) HubReads.clear(hub); //MANUAL bulk cache still has the old reading
        return new MonitoredCRServo(hardwareMap, DeviceConstants.leftTurretCRServoDeviceName, false);
    }

    public TurretBase(CRServo left, CRServo right, Encoder angleEncoder, VoltageSensor voltageSensor) {

        leftTurretBase = java.util.Objects.requireNonNull(left, "left servo");
        rightTurretBase = java.util.Objects.requireNonNull(right, "right servo");

        leftTurretBase.setDirection(TurretConstants.TURRET_BASE_DIRECTIONS[0]);
        rightTurretBase.setDirection(TurretConstants.TURRET_BASE_DIRECTIONS[1]);

        encoder = java.util.Objects.requireNonNull(angleEncoder, "encoder");
        encoder.setDirection(TurretConstants.TURRET_ENCODER_DIRECTION);
        encoder.setVelocityFilterParameters(
                TunedConstants.TURRET_FILTER_MIN_BANDWIDTH, TunedConstants.TURRET_FILTER_MAX_BANDWIDTH,
                TunedConstants.TURRET_FILTER_SCORE_MEMORY, TunedConstants.TURRET_FILTER_STALE_TIME
        );

        batteryVoltageSensor = java.util.Objects.requireNonNull(voltageSensor, "voltage sensor");

        encoder.zero(); //relative: home is where it points at INIT, so start it at home (straight forward)
        double now = encoder.getCurrentPosition();
        lastCurrentPosition = this.currentPosition = lastTargetPosition = targetPosition = Math.round(now);
        applyConstants();
    }

    public int getEncoderRaw() {
        return encoder.getRawPosition();
    }

    public int getEncoderOffset() {
        return encoder.getOffset();
    }

    //TeleOp after an auto: keep the auto's encoder offset, so the angle is right wherever the turret ended (quadrature is relative).
    //Refused if the angle that gives is past the travel (a hub power cycle zeroed the count): then home = here, as without an auto
    public String continueFrom(org.firstinspires.ftc.teamcode.Utility.HandoffState h) {

        double margin = (TurretConstants.TURRET_HARD_LIMIT_MARGIN_DEGREES + 10) * ShooterConstants.TURRET_TICKS_PER_DEGREE;
        double ticks = h.turretTicksNow(encoder.getRawPosition(), TurretConstants.TURRET_ENCODER_DIRECTION.getMultiplier(), controller.travelMin - margin, controller.travelMax + margin);
        if (ticks != ticks) {
            startedFrom = String.format(java.util.Locale.US, "home here (the auto's turret count gives an impossible angle: hub power cycled?)");
            return startedFrom;
        }
        encoder.setOffset(h.turretOffset);
        double now = encoder.getCurrentPosition();
        lastCurrentPosition = currentPosition = lastTargetPosition = targetPosition = now;
        safety.rebase();
        controller.reset();
        startedFrom = String.format(java.util.Locale.US, "from %s: %.1f deg (auto ended at %.1f)", h.auto, ShooterConstants.TURRET_AIM_DIRECTION * now / ShooterConstants.TURRET_TICKS_PER_DEGREE, ShooterConstants.TURRET_AIM_DIRECTION * h.turretTicks / ShooterConstants.TURRET_TICKS_PER_DEGREE);
        return startedFrom;
    }

    private String startedFrom = "home = where it pointed at INIT";

    public String getStartedFrom() {
        return startedFrom;
    }

    public String encoderStatus() {

        String s = String.format(java.util.Locale.US, "%.1f deg from home (straight forward), %d ticks; %s", ShooterConstants.TURRET_AIM_DIRECTION * currentPosition / ShooterConstants.TURRET_TICKS_PER_DEGREE, Math.round(currentPosition), startedFrom);
        if (!safety.counted) s += ", turn the turret by hand: this must change";
        return s;
    }

    public void applyConstants() {
        controller.applyConstants(ShooterConstants.TURRET_TICKS_PER_DEGREE);
    }

    public java.util.function.Consumer<TurretController> overrides;
    public boolean rateLeadOff;

    public TurretController getController() {
        return controller;
    }

    private double lastTargetPosition;
    private double targetPosition;

    private double currentPosition;
    private double lastCurrentPosition;

    public void setPosition(double position) {

        if (targetPosition != position) { //exact ok: a command compared to a command

            lastTargetPosition = targetPosition;
            targetPosition = position;

            initialError = null;
        }
    }

    public double getLastTargetPosition() {
        return lastTargetPosition;
    }

    public double getTargetPosition() {
        return targetPosition;
    }

    public double getLastCurrentPosition() {
        return lastCurrentPosition;
    }

    public double getCurrentPosition() {
        return encoder.getCurrentPosition();
    }

    public double getPosition() {
        return currentPosition;
    }

    private double error;
    private Double initialError = null;
    private double prevTime, currTime, dt;

    private final ElapsedTime timer = new ElapsedTime();

    public void update() {

        readSensors();
        applyConstants();
        //the stick lead already leads the rate: the controller's own rate lead on top over-leads (TurretStickLeadReplay)
        if (rateLeadOff) controller.feedLead = 0;
        if (overrides != null) overrides.accept(controller);

        double volts = controller.update(getLoopDt(), targetPosition, targetVelocity, currentPosition);
        p = controller.p / controller.gain;
        i = controller.i / controller.gain;
        d = controller.d / controller.gain;
        f = controller.f + controller.s;
        v = controller.v - (controller.p + controller.i + controller.d) / controller.gain;

        int auto = safety.autoRearms;
        boolean slow = safety.speed.slowTurret, backwards = safety.speed.backwards, kicking = safety.kicking;
        safety.learnedFriction = controller.frictionTrim;
        volts = safety.apply(MathUtil.millisecondsToSeconds(currTime), volts, currentPosition, controller.pulsesWithoutCounts);
        if (safety.justWoke) controller.reset();
        if (safety.speed.slowTurret && !slow) Recorder.note("turret", "turns slowly, share of its speed", safety.speed.share);
        if (safety.speed.backwards && !backwards) Recorder.note("turret", "cut off: the encoder counts backwards", currentPosition / ShooterConstants.TURRET_TICKS_PER_DEGREE);
        if (kicking && !safety.kicking) {
            controller.reset();
            Recorder.note("turret", safety.frozen ? "tested: no count, still off" : "tested: it counts, on again", currentPosition / ShooterConstants.TURRET_TICKS_PER_DEGREE);
        }
        if (safety.autoRearms != auto) {
            controller.reset();
            Recorder.note("turret", "re-armed itself (encoder counted while cut: a jam)", safety.autoRearms);
        }

        setVolts(volts, volts);
    }

    private final TurretSafety safety = new TurretSafety();

    public boolean hasEncoderCounted() {
        return safety.counted;
    }

    public double getVolts() {
        return safety.getLastVolts();
    }

    public boolean isEncoderFrozen() {
        return safety.frozen || safety.kicking || safety.speed.backwards;
    }

    //share of its speed on the last hard push, 1 = all of it
    public double getSpeedShare() {
        return safety.speed.share;
    }

    //"" = nothing wrong
    public String driverLine() {

        if (safety.speed.backwards) return "OFF until the OpMode is started again: its encoder counts BACKWARDS (wires swapped, or TURRET_ENCODER_SIGN). Y does nothing";
        if (safety.kicking) return "TESTING: one short push, on again if the encoder counts";
        if (safety.frozen && safety.kicked) return "STILL STOPPED: a test push and no count. If it MOVED, its encoder cable is off and Y can't help. If not, it's jammed: free it, Y tests the other way";
        if (safety.frozen) return "STOPPED: pushed but not moving (jammed, or encoder cable). Free it, then gamepad 1 Y: a short test push, on again if it counts";
        if (safety.speed.slowTurret) return "TURNS SLOWLY: one of its two servos may be out. Power off, check both plugs";
        return "";
    }

    public int getRearms() {
        return safety.rearms + safety.autoRearms;
    }

    //false = it won't, the encoder counts backwards
    public boolean rearm() {

        boolean ok = safety.rearm();
        controller.reset();
        if (!ok) Recorder.note("turret", "Y refused: the encoder counts backwards", getRearms());
        return ok;
    }

    public void readSensors() {

        prevTime = currTime;
        currTime = timer.milliseconds();
        dt = currTime - prevTime;

        double now = MathUtil.millisecondsToSeconds(currTime);
        if (voltageCompensationEnabled && voltageCompensator.shouldSample(now)) {
            voltageCompensator.addSample(batteryVoltageSensor.getVoltage(), now);
        }

        lastCurrentPosition = currentPosition;
        currentPosition = getCurrentPosition();
        readAt = Clock.seconds();
        int raw = encoder.getRawPosition();
        //a brownout resets the hub: after a loop stall its count reads ~0 (2028-06-11 01:07 / 01:12: +114 / +122 deg -> exactly 0 after
        //a 0.3-0.6 s freeze, the flywheel to 0 with it). The turret didn't move in that stall: keep its angle
        //the turret may be moving as it comes back, and a single 0 read (cable) is undone once the old count is back
        double tpd = ShooterConstants.TURRET_TICKS_PER_DEGREE;
        boolean zeroed = lastRaw != Integer.MIN_VALUE && Math.abs(raw) <= 2 && Math.abs(lastRaw) > 50;
        boolean jumpedToZero = lastRaw != Integer.MIN_VALUE && Math.abs(raw) <= 5 * tpd && Math.abs(raw - lastRaw) > (dt > TurretConstants.TURRET_HUB_RESET_GAP_MS ? 50 : 30) * tpd;
        if (rawBeforeReset != Integer.MIN_VALUE && currTime - resetAt < 500 && Math.abs(raw - rawBeforeReset) < 20 * tpd && Math.abs(raw - lastRaw) > 20 * tpd) { //exact ok: our own 'none', not a reading
            encoder.setOffset(offsetBeforeReset);
            currentPosition = getCurrentPosition();
            rawBeforeReset = Integer.MIN_VALUE;
            safety.rebase();
            Recorder.note("turret", "count came back: it was a bad read, not a reset", hubResets);
        }
        else if (zeroed && dt > TurretConstants.TURRET_HUB_RESET_GAP_MS || jumpedToZero) {
            rawBeforeReset = lastRaw;
            offsetBeforeReset = encoder.getOffset();
            resetAt = currTime;
            encoder.setOffset(encoder.getOffset() + (int) Math.round(lastCurrentPosition - currentPosition));
            currentPosition = lastCurrentPosition;
            hubResets++;
            safety.rebase();
            Recorder.note("turret", "hub reset (count zeroed after a stall): kept the angle", hubResets);
            if (dt > TurretConstants.TURRET_HUB_RESET_GAP_MS) HubRecovery.happened();
        }
        lastRaw = raw;

        rawVelocity = encoder.getInternalVelocity();
        velocity = encoder.updateFilteredVelocity(now, rawVelocity);

        error = targetPosition - currentPosition;

        double aimDt = MathUtil.millisecondsToSeconds(dt);
        smoothPosition = Double.isNaN(smoothPosition) || !(aimDt > 0) || aimDt > 0.25 ? currentPosition : smoothPosition + (currentPosition - smoothPosition) * Math.min(1, aimDt / TurretConstants.TURRET_AIM_GATE_SMOOTHING);
        double aimError = Math.abs(getAimErrorDegrees());
        if (aimReady) {
            if (aimError > TurretConstants.TURRET_AIM_GATE_HOLD_DEGREES) aimReady = false;
        }
        else if (aimError <= TurretConstants.TURRET_AIM_GATE_ENTER_DEGREES) {
            if (Double.isNaN(aimInsideSince)) aimInsideSince = now;
            if (now - aimInsideSince >= TurretConstants.TURRET_AIM_GATE_DWELL) aimReady = true;
        }
        else aimInsideSince = Double.NaN;
        if (initialError == null) initialError = error;
    }

    public void setVolts(double leftVolts, double rightVolts) {

        boolean on = TurretConstants.TURRET_ENABLED;
        leftPower = on ? toPower(leftVolts) : 0;
        rightPower = on ? toPower(rightVolts) : 0;
        power = 0.5 * (leftPower + rightPower);
        leftTurretBase.setPower(leftPower);
        rightTurretBase.setPower(rightPower);
        sentAt = Clock.seconds();
    }

    private double readAt = Double.NaN, sentAt = Double.NaN;

    //Clock.seconds() of the angle the controller used, and of the volts made from it: ~0.019 s apart
    public double getReadTime() {
        return readAt;
    }

    public double getSentTime() {
        return sentAt;
    }

    private double toPower(double volts) {

        if (voltageCompensationEnabled) return voltageCompensator.toPower(volts);
        return MathUtil.isFinite(volts) ? MathUtil.clamp(volts / TurretConstants.TURRET_NOMINAL_VOLTS, -1, 1) : 0;
    }

    private double smoothPosition = Double.NaN, aimInsideSince = Double.NaN;
    private boolean aimReady = false;

    public double getAimErrorDegrees() {
        return Double.isNaN(smoothPosition) ? Double.NaN : (targetPosition - smoothPosition) / ShooterConstants.TURRET_TICKS_PER_DEGREE;
    }

    public boolean isOnTarget() {
        return aimReady && !aimBlocked;
    }

    public double getErrorMagnitude() {
        return Math.abs(error);
    }

    public double getError() {
        return error;
    }

    public double getInitialError() {
        return initialError;
    }

    private double rawVelocity = 0, velocity = 0;

    public double getVelocity() {
        return velocity;
    }

    public double getRawVelocity() {
        return rawVelocity;
    }

    public double getFilterBandwidth() {
        return encoder.getFilterBandwidth();
    }

    public double getPower() {
        return power;
    }

    public double getLoopDt() {
        return MathUtil.millisecondsToSeconds(dt);
    }

    public double[] getServoPowers() {
        return new double[] {leftPower, rightPower};
    }

}
