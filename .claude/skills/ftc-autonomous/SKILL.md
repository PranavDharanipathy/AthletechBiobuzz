---
name: ftc-autonomous
description: Design deterministic, testable, time-bounded FTC autonomous routines and scoring cycles for the current season.
when_to_use: writing or changing an auto, auto timing/paths/shots, auto faults, auto-to-TeleOp handoff
---

# FTC autonomous engineering

**In this repo:** Autos: `Autonomous/Autos/` (self-contained, Ivy on NextFTC v2), `docs/AUTOS.md`, `Autonomous/README.md`; paths: `pedro-pathing` skill.

## Start with the rules
Read the current BIOBUZZ manual and updates before selecting actions, routes, mechanisms, or scoring targets. Cite applicable rule IDs in game-specific plans.

## Strategy decomposition
Break the routine into named phases: initialize, sense/localize, leave start area, acquire, transport, score, reposition, park/end-state. Use only phases relevant to the robot's design and current rules.

## Architecture
Prefer explicit state machines or a well-defined action/command model. Each state must have:
- Entry action.
- Update action.
- Completion condition.
- Timeout.
- Failure/cancel behavior.
- Telemetry label.

Avoid long chains of blocking sleeps. Make every movement and mechanism action interruptible. Use measured sensor feedback when possible rather than timing alone.

## Time budgeting
Create a worst-case time budget including initialization, movement, mechanism cycles, alignment, and recovery. Preserve a safe end-of-autonomous margin. Do not assume ideal cycle time.

## Validation ladder
1. Static review and build.
2. Simulated path visualization if supported by chosen library.
3. Robot on blocks / safely supported for mechanism checks.
4. Low-speed field test.
5. Full route test.
6. Repeated trials from controlled starting conditions.
7. Battery and surface variation.
8. Match-like test with driver-station start/stop behavior.

## Measurement
Record completion rate, score-relevant outcomes, elapsed time by phase, pose error, failed actions, and recovery success. Report median and worst-case behavior, not just the best run.

## Output
Produce a state diagram, route/pose plan, time budget, failure table, tuning plan, and test evidence.
