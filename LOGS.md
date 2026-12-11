# LOGS.md

Every log the robot writes: how it's made, where it lives, how it moves to this computer, how it's stored in git and read.
**Logs live in `logs/` in this repo, tracked in git and pushed**, never left on the Control Hub. Paths are in one place:
`tools/logdirs.py`.

## Kinds (robot `/sdcard/FIRST/data/<Kind>/` = here `logs/<Kind>/`)

| Kind | Written by | Read with |
|---|---|---|
| `RobotLog/<time>-<OpMode>/` | every TeleOp, auto, tuner (`Utility/Recording`): `frames.bin`, `channels.tsv`, `events.tsv`, `meta.tsv` | `robot_log.py`, `flywheel_fit.py`, `turret_fit.py`, `shot_video.py`, `tune_loop.py`, `match_review.py` |
| `TemporalLog/<time>/` | Temporal Log Red, SHT: `events.bin`, `keys.tsv` | `temporal_log.py`, `shot_video.py link` |
| `HardwareMonitor/sessions/<time>_<OpMode>/` + `index.csv` | every OpMode (`MonitorOpModeHook`) | web viewer (offline: needs the `.gz` files unpacked), Sim `profile import-monitor` |
| `TunerTeleOp/<time>/` | TunerTeleOp: `loop.csv`, `meta.csv` | Sim `analyzeTuning` (TunedConstants) |
| `TurretAutotune/<time>/`, `DriveAutotune/<time>/` | the autotuners: `result.csv` + trials | Sim `analyzeTuning`, `turret_fit.py` |
| `ShooterHyperTuning/<time>/` | SHT: `gains.csv`, `balls.csv`, `bursts.csv`, `findings.md` | `tune_loop.py`, `findings.md` by hand |
| `FlywheelAgent/{agent,human}/<time>/` | Flywheel Autotuner (`agent`; `human` = old Human Tuner sessions) | `flywheel_agent.py`, `flywheel_fit.py compare` |
| `MatchLoadTuner/<time>/` | Match Load Tuner: `result.properties` + a report (duty, holds, voltage fit) | `match_load.py` (apply -> MatchLoadConstants) |

## Moving logs off the robot (the agent does this, unasked, whenever the robot is on adb)

`python -I tools/logs.py move`:
1. lists every file in every kind on the robot with its md5;
2. pulls what isn't here yet; checks every file's md5 here against the robot's;
3. gzips the big files (`frames.bin`, `events.bin`, `events.csv`, `system.csv`, `motors.csv` over 1 MB; ~10× smaller), checking
   the md5 after packing;
4. deletes from the robot only run folders whose every file verified, except what the robot reads back (newest SHT session,
   `FlywheelAgent/latest-plant.properties`) and anything written in the last 60 s (an OpMode running);
5. ends with **"ALL LOGS LOADED ... Safe to unplug."** or **"NOT SAFE TO UNPLUG"** and what failed. Tell the user that line,
   word for word.
- `copy` = the same without deleting; `status` = robot vs here. Unknown folders on the robot are copied to `logs/_other`, never
  deleted. The build (`pullTuningData`) still copies new tuner results and runs into `logs/` (never deletes).

## Storage

- Git-tracked, pushed. Big files are `.gz` (GitHub refuses files over 100 MB; `logs.py compress` warns over 90 MB). Everything
  that reads them takes either form: Python through `logdirs.read_bytes` / `open_text`, Java through `Csv.readLines` /
  `Csv.readBytes` (Sim). A new reader of these files must too.
- Size: ~10 MB per match of RobotLog + monitor after packing. If the repo nears ~2 GB, ask Pranav before moving old seasons out
  (git history keeps them anyway).
- Robot clock is wrong (runs named 2028-...): order by name, not by date.

## Making a new log

- On the robot: write under `AppUtil.ROBOT_DATA_DIR/<Kind>/<yyyyMMdd-HHmmss>/` with at most one low-priority writer thread,
  reused buffers, no per-loop allocation (AGENTS.md conventions). Prefer adding channels to `RobotLog` (`RobotRecording`) over a
  new kind.
- A new kind: add it to `logdirs.KINDS` (+ `KEEP_*` if the robot reads it back), its folder constant, this table, and the
  build's `pullTuningData` if a build step needs it. Big binary files: add the name to `GZIP_NAMES` and make every reader
  `.gz`-aware.

## Reading and learning from logs

- After every move: the new runs are evidence. `context_check.py` flags them per `evolution/*.md`; learn them (EVOLUTION.md).
- Match play: MATCH_REVIEW.md ties runs to the livestream. Tuning: TUNE_LOOP.md, FLYWHEEL_AGENT.md.
