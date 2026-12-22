---
name: ftc-mechanisms
description: Engineer FTC robot mechanisms including intakes, lifts, arms, slides, grippers, launchers, and servo linkages.
when_to_use: intake, arm, lift, launcher, servo linkage code or design
---

# FTC mechanism engineering

**In this repo:** Systems/ md per mechanism (INTAKE.md, FLYWHEEL.md, TURRET.md); dropdown/FIArm/intake rules in AGENTS.md.

## Do not assume the robot's mechanism
First inspect CAD, photos, dimensions, BOM, motor/servo models, gearing, linkage geometry, and the actual BIOBUZZ scoring task. Ask for missing physical facts.

## Design process
1. Translate the game task into functional requirements and legal constraints.
2. Identify required range of motion, payload, speed, accuracy, and cycle time.
3. Estimate force/torque with documented assumptions.
4. Check motor/servo capability against manufacturer data and realistic duty cycle.
5. Analyze geometry, leverage, backlash, friction, and structural deflection.
6. Identify pinch points, hard stops, cable routing, and collision envelopes.
7. Define sensor feedback and homing strategy.
8. Design failure-safe behavior and manual recovery.
9. Prototype and measure before optimizing.

## Software interface
Expose mechanism-level operations such as `home`, `moveToPreset`, `intake`, `eject`, `hold`, and `stop` only when appropriate. Keep raw motor power out of unrelated OpModes. Use limits, timeouts, homing state, and fault reporting.

## Test record
Record payload, battery voltage, cycle time, current/temperature if available, repeatability, jams, and wear. Separate measured results from calculations.

## Safety
Never propose testing a loaded or high-force mechanism near hands. Use physical guards, supports, hard stops, and an accessible stop. Do not bypass mechanical or electrical protections.
