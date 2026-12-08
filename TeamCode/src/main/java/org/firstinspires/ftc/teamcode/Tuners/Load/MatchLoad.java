package org.firstinspires.ftc.teamcode.Tuners.Load;

import com.qualcomm.robotcore.hardware.HardwareMap;

import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Constants.IntakeConstants;
import org.firstinspires.ftc.teamcode.Constants.MatchLoadConstants;
import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Systems.Blocker;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.Flywheel;
import org.firstinspires.ftc.teamcode.Systems.Intake.Dropdown;
import org.firstinspires.ftc.teamcode.Systems.Intake.FIArm;
import org.firstinspires.ftc.teamcode.Systems.Turret.TurretBase;
import org.firstinspires.ftc.teamcode.TeleOp.TeleOpBaseOpMode;
import org.firstinspires.ftc.teamcode.Utility.GeneralVeloMotor;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredDcMotorEx;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredServo;

import java.util.ArrayList;
import java.util.EnumSet;
import java.util.List;
import java.util.Locale;

public final class MatchLoad {

    public enum Part {
        FLYWHEEL, TURRET, INTAKE, BLOCKER, FIARM, DROPDOWN
    }

    private final EnumSet<Part> owned = EnumSet.noneOf(Part.class);
    private final List<LoadPart> parts = new ArrayList<>();
    private Flywheel flywheel;
    private TurretBase turret;
    private GeneralVeloMotor intake;
    private Blocker blocker;
    private FIArm fiArm;
    private Dropdown dropdown;
    private boolean running, built;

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

    public MatchLoad with(GeneralVeloMotor intake) {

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
        if (loads(Part.INTAKE)) parts.add(new IntakeLoad(intake != null ? intake : newIntake(hardwareMap)));
        if (loads(Part.BLOCKER)) parts.add(new BlockerLoad(blocker != null ? blocker : new Blocker(new MonitoredServo(hardwareMap, DeviceConstants.blockerServoDeviceName, false))));
        if (loads(Part.FIARM)) parts.add(new FIArmLoad(fiArm != null ? fiArm : new FIArm(hardwareMap)));
        if (loads(Part.DROPDOWN)) parts.add(new DropdownLoad(dropdown != null ? dropdown : new Dropdown(hardwareMap), loads(Part.INTAKE)));
        return this;
    }

    public boolean loads(Part part) {
        return !owned.contains(part);
    }

    public boolean isRunning() {
        return running;
    }

    public void start() {

        if (!MatchLoadConstants.ENABLED || running) return;
        running = true;
        for (LoadPart p : parts) p.start();
    }

    public void update() {

        if (running && !MatchLoadConstants.ENABLED) stop();
        if (!running) return;
        for (LoadPart p : parts) p.update();
    }

    public void stop() {

        if (!running) return;
        running = false;
        for (LoadPart p : parts) p.stop();
    }

    public void toggle() {

        if (running) stop();
        else start();
    }

    public String describe() {

        StringBuilder b = new StringBuilder(running ? "on: " : MatchLoadConstants.ENABLED ? "off: " : "DISABLED (MatchLoadConstants.ENABLED): ");
        for (int k = 0; k < parts.size(); k++) b.append(k > 0 ? ", " : "").append(parts.get(k).status());
        if (!owned.isEmpty()) b.append(" | tuning ").append(owned);
        return b.toString();
    }

    private static Flywheel newFlywheel(HardwareMap hardwareMap) {

        Flywheel f = new Flywheel(new MonitoredDcMotorEx(hardwareMap, DeviceConstants.flywheelMotorDeviceName, false), new MonitoredDcMotorEx(hardwareMap, DeviceConstants.flywheelMotor2DeviceName, false));
        f.initVoltageSensor(hardwareMap);
        f.setVelocityPIDVSCoefficients(FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS);
        return f;
    }

    private static GeneralVeloMotor newIntake(HardwareMap hardwareMap) {

        GeneralVeloMotor m = new GeneralVeloMotor(hardwareMap, DeviceConstants.intakeMotorDeviceName);
        m.setDirection(IntakeConstants.INTAKE_MOTOR_DIRECTION);
        m.setVelocityPDFCoefficients(IntakeConstants.INTAKE_PDF_COEFFICIENTS[0], IntakeConstants.INTAKE_PDF_COEFFICIENTS[1], IntakeConstants.INTAKE_PDF_COEFFICIENTS[2]);
        return m;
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
            return String.format(Locale.US, "flywheel %.0f/%.0f", f.getCurrentVelocity(), MatchLoadConstants.FLYWHEEL_VELOCITY);
        }
    }

    static final class TurretLoad implements LoadPart {

        private final TurretBase t;

        TurretLoad(TurretBase t) {
            this.t = t;
        }

        public void start() {}

        public void update() {

            t.setPosition(MatchLoadConstants.TURRET_HOLD_DEGREES * ShooterConstants.TURRET_TICKS_PER_DEGREE);
            t.setTargetVelocity(0);
            t.update();
        }

        public void stop() {
            t.setVolts(0, 0);
        }

        public String status() {
            return String.format(Locale.US, "turret hold %.1f deg", t.getPosition() / ShooterConstants.TURRET_TICKS_PER_DEGREE);
        }
    }

    static final class IntakeLoad implements LoadPart {

        private final GeneralVeloMotor m;

        IntakeLoad(GeneralVeloMotor m) {
            this.m = m;
        }

        public void start() {}

        public void update() {

            m.setVelocity(MatchLoadConstants.INTAKE_VELOCITY);
            m.update();
        }

        public void stop() {

            m.setVelocity(0);
            m.update();
        }

        public String status() {
            return String.format(Locale.US, "intake %.0f/%.0f", m.getVelocity(), MatchLoadConstants.INTAKE_VELOCITY);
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
        private final boolean down;

        DropdownLoad(Dropdown d, boolean down) {

            this.d = d;
            this.down = down;
        }

        public void start() {
            d.setState(down ? Dropdown.DropdownState.DOWN : Dropdown.DropdownState.UP);
        }

        public void update() {}

        public void stop() {
            d.setState(Dropdown.DropdownState.UP);
        }

        public String status() {
            return down ? "dropdown down" : "dropdown up";
        }
    }
}
