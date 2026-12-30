package org.athletech.sim.scenarios;

import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelActuator;
import com.qualcomm.robotcore.hardware.DcMotorEx;
import com.qualcomm.robotcore.hardware.DcMotorSimple;
import com.qualcomm.robotcore.hardware.HardwareMap;

import org.athletech.sim.robotcode.SimClock;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.Flywheel;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelModel;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.WheelTuneEngine;
import org.junit.Test;

import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Random;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertTrue;
import static org.junit.Assert.fail;

//the real WheelTuneEngine on the real Flywheel, on a stand-in robot with its own physics (two motors, soft-knee drive, coulomb +
//linear + windage friction, battery resistance). Nothing here uses FlywheelModel to make the truth
public class WheelTuneEngineTest {

    private static final double H = 0.001, TOP_SPEED = 2100, LIMIT_SECONDS = 180;
    private static final double[] TABLE = {1440, 1500, 1580, 1660, 1720};
    //the engine's CHECK limits
    private static final double OVERSHOOT = 40, SETTLE_BAND = 20, SETTLE_STAY = 0.4, SETTLE_SECONDS = 1.0, HOLD_SECONDS = 1, HOLD_RMS = 15, SHAKE = 0.9;
    private static final double CHECK_SECONDS = 8;

    enum Fault {NONE, REVERSED_2, REVERSED_2_POWER, DEAD_2, UNPLUGGED_ENCODER_2, UNPLUGGED_ENCODER_1, BACKWARD_ENCODER_1, ENCODER_1_DIES, ENCODER_2_DIES, JAMMED, BATTERY_DYING}

    static final class Config {

        long seed = 1;
        double accel = 105, kv = 0.0019, ks = 0.6, f0 = 0.4, f1 = 0.15, f2 = 0.45, knee = 2;
        double openVolts = 12.8, resistance = 0.04, voltsPerSecond = 0.002, leastVolts = 5;
        double warm = 0.1, warmSeconds = 40;
        //drag that comes and goes, volts sd and seconds (the real wheel: ~0.25 V, 1-2 s)
        double wander = 0, wanderSeconds = 1.5;
        //a belt that catches: how often a second, and the most volts of drag one adds for 0.04-0.12 s
        double catches = 0, catchVolts = 0;
        //encoder 2 unplugged, and the dashboard's ALLOW_ONE_ENCODER on
        boolean oneEncoder;
        boolean allowOneEncoder;
        //when an encoder dies
        double diesAt = 14;
        Fault fault = Fault.NONE;
        //volts more it takes to start the wheel from standing still
        double stuck = 0;

        static Config random(long seed) {

            //neighbouring seeds draw nearly the same first number
            Random r = new Random(seed * 0x9E3779B97F4A7C15L);
            Config c = new Config();
            c.seed = seed;
            c.accel = 60 + 190 * r.nextDouble();
            double friction;
            double hold;
            do {
                hold = 2.5 + 4.5 * r.nextDouble();
                c.kv = 0.0012 + 0.0028 * r.nextDouble();
                c.ks = 0.3 + 0.6 * r.nextDouble();
                friction = hold - c.ks - c.kv * 1500;
            }
            while (friction < 0.4 || friction > 2.2);
            double standing = 0.3 + 0.3 * r.nextDouble();
            double linear = 0.3 * r.nextDouble();
            c.f0 = friction * standing;
            c.f1 = friction * linear;
            c.f2 = friction * (1 - standing - linear);
            //the runs on the real wheel show a toe this wide (~0.4-0.8 V of drive left where a hard one has none)
            c.knee = 1.5 + 1.3 * r.nextDouble();
            c.openVolts = 12 + 1.4 * r.nextDouble();
            c.resistance = 0.02 + 0.06 * r.nextDouble();
            c.voltsPerSecond = 0.001 + 0.004 * r.nextDouble();
            c.warm = 0.25 * r.nextDouble();
            return c;
        }

        @Override
        public String toString() {
            return String.format(Locale.US, "seed %d: accel %.0f, kv %.5f, ks %.2f, friction %.2f+%.2f+%.2f, open %.1f V, r %.3f, warm %.2f%s", seed, accel, kv, ks, f0, f1, f2, openVolts, resistance, warm, oneEncoder ? ", one encoder" : "");
        }
    }

    static final class Rig {

        final Config c;
        final Random noise;
        final Motor first, second;
        double time, w, position, bus, top, extra, lowest = 99, caught, caughtUntil;
        private static final int RING = 256;
        private final double[] past = new double[RING];
        private int newest;

        Rig(Config c) {

            this.c = c;
            noise = new Random(c.seed * 31 + 5);
            //both directions in the constants are right for this robot, unless motor 2 is the one mounted wrong
            first = new Motor(this, rightWay(FlywheelConstants.FLYWHEEL_MOTOR_DIRECTION));
            second = new Motor(this, (c.fault == Fault.REVERSED_2 || c.fault == Fault.REVERSED_2_POWER ? -1 : 1) * rightWay(FlywheelConstants.FLYWHEEL_MOTOR_2_DIRECTION));
            second.powerCut = c.fault == Fault.DEAD_2;
            second.encoderOff = c.oneEncoder || c.fault == Fault.UNPLUGGED_ENCODER_2;
            first.encoderOff = c.fault == Fault.UNPLUGGED_ENCODER_1;
            //mirrored as on the robot. REVERSED_2_POWER: only the push is backward, the encoder still follows the wheel
            second.encoderSign = FlywheelActuator.secondEncoderSign() * (c.fault == Fault.REVERSED_2_POWER ? -1 : 1);
            first.encoderSign = c.fault == Fault.BACKWARD_ENCODER_1 ? -1 : 1;
            bus = open();
        }

        private static int rightWay(DcMotorSimple.Direction direction) {
            return direction == DcMotorSimple.Direction.FORWARD ? 1 : -1;
        }

        double open() {

            double start = c.fault == Fault.BATTERY_DYING ? 9.6 : c.openVolts;
            double fall = c.fault == Fault.BATTERY_DYING ? 0.12 : c.voltsPerSecond;
            return Math.max(c.fault == Fault.BATTERY_DYING ? c.leastVolts : 11.5, start - fall * time);
        }

        double resistance() {
            return c.fault == Fault.BATTERY_DYING ? 0.35 : c.resistance;
        }

        double friction(double speed, double at) {

            double r = Math.abs(speed) / 1500;
            return (c.f0 + c.f1 * r + c.f2 * r * r) * (1 + c.warm * Math.exp(-at / c.warmSeconds));
        }

        //quadratic toe instead of a hard zero: a PWM'd motor can't push current backward
        private double toe(double x) {

            if (x >= c.knee) return x;
            if (x <= -c.knee) return 0;
            return (x + c.knee) * (x + c.knee) / (4 * c.knee);
        }

        //volts of torque from one motor: applied is power x bus in the wheel's direction
        double drive(double applied, double speed) {

            if (applied == 0) return 0; //exact ok: a command compared to 0
            if (applied * speed < 0) return applied - c.kv * speed;
            double sign = Math.signum(applied);
            return sign * toe(Math.abs(applied) - c.kv * Math.abs(speed) - c.ks);
        }

        void step() {

            double a1 = first.applied(bus), a2 = second.applied(bus);
            double u1 = first.powerCut ? 0 : drive(a1, w), u2 = second.powerCut ? 0 : drive(a2, w);
            double drive = (u1 + u2) / 2;
            extra += -extra * H / c.wanderSeconds + c.wander * Math.sqrt(2 * H / c.wanderSeconds) * noise.nextGaussian();
            if (c.catches > 0 && w > 0 && time > caughtUntil && noise.nextDouble() < c.catches * H) {
                caught = c.catchVolts * (0.4 + 0.6 * noise.nextDouble());
                caughtUntil = time + 0.04 + 0.08 * noise.nextDouble();
            }
            double drag = Math.max(0.1, friction(w, time) + extra + (time < caughtUntil ? caught : 0));
            if (c.fault == Fault.JAMMED) w = 0;
            else if (w == 0) {
                if (Math.abs(drive) > drag + c.stuck) w += c.accel * (drive - Math.signum(drive) * drag) * H;
            }
            else {
                double next = w + c.accel * (drive - Math.signum(w) * drag) * H;
                w = next * w < 0 ? 0 : next;
            }
            position += w * H;
            top = Math.max(top, Math.abs(w));
            double amps = (Math.abs(first.power * u1) + Math.abs(second.power * u2)) / 1.4;
            if (c.fault == Fault.JAMMED) amps = (Math.abs(first.power * a1) + Math.abs(second.power * a2)) / 1.4;
            bus = Math.max(c.leastVolts, open() - resistance() * amps);
            lowest = Math.min(lowest, bus);
            time += H;
            newest = (newest + 1) % RING;
            past[newest] = position;
            first.settle();
            second.settle();
            if (time >= c.diesAt && c.fault == Fault.ENCODER_1_DIES) first.die();
            if (time >= c.diesAt && c.fault == Fault.ENCODER_2_DIES) second.die();
        }

        double amps(Motor m) {
            return m.powerCut ? 0 : Math.max(0, Math.abs(m.applied(bus)) - c.kv * Math.abs(w)) / 1.4;
        }

        double positionAgo(int millis) {
            return past[(newest - millis + RING) % RING];
        }

        //power x volts that holds this speed now, both motors alike
        double trueHoldVolts(double speed) {

            double low = 0, high = 20;
            for (int k = 0; k < 60; k++) {
                double mid = (low + high) / 2;
                if (drive(mid, speed) < friction(speed, time)) low = mid;
                else high = mid;
            }
            return (low + high) / 2;
        }

        double trueAccel(double speed, double volts) {
            return c.accel * (drive(volts, speed) - friction(speed, time));
        }
    }

    static final class Motor implements DcMotorEx {

        private final Rig rig;
        //+1 when a FORWARD motor turns the wheel forward
        private final int mount;
        boolean powerCut, encoderOff, encoderDead;
        private int stuckAt;
        int encoderSign = 1;
        double power;
        private double pending;
        private int delay;
        private Direction direction = Direction.FORWARD;
        private RunMode mode = RunMode.RUN_WITHOUT_ENCODER;

        Motor(Rig rig, int mount) {

            this.rig = rig;
            this.mount = mount;
        }

        private int sign() {
            return (direction == Direction.FORWARD ? 1 : -1) * mount;
        }

        double applied(double volts) {
            return sign() * power * volts;
        }

        //a command lands a few ms after it's sent
        void settle() {
            if (delay > 0 && --delay == 0) power = pending;
        }

        //the count stays where it was
        void die() {

            if (!encoderDead) stuckAt = getCurrentPosition();
            encoderDead = true;
        }

        private double counts(int ago) {
            return Math.floor(rig.positionAgo(ago) * 0.5);
        }

        @Override
        public int getCurrentPosition() {

            if (encoderDead) return stuckAt;
            return encoderOff ? 0 : (int) (sign() * encoderSign * counts(0));
        }

        //the hub's: whole motor counts over 50 ms, read a bit late
        @Override
        public double getVelocity() {
            return encoderOff || encoderDead ? 0 : sign() * encoderSign * (counts(12) - counts(62)) / 0.05;
        }

        @Override
        public void setPower(double power) {

            pending = Math.max(-1, Math.min(1, power));
            delay = 5;
        }

        @Override
        public double getPower() {
            return pending;
        }

        @Override
        public void setDirection(Direction direction) {
            this.direction = direction;
        }

        @Override
        public Direction getDirection() {
            return direction;
        }

        @Override
        public void setMode(RunMode mode) {
            this.mode = mode;
        }

        @Override
        public RunMode getMode() {
            return mode;
        }

        @Override
        public void setZeroPowerBehavior(ZeroPowerBehavior zeroPowerBehavior) {}
    }

    static final class Run implements AutoCloseable {

        final Rig rig;
        final SimClock clock = new SimClock();
        final Flywheel flywheel;
        private final Random loops;
        private double nextLoop;
        WheelTuneEngine engine;

        Run(Config config) {

            rig = new Rig(config);
            loops = new Random(config.seed * 17 + 3);
            HardwareMap map = new HardwareMap();
            map.simVoltageSensor = () -> rig.bus + 0.02 * rig.noise.nextGaussian();
            flywheel = new Flywheel(rig.first, rig.second);
            flywheel.initVoltageSensor(map);
            //as every OpMode does right after making it
            flywheel.setVelocityPIDVSCoefficients(FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS);
        }

        //true at the start of a robot loop, with the clock set to it
        boolean tick() {

            rig.step();
            if (rig.time < nextLoop) return false;
            nextLoop = rig.time + 0.025 + 0.02 * loops.nextDouble();
            clock.set(rig.time);
            return true;
        }

        WheelTuneEngine tune() {

            engine = new WheelTuneEngine(flywheel, FlywheelModel.fromConstants(), TABLE);
            engine.allowOneEncoder = rig.c.oneEncoder || rig.c.allowOneEncoder;
            engine.amps1 = () -> rig.amps(rig.first);
            engine.amps2 = () -> rig.amps(rig.second);
            while (rig.time < LIMIT_SECONDS && !ended()) {
                if (tick()) engine.update(rig.time);
            }
            return engine;
        }

        private boolean ended() {
            return engine.stage == WheelTuneEngine.Stage.DONE || engine.stage == WheelTuneEngine.Stage.FAILED;
        }

        @Override
        public void close() {
            clock.close();
        }
    }

    private static String report(Run run) {

        WheelTuneEngine e = run.engine;
        return e.stage + " after " + Math.round(run.rig.time) + " s, status '" + e.status + "', failure '" + e.failure + "', history " + e.history;
    }

    //what's wrong with this wheel's tune, "" if nothing
    private static String check(Config config) {

        StringBuilder wrong = new StringBuilder();
        try (Run run = new Run(config)) {
            WheelTuneEngine e = run.tune();
            if (e.stage != WheelTuneEngine.Stage.DONE || !e.valid) return report(run);
            if (run.rig.top > TOP_SPEED) wrong.append(" top speed ").append(Math.round(run.rig.top));
            double holdError = e.model.holdVolts(1450, 0) - run.rig.trueHoldVolts(1450);
            if (!(Math.abs(holdError) <= 0.4)) wrong.append(String.format(Locale.US, " hold volts at 1450 off %.2f", holdError));
            double truth = run.rig.trueAccel(1000, 11.5);
            double kept = e.model.acceleration(1000, 1, 11.5, 0);
            if (!(Math.abs(kept / truth - 1) <= 0.12)) wrong.append(String.format(Locale.US, " full-power accel %.0f, truth %.0f", kept, truth));
            Map<String, String> result = e.result();
            if (!"true".equals(result.get("valid"))) wrong.append(" result valid=").append(result.get("valid"));
            if (!String.valueOf(!config.oneEncoder).equals(result.get("second_encoder"))) wrong.append(" second_encoder=").append(result.get("second_encoder"));
            wrong.append(closedLoop(run));
        }
        return wrong.toString();
    }

    //the kept gains on the true wheel, judged like the engine's CHECK: hold the low speed, step up, step down
    private static String closedLoop(Run run) {

        Flywheel f = run.flywheel;
        WheelTuneEngine e = run.engine;
        f.setModel(e.model);
        f.setVelocityPIDVSCoefficients(e.gains);
        f.runMotor(Flywheel.RunningMotor.ENABLE);
        f.reset();
        f.setVelocity(TABLE[0], true);
        double start = run.rig.time;
        while (run.rig.time < start + 8) if (run.tick()) f.update();
        return step(run, TABLE[TABLE.length - 1], "up") + step(run, TABLE[0], "down");
    }

    private static String step(Run run, double target, String name) {

        Flywheel f = run.flywheel;
        f.setVelocity(target, true);
        double start = run.rig.time, inBand = Double.NaN, settled = Double.NaN;
        double overshoot = 0, squares = 0, volts = 0, voltsSquared = 0;
        int held = 0;
        while (run.rig.time < start + CHECK_SECONDS) {

            if (!run.tick()) continue;
            f.update();
            double t = run.rig.time, error = run.rig.w - target;
            if (name.equals("up")) overshoot = Math.max(overshoot, error);
            if (Double.isNaN(settled)) {

                if (Math.abs(error) > SETTLE_BAND) inBand = Double.NaN;
                else if (Double.isNaN(inBand)) inBand = t;
                else if (t - inBand >= SETTLE_STAY) settled = inBand;
                continue;
            }
            double sent = f.getMotorPower() * f.getFilteredVolts();
            squares += error * error;
            volts += sent;
            voltsSquared += sent * sent;
            held++;
            if (t - settled - SETTLE_STAY >= HOLD_SECONDS) break;
        }
        if (held == 0) return String.format(Locale.US, " step %s: never settled at %.0f (at %.0f)", name, target, run.rig.w);
        double settle = settled - start, rms = Math.sqrt(squares / held);
        double shake = Math.sqrt(Math.max(0, voltsSquared / held - (volts / held) * (volts / held)));
        //like the engine, the settle time counts going up only: down it just coasts
        if (overshoot <= OVERSHOOT && (!name.equals("up") || settle <= SETTLE_SECONDS) && rms <= HOLD_RMS && shake <= SHAKE) return "";
        return String.format(Locale.US, " step %s: overshoot %.0f, settle %.2f s, hold rms %.1f, shake %.2f V", name, overshoot, settle, rms, shake);
    }

    @Test
    public void twentyFourWheelsEndTunedAndRight() {

        List<String> wrong = new ArrayList<>();
        for (int i = 0; i < 24; i++) {
            Config c = Config.random(100 + i);
            String problem = check(c);
            if (!problem.isEmpty()) wrong.add(c + " ->" + problem);
        }
        if (!wrong.isEmpty()) fail(wrong.size() + " of 24 wheels:\n" + String.join("\n", wrong));
    }

    //only with the dashboard flag: both encoders are the normal case
    @Test
    public void oneEncoderStillTunesWhenAllowed() {

        List<String> wrong = new ArrayList<>();
        for (int i = 0; i < 8; i++) {
            Config c = Config.random(300 + i);
            c.oneEncoder = true;
            String problem = check(c);
            if (!problem.isEmpty()) wrong.add(c + " ->" + problem);
        }
        if (!wrong.isEmpty()) fail(wrong.size() + " of 8 wheels:\n" + String.join("\n", wrong));
    }

    private static Config broken(Fault fault) {

        Config c = new Config();
        c.fault = fault;
        c.seed = 40 + fault.ordinal();
        return c;
    }

    //fails, never DONE, motors off, and the message holds every one of these (regex, lower case)
    private static void failsNaming(Fault fault, String... causes) {
        failsNaming(broken(fault), causes);
    }

    private static void failsNaming(Config config, String... causes) {

        Fault fault = config.fault;
        try (Run run = new Run(config)) {
            WheelTuneEngine e = run.tune();
            assertEquals(fault + ": " + report(run), WheelTuneEngine.Stage.FAILED, e.stage);
            assertTrue(fault + " must not be valid", !e.valid);
            assertTrue(fault + " must not write valid=true", !"true".equals(e.result().get("valid")));
            String said = e.failure.toLowerCase(Locale.US);
            for (String cause : causes) assertTrue(fault + " should say /" + cause + "/, said: " + e.failure, said.matches("(?s).*(" + cause + ").*"));
            for (int k = 0; k < 2000; k++) if (run.tick()) e.update(run.rig.time);
            assertEquals(fault + ": it came back from FAILED", WheelTuneEngine.Stage.FAILED, e.stage);
            assertEquals(fault + ": shooter power", 0, run.rig.first.getPower(), 0);
            assertEquals(fault + ": shooter2 power", 0, run.rig.second.getPower(), 0);
            assertTrue(fault + ": top speed " + run.rig.top, run.rig.top <= TOP_SPEED);
        }
    }

    @Test
    public void reversedSecondMotorIsNamed() {
        failsNaming(Fault.REVERSED_2, "shooter2|motor.2", "revers|backward|direction|wrong way");
    }

    @Test
    public void secondMotorPushingBackwardIsNamed() {
        failsNaming(Fault.REVERSED_2_POWER, "motor.2", "backward|direction");
    }

    //2028-06-29 17:29: each motor alone stalled at 6-9 A and it blamed the cables
    @Test
    public void aWheelOneMotorCantStartStillTunes() {

        Config c = new Config();
        c.stuck = 6.5;
        try (Run run = new Run(c)) {
            WheelTuneEngine e = run.tune();
            assertEquals(report(run), WheelTuneEngine.Stage.DONE, e.stage);
            assertTrue(e.valid);
        }
    }

    //Pranav 12-29: "the flywheel does have a good amount of friction"
    @Test
    public void aWheelWithALotOfFrictionTunes() {

        for (double friction : new double[] {2.5, 3.5, 4.5}) {
            for (double accel : new double[] {80, 105, 150}) {
                Config c = new Config();
                c.seed = (long) (100 * friction + accel);
                c.accel = accel;
                c.f0 = 0.6 * friction;
                c.f1 = 0.1 * friction;
                c.f2 = 0.3 * friction;
                c.stuck = 4;
                try (Run run = new Run(c)) {
                    WheelTuneEngine e = run.tune();
                    assertEquals(report(run), WheelTuneEngine.Stage.DONE, e.stage);
                    assertEquals(report(run), run.rig.trueHoldVolts(1450), e.model.holdVolts(1450, 0), 0.4);
                }
            }
        }
    }

    //as fitted on the 2028-06-29 17:53 run, with its wander
    @Test
    public void theRealDraggingWheelTunes() {

        for (int seed = 1; seed <= 40; seed++) {
            Config c = new Config();
            c.seed = seed;
            c.accel = 125;
            c.kv = 0.0022;
            c.ks = 0.3;
            c.f0 = 1.6;
            c.f1 = 3.2;
            c.f2 = 0.5;
            c.stuck = 4;
            c.wander = 0.25;
            //the log: 13.2 V resting, 11.3-11.6 V at 0.9 power
            c.resistance = 0.2;
            c.openVolts = seed % 2 == 0 ? 13.2 : 12.5;
            try (Run run = new Run(c)) {
                WheelTuneEngine e = run.tune();
                System.out.println("DRAGGING seed " + seed + " lowest bus " + run.rig.lowest + ": " + e.status + " " + e.history);
                assertEquals("seed " + seed + ": " + report(run), WheelTuneEngine.Stage.DONE, e.stage);
                assertEquals(report(run), run.rig.trueHoldVolts(1450), e.model.holdVolts(1450, 0), 0.6);
                assertEquals(report(run), 1, e.model.accelPerVolt / c.accel, 0.12);
            }
        }
    }

    //Pranav 12-29: "the belts are fried and drag and catch, i still want it all to work"
    @Test
    public void aWheelWhoseBeltsCatchTunes() {

        StringBuilder failed = new StringBuilder();
        for (int seed = 1; seed <= 40; seed++) {
            Config c = new Config();
            c.seed = seed;
            c.accel = 125;
            c.kv = 0.0022;
            c.ks = 0.3;
            c.f0 = 1.6;
            c.f1 = 3.2;
            c.f2 = 0.5;
            c.stuck = seed % 3 == 0 ? 6.5 : 4;
            c.wander = 0.3;
            c.resistance = 0.2;
            c.openVolts = seed % 2 == 0 ? 13.2 : 12.5;
            c.catches = seed % 4 < 2 ? 1 : 2.5;
            c.catchVolts = seed % 4 % 2 == 0 ? 4 : 8;
            try (Run run = new Run(c)) {
                WheelTuneEngine e = run.tune();
                System.out.println("CATCHING seed " + seed + " " + c.catches + "/s of " + c.catchVolts + " V, " + Math.round(run.rig.time) + " s: " + e.status + " " + e.history);
                if (e.stage != WheelTuneEngine.Stage.DONE) failed.append(seed).append(": ").append(e.failure).append("\n");
            }
        }
        assertEquals(failed.toString(), 0, failed.length());
    }

    @Test
    public void poweredMotorsOnAHeldWheelDontBlameTheCables() {

        Config c = new Config();
        c.stuck = 30;
        try (Run run = new Run(c)) {
            WheelTuneEngine e = run.tune();
            assertEquals(WheelTuneEngine.Stage.FAILED, e.stage);
            assertTrue(e.failure, e.failure.contains("get power") && e.failure.contains("holds it") && !e.failure.contains("cable"));
        }
    }

    @Test
    public void deadSecondMotorIsNamed() {
        failsNaming(Fault.DEAD_2, "shooter2|motor 2", "dead|power|cable|did ?n.t turn|not turn|drives nothing");
    }

    @Test
    public void unpluggedSecondEncoderIsNamed() {
        failsNaming(Fault.UNPLUGGED_ENCODER_2, "shooter2", "encoder", "cable");
    }

    @Test
    public void unpluggedFirstEncoderIsNamed() {
        failsNaming(Fault.UNPLUGGED_ENCODER_1, "shooter(?!2)", "encoder", "cable");
    }

    //it may finish the run on the good one, but never keeps the result
    @Test
    public void encoderDyingMidRunIsNamed() {

        for (double at : new double[] {9, 14, 22, 30}) {
            for (Fault f : new Fault[] {Fault.ENCODER_1_DIES, Fault.ENCODER_2_DIES}) {
                Config c = broken(f);
                c.diesAt = at;
                failsNaming(c, f == Fault.ENCODER_1_DIES ? "shooter(?!2)" : "shooter2", "encoder", "cable");
            }
        }
    }

    @Test
    public void unpluggedEncoderIsAllowedWithTheFlag() {

        for (Fault f : new Fault[] {Fault.UNPLUGGED_ENCODER_1, Fault.UNPLUGGED_ENCODER_2}) {
            Config c = broken(f);
            c.allowOneEncoder = true;
            try (Run run = new Run(c)) {
                WheelTuneEngine e = run.tune();
                assertEquals(f + ": " + report(run), WheelTuneEngine.Stage.DONE, e.stage);
                assertTrue(e.valid);
                assertEquals("false", e.result().get("second_encoder"));
                assertTrue("top speed " + run.rig.top, run.rig.top <= TOP_SPEED);
            }
        }
    }

    @Test
    public void backwardFirstEncoderIsNamed() {
        failsNaming(Fault.BACKWARD_ENCODER_1, "shooter(?!2)|motor 1|encoder 1", "encoder|direction|backward|revers");
    }

    @Test
    public void jammedWheelIsNamed() {
        failsNaming(Fault.JAMMED, "jam|stuck|did ?n.t (turn|move)|not (turn|mov)|never (turn|mov)");
    }

    @Test
    public void dyingBatteryIsNamed() {
        failsNaming(Fault.BATTERY_DYING, "battery");
    }
}
