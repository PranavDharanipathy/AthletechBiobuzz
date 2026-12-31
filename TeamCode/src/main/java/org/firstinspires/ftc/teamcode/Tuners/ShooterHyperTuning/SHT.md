# Shooter Hyper Tuner (SHT)

The full RED TeleOp with the feed gate on, tuning flywheel and turret gains while it's played like a match. Protocol for turning findings into new control features: SYSTEM_EVOLUTION.md.

## Ideas
- Holistic: a shot is one chain (trigger, gate, blocker, wheel dip/recovery, turret error, in or out). Tune only inside the whole TeleOp; judge every ball by its weakest link (speed error / window vs turret error / allowed angle); fix what limits the most balls first.
- The robot decides: every change is evidence-first, switchable, sim-tested, then kept only if it wins on the robot.

## Classes
- `ShooterHyperTuner`: the OpMode. Logs loop/events/gains/balls/bursts csv, `findings.md`, a temporal log with `sync` marks every 10 s.
- `HyperTune`: pure brain. `FlywheelTune` (stability: `kd`; shots: `kp_close`; the other shot numbers are logged and applied but `fixed`, never tried), `TurretTune` (hold vs track), `Ledger` (one row per ball and per press).
- `OnlineTuner`: one knob at a time, paired ABBA trials (new/old alternate burst by burst, so battery drift can't fake a win), stops at 1.5 sigma better or not (at most 12 pairs for the shots), noise learned across trials.

## Scoring
- Shots: each ball the observer sees, speed error over that shot's window (1 = edge), later balls weigh more, plus gate holding per ball and overshoot. A press the gate fed nothing counts as a burst at the edge plus the wait.
- Turret: hold (aim still: error, swings, flips, doubled while feeding) and track (aim moving: error) scored apart.

## Sessions
- **Not for a new wheel, belts or table:** the Autotuner and the Shot Tuner are. In the Sim (2026-12-30, 100 sessions of 15 min on seeds not tuned on), balls in after it with the gains it kept:
  - new belts: +3.1 points from the code's gains, +14.7 from a kp_close at 0.3 of it; worn belts: +0.7 and +5.4; at 10 V on worn belts nothing. With the table 10 ticks/s fast on new belts: -0.6.
  - The screen, INIT and `findings.md` say it: under 60 bursts too few to trust, and how small a change it can see (`FlywheelTune.honest`).
- **Why it did nothing before** (+0.2 and +0.9 points): it scores balls with the observer's own speeds, so the observer's numbers judged themselves (lag 0 looked 15-22 better for 0-2 points more balls in);
  the step of kp_close was too small to see through bursts that differ by half; and 7 knobs shared the trials. `burst_lift` wins on the wheel but loses 4-5 points at the CELL if the table is 10 fast. On-robot: not tried.
- `gains.csv` gets a row on every keep: what each knob settled on (`OnlineTuner.kept`), never the value on trial. Format 3 had that in it too, format 4 has observer numbers that judged themselves: `bb tune-loop` takes no flywheel gain from either.
- Resume: newest session with `format.txt` = `FORMAT` (5) and `from.txt` = the wheel and turret runs the code has now (new autotuner results = from the code), except sessions at or before `TunedConstants.TUNE_LOOP_SHT`: those are already in the code (bb tune-loop applied them after a video review), so it starts from the code.
- Probes (`PROBE`): some bursts shoot off the table (`PROBE_OFFSETS`) so a video can measure the window; some miss on purpose.
- After a session: docs/TUNE_LOOP.md (logs + video -> code).
