---
name: prediction-estimation
description: State estimation and prediction for FTC - observers, Kalman/complementary/alpha-beta filters, latency compensation, sensor fusion (odometry + vision), shot/motion prediction and Monte Carlo. Use when fusing sensors, compensating lag, predicting where something will be, or estimating an unmeasured state (speed, load, contact).
when_to_use: "predict", "observer", "Kalman", "fuse", "latency", "lead", "where will", "estimate", relocalization from vision, moving shots.
---

# Prediction and estimation

## Rules
1. **Model + measurement beats either alone.** Predict with the command and a plant model each loop; correct with the sensor:
   x += f(x, u)*dt; x += L*(z - h(x)). Pick L from noise ratio (Kalman) or by bandwidth (observer poles 2-5x the control loop's).
2. **Carry late measurements to now.** A reading taken at t - d is compared with the state at t - d (keep a short ring buffer of
   predicted states / commands), then the correction is propagated forward. The flywheel observer does this for the hub's 50 ms
   count read ~35 ms late; vision does it with Limelight latency (`limelight` skill).
3. **Gate outliers before fusing**: innovation > 3 sigma (or physically impossible: faster than the robot moves) -> reject, count.
   Repeated rejections = model wrong or sensor broken -> flag, don't silently diverge.
4. **Disturbance as a state**: estimate load/friction/contact as an extra state (flywheel load = ball contact detection; turret
   friction trim learned from pulses). Lets FF cancel it.
5. **Complementary filter** when two sensors split by frequency: gyro (fast, drifts) + absolute (slow, noisy):
   y = a*(y + gyro*dt) + (1-a)*abs, a = tau/(tau+dt).
6. **alpha-beta** for position+velocity from position only (cheap Kalman steady state). Velocity from raw differences is noise.
7. **Pose fusion**: odometry is smooth and drifts; vision is absolute and jumpy. Fuse only while still or slow (repo: relocalize
   when still via `SoftPoseLocalizer` offset; never Pinpoint `setPosition`, MISTAKES M15). Blend offsets over a few loops rather
   than jumping if a controller is active (turret aim re-pick on jumps > 90 deg exists for this).
8. **Moving shots**: solve with robot velocity at the release time (now + feed delay + flight), not at now. `ShotSolver`/`BallFlight`
   do this (drag, backspin). Lead the turret by the aim rate (`TURRET_RATE_FEEDFORWARD_SCALE`).
9. **Monte Carlo for decisions**: sample the error distributions (pose, speed, aim, loop timing) to get make probability, not one
   nominal shot (`Sim predict`: `ShotPredictor`, `DriveTimePredictor`). Use measured distributions from the profile DB, label placeholders.
10. **Validate on logs**: replay recorded inputs through the estimator offline and compare with what happened (video marks,
    later measurements). An estimator never checked on real data is a guess.

## Repo pointers
`Systems/Flywheel/FlywheelObserver` (FLYWHEEL.md), `Shooter` aim + `TurretRoute`, `Utility/SoftPoseLocalizer`, `PoseGuard`,
`Sim/.../predict/` (AimSolver, ShotPredictor, DriveTimePredictor, LoopControlSim), `Sim/.../undeterminables/` (error distributions,
odometry drift). Latency numbers: `loop-timing-dt`.
