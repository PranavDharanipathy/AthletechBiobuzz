package org.firstinspires.ftc.teamcode.Tuners;

import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Constants.TurretConstants;
import org.firstinspires.ftc.teamcode.Systems.Turret.TurretController;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;

public class TurretAutotuneEngine {

    public static final String[] KNOBS = {"kp_far", "kp_close", "ki_far", "ki_close", "kd_far", "kd_close", "k_hold_volts", "friction_deadband_degrees", "max_i", "stribeck_degrees_per_second",
            "pulse_over_breakaway_volts", "pulse_wait_seconds", "pulse_zone_degrees", "friction_ramp_degrees_per_second", "rate_feedforward_scale", "kinetic_trim_volts", "breakaway_trim_volts"};

    static final double[] MIN = {0.5, 0.5, 0, 0, 0, 0, 0, 0, 0, 0.01, 0, 0.08, 0, 0, 0.5, -0.4, -0.4};
    static final double[] MAX = {20, 20, 40, 60, 1.5, 1.5, 1.5, 3, 6000, 30, 0.6, 0.4, 15, 200, 1.3, 0.4, 0.4};
    static final double[] STEP = {1, 1, 3, 4, 0.1, 0.1, 0.1, 0.25, 400, 0.5, 0.05, 0.04, 2, 20, 0.1, 0.05, 0.05};
    static final int[] TUNE_KNOBS = {0, 1, 2, 3, 4, 5, 6, 7, 8, 9};
    static final int[] MATCH_KNOBS = {1, 3, 5, 7, 10, 11, 12, 13, 14, 15, 16};
    public static final int MATCH_ROUNDS = 1;

    static final double[] TARGETS = {10, -10, 40, -40, 3, -3, 80, 0};
    static final double SEGMENT = 1.4, SCORE_WINDOW = 0.4, SAFE_DEGREES = 110, FARTHEST_DEGREES = 140;
    private double farSince = Double.NaN;
    static final double RAMP_RATE = 2, RAMP_MAX = 7, MOVED_DEGREES = 0.4, RAMP_LAG = 0.12;
    static final double[] SPEED_OFFSETS = {0.2, 0.5, 0.9};
    static final double PREP_DEGREES = 60;
    static final double HOLD_DEGREES = 120, HOLD_SECONDS = 1.5, HOLD_SKIP = 0.25, COAST_GUESS = 900;
    static final double KICK_VOLTS = 4, KICK_LOOK = 0.4;
    static final double[] KICK_SECONDS = {0.15, 0.22, 0.3};
    public static final int ROUNDS = 2;
    //mean loop: what it finds at 50 ms plays no better in matches with such loops, from 55 ms on it plays worse (TURRET.md)
    static final double LOOP_WARN_SECONDS = 0.045, LOOP_MOST_SECONDS = 0.050, LOOP_LONG_SECONDS = 0.15;

    public int rounds = ROUNDS;
    static final double KEEP_MARGIN = 0.95;
    //the encoder flickers +-1 count while still: "moved" means more than this (MISTAKES.md M1)
    static final double STILL_TICKS = 2;

    enum Stage {
        REST, KICK, CALIBRATE, RAMP, SETTLE, SPEED, ASK, TUNE, MATCH, DONE, CALIBRATED, FAULT
    }

    //the OpMode sends these volts straight to the servos, so what TurretSafety does in a match is here: over the breakaway it just measured and no count
    static final double SPEED_STUCK_SECONDS = 0.8;
    static final double STUCK_OVER = 0.5, STUCK_SECONDS = 0.4, STUCK_FAST_OVER = 1, STUCK_FAST_SECONDS = 0.25, STUCK_DEGREES = 0.3;
    //the steps end at 1.5-8 (15 from hopeless gains in the Sim); with a servo gone on the way 31
    static final double WORST_SCORE = 20;
    //good runs 5585 and 6768 ticks/s per V (83%), one servo out 3465 (51%)
    static final double SLOW_SHARE = 0.65;
    private double stuckFrom, stuckSince = Double.NaN, stuckFastSince = Double.NaN;
    private final double codeGain;

    private double tapLength = JOG_TAP;
    private double tpd;
    private final TurretController controller = new TurretController();
    private final double[] knobs, startKnobs, step = STEP.clone();
    private int[] search = TUNE_KNOBS;
    private boolean matching;
    private double rateScale = 1, tuneCost = Double.NaN;
    private double gain, kinetic, breakaway, kineticFitted = Double.NaN;

    private Stage stage = Stage.REST, after = Stage.KICK;
    private boolean fresh = true;
    private String status = "starting";
    private final List<String> history = new ArrayList<>();
    private final Map<String, Double> results = new LinkedHashMap<>();

    private double volts, target, stageStart = Double.NaN, lastTime = Double.NaN, lastPosition, stillSince;

    private int ramp;
    private final double[] breakaways = new double[4];
    private double rampStart;

    private int speedIndex;
    private final double[] speedVolts = new double[2 * SPEED_OFFSETS.length], speeds = new double[2 * SPEED_OFFSETS.length];
    private double holdStart, holdDir, sumT, sumX, sumTT, sumTX;
    private int holdN;

    private int segment, knob = -1, direction, round, trials;
    private double trialCost, baseline = Double.NaN, firstCost = Double.NaN, segStart, settledAt, overshoot, winN, winSum, winSumSq, winErr, flips, lastVolts, stalledSince = Double.NaN;
    private boolean stalled;

    //CALIBRATE: the person points the turret out the robot's LEFT side, RIGHT side, then FRONT (A at each). Direction from the marks
    //alone: front between left and right = it went left->right through the front (clockwise). Never from the code's home: that read
    //home-back marks on a forward turret and flipped the aim (MISTAKES M9). Where INIT pointed is measured and checked against home
    public boolean calibrate;
    public double codeAimDirection = 1;
    public int codeEncoderSign = 1;
    //a tap = one short push (fine, ~1 deg; stronger if it didn't move, weaker if it jumped), held = continuous
    //taps and holds adapt apart: a shared voltage that taps had pushed up made the next hold run away (Sim on sudoxE's 0.89 V turret)
    static final double JOG_VOLTS = 1.5, JOG_MIN = 0.5, JOG_MAX = 4.5, JOG_STEP = 0.1, JOG_TAP = 0.06, JOG_TAP_MIN = 0.03, JOG_TAP_MAX = 0.25, JOG_HOLD = 0.25, JOG_BACK = 3, CAL_USE_SCALE = 0.10;
    //the FRONT mark against the middle of the other two, the second set of marks against the first; how far a held pad turns it from INIT; how long it pushes with no count
    static final double FRONT_OFF = 15, CAL_AGREE = 0.05, JOG_FARTHEST = 140, JOG_STUCK_SECONDS = 0.6;
    //teeth and encoder: exact, marks by eye were up to 2.2% off (43.48, 44.67, 44.80, 44.88 for 44.444). A tuning run on 43.48 pointed 5 deg off at 165
    public double gearTicks = TurretConstants.TURRET_ENCODER_TICKS_PER_REV * 72 / 18 / 360;
    private boolean jogBlocked;
    private String calNote = "";
    private double firstMeasured = Double.NaN, firstAim;
    private int encoderSign = 1, calStep, jog;
    private boolean markPressed;
    private final double[] marks = new double[3];
    private double jogSince = Double.NaN, jogFrom, jogVolts = JOG_VOLTS, holdVolts = JOG_VOLTS, kickFirstMove, tapUntil = Double.NaN, tapFrom, tapSign, jogMovedAt, tapEnd = Double.NEGATIVE_INFINITY;
    private boolean tapBack;
    private final double[] delays = new double[KICK_SECONDS.length + 2];
    private int delayCount;

    //jog -1/0/+1 while held, mark on the press
    public void input(int jog, boolean mark) {

        this.jog = jog;
        if (mark) markPressed = true;
    }

    public double getTicksPerDegree() {
        return tpd;
    }

    public TurretAutotuneEngine(double ticksPerDegree, double[] startKnobs, double gainGuess, double kineticGuess, double breakawayGuess) {

        tpd = ticksPerDegree;
        this.startKnobs = withDefaults(startKnobs);
        knobs = this.startKnobs.clone();
        gain = codeGain = gainGuess;
        kinetic = kineticGuess;
        breakaway = breakawayGuess;
    }

    static double[] withDefaults(double[] k) {

        double[] all = {0, 0, 0, 0, 0, 0, 0, 0, 0, 0, TurretConstants.TURRET_PULSE_OVER_BREAKAWAY_VOLTS, TurretConstants.TURRET_PULSE_WAIT_SECONDS, TurretConstants.TURRET_PULSE_ZONE_DEGREES, TurretConstants.TURRET_FRICTION_RAMP_DEGREES_PER_SECOND, TurretConstants.TURRET_RATE_FEEDFORWARD_SCALE, 0, 0};
        System.arraycopy(k, 0, all, 0, Math.min(k.length, all.length));
        for (int i = 0; i < all.length; i++) all[i] = Math.max(MIN[i], Math.min(MAX[i], all[i]));
        return all;
    }

    public void update(double now, double position) {

        position *= encoderSign;
        if (Double.isNaN(stageStart)) {
            stageStart = now;
            lastTime = now;
            lastPosition = position;
            stillSince = now;
        }
        double dt = now - lastTime;
        if (dt > 0 && stage != Stage.CALIBRATE && stage != Stage.ASK) {
            loopSum += Math.min(dt, LOOP_LONG_SECONDS);
            loops++;
        }
        boolean moved = Math.abs(position - lastPosition) > STILL_TICKS;
        if (moved) stillSince = now;
        //one long loop (0.12-0.34 s, 1 in 5000) in the middle of an 80 deg move flew it to 119 and threw the whole run away: it is braking and comes back by itself
        boolean moving = stage == Stage.TUNE || stage == Stage.MATCH;
        if (Math.abs(position) <= SAFE_DEGREES * tpd) farSince = now;
        boolean tooFar = Math.abs(position) > (moving ? FARTHEST_DEGREES : SAFE_DEGREES) * tpd || now - farSince > 0.5;
        if (stage != Stage.DONE && stage != Stage.FAULT && stage != Stage.CALIBRATE && stage != Stage.CALIBRATED && tooFar) {
            fault(String.format(Locale.US, "turret at %.0f deg, past %.0f: check the encoder (plugged in, coupled) and TURRET_BASE_DIRECTIONS / TURRET_ENCODER_DIRECTION", position / tpd, SAFE_DEGREES));
        }
        if (stuck(now, position)) fault(String.format(Locale.US, "pushed %.1f V and nothing counted: encoder unplugged (did the turret still MOVE?) or the turret is jammed", Math.abs(volts)));
        Stage was = stage;
        switch (stage) {
            case REST:
                volts = 0;
                status = "keep the robot still, hands clear";
                if (now - stageStart > 0.5 && now >= TurretConstants.TURRET_SERVO_WAKE_SECONDS + 0.2) next(after, now);
                break;
            case KICK:
                kick(now, position);
                break;
            case CALIBRATE:
                calibrate(now, position);
                break;
            case RAMP:
                ramp(now, position);
                break;
            case SETTLE:
                volts = 0;
                if (now - stageStart > 0.4 && now - stillSince > 0.25) next(after, now);
                break;
            case SPEED:
                speed(now, position);
                break;
            case ASK:
                volts = 0;
                status = String.format(Locale.US, "THE TURRET IS SLOW: %.0f%% of its speed per volt. One of its two servos may not be pulling. STOP, check both plugs, run again. Or A = tune it like this", 100 * gain / codeGain);
                if (fresh) markPressed = false;
                if (markPressed) {
                    results.put("slow_accepted", 1.0);
                    startTuning();
                    after = Stage.TUNE;
                    next(Stage.SETTLE, now);
                }
                break;
            case TUNE:
                tune(now, dt, position);
                break;
            case MATCH:
                match(now, dt, position);
                break;
            default:
                volts = 0;
                break;
        }
        if ((stage == Stage.TUNE || stage == Stage.MATCH) && loopSeconds() > LOOP_WARN_SECONDS) status = String.format(Locale.US, "SLOW LOOPS (%.0f ms, a match has ~33; over %.0f nothing is used). %s", 1000 * loopSeconds(), 1000 * LOOP_MOST_SECONDS, status);
        if (stage == was) fresh = false;
        lastTime = now;
        lastPosition = position;
    }

    private double loopSum;
    private int loops;

    public double loopSeconds() {
        return loops > 0 ? loopSum / loops : 0;
    }

    private boolean loopsTooSlow() {

        if (loopSeconds() <= LOOP_MOST_SECONDS) return false;
        fault(String.format(Locale.US, "THE LOOPS ARE TOO SLOW: %.0f ms, a match has ~33. Over %.0f ms the gains it finds make a match with such loops worse, so nothing is used. Turn the match load off (MatchLoadConstants.ENABLED), close the dashboard's graphs, restart the robot, run again", 1000 * loopSeconds(), 1000 * LOOP_MOST_SECONDS));
        return true;
    }

    private boolean stuck(double now, double position) {

        boolean on = stage == Stage.SPEED || stage == Stage.TUNE || stage == Stage.MATCH;
        double over = Math.abs(volts) - breakaway;
        if (!on || Math.abs(position - stuckFrom) > STUCK_DEGREES * tpd) {
            stuckFrom = position;
            stuckSince = stuckFastSince = now;
        }
        //the speed holds are only 0.2-0.9 V over: anything over breakaway has to turn it there. Not on the way to their start: that push fades to
        //nothing and a healthy turret stood still 7 deg short of it for 3 s in 2 of the 3 real runs (20280610-204931, 205838)
        boolean holding = stage == Stage.SPEED && !prepping;
        if (!(over >= (holding ? 0.05 : STUCK_OVER))) stuckSince = now;
        if (!(over >= STUCK_FAST_OVER)) stuckFastSince = now;
        return on && (now - stuckSince >= (holding ? SPEED_STUCK_SECONDS : STUCK_SECONDS) || now - stuckFastSince >= STUCK_FAST_SECONDS);
    }

    private void next(Stage s, double now) {

        stage = s;
        stageStart = now;
        fresh = true;
    }

    private void fault(String why) {

        stage = Stage.FAULT;
        volts = 0;
        status = why;
        history.add("FAULT: " + why);
    }

    private double towardHome(double position) {
        return position > 0 ? -1 : 1;
    }

    private int kicks;
    private double kickStart, holdSpeed, holdLast, holdLastT;

    private int kickTry;
    private double kickDir = 1;

    private void kick(double now, double position) {

        double dir = kickDir;
        if (fresh) {

            kickStart = position;
            kickFirstMove = Double.NaN;
        }
        double t = now - stageStart, push = KICK_SECONDS[kickTry];
        if (kickFirstMove != kickFirstMove && Math.abs(position - kickStart) > STILL_TICKS) kickFirstMove = t;
        volts = t < push ? dir * KICK_VOLTS : 0;
        status = "checking the encoder";
        if (t < push + KICK_LOOK) return;
        double moved = (position - kickStart) * dir;
        if (Math.abs(moved) < MOVED_DEGREES * tpd) {
            if (++kickTry < KICK_SECONDS.length) {
                kickDir = -kickDir;
                history.add(String.format(Locale.US, "%.0f V for %.2f s: no count, trying longer", KICK_VOLTS, push));
                after = Stage.KICK;
                next(Stage.SETTLE, now);
                return;
            }
            fault(String.format(Locale.US, "%.0f V kicks up to %.2f s and the encoder never counted (%.2f deg): encoder unplugged/uncoupled or turret jammed", KICK_VOLTS, push, Math.abs(moved) / tpd));
            return;
        }
        if (moved < 0 && kicks == 0 && encoderSign == 1) {
            //the encoder counts against the servos: flip it here (and in the result), not a fault
            encoderSign = -1;
            moved = -moved;
            history.add("encoder counts backwards for positive volts: using it reversed (result: encoder_sign)");
        }
        else if (moved < 0) {
            fault("turret moved the wrong way for positive volts after the first kick went the right way: one servo may be reversed (TURRET_BASE_DIRECTIONS) and fighting");
            return;
        }
        if (kickFirstMove == kickFirstMove && delayCount < delays.length) delays[delayCount++] = kickFirstMove;
        history.add(String.format(Locale.US, "encoder ok: %.0f V kick %s for %.2f s moved %.1f deg, first count after %.3f s", KICK_VOLTS, dir > 0 ? "+" : "-", push, moved / tpd, kickFirstMove));
        kicks++;
        kickTry = 0;
        kickDir = -kickDir;
        after = kicks < 2 ? Stage.KICK : calibrate ? Stage.CALIBRATE : Stage.RAMP;
        if (kicks >= 2 && delayCount > 0) results.put("delay_seconds", median(delays, delayCount));
        next(Stage.SETTLE, now);
    }

    private void calibrate(double now, double position) {

        if (fresh) markPressed = false;
        double h = ShooterConstants.TURRET_HOME_HEADING_DEGREES;
        String[] where = {"straight out the robot's LEFT side", "straight out the robot's RIGHT side", "straight out the robot's FRONT"};
        status = String.format(Locale.US, "%sCALIBRATE %d/3: DPAD left/right to turn it until it points %s, then A. (%.1f deg by the code)", calNote, calStep + 1, where[calStep], position / tpd);
        if (tapUntil == tapUntil && now > tapUntil + 0.3) {
            double moved = Math.abs(position - tapFrom) / tpd;
            //a tap should move ~0.7 deg: volts only get it moving, the length sets how far. Volts alone jumped from no move to > 1.5 deg on
            //the 04:46 turret (151 deg/s per V, 0.94 V breakaway), so the marks were never closer than ~2 deg (runs 43.48 / 44.80 / 44.88)
            //no move: first longer (the servos ignore pushes shorter than ~0.1 s, first count 0.094-0.133 s), then harder
            if (moved == 0) {
                if (tapLength < JOG_TAP_MAX) tapLength = Math.min(JOG_TAP_MAX, tapLength * 1.25);
                else jogVolts = Math.min(JOG_MAX, jogVolts + JOG_STEP);
            }
            else if (moved > 1.2) {
                if (tapLength > JOG_TAP_MIN) tapLength = Math.max(JOG_TAP_MIN, tapLength * 0.7);
                else jogVolts = Math.max(JOG_MIN, jogVolts - JOG_STEP);
            }
            else if (moved < 0.3 && !tapBack) tapLength = Math.min(JOG_TAP_MAX, tapLength * 1.2);
            tapUntil = Double.NaN;
        }
        if (jog != 0 && jogSince != jogSince) {
            jogSince = now;
            jogFrom = position;
            jogMovedAt = now;
            //tapping back = the last tap went past the mark: shorter ones from here (11 ticks/deg went back and forth over it forever)
            if (tapSign * jog < 0 && now - tapEnd < JOG_BACK) {
                tapLength = Math.max(JOG_TAP_MIN, tapLength * 0.7);
                tapBack = true;
            }
            tapEnd = now;
            tapSign = jog;
            tapFrom = position;
            tapUntil = now + tapLength;
        }
        if (jog == 0) {
            jogSince = Double.NaN;
            jogBlocked = false;
        }
        boolean held = jog != 0 && !jogBlocked && now - jogSince > JOG_HOLD;
        if (Math.abs(position - jogFrom) > STILL_TICKS) {
            jogFrom = position;
            jogMovedAt = now;
            if (held) calNote = "";
        }
        if (held && jog * position > JOG_FARTHEST * tpd) {
            jogBlocked = true;
            calNote = String.format(Locale.US, "FAR ENOUGH (%.0f deg from INIT), go back. ", JOG_FARTHEST);
        }
        //harder only on the next press: pushing on while nothing counted drove it 186 deg with the encoder unplugged
        else if (held && now - Math.max(jogMovedAt, jogSince + JOG_HOLD) > JOG_STUCK_SECONDS) {
            jogBlocked = true;
            calNote = String.format(Locale.US, "NO COUNT at %.1f V. If the turret MOVED, its encoder is unplugged: B, fix it. If not, press again (harder). ", holdVolts);
            holdVolts = Math.min(JOG_MAX, holdVolts + 5 * JOG_STEP);
        }
        held = held && !jogBlocked;
        if (held) tapBack = false;
        volts = held ? jog * holdVolts : tapUntil == tapUntil && now < tapUntil ? tapSign * jogVolts : 0;
        if (!markPressed) return;
        markPressed = false;
        marks[calStep] = position;
        history.add(String.format(Locale.US, "mark %s: %.0f ticks", where[calStep], position));
        if (++calStep < marks.length) return;
        volts = 0;
        double span = marks[1] - marks[0], measured = Math.abs(span) / 180;
        if (!(measured > 2)) {
            fault(String.format(Locale.US, "left and right marks only %.0f ticks apart: mark them again (left side, then right side)", Math.abs(span)));
            return;
        }
        //the front is halfway between the sides, or straight opposite: an A pressed too early shows here (it was written as 23.7 ticks/deg)
        double offFront = Math.abs(Math.IEEEremainder((marks[2] - 0.5 * (marks[0] + marks[1])) / measured, 180));
        if (offFront > FRONT_OFF) {
            again(String.format(Locale.US, "THOSE MARKS DON'T FIT: front is %.0f deg from halfway between left and right. All three again. ", offFront));
            return;
        }
        boolean viaFront = (marks[2] - marks[0]) * (marks[2] - marks[1]) < 0;
        double aim = viaFront ? -Math.signum(span) : Math.signum(span);
        double initHeading = Math.IEEEremainder(-marks[2] / (aim * measured), 360);
        double home = Math.IEEEremainder(initHeading - h, 360), back = marks[2] / measured;
        results.put("calibrated_home_heading", initHeading);
        int encoder = codeEncoderSign * encoderSign;
        boolean gears = Math.abs(measured / gearTicks - 1) <= CAL_USE_SCALE;
        boolean differs = !gears || aim != codeAimDirection || encoder != codeEncoderSign; //exact ok: +-1 signs
        //what the build writes over the code has to be marked twice: LEFT and RIGHT swapped once turned the aim round
        if (differs && Math.abs(home) <= 45) {
            if (!(Math.abs(measured / firstMeasured - 1) <= CAL_AGREE) || aim != firstAim) { //exact ok: +-1 signs
                boolean second = firstMeasured == firstMeasured; //exact ok: NaN test
                firstMeasured = measured;
                firstAim = aim;
                again(String.format(Locale.US, "%s (%.2f ticks/deg, aim %+.0f, encoder %+d). Mark all three once more to be sure. ", second ? "THIS TIME IT'S DIFFERENT AGAIN" : "THIS ISN'T WHAT THE CODE HAS", measured, aim, encoder));
                return;
            }
            results.put("calibration_marked_twice", 1.0);
        }
        results.put("calibrated_ticks_per_degree", measured);
        results.put("calibrated_aim_direction", aim);
        results.put("calibrated_encoder_sign", (double) encoder);
        results.put("home_error_degrees", home);
        results.put("home_mark_degrees", back);
        //forward = halfway between the LEFT and RIGHT marks (two careful marks average out; the FRONT mark only says which half)
        double mid = 0.5 * (marks[0] + marks[1]), half = 180 * measured, front = mid;
        for (double c : new double[] {mid - half, mid + half}) if (Math.abs(c - marks[2]) < Math.abs(front - marks[2])) front = c;
        results.put("calibrated_front_ticks", front);
        history.add(String.format(Locale.US, "calibrated: %.3f ticks/deg (code %.3f), aim direction %+.0f (code %+.0f), encoder sign %+d (code %+d); left/right middle %.1f deg from INIT, home mark %.1f deg", measured, tpd, aim, codeAimDirection, encoder, codeEncoderSign, home, back));

        if (Math.abs(home) > 45) {
            stage = Stage.CALIBRATED;
            status = String.format(Locale.US, "STOP: at INIT the turret pointed %.0f deg from the robot's front, but the code's home is %.0f. Put it at home before INIT (or fix TURRET_HOME_HEADING_DEGREES), then run again", initHeading, h);
            history.add(status);
            return;
        }
        if (gears) {
            history.add(String.format(Locale.US, "ticks/deg: the gears' %.3f, your marks were %.1f deg off over the half turn", gearTicks, 180 * Math.abs(measured / gearTicks - 1)));
            tpd = gearTicks;
        }
        if (differs) {
            stage = Stage.CALIBRATED;
            status = String.format(Locale.US, "CALIBRATED: the turret turns the other way or the scale is far off (ticks/deg %.3f, aim direction %+.0f, encoder sign %+d), so tuning now could swing it wrong. Plug in and build (it writes them by itself), then run again", measured, aim, encoder);
            history.add(status);
            return;
        }
        if (Math.abs(home) > 3 || Math.abs(back) > 3) history.add(String.format(Locale.US, "WARNING: the turret wasn't at home at INIT (by %.1f deg): start it %s", Math.abs(back) > Math.abs(home) ? back : home, where[2]));
        history.add("calibration matches the code: tuning");
        after = Stage.RAMP;
        next(Stage.SETTLE, now);
    }

    private void again(String why) {

        calStep = 0;
        calNote = why;
        history.add(why.trim());
    }

    private void ramp(double now, double position) {

        double t = now - stageStart;
        double dir = ramp % 2 == 0 ? 1 : -1;
        if (fresh) rampStart = position;
        volts = dir * RAMP_RATE * t;
        status = String.format(Locale.US, "breakaway %d/4: %.2f V", ramp + 1, Math.abs(volts));
        double moved = (position - rampStart) * dir;
        if (moved < -MOVED_DEGREES * tpd) {
            fault("turret moved the wrong way for positive volts: flip TURRET_BASE_DIRECTIONS or TURRET_ENCODER_DIRECTION");
            return;
        }
        if (moved > MOVED_DEGREES * tpd) {
            breakaways[ramp] = Math.max(0, Math.abs(volts) - RAMP_RATE * RAMP_LAG);
            history.add(String.format(Locale.US, "breakaway %s: %.2f V", dir > 0 ? "+" : "-", breakaways[ramp]));
            ramp++;
            volts = 0;
            if (ramp < breakaways.length) {
                after = Stage.RAMP;
                next(Stage.SETTLE, now);
            }
            else {
                breakaway = median(breakaways, breakaways.length);
                after = Stage.SPEED;
                next(Stage.SETTLE, now);
            }
            return;
        }
        if (Math.abs(volts) > RAMP_MAX) fault(String.format(Locale.US, "no motion at %.0f V: encoder unplugged/uncoupled or the turret is jammed", RAMP_MAX));
    }

    private boolean prepping;
    private double holdT0, prepStill, prepFrom, prepMovedAt;

    private void speed(double now, double position) {

        if (fresh) {
            holdDir = speedIndex % 2 == 0 ? 1 : -1;
            prepping = true;
            prepStill = Double.NaN;
            prepFrom = position;
            prepMovedAt = now;
            holdSpeed = 0;
            holdLast = position;
            holdLastT = now;
        }
        if (now > holdLastT) {
            holdSpeed += 0.3 * (Math.abs(position - holdLast) / (now - holdLastT) - holdSpeed);
            holdLast = position;
            holdLastT = now;
        }
        if (prepping) {
            double e = (-holdDir * PREP_DEGREES * tpd - position) / tpd;
            boolean there = Math.abs(e) < 6;
            volts = there ? 0 : Math.signum(e) * (0.95 * breakaway + Math.min(1, 0.03 * Math.abs(e)));
            status = String.format(Locale.US, "speed %d/%d: getting into place", speedIndex + 1, speedVolts.length);
            if (there && holdSpeed < 2 * tpd) {
                if (Double.isNaN(prepStill)) prepStill = now;
            }
            else prepStill = Double.NaN;
            if (there || Math.abs(position - prepFrom) > STUCK_DEGREES * tpd) {
                prepFrom = position;
                prepMovedAt = now;
            }
            //stuck short of it: hold from here. With a dead encoder the hold finds out
            boolean shortOfIt = now - prepMovedAt > STUCK_SECONDS;
            if ((!Double.isNaN(prepStill) && now - prepStill > 0.25) || shortOfIt || now - stageStart > 4) {
                prepping = false;
                holdT0 = now;
                holdStart = position;
                sumT = sumX = sumTT = sumTX = 0;
                holdN = 0;
            }
            return;
        }
        double t = now - holdT0;
        double u = holdDir * (breakaway + SPEED_OFFSETS[speedIndex / 2]);
        volts = u;
        status = String.format(Locale.US, "speed %d/%d: %.1f V", speedIndex + 1, speedVolts.length, Math.abs(u));
        if (t > HOLD_SKIP) {
            sumT += t;
            sumX += position;
            sumTT += t * t;
            sumTX += t * position;
            holdN++;
        }
        double coast = holdSpeed * 0.1 + holdSpeed * holdSpeed / (2 * COAST_GUESS * tpd);
        if (t > HOLD_SECONDS || Math.abs(position - holdStart) + coast > HOLD_DEGREES * tpd) {
            double d = holdN * sumTT - sumT * sumT;
            speedVolts[speedIndex] = Math.abs(u);
            speeds[speedIndex] = holdN > 3 && d > 0 ? Math.abs((holdN * sumTX - sumT * sumX) / d) : Double.NaN;
            history.add(String.format(Locale.US, "%.1f V: %.0f deg/s", Math.abs(u), speeds[speedIndex] / tpd));
            speedIndex++;
            volts = 0;
            if (speedIndex < speedVolts.length) {
                after = Stage.SPEED;
                next(Stage.SETTLE, now);
            }
            else {
                fitSpeed();
                if (stage == Stage.FAULT || loopsTooSlow()) return;
                if (gain < SLOW_SHARE * codeGain) {
                    history.add(String.format(Locale.US, "slow: %.0f%% of the code's speed per volt", 100 * gain / codeGain));
                    after = Stage.ASK;
                    next(Stage.SETTLE, now);
                    return;
                }
                startTuning();
                after = Stage.TUNE;
                next(Stage.SETTLE, now);
            }
        }
    }

    private void fitSpeed() {

        double n = 0, sx = 0, sy = 0, sxx = 0, sxy = 0;
        for (int k = 0; k < speeds.length; k++) {
            if (!(speeds[k] > 0)) continue;
            n++;
            sx += speedVolts[k];
            sy += speeds[k];
            sxx += speedVolts[k] * speedVolts[k];
            sxy += speedVolts[k] * speeds[k];
        }
        double d = n * sxx - sx * sx;
        double g = n >= 3 && d > 0 ? (n * sxy - sx * sy) / d : Double.NaN;
        double kc = g > 0 ? (sx - sy / g) / n : Double.NaN;
        if (!(g > 0) || !(kc > 0) || kc > 1.3 * breakaway) {
            fault(String.format(Locale.US, "speed fit failed (%.0f ticks/s per V, kinetic %.2f V): turret too erratic, try again", g, kc));
            return;
        }
        gain = g;
        kineticFitted = kc;
        kinetic = Math.min(kc, breakaway);
        breakaway = Math.max(breakaway, kinetic);
        //the CR servos' input deadband is most of this friction, the same moving or still: kinetic fits >= breakaway and is clamped
        history.add(String.format(Locale.US, "model: %.0f deg/s per V, friction %.2f / %.2f V (kinetic fitted %.2f, first breakaway %.2f)", gain / tpd, kinetic, breakaway, kc, breakaways[0]));
    }

    private void startTuning() {

        apply(knobs);
        segment = 0;
        knob = -1;
        direction = 0;
        round = 0;
        trialCost = 0;
    }

    private void apply(double[] k) {

        controller.applyConstants(tpd);
        controller.gain = gain;
        controller.kCoulomb = kinetic;
        controller.kStatic = breakaway;
        controller.kpFar = k[0];
        controller.kpClose = k[1];
        controller.kiFar = k[2];
        controller.kiClose = k[3];
        controller.kdFar = k[4];
        controller.kdClose = k[5];
        controller.kHold = k[6];
        controller.frictionDeadband = k[7] * tpd;
        controller.minI = -k[8];
        controller.maxI = k[8];
        controller.stribeckVelocity = k[9] * tpd;
        controller.pulseOverBreakaway = k[10];
        controller.pulseWait = k[11];
        controller.pulseZone = k[12] * tpd;
        controller.frictionRamp = k[13] * tpd;
        rateScale = k[14];
        controller.kCoulomb = Math.max(0, kinetic + k[15]);
        controller.kStatic = Math.max(controller.kCoulomb, breakaway + k[16]);
        controller.frictionTrimStep = 0;
        controller.frictionTrim = 0;
        controller.reset();
    }

    private void tune(double now, double dt, double position) {

        if (fresh) {
            segStart = now;
            beginSegment(position);
        }
        target = TARGETS[segment] * tpd;
        double out = controller.update(dt, target, 0, position);
        volts = Math.max(-RAMP_MAX, Math.min(RAMP_MAX, out));

        double e = (target - position) / tpd, since = now - segStart;
        double sign = Math.signum(target - segmentFrom);
        overshoot = Math.max(overshoot, -sign * e);
        if (Math.abs(e) > 1) settledAt = Double.NaN;
        else if (Double.isNaN(settledAt)) settledAt = since;
        if (since > SEGMENT - SCORE_WINDOW) {
            winN++;
            winSum += position / tpd;
            winSumSq += (position / tpd) * (position / tpd);
            winErr += Math.abs(e);
            if (lastVolts * volts < 0) flips++;
        }
        if (Math.abs(volts) > 1.1 * breakaway && Math.abs(position - lastPosition) <= STILL_TICKS) {
            if (Double.isNaN(stalledSince)) stalledSince = now;
            else if (now - stalledSince > 0.25) stalled = true;
        }
        else stalledSince = Double.NaN;
        lastVolts = volts;
        status = String.format(Locale.US, "%s round %d/%d, move %d/%d", knob < 0 ? "baseline" : (KNOBS[knob] + (direction > 0 ? " up" : " down")), round + 1, rounds, segment + 1, TARGETS.length);

        if (since < SEGMENT) return;
        trialCost += segmentCost();
        segment++;
        segStart = now;
        if (segment < TARGETS.length) {
            beginSegment(position);
            return;
        }
        finishTrial(now);
    }

    static final double[][] COURSE = {
            {0.8, 0, 0, 0}, {1.5, 2, 0, 45}, {1.2, 1, 45, 45}, {1.5, 3, 45, 0}, {1.0, 1, 0, 0}, {1.2, 4, 0, -50}, {1.0, 1, -50, -50},
            {2.5, 5, -20, 15}, {1.0, 1, -20, -20}, {0.8, 1, -19, -19}, {0.8, 1, -19.5, -19.5}, {0.8, 1, -17.5, -17.5}, {1.5, 1, -17.5, -17.5},
            {3.0, 6, -17.5, 10}, {1.5, 1, 30, 30}, {2.5, 4, 30, 0}, {1.0, 1, 0, 0}
    };
    static final double HOLD_SETTLE = 0.35, SWING_DEGREES = 0.3;

    private double firstMatchCost = Double.NaN, mMoveErr, mMoveN, mHoldErr, mHoldN, mSwings, mHoldTime, mFlips, mStalls, mExt = Double.NaN, mDir, mLast = Double.NaN;
    private final java.util.Random jitter = new java.util.Random(7);

    private void match(double now, double dt, double position) {

        if (fresh) {
            segStart = now;
            segment = 0;
            mMoveErr = mMoveN = mHoldErr = mHoldN = mSwings = mHoldTime = mFlips = mStalls = 0;
            jitter.setSeed(7);
            stalledSince = Double.NaN;
            beginHold();
        }
        double[] c = COURSE[segment];
        double since = now - segStart, x = Math.min(1, since / c[0]), aim, rate;
        int kind = (int) c[1];
        switch (kind) {
            case 2:
                aim = c[2] + (c[3] - c[2]) * x;
                rate = (c[3] - c[2]) / c[0];
                break;
            case 3:
                aim = c[2] + (c[3] - c[2]) * x * x;
                rate = (c[3] - c[2]) * 2 * x / c[0];
                break;
            case 4:
                aim = c[2] + (c[3] - c[2]) * (3 * x * x - 2 * x * x * x);
                rate = (c[3] - c[2]) * (6 * x - 6 * x * x) / c[0];
                break;
            case 5:
                aim = c[2] + c[3] * Math.sin(2 * Math.PI * 0.7 * since);
                rate = c[3] * 2 * Math.PI * 0.7 * Math.cos(2 * Math.PI * 0.7 * since);
                break;
            case 6:
                aim = c[2] + c[3] * Math.sin(2 * Math.PI * 0.15 * since) + 0.15 * jitter.nextGaussian();
                rate = c[3] * 2 * Math.PI * 0.15 * Math.cos(2 * Math.PI * 0.15 * since);
                break;
            default:
                aim = c[2];
                rate = 0;
                break;
        }
        target = aim * tpd;
        double out = controller.update(dt, target, rateScale * rate * tpd, position);
        volts = Math.max(-RAMP_MAX, Math.min(RAMP_MAX, out));

        double e = Math.abs(target - position) / tpd;
        if (kind == 1 && since > HOLD_SETTLE) {
            mHoldErr += e;
            mHoldN++;
            mHoldTime += dt;
            if (lastVolts * volts < 0) mFlips++;
            if (!Double.isNaN(mLast) && position != mLast) { //exact ok: swing scoring, a 1-count flicker is a 0.02 deg swing
                double d = Math.signum(position - mLast);
                if (d != mDir) {
                    if (!Double.isNaN(mExt) && Math.abs(mLast - mExt) / tpd > SWING_DEGREES) mSwings++;
                    mExt = mLast;
                    mDir = d;
                }
            }
            mLast = position;
        }
        else if (kind > 1) {
            mMoveErr += e;
            mMoveN++;
        }
        if (Math.abs(volts) > 1.1 * controller.kStatic + 0.3 && Math.abs(position - lastPosition) <= STILL_TICKS) {
            if (Double.isNaN(stalledSince)) stalledSince = now;
            else if (now - stalledSince > 0.25) {
                mStalls++;
                stalledSince = now;
            }
        }
        else stalledSince = Double.NaN;
        lastVolts = volts;
        status = String.format(Locale.US, "match course: %s, part %d/%d", knob < 0 ? "baseline" : (KNOBS[search[knob]] + (direction > 0 ? " up" : " down")), segment + 1, COURSE.length);

        if (since < c[0]) return;
        segment++;
        segStart = now;
        beginHold();
        if (segment < COURSE.length) return;
        finishTrial(now);
    }

    private void beginHold() {

        mExt = mLast = Double.NaN;
        mDir = 0;
    }

    private double matchCost() {

        double move = mMoveN > 0 ? mMoveErr / mMoveN : 5;
        double hold = mHoldN > 0 ? mHoldErr / mHoldN : 5;
        double swingRate = mHoldTime > 0 ? mSwings / mHoldTime : 0;
        double flipRate = mHoldTime > 0 ? mFlips / mHoldTime : 0;
        return move + 3 * hold + 1.5 * swingRate + 0.05 * flipRate + 3 * mStalls;
    }

    private double segmentFrom;

    private void beginSegment(double position) {

        segmentFrom = position;
        settledAt = Double.NaN;
        overshoot = 0;
        winN = winSum = winSumSq = winErr = flips = 0;
        stalled = false;
        stalledSince = Double.NaN;
    }

    private double segmentCost() {

        double settle = Double.isNaN(settledAt) ? SEGMENT + 1 : settledAt;
        double mean = winN > 0 ? winSum / winN : 0;
        double jitter = winN > 1 ? Math.sqrt(Math.max(0, winSumSq / winN - mean * mean)) : 0;
        double finalError = winN > 0 ? winErr / winN : 5;
        double flipRate = flips / SCORE_WINDOW;
        return settle + 0.5 * Math.max(0, overshoot - 0.5) + 2 * finalError + 4 * jitter + 0.05 * flipRate + (stalled ? 3 : 0);
    }

    private void finishTrial(double now) {

        trials++;
        double cost = matching ? matchCost() : trialCost / TARGETS.length;
        trialCost = 0;
        segment = 0;
        if (knob < 0) {
            baseline = cost;
            if (matching && Double.isNaN(firstMatchCost)) firstMatchCost = cost;
            if (!matching && Double.isNaN(firstCost)) firstCost = cost;
            history.add(String.format(Locale.US, "%s round %d baseline: %.3f", matching ? "match course" : "steps", round + 1, cost));
            knob = 0;
            direction = 1;
        }
        else {
            int k = search[knob];
            if (cost < KEEP_MARGIN * baseline) {
                history.add(String.format(Locale.US, "%s %.4g -> %.4g: %.3f (kept)", KNOBS[k], knobs[k], trialValue(), cost));
                knobs[k] = trialValue();
                baseline = cost;
                step[k] *= 1.3;
                knob++;
                direction = 1;
            }
            else if (direction > 0) direction = -1;
            else {
                step[k] *= 0.5;
                knob++;
                direction = 1;
            }
            if (knob >= search.length && nextRound(now)) return;
        }
        while (knob >= 0 && trialValue() == knobs[search[knob]]) {
            if (direction > 0) direction = -1;
            else {
                knob++;
                direction = 1;
            }
            if (knob >= search.length && nextRound(now)) return;
        }
        double[] trial = knobs.clone();
        if (knob >= 0) trial[search[knob]] = trialValue();
        apply(trial);
        after = matching ? Stage.MATCH : Stage.TUNE;
        next(Stage.SETTLE, now);
    }

    private boolean nextRound(double now) {

        round++;
        knob = -1;
        if (round < (matching ? MATCH_ROUNDS : rounds)) return false;
        if (matching) {
            finish();
            return true;
        }
        tuneCost = baseline;
        matching = true;
        search = MATCH_KNOBS;
        round = 0;
        apply(knobs);
        after = Stage.MATCH;
        next(Stage.SETTLE, now);
        return true;
    }

    private double trialValue() {

        int k = search[knob];
        return Math.max(MIN[k], Math.min(MAX[k], knobs[k] + direction * step[k]));
    }

    private void finish() {

        if (loopsTooSlow()) return;
        double steps = matching ? tuneCost : baseline;
        if (!(steps <= WORST_SCORE)) {
            fault(String.format(Locale.US, "it ends at %.1f on the steps, a turret that works gets 2-8: a servo, a plug or the encoder went during the run. Nothing is used", steps));
            return;
        }
        stage = Stage.DONE;
        volts = 0;
        //stopped before the course had a baseline: there is no course score
        boolean course = matching && firstMatchCost == firstMatchCost; //exact ok: NaN test
        double matchCost = course ? baseline : Double.NaN;
        status = String.format(Locale.US, "done: steps %.3f -> %.3f%s over %d trials", firstCost, steps, course ? String.format(Locale.US, ", match course %.3f -> %.3f", firstMatchCost, matchCost) : ", match course not run", trials);
        history.add(status);
        double kc = Math.max(0, kinetic + knobs[15]);
        results.put("gain", gain);
        results.put("kinetic_friction", kc);
        results.put("breakaway_friction", Math.max(kc, breakaway + knobs[16]));
        results.put("kinetic_fitted", kineticFitted);
        results.put("breakaway_first", breakaways[0]);
        for (int k = 0; k < KNOBS.length; k++) {
            if (k != 15 && k != 16) results.put(KNOBS[k], knobs[k]);
        }
        //the kp above already carry TURRET_KP_SCALE (seeded from TurretConstants): the pull divides it out, or it compounds
        results.put("kp_scale", TurretConstants.TURRET_KP_SCALE);
        results.put("loop_ms", 1000 * loopSeconds());
        results.put("score_before", firstCost);
        results.put("score_after", steps);
        if (!course) return;
        results.put("match_score_before", firstMatchCost);
        results.put("match_score_after", matchCost);
    }

    public boolean keepEarly() {

        if (!matching || isOver()) return false;
        finish();
        return stage == Stage.DONE;
    }

    public boolean isOver() {
        return stage == Stage.DONE || stage == Stage.FAULT || stage == Stage.CALIBRATED;
    }

    //for the screen after B
    public String whyNotKept() {

        String kept = results.containsKey("calibrated_ticks_per_degree") ? " Your calibration is saved." : "";
        String at = stage == Stage.TUNE || after == Stage.TUNE && stage == Stage.SETTLE ? String.format(Locale.US, "the step moves weren't finished (round %d of %d)", round + 1, rounds) : "it hadn't started on the gains yet";
        return at + ", so there is no finished set of gains. B keeps the tune from the match course on." + kept;
    }

    static double median(double[] a, int n) {

        double[] b = new double[n];
        System.arraycopy(a, 0, b, 0, n);
        java.util.Arrays.sort(b);
        return n % 2 == 1 ? b[n / 2] : 0.5 * (b[n / 2 - 1] + b[n / 2]);
    }

    public double getVolts() {
        return volts;
    }

    public double getTarget() {
        return target;
    }

    public String getStage() {
        return stage.name();
    }

    public String getStatus() {
        return status;
    }

    public boolean isDone() {
        return stage == Stage.DONE;
    }

    public boolean isCalibrationStop() {
        return stage == Stage.CALIBRATED;
    }

    public boolean isFaulted() {
        return stage == Stage.FAULT;
    }

    public List<String> getHistory() {
        return history;
    }

    public Map<String, Double> getResults() {
        return results;
    }

    public double[] getKnobs() {
        return knobs.clone();
    }

    public double[] getStartKnobs() {
        return startKnobs.clone();
    }

    public double getGain() {
        return gain;
    }

    public double getKinetic() {
        return kinetic;
    }

    public double getBreakaway() {
        return breakaway;
    }

    public TurretController getController() {
        return controller;
    }
}
