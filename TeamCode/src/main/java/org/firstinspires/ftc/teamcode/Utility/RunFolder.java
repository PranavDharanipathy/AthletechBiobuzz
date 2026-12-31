package org.firstinspires.ftc.teamcode.Utility;

import org.firstinspires.ftc.robotcore.internal.system.AppUtil;

import java.io.File;
import java.text.ParseException;
import java.text.SimpleDateFormat;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Date;
import java.util.List;
import java.util.Locale;

//a tuner run's folder, always named after every run the code already uses: the build takes the newest name, and the hub's clock jumps (18 months ahead in 2026,
//1969 without a phone), so a clock set right would have hidden every new tune
public final class RunFolder {

    private RunFolder() {}

    public static File next(String tuner, String... used) {

        File dir = new File(AppUtil.ROBOT_DATA_DIR, tuner);
        List<String> names = new ArrayList<>(Arrays.asList(used));
        String[] folders = dir.list();
        if (folders != null) names.addAll(Arrays.asList(folders));
        String newest = "";
        for (String name : names) if (name != null && name.matches("\\d{8}-\\d{6}.*") && name.compareTo(newest) > 0) newest = name.substring(0, 15);
        SimpleDateFormat format = new SimpleDateFormat("yyyyMMdd-HHmmss", Locale.US);
        String now = format.format(new Date());
        if (now.compareTo(newest) > 0) return new File(dir, now);
        try {
            return new File(dir, format.format(new Date(format.parse(newest).getTime() + 1000)));
        }
        catch (ParseException e) {
            return new File(dir, now);
        }
    }
}
