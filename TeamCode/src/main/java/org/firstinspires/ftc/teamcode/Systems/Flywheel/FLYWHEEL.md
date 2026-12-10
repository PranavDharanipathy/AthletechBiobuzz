# Flywheel + shot system (v1 flywheel)

`main` runs the v1 flywheel: these classes are exactly commit `6b43323`. The two-motor flywheel, ball physics (spin, drag) and
contact-acceleration work are on branch `v2shooter`. Units: wheel ticks/s; ball inches, seconds, field frame.

## Classes
- `Flywheel`: one motor `shooter` (`FLYWHEEL_MOTOR_DIRECTION`), PIDVS + observer + kicks/boosts. Learns first-ball time and ball interval. `lastContact*` = the last ball (speed just before it hit).
- `FlywheelObserver`: carries the hub's late reading to now with the volts sent (coast-only model). Disturbance = load; a reading far under the model while feeding = a contact. Learns `ballDrop`.
- `FeedGate`: holds a ball the wheel won't be inside the shot window for when it arrives.
- `ShotGate`: legacy speed band gate (Blocker).
- `FlywheelVelocityModel`: polynomial fit of the distance -> speed table; `distanceFor` inverts it.
- `ShotSolver`: drag-free arc at `SHOT_LAUNCH_ANGLE_DEGREES` rising `SHOT_RISE_INCHES` (or `SHOT_TIMES_OF_FLIGHT` if filled). Moving shot = equivalent distance d with |goal - v t(d)| = d (bisection); turret aims at goal - v t.
- `CellGeometry`: speed window (slow/fast fraction) through the tipped CELL's pentagon, drag-free arc. `tools/field_geometry.py` matches it when `SHOT_PHYSICS` isn't in the constants.

## Uses
- Shot code uses `getCurrentVelocity()`.
- Goal: each HIVE has 2 CELLs (Scoring +y, Audience -y); Shooter aims at the one facing the robot's half (`HIVE_CENTER_Y`, 3 in hysteresis).
- Tuning: Flywheel Autotuner / Flywheel Manual Tuner (`Tuners/FlywheelAgent/FLYWHEEL_AGENT.md`), SHT (`Tuners/ShooterHyperTuning/SHT.md`).
