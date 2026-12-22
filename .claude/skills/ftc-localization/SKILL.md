---
name: ftc-localization
description: Implement and diagnose FTC robot pose estimation using drive encoders, dead-wheel odometry, IMUs, and vision observations.
when_to_use: pose drift, odometry, Pinpoint, IMU, relocalization, vision pose fusion
---

# FTC localization and odometry

**In this repo:** `pinpoint`, `limelight`, `prediction-estimation` skills; `Utility/SoftPoseLocalizer`, `PoseGuard` (never Pinpoint setPosition).

## Define the pose
Use a single documented pose representation `(x, y, heading)` with explicit units and coordinate frame. State heading sign and zero direction.

## Sensor model
Document each sensor's frame, mounting position/orientation, units, update rate, bias, resolution, and failure modes. For dead wheels, record wheel diameter, ticks per revolution, gear ratio, offsets from robot center, and encoder direction.

## Implementation workflow
1. Validate raw sensor readings before fusion.
2. Check IMU orientation and heading sign with manual rotations.
3. Check encoder signs with measured robot movement.
4. Calibrate odometry geometry using several known motions.
5. Compare estimated pose with independently measured ground truth.
6. Add vision corrections only after camera calibration and transform conventions are verified.
7. Track confidence/validity; reject stale or implausible observations.
8. Log raw sensors and estimated pose for replay and diagnosis.

## Diagnostics
Separate systematic scale error, heading drift, lateral slip, wheel lift, timing mismatch, and incorrect coordinate transforms. Do not mask a bad calibration with arbitrary constants.

## Output
Provide calibration procedure, parameter table, test route, ground-truth method, error plots/table, and known limitations.
