# Shooter Hyper Tuner (SHT)

The full RED TeleOp with the feed gate on, tuning flywheel and turret gains while it's played like a match. Protocol for turning findings into new control features: SYSTEM_EVOLUTION.md.

## Ideas
- Holistic: a shot is one chain (trigger, gate, blocker, wheel dip/recovery, turret error, in or out). Tune only inside the whole TeleOp; judge every ball by its weakest link (speed error / window vs turret error / allowed angle); fix what limits the most balls first.
- The robot decides: every change is evidence-first, switchable, sim-tested, then kept only if it wins on the robot.

## Classes
- `ShooterHyperTuner`: the OpMode. Logs loop/events/gains/balls/bursts csv, `findings.md`, a temporal log with `sync` marks every 10 s.
- `HyperTune`: pure brain. `FlywheelTune` (stability: `kd`, `observer_load_gain`; shots: `kp_close`, `accel_per_volt`, `observer_lag`, `kp_far`, `observer_gain`, `max_p`, `burst_lift`, `burst_feed`), `TurretTune` (hold vs track), `Ledger` (one row per ball and per press).
- `OnlineTuner`: one knob at a time, paired ABBA trials (new/old alternate burst by burst, so battery drift can't fake a win), stops at 1.5 sigma better or not, noise learned across trials.

## Scoring
- Shots: each ball the observer sees, speed error over that shot's window (1 = edge), later balls weigh more, plus gate holding and overshoot. A press the gate fed nothing counts as a burst at the edge plus the wait.
- Turret: hold (aim still: error, swings, flips, doubled while feeding) and track (aim moving: error) scored apart.

## Sessions
- `gains.csv` gets a row on every keep, so its last row = the kept values.
- Resume: newest session with `format.txt` = `FORMAT` (2), except sessions at or before `TunedConstants.TUNE_LOOP_SHT`: those are already in the code (tools/tune_loop.py applied them after a video review), so it starts from the code.
- Probes (`PROBE`): some bursts shoot off the table (`PROBE_OFFSETS`) so a video can measure the window; some miss on purpose.
- After a session: docs/TUNE_LOOP.md (logs + video -> code).
