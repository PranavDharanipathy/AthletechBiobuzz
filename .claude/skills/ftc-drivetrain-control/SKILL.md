---
name: ftc-drivetrain-control
description: Design, implement, calibrate, and test FTC tank, mecanum, or other documented drivetrain control systems.
when_to_use: drive feel, pose hold, mecanum math, drive PID/FF, slip, pushing
---

# FTC drivetrain control

**In this repo:** `Systems/Drivetrain/Drivetrain` + `DriveController` (pose hold), `Constants/DrivetrainConstants`; Drivetrain Autotuner.

## First establish the actual chassis
Ask for wheel type/layout, wheel diameter, gear ratio, motor model, encoder type, track width or wheel geometry, mass, center of gravity, and available odometry sensors. Do not assume mecanum.

## Coordinate contract
Write down:
- Robot frame: forward, left/right, and positive rotation convention.
- Field frame: axis directions and heading zero.
- Encoder sign convention.
- Units used at every interface.
- Whether heading is radians or degrees.

## Control development
1. Verify each motor direction independently.
2. Verify encoder signs and counts per revolution.
3. Measure effective wheel circumference and gear ratio.
4. Implement open-loop low-speed control for wiring validation.
5. Add velocity control only when measurements support it.
6. Add acceleration limits and motion profiles if useful.
7. Calibrate forward, strafe (if applicable), and rotation separately.
8. Measure repeatability in both directions and under realistic battery conditions.

## Mecanum-specific notes
Use a documented wheel ordering and derive the mixing equations for that ordering. Account for wheel roller orientation and signs. Expect lateral motion to be less accurate than forward motion on many surfaces; measure rather than assume a fixed correction.

## Testing
Use repeatable marked-distance tests, rotations, and combined motions. Log target and measured encoder/pose values, battery voltage, timestamps, and surface. Report mean error and spread over multiple trials.

## Guardrails
Do not tune high-speed motion before low-speed direction and stopping behavior are verified. Do not treat encoder distance as true ground displacement when wheel slip is present.
