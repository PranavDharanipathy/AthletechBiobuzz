package org.firstinspires.ftc.teamcode.Constants;

import com.pedropathing.algorithm.Foresight;
import com.pedropathing.algorithm.ForesightConfig;
import com.pedropathing.controllers.Controller;
import com.pedropathing.follower.Follower;
import com.pedropathing.math.Matrix;
import com.pedropathing.math.Vector2D;
import com.pedropathing.revhub.drivetrains.Mecanum;
import com.pedropathing.revhub.drivetrains.MecanumConfig;
import com.pedropathing.revhub.localizers.PinpointConfig;
import com.pedropathing.revhub.localizers.PinpointLocalizer;
import com.qualcomm.hardware.gobilda.GoBildaPinpointDriver;
import com.qualcomm.robotcore.hardware.DcMotorSimple;
import com.qualcomm.robotcore.hardware.HardwareMap;

import org.firstinspires.ftc.robotcore.external.navigation.DistanceUnit;

public class DrivetrainConstants {

    public static MecanumConfig driveConfig = new MecanumConfig(
            c -> {
                c.frontLeftName.set(DeviceConstants.leftFrontMotorDeviceName);
                c.backLeftName.set(DeviceConstants.leftBackMotorDeviceName);
                c.frontRightName.set(DeviceConstants.rightFrontMotorDeviceName);
                c.backRightName.set(DeviceConstants.rightBackMotorDeviceName);

                c.frontLeftDirection.set(DcMotorSimple.Direction.FORWARD);
                c.frontRightDirection.set(DcMotorSimple.Direction.REVERSE);
                c.backLeftDirection.set(DcMotorSimple.Direction.FORWARD);
                c.backRightDirection.set(DcMotorSimple.Direction.REVERSE);
            }
    );

    public static PinpointConfig localizerConfig = new PinpointConfig(c -> {
        c.name.set(DeviceConstants.pinpointDeviceName);
        c.podType.set(GoBildaPinpointDriver.GoBildaOdometryPods.goBILDA_4_BAR_POD);
        c.xPodOffset.set(-3.31);
        c.yPodOffset.set(-6.55);
        c.xPodDirection.set(GoBildaPinpointDriver.EncoderDirection.FORWARD);
        //reversed: WIPTests 23:45/00:08 read stick-right as moving left, and turns in place as 28-30 in/s sideways (= 2 x 6.55 in x omega)
        c.yPodDirection.set(GoBildaPinpointDriver.EncoderDirection.REVERSED);
        c.globalDistanceUnit.set(DistanceUnit.INCH);
        c.offsetUnits.set(DistanceUnit.INCH);
    });

    //the pods aren't square to the wheels: driving straight reads as drifting sideways. 25 relocalizations and the stick-straight stretches
    //agree (06-12, REALITY.md). 0 = off. Measure again after touching the pods: tools/pod_skew.py
    public static double POD_LEFT_PER_FORWARD = 0.018, POD_FORWARD_PER_LEFT = 0.027;

    public static ForesightConfig foresightConfig = new ForesightConfig(
            c -> {
                Controller primaryTranslationalForward = Controller.proportional(0.2937649318548026);
                Controller secondaryTranslationalForward = Controller.proportional(0.10853829277680327);
                Controller primaryTranslationalLateral = Controller.proportional(0.41627722365706876);
                Controller secondaryTranslationalLateral = Controller.proportional(0.15380331100901315);

                c.forwardTranslational.set(Controller.piecewise(secondaryTranslationalForward).put(2.5, primaryTranslationalForward));
                c.strafeTranslational.set(Controller.piecewise(secondaryTranslationalLateral).put(2.5, primaryTranslationalLateral));

                c.coast.set(Controller.proportionalFeedforward(0.009125522833528717));
                c.brake.set(Controller.proportionalFeedforward(0.007756694408499409));

                c.headingFeedback.set(Controller.proportional(5.409745022011785));
                c.headingBrakeCoefficients.set(Vector2D.cartesian(0.07757637851107656, 0.004874692141584025));

                c.linearBrakeCoefficients.set(Matrix.diag(0.17209077264681646, 0.0921727558118962));
                c.quadraticBrakeCoefficients.set(Matrix.diag(6.867355877288402E-4, 0.0016353612394525772));

                c.maxAchievableForwardVelocity.set(96.62711803097581);
                c.maxAchievableStrafeVelocity.set(76.43024433139651);
                c.naturalForwardDeceleration.set(20.42284399125947);
                c.naturalStrafeDeceleration.set(50.87308334760148);
            }
    );

    public static boolean DRIVE_HOLD_ENABLED = false;
    //still was 1 in/s: the reading flickers around 1 at rest, so "stopped" never lasted (2028-06-11 23:38 waited out timeouts)
    public static double AUTO_ARRIVE_INCHES = 3, AUTO_ARRIVE_DEGREES = 10, AUTO_STILL_INCHES_PER_SECOND = 2.5, AUTO_STILL_DEGREES_PER_SECOND = 5, AUTO_STILL_SECONDS = 0.3;
    //Drive.creep: power = speed / full-power speed (Foresight's tuned max forward 96.6) + ks + kp on the speed error; stall = slower than
    //AUTO_CREEP_STALL for AUTO_CREEP_STALL_SECONDS after AUTO_CREEP_START_SECONDS
    public static double AUTO_CREEP_FULL_POWER_INCHES_PER_SECOND = 96.6, AUTO_CREEP_FULL_POWER_STRAFE_INCHES_PER_SECOND = 76.4, AUTO_CREEP_KS = 0.07, AUTO_CREEP_KP = 0.01, AUTO_CREEP_MAX_POWER = 0.5;
    //from a stop it barely moved (0.1-0.8 in then "stalled", every 2028-06-12 auto): power climbs by KI per in/s short per s, and a stall
    //only counts once it is pushing at AUTO_CREEP_MAX_POWER
    public static double AUTO_CREEP_KI = 0.06;
    //heading held while creeping, power per rad
    public static double AUTO_CREEP_TURN_KP = 0.6, AUTO_CREEP_MAX_TURN = 0.2;
    //a path that times out farther than this from its end skips the creeps after it
    public static double AUTO_MISSED_INCHES = 6;
    public static double AUTO_CREEP_START_SECONDS = 0.3, AUTO_CREEP_STALL_INCHES_PER_SECOND = 3, AUTO_CREEP_STALL_SECONDS = 0.25;
    public static double[] DRIVE_KS = {TunedConstants.DRIVE_FORWARD_KS, TunedConstants.DRIVE_STRAFE_KS, TunedConstants.DRIVE_TURN_KS};
    public static double[] DRIVE_KV = {TunedConstants.DRIVE_FORWARD_KV, TunedConstants.DRIVE_STRAFE_KV, TunedConstants.DRIVE_TURN_KV};
    public static double[] DRIVE_KA = {TunedConstants.DRIVE_FORWARD_KA, TunedConstants.DRIVE_STRAFE_KA, TunedConstants.DRIVE_TURN_KA};
    public static double[] DRIVE_MAX_ACCEL = {TunedConstants.DRIVE_FORWARD_MAX_ACCEL, TunedConstants.DRIVE_STRAFE_MAX_ACCEL, TunedConstants.DRIVE_TURN_MAX_ACCEL};
    public static double[] DRIVE_MAX_DECEL = {TunedConstants.DRIVE_FORWARD_MAX_DECEL, TunedConstants.DRIVE_STRAFE_MAX_DECEL, TunedConstants.DRIVE_TURN_MAX_DECEL};
    public static double[] DRIVE_BANDWIDTH = {TunedConstants.DRIVE_FORWARD_BANDWIDTH, TunedConstants.DRIVE_STRAFE_BANDWIDTH, TunedConstants.DRIVE_TURN_BANDWIDTH};
    public static double DRIVE_DAMPING = 1.6, DRIVE_INTEGRAL_RATIO = 0.8;
    public static double DRIVE_MAX_INTEGRAL_POWER = 0.3;
    public static double DRIVE_LEASH_INCHES = 4, DRIVE_LEASH_DEGREES = 20;
    public static double DRIVE_ACCEL_FRACTION = 0.9;
    //pose read to the wheels pushing: 0.04 in the logs (0.03-0.06), and 0.06 holds as well up to 0.09. 0.12 until 2026-12-30: that was until the pose moved
    public static double DRIVE_COMMAND_DELAY_SECONDS = 0.06;
    public static double DRIVE_VOLTAGE_SAMPLE_PERIOD = 0.05, DRIVE_VOLTAGE_FILTER_TAU = 0.1;

    public static Follower createFollower(HardwareMap h) {

        return new Follower(
                //relocalizing moves a software offset, never writes the Pinpoint (SoftPoseLocalizer)
                new org.firstinspires.ftc.teamcode.Utility.SoftPoseLocalizer(new PinpointLocalizer(h, localizerConfig), () -> configurePinpoint(h)),
                new Mecanum(h, driveConfig),
                new Foresight(foresightConfig)
        );
    }

    //what PinpointLocalizer sends when it's made, without the reset
    private static void configurePinpoint(HardwareMap h) {

        GoBildaPinpointDriver pinpoint = h.get(GoBildaPinpointDriver.class, DeviceConstants.pinpointDeviceName);
        pinpoint.setOffsets(localizerConfig.xPodOffset.get(), localizerConfig.yPodOffset.get(), localizerConfig.offsetUnits.get());
        pinpoint.setEncoderResolution(localizerConfig.podType.get());
        pinpoint.setEncoderDirections(localizerConfig.xPodDirection.get(), localizerConfig.yPodDirection.get());
    }
}
