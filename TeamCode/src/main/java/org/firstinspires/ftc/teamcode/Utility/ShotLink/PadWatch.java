package org.firstinspires.ftc.teamcode.Utility.ShotLink;

import com.qualcomm.robotcore.hardware.Gamepad;
import com.qualcomm.robotcore.robocol.RobocolDatagram;

import org.firstinspires.ftc.robotcore.internal.network.CallbackResult;
import org.firstinspires.ftc.robotcore.internal.network.NetworkConnectionHandler;
import org.firstinspires.ftc.robotcore.internal.network.RecvLoopRunnable;
import org.firstinspires.ftc.robotcore.internal.ui.GamepadUser;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.CameraBurst;

//reads the Driver Station's gamepad packets next to the SDK. gamepad1 alone can't be trusted with a shot: it keeps its last values for 2 s
//when the radio is gone, and the dashboard can write it. SDK internals: check again after an SDK upgrade (DEV_NOTES)
public final class PadWatch extends RecvLoopRunnable.DegenerateCallback {

    private final CameraBurst.Pads pads = new CameraBurst.Pads();
    private final Gamepad packet = new Gamepad();
    private boolean on;

    //as of the last read()
    public double trigger = Double.NaN, packetAt = Double.NEGATIVE_INFINITY, upUntil = Double.NEGATIVE_INFINITY, otherAt = Double.NEGATIVE_INFINITY;
    public String problem = "";

    public void start() {

        try {
            NetworkConnectionHandler.getInstance().pushReceiveLoopCallback(this);
            on = true;
        }
        catch (RuntimeException | LinkageError e) {
            problem = "gamepad packets can't be read (" + e + "): Shot Cam can't shoot";
        }
    }

    public void stop() {

        if (!on) return;
        on = false;
        NetworkConnectionHandler.getInstance().removeReceiveLoopCallback(this);
    }

    //the loop
    public void read() {

        synchronized (pads) {
            trigger = pads.trigger();
            packetAt = pads.packetAt();
            upUntil = pads.upUntil();
            otherAt = pads.otherAt();
        }
    }

    private static double cameAt(RobocolDatagram datagram) {

        long ns = datagram.getNanoTimeReceived();
        return (ns != 0 ? ns : System.nanoTime()) * 1e-9;
    }

    @Override
    public CallbackResult heartbeatEvent(RobocolDatagram datagram) {

        double at = cameAt(datagram);
        synchronized (pads) {
            pads.heard(at);
        }
        return CallbackResult.NOT_HANDLED;
    }

    @Override
    public CallbackResult gamepadEvent(RobocolDatagram datagram) {

        double at = cameAt(datagram);
        try {
            packet.fromByteArray(datagram.getData());
        }
        catch (RuntimeException e) {
            return CallbackResult.NOT_HANDLED;
        }
        GamepadUser user = packet.getUser();
        if (user == null) return CallbackResult.NOT_HANDLED;
        synchronized (pads) {
            pads.packet(at, user.id, packet.getGamepadId(), packet.timestamp, packet.right_trigger, other(packet, user == GamepadUser.ONE));
        }
        return CallbackResult.NOT_HANDLED;
    }

    //anything but gamepad 1's right trigger
    public static boolean other(Gamepad g, boolean first) {

        double most = Math.max(Math.max(Math.abs(g.left_stick_x), Math.abs(g.left_stick_y)), Math.max(Math.abs(g.right_stick_x), Math.abs(g.right_stick_y)));
        return !(most <= 0.1) || !(g.left_trigger <= 0.1) || !first && !(g.right_trigger <= 0.1) || g.a || g.b || g.x || g.y || g.dpad_up || g.dpad_down || g.dpad_left || g.dpad_right || g.left_bumper || g.right_bumper || g.left_stick_button || g.right_stick_button || g.start || g.back || g.guide || g.touchpad;
    }
}
