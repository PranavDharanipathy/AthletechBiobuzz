---
name: motor-actuator-models
description: DC motor, gearbox, servo and CR-servo models for FTC - torque/speed/current/back-EMF equations, kV/kS/kA from physics, datasheet vs measured, servo rail behaviour, thermal limits, gear/belt ratios. Use when sizing a mechanism, deriving feedforward, predicting speed/current, or porting to new hardware.
when_to_use: motor constants, stall current, free speed, gear ratio, servo speed/torque, "how fast can it", overheating, new motor or mechanism.
---

# Motor and actuator models

## DC motor (brushed, e.g. goBILDA 5203 bare: 6000 rpm, 9.2 A stall, 0.25 A free, 0.144 N*m stall @ 12 V)
- R = Vnom / Istall (~1.3 ohm); Kt = tau_stall / Istall; Ke = (Vnom - Ifree*R) / w_free (rad/s); Kt ~= Ke in SI.
- Current I = (V - Ke*w) / R; torque = Kt*(I - Ifree). V = duty * Vbus.
- Feedforward from physics: kV = Ke (volts per rad/s at the motor), kS = Ifree*R + friction, kA = R*J/Kt. Measured values beat
  these (friction, belts, gearbox losses): identify on the robot, use physics only to sanity-check (factor 2 off = wiring/ratio bug).
- Through a gear ratio G (motor turns per output turn): w_out = w/G, torque_out = G*eta*torque (eta ~0.8-0.9 per planetary stage).
- **Power peaks at half free speed**; efficiency peaks near free speed. A mechanism living near stall overheats and sags the bus.
- Pushed against the command: back-EMF adds -> current above stall (`power-budget/scripts/power_calc.py pushed`).
- Thermal: stalls of a few seconds are fine, continuous > ~40% stall current heats windings; hot motor = higher R = weaker.

## Servos
- Hub servo ports: regulated 5-6 V rail (not battery), shared, current-limited -> don't voltage-compensate servo commands;
  several stalled servos sag the rail and brown out the others.
- Position servos: internal P loop, no feedback to us; speed spec at no load (Axon Mini ~0.1 s/60 deg at 6 V); under load slower.
  Commanding a position past a hard stop = stall current forever -> heat, rail sag. Keep positions inside measured stops.
- CR servos (turret `lturret`/`rturret`): power -> speed with a big deadband/breakaway, delay ~0.1 s, gains differ per unit;
  they ignore commands ~1.1 s after an OpMode starts. Model as speed = gain*(V - breakaway*sign) with dead time.
- Speed Servo / 1 Speed Servo (FIArm `flower`): faster, less torque; check stall torque vs arm load.

## Ratios and sensors
- Ratios from tooth counts, verified by center distance (AGENTS "Porting"). Turret: 18T -> 72T = 4:1; ELC encoder on the pinion,
  4000 CPR -> 44.44 ticks/deg.
- Encoder CPR from the datasheet, then check on the robot (turn N times, count).

## Where numbers live
Profile DB `Sim/data/robot_profile.db` (`drive.motor_*`, `launcher.*`, source kinds), `Sim/.../physics/` (motor, battery,
projectile), `REALITY.md` (as-built values), `FTC.md` (hardware). Measured beats manual beats sim beats placeholder.
