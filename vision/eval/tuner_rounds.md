# Tuner rounds: S1 on ball level (`rehearse/fast.py`)

Silent wrong = PASS while some distance in 42-72 in that the table says it covers makes < 80 % of the best possible for that robot as it is at the end. Limits (DESIGN 13): <= 2 % per
fault, <= 1 % overall, PASS withheld <= 15 % without a fault. Every silent wrong is opened (`why`), its cause named, the method changed; limits and truth numbers aren't.
World: sim.py's truth ranges unchanged; made harder by me before the rounds: every ball its own lift (knuckle), 12 % outcomes unknown, bounced balls sometimes called out, a constant camera
distance error, robot stops up to 3 in off the asked spot, launch speed and angle as the camera sees them with scale, slope and per-stop errors.

| Round | What was run | Silent wrong | Withheld | Cause found | Change |
|---|---|---|---|---|---|
| 0 | DESIGN 7 as written (anchor = 45 in against 45 in, checks 40.5, 51, 61.5); 100 none, 100 slip, 30 gain | 1, 2, 1 | 2 %, 88 %, 47 % (belts light) | the anchor's own sd is 2 in: a 2 deg hood or 4 % gain hides in it | anchor replaced by a scan over every stop: did gain and hood jump here? (Bayes factor from all balls; the fit then carries the old shooter as two extra unknowns, nothing is thrown away) |
| 1 | same + 100 hood, 45 wear | none 1, slip 0, gain 2, **hood 11** | 1 %, 91 %, 53 %, 1 % | heights alone can't tell 2 deg of hood from drag or from the camera | the launch angle and speed the camera measures anyway go into the fit, each with its own unknown offset, slope over distance and per-stop error (trajectory.md's errors) |
| 2 | 100 none, 100 gain, 87 hood | 1, 1, 4 | 2 %, 48 %, 2 % | all six at 42 or 72 in, the ends: one stop each. Two hoods moved just before the last check stop (61.5 in), where a hood is hardly felt | check spots moved to the ends, near one last (69, 51, 42; then 72, 57, 40.5); a change with 10-50 % chance gets one more look from 45 in before PASS |
| 3 | 150 none, hood, gain; 100 slip, wear, 98 odo | 0, 1, 3, 1, 0, 0 | 1 %, 1 %, 43 %, 88 %, 18 %, 2 % | all four shooter changes sat right before the very last stop: 4 balls after them, 2.3 sd | "the last stop alone smells" (Bayes factor > e^-0.5: 14 % of still shooters, 86 % of 4 % gain, 93 % of 2 deg hood) also gets another look; a change counts from 30 % on; gain-only and hood-only are hypotheses of their own |
| 4 | new robots (seeds 2000+), 100 each: launch, cam2, camdrift, labels, lost, three, bounce, shape, 96 garbage | 0, 2, 1, 0, 0, 0, 0, 0, 0 = 3 of 896 | 0-6 % | cam2: a camera 2 in off is 4 sd of the prior (0.5 in), the fit took back only 0.5 of it; camdrift 2092: hood 55 deg, where 42 in is as steep as 33 in is for others (0.796) | camera prior tried wider in pairs, see below |
| 5 | pairs on the same robots, 60 each (below) | cam2 5 -> 2 of 60 | same | as in round 4; and with the launch angle in the fit 33-39 in got worse, because the real launch angle changes with wheel speed and the model had one angle | camera height prior 0.5 -> 1.0 in; new unknown "bend": launch angle against ln wheel speed, 0 +-4 deg |
| 6 | first 373 sessions of S1 (seeds 10000+) | 2: three 10001, camdrift 10017 | | camdrift: camera 4 in low at 72 in only, 4 sd of the slope prior. three: 2-3 seen balls a stop, the fit took bad luck for a gain that rises 0.2 % a stop | tried slope prior 1.0 and wear prior 0.0008 in pairs: no net gain, wear clearly worse; both left as they were |
| 7 | the same run up to 895 sessions (68 robots x 13 faults) | 6 of 895 (0.7 %), shape 2 of 67 | none 3 % | 10 of the 14 tables under 85 % were wrong at 72 in only; the fit's own risk (chance that a distance makes < 80 %) was >= 5 % in 4 of the 6 and in 11 % of all; tables 0.2-0.4 % too fast on average because the model sent every ball down the middle | far check spot 70.5 instead of 69, extra spot 72 instead of 69; risk >= 3 % after a good check = up to 2 more stops at the weakest distance before PASS; the chance to go in now averages over 1 deg sideways |
| 8 | first full S1: seeds 20000-20299, 13 faults x 300, frozen before it started (table below) | **21 of 3900 = 0.54 %**, worst fault 1.3 % (cam2) | none 5.0 % | 8 robots of 300 make all 21, each opened, see below | gain curve as one more unknown (0 +-0.5 per ln^2); odometry that jumps > 4 in between stops only counts through the camera; the wheel's real top 2250 instead of the last grid speed 2230; the 10 % bound of the make rate now knows how few bounce-outs were seen |
| 9 | after round 8's changes: same robots, 960 pairs | 0 -> 0; of 14 opened cases run again 7 are over 0.8 now | 15 % -> 14 % | 42-72 in +0.001 +-0.001, 33-72 in +0.005 +-0.003 | kept |

## Pairs (same robots, same luck; worst of 42-72 in, share of the best possible)
| Change | Fault | Robots | Mean difference | Silent wrong before -> after | Kept |
|---|---|---|---|---|---|
| camera prior 1.0 in instead of 0.5 | cam2 | 60 | +0.030 +-0.006 | 5 -> 2 | yes |
| | none / camdrift | 60 / 60 | +0.003 +-0.003 / -0.004 +-0.005 | 0 -> 0 / 1 -> 0 | |
| launch angle and speed left out | none / camdrift / cam2 | 60 each | -0.003 +-0.004 / -0.012 +-0.006 / 0.000 +-0.006 | 0 -> 0 / 1 -> 2 / 5 -> 1 | no: they stay in, for the moved hood |
| ball spread prior 1.2 % instead of 1.5 % | all three | 60 each | 0.000 +-0.002 | same | no |
| "bend" taken out | none / gain | 60 / 60 | -0.004 +-0.003 / -0.026 +-0.010 | 0 -> 0 / 0 -> 1 | stays in; 33-72 in worst tenth 0.82 with it, 0.76 without |
| camera slope prior 1.0 | camdrift / none / wear | 45 each | +0.006 +-0.003 / -0.002 +-0.002 / -0.005 +-0.002 | 1 -> 1 / 0 / 0 | no |
| + wear prior 0.0008 a stop | wear / none / three | 45 each | -0.020 +-0.005 / 0.000 +-0.002 / +0.002 +-0.002 | 0 / 0 / 0 -> 1 | no |

## First full S1, round 8 (3900 sessions, 0 crashes)
Every fault runs on the same 300 robots, so rows aren't independent. 95 %: per row Wilson; overall by drawing robots again 0.13-1.10 % (Wilson, as if independent, 0.35-0.82).
| Fault | Silent wrong of 300 | 95 % | PASS withheld | Worst of 42-72 in, all sessions: median / worst tenth | 33-72 in | Balls median / p90 |
|---|---|---|---|---|---|---|
| none | 2 = 0.7 % | 0.2-2.4 | 5.0 % | 0.980 / 0.930 | 0.956 / 0.831 | 60 / 72 |
| belt slip 5-15 % | 1 = 0.3 % | 0.1-1.9 | 92.3 % | 0.674 / 0.107 | 0.628 / 0.104 | 32 / 56 |
| gain -4 % mid-session | 2 = 0.7 % | 0.2-2.4 | 49.0 % | 0.969 / 0.751 | 0.925 / 0.673 | 60 / 80 |
| hood 2 deg mid-session | 0 | 0-1.3 | 5.7 % | 0.979 / 0.939 | 0.955 / 0.815 | 72 / 88 |
| wear 1-4 % over 12 stops | 1 = 0.3 % | 0.1-1.9 | 27.7 % | 0.980 / 0.922 | 0.952 / 0.802 | 64 / 84 |
| odometry 1-5 in (constant or a jump) | 3 = 1.0 % | 0.3-2.9 | 4.3 % | 0.978 / 0.931 | 0.951 / 0.824 | 60 / 76 |
| camera 2 in off | 4 = 1.3 % | 0.5-3.4 | 3.7 % | 0.976 / 0.916 | 0.950 / 0.810 | 60 / 76 |
| camera drifts (slope sd 1 in per 20, 0.7 in a stop) | 2 = 0.7 % | 0.2-2.4 | 4.7 % | 0.972 / 0.916 | 0.950 / 0.812 | 60 / 80 |
| wrong labels 5-15 % | 2 = 0.7 % | 0.2-2.4 | 4.3 % | 0.979 / 0.920 | 0.949 / 0.794 | 60 / 76 |
| lost balls 20-45 % | 0 | 0-1.3 | 3.7 % | 0.979 / 0.929 | 0.955 / 0.827 | 64 / 84 |
| 3 balls loaded | 1 = 0.3 % | 0.1-1.9 | 4.7 % | 0.981 / 0.937 | 0.956 / 0.827 | 64 / 76 |
| bounce-outs 30 % | 1 = 0.3 % | 0.1-1.9 | 4.3 % | 0.976 / 0.928 | 0.964 / 0.884 | 60 / 76 |
| HIVE shape 0.1-0.5 in | 2 = 0.7 % | 0.2-2.4 | 4.3 % | 0.976 / 0.918 | 0.955 / 0.804 | 60 / 76 |
| extra, 100 each: garbage heights 10-20 % / launch numbers 2-5 % and 1-2 deg off | 0 / 0 | 0-3.7 | 6 % / 12 % | 0.978 / 0.938, 0.978 / 0.933 | 0.960 / 0.860, 0.958 / 0.831 | 64 / 84, 60 / 72 |

The 21, opened:
- **20239 (7):** its launch speed stops rising with the wheel (gain falls 20 % by 2250), so nearly nothing goes in at 43.5-45 in: best possible 24 %, table 17 %, said 40 %. The model had a gain slope but no curve; with the curve 0.91-0.95.
- **20142 (6), 20136, 20236 (gain, 1 each):** 63-72 in, table 2.5-4.5 % too fast. The fit took 0.9 in of camera height error that wasn't there: a few in/out calls near an edge pulled it, and its own risk said 0-1 %.
  That is the price of the wider camera prior (which more than halved the cam2 misses).
- **20093 (three), 20114 (cam2):** 70-72 in, 1.5-2.5 % too fast, camera error 0.5 in wrong, and few seen balls or 2.1 % ball spread. Nothing broken.
- **20124 (3):** 42 in, table 4 % too fast. In the odometry fault it is the jump: the fit took one odometry error for the whole session and let every stop pay the rest (0.76 -> 0.88 now; camera 2 in off and camera drift on this robot are still wrong).
- **20197 (slip, 1):** the belts began to slip in the last stop.
Who stops what: of the 641 withheld PASSes 635 come from `trust.belts` (launch speed against wheel speed), 6 from the check failing twice. Without a fault belts stops 14 of 300 good sessions.

## Second S1, round 9's code, new robots (seeds 30000-30299), first world, finished 2026-12-30 15:06
**15 of 3900 = 0.38 %** (Wilson 0.23-0.63 as if independent), 0 crashes. Stopped and continued twice (memory, usage limit) with the same code.
| Fault | Silent wrong of 300 | 95 % | PASS withheld | 42-72 in: median / worst tenth | 33-72 in |
|---|---|---|---|---|---|
| none | 1 = 0.3 % | 0.1-1.9 | 2.3 % | 0.983 / 0.942 | 0.962 / 0.830 |
| belt slip | **6 = 2.0 %** | 0.9-4.3 | 93.0 % | 0.772 / 0.143 | 0.708 / 0.143 |
| gain -4 % | 0 | 0-1.3 | 49.7 % | 0.974 / 0.818 | 0.922 / 0.700 |
| hood 2 deg | 1 | 0.1-1.9 | 3.0 % | 0.979 / 0.942 | 0.958 / 0.812 |
| wear | 0 | 0-1.3 | 20.0 % | 0.981 / 0.937 | 0.953 / 0.794 |
| odometry | 1 | 0.1-1.9 | 3.0 % | 0.982 / 0.942 | 0.954 / 0.801 |
| camera 2 in | 2 | 0.2-2.4 | 2.0 % | 0.976 / 0.929 | 0.955 / 0.823 |
| camera drift | 1 | 0.1-1.9 | 2.7 % | 0.980 / 0.924 | 0.949 / 0.801 |
| wrong labels | 0 | 0-1.3 | 3.0 % | 0.982 / 0.940 | 0.958 / 0.789 |
| lost balls | 1 | 0.1-1.9 | 2.0 % | 0.980 / 0.942 | 0.953 / 0.821 |
| 3 balls | 1 | 0.1-1.9 | 3.3 % | 0.981 / 0.942 | 0.954 / 0.784 |
| bounce-outs | 0 | 0-1.3 | 2.0 % | 0.980 / 0.942 | 0.969 / 0.903 |
| HIVE shape | 1 | 0.1-1.9 | 1.7 % | 0.981 / 0.933 | 0.956 / 0.814 |

All 15 opened (9 robots):
- **30260 (6):** hood 66 deg and a strong wheel: under 60 in it needs less than 1150 ticks/s, below the slowest speed the tuner knows and below the 1200 the robot can be asked for. Fixed: where the best speed is at or under 1200 the table no longer claims to cover the distance.
- **30025 (2):** hood 55 deg, steep under 50 in, camera 2 in low; table 2.5-7 % too fast, 0.798 and 0.80.
- **30129 (camera drift):** a camera error at 72 in taken for the shooter, table 2 % too fast.
- **Slip 30048, 30096, 30216:** the belts begin to slip in the very last stop (12 of 12). Nothing after it could show them.
- **Slip 30178, 30229, 30264:** 5-9 % slips spread over many stops, taken for wide ball scatter (the fit's speed spread stood at its cap of 3 %); fewer than 3 of the last 12 balls were slow, so `trust.belts` said nothing.

## Measured world (2026-12-30, from the match footage; `SHOT_WORLD=first` gives the old ranges)
Truth changed: Cd sd 0.08 -> 0.11 (0.25-0.8); lift about -0.4..+0.3 (cl0 -0.05 +-0.1 on top of the spin part); ball speed spread up to 3.0 % (was 2.2), launch angle spread up to 2.5 deg (was 1.1).
Measured on other teams' robots (88 shots, 14 clips): 2.1 deg (1.5-2.5) and 2.4 % (1.4-3.4) within a burst, wheel droop included (1.1 % of it is here already). Ours isn't measured, so the steady robots stay in the ranges.
Tuner changed: lift prior 0 +-0.25; ball spread prior 1.8 %, cap 4 %; the launch angle spread is learned from each stop's own mean (prior 1.5 deg), so a hood that moves between stops isn't taken for scatter.
Same code on the first world, 50 robots x 6 faults: 0 silent wrong (round 9's code: 2), quality the same.

**S1, seeds 30000-30299: 18 of 3900 = 0.46 %** (0.29-0.73), 0 crashes.
| Fault | Silent wrong of 300 | 95 % | PASS withheld | 42-72 in: median / worst tenth | 33-72 in |
|---|---|---|---|---|---|
| none | 0 | 0-1.3 | 11.0 % | 0.971 / 0.916 | 0.957 / 0.866 |
| belt slip | **6 = 2.0 %** | 0.9-4.3 | 94.0 % | 0.795 / 0.195 | 0.763 / 0.195 |
| gain -4 % | 0 | 0-1.3 | 59.3 % | 0.960 / 0.754 | 0.932 / 0.680 |
| hood 2 deg | 2 | 0.2-2.4 | 13.7 % | 0.970 / 0.909 | 0.951 / 0.834 |
| wear | 0 | 0-1.3 | 38.0 % | 0.969 / 0.905 | 0.953 / 0.842 |
| odometry | 1 | 0.1-1.9 | 10.0 % | 0.973 / 0.914 | 0.953 / 0.842 |
| camera 2 in | 1 | 0.1-1.9 | 10.3 % | 0.966 / 0.887 | 0.950 / 0.849 |
| camera drift | 5 = 1.7 % | 0.7-3.8 | 10.7 % | 0.969 / 0.899 | 0.950 / 0.845 |
| wrong labels | 0 | 0-1.3 | 11.0 % | 0.969 / 0.913 | 0.954 / 0.857 |
| lost balls | 1 | 0.1-1.9 | 7.0 % | 0.967 / 0.903 | 0.951 / 0.848 |
| 3 balls | 1 | 0.1-1.9 | 10.7 % | 0.971 / 0.912 | 0.953 / 0.859 |
| bounce-outs | 0 | 0-1.3 | 10.3 % | 0.972 / 0.918 | 0.969 / 0.909 |
| HIVE shape | 1 | 0.1-1.9 | 11.3 % | 0.971 / 0.905 | 0.956 / 0.839 |

The 18, opened (17 robots):
- **Slip 30034, 30147, 30168, 30249, 30264, lost 30037, hood 30078 (7):** the tuner's own risk said 10-71 %, but after its two extra stops it passed anyway. Changed after this run: risk >= 10 % then = no PASS.
  On these rows that stops 7 of 18 misses and 28 of 2990 good tables (3 of 267 without a fault).
- **Camera drift 30047, 30058, 30129, 30133, 30157 (5):** 70-72 in, table 2-4 % off; the camera's error far out is taken for the shooter's.
- **30025 (cam2, shape), hood 30067, odo 30188, three 30277:** 2-4 % off at one distance, nothing in the balls says so.
- **Slip 30096:** starts in the very last stop.
PASS withheld without a fault went from 2 to 11 %: `trust.belts` takes the wider speed spread for slipping belts (32 of the 33).

**After the risk rule, new robots (seeds 40000-40099, 13 faults x 100): 9 of 1300 = 0.69 %** (0.36-1.31), 0-1 of 100 per fault, PASS withheld without a fault 10 of 100. This is today's code.
Only 2 of the 100 robots make all 9: 40005 (8 faults) and 40094 (gain), both at 70-72 in with the fit's own risk at 0-6 %. With so few robots the real range is wide.
The rule refused about 20 sessions here; of the ones looked at one was really bad (slip 40034, 0.45), the others 0.84-0.98. It costs more than it catches on these robots, but it no longer passes a table it doubts itself.

## Row time as an unknown in `flight.together()` (2026-12-30/31, flight.py a7195797)

Made-up whole sessions (48 balls, 12 stops), old and new fit on the same balls, then the tuner on what the balls told it. Bad = table saved under 85 % of the best somewhere in 42-72 in.
- **Healthy, 200:** stopped 3 -> 0 (0-1.9 %), "I don't know yet" 30 -> 6 (3 %, 1.4-6.4). Heights the same (median .19 in, 90 % .67 in). Bad tables 4 -> 6 (two robots differ, both ways of the same luck or a loss of .3 +- .2 %).
- **11 faults x 50** (HIVE 3 and 5 % too big or small, zoom 12 %, lens k1 +-.05 and .10, frame times 3 and 7 % off): bad 14 -> 14 of 550; nobody told 5 -> 7, under "I don't know yet" 9 -> 7. Red lights lost: many (frame times 3 % slow 35 -> 0), none of them with a bad table there.
- **Weak spot, before and after:** HIVE 5 % too small, 6 -> 8 of 50 bad.
- **12 % cropping:** 2 -> 4 of 50 if the picture check weren't there.
- **Drag with the true row time, 40:** error -.008 +- .007: no bias. With the row time fitted -.022 +- .005.
- 24 balls more never cleared an "I don't know yet" (0 of 107).

## Bounces with an outcome (2026-12-31, tune.py 2414426a, fast.py `see0`-`see3`)

100 robots (50000-50099), each seen four ways, at the world's bounce rate (mean 7 % of the balls through the opening) and with about 33 %.

| | passed | saved < 85 % | worst, median / tenth | promised - real make rate | stays: true / fitted | bounce message |
|---|---|---|---|---|---|---|
| no word for a bounce (before) | 97 | 1 | .971 / .916 | +.8 % | .93 / .99 | 0 |
| FLIGHTS' errors as counted | 95 | 1 | .972 / .915 | -3.3 % | .93 / .94 | 6, all false |
| errors spread evenly | 95 | 1 | .973 / .916 | -3.1 % | .93 / .94 | 5, all false |
| all doubt and errors on the bounced balls | 97 | 2 | .971 / .917 | -.1 % | .93 / .98 | 0 |
| 33 %: before | 97 | 3 | .971 / .896 | +22 % | .67 / .98 | 0 |
| 33 %: as counted | 97 | 3 | .971 / .916 | +1.4 % | .67 / .73 | 100 |
| 33 %: evenly | 98 | 3 | .970 / .916 | +2.9 % | .67 / .74 | 99 |
| 33 %: all on the bounced | 97 | 1 | .971 / .916 | +12.6 % | .67 / .86 | 39 |

The table is as good as before; the promised make rate is what gets honest. The false messages come at a fitted share of .82-.85, true .85 or more.

## New belts rule against the old one (2026-12-31, trust.belts of 39536198, same in 0886f5f0)

Seeds 30000-30299, 19 kinds x 300 = 5700 sessions, measured world, both rules watching the same bursts. Silent wrong = saved under 80 %, not stopped.

| | new | old | no rule |
|---|---|---|---|
| no fault: PASS withheld | 4.0 % (2.3-6.9) | 12.0 % (8.8-16.2) | |
| silent wrong, all 5700 | 20 = .35 % | 14 = .25 % | |
| six kinds of slip, 1800 | 8 | 4 | 115 |
| slip 5-15 / 3-5 / 15-25 % | 1 / 1 / 0 | 1 / 0 / 0 | 21 / 1 / 6 |
| slip growing / coming and going / 5-30 % of the balls | 2 / 2 / 2 | 2 / 1 / 0 | 31 / 27 / 29 |
| gain -4 % | 1 | 0 | 3 |
| camera drift | 6 | 5 | 6 |
| hood, odometry, camera 2 in, three balls, shape | 1 each | 1 each | 1 each |
| wear, launch, labels, lost, bounce | 0 | 0 | 0 |

Six sessions are missed by the new rule only, none by the old one only.

**Bounces again with flight.py 8d7bce1f's error rates** (`see4`: 26 % not sure in bouncy bursts, 2 of 87, 3 of 233) and with 40 % not sure in every burst (`see5`), same 100 robots. Saved < 85 %: 2 and 3 (before 1); with 33 % bouncing out 2 and 2 (before 3).
Worst distance against before, in pairs: -.1 +- .1 % and +.1 +- .2 %; with 33 % +.3 +- .2 % and +.2 +- .2 %. Bounce message 4 and 6 of 100, with 33 % 98 and 93. together() is still the one counted above.

## Balls that meet a slower wheel (2026-12-31, tune.py 2414426a, seeds 50000-50099, rows in data/tuner/slow.jsonl)

tune.py takes the target for every ball. Measured wheel speed is only in the checks, as the burst's median (`WHEEL_OFF` 80, belts). Balls 2-4 of the made-up robots are 0-35 ticks/s slow on average anyway.
Bad = saved under 85 % of the best in 42-72 in.

| | bad of 100 (95 %) | worst distance, median / tenth | in pairs against "usual" | belts red |
|---|---|---|---|---|
| usual | 3 (1-8) | .973 / .918 | | 2 |
| balls 2-4 50 slow, tuning and matches | 2 (1-7) | .968 / .904 | -.7 +- .5 % | 3 |
| balls 2-4 50 slow, only while tuning | **39 (30-49)** | .863 / .658 | -12.6 +- 1.1 % | 3 |
| one ball 30 slow, every second burst, only tuning | 3 (1-8) | .965 / .891 | -1.1 +- .4 % | 3 |
| 60 slow | 6 (3-12) | .946 / .865 | -2.8 +- .6 % | 4 |
| 100 slow | 13 (8-21) | .926 / .734 | -7.2 +- 1.0 % | 19 |
| 100 slow, one burst in ten | 3 (1-8) | .968 / .907 | -1.0 +- .4 % | 5 |
| 60 slow, every burst | 18 (12-27) | .924 / .790 | -5.8 +- .8 % | 4 |
| 100 slow, every burst | 25 (18-34) | .838 / .585 | -17.2 +- 1.4 % | 40 |

The hint about speed spread shows in 42 of 100 usual sessions too, so it is no warning. Not modelled: the median of the measured speeds moving with the dip, the battery check.
Next version: per ball the robot's contact speed against the target; a ball far below what its place in the burst usually has is left out, and the session's usual dip is compared with the matches' logs.

**Measured on the robot** (RobotLog 20280629-185540, two-motor wheel, gate waiting for the dip, `flywheel.contact_error` per contact, presses 12-14 left out: wheel over target): balls 2-4 mean -18, median -12, sd 23, 3 of 18 at -60 to -67; ball 1 -14 to +16.
One run with a dead left intake motor and worn belts (evolution/flywheel.md F49, F50), so probably too kind. No match log with this wheel yet. -40 / -30 for ball 2 (F46) is the old wheel.

## EVALUATION's S1 on the frozen version (2026-12-31, seeds 0-299, 15 cases, data/eval/sim/s1_a7832128.jsonl)

**46 of 4500 = 1.02 %: the 1 % limit is NOT met** (0.77-1.36 counting sessions; 0.5-1.7 drawing whole robots, since 19 robots make all 46 and 148, 78, 210 make 21). My 14 S1 cases on seeds 30000-30299 with the same belts rule: 13 of 4200 = 0.31 % (0.14-0.52 by robots). Same code, other robots: the luck of the 300 drawn is large.
Read from the rows, nothing run:

| passed after | seeds 0-299 | seeds 30000-30299 |
|---|---|---|
| 1-2 checks | 19 of 2967 = 0.6 % | 8 of 2957 = 0.3 % |
| 3 or 4 checks | 27 of 758 = 3.6 % | 5 of 487 = 1.0 % |

A third check comes after a failed one (p < .02) or because the table still moved more than 1 % (3 % close in) between checks. `decide()` then passes at `tries >= 3` whether or not it still moves. Most of the bad ones after three checks (23 of 27) never failed a check.
Next version, not tested: three checks or more, or an own risk of 5 % and up = saved with "test it first". On seeds 0-299 the first alone would have warned in 27 of the 46, at the price of the sentence in 20 % of all passed sessions.
