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
    private static final double TABLE_FROM = 33, TABLE_TO = 72, TABLE_STEP = 3;
    public static final double VERIFY_DISTANCE = 54, TOLERANCE = 4, SD_STOP = 0.018;
    public static final int BALLS = 4, IN_STOP = 3, MAX_BURSTS = 8, VERIFY_BURSTS = 3, VERIFY_SETS = 2;
    //share of the counted verify balls that must go IN; under it the set is learned from and checked once more
    public static final double VERIFY_PASS = 0.66;
    //stay this far under FLYWHEEL_MAX_SPEED, which cuts the power
    private static final double SPEED_MARGIN = 150;
    //needs more speed than the wheel has (far with a steep hood, close with a flat one): the station moves toward the middle, up to these
    private static final double STATION_STEP = 3, FAR_NEAREST = 57, NEAR_FARTHEST = 39;
    //balls past the blocker still hit this long after the trigger is let go; a shorter press with no ball seen isn't a burst
    private static final int NEAR_TRIES = 4;
    //up close an inch of position is ~80 ticks/s and the check in the middle doesn't notice: one more look there, from a new position
    public static final double NEAR_CHECK = 38;
    public static final int NEAR_BURSTS = 1, NEAR_SETS = 3;
    //missed that often there, learning each time: the table begins here instead
    private static final double WITHOUT_CLOSE = 42;
    //a position checked in the corner is about this far off (in), and one that doesn't fit the last one by more than this can be off by all of it
    private static final double POSITION_SD = 0.6, POSITION_OFF = 2.5, DRIFT = 0.003, MOST_DOUBT = 5, MOST_DRIVEN = 300;
    private static final double SETTLE_SECONDS = 0.6, BLIND_PRESS_SECONDS = 1.0, FALSE_CONTACT = 200;

    private static final double FULL_POWER = 0.98, SHORT_OF = 60, FASTER = 25, STUCK_SECONDS = 3, HOPELESS_SECONDS = 12, TOP_ROOM = 40;
    //slow for a moment (a belt that catches, a tired battery) isn't slow for good: look again
    private static final double RETRY_SECONDS = 20, NOT_LOOKED_SECONDS = 0.5;
    private static final int RETRIES = 3;

    public enum Phase {
        STATION, VERIFY, DONE, FAILED
    }

    public enum Step {
        WAIT, SHOOTING, COUNT
    }

    public static final class Burst {

        public final double distance, wheel;
        public final int in, shortBalls, longBalls, wide, stayed;
        //how often the robot had been relocalized by then, where it was sent
        final int place;
        final double asked;

        Burst(double distance, double wheel, int in, int shortBalls, int longBalls, int wide, int stayed, int place, double asked) {

            this.distance = distance;
            this.wheel = wheel;
            this.in = in;
            this.shortBalls = shortBalls;
            this.longBalls = longBalls;
            this.wide = wide;
            this.stayed = stayed;
            this.place = place;
            this.asked = asked;
        }
    }

    //fit: the measured distances taken as right, says where to shoot next. unsure: each relocalization is a bit off, makes the table
    private final ShotTableFit fit, unsure = new ShotTableFit();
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
    private double check = VERIFY_DISTANCE, closest;

    //the tuner asks for the GARDEN corner when the position has to be fresh; off = nobody asks
    public boolean relocalizes;
    private boolean stale, cornerBegun;
    private int places, unsurePlace, burstPlace;
    //how far off each of them can be
    private final List<Double> placeSds = new ArrayList<>();

    private double burstAsked, burstDistance = Double.NaN, burstTarget = Double.NaN, pressStart, releasedAt = Double.NaN;
    private double wheelSum;
    private int wheelCount;
    private boolean wasHeld, rejected;
    private int cacheKey = Integer.MIN_VALUE;
    private double cacheSpeed = Double.NaN;

    public ShotTuneEngine(ShotTableFit fit, double[] tableDistances) {

        this.fit = fit;
        allDistances = tableDistances.clone();
        fit.reset();
        //static: not what the last session found
        wheelTop = Double.POSITIVE_INFINITY;
    }

    //the table to make. One that a slow wheel cut short must not stay short on the next, faster wheel
    public static double[] wholeTable(List<Double> now) {

        int n = now.size();
        boolean whole = n > 1 && now.get(0) <= TABLE_FROM && now.get(n - 1) >= TABLE_TO;
        double[] d = new double[whole ? n : (int) Math.round((TABLE_TO - TABLE_FROM) / TABLE_STEP) + 1];
        for (int i = 0; i < d.length; i++) d[i] = whole ? now.get(i) : TABLE_FROM + i * TABLE_STEP;
        return d;
    }

    //about what each of those needs: a cut table goes on as the hood's own curve does, so the next wheel is tuned for the close shots too
    public static double[] wholeSpeeds(List<Double> distances, List<Double> speeds) {

        double[] d = wholeTable(distances), v = new double[d.length];
        int n = Math.min(distances.size(), speeds.size());
        double most = FlywheelConstants.FLYWHEEL_MAX_SPEED - SPEED_MARGIN;
        for (int i = 0; i < d.length; i++) {
            if (n == 0) {
                v[i] = most;
                continue;
            }
            int k = 0;
            while (k < n - 1 && distances.get(k) < d[i]) k++;
            double grown = speeds.get(k) * ShotTableFit.straightOn(d[i]) / ShotTableFit.straightOn(distances.get(k));
            v[i] = distances.get(k) == d[i] ? speeds.get(k) : grown > 0 ? Math.min(grown, most) : most; //exact ok: same table
        }
        return v;
    }

    //"" when the table has every distance
    private String missing() {

        if (table == null) return "";
        double from = tableDistances[0], to = tableDistances[tableDistances.length - 1];
        String near = from > allDistances[0] ? String.format(Locale.US, " Not closer than %.0f in: %s.", from, closest > 0 && from <= closest ? "it missed from there" : "the wheel is too slow for that") : "";
        return near + (to < allDistances[allDistances.length - 1] ? String.format(Locale.US, " Not farther than %.0f in.", to) : "");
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
        return phase == Phase.STATION ? stationDistance : check;
    }

    //no burst counts before the robot has been in the corner (again)
    public boolean wantsRelocalize() {
        return relocalizes && (places == 0 || stale || cornerBegun) && step == Step.WAIT && phase != Phase.DONE && phase != Phase.FAILED;
    }

    //the position was checked in the corner. jump: how far the one before was off, driven: since it was set (in)
    public void relocalized(double jump, double driven) {

        boolean shot = false;
        for (Burst b : bursts) shot |= b.place == places;
        places++;
        stale = cornerBegun = false;
        placeSds.add(POSITION_SD);
        if (places < 2 || !shot) return;
        boolean off = jump > POSITION_OFF + DRIFT * driven;
        if (!off && placeSds.get(places - 2) <= POSITION_SD) return;
        //off: which of the two was wrong nobody knows. Not off: the last one was right, so the one before it was wrong
        double sd = off ? Math.max(POSITION_SD, Math.min(MOST_DOUBT, jump)) : POSITION_SD;
        placeSds.set(places - 1, sd);
        placeSds.set(places - 2, sd);
        unsure.reset();
        unsurePlace = 0;
        for (Burst b : bursts) if (!verifyShots.contains(b)) addUnsure(b);
        if (off) note = String.format(Locale.US, "the position was %.0f in off since the last time in the corner: those shots count for less. A ball in the corner?", jump);
    }

    private void addUnsure(Burst b) {

        if (b.place != unsurePlace) unsure.newPosition(placeSds.get(b.place - 1));
        unsurePlace = b.place;
        unsure.add(b.distance, b.wheel, b.shortBalls, b.in, b.longBalls);
    }

    //MAIN was pressed once: nothing counts until the position is checked
    public void cornerBegun() {
        cornerBegun = true;
    }

    //in driven since the corner: up close the position has to be newer than that
    public void driven(double inches) {
        if (inches > MOST_DRIVEN && (phase == Phase.STATION && station == NEAR || phase == Phase.VERIFY && closeCheck())) stale = true;
    }

    private void freshPosition(Burst last) {
        stale = last.place == places;
    }

    private boolean closeCheck() {
        return check < VERIFY_DISTANCE;
    }

    //false: shut the blocker, a ball now would only be wasted
    public boolean mayShoot() {
        return !wantsRelocalize() && !trying;
    }

    public boolean inRange(double distance) {
        return Math.abs(distance - wanted()) <= TOLERANCE && ShotTableFit.covers(distance);
    }

    //what the wheel tuner found it can hold (worn belts); infinity = no limit found
    public static double wheelTop = Double.POSITIVE_INFINITY;

    public static double maxSpeed() {
        return Math.min(wheelTop, FlywheelConstants.FLYWHEEL_MAX_SPEED - SPEED_MARGIN);
    }

    //what this session found the wheel can do. Its own, not static: the tests play many sessions at once
    private double reached = Double.POSITIVE_INFINITY;

    private double top() {
        return Math.min(reached, maxSpeed());
    }

    private boolean slowWheel() {
        return Math.min(reached, wheelTop) < Double.POSITIVE_INFINITY;
    }

    //wheel speed to run now; frozen while a burst is being shot or counted
    public double speed(double distance) {

        if (step != Step.WAIT && burstTarget == burstTarget) return burstTarget;
        if (trying) return retrySpeed;
        double d = inRange(distance) || phase == Phase.DONE && distance == distance ? distance : wanted();
        int key = (int) Math.round(2 * d);
        if (key != cacheKey) {
            cacheKey = key;
            double speed = stationsDone() ? matchSpeed(key / 2.0) : fit.next(key / 2.0);
            cacheSpeed = speed == speed ? Math.min(speed, top()) : speed;
        }
        return cacheSpeed;
    }

    private double slowSince = Double.NaN, slowBest, lookedAt = Double.NaN;
    //the speed and the station it gave up, when it looks again
    private double retrySpeed, retryDistance, retryAt = Double.NaN;
    private int retryStation, retries;
    private boolean trying;

    //once a loop. At full power, well under the target and not getting faster (20280629-185540: 30 s of it, drag or a tired battery): that
    //speed is all there is, so the station and the table keep to it
    public void reaching(double now, double power, double wheel, double target) {

        //nobody asks while a cable is off: slow then says nothing about now
        if (!(now - lookedAt < NOT_LOOKED_SECONDS)) slowSince = Double.NaN;
        lookedAt = now;
        if (retry(now, wheel, target)) return;
        if (phase == Phase.DONE || phase == Phase.FAILED || step != Step.WAIT || !(power >= FULL_POWER) || !(target - wheel > SHORT_OF)) {
            slowSince = Double.NaN;
            return;
        }
        if (slowSince != slowSince || wheel > slowBest + FASTER) {
            slowSince = now;
            slowBest = wheel;
        }
        if (now - slowSince < STUCK_SECONDS) return;
        if (trying) {
            trying = false;
            slowSince = Double.NaN;
            cacheKey = Integer.MIN_VALUE;
            retryAt = retries < RETRIES ? now + 2 * RETRY_SECONDS : Double.NaN;
            return;
        }
        //too slow for the normal distances too would end the session: a moment longer
        double most = slowBest - TOP_ROOM;
        boolean hopeless = phase == Phase.VERIFY || station == FAR && !(fit.velocity(FAR_NEAREST) <= most);
        for (double d = STATIONS[0]; d <= VERIFY_DISTANCE; d += TABLE_STEP) hopeless |= !(Math.max(fit.velocity(d), unsure.velocity(d)) <= most);
        if (hopeless && now - slowSince < HOPELESS_SECONDS) return;
        slowSince = Double.NaN;
        if (phase == Phase.VERIFY && !closeCheck()) {
            fail(String.format(Locale.US, "at full power the wheel only does %.0f, the check at %.0f in needs %.0f. Charged battery, check the belts, run Flywheel Autotuner, then restart", slowBest, check, target));
            return;
        }
        if (retryAt != retryAt || station != retryStation) {
            retrySpeed = target;
            retryDistance = stationDistance;
            retryStation = station;
            retryAt = now + RETRY_SECONDS;
        }
        reached = Math.min(reached, most);
        cacheKey = Integer.MIN_VALUE;
        if (phase == Phase.VERIFY) {
            if (!makeTable()) return;
            check = Math.max(NEAR_CHECK, tableDistances[0]);
        }
        else moveStation();
        if (phase == Phase.FAILED) return;
        if (phase == Phase.STATION && tooFast(stationDistance)) {
            fail(String.format(Locale.US, "at full power the wheel only does %.0f, %.0f in needs %.0f. Charged battery, check the belts, run Flywheel Autotuner, then restart", slowBest, stationDistance, fit.velocity(stationDistance)));
            return;
        }
        note = String.format(Locale.US, "the wheel can't do %.0f, only about %.0f: %s", target, slowBest, phase == Phase.STATION ? String.format(Locale.US, "now from %.0f in", stationDistance) : "close shots are left out");
    }

    //true = the wheel does it after all
    private boolean retry(double now, double wheel, double target) {

        if (step != Step.WAIT || phase != Phase.STATION && !(phase == Phase.VERIFY && verifyCount == 0 && verifySets == 0)) {
            if (trying) retryAt = now + RETRY_SECONDS;
            trying = false;
            return false;
        }
        if (!trying) {
            if (!(now >= retryAt)) return false;
            trying = true;
            retries++;
            slowSince = Double.NaN;
            return true;
        }
        if (target != retrySpeed || wheel < retrySpeed - SHORT_OF) return false; //exact ok: is it running that speed
        trying = false;
        retryAt = Double.NaN;
        reached = Double.POSITIVE_INFINITY;
        cacheKey = Integer.MIN_VALUE;
        boolean cut = phase == Phase.VERIFY && tableDistances[0] > allDistances[0] && closest == 0; //exact ok: 0 = never missed
        if (phase == Phase.VERIFY && !cut || station != retryStation && station != NEAR) return true;
        if (cut) clearTable();
        phase = Phase.STATION;
        stationDistance = station == retryStation ? retryDistance : STATIONS[station];
        stationBursts = stationIn = 0;
        note = String.format(Locale.US, "the wheel does %.0f now: back to %.0f in", retrySpeed, stationDistance);
        return true;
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
        rejected = !inRange(distance) || !still || !mayShoot();
        if (rejected && !mayShoot()) {
            note = "NOT COUNTED: " + (trying ? "the wheel was trying its top speed" : "relocalize first");
            return;
        }
        if (rejected) {
            note = !still ? "NOT COUNTED: the robot was moving" : String.format(Locale.US, "NOT COUNTED: shot from %.1f in, need %.0f +- %.0f", distance, wanted(), TOLERANCE);
            return;
        }
        note = "";
        burstDistance = distance;
        burstTarget = target;
        burstPlace = places;
        burstAsked = wanted();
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
        Burst b = new Burst(burstDistance, wheel, in, shortBalls, longBalls, wide, stayed, burstPlace, burstAsked);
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
        unsure.reset();
        phase = Phase.STATION;
        step = Step.WAIT;
        station = stationBursts = stationIn = verifyCount = verifySets = verifyIn = verifyBalls = 0;
        stationDistance = STATIONS[0];
        failure = "";
        closest = 0;
        stale = trying = false;
        unsurePlace = 0;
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
        if (phase == Phase.VERIFY && b.asked != check) { //exact ok: assigned
            //played again after an undo: shot at a station the wheel only came back to later
            if (scored > 0 && fit.add(b.distance, b.wheel, b.shortBalls, b.in, b.longBalls)) {
                addUnsure(b);
                makeTable();
            }
            return;
        }
        if (phase == Phase.VERIFY) {
            if (scored > 0) verify(b, scored);
            return;
        }
        if (scored == 0) return;
        if (!fit.add(b.distance, b.wheel, b.shortBalls, b.in, b.longBalls)) {
            note = String.format(Locale.US, "NOT USED: %.1f in is outside what the fit covers. Back off a little", b.distance);
            return;
        }
        addUnsure(b);
        stationBursts++;
        stationIn += b.in;
        boolean sure = b.in >= IN_STOP && fit.sd(b.distance) < SD_STOP;
        //33 in has the narrowest window of all: nothing in there is no reason to throw the session away
        if (station == NEAR && stationIn == 0 && stationBursts >= NEAR_TRIES && stationDistance < NEAR_FARTHEST) {
            stationDistance += STATION_STEP;
            stationBursts = 0;
            moveStation();
            if (phase == Phase.STATION) note = String.format(Locale.US, "nothing went in: now from %.0f in", stationDistance);
            return;
        }
        if (!sure && stationBursts < MAX_BURSTS) {
            moveStation();
            return;
        }
        if (stationIn == 0) {
            if (slowWheel() && tooFast(stationDistance)) fail(String.format(Locale.US, "no ball went IN at %.0f in: this wheel only does about %.0f, too slow for there. Charged battery, check the belts, run Flywheel Autotuner, then restart", stationDistance, top()));
            else fail(String.format(Locale.US, "no ball went IN at %.0f in after %d bursts. Check the hood, the wheel and the goal aim, then restart", stationDistance, stationBursts));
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
            if (station == NEAR) freshPosition(b);
            return;
        }
        if (makeTable()) beginChecks();
        if (phase == Phase.VERIFY) freshPosition(b);
    }

    private void beginChecks() {

        phase = Phase.VERIFY;
        verifyCount = verifySets = 0;
        //a table that begins farther out is looked at where it begins
        check = Math.max(NEAR_CHECK, tableDistances[0]);
    }

    private void moveStation() {

        while (station == FAR && stationDistance > FAR_NEAREST && tooFast(stationDistance)) stationDistance -= STATION_STEP;
        while (station == NEAR && stationDistance < NEAR_FARTHEST && tooFast(stationDistance)) stationDistance += STATION_STEP;
        //too slow a wheel for any close shot: the table starts where it's fast enough
        if (station == NEAR && slowWheel() && tooFast(stationDistance) && makeTable()) beginChecks();
    }

    private boolean tooFast(double distance) {
        return !(fit.velocity(distance) <= top());
    }

    private void verify(Burst b, int scored) {

        if (verifyCount == 0) verifyIn = verifyBalls = 0;
        verifyIn += b.in;
        verifyBalls += scored;
        verifyCount++;
        //the close one is always learned from, the one in the middle only if it misses: a table that goes in there stays as it was checked
        verifyShots.add(b);
        boolean near = closeCheck();
        if (verifyCount < (near ? NEAR_BURSTS : VERIFY_BURSTS)) return;
        verifyCount = 0;
        verifySets++;
        if (verifyIn >= VERIFY_PASS * verifyBalls) {
            if (!near) {
                phase = Phase.DONE;
                return;
            }
            learn();
            check = VERIFY_DISTANCE;
            verifySets = 0;
            makeTable();
            return;
        }
        if (near && verifySets >= NEAR_SETS) {
            closest = Math.min(STATIONS[0], Math.max(WITHOUT_CLOSE, check + TABLE_STEP));
            double missed = check;
            learn();
            check = VERIFY_DISTANCE;
            verifySets = 0;
            if (makeTable()) note = String.format(Locale.US, "%.0f in missed %d times: the table begins at %.0f in", missed, NEAR_SETS, closest);
            return;
        }
        if (!near && verifySets >= VERIFY_SETS) {
            fail(String.format(Locale.US, "the table missed the check at %.0f in twice (%d of %d IN). Nothing will be used. Relocalize, check the hood and the wheel, then restart", VERIFY_DISTANCE, verifyIn, verifyBalls));
            return;
        }
        learn();
        if (makeTable()) note = String.format(Locale.US, "check: only %d of %d IN. Table corrected, check it again", verifyIn, verifyBalls);
    }

    private void learn() {

        for (Burst v : verifyShots) {
            fit.add(v.distance, v.wheel, v.shortBalls, v.in, v.longBalls);
            addUnsure(v);
        }
        verifyShots.clear();
    }

    //cut where the wheel can't go fast enough. false = failed
    private boolean makeTable() {

        double[] speeds = unsure.table(allDistances);
        //from the middle out: with a flat hood 36 in can need too much while 33 in, which most hoods it thinks possible can't do at all, says a speed again
        int first = 0;
        while (first < speeds.length - 1 && allDistances[first] < VERIFY_DISTANCE) first++;
        int end = first;
        while (end < speeds.length && speeds[end] > 0 && speeds[end] <= top()) end++;
        while (first > 0 && speeds[first - 1] > 0 && speeds[first - 1] <= top() && allDistances[first - 1] >= closest) first--;
        int n = end - first;
        if (n < 2 || allDistances[first] > STATIONS[0] || allDistances[end - 1] < VERIFY_DISTANCE) {
            if (slowWheel()) fail(String.format(Locale.US, "this wheel only does about %.0f and normal distances need more. Charged battery, check the belts, run Flywheel Autotuner, then restart", top()));
            else fail(String.format(Locale.US, "the counts need a wheel faster than %.0f at normal distances. Check the hood angle and the wheel's grip on the ball, then restart", top()));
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
        if (phase == Phase.DONE) return String.format(Locale.US, "DONE: check %d of %d IN.%s Shoot from anywhere else to try it. Connect to the computer and build to use it in matches", verifyIn, verifyBalls, missing());
        if (step == Step.COUNT) return "COUNT: where did the " + BALLS + " balls go?";
        if (step == Step.SHOOTING) return "SHOOTING: hold RIGHT TRIGGER until empty";
        if (wantsRelocalize()) return "RELOCALIZE: into the GARDEN corner, stop, MAIN. Then OUT, in again, MAIN" + (places > 0 ? " (close shots need a fresh position)" : "");
        if (trying) return String.format(Locale.US, "WAIT: looking if the wheel does %.0f now", retrySpeed);
        String where = String.format(Locale.US, "%.0f in%s", wanted(), phase == Phase.VERIFY ? closeCheck() ? " (check up close)" : " (check the table: matches don't get it before this is done)" : "");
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
        m.put("relocalized", Integer.toString(places));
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
