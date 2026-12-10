package org.firstinspires.ftc.teamcode.Tuners.Load;

import org.firstinspires.ftc.teamcode.Utility.Recording.Recorder;

public interface LoadPart {

    void start();

    void update();

    void stop();

    String status();

    default void record(Recorder r) {}
}
