# Shot Cam: design, accuracy first (2026-12-30)

Marks: [M] measured in simulation or on footage by us, [new] measured today for this design (`shotcam/design/*.py`), [S] source, [G] guess to test.
Nothing here has seen the real webcam, a real ball of this shooter, or the robot. Notes this builds on: `shotcam/{tuning,trajectory,localize,
robot_link,detector,lighting,render,runtime,field_cad,videos,datasets,check1,check2,check3}.md`. **Step 0 copies them to `vision/notes/`** (the scratchpad can vanish).

## 1. What decides the accuracy, and the seven design decisions
The table must be within ~1 % of the best speed (15 wheel ticks/s): 1.2 % off costs 3-9 points of make rate, 2.5 % costs 9-26 [M].
Random camera noise up to 2 in changes nothing [M]. What hurts, in order: constant camera bias (1 in = 1 % speed), robot-HIVE distance close in
(1 in = 5.4 in of height at 33 in, 0.6 at 45), balls lost or swapped, wrong wheel speed, then the balls' own spread (only more balls help).

| # | Decision | Why |
|---|---|---|
| 1 | **Search whole flights, not balls per frame.** Evidence maps of ~14 frames are summed along physical arcs that start at the robot, after the burst | [new] 48 of 48 flights found and each scored above every one of the 48 empty searches, in light where the net sees 7 % (sodium) and 53 % (near dark) of frames. At 4 lux ONE frame's best peak is the ball only 13 % of the time; the arc is still found 12 of 12 (score 31+ against 10 for the best empty one). Static scene, known ball colour, no people in it |
| 2 | **Calibrate the webcam once by waving the laptop at the HIVE for 8 s.** One fit gives row time, focal, k1, image centre and the HIVE's shape | [new] row time to 0.23 ms median, 0.41 worst of 8 (flights: 2.5-6.5 ms [M]); focal 0.7 %, k1 0.004. Held still it fails (3.4 ms) |
| 3 | **In/out is judged only from what the ball does AFTER the opening, never from the fitted height** | [new] camera 2 in off: independent labels 0.940 / 0.836 (median / worst tenth of the worst distance), labels computed from the height 0.868 / 0.526, no labels 0.842 / 0.583 |
| 4 | **Shared camera errors go to the tuner as shared unknowns**, not as one constant bias plus noise | a bias that drifts with distance and stop cost 0.945 -> 0.924 [M] |
| 5 | **Any laptop spot is allowed; its expected error is computed before the first shot** and weighs every ball. The page asks to move only if it matters | 90 deg to the shot: 0.4 in (90 %), 60: 0.7, 45: 1.1, behind the robot: 1.7 [M] |
| 6 | **Physics + priors + small residual, refit from raw data after every stop**; stations picked by expected loss; 44 balls + 12 check balls | 0.945 / 0.868 against 0.763 / 0.345 for today's counted tuner on the same robots, which gave 19 of 120 no table [M] |
| 7 | **Every burst's camera bytes (MJPEG as sent) and robot stream go to disk; the whole session replays offline** | any failure can be explained, fixed and rerun on the same balls |

Promise to the user: the predicted loss with its uncertainty, and "passed the check for something broken". Never "proven accurate": the check misses mediocre tables (5 of 17 caught [M]).

## 2. Shape
- **Laptop program: Go, no cgo, inside `bb`** (`bb shotcam`). Media Foundation, ONNX Runtime C API and adb's socket are called directly; all shown working from pure Go except the camera itself [M].
- **Training, rendering: Python** in `vision/py` (venv `vision/.venv`). Nothing in Python runs at the field.
- **Robot: Java 8** in TeamCode. **Page:** one embedded HTML + plain JS, no build step.
- DLLs (`onnxruntime` + `DirectML` 1.24.4, and MSVCP140, MSVCP140_1, VCRUNTIME140, VCRUNTIME140_1): `bb shotcam setup` fetches them, pinned by SHA-256, into `go/.bb/shotcam/`. Load ours by full path (Windows has its own).
- Models tracked in git: `vision/models/streak-<n>.{fp16,int8}.onnx` (~2 MB) + `card.json` (data, gates passed, licences).

```
webcam -> cam ring (MJPEG) -> LIVE: decode, HIVE watch, tip, motion, live net ----> eyes_ok, "4 seen"
   |            |                                                                      |
   |            +-> disk            BURST ENDS -> evidence maps (all frames, 1080p) -> arc search -> ball fits -> outcome
robot 31666 -> link + clock -> state ring ----> wheel speed at each launch ---------------+            |
                                                                                          v            v
                          page + Driver Hub <- next spot, table <- tuner (refit all) <- session fit: h, dist, shared factors
```

### Files (one owner each)
| Path | What |
|---|---|
| `go/internal/tools/shotcam/cmd.go` | commands: `run`, `setup`, `replay <dir>`, `sim`, `calib`, `bench`, `selftest`, `report <dir>` |
| `go/internal/shotcam/geom/` | vec, rotation, camera with rolling shutter, dense Cholesky, LM with priors |
| `.../hive/` | rib outlines and opening from `vision/data/field/hive.json`, cut to a tracked `hive_geom.json`; tilt states, opening plane, ball margin |
| `.../mf/` | camera list, open, native MJPEG samples, stamps, controls, Studio Effects, MJPEG decode (fallback: Go `image/jpeg`) |
| `.../frames/` | `Source` interface, 25 s ring of compressed frames, duplicate check, recorder |
| `.../ort/` | sessions on DirectML (each GPU) and CPU, timing, swap on failure |
| `.../detect/` | net pre/post, background model, colour and motion maps, peaks |
| `.../locate/` | `start.go` search, `refine.go` (port of `check0/loc/rf.c`), `wave.go` calibration, `watch.go` bump + tip |
| `.../flight/` | ball ODE, crossing, arc bank |
| `.../arcs/` | whole-flight search, per-ball fit, burst assignment, session fit |
| `.../outcome/` | through / over / short / wide / bounced / unsure |
| `.../wheel/` | wheel speed at a launch from raw counts |
| `.../link/` | adb socket, protocol, clock |
| `.../tuner/` | `fit.go`, `table.go`, `plan.go`, `accept.go` |
| `.../session/` | the state machine, files on disk, replay |
| `.../ui/` | 127.0.0.1:31667, page, WebSocket |
| `.../simrig/` | truth robots, detection-level world, fake robot on a port, rendered session player |
| `vision/py/{render,train,data,oracle}/` | renderer, training, label tools, golden cases from the Python prototypes |
| TeamCode | section 8 |

### Interfaces
Units: inches, seconds, radians inside; ticks/s for the wheel; pixels of the native 1920x1080 frame; laptop time = QPC ns (int64). Frame: code field frame (FIELD.md). Opening frame: u across, h up the face from the lip (0 = inner bottom edge), n into the CELL.
```go
type Frame struct { N int64; Stamp, Arrived int64 /*ns*/; StampKind uint8 /*device|sample|arrival*/; Jpeg []byte; Dup bool }
type Source interface { Info() CamInfo; Next(ctx) (Frame, error); Close() error }          // camera, replay, simulated
type Lens struct { F, K1, Cx, Cy, Row float64 /*s from row 0 to row 1080*/; Cov [25]float64; Mode string }
type Pose struct { R [3]float64; C [3]float64 /*in*/; Cov [36]float64; Tilt [2]float64 /*rad red,blue*/; Q Quality }
type Det  struct { Frame int64; X, Y, Sd /*px*/, Radius, Len, Ang, Score float64; T float64 /*s, its own row, mid exposure*/ }
type Ball struct { Burst, K int; T0, SdT0 float64 /*s laptop*/; U, H float64 /*in at the opening*/; CovUH [3]float64
    F []float64 /*dH per 1 sd of each shared factor*/; FDist []float64; Dist, SdDist float64 /*turret centre to aim point, in*/
    V, Elev, Entry float64; Seen, Thrown int; Out Outcome; Wheel, SdWheel, Target float64 /*ticks/s*/; Flags uint32 }
type Outcome struct { Through, Stayed float64 /*probabilities*/; Kind uint8; Independent bool }
type Stop struct { ID int; OdoDist, OdoAge float64; Phi float64; Cell uint8; Balls []Ball }
type Tuner interface { Refit([]Stop) Post; Table(Post) Table; Next(Post, Reach) Plan; Check(Table, []Stop) Verdict }
type Table struct { D []float64 /*33.0..72.0 step 1.5*/; W []float64 /*TARGET ticks/s*/; Pin, SdPct, Loss []float64 }
```

## 3. Camera (`mf`, `frames`)
1. Open "ASUS FHD webcam" (or any chosen camera) at native **MJPEG 1920x1080 30**; never let Windows crop. Keep the camera's own JPEG bytes in the ring (25 s, max 400 MB) and on disk per burst.
2. Before streaming: Studio Effects framing = manual, blur, eye contact and relight off, **read back**; not off = refuse to tune and say which Windows switch. It is hooked to this very webcam [M].
3. Exposure priority 0, power line 60 Hz (or 50, from the bands), backlight compensation 0, white balance frozen after 2 s. No focus control on this model [S]: a missing one isn't an error.
4. **Exposure ladder:** start -7 (1/128 s). Meter the HIVE region. Bright (saturation at gain minimum): -8. Dark: stay at -7 and raise gain to maximum; go to -6 only if the arc test of step 6 fails at -7. Never slower than 1/64. Control refused: run on auto, measure the real streaks, widen everything by the measured exposure.
5. Pixel checks: one step halves linear brightness (+-25 %), still patch drifts < 2 % in 10 s, >= 29 distinct frames a second, stamps on a line (rms < 3 ms; else fit frame times to a steady clock and flag). Repeat the patch check between bursts; re-gain only between bursts.
6. **Light test:** paste 200 synthetic arcs (ball colour in this light, streak length for this exposure) into the last 5 s of real frames and run the real search. >= 98 % found: green. 90-98 %: yellow. Under 90 %: "Too dark or washed out here. Turn a lamp on the HIVE", with the measured number. This turns "all lighting" into a measured statement in the room itself.
7. Copies (mean difference under 0.15 of the noise) are dropped but keep their number, so gaps are known. Time of a pixel = stamp + row / 1080 * Row + constant; the constant is absorbed by each ball's launch time.

## 4. Where the laptop is (`locate`)
**A. First time per webcam mode: the wave.** Page: "Tip the lid up and down and turn the laptop left and right, HIVE in view, 8 s", live bar until yaw and pitch both covered +-6 deg with a peak over 30 deg/s.
- Per frame: ribs by `refine.go`. One least-squares over ~150 frames: 6 per frame (rotation rate from the neighbouring frames), focal, k1, centre, row time, 3 offsets per rib corner (prior 0.15 in), both tilts. Priors: focal 0.55-0.95 x width, k1 0 +-0.08, centre +-15 px, row 20 +-10 ms.
- Accept: rms < 1 px, row time sd < 0.6 ms, focal sd < 1 %, first half and second half of the wave agree (row 1 ms, focal 1.5 %). Save per camera + mode in `%LOCALAPPDATA%/shotcam/lens.json`; later sessions start from it. Not accepted: "again, a bit faster". Skipped: focal and row time stay loose and the tuner knows it.
- The HIVE's corrections are saved per HIVE (name it once): CAD shape to 0.1 in or better decides the last 0.5 in at the CELL [M].

**B. Every session: the start.** White-balance the picture on the white floor panels / tag stickers first, mask clipped glare (warm light broke 4 of 9 starts, glare 5 of 9 [M]).
- Proposers, independent: (1) red/blue line maps against rim templates over a grid of views x scale x 4 tilt states, extra views within 15 deg of side-on and at 60-110 in where it failed (78 % right [M]); (2) `ribnet`, a 40-corner heatmap net trained on renders; (3) four clicks on the picture.
- Refine the best 15 with `refine.go` (2.5-5 ms each [M]) on ribs of both ends, skip the middle of bottom edges, legs with loose weight (sd 0.5 in).
- **Accept only if all hold:** camera 60-300 in away, 10-95 in up, roll < 8 deg; HIVE 150-1900 px wide; >= 4 different ribs, >= 40 % of samples found; rms <= 1 px; score >= 0.35 and >= 0.10 over any other pose or state; legs / foot bars within 8 px using bar width and both edges (this rule must be written as code and tested, a naive one failed [M]); focal within 5 % of the saved one; the CELL aim point repeats within 0.3 in over 3 fits on different frames. The laptop's own position is not a gate.

**C. Live watch,** every frame: 560 rib samples, all four tilt states scored. Same shift over all ribs > 0.5 px for 0.5 s = bumped: pause, relocalize. One HIVE changed = tip, voted over 10 frames. Under 25 % of ribs visible = somebody in the way: hold. During a burst the target CELL's tilt is refitted from its own ribs in the frames around each crossing, so a shaking HIVE moves the opening with it.

**D. Placement forecast.** After B, propagate the real covariances (pose, lens, 1.5 px, drag and lift priors) through 3 mock shots per station and per side of the field: gives sd of h and of distance at 33...72 in.
- Good < 0.5 in, usable < 1.2, weak above. Weak at a station that matters: "Move the laptop to the side of the field, beside the HIVE, 8-12 ft away, on a table or higher" with a small top view (robot, HIVE, laptop, where to go). "Go on anyway" is always there: weaker balls count less, more balls are asked for.
- The far stations (54-72 in) need a corner; the plan picks the left or right corner with the smaller forecast error, and the half whose CELL is up.
- Advice text aims at 70-80 deg off the shot line: best for the ball, and away from exactly side-on where the start fails.

## 5. Seeing the balls (`detect`, `arcs`)
**Live pass** (every frame, only for the driver and safety): net on one 640 crop around the predicted arcs, DirectML 3-8 ms [M], CPU int8 15-21 ms. Counts launches, says `eyes_ok`. Never used for tuning.

**Burst pass** (from 1 s before the blocker opens to 1.5 s after the last launch, all frames, native resolution, region = projected arc tube + CELL + 80 px). Three maps, each turned into "sigmas over this room's own noise":
1. `heat`: StreakNet's calibrated log-odds on frames t-1, t, t+1 (true neighbours, copies skipped).
2. `colour`: per pixel ((I-B)^2 - (I-C)^2) / 2 sd^2 summed over Y, Cb, Cr, clipped to +-6. B = median of quiet frames, sd = its temporal noise (floor 0.7), C = ball colour here: first from the ball's paint under the measured white, then relearned from confirmed balls. Correlated with a streak-shaped mask for the speed and exposure.
3. `motion`: |I - B| in luma, same mask, for when C is unknown.
E = 0.5 heat + 0.35 colour + 0.15 motion, capped at 12 per frame [G weights: fit them by logistic regression on the labelled clips].

**Arc search.** Bank per stop: launch speed +-15 % (25 steps), elevation +-6 deg (13), azimuth +-4 deg (9), from the turret position, drag/lift nominal, projected with rolling shutter; launch time every 4 ms over the burst. Score = sum of E along the arc. Keep local maxima, refine 20 with the 9-parameter physics, take the best, remove its evidence, repeat (max 6 arcs; two arcs within 60 ms must beat one by the threshold).
- **Threshold from the same room:** the same search on the 10 s before the burst, blocker shut, gives the score of nothing; accept above the Gumbel 0.1 % point, at least 1.5x the best empty score.
- Also required: >= 6 frames over 2 sigma, <= 30 % of visible frames under 0, starts within 6 in of the turret exit and within 0.15 s of the blocker being open, rises >= 6 ball widths. That separates shots from spilled and tipping balls (20 of 20 kept, 1 of 18 drops [M]).
- 3-5 frames only: "not seen", never a miss.

**Centres.** Along an accepted arc: the net's centre if score > 0.3 (its sigma x 4, checked again after training), else the colour map's local peak (sd >= 1.5 px). Definition everywhere: ball position at mid exposure of its row.

**Per-ball fit:** Gauss-Newton, x = [speed, elevation, azimuth, t0, drag, lift, exit x, y, z], prior sd 8 %, 3 deg, 2 deg, 0.15 s, 18 %, 0.15 (signed, centred +0.10 backspin), 0.75, 0.75, 0.4 in; ball 24.9 g, 2.8 in, Cd 0.45; RK4 25 ms; Cauchy loss; 12 rounds. Only points before the crossing.

**Session fit** after every stop, all balls together: shared = camera pose, lens, row time (tight from the wave), CELL offset, Cd, Cl, exit height; per stop = turret x, y, aim (prior from odometry 1.5 in, 2 deg); per ball = speed, angle, side, t0, drag +-6 %. Schur complement over balls. Output per ball: h, u, own sd, and `F` = change of h per 1 sd of the leading 12 directions of the shared covariance; the same for the distance.
- Residual size proves nothing (a wrong row time gives 0.93 px instead of 0.85 [M]). Alarms instead: residual trend against row, column and time; > 25 % of points thrown out; Cd outside 0.33-0.60; launch time against blocker opening.
- **Bias check for free:** the first ball that settles in an empty CELL lies against the back wall at a known height. Measured height off by > 0.6 in twice: relocalize; still off: stop and say it.

## 6. In or out, without using the height (`outcome`)
After the crossing time a ball that went in meets the back wall 12 in later (70-110 ms); one that missed keeps flying. Score the same evidence maps over the next 0.25 s for:
`stopped inside` (evidence in the CELL's outline, none beyond) / `flew on over` / `flew on beside` / `hit low and fell` / `came back out` (a new falling arc starting at the opening within 0.6 s), plus the CELL's own before/after picture (one ball more).
- Softmax of the summed scores, calibrated on labelled clips -> P(through), P(stayed). Largest < 0.8: `unsure`, passed on as a probability. A person in front, HIVE tipping or ball hidden: no label. `Independent=false` if fewer than 2 frames after the crossing carried it: then the tuner ignores the label.
- The geometric h never enters. Disagreement between the two is the best alarm for camera bias: over 15 % of clear balls = relocalize, show the balls.
- Through and stayed are separate: a bounce-out says nothing about speed, its share is learned and reported ("5 of 20 bounce out from 36 in").
- **Optional Claude look** (off by default, plan login only): after a burst, one contact sheet cropped to CELL and ball for `unsure` balls, `claude -p` in the background, 60 s limit, API key variables removed. Its answer is only shown beside the ball and stored; it never enters the fit.

## 7. The tuner (`wheel`, `tuner`)
**Wheel speed a ball met.** Raw counts of both encoders with their hub times; smoother over the whole burst (state = speed, load; the robot's own FlywheelModel and power), read at launch time minus 20 ms (one shared lag, prior +-15 ms, fitted). Expected sd ~10 ticks/s; a 120 ms window of raw counts has 17.5 [M], so its sd always travels along. Robot contacts are only a hint. No good encoder or clock bound > 2 ms: use the target with sd 30 and flag.

**Unknowns (prior sd):** hood angle 59.5 (3 deg), ln gain ln 0.5 (0.08), gain slope in ln wheel (0.2), ln Cd ln 0.45 (0.3), lift +0.10 (0.2), odometry bias (1 in), per stop distance jitter (0.5 in), Gaussian-process residual of ln speed over distance (1.5 %, length 10 in, 6 knots), **12 shared camera factors (N(0,1), loadings F)**, **drift of ln gain per 10 balls (0.3 %)**, wheel error per ball (its sd). Ball speed scatter from the data, shrunk to 1.5 %.
- Heights: 95 % normal / 5 % flat over 60 in, with the fit's own uncertainty in the outlier test. Outcomes: P(through) from the pentagon with a ball-radius margin that is itself learned (0.9 +-0.7 in), soft labels. Distance: camera launch point and odometry both.
- Gauss-Newton + Fisher, 8 rounds, Laplace covariance; if the largest standardised step in the last round > 0.1, 2000 importance samples check it. Refit from raw every time.
- **Distance means the true one, in the HIVE's frame** (turret centre to aim point, as `Shooter.shotDistance` defines it), because a match field stands where the CAD says. A home HIVE off its marks or a wrong relocalization pose shows up as odometry bias: over 0.7 in it is shown ("the robot believes it stands 0.9 in too far; measure HIVE to wall"), never baked in silently.

**Table:** 27 knots, 33-72 in every 1.5; at each the TARGET with the highest mean P(in) over 40 draws x angle, speed, 0.8 in distance scatter x the logged (contact - target) offsets of that speed range. Cut knots over the wheel's top (max 2250) or with best P(in) < 0.35. Not forced to rise: it dips near 50 in.

**Next stop:** for all knots x speed -3.5 / 0 / +3.5 % x both field corners, the covariance after 4 more balls using the forecast camera error there; smallest (worst + mean) expected loss. Start 45; stops 1, 6 and 11 at 45 +-4 as drift anchors; max 3 in a row at one spot; fallback order 45, 66, 36, 54, 33, 72, 42, 60, 39, 48, 69. Any spot within +-4 in is taken with its real distance.
**Stop when** 44 balls, or >= 24 and predicted worst loss (90 % bound) < 5 %. Weak camera or > 1 in odometry trouble: up to 60. The page always offers "2 more stops: expected worst loss 6 % -> 5 %".

**Check:** the exact table through the robot's own interpolation, 12 new balls at 40.5, 51, 61.5 in. FAIL if the chi-square of the stops' mean height errors or the binomial of labels has p < 0.02 (stops without a height are left out; none left = not checked, shoot again). First FAIL: learn from them, 2 more stops, check at 37.5, 48, 57. Second: old table stays, says side, size and place. PASS: add the balls, rebuild, write.
Expected in simulation: 0.945 median / 0.87 worst tenth of the best possible at the worst distance; from 9 of 10 robots, not all.

**HIVE:** 7 POLLEN hold, the 8th tips [S]. The camera watches, never counts. After two good stops the other CELL is up: the plan moves to the other half (same distances). No permit while a HIVE moves or the CELL is down: "Tip the RED HIVE back or go to the audience half".

## 8. Robot side (Java 8)
Spec = `robot_link.md` sections 4-8 with these corrections from the checks:
| File | Change |
|---|---|
| `Utility/ShotLink/ShotLinkCore.java` (new, pure) | frames, rings, command checks, session ids. In `go/translate/robot-files.txt` so Go tests run it |
| `Utility/ShotLink/ShotPermit.java` (new, pure) | the only place that may allow a shot. A fresh press is required after every step or page change, restart and fault: trigger must be seen released first |
| `Utility/ShotLink/ShotLink.java` (new) | port 31666, one MIN_PRIORITY daemon, NIO selector, open from INIT to stop; `GET /` and `/state` read-only page. Wake-up at most every 10 ms, publish time recorded |
| `Utility/ShotLink/PadWatch.java` (new) | gamepad packet times AND the trigger value from the packet itself; synthetic or unassociated packets don't count (closes the dashboard hole) |
| `Tuners/FlywheelInterpolationTuner.java` | new CAMERA page and steps LOCATE, WAIT_LAPTOP, DRIVE, AIM, READY, SHOOT, SETTLE, JUDGE, CHECK, DONE, FAULT. No laptop = today's tuner |
| `Systems/Blocker.java`, `Systems/Intake/Intake.java` | `public boolean permit = true`, ANDed into feeding in both |
| `Systems/Flywheel/FlywheelVelocityModel.java` | PCHIP (Fritsch-Butland) when the table has >= 20 points, polynomial as now below that; flat outside. `evaluate` stays the one entry, `distanceFor` unchanged |
| `Tuners/FlywheelAgent/FlywheelSession.java` | unchanged keys, plus `source=shotcam`, `loss`, `report` |
| `go/internal/tools/tuningpull/flywheel.go` | accept up to 40 points; the rest (800-2300, rising) stays |
- Person holds gamepad 1 right trigger, fresh press per burst. Blocker opens only with step READY, pad packet < 200 ms, laptop ALIVE < 400 ms with `eyes_ok`, wheel and aim gates. Any stick, other button, STOP, > 1 in or 2 deg of motion, battery < 9.5 V: shut in the same loop, never resumes. Limits to state: 0.35 s after a lost Driver Hub, 0.5 s after a pulled cable, plus servo travel; one ball may still fly.
- No drivetrain command exists. Speed 1200..min(2250, wheel top), +-12 % round the fit. FAULT goes back to DRIVE.
- State every loop: pose + age, turret pose and error, both raw counts + time, power, target, blocker, battery, trigger, faults (~45 doubles, 13 kB/s). Events have ids; a gap in ids marks the burst unknown.
- Clock: 10 pings/s, lowest round trip per 2 s, line over 60 s, slope +-200 ppm. Bound > 2 ms: no wheel speeds from this burst.
- Relocalize when the pose is older than 4 min or 300 in, or odometry and camera distance differ by > 2.5 in at a stop.
- **Into the robot:** PASS -> `result.properties` on the robot -> laptop runs `bb tuning` (existing pull writes ShooterConstants) -> page shows old and new table and one button "Build and install on the robot" (Gradle, hidden, after the OpMode is stopped). Until pressed, matches use the old table and the page says so.

## 9. Page (127.0.0.1:31667) and Driver Hub
- One big sentence, same on both: "Drive to 45 in: 7 closer. Load 4." / "Hold RIGHT TRIGGER." / "3 in, 1 short." / "Laptop moved. Hold on."
- Live picture with the HIVE wireframe (green / yellow / red), arcs of the last burst drawn on it, each ball's crossing on a drawing of the opening with its error ellipse, click a ball = its frames.
- Table curve: old, new, uncertainty band, balls as dots; predicted loss; next stop on a top view. Lights: camera, light test, pose, robot link, clock, battery. STOP = space bar.
- The person can overrule a ball (in / out / not a ball); stored as such, refit at once.
- Plain words, large type readable from 10 ft, sound for "shoot" and "done".

## 10. Training
**StreakNet S** (0.85 M parameters, own code): YCbCr of 3 frames, space-to-depth 4, residual U-Net 32/48/64/96, stride-4 heads: centre heat + offset, log sigma, log radius, visible share, streak (length x cos 2a, sin 2a), second heat for resting balls. **ribnet:** same body, one frame, 40 corners + red/blue rib map.
1. **Data now:** renderer extended with `hive.json` shapes, people cut-outs, tag stickers, neighbour frames (triples with 1- and 2-frame gaps), true MJPEG, hole pattern, 1-6 balls incl. touching, streaks to 150 px, balls behind plastic. The webcam model is the part proven to matter (recall 0.77 against 0.46 without [M]).
   Light mix: 20 % sodium / narrow band, 20 % 4-50 lux with sensor noise, 10 % washed out, 15 % glare on the panels, 5 % half daylight half lamp, rest ordinary. Exposure 1/64-1/512, 15 % at 1/30.
2. Mix per batch: 60 % renders, 25 % 2D ball maker (hue 15-40, random), 15 % real crops from the checked clips outside `hold`, unlabelled areas ignored; hard negatives = the 287 look-alikes + mined false hits (NECTAR, shirts, scoreboards, wheels).
3. AdamW 2e-3 cosine, EMA 0.998, bf16, 64 crops of 256, 50 k steps, GPU < 6 GB, below normal priority. Quality-focal heat, L1 + Laplace centre, streak weight 3x only if recall of fast balls doesn't fall, fast balls (> 2 widths a frame) weighted 2x. Two seeds.
4. **One round of self-training:** run the arc search on the unlabelled clips, keep detections lying on accepted arcs (>= 6 frames), retrain.
5. Choose on real `dev` clips; `hold` (14 videos, 322 balls) once per release candidate. Weights shipped are trained without opentt, frc_fuel, fmo, tracknet_tennis, pickleball_p2 (licences); they serve as tests.
6. Export fp16 and int8 QDQ (last convolution in float: F1 0.944 against 0.942 [M]); parity test.

## 11. Simulators, from fast to complete
- **S1 tuner world:** port of `sim.py`'s truth robots (hidden physics differs from the fitter's), plus drift inside a session, camera errors as real factors, bounce-outs, wrong labels, a 1 in misplaced HIVE. Thousands of sessions.
- **S2 detection world:** port of `traj.py` with lift, knuckle force, row time, stamp jitter, clustered false hits, occlusion, HIVE shake; runs arcs-from-detections, session fit, outcome, wheel, tuner, plan and the fake robot in one process.
- **S3 pixel world:** the renderer makes the burst for the speed the program asked for (robot, HIVE state, ball arcs, light, webcam, MJPEG bytes, stamps); the real program reads it as a `Source` and talks to the real protocol. Same binary as at the field.
- **Fake robot:** the translated Java (`ShotLinkCore`, `ShotPermit`, `ShotTuneEngine`, Flywheel) on 127.0.0.1:31666 with a proxy that delays, cuts and garbles.
- Truth numbers live in `simrig` only and aren't tuned to make the program look good (TESTING.md).

## 12. Failures
| What happens | How it's noticed | Reaction |
|---|---|---|
| Dark, sodium, washed out | light test under 98 / 90 % | gain, -6, then "lamp on the HIVE"; colour + arc maps carry balls the net misses |
| Light changes mid-session | still patch, B's noise | re-gain between bursts, background and C rebuilt; that burst flagged |
| Exposure refused or not real | halving test, streak length against track | auto mode, exposure measured, wider sd |
| Auto framing / crop | read-back; ribs scale without a bump | stop, name the Windows switch |
| Under 29 frames/s, copies, bad stamps | frame counter, line fit | dropped, steady clock, wider sd |
| HIVE not found, wrong pose | section 4 gates | sentence, wireframe, four clicks; never shoots |
| Laptop bumped or slid | all ribs shift | pause, relocalize; balls of that burst refitted with the poses before and after, or thrown away |
| Bad placement | forecast | says where to go; or goes on with honest weights and more balls |
| HIVE built or placed off CAD | wave's shape, bias check, odometry bias | shape used; placement shown to the user |
| Person in front | ribs / tube hidden | no permit; mid-burst: balls without >= 6 frames are "not seen" |
| Yellow shirt, floor balls, NECTAR | empty-room threshold, start and rise rules | no arc |
| Two balls close or touching | two-arc test | both kept if each has >= 6 own frames, else the burst's timing decides, else unsure |
| Fewer arcs than balls loaded | count against 4 | "saw 3 of 4": three used, none invented |
| Bounce-out, rim | new arc at the opening, kink | through / stayed apart |
| HIVE tips or swings | tilt watch | scoring paused, next half; falling balls can't be shots |
| Labels and heights disagree | > 15 % | relocalize, show balls, no table until solved |
| Later balls slow, wheel over target | contact - target per range | in the table; > 60 ticks/s: "run the Flywheel Autotuner" |
| Belts drift | anchors at 45 in, drift term > 1.5 % | says it, stops learning from older balls |
| Clock bound > 2 ms, encoder dead | link, SpeedReader | target used with wide sd, or fault |
| Cable, OpMode, Driver Hub, app, two laptops, adb server | `robot_link.md` section 10 | as there; bursts already seen are safe on disk |
| GPU fails, slow or full | session error, p95 > 60 ms | next device, CPU int8; the burst pass may take seconds, nothing is lost |
| Laptop sleeps, lid, disk full | clock gap, free space | awake request; resume the session from disk |
| Program crashes | - | every burst is on disk before the next permit; restart offers "go on with stop 7" |
| No net, no Claude, no internet | - | everything works; the Claude look is hidden |
| Table refused, check fails twice | verdict | old table stays, reason and the balls shown |

## 13. Tests and limits
| Test | Pass |
|---|---|
| Go ports against Python prototypes, same inputs (`oracle/`): flight, crossing, per-ball fit, tuner fit | 0.01 in, 0.02 in, 0.05 in, table 0.1 % |
| Go refine against `rf.c`; one frame | 0.05 px; < 5 ms |
| PCHIP Java (translated) against SciPy, 60 shooters; `distanceFor` | 1e-9; window centre within 0.4 %; within 0.5 in except 2.5 in round the dip |
| Wave, 40 simulated cameras with blur and 2 ms stamp jitter | row time < 0.6 ms, focal < 1.5 %, k1 < 0.02 in 90 %; standing still refused every time |
| Start, 200 rendered views (all lights) + 40 real frames + 40 without a HIVE | >= 95 % found or asks for clicks; **0 wrong poses accepted** |
| Tilt state, 400 rendered + 144 real labelled HIVEs | 99.5 % / 98 % of those not refused |
| Bump 0.25 deg; person hiding 50 % | flagged < 1 s; no false bump in 1000 frames |
| Net on `hold`: found at the tracker's threshold; false marks a frame | >= 97 %; <= 3 |
| Arcs on real clips (196 checked flights) | >= 98 % with >= 6 points; <= 1 false arc a clip minute, from a given start region |
| Arcs in S3, each light alone (garage, gym, sodium, 10 lux, washed out, door, glare), 100 balls each | >= 97 % found (4 lux: 90 % or refuses to start); <= 1 false per 100 bursts |
| 4 balls 0.10-0.4 s apart | <= 1.5 % swapped or lost at >= 0.15 s, <= 6 % at 0.10 |
| Crossing height, S3, 60-110 deg / 45 deg / behind | 90 % within 0.6 / 1.3 / 2.0 in; session bias rms <= 0.35 in; claimed sd right within 25 % |
| Outcome, S3 with half the balls near an edge; real clips labelled by eye | >= 97 % of those not `unsure` right, <= 15 % unsure; >= 95 %. A test proves h isn't an input |
| Wheel speed at launch, replayed counts with a made dip | bias < 5, sd < 12 ticks/s |
| Tuner S1, 120 robots, 44 balls | median >= 0.93, worst tenth >= 0.83 at the worst distance, better than the counted tuner on >= 80 % |
| Same with camera 2 in off / at 45 deg / drift / 5 % wrong labels | median >= 0.92 / 0.92 / 0.90 / 0.92 |
| Check: sound sessions failed / gain 4 % low caught | <= 12 % / >= 75 % |
| Whole session S3, 6 robots x 3 lights x 2 placements, no hands | all end with a table or a true reason; table within 1.5 % of truth at 42-72 in, median 0.8 % |
| Link: every stop cause x every step; 1e5 random frames; 60 ms jitter; cut anywhere | blocker never opens without a fresh press; stops within limits; no lost event unnoticed |
| Replay of a recorded session | identical table, bit for bit |
| Speed, busy PC | live pass keeps 30 fps; result <= 6 s after a burst on GPU, <= 20 s on CPU |
| Kill the program at any step | restart loses at most the open burst |

**First day with camera, field, balls** (page walks through it, nothing assumed): 1 camera checks and light test; 2 wave twice, must agree; 3 a still ball held at the lip's middle and at the peak: h within 0.5 in; 4 link, cable pull, Driver Hub off with the wheel stopped; 5 twenty balls at 45 in, scored by a person and, if a phone is around, filmed at 120+ fps: outcome >= 19 of 20, arcs 20 of 20; 6 weigh ten POLLEN (kitchen scale) if possible; 7 tune.
Every number that turns out different goes into `vision/notes/measured.md` and the ranges of the simulators.

## 14. Order of work
Each package has the interfaces above from day one, a fake behind each, and its test; parallel inside a wave.
0. Copy notes; `geom`, `hive`, interfaces, golden cases (`oracle`), `S1`.
1. a) `tuner` + `accept` on S1; b) `flight` + ball/session fit on S2; c) `refine`, `watch`, `wave`; d) renderer triples + lights; e) robot Java + `link` + fake robot; f) `mf` on files, `ort`, `frames`; g) PCHIP + importer.
2. h) StreakNet + ribnet training; i) `detect` maps + arc search on S3 and real clips; j) `start` with gates; k) `outcome`; l) `wheel`; m) page.
3. `session` joins everything on S2, then S3. Every failed session is replayed until the cause is known; the cause becomes a test.
4. Self-training round, hold-out gates, whole-session matrix, CPU-only run, a machine without our DLL folder.
5. Docs: `vision/SHOTCAM.md` (how to use, one page), DEV_NOTES, ARCHITECTURE, AGENTS lines, `bb cycle`, APK build. Then the first-day list with the user.
If something must be cut: ribnet, Claude look, self-training, CPU speed. Never: whole-flight search, wave, independent outcomes, replay, permit tests.

## 15. What today's experiments did and didn't show
- `tbd.py`: 12 flights + 12 empty bursts a light, `isp.py` frames 960x480, garage photo behind, 13 frames, 1/128 s, MJPEG. Arc error 1.4-2.8 px median before any fine centring. Image-plane parabola, right ball colour, nobody moving, one ball. Real people and 4 balls are untested.
- `wave.py`: 8 cameras a row, 40 corners at 0.7 px (60 % seen), 75 frames. No blur, no stamp jitter, corners instead of ribs. Focal worst 1.6 %: more views or a second wave help.
- `label.py`: 40 robots a row, camera bias sd 2 in.
