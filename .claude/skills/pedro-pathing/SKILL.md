---
name: pedro-pathing
description: Pedro Pathing 3 as used in this repo - Follower/Foresight/MecanumConfig, Paths.line/curve, heading interpolation, follow/holdEnd, constraints, tuning order. Use for auto paths or follower tuning. Warns off Pedro 2 API (FollowerBuilder, followPath, isBusy).
paths:
  - "**/Autonomous/**"
  - "**/Constants/**"
  - "docs/autos/**"
---

# Pedro Pathing 3 (this repo)

Most online Pedro examples (and ncssm-robotics' skill this replaces) are **Pedro 2**: `FollowerBuilder`, `PinpointConstants`,
`setStartingPose`, `followPath`, `isBusy`, `BezierLine`, `setTeleOpMovementVectors`, `com.pedropathing:ftc`. **None of that
exists here.** Never add `com.pedropathing:ftc` (Pedro 2, mixes core 2.x/3.x).

## The API here (copy from these files, not from memory)
- `Constants/DrivetrainConstants.java`: `MecanumConfig`, `PinpointConfig`, `ForesightConfig` (the follower's controllers:
  piecewise translational P, coast/brake FF, heading P, brake coefficients, max velocities, natural decel), `createFollower(hardwareMap)`.
- `Autonomous/AutoSubsystems/Drive.java`: `Drive.line(from, to)` = `Paths.line(from, to).linear(from, to)` (linear heading);
  `Drive.curve(from, {x1,y1,x2,y2}, to)` = cubic Bezier; `Drive.chain(...)` = `Paths.path(parts)` (no stop between);
  `Drive.slow(path, ips)` = `path.with(foresightConfig.maxPathSpeed.at(ips))`; `drive.follow(path)` = Ivy `PedroCommands.follow`
  with timeout + arrive-and-still completion (`AUTO_ARRIVE_*`, `AUTO_STILL_*`).
- Follower: `update()` once per loop (before `drivetrain.update()`), `follow(path)`, `holdEnd.set(true)`, `pose()`, `velocity()`,
  `atParametricEnd()`, `hold(pose)`, `manual(f, l, turn)`. Pose: `com.pedropathing.math.Pose`, `x() y() heading()` (radians).
- Poses: `FieldConstants` turret frame = Pedro visualizer BIOBUZZ field, inches 0..144, no mirroring. `docs/AUTOS.md`, `docs/autos/*.pp`.
- Check paths: `python tools/auto_clearance.py`, `tools/check_auto_path.py`.

## Concepts (version independent)
- Heading: linear (blend start->end), constant, tangential. Turning while translating costs traction; big turns on short
  paths overshoot.
- The follower's error budget: translational + heading + drive-vector; it can't beat traction or the ~170 ms command->motion
  delay measured on this drive. Arrive tolerances must exceed the pose noise (still reading flickers ~1 in/s).
- Tuning order: localizer first (pods, directions, offsets) -> max velocities -> natural deceleration -> translational ->
  heading -> brake/drive. Pedro's `tuning` autotune (`com.pedropathing.tuning.autotune.*`) fills ForesightConfig; re-run after
  any mass/wheel change. Fresh battery (>12.5 V) for every tuning run; judge only data above 10 V.
- Voltage: low battery = less accel = longer decel = overshoot. Note the battery with every path test.
