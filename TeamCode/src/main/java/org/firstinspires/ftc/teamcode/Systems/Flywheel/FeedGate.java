package org.firstinspires.ftc.teamcode.Systems.Flywheel;

import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;

//holds a ball back when the wheel won't be inside this shot's window by the time that ball reaches it. Balls closer than `commit`
//to the wheel are already past the blocker: they'll hit no matter what, so the prediction takes their speed off first. Open: it
//judges the first ball it can still stop; shut: one let go now, firstContact later
public final class FeedGate {

    public interface Predictor {
        //the wheel's speed `seconds` from now, with a ball hitting at each of the first `balls` of `hits` (seconds from now)
        double speedIn(double seconds, double[] hits, int balls);
    }

    //early: balls come up to this much sooner than expected, judge them then (a recovering wheel is slower earlier); margins keep
    //clear of the window's edges, more to let one go than to keep going
    public double commit = 0.12, early = 0.05, stayMargin = 8, enterMargin = 15, minClosed = 0.06;
    //a trigger press at least this long that got no ball out (the blocker never stayed open long enough to send one)
    public double starveSeconds = 0.4;
    //the first ball of an opening only counts as past the blocker this long after `commit` says so: shutting for the next ball
    //while the first one isn't really through stops both, and a gate that does that every time never lets a ball out
    public double firstGuard = 0.04;
    //off both edges while a ball past the blocker hasn't hit: its drop varies ~34 ticks/s, so the next one can't be judged yet
    public double unseenMargin;
    //Flywheel.getContacts() (-1: not given)
    public int contacts = -1;
    //an opening that sent no ball: the next ones stay open this much longer, until one hits
    public double emptyExtra = 0.05, emptyExtraMax = 0.2;
    //mid-burst the next ball waits at the blocker: it hits sooner than a burst's first (NaN: the same)
    public double reopenContact = Double.NaN, reopenWithin = 0.6;
    //a ball past the blocker this late never came
    public double pendingKeep = 0.05;
    private double arrival, extra, emptyCheckAt = Double.NaN;
    private boolean arrived;
    private int contactsAtOpen;
    //infinite: no limit (the SHT and the Sim judge the gate itself)
    public double maxHold = Double.POSITIVE_INFINITY;
    public int forced;
    private double heldSince = Double.NaN, forcedUntil = Double.NEGATIVE_INFINITY;
    public double predictedError = Double.NaN, judgedIn = Double.NaN;
    public boolean open;
    public int holds, committed, starved;
    public double heldSeconds;
    private double closedAt = Double.NEGATIVE_INFINITY, last = Double.NaN, pressStart = Double.NaN, openedAt = Double.NaN;
    private boolean wasWanted, pressFed;
    private final double[] hits = new double[8], pending = new double[8];
    private int pendingCount;

    //FlywheelConstants.FEED_GATE_*, every loop (dashboard)
    public void configure(int contactsSeen) {

        boolean wait = FlywheelConstants.FEED_GATE_WAIT_FOR_DIP;
        commit = FlywheelConstants.FEED_GATE_COMMIT;
        early = FlywheelConstants.FEED_GATE_EARLY;
        contacts = wait ? contactsSeen : -1;
        unseenMargin = wait ? FlywheelConstants.FEED_GATE_UNSEEN_MARGIN : 0;
        reopenContact = wait ? FlywheelConstants.FEED_GATE_REOPEN_CONTACT_SECONDS : Double.NaN;
        firstGuard = wait ? FlywheelConstants.FEED_GATE_FIRST_GUARD : 0.04;
        pendingKeep = wait ? 0.1 : 0.05;
    }

    //nextContact: when the next ball is due while open (NaN = unknown)
    public boolean update(double now, boolean wanted, double target, Predictor predictor, double nextContact, double firstContact, double interval, double below, double above) {

        double dt = Double.isNaN(last) ? 0 : now - last;
        last = now;
        if (wanted && !wasWanted) {
            pressStart = now;
            pressFed = false;
        }
        if (!wanted && wasWanted && !pressFed && now - pressStart >= starveSeconds) starved++;
        wasWanted = wanted;
        int balls = 0;
        if (contacts >= 0 && contacts != contactsAtOpen) {
            contactsAtOpen = contacts;
            extra = 0;
            emptyCheckAt = Double.NaN;
            //the oldest ball on the way is the one just seen
            if (pendingCount > 0) {
                pendingCount--;
                System.arraycopy(pending, 1, pending, 0, pendingCount);
            }
            else if (open && now - openedAt >= 0.6 * arrival) arrived = true;
        }
        else if (now >= emptyCheckAt) {
            extra = Math.min(emptyExtraMax, extra + emptyExtra);
            emptyCheckAt = Double.NaN;
        }
        if (!open) arrival = reopenContact == reopenContact && now - closedAt < reopenWithin ? reopenContact : firstContact;
        double contact = now + arrival;
        boolean through = open && now - openedAt >= arrival - commit + firstGuard + extra;
        for (int k = 0; k < pendingCount; k++) if (pending[k] > now - pendingKeep && balls < hits.length) hits[balls++] = Math.max(0, pending[k] - now);
        if (open) {
            if (reopenContact == reopenContact && !arrived) nextContact = openedAt + arrival;
            contact = Double.isNaN(nextContact) || nextContact < now - 0.1 ? now + interval : nextContact;
            if (!through) contact = Math.max(now, openedAt + arrival);
            while (through && contact - now < commit && balls < hits.length) {
                hits[balls++] = Math.max(0, contact - now);
                contact += Math.max(0.05, interval);
            }
        }
        committed = balls;
        if (!wanted || !(target > 0)) {
            close(now, balls);
            heldSince = Double.NaN;
            forcedUntil = Double.NEGATIVE_INFINITY;
            predictedError = Double.NaN;
            return false;
        }
        judgedIn = Math.max(0, contact - now - early);
        predictedError = predictor.speedIn(judgedIn, hits, balls) - target;
        double unseen = balls > 0 ? unseenMargin : 0;
        boolean stay = predictedError >= -(below - stayMargin - unseen) && predictedError <= above - stayMargin - unseen;
        boolean enter = predictedError >= -(below - enterMargin - unseen) && predictedError <= above - enterMargin - unseen;
        if (open) heldSince = Double.NaN;
        else if (Double.isNaN(heldSince)) heldSince = now;
        else if (now - heldSince >= maxHold && !enter) {
            enter = true;
            forced++;
            //long enough for that one ball to get past the blocker
            forcedUntil = now + arrival - commit + firstGuard + extra;
        }
        if (now < forcedUntil) stay = true;
        if (open && !stay) {
            close(now, balls);
            holds++;
        }
        else if (!open && enter && now - closedAt >= minClosed) {
            open = true;
            openedAt = now;
            arrived = false;
            if (reopenContact != reopenContact) pendingCount = 0;
        }
        if (!open) heldSeconds += dt;
        else if (through) pressFed = true;
        return open;
    }

    //the balls already through still land
    private void close(double now, int balls) {

        if (open) {
            closedAt = now;
            pendingCount = 0;
            for (int k = 0; k < balls; k++) pending[pendingCount++] = now + hits[k];
            //by then a ball that got through has hit and been seen
            if (contacts >= 0 && balls > 0 && emptyCheckAt != emptyCheckAt) emptyCheckAt = now + hits[0] + 0.15;
        }
        open = false;
    }

    public void reset() {

        open = false;
        predictedError = judgedIn = Double.NaN;
        closedAt = Double.NEGATIVE_INFINITY;
        last = pressStart = openedAt = Double.NaN;
        wasWanted = false;
        pendingCount = committed = 0;
        heldSince = Double.NaN;
        forcedUntil = Double.NEGATIVE_INFINITY;
        extra = 0;
        emptyCheckAt = Double.NaN;
        arrived = false;
    }
}
