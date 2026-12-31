package org.firstinspires.ftc.teamcode.Utility.Hardware;

//the last current anyone read, never a read of its own. NaN / -1 = none yet
public interface ObservedCurrent {

    double getObservedCurrentAmps();

    long getObservedCurrentNs();
}
