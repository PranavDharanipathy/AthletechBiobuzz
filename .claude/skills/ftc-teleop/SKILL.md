---
name: ftc-teleop
description: Design reliable FTC driver-controlled modes, gamepad mappings, assists, input shaping, and driver feedback.
when_to_use: TeleOp controls, gamepad mapping, driver assists, rumble/telemetry feedback
---

# FTC teleop engineering

**In this repo:** Match TeleOps on `TeleOpBaseOpMode`; keybinds in AGENTS.md (Turret, WIPTest sections).

## Driver-first workflow
Ask drivers to describe preferred controls and test with them early. Do not optimize a control scheme solely from code elegance.

## Control design
- Make primary drive controls predictable and consistent.
- Use deadbands and input shaping only when measured/user-tested benefit exists.
- Avoid accidental button overlap and ambiguous combinations.
- Provide clear manual override behavior for assists.
- Make mechanism presets interruptible and recoverable.
- Prevent conflicting commands to the same actuator.
- Keep controls usable when the robot is misaligned or a mechanism is partially deployed.

## Reliability
Define safe behavior on OpMode stop, disconnect, invalid sensor data, and low battery. Avoid blocking loops that prevent responsive driver input.

## Testing
Test with every driver, including handoff between drivers. Measure response, accidental activations, precision, and recovery from unusual mechanism states. Record the final gamepad map in `docs/driver-controls.md`.
