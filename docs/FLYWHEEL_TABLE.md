# FLYWHEEL_TABLE.md — distance -> speed table

`ShooterConstants.FLYWHEEL_DISTANCES / VELOCITIES` (33-72 in, degree 6 fit, WHEEL ticks/s).

## New two-motor shooter: tuned table (2026-12-29, Shot Tuner 20280629-185540)
- Balls: 45.4 in at 1472 and 1459: 8 of 8. 66.3 in at 1469: 4 of 4; at 1582: 1 in, 3 long. 33.1 in stopped early: taken as 4 of 4 at 1950 (Pranav).
- Fit: hood **59°**, exit gain **0.50**. If the 33 in balls really left at 1965-1980 the table moves 14 at most. The 54 in check wasn't shot.
- Steep under 40 in (1570 at 39, 1966 at 33), where a cubic is 49 off and degree 6 is 4 off. Held flat past 0.5 in outside the table.
- **Shoot from 42-72 in.** Closer needs 1500-1970, which the dragging belts can't always hold (1620-1790 at full power before one let go), and off to the
  CELL's side (over ~50°) nothing goes in under ~42 in.

## The starting table before it (predicted)
Reproduce: `python -I tools/shot_table.py table` (`--angle A` once the hood angle is known).
- Ball flight (`field_geometry.Flight` = `BallFlight`) to the CELL, averaged over launch angles 60-76°; launch speed = eta x
  wheel surface speed, eta ~0.485 (guess, plausible 0.42-0.53; rolling on a fixed hood = 0.5).
- Sim only: untuned it puts ~35% of balls in. Tune it before trusting it.
- **Tune:** OpMode "Flywheel Shot Tuner": counted bursts (SHORT / IN / LONG) at 45, 66 and 33 in, then a check set at ~54 (66% must
  go IN). `ShotTableFit` fits launch angle and exit gain; the next build writes the table (once per run).
- By hand from counts: `shot_table.py fit counts.csv`, `shot_table.py next counts.csv DISTANCE`.
- `shot_table.py grid` rewrites `ShotLaunchGrid.java`; rerun it if `BallFlight` / `Flight` changes.

## Old one-motor shooter (2026-12-11), superseded
sudoxE's undershooter: table from geeg's LM2 table (commit `8042619`) moved by ball flight to exits 1.93 in lower; fitted 69°
(68-72). Its script (`flywheel_table.py`) is deleted; details in git history.
- Speed vs distance bottoms out near ~42 in (the peak just reaches the aim height) and **rises** closer: a line can't fit it.
- 35 scored geeg video balls: launch speed 0.494 x wheel surface speed (flight computed, not filmed).
- The undershooter spins the ball forward (topspin); the code's lift is backspin. Size unmeasured.
