package org.firstinspires.ftc.teamcode.Utility;

import com.pedropathing.localization.Localizer;
import com.pedropathing.localization.MotionState;
import com.pedropathing.math.Pose;
import com.pedropathing.math.Velocity;

import org.firstinspires.ftc.teamcode.Constants.DrivetrainConstants;
import org.firstinspires.ftc.teamcode.Utility.Recording.Recorder;

//setPose never writes the Pinpoint: its setPosition is 3 unchecked I2C writes and one axis kept snapping back to the old value
//(06-12 12:44 TeleOps: 253/261 in off after 5 re-sends, turret aimed off the field). The raw count runs on; setPose moves PoseOffset
public final class SoftPoseLocalizer implements Localizer {

    private static final double DEAD_SECONDS = 1, RESEND_AFTER_SECONDS = 0.2, RESEND_EVERY_SECONDS = 1;
    private static final int MAX_RESENDS = 3;

    private final Localizer raw;
    private final PoseOffset offset = new PoseOffset();
    private final PoseFilter filter = new PoseFilter(DrivetrainConstants.POD_LEFT_PER_FORWARD, DrivetrainConstants.POD_FORWARD_PER_LEFT);
    //a rebooted Pinpoint forgets the pod offsets, resolution and directions: this sends them again
    private final Runnable reconfigure;
    private MotionState state = MotionState.zero();
    private int glitches, rebases, resends;
    private double lastResend;
    private static SoftPoseLocalizer current;

    public SoftPoseLocalizer(Localizer raw, Runnable reconfigure) {

        this.raw = raw;
        this.reconfigure = reconfigure;
        current = this;
        filter.update(rawX(), rawY(), rawHeading(), 0, 0, 0, Clock.seconds());
        refresh();
    }

    //moves the pose without counting as a relocalization (WallFix)
    public static void shift(double dx, double dy) {

        if (current == null) return;
        current.offset.shift(dx, dy);
        current.refresh();
    }

    public static boolean isReadBad() {
        return current != null && current.filter.isBad();
    }

    //what the driver has to know about the pose, null = fine
    public static String problem() {

        if (current == null) return null;
        if (current.filter.badSeconds(Clock.seconds()) > DEAD_SECONDS) return "PINPOINT NOT ANSWERING: pose frozen, lock the turret (Y)";
        return current.filter.isLost() ? "PINPOINT RESTARTED: relocalize in the GARDEN" : null;
    }

    @Override
    public void setPose(Pose pose) {

        //onto the filtered pose, so relocalizing during a glitch can't save a wrong offset
        offset.set(filter.x(), filter.y(), filter.heading(), pose.x(), pose.y(), pose.heading());
        filter.found();
        refresh();
    }

    @Override
    public void update() {

        raw.update();
        MotionState s = raw.state();
        double now = Clock.seconds();
        if (s != null) filter.update(s.pose().x(), s.pose().y(), s.pose().heading(), s.velocity().vx, s.velocity().vy, s.velocity().omega, now);
        report(now);
        refresh();
    }

    @Override
    public MotionState state() {
        return state;
    }

    @Override
    public void reset() {

        raw.reset();
        offset.clear();
        filter.clear();
        refresh();
    }

    public Localizer raw() {
        return raw;
    }

    private void report(double now) {

        if (filter.glitches() != glitches) {
            glitches = filter.glitches();
            resends = 0;
            Recorder.note("pose", "Pinpoint read thrown away (zero or a jump)", glitches);
        }
        if (filter.rebases() != rebases) {
            rebases = filter.rebases();
            resends = 0;
            lastResend = 0;
            Recorder.note("pose", "Pinpoint restarted: carried on from the last good pose", rebases);
        }
        boolean needsConfig = filter.isLost() || filter.badSeconds(now) > RESEND_AFTER_SECONDS;
        if (reconfigure == null || !needsConfig || resends >= MAX_RESENDS || now - lastResend < RESEND_EVERY_SECONDS) return;
        resends++;
        lastResend = now;
        reconfigure.run();
        Recorder.note("pose", "Pinpoint setup sent again", resends);
    }

    private double rawX() {
        return raw.state() == null ? 0 : raw.state().pose().x();
    }

    private double rawY() {
        return raw.state() == null ? 0 : raw.state().pose().y();
    }

    private double rawHeading() {
        return raw.state() == null ? 0 : raw.state().pose().heading();
    }

    private void refresh() {

        Pose field = new Pose(offset.x(filter.x(), filter.y()), offset.y(filter.x(), filter.y()), offset.heading(filter.heading()));
        state = MotionState.ofVelocity(field, new Velocity(offset.vx(filter.vx(), filter.vy()), offset.vy(filter.vx(), filter.vy()), filter.omega()));
    }
}
