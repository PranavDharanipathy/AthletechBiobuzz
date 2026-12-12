package org.athletech.sim.scenarios;

import org.athletech.sim.field.AutoField;
import org.athletech.sim.field.StoredPathField;
import org.firstinspires.ftc.teamcode.Autonomous.PathLab.PathLabConstants;
import org.firstinspires.ftc.teamcode.Autonomous.PathLab.StoredPath;
import org.firstinspires.ftc.teamcode.Autonomous.PathLab.Stored.Red2TipFlowersPath;
import org.firstinspires.ftc.teamcode.Autonomous.PathLab.Stored.RedParkPath;
import org.firstinspires.ftc.teamcode.Autonomous.PathLab.Stored.StoredPaths;
import org.firstinspires.ftc.teamcode.Constants.Autos.RedParkConstants;
import org.firstinspires.ftc.teamcode.Constants.Autos.RedTwoTipGardenConstants;
import org.junit.Test;

import java.io.File;
import java.util.ArrayList;
import java.util.List;

import static org.junit.Assert.assertArrayEquals;
import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertNotNull;
import static org.junit.Assert.assertTrue;

//every path Huxstr Path Lab stored (TeamCode Autonomous/PathLab/Stored, docs/AUTOS.md "Path Lab"): it loads, stays on the field, clears
//the HIVE and every FLOWER it isn't sent to, fits its auto time, and gives the planner's own numbers from AutoField's model. The 2 ported
//autos keep their autos' poses. Sim only, not a robot run
public class StoredPathTest {

    static final double E = 1e-9;

    @Test
    public void everyStoredPathLoadsAndPasses() {

        assertTrue("no stored paths", StoredPaths.ALL.length > 0);
        for (StoredPath p : StoredPaths.ALL) {
            assertEquals(p.id + " start", 3, p.start.length);
            for (StoredPath.Step s : p.steps) {
                if (s.isLeg()) {
                    assertEquals(p.id + " leg end", 3, s.to.length);
                    assertEquals(p.id + " controls come in pairs", 0, s.controls.length % 2);
                    for (double v : s.to) assertTrue(p.id + " leg end is a number", Double.isFinite(v));
                    assertTrue(p.id + " leg end on the field", s.to[0] >= 0 && s.to[0] <= 144 && s.to[1] >= 0 && s.to[1] <= 144);
                    assertTrue(p.id + " heading mode " + s.heading, StoredPath.LINEAR.equals(s.heading) || StoredPath.CONSTANT.equals(s.heading) || StoredPath.TANGENT.equals(s.heading) || StoredPath.REVERSE.equals(s.heading));
                    assertTrue(p.id + " speed", s.speed > 0);
                }
            }
            List<String> faults = new ArrayList<>();
            StoredPathField.measure(p, faults);
            assertTrue(p.id + ": " + faults, faults.isEmpty());
        }
    }

    @Test
    public void thePlannersNumbersMatchTheSim() {

        for (StoredPath p : StoredPaths.ALL) {
            assertArrayEquals(p.id + " planner's robot model = AutoField", new double[] {AutoField.FRONT, AutoField.REAR, AutoField.SIDE, AutoField.ROLLER, AutoField.ROLLER_HALF, AutoField.TOP_SPEED, AutoField.ACCEL, AutoField.DECEL}, p.model, E);
            double[] sim = StoredPathField.measure(p, new ArrayList<String>());
            String[] what = {"seconds", "closest HIVE", "closest FLOWER", "closest wall"};
            for (int i = 0; i < 4; i++) {
                if (Double.isInfinite(p.planned[i])) assertTrue(p.id + " " + what[i], Double.isInfinite(sim[i]));
                else assertEquals(p.id + " " + what[i], p.planned[i], sim[i], 0.002);
            }
        }
    }

    //every stored path's source file sits in docs/autos/paths, where the page and the CLI open it again
    @Test
    public void everyStoredPathHasItsSourceFile() {

        File dir = new File(new File(System.getProperty("user.dir")).getParentFile(), "docs/autos/paths");
        for (StoredPath p : StoredPaths.ALL) assertTrue(p.id + ".json in " + dir, new File(dir, p.id + ".json").isFile());
    }

    @Test
    public void redParkIsTheRedParkAuto() {

        StoredPath p = RedParkPath.PATH;
        assertArrayEquals(RedParkConstants.START, p.start, E);
        assertEquals(1, p.steps.length);
        assertArrayEquals(RedParkConstants.PARK, p.steps[0].to, E);
        assertEquals(0, p.steps[0].controls.length);
        assertEquals(StoredPath.LINEAR, p.steps[0].heading);
        assertEquals(RedParkConstants.AUTO_LIMIT_SECONDS, p.limit, E);
        assertEquals("red_park is what the runner starts on", "red_park", PathLabConstants.PATH);
    }

    @Test
    public void redTwoTipIsTheRedTwoTipAuto() {

        StoredPath p = Red2TipFlowersPath.PATH;
        assertNotNull(p);
        assertArrayEquals(RedTwoTipGardenConstants.START, p.start, E);
        double slow = RedTwoTipGardenConstants.FLOWER_SPEED_INCHES_PER_SECOND, settle = RedTwoTipGardenConstants.FIARM_SETTLE_SECONDS;
        //the auto's own order (RedTwoTipGarden.java): its legs, waits and actions, each with its constant
        Object[][] want = {
                {"rampUp"}, {"shoot"}, {"intake"},
                {RedTwoTipGardenConstants.ALLIANCE_FLOWER_CONTROLS, RedTwoTipGardenConstants.ALLIANCE_FLOWER_STAGE, AutoField.TOP_SPEED, null},
                {"deploy"}, {settle},
                {new double[0], RedTwoTipGardenConstants.ALLIANCE_FLOWER_TOUCH, slow, "red"},
                {RedTwoTipGardenConstants.FLOWER_DWELL_SECONDS},
                {new double[0], RedTwoTipGardenConstants.ALLIANCE_FLOWER_STAGE, slow, null},
                {"retract"},
                {RedTwoTipGardenConstants.SIDE_FLOWER_CONTROLS, RedTwoTipGardenConstants.SIDE_FLOWER_STAGE, AutoField.TOP_SPEED, null},
                {"deploy"}, {settle},
                {new double[0], RedTwoTipGardenConstants.SIDE_FLOWER_SHOT, slow, null},
                {"shoot"}, {"intake"},
                {new double[0], RedTwoTipGardenConstants.SIDE_FLOWER_TOUCH, slow, "scoring"},
                {"shootHere"},
                {new double[0], RedTwoTipGardenConstants.SIDE_FLOWER_STAGE, slow, null},
                {"retract"},
                {RedTwoTipGardenConstants.PARK_CONTROLS, RedTwoTipGardenConstants.PARK, AutoField.TOP_SPEED, null},
                {"intakeStop"}
        };
        assertEquals(want.length, p.steps.length);
        for (int i = 0; i < want.length; i++) {
            StoredPath.Step s = p.steps[i];
            if (want[i].length == 4) {
                assertArrayEquals("step " + i + " controls", (double[]) want[i][0], s.controls, E);
                assertArrayEquals("step " + i + " pose", (double[]) want[i][1], s.to, E);
                assertEquals("step " + i + " speed", (Double) want[i][2], s.speed, E);
                assertEquals("step " + i + " touch", want[i][3], s.touch);
                assertEquals("step " + i + " heading", StoredPath.LINEAR, s.heading);
            }
            else if (want[i][0] instanceof Double) assertEquals("step " + i + " wait", (Double) want[i][0], s.seconds, E);
            else assertEquals("step " + i + " action", want[i][0], s.action);
        }
        assertEquals(RedTwoTipGardenConstants.FLOWER_SHOOT_SECONDS, p.steps[17].seconds, E);
        //the runner's touch and shot numbers are the 2 Tip auto's own
        assertEquals(RedTwoTipGardenConstants.FLOWER_STILL_INCHES_PER_SECOND, PathLabConstants.FLOWER_STILL_INCHES_PER_SECOND, E);
        assertEquals(RedTwoTipGardenConstants.FLOWER_STALL_SECONDS, PathLabConstants.FLOWER_STALL_SECONDS, E);
        assertEquals(RedTwoTipGardenConstants.FLOWER_TOUCH_SECONDS, PathLabConstants.FLOWER_TOUCH_SECONDS, E);
        assertEquals(RedTwoTipGardenConstants.SHOT_FEED_SECONDS, PathLabConstants.SHOT_FEED_SECONDS, E);
        assertEquals(RedTwoTipGardenConstants.SHOT_SETTLE_SECONDS, PathLabConstants.SHOT_SETTLE_SECONDS, E);
        assertEquals(RedTwoTipGardenConstants.SHOT_TIMEOUT_SECONDS, PathLabConstants.SHOT_TIMEOUT_SECONDS, E);
        assertEquals(RedTwoTipGardenConstants.FLYWHEEL_ERROR_TICKS_PER_SECOND, PathLabConstants.FLYWHEEL_ERROR_TICKS_PER_SECOND, E);
        assertEquals(RedTwoTipGardenConstants.AUTO_LIMIT_SECONDS, p.limit, E);
    }

    //the checks bite: the same machinery fails a path through the HIVE and one into a FLOWER
    @Test
    public void aPathThroughTheHiveFails() {

        StoredPath bad = new StoredPath("bad", "Bad", "red", new double[] {30, 72, 0}, 29.5,
                new StoredPath.Step[] {StoredPath.leg("", new double[0], new double[] {110, 72, 0}, StoredPath.LINEAR, AutoField.TOP_SPEED, null)},
                new double[4], new double[8]);
        List<String> faults = new ArrayList<>();
        StoredPathField.measure(bad, faults);
        assertTrue(faults.toString(), faults.toString().contains("drives into the HIVE"));
        StoredPath flower = new StoredPath("bad2", "Bad", "red", new double[] {30, 47, 180}, 29.5,
                new StoredPath.Step[] {StoredPath.leg("", new double[0], new double[] {12, 47, 180}, StoredPath.LINEAR, 6, null)},
                new double[4], new double[8]);
        faults.clear();
        StoredPathField.measure(flower, faults);
        assertTrue(faults.toString(), faults.toString().contains("hits a FLOWER"));
    }
}
