# Turret knowledge

learned-through: 2026-12-11
sources: logs/RobotLog, logs/TurretAutotune, tuning-data/match-logs, logs/ShooterHyperTuning

DN = DEV_NOTES entry of that date. Robot data so far is the OLD turret (quadrature, 3:1 then 1:1). sudoxE: none yet.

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
- **T5** [measured] Pushing until the encoder shows motion overshoots ~10°; 50-100 ms pulses move ~0.7°. Short timed pushes, not
  feedback, for the last degrees.
- **T6** [measured] Servos ignore commands ~1.1 s after START (every log). Anything that judges motion must wait.
- **T7** [measured] "Turret points anywhere after auto" (2028-05-15 Preload+Park -> TeleOp, twice): the auto's last frame, written
  at Stop, read pose (0, 0, 0) and that was handed to TeleOp, which then aimed from the field corner until a relocalization. Fixed
  in the handoff (HandoffState), replayed on both logs (HandoffTest).
- **T8** [sim, 32 real match traces] Aim lead hurts: 0 s 49.0% of loops within 2 deg, 0.05-0.18 s 41-45%. The rate feedforward
  already covers the delay. Holding swings while the robot spins fast: 49.0 -> 49.3%, swings unchanged (358 in 32 matches, most
  at low spin). Neither kept. Swing logic isn't the limit.
- **T10** [measured, sudoxE, first data] Turret Autotuner 2028-06-10 20:49 (old app build: no CALIBRATE; stopped in step tuning):
  encoder counts the right way; first count 0.097 s after a 4 V push; breakaway 0.90-1.01 V (old 1.18); 142 deg/s per V (old
  150-162), friction 0.94 V; widest swing 88 deg. At 11.11 ticks/deg the 1.8 V hold would be ~456 deg/s, past any measured top
  speed (340-377), so 44.44 (4000 counts per encoder turn) is very likely right: CALIBRATE to confirm.
- **T11** [measured, sudoxE] First full Turret Autotuner, new build (2028-06-10 20:58, DONE): CALIBRATE 44.672 ticks/deg by eye
  (marks 2 deg off-center, home mark 1 deg) vs exact 44.444 -> 0.5%, so 44.444 kept; aim +1, encoder +1 confirmed. Delay 0.099 s
  (0.112 / 0.086 per kick). Gain 125.7 deg/s per V, friction 0.89 V. Steps 6.93 -> 4.33, match course 9.67 -> 6.40 (60 trials).
  Kept: kp_far 7.92, kp_close 11.29, ki 14.9/13, kd 0.19/0.465, hold 0.486 V, deadband 0.96 deg, pulse +0.17 V / 8 deg zone.
- **T12** [sim, measured sudoxE plant] The Sim turret was the old robot in old ticks (249 deg/s per V at today's ticks/deg vs
  sudoxE's 125.7), hiding two bugs once replaced: (1) friction learning only fired on a full push that moved nothing, so on a sticky
  turret (+15%) creeping pushes never raised it: trim stayed 0 with the turret 6 deg off, holds 1.2-2.4 deg -> fixed (also when a
  full push moves < 1/4 of the error): 0.33-0.71 deg; (2) the CALIBRATE jog shared one adaptive voltage for taps and holds, so a
  hold after many taps ran away (116 deg) -> separate tap/hold voltages: 92 deg, 15 s.
- **T20** [measured, 00:08-00:44 WIPTests] "Settles off by a different amount": (1) home by eye at INIT moves 5-10 deg run to run
  (the cable-chain stop read -177..-187 deg; 1-2 deg within a run, so not encoder slip); (2) travel was -200 but the stop is ~-180:
  driving into it latched the cutoff for 90 s while the encoder still counted; (3) holds: median 0.4-0.6, p90 0.7-1.35, rare 5-7 deg
  pulse-hold stalls. Fixed: travel -175..+200, self re-arm on a proven-alive encoder, absolute home from the analog output (wire it).
- **T19** [measured, 00:25] Pod fix worked (turn leak ~0; 1 deg / 10 in after 190 s); overshoot median 8.4 with the lead. Frictions read
  equal because the servos' deadband dominates (first push 1.12, then ~0.88; kinetic fit >= it, clamped).
- **T18** [measured + Sim] sudoxE dynamics fitted from logs (TurretPlantFit): 339 deg/s, 1785 deg/s^2, coast 1763, dead 0.024 s (replay
  rms 7.54 -> 5.48). WORKED: leading the aim-rate feedforward 0.12 s (Sim overshoot 10.8 -> 4.6). FAILED: an approach speed cap.
- **T17** [Pranav 2026-12-11] "Turret PID tuning is good" = Pranav likes it now, NOT "stop improving". Keep improving the turret
  (turn-stop overshoot, T16) unasked, as switchable, Sim-tested changes that keep today's holding at least as good.
- **T16** [measured] "Turns too much, right direction" = overshoot after robot turn-stops (6-16 deg), not scale (CAD/datasheet/
  calibration all 44.4 ticks/deg): it falls 40-50 deg behind at ~340 deg/s and can't stop within its ~0.1 s delay. Fix: T18.
- **T15** [Pranav, and logs 22:45/23:00] The turret turned with the robot. The 20:58 calibration (left -3931, right +4110, "home" at
  INIT) was read as home BACK; the turret sat FORWARD, so the aim direction came out +1 instead of -1. The encoder (robot +293 deg/s
  -> encoder -281) then meant physically CCW, same as the robot. Fixed: TURRET_AIM_DIRECTION -1; CALIBRATE now marks FRONT
  and derives direction without the code's home (MISTAKES M9). Not yet seen on the robot.
- **T14** [measured, WIPTest 23:00, home forward] Free over -202..+133 deg, then a soft stop at +27 under 5.4 V (slowed over 0.2 s,
  springy, like a cable at the end of its slack); the cutoff latched and the unpowered turret rode with the robot for 6.5 min
  (back-driven 17-38 deg while driving): "not locked on to anything". Not a drive-wheel encoder on the `lf` port (that would count
  thousands of degrees one way). Stops at angles it otherwise crosses (-5.3, -9.5, +27): slip or a snag. Driver re-arm (Y) added.
- **T13** [measured, sudoxE WIPTest 22:45] Two hard stops (-5.3, -9.5 deg encoder) for one obstruction, in a region crossed freely
  earlier: encoder slip suspected. The exact-count stillness test missed a 3 s jam at 5.7 V (flicker); 0.3 deg stillness cuts it.
- **T9** [sim] Dead encoder mid-move: 0.3 s cutoff let it run 200 deg (past the 180 limit); + a fast tier (1 V over breakaway,
  0.22 s) -> 140 deg, from the start 124 -> 99. A strong push counts within 0.11-0.15 s (T1), so 0.22 s keeps ~70 ms margin.
- **T7** [measured] At 0 V it doesn't drift; encoder jitter 0-6 ticks/loop. Sim shake (0.3°) was too strong for this robot. **T8** [weak] Hub servo ports are regulated (no battery term).
- **T9** [measured] Error grows with robot turn rate: 1.6° still, 8° at 10-60°/s, 15° at 60-150°/s, 22° above (match 11-07).
- **T10** [assumed] Most ideas that help mid-travel moves hurt holds and vice versa: test both regimes (steps AND hold course).

## Worked / failed
- Kept: pulse hold (sim 5× fewer swings, half the error); friction trim (15% weak push: holds ~0.5° vs 3-4° off + 13-33° lurches);
  swing hysteresis; end-coast cap (sim hit 209° vs 205° limit); relocalization re-pick (~1 s saved on half the relocalizations);
  dead-encoder cutoff (unplugged encoder once spun it round; dead encoder at 2.6 V ran 476°); aim-rate feedforward.
- Removed: model-based plan controller (complex, never robot-verified); lanyard map (~1 V off with coasting servos); voltage
  compensation; shot gate in autos.
- Rejected in sim: stuck push everywhere (26-39° overshoot), speed loop near target (rings 15-37°), friction learned while moving,
  terminal integral (5-10° overshoot), bandwidth 5/6.5, in-loop error filter, high-pass shake detector, stepping volts up for
  sticky turrets, dead-time correction from a sine test (101 -> 61 ms, wrong).
- Off by default: aim gate; SOTM (aim ~30 in off at 40 in/s, 11-07).

## Cost-benefit
- Controller + engine pure Java, no per-loop allocation; cheap.
- Old autotuner 225 s; DRIVING needed ≥40 s of play. New one shorter (stages in AGENTS.md).
- Analog unwrap needs loops < 75 ms at ~600°/s: any loop freeze (Blaze 150-650 ms) breaks the angle. Loop time is a turret risk.
- Complexity debt: most 11-06 features were sim-only and later deleted. Prefer few features verified on the robot.

## Accuracy & precision
- Match 11-07 (420 s, 13 shots): after the aim stops 3.8° off at 0.5 s, 1.7° at 1 s; 7/10 auto-aimed shots 1-4.6° off;
  turret speed ~55% of aim rate.
- TunerTeleOp robot still: 6/13 shots 4-11° off (landed 4-6° short/past).
- Before pulses: 9.7° swings ~10/s, then 11-12° at 3-5/s (11-11).
- Autotune: score 11.2 -> 4.0; course 16.6 -> 13.2; kept kp far 7.92 / close 9.64, ki close 12, kd far 0.19 (old robot).
- Sim holds ~0.6° (PID and pulse); friction −20%: PID shakes 2.7/s, pulses 0.4/s.

## Superseded
- Breakaway ~2.3 V -> 1.18 V (was controller output, not turret; gains used were ~2× too big).
- Gain 33-54°/s/V -> ~150 (fit ran through torque-limited steps). One delay -> two (rest vs moving).
- Servo ~170°/s at turret (design) -> 340-377 measured.
- Gearing 3:1 -> 1:1 (60/20, 24/72) -> 1:1 (80T->20T, 18T->72T). Ticks/deg 65.738 -> 68.27 -> 44.44. Quadrature -> analog -> quadrature.
- ±190° home forward -> ±200° home back. Voltage compensation on -> off. Hold tolerance 0.15 -> 0.5°.

## Open questions & next experiments
- First Turret Autotuner on sudoxE: CALIBRATE (ticks/deg: 44.44 or 11.11? aim and encoder direction), then delay_seconds and
  gains. The Sim's "fitted" plant is the old robot's in old ticks (1.4% within 2 deg with today's tpd): don't trust it for sudoxE.
1. Done 2028-06-10 (T11). Next: check it holds/tracks in a real TeleOp (Match Load Tuner) and on video.
2. Turn the turret 90° by hand at INIT: ~4000 ticks (CPR) and counting up toward +aim (direction)?
3. ±200° by hand with the cable chain in. Re-measure lag, friction, wake delay with Axon Max on the new geartrain.
4. Does every auto end close enough to home for TeleOp's zero?
5. Profile `turret.ticks_per_degree` still 68.27: update when measured.
