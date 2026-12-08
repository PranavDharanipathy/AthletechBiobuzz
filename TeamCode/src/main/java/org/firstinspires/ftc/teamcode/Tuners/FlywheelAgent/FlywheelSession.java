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
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.OutputStreamWriter;
import java.io.Writer;
import java.nio.charset.Charset;
import java.text.SimpleDateFormat;
import java.util.Date;
import java.util.List;
import java.util.Locale;

public final class FlywheelSession {

    public static final File ROOT = new File(AppUtil.ROBOT_DATA_DIR, "FlywheelAgent");
    public static final File LATEST_PLANT = new File(ROOT, "latest-plant.properties");
    private static final double SYNC_SECONDS = 10;

    public final File folder;
    public final Recorder recorder;
    private double nextSync = Double.NEGATIVE_INFINITY;

    public FlywheelSession(String opMode, String kind, Object root) {

        folder = new File(new File(ROOT, kind), new SimpleDateFormat("yyyyMMdd-HHmmss", Locale.US).format(new Date()));
        TemporalLog.open(opMode);
        TemporalLog.watch(root, kind, FlywheelConstants.class, ShooterConstants.class, IntakeConstants.class, MatchLoadConstants.class, TunedConstants.class);
        TemporalLog.mark("phase.init", 0);
        recorder = RobotRecording.open(opMode);
        RobotRecording.loop(recorder);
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

    public String save(FlywheelPlant plant, List<String> lines, String result) {

        try {
            plant.save(new File(folder, "plant.properties"));
            if (plant.source.equals("identified")) plant.save(LATEST_PLANT);
            write(new File(folder, "decisions.txt"), join(lines));
            if (result != null) write(new File(folder, "result.properties"), result);
            return "saved " + folder.getPath();
        }
        catch (IOException e) {
            return "couldn't save: " + e.getMessage();
        }
    }

    public void close() {

        TemporalLog.mark("phase.stop", 0);
        recorder.sample();
        recorder.close();
        TemporalLog.close();
    }

    private static String join(List<String> lines) {

        StringBuilder b = new StringBuilder();
        for (String s : lines) b.append(s).append('\n');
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
