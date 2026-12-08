package org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent;

import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.Flywheel;
import org.firstinspires.ftc.teamcode.Utility.MathUtil;

import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.util.Locale;
import java.util.Properties;

public final class FlywheelPlant {

    public static final String[] KEYS = {"accel_per_volt", "kv", "ks", "coast_volts", "lag", "ball_drop", "contact_seconds", "ball_interval", "first_contact", "fit_rms", "samples"};

    public double accelPerVolt, kv, ks, ksSignWidth = 35, coastVolts, lag, ballDrop, contactSeconds, ballInterval, firstContact;
    public double fitRms = Double.NaN;
    public double samples;
    public String source = "constants";

    public static FlywheelPlant fromConstants() {

        FlywheelPlant p = new FlywheelPlant();
        p.accelPerVolt = FlywheelConstants.FLYWHEEL_ACCEL_PER_VOLT;
        p.kv = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.kv;
        p.ks = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.ks;
        p.ksSignWidth = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.ksSignWidth;
        p.coastVolts = FlywheelConstants.FLYWHEEL_COAST_VOLTS;
        p.lag = FlywheelConstants.FLYWHEEL_OBSERVER_LAG;
        p.ballDrop = 95;
        p.contactSeconds = FlywheelConstants.FLYWHEEL_CONTACT_SECONDS;
        p.ballInterval = FlywheelConstants.FLYWHEEL_BALL_INTERVAL_SECONDS;
        p.firstContact = FlywheelConstants.FLYWHEEL_FIRST_CONTACT_SECONDS;
        return p;
    }

    public double acceleration(double speed, double volts) {

        double net = volts - kv * speed - ks * MathUtil.smoothSign(speed, ksSignWidth);
        return accelPerVolt * Math.max(net, -coastVolts);
    }

    public void applyTo(Flywheel flywheel) {

        flywheel.observer.accelPerVolt = accelPerVolt;
        flywheel.observer.coastVolts = coastVolts;
        flywheel.observer.lag = lag;
        flywheel.observer.contactSeconds = contactSeconds;
    }

    public double get(String key) {

        if (key.equals("accel_per_volt")) return accelPerVolt;
        if (key.equals("kv")) return kv;
        if (key.equals("ks")) return ks;
        if (key.equals("coast_volts")) return coastVolts;
        if (key.equals("lag")) return lag;
        if (key.equals("ball_drop")) return ballDrop;
        if (key.equals("contact_seconds")) return contactSeconds;
        if (key.equals("ball_interval")) return ballInterval;
        if (key.equals("first_contact")) return firstContact;
        if (key.equals("fit_rms")) return fitRms;
        if (key.equals("samples")) return samples;
        return Double.NaN;
    }

    public void set(String key, double v) {

        if (!MathUtil.isFinite(v)) return;
        if (key.equals("accel_per_volt")) accelPerVolt = v;
        else if (key.equals("kv")) kv = v;
        else if (key.equals("ks")) ks = v;
        else if (key.equals("coast_volts")) coastVolts = v;
        else if (key.equals("lag")) lag = v;
        else if (key.equals("ball_drop")) ballDrop = v;
        else if (key.equals("contact_seconds")) contactSeconds = v;
        else if (key.equals("ball_interval")) ballInterval = v;
        else if (key.equals("first_contact")) firstContact = v;
        else if (key.equals("fit_rms")) fitRms = v;
        else if (key.equals("samples")) samples = v;
    }

    public void save(File file) throws IOException {

        Properties p = new Properties();
        for (String k : KEYS) p.setProperty(k, String.format(Locale.US, "%.6g", get(k)));
        p.setProperty("source", source);
        File dir = file.getParentFile();
        if (dir != null && !dir.isDirectory() && !dir.mkdirs()) throw new IOException("couldn't make " + dir);
        OutputStream out = new FileOutputStream(file);
        try {
            p.store(out, "flywheel plant");
        }
        finally {
            out.close();
        }
    }

    public static FlywheelPlant load(File file) {

        FlywheelPlant plant = fromConstants();
        if (file == null || !file.isFile()) return plant;
        Properties p = new Properties();
        try {
            InputStream in = new FileInputStream(file);
            try {
                p.load(in);
            }
            finally {
                in.close();
            }
        }
        catch (IOException e) {
            return plant;
        }
        for (String k : KEYS) {
            try {
                plant.set(k, Double.parseDouble(p.getProperty(k, "NaN")));
            }
            catch (NumberFormatException ignored) {
            }
        }
        plant.source = file.getPath();
        return plant;
    }

    public String describe() {
        return String.format(Locale.US, "accel %.0f/V, kv %.5f, ks %.2f V, coast %.2f V, lag %.3f s, ball drop %.0f, contact %.3f s, gap %.2f s (%s)", accelPerVolt, kv, ks, coastVolts, lag, ballDrop, contactSeconds, ballInterval, source);
    }
}
