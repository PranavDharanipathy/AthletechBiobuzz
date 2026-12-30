package org.firstinspires.ftc.teamcode.Utility;

import com.qualcomm.robotcore.hardware.HardwareDevice;
import com.qualcomm.robotcore.hardware.HardwareMap;
import com.qualcomm.robotcore.hardware.VoltageSensor;

public final class HubVoltage {

    private HubVoltage() {}

    public static VoltageSensor forDevice(HardwareMap hardwareMap, HardwareDevice device) {

        final String deviceInfo = device.getConnectionInfo();
        
        VoltageSensor first = null;

        for (VoltageSensor sensor : hardwareMap.voltageSensor) {

            if (first == null) first = sensor;
            String hubInfo = sensor.getConnectionInfo();
            if (deviceInfo != null && hubInfo != null && deviceInfo.startsWith(hubInfo + ";")) return sensor;
        }

        return first;
    }

    //both encoders' hubs get their counts dated (HubReads); the first one's name for CountStamps. On two hubs the reads are a
    //steady few ms apart, which is only a steady offset in the second count
    public static String datedHub(HardwareMap hardwareMap, HardwareDevice first, HardwareDevice second) {

        HubReads.begin();
        HubReads.want(hardwareMap, second);
        return HubReads.want(hardwareMap, first);
    }
}
