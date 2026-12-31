package org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent;

import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.Flywheel;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelModel;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelPIDVSCoefficients;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.function.DoubleSupplier;

//MOTORS -> STEPS (identify) -> HOLDS (load) -> CHECK (step with the new gains). Speeds are wheel ticks/s, all judged from counts
public final class WheelTuneEngine {

    public enum Stage {
        MOTORS, STEPS, HOLDS, CHECK, DONE, FAILED
    }


    //motors
    //full power at once: the real wheel has a lot of friction and a motor alone has half its push at 1:2 (Pranav 12-29)
    private static final double SOLO_POWER = 1, SOLO_SECONDS = 1.5, SOLO_LEAST_SECONDS = 0.35, SOLO_ENOUGH = 50, SOLO_COAST_SECONDS = 0.6;
    //a motor drawing this is powered: if the wheel stands still it is held, not unplugged
    private static final double POWERED_AMPS = 1.5;
    private static final double MOVED = 20, DISAGREE_SHARE = 0.15, COUNTS_DISAGREE_SHARE = 0.03;
    private static final double STOPPED = 20, STOP_WAIT_SECONDS = 45, RETRY_STOP_WAIT_SECONDS = 120;
    private static final double LEAST_BATTERY = 11.8, LOADED_BATTERY = 9.5;
    private double lowestVolts = 99;
    //the battery's volts at full power, at the fastest it went (it sags less there)
    private double pushSpeed = 1200, pushVolts = Double.NaN;
    //guards
    private static final double STALL_POWER = 0.3, STALL_SPEED = 40, STALL_SECONDS = 1, STALL_ASK_SECONDS = 0.25;
    private static final double DEAD_STILL = 15, DEAD_OTHER = 300, DEAD_SECONDS = 0.3;
    //steps: power, speed it ends at (NaN = runs for its time), most seconds
    private static final double[][] PLAN = {
            {1, 600, 2.0}, {0, 350, 1.5}, {0.60, 1200, 2.0}, {0, 700, 1.5}, {1, 1800, 4}, {0, 1300, 2.0},
            {0, Double.NaN, 1.6}, {0, Double.NaN, 2.4}, {1, 1800, 2.5}, {0, Double.NaN, 1.5}
    };
    private static final double RECORD_SPACING = 0.01, STILL_SECONDS = 0.2;
    private static final int FIT_SEGMENT = 5, OPEN_HIGH = 6, OPEN_LOW = 7, LAST_SEGMENT = 9;
    private static final double OPEN_HIGH_SPEED = 1500, OPEN_LOW_SPEED = 1000;
    private static final double NEVER_ABOVE = 1950, LOOK_AHEAD = 0.1, SPEED_WINDOW = 0.1, SLOPE_SPAN = 0.2;
    //settling is judged over a longer stretch: one motor count is 20 ticks/s over 0.1 s, as much as the band
    private static final double SETTLE_WINDOW = 0.2;
    //each second foreseen with the drag the one before showed, as the observer does in a match: drag wanders 0.25 V within seconds,
    //~50 ticks/s, so 8 s open loop can't be foreseen by any model (2028-06-29 17:53)
    private static final double MOST_HELD_OUT = 35, MOST_HELD_OUT_LOAD = 1.0, DRAG_SHARE = 0.25, LEAST_PEAK = 1200;
    private static final double MOST_FIT_SECONDS = 15;
    //holds
    private static final int MOST_HOLDS = 5;
    private static final double HOLD_BAND = 25, HOLD_SETTLE_SECONDS = 0.6, HOLD_AVERAGE_SECONDS = 1, HOLD_TIMEOUT_SECONDS = 8, MOST_COAST_SECONDS = 40, MOST_HOLD_SPEED = 1850;
    private static final double MOST_HOLD_ERROR = 0.35, MOST_LOAD = 1.0;
    private static final double LEAST_KS = -0.3, MOST_KS = 3, MOST_DRAG = 9;
    //check
    //finding out that it catches uses one up, and a try full of catches says nothing
    private static final int CHECK_TRIES = 3, FIT_TRIES = 3, ROUGH_FIT_TRIES = 5;
    private static final double MOST_CHECK_OFF = 0.5, KP_SOFTER = 0.7, SETTLE_SLACK = 0.5;
    private static final double SETTLE_BAND = 20, SETTLE_STAY = 0.4, CHECK_HOLD_SECONDS = 1, CHECK_TIMEOUT_SECONDS = 8;
    private static final double MOST_OVERSHOOT = 40, MOST_SETTLE = 1.0, MOST_HOLD_RMS = 15, MOST_SHAKE = 0.9;

    public Stage stage = Stage.MOTORS;
    public String status = "waiting for the wheel to be still", failure = "";
    public final List<String> history = new ArrayList<>();
    public FlywheelModel model;
    public FlywheelPIDVSCoefficients gains;
    public boolean valid;
    //the wheel catches or its drag jumps (worn belts, Pranav 12-29: "i still want it all to work"): everything is judged by what is
    //typical, with wider limits. Motors, encoders and directions are judged as strictly as ever
    public boolean rough;
    private static final double ROUGH_HELD_OUT = 60, ROUGH_DRAG_SHARE = 0.5, ROUGH_HOLD_SHARE = 0.25;
    private static final double ROUGH_OVERSHOOT = 80, ROUGH_HOLD_RMS = 45, ROUGH_SHAKE = 1.5, ROUGH_AVERAGE_SECONDS = 2, REACHED = 60;
    private static final int ALONE_TRIES = 4;
    private static final double ALONE_FROM = 1500, ALONE_WEAK = 0.5;
    private int aloneTries;
    //what a rough wheel can really hold, NaN = the whole table
    private double topSpeed = Double.NaN;
    private static final double LEAST_TOP = 1200, TOP_ROOM = 80;

    //too much drag for the table's top: tune up to what it reaches
    private boolean lowerTop(double reached) {

        double top = reached - TOP_ROOM;
        if (!rough || !(top >= LEAST_TOP) || !(top < high - 10)) return false;
        topSpeed = top;
        high = top;
        low = Math.min(low, top - 150);
        for (int k = 0; k < MOST_HOLDS; k++) holdSpeeds[k] = low + (high - low) * k / (MOST_HOLDS - 1);
        note(String.format(Locale.US, "the drag won't let it go faster than about %.0f ticks/s: tuning %.0f to %.0f", reached, low, high));
        return true;
    }

    private double inBandFor, lastCheck;
    //a silent encoder is a failure unless this is on
    public boolean allowOneEncoder;
    //each motor's current, only read in MOTORS; null = not known
    public DoubleSupplier amps1, amps2;

    private final Flywheel flywheel;
    private final FlywheelModel start;
    private final FlywheelIdentifier identifier = new FlywheelIdentifier();
    private final double[] holdSpeeds;
    private double low, high;

    //recent counts and speeds
    private static final int RING = 256;
    private final double[] rt = new double[RING], r1 = new double[RING], r2 = new double[RING], rv = new double[RING];
    private int head = -1, filled;
    private double now, speed, speed1, speed2, slope;
    private boolean use1 = true, use2 = true;
    //an encoder died mid run: it finishes on the other one, then fails with this
    private String died = "";

    private double phaseStart = Double.NaN;
    private int phase;
    private double stallSince = Double.NaN, deadSince = Double.NaN;

    //motors
    private int run;
    private double start1, start2;
    private final double[][] moved = new double[3][2];
    private final double[] amps = {Double.NaN, Double.NaN};

    //steps
    private int segment, tries, fitting, askedSegment = -1;
    private double segmentStart, fitStart, zeroCount, zero1, zero2, peak, openFrom, openTo, heldOutLoad;
    private double fitRms = Double.NaN, heldOutRms = Double.NaN;
    private FlywheelModel fitted, foresaw, lastTry;
    private boolean cut;
    private double recordedAt, recordedPower;

    //holds
    private int hold, holdRounds;
    private double loadFolded;
    private double holdTimeout, nearSince, averageFrom, averageCount, averageSpeed, sumVolts;
    private int samples;
    private final double[] holdW = new double[MOST_HOLDS], holdV = new double[MOST_HOLDS];
    private double loadVolts = Double.NaN, holdError = Double.NaN;

    //check
    private int attempt;
    private double kpScale, mostSettle, checkTimeout;
    private double stepStart, inBandSince, settledAt, overshoot, sumSquare, sumV, sumVV;
    private double upOff, aloneSpeed, sumError, upSpeed;
    private boolean upFull;
    private boolean slowEnough;
    private String changed = "";
    private final double[] alone = new double[2];
    private double aloneSince, coastRate, coastSpeed;
    private double upOvershoot = Double.NaN, upSettle = Double.NaN, upRms, upShake;
    private double stepOvershoot = Double.NaN, stepSettle = Double.NaN, holdRms = Double.NaN, voltsShake = Double.NaN;

    public WheelTuneEngine(Flywheel flywheel, FlywheelModel start, double[] tableSpeeds) {

        this.flywheel = flywheel;
        this.start = start.copy();
        model = start.copy();
        gains = gainsFor(model, 1);

        double[] sorted = tableSpeeds.clone();
        Arrays.sort(sorted);
        double top = Math.min(sorted[sorted.length - 1], MOST_HOLD_SPEED);
        double bottom = Math.min(sorted[0], top);
        if (top - bottom < 100) bottom = top - 200;
        low = bottom;
        high = top;
        holdSpeeds = new double[MOST_HOLDS];
        for (int k = 0; k < MOST_HOLDS; k++) holdSpeeds[k] = bottom + (top - bottom) * k / (MOST_HOLDS - 1);
    }

    public void update(double time) {

        now = time;
        flywheel.setFeeding(false);
        if (stage == Stage.DONE || stage == Stage.FAILED) {

            off();
            flywheel.update();
            return;
        }
        if (Double.isNaN(phaseStart)) {

            phaseStart = now;
            flywheel.runMotor(Flywheel.RunningMotor.DISABLE);
        }
        flywheel.update();
        read();
        if (guard()) return;

        if (stage == Stage.MOTORS) motors();
        else if (stage == Stage.STEPS) steps();
        else if (stage == Stage.HOLDS) holds();
        else check();
    }

    private void read() {

        double t = flywheel.getCountTime();
        if (filled > 0 && t <= rt[head]) return;
        head = (head + 1) % RING;
        if (filled < RING) filled++;
        rt[head] = t;
        r1[head] = flywheel.getFirstCount();
        r2[head] = flywheel.getSecondCount();
        speed1 = slopeOf(r1, SPEED_WINDOW);
        speed2 = slopeOf(r2, SPEED_WINDOW);
        speed = both(speed1, speed2);
        rv[head] = speed;

        slope = 0;
        for (int k = 1; k < filled; k++) {

            int i = (head - k + RING) % RING;
            if (rt[head] - rt[i] >= SLOPE_SPAN) {

                slope = (speed - rv[i]) / (rt[head] - rt[i]);
                break;
            }
        }
    }

    private double both(double first, double second) {
        return use1 && use2 ? (first + second) / 2 : use1 ? first : second;
    }

    private double speedOver(double window) {
        return both(slopeOf(r1, window), slopeOf(r2, window));
    }

    //least squares slope of the last `window` seconds, so one late timestamp doesn't throw it
    private double slopeOf(double[] y, double window) {

        double newest = rt[head];
        double n = 0, st = 0, sy = 0, stt = 0, sty = 0;
        for (int k = 0; k < filled; k++) {

            int i = (head - k + RING) % RING;
            double x = rt[i] - newest, value = y[i] - y[head];
            n++;
            st += x;
            sy += value;
            stt += x * x;
            sty += x * value;
            if (-x >= window) break;
        }
        double bottom = n * stt - st * st;
        return bottom > 1e-12 ? (n * sty - st * sy) / bottom : 0;
    }

    //as fast as full power gets this wheel on this battery, NaN = not known
    public double reach() {

        if (!(pushVolts > 0)) return Double.NaN;
        double w = 0;
        while (w < FlywheelConstants.FLYWHEEL_MAX_SPEED && model.acceleration(w, 1, pushVolts, loadVolts == loadVolts ? loadVolts : 0) > 0) w += 5; //exact ok: NaN test
        return w;
    }

    //"" when it can do the whole table
    public String shortOf(List<Double> distances, List<Double> speeds) {

        double reach = reach();
        StringBuilder far = new StringBuilder();
        double[] d = ShotTuneEngine.wholeTable(distances), v = ShotTuneEngine.wholeSpeeds(distances, speeds);
        for (int k = 0; k < d.length; k++) if (v[k] > reach) far.append(far.length() == 0 ? "" : ", ").append(String.format(Locale.US, "%.0f in (%.0f)", d[k], v[k]));
        return far.length() == 0 ? "" : String.format(Locale.US, "TOO SLOW FOR: %s. On this battery full power gives about %.0f. A fuller battery or freer belts help", far, reach);
    }

    private boolean guard() {

        double power = flywheel.getMotorPower();
        lowestVolts = Math.min(lowestVolts, flywheel.getFilteredVolts());
        if (power >= 0.98 && speed > pushSpeed) {

            pushSpeed = speed;
            pushVolts = flywheel.getFilteredVolts();
        }
        int before = (head - 1 + RING) % RING;
        if (filled > 1 && Math.max(Math.abs(r1[head] - r1[before]), Math.abs(r2[head] - r2[before])) > 100 + 3000 * (rt[head] - rt[before])) {

            fail("an encoder count jumped: the hub restarted (brownout) or a cable came loose. Put in a fresh battery, check the hub's power cable, then run again");
            return true;
        }
        if (flywheel.isOverspeed() || Math.abs(speed) > FlywheelConstants.FLYWHEEL_MAX_SPEED) {

            if (Math.abs(Math.abs(speed1) - Math.abs(speed2)) > 500) fail("one motor ran away from the other: a belt is off, snapped or slipping on motor " + (Math.abs(speed1) > Math.abs(speed2) ? "1 ('shooter')" : "2 ('shooter2')") + ". Fix the belt, then run again");
            else fail("the wheel went over " + (int) FlywheelConstants.FLYWHEEL_MAX_SPEED + " ticks/s. Check both encoder cables and FLYWHEEL_MOTOR_TO_WHEEL, then run again");
            return true;
        }
        if (stage == Stage.MOTORS) return false;
        if (stage == Stage.STEPS && phase == 1 && power > 0.9 && askedSegment != segment && now - segmentStart > 0.6) {

            askedSegment = segment;
            String lost = unpowered();
            if (!lost.isEmpty()) {

                fail(lost);
                return true;
            }
        }

        if (use1 && use2) {

            boolean firstStill = Math.abs(speed1) < DEAD_STILL && Math.abs(speed2) > DEAD_OTHER;
            boolean secondStill = Math.abs(speed2) < DEAD_STILL && Math.abs(speed1) > DEAD_OTHER;
            if (!firstStill && !secondStill) deadSince = Double.NaN;
            else if (Double.isNaN(deadSince)) deadSince = now;
            else if (now - deadSince >= DEAD_SECONDS) {

                goOnWithOne(firstStill ? 1 : 2);
                return true;
            }
        }

        String lost;
        if (power < STALL_POWER || speed >= STALL_SPEED) stallSince = Double.NaN;
        else if (Double.isNaN(stallSince)) stallSince = now;
        else if (now - stallSince >= STALL_ASK_SECONDS && !(lost = unpowered()).isEmpty()) {

            //before the flywheel gives up on a wheel that doesn't turn and switches off (0.5 s)
            fail(lost);
            return true;
        }
        else if (now - stallSince >= STALL_SECONDS) {

            fail("pushed but the wheel reads under " + (int) STALL_SPEED + " ticks/s: it is jammed, or both encoder cables came off. Check it spins free by hand and both cables, then run again");
            return true;
        }
        return false;
    }

    //whatever was being measured starts over on the good encoder
    private void goOnWithOne(int dead) {

        died = "encoder " + dead + " (" + (dead == 1 ? "shooter" : "shooter2") + ") stopped counting in the middle of the run. Reseat its encoder cable at the motor and at the hub, then run again";
        note(died + ". Finishing on the other one, this run won't be used");
        use1 = dead != 1;
        use2 = dead != 2;
        deadSince = Double.NaN;
        if (stage == Stage.STEPS) {

            open(0, 0);
            beginSteps();
        }
        else if (stage == Stage.HOLDS) beginHold();
        else beginAttempt();
    }

    //for the driver, "" when both count
    public String encoderLine() {
        return use1 && use2 ? "" : "FLYWHEEL: " + (use1 ? "shooter2" : "shooter") + " encoder not reading, check its cable";
    }

    private void open(double power1, double power2) {
        flywheel.setPowers(power1, power2);
    }

    private void off() {

        flywheel.setVelocity(0, true);
        flywheel.runMotor(Flywheel.RunningMotor.DISABLE);
        flywheel.setPowers(0, 0);
    }

    //a motor whose power lead came off draws nothing while the other one does. "" = both fine, or too little current to tell
    private String unpowered() {

        if (amps1 == null || amps2 == null || flywheel.getMotorPower() < STALL_POWER) return "";
        //one motor at a time (4, 6): the other one is off on purpose
        if (stage == Stage.CHECK && (phase == 4 || phase == 6)) return "";
        double a = 0, b = 0;
        //twice: a read that fails says 0
        for (int k = 0; k < 2; k++) {

            a = Math.max(a, amps1.getAsDouble());
            b = Math.max(b, amps2.getAsDouble());
            if (!(Math.max(a, b) >= POWERED_AMPS) || !(Math.min(a, b) < 0.25 * Math.max(a, b))) return "";
        }
        return String.format(Locale.US, "motor %d ('%s') gets no power (%.1f A, the other one %.1f A): check its power cable and connector, run again", a < b ? 1 : 2, a < b ? "shooter" : "shooter2", Math.min(a, b), Math.max(a, b));
    }

    private double base1, base2;

    private void countFromHere() {

        base1 = r1[head];
        base2 = r2[head];
    }

    //"" while both encoders tell the same turns
    private String countsDisagree() {

        double a = r1[head] - base1, b = r2[head] - base2;
        if (!use1 || !use2 || Math.max(a, b) < 1000 || Math.abs(a - b) <= COUNTS_DISAGREE_SHARE * Math.max(a, b)) return "";
        return String.format(Locale.US, "the encoders counted %.0f and %.0f over the same spin: encoder %d ('%s') loses counts, or a belt skips teeth. Check its encoder cable and both belts, then run again", a, b, a < b ? 1 : 2, a < b ? "shooter" : "shooter2");
    }

    //true = failed. Compared again and again: a late slip doesn't show in the count of the whole run
    private boolean countsFail() {

        String loose = countsDisagree();
        countFromHere();
        if (loose.isEmpty()) return false;
        fail(loose);
        return true;
    }

    private String trueReason(String reason) {

        if (stage == Stage.MOTORS || !died.isEmpty()) return reason;
        String found = unpowered();
        if (found.isEmpty() && (stage == Stage.HOLDS || stage == Stage.CHECK)) found = countsDisagree();
        if (found.isEmpty() && lowestVolts < LOADED_BATTERY) found = String.format(Locale.US, "the battery fell to %.1f V: put in a charged one and check its plug, run again", lowestVolts);
        return found.isEmpty() || found.equals(reason) ? reason : found + " (it showed as: " + reason + ")";
    }

    private void fail(String symptom) {

        String reason = trueReason(symptom);
        String why = died.isEmpty() || reason.equals(died) ? reason : died + " (and then: " + reason + ")";
        failure = why;
        status = "FAILED: " + why;
        history.add(stage + " failed: " + why);
        stage = Stage.FAILED;
        valid = false;
        off();
    }

    private void note(String text) {
        history.add(text);
    }

    private void phase(int next) {

        phase = next;
        phaseStart = now;
        slowEnough = false;
    }

    private boolean still() {
        return now - phaseStart >= 0.3 && Math.abs(slopeOf(r1, 0.2)) < STOPPED && Math.abs(slopeOf(r2, 0.2)) < STOPPED;
    }

    private boolean stopTimedOut() {

        //a retry starts from a fast wheel, which can only coast
        double most = tries > 0 || !died.isEmpty() ? RETRY_STOP_WAIT_SECONDS : STOP_WAIT_SECONDS;
        if (now - phaseStart < most) return false;
        fail("the wheel is still turning after " + (int) most + " s of waiting. Let it stop, then run again");
        return true;
    }

    //phase 0 wait for still, 1 drive, 2 coast, 3 wait for the driver's answer
    private void motors() {

        if (phase == 0) {

            open(0, 0);
            if (!still()) {

                stopTimedOut();
                return;
            }
            double volts = flywheel.getFilteredVolts();
            if (run == 0 && volts < LEAST_BATTERY) {

                fail(String.format(Locale.US, "the battery is only %.1f V with nothing running. Put in a charged one (over 12.5 V), then run again", volts));
                return;
            }
            start1 = r1[head];
            start2 = r2[head];
            if (run == 2) amps[0] = amps[1] = Double.NaN;
            phase(1);
            status = run == 2 ? "testing both motors" : "testing motor " + (run + 1) + " alone";
        }
        else if (phase == 1) {

            double t = now - phaseStart;
            double far = Math.max(Math.abs(r1[head] - start1), Math.abs(r2[head] - start2));
            if (t >= SOLO_SECONDS || t >= SOLO_LEAST_SECONDS && far >= SOLO_ENOUGH) {

                open(0, 0);
                phase(2);
                return;
            }
            open(run != 1 ? SOLO_POWER : 0, run != 0 ? SOLO_POWER : 0);
            if (run != 1 && amps1 != null) amps[0] = most(amps[0], amps1.getAsDouble());
            if (run != 0 && amps2 != null) amps[1] = most(amps[1], amps2.getAsDouble());
        }
        else if (phase == 2) {

            open(0, 0);
            if (now - phaseStart < SOLO_COAST_SECONDS) return;
            moved[run][0] = r1[head] - start1;
            moved[run][1] = r2[head] - start2;
            note(String.format(Locale.US, "%s: encoder 1 moved %.0f, encoder 2 moved %.0f, most current %.1f / %.1f A", run == 2 ? "both motors" : "motor " + (run + 1) + " alone", moved[run][0], moved[run][1], amps[0], amps[1]));
            //one motor alone says too little to blame anything
            if (run == 1) judgeSolos();
            else if (run == 2) judgeBoth();
            if (stage == Stage.FAILED) return;
            run++;
            if (run < 3) {

                phase(0);
                status = "waiting for the wheel to stop";
            }
            else beginSteps();
        }
        else open(0, 0);
    }

    private static double most(double a, double b) {
        return a != a ? b : Math.max(a, b); //exact ok: NaN test
    }

    private boolean powered(int motor) {
        return amps[motor] >= POWERED_AMPS;
    }

    //own = a motor's encoder under its own power, cross = the other encoder, turned through the wheel and both belts
    private void judgeSolos() {

        double own1 = moved[0][0], cross1 = moved[0][1], cross2 = moved[1][0], own2 = moved[1][1];
        boolean one = Math.abs(own1) >= MOVED || Math.abs(cross1) >= MOVED, two = Math.abs(own2) >= MOVED || Math.abs(cross2) >= MOVED;
        boolean silent1 = Math.abs(own1) < MOVED && Math.abs(cross2) < MOVED, silent2 = Math.abs(own2) < MOVED && Math.abs(cross1) < MOVED;

        //powered but too weak alone to start this wheel (1:2 halves a motor's push): both together decide
        if (one != two && powered(one ? 1 : 0) || !one && !two && powered(0) && powered(1)) {

            note("a motor alone could not start the wheel, though it draws current: trying both together");
            return;
        }
        if (!one && !two && (powered(0) || powered(1))) fail("motor " + (powered(0) ? 2 : 1) + " gets no power, and the other one can't start this wheel alone: check the power cable and connector of '" + (powered(0) ? "shooter2" : "shooter") + "', run again");
        else if (!one && !two) fail("the wheel did not move with either motor: it is jammed or stuck, or both motors have no power, or both encoder cables are off. Turn it by hand, then check both motors' power and encoder cables");
        else if (!one && silent1) fail("motor 1 drives nothing and its encoder never counts: 'shooter' is unplugged, on another port or named wrong in the config. Check its power and encoder cables");
        else if (!two && silent2) fail("motor 2 drives nothing and its encoder never counts: 'shooter2' is unplugged, on another port or named wrong in the config. Check its power and encoder cables");
        else if (!one) fail("motor 1 drives nothing, or far less than motor 2. Check the power cable and connector of 'shooter', its belt and its config name");
        else if (!two) fail("motor 2 drives nothing, or far less than motor 1. Check the power cable and connector of 'shooter2', its belt and its config name");
        else if (own1 <= -MOVED && own2 <= -MOVED && cross1 <= -MOVED && cross2 <= -MOVED) fail("both motors run backward (their encoders count down under power): the red/black power wires of BOTH motors are swapped. Fix them, then run again");
        else if (own1 <= -MOVED) fail(cross1 >= MOVED ? "encoder 1 counts backward though motor 1 turns the wheel the right way: its encoder cable is wired wrong. Swap that cable, then run again" : "motor 1 runs backward: its red/black power wires are swapped. Fix them, then run again");
        else if (own2 <= -MOVED) fail(cross2 >= MOVED ? "encoder 2 counts backward though motor 2 turns the wheel the right way: its encoder cable is wired wrong. Swap that cable, then run again" : "motor 2 pushes the wheel backward, against motor 1: flip FLYWHEEL_MOTOR_2_DIRECTION in FlywheelConstants (or its red/black power wires), build, run again");
        else if (cross1 <= -MOVED || cross2 <= -MOVED) fail("the motors push against each other. If motor 1 alone turned the wheel the right way (balls OUT), flip FLYWHEEL_MOTOR_2_DIRECTION in FlywheelConstants, else flip FLYWHEEL_MOTOR_DIRECTION. Build, run again");
        else if (silent1) silent(1);
        else if (silent2) silent(2);
        else if (Math.abs(cross1) < MOVED && Math.abs(cross2) < MOVED) fail("the two motors don't turn each other: a belt is off or slipping. Check both belts");
        else if (Math.abs(own1) < MOVED || Math.abs(cross2) < MOVED) fail("encoder 1 counts only some of the time. Reseat the encoder cable of 'shooter', then run again");
        else if (Math.abs(own2) < MOVED || Math.abs(cross1) < MOVED) fail("encoder 2 counts only some of the time. Reseat the encoder cable of 'shooter2', then run again");
    }

    private void silent(int encoder) {

        String what = "encoder " + encoder + " is silent though the wheel turns. Reseat the encoder cable of '" + (encoder == 1 ? "shooter" : "shooter2") + "' at the motor and at the hub";
        if (!allowOneEncoder) {

            fail(what + ", then run again (ALLOW_ONE_ENCODER on the dashboard tunes with one)");
            return;
        }
        use1 = encoder != 1;
        use2 = encoder != 2;
        note(what + ". ALLOW_ONE_ENCODER is on: going on with the other one, readings are coarser");
    }

    private void judgeBoth() {

        double a = moved[2][0], b = moved[2][1];
        if (use1 && use2 && a <= -MOVED && b <= -MOVED) fail("both motors run backward (their encoders count down under power): the red/black power wires of BOTH motors are swapped. Fix them, then run again");
        else if (use1 && use2 && Math.min(a, b) <= -MOVED && Math.max(a, b) >= MOVED) fail("encoder " + (a < b ? 1 : 2) + " counts backward: the encoder cable of '" + (a < b ? "shooter" : "shooter2") + "' is wired wrong. Swap that cable, then run again");
        else if (Math.max(use1 ? a : 0, use2 ? b : 0) < MOVED) {

            if (amps[0] == amps[0] && powered(0) != powered(1)) fail("motor " + (powered(0) ? 2 : 1) + " gets no power any more: check the power cable and connector of '" + (powered(0) ? "shooter2" : "shooter") + "', run again"); //exact ok: NaN test
            else if (powered(0) && powered(1)) fail(String.format(Locale.US, "both motors get power (%.0f A and %.0f A) but the wheel is stuck. Something holds it (ball, hood, belt too tight, rubbing), or, if it spins free by hand, they push against each other: flip FLYWHEEL_MOTOR_2_DIRECTION, or both turn it backward against the belts", amps[0], amps[1]));
            else fail("with both motors on the wheel barely turned. Check that it spins free and both belts");
        }
        else if (use1 && a < MOVED) silent(1);
        else if (use2 && b < MOVED) silent(2);
        else if (use1 && use2 && Math.abs(a - b) > DISAGREE_SHARE * Math.max(a, b)) fail("encoder " + (a < b ? 1 : 2) + " counted less than the other with both motors on. Reseat the encoder cable of '" + (a < b ? "shooter" : "shooter2") + "', and check that no belt slips");
    }

    private void beginSteps() {

        stage = Stage.STEPS;
        phase(0);
        status = "waiting for the wheel to stop";
    }

    private double count() {
        return both(r1[head], r2[head]) - zeroCount;
    }

    private void record() {

        //a fast loop would fill the identifier before the plan ends
        double power = flywheel.getMotorPower();
        if (identifier.size() > 0 && rt[head] - recordedAt < RECORD_SPACING && Math.abs(power - recordedPower) < 0.01) return;
        recordedAt = rt[head];
        recordedPower = power;
        identifier.add(rt[head], power, flywheel.getFilteredVolts(), count());
    }

    private void segment(int next) {

        segment = next;
        segmentStart = now;
        cut = false;
        if (next == OPEN_HIGH) openFrom = now;
    }

    private void beginFit(FlywheelModel from) {

        identifier.begin(from);
        fitStart = now;
    }

    //phase 0 wait for still, 1 the plan, 2 last fit
    private void steps() {

        if (phase == 0) {

            open(0, 0);
            if (still()) {

                identifier.clear();
                zeroCount = 0;
                zeroCount = count();
                zero1 = r1[head];
                zero2 = r2[head];
                fitting = 0;
                fitted = null;
                peak = 0;
                phase(1);
                status = "power steps " + (tries + 1);
                segment(0);
                open(0, 0);
                record();
            }
            else stopTimedOut();
            return;
        }

        peak = Math.max(peak, speed);
        if (fitting != 0) {

            if (identifier.step(3)) {

                if (!fitDone()) return;
            }
            else if (now - fitStart > MOST_FIT_SECONDS) {

                fail("the model fit did not finish in " + (int) MOST_FIT_SECONDS + " s. Run again");
                return;
            }
        }

        double power = 0;
        if (phase == 1) {

            double[] plan = PLAN[segment];
            double ahead = speed + slope * (LOOK_AHEAD + SPEED_WINDOW / 2);
            //a dying encoder halves the mean before it's noticed
            if (use1 && use2) ahead = Math.max(ahead, Math.max(speed1, speed2) - 60);
            double t = now - segmentStart;
            boolean done = t >= plan[2];
            //a moment of standing still first: the fit starts from it
            power = segment == 0 && t < STILL_SECONDS ? 0 : plan[0];
            if (segment == OPEN_HIGH || segment == OPEN_LOW) power = openPower(segment == OPEN_HIGH ? OPEN_HIGH_SPEED : OPEN_LOW_SPEED);
            if (!Double.isNaN(plan[1])) done |= plan[0] > 0 ? ahead >= plan[1] : ahead <= plan[1];
            if (power > 0 && ahead >= NEVER_ABOVE) cut = true;
            //fit once this long coast is in the data, and keep coasting until its volts are known
            if (segment == FIT_SEGMENT && fitted == null) {

                done &= identifier.size() >= 110 && now - phaseStart >= 4;

                if (done && fitting == 0) {

                    beginFit(start);
                    fitting = 1;
                }
                done = false;
            }
            if (done) {

                if (segment == OPEN_LOW) openTo = now;
                if (segment == LAST_SEGMENT) {

                    open(0, 0);
                    record();
                    phase(2);
                    status = "fitting the wheel";
                    beginFit(fitted);
                    fitting = 2;
                    return;
                }
                segment(segment + 1);
                return;
            }
            if (cut) power = 0;
        }
        open(power, power);
        record();
    }

    //limits that are about drag grow with it: a tenth of 5 V moves more than a tenth of 1 V
    private static double drag(FlywheelModel m) {
        return m.friction(FlywheelModel.REFERENCE_SPEED);
    }

    private double mostHoldError() {
        return Math.max(MOST_HOLD_ERROR, (rough ? ROUGH_HOLD_SHARE : 0.1) * drag(model));
    }

    private double dragShare() {
        return rough ? ROUGH_DRAG_SHARE : DRAG_SHARE;
    }

    private void goRough(String where) {

        rough = true;
        identifier.rough = true;
        lastTry = null;
        note("the wheel catches or its drag jumps (" + where + "): judging by what is typical from here on");
    }

    private double openPower(double target) {

        double volts = flywheel.getFilteredVolts();
        return volts > 1 ? Math.max(0, Math.min(0.9, fitted.holdVolts(target, 0) / volts)) : 0;
    }

    //false = the stage moved on (retry, fail, holds)
    private boolean fitDone() {

        int which = fitting;
        fitting = 0;
        FlywheelModel m = identifier.ok() ? identifier.model() : null;
        if (which == 1) {

            if (m == null || !m.usable()) return refuse("first fit: " + identifier.status);
            fitted = m.copy();
            note(String.format(Locale.US, "first fit: %s, rms %.1f", fitted.describe(), identifier.rms));
            return true;
        }
        if (m == null || !m.usable()) return refuse("fit: " + identifier.status);
        //how well the first fit foresaw the open-loop part
        foresaw = fitted;
        if (lastTry != null) {

            //the second try is all new to the first try's fit, so that one has to foresee it
            foresaw = lastTry;
            openFrom = Double.NEGATIVE_INFINITY;
        }
        heldOutRms = identifier.foresee(foresaw, openFrom, openTo);
        heldOutLoad = identifier.foreseenLoad;
        fitted = m.copy();
        fitRms = identifier.rms;
        note(String.format(Locale.US, "fit: %s, rms %.1f, a second ahead %.1f, drag off by up to %.2f V, peak %.0f", fitted.describe(), fitRms, heldOutRms, heldOutLoad, peak));
        double turned1 = r1[head] - zero1, turned2 = r2[head] - zero2;
        if (use1 && use2 && Math.abs(turned1 - turned2) > COUNTS_DISAGREE_SHARE * Math.max(turned1, turned2)) {

            fail(String.format(Locale.US, "the encoders counted %.0f and %.0f over the same spin: a belt skips teeth or an encoder loses counts. Check both belts and encoder cables, then run again", turned1, turned2));
            return false;
        }
        lastTry = fitted;
        if (!(heldOutRms <= (rough ? ROUGH_HELD_OUT : MOST_HELD_OUT))) return refuse(String.format(Locale.US, "the model can't foresee the wheel a second ahead: %.0f ticks/s off (limit %.0f)", heldOutRms, rough ? ROUGH_HELD_OUT : MOST_HELD_OUT));
        if (!(Math.abs(heldOutLoad) <= Math.max(MOST_HELD_OUT_LOAD, dragShare() * drag(foresaw)))) return refuse(String.format(Locale.US, "the wheel's drag changed by %.1f V during the steps: something rubs or slips", heldOutLoad));
        if (!rough && !(peak >= LEAST_PEAK)) return refuse(String.format(Locale.US, "wheel only reached %.0f ticks/s: low battery or heavy drag", peak));
        beginHolds();
        return false;
    }

    private boolean refuse(String why) {

        open(0, 0);
        note("refused: " + why);
        tries++;
        if (!rough) goRough("the steps");
        if (tries >= (rough ? ROUGH_FIT_TRIES : FIT_TRIES)) fail("could not identify the wheel in " + tries + " tries (" + why + "). Use a fresh battery, check belts and both encoder cables, run again");
        else {

            phase(0);
            status = "refused, trying the steps once more";
        }
        return false;
    }

    private void beginHolds() {

        model = fitted.copy();
        if (use1 && use2 && !flywheel.getSpeedReader().isSecondPresent()) {

            fail("the hub's speeds of the two encoders never agreed though their counts do. Restart the robot, reseat both encoder cables, run again");
            return;
        }
        gains = gainsFor(model, 1);
        closed();
        countFromHere();
        stage = Stage.HOLDS;
        hold = 0;
        beginHold();
    }

    private static FlywheelPIDVSCoefficients gainsFor(FlywheelModel m, double kpScale) {

        FlywheelPIDVSCoefficients c = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS;
        double a = m.accelPerVolt;
        return new FlywheelPIDVSCoefficients(15.8 / a * kpScale, 10.5 / a * kpScale, c.kiFar, c.kiClose, 0.041 / a, m.kv, m.ks, c.ksSignWidth, c.iSwitch, c.pSwitch, c.kISmash, c.minP, 8, c.minI, c.maxI, c.minD, c.maxD);
    }

    private void closed() {

        flywheel.setVelocityPIDVSCoefficients(gains);
        flywheel.setModel(model);
        flywheel.runMotor(Flywheel.RunningMotor.ENABLE);
    }

    private void beginHold() {

        phase(0);
        nearSince = Double.NaN;
        holdTimeout = HOLD_TIMEOUT_SECONDS + coastSeconds(speed, holdSpeeds[hold]);
        flywheel.setVelocity(holdSpeeds[hold], true);
        status = "holding " + (int) holdSpeeds[hold] + " (" + (hold + 1) + " of " + MOST_HOLDS + ")";
    }

    //phase 0 settling, 1 averaging
    private void holds() {

        double target = holdSpeeds[hold];
        double mean = speedOver(0.3);
        //a catch throws it out of the band for a moment: on a rough wheel being there once is enough, the average takes catches along
        boolean near = Math.abs(mean - target) <= (rough ? phase == 1 ? 1e9 : REACHED : HOLD_BAND);
        if (flywheel.getMotorPower() <= 0 && (phase == 0 || !rough)) near = false;
        if (phase == 0) {

            if (!near) nearSince = Double.NaN;
            else if (Double.isNaN(nearSince)) nearSince = now;
            else if (now - nearSince >= HOLD_SETTLE_SECONDS) {

                phase = 1;
                averageFrom = now;
                averageCount = count();
                averageSpeed = mean;
                sumVolts = 0;
                samples = 0;
            }
        }
        else {

            sumVolts += flywheel.getMotorPower() * flywheel.getFilteredVolts();
            samples++;
            if (!near) {

                phase = 0;
                nearSince = Double.NaN;
            }
            else if (now - averageFrom >= (rough ? ROUGH_AVERAGE_SECONDS : HOLD_AVERAGE_SECONDS)) {

                holdW[hold] = (count() - averageCount) / (now - averageFrom);
                //the volts that would have held it dead still: 20 ticks/s of drift over the second is 0.3 V on a heavy wheel
                double drift = (mean - averageSpeed) / (now - averageFrom);
                holdV[hold] = sumVolts / samples + model.holdVolts(holdW[hold], 0) - voltsFor(holdW[hold], drift);
                note(String.format(Locale.US, "hold %.0f: read %.0f at %.2f V (sent %.2f, drifting %.0f ticks/s^2)", target, holdW[hold], holdV[hold], sumVolts / samples, drift));
                hold++;
                String lost = unpowered();
                if (!lost.isEmpty()) {

                    fail(lost);
                    return;
                }
                if (hold < MOST_HOLDS) beginHold();
                else judgeHolds();
                return;
            }
        }
        if (now - phaseStart >= holdTimeout && !rough) {

            goRough("holding " + (int) target);
            beginHold();
        }
        else if (now - phaseStart >= holdTimeout && mean < target && lowerTop(mean)) {

            hold = 0;
            beginHold();
        }
        else if (now - phaseStart >= holdTimeout) fail(String.format(Locale.US, "can't hold %.0f ticks/s (reads %.0f after %.0f s). Check the battery and that nothing rubs the wheel, run again", target, mean, holdTimeout));
    }

    //it can only coast down, and a free heavy wheel takes its time
    private double coastSeconds(double from, double to) {

        double w = from, t = 0;
        while (w > to && t < MOST_COAST_SECONDS) {

            w -= 0.05 * Math.max(5, -model.acceleration(w, 0, 0, 0));
            t += 0.05;
        }
        return 1.3 * t;
    }

    private double voltsFor(double w, double accel) {

        double drive = Math.max(0.02, model.friction(w) + accel / model.accelPerVolt) / model.softness;
        return model.kv * w + model.ks + model.softness * (drive > 20 ? drive : Math.log(Math.expm1(drive)));
    }

    private double worstHold(FlywheelModel m, double load) {

        double worst = 0;
        for (int k = 0; k < MOST_HOLDS; k++) worst = Math.max(worst, Math.abs(holdV[k] - m.holdVolts(holdW[k], load)));
        return worst;
    }

    private void judgeHolds() {

        double sum = 0;
        for (int k = 0; k < MOST_HOLDS; k++) sum += holdV[k] - model.holdVolts(holdW[k], 0);
        loadVolts = sum / MOST_HOLDS;
        holdError = worstHold(model, loadVolts);
        if (holdError > mostHoldError() || Math.abs(loadVolts) > Math.max(MOST_LOAD, dragShare() * drag(model))) {

            FlywheelModel m = refitFriction();
            double worst = worstHold(m, 0);
            note(String.format(Locale.US, "feedforward off by %.2f V (load %.2f V); refit friction to the holds: %.2f V", holdError, loadVolts, worst));
            if (worst > mostHoldError() && holdRounds == 0) {

                note("measuring the holds once more");
                holdRounds++;
                hold = 0;
                beginHold();
                return;
            }
            if (worst > mostHoldError() && !rough) {

                goRough("the holds");
                hold = 0;
                beginHold();
                return;
            }
            if (worst > mostHoldError()) {

                fail(String.format(Locale.US, "the model is %.2f V off at the hold speeds. Fresh battery, check nothing changed on the wheel, run again", worst));
                return;
            }
            model = m;
            loadVolts = 0;
            holdError = worst;
        }
        //the warm wheel's drag goes into ks so a match starts there; the pull refuses a ks outside these
        double ks = Math.max(LEAST_KS, Math.min(MOST_KS, model.ks + loadVolts));
        note(String.format(Locale.US, "load %.2f V, feedforward within %.2f V, ks %.2f -> %.2f", loadVolts, holdError, model.ks, ks));
        loadFolded = ks - model.ks;
        loadVolts -= loadFolded;
        model.ks = ks;
        if (drag(model) > MOST_DRAG) {

            fail(String.format(Locale.US, "the wheel drags far too much (%.1f V at 1500 ticks/s). Check bearings, belts and that nothing rubs, run again", drag(model)));
            return;
        }
        if (countsFail()) return;
        stage = Stage.CHECK;
        attempt = 0;
        kpScale = 1;
        beginAttempt();
    }

    //friction volts each hold implies, then f0 and f1 (w/1500) by least squares, neither below 0
    private FlywheelModel refitFriction() {

        FlywheelModel m = model.copy();
        double n = MOST_HOLDS, sx = 0, sy = 0, sxx = 0, sxy = 0;
        for (int k = 0; k < MOST_HOLDS; k++) {

            double r = holdW[k] / FlywheelModel.REFERENCE_SPEED;
            double x = r;
            double f = m.softness * Math.log1p(Math.exp((holdV[k] - m.kv * holdW[k] - m.ks) / m.softness)) - m.f2 * r * r;
            sx += x;
            sy += f;
            sxx += x * x;
            sxy += x * f;
        }
        double bottom = n * sxx - sx * sx;
        double f1 = bottom > 1e-9 ? (n * sxy - sx * sy) / bottom : 0;
        double f0 = (sy - f1 * sx) / n;
        if (f1 < 0) {

            f1 = 0;
            f0 = Math.max(0, sy / n);
        }
        if (f0 < 0) {

            f0 = 0;
            f1 = Math.max(0, sxy / sxx);
        }
        m.f0 = f0;
        m.f1 = f1;
        return m;
    }

    private void beginAttempt() {

        gains = gainsFor(model, kpScale);
        closed();
        flywheel.setVelocity(low, true);
        phase(0);
        stepStart = now;
        checkTimeout = CHECK_TIMEOUT_SECONDS + 4 + coastSeconds(speed, low);
        inBandSince = Double.NaN;
        status = "step check " + (attempt + 1) + ": down to " + (int) low;
    }

    private void beginStep(int next, double target) {

        phase(next);
        flywheel.setVelocity(target, true);
        stepStart = now;
        checkTimeout = CHECK_TIMEOUT_SECONDS + coastSeconds(speed, target);
        inBandSince = settledAt = Double.NaN;
        inBandFor = 0;
        lastCheck = now;
        overshoot = sumSquare = sumError = sumV = sumVV = 0;
        samples = 0;
    }

    //phase 0 get to low, 1 step up, 2 step down
    private void check() {

        if (phase == 0) {

            if (Math.abs(speed - low) > (rough ? 80 : 40) || flywheel.getMotorPower() <= 0) inBandSince = Double.NaN;
            else if (Double.isNaN(inBandSince)) inBandSince = now;
            else if (now - inBandSince >= 0.3) {

                //a heavy wheel can't be quicker than full power makes it, whatever the gains
                mostSettle = Math.max(MOST_SETTLE, fullPowerSeconds() + SETTLE_SLACK);
                beginStep(1, high);
                status = "step check " + (attempt + 1) + ": up to " + (int) high;
                return;
            }
            if (now - stepStart > checkTimeout) fail(String.format(Locale.US, "can't get down to %.0f ticks/s (reads %.0f). Run again", low, speed));
            return;
        }

        if (phase == 5) {

            if (Math.abs(speed - high) < 100 || now - stepStart > 4) {

                flywheel.runMotor(Flywheel.RunningMotor.DISABLE);
                phase(3);
            }
            return;
        }

        if (phase >= 3) {

            //each motor alone again, at speed: one that lost its power lead since MOTORS pushes nothing
            //from below ALONE_FROM: a wheel with little drag is still that fast from before, and a dead motor would get the credit
            if (!slowEnough) {

                if (speed >= ALONE_FROM) {

                    open(0, 0);
                    if (now - phaseStart > RETRY_STOP_WAIT_SECONDS) fail(String.format(Locale.US, "the wheel won't slow under %.0f ticks/s with both motors off (reads %.0f). Run again", ALONE_FROM, speed));
                    return;
                }
                slowEnough = true;
                phaseStart = now;
            }
            //3 both off, 4 motor 1, 6 motor 2: what a motor adds to coasting, whatever the wheel drags now
            double t = now - phaseStart;
            open(phase == 4 ? 1 : 0, phase == 6 ? 1 : 0);
            if (t < 0.15) {

                aloneSpeed = speed;
                aloneSince = now;
            }
            if (t < 0.5 && !(t >= 0.3 && speed >= NEVER_ABOVE - 150)) return;
            double rate = (speed - aloneSpeed) / (now - aloneSince);
            if (phase == 3) {

                coastRate = rate;
                coastSpeed = aloneSpeed;
                phase(4);
                return;
            }
            int motor = phase == 4 ? 0 : 1;
            alone[motor] = (rate - coastRate * model.friction(aloneSpeed) / Math.max(0.05, model.friction(coastSpeed))) / model.accelPerVolt;
            if (phase == 4) {

                phase(6);
                return;
            }
            note(String.format(Locale.US, "alone, motor 1 adds %.1f V and motor 2 %.1f V to a coasting wheel (coasts at %.0f ticks/s^2)", alone[0], alone[1], coastRate));
            if (Math.min(alone[0], alone[1]) < ALONE_WEAK * Math.max(alone[0], alone[1]) || Math.max(alone[0], alone[1]) < 0.5) {

                //a catch slows it as much as a dead motor would, but not every time
                if (++aloneTries < ALONE_TRIES) {

                    closed();
                    beginStep(5, high);
                    return;
                }
                fail(Math.max(alone[0], alone[1]) < 0.5 ? "neither motor pushes the wheel any more: check the battery, both power cables and both belts, run again" : "motor " + (alone[0] < alone[1] ? 1 : 2) + " ('" + (alone[0] < alone[1] ? "shooter" : "shooter2") + "') pushes far less than the other one: check its power cable, connector and belt, run again");
                return;
            }
            if (!changed.isEmpty()) {

                fail(changed);
                return;
            }
            //the last look at its drag, by coasting: a belt that let go or a ball that got in since the check
            double extra = -coastRate / model.accelPerVolt - model.friction(coastSpeed + 0.175 * coastRate);
            if (Math.abs(extra) > Math.max(MOST_HELD_OUT_LOAD, dragShare() * drag(model))) {

                if (++aloneTries < ALONE_TRIES) {

                    closed();
                    beginStep(5, high);
                    return;
                }
                fail(String.format(Locale.US, "coasting, the wheel now drags %.1f V %s than a minute ago: something rubs or a belt let go. Check them, run again", Math.abs(extra), extra > 0 ? "more" : "less"));
                return;
            }
            if (countsFail()) return;
            stage = Stage.DONE;
            valid = true;
            status = "DONE";
            off();
            return;
        }
        double target = phase == 1 ? high : low;
        //one encoder reads twice as coarse
        double error = (use1 && use2 ? speed : speedOver(SETTLE_WINDOW)) - target;
        double settling = speedOver(SETTLE_WINDOW) - target;
        if (phase == 1) overshoot = Math.max(overshoot, error);

        if (Double.isNaN(settledAt)) {

            //rough: time in the band counts even if a catch interrupts it
            double sincelast = Math.min(0.1, now - lastCheck);
            lastCheck = now;
            boolean in = Math.abs(settling) <= (rough ? 2 * SETTLE_BAND : SETTLE_BAND) && (phase == 1 || flywheel.getMotorPower() > 0);
            if (!in && !rough) inBandFor = 0;
            else inBandFor += in ? sincelast : -Math.min(inBandFor, sincelast);
            if (inBandFor >= SETTLE_STAY) {

                settledAt = now - SETTLE_STAY;
                phaseStart = now;
            }
            if (now - stepStart > checkTimeout && phase == 1 && settling < 0 && lowerTop(target + settling)) {

                beginAttempt();
                return;
            }
            if (now - stepStart > checkTimeout) retry(String.format(Locale.US, "never settled at %.0f", target), true);
            return;
        }

        double volts = flywheel.getMotorPower() * flywheel.getFilteredVolts();
        sumSquare += error * error;
        sumError += error;
        sumV += volts;
        sumVV += volts * volts;
        samples++;
        if (now - phaseStart < CHECK_HOLD_SECONDS) return;

        double rms = Math.sqrt(sumSquare / samples);
        double shake = Math.sqrt(Math.max(0, sumVV / samples - sumV / samples * (sumV / samples)));
        if (phase == 1) {

            upOvershoot = overshoot;
            upSettle = settledAt - stepStart;
            upRms = rms;
            upShake = shake;
            upFull = sumV / samples >= 0.97 * flywheel.getFilteredVolts();
            upSpeed = high + sumError / samples;
            upOff = sumV / samples - model.holdVolts(high, 0);
            if (countsFail()) return;
            beginStep(2, low);
            status = "step check " + (attempt + 1) + ": down to " + (int) low;
            return;
        }

        double worstRms = Math.max(upRms, rms), worstShake = Math.max(upShake, shake);
        double off = (upOff + sumV / samples - model.holdVolts(low, 0)) / 2;
        if (Math.abs(off) > Math.max(MOST_CHECK_OFF, dragShare() * drag(model))) {

            //each motor alone first: that says whether it is one of them
            changed = String.format(Locale.US, "the wheel now needs %.1f V %s than a minute ago: something rubs, a belt moved or a motor lost power. Check them, run again", Math.abs(off), off > 0 ? "more" : "less");
            flywheel.runMotor(Flywheel.RunningMotor.DISABLE);
            phase(3);
            return;
        }
        String numbers = String.format(Locale.US, "overshoot %.0f, settle %.2f s, hold %.1f rms, volts shake %.2f", upOvershoot, upSettle, worstRms, worstShake);
        boolean calm = upOvershoot <= (rough ? ROUGH_OVERSHOOT : MOST_OVERSHOOT) && worstRms <= (rough ? ROUGH_HOLD_RMS : MOST_HOLD_RMS) && worstShake <= (rough ? ROUGH_SHAKE : MOST_SHAKE);
        if (calm && (rough || upSettle <= mostSettle)) {

            stepOvershoot = upOvershoot;
            stepSettle = upSettle;
            holdRms = worstRms;
            voltsShake = worstShake;
            note("step check passed: " + numbers);
            if (!died.isEmpty()) {

                fail(died);
                return;
            }
            flywheel.runMotor(Flywheel.RunningMotor.DISABLE);
            phase(3);
        }
        else retry(numbers, !calm);
    }

    private double fullPowerSeconds() {

        double w = low, t = 0, volts = Math.max(1, flywheel.getFilteredVolts() - 1);
        while (w < high && t < CHECK_TIMEOUT_SECONDS) {

            w += 0.01 * Math.max(1, model.acceleration(w, 1, volts, loadVolts));
            t += 0.01;
        }
        return t;
    }

    private void retry(String why, boolean softer) {

        note(String.format(Locale.US, "step check with kp x%.2f did not pass: %s", kpScale, why));
        if (upFull && lowerTop(upSpeed)) {

            attempt = 0;
            kpScale = 1;
            beginAttempt();
            return;
        }
        attempt++;
        if (softer) kpScale *= KP_SOFTER;
        if (attempt < CHECK_TRIES) beginAttempt();
        else if (!rough) {

            goRough("the step check");
            attempt = 0;
            kpScale = 1;
            beginAttempt();
        }
        else fail(String.format(Locale.US, "the step check never passed (%s; limits overshoot %.0f, settle %.1f s, hold %.0f, shake %.1f V). Fresh battery, check the belts, run again", why, rough ? ROUGH_OVERSHOOT : MOST_OVERSHOOT, mostSettle, rough ? ROUGH_HOLD_RMS : MOST_HOLD_RMS, rough ? ROUGH_SHAKE : MOST_SHAKE));
    }

    public Map<String, String> result() {

        Map<String, String> r = new LinkedHashMap<>();
        r.put("shooter", "two_motor_1_2");
        r.put("kind", "wheel");
        r.put("valid", String.valueOf(valid));
        r.put("failure", failure);
        r.put("accel_per_volt", number(model.accelPerVolt));
        r.put("kv", number(model.kv));
        r.put("ks", number(model.ks));
        r.put("friction_f0", number(model.f0));
        r.put("friction_f1", number(model.f1));
        r.put("friction_f2", number(model.f2));
        r.put("softness", number(model.softness));
        r.put("load_volts", number(loadVolts));
        r.put("load_in_ks", number(loadFolded));
        r.put("kp_far", number(gains.kpFar));
        r.put("kp_close", number(gains.kpClose));
        r.put("kd", number(gains.kd));
        r.put("max_p", number(gains.maxP));
        r.put("second_encoder", String.valueOf(use1 && use2));
        r.put("fit_rms", number(fitRms));
        r.put("held_out_rms", number(heldOutRms));
        r.put("hold_error_volts", number(holdError));
        r.put("step_overshoot", number(stepOvershoot));
        r.put("step_settle", number(stepSettle));
        r.put("hold_rms", number(holdRms));
        r.put("volts_shake", number(voltsShake));
        r.put("rough", String.valueOf(rough));
        r.put("top_speed", number(topSpeed));
        r.put("reach", number(reach()));
        return r;
    }

    private static String number(double value) {
        return String.format(Locale.US, "%.8g", value);
    }
}
