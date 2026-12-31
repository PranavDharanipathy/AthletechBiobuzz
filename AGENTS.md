# AGENTS.md

Canonical guide for AI coding agents (and humans) working in this repository.
Read this first. Operational procedures live in [AGENTOPS.md](./AGENTOPS.md);
project-specific decisions, gotchas and caveats live in [DEV_NOTES.md](./DEV_NOTES.md).

**Context control: [CONTEXT.md](./CONTEXT.md)** says what to read for each task, the standing duties (done every time, never
asked for) and where new docs go. Knowledge lives in the mds, not in a chat. The guides:
[ARCHITECTURE.md](./ARCHITECTURE.md) (code shape, layers, data loop), [FTC.md](./FTC.md) (hardware, software, firmware),
[SIMS.md](./SIMS.md) (sims and where their models come from), [REALITY.md](./REALITY.md) (the robot as built vs the CAD,
measured values), [EVOLUTION.md](./EVOLUTION.md) (the agent's self-kept knowledge of how each system
really behaves: lessons, versions, what worked and failed, cost-benefit, accuracy; read `evolution/<system>.md` before changing
or tuning a system, update it after any data, unasked), [STRATEGY.md](./STRATEGY.md) (BIOBUZZ rules in numbers, what's worth
scoring, AUTO/TELEOP plans, how to spend build/test time) and [MATCH_REVIEW.md](./MATCH_REVIEW.md) (livestream + logs + FTCScout
-> what went wrong, why, why not fixed before, prevention, fix; `bb match-review`), [LOGS.md](./LOGS.md) (every log: made,
stored in the tracked `logs/` folder, moved off the robot with `bb logs move`, read). **Robot on adb = run `bb logs move`
and tell the user its last line ("ALL LOGS LOADED ... Safe to unplug" or what failed).** All md/txt files: "Every doc in the
repo" below. Check the docs with `./bb check` before ending a turn; `route <file>` names a file's docs.

**Claude skills:** `.claude/skills/` (power, transients, dt, vibration, control, tuning, estimation, motors, Pedro 3, Pinpoint, Limelight,
slothboard, 17 ftc-*). Only descriptions load until used; how loading/unloading works: [.claude/skills/README.md](./.claude/skills/README.md).
Lint/test/switch: `./bb skills check|test|focus|all`.

**Agent mistakes are blocked, not just remembered: [MISTAKES.md](./MISTAKES.md).** Every mistake Pranav had to catch has an entry
and a check in `bb check` (WIPTest coverage that expires, mechanism change -> WIPTest, `bb lint`, test
guard); the Claude Code Stop hook runs it and an ERROR means the turn can't end. Read it before robot-code or robot-data work.

**Big coding jobs run in parallel:** Opus leads and reviews, several Sonnet 5.6 `robot-coder` agents code at once, one owner per
file or one slice of a file (`swarm` skill). How: [CONTEXT.md](./CONTEXT.md) "Coding goes to several agents at once".

**Test integrity is a forced regulation: [TESTING.md](./TESTING.md).** Never weaken, skip, delete or re-fit a test to make it
pass, never tune the Sim's world to suit the code, never report a pass that wasn't. Every weakened/removed/rewritten test needs a
[TEST_LEDGER.md](./TEST_LEDGER.md) entry (`approved: pending`; only the user approves). `bb guard` enforces it: the git
pre-commit hook (`./bb guard install-hook`), `bb check`, and the Claude Code Stop hook in
`.claude/settings.json`. Never bypass them (`--no-verify` included).

## What this is

`AthletechBiobuzzV1` is a **FIRST Tech Challenge (FTC)** robot project for the
**BIOBUZZ** season (2026-2027), built on the **FTC SDK 12.0.0**. It is a standard
`FtcRobotController` Gradle project. Beside it, everything that isn't robot code (sims, tests, checks, tools) is one Go
program, `bb` ([go/README.md](./go/README.md)): `./bb <command>` in Git Bash or on a Mac, `bb` in cmd.

**Every code change goes through the fast loop: [CONTEXT.md](./CONTEXT.md) "The cycle".** At least `./bb cycle` after each edit.

## Modules

| Module | Type | Package / namespace | Purpose |
|--------|------|---------------------|---------|
| `FtcRobotController` | `com.android.library` | `com.qualcomm.ftcrobotcontroller` | Stock FTC SDK app shell. **Do not edit** — it is updated wholesale from upstream. |
| `TeamCode` | `com.android.application` | `org.firstinspires.ftc.teamcode` | The robot app we actually write. OpModes, subsystems, autonomous, tuning. This is what deploys to the Robot Controller / Control Hub. |
| `go/` | Go module `biobuzz`, not in Gradle | `sim`, `simtest`, `internal/...` | `bb`: build check, tests, sims, code review, log and tuning tools. Runs TeamCode's own classes, translated from the Java on every cycle. Never deployed. See [go/README.md](./go/README.md). |
| `Sim/` | data only | | The **robot profile database** (`Sim/data/robot_profile.db`) that game simulators read, the measured robot (`sudoxe_plant.properties`), CSV templates. See [Sim/README.md](./Sim/README.md). |

### `TeamCode` source layout (`org.firstinspires.ftc.teamcode`)

```
Autonomous/        Autonomous OpModes
  Autos/           Six self-contained autos (Red/Blue Park, Preload + Park, 2 Tips (preload, GARDEN + FLOWER) + Park), nothing shared between them
  AutoSubsystems/  Auto-only helpers
Constants/         Robot + Pedro Pathing constants, hardware maps
Sim/               Bridge between robot code and the sims
  Adapters/        Adapt hardware interfaces to sim implementations
  Interfaces/      Abstractions shared by real + simulated hardware
Systems/           Robot subsystems (drive, mechanisms)
  Vision/          Vision guide (README.md) + LimelightBridge (hub -> Limelight port forwarding for tuning)
TeleOp/            Driver-controlled OpModes
Testing/           Throwaway / diagnostic OpModes
Tuners/            PID / path / sensor tuning OpModes (pair with FTC Dashboard)
  Load/            MatchLoad (match duty for tuners), AimProfile, MatchLoadMeter, MatchLoadTuner (see LOAD.md)
Utility/           Shared helpers (MathUtil, BetterGamepad, RobotLogger, ...)
  Hardware/        Monitored* drop-in hardware wrappers (read caching + I/O stats)
  Monitoring/      HardwareMonitor: loop/power/hub/motor monitoring + on-robot database
                   + MonitorWebServer (web dashboard at :8080/hwmonitor)
  opmodes/         Utility OpModes (Hardware Monitor Viewer, Clear Database, example, Limelight Lab)
```

The match OpModes (Red/Blue TeleOp and their Easy / Temporal Log versions, the six autos) show a **Loop** telemetry line from
`Utility/TickRateChecker`: last loop, smoothed average and Hz, worst in the last 5 s. `tick()` runs once per loop
(`TeleOpBaseOpMode.clearCacheOfLynxModule`, `AthletechRobot.periodic`); the line only reads it.

### Sims and tests: `go/` and `Sim/`

```
Sim/
  README.md          how to run sims and fill the profile
  PROFILE.md         data dictionary of the profile DB (generated: bb profile docs)
  data/robot_profile.db   THE robot profile (SQLite), tracked in git
  data/templates/    CSV templates for real shot / pose / disconnect logs
  out/               reports + scratch profiles (git-ignored)
go/
  sim/               physics (motor, battery, projectile), mecanum with wheel slip, launcher, match driver, odometry drift, loop
                     timing, static charge, predictions, profile DB (catalog.go = every entry), importers, reports
  sim/simcode/       the sims that run TeamCode's own classes on sim time and sim hardware, and the `bb sim` command line
  simtest/           the 258 tests, one file per old JUnit class
  translate/         Java -> Go: robot-files.txt (the TeamCode classes the sims run), stubs/ (SDK stand-ins)
  gen/robot/         the robot's Java as Go: generated every cycle, never edited, git-ignored
  internal/          build-test cycle, evolve, review, swarm, tools/<name>
```

## Toolchain & build config

- **Android Gradle Plugin** 8.13.2, **Gradle** 9.1.0
- **compileSdk / targetSdk** 36, **minSdk** 24
- **Java** 8 (`sourceCompatibility`/`targetCompatibility = 1.8`)
- **Kotlin** 2.4.10 (`org.jetbrains.kotlin.android`), `jvmTarget = JVM_1_8` to match Java
- **JDK** 25 runs the build — this is why Gradle must be **≥ 9.1.0** (first Gradle with Java 25 support)
- Shared config lives in `build.common.gradle`; shared dependencies/repos in
  `build.dependencies.gradle` (applied by both `FtcRobotController` and `TeamCode`).
- **Go** 1.27+ for `bb`; standard library only, no modules to download. The sims run TeamCode's pure-Java classes (`go/translate/robot-files.txt`)
  against the stand-ins in `go/translate/stubs`. Keep those classes free of hardware calls beyond what the stand-ins have.
- **All Java in this repo is Java 8.** No `record`, `var`, `switch` arrows/expressions, text blocks
  (`"""`), `instanceof` patterns, `List.of`/`Map.of`/`Set.of`, `Path.of`, `Files.readString`/
  `writeString`, `String.isBlank`/`repeat`/`strip`, `Stream.toList()`, `Optional.orElseThrow()`
  (no-arg), `HexFormat`. Use `Arrays.asList`, `Collections.*`, `Paths.get`, `Files.readAllBytes`/
  `Files.write`, `collect(Collectors.toList())`, classic `switch` with `break`.

Three constraints that are easy to break — all explained in DEV_NOTES:

> 1. `targetSdk` may never exceed `compileSdk`. If you bump one, bump both.
> 2. The Kotlin plugin version is pinned by **both** the Gradle/AGP pair *and* the
>    newest `kotlin-stdlib` any dependency drags in. Pedro's `tuning` pulls Sloth,
>    which needs stdlib **2.4.10**, so the compiler is **2.4.10**. A compiler can only
>    read stdlib metadata one minor version ahead — a 2.2 compiler fails on 2.4.
> 3. Java and Kotlin JVM targets must match (both 1.8), or the build fails hard.

This project runs **Gradle 9**, which removed the Groovy space-assignment syntax
(`propName value`) for Gradle-generated properties. Use `propName = value`. This
is why `signingConfig`, `ndkVersion` and `jniLibs.useLegacyPackaging` are written
with `=`. Genuine AGP DSL methods (`keyAlias`, `pickFirst`, `abiFilters`,
`debuggable`, …) are unaffected and left alone.

## Key dependencies

| Library | Coordinate | Repo |
|---------|-----------|------|
| FTC SDK | `org.firstinspires.ftc:*:12.0.0` | Maven Central |
| FTC Dashboard (Sloth fork) | `com.acmerobotics.slothboard:dashboard:0.3.2+0.6.0` | `https://repo.dairy.foundation/releases/` |
| Pedro Pathing 3 | `com.pedropathing:revhub:3.0.2` (pulls `core`) | Maven Central |
| Pedro tuning | `com.pedropathing:tuning:1.0.1` (pulls Sloth) | Maven Central + `https://repo.dairy.foundation/releases/` |
| NextFTC v2 | `dev.nextftc.v2:control` / `hardware` / `robot`, all `0.3.0` | Maven Central |
| Ivy Pedro commands | `com.pedropathing.ivy:pedro:1.1.1` (`PedroCommands`) | Maven Central |
| Apache Commons Math | `org.apache.commons:commons-math3:3.6.1` | Maven Central |
| Kotlin stdlib | `org.jetbrains.kotlin:kotlin-stdlib:2.4.10` | Maven Central |

FTC Dashboard must be **slothboard**, Sloth's fork, never the stock
`com.acmerobotics.dashboard:dashboard`. Pedro's `tuning` pulls Sloth, which hot-reloads
TeamCode into its own classloader; the stock dashboard can't see those classes, so its
Enable/Disable OpMode never registers and `@Config` edits don't reach the running OpMode.
The `0.3.2` prefix must match the Sloth version `tuning` pulls; bump them together. It is
declared with `exclude group: 'org.firstinspires.ftc'` so it can't drag in an older SDK.

`com.pedropathing:ftc` is **Pedro 2 only** (last release 2.1.2). Never add it alongside
`revhub`/`tuning` — it silently mixes `core` 2.x and 3.x on the classpath.

Autonomous command code uses NextFTC **v2**, with `PedroCommands` from Ivy for path following.
Never add NextFTC v1 (`dev.nextftc:ftc`, `dev.nextftc:hardware`) or `dev.nextftc.extensions:pedro`:
v1 clashes with v2, and the extension pulls `com.pedropathing:ftc:2.0.0`. Keep exactly one
`NextRobot` (`Systems/AthletechRobot`) with no hardware access in its constructor. Details are in DEV_NOTES.

**Temporal Log Red** (`TeleOp/TemporalLogRedTeleOp`) is the RED TeleOp exactly, with everything logged against time by
`Utility/TemporalLog`:

- every hardware read and write, with its value and duration (`DeviceTracker` and HardwareMonitor's hub samples);
- every variable of the TeleOp's object graph and of the Constants, whenever it changes (`VariableWatcher`);
- loops and phases.

Files go to `/sdcard/FIRST/data/TemporalLog/<time>/`. Read them with `./bb temporal` (pull, summary, csv,
decisions, keys). A new wrapper read or write must call `tracker.v(value)` before `tracker.read/write`, or its value logs as
NaN.

## Porting the code to a new robot or CAD (required, no shortcuts)

When the user says to change the code to fit a new robot, new CAD or a changed mechanism, **every mechanism** is in scope.
That means the drivetrain, Pinpoint pods, turret, flywheel, hood, intake, **FIArm**, blocker, the flower mechanism, autos
and anything new in the CAD.

1. **Inventory every mechanism in the CAD.** List each actuator (motor, servo, CR servo), what it drives and how (direct,
   gears, belt, linkage), and each sensor. Write the list into DEV_NOTES before changing code.
2. **Match each one to its code, by what it physically does, not by names.** For each mechanism, say which class and
   which hardware names drive it, or that no code drives it.
   - If you can't tell which mechanism a piece of code is (e.g. whether FIArm is the dropdown or the flower linkage),
     **ask the user**. Never assume.
3. **Work through the mechanics of each one.** Don't port the old numbers.
   - Gear and belt ratios come from tooth counts, verified by center distance.
   - Linkages: pivots and link lengths from the mates. Then:
     - the servo angle at each end of travel;
     - whether the linkage toggles;
     - the travel the servo needs.
   - Sensor ranges come from the datasheet.
   - Offsets and directions come from the CAD frame.
   - Then reason about what the new mechanics change in the code (homing, limits, positions, safety checks), and delete
     what is no longer needed.
4. **Change the code for every mechanism**, or state exactly why it needs no change.
   - "The structure already fits, re-tune the numbers on the robot" counts only after step 3 shows which numbers. In that
     case, give the starting values and the procedure.
5. **Report per mechanism:**
   - what changed;
   - what was measured and from where;
   - what still has to be measured on the robot;
   - what the user still has to answer.

   A mechanism missing from the report means the job isn't done.

## Conventions for agents

- Format like Pranav: one statement per line (no hanging wraps; only his block lists, builder chains and array
  lists go multi-line), `else` on the line after `}`, blank line after `{` in multi-line methods. Run
  `./bb fmt <files>` on Java you write. See the code style rule in DEV_NOTES.
- Only comment when people literally won't get it, rough and short, `//blah`. See the code style rule in
  DEV_NOTES. No paragraph comments, Javadoc or KDoc. How a class or system works goes in one short md per system next to
  its code, e.g. `Systems/Flywheel/FLYWHEEL.md` and `Tuners/ShooterHyperTuning/SHT.md`. Point to it from here and DEV_NOTES,
  and keep it terse (token-cheap).
- Threads and loop code must suit the Control Hub: 4 slow A53 cores and little RAM, shared with the RC app,
  and one serial link per hub. At most one low-priority daemon background thread per job (`Thread.MIN_PRIORITY`).
  It does file/network I/O only, never hardware calls (hub transactions are serialized, so threads don't
  speed them up, they only add lock waits). It sleeps or blocks, never busy-waits, and stops when the OpMode
  stops. No thread pools, parallel streams or per-loop `new Thread`. No allocation per loop in hot paths:
  reuse buffers and arrays. See DEV_NOTES.
- Write new robot logic in `TeamCode` only. Never modify `FtcRobotController` —
  one deliberate exception: its `AndroidManifest.xml` declares `android:exported`,
  which `targetSdk` ≥ 31 requires (see DEV_NOTES). Re-apply after SDK upgrades.
- New OpModes go in the matching package (`TeleOp/`, `Autonomous/Autos/`, …) and
  are annotated `@TeleOp` / `@Autonomous`.
- Prefer existing subsystems in `Systems/` over inlining hardware calls in OpModes.
- Kotlin and Java may coexist in `TeamCode`; keep `jvmTarget`/Java at 1.8.
- Keep path/PID numbers in `Constants/` or `Tuners/`, not hard-coded in OpModes.
- Get hardware through the `Utility/Hardware` wrappers (`MonitoredDcMotorEx`,
  `MonitoredServo`, `MonitoredIMU`, ...) instead of `hardwareMap.get(...)` directly. They are
  drop-in (store them as `DcMotorEx`, `Servo`, `IMU`, ...); the constructor's boolean turns
  per-loop read caching on.
- Call `HardwareMonitor.get().update()` once at the top of every loop. It measures loop time,
  refreshes the read caches and samples battery/hub/motor data. Without it, cached reads only
  expire by age (50 ms) and no loop timing is recorded.
- A new robot dependency goes in `build.dependencies.gradle` (shared). `go/` takes none.
- The Sim's robot is `Sim/data/sudoxe_plant.properties` (measured numbers, each with its source; `MeasuredPlant`). Change it only from robot data, then
  `bb profile import-plant`; `SimPlantSyncTest` fails when it, the profile DB and the robot code disagree.
- The robot profile DB is a contract with game-sim authors. Add or change entries only in
  `go/sim/catalog.go` (naming `category.name_unit`), then run `bb profile init` and
  `bb profile docs` so the DB and `Sim/PROFILE.md` follow. Never edit the DB schema by hand.
- Sims must not overwrite better data: write results through `ProfileDb` with a source kind
  (`measured` > `manual` > `sim` > `placeholder`). Never use `--force` on the shared profile
  without the user asking.
- Never fill `Sim/data/robot_profile.db` with `--example` placeholders. Example runs use a
  scratch `--db out/...` file, or `--assume` (a filled copy in `out/`).
- Tune holistically: in the full TeleOp, judged per ball on the whole shot chain (`HyperTune.Ledger`), weakest link first.
  See "Hypertuning and system evolution".
- A tuner that drives only some mechanisms runs the rest at match duty with `Tuners/Load/MatchLoad` (a quarter of a match's current: LOAD.md; the Turret tuners leave the wheel off), so its hub traffic and
  some of the current are there. See [LOAD.md](./TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Tuners/Load/LOAD.md).
  The duty comes from real matches (intake 0.73 of 6.5 s, turret on a match-like aim profile, which moves only once the turret is
  calibrated); the Match Load Tuner measures it and `bb match-load apply` writes it. No separate load testers.
- Robot code that needs the time reads `Utility/Clock.seconds()` (same as `System.nanoTime()` on the robot),
  so the code-in-the-loop sims can run it on sim time.

## Hardware monitoring

`Utility/Monitoring/HardwareMonitor` records loop timing, hardware I/O per device, battery
voltage, hub current/rails/temperature, per-motor current and back-EMF, energy, heap and CPU.
Sessions open and save themselves when an OpMode inits and stops (`MonitorOpModeHook`), into
`/sdcard/FIRST/data/HardwareMonitor/` on the robot. Browse them with the **Hardware Monitor
Viewer** OpMode, the **web dashboard** at `http://192.168.43.1:8080/hwmonitor` (charts + sortable
tables + CSV/JSON export; page source `TeamCode/src/main/assets/hwmonitor/index.html`), or
`adb pull /sdcard/FIRST/data/HardwareMonitor` and open that folder in the same page offline;
delete them with the **Hardware Monitor: Clear Database** OpMode, the dashboard, or
`HardwareMonitor.clearDatabase()`. Design, costs and limits
are in [DEV_NOTES.md](./DEV_NOTES.md).

**Recording** (`Utility/Recording`: `Recorder.kt` + `RobotRecording.java`): every TeleOp, every tuner on `TeleOpBaseOpMode`
and every auto records everything every loop to `/sdcard/FIRST/data/RobotLog/<time>-<OpMode>/`, so a past match can be gone over
and fixed without the robot:

- `frames.bin` + `channels.tsv`: ~170 numbers per loop: loop and power, both gamepads (every stick, trigger, button), pose and
  velocity, the drive's command, wheels and pose hold, the turret and its controller (target, PID speed, every volt term,
  gates), the flywheel and its controller, the shooter's aim (raw and routed), cell, goal, distance, shot
  solution and gates, blocker, intake, FIArm, plus each tuner's own (autotune target and stage, ...).
- `events.tsv`: swings, cell switches, relocalizations, driver toggles, auto status/fault/shot-wait changes, autotune stages.
- `meta.tsv`: every Constants value at the start, every hardware device, the hubs, the OpMode, where it started from.

Channels read cached state only (no hardware calls) and are fixed at the first loop; one low-priority thread writes. A new
subsystem gets a method in `RobotRecording`; an OpMode adds its subsystems with `record(shooter, blocker, intake, drivetrain)`
and its own numbers with `recorder.channel(...)` / `recorder.watch(...)` in init; anything can drop an event with
`Recorder.note(...)`. Read runs with `./bb robotlog` (pull, list, summary, events, meta, channels, csv, aim-marks); the build
also pulls them into `logs/RobotLog` (tracked, LOGS.md). TunerTeleOp differs only in also tuning live.

**Match video review** (`bb shot-video`, steps in [docs/VIDEO_SHOT_REVIEW.md](./docs/VIDEO_SHOT_REVIEW.md)): when the user
sends a phone video of a match with its logs, sync it to the runs (flywheel-dip balls against sound onsets, marked launches or
an anchor; one offset per run, frame timestamps not frame numbers), look at every ball's frames, mark score/short/long/...,
and `fit` turns every review's marks into a small `FLYWHEEL_VELOCITIES` change (max 25 ticks/s a point) or flywheel recovery
advice.

The first review (`tuning-data/video-reviews/sht-20280515`, the old SHT run) put `FLYWHEEL_VELOCITIES` 8 ticks/s under the
old table (1436 at 38 in, 1482 at 54): on-target balls arrived high on the CELL.
- **Exit gain:** how wide the window is in wheel speed (exit gain 0.3-1) isn't known yet, so the fit keeps every gain the
  balls allow.
- **Trust:** it never puts the table more than 10 outside the speeds seen to score. Its first cut (−23, assuming gain 1) was
  below every ball that scored.
- **Probes:** the SHT shoots some bursts off the table to measure the window.
- **Contacts:** newer logs list every ball the observer saw. The old dip detector missed later balls of a burst.

**Tune loop** (`bb tune-loop`, steps in [docs/TUNE_LOOP.md](./docs/TUNE_LOOP.md)): when the user sends an SHT session and
a video of it (driving, shooting, everything), run `start`, mark every ball and a few pose checks, then `analyze` and
`apply`.
- **What it changes:**
  - the flywheel table, from every ball since the Shot Tuner run that made it, only near where balls were shot, never when they went in;
  - the SHT's kept flywheel gains (`FlywheelConstants`, not if a newer Autotuner run is in or waiting) and turret gains (`TunedConstants` + `tuning-data/tune-loop/accepted.csv`,
    which the build keeps unless a newer Turret Autotuner run beats it);
  - a keep the video shows was judged on spoiled bursts stays at the code's value.
- **What it only reports:** left/right misses against turret error, the flywheel model, pose against the video.
- **Pods:** it fits the Pinpoint pod offsets from turns in place. It writes them only with `--pods`, after asking the user.
- **Next round:** `apply` sets `TunedConstants.TUNE_LOOP_SHT`, so the next SHT starts from the code, not that session.

**Field measurements** are all in [docs/FIELD.md](./docs/FIELD.md), from the manual's figures. Re-extract them with
`bb manual-figures`. The field CAD is Onshape and needs a login. The CELL opening is a 20 in wide, 14 in tall pentagon
(a peaked roof above 7.61 in sides) leaning back 30°. So the speed range that goes in depends on the approach angle, not
just the distance: from the side, the fast side shrinks. `bb field` models it, and the video fit judges
every ball by its own window. Account for it whenever the flywheel table is tuned.

## Turret control and tuning

**`TurretConstants.TURRET_ENABLED`:** on. Turned off, `TurretBase.setVolts` sends the servos 0 in every OpMode (TeleOps, autos,
tuners), while the aim and the controller still run and are recorded, so the log shows what it would have done.

**Controller** (`Systems/Turret/TurretController`, pure Java, the Sim runs it): a position PID (far/close kp and kd, zoned ki
with smash, filtered d, hold feedforward) whose output is a speed (ticks/s), plus the aim rate from `Shooter` (which already turns
against the robot's spin, scaled by `TURRET_RATE_FEEDFORWARD_SCALE`), led by its change over `TURRET_FEED_LEAD_SECONDS` (0.12 s, the
command delay; only on real turns: it fades in from `TURRET_FEED_LEAD_MIN_DEGREES_PER_SECOND` (12) to twice that, since on holding noise it only
added volt flips; it halved turn-stop overshoot in the Sim on the log-fitted turret, `TurretTurnStopTest`). There's no velocity loop under it: that speed goes out
through `TURRET_GAIN` (speed per volt) plus a friction feedforward. Its error is judged at position + speed × `TURRET_PREDICT_SECONDS` (0.033), and its kp are
`TURRET_KP_SCALE` (0.7; 0.6 / 0.03 until 2026-12-30) × the tuned ones: the tuned gains rang ±10° at ~3 Hz after turn-stops (19:15 log, `TurretRingingReplay`):

- signed by the commanded speed (`TURRET_FRICTION_FROM_VELOCITY`);
- the full breakaway push only while the encoder says it's still (Stribeck on the measured speed,
  `TURRET_STRIBECK_FROM_MEASURED`): with no velocity loop to wind up, it otherwise never starts small moves;
- nothing inside `TURRET_FRICTION_DEADBAND_DEGREES` while the aim is still.

**Pulse hold** (`TURRET_PULSE_*`, on): within `TURRET_PULSE_ZONE_DEGREES` of a still aim (and once the turret has slowed) the
PID is replaced by timed pushes `TURRET_PULSE_OVER_BREAKAWAY_VOLTS` over breakaway, a wait, and a look at where it landed; the push length is learned from that (no move:
longer, overshoot: shorter). Pushing until the encoder shows motion (~110 ms late) threw it ~10 deg past every time, while
50-100 ms pushes move it ~0.7 deg (logs 2028-05-12). Outward pushes near a travel end stay at the minimum. Pushes in a row
without a count trip the dead-encoder cutoff once they add up to 12 full-length ones at 1 deg off (harder ones count up to x4, shorter ones less).
The pulses also learn friction during the match (`TURRET_FRICTION_LEARN_*`, `frictionTrim`, recorded as `turret.friction_trim`): a
full-length push that didn't move raises it, a shortest push that overshot lowers it, and it applies to the PID's friction push
too. That carries the hold through battery sag and friction drift (`TurretBatteryTest`: 12.6 -> 10.5 V, servos regulated or on
the battery, friction +-15%: ~0.5 deg, no lurches). `TURRET_VOLTAGE_COMPENSATION` is off: both servos are on hub servo ports,
a regulated supply, so dividing by the battery only pushed harder as it sagged.

It never heads for an end of the travel faster than it can still coast to a stop before it (`TURRET_END_DECEL_DEGREES_PER_S2`,
`TURRET_END_LAG_SECONDS`), nor faster than leaves room for one loop of 0.34 s (`TURRET_END_LONG_LOOP_SECONDS`), and brakes when it is
(`TURRET_END_BRAKE`; TURRET.md "The ends"). `TurretBase` adds the wiring hard limit (past the travel plus `TURRET_HARD_LIMIT_MARGIN_DEGREES` it
only drives back) and the dead-encoder cutoff (`TURRET_FROZEN_ENCODER_*`: 0.5 V over breakaway for 0.3 s with no
counts, or 1 V over for 0.22 s: a strong push always counts within ~0.15 s; an unplugged encoder once spun the turret round.
All of it is `Systems/Turret/TurretSafety`, which the Sim runs as is. Relative, because breakaway went 1.16 -> ~2.3 -> 1.18 V). The servos ignore commands for ~1.1 s after an OpMode starts (every
log shows it), so the cutoff only counts after `TURRET_SERVO_WAKE_SECONDS` (counting from the start, it killed a working turret
0.7 s in); until the encoder has counted once the push is capped at
`TURRET_UNCOUNTED_OVER_BREAKAWAY_VOLTS` over breakaway. The cutoff latches (a jam and an unplugged encoder look the same) and the Driver Station "Turret" line says so; once the driver sees the turret free, **gamepad 1 Y tests it with one short push and re-arms it if the encoder counts** (the next press pushes the other way, so a dead encoder isn't driven round to the chain); it also re-arms itself once the encoder counts 2° with nothing pushing (alive = it was a jam) and won't push back into the jam until 10° clear (`TURRET_AUTO_REARM_DEGREES`, `TURRET_JAM_*`); "Turret encoder" shows its angle at INIT, so turn the turret by hand there.
`TurretSpeedCheck` (in `TurretSafety`) adds up how far hard pushes turn it: ~0.7 of its speed = one of its two servos is out ("Turret servos" on the Driver Station), and 20° against the push = the encoder counts backwards: off until the OpMode starts again, Y does nothing (it ran into the chain before).

**Turret Autotuner** (`Tuners/TurretAutotuner` + `TurretAutotuneEngine`, one OpMode, no hardware calls in the engine; sim-tested
in `TurretAutotuneTest`): robot still, turret at home (straight forward) at INIT. First gamepad 1 picks the encoder: **X = absolute +
quadrature** (homes from the absolute encoder and calibrates it; only if `turretAbsolute` is wired), **Y = quadrature only** (home = where
it points at INIT, no absolute keys saved, so the pull keeps the old absolute calibration). Nothing moves until one is picked, even after START. Stages:

1. after the servos wake (~1.1 s), a 4 V kick each way: no count is retried longer (0.15 / 0.22 / 0.3 s, alternating so a dead
   encoder can't carry it far); still no count after all three = fault. A first kick counting backwards = the encoder is reversed:
   used reversed (result `calibrated_encoder_sign`), not a fault. Logs the delay to the first count (`delay_seconds`);
1b. **CALIBRATE** (`CALIBRATE`, on; `TurretCalibrationTest`): you jog it (DPAD: a tap = a ~1 deg push, held = turns) to point
   straight out the robot's LEFT side, A, RIGHT side, A, FRONT, A. Ticks/deg = span / 180; aim direction from the marks alone (front
   between left and right = it passed the front); where it pointed at INIT is measured, and a turret not at
   `TURRET_HOME_HEADING_DEGREES` stops it. Runs without `calibrated_home_heading` are never pulled. Ticks/deg within 10% = the gears' exact 44.444 (marks by eye were up to 2.2% off). FRONT not halfway
   between the sides = mark all three again. If aim direction or encoder sign differ, or the scale is >10% off, you mark all three once more, and only if both agree it stops (`status calibrated`): the build pull writes `TunedConstants.TURRET_TICKS_PER_DEGREE / TURRET_AIM_DIRECTION /
   TURRET_ENCODER_SIGN` (which `ShooterConstants`/`TurretConstants` read), then run it again to tune. This runs before any big move,
   so a 4x-wrong scale can't swing it past the cable;
2. breakaway ramps;
3. open-loop speed holds (speed per volt, sliding friction);
4. `ROUNDS` of step-trial knob tuning scored on settle time, overshoot, final error, holding jitter and volt flips (shake);
5. the **match course** (`COURSE`, same every trial): linear / quadratic / cubic ramps, a wobble, a jittery drift, a big step,
   0.5-2 deg nudges and plain holds, aim rate fed forward like the Shooter. Scored mostly on holding (error, swings, flips) plus
   tracking error, it tunes the close gains, deadband, pulse hold, friction ramp, rate feedforward scale and friction trims.
   B or STOP during it keeps what's tuned so far.

It stops itself when it pushes and nothing counts (encoder off, jam) or the loops average over 50 ms (gains found there play worse), asks when the turret turns at half speed (one servo out; A = tune anyway), and refuses a tune that ends over 20
(`TurretAutotunePromiseTest`); the pull refuses such runs too. B stops it. It saves `/sdcard/FIRST/data/TurretAutotune/<time>/`; the build pulls it into `TunedConstants.TURRET_*` (gain,
friction and the gains), which `TurretConstants` points at (`TurretTuningPullTest`; older-format runs in that folder are skipped).
**Turret Manual Tuner** is for dashboard tweaking (turret degrees, + = left). `TurretControllerTest` sims the controller.

Offline: `./bb sim-vs-log` compares the Sim's turret with the logs (rows paired as the robot records them, LOGS.md); `./bb turret-fit fit` only fits the robot before sudoxE. `./bb turret-fit export`
pulls real-match aim traces into `Sim/out/turret-traces`, and `TURRET_TUNE=1 ./bb test TurretTuning.tune -timeout 60m`
replays them on the measured turret, a stickier one and the log-fitted one and searches the knobs. The ~120 ms from command to
motion caps match tracking near 50% of loops within 2 deg; only less delay (faster loops) beats that.

**Home is straight forward** (since 2026-12-10, cable chain re-centered on it; was straight back): turret 0 points out the robot's front (`ShooterConstants.TURRET_HOME_HEADING_DEGREES = 0`, taken off the aim in `Shooter`).
**The turret's angle is relative: home is wherever it points at INIT**, unless the encoder's analog (absolute) output is wired as
`turretAbsolute` and calibrated (CALIBRATE saves it, the build pull writes `TunedConstants.TURRET_ABSOLUTE_*`): then home is exact
whatever the turret's angle at INIT (`TurretAbsolute`, it repeats every 90° of turret, so INIT only has to be within ±45°).
- The encoder is an ELC Encoder V2 (East Loop Components) in **quadrature** mode (2026-12-10, analog dropped), on a free motor
  port's encoder input. `turretEncoder` is set as a motor in the RC config on that port (no motor plugged in).
- It sits on the 18T pinion shaft, and the 18T drives the 72T turret gear (1.75 mm teeth, 3.10 in apart, measured in CAD
  2026-12-06). So it turns 4 times per turret turn: 4000 counts an encoder turn (`TURRET_ENCODER_TICKS_PER_REV`, datasheet CPR,
  not checked on the robot), 44.44 ticks/deg.
- At INIT, `TurretBase` zeroes the count in software (`Encoder.zero()`, no mode change): **autos and a TeleOp without an auto start
  with the turret exactly straight forward (home).**
  - **TeleOp after an auto continues the auto's count** (`AutoHandoff`, `TurretBase.continueFrom`): the hub keeps counting
    quadrature across OpModes, so the auto's encoder offset + the raw count now = the true angle, wherever the turret ended or was
    pushed. Refused (home = here) if that angle is past the travel (a hub power cycle zeroes the count).
  - TeleOp **holds the turret home until the pose is known** (`ShooterConstants.TURRET_WAIT_FOR_POSE`): from the auto, or after a
    relocalization. Aiming from `START_POSE` pointed it anywhere.
- The turret travels **−200° (right)…+165° (left) from home**: its drag chain runs out ~40° sooner to the left (CAD + logs 2026-12-30, MISTAKES M20; until then the limits sat on the wrong sides) (`ShooterConstants.MIN/MAX_TURRET_POSITION_IN_DEGREES`)
and the robot may spin forever. `TurretRoute` follows the aim round continuously. The match aim (`Shooter`) uses the whole travel
and swings a full turn only once the aim is past an end (`TURRET_SWING_MARGIN_DEGREES`). An aim that jumps over 90° in one
loop (a relocalization) is re-picked as the in-travel angle nearest the turret: following it round sent the turret to the far
end and then a full turn back (~1 s lost, half the logged relocalizations).
In the match TeleOps a trigger press feeds once the turret is on target (`Blocker.aimGate`: within 1.5 deg for `TURRET_AIM_GATE_MAX_WAIT_SECONDS` 0.4 s, then within 4 deg, then anyway after 1.2 s), and relocalizing waits up to 1 s for the robot to be still (else ignored, long rumble). Pose writes never touch the Pinpoint: the follower's localizer is `Utility/SoftPoseLocalizer`, which keeps a software offset (its `setPosition` let one axis snap back, turret aimed off the field, MISTAKES M15); `Utility/PoseGuard` still reads every write back. **Pose drift is the main thing that made us miss** (LM3 audit, [REPORT](./tuning-data/match-reviews/USTXCEGDM3/REPORT.md)): ~4.6 in per axis between
relocalizations and none in any match. So `configurePinpoint`'s pod skew is taken out in software (`bb pod-skew`), `PoseFilter` drops Pinpoint
zeros and jumps, and **gamepad 1 A = wall snap**: drive square against a wall, press A, and that wall fixes its axis and the heading
(`WallFix`; a pose outside a wall is pushed back in by itself). Do it once per cycle. `HubRecovery` re-enables outputs after a hub reset.
In the match TeleOps (`Shooter.update`), **gamepad 1 Y** toggles a turret lock: held still at home (0 deg, straight forward) instead of aiming.
The flywheel runs from START until the OpMode stops (no toggle). Intake, dropdown and FIArm are three mechanisms:
- the **FIArm** (flower-intaking arm, 1 Speed Servo `flower`) is down (0.222) while **gamepad 1 left bumper** is held, at 0.6
  while shooting (right trigger), else up (0.8);
- the **dropdown** (2 Axon Minis, `dropdownleft` / `dropdownright`) is **always down**, UP only while the FIArm is down taking from a FLOWER (`Dropdown.stateFor`, Pranav 12-11);
- the **intake** is 2 motors spinning opposite ways (`leftintake`, `rightintake`) in `IntakeMotor` (P + D + FF, encoder on `leftintake`); tune with the Intake Tuner.
  While shooting (both triggers, auto `shoot`) it runs at `SHOOT_INTAKE_VELOCITY` (2300 = the intake speed since 2028-06-11, Pranav: at 860 the last ball stayed in; no tuner sets it now) so
  balls come spaced enough for the one-motor wheel to recover between them.
- See [Systems/Intake/INTAKE.md](./TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Systems/Intake/INTAKE.md). The autos
  follow the same rule.

**WIPTest** (`Testing/WIPTest`, group testing) is **always** the plain TeleOp of whatever works on the robot right now. Any
mechanism change (device, position, direction, button, a mechanism working or removed) updates it in the same turn, unasked
(CONTEXT.md duty 1); devices it leaves out on purpose are `WIP_SKIP` (`wipSkips` in `go/internal/tools/contextcheck/check.go`), with the reason.
**Now (2026-12-29, flywheel tuned): the full one again.** Robot-centric drive, intake (left trigger in, right bumper reverse), blocker (right trigger opens it and
feeds), dropdown, FIArm, turret aiming with pose, flywheel at a fixed `FLYWHEEL_VELOCITY` (the table's slowest, right for ~51 in only). Records a RobotLog.

## Drivetrain pose hold

Every full TeleOp (match and tuning) drives through `Systems/Drivetrain/Drivetrain`. It shapes the sticks with the
`QuadraticCurve` (x², finer at every power under full) and moves a reference. `DriveController` (pure Java, the Sim runs
it) holds the robot to that reference in forward, strafe and turn, using feedforward plus PID from an identified model.
So shoves, pushes from behind and twists get pushed back against, and slow means slow.

- While the sticks slow it down, only speed is held, so stops are as short as open loop with no rollback.
- The reference never asks for more than traction allows.
- A leash stops it lunging after being pinned.
- It works from where the robot will be when the power lands (`DRIVE_COMMAND_DELAY_SECONDS`, 0.06; 0.12 until 2026-12-30), and drops what it built up against a shove fast once the shove ends (`unwind`).
- Pinpoint relocalization jumps are carried over.
- The model and hold stiffness come from the **Drivetrain Autotuner** (SD card, build pull, `TunedConstants.DRIVE_*`). The model is at 12 V. A wall, a dead Pinpoint or a reversed pod or motor
  stops it with the reason (`DriveAutotunePromiseTest`). "hold ... at its softest" on its screen = leave the hold off.
- `DrivetrainConstants.DRIVE_*` holds the knobs. The hold is optional (`DRIVE_HOLD_ENABLED`, off by default for now); gamepad 1 back turns it on and off.
- Call `follower.update()` before `drivetrain.update()` every loop.

## Match autos

There are six NextFTC autos (group A_Match): Red and Blue each have Park, Preload + Park and 2 Tips (preload, GARDEN + FLOWER) + Park (`*TwoTipGarden`: tip 1 = preload, tip 2 = GARDEN + side FLOWER, alliance FLOWER only if 10.5 s are left; max 4 held; `bb auto-clearance` checks its paths). Each auto is
one self-contained class in `Autonomous/Autos/` with its own `Constants/Autos/<Auto>Constants` (poses and timing).

- **Command based (Ivy on NextFTC):** each auto builds its paths, then one Ivy sequence of the robot's commands inside
  `robot.autonomous(...)`:
  - `drive.follow(path)` (Ivy's `PedroCommands.follow`, done at the end within tolerance, with a timeout);
  - `robot.shoot(pose)`, `robot.collect()`, `robot.stow()`;
  - `shooter.spinUp()`, `waitMs(...)`.
- **The robot wraps the routine:** `autonomous()` adds the time-limit/fault watchdog (loop timing, localization, a path
  timeout) and makes everything safe at the end.
- **Commands live on the robot:** they're on the mechanisms (`Autonomous/AutoSubsystems`) and on `AthletechRobot` for the
  ones using several mechanisms, never in an auto.
- **Nothing shared between autos:** no base class, and no auto-to-auto code or constants. A change to one auto touches only
  its two files.

- **Frame:** all poses are in the turret's frame (`FieldConstants`), which is also the Pedro visualizer's BIOBUZZ field. No
  mirroring.
- **Goal:** the shooter aims at its own color's goal on the robot's half (the one in front). Preload + Park (1 tip) starts
  in line with the upward CELL; 2 Tips starts facing the wall at x 32 / 112. Both check every shot pose's half at INIT.
- **FIArm + dropdown:** every auto starts with the FIArm up and the dropdown down, except 2 Tips: both up from INIT (inside 18 in, `robot.startStowed()`), dropdown down 0.6 s into the first path.
- **Preload:** the preload autos open the blocker at INIT so all 4 sit fully in the intake; `robot.shootPreload` keeps it open and spins the intake only to feed. `fiArm.deploy()` / `collect()` put the FIArm down with the dropdown up;
  `robot.shoot` moves a raised FIArm to 0.6 and feeds only once the flywheel is up **and the turret is on target** (or after `SHOT_TIMEOUT_SECONDS`).
- **Auto to TeleOp handoff** (`Utility/AutoHandoff`):
  - Every auto (`robot.handOffAs(name)`) keeps the robot's last believable pose and the turret's encoder offset
    (`Utility/HandoffState`, pure, `HandoffTest`). `TeleOpBaseOpMode` starts the follower and the turret from them, once: no
    relocalizing after an auto.
  - A pose of exactly (0, 0, 0) (the Pinpoint after Stop) or one that jumps faster than the robot can drive is ignored. Before
    2026-12-10 the Stop zero was handed over every time: TeleOp started in the field corner, so the turret aimed anywhere until a
    relocalization (2028-05-15 logs).
  - Ignored if older than `AutoHandoff.MAX_AGE_SECONDS`. The DS "Start" line and meta `start_from` say what was used.
- **Paths that can't quite finish:** `Drive.follow` also counts a path done once it's at the end within `AUTO_ARRIVE_INCHES` /
  `AUTO_ARRIVE_DEGREES` and stopped for `AUTO_STILL_SECONDS` (`DrivetrainConstants`), noting it in the log. Before, a robot pressed into
  a wall or POLLEN sat until the 8 s path timeout. A timeout no longer faults the auto (2026-12-21): it's noted and the routine goes on;
  2 Tips fixes its pose on a wall it touches (`Drive.fixAtWall`) instead of trusting drift.
- **Visualizer projects:** `docs/autos/*.pp`.
- **Rules, routes and field checks:** `docs/AUTOS.md`.

## Flywheel control" section

## Flywheel control

**Two-motor shooter** (2026-12-29): `shooter` + `shooter2`, both FORWARD, motor:wheel 1:2, both encoders (averaged; one only as
fallback, with a warning naming the cable). Speeds are wheel ticks/s. Tuned on the robot
2028-06-29 (robot clock) with worn belts: wheel run 185133 PASS, table from shot run 185540 (hood 59 deg, exit gain 0.50). The 33 in shots are Pranav's word, the 54 in check wasn't shot.

- **`FlywheelModel`** (pure): accel per volt, kv, ks, friction f0 + f2, softness. Feedforward and observer share it. Volts
  never go below 0 (no accidental braking; `FLYWHEEL_BRAKE` off). Gains: kpClose 10.5/A, kpFar 15.8/A, kd 0.041/A.
- **`FlywheelObserver`** (on): carries the late reading to now, dates each ball contact (same ball within 0.08 s).
- **`FeedGate`** (on): TeleOp, SHT and (since the worn belts, 12-29) autos wait for the last ball's dip (`FEED_GATE_WAIT_FOR_DIP`). Sim only on this
  wheel: balls in of 4, none 1.96, old gate 2.79, wait 3.18; 0.155 / 0.22 / 0.31 s a ball. Margin 34 is likely too big.
- Feed while shooting stays 2300 (user's choice).
- **Tune in this order:**
  1. **Flywheel Autotuner** (no balls): each motor, open-loop fit, holds, step check. DONE only if all pass; else FAILED in
     plain words. Needs a charged battery.
  2. **Flywheel Shot Tuner** (`Tuners/FlywheelInterpolationTuner`): refuses without a wheel result; relocalize twice when asked (out and in again);
     you stand where told (45, 66, 33 in), shoot 4, count; then check bursts at 38 and 54 in. Writes the table and fits angle + exit gain.
  3. **Flywheel Manual Tuner** for dashboard tweaks.
- **Into the code:** the build pulls the newest valid `two_motor_1_2` results (wheel -> `TunedConstants.FLYWHEEL_*`, shots ->
  `ShooterConstants` table). `bb flywheel-agent list|show|apply`; `bb shot-table` (the fit offline; `grid` remakes
  `ShotLaunchGrid`, rerun it if `BallFlight` changes).
- **Aim point:** the top middle of the opening's rectangle (7.61 in up the face, `FieldConstants` goals). `docs/FIELD.md`.
- Docs: [Tuners/FlywheelAgent/FLYWHEEL_AGENT.md](./TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Tuners/FlywheelAgent/FLYWHEEL_AGENT.md),
  [Systems/Flywheel/FLYWHEEL.md](./TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Systems/Flywheel/FLYWHEEL.md) (read before touching the package).

## Hypertuning and system evolution

**Shooter Hyper Tuner** (`Tuners/ShooterHyperTuning`: the OpMode `ShooterHyperTuner`, its pure brain `HyperTune` and the
engine `OnlineTuner`) is the one shooter tuner. It is the full RED TeleOp with the feed gate on. The system, ideas and reasons:
[SHT.md](./TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Tuners/ShooterHyperTuning/SHT.md).

**Holistic tuning is required** ([SYSTEM_EVOLUTION.md](./TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Tuners/ShooterHyperTuning/SYSTEM_EVOLUTION.md#holistic-tuning-required)):
- Tuning happens inside the whole TeleOp.
- `HyperTune.Ledger` tracks every link of every shot, one row per ball (`balls.csv`) and one per trigger press
  (`bursts.csv`):
  - the triggers;
  - the feed and the speed against the shot's window;
  - the dip and the recovery;
  - the turret error against the angle the CELL allows;
  - pose, battery and probe.
- Each ball is judged by its weakest link, and `findings.md` says whether speed or aim limits the shots.
- Fix that link first. Every new tuner or principle follows this.

While it's played it keeps tuning, with `OnlineTuner`:
- the flywheel. **Shots** (only `kp_close` since 12-30; the observer's numbers judged themselves): every ball the
  observer sees hit scores its speed error over that shot's window (1 = at the edge, past it = a predicted miss; later balls
  weigh more), plus the gate's holding per ball and the overshoot after. **Stability** (`kd`): holding at speed,
  on the hub's raw reading. `Flywheel` learns when balls come (first after the blocker opens, then the gap);
  - telemetry "Balls" shows how many hit outside their window;
  - **paired trials:** each trial alternates the new and old value burst by burst (ABBA) and judges the differences, so the
    battery running down can't fake a better knob (the 2028-05-15 baseline drifted 9.1 → 11.3 while 6 changes were kept). It
    measures until clearly better or clearly not (1.5 sigma, noise learned across trials);
  - sessions only resume from ones with `format.txt` = `ShooterHyperTuner.FORMAT` (5) and tuned on the wheel and turret runs the code has now (`from.txt`), so older gains don't come back;
  - a trigger press the gate let no ball out of counts as a burst at the window's edge plus the wait, so a value the gate
    won't feed can't stay on unjudged;
  - **probes** (`PROBE`, on): some bursts shoot off the table (`PROBE_OFFSETS`, −35..+12) so the video measures the window
    (docs/VIDEO_SHOT_REVIEW.md). Some of those balls miss on purpose;
  - sim: `FlywheelBurstTest.shtTunerFixesABadModelInOneSession` plays 15 min from a bad start: every ball still goes, 3 of 540
    miss, and the gate's waiting falls 39 → 30 s a third;
- the turret (`HyperTune.TurretTune`, live through `TurretBase.overrides`): holding (aim still: error, swings, flips, counted double
  while a shot is fed) and tracking (aim moving: error) are scored apart.
It also keeps a **temporal log** (`TEMPORAL_LOG`, on): every read/write and every variable of the OpMode (shooter, flywheel,
turret, blocker, intake, pose, both tuners) plus the shooter Constants. Every 10 s it drops a `sync` mark in both the temporal
log and the robot log, as Temporal Log Red does, so `bb shot-video link` lines it up exactly with a video of the session.
It logs everything to the SD card, and `findings.md` names principle candidates. Agents turn those into new or removed
control features by the protocol in
[SYSTEM_EVOLUTION.md](./TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Tuners/ShooterHyperTuning/SYSTEM_EVOLUTION.md):
evidence first, switchable, sim-tested, and the robot decides.

## Simulation and the robot profile

`bb sim` simulates the robot (motors + battery sag, mecanum dynamics, flywheel launcher, ball flight,
turret, odometry drift) and runs predictions (shooting table, Monte Carlo make probability,
stop-to-stop move times). Its results, real-robot measurements (HardwareMonitor sessions, shot and
pose logs) and the robot's build numbers all live in **one SQLite file**,
`Sim/data/robot_profile.db`, which a separate game simulator reads. Every value records its source,
and `bb profile report` shows what is still missing. Commands are in [AGENTOPS.md](./AGENTOPS.md);
the data dictionary is [Sim/PROFILE.md](./Sim/PROFILE.md); model limits are in DEV_NOTES.

Two "undeterminables" have their own sims and profile categories:

- **Loop timing** (`sim loop`, `control.*`): a loop = your code + every hardware read/write + jitter
  + rare spikes. Controllers run once per loop against the physics (sensor read early, motor
  command late), so the profile gets turn/move settle times, overshoot, flywheel speed at the feed
  (fed into the shot Monte Carlo), odometry integration error, pose age, how late timers end and
  which short sensor pulses get missed. HardwareMonitor sessions fill the loop's parts.
- **Static electricity and disconnects** (`sim esd`, `env.*`, `esd.*`, `electrical.*`,
  `disconnect.*`, `event.*`): charge on four robots (frame + electronics each), the perimeter, metal
  structures and a tile-charge grid, from rolling, sliding, wheel slip, intaking and hits;
  humidity-dependent leakage and sideways creep; every discharge; brownouts, current surges/drops,
  impacts and motor noise; all turned into Control Hub / Expansion Hub / I2C / camera / Wi-Fi
  failures with outage times. The charge books must balance (a test checks it): keep it that way
  when changing `ChargeSim`.

## Version control

**Every new file you create in this repo gets added to git — don't leave work
untracked.** If you add a doc, a Gradle file, an OpMode, a subsystem or a resource,
stage it in the same pass that created it:

```bash
git add <the files you just created or changed>
```

Untracked files are invisible to teammates, get clobbered by branch switches, and
Android Studio flags them as "unversioned" — if you created it on purpose, track it.
This applies to all project sources and configuration: `*.md` docs, `*.gradle` /
`*.gradle.kts`, `*.java` / `*.kt`, `*.go`, manifests, and `res/` files. It also covers the robot
profile, `Sim/data/robot_profile.db` (binary, tracked on purpose), and `Sim/data/templates/`.
`Sim/out/`, `go/gen/` and `go/.bb/` are ignored.

**Branches:** `main` is the working branch. `v2shooter` (pushed 2026-12-08) = `main` at `c1a70a1` (sudoxE V2: flywheel, shot
physics, agent/human/intake tuners, match load, intake + dropdown + FIArm split) plus one `Testing/FlywheelTest.java` change
(`b28ff93`) that is only on `v2shooter`. Merged into `main` 2026-12-29, which now drives the two-motor shooter with its own model and tuners.

**Do not add:**

- Anything already matched by [`.gitignore`](./.gitignore) — `build/`, `.gradle/`,
  `.idea/`, `*.iml`, `*.apk`/`*.aar`/`*.dex`, `*.log`.
- `local.properties` — machine-specific SDK paths.
- Real secrets: release keystores, API keys/tokens, `google-services.json` with
  live credentials, anything injected via the `APK_SIGNING_*` environment
  variables. These never go in the repo.

> Note: `libs/ftc.debug.keystore` **is** tracked on purpose. It is the shared FTC
> debug key, not a secret — the `*.keystore` ignore rules are commented out in
> `.gitignore` for exactly this reason. Release signing stays in env vars.

If you are unsure whether something is a secret, ask before staging it. Staging is
cheap to undo (`git restore --staged <file>`); a committed credential is not.

## Every doc in the repo

Every md and txt file, so none gets lost (generated; `bb check` flags it stale). Vendor docs (`FtcRobotController/`,
`doc/`) and files inside `logs/` (e.g. SHT `findings.md`) aren't listed.

<!-- DOC INDEX START (./bb check index) -->

- **.github**
  - [CONTRIBUTING.md](./.github/CONTRIBUTING.md)
  - [PULL_REQUEST_TEMPLATE.md](./.github/PULL_REQUEST_TEMPLATE.md)
- **(root)**
  - [AGENTOPS.md](./AGENTOPS.md)
  - [AGENTS.md](./AGENTS.md)
  - [ARCHITECTURE.md](./ARCHITECTURE.md)
  - [CLAUDE.md](./CLAUDE.md)
  - [CONTEXT.md](./CONTEXT.md)
  - [DEV_NOTES.md](./DEV_NOTES.md)
  - [EVOLUTION.md](./EVOLUTION.md)
  - [FTC.md](./FTC.md)
  - [LOGS.md](./LOGS.md)
  - [MATCH_REVIEW.md](./MATCH_REVIEW.md)
  - [MISTAKES.md](./MISTAKES.md)
  - [README.md](./README.md)
  - [REALITY.md](./REALITY.md)
  - [SIMS.md](./SIMS.md)
  - [STRATEGY.md](./STRATEGY.md)
- **Sim**
  - [PROFILE.md](./Sim/PROFILE.md)
  - [README.md](./Sim/README.md)
- **(root)**
  - [TESTING.md](./TESTING.md)
  - [TEST_LEDGER.md](./TEST_LEDGER.md)
- **TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Autonomous**
  - [README.md](./TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Autonomous/README.md)
- **TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Systems/Flywheel**
  - [FLYWHEEL.md](./TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Systems/Flywheel/FLYWHEEL.md)
- **TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Systems/Intake**
  - [INTAKE.md](./TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Systems/Intake/INTAKE.md)
- **TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Systems/Turret**
  - [TURRET.md](./TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Systems/Turret/TURRET.md)
- **TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Systems/Vision**
  - [README.md](./TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Systems/Vision/README.md)
- **TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Tuners/FlywheelAgent**
  - [FLYWHEEL_AGENT.md](./TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Tuners/FlywheelAgent/FLYWHEEL_AGENT.md)
- **TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Tuners/Load**
  - [LOAD.md](./TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Tuners/Load/LOAD.md)
- **TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Tuners/ShooterHyperTuning**
  - [SHT.md](./TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Tuners/ShooterHyperTuning/SHT.md)
  - [SYSTEM_EVOLUTION.md](./TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Tuners/ShooterHyperTuning/SYSTEM_EVOLUTION.md)
- **TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Utility/ShotLink**
  - [SHOTLINK.md](./TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Utility/ShotLink/SHOTLINK.md)
- **TeamCode/src/main/res/raw**
  - [readme.md](./TeamCode/src/main/res/raw/readme.md)
- **(root)**
  - [WIPTEST_REVIEW.md](./WIPTEST_REVIEW.md)
- **docs**
  - [AUTOS.md](./docs/AUTOS.md)
  - [AUTO_REVIEW.md](./docs/AUTO_REVIEW.md)
  - [CODE_NOTES.md](./docs/CODE_NOTES.md)
  - [FIELD.md](./docs/FIELD.md)
  - [FLYWHEEL_TABLE.md](./docs/FLYWHEEL_TABLE.md)
  - [POLLEN_SHOT_EXPERIMENT.md](./docs/POLLEN_SHOT_EXPERIMENT.md)
  - [SHOOTER_DESIGN.md](./docs/SHOOTER_DESIGN.md)
  - [TUNE_LOOP.md](./docs/TUNE_LOOP.md)
  - [TUNING_STEPS.md](./docs/TUNING_STEPS.md)
  - [TURRET_DIAGNOSTIC.md](./docs/TURRET_DIAGNOSTIC.md)
  - [VIDEO_SHOT_REVIEW.md](./docs/VIDEO_SHOT_REVIEW.md)
- **evolution**
  - [flywheel.md](./evolution/flywheel.md)
  - [robot.md](./evolution/robot.md)
  - [turret.md](./evolution/turret.md)
- **go**
  - [README.md](./go/README.md)
- **go/internal/cycle**
  - [CYCLE.md](./go/internal/cycle/CYCLE.md)
- **go/internal/evolve**
  - [EVOLVE.md](./go/internal/evolve/EVOLVE.md)
- **go/jrt**
  - [API-io.md](./go/jrt/API-io.md)
  - [API.md](./go/jrt/API.md)
  - [COLLECTIONS.md](./go/jrt/COLLECTIONS.md)
- **go/translate**
  - [TRANSLATE.md](./go/translate/TRANSLATE.md)
- **tuning-data**
  - [REPORT.md](./tuning-data/REPORT.md)
- **tuning-data/match-reviews/USTXCEGDM3**
  - [REPORT.md](./tuning-data/match-reviews/USTXCEGDM3/REPORT.md)
- **tuning-data/video-reviews**
  - [CHANGES.md](./tuning-data/video-reviews/CHANGES.md)
- **tuning-data/video-reviews/sht-20280515**
  - [REPORT.md](./tuning-data/video-reviews/sht-20280515/REPORT.md)
- **vision**
  - [SHOTCAM.md](./vision/SHOTCAM.md)
- **vision/eval**
  - [FINDINGS.md](./vision/eval/FINDINGS.md)
  - [flight_rounds.md](./vision/eval/flight_rounds.md)
- **vision/eval/labels**
  - [README.md](./vision/eval/labels/README.md)
  - [look1.txt](./vision/eval/labels/look1.txt)
  - [look2.txt](./vision/eval/labels/look2.txt)
  - [look3.txt](./vision/eval/labels/look3.txt)
  - [more_r1_5k.txt](./vision/eval/labels/more_r1_5k.txt)
  - [shots1.txt](./vision/eval/labels/shots1.txt)
  - [shots2.txt](./vision/eval/labels/shots2.txt)
  - [shots3.txt](./vision/eval/labels/shots3.txt)
- **vision/eval**
  - [limits.md](./vision/eval/limits.md)
  - [pose_rounds.md](./vision/eval/pose_rounds.md)
  - [tuner_rounds.md](./vision/eval/tuner_rounds.md)
  - [why.md](./vision/eval/why.md)
- **vision/notes**
  - [DESIGN.md](./vision/notes/DESIGN.md)
  - [camera.md](./vision/notes/camera.md)
  - [check1.md](./vision/notes/check1.md)
  - [check2.md](./vision/notes/check2.md)
  - [check3.md](./vision/notes/check3.md)
  - [datasets.md](./vision/notes/datasets.md)
  - [design-accuracy.md](./vision/notes/design-accuracy.md)
  - [design-robust.md](./vision/notes/design-robust.md)
  - [design-simple.md](./vision/notes/design-simple.md)
  - [detector.md](./vision/notes/detector.md)
  - [field_cad.md](./vision/notes/field_cad.md)
  - [footage2.md](./vision/notes/footage2.md)
  - [lighting.md](./vision/notes/lighting.md)
  - [localize.md](./vision/notes/localize.md)
  - [render.md](./vision/notes/render.md)
  - [robot_link.md](./vision/notes/robot_link.md)
  - [runtime.md](./vision/notes/runtime.md)
  - [trajectory.md](./vision/notes/trajectory.md)
  - [tuning.md](./vision/notes/tuning.md)
  - [videos.md](./vision/notes/videos.md)
- **vision/shotcam/kernel**
  - [README.md](./vision/shotcam/kernel/README.md)
- **vision/train**
  - [FORMAT.md](./vision/train/FORMAT.md)
  - [ROUNDS.md](./vision/train/ROUNDS.md)
- **vision/train/labels**
  - [README.md](./vision/train/labels/README.md)

<!-- DOC INDEX END -->

## Where to go next

- **What to read for a task, duties, where docs go** → [CONTEXT.md](./CONTEXT.md)
- **Build, deploy, run, verify** → [AGENTOPS.md](./AGENTOPS.md)
- **Decisions, caveats, gotchas** → [DEV_NOTES.md](./DEV_NOTES.md)
