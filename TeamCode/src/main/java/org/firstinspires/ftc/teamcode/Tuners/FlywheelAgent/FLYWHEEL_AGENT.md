# Flywheel agent + human tuner

## The model (`FlywheelPlant`)
- Wheel: accel = `accel_per_volt` * max(V - kv w - ks sign(w), -`coast_volts`); hub reading `lag` late. Balls: `ball_drop`, `contact_seconds`, `ball_interval`, `first_contact`. Same law as `FlywheelObserver`.
- `FlywheelIdentifier`: fits it from (t, volts sent, raw speed), balls excluded. Lag = the shift that best fits; least squares of accel ~ V, w, 1 under power (accel, kv, ks + load); coast from zero-power samples over 600 ticks/s.
- Stored: `/sdcard/FIRST/data/FlywheelAgent/latest-plant.properties` (last identified) + one `plant.properties` per session. The build pulls sessions into `tuning-data/flywheel-agent/{agent,human}/`.

## Logs -> observer -> Sim
- On the robot: the Agent Tuner's IDENTIFY fits the wheel and sets the observer's accel/coast/lag live for that session.
- Into the code: `tools/flywheel_agent.py apply --apply` writes `FLYWHEEL_ACCEL_PER_VOLT`, `FLYWHEEL_COAST_VOLTS`, `FLYWHEEL_OBSERVER_LAG`, kv, ks.
- Into the Sim: every robot log (Agent / Human Tuner, TeleOps; the agent's open-loop steps and coasts count) -> `flywheel_fit.py fit` -> `tuning-data/flywheel-fit/plant.properties` (`FlywheelBursts.Config.fitted`); `compare` shows where each model still misses.

## Flywheel Human Tuner (you drive it)
- Dashboard: gains, `VELOCITY`, `SHOOT` (blocker open/shut), `RUN_INTAKE`, `INTAKE_VELOCITY`. Match load runs turret + FIArm.
- Logs everything: temporal log (every read/write, every field of the OpMode and Constants, marks for SHOOT open/close, sync marks) + robot log (flywheel, intake, blocker, dropdown, dashboard inputs, `model.predicted/residual/accel`).
- `FlywheelModelCheck`: the stored model's one-loop prediction vs the wheel, rms quiet and in bursts (telemetry).
- At stop it fits the model from the session and saves it (`human/<time>/plant.properties`, `decisions.txt`).

## Flywheel Agent Tuner (`FlywheelAgentEngine`, pure, Sim-tested)
1. IDENTIFY (~12 s): open-loop power steps 0.35/0.6/0.85/0.5/0.7 with coasts, cut over 1.3x the shot speed. Feedforward kv/ks and the observer's accel/coast/lag come from the fit.
2. TUNE: step trials (shot - 250 -> shot -> +100 -> shot). Cost = settle up + 0.5 settle down + 0.3 rise + overshoot/60 + hold rms/10. One knob at a time (kp_far, kp_close, kd, max_p), x1.35 then x1.17, 3 rounds, kept only if 3% better. Which way first comes from the response: overshoot -> kp_close down / kd up; slow rise -> kp_far / max_p up; shaky hold -> kd / kp_close down.
3. SHOOT: load balls, dashboard `READY` -> spins until stable -> opens blocker + intake until `BALLS` contacts -> logs each ball's speed error (what the ball got, acceleration included).
4. REVIEW: dashboard `REVIEW` + `SUBMIT`. It also reviews itself from the speeds (same classes, band `BAND`):
   - TOO_HIGH / TOO_LOW: speeds on target -> target offset; speeds off -> controller (kp_close down / kp_far + burst push up).
   - FIRST_BALL_TOO_HIGH: first ball fast -> less pre-kick; plus first-ball trim down either way (`Flywheel.firstBallTrim`, aim offset until a burst's first contact).
   - LAST_BALL_TOO_LOW: last ball slow -> burst push up; on speed -> burst lift up.
   - FIRST_HIGH_AND_LAST_LOW: half trim down + burst push up.
   - EVERYTHING_INACCURATE: wheel spread > band -> kd up; else "not the flywheel" (balls/hood/aim), nothing changed.
   - GOOD (extra): keep.
   - Offset and trim bisect: the step halves when your review flips, grows 1.25x while it repeats. A gain change you then review the opposite way is half taken back. Disagreements between you and the speeds are written down.
- Saves every decision: `agent/<time>/plant.properties`, `result.properties`, `decisions.txt`. Put it in the code: `python -I tools/flywheel_agent.py apply [SESSION] --apply` (gains, feedforward, observer, pre-kick, burst push/lift, first-ball trim into FlywheelConstants; offset onto `FLYWHEEL_VELOCITIES`).

## Sim (`FlywheelAgentTest`, real `Flywheel` on the burst-sim wheel)
- Identifies accel/kv/coast within 15/15/40% (true 165/0.00475/0.7 -> 146/0.00475/0.73).
- Bad gains (kp x0.3): cost 1.95 -> 1.43. Two-motor wheel (accel x2): old gains oscillate (overshoot 130, hold 48 rms, cost 9.05); re-identified 284 of 330, tuned to 3.27.
- Reviews from where the ball truly went: a +40 target error and a 40-hot first ball both converge to GOOD.
- Limit: each candidate is judged on one trial; paired/repeated trials (like `OnlineTuner`) would cut the noise.

## After a Human Tuner session: is the PID right? (agents do this)
1. Build with the robot on adb (pulls the robot log + session). `python -I tools/flywheel_fit.py fit RUN` (fits the Sim wheel) and `compare RUN`: code / Sim / agent models flown open-loop on the real volts, bias per regime (spin-up, hold, slow-down, coast, ball) with the likely wrong parameter.
2. Fix the worst-regime model first, re-fit, re-run `FlywheelBurstTest` + `FlywheelAgentTest`: the Sim must reproduce the real session before any controller change is trusted.
3. A new control feature only if the logs show a limit the gains can't reach (SYSTEM_EVOLUTION.md): switchable, sim-tested, then the robot decides.
- 2026-12-06 on the old one-motor logs: hold within 9 ticks/s, spin-up model 37 slow (8 windows), code ball drop too big (+16), Sim's +8. sudoxE (two motors) has no logs yet: every model and gain is the old robot's, so run the Agent Tuner first.
