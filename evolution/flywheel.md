# Flywheel knowledge

learned-through: 2026-12-10
sources: logs/RobotLog, logs/FlywheelAgent, tuning-data/flywheel-fit, tuning-data/sht-sessions, logs/ShooterHyperTuning, tuning-data/video-reviews, tuning-data/shot-experiments

DN = DEV_NOTES entry of that date. Robot data so far is all the OLD robot (logs 2028-05-xx robot clock). sudoxE: none yet.

## Versions
- 10-21 ADRC/ESO + hood design (SHOOTER_DESIGN.md): sim-only, hood removed 11-04; not in today's system.
- 10-31 open-loop sweep fits kv/ks (POLLEN_SHOT_EXPERIMENT.md); first ShotGate removed.
- 11-04 voltage filter + tuner: PIDVS ÷ filtered battery once.
- 11-05 `Encoder` velocity filter (7 Kalman mix); control on hub `getVelocity()` (overspeed fix); ShotGate back as speed band.
- 11-07 ShotSolver (moving shots) + per-ball miss gate; speed from a fitted distance model (line 7.256·d + 925.2), not a lookup.
- 11-14 FlywheelObserver, FeedGate, aim at top-middle of CELL, SHT v2 (paired ABBA trials), table −8 (after a wrong −23).
- 12-01..06 sudoxE V2 design (branch `v2shooter`): 2× 6000 rpm, 2:1 belts, backspin/drag flight, contact acceleration.
- 12-08 `main` back to v1 (`6b43323`, one `shooter` motor), observer ON; FeedGate off in match TeleOps, on in SHT.

## Lessons
- **F1** [measured] The wheel can't be braked: power cut = coast ~100 ticks/s² (linear braking would be ~500). Coast-limited model
  fits better (1-step err 11.7 vs 17.9). Any overshoot lasts ~0.4 s. DN 11-14. Held on: old robot. Physics: transfers.
- **F2** [measured] Overshoot came from the velocity filter lagging and running 20-30 past raw at the end of a recovery; P chased it:
  +30..+55 after every ball; 2nd balls median +21 fast, went long. DN 11-14 log + video.
- **F3** [measured] Hub velocity = 50 ms count read ~35 ms late (fit lag 0.023-0.035 s), steps ~20 ticks/s, updates ~45 ms.
  Transfers (it's the hub, not the wheel).
- **F4** [measured] Ball drop median 70 ticks/s, spread 34; 120-180 drops = two balls at once (guess was 95±15).
- **F5** [measured] Balls: first 0.25 s after the blocker opens, then every 0.17 s (0.12-0.20). Sim had assumed 0.30.
- **F6** [sim] Observer sees a contact 60-85 ms late, so at 0.17 s spacing later balls are past the blocker before the first dip
  shows: no gate can stop them. The fix space is the wheel (inertia/power) or the feed spacing, not gating.
- **F7** [measured] Old-robot plant: accel 153/V, coast 0.40 V, kv 0.00467 (code 165/0.70/0.00475 only 4% worse, kept).
- **F8** [measured] Battery 12.9 -> 11.5 V over a session, dips 1.6 V (3.2 V worst); loops ~30-34 ms (p95 42).
- **F9** [measured] Shake at speed 13.2 ticks/s RMS @ ~1.7 Hz.
- **F10** [assumed] Launch angle 72° is a fit: 68-76° fit nearly as well (flight time ±15%); physics fit says 63.5-66.5°.
- **F11** [measured] Misses come from ball-to-ball scatter, not the average: knobs that move the mean (burst lift, pre-kick, burst
  feed) don't cut misses. First-ball misses imply ~14 ticks/s scatter the wheel can't see.
- **F12** [sim] A heavier wheel / 2nd motor helps more than any gain: 13.7% -> 9.4% (2nd motor) -> 8.0% (+heavier wheel) at
  0.17 s spacing.
- **F14** [measured, sudoxE, first data] v1 code on WIPTest PID (target 1450): holds 1440-1460 at ~0.57 power (~7.1 V), matching
  kv 0.00475 + ks 0.42 (7.3 V): the feedforward still fits. Spin-up ~9 A peak, overshoot to ~1500. HardwareMonitor 2028-06-09 WIPTest.
- **F15** [measured, sudoxE] Flywheel Autotuner 2028-06-10 01:10 (46 bursts, 4 balls, intake at full speed): the balls go in
  nearly back to back and make ONE dip, -170..-230 ticks/s, ~0.5 s to recover, motor at full power 95-100% of the dip. The
  observer splits that into only 2-3 contacts. Sag identical at burst 2 and 46: no gain, burst push (to 1.2) or lift changed it.
  Out of power: only the target (+39 -> GOODs), slower feeding, or more motor/inertia (2-motor design on `v2shooter`) help.
- **F16** [measured, sudoxE] Wheel: accel 120/V (old 165), kv 0.0046, ks 0.21 V, coast 1.15 V, fitted lag ~0 (two fits: 0.000,
  0.005; old robot 0.035); ball drop ~110-150 (old 70). Gains it kept: kp_far 0.112, kp_close 0.101, kd 0.00039.
- **F17** [measured] Burst 31 that session read the wheel at 0 for a moment (error -1489, 2.35 s): brownout, encoder glitch or
  motor cut. Unexplained; watch for repeats.
- **F13** [measured] Distance->speed: straight line beats curves out of sample (LOO 16 vs quad 18, cubic 30). Few points: keep it
  simple.

## Worked / failed
- Observer: sim misses 11/150 -> 0 (40/150 -> 0 in AGENTS framing), p95 46 -> 9, robust to every model mismatch the logs allow.
  Kept, ON. Robot: unverified.
- FeedGate: 10 V + sags 4-7 -> 1 miss; at 0.17 s only 19% -> 13.5%. First version starved (9.4 s/ball) -> `firstGuard` fix
  (0.42 s/ball, 540/540 out). Off in matches (old ShotGate stuttered autos).
- ShotGate: contact err −80±54 -> 0±25 but fire rate 9 -> 3 balls/s; can't stop balls past the blocker. Legacy.
- Boost/kick knobs: never kept by SHT, removed 11-14.
- Gain search (kp_close .072->.09 etc.): 19.1% -> 16.0% at 0.17 s, but 7 -> 16 misses in 10,800 on the old ball model:
  gains are model-sensitive; judge on robot.
- Table: −23 cut (assumed exit gain 1) sat under every scoring ball: failed. Trust-bounded re-fit `[1442,1442,1452,1477,1512]`,
  modeled score 0.972 -> 0.989.
- Contact-speed estimate (v2): per-ball error 6.6 vs 8.8.

## Cost-benefit
- Shot solve ~110 µs/loop desktop (~10× on Control Hub); v2 still-shot table 80 ms desktop at init.
- Each voltage read is a hub transaction (1-2 ms): sample at 20 ms, tau 40 ms.
- FeedGate: accuracy for rate (0.29 -> 0.39 s/ball). User wants max feed rate: spacing balls to 0.30 s (0.4% misses) rejected.

## Accuracy & precision
- Old SHT video: ~17 misses / ~95 balls; first balls 8/41 (20%), later balls 5/7 (71%); 2nd balls +21..+42; one −101 short.
- Window at exit gain 0.6: −39/+28 ticks/s (≈110 wide at gain 1). Video only pins the fast edge; old table +5..+15 over it.
- With the 14 ticks/s scatter: still 4-5% misses (gain 0.6-1), 14% (gain 0.4).
- 12-06 review of old logs: hold within 9 ticks/s; spin-up modeled 37 too slow; code's ball drop +16 too big.

## Superseded
- Loop-timed velocity is fine -> caused overspeed + high shots (11-05).
- Linear braking -> coast only (F1). 0.30 s / 95±15 balls -> 0.17 s / 70 (F4, F5).
- Table −23 -> −8. Aim at CELL middle -> top middle of its rectangle.
- A gate/boost fixes dips -> can't touch balls past the blocker (F6).
- 10-21 "28 ms recovery, energy banking solved" -> sim only, never robot.
- `SHOT_TIMES_OF_FLIGHT` table -> never filled (v1 uses the drag-free arc; v2 the flight model).

## Open questions & next experiments
1. sudoxE: one or two motors fitted now? (REALITY.md). 2:1 belts cap the wheel ~3000 rpm: old table speeds unreachable.
2. First sudoxE run: Flywheel Autotuner (all stages) -> `flywheel_fit.py compare` (sim says 2 motors double accel/V
   and old gains oscillate, overshoot 130).
3. Measure exit gain / window width: SHT probe run + video.
4. Is the ~14 ticks/s first-ball scatter real (ball variation) or measurement?
5. On robot: observer lag/accel/coast, FeedGate prediction vs each ball, windows vs video. Launch angle, hood exit, drag/lift.
