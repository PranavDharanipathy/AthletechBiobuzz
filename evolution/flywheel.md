# Flywheel knowledge

learned-through: 2026-12-29 (Autotuner 20280629-185133, Shot Tuner 20280629-185540, worn belts)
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
- 12-29 new shooter (`shooter` + `shooter2`, 1:2, both FORWARD, both encoders): `FlywheelModel`, wheel tuner MOTORS/STEPS/HOLDS/CHECK, shot tuner. Gains kp_close 10.5/A, kp_far 15.8/A, kd 0.041/A.

## Lessons
- **F1** [superseded by F43] "The wheel can't be braked". Power exactly 0 still only coasts, so overshoot lasts.
  fits better (1-step err 11.7 vs 17.9). Any overshoot lasts ~0.4 s. DN 11-14. Held on: old robot. Physics: transfers.
- **F2** [measured] Overshoot came from the velocity filter lagging and running 20-30 past raw at the end of a recovery; P chased it:
  +30..+55 after every ball; 2nd balls median +21 fast, went long. DN 11-14 log + video.
- **F3** [measured] Hub velocity = 50 ms count read ~35 ms late (fit lag 0.023-0.035 s), steps ~20 ticks/s, updates ~45 ms.
  Transfers (it's the hub, not the wheel).
- **F4** [superseded by F45] Ball drop 70, spread 34.
- **F5** [measured, old] First ball 0.25 s after the blocker opens (new study 0.29); gaps: F45.
- **F6** [sim] Observer sees a contact 60-85 ms late, so at 0.17 s spacing later balls are past the blocker before the first dip
  shows. A gate can only stop them by shutting after each ball and waiting for its dip (F41); past that it's the wheel (F12).
- **F7** [measured] Old-robot plant: accel 153/V, coast 0.40 V, kv 0.00467 (code 165/0.70/0.00475 only 4% worse, kept).
- **F8** [measured] Battery 12.9 -> 11.5 V a session, dips 1.6 V (3.2 worst); loops ~30-34 ms (p95 42). **F9** shake 13.2 RMS @ 1.7 Hz.
- **F10** [measured, new shooter] Hood 59°, exit gain 0.50 (the old 72° was a guess). **F12** [sim] heavier wheel / 2nd motor beats any gain (13.7% -> 8.0%).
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

- **F41** [sim, new wheel, 16 seeds, 4-ball bursts; % outside -39/+28, push share 0/.5/.8] No gate 45/27/22, old gate 28/23/19, wait for dip 17/17/16
  (0.155 / 0.22 / 0.31 s a ball). Same order in 10 worlds. TeleOp + SHT wait, autos keep the old gate. Robot: unverified.
- **F47** [measured, new wheel, 20280629-175318] Drag 5.3 V at 1500 (old wheel ~0.9), mostly linear in speed, wandering +-0.3 V in seconds = ~50 ticks/s: no model foresees 8 s open loop (70 rms), a second ahead with the drag carried is 13-14. Friction needs f0 + f1 r + f2 r^2; judge models a second ahead.
- **F48** [measured replay + sim] Speed from dated counts of both encoders: error 40 -> 9.5 rms on the 17:53 log (5.9 -> 3.5 with the right model). A failed bulk read returns zeros. Sees fewer ball contacts (87 -> 79%).
- **F42** [measured, 7 old runs] Speeds were fitted rounded: today's constants 73 ticks/s rms on their own run (119 over 7). Fitting encoder COUNTS: ~9.
- **F43** [measured] The wheel CAN be braked: any negative power, even -0.003, ~750 ticks/s^2 (full back-EMF) vs 110-160 at 0 or small positive.
  `FLYWHEEL_BRAKE` off; total volts clamp at 0.
- **F44** [measured] Friction drifts ~1 V between days (same 3 wheels, hold at 1450: 7.32 vs 6.34 V); <= 0.25 V within most runs, -0.7 V in one.
- **F45** [measured, 559 balls, feed 860] A ball takes 58 +- 8 ticks/s. They come 0.115 s apart (study, feed 2300), ~14% pairs (inferred from size).
- **F46** [measured + sim] Old gate did little for ball 2 on the robot (-46 with or without; 49 of 199 later balls held): it started expecting
  0.34 s gaps (real 0.115) and judged before ball 1's dip showed. F41's old 19.8 -> 11.6% is void.
## Worked / failed
- Observer: sim misses 11/150 -> 0 (40/150 -> 0 in AGENTS framing), p95 46 -> 9, robust to every model mismatch the logs allow.
  Kept, ON. Robot: unverified.
- FeedGate: old robot sim, 10 V + sags 4-7 -> 1 miss. First version starved (9.4 s/ball) -> `firstGuard` fix. On since 12-12; F41, F46.
  (0.42 s/ball, 540/540 out). On in matches since 12-12; waits for the dip in TeleOp since 12-21 (F41).
- ShotGate: contact err −80±54 -> 0±25 but fire rate 9 -> 3 balls/s; can't stop balls past the blocker. Legacy.
- Gain search (kp_close .072->.09): models disagreed; gains now come from the rule, judged on robot.
  gains are model-sensitive; judge on robot.
- Table: −23 cut (assumed exit gain 1) sat under every scoring ball: failed. Trust-bounded re-fit `[1442,1442,1452,1477,1512]`,
  modeled score 0.972 -> 0.989.
## Cost-benefit
- Shot solve ~110 µs/loop desktop (~10× on Control Hub); v2 still-shot table 80 ms desktop at init.
- Each voltage read is a hub transaction (1-2 ms): sample at 20 ms, tau 40 ms.
- FeedGate: accuracy for rate (F41). User wants max feed rate: spacing balls to 0.30 s rejected.
## Accuracy & precision
- Old SHT video: ~17 misses / ~95 balls; first balls 8/41 (20%), later balls 5/7 (71%); 2nd balls +21..+42; one −101 short.
- Window at exit gain 0.6: −39/+28 ticks/s (≈110 wide at gain 1). Video only pins the fast edge; old table +5..+15 over it.
- With the 14 ticks/s scatter: still 4-5% misses (gain 0.6-1), 14% (gain 0.4).
- 12-06 review of old logs: hold within 9 ticks/s; spin-up modeled 37 too slow; code's ball drop +16 too big.
## Superseded
- Linear braking -> coast only (F1) -> brakes on negative power (F43). 0.17 s / 70 -> 0.115 s / 58 (F45). Table -23 -> -8; aim CELL middle -> top middle.
- Gate/boost fixes dips -> can't touch balls past the blocker (F6). Loop-timed velocity -> overspeed (11-05). 10-21 energy banking: sim only. IDENTIFY's ks (0.61) -> count fit (F42).
- IDENTIFY's ks (0.61) -> HOLDS fit (F36).
## Open questions & next experiments (new shooter)
1. Tuned 12-29 on worn belts (drag 5.3 V at 1500, can drop ~5 V in a second): rerun both tuners after new belts.
2. Hood 59 deg, exit gain 0.50 from counted balls (45 and 66 in 12 of 12; 33 in on his word). Shoot 4 at 33, 40 and 54 in to confirm.
3. Do balls still take ~58 and pass the blocker as before? Does waiting for the dip cost the driver too much (F41)?
4. Side slow-mo video: launch angle, spin. Weigh POLLEN.
