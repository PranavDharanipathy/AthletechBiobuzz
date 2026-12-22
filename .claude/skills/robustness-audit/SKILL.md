---
name: robustness-audit
description: Audit robot code (a diff, file or class) for failures from the unmodellable - dt jitter and spikes, brownouts and resets, back-EMF when pushed, ESD/disconnects, stale or frozen sensors, vibration noise, integrator windup, missing timeouts, per-loop allocation and blocking calls. Runs in a separate context and returns a findings list.
when_to_use: before deploying a controller/subsystem change, "is this robust", "will this survive a match", after a match fault, code review of control code.
argument-hint: "[file, class or 'diff']"
context: fork
agent: Explore
---

# Robustness audit of $ARGUMENTS

Audit target: $ARGUMENTS (if empty or "diff": the uncommitted diff from `git diff HEAD` plus untracked .java files under TeamCode).
Read-only. Read AGENTS.md conventions, MISTAKES.md, and the system's md (TURRET.md, FLYWHEEL.md, INTAKE.md, ...) first.

For each item, find the code that handles it or report it missing. Cite `file:line`. Only report real, specific problems.

## Checklist
1. **dt**: every integral/derivative/filter/rate-limit uses measured dt from `Clock.seconds()`; dt clamped; no loop-count timers;
   EMA alpha from dt.
2. **Spikes**: a 150 ms loop can't cause a huge step (dt clamp, rate limit); stale (> ~100 ms) data rejected.
3. **Power**: no unconditional full-power steps on several motors at once; reversals ramped; integrators freeze on saturation /
   cutoffs / low voltage; voltage read throttled (not per loop); servos not voltage-compensated.
4. **Resets**: encoder jumping to ~0, motor mode lost, pose (0,0,0), Pinpoint not READY -> detected and handled; offsets re-applied.
5. **Sensors**: impossible jumps gated; frozen value (unchanged while commanded) detected; null/absent device survivable;
   at most one read per device per loop; bulk cache cleared once per loop; `HardwareMonitor.get().update()` at top of loop.
6. **Safety**: travel limits and hard limits, latched cutoffs with deliberate re-arm, timeouts on every wait (autos, shots),
   nothing blocks the loop (`sleep`, waits, file/network I/O on the main thread).
7. **Noise/vibration**: derivative filtered; deadbands sized from noise; no control on aliased signals without a filter or model.
8. **Allocation/threads**: no `new`/boxing/String.format/streams per loop in hot paths; threads only for I/O, low priority, stop
   with the OpMode; no hardware calls off-thread.
9. **Repo rules**: Java 8 only; hardware through `Utility/Hardware` wrappers; constants in `Constants/`; no Pinpoint
   `setPosition`; WIPTest updated if a mechanism changed.

Also run (read-only) `python -I tools/safety_lint.py` if it exists and include its output.

## Return
Findings ranked most severe first: `file:line` - problem - concrete failure scenario (inputs/state -> what goes wrong on the
robot) - fix suggestion. Then "checked and fine" in one line per checklist item. No edits.
