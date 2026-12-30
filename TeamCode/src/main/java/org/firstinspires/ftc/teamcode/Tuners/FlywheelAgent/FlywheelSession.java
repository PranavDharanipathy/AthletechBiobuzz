package org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent;

import org.firstinspires.ftc.robotcore.internal.system.AppUtil;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Constants.IntakeConstants;
import org.firstinspires.ftc.teamcode.Constants.MatchLoadConstants;
import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Constants.TunedConstants;
import org.firstinspires.ftc.teamcode.Utility.Clock;
import org.firstinspires.ftc.teamcode.Utility.Recording.Recorder;
import org.firstinspires.ftc.teamcode.Utility.Recording.RobotRecording;
import org.firstinspires.ftc.teamcode.Utility.TemporalLog.TemporalLog;

import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStreamReader;
import java.io.OutputStreamWriter;
import java.io.Reader;
import java.io.Writer;
import java.nio.charset.Charset;
import java.text.ParseException;
import java.text.SimpleDateFormat;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Date;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Properties;

public final class FlywheelSession {

    public static final File ROOT = new File(AppUtil.ROBOT_DATA_DIR, "FlywheelAgent");
    //the newest valid wheel result, for the shot tuner and the manual tuner before a rebuild
    public static final File LATEST_WHEEL = new File(ROOT, "latest-wheel.properties");
    public static final String SHOOTER = "two_motor_1_2";
    private static final double SYNC_SECONDS = 10;

    public final File folder;
    public final Recorder recorder;
    private double nextSync = Double.NEGATIVE_INFINITY;

    public FlywheelSession(String opMode, String kind, Object root) {

        folder = new File(new File(ROOT, kind), nextName(new File(ROOT, kind)));
        TemporalLog.open(opMode);
        TemporalLog.watch(root, kind, FlywheelConstants.class, ShooterConstants.class, IntakeConstants.class, MatchLoadConstants.class, TunedConstants.class);
        TemporalLog.mark("phase.init", 0);
        recorder = RobotRecording.open(opMode);
        RobotRecording.loop(recorder);
    }

    //the hub's clock can jump back (it starts in 1969 without a phone), and the build only takes runs newer than the last one it used
    private static String nextName(File dir) {

        SimpleDateFormat format = new SimpleDateFormat("yyyyMMdd-HHmmss", Locale.US);
        List<String> names = new ArrayList<>();
        names.add(TunedConstants.FLYWHEEL_AUTOTUNE);
        names.add(TunedConstants.FLYWHEEL_SHOT_TUNE);
        Map<String, String> wheel = latestWheel();
        if (wheel != null) names.add(wheel.get("run"));
        String[] folders = dir.list();
        if (folders != null) names.addAll(Arrays.asList(folders));
        String newest = "";
        for (String name : names) if (name != null && name.matches("\\d{8}-\\d{6}") && name.compareTo(newest) > 0) newest = name;
        String now = format.format(new Date());
        if (now.compareTo(newest) > 0) return now;
        try {
            return format.format(new Date(format.parse(newest).getTime() + 1000));
        }
        catch (ParseException e) {
            return now;
        }
    }

    public void beginLoop() {

        TemporalLog.beginLoop();
        double now = Clock.seconds();
        if (now >= nextSync) {
            TemporalLog.mark("sync", now);
            Recorder.note("sync", "temporal log", now);
            nextSync = now + SYNC_SECONDS;
        }
    }

    public void endLoop() {

        recorder.sample();
        TemporalLog.endLoop();
    }

    public void mark(String what, double value) {

        TemporalLog.mark(what, value);
        Recorder.note("flywheel_agent", what, value);
    }

    //"" when saved, else what went wrong
    public String save(List<String> lines, Map<String, String> result) {

        try {
            StringBuilder b = new StringBuilder();
            for (String s : lines) b.append(s).append('\n');
            write(new File(folder, "decisions.txt"), b.toString());
            File part = new File(folder, "result.properties.part"), file = new File(folder, "result.properties");
            write(part, text(result));
            if (!part.renameTo(file) && !(file.delete() && part.renameTo(file))) throw new IOException("couldn't rename the result file");
            return "";
        }
        catch (IOException e) {
            return "couldn't save " + folder.getPath() + ": " + e.getMessage();
        }
    }

    public void close() {

        TemporalLog.mark("phase.stop", 0);
        recorder.sample();
        recorder.close();
        TemporalLog.close();
    }

    //false if it isn't a valid wheel result of this shooter, or couldn't be written
    public static boolean saveLatestWheel(Map<String, String> result) {

        if (!isValidWheel(result)) return false;
        File part = new File(ROOT, LATEST_WHEEL.getName() + ".part");
        try {
            write(part, text(result));
        }
        catch (IOException e) {
            return false;
        }
        //rename so a power cut can't leave half a file
        return part.renameTo(LATEST_WHEEL) || LATEST_WHEEL.delete() && part.renameTo(LATEST_WHEEL);
    }

    //null if there is none
    public static Map<String, String> latestWheel() {

        if (!LATEST_WHEEL.isFile()) return null;
        Properties p = new Properties();
        try {
            Reader r = new InputStreamReader(new FileInputStream(LATEST_WHEEL), Charset.forName("UTF-8"));
            try {
                p.load(r);
            }
            finally {
                r.close();
            }
        }
        catch (IOException e) {
            return null;
        }
        catch (IllegalArgumentException e) {
            return null;
        }
        Map<String, String> result = new LinkedHashMap<>();
        for (String key : p.stringPropertyNames()) result.put(key, p.getProperty(key));
        return isValidWheel(result) ? result : null;
    }

    private static boolean isValidWheel(Map<String, String> result) {
        return "true".equals(result.get("valid")) && "wheel".equals(result.get("kind")) && SHOOTER.equals(result.get("shooter"));
    }

    //plain key=value: Properties.store would escape the colons in the shot lists
    private static String text(Map<String, String> result) {

        StringBuilder b = new StringBuilder();
        for (Map.Entry<String, String> e : result.entrySet()) b.append(e.getKey()).append('=').append(e.getValue().replace('\\', '/').replace('\n', ' ').replace('\r', ' ')).append('\n');
        return b.toString();
    }

    private static void write(File file, String text) throws IOException {

        File dir = file.getParentFile();
        if (dir != null && !dir.isDirectory() && !dir.mkdirs()) throw new IOException("couldn't make " + dir);
        Writer w = new OutputStreamWriter(new FileOutputStream(file), Charset.forName("UTF-8"));
        try {
            w.write(text);
        }
        finally {
            w.close();
        }
    }
}
