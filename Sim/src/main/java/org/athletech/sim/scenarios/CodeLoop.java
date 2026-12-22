package org.athletech.sim.scenarios;

import org.athletech.sim.config.MeasuredPlant;
import org.athletech.sim.config.RobotParams;
import org.athletech.sim.utility.Args;

import java.util.Random;

final class CodeLoop {

    //median and lognormal spread as the logs show, plus the rare long loop
    static final double SPREAD = MeasuredPlant.get("loop.spread"), STALL_PROBABILITY = MeasuredPlant.get("loop.stallProbability"), STALL_MIN = MeasuredPlant.get("loop.stallMin"), STALL_MAX = MeasuredPlant.get("loop.stallMax");

    final double meanSeconds, jitter;
    private final Random rnd;

    CodeLoop(double meanSeconds, double jitter, long seed) {

        this.meanSeconds = meanSeconds;
        this.jitter = Math.max(0, Math.min(0.9, jitter));
        rnd = new Random(seed);
    }

    double next() {

        if (jitter <= 0) return meanSeconds;
        double stall = rnd.nextDouble(), size = rnd.nextDouble();
        if (stall < STALL_PROBABILITY) return STALL_MIN + size * (STALL_MAX - STALL_MIN);
        return Math.max(0.4 * meanSeconds, Math.min(3.5 * meanSeconds, meanSeconds * Math.exp(jitter * rnd.nextGaussian())));
    }

    static CodeLoop from(Args args, RobotParams rp, long seed) {

        double ms = args != null && args.has("loop-ms") ? args.num("loop-ms", 1000 * MeasuredPlant.get("loop.median")) : 1000 * MeasuredPlant.get("loop.median");
        double jitter = args != null ? args.num("loop-jitter", SPREAD) : SPREAD;
        return new CodeLoop(ms / 1000, jitter, seed);
    }

    String describe() {
        return String.format(java.util.Locale.ROOT, "%.0f ms median, %.0f%% spread", 1000 * meanSeconds, 100 * jitter);
    }
}
