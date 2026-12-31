# DEV_NOTES.md

Project decisions, gotchas and caveats. Referenced by [AGENTS.md](./AGENTS.md).
Newest notes at the top.

**How systems work now lives next to their code** (no paragraph comments in classes):
- flywheel + shots: `TeamCode/.../Systems/Flywheel/FLYWHEEL.md`;
- SHT: `TeamCode/.../Tuners/ShooterHyperTuning/SHT.md`;
- match load for tuners: `TeamCode/.../Tuners/Load/LOAD.md`;
- intake, dropdown, FIArm: `TeamCode/.../Systems/Intake/INTAKE.md`;
- flywheel agent + human tuner, wheel model, sim-vs-real review: `TeamCode/.../Tuners/FlywheelAgent/FLYWHEEL_AGENT.md`.
- turret: `TeamCode/.../Systems/Turret/TURRET.md`. Cross-cutting: CONTEXT, ARCHITECTURE, FTC, SIMS, REALITY (root).

**2026-12-30: turret, drive, their tuners, the logs and MatchLoad** (Pranav: "verified and fixed and improved"). Sim and old logs only, nothing of it has run on a robot.
- **Log rows mix two loops** (LOGS.md): the Sim's turret was a loop too quick. `bb sim-vs-log`, `bb robotlog summary` and the turret tests have the real timing. Done the same evening in `Sim/data` and `go/sim`: `turret.deadTime` 0.048 -> 0.057
  (counted from the servos), and `turret_scenario.go` sends its volts 0.019 s after the read (it did at the read).
- `TURRET_KP_SCALE` 0.6 -> 0.7, `TURRET_PREDICT_SECONDS` 0.03 -> 0.033; `DRIVE_COMMAND_DELAY_SECONDS` 0.12 -> 0.06 (new constant; pose hold is still off). Back = those numbers.
- `TurretSpeedCheck`: half-speed turret on the Driver Station, a backwards encoder cut off before the chain. The drive hold no longer rolls back 0.5-1 in after a stop.
- Turret Autotuner: stops for a dead encoder, a jam, asks about half speed; FRONT has to fit, what differs from the code is marked twice, ticks/deg stay the gears'; STOP keeps the tune. Drivetrain Autotuner: a wall, a dead Pinpoint, reversed
  things are faults; model at 12 V. Both name their run after the newest the code uses (`RunFolder`): a hub clock set right would have hidden every new tune. The pull refuses the runs that went wrong and says why.
- Whole made matches, old against new (evolution T42): better, except past the travel ends at slow loops (55 ms). Two repairs from them: dead-encoder pushes in a hold are weighted (`TURRET_PULSE_DEAD_ENCODER_PUSHES` 8 -> 12), and the Drivetrain Autotuner stops 0.3 s after the pose freezes.
- Turret Manual Tuner: turret degrees (+ = left), dpad left turns it left, Y re-arms.
- **Round two (evening), Sim and old logs only:** the ends (`TURRET_END_LONG_LOOP_SECONDS`, `TURRET_END_BRAKE`), Y as one test push and dead after "counts backwards", the match load's swing fenced, the Turret Autotuner refuses loops over
  50 ms: TURRET.md, LOAD.md, evolution T43. The Drivetrain Autotuner tunes with `DRIVE_COMMAND_DELAY_SECONDS`, names a dead Pinpoint also in a step and in the last hold (there it ended as done). "STOPPED (B)" says why, and B after DONE no
  longer says "not used". The Flywheel and Turret Manual Tuner sleep only the rest of `LOOP_TIME`.
- **Round two checked (12-31), Sim and old logs only:** the slow approach to an end hid a dead encoder from the cutoff (it pushed into the chain for good), the first Y could push the wrong way, a paused match load could be cut off as jammed.
  Fixed in `TurretController` / `TurretSafety`, `turret_cutoff_test.go`, evolution T44.
- MatchLoad: no wheel in the turret tuners (~8 A for 18 min), swings +-120 (was +-155, into the chain), begins only when the driver has begun, says at INIT what will move.
- Recorder: `turret.used_error`, read and sent times, `amps.*`; `intake.state` 2 while shooting. HardwareMonitor: hub details every 10 s, no speed reads of motors without an encoder, the turret's encoder has its own name: about twice as many current samples of
  each motor for the same reads. **First robot run: check the loop time and that the new channels fill.**

**2026-12-30: flywheel, its tuners and the intake checked on the 06-29 logs** (Pranav: "the flywheel system and everything in the tuning should also work perfectly"). Not run on a robot.
- **Look at the robot first: the left intake motor had no power on 06-29** (F50). It's the main reason balls came slowly, not the gate. A check says so now (`IntakePowerCheck`).
- `FlywheelCounts`: a hung loop with shooter2's encoder cable off ran the wheel away (F51). `WheelTuneEngine`: one motor without power, slipping belts or a loose encoder after the steps could end in PASS
  or in the wrong advice; now the current, the counts and each motor's push are checked to the end, and a belt that lets go at the end is no PASS. `ALLOW_ONE_ENCODER` works on the draggy wheel.
- Shot Tuner: gives up a speed the wheel can't reach (it waited 30 s at full power), goes on from 36 / 39 in when nothing goes in at 33, fits hoods from 54 deg. `bb shot-table grid 54`; without a
  number it keeps the range the file has.
- SHT: saves what it kept, not what it tries next; `kp_far` and `observer_load_gain` are out (they did nothing); waiting counts per ball; starts over after a new autotune.
- **Not changed, on purpose:** the gate's numbers (`UNSEEN_MARGIN` 8, `REOPEN` 0.20, `FIRST_GUARD` 0.05: 2-7% faster at the same misses, Sim only, picked before the battery in the Sim was corrected; try them on the
  robot with the intake fixed). The ball's lift: with none, the refit table moves by 6 ticks/s at most, so nothing to win. Belts letting go: the speed is 50-90 off for a few loops
  (`FlywheelObserver`), a fix halves it but doesn't change misses, and new belts end it.
- **Known and open** (the video fit's cubic: fixed, next line):
  the Intake Tuner and the Manual Tuner move the turret, dropdown and intake at START without saying so. The build doesn't pull the hood angle.
- Found in the review after: the Autotuner put every failure of its last check on `shooter`'s power cable (it is off there on purpose); the Shot Tuner's top speed is static and could outlive the
  session; the match load swung the turret +-170 with the travel ending at 165 to the left: now 155 (`TURRET_SPAN_DEGREES`). `TurretManualTuner` still clamps encoder degrees with the aim limits:
  it asks for up to 200 on the 165 side (the controller stops at the travel's end).
- Whole tuning sessions played in the Sim (`TuningSessionTest`, F55): the Shot Tuner took its distances from the table in the code, so one cut on worn belts would never have got its close shots back; now always
  33-72 in (`ShotTuneEngine.wholeTable`). DONE says what the table lacks. What a session finds out about the wheel's top is the engine's own, not static: as a static it made every parallel test run one by one.
- **The tools around the tuners** (Sim and old logs only):
  - `bb shot-video fit` pulled a good table 17-19 ticks/s down to later balls that scored slow, everywhere, through a cubic the robot doesn't run. Now: the robot's own curve (`curve.go`), no move without 2 misses, 2 points to win and 90% sure, only within
    7 in of a ball (the table then gets 27 points), no balls from before the table's Shot Tuner run, and not while a newer run waits for the build.
  - `bb tune-loop`: SHT gains aren't written over a newer Flywheel / Turret Autotuner run (in the code or waiting), nor from before SHT format 5; a plan made on other code has to be analyzed again.
  - Build pull: an older turret or drive run never goes over a newer one in the code whose log isn't on this computer; only folders named like a run count; a table saved again under the same name (Shot Cam) is pulled by checksum and goes in
    (`APPLIED` in the run's folder says which one is in); distances 30-75 in only; another hood than the code's is said out loud.
  - SHT: only `kp_close` is tried, format 5 (SHT.md: why, and what it's worth).
  - `bb flywheel-fit` fitted the Autotuner's one-motor stage and the minutes the wheel stood still after it: 117 ticks/s off on 20280629-185134, now 25, and `compare` has something to judge. It still says "do not trust": worn belts.
- Tests: `FixedBugTest` (`flywheel_fixes`, `hyper_fixes`, `shot_tune_fixes`), `WheelTuneFaultsTest`, `IntakePowerCheckTest`.

**2026-12-30 (evening): Shot Tuner, power and range warnings** (Pranav: "do everything", first try on the robot counts). Sim and old logs only, nothing of it has run on a robot.
- **DONE is right more often** (F56): the corner twice, asked for three times a session, one close burst at 38 in, positions unsure in the fit. Not done: a second fixed check (no better than one burst), more close bursts, cutting the table where the fit is unsure (loses 2 good tables for each bad one).
- **Attacked afterwards** (F63, `FixedBugTest` in `tuning_attack_test.go`): 1000 made sessions with a power lead off at a random moment. "FLYWHEEL OFF: not turning" tries again every 5 s and after B twice (it latched for the whole match);
  STOP before anyone touches the wheel, the line says so. Steps for the driver: `docs/TUNING_STEPS.md`.
- `ShotTuneEngine.relocalizes` is off by default: only the tuner (and `TuningSessionTest`) can send the driver to the corner. The CAMERA page relocalizes once, as before.
- A wheel slow for a moment gets its station back; a cut table no longer lowers what the next Autotuner tunes for (`ShotTuneEngine.wholeSpeeds`).
- TeleOp: "SHOT" and "Flywheel motors" lines; a long rumble when the trigger is pressed where the shot can't go in.
- `CellGeometry` works out its middles in the constructor (15 ms on the PC, maybe 150 ms at INIT on the hub). A typed-in count or an undo takes up to ~40 ms on the PC, so maybe 0.4 s on the hub, once, with the robot standing.

**2026-12-30: Shot Cam, the robot's end** (design `vision/notes/DESIGN.md` 8, lines and rules `Utility/ShotLink/SHOTLINK.md`). **Nothing of it has run on a robot.**
- `Flywheel Shot Tuner` got a CAMERA page. It opens by itself once a laptop has spoken; without one the three pages, the buttons and what feeds are as before. New in every run of
  that tuner all the same: the thread and the packet hook below, a line at INIT, four `link.*` log channels.
- **New thread** `ShotLink`: port 31666, NIO, one MIN_PRIORITY daemon, only from that tuner's INIT to its stop. Awake every 10 ms while a laptop is connected, else asleep. It makes the
  text; the loop only copies numbers under a lock. Measure `link.publish_us` and the loop time with and without a laptop first.
- **SDK internals, check after every SDK upgrade:** `PadWatch` uses `NetworkConnectionHandler.pushReceiveLoopCallback`, `RecvLoopRunnable.DegenerateCallback`, `RobocolDatagram.getNanoTimeReceived` and
  `Gamepad.fromByteArray` (12.0.0). It leans on: a pad that isn't at rest is sent every 40 ms, heartbeats every 100 ms, id -2 = made up, -1 = nobody's.
- **Why not `gamepad1`:** it keeps its last values for 2 s after the radio is gone, and when a pad drops the Driver Station sends made-up packets just when the dashboard may write `gamepad1`.
- `CameraBurst` is the only thing that lets that page feed. The random test (`nothingShootsWithoutThePerson`) found four ways a wrong press could count, each now shut: a heartbeat between
  the press and its packet; the same after a short radio gap (hence 0.08 s before the "last but one" sign of life); a late packet that lowered the newest stamp, so a second late one
  passed; one stray packet alone (hence two that say held). Don't simplify `Pads` without that test at 20000 seeds.
- The port is opened by the thread, which tries again every 0.2 s: the last OpMode's low-priority thread can still hold it (seen on a loaded PC, 0.3 s).
- A WANT's age is judged by the STATE it had seen, on the robot's clock. By arrival time, lines stuck in a cable for 5 s would all have been fresh.
- `Blocker`, `Intake`, `Flywheel`, `Shooter` untouched: the page gates `blockerSystem.update()` and `shootOnRightTrigger`. So the FIArm still goes to 0.6 when the right trigger is
  pressed without a permit, and `blockerSystem.feedGate` is reset at each burst (it isn't updated in between).
- `FlywheelVelocityModel`: over 20 points = PCHIP through every point, flat outside (SciPy's to 1e-12 ticks/s); up to 20 not a bit changed. No table in the code has over 20 yet.

**2026-12-30: sims, tests, checks and tools are Go now, one program `bb`** ([go/README.md](./go/README.md))
Pranav: evolving, reviewing, building and testing the code as fast as possible, nothing less accurate. The robot stays Java 8 in TeamCode.
- **Older entries name the old ways.** `python -I tools/x.py` = `./bb x` with the same arguments; the ones with another name: context_check = `check`, test_guard = `guard`,
  safety_lint = `lint`, pranavfmt = `fmt`, robot_log = `robotlog`, temporal_log = `temporal`, field_geometry = `field`, hood_fourbar = `hood`. `gradlew :Sim:run --args="..."` = `./bb sim ...` /
  `./bb profile ...`, `:Sim:test` = `./bb test`, `:Sim:analyzeTuning` + `pullTuningData` = `bb tuning`, `copyTeamCodeSources` = `go/translate/robot-files.txt`, `Catalog.java` = `go/sim/catalog.go`.
- **Why translate, not port:** a Go copy of a robot class would drift from the robot. The translator reads TeamCode's Java on every run, so a test still tests what goes on the robot. Math is fdlibm
  (`StrictMath`), so numbers match the Java suite bit for bit; the JVM's own fast math doesn't (reference runs used `-XX:-UseLibmIntrinsic`). `GOAMD64` stays v1.
- **Same verdicts:** 258 of 258, and 234 of 235 broken versions of the robot code (TEST_LEDGER "go/simtest"). `FeedGateTest.waitingForTheDipPutsMoreBallsIn` still fails, as before.
- **Speed, processor time (the PC was never free, so no honest wall times):** compiling after a method-body edit 14.6 -> ~3.3 s, after one others see (a new constant) 80.5 -> ~11 s. All tests uncached
  68 -> 48 s; once, with the PC quieter, a `bb cycle -n 4` with nothing cached or compiled took 9.4 s. Best body edit measured: 4.6 s from command to finished tests. The goal of 3 s isn't shown.
- **Traps:** `go/sim` must not import `gen/robot` (every robot edit would compile all of it). `.gitignore`'s `build/` also hides `go/internal/cycle/build`; `go/.gitignore` lets it back in. The tuning
  analyzer exists twice: the build runs `internal/tools/tuningpull`, `TurretTuningPullTest` / `FlywheelTuningPullTest` test `sim/simcode/tuning_analyzer.go`. Change both. `bb build`
  has gradle compile the Kotlin (`Recorder.kt`) and resources whenever they change (CYCLE.md).
- **What our tests don't notice** (mutants that stayed green, Java too), worst first: TurretSafety's hard limit inverted at the negative end; negative flywheel power let through; no fallback to hold volts with a
  dead encoder; the backward-wheel cut at 0.9 s instead of 0.3; WheelTuneEngine's NEVER_ABOVE cut gone; re-arming with the jam timers still set; the turret target not clamped to the travel; PoseFilter letting an
  axis of exactly 0 through; DriveController's leash on the wrong side; the auto-to-TeleOp turret offset with a reversed encoder. No tests written for them yet.
- **Nine tests only pass with today's seeds** (names in the ledger entry). Not touched.
- Not tried: a Mac or Linux (no SQLite in that build, so `bb sim`, `bb profile` and the tests that open the profile DB fail there; arm64 also needs `-gcflags=all=-d=fmahash=qn`), and a tuning pull through Gradle with a robot
  on adb.

**2026-12-29 (night): the flywheel is tuned** (Autotuner 185133 PASS, Shot Tuner 185540 stopped early)
- Table, hood angle (59) and exit gain (0.50): docs/FLYWHEEL_TABLE.md. The tuner marked its run not valid (no check), so the table is in the code by hand, with
  the 33 in shots taken as in on Pranav's word.
- In the 33 in test the belts dragged so hard that full power only made 1620-1790 of 1946; then one let go (~5 V less drag in a second) and the wheel stayed 40 fast
  because the observer's load stopped at -1.5 V. Now it can take off all of the model's drag, and add up to 3 V (`FLYWHEEL_MAX_LOAD_VOLTS`).
- Rough fits get 5 tries (`ROUGH_FIT_TRIES`): Sim, 238 of 240 of the worst catching wheels pass.
- `ShotSolverTest` failed at 59 deg: under ~54 in balls now enter rising, its distances were for a 72 deg hood. It keeps 72 and has new tests at the robot's hood.
- WIPTest is the full one again. Next: Turret Autotuner.

**2026-12-29: two-motor shooter, new wheel model and tuners**
Written before anything ran on the new shooter. "Logs" = old one-motor runs; "Sim" = simulated wheel.

- Shooter: `shooter` + `shooter2`, both FORWARD, motor:wheel 1:2. Speeds are wheel ticks/s (28 a turn).
- Both encoders, averaged. One is only the fallback when the other dies. The wheel tuner FAILs on a silent one unless
  `ALLOW_ONE_ENCODER`; every OpMode that spins the wheel says which cable.
- `FlywheelModel` (accelPerVolt, kv, ks, f0, f2, softness) replaces "coast volts": friction grows with speed, and any
  negative power brakes. Total volts are clamped >= 0; `FLYWHEEL_BRAKE` (off) brakes on purpose.
- Why: on log 054720 (fit on IDENTIFY only) the 0.3 s ahead error went 47 -> 10 ticks/s, 16.8 -> 8.5 on holds. Not
  better everywhere (011056 stage 6: 18.2 -> 20.0).
- Gains from the model: kpClose 10.5/A, kpFar 15.8/A, kd 0.041/A. Far gain has little phase margin (18 deg, by hand) but
  only acts beyond 110 ticks/s of error.
- Observer same-ball 0.12 -> 0.08 s: balls come ~0.115 s apart (old logs: 485 of 560 ball dips seen, was 410).
- Tuners rewritten: the old engine could say DONE with a dead or reversed motor and kept noise. Now Flywheel Autotuner
  (wheel, no balls) then Flywheel Shot Tuner (table from counted balls). Never DONE without every check passing.
  `FlywheelAgentEngine`, `FlywheelPlant`, the FEED and TUNE-search stages are deleted.
- Results only pull if `shooter=two_motor_1_2`; old-shooter sessions are never used.
- Feed stays 2300 (user's choice; 860 left the last ball in). Sim: the new wheel at 860 misses 2.4% of later balls
  ungated at 0.21 s a ball. Ask him before changing.
- Gate (Sim, 10 worlds, balls in of 4): none 1.96, old 2.79, wait for dip 3.18 (0.155 / 0.22 / 0.31 s a ball). TeleOp
  keeps wait-for-dip, autos the old gate. `FEED_GATE_UNSEEN_MARGIN` 34 is from old scatter (study says ~8): likely too cautious.
- Guesses until measured: all wheel constants, launch angle 72, exit height, starting table. Feed-gate windows assume 72.
- After the real tune: update `fly.*` / `cad.launcher.max_rpm` in `sudoxe_plant.properties`, `import-plant`, or
  `SimPlantSyncTest` fails.
- Overturns 12-21: the old gate's 19.8% / 11.6% came from a Sim whose balls were too big and too far apart. In the real 06-12 logs the old gate didn't
  help ball 2. Re-run on the corrected balls: outside the window 28% old gate, 17% waiting (new wheel, predicted, Sim).
- Attack round (Opus agents that wrote none of it) found and we fixed: encoder 1 reading low gave full power, PASS on one motor, drag changing unseen,
  two motors fighting in a match, shots before the wheel was up fitted as good, runs lost when the hub's clock resets.
- Final check on two simulated robots written independently of our model: 240 of 240 good wheels PASS, every wiring/motor/encoder fault FAILED naming it.

**2026-12-29 (evening): "model can't predict" on the first real spins** (20280629-175318). The wheel drags 5x the old one and the drag wanders +-0.3 V in seconds.
- Added linear friction (`FLYWHEEL_FRICTION_F1`), the fit restarts every 1.5 s when the drag wanders, and models are judged a second ahead with the drag carried
  (was 8 s open loop, which nothing can foresee). Both refused spins now fit: 1500 takes 9.0 / 8.9 V, a second ahead 13-14 ticks/s. Limits about drag grow with drag.
- Speed from dated counts (`FLYWHEEL_COUNT_OBSERVER`). No outlier over 58 ticks/s was in the raw log; the visible shake was the hub's 40-tick steps and the wrong model.
- Two `FeedGateTest` tests fail on this wheel and stay failing (not loosened): waiting gate 26.6% misses vs 32.4% (test wants under 0.7x), autos get 98.7% of balls out (wants 99).
  With 9 V needed to hold there is little left to recover with. The fix is the drag.
- **Worn belts that catch** (Pranav: "i still want it all to work"). The Autotuner goes `rough` when the wheel catches: judged by what is typical, wider limits, and it tunes
  up to the speed the drag allows (`top_speed`). Sim: 40 of 40 wheels with catches up to 8 V, 2.5 a second (was 9); motor, cable and direction faults still FAIL.
- Autos use the waiting gate too, with 1.5 s extra: with catches the old gate left balls in (3.3 of 4 out against 3.8), a G407 risk. Shots take ~0.2 s longer. So
  `anAutosShotGetsTheBallsOut` checks that gate now: 99.6% out.

**2026-12-21: slow later balls in a burst, from the Sim** (Pranav: "figure out from pure simulation work"). Unverified on the robot.
- Why: the gate judged ball 2 on the average drop before ball 1's dip showed, but drops vary ~34 ticks/s. Now it waits for the dip (`FEED_GATE_WAIT_FOR_DIP`). Held-out seeds:
  misses 42.7% no gate / 19.8% old / 11.6% new; balls in per 4 asked 2.3 / 3.2 / 3.5; 0.20 / 0.28 / 0.40 s a ball. Better than the old gate in all 11 worlds tried.
- `FEED_GATE_FIRST_GUARD` 0.02: at 0 each reopening shut just before its ball was through (SHT 0.52 s a ball); more is faster but lets more slow balls go.
- Autos keep the old gate. 2 Tips has ~1.75 s for the FLOWER shot: old+old puts 6.4 of 8 in, new+new 6.4; with 1.25 s, 6.2 against 5.5. New also leaves a ball inside more often
  (98.6% out against 99.5), and one left + 4 more is G407. New GARDEN + old FLOWER is 6.7 / 6.0: not worth a third behaviour.
- Hardware, same Sim, with the new gate at guard 0 (as is 8.6%): 2 motors 7.4%; 2 motors + 2x wheel inertia 1.5% at 0.34 s a ball (7.5% ungated at 0.20 s); 2x wheel alone 10.4%, so not alone. One motor
  port is free. It must be 1:1: V2's 2:1 belts cap the wheel ~3000 rpm, the table needs up to 3409. After fitting: Flywheel Autotuner (IDENTIFY), then the plant file.
- LM3 M10's DQ was 5 balls instead of 4 (Pranav): nothing to change in code. The FIArm works properly (Pranav): 0.6 while shooting stays.

**2026-12-21: whole-robot audit after LM3** ([REPORT](./tuning-data/match-reviews/USTXCEGDM3/REPORT.md)). Misses came from pose drift nothing corrected, shots fed before the
turret arrived, and a one-motor wheel slower than the feed, not from gains. Decisions:
- Pod skew is corrected in software (leaks 0.018 / 0.027), not by moving the pods: re-run `tools/pod_skew.py` if they're touched, and set both to 0 if re-mounted.
- No absolute sensor on the robot (no Limelight in the config), so walls are the reference: gamepad 1 A, and automatic push-back through walls.
- A stick release now drops the drive hold's integral: with the measured 0.12 s delay it rolled back.
- Auto timeouts and slow loops no longer fault. Only a hung loop (1.5 s) or lost localization stops the routine.
- `HubRecovery` re-runs the SDK's controller setup after a brownout. Unproven until a reset happens; `HubRecovery.enabled = false` turns it off.
- Live Onshape read (same day): no mechanism changed since 12-11/12-12 and every ratio, travel and pod offset matches the code. The Sim's frame, mass and launcher now come from it (`cad.` keys in
  `Sim/data/sudoxe_plant.properties`).
- Drive hold (off by default): `DriveController` predicts 0.12 s ahead, pushes through friction toward the hold point and unwinds its integral 6x faster; damping 1.6, integral ratio 0.8 (best worst case
  of 6 pairs over 40 Sim tuner seeds). Feeding the estimated shove straight back (disturbance observer) made sideways holds worse; not kept.
- Drive autotuner: least-squares fit, accel/decel from 10-90% of peak, re-centers after braking, retries a failed hold trial once, burst 0.3 -> 0.2 s (one seed ran 67.6 in; now under 40 in on 40 seeds).
- The Sim's burst claim of 1% misses holds for geeg's wheel only. On sudoxE's it is not reachable by tuning.

**2026-12-06 PID review (no sudoxE logs yet):** the Sim says sudoxE's two motors double accel per volt and the old gains then
oscillate (overshoot 130, hold 48 ticks/s rms). The structure isn't the problem yet; the numbers are the old robot's. Run the
Flywheel Agent Tuner, then a Human Tuner session, then `flywheel_fit.py compare` before deciding on any controller change.

These notes keep history and evidence.

**2026-12-10 (latest): Flywheel Autotuner grounded; the review loop below is gone** (Pranav: understand why the old tuner was
inaccurate, what it thought vs what he reviewed, ground the whole system). Re-read of `20280610-011056` (45 reviewed bursts):
- Self-review vs Pranav: 11/45 agree. 14 GOODs on bursts measured 90-160 slow; GOOD bursts measured *deeper* (-119 vs -96);
  identical traces got opposite verdicts (34-38: -189, 2 contacts, 1489: GOOD, LOW, LOW, LOW). Only the target predicted the
  verdict: GOOD 2/19 at 1467, 12/26 at 1489. With balls bunched the outcome is luck of the bunch, so per-burst reviews were noise.
- Its ball speeds weren't per ball: 4 balls in ~0.15 s, observer `sameBall` 0.12 s merges them: 2-3 contacts, 21 bursts at 2.
- It acted on every review: 26 knob trials vs 2 target moves; "TOO_LOW -> LAST_BALL_TOO_LOW" counted as progress; "FIXED" on any
  GOOD; DONE on 4 GOOD in a row (~46% each: luck). Burst push hit its cap with no change in the dip.
- TUNE: same gains differ 6-30% between step trials, the first (from rest) ~2x: one trial "3% better" kept noise, and the
  from-rest baseline let the first knob look better.
- Fix: TUNE warm-up + baseline twice (keep only past 3% and 1.5x noise); FEED on the wheel (spaced balls only); LEVEL from the
  person's counts (IN/SHORT/LONG/WIDE, start at 0, no suggestion), sign test per 2 bursts, step halves on reversal, WIDE never
  moves speed; VERIFY 3 bursts with an 80% Wilson interval. Removed `FlywheelDiagnosis`, `BurstEvidence`,
  `FlywheelDiagnosisTest` (incl. `realSudoxEBurstIsOutOfPowerNotOnSpeed`), burst tuning, `AUTO_REVIEW`, `GOODS_TO_FINISH`.
  `apply` moves the table only if LEVEL finished and refuses a session already applied. Sim: `FlywheelAgentTest` (11).
- The three 12-10 entries below describe the removed loop.

**2026-12-10: first sudoxE Flywheel Autotuner run applied** (`20280610-011056`, 46 bursts, DONE on 4 GOOD). Applied: gains,
feedforward, wheel model, table +39. Not applied: burst push 1.2 / lift 0.2 (the dip was identical with them; motor already at full
power). The run exposed 3 diagnosis bugs, fixed: shares were over the whole 2.5 s window (power read ~20% maxed, really ~95-100% of
the dip); TOO_LOW <-> LAST_BALL_TOO_LOW <-> FIRST_HIGH_AND_LAST_LOW was taken as progress (now one sag judged on dip area); 2 of 4
balls seen was trusted as "on speed" (now not). New cause: motor maxed -> raise the target (`target_up_for_sag`). Test from the
real burst 35: `realSudoxEBurstIsOutOfPowerNotOnSpeed`. With the new gains `shtTunerFixesABadModelInOneSession` and
`oldSystemMissesLikeTheVideo` pass again; the 0.026 voltage period question is moot.

**2026-12-10: the Autotuner understands reviews** (Pranav: the 6 reviews mean different things, each with several causes).
`BurstEvidence` + `FlywheelDiagnosis`: a review + what the wheel did -> ranked causes (kp_close, kp_far/p_switch, max_p, ki_close,
i_switch/ki_smash windup, kv, kd hunting, burst push/lift, pre-kick, spin settle, target, out of power, not the flywheel), tried
one at a time and judged on the next review (keep/push/undo/half back). First version undid every change on one noisy burst and
looped; now only "clearly worse" undoes. Side finding: `FlywheelBurstTest.shtTunerFixesABadModelInOneSession` fails (2 late misses
vs <= 1) with the 0.026 s voltage sample period from 12-10's tuner; passes at 0.020. The Sim doesn't charge the 2.54 ms read.

**2026-12-10: Autotuner reviews are always yours** (Pranav). Bug fixed: burst-tuning bursts went straight back to READY_WAIT
without a review; now every burst waits (your review adds to that burst's cost; `everyBurstWaitsForTheReview`). Driver Station review menu (DPAD + Y, cursor on the speeds' suggestion),
X toggles details; `AUTO_REVIEW` off by default; only your 4 GOODs in a row finish it (`GOODS_TO_FINISH`, no burst limit).

**2026-12-09: Flywheel Autotuner + Manual Tuner** (Pranav: a bot that does what the Human Tuner's person did, plus everything the
Agent Tuner did; and the old simple tuner back). `FlywheelAgentTuner` + `FlywheelHumanTuner` -> `FlywheelAutotuner` (engine adds
step trials at every table speed, BURST TUNE on real bursts, SETTLE after each burst, its own reviews until 2 GOOD) +
`FlywheelManualTuner` (old `FlywheelTuner`, deleted in e4da565, on today's classes). Sessions still go to `FlywheelAgent/agent`
so the tools work. A person still loads balls (A): the robot can't reload itself. Sim-tested, not robot-tested.

**2026-12-09: MatchLoad audit** (Pranav: "u sure its working?"). Wiring, ownership, hardware sharing and safe stop (target 0 =
0 power) were right. Fixed: `ENABLED` off then on never restarted it (now pauses/resumes, `LoadSchedule`, Sim-tested); the
intake ran 100% with the dropdown down the whole tuner (now `INTAKE_DUTY` 0.5 of `INTAKE_CYCLE_SECONDS` 4, dropdown follows);
nothing logged that the load ran (now `load.*` channels in the Turret/Drivetrain autotuners and Flywheel Agent/Human tuners).
Not robot-tested.

**2026-12-09: logs/ (tracked) + LOGS.md + `tools/logs.py`** (Pranav: logs go to this computer, in git, and off the Control Hub).
Robot `/sdcard/FIRST/data/<Kind>` = `logs/<Kind>`; paths only in `tools/logdirs.py`. `logs.py move` md5-verifies every file
against the robot before deleting its run folder there, keeps what the robot reads back (newest SHT session, Flywheel Agent's
latest plant) and anything written in the last 60 s, then says "ALL LOGS LOADED ... Safe to unplug" or "NOT SAFE". Big files
are gzipped (1226 -> 268 MB for the old tuning-data logs, all moved in: 135 runs, 262 monitor sessions; ~440 MB total): every
reader takes `.gz` (`logdirs.read_bytes`, Sim `Csv.readLines/readBytes`). Build pulls and Sim `analyzeTuning` now use `logs/`.
`turret_fit.py fit` fails on the one old TunerTeleOp session (no `velocity` column): pre-existing, same file as before.
Also: AGENTS.md lists every md/txt (generated: `context_check.py index`, flagged stale); WIPTest's flywheel runs on PIDVS.

**2026-12-09: STRATEGY.md, MATCH_REVIEW.md, `tools/match_review.py`.** Game numbers from Competition Manual TU12 (AUTO 2:30->2:00,
8 s, TELEOP 2:00, FLOWERS + all NECTAR at 1:00; TIP 20, CELL/FLOWER 2, GARDEN 1, LEAVE 3, PARK 5; SWARM ≥ 16, POLLINATOR ≥ 4/7
TIPS; ≤ 4 elements). Finding: the up CELL swaps halves every TIP, but `Shooter` picks the CELL by the robot's half: after a TIP
on the wrong half it aims at the down CELL (STRATEGY.md S1, not built: needs Pranav's call on a driver button / AprilTags).
`match_review.py`: overlay OCR from taught glyphs (no tesseract), match split from the timer, FTCScout `scout`, field homography,
our robot found by drawing our logged pose on the video (`track`), any robot tracked (`follow`, TrackerMIL), score + log
timeline. Tested on a synthetic stream: both matches found to 0.0 s, OCR 1.00 conf, follow within half a robot.

**2026-12-09: EVOLUTION.md + `evolution/`** (Pranav: build and update your own knowledge without me asking, from everything).
`evolution/flywheel.md`, `turret.md`, `robot.md` distill every DEV_NOTES entry, tuner report and video review into lessons
(F/T/D/L/A/P/B/M/X/W ids, confidence measured/sim/assumed), versions, worked/failed, cost-benefit, accuracy, superseded beliefs,
next experiments. `context_check.py` flags data pulled into `tuning-data/` after a file's `learned-through` date.
`SYSTEM_EVOLUTION.md` stays the protocol for changing the SHT-tuned system; EVOLUTION.md is the knowledge it feeds on.

**2026-12-09: context system** (Pranav: knowledge "is stored on md not in ur context"). `CONTEXT.md` routes each task to the
smallest docs and lists the standing duties; `ARCHITECTURE.md`, `FTC.md`, `SIMS.md`, `REALITY.md` are new terse root guides;
`Systems/Turret/TURRET.md` added. `tools/context_check.py` (agent-made) checks doc links, md budgets, unrouted/missing system
mds, WIPTest device coverage (`WIP_SKIP` = left out on purpose) and Constants changed without REALITY.md; `route <file>`
names a file's docs. Why: AGENTS.md (500 lines) and this file (2000+) are too costly to load whole; duties nobody repeats
must live in a file.

**2026-12-09: WIPTest** (`Testing/WIPTest`, Pranav): a bring-up TeleOp of "whatever we have now", on plain powers with the
mechanism classes' positions: drive, intake, flywheel (power), blocker, dropdown, FIArm. It is **always** kept matching the robot,
unasked (CONTEXT.md duty 1); the match TeleOps stay the full system.

**2026-12-08: `main` is back on the v1 flywheel** (Pranav: "for now we will use the v1 flywheel"). `Systems/Flywheel/*` and the
flywheel/shot constants are exactly `6b43323` (one `shooter` motor, drag-free shot, `SHOT_RISE_INCHES` 48.58), comments stripped.
The V2 turret, intake (2 motors), dropdown/FIArm split, match load and the agent/human/intake tuners stay, adapted: no first-ball
trim, no `getBallSpeed`, no contact acceleration (the last two came back 12-10). The 12-06 notes below on two motors, ball physics and contact acceleration
describe branch `v2shooter`. `field_geometry.py` defaults to the drag-free arc when `SHOT_PHYSICS` is absent, `shot_video.py` to no
contact correction; `sht-20280515` windows refreshed back to drag-free.
- Then `FLYWHEEL_OBSERVER` turned on (Pranav). `flywheel_fit.py` now also fits open-loop runs and coast-downs (the Agent Tuner's
  identify steps), and the Agent Tuner logs the blocker so its balls are found.

## 2026-12-12 — 2 Tips: no side-wall slam at the GARDEN, straight wall-shot moves (Pranav: "strafed right into the wall", "no L")
- GARDEN (Pranav 12-12): the first path strafes most of the way and ends driving straight forward 2 in off the side wall (mid-strafe it slid into the wall, 02:24 log
  x 135.0), creeps forward to the end wall, then `creep(0, -8)` right until the side touches, so all 4 get swept in (Pedro strafe + = left,
  `Mecanum.computeWheelPowersUnnormalized`). The lane ends at the wall-shot spot, turning on the way (no stop, no V).
- `Drive.creep` power climbs while it is short of speed (`AUTO_CREEP_KI`, max 0.5) and only stalls at full push: from a stop it used to
  stop after 0.1-0.8 in (all 2028-06-12 autos).
- Side FLOWER stage 20.67 in off the FLOWER tip (16.67 hit it: the FIArm sweeps 14.51 in lowering, CAD); creep red 13.5 / blue 11 (Pranav: farther in): the bar meets the wall behind the FLOWER and the stall stops it.
- FLOWER 4: after intaking at the stage the FIArm lifts there (0.4 s; lifting while driving swept within 0.3 in of the FLOWER), then the
  front goes right against the wall at `WALL_SHOT_STAGE` (Pranav 12-12), same spot as the GARDEN shot. Estimate parked ~27.5 s.
- Stage -> wall shot is one straight line (shot spot red x 33.25 / blue 108.45 so it clears the FLOWER by 1.39 / 3 in); back is a curve
  that leaves the wall straight first (a straight diagonal's corner swept the FLOWER). FIArm lowers/lifts at the stage (+0.4 s each).

## 2026-12-12 — Turret "tweaking" after the park (auto 02:24): never-judged pulse throws; quiet once homed
- 22-25 s: one pulse at 1.66 V threw it 10 deg, then +-10 deg ringing; after the auto (26.3 s) it homed and hunted +-9 deg for 4 s. A sticky
  spell at 15-17 s had driven friction trim to 0.6 V and push length to 0.6 s. A push that threw it out of the 8 deg pulse zone was
  never judged (only pushes that ended inside were), so it never shortened: the same throw every time it settled.
- `TurretController`: a push that ends past the target, far side, out of the zone = a throw: shortest push, trim one step down.
  `TurretTrimRecoveryTest` (2.5x-friction spell, then normal): mean 5.92 -> 1.1-1.3 deg, biggest 12.2 -> 6.5-7.7. `TurretBatteryTest`
  slippery-turret lurches 12.0/11.5/11.4 -> 6.2/5.8/8.4. Halving instead: recovery 0.8 deg but those lurches stayed at the 12 limit.
- Auto `Shooter`: after the routine it homes, then 0 V once within 2 deg (TeleOp continues the count anyway).

## 2026-12-12 — Tip 2 shot from the wall beside the side FLOWER; feed gate on ("last ball too low")
- Logs 00:15-00:47: ball 1 of a burst -13 ticks/s, balls 2-3 -57 / -66 (0.15 s apart, feed 2300, wheel at 0.8-1.0 power recovering).
  `FEED_GATE` on (TeleOps) and in the autos' shots (not the preload: its blocker stays open); autos also `setFeeding` now and count feed
  time only while open, up to `FEED_GATE_AUTO_EXTRA_SECONDS`. Sim suite 172/0.
- `WALL_SHOT_STAGE` (red 34.75 / blue 106.45, 3 in off the wall; creeps to touch): both tip-2 shots there, routed sideways at the stage's
  height first (a diagonal clipped the FLOWER). FIArm lowers while sliding to the stage, lifts while sliding back (time). Estimate parked
  ~28 s (pessimistic): the park reserve trims the last shot if it runs late.

## 2026-12-12 — 2 Tips park barely in; the dropdown "all the way up" while at the FLOWER
- Park (and park low) now stop with the side 1.5 in past the LOADING ZONE's inner edge (red x 17.15, blue 126.85; was 1 in off the wall):
  PARK only needs part of the robot in (Pranav: "barely").
- Dropdown at the FLOWER: the auto commands `DROPDOWN_UP` (0.13), the same value the TeleOp sends with the FIArm down (logs: TeleOp 0.222 /
  0.13 pairs; auto 0.13 for 8.3 s). There is no other "45 deg" position in the code. Open: is 0.13 itself all the way up, or does the
  creep into the FLOWER push it up? Pranav: 0.13 is right. So it was the push: the FLOWER creeps now stop by distance (bar 0.5 in off the
  wall behind the FLOWER, front short of it; per color, blue's FLOWERS sit ~2.5 in off red's rotation), not on a stall.

## 2026-12-12 — Turret: stick lead (new method), pulses only for a still aim; 00:47 logs
- Logs 00:15-00:47 (699 s run, 63 shots): shots mostly on target; holding was in pulse mode 93% of the time incl. slow-moving aims
  (staircase = "choppy"); the big error is when the robot starts/stops turning (steady tracking lags only ~0.04 s). Below ~9 V battery
  tracking collapses (11-38 deg; that run hit 5.26 V).
- Robot spin follows the drive's turn command after 0.06 s + 0.13 s lag, 300-375 deg/s full (3 runs). `SpinPredictor` + `Drivetrain.
  lastTurnCommand`: Shooter's aim-rate feedforward uses the spin due in 0.1 s, controller's own rate lead off while it's live (TeleOp
  only). `TurretStickLeadReplay` (00:47 replay, log-fitted turret): turning median 6.35 -> 5.23 deg, p90 27.2 -> 21.7, all p90 16.5 ->
  12.6. The first try had the sign wrong (logged target is in the turret frame: d target / d heading +0.86): every lead looked worse.
- `TURRET_PULSE_AIM_RATE` 15 -> 6 deg/s: slow-aim p90 3.81 -> 3.31, fewer flips. Hand-over kept 2.5 deg (8: faster settle, lurches).

## 2026-12-12 — 2 Tips: FLOWER balls intaken, then shot from the side (Pranav: "the auto works except")
- After creeping into the side FLOWER: dwell while the FIArm feeds, back out with the dropdown dropping (`FIArm.dropdownDown`, FIArm
  stays down), intake 1 s, Pedro line 6 in sideways, away from the goal (Pranav), to `SIDE_FLOWER_SIDE_SHOT` (red 40.75 / blue 100.475, ~38 in to the CELL), shoot,
  FIArm up, park from there. Clearance OK; estimate tip 2 ~23.0 s, parked ~25.1 s.

## 2026-12-12 — "Relocalize sometimes aims at Narnia, a re-run fixes it": pose writes are now verified (`Utility/PoseGuard`)
- No logs (Pranav). Code read: Pedro's `PinpointLocalizer.setPose` = one `GoBildaPinpointDriver.setPosition` = 3 separate I2C writes
  (setPosX, setPosY, setHeading), never read back; Pedro also sets its own pose to the target, so that loop looks right. One lost write
  keeps that axis's old value (TeleOp without an auto: drift from START_POSE, off the field) for the whole run; a re-run re-inits it.
- `PoseGuard.set` replaces every match `setPose` (relocalize, TeleOp/WIPTest INIT, auto start, Interpolation Tuner); `check` (Shooter,
  Drive, once a loop) reads it back 2 loops later and re-sends up to 5x (events `pose write didn't take` / `never took`). Unverified on
  the robot: if it happens again, the RobotLog events say whether this was it.

## 2026-12-12 — 2 Tips fixed from the 23:26/23:38 autos + the CAD's FIArm four-bar (Pranav: "LOOK AT THE ROBOT CAD")
- `Drive.creep`: own speed loop on `follower.manual` + stall stop. Pedro's `maxPathSpeed` doesn't hold on short paths (end controller is
  P on position): the 12 in/s GARDEN touch hit 42 in/s, then waited 2.9 s (stall test < 1 in/s flickered). `AUTO_STILL` 1 -> 2.5 in/s.
- The FLOWER shot pose was a fixed pose after a 115 in drive: the robot stopped 4.3 in short, path timeout, auto stopped. Now creeps.
- FIArm four-bar from the CAD mates (REALITY): at 0.6 it reaches 10.4-11.4 in at ~10 in high (wall at the preload, FLOWER at the
  GARDEN shot, turret drag T23), lowering sweeps 14.51 in. Autos shoot with it up; `auto_clearance.py` checks the sweep (M13).
- Feed at 2300 (`SHOOT_INTAKE_VELOCITY` too, TeleOp included, Pranav), 2 Tips feed 1.5 s; lane 2.4 in off the wall; turret pulses (T24).

## 2026-12-11 — 2 Tips: GARDEN 4 shot almost against the side FLOWER (Pranav)
- `SIDE_FLOWER_SHOT` (red 46.75, 128.59 / blue 94.475, 12.91): dropdown-down front 1 in off the FLOWER's tip, reached by the same
  no-stop chain (lane, turn, stage, shot). Then back to the stage (FIArm reach 13.47 in would hit it), FIArm down, in, shoot.
  Clearance >= 1.00 in; estimate tip 2 ~20.3 s, parked ~22.2 s; alliance FLOWER (~29.3 s) now mostly skipped by the 10.5 s check.

## 2026-12-30 — Turret travel limit was on the wrong side; four small fixes
- Travel −165..+200 -> **−200..+165** (aim degrees, + = left). The stops had been read off logs (encoder degrees) and put into aim degrees, which are the negative (`TURRET_AIM_DIRECTION` −1).
  CAD chain worked out (REALITY.md), simulated (`TurretChainTest`), agrees with the logs: caught at 165-183 left, free at 201 right. Not yet run on the robot.
  The Sim's match spin (`TurretScenario_matchSpin`) had the same mix-up, fixed. Watch: the CAD ends the chain at 164 left with 20 links and 5 of 18 logged cutoffs were at 150-164, so +165 has no room.
- Flywheel Autotuner: each motor's last check begins under 1700 ticks/s, else a dead motor passed on a wheel with little drag. `PoseFilter`: after > 0.15 s without a good read, a read its speed
  doesn't explain needs a second one that agrees. `TurretController.reset()` forgets the old speed. Hyper Tuner: auto clear on (its lines filled the 255 the SDK keeps); it and Temporal Log Red
  read the turret at INIT. Tests: `FixedBugTest`.

## 2026-12-11 — Turret dragged in autos (FIArm at 0.6), cable-chain cutoffs, TeleOp aim gate, still-only relocalize
- Logs 22:15-22:32 (evolution T23). The two autos ran the OLD 2 Tips build (start 112 / 134.47).
- `FIArm.clearShot()` now only once feeding starts, `endShot()` puts it back up after every shot (autos sat at 0.6 the whole run).
- `MIN_TURRET_POSITION_IN_DEGREES` -175 -> -165 (TurretJamReplayTest jam angle kept relative to the end; ledger).
- `Blocker.aimGate`: TeleOp bursts start on `isAimReady()` (was computed, never used), max `TURRET_AIM_GATE_MAX_WAIT_SECONDS` 0.4.
- `Shooter.relocalizeWhenStill`: <= 2 in/s and 5 deg/s within 1 s, else ignored (long rumble, `relocalize ignored` event).
- FlywheelEncoderReplayTest expects the real 21:39 hub reset (ledger). No `ll` in the robot config: AprilTag correction waits on it.

## 2026-12-11 — 2 Tips from Pranav's corrections: 18 in start, centered FLOWERS, slow FIArm, turret-tracked lane, preload blocker
- Pranav: start with the FIArm and dropdown up (its normal up position, commanded at INIT) inside 18 in, front on the wall in the
  middle of the tile next to the GARDEN's (red x 36.71 = 1.42 + 1.5 x 23.53, blue 107.29). `robot.startStowed()` before `init`, so the
  first INIT command is already up (no down-then-up twitch). The dropdown drops 0.6 s into the first path (`DROPDOWN_DROP_DELAY_SECONDS`).
- CAD (sudoxE Main Assy via the Onshape API, 12-11): FIArm bar spans -7.91..+7.83 in across the robot (centered), reaches 13.47 in
  forward when down; frame 15.3 wide. The FLOWER poses sat 2 in (side) / 1 in (alliance) off center: now centered on each FLOWER.
- FIArm slow: `FIARM_SETTLE_SECONDS` 0.1 -> 0.4, then drive in (it's fully down by the FLOWER).
- Turret: no separate shot stop. GARDEN -> side FLOWER stage is one path (`Drive.chain` = Pedro `Paths.path`): the lane facing
  backward, then a 179 deg turn in open floor; the turret tracks the CELL all the way and the GARDEN 4 are shot at the stage.
  Pranav said the turret also didn't move on the robot in an auto: no sudoxE auto log exists yet to check (plug in, `logs.py move`).
- Preload (all 4 preload autos): blocker open from INIT so 4 fit fully in the intake; `shootPreload` keeps it open, the intake spins
  only to feed. `tools/auto_clearance.py`: all paths >= 1.13 in; tip 2 ~18.6 s, parked ~20.5 s, alliance FLOWER ~27.6 s.

## 2026-12-11 — 2 Tips re-planned: the preload tips the HIVE alone (Pranav)
- So tip 2 starts from an empty CELL on the other half and every later load is shot from there: GARDEN 4 at (38, 121) facing
  backward + sit-shoot the side FLOWER = 8. The alliance FLOWER's 4 only if 10.5 s are left (`conditional`), carried into TELEOP
  toward tip 3 (the first CELL is up again); shooting them too doesn't fit with PARK (~30 s), and PARK (5 + SWARM) wins.
- `AthletechRobot.secondsLeft()`. auto_clearance: 0 paths under 1 in; ~20 s parked, ~26.8 s with the alliance FLOWER.

## 2026-12-11 — 2 Tips auto (GARDEN + both FLOWERS) from Pranav's visualizer sketch; turret ringing fix
- Pranav's raw path (visualizer "referecne2tip"): start (32, 8.7), GARDEN corner, alliance FLOWER, side FLOWER, park at the LZ
  edge. Its stops sat 1.4-4 in inside walls; rebuilt with sudoxE's outline. Plan then: tip 1 = preload + GARDEN, tip 2 = both FLOWERS (superseded above: the preload tips it alone). Start now FACES the wall (no 180 deg turn beside it).
  docs/AUTOS.md; `tools/auto_clearance.py` (all paths >= 1 in from anything they shouldn't touch; ~27.3 s estimated).
- `AthletechRobot.shoot` waits for the turret on target too (was flywheel only); `shootHereLeaving` keeps time for PARK.
- Turret: 19:15 BlueTeleOp rang +-10 deg at ~3 Hz after turn-stops. Sim (still-start plant, dead 0.024) didn't ring on the
  replayed aim; a moving-window fit made the plant snappier (tc 0.03, 2500/2600), and the closed loop matched the log only with
  ~0.08 s delay. `TURRET_KP_SCALE` 0.6 + `TURRET_PREDICT_SECONDS` 0.03, chosen over 0.06/0.085/0.1 s delays
  (`TurretRingingReplay.scaledKpAndLeadStopTheRinging`). Not yet on the robot. kp_scale written by the Autotuner and divided out
  by the pull and `tune_loop.py apply` (no compounding; `TurretTuningPullTest.scaledKpRunIsStoredUnscaled`).

## 2026-12-11 — New flywheel table from geeg's by ball flight (geeg undershooter on sudoxE)
- Pranav: the old table (geeg's LM2 +9) "close sucks, far good"; shooter = geeg's undershooter, flat on sudoxE's turret plate.
- CAD: sudoxE plate 1.93 in lower than geeg's -> exit 1.93 lower. Physics: speed dips ~42 in and rises closer; the old fit was a
  line (fell toward close). New 33-72 in table, `FLYWHEEL_FIT_DEGREE` 1 -> 3; method, evidence, bands: docs/FLYWHEEL_TABLE.md,
  `tools/flywheel_table.py` (now `shot_table.py`). Changes: +50 at 33 in, +20 at 36, −10 at 45-48, +22..72 at 63-72 (old clamped at 61 in).
- `FlywheelVelocityModel.distanceFor(v, extra, near)`: side of the dip; `ShotSolver.missInches` uses it (only recorded: the miss
  gate never holds a ball, `shotWillScore` has no caller but the recorder). `FlywheelVelocityModelTest` +2 tests.
- `SHOT_*` kept 72 / 48.58: 69 / 54.69 broke 5 ShotSolverTests (BallFlight only knows the coming-down crossing, so its shortest
  shot went 32 -> 43 in); pinning old values in the tests would be cheating (TESTING.md). Needs near-peak rising entries first.
- Profile: launcher motor_count 1, gear_ratio 1, exit 0.137 m, hood 69 deg (manual). `tools/check_auto_path.py` is stale (needs
  `Autonomous/Paths/AutoPathRoutes.java`, gone): not run.

## 2026-12-11 — Flywheel Interpolation Tuner runs from gamepad 1 only
- INIT: X = BLUE, B = RED (no Dashboard). Run: DPAD ^/v speed +/-10 (`VELOCITY_STEP`), Y = the table's speed here (re-arms
  the turret after a cutoff instead), A record, X undo, B flywheel, START table view (sorted points, fit, copy lines), MAIN
  relocalize; match LT/RT/RB/LB unchanged. Telemetry: one status block (distance, speed, actual, table vs you, still/on target),
  alerts only when something is wrong. Events unchanged, so `robot_log.py interp` still reads the points.

## 2026-12-11 — Flywheel "first high, last low": feed 860, table -30; ledger standing approval
- `SHOOT_INTAKE_VELOCITY` 2300 -> 860, `FLYWHEEL_VELOCITIES` -30 (1459..1529), WIPTest intake on speed control (evolution F30).
  The Flywheel Autotuner's FEED now starts at 860. Pranav gave standing approval for ledger entries (TESTING.md).

## 2026-12-11 — WIPTests 01:07 / 01:12: flat battery, hub resets
- Battery: rest voltage 12.0 -> 7.3 V within a run, 0.08-0.10 ohm battery+wiring (9-10 V median, 5.35 V low). Both runs ended in a
  hub reset: a 0.3-0.6 s loop stall, then the turret count +114 / +122 deg -> exactly 0 and the flywheel reading 0. `TurretBase` now
  keeps the angle through a reset (count ~0 after a >150 ms stall; `turret.hub_resets`); the flywheel guard covers the wheel.
  `robot_log.py summary` prints a POWER line (time under 9 / 7 V, resets).
- Healthy part: turret holds median 0.44-0.57 deg; 9-10 full-turn swings per 90 s of spinning; flywheel as F29 (FEED still due).

## 2026-12-11 — Dropdown always down (Pranav)
- "Intake dropdown always down, only comes up when we intake from a flower": `Dropdown.stateFor(fiArmDeployed)` everywhere (Intake,
  WIPTest, autos' FIArm, Flywheel Autotuner/Manual Tuner, MatchLoad). Autos now start with it down (front 8.11 + back 7.62 = 15.7 in).

## 2026-12-11 — Turret "settles off by different amounts"; flywheel FEED search; interpolation logging
- Turret: evolution T20. Travel -175..+200; `TurretSafety` self re-arm + jam fence; `TurretAbsolute` home from the ELC's analog
  output (`turretAbsolute`, analog input) calibrated by CALIBRATE (saved even when stopped with B after it); pull writes
  `TURRET_ABSOLUTE_FRONT_VOLTS/SIGN`. Without the wire nothing changes.
- Flywheel: FEED from a guess both ways (`FEED_VELOCITY` 1000 while untuned); Interpolation Tuner notes each point and
  `robot_log.py interp` prints the table. Ledger: CodeInTheLoopTest swing end (pending).

## 2026-12-11 — Relocalization and auto starts from the robot + field CAD (no tape)
- Field CAD (first read): 141.17 in wall to wall, walls 1.42 in inside the code's 0/144 (`FIELD_WALL_INSET`). Robot CAD (pose = dropdown
  down dead point): front 8.11 (Intake Dropdown plates; a lone "14mm Custom" spacer at 8.9 is a stray, its 5 twins sit at 6.61), side
  7.65. Relocalization was (8.07, 10.23), now (9.07, 9.53) red; the 6 autos' back-on-wall START 7.62 -> 9.04 (blue 136.38 -> 134.96);
  docs/autos/*.pp starts (stale 9.72/134.28) too. CELL y can't come from the CAD (HIVE arms tilt).

## 2026-12-11 — Still "slightly off" after the pod fix: relocalization outline, aim marks, friction readout
- 00:25 run: odometry fixed (turn leak ~0, 10.2 in / 1 deg after 190 s of driving). Battery fell to 5.90 V.
- Relocalization pose isn't sudoxE-with-dropdown-down: 10.23 front is the 12-01 read; 12-11 CAD frame front 7.63; the CAD draws the
  dropdown up with every part fastened (no hinge to turn), so its down reach needs a tape measure. Side 8.07 -> 7.65 (CAD).
- WIPTest aim marks (gamepad 2 X/B trim, A mark; `shooter.aim_trim`, event "aim on target"); `robot_log.py aim-marks` fits
  offset / ticks-per-deg / heading terms. Turret Autotuner now saves `kinetic_fitted` and `breakaway_first` (the clamp hid them).

## 2026-12-11 — "Turret doesn't aim at one point": the strafe pod was reversed (odometry, not turret)
- 00:08/23:45 WIPTests: relocalizations jumped 30-184 in (pose at y -65, x -115: off the field); heading only 2-15 deg. Stick right
  read as moving left; turning in place read 28-30 in/s sideways = 2 x yPodOffset 6.55 x omega. `yPodDirection` -> REVERSED.
  Everything on the pose was off: turret aim, shot distance, autos' paths. `robot_log.py summary` now prints the turn-in-place
  leak (MISTAKES M12). The 00:08 run was the build before the turret lead (meta has no TURRET_FEED_LEAD_SECONDS).
- Next run: relocalize in the corner, drive/turn/strafe, park back in the corner, relocalize: the jump is the drift left.

## 2026-12-11 — Turret turn-stop overshoot: feedforward lead; flywheel dead-encoder guard; Sim turret fitted to sudoxE
- Pranav: the turret tuning is good, keep improving it unasked (consent). Sim turret's speed/accel/coast/dead time fitted from logs
  (evolution T18, TEST_LEDGER pending); `TURRET_FEED_LEAD_SECONDS` 0.12 on. Not yet run on the robot: check `robot_log.py summary`
  "overshoot after the robot stops" (was median 9.6) on the next WIPTest.
- 23:45 run: flywheel reading died at 130.5 s and the PID pushed full power blind for 50 s (F28): `FlywheelEncoderCheck`,
  `flywheel.encoder_dead`, Driver Station "Flywheel encoder". Battery 8.56 V lowest (robot.md M3).

## 2026-12-10 — "Turret turns too much": not ticks/deg (CAD + datasheet), overshoot on turn-stops
- Pranav: corrects the right way, too far; get ticks/deg from the CAD (4000 CPR, not 8192). Checked: REALITY "Turret ticks/deg";
  44.444 is right. The logs show 6-16 deg overshoot after the robot stops turning (evolution T16); `robot_log.py summary` now
  reports it per run. Approach-brake tried in Sim, not shipped (no gain on a plant whose speed/accel aren't sudoxE's).

## 2026-12-10 — WIPTest 23:25: turret still turned with the robot, first ball high / last low
- Run was the old build (meta `TURRET_AIM_DIRECTION` 1.0): the -1 fix wasn't installed yet. Its own data agrees with -1: while the
  robot turned the encoder moved -0.26x the robot's rate, which +1 reads as counter-rotating; Pranav saw it turn with the robot.
  Installed (aim -1) after this read.
- Flywheel: evolution F27 (balls closer than the wheel can recover; spacing, not gains). Intake encoder works (M10, WIPTest now
  reads it). IntakeMotor got a dead-encoder fallback (`IntakeEncoderCheck`, `IntakeEncoderCheckTest`).

## 2026-12-10 — WIPTest 23:00 read (installed build with these fixes at Pranav's request)
- Flywheel: holds +-13 with power; the "worst" was the battery (evolution F26). (Said here the intake encoder read 0: wrong, WIPTest
  never read it; MISTAKES M10.)
- Turret: cutoff latched at 40 s after a soft stop at +27 deg and the turret rode with the robot for 6.5 min (evolution T14). The
  latch stays automatic; gamepad 1 Y now re-arms it (`TurretSafety.rearm`, logged `turret.rearms`; a still-jammed turret is cut
  again in 0.30 s, `TurretJamReplayTest`). The physical cause (slip or snag) still needs hands on the robot.
- Installed (`installDebug`) with forward home, 0.3 deg stall cutoff, re-arm, adopted flywheel tuning, WIPTest logging.

## 2026-12-10 — Turret "spins more and more with the robot": jams, stall cutoff, encoder slip suspected (WIPTest 22:45)
- The run had TURRET_HOME_HEADING 180 while the turret started forward (fixed in the entry below): aims 180 deg off, but steady.
- Code chain checked on the log: aim_raw moves opposite the heading (cancels it), the rate feedforward does too (robot +293 deg/s
  -> turret feedforward -281 deg/s), the encoder follows its target, and the Pinpoint heading sign is right (right stick ->
  negative omega in 73/82 loops; RobotCentricDrive right_x>0 = clockwise).
- The turret jammed twice: 20.47 s (275 deg/s to dead still at -5.3 deg under -2.2 V), 27.6 s (-9.5 deg under -5.7 V for 3+ s).
  The same stop at two encoder angles ~4 deg apart, in a region it crossed freely at 13.6 s -> the encoder likely slips against
  the turret in fast swings (check the 18T / encoder set screws). A stuck turret turns with the robot, as described.
- The dead-encoder cutoff never fired: "still" meant the exact same count, and the encoder flickered +-1 tick. Now "still" =
  within `TURRET_FROZEN_ENCODER_STILL_DEGREES` (0.3) of where it last moved from; `TurretJamReplayTest` replays the log: the first
  jam is cut at 20.75 s, nothing before. Dead-encoder Sim tests still pass (runs shorter: 117 deg mid-match, 47 from start).
- Not settled from logs (no field-absolute turret angle): if the encoder is fine, re-run CALIBRATE (home forward now) to recheck
  the aim direction.

## 2026-12-10 — Turret home now faces forward (Pranav; cable chain re-centered on it)
- `TURRET_HOME_HEADING_DEGREES` 180 -> 0: the aim (`Shooter`) subtracts it, so that is the whole aim fix. Travel stays +-200 deg
  from home (cable re-centered, Pranav's answer), now 20 deg past straight back each way. Start every OpMode facing forward.
- CALIBRATE: left/right marks are +-90 from the robot's front, so from home they are 90-H / -90-H; the aim direction now uses H
  (it assumed H = 180). The earlier calibration (aim +1, encoder +1) stays valid: those are wiring, not where home is.
- Notes below that say "straight back" for home are before this change.

## 2026-12-10 — 3-wheel Flywheel Autotuner: balls undercounted; FEED by count; tuning adopted
- Run 20280610-220149 (3 steel wheels): IDENTIFY accel 112/V, coast 1.05 V, lag 0.08 (session fit says 0.005), ks 0.61; TUNE kept
  kp_far 0.101 -> 0.151 (past measured noise 0.278). FEED: every burst "3 of 4 balls" -> slowed the feed for nothing; Pranav: all 4
  went in every time, dimed. Adopted at his call (`flywheel_agent.py apply`): gains, kv/ks, accel, coast, lag; no offset/feed
  (LEVEL/FEED unfinished). `FLYWHEEL_BALL_DROP = 71` seeds the observer (was a guessed 95).
- Cause and why it isn't "fixed" in the detector: evolution F24 (sensor limit; sweep found no setting right for 2 and 3 wheels).
  FEED now uses the counts; bursts end on a quiet wheel. `FlywheelContactReplayTest` replays the real session through the real
  observer (matches the robot's 3/3/3).
- Side effects of pulling real turret gains into the Sim: stale Sim turret replaced by the measured one, which exposed and fixed
  two turret bugs (evolution T12). `oldSystemMissesLikeTheVideo` now freezes the old system's config (ledger).

## 2026-12-10 — First sudoxE Turret Autotuner run pulled and installed
- 20280610-205838 (new build) DONE: calibration matched the code (44.672 vs 44.444 ticks/deg, aim +1, encoder +1), tuned gains
  pulled into TunedConstants and installed (`installDebug`, at Pranav's request; RC app relaunched, no OpMode run).
- The pull first wrote 44.672 into `TURRET_TICKS_PER_DEGREE`: a by-eye measurement replacing an exact 4000 x 4 / 360. Now
  `TuningAnalyzer.turretCalibration` replaces ticks/deg only past 2% (like the tuner); aim/encoder signs always. Reinstalled.
- 20280610-204931 was the old build (no CALIBRATE; stopped in step tuning): data only (evolution T10).
- Calibration is set, so the match-load turret swing (+-155 deg since 12-30) now runs in every tuner.

## 2026-12-10 — Match load revamp: one Match Load Tuner, data-grounded duty
- FlywheelLoadTuner and TurretLoadTuner deleted. `Tuners/Load/MatchLoadTuner` (group tuning) is the match TeleOp plus
  `MatchLoadMeter`: duty, flywheel hold (0.6 s after feeds left out), turret holding/tracking, loop, battery, current,
  voltage-filter fit. STOP saves /sdcard/FIRST/data/MatchLoadTuner/<time>/; `tools/match_load.py apply [--voltage]`.
- Why one TeleOp tuner, not inside the match TeleOps: the voltage fit needs one extra hub read per loop (slows real matches);
  not inside the autotuners: they hold the robot still, which is why a match load exists.
- Duty from the 2028-05-14/15 match TeleOps (9 runs, 2317 s): intake on 0.729, ~6.5 s cycle (was 0.5 of 4 s); aim moving
  0.59 at a median 56 deg/s over the whole travel (was: turret held still); current split intake 3.5 / flywheel 2.3 /
  drive 2.0 / turret motion 0.55 A of 7.7 A. The drive is still not loaded (~2 A short of a match).
- The turret load swings +-170 deg only once `TunedConstants.TURRET_CALIBRATION` is set (CALIBRATE pulled): on an
  uncalibrated ticks/deg (4x off if the CPR is per cycle) that swing would be ~680 deg real.
- The aim profile's inputs (0.32/0.32 s, 72 deg/s, 1.2) aren't what the meter reads (its 0.1 s rate window merges short
  stills); AimProfileTest checks they measure like the logs. match_load.py scales them by measured/REF.
- The turret voltage-compensation A/B is gone with TurretLoadTuner (compensation is decided off).

## 2026-12-10 — Turret: handoff, pose hold, safety, calibration (Pranav: quadrature needs the handoff; turret points anywhere after auto)

- **Root cause of "turret points in a random direction after auto"** (RobotLog 2028-05-15 134152/141055 Preload+Park ->
  134314/141157 TeleOp): the auto's pose was right (14.8, 107.5) until its last frame, written at Stop, read (0, 0, 0) (the
  Pinpoint zeroes after Stop) and `stopAll()` re-recorded the handoff from it. TeleOp started in the corner (it drove to y = -92),
  aimed from there, and only a relocalization fixed it. `HandoffState` keeps the last believable pose (rejects exact 0,0,0 and
  jumps faster than 200 in/s or 1080 deg/s); `HandoffTest` replays both real autos.
- **Turret handoff back** (quadrature is relative): the auto hands its encoder offset; TeleOp `continueFrom` = raw count now +
  offset (the hub keeps counting across OpModes), refused if past the travel (power cycle). Autos still zero at INIT.
- **Pose hold:** TeleOp without an auto holds the turret home until a relocalization (`TURRET_WAIT_FOR_POSE`); DS says so.
- Pedro's `PinpointLocalizer` sleeps 500 ms after its reset (default RECALIBRATE_IMU, keeps position), so TeleOp's `setPose` sticks.
- **Swings** (34-48 s of 134314): full turns while the driver spun 250-450 deg/s back and forth. Probed on 32 traces: holding swings
  during spins changes nothing (evolution T8); aim lead hurts (T8). Not changed.
- **`TurretSafety`**: TurretBase's limits in one pure class the Sim runs (was copied in `TurretTuning`, `TurretScenario`); new fast
  dead-encoder tier (T9) fixed the failing `deadEncoderIsCaught` without touching the test (ledger: the helper change).
- **Turret Autotuner**: reversed encoder fixed not faulted; delay measured; CALIBRATE (jog + A at left/right/back) measures
  ticks/deg, aim direction, home error, and stops (status `calibrated`) only if a sign is wrong or the scale is >10% off (2-10% off: it tunes on the measured scale); `TuningAnalyzer.turretCalibration`
  pulls them into `TunedConstants.TURRET_TICKS_PER_DEGREE / TURRET_AIM_DIRECTION / TURRET_ENCODER_SIGN / TURRET_CALIBRATION`.
  Jog: tap = short push (adapts), held = continuous (a constant jog couldn't land within 0.8 deg). `TurretCalibrationTest`: 1000 CPR
  measured 11.14 (true 11.11), reversed encoder / aim found, right code goes on to DONE.

## 2026-12-10 — Shots scatter: balls bunch; Flywheel Autotuner now tunes feed spacing

Pranav: "shots are hella inconsistent and inaccurate, they go everywhere, fix it in the FlywheelAutotuner".
- Evidence (RobotLog `20280610-011056-FlywheelAutotuner`, 46 bursts): first ball ~0.30 s after the blocker opens, then all 4 in
  ~0.15-0.2 s; one dip of 170-230 ticks/s, below -60 for ~0.4 s. Ball 1 on speed, balls 2-4 50-200 slow, by how tight they bunch
  (`-2 -120 -136` and `-2 +10 -5` on the same gains). Full power wins back ~30 ticks/s per 50 ms: no gain can, and the review
  loop flipped knobs on that luck (evolution F15).
- Pranav chose: tune feed spacing (slower shooting feed, a burst takes longer).
- `FlywheelAgentEngine` FEED stage (`feedTune`, before burst tuning and reviews): bursts judge themselves, no review menu. Pass =
  every loaded ball seen and within `BAND`, 2 bursts. Down x0.75 from `FEED_VELOCITY` until a pass (stop at `FEED_MIN` 500:
  says out of power, keeps the best), then 2 geometric splits for the fastest pass. A fail ends a trial after 1 burst. Fire
  timeout 5 s while feed tuning. Saves `feed_velocity`, `feed_tuned`, `burst_seconds`; channel `agent.feed_velocity`.
- `IntakeConstants.SHOOT_INTAKE_VELOCITY` (2300 = unchanged until a run sets it): TeleOp intake `SHOOT` state (right + left
  trigger), auto `shoot`, WIPTest (scaled to power). `flywheel_agent.py apply` writes it.
- Sim (`feedTuningSpacesBunchedBalls`, interval 0.05 s at 2300 and ∝ 1/feed — assumed, the robot will show): 2300 sees 2 of 4
  balls (worst 135) -> 782, all 4 within 22, 0.77 s a burst. `spacedFeedIsKept`: 2300 kept.
- Check after a run: auto `SHOT_FEED_SECONDS` (2-4 s) must exceed `burst_seconds` + first contact.

## 2026-12-10 — v2 observer plant + shot predictor on main (v1 flywheel)

Pranav: bring the updated flywheel observer plant and the shot predictor to `main`, keeping the v1 flywheel; `v2shooter` untouched.
- Ported from `v2shooter`: `FlywheelObserver` contact acceleration (`contactSeconds`, `contactWheelSpeed`, `contactAccel`,
  `felt()`, `predict` = mean over the contact), `Flywheel.getBallSpeed/getBallSpeedIn`, `BallFlight` + `ShotSolver` + `CellGeometry`
  (files as on `v2shooter`), `SHOT_PHYSICS` and the ball constants, Shooter/Blocker/auto `isReady` on ball speed, the new recording
  channels, Sim include + tests, `field_geometry.py`/`shot_video.py` defaults.
- Kept v1: one `shooter` motor, PIDVS gains, `ACCEL_PER_VOLT` 119.747, `COAST_VOLTS` 1.152, `FLYWHEEL_OBSERVER_LAG` 0, the table,
  `SHOT_RISE_INCHES` 48.58. Not ported: `FlywheelActuator`/`shooter2`, `FLYWHEEL_FIRST_BALL_TRIM`.
- `SHOT_TIMES_OF_FLIGHT` removed (never filled; `BallFlight` gives the time).
- `FLYWHEEL_OBSERVER_LAG` 0 is right for sudoxE (evolution F16: fitted 0.000/0.005; the 35 ms is the old robot's). The Sim's
  burst plant is the old robot's (reads ~35 ms late), so `contactSpeedIsWhatTheBallGets` sets lag 0.035 itself.
- `TurretControllerTest.deadEncoderIsCaught` fails, same on the previous commit: not from this.

## 2026-12-10 — Turret encoder back to quadrature

The user's call: the ELC Encoder V2 runs in quadrature, not analog.
- `turretEncoder` is now a motor-port encoder (`Utility/Encoder` on a `MonitoredDcMotorEx`). In the RC config, set it as a motor
  on the free motor port (main uses 7 of 8: 4 drive, `shooter`, 2 intake) that the encoder is plugged into.
- Relative, so `TurretBase` zeroes it at INIT with `Encoder.zero()`: a software offset, no `STOP_AND_RESET_ENCODER`, so a motor
  on that port keeps its mode. **The turret must start exactly straight back.** An auto that ends off home hands TeleOp that
  error (autos home at the end, so that's ~the hold tolerance).
- Kept 4000 counts an encoder turn (datasheet CPR) and 44.44 ticks/deg. Check it: turn the turret 90° by hand, the "Turret
  encoder" INIT line should read ~4000 ticks and ~90°. If it reads 1000, the CPR is in cycles: set
  `ShooterConstants.TURRET_TICKS_PER_DEGREE = 4000.0 / 360`.
- Direction: `TURRET_ENCODER_DIRECTION` (FORWARD). Turning the turret by hand toward +aim must count up.
- Removed: `Utility/AnalogEncoder`, `TURRET_ANALOG_*`, the Turret Home Finder OpMode, the ±45° start window and the 45°-per-loop
  unwrap limit (the hub counts edges itself).
- The two entries below (12-06, 12-01) describe the analog setup and are superseded for the encoder.

## 2026-12-06 — Shots: backspin, drag and the wheel's acceleration

**The ball in the air** (`Systems/Flywheel/BallFlight`, twin `Flight` in `tools/field_geometry.py`; numbers in docs/FIELD.md).
- **Spin:** the ball rolls between the wheel and the still hood, so it leaves with backspin of about its own speed.
  - Magnus lift goes across the path. On our 72° lob that's mostly backward on the way up: a still shot needs more speed and
    flies longer than with drag alone.
  - The drag-free arc said 0.72 s at 48 in; the model says 0.81 s.
- **Used by:**
  - `ShotSolver`: moving shots, the flight time and the miss gate;
  - `CellGeometry`: the feed gate's window and each ball's window in the video fit.
  - `SHOT_PHYSICS` off gives back the old arc exactly.
- **The flywheel table stays the truth for still shots.** The model turns a still distance into a launch speed and back; a
  moving shot is solved as the launch speed and heading that bring the real ball down on the goal. That becomes the "equivalent
  still distance" whose table speed the flywheel runs.
- **Moving-shot solve:** damped Newton on (speed, heading).
  - Starts: last loop's answer (≈2 iterations), the virtual-goal guesses, then a coarse scan.
  - `ShotSolverTest` checks every shot it solves lands within 0.05 in. Every one it can't is proven unsolvable within the
    table's speeds by brute force: fast toward a close goal leaves a throw shorter than any 72° shot, and fast away needs more
    speed than the table has.
  - `shooter.shot_solved` logs it, and an unsolved shot aims as if still.
  - The turret aims along the solved heading (`virtualGoal` = turret + the solve's aim), not at goal − v·t.
- **Cost:** two solves + the miss ≈ 110 µs on a desktop per loop. The window is ≈ 250 µs when recomputed, reused within 1 in,
  or 6 in for 0.1 s. Shooter's window shares the solver's flight, so there's one still-shot table: ≈ 80 ms to build on a
  desktop (~10× on the Control Hub, at INIT and whenever a `SHOT_*` constant changes on the dashboard).
- `SHOT_TIMES_OF_FLIGHT` is gone (never filled). The model gives the time; tune drag and lift against measured flight times.
  `SOTM_TIME_SCALE` now scales the robot velocity the solve counts.
- **Launch angle:** `field_geometry.py fit-angle` on the old bot's table says 63.5° (physics) / 66.5° (drag-free), not 72°. But
  both imply a launch at 0.9 of the wheel's surface speed (a rolling ball gets ~0.5), so that table can't pin it. 72 stays
  until sudoxE's table is fit.

**The wheel's acceleration:** a ball rides the wheel for `FLYWHEEL_CONTACT_SECONDS` (0.04 s) and leaves with its mean speed
over that. A wheel still recovering from the last ball (or overshooting) gives it a different speed from the one read just
before.
- `FlywheelObserver`: `contactSpeed` = the wheel just before + half its acceleration × the contact time
  (`contactWheelSpeed`, `contactAccel` logged too).
  - `predict` (the feed gate's view) is the mean speed over the contact.
  - `felt()` is the same for a ball touching now.
- `Flywheel.getBallSpeed()` / `getBallSpeedIn(s)` are what everything about the shot uses: the miss gate, the auto's "fast
  enough" check (judged at `firstContactSeconds`, when the ball gets there), the ShotGate, the SHT's ball scores.
  `getCurrentVelocity` stays for control and display.
- **Sim:** `FlywheelBursts` now judges each ball by the wheel's mean speed over its contact (its own drop added back).
  `contactSpeedIsWhatTheBallGets` (balls 0.2 s apart): the code's per-ball speed is 6.6 ticks/s from the truth, against 8.8
  reading the wheel just before.
- **Video fit:** newer logs' `flywheel.contact_speed` is that speed. For older logs `shot_video.py` adds the same half
  acceleration from the logged observer. `sht-20280515` refreshed with the physics windows (all 49 marks kept), and its
  proposed table didn't change.

**Still failing, not from this:** `FlywheelBurstTest.oldSystemMissesLikeTheVideo` (failed before, now 0.36 vs 0.40) and
`TurretControllerTest.deadEncoderIsCaught` (turret only).

## 2026-12-06 — Goals: no more DECODE CLOSE/FAR

- **What the field has:** each alliance HIVE has 2 CELLs, the field CAD's **Cell (Scoring)** and **Cell (Audience)**. Read
  from the field assembly over the Onshape API: CAD origin = field center, Pedro = CAD + 72.
  - HIVEs at x 59.25 / 84.75.
  - Scoring cells at y ≈ 87–92 and audience cells at y ≈ 52–57 (part origins, not the openings).
  - That matches the `FieldConstants` aim points, so no number changed.
- **What changed:** only DECODE's close/far-zone wording:
  - `RED/BLUE_GOAL_SCORING_*` / `_AUDIENCE_*` and `FieldConstants.HIVE_CENTER_Y` (was `ShooterConstants.FAR_ZONE_CLOSE_ZONE_BARRIER`);
  - `Goal.onScoringSide` / `getCellCoordinate(scoringSide)`;
  - the autos' `FIRST_CELL_SCORING_SIDE`;
  - the log channel `shooter.scoring_cell` (was `close_cell`) and its events `cell SCORING side` / `cell AUDIENCE side`.
- **Behavior is the same:** the Shooter aims at the CELL that opens toward the robot's half (3 in of hysteresis), and
  the flywheel speed comes from the one distance table.
- **One fix:** the driver's d-pad goal nudge now moves the CELL the aim actually picked. It used to re-pick without
  hysteresis, so near y = 72 it could nudge the other CELL.

## 2026-12-06 — Tune loop: SHT + video -> code

`tools/tune_loop.py`, steps in docs/TUNE_LOOP.md. Decisions:
- **The SHT's learned gains never reached the code before.** It resumed from its own SD card session, and
  `TunedConstants` was rebuilt from the last Turret Autotuner every build.
  - Now `apply` writes the flywheel gains into `FlywheelConstants`.
  - It writes the turret gains into `TunedConstants` and `tuning-data/tune-loop/accepted.csv`. `TuningAnalyzer.reviewed`
    re-applies that file every build unless a Turret Autotuner run is newer than the reviewed SHT session (same robot
    clock, names compare as text).
  - `TunedConstants.TUNE_LOOP_SHT` makes the SHT skip resuming that session and older ones.
- **The video's vote is a veto, not a score.** Too few balls per trial to re-judge a knob from the video. A trial whose
  marked balls were 25%+ spoiled (jam, hit, rattled, ...) doesn't move the code.
- **SHT time vs robot-log time:** the robot log's zero is at INIT, the SHT's at START (7.85 s apart in the 2028-05-15 00:29
  session, 0.55 s in the 13:20 one). Found by flywheel-speed cross-correlation around the first-loop difference, ±3 s,
  correlation 0.98-0.99.
- **Pods from turns in place:**
  - Fit: v_field = R(heading) · e · omega, where e is the offset error in the robot frame.
  - On the old bot's logs: 0.28 ± 0.22 and −0.59 ± 0.24 in. Not significant, so it proposed nothing. That bot's
    logs say nothing about sudoxE.
  - A robot that physically turns about another point looks identical, so the video (does it stay on its tiles?) decides.
    Pods are hardware: `--pods` only after asking.
- **Turret travel stays ±200°** (`ShooterConstants.MIN/MAX_TURRET_POSITION_IN_DEGREES`). The loop doesn't touch it.

## 2026-12-06 — sudoxE: every mechanism, and the FIArm linkages

Done by the AGENTS.md rule "Porting the code to a new robot or CAD". CAD frame: −Y forward, +X left, Z up; drive center CAD
(−2.975, −1.21); floor z −1.23.

| Mechanism | Actuators / sensors (CAD) | Drive | Code | Status |
|---|---|---|---|---|
| Drivetrain | 4× goBILDA 6000 rpm bare, 104 mm mecanum | geared to 108T hub gears | `DrivetrainConstants`, Pedro | Foresight constants are the old bot's: re-run Pedro tuning |
| Odometry | Pinpoint, 2× 4-bar 32 mm pods | — | `xPodOffset −3.31`, `yPodOffset −6.55` | directions: Pinpoint tuner |
| Turret | 2× Axon Max (CR), ELC Encoder V2 quadrature | 80T→20T, 18T→72T (net 1:1); encoder 4:1 | `TurretBase`, `AnalogEncoder` | done (12-06 entry below); range: see below |
| Flywheel | 2× goBILDA 6000 rpm bare | 20T→40T belts (2:1 down) | `Flywheel` (`shooter`, `shooter2`) | gains and table re-tune |
| Feeder rollers | driven off the flywheel shaft | 40T→20T | none needed | — |
| Hood | stationary hood | none | none | — |
| Intake | rollers, intake motor | belts | `Intake`, `GeneralVeloMotor` | unchanged |
| Blocker | Speed Servo + 4-hole servo arm → Stopper Linkage → Ball Blocker | four-bar | `Blocker` | below |
| Intake dropdown | 2× Axon Mini | non-Grashof four-bar each | `Systems/Intake/Dropdown` (`dropdownleft`, `dropdownright`) | split 12-06, below |
| **FIArm** (flower-intaking arm) | flower linkage: 1× goBILDA Speed Servo | Grashof four-bar | `Systems/Intake/FIArm` (`flower`) | split 12-06, below |

**Corrected later on 12-06:** the dropdown is not part of the FIArm (Pranav: "the intake dropdown is 2 servos and different
from FIArm which is Flower intake arm ... only 1 servo"). TeleOp: FIArm = gamepad 1 left bumper, dropdown down whenever the
intake runs. The autos still deploy both together at the FLOWERS (their poses come from the dropdown's reach) until he says how
they should go. The linkage numbers below were already per mechanism and stay; constants are now `DROPDOWN_*` and `FIARM_*`.

- **Dropdown** (per side; pivots and pins from the mates, in the side plane):
  - links: servo axis (−5.72, 4.15), crank pin (−7.00, 3.95), coupler pin on the dropdown (−8.32, 3.60);
  - the dropdown pivots on the first intake roller shaft (−7.66, 3.26);
  - crank 1.296, coupler 1.366, rocker 0.742, ground 2.134 in;
  - **non-Grashof**: the servo can turn only −55..+86° from the CAD pose.
  - The CAD pose is the dropdown's down dead point: the output is at its extreme, so a push on the rollers can't
    back-drive it.
  - From there either way raises it: +55° servo → 92° up, −55° → 86° up, right at the other toggle (avoid).
- **Flower linkage:**
  - links: Speed Servo axis (−5.01, 6.28), 120 mm beam crank → `Flower Linkage` → `Flower Plate`;
  - the plate pivots on the 10-hole U-channel at (−5.91, −0.52);
  - crank 4.105, coupler 5.051, rocker 6.941, ground 6.859 in; Grashof, so the crank turns all the way round.
  - The CAD pose is the plate's down end (output extreme), and either way raises it: 150° → ~70° up (max 73°).
- **Code:**
  - `FIARM_DEPLOY` {left, right, flower} = each servo's position at its down dead point.
  - `RETRACT = DEPLOY + FIARM_RAISE_SERVO_DEGREES / FIARM_SERVO_RANGE_DEGREES`: {55, 55, 150} over {355, 355, 300}. The ranges
    are the Axon and goBILDA defaults; set them to how the servos are programmed.
  - 2026-12-09: the degree math is gone (Pranav). Dropdown: both servos REVERSE, `DROPDOWN_DOWN` 0.0, `DROPDOWN_UP` 0.13.
    FIArm: plain `FIARM_DEPLOY` / `FIARM_RETRACT` positions.
  - New servo: `flower`. The positions are clamped to 0..1.
- **Calibrate on the robot:**
  1. Set each `FIARM_DEPLOY` so its linkage sits exactly at the down dead point. That's the point where turning the servo
     either way starts lifting.
  2. Check that RETRACT lifts each part and nothing hits.
  - The raise direction can't be wrong (both ways lift), but the dropdown must not go the −55° way, into its other toggle.

**Blocker:**
- Links: servo (1.12, 2.75), arm pin (0.34, 2.22), blocker pin (−0.37, 1.87); the blocker pivots on the 80 mm shaft at
  (0.06, 0.60).
- Crank 0.943, coupler 0.792, rocker 1.341, ground 2.397 in. **Non-Grashof**: the servo can turn only −32..+92° from the CAD
  pose.
- The CAD pose is a dead point (the output's extreme), so a ball pushing on it can't open it. That's BLOCK.
- Measured on the robot (Pranav, 2026-12-08): `BLOCKER_CLEAR_POSITION` 0, `BLOCKER_BLOCK_POSITION` 0.29, direction FORWARD. Both
  positions are now plain constants (CLEAR is no longer worked out from BLOCK).

**Turret cable chain.**
- It's a rotary chain in three rings about the turret axis:
  - inner, on the turret's Bottom Turret Plate, r 2.9-3.8 in;
  - chain links, r 4.0-5.4 in;
  - outer, on the chassis Turret Plate at 135° CW from the front, r 5.6-6.4 in.
- The links are fastened in one pose, with no joint limits and no stops modeled. So the CAD can't drag to an end, and
  ±200° from home is unconfirmed.
- Turn the turret by hand to each end with the wiring in, and set `MIN/MAX_TURRET_POSITION_IN_DEGREES` to that minus margin.

## 2026-12-06 — sudoxE CAD re-read: pods, turret encoder, mass

Onshape `3db883199cbbc6a4de3fb1aa`, Main Assy, read on 12-06.

**Pinpoint pods.** Each wheel's center and axle direction came from its tessellated geometry. Drive center = CAD
(−2.975, −1.21); −Y = forward, +X = left.
- Forward pod (axle along X, rolls along Y): wheel at CAD (−6.28, 5.19), so **3.31 in right** of center:
  `xPodOffset = −3.31` (goBILDA: left is +).
- Strafe pod (axle along Y, rolls along X): wheel at CAD (0.74, 5.34), so **6.55 in behind** center:
  `yPodOffset = −6.55` (forward is +).
- The CAD hangs both arms below the floor (springs not compressed). That moves each wheel only along its own rolling
  direction, which these offsets don't use.
- The pod directions are still the old bot's: run the Pinpoint tuner. The Foresight constants are the old bot's too.

**Turret encoder: why it needs no homing, and the one rule it does need.** (Superseded 2026-12-10: quadrature now.)
- The ELC Encoder V2 analog output is absolute over one turn of its own shaft (0-3.3 V, factory zero at the notch).
- Measured from tooth edges:
  - the 72T is an external spur gear, tip radius 2.55 in (OD 5.1 in, module 1.75);
  - the 18T sits 3.10 in from the turret axis, exactly (72+18)·1.75/2 = 78.75 mm;
  - the encoder insert is on that 18T's shaft (with the 20T the servos drive).
- So the encoder turns 4× per turret turn, and a voltage names the turret's angle only within 90°.
- The fix is to start the turret within ±45° of straight back, not to home it: then exactly one angle in that window
  matches the voltage.
  - Every auto homes the turret at the end, so TeleOp INIT is always in the window.
- Removed:
  - `TurretBase.startPosition` and `Shooter.turretStartPosition`;
  - the quadrature fallback (`TURRET_ENCODER_ANALOG`) and `wrapIntoTravel`;
  - the auto handoff's turret ticks.
- `TURRET_ANALOG_HOME_VOLTS = 0`: mount the encoder with its notch on the white mark when the turret is straight back, or
  measure the volts there.
- Making it fully absolute would need the encoder to turn 1:1 with the turret (on the turret axis, or its own 72T).
- The cable chain isn't in the assembly, so the ±200° travel isn't checked by CAD.

**Mass:** 9.38 kg in CAD, with no wiring; the center of mass is ~0.15 in ahead of the drive center. Profile
`robot.mass_kg = 9.38` (manual).

## 2026-12-05 — Blaze removed

BlazeFTC is gone, at Pranav's request. It had been off (`BlazeConstants.ENABLED = false`) since the 2028-05-12 runs froze loops
150-650 ms.

- Every OpMode now runs exactly the way it did with Blaze off: one loop that reads, updates the follower and the mechanisms, and
  writes.
- **Deleted:**
  - `Utility/Blaze/` (`BlazeSession`, `BlazeLocalizer`), `Constants/BlazeConstants`, `tools/blaze_check.py`;
  - the `dev.anygeneric:blazeftc` + `blazeftc_pedro3` dependencies and their Maven repository.
- **Deleted from `TeleOpBaseOpMode`:** the `usesBlaze` / `driveUpdate` / `mechanismUpdate` / `updateFollower` / `runDrive` /
  `mechanismsInLoop` hooks and the shared lock.
- **Also deleted:**
  - `Drivetrain.throughFollower`; `readButtons` / `driveFromSticks` are back inside `update()`;
  - `Shooter.mechanismsElsewhere` and `Intake.motorElsewhere`;
  - the auto subsystems' `control()` callbacks and locks;
  - the `blaze.*` recording channels.
- Every hub's bulk cache is cleared each loop again; the Expansion Hub's used to be skipped when Blaze filled it.
- `TemporalLog.record` stays `synchronized` (harmless). The Blaze notes below are history.

## 2026-12-01 — New robot sudoxE (V2) from CAD

Source: Onshape doc `3db883199cbbc6a4de3fb1aa` ("'sudoxE' - V2 Biobuzz Athletech 26-27", Main Assy), read through the
API on 12-01.

**Frames:** same as the old CAD: −Y = robot forward (the intake), +X = left, +Z = up.
- Drive center (the middle of the 4 mecanum wheels): CAD (−2.975, −1.21).
- Floor: z = −1.23 (wheel center 0.81, 104 mm wheels).

**Outline from the drive center:**
- Frame front 10.23 in (the drivetrain plates, dropdown up), back 7.62 in, sides 8.07 in.
- `FieldConstants.ROBOT_CENTER_TO_*` were 9.72 / 7.64.
- The autos start back-on-wall, so their `START` moved 9.72 → 7.62 (blue: 134.28 → 136.38).
- The path clearances in docs/AUTOS.md were checked with the old outline, so check them again.

**Turret:**
- Axis at CAD (−2.97, −0.88): **0.33 in behind** the drive center, centered left/right (`TURRET_POSITIONAL_OFFSET` was −2.82).
- **Home (INIT, turret 0) faces straight back.** `TURRET_HOME_HEADING_DEGREES = 180` is subtracted from the aim in `Shooter`.
- Travel stays ±200° from home, which is now 20° past straight *ahead*. The cable chain range wasn't checked in CAD.
- Drive: 2× Axon Max with 80T hub gears → a 20T slip-fit gear (4× up), and an 18T on that shaft → the 72T turret gear
  (4× down). Net 1:1, as before.
- Encoder (superseded 2026-12-10, quadrature now): an **ELC Encoder V2 in analog mode** (East Loop Components; datasheet: 0-3.3 V over one shaft turn, 0 at the notch,
  quadrature 4000 CPR, 3.3-3.6 V supply) on the 18T shaft, so it turns 4 times per turret turn. It's on an analog port,
  still named `turretEncoder`, so set it as an Analog Input in the RC config.
  - `Utility/AnalogEncoder` turns the volts into a fraction of a turn and unwraps it (the shorter way round) into a continuous count
    of `TURRET_ENCODER_TICKS_PER_REV` (4000, its quadrature CPR, so both modes agree) a turn. So
    **`TURRET_TICKS_PER_DEGREE = 4000·4/360 ≈ 44.44`**, and everything downstream stays in ticks.
  - Velocity comes from the change in count over time.
  - `TURRET_ANALOG_DEADBAND_TICKS` (5, about 0.1°, ~4 mV) holds the count still through analog noise. Without it, noise would look like
    motion to the dead-encoder cutoff, the "has counted" cap and the pulse hold.
  - `TURRET_ANALOG_MIN/MAX_VOLTS` (0 / 3.3) are the datasheet's range. Check the real ends at the wrap by hand.
  - **Unwrap limit:** the encoder can turn at most half a turn (45° of turret) between reads. At ~600°/s that is a 75 ms loop.
    The old 150-650 ms Blaze freezes would break it (Blaze is off).
  - `TURRET_ENCODER_ANALOG = false` goes back to quadrature on a motor port.
  - **Absolute at INIT.** The output repeats every 90° of turret: the encoder sits on the 18T pinion's shaft, re-checked in CAD on
    12-01. So a reading alone can't tell 10° from 100°.
    - `TURRET_ANALOG_HOME_VOLTS` was the volts with the turret exactly straight back.
    - With it set, `TurretBase` takes the angle that reads like that and is nearest to the hint: the auto's handoff if there is
      one, otherwise straight back.
    - So the turret only has to start **within 45° of straight back**, not exactly. An auto that ends with it anywhere still hands
      over correctly.
    - Below 0 (the default, not measured yet): the old way, home = wherever it points at INIT.
  - Gone: the gamepad 2 B/X home nudge (`TURRET_HOME_POSITION_INCREMENT`).
  - Kept: `AutoHandoff`'s turret angle, as the hint that picks the right 90° when the turret ends an auto more than 45° from
    straight back.
- The turret's `TunedConstants` gain is in ticks, so it changes with ticks/deg. Re-run the Turret Autotuner.
- In the profile, `turret.ticks_per_degree` is still the old bot's measured 68.27 (a manual value can't overwrite it).

**Flywheel:**
- **2× goBILDA 6000 rpm bare**, one on each end of the flywheel shaft, facing each other. Each runs a **20T → 40T** GT2 belt,
  so the wheel turns at half motor speed.
- Three 72 mm SWYFT wheels + a 72 mm Rhino; the axle is **10.24 in** above the floor (old 9.30).
- The feeder: a 40T on the flywheel shaft → 20T → two 70A 1 in wheels under the flywheel.
- Code: `shooter` + `shooter2` (`FLYWHEEL_MOTOR_2_DIRECTION` opposite), `FLYWHEEL_MOTOR_TO_WHEEL = 2`.
- `SHOT_RISE_INCHES` 48.58 → 47.64 (exit 0.94 in higher with the axle). The hood exit point wasn't re-derived.
- **Speed range:** the old table asked for 1450-1520 motor ticks/s at 1:1, about 3100-3260 wheel rpm. With 2:1 the wheel tops out at
  ~3000 rpm (2800 ticks/s at the motor, unloaded). So the old wheel speeds can't be reached, and the table, gains
  (`ACCEL_PER_VOLT`, kv, ks) and observer all need re-tuning on this bot.
- Profile: `launcher.motor_count = 2`, `launcher.gear_ratio = 2`, `launcher.offset_forward_m = −0.0084`,
  `launcher.exit_height_m = 0.316`, `robot.length_m = 0.453`, `robot.width_m = 0.410` (all manual, CAD).

**FIArm (intake dropdown):**
- Still 2× mirrored servos (Axon Mini, `dropdownleft` / `dropdownright`), on axes ±X at CAD x = −9.70 / 3.75.
- They now drive the dropdown through a linkage (`Linkage`) instead of directly. No code change: same two `setPosition`s.
- `FIARM_RETRACT` / `FIARM_DEPLOY` are the old bot's and must be re-set on the robot.

**Not changed:** the Pinpoint pod offsets (re-run the Pinpoint tuner; in CAD the pods sit ~6.6 in behind center), the drive
model, the old flywheel Sim replays (`FlywheelBurstTest` keeps 48.58: it replays the old bot's logs).
**Also in CAD:** a Flower linkage with one Speed Servo on the Flower Servo Block, and a Stopper Linkage + servo arm by the
ball blocker. Neither has code yet.

## 2026-11-14 (later still) — Flywheel gains from the logs; balls come 0.17 s apart

- **`tools/flywheel_fit.py`:** runs the observer's model over the logged loops (speed, power × supply) and fits the wheel.
  It also measures the balls, the battery and the loops. Output: `tuning-data/flywheel-fit/plant.properties`, read by
  `FlywheelBursts.Config.fitted()`.
- **On the 2028-05-15 SHT log:**
  - **The wheel:** accel 153, coast 0.40 V, kv 0.00467, lag 0.023. That's only 4% less surprise than the code's (165, 0.70,
    0.00475, 0.035), inside the hub's 20 ticks/s steps. So the Sim keeps the code's wheel (`wheelFit=0`), and so do the
    observer's constants.
  - **The balls:** drop median 70 ticks/s (spread 34; the biggest look like two balls at once).
  - **Timing:** first ball 0.25 s after opening, then every **0.17 s** (40 gaps; most 0.12-0.20).
    - The readings show the wheel re-dipping, so most are real balls. The −101 short ball was 0.148 s after the one before.
    - A guard counting a contact only when the reading falls changed little (89 → 82 contacts).
    - The Sim had assumed 0.30 s.
  - **The rest:** battery 12.9 → 11.5 V with 1.6 V dips; loops 34 ms.
- **What spacing does** (`FlywheelTuning.verify`, the logs' balls, 8 wheel cases × 3 seeds × 15 min, about 10,800 balls
  each):

  | Ball spacing | Misses, no gate | Misses, gate |
  |---|---|---|
  | 0.17 s (as logged) | 19% | 13.5% |
  | 0.22 s | 6.5% | 4.5% |
  | 0.30 s | 0.4% | 0.5% |

  No gain fixes 0.17 s. The gate can't either: the next ball is past the blocker before the first one's dip shows. Spacing
  the balls would fix it, but the user wants feeding as fast as possible, so that's out.
- **What fast feeding leaves** (session's balls, the table's own error per gain):
  - **Burst lift** (`FLYWHEEL_BURST_LIFT_SHARE`): aim a share of the fast-side window over the target while feeding.
    - Alone it helps: 15 → 11% (narrow windows), 5.5 → 2.9% (wide).
    - With the table's error in, it only trades first balls long for later ones short: 14.7% at 0, 14.1% at 0.1, 16.1% at 0.3.
    - So it's **off**, and the SHT tries it (`burst_lift` knob).
  - **Pre-kick at the expected contact:** 15 → 12% at best. The gaps vary ±0.06 s, so it's off.
  - **One continuous shot** (`FLYWHEEL_BURST_FEED_SHARE`, the user's idea): while balls flow, push the share of the learned
    drop over the learned gap.
    - It centers later balls (ball 2 median −15 → −1 at 0.75).
    - Misses don't fall: 14.7% at 0, 15.0% at 0.5, 17.1% at 0.75, 22.8% at 1. A long gap leaves the wheel fast; a short one
      still leaves it slow.
    - The miss rate is set by how much the balls scatter, not by their average. So it's off, and the SHT tries it
      (`burst_feed` knob).
  - **What's left are the tails:** gaps of 0.08-0.12 s and 120-180 drops (two balls at once). The observer needs 60-85 ms to
    see a ball.
  - **Hardware what-ifs** (spread 10, gains 0.4-1): as is 13.7%; wheel 1.5-2× heavier 12.8-13.4%; a second motor 9.4%; both 8.0%.
  - **`oldSystemMissesLikeTheVideo` now runs on that session's balls:**
    - Old system: later balls 25-58% out, first 5-16% (video: 71% / 20%). The narrow windows (gain 0.4) come closest.
    - New system: 2.4% out (gain 1) to 29% (gain 0.4) at spread 6. So the window width the SHT probes measure decides how
      many still miss.
- **Gain search** (`FLYWHEEL_TUNE=1 ... --tests *FlywheelTuning*`, steps x0.8-1.25, 2 passes): kp_close 0.072 → 0.09,
  kd 0.0003 → 0.00027, observer gain 0.35 → 0.44, observer lag 0.035 → 0.032.
  - **On the logs' balls:** 19.1% → 16.0% misses at 0.17 s, 6.5 → 5.1% at 0.22 s, 0.4 → 0.3% at 0.30 s. With the gate:
    13.5 → 12.7%.
  - **On the Sim's old ball guess** (95 ± 15, 0.30 s): 7 → 16 misses in 10,800.
  - A half step got less on the first and cost about the same on the second, so the full step went in.
  - kp_far and max_p stay.
- **Tests:** `oldSystemMissesLikeTheVideo` keeps the old gains for "old". The SHT tuner test's waiting check is now "no
  worse" (≤1.15×): from its bad start the tuner's gains move within the noise. 102 tests, 0 failed, 3 skipped (2 need
  `FLYWHEEL_TUNE` / `FLYWHEEL_CANDIDATE`).

## 2026-11-14 (later) — Table re-fit, gate starvation, SHT probes

- **The −23 table change was too far.** It assumed exit speed proportional to wheel speed (exit gain 1), which makes each
  ball's window ~110 ticks/s wide.
  - The old video's balls all sat within about ±15 of the table's speed, so they only pin the fast edge (old table +5..+15).
    Every gain 0.35-1 explains them about as well.
  - The 1425 table ran 1412-1418 at 36-38 in, 9-27 under every ball that scored. No ball scored under 1446 at 38-40 in.
  - Physics doesn't settle it: 72° with gain ~0.45, or ~68° with gain 1, both fit the table's slope.
- **`shot_video.py fit` now:**
  - keeps gains 0.3-1, weighed by the evidence, and samples gain and middle together;
  - picks the line that scores most often (`--spread` 12);
  - never puts the table more than `--trust` 10 outside the speeds seen to score near each distance;
  - finds balls from the observer's contacts in newer logs.

  Result: `FLYWHEEL_VELOCITIES` [1425, 1425, 1440, 1467, 1507] → [1442, 1442, 1452, 1477, 1512], the old table minus 8 (1436 at 38 in,
  1459 at 46, 1482 at 54). Modeled chance to score 0.972 → 0.989 (spread 8).
- **Sim windows** narrowed to exit gain 0.6 (−39/+28). `FEED_GATE_WINDOW_SCALE` 1 → 0.6.
- **Sim vs video** (`oldSystemMissesLikeTheVideo`, old controller + old table at each gain, table error from the fit):
  - Later balls: 65-81% out at every gain (video 5 of 7).
  - First balls: 2-3% out with 6 ticks/s of ball-to-ball spread, 13-18% with 14 (video 8 of 41, half low-confidence rims).
  - So the video's first-ball misses need ~14 of spread the wheel can't see (ball differences, aim). With it, the new system
    still misses ~4-5% (gain 0.6-1) to 14% (0.4). Unproven: the SHT video says.
- **Gate starvation (sim, badly tuned wheel):** 9.4 s a ball. Two causes, both fixed:
  - **It shut for the next ball while the first wasn't past the blocker yet** (the gate's 0.12 s commit vs the sim's 0.10).
    That stopped both, and with no ball out it reopened and did it again. Now later balls only count once the first is past
    `commit` + `firstGuard` (40 ms) after opening.
  - **Reopening with a ball in flight taught `Flywheel` a short first-ball time** (0.24 → 0.15). It now learns that only from
    openings with nothing in flight (shut ≥ `FLYWHEEL_CONTACT_AFTER_CLOSE`).

  After: 0.42 s a ball, 540 of 540 balls out, 3 misses. At 10 V + sags + heavy balls: 0 misses at 0.39 s a ball (was 66 balls
  at 1.72).
- **Tuner stall:** a trigger press the gate let no ball out of never started a burst, so the knob value on trial was never
  judged and stayed on. `FeedGate.starved` counts those presses, and `FlywheelHyperTuner.starved()` scores them as a burst at
  the window's edge plus the wait.
- **SHT test changed:** with the gate on, a bad model shows up as waiting, not ball error. So `shtTunerFixesABadModelInOneSession`
  now checks that every ball goes, ≤1% miss, ≤1 late miss, and the wait falls (39 → 30 s a third). It no longer checks the
  error drop.
- **SHT probes** (`SHTStabilityTuner.PROBE`, on): bursts in turn at {0, 0, −20, 0, 0, +12, 0, 0, −35} off the table, changed
  once a burst's balls are in.
  - Recorded as `sht.probe` and the `table_probe` column; `Shooter.tableOffset` applies it.
  - Some probe balls miss on purpose: they measure the slow edge and so the exit gain.
- **New log channels:** `flywheel.contact_speed`, `flywheel.contact_ago`, `blocker.feed_gate_starved`.
- **Checked:** the Sim passes (100 tests, 0 failed, 1 skipped), TeamCode compiles, the new ball finder was tested on a
  synthetic log. None of it has run on the robot.

## 2026-11-14 — Flywheel observer, feed gate, aim point, SHT v2 (old SHT run 2028-05-15: logs + video)

- **Video** (`tuning-data/video-reviews/sht-20280515`, 49 of 52 logged balls marked):
  - Misses: about 17 of ~95 balls in view. Long (clipping the top of the CELL and bouncing out): second balls at +21..+42
    (the overshoot) and some on-target balls. Short (dropping off the bottom lip): later balls in a burst; the clearest is
    −101 → short.
  - Bursts are 2-4 balls ~0.26-0.34 s apart; the log's dip detector only logged 52 balls (it misses later balls).
  - The camera sat on the far side looking at the audience; the HIVE tips between two positions during the session.
- **Table** (`shot_video.py fit --sigma 15 --apply`, windows centered on the new aim point): the speed that scores is −23 ticks/s
  from the table at 47.5 in (80%: −29..−17), slope +0.91/in steeper. Every variant (spread 6-20, first balls only,
  high-confidence marks only) said −18..−32. `FLYWHEEL_VELOCITIES` [1450, 1450, 1460, 1485, 1520] → [1425, 1425, 1440, 1467, 1507]
  (the 25 cap binds at 36/42 in).
- **Aim point** moved from the middle of the 14 in to the top middle of the rectangle (7.61 in up the face): goals y 87.77 →
  87.47 / 56.23 → 56.53, `SHOT_RISE_INCHES` 48.05 → 48.58 (same 11.5 in exit). Head-on that leaves 4.9% slow / 3.6% fast.
- **The wheel can't be braked:** with the power at 0.2-0.4 (2-4 V under what holds it) it only slowed ~100 ticks/s², where
  linear braking would be ~500. A model with coast-limited slowing fits the log far better (one-step error 11.7 vs 17.9 ticks/s).
  So overshoot is what has to go: the encoder's filter lags and also runs 20-30 past every raw sample at the end of a
  recovery, and P drives on it.
- **`FlywheelObserver`:** volts sent through the model, hub reading compared at its lag (35 ms), a ball = a reading 45+ under
  the model while one can hit (all of it to speed, none to load). It learns the drop a ball takes from what the model couldn't
  explain in the 0.12 s after (the most-fallen estimate undercounted: 51 vs 95), dates contacts 20 ms before the reading
  (it's a 50 ms average), and reseeds if it disagrees by 150+ for 0.25 s.
  - Contact timing (`firstContactSeconds`, `ballIntervalSeconds`) learns from the observer only when it's on: the filtered-drop
    detector also fires on recovery wobble, learned a too-short gap, and had the gate holding constantly (271 holds in the sim).
- **`FeedGate`:** judges the first ball it can still stop, `FEED_GATE_EARLY` (50 ms) sooner than due, with every committed
  ball's learned drop taken off first. It predicts with 0.85 of the model's speed-up (the supply sags more at full power than
  the reading shows). Window: `CellGeometry` × target, 25..80 ticks/s, 8 margin to stay open, 15 to open.
- **Sim harness** (`Sim/src/test/.../FlywheelBursts`): the real `Flywheel` and `FeedGate` on the logged wheel.
  - The wheel: accel 165 per volt, coast 0.7 V, kv/ks as in code; the hub's 50 ms count read 0-12 ms late; command mid-loop;
    lognormal loops (median 34 ms).
  - The match: battery 13.3 → 11 V with drive sags, motor warming (load −0.2 → −0.7 V), 95 ± 15 ticks/s balls 0.30 s apart.
  - The old controller there: second/third balls +26 (log: +21), 7% misses, so it reproduces the problem.
  - Results (`FlywheelBurstTest.report`):

    | Wheel | Old controller | Observer | Observer + gate |
    |---|---|---|---|
    | As logged | 11 misses / 150 | 0 | 0 (0 holds) |
    | Every mismatch the logs allow | 1-25 | 0 | 0 |
    | 10 V + sags + heavy balls | 4 | 7 | 1 (0.37 s/ball) |
    | 10 V, balls 0.2 s apart | 12 | 12 | 6 (balls past the blocker before the first dip shows: nothing can stop those) |
- **SHT v2:**
  - Paired ABBA trials (`OnlineTuner.paired`): falling-cost drift kept ≤ 2 trials paired vs many unpaired
    (`pairedTrialsDoNotKeepDrift`).
  - Shots are scored per ball against its window.
  - `kp_close` moved to the shots tuner: ball dips (~100) stay under its 110 switch, so it is the recovery gain.
  - The boost and kick knobs are gone from the tuner (never kept). Format marker so the old session's gains aren't resumed.
  - Sim: 15 min from a bad start, ball error 20 → 7.
- **Not proven on the robot:** the observer's lag/accel/coast are from the logs and the existing constants, and the gate's
  window is drag-free. The next SHT run (with a video) checks all of it: compare `flywheel.observer` with `raw_velocity`,
  `blocker.feed_gate_predicted` with each ball's `flywheel.contact_error`, and the balls in the video against
  `window_below/above`.

## 2026-11-14 — Blaze redone the way its README says

- **Why:** Blaze's author (owenpmckenna) read our `BlazeSession` and said it made no sense:
  - its callbacks only timestamped the data into `BlazeRing`s;
  - the loop still did everything at ~30 ms;
  - it swapped SDK motors back at the end ("blaze outlives the opmode too");
  - it was 240 lines around a 5-method API.

  His instructions: use Blaze to get data fast and run the robot in a callback when new data comes. All of the old
  wrapper is gone (`BlazeRing`, `BlazePinpointLocalizer`, `BlazeHubHook`, `tick`/`feeds`/staleness, the mm-scale guess).
- **Units:** the Pinpoint data is already in inches and radians. Blaze's Rust driver converts it (`pinpoint_i2c.rs`
  `MM_TO_IN`), so `PINPOINT_RAW_MM` was a guess at a problem that wasn't there.
- **Now, for Red/Blue TeleOp only (opt-in `usesBlaze()`):**
  - `Pedro3SingleDataLocalizer.setup` calls `driveUpdate()` on each Pinpoint sample: sticks → `follower.manual`, then
    `follower.update()`.
  - `engageBulkReadAcceleration(ExHub)` calls `mechanismUpdate()` on each Expansion Hub read: flywheel, turret, intake speed
    loop.
  - The loop does buttons, aim, telemetry and recording.
  - One lock between them.
- **What the bytecode showed** (blazeftc_pedro3 0.1.66 `Pedro3SingleDataLocalizer`):
  - It sets its pose, runs the callback, then writes the follower's drive motors in one `setMotorPowers` batch.
  - Pedro's `Follower.update()` stops the drive when it isn't following, so TeleOp must drive through `follower.manual`.
    A direct motor write is overwritten by those zeros.
  - Pedro's Mecanum mixes exactly like `DriveController.wheels`: fl = f − s − t, fr = f + s + t, strafe = left,
    turn = CCW.
  - Its `setPose` throws, so `BlazeLocalizer` wraps it with an offset (GARDEN relocalize, auto handoff).
- **Not run on the robot. `ENABLED` stays false until `blaze_check.py` passes. What to watch:**
  - **Faster control rates:** the flywheel and turret were tuned at ~30 ms loops and now run every ~2-5 ms. Their filters
    and PIDs use dt, but check for buzz or overshoot.
  - **Cost of each mechanism callback:** it does SDK servo and motor writes (no motor acceleration). If they're slow it runs
    at under 200 Hz; `blaze_check` flags that.
  - **Brake mode:** `follower.manual` uses Pedro's `manualBrakeMode` for brake/float, where our drive set BRAKE.
  - **Shot detection:** `Flywheel` counts a contact from a per-loop speed drop (`FLYWHEEL_SHOT_DETECT_DROP` 25). At 2 ms
    per update the drop per update is smaller, so the pre-kick timing learns from fewer contacts.
- **Same day, rolled out everywhere but turned off** (the user wants it in, not used):
  - **Which OpModes have it:** every `TeleOpBaseOpMode` tuner, the autos (`AthletechRobot` + `Drive`/`Shooter`/`Intake`)
    and the four standalone tuners. Pedro's tuners, the testers and the utility OpModes don't.
  - **Off is unchanged:** with `ENABLED` false, each loop runs the same calls in the same order as before. The only
    differences are an uncontended lock and the autos' `follow` starting the path itself the way Ivy's
    `PedroCommands.follow` did.

## 2026-11-11 — Turret hold through battery sag

- Turret voltage compensation divided the command by the battery, but `lturret` / `rturret` are on hub servo ports (Control Hub
  and Expansion Hub port 0), whose supply is regulated: the match logs fit speed-per-power slightly better with no battery term
  (k = 0) than k = 1, though weakly. So it's off.
- Either way the real risk was a fixed friction guess: in the sim, with the push 15% weak (sticky turret, or battery-fed servos
  without compensation) the hold sat 3-4 deg off then lurched 13-33 deg. The pulses now learn a friction trim (+-0.03 V a step,
  +-0.6 V max) that the PID uses too; the same cases hold ~0.5 deg. The autotuner turns learning off so its trials compare.

## 2026-11-11 — Turret Autotuner run: friction is 1.18 V, not 2.3

- The autotuner's false "encoder unplugged" fault: it kicked 0.55 s after START, while the servos still ignore commands
  (~1.1 s). It now waits for `TURRET_SERVO_WAKE_SECONDS` and retries up to 0.3 s, alternating, before faulting.
- First completed run (20280512-230114): 150 deg/s per V, kinetic = breakaway = 1.18 V (ramps 0.95-1.24), score 11.2 -> 4.0.
  So the 2.02 / 2.33 V in use were about double: the shake was mostly overcompensated friction, and the "~2.3 V breakaway"
  below came from what that controller pushed, not the turret. Build pull wrote it into `TunedConstants`.
- Second run (20280513-222052, with the match course): 162 deg/s per V, friction 0.98 V (ramps 0.91-1.07, so friction drifts ~0.2 V day to day. The in-match friction learning handles +-15% fine, but in the sim these gains on the 1.18 V turret stall 2.5 deg short of a 30 deg step for over 4 s, so rerun the autotuner if the turret feels sticky), steps 5.70 -> 5.62, match course 16.6 -> 13.2. Kept kp far 7.92 / close 9.64, ki close 12, kd far 0.19.
- Everything that was a fixed volt number tied to the old breakaway is now relative to `TURRET_BREAKAWAY_FRICTION`: the pulse
  (+0.12 V), the dead-encoder cutoff (+0.5 V; at 2.6 V a dead encoder at 30 deg ran 476 deg) and the uncounted cap (+1.0 V).
- Sim (`TurretPlants` = the newest autotune, now the second run): plain PID and pulse hold both hold calm (~0.6 deg); with friction 20% under tuned the
  PID shakes ~2.7/s (small) and pulses ~0.4/s, with it 20-30% over pulses rest further off (2.6-3.2 vs 1.7-2.6 deg). Pulse
  stays on for the shake; `TURRET_PULSE_ENABLED` false favours aim.

## 2026-11-11 — Blaze off, turret pulse hold

Match runs 2028-05-12 (robot clock), judged with `tools/blaze_check.py`:

- **Blaze feeds die.** Hub bulk and Pinpoint updates ran ~500 Hz for 0.8 s after START, then stopped with no fault. Every
  loop then fell back to SDK reads, yet loops were slower (median 38 vs 28 ms) and one run froze 150-650 ms about once a
  second (14% of the run). That was the "0.5 s lag". Command-to-motion lag itself was unchanged (turret ~110-130 ms, drive
  ~170 ms). `ENABLED` is false.
- **Motor acceleration broke the intake.** All three runs with it had the intake under half speed 100% of the trigger time
  (normal ~10-15%). Its `setPower` skips RUN_USING_ENCODER and calls `getCurrentPosition` every write.
- **Turret shake is stick-slip plus delay.** Breakaway ~2.3 V (1.16 V before the friction doubled), moving friction fits
  0.95-1.7 V, ~110 ms command to motion. Pushing until motion shows means ~1.3 V too much for 110+ ms: 9.7 deg swings
  ~10/s before, 11-12 deg at 3-5/s with the release band. No friction/gain set fixes that (sim search with the plant fit to
  these logs, which reproduces both). Real 50-100 ms pushes moved it ~0.7 deg, so holding near a still aim is now timed
  pushes with a learned length (`TURRET_PULSE_*`). Sim: 5x fewer swings, half the error; its turret moves more per short
  push than the real one, so expect smaller swings on the robot. Voltage stepping up for sticky turrets made swings bigger,
  so it isn't there; a stickier turret rests up to ~3 deg off.
- **Test turret is the measured robot.** `TurretPlants` uses fitted numbers (97 deg/s per V, 0.95 / 2.3 V), not
  `TurretConstants`, so lowering a constant can't also make the "robot" easier.
- **Dead encoder.** Pulses never hold 2.6 V, so 8 pushes in a row without a count also trips the cutoff.

## 2026-11-10 — One turret controller

- The model-based turret controller (plan/reference, resync, kicks, stuck push, landing, vibration rejection, lanyard map) and
  its STATIONARY/DRIVING autotuner are gone, with `LanyardMap`, the lanyard sweep and SHT's turret hypertuner. The position-PID
  controller and its autotuner took over the plain names (`TurretController`, `TurretAutotuneEngine`, `TurretAutotuner`,
  `TURRET_*`). Everything below about the old controller is history.
- `TunedConstants.TURRET_*` now comes only from the new autotuner's `result.csv`; `TuningAnalyzer` skips older-format runs in
  `tuning-data/turret-autotune`. The old turret model (lag, dead time, torque limits) is kept for the sims in
  `TurretPlants` (tests) and the profile's `turret.*`.
- The controller caps its speed toward an end so it can coast to a stop before it: without that, the match aim at 1.5 rad/s
  carried the sim turret to 209 deg, past the 205 deg hard limit.
- Friction doubled after the autotune (1.01 / 1.16 -> 2.02 / 2.33 V); the next Turret Autotuner run measures it again.

## 2026-11-07 — Turret from a real match (MatchLog 20280508-121951-BlueTeleOp) + recording everything

- **The match (421 s, 13 shots):** shots 1-3 had auto aim off (gamepad 2 right bumper at 2 s, back on at 101 s). Of the rest, 7
  of 10 left with the turret 1-4.6 deg off, several while it was still slewing. Error by how fast the robot turned: 1.6 deg
  median still, 8 at 10-60 deg/s, 15 at 60-150, 22 above. After the aim stopped: 3.8 deg off at 0.5 s, 1.7 at 1 s.
- **Swing flip-flops:** turning one way and back (+-310 deg/s, 297 s and 322 s) took the aim past an end, the route swung a full
  turn, then swung back 0.3 s later; the turret ended up stuck between the two (or 228 deg off chasing the first). Now a swing
  needs the aim past the end for 0.25 s (or 45 deg past), and none within 1 s of the last unless it's 45 past
  (`TurretRoute.SWING_*`).
- **Hunting after an overshoot (400 s):** target still, turret +-10-15 deg at 150-250 deg/s. Resync put the plan onto the turret
  with the turret's own speed, so the plan coasted past again. Now the plan takes at most the speed that still stops at the target,
  and none away from it. Sim: neutral on moves, worst error while turning 27 -> 21 deg on the slippery servo.
- **Cell switches:** crossing y = 72 jumps the aim 40-55 deg (close to the HIVE). A 3 in band now stops it flipping when driving
  along the line (`CELL_SWITCH_BAND_INCHES`).
- **Not fixed yet:** the lag while the robot turns is the plan (8.9 deg median behind the target, the turret 2.2 behind the plan),
  turret speed ~55% of the aim rate. Next run's recording has the plan's internals to go after it.
- **Recording:** MatchLog is replaced by `Utility/Recording` (every OpMode, ~170 channels, events, constants, hardware), read with
  `tools/robot_log.py`.

## 2026-11-07 — Turret: first shot missed; ~20 deg short of 180; match log

- **Match TeleOps didn't log the turret** (HardwareMonitor only has timing). `MatchLog` now records it every loop.
- **What the old TeleOp data shows** (TunerTeleOp BLUE 20280507-230429, 13 shots, robot still, target settled 0.6-1.8 s): 6
  shots fired with the turret 4-11 deg off. After every big move it landed 4-6 deg short or past, then crept in at 2-5 deg/s
  pushing 0.6-0.9 V: P is ~0.02 V/deg (bandwidth 3.2), the hold push sits at the friction guess (scaled down by overshoots).
- **Sim of that** (robot's servo, 36 ms loops, moves of 10-90 deg, real friction 0.65 / 1.0 / 1.3 V vs the 1.01 guess), error
  0.75 s after a move: 1.5 / 2.4 / 11 deg, overshoot up to 4.5. Tried, all rejected because they made mid-travel worse:
  - a stuck push everywhere (overshoot up to 26-39 deg);
  - a speed loop for the last degrees (rings: 15-37 deg overshoot, the learned volts escalate move to move);
  - measuring friction while moving (estimates within ~0.15 V, still 2-6 deg worse: this controller is that sensitive);
  - a terminal integral (overshoot 5-10 deg);
  - bandwidth 5 / 6.5 (better with the right friction, worse overshoot with low friction).
  The limit: it breaks free at ~1.16 V but slides on ~0.65 V, and ~70 ms passes before it can react, so extra push turns into
  60-80 deg/s and 4-6 deg past. Next: a real match log (MatchLog) before changing the mid-travel controller again.
- **~20 deg short of 180:** past ~150 deg the lanyards pull back; off the integral zone the most it pushed was friction + a
  kick, and resync moved the plan onto the stalled turret so its error read 0 (robot: 7 short at -155 pushing 1.2 V, DRIVING
  20280507-210857; sim, lanyard pulling up to 1.2 V: 15.5 short at 185, 17 at 198). **Fix:** `TurretController` stuck push,
  only with the target within 60 deg of an end: no real progress for 0.2 s -> 2 V/s more toward the real target, up to 1.5 V,
  output kept under 2.9 V (the frozen-encoder cutoff latches at 3 V stalled), dropped on crossing, faded once moving.
  Sim: end holds 16-18 deg -> ends within 1 deg; mid-travel moves identical to before.

## 2026-11-07 — Auto shot, turret hunting and swings (robot logs 2028-05-08)

- **Auto shot:** the blocker opened twice for ~0.35 s (the ShotGate closed it on every flywheel dip), then the shot timed
  out. Now `shoot` waits only for flywheel speed, then feeds once for the feed time. `AutoShotWindow` is gone.
- **Turret dead after the routine:** `stopAll()` at the end of the steps left it wherever it was (5 s into a 28 s auto).
  Now the turret goes home and holds there; the OpMode's `end()` still stops everything.
- **Autos off Blaze:** every auto run logged `retransmitting` on both hubs; the TeleOps in between didn't. Autos are
  plain `NextOpMode` now.
- **Turret tune:** `TunedConstants` had the Blaze-contaminated STATIONARY run (16% overshoot). `TuningAnalyzer` now skips a
  run whose folder has an `IGNORED` file; 20280508-052931 has one (tuning-data is git-ignored, so only on this computer), so
  the build went back to 20280507-210857-driving.
- **Hunting at rest:** DRIVING run 20280508-054432, robot still, target steady to 0.1 deg: the turret rocked +-3-5 deg with
  volts flipping +-1.3 V (the friction push). Hold tolerance 0.15 -> 0.5 deg, friction ramp 0.5 -> 1 deg. Sim with the
  robot's slide (0.65-0.9 V) and 36 ms loops: under 0.9 deg with no volts flipping for both tunes.
- **Swing off the hive while driving:** SOTM aimed at goal - v T (T ~0.8 s on the 72 deg arc), ~30 in off at 40 in/s.
  `SOTM_ENABLED` is off: the turret points at the hive itself. ShotSolverTest turns it on for itself.

## 2026-11-07 — Autos rewritten command based (Ivy on NextFTC)

- **Why:** the user wanted command-based autos. The split version rebuilt drive, shoot, fault and telemetry plumbing inside
  every auto.
- **Mechanisms own their commands:**
  - `Drive.follow(path)` = Ivy's `PedroCommands.follow`, with `setDone` adding the end tolerance and a timeout that sets
    `drive.fault`. Plus `hold`, and the static `pose`/`line`/`curve`/`slow` path helpers.
  - `Intake.run/stop`, `FIArm.deploy/retract`, `Shooter.spinUp/spinDown`, `Blocker.block/clear`.
- **`AthletechRobot` has the commands that use several mechanisms:**
  - `shoot(pose)`: hold, ready, feed window; it includes `shotWillScore`.
  - `collect()`, `stow()`.
  - `autonomous(steps...)`: a `race` of the sequence against a watchdog (time limit, loop timing, non-finite pose/velocity,
    path timeout), then `stopAll`.
  - Settings come in through `configureAuto`, `configureShots` and `drive.configure`.
- **Each auto** is only: poses from its own constants (static import), `requireCell` checks, its paths, and one
  `robot.autonomous(...)` block. "Nothing shared" now means between autos; commands belong to the robot.
- **Behaviour** is the same as before. Builds; not run on the robot.

## 2026-11-07 — Shoot on the move with the flywheel in it (ShotSolver) + per-ball miss gate

- **The physics:** the robot's velocity only adds to the ball's horizontal velocity. How high it climbs, and so its flight
  time T, comes from the flywheel alone (fixed launch angle, no vertical robot motion). With speeds tuned standing still, a
  ball at the flywheel speed for still distance D flies T(D) and covers D relative to the turret, plus v·T.
- **So a moving shot needs** (`Systems/Flywheel/ShotSolver`):
  - **Flywheel:** the speed of the still distance **D\* = |g − v·T(D\*)|**. The old code effectively used |g| (all flight
    times were 0). At 75 in and 40 in/s: 1265 ticks/s driving at the goal, 1469 still, 1550 across, 1859 away. 1859 is past
    the fit, so that shot is gated.
  - **Turret:** aimed along g − v·T.
- **Flywheel lag**, handled two ways:
  1. **Set the target early:** the target is for where the turret will be in `FLYWHEEL_SOTM_LEAD_SECONDS` (0.15 s,
     estimated).
  2. **Aim and gate on the actual speed:** once the flywheel is within `SOTM_ACTUAL_SPEED_BAND` (150 ticks/s) of target, T
     and the aim come from the speed it's really at. `missInches` = reach(actual) − |g − v·T(actual)| is how far long/short a
     ball fired now lands along the aim.
- **The gate:** `Shooter.shotWillScore()` keeps the blocker shut unless |miss| ≤ `SHOT_MISS_TOLERANCE_INCHES` (4 in ≈ 29
  ticks/s). It's in the TeleOp `Blocker` and in the four shooting autos.
  - **What it catches:** a flywheel still catching up after a direction change, and each ball's dip in a burst (the next
    ball waits).
  - **What it blocks on purpose:** shots past the fit's range (NaN miss).
  - **Stale values:** the value is time-stamped, so an OpMode without a running `Shooter` (a tuner) is never gated by an
    old one.
- **Flight time T(D):**
  - `SHOT_TIMES_OF_FLIGHT` when it's filled (measured).
  - Otherwise a projectile at `SHOT_LAUNCH_ANGLE_DEGREES` = 72 climbing `SHOT_RISE_INCHES` = 48.05 (CELL opening center
    1.5126 m − exit 0.292 m, robot profile).
  - **Where 72° comes from:** it's fitted, not measured. Assuming exit speed ∝ flywheel speed, it fits the 8 tuned points
    at 13.6 ticks/s RMS. But 68–76° fit almost as well, so T is ±15% uncertain.
  - **Tuning it:** `SOTM_TIME_SCALE` on the field. Moving shots landing toward where the robot was heading = raise it.
- **Solving for D\*:** bracketed then bisected (`SOTM_ITERATIONS` removed). Plain fixed-point iteration oscillated when
  driving fast at a close goal (56 in, 60 in/s); the Sim test caught it.
- **Code changes:**
  - `FlywheelVelocityModel.distanceFor` inverts the speed fit.
  - Old `getVirtualGoalCoordinate`/`getTimeOfFlight`/`lookUp` are gone from `Shooter`.
  - New Shooter fields: `shotDistance`, `shotTime`, `shotMissInches` (the Temporal Log picks them up).
- **Tested:** `ShotSolverTest` against simulated ball flight (launcher matching the tuned table when still, robot velocity
  added, no drag):
  - every direction up to 60 in/s at 56–96 in lands < 0.05 in from the goal;
  - the flywheel goes down toward the goal and up away/across;
  - `missInches` matches the real long/short landing within 0.05 in for flywheels 60 ticks/s off, with no sideways miss.

  The full Sim suite passes. This proves the math against its own model, not the robot: no drag, and the angle is a fit.
  Not run on the robot.
- **Switches:** `SOTM_ENABLED` (off = still-robot behaviour, flywheel from |g|) and `SHOT_MISS_GATE`.

## 2026-11-07 — 2 Tip + Park autos removed

- The user asked to remove them. `RedTwoTipPark`, `BlueTwoTipPark`, their constants and `docs/autos/*2tip*.pp` are deleted;
  four autos are left (Red/Blue Park, Preload + Park).
- `AthletechRobot.collect()`/`stow()`, `Drive.curve`/`slow` and `FIArm.deploy`/`retract` stay: robot commands, unused by autos for now.

## 2026-11-07 — Autos split: each auto self-contained

- **Why:** the user asked for each autonomous to be its own auto, with nothing shared between them.
- **What changed:**
  - `BiobuzzAuto` (the shared base class), `AutoPathConstants`, `RedAutoConstants` and `BlueAutoConstants` are deleted.
  - Each of the six (`Red`/`Blue` × `Park`/`PreloadPark`/`TwoTipPark`; the 2 Tip pair was removed later) is one standalone `BlazeOpMode` holding only what it
    uses: its own routine, drive/shoot/collect commands, fault checks and telemetry.
  - Each reads only its own `Constants/Autos/<Auto>Constants` (poses plus its own copy of the timing/tolerance values,
    starting from the old shared defaults).
- **Shared on purpose:** only the robot (`AthletechRobot`, `Autonomous/AutoSubsystems`), because NextFTC wants exactly one
  `NextRobot`.
- **Consequence:** a fix to the shoot or drive logic now has to be made in each auto that has it. That's the trade the user
  chose.
- **Behaviour:** unchanged from the base-class version. Builds; not run on the robot.

## 2026-11-07 — Flywheel speed from distance again, as a fitted model (not a lookup)

- **What changed:** `Shooter` sets the flywheel target from the distance to the (virtual, SOTM) goal again. It uses
  `Systems/Flywheel/FlywheelVelocityModel`, a least-squares polynomial through `FLYWHEEL_DISTANCES`/`FLYWHEEL_VELOCITIES`,
  in place of `5317f7f`'s one speed everywhere and the older piecewise-linear table lookup.
  - **Smoothing:** it's smooth between points and evens out noisy ones.
  - **Refitting:** it refits by itself when the points or degree change on the Dashboard, and allocates nothing otherwise.
  - **Range:** it follows the fit `FLYWHEEL_FIT_EXTRAPOLATE_INCHES` (12) past the tuned distances, then holds.
  - **Fallback:** with no goal, no fit, or `FLYWHEEL_DISTANCE_FIT` off, it uses `FLYWHEEL_DEFAULT_SHOOT_VELOCITY`.
- **Degree 1 by default.** On the 2026-11 table, a line misses by 12.6 ticks/s RMS. With each point left out in turn, it
  predicts that point at 16 RMS, against 18 for a quadratic and 30 for a cubic (the cubic overfits and runs away past the
  ends). A line through those points is speed = 7.256 d + 925.2.
- **Time of flight:** SOTM time of flight still uses the table (`lookUp`); all its values are 0 for now.
- **Hypertuner:** `FlywheelHyperTuner` now restarts its steady window only when the target moves by more than 10 ticks/s.
  The target follows the distance now, so every tiny change would otherwise restart it.
- **FlywheelInterpolationTuner:** its dataset view (Y) shows the fit through the collected points next to the one in use. It runs the match's own blocker (shot gate), intake and FIArm with the match controls, the turret aims itself, and each point's distance is `Shooter.shotDistance`, turret to the CELL, the exact number the match looks up.
- **Tested:** `FlywheelVelocityModelTest` (matches numpy, clamping, refits only on change, degrades safely) and the whole Sim
  suite pass. Not run on the robot.

## 2026-11-07 — Blaze everywhere (but testers) + Temporal Log Red

The user asked for Blaze on every robot OpMode except testers, with NextFTC's Blaze support, plus a TeleOp that logs
everything against time. This supersedes "opt-in only" in the entry below.

- **`Utility/Blaze/BlazeSession`:** one lifecycle, used by `TeleOpBaseOpMode` (all TeleOps and most tuners) and by
  FlywheelTuner, FlywheelVoltageFilterTuner, GeneralVeloMotorTuner and TurretManualTuner.
  1. `begin` runs `initializeBlazeFTC` and `engageMotorAccel`. It must come before any `hardwareMap.get`.
  2. `engage` turns on background bulk reads on each hub that's there (RS485 Expansion Hub: 1 packet) and the Pinpoint feed.
  3. `tick` calls `BlazeFTC.run(0)` on the first loop. From then on it clears only the hubs Blaze doesn't feed: Blaze
     replaces `LynxModule.lastBulkData` from its own thread, so clearing a fed hub would just force a blocking SDK read.
  4. `end` closes Blaze.
  - Every Blaze failure is caught and shown on the `Blaze` telemetry line, and the OpMode carries on without that part.
- **Clean-up after each OpMode:** `MonitorOpModeHook.onOpModePostStop` calls `end()` after every OpMode, even one that
  crashed. That matters for three reasons:
  - **Robot restart:** Blaze needs closing, or the author says the robot restarts.
  - **Motors:** `engageMotorAccel` swaps the motors in the robot's hardwareMap, which outlives the OpMode. `end()` puts the
    SDK motors back, so a stock tester afterwards doesn't send power into a closed Blaze.
  - **Bulk mode:** Blaze forced every hub to MANUAL. `end()` sets OFF again.
- **Autos:**
  - `BiobuzzAuto` and `AutoPath` extend NextFTC's `BlazeOpMode`, so NextFTC adds its BlazeHook (init, `run(0)` at start,
    close in a `finally`).
  - `BlazeHubHook` wraps NextFTC's `BlazeBulkReadHook` per hub, because Blaze throws on a missing hub.
  - The constructor calls `BlazeSession.beginNext` first, since NextFTC's hook only runs after the constructor has built
    the hardware.
  - `AthletechRobot` attaches the Pinpoint feed and skips clearing fed hubs.
  - `BlazeConstants.ENABLED` can't turn Blaze off for the autos (the class hierarchy decides). With it off, NextFTC still
    starts Blaze, but only as an SDK passthrough.
- **`BlazePinpointLocalizer` instead of Blaze's `Pedro3SingleDataLocalizer`:**
  - Blaze's version throws on `setPose` (our TeleOp relocalizes).
  - Blaze's version writes the drive from Blaze's thread.
  - Blaze's version feeds raw Pinpoint registers, which are mm, to Pedro as if they were inches.
  - Ours:
    - takes Blaze's sample under a seqlock;
    - runs `update()` on the loop thread;
    - picks mm or inches by checking the first sample against an SDK read at INIT, which needs the robot away from (0, 0);
      otherwise it uses `PINPOINT_RAW_MM`;
    - falls back to Pedro's SDK `PinpointLocalizer` when the sample is older than `PINPOINT_STALE_SECONDS` (always during
      INIT);
    - does `setPose` as a software offset, so nothing writes the Pinpoint while Blaze polls it.
  - The `blazeftc_pedro3` dependency was dropped.
- **Not on Blaze:**
  - `Testing/` OpModes;
  - the utility OpModes (HardwareMonitor Viewer and Clear, Limelight Lab);
  - Pedro's tuning procedures (`Tuners/pedro`).

  Once any Blaze OpMode has run, though, the hub streams stay proxied through Blaze until the app restarts. That's Blaze's
  design.
- **Unproven, check on the robot:**
  1. After a Blaze OpMode stops, does a stock tester (SpinMotor) still move a motor? This tests `end()`'s motor restore, and
     whether Blaze's proxy still passes SDK packets once closed.
  2. Do two Blaze OpModes in a row both start? A second `initializeBlazeFTC` only clears telemetry, and Blaze's
     `opened` flags never reset.
  3. Blaze's ExHub `find {}!!` with the real hub layout.
  4. Is the Pinpoint unit guess right? Compare the `blaze.pinpoint.*_raw` and pose values in a temporal log.
  5. Motor `setPower` during INIT, before `run(0)`, goes to Blaze's native code. Whatever it does with it is unknown.
- **Temporal log:**
  - **What's in it:**
    - `TeleOp/TemporalLogRedTeleOp` extends `RedTeleOp`, so its behaviour is identical, and wraps init, loop and stop with
      `Utility/TemporalLog`.
    - **Hardware:** every `Monitored*` read and write calls `tracker.v(value)` before `tracker.read/write`. `DeviceTracker`
      logs value, duration, and whether it was a cached read or a redundant write. Cache hits log the last real value.
    - **HardwareMonitor's own samples:** its hub reads (current, voltages, temperature) and its motor current/velocity
      samples are logged too.
  - **Variables:** `VariableWatcher` walks the TeleOp's fields once by reflection, through our classes, Pedro and NextFTC,
    and not the SDK, Java or the monitoring/logging internals.
    - **What it walks:** it follows each field chain again every sample, so a new object in a field (a Pose made each loop)
      is followed. A field that was null grows its subtree the first time it holds something.
    - **What it logs:** primitives, enums (with labels), boxed numbers and primitive arrays of up to 64 entries, plus the
      static fields of the Constants classes. Each one is logged when it changes, at the end of each loop.
  - **Decisions:** every boolean or enum change, plus phases. That covers:
    - shooter on/off, auto-aim;
    - intake IDLE/INTAKE/REVERSE, blocker, FIArm;
    - the turret route's flags;
    - ShotGate.
  - **Numbers:** drive powers, flywheel target/speed, turret target/error/position, etc. come in as variables and as the
    motor/servo writes.
  - **Format:** 24-byte records (int64 ns, int32 key, int32 aux, float64 value) in `events.bin`, keys in `keys.tsv`.
  - **Threading and memory:** the loop thread fills reused 64 KB buffers (48 of them), and one MIN_PRIORITY daemon thread
    writes them. If the pool runs dry, records are dropped and the count is logged as `temporal.dropped_records`. The
    watcher logs its own cost per loop as `temporal.watch_us`: that's the observer effect, so check it before trusting loop
    times.
  - **Blaze's thread:** its reads reach the log through per-source `BlazeRing`s (single producer, fixed arrays), drained at
    the top of each loop with their own timestamps.
  - **Tested:** a desktop smoke test of TemporalLog + VariableWatcher (late objects, boxed fields, static changes, enums,
    hidden field names, Pedro Pose) reads back correctly with `tools/temporal_log.py`. Not run on the robot. Expect a few
    hundred KB/s; check free space.
- **Build:**
  - `:TeamCode:assembleDebug` passes. `AutoPath` (the old movement-only route) and `docs/AUTO_PATH.md` were then deleted
    at the user's request, after they had already deleted its `AutoPathRoutes`.
  - Nothing has been run on the robot.

## 2026-11-07 — BlazeFTC packaged, opt-in only

- **What it is:** BlazeFTC (github.com/owenpmckenna/blaze_ftc, `dev.anygeneric`) is a Rust rewrite of the hub link (Lynx
  protocol) that runs inside the SDK through JNI.
  - The SDK normally waits about 2 ms for each reply before sending the next request. Blaze keeps several reads and writes
    in flight instead.
  - It claims bulk reads at 500–1000 Hz, Pinpoint at about 200 Hz and Pedro at 200+ Hz, against about 50 Hz on the stock
    SDK. Those are the author's numbers, from "lab conditions".
  - Our loop is 29 ms median and 49 ms p99 (`tuning-data/REPORT.md`), so there's room.
- **Added:**
  - `maven.anygeneric.dev`, `blazeftc:0.1.66` and `blazeftc_pedro3:0.1.66` in `build.dependencies.gradle`.
  - It pulls only `kotlin-stdlib` 2.0.0 (resolves to our 2.4.10) and appcompat 1.2.0. No SDK and no Pedro come with it.
  - It's built for minSdk 24 and Java 8 bytecode.
  - The AAR ships `libblaze_ftc_neutrino.so` for armeabi-v7a and arm64-v8a, our two `abiFilters`.
  - Checked: `:TeamCode:assembleDebug` passes, the APK has both `.so` files, and `BlazeDummyPlug`, `BlazeFTC` and
    `Pedro3SingleDataLocalizer` are in the dex. This supersedes the 2026-11-03 "Don't extend `BlazeOpMode`" note: that
    `NoClassDefFoundError` was only because Blaze wasn't packaged.
- **API pairing:** NextFTC v2 0.3.0 calls Blaze through `BlazeHook` and `BlazeBulkReadHook`:
  - `BlazeDummyPlug.initializeBlazeFTC(HardwareMap)`
  - `engageBulkReadAcceleration(hw, Hub, packets, () -> Unit)`
  - `closeBlazeFTC()`
  - `BlazeFTC.run(int)`, `BlazeFTC.load()`

  All of these exist in 0.1.66. NextFTC only compiles against Blaze and doesn't declare it, so a mismatch shows up only
  as `NoSuchMethodError` on the robot. Bump the two together and recheck with `javap`.
- **What NextFTC wires up:**
  - Extending `BlazeOpMode` instead of `NextOpMode` turns on `RobotController.blazeEnabled`, which routes `NextMotor`
    writes through Blaze.
  - `BlazeBulkReadHook(hub, fastMode)` runs bulk reads for one hub (`fastMode` = 2 packets in flight) and calls
    `onControlHubBulkData()` / `onExpansionHubBulkData()`. Don't use it alongside `BulkReadHook`.
  - `onLocalizationData()` exists but nothing calls it. Pinpoint/Pedro speed-up means calling
    `Pedro3SingleDataLocalizer.setup(follower, runnable)` yourself.
- **Why it's opt-in and match code stays on `NextOpMode`:**
  - **Maturity:** beta, one maintainer, started Dec 2025, and the repo has **no license**. The OTOS, other I2C and the
    Servo Hub aren't parallel or are unstable.
  - **Threads:**
    - Blaze runs several native threads and calls Java back from them. The author calls thread safety "up in the air".
    - `Pedro3SingleDataLocalizer` runs `follower.update()` on Blaze's thread. Our `Drive` mechanism runs the follower on
      the NextFTC loop, and `Shooter` reads its pose and velocity there every loop, so turning it on means rethinking who
      owns the follower.
    - This also breaks the Control Hub rule: one low-priority I/O thread, no hardware off the loop thread.
  - **Failure:** if `closeBlazeFTC()` isn't called (a crash outside NextFTC's `finally`), the author says the robot may
    need a restart. It honors the SDK's stop flag only every 60 ms.
  - **Our wrappers:** `engageMotorAccel` swaps the motors in the hardwareMap, so `Monitored*` wrappers and HardwareMonitor
    I/O timings no longer see the real I/O.
  - **Sim:** it can't run Blaze callbacks, so code-in-the-loop tests won't cover a Blaze OpMode.
  - **Our turret is on servos**, which Blaze doesn't speed up.
  - **Legality:** the author says "Competition Legal". It intercepts the hub link at runtime, so confirm on the official
    FTC Q&A before an event.
- **How to try it:**
  1. Measure first. HardwareMonitor (`:8080/hwmonitor`) shows per-device I/O time per loop. Blaze only pays if the loop
     is mostly bulk reads, the Pinpoint read or the RS485 Expansion Hub.
  2. Then write one `BlazeOpMode` in `Testing/` with `BlazeBulkReadHook(CONTROL_HUB, false)`. Compare loop time and how
     Pedro holds a path against the same OpMode on `NextOpMode`.
  3. Watch for Sloth hot reload clashing with the JNI library (a library loads into one classloader only), and for the
     robot needing a restart after a stop.
- **Not run on the robot yet.**

## 2026-11-07 — Auto: user's mirrored export, movement only; strafe flip removed

- The "X flipped" run was `16d5d0d`, whose route an earlier agent had shifted west (path 1 to (20, 17): left 11.4, up 8.8).
  The auto-only strafe flip that `33368b6` added was a misdiagnosis: TeleOp strafes correctly with the same wheel commands,
  and with the drawn points the flip makes Pedro run away sideways (Pedro sim). Removed `AutoMecanum` and `REVERSE_STRAFE`.
  `DriveMechanism`/`AthletechRobot` are back to main's `7c2fc70` (plain `createFollower`).
- `AutoPathRoutes` = the user's visualizer export exactly, through `PoseFactory.degrees().mirrorX(70.75)`
  (x → 141.5 − x, heading → 180 − heading), so the robot drives the drawing's mirror image (path 1 goes left).
  `AutoPath` is movement only: shooter/intake never started. Details: docs/AUTO_PATH.md.
- Lesson: before blaming hardware, check which commit actually ran and whether someone changed the user's points.
- Builds; Pedro sim finishes all 7 paths in about 10 s. Not run on the robot. `tools/AutoPathGeometryCheck.java` still uses
  the old route field names.

## 2026-11-06 — Evidence review of autonomous on d8649e7

- Reviewed autonomous, mechanism/shooter integration, installed NextFTC/Pedro implementation and read-only profile provenance. Findings and source references: docs/AUTO_REVIEW.md.
- Confirmed missing exception cleanup and non-immediate Follower.stop motor writes; actual Pedro stop probe reproduced this. Seven AutoShotWindow tests pass.
- Exact shot ranges 49.660/39.015/36.948 in all clamp below table minimum to 1300 ticks/s. Shot sides south/north/north, no cell-tip sensing. Partner push-through remains absent.
- Geometry checker inferred rear from start Y, despite a CAD back-plate extent in robot_profile.db; CAD-to-Pedro origin match itself remains unverified. Prior validation is not a physical guarantee.
- Corrected stale autonomous docs and shutdown claims. No control-code changes, commit, push or deployment during review; manual strafe override remains enabled as requested, with physical cause unresolved.

## 2026-11-06 — Merge autonomous correction into current NextFTC main

- Preserved main's NextFTC OpMode/mechanisms and latest shooter tuning. Auto passes the snapshotted reversal flag through AthletechRobot.init into DriveMechanism; other callers default to normal strafe.
- Restored exact coordinates and retained AutoMecanum output correction. Supersedes prior notes describing the old LinearOpMode implementation.
- Android assembly passes. Sim suite: 70 pass, 1 skipped, 1 fails (`holdDoesNotHuntWhenFrictionIsGuessedHigh`, hold RMS 1.9925214752183356). Confirmed identical failure on pristine main 7c2fc70 in a separate worktree; no turret tuning modified by this merge.

## 2026-11-06 — Manual auto strafe reversal

- User authorized fallback reversal after code review found no established cause for physical horizontal inversion.
- Auto-only AutoMecanum reverses the body strafe term before normalization, including maxScaling wheel-mix calls. Forward/yaw and supplied coordinates unchanged.
- AutoPathConstants.REVERSE_STRAFE defaults true, captured at INIT and displayed in telemetry. False plus re-INIT restores normal Pedro mixing. Global drive/localizer configuration and TeleOp untouched.
- Build and mixed-command algebra checks pass; does not establish actual motor response or fix wrong odometry signs. Physical diagnosis remains required.

## 2026-11-06 — Restored exact user route on auton

- Supersedes the clearance/range revision below: restored all 12 supplied coordinates without mirroring or scaling. Original headings and shooting sequence retained.
- Physical horizontal reversal is unresolved; verify manually observed pose-axis signs and heading before changing hardware directions. See docs/AUTO_PATH.md.
- Prior geometry PASS does not apply: restored wall approach violates deployed-intake clearance and shots need range review. Partner push-through at point 6 remains pending.

## 2026-11-06 — AutoPath clearance/range coordinate revision

## 2026-11-06 — Turret hunting and buzz on holds (`TurretController`)

- **Seen on the robot** (every DRIVING run, flywheel on the whole time): at DONE it swung ±4° at ~2 Hz forever, and holds
  buzzed with the ±1 V friction push flipping almost every loop. That "hold shake" was the controller, not the flywheel:
  with the turret unpushed the encoder barely moves (median 0–6 ticks a loop), so the sim's default 0.3° flywheel shake is
  far too strong for this robot.
- **Hunting:** it slides on ~0.75 V at speed (run `20280507-195213-driving`, 50°/s on 1.04 V) but STATIONARY measured
  1.01 V near rest. Pushing full friction all the way in overshoots, then it pushes back the same way. Now, holding, if it
  comes in faster than 3× what the loop asks for (+3°/s) it lets go once it gets there within a lead, and brakes if it'll
  run well past. With the friction guess right it never triggers, so STATIONARY behaves as before.
- **Buzz:** the Pinpoint heading rate jitters 1.1°/s sd with the robot still, and the plan's target-acceleration lead
  blew that up to ~5°/s of planned speed against a 1°/s "moving" line. Now the target rate gets a soft deadband of
  4× its measured noise (second difference, at least 2°/s, fading out by twice that), and the plan has to pass 4°/s to
  count as moving. The noise is only measured while the rate stays under 10°/s: real turning jerks around (and the sim's
  spin target clamps at ±50°), which counted as noise, grew the deadband and made spins lag.
- **Sim, the robot's turret with plant friction 0.75 V vs a 1.01 V guess:** DONE-style hold 2.6 → 0.05° (31 ms),
  3.4 → 1.9° (60 ms TeleOp). Still robot with 1.1°/s rate noise: 0.7–5° and 0.7–1.5 V of chatter → 0.00° and
  ≤0.05 V. Exact friction: steps unchanged. Tests `holdDoesNotHuntWhenFrictionIsGuessedHigh`,
  `noisyRateDoesNotBuzzAStillTurret`.
- **Costs (sim, exact friction):**
  - Spin tracking at bandwidth 3.2: 3.44 vs 3.35° (31 ms), 3.97 vs 3.94° (50 ms).
  - STATIONARY (16 seeds) never picks below 1.5 rad/s, same as before. At what it picks, spins are about 0.3° worse
    (3.33 vs 3.04° at 24 ms).
  - Under the sim's 0.3° flywheel shake, holds are 1.0–1.4° vs 0.5–0.6°: velocity noise trips the let-go. The real
    encoder doesn't shake like that.
- **Robot run `20280507-210857-driving` with this code:**
  - The buzz was mostly gone: the push flipped 2–4 times a second instead of 17.
  - It still hunted ±4–5° at DONE. It slid on ~0.65 V and reached 60°/s within 100 ms, so letting go a lead early came
    too late.
  - So the hold push strength is now learned (`holdScale`): each overshoot under its own push takes 10% off (down to
    0.4), and it creeps back to 1 over 20 s. Kicks still use the full breakaway.
  - An earlier version also raised it on every kick. Stuck turrets kick a lot, which put it straight back to 1.
  - STATIONARY doesn't learn it (`minHoldScale = 1`), the same way it turns rejection off.
  - Sim with plant friction 0.65 / 0.75 V: holds 0.0–0.32° (were 2.2–2.8°).
- **Not verified on a robot.**

## 2026-11-06 — Vibration rejection floor comes from DRIVING (`TURRET_SHAKE_BANDWIDTH`)

- **Problem:** rejection could never soften. Its floor `TURRET_MIN_BANDWIDTH` was a hand-set 7 rad/s from the PIDF
  days, and the tuned bandwidth is 3.2.
- **Lowering the floor makes it worse** (sim, real turret model from run `20280507-081142-driving`, mean of 6 seeds):

  | Loop | Bandwidth 3.2, rejection off | 2.4 | 1.6 | Rejection on, floor 1.6 |
  |------|------------------------------|-----|-----|-------------------------|
  | 20 ms | 0.63° | 4.6° (worst seed 8.8°) | 4.8° | 2.0° |
  | 35 ms | 0.63° | 0.58° | 3.4° | 1.9° |
  | 50 ms | 0.45° | 0.45° | 0.54° | 0.59° |

  The table is hold error with 0.3° of flywheel shake. Spinning tracking also gets 1.3–2× worse when softer. A soft
  loop lets friction creep the turret off target.
  - It isn't the rejection's moving gains: rejection 8 → 6.8 behaves exactly like a fixed 6.8.
  - Softer is just a trade: at 35/50 ms it holds 10–38% better but tracks a moving target 6–19% worse, and at
    20 ms it holds worse too.
- **Now DRIVING finds the floor** instead of lowering the bandwidth (`Parameters.shakeBandwidth`, result
  `shake_bandwidth`, `TunedConstants.TURRET_SHAKE_BANDWIDTH` → `TurretConstants.TURRET_MIN_BANDWIDTH`):
  - 2 shaky judged windows start a trial at 0.85 × the floor so far. After 2 judged windows it is accepted only if
    all three hold:
    - shake is < 0.8 × before (or the flips stopped);
    - the hold's aim error is lower;
    - tracking lag (error per speed, so how fast the driver turned cancels out) is ≤ 1.05 × before.
  - Accepted → that's the floor, and the next trial starts from it. Rejected, or it can't settle when softer → it
    stops trying.
  - The bandwidth always goes back to what STATIONARY found. The floor is never below max(2, 0.5 × bandwidth).
  - Holds count from the first time the turret catches up (within 2°) after the target has been still 0.5 s. A
    loop that wanders off after that still counts, so it can't look calm by drifting out of the 2° band.
  - The analyzer takes the floor only from a DRIVING run (capped at its bandwidth). A STATIONARY run sets it equal
    to the bandwidth, so there's no softening until DRIVING has shown it helps.
- **Tested** (sim, DRIVING with 0.3/0.6° flywheel shake, 3 seeds each):
  - From 3.2, 5 and 8 at 20/35/50 ms (54 runs): all finish, and the floor stays at the bandwidth every time.
  - From 14 at 35 ms (too stiff): it steps down to 10.1–11.9. With that floor, rejection holds 0.55 vs 0.62° and
    1.00 vs 1.14°, and spinning is 2.00 vs 3.04° and 2.41 vs 3.63°, so it finds real wins.
  - From 11: 3 of 12 runs accept a roughly neutral step (tracking within 5–10%).
  - The sim's DRIVING now shakes the turret like the flywheel. Its hold shake (27–40°/s) matches the robot's
    15–38°/s.
- **For this turret:** `TURRET_SHAKE_BANDWIDTH` = 3.2 = the bandwidth, so rejection stays out of the way (same
  behavior as before, now on purpose). Test: `drivingFindsTheRejectionFloor`.
- **Not verified on a robot.**

## 2026-11-06 — DRIVING shake check fixed; relocalize telemetry

- **What the robot showed** (runs `20280507-080929/081142-driving`): every window came out "calm", even with hold
  readings of 40–170°/s.
  - The bar was 1.6 × the first window, and that window was already bad.
  - "Hold" was any moment the target speed was under 3°/s. With nonstop driving, those moments are mostly the
    turret catching up after a whip, not shake.
  - The real holds (target still ≥ 0.5 s, turret within 2°) had 15–38°/s RMS while driving, against
    1.3–1.6°/s with the robot still. That's about 0.3–0.6° of shake from driving and the flywheel.
  - The 25° tracking error was the driving, not the tuning. The robot hit 9 rad/s and was past the turret's
    ~1390°/s² plan acceleration 10% of the time. The turret followed its own plan within 2–4°. The robot's spin
    acceleration doesn't push the turret off its plan either: the correlation was 0.00.
- **Now** (`TurretAutotuneEngine.drivingTune`):
  - Shake and flips count only in real holds: the target still for ≥ 0.5 s, the turret within 2°, and not
    swinging. Flips are per second of holding.
  - A window is judged only with ≥ 0.5 s of holds. Otherwise it's "no hold, not judged", which neither counts
    toward nor resets the 3 calm windows. Telemetry asks the driver to stop turning for a second now and then.
  - "Shaky" means > 3 flips/s, or shake > max(6°/s, 1.6 × the calmest window so far). It is no longer measured
    against the first window.
  - 2 shaky windows in a row start a **trial** at 0.85 × bandwidth (never below 2 rad/s). After 2 judged windows:
    - It keeps the lower bandwidth if the shake dropped below 0.8 × before (or the flips stopped).
    - Otherwise it puts the old bandwidth back and stops trying: the shake isn't the loop's. After that, shaky
      windows count as settled, since nothing is left to change.
- **Sim:** the autotune's driving now stops for 2 s every 6 s (`TurretScenario.drivingTime`). At 20 ms the trial
  kept 3.99 (hold 11–12 → 5–6°/s). At 50 ms the trial didn't help, so it put 3.34 back and finished.
- **Relocalize didn't seem to do anything.** The code path is right:
  - `Shooter.relocalization` → `follower.setPose`. In Pedro 3 that's `localizer.setPose` → Pinpoint
    `setPosition`.
  - `follower.update()` reads the pose back from the Pinpoint, and `follower.pose()` returns that.
  - Nothing else in the loop calls `getInformation()` a second time.
  - SDK 12 sends `guide` in the gamepad packet (`ps` is an alias), but only when the Driver Station's **Advanced
    Gamepad Features** is on (the default). With it off, Android can take the button as a home press.
- **Telemetry** (`TeleOpBaseOpMode.addDriverTelemetry`, Red/Blue TeleOp) shows the pose plus `Relocalize (gamepad 1
  PS/guide)`: button DOWN/up and how many times it relocalized.
  - If the count doesn't go up on a press, the button isn't reaching the robot.
  - The lines are made once (`setAutoClear(false)` + `Func`s) and filled in only when telemetry is sent.
- **Not verified on a robot.**

## 2026-11-06 — Turret: spin as much as you like (DRIVING autotune and match aim)

- **Why:** DRIVING used to clamp its test target at ±50° and asked the driver to stay within 50° of the start.
  The team spins freely, so that limit is gone.
- **`Systems/Turret/TurretRoute`** (pure Java; the Sim runs it). It picks which turn of the aim the turret goes to,
  and both `Shooter` (match aim) and the autotuner's DRIVING target use it.
  - It follows the aim continuously, so it never jumps a turn on its own.
  - Heading for an end, it swings a full turn around once the room left is less than the turret's stopping
    distance + `TURRET_SWING_MARGIN_DEGREES` (5). Stopping distance = speed·(dead time + 2 loops) +
    speed²/(2·0.8·coasting deceleration), the same stop the controller plans.
  - After a swing, the aim can still be past the other end. The turret then waits at that end with no
    feedforward until the aim comes in.
  - If the aim sits past an end and isn't coming back (more than the margin out, coming in slower than
    1 s per degree beyond that), it swings back. Small overshoots therefore don't flip back and forth.
  - Shooter's old `routeTurret` (nearest-to-turret, swap only at ±190) is gone. It swapped too late: at 200°/s
    the turret needs ~30° to stop, so it ran ~30° past 190.
- **`TurretController` travel (`setTravel`, set by `TurretBase` and the autotuner to ±190 from home):** the plan
  never heads for an end faster than it can still stop before it.
  - Without it, an aim faster than the turret (6 rad/s spins), coming round from behind, kept the plan moving
    forward (aim speed minus top speed) and ran it to 216°/243°.
  - It defaults to no limit, and normal moves are unchanged: the autotune results are identical with and
    without it.
- **DRIVING target:** stays `TRAVEL_INSET_DEGREES` (10) inside the travel, so the fault check at ±190 always
  has spare room. While it swings, waits, or settles for 0.5 s after catching up, nothing counts toward the
  tuning statistics, and telemetry says "swinging around the end".
- **Sim** (`sim turret --assume`, 20/35/50 ms loops):
  - DRIVING while spinning 1.5 rad/s on top of the back-and-forth finishes, with max travel 171/170/175°.
  - The new "match aim" line spins 1.5/3/6 rad/s one way, then back. Max travel is 182/184/190° at 20 ms;
    at 6 rad/s the aim outruns the turret, so it waits at the end.
  - Tests: `drivingAutotuneHandlesEndlessSpinning`, `matchAimNeverRunsPastTheTravel` (6 rad/s stays short of the
    hard-limit cut at 195).
- **Not verified on a robot.**

## 2026-11-06 — Relocalization at the GARDENS

- **Controls:** gamepad 1's main (PS/guide) button relocalizes to your alliance's GARDEN corner (`Field/Garden`).
  It replaces the single `RELOCALIZATION_POSE`.
- **Gamepad 2 dpad nudges the aim point** by `GOAL_NUDGE_INCHES` (1 in) per press, as the driver sees it: up = away
  from your drive team, right = their right. `Goal.nudgeFromDriver` turns that into field x/y:

| Alliance | Drive team stands | up | right |
|----------|-------------------|----|-------|
| Red | behind the x = 0 wall, looking +x | +x | −y |
| Blue | behind the x = 144 wall, looking −x | −x | +y |

  - Only the aim point for the robot's half moves (close and far now have separate offsets).
  - Turret and flywheel both aim at `goal.getCoordinate`, so they follow it.
  - Offsets reset at `shooter.start`.
  - Turret home nudge moved from dpad left/right to gamepad 2 X (left) / B (right).
- **Goal coordinates from the manual** (9.6, Figures 9-9/9-10; HIVE structure at the field center):

| Goal | x | y |
|------|---|---|
| Red CLOSE | 59.25 | 87.77 |
| Red FAR | 59.25 | 56.23 |
| Blue CLOSE | 84.75 | 87.77 |
| Blue FAR | 84.75 | 56.23 |

  - x: the HIVE centers are 25.5 in apart (red on the left). y: the center of a tipped-up CELL's opening.
  - The opening is the CELL's outer end face (14 in tall), the HIVE tips 30°, and the arm sits 1.38 in below the
    43.95 in pivot. That gives the manual's 53.5 / 65.6 in opening heights, and puts the opening center 15.77 in
    from the pivot and 59.5 in up.
  - Profile `target.cell.opening_center_height_m` = 1.5126 (manual).
  - The manual's tolerance is ±1 in; nudge on the field with the gamepad 2 dpad.
- **`FAR_ZONE_CLOSE_ZONE_BARRIER`** was −35, from last season's frame. In this frame every pose has y > −35, so it always
  picked CLOSE. It is now 72, mid-field: y > 72 (away from the audience) aims at the CLOSE point, below at FAR.
- **Where the gardens are** (Competition Manual 9.3, Figures 9-2/9-5):
  - Each GARDEN is a ~23 x 2 in strip along a wall, in opposite corners.
  - Red runs along the audience wall from the audience-left corner (tile A1).
  - Blue runs along the far wall from the opposite corner (F6).
- **Pose:** the robot points at its GARDEN (front on that wall) and is pushed fully into the corner (side on the other
  wall).
  - Red: (`ROBOT_CENTER_TO_SIDE`, `ROBOT_CENTER_TO_FRONT`, −90°).
  - Blue: (144 − side, 144 − front, +90°).
- **Field frame** (`FieldConstants`; nothing else had fixed it yet: `START_POSE` was 0 and the goals were NaN):
  pedro inches, (0, 0) at the corner on the audience's left, x toward blue, y away from the audience, heading 0 = +x,
  counterclockwise. **Goal coordinates and `START_POSE` must use the same frame.**
- **Robot outline** from CAD: front (bash bar) 9.72 in, sides 7.64 in from the pose point. This assumes:
  - Pedro's pose point (the Pinpoint offsets' center) is the CAD origin.
  - The bash bar is the robot's front.
  - The intake is up (down, it reaches 14.1 in).
- **Not checked on the robot:** relocalize, then drive to a measured spot and compare the pose.

## 2026-11-06 — Turret Autotuner, third fix: the servos coast, they don't brake

**What the robot showed** (run `tuning-data/turret-autotune/20280507-063450-stationary`, pulled over USB; "every
bandwidth overshot or shook"):
- The model came out right: 127°/s/V, 38 ms delay moving, 78 ms from rest, friction 0.98 / 1.15 V, 1777°/s².
- The 30° steps still overshot 15-45%.
- The trace shows how the servos slow down:

| Command while moving | Deceleration |
|----------------------|--------------|
| Forward but under friction (~1 V) | only coasts at ~500-830°/s² |
| 0 V | ~1500°/s² |
| Reversed | hard, 1300 to 7000+°/s² |

- The plan expected 0.8 × 1777 and kept a small forward command, so it rolled past every stop.

**What changed:**
- **`TURRET_MAX_DECELERATION`** (ticks/s², coasting; 0 = same as acceleration): the plan slows down at most
  0.8 × that, and its stopping curve uses it. The autotuner measures it on the small steps: they now coast to a stop
  at 0.85 × breakaway forward, then 0 V, instead of −9 V. The rate is 0.45 × speed / time(85% → 40%), so the delay
  before slowing doesn't count. It is clamped to [0.2, 1] × acceleration so a bad read can't leave it unable to stop.
  Plumbed like the others: `.deceleration()`, `max_deceleration`, the analyzer, `turret.coast_decel_dps2`.
- **Reverse to brake:** once the turret has run more than 2 × `frictionErrorWidth` (1°) past the reference, the
  friction term reverses. That's the only way these servos brake.
- **No plan swing:** a plan that crosses a still aim stops there instead of swinging back. A long loop carried it
  0.5° past, which flipped the push direction and braked the turret 6° short.
- **Kicks:** the extra kick volts grow by 0.08 per failed kick (was 0.05). On the robot the 1.15 V kicks failed
  and 1.26 V worked.
- **Tuning loop:**
  - `unstable()` is overshoot over 30% or more than 8 swings only. Friction hops while holding count against the
    score (0.1 × hold), not as instability, so it always keeps its closest try instead of faulting.
  - The search starts at 0.3 / (moving delay + loop).
  - The sine-based gain correction was dropped from STATIONARY and DRIVING: the measured gain is right, and the start
    delay at every reversal biased it down 20-30%.
  - DRIVING never raises the bandwidth any more, it only backs off. Raising chased that same lag into hunting.
- **Sim:**
  - `CrServoTurret` has `coastDecel` (forward-but-lower command coasts) and `neutralDecel` (|u| ≤ 0.1 V) added to
    the reverse braking. New catalog entries `turret.coast_decel_dps2` / `turret.neutral_decel_dps2`.
  - The profile `turret.*` now holds this run's numbers.
- **Seeded `TunedConstants`:** gain 8691 (127°/s/V), lag 0.03, dead time 0.038, start delay 0.08, friction 0.98 /
  1.2, accel 1777, decel 800°/s², top 360°/s.

**Sim** (copy of this turret: STATIONARY then DRIVING; no bandwidth passes every check, so it keeps the closest,
with a warning):

| Loop | Bandwidth | Overshoot on 30° | Settle | Error while spinning |
|------|-----------|------------------|--------|----------------------|
| 20 ms | 3.85 | 0.35° | 0.84 s | 2.8° |
| 35 ms | 6.9 | 0.01° | 0.60 s | 2.6° |
| 50 ms | 4.1 | 2.5° | 1.46 s | 3.4° |
| Pure 0.1 s delay servo | 4.9 | 0.5° | — | 3.1° |

- The seeded values are about as good: 20 ms gives 0.9° overshoot and 2.2° while spinning.
- The fault diagnostics still work.

**KNOWN GAP: lanyard learning is broken for these servos.**
- The learned map stays ~1 V off and holds are ~3° out.
- The coasting turret copy is ~20° out. Its feedback is a few tenths of a volt against loads of several volts.
- `CodeInTheLoopTest.lanyardSweepLearnsOverlappingLanyards` is `@Ignore`d with that reason.
- Lanyards are off (`TURRET_LANYARDS_ENABLED = false`); fix this before turning them on.
- Learning from the speed shortfall (velocity error / gain) was tried and didn't help.

**Not verified on the robot.**

## 2026-11-06 — Turret Autotuner, second fix: two delays, kicks that adapt, a search that goes the right way

**Robot screen after the first fix:**
- "couldn't find a stable bandwidth" again.
- Every test: hold 11 (never settled), overshoot 12-45%, and **"late -107 ms" (the turret ran 0.1 s early)**.
- Bandwidth was lowered every time: 3.3 → 0.6.

**In run 051944:**
- From rest, motion starts 90-150 ms after a command.
- While moving, the brake bites within one loop: the speed drops in the next sample and reverses within ~50 ms.
- So there are **two delays**. The controller used the slow one for everything, so it aimed 0.1 s into the future
  while the turret answered right away: early, overshoot, stuck past the target.

**What changed:**
- **Two delays:**
  - `TURRET_DEAD_TIME` is now the delay while moving. The autotuner measures it from braking: the time from the
    brake command until the speed drops, plus half a loop.
  - `TURRET_START_DELAY` is new: the delay from rest, from the full-power ramp start.
  - Only the friction kicks and the friction-ramp correction use the start delay.
  - Plumbed like `TURRET_MAX_SPEED`: Parameters `.startDelay()`, result `start_delay`, the analyzer,
    `turret.servo_start_delay_s` (new catalog entry) and import-autotune.
- **Adaptive kicks:**
  - A kick that didn't move the turret comes back twice as long, capped at the start delay, and +0.05 V, up to
    +0.6 V.
  - One that did comes back one loop shorter, with the extra volts halved.
  - So it settles on what the servo needs, whether its start delay is a plain delay or needs a sustained push.
  - The sim turret can now model the sustained-push kind: `startDelay`, past breakaway for that long before it moves.
- **Tuning loop:**
  - Overshoot over 8% or more than 3 swings means too stiff, so go down.
  - Anything else that fails (never settled, hops on friction while holding) means too soft, so go **up**.
  - It bisects between the soft and stiff bounds. If nothing passes, it keeps the closest non-unstable try with a
    warning instead of faulting.
  - The gain correction from the sine also runs on tests that didn't settle, at half steps, skipping
    overshooting or swinging tests.
- **Seeded `TunedConstants`:** dead time 0.02, start delay 0.12.

**Sim results** (`sim turret`; profile `turret.*` = the run's numbers: 150°/s/V, 20 ms moving / 120 ms from rest,
1500°/s², friction 1.30 / 1.40):
- STATIONARY settles on w 12.4.
- 30° steps overshoot 0.6-1.0°.
- Error while spinning is 1.6° (2.8° with the seeded values).

| Variant | Result |
|---------|--------|
| Pure 0.1 s delay servo | w 7.2, no overshoot |
| 35 ms loop | nothing passes every check; keeps w 8.5 with the warning; DRIVING → 1.4° |
| 50 ms loop | passes |

- The faults sim still catches a reversed encoder, fighting servos, a dead servo and a jam.
- With this turret, vibration rejection is worse in the sim (holding 0.49° vs 0.31° off). The shake model is a
  guess, so check it on the robot.
- **Not verified on the robot.**

## 2026-11-06 — Turret Autotuner fixed: the servos run out of torque, not volts

**What the robot's runs showed** (`tuning-data/turret-autotune/20280507-051944-stationary`, then "couldn't find a stable
bandwidth"):

| Step | Speed reached |
|------|---------------|
| 2.9 V | ~240°/s, then levels off |
| 4.4 V | still rising at the end |
| 6.4 V | still rising at the end |
| 8.9 V | still rising at the end |

- At 4.4 V and above, all the steps speed up at the same ~1500°/s² (torque limited) and reach ~340-377°/s.
- Motion starts 90-150 ms after the command at every voltage.
- Braking is about 3× faster than speeding up.
- At rest with 0 V the turret holds still; it doesn't drift.

**Why the old autotuner failed:**
- It fit one straight line through all the steps, so the torque-limited ones dragged the gain down to 33-54°/s per V.
  The real value is ~150. That made `kp` and the feedforward ~3-4× too strong, so every bandwidth failed, and lower
  bandwidths failed worse because the feedforward dominated.
- The controller had no speed or acceleration limit, so its plan asked for ~11000°/s².
- The gain formula needs a negative `kd` below ~1/τ. That got clamped to 0 and left the loop limp (`kp` 0.005 V/deg).
- Breakaway friction was held until the late velocity showed motion. With 0.1 s of dead time that hopped ~2° past
  small targets, so it hunted.
- The target-acceleration filter (time constant = lead) put ~2° of error into the plan on its own.
- The first "left servo pushes the wrong way" fault was false: the single-servo check started while the turret was
  still coasting from centering. **{REVERSE, REVERSE} was not fighting**, and flipping one servo to fix it was wrong.
  Pranav's {FORWARD, FORWARD} is right; the old encoder warning was real for {R, R}.

**What changed:**
- **Autotuner stage order:** kick, then single-servo checks, then friction ramps, then small steps. These all run
  open loop with `still()` (volts off until the turret stops) between them. Nothing runs closed loop until the
  turret has been measured.
- **Small steps** (breakaway + 0.3/0.6/1.0/1.6 V, 60° each way, alternating direction):
  - Speed per volt and kinetic friction come from the steady speeds.
  - The lag comes from the two slowest steps only.
- **Full-power steps** (9 V, lined up at ∓35°, 70° travel) give:
  - acceleration, from the straight ramp;
  - top speed (a lower bound if it was still speeding up);
  - dead time, from where the ramp starts: 101 ms vs the true 100 in the sim, where the old fit gave 115.
- **Friction reading:** the friction ramp reads high by 2 V/s × dead time, so that is taken off.
- **`TurretController.setCapability(maxSpeed, maxAcceleration)`** (`TURRET_MAX_SPEED`, `TURRET_MAX_ACCELERATION`, in
  ticks; 0 = unknown, which acts as before):
  - The plan's top speed is 0.8 × min(volts allow, measured top speed).
  - Its speed change per loop is min(half volts, 0.8 × acceleration × loop).
- **Gains:** `kp` ≥ w/gain and `ki` ≥ a·w²/gain, so the loop really crosses over at w.
- **Breakaway kicks:** when stuck, it applies breakaway for one loop, then kinetic for a lead time to see if it moved.
- **Target acceleration** is filtered at 0.05 s instead of over the lead.
- **Tuning loop:**
  - Friction scale only moves after passing tests and is capped at 1. Above 1, sliding friction alone beats
    breakaway and it creeps.
  - The final checks use the best passing settings instead of whatever the last failing test left behind.
  - Each test logs how many ms early or late it was on the sine. I tried correcting the dead time from that: it
    dragged the dead time from 101 down to 61 ms and the steps overshot, so it only logs.
- **Pipeline:** results add `max_speed` and `max_acceleration`. The analyzer writes them into `TunedConstants`
  (0 for older runs), and `profile import-autotune` writes `turret.max_speed_dps` / `max_accel_dps2`.
- **Seeded `TunedConstants`:** they were seeded by hand from that run (gain 10240 ticks/s/V = 150°/s/V, lag 50 ms,
  dead time 100 ms, friction 1.30 / 1.35 V, bandwidth 5, top 360°/s, 1500°/s²). The old defaults were ~6× off and
  overshot 20° in the sim. The next successful autotune replaces them.
- **Sim:** `CrServoTurret` has an acceleration cap (braking 3×) and a top speed. The profile `turret.*` servo values
  are now manual, from that run.

**Sim results** (that turret, 20 ms loop):

| Settings | 30° step overshoot | 30° step settle | Error while spinning | Hold |
|----------|--------------------|-----------------|----------------------|------|
| Old defaults | 20° | never | 20° | — |
| Seeded | 0 | — | 3.7° | — |
| After STATIONARY autotune (w 7.7) | 0 | 0.71 s | 3.4° | 0.08° |

- STATIONARY finishes in 225 s; its estimates are ±2% (lag 52 vs 50 ms).
- With a 35 ms loop it also finishes, at w 2.1, and DRIVING takes it to 3.1.
- Vibration rejection now reads slightly worse with this turret model (holding 0.56° vs 0.34° off). Check it on the
  robot with Manual Tuner B before trusting either.
- **Not verified on the robot.**

## 2026-11-06 — Turret lanyard compensation (off until lanyards go on)

- **Problem:** lanyards pull the turret by different amounts at different angles, their ranges overlap, and
  they drag differently going out vs coming back.
- **`Systems/Turret/LanyardMap`:** the pull is learned rather than modeled per lanyard.
  - It is a table of the extra volts needed at each angle: 5° bins over ±195° in encoder degrees from home,
    one table per direction.
  - Overlapping lanyards just add up in the same bins, so their number and where each starts don't matter.
- **How it learns (`TurretController`):**
  - It learns the feedback effort (p + i), averaged over 0.25 s at the averaged position. A single loop is
    spiky: going with a strong pull the turret stick-slips until the map has learned to brake it.
  - **Gliding:** the plan moves at steady speed (not starting or stopping) and the error is under 45°. This
    learns the plan direction's table.
  - **Stuck off target at a hold:** the error is under 15°. This learns both tables. The band is tight so a jam
    or a shove can't teach the map much.
  - The integral's share is handed to the map, so it isn't counted twice.
  - Lookup is at position + velocity·lead, where the turret will be when the command lands. Holds use the
    average of the two tables.
  - The map is clamped to ±`TURRET_LANYARD_MAX_VOLTS`.
- **Settings and storage:**
  - `TURRET_LANYARDS_ENABLED` (false) turns it on, live from the dashboard.
  - `TURRET_LANYARD_LEARNING` (false) keeps learning in every OpMode. The pit sweep learns either way.
  - The map is shared by every OpMode (static), saved to `FIRST/data/TurretLanyards/map.csv` at stop by
    TeleOp and the manual tuner, and resampled if the bin size or range changes.
  - Disabled, it adds exactly 0 and learns nothing; a sim test checks the controller output is identical.
- **Pit procedure:** Turret Manual Tuner, **X**.
  - It sweeps -185 → 185 at 30°/s, stopping 1.5 s at each end. The stops are what teach the ends.
  - Let it run about 8 sweeps (~4 min), then press X again to save. **back** clears the map.
  - Re-sweep whenever the lanyards change.
- **Sim** (`sim turret`, 4 made-up overlapping lanyards, up to 4.3 V of pull; the robot has none yet):

  | Loop | Case | Sweep | Holds | Spinning at 120° |
  |------|------|-------|-------|------------------|
  | 20 ms | no lanyards | 0.16° | 0.13° | 1.00° |
  | 20 ms | lanyards, compensation off | 3.52° | 3.99° | 5.62° |
  | 20 ms | after 3 sweeps | 0.50° | 0.16° | 0.93° |
  | 20 ms | after 8 sweeps | 0.39° | 0.06° | 1.03° |
  | 40 ms | lanyards, compensation off | 13.2° | 12.9° | 17.4° |
  | 40 ms | after 8 sweeps | 2.5° | 0.25° | 3.1° |

  With no lanyards and learning on, the map stays under 0.3 V. A slower loop needs more sweeps.
- **What was tried:**
  - An error band of 3° never learned, because the lanyards push the error past it.
  - Requiring smooth turret motion never learned going with the pull, because of the stick-slip.
  - Single-loop learning put spikes in the map.
  - Without the end stops, the ends of the travel stayed wrong.
- **Not verified on a robot.**

## 2026-11-06 — Turret: ±190° routing, wiring hard limit, vibration rejection, aim gate

- **Range:** the team says the turret travels 190° each way from home. Limits are now -190/+190, and profile
  `turret.range_deg` = 380 (manual).
- **Routing (`Shooter.routeTurret`, replaced by `TurretRoute`, see the spin note at the top):**
  - The aim angle comes out normalized (rawtt).
  - The candidates are rawtt-360, rawtt and rawtt+360.
  - Only candidates inside [MIN, MAX] count, and the one nearest the turret's current angle wins.
  - If none fits (impossible with 380° of travel), it clamps.
  - The 20° overlap (170..190 on each side) means a target crossing the back doesn't make the turret flip
    until it reaches 190.
  - Feedforward is used only when the chosen angle is rawtt plus a whole number of turns, which is always true
    unless it clamped.
- **Hard limit (`TurretBase.update`):**
  - Past MAX + `TURRET_HARD_LIMIT_MARGIN_DEGREES` (or below MIN - margin), it zeroes any volts that push further
    out. It can still drive back.
  - It uses encoder degrees from home, so **the turret must point straight at INIT**, the same rule as the
    autotuner.
- **Vibration: what was tried.** The flywheel shakes the turret, and a stiff loop chases the shake and adds
  servo-made shake on top.
  - Filtering the error in the loop added lag, made the turret hunt on stiction, and was worse on holds.
  - A high-pass shake detector fired on ordinary tracking error and softened calm tracking.
- **Vibration: what's used.**
  - Shake = RMS of the error's second difference / √6, averaged over 0.5 s. Slow tracking error barely moves
    a second difference.
  - It doesn't update while the plan itself accelerates.
  - Effective bandwidth = bw / (1 + ratio²), with ratio = max(0, shake - deadband) / reference.
  - That bandwidth has a floor of max(`TURRET_MIN_BANDWIDTH`, fraction·bw), capped at bw. Below about
    7 rad/s the hold sags on friction.
  - The gains are worked out again each loop from the effective bandwidth. This is pure arithmetic and
    allocates nothing.
- **Sim results** (`sim turret --assume --faults`, placeholder turret, 0.3° shake at the flywheel's rate plus
  an 8–14 Hz band):

  | Rejection | Hold, shaking | Servo-made shake | Volts change per loop | Spin |
  |-----------|---------------|------------------|-----------------------|------|
  | off | 0.81° | 0.75° | 0.83 V | 1.99° |
  | on | 0.33° | 0.15° | 0.40 V | 1.87° |

  With the flywheel off, both hold 0.22°. Across bandwidth / loop-time pairs, 14 / 40 ms went from 2.48 to
  0.51°. The limit is the shake itself: rejection stops the servos from adding to it but can't remove it.
- **Autotuner:** `TurretAutotuneEngine` turns rejection off so it measures the raw loop. Run DRIVING with the
  flywheel on, so the tuned bandwidth is one that copes with shake.
- **Aim gate (`TURRET_AIM_GATE_ENABLED`, off by default):**
  - The blocker opens only once the smoothed turret error (50 ms) has stayed inside 1° for 60 ms.
  - It stays allowed until the error passes 2°.
  - It goes through `Blocker.provideComponents(..., turret)`. Turn it on once real error numbers are known.
- **Tools:**
  - Turret Manual Tuner: B spins the flywheel at `FLYWHEEL_VELOCITY`. Telemetry shows the shake, the
    bandwidth now vs the base, and on target.
  - TunerTeleOp logs `tu_vib_deg`, `tu_bw` and `tu_on_target`.
  - Profile `turret.vibration_deg` is the measured shake RMS the sim uses.
- **Encoder reset (Through Bore):**
  - The hub keeps the encoder count between OpModes and only clears it on a power cycle. If the turret is
    moved in between, the old count is wrong.
  - `TurretBase` now calls `Encoder.reset` in its constructor. It does STOP_AND_RESET_ENCODER, then puts back
    the old run mode (RUN_WITHOUT_ENCODER if there wasn't one).
  - `new TurretBase(hardwareMap)` means the turret is at home now, so **it must point straight at INIT**.
  - `new TurretBase(hardwareMap, ticksFromHome)` resets and then makes the encoder read that value. Use it
    for the auto → TeleOp handoff.
  - `wrapIntoTravel` takes a turn off any value past the travel (350° → -10°).
  - Home (`startPosition`) is always 0 now, and the target starts where the turret is, so INIT never moves it.
  - The constructor clears every hub's bulk cache after the reset, because MANUAL bulk caching would still
    hand back the count from before the reset.
- **Not verified on the robot.** Everything above is from the sim with placeholder turret numbers.

## 2026-11-06 — Sim is usable: code-in-the-loop sims, --assume, real robot facts in the profile

- **Before:** every sim stopped with "missing inputs" (the profile had 27 of 361 entries). The Sim's
  turret was a speed limit and its flywheel had its own P controller, so neither said anything about
  the robot's code.
- **Code in the loop:** `:Sim:copyTeamCodeSources` copies the robot's pure-Java classes into the Sim build.
  It replaces `copyTeamCodeTuningSources`, and the stand-ins moved to `Sim/src/ftcStubs`. The classes:
  - `TurretController`, `TurretAutotuneEngine`;
  - `Flywheel`, `FlywheelPIDVSCoefficients`, `ShotGate`;
  - `Encoder`, `VoltageCompensator`, `MathUtil`, `DynamicTrapezoidalSum`, `InterpolationData`, `Clock`;
  - `TunedConstants`, `FlywheelConstants`, `ShooterConstants`, `TurretConstants`.

  They compile against `Sim/src/ftcStubs`: just the SDK interfaces that code calls, a `@Config`
  stand-in and a `HubVoltage` that returns the sim battery.
  - `sim turret`: the autotuner (stationary + driving) and the controller with the robot's constants,
    against `robot/CrServoTurret` (the plant validated for the autotuner). It covers steps, the robot
    spinning, time to turn, and `--faults`.
  - `sim flywheel`: the robot's `Flywheel` + `ShotGate`, against the sim flywheel and battery. It covers
    spin-up to the `FLYWHEEL_VELOCITIES` targets and 4-ball bursts with and without the gate, at 13.2 V
    and 12 V.
  - Both take `--loop-ms`/`--loop-jitter` and write CSV traces to `Sim/out/`.
- **TeamCode `Utility/Clock`:** `Flywheel.getSeconds()` and the no-argument `Encoder.updateFilteredVelocity()`
  now read `Clock.seconds()`. On the robot that's `System.nanoTime()` behind one null check. The sim
  points it at sim time. New robot code that's meant to run in a sim should read time the same way.
- **`--assume`** on any `sim`/`predict`: copies the profile to `out/assumed_profile.db`, fills only the
  gaps with PLACEHOLDER examples and runs there. All 7 sims run now (about 11 s for `sim all`).
- **`profile import-autotune [folder]`:** loads a finished Turret Autotuner run into `turret.*` as
  measured. New catalog entries: `turret.ticks_per_degree`, `servo_speed_dps_per_v`, `servo_time_constant_s`,
  `servo_dead_time_s`, `kinetic_friction_v`, `breakaway_friction_v`, `velocity_noise_dps`, plus derived
  `autotune_bandwidth_rad_s`, `step_overshoot_deg`, `spin_tracking_error_deg`.
- **`profile set ... --note "..."`** stores where a value came from.
- **Filled into `Sim/data/robot_profile.db`** (now 49 entries), each with a note:
  - flywheel motor from the goBILDA 5203 6000 rpm datasheet (1.47 kg·cm = 0.144 N·m stall, 9.2 A
    stall, 0.25 A free, 12 V);
  - from the code: max rpm 3568 (1665 ticks/s), gate tolerance, `wait_for_ready` 0 (gate off), voltage
    compensation on, velocity loop not on the hub, turret yes, turret range 180°, BRAKE, motor names, Pinpoint;
  - from CAD 10-31: launcher offset −0.0716 m, exit height 0.292 m (that hood pose; the hood is since
    removed from code), turret 68.27 ticks/deg, 4 balls held;
  - measured by Pedro's Foresight tuner on this robot: top speed 2.27 m/s (89.3 in/s), strafe
    efficiency 0.818 (73.0 / 89.3).
- **Still needed** (all sims say which): robot mass, size, wheelbase, track width, wheel diameter, drive
  motor and gear (CAD/build); flywheel MOI (CAD); battery voltage and resistance (HardwareMonitor); ball
  mass; exit speed ratio; feed interval; loop timing parts (HardwareMonitor); turret model (run the Turret
  Autotuner, then `profile import-autotune`). The launcher/shot sims still assume an adjustable hood
  (31–54°); with the hood gone, set `launcher.hood_min_deg` = `hood_max_deg` = the fixed angle once known.
- **First findings** (sim, placeholder plant, so trends only):
  - **Flywheel:** `FLYWHEEL_PIDVS_COEFFICIENTS` caps P at `maxP` = 3 V, so from rest the flywheel
    gets kv·target + 3 + 0.3 (I max) + 0.4 (S) V. That's about 9.9 V at 1300 ticks/s, not the full battery,
    and spin-up is slower than it could be. Raise `maxP` if spin-up time matters.
  - **Turret:** the untuned default turret constants (bandwidth 4) overshoot a 30° step by about 5.6°.
    After the autotuner it's about 0.4°.
- **Checked:**
  - `:Sim:test` passes: 57 tests, including 3 new code-in-the-loop tests.
  - `:TeamCode:assembleDebug` builds.
  - `sim all --assume` runs.

  Not run on the robot.

## 2026-11-06 — Turret: model-based control + Turret Autotuner (replaces the PIDF)

- **What was wrong:** the old `TurretBase` PIDF had kp/kd interpolated by position, two ki zones, an
  i "smash", a hold term, kV that learned itself, and a `reverse()` that flipped the shared static gain
  lists (calling it twice flipped them back). That's about 15 numbers tuned by hand, and none of them knew
  about dead time or loop time. It's gone, along with `TurretBasePIDFCoefficients` and `TurretBaseTuner`.
- **New control (`Systems/Turret/TurretController`, pure Java):** the turret is modeled as a speed per volt
  (`TURRET_GAIN`, ticks/s per V), a lag (`TURRET_TIME_CONSTANT`), a dead time, and kinetic + breakaway
  friction (volts).
  - A **plan** runs one lead time ahead (lead = dead time + one loop). It aims where the target will be,
    using its velocity and acceleration. It is speed and acceleration limited, and stops in whole loops.
  - **Feedforward** is the exact inverse of the lag over one held loop, plus friction by direction
    (breakaway until it actually slides). On 50 ms loops, the usual `(v + tau·a)/K` overdrove a 30° step
    by 17°.
  - **Feedback** compares the turret with the plan from one lead time ago, so it doesn't fight the delay.
  - **Gains** come from pole placement, `(s + a·w)(s² + 2ζw·s + w²)`, so the only tuning knob is
    `TURRET_BANDWIDTH` (plus damping, integral ratio and friction scale).
  - Hold deadband 0.15°. The integral only runs outside the deadband and doesn't wind up while saturated.
- `TurretBase` keeps its public API (`setPosition`, `setTargetVelocity`, `update`, getters, voltage
  compensation). New: `readSensors()` + `setVolts(left, right)` for driving the servos directly, and
  `getReference()`. `TurretConstants` is read every `update()`, so dashboard edits apply live.
  `TeleOpBaseOpMode` no longer sets coefficients.
- **Turret Autotuner** (`Tuners/TurretAutotuner`, engine in `TurretAutotuneEngine`, no hardware in it):
  - **STATIONARY**, the first tune: robot still, turret straight at INIT. It goes through:
    1. sensor noise;
    2. which way it turns (a reversed encoder is handled, with a warning);
    3. each servo alone (warns if one is dead, faults if it pushes the wrong way);
    4. 4 friction ramps;
    5. 8 open-loop speed steps, fit for gain, lag and dead time;
    6. closed-loop tests (±30° steps, ±2° steps, holds, a 25° 0.7 Hz sine) while it searches bandwidth
       up and down. It also nudges friction scale, integral and gain from the results;
    7. a final check.

    It faults (servos off) on a jam, fighting servos, no movement at 9 V, or passing the ±190° travel.
    About 2–3 min.
  - **DRIVING**, the retune: start, then press A. Until A, nothing else runs, so A doesn't also fire its
    normal action. Then drive like a match (drive, intake, blocker, LB = flywheel at the default speed),
    spinning as much as you like, while the turret holds a field-fixed direction (swinging around at the ends,
    see the spin note at the top). Stop turning for a second now and then: that's when it checks the shake, and
    2 shaky windows start a lower-bandwidth trial it keeps only if it helps (see the shake check note at the top).
    It never raises the bandwidth or changes the gain (see the autotuner fixes). It finishes on its own after ≥40 s, ≥20 s of turning, and
    3 calm windows.
  - Results show on telemetry and save to `/sdcard/FIRST/data/TurretAutotune/<stamp>-<mode>/`
    (`result.csv`, `samples.csv`). `pullTuningData` pulls them, and `analyzeTuning` writes the newest
    finished one into `TunedConstants` (`TURRET_*` model values, `TURRET_AUTOTUNE` = which run).
  - `PAD_LOOP_TO_MS` pads stationary loops to match TeleOp. The controller already adapts to loop time,
    so this is optional.
- **Turret Manual Tuner** (`Tuners/TurretManualTuner`): dpad steps, A toggles a sine. Edit
  `TurretConstants` on the dashboard. Shows p/i/d/f/v, kp/kd/ki, reference vs position. `LOOP_TIME`
  adds a sleep to mimic match loops.
- `TunerTeleOp`: the `tu_kv` column is now `tu_ref`, and the meta has the turret model instead of kV.
- **Checked off-robot only:** a sim turret (gain, lag, dead time, stick-slip friction, encoder noise,
  random loop times) ran against the real engine and controller. On 8–14 ms and 40–65 ms loops:
  - normal, reversed encoder, one dead servo and a slow sticky turret all finish;
  - fighting servos and a jam fault in 3.6 s;
  - spinning-robot tracking RMS: 7.4° → 1.1° (fast loops), 9.9° → 1.6° (slow loops);
  - driving mode finds a changed gain within 1% (2589 vs 2600).

  **Not run on the robot yet.** The default model in `TunedConstants` is a guess (bandwidth 4, soft) until
  the first STATIONARY run.

## 2026-11-05 — Shot gate, and comments cleaned up everywhere

- **Problem:** a ball that reaches the flywheel during a speed dip (from vibration or the ball before it)
  leaves slower and flies a different arc.
- **Shot gate** (`Systems/Flywheel/ShotGate`, used by the `Blocker` subsystem): right trigger opens the
  blocker only once the flywheel has been inside the enter band for `SHOT_GATE_DWELL`. It closes again when
  speed leaves the hold band (after `SHOT_GATE_MIN_OPEN`), or after `SHOT_GATE_PULSE` if metering is on.
  With the gate on and the flywheel off, the blocker stays shut. Off by default: `SHOT_GATE_ENABLED`.
- **Simulation** (off-robot, synthetic flywheel with 0.05 s servo, 0.08 s ball travel, 0.1 s ball spacing):
  - Ball speed error at contact went from −80 ± 54 to about 0 ± 25 ticks/s with vibration, and from
    −66 ± 39 to −3 ± 3 with ball dips only. Fire rate dropped from 9 to about 3 balls/s.
  - Under heavy vibration it only went from 106 to 81, because a ball already past the blocker can't be
    held back. Fix heavy vibration mechanically (balance, belt, mounts).
  - A gate that waits too long before closing (min open 0.15 s) barely helps, because the next ball is
    already through.
- **`ShotGateTuner`:**
  1. Spins to `TARGET_VELOCITY` and measures vibration for 3 s with the blocker shut.
  2. You shoot with the gate off and on (gamepad 2 A), then press BACK.
  3. It shows contact speed, fire rate, balls per opening, recovery time and how often P is maxed out, then
     suggests gate values and, if needed, a higher `P_MAX`.
  - Shots are counted from velocity dips while feeding (`ShotDipDetector`). Heavy vibration can be
    miscounted as shots, so compare the count with the balls you actually fired.
- **Comments:** a one-off script applied the code style rule to all `TeamCode` and `Sim` Java. It removed
  1505 comment lines and normalized 81 to `//blah`. Short `///` notes and commented-out code in team files
  were kept. It checked that each file's code is unchanged once comments and whitespace are ignored. The
  originals stay in git history.

## Code style (standing rule, from Pranav)

- Only comment when people literally won't get the code without it. Most code gets nothing.
- Keep it rough and to the point, like `//turret`, `//radians`, `//0 = auto`. Not clean, not polished.
- Use `//blah`, with no space. Short `///` notes are fine, like `/// Index 1 is the right crservo.`
- Reference: github.com/PranavDharanipathy/AthletechPremiers2526 has about 2% comment lines. Use a bit
  less than that.
- **Format** (same reference):
  - 4 spaces, no tabs. Blank line after a class's `{`.
  - **One statement = one line**, however long it gets. No hanging wraps (args continued on the next line with the `);` stuck to the last one).
  - The only multi-line forms are Pranav's:
    - block lists: the line ends with `(`, then one item per line (8 extra spaces), then `)` / `);` / `) {`
      on its own line at the statement's indent. Used for long constructor/argument lists and big `if (` conditions;
    - builder chains with one `.call()` per line;
    - array initializers.
  - `}` then `else {` / `else if (...) {` on the **next line**. `} catch` stays on the same line.
  - Methods/constructors: blank line after `{` when the body is 2+ lines, no blank line for one-liners
    (getters, `this(...)`).
  - Spaces: `if (`, `for (`, `new double[] {a, b}`. Short `if (x) y;` on one line, no braces.
  - Fields sit next to the methods that use them, in small groups separated by blank lines.
  - `python tools/pranavfmt.py <files>` does the line-joining/else/blank-line part. It was run on all of
    TeamCode (except `Tuners/pedro`, Pedro's own code) and Sim on 2026-11-06. `javap -c -p` showed
    identical bytecode for all 316 classes, so formatting only.

## 2026-11-05 — Turret aim feedforward

- Instead of `-kv * robotAngularVelocity`: `Shooter.getTurretAimRate` gives the exact rate (relative to the
  robot) the turret must turn to stay on the goal. It uses the robot's vx, vy and ω (Pinpoint velocity is
  field-frame) and the turret offset, so strafing past the goal is covered too, not just spinning. It was
  checked against a numeric derivative (error 2e-5 rad/s).
- `TurretBase` feeds that rate to `TurretController` as the target velocity (the old learned `TURRET_KV`
  is gone, the model gain does that job now, see the turret control note above).
- No feedforward when the aim is clamped at a travel limit. `TURRET_AIM_LEAD_TIME` (0 = off) aims from
  the pose predicted ahead.

## Threading on the Control Hub (standing rule, from Pranav)

- The Control Hub is an RK3328: 4× Cortex-A53, Android 7. The RC app, DS comms, the web server and Sloth all
  share it, and every REV hub call goes over one serial link per hub.
- Background work: one daemon thread per job at `Thread.MIN_PRIORITY`, sleeping between batches (250 ms is
  plenty). File I/O only, no hardware. Stop it when the OpMode stops. `CsvLogger` and the HardwareMonitor
  writer follow this.
- Loop thread: no per-loop allocation in hot code. Reuse arrays and StringBuilders, no `String.format`,
  boxed numbers or varargs in the loop. GC pauses on the Hub show up as loop spikes.
- Android API 24 (minSdk): no `String.join` or other API 26+ calls without desugaring.

## 2026-11-06 — TunerTeleOp + automatic hypertuning

- `TeleOp/TunerTeleOp`: the match TeleOp (alliance picked in init with gamepad 1 X/B) that logs every loop to
  `/sdcard/FIRST/data/TunerTeleOp/<yyyyMMdd-HHmmss>/loop.csv`, plus `meta.csv` with the settings in use.
  - Columns: loop time, the extra read time logging added, flywheel raw/filtered velocity, filter Hz, the
    PIDVS terms and both voltages, turret position/error, raw/filtered velocity, aim velocity, PIDF+V terms
    and kV, pose and velocity, and shooter/aim/blocker/gate/intake state.
  - Hub voltage is read every loop for the voltage fit. Its cost is logged and subtracted.
- On every TeamCode build, `:TeamCode:pullTuningData` runs `adb pull` on any new or grown sessions into
  `tuning-data/sessions/` (git-ignored). It's quiet when no robot is on adb. Then `:Sim:analyzeTuning`
  writes `Constants/TunedConstants.java` and `tuning-data/REPORT.md`, but only when something changed.
- The analyzer (`Sim/.../tuning/TuningAnalyzer`) uses the robot's own `Encoder`, `VoltageCompensator` and
  `FlywheelVoltageFilterFit` sources, copied in at build time with a 1-line `DcMotorEx` stand-in in
  `Sim/src/tuningStubs`. It uses the last 5 sessions with at least 300 rows. It sets:
  - loop time (median, which also sets `FlywheelHumanTuner` `LOOP_TIME`; p95 too);
  - flywheel and turret voltage filters (replay fit on the real hub voltage);
  - flywheel and turret velocity filter settings (bandwidth range and score memory, by smallest next-reading
    prediction error over 36 combinations, kept unless at least 2% better; the stale time is 2.5× the hub's
    update period);
  - shot gate bands and dwell (from flywheel vibration while settled and not feeding);
  - turret vibration, and the turret model from the newest finished Turret Autotuner run.
  Gains are never changed. Each value is kept when there isn't enough data.
- `FlywheelConstants`/`TurretConstants` read those values from `TunedConstants`.
- Turret: `TurretBase` now runs the `Encoder` velocity filter, and D uses `kd * (targetVelocity - velocity) / 1000`,
  the same scale as the old per-ms error difference. That means no derivative kick on target jumps, and less
  noise. Recheck kd.
- Checked off-robot: a synthetic 90 s session gave loop 10 ms, vibration 11 ticks/s at 9.2 Hz (bands 22/44),
  hub update period, voltage sag and learned kV. The generated file compiles. `CsvLogger`'s number
  formatter was checked against edge cases. Not run on the robot yet.

## 2026-11-05 — Flywheel velocity filter (Encoder)

- `Encoder.updateFilteredVelocity()` replaces the old 1D Kalman filter
  (`setupVelocityKalmanFilter`/`runVelocityCalculation`). `Flywheel` uses it for `getCurrentVelocity()`.
  `getRawVelocity()` is the hub value.
- How it works: 7 velocity+acceleration Kalman filters (0.5 to 32 Hz). Hub noise is estimated live (median
  of second differences, quantization floor). Each filter gets a likelihood score, and the output is the
  weighted mix. Filters that fall far behind snap to the best one. There is nothing to tune.
- Off-robot test on synthetic hub data: steady noise went from 11.6 to 3.4 RMS, about what a tuned low-pass
  gets. On spin-up it did 14.8 against 71.1 for the low-pass. It kept ball dips (lowest 1297 vs true 1303).
- The PID now sees a smoother signal, so recheck the flywheel gains. `FlywheelHumanTuner` shows `Raw Velocity`
  and `Filter Hz`.

## 2026-11-05 — Shooter subsystem

- `Systems/Shooter` (a `Subsystem`, based on last season's) owns the flywheel and turret in TeleOp. Both
  TeleOps call `shooter.start(alliance)` and `shooter.update()` after `follower.update()`.
- Controls: gamepad 1 left bumper turns the flywheel on and off (off at start, where TeleOp used to spin up
  right away). Gamepad 2: right bumper toggles auto aim. *(Superseded: see "Relocalization at the GARDENS" above for
  the main button, the dpad and the turret home buttons.)*
- Goal switching: `Field/Goal` (RED, BLUE) picks the close or far aim point from the robot pose
  (`y > FAR_ZONE_CLOSE_ZONE_BARRIER` means close). The coordinates live in `FieldConstants` and are NaN
  until measured. While they're NaN, the turret holds home and the flywheel uses
  `FLYWHEEL_DEFAULT_SHOOT_VELOCITY`. Fill all eight goal values (x and y, close and far, per alliance) in the
  same frame as `START_POSE`.
- `FieldConstants.START_POSE` is (0, 0, 0), only so Pedro has a pose. Real aiming needs a real start pose,
  or relocalization at a known spot.
- `TURRET_AIM_DIRECTION` was -1 (from last season's `heading - angle`) and wrong. On the robot (2026-11-06) the turret turned
  the same way as the robot's spin, twice as fast. It's +1 now, which also mirrored the DRIVING autotune's targets.
  Not re-checked after the flip. `TURRET_OFFSET_X = -2.82` is from CAD. Shot lead (`SHOT_TIME_OF_FLIGHT`) and future-pose speed
  (`FLYWHEEL_SPEED_ADJUSTMENT_T`) are 0 (off) and use Pedro's `follower.velocity()`. There's no camera or
  pose estimator yet. The turret gains are still zero, so it won't move until tuned.

## 2026-11-05 — Flywheel overspeeds when the whole robot runs

Symptom: with everything running, the shooter twitches and shoots high. Not yet confirmed on the robot
(adb was offline), but the code had two problems that fit:

- **Velocity came from loop timing.** `GeneralConstants.BULK_CACHING_MODE` is MANUAL, so the encoder
  position is the bulk read from the top of the loop. `Flywheel.update()` timed it later, after
  `follower.update()` and `intake.update()`, and every 20 ms after its own voltage read. So dt varied with
  the rest of the robot's work, and velocity spiked both ways. P is clamped to -2/+3 V, so spikes that
  saturate it average out positive: a net push that makes the flywheel run fast. `FlywheelHumanTuner` sleeps
  60 ms per loop, which hid this. **Fix:** control now uses `getVelocity()` (the hub's own
  counts-per-second, part of the bulk read). `getVelocityEstimate()` still returns the old value, for
  comparison only.
- **Voltage came from whichever hub was listed first.** **Fix:** `Flywheel.voltageSensorForMotor`
  matches the motor's connection info (`"...; module N; port P"`) to its hub's (`"...; module N"`).
- **`getCurrent()` isn't used for control.** Bus voltage is already the right thing to compensate for.
  Current is a separate hub transaction per read, and adding current feedback would mean retuning
  everything. HardwareMonitor sessions already log every motor's current for diagnosis.
- **New `FlywheelLoadTuner`** (deleted 2026-12-10: see Match Load Tuner): drive normally with the match controls while the flywheel holds
  `TARGET_VELOCITY`, then press BACK on gamepad 1. It reports speed error under load (average, RMS,
  worst over/under, % time too fast), RMS noise of the old measurement, loop times, and a voltage-filter
  fit from this run, using the flywheel hub's voltage read every loop. `FlywheelVoltageFilterTuner` now
  reads the same hub.
- **Retune check:** gain units are unchanged (volts per tick/s), but P/D now see a much cleaner signal.
  Recheck `FlywheelHumanTuner` and `FlywheelLoadTuner` before trusting the old gains.
- **Turret:** `TurretBase` now uses the left turret servo's hub, through the shared
  `Utility/HubVoltage.forDevice` (the flywheel uses it too). Caveat: hub servo ports are powered from a
  regulated rail, not straight from the battery, so scaling the turret command by battery voltage may
  overcorrect when the battery sags. If the turret gets twitchier under load, that's the likely
  reason. Not changed yet: it needs a test with the turret holding position under load.
- **Turret compensation switch:** `TurretConstants.TURRET_VOLTAGE_COMPENSATION` (default true, the old
  behavior), live as `VOLTAGE_COMPENSATION` in `TurretManualTuner` (was `TurretBaseTuner`). Off skips the voltage reads and divides
  by `TURRET_NOMINAL_VOLTS`, so gains keep their units. To compare, hold one target under load (drive
  plus intake) with it on, then off. The manual tuner doesn't run the drive, so that load comes from
  TeleOp, or from `TurretLoadTuner`. Retune with the setting you keep.
- **`TurretLoadTuner`** (deleted 2026-12-10: see Match Load Tuner): match controls on gamepad 1, turret holding `TARGET_OFFSET_DEGREES` from its
  position at init (kept inside the software travel limits). Gamepad 2 A switches compensation, BACK
  finishes. It reports ON vs OFF: RMS and worst error, % time off target, RMS turret speed (shake), power
  reversals/s, RMS power, and hub voltage. It skips `SETTLE_SECONDS` after each switch. Degrees use
  `TURRET_TICKS_PER_DEGREE` (65.738, unverified).

## 2026-11-04 — Flywheel voltage filter is tunable, with an automatic tuner

- All five flywheel terms were already compensated: `toPower(p + i + d + v + s)` divides the sum by
  filtered battery volts. Don't compensate individual terms too, or it divides twice.
- `FLYWHEEL_VOLTAGE_SAMPLE_PERIOD` and `FLYWHEEL_VOLTAGE_FILTER_TAU` are real tuning values, now live
  in `FlywheelHumanTuner`. `FLYWHEEL_NOMINAL_VOLTS` is deliberately not: it is only used until the first
  valid sample, which is normally taken in the first `update()`, and it is not a gain.
- **`FlywheelVoltageFilterTuner`** runs by itself: 4 cycles of spin to the top of
  `FLYWHEEL_VELOCITIES` for 3 s, then coast for 2.5 s, recording raw voltage. It stops early above
  130% of target or if the flywheel isn't at 25% of target after 1.5 s, both measured over 100 ms.
  Results go to telemetry and the robot log; copy them into `FlywheelConstants` by hand.
- **Single-loop flywheel velocity is noisy.** The first robot run stopped on a false-looking
  2200 ticks/s reading from `Flywheel.getCurrentVelocity()`, which is one loop's position change over
  dt, unfiltered. Don't use it for safety checks. The controller's P and D use the same value, and
  `FlywheelHumanTuner` sleeps 60 ms per loop, so gains are tuned on a less noisy signal than TeleOp sees.
- **`FlywheelVoltageFilterFit`:** the period is the shortest that keeps reads under 10% of loop time.
  Tau is the candidate with the lowest RMS error, replaying the recording through the real
  `VoltageCompensator` against a 60 ms centered average.
- **Limits:** the run fires no balls, so it sees spin-up sag rather than shot sag, and the 60 ms
  reference window influences the tau it picks. Each read costs loop time, so judge a new period by
  loop time as well as tracking error. The turret has its own constants and doesn't use this.
- **Verified off-robot only:** the fit ran on synthetic voltage traces (noise, sag speed, slow loop,
  slow read, too little data). Results moved the expected way. **Not yet run on the robot.**

## 2026-11-04 — Hood removed from TeamCode

- **Removed:** `Systems/Hood/` (`Hood`, `HoodAngler`), `Constants/HoodConstants`, the
  `HoodAnglerTesting` tuner, the hood fields and setup in `TeleOpBaseOpMode`, and the `HOOD_*` values
  in `ShooterConstants` and `DeviceConstants`. All recoverable from git history. Older notes below
  that mention `HoodAngler` or a second hood servo are history, not open work.
- **Kept and renamed:** `HOOD_DISTANCES` is now `FLYWHEEL_DISTANCES`, because it is the distance key
  for `FLYWHEEL_VELOCITIES`. `HoodInterpolationTuner` is now `FlywheelInterpolationTuner`, because
  it also collects that table.
- **Not changed:** `Sim`, `Sim/data/robot_profile.db`, `docs/` and `tools/` still model a hood and
  hood-angle aiming, so sim shot predictions don't reflect the robot without one yet.

## 2026-11-03 — NextFTC v2 + Ivy for Pedro 3 autonomous commands

- **Installed:** `dev.nextftc.v2:control`, `hardware`, `robot` 0.3.0 and
  `com.pedropathing.ivy:pedro:1.1.1`, in `build.dependencies.gradle`.
- **Why not NextFTC v1:** `dev.nextftc.extensions:pedro:1.0.0` (its only release, 2025-09) pulls
  `com.pedropathing:ftc:2.0.0`, the artifact that mixes `core` 2.x and 3.x. Its source also calls
  Pedro 2 methods that Pedro 3's `Follower` no longer has (`followPath`, `breakFollowing`,
  `isTurning`, `turnTo`). v1 and v2 share class names, so they can't be installed together.
- **Why v2 fits:** it pulls Sloth 0.3.2 (same as `tuning`, and the `slothboard` prefix), stdlib
  2.3.0 (resolved up to our 2.4.10), minSdk 24 and Java 8 bytecode. No FTC SDK comes in transitively.
- **Path following:** NextFTC v2 has no Pedro integration of its own. Its scheduler is Ivy, and
  `PedroCommands.follow(follower, path)` / `hold(...)` use the Pedro 3 `Follower` API. The artifact
  declares no Pedro dependency, so it runs against whichever Pedro we declare. Nothing calls
  `follower.update()` for you: do it in `periodic()`.
- **`Systems/AthletechRobot` is required.** At startup NextFTC's `RobotScanner` sets a Driver
  Station global error if TeamCode has no `NextRobot`, and warns and picks none if there are several.
  This applies even if no NextFTC OpMode exists. It builds the class during app startup and keeps
  the instance, so its constructor must not touch hardware.
- **Don't extend `BlazeOpMode`.** `dev.anygeneric.blazeftc` was compile-only for NextFTC and isn't
  in our APK (checked with dexdump), so it would throw `NoClassDefFoundError`. `NextMotor` only
  reaches Blaze when `blazeEnabled` is true, which plain `NextOpMode` never sets.
- **`PedroCommands.hold(follower)` reads the pose when the command is built**, not when it runs.
  Inside a sequence, use `hold(follower, pose)` or wrap it in `Commands.lazy`.
- **Version pairing:** if `tuning` moves to a new Sloth version, check NextFTC v2's Sloth at the same
  time. Sloth, `slothboard` and NextFTC v2 all have to agree.
- **Verified off-robot only:** `clean :TeamCode:assembleDebug` passes, the runtime classpath has
  no `com.pedropathing:ftc` or NextFTC v1, and an example `NextAutonomous` using `PedroCommands`
  compiled (then deleted). **Not yet run on the robot:** scanner registration under Sloth, including
  `kotlin-reflect` 2.3.0 next to stdlib 2.4.10, is unproven until it boots on a Control Hub.

## 2026-10-31 — Merged `shooter-turret-v1`; pruned unrelated code

- Merged `origin/shooter-turret-v1` (servo-free pollen shot experiment) into `main`.
- Kept: turret, flywheel, hood, intake, drive, `shooter/` v1 package, Turret Diagnostic, Pollen
  Shot Experiment, HardwareMonitor + `Monitored*` read caches, `RobotLogger`, Pedro tuners, the
  whole `Sim` module (including its tests), and the turret/shot docs and tools.
- Removed: the whole `TeamCode/src/test` folder (JUnit dependency, `tools/run_tests.sh` and
  `tools/run_utility_tests.sh` with it); the unused FIArm/Field collision geometry (all of
  TeamCode's `.kt` sources); unused `Calculations`, `DriverConstants`, `FieldConstants`,
  `VisionConstants`, `DriverKeybinds`, `Resistor`, `DigitalDistanceSensor`, `TickrateChecker`;
  and `docs/CHECKPOINT.md` / `docs/CODE_AUDIT.md`. All recoverable from git history.
- TeamCode has no Kotlin sources now. The Kotlin plugin stays so `.kt` files can return without
  touching the version matrix below.
- TeamCode controller changes now have no automated tests; only `:Sim:test` runs off-robot.
- **Pollen Shot Experiment** is now an automatic flywheel-only sweep (voltage steps -> kv/ks fit,
  then RPM setpoints -> rise/settle/ripple, optional feed shots -> dip/recovery). It ends on a
  telemetry **Done!** summary and saves CSVs. `ShotGate`, `PollenPhysics` and
  `tools/summarize_pollen_shots.py` were removed. See `docs/POLLEN_SHOT_EXPERIMENT.md`.
  Ranges: flywheel 500–2100 RPM, battery 12–14.5 V. Voltage steps stay at or below 12 V (can't
  command more than the battery), and the sweep stops once it passes 2100 RPM.

## 2026-10-31 — Turret diagnostic and characterization OpMode

- New OpMode **Turret Diagnostic** (`Testing/TurretDiagnostics/`). It collects data and diagnoses
  the turret shake/overshoot; it is not a controller replacement. Procedure and interpretation:
  `docs/TURRET_DIAGNOSTIC.md`.
- **Modes** are operator-selected and labeled in every file and row:
  - passive observation;
  - the unmodified baseline `TurretBase`, with its P/I/D/hold terms, gains and own dt recorded;
  - bounded open-loop pulses and holds (`+,+,-,-` per level, neutral between), or a jog.
  - A per-step summary separates friction (breakaway, dead time), play (reversal minus restart
    dead time), inertia (coast decel) and loop timing.
- **Safety:**
  - Starts passive. Init never writes the servos, and arming is only possible after START.
  - Arming needs: operator-confirmed scale, reference, bounds, margin, command limit, assumed
    decel and max speed (all NaN by default); deadman released; still turret inside the safe zone.
  - Commands flow only while RB is held. Both servos go neutral on any of: deadman release,
    cancel, stale/failed/implausible feedback, out-of-bounds, predicted stop beyond the margin,
    overspeed, frozen encoder under command, command opposing motion, settings edit, full buffer,
    OpMode stop, exception.
  - Every command passes through `GuardedCRServo` (clamp + gate), including the baseline
    controller's, via its device-injection constructor.
  - Software bounds are operator inputs and do not guarantee wiring safety.
- **Changes nothing:** no constants, servo/encoder directions, gearing values or travel limits.
  `ShooterConstants.TURRET_TICKS_PER_DEGREE` stays 65.738; the diagnostic's own confirmed scale is
  used only for its targets and recordings.
- **No chassis drive** in this OpMode: `DrivetrainConstants` (lf/lb REVERSE) and
  `TeleOpBaseOpMode` (rf/rb REVERSE) disagree on drive directions. Driving-induced shake needs
  TeleOp integration after the directions are verified.
- **Verified off-robot only:** 45 new JUnit tests (every stop path, schedules, guard clamping of
  the real `TurretBase`, step analysis, file output). `:TeamCode:testDebugUnitTest`,
  `:TeamCode:assembleDebug` and `:Sim:build` pass; lint adds no warnings. Not yet run on the robot.

## 2026-10-31 — Ongoing code audit and pollen-only simulation support

- Andrew requested a checkpoint before a larger issue. Cross-agent handoff:
  `docs/CHECKPOINT.md`. Latest verification: 54 Sim and 20 TeamCode tests pass;
  Sim build and Android debug assembly pass. Audit remains incomplete.

- Findings and verification scope are tracked in `docs/CODE_AUDIT.md`; the audit
  is incomplete and no physical robot validation has been performed.
- Baseline flywheel/turret arithmetic, reset/readiness checks, voltage fault handling,
  and storage backlog/retry behavior now have direct TeamCode regression tests:
  `./gradlew :TeamCode:testDebugUnitTest`. Legacy desktop shooter checks still use
  `bash tools/run_tests.sh`; they do not prove baseline robot performance.
- Sim profiles now require binary `launcher.pollen.enabled` and
  `launcher.nectar.enabled`. The shared profile is 1/0 (manual, October 31 hardware
  notes). Pollen simulations no longer require invented nectar fit data. Disabled
  shot types are excluded and old simulated derived results cleared through normal
  priority-aware writes; historical measurements are retained.
- Recorded the documented 72 mm flywheel, one motor, 1:1 gearing, 6000 rpm free
  speed, and estimated 31–54° launch range in the shared profile as manual values.
  These launch angles are geometric estimates, not calibrated servo endpoints.
  Inertia, losses, ball masses, and most real uncertainty/timing measurements remain
  missing. No example physics were written to the shared database.

## 2026-10-31 — Shooter/turret hardware from CAD + team decisions

Source: Onshape doc `231d0d2ccd57c7da2e3d018d`, read-only via API on 10-21 and again on 10-31.
**Frames:** CAD −Y = robot forward, +X = robot left, +Z = up; floor at CAD z = −0.37 in; drive
center = CAD (−4.82, 1.14). The Shooter Assy sits unrotated in Main at offset (−5.6, 2.03, 13.53) in.
The CAD changed between 10-22 and 10-29. On 10-21 the turret drive read as 3:1 with 3 servos.

**Team decisions (Pranav, 10-31):**
- Pranav's `Flywheel` / `TurretBase` / `Hood` are the baseline. PID and third-party libraries are fine.
- The turret runs CR servos in **continuous mode**, because loop dt is too long for positional control.
- The turret encoder is **quadrature through a motor port** (`turretEncoder`).
- Turret travel has **no hard stop**; it is limited in software.
- **Two hood servos, mirrored**, matching the CAD (see the hood note below).
- Keep the 10-21 `teamcode/shooter/` v1 package for now; reconcile it with `main`'s subsystems later.
- **Accept a longer minimum shot distance** instead of redesigning the hood.
- **4 balls held**; fire them as fast and as accurately as possible.
- Use `Sim/` and the robot profile, not the 10-21 standalone shooter test suite.

**Game pieces:**
- POLLEN ≈ 2.80 in (manual 71 mm; a real ball may be ~2.86–2.9 in, like a 3 in wiffle ball).
- NECTAR ≈ 3.6 in (manual 91 mm).

**Turret:**
- Axis at CAD (−4.82, 3.96): 2.82 in behind drive center, centered left/right.
- Drive: 2× Axon Max. Each goes servo → 60T → **20T** pinion (3× up), then that shaft's **24T → 72T**
  turret gear (3× down). **Net servo : turret = 1 : 1.** The CAD gear relation only models the 24T→72T
  stage.
- Encoder: REV Absolute Encoder on its own **24T meshing the 72T**, so it is **geared 3:1**.
  - Quadrature at 8192 CPR → **`TURRET_TICKS_PER_DEGREE = 8192·3/360 ≈ 68.27`**. The current
    `ShooterConstants` value, 65.738, is last season's.
  - The absolute output repeats every 120° of turret.
- No motion limits are modelled on any turret mate.

**Flywheel:**
- 1× goBILDA 6000 rpm bare motor, 20T→20T GT2 belt (1:1).
- 72 mm Rhino + 2× 72 mm SWYFT wheels, r = 1.42 in.
- Axle **9.30 in above the floor**.

**Hood: it rotates about the flywheel axle.**
- The inner shooter plates pivot on bearings concentric with the flywheel shaft, and the hood is fixed
  to them. The hood surface is an arc at r = 4.14 in.
- **Gap = 2.72 in**, so POLLEN squeezes about 2–5 mm. **NECTAR (3.6 in) can't pass: the shooter is
  POLLEN-only.**
- Linkage: servo → Part 6 crank (1.185 in) → Part 7 coupler (1.345 in) → plate (4.608 in from the axle).
  The ground link is 6.348 in.
- It is non-Grashof, so the servo has toggle ends.
- **Launch elevation ≈ 31°–54° usable** (60° at toggle). That is about 0.26° of launch per servo degree
  near the current 39.4° pose.
  - This is a geometric estimate: tangent exit at the hood tip, collisions ignored.
  - Re-run with `python3 tools/hood_fourbar.py`.
- **Two hood servos (confirmed 10-31), mirrored and rigidly locked to one hood.** Their axes face −X
  and +X. They must always get mirror-image commands or they will fight, stall and heat up.
  `HoodAngler` currently drives only one (`hood`), so it needs a second servo with the opposite
  direction.
- **Exit point** (current hood pose, turret 0): ball center ≈ 11.5 in above the floor, 0.78 in ahead of
  the turret axis, ≈ 0.6 in right of it. It moves on an r = 2.82 in arc about the axle with the hood.

**Limelight 3A:**
- Chassis-mounted, on the Inner Transfer Plate, so it does **not** turn with the turret.
- Lens 3.78 in forward of drive center, centered, 9.18 in above the floor.
- **Pitched 50° up**, with 0° yaw and 0° roll.
- With an ≈42° vertical FOV it sees only 29°–71° of elevation: a target Δh above the lens is visible
  only within ≈ 1.8·Δh. The team says to ignore this for now (10-31).

**Open:**
- `HoodAngler`: add the second, mirrored hood servo.
- Software turret travel limits (the wiring range).
- Fill the `launcher.*` / `robot.*` inputs in the robot profile from these numbers through
  `Catalog`/`ProfileDb`, as source `manual`.
- Reconcile the 10-21 `teamcode/shooter/` v1 package (ESO/ADRC controllers, ballistics/aim solver,
  plain-javac tests via `tools/run_tests.sh`) with `main`'s subsystems. It still assumes 3:1
  servo:turret and ±200° travel, so update its constants or retire it.

## 2026-10-23 — Sim undeterminables: loop timing, static charge, disconnects

- **Loop timing** (`LoopTimingModel`, `LoopControlSim`, `sim loop`): a loop = logic + uncached motor
  reads + I2C sensor reads + other reads + motor/servo writes (each call lognormal around its mean),
  plus jitter and rare spikes. Sensors are read at the end of the read phase, motors commanded mid
  write phase; IMU / odometry computer are sample-and-hold at their own rates. PD turn and drive
  moves and the flywheel's ready-check-and-feed run once per loop against the full physics. Also:
  odometry integration error (straight vs arc steps), pose age, timer overshoot
  (E[T^2] / 2E[T]) and the chance of missing a sensor pulse of length w (E[(T - w)+] / E[T]).
  Loop-timing flywheel error feeds `ShotPredictor` unless `launcher.rpm_error` is measured.
  `MonitorImport` fills the loop's parts from HardwareMonitor `system.csv` / `devices.csv` /
  `events.csv` (cache hits and repeated writes do not count as hub calls).
- **Static charge** (`RobotCharge`, `TileChargeGrid`, `ChargeSim`, `Electrostatics`, `sim esd`):
  each robot is two conductors (frame, electronics) with a Maxwell capacitance matrix, leakage
  integrated implicitly (stable for the 470 ohm strap's sub-microsecond time constant). Charging per
  meter rolled, x factor when sliding, x factor per meter of wheel slip; humidity scales charging
  (e-fold per `esd.charge_humidity_scale_pct`) and leakage (decades per 10% RH). Tile charge sits on
  a 24x24 grid, leaks to the floor and creeps sideways (D = 1 / (rho_s * eps0 * eps_r / t)), and
  induces charge on a robot above it. Discharges bring two conductors to one potential, releasing
  1/2 dV dq. Field charge carries over between matches (competition day). Every coulomb is booked:
  `ChargeSim.Ledger` for this robot and a whole-field balance per match; a test holds both to 1e-9.
- **Wheel slip** in `MecanumDrive` (quasi-static): a wheel whose motor out-pushes traction spins or
  skids to the speed where motor torque = traction limit and draws that current. This lowered the
  example robot's peak drive current from 33 A to 17 A (it was overstated before; motion is
  unchanged because the force was already capped). Slip feeds static charging, which is how current
  draw reaches ESD.
- **Disconnects** (`Disconnects`, `MatchDriver`): one full-physics match gives bus voltage and current
  every 1 ms and every hit (wall rams with restitution, pushes with stalled motors, robot contacts).
  Each mode (Control Hub reboot, Expansion Hub drop, I2C lockup, USB camera drop, Wi-Fi drop) has
  lognormal fragility in discharge energy, impact g, current rise/drop rate; a dip under its reset
  voltage for the hold time always resets it; motor noise ~ I^2 and random rates add Poisson events.
  Exact P(at least one) per match plus a sampled timeline with outages.
- Real numbers used as examples: the REV Resistive Grounding Strap is 470 ohm (REV-31-1269 product
  page); REV specifies 8 V minimum operating input for the hubs (actual reset point unpublished).
  FIRST's ESD guide: sliding wheels charge the frame faster, wheels end up positive and tiles negative,
  ESD on the Control Hub's USB 2.0 port can drop Wi-Fi, I2C ports can be hit through sensor cables.
  Every other ESD/disconnect coefficient is a placeholder until measured (field meter + disconnect
  log, `profile import-disconnects`).
- Profile schema is now version 2 (`disconnect_observations`); older files upgrade on open.
- The `util` package was renamed `utility` (in Android Studio, before this work).

## 2026-10-23 — Sim module: robot physics sims + robot profile database

**Decisions (asked the user):** `Sim` is now a plain JVM desktop module (was an empty Android
app). The game-sim data file is SQLite. The game engine is undecided, so the profile stays
engine-neutral, with JSON/CSV export. The drivetrain is mecanum.

- Build: `Sim/build.gradle.kts` uses `org.jetbrains.kotlin.jvm` (2.4.10, declared in the root
  `build.gradle` next to the Android Kotlin plugin) + `application`, Java/Kotlin target 8 (was 17;
  see the Java 8 note below),
  `org.xerial:sqlite-jdbc:3.50.3.0`. `run` and `test` pass `--enable-native-access=ALL-UNNAMED`
  because sqlite-jdbc loads a native library and JDK 24+ warns otherwise.
- The game is **BIOBUZZ** (FTC 2026-27): POLLEN (2.8 in) and NECTAR (3.6 in) balls are launched into
  the upward-facing HIVE CELL (20 x 14 in opening, 12 in deep). FLOWERS (4 in top opening, 21.5 in up)
  are scored by placing. These numbers are pre-filled in the profile as `game_manual`. Not in the manual
  text, so measure them: the CELL opening's height and tilt, ball masses, and how many balls tip a HIVE.
- **Profile DB** (`Sim/data/robot_profile.db`, tracked): `Catalog.java` lists every entry (181 at first, 359 since the undeterminables)
  (parameters, curves, 2-D surfaces, error distributions, timed actions) plus observation tables
  for real shots and pose checks. It started with only the manual values filled. Each value records
  its source. Priority is measured = game_manual > manual > sim > placeholder, enforced in
  `ProfileDb`. Sim output computed from any placeholder input is saved as placeholder, so example
  numbers can never pass for real data.
- **Physics:**
  - Motors use the linear DC model from datasheet points: R = V/I_stall, Kt = T_stall/(I_stall - I_free),
    Kv from free speed, friction from free current.
  - The battery is Voc - I*R, solved together with every motor load each step. That is what makes speed
    and acceleration fall when current draw sags the bus.
  - Mecanum uses the standard Jacobian, strafe efficiency, a traction cap of mu*N/sqrt(2) per wheel, and
    rolling resistance.
  - The flywheel uses a feedforward + P controller, and each shot takes energy from the wheel.
  - Balls fly by RK4 with drag and Magnus. Scoring openings (`Aperture`) can face any way.
- **Predictions:**
  - `AimSolver` picks hood + speed by maximizing the estimated make chance under the profile's speed and
    angle error sizes. Choosing on speed tolerance alone flipped to flat shots that were very sensitive to
    angle error.
  - `AimSolver.solveTable` builds the whole shooting table at once (dynamic programming over 1 deg hood
    steps, penalising hood jumps) so neighbouring distances use the same arc. Where the best arc really
    switches (> 6 deg), it adds two points 1 mm apart so interpolation never blends a lob with a flat shot.
  - `ShotPredictor` is Monte Carlo over every error distribution, including localization error.
  - `DriveTimePredictor` uses bang-bang moves (full power, then full reverse) with the switch point found
    by bisection.
- **Verified in the container** (javac + the real sqlite-jdbc jar; Gradle cannot run there):
  - 32 JUnit tests pass. They cover the motor datasheet points, vacuum range = v^2/g, mecanum top
    speed/strafe/traction limit, the shot energy balance, DB priorities, imports and export, the
    shooting table's arc consistency, and stale-result clearing.
  - `sim all` with example inputs gives sane numbers: 1.80 m/s top speed vs 1.70 m/s free speed at
    12 V (the example battery is 13.2 V); traction-limited 5.85 m/s^2.
  - The HardwareMonitor import was run on real monitor session files.
  - **Not yet built with Gradle on the PC or fed real robot data.**
- **Model limits** (also in `Sim/README.md`):
  - Wheels never slip, so current while traction-limited is overstated.
  - Bang-bang braking by reversing power draws about twice stall current per motor. Real paths are
    slower; scale by `drive.path_overhead_factor`.
  - Exit speed ratio and energy loss factor must be measured (slow-motion video).
  - Bounce-outs are not modelled.
  - `TeamCode/Sim/` (Adapters/Interfaces) is still empty. Running real OpMode code against the sim is a
    later step.
- **Review fixes (independent review of the first version):**
  - Real shot/pose logs now write `*.measured_*` curves instead of overwriting the sim's curves; both are
    kept so a game sim can prefer real data where it has enough of it.
  - A ball coming up through the underside of the CELL no longer counts as a make.
  - A sim result that can't be produced (NaN, no points) is saved as empty, so stale numbers from an
    older run never survive next to new ones.
  - Make-probability curves run 0.5 m to the field diagonal, with unreachable distances stored as 0.
    `max_range_m` is found by bisection between grid points.
  - Heading error from the localization sim is saved (`localization.heading_error_deg`) and used as aim
    error in the shot Monte Carlo.
  - Catalog sync only runs when `Catalog.java` changes (fingerprint in `meta`); SQLite busy timeout 5 s.
  - `profile clear` works for curves, surfaces, distributions and actions too; `predict shot --battery V`
    also prints the burst make rate on that battery.
- **Java 8 (user request):** Android Studio showed hundreds of errors in Sim because the first
  version used Java 9-17 features. Sim is now plain Java 8 like TeamCode: records became final
  classes (same accessor names, `equals`/`hashCode`/`toString` kept, so the catalog fingerprint is
  unchanged), arrow switches became classic ones, text blocks became concatenated strings, and
  `List.of`/`Path.of`/`Files.readString`/`Stream.toList()`/`HexFormat` were swapped for Java 8 APIs.
  `Rng.gaussian()` now uses the Marsaglia polar method (`SplittableRandom.nextGaussian` is Java 17+),
  so Monte Carlo numbers differ slightly from before for the same seed. Checked with
  `javac --release 8`; the help text, DB schema, catalog and PROFILE.md came out identical.
- Removed the Android template leftovers from `Sim/` (`AndroidManifest.xml`, `res/`, `androidTest/`,
  `proguard-rules.pro`, `ExampleUnitTest.java`); they went to the Windows Recycle Bin.
- `./gradlew :Sim:build` passed on the PC (32 tests).
- Sim performance: about 20 s for `sim all` on 2 cores. The aim solver dominates (about 6000 flights
  per distance); Monte Carlo runs in parallel over distances with per-point seeds, so results don't
  depend on the thread count.

## 2026-10-23 — Hardware monitor web dashboard

- `Utility/Monitoring/MonitorWebServer` registers pages on the Robot Controller's built-in web
  server (the one serving OnBotJava/Blocks) via `@WebHandlerRegistrar`, like FTC Dashboard.
  No extra app, module or run configuration. Open `http://192.168.43.1:8080/hwmonitor`
  (Control Hub) or `http://192.168.49.1:8080/hwmonitor` (phone RC) on the robot's Wi-Fi.
- The page is one self-contained file, `TeamCode/src/main/assets/hwmonitor/index.html`
  (no CDN: the robot's Wi-Fi has no internet). Opened straight from disk it switches to
  local mode: "Open folder…" on a copy from `adb pull /sdcard/FIRST/data/HardwareMonitor`.
- Tabs: Overview (KPIs + automatic findings), Timeline (system.csv, synced drag-zoom),
  Motors, Devices, Events (every read/write: rates, latency scatter + histogram, slowest
  calls), Tables (every number, sortable/filterable, CSV/JSON export), Compare (sessions).
- A recording session updates live every 2 s: the page polls `/api/live` and appends to the
  CSVs from a byte offset (`X-Next-Offset`), so nothing is re-downloaded.
- API: `GET /hwmonitor/api/sessions`, `GET /hwmonitor/api/file?session=&name=&offset=`,
  `GET /hwmonitor/api/live`, `POST /hwmonitor/api/delete?session=`, `POST /hwmonitor/api/clear`.
  File names are whitelisted and session ids validated (no path traversal). The recording
  session cannot be deleted.
- Verified in the container: real OpenRC `NanoHTTPD` serving `MonitorWebServer`, simulated
  sessions (incl. one live), driven by headless Chromium — all tabs, sort/filter/export,
  live updates, delete/clear, file:// mode; no console errors. **Not yet run on the robot.**
- If the page ever 404s on the robot, check the RC log for "HardwareMonitor dashboard
  available" — that line means the handlers registered.

## 2026-10-23 — Hardware monitor + Monitored* hardware wrappers

New code (26 files):
- `Utility/Hardware/` — drop-in wrappers: `MonitoredDcMotor`, `MonitoredDcMotorEx`,
  `MonitoredServo`, `MonitoredCRServo`, `MonitoredIMU`, `MonitoredDistanceSensor`,
  `MonitoredColorSensor`, `MonitoredTouchSensor`, `MonitoredDigitalChannel`,
  `MonitoredAnalogInput`, `MonitoredVoltageSensor`; plus `DeviceStats`, `DeviceTracker`,
  `HwOp`, `CacheSlot`, `MonitoredDevice`.
- `Utility/Monitoring/` — `HardwareMonitor` (singleton), `MonitorStore` (database),
  `MonitorOpModeHook` (lifecycle), `MotorElectricalModel`, `RunningStats`, `Histogram`,
  `EventBuffer`.
- `Utility/opmodes/` — `HardwareMonitorViewer`, `HardwareMonitorClear`,
  `HardwareMonitorExample` (`@Disabled`; device names must be edited before use).
- SDK 12.0 added `PwmControl.setPulseWidth(us)` / `getPulseWidth()`. `MonitoredServo` and
  `MonitoredCRServo` pass them through and track them like `setPosition`/`setPower`
  (repeated width = redundant write; on a CR servo it also clears the cached power).

### Read caching
- Constructor boolean (`new MonitoredDcMotorEx(hardwareMap, "lift", true)`) or
  `setCachingReads()` at runtime.
- A cached value is valid until the next `HardwareMonitor.get().update()` (one "cycle"), and
  never longer than `CONFIG.cacheMaxAgeMs` (50 ms) — the age limit is a safety net for code
  that forgets `update()`.
- Writes invalidate only the readings they can change (`setPower` → power + busy;
  `setMode`/`setDirection`/`setMotorType` → everything; PIDF → nothing). A read after a
  write in the same loop therefore always sees the new state.
- Current is cached in amps and distance in mm, so one transaction serves every unit.
  `fromMm` preserves `DistanceSensor.distanceOutOfRange`.
- Complements REV bulk caching rather than replacing it: bulk caching makes encoder,
  velocity, digital and analog reads cheap; IMU, color, distance, current and voltage reads
  are separate transactions that only this cache helps. `CONFIG.bulkCachingMode = MANUAL`
  makes the monitor set hubs to MANUAL and clear them in `update()`.

### What is measured, and what it costs
- Every wrapped call: count, cache hit / redundant write, latency (`System.nanoTime`),
  recent (1 s) and average frequency, first/last time, last 256 events in memory, and
  every event in `events.csv`.
- Counting is a few atomic increments: well under 1 µs per call, no allocation.
- The monitor's own sampling (battery, 6 metrics per hub, motor current + velocity) is
  limited to `CONFIG.maxSampleReadsPerUpdate` = **1 hardware read per `update()`**,
  most-overdue first, and reuses any value your code already read through a wrapper.
  Expect roughly +1–2 ms on about a quarter of loops; set it to 0 for zero sampling overhead.
  The cost is reported as `monitor.overheadMsPerLoop` in every summary.
- All file I/O runs on a low-priority background thread every 250 ms. `events.csv` stops at
  64 MB per session (`CONFIG.maxEventLogBytes`) so long practices cannot fill storage.

### Back-EMF
REV hubs cannot measure it, so it is estimated (`MotorElectricalModel`):
1. **From velocity** (primary, always on): `E = 12 V × velocity / free speed`, using
   `getMaxRPM()` and `getTicksPerRev()` from the motor type **in the robot configuration**.
   If the configured motor type is wrong, back-EMF is wrong by the same ratio.
2. **From current** (only after `motor.setWindingResistance(ohms)`): `E = duty×V − I·R`.
   Not reported at |power| < 0.02 or in velocity mode, where the duty cycle is unknown.
`bemfToBattery` near 1.0 means the motor has run out of voltage headroom.

### Sessions and the lifecycle hook
- `MonitorOpModeHook` registers through `@OnCreateEventLoop` and `OpModeManagerImpl`, the
  same mechanism FTC Dashboard uses. It opens a session when the first `Monitored*` device
  is created during INIT and saves it at stop — even after a crash or a Driver Station stop.
- The default `$Stop$Robot$` OpMode and OpModes that touch no monitored hardware (the
  viewer and clear OpModes included) never create a session.
- If the hook is not active (summary shows `"lifecycleHook": false`), call
  `HardwareMonitor.start(this)` first in init and `HardwareMonitor.get().stop()` at the end.
- `summary.json` is rewritten every 5 s and written atomically, so a power loss leaves at
  most 5 s of summary missing. A session without an index row shows as `*` (incomplete).

### Verification status
- Compiled with `javac --release 8` against stub SDK classes whose signatures were checked
  against the RobotCore/Hardware **12.0.0** javadocs and OpenRC sources.
- Exercised end-to-end in a simulation (fake motor/IMU/servo/hubs with realistic latencies;
  init → start → 400 loops → stop; viewer and clear OpModes driven by scripted gamepad):
  32/32 checks passed, including cache-hit counts, redundant writes, event-log
  completeness, energy integration, and back-EMF within 1% of the analytic value.
- **Not yet run on the real robot or built with Gradle.** First real build is the check.

### Known limits
- Not wrapped: goBILDA Pinpoint, SparkFun OTOS, Limelight, webcams. Their timing still shows
  up as loop time, just not attributed to a device.
- No write caching: redundant writes are *counted* (`redundantWrites`) but still sent. If
  that number is large for a device, write caching for it is an easy win.
- Servo `getPosition()` returns the last commanded position (servos have no feedback).
- Storage is under `/sdcard/FIRST/data`. With `targetSdk 36` on a phone Robot Controller
  running Android 11+, writes there may be refused (scoped storage). Failures are logged and
  reported as `monitor.lastWriteError` and never crash the OpMode; the Control Hub (Android
  7) is unaffected.

## 2026-10-22 (evening) — first real builds: manifest, Pedro 3, Kotlin 2.4.10

These supersede parts of the earlier entry below; where they disagree, this wins.

### Build failure 1 — `processDebugManifest` (`android:exported`)

`./gradlew clean :TeamCode:assembleDebug` failed in
`:FtcRobotController:processDebugManifest`: *"android:exported needs to be explicitly
specified … Apps targeting Android 12 and higher …"*. This is a direct consequence of
`targetSdk 36` (anything ≥ 31). The stock FTC manifest was written for `targetSdk 28`.

Fix: added `android:exported="true"` to the two activities with intent-filters in
`FtcRobotController/src/main/AndroidManifest.xml`:
- `PermissionValidatorWrapper` — LAUNCHER/MAIN, must be exported to be launchable.
- `FtcRobotControllerActivity` — `USB_DEVICE_ATTACHED`, must be exported to receive it.

(FTC had already set it on the `RunOnBoot` receiver.) **This is an edit to vendor
code** — an FTC SDK update will overwrite the manifest and the build will fail the same
way until it's re-applied.

### Build failure 2 — `compileDebugKotlin` (stdlib 2.4.10 vs compiler 2.2)

With the Kotlin plugin at 2.2.20, compilation failed: *"The binary version of its
metadata is 2.4.0, expected version is 2.2.0"*, cascading into `Unresolved reference
'ArrayList' / 'sin' / 'PI'` across `Systems/FIArm/*.kt`.

Root cause chain: `com.pedropathing:tuning:1.0.1` → `dev.frozenmilk.sinister:Sloth:0.3.2`
(runtime) → `kotlin-stdlib:2.4.10`. AGP aligns compile and runtime classpaths, so 2.4.10
becomes the compile stdlib too. A Kotlin compiler reads metadata at most one minor
version ahead (2.2 → 2.3), so 2.2.x can never compile against it.

Fix: Kotlin plugin **and** declared stdlib → **2.4.10**. KGP 2.4.10 supports Gradle
7.6.3–9.5.0 and AGP 8.5.2–9.1.0, covering this project's Gradle 9.1.0 + AGP 8.13.2.
(Pedro's own migration notes call the 2.4 metadata "lint-only noise" — true for
Java-only TeamCode, false once TeamCode contains `.kt` sources.)

### Pedro Pathing 2 → 3

`com.pedropathing:ftc` was **retired after 2.1.2**. Pedro 3 is `revhub` (pulls `core`)
+ `tuning`. The build had `ftc:2.1.2` *and* `revhub:3.0.2`, so Gradle resolved
`core` to 3.0.2 under the 2.x `ftc` artifact. Removed `ftc:2.1.2`.
Also converted the dairy.foundation repo line to `url = '…'` (Gradle 9 deprecation).

### Why AGP stays at 8.13.2 (not 8.7.0)

The build runs on **JDK 25**. Java 25 needs **Gradle ≥ 9.1.0** (Gradle 8.9 caps at
Java 22). AGP 8.7.0's min/default Gradle is 8.9 and it predates Gradle 9, and it was
only tested to `compileSdk 35`. The FTC-stock stack (Gradle 8.9 + AGP 8.7.0 + Kotlin
2.2.20) is only viable if the Gradle JDK is switched to 17 or 21 — *and* it would
still need Kotlin ≥ 2.3 because of Sloth's stdlib 2.4.10.

## 2026-10-22 — SDK 36 bump, new deps, Kotlin, Gradle 9 cleanup

### SDK versions → 36

`compileSdk` and `targetSdk` are now **36** in all three places that set them:
- `build.common.gradle` (feeds `TeamCode` via `apply from`)
- `FtcRobotController/build.gradle`
- `Sim/build.gradle.kts`

All three had to move together because they were inconsistent (`compileSdk 30` /
`targetSdk 28` in the FTC modules, `30`/`30` in `Sim`) and **`targetSdk` may never
exceed `compileSdk`**. Raising only `targetSdk` to 36 would have failed outright.

While touching those lines they were also converted from the deprecated
`compileSdkVersion` / `minSdkVersion` / `targetSdkVersion` method form to the
`compileSdk = ` / `minSdk = ` / `targetSdk = ` property form (AGP 8's documented
form, and the only one that survives into AGP 9).

> **Control Hub caveat:** FTC historically kept `targetSdk 28` *on purpose*, because
> the Control Hub runs an older Android. Raising `targetSdk` to 36 opts the RC app
> into newer runtime behaviors (runtime permissions, background execution limits,
> scoped storage). It compiles and packages fine, but if odd permission or
> background-behavior problems show up on the Control Hub, **this is the first
> suspect**. The fix is to lower `targetSdk` back toward 28 — `compileSdk` can stay
> at 36 independently.

### Kotlin added — and why the version was 2.3.21 *(superseded: now 2.4.10, see above)*

`org.jetbrains.kotlin.android` **2.3.21** is declared `apply false` in the root
`build.gradle` and applied in `TeamCode/build.gradle` and `Sim/build.gradle.kts`.
`kotlin-stdlib:2.3.21` is in the shared dependencies file.

The version is **not** arbitrary. The Kotlin Gradle plugin has a hard
compatibility matrix against Gradle and AGP, and this project runs **Gradle 9.1.0 +
AGP 8.13.2**:

| Kotlin plugin | Supported Gradle | Supported AGP |
|---|---|---|
| 2.1.0–2.1.10 | 7.6.3 – 8.10 | 7.3.1 – 8.7.2 |
| 2.1.20–2.1.21 | 7.6.3 – 8.12.1 | 7.3.1 – 8.7.2 |
| 2.2.x | 7.6.3 – 8.14 | 7.3.1 – 8.11.1 |
| **2.3.20–2.3.21** | **7.6.3 – 9.3.0** | **8.2.2 – 9.0.0** |
| 2.4.20–2.4.21 | 7.6.3 – 9.7.0 | 8.5.2 – 9.3.1 |

Anything in the 2.1.x/2.2.x range is **below** this project's Gradle version, so
2.3.21 is the lowest version that fully supports Gradle 9.1.0 *and* AGP 8.13.2.
If you upgrade Gradle or AGP, re-check this table first.

Note that Pedro Pathing requests `kotlin-stdlib:2.1.20` transitively; the explicit
`2.3.21` declaration wins and keeps the compiler and stdlib on the same version
(a newer stdlib than compiler produces a noisy warning).

`jvmTarget` is set to `JVM_1_8` in both modules via the modern
`kotlin { compilerOptions { … } }` DSL (the old `kotlinOptions` block is
deprecated). This must stay aligned with the Java 8 `compileOptions` — a
Java/Kotlin JVM-target mismatch is a **hard build error**, not a warning.

### New dependencies

In `build.dependencies.gradle`, which is applied by both `FtcRobotController` and
`TeamCode`:

- **FTC Dashboard** is now `com.acmerobotics.slothboard:dashboard:0.3.2+0.6.0` from
  the Dairy repo. A stock `dashboard:0.5.1` had been added to `TeamCode/build.gradle`;
  with Sloth on the classpath its Enable/Disable OpMode was missing and `@Config` edits
  had no effect, because Sloth runs TeamCode from its own classloader. The slothboard
  version prefix must equal the Sloth version (`tuning` 1.0.1 pulls Sloth 0.3.2).
  *(historical)* It was originally `com.acmerobotics.dashboard:dashboard:0.6.0`, from
  `https://maven.brott.dev/` (that repo was added here; it 302-redirects to Azure
  blob storage, which Gradle follows fine). Declared with
  `exclude group: 'org.firstinspires.ftc'` because **its POM depends on the FTC SDK
  at 10.0.0** while this project pins 12.0.0. Without the exclusion you get two
  versions of RobotCore/Hardware/RobotServer/FtcCommon competing. All four are
  already declared here, so excluding the group loses nothing.
- *(superseded: Pedro 3 uses revhub + tuning, see above)* **Pedro Pathing** `com.pedropathing:ftc:2.1.2`, now on **Maven Central** — no
  custom repository needed (older guides point at JitPack; that's out of date).
  Its only dependencies are `com.pedropathing:core:2.1.2` and `kotlin-stdlib`. It
  does **not** bundle the FTC SDK or Dashboard, so it needs no exclusions.
- **Apache Commons Math** `org.apache.commons:commons-math3:3.6.1`, also added to
  `Sim` so sim and robot code share the same geometry/linear-algebra library.

### Gradle 9 deprecation cleanup

The project is on **Gradle 9.1.0**, which removed Groovy *space-assignment*
(`propName value`) for Gradle-generated properties — scheduled to become an error
in Gradle 10. The build's own problems report listed 10 warnings; 4 were in these
files and are now fixed with `=`:

| Where | Was | Now |
|---|---|---|
| `build.common.gradle` `defaultConfig` | `signingConfig signingConfigs.debug` | `signingConfig = …` |
| `build.common.gradle` `buildTypes.release` | `signingConfig signingConfigs.release` | `signingConfig = …` |
| `build.common.gradle` | `ndkVersion '21.3.6528147'` | `ndkVersion = '…'` |
| `TeamCode/build.gradle` | `jniLibs.useLegacyPackaging true` | `jniLibs.useLegacyPackaging = true` |

The other 6 warnings are **inside AGP itself** (`com.android.internal.library` /
`…internal.application` declaring `lint-gradle` and `aapt2` with multi-string
notation). They are not fixable from this repo — they go away with a future AGP.
Don't chase them.

Deliberately left alone: `keyAlias`, `keyPassword`, `storeFile`, `storePassword`,
`applicationId`, `versionCode`, `versionName`, `pickFirst`, `abiFilters`,
`debuggable`, `jniDebuggable`. These are genuine AGP DSL *methods*, not
Gradle-generated properties, so the space-assignment removal doesn't apply — the
problems report confirms it never flagged them.

### Other

- `gradle.properties`: raised `org.gradle.jvmargs` from `-Xmx1024M` to `-Xmx4096m`.
  1 GB is too small for Kotlin compilation once Pedro Pathing, Dashboard and
  commons-math are on the classpath, and tends to fail with "Java heap space".

## Standing notes / gotchas

- **`FtcRobotController` is vendor code.** It is replaced wholesale on SDK
  upgrades. Never put team logic there — it lives in `TeamCode`. Note that
  `build.common.gradle` is also upstream-owned, so the edits above will need
  re-applying after an FTC SDK bump.
- **Two application modules.** Both `TeamCode` (`com.qualcomm.ftcrobotcontroller`)
  and `Sim` (`org.athletech.sim`) are `com.android.application`. They build
  independent APKs; only `TeamCode` goes on the robot.
- **`Sim` uses the Kotlin Gradle DSL** (`build.gradle.kts`) with the newer
  `compileSdk { version = release(36) }` block; the FTC modules use the Groovy DSL
  with `compileSdk = 36`. Same result, different syntax — don't "fix" one to match
  the other.
- **`TeamCode/Sim/` is not the `Sim` module.** The `Sim` package inside `TeamCode`
  (`Adapters/`, `Interfaces/`) bridges robot code to the standalone `Sim`
  simulation app. Keep that boundary clean so robot code never hard-depends on the
  simulator.

## TODO / open questions

- Confirm the Pedro Pathing **2.x** follower/localizer API matches whatever lands
  in `Constants/` and `Systems/` — 2.x changed APIs relative to 1.x.
- `TeamCode` is currently near-empty scaffolding: every package exists but only
  `Utility/MathUtil.java` (a stub) has a file in it. The `Sim` module's packages
  (`physics/`, `field/`, `visualization/`, …) are likewise empty.
- Decide whether `Sim` should depend on shared robot interfaces directly or stay
  fully decoupled behind `TeamCode/Sim/Adapters`.
- `ndkVersion` is pinned to the old `21.3.6528147`. It's the FTC default and there
  is no native code in this repo, but it must be installed locally or the build
  will ask for it.
