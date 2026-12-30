package org.athletech.sim.tuning;

import org.firstinspires.ftc.teamcode.Constants.TunedConstants;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelVoltageFilterFit;
import org.firstinspires.ftc.teamcode.Utility.Encoder;

import java.io.File;
import java.io.IOException;
import java.io.Reader;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Properties;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

public final class TuningAnalyzer {

    private static final int MAX_SESSIONS = 5;
    private static final int MIN_ROWS = 300;
    private static final double MIN_IMPROVEMENT = 0.02;

    static final class Session {
        String name;
        Map<String, String> meta = new HashMap<>();
        Map<String, double[]> columns = new LinkedHashMap<>();
        int rows;

        double[] col(String name) {

            double[] c = columns.get(name);
            return c == null ? new double[rows] : c;
        }

        boolean flag(String key) {
            return "true".equalsIgnoreCase(meta.get(key));
        }

        double number(String key, double fallback) {

            try {
                return Double.parseDouble(meta.get(key));
            } catch (RuntimeException e) {
                return fallback;
            }
        }
    }

    private final Map<String, String> values = new LinkedHashMap<>();
    private final List<String> report = new ArrayList<>();

    public static void main(String[] args) throws IOException {

        File sessionsDir = new File(args.length > 0 ? args[0] : "logs/TunerTeleOp");
        File constantsFile = new File(args.length > 1 ? args[1] : "TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Constants/TunedConstants.java");
        File reportFile = new File(args.length > 2 ? args[2] : "tuning-data/REPORT.md");
        File autotuneDir = new File(args.length > 3 ? args[3] : "logs/TurretAutotune");
        File driveDir = new File(args.length > 4 ? args[4] : "logs/DriveAutotune");
        File accepted = new File(args.length > 5 ? args[5] : "tuning-data/tune-loop/accepted.csv");

        File flywheelDir = new File(args.length > 6 ? args[6] : "logs/FlywheelAgent");
        File shooterFile = new File(args.length > 7 ? args[7] : "TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Constants/ShooterConstants.java");

        List<Session> sessions = load(sessionsDir);
        List<FlywheelRun> flywheel = flywheelRuns(flywheelDir);
        File autotune = latestAutotune(autotuneDir, "kp_far");
        File drive = latestAutotune(driveDir);
        if (sessions.isEmpty() && autotune == null && latestCalibration(autotuneDir) == null && drive == null && !accepted.isFile() && flywheel.isEmpty()) {
            System.out.println("tuning: no TunerTeleOp sessions or Turret / Drivetrain / Flywheel tuner results, TunedConstants left alone");
            return;
        }

        TuningAnalyzer analyzer = new TuningAnalyzer();
        analyzer.keepCurrent();
        if (!sessions.isEmpty()) analyzer.analyze(sessions);
        analyzer.driveModel(drive);
        analyzer.turretCalibration(latestCalibration(autotuneDir));
        analyzer.turretModel(autotune);
        analyzer.reviewed(accepted, autotune);
        analyzer.flywheelModel(flywheel);
        analyzer.flywheelShots(flywheel, shooterFile);

        boolean changed = writeIfChanged(constantsFile, analyzer.constantsSource());
        writeIfChanged(reportFile, analyzer.reportText(sessions));
        System.out.println("tuning: " + sessions.size() + " session(s), TunedConstants " + (changed ? "UPDATED" : "unchanged") + ", see " + reportFile);
    }

    static List<Session> load(File dir) throws IOException {

        List<Session> out = new ArrayList<>();
        File[] folders = dir.listFiles();
        if (folders == null) return out;
        Arrays.sort(folders);

        for (int k = folders.length - 1; k >= 0 && out.size() < MAX_SESSIONS; k--) {
            File loop = new File(folders[k], "loop.csv");
            if (!loop.isFile()) continue;
            Session s = readSession(folders[k].getName(), loop, new File(folders[k], "meta.csv"));
            if (s.rows >= MIN_ROWS) out.add(s);
        }
        Collections.reverse(out);
        return out;
    }

    static Session readSession(String name, File loop, File meta) throws IOException {

        Session s = new Session();
        s.name = name;

        if (meta.isFile()) {
            for (String line : Files.readAllLines(meta.toPath(), StandardCharsets.UTF_8)) {
                int comma = line.indexOf(',');
                if (comma > 0) s.meta.put(line.substring(0, comma).trim(), line.substring(comma + 1).trim());
            }
        }

        List<String> lines = Files.readAllLines(loop.toPath(), StandardCharsets.UTF_8);
        if (lines.isEmpty()) return s;
        String[] header = lines.get(0).split(",");
        List<double[]> rows = new ArrayList<>();
        for (int i = 1; i < lines.size(); i++) {
            String[] parts = lines.get(i).split(",");
            if (parts.length != header.length) continue;
            double[] row = new double[parts.length];
            boolean ok = true;
            for (int c = 0; c < parts.length && ok; c++) {
                try {
                    row[c] = Double.parseDouble(parts[c]);
                } catch (NumberFormatException e) {
                    ok = false;
                }
            }
            if (ok) rows.add(row);
        }
        s.rows = rows.size();
        for (int c = 0; c < header.length; c++) {
            double[] col = new double[s.rows];
            for (int r = 0; r < s.rows; r++) col[r] = rows.get(r)[c];
            s.columns.put(header[c].trim(), col);
        }
        return s;
    }

    void analyze(List<Session> sessions) {

        StringBuilder names = new StringBuilder();
        for (Session s : sessions) names.append(names.length() == 0 ? "" : " ").append(s.name);
        put("SESSIONS", "\"" + names + "\"");

        double loopMs = loopTimes(sessions);
        voltageFilters(sessions);
        velocityFilter(sessions, "FLYWHEEL", "fw_raw", loopMs, TunedConstants.FLYWHEEL_FILTER_MIN_BANDWIDTH, TunedConstants.FLYWHEEL_FILTER_MAX_BANDWIDTH, TunedConstants.FLYWHEEL_FILTER_SCORE_MEMORY, TunedConstants.FLYWHEEL_FILTER_STALE_TIME);
        velocityFilter(sessions, "TURRET", "tu_raw", loopMs, TunedConstants.TURRET_FILTER_MIN_BANDWIDTH, TunedConstants.TURRET_FILTER_MAX_BANDWIDTH, TunedConstants.TURRET_FILTER_SCORE_MEMORY, TunedConstants.TURRET_FILTER_STALE_TIME);
        shotGate(sessions, loopMs);
        turretVibration(sessions);
    }

    void keepCurrent() {

        for (java.lang.reflect.Field field : TunedConstants.class.getFields()) {
            try {
                Object value = field.get(null);
                if (value instanceof String) put(field.getName(), "\"" + value + "\"");
                else if (value instanceof Double) put(field.getName(), fmt((Double) value));
            } catch (IllegalAccessException e) {
                throw new IllegalStateException(e);
            }
        }
    }

    public static File latestAutotune(File dir) throws IOException {
        return latestAutotune(dir, null);
    }

    //newest finished run that isn't IGNORED; with a key, only runs whose result has it (older formats are skipped)
    public static File latestAutotune(File dir, String requiredKey) throws IOException {

        File[] folders = dir.listFiles();
        if (folders == null) return null;
        Arrays.sort(folders);
        for (int k = folders.length - 1; k >= 0; k--) {
            File result = new File(folders[k], "result.csv");
            if (new File(folders[k], "IGNORED").isFile()) continue;
            if (!result.isFile()) continue;
            Map<String, String> r = readKeyValues(result);
            if ("done".equals(r.get("status")) && (requiredKey == null || r.containsKey(requiredKey))) return folders[k];
        }
        return null;
    }

    public static Map<String, String> readKeyValues(File file) throws IOException {

        Map<String, String> out = new LinkedHashMap<>();
        for (String line : Files.readAllLines(file.toPath(), StandardCharsets.UTF_8)) {
            int comma = line.indexOf(',');
            if (comma > 0 && !out.containsKey(line.substring(0, comma).trim())) out.put(line.substring(0, comma).trim(), line.substring(comma + 1).trim());
        }
        return out;
    }

    void driveModel(File folder) throws IOException {

        if (folder == null) {
            report.add("- Drivetrain model kept: no finished Drivetrain Autotuner run pulled yet.");
            return;
        }
        Map<String, String> r = readKeyValues(new File(folder, "result.csv"));
        String[][] axes = {{"forward", "FORWARD"}, {"strafe", "STRAFE"}, {"turn", "TURN"}};
        String[][] fields = {{"ks", "KS"}, {"kv", "KV"}, {"ka", "KA"}, {"max_accel", "MAX_ACCEL"}, {"max_decel", "MAX_DECEL"}, {"bandwidth", "BANDWIDTH"}};
        for (String[] axis : axes) {
            for (String[] field : fields) {
                double v = positiveOrZero(r.get(axis[0] + "_" + field[0]));
                String key = "DRIVE_" + axis[1] + "_" + field[1];
                if (v > 0 || field[0].equals("ks")) put(key, fmt(v));
                else report.add("- " + key + " kept: the autotuner didn't measure it.");
            }
        }
        put("DRIVE_AUTOTUNE", "\"" + folder.getName() + "\"");
        report.add(String.format(Locale.US, "- **Drivetrain model** from Drivetrain Autotuner %s: top speed %s / %s in/s, %s rad/s; hold bandwidth %s / %s / %s rad/s.", folder.getName(), r.get("forward_max_speed"), r.get("strafe_max_speed"), r.get("turn_max_speed"), r.get("forward_bandwidth"), r.get("strafe_bandwidth"), r.get("turn_bandwidth")));
    }

    //newest Turret Autotuner run that calibrated (finished, or stopped because the code's calibration was wrong)
    public static File latestCalibration(File dir) throws IOException {

        File[] folders = dir.listFiles();
        if (folders == null) return null;
        Arrays.sort(folders);
        for (int k = folders.length - 1; k >= 0; k--) {
            File result = new File(folders[k], "result.csv");
            if (new File(folders[k], "IGNORED").isFile() || !result.isFile()) continue;
            Map<String, String> r = readKeyValues(result);
            //"stopped": B right after CALIBRATE keeps the calibration (Pranav stops there)
            if (("done".equals(r.get("status")) || "calibrated".equals(r.get("status")) || "stopped".equals(r.get("status"))) && r.containsKey("calibrated_ticks_per_degree")) return folders[k];
        }
        return null;
    }

    void turretCalibration(File folder) throws IOException {

        if (!values.containsKey("TURRET_ABSOLUTE_FRONT_VOLTS")) put("TURRET_ABSOLUTE_FRONT_VOLTS", "Double.NaN");
        if (!values.containsKey("TURRET_ABSOLUTE_SIGN")) put("TURRET_ABSOLUTE_SIGN", "0");

        if (folder == null) {
            report.add("- Turret calibration kept: no Turret Autotuner run has calibrated yet.");
            return;
        }
        Map<String, String> r = readKeyValues(new File(folder, "result.csv"));
        double tpd, aim, sign;
        try {
            tpd = Double.parseDouble(r.get("calibrated_ticks_per_degree"));
            aim = Double.parseDouble(r.get("calibrated_aim_direction"));
            sign = Double.parseDouble(r.get("calibrated_encoder_sign"));
        } catch (RuntimeException e) {
            report.add("- Turret calibration kept: " + folder.getName() + " has a bad calibration.");
            return;
        }
        //older runs judged the direction from the code's home, not a front mark (MISTAKES M9): never written again
        if (!r.containsKey("calibrated_home_heading")) {
            report.add("- Turret calibration kept: " + folder.getName() + " is from before the FRONT mark (its direction leaned on the code's home).");
            return;
        }
        if (!finite(tpd) || tpd < 2 || tpd > 500 || Math.abs(Math.abs(aim) - 1) > 1e-9 || Math.abs(Math.abs(sign) - 1) > 1e-9) {
            report.add("- Turret calibration kept: " + folder.getName() + " calibration out of range.");
            return;
        }
        //ticks/deg is exact from the parts (4000 counts x 72/18 / 360) when they're right; marks by eye are ~0.5% off (2028-06-10:
        //44.672 vs 44.444, marks 2 deg off-center). Only a real error (past the tuner's 2%) replaces it, like the tuner decides
        double now = TunedConstants.TURRET_TICKS_PER_DEGREE;
        boolean scaleWrong = Math.abs(tpd / now - 1) > 0.02;
        if (scaleWrong) put("TURRET_TICKS_PER_DEGREE", fmt(tpd));
        else report.add(String.format(Locale.US, "- Turret ticks/deg kept at %.4f: %s measured %.3f, within 2%% (marks by eye).", now, folder.getName(), tpd));
        put("TURRET_AIM_DIRECTION", fmt(aim));
        put("TURRET_ENCODER_SIGN", fmt(sign));
        put("TURRET_CALIBRATION", "\"" + folder.getName() + "\"");
        report.add(String.format(Locale.US, "- **Turret calibration** from Turret Autotuner %s: %.3f ticks/deg, aim direction %+.0f, encoder sign %+.0f.", folder.getName(), tpd, aim, sign));
        //absolute (analog) home: shaft degrees per tick must be the encoder's own 360 / 4000 (within 15%) or the fit is junk
        double front = parse(r.get("absolute_front_volts")), absSign = parse(r.get("absolute_sign")), perTick = parse(r.get("absolute_shaft_degrees_per_tick"));
        if (finite(front) && Math.abs(Math.abs(absSign) - 1) < 1e-9 && Math.abs(Math.abs(perTick) / (360.0 / 4000) - 1) < 0.15) {
            put("TURRET_ABSOLUTE_FRONT_VOLTS", fmt(front));
            put("TURRET_ABSOLUTE_SIGN", fmt(absSign));
            report.add(String.format(Locale.US, "- **Turret absolute home** from %s: forward at %.3f V, direction %+.0f (%.4f shaft deg/tick).", folder.getName(), front, absSign, perTick));
        }
        else if (r.containsKey("absolute_front_volts")) report.add(String.format(Locale.US, "- Turret absolute home kept: %s fit off (%.4f shaft deg per tick, expected %.4f).", folder.getName(), perTick, 360.0 / 4000));
    }

    void turretModel(File folder) throws IOException {

        if (folder == null) {
            report.add("- Turret kept: no finished Turret Autotuner run pulled yet.");
            return;
        }
        Map<String, String> r = readKeyValues(new File(folder, "result.csv"));
        String[][] keys = {
                {"gain", "TURRET_GAIN"}, {"kinetic_friction", "TURRET_KINETIC_FRICTION"}, {"breakaway_friction", "TURRET_BREAKAWAY_FRICTION"},
                {"kp_far", "TURRET_KP_FAR"}, {"kp_close", "TURRET_KP_CLOSE"}, {"ki_far", "TURRET_KI_FAR"}, {"ki_close", "TURRET_KI_CLOSE"},
                {"kd_far", "TURRET_KD_FAR"}, {"kd_close", "TURRET_KD_CLOSE"}, {"k_hold_volts", "TURRET_K_HOLD_VOLTS"},
                {"friction_deadband_degrees", "TURRET_FRICTION_DEADBAND_DEGREES"}, {"max_i", "TURRET_MAX_I"}, {"stribeck_degrees_per_second", "TURRET_STRIBECK_DEGREES_PER_SECOND"}
        };
        Map<String, Double> parsed = new LinkedHashMap<>();
        for (String[] key : keys) {
            double v;
            try {
                v = Double.parseDouble(r.get(key[0]));
            } catch (RuntimeException e) {
                v = Double.NaN;
            }
            if (!finite(v) || v < 0 || (key[0].equals("gain") && v <= 0)) {
                report.add("- Turret kept: " + folder.getName() + " has a bad " + key[0] + ".");
                return;
            }
            parsed.put(key[1], v);
        }
        //runs with kp_scale tuned the kp as TurretConstants scales them: store them unscaled (older runs: 1)
        double kpScale = 1;
        try {
            if (r.containsKey("kp_scale")) kpScale = Double.parseDouble(r.get("kp_scale"));
        } catch (RuntimeException ignored) {
        }
        if (finite(kpScale) && kpScale > 0) {
            parsed.put("TURRET_KP_FAR", parsed.get("TURRET_KP_FAR") / kpScale);
            parsed.put("TURRET_KP_CLOSE", parsed.get("TURRET_KP_CLOSE") / kpScale);
        }
        for (Map.Entry<String, Double> e : parsed.entrySet()) put(e.getKey(), fmt(e.getValue()));
        //from the match course; runs before it have none, so those keep what's there
        String[][] course = {
                {"pulse_over_breakaway_volts", "TURRET_PULSE_OVER_BREAKAWAY_VOLTS"}, {"pulse_wait_seconds", "TURRET_PULSE_WAIT_SECONDS"}, {"pulse_zone_degrees", "TURRET_PULSE_ZONE_DEGREES"},
                {"friction_ramp_degrees_per_second", "TURRET_FRICTION_RAMP_DEGREES_PER_SECOND"}, {"rate_feedforward_scale", "TURRET_RATE_FEEDFORWARD_SCALE"}
        };
        for (String[] key : course) {
            try {
                double v = Double.parseDouble(r.get(key[0]));
                if (finite(v) && v >= 0) put(key[1], fmt(v));
            } catch (RuntimeException ignored) {
            }
        }
        put("TURRET_AUTOTUNE", "\"" + folder.getName() + "\"");
        report.add(String.format(Locale.US, "- **Turret** from Turret Autotuner %s: %.1f deg/s per V, friction %.2f / %.2f V, score %s -> %s%s.", folder.getName(), parsed.get("TURRET_GAIN") / tpd(r), parsed.get("TURRET_KINETIC_FRICTION"), parsed.get("TURRET_BREAKAWAY_FRICTION"), r.get("score_before"), r.get("score_after"), r.containsKey("match_score_after") ? ", match course " + r.get("match_score_before") + " -> " + r.get("match_score_after") : ""));
    }

    void reviewed(File file, File autotune) throws IOException {

        if (!file.isFile()) return;
        Map<String, String> r = readKeyValues(file);
        String session = r.get("sht_session");
        if (session == null || session.isEmpty()) {
            report.add("- Tune loop ignored: " + file + " has no sht_session.");
            return;
        }
        put("TUNE_LOOP_SHT", "\"" + session + "\"");
        if (autotune != null && autotune.getName().compareTo(session) > 0) {
            report.add("- Tune loop " + r.get("loop") + " (SHT " + session + ") not applied to the turret: Turret Autotuner " + autotune.getName() + " is newer.");
            return;
        }
        int applied = 0;
        for (Map.Entry<String, String> e : r.entrySet()) {
            if (!e.getKey().startsWith("TURRET_") || !values.containsKey(e.getKey())) continue;
            try {
                double v = Double.parseDouble(e.getValue());
                if (finite(v) && v >= 0) {
                    put(e.getKey(), fmt(v));
                    applied++;
                }
            } catch (RuntimeException ignored) {
            }
        }
        report.add("- **Tune loop** " + r.get("loop") + " (SHT " + session + ", video-reviewed): " + applied + " turret gains.");
    }

    static final class FlywheelRun {
        String name;
        Properties result = new Properties();

        String get(String key) {
            return result.getProperty(key, "").trim();
        }
    }

    private static final String FLYWHEEL_SHOOTER = "two_motor_1_2";
    //result key, TunedConstants key, lowest, highest
    private static final Object[][] WHEEL_KEYS = {
            {"accel_per_volt", "FLYWHEEL_ACCEL_PER_VOLT", 20.0, 500.0},
            {"kv", "FLYWHEEL_KV", 0.0008, 0.009},
            {"ks", "FLYWHEEL_KS", -0.3, 3.0},
            {"friction_f0", "FLYWHEEL_FRICTION_F0", 0.0, 6.0},
            {"friction_f1", "FLYWHEEL_FRICTION_F1", 0.0, 8.0},
            {"friction_f2", "FLYWHEEL_FRICTION_F2", 0.0, 6.0},
            {"softness", "FLYWHEEL_SOFTNESS", 0.4, 1.8},
            {"kp_far", "FLYWHEEL_KP_FAR", Double.MIN_VALUE, Double.MAX_VALUE},
            {"kp_close", "FLYWHEEL_KP_CLOSE", Double.MIN_VALUE, Double.MAX_VALUE},
            {"kd", "FLYWHEEL_KD", Double.MIN_VALUE, Double.MAX_VALUE}
    };

    //two-motor shooter sessions only, newest first. anything else was the old shooter
    static List<FlywheelRun> flywheelRuns(File dir) {

        List<FlywheelRun> out = new ArrayList<>();
        File[] folders = new File(dir, "agent").listFiles();
        if (folders == null) return out;
        Arrays.sort(folders);
        for (int k = folders.length - 1; k >= 0; k--) {
            File result = new File(folders[k], "result.properties");
            if (new File(folders[k], "IGNORED").isFile() || !result.isFile()) continue;
            FlywheelRun run = new FlywheelRun();
            run.name = folders[k].getName();
            try (Reader reader = Files.newBufferedReader(result.toPath(), StandardCharsets.UTF_8)) {
                run.result.load(reader);
            }
            catch (IOException | IllegalArgumentException e) {
                System.out.println("tuning: flywheel run " + run.name + " skipped: can't read result.properties (" + e + ")");
                continue;
            }
            if (FLYWHEEL_SHOOTER.equals(run.get("shooter"))) out.add(run);
        }
        return out;
    }

    private void flywheelSkipped(FlywheelRun run, String why) {

        report.add("- Flywheel run " + run.name + " skipped: " + why + ".");
        System.out.println("tuning: flywheel run " + run.name + " skipped: " + why);
    }

    private void flywheelDefaults() {

        String[][] defaults = {
                {"FLYWHEEL_AUTOTUNE", "\"\""},
                {"FLYWHEEL_ACCEL_PER_VOLT", "105"},
                {"FLYWHEEL_KV", "0.0019"},
                {"FLYWHEEL_KS", "0.6"},
                {"FLYWHEEL_FRICTION_F0", "1.6"},
                {"FLYWHEEL_FRICTION_F1", "3.2"},
                {"FLYWHEEL_FRICTION_F2", "0.5"},
                {"FLYWHEEL_SOFTNESS", "1"},
                {"FLYWHEEL_KP_FAR", "0.15"},
                {"FLYWHEEL_KP_CLOSE", "0.1"},
                {"FLYWHEEL_KD", "0.00039"},
                {"FLYWHEEL_SHOT_TUNE", "\"\""}
        };
        for (String[] d : defaults) if (!values.containsKey(d[0])) put(d[0], d[1]);
    }

    //each wheel run is written once too, so gains the tune loop or a person changed after it stay
    void flywheelModel(List<FlywheelRun> runs) {

        flywheelDefaults();
        String applied = values.get("FLYWHEEL_AUTOTUNE").replace("\"", "");
        for (FlywheelRun run : runs) {
            if (!run.get("kind").equals("wheel")) continue;
            if (run.name.compareTo(applied) <= 0) {
                report.add("- Flywheel model and gains kept: " + applied + " is already in, nothing newer is usable.");
                return;
            }
            if (!run.get("valid").equals("true")) {
                flywheelSkipped(run, "the tuner marked it not valid (" + run.get("failure") + ")");
                continue;
            }
            double[] parsed = new double[WHEEL_KEYS.length];
            String bad = null;
            for (int i = 0; i < WHEEL_KEYS.length && bad == null; i++) {
                String key = (String) WHEEL_KEYS[i][0];
                parsed[i] = parse(run.get(key));
                if (!finite(parsed[i]) || parsed[i] < (Double) WHEEL_KEYS[i][2] || parsed[i] > (Double) WHEEL_KEYS[i][3]) bad = key + " = '" + run.get(key) + "' is missing or out of range";
            }
            if (bad != null) {
                flywheelSkipped(run, bad);
                continue;
            }
            for (int i = 0; i < WHEEL_KEYS.length; i++) put((String) WHEEL_KEYS[i][1], fmt(parsed[i]));
            put("FLYWHEEL_AUTOTUNE", "\"" + run.name + "\"");
            report.add("- **Flywheel model and gains** from " + run.name + ": " + run.get("accel_per_volt") + " ticks/s2 per V, kv " + run.get("kv") + ", ks " + run.get("ks") + ".");
            System.out.println("tuning: flywheel model and gains from " + run.name);
            return;
        }
        report.add("- Flywheel model and gains kept: no usable two-motor wheel run pulled.");
    }

    //each shot session is written into ShooterConstants once, so later hand edits to the table stay
    void flywheelShots(List<FlywheelRun> runs, File shooterFile) throws IOException {

        String applied = values.get("FLYWHEEL_SHOT_TUNE").replace("\"", "");
        for (FlywheelRun run : runs) {
            if (!run.get("kind").equals("shots")) continue;
            if (run.name.compareTo(applied) <= 0) return;
            if (!run.get("valid").equals("true")) {
                flywheelSkipped(run, "the tuner marked it not valid (" + run.get("failure") + ")");
                continue;
            }
            String[] distances = run.get("distances").split(",");
            String[] velocities = run.get("velocities").split(",");
            if (distances.length < 2 || distances.length != velocities.length) {
                flywheelSkipped(run, "the shot table needs 2+ distances and one speed each, got " + distances.length + " and " + velocities.length);
                continue;
            }
            StringBuilder d = new StringBuilder(), v = new StringBuilder();
            double last = 0;
            String bad = null;
            for (int i = 0; i < distances.length && bad == null; i++) {
                double distance = round(parse(distances[i].trim()), 1), speed = parse(velocities[i].trim());
                if (!finite(parse(distances[i].trim())) || distance <= last) bad = "distances must be numbers that rise, got '" + run.get("distances") + "'";
                else if (!finite(speed) || speed < 800 || speed > 2300) bad = "speed '" + velocities[i].trim() + "' is outside 800-2300";
                last = distance;
                d.append(i == 0 ? "" : ", ").append(String.format(Locale.US, "%.1f", distance));
                v.append(i == 0 ? "" : ", ").append(String.format(Locale.US, "%.1f", speed));
            }
            if (bad != null) {
                flywheelSkipped(run, bad);
                continue;
            }
            String out = shooterFile.isFile() ? new String(Files.readAllBytes(shooterFile.toPath()), StandardCharsets.UTF_8) : "";
            out = replaceList(out, "FLYWHEEL_DISTANCES", d.toString());
            if (out != null) out = replaceList(out, "FLYWHEEL_VELOCITIES", v.toString());
            if (out == null) {
                flywheelSkipped(run, "couldn't find the FLYWHEEL_DISTANCES / FLYWHEEL_VELOCITIES lines in " + shooterFile);
                return;
            }
            writeIfChanged(shooterFile, out);
            put("FLYWHEEL_SHOT_TUNE", "\"" + run.name + "\"");
            report.add("- **Shot table** from " + run.name + ": " + distances.length + " distances written into ShooterConstants.");
            System.out.println("tuning: shot table from " + run.name + " written into " + shooterFile);
            return;
        }
    }

    static String replaceList(String source, String name, String list) {

        Matcher m = Pattern.compile("\\b" + name + " = new ArrayList<>\\(Arrays\\.asList\\(([^)]*)\\)\\)").matcher(source);
        if (!m.find()) return null;
        return source.substring(0, m.start(1)) + list + source.substring(m.end(1));
    }

    static double positiveOrZero(String text) {

        try {
            double v = Double.parseDouble(text);
            return finite(v) && v > 0 ? v : 0;
        } catch (RuntimeException e) {
            return 0;
        }
    }

    static double tpd(Map<String, String> r) {

        try {
            return Double.parseDouble(r.get("ticks_per_degree"));
        } catch (RuntimeException e) {
            return 68.27;
        }
    }

    double loopTimes(List<Session> sessions) {

        List<Double> loops = new ArrayList<>();
        for (Session s : sessions) {
            double[] loop = s.col("loop_ms"), extra = s.col("extra_read_ms");
            for (int i = 0; i < s.rows; i++) {
                double v = loop[i] - extra[i];
                if (finite(v) && v > 0 && v < 1000) loops.add(v);
            }
        }
        if (loops.size() < MIN_ROWS) {
            keep("LOOP_TIME_MS", TunedConstants.LOOP_TIME_MS, "not enough loop data");
            keep("LOOP_TIME_P95_MS", TunedConstants.LOOP_TIME_P95_MS, "");
            return TunedConstants.LOOP_TIME_MS;
        }
        Collections.sort(loops);
        double median = loops.get(loops.size() / 2), p95 = loops.get((int) (loops.size() * 0.95)), p99 = loops.get((int) (loops.size() * 0.99));
        put("LOOP_TIME_MS", fmt(Math.round(median)));
        put("LOOP_TIME_P95_MS", fmt(round(p95, 1)));
        report.add(String.format(Locale.US, "- **Loop time** (logging reads removed): median %.1f ms, p95 %.1f ms, p99 %.1f ms, worst %.1f ms over %d loops.", median, p95, p99, loops.get(loops.size() - 1), loops.size()));
        return median;
    }

    void voltageFilters(List<Session> sessions) {

        FlywheelVoltageFilterFit.Result fw = bestVoltageFit(sessions, "fw_hub_volts", false);
        if (fw == null) {
            keep("FLYWHEEL_VOLTAGE_SAMPLE_PERIOD", TunedConstants.FLYWHEEL_VOLTAGE_SAMPLE_PERIOD, "no trusted voltage sag");
            keep("FLYWHEEL_VOLTAGE_FILTER_TAU", TunedConstants.FLYWHEEL_VOLTAGE_FILTER_TAU, "");
        }
        else {
            put("FLYWHEEL_VOLTAGE_SAMPLE_PERIOD", fmt(fw.samplePeriod));
            put("FLYWHEEL_VOLTAGE_FILTER_TAU", fmt(fw.filterTau));
            report.add(String.format(Locale.US, "- **Flywheel voltage filter:** period %.3f s, tau %.3f s. Tracking error %.4f V vs %.4f V with the old one. Sag seen %.2f V.", fw.samplePeriod, fw.filterTau, fw.rmsVolts, fw.currentRmsVolts, fw.sagVolts));
        }

        boolean separate = false;
        for (Session s : sessions) separate |= s.flag("separate_turret_hub");
        FlywheelVoltageFilterFit.Result tu = separate ? bestVoltageFit(sessions, "tu_hub_volts", true) : fw;
        if (tu == null) {
            keep("TURRET_VOLTAGE_SAMPLE_PERIOD", TunedConstants.TURRET_VOLTAGE_SAMPLE_PERIOD, "no trusted voltage sag");
            keep("TURRET_VOLTAGE_FILTER_TAU", TunedConstants.TURRET_VOLTAGE_FILTER_TAU, "");
        }
        else {
            put("TURRET_VOLTAGE_SAMPLE_PERIOD", fmt(tu.samplePeriod));
            put("TURRET_VOLTAGE_FILTER_TAU", fmt(tu.filterTau));
            report.add(String.format(Locale.US, "- **Turret voltage filter:** period %.3f s, tau %.3f s%s.", tu.samplePeriod, tu.filterTau, separate ? "" : " (same hub as the flywheel)"));
        }
    }

    FlywheelVoltageFilterFit.Result bestVoltageFit(List<Session> sessions, String column, boolean turret) {

        FlywheelVoltageFilterFit.Result best = null;
        for (Session s : sessions) {
            double[] t = s.col("t"), v = s.col(column), extra = s.col("extra_read_ms");
            double reads = s.flag("separate_turret_hub") ? 2 : 1;
            double readSum = 0;
            for (int i = 0; i < s.rows; i++) readSum += extra[i];
            double period = s.number(turret ? "turret_voltage_sample_period" : "flywheel_voltage_sample_period", 0.02);
            double tau = s.number(turret ? "turret_voltage_filter_tau" : "flywheel_voltage_filter_tau", 0.1);
            FlywheelVoltageFilterFit.Result r = FlywheelVoltageFilterFit.fit(t, v, s.rows, readSum / s.rows / 1000 / reads, period, tau);
            if (r != null && r.isTrusted() && (best == null || r.sagVolts > best.sagVolts)) best = r;
        }
        return best;
    }

    void velocityFilter(List<Session> sessions, String name, String column, double loopMs, double minBw, double maxBw, double memory, double stale) {

        double updatePeriod = hubUpdatePeriod(sessions, column);
        double newStale = finite(updatePeriod) ? clamp(round(2.5 * updatePeriod, 3), 0.02, 0.2) : stale;

        double current = predictionError(sessions, column, minBw, maxBw, memory, newStale);
        if (!finite(current)) {
            keepFilter(name, minBw, maxBw, memory, stale, "not enough " + column + " data");
            return;
        }

        double nyquistCap = 0.4 * 1000 / Math.max(loopMs, 1);
        double[] memories = {0.8, 0.9, 0.95, 0.98};
        double[] mins = {0.25, 0.5, 1};
        double[] maxes = {16, 32, 64};

        double best = current, bestMin = minBw, bestMax = maxBw, bestMemory = memory;
        for (double mem : memories) for (double lo : mins) for (double hiRaw : maxes) {
            double hi = Math.min(hiRaw, nyquistCap);
            if (hi <= lo * 4) continue;
            double e = predictionError(sessions, column, lo, hi, mem, newStale);
            if (finite(e) && e < best) {
                best = e;
                bestMin = lo;
                bestMax = hi;
                bestMemory = mem;
            }
        }

        if (best > current * (1 - MIN_IMPROVEMENT)) {
            bestMin = minBw;
            bestMax = maxBw;
            bestMemory = memory;
            best = current;
        }

        put(name + "_FILTER_MIN_BANDWIDTH", fmt(bestMin));
        put(name + "_FILTER_MAX_BANDWIDTH", fmt(round(bestMax, 1)));
        put(name + "_FILTER_SCORE_MEMORY", fmt(bestMemory));
        put(name + "_FILTER_STALE_TIME", fmt(newStale));
        report.add(String.format(Locale.US, "- **%s velocity filter:** %.2f-%.1f Hz, memory %.2f, stale %.3f s (hub updates every %.3f s). Next-reading error %.1f ticks/s (was %.1f).", name.toLowerCase(Locale.US), bestMin, bestMax, bestMemory, newStale, updatePeriod, Math.sqrt(best), Math.sqrt(current)));
    }

    static double hubUpdatePeriod(List<Session> sessions, String column) {

        List<Double> gaps = new ArrayList<>();
        for (Session s : sessions) {
            double[] t = s.col("t"), raw = s.col(column);
            double lastChange = Double.NaN;
            for (int i = 1; i < s.rows; i++) {
                if (raw[i] != raw[i - 1] && Math.abs(raw[i]) > 50) {
                    if (finite(lastChange)) gaps.add(t[i] - lastChange);
                    lastChange = t[i];
                }
            }
        }
        if (gaps.size() < 50) return Double.NaN;
        Collections.sort(gaps);
        return gaps.get(gaps.size() / 2);
    }

    static double predictionError(List<Session> sessions, String column, double minBw, double maxBw, double memory, double stale) {

        double sum = 0;
        long count = 0;
        for (Session s : sessions) {
            double[] t = s.col("t"), raw = s.col(column);
            Encoder filter = new Encoder(null);
            filter.setVelocityFilterParameters(minBw, maxBw, memory, stale);
            double prevT = Double.NaN, prevRaw = Double.NaN;
            for (int i = 0; i < s.rows; i++) {
                if (!finite(t[i]) || !finite(raw[i])) continue;
                if (finite(prevT) && raw[i] != prevRaw && i > 50) {
                    double predicted = filter.getFilteredVelocity() + filter.getFilteredAcceleration() * (t[i] - prevT);
                    double error = raw[i] - predicted;
                    sum += error * error;
                    count++;
                }
                filter.updateFilteredVelocity(t[i], raw[i]);
                prevT = t[i];
                prevRaw = raw[i];
            }
        }
        return count < 200 ? Double.NaN : sum / count;
    }

    void shotGate(List<Session> sessions, double loopMs) {

        double sum = 0, crossings = 0, seconds = 0;
        long count = 0;
        for (Session s : sessions) {
            double[] t = s.col("t"), target = s.col("fw_target"), vel = s.col("fw_vel"), on = s.col("shooter_on"), clear = s.col("blocker_clear");
            double targetSince = 0, lastClear = -1e9, lastError = Double.NaN, lastT = Double.NaN;
            for (int i = 1; i < s.rows; i++) {
                if (Math.abs(target[i] - target[i - 1]) > 1) targetSince = t[i];
                if (clear[i] > 0.5) lastClear = t[i];
                double error = vel[i] - target[i];
                boolean steady = on[i] > 0.5 && target[i] > 0 && t[i] - targetSince > 0.5 && t[i] - lastClear > 0.5 && Math.abs(error) < 150;
                if (!steady) {
                    lastError = Double.NaN;
                    continue;
                }
                sum += error * error;
                count++;
                if (finite(lastError)) {
                    seconds += t[i] - lastT;
                    if (Math.signum(error) != Math.signum(lastError)) crossings++;
                }
                lastError = error;
                lastT = t[i];
            }
        }

        if (count < 1000) {
            keep("SHOT_GATE_ENTER_BAND", TunedConstants.SHOT_GATE_ENTER_BAND, "not enough steady flywheel time");
            keep("SHOT_GATE_HOLD_BAND", TunedConstants.SHOT_GATE_HOLD_BAND, "");
            keep("SHOT_GATE_DWELL", TunedConstants.SHOT_GATE_DWELL, "");
            keep("FLYWHEEL_VIBRATION_RMS", TunedConstants.FLYWHEEL_VIBRATION_RMS, "");
            return;
        }

        double rms = Math.sqrt(sum / count);
        double enter = clamp(Math.round(2 * rms), 10, 150);
        double dwell = clamp(Math.round(2 * loopMs / 5) * 0.005, 0.02, 0.1);
        put("SHOT_GATE_ENTER_BAND", fmt(enter));
        put("SHOT_GATE_HOLD_BAND", fmt(2 * enter));
        put("SHOT_GATE_DWELL", fmt(round(dwell, 3)));
        put("FLYWHEEL_VIBRATION_RMS", fmt(round(rms, 1)));
        report.add(String.format(Locale.US, "- **Flywheel vibration** (shooter on, settled, not feeding): %.1f ticks/s RMS, about %.1f Hz. Shot gate bands %s / %s, dwell %.3f s.", rms, seconds > 0 ? crossings / (2 * seconds) : Double.NaN, fmt(enter), fmt(2 * enter), dwell));
    }

    void turretVibration(List<Session> sessions) {

        double sum = 0;
        long count = 0;
        for (Session s : sessions) {
            double tpd = s.number("turret_ticks_per_degree", 68.27);
            double[] t = s.col("t"), target = s.col("tu_target"), targetVel = s.col("tu_target_vel"), error = s.col("tu_error"), vel = s.col("tu_vel");
            double targetSince = 0;
            for (int i = 1; i < s.rows; i++) {
                if (Math.abs(target[i] - target[i - 1]) > 1) targetSince = t[i];
                if (Math.abs(targetVel[i]) < 100 && Math.abs(error[i]) < 2 * tpd && t[i] - targetSince > 0.5) {
                    double degPerSecond = vel[i] / tpd;
                    sum += degPerSecond * degPerSecond;
                    count++;
                }
            }
        }
        if (count < 500) {
            keep("TURRET_VIBRATION_RMS", TunedConstants.TURRET_VIBRATION_RMS, "not enough turret holding time");
            return;
        }
        double rms = Math.sqrt(sum / count);
        put("TURRET_VIBRATION_RMS", fmt(round(rms, 2)));
        report.add(String.format(Locale.US, "- **Turret vibration** (holding a still target): %.2f deg/s RMS.", rms));
    }

    void keepFilter(String name, double minBw, double maxBw, double memory, double stale, String why) {

        keep(name + "_FILTER_MIN_BANDWIDTH", minBw, why);
        keep(name + "_FILTER_MAX_BANDWIDTH", maxBw, "");
        keep(name + "_FILTER_SCORE_MEMORY", memory, "");
        keep(name + "_FILTER_STALE_TIME", stale, "");
    }

    void keep(String key, double value, String why) {

        put(key, fmt(value));
        if (!why.isEmpty()) report.add("- " + key + " kept: " + why + ".");
    }

    void put(String key, String value) {
        values.put(key, value);
    }

    String constantsSource() {

        String[][] layout = {
                {"SESSIONS", "String"}, {""},
                {"LOOP_TIME_MS"}, {""},
                {"FLYWHEEL_VOLTAGE_SAMPLE_PERIOD"}, {"FLYWHEEL_VOLTAGE_FILTER_TAU"}, {""},
                {"TURRET_VOLTAGE_SAMPLE_PERIOD"}, {"TURRET_VOLTAGE_FILTER_TAU"}, {""},
                {"FLYWHEEL_FILTER_MIN_BANDWIDTH"}, {"FLYWHEEL_FILTER_MAX_BANDWIDTH"}, {"FLYWHEEL_FILTER_SCORE_MEMORY"}, {"FLYWHEEL_FILTER_STALE_TIME"}, {""},
                {"TURRET_FILTER_MIN_BANDWIDTH"}, {"TURRET_FILTER_MAX_BANDWIDTH"}, {"TURRET_FILTER_SCORE_MEMORY"}, {"TURRET_FILTER_STALE_TIME"}, {""},
                {"SHOT_GATE_ENTER_BAND"}, {"SHOT_GATE_HOLD_BAND"}, {"SHOT_GATE_DWELL"}, {""},
                {"FLYWHEEL_AUTOTUNE", "String"}, {"FLYWHEEL_ACCEL_PER_VOLT"}, {"FLYWHEEL_KV"}, {"FLYWHEEL_KS"}, {"FLYWHEEL_FRICTION_F0"}, {"FLYWHEEL_FRICTION_F1"}, {"FLYWHEEL_FRICTION_F2"}, {"FLYWHEEL_SOFTNESS"}, {"FLYWHEEL_KP_FAR"}, {"FLYWHEEL_KP_CLOSE"}, {"FLYWHEEL_KD"}, {"FLYWHEEL_SHOT_TUNE", "String"}, {""},
                {"TURRET_TICKS_PER_DEGREE"}, {"TURRET_AIM_DIRECTION"}, {"TURRET_ENCODER_SIGN"}, {"TURRET_CALIBRATION", "String"}, {"TURRET_ABSOLUTE_FRONT_VOLTS"}, {"TURRET_ABSOLUTE_SIGN"}, {""},
                {"TURRET_GAIN"}, {"TURRET_KINETIC_FRICTION"}, {"TURRET_BREAKAWAY_FRICTION"}, {"TURRET_KP_FAR"}, {"TURRET_KP_CLOSE"}, {"TURRET_KI_FAR"}, {"TURRET_KI_CLOSE"}, {"TURRET_KD_FAR"}, {"TURRET_KD_CLOSE"}, {"TURRET_K_HOLD_VOLTS"}, {"TURRET_FRICTION_DEADBAND_DEGREES"}, {"TURRET_MAX_I"}, {"TURRET_STRIBECK_DEGREES_PER_SECOND"}, {"TURRET_PULSE_OVER_BREAKAWAY_VOLTS"}, {"TURRET_PULSE_WAIT_SECONDS"}, {"TURRET_PULSE_ZONE_DEGREES"}, {"TURRET_FRICTION_RAMP_DEGREES_PER_SECOND"}, {"TURRET_RATE_FEEDFORWARD_SCALE"}, {"TURRET_AUTOTUNE", "String"}, {"TUNE_LOOP_SHT", "String"}, {""},
                {"DRIVE_FORWARD_KS"}, {"DRIVE_FORWARD_KV"}, {"DRIVE_FORWARD_KA"}, {"DRIVE_FORWARD_MAX_ACCEL"}, {"DRIVE_FORWARD_MAX_DECEL"}, {"DRIVE_FORWARD_BANDWIDTH"},
                {"DRIVE_STRAFE_KS"}, {"DRIVE_STRAFE_KV"}, {"DRIVE_STRAFE_KA"}, {"DRIVE_STRAFE_MAX_ACCEL"}, {"DRIVE_STRAFE_MAX_DECEL"}, {"DRIVE_STRAFE_BANDWIDTH"},
                {"DRIVE_TURN_KS"}, {"DRIVE_TURN_KV"}, {"DRIVE_TURN_KA"}, {"DRIVE_TURN_MAX_ACCEL"}, {"DRIVE_TURN_MAX_DECEL"}, {"DRIVE_TURN_BANDWIDTH"}, {"DRIVE_AUTOTUNE", "String"}, {""},
                {"LOOP_TIME_P95_MS"}, {"FLYWHEEL_VIBRATION_RMS"}, {"TURRET_VIBRATION_RMS"}
        };

        StringBuilder b = new StringBuilder();
        b.append("package org.firstinspires.ftc.teamcode.Constants;\n\n");
        b.append("//generated every build, don't edit\n");
        b.append("public class TunedConstants {\n\n");
        for (String[] line : layout) {
            if (line[0].isEmpty()) {
                b.append('\n');
                continue;
            }
            String type = line.length > 1 ? line[1] : "double";
            String value = values.get(line[0]);
            if ("NaN".equals(value)) value = "Double.NaN";
            b.append("    public static ").append(type).append(' ').append(line[0]).append(" = ").append(value).append(";\n");
        }
        b.append("}\n");
        return b.toString();
    }

    String reportText(List<Session> sessions) {

        StringBuilder b = new StringBuilder("# Tuning report\n\nFrom TunerTeleOp sessions:");
        for (Session s : sessions) b.append(' ').append(s.name).append(String.format(Locale.US, " (%d rows)", s.rows));
        b.append("\n\nWritten into `TeamCode/.../Constants/TunedConstants.java`. The flywheel model, gains and shot table come from the two-motor flywheel tuners, the turret model from the Turret Autotuner.\n\n");
        for (String line : report) b.append(line).append('\n');
        return b.toString();
    }

    static boolean writeIfChanged(File file, String content) throws IOException {

        byte[] bytes = content.getBytes(StandardCharsets.UTF_8);
        if (file.isFile() && Arrays.equals(Files.readAllBytes(file.toPath()), bytes)) return false;
        File parent = file.getAbsoluteFile().getParentFile();
        if (parent != null) parent.mkdirs();
        Files.write(file.toPath(), bytes);
        return true;
    }

    static String fmt(double v) {

        if (Double.isNaN(v)) return "Double.NaN";
        if (v == Math.rint(v) && Math.abs(v) < 1e9) return String.format(Locale.US, "%.0f", v);
        String s = String.format(Locale.US, "%.6g", v);
        if (s.contains("e")) return s;
        s = s.contains(".") ? s.replaceAll("0+$", "").replaceAll("\\.$", "") : s;
        return s;
    }

    static double round(double v, int digits) {

        double scale = Math.pow(10, digits);
        return Math.round(v * scale) / scale;
    }

    static double clamp(double v, double lo, double hi) {
        return Math.max(lo, Math.min(hi, v));
    }

    static double parse(String s) {

        try {
            return s == null ? Double.NaN : Double.parseDouble(s);
        } catch (NumberFormatException e) {
            return Double.NaN;
        }
    }

    static boolean finite(double v) {
        return !Double.isNaN(v) && !Double.isInfinite(v);
    }
}
