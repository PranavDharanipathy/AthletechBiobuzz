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
| Field (official CAD am-5850, 12-11) | tiles ±70.58 in from the center = 141.17 in wall to wall; walls 1.42 in inside the code's 0/144 (`FIELD_WALL_INSET`); HIVE x 59.26 / 84.76 (code 59.25 / 84.75); CELL y depends on the HIVE arm's tilt | relocalization and the 6 autos' back-on-wall STARTs now include it (9.04 / 134.96, were 7.62 / 136.38) |
| Robot outline (12-11 CAD) | frame front 7.63, back 7.62, sides 7.65 (outer plate; wheels 7.41, re-read live 12-21) from the drive center; with the FIArm up its linkage is 0.18 past the left plate and its bar 0.26 past the right: **tape-measure, it may touch a side wall first**; dropdown drawn up (rollers 7.88 ahead); Flower Bar 13.47 ahead | code: SIDE 7.65, FRONT 8.11 = Intake Dropdown plates with the dropdown DOWN (the CAD pose is the down dead point, 12-06 linkage read) |
| Pinpoint pods | xPodOffset −3.31, yPodOffset −6.55; x FORWARD, **y REVERSED** (12-11) | offsets CAD 12-06; y direction from logs: turns read 13.1 in/rad sideways = 2 × 6.55 (reversed), stick-right read as left. x direction right (turn leak < 1 in/s forward) |
| Pinpoint position writes | `setPosition` doesn't reliably stick: one axis read the new value ~2 loops, then the old one, 5 re-sends in a row (06-12 12:44 TeleOps) | so the code never writes it: `SoftPoseLocalizer` keeps a software offset (MISTAKES M15) |
| Pinpoint drift | ~4.6 in rms per axis between relocalizations (18 clean intervals); driving forward leaks sideways 0.018, strafing leaks forward 0.027: taken out in software (`POD_*_PER_*`), leaves ~3.1 in. The CAD pods are square, so the real mount is ~1-1.5 deg off or a pod scrubs: **check the pod mounts** | `bb pod-skew`, 2026-12-21 |
| Balls | 0.145 s apart at any intake speed 900-2400 (0.14-0.19); the wheel needs ~0.3 s | 550 gaps, 2026-12-21 |
| Battery on match day | low 8.9-11.0 V under load; hub reset at ~5-7 V seen in practice (pose and counts go to 0, outputs stay off) | logs 2028-06-11/12 |
| Blocker | FORWARD, clear 0, block 0.29 | Pranav 2026-12-08 |
| Intake | 2 motors opposite ways, encoder on `leftintake`; left REVERSE, right FORWARD; free speed ~2440 ticks/s at full power; tuned 2300, PDF {0.001, 0.00002, 0.00044} (runs ~full power). **2028-06-29: the left motor drew nothing (0.014 A, right 5.2 A): check its power lead** | Pranav 2026-12-08/09 (`c1a70a1`); monitor 12-09 |
| Dropdown | both REVERSE, down 0.0, up 0.13 | Pranav 2026-12-09 |
| FIArm (`flower`) | FORWARD, up 0.8, shooting 0.6 (precaution), flower-feed 0.222 (dropdown goes up then). **Working properly** | Pranav 2026-12-09, confirmed 12-21 |
| FIArm bar (CAD) | centered: -7.91..+7.83 in across, reaches 13.47 in ahead of the drive center when down; FIArm is slow, ~0.4 s to drop (Pranav) | sudoxE CAD 12-11, Pranav 12-11 |
| FIArm four-bar (CAD) | crank pivot (fwd 3.80, up 6.28), crank 4.10 in, coupler 5.05, plate pivot (6.45, 3.26), rocker 5.22; down (0.222) = CAD pose. Lowering sweeps the bar to 14.51 in ahead; at 0.6 (shot) ~10.4-11.4 in ahead ~10 in high; at 0.8 (up) 6-7 in ahead, ~11 in high. Servo 270-300 deg range assumed | sudoxE CAD 12-12 (mates via API) |
| Flywheel voltage filter | sample period 0.026 s, tau 0.040 s (read 2.54 ms, sag seen 2.03 V, 781 samples; tracking 0.072 V vs 0.067 V at 0.020 s: reads kept under the loop budget) | Voltage Filter Tuner 2026-12-10 |
| Flywheel tuning (3 wheels) | kp_far 0.151, kp_close 0.101, kd 0.00039, max_p 8, kv 0.00466, ks 0.61, accel 112/V, coast 1.05 V, observer lag 0.08 (IDENTIFY; the session fit says 0.005: open), ball drop ~71; "dimes" by eye, LEVEL/VERIFY not run | Flywheel Autotuner 2026-12-10 (`FlywheelAgent/agent/20280610-220149`), adopted by Pranav |
| Flywheel tuning (2-wheel era, superseded) | kp_far 0.112, kp_close 0.101, kd 0.00039, kv 0.0046, ks 0.21, accel 120/V, coast 1.15 V, observer lag 0, table +39 (1489..1559); burst push/lift left 0 (no effect: motor maxed) | Flywheel Autotuner 2026-12-10 (`FlywheelAgent/agent/20280610-011056`) |
| **New flywheel shooter (2026-12-29, replaces the undershooter in the rows below)** | sudoxE's own shooter: 2 motors, `shooter` + `shooter2`, geared 1:2 so **the wheel spins 2x faster than the motors** (the CAD says the opposite, 2:1 down). **Both motors' encoders are read** (Pranav), so both encoder cables must be plugged in. **Both motors FORWARD** (Pranav, 12-29). **Both encoders work, mirrored**: by hand +94 / -92 (Autotuner 2028-06-29 17:29; `FLYWHEEL_ENCODERS_MIRRORED`). **Turns since 17:53** (175113 saw `shooter2` push backward; by 175318 both push forward, code still FORWARD/FORWARD). **Measured wheel (175318, two fits): accel 126-132 ticks/s^2 per V, kv ~0.0022, drag 5.2-5.5 V at 1500 ticks/s (1.6 at any speed + 3.2 linear + 0.5), so 1500 takes 8.9-9.0 V of a ~11.6 V battery under load. ~5x the old wheel's drag: **the belts are fried: they drag and catch** (Pranav, 12-29).** It wanders +-0.3 V within seconds. **Tuned 2028-06-29 (robot clock): Autotuner 185133 PASS** (accel 127, kv 0.0025, drag 5.3 V, 1500 takes 8.9 V), **Shot Tuner 185540: hood 59°, exit gain 0.50**, 45 and 66 in 12 of 12 at the kept speeds, 33 in "would've nailed every shot" (Pranav), 54 in check not shot. At 19:02 a belt let go and the drag fell ~5 V | Pranav 2026-12-29 |
| Flywheel | code: v1, one motor `shooter`, FORWARD | Pranav 2026-12-08 ("for now we will use the v1 flywheel") |
| Shooter | **geeg's undershooter** (wheels on top, ball pinched under), not the CAD's v2: one motor 1:1; **flat on the turret plate**. CAD: plate top 6.09 in off the tiles (geeg 8.02), axle 2.08 above the plate -> 8.17 in; ball exit ~5.40 in, 1.93 lower than on geeg | Pranav 2026-12-11; CAD bboxes 12-11 (docs/FLYWHEEL_TABLE.md) |
| Shots with geeg's table (+9) | **close short, far (50-60 in) good** | Pranav 2026-12-11 -> new table, docs/FLYWHEEL_TABLE.md |
| Flywheel wheels | **3** SWYFT 72 mm steel wheels (was 2; the 3rd added before 2026-12-10, exact run unknown). Shots "dime" since | Pranav 2026-12-10 |

## How we look (for finding us on a livestream)

Unknown yet: bumper/flag colours, shape, team number placement. Fill it from the first match video (MATCH_REVIEW.md step 4).

## Differs from CAD / unknown

- **Flywheel / shooter**: the sudoxE CAD's shooter (2 motors, 20T->40T, axle 10.24 in) is not built; the robot has geeg's
  one-motor undershooter (above, Pranav 12-11). **Out of date: the two-motor shooter is on since 2026-12-29 (row above).**
- **Dropdown / FIArm**: CAD linkage dead points gave degree math; replaced by measured plain positions (above).
- **Turret travel** (CAD 2026-12-30, Main Assy): a drag chain (pins 0.709 in apart) from the red bracket on the right side of the robot, through the gap of a loose guide ring, to the turret's ring. It runs out evenly each way from where the turret's end faces the bracket; that end sits 20.1° to the LEFT of it, so 20-21 links give 164-174° left (aim +) and 204-214° right (aim −). Logs agree: caught at 165-183° left, free at 201° right. The code uses −200..+165. The CAD draws only 3 links and the turret facing back; count the links to be sure.
- **Battery** (2028-06-10 23:00): 10.4 V median under ~10 A, collapsed to 4.7 V; 13.2 V at 22:01. Charge/replace it and check the
  connector and main switch (~0.2 ohm seen).
- **Intake encoder** (`leftintake`) works: 1300-2380 ticks/s at 22:01 (feed 1294-2300 held). WIPTest logged 0 only because it never
  read it (no `intake.update()`, fixed 2026-12-10; MISTAKES M10). An encoder that stops counting while pushed now drops IntakeMotor
  to feedforward only (`INTAKE_DEAD_ENCODER_*`, `intake_motor.encoder_dead`).
- **Turret encoder** is configured on the `lf` motor port's encoder input (`DeviceConstants.turretEncoderDeviceName = "lf"`).
- **Turret ticks/deg = 44.444, checked three ways (2026-12-10):** ELC Encoder V2 datasheet "Quadrature Resolution 4000 CPR" (no
  gearing listed between hex bore and sensor; not 8192 like a REV Through Bore). Onshape Main Assy (API, Pranav's login): 72T OD
  129.4 mm = 1.75 x (72+2); its axis 78.76 mm from the 18T's = 1.75 x (72+18)/2; the Encoder Insert, 18T, 20T and shaft share one
  axis, so the encoder turns 72/18 = 4x per turret turn: 4000 x 4 / 360. Calibration 20:58: 8041 ticks over 180 deg = 44.67.
- **Turret encoder** (quadrature): counts per encoder turn (4000 from the datasheet) and direction not checked on the robot. The
  Turret Autotuner's CALIBRATE measures ticks/deg, aim direction and encoder sign (build pull -> TunedConstants); not run yet.
  First run (2028-06-10 20:49, old build): encoder direction right; breakaway ~0.94 V, 142 deg/s per V, 0.097 s to first count;
  speeds only make sense at ~44.44 ticks/deg. Calibrated 2028-06-10 20:58: 44.67 by eye (0.5%: 44.44 kept), aim +1, encoder +1;
  tuned gains in TunedConstants (`TURRET_AUTOTUNE` 20280610-205838).
- Hub ports, firmware versions, servo programming (ranges/modes): not recorded yet (FTC.md).
- Drive model, Pedro constants: still the old robot's until re-tuned on sudoxE.
