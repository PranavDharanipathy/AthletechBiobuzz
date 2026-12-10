# Match load for tuners

Tuning one mechanism with the rest off gives the wrong battery sag and hub current: gains tuned that way are off in a match. `MatchLoad` runs every mechanism the tuner doesn't own at its match duty, so the tuned one sees match supply.

- `MatchLoad.tuning(Part...)`: the parts the tuner drives itself (never touched). `Part`: FLYWHEEL, TURRET, INTAKE, BLOCKER, FIARM, DROPDOWN. The drive is never loaded (it would move the robot).
- `.from(TeleOpBaseOpMode)` / `.with(obj)` reuse hardware the tuner already made; `.build(hardwareMap)` makes the rest.
- `start()` at START (never INIT), `update()` every loop, `stop()` at stop (safe mid-OpMode: target 0 = 0 power). `toggle()`, `describe()` for telemetry.
- Duty (`MatchLoadConstants`): flywheel at `FLYWHEEL_VELOCITY` on its own controller, turret holding `TURRET_HOLD_DEGREES`, intake at `INTAKE_VELOCITY` for `INTAKE_DUTY` of every `INTAKE_CYCLE_SECONDS` (0.5 of 4 s: pulsed like intaking, not a steady drain), blocker shut, FIArm up, dropdown down while the loaded intake runs, else up. `ENABLED` off pauses it (nothing powered); back on resumes it.
- `record(recorder)` logs `load.running`, `load.intake_on` and each part's speed/angle, so a log shows the load really ran.
- Run tuners that load the intake on a clear field: the dropdown drops and the intake pulls in anything it meets.
- Each part is a `LoadPart` (start/update/stop/status/record); a new mechanism = a new `LoadPart` + a `Part`.
- When it runs (start, pause on `ENABLED` off, resume, stop, toggle, intake duty) is `LoadSchedule`, pure Java, Sim-tested (`LoadScheduleTest`).

Used by: Turret Autotuner (owns TURRET), Turret Manual Tuner (TURRET; B toggles the load), Drivetrain Autotuner (nothing: drive only), Flywheel Voltage Filter Tuner (FLYWHEEL), Flywheel Manual Tuner (FLYWHEEL, BLOCKER, INTAKE, DROPDOWN: dashboard `SHOOT`, `RUN_INTAKE`), General Velo Motor Tuner (the motor named), Flywheel Autotuner (FLYWHEEL, BLOCKER, INTAKE, DROPDOWN), Intake Tuner (INTAKE). TeleOp-based tuners (SHT, load/interpolation/shot gate tuners) already run everything.
