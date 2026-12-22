---
name: log-power-analysis
description: Analyse a robot log (RobotLog / HardwareMonitor / TemporalLog run) for power and timing - battery sag vs current, fitted resistance, brownouts and hub resets, loop dt stats and spikes, signal noise spectra, and which mechanism drew the current when it went wrong. Runs in a separate context and returns a short report.
when_to_use: "look at the log", "why did it die/brown out", "battery", "loop was slow", after a match or tuning session, before blaming a controller.
argument-hint: "[run name or 'last']"
context: fork
---

# Power + timing analysis of run $ARGUMENTS

Run: $ARGUMENTS (default `last`). Logs live in `logs/RobotLog/` (LOGS.md). If a robot is on adb, first
`python -I tools/logs.py move` and quote its last line. Read-only otherwise: do not edit code.

## Steps
1. `python -I tools/robot_log.py summary RUN` and `events RUN` (resets, cutoffs, faults, relocalizations).
2. Export: `python -I tools/robot_log.py csv RUN -c time.t,loop.loop_ms,power.battery_v,power.current_a,<mechanism columns> -o <scratch>/run.csv`
   (`channels RUN` lists columns; use the session scratchpad dir, never the repo).
3. Power: `python -I .claude/skills/power-budget/scripts/power_calc.py fit <scratch>/run.csv` -> Voc, total resistance.
   Count rows under 10 V / 8 V, the minimum, and what each mechanism was commanded then (drive sticks, flywheel volts, intake, turret).
4. Timing: `python -I .claude/skills/vibration-noise/scripts/signal_stats.py dt <scratch>/run.csv --t time.t` -> median/p95/p99/max,
   spikes; line spikes up with events (GC, relocalization, file I/O).
5. Noise (if asked or if a controller misbehaved): `signal_stats.py noise ... --y <col>` while still vs while a mechanism runs.
6. Resets: encoder/pose jumps to 0, turret cutoffs (`turret.*` cutoff channels), flywheel short -> times, and the voltage then.
7. Judge controllers only on > 10 V stretches (MISTAKES M8).

## Return (terse)
- Battery: start V, min V, rows < 10 / < 8 V, fitted Voc and ohms (> 0.12 ohm = check battery/connector/switch), verdict.
- Peaks: top 3 moments of lowest voltage with what was drawing.
- Loop: median/p95/p99/max ms and spike causes.
- Faults/resets with times.
- What it means for the code (one line each), and what to check on hardware first.
Record measured facts for `evolution/robot.md` as a suggested bullet (the main agent writes it).
