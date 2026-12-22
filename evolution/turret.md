# Turret knowledge

learned-through: 2026-12-12
sources: logs/RobotLog (through 20280611-213906), logs/TurretAutotune, tuning-data/match-logs, logs/ShooterHyperTuning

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
- 12-01/06 sudoxE: ELC V2 analog on the 18T (4 turns/turret turn, 44.44 ticks/deg), absolute within ±45° of straight back,
  home faces back (180), travel ±200°.
- 12-10 encoder to quadrature on a motor port (user's call): relative, zeroed at INIT, turret must start at home.
- 12-10 home moved to straight forward (TURRET_HOME_HEADING_DEGREES 0), cable re-centered; travel +-200 from it.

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
- **T21** [measured + Sim, 19:15 BlueTeleOp] "Gets there, shakes, then gets there" = after a turn-stop the turret overshoots
  (10-14 deg) and rings +-10 deg at ~0.35 s period: at 9.6 deg short and 365 deg/s it still pushed +1.6 V. The still-start Sim
  plant (dead 0.024) did NOT ring on the replayed aim (0.5 vs 4.2 deg mean overshoot): it hid the problem (M6 again). Closed loop
  matched at ~0.08 s delay. kp x0.6 + 0.03 s predicted error: replay 6.4 -> 1.1 deg, reversals 0.93 -> 0.04, tracking and holding
  kept. Prediction alone past 0.03 s made it worse (D chases noise). Robot: unverified. Transfers: any loop with ~0.1 s delay.
- **T32** [Autotuner 04:46, done; T29: 03:59 calibrated 43.48] 151 deg/s per V (06-10: 126), friction 0.94, first count 0.094/0.133 s; kp 5.25/6.27 eff., kd 0.09/0.43.
  Calibrations by eye 43.48 / 44.80 / 44.88: taps only adapted volts (no move -> > 1.5 deg): now length then volts.
  Sim plant refit on the 05:27 WIPTest (422 deg/s, 3335 / 3488 deg/s^2, dead 0.041; rms 8.94 -> 5.31). Lead filter 0.6 -> 1: Sim turn-stop
  overshoot 2.4 -> 1.0 deg (robot WIPTest: ~10 deg after robot stops; check). Sim 176/176. WIPTest: still median 0.7 deg, p90 7.2.
- **T31** [measured, TeleOps 02:50 + 03:24] All 5 cutoffs in the last minute at 6.0-8.6 V (no jam): power. Working: off-target shots 1-3.7 deg.
- **T30** [Sim; 2026-12-12] (1) Sim plants were measured in ticks but scaled by the live ticks/deg: anchored to 44.4444. (2) The 0.12 s
  feed lead amplified holding noise (aim rate <= 9 deg/s) into volt flips: lead fades in 12-24 deg/s. Turn-stop overshoot 0.4/2.0 deg
  (no lead 3.3/7.0), holding flips 1.3 -> 0.9/s, replay holding 0.78 -> 0.60 deg. Sim 175/175. Robot: unverified.
- **T28** [measured, auto 03:23; 2026-12-12] Pulse length + trim learned at the sticky chain end (-154, 0.27 s pushes moved 0.3 deg) carried
  to the free end: one 0.42 s push threw it 36 deg (20.0 s), the shot waited 1.7 s. Now a push is cut once it covers half the miss. Sim 173/173.
- **T25** "Relocalize -> Narnia": likely a lost Pinpoint setPosition; PoseGuard re-sends. **T27** [measured + Sim, auto 02:24; 2026-12-12] "Tweaking after the park" = a pulse that throws the turret out of the pulse zone was never
  judged, so the long push learned in a sticky spell repeated (+-10 deg ringing). Now judged as a throw (shortest push, trim -1 step). Robot: unverified.
- **T26** [measured + replay, 00:47 TeleOp; 2026-12-12] Choppy = pulse mode on slow-moving aims (93% of holding); slow = turn starts/
  stops (the measured spin comes ~0.2 s after the stick). Stick lead (rate from SpinPredictor, own rate lead off): replay turning p90
  27.2 -> 21.7, all p90 16.5 -> 12.6. Pulses only < 6 deg/s. turret.target is in the turret frame (moves WITH heading).
- **T24** [measured + Sim, autos 23:26/23:38; 2026-12-12] With the FIArm fixed the swing is free (-150 deg in 0.8 s) but lands 2-4 deg
  short; pulses at breakaway+0.17 V moved nothing, jitter read as motion, the 16 deg near-end band (travel now -165) forced shortest pushes:
  shot timed out. Now: jitter < 0.3 deg = no move, push length -> sqrt(error/moved), push volts and max length scale with the miss (1-4x
  over 1 deg), near-end band 8 deg, friction learn 0.06 V. Sim: never within 1 deg in 4 s -> 1.71 s. Autos shoot with the FIArm up.
- **T23** [measured, 2028-06-11 TeleOps + 2 autos] "Turret not used in auto" = dragged by the FIArm at 0.60 (2-8 deg/s at 5.5 V vs
  112-198 at 0.80), jam cutoff latched. FIArm 0.60 only while feeding. 8 of 9 cutoffs at the cable chain -> travel -165. Burst waits on target.
- **T22** [measured, 21:39 EasyBlueTeleOp, 573 s, 56 shots; 2026-12-11] "Turret controller is fine, it just isn't at the goal"
  (Pranav) = the AIM TARGET is wrong, not the PID. Turret error at shots: median ~1 deg (`summary`). Pose: (1) it drifts. Between
  relocs at 124.9-280.3 s the pose read x -2.9 and y 141.7, 7-12 in outside the walls. Relocs at the BLUE corner jumped x +12.5,
  +7.4 (and +10.1 at 21:31) and heading +0.9..+3.2 deg. 10 in sideways at 50 in = ~11 deg of aim; heading error goes 1:1 into
  the aim. (2) Relocs at 280 and 361 s fired while driving (18-52 in/s, heading swinging 51-112 deg in the 3 s before), so they set
  a wrong pose. (3) Turret home by eye at INIT: +-5 deg a run (T20), all run long. No gamepad-2 aim marks in any run yet.
  Ranked fix: pose correction from the CELL AprilTags (Limelight `ll`, tags 30-45), or aiming on the tag itself; relocalize only when
  stopped in the corner; absolute turret home. Unverified on video.
- **T17** [Pranav 12-11] "PID tuning is good" = keep its behaviour, still improve known weaknesses (overshoot) unasked, Sim-tested.
- **T16** [measured] "Turns too much, right direction" = overshoot after robot turn-stops (6-16 deg), not scale; fix T18.
- **T15** [Pranav, and logs 22:45/23:00] The turret turned with the robot. The 20:58 calibration (left -3931, right +4110, "home" at
  INIT) was read as home BACK; the turret sat FORWARD, so the aim direction came out +1 instead of -1. The encoder (robot +293 deg/s
  -> encoder -281) then meant physically CCW, same as the robot. Fixed: TURRET_AIM_DIRECTION -1; CALIBRATE now marks FRONT
  and derives direction without the code's home (MISTAKES M9). Not yet seen on the robot.
- **T13/T14** [measured, WIPTests 22:45/23:00] Springy stops at -5.3 / -9.5 / +27 deg: same angles as T23's drag with the FIArm at 0.60.
  Exact-count stillness missed a 3 s jam (0.3 deg now); a latched cutoff left the turret riding with the robot 6.5 min (driver re-arm Y).
- **T9** [sim] Dead encoder mid-move: 0.3 s cutoff ran 200 deg; + fast tier (1 V over, 0.22 s) -> 140 (a strong push counts in 0.11-0.15 s).
- **T10b** [assumed] Ideas that help mid-travel moves often hurt holds: test both (steps AND hold course). Error grows with robot spin (1.6 still, 8-22 deg spinning, 11-07).

- **T33** [measured, M3 + M8] Most match presses fed on the 0.4 s timeout at 2-6 deg, some 15-72. Gate is now 4 deg after 0.4 s, anyway after 1.2 s. Robot: unverified.

## Worked / failed
- Kept: pulse hold (sim 5× fewer swings, half the error); friction trim (15% weak push: holds ~0.5° vs 3-4° off + 13-33° lurches);
  swing hysteresis; end-coast cap (sim hit 209° vs 205° limit); relocalization re-pick (~1 s saved on half the relocalizations);
  dead-encoder cutoff (unplugged encoder once spun it round; dead encoder at 2.6 V ran 476°); aim-rate feedforward.
- Removed: model-based plan controller (complex, never robot-verified); lanyard map (~1 V off with coasting servos); voltage
  compensation; shot gate in autos.
- Rejected in sim: stuck push everywhere (26-39° overshoot), speed loop near target (rings 15-37°), friction learned while moving,
  terminal integral (5-10° overshoot), bandwidth 5/6.5, in-loop error filter, high-pass shake detector, stepping volts up for
  sticky turrets, dead-time correction from a sine test (101 -> 61 ms, wrong).
- Off by default: SOTM (aim ~30 in off at 40 in/s, 11-07).

## Cost-benefit
- Controller + engine pure Java, no per-loop allocation; cheap.
- Old autotuner 225 s; DRIVING needed ≥40 s of play. New one shorter (stages in AGENTS.md).
- Analog unwrap needs loops < 75 ms at ~600°/s: any loop freeze (Blaze 150-650 ms) breaks the angle. Loop time is a turret risk.
- Complexity debt: most 11-06 features were sim-only and later deleted. Prefer few features verified on the robot.

## Accuracy & precision
- Match 11-07 (420 s, 13 shots): after the aim stops 3.8° off at 0.5 s, 1.7° at 1 s; 7/10 auto-aimed shots 1-4.6° off;
  turret speed ~55% of aim rate.
- TunerTeleOp robot still: 6/13 shots 4-11° off (landed 4-6° short/past).

## Superseded
- Breakaway ~2.3 V -> 1.18 V (was controller output). Gain 33-54°/s/V -> ~150 (fit ran through torque-limited steps). One delay -> two (rest vs moving). Servo ~170°/s (design) -> 340-377.
- Gearing 3:1 -> 1:1 (60/20, 24/72) -> 1:1 (80T->20T, 18T->72T). Ticks/deg 65.738 -> 68.27 -> 44.44. Quadrature -> analog -> quadrature.
- ±190° home forward -> ±200° home back. Voltage compensation on -> off. Hold tolerance 0.15 -> 0.5°.

## Open questions & next experiments
1. Measure the real aim offset on the robot: WIPTest gamepad 2 aim marks (X/B trim, A mark) at several spots, after a clean reloc (T22).
2. Turn the turret 90° by hand at INIT: ~4000 ticks (CPR) and counting up toward +aim (direction)?
3. ±200° by hand with the cable chain in. Re-measure lag, friction, wake delay with Axon Max on the new geartrain.
4. Does the 4 deg / 1.2 s aim gate cost cycles? Compare trigger-to-first-ball with LM3's ~0.8 s.
