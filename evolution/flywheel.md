# Flywheel knowledge

learned-through: 2026-12-12
sources: logs/RobotLog (through 20280612-032421), logs/FlywheelAgent, tuning-data/flywheel-fit, tuning-data/sht-sessions, logs/ShooterHyperTuning, tuning-data/video-reviews, tuning-data/shot-experiments

DN = DEV_NOTES entry of that date. Old robot (geeg) logs: 2028-05-xx robot clock; sudoxE: 2028-06-09 on.

## Versions
- 10-21 ADRC/ESO + hood (sim-only, hood gone 11-04). 10-31 kv/ks sweep. 11-04 voltage filter: PIDVS ÷ filtered battery once.
- 11-05 velocity filter; control on hub `getVelocity()`; ShotGate as speed band. 11-07 ShotSolver (moving shots), fitted distance model.
- 11-14 FlywheelObserver, FeedGate, aim at top-middle of CELL, SHT v2 (paired ABBA trials), table −8 (after a wrong −23).
- 12-01..06 sudoxE V2 design (branch `v2shooter`): 2× 6000 rpm, 2:1 belts, backspin/drag flight, contact acceleration.
- 12-08 `main` back to v1 (`6b43323`, one motor), observer ON, FeedGate SHT-only; 12-10 v2's contact observer + BallFlight ported.
- 12-10 Autotuner: FEED stage (fastest intake-while-shooting, F15); grounded (LEVEL by counts, TUNE past noise, F18-F21).
- 12-11 `FlywheelEncoderCheck`: a dead reading runs feedforward only, never blind full power (F28).
- 12-11 table from geeg's by ball flight (F31): 33-72 in, cubic; `distanceFor` picks the shot's side of the dip.
- 12-12 Autotuner: mode pick (wheel only / full), HOLDS feedforward stage, volts shake in TUNE (F36).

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
  shows. A gate can only stop them by shutting after each ball and waiting for its dip (F41); past that it's the wheel (F12).
- **F7** [measured] Old-robot plant: accel 153/V, coast 0.40 V, kv 0.00467 (code 165/0.70/0.00475 only 4% worse, kept).
- **F8** [measured] Battery 12.9 -> 11.5 V a session, dips 1.6 V (3.2 worst); loops ~30-34 ms (p95 42). **F9** shake 13.2 RMS @ 1.7 Hz.
- **F10** [assumed] Launch angle 72° is a fit (68-76° fit nearly as well). **F12** [sim] heavier wheel / 2nd motor beats any gain (13.7% -> 8.0%).
- **F11** [measured] Misses come from ball-to-ball scatter (~14 ticks/s the wheel can't see), not the mean: mean knobs don't cut them.
- **F14** [measured, sudoxE, first data] v1 code on WIPTest PID (target 1450): holds 1440-1460 at ~0.57 power (~7.1 V), matching
  kv 0.00475 + ks 0.42 (7.3 V): the feedforward still fits. Spin-up ~9 A peak, overshoot to ~1500. HardwareMonitor 2028-06-09 WIPTest.
- **F15** [measured, sudoxE] Autotuner 2028-06-10 01:10 (46 bursts, 4 balls, full intake): balls back to back make ONE dip,
  -170..-230, ~0.5 s to recover, motor at full power 95-100% of it; observer sees 2-3 contacts; no gain/push/lift changed the sag.
  Out of power: only target, slower feed or more motor/inertia help. First ball ~0.30 s after open, 4 within 0.15-0.2 s. -> FEED.
- **F16** [measured, sudoxE] Wheel: accel 120/V (old 165), kv 0.0046, ks 0.21 V, coast 1.15 V, fitted lag ~0 (two fits: 0.000,
  0.005; old robot 0.035); ball drop ~110-150 (old 70). Gains it kept: kp_far 0.112, kp_close 0.101, kd 0.00039.
- **F19-21** contacts < 0.12 s merge; step noise 6-30%; per-review reacting won nothing. **F18** [measured] Per-burst human verdicts on bunched balls are noise: same wheel trace, opposite verdicts; self-review agreed
  11/45. Only the target level predicted them (GOOD 2/19 at 1467, 12/26 at 1489). Judge outcomes in blocks, by counts.

- **F22** [measured + Pranav] A 3rd SWYFT wheel (2 -> 3) made shots "dime" (12-10): F12 (inertia beats gains) held on the robot;
  the PIDVS integral + observer load absorbed it with no retune (20:58: model fits holding within 5%).
- **F23** [measured] Steady holds can't measure inertia (same wheel fit 145 vs 244 /V); spin-up per volt differs by power (121-129
  vs 150-159). Only IDENTIFY's open-loop steps or a coast-down do: after a wheel change re-run IDENTIFY/FEED/LEVEL + `flywheel_fit`.
- **F24** [measured] The wheel can't count balls: a 3-wheel ball (~71) splits over two 50 ms readings (-30, -41: neither past 45);
  22:01 all 4 in, observer 3/3/3 (`FlywheelContactReplayTest`). No threshold counted 4,4,4 without 5+ in 15-38 of 46 two-wheel
  bursts. FEED judges by the person's count. 3-wheel tuning adopted (REALITY), by eye: dimes.
- **F37** [measured, Flywheel Autotuner wheel-only 20280612-054720] HOLDS: 4 holds on one line (0.06 V rms): kv 0.00450, ks 0.00 (was 0.61).
  IDENTIFY accel 91/V, coast 1.01, lag 0; flywheel_fit on today's runs: 106/V, kv 0.00438, main within 1%. TUNE kept every gain (noise 0.25);
  volts shake 0.67 V. Applied. The Sim's flywheel world is still geeg's (video tests); a sudoxE burst world is not built yet.
- **F36** [measured, BlueTeleOp 2028-06-12 03:24] "Terrible": (1) later balls 50-110 slow, power pinned at 1.0 while recovering (F15),
  the gate lets the next ball go at ~-65; (2) hold shake: P chases the hub's 20 ticks/s steps, power 0.54-0.84 at a steady 1510;
  (3) ks 0.61 (Autotuner 06-10 22:01) ~0.75 V high: observer load -0.7..-0.85 V all match; holds imply ks ~-0.1..-0.3 at kv 0.00466;
  (4) battery 8-9 V for 18 s, < 7 V 3 s. Autotuner now: HOLDS (feedforward fit) + volts shake in TUNE + wheel-only mode. Robot: unverified.
- **F35** [measured, 6 TeleOps + 1 auto 2028-06-12] Full-speed feed: ball 1 -13, balls 2-3 -57/-66 ticks/s (0.15 s apart, wheel saturated
  recovering). "Last ball too low" = this. Feed gate on everywhere but the preload (holds a ball till the wheel is in the window). Robot: unverified.
- **F34** [Pranav, autos 2028-06-11] Feed 860 left the last ball in: back to 2300 (= intaking) everywhere; F30's slow later balls came back (F35).
- **F30** [Pranav + logs 00:25-01:12] "First high, last low" at feed 2300 (later balls -50..-106): feed -> 860 (1294 gave ~0.2 s
  gaps, ~0.3 needed), table -30 (the +39 LEVEL was on bunched balls). FEED and the Interpolation Tuner decide the real values.
- **F28** [measured] The READING dies, not the wheel: 23:45 at 130.53 s 1500 -> exactly 0 in one 40 ms reading (coast ~100/s^2,
  current unchanged), then full power blind for 50 s; also 2028-05-12 22:01. Battery 8.9 V; cable/port. Guard replayed on 151 runs.
- **F27** [measured, 23:25 + 22:01] "First ball high, last low" = F15 on 3 wheels (balls 0.12-0.2 s apart, recovery needs ~0.3 s);
  the intake does slow (1294 -> ~0.55 power) but 1294 wasn't enough. WIPTest's target is fixed (1489 at every distance).
- **F26** [measured] WIPTest 2028-06-10 23:00 ("worst flywheel"): held +0.6 mean, 13.3 RMS while powered; the battery was 10.4 V
  median under ~10 A, dips to 8 V, 4.7 V at 390+ s (wheel fell up to 629). Supply, not control (MISTAKES M8).
- **F25** [measured, 3 wheels] 22:01: 209 s hold at 1450, mean ~0, raw RMS 12-14 (hub's 20-tick steps); 250 step in ~0.6 s, peak
  <= +40. ks 0.61 too high: observer load sits at -0.4 V all session (net ~0.2 V), restarting at 0 each OpMode. (TUNE adds +100 at 1.8 s.)
- **F31** [CAD + Pranav + geeg data] sudoxE has geeg's undershooter flat on a turret plate 1.93 in lower (6.09 vs 8.02 in): every
  exit point 1.93 in lower. Speed vs distance bottoms out where the ball's peak just reaches the aim height (~42 in) and climbs
  closer (the ball enters rising). Geeg's flat 36-42 in table and its video (scored balls flat vs distance) fit 68-72 deg; only
  <= 70 deg explains Pranav's "close short, far good" on sudoxE. Flight alone predicted the far end within 5 ticks/s of the hand
  tuning. Table: docs/FLYWHEEL_TABLE.md (±42 at 33 in, ≤7 from 39-60). Physics: transfers; the numbers are this mount's.
- **F32** [measured, 2 signals] 12-11 shots before the first relocalization log START_POSE distances (102-105 in), turret held home
  (174809/174935/181944, relocalized 30.7/27.0/22.3 s): not far shots. After: 25-40 in 13%, 40-50 47%, 50-60 31%, 60-70 9%.
- **F33** [CAD] The undershooter spins the ball forward (topspin, Magnus down); `BallFlight` models backspin (lift up) and only the
  coming-down crossing, so `SHOT_*` stay 72 / 48.58 until it does both (fitted 69 / 54.69). SOTM off: matches don't use it.

- **F38** [measured, 550 gaps] Balls come 0.14-0.19 s apart at any intake speed 900-2400, so slowing the intake doesn't space them; recovery needs ~0.3 s.
- **F39** [sim, measured wheel + feed] Old gate misses 19.8% of 4-ball bursts on sudoxE (accel 100/V; geeg's 165 ~0). SHT barely helps (86/531 vs 107/553).
- **F41** [sim] It judged ball 2 on the average drop before ball 1's dip showed (drops vary 34). Waiting for the dip: 11.6%, 0.28 -> 0.40 s a ball; TeleOp + SHT only (autos: the clock costs more). 2 motors 1:1 + 2x inertia: 1.5% gated, 7.5% not. Robot: unverified.
- **F40** [sim] The Autotuner judged gains on 20 ticks/s reading steps: no gain ever beat the noise. Now a 0.08 s low-pass before judging. Robot: unverified.
## Worked / failed
- Observer: sim misses 11/150 -> 0 (40/150 -> 0 in AGENTS framing), p95 46 -> 9, robust to every model mismatch the logs allow.
  Kept, ON. Robot: unverified.
- FeedGate: 10 V + sags 4-7 -> 1 miss; at 0.17 s only 19% -> 13.5%. First version starved (9.4 s/ball) -> `firstGuard` fix
  (0.42 s/ball, 540/540 out). On in matches since 12-12; waits for the dip in TeleOp since 12-21 (F41).
- ShotGate: contact err −80±54 -> 0±25 but fire rate 9 -> 3 balls/s; can't stop balls past the blocker. Legacy.
- Boost/kick knobs: never kept by SHT, removed 11-14.
- Gain search (kp_close .072->.09 etc.): 19.1% -> 16.0% at 0.17 s, but 7 -> 16 misses in 10,800 on the old ball model:
  gains are model-sensitive; judge on robot.
- Table: −23 cut (assumed exit gain 1) sat under every scoring ball: failed. Trust-bounded re-fit `[1442,1442,1452,1477,1512]`,
  modeled score 0.972 -> 0.989.
## Cost-benefit
- Shot solve ~110 µs/loop desktop (~10× on Control Hub); v2 still-shot table 80 ms desktop at init.
- Each voltage read is a hub transaction (1-2 ms): sample at 20 ms, tau 40 ms.
- FeedGate: accuracy for rate (none 0.20, old 0.28, waiting 0.40 s/ball; sudoxE sim). User wants max feed rate: spacing balls to 0.30 s (0.4% misses) rejected.
## Accuracy & precision
- Old SHT video: ~17 misses / ~95 balls; first balls 8/41 (20%), later balls 5/7 (71%); 2nd balls +21..+42; one −101 short.
- Window at exit gain 0.6: −39/+28 ticks/s (≈110 wide at gain 1). Video only pins the fast edge; old table +5..+15 over it.
- With the 14 ticks/s scatter: still 4-5% misses (gain 0.6-1), 14% (gain 0.4).
- 12-06 review of old logs: hold within 9 ticks/s; spin-up modeled 37 too slow; code's ball drop +16 too big.
## Superseded
- Linear braking -> coast only (F1). 0.30 s / 95±15 balls -> 0.17 s / 70 (F4, F5). Table −23 -> −8; aim CELL middle -> top middle.
- F13 "a line beats curves" (noisy hand points, LOO 16 vs cubic 30) -> F31: the shape comes from flight (dips ~42 in), cubic.
- Gate/boost fixes dips -> can't touch balls past the blocker (F6); waits for the dip (F41). Loop-timed velocity -> overspeed (11-05). 10-21 energy banking: sim only.
- IDENTIFY's ks (0.61) -> HOLDS fit (F36).
## Open questions & next experiments
- 3-wheel flywheel: IDENTIFY accel/V, coast, ball drop, FEED, LEVEL. First: a wheel-only Autotuner run (HOLDS ks, volts shake).
- FEED to the end (971, 728, ...): which feed spaces balls ~0.3 s, what burst time (F27: 1294 wasn't enough)?
- First grounded run: do counted LEVEL blocks center the target in <= 4 blocks? VERIFY rate? How many WIDE (aim, not speed)?
- New table (F31): Interpolation Tuner at ~34, ~42, ~66 in (widest bands); side slow-mo video for the launch angle and spin.
1. sudoxE: one or two motors fitted now? (REALITY.md). 2:1 belts cap the wheel ~3000 rpm: old table speeds unreachable.
2. First sudoxE run: Flywheel Autotuner (all stages) -> `flywheel_fit.py compare` (sim says 2 motors double accel/V
   and old gains oscillate, overshoot 130).
3. Measure exit gain / window width: SHT probe run + video.
4. Is the ~14 ticks/s first-ball scatter real (ball variation) or measurement?
5. On robot: observer lag/accel/coast, FeedGate prediction vs each ball, windows vs video. Launch angle, hood exit, drag/lift.
