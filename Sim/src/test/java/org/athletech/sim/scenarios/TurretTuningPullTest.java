package org.athletech.sim.scenarios;

import org.athletech.sim.tuning.TuningAnalyzer;
import org.junit.Test;

import java.io.File;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;

import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertTrue;

//a finished Turret Autotuner result.csv lands in TunedConstants.TURRET_*, a stopped one doesn't
public class TurretTuningPullTest {

    @Test
    public void resultGoesIntoTunedConstants() throws Exception {

        File dir = Files.createTempDirectory("turretpull").toFile();
        File runs = new File(dir, "turret");
        write(new File(runs, "20280511-100000/result.csv"), "key,value\nstatus,done\nticks_per_degree,68.27\ngain,10500\nkinetic_friction,2.1\nbreakaway_friction,2.4\nkp_far,4.2\nkp_close,7.1\nki_far,15\nki_close,18\nkd_far,0.3\nkd_close,0.5\nk_hold_volts,0.4\nfriction_deadband_degrees,0.8\nmax_i,1500\nstribeck_degrees_per_second,0.2\nscore_before,1.1\nscore_after,0.8\n");
        write(new File(runs, "20280511-110000/result.csv"), "key,value\nstatus,stopped\ngain,1\n");
        File out = new File(dir, "TunedConstants.java");
        TuningAnalyzer.main(new String[] {new File(dir, "none").getPath(), out.getPath(), new File(dir, "REPORT.md").getPath(), runs.getPath(), new File(dir, "none").getPath(), new File(dir, "none.csv").getPath()});
        String s = new String(Files.readAllBytes(out.toPath()), StandardCharsets.UTF_8);
        assertTrue(s, s.contains("TURRET_GAIN = 10500;"));
        assertTrue(s, s.contains("TURRET_KP_CLOSE = 7.1;"));
        assertTrue(s, s.contains("TURRET_STRIBECK_DEGREES_PER_SECOND = 0.2;"));
        assertTrue(s, s.contains("TURRET_AUTOTUNE = \"20280511-100000\";"));
        assertFalse(s, s.contains("TURRET_GAIN = 1;"));
        assertFalse(s, s.contains("TURRET_GAIN = 2;"));
    }

    //a run made with TURRET_KP_SCALE 0.6 tuned kp as 0.6 x TunedConstants: stored unscaled, so TurretConstants' 0.6 doesn't apply twice
    @Test
    public void scaledKpRunIsStoredUnscaled() throws Exception {

        File dir = Files.createTempDirectory("turretscale").toFile();
        File runs = new File(dir, "turret");
        write(new File(runs, "20280612-100000/result.csv"), "key,value\nstatus,done\nticks_per_degree,44.44\ngain,5600\nkinetic_friction,0.9\nbreakaway_friction,0.9\nkp_far,4.8\nkp_close,6.6\nki_far,15\nki_close,13\nkd_far,0.19\nkd_close,0.46\nk_hold_volts,0.48\nfriction_deadband_degrees,0.96\nmax_i,1500\nstribeck_degrees_per_second,0.2\nkp_scale,0.6\nscore_before,1.1\nscore_after,0.8\n");
        File out = new File(dir, "TunedConstants.java");
        TuningAnalyzer.main(new String[] {new File(dir, "none").getPath(), out.getPath(), new File(dir, "REPORT.md").getPath(), runs.getPath(), new File(dir, "none").getPath(), new File(dir, "none.csv").getPath()});
        String s = new String(Files.readAllBytes(out.toPath()), StandardCharsets.UTF_8);
        assertTrue(s, s.contains("TURRET_KP_FAR = 8;"));
        assertTrue(s, s.contains("TURRET_KP_CLOSE = 11;"));
        assertTrue(s, s.contains("TURRET_KD_CLOSE = 0.46;"));
    }

    @Test
    public void tuneLoopGainsWinOverOlderAutotune() throws Exception {

        File dir = Files.createTempDirectory("tuneloop").toFile();
        File runs = new File(dir, "turret");
        write(new File(runs, "20280511-100000/result.csv"), "key,value\nstatus,done\nticks_per_degree,68.27\ngain,10500\nkinetic_friction,2.1\nbreakaway_friction,2.4\nkp_far,4.2\nkp_close,7.1\nki_far,15\nki_close,18\nkd_far,0.3\nkd_close,0.5\nk_hold_volts,0.4\nfriction_deadband_degrees,0.8\nmax_i,1500\nstribeck_degrees_per_second,0.2\nscore_before,1.1\nscore_after,0.8\n");
        File accepted = new File(dir, "accepted.csv");
        File out = new File(dir, "TunedConstants.java");
        String[] args = {new File(dir, "none").getPath(), out.getPath(), new File(dir, "REPORT.md").getPath(), runs.getPath(), new File(dir, "none").getPath(), accepted.getPath()};

        write(accepted, "loop,first\nsht_session,20280512-090000\nTURRET_KP_CLOSE,10.64\nTURRET_KD_FAR,0.29\n");
        TuningAnalyzer.main(args);
        String s = new String(Files.readAllBytes(out.toPath()), StandardCharsets.UTF_8);
        assertTrue(s, s.contains("TURRET_KP_CLOSE = 10.64;"));
        assertTrue(s, s.contains("TURRET_KD_FAR = 0.29;"));
        assertTrue(s, s.contains("TURRET_GAIN = 10500;"));
        assertTrue(s, s.contains("TUNE_LOOP_SHT = \"20280512-090000\";"));

        write(accepted, "loop,old\nsht_session,20280510-090000\nTURRET_KP_CLOSE,10.64\n");
        TuningAnalyzer.main(args);
        s = new String(Files.readAllBytes(out.toPath()), StandardCharsets.UTF_8);
        assertTrue(s, s.contains("TURRET_KP_CLOSE = 7.1;"));
        assertTrue(s, s.contains("TUNE_LOOP_SHT = \"20280510-090000\";"));
    }

    static void write(File f, String text) throws Exception {

        f.getParentFile().mkdirs();
        Files.write(f.toPath(), text.getBytes(StandardCharsets.UTF_8));
    }
}
