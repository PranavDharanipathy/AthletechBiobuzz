package org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent;

import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelVelocityModel;

import java.util.ArrayList;
import java.util.List;
import java.util.Locale;

//the CAMERA page's burst: the laptop wishes, a person's fresh press starts it, any one reason ends it for good (SHOTLINK.md).
//The only place that may let that page feed. Pure: no clock, thread or hardware. NaN never passes a check
public final class CameraBurst {

    public enum Step {
        WAIT_LAPTOP, DRIVE, AIM, READY, SHOOT, SETTLE, JUDGE, DONE, FAULT
    }

    public static final double PRESSED = 0.2, RELEASED = 0.1;
    public static final double PAD_SECONDS = 0.25, WANT_SECONDS = 0.4, LOOP_SECONDS = 0.3, BURST_SECONDS = 8, SETTLE_SECONDS = 1.5, JUDGE_SECONDS = 10, STEADY_SECONDS = 0.3, TELL_SECONDS = 0.35, SILENT_WHEEL_SECONDS = 10;
    public static final double NEAR_INCHES = 4, MOVE_INCHES = 1, MOVE_DEGREES = 2, TURRET_DEGREES = 4, AIM_TICKS = 25, READY_TICKS = 60, START_BATTERY = 10.5, STOP_BATTERY = 9.5;
    public static final double MIN_SPEED = 1200, TOP_SPEED = 2250, SPEED_SHARE = 0.12;
    public static final double MIN_DISTANCE = 30, MAX_DISTANCE = 75, TABLE_MIN_SPEED = 800, ECHO_FROM = 33, ECHO_STEP = 0.5;
    public static final int MAX_BALLS = 4, MAX_POINTS = 40, ECHOES = 79, NONE = 0, SHORT = 1, TWICE = 2, LONG = 3;
    private static final double NEVER = Double.NEGATIVE_INFINITY, DIP_TICKS = 0.5, FUTURE = 1;

    //gamepad 1's right trigger from the Driver Station's own packets, by the time they came in (s). PadWatch fills it under a lock
    public static final class Pads {

        //PAD_LATE: a press is told on the Driver Station's next 40 ms tick, or the one after if that packet is lost
        private static final double RADIO_GAP = 0.25, PAD_LATE = 0.08;

        private double heardAt = NEVER, heardBefore = NEVER, heardFirst = NEVER, packetAt = NEVER, leftUp = NEVER, upUntil = NEVER, otherAt = NEVER, value = Double.NaN;
        private boolean up, held, came;
        private long stamp = Long.MIN_VALUE;
        private int id = -1, quiet, times;

        //a heartbeat. The Driver Station sends a pad every 40 ms unless it is at rest: two beats in a row without one = at rest
        public void heard(double at) {

            if (!(at > heardAt)) return;
            quiet = came || at - heardAt > RADIO_GAP ? 0 : quiet + 1;
            came = false;
            sign(at);
            if (quiet < 2 || id < 0) return;
            held = false;
            up = true;
            value = 0;
            leftUp = NEVER;
        }

        //a heartbeat or a packet of gamepad 1: after a silence a press could have been missed
        private void sign(double at) {

            if (!(at > heardAt)) return;
            if (at - heardAt > RADIO_GAP) up = false;
            heardFirst = heardBefore;
            heardBefore = heardAt;
            heardAt = at;
        }

        //id < 0: made up by the Driver Station when a pad drops, just when the dashboard may write gamepad1
        public void packet(double at, int user, int id, long stamp, double trigger, boolean other) {

            if (other) otherAt = at;
            if (user != 1) return;
            //the last but one: the last heartbeat can come between a dropout and the packet that tells of a press in it
            double surely = (heardAt < at ? heardBefore : heardFirst) - PAD_LATE;
            sign(at);
            came = true;
            //stamps are the Driver Station's own clock, the same for every pad: an older one is a late packet, whatever it says
            boolean older = stamp < this.stamp, another = id != this.id;
            if (id < 0 || older || Double.isNaN(trigger)) {
                if (id < 0) this.id = id;
                held = up = false;
                value = Double.NaN;
                return;
            }
            this.id = id;
            this.stamp = stamp;
            packetAt = at;
            value = trigger;
            if (trigger < RELEASED) {
                held = false;
                up = true;
                leftUp = NEVER;
                return;
            }
            if (another) up = false;
            if (leftUp == NEVER) leftUp = surely;
            if (trigger < PRESSED) {
                held = false;
                return;
            }
            if (!held) {
                upUntil = up ? leftUp : NEVER;
                times = 0;
            }
            times++;
            held = true;
            up = false;
        }

        //the last real packet's value, NaN = not known
        public double trigger() {
            return value;
        }

        public double packetAt() {
            return packetAt;
        }

        //the last moment the trigger was surely up before the press that is on now. Two packets have to say so: one could be a stray
        public double upUntil() {
            return held && times >= 2 ? upUntil : NEVER;
        }

        public double otherAt() {
            return otherAt;
        }
    }

    private final String session;
    private Step step = Step.WAIT_LAPTOP;
    private double now = NEVER, since = NEVER, armedAt = Double.POSITIVE_INFINITY, steadySince = Double.NaN, startedAt, lastUpdate = NEVER;
    private boolean permit, hand = true, wasHeld, told;
    private int rumble;
    private String end = "", fault = "";

    private double wantAt = NEVER, wishDistance = Double.NaN, wishSpeed = Double.NaN;
    private int wishBurst, wishBalls;
    private boolean eyes, stop;

    //frozen from READY to SETTLE
    private int burst, spent;
    private double burstSpeed = Double.NaN, speed, limit = TOP_SPEED, battery = Double.NaN;
    private double x, y, heading, distance = Double.NaN, wheel = Double.NaN, trigger = Double.NaN;
    private boolean onTarget, still;

    private final FlywheelVelocityModel mine = new FlywheelVelocityModel(), match = new FlywheelVelocityModel();
    private List<Double> tableD = new ArrayList<>(), tableV = new ArrayList<>();
    private double[] echo = new double[0];
    private int echoId, savedId, seenId;
    private boolean seenOk;
    private String tableProblem = "";

    //session: made at INIT, so nothing meant for an earlier start counts
    public CameraBurst(String session) {
        this.session = session;
    }

    public String session() {
        return session;
    }

    //t: when the robot sent the newest STATE the laptop had seen (hub s). So a wish that sat in a cable is as old as it is, whatever the clocks do.
    //False: not for this session, or it says nothing new
    public boolean want(double t, String session, int burst, int balls, double distance, double speed, boolean eyes, boolean stop) {

        if (!this.session.equals(session)) return false;
        if (stop) {
            this.stop = true;
            spent = Math.max(spent, Math.max(this.burst, burst));
        }
        if (!eyes) this.eyes = false;
        //from the future: broken, and it would never get old
        if (!(t > wantAt) || t > now + FUTURE) return false;
        wantAt = t;
        this.eyes = eyes;
        this.stop = stop;
        wishBurst = burst;
        wishBalls = balls;
        wishDistance = distance;
        wishSpeed = speed;
        return true;
    }

    //the laptop's connection is gone: don't wait for its silence
    public void gone() {
        wantAt = NEVER;
    }

    //once a loop, before anything that feeds. trigger, padAge, upUntil: Pads. fault: "" or what's wrong, for the driver
    public void update(double now, double trigger, double padAge, double upUntil, boolean otherInput, boolean still, boolean onTarget, double turretError, double distance, double wheel, double top, double battery, double x, double y, double headingDeg, String fault) {

        this.now = now;
        this.trigger = trigger;
        this.distance = distance;
        this.wheel = wheel;
        this.onTarget = onTarget;
        this.still = still;
        this.fault = !fault.isEmpty() ? fault : !(battery >= STOP_BATTERY) ? String.format(Locale.US, "BATTERY %.1f V: charge it", battery) : "";
        permit = false;
        boolean held = trigger >= PRESSED;
        if (held && !wasHeld && step != Step.READY && step != Step.SHOOT) rumble = LONG;
        wasHeld = held;
        limit = Math.min(TOP_SPEED, top);
        this.battery = battery;
        if (step == Step.SHOOT) {
            String why = stopReason(trigger, padAge, otherInput, turretError, x, y, headingDeg);
            if (why.isEmpty()) permit = true;
            else finish(why);
        }
        else if (step == Step.SETTLE) {
            if (now - since >= SETTLE_SECONDS) enter(Step.JUDGE);
        }
        else if (step == Step.JUDGE) {
            if (wishBurst > spent && alive() || now - since >= JUDGE_SECONDS) enter(Step.DRIVE);
        }
        else if (!this.fault.isEmpty()) {
            if (step != Step.FAULT) {
                enter(Step.FAULT);
                rumble = LONG;
            }
        }
        else if (step == Step.FAULT) enter(Step.DRIVE);
        else walk(padAge, upUntil, otherInput, turretError, x, y, headingDeg);
        spin();
        lastUpdate = now;
    }

    private void walk(double padAge, double upUntil, boolean otherInput, double turretError, double x, double y, double headingDeg) {

        switch (step) {
            case WAIT_LAPTOP:
                if (alive()) enter(Step.DRIVE);
                break;
            case DONE:
                if (wished()) enter(Step.DRIVE);
                break;
            case DRIVE:
                if (steady(alive() && there())) enter(Step.AIM);
                break;
            case AIM:
                if (!alive() || !there()) enter(Step.DRIVE);
                else if (steady(wished() && speedProblem().isEmpty() && onTarget && Math.abs(turretError) <= TURRET_DEGREES && Math.abs(wheel - wishSpeed) <= AIM_TICKS && battery >= START_BATTERY)) {
                    burst = wishBurst;
                    burstSpeed = wishSpeed;
                    enter(Step.READY);
                    told = false;
                }
                break;
            case READY:
                //a press this early can't be told from one before READY: the driver hears of it a moment later
                if (!told && now - since >= TELL_SECONDS) {
                    told = true;
                    rumble = SHORT;
                }
                if (!alive() || !there()) enter(Step.DRIVE);
                else if (!wished() || wishBurst != burst || Math.abs(wishSpeed - burstSpeed) > 0 || !onTarget || !(Math.abs(turretError) <= TURRET_DEGREES) || !(Math.abs(wheel - burstSpeed) <= READY_TICKS)) enter(Step.AIM);
                else if (trigger >= PRESSED && padAge <= PAD_SECONDS && upUntil >= armedAt) press(padAge, otherInput, turretError, x, y, headingDeg);
                break;
            default:
                break;
        }
    }

    private void press(double padAge, boolean otherInput, double turretError, double x, double y, double headingDeg) {

        this.x = x;
        this.y = y;
        heading = headingDeg;
        startedAt = now;
        //spent also when it can't start: let go and press again
        if (!stopReason(trigger, padAge, otherInput, turretError, x, y, headingDeg).isEmpty()) {
            armedAt = now;
            rumble = LONG;
            return;
        }
        spent = burst;
        end = "";
        step = Step.SHOOT;
        since = now;
        permit = true;
    }

    private String stopReason(double trigger, double padAge, boolean otherInput, double turretError, double x, double y, double headingDeg) {

        if (stop) return "STOP on the laptop";
        if (!(now - wantAt <= WANT_SECONDS) || wantAt > now) return "laptop silent or unplugged";
        if (!eyes) return "the laptop doesn't see the HIVE";
        if (!(trigger >= PRESSED)) return "trigger let go";
        if (!(padAge <= PAD_SECONDS)) return "Driver Hub or gamepad lost";
        if (otherInput) return "a stick or another button";
        if (!(now - lastUpdate <= LOOP_SECONDS)) return "the robot's loop hung";
        if (!fault.isEmpty()) return fault;
        if (!(Math.hypot(x - this.x, y - this.y) <= MOVE_INCHES) || !(Math.abs(wrap(headingDeg - heading)) <= MOVE_DEGREES)) return "the robot moved";
        if (!(Math.abs(turretError) <= TURRET_DEGREES)) return "turret off the aim";
        if (wishBurst != burst) return "all seen";
        return now - startedAt > BURST_SECONDS ? "time is up" : "";
    }

    private static double wrap(double degrees) {

        double r = Math.toRadians(degrees);
        return Math.toDegrees(Math.atan2(Math.sin(r), Math.cos(r)));
    }

    private void finish(String why) {

        end = why;
        rumble = why.equals("all seen") ? TWICE : LONG;
        enter(Step.SETTLE);
    }

    //every change of step: shut, and only a press after it counts
    private void enter(Step next) {

        permit = false;
        armedAt = now;
        step = next;
        since = now;
        steadySince = Double.NaN;
    }

    private boolean alive() {
        return eyes && !stop && now - wantAt <= WANT_SECONDS && wantAt <= now;
    }

    private boolean there() {
        return still && near() && inRange();
    }

    private boolean near() {
        return Math.abs(distance - wishDistance) <= NEAR_INCHES;
    }

    private boolean inRange() {
        return distance >= MIN_DISTANCE && distance <= MAX_DISTANCE;
    }

    private boolean wished() {
        return alive() && wishBurst > spent && wishBalls >= 1 && wishBalls <= MAX_BALLS;
    }

    private boolean steady(boolean good) {

        if (!good) steadySince = Double.NaN;
        else if (Double.isNaN(steadySince)) steadySince = now;
        return good && now - steadySince >= STEADY_SECONDS;
    }

    private String speedProblem() {

        if (!(wishSpeed >= MIN_SPEED && wishSpeed <= limit)) return String.format(Locale.US, "speed %.0f is outside %.0f-%.0f", wishSpeed, MIN_SPEED, limit);
        double usual = tableSpeed(distance);
        return Math.abs(wishSpeed / usual - 1) <= SPEED_SHARE ? "" : String.format(Locale.US, "speed %.0f is over 12%% from the table's %.0f", wishSpeed, usual);
    }

    //what the wheel runs at
    private void spin() {

        if (step == Step.READY || step == Step.SHOOT || step == Step.SETTLE) return;
        if (step == Step.FAULT || step == Step.DONE || stop || !(now - wantAt <= SILENT_WHEEL_SECONDS) || !(wishSpeed > 0)) speed = 0;
        else speed = Math.max(MIN_SPEED, Math.min(limit, wishSpeed));
    }

    public boolean permit() {
        return permit;
    }

    //0 = wheel off
    public double speed() {

        if (step == Step.READY || step == Step.SHOOT || step == Step.SETTLE) return burstSpeed;
        return speed == speed ? speed : 0;
    }

    public Step step() {
        return step;
    }

    public int burst() {
        return burst;
    }

    //no burst up to this number is shot (again)
    public int spent() {
        return spent;
    }

    //why the last burst ended, "" while one runs
    public String endReason() {
        return end;
    }

    public String fault() {
        return fault;
    }

    //once a loop
    public int takeRumble() {

        int r = rumble;
        rumble = NONE;
        return r;
    }

    //---- by hand after the CAMERA page: shut until the trigger was seen up

    public void leavePage(double now) {

        this.now = now;
        if (step == Step.SHOOT) finish("the page was changed");
        enter(Step.WAIT_LAPTOP);
        speed = 0;
        hand = false;
    }

    //gamepad: what the OpMode sees in gamepad1
    public boolean byHand(double now, double trigger, double gamepad) {

        this.now = now;
        permit = false;
        if (gamepad < RELEASED && !(trigger >= RELEASED)) hand = true;
        return hand;
    }

    //---- the table

    public double tableSpeed(double distance) {

        if (!tableD.isEmpty()) return mine.velocity(tableD, tableV, ShooterConstants.FLYWHEEL_FIT_DEGREE, ShooterConstants.FLYWHEEL_FIT_EXTRAPOLATE_INCHES, distance);
        return match.velocity(ShooterConstants.FLYWHEEL_DISTANCES, ShooterConstants.FLYWHEEL_VELOCITIES, ShooterConstants.FLYWHEEL_FIT_DEGREE, ShooterConstants.FLYWHEEL_FIT_EXTRAPOLATE_INCHES, distance);
    }

    //every WANT with a table; only a new id (or its ok) does something. ok: it passed the laptop's check, so answer with the robot's own numbers; without, it's only what speeds are held against
    public void table(int id, boolean ok, double[] d, double[] v) {

        if (id <= 0 || d == null || v == null || id == seenId && ok == seenOk || step == Step.READY || step == Step.SHOOT || step == Step.SETTLE) return;
        seenId = id;
        seenOk = ok;
        double[] ds = rounded(d), vs = rounded(v);
        tableProblem = badTable(ds, vs);
        echo = new double[0];
        echoId = 0;
        if (!tableProblem.isEmpty()) return;
        List<Double> a = new ArrayList<>(), b = new ArrayList<>();
        for (int k = 0; k < ds.length; k++) {
            a.add(ds[k]);
            b.add(vs[k]);
        }
        tableD = a;
        tableV = b;
        if (!ok) return;
        echo = new double[ECHOES];
        for (int k = 0; k < ECHOES; k++) echo[k] = tableSpeed(ECHO_FROM + k * ECHO_STEP);
        echoId = id;
    }

    //as the result file will have them
    private static double[] rounded(double[] v) {

        double[] r = new double[v.length];
        for (int k = 0; k < v.length; k++) r[k] = Double.isNaN(v[k]) ? Double.NaN : Math.round(v[k] * 10) / 10.0;
        return r;
    }

    private static String badTable(double[] d, double[] v) {

        if (d.length != v.length || d.length < 2 || d.length > MAX_POINTS) return "a table has 2-" + MAX_POINTS + " distances with one speed each";
        boolean rose = false;
        double low = Double.POSITIVE_INFINITY, high = Double.NEGATIVE_INFINITY;
        for (int k = 0; k < d.length; k++) {
            if (!(d[k] >= MIN_DISTANCE && d[k] <= MAX_DISTANCE) || k > 0 && !(d[k] > d[k - 1])) return "distances have to rise inside 30-75 in";
            if (!(v[k] >= TABLE_MIN_SPEED && v[k] <= TOP_SPEED)) return "speeds have to be 800-2250";
            //down, then up: one dip. Down again after that is a second one
            low = Math.min(low, v[k]);
            if (v[k] > low + DIP_TICKS) rose = true;
            if (rose) high = Math.max(high, v[k]);
            if (rose && v[k] < high - DIP_TICKS) return "the speeds go down again after they rose";
        }
        return "";
    }

    //the robot's speeds at 33, 33.5 ... 72 in, empty if no table waits for echo_ok
    public double[] echo() {
        return echo;
    }

    public int echoId() {
        return echoId;
    }

    public String tableProblem() {
        return tableProblem;
    }

    //the laptop says the echo is right: true once, then the OpMode saves and calls saved()
    public boolean confirm(int id) {

        if (echoId == 0 || id != echoId || step == Step.READY || step == Step.SHOOT || step == Step.SETTLE) return false;
        echo = new double[0];
        echoId = 0;
        return true;
    }

    public void saved(int id, String problem) {

        tableProblem = problem;
        if (!problem.isEmpty()) return;
        savedId = id;
        enter(Step.DONE);
    }

    public int savedId() {
        return savedId;
    }

    public List<Double> distances() {
        return tableD;
    }

    public List<Double> speeds() {
        return tableV;
    }

    //---- one big sentence for the driver

    public String line() {

        switch (step) {
            case WAIT_LAPTOP:
                return "PLUG IN THE LAPTOP and start Shot Cam";
            case DRIVE:
                if (!alive()) return blind();
                if (Double.isNaN(wishDistance)) return "WAIT for the laptop";
                if (Double.isNaN(distance)) return String.format(Locale.US, "DRIVE TO %.0f in: no distance yet", wishDistance);
                //75.0 in at the 72 in stop: near enough, but out of the range, and nobody said to move (Shot Cam practice, 12-31)
                if (near() && inRange()) return "STOP the robot";
                return String.format(Locale.US, "DRIVE TO %.0f in: now %.0f, %.0f %s. LOAD %d", wishDistance, distance, Math.abs(distance - wishDistance), distance > wishDistance ? "closer" : "farther", MAX_BALLS);
            case AIM:
                if (!wished()) return "WAIT for the laptop";
                if (!onTarget) return "WAIT: turret still aiming";
                //the laptop sends no speed while it wants the robot closer or farther (REFUSED stays in: its page looks for the word)
                if (!(wishSpeed > 0)) return "REFUSED from here: MOVE as far as the laptop says";
                if (!speedProblem().isEmpty()) return "REFUSED: " + speedProblem();
                if (!(battery >= START_BATTERY)) return String.format(Locale.US, "BATTERY %.1f V: charge it", battery);
                return String.format(Locale.US, "WAIT: wheel %.0f of %.0f", wheel, wishSpeed);
            case READY:
                if (!told) return "ALMOST: keep still";
                return trigger >= RELEASED ? "LET GO, then hold RIGHT TRIGGER" : "HOLD RIGHT TRIGGER";
            case SHOOT:
                return "SHOOTING. Let go = stop";
            case SETTLE:
                return "DON'T MOVE, watching";
            case JUDGE:
                return "scoring...";
            case DONE:
                return "DONE: table saved. Connect and build to use it in matches";
            default:
                return fault;
        }
    }

    private String blind() {

        if (stop) return "STOPPED on the laptop";
        if (!(now - wantAt <= WANT_SECONDS)) return "LAPTOP: unplugged or silent. Plug it in at the spot";
        return "WAIT: the laptop doesn't see the HIVE";
    }
}
