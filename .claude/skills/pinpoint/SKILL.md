---
name: pinpoint
description: goBILDA Pinpoint odometry computer in this repo - pod offsets/directions, PinpointConfig (Pedro 3), status/LED faults, reset timing, why setPosition is banned (SoftPoseLocalizer), drift and pod troubleshooting.
paths:
  - "**/DrivetrainConstants*"
  - "**/SoftPoseLocalizer*"
  - "**/PoseGuard*"
---

# goBILDA Pinpoint (this repo)

Adapted from ncssm-robotics/ftc-claude `pinpoint` (MIT). Their config examples are Pedro 2 (`PinpointConstants`,
`FollowerBuilder`); this repo is Pedro 3, and they recommend `setPosition`, which this repo bans.

## This repo
- Config: `Constants/DrivetrainConstants.localizerConfig` = `new PinpointConfig(c -> {...})`: 4-bar pods, xPodOffset -3.31 in,
  yPodOffset -6.55 in, x FORWARD, y **REVERSED** (WIPTests read stick-right as left, and turns showed 2 x 6.55 x omega sideways).
- `createFollower` wraps `PinpointLocalizer` in `Utility/SoftPoseLocalizer`: pose writes move a software offset.
  **Never call `setPosition` on the Pinpoint** (it let one axis snap back; MISTAKES M15). `PoseGuard` reads every write back.
- Pod offsets can be fitted from turns in place: `tools/tune_loop.py ... --pods` (writes only with the user's OK).

## Facts that matter
- Pinpoint fuses its own IMU + 2 pods at ~1.5 kHz; the hub reads it over I2C (a read costs loop time; bulk caching
  doesn't cover I2C). Read once per loop (the follower does).
- Offsets: x pod offset = how far LEFT (+) / right (-) of the tracking center the forward pod is; y pod offset = how far
  FORWARD (+) / back (-) the strafe pod is. Sign wrong -> turning in place shows translation (the check above).
- Direction: push the robot forward, x must rise; push left, y must rise. Fix with the direction enum, not by negating in code.
- `resetPosAndIMU()` recalibrates the IMU: robot must be still ~0.25 s+. Do it at INIT only, never in a match loop.
- Status `READY` / `NOT_READY` / `CALIBRATING` / `FAULT_*` (no pods, IMU runaway, bad read). Log it; a fault means the pose
  is junk, stop trusting it (autos fault the watchdog, TeleOp should stop aiming off it).
- Brownout / ESD can reset the Pinpoint (pose -> 0,0,0). AutoHandoff already ignores an exact (0,0,0) and impossible jumps.
  Any new consumer must do the same.
- Drift sources: pod not spring-loaded flat (lifts on bumps), wheel slip under pods on hits, vibration on loose mounts
  (see `vibration-noise` skill), wrong offsets (heading-dependent error). Encoder resolution is never the limit.
