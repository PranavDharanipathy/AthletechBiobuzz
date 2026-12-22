---
name: ftc-vision
description: Build FTC camera, AprilTag, OpenCV, and vision-assisted localization systems with calibration and latency validation.
when_to_use: camera, AprilTags, Limelight, vision pipelines, vision-based aiming
---

# FTC vision and perception

**In this repo:** `limelight` skill, `Systems/Vision/README.md`.

## Establish hardware and SDK support
Identify camera model, connection path, resolution, frame rate, mounting pose, SDK version, and supported vision APIs. Verify all APIs against current FTC documentation/Javadocs.

## Calibration
Record camera intrinsics, distortion parameters, resolution used for calibration, camera-to-robot transform, and calibration date. Recalibrate if focus, lens, resolution, or mounting changes.

## Pipeline design
- Keep image processing bounded and avoid blocking OpMode control.
- Timestamp observations.
- Distinguish no detection from invalid/stale detection.
- Filter by confidence, geometry, and plausibility.
- Avoid using a single noisy frame as a hard motion command.
- Provide a non-vision fallback when safe and appropriate.

## AprilTags
Verify the current season's official tag library/field layout and IDs. Confirm coordinate frame and transform direction. Never copy tag IDs or field poses from a previous season without verification.

## Testing
Measure detection rate, false positives, observation age, end-to-end latency, pose error, and performance under actual event lighting. Test camera occlusion and disconnect behavior.

## Output
Provide calibration instructions, API references, transform diagram, latency measurements, fallback behavior, and test evidence.
