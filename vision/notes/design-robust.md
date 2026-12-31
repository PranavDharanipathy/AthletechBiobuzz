# Shot Cam: design, built so it can't be wrong silently

2026-12-30. Tags: [M] measured, [Sim] simulated by the research agents, [S] a source says so, [G] my guess, to be tested. Inches, degrees, seconds, wheel ticks/s.
Frame = Pedro field frame (docs/FIELD.md). Nothing here has run on the webcam, the robot or a real ball.

## 0. The idea
Three rules decide everything else:
1. **A number is guilty until two unrelated things agree on it.** Every quantity that reaches the table has a second witness (section 3). No witness = lower weight or not used. Never a silent default.
2. **Quarantine, then admit.** A burst is recorded, checked, and only then given to the tuner. The raw video and logs are kept, so a fault found later re-judges old balls (or drops them) and the fit is redone from the raw log.
3. **Three answers, never two:** yes / no / "I don't know, because ...". "Don't know" stops the shooting, says one sentence with the cause and the cure, and re-checks itself after the cure.

What it may claim at the end: "12 check balls at 3 new distances landed where the table said. Expected make rate per distance: ...". Never "proven accurate": the check catches about 85 % of a 4 % gain loss and
68 % of a 2 deg hood error, and passed 12 of 17 mediocre tables [Sim]. Sections 8.5-8.6 add two more alarms; the screen shows the rate measured in our own fault tests.

## 1. What runs where
| Part | Language | Why |
|---|---|---|
| `bb shotcam` on the laptop: supervisor, brain, robot link, page | Go 1.27, no cgo, standard library only | one hidden exe, same as `bb`; Go already ran ORT and Media Foundation here [M] |
| `bb shotcam eyes` (child process, same exe): camera + net | Go + `onnxruntime.dll` 1.24.4 (DirectML build) | a GPU driver hang or COM crash kills only the child; the supervisor restarts it, on the next device |
| Page | plain HTML/JS/canvas embedded in the exe, `http://127.0.0.1:31667` | no install, no firewall question expected [G] |
| Robot: `ShotLink`, `ShotPermit`, CAMERA page in "Flywheel Shot Tuner" | Java 8, port **31666** | without a laptop the tuner stays exactly as today |
| Training, renderer, analysis | Python 3.14 + torch, `vision/.venv` | never shipped |

Laptop budget: < 1.5 GB RAM, eyes a bit above normal priority for the capture thread only, the rest below normal. Children: CREATE_NO_WINDOW, in a job object that ends them with the parent.
DLLs are never committed: `bb shotcam setup` takes them from the official `onnxruntime-directml` 1.24.4 wheel (sha256 pinned) into `go/.bb/shotcam/`, plus `DirectML.dll` and the four VC runtime DLLs
(MSVCP140, MSVCP140_1, VCRUNTIME140, VCRUNTIME140_1) app-local. A missing one is named in plain words. Load by full path: System32 has an old onnxruntime.dll [M].

### Files (one owner each)
```
go/internal/shotcam/
  types/      types.go                the structs of section 2, nothing else
  session/    log.go replay.go        append-only log, resume, replay
  camera/     mf.go controls.go stamps.go file.go fake.go     Media Foundation, exposure, frame clock, video-file and sim sources
  net/        ort.go devices.go peaks.go                      ORT C API by DLL, device ladder, heatmap -> detections
  classic/    chroma3.go                                      3-frame Cb/Y motion detector (second witness, CPU proposals)
  hive/       model.go rims.go search.go refine.go checks.go tip.go swing.go     geometry from hive.json, pose, tip state, bumps, lens
  flight/     ode.go fit.go cross.go session.go               drag+lift flight, per-ball and per-session fit
  track/      assoc.go                                        detections -> balls
  judge/      judge.go tipcount.go                            grade, outcome, ledger
  tune/       model.go table.go plan.go accept.go drift.go    port of shotcam/tuning/sim.py's fitter, picker, checks
  trust/      trust.go doctor.go rehearse.go                  the checks, causes and cures, in-place self test
  link/       adb.go proto.go clock.go                        adb socket, SHOTCAM/1, clock fit
  brain/      brain.go                                        state machine; the only package that decides
  page/       page.go assets/                                 UI
  twin/       twin.go faults.go                               simulator: fake robot, fake eyes, fault list
vision/model/  streaknet.onnx streaknet_int8.onnx rimnet.onnx model.json (sha256, training id, gate results)
vision/data/field/hive.json -> copied to go/internal/shotcam/hive/hive.json (tracked)
vision/py/     render/ (from render_proto) streaknet/ rimnet/ eval/
vision/sessions/<time>/   git-ignored
TeamCode: Utility/ShotLink/{ShotLink,ShotLinkCore,ShotPermit}.java, Tuners/FlywheelInterpolationTuner.java (CAMERA page), Systems/Blocker.java (permit), Systems/Intake/Intake.java (permit),
          Systems/Flywheel/FlywheelVelocityModel.java (PCHIP), Constants/ShooterConstants.java (FLYWHEEL_PCHIP)
Sim: TuningAnalyzer.java (writes 27 knots + FLYWHEEL_PCHIP), copyTeamCodeSources (+ShotLinkCore, ShotPermit)
```

## 2. Interfaces (Go; the same names go into the log as JSON)
```go
type Frame struct { N uint64; Stamp int64 /*QPC ns, device stamp*/; Arrival int64; StampKind uint8 /*device|arrival*/; W,H int; JPEG []byte; Copy bool }
type Detection struct { FrameN uint64; T float64 /*laptop s, row time included*/; U,V float64 /*px, MIDDLE of streak = ball at mid exposure of its row*/
  R, LenX, LenY float64 /*px; axis has no sign*/; Vis, Score float64; Sigma float64 /*px, calibrated*/; Net, Classic bool }
type CameraModel struct { F, K1, Readout float64 /*px, -, s for 1080 rows*/; Cov [3][3]float64; ExposureS float64; Mode string; MeasuredAt string; Witnesses []string }
type Pose struct { R [3]float64; T [3]float64 /*in, field frame*/; Cov [6][6]float64; Tilt [2]float64 /*deg red, blue*/; Score, RmsPx, Found float64; Agree float64 /*in at CELL between the two finders*/ }
type RobotState struct { T float64 /*hub s*/; X,Y,Heading float64; TurretX,TurretY,TurretDeg,AimErr float64; Distance float64; Target, Wheel float64; Count1,Count2 int64; CountT float64; Volts float64; Step int; Faults uint32; PoseAge float64 }
type Ball struct { Burst, Index int; LaunchT float64 /*hub s*/; WheelAt, WheelSd float64 /*ticks/s, from raw counts*/; Speed, ElevDeg float64
  U, H float64; Cov [2][2]float64 /*in, on the opening plane; h=0 bottom lip*/; HImage, HImageSd float64 /*in, straight from the picture*/
  Dist, DistSd float64 /*in, camera's own*/; PThrough float64; Outcome string /*through|stayed|bounced_out|rim|short|long|wide|unknown*/; Grade byte /*A B X*/; Why []string }
type Check struct { Name string; State int /*0 green 1 amber 2 red 3 not run*/; Value, Limit float64; Say, Cure string; T float64 }
type Table struct { D, V []float64; PIn, PInLow []float64; Hash string }
```
`T` everywhere names its clock. Conversions happen in one place (`link/clock.go`).

Eyes -> supervisor: length-prefixed binary on stdout: DET, FRAME (header), HEALTH 5/s, ERROR. Supervisor -> eyes on stdin: ROI, DEVICE, EXPOSURE, SAVE from..to, QUIT. Pixels go through one shared file mapping: a ring of the last 20 s
of the camera's own MJPEG frames (~120 MB [G, 200 kB a frame]) and one decoded NV12 frame. Raw MJPEG is what gets saved: replay sees exactly what live saw.

Robot protocol: `SHOTCAM/1` as in robot_link.md section 5 (HELLO, STATE, EVENT, ACK, PONG / PING, ALIVE, TAKE, GOTO, SPEED, BURST, BURST_DONE, STOP, RESULT, TABLE, SAY, EVENTS_FROM), with these changes:
- ALIVE carries `u32 trust_bits` + `u16 frame_age_ms`; the brain sends it only from fresh eyes HEALTH, never from a timer alone.
- TABLE carries the interpolation kind (`pchip`) and an FNV-64 hash of the values. The robot answers with ITS OWN interpolated speeds at 79 distances (33..72, 0.5 apart). The laptop compares: any > 0.1 % off = refused.
- A gap in event ids marks the burst "unknown".

## 3. Two witnesses for everything
| Quantity | First | Second (different physics or data) | They disagree when | Then |
|---|---|---|---|---|
| Frame time | device stamp | arrival time and the straight line over frame number | residual > 3 ms rms, or gap/copy inside a flight | jittery: fitted 1/30 s line, sd widened; else burst X |
| Lens (f, k1), row time | "swing" calibration (4.3) | lamp bands; tile seams and tape as straight lines | f > 2 %, row time > 2 ms | keep both, widen, amber |
| Laptop pose | RimNet corners -> PnP -> rim refine | rim template search -> refine | > 1.0 in at the CELL point, or different tip state | red: ask to move / click 4 corners |
| Pose, again | the fit | A-frame legs, feet, floor tape: not used in the fit | > 8 px median | red |
| Pose, again | software | the person: "Does the green drawing sit on the HIVE?" once per placement | No | click 4 corners |
| HIVE shape | official CAD | bottom of the up CELL opening by tape measure (53.5 +-0.5), asked once per HIVE; peak height optional | > 0.5 in | use the tape's, say so |
| Ball seen | StreakNet | classic 3-frame detector along the same arc | ratio in section 7 | light or clutter alarm |
| It's a shot, not a spill | starts at the robot, rises >= 6 ball widths | falls at 0.6-1.4 g with the ball's width as ruler (together: kept 20 of 20 shots, 2 of 61 other tracks, one labelled set [M]) | either fails | not a ball |
| Height at the opening | 3D flight fit | the ball's picture path against the lip and roof corners in the SAME picture | > 1.0 in or > 3 sd | grade B; > 2.5 in: X |
| Scale + time base | HIVE size | gravity: session fit with g free | outside 386 +-6 %, or Cd outside 0.30-0.62, abs(Cl) > 0.40 | red: "my ruler is off" |
| Robot distance | camera's launch point (0.3-0.6 in a stop [Sim]) | Pinpoint | > 3 in | "relocalize"; learn with the camera's distance |
| Ball count | camera tracks | 4 loaded, blocker open time | not 4 | missing balls are "unknown", never "miss" |
| IN count | per-ball judgement | the HIVE tips on the 8th POLLEN (adjustment target 7 hold / 8 tip [S]) | first tip teaches this HIVE's number; later off by > 2 | red: "my IN count is wrong", recheck the last 8 balls |
| Wheel speed | both encoders | launch speed seen by the camera (the encoders sit on the motors: a slipping belt is invisible to them) | ball > 4 % under the gain line | belt alarm (8.6) |
| Table on the robot | what was sent | the robot's own 79 answers; after the build, `ShooterConstants` parsed again | > 0.1 % | not used |

**Not a witness, on purpose:** the fit's residual. A 4 % speed error from an ignored row time left rms at 0.93 px against 0.85 [Sim]; with 20 ms jitter it even fell. We watch instead: residual slope along rows, along columns, along time, and
the share of points thrown out (> 25 % = X). And wheel dips are not launches: 4 balls gave 4-9 contacts [M].

## 4. Eyes
### 4.1 Camera
- Media Foundation source reader, native MJPEG 1920x1080@30 (the only 1080p30 this model offers: its descriptors list uncompressed 1080p at 5 fps [S]), decoded by our own MJPEG transform instance, so the raw bytes are kept. If the native type is refused:
  NV12 from the reader, frames re-encoded for the log, amber.
- Controls through `IAMCameraControl` / `IAMVideoProcAmp` on the same source: exposure manual -7 (1/128 s), low-light priority 0, white balance fixed, gain set once on the HIVE, power line 60 Hz, backlight 0. Studio Effects (framing, blur, eye contact) off.
  Every value is read back AND proven from pixels: one exposure step must change linear brightness by 1.6-2.5x; a still patch may drift < 2 % in 10 s; the still HIVE rims may not move or scale.
  This camera shows no focus control (fixed focus): a missing control is noted, not an error.
- Auto framing can't be confirmed off -> red, no tuning (it would silently rescale every height). Exposure refused -> work at what it gives if streak <= 2 ball widths, else ask for light.
- `stamps.go`: copies dropped by comparing 64 patches of the decoded picture; stamp line fitted in 10 s pieces; a dropped frame keeps its real gap. Log says device or arrival stamps.
- Gone camera / taken by another app / sleep: reopen 0.5, 1, 2 s; after reopening everything in 4.1 is proven again and the pose is re-checked before the next burst.

### 4.2 StreakNet
Own network, from scratch: Y, Cb, Cr of frames t-1, t, t+1 at native size; space-to-depth 4; residual U-Net 32/48/64/96 at strides 4/8/16/32; 0.85 M parameters, 19 GMAC at 1080p. Input is levelled inside the graph (ROI mean and spread of Y from frame t, chroma
relative to the ROI's median), so gain and lamp colour change little. Outputs at stride 4: heat of FLYING balls, heat of RESTING balls, offset, streak length x (cos 2a, sin 2a), log radius, visible share, log sigma.
- 3 frames are a must (recall 0.853 against 0.438 for one, 966 real balls [M]). Middle of the streak, never the front (1.8 against 9.5 px [M]). Streak length is not used for speed or exposure (reads 12-21 px short [M]).
- Sigma x 4 until re-fitted on real balls (real error is 3.6-4.7x the raw one [M]). Expect 1.5 px centre noise with heavy tails.
- Region: from the pose and the robot's spot, the corridor robot -> CELL +-15 in, floor to 95 in up, everything a long or short ball can reach. Three fixed sizes (640x640, 960x896, 1280x1088) and full frame, each its own ready session. Outside a burst: full frame at 5/s for health.
- Devices: start on CPU int8, build DirectML (each GPU) in the background, time 60 frames, take the fastest with p95 < 25 ms. A failed call, or p95 > 100 ms over 30 frames, or eyes silent 500 ms: next device, same burst continues from the frame ring. The answer may lag; it is never skipped.
- CPU only: classic proposals at half size (5-7 ms) + up to 4 crops of 320 int8 (about 5 ms each [M]) on the predicted path.

### 4.3 "Swing" calibration: lens and row time without hardware [G, must pass test L3 before use]
Once per camera mode, saved with the device id: "Hold the laptop and turn it slowly left and right for 10 seconds, HIVE in the picture." At 50 deg/s the picture moves ~1100 px/s; the HIVE is ~350 rows tall at 140 in, so a 20 ms readout skews it by ~7 px, on ~150
frames. Fit a smooth 6-number camera path + shared f, k1, row time to the known rims (each edge sample at its own row time). The HIVE sweeping across the whole picture also fixes f and k1, which one still view can't.
Second witness: lamp bands (short exposure divided by a 1/60 s exposure of the same still scene; bands have the 120 Hz period), where the room has flickering lamps. Never flash the screen for this: seizure risk.
Two swings must agree: f 1 %, row time 1.5 ms. If not: prior f 1274 +-8 %, row time 20 +-6 ms, k1 0 +-0.03, amber, and the belt alarm by launch speed is switched off and says so (10 ms wrong = 2.2 % speed, 0.25 in height [Sim]). Flights are never used to find the row time (rms error 2.5-6.5 ms [Sim]).

## 5. Where am I (hive/)
Geometry: `hive.json` from FIRST's CAD. Used in the fit: the 8 red/blue ribs, tight; A-frame legs loose (without them the common tilt is ambiguous). Never: AprilTags, walls (the team's are wood), tape, FLOWERs.
1. **White balance first** (floor or white panel), glare masked: warm light broke 4 of 9 starts and once gave a collapsed pose with a score above the right one [M].
2. **Two finders:** RimNet (960x544, one frame, 40 rim corners + tip state, trained on renders with hive.json) -> RANSAC PnP; and the template search (port of `autoinit.py`, coarse to fine, 4 threads, target < 10 s on CPU).
   Search bounds are hard: camera 60-300 in away, 10-95 in up, roll < 6 deg, f within 0.55-0.95 x width, every rim's size in the picture consistent. That removes the collapsed solutions.
3. **Refine:** Go port of `rf.c` (560 samples, analytic derivatives; C: 4-10 ms a frame [M]), pooled over 30 frames.
4. **Accept only if all hold:** score >= 0.35 and 0.10 above any other pose or tip state; rms <= 1 px on >= 40 % of samples and >= 5 different ribs; the two finders within 1.0 in at the CELL; A-frame check (bar edges as a PAIR at the bar's known width, so clutter
   doesn't lock it) median <= 8 px on >= 3 bars; f within 5 % of the saved one; three separate thirds of the frames within 0.3 in at the CELL (not at the laptop's own position: that one repeats badly for no harm [Sim]); then the person's Yes.
   One finder missing: allowed only with the A-frame check green and the person's Yes. No: 4 clicks, same refine, same checks.
5. **Watch, 5 times a second:** all rims shifting together > 0.5 px for 1 s = bump. One HIVE changing = tip or somebody moved it. Rims missing, the rest still = somebody in front (pose kept). Rims + legs + floor corners together are used, so a moved HIVE isn't taken for a moved laptop:
   if ribs move but legs don't = that HIVE; if all move = the laptop.
   Bump: shooting stops, the running burst is X, balls after the last good check (<= 1 s) are dropped, relocalize alone, no question asked if both finders + A-frame agree and the lens matches; earlier balls keep their old pose.
6. **Tip state:** four states compared with the pose fixed, vote over 10 frames, margin < 0.1 = "don't know". (328 of 328 on renders [Sim].) No scoring from the first movement until still 1.5 s. Rest tilt changing by > 0.7 deg while loaded = re-refine that HIVE's tilt before judging.
7. **Error carried on:** CELL point sd 0.25 in (shape known) or 0.5 in (not taped). Plan for 0.5.

**Where to put it:** beside the field on your alliance's side, about one tile from the middle line toward your half, on a table (lens >= 30 in up), 100-180 in from your HIVE, both HIVEs whole in the picture. That is ~75 deg to shots from your half and ~105 deg from
the other half, both in the good 60-110 deg band, so a tipped HIVE doesn't mean moving the laptop. Side views worked on 7 of 8 real clips, exactly side-on renders failed: hence the one tile. The planner knows the laptop's place and picks, for far spots that must be
off-centre, the side of the CELL that keeps the angle within 50-140 deg and the path unhidden. It shows the expected height error for every station before the first ball; worst > 1.5 in (90 %) = "move the laptop ... for better far shots".

## 6. Ball -> flight -> crossing (track/, flight/)
- a = -g z - kd |v| v + kl |v| (axis x v), RK4 25 ms, mass 24.9 g, Cd 0.45 +-0.12, Cl +0.17 +-0.15 (signed; the CAD says the ball goes over the wheel = backspin [inferred]), exit 11.6 +-0.4 in up.
- Per ball 9 numbers with priors (speed 8 %, elevation 3 deg, azimuth 2 deg, t0 free within the blocker's open time, drag, lift, exit x/y/z 0.75/0.75/0.4 in); Gauss-Newton, Cauchy weights, step limit 3 sd, 12 rounds, position noise 1.5 px or the calibrated sigma, plus stamp jitter x pixel speed.
  Each point at stamp + row x readout. Pass (u, h) with covariance.
- Finding balls: the CAMERA finds launches. Seeds = score >= 0.5 near the muzzle or any 3 points on a rising arc; then score >= 0.2-0.3 inside the predicted 3 sd gate (6+ points on 99 % of real flights at 0.3, 92 % at 0.5 [M]). Soft assignment of points to up to 6 balls, 16 rounds,
  shrinking gates. Two balls whose points could be swapped at similar cost: both grade B, flagged "touching".
- Needs: >= 6 points, >= 4 before the opening, last one within 0.15 s of the crossing, < 25 % thrown out. Else X ("not seen well enough: person in front / too dark / left the picture").
- **Picture height (second witness):** project lip, sides and roof of the fitted opening; the ball's smoothed picture path crosses the opening's lip-roof line; height read as a fraction of that line, corrected with u. Needs neither the robot's pose nor the air model.
- After each stop: session refit (shared drag, lift, exit height; robot place per stop; 4 numbers per ball). The pose is held: balls never move the camera; they only raise the alarm of section 3.

## 7. Trust, rehearsal, doctor (trust/)
**Grades.** A: everything green. B: used with sd x 2 (one amber: arrival stamps, picture height 1.0-2.5 in off, partly hidden, off-centre view). X: never used, always counted and shown. In/out goes in as a probability (`PThrough`, ball radius included); within 1 in of an edge it's "unsure".
`stayed` is judged apart: resting-heat count in the CELL went up, or no new free flight leaves the opening within 0.6 s. Both missing = unknown.

**Rehearsal (before the first burst, after every move, light change or new station; about 5 s on the GPU, 20 s on the CPU [G]).** 40 virtual balls are painted into the real live pictures along the coming arcs (right light level and colour from the HIVE's white panel or from
earlier real balls, right streak, noise, JPEG) and go through the whole chain: net, tracker, fit. Pass: >= 38 of 40 found, 90 % height error <= 1.0 in, no more than 1 false flight in 10 s of the empty scene. Fail = the reason by region: "too dark by the CELL", "yellow thing moving behind", "glare".
This is what replaces the promise "works in any light": it finds out in THIS light, HERE. (Today's net: sodium light 0.07 recall, near dark 0.53 [Sim].) It can't prove the painted balls look real; the first burst does: it is a proof burst, held back until net and classic agree on >= 90 % of its points.

**Live alarms.** Net/classic: the classic detector sees > 25 % more points on accepted arcs = net going blind; seen balls < 7 of 8 over the last 8 = stop. Missing balls are never treated as random: if they come from one side (all high, all late), the stop gives no table points until seen.
Same wrong thing again: false flights starting from one picture spot 3 times = that spot is masked and shown.

**Doctor.** Symptom -> causes ranked -> one cheap experiment that tells them apart -> cure -> the check that must turn green. Rules in code, each with a test:
| Seen | Likely cause | Experiment | Says |
|---|---|---|---|
| all heights shifted the same, picture height agrees | wheel, hood or belts changed | repeat the 45 in anchor | "The shooter changed: every ball is 2 in low. Look at the belts." |
| 3D height and picture height differ the same way everywhere | pose, lens or HIVE shape | relocalize; else ask the tape height | "My picture of the HIVE is 1 in off." |
| difference grows with distance or row | row time or lens | swing again | "Turn the laptop left and right for me." |
| g or Cd out of band | scale, frame rate, focal | check frame gaps, then swing | "My ruler is off." |
| one ball low, encoders fine, launch slow | belt slip or two balls together | next 4 balls | "Ball 3 left 6 % slow: slipping?" |
| all balls to one side | turret or robot pose | compare with odometry | "Relocalize: I see you 4 in further left." |
| heights drift with time | belts warm, battery | anchor | "Dropping 0.3 in a ball." |
| IN count and tip disagree | judging | replay last 8 balls | "I'm counting wrong. Last 8 balls removed." |
Optional, by click only: `claude -p` explains a FAILED session from **numbers only, no pictures** (students may be in them; pictures stay on this PC). Child gets no ANTHROPIC_API_KEY, no `--bare`, 60 s limit, result shown as an opinion. It can't change a ball, a check or the table.

## 8. Tuning (tune/)
### 8.1 Model
Port of the prototype: hood 59.5 +-3 deg, ln gain ln 0.5 +-0.08, gain slope 0 +-0.2, ln Cd +-0.3, lift +0.17 +-0.2 (0 for the T1 parity test), camera height bias (sd = the pose's own, min 0.5 in), distance bias 0 +-1 in, per-stop jitter 0.5 in, Gaussian-process rest over distance (1.5 %, 10 in). Height likelihood 95 % / 5 % garbage; in/out
of the same ball added. Gauss-Newton, Fisher weights, Laplace covariance, scatter estimated, always refitted from the raw log. Heights AND in/out: with a 2 in camera bias 0.938 against 0.852 for heights alone [Sim].
Distance = the camera's (true robot-HIVE distance); odometry minus camera is logged per stop. Over 1 in the same way after 3 relocalizations: reported as "your GARDEN corner or HIVE is 1.4 in off", never corrected silently, because at an event the field is another one.
### 8.2 Wheel speed of a ball
Raw counts of both encoders on the hub clock, straight-line fit over 10-80 ms before the camera's launch time. Encoders apart > 1.5 %, or wheel moving > 40 ticks/s in that window: sd widened. Contact events only as a hint.
### 8.3 Stops
Start 45 in. Then the picker (distance x -3.5 / 0 / +3.5 % speed that most lowers the worst expected loss), max 3 stops in a row at a spot, P(in) > 0.35. Fixed order if the picker fails: 45, 66, 36, 54, 33 (or nearest that can score), 72, 42, 60, 39, 48, 69. 11 stops of 4 to learn; early end from 24 balls
if the predicted worst loss < 5 %. Any spot within +-4 in counts at its real distance. After ~2 good stops the HIVE tips: the brain watches for it (never counts on 8) and says "go to the AUDIENCE half" or "tip it back", planning both halves from the start.
### 8.4 Table
27 knots, 33-72 in, 1.5 apart: the TARGET speed with the best mean P(in) over what is still unknown and the logged (contact - target) offsets by speed range. Cut where speed > min(2250, wheel top) or P(in) < 0.35; the page says "covers 37.5-72 in". PCHIP in `FlywheelVelocityModel` (within 0.18 % for 90 %
of shooters [Sim]); flat outside; no forced direction (U-shaped). The fitted curve is smooth; a second dip in the knots = bug = refused.
### 8.5 Checks before the word PASS (all)
1. Leave one stop out: refit without it, predict its mean height. Any |z| > 3.5 or total chi-square p < 0.01 = FAIL.
2. Anchor: the last learning stop repeats 45 in at the first stop's speed. Mean heights apart > max(1.5 in, 3 sd) = the shooter changed: say it, keep only balls after the change, go on learning.
3. 12 fresh balls, the exact table as interpolated BY THE ROBOT, at 40.5, 51, 61.5 in. Heights chi-square p < 0.02 or IN count binomial p < 0.02 = FAIL -> learn from them, 2 more stops, check again at 37.5, 48, 57. Second FAIL = old table stays, with the reason. No heights at a stop: that stop is shot again (never divide by zero).
4. >= 85 % of all balls graded A or B; no red check open; trust log complete.
5. Compared with the old table under the same fit: if the old one is within 1 % everywhere: "Your table was already right", nothing written.
Then: add the check balls, rebuild, resend, hash and 79-point echo again. A rebuilt table more than 1 % away from the checked one = check again.
### 8.6 Belts
Per ball gain = launch speed / wheel surface speed. >= 3 of the last 12 more than 4 % under the session line, or holding volts > 1.5 V over the wheel model, or encoders apart > 1.5 % at hold: "BELTS SLIPPING. Fix before tuning." No table. The normal ball spread (1-2.5 % [G]) is learned first.

## 9. Robot side
- CAMERA page in the Shot Tuner. State machine of robot_link.md: INIT, LOCATE, WAIT_LAPTOP, DRIVE, AIM, READY, SHOOT, SETTLE 1.5 s, JUDGE, CHECK, DONE, FAULT (always back to DRIVE).
- **The software aims, sets the speed, decides when and how many; the person holds gamepad 1 RIGHT TRIGGER as the "I'm watching, nobody is in front" switch,** a fresh press per burst. Letting go, any stick > 0.1, any other button, STOP: blocker shut and intake stopped in the same loop.
- `ShotPermit` (pure Java, tested in Sim) is the one place that says yes: page CAMERA, step READY/SHOOT, trigger seen RELEASED since the last page change, start, fault or burst, then pressed; pad packet age < 200 ms; laptop ALIVE < 400 ms with all trust bits; robot moved < 1 in / 2 deg; turret on target;
  wheel in band; battery >= 10.5 V at burst start, 9.5 V during; burst < 8 s. Trigger value AND time are taken from the real gamepad packet; synthetic at-rest packets and dashboard writes are ignored (they passed the old idea for ~1.25 s [read in source]).
  `Blocker.update`: `shoot = pressed && permit.ok()`, and the Intake's feed uses the same. Default permit = true elsewhere, so other OpModes don't change.
  Stop time to the command: trigger let go ~0.09 s, pad lost ~0.3 s, laptop lost ~0.5 s, plus servo travel. One ball already past the blocker can still fly; the page says so.
- Speed limits: 1200..min(2250, wheel top), +-12 % of the fit at that distance. No drivetrain command exists. Refuses without a valid wheel result, as today.
- `ShotLink`: one MIN_PRIORITY daemon, NIO selector, opens in init, closes in stop (join <= 200 ms). Loop copies ~45 cached numbers into a preallocated ring; no hardware call, no allocation. `GET /` read-only page at 192.168.43.1:31666. If `wakeup()` costs > 0.3 ms on the hub, the thread polls every 5 ms instead.
- PASS: `FlywheelSession.save` writes `result.properties` (kind=shots, valid, 27 distances/velocities, interp=pchip, table hash, checks, laptop session). The existing build pull writes `ShooterConstants` + `FLYWHEEL_PCHIP = true`; `bb shotcam verify` parses the source again, compares 79 points and the hash. The person deploys as always.
- Everything also goes to the RobotLog (`link.*`, events), so a session can be judged without the laptop's files.

**Link:** straight to the adb server (127.0.0.1:5037, `host:transport:<serial>`, `tcp:31666`), `host:track-devices` for plugging; device = `persist.ftcandroid.serialasusb` equals "true", empty = no; fallback Wi-Fi 192.168.43.1:31666. Never kill the adb server.
**Clock:** 10 pings/s, lowest round trip per 2 s, line over 60 s, slope +-200 ppm; bound = best round trip / 2. > 2 ms amber, > 10 ms red. The camera's fixed delay is one number per session from launches against blocker-open times; it only has to be good to ~20 ms.

## 10. The person's side
Laptop page, readable from 5 m: one sentence, three lamps, one picture.
- Sentence, same as on the Driver Hub: "DRIVE TO 66 in, right of the HIVE: now 58, 8 farther. LOAD 4" / "HOLD RIGHT TRIGGER" / "3 IN, 1 SHORT" / "STOPPED: the laptop moved. Finding the HIVE again, 6 s".
- Lamps EYES, ROBOT, SHOOTER: green / yellow / red, each with its reason under it. Red always has a cure line.
- Live picture with the HIVE drawing, arcs of the last balls, people-in-the-way region; field map with robot, next spot, laptop; table curve with its uncertainty band; ball list (click = its frames, both heights, grade and why). STOP = space bar.
- Buttons: Start, The drawing fits / doesn't fit, Click corners, Ball was IN / OUT / not a ball (stored as the person's word; disagreeing with the software lowers trust, never overwrites silently), Undo stop, Explain.
- First-time list: laptop place, swing, tape height, weigh 10 POLLEN (optional), wheel tuner done. Setup is remembered per camera and per HIVE.
- Someone or something big moving inside the flight corridor: no permit, "Someone is in the path". Good for the data and for the person.
- Pictures stay in `vision/sessions`; the page shows the size and a Delete button.

Crash anywhere: log is append-only with a checksum per line, flushed per event. Restart = "Go on with today's session? 6 stops kept". Pose, lens mode and robot session are re-proven before the next ball.

## 11. Failure table
| What happens | How it's noticed | What it does | Says |
|---|---|---|---|
| laptop bumped | all rims + legs shift > 0.5 px, 1 s | stop, burst X, relocalize alone | The laptop moved. Finding the HIVE again |
| HIVE moved or shaken | ribs move, legs don't | wait still 1.5 s, refit its tilt | The HIVE is moving |
| person walks past | rims or path hidden | permit off; hidden balls X | Someone is in front. 2 balls don't count, reload |
| light switched / sun | patch brightness > 15 % | one exposure/gain reset, rehearsal | Light changed. Checking |
| too dark, sodium lamps | rehearsal fails | no shooting | Too dark by the CELL. Bring a lamp closer |
| auto exposure, framing came back | patch drift; rims scale without legs' parallax | set again, prove again, balls since X | Windows changed the camera |
| camera taken, asleep, unplugged | no frame 300 ms | permit off, reopen | The camera stopped |
| frames repeated or late | copies, stamp line | real gaps used; burst X if a flight is hit | - (yellow) |
| GPU fails or crawls | call error, p95 > 100 ms | next device from the ring | Slower, still fine |
| eyes crash | pipe closed, silent 500 ms | restart child, re-prove | Restarting the eyes |
| wrong pose looks good | two finders, A-frame, person's Yes | refused | Turn the laptop so both HIVEs are whole in the picture |
| balls spilled, tipped CELL | no rise from the robot; tip state | not balls; scoring paused | - |
| 3 of 4 balls seen | count | missing = unknown; 2 of 8 = stop | 1 ball not seen |
| two balls touch | swap cost | both B | - |
| wheel feels false contacts | camera counts | ignored | - |
| belts slip | 8.6 | no table | Belts slipping |
| battery low | < 11.5 warn, < 10.5 at start | no burst | Charge the battery |
| robot not where it thinks | camera vs Pinpoint > 3 in | camera distance used; relocalize asked | Relocalize |
| cable out in a burst | stream closed / 400 ms | shut; events replayed by id; burst X unless all 4 seen | Plug in at the spot |
| OpMode stopped, wrong one, hub reboot | port closed; new session id | stops kept, clock dropped, 10 s resync | Start Flywheel Shot Tuner |
| laptop slept | QPC jump > 1 s | buffers dropped, all re-proven | I was asleep. Checking |
| two laptops | second TAKE refused | view only | <name> is in control |
| HIVE tips early/late | tip against count | teach once, alarm later | My count was wrong |
| table damaged on the way | hash, 79 points | refused, old stays | Table didn't arrive whole |
| disk < 3 GB | checked at start and per stop | video off for A balls | Disk nearly full |
| unknown exception | recover() at every goroutine top | permit off first, then log | Something broke: <text>. Your data is safe |
Rule: every handler turns the permit off BEFORE it does anything else.

## 12. Training
**Data.** Rendered triples (t-1, t, t+1) from `render_proto`, 320 px crops of 1080p, 4-6 crops a scene, ~1000 triples a minute on the free GPU [G]; hive.json geometry; 0-6 balls incl. 3-5 at once and touching; bounces, heaps, balls behind glossy plastic; hole pattern, spin during exposure; streaks to 150 px; hue 15-40.
Webcam model always on (worth about 0.3 recall [M]): MJPEG 4:2:0, blur, noise reduction, sharpening, tone, ghosting, copies, uneven gaps, exposure 1/64-1/512 with 15 % at 1/30, readout 8-32 ms. A third of the scenes in the lights that fail now: near dark, sodium, washed out, mixed lamps, window glare.
Backgrounds: panoramas and HDRs by room, half of them real frame triples of non-hold clips. Hard negatives: NECTAR, yellow/red shirts, wheels, score graphics, FLOWER rings.
Batch of 64 crops of 256: 50 % rendered, 25 % 2D compositor, 15 % real POLLEN (train videos; loss only within 40 px of a checked ball, rest ignored), 10 % negatives. Non-POLLEN sets are left out: no gain on held-out footage [M] and awkward licences.
**Split by video:** hold 14 (touched once per release candidate, count logged), 8 for choosing thresholds, the rest for training. First job: label EVERY ball in 200 whole frames (100 val, 100 hold), else false alarms can't be measured.
**Run.** AdamW 2e-3 cosine, EMA, bf16, 40-60k steps [G]; loss quality-focal heat, L1 + Laplace centre, streak 1x, radius, visibility; fast streaks (> 2 ball widths a frame) weight 3 (recall there is 0.62 now [M]). Then 4k steps with real crops at 30 %. One round of self-labels: only points on 1 g arcs of 6+ frames, train videos only.
2 seeds; a change counts only if both agree. Export fp16 and int8 QDQ (last layer float: F1 equal, centre 0.06 px [M]).
**RimNet:** same body, one 960x544 frame, 40 corner heats + 4-state tip, 15k renders over all cameras in section 5, people in front, glare, warm light, garage clutter.
**GPU:** < 6 GB, below normal priority, checkpoints every 500 steps, waits when nvidia-smi shows others over 2 GB.
Weights that saw YouTube frames: private use; pushing them anywhere is the user's decision. A render-only model is exported too.

## 13. The twin (simulator) and the tests
Two levels, same brain code: **fast twin** (true flights, belts, turret, odometry, camera noise -> detections; thousands of sessions) and **full twin** (rendered frames -> eyes -> all; tens of sessions, ~1500 frames each). Truth robots are the prototype's (different physics from the fitter). Fake robot = `ShotLinkCore` in the JVM
or a Go fake playing RobotLog loop times. Real clips play through `camera/file.go`.
**Fault list, each injected at random times and sizes:** bump 0.1-3 deg; HIVE shape 0.1-0.5 in; HIVE misplaced 2 in; person in front (10-60 %); lamp off; exposure drift; auto framing zoom 3 %; focal 5 %; row time ignored / +10 ms; stamps jitter 2-20 ms; copies; 20 % frame loss; GPU death; eyes crash; clock step 100 ms; cable cut; event gap;
odometry 1-5 in; turret 3 deg; belt slip per ball 5-15 %; gain drift 4 % over the session; hood moved 2 deg mid-session; battery sag; 3 balls loaded; two balls touching; bounce-outs 30 %; yellow decoys; wrong tip number; table byte flip.
**Silent wrong** = says PASS while some covered distance in 42-72 in makes < 80 % of the best possible.

| Test | Pass limit |
|---|---|
| D1 real balls, val then hold videos, 4 px | recall >= 0.90 at score 0.3 (0.86 now); median centre <= 1.3 px |
| D2 fully labelled whole frames | <= 0.5 false marks a frame at 0.3 in the corridor |
| D3 look-alikes (287, minus those trained on) | fires on <= 15 % at 0.3 (30 % now) |
| D4 real rise-and-fall flights | >= 98 % get 6+ points; false flights after the arc tests <= 1 a minute |
| D5 rendered lights (garage, gym, warm, sodium, near dark, washed out, plastic glare) | recall >= 0.90 each, or the rehearsal refuses that scene in >= 95 % |
| D6 Go against Python on 200 frames | same peaks within 0.1 px; int8 within 0.4 px (99 %) |
| L1 start, 200 renders + 40 real views incl. 40 without a HIVE | **0 wrong accepted**; >= 85 % solved, rest asks for help |
| L2 CELL point, pooled, 100-180 in | 90 % <= 0.35 in exact shape, <= 0.6 in with 0.1 in shape error |
| L3 swing on rendered rolling-shutter video, 30 cameras | 95 %: row time 1.5 ms, f 1.5 %. Fails -> feature off, amber path stays |
| L4 bump 0.25 deg; person hiding 50 % | seen in 1.2 s, 56 of 56; no false bump in 30 min of clips |
| F1 flight fit, detections at 1.5 px, 70-110 deg / 135 deg | height 90 % <= 0.6 / 1.1 in; claimed sd within 0.7-1.4 of real |
| F2 4 balls 0.10-0.5 s apart, clustered false marks | >= 97 % right; swapped balls never graded A |
| T1 tuner port against sim.py on 50 identical ball logs | table within 0.2 % everywhere |
| T2 120 fresh robots, no faults | worst distance median >= 0.93, worst tenth >= 0.83 |
| T3 PCHIP Java = Go = SciPy; `distanceFor` round trip; mutated knots | 0.01 %; 0.5 in away from the dip; refused |
| **S1 fast twin, each fault x 300 sessions** | silent wrong <= 2 % per fault, <= 1 % over all; "PASS withheld with no fault" <= 15 % |
| **S2 full twin, 40 sessions, 12 faults** | 0 silent wrong; the doctor names the right cause in >= 80 % |
| S3 kill -> resume at 50 random moments | same table as uninterrupted, no ball counted twice |
| R1 `ShotPermit`: every stop cause x every step, trigger held through page changes, 10^5 random frames, synthetic pads | the blocker never opens without a fresh real press |
| R2 link through a delaying, cutting proxy | clock within its stated bound; missed events by id or burst "unknown" |
| R3 all existing Sim tests, `bb check`, no test weakened | pass |
| P1 page at 1280x720 from 5 m, every state | screenshot read by a fresh reviewer: what's wrong and what to do, in one look |
A limit that isn't met is reported as not met, with the cause. Limits aren't moved to fit.

**First day with the camera (no robot):** exposure steps, 60 s of stamps and copies in the dimmest light, effects off and read back, swing twice, 10 min still picture without a false bump.
**First day on the robot, wheel off:** round trip, publish cost, loop time, cable pull, lid shut, Driver Hub Wi-Fi off; time to blocker shut. **Then 20 balls at 45 in** with a phone at 120+ fps as witness: count, in/out, height within 1.5 in; only then the full tuning. Until that passes the page carries "NOT YET CHECKED ON REAL BALLS".

## 14. Order of work
1. `types`, session log, `twin` fast level with faults, brain skeleton. The failure machinery exists before the clever parts.
2. In parallel: (a) flight + track + judge; (b) tune port + T1; (c) ShotPermit, ShotLinkCore, PCHIP, build pull; (d) renderer triples + label 200 whole frames; (e) camera/file source, ORT, device ladder.
3. Hive: refine port, finders, checks, tip, bump. RimNet training. Swing test L3 in the renderer: decide keep or drop.
4. StreakNet training to D1-D5, thresholds, int8.
5. Rehearsal, doctor, page. S1 until it holds: each silent wrong is opened by hand, its cause gets a check and a test.
6. Full twin S2, real clips end to end, crash and resume.
7. OpMode page, docs (`Tuners/FlywheelAgent/SHOTCAM.md`, AGENTS, ARCHITECTURE thread note, DEV_NOTES SDK hook, LOGS, EVOLUTION), git add.
8. Camera day, robot day, 20 balls, first real table.
If something has to be cut: Claude's explanation, resting-ball count, Radeon tuning, lamp bands, in that order. Never the second witnesses, the log or the fault tests.
