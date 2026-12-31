# LOGS.md

Every log the robot writes: how it's made, where it lives, how it moves to this computer, how it's stored in git and read.
**Logs live in `logs/` in this repo, tracked in git and pushed**, never left on the Control Hub. Paths are in one place:
`go/internal/logdirs`.

## Kinds (robot `/sdcard/FIRST/data/<Kind>/` = here `logs/<Kind>/`)

| Kind | Written by | Read with |
|---|---|---|
| `RobotLog/<time>-<OpMode>/` | every TeleOp, auto, tuner (`Utility/Recording`): `frames.bin`, `channels.tsv`, `events.tsv`, `meta.tsv` | `bb robotlog`, `bb flywheel-fit`, `bb turret-fit`, `bb shot-video`, `bb tune-loop`, `bb match-review` |
| `TemporalLog/<time>/` | Temporal Log Red, SHT: `events.bin`, `keys.tsv` | `bb temporal`, `bb shot-video link` |
| `HardwareMonitor/sessions/<time>_<OpMode>/` + `index.csv` | every OpMode (`MonitorOpModeHook`) | web viewer (offline: needs the `.gz` files unpacked), `bb profile import-monitor` |
| `TunerTeleOp/<time>/` | TunerTeleOp: `loop.csv`, `meta.csv` | `bb tuning` (TunedConstants) |
| `TurretAutotune/<time>/`, `DriveAutotune/<time>/` | the autotuners: `result.csv` + trials | `bb tuning`, `bb turret-fit` |
| `ShooterHyperTuning/<time>/` | SHT: `gains.csv`, `balls.csv`, `bursts.csv`, `findings.md` | `bb tune-loop`, `findings.md` by hand |
| `FlywheelAgent/{agent,human}/<time>/` | Flywheel Autotuner (`agent`; `human` = old Human Tuner sessions) | `bb flywheel-agent`, `bb flywheel-fit compare` |
| `MatchLoadTuner/<time>/` | Match Load Tuner: `result.properties` + a report (duty, holds, voltage fit) | `bb match-load` (apply -> MatchLoadConstants) |

## Moving logs off the robot (the agent does this, unasked, whenever the robot is on adb)

`./bb logs move`:
1. lists every file in every kind on the robot with its md5;
2. pulls what isn't here yet; checks every file's md5 here against the robot's;
3. gzips the big files (`frames.bin`, `events.bin`, `events.csv`, `system.csv`, `motors.csv` over 1 MB; ~10× smaller), checking
   the md5 after packing;
4. deletes from the robot only run folders whose every file verified, except what the robot reads back (newest SHT session,
   `FlywheelAgent/latest-wheel.properties`) and anything written in the last 60 s (an OpMode running);
5. ends with **"ALL LOGS LOADED ... Safe to unplug."** or **"NOT SAFE TO UNPLUG"** and what failed. Tell the user that line,
   word for word.
- `copy` = the same without deleting; `status` = robot vs here. Unknown folders on the robot are copied to `logs/_other`, never
  deleted. The build (`bb tuning`) still copies new tuner results and runs into `logs/` (never deletes).

## Storage

- Git-tracked, pushed. Big files are `.gz` (GitHub refuses files over 100 MB; `bb logs compress` warns over 90 MB). Everything
  that reads them takes either form: `logdirs.ReadBytes` / `ReadText` / `Open` in the tools, `Csv_readLines` / `Csv_readBytes` in
  `go/sim`. A new reader of these files must too.
- Size: ~10 MB per match of RobotLog + monitor after packing. If the repo nears ~2 GB, ask Pranav before moving old seasons out
  (git history keeps them anyway).
- Robot clock is wrong (runs named 2028-...): order by name, not by date. The tuners name a run after the newest one the code uses (`RunFolder`), so a clock set right hides none.

## What one RobotLog row is

`recorder.sample()` runs at the top of a loop, right after the hub read. Anything read live there (`turret.position`) is this loop's; everything the code computed (`turret.target`, `volts`, `raw_velocity`,
`flywheel.power`, `drive.wheel_*`, the pose) is the loop before's. To pair a turret angle with what was made of it, take target / volts / rate from the **next** row; the volts left ~0.62 of a loop (0.019 s) after that
angle was read. Taking a row as one moment made the Sim's turret a loop too quick and `turret.error` too small while turning (6.5 for 11.6 deg over 150 deg/s). Checked twice: `turret.p` worked back (35 ms, 47 TeleOps) and
HardwareMonitor's `events.csv`.
- Runs since 2026-12-30 have the pair: `turret.used_position` / `used_error` (one loop), `turret.read_time`, `turret.sent_time`, `drive.sent_time`.
- `power.battery_v` is ~0.5 s old, `flywheel.volts` is the supply every loop. `amps.<motor>` + `_age`: HardwareMonitor's last sample of each motor.
- `intake.state` said 0 while shooting until 2026-12-30 (now 2): for duty use `intake_motor.target`.
- HardwareMonitor called the turret's encoder `lf`, like the wheel whose port it's in: velocities of `lf` in older sessions are the turret's. Now `turret_encoder`.

## Making a new log

- On the robot: write under `AppUtil.ROBOT_DATA_DIR/<Kind>/<yyyyMMdd-HHmmss>/` with at most one low-priority writer thread,
  reused buffers, no per-loop allocation (AGENTS.md conventions). Prefer adding channels to `RobotLog` (`RobotRecording`) over a
  new kind.
- A new kind: add it to `logdirs.Kinds` (+ `KeepNewest` / `KeepFiles` if the robot reads it back), its folder constant, this table, and the
  sets in `go/internal/tools/tuningpull/pull.go` if a build step needs it. Big binary files: add the name to `logdirs.GzipNames` and make every reader
  `.gz`-aware.

## Reading and learning from logs

- After every move: the new runs are evidence. `bb check` flags them per `evolution/*.md`; learn them (EVOLUTION.md).
- Match play: MATCH_REVIEW.md ties runs to the livestream. Tuning: TUNE_LOOP.md, FLYWHEEL_AGENT.md.
