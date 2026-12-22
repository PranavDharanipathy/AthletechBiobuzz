# BIOBUZZ autos

Six NextFTC autos, group **A_Match**:

| Auto | OpMode | What it does |
| --- | --- | --- |
| Red Park / Blue Park | `RedPark`, `BluePark` | Leaves the wall and parks in the LOADING ZONE. |
| Red Preload + Park / Blue Preload + Park (1 tip) | `RedPreloadPark`, `BluePreloadPark` | Starts in line with the upward CELL (back on the wall), shoots the 4 preload POLLEN into it (the same tip 1, `rampUp()` sets the flywheel for the distance), then curves round the HIVE to park in the LOADING ZONE. |
| Red / Blue 2 Tips (preload, GARDEN + FLOWER) + Park | `RedTwoTipGarden`, `BlueTwoTipGarden` | Never more than 4 held (G407). **Tip 1: the preload alone** (Pranav), from the start inside 18 in (FIArm and dropdown up at INIT, blocker open), front on the wall mid-tile next to the GARDEN's. At START it backs 7.5 in off the wall (`PRELOAD_SHOT`), then the dropdown drops and the preload is shot, all while the wheel spins up (dropped at START it pressed on the wall, 7.88 in inside its 13.77 in sweep: 1-3 of 4 left, 06-12 autos); strafes most of the way in the path, arrives driving straight forward 2 in off the side wall, creeps straight in to the end wall, then strafes right until the side touches (sweeps all 4), takes 0.2 s; one no-stop path to the wall-shot spot that stays **off the partners' wall tiles** (they set up against our wall, Pranav 12-12; the old lane hit one at 80 in/s, 06-12 11:11): out of the GARDEN along the end wall, then straight lines only (no loop, no V; Pranav): the first 90° turned along the first straight, sideways past the HIVE between their tiles and the HIVE (it only fits square), the other 90° along the last straight, onto the wall-shot spot (turning 180° in the last 20 in threw it 8.3 in off the path; turret tracking the CELL). **Tip 2 is shot from right against the wall beside the side FLOWER, on its side away from the goal** (Pranav 12-12; `WALL_SHOT_STAGE`, ~52 in from the CELL): to 3 in off the wall, creep until it touches, shoot the GARDEN 4. Curve back to the stage 20.7 in off the FLOWER tip (off the wall first; 16.7 let the FIArm hit it), FIArm down, creep into the FLOWER by distance (`SIDE_FLOWER_CREEP_INCHES`, until the FIArm bar meets the wall behind it (stall stop)), sit 1 s while the FIArm feeds, back to the stage dropping the dropdown (FIArm stays down), intake the 4, FIArm up at the stage, then front right against the wall (same spot as the GARDEN shot), shoot (**tip 2 = 8**), never into the last `PARK_RESERVE_SECONDS`. Every non-preload shot uses the feed gate. Then park just inside the LOADING ZONE (the alliance FLOWER only with 10.5 s left: it no longer fits). |

The autos are command based (Ivy on NextFTC). Each auto builds its paths from its own `Constants/Autos/<Auto>Constants`,
then lists one sequence of robot commands. For example, `RedPreloadPark`:

```java
routine = robot.autonomous(
        robot.shooter.rampUp(),
        robot.shoot(start),
        robot.drive.follow(Drive.curve(start, PARK_CONTROLS, park))
);
```

What each command does:

- **`drive.follow(path)`:** Ivy's `PedroCommands.follow`, finished once the robot is really at the end (tolerance). A
  timeout is noted and the routine goes on (since 2026-12-21; it used to fault the whole auto).
- **`robot.shoot(pose)`:** holds the pose and waits for the flywheel to be up to speed (within `FLYWHEEL_ERROR_TICKS_PER_SECOND`
  of its target) **and the turret on target** (it settles after the drive stops), or feeds anyway after `SHOT_TIMEOUT_SECONDS`, then opens the blocker and runs the intake for
  `SHOT_FEED_SECONDS` (4 s in Preload + Park, 1.5 s in 2 Tips) with the intake at full intake speed and the FIArm up in one go, stops the intake, keeps the blocker open `SHOT_SETTLE_SECONDS` (0.15 s) so the last ball
  clears, then closes it before driving off. No per-ball gating.
- **End of the routine:** everything stops, and the turret goes back home and holds there (TeleOp takes its INIT position as home).
- **`drive.creep(speed, maxInches, maxSeconds)`:** straight forward (+) or back (-) at a set speed from wherever the robot is (its own speed loop on `follower.manual`), until `maxInches`, a stall (< 3 in/s for 0.25 s) or `maxSeconds`, never a fault, then holds. 2 Tips touches the GARDEN and FLOWERS with it. Pedro's path speed cap doesn't hold on short paths (a 12 in/s creep hit 42 in/s), so `drive.approach` is no longer used there.
- **`robot.shootHereLeaving(max, reserve)`:** shoots in place for at most `max` s, never into the last `reserve` s of the auto (2 Tips: sitting in the side FLOWER, so PARK always happens).
- **`robot.collect()` / `stow()`:** arm down and intake on / arm up and intake off (no auto uses them now; 2 Tips runs the intake from after the first shot and moves the arm itself at each FLOWER).
- **`robot.autonomous(...)`:** runs the steps in order, stopped by the time limit or a fault (a hung loop over 1.5 s, lost localization), then makes everything safe.

Commands live on the mechanisms (`Autonomous/AutoSubsystems`) and on `AthletechRobot`, and nothing is shared between autos.

## Rules they're built on (Competition Manual TU08)

- **Points:**
  - LEAVE is 3 (AUTO only): no longer touching the perimeter wall.
  - PARK is 5: at least partly in your LOADING ZONE.
  - Both are judged at the end of AUTO.
  - A HIVE TIP is 20, and tips finished before TELEOP count as AUTO.
- **Start (G304):**
  - on your own side (red x < 72, blue x > 72);
  - touching the wall;
  - not in the LOADING ZONE or touching a FLOWER;
  - touching exactly 4 preload POLLEN;
  - motionless after INIT.
- **HIVE:**
  - At setup each alliance's upward CELL holds 3 NECTAR: red's is the audience-side one, blue's the scoring-side one (field CAD: Cell (Audience) / Cell (Scoring)).
  - It tips once "enough" is launched in. The manual gives no number, so whether 4 POLLEN is enough is unknown until it's tried on a real HIVE.
- **CELL choice:** `Shooter` picks the CELL by the robot's half (y > 72 = the scoring-side CELL, else the audience-side one). The Preload autos shoot from the start, which must be on the upward CELL's half. A pose on the wrong half throws at INIT.
- **Taking POLLEN:**
  - GARDENS can be emptied by either alliance.
  - FLOWERS only from their bottom opening (G418).

## Coordinates

Everything uses the turret's frame (`FieldConstants`): Pedro inches, (0, 0) in the audience-left corner (red GARDEN), x toward blue, y away from the audience. The Pedro visualizer's **BIOBUZZ field** uses the same frame, so its points go in unchanged. No mirroring.

| | Red | Blue |
| --- | --- | --- |
| Park start | (9.72, 64, 0°), back on the red wall | (134.28, 78, 180°), back on the blue wall |
| Preload (1 tip) start | (59.25, 9.04, 90°), back on the wall under the up CELL | (84.75, 134.96, −90°) |
| Preload (1 tip): to LZ controls | (23, 34), (23, 50); clears the HIVE by 3.9 in | (130, 104), (114, 92); 3.9 in either way it turns |
| Park (LOADING ZONE) | (15, 108, 0°), red LZ x 0–11, y 96–120 | (129, 36, 180°), blue LZ x 133–144, y 24–48 |
| 2 Tips start | (36.71, 9.30, −90°): middle of the tile next to the GARDEN's, front (dropdown up, 7.88) on the audience wall; preload shot 52 in | (107.29, 134.70, 90°) |
| 2 Tips: GARDEN stage → creep | (10.6, 22, −90°) → creep 12 in/s until it stalls on the wall (planned (10.6, 9.53), max 13.5 in) | (133.4, 122, 90°) → (133.4, 134.47) |
| 2 Tips: lane (no stop, off the partners' wall tiles, straight lines) | GARDEN → (9.07, 13), (26, 13) → (36.6, 15.1, −90°) along the end wall → (36.6, 36.6, 0°) turning 90° → (35.4, 105.5, 0°) sideways past the HIVE → (38.4, 121.2, 90°) turning 90° → wall-shot stage. Partner tiles x 0–24, y 24–96 and 120–144 are obstacles (1 in) in `auto_clearance.py` (lane only) and the `.pp` files; turning paths get extra room from walls/HIVE/FLOWERS for the measured drift | (134.93, 131), (118, 131) → (106.3, 129.2, 90°) → (106.3, 105.3, 180°) → (110, 38.3, 180°) → (107.5, 20.8, −90°) → stage |
| 2 Tips: side FLOWER (creeps from the stage) | stage (46.75, 117.03, 90°); creep 7.5 in (front 1.06 in off the tip) and shoot the GARDEN 4; back 7 in; FIArm down; creep in until it stalls (max 16 in) and shoot its 4; back 10 in | stage (94.475, 24.47, −90°), same creeps |
| 2 Tips: park | (17.15, 121, 90°): just inside the LOADING ZONE, side 1.5 in past its inner edge (PARK = partly in), top 5.7 in | (126.85, 23, −90°) |
| 2 Tips, time allowing: alliance FLOWER stage → touch | (20.47, 47, 180°) → (10.68, 47): centered, front 1 in past the tip (x 3.8), stops on the stall | (121.03, 94.75, 0°) → (130.82, 94.75), tip x 137.7 |
| 2 Tips, time allowing: park low | (17.15, 93.6, 90°): bottom 5.7 in of the LOADING ZONE, 1.5 in past its inner edge | (126.85, 50.4, −90°) |
| Dropdown (sudoxE, Onshape 2026-12-21) | down: plates 8.10 in ahead of the drive center (code 8.11), rollers 7.88. The clearance check still uses the old robot's 13.77 in swing while dropping (sudoxE's isn't measured) | |

2 Tips is checked by `python -I tools/auto_clearance.py`: sudoxE's outline (front 8.11 dropdown down / 7.88 up, back 7.62, sides 7.65) every 0.25 in of every path against the walls (1.42 in inside 0/144), the FLOWERS and the HIVE legs; nothing it shouldn't touch is under 1 in; estimated tip 2 done ~26-27 s, parked ~27.5-28.2 s (pessimistic; the 00:29 run ran ~2 s over its estimate, so the park reserve may shorten the last shot); it also checks that the FIArm's 14.51 in sweep clears each FLOWER where it lowers (MISTAKES M13), and context_check runs it, at 45 in/s (an estimate: sudoxE's drive speed isn't measured). It fails on anything under 1 in. Red and blue use different FLOWER positions (blue's sit ~2.5 in off the 180° rotation), so the FLOWER poses come from each side's own faces. Preload + Park and Park were checked with the old outline (front 9.72, side 7.64).

## Tuning

- **Per-auto constants:** `Constants/Autos/<Auto>Constants`, for example `RedPreloadParkConstants` (Dashboard, read at INIT).
  Each one holds that auto's poses and its own timing:
  - `AUTO_LIMIT_SECONDS`, path timeout, loop limit;
  - position and heading tolerance;
  - for the shooting autos: shot feed seconds, timeout, ready dwell, flywheel band, still-robot limits;

  Tuning one auto never moves another.
- **Visualizer projects:** `docs/autos/*.pp`. Open them in the Pedro visualizer with File → Open from computer, using the BIOBUZZ field. Keep them in step with the constants.

## Check on the field before matches

- Does the FIArm take the FLOWER's POLLEN at the touch pose (dropdown up), and does it stop gently (no bending)? If it stops short, move `FLOWER_TOUCH` 0.5 in at a time toward the FLOWER (red: y up, blue: y down); if it pushes, raise `FLOWER_STILL_INCHES_PER_SECOND` so it stalls out sooner.
- Does one 4-POLLEN volley tip the CELL?
- 2 Tips: does the push in plus the strafe right take all 4 GARDEN POLLEN? Does the 179° turn at the end of the lane path finish inside the 3° tolerance quickly? Does the dropdown, dropping 0.6 s in (`DROPDOWN_DROP_DELAY_SECONDS`), clear the wall? Is the FIArm down in 0.4 s (`FIARM_SETTLE_SECONDS`)? Do 4 preload POLLEN fit fully in with the blocker open? Does the FIArm clear each FLOWER from the stage (2.9 in, from the old dropdown's swing)?
- Is `SHOT_FEED_SECONDS` (4 s Preload + Park, 1.5 s 2 Tips) long enough to empty 4, and does the last ball clear before the blocker shuts (`SHOT_SETTLE_SECONDS`)?
- Turret straight at INIT, as for every shooting OpMode.
- The autos ran at LM3 and in practice; the changes since (REPORT of USTXCEGDM3) have not run on the robot.
