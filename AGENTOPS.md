# AGENTOPS.md

Operational playbook for building, deploying, running and verifying changes.
Referenced by [AGENTS.md](./AGENTS.md).

## Prerequisites

- Android Studio (current stable) with Android SDK **API 36** installed.
- NDK `21.3.6528147` (pinned in `build.common.gradle`).
- A Robot Controller device (Control Hub or an Android phone running the RC app)
  for on-robot deploys.
- Go 1.27+ for `bb` (sims, tests, checks, tools; [go/README.md](./go/README.md)). A robot build works without it, but then new tuner
  results don't get into the constants (it says so in a box).

## Build

From the repo root:

```bash
./bb cycle                                 # after every edit: does TeamCode compile, tests, every check. No apk
./bb apk                                   # the real app (gradle :TeamCode:assembleDebug, offline first)
./gradlew :TeamCode:assembleDebug          # the same by hand
```

Every Gradle build first runs `bb tuning`: new tuner runs off the robot (if one is on adb) into `logs/`, then into the constants.
`-PskipTuningPull=true` leaves adb alone.

Always invoke Gradle as `./gradlew`, including on Windows. A bare `gradlew` fails in
PowerShell, which does not execute from the current directory without an explicit
`./` prefix. `./gradlew` works in PowerShell and Git Bash alike.

First build after the SDK/dependency bump will re-resolve Pedro Pathing, FTC
Dashboard and commons-math — it needs network access to Maven Central and
`https://repo.dairy.foundation/releases/`.

## Deploy to the robot

- Preferred: Android Studio **Run** on the `TeamCode` configuration with the
  Robot Controller connected via USB (or Wi-Fi ADB to the Control Hub).
- CLI: `./gradlew :TeamCode:installDebug` with the device attached.
- The APK's `applicationId` is `com.qualcomm.ftcrobotcontroller`; it replaces the
  stock RC app on the device.

## Run & tune

- Select OpModes on the Driver Station from the `@TeleOp` / `@Autonomous` groups.
- **FTC Dashboard**: with the robot on its Wi-Fi, browse to
  `http://192.168.43.1:8080/dash` (Control Hub) to see live telemetry and edit
  `@Config` values. Tuning OpModes live in `TeamCode/.../Tuners`.
- **Pedro Pathing**: path/localizer tuners also surface through Dashboard; keep
  tuned constants in `Constants/`.
- **Drivetrain Autotuner** (tuning group): the robot drives itself for about a minute (forward/back, strafe, spin, then
  shoves itself while holding), with about 3 ft clear every way. Any stick or B stops it. The result goes into
  `TunedConstants.DRIVE_*` on the next build. Run it again after drivetrain changes or if the hold feels soft or twitchy.
- **Shooter Hyper Tuner** (tuning group): play it like a match. Flywheel gains keep changing, and sessions land
  in `logs/ShooterHyperTuning/` on build. Read `findings.md`, then follow `Tuners/ShooterHyperTuning/SYSTEM_EVOLUTION.md`.
  Never change a match default from one session.
- **Temporal Log Red** (A_Match): the RED TeleOp with everything logged against time (every read/write with value and
  duration, every variable change, decisions).
  - **Read a session:**
    1. `./bb temporal pull`
    2. Then `summary latest`, `decisions latest`, or `csv latest --grep flywheel -o out.csv` (see `--help`).
  - Sessions are big (hundreds of KB/s) and go to `logs/TemporalLog/`, which is git-ignored.
  - Its `temporal.watch_us` record is the logging's own cost per loop.
- **Limelight Lab** (live vision tuning; moves nothing): run the `Limelight Lab` OpMode
  (Diagnostics). While it runs, the hub forwards ports 5800-5809 to the Limelight, so a laptop
  on the robot's Wi-Fi gets the web UI at `http://192.168.43.1:5801`, the stream at `:5800` and
  REST at `:5807`. Drive it with `./bb limelight ...` (find, watch, get, set, sweep,
  record, inputs, pull, push, snap). Pipelines and SnapScripts live in
  `TeamCode/src/main/assets/limelight/p<index>_<name>.json|.py`. `push` backs up the camera's
  pipelines into `tools/out/` first and asks before overwriting; hold A+B in the OpMode does the
  same upload from the APK. An agent with Claude in Chrome can open the web UI and tune with the
  user; see `Systems/Vision/README.md` Part 6. Never run `push --yes` or `set --save` without the
  user asking: both overwrite tuned pipelines on the camera.

## Sims and the robot profile (desktop, no robot needed)

From the repo root. Paths given to the commands are relative to the `Sim/` folder. Full list: `./bb sim help`.

```bash
./bb profile report                          # what is filled / missing
./bb profile set robot.mass_kg 13.4 --source measured
./bb profile import-monitor C:/path/to/HardwareMonitor     # after adb pull
./bb profile import-shots data/my_shots.csv
./bb profile import-disconnects data/my_disconnects.csv    # one row per match / disconnect
./bb profile export --format json            # for engines without SQLite
./bb profile import-autotune                 # newest Turret Autotuner run -> turret.* (measured)
./bb sim all --save                          # drive, localization, loop, launcher, esd -> profile
./bb sim loop                                # loop timing only
./bb sim esd                                 # static charge + disconnects only
./bb sim turret --assume                     # robot's real turret code vs a sim turret
./bb sim flywheel --assume                   # robot's real Flywheel + ShotGate vs sim flywheel
./bb sim predict shot --distance 2.0 --ball pollen
./bb sim predict loop --sensor-reads 3 --motor-writes 6    # what-if on the loop
./bb sim predict disconnect --humidity 20 --strap 0
./bb test                                    # the tests
```

**Running sims yourself (agents):**

- `--assume` makes every sim runnable today. It copies the shared profile to
  `out/assumed_profile.db`, fills only the missing entries with PLACEHOLDER examples, and runs
  there. Real values win, the shared profile isn't touched, and the output lists every placeholder used.
  Report those placeholders with any number you quote.
- `sim turret` / `sim flywheel` are **code in the loop**: they run the robot's real classes
  (`TurretController`, `TurretAutotuneEngine`, `Flywheel`, `ShotGate`, `Encoder`, `VoltageCompensator`,
  the `Constants` they read), translated from TeamCode's Java on every run, against the SDK stand-ins in
  `go/translate/stubs`. To try a robot-code change, edit TeamCode and rerun. `--loop-ms` / `--loop-jitter` set the robot loop time.
  Traces (CSV) go to `Sim/out/`.
- To bring a new TeamCode class into the sims, add it to `go/translate/robot-files.txt`. It must not touch hardware beyond the stand-ins. Read time through
  `Utility/Clock`, not `System.nanoTime()`, so the sim can drive it.

- Results and HTML reports go to `Sim/out/` (ignored by git). `profile report --html` charts
  every curve in the profile.
- Trying things without real data: use a scratch profile,
  `./bb profile init --example --db out/example_profile.db`, then pass the same `--db` to `sim`.
  Never run `--example` against `data/robot_profile.db`.
- After changing `go/sim/catalog.go`: `bb profile init` (adds new rows, keeps values) and
  `bb profile docs` (regenerates `Sim/PROFILE.md`). Commit both the code and the updated DB.
- `sim esd` is most of `sim all` (`--trials` sets Monte Carlo trials per
  point, default 1000, and scales how many matches `sim esd` plays).
- Missing inputs stop a sim with a list of keys and how to set them. That is expected
  until the profile is filled in. Add `--assume` to run anyway on placeholders (see above).
- When you set a profile value, say where it came from: `bb profile set <key> <value> --source manual
  --note "CAD 10-31: ..."`. The note is stored with the value.

## Verify

- `bb build` and `bb cycle` compile and test; only `bb apk` (or Gradle) shows the app itself builds.
- Compilation is **not** proof the robot behaves — an agent cannot confirm runtime
  behavior. State clearly what was built vs. what still needs a human to run.
- After dependency or SDK changes, do a clean build to catch resolution/merge
  issues: `./gradlew clean :TeamCode:assembleDebug`.
- Sim changes: `./bb cycle`, then rerun the affected sim on a scratch profile and
  look at its `Sim/out/<sim>/report.html`. Sim numbers are only as good as the inputs: say
  which inputs were placeholders.
- Lint/merge problems surface in `build/reports/` — check the problems report if a
  configuration phase fails.

## Safety rules for agents

- Never deploy or run an OpMode on the physical robot autonomously — a human must
  be present and initiate it.
- Treat changes to drive constants, motor directions, and servo ranges as
  high-risk; confirm with the user before editing.
- Do not commit secrets. Signing uses the shared `libs/ftc.debug.keystore` for
  debug; release signing reads `APK_SIGNING_*` environment variables.

## Housekeeping

- `./gradlew clean` clears module `build/` output. `go/.bb` holds everything `bb` keeps and can go any time.
- Don't commit `.gradle/`, `build/`, or `local.properties` (already covered by
  `.gitignore`), `Sim/out/` (`Sim/.gitignore`), or `go/gen/` and `go/.bb/` (`go/.gitignore`).
