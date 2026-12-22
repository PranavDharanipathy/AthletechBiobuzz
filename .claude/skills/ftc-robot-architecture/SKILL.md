---
name: ftc-robot-architecture
description: Design modular, understandable FTC robot software with clear subsystem ownership, commands, state machines, and hardware abstraction.
when_to_use: structuring subsystems, commands, state machines, where code goes
---

# FTC robot architecture

**In this repo:** ARCHITECTURE.md; one `NextRobot` (`Systems/AthletechRobot`), NextFTC v2 + Ivy.

## Goals
Create code that students can understand, test, tune, and safely modify under competition pressure.

## Recommended layers
- `config`: hardware names, dimensions, calibration, constants, feature flags.
- `hardware`: narrow wrappers around SDK devices and sensor readings.
- `subsystems`: drivetrain, intake, lift, arm, launcher, end-effector, etc. Only include mechanisms the robot actually has.
- `commands` or `actions`: finite operations with start/update/isFinished/cancel behavior.
- `opmodes`: thin autonomous and teleop entry points.
- `localization`: pose, coordinate frames, odometry and IMU integration.
- `vision`: camera setup, pipelines, tag/object observations.
- `diagnostics`: health checks, telemetry, logs and fault states.

Do not force a command framework onto a small project. Use the simplest architecture that keeps responsibilities clear.

## Design rules
- One owner for each hardware device.
- Avoid two subsystems writing to the same motor or servo in the same loop.
- Make subsystem state explicit.
- Define safe default outputs and cancellation behavior.
- Separate desired state from measured state.
- Keep tuning constants centralized and labeled with units.
- Make autonomous actions interruptible and time-bounded.
- Prefer composition over deep inheritance.
- Keep field coordinates, robot coordinates, and mechanism coordinates explicit.

## Before implementation
Produce a hardware inventory, subsystem diagram, ownership table, coordinate convention, and list of control-loop rates/assumptions.

## Review checklist
Can a new programmer identify where a motor is configured? Can a subsystem be tested independently? Can an action be cancelled? Is there a safe output on stop? Can telemetry reveal what state the robot believes it is in?
