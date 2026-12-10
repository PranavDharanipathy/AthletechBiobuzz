# Turret knowledge

learned-through: 2026-12-10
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

## Lessons
- **T1** [measured] Command -> motion ~110-130 ms from rest (90-150 earlier); braking while moving bites in one loop. This dead
  time is THE limit: tracking caps near 50% of loops within 2° (sim on real traces). Only faster loops/less delay beat it.
- **T2** [measured] Torque-limited above ~4.4 V: ~1500°/s², top 340-377°/s; volts->speed is linear only at low volts.
- **T3** [measured] Slowing: forward-under-friction coasts 500-830°/s²; 0 V ~1500°/s²; reverse brakes 1300-7000°/s².
- **T4** [measured] Stick-slip: breakaway ≈ kinetic friction ~1.18 V, drifts ~0.2 V day to day (0.98 V another day). Speed/volt
  150-162°/s/V. So thresholds must be relative to breakaway and friction learned live.
- **T5** [measured] Pushing until the encoder shows motion overshoots ~10°; 50-100 ms pulses move ~0.7°. Short timed pushes, not
  feedback, for the last degrees.
- **T6** [measured] Servos ignore commands ~1.1 s after START (every log). Anything that judges motion must wait.
- **T7** [measured] At 0 V it doesn't drift; encoder jitter 0-6 ticks/loop. Sim shake (0.3°) was too strong for this robot.
- **T8** [measured, weak] Hub servo ports are regulated: logs fit slightly better without a battery term.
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
- Gearing 3:1 -> 1:1 (60/20, 24/72) -> 1:1 (80T->20T, 18T->72T). Ticks/deg 65.738 -> 68.27 -> 44.44. Quadrature -> analog.
- ±190° home forward -> ±200° home back. Voltage compensation on -> off. Hold tolerance 0.15 -> 0.5°.

## Open questions & next experiments
1. Re-run the Turret Autotuner on sudoxE (`TunedConstants` gain is in ticks; every friction/gain/kp above is the old robot's).
2. Measure `TURRET_ANALOG_HOME_VOLTS`; check analog ends (0/3.3 V) and the 5-tick deadband at the wrap.
3. ±200° by hand with the cable chain in. Re-measure lag, friction, wake delay with Axon Max on the new geartrain.
4. Does pulse hold carry over to the analog encoder's resolution/noise? Does the 45° start rule hold after every auto?
5. Profile `turret.ticks_per_degree` still 68.27: update when measured.
