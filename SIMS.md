# SIMS.md

What the sims know, where that knowledge comes from, and how to keep them honest. Commands: [Sim/README.md](./Sim/README.md),
[AGENTOPS.md](./AGENTOPS.md). Profile entries: [Sim/PROFILE.md](./Sim/PROFILE.md).

## Kinds

- **Physics + predictions** (`go/sim`): drive, launcher, ball flight, battery, odometry,
  loop timing, static/disconnects. Read numbers from `Sim/data/robot_profile.db` (source-ranked: measured > manual > sim >
  placeholder; never `--force` except for `import-plant` replacing the old robot's measurements).
- **Code in the loop** (`go/sim/simcode`): TeamCode's own pure-Java classes (`go/translate/robot-files.txt`), translated to Go on every
  run, on `SimClock` against sim hardware. This is the one that tests our code. A class added to that list must not call
  hardware beyond `go/translate/stubs`.
- **Tests** (`go/simtest`, `./bb test`), by area:
  - turret: `TurretControllerTest`, `TurretAutotuneTest`, `TurretBatteryTest`, `TurretRouteTest`, `TurretTuningPullTest`;
  - flywheel/shots: `FlywheelBurstTest`, `FlywheelIdentifierTest`, `WheelTuneEngineTest`, `ShotTuneEngineTest`, `ShotTableFitTest`, `FlywheelVelocityModelTest`, `ShotSolverTest`,
    `LauncherCapabilityTest`, `HyperTuningTest`;
  - drive: `DriveCodeTest`; general: `CodeInTheLoopTest`, `PhysicsTest`, `PredictTest`, `ProfileDbTest`, `UndeterminablesTest`.
  - Failing since the Sim got truer (2026-12-30): `DriveCodeTest.noisySensingGetsASofterHoldThatStillWorks`, `DriveCodeTest.autotuneStaysInItsRoomAndHoldsOnEverySeed`,
    `DriveAutotunePromiseTest.itMeasuresTheTraction`, `TurretRingingReplay.scaledKpAndLeadStopTheRinging`, `CodeInTheLoopTest.flywheelExpectsTheBall`: why, see `evolution/robot.md` D-sim.
  - Known failing (2026-12-29): `FeedGateTest.waitingForTheDipPutsMoreBallsIn` (the wheel's drag, left failing on purpose; since the battery fix in other lines than `known-failures.txt` says). 6 skip without
    their environment variable. Any other failure is yours.
- **Searches** (`bb evolve`): many values of a constant, or versions of the code, through the same sims at once, judged on held-out seeds.

## The robot in the Sim is sudoxE as measured

`Sim/data/sudoxe_plant.properties` holds every plant number with the runs it came from: wheel, balls, battery, loops, turret, drive delay, and the frame,
drivetrain, mass, inertia and launcher from CAD (`cad.` keys, profile `manual`; `db.` = measured). Nothing else
may hold one (`MeasuredPlant.get`). `Config.geeg()` in the flywheel tests is the old robot, only for replays of its own video. `SimPlantSyncTest` fails if
the plant, the robot code's models and the profile DB drift apart.

**What the Sim still doesn't run** (so a green suite says nothing about them): `Shooter`, `Blocker`, `TurretBase`, `Intake*`, `Dropdown`, `FIArm`,
`Drivetrain`, `SoftPoseLocalizer`, `PoseGuard`, `HubRecovery`, `AutoHandoff`, the Pedro follower, `AthletechRobot`, the autos and the TeleOps. Their pure parts are run: `PoseFilter`,
`WallFix`, `TurretSafety`, `TurretRoute`, `FeedGate`, `Flywheel`, `DriveController`.

**Still not measured on sudoxE** (guesses or CAD): drive motor model (needs a Drivetrain Autotuner run), weight on a scale,
the FIArm's drag on the turret, launch angle and spin.

## Where models come from (reality in)

| Model | From | Tool |
|---|---|---|
| flywheel plant (wheel model, balls) | measured 2026-12-29 on worn belts, Autotuner 20280629-185133 (`fly.` in sudoxe_plant.properties) | `bb flywheel-fit fit`, wheel tuner |
| distance -> speed table | new shooter: ball flight (predicted); then counted bursts | `bb shot-table table` / `fit` (docs/FLYWHEEL_TABLE.md) |
| turret plant | turret logs, Turret Autotuner | `bb turret-fit fit/export`, `bb profile import-autotune`; the tests' `TurretPlants` reads sudoxe_plant.properties |
| ball in the air, tip time, floor bounce | other teams' match videos (vision/data/study), AndyMark; `cad.ball.`, `cad.hive.` | fits of 2026-12-30, not a bb tool |
| shot window | field figures + video marks | `bb field`, `bb shot-video` |
| robot build numbers | CAD / measured | profile `manual` / `measured` entries |

sudoxE's logs start 2028-06-09; 2028-05-xx are geeg's. Say which when quoting a number.

## How close the Sim is to the logs (`bb sim-vs-log --split`, 2026-12-30)

It feeds a run's logged commands into the Sim's models and prints how far they end from the log. A third of the runs is held out by name: numbers
come from the others, and a change stays only if the held-out error falls too. Held-out errors, before -> after:

| What | Before | After | Changed |
|---|---|---|---|
| drive, 1 s ahead (mean off, mostly in, capped at 15) | 5.01 | 3.58 | command delay 0.12 -> 0.04 s (alone: 3.86), strafe 0.70, grip 0.81, spinning mass 1.8 kg |
| drive, rolls on after the sticks are let go | +4.7 in | -0.5 in | same |
| drive, turns on after the sticks are let go | +21.9 deg | +1.7 deg | same |
| battery, once a second | 0.66 V | 0.37 V | 12.8 V, 1.1 V/Ah. The lowest volts of a run got worse: 0.48 -> 0.71 V (7 runs) |
| turret, off 1 s after the aim stops | 0.67 deg | 0.37 deg | start delay 0.113 -> 0.09 s. Past the goal got worse: 2.00 -> 2.35 deg |
| turret in the slow runs, 0.6 s ahead | 11.98 | 7.74 | `turret.weakGain`, `turret.weakMaxSpeed`: `bb sim turret --weak` |
| one loop follows the last | 0.34 | 0.07 | `loop.follows` 0.33. p99 of a loop got worse: 1.6 -> 2.7 ms |
| ball flight, 41 held-out shots of other teams (chi2 over each clip's best air) | +51 | +22 | 24.9 g, Cd 0.44, lift -0.13 |
| launch angle scatter in a burst, 19 held-out balls | 1.0 deg against 2.1 | 2.1 | profile `launcher.exit_angle_variation_deg` |

**Third pass, 2026-12-30** (held-out runs, before -> after; `--split`). The turret lines now use the constants each run had and the robot's own turning, so they aren't the table's.

| What | Before | After | Changed |
|---|---|---|---|
| battery, lowest volts of a run (supply read every loop, 15 runs) | +0.61 V too high | +0.25 V; +0.03 from the run's own charge | 0.113 ohm at once + 0.053 over 12 s, 13.1 V, 0.56 V/Ah, against the motors' own currents (the hubs' reading is 1.5 a second and late) |
| battery, over 15 A | +0.52 V | +0.21 V | same |
| battery, old measure (18 runs) | +0.74 V | +0.29 V | same. Over 15 A on the late current got worse: -0.29 -> -0.43 V |
| turret at normal speed, 0.6 s ahead (20 runs) | 8.8 deg, p90 28 | 7.5 deg, p90 22 | the speed bends toward the top (`turret.bend`), 2300 deg/s^2, dead 0.048 (0.057 from the servos since the evening: evolution T40), lag 0.032 |
| same, 11 WIPTests (10 never used in any turret fit, 05:27 was in the 12-12 one) | 12.1 deg, p90 37 | 7.7 deg, p90 25 | same |
| turret past the goal, robot 2.15 deg (15 runs) | 1.00 deg | 0.59 deg, **worse**; off by 1.99 -> 1.74 a stop | same |

- **Gain 6768 or 5800: both.** The Autotuner measured 6768 at 1.1-1.8 V, where it holds. Above, the servos bend toward ~410 deg/s, so matches looked like 5800 (held out 8.1 deg off -> 7.5 with 5800, 6.8 with the
  bend). `TurretRingingReplay` wants the old controller to overshoot 3 deg on the 19:15 log (robot 4.2): it does 2.7 now. ~0.02-0.03 s more delay from the encoder to the servos would give it back, but the logged volts
  against the logged angle don't show such a delay. Not found: the Sim's turret still rings less than the robot's.
- **Strafe 0.72:** where the Sim goes as far sideways as the robot (0.715 fit, 0.725 held out), nearly all under half power. To settle it: full power sideways for 1.5 s from still (2 s doesn't fit the field), twice each way:
  the Sim says 6 in/s between 0.70 and 0.75 at the end.
- **The old wheel after a ball** isn't the battery: that replay runs on the logged volts. About a third of it was counting (the observer sees two close balls as one, now 1.16 balls a contact): 0.5 s after the last of several balls +42 ->
  +26 ticks/s, one ball +35 -> +28.
- **Turning is too lively:** 83 hard turns from still, first 0.1 s: robot 31.5 rad/s^2, Sim 41. Heavier (11.7 kg, 0.39 kg m^2, grip 0.93) fits a little better (3.91 -> 3.79): weigh the robot.
- **Fresh:** nothing of sudoxE is left that no fit or check has seen. The next runs are the check.

- **Match driver** (static, brownouts): it now stops before it shoots, from 38-63 in, 1 to 4 balls. It fired while rolling in 58 of 65 bursts (logs 3 of 74),
  now in 0 of 379. 24 balls a match instead of 51 (logs: at least 17), 44 in from the CELL (logs 46-48).
- **Checked again on 68 drive runs nobody had fitted the drive, battery or loops to** (06-11 17:45 to 06-12 10:45, before LM3): drive 5.59 -> 3.91 off (1.68 better,
  95 % 1.57-1.78), battery 0.78 -> 0.50 V, turret 1 s after the aim stops 1.03 -> 0.66 deg (its delay was fitted with some of these runs). Worse there: the lowest volts of a run (+0.07 -> +0.81 V too high, 25 runs: don't
  trust the Sim's brownouts) and the turret's open-loop replay (8.66 -> 8.83 deg in the 16 normal runs). Strafe 0.75 fits those runs as well as 0.70 and gets the sideways
  distance right (1.01 against 0.95 of the robot's). Turret gain 5800 replays them better (8.28) with the same overshoot error: only the 19:15 log speaks against it.
- **Refused:** "Turning moves the
  pose 0.4 in/rad" isn't in the odometry: a constant offset in the robot's frame closes over a full turn, and it may be the real turning center.
- **Tests that fail in this world** say something about the robot's code, see `evolution/robot.md` D-sim and `evolution/turret.md`. Don't tune them or the world.
- **Still wrong:** the old one-motor wheel recovers 15-28 ticks/s too fast after a ball; a battery running flat (9 of 50 runs, none at LM3); first ball 0.29 s here, 0.35 s by the robot's observer (two ways
  to measure, not settled); the opening is yes or no, with no rim, pile or tip in it; the cable chain.

## Rules
- A mechanical change (wheel count, inertia, gearing, motor) invalidates the plant a sim was fitted on: record it in REALITY.md
  first, re-identify on the robot (the autotuner's IDENTIFY), re-fit the Sim's plant, then trust the sim again. 2026-12-10: a 3rd
  flywheel wheel went on unrecorded; the logs alone couldn't show it (evolution F23).

- A sim result is a prediction, the robot decides (SYSTEM_EVOLUTION.md). After a robot run: `bb flywheel-fit compare` /
  `bb turret-fit` and write what differed and why in the system md or DEV_NOTES.
- New control logic: pure-Java class + its path in `go/translate/robot-files.txt` + a test, before it goes on the robot.
- A robot change in REALITY.md that a sim models (ratio, mass, motor count) updates the profile (`manual`) and the sim's
  constants in the same turn.
