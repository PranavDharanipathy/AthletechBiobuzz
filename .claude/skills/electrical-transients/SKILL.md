---
name: electrical-transients
description: Software design against electrical transients - voltage spikes/dips when the robot is pushed or reverses, back-EMF/regen, ESD from field tiles, hub/USB/I2C disconnects and resets, encoder zeroing. Use when writing code that must survive hits, pushes, ESD, brownouts or reconnects.
when_to_use: robot reset or lost a device mid-match, pose jumped to 0, encoder jumped, I2C sensor froze, "static", "disconnect", pushed by an opponent.
---

# Electrical transients

These can't be modelled per event; design so none of them hurts. The Sim models their rates (`Sim/undeterminables`:
`Disconnects`, `ChargeSim`, `Electrostatics`, `TileChargeGrid`, `RobotCharge`; `sim esd`, `predict disconnect`), the code
must survive any single one.

## What happens
| Event | Electrical effect | What software sees |
|---|---|---|
| Pushed against drive command | back-EMF adds to supply: current > stall, bus dips | voltage dip, drive weak, possible brownout |
| Pushed faster than command / sudden reversal | regen: current flows back, bus can rise | brief voltage spike; fine for NiMH, still a transient |
| Hit / wall slam | current surge, connector micro-break | single-loop sensor garbage, hub reset if a connector opens |
| ESD (dry carpet tiles, low humidity) | discharge through frame to electronics | I2C lockup, USB camera drop, hub reboot, Wi-Fi drop |
| Brownout | hub resets | encoder counts zero, motor modes default, Pinpoint pose (0,0,0), servos limp |

## Rules (code that survives)
1. **Never trust a single sample.** Reject impossible jumps: encoder delta > what the mechanism can move in dt, pose jumps
   faster than the robot drives, voltage under 4 V or over 15 V. Hold the last good value; count rejections; log them.
2. **Detect resets explicitly:** encoder suddenly ~0 from far away, `getMode()` not what you set, Pinpoint status not READY.
   Then re-apply modes/directions, re-zero relative offsets (turret: `TurretBase.continueFrom` logic), and flag it. Never
   let a reset look like motion to a controller (a turret saw "home" and drove into the cable chain = why the hard limit exists).
3. **Cutoffs latch, recovery is deliberate:** the turret dead-encoder cutoff latches; re-arm by driver (gamepad 1 Y) or proof of
   life (2 deg of counts with nothing pushing). Copy that pattern for any new actuator with a sensor.
4. **Timeouts on everything that waits on a sensor** (autos: path timeouts, shot timeouts). A lost device must not freeze a state machine.
5. **Device optional:** code must run (degraded) with the camera/IMU/distance sensor gone. Null/invalid -> fall back, never throw in loop.
6. **No integrator through a transient:** freeze I when the measurement was rejected or the voltage dipped under a floor.
7. **I2C is the fragile bus:** one read per loop max per device; a lockup shows as a frozen value (same reading for N loops while
   commanded to move) -> flag stale, don't feed it to control.
8. **Mechanical/ESD mitigation is outside code** but mention it: frame grounding strap per the manual's rules, ferrites on
   long sensor cables, strain relief, anti-static spray on tiles is not ours to do.

## Check a change
Run the `robustness-audit` skill on the diff; for logs use `log-power-analysis`. Events land in `events.tsv`
(`tools/robot_log.py events RUN`).
