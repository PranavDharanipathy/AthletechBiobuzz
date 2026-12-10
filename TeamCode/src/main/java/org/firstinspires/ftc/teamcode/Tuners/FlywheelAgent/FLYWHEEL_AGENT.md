# Flywheel Autotuner + Manual Tuner (v1 flywheel on `main`; the v2 version is on branch `v2shooter`)

## The model (`FlywheelPlant`)
- Wheel: accel = `accel_per_volt` * max(V - kv w - ks sign(w), -`coast_volts`); hub reading `lag` late. Balls: `ball_drop`, `contact_seconds`, `ball_interval`, `first_contact`. Same law as `FlywheelObserver`.
- `FlywheelIdentifier`: fits it from (t, volts sent, raw speed), balls excluded. Lag = the shift that best fits; least squares of accel ~ V, w, 1 under power (accel, kv, ks + load); coast from zero-power samples over 600 ticks/s.
- Stored: `/sdcard/FIRST/data/FlywheelAgent/latest-plant.properties` (last identified) + one `plant.properties` per session. The build pulls sessions into `logs/FlywheelAgent/{agent,human}/`.

## Logs -> observer -> Sim
- On the robot: the Agent Tuner's IDENTIFY fits the wheel and sets the observer's accel/coast/lag live for that session.
- Into the code: `tools/flywheel_agent.py apply --apply` writes `FLYWHEEL_ACCEL_PER_VOLT`, `FLYWHEEL_COAST_VOLTS`, `FLYWHEEL_OBSERVER_LAG`, kv, ks.
- Into the Sim: every robot log (Autotuner, TeleOps; the agent's open-loop steps and coasts count) -> `flywheel_fit.py fit` -> `tuning-data/flywheel-fit/plant.properties` (`FlywheelBursts.Config.fitted`); `compare` shows where each model still misses.

## Flywheel Manual Tuner (`Tuners/FlywheelManualTuner`, the old simple one)
- Dashboard: every PIDVS gain, `VELOCITY`, `SHOOT` (blocker open + feeding), `RUN_INTAKE`, voltage filter, `TUNING_STAGE`. Match load runs turret + FIArm. No session files (the robot log + monitor still record).

## Flywheel Autotuner (`FlywheelAutotuner` + `FlywheelAgentEngine`, pure, Sim-tested)
Does what a person did in the old Human Tuner (set speeds, change gains, fire bursts, judge recovery) plus everything below. You
load balls and press gamepad 1 A (or `READY`) when asked, and review every review burst. Driver Station (monospace): a short
panel (stage, wheel, each ball's speed error, what to do) with the review menu after every burst (a 5-line scrolling
window, ^/v arrows, [n/7] position): DPAD up/down, Y submits; the cursor starts on
what the speeds suggest. X toggles the full details (gains, model, decisions, load, files). Dashboard REVIEW + SUBMIT also works. Logs everything (temporal
log, robot log, `model.*`, `load.*`) and at stop fits the wheel from the whole session (bursts excluded) next to IDENTIFY's fit.
1. IDENTIFY (~12 s): open-loop power steps 0.35/0.6/0.85/0.5/0.7 with coasts, cut over 1.3x the shot speed. Feedforward kv/ks and the observer's accel/coast/lag come from the fit.
2. TUNE: step trials (speed - 250 -> speed -> +100 -> speed) at the lowest and highest `FLYWHEEL_VELOCITIES` (cost = mean). Cost = settle up + 0.5 settle down + 0.3 rise + overshoot/60 + hold rms/10. One knob at a time (kp_far, kp_close, kd, max_p), x1.35 then x1.17, 3 rounds, kept only if 3% better. Which way first comes from the response: overshoot -> kp_close down / kd up; slow rise -> kp_far / max_p up; shaky hold -> kd / kp_close down.
3. BURST TUNE (off by default, `SKIP_BURST_TUNE`; your diagnosed reviews do this job): each burst = load, A, spin until stable, fire `BALLS` (4: a full load, the most a robot may hold), then 1.5 s SETTLE. Burst cost = ball-speed rms / band +
   overshoot after / 60 + settle time + your review (GOOD 0, EVERYTHING_INACCURATE 1, others 0.5): every burst waits for it. kp_close, kd, pre-kick, burst push one at a time, each judged on `BURST_REPEATS` (2) bursts,
   kept only if 10% better; which way first from the burst (first ball hot -> down, last ball sags -> push up, scatter -> kd up).
4. SHOOT: same bursts at the shot speed, logging each ball's speed error (the wheel just before it hit).
5. REVIEW: waits for yours (`AUTO_REVIEW` on = uses its own from the ball speeds after 3 s, for the Sim). Done only after `GOODS_TO_FINISH` (4) GOOD in a
   row (the panel counts them); no burst limit. Only you (or a video) can say a ball on speed flew high or low: its own review moves the controller, never the target offset. Classes (band `BAND`):
   Each review is a symptom, not a score. `BurstEvidence` records what the wheel did (bias before firing, spin overshoot, error at
   the open, sag depth, time past `p_switch`, time with P at `max_p`, time at full power, integral at open/peak/end, overshoot and
   flips after, volts). `FlywheelDiagnosis` lists every cause that fits, strongest first, each with its fix:
   - TOO_HIGH: on speed -> target down; fast -> kv high (bias before), integral holding it up, spin overshoot (kp_far down, kd up),
     burst push/lift/pre-kick too strong, kp_close too hot.
   - TOO_LOW: on speed -> target up; slow -> out of power (no gain helps: says so), kv low, ki_close too weak, sag fixes below.
   - LAST_BALL_TOO_LOW: on speed -> burst lift; slow -> sag past `p_switch` onto the weaker kp_far (kp_far up / p_switch up), P
     clamped at `max_p`, kp_close weak, burst push, integral absent, out of power.
   - FIRST_BALL_TOO_HIGH: spin overshoot, fired too soon (`spin_settle` up), pre-kick, integral wound up (i_switch down); on speed ->
     target down if later balls have room, else "v1 can't aim the first ball alone". FIRST_HIGH_AND_LAST_LOW: both + less kick/more push.
   - EVERYTHING_INACCURATE: wheel steady -> not the flywheel (nothing changed); scattered -> hunting (kd up, kp_close down), windup
     (ki_smash, i_switch down), kp_close too hot or too weak.
   Shares are of the dip; per-ball speeds count only if every loaded ball was seen; sag reviews are judged on dip area. Motor maxed
   -> raise the target. It tries the strongest untried cause and judges it on your next review: GOOD = fixed; same symptom clearly smaller = keep and push
   further; clearly worse = undo, mark failed, next cause; unclear = keep pushing (one burst is noisy), 3 unclear = next cause;
   opposite symptom = half back. Steps scale with how bad the symptom is. The panel shows "Thinking: <cause> -> <change>".
   Sim (`reviewsAreDiagnosedAndFixedUntilFourGood`): gains x0.35, 4 balls 0.22 s apart -> kp_close weak found, pushed 0.025 ->
   0.046 in 3 bursts, 4 GOOD, done in 7 bursts. `FlywheelDiagnosisTest` checks each symptom/evidence -> cause.
- Saves every decision: `agent/<time>/plant.properties`, `result.properties`, `decisions.txt`. Put it in the code: `python -I tools/flywheel_agent.py apply [SESSION] --apply` (gains, feedforward, observer, pre-kick, burst push/lift into FlywheelConstants; offset onto `FLYWHEEL_VELOCITIES`).

## Sim (`FlywheelAgentTest`, real `Flywheel` on the burst-sim wheel)
- Identifies accel/kv/coast within 15/15/40% (true 165/0.00475/0.7 -> 146/0.00475/0.73).
- Bad gains (kp x0.3): cost 1.95 -> 1.43. Two-motor wheel (accel x2): old gains oscillate (overshoot 130, hold 48 rms, cost 9.05); re-identified 284 of 330, tuned to 3.27.
- Reviews from where the ball truly went: a +40 target error reaches GOOD inside the window; a 40-hot first ball on speed is called out, not chased.

## After an Autotuner session: is the PID right? (agents do this)
1. Build with the robot on adb (pulls the robot log + session). `python -I tools/flywheel_fit.py fit RUN` (fits the Sim wheel) and `compare RUN`: code / Sim / agent models flown open-loop on the real volts, bias per regime (spin-up, hold, slow-down, coast, ball) with the likely wrong parameter.
2. Fix the worst-regime model first, re-fit, re-run `FlywheelBurstTest` + `FlywheelAgentTest`: the Sim must reproduce the real session before any controller change is trusted.
3. A new control feature only if the logs show a limit the gains can't reach (SYSTEM_EVOLUTION.md): switchable, sim-tested, then the robot decides.
- 2026-12-06 on the old one-motor logs: hold within 9 ticks/s, spin-up model 37 slow (8 windows), code ball drop too big (+16), Sim's +8. sudoxE (two motors) has no logs yet: every model and gain is the old robot's, so run the Agent Tuner first.
