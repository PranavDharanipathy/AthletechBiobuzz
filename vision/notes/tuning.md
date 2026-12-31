# Shot Cam, topic tuning: from measured balls to the distance -> wheel speed table

Labels: [sim] = my simulation, [code] = read in this repo, [src] = a source says so, [guess] = mine. Nothing here has seen a real ball.
Prototype (Python + a C ball-flight kernel): `shotcam/tuning/` = `sim.py` (truth robots, today's tuner, new tuner), `traj.c`, `phys.py`,
`run.py` / `run2.py` (conditions), `accept.py` (whole session + check), `interp.py`, `power.py`; raw numbers `results.jsonl`, `out*.txt`.

## Answer
Fit a small physics model of the shot with priors, plus a small smooth residual, to every ball's measured height at the CELL opening AND to
whether it went through. Pick each next spot by what lowers the expected loss at the worst distance. Make the table by maximising
P(in) averaged over what is still unknown. 40-44 balls to learn + 12 to check.

## What decides the accuracy [sim: my flight, 59 deg, exit 11.6 in, Cd 0.45, 25 g]
| distance | needed table accuracy facts |
|---|---|
| 33 in | 1% speed = 0.7 in of height; 1 deg of hood = 8 in; **1 in of distance = 5.4 in**; ball enters going up at ~80 deg |
| 36 / 39 | 1 in of distance = 2.7 / 1.6 in; 1 deg = 4.7 / 3.3 in |
| 45 | 1% = 0.9 in; 1 deg = 2.0 in; 1 in = 0.6 in |
| 54 / 66 / 72 | 1% = 1.0 / 1.2 / 1.2 in; angle 1.1 / 0.4 / 0.2 in per deg; distance ~0 / -0.3 / -0.4 in per in |
- The bare window is +-4 to +-7% of speed, but balls scatter 1-2% in speed and ~0.4-1.1 deg, so P(in) is a peak: on two sim robots
  1.2% off the best speed cost 3-9 points and 2.5% cost 9-26 (at 54 in). So the table has to be within ~1% (15 ticks/s).
- **1 in of camera height bias is about 1% of speed.** Random camera noise averages out, bias does not.
- Close in, odometry error is the limit: 1 in at 33-36 in moves the right speed by ~90 ticks/s (table: 1966 -> 1696 over 3 in).
- With topspin (lift -0.16) at 59 deg, 33 in had no way in at all in my model. Distances where even the best speed scores
  under half are left out of the scores below.

## The truth robots (different from both fitters on purpose)
Launch angle 60 +- 2.5 deg that also changes with speed; exit gain 0.50 +- 0.03 with a slope AND a curve against wheel speed; a local bump
(1%) at a random distance; Cd 0.45 +- 0.08, changing with speed; lift of either sign, part of it from decaying spin; mass 25 +- 1.5 g; per ball
speed scatter 0.8-2.2%, angle 0.4-1.1 deg, Cd +-0.05; later balls of a burst hit a wheel 0-35 ticks/s slow; turret error; edge clearance and
bounce-outs vary, more bounce-outs high up. Camera: random noise, one constant bias, 4% garbage heights, 5% lost balls, 2% wrong in/out.
Odometry: a constant bias (sd 0.8 in) + 0.5 in a stop. Matches are scored with fresh 0.8 in pose error and 4-ball bursts.
Score = make rate of the table / best possible make rate, at the WORST distance of 33-72 in (and of 42-72).

## Result: fresh 60 robots [sim]
| | balls | worst of 33-72: median / worst tenth | >= 90% of best | worst of 42-72: median / worst tenth |
|---|---|---|---|---|
| Today's counted tuner (perfect counts) | 48 median, 76 p90 | 0.74 / 0.20 | 27% | 0.83 / 0.21 |
| New, 1 in noise, 0.5 in bias, distance seen to 0.7 in | 12 | 0.89 / 0.68 | 47% | 0.92 / 0.72 |
| same | 20 | 0.91 / 0.73 | 57% | 0.93 / 0.79 |
| same | 28 | 0.93 / 0.79 | 70% | 0.94 / 0.83 |
| same | 44 | 0.93 / 0.85 | 70% | 0.95 / 0.88 |
- Today's tuner also gave no table at all for 17 of 77 robots ("none in"); they are NOT in its row, so its row is flattering.
- FLYWHEEL_AGENT.md's "269 of 300 good" used the same physics to simulate and to fit. Against a different truth it is much worse.
- Balls to be within X% of best at the worst distance, median robot: 15% ~12 balls, 10% ~20, 7% ~36-44, 5% not reached in 44 (42-72 in: about 44).
  For 9 of 10 robots: 15% takes ~44 balls; 10% is not reached.

## What matters (40 robots each, 44 balls, worst distance median / worst tenth) [sim]
40 robots: differences under ~0.02 in the median and ~0.05 in the tail are noise.
| change (base: 1 in noise, 1 in bias, odometry only) | 33-72 |
|---|---|
| base | 0.935 / 0.836 |
| noise 0.5 in / 2 in / 4 in | 0.938 / 0.820, 0.941 / 0.799, 0.912 / 0.762 |
| bias 2 in / 4 in (in/out used) | 0.935 / 0.822, 0.934 / 0.776 |
| bias 2 in, in/out NOT used | **0.862 / 0.587** |
| 1 in bias, in/out not used | 0.912 / 0.766 |
| in/out only, no heights | **0.784 / 0.003** |
| garbage heights not handled | 0.894 / 0.758 |
| wheel dips ignored in the table | 0.917 / 0.779 |
| no residual on the physics | 0.932 / 0.759 |
| fixed stations instead of chosen | 0.941 / 0.769 |
| no shots near the edge on purpose | 0.945 / 0.804 |
| no odometry bias | 0.958 / 0.879 |
| camera also measures the distance (0.7 in) | 0.951 / 0.882 |
| bias 0.5 in + camera distance | 0.959 / 0.891 |
| 20-50% of balls bounce back out, learned / not learned (60 other robots) | 0.952 / 0.867, 0.949 / 0.821 |
Reading it: heights beat counts by far; better than ~2 in of random noise buys nothing; use in/out to remove the camera's bias; handle garbage;
get the robot-HIVE distance right. Choosing stations and the residual mostly help the unlucky tenth, if at all: a fixed plan is a good fallback.

## The algorithm
1. **Unknowns** (prior): hood angle 59.5 +- 3 deg; ln exit gain ln 0.5 +- 0.08; gain slope against ln wheel speed 0 +- 0.2; ln Cd ln 0.45 +- 0.3; constant
   lift coefficient 0 +- 0.2, either sign; camera height bias 0 +- its own claimed sd; odometry distance bias 0 +- 1 in; one distance jitter per stop
   +- 0.5 in; residual of ln launch speed: Gaussian process over distance, sd 1.5%, length 10 in, 6 knots.
   Drag, lift, angle and gain trade off against each other; don't read them as physics, only the speed at each distance is (Brynjarsdottir &
   O'Hagan: discrepancy keeps predictions right inside the data range, parameters need realistic priors).
2. **Height of one ball:** measured = flight(contact speed, distance) + camera bias + noise; variance = (speed scatter)^2 + (angle scatter)^2 + camera^2.
   95% this, 5% flat garbage over 60 in. Early on include the fit's own uncertainty in the garbage test, or the first real misses get thrown away.
3. **In/out of the same ball:** P(in) from the pentagon with 1.4 in-ball clearance, averaged over the height that is left unknown after the
   measurement. This separates camera bias from speed. Keep "went through the opening" and "stayed in" apart: learn the share that stays.
4. **Solve:** Gauss-Newton with Fisher weights for in/out, 6 rounds, numeric derivatives of the flight; Laplace covariance; ball speed scatter
   re-estimated each round, shrunk to 1.5%, weighting only balls that can tell it. ~20 lines of linear algebra; runs in well under a second.
5. **Table:** 10+ draws of the unknowns x angle scatter x distance scatter x speed scatter x the logged (contact - target) offsets;
   the target with the highest mean P(in) at each distance. This is the TARGET speed: today's tuner fits contact speeds and then uses them as targets.
6. **Next stop:** for every distance (and -3.5 / 0 / +3.5% speed) the covariance after 4 more balls; loss at each table distance = curvature of P(in) / 2 x
   variance of its best ln speed; take the smallest worst + mean loss. Camera and odometry bias are nuisances (psi-marginal idea).
7. **Guards:** never over 2250 (the wheel's found top); a spot needs predicted P(in) > 0.35; at most 3 stops in a row at one spot [guess];
   refit from the raw log every time, never incrementally.

## Interpolation (exact mid-window speeds, 21 shooters, 33-72 in) [sim], largest error in % of speed: worst shooter / median
| knots | poly 6 (now) | linear | PCHIP | cubic spline | makima |
|---|---|---|---|---|---|
| 3 in (now) | 0.90 / 0.28 | 2.53 / 1.15 | 0.95 / 0.33 | 0.59 / 0.20 | 1.14 / 0.41 |
| 1.5 in | 0.68 / 0.32 | 0.81 / 0.46 | **0.23 / 0.11** | 0.15 / 0.07 | 0.28 / 0.15 |
- Take 27 knots every 1.5 in, straight from the fit, and PCHIP on the robot. The cubic is a hair better on clean curves but can overshoot when the
  table is cut or hand edited; PCHIP can't (SciPy doc). The table is U-shaped, so do NOT force it monotone; PCHIP keeps the one minimum.
- `FlywheelVelocityModel` needs a PCHIP mode; `distanceFor` already searches by segments and only needs `evaluate`. Hold flat outside the table.
- The table is one speed per distance, but the best speed also depends on the angle off straight-on (FIELD.md: about -1% at 53, -2% at 73 deg). Beyond
  ~48 in straight on doesn't exist (field wall), so I used the least possible angle: 0 up to 45 in, 33 at 54, 46 at 66, 51 at 72 deg.

## Station plan
- Start 45. Then the picker. Fallback order: 45, 66, 36, 54, 33 (or the nearest spot that can score), 72, 42, 60, 39, 48, 69.
- 11 stops of 4 to learn (never fewer than 6), 3 stops to check, at 40.5, 51 and 61.5 in, never used for learning before.
- About 8 POLLEN tip a HIVE [STRATEGY.md, community]: after 2 good stops the CELL empties and the other one is up. The software must see it and say which
  half to go to, or ask the driver to tip it back. Never score balls while it swings.
- Balls in match rhythm (4 in one press): dips belong in the data. Accept a stop anywhere within +-4 in; use the real distance.

## Stopping
- The model's own predicted worst loss is about right on average (0.037 predicted, 0.041 real) but says little about THIS robot (correlation 0.1-0.35), so
  it can't be the only rule. Use: at least 24 balls, predicted worst loss < 5-6%, or 44 balls. Stopping at < 6% (median 28 balls) cost quality:
  0.931 / 0.811 after the check balls, against 0.933 / 0.851 for the full 44.

## Acceptance test (accept.py, 60 robots) [sim]
- 12 balls, table exactly as the robot will interpolate it, 3 unseen distances. FAIL if either p < 0.02:
  heights: sum over stops of (mean height error)^2 / predicted variance, chi-square 3; counts: balls in against the predicted P(in), binomial.
- Nothing wrong: fails 10%. Exit gain 4% lower: caught 72% (counts alone 20%). Hood moved 2 deg: 67% (counts alone 18%).
- It is a check for something broken, not proof of 95%: of 9 tables under 0.85 somewhere in 42-72 in, it caught 3.
- By formula (2 in ball scatter, 1 in camera, 5% alarm): a 2% speed error is caught with 12 balls 87% of the time by heights, 33% by counts.
- On FAIL: say which side and where, learn from those balls, 2 more stops there, check again at 3 other distances (37.5, 48, 57). Second FAIL: keep the
  old table, say why. On PASS add the check balls too, rebuild, and write the table.

## Log per ball
run, stop, ball number in the burst, time robot + camera and the clock offset used; target; both encoders; contact speed with its uncertainty and whether
the wheel felt it; battery, hub current, seconds since last contact; odometry x y heading and age, last relocalization; turret error; hood /
wheel / belt version. Camera: pixels per frame with sizes, height and sideways where it crosses the opening plane + 2x2 covariance, that same height
measured in the image against the lip and roof of the opening, launch speed + angle + covariance, distance robot-HIVE, entry angle, frames used,
fit chi-square; outcome: through / stayed / bounced out / rim / short / long / wide with a confidence; which CELL, HIVE still or moving, balls in it.
Per session: camera pose + covariance, lens, table before / after, all fit unknowns, seed, code version. Raw log is the truth.

## Battery and belts
- Battery only acts through the wheel's speed, which is measured: no battery term, but refuse to learn from a ball without a felt contact, and
  use battery to explain dips. Worn belts here drop ~5 V in a second [evolution F47 + open questions]: check the wheel holds the speed first.
- Plot height error against time and ball number; a drift over 1.5 in across the session = wheel, hood or belt changing: stop and say it. [guess]

## Not covered / unsure
- Real scatter of this shooter, real bounce-outs, real spin sign: unknown. If angle scatter is worse than ~1 deg, 33-39 in can't be good with any table.
- At 33-45 in the ball enters rising 50-80 deg; whether it stays in is a question for real balls (community: one robot 44% bounce-outs, STRATEGY.md).
- Ball mass: code 20 g; a shop lists 0.055 lb = 25 g; a pickleball is ~24 g. Weigh some. The manual page refused me (403), so its text is only from a search.
- My first version of the fitter plateaued at 0.82: angle scatter was linearised at the wrong speed, jitter of a stop was treated as per ball, the scatter
  estimate blew up close in and nothing tied down the camera bias. Fixing those four moved the same 16 robots from 0.816 to 0.935 (40 balls). Keep these as tests.

## Sources (read = opened the page; search = only the search result)
- Lindsey, Physics of Pickleball Aerodynamics, 2025-05-12, read: 86 flights, Cd 0.45 (SD 0.092) large holes, 0.33 (0.083) small holes; lift near no spin -0.24 topspin, +0.17 backspin. https://twu.tennis-warehouse.com/learning_center/pickleball/pickleball_aerodynamics.php
- Pickleball Flight Dynamics, arXiv 2409.19000, 2024, read: Cd 0.6 taken from a wiffle ball, 24 g, 74 mm, Re 2.5e4. https://arxiv.org/abs/2409.19000
- Rossmann & Rau, Wiffle ball aerodynamics, Am. J. Phys. 2007, news page read: forces depend on hole orientation and Re. https://news.lafayette.edu/2008/01/04/andrew-rau-08-and-professor-jennifer-rossmann-publish-in-national-physics-journal/
- Brynjarsdottir & O'Hagan, Inverse Problems 30, 114007, 2014, abstract read. https://tonyohagan.co.uk/academic/abs/simmach.html
- Kennedy & O'Hagan 2001, paper PDF, only skimmed. https://www.asc.ohio-state.edu/statistics/comp_exp/jour.club/kennedy01.pdf
- Plumlee / Tuo & Wu on calibration being unidentifiable, search. https://arxiv.org/html/2103.01132v4
- TossingBot, arXiv 1903.11239, read: real throws, unseen places: physics only 62.2%, physics + residual 83.9%. https://ar5iv.labs.arxiv.org/html/1903.11239
- Barthelme & Mamassian, arXiv 0809.0387, read: adaptive Bayesian trials aimed at one quantity, Laplace + samples. https://ar5iv.arxiv.org/html/0809.0387
- Prins, psi-marginal, J. Vision 13(7):3, 2013, author's page read. https://home.olemiss.edu/~nprins/Research.html
- Rainforth et al., Modern Bayesian Experimental Design, arXiv 2302.14545, read: aim at the prediction; adaptive design misbehaves with a wrong model. https://ar5iv.labs.arxiv.org/html/2302.14545
- Wilson, Stopping BO with Probabilistic Regret Bounds, arXiv 2402.16811, NeurIPS 2024, read: stop when P(regret <= eps) >= 1 - delta; keep a fixed budget too. https://arxiv.org/html/2402.16811v2
- Gotovos et al., level sets, IJCAI 2013, search. https://ijcai.org/proceedings/2013/202
- Lange, Little & Taylor, t-distribution, JASA 1989, search. https://www.stat.purdue.edu/~chuanhai/docs/robit.pdf
- SciPy PchipInterpolator (Fritsch & Butland 1984), read. https://docs.scipy.org/doc/scipy/reference/generated/scipy.interpolate.PchipInterpolator.html
- Basketball release variability, PMC8256521, 2021, read: speed SD 0.086 m/s; accuracy follows speed SD (r -0.88 to -0.96), angle much less. https://pmc.ncbi.nlm.nih.gov/articles/PMC8256521/
- shot-sim (FRC), MIT, README read: fits drag, Magnus, spin, speed scale to landings by differential evolution. https://github.com/pmazumder3927/shot-sim
- Wald SPRT for counts, search. https://cran.r-project.org/web/packages/gsDesign/vignettes/binomialSPRTExample.html
- POLLEN: manual (Gopher ResisDent polyethylene, ~2.8 in, am-5851_yellow) and shop weight 0.055 lb, both only from search. https://plexrobotics.com/en/products/ftc-2026-27-biobuzz%E2%84%A2-game-preview-pack
- Repo: ShotTableFit, ShotTuneEngine, FlywheelVelocityModel, CellGeometry, BallFlight, FLYWHEEL_AGENT.md, FLYWHEEL_TABLE.md, FIELD.md, evolution/flywheel.md, STRATEGY.md.
