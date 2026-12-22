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
**Mode first** (gamepad 1, at INIT or after START; nothing spins until picked): **X = wheel only** (IDENTIFY, HOLDS, TUNE, DONE;
no balls, ~4 min; `level_done=false`, `feed_tuned=false`, so apply writes only gains + feedforward + observer) or **Y = full** (all stages).
Full: you load `BALLS` (4) and press gamepad 1 A when asked; after LEVEL/VERIFY bursts you COUNT where the balls went: IN / SHORT /
LONG / WIDE (DPAD up/down row, left/right count, all start at 0, Y once they add up; dashboard `COUNT_*` + `SUBMIT`). X = details.
1. IDENTIFY (~12 s): open-loop power steps with coasts -> kv/ks, observer accel/coast/lag. Re-run after any wheel/inertia change
   (only these steps measure inertia; steady holds can't, evolution F23).
1b. HOLDS (~15 s): closed-loop holds at 4 speeds (table low - 300 .. high + 100); each waits until it sat within 25 for 0.4 s (it
   can't brake: after IDENTIFY it coasts for seconds), averages the volts really sent (power x filtered battery) for 1.2 s, and
   V = ks + kv w is fitted through them (kept if kv > 0, ks -0.5..2 V, < 0.3 V rms). Why: IDENTIFY's fit left ks 0.61, and the
   observer carried -0.75 V of "load" all of every 2028-06-12 match; the TeleOp holds imply ks ~ -0.1..-0.3 at kv 0.00466.
   Result keys `hold_kv`, `hold_ks`, `hold_fit_rms`. Sim: `holdsFitTheFeedforward` (kv 2%, ks 0.12 V from 0.75 V off).
2. TUNE: step trials (speed-250 -> speed -> +100 -> speed) at the table's lowest and highest speed. Cost = settle up + 0.5 settle
   down + 0.3 rise + overshoot/60 + hold rms/10 + 0.5 x volts shake (std of volts sent while holding: P chasing the hub's 20 ticks/s
   steps swung power 0.54-0.84 at a steady 1510 in TeleOp); shake > 0.6 V tries kp_close / kd down first. `volt_jitter` in the result. Trial 1 (from rest) is a warm-up; the baseline runs twice and a knob change
   (kp_far, kp_close, kd, max_p; x1.35 then x1.17) is kept only if it beats the baseline by 3% and 1.5x that noise.
3. FEED (`FEED_TUNE`): the fastest intake-while-shooting whose balls all go IN by your count (WIDE allowed: aim) on 2 bursts
   (from `FEED_VELOCITY`: the kept feed, or 1000 while it's still full speed; a pass goes x1/0.75 faster up to `INTAKE_VELOCITY`, a miss
   x0.75 slower to `FEED_MIN`, then 2 splits. Sim: 806 in 6 counted bursts vs 782 in 9 from full). Not the wheel's ball count: it can't
   separate every ball (3-wheel ball = 3-4 hub steps split over two readings; 2028-06-10 saw 3 of 4, `FlywheelContactReplayTest`).
   A burst ends when the wheel is quiet 1 s after its last dip.
4. LEVEL (`LEVEL_TUNE`): `LEVEL_BURSTS` (2) counted bursts per target. Misses >= 2 and >= 75% one side -> target 18 up (short) or
   down (long), halved on reversal; else centered -> done. WIDE never moves speed. Max 8 blocks.
5. VERIFY: `VERIFY_BURSTS` (3) counted bursts: score rate with an 80% Wilson interval; a quarter WIDE -> "aim, not speed".
- Saves `agent/<time>/` plant, result (`level_done`, `feed_velocity`, `verify_*`, `trial_noise`), decisions. Into the code:
  `python -I tools/flywheel_agent.py apply [SESSION] --apply` (gains, feedforward, observer; offset onto `FLYWHEEL_VELOCITIES` only
  if LEVEL finished; feed into `SHOOT_INTAKE_VELOCITY`). Refuses a session already in CHANGES.md (the offset is relative).

## Grounding: why the old review loop was wrong (2028-06-10, 45 reviewed bursts; DEV_NOTES 12-10)
- Its ball speeds weren't per ball: balls 0.05 s apart, the observer merges contacts < `sameBall` (0.12 s): 2-3 of 4 seen.
- Self-review agreed with the person 11/45. The person's GOOD bursts had deeper measured dips (-119 vs -96); same wheel trace,
  opposite verdicts (34-38). Only the target predicted it: GOOD 2/19 at 1467, 12/26 at 1489.
- It reacted to every review (26 knob trials, 2 target moves), stopped on 4 GOOD in a row (luck at 46%); step trials differ 6-30%.
- So: speed knobs only where the wheel measures them (spaced balls), the target only from counted outcomes in blocks, decisions
  only past measured noise, and a stop rule with a confidence interval. Gone: `FlywheelDiagnosis`, `BurstEvidence`, burst tuning.

## Sim (`FlywheelAgentTest`, real `Flywheel` on the burst-sim wheel; a counting person with miscounts/wide balls)
- Identifies accel/kv/coast within 15/15/40%. Bad gains (kp x0.3) tuned well under the twice-run baseline.
- TUNE judges the error after a 0.08 s low-pass (`tuneError`, 2026-12-21): on the raw reading's 20 ticks/s steps no gain could beat the noise.
- June-10 replay (0.05 s apart, table 40 low): feed 2300 -> 782, target +35, 12/12 in, 18 bursts. Centered + 25% miscounts:
  stays put. 40% wide: speed unmoved, says aim. No counts for 2 min: still waiting.
## After an Autotuner session: is the PID right? (agents do this)
1. Build with the robot on adb (pulls the robot log + session). `python -I tools/flywheel_fit.py fit RUN` (fits the Sim wheel) and `compare RUN`: code / Sim / agent models flown open-loop on the real volts, bias per regime (spin-up, hold, slow-down, coast, ball) with the likely wrong parameter.
2. Fix the worst-regime model first, re-fit, re-run `FlywheelBurstTest` + `FlywheelAgentTest`: the Sim must reproduce the real session before any controller change is trusted.
3. A new control feature only if the logs show a limit the gains can't reach (SYSTEM_EVOLUTION.md): switchable, sim-tested, then the robot decides.
