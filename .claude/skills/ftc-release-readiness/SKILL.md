---
name: ftc-release-readiness
description: Prepare a stable FTC robot software release for practice, scrimmage, inspection, and competition deployment.
when_to_use: before a scrimmage/competition, code freeze, deploy checklist
---

# FTC release readiness

**In this repo:** AGENTOPS.md (build/deploy/verify), `python -I tools/context_check.py`, WIPTest, `tools/logs.py move`.

## Release freeze
Create a tagged/identified commit and record SDK, app, firmware, library versions, robot configuration, and calibration revision.

## Pre-deploy checklist
- Clean build from a fresh checkout.
- Critical unit/regression tests pass.
- Hardware names and configuration match the robot.
- Autonomous and teleop init/start/stop tested.
- Stop behavior and emergency procedure checked.
- Battery and wiring inspection complete.
- Autonomous tested from official starting configuration.
- Driver controls checked by actual drivers.
- Current manual and team updates reviewed.
- Known limitations documented.
- Backup known-good build retained.

## Competition discipline
Avoid untested refactors and dependency upgrades immediately before an event. Keep a known-good branch/build. Make one change at a time and require a focused retest after every change.

## Release record
Include commit hash, build result, APK artifact identity, test evidence, calibration values, known issues, and rollback procedure.
