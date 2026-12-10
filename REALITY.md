# REALITY.md

The robot as built (sudoxE, V2), how we build it, and where it differs from the CAD. The CAD numbers and their derivations are
in DEV_NOTES (2026-12-01 / 12-06 sudoxE entries). **A value from the user or the robot beats the CAD: record it here, with the
date, the same turn it goes into Constants** (CONTEXT.md duty 2).

## How we build

1. Design in Onshape (doc `3db883199cbbc6a4de3fb1aa`, Main Assy). Agents read it through the API / Chrome (login needed).
2. Build, then bring up one device at a time (`Testing/Spin*`, `DropdownTest`), then **`Testing/WIPTest`** with everything that
   works.
3. Measure on the robot: directions, servo positions, pod offsets, ranges. Pranav reports them; they go here and in Constants.
4. Tune with the robot running at match load: turret autotuner, flywheel agent/human tuner, SHT, then logs + video
   ([docs/TUNE_LOOP.md](./docs/TUNE_LOOP.md)).
5. Repeat when the CAD or the robot changes (AGENTS.md "Porting the code").

## Measured / told (beats CAD)

| What | Value | Source, date |
|---|---|---|
| Drive directions | lf FORWARD, rf REVERSE, lb FORWARD, rb REVERSE | Pranav 2026-12-09 |
| Pinpoint pods | xPodOffset −3.31, yPodOffset −6.55 | CAD 12-06 (not yet robot-checked); directions: Pinpoint tuner |
| Blocker | FORWARD, clear 0, block 0.29 | Pranav 2026-12-08 |
| Intake | 2 motors opposite ways, encoder on `leftintake`; left REVERSE, right FORWARD; free speed ~2440 ticks/s at full power; tuned 2300, PDF {0.001, 0.00002, 0.00044} (runs ~full power) | Pranav 2026-12-08/09 (`c1a70a1`); monitor 12-09 |
| Dropdown | both REVERSE, down 0.0, up 0.13 | Pranav 2026-12-09 |
| FIArm (`flower`) | FORWARD, up 0.8, shooting 0.6 (precaution), flower-feed 0.222 (dropdown goes up then) | Pranav 2026-12-09 |
| Flywheel voltage filter | sample period 0.026 s, tau 0.040 s (read 2.54 ms, sag seen 2.03 V, 781 samples; tracking 0.072 V vs 0.067 V at 0.020 s: reads kept under the loop budget) | Voltage Filter Tuner 2026-12-10 |
| Flywheel tuning | kp_far 0.112, kp_close 0.101, kd 0.00039, kv 0.0046, ks 0.21, accel 120/V, coast 1.15 V, observer lag 0, table +39 (1489..1559); burst push/lift left 0 (no effect: motor maxed) | Flywheel Autotuner 2026-12-10 (`FlywheelAgent/agent/20280610-011056`) |
| Flywheel | code: v1, one motor `shooter`, FORWARD | Pranav 2026-12-08 ("for now we will use the v1 flywheel") |

## How we look (for finding us on a livestream)

Unknown yet: bumper/flag colours, shape, team number placement. Fill it from the first match video (MATCH_REVIEW.md step 4).

## Differs from CAD / unknown

- **Flywheel**: CAD has 2 motors on 20T->40T belts (2:1). `main` runs the v1 one-motor code; whether the robot has one or two
  motors fitted right now is unknown: ask before changing flywheel hardware code. Two-motor code is on `v2shooter`.
- **Dropdown / FIArm**: CAD linkage dead points gave degree math; replaced by measured plain positions (above).
- **Turret travel** ±200° is unchecked: the cable chain isn't constrained in CAD. Check by hand with wiring in.
- **Turret encoder home volts** (`TURRET_ANALOG_HOME_VOLTS`) not measured yet.
- Hub ports, firmware versions, servo programming (ranges/modes): not recorded yet (FTC.md).
- Drive model, Pedro constants, flywheel gains/table: still the old robot's until re-tuned on sudoxE.
