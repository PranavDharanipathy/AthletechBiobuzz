# Shot Cam: THE design (final, 2026-12-30)
Merges design-accuracy.md (A), design-robust.md (R), design-simple.md (S). This file wins where they differ.
Tags: [M] measured in simulation or on footage by our agents, [new] measured for this document, [S] a source says so, [G] guess, test it.
**Nothing here has met the real webcam, a real ball of this shooter, or the robot.** Units everywhere: inches, seconds, degrees, wheel ticks/s, pixels
of the native 1920x1080 picture (origin top left). Field frame = Pedro (x toward blue, y away from the audience, z up from the tiles).
Notes are in this folder (`<topic>.md`, `check1-3.md`). Step 0 copies them to `vision/notes/`: the scratchpad can vanish.

## 0. Judgement of the three designs
| | Best idea, kept | Weak, dropped |
|---|---|---|
| A accuracy | sum evidence along whole flights instead of trusting single frames; in/out never computed from the height; "wave" calibration; light test in the room itself; the weight of every ball from its own error | 17 Go packages incl. an unwritten camera layer; 12 shared camera factors; wheel speed per ball by smoother; adaptive stations |
| R robust | second witness for each number; permit logic with fresh press and real pad packets; doctor (symptom -> cause -> cure); fault injection and the "silent wrong" score; anchor and leave-one-stop-out | so many gates that a good session may never pass; two processes in Go plus shared memory; binary protocol |
| S simple | one code path for live, replay and simulation; pose solved again at every burst; launch-time templates; two repeating messages instead of a protocol; fit on TARGET speed; fixed stations; clicks as first fallback | hard-thresholded marks; no pad-age check (2 s of a dead Driver Hub); no camera-drift term; no self-improvement |

S is the skeleton. What decided the open points:
1. **Evidence maps, not marks.** [new] Same simulator, 25 bursts of 4 a row, 0.35 s apart: templates on thresholded marks find 97-100 % when the first speed
   guess is 12-14 % off (7 speed steps, +-18 %) and with a person-like clump of 3 false marks a frame. But 87-93 % at 10 false marks a frame, and **57 % when half the
   frames miss**. Summing A's undecided evidence found 48 of 48 flights, even where a single frame's best peak was the ball only 13 % of the time (4 lux) [M].
   So: S's templates slide over A's maps. (`final/guess.py`, `guess.txt`, `guess2.txt`)
2. **Target speed** as the tuner's input: paired difference +0.003 +-0.015 against the true contact speed [M]. No clock sync, contact or dip can break the table.
3. **Fixed stations** beat adaptive ones: worst tenth 0.886 against 0.800 (33-72 in, 48 robots) [M]. The mean is equal there (+0.001 +-0.017); at 42-72 in it is better by 0.023 +-0.007.
4. **Python + one small C library**, not Go: every working prototype (tuner, flight fit, rim refine, net, renderer, camera controls) is Python/C, and live, replay,
   simulation and training then share the same functions. Two processes give back what Go offered: a GPU hang can't stop the camera or the safety messages.
5. **Nothing in vision/ may import from the repo's `tools/` or read git-ignored files at run time.** [new] `tools/field_geometry.py` disappeared tonight
   (the other job moved it to Go) and broke `trajectory/traj.py`. Shot Cam owns its geometry: `vision/shotcam/field.json`, tracked.

## 1. How it works, in ten lines
1. Laptop beside the field, USB in, OpMode "Flywheel Shot Tuner" running. It finds the HIVE's painted rims and from them its own place. No tags.
2. It tests the light: 40 painted balls fly through the live picture; it must find them.
3. It says where to drive. The person drives, loads 4, holds the right trigger. Robot aims, spins, feeds.
4. The camera's own JPEG frames and the robot's states go to disk. Everything after is computed from that folder, live or replayed.
5. The net turns each frame (with its two neighbours) into a map "how likely is a flying ball here".
6. Known flight curves are slid over the maps in time and space. The best sums are the balls.
7. A physics fit per ball gives where it crossed the CELL opening and how far away the robot really was. What the ball does AFTER the opening gives in or out.
8. The tuner fits a small physics model to all balls (height + in/out) and makes 27 knots, 33-72 in. The robot interpolates with PCHIP.
9. 36 balls learn (48 if still unsure), 12 fresh ones check the table. Only then it is saved.
10. The robot writes `result.properties`; the build's existing pull puts it into `ShooterConstants`.

## 2. Files and owners (one owner per file; all can start at once)
```
vision/
  setup.py               A  makes vision/.run (numpy scipy opencv-python av onnxruntime-directml==1.24.4), builds kernel.dll (gcc -O3 -static), shortcut "Shot Cam" (pythonw, no window)
  shotcam/               THE PRODUCT. imports only itself, numpy, scipy, cv2, av, onnxruntime
    types.py             0  section 3, written first, changed only by the lead
    field.json           0  cut from data/field/hive.json: ribs, legs, foot bars, opening, ball. Tracked in git
    __main__.py app.py   A  main process: burst loop, words, safety authority. --replay DIR | --rehearse [--fast] | --selftest
    worker.py            A  second process: runs C-F on the frames; restarted when it hangs
    session.py           A  folder, append-only logs, resume
    trust.py             A  checks, grades, doctor rules (section 9)
    cam.py camctl.py     B  LiveCam, FolderCam, controls, stamps, copies
    net.py               C  ONNX sessions, crop, device choice, evidence
    hive.py              D  corners/clicks -> pose -> refine -> CELL state, checks
    wave.py              D  optional lens + row time calibration
    search.py            E  templates over evidence, light test's score
    flight.py            E  ball ODE, fit, crossing, outcome, placement forecast
    paint.py             E  puts a virtual ball into a real frame (numpy; also used by the light test)
    tune.py              F  model, table, stations, anchor, check
    link.py              G  adb socket, STATE/WANT, clock
    page.py page.html    H  http://127.0.0.1:31667
    kernel/rim.c         D  from check0/loc/rf.c        kernel/flight.c  E  from tuning/traj.c + 3D version
    models/              C  ball.onnx, ball_int8.onnx, corners.onnx, card.json (sha256, data, gate results)
  train/                 I  render.py scenes.py isp_gpu.py data.py train.py export.py harvest.py
  eval/                  L  gate.py real.py why.py labels/ (tracked label files, no pictures)
  rehearse/              G  robot.py (fake robot on 127.0.0.1:31666)   L  world.py faults.py matrix.py
  tests/                    test_<module>.py, unittest, each by its module's owner
  notes/ SHOTCAM.md      A
TeamCode/src/main/java/org/firstinspires/ftc/teamcode/
  Tuners/FlywheelAgent/CameraBurst.java       J  pure Java 8: steps, permit, clamps, words
  Utility/ShotLink/ShotLink.java PadWatch.java J  port 31666; age and value of the real gamepad packets
  Tuners/FlywheelInterpolationTuner.java      J  +1 page. (its FlywheelSession, Recorder stay as they are)
  Systems/Flywheel/FlywheelVelocityModel.java K  PCHIP for dense tables
go/translate/robot-files.txt, go/simtest/{camera_burst,shot_pchip}_test.go, go/internal/tools/tuningpull/*_test.go   K
go/internal/tools/shotcam/                    K  `bb shotcam`: starts pythonw -m shotcam hidden (60 lines), last
```
Not touched: Blocker, Flywheel, Shooter, Intake, every match OpMode, FtcRobotController.
Owners: 0 lead; A app; B camera; C net runtime; D pose; E flights; F tuner; G link + fake robot; H page; I training; J robot; K Java maths + Go tests; L evaluation + world.
Nobody waits: until the real one exists each module is replaced by its fake in `tests/fakes.py` (lead, step 0): FolderCam on a rendered clip, `FakeEyes` (evidence from
truth), `true_pose()`, `FakeRobot`, `FakeTuner`.

## 3. Interfaces (`types.py`, frozen on day one)
```python
@dataclass
class Frame:   n:int; t:float; t_arrive:float; stamp:str; jpeg:bytes; copy:bool      # s, laptop perf_counter clock; stamp 'device'|'arrival'
@dataclass
class Cal:     mode:str; f:float; f_sd:float; k1:float; k1_sd:float; row_s:float; row_sd:float; source:str   # px, -, s for all 1080 rows
@dataclass
class Pose:    R:ndarray; t:ndarray; cal:Cal; tilt:dict; up:dict; cov:ndarray; support:float; rms:float; margin:float; feet_px:float; ok:bool; why:str
               # X_cam = R @ X_field + t (3x3, in). tilt {'red':deg,'blue':deg}; up {'red':'scoring'|'audience'|'?'}; cov 8x8: rot rad, t in, ln f, k1
@dataclass
class Opening: bottom:ndarray; U:ndarray; H:ndarray; N:ndarray; poly:ndarray         # field in; unit axes across / up the face / into the CELL; poly 5x2 (u,h)
@dataclass
class Evidence: t:ndarray; x0:int; y0:int; stride:int; L:ndarray; dx:ndarray; dy:ndarray; rad:ndarray; seen:ndarray
               # t [N] s frame stamps; L float16 [N,h,w] log-odds of a flying ball; dx,dy px; rad px; seen [N] False where the frame is missing
@dataclass
class Launch:  turret:ndarray; aim_deg:float; dist:float; target:float; v_guess:float; open_s:tuple      # field in; heading of the shot; odometry in; ticks/s; in/s; (t0,t1) laptop s
@dataclass
class Mark:    n:int; t:float; x:float; y:float; sd:float                            # ball centre at MID EXPOSURE of its own row; t = stamp + y/1080*row_s
@dataclass
class Ball:    t0:float; u:float; h:float; cov:ndarray; h_img:float; dist:float; dist_sd:float; v:float; elev:float; marks:list; possible:int; rms:float
               thrown:float; score:float; p_in:float|None; outcome:str; grade:str; why:list   # h=0 inner bottom lip, aim point h 7.61; outcome in|out|bounced|?; grade A|B|X
@dataclass
class Burst:   id:int; station:float; odo_dist:float; phi:float; target:float; wheel:list; balls:list; loaded:int; pose_before:Pose; pose_after:Pose; used:bool; why:str; role:str   # learn|anchor|check
@dataclass
class Table:   d:ndarray; v:ndarray; p:ndarray; lo:ndarray; loss:float; id:int       # 27 knots 33..72 in; TARGET ticks/s; P(in) mean and 10 % bound; expected worst loss 0..1
@dataclass
class Check:   name:str; state:int; value:float; limit:float; say:str; cure:str      # 0 green 1 yellow 2 red 3 not run
```
```python
# cam.py                                                        # net.py
class Source: info; read(timeout)->Frame|None; close()          class Eyes(models, device='auto'): evidence(frames, box)->Evidence; corners(img)->ndarray[44,3] x,y,score; ms()
controls(source, want:dict)->dict   # what was read back       planes(jpeg)->(Y[1080,1920], C[2,540,960]) uint8, no RGB round trip
# hive.py                                                       # search.py
solve(imgs, cal, corners|clicks)->Pose                          find(ev, pose, launch, opening, wide)->list[(launch params, score)]; null(ev, ...)->float
refine(imgs, pose)->Pose;  moved(a, b)->float in at the CELL    # flight.py
opening(pose, hive, end)->Opening                               fit(ev, pose, seed, launch, opening, air)->Ball; outcome(ev, ball, pose, opening)->(str, p_in)
# tune.py                                                       together(bursts)->air + refitted balls; forecast(pose, stations)->[(station, side, h_sd, dist_sd)]
class Tuner: add(Burst); table()->Table; next()->(dist, factor, role, side); verdict()->Check; describe()->dict
# link.py                                                       class Robot: state()->dict; want(dict); clock()->(offset_s, bound_s); events()
```
Session folder `vision/sessions/<yyyymmdd-hhmmss>/` (git-ignored): `frames/<burst>.bin` (records f64 t, f64 t_arrive, u32 length, JPEG), `state.jsonl`, `want.jsonl`,
`pose.jsonl`, `bursts.jsonl`, `checks.jsonl`, `table.json`, `sheet_<burst>.jpg`, `log.txt`. One line per record with crc32, flushed. **Raw files are the truth**: every
fit starts from them; `--replay` must give identical bursts and table.

**Two processes.** Main: camera thread, link thread, page thread, disk. Worker (multiprocessing spawn): decode, net, pose, search, fits, tuner. JPEG bytes go over a pipe
(about 9 MB/s [G]); a restarted worker re-reads the burst from disk. Heartbeat 10/s with the number of the last frame it really processed; `eyes` = heartbeat < 300 ms
old AND that frame < 300 ms old AND pose ok AND CELL up. Worker silent 2 s: ended, restarted on the next device. Both below normal priority except the camera thread.
Budget: 1.5 GB RAM, 1.5 GB GPU. The net runs from READY to SETTLE; else 5 frames a second for the picture and health.

## 4. Camera (B)
- PyAV `dshow`, 1920x1080, 30 fps, native MJPEG, `use_video_device_timestamps`, `rtbufsize` 200 MB. Packets are kept untouched. (dshow is compiled into the wheel [M]; opening is untested.)
  Raw formats accepted, stored as JPEG 95. Fallback: hidden `ffmpeg -f dshow -vcodec mjpeg -c copy -f nut pipe:1`.
- Order: Studio Effects off (framing, blur, eye contact, relight), low-light frame dropping off, power line 60 Hz, backlight 0, white balance locked after 2 s, exposure -7 (1/128 s), then
  gain so the 95th percentile of the HIVE area is 170-200. At minimum gain still clipped: -8. Under 60 at full gain: -6. Never slower than 1/64. No focus control on this model [S]: no error.
- Every setting: write, read back, prove from pixels (one exposure step changes linear brightness 1.6-2.5x; a still patch drifts < 2 % in 10 s). Refused = go on with auto, note it, noise x 1.5.
- Framing that can't be read back as off is yellow, not red: a zoom shows as focal > 3 % off or rims that scale without parallax, and THAT is red ("Windows is cropping the picture": opens ms-settings:camera).
- Stamps: device time if present, else arrival; line over frame number in 10 s pieces; residual > 3 ms rms = use the line. Copies (luma difference < 0.05 on a 1/8 picture) dropped, gaps stay real.
- Red only for: < 25 distinct frames a second over 2 s, no frame for 1 s, zoom.

## 5. Where the laptop is (D)
Geometry: `field.json` (FIRST's official CAD). Fitted: the 8 red/blue ribs, tight. A-frame legs loose (sd 0.5 in), foot bars never fitted (they are the witness). Never tags, walls, tape, FLOWERs.
1. White balance from the HIVE's white plates, glare masked (warm light broke 4 of 9 starts, glare 5 of 9 [M]); learn this room's rib red and blue from the pixels found.
2. **Corners** from any proposer: (a) four clicks (lower corners of the up CELL's opening and back rim). **Built first, always there**; (b) corners net, 960x544, 44 heat maps (4 CELLs x 2 rims x 5 corners + 4 feet);
   (c) the prototype's template search (`autoinit.py`, 40 s) as second opinion when (b) is refused.
3. Focal 1000-1800 px in steps of 100 x 4 tip states: RANSAC PnP (>= 8 corners, >= 2 rims, 6 px), least squares, then `rim.c` on 8 frames together (bands 24, 12, 6, 5 px; k1 0 +-0.03; focal +-5 %, +-1.5 % once saved; middle third of bottom edges skipped).
4. **Accept only if all hold:** camera 60-300 in from the HIVE, 10-95 in up, roll < 15 deg (keeps out the collapsed pose that once scored higher [M]); support >= 0.40 on >= 4 different ribs; rms <= 1 px; best tip state
   ahead by >= 0.10; two halves of the frames agree within 0.3 in at the CELL aim point (not at the laptop); >= 2 seen feet within 10 px of where the pose puts them, found as a bar with BOTH edges at the right width (a naive edge
   finder failed [M]). Feet hidden: the person confirms "Does the green drawing sit on the HIVE?" once.
5. **Before every burst** (last 8 frames before the trigger) and after it: step 3 from the last pose (2-5 ms a frame [M]). Differ by > 0.3 in at the CELL, or tip state changed before the first landing: burst thrown away, page says why. So a bumped laptop
   between bursts needs no special code. Refine fails: steps 2-4 again by itself.
6. During a burst: tip state each 3rd frame, vote over 10; margin < 0.1 = '?'. Balls landing after the first HIVE movement get outcome '?', their height stays.
7. Focal and k1: mean over accepted poses, saved per camera mode in `%LOCALAPPDATA%/shotcam/cal.json`. HIVE shape: CAD; one free tilt per HIVE (30 +-1.5 deg).
**Wave (optional, once per camera, `wave.py`):** "Turn the laptop slowly left and right and tip the lid, HIVE in the picture, 8 s." One fit over ~150 frames: smooth camera path + f, k1, row time. In simulation row time to 0.23 ms median, 0.41 worst; lid alone 0.90;
held still 3.4 (refused) [M, no blur or stamp jitter]. Two halves must agree (row 1.5 ms, f 1.5 %). Not done: f 1274 +-8 %, row 20 +-6 ms: 10 ms wrong moves the height 0.25 in and launch speed 2.2 % [M]. The table doesn't need it, so it is offered, never demanded.
**Laptop spot** shown as a picture: about 4 ft outside YOUR alliance's side wall, one tile from the middle line toward the half you shoot from, lens 36-54 in up: RED (-50, 100, 45), BLUE (194, 100, 45), +-15 in. All of your HIVE in the picture. Far stations are shot
from the side of the CELL away from the laptop. [M, sim, laptop at y 110] height error median / 90 %: 45 in 0.21 / 0.49, 54 0.18 / 0.42, 66 0.21 / 0.63, 72 0.26 / 0.59, 33 in 1.05 / 2.35 (poor from everywhere). Behind the robot 1.5-2 in (90 %).
After the pose, `forecast()` says for THIS spot "good" (< 0.6), "usable" (< 1.5), or which way to move. "Go on anyway" always exists: weaker balls weigh less.

## 6. Seeing the balls (C, E)
**Net "StreakNet S"** (own code from detector/nets.py, 0.85 M parameters; 0.36 M version trained once as a control, ships only if it loses < 1 point of flights). In: uint8 Y [1,3,H,W] + CbCr [1,6,H/2,W/2] of t-1, t, t+1, never resized. Space-to-depth 4 and levelling
(Y by mean and spread, chroma against the crop's median) inside the graph. Out at stride 4: heat of flying balls, dx, dy, log radius, visible share, heat of resting balls. No streak length, angle or sigma output: they read badly (length 12-21 px short, sigma 4x small [M]).
- Crop: box round all template paths of the stations + 40 px, smallest of 1024x896, 1280x1088, 1920x1088. DirectML on each GPU and int8 on CPU: 20 runs each at start, fastest wins; failure or p95 > 100 ms over 30 frames: next one, same frame again. Lag is fine, skipping isn't.
  0.36 M net at 1024x896: 7 ms median, 18 p95 on the busy PC [M]. CPU only: the 0.36 M int8 net, result some seconds later.
**Evidence:** `L = clip(logit(p) - logit(0.02), -1.5, 6)`. Optional colour map (A's: background median B, noise sd, ball colour C; `clip(((I-B)^2-(I-C)^2)/2sd^2, -6, 6)`, streak-shaped filter, scaled to -1..3) is added only when the light test finds more balls with it.
**Search** (`search.py`):
1. Bank: speed -9..+9 % in 5 steps (first burst and after any surprise -18..+18 % in 7), elevation -3/0/+3, azimuth -2/0/+2 deg round the robot's aim, projected with row time. Launch time every 10 ms from 0.15 s before the blocker opened to its closing + 0.2 s.
2. Score = sum of L along the path, taken from maps max-pooled to radius 14 px + 60 px/s x time since launch (3 pooled copies). Hidden or missing frames count 0.
3. Best 20 seeds climbed on the un-pooled maps (speed, elevation, azimuth, launch time; exit +-2 in). Take the best, wipe its evidence within 1.5 radii, repeat, at most 7 rounds. Two balls within 60 ms must beat one by the threshold.
4. Accept: score >= max(8, 1.5 x null) [G, fit on the clips]; L > 0 in >= max(4, half the possible frames), or >= 3 if under 8 were possible (a stricter rule lost every ball at 33 in [M]); starts within 6 in of the turret; rises >= 6 ball widths (kept 20 of 20 shots, 1 of 18 drops [M]).
   **null** = the same search on the same burst with the frames in reverse order, and on the 3 s before the blocker opened: same room, same people, no shots.
5. Three false paths from one picture spot: spot masked and shown.
**Fit** (`flight.py`, kernel): per frame the peak of L within 10 px of the path + dx, dy; L < 0 there = no mark. Position = MIDDLE of the streak. Noise 1.5 px (2x when p < 0.2) and 4 ms x pixel speed, Cauchy. 9 numbers with priors: speed 8 %, elevation 3 deg, azimuth 2 deg, launch time 30 ms,
ln drag 0.3 round Cd 0.45, lift +0.17 +-0.15 signed, exit x/y 2 in, z 0.4 in round 11.6. 24.9 g, 2.8 in, RK4 25 ms, 12 rounds, step limit 3 sd. Only marks before the crossing. Out: (u, h) + covariance, robot-CELL distance.
- After 2 bursts and then after each: `together()` = shared drag, lift, speed gain, exit height, robot place per stop; templates are centred there.
- `h_img`: the smoothed picture path against lip and roof corners of the refined ribs in the SAME frames, no flight model. |h - h_img| > 1.0 in: grade B; > 2.5: X.
- X also: > 25 % of marks thrown out, last mark > 0.15 s before the crossing. B: arrival stamps, partly hidden, swappable neighbour. **A small residual proves nothing** (row time ignored: 0.93 px against 0.85 [M]): watched instead is the slope of residuals against row, column, time.
**Outcome** from the 0.35 s after the crossing, never from h [M: camera 2 in off, worst distance 0.940 with own labels, 0.868 with labels from the height, 0.842 without]. Same evidence summed for five stories: ends inside the CELL outline / flies on over / beside / falls short / a new falling path starts at the rim (bounced).
Softmax of the sums, calibrated on labelled clips -> `p_in`. Best story < 0.8, HIVE moving, or < 2 informative frames: '?', p_in None, height still used. Bounced balls count as "through the opening" for the speed; their share is reported per distance.
A tap on the page overrules, stored as the person's word. **Balls not found are "1 not seen", never a miss.**
**Light test** (before the first burst, after a pose from scratch, a brightness jump > 15 % or a new crop): `paint.py` puts 40 balls (10 bursts of 4) into the last 3 s of real frames, colour from the white plates, right streak, noise, JPEG; the real net and search look for them. >= 38: green. 34-37: yellow.
Less: red, "Too dark / washed out by the CELL. Turn a lamp on the HIVE", with the count. This is the honest form of "any lighting": measured in this room. It can't prove painted balls look real; the first real burst does (section 9).

## 7. Tuner (F): `tuning/sim.py` class Measured, moved, not rewritten
- Input per ball: TARGET speed, odometry distance, camera distance (sd >= 0.7), phi, h with own sd (>= 0.5; B x 2), p_in or None.
- Unknowns (prior sd): hood 59.5 (3 deg), ln gain ln 0.5 (0.08), gain slope 0 (0.2), ln Cd ln 0.45 (0.3), lift +0.10 (0.2; 0 for the parity test), **camera height error: constant 0 (0.5 in) + slope 0 (0.5 in per 20 in) + per stop 0 (0.35 in)** (drift alone cost 0.945 -> 0.924 [M]), odometry 0 (1 in),
  per-stop distance 0.5 in, smooth rest (1.5 % of speed, 10 in long), ball scatter from data shrunk to 1.5 %. 95 / 5 mixture for wrong heights. Mass fixed 24.9 g (can't be told from drag). Gauss-Newton + Fisher + Laplace, 6 rounds, from the raw log every time.
- **Distance in the table = the camera's** (turret centre to aim point, as `Shooter.shotDistance`): a match pose has a fresh error. Odometry off by > 1 in the same way at 3 stops is said ("the robot thinks it is 1.4 in farther than it is: corner or HIVE off its mark"), never hidden.
- Stations (in, factor): 45, 66, 36, 54 x1.035, 33, 72 x0.965, 42, 60 x1.035, **45 = anchor**. Then, if predicted worst loss >= 6 %: 39, 48 x0.965, 69. A spot with best P(in) < 0.35 becomes the nearest above it. +-4 in counts at its real distance.
- Table: at 27 knots, 33-72 in every 1.5, the target with the best mean P(in) over 40 draws x angle, speed and 0.8 in distance scatter; <= min(2250, wheel top). Knots with P(in) < 0.35 are flat from the nearest good one, and the page says what is covered. Not forced to rise (it dips near 50 in); a second dip = refused.
- **Anchor:** mean height at 45 in against the first stop, both corrected for speed: apart > max(1.5 in, 3 sd) = "the shooter changed" (belts, hood): balls before the change dropped, 2 more stops.
- **Leave one stop out:** predict each stop's mean height without it; |z| > 3.5 = that stop is shown, thrown away and shot again, once.
- **Check:** 4 balls each at 40.5, 51, 61.5 in with exactly that table, through the ROBOT's interpolation. FAIL if chi-square of the stops' mean heights or binomial of in/out has p < 0.02. No height at a stop: shoot it again. FAIL: learn from the 12, 2 more stops where it was worst, check at 37.5, 48, 57.
  Second FAIL: old table stays, side, distance and size are named. PASS: add the 12, rebuild; > 1 % away from the checked table anywhere = check again; else save.
- It catches a broken shooter (4 % gain loss 85 %, hood 2 deg 68 %) but only 5 of 17 mediocre tables [M]. The page says "checked", shows predicted make rate per distance with its bound, never "proven".

## 8. Robot side (J, K). Java 8, repo conventions, `robot_link.md` sections 2-3 for the facts
**`CameraBurst` (pure, in robot-files.txt).** Steps WAIT_LAPTOP, DRIVE, AIM, READY, SHOOT, SETTLE (1.5 s), JUDGE (max 10 s), DONE, FAULT -> DRIVE.
```java
void want(double t, String session, int burst, int balls, double distance, double speed, boolean eyes, boolean stop);
void update(double now, double trigger, double padAge, boolean otherInput, boolean still, boolean onTarget, double distance, double wheel, double top, double battery, double x, double y, double headingDeg, String fault);
boolean permit();  double speed();  String line();  Step step();  String endReason();
```
- READY needs all: WANT < 400 ms old, right session, eyes true, burst number above the last one shot; within 4 in; still; turret on target; wheel within 25 ticks/s for 0.3 s; battery >= 10.5 V; no fault; trigger **seen released** since the last burst, page change, start or fault. Then a fresh press -> SHOOT.
- `permit()` is false the same loop on: trigger < threshold, pad packet older than 250 ms, WANT older than 400 ms, eyes false, stop, any stick > 0.1 or other button, moved > 1 in or 2 deg, turret > 4 deg off, fault, battery < 9.5 V, 8 s. A burst number is shot once and never resumed.
- Speed: 1200..min(2250, wheel top) and within 12 % of the table in use at that distance; frozen from READY to SETTLE; NaN = no permit. **No drive command exists.**
- The person holds the trigger on purpose: it is the "I'm watching, nobody is in front" switch. The software decides aim, speed, when and how many.
- Limits to state honestly: ~0.1 s after letting go, 0.35 s after a lost Driver Hub, 0.5 s after a pulled cable, plus servo travel. One ball past the blocker can still fly.
**`PadWatch`:** `NetworkConnectionHandler...pushReceiveLoopCallback`; stores time and right trigger value of real gamepad-1 packets; synthetic at-rest and unassociated packets don't count (dashboard hole, read in source). Removed in stop. Internal SDK call: note in DEV_NOTES.
**Tuner page:** PAGE_CAMERA is first once a laptop has spoken since INIT; without one today's three pages as now. In loop(): `intakeSystem.shootOnRightTrigger = page != PAGE_CAMERA || burst.permit()` before `intakeSystem.update()`; blocker: `if (permit) blockerSystem.update(); else { setState(BLOCK); setFeeding(false); }`, the pattern already
there. Target through `shooter.manualFlywheelVelocity`. A WANT with a new `table_id` and `ok:1`: re-check (2-40 rising distances 30-75, 800-2250, second dip refused), answer with 79 interpolated speeds (33..72 every 0.5) and only after the laptop's `echo_ok` save through
`FlywheelSession.save` with today's keys (kind=shots, shooter=two_motor_1_2, valid, distances, velocities, angle, exit_gain, shots, verify_in, verify_balls, wheel_run) + source=shotcam. No valid wheel result: refuses, as today.
**`ShotLink`** (port 31666): one MIN_PRIORITY daemon, NIO selector (copy LimelightBridge), opens in init, closes in stop (join <= 200 ms). Loop side: `publish(double[])` copies cached numbers into a 64-slot ring, no allocation, no hardware call; the thread makes and parses text, waking every 10 ms by itself (no wakeup from the loop).
One laptop at a time, until silent 3 s. Lines > 4 kB or unparsable: connection closed. `GET /` = read-only status page (http://192.168.43.1:31666); a browser can't command.
- STATE, every loop: `{"v":1,"session":"..","t":hub s,"tx":hub s,"rx_seq":n,"rx_t":hub s,"alliance":"RED","step":"READY","burst":3,"end":"","x":..,"y":..,"h":..,"tx_in":turret x,"ty_in":..,"turret":deg,"dist":45.3,"phi":2.1,"on":1,"still":1,"target":1468,"wheel":1465,"c1":..,"c2":..,"ct":..,"blocker":1,"open_t":..,"trigger":1,"pad_ms":31,"battery":12.1,"top":2310,"pose_age":81,"fault":"","table_saved":2,"echo":[..]}`
- WANT, 10 a second, the whole wish each time: `{"v":1,"session":"..","seq":118,"eyes":1,"burst":4,"balls":4,"dist":54,"side":"right","speed":1455,"stop":0,"l1":"DRIVE TO 54 in","l2":"3 IN, 1 SHORT","table_id":0,"ok":0,"echo_ok":0,"d":[..],"s":[..]}`. Lost, repeated or late ones do no harm. Another session's is ignored.
- Clock from the same lines: offset = ((rx_t - sent(rx_seq)) + (tx - received))/2, lowest round trip per 2 s, line over 60 s, slope +-200 ppm. Good to ~20 ms is enough (blocker window, wheel log). Never gates the table.
**Laptop end (G):** adb server at 127.0.0.1:5037 (`host:track-devices`, `host:transport:<serial>`, `tcp:31666`); starts it once, hidden, never ends it; then plain TCP 192.168.43.1:31666. The robot is the device that answers with STATE. FAIL = "Start Flywheel Shot Tuner on the Driver Hub". Retry every second.
**PCHIP (K):** `FlywheelVelocityModel`: > 20 points = Fritsch-Butland slopes, flat outside, else today's polynomial, bit for bit. `evaluate` stays the only entry, so `distanceFor` works unchanged. The build pull (`go/internal/tools/tuningpull/flywheel.go`) already takes any number of rising points [new, read]: only a test is added.
If a table's top speed passes the Sim plant's, `SimPlantSyncTest` will say so: fix the plant's number, not the test.
**Into matches:** button "Put it on the robot" = the normal Gradle install, hidden, with its real output, after the OpMode is stopped; then ShooterConstants is read back and compared at 79 distances. Until pressed the page says "matches still use the old table".

## 9. Trust, doctor, page (A, H)
**Second witnesses** (the only checks that may stop a session): pose <-> feet or person; h <-> h_img; robot distance camera <-> odometry (> 3 in: "Press MAIN in the corner"); labels <-> heights (disagree on > 15 % of clear balls: pose solved again, balls shown); balls found <-> 4 loaded (< 3 twice in a row: stop, say what it saw);
first burst: >= 3 of 4 balls, paths start within 6 in of the turret, heights scatter < 3 in, else names the part that is off; table <-> robot's 79 answers (> 0.1 %: refused); wheel median > 80 ticks/s off target: burst not used; fitted Cd outside 0.30-0.62: "my ruler is off" -> wave.
Belts: launch speed / wheel speed of >= 3 of the last 12 balls > 5 % under the session line: "BELTS SLIPPING, fix first". Three answers always: yes, no, "I don't know because ...", with one cure.
**Doctor** (`trust.py`, table in code, one test per row): all heights shifted and h_img agrees -> shooter changed -> repeat 45 in | h and h_img differ everywhere -> pose or HIVE shape -> solve again, then "measure the up CELL's bottom edge: should be 53.5 in" | difference grows with row or distance -> lens, row time -> wave |
all to one side -> turret or robot pose -> relocalize | heights drift with ball number -> belts, battery -> anchor | Cd or lift at the edge -> focal, frame gaps -> wave.
**Explain** (optional button): `claude -p` on the user's plan, hidden, 60 s, ANTHROPIC_API_KEY removed, never `--bare`; gets numbers from the session folder, no pictures. Its text is only shown. Nothing waits for it, nothing depends on it.
**Page** (127.0.0.1:31667, plain HTML/JS, polled JSON + JPEG), readable from 10 ft, no scrolling at 1280x720: ONE big sentence (same on the Driver Hub, with rumble); live picture with HIVE drawing in green/yellow/red and the last paths; opening drawn with the last balls (IN / SHORT / LONG / WIDE / NOT SEEN, height);
table curve old and new with its band; field top view with robot, laptop, next spot; lights camera, light, place, robot, battery with cure. Buttons: Start, Drawing fits / doesn't, Click corners, tap a ball to correct, Undo stop, Wave, Explain, Put it on the robot, STOP (space).
**A session:** start OpMode, GARDEN corner + MAIN; plug in; Shot Cam; drawing green; light green; then per stop: drive, load 4, hold until empty. **When >= 4 balls may be inside (counted, reset at every tip seen): "Tip the HIVE to empty it, tip it back"**: 7 POLLEN must hold, the 8th tips [S]; the balls are needed for the reload anyway. Same CELL all session. 9-12 stops + 3.
Students' pictures stay in `vision/sessions`; size and Delete button on the page.

## 10. Failures (each row is a fault in `rehearse/faults.py`)
| What | Noticed by | Does |
|---|---|---|
| cable out, laptop asleep, app dead, worker stuck, camera frozen | WANT stops or eyes 0 | shut <= 0.5 s + servo; burst thrown away; goes on at the same stop |
| Driver Hub radio lost, trigger held | pad age | shut <= 0.35 s |
| OpMode or hub restarted | new session id | old WANTs ignored, relocalize, burst repeated, finished stops kept |
| app crashed | folder of today | "Go on with stop 7?", refit from raw files |
| no HIVE found / wrong pose | section 5.4 | sentence, clicks; never shoots |
| laptop or HIVE bumped in a burst | pose before/after | burst thrown away, solved again |
| HIVE tips early or late | tip state | later balls '?', "tip it back" |
| person in front | ribs or path hidden | hidden balls "not seen", rest counts |
| too dark, sodium, glare | light test | colour map on, -6, then "lamp on the HIVE" |
| light switched mid-session | patch > 15 % | exposure and gain set once more, light test, that burst B |
| Windows crops the picture | focal, scale | red, settings opened |
| copies, gaps, late stamps | stamps | real gaps kept; > 20 % lost in a burst = thrown away |
| GPU fails or 10x slower | error, p95 | next device, same frame; result later |
| speed guess far off | wide bank finds it; 0 of 4 found | next burst wide bank, repeat; two spots with nothing seen: stops, says so |
| two balls touching | two-path test | both B, or one "not seen" |
| wheel or battery can't hold | median, volts | burst not used; "charge" / "run Flywheel Autotuner" |
| robot not where it thinks | camera distance | camera's used; > 3 in: relocalize |
| table refused, check fails twice | verdict | old table stays, reason shown |
| port busy, no adb, two laptops, wrong OpMode | connect result | one sentence each; by-hand pages work |
| disk < 3 GB | at start | says so, keeps only bursts |
| any unknown exception | top-level catch | WANT stop:1 first, then log and sentence |

## 11. Training and the improvement loop (I, C, L)
**Ball net data**, per batch of 64 crops of 256 px: 50 % 2D maker on the GPU (from detector/gen.py: 1-6 balls, touching, streaks to 160 px, partly hidden, behind plastic with reflections 0-3x white, uneven and repeated frames); 35 % rendered triples t-1, t, t+1 (render_proto + field.json shapes, people cut-outs,
real hole pattern, balls resting in CELLs); 15 % real crops of the `dev` videos, loss only within 40 px of a checked ball, + the "no" crops and mined false hits (NECTAR, shirts, hands, wheels, score graphics) as negatives. Camera model always on, the most valuable part (recall 0.77 against 0.46 without [M]): exposure 1/64-1/512 (15 % at 1/30),
readout 8-32 ms, MJPEG 60-95 with 4:2:2 / 4:2:0, noise, noise reduction, sharpening, tone, ghosting. Light: 15 % sodium, 15 % 4-50 lux, 10 % washed out, 15 % warm, glare, rest ordinary. Hue 15-40, white balance 2500-8000 K. Label = ball at mid exposure of its row. Non-POLLEN sets: tests only (no gain found [M], licences).
Loss: quality-focal heat, L1 centre, log radius, visible BCE; balls over 2 widths a frame weigh 3x (recall 0.62 now [M]). AdamW 2e-3 cosine, EMA 0.998, bf16, 50 k steps [G], then 5 k at 2e-4 with 40 % real; 2 seeds; checkpoint every 500; GPU < 6 GB, below normal priority. Export fp16 and int8 QDQ (last layer float).
**Corners net:** same body, one 960x544 frame, 44 maps; 15 k renders: camera 60-300 in, 10-95 in up, all tip states, 0-12 balls, people in front, warm light, glare, clutter in red and blue. Real pictures only for testing.
**Splits by video, fixed:** `dev` 70 files, `hold` 15 (looked at once per release candidate, every look logged in `eval/hold_log.tsv`), the team's own footage = test only. First labelling job (L): EVERY ball in 200 whole frames (100 dev, 100 hold), and in/out/bounced for all clips where it can be seen. Two labellers, differences settled by looking again.
**The loop** (`eval/why.py`; nobody tunes a threshold before it has run):
1. Collect every miss, false path and wrong outcome of a run (synthetic, dev clips, rehearsals) as triples with crop, truth, net output, path score.
2. **Find the cause by experiment, not by looks:** repeat the same case with ONE thing changed and see what brings the ball back: brightness x4, noise averaged, white balance true, streak halved, 2x size, occluder removed, neighbour ball removed, copy dropped, background moved, JPEG 95. Renders re-render; real frames use the image-space versions. The change that restores it is the
   cause; none = "unknown", opened by eye and named.
3. `why.md` table: cause x count x example sheet. Largest cause first.
4. Fix THAT cause: data (more of it, in the maker), net, search or physics. Add 50 fresh cases of it as a permanent test set.
5. Retrain or rerun 2 seeds. Kept only if that set improves, both seeds agree, and no other set loses > 1 point. Log line in `eval/loop.tsv` (cause, change, before, after).
6. Repeat until the gates hold or 3 rounds in a row change nothing: then the limit is written down as not met, with the cause. **Limits are never moved to fit.**
**Learning from the user's own sessions** (`train/harvest.py`, on demand): marks on accepted grade A paths where the net gave p < 0.2 = new positives; peaks on no path = new negatives. This is the first data from the real webcam. New weights replace the old only through the same gates plus a replay of all saved sessions. Weights that saw YouTube frames stay private; publishing is the user's decision.

## 12. Simulators (G, L)
- **Fast world:** `sim.py` Truth (physics the fitter doesn't have: knuckle force, spin decay, curved gain, drift) + pose, lens, odometry errors -> Evidence made directly from truth with misses, clustered false hits, walking clumps. Hundreds of sessions.
- **Full world:** the renderer makes the burst for the speed the program asked for: random room, lens (62-88 deg, k1 +-0.05), row time, light, laptop spot, people, HIVE built 0.15 in wrong per corner, MJPEG bytes, jittered stamps, tips on ball 7-9, balls that stay, bounce or pass. The real app reads it as a camera and talks the real protocol to `rehearse/robot.py`.
- **Fake robot:** `CameraBurst` translated to Go by `bb` behind a small socket program if that is quick, else a line-by-line Python copy tested on 10^4 shared random input traces against the Java.
- `faults.py`: section 10 plus belt slip 5-15 % per ball, gain -4 %, hood 2 deg mid-session, odometry 1-5 in, HIVE misplaced 2 in, shape 0.1-0.5 in, focal 5 %, row time +10 ms, stamp jitter 2-20 ms, 3 balls loaded, 30 % bounce-outs, yellow decoys, table byte flip.
- **Silent wrong** = PASS while some covered distance in 42-72 in makes < 80 % of the best possible. The number that matters most.
- Truth constants live in rehearse/ and are never tuned to help the program (TESTING.md).

## 13. Tests and pass limits
| Test | Limit | Today |
|---|---|---|
| **Real footage** | | |
| N1 hold: checked balls (322), p >= 0.2 | recall >= 0.93 within 8 px, median centre <= 1.5 px | 0.86-0.92, 0.9-1.7 px |
| N2 200 fully labelled frames | <= 2 false peaks a frame at 0.3 in the flight area; reported at 0.1-0.7 | ~2.2 (Cb), 6-16 (net) |
| N3 real rise-and-fall flights (196; hold ones apart) | path search finds >= 97 %, each with >= 5 marks | 99 % have 6+ at 0.3 |
| N4 clips without shots, one fixed start spot | <= 0.2 false paths a minute | unknown |
| N5 outcome on labelled real clips | >= 95 % of the sure ones right, >= 70 % sure | unknown |
| P1 real HIVE views (22 + 50 hold) + 50 without a HIVE | **0 wrong accepted**; >= 85 % accepted, rest asks for clicks | 14 of 15 side/corner |
| P2 the team's garage frames, clicks and net | same pose within 0.5 in at the CELL; feet within 10 px | by hand 0.8 px |
| **Simulation** | | |
| L1 light sets (garage, gym, warm, sodium, 10 lux, 4 lux, washed out, door, glare), painted and rendered | paths found >= 97 % each; 4 lux >= 90 % or light test red | sodium 7 %, dark 53 % of frames |
| L2 light test's verdict against what is then really found, 60 scenes | never green when < 90 % is found | - |
| P3 pose, 200 renders from the allowed area | >= 95 % right by itself, 0 wrong accepted; CELL point 90 % <= 0.5 in | 78 %; 0.51-0.58 |
| P4 pose from clicks 5 px off | 100 % | - |
| P5 wave, 40 cameras with blur and 2 ms jitter | row 1.5 ms, f 1.5 % in 90 %; still = refused. Fails: button removed | 0.23 ms without blur |
| F1 search, evidence with half the frames missed, 10 false a frame, walking clump, guess 15 % off, balls 0.10-0.9 s apart | >= 97 % (0.10 s: >= 90 %); <= 0.02 ghosts a burst | marks: 57-100 % |
| F2 height on rendered bursts, pose from the picture, 42-72 in | median <= 0.35, 90 % <= 1.0 in; session mean <= 0.5; claimed sd 0.7-1.4 x real | 0.2 / 0.6 sim |
| F3 outcome, half the balls near an edge | <= 2 % wrong among sure, >= 80 % sure; a test proves h isn't an input | - |
| T1 port against sim.py, 50 saved logs, same priors | table within 0.1 % | - |
| T2 200 fast sessions without faults | worst of 42-72 in: median >= 0.94, worst tenth >= 0.86; 33-72: >= 0.92 / 0.80 | 0.971 / 0.930; 0.950 / 0.846 (48 robots) |
| T3 same with camera 2 in off / drift / 5 % wrong labels | median >= 0.92 / 0.90 / 0.92 | 0.938 / 0.924 / - |
| T4 PCHIP Java against SciPy, 100 tables | 1e-6; <= 20 points bit-identical to before; distanceFor within 0.5 in except 2.5 in round the dip | - |
| **S1 fast world, each fault x 300** | **silent wrong <= 2 % per fault, <= 1 % overall**; no fault: PASS withheld <= 15 % | - |
| **S2 full world, 12 rooms and lights + 12 faults** | all end with a table or a true reason; 0 silent wrong; worst of 42-72 in >= 0.85 in 11 of 12; no hands in 11 | - |
| S3 crash and resume at 50 random moments; replay | same table; bit-identical bursts | - |
| R1 CameraBurst: every stop cause x every step, trigger held through page changes, restarts, faults; 10^5 random lines; synthetic pads | never a permit without a fresh real press; shut within the stated times on logged loop gaps | - |
| R2 link through a delaying, cutting, garbling proxy | recovers in < 3 s; clock error < its bound | - |
| R3 `bb cycle`, `bb check`, `bb apk` | clean, no test weakened | - |
| Q1 speed with everything running, 5 min | net p95 < 33 ms; burst result <= 5 s after SETTLE on GPU, <= 20 s on CPU; no camera gap by our fault | 7-18 ms |
| Q2 page screenshots of every state | a fresh reviewer says what's wrong and what to do | - |
A test on hold data or a fault rate is reported with its count and 95 % range.

## 14. Order of work
0. Lead, alone, first: `types.py`, `field.json`, `tests/fakes.py`, notes copied, `traj.py` cut loose from `tools/`, setup.py skeleton. Everything else starts after this small step.
1. All at once: B camera on files; C net runtime with today's `streak_long2` weights; D refine + clicks + checks; E search + fit + outcome on fake evidence; F tuner port (T1); G link + fake robot; H page on fake data; I maker, renders, both trainings started; J CameraBurst, ShotLink, page; K PCHIP, Go tests; L labels, fast world, why.py.
2. A joins it in the fast world: whole sessions on fake evidence. **From here on there is always a working product.** S1 starts and stays running.
3. Nets into it, full world, light test, corners net replaces clicks where sure. The loop of section 11.
4. Real clips end to end (N1-N5, P1-P2). Hold only for candidates.
5. Skeptics (not the authors): robot safety, tuner maths, replay, S1's silent wrongs opened one by one.
6. Docs: vision/SHOTCAM.md, FLYWHEEL_AGENT.md, AGENTS, AGENTOPS, ARCHITECTURE (new thread), DEV_NOTES (SDK hook, port), LOGS, EVOLUTION; `git add`; `bb cycle`, `bb check`, `bb apk`.
Decision rules so nobody asks: corners net misses P1 -> used only where sure, clicks otherwise. Ball net misses N3 -> add the 3-frame Cb scan (`data/videos/tools/scan.py`) into L. DirectML p95 > 33 ms on a quiet PC -> 0.36 M net. PyAV can't open MJPEG -> ffmpeg pipe. Wave misses P5 -> removed.
Cut in this order if needed: Explain, wave, 0.36 M control, colour map, resting-ball head. Never: whole-path evidence, clicks, own outcome, raw files + replay, permit tests, S1.

## 15. What only the real field can prove
1. Camera alone (once it may be opened): opens at 1080p30 MJPEG; 60 s of stamps and copies in the dimmest light; exposure steps real; effects off; focal; wave twice.
2. Robot on blocks, wheel off: loop time with and without the laptop, publish cost, round trip, cable out, Driver Hub Wi-Fi off, lid shut: time to blocker shut each.
3. The HIVE: up CELL's bottom edge 53.5 +-0.5 in with a tape (0.25 in of shape = 0.7 in of height [M]); tips on the 8th POLLEN.
4. Balls: weigh 10 POLLEN; real speed and angle scatter; bounce-outs, above all at 33-45 in where the ball enters rising; whether painted balls look like real ones to the net; real lift and drag.
5. The first 20 balls at 45 in, a person counting and a phone filming at 120+ fps if there is one: found 20 of 20, outcome >= 19 of 20, heights within 1.5 in of the phone. Until this has passed the page carries "NOT YET CHECKED ON REAL BALLS".
6. That a table made with target speeds holds in a match: worn belts overshot by 34-57 ticks/s at 1946 [M, log]. If the belts change, the table does too.
Every number that comes out different goes into `vision/notes/measured.md` and into the simulators' ranges, then S1 and S2 run again.

## 16. Limits of today's evidence
Search tests: 25 bursts a row, false marks uniform + one clump, simulated flights from the same family as the fitter, and the run on 16 false / 30 % missed didn't finish. Evidence sums: one ball, still scene, right colour known. Tuner: 48 robots a row, one residual family. The combination (templates + evidence) has not been run at all: F1 is the first test to write.
