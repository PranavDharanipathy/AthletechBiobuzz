package org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent;

import java.util.Locale;

//relocalizing for the Shot Tuner: MAIN in the GARDEN corner twice, driving out in between. Two that agree are averaged, one that's off shows
public final class CornerCheck {

    public static final double AGREE_INCHES = 2.5, AGREE_DEGREES = 3, OUT_INCHES = 6;
    //never two alike: take the last one rather than stay here for ever
    private static final int MOST = 6;

    //every press where the old position says it was, so all are in one frame
    private final double[] px = new double[MOST], py = new double[MOST], ph = new double[MOST];
    private int presses;
    private double frameX, frameY, frameH, farthest;
    private boolean done = true, agreed;
    private String note = "";

    //what to set the position to now
    public double x, y, heading;
    //the last round: how far the position before it was off (nothing on the first one)
    public double jump = Double.NaN;

    //every loop between presses
    public void moved(double atX, double atY) {
        if (!done) farthest = Math.max(farthest, Math.hypot(atX - x, atY - y));
    }

    //MAIN with the robot still. at: the position as it is, corner: what it should be, headings in rad
    //false = nothing done: it never left the corner
    public boolean press(double atX, double atY, double atHeading, double cornerX, double cornerY, double cornerHeading) {

        if (done) {
            presses = 0;
            frameX = frameY = frameH = 0;
            done = agreed = false;
        }
        else if (farthest < OUT_INCHES) {
            note = "drive OUT of the corner first, then in again and MAIN";
            return false;
        }
        int last = presses++;
        px[last] = atX - frameX;
        py[last] = atY - frameY;
        ph[last] = turn(atHeading - frameH);
        double sx = 0, sy = 0, sh = 0, apart = 0, turned = 0;
        int like = 0;
        for (int k = 0; k <= last; k++) {
            double off = Math.hypot(px[k] - px[last], py[k] - py[last]), twist = turn(ph[k] - ph[last]);
            if (k == last - 1) {
                apart = off;
                turned = Math.toDegrees(Math.abs(twist));
            }
            if (off > AGREE_INCHES || Math.toDegrees(Math.abs(twist)) > AGREE_DEGREES) continue;
            sx += px[k] - px[last];
            sy += py[k] - py[last];
            sh += twist;
            like++;
        }
        agreed = like > 1;
        done = agreed || presses >= MOST;
        x = cornerX - sx / like;
        y = cornerY - sy / like;
        heading = turn(cornerHeading - sh / like);
        frameX = x - px[last];
        frameY = y - py[last];
        frameH = turn(heading - ph[last]);
        farthest = 0;
        jump = done ? Math.hypot(frameX, frameY) : Double.NaN;
        if (agreed) note = "position checked: two times in the corner agree";
        else if (done) note = "no two times in the corner were alike: check the Pinpoint and its pods";
        else if (presses == 1) note = "once more: drive OUT, square in again, MAIN";
        else note = String.format(Locale.US, "the last two were %.1f in and %.0f deg apart. Anything in the corner? OUT, square in again, MAIN", apart, turned);
        return true;
    }

    public boolean isDone() {
        return done;
    }

    //two alike, not just the last of too many
    public boolean isAgreed() {
        return agreed;
    }

    public String note() {
        return note;
    }

    private static double turn(double angle) {
        return Math.atan2(Math.sin(angle), Math.cos(angle));
    }
}
