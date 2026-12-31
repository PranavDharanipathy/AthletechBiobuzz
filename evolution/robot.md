# Robot knowledge (everything but flywheel and turret)

learned-through: 2026-12-29
sources: logs/RobotLog, logs/HardwareMonitor, logs/TunerTeleOp, tuning-data/match-logs, tuning-data/match-reviews

DN = DEV_NOTES entry of that date. Old-robot data only (robot clock 2028-05-xx ≈ Nov 2026). sudoxE: nothing run under code yet.

## Drive + pose hold
- Versions: `RobotCentricDrive` -> `Drivetrain` + `DriveController` (x² sticks, FF+PID on identified model, traction cap, 4 in /
  20° leash, relocalization carried over). Hold off by default (`DRIVE_HOLD_ENABLED`), gamepad 1 back toggles.
- **D1** [measured, old robot] Foresight: 89.3 in/s top, strafe efficiency 0.818 (DN 11-06).
- **D-sim** [measured, 26 + 11 held-out runs 06-12..16, `bb sim-vs-log`, 12-30] Command to motor push is ~0.04 s, not 0.12 (that was until the pose moved, motor lag included). The drive acts ~1.8 kg heavier than it weighs (spinning rotors).
  - Done 12-30, Sim only: `DRIVE_COMMAND_DELAY_SECONDS` 0.12 -> **0.06** (back: 0.12): a shove moves it 8 % at worst instead of 27 %, as good up to 0.09 s of real delay, even at 0.12-0.15. The tuner's hold trials begin at 2 rad/s (were 4). After the sticks are let go it no
    longer holds where the reference stopped until it has rolled out: rolled back 0.5-1.1 in on 6 seeds before, 0.02 now. On the robot, before `DRIVE_HOLD_ENABLED`: shove it from the side, let it stand 10 s.
  - Drivetrain Autotuner: next to a wall it ended DONE with strafe kV 10x too big; blind (Pinpoint dead) it drove 74 in; kV hung on the battery (0.101-0.168 turning). Now a fault with the reason, and a model at 12 V. Never run on sudoxE. A Pinpoint that dies on the way drove it up to 129 in through the full-power burst (Sim); it stops after 0.3 s now, 34-44 in.
  - `itMeasuresTheTraction`, turning 35 against 61 rad/s^2: 61 was the best single ms. The robot does 31 in the first 0.1 s (83 hard turns): the tuner is right, the test's truth is now 10-90 %.
  - `flywheelExpectsTheBall`: its 9x ball dipped ~100 on the old numbers, 250 now, at full power: nothing left to give. Back to the robot's ~100 (4.5x): the pre-kick takes 6 ticks/s off.
- **P5** [measured, 26 + 15 held-out runs 06-11..16, supply every loop, 12-30] Battery + wiring: 0.113 ohm at once, 0.053 more when a load lasts (12 s), ~13.0 V rested at LM3, 0.56 V/Ah. Runs alone 0.10-0.13; two-motor robot 0.13-0.14. Datasheet currents against the hubs: intake + shooter within ~5 %, the drive ~1 A low. Sampled currents (1.5 a second per hub) are too late for sag: use the motors' own.
- **D-turn** [measured, 83 hard turns, 12-30] The Sim turns in ~30 % too fast. Weigh the robot (CAD 9.38 kg has no wiring; the logs like ~11.7).
- **D2** [sim] Pose hold only in `DriveCodeTest`; no Drivetrain Autotuner run pulled yet. Whether it helps is unknown. Made matches (Sim, 12-30): no steadier standing than without it (0.8 in both), and balls over 4 deg off 6.4 -> 9.4 % (just tuned 9.9), so it stays off.
- Directions measured 12-09 (REALITY.md). Foresight since 12-12: 96.6 forward / 76.4 strafe in/s (`DrivetrainConstants`).

## Localization
- **L1** [assumed: CAD] Pods xPod −3.31, yPod −6.55 (12-06). Directions unchecked: Pinpoint tuner.
- **L2** [measured] Goals, START and barriers must share one frame (`FieldConstants`): the old −35 barrier from last season's frame
  always picked CLOSE (DN 11-06).
- **L3** [measured] Relocalization jumps > 90° cost the turret ~1 s per jump until re-pick (turret T-file).
- **L4** [measured, `bb robotlog summary` "turning in place", 06-12 -> 06-16] Turning moved the pose 1.0-3.1 in per radian in all 5 LM3 TeleOps (11:12, 11:57, 13:18, 13:53,
  worst 14:12), against 0.3-0.6 in all 8 runs of 06-16 with over 200 turning rows and under 0.8 in most of 06-12's (00:32, 00:38, 11:41: 1.0-1.3). So the match drift is worse than practice shows, and a pod
  offset isn't it (it would show in both). Shoves, balls under a pod or the tiles: the logs can't tell. Wall snap (gamepad 1 A) is what fixes it in a match.
- Superseded: Pinpoint data "in mm" (`PINPOINT_RAW_MM`) -> it was inches/radians already (Blaze's driver converted it, DN 11-14).

## Autos
- Versions: 11-03 NextFTC v2 + Ivy (v1 rejected: pulls Pedro 2 core) -> 11-07 self-contained autos, command based, watchdog race
  -> six autos now (Park, Preload + Park, 2 Tip Flowers + Park, per color).
- **A1** [measured] Before blaming hardware, check which commit ran and whether the user's points were changed: the "strafe flip"
  was an agent shifting points (commit `16d5d0d`), not the robot (DN 11-07).
- **A2** [measured] `PedroCommands.hold(follower)` reads the pose when built, not when run. `Follower.stop` writes zero only on
  the next `update()`. Exit cleanup isn't guaranteed after an exception (AUTO_REVIEW).
- **A3** [measured] Paths pressed into a wall/POLLEN sat until the 8 s timeout and faulted the auto -> done-within-tolerance-
  and-still (`AUTO_ARRIVE_*`).
- **A4** [measured] Field tweaks: stage offset 1.9 -> 2.9 in after grazing a FLOWER; y moved 1 in (AUTOS.md).
- Cost: self-contained autos (user's choice) = every fix done in every auto.
- Open: does a 4-POLLEN volley tip a CELL? Feed 4 s / 2 s enough? Clearances with the sudoxE outline (front 10.23 / back 7.62)?

## Loop, threads, hardware I/O
- [measured, HardwareMonitor index + RobotLog 2028-06-12 00:20-00:47] Sessions dip to 8.5-9.7 V in 30-180 s runs and to 5.3-5.5 V at
  00:41 / 00:47 (22 Wh in 700 s). Below ~9 V turret tracking falls apart (11-38 deg); a 308 ms stall dropped a flywheel read (234 s).
  Loops ~27-34 ms median, p95 42-48. Charge/swap the battery before tuning; judge control only on > 10 V data (M8).
- **P1** [measured] Loop 29.4 ms median, p95 41.8, p99 48.7, worst 76.9 (6639 loops). Drive command->motion ~170 ms.
- **P2** [measured] Blaze (background hardware feeds): feeds died silently after 0.8 s, median loop 28 -> 38 ms, freezes 150-650 ms
  ~1/s (14% of a run), intake starved (under half speed 100% of trigger time vs 10-15%). Off 11-11, deleted 12-05. Lab numbers
  (500-1000 Hz) didn't hold on the robot.
- **P4** [measured, sudoxE] A battery-voltage read costs 2.54 ms (Voltage Filter Tuner 2026-12-10): reading it every loop would
  eat ~13% of a 20 ms budget; sampled every 26 ms instead, tracking 0.072 V rms (0.005 V worse, negligible).
- **P3** [assumed] Monitor reads cost ~+1-2 ms on ~25% of loops; unwrapped devices (Pinpoint, Limelight) aren't attributed.
- Rules from it: one MIN_PRIORITY I/O thread, no hardware off the loop thread, no per-loop allocation.

## Recording
- `RobotRecording` ~170 channels/loop, sync mark every 10 s for video; `TemporalLog` 48×64 KB reused buffers, one writer.
- Gotcha: a wrapper without `tracker.v()` logs NaN. Check `temporal.watch_us` before trusting loop times with it on.

## Build
- **B1** [measured] Kotlin plugin is pinned by the newest stdlib any dependency pulls (Sloth -> 2.4.10); 2.2 failed. Stock
  dashboard is blind under Sloth (slothboard only). `pedropathing:ftc` silently mixes Pedro cores.
- Open: targetSdk 36 runtime/storage permissions on the Control Hub (first suspect for odd I/O failures).

## Intake, blocker, dropdown, FIArm
- **M1** [measured] CAD degree math for linkages was replaced by measured plain positions (12-08/09): servo programming and
  mounting make CAD angles unreliable. Measure positions with a test OpMode (`DropdownTest`, `SpinServo`).
- Values: REALITY.md. Intake 2 motors, encoder `leftintake`.
- **M2** [measured, sudoxE] Intake free speed at full power ~2440 ticks/s (`leftintake`, unloaded, WIPTest 2028-06-09).
  Tuned by Pranav 12-08 (`c1a70a1`): 2300, PDF {0.001, 0.00002, 0.00044}; ff alone = 1.01 power, so it runs flat out by design
  (max intake speed, no headroom to hold speed under load). Check git history before calling a tuner un-run.

- **M3** [measured] WIPTest 23:45: battery 12.9 V at start, lowest 8.56 V (9-11 V under ~11-26 A while intaking): charge it before
  tuning anything (F26, F28). Intake at power 1 read 2260 fresh, 500-900 later in the run (load + sag).

- **M4** [measured] 12-11 01:07/01:12: a run on a nearly flat battery (rest 7.3 V late) ends in a hub reset that zeroes every
  encoder count mid-run. Every tuning run starts on a fresh battery; the summary's POWER line says when one didn't.

- **M5** [measured, 21:39] After a brownout hub reset every output stays off until the OpMode restarts. `HubRecovery` sets it up again. Robot: unverified.

## Sims
- Profile 49/361 filled (DN 11-06). ESD coefficients are placeholders (only real: 470 Ω strap, 8 V hub minimum).
- Limits: quasi-static wheel slip; reverse-braking draws ~2× stall; shot sims still model a removed hood.

## Cross-system
- **X5** [measured, LM3] Look at pose drift before any gain: 4.6 in rms per axis between relocalizations, none in a match. Pod leak 0.018 (forward to left), 0.027 (left to
  forward); correction leaves ~3.1 in, so the wall snap still matters.
- **X2** [CAD] The field is 141.17 in wall to wall, not 144: every "against the wall" pose was 1.42 in off (relocalization, auto
  starts). Robot-on-wall poses = `FIELD_WALL_INSET` + the CAD outline in the pose's actual state (dropdown down: 8.11).
- **X1** [measured] The turret aims from the pose: a reversed strafe pod (12-11, MISTAKES M12) made turns read as 13 in/rad of
  sideways travel, so the pose ran off the field and the turret aimed at the goal from the wrong place. Aim complaints: pose first.
- **X1** A feature that hurts the loop loses to everything else it helps (Blaze). Measure loop cost first.
- **X2** Sims prove the math, not the robot: almost every feature is "builds, not run". A `sim` lesson stays `sim` until logs.
- **X3** Vendor/guess numbers are wrong until measured (Pinpoint mm, Blaze Hz, turret 170°/s, linkage angles).
- **X4** Simple and verified beats clever and unverified (turret model controller, Blaze, curve fits that overfit).

## Process (how to work with Pranav)
- **W1** Port every mechanism; ask when unsure which code drives which (FIArm vs dropdown mix-up, 12-06).
- **W2** A value he measured beats CAD: REALITY.md the same turn. Hardware he hasn't confirmed: ask (one vs two flywheel motors).
- **W3** Style: near-zero comments, `pranavfmt`, Java 8, terse docs. Token-cheap docs are a requirement, not a preference.
- **W4** His choices win over agent preference even at a cost (self-contained autos, fast feeding, v1 flywheel for now).
- **W5** Duties he shouldn't have to repeat live in CONTEXT.md (WIPTest, REALITY, EVOLUTION).
- 2026-12-10: match load duty grounded in 2028-05-15 match logs (intake 0.73/6.5 s, turret aim moving 0.59 @ 56 deg/s); the turret
  load moves like a match once calibrated. Tuned gains will see more sag than before: recheck after the first Match Load Tuner session.
- [measured, autos 03:10-03:23; 2026-12-12] `Drive.creep` from a stop moved 0.1-0.8 in and called it a stall, every run (GARDEN side wall, wall
  shot 2 in short, FLOWER). Only creeps that began moving worked. Now power climbs (`AUTO_CREEP_KI`) to 0.5 and a stall counts only at full push.
- [measured, TeleOps 2028-06-12 02:50/03:24] 13.2-14.2 V at start, 5.5-5.8 V lowest at 7-23 A: under 8 V 360-405 rows each, hub brownouts, turret
  cutoffs, flywheel short. That sag means a weak battery or a bad main connector/switch: check before tuning anything.
- [measured, 2 Tips auto 06:09] Preload shot with the dropdown up (0.13): 2 wheel dips, intake free at 2300, rest stayed in; the dropdown-down shots
  fed (FLOWER: 5 dips). Dropdown now drops at START. Robot: unverified (watch the dropdown against the wall: front 8.11 vs 7.88 in).
- 2028-06-12 11:11 blue 2 Tips log: straights tracked within 0.5 in at 80 in/s (the 45 in/s in `bb auto-clearance` is low); a 179 deg turn over 20.8 in ran 8.3 in off the path; the lane on the wall tiles hit a partner (80 -> 40 in/s in 0.2 s at x 122, y 77). The preload got 1/3/2 of 4 out in three autos: the dropdown dropped at START against the wall. Fixed: back off 7.5 in first, lane off the partner tiles in straight lines, 90 deg turned on the first and on the last straight, sideways past the HIVE (MISTAKES M14). Not yet run.
- 2028-06-12 12:44 TeleOps: relocalization left one axis 253/261 in off (old value) after 5 PoseGuard re-sends; the Pinpoint took the write ~2 loops, then reverted. Now `SoftPoseLocalizer`: no Pinpoint writes at all (MISTAKES M15). Not yet run. Full-turn swings (4-6 a run while spinning) are the 365 deg travel, not a fault.
- [sim, 2026-12-21] Drive hold against a sideways shove at 92% of grip: 0.12 s of delay alone costs 0.176 of the unheld travel; ours gets 0.175-0.219 over 40 tuner seeds. Only less delay beats that, not gains.
- [measured, 18 runs 2028-06-12 13:17-14:12 + 06-16, pulled 12-29, old shooter] At the trigger press the turret was 0.3-1.6 deg off and the wheel 1-11 ticks/s off (medians
  per run; two runs 35 and 65 with 4 and 2 shots). The 3 comp TeleOps (13:18, 13:53, 14:12) relocalized 0 times: speed and turret were ready, the pose was unchecked. Battery fell to 8.7-9.9 V in 9 of them.
- [measured, count + current] New shooter: the encoder was fine, the wheel was stalled (4.3 A steady at 0.56 power, 16:01; 6-9 A at 0.7, each motor alone, 17:29). Zero counts is not a dead encoder: look at the current.
  At 1:2 a motor has half the push at the wheel, so the Autotuner now tries both together, up to full power, before blaming anything.
