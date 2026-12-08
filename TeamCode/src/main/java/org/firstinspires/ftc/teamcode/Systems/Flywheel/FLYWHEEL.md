# Flywheel + shot system

Units: wheel speeds in motor ticks/s; ball in inches, seconds, field frame, z up. Field numbers: docs/FIELD.md. History: DEV_NOTES.

## Classes
- `FlywheelActuator.kt`: `shooter` + `shooter2`, same power always, throws without two different motors. No speed getters.
- **Speed is observed on `shooter` only** (the `Encoder` on `getEncoderMotor()`, also the voltage sensor's hub). `shooter2` is written, never read.
- `Flywheel`: PIDVS + observer + kicks/boosts. Learns first-ball time and ball interval. `lastContact*` = the last ball. `firstBallTrim` (`FLYWHEEL_FIRST_BALL_TRIM`, 0 = off): added to the aim until a burst's first contact.
- Model, identification and the agent tuner: `Tuners/FlywheelAgent/FLYWHEEL_AGENT.md`.
- `FlywheelObserver`: carries the hub's late reading to now with the volts sent (coast-only model). Disturbance = load; a reading far under the model while feeding = a ball contact. Learns `ballDrop`.
- `FeedGate`: holds a ball the wheel won't be inside the shot window for when it arrives (predicts with `Flywheel::predictVelocity`).
- `ShotGate`: legacy speed band gate (Blocker, `SHOT_GATE_ENABLED`).
- `FlywheelVelocityModel`: polynomial fit of the distance -> speed table; `distanceFor` inverts it.
- `BallFlight`: the ball in the air (below). One per `ShotSolver`; `CellGeometry` shares it in Shooter.
- `ShotSolver`: moving-shot aim, flight time, miss gate.
- `CellGeometry`: speed window (slow/fast fraction of the aim-point speed) through the tipped CELL's pentagon.

## What the ball gets (acceleration)
- A ball rides the wheel `FLYWHEEL_CONTACT_SECONDS` (~0.04 s: ~4.4 in hood arc at ~half exit speed) and leaves with the wheel's mean speed over it.
- Observer contact speed = wheel just before + 0.5 * accel (last 30 ms slope) * contact time. `predict` = mean over the contact, the ball's own drop excluded (the table holds the usual one). `felt()` = same for a ball touching now.
- Rule: anything about the shot uses `getBallSpeed()` (due ball if feeding, else now) or `getBallSpeedIn(s)` (e.g. `firstContactSeconds` before opening the blocker). `getCurrentVelocity()` is for control/display only.

## The ball in the air (`BallFlight`)
- Launch at `SHOT_LAUNCH_ANGLE_DEGREES` from aim height - `SHOT_RISE_INCHES`, plus robot velocity. RK4, 0.01 s.
- Drag: 0.5 rho Cd A / m. Backspin: ball rolls between wheel and still hood, spin ratio r w / v = `SHOT_SPIN_RATIO` (pure roll = 1), axis = heading x up, decays over `SHOT_SPIN_DECAY_SECONDS`. Lift coeff = `SHOT_LIFT_MAX` (1 - exp(-ratio / `SHOT_LIFT_SPIN_SCALE`)), across the path.
- On a 72 deg lob lift points mostly backward going up: more speed needed, longer flight than drag alone.
- Still-shot table: from the slowest launch that reaches the aim height (bisection), fine steps there (distance changes fastest), then 3 in/s, to 700 in/s. Rebuilt only when a `SHOT_*` constant changes (~80 ms desktop, ~10x on the Control Hub).
- `SHOT_PHYSICS` off = old drag-free arc exactly. Mass, Cd, lift, spin are estimates: weigh POLLEN, measure flight time on video.
- `tools/field_geometry.py` `Flight` is the same model. Keep them equal; `FlywheelBurstTest.cellGeometryMatchesTheTool` checks.

## Aim (`ShotSolver`)
- Goal: each alliance HIVE has 2 CELLs (field CAD Cell (Scoring) opens +y, Cell (Audience) -y). Shooter aims at the one facing the robot's half (`HIVE_CENTER_Y`, 3 in hysteresis); the driver nudge moves that one.
- Shooter takes the flywheel distance from the lead pose (where the turret will be when the speed is there), the aim from the turret now.
- The table is truth for still shots. Moving shot = solve launch speed + heading that brings the real ball down through the aim height on the goal, then turn that speed back into its still distance (`stillDistance`) for the table.
- Damped Newton on (speed, heading), finite-difference Jacobian, steps halved until the miss shrinks. Seeds: last loop's answer (~2 iterations), virtual-goal guesses at 1, 0, 0.5, 1.5, 0.25 of a still shot's flight time, then an 8 x 9 scan (only when driving hard).
- No solution (fast toward a close goal: throw shorter than any 72 deg shot; fast away: beyond the table) -> aims as if still, `converged = false`, logged `shooter.shot_solved`.
- Turret aims along the solved heading: `virtualGoal` = turret + (aimX, aimY), aim = equivalent distance away.
- `missInches` launches along the last heading at the ball speed's table distance; + long, - short, along the goal line.
- `SOTM_TIME_SCALE` scales the robot velocity the solve counts.

## Window (`CellGeometry`)
- Aim speed = still speed for the reach; bisect the speed ratio (+-0.3, 9 steps) for where the ball's crossing of the CELL plane stays 1.4 in inside the pentagon.
- Reused while the turret moved < 1 in, or < 6 in within 0.1 s.

## Cost (desktop): two solves + miss ~110 us/loop; window ~250 us when recomputed.
