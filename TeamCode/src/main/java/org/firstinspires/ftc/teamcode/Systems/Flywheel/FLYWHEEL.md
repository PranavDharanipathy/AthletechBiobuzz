# Flywheel + shot system (v1 flywheel)

`main` runs the v1 flywheel (one motor, v1 gains/table) with `v2shooter`'s observer plant and shot predictor (ported 2026-12-10).
The two-motor flywheel stays on branch `v2shooter`. Units: wheel ticks/s; ball inches, seconds, field frame, z up.

## Classes
- `Flywheel`: one motor `shooter` (`FLYWHEEL_MOTOR_DIRECTION`), PIDVS + observer + kicks/boosts. Learns first-ball time and ball interval. `FlywheelEncoderCheck`: a reading that falls to ~0 faster than the wheel can, or ~0 while pushed, runs feedforward only (no blind full power) until it reads near target again (evolution F28). `lastContact*` = the last ball (`Speed` = what it got, `WheelSpeed` just before, `Accel`).
- `FlywheelObserver`: carries the hub's late reading to now with the volts sent (coast-only model). Disturbance = load; a reading far under the model while feeding = a contact. Learns `ballDrop`.
- `FeedGate`: holds a ball the wheel won't be inside the shot window for when it arrives. In TeleOp and the SHT it also waits for the dip of a ball still on its way (`FEED_GATE_WAIT_FOR_DIP`, `configure`); autos don't.
- `ShotGate`: legacy speed band gate (Blocker).
- `FlywheelVelocityModel`: polynomial fit of the distance -> speed table (cubic: it dips ~42 in, docs/FLYWHEEL_TABLE.md); `distanceFor(v, extra, near)` inverts it on the side of the dip `near` is on (a speed a bit under the dip -> the dip).
- `BallFlight`: the ball in the air (below). One per `ShotSolver`; `CellGeometry` shares it in Shooter.
- `ShotSolver`: moving-shot aim, flight time, miss gate.
- `CellGeometry`: speed window (slow/fast fraction of the aim-point speed) through the tipped CELL's pentagon.

## Uses
- Goal: each HIVE has 2 CELLs (Scoring +y, Audience -y); Shooter aims at the one facing the robot's half (`HIVE_CENTER_Y`, 3 in hysteresis).
- Tuning: Flywheel Autotuner / Flywheel Manual Tuner (`Tuners/FlywheelAgent/FLYWHEEL_AGENT.md`), SHT (`Tuners/ShooterHyperTuning/SHT.md`).

## What the ball gets (acceleration)
- A ball rides the wheel `FLYWHEEL_CONTACT_SECONDS` (~0.04 s) and leaves with the wheel's mean speed over it.
- Observer contact speed = wheel just before + 0.5 * accel (last 30 ms slope) * contact time. `predict` = mean over the contact.
  `felt()` = the same for a ball touching now.
- Rule: anything about the shot uses `getBallSpeed()` (due ball if feeding, else now) or `getBallSpeedIn(s)`. `getCurrentVelocity()`
  is for control/display only.
- Sim (`contactSpeedIsWhatTheBallGets`): code vs true ball speed 14.8 -> 11.7 ticks/s, with the observer lag matching the plant.

## The ball in the air (`BallFlight`)
- Launch at `SHOT_LAUNCH_ANGLE_DEGREES` from aim height - `SHOT_RISE_INCHES` (48.58, v1), plus robot velocity. RK4, 0.01 s.
- Drag: 0.5 rho Cd A / m. Backspin: spin ratio r w / v = `SHOT_SPIN_RATIO`, decays over `SHOT_SPIN_DECAY_SECONDS`. Lift coeff =
  `SHOT_LIFT_MAX` (1 - exp(-ratio / `SHOT_LIFT_SPIN_SCALE`)), across the path.
- Still-shot table rebuilt only when a `SHOT_*` constant changes (~80 ms desktop, ~10x on the Control Hub).
- `SHOT_PHYSICS` off = old drag-free arc exactly. Mass, Cd, lift, spin are estimates: weigh POLLEN, measure flight time on video.
- `tools/field_geometry.py` `Flight` is the same model. Keep them equal; `FlywheelBurstTest.cellGeometryMatchesTheTool` checks.

## Aim (`ShotSolver`)
- The table is truth for still shots. Moving shot = solve launch speed + heading that brings the ball down through the aim height
  on the goal, then turn that speed back into its still distance for the table.
- Damped Newton on (speed, heading); seeds: last loop's answer, virtual-goal guesses, then an 8 x 9 scan (only when driving hard).
- No solution -> aims as if still, `converged = false`, logged `shooter.shot_solved`.
- Turret aims along the solved heading: `virtualGoal` = turret + (aimX, aimY).
- `missInches`: launches along the last heading at the ball speed's table distance; + long, - short.
