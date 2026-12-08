package org.firstinspires.ftc.teamcode.Utility;

import com.pedropathing.math.Pose;


public final class AutoHandoff {

    public static boolean infoFromAuto;
    public static double x, y, heading, savedAt = Double.NaN;
    public static String auto = "";
    public static double MAX_AGE_SECONDS = 180;

    public static String lastResult = "nothing from an auto";

    private AutoHandoff() {}

    public static void record(String autoName, Pose pose) {

        if (pose == null || !MathUtil.isFinite(pose.x()) || !MathUtil.isFinite(pose.y()) || !MathUtil.isFinite(pose.heading())) return;
        x = pose.x();
        y = pose.y();
        heading = pose.heading();
        savedAt = Clock.seconds();
        auto = autoName;
        infoFromAuto = true;
    }

    public static boolean take() {

        boolean fresh = infoFromAuto;
        infoFromAuto = false;
        double age = Clock.seconds() - savedAt;
        if (!fresh) lastResult = "nothing from an auto";
        else if (!(age >= 0 && age <= MAX_AGE_SECONDS)) lastResult = String.format(java.util.Locale.US, "%s was %.0f s ago, ignored", auto, age);
        else {
            lastResult = String.format(java.util.Locale.US, "pose from %s (%.0f s ago): x %.1f y %.1f heading %.0f deg", auto, age, x, y, Math.toDegrees(heading));
            return true;
        }
        return false;
    }

    public static Pose pose() {
        return new Pose(x, y, heading);
    }
}
