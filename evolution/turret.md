# Turret knowledge

learned-through: 2026-12-30
sources: logs/RobotLog (through 20280629-185540), logs/TurretAutotune, tuning-data/match-logs, logs/ShooterHyperTuning

DN = DEV_NOTES entry of that date. Old turret logs 2028-05-xx; sudoxE from 2028-06-10.
## Versions
- 10-31 Diagnostic OpMode (friction/play/inertia/timing rig): never run on robot.
- pre-11-05 hand PIDF (~15 numbers, position-interpolated gains, i-zones, no delay model, a `reverse()` bug): removed 11-06.
- 11-05 exact aim-rate feedforward from vx, vy, ω, offset (err 2e-5 vs numeric derivative).
- 11-06 model-based controller + STATIONARY/DRIVING autotuner; same-day fixes: torque limit, two delays, servos coast.
  Plus ±190 routing, hard limit, vibration rejection, aim gate (off), lanyard map (off), hunting/buzz fixes.
- 11-07 from a real match: swing hysteresis, resync speed cap, hold tolerance 0.15 -> 0.5°, homes at end of every auto.
- 11-10 one controller: position PID -> speed -> volts via `TURRET_GAIN` + friction; new autotuner; model controller deleted.
- 11-11 pulse hold, friction learned in match, voltage compensation off, servo-wake wait, volt thresholds relative to breakaway.
- 11-15 swing only past an end; aim jump > 90° (relocalization) re-picked near the turret.
- 12-01/06 sudoxE: ELC V2 analog on the 18T (4 turns/turret turn, 44.44 ticks/deg), absolute within ±45° of straight back, home faces back (180), travel ±200°.
- 12-10 encoder to quadrature on a motor port (user's call): relative, zeroed at INIT; home moved to straight forward, cable re-centered, travel +-200 from it.
- 12-11/12 kp x0.6 + 0.03 s predict, stick lead, still-aim pulses, faded feed lead (T21-T30): ran LM3 and 06-16 (T35). 12-21 aim gate, pulse caps, pose filter: no driving log yet.

## Lessons
- **T1** [measured] Command -> motion ~110-130 ms from rest (90-150 earlier); braking while moving bites in one loop. This dead
  time is THE limit: tracking caps near 50% of loops within 2° (sim on real traces). Only faster loops/less delay beat it.
- **T2** [measured] Torque-limited above ~4.4 V: ~1500°/s², top 340-377°/s; volts->speed is linear only at low volts. (sudoxE fit: 339, T18) **T3** [measured] Slowing: forward-under-friction coasts 500-830°/s²; 0 V ~1500°/s²; reverse brakes 1300-7000°/s². sudoxE fit 1763 (T18).
- **T4** [measured] Stick-slip: breakaway ≈ kinetic friction ~1.18 V, drifts ~0.2 V day to day (0.98 V another day). Speed/volt
  150-162°/s/V. So thresholds must be relative to breakaway and friction learned live.
- **T5** [measured] Pushing until motion shows overshoots ~10 deg; 50-100 ms pulses move ~0.7. **T6** Servos ignore commands ~1.1 s after START.
- **T7** [measured] "Turret points anywhere after auto" (2028-05-15 Preload+Park -> TeleOp, twice): the auto's last frame, written
  at Stop, read pose (0, 0, 0) and that was handed to TeleOp, which then aimed from the field corner until a relocalization. Fixed
  in the handoff (HandoffState), replayed on both logs (HandoffTest).
- **T8** [sim, 32 match traces] Aim lead hurts (0 s 49% within 2 deg, 0.05-0.18 s 41-45%); holding swings while spinning: no gain.
- **T10** [measured, sudoxE first data] Autotuner 20:49: encoder direction right; first count 0.097 s after 4 V; breakaway 0.90-1.01 V; 142 deg/s/V.
- **T11** [measured, sudoxE] First full Autotuner (06-10 20:58): 44.67 ticks/deg by eye vs exact 44.444 (kept); delay 0.099 s; gain 125.7
  deg/s per V, friction 0.89 V; steps 6.93 -> 4.33, course 9.67 -> 6.40. Kept: kp 7.92/11.29, ki 14.9/13, kd 0.19/0.465, pulse +0.17 V/8 deg.
- **T12** [sim] An old-robot Sim plant hid two bugs: friction learning never fired on creeping pushes (fixed: holds 1.2-2.4 -> 0.33-0.71
  deg), and one jog voltage for taps and holds ran away (116 deg; separate voltages).
- **T20** [WIPTests 06-11] home by eye moved 5-10 deg; travel -200 hit the chain. Fixed: travel limit, self re-arm, absolute home option.
- **T19** [measured, 00:25] Pod fix worked (turn leak ~0); overshoot median 8.4 with the lead; frictions read equal (servo deadband).
- **T18** [measured + Sim] sudoxE dynamics fitted from logs (TurretPlantFit): 339 deg/s, 1785 deg/s^2, coast 1763, dead 0.024 s (replay
  rms 7.54 -> 5.48). WORKED: leading the aim-rate feedforward 0.12 s (Sim overshoot 10.8 -> 4.6). FAILED: an approach speed cap.
- **T34** (FIXED 12-30, not yet on the robot) [measured, 64 runs that aim, 06-11 19:15 -> 06-16; code read] **The travel limit is on the wrong side.** `turret.position` in logs is the encoder's
  frame = -(aim frame), since `TURRET_AIM_DIRECTION` is -1. All 43 stalls and 18 cutoffs past 150 deg are at log -150..-183 = AIM +150..+183 (21:39 5 cuts at -176/-177,
  22:15 2 at -178, 11:12 3 at -169..-171, 12:47 1, 13:18 1); none on the other side, which ran free to log +178..+201 in 10 runs. The cut to -165 (T23) went
  to MIN in the aim frame: targets went from -200..+175 to -200..+165 (log), so it still aims ~30 deg into the chain. Cost: 6.7 s (11:12) and 5.8 s (13:18)
  of a match stuck there 15-33 deg off. It doesn't always catch: 26 runs passed log -190. Why it varies isn't in the logs (home by eye is +-5-10, not 25).
  +165 isn't clear of it: 5 of the 18 cuts were at 150-164 (00:21 4 at 162-164 on a 7-10 V battery, one of them pushing back; 11:56 1), and the CAD ends the chain at 164.
- **T35** [measured, 559 turn-stops, same metric: robot stops from > 80 deg/s, no swing, > 9.5 V] T21-T30 on the robot. Past the goal, median / p90: 6.1 / 15.5 deg
  (06-11, old kp) -> 2.6 / 11.8 (kp x0.6) -> 1.9 / 10.7 (final 12-12 code). Reversals 1.95 -> 1.10 -> 0.79. So the ringing fix is real, smaller than the Sim said
  (1.1; T30 0.4 / 2.0). NOT better: still > 2 deg off 1 s after the stop in 42% -> 36%. The tail is what is left, not the overshoot.
- **T36** [measured] Sticky near home after an auto's fast swing back: 6 of the 2 Tips logs end 3-12 deg off with 1.7-2.2 V not moving it (03:11 and 03:23 at -5, 03:47 +7.5,
  06:21 +3, 13:17 -12 and cut off, 06-16 20:37 -5.6), battery > 12 V, FIArm UP (0.80), so T23's drag isn't it. Breakaway there > 2 V against 0.94 tuned. Same
  angles as T13. The 06-16 TeleOps held home with ~1.1 V pushes, so it isn't always there. Cause: not in the logs.
- **T37** [measured, LM3 13:18 / 13:53 / 14:12] Ready when fired: |error| as the blocker opened median 1.1 / 0.6 / 1.4 deg, > 4 deg in 2 of 42; median wait
  0.14 / 0.44 / 0.44 s (old gate, 0.4 s cap). Full-turn swings: 30 in 347 s, median 1.1-2.6 s each to within 4 deg = 12% of the match, but no press fell in
  one. While the robot turns > 60 deg/s only 9-23% of loops are within 2 deg. 06-16: 5 of 88 presses over 2 deg (19:38 and 19:41 never relocalized: turret at home all run).
- **T21** [measured + Sim, 19:15] "Gets there, shakes" = after a turn-stop it overshot 10-14 deg and rang +-10 at ~0.35 s: 9.6 deg short at 365 deg/s it still pushed +1.6 V. The still-start plant (dead 0.024) did NOT ring on the replay (M6 again); closed loop matched at ~0.08 s delay. kp x0.6 + 0.03 s predicted error fixed the replay (6.4 -> 1.1 deg); more prediction made it worse (D chases noise). On the robot: T35. Transfers: any loop with ~0.1 s delay.
- **T32** [Autotuner 04:46, done; T29: 03:59 calibrated 43.48] 151 deg/s per V (06-10: 126), friction 0.94, first count 0.094/0.133 s; kp 5.25/6.27 eff., kd 0.09/0.43. Calibrations by eye 43.48 / 44.80 / 44.88: taps only adapted volts (no move -> > 1.5 deg): now length then volts. Sim plant refit on the 05:27 WIPTest (422 deg/s, 3335 / 3488 deg/s^2, dead 0.041; rms 8.94 -> 5.31). Lead filter 0.6 -> 1: Sim turn-stop overshoot 2.4 -> 1.0 deg (robot: T35).
- **T31** [measured, TeleOps 02:50 + 03:24] All 5 cutoffs in the last minute at 6.0-8.6 V (no jam): power. Working: off-target shots 1-3.7 deg.
- **T30** [Sim; 2026-12-12] (1) Sim plants were measured in ticks but scaled by the live ticks/deg: anchored to 44.4444. (2) The 0.12 s feed lead amplified holding noise (aim rate <= 9 deg/s) into volt flips: lead fades in 12-24 deg/s. Turn-stop overshoot 0.4/2.0 deg, holding flips 1.3 -> 0.9/s (robot: 0.2-0.9/s while the aim is still; overshoot T35).
- **T28** [measured, auto 03:23; 2026-12-12] Pulse length + trim learned at the sticky chain end (-154, 0.27 s pushes moved 0.3 deg) carried to the free end: one 0.42 s push threw it 36 deg (20.0 s), the shot waited 1.7 s. Now a push is cut once it covers half the miss. Sim 173/173.
- **T25** "Relocalize -> Narnia": likely a lost Pinpoint setPosition; PoseGuard re-sends. **T27** [measured + Sim, auto 02:24; 2026-12-12] "Tweaking after the park" = a pulse that throws the turret out of the pulse zone was never
  judged, so the long push learned in a sticky spell repeated (+-10 deg ringing). Now judged as a throw (shortest push, trim -1 step). Robot: unverified.
- **T26** [measured + replay, 00:47 TeleOp; 2026-12-12] Choppy = pulse mode on slow-moving aims (93% of holding); slow = turn starts/ stops (the measured spin comes ~0.2 s after the stick). Stick lead (rate from SpinPredictor, own rate lead off): replay turning p90 27.2 -> 21.7, all p90 16.5 -> 12.6. Pulses only < 6 deg/s. turret.target is in the turret frame (moves WITH heading).
- **T24** [measured + Sim, autos 23:26/23:38; 2026-12-12] With the FIArm fixed the swing is free (-150 deg in 0.8 s) but lands 2-4 deg short; pulses moved nothing, shot timed out. Now: jitter < 0.3 deg = no move, push length -> sqrt(error/moved), push volts and max length scale with the miss, near-end band 8 deg, friction learn 0.06 V. Sim 4 s -> 1.71 s. Robot (4 autos 13:17 -> 06-16): 5 of 12 shots still waited 0.4-1.5 s on the turret.
- **T23** [measured, 2028-06-11 TeleOps + 2 autos] "Turret not used in auto" = dragged by the FIArm at 0.60 (2-8 deg/s at 5.5 V vs
  112-198 at 0.80), jam cutoff latched. FIArm 0.60 only while feeding. 8 of 9 cutoffs at the cable chain -> travel -165 (wrong side: T34). Burst waits on target.
- **T22** [measured, 21:39 EasyBlueTeleOp, 573 s, 56 shots] "Turret controller is fine, it just isn't at the goal" (Pranav) = the AIM TARGET is wrong,
  not the PID (~1 deg at shots). The pose drifts 7-12 in between relocs, relocs fired while driving set a wrong pose, home by eye is +-5 deg. 10 in sideways at
  50 in = ~11 deg of aim; heading error goes 1:1. Fixes since: still-only relocalize, wall snap, pod skew. Left: CELL AprilTags (`ll`), absolute home. No video yet.
- **T17** [Pranav 12-11] "PID tuning is good" = keep its behaviour, still improve overshoot unasked, Sim-tested. **T16** [measured] "Turns too much, right
  direction" = overshoot after robot turn-stops (6-16 deg), not scale (T18, T35).
- **T15** [Pranav, and logs 22:45/23:00] The turret turned with the robot: the 20:58 calibration read "home" at INIT as BACK while the turret sat FORWARD, so the
  aim direction came out +1. Fixed: TURRET_AIM_DIRECTION -1; CALIBRATE marks FRONT and derives direction without the code's home (MISTAKES M9).
- **T13/T14** [measured, WIPTests 22:45/23:00] Springy stops at -5.3 / -9.5 / +27 deg: same angles as T23's drag with the FIArm at 0.60.
  Exact-count stillness missed a 3 s jam (0.3 deg now); a latched cutoff left the turret riding with the robot 6.5 min (driver re-arm Y).
- **T9** [sim] Dead encoder mid-move: 0.3 s cutoff ran 200 deg; + fast tier (1 V over, 0.22 s) -> 140 (a strong push counts in 0.11-0.15 s).
- **T10b** [assumed] Ideas that help mid-travel moves often hurt holds: test both (steps AND hold course). Error grows with robot spin (1.6 still, 8-22 deg spinning, 11-07).
- **T33** [measured, M3 + M8] Most match presses fed on the 0.4 s timeout at 2-6 deg, some 15-72. Gate is now 4 deg after 0.4 s, anyway after 1.2 s. Robot: no match log with it yet.

## Worked / failed
- Kept: pulse hold (sim 5× fewer swings, half the error); friction trim (15% weak push: holds ~0.5° vs 3-4° off + 13-33° lurches); swing hysteresis; end-coast cap (sim hit 209° vs 205° limit); relocalization re-pick (~1 s saved on half the relocalizations); dead-encoder cutoff (unplugged encoder once spun it round; dead encoder at 2.6 V ran 476°); aim-rate feedforward.
- Removed: model-based plan controller (complex, never robot-verified); lanyard map (~1 V off with coasting servos); voltage compensation; shot gate in autos.
- Rejected in sim: stuck push everywhere (26-39° overshoot), speed loop near target (rings 15-37°), friction learned while moving, terminal integral (5-10° overshoot), bandwidth 5/6.5, in-loop error filter, high-pass shake detector, stepping volts up for sticky turrets, dead-time correction from a sine test (101 -> 61 ms, wrong).
- Off by default: SOTM (aim ~30 in off at 40 in/s, 11-07).

## Cost-benefit
- Controller + engine pure Java, no per-loop allocation; cheap. Old autotuner 225 s, the new one is shorter (stages in AGENTS.md).
- Analog unwrap needs loops < 75 ms at ~600°/s: any loop freeze (Blaze 150-650 ms) breaks the angle. Loop time is a turret risk.
- Complexity debt: most 11-06 features were sim-only and later deleted. Prefer few features verified on the robot.

## Accuracy & precision
- Match 11-07 (420 s, 13 shots): after the aim stops 3.8° off at 0.5 s, 1.7° at 1 s; 7/10 auto-aimed shots 1-4.6° off; turret speed ~55% of aim rate. TunerTeleOp robot still: 6/13 shots 4-11° off. sudoxE matches: T37.

## Superseded
- Breakaway ~2.3 V -> 1.18 V (was controller output). Gain 33-54°/s/V -> ~150 (fit ran through torque-limited steps). One delay -> two (rest vs moving). Servo ~170°/s (design) -> 340-377.
- Gearing 3:1 -> 1:1 (60/20, 24/72) -> 1:1 (80T->20T, 18T->72T). Ticks/deg 65.738 -> 68.27 -> 44.44. Quadrature -> analog -> quadrature.
- ±190° home forward -> ±200° home back. Voltage compensation on -> off. Hold tolerance 0.15 -> 0.5°.
- "Travel -165 keeps it off the chain" (T20, T23) -> it limits the free side (T34). `bb turret-fit` only fits the old 68.27 ticks/deg robot: it skips every sudoxE run.

- **T36b** [measured, 99 runs 06-11..16, 2 signals: degrees turned on 3 V and more, and the hub's own speed at 4.5 V and more] **Half speed is a state, 0.63-0.79 of normal or 0.96-1.06, nothing steady between.** Slow: 00:32, 00:47, 11:57, 12:44:01, 12:44:38, 12:47, 12:48, 12:49, 14:12 (hub 264-280 deg/s, others 354-403). 00:21:37 is NOT one: 97-102 % on 5-6 V (91-102 s); its 52-70 % on 2-2.8 V is what good runs do too (111243: 57-71 % at 2 V, 14.7-15.7 s), so judge on 3 V and more. 18:27 (06-11) switched at 97-131 s, after being pushed without turning. Fits one servo dropping out (lturret Control Hub, rturret Expansion Hub); not proven. Not the battery: 1.00-1.03 of its speed from 8 to 13 V. `TurretSpeedCheck` tells the driver now; which servo: push one at a time.
- **T38** [measured, 26 + 18 held-out normal-speed TeleOps, 11 WIPTests (10 fresh), 12-30] The servos' speed bends: 151 deg/s per V at 1-2 V, 345 deg/s at 4.2 V, 400 at 5.2 V, ~405 from 5.5 V on. So `TURRET_GAIN` 6768 is right for holding and ~25 % too much at 4-5 V: the rate feedforward falls short on fast turns. Sim: `turret.bend`; 0.6 s ahead 8.1 -> 6.8 deg off, fresh 12.1 -> 7.7. The robot's own turning pushes the turret like free inertia (fitted -0.93 of it).
- **T40** [measured, 2 signals: `turret.p` worked back in 47 TeleOps, HardwareMonitor events of 54, 12-30] **A log row holds this loop's angle beside the last loop's target, volts and speed.** Taken as one moment, the Sim's turret answered a loop (~31 ms) too soon: 0.019 s from the angle to the servos was missing, and `turret.deadTime` is **0.057** counted from the servos (0.048 before; first guess 0.060): 59 runs say 0.0546 +-0.0038 by the logged volts and 0.0668 +-0.0075 by how far the closed loop passes the goal; 28 held-out runs 0.055 +-0.002. `turret.startDelay` 0.09 stays (882 starts 0.08-0.10, held out 0.09-0.11). That was the missing "the robot rings more than the Sim": off in "past the goal", 278 held-out stops: median -0.40 deg with 0.048, -0.11 with 0.057. Not explained yet: the robot is still > 2 deg off 1 s after 14 % of stops, the Sim 5 %.
- **T39** [Sim on the logged aim with T40's timing, 458 stops, 37 runs, 16 held out, 12-30] **In the code: kp x0.7, predict 0.033 s** (back: 0.6, 0.03). Aim gate opens after a stop 0.01-0.03 s sooner, **not clearly above zero on a healthy turret** (an independent replay, 54 TeleOps, 396 stops: -0.029 s, 95 % -0.063..+0.006; -0.011, -0.030..+0.008 with dead time 0.060; made matches -0.030, T42). The -0.043 first written here was one split of the runs. Slow turret clearly: -0.05 to -0.07. Past the goal +0.02 to +0.22 deg. Fixes `TurretTrimRecoveryTest` and the hold in `TurretRingingReplay`, which fail with 0.6 / 0.03 once the delay is right. REJECTED: 0.7 / 0.015 (the first proposal, judged without the delay: gate +0.071 s later, +0.58 deg), 0.7 / 0.03 (+0.27 deg past at +50 ms), 0.7 / 0.035-0.04 (constant turns: on aim 12 % -> 3 %), judging the error against the moving aim (+0.4 deg past), feedforward along the bend, less `TURRET_GAIN`. Robot: not yet; go back if past-the-goal beats 2.8 deg mean.
- **T41** [Sim + logs, 12-30] Encoder counting backwards: 183 deg into the chain, now cut at 20 deg against the push. A cable out for 0.15 s mid-move leaves the aim wrong with no way to see it (43 deg in the Sim): only `turretAbsolute` fixes that. Autotuner: a dead encoder, a jam or a servo lost on the way ended DONE and went into the code; one early A wrote 23.7 ticks/deg. All stopped now, pull included. The first version of that check also stopped healthy turrets: replayed on the real runs it faulted 2 of 3 (204931, 205838: still for 3 s under 1.1 V, 7-8 deg short of where a speed hold starts); it only counts the hold itself now, and a hold starts from where it got stuck. The scores it prints are single trials: 7.2 -> 1.5 is really about 4.7 -> 4.1 on the steps, 6.8 -> 5.75 on the course.
- **T42** [Sim, 300 made matches (auto, hand-off, TeleOp) on three worlds, old against new code, same seeds, 12-30] T39's pair: ready 0.030 s sooner (95 % 0.018-0.042; 0.042 with 12 ms more delay), balls over 4 deg off 7.9 -> 7.0 %. **Worse at 55 ms loops: passes a travel end by over 3 deg 281 times instead of 222.** 8 pushes without a count cut good turrets on stiff spots (10 of 900 matches, never seen in 124 logs) and let a dead encoder turn it 99-125 deg: now weighted, 0 of 900 and 35-49 deg. Slow runs: learned friction 0.00 V, as in normal ones; one servo gone would double the breakaway, so that isn't it, or not simply. A driver who presses Y on a dead encoder turned it ~30 deg a press (fixed: T43).
- **T43** [Sim + logs, 12-30 evening] **The ends.** Of 293371 TeleOp loops 22 are over 0.12 s, 9 of 0.25 s and more (0.56 at most); the last volts go on through them. Speed toward an end <= (degrees left + 6) / 0.37 s, and half of the excess taken off when faster. 0.2-0.34 s dropped anywhere into a turn to an end: over 18 deg past in 141 of 1440, now 0 (13 deg at most). Price: 9 deg short of the end when the aim swings round in a steady spin (2-8 before). 1200 matches a world, same seeds: passes of an end by over 3 deg 408 -> 20 (55 ms loops 1774 -> 44), over 10 deg past the left end 1 -> 0 matches (55 ms 19 -> 1; 50 times the long loops, 600 matches: 127 -> 16). Ready 0.041 s sooner (0.010 at 55 ms, 0.028 with the slow turret). On the aims of 54 logged TeleOps: ready -0.019 s, held out -0.033 (95 % -0.058..-0.005), aim error -0.03 / -0.08 deg (not clear), slow turret +0.04 held out (not clear). REJECTED: counting on the loops seen lately (`endLag` + k x the excess, k 1.5-3: no fewer passes, a long loop doesn't announce itself), more `TURRET_END_LAG` (more passes), 600 deg/s^2 (halves them, aim worse), 0.4 s with 5 deg (11 deg short of the end in a spin), 0.45 s with 10 (slow turret 0.17 deg worse held out), the limit without the brake (0.4 s: 27 deg past in the worst place). **Y** = one test push, back and forth; "backwards" stays off. **Match load:** the swing's ends are the travel's ends (149 deg at most, it was luck of the seeds). **Autotuner in slow loops:** its gains are no better in matches with 50 ms loops, worse from 55 (ready +0.04 s): refused over 50.
- **T44** [Sim + logs, 12-31, an independent check of T40-T43] **The slow approach blinded the dead-encoder cutoff.** 10-22 deg before an end T43 asks for 0.25-0.5 V over breakaway, the cutoff counts from 0.5: an encoder that died there was not cut in 1068 of 1080 runs (before T43 after 0.4 s) and the turret pushed into the chain for as long as the aim stayed. A stiff turret (x1.3) stood still there too. Now: pushed for 0.2 s and not moving = 0.55 V over, cut after 0.57 s (`TurretCutoffTest`). Healthy matches the same (ready +-0.002 s, ball error +0.003 deg), no cutoff in 1500. Also: the first Y after the pulses' own cutoff could push the wrong way (0 V at that moment), and a paused match load counted the pause as a push. **New seeds, 300 matches a world, before T43 against T43, 33 / 45 / 55 ms loops:** ready -0.038 / -0.022 / -0.017 s, ball error -0.09 / -0.07 / -0.05 deg, chain contacts 25 / 77 / 135 -> 2 / 3 / 3 (after my repair 2 / 3 / 5), false cutoffs 0. **Half-speed turret, 3000 matches: no gain.** Ready -0.010 / 0.000 / -0.002 s with the presses that never got ready counted (they went 744 -> 837, T43's mean left them out), balls over 4 deg off +0.2 % (7.9 -> 8.1, clear). **One dead time is not the whole truth:** 1805 jumps of 2.5 V against the way it turns, 70 runs: a reverse push bites 0.033 s after it is sent (95 % 0.031-0.035; 0.028 with the robot turning evenly; the same method reads the Sim's own 0.030-0.070 right to 0.001), coasting is slower (~1600 deg/s^2, not 3900). 0.057 stays the best single number over all motions, also on 2957 windows T40 never used (best 0.052). In a Sim built the other way (0.028 / 1560) T43 wins as well (ready -0.055 s, chain 17 -> 4). Match load with loops up to the logs' 0.56 s: over 165 deg in 2 of 2880 runs (189), so 149 holds only up to 0.34 s.

## Open questions & next experiments
1. Measure the real aim offset on the robot: WIPTest gamepad 2 aim marks (X/B trim, A mark) at several spots, after a clean reloc (T22).
2. Turn the turret 90° by hand at INIT: ~4000 ticks (CPR) and counting up toward +aim (direction)?
3. Travel is now −200..+165 (CAD chain + logs, 12-30; T34 fixed): check in the next log that nothing stalls past log −150, and count the chain links (20-21 expected). Is 5-12 deg left of home stiff (T36)?
4. Does the 4 deg / 1.2 s aim gate cost cycles? Compare trigger-to-first-ball with LM3's ~0.8 s.
