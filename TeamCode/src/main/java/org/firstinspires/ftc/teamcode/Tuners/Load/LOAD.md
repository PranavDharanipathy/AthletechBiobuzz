# Match load for tuners

Tuning one mechanism with the rest off gives the wrong battery sag and hub current: gains tuned that way are off in a match. `MatchLoad` runs every mechanism the tuner doesn't own at its match duty, so the tuned one sees match supply. There is no separate load tester: every tuner loads itself, and the one **Match Load Tuner** measures the match the duty comes from.

## MatchLoad (inside every tuner)

- `MatchLoad.tuning(Part...)`: the parts the tuner drives itself (never touched). `Part`: FLYWHEEL, TURRET, INTAKE, BLOCKER, FIARM, DROPDOWN. The drive is never loaded (it would move the robot).
- `.from(TeleOpBaseOpMode)` / `.with(obj)` reuse hardware the tuner already made; `.build(hardwareMap)` makes the rest.
- `start()` at START (never INIT), `update()` every loop, `stop()` at stop (safe mid-OpMode: target 0 = 0 power). `toggle()`, `describe()` for telemetry. `ENABLED` off pauses it (nothing powered); back on resumes it.
- Duty (`MatchLoadConstants`):
  - flywheel at `FLYWHEEL_VELOCITY` on its own controller;
  - intake at `INTAKE_VELOCITY` for `INTAKE_DUTY` of every `INTAKE_CYCLE_SECONDS`; dropdown always down (as in the match);
  - turret follows `AimProfile`, a match-like aim: still / moving segments (exponential, means `TURRET_STILL_SECONDS` / `TURRET_MOVE_SECONDS`), each move at a log-normal rate (`TURRET_RATE_MEDIAN`, `TURRET_RATE_SIGMA`, cap `TURRET_MAX_RATE`) fed forward like the Shooter, inside `TURRET_HOLD_DEGREES` ± `TURRET_SPAN_DEGREES`, seeded (same every run). `TURRET_MOVES` off = the old hold at `TURRET_HOLD_DEGREES`;
  - blocker shut, FIArm up.
- Where the numbers come from (2028-05-15 match TeleOps, 9 runs, 2317 s; `MatchLoadMeterTest.realMatchesGiveTheDutyMatchLoadUses`):
  - intake on 0.729 of the time, ~6.5-6.7 s per on/off cycle (was 0.5 of 4 s, a guess);
  - aim moving 0.59 of the time at a median 56 deg/s (p10 10, p90 220), over the whole travel (p5 -177, p95 176 deg); the profile's inputs (0.32 / 0.32 s, 72 deg/s, 1.2) measure the same through the same meter (`AimProfileTest`). The turret used to hold still;
  - flywheel target 1468 (old table); blocker open 0.105 (0.9 s, 6.4 a min), FIArm down 0.06.
  - Hub current split (least squares on those runs, R² 0.47): intake 3.5 A, flywheel 2.3 A, drive 2.0 A, turret motion 0.55 A of 7.7 A mean. The drive's ~2 A can't be loaded: tuned gains still see ~2 A less than a match.
  - Not loaded: ball contacts (blocker stays shut so no ball is fired by a tuner) and the drive.
- `record(recorder)` logs `load.running`, `load.intake_on`, each part's speed/angle and `load.turret_aim_deg/_rate`.
- Run tuners that load the intake or turret on a clear field: the dropdown drops, the intake pulls in what it meets, the turret swings ±170°.
- Each part is a `LoadPart`; a new mechanism = a new `LoadPart` + a `Part`. When it runs is `LoadSchedule` (pure, `LoadScheduleTest`).

Used by: Turret Autotuner (owns TURRET), Turret Manual Tuner (TURRET; B toggles the load), Drivetrain Autotuner (nothing: drive only), Flywheel Voltage Filter Tuner (FLYWHEEL), Flywheel Manual Tuner (FLYWHEEL, BLOCKER, INTAKE, DROPDOWN: dashboard `SHOOT`, `RUN_INTAKE`), General Velo Motor Tuner (the motor named), Flywheel Autotuner (FLYWHEEL, BLOCKER, INTAKE, DROPDOWN), Intake Tuner (INTAKE). TeleOp-based tuners (SHT, Match Load Tuner) already run everything.

## Match Load Tuner (`MatchLoadTuner`, group tuning)

Replaces FlywheelLoadTuner and TurretLoadTuner. It is the match TeleOp (dashboard `RED`, false = BLUE), played like a match; nothing to press, STOP saves. `MatchLoadMeter` (pure, `MatchLoadMeterTest`) measures passively, no allocation per loop:
- the duty itself: intake share and cycle, flywheel target, aim motion (moving share, bout lengths, rate median / log spread over a 0.1 s window), blocker, FIArm;
- flywheel hold under load: error once settled, leaving out 0.6 s after each feed (mean, RMS, worst fast/slow, % over the margin);
- turret: holding (aim still) and tracking (aim moving) apart: RMS, worst, % over `TURRET_TOLERANCE_DEGREES`, holding shake and volt flips/s; skipped while the turret is off or its encoder cut off;
- loop (mean, p95, worst), battery (start, min, sag), hub current;
- the flywheel voltage filter fit (`FlywheelVoltageFilterFit` on the flywheel hub's voltage read every loop; one extra hub read a loop, its cost reported as `fit.read_ms`).

Saves `/sdcard/FIRST/data/MatchLoadTuner/<time>/result.properties` + `report.md`. `tools/logs.py move` (or the build) brings them to `logs/MatchLoadTuner/`. Then `python -I tools/match_load.py list | show | apply [--last N] [--voltage] [--dry]`: apply pools sessions with >= 60 s of play into `MatchLoadConstants` (turret profile inputs scaled from what was measured, `REF` in the tool); `--voltage` also writes the newest trusted fit into `FlywheelConstants`. The turret voltage-compensation A/B of the old TurretLoadTuner is gone: `TURRET_VOLTAGE_COMPENSATION` is decided off (regulated servo rail).
- Safety: the turret load swings only once `TunedConstants.TURRET_CALIBRATION` is set (the Turret Autotuner's CALIBRATE, pulled):
  on an uncalibrated ticks/deg a +-170 deg swing could be ~680 deg real. Until then it holds `TURRET_HOLD_DEGREES`.
