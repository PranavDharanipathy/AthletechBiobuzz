# FLYWHEEL_TABLE.md — how sudoxE's distance -> speed table was made (2026-12-11)

`ShooterConstants.FLYWHEEL_DISTANCES / VELOCITIES` (33-72 in, cubic fit). Reproduce: `python -I tools/flywheel_table.py table`.

## The robot
- sudoxE carries geeg's **undershooter** (geeg doc `231d0d2ccd57c7da2e3d018d`: "Undershooter MS" sketch, Main's "Assembly 2"): one
  6000 rpm motor 1:1, 72 mm wheels on top, the ball pinched under them. It sits **flat on the turret plate** (Pranav).
- CAD bounding boxes (12-11): geeg turret plate top 8.02 in off the tiles, sudoxE's 6.09 in. Wheel axle 2.08 in above the plate.
  So every exit point is **1.93 in lower** on sudoxE than on geeg.
- Pinched under a wheel whose bottom is 0.665 in above the plate, a 2.8 in ball's center is ~0.69 in **below** the plate top:
  exit ~5.40 in off the tiles on sudoxE (the fit below lands on the same number).
- The suppressed geeg "Shooter Assy" is the old over-shooter with a servo hood (its 39 deg exit can't reach the CELL); not used.

## Method
1. **Geeg's LM2 table** (commit `8042619`, 36-58.8 in, 1450-1520) is the truth: it went 5-0 on geeg.
2. **Ball flight** (`field_geometry.Flight` = `BallFlight`: drag, no spin) through the CELL's aim point (top middle, z 60.09) on
   **either side of the peak**. Close in the ball still rises when it reaches the opening; it can enter rising below ~60 deg.
3. For each launch angle / exit point: fit wheel = exp(c + gain ln launch speed) to geeg's table at geeg's exit, then solve the
   same at sudoxE's exit. Add one constant k so 52-58.8 in matches the old table (+9), which Pranav saw score ("far good").
4. 69 deg, exit −0.69 in: geeg table rms 7.8 ticks/s, **k = −5** (flight alone predicts the far end within 5 of what was tuned
   by hand).

## Evidence for the angle
- Geeg's table is flat 36-42 in: the speed bottoms out where the peak just reaches the aim height (2h / tan angle) -> 68-70 deg.
  Under 66 deg the table can't be explained (gain <= 0), over 72 its flat end fits worse (rms 11-14).
- Geeg video (sht-20280515, 35 scored balls, 38-54 in): scored balls flat against distance with the 68-72 deg model
  (−0.2 ticks/s per in, scatter 6); 66 deg leaves +0.9/in. Scored −3..+21 from the model, long +33 median, short −88.
- Pranav, sudoxE with the old table: **close short, far good**. Only <= 70 deg makes the lower exit hurt close shots.

## Why the old table failed close
- It was fit with a **line**: speed fell toward close (1440 at 33 in), but the needed speed **rises** closer than ~42 in.
- And the exit is 1.93 in lower: the dip moves out ~1.5 in and the close side steepens.

## Uncertainty (68-70 deg, exit −0.69..+0.71)
- ±42 at 33 in, ±19 at 36, ≤7 from 39 to 60, ±9..23 from 63 to 72. Under ~33 in the ball meets the opening rising at 33+ deg:
  expect misses whatever the speed.

## Not done / next
- `SHOT_LAUNCH_ANGLE_DEGREES` / `SHOT_RISE_INCHES` stay 72 / 48.58: BallFlight's still table is the coming-down crossing only,
  so 69 / 54.69 would push its shortest shot from 32 to 43 in and break moving-shot solves (SOTM is off, so matches don't use it).
  Needs: BallFlight with near-peak rising entries.
- The undershooter spins the ball forward (topspin, pushes down); the code's lift is backspin. Size unmeasured.
- Check on the robot: Interpolation Tuner at ~34, ~42 and ~66 in (the widest bands). A side slow-mo video measures the angle.
