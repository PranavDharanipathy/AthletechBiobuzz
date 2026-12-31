# Rounds of search, fit and outcome (owner E, 2026-12-30)

One thing changed at a time. World = `tests/flightworld.py` (own physics: knuckle force, dying spin, balls that differ, walls that throw back), evidence made from it.
33 in stop + 45, 45, 54, 54, 66, 72, both sides. "marks" = frames before the opening in which the ball left something.

## F1 search
| Round | Seen | Cause | Change | Before -> after |
|---|---|---|---|---|
| 1 | threshold 8 of the design | with half the frames empty a real ball sums to 5-10 | need 4, ghosts watched | 87.1 -> 91 % found |
| 2 | "at least half the possible frames" | contradicts F1 itself: at 50 % missed a third of the balls fail it | 3 hits; the sum decides | -> 93.8 % |
| 3 | ghosts from stray peaks 5-8 px off the path | a peak anywhere in the gate counted in full | each mark costs its distance (px, stamp jitter) | ghosts .036 -> .005 a burst |
| 4 | 33 in: only 6 frames in the air | nothing to sum | .05 s behind the opening counts too, for the search only | weak evidence 97.6 % |
| 5 | 1.5 s a burst | big dilations | cascade, only the changed cells | .6 s median |
| 6 | balls lost after the fit's prior got tight | the search used the same prior | the search has its own, looser: 2 in, 2 deg | .971 -> .987 of balls with 4+ marks |
| 7 | N4: 17 ghosts in 357 bursts of real footage without a shot | a few strong marks of OTHER flying balls line up (3 of 17 frames, 4 of 15); the same marks gave a second path 10 ms later | strong marks in under 36 % of the frames = no ball (40 % took two real 4-mark balls of 118 in F1 and no further strong ghost); a twin within 60 ms must be clear on its own | 17 -> 5 on the same stretches |

Round 7 was made from the dev ghosts of gate N4, so N4 on dev doesn't test it. Rendered balls never had under 5 of 9 frames, real shots graded A or B never under 5 of 12.

210 bursts (840 balls) a row, guess 15 % off, 10 false a frame, walking clump, code after round 5:
| Evidence | gap | found | ghosts a burst | limit |
|---|---|---|---|---|
| half the frames undecided (under the net's threshold, L -1...2) | .1-.9 s | 97.5 % | .005 | 97 % met |
| same | .10 s | 96.9 % | .005 | 90 % met |
| half the frames EMPTY | .1-.9 s | **92.7 %** | .005 | **97 % NOT met** |
| same | .10 s | 90.7 % | .005 | 90 % met |

Why the third fails: 41 of the 840 balls left 0-2 marks, 57 left 3. With 4 or more marks 736 of 742 are found. At 33 in it is 60 %, at 45-72 in 98.2 %.
Three marks among ten false ones a frame can't be told from noise; no threshold brings them back without ghosts.

## F2 fit
- Claimed error was 1.4-1.7 x the real one. Cause (one prior at a time): robot place 1.5-2 in and aim 2 deg were wider than what the robot guarantees (gate 1.5 deg) and the tuner assumes (1 in). Now 1 in, 1.5 deg.
  With odometry really 2.5 in off the claim is .9 x the real error: still inside .7-1.4.
- `together()`: 7 s -> 1 s by taking each ball's own six numbers out before solving; same numbers to the last digit.
- Evidence and its maps held each other in memory (350 MB a burst, found by L): the maps no longer know the evidence.

## F3 outcome
| Round | Wrong | Cause | Change |
|---|---|---|---|
| 1 | 16 % | "comes back out" and "falls from the rim" were one story | four stories |
| 2 | 5 % | the falling path was never pulled onto its marks | fitted, then judged |
| 3 | 2.5-5 % | balls that dance on the lip and drop in | the new path is followed: share of equally good paths that get in |
| 4 | 1.6 % | "came back out" let balls pass through the back wall | only through the opening |
| 5 | 1-2 % | the "rim" path began 6 in away from the rim for free | it pays for that |
| 6 | - | a path seen beyond the walls still counted as held; one best path decided where a camera in the shot's plane can't see depth | two stories, each with its own frames, over all paths that fit as well |
| 7 | 1 %, sure 85 -> 96 % | paths were ranked by "it left" only: a ball that bounced and stayed inside was never fitted. Half of all "?" | ranked by left or held, whichever is better |
| 8 | 1.4 % of 429, sure 89 % (fresh seeds 17000-17119) | "in" from nearly no evidence | the best story needs a sum of 2; a grade X flight answers "?" |

Tried and dropped: finer turn times (6 wrong instead of 5 on the same balls), watching .6 s instead of .4 (no gain).
Near an edge (within 2 in) "2 % wrong AND 80 % sure" is not reached: on 96 balls 2.7 % and 77 % with the floor of 2, 5.9 % and 89 % without it.
The world almost never throws a ball back out (3 of about 2600), so "bounced" is hardly tested.
"Grade X answers ?" was chosen after seeing the dev clips (X: 0 of 3 right, A and B: 16 of 16), so dev doesn't test it.

## Pictures (net a1_s0, pose from the picture by hive.solve)
| Set | Found | Outcome | Height |
|---|---|---|---|
| rendered bursts replayed from disk, 10 rooms, speed guess 0-12 % off | 64 of 64, 0 ghosts | 64 of 64 (50 in, 14 misses) | 42-72 in, 56 balls: median .16, 90 % .57 in, claimed/real 1.28 |
| same, after together() (rooms with 2+ bursts) | 40 | - | 42-72 in, 32 balls: median .12, 90 % .49 in, claimed/real 1.50 (limit 1.4) |
| real app, final code, garage 23, 45 / 66 / 36 / 54 in | 16 of 16 | 16 of 16 (all in) | all within .4 in |
| real hold clips, one look 12-30 12:4x (logged) | 55 of 56 | 37 of 51 sure, 34 right | the two height measurements differ by .17 in (median) |

Hold misses of the outcome: a rim hit that went in (kmB), a flight with a height of -9 +-4 (A7Wx, grade B), a ball labelled "touched and came out" called out (SN1G).
Light test: 40 of 40 in all 12 rooms where the pose worked, 30-40 s on the busy PC. One room darkened to 100, 20, 8, 4 lux: 20 of 20 each, and 4 of 4 real ones found each. It has never yet had a reason to say red.

## Lift and scatter from real footage (12-30 15:19)
88 shots of 14 clips (other teams' robots; 41 shots of 6 hold clips agree): lift -.13 +-.08, clip to clip .27 (hold -.15 +-.07); Cd .44 +-.11; balls of a burst 2.1 deg (1.5-2.5) and 2.4 % (1.4-3.4).
`flight.py`: CL .17 -> -.13, its sd .15 -> .28, a ball's own angle 1 -> 2.1 deg. `flightworld.py`: lift -.05 to .3 -> -.6 to .35, angle scatter .8 -> 2.1 deg.
| Real flights, last fifth foretold | Balls | old: median, mean in | new | new - old, mean (95 %, clips drawn again) |
|---|---|---|---|---|
| from the first 60 %, model clips | 87 | .45, .54 | .40, .50 | -.037 (-.117..+.020) |
| from the first 60 %, hold clips | 38 | .43, .73 | .39, .64 | -.094 (-.212..-.022) |
| from the first 40 %, model clips | 87 | 1.27, 1.46 | 1.26, 1.40 | -.057 (-.152..+.051) |
| from the first 40 %, hold clips | 35 | 1.10, 1.51 | 1.28, 1.63 | **+.124 (+.015..+.217): worse** |

| New flightworld, same balls | old flight.py | new |
|---|---|---|
| height, 60 bursts: median / 90 % in; error against its claim (rms) | .231 / .689; 1.17 | .173 / .494; .87 |
| half the frames undecided, 480 balls found | 446 = 92.9 % | 461 = 96.0 % (limit 97 %: NOT met) |
| half the frames empty, 240 balls: all, with 4+ marks | 202, 191 of 202 | 214, 201 of 208 |
| the same, 480 fresh balls | 414, 389 of 404 | 416, 396 of 409: no gain |
A wider angle in search.py's second look (1.5 -> 2.1 deg) found the same 461: left out.

**Open, made worse by this change:** laptop behind the robot along the shot line (`test_the_balls_are_not_their_own_noise`, fails now). 24 bursts, all 96 balls found either way: 3 ghosts with the old
`flight.py`, 11 with the new one. In the bursts opened they scored 4-10, real balls 30 and more. Search with a lift sd of .15 or .10: 10 ghosts; with the old lift +.17 but the new sd: 7 (and still 461 found); lift 0: 10. Not solved.
In the side view: 1 ghost in 120 bursts, old 0.

## 2026-12-30 afternoon: glare, warm, the null, ghosts along the shot line

On my own rendered bursts (seeds 40000-40079, 41000-41007, each in ordinary light and its twin in glare or warm) and on flightworld. `light-test` and `hold` not opened.

| found | cause | fix | before -> after |
|---|---|---|---|
| whole burst lost, null 66-80 (EVALUATION) | the backwards run fits the burst's own balls; what does it in burst 53 isn't proven | null(): clear balls taken out, also behind the opening (chase); never asks more than CLEARLY = 20 | made-up scenes with old null > 25: no clear ball lost. Burst 53 itself: EVALUATION judges |
| ghosts with the laptop behind the robot, on the shot line | marks of balls that rattle in the CELL lie on the flight paths (9 of 11 traced) | afterlife(): a weak find must stand without the marks clearly stronger balls leave behind the opening | same 60 fresh bursts: 22 (old prior) -> 2 |
| a path where nobody shoots (1 in 240) | 3 stray marks in 7 pictures | a find of 3 marks needs at most 6 pictures | gone; costs 9 of 720 balls in the harshest worlds |
| 8 of 9 lost glare balls | flare: the net sees the ball in 0 and 9 % of the pictures | none here: the light test goes red (0/40, 27/40; twins 40/40) | - |
| painted balls too easy in flare | stray light lies over a ball too | paint.veil(), only with a burnt light in the picture | seen .71 painted / .62 rendered, was 1.00 |

- Lift prior 0 +- .25 (was .17 +- .15), ball angle 2.1 deg: heights and claimed errors on rendered bursts unchanged.
- SILENCE (nothing seen any more = in) is OFF. With it 0 of 34 misses called in, 95 % limit 8.4 %. It needs 150 misses.
- NOT met: F1 half undecided .921 (limit .97). The old prior gives .929 since the world has the measured lift and angle spread.
- Bench bug: until 15:55 f2.py's COPY had no effect (rehearse/world.py put the repo first); numbers from before are the repo's.

## 2026-12-30/31: balls that bounce back out, installed 12-31 (flight.py a7195797, search.py 790bd3c7)

My own bounce-heavy bursts (seeds 42000-44060, net g3_s0, normal / warm / glare). `light-test` and `hold` not opened.

| found | cause | fix |
|---|---|---|
| bounced balls called in | they leave .20-.51 s after the crossing, anywhere on the opening; the rule allowed a turn up to .15 s and watched .40 s | leavers(): every ball that leaves the CELL is a track of its own, once per burst; watched .80 s |
| a neighbour's way out booked to the wrong ball | every ball was judged alone | who(): each track to one ball at most, all ways to share them out weighted by time and place |
| exits straight down or by a side wall missed | "seen clear" counted only in front of the opening | outside the walls anywhere |
| balls that stayed "not sure" (test_in_or_out 73 %) | silence of a resting ball counted against it for .8 s; stray tracks of 4-5 marks | silence counts for .4 s only; a track needs 13 points and 6 marks |

| set | rule | misses called in | wrong among sure (limit 2 %) | sure |
|---|---|---|---|---|
| check 1, 75 bursts | old | 33 of 223 | 15.2 % | 94 % |
| check 1 | new, before the last two fixes | 0 of 223 | 1.3 % | 79 % |
| check 2, 60 bursts | installed | 1 of 175 = 0.6 % | **2.6 % (5 of 192): NOT met** | 80 % |
| ordinary, 176 bursts | installed | 0 of 34 | 0.2 % | 94 % |

- bounced now comes with p (it had been through the opening) when it is 90 % sure; None before, so the tuner sees bounces for the first time. Not tried in a whole session.
- together(): the camera's row time is one more shared unknown (TUNER's patch), prior = cal.row_sd.
- SILENCE off: on it gave fewer sure answers (75 for 79 %) and one more miss called in on check 1.
- NOT met: F1 half undecided .921 (limit .97).
- 16 balls of seeds 42000-42107 fall through a CELL wall in the old balls.py; repaired by RENDER 12-30 17:54, checks 1 and 2 use the repaired one.

## 2026-12-31: "not sure" when another ball could have come out. Installed (flight.py 8d7bce1f) as the better of two that fail the limit

8d7bce1f, developed on checks 1 and 2. Check 3: 80 fresh bursts (seeds 45000-45079), opened once.

| check 3, 233 misses, 87 that stayed | misses called in (limit 2 %) | wrong among sure (limit 2 %) | sure |
|---|---|---|---|
| before, a7195797 | 3 = 1.3 % | **8 of 243 = 3.3 %: NOT met** | 76 % |
| installed, 8d7bce1f | 3 = 1.3 % | **2.1 % (5 of 237): NOT met** | 74 % |

- The condition was "only if it passes". It did not pass. The lead changed the condition openly: its 5 errors are 5 of the 8 of a7195797, none new. The limit is not moved.
- What it changes: a way out has to begin on the opening (balls coming up from the floor were taken for exits); thin tracks may be nobody's; a rim ball beside another one's way out has to be 90 % sure of it.
- Ordinary bursts (695 balls): 0 wrong, 94 % sure (a7195797: 1 wrong, 94 %). test_in_or_out passes.
- a7195797 over its two fresh sets (checks 2 and 3): 13 of 435 = 3.0 % wrong among sure, 4 of 408 misses called in.
