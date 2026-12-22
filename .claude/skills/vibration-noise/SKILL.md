---
name: vibration-noise
description: Vibration- and noise-driven inaccuracy - IMU/odometry pod vibration, encoder quantization, aliasing at a 33 Hz loop, sensor noise vs filtering lag, mechanical fixes vs software filters. Use when a sensor reading is noisy/jittery, drift appears when a mechanism runs, or choosing a filter.
when_to_use: jitter, noisy sensor, flicker, drift when the flywheel/intake runs, IMU drift, "filter", aliasing, holding shake.
---

# Vibration and noise

## Facts
- Loop ~33 Hz -> Nyquist ~16 Hz. Flywheel (thousands of rpm), intake and drive gear mesh vibrate far above that: in a 33 Hz
  log they show up **aliased** as slow wander, not as fast noise. Software can't un-alias after sampling.
- Sensors that sample internally fast (Pinpoint ~1.5 kHz with its own IMU) filter before you read: their noise is mostly
  mechanical (pod lift, slip, flex), not electrical.
- Encoders: quantization = 1 count. Speed from counts over 1 loop = count/dt steps (turret 44.44 ticks/deg -> fine; hub velocity
  is a 50 ms window read late). Differentiating twice for accel is useless without a model (use an observer).
- Measured stillness flicker: pose speed reads ~1 in/s at rest (why `AUTO_STILL_INCHES_PER_SECOND` is 2.5, not 1).

## Workflow
1. **Characterize before filtering:** log the signal still, with each mechanism on alone (flywheel only, intake only, drive).
   `python -I .claude/skills/vibration-noise/scripts/signal_stats.py noise run.csv --t time.t --y <col>` -> noise std,
   spectrum peaks, Nyquist. If noise appears only with a mechanism on, it's vibration: fix mounting first.
2. **Mechanical first:** rigid sensor mounts, pods spring-loaded flat, isolate IMU/hub from the flywheel plate (foam/rubber
   grommets), tighten belts, balance the flywheel. A filter adds lag; a fix doesn't.
3. **Pick the filter by the lag you can afford:** EMA delay ~ 1/(2 pi fc). `signal_stats.py filter --fc 5 --dt 0.03` prints
   alpha, gain and delay. Inside a control loop every ms of filter lag costs phase (see `loop-timing-dt`).
4. **Prefer model-based estimates over blind filters** when the physics is known: an observer/Kalman (`prediction-estimation`)
   uses the command to predict and the sensor to correct, less lag for the same smoothing (the flywheel observer does this).
5. **Deadbands are filters too:** a deadband around zero error stops holding shake (turret friction deadband, pulse hold) but
   sets a floor on accuracy. Size it from the measured noise std (2-3 sigma), not by feel.
6. **Median-of-3 / outlier gates** for spiky signals (distance sensors, vision): reject before averaging.
7. **Recompute filter alpha from measured dt** each loop.

## Signs it's vibration, not control
- Error spectrum peak that moves with flywheel speed; error that grows only while shooting; IMU heading drift only when the
  intake runs; odometry drift heading-dependent after hits (pod lifted).
