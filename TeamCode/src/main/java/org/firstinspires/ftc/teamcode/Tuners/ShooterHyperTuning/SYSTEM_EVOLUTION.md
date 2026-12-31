# System evolution: hypertuning that changes the control system, not just its numbers

Knowledge this protocol feeds and is fed by: root `EVOLUTION.md` / `evolution/flywheel.md`, `evolution/turret.md`.

Hypertuning OpModes (the first is **Shooter Hyper Tuner**) tune gains while the robot plays. Numbers only get you so far:
when a knob keeps winning at its bound, or no knob moves the cost at all, the **structure** of the controller is the limit.
This file is how that evidence becomes a new **principle**: a feature added to the control system, or one replaced or
removed. An AI agent (Claude Code, Codex) does that work.

Every hypertuning session can hand the agent a new principle. The agent never acts on a hunch: every change starts from
evidence in the logs, is tried in the sim, and is switchable. The robot then decides whether it stays.

## Holistic tuning (required)

A shot is one chain: trigger press → feed gate → blocker → ball hits the flywheel → speed dips → recovery → turret error
at that instant → the ball goes in or not. Nothing in that chain is tuned alone.

- **Tune in the whole TeleOp.** A hypertuner is the match TeleOp with tuning added, never a bench test of one mechanism.
  The other mechanisms run, the driver drives, and the battery sags, as in a match.
- **Track every link of every shot.** `HyperTune.Ledger` writes one row per ball and one per trigger press:
  - triggers, time from the press, and the gap to the previous ball;
  - the speed error against the shot's window, the dip and the recovery;
  - the turret error against the angle the CELL allows from that distance;
  - pose, robot speed and spin, battery, and the probe offset.
- **Judge each ball by its weakest link.** A ball's score is the larger of:
  - speed error / window;
  - turret error / allowed angle.

  It's predicted in when both are ≤ 1. Every ball also says whether speed or aim limited it.
- **Fix the link that limits the most balls first.** `findings.md` says whether speed or aim limits the shots more.
  An agent works on that part before anything else. A flywheel gain that wins its own cost while balls stay aim-limited
  isn't progress.
- **Every new tuner, knob or principle does the same.** It runs inside the full TeleOp, it adds its link to the ledger,
  and it is judged on the per-ball outcome as well as its own cost.

## The loop

1. **Play.** Run a hypertuning OpMode like a match. Shooter Hyper Tuner is the full RED TeleOp. It writes
   `/sdcard/FIRST/data/ShooterHyperTuning/<time>/`, as described in "What a session leaves" below.
2. **Pull.** Plug in and build. `bb tuning pull` (every build runs it) copies new sessions to `logs/ShooterHyperTuning/<time>/`. Commit
   them: they are the evidence.
3. **Read.** The agent reads the newest `findings.md`, then `balls.csv` and `bursts.csv` (what limited the shots), then the
   windows behind it in `loop.csv` and `events.csv`.
4. **Write the principle** in the register below, with status `proposed`. Write it as one sentence on the mechanism, the
   evidence (session, numbers), and what it predicts will improve.
5. **Build it switchable.**
   - Put it behind a constant (`TurretConstants`, `FlywheelConstants`, `DrivetrainConstants`) defaulting to *off*, or to a
     value that changes nothing.
   - Keep the logic in a pure class the Sim can run.
   - Add a code-in-the-loop test in `go/simtest` that reproduces the evidence, and show the principle fixes it there.
   - Status: `trial`.
6. **Give the hypertuner a knob for it.** That's an `OnlineTuner.Knob`: continuous, or `0..1` with step 1 for an on/off A/B.
   Never a knob that changes what the score is measured with (the observer's lag, gain, model): it judges itself. And its step has to change the score by more than `OnlineTuner.smallest()`.
   If the new principle is a cost, add it to the cost too. Add a hint for its knob in `HyperTune.hint`.
7. **Play again.** The tuner keeps the principle only if it scores better on the robot. Two or more sessions where it's
   kept: status `adopted`, and make it the default. It loses, or its knob never moves the cost: status `removed`. Delete the
   code, the knob and the constant, and keep the register line as a record.

## Rules for agents

- **Evidence first.** Quote the session and the numbers. "It should be better" isn't evidence. A sim run that reproduces
  the robot's symptom is.
- **The sim isn't the robot.**
  - The landing brake lost in the sim because reverse braking was never measured. That's why it goes to the robot as an
    A/B instead of being dropped or forced on.
  - Never tune sim parameters to make a principle win.
- **Match defaults change only with evidence from at least two sessions.** Shooter logic, tuning and constants are the
  user's: changing a default in `FlywheelConstants` or `ShooterConstants` needs the user's OK. New knobs default to "changes
  nothing".
- **Repo rules still hold** (AGENTS.md):
  - Java 8;
  - no per-loop allocation in hot paths;
  - at most one low-priority I/O thread (`CsvLogger`);
  - no hardware calls off the loop thread;
  - no `java.nio.file` (the Control Hub's Android doesn't have it);
  - TeamCode only, never FtcRobotController.
- **Hypertuners stay safe.**
  - Every knob has hard bounds.
  - A trial only keeps a change that beats the baseline by `OnlineTuner.margin`, averaged over `samplesPerTrial` samples.
  - The baseline is measured again every round.
  - Whatever a tuning OpMode changes in shared static constants, it puts back in `stop()`.

## What a session leaves

| File | What |
|---|---|
| `loop.csv` | Every loop. Flywheel: target, speed, power, boost, feeding, balls seen. Turret: target, position, speed, volts, aim rate it was given. Robot: omega, pose, drive hold. The tuners' last costs, then every knob's value. |
| `balls.csv` | One row per ball (`HyperTune.Ledger.BALL_COLUMNS`): the whole chain at that ball, its score and what limited it. |
| `bursts.csv` | One row per trigger press: hold time, press to first ball, balls, predicted in, speed vs aim limited, worst dip, recovery, gate holding. |
| `events.csv` | Every finished trial: `t`, `tuner` (0 flywheel stability, 1 flywheel shots), `knob` (column index into the knob list, in `gains.csv` order), `from`, `to`, `cost`, `baseline_kept` (the baseline, negative when the change was not kept). |
| `gains.csv` | One row each time a change is kept: every knob. The last row is where the next session starts. |
| `findings.md` | The whole-shot summary (speed or aim limiting), each tuner's cost before and after, a knob table, and **principle candidates**: knobs pinned at a bound, and tuners whose knobs can't move their cost. |

## The costs (what "better" means)

- **Flywheel stability.** At speed, not feeding for 0.6 s, inside ±40 ticks/s, scored over 1.5 s windows: RMS error +
  0.5 × RMS loop-to-loop jitter. Knob: `kd`.
- **Flywheel shots.** Per burst, from the first feed until it's back inside ±30 for 0.15 s:
  - |mean speed error at contact| + spread of it, which is what changes the shot;
  - plus 0.5 × mean dip below target;
  - plus 300 × recovery seconds.

  Knobs: `feed_boost_volts`, `shot_kick_volts`, `shot_kick_time`, `kp_far`, `max_p`.

## Adding to the hypertuner

- **A knob:** add an `OnlineTuner.Knob(name, start, min, max, step, minStep)` to the right tuner. Write it into the
  controller in that tuner's `apply()`. Restore it in `ShooterHyperTuner.stop()` if it's a shared static. Add a `hint`
  case in `HyperTune`.
- **A link in the chain:** add its input to `HyperTune.Ledger`, a column to its rows, and its score to the ball's score.
- **A cost term:** add it where the tuner scores (`HyperTune.FlywheelTune.update`). Write down the
  units and weight in "The costs" above.
- **A new hypertuning OpMode** (drive, intake, auto paths): reuse `OnlineTuner` and the `HyperTune` pattern (one OpMode, one brain, one ledger). Write its own folder under
  `/sdcard/FIRST/data/`, and add a pull set in `go/internal/tools/tuningpull/pull.go`.

## Principles register

| # | Principle | Status | Evidence |
|---|---|---|---|
| 1 | **Pose-holding drive**: the sticks move a reference, and the robot is held to it in all 3 axes with a feedforward + PID from an identified model; speed only while slowing; traction-limited reference; leash; relocalization jumps carried over. | adopted (sim) | Sim, 60 N shoves: 17.8 in → 1–2 in, slow drive pushed 18 → 40 in/s → held at 20, twist 16.6° → 2.5°, stop as short as before. `DriveCodeTest`. |
| 5 | **Shot power**: feed boost while the blocker is open, and a kick after a detected ball hit. | trial (0 V, tuned by SHT) | Log: a ball drops 22–78 ticks/s in one loop. Sim: 0.5 V boost tightened exit-speed spread 0.008 → 0.003 m/s, and 1–2 V overspeeds. |

### Not built yet (candidates waiting for evidence)

- **Shot load profile (iterative learning control).** Learn each ball's load as volts vs time from the blocker opening, and
  feed it forward. Trigger: `feed_boost_volts` pinned at its top.
- **Drive hypertuner.** Tune the hold bandwidth and leash in matches, scored on pushes survived and driver stick-to-motion
  error.
