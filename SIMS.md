# SIMS.md

What the sims know, where that knowledge comes from, and how to keep them honest. Commands: [Sim/README.md](./Sim/README.md),
[AGENTOPS.md](./AGENTOPS.md). Profile entries: [Sim/PROFILE.md](./Sim/PROFILE.md).

## Kinds

- **Physics + predictions** (`Sim/src/main/.../physics`, `robot`, `predict`): drive, launcher, ball flight, battery, odometry,
  loop timing, static/disconnects. Read numbers from `Sim/data/robot_profile.db` (source-ranked: measured > manual > sim >
  placeholder; never `--force`).
- **Code in the loop**: TeamCode's own pure-Java classes (list in `Sim/build.gradle.kts` `copyTeamCodeSources`) run on
  `SimClock` against sim hardware (`robotcode/`). This is the one that tests our code. A class added to that list must not call
  hardware beyond `Sim/src/ftcStubs`.
- **Tests** (`./gradlew :Sim:test`), by area:
  - turret: `TurretControllerTest`, `TurretAutotuneTest`, `TurretBatteryTest`, `TurretRouteTest`, `TurretTuningPullTest`;
  - flywheel/shots: `FlywheelBurstTest`, `FlywheelAgentTest`, `FlywheelVelocityModelTest`, `ShotSolverTest`,
    `LauncherCapabilityTest`, `HyperTuningTest`;
  - drive: `DriveCodeTest`; general: `CodeInTheLoopTest`, `PhysicsTest`, `PredictTest`, `ProfileDbTest`, `UndeterminablesTest`.
  - Known failing (pre-existing, not regressions): `FlywheelBurstTest.oldSystemMissesLikeTheVideo`,
    `TurretControllerTest.deadEncoderIsCaught`. Any other failure is yours.

## Where models come from (reality in)

| Model | From | Tool |
|---|---|---|
| flywheel plant (accel/V, coast, lag, kv, balls) | robot logs, Agent Tuner identify | `flywheel_fit.py fit` -> `tuning-data/flywheel-fit/plant.properties` |
| distance -> speed table | geeg's table + CAD exit heights + ball flight + where it scored | `flywheel_table.py table` (docs/FLYWHEEL_TABLE.md) |
| turret plant | turret logs, Turret Autotuner | `turret_fit.py fit/export`, `profile import-autotune`; the tests' `TurretPlants` = sudoxE's 2026-12-10 autotune (speed/accel/coast still the old robot's, in degrees) |
| shot window | field figures + video marks | `field_geometry.py`, `shot_video.py` |
| robot build numbers | CAD / measured | profile `manual` / `measured` entries |

The old robot's logs (2028-05-xx) are still the flywheel/turret data: sudoxE has none yet. Say so when quoting a sim number.

## Rules
- A mechanical change (wheel count, inertia, gearing, motor) invalidates the plant a sim was fitted on: record it in REALITY.md
  first, re-identify on the robot (the autotuner's IDENTIFY), re-fit the Sim's plant, then trust the sim again. 2026-12-10: a 3rd
  flywheel wheel went on unrecorded; the logs alone couldn't show it (evolution F23).

- A sim result is a prediction, the robot decides (SYSTEM_EVOLUTION.md). After a robot run: `flywheel_fit.py compare` /
  `turret_fit.py` and write what differed and why in the system md or DEV_NOTES.
- New control logic: pure-Java class + add it to `copyTeamCodeSources` + a test, before it goes on the robot.
- A robot change in REALITY.md that a sim models (ratio, mass, motor count) updates the profile (`manual`) and the sim's
  constants in the same turn.
