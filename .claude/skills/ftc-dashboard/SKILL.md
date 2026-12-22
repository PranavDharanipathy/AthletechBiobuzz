---
name: ftc-dashboard
description: FTC Dashboard in this repo (slothboard fork) - @Config live constants, TelemetryPacket, field canvas drawing, graphing, why stock dashboard breaks with Sloth. Use when adding dashboard telemetry/config or debugging "@Config edits don't apply".
---

# FTC Dashboard (slothboard)

Adapted from ncssm-robotics/ftc-claude `ftc-dashboard` (MIT); the install section is replaced for this repo.

## Install: already done, don't touch
- Dependency is `com.acmerobotics.slothboard:dashboard:0.3.2+0.6.0` (build.dependencies.gradle), `exclude group: 'org.firstinspires.ftc'`.
- **Never** add stock `com.acmerobotics.dashboard:dashboard` or the `maven.brott.dev` repo. Pedro `tuning` pulls Sloth, which
  hot-reloads TeamCode in its own classloader; the stock dashboard can't see those classes (Enable/Disable never registers,
  `@Config` edits never reach the OpMode). The `0.3.2` prefix must match Sloth's version.
- URL: `http://192.168.43.1:8080/dash`. (HardwareMonitor's page is `:8080/hwmonitor`.)

## @Config
- `@Config` on a class with `public static` non-final fields -> editable live. Arrays/nested objects of public fields work.
- Repo rule: numbers live in `Constants/` or `Tuners/`, not OpModes. Read the static field each loop (don't copy it into a
  final in init) or edits won't apply.
- A dashboard edit is lost on restart. Write tuned values back into the Constants file (or the tuner's pull).

## Telemetry
- `MultipleTelemetry(telemetry, FtcDashboard.getInstance().getTelemetry())` mirrors DS lines to the dashboard.
- Graphs: numeric `addData` keys plot over time. Keep keys stable.
- `TelemetryPacket` + `sendTelemetryPacket`: one packet per loop at most; it allocates, so not in hot paths you care about
  (Control Hub: no per-loop allocation, see AGENTS conventions). Throttle to ~10-20 Hz if loop time matters.
- `packet.fieldOverlay()` draws: `setStroke("#3F51B5")`, `strokeCircle(x, y, r)`, `strokeLine`, `fillRect`, `setRotation`,
  `setTranslation`. Units are inches, origin field center, +x toward the red wall... **this repo's poses are 0..144 Pedro/turret
  frame**: subtract 72 and check the axes once with a known pose before trusting a drawing.

## Debug
- "Edits don't apply": stock dashboard on the classpath, a `final` field, or the value copied at init.
- Dashboard blank: not on robot Wi-Fi, or another dashboard tab open (one client streams fine, many slow the hub).
