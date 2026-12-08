package org.firstinspires.ftc.teamcode.Field;

import com.pedropathing.math.Pose;

import org.firstinspires.ftc.teamcode.Constants.FieldConstants;
import org.firstinspires.ftc.teamcode.Systems.Alliance.Alliance;
import org.firstinspires.ftc.teamcode.Utility.MathUtil;

public enum Goal {

    RED, BLUE;

    private double scoringXOffset = 0, scoringYOffset = 0, audienceXOffset = 0, audienceYOffset = 0;

    public static Goal forAlliance(Alliance alliance) {
        return alliance.isRedAlliance() ? RED : BLUE;
    }

    public static boolean onScoringSide(Pose robotPose) {
        return robotPose.y() > FieldConstants.HIVE_CENTER_Y;
    }

    public Pose getScoringCellCoordinate() {
        return this == RED ? new Pose(FieldConstants.RED_GOAL_SCORING_X + scoringXOffset, FieldConstants.RED_GOAL_SCORING_Y + scoringYOffset) : new Pose(FieldConstants.BLUE_GOAL_SCORING_X + scoringXOffset, FieldConstants.BLUE_GOAL_SCORING_Y + scoringYOffset);
    }

    public Pose getAudienceCellCoordinate() {
        return this == RED ? new Pose(FieldConstants.RED_GOAL_AUDIENCE_X + audienceXOffset, FieldConstants.RED_GOAL_AUDIENCE_Y + audienceYOffset) : new Pose(FieldConstants.BLUE_GOAL_AUDIENCE_X + audienceXOffset, FieldConstants.BLUE_GOAL_AUDIENCE_Y + audienceYOffset);
    }

    public Pose getCellCoordinate(boolean scoringSide) {
        return scoringSide ? getScoringCellCoordinate() : getAudienceCellCoordinate();
    }

    public static boolean isSet(Pose coordinate) {
        return MathUtil.isFinite(coordinate.x()) && MathUtil.isFinite(coordinate.y());
    }

    public void nudgeFromDriver(boolean scoringSide, double up, double right) {

        double toward = this == RED ? 1 : -1;
        double dx = toward * up, dy = -toward * right;
        if (scoringSide) {
            scoringXOffset += dx;
            scoringYOffset += dy;
        }
        else {
            audienceXOffset += dx;
            audienceYOffset += dy;
        }
    }

    public void resetOffsets() {

        scoringXOffset = 0;
        scoringYOffset = 0;
        audienceXOffset = 0;
        audienceYOffset = 0;
    }
}
