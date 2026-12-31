# ARCHITECTURE.md

How the code is shaped and why. Details per system live in the folder mds ([CONTEXT.md](./CONTEXT.md) routes).

## Modules

- `TeamCode`: the robot app (Android). Everything we write for the robot.
- `go/`: everything else, one Go program `bb` ([go/README.md](./go/README.md)): physics, the robot profile DB, **code in the loop** (TeamCode's
  pure-Java classes in `go/translate/robot-files.txt`, translated to Go on every run), the tests, code review, `evolve`, and the tools
  for the robot's data (logs, fits, video review, apply-to-code). They read `logs/` and write constants back into `Constants/`.
- `Sim/`: the profile DB, the measured robot, templates. [SIMS.md](./SIMS.md).
- `FtcRobotController`: vendor, never edited (one manifest exception, DEV_NOTES).

## Layers in TeamCode (dependencies only point down)

1. **OpModes**: `TeleOp/`, `Autonomous/Autos/`, `Tuners/`, `Testing/`. Wire mechanisms, read gamepads, own the loop.
2. **Robot / commands**: `Systems/AthletechRobot` (the one NextFTC `NextRobot`) and `Autonomous/AutoSubsystems` (Ivy commands
   over the mechanisms). `TeleOpBaseOpMode` is the TeleOps' equivalent.
3. **Mechanisms** (`Systems/*`): one class per mechanism. Hardware passed in as interfaces (`DcMotorEx`, `Servo`), so the Sim can
   hand in fakes.
4. **Pure logic** (no hardware calls): controllers, observers, solvers, engines (`TurretController`, `FlywheelObserver`,
   `ShotSolver`, `FeedGate`, `*Engine`, `HyperTune`). These are what the Sim runs. Keep new control logic here.
5. **Constants** (`Constants/`): every number, `@Config` statics for FTC Dashboard. `TunedConstants` is written by the build
   (tuner results pulled from the SD card).
6. **Utility**: hardware wrappers (`Monitored*`, read caching), `HardwareMonitor`, `Recording` (robot logs), `TemporalLog`,
   `Clock` (robot time; the Sim swaps it), `BetterGamepad`, math.

## Patterns

- **Subsystem proxy**: a mechanism is built twice. The hardware one (`new Blocker(servo)`) and a controller one
  (`new Blocker().asSubsystem()` + `provideComponents(hardwareOne, gamepad, ...)`) whose `update()` reads the gamepad and drives
  the hardware one. `setState` skips repeats, so each write happens only on a change.
- **State enums carry positions**: `XState.getPosition()` / `position(state)` read Constants, so a Dashboard edit applies next
  change.
- **One loop**: `HardwareMonitor.get().update()` first (clears bulk caches, times the loop), then follower, then mechanisms,
  then telemetry. No hardware off-thread; at most one low-priority I/O thread (DEV_NOTES threading rule).
- **Shot Cam's link** (`Utility/ShotLink`, Flywheel Shot Tuner only): `ShotLink` thread on port 31666, `PadWatch` on the SDK's packet threads, all decisions in
  the pure `Tuners/FlywheelAgent/CameraBurst` on the loop. The laptop wishes, a person's trigger shoots (`Utility/ShotLink/SHOTLINK.md`).
- **Everything recorded**: `RobotRecording.<mechanism>(recorder, ...)` channels read cached state only.
- **Tuners run at match load** (`Tuners/Load/MatchLoad`), so the battery and hub current match a match.

## Data loop (robot -> code)

robot run -> SD card (`RobotLog`, tuner folders, `TemporalLog`) -> `bb logs move` (or the build) into tracked `logs/`
(LOGS.md) -> `bb` fit/review tools ->
constants (`TunedConstants`, or `apply` into `Constants/`) and Sim models (`tuning-data/*/plant.properties`, profile DB) -> sims
check -> robot.

## Bring-up ladder

`Testing/*` single-mechanism tests -> **`Testing/WIPTest`** (everything working so far, plain) -> tuners -> match TeleOps and
autos. WIPTest always matches the robot (CONTEXT.md duty 1).

## Branches

`main` = the working robot. Parked work lives on named branches (AGENTS.md "Branches", e.g. `v2shooter`).
