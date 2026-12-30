package org.athletech.sim.config;

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.Paths;
import java.sql.SQLException;
import java.util.LinkedHashMap;
import java.util.Map;

//the robot as measured (Sim/data/sudoxe_plant.properties): every sim starts from it
public final class MeasuredPlant {

    private static final String NAME = "sudoxe_plant.properties";
    private static final Map<String, Double> VALUES = new LinkedHashMap<>();
    private static final Map<String, String> FROM = new LinkedHashMap<>();

    static {
        load();
    }

    private MeasuredPlant() {}

    private static void load() {

        Path file = null;
        for (String dir : new String[] {"data", "Sim/data", "../Sim/data"}) {
            Path p = Paths.get(dir, NAME);
            if (file == null && Files.isRegularFile(p)) file = p;
        }
        if (file == null) throw new IllegalStateException("Sim/data/" + NAME + " not found from " + Paths.get("").toAbsolutePath());
        try {
            for (String line : Files.readAllLines(file, StandardCharsets.UTF_8)) {
                String s = line.trim();
                if (s.isEmpty() || s.startsWith("#")) continue;
                int eq = s.indexOf('='), bar = s.indexOf('|');
                String key = s.substring(0, eq).trim();
                VALUES.put(key, Double.parseDouble(s.substring(eq + 1, bar < 0 ? s.length() : bar).trim()));
                FROM.put(key, bar < 0 ? "" : s.substring(bar + 1).trim());
            }
        }
        catch (IOException e) {
            throw new IllegalStateException("can't read " + file, e);
        }
    }

    public static double get(String key) {

        Double v = VALUES.get(key);
        if (v == null) throw new IllegalArgumentException(NAME + " has no " + key);
        return v;
    }

    //"db." = measured on the robot, "cad." = from the CAD
    public static java.util.List<String> profileKeys(String prefix) {

        java.util.List<String> keys = new java.util.ArrayList<>();
        for (String key : VALUES.keySet()) if (key.startsWith(prefix)) keys.add(key.substring(prefix.length()));
        return keys;
    }

    //every "db.<profile key>" into a profile as measured, every "cad.<profile key>" as manual. A db one whose note says "not measured"
    //goes in as manual too, over the old robot's measurement
    public static int writeTo(ProfileDb db, boolean force) throws SQLException {

        int n = 0;
        for (Map.Entry<String, Double> e : VALUES.entrySet()) {
            boolean cad = e.getKey().startsWith("cad.");
            if (!cad && !e.getKey().startsWith("db.")) continue;
            String key = e.getKey().substring(cad ? 4 : 3);
            boolean guess = !cad && FROM.get(e.getKey()).contains("not measured");
            long source = db.addSource(cad || guess ? SourceKind.MANUAL : SourceKind.MEASURED, "Sim/data/" + NAME, FROM.get(e.getKey()));
            ProfileDb.Write w = db.setParam(key, e.getValue(), null, null, source, force || guess);
            if (w == ProfileDb.Write.UNKNOWN) throw new IllegalStateException(NAME + ": the Catalog has no " + key);
            if (w == ProfileDb.Write.WRITTEN) n++;
        }
        return n;
    }
}
