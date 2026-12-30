package org.firstinspires.ftc.teamcode.Systems;

import com.pedropathing.ivy.Command;
import com.pedropathing.math.Pose;
import com.pedropathing.math.Velocity;
import com.qualcomm.hardware.lynx.LynxModule;
import com.qualcomm.robotcore.hardware.HardwareMap;

import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Autonomous.AutoSubsystems.Blocker;
import org.firstinspires.ftc.teamcode.Autonomous.AutoSubsystems.Drive;
import org.firstinspires.ftc.teamcode.Autonomous.AutoSubsystems.FIArm;
import org.firstinspires.ftc.teamcode.Autonomous.AutoSubsystems.Intake;
import org.firstinspires.ftc.teamcode.Autonomous.AutoSubsystems.Shooter;
import org.firstinspires.ftc.teamcode.Constants.GeneralConstants;
import org.firstinspires.ftc.teamcode.Constants.IntakeConstants;
import org.firstinspires.ftc.teamcode.Field.Goal;
import org.firstinspires.ftc.teamcode.Systems.Alliance.Alliance;
import org.firstinspires.ftc.teamcode.Systems.Alliance.AllianceState;
import org.firstinspires.ftc.teamcode.Utility.AutoHandoff;
import org.firstinspires.ftc.teamcode.Utility.Recording.Recorder;
import org.firstinspires.ftc.teamcode.Utility.Recording.RobotRecording;
import org.firstinspires.ftc.teamcode.Utility.Clock;
import org.firstinspires.ftc.teamcode.Utility.Monitoring.HardwareMonitor;
import org.firstinspires.ftc.teamcode.Utility.TickRateChecker;
import org.firstinspires.ftc.teamcode.Utility.HubReads;
import org.firstinspires.ftc.teamcode.Utility.HubRecovery;

import java.util.Collections;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;

import dev.nextftc.robot.Mechanism;
import dev.nextftc.robot.NextRobot;
import dev.nextftc.robot.Telemetry;

import static com.pedropathing.ivy.commands.Commands.instant;
import static com.pedropathing.ivy.groups.Groups.parallel;
import static com.pedropathing.ivy.groups.Groups.race;
import static com.pedropathing.ivy.groups.Groups.sequential;

public final class AthletechRobot implements NextRobot {

    public Drive drive;
    public Intake intake;
    public FIArm fiArm;
    public Blocker blocker;
    public Shooter shooter;

    private final Set<Mechanism> mechanisms = new LinkedHashSet<>();
    private List<LynxModule> hubs = Collections.emptyList();

    private double feedSeconds = 2, settleSeconds = 0.15, shotTimeout = 4, flywheelBand = 50, maxLoop = 0.15;
    private double shotStart, feedStart, feedLast, feedOpenTime, feedUntil, feedDoneAt;
    //balls 2-3 of a burst came 57-66 ticks/s slow at the full-speed feed (0.15 s apart, 2028-06-12 logs): the gate holds a ball at the
    //blocker until the wheel will be inside that shot's window; the intake keeps spinning
    private final org.firstinspires.ftc.teamcode.Systems.Flywheel.FeedGate feedGate = new org.firstinspires.ftc.teamcode.Systems.Flywheel.FeedGate();
    private boolean feeding, shotDone, shotLate, handoff;
    private String autoName = "";
    private double startedAt, lastLoop, timeLimit = 29.5;
    public String status = "Init", fault = "", shotWaitingOn = "";
    public Recorder recorder;
    public int shotsTaken, shotTimeouts;

    public AthletechRobot() {}

    private boolean stowedStart;

    //call before init: FIArm and dropdown start up (inside 18 in), commanded up from INIT
    public void startStowed() {
        stowedStart = true;
    }

    public void init(HardwareMap hardwareMap, Pose start) {

        hubs = hardwareMap.getAll(LynxModule.class);
        for (LynxModule hub : hubs) hub.setBulkCachingMode(GeneralConstants.BULK_CACHING_MODE);
        clearCaches();
        drive = new Drive(hardwareMap, start);
        intake = new Intake(hardwareMap);
        fiArm = new FIArm(hardwareMap, stowedStart);
        stowedStart = false;
        blocker = new Blocker(hardwareMap);
        shooter = new Shooter(hardwareMap, drive);
        mechanisms.clear();
        mechanisms.add(drive);
        mechanisms.add(intake);
        mechanisms.add(fiArm);
        mechanisms.add(blocker);
        mechanisms.add(shooter);
        status = "Init";
        fault = "";
        shotsTaken = shotTimeouts = 0;
        startRecording(hardwareMap);
        HubRecovery.start(hardwareMap);
    }

    private void startRecording(HardwareMap hardwareMap) {

        if (recorder != null) recorder.close();
        StackTraceElement[] stack = new Throwable().getStackTrace();
        String auto = stack.length > 2 ? stack[2].getClassName().substring(stack[2].getClassName().lastIndexOf('.') + 1) : "Auto";
        recorder = RobotRecording.open(auto);
        RobotRecording.context(recorder, auto, "", hardwareMap);
        RobotRecording.loop(recorder);
        RobotRecording.pose(recorder, drive.follower);
        RobotRecording.turret(recorder, shooter.turret);
        RobotRecording.flywheel(recorder, shooter.flywheel);
        RobotRecording.shooter(recorder, shooter.shooter);
        RobotRecording.blocker(recorder, blocker.blocker, false);
        RobotRecording.intakeMotor(recorder, intake.motor);
        RobotRecording.fiArm(recorder, fiArm.arm);
        RobotRecording.dropdown(recorder, fiArm.dropdown);
        recorder.channel("auto", "time", "s", "since the routine started", () -> startedAt > 0 ? Clock.seconds() - startedAt : Double.NaN);
        recorder.channel("auto", "shots", "", "count", () -> shotsTaken);
        recorder.channel("auto", "shot_timeouts", "", "fed before the flywheel was up", () -> shotTimeouts);
        recorder.flag("auto", "feeding", "", () -> feeding);
        recorder.watch("auto", "status", () -> status);
        recorder.watch("auto", "fault", () -> fault);
        recorder.watch("auto", "shot_waiting_on", () -> shotWaitingOn);
    }

    @Override
    public Set<Mechanism> getMechanisms() {
        return mechanisms;
    }

    private static final double HUNG_LOOP_SECONDS = 1.5, BLIND_SPIN_UP_SECONDS = 2.5;
    private int slowLoops;

    private final TickRateChecker tickRate = new TickRateChecker();

    @Override
    public void periodic() {

        tickRate.tick();
        for (LynxModule hub : hubs) HubReads.refresh(hub);
        HardwareMonitor.get().update();
        recordHandoff();
        if (recorder != null) recorder.sample();
    }

    private void clearCaches() {
        for (LynxModule hub : hubs) HubReads.clear(hub);
    }

    public void configureShots(double feedSeconds, double settleSeconds, double timeoutSeconds, double flywheelBand) {

        this.feedSeconds = feedSeconds;
        this.settleSeconds = settleSeconds;
        shotTimeout = timeoutSeconds;
        this.flywheelBand = flywheelBand;
    }

    public void start(Alliance alliance) {
        shooter.start(new AllianceState(alliance));
    }

    public void handOffAs(String autoName) {

        this.autoName = autoName;
        handoff = true;
        AutoHandoff.begin(autoName);
        if (recorder != null) recorder.event("auto", "START " + autoName);
    }

    private void recordHandoff() {
        if (handoff) AutoHandoff.record(drive.pose(), shooter != null ? shooter.turret : null);
    }

    public static void requireCell(Pose shotPose, boolean scoringSide, String name) {
        if (Goal.onScoringSide(shotPose) != scoringSide) throw new IllegalArgumentException(name + " is on the wrong half for the " + (scoringSide ? "SCORING" : "AUDIENCE") + "-side cell");
    }

    public Command shoot(final Pose at) {
        return shoot(at, Double.NaN, Double.NaN, false);
    }

    public Command shootHere(final double seconds) {
        return shoot(null, seconds, Double.NaN, false);
    }

    //feeds at most maxSeconds, never into the last reserveSeconds of the auto (backing out + PARK)
    public Command shootHereLeaving(final double maxSeconds, final double reserveSeconds) {
        return shoot(null, maxSeconds, reserveSeconds, false);
    }

    //preload: the blocker stayed open from INIT so all 4 sit fully in the intake; closing it would hit a ball. The intake still only spins to feed
    public Command shootPreload(final Pose at) {
        return shoot(at, Double.NaN, Double.NaN, true);
    }

    private Command shoot(final Pose at, final double seconds, final double reserve, final boolean preload) {

        final double[] feed = {feedSeconds};
        return Command.build()
                .requiring(drive, blocker, intake)
                .setStart(() -> {
                    status = at == null ? "shooting in place" : "shooting";
                    feed[0] = seconds == seconds ? seconds : feedSeconds;
                    if (reserve == reserve) feed[0] = Math.min(feed[0], timeLimit - (Clock.seconds() - startedAt) - reserve - settleSeconds);
                    if (at != null) drive.follower.hold(at);
                    blocker.set(preload);
                    intake.setVelocity(0);
                    feedGate.reset();
                    shotStart = Clock.seconds();
                    feeding = shotDone = shotLate = false;
                    shotWaitingOn = "flywheel speed";
                    if (feed[0] <= 0) shotDone = true;
                })
                .setExecute(() -> {
                    double now = Clock.seconds();
                    if (shotDone) return;
                    if (!feeding) {
                        //a dead flywheel encoder reads 0 forever: open loop is up to speed after a normal spin-up
                        boolean fast = shooter.flywheel.isEncoderDead() ? now - startedAt >= BLIND_SPIN_UP_SECONDS : shooter.flywheel.getCurrentVelocity() >= shooter.flywheel.getTargetVelocity() - flywheelBand;
                        //the turret settles after the drive stops: a ball fed mid-swing goes wide
                        boolean aimed = shooter.turret.isOnTarget() && shooter.shooter.isAimSolutionUsable();
                        shotWaitingOn = !fast ? "flywheel speed" : !aimed ? "turret on target" : "";
                        shotLate = !(fast && aimed) && now - shotStart >= shotTimeout;
                        if ((fast && aimed) || shotLate) {
                            feeding = true;
                            feedStart = now;
                            feedLast = now;
                            feedOpenTime = 0;
                            feedDoneAt = Double.NaN;
                            feedUntil = now + feed[0] + org.firstinspires.ftc.teamcode.Constants.FlywheelConstants.FEED_GATE_AUTO_EXTRA_SECONDS;
                            if (reserve == reserve) feedUntil = Math.min(feedUntil, startedAt + timeLimit - reserve - settleSeconds);
                            shotWaitingOn = "";
                            blocker.set(true);
                            //full intake speed: at SHOOT_INTAKE_VELOCITY (860) the last ball didn't make it (Pranav, 2028-06-11 autos)
                            intake.setVelocity(IntakeConstants.INTAKE_VELOCITY);
                        }
                    }
                    else {
                        org.firstinspires.ftc.teamcode.Systems.Flywheel.Flywheel fw = shooter.flywheel;
                        //feed time counts only while open, up to feedUntil; the preload's blocker stays open (closing it would hit a ball)
                        boolean done = feedDoneAt == feedDoneAt; //exact ok: NaN test
                        feedGate.configure(fw.getContacts());
                        boolean open = done || preload || fw.isEncoderDead() || !org.firstinspires.ftc.teamcode.Constants.FlywheelConstants.FEED_GATE || feedGate.update(now, true, fw.getTargetVelocity(), fw::predictVelocity, fw.expectedContact, fw.firstContactSeconds, fw.ballIntervalSeconds, fw.windowBelow, fw.windowAbove);
                        if (open) feedOpenTime += now - feedLast;
                        feedLast = now;
                        if (!done && (feedOpenTime >= feed[0] || now >= feedUntil)) {
                            feedDoneAt = now;
                            done = true;
                            intake.setVelocity(0);
                        }
                        blocker.set(open);
                        fw.setFeeding(open && !done);
                        if (done && now - feedDoneAt >= settleSeconds) {
                            blocker.set(false);
                            shotDone = true;
                        }
                    }
                })
                .setDone(() -> shotDone)
                .setEnd(condition -> {
                    blocker.set(false);
                    intake.setVelocity(0);
                    shooter.flywheel.setFeeding(false);
                    shotWaitingOn = "";
                    if (feeding) shotsTaken++;
                    if (shotLate) shotTimeouts++;
                });
    }

    public Command collect() {
        return parallel(fiArm.deploy(), intake.run(), instant(() -> status = "collecting"));
    }

    public Command stow() {
        return parallel(fiArm.retract(), intake.stop());
    }

    //of the auto's time limit, from when the routine started
    public double secondsLeft() {
        return timeLimit - (Clock.seconds() - startedAt);
    }

    public void configureAuto(double timeLimitSeconds, double maxLoopSeconds) {

        timeLimit = timeLimitSeconds;
        maxLoop = maxLoopSeconds;
    }

    public Command autonomous(Command... steps) {

        Command watchdog = Command.build()
                .setStart(() -> startedAt = lastLoop = Clock.seconds())
                .setExecute(() -> {
                    double now = Clock.seconds();
                    double loop = now - lastLoop;
                    if (loop > maxLoop) {
                        slowLoops++;
                        Recorder.note("auto", "slow loop", loop);
                        HubRecovery.watch(shooter.flywheel.getRawVelocity(), 1000 * loop);
                    }
                    else HubRecovery.watch(shooter.flywheel.getRawVelocity(), 0);
                    //one slow loop used to end the whole auto; the robot only runs away if the program really hangs
                    if (!Double.isFinite(now) || loop < 0 || loop > HUNG_LOOP_SECONDS) fault = "loop timing fault";
                    lastLoop = now;
                    Pose p = drive.pose();
                    Velocity v = drive.follower.velocity();
                    if (!(Double.isFinite(p.x()) && Double.isFinite(p.y()) && Double.isFinite(p.heading()) && Double.isFinite(v.vx) && Double.isFinite(v.vy) && Double.isFinite(v.omega))) fault = "invalid localization";
                    if (!drive.fault.isEmpty() && fault.isEmpty()) fault = drive.fault;
                })
                .setDone(() -> !fault.isEmpty() || Clock.seconds() - startedAt >= timeLimit);
        return sequential(race(sequential(steps), watchdog), instant(() -> {
            status = !fault.isEmpty() ? "stopped: " + fault : Clock.seconds() - startedAt >= timeLimit ? "auto time limit" : "done";
            finish();
        }));
    }

    private void finish() {

        if (blocker != null) blocker.set(false);
        if (intake != null) intake.stopNow();
        if (drive != null) drive.stop();
        if (shooter != null) shooter.home();
    }

    public void stopAll() {

        recordHandoff();
        handoff = false;
        if (recorder != null) {
            recorder.sample();
            recorder.close();
            recorder = null;
        }
        if (blocker != null) blocker.set(false);
        if (intake != null) intake.stopNow();
        if (shooter != null) shooter.stopNow();
        if (drive != null) drive.stop();
    }

    public void showInit(String name, boolean shoots) {

        Telemetry.log(name);
        Telemetry.log("Turret: start it pointing straight forward (home).");
        if (shoots) Telemetry.log("4 POLLEN loaded.");
        Telemetry.log("Start pose", drive.pose());
        shooter.turret.readSensors();
        Telemetry.log("Turret encoder", shooter.turret.encoderStatus());
    }

    public void show() {

        Telemetry.log("Status", status);
        Telemetry.log("Drive", drive.status);
        Telemetry.log("Fault", fault);
        Telemetry.log("Pose", drive.pose());
        Telemetry.log("Shots", shotsTaken + " (" + shotTimeouts + " fed before the flywheel was up)");
        Telemetry.log("Shot waiting on", shotWaitingOn);
        String encoders = !shooter.flywheel.getWheelFault().isEmpty() ? shooter.flywheel.getWheelFault() : shooter.flywheel.isEncoderDead() ? "FLYWHEEL: no encoder reading, feedforward only" : shooter.flywheel.getSpeedReader().driverLine();
        if (!encoders.isEmpty()) Telemetry.log(encoders);
        Telemetry.log("Loop", tickRate.describe());
    }
}
