---
name: ftc-sdk-java
description: Develop, explain, debug, and review Java robot code using the official FTC Android Studio SDK project.
when_to_use: FTC SDK API questions, OpMode lifecycle, Java/Android build issues
---

# FTC SDK and Java

**In this repo:** FTC SDK 12.0.0, Java 8 only (AGENTS.md list), Gradle 9 `=` syntax, never edit FtcRobotController.

## Scope
Use the official FIRST-Tech-Challenge/FtcRobotController project as the base. Confirm the repository branch/tag and SDK version in the checked-out project; do not assume an online example matches the team's SDK.

## Core concepts
Understand OpMode registration and lifecycle, `LinearOpMode`, iterative `OpMode`, `HardwareMap`, `DcMotorEx`, `Servo`, `CRServo`, sensors, gamepads, telemetry, `ElapsedTime`, bulk caching, and SDK threading/lifecycle expectations.

## Workflow
1. Inspect `build.gradle`, `build.common.gradle`, `build.dependencies.gradle`, Gradle wrapper, SDK source version, and team module.
2. Read nearby sample OpModes and current SDK Javadocs before using unfamiliar APIs.
3. Preserve the project's existing build configuration unless a change is necessary.
4. Keep hardware access and control logic out of large monolithic OpModes. Use small, testable subsystem classes.
5. Use descriptive names and constants for hardware configuration; avoid unexplained numeric literals.
6. Handle `opModeIsActive()`, `isStopRequested()`, and interruption correctly in linear OpModes.
7. Keep the loop bounded and avoid blocking I/O, long sleeps, unbounded loops, and expensive allocations in high-frequency control paths.
8. Build with the repository's Gradle wrapper and report the exact command and result.

## Code quality
- Prefer explicit units in names: `ticksPerSecond`, `metersPerSecond`, `angleRadians`.
- Document motor direction, encoder sign, gear ratio, wheel radius, and coordinate conventions.
- Validate configuration and fail visibly when required hardware is missing.
- Keep telemetry useful but not excessively expensive.
- Avoid swallowing exceptions. Include context in diagnostic messages.

## Output contract
When changing code, summarize files changed, assumptions, SDK/API references checked, build/test results, and any on-robot validation still required.

## Guardrails
Do not invent SDK methods. Check the installed SDK/Javadocs. Do not change SDK versions or Gradle dependencies casually during competition season. Never claim a successful robot test based only on compilation.
