---
name: control-theory
description: Control theory for FTC mechanisms - discrete PID with real dt, feedforward (kS/kV/kA, gravity), dead time and phase margin, cascade loops, anti-windup, friction/Stribeck, gain scheduling, observers. Use when designing or changing any controller (turret, flywheel, drive hold, intake, arm) or deciding why one rings, overshoots or is sluggish.
when_to_use: "PID", "feedforward", "oscillates", "rings", "overshoot", "sluggish", "stability", "phase margin", controller design, kp/ki/kd questions.
---

# Control theory (applied to this robot)

## Key rules
1. **Feedforward does the work, feedback fixes the rest.** u = kS*sign(v) + kV*v + kA*a (+ gravity) + PID(error). Identify
   kS/kV/kA from data (`motor-actuator-models`, `controller-tuning`). A good FF lets kp be small = robust to delay.
2. **Delay sets the ceiling.** Dead time L costs 360*f*L degrees at frequency f. Here L = actuator delay (turret ~0.12 s,
   drive ~0.17 s) + measurement lag (hub velocity ~35 ms late) + dt/2 (sample-and-hold) + up to one more dt if the command is
   written late in the loop. Crossover must stay well below 1/(4L) Hz. More kp past that only rings (turret rang +-10 deg at ~3 Hz
   -> `TURRET_KP_SCALE` 0.7).
3. **Check margins before the robot**: `scripts/loop_margin.py` (below). PM >= 45 deg ok, 30-45 thin, < 30 rings.
4. **Discrete on real dt:** integrate/differentiate with measured dt, clamp dt (`loop-timing-dt`).
5. **Derivative on measurement, filtered** (EMA, tau ~ 2-5 dt). Raw D on a 33 Hz encoder is noise -> volt flips (shake).
6. **Anti-windup:** clamp I; integrate only in a zone near the target (repo: zoned ki with smash); stop integrating when output
   saturates or the actuator is cut off / voltage dips; reset I on setpoint jumps if it fights.
7. **Friction:** stiction breaks small moves (Stribeck). Options: kS push signed by commanded velocity, full breakaway only
   while measured still, deadband when aim still, or timed pulses (turret pulse hold). A pure PID stalls short then lurches.
8. **Cascade** (position -> velocity -> volts) only when the inner loop is >= 3-5x faster than the outer. At 33 Hz with 0.12 s
   delay there is no room for a real inner velocity loop on the turret: it's position PID -> speed -> volts via gain + FF.
9. **Gain schedule** by error size (far/close kp) or speed; blend smoothly, never switch gains in a step on a moving system.
10. **Predict the measurement forward** by the delay before computing error (`TURRET_PREDICT_SECONDS`), and lead feedforward by
    actuator delay (`TURRET_FEED_LEAD_SECONDS`). That buys phase without raising gain.
11. **Saturation and rate limits are part of the plant**: plan trajectories (motion profiles, decel before travel ends) instead
    of asking the PID to do it.
12. **One-sided actuators** (the flywheel only coasts at power 0, ~100 ticks/s^2; any negative power brakes it hard, evolution F42+, and is off by default): overshoot is slow to correct, avoid it. Use an
    observer + model, approach from below, and don't integrate through ball contacts.

## Tool: loop_margin.py
```
python -I .claude/skills/control-theory/scripts/loop_margin.py margins --plant pos --K 40 --tau 0.08 --dead 0.12 --kp 0.12 --dt 0.029 0.042 0.077
python -I .claude/skills/control-theory/scripts/loop_margin.py maxkp   --plant pos --K 40 --tau 0.08 --dead 0.12 --dt 0.03 --pm 45
python -I .claude/skills/control-theory/scripts/loop_margin.py step    --plant vel --K 150 --tau 0.4 --kp 0.01 --ki 0.05 --kf 0.00667 --dead 0.035 --dt 0.03 --jitter 0.029 0.049 0.077
```
`--plant vel`: K/(tau s+1) (speed per volt); `pos`: K/(s(tau s+1)). `--late` adds a dt of delay (write at loop end).
`step --assume-dt 0.01` shows the fixed-dt integral bug. Exit 1 = still oscillating, 2 = diverged.
Examples: pos K=40 tau=0.08 dead=0.12: max kp for 45 deg = 0.096; kp 0.12 -> PM 35 (29 ms loops) -> 29 (77 ms loops) and
51% step overshoot. Jitter alone eats margin.

## Repo controllers (read the md before changing)
Turret `Systems/Turret/TurretController` (TURRET.md, `evolution/turret.md`); flywheel `Flywheel` + `FlywheelObserver` + `FeedGate`
(FLYWHEEL.md, `evolution/flywheel.md`); drive hold `DriveController`; intake `IntakeMotor` (INTAKE.md). All pure Java, run in
the Sim (`TurretControllerTest`, `FlywheelBurstTest`, ...): change -> sim test -> robot. Use `controller-tuning` for numbers.
