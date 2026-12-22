# LM3 (USTXCEGDM3, 2026-12-12) and the whole-robot audit (2026-12-21)

4-1, rank 5, avg 73.6 np, 14 tips, OPR 75.5 (LM2 with geeg: 5-0, rank 1, avg 88 np, OPR 63.4). Results: FTCScout. Logs: RobotLog 2028-06-12
(robot clock). **No logs for M10, M14, M16**: still on the robot if not cleared (`python tools/logs.py move`).

| Match | Result | What decided it |
|---|---|---|
| M3 (11:11 auto, 11:12 TeleOp) | won 101-47 | 1 auto + 3 teleop tips |
| M8 (11:56, 11:57) | **lost 83-100** | a 20-point MAJOR on our alliance; auto stopped early, no auto tip or park |
| M10 | no-show + DQ | 5 balls held/shot instead of 4 (G407), Pranav 12-21 |
| M14 | won 121-41 | 1 + 4 tips, one MAJOR, no TELEOP park |
| M16 | won 63-11 | 1 + 1 tips |

Top losses: M10, the MAJORs (2, 40 pts), slow cycles.

## Why tuning never fixed it

The shot has about +-10-12 deg of aim (45 in) and a speed window, and errors no tuner touches used it up before the gains mattered.

1. **The pose drifts and nothing in a match corrected it** [measured, logs]. Between two relocalizations at the BLUE GARDEN corner (18 clean
   intervals) it was off 4.6 in rms per axis, up to 12.5. Zero relocalizations in M3 or M8. In both the pose ended 4-5 in outside a wall. That is
   5-7 deg of aim at 45 in and a wrong distance, so a wrong flywheel target too. Second signal: with pure forward stick the pose slides 0.018-0.02 sideways per inch.
   The pods read as if ~1-1.5 deg off square, though they are square in the CAD.
2. **Shots went out before the turret arrived** [measured]. Most presses fed at the 0.4 s timeout with 2-6 deg left, some 15-72. Stacked on (1) and on home
   set by eye (+-5 deg), that passes the CELL's window.
3. **The one-motor wheel can't keep up with a burst** [measured]. Balls come 0.145 s apart whatever the intake speed (900-2400); the wheel needs ~0.3 s.
   First balls -1..-25 ticks/s, second -9..-93. In the Sim, with the real wheel, about 1 ball in 5 of a 4-ball burst still missed with the old gate.
   No gain fixes this. Waiting for each ball's dip does part of it (Bursts below); the rest needs a second 1:1 flywheel motor (a heavier wheel alone doesn't help).
4. **The tools were judging the wrong thing** [code]. The Sim simulated geeg and guesses (turret 68.27 ticks/deg against 44.44, wheel 165 against 100
   ticks/s^2 per V, battery 0.035 against 0.1 ohm, balls 0.30 s apart against 0.145), and the Flywheel Autotuner compared gains on the hub's
   20 ticks/s reading steps, so its choices were noise.
5. **Faults that ended a run** [measured]. Pinpoint reads of exact 0; a brownout resets the hub and leaves every output off (21:39: 7 s of
   full stick, nothing moved); one timeout or slow loop stopped a whole auto; a stick release rolled back.
6. **Cycle time** [measured]. 7.7 s between shots, loaded ~3.7 s after the last; the intake pushes on packed balls 28-49% of the match (~15 A against ~9).

## What changed (all sim/unit tested or compiled; **none of it has run on the robot**)

| Cause | Change |
|---|---|
| Drift | pod skew taken out (`POD_*_PER_*`, leaves ~3.1 in of 4.6); **gamepad 1 A = wall snap**; a pose through a wall is pushed back in; 2 Tips fixes its pose on walls it touches |
| Bad reads | `PoseFilter` drops zeros and jumps |
| Early shots | aim gate: 1.5 deg, after 0.4 s 4 deg, after 1.2 s anyway; shooting with the pose unknown rumbles |
| Bursts | feed gate never holds over 0.8 s, first ball/gap times measured on sudoxE, wheel model from its logs; in TeleOp it now waits for the last ball's dip (sim: misses 19.8 -> 11.6%, 0.28 -> 0.40 s a ball) |
| Hub reset | `HubRecovery` sets motors and servos up again |
| Autos | timeouts and slow loops are noted, not faults; dead flywheel encoder feeds after 2.5 s |
| Turret | pulse caps, less push near the travel ends, learned friction in the cutoff, parked past an end swings back |
| Drive | hold drops its integral when the sticks are let go |
| Tuner | Autotuner filters its error 0.08 s before judging |
| Sim | every plant number from sudoxE's logs (`Sim/data/sudoxe_plant.properties`), checked by `SimPlantSyncTest` |

## CAD

Read live in Onshape on 12-21 (sudoxE Main Assy; no mechanism design change since the 12-11/12-12 reads). From the drive center, inches:
- Match the code: pods 3.31 right / 6.55 behind and perfectly square (so the measured skew is the build, or a pod scrubbing), turret axis 0.33 behind,
  72T/18T 3.10 apart, wheels 104 mm at 12:1, plates 7.65, front 7.63, back 7.62, dropdown plates 8.10 down, Flower Bar 13.52, ball exit 5.40 up.
- Didn't match the **Sim**: wheelbase, track, mass, inertia and launcher were still the old robot's or examples. Fixed (MISTAKES M18).
- FIArm up, its linkage sticks 0.18 past the left plate and its bar 0.26 past the right: it can touch a side wall first. Tape-measure it.
- Known mismatch: the CAD's shooter is the two-motor V2, the robot has geeg's one-motor shooter.

## Second tip in 2 Tips

Sim timeline: tip 2 done 26.6 s, parked 28.0 (limit 29.5). It never happened on the robot in six runs, so treat it as unproven.

## Check on the robot, in this order

1. Wheels off the ground: every mechanism, `HubRecovery` quiet. Then a 10 min practice match.
2. Push it 100 in straight along a wall: sideways drift under 1 in. If not, look at the pod mounts, then `python tools/pod_skew.py`.
3. Drive flat against a wall, A: the pose jumps to that wall. Do it once a cycle.
4. One FLOWER's position from two walls (the auto's FLOWER poses were never measured).
5. Drivetrain Autotuner (the drive model is still geeg's) and the robot's weight.
