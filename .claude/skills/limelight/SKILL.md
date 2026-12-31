---
name: limelight
description: Limelight 3A in this repo - Limelight3A API (start, getLatestResult, MegaTag2 botpose, staleness), pipelines, tx/ty aiming, fusing vision with Pinpoint. Use for any Limelight or AprilTag-on-Limelight work.
paths:
  - "**/Vision/**"
  - "**/LimelightLab*"
  - "go/internal/tools/limelight/**"
---

# Limelight 3A (this repo)

**Read first:** `TeamCode/.../Systems/Vision/README.md` (the full stack guide, Part 6 = Limelight Lab) and
`bb limelight` (watch / record / pipeline upload). This skill is only the rules that bite.

Adapted from ncssm-robotics/ftc-claude `limelight` (MIT). Their COORDINATES.md says +tx = left; that is wrong:
+tx = target RIGHT of the crosshair, +ty = above (Limelight docs). Their examples are Kotlin + Pedro 2; here: Java 8, Pedro 3.

## Rules
- `limelight.pipelineSwitch(i); limelight.start();` in init. No `start()` = results never valid. `stop()` in stop.
- Every read: `LLResult r = limelight.getLatestResult(); if (r != null && r.isValid())`. Also reject stale:
  `r.getStaleness()` (ms since the frame) > ~100 ms = don't use it for aim or relocalization.
- Latency = `getCaptureLatency() + getTargetingLatency()` (+ parse). Compensate: the pose it gives is where the robot
  WAS that long ago; replay odometry delta since then (see `prediction-estimation` skill), don't snap.
- MegaTag2: call `limelight.updateRobotOrientation(headingDeg)` every loop BEFORE reading, then `r.getBotpose_MT2()`.
  Botpose is meters/degrees in the FTC field frame (origin field center). Convert to this repo's frame through
  `FieldConstants` (turret frame = Pedro visualizer BIOBUZZ field, 0..144 in). Verify the mapping on the field with one known pose
  before trusting it; never guess axis signs.
- Relocalize only while still (the match TeleOps already wait up to 1 s for stillness) and through `SoftPoseLocalizer`/
  `PoseGuard`, never `Pinpoint.setPosition` (MISTAKES M15).
- Gate vision jumps: reject a pose > a few inches from odometry unless several agreeing frames in a row.
- USB camera on the hub: an ESD hit or brownout can drop it (Sim `Disconnects`). Code must run fine with no Limelight results.
- Hub CPU: reading results is cheap; don't add per-loop allocation around it (`control-hub-threading` memory).
