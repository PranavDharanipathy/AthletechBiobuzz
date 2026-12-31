# Trajectory: one 30 fps camera + robot pose -> each ball's 3D path

Status words: MEASURED = my simulation (code in `vision/py/trajectory/`), SOURCE = a paper or page says so, GUESS = mine.
**No real ball has been fitted.** All accuracy numbers are simulation. The phone video named in review.json
(Downloads/oldsht_video.MOV) is no longer on this PC; the match video wasn't tried.

## Answer
Fit each ball with Gauss-Newton on a drag + lift ODE: 9 parameters with priors, robust loss, each detection at its own row time.
Then fit the whole session together. Camera side-on to the shot. Output (u, h) where the ball crosses the opening, with covariance.
- Tune on **crossing height against wheel speed**, not on absolute launch speed: launch speed trades off with drag.

## Maths
State p, v. a = -g z - kd |v| v + kl |v| (axis x v), axis = (sin az, -cos az, 0). kd = 0.5 rho A Cd / m. RK4, 25 ms steps, cubic Hermite between.
At 25 ms steps it agrees with tools/field_geometry.Flight to 0.007 in at the opening (MEASURED, 2 shots).
- Per ball x = [speed %, elevation, azimuth, t0, drag, lift, exit x, y, z].
- Prior sd used: 8 %, 3 deg, 2 deg, 30 ms, 30 % of nominal kd, 50 % of nominal kd, .75, .75, .4 in. Lift prior is centred on 0 and
  signed: FLYWHEEL_TABLE.md says the old undershooter gave topspin while the code's lift is backspin.
- Residual = (project(p(t_k - t0)) - z_k) / sigma. **t_k = frame stamp (mid-exposure of row 0) + readout * row / 1080**, row = the detected row.
- Blur: use the streak's CENTRE = position at mid-exposure (BlurBall's convention). 1/30 s exposure cost nothing here (h .18 v .16 in),
  provided the detector finds the centre. If the stamp is start or end of exposure, half the exposure goes into t0 (constant, harmless).
- Stamp jitter s_t: per-point variance px^2 + (pixel speed * s_t)^2 / 2.
- Robust: Cauchy weight 1 / (1 + d2 / 9), wide for the first 5 iterations. Step limited to 3 prior sd. 12 iterations.
- Covariance = (J'WJ + prior^-1)^-1, pushed through the crossing to (u, h). P(in) = share of that Gaussian inside the pentagon.
- Session: same normal equations plus shared blocks: drag, lift, exit z, row time, camera (7, prior = the calibration's own covariance);
  per spot: robot x, y, turret aim; per ball: speed, angle, side, t0, +-6 % drag, +-8 % lift.

## Simulation set-up
Truth: 59 deg hood, exit 11.6 in, RED scoring CELL, 38-72 in away, +-50 deg off. Per ball Cd .33-.60, mass 20-26 g, lift -.2...+.3 with fading
spin, random sideways "knuckle" force of 3 % of the drag scale. The fitter knows none of that. Spread per ball: speed 2.5 %, angle .8, side .8 deg.
Camera 1400 px focal, default (-15, 105, 45). Pose + focal solved from simulated HIVE corners (1 px, each corner .25 in off nominal).
10 % missed, 3 % outliers (40 px), 20 ms readout, robot xy .5 in. 1000-1200 balls per row.
- Flight to the opening is only .41 s at 45 in and .57 s at 60 in: **about 12 usable frames**, not 18-30.

## Errors, every ball alone (MEASURED; median / 90 %)
| Case | speed % | angle deg | u across, in | h up, in |
|---|---|---|---|---|
| default, 1 px | .54 / 1.43 | .23 / .60 | .62 / 1.53 | .16 / .43 |
| perfect camera pose | .52 / 1.16 | .22 / .59 | .63 / 1.52 | .14 / .38 |
| .5 px | .55 / 1.35 | .18 / .51 | .53 / 1.31 | .15 / .36 |
| 2 px | .57 / 1.44 | .29 / .74 | .67 / 1.68 | .19 / .49 |
| 3 px | .59 / 1.50 | .38 / .90 | .72 / 1.76 | .23 / .55 |
| HIVE corners 1 in off, 2 px | .84 / 2.21 | .37 / .92 | .84 / 2.14 | .38 / .98 |
| robot pose 1.5 in off | .97 / 2.42 | .26 / .63 | 1.00 / 2.54 | .24 / .59 |
| 30 % missed | .55 / 1.44 | .27 / .72 | .66 / 1.66 | .17 / .47 |
| 60 % missed (5 frames) | .61 / 1.64 | .34 / .92 | .65 / 1.85 | .22 / .60 |
| last .1 s unseen | .57 / 1.39 | .28 / .70 | .71 / 1.75 | .23 / .63 |
| last .2 s unseen | .58 / 1.67 | .33 / .87 | .78 / 2.07 | .37 / 1.37 |
| last .3 s unseen | .77 / 4.26 | .40 / 1.06 | .93 / 2.68 | .68 / 4.36 |
1 % of launch speed moves the crossing .8 in (36 in) to 1.4 in (72 in) up the opening. So h .16 in is about .15 % of speed.

## What must be modelled (MEASURED)
| Left out | Result |
|---|---|
| row time ignored (20 ms readout) | speed 4.0 % off, u 1.86, h .38 |
| readout 10 ms wrong | speed 2.1 % off, h .26 |
| 8 ms stamp jitter not modelled | u 2.6, h .47, 2.3 % of balls clean in <-> clean miss; modelled: h .30, .2 % |
| 2 ms jitter, modelled | h .20 |
| lens k1 -.05 / -.15 ignored | h .22 / .55, u 1.0 / 3.2 |
| no robust loss | h90 1.30, 3.7 % clean in <-> clean miss |
| drag AND lift fixed, exit fixed (4 parameters) | h .34, and the claimed error is 5-6x too small |
| lift fixed (drag + exit free) | h .30, claimed error 2.5x too small |
Low rms doesn't show these: with row time ignored rms was .92 px against .86.

## Identifiable parameters
- Well: crossing u and h, crossing time (1 ms), elevation, ball-to-ball speed difference (.3 % in the session fit).
- Badly: **absolute speed vs drag vs row time.** Session fits: speed bias follows the drag error, about 5.5 % per 100 % of drag.
  With loose drag prior the session fit's speed was WORSE than balls alone (1.67 v .95 % session bias) while h improved. With the true drag spread
  (18 %) as prior: 1.08. Everything exact: .66.
- Smallest honest set per ball: speed, elevation, azimuth, t0 + exit offset + drag + lift with priors (9). Smallest free set once a session is
  pooled: 4 per ball, the rest shared.
- It cancels where it counts (next section).

## Session fit
| | u in | h in | angle deg | spot-mean height rms in |
|---|---|---|---|---|
| side camera, alone | .67 | .18 | .24 | .25 |
| side camera, session | .37 | .12 | .13 | .15 |
| 45 deg, alone | .73 | .34 | .32 | .75 |
| 45 deg, session | .46 | .22 | .21 | .46 |

**Wheel speed needed at 42...72 in, never shot there** (4 spots, gain + angle + drag + lift + exit height -> table), rms %:
| | 42 | 47 | 52 | 62 | 72 | launch speed bias |
|---|---|---|---|---|---|---|
| 10 a spot, alone | .55 | .35 | .25 | .20 | .22 | |
| 10 a spot, session | .22 | .15 | .14 | .13 | .14 | .53 |
| 4 a spot, session | .36 | .26 | .23 | .21 | .22 | .70 |
| 10 a spot, HIVE 1 in off | .70 | .37 | .28 | .26 | .26 | 1.32 |
| 10 a spot, 45 deg camera | 1.04 | .49 | .25 | .26 | .38 | 1.16 |
1 % = 15 wheel ticks/s. 14 sessions a row, so +-20 % on each number; rows use different random sessions.
Best case: assumes gain is the same at every speed and the launch follows the wheel within .5 %. A random 2.5 % grip spread alone adds
2.5 / sqrt(40) = .4 % (arithmetic, not simulated).

## In or out
- Hard set (speed spread 9 %, 48 % truly in, 19 % touching the rim band), side camera: center inside or not 97.9 % right;
  clean in / rim / clean miss 95.0 %; clean in called clean miss or back .08 %. 45 deg: 94.8 / 91.4 / .08 %.
- P(in) is calibrated: said <.05 -> 0 % in; .3-.7 -> 62 %; >=.95 -> 100 %. Sure on 89 % of balls, right on 99.6 % of those.
- The default set is 94 % in, so its 98.8 % is not evidence.
- Rim band (center within 1.4 in of an edge) can't be decided from flight. **Outcome after contact was not simulated.** GUESS at the rule:
  - from the crossing the ball has 12 in to the back wall: ~2 frames; after that it is among other balls;
  - bounced out = a new free flight starting near the opening, outside; in = the track ends inside and the CELL's ball count goes up;
  - rim = a kink within 1.4 in of an edge at the fitted crossing time. Report score and geometry separately.
- Tuning needs the geometry (u, h), which exists for misses and rim balls too.
- Balls in the up CELL can tip the HIVE (FIELD.md 9.6): check its pose every shot; the camera pose must not follow a tipped HIVE.

## Placement (straight shots, MEASURED, 300 balls each; azimuth 0 = behind robot, 90 = side-on, 180 = behind HIVE)
| azimuth | speed % | h med / 90 % | u med / 90 % |
|---|---|---|---|
| 0 | .98 | .46 / 1.69 | .08 / .18 |
| 30 | .90 | .32 / 1.13 | .49 / 1.45 |
| 45 | .75 | .20 / .82 | .57 / 1.52 |
| 60 | .57 | .21 / .64 | .67 / 1.54 |
| 75 | .37 | .17 / .41 | .72 / 1.66 |
| 90 | .42 | .13 / .34 | .70 / 1.60 |
| 110 | .50 | .15 / .44 | .67 / 1.58 |
| 135 | .67 | .18 / .82 | .52 / 1.34 |
| 180 | 1.04 | .43 / 2.40 | .07 / .17 |
- **Good: 60-110 deg off the shot plane, 45-80 in up, 70-220 in away.** Distance and focal length (1000-1800 px) hardly matter at 1 px.
- Bad: along the shot plane (h 90 % 3-7x worse), and low: 12 in up gives h .35-.61 instead of .13-.32.
- Low + 30 deg is the worst tried (speed 1.8 %, h .61 / 1.79).
- Not in this: a far camera sees a smaller ball, so px error grows; occlusion by the frame or people; the whole path in view was aimed for.

## Extra cues (MEASURED)
- Ball diameter, 1.5 px noise: u .62 -> .47, h .16 -> .14. With a 1.5 px bias: u 1.60, h .36. Use it only with a fitted size bias.
  SOURCE: a trained CNN got 1.6 px MAE = 10 % distance (Van Zandycke).
- Streak length: nothing gained in the fit. Useful for direction and association.

## Several balls, false detections
Start from the robot's launch times, predict each ball with its covariance, soft weights over balls and detections, 16 rounds with shrinking gates.
| 4 balls | detections right | balls lost (>3 in off) |
|---|---|---|
| .15-.4 s apart, .5 false a frame | 98.2 % | 1.5 % |
| .15 s | 98.3 | 1.2 |
| .10 s | 83.4 | 8.1 |
| 2 false a frame | 95.7 | 2.7 |
| 30 % missed | 98.5 | 1.5 |
| behind the robot | 98.3 | 3.8 |
| launch times +-60 ms | 94.7 | 3.3 |
| launch times +-150 ms | 66.2 | 18.1 |
- Needs laptop-robot clocks within ~50 ms. Fit one clock offset per session, or try offsets and keep the most likely.
- False detections were uniform; real ones cluster (balls in the CELL, on the floor, yellow shirts). Mask still yellow things first.

## One filmed ball against counting
How many counted balls give the information of one filmed ball about the table's error (60 in, 2.5 % ball spread, .25 in crossing error):
| table off by | in/out only | short / in / long |
|---|---|---|
| 0 % | 14 | 2.8 |
| 1 % | 3 | 2.3 |
| 3 % | 2 | 1.6 |
| 8 % | 4 | 4.2 |
At 45 in with 1.5 % speed spread, table right: 32 and 9.7. In/out says least exactly where the table is right, and never which way.
Bayes run at 54 in, start 4 % off, sets of 4 (rms table error %):
| after balls | 0 | 4 | 8 | 12 | 24 |
|---|---|---|---|---|---|
| camera, .25 in | 3.99 | 1.26 | .92 | .74 | .52 |
| camera, 1.0 in | 3.96 | 1.30 | .92 | .77 | .53 |
| short/in/long | 3.98 | 1.79 | 1.37 | 1.16 | .87 |
| in/out | 4.06 | 3.95 | 3.87 | 3.53 | 2.92 |
- So the camera needs ~1/3 of the balls of a perfect short/in/long counter. **A 1 in error is nearly as good as .25 in: the balls' own spread is the limit.**
- The bigger gain is what counting can't do: pair each crossing with that ball's wheel speed (removes explained spread), and pool all
  distances through one gain + angle + drag. It also separates speed error from aim (u) error and shows the spread itself.

## Aerodynamics to use
- POLLEN mass: a shop listing says 0.055 lb = 25 g, a team's simulator uses 25 g; **the repo assumes 20 g**. Unverified: weigh 10.
  25 g instead of 20 g is 20 % less drag, bigger than the 18 % prior's one sd.
- Closest measured balls: pickleball 40 holes Cd .33 +- .083 sd, 26 holes .45 +- .092 (Lindsey, 86 flights, 5-13 m/s); .30 +- .02 (Steyn, 6 flights);
  Wiffle .4-.6 depending on orientation (Rossmann & Rau excerpt). Launch here is 6 m/s, so the same range. Prior: Cd .40 +- .10.
- Lift: Cl = .195 S (Steyn), |Cl| ~ .2 for backspin (Lindsey). Fit it signed.

## Papers, what they got
- MonoTrack: drag-only ODE, 6 parameters, reprojection + position priors. Priors cut synthetic error 14.9 -> 8.0 cm.
- TT3D: drag + Magnus, optimises bounce velocity and spin (IPOPT). 25 fps, 2 px noise: side 12.4 cm, oblique 17.1, back 29.8. Same placement rule as mine.
- Where Is The Ball: LSTM on plane points -> height. Real ping-pong ~3.4 cm RMSE. Trained without spin or air. Its fast physics baseline is much worse,
  because it is a plain parabola with cut errors.
- Uplifting Table Tennis: transformer, time stamps as rotary positions (2 ms), 5 % dropped, 20-60 fps in training; no 3D error on real footage.
- GraviCap: known gravity + focal length fix metric scale and depth: 6 unknowns, >2 frames.
- Tracking by Deblatting: gravity alone gives the scale to 4.1 %, radar speed error 4.7 %.
- Kienzle 2023: 6-7 cm on real single images.
- **No network for the lifting step:** the launch point, aim, gravity and camera are known, a fit gives .15-.5 in with a covariance, and costs ~5-10 ms a ball
  in batched Python (PC shared). Use learning for detection only.

## Order of work
1. Measure row time once (LED or screen flicker) to 2 ms, lens k1 and focal once. Use QPC device stamps, not arrival time.
2. Per ball fit -> accept if inliers >= 5, seen within .15 s of the crossing, rms < 2x the detector's px.
3. After each spot, session refit; table from the fitted gain / angle / air; check spot at a held-out distance.
4. Real check before trusting any of it: 20 thrown or shot balls with known launch point; compare P(in) with what a person sees.

## Sources
- MonoTrack 2022 https://ar5iv.arxiv.org/html/2204.01899
- TT3D 2025 https://arxiv.org/html/2504.10035v1
- Where Is The Ball 2025 https://arxiv.org/html/2506.05763v1
- Uplifting Table Tennis, WACV 2026 https://arxiv.org/html/2511.20250
- BlurBall 2025 (paper CC BY-SA 4.0) https://arxiv.org/html/2509.18387v2
- Non-causal Tracking by Deblatting 2019 https://arxiv.org/abs/1909.06894 (read from the PDF)
- GraviCap 2021 https://ar5iv.labs.arxiv.org/html/2108.08844
- Van Zandycke, 3D ball from one image 2022 https://ar5iv.labs.arxiv.org/html/2204.00003
- Kienzle, 3D from 2D labels 2023 https://arxiv.org/abs/2310.17462 (abstract and table lines)
- Steyn, pickleball flight 2025 https://arxiv.org/abs/2501.00163 (read from the PDF)
- Lindsey, pickleball Cd / Cl 2025 https://twu.tennis-warehouse.com/learning_center/pickleball/pickleball_aerodynamics.php
- Rossmann & Rau, Wiffle ball 2007 https://www.researchgate.net/publication/228655071 (search excerpt only)
- POLLEN 0.055 lb: https://www.hardwaredepothub.com/product/biobuzz-pollen-game-preview-pack/ (search excerpt; the page didn't load)
- POLLEN 25 g, Cd .47: https://trajectory.infinitytechrobotics.com/
- Media Foundation stamp https://learn.microsoft.com/en-us/windows/win32/medfound/mfsampleextension-devicetimestamp
- USB webcam bursts, ~+-20 ms on a laptop webcam: https://community.osr.com/t/internal-buffering-within-the-standard-usb-webcam-driver/58450 (search excerpt)
- Rolling shutter by LED https://github.com/gyroflow/rollingshutter (search excerpt); object pose + speed from one frame https://hal.archives-ouvertes.fr/hal-00095087 (abstract)
- Neyer test https://en.wikipedia.org/wiki/Neyer_d-optimal_test; Altman & Royston 2006, a median split costs a third of the data https://pmc.ncbi.nlm.nih.gov/articles/1458573 (excerpts)
- Not readable: Grad, CVPRW 2026 soccer benchmark (403); preprints.org 202610.2907 robot launch planning (blocked)
