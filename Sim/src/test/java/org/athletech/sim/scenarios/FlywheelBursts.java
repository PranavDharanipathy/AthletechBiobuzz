package org.athletech.sim.scenarios;

import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelActuator;
import org.athletech.sim.config.MeasuredPlant;
import com.qualcomm.robotcore.hardware.DcMotorEx;
import com.qualcomm.robotcore.hardware.HardwareMap;

import org.athletech.sim.robotcode.SimClock;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FeedGate;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.Flywheel;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelModel;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelPIDVSCoefficients;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Random;

//a match's worth of bursts against the real Flywheel (and FeedGate). The wheel is written here from the physics, not taken from
//FlywheelModel: two motors on the battery through the PWM (no current backward while pushing, full braking on negative power, open at
//0), belt friction, a sagging battery, a 50 ms count on each encoder read a bit late, the command landing mid-loop, jittery loops
final class FlywheelBursts {

    static final double H = 0.001, WINDOW = 0.05;

    static final class Config {

        boolean observer = true, gate;
        long seed = 1;
        double seconds = 300, burstsEvery = 6, balls = 3;
        //sudoxE as measured (Sim/data/sudoxe_plant.properties), which the code's model may not match
        double accel = MeasuredPlant.get("fly.accel"), kv = MeasuredPlant.get("fly.kv"), ks = MeasuredPlant.get("fly.ks"), coast, readAgeMax = MeasuredPlant.get("fly.readAgeMax"), rInternal = MeasuredPlant.get("fly.rInternal"), rMotor = MeasuredPlant.get("fly.rMotor");
        double startVolts = MeasuredPlant.get("fly.startVolts"), endVolts = MeasuredPlant.get("fly.endVolts"), startLoad = MeasuredPlant.get("fly.startLoad"), endLoad = MeasuredPlant.get("fly.endLoad"), driveAmps = MeasuredPlant.get("fly.driveAmps"), drivePerSecond = 0.5;
        double ballDrop = MeasuredPlant.get("fly.ballDrop"), ballDropSpread = MeasuredPlant.get("fly.ballDropSpread"), ballSeconds = 0.025;
        double f0 = MeasuredPlant.get("fly.f0"), f1 = MeasuredPlant.get("fly.f1"), f2 = MeasuredPlant.get("fly.f2"), fade = MeasuredPlant.get("fly.fade"), readNoise = MeasuredPlant.get("fly.readNoise");
        double doubleShare = MeasuredPlant.get("fly.doubleShare"), doubleGap = MeasuredPlant.get("fly.doubleGap"), minDrop = 10, minInterval = 0.03;
        //s sd: how wrong the time the code has for a count is (~0.8-1 in the 2028-06-29 Autotuner log)
        double countJitter;
        //a belt that catches: how often a second, most volts of drag for 0.04-0.12 s
        double catches, catchVolts;
        //false: the second motor's encoder is unplugged
        boolean secondEncoder = true;
        //the old robot: one motor 1:1 that only coasts when the power drops, on accel/kv/ks/coast
        boolean oneMotor;
        //encoder counts per wheel tick: the motors turn half as fast as the wheel
        double countsPerWheelTick = FlywheelConstants.FLYWHEEL_MOTOR_TO_WHEEL;
        double contactSeconds = org.firstinspires.ftc.teamcode.Constants.FlywheelConstants.FLYWHEEL_CONTACT_SECONDS;
        double firstContact = MeasuredPlant.get("fly.firstContact"), interval = MeasuredPlant.get("fly.interval"), intervalSpread = MeasuredPlant.get("fly.intervalSpread"), commit = MeasuredPlant.get("fly.commit"), commitSpread = MeasuredPlant.get("fly.commitSpread");
        //a ball held by a shut blocker, from it opening again; how much an opening's first ball varies
        double firstContactSpread = MeasuredPlant.get("fly.firstContactSpread"), reopenContact = MeasuredPlant.get("fly.reopenContact"), reopenSpread = MeasuredPlant.get("fly.reopenSpread");
        double loopMedian = MeasuredPlant.get("loop.median"), loopSpread = MeasuredPlant.get("loop.spread");
        //the CELL's room under / over the aim-point speed at exit gain 0.6 (docs/FIELD.md: 0.3-1 all fit the 2028-05-15 video)
        double below = 39, above = 28, windowSpread = 0.15;
        //the table's speed - the speed that hits the aim point; each ball's own exit difference, as wheel speed
        double tableError, ballSpread;
        //how long before the trigger the robot got to its spot (the target jumps then)
        double settle = 1.5;
        //how long the trigger is held, unless the balls run out first
        double press = 3;
        //an auto's shot also ends after this long with the blocker open (AthletechRobot.shoot)
        double openSeconds = Double.POSITIVE_INFINITY;
        boolean trace;

        //the OLD robot (geeg, 2028-05): only for the replays of its own video
        static Config geeg() {

            Config c = new Config();
            c.oldRobot();
            c.accel = 165;
            c.kv = 0.00475;
            c.ks = 0.42;
            c.coast = 0.7;
            c.readAgeMax = 0.012;
            c.rInternal = 0.035;
            c.rMotor = 0.3;
            c.startVolts = 13.3;
            c.endVolts = 11.0;
            c.startLoad = -0.2;
            c.endLoad = -0.7;
            c.driveAmps = 25;
            c.ballDrop = 95;
            c.ballDropSpread = 15;
            c.firstContact = 0.24;
            c.firstContactSpread = 0.015;
            c.reopenContact = 0.24;
            c.reopenSpread = 0.015;
            c.commit = 0.10;
            c.commitSpread = 0;
            c.interval = 0.30;
            c.intervalSpread = 0.03;
            c.loopMedian = 0.034;
            c.loopSpread = 0.35;
            return c;
        }

        private void oldRobot() {

            oneMotor = true;
            secondEncoder = false;
            countsPerWheelTick = 1;
            readNoise = 0;
            doubleShare = 0;
            minDrop = 40;
            minInterval = 0.08;
        }

        //the one-motor wheel of 2028-06-12 with the balls and battery as measured since (study 2026-12-29)
        static Config june12() {

            Config c = new Config();
            c.oneMotor = true;
            c.secondEncoder = false;
            c.countsPerWheelTick = 1;
            c.accel = MeasuredPlant.get("old.accel");
            c.kv = MeasuredPlant.get("old.kv");
            c.ks = MeasuredPlant.get("old.ks");
            c.coast = MeasuredPlant.get("old.coast");
            return c;
        }

        //friction (or the old wheel's coasting) off by this factor
        void friction(double factor) {

            coast *= factor;
            f0 *= factor;
            f2 *= factor;
        }

        //geeg with the balls, battery and loops its logs show (tools/flywheel_fit.py)
        static Config fitted() {

            Config c = geeg();
            java.io.File file = new java.io.File("../tuning-data/flywheel-fit/plant.properties");
            if (!file.isFile()) file = new java.io.File("tuning-data/flywheel-fit/plant.properties");
            if (!file.isFile()) return c;
            java.util.Properties p = new java.util.Properties();
            try (java.io.FileInputStream in = new java.io.FileInputStream(file)) {
                p.load(in);
            }
            catch (java.io.IOException e) {
                return c;
            }
            boolean wheel = "1".equals(p.getProperty("wheelFit", "0").trim());
            for (String key : p.stringPropertyNames()) {
                if (key.equals("wheelFit")) continue;
                if (!wheel && (key.equals("accel") || key.equals("coast") || key.equals("kv") || key.equals("ks") || key.equals("readAgeMax"))) continue;
                try {
                    Config.class.getDeclaredField(key).setDouble(c, Double.parseDouble(p.getProperty(key).trim()));
                }
                catch (ReflectiveOperationException | NumberFormatException e) {
                    throw new IllegalStateException("plant.properties: " + key, e);
                }
            }
            return c;
        }

        Config copy() {

            Config c = new Config();
            c.observer = observer;
            c.gate = gate;
            c.seed = seed;
            c.seconds = seconds;
            c.burstsEvery = burstsEvery;
            c.balls = balls;
            c.f0 = f0;
            c.f1 = f1;
            c.f2 = f2;
            c.fade = fade;
            c.readNoise = readNoise;
            c.doubleShare = doubleShare;
            c.doubleGap = doubleGap;
            c.minDrop = minDrop;
            c.minInterval = minInterval;
            c.secondEncoder = secondEncoder;
            c.countJitter = countJitter;
            c.catches = catches;
            c.catchVolts = catchVolts;
            c.oneMotor = oneMotor;
            c.countsPerWheelTick = countsPerWheelTick;
            c.accel = accel;
            c.kv = kv;
            c.ks = ks;
            c.coast = coast;
            c.readAgeMax = readAgeMax;
            c.rInternal = rInternal;
            c.rMotor = rMotor;
            c.startVolts = startVolts;
            c.endVolts = endVolts;
            c.startLoad = startLoad;
            c.endLoad = endLoad;
            c.driveAmps = driveAmps;
            c.drivePerSecond = drivePerSecond;
            c.ballDrop = ballDrop;
            c.ballDropSpread = ballDropSpread;
            c.ballSeconds = ballSeconds;
            c.contactSeconds = contactSeconds;
            c.firstContact = firstContact;
            c.interval = interval;
            c.intervalSpread = intervalSpread;
            c.commit = commit;
            c.commitSpread = commitSpread;
            c.firstContactSpread = firstContactSpread;
            c.reopenContact = reopenContact;
            c.reopenSpread = reopenSpread;
            c.loopMedian = loopMedian;
            c.loopSpread = loopSpread;
            c.below = below;
            c.above = above;
            c.windowSpread = windowSpread;
            c.tableError = tableError;
            c.ballSpread = ballSpread;
            c.settle = settle;
            c.press = press;
            c.openSeconds = openSeconds;
            c.trace = trace;
            return c;
        }
    }

    static final class Ball {

        int burst, index;
        double time, error, below, above, volts, shift;
        double drop, feltSum;
        int feltCount;
        boolean onWheel;

        boolean miss() {
            return error + shift < -below || error + shift > above;
        }
    }

    static final class Result {

        final List<Ball> balls = new ArrayList<>();
        //t, true error, estimate error, open, predicted error, judged in, committed, expected contact - t, ball drop, volts
        final List<double[]> trace = new ArrayList<>();
        int holds, contactsSeen, bursts;
        //an auto's shots, start to end: it doesn't know when the balls ran out
        double shotSeconds;
        double triggerSeconds, steadySquares, steadyCount, overshootSum, overshootCount;

        int misses() {

            int n = 0;
            for (Ball b : balls) if (b.miss()) n++;
            return n;
        }

        //share of the index-th balls of their bursts that missed (0: every one past the first)
        double missRate(int index) {

            int n = 0, m = 0;
            for (Ball b : balls) {
                if (index == 0 ? b.index < 2 : b.index != index) continue;
                n++;
                if (b.miss()) m++;
            }
            return n > 0 ? (double) m / n : Double.NaN;
        }

        double percentile(int index, double p) {

            List<Double> e = new ArrayList<>();
            for (Ball b : balls) if (index < 0 || b.index == index) e.add(Math.abs(b.error));
            if (e.isEmpty()) return Double.NaN;
            Double[] a = e.toArray(new Double[0]);
            Arrays.sort(a);
            return a[Math.min(a.length - 1, (int) Math.floor(p * a.length))];
        }

        double median(int index) {

            List<Double> e = new ArrayList<>();
            for (Ball b : balls) if (b.index == index) e.add(b.error);
            if (e.isEmpty()) return Double.NaN;
            Double[] a = e.toArray(new Double[0]);
            Arrays.sort(a);
            return a[a.length / 2];
        }

        double secondsPerBall() {
            return balls.isEmpty() ? Double.NaN : triggerSeconds / balls.size();
        }

        double steadyRms() {
            return steadyCount > 0 ? Math.sqrt(steadySquares / steadyCount) : Double.NaN;
        }

        String summary() {
            return String.format(java.util.Locale.ROOT, "%3d balls, %2d miss, |err| p50 %4.1f p95 %4.1f max %5.1f, ball1 %+5.1f ball2 %+5.1f ball3 %+5.1f, %.2f s/ball, %d holds, steady rms %.1f", balls.size(), misses(), percentile(-1, 0.5), percentile(-1, 0.95), percentile(-1, 1.0), median(1), median(2), median(3), secondsPerBall(), holds, steadyRms());
        }
    }

    //the hub, motors and wheel. This is motor 1; hand the code `second` as motor 2
    static final class Plant implements DcMotorEx {

        final Config c;
        double w, pos, duty, duty2, bus, load, openVolts, otherAmps;
        double pending = Double.NaN, pending2 = Double.NaN, pendingAt, readTime;
        double ballLeft, ballRate;
        private final int ring = 400;
        private final double[] times = new double[ring], positions = new double[ring];
        private int newest = -1, count;
        private double age, ageFor = Double.NaN;
        private double caught, caughtUntil;
        private final Random belt = new Random(11);

        private double caught(double t) {

            if (!(c.catches > 0)) return 0;
            if (t > caughtUntil && belt.nextDouble() < c.catches * H) {
                caught = c.catchVolts * (0.4 + 0.6 * belt.nextDouble());
                caughtUntil = t + 0.04 + 0.08 * belt.nextDouble();
            }
            return t < caughtUntil ? caught : 0;
        }

        private double late, lateFor = Double.NaN;
        private final Random lates = new Random(7);
        private final double phase, phase2;
        private Direction direction = Direction.FORWARD;
        private RunMode mode = RunMode.RUN_WITHOUT_ENCODER;
        private final Random rnd;

        final DcMotorEx second = new DcMotorEx() {

            private Direction direction2 = Direction.FORWARD;
            private RunMode mode2 = RunMode.RUN_WITHOUT_ENCODER;

            @Override
            public double getVelocity() {
                return c.secondEncoder ? FlywheelActuator.secondEncoderSign() * reading(phase2) : 0;
            }

            @Override
            public int getCurrentPosition() {
                return c.secondEncoder ? FlywheelActuator.secondEncoderSign() * position(phase2) : 0;
            }

            @Override
            public void setPower(double power) {
                pending2 = Math.max(-1, Math.min(1, power));
            }

            @Override
            public double getPower() {
                return duty2;
            }

            @Override
            public void setDirection(Direction d) {
                direction2 = d;
            }

            @Override
            public Direction getDirection() {
                return direction2;
            }

            @Override
            public void setMode(RunMode m) {
                mode2 = m;
            }

            @Override
            public RunMode getMode() {
                return mode2;
            }

            @Override
            public void setZeroPowerBehavior(ZeroPowerBehavior zeroPowerBehavior) {}
        };

        Plant(Config c, Random rnd) {

            this.c = c;
            this.rnd = rnd;
            bus = openVolts = c.startVolts;
            //where in a count each encoder starts, on its own generator so the match's dice don't move
            Random phases = new Random(c.seed ^ 0x5eedL);
            phase = phases.nextDouble();
            phase2 = phases.nextDouble();
        }

        void step(double t) {

            if (t >= pendingAt) {
                if (pending == pending) {
                    duty = pending;
                    pending = Double.NaN;
                }
                if (pending2 == pending2) {
                    duty2 = pending2;
                    pending2 = Double.NaN;
                }
            }
            double amps;
            if (c.oneMotor) {
                double u = duty * bus;
                double net = u - c.kv * w - c.ks * Math.signum(w) - load;
                w += c.accel * Math.max(net, -c.coast) * H;
                amps = Math.max(0, (u - c.kv * w) / c.rMotor);
            }
            else {
                //each motor's current x its resistance, the volts that make torque
                double one = torqueVolts(duty), two = torqueVolts(duty2);
                double r = w / 1500;
                double friction = (c.f0 + c.f1 * r + c.f2 * r * r + load + caught(t)) * Math.min(1, w / 20);
                w = Math.max(0, w + c.accel * (0.5 * (one + two) - friction) * H);
                //the battery only feeds a motor for the share of the time the PWM connects it
                amps = (duty * one + duty2 * two) / c.rMotor;
            }
            if (ballLeft > 0) {
                double take = Math.min(ballLeft, ballRate * H);
                w -= take;
                ballLeft -= take;
            }
            pos += w * H;
            bus = openVolts - c.rInternal * (amps + otherAmps);
            newest = (newest + 1) % ring;
            times[newest] = t;
            positions[newest] = pos;
            count = Math.min(count + 1, ring);
        }

        //pushing, the motor can't send current back: it fades out over about `fade` volts. Negative power brakes on all of the back-EMF
        private double torqueVolts(double p) {

            if (p == 0) return 0; //exact ok: a command compared to 0
            if (p < 0) return p * bus - c.kv * w;
            double x = p * bus - c.ks - c.kv * w;
            return 0.5 * (x + Math.sqrt(x * x + c.fade * c.fade));
        }

        void ball(double drop) {

            ballLeft += drop;
            ballRate = drop / c.ballSeconds;
        }

        private double positionAt(double t) {

            int k = newest;
            for (int n = 0; n < count; n++) {
                if (times[k] <= t) return positions[k];
                k = (k - 1 + ring) % ring;
            }
            return positions[(newest - count + 1 + ring) % ring];
        }

        //the hub's speed: whole motor counts over 50 ms, both encoders as old as the same bulk read
        private double reading(double startPhase) {

            if (!(readTime == ageFor)) { //exact ok: the same loop
                ageFor = readTime;
                age = rnd.nextDouble() * c.readAgeMax;
            }
            double at = readTime - age;
            double k = c.countsPerWheelTick;
            //vibration moves the edges: readNoise ticks/s of the wheel on top of the whole counts
            double jitter = c.readNoise * k * WINDOW / Math.sqrt(2);
            double newer = Math.floor(positionAt(at) * k + startPhase + (jitter > 0 ? jitter * rnd.nextGaussian() : 0));
            double older = Math.floor(positionAt(at - WINDOW) * k + startPhase + (jitter > 0 ? jitter * rnd.nextGaussian() : 0));
            return (newer - older) / WINDOW * FlywheelConstants.FLYWHEEL_MOTOR_TO_WHEEL / k;
        }

        private int position(double startPhase) {

            double k = c.countsPerWheelTick;
            if (c.countJitter > 0 && !(readTime == lateFor)) { //exact ok: the same loop
                lateFor = readTime;
                late = c.countJitter * lates.nextGaussian();
            }
            return (int) Math.floor(Math.floor((positionAt(readTime) - w * late) * k + startPhase) * FlywheelConstants.FLYWHEEL_MOTOR_TO_WHEEL / k);
        }

        @Override
        public double getVelocity() {
            return reading(phase);
        }

        @Override
        public int getCurrentPosition() {
            return position(phase);
        }

        @Override
        public void setPower(double power) {
            pending = Math.max(-1, Math.min(1, power));
        }

        @Override
        public double getPower() {
            return duty;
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

    static FlywheelPIDVSCoefficients copyCoefficients() {

        FlywheelPIDVSCoefficients k = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS;
        return new FlywheelPIDVSCoefficients(k.kpFar, k.kpClose, k.kiFar, k.kiClose, k.kd, k.kv, k.ks, k.ksSignWidth, k.iSwitch, k.pSwitch, k.kISmash, k.minP, k.maxP, k.minI, k.maxI, k.minD, k.maxD);
    }

    //geeg(), fitted() and june12() are the one-motor robot: the code gets the model and gains of that wheel, as the constants were then
    static void oldWheelCode(Flywheel f, Config c) {

        f.setVelocityPIDVSCoefficients(new FlywheelPIDVSCoefficients(0.151057, 0.100795, 0, 0.002, 0.00039, 0.00449623, 0.00154157, 35, 110, 110, 0.05, -2, 8, -0.3, 0.3, -0.4, 0.4));
        oldModel(f, c.accel, c.kv, c.ks, c.coast);
    }

    //accel x max(volts - kv w - ks - load, -coast), written as a FlywheelModel
    static void oldModel(Flywheel f, double accel, double kv, double ks, double coast) {

        FlywheelModel m = new FlywheelModel();
        m.accelPerVolt = accel;
        m.kv = kv;
        m.ks = ks - coast;
        m.f0 = coast;
        m.f1 = 0;
        m.f2 = 0;
        m.softness = 0.001;
        f.setModel(m);
    }

    interface Tweak {
        void apply(Flywheel f, FeedGate g);
    }

    //every loop, after the flywheel's update (where the SHT tuner sits)
    interface Hook {
        void loop(double t, Flywheel f, FeedGate g, boolean open);
    }

    static Result run(Config c) {
        return run(c, null, null);
    }

    static Result run(Config c, Tweak tweak, Hook hook) {

        Random rnd = new Random(c.seed);
        Result r = new Result();
        Plant plant = new Plant(c, rnd);
        FeedGate gate = new FeedGate();
        try (SimClock clock = new SimClock()) {
            HardwareMap map = new HardwareMap();
            map.simVoltageSensor = () -> plant.bus + 0.02 * rnd.nextGaussian();
            Flywheel code = new Flywheel(plant, plant.second);
            code.setVelocityPIDVSCoefficients(copyCoefficients());
            if (c.oneMotor) oldWheelCode(code, c);
            code.initVoltageSensor(map);
            code.useObserver = c.observer;
            if (tweak != null) tweak.apply(code, gate);

            double target = 1460, nextLoop = 0, nextBurst = 3, triggerUntil = -1, burstEnd = -1;
            double driveUntil = -1, nextContact = Double.NaN;
            int burst = 0, ballsLeft = 0, index = 0;
            boolean open = false, wasOpen = false, shot = false;
            double shotStart = 0, openTime = 0;
            double heldUntil = Double.NEGATIVE_INFINITY, passUntil = Double.NEGATIVE_INFINITY;
            double below = c.below, above = c.above, trueBelow = below, trueAbove = above;
            for (double t = 0; t < c.seconds; t += H) {
                double f = t / c.seconds;
                plant.openVolts = c.startVolts + (c.endVolts - c.startVolts) * f;
                plant.load = c.startLoad + (c.endLoad - c.startLoad) * f;
                if (t >= driveUntil && rnd.nextDouble() < c.drivePerSecond * H) driveUntil = t + 0.2 + 0.4 * rnd.nextDouble();
                plant.otherAmps = 2 + (t < driveUntil ? c.driveAmps * (0.4 + 0.6 * rnd.nextDouble()) : 0);

                if (t >= nextBurst - c.settle && t < nextBurst - c.settle + H) target = 1425 + 85 * rnd.nextDouble();
                if (t >= nextBurst) {
                    burst++;
                    ballsLeft = (int) c.balls;
                    index = 0;
                    triggerUntil = t + c.press;
                    shot = true;
                    shotStart = t;
                    openTime = 0;
                    burstEnd = Double.NaN;
                    below = c.below * (0.85 + 0.3 * rnd.nextDouble());
                    above = c.above * (0.85 + 0.3 * rnd.nextDouble());
                    trueBelow = below * (1 + c.windowSpread * (2 * rnd.nextDouble() - 1));
                    trueAbove = above * (1 + c.windowSpread * (2 * rnd.nextDouble() - 1));
                    nextBurst = t + c.burstsEvery * (0.7 + 0.6 * rnd.nextDouble());
                }
                boolean trigger = t < triggerUntil && ballsLeft > 0 && openTime < c.openSeconds;
                if (trigger && open) openTime += H;
                if (shot && !trigger) {
                    shot = false;
                    r.shotSeconds += Math.min(c.press, t - shotStart + (ballsLeft > 0 ? 0 : c.openSeconds - openTime));
                }
                if (trigger) r.triggerSeconds += H;

                if (t >= nextLoop) {
                    double dt = Math.max(0.015, Math.min(0.15, c.loopMedian * Math.exp(c.loopSpread * rnd.nextGaussian())));
                    nextLoop = t + dt;
                    clock.set(t);
                    plant.readTime = t;
                    if (c.gate) {
                        final Flywheel fw = code;
                        gate.configure(code.getContacts());
                        open = gate.update(t, trigger, target, fw::predictVelocity, code.expectedContact, code.firstContactSeconds, code.ballIntervalSeconds, below, above);
                    }
                    else open = trigger;
                    code.setFeeding(open);
                    //as the Shooter sets them from CellGeometry
                    code.windowBelow = below;
                    code.windowAbove = above;
                    code.setVelocity(target, false);
                    code.update();
                    if (hook != null) hook.loop(t, code, gate, open);
                    plant.pendingAt = t + 0.3 * dt;
                    if (c.trace) r.trace.add(new double[] {t, plant.w - target, code.getObserverVelocity() - target, open ? 1 : 0, gate.predictedError, gate.judgedIn, gate.committed, code.expectedContact - t, code.observer.ballDrop, plant.bus});
                    double e = plant.w - target;
                    if (!open && ballsLeft == 0 && t - burstEnd > 1 && Math.abs(e) < 60) {
                        r.steadySquares += e * e;
                        r.steadyCount++;
                    }
                }
                plant.step(t);

                for (int k = r.balls.size() - 1; k >= 0 && k >= r.balls.size() - 4; k--) {
                    Ball on = r.balls.get(k);
                    if (!on.onWheel) continue;
                    double own = c.ballSeconds > 0 ? on.drop * Math.min(1, (t - on.time) / c.ballSeconds) : on.drop;
                    on.feltSum += plant.w - target + own;
                    on.feltCount++;
                    if (t - on.time >= c.contactSeconds) {
                        on.onWheel = false;
                        on.error = on.feltSum / on.feltCount;
                    }
                }

                //the blocker: a ball reaches the wheel firstContact after it opens, then every interval; shut, the next one waits
                //unless it's already within commit of the wheel
                if (open && !wasOpen) {
                    heldUntil = index == 0 ? t + Math.max(0.15, c.firstContact + c.firstContactSpread * rnd.nextGaussian()) : t + Math.max(0.11, c.reopenContact + c.reopenSpread * rnd.nextGaussian());
                    if (ballsLeft > 0 && !(nextContact == nextContact)) nextContact = heldUntil;
                }
                if (!open && wasOpen) {
                    passUntil = t + Math.max(0.03, c.commit + c.commitSpread * rnd.nextGaussian());
                    if (nextContact == nextContact && nextContact > passUntil) nextContact = Double.NaN;
                }
                wasOpen = open;
                if (nextContact == nextContact && t >= nextContact && ballsLeft > 0) {
                    Ball b = new Ball();
                    b.burst = burst;
                    b.index = ++index;
                    b.time = t;
                    b.error = plant.w - target;
                    b.below = trueBelow;
                    b.above = trueAbove;
                    b.volts = plant.bus;
                    b.shift = c.tableError + (c.ballSpread > 0 ? c.ballSpread * rnd.nextGaussian() : 0);
                    if (c.trace) r.trace.add(new double[] {t, b.error, Double.NaN, -1, b.below, b.above, b.index, 0, 0, 0});
                    r.balls.add(b);
                    b.drop = Math.max(c.minDrop, c.ballDrop + c.ballDropSpread * rnd.nextGaussian());
                    b.onWheel = c.contactSeconds > 0;
                    plant.ball(b.drop);
                    ballsLeft--;
                    //shut, one right behind it can be past the blocker too; one that wasn't left when it opened again
                    nextContact = t + Math.max(c.minInterval, c.interval + c.intervalSpread * rnd.nextGaussian());
                    //two nearly together
                    if (c.doubleShare > 0 && rnd.nextDouble() < c.doubleShare) nextContact = t + c.doubleGap;
                    if (open && nextContact > passUntil) nextContact = Math.max(nextContact, heldUntil);
                    if (ballsLeft == 0 || !open && nextContact > passUntil) nextContact = Double.NaN;
                    if (ballsLeft == 0) burstEnd = t;
                }
                if (ballsLeft == 0 && burstEnd == burstEnd && t - burstEnd > 0.05 && t - burstEnd < 1.0) {
                    double over = plant.w - target;
                    if (over > 0) {
                        r.overshootSum += over * H;
                        r.overshootCount += H;
                    }
                }
            }
            r.holds = gate.holds;
            r.bursts = burst;
            r.contactsSeen = code.getContacts();
        }
        return r;
    }
}
