package org.firstinspires.ftc.teamcode.Utility;

import com.qualcomm.robotcore.hardware.DcMotor;
import com.qualcomm.robotcore.hardware.DcMotorController;
import com.qualcomm.robotcore.hardware.HardwareMap;
import com.qualcomm.robotcore.hardware.ServoController;

import org.firstinspires.ftc.teamcode.Utility.Recording.Recorder;

import java.util.List;

//a brownout resets a hub and leaves every motor and servo switched off until the OpMode is restarted (2028-06-11 21:39: full stick and
//9 V of flywheel for 7 s, nothing moved). This sets the controllers up again, the way the SDK does when an OpMode starts.
//Never run on the robot yet: only acts once a reset is seen
public final class HubRecovery {

    public static volatile int count;
    public static boolean enabled = true;
    private static HardwareMap map;
    private static List<DcMotor> motors;
    private static DcMotor.RunMode[] modes;
    private static DcMotor.ZeroPowerBehavior[] stops;
    private static double last = Double.NEGATIVE_INFINITY, lastSpeed;
    private static int tries;

    private HubRecovery() {}

    //once everything is configured
    public static void start(HardwareMap hardwareMap) {

        map = hardwareMap;
        motors = hardwareMap.getAll(DcMotor.class);
        modes = new DcMotor.RunMode[motors.size()];
        stops = new DcMotor.ZeroPowerBehavior[motors.size()];
        for (int k = 0; k < modes.length; k++) {
            modes[k] = motors.get(k).getMode();
            stops[k] = motors.get(k).getZeroPowerBehavior();
        }
        tries = 0;
        lastSpeed = 0;
        last = Double.NEGATIVE_INFINITY;
    }

    //a wheel at speed can't read 0 one loop later: its hub restarted
    public static void watch(double flywheelSpeed, double loopMs) {

        if (loopMs > 150 && Math.abs(flywheelSpeed) <= 2 && Math.abs(lastSpeed) > 600) happened();
        lastSpeed = flywheelSpeed;
    }

    public static void happened() {

        double now = Clock.seconds();
        if (!enabled || map == null || now - last < 2 || tries >= 5) return;
        last = now;
        tries++;
        try {
            for (DcMotorController c : map.getAll(DcMotorController.class)) c.resetDeviceConfigurationForOpMode();
            for (ServoController c : map.getAll(ServoController.class)) c.resetDeviceConfigurationForOpMode();
            for (int k = 0; k < modes.length; k++) {
                motors.get(k).setMode(modes[k]);
                motors.get(k).setZeroPowerBehavior(stops[k]);
            }
            count++;
            Recorder.note("power", "hub restarted (brownout): motors and servos set up again", count);
        }
        catch (RuntimeException e) {
            Recorder.note("power", "hub restarted, setting it up again failed: " + e.getMessage());
        }
    }
}
