package org.firstinspires.ftc.teamcode.Systems.Flywheel;

import com.qualcomm.robotcore.hardware.DcMotor;
import com.qualcomm.robotcore.hardware.DcMotorEx;
import com.qualcomm.robotcore.hardware.HardwareMap;
import com.qualcomm.robotcore.hardware.VoltageSensor;

import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Constants.TunedConstants;
import org.firstinspires.ftc.teamcode.Utility.Clock;
import org.firstinspires.ftc.teamcode.Utility.CountStamps;
import org.firstinspires.ftc.teamcode.Utility.DynamicTrapezoidalSum;
import org.firstinspires.ftc.teamcode.Utility.Encoder;
import org.firstinspires.ftc.teamcode.Utility.HubVoltage;
import org.firstinspires.ftc.teamcode.Utility.MathUtil;
import org.firstinspires.ftc.teamcode.Utility.VoltageCompensator;

public final class Flywheel {

    private final Encoder encoder;

    public Encoder getEncoder() {
        return encoder;
    }

    private final Encoder encoder2;
    private final FlywheelActuator actuator;
    private final FlywheelSpeedReader speedReader = new FlywheelSpeedReader();

    private VoltageSensor batteryVoltageSensor;

    private final VoltageCompensator voltageCompensator = new VoltageCompensator(FlywheelConstants.FLYWHEEL_VOLTAGE_SAMPLE_PERIOD, FlywheelConstants.FLYWHEEL_VOLTAGE_FILTER_TAU, FlywheelConstants.FLYWHEEL_NOMINAL_VOLTS);

    public Flywheel(DcMotorEx motor, DcMotorEx motor2) {

        actuator = new FlywheelActuator(motor, motor2);

        encoder = new Encoder(motor);
        encoder.setDirection(Encoder.Direction.FORWARD);
        encoder.setCountsPerUnit(FlywheelConstants.FLYWHEEL_MOTOR_TO_WHEEL);
        encoder2 = new Encoder(motor2);
        encoder2.setDirection(FlywheelActuator.secondEncoderSign() < 0 ? Encoder.Direction.REVERSE : Encoder.Direction.FORWARD);
        encoder2.setCountsPerUnit(FlywheelConstants.FLYWHEEL_MOTOR_TO_WHEEL);
        encoder.setVelocityFilterParameters(
                TunedConstants.FLYWHEEL_FILTER_MIN_BANDWIDTH, TunedConstants.FLYWHEEL_FILTER_MAX_BANDWIDTH,
                TunedConstants.FLYWHEEL_FILTER_SCORE_MEMORY, TunedConstants.FLYWHEEL_FILTER_STALE_TIME
        );

        firstStartCount = encoder.getRawPosition();
        secondStartCount = encoder2.getRawPosition();

        observer.model.set(FlywheelModel.fromConstants());
        observer.lag = FlywheelConstants.FLYWHEEL_OBSERVER_LAG;
        observer.gain = FlywheelConstants.FLYWHEEL_OBSERVER_GAIN;
        observer.loadGain = FlywheelConstants.FLYWHEEL_OBSERVER_LOAD_GAIN;
        observer.maxLoad = FlywheelConstants.FLYWHEEL_MAX_LOAD_VOLTS;
        observer.contactDrop = FlywheelConstants.FLYWHEEL_CONTACT_DROP;
        observer.contactSeconds = FlywheelConstants.FLYWHEEL_CONTACT_SECONDS;
        observer.ballDrop = FlywheelConstants.FLYWHEEL_BALL_DROP;
        observer.counts.step = 1 / FlywheelConstants.FLYWHEEL_MOTOR_TO_WHEEL;
    }

    //always runs (ball contacts and logs come from it); the controller uses it instead of the filtered speed when on
    public final FlywheelObserver observer = new FlywheelObserver();
    public final FlywheelEncoderCheck encoderCheck = new FlywheelEncoderCheck(FlywheelConstants.FLYWHEEL_DEAD_DROP, FlywheelConstants.FLYWHEEL_DEAD_STILL, FlywheelConstants.FLYWHEEL_DEAD_POWER, FlywheelConstants.FLYWHEEL_DEAD_SECONDS, FlywheelConstants.FLYWHEEL_DEAD_BACK, FlywheelConstants.FLYWHEEL_DEAD_BACK_SECONDS);
    public boolean useObserver = FlywheelConstants.FLYWHEEL_OBSERVER;
    //false: the observer reads the hub's speed instead, as before 2028-06-29
    public boolean useCounts = FlywheelConstants.FLYWHEEL_COUNT_OBSERVER;
    //this shot's window, ticks/s under / over the target that still go in (Shooter, from CellGeometry)
    public double windowBelow = FlywheelConstants.FEED_GATE_DEFAULT_BELOW, windowAbove = FlywheelConstants.FEED_GATE_DEFAULT_ABOVE;

    public void initVoltageSensor(HardwareMap hardwareMap) {

        batteryVoltageSensor = HubVoltage.forDevice(hardwareMap, actuator.getEncoderMotor());
        hub = HubVoltage.datedHub(hardwareMap, actuator.getEncoderMotor(), actuator.getSecondMotor());
    }

    //whose bulk read dates the counts, null when they're not on one hub
    private String hub;

    public VoltageSensor getVoltageSensor() {
        return batteryVoltageSensor;
    }

    public void setVoltageFilter(double samplePeriod, double filterTau) {
        voltageCompensator.setFilter(samplePeriod, filterTau);
    }

    public double getFilteredVolts() {
        return voltageCompensator.volts();
    }

    //live, the observer's own
    public FlywheelModel getModel() {
        return observer.model;
    }

    //after setVelocityPIDVSCoefficients, which puts its own kv and ks in
    public void setModel(FlywheelModel model) {

        if (!model.usable()) throw new IllegalArgumentException("unusable flywheel model: " + model.describe());
        observer.model.set(model);
    }

    private final int firstStartCount, secondStartCount;
    private double firstCount, secondCount, countTime;

    //wheel ticks since construction, unrounded, as of the last update
    public double getFirstCount() {
        return firstCount;
    }

    public double getSecondCount() {
        return secondCount;
    }

    public double getCountTime() {
        return countTime;
    }

    private boolean braking = false;

    public double kp;
    public double ki;
    public double kISmash;
    public double kd;
    public double kv;
    public double ks;

    private double targetVelocity;
    private double currentVelocity, velocityEstimate;

    private double lastCurrentVelocity = 0;

    public double p = 0, i = 0, d = 0;
    private DynamicTrapezoidalSum errorSum = new DynamicTrapezoidalSum();
    public double v = 0;

    public double load = 0;

    public double feedBoostVolts = FlywheelConstants.FLYWHEEL_FEED_BOOST_VOLTS, shotKickVolts = FlywheelConstants.FLYWHEEL_SHOT_KICK_VOLTS;
    public double shotKickTime = FlywheelConstants.FLYWHEEL_SHOT_KICK_TIME, shotDetectDrop = FlywheelConstants.FLYWHEEL_SHOT_DETECT_DROP;
    public double boost = 0;
    public int shotsSeen = 0;
    public double preKickVolts = FlywheelConstants.FLYWHEEL_PRE_KICK_VOLTS, preKickLead = FlywheelConstants.FLYWHEEL_PRE_KICK_LEAD, preKickHold = FlywheelConstants.FLYWHEEL_PRE_KICK_HOLD;
    //later than this the balls weren't at the blocker yet when it opened (both triggers pressed at once): not the feed's own delay
    private static final double FIRST_BALL_LATEST = 0.7;
    public double firstContactSeconds = FlywheelConstants.FLYWHEEL_FIRST_CONTACT_SECONDS, ballIntervalSeconds = FlywheelConstants.FLYWHEEL_BALL_INTERVAL_SECONDS;
    public double expectedContact = Double.NaN;
    private double feedStart = Double.NaN, lastContact = Double.NaN;
    private int burstContacts;
    private boolean wasFeedingTick;
    private boolean feeding = false;
    private double feedEnd = Double.NEGATIVE_INFINITY, shutAt = Double.NEGATIVE_INFINITY;
    private boolean cleanStart = true;
    private int observerContacts;
    public double lastContactTime = Double.NaN, lastContactSpeed = Double.NaN, lastContactError = Double.NaN, lastContactWheelSpeed = Double.NaN, lastContactAccel = Double.NaN;
    private static final double[] NO_HITS = new double[0];
    private double kickUntil = -1;
    //while feeding it aims this share of the shot's fast-side window over the target: balls come ~0.17 s apart (2028-05-15 logs),
    //faster than it can see a ball and win the speed back, so every ball after the first hits it slow
    public double burstLiftShare = FlywheelConstants.FLYWHEEL_BURST_LIFT_SHARE;
    //one continuous shot: this share of what the balls take on average (learned drop / learned gap) pushed from lead before the
    //first ball until they stop coming
    public double burstFeedShare = FlywheelConstants.FLYWHEEL_BURST_FEED_SHARE, burstFeedLead = FlywheelConstants.FLYWHEEL_BURST_FEED_LEAD;
    private double aim;

    public void setFeeding(boolean feeding) {
        this.feeding = feeding;
    }

    public boolean isFeeding() {
        return feeding;
    }
    private double lastSentVolts = 0;
    public double s = 0;

    public double minP, maxP;
    public double minI, maxI;
    public double minD, maxD;

    public double[] getPIDVS() {
        return new double[] {p, i, d, v, s};
    }

    private FlywheelPIDVSCoefficients coefficients;

    public FlywheelPIDVSCoefficients getCoefficients() {
        return coefficients;
    }

    public void setVelocityPIDVSCoefficients(FlywheelPIDVSCoefficients coefficients) {

        this.coefficients = coefficients;

        kd = coefficients.kd;

        observer.model.kv = coefficients.kv;
        observer.model.ks = coefficients.ks;

        kISmash = coefficients.kISmash;

        minP = coefficients.minP;
        maxP = coefficients.maxP;
        minI = coefficients.minI;
        maxI = coefficients.maxI;
        minD = coefficients.minD;
        maxD = coefficients.maxD;
    }

    private void chooseCoefficientsInternal() {

        kp = coefficients.kp(targetVelocity, currentVelocity);

        ki = coefficients.ki(targetVelocity, currentVelocity, errorSum);

        kv = observer.model.kv;
        ks = observer.model.ks;
    }

    private double currentTime = 0;

    private double prevTime = 0, prevError = 0, error;

    public void setVelocity(double velocity, boolean allowIntegralReset) {

        if (allowIntegralReset && targetVelocity != velocity) { //exact ok: a command compared to a command

            resetIntegral();
        }

        targetVelocity = velocity;
    }

    private double position = 0;
    private boolean firstTick = true;
    private double startTime;

    private double dt;

    private double getSeconds() {
        return Clock.seconds();
    }

    private double power = 0;

    public void update() {

        boolean wasFirstTick = firstTick;

        if (firstTick) {

            startTime = getSeconds();
            firstTick = false;
        }

        double now = getSeconds();
        if (voltageCompensator.shouldSample(now)) {
            voltageCompensator.addSample(batteryVoltageSensor.getVoltage(), now);
        }

        double lastPosition = position;
        double before = getSeconds();
        int firstTicks = encoder.getRawPosition(), secondTicks = encoder2.getRawPosition();
        double after = getSeconds(), dated = CountStamps.of(hub);
        countTime = dated <= after && after - dated < 0.1 ? dated : 0.5 * (before + after);
        firstCount = (firstTicks - firstStartCount) / FlywheelConstants.FLYWHEEL_MOTOR_TO_WHEEL;
        secondCount = encoder2.getDirection().getMultiplier() * (secondTicks - secondStartCount) / FlywheelConstants.FLYWHEEL_MOTOR_TO_WHEEL;
        position = Math.round(firstTicks / FlywheelConstants.FLYWHEEL_MOTOR_TO_WHEEL) + encoder.getOffset();
        prevTime = currentTime;
        currentTime = getSeconds() - startTime;
        dt = currentTime - prevTime;

        lastCurrentVelocity = currentVelocity;
        velocityEstimate = wasFirstTick || dt <= 0 ? 0 : (position - lastPosition) / dt;
        firstRawVelocity = encoder.getInternalVelocity();
        secondRawVelocity = encoder2.getInternalVelocity();
        rawVelocity = speedReader.update(now, firstRawVelocity, secondRawVelocity);
        //whichever encoder reads the most, so one bad cable can't blind the cut
        double speed = Math.max(Math.abs(rawVelocity), Math.max(Math.abs(firstRawVelocity), Math.abs(secondRawVelocity)));
        overspeed = speed > FlywheelConstants.FLYWHEEL_MAX_SPEED || overspeed && speed >= 0.95 * FlywheelConstants.FLYWHEEL_MAX_SPEED;
        double lastFiltered = filteredVelocity;
        filteredVelocity = encoder.updateFilteredVelocity(now, rawVelocity);
        if (feeding) feedEnd = now;
        //balls already past the blocker still hit after it closes
        observer.contactDrop = speedReader.usingBoth() ? FlywheelConstants.FLYWHEEL_CONTACT_DROP : FlywheelConstants.FLYWHEEL_CONTACT_DROP_ONE_ENCODER;
        //before the observer: the first dead reading must not go into its load
        boolean blind = FlywheelConstants.FLYWHEEL_ENCODER_CHECK && encoderCheck.update(now, rawVelocity, power, targetVelocity);
        checkWheel(now, blind);
        observer.learning = !blind;
        boolean ballsComing = now - feedEnd <= FlywheelConstants.FLYWHEEL_CONTACT_AFTER_CLOSE;
        if (useCounts) observer.updateCounts(getSeconds(), countTime, firstCount, secondCount, rawVelocity, ballsComing);
        else observer.update(now, rawVelocity, ballsComing);
        currentVelocity = useObserver ? observer.velocity : filteredVelocity;
        boolean contact = observer.contacts != observerContacts;
        observerContacts = observer.contacts;
        if (contact) {
            lastContactTime = observer.contactTime;
            lastContactSpeed = observer.contactSpeed;
            lastContactWheelSpeed = observer.contactWheelSpeed;
            lastContactAccel = observer.contactAccel;
            lastContactError = observer.contactSpeed - targetVelocity;
        }

        chooseCoefficientsInternal();

        boolean lifting = targetVelocity != 0 && now - feedEnd <= 0.15 && MathUtil.isFinite(windowAbove);
        aim = targetVelocity + (lifting ? burstLiftShare * windowAbove : 0);
        error = aim - currentVelocity;

        //all the feedforward but the load is in v (s stays 0 for the logs)
        v = targetVelocity != 0 ? observer.model.holdVolts(aim, 0) : 0;
        s = 0;

        p = kp * error;
        p = MathUtil.clamp(p, Math.min(minP, -(v + Math.max(i, 0) + Math.max(load, 0))), maxP);

        if (ki != 0 && MathUtil.isFinite(error * dt) && targetVelocity != 0) errorSum.updateSum(dt, error);
        else errorSum.setSum(0);

        if (Math.signum(error) != Math.signum(prevError)) {
            errorSum.setSum(errorSum.getSum() * kISmash);
        }

        if (ki == 0) {
            errorSum.setSum(0);
            i = 0;
        }
        else {
            double bound0 = minI / ki;
            double bound1 = maxI / ki;
            errorSum.setRawSum(MathUtil.clamp(errorSum.getSum(), Math.min(bound0, bound1), Math.max(bound0, bound1)));
            i = ki * errorSum.getSum();
        }

        d = dt > 0 ? kd * (error - prevError) / dt : 0;
        double batteryVolts = voltageCompensator.volts();
        if (!MathUtil.valueWithinRangeIncludingPoles(d, -batteryVolts, batteryVolts)) d = 0;
        d = MathUtil.clamp(d, minD, maxD);

        double observerTime = FlywheelConstants.FLYWHEEL_LOAD_OBSERVER_TIME;
        if (useObserver) load = targetVelocity == 0 ? 0 : observer.load;
        else if (targetVelocity == 0 || !(observerTime > 0)) load = 0;
        else if (!wasFirstTick && dt > 0 && Math.abs(error) <= FlywheelConstants.FLYWHEEL_VELOCITY_MARGIN_OF_ERROR && power > observer.loadPower && power < 0.98) {

            FlywheelModel model = observer.model;
            double accel = (currentVelocity - lastCurrentVelocity) / dt;
            double drive = Math.max(0.02, accel / model.accelPerVolt + model.friction(currentVelocity)) / model.softness;
            double needed = model.kv * currentVelocity + model.ks + model.softness * (drive > 20 ? drive : Math.log(Math.expm1(drive)));
            load += (lastSentVolts - needed - load) * Math.min(1, dt / observerTime);
            load = MathUtil.clamp(load, -FlywheelConstants.FLYWHEEL_MAX_LOAD_VOLTS, FlywheelConstants.FLYWHEEL_MAX_LOAD_VOLTS);
        }

        if (feeding && !wasFeedingTick) {
            //reopened with balls still on the way (the feed gate): the first ball to hit isn't one this opening sent
            cleanStart = now - shutAt >= FlywheelConstants.FLYWHEEL_CONTACT_AFTER_CLOSE;
            feedStart = now;
            burstContacts = 0;
            lastContact = Double.NaN;
        }
        if (!feeding && wasFeedingTick) shutAt = now;
        wasFeedingTick = feeding;
        boost = 0;
        if (targetVelocity != 0 && feeding) {
            boost = feedBoostVolts;
            boolean dropped = !wasFirstTick && lastFiltered - filteredVelocity > shotDetectDrop;
            if (dropped) {
                kickUntil = now + shotKickTime;
                shotsSeen++;
            }
            //the observer dates a ball best; the filtered drop also fires on recovery wobble, so it's only for when the observer is off.
            //One dip spans a few loops: a new ball only after 50 ms
            boolean ball = useObserver ? contact : dropped;
            double at = contact ? observer.contactTime : now;
            if (ball && (burstContacts == 0 || at - lastContact > 0.05)) {
                if (burstContacts == 0) {
                    if (cleanStart && at - feedStart <= FIRST_BALL_LATEST) firstContactSeconds += 0.3 * (MathUtil.clamp(at - feedStart, 0.05, 1.5) - firstContactSeconds);
                }
                else ballIntervalSeconds += 0.3 * (MathUtil.clamp(at - lastContact, 0.05, 1.5) - ballIntervalSeconds);
                burstContacts++;
                lastContact = at;
            }
            expectedContact = burstContacts == 0 ? feedStart + firstContactSeconds : lastContact + ballIntervalSeconds;
            if (now >= kickUntil && now >= expectedContact - preKickLead && now < expectedContact + preKickHold) boost += preKickVolts;
        }
        else expectedContact = Double.NaN;
        if (targetVelocity != 0 && now < kickUntil) boost += shotKickVolts;
        //balls come faster than it can see one and catch up (~60-85 ms), so it carries them instead
        if (targetVelocity != 0 && burstFeedShare > 0) {
            boolean flowing = feeding ? now >= feedStart + firstContactSeconds - burstFeedLead : burstContacts > 0 && now - feedEnd <= 0.15;
            boolean stopped = burstContacts > 0 && now - lastContact > 1.5 * ballIntervalSeconds;
            if (flowing && !stopped) boost += burstFeedShare * observer.ballDrop / (Math.max(0.05, ballIntervalSeconds) * observer.model.accelPerVolt);
        }

        //coasts down on its own unless FLYWHEEL_BRAKE: any negative power brakes hard
        if (!FlywheelConstants.FLYWHEEL_BRAKE || !isPIDEnabled || blind || !(targetVelocity > 0) || rawVelocity < aim + FlywheelConstants.FLYWHEEL_BRAKE_UNTIL || currentVelocity < aim + FlywheelConstants.FLYWHEEL_BRAKE_UNTIL) braking = false;
        else if (currentVelocity > aim + FlywheelConstants.FLYWHEEL_BRAKE_ABOVE) braking = true;

        if (isPIDEnabled) {
            //no speed reading: the volts that hold the target, never the full push a "stopped" wheel gets
            double total = blind ? observer.model.holdVolts(targetVelocity, 0) : p + i + d + v + s + load + boost;
            //never negative by accident
            power = voltageCompensator.toPower(Math.max(0, total));
            if (braking) power = -FlywheelConstants.FLYWHEEL_BRAKE_POWER;
            if (overspeed || targetVelocity == 0 || wheelOff) power = 0;
            //before this loop's power goes out: the samples are from the last one's
            powerCheck.update(now, actuator.getPower(), actuator.getEncoderMotor(), actuator.getSecondMotor());
            actuator.setPower(power);
        }
        else if (overspeed) {
            power = 0;
            actuator.setPower(0);
        }
        lastSentVolts = power * voltageCompensator.volts();
        observer.setDrive(power, voltageCompensator.volts());

        prevError = error;
    }

    private final FlywheelPowerCheck powerCheck = new FlywheelPowerCheck();

    //"" when both motors pull
    public String getPowerLine() {
        return powerCheck.line();
    }

    private String wheelFault = "";
    private boolean everTurned = false;
    private double backwardSince = Double.NaN;
    //cut now. Not turning is tried again: a cable plugged back in or a ball that let go would leave it off for the whole match
    private boolean wheelOff = false;
    private double stoppedAt = Double.NaN;
    private static final double TRY_AGAIN_SECONDS = 5;

    //closed loop only: two motors pushing against each other (or a jam) and a wheel that counts backward are cut, not pushed for ever
    private void checkWheel(double now, boolean blind) {

        if (targetVelocity == 0 || !isPIDEnabled) {
            if (stoppedAt == stoppedAt) encoderCheck.again();
            wheelFault = "";
            wheelOff = false;
            backwardSince = stoppedAt = Double.NaN;
            return;
        }
        if (rawVelocity > 300) {
            everTurned = true;
            if (stoppedAt == stoppedAt) {
                wheelFault = "";
                wheelOff = false;
            }
            stoppedAt = Double.NaN;
        }
        if (wheelOff && now - stoppedAt >= TRY_AGAIN_SECONDS) {
            wheelOff = false;
            encoderCheck.again();
            return;
        }
        //too soon for powerCheck: worn belts need both motors to get going
        if (blind && !everTurned && !wheelOff) {
            wheelFault = "FLYWHEEL OFF: not turning. A motor's power cable off, jammed, or the two motors push against each other: run FlywheelTest. TRIES AGAIN every 5 s: STOP before you touch it";
            wheelOff = true;
            stoppedAt = now;
        }
        if (!(rawVelocity < -300 && power > 0)) backwardSince = Double.NaN;
        else if (Double.isNaN(backwardSince)) backwardSince = now;
        else if (now - backwardSince >= 0.3) {
            wheelFault = "FLYWHEEL OFF: counts backward while pushed forward: run FlywheelTest";
            wheelOff = true;
            stoppedAt = Double.NaN;
        }
    }

    //"" when fine
    public String getWheelFault() {
        return wheelFault;
    }

    public enum RunningMotor {

        DISABLE(false), ENABLE(true);

        private boolean value;

        RunningMotor(boolean enableOrDisable) {
            value = enableOrDisable;
        }

        public boolean getValue() {
            return value;
        }
    }

    public void setPower(double power) {
        setPowers(power, power);
    }

    //different powers are for checking the motors
    public void setPowers(double power1, double power2) {

        if (isPIDEnabled) throw new IllegalArgumentException("Must disable PID mode!");

        double first = sendable(power1);
        double second = sendable(power2);
        power = (first + second) / 2;
        actuator.setPowers(first, second);
        observer.setDrive(power, voltageCompensator.volts());
    }

    private double sendable(double power) {
        return !overspeed && MathUtil.isFinite(power) ? MathUtil.clamp(power, -1, 1) : 0;
    }

    private boolean isPIDEnabled = true;

    public boolean getPIDEnabled() {
        return isPIDEnabled;
    }

    public void runMotor(RunningMotor isPIDEnabled) {
        this.isPIDEnabled = isPIDEnabled.getValue();
    }

    private double rawVelocity = 0, firstRawVelocity = 0, secondRawVelocity = 0;
    private boolean overspeed = false;

    //both encoders together
    public double getRawVelocity() {
        return rawVelocity;
    }

    public double getFirstRawVelocity() {
        return firstRawVelocity;
    }

    public double getSecondRawVelocity() {
        return secondRawVelocity;
    }

    public FlywheelSpeedReader getSpeedReader() {
        return speedReader;
    }

    public FlywheelActuator getActuator() {
        return actuator;
    }

    public boolean isOverspeed() {
        return overspeed;
    }

    public double getVelocityEstimate() {
        return velocityEstimate;
    }

    private double filteredVelocity = 0;

    //the encoder's filtered speed, whichever one the controller uses
    public double getFilteredVelocity() {
        return filteredVelocity;
    }

    public double getObserverVelocity() {
        return observer.velocity;
    }

    //speed `seconds` from now if the controller does its job and balls hit at the first `balls` of `hits`, for the feed gate
    public double predictVelocity(double seconds, double[] hits, int balls) {
        return observer.predict(aim != 0 ? aim : targetVelocity, seconds, kp, maxP, voltageCompensator.volts(), hits, balls);
    }

    //what the next ball gets from the wheel (due ball if feeding, else one touching now). Shot code uses this, not getCurrentVelocity
    public double getBallSpeed() {

        double now = Clock.seconds();
        if (isFeeding() && expectedContact == expectedContact && expectedContact > now) return getBallSpeedIn(expectedContact - now);
        return observer.felt();
    }

    public double getBallSpeedIn(double seconds) {
        return seconds > 0 ? predictVelocity(seconds, NO_HITS, 0) : observer.felt();
    }

    public boolean isEncoderDead() {
        return FlywheelConstants.FLYWHEEL_ENCODER_CHECK && encoderCheck.isDead();
    }

    public int getContacts() {
        return observer.contacts;
    }

    public double getCurrentVelocity() {
        return currentVelocity;
    }

    public double getLastCurrentVelocity() {
        return lastCurrentVelocity;
    }

    public double getError() {
        return error;
    }

    public double getTargetVelocity() {
        return targetVelocity;
    }

    public boolean isAtVelocityAndStable(double velocityMarginOfError, double stabilityMarginOfError) {

        if (firstTick || !isPIDEnabled || targetVelocity == 0 || !MathUtil.isFinite(targetVelocity) || !MathUtil.isFinite(currentVelocity) || !MathUtil.isFinite(lastCurrentVelocity) || !MathUtil.isFinite(velocityMarginOfError) || velocityMarginOfError < 0 || !MathUtil.isFinite(stabilityMarginOfError) || stabilityMarginOfError < 0) return false;

        boolean isAtVelocity = Math.abs(targetVelocity - currentVelocity) <= velocityMarginOfError;

        boolean isStable = Math.abs(currentVelocity - lastCurrentVelocity) <= stabilityMarginOfError;

        return isAtVelocity && isStable;
    }

    public void reset() {

        encoder.resetVelocityFilter();
        observer.reset();
        observerContacts = observer.contacts;

        actuator.setPower(0);
        power = 0;
        braking = false;
        p = d = v = s = load = lastSentVolts = 0;
        error = velocityEstimate = dt = 0;

        firstTick = true;
        currentTime = 0;
        position = encoder.getCurrentPosition();

        prevError = 0;
        prevTime = 0;

        targetVelocity = 0;
        currentVelocity = filteredVelocity = 0;

        lastCurrentVelocity = 0;

        setVelocity(0, false);
        resetIntegral();
    }

    private void resetIntegral() {

        errorSum.setSum(0);
        i = 0;
    }

    public double getPower() {
        return power;
    }

    //what was really sent, mean of the two
    public double getMotorPower() {
        return actuator.getPower();
    }

    public double getLoopDt() {
        return dt;
    }

}
