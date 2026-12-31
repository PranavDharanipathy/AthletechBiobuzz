# check1: skeptic on datasets, field_cad, robot_link (2026-12-30)

[M] measured by me, [S] read in the source, [G] guess. Scripts and logs: `shotcam/check1/`. No robot, webcam or adb was used.
The nets are small and cheap: 400 fine-tuning steps from the detector agent's 2000-step net, or 1500 from scratch, one seed each.

## Short table
| topic | claim | verdict |
|---|---|---|
| datasets | renders + these real balls beat renders alone on team footage | unproven (no gain seen) |
| | mid-streak labels beat leading edge | confirmed |
| | several frames find what one frame misses | confirmed, but faint balls stay hard |
| | blur length within 3 px, direction within 10 deg | refuted for today's nets |
| | streak / speed constant, exposure live | unproven on the webcam |
| | webcam is near 74 deg | unproven |
| | hue shift to 28 helps, no more false alarms | unproven (no extra false alarms seen) |
| | separates 4-5 balls, touching streaks | refuted for today's nets |
| | holes invisible under 30 px | refuted for still balls |
| | BlurBall link works at another time | refuted so far |
| field_cad | 24.9 g, opening 53.5, Cd, lift, 8th tips, flight time | unproven, need the real thing |
| | laptop pose repeats in 0.5 in / 0.3 deg | refuted as a promise |
| | tilts within 1.5 deg of 30 | confirmed on 2 photos, only with the legs in the fit |
| | rib detector from hive.json renders works in the garage | confirmed |
| robot_link | adb FAIL when nobody listens | confirmed by source, not run |
| | dashboard pads never pass the age check | refuted as "never" |
| | permit in Blocker changes nothing else | confirmed by reading |
| | the other nine | unproven, numbers below |

## Datasets [M]
- 966 checked balls in 739 frames, 45 videos, real neighbour frames, repeated frames skipped. Threshold set so each net makes the same number of
  unmatched detections a frame. Unmatched ones include real balls nobody labelled, so it isn't a true false-alarm rate.
| net | recall, 1 extra | 2 extra | held-out, 1 / 2 | team match (19 balls), 1 / 2 | fires on "no" crops, 2 |
|---|---|---|---|---|---|
| renders only | .560 | .699 | .726 / .854 | 10 / 13 | .08 |
| + real, raw | .594 | .716 | .713 / .803 | 10 / 11 | .05 |
| + real, hue 28 | .582 | .743 | .701 / .828 | 11 / 15 | .04 |
| 3 frames (2000 steps) | .597 | .772 | .777 / .904 | 10 / 16 | .09 |
| 1 frame (2000 steps) | .100 | .169 | .127 / .229 | 0 / 0 | .01 |
  "Renders" = the detector agent's 2D maker, not the path tracer. Real minus renders: +.034 (+.005..+.065) at 1, +.018 (-.022..+.060) at 2.
- opentt: recall 3 frames .81, 1 frame .13. Faintest quarter: .34 against .15.
- Labels, from scratch: error to its own truth, median: opentt 1.8 px (middle) against 9.5 (front); more_balls 1.7 against 4.7. The front net can't
  tell which end is the front. A fine-tuned front net never left the middle, so I threw that pair out.
- Blur length on streaks over 10 px: every net reads short, by 7-21 px on opentt. Best (streak loss x10): 6.9 px median, 20 % within 3 px, angle 4 deg, 84 % within
  10. On more_balls that net finds 3 % of the balls; the others are 12-21 px short, 18-19 % within 10 deg.
- more_balls, 5 in the air: all five found in 14 % of 219 frames at best. Only 5 pairs come within 12 px, 0 split. Those balls aren't yellow.
- Exposure: opentt streak / speed runs .54-.77 from flight to flight without an intercept, 7 % scatter inside one. In 35 YouTube clips, with coarse boxes, .15 of a frame
  inside a flight and .20 between flights. Average many balls, and fit an intercept.
- Holes: visible by eye on still balls from about 17-20 px in real frames (`holes_real.png`). In flight they mostly vanish even above 30 px.
- BlurBall: 3 tries, TCP timeout each; the web fetch tool timed out too (maybe from the same network). The university's main site answers.

- Clips with wood walls, yellow boxes or yellow floors (121 balls): 1 frame .10 / .17, 3 frames .65 / .79 at 1 / 2 extra a frame. "No" crops there: 0-1 of 41 fired, for every net.

## Field [M unless marked]
- My own integrator: 54 in = 0.512 s (code), 0.487 s (24.9 g, .45, .18). But hood 57 / 61 deg gives .446 / .528 and lift 0 / .33 gives .470 / .501: flight
  time alone can't tell the mass.
- 40 tracked balls at 0.15 in noise give Cd and lift to .01 if everything else is right. A 1 % scale error moves Cd to .49 and lift to .13; 2 %: .54 and .07.
  10 ms of row time ignored: Cd .85.
- Pose, simulated, 72 placements a row, 1 px or 0.5 px, 110-180 in: inside 0.5 in and 0.3 deg:
| | HIVE perfect | ribs off 0.12 in | ribs off 0.25 in |
|---|---|---|---|
| focal free | 21-36 % | 3-6 % | 0-1 % |
| focal known to 0.5 % | 75-100 % | 25-28 % | 0-6 % |
  The aim point is still right to 0.02-0.23 in (median), 0.5 at worst (90 %). So don't gate on the laptop's own position; gate on the CELL point.
- Tilts, free, from hand-picked corners: with legs 29.3-31.4. Without legs 26.4-35.2.
- Rib net: 450 steps on 2D drawings of hive.json over CC0 rooms. Garage 69.31: 7 of 8 ribs found over 60 % of their length. 196.825: 4 of 8, the missing ones
  are mostly red ribs behind the blue HIVE. Truth = the localize agent's fitted wireframe. It also fires on red cloth and on a blue thing at the left.
- Checklist [S]: 53.5 +-0.50 in; 7 POLLEN must hold, the 8th tossed must tip, 4 CELLs. That is the rule, not this HIVE.

## Robot link
- Reaction, from the tuner run's own loops while the trigger was held (p95 45.8, max 75 ms), command only, no servo travel:
  Wi-Fi off: p95 273-293 ms, max 322-343, over 300 ms 0.1-1.8 %. USB pulled: p95 415-435, max 471-491, over 450 ms 0-0.7 %.
- Radio gaps in the logs: 30 min with both sticks moving: 8 joint freezes over 100 ms (worst 164), none over 250. Log loops blur this by ~45 ms.
- SDK [S]: DS sends every 40 ms while a trigger is held. `pushReceiveLoopCallback` puts ours first, before `EventLoopManager` returns HANDLED. Good.
- Dashboard hole [S]: when a pad drops, the DS sends a synthetic pad 1 packet, at rest, for up to 1 s. Those packets are fresh, and the id becomes UNASSOCIATED, which is
  exactly when the dashboard may write `gamepad1`. So for up to ~1.25 s age is fresh and the trigger can be fake (between packets, and for 250 ms after the last one). Read in the source, not run. Fix: take the trigger value from the
  packet itself, and ignore synthetic ones.
- By-hand page hole: `Blocker` opens on the trigger's level, not its edge. Leaving the CAMERA page (options, port busy) with the trigger held and `permit` back to true opens it with
  no fresh press. Demand a release first on every page change.
- `Blocker` isn't in `copyTeamCodeSources`, so no Sim test can see it. Autos call `setState` directly: `permit` doesn't guard them.
- Intake's `shootOnRightTrigger` reads the trigger on its own: gate it too.
- publish + wakeup on this busy PC: p50 46 us, p95 125, p99 279. The hub's cores are slower: 0.3 ms isn't safe to assume. Measure.
- Raw counts: a 120 ms window has 17.5 ticks/s of noise while holding, the median drop across an observer contact is 16. 69 % of contacts are under 2 sd. Dips on this wheel
  are weak, so finding them from counts needs the camera's time as a start.
- The PC's firmware table lists two USB3.2-A connectors. The cable is unknown.

## What went wrong
- My first runs doubled up (an old runner kept going) and the GPU was full; I stopped my own processes and cut the runs down. Nothing of anyone else's was touched.
- `check1/real.npz` and `pool.npy` (2.6 GB together) are only my training crops: safe to delete.
- One web search about POLLEN's mass was refused by the search tool; nothing new found on it.

## Sources
- https://android.googlesource.com/platform/packages/modules/adb/+/refs/heads/main/sockets.cpp , https://android.googlesource.com/platform/system/core/+/refs/heads/nougat-release/adb/services.cpp , .../adb.cpp (quotes through a fetch tool)
- FTC SDK 12.0.0 sources: SendOnceRunnable, NetworkConnectionHandler, EventLoopManager, OpModeManagerImpl, LynxConstants, Gamepad; slothboard 0.3.2+0.6.0 FtcDashboard
- field-check.txt and field_eventfieldguide.txt in vision/data/field/src
- https://nanoreview.net/en/laptop/asus-proart-p16-h7606 (2 USB-A, through search)
