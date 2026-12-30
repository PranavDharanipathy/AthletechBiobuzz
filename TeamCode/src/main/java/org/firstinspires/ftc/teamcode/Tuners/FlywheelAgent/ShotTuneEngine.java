package org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent;

import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelVelocityModel;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.ShotTableFit;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;

public final class ShotTuneEngine {

    public static final double[] STATIONS = {45, 66, 33};
    private static final int FAR = 1, NEAR = 2;
    public static final double VERIFY_DISTANCE = 54, TOLERANCE = 4, SD_STOP = 0.018;
    public static final int BALLS = 4, IN_STOP = 3, MAX_BURSTS = 8, VERIFY_BURSTS = 3, VERIFY_SETS = 2;
    //share of the counted verify balls that must go IN; under it the set is learned from and checked once more
    public static final double VERIFY_PASS = 0.66;
    //stay this far under FLYWHEEL_MAX_SPEED, which cuts the power
    private static final double SPEED_MARGIN = 150;
    //needs more speed than the wheel has (far with a steep hood, close with a flat one): the station moves toward the middle, up to these
    private static final double STATION_STEP = 3, FAR_NEAREST = 57, NEAR_FARTHEST = 39;
    //balls past the blocker still hit this long after the trigger is let go; a shorter press with no ball seen isn't a burst
    private static final double SETTLE_SECONDS = 0.6, BLIND_PRESS_SECONDS = 1.0, FALSE_CONTACT = 200;

    public enum Phase {
        STATION, VERIFY, DONE, FAILED
    }

    public enum Step {
        WAIT, SHOOTING, COUNT
    }

    public static final class Burst {

        public final double distance, wheel;
        public final int in, shortBalls, longBalls, wide, stayed;

        Burst(double distance, double wheel, int in, int shortBalls, int longBalls, int wide, int stayed) {

            this.distance = distance;
            this.wheel = wheel;
            this.in = in;
            this.shortBalls = shortBalls;
            this.longBalls = longBalls;
            this.wide = wide;
            this.stayed = stayed;
        }
    }

    private final ShotTableFit fit;
    private final double[] allDistances;
    private final List<Burst> bursts = new ArrayList<>(), verifyShots = new ArrayList<>();

    private Phase phase = Phase.STATION;
    private Step step = Step.WAIT;
    private double stationDistance = STATIONS[0];
    private int station, stationBursts, stationIn, verifyCount, verifySets;
    private int verifyIn, verifyBalls;
    private String failure = "", note = "";
    //what matches will run: ShooterConstants' fit through the table
    private final FlywheelVelocityModel match = new FlywheelVelocityModel();
    private final List<Double> matchDistances = new ArrayList<>(), matchSpeeds = new ArrayList<>();
    private double[] tableDistances = new double[0], table;

    private double burstDistance = Double.NaN, burstTarget = Double.NaN, pressStart, releasedAt = Double.NaN;
    private double wheelSum;
    private int wheelCount;
    private boolean wasHeld, rejected;
    private int cacheKey = Integer.MIN_VALUE;
    private double cacheSpeed = Double.NaN;

    public ShotTuneEngine(ShotTableFit fit, double[] tableDistances) {

        this.fit = fit;
        allDistances = tableDistances.clone();
        fit.reset();
    }

    public Phase phase() {
        return phase;
    }

    public Step step() {
        return step;
    }

    public String failure() {
        return failure;
    }

    //why the last trigger press or submit didn't count, "" if it did
    public String note() {
        return note;
    }

    public List<Burst> bursts() {
        return bursts;
    }

    public int stationBursts() {
        return stationBursts;
    }

    public int verifyIn() {
        return verifyIn;
    }

    public int verifyBalls() {
        return verifyBalls;
    }

    public boolean stationsDone() {
        return phase == Phase.VERIFY || phase == Phase.DONE;
    }

    //where the driver should be
    public double wanted() {
        return phase == Phase.STATION ? stationDistance : VERIFY_DISTANCE;
    }

    public boolean inRange(double distance) {
        return Math.abs(distance - wanted()) <= TOLERANCE && ShotTableFit.covers(distance);
    }

    //what the wheel tuner found it can hold (worn belts); infinity = no limit found
    public static double wheelTop = Double.POSITIVE_INFINITY;

    public static double maxSpeed() {
        return Math.min(wheelTop, FlywheelConstants.FLYWHEEL_MAX_SPEED - SPEED_MARGIN);
    }

    //wheel speed to run now; frozen while a burst is being shot or counted
    public double speed(double distance) {

        if (step != Step.WAIT && burstTarget == burstTarget) return burstTarget;
        double d = inRange(distance) || phase == Phase.DONE && distance == distance ? distance : wanted();
        int key = (int) Math.round(2 * d);
        if (key != cacheKey) {
            cacheKey = key;
            double speed = stationsDone() ? matchSpeed(key / 2.0) : fit.next(key / 2.0);
            cacheSpeed = speed == speed ? Math.min(speed, maxSpeed()) : speed;
        }
        return cacheSpeed;
    }

    private double matchSpeed(double distance) {
        return match.velocity(matchDistances, matchSpeeds, ShooterConstants.FLYWHEEL_FIT_DEGREE, ShooterConstants.FLYWHEEL_FIT_EXTRAPOLATE_INCHES, distance);
    }

    //once a loop. distance, target: what's shooting now; still: the robot isn't moving
    public void trigger(double now, boolean held, double distance, double target, boolean still) {

        if (phase == Phase.DONE || phase == Phase.FAILED) return;
        if (held && !wasHeld && step != Step.SHOOTING) {
            if (step == Step.WAIT) begin(now, distance, target, still);
            if (!rejected) step = Step.SHOOTING;
        }
        wasHeld = held;
        if (step != Step.SHOOTING) return;
        if (held) {
            if (!inRange(distance)) {
                rejected = true;
                step = Step.WAIT;
                note = "NOT COUNTED: you moved while shooting";
                return;
            }
            releasedAt = Double.NaN;
            return;
        }
        if (releasedAt != releasedAt) releasedAt = now;
        if (now - releasedAt < SETTLE_SECONDS) return;
        if (wheelCount > 0 || releasedAt - pressStart >= BLIND_PRESS_SECONDS) step = Step.COUNT;
        else {
            step = Step.WAIT;
            note = "short press, no ball seen. If balls did fire, press A to count them";
        }
    }

    private void begin(double now, double distance, double target, boolean still) {

        pressStart = now;
        releasedAt = Double.NaN;
        wheelSum = 0;
        wheelCount = 0;
        rejected = !inRange(distance) || !still;
        if (rejected) {
            note = !still ? "NOT COUNTED: the robot was moving" : String.format(Locale.US, "NOT COUNTED: shot from %.1f in, need %.0f +- %.0f", distance, wanted(), TOLERANCE);
            return;
        }
        note = "";
        burstDistance = distance;
        burstTarget = target;
    }

    //a ball hit the wheel at this speed
    public void contact(double wheelSpeed) {

        if (step != Step.SHOOTING || !(Math.abs(wheelSpeed - burstTarget) <= FALSE_CONTACT)) return;
        wheelSum += wheelSpeed;
        wheelCount++;
    }

    //the driver says the balls are gone even though it didn't notice
    public void countNow(double distance, double target, boolean still) {

        if (phase == Phase.DONE || phase == Phase.FAILED || step == Step.COUNT) return;
        if (step == Step.WAIT) begin(0, distance, target, still);
        if (!rejected) step = Step.COUNT;
    }

    public void discard() {

        step = Step.WAIT;
        note = "burst thrown away";
    }

    public boolean submit(int in, int shortBalls, int longBalls, int wide, int stayed) {

        if (step != Step.COUNT || in < 0 || shortBalls < 0 || longBalls < 0 || wide < 0 || stayed < 0) return false;
        if (in + shortBalls + longBalls + wide + stayed != BALLS) return false;
        double wheel = wheelCount > 0 ? wheelSum / wheelCount : burstTarget;
        Burst b = new Burst(burstDistance, wheel, in, shortBalls, longBalls, wide, stayed);
        step = Step.WAIT;
        note = "";
        if (in + shortBalls + longBalls == 0) note = "all WIDE / STAYED: nothing learned about speed. Check the aim and the intake";
        else if (wheelCount == 0) note = "the wheel never felt these balls: used the set speed, so the table can come out high";
        bursts.add(b);
        apply(b);
        return true;
    }

    public boolean undo() {

        if (bursts.isEmpty()) return false;
        bursts.remove(bursts.size() - 1);
        fit.reset();
        phase = Phase.STATION;
        step = Step.WAIT;
        station = stationBursts = stationIn = verifyCount = verifySets = verifyIn = verifyBalls = 0;
        stationDistance = STATIONS[0];
        failure = "";
        clearTable();
        cacheKey = Integer.MIN_VALUE;
        for (Burst b : bursts) apply(b);
        note = "last burst removed";
        return true;
    }

    private void apply(Burst b) {

        cacheKey = Integer.MIN_VALUE;
        //WIDE and STAYED balls say nothing about speed
        int scored = b.in + b.shortBalls + b.longBalls;
        if (phase == Phase.VERIFY) {
            if (scored > 0) verify(b, scored);
            return;
        }
        if (scored == 0) return;
        if (!fit.add(b.distance, b.wheel, b.shortBalls, b.in, b.longBalls)) {
            note = String.format(Locale.US, "NOT USED: %.1f in is outside what the fit covers. Back off a little", b.distance);
            return;
        }
        stationBursts++;
        stationIn += b.in;
        boolean sure = b.in >= IN_STOP && fit.sd(b.distance) < SD_STOP;
        if (!sure && stationBursts < MAX_BURSTS) {
            moveStation();
            return;
        }
        if (stationIn == 0) {
            fail(String.format(Locale.US, "no ball went IN at %.0f in after %d bursts. Check the hood, the wheel and the goal aim, then restart", stationDistance, stationBursts));
            return;
        }
        if (fit.atEdge()) {
            fail("the counts don't fit any shooter like this one. Check the wheel result, the hood and the counting, then restart");
            return;
        }
        if (station < STATIONS.length - 1) {
            stationBursts = stationIn = 0;
            station++;
            stationDistance = STATIONS[station];
            moveStation();
            return;
        }
        if (makeTable()) phase = Phase.VERIFY;
    }

    private void moveStation() {

        while (station == FAR && stationDistance > FAR_NEAREST && tooFast(stationDistance)) stationDistance -= STATION_STEP;
        while (station == NEAR && stationDistance < NEAR_FARTHEST && tooFast(stationDistance)) stationDistance += STATION_STEP;
    }

    private boolean tooFast(double distance) {
        return !(fit.velocity(distance) <= maxSpeed());
    }

    private void verify(Burst b, int scored) {

        if (verifyCount == 0) verifyIn = verifyBalls = 0;
        verifyIn += b.in;
        verifyBalls += scored;
        verifyCount++;
        //a set that misses is learned from; one that goes in leaves the table as it was checked
        verifyShots.add(b);
        if (verifyCount < VERIFY_BURSTS) return;
        verifyCount = 0;
        verifySets++;
        if (verifyIn >= VERIFY_PASS * verifyBalls) {
            phase = Phase.DONE;
            return;
        }
        if (verifySets >= VERIFY_SETS) {
            fail(String.format(Locale.US, "the table missed the check at %.0f in twice (%d of %d IN). Nothing will be used. Relocalize, check the hood and the wheel, then restart", VERIFY_DISTANCE, verifyIn, verifyBalls));
            return;
        }
        for (Burst v : verifyShots) fit.add(v.distance, v.wheel, v.shortBalls, v.in, v.longBalls);
        verifyShots.clear();
        if (makeTable()) note = String.format(Locale.US, "check: only %d of %d IN. Table corrected, check it again", verifyIn, verifyBalls);
    }

    //cut where the wheel can't go fast enough. false = failed
    private boolean makeTable() {

        double[] speeds = fit.table(allDistances);
        int first = 0;
        while (first < speeds.length && !(speeds[first] > 0 && speeds[first] <= maxSpeed())) first++;
        int end = first;
        while (end < speeds.length && speeds[end] > 0 && speeds[end] <= maxSpeed()) end++;
        int n = end - first;
        if (n < 2 || allDistances[first] > STATIONS[0] || allDistances[end - 1] < VERIFY_DISTANCE) {
            fail(String.format(Locale.US, "the counts need a wheel faster than %.0f at normal distances. Check the hood angle and the wheel's grip on the ball, then restart", maxSpeed()));
            return false;
        }
        clearTable();
        tableDistances = Arrays.copyOfRange(allDistances, first, end);
        table = Arrays.copyOfRange(speeds, first, end);
        for (int i = 0; i < n; i++) {
            matchDistances.add(tableDistances[i]);
            matchSpeeds.add(table[i]);
        }
        return true;
    }

    private void clearTable() {

        table = null;
        tableDistances = new double[0];
        matchDistances.clear();
        matchSpeeds.clear();
        verifyShots.clear();
    }

    private void fail(String why) {

        phase = Phase.FAILED;
        failure = why;
        clearTable();
    }

    //null until all stations are done
    public double[] table() {
        return table;
    }

    public double[] tableDistances() {
        return tableDistances;
    }

    //one big line for the driver
    public String instruction(double distance, boolean still, boolean onTarget, double wheel, double target, double atSpeedBand) {

        if (phase == Phase.FAILED) return "FAILED: " + failure;
        if (phase == Phase.DONE) return String.format(Locale.US, "DONE: check %d of %d IN. Shoot from anywhere to try it. Connect to the computer and build to use it in matches", verifyIn, verifyBalls);
        if (step == Step.COUNT) return "COUNT: where did the " + BALLS + " balls go?";
        if (step == Step.SHOOTING) return "SHOOTING: hold RIGHT TRIGGER until empty";
        String where = String.format(Locale.US, "%.0f in%s", wanted(), phase == Phase.VERIFY ? " (check the table)" : "");
        String spot = wanted() > 60 ? " (corner: back AND to the side)" : wanted() > 47 ? " (about 30 deg to the side)" : " (in front of the CELL)";
        if (distance != distance) return "DRIVE TO " + where + ": no distance yet";
        if (!inRange(distance)) return String.format(Locale.US, "DRIVE TO %s: now %.1f, go %.0f in %s%s", where, distance, Math.abs(distance - wanted()), distance > wanted() ? "closer" : "farther", spot);
        if (!still) return "STOP the robot";
        if (!onTarget) return "WAIT: turret still aiming";
        if (!(Math.abs(wheel - target) <= atSpeedBand)) return String.format(Locale.US, "WAIT: wheel %.0f, needs %.0f", wheel, target);
        return "LOAD " + BALLS + ", hold RIGHT TRIGGER until empty";
    }

    public Map<String, String> result(String wheelRun) {

        Map<String, String> m = new LinkedHashMap<>();
        m.put("shooter", "two_motor_1_2");
        m.put("kind", "shots");
        boolean valid = phase == Phase.DONE;
        m.put("valid", Boolean.toString(valid));
        m.put("failure", valid || !failure.isEmpty() ? failure : "stopped before the check at the end was done");
        if (table != null) {
            m.put("distances", list(tableDistances));
            m.put("velocities", list(table));
        }
        m.put("angle", String.format(Locale.US, "%.2f", fit.angle()));
        m.put("exit_gain", String.format(Locale.US, "%.4f", fit.gain()));
        StringBuilder shots = new StringBuilder();
        for (Burst b : bursts) {
            if (shots.length() > 0) shots.append(';');
            shots.append(String.format(Locale.US, "%.1f:%.0f:%d:%d:%d:%d:%d", b.distance, b.wheel, b.shortBalls, b.in, b.longBalls, b.wide, b.stayed));
        }
        m.put("shots", shots.toString());
        m.put("stations", list(STATIONS));
        m.put("verify_in", Integer.toString(verifyIn));
        m.put("verify_balls", Integer.toString(verifyBalls));
        m.put("wheel_run", wheelRun);
        return m;
    }

    private static String list(double[] values) {

        StringBuilder b = new StringBuilder();
        for (double v : values) {
            if (b.length() > 0) b.append(',');
            b.append(String.format(Locale.US, "%.1f", v));
        }
        return b.toString();
    }
}
