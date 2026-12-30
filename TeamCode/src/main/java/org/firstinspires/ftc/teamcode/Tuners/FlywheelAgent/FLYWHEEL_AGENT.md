# Flywheel tuning: Autotuner, Shot Tuner, Manual Tuner (two motors, 2026-12-29)

Model and classes: `Systems/Flywheel/FLYWHEEL.md`. Passes on a simulated wheel only, **never run on the new shooter**.

## Tuning session (recipe)
1. Charged battery (12.5 V+). Both motor and encoder cables in. Wheel empty, hands clear.
2. `Flywheel Autotuner`: START, then leave it (1-3 min; B stops). It checks motors, cables and directions itself; `FlywheelTest` only if it can't say what's wrong.
3. PASS: go on. FAILED: see below. Its result is used at once by the other two tuners.
4. `Flywheel Shot Tuner`: X blue / B red, turret straight forward, START, drive into the GARDEN corner, MAIN.
5. Drive where it says (45, 66, 33 in), stop, load 4, hold the right trigger until empty.
6. Enter only the misses: ^v row, <> number (SHORT, LONG, WIDE, STAYED; the rest counts as IN), Y. X throws the burst away.
7. Then the check at 54 in, 3 bursts. DONE = table ready. About 10-13 bursts, 40-50 balls.
8. Connect the robot and build: matches use results only after a build.
9. Shoot from a few spots. Missing one side: relocalize, then rerun the Shot Tuner.
10. Rerun the Autotuner (then shots) after any change to wheel, belts, motors or hood.

## Autotuner (`FlywheelAutotuner` + `WheelTuneEngine` + `FlywheelIdentifier`, wheel only)
- Refuses under 11.8 V (warns under 12.3) or a turning wheel. Encoder speed = mean of both; fit uses mean counts.
- MOTORS: each alone, then both, at full power (lots of friction, Pranav 12-29). Names the dead motor / cable / direction. Both motors backward can't be seen by encoders (both are FORWARD, Pranav 12-29).
- STEPS: open-loop power steps and coasts, trajectory fit on counts (in 1.5 s stretches when the drag wanders), then each second foreseen
  with the drag the second before showed: 35 ticks/s rms at most. Stays under 1950, 2 tries.
- HOLDS: 5 speeds across the table (max 1850). Feedforward within 0.35 V, else friction refit and one repeat. Warm-wheel
  load goes into `ks` (`load_in_ks`).
- CHECK: step up and down with the computed gains: overshoot <= 40, settle <= 1.0 s (or full-power time + 0.5),
  hold rms <= 15, volts shake <= 0.9. kp x0.7 at most twice. DONE only if all pass.
- Worn belts (catches, jumping drag): it switches to `rough` by itself: wider limits, tunes up to `top_speed`, PASS says so. Rerun after new belts.
- A silent encoder = FAILED. `ALLOW_ONE_ENCODER` (dashboard) tunes on one. One dying mid-run: finishes, then FAILED.

## Shot Tuner (`Tuners/FlywheelInterpolationTuner` + `ShotTuneEngine` + `ShotTableFit`)
- Full TeleOp drive, match `Shooter` aim and distance, feed gate as in a match. Won't shoot without a wheel result.
- A station ends at 3+ of 4 IN and the fit sure (sd < 1.8%), or 8 bursts. Burst counts only within 4 in and standing still.
  A station moves toward the middle if the wheel is too slow there; the table is cut at 2250.
- Check: 3 bursts at 54 in, 66% IN. A miss corrects the table and checks again; a second miss = FAILED.
- A = count now (balls fired but it didn't notice), X = undo. START pages: by hand (^v speed, A record) and hand table.
- Sim, 300 robots: 269 good (80%+ IN at the worst distance), 3 FAILED, 12 valid but under 50% somewhere. Optimistic (same ball physics).

## Manual Tuner (`Tuners/FlywheelManualTuner`)
- Dashboard: model, gains, `VELOCITY` (0 at INIT), `SHOOT`, `RUN_INTAKE`. Starts from the newest wheel result. Saves nothing for the build.

## Results -> code
- `/sdcard/FIRST/data/FlywheelAgent/agent/<time>/result.properties` (`kind=wheel` or `shots`, `valid`, `failure`, `decisions.txt`);
  newest valid wheel also in `latest-wheel.properties`.
- The build pulls to `logs/FlywheelAgent/` and applies the newest valid run of each kind once: wheel -> `TunedConstants FLYWHEEL_*`,
  shots -> `ShooterConstants` `FLYWHEEL_DISTANCES` / `VELOCITIES`. Old-shooter runs are refused.
- By hand: `python -I tools/flywheel_agent.py list | show | apply [SESSION] --apply`. A file `IGNORED` in a run folder skips it.

## When it says FAILED
- Read the Why line: it names the fix. Nothing from that run is used. Fix, rerun.
- Motor / encoder / belt / direction text: fix that cable or constant (turns wrong way = flip BOTH motor directions, build).
- Identify or hold errors: fresh battery, nothing rubbing, belts tight. Twice the same: send the run folder to the agent.
- Step check never passed: fresh battery, belts; don't hand-raise gains.
- Shots "no ball IN" / "don't fit any shooter" / "missed the check": relocalize, check hood, aim, counting (SHORT and LONG
  swapped fails almost every time). "Wheel never felt these balls": don't trust a high table.
