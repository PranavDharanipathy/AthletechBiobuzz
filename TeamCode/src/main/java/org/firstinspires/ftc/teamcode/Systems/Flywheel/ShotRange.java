package org.firstinspires.ftc.teamcode.Systems.Flywheel;

import java.util.Locale;

//can a shot from here go in at all. Outside the table the wheel just runs the speed of its end
public final class ShotRange {

    private ShotRange() {}

    //"" when it can. from, to: the table's ends, more: how far past them it still counts, open: some speed goes in from this side (CellGeometry)
    public static String problem(double distance, double from, double to, double more, boolean open) {

        if (!(distance == distance && from <= to)) return "";
        if (distance < from - more) return String.format(Locale.US, "TOO CLOSE (%.0f in, shots begin at %.0f): back off %.0f in", distance, from, Math.ceil(from - distance));
        if (distance > to + more) return String.format(Locale.US, "TOO FAR (%.0f in, shots end at %.0f): %.0f in closer", distance, to, Math.ceil(distance - to));
        return open ? "" : String.format(Locale.US, "NO WAY IN from this close to the side (%.0f in): back off or come round to the front", distance);
    }
}
