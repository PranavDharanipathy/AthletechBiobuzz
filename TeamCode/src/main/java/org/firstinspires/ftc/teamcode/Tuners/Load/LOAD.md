# Match load for tuners

`MatchLoad` runs the mechanisms a tuner doesn't own at their match duty: their hub traffic, some current, the turret swinging. **It is not a match's load**: with the one-motor wheel 2.1-2.9 A and 12.3-13.0 V mean (four tuner runs 06-10..06-12), an LM3 TeleOp 9-13 A and 11.0-11.6 V (six runs; the monitor's charge says the same). The drive (6-9 A) and balls in the intake are missing. That hardly matters to what is tuned: the turret servos sit on the hubs' regulated 5 V (13:18: 5.13 V +-0.004 while the battery fell to 9.9), flywheel and drive tuners work in volts, and turret gains tuned at 12, 23 or 34 ms loops play the same (Sim, 4.0-4.4 deg). So no stronger load; the last check of a tune is the full TeleOp or the SHT. The one **Match Load Tuner** measures the match the duty comes from.

## MatchLoad (inside every tuner)

- `MatchLoad.tuning(Part...)`: the parts the tuner drives itself (never touched). `Part`: FLYWHEEL, TURRET, INTAKE, BLOCKER, FIARM, DROPDOWN. The drive is never loaded (it would move the robot).
- `.from(TeleOpBaseOpMode)` / `.with(obj)` reuse hardware the tuner already made; `.build(hardwareMap)` makes the rest.
- `warning(when)`: a line for INIT that says what will move by itself. Every tuner shows it. The Turret and Drivetrain Autotuner start the load only once the driver has picked / pressed A (2028-06-12 04:34: 17 s of wheel and intake under "nothing moves until then").
- `start()` at START (never INIT), `update()` every loop, `stop()` at stop (safe mid-OpMode: target 0 = 0 power). `toggle()`, `describe()` for telemetry. `ENABLED` off pauses it (nothing powered); back on resumes it.
- Duty (`MatchLoadConstants`):
  - flywheel at `FLYWHEEL_VELOCITY` on its own controller;
  - intake at `INTAKE_VELOCITY` for `INTAKE_DUTY` of every `INTAKE_CYCLE_SECONDS`; dropdown always down (as in the match);
  - turret follows `AimProfile`, a match-like aim: still / moving segments (exponential, means `TURRET_STILL_SECONDS` / `TURRET_MOVE_SECONDS`), each move at a log-normal rate (`TURRET_RATE_MEDIAN`, `TURRET_RATE_SIGMA`, cap `TURRET_MAX_RATE`) fed forward like the Shooter, inside `TURRET_HOLD_DEGREES` ± `TURRET_SPAN_DEGREES`, seeded (same every run). `TURRET_MOVES` off = the old hold at `TURRET_HOLD_DEGREES`;
  - blocker shut, FIArm up.
- Where the numbers come from (2028-05-15 match TeleOps, 9 runs, 2317 s; `MatchLoadMeterTest.realMatchesGiveTheDutyMatchLoadUses`):
  - intake on 0.729 of the time, ~6.5-6.7 s per on/off cycle (was 0.5 of 4 s, a guess);
  - aim moving 0.59 of the time at a median 56 deg/s (p10 10, p90 220), over the whole travel (p5 -177, p95 176 deg); the profile's inputs (0.32 / 0.32 s, 72 deg/s, 1.2) measure the same through the same meter (`AimProfileTest`). The turret used to hold still. LM3 (six runs, 713 s) was close: intake 0.67 of 6.1 s, aim moving 0.70 at 62 deg/s;
  - flywheel target 1468 (old table); blocker open 0.105 (0.9 s, 6.4 a min), FIArm down 0.06.
  - Hub current split (least squares on those runs, R² 0.47): intake 3.5 A, flywheel 2.3 A, drive 2.0 A, turret motion 0.55 A of 7.7 A mean (05-15 robot).
  - Not loaded: ball contacts (blocker stays shut so no ball is fired by a tuner) and the drive.
- `record(recorder)` logs `load.running`, `load.intake_on`, each part's speed/angle, `load.turret_aim_deg/_rate`, `load.turret_volts` and `load.turret_frozen`. A loaded turret that is cut off or turns slowly says so on the screen (06-10 22:01: it stood for 2 min and nobody knew).
- Run tuners that load the intake or turret on a clear field: the dropdown drops, the intake pulls in what it meets, the turret swings ±120° (±155 until 2026-12-30: it coasted to 171, in 85-100 ms loops to 189, the chain ends at 165-183; `TurretChainTest`. Alone that passed by luck of the seeds: 9000 runs of 5 min, in 85-100 ms loops or with one of 0.3 s it still got to 170-190). So the ends of the swing + 5° are the ends of the travel to the controller while the load runs (`AimProfile.fence` through `TurretBase.overrides`), and it slows down for them. 900 runs, 20-100 ms loops, ours, a faster and a half-speed turret: 134° at most, the same with the logs' share of long loops, 149° with 25 times that (long loops up to 0.34 s; the logs' longest is 0.56 s, and with those 2 of 2880 runs passed 165°, 189° at most). The aim is the same; the turret lags it more in the last ~40°.
- Each part is a `LoadPart`; a new mechanism = a new `LoadPart` + a `Part`. When it runs is `LoadSchedule` (pure, `LoadScheduleTest`).

Used by: Turret Autotuner and Turret Manual Tuner (TURRET, and FLYWHEEL so it stands still: held at 1450 on the two-motor shooter it takes ~8 A, 2-3 Ah in an 18 min tune; B toggles the load in the Manual one), Drivetrain Autotuner (nothing: drive only), Flywheel Voltage Filter Tuner (FLYWHEEL), Flywheel Manual Tuner (FLYWHEEL, BLOCKER, INTAKE, DROPDOWN: dashboard `SHOOT`, `RUN_INTAKE`), General Velo Motor Tuner (the motor named), Intake Tuner (INTAKE). The Flywheel Autotuner uses no load. TeleOp-based tuners (SHT, Match Load Tuner) already run everything.

## Match Load Tuner (`MatchLoadTuner`, group tuning)

Replaces FlywheelLoadTuner and TurretLoadTuner. It is the match TeleOp (dashboard `RED`, false = BLUE), played like a match; nothing to press, STOP saves. `MatchLoadMeter` (pure, `MatchLoadMeterTest`) measures passively, no allocation per loop:
- the duty itself: intake share and cycle, flywheel target, aim motion (moving share, bout lengths, rate median / log spread over a 0.1 s window), blocker, FIArm;
- flywheel hold under load: error once settled, leaving out 0.6 s after each feed (mean, RMS, worst fast/slow, % over the margin);
- turret: holding (aim still) and tracking (aim moving) apart: RMS, worst, % over `TURRET_TOLERANCE_DEGREES`, holding shake and volt flips/s; skipped while the turret is off or its encoder cut off;
- loop (mean, p95, worst), battery (start, min, sag), hub current;
- the flywheel voltage filter fit (`FlywheelVoltageFilterFit` on the flywheel hub's voltage read every loop; one extra hub read a loop, its cost reported as `fit.read_ms`).

Saves `/sdcard/FIRST/data/MatchLoadTuner/<time>/result.properties` + `report.md`. `bb logs move` (or the build) brings them to `logs/MatchLoadTuner/`. Then `./bb match-load list | show | apply [--last N] [--voltage] [--dry]`: apply pools sessions with >= 60 s of play into `MatchLoadConstants` (turret profile inputs scaled from what was measured, `REF` in the tool); `--voltage` also writes the newest trusted fit into `FlywheelConstants`. The turret voltage-compensation A/B of the old TurretLoadTuner is gone: `TURRET_VOLTAGE_COMPENSATION` is decided off (regulated servo rail).
- Safety: the turret load swings only once `TunedConstants.TURRET_CALIBRATION` is set (the Turret Autotuner's CALIBRATE, pulled):
  on an uncalibrated ticks/deg a +-120 deg swing could be ~480 deg real. Until then it holds `TURRET_HOLD_DEGREES`.
