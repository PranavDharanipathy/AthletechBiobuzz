# Flywheel knowledge

learned-through: 2026-12-30 (Autotuner 20280629-185133, Shot Tuner 20280629-185540, worn belts)
sources: logs/RobotLog (through 20280629-185540), logs/FlywheelAgent, tuning-data/flywheel-fit, tuning-data/sht-sessions, logs/ShooterHyperTuning, tuning-data/video-reviews, tuning-data/shot-experiments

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
- **F1** [superseded by F43] "The wheel can't be braked". Power exactly 0 still only coasts, so any overshoot lasts ~0.4 s. DN 11-14, old robot.
- **F2** [measured] Overshoot came from the velocity filter lagging and running 20-30 past raw at the end of a recovery; P chased it: +30..+55 after every ball; 2nd balls median +21 fast, went long. DN 11-14 log + video.
- **F3** [measured] Hub velocity = 50 ms count read ~35 ms late (fit lag 0.023-0.035 s), steps ~20 ticks/s, updates ~45 ms. Transfers (it's the hub, not the wheel).
- **F4** [superseded by F45] Ball drop 70, spread 34.
- **F5** [measured, old] First ball 0.25 s after the blocker opens (new study 0.29); gaps: F45.
- **F6** [sim] Observer sees a contact 60-85 ms late, so at 0.17 s spacing later balls are past the blocker before the first dip shows. A gate can only stop them by shutting after each ball and waiting for its dip (F41); past that it's the wheel (F12).
- **F7** [measured] Old-robot plant: accel 153/V, coast 0.40 V, kv 0.00467 (code 165/0.70/0.00475 only 4% worse, kept).
- **F8** [measured] Battery 12.9 -> 11.5 V a session, dips 1.6 V (3.2 worst); loops ~30-34 ms (p95 42). **F9** shake 13.2 RMS @ 1.7 Hz.
- **F10** [measured, new shooter] Hood 59°, exit gain 0.50 (the old 72° was a guess). **F12** [sim] heavier wheel / 2nd motor beats any gain (13.7% -> 8.0%).
- **F11** [measured] Misses come from ball-to-ball scatter (~14 ticks/s the wheel can't see), not the mean: mean knobs don't cut them.
- **F15** [measured, sudoxE] Autotuner 2028-06-10 01:10 (46 bursts, 4 balls, full intake): balls back to back make ONE dip, -170..-230, ~0.5 s to recover, motor at full power 95-100% of it; observer sees 2-3 contacts; no gain/push/lift changed the sag. Out of power: only target, slower feed or more motor/inertia help. First ball ~0.30 s after open, 4 within 0.15-0.2 s. -> FEED.
- **F19-21** contacts < 0.12 s merge; step noise 6-30%; per-review reacting won nothing. **F18** [measured] Per-burst human verdicts on bunched balls are noise: same wheel trace, opposite verdicts; self-review agreed 11/45. Only the target level predicted them (GOOD 2/19 at 1467, 12/26 at 1489). Judge outcomes in blocks, by counts.
- **F23** [measured] Steady holds can't measure inertia (same wheel fit 145 vs 244 /V); spin-up per volt differs by power (121-129 vs 150-159). Only IDENTIFY's open-loop steps or a coast-down do: after a wheel change re-run IDENTIFY/FEED/LEVEL + `flywheel_fit`.
- **F24** [measured] The wheel can't count balls: a 3-wheel ball (~71) splits over two 50 ms readings (-30, -41: neither past 45); 22:01 all 4 in, observer 3/3/3 (`FlywheelContactReplayTest`). No threshold counted 4,4,4 without 5+ in 15-38 of 46 two-wheel bursts. FEED judges by the person's count. 3-wheel tuning adopted (REALITY), by eye: dimes.
- **F37** [measured, wheel-only Autotuner 20280612-054720, one-motor wheel] 4 holds on one line (0.06 V rms): kv 0.00450, ks 0.00 (was 0.61); accel 91-106/V, coast 1.01, lag 0.
- **F36** [measured, BlueTeleOp 2028-06-12 03:24] "Terrible": (1) later balls 50-110 slow, power pinned at 1.0 while recovering (F15), the gate lets the next ball go at ~-65; (2) hold shake: P chases the hub's 20 ticks/s steps, power 0.54-0.84 at a steady 1510; (3) ks 0.61 (Autotuner 06-10 22:01) ~0.75 V high: observer load -0.7..-0.85 V all match; holds imply ks ~-0.1..-0.3 at kv 0.00466; (4) battery 8-9 V for 18 s, < 7 V 3 s. Autotuner now: HOLDS (feedforward fit) + volts shake in TUNE + wheel-only mode. Robot: unverified.
- **F35** [measured, 6 TeleOps + 1 auto 2028-06-12] Full-speed feed: ball 1 -13, balls 2-3 -57/-66 ticks/s (0.15 s apart, wheel saturated
  recovering). "Last ball too low" = this. Feed gate on everywhere but the preload (holds a ball till the wheel is in the window). Robot: unverified.
- **F34** [Pranav, autos 2028-06-11] Feed 860 left the last ball in: back to 2300 (= intaking) everywhere; F30's slow later balls came back (F35).
- **F30** [Pranav + logs 00:25-01:12] "First high, last low" at feed 2300 (later balls -50..-106): feed -> 860 (1294 gave ~0.2 s
  gaps, ~0.3 needed), table -30 (the +39 LEVEL was on bunched balls). FEED and the Interpolation Tuner decide the real values.
- **F28** [measured] The READING dies, not the wheel: 23:45 at 130.53 s 1500 -> exactly 0 in one 40 ms reading (coast ~100/s^2,
  current unchanged), then full power blind for 50 s; also 2028-05-12 22:01. Battery 8.9 V; cable/port. Guard replayed on 151 runs.
- **F27** [measured, 23:25 + 22:01] "First ball high, last low" = F15 on 3 wheels (balls 0.12-0.2 s apart, recovery needs ~0.3 s);
  the intake does slow (1294 -> ~0.55 power) but 1294 wasn't enough. WIPTest's target is fixed (1489 at every distance).
- **F31** [CAD + Pranav + geeg data] sudoxE has geeg's undershooter flat on a turret plate 1.93 in lower (6.09 vs 8.02 in): every
  exit point 1.93 in lower. Speed vs distance bottoms out where the ball's peak just reaches the aim height (~42 in) and climbs
  closer (the ball enters rising). Geeg's flat 36-42 in table and its video (scored balls flat vs distance) fit 68-72 deg; only
  <= 70 deg explains Pranav's "close short, far good" on sudoxE. Flight alone predicted the far end within 5 ticks/s of the hand
  tuning. Table: docs/FLYWHEEL_TABLE.md (±42 at 33 in, ≤7 from 39-60). Physics: transfers; the numbers are this mount's.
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
  0.34 s gaps (real 0.115) and judged before ball 1's dip showed. F41's old 19.8 -> 11.6% is void. LM3 + 06-16 (14 TeleOps 06-12 03:24 -> 06-16, old wheel and gate): ball 1 -10 / -8,
  ball 2 median -40 / -30 ticks/s, 50% / 37% of them slower than the -39 window; the gate held 0.5-3 s a run, so it cost little and fixed little.
- **F49** [measured, 20280629-185540: new wheel, worn belts, robot still] Balls came slowly, and not only because of the wait for the dip. In six presses 25 of 28 contacts were
  inside the -45 edge (3 at -60..-67), but five of them took 3.3-5.2 s each (old wheel in matches 1.0-1.2 s, often fewer balls), ~0.6-1.0 s a ball against the
  Sim's 0.31 (F41). Of 67 openings 45 saw no ball (upper bound, F48), 0.12-0.17 s long; the blocker was shut 10.7 of 23 s, 8.5 of it with the wheel already in the window.
  The first ball came 0.34-1.19 s after the press because the intake starts from 0 (860-1160 of 2300 ticks/s then, max 1600). A seventh press (7.3 s, wheel 34-54 over its 1946) had
  the blocker open 97% of the time and its 7 balls still came 0.4-1.8 s apart: so the feed, not just the gate (F50). Corrected 12-30: up to each press's last contact it was
  0.59 s a contact (28 in 16.4 s), and 25 of the empty openings came after that last contact.
- **F50** [measured, HardwareMonitor 20280629-185539 + RobotLog 185540] **The left intake motor drew nothing: 0.014 A over 222 samples at full power, the right one 5.2 A (112).** Its encoder still
  turned, at 560 ticks/s after 0.2 s (~2000 before). In 113 runs of June the two never differ like that for more than 10 samples in a row; here 93 of 93. That is the biggest part of the slow feed. The
  code now says so. With both motors back the balls bunch again: Sim misses on the worn belts ~5 -> 25%, so belts and tuners come right after.
- **F51** [measured, 185540 row 7089 + sim] One 131 ms loop dates the counts 0.11 s wrong. With both encoders nothing happens; with shooter2's cable off the code believed 0 and went to
  full power for good (every run, both belts). Fixed: `FlywheelCounts` lets neither insist until both have been out 0.1 s.
- **F52** [measured, HardwareMonitor 185133 / 185539] A flywheel motor that isn't driven reads 0.01 A, the pushing one 7-8 A; both on they share the current 0.94-0.96 to 1 (least 0.29 in 2374
  pairs, some half a sample old). So a missing power lead shows in the current, whatever the wheel does. Each alone in 185133: about 3-3.6 V and 4.4 V more than coasting (-560 ticks/s^2 at 1290).
- **F53** [sim] The shot fit's hood range began at 58 deg and ours is 59.4 +-1.2: 20 of 400 made robots like ours failed and 64 got a bad distance; from 54 deg on, and going on from 36 in when 33 in gives nothing, 1 and 23. The table in the code is the same with both.
- **F54** [superseded by F60] The SHT kept mostly luck and saved the next value to try as kept (fixed).
- **F55** [sim, 1280 whole tuning sessions: Autotuner, build pull, Shot Tuner, build pull, TeleOp; half worn belts; other physics than the code's] Nobody makes a mistake: 240 of 240 get a table, 3 bad at 42-66 in, 38 at 36-39 in (100 ticks/s an inch there: with no relocalization error only 5% are bad instead of 17%). Match balls in 91% (the best table 96%). Worst mistakes: stopping before the check (no table, 64% in), relocalizing 3-5 in off (73 of 80 bad, close shots), pressing Y without looking (32 of 80). About 3 in 10 draggy wheels (44 of 150) are too slow for 36 in. Fixed: a table cut on worn belts stayed cut on new ones.
- **F56** [sim, 960 whole sessions of robots not tuned on, same ones before and now] Bad tables said DONE: 141 -> 53 (14.7 -> 5.5%), on the seeds it was built with 149 -> 63. Cost: 1.4 bursts and 1.7 min more. What did it, one at a time (of 240):
  MAIN twice in the corner and averaged 37 -> 21 at no burst; a new position before a last close burst -> ~11; each position 0.6 in unsure in the fit: the far end stays right. A second and third close burst won nothing. The first position 3-5 in off: 450 of 480 bad -> 22. A ball that lies in the corner both times: 42 of 480.
- **F57** [measured, the June RobotLogs, relocalizations with driving in between] Over 500-5500 in driven the position was 1-12 in off, about 3 in per 1000 in, mostly x (LM3, before the pod skew was taken out). Pressed again after under 700 in: 0.2-3 in. A tuning session drives ~1500 in, so one relocalization at its start isn't enough. Sim with that drift: 44 of 480 bad.
- **F58** [sim] The gate's window at 33 in was -60/+40 where +-26 is right (0.6 of the room); 34-36 in was lopsided. Now right, and it changes nothing: balls in at 33-34 in 60 -> 59%, 34-36 in 76 -> 75%, elsewhere the same. [model] From the side the close shots don't exist: no speed goes in at 35 deg from under ~35 in, at 50 deg from under ~37 in. Not shot yet.
- **F59** [measured + sim] `FlywheelPowerCheck`: quiet on every log with both motors (06-29), names the motor when the same log gets 0.01 A for one, and within 25 s on 36 of 36 made wheels. A lone motor's current on new belts isn't measured: under 0.7 A it would stay quiet.
- **F60** [sim, 100 sessions of 15 min on seeds not tuned on] Why the SHT did nothing: it scores with the observer's speeds, so the observer's own numbers judged themselves (lag 0: score 10-22 better, 0-2 points more balls in), and kp_close's step was too small. Now only kp_close, bigger steps: +3.1 points in on new belts (was +0.9), +0.7 on worn ones (was +0.2), from kp_close x0.3 +14.7 / +5.4. It ends near 1.5-1.9x the code's kp_close: a hint for the robot, not a change. burst_lift wins on the wheel and loses 4-5 points with the table 10 fast.
- **F61** [sim + made sessions] The video fit moved a table every ball of which scored by 17-19; 7 of 10 right tables got worse. Now 0 of 7, and 6 of 6 tables that scored under 70% get better.
- **F62** [measured, 20280629-185134] The wheel model in the code flown open loop over the last third of its own run: 17 ticks/s rms after 0.3 s, 33 after 1 s. 20280629-185540 (same day): the wheel ran up to 500 faster after 3 s once the belts let go.
- **F63** [sim, 1000 whole sessions on seeds nobody tuned on, other wheels, balls and corners than F55-F56; half worn belts, half a mistake, half a power lead off at a random moment] Said DONE and wrong somewhere at 36-66 in: 77, the code before 12-30 evening 324. Gave up though the screen was followed: 0 against 124; DONE on one motor without a word: 2 against 124. Found on the way and fixed: a wheel that did not turn for 0.5 s at the start stayed off until the OpMode was started again, in matches too (now again every 5 s); plugging the lead in ended the session at once (old slowness counted); a check the wheel is too slow for waited for ever; a flat hood failed after good bursts because 33 in alone was taken as the table. On the TeleOp logs the new SHOT warning would have come at 14 of 661 presses.
## Worked / failed
- Observer: sim misses 11/150 -> 0 (40/150 -> 0 in AGENTS framing), p95 46 -> 9, robust to every model mismatch the logs allow. Kept, ON. Robot: unverified.
- FeedGate: first version starved (9.4 s/ball) -> `firstGuard` fix. On in matches since 12-12 (F46), waits for the dip since 12-21/29 (F41, F49).
- ShotGate: contact err −80±54 -> 0±25 but fire rate 9 -> 3 balls/s; can't stop balls past the blocker. Legacy.
- Gain search (kp_close .072->.09): models disagreed; gains now come from the rule, judged on robot.
- Table: −23 cut (assumed exit gain 1) sat under every scoring ball: failed. Trust-bounded re-fit `[1442,1442,1452,1477,1512]`, modeled score 0.972 -> 0.989.
## Cost-benefit
- Shot solve ~110 µs/loop desktop (~10× on Control Hub); v2 still-shot table 80 ms desktop at init. Each voltage read is a hub transaction (1-2 ms): sample at 20 ms, tau 40 ms.
- FeedGate: accuracy for rate (F41). User wants max feed rate: spacing balls to 0.30 s rejected.
## Accuracy & precision
- Old SHT video: ~17 misses / ~95 balls; first balls 8/41 (20%), later balls 5/7 (71%); 2nd balls +21..+42; one −101 short.
- Window at exit gain 0.6: −39/+28 ticks/s (≈110 wide at gain 1). Video only pins the fast edge; old table +5..+15 over it.
- With the 14 ticks/s scatter: still 4-5% misses (gain 0.6-1), 14% (gain 0.4).
- 12-06 review of old logs: hold within 9 ticks/s; spin-up modeled 37 too slow; code's ball drop +16 too big.
## Superseded
- One-motor wheels, short (12-30, git has the text): F14 kv 0.00475 + ks 0.42 held 1450 at 7.1 V. F16 2 wheels: accel 120/V, lag 0.000-0.005 s. F22 a 3rd wheel made shots "dime". F25 raw rms 12-14 holding. F26 the "worst flywheel" was a 10.4 V battery, not control. F32 shots before the first relocalization log a wrong distance. F33 geeg gave topspin.
- Linear braking -> coast only (F1) -> brakes on negative power (F43). 0.17 s / 70 -> 0.115 s / 58 (F45). Table -23 -> -8; aim CELL middle -> top middle.
- Gate/boost fixes dips -> can't touch balls past the blocker (F6). Loop-timed velocity -> overspeed (11-05). 10-21 energy banking: sim only. IDENTIFY's ks (0.61) -> HOLDS / count fit (F36, F42).
- [measured, other teams' videos, 88 + 41 held-out shots, 12-30] POLLEN get no float from backspin: lift -0.13 +-0.08 (held out -0.15 +-0.07), Cd 0.44, 24.9 g. `BallFlight`
  (lift +0.32, 20 g) fits worst of all models tried. The table was fitted through it, so still shots at 42-72 in barely change (~1.5 in or less); moving shots, flight
  time and under 42 in do. Proposal, not done: `SHOT_LIFT_MAX` 0, 24.9 g, Cd 0.45, then new `ShotLaunchGrid` and table fit in the same step. Our own shots weren't filmed.
- [measured, LM3 logs, one-motor wheel, 12-30] Ball 2 was too slow for its window in 26 % (54 of 208), held out 30 % (39 of 128); ball 1 in 3 %. Bus while the blocker is open [measured, `bb sim-vs-log`]: 11.9 V (10th pct 11.0), 12.4 V behind the 0.113 ohm: the wheel sim now has 12.6 -> 12.2 V (was 12.0 -> 10.7, too weak). The one-motor wheel's Sim still wins back 15-28 ticks/s too much 0.5 s after a ball, on the logged volts, so not the battery: missed contacts (F48) or drag while balls pass. Not separable from these logs.

## Open questions & next experiments (new shooter)
1. Tuned 12-29 on worn belts (drag 5.3 V at 1500, can drop ~5 V in a second): rerun both tuners after new belts. The run ended on the low drag: 1946
   held at 6.2 V where the code's model says ~11 V, so rerun the wheel tuner even on these belts.
   Before all that: the left intake motor's power lead (Expansion Hub 2, motor port 0; F50). Both should draw 1-1.5 A empty and `leftintake` reach 2300-2400.
2. Hood 59 deg, exit gain 0.50 from counted balls (45 and 66 in: 12 of 12 at table speed, 1 of 4 at 1582 for 66; 33 in on his word). Shoot 4 at 33, 40 and 54 in to confirm.
3. Do balls still take ~58? Time 4-ball bursts in TeleOp with the intake already running, waiting gate on and off (`FEED_GATE_WAIT_FOR_DIP`), counting balls in (F49).
4. Side slow-mo video: launch angle, spin. Weigh POLLEN.
