package org.firstinspires.ftc.teamcode.Tuners.Load;

public final class LoadSchedule {

    public enum Action {
        NONE, BEGIN, END
    }

    private boolean wanted, running;
    private double startedAt;

    public Action start(boolean enabled, double now) {

        wanted = true;
        return enabled ? begin(now) : Action.NONE;
    }

    public Action update(boolean enabled, double now) {

        if (!enabled) return end();
        return wanted ? begin(now) : Action.NONE;
    }

    public Action stop() {

        wanted = false;
        return end();
    }

    public Action toggle(boolean enabled, double now) {
        return wanted ? stop() : start(enabled, now);
    }

    public boolean intakeOn(double now, double duty, double cycle) {

        if (!running) return false;
        if (duty >= 1 || !(cycle > 0)) return duty > 0;
        return (now - startedAt) % cycle < duty * cycle;
    }

    public boolean isRunning() {
        return running;
    }

    public boolean isWanted() {
        return wanted;
    }

    private Action begin(double now) {

        if (running) return Action.NONE;
        running = true;
        startedAt = now;
        return Action.BEGIN;
    }

    private Action end() {

        if (!running) return Action.NONE;
        running = false;
        return Action.END;
    }
}
