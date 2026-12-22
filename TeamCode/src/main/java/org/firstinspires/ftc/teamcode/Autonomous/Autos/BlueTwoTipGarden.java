package org.firstinspires.ftc.teamcode.Autonomous.Autos;

import com.pedropathing.paths.Path;
import com.pedropathing.ivy.Command;
import com.pedropathing.ivy.Scheduler;
import com.pedropathing.math.Pose;

import org.firstinspires.ftc.teamcode.Autonomous.AutoSubsystems.Drive;
import org.firstinspires.ftc.teamcode.Systems.Alliance.Alliance;
import org.firstinspires.ftc.teamcode.Systems.AthletechRobot;

import dev.nextftc.robot.opmode.NextAutonomous;
import dev.nextftc.robot.opmode.NextOpMode;

import static com.pedropathing.ivy.commands.Commands.conditional;
import static com.pedropathing.ivy.commands.Commands.waitMs;
import static com.pedropathing.ivy.groups.Groups.parallel;
import static com.pedropathing.ivy.groups.Groups.sequential;
import static org.firstinspires.ftc.teamcode.Constants.Autos.BlueTwoTipGardenConstants.*;

@NextAutonomous(name = "Blue 2 Tips (preload, GARDEN + FLOWER) + Park", group = "A_Match")
public final class BlueTwoTipGarden extends NextOpMode {

    private final AthletechRobot robot;
    private final Command routine;

    public BlueTwoTipGarden(AthletechRobot robot) {

        super(robot);
        this.robot = robot;

        Pose start = Drive.pose(START);
        Pose preloadShot = Drive.pose(PRELOAD_SHOT);
        Pose gardenStage = Drive.pose(GARDEN_STAGE);
        Pose gardenTouch = Drive.pose(GARDEN_TOUCH);
        Pose laneStart = Drive.pose(LANE_START);
        Pose turnEnd = Drive.pose(TURN_END);
        Pose laneEnd = Drive.pose(LANE_END);
        Pose stageTurnEnd = Drive.pose(STAGE_TURN_END);
        Pose sideStage = Drive.pose(SIDE_FLOWER_STAGE);
        Pose wallStage = Drive.pose(WALL_SHOT_STAGE);
        Pose park = Drive.pose(PARK);
        Pose allianceStage = Drive.pose(ALLIANCE_FLOWER_STAGE);
        Pose parkLow = Drive.pose(PARK_LOW);
        AthletechRobot.requireCell(start, FIRST_CELL_SCORING_SIDE, "START");
        AthletechRobot.requireCell(preloadShot, FIRST_CELL_SCORING_SIDE, "PRELOAD_SHOT");
        AthletechRobot.requireCell(sideStage, !FIRST_CELL_SCORING_SIDE, "SIDE_FLOWER_STAGE");
        AthletechRobot.requireCell(wallStage, !FIRST_CELL_SCORING_SIDE, "WALL_SHOT_STAGE");
        robot.startStowed();
        robot.init(hardwareMap, start);
        //open from INIT (powered now): the 4 preload sit fully in the intake, which only spins to feed them
        robot.blocker.set(true);
        robot.configureAuto(AUTO_LIMIT_SECONDS, MAX_LOOP_SECONDS);
        robot.drive.configure(POSITION_ERROR_INCHES, HEADING_ERROR_DEGREES, PATH_TIMEOUT_SECONDS);
        robot.configureShots(SHOT_FEED_SECONDS, SHOT_SETTLE_SECONDS, SHOT_TIMEOUT_SECONDS, FLYWHEEL_ERROR_TICKS_PER_SECOND);

        Path toGarden = Drive.curve(preloadShot, GARDEN_CONTROLS, gardenStage);
        //off the partners' wall tiles, straight lines only: half the turn on the first straight, sideways past the HIVE, the rest on the last (no stop)
        Path toWallFromGarden = Drive.chain(Drive.curve(gardenTouch, LANE_START_CONTROLS, laneStart), Drive.line(laneStart, turnEnd), Drive.line(turnEnd, laneEnd), Drive.line(laneEnd, stageTurnEnd), Drive.line(stageTurnEnd, wallStage));
        //straight there and back (Pranav: no L)
        //back: straight off the wall, then over (a straight diagonal's corner swept the FLOWER)
        double[] backOff = {wallStage.x(), wallStage.y() + 0.6 * (sideStage.y() - wallStage.y()), sideStage.x() + 0.4 * (wallStage.x() - sideStage.x()), sideStage.y()};
        Path wallToStage = Drive.curve(wallStage, backOff, sideStage);
        Path toWallShot = Drive.line(sideStage, wallStage);
        Path toLoadingZone = Drive.line(wallStage, park);
        Path toAllianceFlower = Drive.curve(wallStage, ALLIANCE_FLOWER_CONTROLS, allianceStage);
        Path toLoadingZoneLow = Drive.curve(allianceStage, PARK_LOW_CONTROLS, parkLow);

        //tip 1 = the preload (it tips the HIVE alone); tip 2 = GARDEN + side FLOWER from the other half. Never more than 4 held.
        //the turret aims at the CELL every loop of every path, so each shot only waits for the robot to stop
        routine = robot.autonomous(
                robot.shooter.rampUp(),
                //while the wheel spins up (~1.7 s): back off the wall, then the dropdown drops (its roller takes the front preload balls). Dropped at
                //START it pressed on the wall and only 1-3 of 4 left (06-12 autos)
                robot.drive.creep(-PRELOAD_BACK_INCHES_PER_SECOND, PRELOAD_BACK_INCHES, CREEP_MAX_SECONDS),
                robot.fiArm.dropdownDown(),
                waitMs(DROPDOWN_SETTLE_SECONDS * 1000),
                robot.shootPreload(preloadShot),
                robot.intake.run(),
                parallel(robot.drive.follow(toGarden), sequential(waitMs(DROPDOWN_DROP_DELAY_SECONDS * 1000), robot.fiArm.retract())),
                robot.drive.creep(GARDEN_CREEP_INCHES_PER_SECOND, GARDEN_CREEP_MAX_INCHES, CREEP_MAX_SECONDS),
                robot.drive.creep(0, -GARDEN_SIDE_INCHES_PER_SECOND, GARDEN_SIDE_MAX_INCHES, CREEP_MAX_SECONDS),
                waitMs(GARDEN_DWELL_SECONDS * 1000),
                //GARDEN 4 from against the wall beside the FLOWER (away from the goal)
                robot.drive.follow(toWallFromGarden, LANE_TIMEOUT_SECONDS),
                robot.drive.creep(GARDEN_CREEP_INCHES_PER_SECOND, WALL_CREEP_MAX_INCHES, CREEP_MAX_SECONDS),
                robot.drive.fixAtWall(),
                robot.shootHere(SHOT_FEED_SECONDS),
                robot.drive.follow(wallToStage),
                robot.intake.run(),
                robot.fiArm.deploy(),
                waitMs(FIARM_SETTLE_SECONDS * 1000),
                robot.drive.creep(FLOWER_CREEP_INCHES_PER_SECOND, SIDE_FLOWER_CREEP_INCHES, CREEP_MAX_SECONDS),
                waitMs(FLOWER_DWELL_SECONDS * 1000),
                //back to the stage dropping the dropdown, FIArm stays down; take the 4
                parallel(robot.drive.creep(-BACK_OUT_INCHES_PER_SECOND, SIDE_FLOWER_CREEP_INCHES, CREEP_MAX_SECONDS), sequential(waitMs(DROPDOWN_DROP_BACK_DELAY_SECONDS * 1000), robot.fiArm.dropdownDown())),
                waitMs(INTAKE_FROM_FIARM_SECONDS * 1000),
                //FIArm up at the stage (lifting while driving swept it within 0.3 in of the FLOWER, CAD), then the front right against the wall and shoot
                robot.fiArm.retract(),
                waitMs(FIARM_SETTLE_SECONDS * 1000),
                robot.drive.follow(toWallShot),
                robot.drive.creep(GARDEN_CREEP_INCHES_PER_SECOND, WALL_CREEP_MAX_INCHES, CREEP_MAX_SECONDS),
                robot.drive.fixAtWall(),
                robot.shootHereLeaving(FLOWER_SHOOT_SECONDS, PARK_RESERVE_SECONDS),
                //the first CELL is up again now: the alliance FLOWER's 4 start tip 3 in TELEOP, if there's time to fetch them and still PARK
                conditional(() -> robot.secondsLeft() >= ALLIANCE_FLOWER_NEEDS_SECONDS,
                        sequential(
                                robot.drive.follow(toAllianceFlower),
                                robot.fiArm.deploy(),
                                waitMs(FIARM_SETTLE_SECONDS * 1000),
                                robot.drive.creep(FLOWER_CREEP_INCHES_PER_SECOND, ALLIANCE_FLOWER_CREEP_INCHES, CREEP_MAX_SECONDS),
                                waitMs(FLOWER_DWELL_SECONDS * 1000),
                                robot.drive.creep(-BACK_OUT_INCHES_PER_SECOND, FLOWER_BACK_INCHES, CREEP_MAX_SECONDS),
                                robot.fiArm.retract(),
                                robot.drive.follow(toLoadingZoneLow)
                        ),
                        robot.drive.follow(toLoadingZone)
                ),
                robot.intake.stop()
        );
    }

    @Override
    public void disabledPeriodic() {
        robot.showInit("Blue 2 Tips (preload, GARDEN + FLOWER) + Park: dropdown + FIArm up, front on the far wall, middle of the tile next to the GARDEN's", true);
    }

    @Override
    public void start() {

        robot.handOffAs("Blue 2 Tips (preload, GARDEN + FLOWER) + Park");
        robot.start(Alliance.BLUE);
        Scheduler.schedule(routine);
    }

    @Override
    public void periodic() {
        robot.show();
    }

    @Override
    public void end() {
        robot.stopAll();
    }
}
