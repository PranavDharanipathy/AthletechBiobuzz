package org.firstinspires.ftc.teamcode.Utility;

//when each hub's counts were really read (HubReads writes it). NaN: nobody dated them, stamp them yourself
public final class CountStamps {

    private static final int HUBS = 4;
    private static final String[] hubs = new String[HUBS];
    private static final double[] times = new double[HUBS];
    private static int size;

    private CountStamps() {}

    public static void clear() {
        size = 0;
    }

    public static void put(String hub, double time) {

        int k = 0;
        while (k < size && !hubs[k].equals(hub)) k++;
        if (k == HUBS) return;
        if (k == size) hubs[size++] = hub;
        times[k] = time;
    }

    public static double of(String hub) {

        for (int k = 0; k < size; k++) if (hubs[k].equals(hub)) return times[k];
        return Double.NaN;
    }
}
