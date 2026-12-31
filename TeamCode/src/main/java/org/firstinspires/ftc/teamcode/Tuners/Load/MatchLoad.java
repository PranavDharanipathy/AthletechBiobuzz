package org.firstinspires.ftc.teamcode.Tuners.Load;

import com.qualcomm.robotcore.hardware.HardwareMap;

import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Constants.IntakeConstants;
import org.firstinspires.ftc.teamcode.Constants.MatchLoadConstants;
import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Constants.TunedConstants;
import org.firstinspires.ftc.teamcode.Systems.Blocker;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.Flywheel;
import org.firstinspires.ftc.teamcode.Systems.Intake.Dropdown;
import org.firstinspires.ftc.teamcode.Systems.Intake.FIArm;
import org.firstinspires.ftc.teamcode.Systems.Turret.TurretBase;
import org.firstinspires.ftc.teamcode.TeleOp.TeleOpBaseOpMode;
import org.firstinspires.ftc.teamcode.Systems.Intake.IntakeMotor;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredDcMotorEx;
import org.firstinspires.ftc.teamcode.Utility.Clock;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredServo;
import org.firstinspires.ftc.teamcode.Utility.Recording.Recorder;

import java.util.ArrayList;
import java.util.EnumSet;
import java.util.List;
import java.util.Locale;
import java.util.function.BooleanSupplier;

public final class MatchLoad {

    public enum Part {
        FLYWHEEL, TURRET, INTAKE, BLOCKER, FIARM, DROPDOWN
    }

    private final EnumSet<Part> owned = EnumSet.noneOf(Part.class);
    private final List<LoadPart> parts = new ArrayList<>();
    private Flywheel flywheel;
    private TurretBase turret;
    private IntakeMotor intake;
    private Blocker blocker;
    private FIArm fiArm;
    private Dropdown dropdown;
    private boolean built;
    private final LoadSchedule schedule = new LoadSchedule();

    private MatchLoad() {}

    public static MatchLoad tuning(Part... owned) {

        MatchLoad load = new MatchLoad();
        for (Part p : owned) load.owned.add(p);
        return load;
    }

    public MatchLoad from(TeleOpBaseOpMode op) {

        flywheel = op.flywheel;
        turret = op.turret;
        intake = op.intake;
        blocker = op.blocker;
        fiArm = op.fiArm;
        dropdown = op.dropdown;
        return this;
    }

    public MatchLoad with(Flywheel flywheel) {

        this.flywheel = flywheel;
        return this;
    }

    public MatchLoad with(TurretBase turret) {

        this.turret = turret;
        return this;
    }

    public MatchLoad with(IntakeMotor intake) {

        this.intake = intake;
        return this;
    }

    public MatchLoad with(Blocker blocker) {

        this.blocker = blocker;
        return this;
    }

    public MatchLoad with(FIArm fiArm) {

        this.fiArm = fiArm;
        return this;
    }

    public MatchLoad with(Dropdown dropdown) {

        this.dropdown = dropdown;
        return this;
    }

    public MatchLoad build(HardwareMap hardwareMap) {

        if (built) return this;
        built = true;
        if (loads(Part.FLYWHEEL)) parts.add(new FlywheelLoad(flywheel != null ? flywheel : newFlywheel(hardwareMap)));
        if (loads(Part.TURRET)) parts.add(new TurretLoad(turret != null ? turret : new TurretBase(hardwareMap)));
        if (loads(Part.INTAKE)) parts.add(new IntakeLoad(intake != null ? intake : newIntake(hardwareMap), this::intakeOn));
        if (loads(Part.BLOCKER)) parts.add(new BlockerLoad(blocker != null ? blocker : new Blocker(new MonitoredServo(hardwareMap, DeviceConstants.blockerServoDeviceName, false))));
        if (loads(Part.FIARM)) parts.add(new FIArmLoad(fiArm != null ? fiArm : new FIArm(hardwareMap)));
        final boolean intakeLoaded = loads(Part.INTAKE);
        if (loads(Part.DROPDOWN)) parts.add(new DropdownLoad(dropdown != null ? dropdown : new Dropdown(hardwareMap), () -> intakeLoaded && intakeOn()));
        return this;
    }

    public boolean loads(Part part) {
        return !owned.contains(part);
    }

    public boolean isRunning() {
        return schedule.isRunning();
    }

    public boolean intakeOn() {
        return schedule.intakeOn(Clock.seconds(), MatchLoadConstants.INTAKE_DUTY, MatchLoadConstants.INTAKE_CYCLE_SECONDS);
    }

    private void apply(LoadSchedule.Action action) {

        if (action == LoadSchedule.Action.BEGIN) for (LoadPart p : parts) p.start();
        else if (action == LoadSchedule.Action.END) for (LoadPart p : parts) p.stop();
    }

    public void start() {
        apply(schedule.start(MatchLoadConstants.ENABLED, Clock.seconds()));
    }

    public void update() {

        apply(schedule.update(MatchLoadConstants.ENABLED, Clock.seconds()));
        if (!schedule.isRunning()) return;
        for (LoadPart p : parts) p.update();
    }

    public void stop() {
        apply(schedule.stop());
    }

    public void toggle() {
        apply(schedule.toggle(MatchLoadConstants.ENABLED, Clock.seconds()));
    }

    public void record(Recorder r) {

        if (r == null) return;
        r.flag("load", "running", "MatchLoad powering the parts the tuner doesn't own", schedule::isRunning);
        r.flag("load", "intake_on", "intake duty cycle", this::intakeOn);
        for (LoadPart p : parts) p.record(r);
    }

    public String describe() {

        StringBuilder b = new StringBuilder(schedule.isRunning() ? "on: " : MatchLoadConstants.ENABLED ? "off: " : schedule.isWanted() ? "paused (MatchLoadConstants.ENABLED off): " : "DISABLED (MatchLoadConstants.ENABLED): ");
        for (int k = 0; k < parts.size(); k++) b.append(k > 0 ? ", " : "").append(parts.get(k).status());
        if (!owned.isEmpty()) b.append(" | tuning ").append(owned);
        return b.toString();
    }

    //what starts moving by itself, for the INIT screen: "nothing moves until ..." stood there with the wheel and the intake at full speed (2028-06-12 04:34)
    public String warning(String when) {

        if (!MatchLoadConstants.ENABLED) return "Match load off (MatchLoadConstants.ENABLED)";
        StringBuilder b = new StringBuilder();
        for (Part p : Part.values()) {
            if (!loads(p) || p == Part.BLOCKER || p == Part.FIARM) continue;
            b.append(b.length() > 0 ? ", " : "").append(p == Part.TURRET ? "TURRET (swings " + Math.round(MatchLoadConstants.TURRET_SPAN_DEGREES) + " deg each way)" : p.name());
        }
        return b.length() == 0 ? "The match load moves nothing" : "HANDS OFF from " + when + ": these run by themselves (match load): " + b;
    }

    private static Flywheel newFlywheel(HardwareMap hardwareMap) {

        Flywheel f = new Flywheel(new MonitoredDcMotorEx(hardwareMap, DeviceConstants.flywheelMotorDeviceName, false), new MonitoredDcMotorEx(hardwareMap, DeviceConstants.flywheelMotor2DeviceName, false));
        f.initVoltageSensor(hardwareMap);
        f.setVelocityPIDVSCoefficients(FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS);
        return f;
    }

    private static IntakeMotor newIntake(HardwareMap hardwareMap) {
        return new IntakeMotor(hardwareMap);
    }

    static final class FlywheelLoad implements LoadPart {

        private final Flywheel f;

        FlywheelLoad(Flywheel f) {
            this.f = f;
        }

        public void start() {
            f.reset();
        }

        public void update() {

            f.setVelocity(MatchLoadConstants.FLYWHEEL_VELOCITY, false);
            f.update();
        }

        public void stop() {

            f.setVelocity(0, true);
            f.update();
        }

        public String status() {

            String encoders = f.getSpeedReader().driverLine();
            return String.format(Locale.US, "flywheel %.0f/%.0f%s", f.getCurrentVelocity(), MatchLoadConstants.FLYWHEEL_VELOCITY, encoders.isEmpty() ? "" : " (" + encoders + ")");
        }

        public void record(Recorder r) {
            r.channel("load", "flywheel_velocity", "ticks/s", "loaded flywheel", f::getCurrentVelocity);
        }
    }

    static final class TurretLoad implements LoadPart {

        private final TurretBase t;
        private final AimProfile aim = new AimProfile(1);

        TurretLoad(TurretBase t) {
            this.t = t;
        }

        public void start() {

            aim.reset(Clock.seconds(), MatchLoadConstants.TURRET_HOLD_DEGREES);
            t.overrides = c -> AimProfile.fence(c, MatchLoadConstants.TURRET_HOLD_DEGREES, span(), ShooterConstants.TURRET_TICKS_PER_DEGREE);
        }

        private static double span() {
            return MatchLoadConstants.TURRET_MOVES && calibrated() ? MatchLoadConstants.TURRET_SPAN_DEGREES : 0;
        }

        public void update() {

            double span = span();
            aim.update(Clock.seconds(), MatchLoadConstants.TURRET_HOLD_DEGREES, span, MatchLoadConstants.TURRET_MOVE_SECONDS, MatchLoadConstants.TURRET_STILL_SECONDS, MatchLoadConstants.TURRET_RATE_MEDIAN, MatchLoadConstants.TURRET_RATE_SIGMA, MatchLoadConstants.TURRET_MAX_RATE);
            t.setPosition(aim.angle() * ShooterConstants.TURRET_TICKS_PER_DEGREE);
            t.setTargetVelocity(aim.rate() * ShooterConstants.TURRET_TICKS_PER_DEGREE);
            t.update();
        }

        public void stop() {

            t.overrides = null;
            t.setVolts(0, 0);
        }

        //a +-120 deg swing on an uncalibrated ticks/deg (4x off if the encoder CPR is per cycle) would wind the cable: hold until
        //the Turret Autotuner's CALIBRATE has been pulled
        static boolean calibrated() {
            return !TunedConstants.TURRET_CALIBRATION.isEmpty();
        }

        public String status() {

            //10 June 22:01 it stood still for 2 min and nobody was told
            if (!t.driverLine().isEmpty()) return "TURRET " + t.driverLine();
            return String.format(Locale.US, "turret %.0f -> %.0f deg%s", t.getPosition() / ShooterConstants.TURRET_TICKS_PER_DEGREE, aim.angle(), MatchLoadConstants.TURRET_MOVES && !calibrated() ? " (held: run the Turret Autotuner's CALIBRATE first)" : "");
        }

        public void record(Recorder r) {

            r.channel("load", "turret_deg", "deg", "loaded turret", () -> t.getPosition() / ShooterConstants.TURRET_TICKS_PER_DEGREE);
            r.channel("load", "turret_aim_deg", "deg", "match-like aim the load drives the turret to", aim::angle);
            r.channel("load", "turret_aim_rate", "deg/s", "its rate (fed forward)", aim::rate);
            r.channel("load", "turret_volts", "V", "sent", t::getVolts);
            r.flag("load", "turret_frozen", "cut off: jammed, or no counts", t::isEncoderFrozen);
        }
    }

    static final class IntakeLoad implements LoadPart {

        private final IntakeMotor m;
        private final BooleanSupplier on;

        IntakeLoad(IntakeMotor m, BooleanSupplier on) {

            this.m = m;
            this.on = on;
        }

        public void start() {}

        public void update() {

            m.setVelocity(on.getAsBoolean() ? MatchLoadConstants.INTAKE_VELOCITY : 0);
            m.update();
        }

        public void stop() {

            m.setVelocity(0);
            m.update();
        }

        public String status() {
            return String.format(Locale.US, "intake %.0f/%.0f", m.getVelocity(), m.getTargetVelocity());
        }

        public void record(Recorder r) {
            r.channel("load", "intake_velocity", "ticks/s", "loaded intake", m::getVelocity);
        }
    }

    static final class BlockerLoad implements LoadPart {

        private final Blocker b;

        BlockerLoad(Blocker b) {
            this.b = b;
        }

        public void start() {
            b.setState(Blocker.BlockerState.BLOCK);
        }

        public void update() {}

        public void stop() {}

        public String status() {
            return "blocker shut";
        }
    }

    static final class FIArmLoad implements LoadPart {

        private final FIArm a;

        FIArmLoad(FIArm a) {
            this.a = a;
        }

        public void start() {
            a.setState(FIArm.FIArmState.RETRACT);
        }

        public void update() {}

        public void stop() {}

        public String status() {
            return "FIArm up";
        }
    }

    static final class DropdownLoad implements LoadPart {

        private final Dropdown d;
        private final BooleanSupplier down;

        DropdownLoad(Dropdown d, BooleanSupplier down) {

            this.d = d;
            this.down = down;
        }

        public void start() {
            update();
        }

        public void update() {
            d.setState(Dropdown.stateFor(false));
        }

        public void stop() {
            d.setState(Dropdown.DropdownState.UP);
        }

        public String status() {
            return d.getState() == Dropdown.DropdownState.DOWN ? "dropdown down" : "dropdown up";
        }
    }
}
