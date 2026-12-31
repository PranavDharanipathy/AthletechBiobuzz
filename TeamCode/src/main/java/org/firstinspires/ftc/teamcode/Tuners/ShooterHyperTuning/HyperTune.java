package org.firstinspires.ftc.teamcode.Tuners.ShooterHyperTuning;

import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Constants.TunedConstants;
import org.firstinspires.ftc.teamcode.Constants.TurretConstants;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.Flywheel;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelPIDVSCoefficients;
import org.firstinspires.ftc.teamcode.Systems.Turret.TurretController;

import java.util.Locale;

public final class HyperTune {

    public final FlywheelTune flywheel;
    public final TurretTune turret = new TurretTune();
    public final Ledger ledger = new Ledger();

    public HyperTune(FlywheelPIDVSCoefficients start, double observerGain, double observerLag, double accelPerVolt, double observerLoadGain) {
        flywheel = new FlywheelTune(start, observerGain, observerLag, accelPerVolt, observerLoadGain);
    }

    //the wheel and turret runs the code's numbers come from: gains tuned on top of other ones don't fit
    public static String startedFrom() {
        return TunedConstants.FLYWHEEL_AUTOTUNE + " " + TunedConstants.TURRET_AUTOTUNE;
    }

    public OnlineTuner[] tuners() {
        return new OnlineTuner[] {flywheel.stability, flywheel.shots, turret.hold, turret.track};
    }

    public static final class FlywheelTune {

        public final OnlineTuner stability, shots;
        public double steadyBand = 40, steadyWindow = 1.5, quietAfterFeed = 0.6, recoveredBand = 30, recoveredTime = 0.15, staleSeconds = 3;
        public double minDip = 40, belowTarget = 25, lookBack = 0.35, sameBall = 0.12, afterClose = 0.8, dipEndRise = 20, settleWindow = 0.6;
        public double recoveryWeight = 300, dipWeight = 0.5, settleWeight = 1, overshootWeight = 0.5, laterBallWeight = 0.5, targetStep = 10;
        public double windowWeight = 100, holdWeight = 50;
        public double lastContactTime = Double.NaN, lastContactSpeed = Double.NaN, lastSteadyCost = Double.NaN, lastShotCost = Double.NaN, lastContactError = Double.NaN, lastRecovery = Double.NaN, lastOvershoot = Double.NaN;
        public double lastWindowScore = Double.NaN, lastHeld = Double.NaN;
        public int bursts, balls, ballsInBurst, contacts, outside, starvedBursts;
        //in the Sim about where kp_close had moved to what it needs
        public static final int ENOUGH_BURSTS = 60;

        private static final int HISTORY = 40;
        private final double[] historyTime = new double[HISTORY], historyVelocity = new double[HISTORY];
        private int historyCount, historyNext;

        private double steadyStart = Double.NaN, sumE2, sumJ2, steadyN, lastVelocity = Double.NaN, lastFeedEnd = -1e9, lastTarget;
        private boolean inBurst, inDip;
        private double feedEnd = Double.NaN, lastContact = -1e9, low, recoveredSince = Double.NaN, settleStart = Double.NaN, recovery;
        private double weightSum, errorSum, errorSq, dipSum, settleE2, settleN, overshoot;
        private double windowSum, windowWeights, heldTotal, heldAtFinish;
        private int contactsInBurst;

        public FlywheelTune(FlywheelPIDVSCoefficients start, double observerGain, double observerLag, double accelPerVolt, double observerLoadGain) {

            OnlineTuner.Knob kd = new OnlineTuner.Knob("kd", start.kd, 0, Math.max(5 * start.kd, 0.002), Math.max(0.3 * start.kd, 0.0002), 0.00002);
            //the count observer doesn't use the load gain. kp_far isn't here either: it's for over 110 ticks/s off, never while balls go
            if (FlywheelConstants.FLYWHEEL_COUNT_OBSERVER) stability = new OnlineTuner("flywheel stability", 2, kd);
            else stability = new OnlineTuner("flywheel stability", 2, kd, new OnlineTuner.Knob("observer_load_gain", observerLoadGain, 0, 0.003, 0.0003, 0.00005));
            //only kp_close is tried. The observer says how fast each ball was, so its own numbers (accel_per_volt too) would be judged by themselves: in the Sim lag 0
            //looked 22 better for hardly a ball more. burst_lift trades balls long for balls short, which the wheel can't see. max_p and burst_feed did nothing
            shots = new OnlineTuner("flywheel shots", 2, new OnlineTuner.Knob("kp_close", start.kpClose, 0.2 * start.kpClose, 3 * start.kpClose, 0.6 * start.kpClose, 0.4 * start.kpClose), new OnlineTuner.Knob("accel_per_volt", accelPerVolt, 0.6 * accelPerVolt, 1.6 * accelPerVolt, 0.12 * accelPerVolt, 0.03 * accelPerVolt).fixed(), new OnlineTuner.Knob("observer_lag", observerLag, 0, 0.08, 0.012, 0.003).fixed(), new OnlineTuner.Knob("observer_gain", observerGain, 0.1, 0.8, 0.1, 0.02).fixed(), new OnlineTuner.Knob("max_p", start.maxP, 2, 12, 1, 0.25).fixed(), new OnlineTuner.Knob("burst_lift", FlywheelConstants.FLYWHEEL_BURST_LIFT_SHARE, 0, 0.7, 0.1, 0.02).fixed(), new OnlineTuner.Knob("burst_feed", FlywheelConstants.FLYWHEEL_BURST_FEED_SHARE, 0, 1.2, 0.2, 0.05).fixed());
            //bursts differ by half their score: small steps or short trials only found luck
            shots.maxSamplesPerTrial = 12;
        }

        //what the driver has to know about it
        public String honest() {

            String seen = String.format(Locale.US, "sees changes over %.0f%% only", 100 * shots.smallest());
            return bursts < ENOUGH_BURSTS ? String.format(Locale.US, "%d of %d bursts, too few to trust (%s)", bursts, ENOUGH_BURSTS, seen) : seen;
        }

        public void apply(Flywheel flywheel, FlywheelPIDVSCoefficients coefficients) {

            coefficients.kpClose = shots.value("kp_close");
            flywheel.kd = stability.value("kd");
            if (!FlywheelConstants.FLYWHEEL_COUNT_OBSERVER) flywheel.observer.loadGain = stability.value("observer_load_gain");
            flywheel.maxP = shots.value("max_p");
            flywheel.getModel().accelPerVolt = shots.value("accel_per_volt");
            flywheel.observer.lag = shots.value("observer_lag");
            flywheel.observer.gain = shots.value("observer_gain");
            flywheel.burstLiftShare = shots.value("burst_lift");
            flywheel.burstFeedShare = shots.value("burst_feed");
        }

        public void contact(double error, double below, double above) {

            if (!inBurst || Double.isNaN(error)) return;
            lastContactError = error;
            contacts++;
            contactsInBurst++;
            double n = error / Math.max(1, error < 0 ? below : above), w = ballWeight(contactsInBurst);
            if (Math.abs(n) > 1) outside++;
            windowSum += w * n * n;
            windowWeights += w;
        }

        public void held(double totalSeconds) {
            heldTotal = totalSeconds;
        }

        public boolean update(double now, double target, double velocity, boolean feeding) {
            return update(now, target, velocity, velocity, feeding);
        }

        public boolean update(double now, double target, double velocity, double raw, boolean feeding) {

            boolean finished = false;
            double error = target - velocity, rawError = target - raw;
            if (Math.abs(target - lastTarget) > targetStep) resetSteady();
            lastTarget = target;
            if (feeding) lastFeedEnd = now;
            remember(now, velocity);

            if (target > 0 && !feeding && now - lastFeedEnd > quietAfterFeed && Math.abs(error) < steadyBand && !Double.isNaN(lastVelocity)) {
                if (Double.isNaN(steadyStart)) steadyStart = now;
                double jitter = velocity - lastVelocity;
                sumE2 += rawError * rawError;
                sumJ2 += jitter * jitter;
                steadyN++;
                if (now - steadyStart >= steadyWindow && steadyN > 10) {
                    lastSteadyCost = Math.sqrt(sumE2 / steadyN) + 0.5 * Math.sqrt(sumJ2 / steadyN);
                    finished |= stability.submit(lastSteadyCost);
                    resetSteady();
                }
            }
            else resetSteady();

            if (target <= 0) {
                inBurst = false;
                lastVelocity = velocity;
                return finished;
            }
            if (feeding && !inBurst) startBurst();
            if (inBurst) {
                if (feeding) {
                    feedEnd = Double.NaN;
                    settleStart = Double.NaN;
                }
                else if (Double.isNaN(feedEnd)) feedEnd = now;
                boolean watching = feeding || now - feedEnd <= afterClose;
                if (watching) findBall(now, target, velocity);
                if (inDip) {
                    low = Math.min(low, velocity);
                    if (velocity > low + dipEndRise) {
                        dipSum += ballWeight(ballsInBurst) * Math.max(0, target - low);
                        inDip = false;
                    }
                }
                if (!feeding && !inDip && Math.abs(error) < recoveredBand) {
                    if (Double.isNaN(recoveredSince)) recoveredSince = now;
                }
                else recoveredSince = Double.NaN;
                if (!feeding && Double.isNaN(settleStart) && !Double.isNaN(recoveredSince) && now - recoveredSince >= recoveredTime) {
                    settleStart = now;
                    recovery = ballsInBurst > 0 ? Math.max(0, recoveredSince - lastContact) : 0;
                    settleE2 = settleN = overshoot = 0;
                }
                if (!Double.isNaN(settleStart)) {
                    if (now - settleStart < settleWindow) {
                        settleE2 += error * error;
                        settleN++;
                        overshoot = Math.max(overshoot, velocity - target);
                    }
                    else if (!watching) finished |= finishBurst();
                }
                else if (!feeding && now - feedEnd > staleSeconds) {
                    recovery = ballsInBurst > 0 ? now - lastContact : 0;
                    finished |= finishBurst();
                }
            }
            lastVelocity = velocity;
            return finished;
        }

        private void startBurst() {

            inBurst = true;
            inDip = false;
            ballsInBurst = 0;
            weightSum = errorSum = errorSq = dipSum = 0;
            settleE2 = settleN = overshoot = recovery = 0;
            windowSum = windowWeights = 0;
            contactsInBurst = 0;
            feedEnd = Double.NaN;
            settleStart = Double.NaN;
            recoveredSince = Double.NaN;
        }

        private void findBall(double now, double target, double velocity) {

            if (inDip || velocity >= target - belowTarget) return;
            int k = newest();
            double top = velocity, topTime = now;
            for (int n = 1; n < historyCount; n++) {
                int j = (k - n + HISTORY) % HISTORY, later = (j + 1) % HISTORY;
                if (now - historyTime[j] > lookBack || historyVelocity[j] < historyVelocity[later] - 2) break;
                if (historyVelocity[j] >= top) {
                    top = historyVelocity[j];
                    topTime = historyTime[j];
                }
            }
            if (top - velocity < minDip) return;
            inDip = true;
            low = velocity;
            if (topTime - lastContact <= sameBall) return;
            ballsInBurst++;
            balls++;
            settleStart = Double.NaN;
            lastContact = topTime;
            lastContactTime = topTime;
            lastContactSpeed = top;
            double w = ballWeight(ballsInBurst), e = top - target;
            weightSum += w;
            errorSum += w * e;
            errorSq += w * e * e;
        }

        private double ballWeight(int ball) {
            return 1 + laterBallWeight * Math.max(0, ball - 1);
        }

        public boolean starved() {

            if (inBurst) return false;
            lastHeld = Math.max(0, heldTotal - heldAtFinish);
            heldAtFinish = heldTotal;
            lastWindowScore = 1;
            lastShotCost = windowWeight + holdWeight * lastHeld;
            bursts++;
            starvedBursts++;
            return shots.submit(lastShotCost);
        }

        private boolean finishBurst() {

            inBurst = false;
            if (ballsInBurst == 0 && contactsInBurst == 0) return false;
            double settle = settleN > 0 ? Math.sqrt(settleE2 / settleN) : 0;
            lastRecovery = recovery;
            lastOvershoot = overshoot;
            lastHeld = Math.max(0, heldTotal - heldAtFinish);
            heldAtFinish = heldTotal;
            if (contactsInBurst > 0) {
                lastWindowScore = Math.sqrt(windowSum / windowWeights);
                //the gate shuts after every ball on purpose: the wait counts per ball, or a full burst looks worse than a short one
                lastShotCost = windowWeight * lastWindowScore + holdWeight * lastHeld / contactsInBurst + overshootWeight * Math.max(0, overshoot);
            }
            else {
                double mean = errorSum / weightSum, spread = Math.sqrt(Math.max(0, errorSq / weightSum - mean * mean));
                lastContactError = mean;
                lastShotCost = Math.abs(mean) + spread + dipWeight * dipSum / weightSum + recoveryWeight * recovery + settleWeight * settle + overshootWeight * Math.max(0, overshoot);
            }
            bursts++;
            return shots.submit(lastShotCost);
        }

        private void remember(double now, double velocity) {

            historyTime[historyNext] = now;
            historyVelocity[historyNext] = velocity;
            historyNext = (historyNext + 1) % HISTORY;
            historyCount = Math.min(historyCount + 1, HISTORY);
        }

        private int newest() {
            return (historyNext - 1 + HISTORY) % HISTORY;
        }

        private void resetSteady() {

            steadyStart = Double.NaN;
            sumE2 = sumJ2 = steadyN = 0;
        }
    }

    public static final class TurretTune {

        public final OnlineTuner hold, track;
        public double holdWindow = 2, trackWindow = 1.5, settle = 0.3, stillRate = 3, movingRate = 10, jump = 5, swing = 0.3, feedWeight = 2;
        public double lastHoldCost = Double.NaN, lastTrackCost = Double.NaN;

        private double holdTime, holdErr, holdSwings, holdFlips, holdSince = Double.NaN, ext = Double.NaN, dir, lastPos = Double.NaN, lastVolts;
        private double trackTime, trackErr, trackN, lastTarget = Double.NaN;

        public TurretTune() {

            hold = new OnlineTuner("turret hold", 2, new OnlineTuner.Knob("turret_kp_close", TurretConstants.TURRET_KP_CLOSE, 1, 20, 1, 0.2), new OnlineTuner.Knob("turret_kd_close", TurretConstants.TURRET_KD_CLOSE, 0, 1.5, 0.1, 0.02), new OnlineTuner.Knob("turret_friction_deadband_degrees", TurretConstants.TURRET_FRICTION_DEADBAND_DEGREES, 0, 3, 0.25, 0.05), new OnlineTuner.Knob("turret_pulse_over_breakaway_volts", TurretConstants.TURRET_PULSE_OVER_BREAKAWAY_VOLTS, 0, 0.6, 0.05, 0.01), new OnlineTuner.Knob("turret_pulse_wait_seconds", TurretConstants.TURRET_PULSE_WAIT_SECONDS, 0.08, 0.4, 0.04, 0.01), new OnlineTuner.Knob("turret_pulse_zone_degrees", TurretConstants.TURRET_PULSE_ZONE_DEGREES, 0, 15, 2, 0.5));
            track = new OnlineTuner("turret track", 2, new OnlineTuner.Knob("turret_kp_far", TurretConstants.TURRET_KP_FAR, 0.5, 20, 1, 0.2), new OnlineTuner.Knob("turret_kd_far", TurretConstants.TURRET_KD_FAR, 0, 1.5, 0.1, 0.02), new OnlineTuner.Knob("turret_friction_ramp_degrees_per_second", TurretConstants.TURRET_FRICTION_RAMP_DEGREES_PER_SECOND, 0, 200, 20, 5), new OnlineTuner.Knob("turret_rate_feedforward_scale", TurretConstants.TURRET_RATE_FEEDFORWARD_SCALE, 0.5, 1.3, 0.1, 0.02));
        }

        public void apply(TurretController c, double tpd) {

            c.kpClose = hold.value("turret_kp_close");
            c.kdClose = hold.value("turret_kd_close");
            c.frictionDeadband = hold.value("turret_friction_deadband_degrees") * tpd;
            c.pulseOverBreakaway = hold.value("turret_pulse_over_breakaway_volts");
            c.pulseWait = hold.value("turret_pulse_wait_seconds");
            c.pulseZone = hold.value("turret_pulse_zone_degrees") * tpd;
            c.kpFar = track.value("turret_kp_far");
            c.kdFar = track.value("turret_kd_far");
            c.frictionRamp = track.value("turret_friction_ramp_degrees_per_second") * tpd;
        }

        public double rateScale() {
            return track.value("turret_rate_feedforward_scale");
        }

        public boolean update(double now, double dt, double target, double position, double aimRate, double volts, boolean feeding) {

            boolean finished = false;
            boolean jumped = lastTarget == lastTarget && Math.abs(target - lastTarget) > jump;
            lastTarget = target;
            double error = Math.abs(target - position);

            if (!jumped && Math.abs(aimRate) < stillRate && dt > 0) {
                if (holdSince != holdSince) holdSince = now;
                if (now - holdSince > settle) {
                    double w = feeding ? feedWeight : 1;
                    holdErr += w * error * dt;
                    holdTime += dt;
                    if (lastVolts * volts < 0) holdFlips += w;
                    if (lastPos == lastPos && position != lastPos) { //exact ok: swing scoring, a 1-count flicker is a 0.02 deg swing
                        double d = Math.signum(position - lastPos);
                        if (d != dir) {
                            if (ext == ext && Math.abs(lastPos - ext) > swing) holdSwings += w;
                            ext = lastPos;
                            dir = d;
                        }
                    }
                    lastPos = position;
                    if (holdTime >= holdWindow) {
                        lastHoldCost = (holdErr + 1.5 * holdSwings + 0.05 * holdFlips) / holdTime;
                        finished |= hold.submit(lastHoldCost);
                        holdTime = holdErr = holdSwings = holdFlips = 0;
                    }
                }
            }
            else {
                holdSince = Double.NaN;
                lastPos = ext = Double.NaN;
                dir = 0;
            }

            if (!jumped && Math.abs(aimRate) >= movingRate && dt > 0) {
                trackErr += error;
                trackN++;
                trackTime += dt;
                if (trackTime >= trackWindow) {
                    lastTrackCost = trackErr / trackN;
                    finished |= track.submit(lastTrackCost);
                    trackTime = trackErr = trackN = 0;
                }
            }
            lastVolts = volts;
            return finished;
        }
    }

    public static final class Ledger {

        public static final String[] BALL_COLUMNS = {
                "t", "burst", "ball", "since_press", "since_last_ball", "speed_error", "window_below", "window_above", "speed_score",
                "dip", "recovery_s", "turret_error_deg", "aim_allowed_deg", "aim_score", "ball_score", "predicted_in", "limited_by_aim",
                "aim_rate_dps", "distance", "robot_speed", "omega_dps", "x", "y", "heading_deg", "battery", "probe", "shoot_trigger", "intake_trigger"
        };
        public static final String[] BURST_COLUMNS = {
                "t_press", "burst", "held_trigger_s", "press_to_first_ball", "balls", "predicted_in", "mean_ball_score", "worst_ball_score",
                "speed_limited", "aim_limited", "max_dip", "last_recovery_s", "gate_held_s", "starved", "distance", "robot_speed", "battery", "probe"
        };

        public double cellHalfWidth = 10 - 1.4, recoveredBand = 30, recoveredTime = 0.15, ballTimeout = 1.5, afterRelease = 0.8, triggerThreshold = 0.2;

        public double now, shootTrigger, intakeTrigger, target, raw, contactError = Double.NaN, windowBelow, windowAbove;
        public double turretErrorDeg, aimRateDps, distance, robotSpeed, omegaDps, x, y, headingDeg, battery, probe, gateHeldTotal;
        public int contacts;
        public boolean feeding;

        public final double[] doneBallRow = new double[BALL_COLUMNS.length], burstRow = new double[BURST_COLUMNS.length];
        private final double[] ballRow = new double[BALL_COLUMNS.length];
        public int presses, balls, predictedIn, speedLimited, aimLimited, starved;
        public double lastBallScore = Double.NaN, lastSpeedScore = Double.NaN, lastAimScore = Double.NaN;

        private int contactsSeen = -1, burst, ballInBurst, burstIn, burstSpeedLimited, burstAimLimited;
        private boolean pressed, inBurst, ballOpen;
        private double pressTime, releaseTime = Double.NaN, firstBall, lastBall, ballTime, lowest, recoveredSince = Double.NaN;
        private double scoreSum, worst, maxDip, lastRecovery, heldAtPress, burstDistance, burstSpeed, burstBattery, burstProbe;

        public int update() {

            int ready = 0;
            boolean nowPressed = shootTrigger > triggerThreshold;
            if (nowPressed && !pressed) {
                if (inBurst) ready |= finishBall() | finishBurst();
                startBurst();
            }
            if (!nowPressed && pressed) releaseTime = now;
            pressed = nowPressed;

            if (contactsSeen < 0) contactsSeen = contacts;
            if (contacts != contactsSeen) {
                contactsSeen = contacts;
                ready |= finishBall();
                if (!inBurst) startBurst();
                startBall();
            }
            if (ballOpen) {
                lowest = Math.min(lowest, raw);
                if (Math.abs(target - raw) < recoveredBand) {
                    if (recoveredSince != recoveredSince) recoveredSince = now;
                    if (now - recoveredSince >= recoveredTime) {
                        lastRecovery = recoveredSince - ballTime;
                        ready |= finishBall();
                    }
                }
                else recoveredSince = Double.NaN;
                if (ballOpen && now - ballTime > ballTimeout) ready |= finishBall();
            }
            boolean quiet = !pressed && !feeding && releaseTime == releaseTime && now - releaseTime > afterRelease;
            if (inBurst && quiet && !ballOpen) ready |= finishBurst();
            return ready;
        }

        private void startBurst() {

            inBurst = true;
            burst++;
            presses++;
            ballInBurst = burstIn = burstSpeedLimited = burstAimLimited = 0;
            pressTime = now;
            releaseTime = Double.NaN;
            firstBall = lastBall = Double.NaN;
            scoreSum = worst = maxDip = 0;
            lastRecovery = Double.NaN;
            heldAtPress = gateHeldTotal;
            burstDistance = distance;
            burstSpeed = robotSpeed;
            burstBattery = battery;
            burstProbe = probe;
        }

        private void startBall() {

            ballInBurst++;
            balls++;
            ballOpen = true;
            ballTime = now;
            lowest = raw;
            recoveredSince = Double.NaN;
            double speed = contactError / Math.max(1, contactError < 0 ? windowBelow : windowAbove);
            double allowed = distance > 0 ? Math.toDegrees(Math.atan(cellHalfWidth / distance)) : Double.NaN;
            double aim = Math.abs(turretErrorDeg) / allowed;
            double score = Math.max(Math.abs(speed), aim == aim ? aim : 0);
            boolean in = Math.abs(speed) <= 1 && !(aim > 1);
            boolean byAim = aim > Math.abs(speed);
            lastSpeedScore = speed;
            lastAimScore = aim;
            lastBallScore = score;
            if (in) {
                predictedIn++;
                burstIn++;
            }
            if (byAim) {
                aimLimited++;
                burstAimLimited++;
            }
            else {
                speedLimited++;
                burstSpeedLimited++;
            }
            scoreSum += score;
            worst = Math.max(worst, score);
            int k = 0;
            ballRow[k++] = now;
            ballRow[k++] = burst;
            ballRow[k++] = ballInBurst;
            ballRow[k++] = now - pressTime;
            ballRow[k++] = lastBall == lastBall ? now - lastBall : Double.NaN;
            ballRow[k++] = contactError;
            ballRow[k++] = windowBelow;
            ballRow[k++] = windowAbove;
            ballRow[k++] = speed;
            ballRow[k++] = Double.NaN;
            ballRow[k++] = Double.NaN;
            ballRow[k++] = turretErrorDeg;
            ballRow[k++] = allowed;
            ballRow[k++] = aim;
            ballRow[k++] = score;
            ballRow[k++] = in ? 1 : 0;
            ballRow[k++] = byAim ? 1 : 0;
            ballRow[k++] = aimRateDps;
            ballRow[k++] = distance;
            ballRow[k++] = robotSpeed;
            ballRow[k++] = omegaDps;
            ballRow[k++] = x;
            ballRow[k++] = y;
            ballRow[k++] = headingDeg;
            ballRow[k++] = battery;
            ballRow[k++] = probe;
            ballRow[k++] = shootTrigger;
            ballRow[k] = intakeTrigger;
            if (firstBall != firstBall) firstBall = now;
            lastBall = now;
            lastRecovery = Double.NaN;
        }

        private int finishBall() {

            if (!ballOpen) return 0;
            ballOpen = false;
            double dip = Math.max(0, target - lowest);
            ballRow[9] = dip;
            ballRow[10] = lastRecovery;
            maxDip = Math.max(maxDip, dip);
            System.arraycopy(ballRow, 0, doneBallRow, 0, ballRow.length);
            return 1;
        }

        private int finishBurst() {

            inBurst = false;
            boolean none = ballInBurst == 0;
            if (none) starved++;
            int k = 0;
            burstRow[k++] = pressTime;
            burstRow[k++] = burst;
            burstRow[k++] = (releaseTime == releaseTime ? releaseTime : now) - pressTime;
            burstRow[k++] = firstBall == firstBall ? firstBall - pressTime : Double.NaN;
            burstRow[k++] = ballInBurst;
            burstRow[k++] = burstIn;
            burstRow[k++] = none ? Double.NaN : scoreSum / ballInBurst;
            burstRow[k++] = none ? Double.NaN : worst;
            burstRow[k++] = burstSpeedLimited;
            burstRow[k++] = burstAimLimited;
            burstRow[k++] = maxDip;
            burstRow[k++] = lastRecovery;
            burstRow[k++] = gateHeldTotal - heldAtPress;
            burstRow[k++] = none ? 1 : 0;
            burstRow[k++] = burstDistance;
            burstRow[k++] = burstSpeed;
            burstRow[k++] = burstBattery;
            burstRow[k] = burstProbe;
            return 2;
        }
    }

    public String markdown(String session, double seconds) {
        return markdown(session, seconds, flywheel, turret, ledger);
    }

    public static String markdown(String session, double seconds, FlywheelTune flywheel, TurretTune turret, Ledger ledger) {

        StringBuilder b = new StringBuilder();
        b.append("# Shooter hypertuning findings: ").append(session).append("\n\n");
        b.append(String.format(Locale.US, "%.0f s played, %d bursts scored.\n\n", seconds, flywheel.bursts));
        b.append("Flywheel: only kp_close is tuned here, ").append(flywheel.honest()).append(". On worn belts there is nothing to win. The wheel's numbers come from the Flywheel Autotuner, the table from the Shot Tuner.\n\n");
        if (ledger != null) {
            b.append("## The whole shot\n\n");
            b.append(String.format(Locale.US, "%d trigger presses, %d balls, %d predicted in (%.0f%%), %d presses with no ball.\n\n", ledger.presses, ledger.balls, ledger.predictedIn, ledger.balls > 0 ? 100.0 * ledger.predictedIn / ledger.balls : 0.0, ledger.starved));
            b.append(String.format(Locale.US, "Worst part of each ball: flywheel speed %d, turret aim %d. ", ledger.speedLimited, ledger.aimLimited));
            if (ledger.balls == 0) b.append("No balls: nothing to say about the chain yet.\n\n");
            else if (ledger.aimLimited > ledger.speedLimited) b.append("**Aim limits the shots more than speed: tune the turret (hold while feeding) before the flywheel.**\n\n");
            else b.append("**Speed limits the shots more than aim: the flywheel (recovery between balls, the table) comes first.**\n\n");
        }
        StringBuilder principles = new StringBuilder();
        for (OnlineTuner t : new OnlineTuner[] {flywheel.stability, flywheel.shots, turret.hold, turret.track}) tuner(b, principles, t);
        b.append("## Principle candidates\n\n");
        b.append(principles.length() == 0 ? "None: every tuner moved its cost and nothing is pinned at a bound.\n" : principles.toString());
        return b.toString();
    }

    private static void tuner(StringBuilder b, StringBuilder principles, OnlineTuner t) {

        b.append("## ").append(t.name).append("\n\n");
        double change = t.firstBaseline > 0 ? 100 * (1 - t.baseline / t.firstBaseline) : Double.NaN;
        b.append(String.format(Locale.US, "Cost %.4g -> %.4g (%.0f%% better), %d trials, %d kept.\n\n", t.firstBaseline, t.baseline, change, t.trials, t.keeps));
        b.append("| knob | now | bounds | kept | kept at a bound |\n|---|---|---|---|---|\n");
        for (OnlineTuner.Knob k : t.knobs) {
            double value = t.kept(k);
            b.append(String.format(Locale.US, "| %s | %.5g | %s | %d | %d |\n", k.name, value, k.fixed ? "not tuned here" : String.format(Locale.US, "%.4g..%.4g", k.min, k.max), k.kept, k.atBound));
            boolean pinned = k.atBound >= 2 || (k.kept >= 2 && (value <= k.min || value >= k.max));
            if (pinned) principles.append("- **").append(t.name).append(": ").append(k.name).append(" wants past ").append(value >= k.max ? "its top" : "its bottom").append("** (").append(fmt(value)).append("). ").append(hint(k, value)).append('\n');
        }
        b.append('\n');
        if (t.trials >= 12 && t.keeps == 0) principles.append("- **").append(t.name).append(": no knob moved the cost** in ").append(t.trials).append(String.format(Locale.US, " trials, and it sees changes over %.0f%% only.", 100 * t.smallest())).append(" Something these knobs can't reach sets it (noise, mechanics, timing): look at the worst windows in loop.csv and add a principle for that.\n");
    }

    private static String hint(OnlineTuner.Knob k, double value) {

        boolean top = value >= k.max;
        switch (k.name) {
            case "max_p":
                return top ? "Recovery is P-limited at full power: the battery/motor is the limit, space the feed out by the recovery time instead." : "Big P recovery overshoots: add a deceleration limit to P.";
            case "kp_close":
            case "kp_far":
                return top ? "Drift wins: an integral or a faster load observer is the next principle." : "Noise wins: a better velocity estimate (filter, encoder) is the next principle.";
            case "accel_per_volt":
                return top ? "The wheel speeds up faster than any setting: the model is missing something (a lighter wheel, less friction, the battery reading high)." : "It recovers slower than the model at any setting: the balls take longer to leave the wheel, or the supply sags more under full power than the reading shows.";
            case "observer_lag":
                return top ? "The reading is older than 80 ms: check the loop order (the flywheel should read right after the bulk read) and the hub's velocity window." : "No lag fits best: the hub's speed may not be a window average after all, try the encoder position instead.";
            case "observer_gain":
                return top ? "The model can't be trusted between readings: a load it doesn't know about (belt slip, rubbing); look at observer_innovation in the robot log." : "The model alone does best: the reading is too noisy to lean on; a finer encoder would help.";
            case "turret_pulse_zone_degrees":
                return top ? "Pulse hold helps everywhere it's allowed: widen the zone." : "Pulse hold hurts: the plain PID holds better on this turret.";
            case "turret_rate_feedforward_scale":
                return top ? "Tracking lags the aim: the measured robot spin is late, lead it." : "Tracking overshoots: the spin feedforward is too strong or noisy, filter omega.";
            case "kd":
                return top ? "Damping wants more than D can give on a noisy velocity: model-based damping (acceleration from current) instead." : "D only adds noise: drop it.";
            default:
                return "";
        }
    }

    static String fmt(double v) {
        return String.format(Locale.US, "%.4g", v);
    }
}
