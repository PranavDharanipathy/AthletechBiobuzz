# localize: where is the laptop, from the HIVE alone (2026-12-29)

Marks: [M] measured here, [S] claimed by a source, [G] guess. Inches, field frame of docs/FIELD.md.
Code + overlays (git-ignored): `vision/data/localize/prototype/`, `vision/data/localize/overlays/`. Working copies in `shotcam/localize/`.

## Answer
The laptop finds itself from the painted CELL rims, no tags. The pose is not the weak link: the CELL is both the ruler and the
target, so focal/distance mistakes mostly cancel at the opening. The weak link is the ball's position ALONG the camera's line of sight.

Pipeline
1. **Start (once, or after a bump):** red/blue line maps split by direction x rim templates (viewpoint x scale x 4 tip states) -> best
   ~15 poses -> refine each -> keep the best explained. Works today with no training. A small keypoint net trained on renders
   is a second, independent proposer, not a must.
2. **Refine:** project the rim boxes, look along each edge's normal for the painted band, robust least squares (RAPID family) on
   pose + focal + a small k1. Principal point = image center (native, uncropped webcam frames only).
3. **Pool:** many frames, both tip states, plus field lines, A-frame feet and the balls' arcs in one adjustment. Lock focal + k1
   per webcam mode and save them; next time focal starts known.
4. **Every frame:** pose fixed; read the tip state (4 choices), check nothing moved.
5. **Ball:** fit the arc in 3D with pose + turret position + turret heading as priors, cross it with the opening plane.

## HIVE model against real photos [M]
Joint fit of 3 images (garage 69.31 s + 196.825 s sharing one camera, match video 20 s), rim width 20 in fixes the scale, soft priors
around FIELD.md, median residual 0.44 px over ~895 residuals:

| | FIELD.md | fitted | +- (formal) |
|---|---|---|---|
| tilt | 30 deg | 30.04 | 0.09 |
| inner rim from pivot | 9.42 | 9.43 | 0.10 |
| opening from pivot | 21.455 | 21.45 | 0.14 |
| CELL floor below pivot line | -1.367 (derived) | -1.46 | 0.08 |
| side height | 7.61 | 7.41 | 0.12 |
| roof peak | 14.0 | 13.53 | 0.15 |
| rim: half in-plane / half axial | - | 0.46 / 0.50 | 0.06 |
| red-blue spacing | 25.5 | 25.0 | 0.17 |

- So the manual's shape is right; the roof reads 0.2-0.5 in low (roundings, band bias, or real). Check with a tape measure: peak height.
- Each CELL has a painted rim at BOTH ends: 4 rims x 5 corners = 20 per HIVE, 40 in all.
- The bottom rims carry a bracket that hangs down in the middle: ignore the middle of bottom edges, or the fit gets pulled.
- Rims seen through the clear plastic fade but keep their hue. Normalized chroma ((B - max(R,G)) / max) finds them.

## Real images [M]
- Hand-picked corners (1-3 px), focal unknown: converges with no guess (focal sweep + SQPnP, then LM). rms 2.0-2.9 px.
- After band snapping: rms 0.7-0.9 px. Garage camera at (204-208, 17-18, 68-69), f 865-899 px (phone ultra-wide).
- Never used in the fit, still lands right: A-frame feet predicted (1166,913) (1380,911), seen (1169,914) (1376,914).
- Garage, same camera, blue HIVE in both states, fitted apart: CELL point agrees to 0.13-0.19 in.
- Match video, 12 frames over 198 s, each fitted alone: CELL point sd 0.42 in, worst 1.0 (HIVE only ~155 px per CELL, stabilized and
  cropped phone video, some real shake included). One frame is not enough at that size; pool.
- **Match video is cropped off-center:** with the center fixed the near wall misses by up to 48 px; freeing it (+176 px down) gives 3-5 px.
  Never crop or stabilize before localizing. The webcam gives native frames, so the center can stay fixed.
- Tip state with the pose fixed: 12 match frames + 2 garage frames; 6 match frames and both garage frames checked by eye, all right.

### Fully automatic start, ONE frame, no hand input
| set | right place | notes |
|---|---|---|
| our 5 images | 4 | garage 196 failed at score 0.29 with a rival close behind |
| 15 YouTube frames, 15 other cameras/rooms | 12 clean, 1 rough | failed: f16 (0.16), f28 (0.21, HIVE cut by the frame) |
| HIVE painted out | - | best score 0.15 |

- A 16th YouTube frame (f6) hadn't finished; not counted.
- Judged by eye from the overlay, with walls + A-frame as the independent check. No ground truth for those cameras.
- Right ones scored 0.32-0.74. **f56 scored 0.45 and is visibly off** (~25 px at the A-frame feet; maybe a home-made HIVE).
  So the score alone may not accept a pose: the A-frame/field check must pass too.
- Speed is prototype speed: search 2-40 s (shared GPU), refine ~1-2 s per candidate, Python numeric derivatives. [G] C++/Rust
  with analytic derivatives: ms per refine (SRT3D 1.1 ms, ICG 1.3 ms a frame are the family's numbers [S]).
- CUDA was "busy or unavailable" once while other jobs ran: the start needs a CPU path.

### Failures hit, and why
| what | why | fix |
|---|---|---|
| search picked tiny HIVEs anywhere | mean score: a small template fits any red/blue blob | split lines by direction, score total evidence -> right template first in 4 of 5 (was 2 of 4 solved) |
| accepted focal 79 px | the robust loss also softened the common-sense priors | robust on the picture only |
| known focal looked worse than unknown | started from a pose solved at another focal | solve the start at the known focal |
| match k1 = 0.25-0.55 | HIVE covers a small area + cropped center | tight k1 prior (sd 0.03) or field lines |

## Error budget (Monte Carlo, 60 runs a row) [M, simulated]
70 deg webcam (f 1371 +-8%, k1 +-0.03), 60% of the 40 corners seen, ball at 50 in, 30 fps, 1 px ball noise, odometry +-1.5 in,
turret +-2 deg, drag +-30%. Median / 90%. No backspin lift in truth or fit.

Camera 75 deg off the shot line, focal unknown:
| distance | corner noise | focal % | camera in | CELL point in | crossing up-face in | sideways in | launch speed % |
|---|---|---|---|---|---|---|---|
| 80 | 0.5 | 0.2 / 0.6 | 0.2 / 0.5 | 0.02 / 0.03 | 0.25 / 0.58 | 0.60 / 1.45 | 0.5 / 2.0 |
| 80 | 3 | 0.9 / 2.7 | 0.9 / 2.4 | 0.08 / 0.20 | 0.31 / 0.64 | 0.87 / 1.59 | 0.7 / 1.8 |
| 120 | 1 | 0.7 / 1.8 | 1.2 / 2.4 | 0.04 / 0.09 | 0.23 / 0.68 | 0.93 / 2.79 | 0.7 / 1.5 |
| 180 | 1 | 0.9 / 3.6 | 1.9 / 6.6 | 0.06 / 0.12 | 0.24 / 0.51 | 1.61 / 3.14 | 0.6 / 1.5 |
| 250 | 0.5 | 1.2 / 3.7 | 3.4 / 9.7 | 0.04 / 0.08 | 0.16 / 0.38 | 1.75 / 3.55 | 0.7 / 1.3 |
| 250 | 3 | 9.4 / 21 | 26 / 52 | 0.27 / 0.49 | 0.23 / 0.63 | 1.02 / 3.30 | 0.7 / 1.4 |

Where the laptop stands (150 in, 1 px): angle between camera and shot line
| angle | up-face in | sideways in | speed % |
|---|---|---|---|
| 90 (pure side) | 0.31 / 0.81 | 1.07 / 3.26 | 0.6 / 1.6 |
| 60 | 0.12 / 0.40 | 1.21 / 3.01 | 0.8 / 1.7 |
| 45 | 0.12 / 0.29 | 0.97 / 2.76 | 0.7 / 2.1 |
| 15 | 0.19 / 0.47 | 0.56 / 1.34 | 1.3 / 2.9 |
| 0 (behind the robot) | 0.23 / 1.02 | 0.04 / 0.11 | 1.5 / 4.0 |

- **Ask for 45-60 deg off the shot line**, on the robot's side, 100-180 in away. The table tuning needs up-face (long/short); sideways is the turret's.
- Without the odometry priors at 90 deg: up-face 0.65 / 1.38, sideways 2.7 / 5.1. The robot's pose matters more than the laptop's.
- HIVE built wrong by 0.25 in per rim: CELL point 0.17 / 0.36 (120 in); 0.5 in: 0.45 / 0.75; 1 in: 0.87 / 1.74. **The HIVE's real shape
  beats pixel noise as an error source**, so refine shape once per HIVE (tilt, height), with priors.
- Ball noise 3 px instead of 1 (150 in): up-face 0.24 / 0.79, sideways 1.27 / 3.48. Only 30% of corners seen: 0.23 / 0.57. Neither matters much.

Joint adjustment, shape errors 0.25 in, 1 px, 60 deg (12-25 runs a row):
| | focal % 120 in | camera in | focal % 200 in | camera in |
|---|---|---|---|---|
| corners only | 2.8 / 6.9 | 3.6 / 9.5 | 2.8 / 8.2 | 6.9 / 17 |
| + 8 balls | 1.3 / 3.4 | 2.0 / 3.9 | 1.7 / 4.6 | 3.5 / 9.1 |
| + 24 balls | 0.7 / 2.8 | 1.2 / 2.9 | 1.8 / 3.1 | 3.8 / 6.6 |
| + field lines, no balls | 0.8 / 2.3 | 1.7 / 3.5 | 1.1 / 3.3 | 2.7 / 6.9 |

- Balls or field lines each cut the focal error by half or more; both together add little. Balls assume the drag model is right,
  so use field lines first and balls as a check on each other.
- **Bump:** lid tilting 0.25 deg moves the HIVE 6 px = 0.66 in; sliding 0.5 in moves it 2.2 px = 0.24 in. Easy to see at 0.5 px.

## Methods read
- RAPID (Harris & Stennett 1990) / Drummond & Cipolla 1999: edge search along normals, least squares; Drummond adds focal, aspect and
  center to the same solve: repeat noise 1e-4, across configurations ~1% [S]. That is what the prototype does with a color band.
- SRT3D: 94.2% RBOT, 1.1 ms [S]. ICG 94.4%, 1.3 ms [S]. Region trackers model an opaque silhouette's inside color; a CELL's inside
  is clear, so they'd need each painted rim as its own body [G]. M3T is C++ (Eigen, GLEW, GLFW, OpenCV), MIT, no pip package.
- DeepAC (ICCV 2023, MIT): old torch 1.8 / PyTorch3D stack; no gain over the above here [G].
- Unknown focal: p4pf 2.3 us, p5lp_radial 1 us in PoseLib (BSD-3) [S]. Nakano 2016: with high noise, solving distortion too makes
  focal worse than assuming none [S]; same seen here. Our sweep + SQPnP is enough because we have many points.
- PnLCalib (soccer fields): points + lines beats either alone, WC14 final score 77.6 -> 85.9; lines alone hurt (74.8) [S]. License unclear: ideas only.
- GeoCalib (Apache-2.0 code, CC-BY-4.0 weights): focal/gravity from one image, FoV error 3.0-4.9 deg median, ~100 ms [S]. Too coarse to
  measure, good to catch a wrong focal.
- TT3D (table tennis, 2025): pose + focal from 4 table corners by alternating PnP and a line search, no distortion [S].
- Differentiable rendering: skipped; the rims are lines, and the band fit already reaches 0.7-0.9 px.
- ViSP's model tracker: fits the job but is GPL-2.0 (GitHub license field); not tried.

## Accept a pose only if all hold (thresholds are starting guesses from ~20 images)
1. Score >= 0.35 and >= 0.10 above any different pose or tip state.
2. Band rms <= 1.0 px and >= 40% of rim samples found.
3. A-frame feet / field lines, not used in the fit, within 8 px where visible.
4. Focal within 5% of the saved one (first time: 0.55-0.95 x width [G]); height 10-95 in; roll < 6 deg.
5. Three fits on different frames agree within 0.3 in at the CELL.
Keep checking: rims move > 0.5 px for 1 s in the same direction everywhere = bump: pause, relocalize. Only one HIVE's rims change = tip.
Some rims vanish, the others stay = somebody walked by: ignore those rims. Under 25% of rims seen: hold judging, keep the pose.

## What the user sees when it isn't sure
- Live picture with the wireframe drawn on it, green / yellow / red, and one plain sentence:
  "I can't find the HIVE. Turn the laptop so both HIVEs are fully in the picture."
  "The laptop moved. Hold on, finding the HIVE again." / "Someone is in the way."
  "I found the HIVE but the field doesn't line up. Is the HIVE in its marked place?"
- Last resort: click 4 rim corners; the same solver takes it from there (proven with hand picks).
- While unsure it doesn't shoot and doesn't score balls: no guess goes into the table.

## Not proven
- The real webcam: its focal, distortion, exposure, rolling shutter. Video used here is phone video.
- Dim light, strong color casts, sun: the images were ordinary indoor light. Rolling-shutter skew on the static HIVE is zero.
- The garage field is home-made; HIVE vs field placement can differ from the CAD, so the robot's odometry frame needs its own
  alignment to the HIVE (from balls' launch points). Laptop to HIVE can be right while robot to HIVE isn't.
- Backspin lift isn't in the ball model here.

## Sources
- RAPID https://bmva-archive.org.uk/bmvc/1990/bmvc-90-015.pdf ; Drummond & Cipolla https://bmva-archive.org.uk/bmvc/1999/papers/57.pdf
- SRT3D https://arxiv.org/pdf/2110.12715 ; ICG https://arxiv.org/pdf/2203.05334 ; ICG+ https://arxiv.org/pdf/2302.11458
- M3T https://github.com/DLR-RM/3DObjectTracking (MIT, pushed 2025-08-25) ; DeepAC https://github.com/WangLongZJU/DeepAC (MIT)
- PoseLib https://github.com/PoseLib/PoseLib (BSD-3, 2.0.5, 2025-08-27) ; Nakano https://jpn.nec.com/rd/people/docs/eccv2016_nakano.pdf
- PnLCalib https://arxiv.org/html/2404.08401v5 ; GeoCalib https://arxiv.org/html/2409.06704v2 , https://github.com/cvg/GeoCalib
- AnyCalib https://github.com/javrtg/AnyCalib (Apache-2.0, not evaluated) ; TT3D https://arxiv.org/html/2504.10035
- RTMPose https://arxiv.org/pdf/2303.07399 (mmpose Apache-2.0; 430+ FPS on a GTX 1660 Ti for the -m model)
- Search summaries only, paper not read: Sturm & Quan 2000 (gravity calibration), Devernay & Faugeras 2001 (straight lines), KeyPose, Kukelova 2013
  (CVF refused the download).
