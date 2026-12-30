# Flywheel + shot system (two motors, 2026-12-29)

Motors `shooter` + `shooter2`, 1:2 (`FLYWHEEL_MOTOR_TO_WHEEL` 0.5), both FORWARD. All speeds are WHEEL ticks/s (28 a turn).
**Nothing has run on the new shooter.** Constants are guesses until the Autotuner and Shot Tuner pass (`Tuners/FlywheelAgent/FLYWHEEL_AGENT.md`).

## Wheel model (`FlywheelModel`, one for observer, feedforward, tuner, Sim)
- V = power x battery. Power > 0: drive = V - ks - load - kv w, softly clipped at 0 over `softness` (a PWM motor can't brake).
  Power 0: coasts. Negative power: hub brake.
- accel = `accelPerVolt` x (drive - friction), friction = f0 + f1 (w/1500) + f2 (w/1500)^2 volts. Feedforward = `holdVolts(aim, 0)` + observer load.
- Gains from A = accelPerVolt: kpClose 10.5/A, kpFar 15.8/A, kd 0.041/A. Total volts never below 0 (`FLYWHEEL_BRAKE` off).
- Old-shooter logs, replayed (fit on IDENTIFY only): 0.3 s-ahead rms 47 -> 10 ticks/s, another day 37 -> 11; one log got a bit worse.

## Classes
- `Flywheel`: both motors (`FlywheelActuator`), PIDVS + observer. Counts, live model (`getModel` / `setModel`), overspeed cut at 2400.
  `FlywheelEncoderCheck`: dead reading = feedforward only, never blind full power.
- `FlywheelSpeedReader`: average of both encoders. One dies (even silent from INIT) = runs on the other and every flywheel
  OpMode says which cable. A backward encoder 2 is never used.
- `FlywheelObserver`: carries the late reading to now with the volts sent; load = disturbance; a dip far under the model = a ball.
- `FlywheelCounts` (`FLYWHEEL_COUNT_OBSERVER`, on): the observer's speed comes from both encoders' counts and when they were read (`HubReads` dates the
  bulk read), not the hub's 50 ms speed. A count no wheel can make (failed read = zeros, hub reset, skips) is left out. Contacts still come from the hub speed.
  Balls 0.08 s apart count as two. With one encoder the contact drop is 52, not 38, and fewer balls are seen (68-76%, Sim).
- `FeedGate`: holds a ball the wheel won't be in the window for. TeleOp waits for the last ball's dip; autos don't.
- `ShotGate`: legacy band gate. `FlywheelVelocityModel`: cubic through the distance table (speed vs distance is U-shaped).
- `BallFlight` (ball in the air), `ShotSolver` (moving-shot aim), `CellGeometry` (speed window through the CELL pentagon).
  All handle a ball entering still rising or near its peak.
- `ShotTableFit`: distance -> speed from counted balls (posterior over launch angle 58-76 deg and exit gain), on `ShotLaunchGrid`
  (made by `python -I tools/shot_table.py grid`; rerun if `BallFlight` or `field_geometry.py` `Flight` changes).

## What the ball gets
- A ball rides the wheel `FLYWHEEL_CONTACT_SECONDS` (0.04) and leaves with the mean speed over it.
- Anything about a shot uses `getBallSpeed()` / `getBallSpeedIn(s)`. `getCurrentVelocity()` is control/display only.

## Feeding (Sim only)
- Balls ~0.115 s apart, feed 2300. Balls outside the window, 4-ball bursts: no gate 45%, old gate 28%, wait for dip 17%;
  0.31 s a ball instead of 0.16. `FEED_GATE_UNSEEN_MARGIN` 34 is from the old wheel, probably too careful.

## Ball in the air
- Launch `SHOT_LAUNCH_ANGLE_DEGREES` 72, `SHOT_RISE_INCHES` 49.02, plus robot velocity, RK4 with drag and backspin lift (`SHOT_*`).
  Angle, exit height, mass, Cd, lift, spin are guesses. After a Shot Tuner run the gate windows still assume 72.

## Aim
- The table is truth for still shots. A moving shot solves launch speed + heading, then turns the speed into its still distance.
  No solution = aims as if still (`shooter.shot_solved`). Goal = the CELL on the robot's half (3 in hysteresis).

## Code vs tools
- `tools/field_geometry.py` `Flight` = `BallFlight`; `tools/shot_table.py fit` = `ShotTableFit`. Keep them equal.
