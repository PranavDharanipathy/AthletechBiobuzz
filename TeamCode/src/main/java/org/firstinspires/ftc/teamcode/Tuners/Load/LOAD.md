# Match load for tuners

Tuning one mechanism with the rest off gives the wrong battery sag and hub current: gains tuned that way are off in a match. `MatchLoad` runs every mechanism the tuner doesn't own at its match duty, so the tuned one sees match supply.

- `MatchLoad.tuning(Part...)`: the parts the tuner drives itself (never touched). `Part`: FLYWHEEL, TURRET, INTAKE, BLOCKER, FIARM, DROPDOWN. The drive is never loaded (it would move the robot).
- `.from(TeleOpBaseOpMode)` / `.with(obj)` reuse hardware the tuner already made; `.build(hardwareMap)` makes the rest.
- `start()` at START (never INIT), `update()` every loop, `stop()` at stop. `toggle()`, `describe()` for telemetry.
- Duty (`MatchLoadConstants`): flywheel at `FLYWHEEL_VELOCITY` on its own controller, turret holding `TURRET_HOLD_DEGREES`, intake at `INTAKE_VELOCITY`, blocker shut, FIArm up, dropdown down if the intake is loaded (it follows the intake), else up. `ENABLED` off = nothing powered.
- Each part is a `LoadPart` (start/update/stop/status); a new mechanism = a new `LoadPart` + a `Part`.

Used by: Turret Autotuner (owns TURRET), Turret Manual Tuner (TURRET; B toggles the load), Drivetrain Autotuner (nothing: drive only), Flywheel Voltage Filter Tuner (FLYWHEEL), Flywheel Human Tuner (FLYWHEEL, BLOCKER, INTAKE, DROPDOWN: dashboard `SHOOT`, `RUN_INTAKE`, `INTAKE_VELOCITY`), General Velo Motor Tuner (the motor named), Flywheel Agent Tuner (FLYWHEEL, BLOCKER, INTAKE, DROPDOWN), Intake Tuner (INTAKE). TeleOp-based tuners (SHT, load/interpolation/shot gate tuners) already run everything.
