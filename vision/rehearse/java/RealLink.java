package org.firstinspires.ftc.teamcode.Utility.ShotLink;

import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.CameraBurst;

//the robot's real ShotLink, ShotWire and CameraBurst on this PC: a robot that stands right, and somebody who presses when READY. Prints steps and permits
public class RealLink {

    public static void main(String[] args) throws Exception {

        CameraBurst c = new CameraBurst(Long.toHexString(System.nanoTime()));
        CameraBurst.Pads p = new CameraBurst.Pads();
        ShotLink link = new ShotLink(c.session(), () -> "page".getBytes(), Integer.parseInt(args[0]));
        link.start();
        System.out.println("listening " + link.problem());
        ShotWire.State s = new ShotWire.State();
        ShotWire.Want want = new ShotWire.Want();
        double begin = System.nanoTime() * 1e-9, nextPad = begin, openedAt = 0, ready = Double.NaN, balls = 0;
        long stamp = 0;
        String said = "";
        while (System.nanoTime() * 1e-9 - begin < Double.parseDouble(args[1])) {
            Thread.sleep(28);
            double now = System.nanoTime() * 1e-9;
            boolean press = c.step() == CameraBurst.Step.READY && now - ready > 0.6 || c.step() == CameraBurst.Step.SHOOT;
            if (c.step() != CameraBurst.Step.READY) ready = now;
            while (nextPad <= now) {
                stamp += 40;
                p.packet(nextPad, 1, 1, stamp, press ? 1 : 0, false);
                nextPad += 0.04;
            }
            if (link.takeGone()) c.gone();
            ShotWire.Want w = link.take();
            if (w != null) {
                want = w;
                c.want(w.seen, w.session, w.burst, w.balls, w.distance, w.speed, w.eyes, w.stop);
            }
            c.update(now, p.trigger(), now - p.packetAt(), p.upUntil(), false, true, true, 0.1, 45, c.speed(), 2300, 12.5, 60, 130, 270, "");
            if (want.d != null) c.table(want.tableId, want.ok, want.d, want.s);
            if (c.confirm(want.echoOk)) c.saved(want.echoOk, "");
            if (c.permit() && !s.blocker) openedAt = now;
            s.alliance = "RED";
            s.step = c.step().name();
            s.burst = c.burst();
            s.spent = c.spent();
            s.end = c.endReason();
            s.fault = c.fault();
            s.line = c.line();
            s.t = now;
            s.distance = 45;
            s.onTarget = s.still = true;
            s.target = s.wheel = c.speed();
            s.permit = s.blocker = c.permit();
            s.blockerTime = openedAt;
            s.trigger = p.trigger();
            s.battery = 12.5;
            s.top = 2250;
            s.tableSaved = c.savedId();
            s.tableProblem = c.tableProblem();
            s.echoId = c.echoId();
            s.echo = c.echo();
            link.publish(s);
            String say = c.step() + " " + (c.permit() ? 1 : 0) + " " + c.burst() + " " + c.endReason();
            if (!say.equals(said)) System.out.println(String.format(java.util.Locale.US, "%.4f ", now) + say);
            said = say;
        }
        link.stop();
    }
}
