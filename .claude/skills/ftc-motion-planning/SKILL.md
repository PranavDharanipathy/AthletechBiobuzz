---
name: ftc-motion-planning
description: Integrate and tune FTC motion-planning libraries such as Road Runner or Pedro Pathing without mixing incompatible APIs or assumptions.
when_to_use: path following, trajectories, path tuning, Pedro or Road Runner questions
---

# FTC motion planning

**In this repo:** This repo is Pedro Pathing 3 only: use the `pedro-pathing` skill (Pedro 2 API is absent).

## Select one primary stack
Inspect the repository and choose the motion library already integrated, or make a deliberate documented decision. Do not combine Road Runner and Pedro Pathing in one control path without a clear reason and integration design.

Potential references:
- Road Runner: https://rr.brott.dev/docs/
- Pedro Pathing: https://pedropathing.com/
- MeepMeep: https://github.com/acmerobotics/MeepMeep

Check current compatibility, release versions, and examples before adding dependencies. Do not copy old-season setup instructions blindly.

## Calibration before paths
Validate drivetrain directions, encoder scale, lateral multiplier (if relevant), track width/geometry, localization, and heading convention before tuning trajectories.

## Path design
Use named waypoints and explain why each is needed. Account for robot footprint, mechanism extension, field obstacles, legal zones, and realistic braking distance. Use velocity/acceleration constraints that the physical robot can achieve.

## Validation
Visualize paths when tooling supports it, then measure actual path following on the field. Log target pose, estimated pose, heading error, command velocity, and completion status. Test both directions and repeated runs.

## Output
State library/version, calibration parameters, path assumptions, visualization result, on-robot result, and known limitations.
