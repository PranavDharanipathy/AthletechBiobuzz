---
name: ftc-hardware-bringup
description: Configure and commission FTC Control Hub/Expansion Hub hardware, motors, servos, sensors, wiring, and robot configurations.
when_to_use: new device, RC config names, wiring, ports, motor directions, first power-on
---

# FTC hardware bring-up

**In this repo:** Get devices through `Utility/Hardware` Monitored* wrappers; names in AGENTS.md/FTC.md; WIPTest must match the robot.

## Scope
Use the team's actual hardware inventory and official manufacturer documentation. Never assume a port map from a sample robot matches this robot.

## Inventory
Record device type, manufacturer/model, Hub, port, configured name, voltage/current limits from manufacturer documentation, direction, encoder availability, mounting orientation, and subsystem owner.

## Commissioning sequence
1. Photograph and document wiring before changes.
2. Verify mechanical freedom with power disconnected.
3. Inspect connectors, strain relief, cable routing, and polarity.
4. Confirm Hub firmware/app compatibility using current FIRST guidance.
5. Configure one device at a time and verify its identity.
6. Test low-power/low-speed motion with the robot safely supported where appropriate.
7. Verify direction, encoder sign, servo range, sensor units, and IMU orientation.
8. Record baseline current/temperature/behavior where measurable.
9. Run an integrated test only after individual devices pass.

## Motor validation
- Verify the motor is mechanically safe to move.
- Confirm commanded positive direction matches the documented robot coordinate convention.
- Confirm encoder counts increase/decrease as expected.
- Check for binding, unexpected noise, heating, or abnormal current.
- Establish realistic software limits and hard mechanical stops.

## Servo validation
- Determine safe endpoints mechanically before sweeping.
- Use conservative initial positions and small increments.
- Never assume a servo's full nominal range is mechanically safe.
- Confirm linkage does not pass through a jam or pinch condition.

## Deliverable
Maintain `docs/hardware-map.md`, `docs/wiring.md`, `docs/calibration.md`, and a dated bring-up checklist.

## Safety
Keep hands, hair, clothing, tools, and loose wires clear of moving parts. Secure the robot before powered tests. Use an accessible independent stop. Disconnect power before rewiring. Do not bypass fuses, current limits, or safety interlocks.
