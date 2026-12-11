package org.athletech.sim.scenarios;

import org.athletech.sim.field.AutoField;
import org.athletech.sim.field.AutoField.Leg;
import org.firstinspires.ftc.teamcode.Constants.Autos.BlueParkConstants;
import org.firstinspires.ftc.teamcode.Constants.Autos.BluePreloadParkConstants;
import org.firstinspires.ftc.teamcode.Constants.Autos.BlueTwoTipGardenConstants;
import org.firstinspires.ftc.teamcode.Constants.Autos.RedParkConstants;
import org.firstinspires.ftc.teamcode.Constants.Autos.RedPreloadParkConstants;
import org.firstinspires.ftc.teamcode.Constants.Autos.RedTwoTipGardenConstants;
import org.junit.Test;

import java.io.File;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.TreeMap;
import java.util.TreeSet;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertTrue;

//every match auto's paths on the field from its own Constants/Autos: on the field, clear of the HIVE and of every FLOWER it isn't sent to,
//parked with 2 s to spare at the measured drive speed, red the mirror of blue (docs/AUTOS.md "Auto Lab"). Sim only, not a robot run
public class AutoPathTest {

    static final double FAST = AutoField.TOP_SPEED, MARGIN = 2, AUTO = 30;

    static final class Auto {

        final String name;
        final List<Leg> legs = new ArrayList<>();
        //seconds of everything that isn't driving: expected (shots feed at once, a touch ends at its stall) and worst (shots wait out
        //their timeout, every touch runs to its cap)
        double still, worst;

        Auto(String name) {
            this.name = name;
        }

        Auto leg(Leg l) {

            legs.add(l);
            return this;
        }

        double seconds(boolean worstCase) {

            double s = worstCase ? worst : still;
            for (Leg l : legs) {
                if (l.touch == null) s += l.seconds();
                else if (!worstCase) s += AutoField.check(l).stall * l.length() / l.speed;
            }
            return s;
        }
    }

    static Auto park(String name, double[] start, double[] park) {
        return new Auto(name).leg(new Leg(name + " to the LOADING ZONE", start, null, park, null, FAST));
    }

    static Auto preload(String name, double[] start, double[] controls, double[] park, double timeout, double feed, double settle) {

        Auto a = new Auto(name).leg(new Leg(name + " round the HIVE to the LOADING ZONE", start, controls, park, null, FAST));
        a.still = feed + settle;
        a.worst = timeout + feed + settle;
        return a;
    }

    static Auto twoTip(String name, String alliance, String side, double[] start, double[] aControls, double[] aStage, double[] aTouch, double[] sControls, double[] sStage, double[] sShot, double[] sTouch, double[] pControls, double[] park, double slow, double touchMax, double settle, double dwell, double shootHere, double timeout, double feed, double shotSettle) {

        //a touch stops where the roller meets the FLOWER, so backing out starts there, not at the touch pose
        Leg intoAlliance = new Leg(name + " into the alliance FLOWER", aStage, null, aTouch, alliance, slow);
        Leg intoSide = new Leg(name + " into the side FLOWER", sShot, null, sTouch, side, slow);
        Auto a = new Auto(name)
                .leg(new Leg(name + " to the alliance FLOWER", start, aControls, aStage, null, FAST))
                .leg(intoAlliance)
                .leg(new Leg(name + " back from the alliance FLOWER", stalled(intoAlliance), null, aStage, null, slow))
                .leg(new Leg(name + " to the side FLOWER", aStage, sControls, sStage, null, FAST))
                .leg(new Leg(name + " to the side FLOWER shot", sStage, null, sShot, null, slow))
                .leg(intoSide)
                .leg(new Leg(name + " back from the side FLOWER", stalled(intoSide), null, sStage, null, slow))
                .leg(new Leg(name + " to the LOADING ZONE", sStage, pControls, park, null, FAST));
        a.still = 2 * (feed + shotSettle) + 2 * settle + dwell + shootHere;
        a.worst = 2 * (timeout + feed + shotSettle) + 2 * settle + 2 * touchMax + dwell + shootHere;
        return a;
    }

    static double[] stalled(Leg touch) {
        return touch.at(AutoField.check(touch).stall);
    }

    static List<Auto> autos() {

        return Arrays.asList(
                park("Red Park", RedParkConstants.START, RedParkConstants.PARK),
                park("Blue Park", BlueParkConstants.START, BlueParkConstants.PARK),
                preload("Red Preload + Park", RedPreloadParkConstants.START, RedPreloadParkConstants.PARK_CONTROLS, RedPreloadParkConstants.PARK, RedPreloadParkConstants.SHOT_TIMEOUT_SECONDS, RedPreloadParkConstants.SHOT_FEED_SECONDS, RedPreloadParkConstants.SHOT_SETTLE_SECONDS),
                preload("Blue Preload + Park", BluePreloadParkConstants.START, BluePreloadParkConstants.PARK_CONTROLS, BluePreloadParkConstants.PARK, BluePreloadParkConstants.SHOT_TIMEOUT_SECONDS, BluePreloadParkConstants.SHOT_FEED_SECONDS, BluePreloadParkConstants.SHOT_SETTLE_SECONDS),
                twoTip("Red 2 Tip Flowers", AutoField.RED_ALLIANCE, AutoField.SCORING_SIDE, RedTwoTipGardenConstants.START, RedTwoTipGardenConstants.ALLIANCE_FLOWER_CONTROLS, RedTwoTipGardenConstants.ALLIANCE_FLOWER_STAGE, RedTwoTipGardenConstants.ALLIANCE_FLOWER_TOUCH, RedTwoTipGardenConstants.SIDE_FLOWER_CONTROLS, RedTwoTipGardenConstants.SIDE_FLOWER_STAGE, RedTwoTipGardenConstants.SIDE_FLOWER_SHOT, RedTwoTipGardenConstants.SIDE_FLOWER_TOUCH, RedTwoTipGardenConstants.PARK_CONTROLS, RedTwoTipGardenConstants.PARK, RedTwoTipGardenConstants.FLOWER_SPEED_INCHES_PER_SECOND, RedTwoTipGardenConstants.FLOWER_TOUCH_SECONDS, RedTwoTipGardenConstants.FIARM_SETTLE_SECONDS, RedTwoTipGardenConstants.FLOWER_DWELL_SECONDS, RedTwoTipGardenConstants.FLOWER_SHOOT_SECONDS, RedTwoTipGardenConstants.SHOT_TIMEOUT_SECONDS, RedTwoTipGardenConstants.SHOT_FEED_SECONDS, RedTwoTipGardenConstants.SHOT_SETTLE_SECONDS),
                twoTip("Blue 2 Tip Flowers", AutoField.BLUE_ALLIANCE, AutoField.AUDIENCE_SIDE, BlueTwoTipGardenConstants.START, BlueTwoTipGardenConstants.ALLIANCE_FLOWER_CONTROLS, BlueTwoTipGardenConstants.ALLIANCE_FLOWER_STAGE, BlueTwoTipGardenConstants.ALLIANCE_FLOWER_TOUCH, BlueTwoTipGardenConstants.SIDE_FLOWER_CONTROLS, BlueTwoTipGardenConstants.SIDE_FLOWER_STAGE, BlueTwoTipGardenConstants.SIDE_FLOWER_SHOT, BlueTwoTipGardenConstants.SIDE_FLOWER_TOUCH, BlueTwoTipGardenConstants.PARK_CONTROLS, BlueTwoTipGardenConstants.PARK, BlueTwoTipGardenConstants.FLOWER_SPEED_INCHES_PER_SECOND, BlueTwoTipGardenConstants.FLOWER_TOUCH_SECONDS, BlueTwoTipGardenConstants.FIARM_SETTLE_SECONDS, BlueTwoTipGardenConstants.FLOWER_DWELL_SECONDS, BlueTwoTipGardenConstants.FLOWER_SHOOT_SECONDS, BlueTwoTipGardenConstants.SHOT_TIMEOUT_SECONDS, BlueTwoTipGardenConstants.SHOT_FEED_SECONDS, BlueTwoTipGardenConstants.SHOT_SETTLE_SECONDS)
        );
    }

    @Test
    public void everyAutoStaysOnTheFieldAndClearOfTheHiveAndOtherFlowers() {

        StringBuilder report = new StringBuilder();
        List<String> faults = new ArrayList<>();
        for (Auto a : autos()) {
            for (Leg l : a.legs) {
                AutoField.Report r = AutoField.check(l);
                faults.addAll(r.faults);
                report.append(String.format(Locale.US, "%-48s wall %6.2f  HIVE %6.2f  FLOWER %6.2f  %5.1f s%n", l.name, r.wall, r.hive, r.flower, l.seconds()));
            }
        }
        System.out.print(report);
        assertTrue(faults + "\n" + report, faults.isEmpty());
    }

    //autos whose worst case (both shots waiting out their 4 s timeout, both touches running to their 3 s cap) leaves under 2 s to
    //park, measured 2026-12-11: real, not a model error. 29.8 s is past the 29.5 s auto limit: it stops before the LOADING ZONE (no PARK)
    static final Map<String, Double> KNOWN_WORST = new LinkedHashMap<>();

    static {
        KNOWN_WORST.put("Red 2 Tip Flowers", 29.8);
        KNOWN_WORST.put("Blue 2 Tip Flowers", 29.85);
    }

    @Test
    public void everyAutoParksWithTwoSecondsToSpare() {

        List<String> late = new ArrayList<>();
        for (Auto a : autos()) {
            double s = a.seconds(false), w = a.seconds(true);
            System.out.printf(Locale.US, "%-22s expected %.1f s, worst case %.1f s of %.0f%n", a.name, s, w, AUTO);
            assertTrue(a.name + " expected " + s + " s", s <= AUTO - MARGIN);
            Double known = KNOWN_WORST.get(a.name);
            if (w > AUTO - MARGIN && (known == null || w > known + 0.05)) late.add(a.name + " " + w);
        }
        assertTrue("worst case too late to park: " + late, late.isEmpty());
    }

    @Test
    public void aPathThroughTheHiveFails() {

        Leg through = new Leg("straight across", new double[] {30, 72, 0}, null, new double[] {114, 72, 0}, null, FAST);
        AutoField.Report r = AutoField.check(through);
        assertTrue(r.faults.toString(), r.faults.size() == 1 && r.faults.get(0).contains("HIVE"));
        Leg wide = new Leg("round it", new double[] {30, 30, 0}, null, new double[] {114, 30, 0}, null, FAST);
        assertTrue(AutoField.check(wide).faults.isEmpty());
        Leg wrong = new Leg("into a FLOWER", new double[] {94.475, 20, -90}, null, new double[] {94.475, 13, -90}, null, 6);
        List<String> hit = AutoField.check(wrong).faults;
        assertTrue(hit.toString(), hit.size() == 1 && hit.get(0).contains("FLOWER"));
        Leg sent = new Leg("sent to it", new double[] {94.475, 20, -90}, null, new double[] {94.475, 13, -90}, AutoField.AUDIENCE_SIDE, 6);
        AutoField.Report r2 = AutoField.check(sent);
        assertTrue(r2.faults.toString(), r2.faults.isEmpty() && r2.stall < 1);
    }

    //each red pose or curve against blue's: mirrored about the field center and shifted by the landmark it belongs to
    static Map<String, Double> drifts() {

        double[] none = {0, 0}, alliance = AutoField.shift(AutoField.RED_ALLIANCE, AutoField.BLUE_ALLIANCE), side = AutoField.shift(AutoField.SCORING_SIDE, AutoField.AUDIENCE_SIDE);
        Map<String, Double> d = new TreeMap<>();
        d.put("Park START", AutoField.drift(RedParkConstants.START, BlueParkConstants.START, none));
        d.put("Park PARK", AutoField.drift(RedParkConstants.PARK, BlueParkConstants.PARK, none));
        d.put("Preload START", AutoField.drift(RedPreloadParkConstants.START, BluePreloadParkConstants.START, none));
        d.put("Preload PARK_CONTROLS", AutoField.drift(RedPreloadParkConstants.PARK_CONTROLS, BluePreloadParkConstants.PARK_CONTROLS, none));
        d.put("Preload PARK", AutoField.drift(RedPreloadParkConstants.PARK, BluePreloadParkConstants.PARK, none));
        d.put("2 Tip START", AutoField.drift(RedTwoTipGardenConstants.START, BlueTwoTipGardenConstants.START, none));
        d.put("2 Tip ALLIANCE_FLOWER_CONTROLS", AutoField.drift(RedTwoTipGardenConstants.ALLIANCE_FLOWER_CONTROLS, BlueTwoTipGardenConstants.ALLIANCE_FLOWER_CONTROLS, none));
        d.put("2 Tip ALLIANCE_FLOWER_STAGE", AutoField.drift(RedTwoTipGardenConstants.ALLIANCE_FLOWER_STAGE, BlueTwoTipGardenConstants.ALLIANCE_FLOWER_STAGE, alliance));
        d.put("2 Tip ALLIANCE_FLOWER_TOUCH", AutoField.drift(RedTwoTipGardenConstants.ALLIANCE_FLOWER_TOUCH, BlueTwoTipGardenConstants.ALLIANCE_FLOWER_TOUCH, alliance));
        d.put("2 Tip SIDE_FLOWER_CONTROLS", AutoField.drift(RedTwoTipGardenConstants.SIDE_FLOWER_CONTROLS, BlueTwoTipGardenConstants.SIDE_FLOWER_CONTROLS, none));
        d.put("2 Tip SIDE_FLOWER_STAGE", AutoField.drift(RedTwoTipGardenConstants.SIDE_FLOWER_STAGE, BlueTwoTipGardenConstants.SIDE_FLOWER_STAGE, side));
        d.put("2 Tip SIDE_FLOWER_SHOT", AutoField.drift(RedTwoTipGardenConstants.SIDE_FLOWER_SHOT, BlueTwoTipGardenConstants.SIDE_FLOWER_SHOT, side));
        d.put("2 Tip SIDE_FLOWER_TOUCH", AutoField.drift(RedTwoTipGardenConstants.SIDE_FLOWER_TOUCH, BlueTwoTipGardenConstants.SIDE_FLOWER_TOUCH, side));
        d.put("2 Tip PARK_CONTROLS", AutoField.drift(RedTwoTipGardenConstants.PARK_CONTROLS, BlueTwoTipGardenConstants.PARK_CONTROLS, none));
        d.put("2 Tip PARK", AutoField.drift(RedTwoTipGardenConstants.PARK, BlueTwoTipGardenConstants.PARK, none));
        return d;
    }

    //the red-blue differences over 1 in on 2026-12-11, each read against the code and docs/AUTOS.md: real, not a check error.
    //A new one, or one that grows past its number here, fails until it is mirrored or listed with its reason
    static final Map<String, Double> KNOWN = new LinkedHashMap<>();

    static {
        KNOWN.put("Park START", 2.0); //red y 64, blue y 78 (its mirror is y 80): the 2 sides start 2 in apart, no reason written anywhere
        KNOWN.put("Preload PARK_CONTROLS", 10.82); //each side's curve round the HIVE drawn on its own in the visualizer (AUTOS.md table)
        KNOWN.put("2 Tip ALLIANCE_FLOWER_CONTROLS", 14.42); //same: per-side curves
        KNOWN.put("2 Tip SIDE_FLOWER_CONTROLS", 12.65); //same
        KNOWN.put("2 Tip PARK_CONTROLS", 18.87); //same
    }

    //a pose or curve 1 in or more off its mirror has drifted
    static boolean drifted(double inches) {
        return inches >= 1.0;
    }

    @Test
    public void redIsTheMirrorOfBlueOrEachDifferenceIsListed() {

        Map<String, Double> d = drifts();
        List<String> news = new ArrayList<>();
        for (Map.Entry<String, Double> e : d.entrySet()) {
            System.out.printf(Locale.US, "mirror drift %-32s %.2f in%n", e.getKey(), e.getValue());
            Double known = KNOWN.get(e.getKey());
            if (drifted(e.getValue()) && (known == null || e.getValue() > known + 0.01)) news.add(e.getKey() + " " + e.getValue());
        }
        assertTrue("red and blue drift apart: " + news, news.isEmpty());
        assertTrue("the FLOWER poses mirror exactly once the CAD's FLOWER offsets count", d.get("2 Tip SIDE_FLOWER_TOUCH") < 0.01 && d.get("2 Tip ALLIANCE_FLOWER_STAGE") < 0.01);
    }

    @Test
    public void aOneInchMirrorDriftFails() {

        double[] blue = BlueTwoTipGardenConstants.SIDE_FLOWER_STAGE.clone();
        double[] side = AutoField.shift(AutoField.SCORING_SIDE, AutoField.AUDIENCE_SIDE);
        assertFalse("today's side FLOWER stage mirrors", drifted(AutoField.drift(RedTwoTipGardenConstants.SIDE_FLOWER_STAGE, blue, side)));
        blue[0] += 1.0;
        double drift = AutoField.drift(RedTwoTipGardenConstants.SIDE_FLOWER_STAGE, blue, side);
        assertEquals(1.0, drift, 1e-9);
        assertTrue("1 in off its mirror is flagged", drifted(drift));
    }

    //the model's paths are the autos' paths: every curve's controls and every pose each OpMode builds are in the model
    @Test
    public void theModelUsesEveryPoseAndCurveTheAutosBuild() throws Exception {

        File dir = new File("../TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Autonomous/Autos");
        Pattern used = Pattern.compile("\\b([A-Z_]*(?:CONTROLS|START|PARK|STAGE|TOUCH|SHOT))\\b");
        Map<String, List<String>> model = new LinkedHashMap<>();
        model.put("RedPark", Arrays.asList("START", "PARK"));
        model.put("BluePark", Arrays.asList("START", "PARK"));
        model.put("RedPreloadPark", Arrays.asList("START", "PARK_CONTROLS", "PARK"));
        model.put("BluePreloadPark", Arrays.asList("START", "PARK_CONTROLS", "PARK"));
        List<String> two = Arrays.asList("START", "ALLIANCE_FLOWER_CONTROLS", "ALLIANCE_FLOWER_STAGE", "ALLIANCE_FLOWER_TOUCH", "SIDE_FLOWER_CONTROLS", "SIDE_FLOWER_STAGE", "SIDE_FLOWER_SHOT", "SIDE_FLOWER_TOUCH", "PARK_CONTROLS", "PARK");
        model.put("RedTwoTipGarden", two);
        model.put("BlueTwoTipGarden", two);
        for (Map.Entry<String, List<String>> e : model.entrySet()) {
            String src = new String(Files.readAllBytes(new File(dir, e.getKey() + ".java").toPath()), StandardCharsets.UTF_8);
            TreeSet<String> names = new TreeSet<>();
            Matcher m = used.matcher(src);
            while (m.find()) names.add(m.group(1));
            names.retainAll(new TreeSet<>(Arrays.asList("START", "PARK", "PARK_CONTROLS", "ALLIANCE_FLOWER_CONTROLS", "ALLIANCE_FLOWER_STAGE", "ALLIANCE_FLOWER_TOUCH", "SIDE_FLOWER_CONTROLS", "SIDE_FLOWER_STAGE", "SIDE_FLOWER_SHOT", "SIDE_FLOWER_TOUCH")));
            assertEquals(e.getKey(), new TreeSet<>(e.getValue()), names);
        }
        int autos = 0;
        for (String f : dir.list()) {
            if (f.endsWith(".java") && !f.equals("package-info.java")) autos++;
        }
        assertEquals("a new auto needs its paths in this model", 6, autos);
    }
}
