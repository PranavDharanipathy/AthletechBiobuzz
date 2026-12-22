---
name: ftc-diagnostics
description: Diagnose FTC robot faults from logs, telemetry, sensor data, symptoms, wiring records, and controlled experiments.
when_to_use: robot misbehaved, fault, 'why did it', disconnects, strange telemetry
---

# FTC diagnostics

**In this repo:** Power first (MISTAKES M8): `log-power-analysis`; logs: LOGS.md, `tools/robot_log.py`, MATCH_REVIEW.md.

## Triage
Classify the fault: power, wiring, configuration, firmware/SDK, software lifecycle, control, sensor, mechanical, thermal, communication, or field interaction.

## Evidence first
Ask for exact symptoms, reproduction steps, Robot Controller/Driver Station logs, telemetry, SDK version, hardware map, recent changes, battery condition, and photos/measurements where useful.

## Isolation
Change one variable at a time. Compare a known-good baseline. Avoid replacing multiple components simultaneously because that destroys diagnostic information.

## Common signal checks
- Commanded motor output versus measured encoder velocity.
- Encoder counts versus expected travel.
- IMU heading versus known rotation.
- Sensor timestamps and stale-data age.
- Battery voltage under load.
- Loop timing and missed deadlines.
- State-machine state and timeout reason.

## Root-cause report
Provide symptom, evidence, candidate causes ranked by evidence (not intuition), discriminating test, result, root cause confidence, corrective action, and regression test.

## Safety
Do not recommend bypassing protections or repeatedly energizing a suspected short, jam, overheated motor, or damaged battery.
