# SIMS.md

What the sims know, where that knowledge comes from, and how to keep them honest. Commands: [Sim/README.md](./Sim/README.md),
[AGENTOPS.md](./AGENTOPS.md). Profile entries: [Sim/PROFILE.md](./Sim/PROFILE.md).

## Kinds

- **Physics + predictions** (`Sim/src/main/.../physics`, `robot`, `predict`): drive, launcher, ball flight, battery, odometry,
  loop timing, static/disconnects. Read numbers from `Sim/data/robot_profile.db` (source-ranked: measured > manual > sim >
  placeholder; never `--force` except for `import-plant` replacing the old robot's measurements).
- **Code in the loop**: TeamCode's own pure-Java classes (list in `Sim/build.gradle.kts` `copyTeamCodeSources`) run on
  `SimClock` against sim hardware (`robotcode/`). This is the one that tests our code. A class added to that list must not call
  hardware beyond `Sim/src/ftcStubs`.
- **Tests** (`./gradlew :Sim:test`), by area:
  - turret: `TurretControllerTest`, `TurretAutotuneTest`, `TurretBatteryTest`, `TurretRouteTest`, `TurretTuningPullTest`;
  - flywheel/shots: `FlywheelBurstTest`, `FlywheelIdentifierTest`, `WheelTuneEngineTest`, `ShotTuneEngineTest`, `ShotTableFitTest`, `FlywheelVelocityModelTest`, `ShotSolverTest`,
    `LauncherCapabilityTest`, `HyperTuningTest`;
  - drive: `DriveCodeTest`; general: `CodeInTheLoopTest`, `PhysicsTest`, `PredictTest`, `ProfileDbTest`, `UndeterminablesTest`.
  - Nothing is known failing (2026-12-29). Any failure is yours.

## The robot in the Sim is sudoxE as measured

`Sim/data/sudoxe_plant.properties` holds every plant number with the runs it came from: wheel, balls, battery, loops, turret, drive delay, and the frame,
drivetrain, mass, inertia and launcher from CAD (`cad.` keys, profile `manual`; `db.` = measured). Nothing else
may hold one (`MeasuredPlant.get`). `Config.geeg()` in the flywheel tests is the old robot, only for replays of its own video. `SimPlantSyncTest` fails if
the plant, the robot code's models and the profile DB drift apart.

**What the Sim still doesn't run** (so a green suite says nothing about them): `Shooter`, `Blocker`, `TurretBase`, `Intake*`, `Dropdown`, `FIArm`,
`Drivetrain`, `SoftPoseLocalizer`, `PoseGuard`, `HubRecovery`, `AutoHandoff`, the Pedro follower, `AthletechRobot`, the autos and the TeleOps. Their pure parts are run: `PoseFilter`,
`WallFix`, `TurretSafety`, `TurretRoute`, `FeedGate`, `Flywheel`, `DriveController`.

**Still not measured on sudoxE** (guesses or CAD): drive motor model (needs a Drivetrain Autotuner run), weight on a scale, battery resistance from V and I
read together, the FIArm's drag on the turret, launch angle and spin.

## Where models come from (reality in)

| Model | From | Tool |
|---|---|---|
| flywheel plant (wheel model, balls) | measured 2026-12-29 on worn belts, Autotuner 20280629-185133 (`fly.` in sudoxe_plant.properties) | `flywheel_fit.py fit`, wheel tuner |
| distance -> speed table | new shooter: ball flight (predicted); then counted bursts | `shot_table.py table` / `fit` (docs/FLYWHEEL_TABLE.md) |
| turret plant | turret logs, Turret Autotuner | `turret_fit.py fit/export`, `profile import-autotune`; the tests' `TurretPlants` reads sudoxe_plant.properties |
| shot window | field figures + video marks | `field_geometry.py`, `shot_video.py` |
| robot build numbers | CAD / measured | profile `manual` / `measured` entries |

sudoxE's logs start 2028-06-09; 2028-05-xx are geeg's. Say which when quoting a number.

## Rules
- A mechanical change (wheel count, inertia, gearing, motor) invalidates the plant a sim was fitted on: record it in REALITY.md
  first, re-identify on the robot (the autotuner's IDENTIFY), re-fit the Sim's plant, then trust the sim again. 2026-12-10: a 3rd
  flywheel wheel went on unrecorded; the logs alone couldn't show it (evolution F23).

- A sim result is a prediction, the robot decides (SYSTEM_EVOLUTION.md). After a robot run: `flywheel_fit.py compare` /
  `turret_fit.py` and write what differed and why in the system md or DEV_NOTES.
- New control logic: pure-Java class + add it to `copyTeamCodeSources` + a test, before it goes on the robot.
- A robot change in REALITY.md that a sim models (ratio, mass, motor count) updates the profile (`manual`) and the sim's
  constants in the same turn.
