# MAIN_FINDINGS.md: every Robot Gate finding on main, marked by hand

`python -I tools/robot_gate.py checks --all` on main at cce3414 plus the gate (2026-12-11): 11 findings, safety_lint 0.
Marked by reading the code each one names. Real = something a person should fix or decide; false alarm = the code is right.

| # | Check | Where | Finding | Mark | Why |
|---|---|---|---|---|---|
| 1 | names/unknown_name | Constants/TurretConstants.java:61 | "turretAbsolute" not in the robot config | false alarm | read with `tryGet` (optional); the absolute encoder isn't wired (TURRET_ABSOLUTE_SIGN 0). Add it to the config once wired |
| 2 | names/blank | Testing/EncoderTesting.java:17 | DEVICE_NAME is "" | false alarm | a @Config test OpMode: the name is typed in Dashboard before INIT |
| 3 | names/blank | Testing/Spin2Servos.java:12 | SERVO1_DEVICE_NAME is "" | false alarm | same, by design |
| 4 | names/blank | Testing/Spin2Servos.java:13 | SERVO2_DEVICE_NAME is "" | false alarm | same, by design |
| 5 | signs/defined_twice | Constants/DrivetrainConstants.java | drive directions set in 5 files | real | they agree today (lf F, rf R, lb F, rb R), but 4 copies can drift apart again, as they did b174773..8bd52e9 |
| 6 | drift/disagree | Constants/FlywheelConstants.java:11 | FLYWHEEL_VOLTAGE_SAMPLE_PERIOD 0.026 vs generated 0.02 | real | Flywheel.java builds its VoltageCompensator from the hand-kept 0.026, not the measured 0.02 |
| 7 | keys/silent_toggle | Systems/Drivetrain/Drivetrain.java:89 | gamepad 1 back toggles pose hold, nothing shows it | real | no telemetry line, rumble or light carries holdEnabled |
| 8 | keys/two_jobs | Systems/Shooter.java:129 | gamepad 1 Y: re-arm after a cutoff, else lock/unlock the turret | real | 2 jobs on 1 button; the TeleOp's turret line does tell the driver which one Y does now |
| 9 | keys/silent_toggle | Systems/Shooter.java:126 | gamepad 2 right bumper toggles auto aim, nothing shows it | real | only logged (Recorder, RobotRecording); League Meet 1 lost 99 s of auto aim this way |
| 10 | tools/missing_import | tools/AutoPathGeometryCheck.java:3 | imports deleted AutoPathRoutes | real | broken since 08b6ee5 |
| 11 | tools/missing_import | tools/AutoPathGeometryCheck.java:4 | imports deleted AutoPathConstants | real | same tool, same cause |

Real 7, false alarms 4 (3 are by-design blank Dashboard names, 1 an optional device). None changes robot behaviour by itself;
the fixes are Pranav's calls (CLAUDE.md: ask before a hardware-affecting change).
