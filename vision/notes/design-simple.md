# Shot Cam: the simple design (2026-12-30)

Goal: fewest moving parts, works the first time on the field, smallest fast model.
[M] = I ran it for this design (scripts in `shotcam/design-simple/`), [N] = in the research notes or checks, [G] = my guess. Nothing has seen a real shot.

## 1. The idea in ten lines
1. Laptop stands beside the field. The person drives to a spot, loads 4 balls, holds the right trigger.
2. The laptop keeps the camera's JPEG frames and their times. Everything is computed from that folder, so live, replay and simulation are ONE code path.
3. A 0.36 M parameter net marks the ball in a fixed 1024x896 cut-out of the full-resolution picture, from 3 frames at once.
4. The camera's place is solved again before EVERY burst from the HIVE's painted rims. So there is no bump detector and no pose to go stale.
5. A shot is a known curve with one real unknown, the moment it left. So balls are found by sliding launch-time templates over the marks, not by a tracker.
6. Each found ball gets a physics fit: where it crossed the CELL opening, plus how far the robot really was.
7. The tuner fits crossing height against the TARGET wheel speed. It needs no clock sync, no ball contacts, no launch speed.
8. Fixed list of spots. 32 balls to learn (44 if still unsure), 12 to check.
9. Robot and laptop exchange two JSON lines, STATE and WANT. WANT repeats 10 times a second, so nothing has to be acknowledged or replayed.
10. The robot saves the table the way today's tuner does. The build already pulls it into `ShooterConstants`.

### What the numbers say about cutting things
| Cut | Why it's safe |
|---|---|
| Clock sync, wheel speed per ball, dip matching | [M] 48 fresh robots, paired: fitting on target speed instead of true contact speed changes the worst-distance score by +0.003 +- 0.015 (44 balls, 33-72 in). A contact speed with 15 ticks/s noise: -0.000 +- 0.016 |
| Adaptive choice of spots | [M] same robots, fixed list: 33-72 in 0.960 / 0.886 (median / worst tenth) against 0.953 / 0.800; 42-72 in better by 0.023 +- 0.007 |
| Tracker with motion state, launch times from the robot | [M] templates alone, 4 balls 0.2-0.9 s apart, 0.5 false marks a frame, 10 % missed: 98.1-100 % of balls found, 0 ghosts in 120 bursts, height error 0.17-0.24 in median, 0.53-0.67 in at 90 %. With 3 false marks a frame: 100 % of 200 balls, 0 ghosts. With 30 % of frames missed: 94 % of 100 balls |
| Row time and exact exposure measurement | [N] 10 ms wrong moves the crossing 0.25 in. It ruins launch speed, which we don't use |
| Streak angle, length, sigma, velocity outputs | [N] nets read them badly; the track gives direction |
| Background image, extra ball datasets | [N] no gain found |
| Claude in the loop | Not needed to tune. The session folder is made so Claude Code can be asked about it afterwards |
| Go/Rust port, second venv for speed | Every prototype (fit, tuner, renderer) is Python + two C files. Porting is where bugs would come from |

## 2. Files and owners
One owner per file. Python 3.14, inches, seconds, degrees, wheel ticks/s, Pedro frame (x toward blue, y away from the audience, z up), pixels from the top left of the native 1920x1080 picture.

```
vision/
  setup.py            makes vision/.run (numpy scipy opencv-python av onnxruntime-directml), builds kernel.dll, makes the "Shot Cam" shortcut (pythonw, no window)
  shotcam/            THE PRODUCT, about 1500 lines
    app.py       A    session, burst loop, words for the person                 __main__ : live | --replay DIR | --rehearse
    cam.py       B    LiveCam (PyAV dshow), FolderCam; exposure lock (from lighting/camctl.py); FrameStore
    net.py       C    ball.onnx, corners.onnx, cut-out, peaks
    hive.py      D    corners -> pose -> rim refine -> CELL state, checks
    flight.py    E    templates, fit, crossing, outcome (from vision/py/trajectory/traj.py, numpy + kernel)
    tune.py      F    fit, table, stations, check (from tuning/sim.py class Measured + accept.py)
    link.py      G    adb socket, STATE/WANT
    page.py/.html G   local page
    kernel.c/.dll D   rf.c (rim refine) + traj.c (flight) + one 3D flight function
    models/           ball.onnx, corners.onnx, cal.json (focal, k1, exposure per camera mode)
  train/         C    render.py (render_proto), paint.py (2D maker), data.py, train.py, gate.py
  rehearse/      H    robot.py (fake robot on 127.0.0.1:31666), world.py (hidden truth + rendered frames)
  tests/              one file per module
TeamCode/
  Utility/ShotLink.java                         J   socket thread, port 31666
  Tuners/FlywheelAgent/CameraBurst.java         J   pure: steps, permit, limits (Sim tests it)
  Tuners/FlywheelInterpolationTuner.java        J   +1 page
  Systems/Flywheel/FlywheelVelocityModel.java   K   PCHIP for dense tables
```
`Blocker`, `Flywheel`, `Shooter`, `Intake`, the build pull and every match OpMode stay as they are.

## 3. Data that crosses module borders
```python
Frame   = (t: float s, jpeg: bytes)                      # t = camera stamp, own zero, start of the frame's top row + a constant
Mark    = (t, x px, y px, r px, score 0..1)              # MIDDLE of the streak at mid exposure, native pixels
Pose    = (R 3x3, t in, f px, k1, support 0..1, rms px, state)      # state: which end of red and blue HIVE is up
Ball    = (t0 s, u in, h in, cov 2x2 in^2, dist in, dist_sd in, n marks, rms px, outcome 'in'|'out'|'?', why str)
Burst   = (n, station in, odo_dist in, phi deg, target ticks/s, wheel_med, balls [Ball], used bool, why)
```
`u` across and `h` up the opening's face, from the middle of its bottom edge; the aim point is u 0, h 7.61.

**Session folder** `vision/sessions/<yyyymmdd-hhmmss>/`: `frames/<burst>.bin` (records: f64 t, u32 length, JPEG), `state.jsonl` (each STATE line + laptop time), `want.jsonl`, `bursts.jsonl`,
`pose.jsonl`, `table.json`, `sheet_<burst>.jpg`, `log.txt`. `--replay` reads only frames + state and must give the same `bursts.jsonl`. Raw logs are the truth: every fit starts from them again.

**Threads:** camera (PyAV read, frees the GIL) -> queue; worker (decode, net, fits; never drops, may run late); link; page. Frames are run through the net only from READY to SETTLE; otherwise 2 a second for the
picture and for "my eyes work". Ring in memory 12 s of JPEG (about 60 MB).

## 4. Laptop parts

### 4.1 Camera (`cam.py`)
- `av.open('video=<name>', format='dshow', options={video_size:1920x1080, framerate:30, rtbufsize:200M, use_video_device_timestamps:true})`. [M] The PyAV 15.1 wheel in the venv has dshow with that option, and the MJPEG
  decoder. Packets that are MJPEG are stored untouched; YUY2/NV12 is accepted and stored as JPEG quality 95. Both paths are tested from files. Opening the real camera is untested.
- Controls on start: 60 Hz, low-light frame dropping off, white balance locked, exposure -7 (1/128 s), then gain so the 95th percentile of the HIVE area sits at 170-200 of 255. Still under 60 at full gain: try -6; still
  dark: say "Too dark: turn on more light" and go on. Every control may be refused: log it, go on with auto. Read back what was set.
- Only two things stop the session here: under 25 distinct frames a second over 2 s, or no frames for 1 s. Copies (mean luma difference under 0.05 on a 1/8 picture) are dropped and the real times kept.
- Windows' automatic framing would zoom the picture. It shows up as a changed focal or a pose that won't repeat (4.3), and then the page opens `ms-settings:camera` and says what to switch off.

### 4.2 The net (`net.py`)
- **Input:** uint8 Y `[1,3,896,1024]` and Cb/Cr `[1,6,448,512]` for frames t-1, t, t+1. Space-to-depth inside the graph gives 72 channels at stride 4. No resize ever.
- **Cut-out:** set after the pose: box around every template path of every station, + 40 px, placed so it fits 1024x896. If it doesn't fit, the page says "move the laptop back a foot".
- **Body:** StreakNet from `detector/nets.py`, widths 24/32/48/64, blocks 1/1/1/2, plain 3x3 convs, nearest upsampling.
- **Output, 6 channels at stride 4:** heat, dx, dy, log radius, visible share, log sigma (used only as a weight, never as a stated error).
- **Size and speed [M, shared GPU, torch fp16, so upper-ish]:** 0.364 M parameters, 3.54 GMAC, 7.3 ms median, 18 ms p95. The 0.81 M version: 6.5 GMAC, 12.1 / 27.6 ms. A 0.15 M version (1.8 GMAC) was no faster on the GPU.
- **Peaks:** 3x3 maximum, score >= 0.20, at most 40 a frame. Low on purpose: the templates do the rejecting.
- **Runtime:** ONNX Runtime with DirectML (any GPU, no CUDA files), CPU in the same package. At start time 20 runs on each; take the fastest. A failed run moves to the next device and repeats that frame. On CPU the result
  just comes some seconds later.

### 4.3 Where the laptop is (`hive.py`)
Shape: `vision/data/field/hive.json` (official CAD). Free per session: one tilt per HIVE (30 +- 1.5 deg).
1. **Corners net:** whole picture at 960x544, 3 channels in, same body, 44 heat maps out: 40 rim corners (4 CELLs x 2 rims x 5) and 4 A-frame feet.
2. **Pose:** for f in 1000..1800 px step 100 and the 4 tip states: RANSAC PnP on corners with score > 0.3 (at least 8 corners on 2+ rims, 6 px), then least squares on pose + f. Bounds: laptop 60-300 in from the HIVE, 15-90 in up, roll
   under 15 deg.
3. **Refine:** `refine()` of `rf.c` on 8 frames together, search bands 24, 12, 6, 5 px, prior f 5 % (1.5 % once saved), k1 0 +- 0.03. Before it, scale the colours so the HIVE's white plates are grey, and learn the rim's red and
   blue from the pixels under the found corners. Skip the middle third of bottom edges (bracket).
4. **Accept only if all hold:** support >= 0.40; rms <= 1 px; best state beats the others by >= 0.10 support; two halves of the frames agree within 0.3 in at the CELL's aim point; feet the net sees (at least 2) within 10 px of
   where the pose puts them, feet never used in the fit.
5. **Fallback, built first:** the person clicks the 4 lower corners of the up CELL's opening and back wall on the page; then steps 3-4. This guarantees a start.
6. **Before each burst** (last 8 frames before the trigger) and after it: step 3 from the last pose (2-5 ms a frame [N]). If the two differ by over 0.3 in at the CELL, or the state changed before the first ball landed, the burst is thrown away
   and the page says why. Laptop moved between bursts: nothing to do, it is solved again. Refine fails: steps 1-4.
- f and k1 are averaged over accepted poses and saved per camera mode.

### 4.4 Finding and measuring balls (`flight.py`)
Flight: gravity, drag, signed lift, 25 ms RK4 steps in `kernel.c`. Exit 11.6 in up at the turret, 59 deg.
1. **Templates:** speed -9..+9 % in 5 steps (first burst -15..+15 % in 7), elevation -3/0/+3 deg, azimuth -2/0/+2 deg around the robot's reported aim; projected with row time 20 ms x row / 1080.
2. **Slide** the launch time in 10 ms steps over the burst. Score = sum over marks of 1 - (distance / gate)^2, gate = 14 px + 60 px/s x time since launch. Best score under 1.8: stop.
3. **Fit** the marks inside the gate: Gauss-Newton, 9 numbers with priors (speed 8 %, elevation 3 deg, azimuth 2 deg, launch time 30 ms, drag 30 %, lift 50 % of drag centred on +0.17, exit x/y 2 in, z 0.4 in), Cauchy weights, noise 1.5 px and 4 ms.
   Then take every mark within 8 px of the fitted path up to the crossing and fit once more.
4. **Keep** the ball if rms <= 3.5 px and marks >= max(4, half the frames it should have been seen in), or >= 3 if under 8 frames were possible. [M] Without that last rule every ball at 33 in was lost (5 frames of flight). Remove its marks, go to 2, at most 7 rounds.
5. After the first two bursts, fit all balls so far together once for shared drag, lift, speed gain and exit height, and use those as the template centre.
6. **Output:** crossing (u, h) + covariance; distance robot-CELL averaged over the burst's balls (sd floor 0.7 in).
7. **Outcome from what happens AFTER the opening, never from the fitted crossing.** The tuner uses in/out to find the camera's own height error; an outcome computed from the height would carry no news. Look 0.35 s past the crossing time:
   - `out`: 3+ marks within 8 px of the continued flight outside the CELL's outline, or 3+ marks of a falling path that starts at the rim;
   - `in`: the marks end inside the CELL's outline (or behind its rim) and neither of the above;
   - `?`: anything else, and everything when the HIVE is moving. `?` balls still give their height.
   - A tap on the page changes a ball's outcome. Never required.
8. Fewer balls found than loaded is "1 not seen". It is never a miss.

### 4.5 The tuner (`tune.py`)
Class `Measured` of `tuning/sim.py` moved, not rewritten; `traj.c` moves into `kernel.c`. Changes: `wheel` = target speed; `?` outcomes get weight 0 in the in/out term; phi = the real angle off straight-on from the pose; heights use each ball's own sd (0.5 in floor).
- **Unknowns:** hood 59.5 +- 3 deg, ln gain ln 0.5 +- 0.08, gain slope 0 +- 0.2, ln Cd ln 0.45 +- 0.3, lift 0 +- 0.2, camera height error 0 +- 0.5 in, distance error 0 +- 1 in, 0.5 in per stop, smooth leftover (1.5 % of speed, 10 in long), 5 % garbage. Mass fixed at 25 g.
- **Distances in the table are the camera's**, because a match pose has a fresh error. If the robot's own distance is off by over 1 in on average, the page says so by name ("the robot thinks it is 1.4 in farther than it is").
- **Spots (in) and speed factor:** 45, 66, 36, 54 x1.035, 33, 72 x0.965, 42, 60 x1.035, then if needed 39, 48 x0.965, 69. A spot whose best P(in) is under 0.35 becomes the nearest one above it.
- **Stop learning** after 8 bursts if the predicted worst loss is under 6 %, else after 11.
- **Table:** 27 points from 33 to 72 in every 1.5 in, the target speed with the highest average P(in), <= min(2250, wheel's proven top).
- **Check:** 4 balls each at 40.5, 51, 61.5 in with exactly that table and the robot's own interpolation (Python copy tested against the Java). FAIL if p < 0.02 for heights (chi-square over stops) or for counts (binomial). A stop without heights is shot again. FAIL: learn from
  those 12, two more stops where it was worst, check at 37.5, 48, 57. Second FAIL: old table stays, and the page names the side and distance. PASS: add the check balls, rebuild, save.
- The page says "checked", not "proven": this check catches a broken shooter, and only 5 of 17 mediocre tables [N].

## 5. Robot
### 5.1 `CameraBurst` (pure Java, no SDK, in `copyTeamCodeSources`)
```java
enum Step { WAIT_LAPTOP, DRIVE, AIM, READY, SHOOT, SETTLE, JUDGE, DONE }
void want(Want w, double now);                       // newest WANT, replaces the last
void update(double now, boolean trigger, boolean still, boolean onTarget, boolean fault, double distance, double wheel, double battery, double x, double y, double headingDeg);
boolean permit();                                    // may the blocker open in this loop
double speed();                                      // clamped target, frozen from READY to SETTLE
String line();                                       // the one big line for the Driver Hub
```
- **READY needs all:** WANT under 400 ms old with `eyes` true and a burst number above the last one shot; within 4 in of `dist`; still; turret on target; wheel within 25 ticks/s for 0.3 s; no fault; trigger seen RELEASED since the last burst, page change or fault.
- **SHOOT ends** on: trigger released, WANT older than 400 ms, `eyes` false, `stop`, 8 s, moved over 1 in or 2 deg, a fault. Then SETTLE 1.5 s, JUDGE until WANT brings the result or 10 s. A burst number is shot once, never resumed.
- **Speed clamp:** 1200..min(2250, wheel top), and within 12 % of the current table at that distance; NaN = no permit.
- There is no drive command. No laptop: the page says so and today's by-hand pages work as before.

### 5.2 `FlywheelInterpolationTuner`, the new page
- `PAGE_CAMERA` is first when a laptop has spoken since INIT. In `loop()`: `intakeSystem.shootOnRightTrigger = page != PAGE_CAMERA || burst.permit()` before the intake's update; `if (permit) blockerSystem.update(); else setState(BLOCK) + setFeeding(false)`, the pattern already there. `Blocker` itself isn't touched.
- `target = burst.speed()` through `shooter.manualFlywheelVelocity`, as today.
- When WANT carries a new `table_id` with `ok:true`: build the same map as `ShotTuneEngine.result()` (`kind=shots`, `shooter=two_motor_1_2`, `valid=true`, distances, velocities, angle, exit_gain, shots, verify_in, verify_balls, wheel_run) and `session.save`. [M, read] The build pull takes any number of rising distances and
  speeds 800-2300, so 27 points go through unchanged.
- `Recorder.note` for every step, burst end reason and table; channels `shot_cam.step`, `.burst`, `.want_age`.

### 5.3 `ShotLink`, port 31666
- One `MIN_PRIORITY` daemon, NIO selector, copied from `LimelightBridge`. Opens in init, closes in stop. Loop side: `publish(double[] values)` copies into a 64-slot ring and never allocates; `latest()` returns the newest parsed WANT. The thread builds and parses the text.
- One laptop at a time: the first keeps it until silent for 3 s. `GET /` returns a plain read-only status page (also at http://192.168.43.1:31666).
- **STATE**, every loop: `{"v":1,"session":"..","alliance":"RED","t":12.345,"step":"READY","burst":3,"seq":118,"x":..,"y":..,"h":..,"turret":..,"dist":45.3,"phi":2.1,"on":1,"still":1,"target":1468,"wheel":1465,"contacts":7,"blocker":1,"trigger":1,"battery":12.1,"top":2310,"fault":"","table_saved":2}`
- **WANT**, 10 a second: `{"v":1,"session":"..","seq":118,"eyes":1,"burst":4,"balls":4,"dist":54,"speed":1455,"stop":0,"l1":"DRIVE TO 54 in","l2":"3 IN, 1 SHORT","result":3,"table_id":0,"ok":0,"d":[..],"s":[..]}`. A WANT with another session is ignored. Lines over 4 kB or that don't parse close the connection.
- WANT is the whole wish, not an order: losing, repeating or delaying one is harmless.

### 5.4 `FlywheelVelocityModel`
More than 20 points: PCHIP through them (Fritsch-Butland slopes, flat outside), else today's polynomial. So nothing changes until a Shot Cam table arrives. `distanceFor` only uses `evaluate`. [N] 0.18 % error for 9 of 10 shooters, 0.38 % worst.

### 5.5 Laptop side of the link (`link.py`)
Talks to the adb server at 127.0.0.1:5037 (`host:devices`, `host:transport:<serial>`, `tcp:31666`), starting it once, hidden, if it isn't there; then plain TCP to 192.168.43.1:31666. The robot is the device whose stream answers with a STATE line. Retry every second. `FAIL` = "Start 'Flywheel Shot Tuner' on the Driver Hub".

## 6. What the person sees
**Setting up, one picture on the page:** laptop about 4 ft outside your own alliance's wall, level with the up CELL (up to 2 ft either way), camera 3 to 4.5 ft high, both CELLs of your HIVE in the picture. At 54 in and farther, shoot from the side AWAY from the laptop.
- [M] RED example (-50, 110, 45); (-50, 72, 45) is about as good. One spot for all distances, height error median / 90 %: 45 in 0.21 / 0.49, 54 in 0.18 / 0.42, 66 in 0.21 / 0.63, 72 in 0.26 / 0.59 in. Robot angled toward the laptop: up to 0.42 / 1.06. Behind the robot: 0.62-0.78 / 1.5-2.0. Field corner: 0.30-0.37 / 0.8-1.0.
- 33 in is poor from everywhere (1.05 / 2.35 in at best: 5 frames of flight). The table there leans on the physics and on in/out.
- After the pose is found the page runs that same error estimate for the real spot and says "good", or which way to move.

**Page** (127.0.0.1:31667, polled pictures and JSON, no build step): the live picture with the HIVE wireframe and ball paths, ONE big sentence, last balls as IN / SHORT / LONG / WIDE / NOT SEEN with the height, the table's curve with its uncertainty, robot link and battery, STOP (space). Driver Hub shows the same sentence and rumbles.

**A session:** start the OpMode, corner + MAIN as today -> plug in, double-click Shot Cam -> green wireframe -> per spot: drive, load 4, hold the trigger until empty -> after every 2 spots "take the balls out and tip the HIVE back" (7 POLLEN must hold, the 8th tips [N]) -> 8-11 spots + 3 to check -> "Table saved" -> button
**Put it on the robot** runs the normal Gradle install, hidden, and shows its real result. The same CELL is used all session.

## 7. Training
**Only POLLEN data.** Everything uses the MIDDLE of the streak at mid exposure of the ball's row.
| Source | Share | What |
|---|---|---|
| 2D maker (`detector/gen.py`), on the GPU, endless | 50 % | 3-5 balls, touching ones, streaks to 160 px, partly hidden, reflections over plastic, uneven and repeated frames, moving look-alikes (shirts, hands, NECTAR, wheels, white and yellow edges) |
| Renders (`render_proto`), 320 px crops, 3 frames | 35 % | 30k triples, real field, balls in and behind the CELL, holes at all sizes |
| Real frames, training videos only | 15 % | 644 checked balls as positives, the "no" crops as negatives, everything unlabelled ignored |
- **Light and camera on every crop:** `random_light` + `random_camera` in linear light, sodium and near-dark at 10 % each (recall .07 and .53 today [N]), 1/64-1/512 s with 15 % at 1/30, rolling shutter 8-32 ms, MJPEG 60-95 with 4:2:2 / 4:2:0, hue 15-40, white balance 2500-8000 K.
- **Loss:** quality-focal heat, offset L1, log radius, visible BCE, Laplace NLL on the centre. Balls moving over 40 px a frame weigh 2x.
- **Run:** AdamW 2e-3 cosine, EMA 0.998, bf16, 64 crops of 256, 50k steps, then 5k steps at 2e-4 with real frames at 40 %. Same script trains the 0.81 M version once as a control. Ship the small one if it loses under 1 point of flights found.
- **Corners net:** 15k renders, cameras 60-300 in away and 15-90 in up, all tip states, 0-12 balls, people cut-outs in front, warm light and glare, + shifts and colour. 25k steps. Real pictures only for testing.
- **Never touched by training or thresholds:** the 14 hold videos and the team's own footage.

## 8. Rehearsal (the proof before the field)
`python -m shotcam --rehearse` starts the real app against `rehearse/robot.py`, which speaks the real protocol and runs a line-by-line copy of `CameraBurst`, and `rehearse/world.py`:
- a hidden shooter from `tuning/sim.py` `Truth`, not the fitter's own physics; pose drift 0-4 in; HIVE that tips on the 7th-9th ball; balls that stay, bounce out or fly past;
- **full mode:** rendered 1080p MJPEG frames with a random room, lens (62-88 deg, k1 +-0.05), row time, light and laptop spot; **fast mode:** marks made directly, for hundreds of sessions;
- **trouble mode:** any row of section 9 at a random moment.
The rendered HIVE is built 0.15 in wrong per corner, so the pose can't be right by construction.

## 9. When something goes wrong
| What | What happens |
|---|---|
| Cable out, laptop asleep, app dead, vision stuck | WANT stops or `eyes` false: blocker shut within 0.5 s + the servo. Burst thrown away. Plug in: goes on at the same spot |
| Driver Hub radio lost with the trigger held | As in every OpMode today: the SDK stops it after 2 s. At most the 4 loaded balls go |
| OpMode stopped or restarted | New session id: old WANTs ignored, relocalize, burst repeated. Finished bursts are on the laptop |
| App restarted | Reads today's folder, refits, goes on |
| No HIVE found | "Turn the laptop so your whole HIVE is in the picture", then "click 4 corners". No shooting meanwhile |
| Someone walks through | Refine still works to about half hidden [N]. Balls hidden: "not seen", the rest count |
| Laptop or HIVE bumped in a burst | Before / after poses differ: burst thrown away |
| HIVE tips | Balls landing after it starts are `?`; "tip it back, take the balls out" |
| Picture zoomed by Windows | Focal over 3 % off or pose won't repeat: camera settings opened |
| Too dark, flicker, glare | Said in one line; goes on while the pose and the balls are found |
| Under 3 of 4 balls found twice in a row | "I can't see the balls well" + picture of what it saw; no table from guesses |
| GPU fails or slows down | Next device; result comes later |
| Wheel off target by over 80 ticks/s (median) in a burst | Burst not used, "the wheel isn't holding speed" |
| Robot distance off the camera's by over 3 in | "Press MAIN in the corner" |
| Everything misses the same way | Next spot's speed follows the fit; clamp 12 % per burst; two spots with nothing in: stops and says so |
| Port busy on the robot | Driver Hub says it; by-hand pages work |
| Build or install fails | Shown as it is; the result stays on the robot for the next build |

## 10. Tests and limits
| Test | Pass |
|---|---|
| Net, 14 hold videos, checked balls, 3-frame, score 0.2 | recall >= 0.93 (nets today .92-.97 at .1-.3) |
| Net + a free parabola with 1 g, on real rise-and-fall flights of hold videos | >= 97 % of flights have 5+ marks |
| Same nets, videos without shots | <= 0.2 false flights a minute that also start at one fixed spot and rise |
| Net, isp test sets (sodium, near dark, warm, coloured, white, daylight) | each within 5 points of white; near dark within 15 |
| Speed, 1024x896, app running, 5 min | p95 under 30 ms, queue empty within 1 s after SETTLE |
| Corners + pose, 200 renders from the allowed area | >= 95 % accepted and right (CELL within 0.5 in at 90 %), 0 accepted and wrong |
| Same on the 22 real pictures + 50 more hold views + 50 without a HIVE | 0 accepted and wrong; >= 85 % accepted |
| Templates, fast mode, 0.5 and 3 false marks a frame, 30 % missed | >= 97 % / 97 % / 92 % of balls, <= 0.02 ghosts a burst (prototype: 98-100 / 100 / 94) |
| Crossing height on rendered bursts, pose from the picture | median <= 0.35 in, 90 % <= 1.0 in at 42-72 in; session mean error <= 0.5 in |
| Outcome on rendered in / past / bounced balls | <= 2 % wrong among the sure ones, >= 80 % sure |
| Tuner port on 20 saved ball logs | same table as `sim.py` within 1 tick/s |
| Fast rehearsals, 200 | worst distance 42-72 in: median >= 0.95, worst tenth >= 0.87 of the best possible |
| Full rehearsals, 12, different rooms and lights | all end with a table or a true reason; worst of 42-72 in >= 0.85 in 11 of 12; no hand input in 11 |
| Trouble mode, each row x each step | never feeds without a fresh press; always goes on or says why |
| Java: `CameraBurst` every stop cause x every step, trigger held across a page change, old session, 10^5 random lines | no permit that shouldn't be |
| PCHIP Java against SciPy, 100 tables; `distanceFor`; old tables | 1e-6; same as before for <= 20 points |
| Replay of a session | identical `bursts.jsonl` |
A missed limit is not re-fitted: find why (light, speed, size, place), change data or code, run again.

## 11. Order of work
1. **All at once:** kernel + `flight.py` + `tune.py` (E, F: move working code). `CameraBurst`, `ShotLink`, PCHIP + tests (J, K). `cam.py` FolderCam + LiveCam (B). `hive.py` with the 4 clicks and `refine` (D). Data makers and both trainings (C).
2. `rehearse` in fast mode + `app.py` + page: whole sessions with made-up marks. **From here on there is always a working product.**
3. Renders into it, nets into it, clicks replaced by the corners net. Full rehearsals. Fix what they find.
4. Real footage: hold videos through net + flights; the team's garage frames through `hive.py`.
5. Skeptic pass: trouble mode, replay, Java review. Docs: `vision/SHOTCAM.md`, AGENTS, AGENTOPS (how to use), DEV_NOTES, ARCHITECTURE, LOGS, EVOLUTION; ledger entries only if a test changes.
6. **When the user allows:** camera alone (5 min: frames a second, times, controls, focal) -> robot on blocks (loop time with and without the laptop, cable out) -> field.

**First field session, built into the app:** the first burst at 45 in is a trial. The app must see 3 of 4 balls, their paths must start within 6 in of where the robot says its turret is, and heights must scatter under 3 in. If not, it names the part that is off (camera place, robot pose, or ball finding) and shows the picture.

## 12. Decision rules, so nobody has to ask
- Corners net misses its real-picture limit: keep it where it is sure, use the clicks otherwise, and add the slow template search of the localize prototype as a second try.
- Net misses its flight limit: add the 3-frame Cb scan (`data/videos/tools/scan.py`) as extra marks at score 0.2; it found 99 % of the labelled balls [N, partly circular].
- DirectML slower than 25 ms median on this PC when quiet: use the 0.15 M net or ONNX Runtime CUDA.
- MJPEG can't be opened through PyAV: `ffmpeg -f dshow -vcodec mjpeg -c copy -f nut pipe:1` (hidden) into the same reader.

## 13. Risks
1. The real webcam has never been opened: exposure control, frame rate in dim light, lens, time stamps.
2. No real ball has ever been measured this way. In/out after the opening is the least tested part; bounces are only simulated.
3. The corners net on real pictures is a bet, side-on most of all (one HIVE hides the other). The 4 clicks are the safety net.
4. Fitting on target speed assumes the wheel misses its target in matches as it does in the session. It overshot by 34-57 ticks/s at 1946 in the last log: fix the belts first.
5. 33-39 in stays weak: 1 in of distance moves the ball 2-5 in up the face.
6. The team's HIVE may differ from the CAD; 0.25 in of shape costs about 0.7 in at the CELL [N].
7. Mass, drag and spin are guesses; the fit absorbs them in the shot range, not outside it.
8. My simulations share code with the prototypes they judge, used 48 robots and 40 bursts a row, uniform false marks, and a first guess of the speed that was only 2.5 % off.
