# Flywheel tuning: Autotuner, Shot Tuner, Manual Tuner (two motors, 2026-12-29)

Model and classes: `Systems/Flywheel/FLYWHEEL.md`. On the robot 2028-06-29 (worn belts): Autotuner 185133 PASS, Shot Tuner 185540 without its last check. The changes
of 2026-12-30 (faults named, slow wheel, wider hood range) pass on simulated wheels only.

## Tuning session (recipe; for the driver, every button: [docs/TUNING_STEPS.md](../../../../../../../../../../docs/TUNING_STEPS.md))
1. Charged battery (12.5 V+). Both motor and encoder cables in. Wheel empty, hands clear.
2. `Flywheel Autotuner`: START, then leave it (1-3 min; B stops). It checks motors, cables and directions itself; `FlywheelTest` only if it can't say what's wrong.
3. PASS: go on. FAILED: see below. Its result is used at once by the other two tuners.
4. `Flywheel Shot Tuner`: X blue / B red, turret straight forward, START, square into the GARDEN corner, MAIN. **Then OUT, square in again, MAIN**: the two have to agree.
5. Drive where it says (45, 66, corner twice again, 33 in), stop, load 4, hold the right trigger until empty.
6. Enter only the misses: ^v row, <> number (SHORT, LONG, WIDE, STAYED; the rest counts as IN), Y. X throws the burst away.
7. Corner twice once more, one burst at 38 in, then the check at 54 in, 3 bursts. STAY: only DONE = table ready. About 11-15 bursts, 45-60 balls, ~5 min of shooting.
8. Connect the robot and build: matches use results only after a build.
9. Shoot from a few spots. Missing one side: relocalize, then rerun the Shot Tuner.
10. Rerun the Autotuner (then shots) after any change to wheel, belts, motors or hood.

## Autotuner (`FlywheelAutotuner` + `WheelTuneEngine` + `FlywheelIdentifier`, wheel only)
- Refuses under 11.8 V (warns under 12.3) or a turning wheel. Encoder speed = mean of both; fit uses mean counts.
- MOTORS: each alone, then both, at full power (lots of friction, Pranav 12-29). Names the dead motor / cable / direction. Both motors backward can't be seen by encoders (both are FORWARD, Pranav 12-29).
- After MOTORS each motor's current is looked at again at full power, in every hold and when something fails: one that draws under a quarter of the other has no power (without its lead it reads 0.01 A). The two counts are compared over and over (3%): a loose encoder cable or a belt that slips later on is named.
- STEPS: open-loop power steps and coasts, trajectory fit on counts (in 1.5 s stretches when the drag wanders), then each second foreseen with the drag the second before showed: 35 ticks/s rms at most. Stays under 1950, 2 tries.
- HOLDS: 5 speeds across the table (max 1850). Feedforward within 0.35 V, else friction refit and one repeat. Warm-wheel load goes into `ks` (`load_in_ks`).
- CHECK: step up and down with the computed gains: overshoot <= 40, settle <= 1.0 s (or full-power time + 0.5), hold rms <= 15, volts shake <= 0.9. kp x0.7 at most twice. Then it coasts and tries each motor alone from 1500: each has to add at least half of what the other adds, and the drag has to be what the model says (a belt that let go = no PASS). DONE only if all pass.
- PASS also says which table distances this wheel is too slow for on this battery (`reach`, within ~200 ticks/s).
- Worn belts (catches, jumping drag): it switches to `rough` by itself: wider limits, tunes up to `top_speed`, PASS says so. Rerun after new belts.
- A silent encoder = FAILED. `ALLOW_ONE_ENCODER` (dashboard) tunes on one. One dying mid-run: finishes, then FAILED.

## Shot Tuner (`Tuners/FlywheelInterpolationTuner` + `ShotTuneEngine` + `ShotTableFit`)
- Full TeleOp drive, match `Shooter` aim and distance, feed gate as in a match. Won't shoot without a wheel result.
- A station ends at 3+ of 4 IN and the fit sure (sd < 1.8%), or 8 bursts. Burst counts only within 4 in and standing still. A station moves toward the middle if the wheel is too slow there; the table is cut at 2250. 3 s at full power, over 60 short and not getting faster = the station moves in or the table starts farther out, and the screen says so. 20 s later (3 times at most) it looks again, and a wheel that does it now gets its station back. Too slow for 45-54 in: 12 s, then FAILED. At the close check: the table begins farther out; at 54 in: FAILED. Time with a cable off doesn't count as slow. Nothing in after 4 bursts at 33 in: it goes on from 36, then 39.
- **Position** (`CornerCheck`): MAIN counts twice, 6 in out in between. Within 2.5 in and 3 deg they are averaged, else once more. Asked for at the start, before 33 in, before the close check, and up close after 300 in of driving. If it was over 2.5 in off since the last time, the shots before and after count for less. The table is fitted with each position 0.6 in unsure (`ShotTableFit.newPosition`); where to shoot next isn't.
- Close check: 1 burst at 38 in (or where the table begins), always learned from. Three misses there: the table begins at 42 in or farther. Then 3 bursts at 54 in, 66% IN. A miss corrects the table and checks again; a second miss = FAILED. A motor without power (`FlywheelPowerCheck`) is on the screen; no station moves meanwhile.
- **Stay until DONE.** Stopped before the check, nothing goes into the code and matches keep the old table (as on 06-29). A table that a slow wheel cut short says so at DONE ("Not closer than 42 in"), and TeleOp says it on every try. The next Autotuner and Shot Tuner aim for all of 33-72 in again. Whole sessions played (`TuningSessionTest`, `TUNING_STUDY=960 ./bb test TuningStudy`, Sim): 5.5-7% of the tables are still bad somewhere, nearly all at 36-39 in; 33 in itself is a guess in a third.
- A = count now (balls fired but it didn't notice), X = undo. START pages: by hand (^v speed, A record) and hand table.

## With the laptop's camera (CAMERA page, `CameraBurst`; never run on a robot)
- Laptop in, Shot Cam started: the page opens by itself (START = by hand and back). Same drive, aim and feed; the laptop says where, how fast, and counts.
- Relocalize, drive where it says, stop, wait for the rumble, hold the right trigger. Let go = stop. A burst that was stopped never goes on: let go, press again.
- "LET GO, then hold": the trigger was down before it was ready. "REFUSED: speed": over 12% from the table. RELOCALIZE comes every 4 min or 300 in.
- Its table (27 points) is saved like a counted one, with `source=shotcam`; the build pull is the same. After that the by-hand page doesn't save over it.
- Limits, lines, reasons a burst ends: `Utility/ShotLink/SHOTLINK.md`.

## Manual Tuner (`Tuners/FlywheelManualTuner`)
- Dashboard: model, gains, `VELOCITY` (0 at INIT), `SHOOT`, `RUN_INTAKE`. Starts from the newest wheel result. Saves nothing for the build.

## Results -> code
- `/sdcard/FIRST/data/FlywheelAgent/agent/<time>/result.properties` (`kind=wheel` or `shots`, `valid`, `failure`, `decisions.txt`);
  newest valid wheel also in `latest-wheel.properties`.
- The build pulls to `logs/FlywheelAgent/` and applies the newest valid run of each kind once: wheel -> `TunedConstants FLYWHEEL_*`,
  shots -> `ShooterConstants` `FLYWHEEL_DISTANCES` / `VELOCITIES`. Old-shooter runs are refused.
- By hand: `./bb flywheel-agent list | show | apply [SESSION] --apply`. A file `IGNORED` in a run folder skips it.

## When it says FAILED
- Read the Why line: it names the fix. Nothing from that run is used. Fix, rerun.
- Motor / encoder / belt / direction text: fix that cable or constant (turns wrong way = flip BOTH motor directions, build).
- Identify or hold errors: fresh battery, nothing rubbing, belts tight. Twice the same: send the run folder to the agent.
- Step check never passed: fresh battery, belts; don't hand-raise gains.
- Shots "no ball IN" / "don't fit any shooter" / "missed the check": relocalize, check hood, aim, counting (SHORT and LONG
  swapped fails almost every time). "Wheel never felt these balls": don't trust a high table.
