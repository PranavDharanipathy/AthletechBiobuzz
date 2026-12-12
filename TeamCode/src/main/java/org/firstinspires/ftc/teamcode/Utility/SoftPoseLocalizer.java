package org.firstinspires.ftc.teamcode.Utility;

import com.pedropathing.localization.Localizer;
import com.pedropathing.localization.MotionState;
import com.pedropathing.math.Pose;
import com.pedropathing.math.Velocity;

//setPose never writes the Pinpoint: its setPosition is 3 unchecked I2C writes and one axis kept snapping back to the old value
//(06-12 12:44 TeleOps: 253/261 in off after 5 re-sends, turret aimed off the field). The raw count runs on; setPose moves PoseOffset
public final class SoftPoseLocalizer implements Localizer {

    private final Localizer raw;
    private final PoseOffset offset = new PoseOffset();
    private MotionState state = MotionState.zero();

    public SoftPoseLocalizer(Localizer raw) {

        this.raw = raw;
        refresh();
    }

    @Override
    public void setPose(Pose pose) {

        Pose r = rawPose();
        offset.set(r.x(), r.y(), r.heading(), pose.x(), pose.y(), pose.heading());
        refresh();
    }

    @Override
    public void update() {

        raw.update();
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
        refresh();
    }

    public Localizer raw() {
        return raw;
    }

    private Pose rawPose() {

        MotionState s = raw.state();
        return s == null ? new Pose(0, 0, 0) : s.pose();
    }

    private void refresh() {

        MotionState s = raw.state();
        if (s == null) return;
        Pose r = s.pose();
        Velocity v = s.velocity();
        Pose field = new Pose(offset.x(r.x(), r.y()), offset.y(r.x(), r.y()), offset.heading(r.heading()));
        state = MotionState.ofVelocity(field, new Velocity(offset.vx(v.vx, v.vy), offset.vy(v.vx, v.vy), v.omega));
    }
}
