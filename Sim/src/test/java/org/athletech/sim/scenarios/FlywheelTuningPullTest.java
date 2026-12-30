package org.athletech.sim.scenarios;

import org.athletech.sim.tuning.TuningAnalyzer;
import org.firstinspires.ftc.teamcode.Constants.TunedConstants;
import org.junit.After;
import org.junit.Before;
import org.junit.Test;

import java.io.File;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertTrue;

//two-motor flywheel tuner results land in TunedConstants.FLYWHEEL_* and ShooterConstants' shot table, nothing else does
public class FlywheelTuningPullTest {

    private static final String TABLE = "public class ShooterConstants {\r\n\r\n    public static List<Double> FLYWHEEL_DISTANCES = new ArrayList<>(Arrays.asList(33.0, 36.0));\r\n    public static List<Double> FLYWHEEL_VELOCITIES = new ArrayList<>(Arrays.asList(1490.0, 1467.0));\r\n    public static boolean SOTM_ENABLED = false;\r\n}\r\n";
    private static final String GOOD = "shooter=two_motor_1_2\nkind=wheel\nvalid=true\naccel_per_volt=112.5\nkv=0.0021\nks=0.55\nfriction_f0=0.35\nfriction_f1=1.25\nfriction_f2=0.6\nsoftness=1.2\nkp_far=0.14\nkp_close=0.093\nkd=0.00036\n";

    private File dir, runs, out, shooter;
    private String applied, appliedWheel;

    @Before
    public void setUp() throws Exception {

        applied = TunedConstants.FLYWHEEL_SHOT_TUNE;
        appliedWheel = TunedConstants.FLYWHEEL_AUTOTUNE;
        TunedConstants.FLYWHEEL_SHOT_TUNE = "";
        TunedConstants.FLYWHEEL_AUTOTUNE = "";
        dir = Files.createTempDirectory("flypull").toFile();
        runs = new File(dir, "FlywheelAgent");
        out = new File(dir, "TunedConstants.java");
        shooter = new File(dir, "ShooterConstants.java");
        write(shooter, TABLE);
    }

    @After
    public void tearDown() {

        TunedConstants.FLYWHEEL_SHOT_TUNE = applied;
        TunedConstants.FLYWHEEL_AUTOTUNE = appliedWheel;
    }

    //gains changed after the run stay, an older run never comes back, a newer one goes in
    @Test
    public void appliedWheelRunIsNotWrittenAgain() throws Exception {

        double kp = TunedConstants.FLYWHEEL_KP_CLOSE;
        try {
            TunedConstants.FLYWHEEL_AUTOTUNE = "99990101-110000";
            TunedConstants.FLYWHEEL_KP_CLOSE = 0.077;
            run("99990101-100000", GOOD);
            run("99990101-110000", GOOD);
            String s = analyze();
            assertTrue(s, s.contains("FLYWHEEL_KP_CLOSE = 0.077;"));
            assertTrue(s, s.contains("FLYWHEEL_AUTOTUNE = \"99990101-110000\";"));
            run("99990101-120000", GOOD);
            s = analyze();
            assertTrue(s, s.contains("FLYWHEEL_KP_CLOSE = 0.093;"));
            assertTrue(s, s.contains("FLYWHEEL_AUTOTUNE = \"99990101-120000\";"));
        }
        finally {
            TunedConstants.FLYWHEEL_KP_CLOSE = kp;
        }
    }

    @Test
    public void newestGoodWheelRunWins() throws Exception {

        run("99990101-100000", GOOD);
        run("99990101-110000", GOOD.replace("112.5", "900"));
        run("99990101-120000", GOOD.replace("valid=true", "valid=false").replace("112.5", "130"));
        run("99990101-130000", GOOD.replace("shooter=two_motor_1_2\n", "").replace("112.5", "140"));
        run("99990101-140000", GOOD.replace("kd=0.00036\n", "").replace("112.5", "150"));
        String s = analyze();
        assertTrue(s, s.contains("FLYWHEEL_AUTOTUNE = \"99990101-100000\";"));
        assertTrue(s, s.contains("FLYWHEEL_ACCEL_PER_VOLT = 112.5;"));
        assertTrue(s, s.contains("FLYWHEEL_KV = 0.0021;"));
        assertTrue(s, s.contains("FLYWHEEL_KS = 0.55;"));
        assertTrue(s, s.contains("FLYWHEEL_FRICTION_F0 = 0.35;"));
        assertTrue(s, s.contains("FLYWHEEL_FRICTION_F1 = 1.25;"));
        assertTrue(s, s.contains("FLYWHEEL_FRICTION_F2 = 0.6;"));
        assertTrue(s, s.contains("FLYWHEEL_SOFTNESS = 1.2;"));
        assertTrue(s, s.contains("FLYWHEEL_KP_FAR = 0.14;"));
        assertTrue(s, s.contains("FLYWHEEL_KP_CLOSE = 0.093;"));
        assertTrue(s, s.contains("FLYWHEEL_KD = 0.00036;"));
        assertEquals(TABLE, read(shooter));
    }

    @Test
    public void shotRunRewritesOnlyTheTwoLists() throws Exception {

        run("99990101-100000", "shooter=two_motor_1_2\nkind=shots\nvalid=true\ndistances=33,45,66\nvelocities=1400.4,1500,1700\n");
        run("99990101-110000", "shooter=two_motor_1_2\nkind=shots\nvalid=true\ndistances=33,45\nvelocities=1400,2600\n");
        run("99990101-120000", "shooter=two_motor_1_2\nkind=shots\nvalid=true\ndistances=45,33\nvelocities=1400,1500\n");
        String s = analyze();
        assertTrue(s, s.contains("FLYWHEEL_SHOT_TUNE = \"99990101-100000\";"));
        assertEquals(TABLE.replace("33.0, 36.0", "33.0, 45.0, 66.0").replace("1490.0, 1467.0", "1400.4, 1500.0, 1700.0"), read(shooter));
    }

    @Test
    public void appliedShotRunIsNotWrittenAgain() throws Exception {

        TunedConstants.FLYWHEEL_SHOT_TUNE = "99990101-100000";
        run("99990101-100000", "shooter=two_motor_1_2\nkind=shots\nvalid=true\ndistances=33,45\nvelocities=1400,1500\n");
        String s = analyze();
        assertTrue(s, s.contains("FLYWHEEL_SHOT_TUNE = \"99990101-100000\";"));
        assertEquals(TABLE, read(shooter));
    }

    private void run(String name, String text) throws Exception {
        write(new File(runs, "agent/" + name + "/result.properties"), text);
    }

    private String analyze() throws Exception {

        String none = new File(dir, "none").getPath();
        TuningAnalyzer.main(new String[] {none, out.getPath(), new File(dir, "REPORT.md").getPath(), none, none, none, runs.getPath(), shooter.getPath()});
        return read(out);
    }

    private static String read(File f) throws Exception {
        return new String(Files.readAllBytes(f.toPath()), StandardCharsets.UTF_8);
    }

    private static void write(File f, String text) throws Exception {

        f.getParentFile().mkdirs();
        Files.write(f.toPath(), text.getBytes(StandardCharsets.UTF_8));
    }
}
