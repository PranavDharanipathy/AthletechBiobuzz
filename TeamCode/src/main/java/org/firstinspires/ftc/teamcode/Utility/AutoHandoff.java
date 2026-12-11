package org.firstinspires.ftc.teamcode.Utility;

import com.pedropathing.math.Pose;

import org.firstinspires.ftc.teamcode.Systems.Turret.TurretBase;

//auto -> TeleOp: pose (no relocalizing after an auto) and turret encoder offset (quadrature is relative). Logic: HandoffState
public final class AutoHandoff {

    public static double MAX_AGE_SECONDS = 180;
    public static final HandoffState state = new HandoffState();

    private static boolean infoFromAuto, poseTaken, turretTaken;
    public static String lastResult = "nothing from an auto";

    private AutoHandoff() {}

    public static void begin(String autoName) {

        state.clear();
        state.auto = autoName;
        infoFromAuto = true;
    }

    //every auto loop; a pose the Pinpoint zeroed at Stop, or that jumped, is ignored and the last good one stays
    public static void record(Pose pose, TurretBase turret) {

        if (!infoFromAuto) return;
        double now = Clock.seconds();
        if (pose != null) state.offerPose(pose.x(), pose.y(), pose.heading(), now);
        if (turret != null && !turret.isEncoderFrozen()) state.offerTurret(turret.getPosition(), turret.getEncoderRaw(), turret.getEncoderOffset(), now);
    }

    //once, at TeleOp INIT: true if there is a fresh pose. Turret: TurretBase.continueFrom
    public static boolean take() {

        boolean fresh = infoFromAuto;
        infoFromAuto = false;
        double now = Clock.seconds();
        poseTaken = fresh && state.hasPose(now, MAX_AGE_SECONDS);
        turretTaken = fresh && state.hasTurret(now, MAX_AGE_SECONDS);
        if (!fresh) lastResult = "nothing from an auto";
        else if (!poseTaken) lastResult = String.format(java.util.Locale.US, "%s: no good pose (%s), start pose used", state.auto, state.lastRejection.isEmpty() ? "too old" : state.lastRejection);
        else lastResult = String.format(java.util.Locale.US, "pose from %s (%.0f s ago): x %.1f y %.1f heading %.0f deg%s", state.auto, now - state.poseAt, state.x, state.y, Math.toDegrees(state.heading), state.rejectedPoses > 0 ? String.format(java.util.Locale.US, " (%d bad readings ignored: %s)", state.rejectedPoses, state.lastRejection) : "");
        return poseTaken;
    }

    public static boolean poseFresh() {
        return poseTaken;
    }

    public static boolean turretFresh() {
        return turretTaken;
    }

    public static Pose pose() {
        return new Pose(state.x, state.y, state.heading);
    }
}
