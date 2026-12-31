package org.firstinspires.ftc.teamcode.Utility.ShotLink;

//the two lines of Shot Cam's link, exactly as SHOTLINK.md says. Pure
public final class ShotWire {

    public static final int PORT = 31666, VERSION = 1, MAX_LINE = 4096;

    private ShotWire() {}

    //what the laptop wants, all of it every time
    public static final class Want {

        public String session = "", app = "", side = "", line1 = "", line2 = "", shots = "";
        public long seq;
        //tx of the newest STATE it had read
        public double seen;
        public boolean eyes, stop, ok;
        public int burst, balls, tableId, echoOk, verifyIn, verifyBalls;
        public double distance = Double.NaN, speed = Double.NaN, angle = Double.NaN, gain = Double.NaN;
        //null without a table
        public double[] d, s;
    }

    //null: not a WANT
    public static Want parse(byte[] b, int from, int length) {

        FlatJson j = length > MAX_LINE ? null : FlatJson.parse(b, from, length);
        if (j == null || j.whole("v") != VERSION || j.whole("seq") < 0 || !j.hasText("session")) return null;
        double seen = j.number("seen"), stop = j.number("stop"), eyes = j.number("eyes");
        if (Double.isNaN(seen) || Double.isNaN(stop) || Double.isNaN(eyes)) return null;
        Want w = new Want();
        w.session = j.text("session");
        w.app = cut(j.text("app"), 40);
        w.seq = j.whole("seq");
        w.seen = seen;
        w.eyes = Math.abs(eyes - 1) <= 0;
        w.stop = Math.abs(stop) > 0;
        w.burst = small(j, "burst");
        w.balls = small(j, "balls");
        w.distance = j.number("dist");
        w.speed = j.number("speed");
        w.side = cut(j.text("side"), 20);
        w.line1 = cut(j.text("l1"), 60);
        w.line2 = cut(j.text("l2"), 60);
        w.tableId = small(j, "table_id");
        w.ok = small(j, "ok") == 1;
        w.echoOk = small(j, "echo_ok");
        w.angle = j.number("angle");
        w.gain = j.number("gain");
        w.verifyIn = small(j, "verify_in");
        w.verifyBalls = small(j, "verify_balls");
        w.shots = j.text("shots");
        w.d = j.list("d");
        w.s = j.list("s");
        if (w.d == null || w.s == null) w.d = w.s = null;
        return w;
    }

    //0 if it's missing or not a whole number up to a million
    private static int small(FlatJson j, String key) {

        long v = j.whole(key);
        return v < 0 || v > 1000000 ? 0 : (int) v;
    }

    private static String cut(String s, int most) {
        return s.length() > most ? s.substring(0, most) : s;
    }

    //several can come between two loops: the newest counts, but a STOP or a blind moment among them isn't lost
    public static Want merge(Want waiting, Want newer) {

        if (waiting == null) return newer;
        newer.stop |= waiting.stop;
        newer.eyes &= waiting.eyes;
        return newer;
    }

    //one loop of the robot. The loop fills one, the ring keeps copies
    public static final class State {

        public String alliance = "", step = "INIT", end = "", fault = "", line = "", tableProblem = "";
        public double t, x, y, heading, vx, vy, omega, turretX, turretY, turret, turretError, distance, phi, target, wheel, count1, count2, countTime, power, blockerTime, trigger, padMs, battery, top, poseAge, sinceRelocalized, loopMs;
        public boolean onTarget, still, permit, blocker;
        public int burst, spent, contacts, tableSaved, echoId;
        //never changed once it is in here
        public double[] echo = new double[0];

        public void copy(State s) {

            alliance = s.alliance;
            step = s.step;
            end = s.end;
            fault = s.fault;
            line = s.line;
            tableProblem = s.tableProblem;
            t = s.t;
            x = s.x;
            y = s.y;
            heading = s.heading;
            vx = s.vx;
            vy = s.vy;
            omega = s.omega;
            turretX = s.turretX;
            turretY = s.turretY;
            turret = s.turret;
            turretError = s.turretError;
            distance = s.distance;
            phi = s.phi;
            target = s.target;
            wheel = s.wheel;
            count1 = s.count1;
            count2 = s.count2;
            countTime = s.countTime;
            power = s.power;
            blockerTime = s.blockerTime;
            trigger = s.trigger;
            padMs = s.padMs;
            battery = s.battery;
            top = s.top;
            poseAge = s.poseAge;
            sinceRelocalized = s.sinceRelocalized;
            loopMs = s.loopMs;
            onTarget = s.onTarget;
            still = s.still;
            permit = s.permit;
            blocker = s.blocker;
            burst = s.burst;
            spent = s.spent;
            contacts = s.contacts;
            tableSaved = s.tableSaved;
            echoId = s.echoId;
            echo = s.echo;
        }
    }

    //n: number of this STATE. tx: now. seq, rx: the last WANT and when it came
    public static void write(StringBuilder b, State s, String session, long n, double tx, long seq, double rx) {

        b.append("{\"v\":").append(VERSION);
        text(b, "session", session);
        b.append(",\"n\":").append(n);
        number(b, "t", s.t, 6);
        number(b, "tx", tx, 6);
        b.append(",\"rx_seq\":").append(seq);
        number(b, "rx_t", rx, 6);
        text(b, "alliance", s.alliance);
        text(b, "step", s.step);
        b.append(",\"burst\":").append(s.burst).append(",\"spent\":").append(s.spent);
        text(b, "end", s.end);
        number(b, "x", s.x, 3);
        number(b, "y", s.y, 3);
        number(b, "h", s.heading, 3);
        number(b, "vx", s.vx, 2);
        number(b, "vy", s.vy, 2);
        number(b, "om", s.omega, 2);
        number(b, "tx_in", s.turretX, 3);
        number(b, "ty_in", s.turretY, 3);
        number(b, "turret", s.turret, 3);
        number(b, "turret_err", s.turretError, 3);
        number(b, "dist", s.distance, 3);
        number(b, "phi", s.phi, 2);
        flag(b, "on", s.onTarget);
        flag(b, "still", s.still);
        number(b, "target", s.target, 1);
        number(b, "wheel", s.wheel, 1);
        number(b, "c1", s.count1, 1);
        number(b, "c2", s.count2, 1);
        number(b, "ct", s.countTime, 6);
        number(b, "power", s.power, 3);
        b.append(",\"contacts\":").append(s.contacts);
        flag(b, "permit", s.permit);
        flag(b, "blocker", s.blocker);
        number(b, "open_t", s.blockerTime, 6);
        number(b, "trigger", s.trigger, 2);
        number(b, "pad_ms", s.padMs, 0);
        number(b, "battery", s.battery, 2);
        number(b, "top", s.top, 0);
        number(b, "pose_age", s.poseAge, 1);
        number(b, "pose_in", s.sinceRelocalized, 0);
        number(b, "loop_ms", s.loopMs, 1);
        text(b, "fault", s.fault);
        text(b, "line", s.line);
        b.append(",\"table_saved\":").append(s.tableSaved);
        text(b, "table_bad", s.tableProblem);
        b.append(",\"echo_id\":").append(s.echoId).append(",\"echo\":[");
        for (int k = 0; k < s.echo.length; k++) {
            if (k > 0) b.append(',');
            fixed(b, s.echo[k], 3);
        }
        b.append("]}\n");
    }

    private static void text(StringBuilder b, String key, String s) {
        FlatJson.quote(b.append(",\"").append(key).append("\":"), s);
    }

    private static void flag(StringBuilder b, String key, boolean v) {
        b.append(",\"").append(key).append("\":").append(v ? '1' : '0');
    }

    private static void number(StringBuilder b, String key, double v, int decimals) {
        fixed(b.append(",\"").append(key).append("\":"), v, decimals);
    }

    //String.format makes too much garbage for every loop
    static void fixed(StringBuilder b, double v, int decimals) {

        if (Double.isNaN(v) || Math.abs(v) > 1e11) {
            b.append("null");
            return;
        }
        long scale = 1;
        for (int k = 0; k < decimals; k++) scale *= 10;
        long whole = Math.round(Math.abs(v) * scale);
        if (v < 0 && whole > 0) b.append('-');
        b.append(whole / scale);
        if (decimals == 0) return;
        b.append('.');
        long rest = whole % scale;
        for (long digit = scale / 10; digit > 0; digit /= 10) b.append((char) ('0' + rest / digit % 10));
    }
}
