package org.athletech.sim.scenarios;

import org.athletech.sim.config.MeasuredPlant;
import org.athletech.sim.config.ProfileDb;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Constants.TunedConstants;
import org.junit.Test;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertTrue;

//the Sim's turret must be the robot's latest measured one (MISTAKES.md M6: it was the old robot in old ticks, twice as fast per
//volt, and hid two real turret bugs). When a Turret Autotuner run moves TunedConstants past these bands, update TurretPlants from it
public class SimPlantSyncTest {

    @Test
    public void simTurretIsTheRobotsMeasuredTurret() {

        assertEquals("TurretPlants.GAIN vs the robot's TURRET_GAIN (Turret Autotuner " + TunedConstants.TURRET_AUTOTUNE + ")", TunedConstants.TURRET_GAIN, TurretPlants.GAIN, 0.15 * TunedConstants.TURRET_GAIN);
        assertEquals("TurretPlants.KINETIC vs the robot's TURRET_KINETIC_FRICTION", TunedConstants.TURRET_KINETIC_FRICTION, TurretPlants.KINETIC, 0.2 * TunedConstants.TURRET_KINETIC_FRICTION);
        assertEquals("TurretPlants.BREAKAWAY vs the robot's TURRET_BREAKAWAY_FRICTION", TunedConstants.TURRET_BREAKAWAY_FRICTION, TurretPlants.BREAKAWAY, 0.2 * TunedConstants.TURRET_BREAKAWAY_FRICTION);
    }

    //the rest of the robot, same rule: the Sim's wheel, balls and gear are the ones the code was measured on
    @Test
    public void simFlywheelIsTheRobotsMeasuredFlywheel() {

        assertEquals("fly.accel vs FLYWHEEL_ACCEL_PER_VOLT", FlywheelConstants.FLYWHEEL_ACCEL_PER_VOLT, MeasuredPlant.get("fly.accel"), 0.15 * FlywheelConstants.FLYWHEEL_ACCEL_PER_VOLT);
        assertEquals("fly.kv vs FLYWHEEL_KV", TunedConstants.FLYWHEEL_KV, MeasuredPlant.get("fly.kv"), 0.15 * TunedConstants.FLYWHEEL_KV);
        assertEquals("fly.ks vs FLYWHEEL_KS", TunedConstants.FLYWHEEL_KS, MeasuredPlant.get("fly.ks"), 0.25);
        assertEquals("fly.f0 vs FLYWHEEL_FRICTION_F0", FlywheelConstants.FLYWHEEL_FRICTION_F0, MeasuredPlant.get("fly.f0"), 0.25);
        assertEquals("fly.f1 vs FLYWHEEL_FRICTION_F1", FlywheelConstants.FLYWHEEL_FRICTION_F1, MeasuredPlant.get("fly.f1"), 0.25);
        assertEquals("fly.f2 vs FLYWHEEL_FRICTION_F2", FlywheelConstants.FLYWHEEL_FRICTION_F2, MeasuredPlant.get("fly.f2"), 0.25);
        assertEquals("fly.ballDrop vs FLYWHEEL_BALL_DROP", FlywheelConstants.FLYWHEEL_BALL_DROP, MeasuredPlant.get("fly.ballDrop"), 10);
        assertEquals("cad.launcher.gear_ratio vs FLYWHEEL_MOTOR_TO_WHEEL", FlywheelConstants.FLYWHEEL_MOTOR_TO_WHEEL, MeasuredPlant.get("cad.launcher.gear_ratio"), 1e-9);
        assertEquals("fly.firstContact vs FLYWHEEL_FIRST_CONTACT_SECONDS", FlywheelConstants.FLYWHEEL_FIRST_CONTACT_SECONDS, MeasuredPlant.get("fly.firstContact"), 0.05);
        assertEquals("fly.interval vs FLYWHEEL_BALL_INTERVAL_SECONDS", FlywheelConstants.FLYWHEEL_BALL_INTERVAL_SECONDS, MeasuredPlant.get("fly.interval"), 0.03);
    }

    @Test
    public void simTurretCountsLikeTheRobots() {
        assertEquals("turret.ticksPerDegree vs TURRET_TICKS_PER_DEGREE", ShooterConstants.TURRET_TICKS_PER_DEGREE, MeasuredPlant.get("turret.ticksPerDegree"), 0.1);
    }

    //the profile the game sim reads must be the same robot
    @Test
    public void profileDbIsTheMeasuredRobot() throws Exception {

        java.nio.file.Path copy = java.nio.file.Files.createTempFile("profile", ".db");
        java.nio.file.Path shared = java.nio.file.Paths.get("data/robot_profile.db");
        if (!java.nio.file.Files.isRegularFile(shared)) shared = java.nio.file.Paths.get("Sim/data/robot_profile.db");
        java.nio.file.Files.copy(shared, copy, java.nio.file.StandardCopyOption.REPLACE_EXISTING);
        try (ProfileDb db = ProfileDb.open(copy)) {
            for (String prefix : new String[] {"db.", "cad."}) {
                for (String key : MeasuredPlant.profileKeys(prefix)) assertEquals(key + ": run profile import-plant", MeasuredPlant.get(prefix + key), db.value(key), 1e-6);
            }
        }
        java.nio.file.Files.deleteIfExists(copy);
    }

    //MISTAKES M18: the profile's frame was the old robot's after the code had the new one
    @Test
    public void simFrameIsTheOutlineTheRobotCodeUses() throws Exception {

        java.nio.file.Path file = java.nio.file.Paths.get("TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Constants/FieldConstants.java");
        if (!java.nio.file.Files.isRegularFile(file)) file = java.nio.file.Paths.get("..").resolve(file);
        String code = new String(java.nio.file.Files.readAllBytes(file), java.nio.charset.StandardCharsets.UTF_8);
        assertEquals("cad.robot.length_m vs ROBOT_CENTER_TO_FRONT + BACK", (inches(code, "FRONT") + inches(code, "BACK")) * 0.0254, MeasuredPlant.get("cad.robot.length_m"), 0.003);
        assertEquals("cad.robot.width_m vs 2 x ROBOT_CENTER_TO_SIDE", 2 * inches(code, "SIDE") * 0.0254, MeasuredPlant.get("cad.robot.width_m"), 0.003);
    }

    @Test
    public void simShooterCommandsWhatTheCodeCommands() {

        double max = java.util.Collections.max(org.firstinspires.ftc.teamcode.Constants.ShooterConstants.FLYWHEEL_VELOCITIES);
        assertEquals("cad.launcher.max_rpm vs FLYWHEEL_VELOCITIES", max * 60 / 28, MeasuredPlant.get("cad.launcher.max_rpm"), 1);
        assertEquals("cad.launcher.wait_for_ready vs FEED_GATE", org.firstinspires.ftc.teamcode.Constants.FlywheelConstants.FEED_GATE ? 1 : 0, MeasuredPlant.get("cad.launcher.wait_for_ready"), 0);
    }

    //a geared example motor on the real 12:1 drove 6 in/s: every drive and launcher build number has to be the robot's
    @Test
    public void simNeverMixesExamplePartsIntoTheRobot() {

        java.util.Set<String> have = new java.util.HashSet<>(MeasuredPlant.profileKeys("cad."));
        have.addAll(MeasuredPlant.profileKeys("db."));
        for (String part : new String[] {"drive", "launcher"}) {
            for (String k : new String[] {"gear_ratio", "motor_free_speed_rpm", "motor_stall_torque_nm", "motor_stall_current_a", "motor_free_current_a", "motor_nominal_v"}) assertTrue("the plant file has no " + part + "." + k, have.contains(part + "." + k));
        }
    }

    private static double inches(String code, String side) {

        java.util.regex.Matcher m = java.util.regex.Pattern.compile("ROBOT_CENTER_TO_" + side + "\\s*=\\s*([0-9.]+)").matcher(code);
        if (!m.find()) throw new AssertionError("FieldConstants has no ROBOT_CENTER_TO_" + side);
        return Double.parseDouble(m.group(1));
    }
}
