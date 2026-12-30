package org.firstinspires.ftc.teamcode.Utility;

import com.qualcomm.hardware.lynx.LynxModule;
import com.qualcomm.robotcore.hardware.HardwareDevice;
import com.qualcomm.robotcore.hardware.HardwareMap;

//the bulk read a loop does anyway, done right after the clear and dated. Only for hubs somebody wants dated
public final class HubReads {

    private static final int HUBS = 4;
    private static final LynxModule[] hubs = new LynxModule[HUBS];
    private static final String[] names = new String[HUBS];
    private static int size;

    private HubReads() {}

    public static void begin() {

        size = 0;
        CountStamps.clear();
    }

    //the name of the device's hub for CountStamps, null if it can't be told
    public static String want(HardwareMap hardwareMap, HardwareDevice device) {

        String at = device.getConnectionInfo();
        if (at == null) return null;
        for (LynxModule hub : hardwareMap.getAll(LynxModule.class)) {
            String info = hub.getConnectionInfo();
            if (info == null || !at.startsWith(info + ";")) continue;
            if (slot(hub) < 0 && size < HUBS) {
                hubs[size] = hub;
                names[size++] = info;
            }
            return info;
        }
        return null;
    }

    public static void refresh(LynxModule hub) {

        int k = slot(hub);
        if (k < 0 || hub.getBulkCachingMode() != LynxModule.BulkCachingMode.MANUAL) {
            clear(hub);
            return;
        }
        CountStamps.put(names[k], Double.NaN);
        double before = Clock.seconds();
        LynxModule.BulkData data = hub.getBulkData(); //clears by itself
        if (data != null && !data.isFake()) CountStamps.put(names[k], 0.5 * (before + Clock.seconds()));
    }

    public static void clear(LynxModule hub) {

        int k = slot(hub);
        if (k >= 0) CountStamps.put(names[k], Double.NaN);
        hub.clearBulkCache();
    }

    private static int slot(LynxModule hub) {

        for (int k = 0; k < size; k++) if (hubs[k] == hub) return k;
        return -1;
    }
}
