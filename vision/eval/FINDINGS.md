# Findings (owner L). Newest on top. Each: owner, what, cause by experiment, case to reproduce. Numbers of the gates: `python -m eval.gate`

## 22 · TUNER (tune.py `decide`) · S1 1.02 % silent wrong tables, limit 1 % · 12-31 06:25 · OPEN, for the next version
- **Seen:** 46 of 4500 fast sessions on the frozen tuner (300 robots x 15 cases) save a table under .80 of the best. "lost" 7 of 300, over its own 2 %. The older 0 of 1152 was older code.
- **Whose:** 19 robots make all 46, seeds 148, 78, 210 nearly half. Drawing whole robots: .5 to 1.7 %. TUNER's own 300 robots: 13 of 4200, .14 to .52 %. Neither settles it alone.
- **Where it shows:** passed after 1-2 check rounds .6 % bad (19 of 2967), after 3 or more 3.6 % (27 of 758); without the three robots .4 against 1.9 %. The third round passes even if the table still moves (TUNER, read in the code).
- **Idea, not tested:** "TEST IT FIRST" also after 3 rounds: would have warned in 27 of the 46, and in 20 % of all passed sessions.
- **Reproduce:** data/eval/sim/s1_a7832128.jsonl, seed 148 without a fault: .763 at 58.5 in

## 21 · EVALUATION (rehearse/robot.py) · no ball of the simulated robot ever leaves slow · 12-31 04:55 · OPEN, for the next version
- **Seen:** practice garage 13: 60 of 60 balls within 8 ticks/s of the target, the made-up feed gate waits until the wheel is back.
- **Measured (TUNER), logs/RobotLog/20280629-185540, two-motor wheel, gate waiting for the dip:** balls 2-4 on average 18 under the target (median 12, sd 23), 3 of 18 60-67 under, in half of the presses; ball 1 -14 to +16. One run, 6 presses, worn belts, one intake motor without current; with both I'd expect slower balls. Not the old one-motor wheel (F46).
- **Wanted:** a mixture, most later balls -5 +- 12, about one in six -60 to -67.
- **Until then** clean sessions say nothing about a sag that differs between tuning and matches (TUNER: 39 of 100 tables spoiled without a warning).

## 20 · APP (words) · two sentences that point the wrong way · 12-31 04:45 · OPEN, for the next version
- Sagging wheel (garage 25, burst 3): the gate let 1 ball out, the page says "3 NOT SEEN ... Keep people out of the way". They were never shot; the robot's contacts tell.
- Page "Farther by 2 in. I want 42 in" (right), hub at the same moment "REFUSED: speed 0 is outside 1200-2250" (glare 10, 181 s, 42.5 in away): who reads only the hub doesn't know to move.
- OpMode restarted while shooting (garage 32, first freeze): "The cable came out".
- CELL tips during the burst (garage 31, burst 1): "The laptop doesn't see the HIVE". It tipped.

## 19 · APP (app.py `shoot_words`), robot (CameraBurst.java `line`) · both screens say wait, for ever · 12-31 03:08 · FIXED 03:23
- **Seen:** counting seed 3, 75.015 in away at the 72 in stop: page "LOAD 4, then wait", hub "STOP the robot".
- **Cause:** both take 4 in either side of the stop, the robot also wants 30 to 75 in.
- **After:** parked at 75.40 and at 29.93 in: both screens "3 closer" / "3 farther", ready again 4.4 and 4.5 s later (fault `parks_edge`).

## 18 · FLIGHTS (flight.py `outcome`) · misses called "in" 3.4 %, limit 2 % · 12-31 02:25 · OPEN, for the next version
- **Seen:** 8 of 235 true misses (warm, glare and their twins), five different throws. In the frozen version, known.
- **When they really left the CELL (drawn truth, s after the crossing):** warm-07 .48, warm-12 .81, glare-clip-1-21 1.05, glare-mirror-3-08-plain later than 1.50. The program watches .8 s: too short for three.
- **Not time:** glare-backlight-3-34 passes 1.6 in under the lip, hits the floor at .4 s, bounces to 19 in, in plain view, and is "in" in both lights. warm-07 is out inside the watch and still missed.

## 17 · POSE (hive.py `tip`), APP (app.py `tip`) · a tipped CELL isn't seen, the page asks for the tip for ever · 12-31 01:07 · FIXED 01:52
- **Seen:** room 22 stood between bursts 2 and 3. The live look missed 37 of 197 sealed rooms; never read the wrong way round.
- **Cause:** from the camera the tipped CELL's ribs are hard to see (.19 against .10 for the wrong end, limit .25; a good room .61). APP's page then looped with the clicks of the upright HIVE.
- **After:** `hangs()` sees 194 of 197, 0 of 985 people in front taken for a tip; "It's empty" as a way out.

## 16 · POSE (hive.py `solve`, `_verdict`) · a wrong pose is accepted, every height 2.9 in too high with grade A · 12-30 23:58 · FIXED 12-31 01:40 (hive 55d7cbcc and fixed corner clicks). 200 sealed rooms: no gross wrong pose; room 22 as a whole session: table .98 of best
- **Seen:** practice garage seed 22, burst 1: heights +2.8 to +3.0 in, claimed sd .5 to .64. A hall with red seats behind the HIVE. Same pose from 8aeae4dd and 4008fe10.
- **Cause:** the blind search ends in a wrong place, RED rims 17 px left, 28 px low, 44 at most. Passed with support .395 + bars .04 = .44 (limit .40), margin .18; foot bar 0 17.5 px and leg 5 27 px off, outvoted 3 to 2.

| one thing changed | ok | rims off, mean x / y, most | total |
|---|---|---|---|
| nothing | yes | -17 / +28, 44 px | .44 |
| right lens given | yes | -9 / +15, 24 px | .56 |
| 4 corners clicked | yes | 0 / +1.5, 4 px | .61 |

- **Not proven:** that the red seats pull the fit.
- **Reproduce:** `hive.solve` on `pose_001` of data/eval/matrix/sessions/garage-own-person_in_front-22-*; picture data/eval/why/s22_pose.jpg

## 15 · nobody · "the shooter spreads that much", 27 in, on practice warm seed 11 · 12-30 23:11 · NO FAULT
- **Seen:** a B-graded burst 27 in apart at 32 in. A mismeasured sure ball was feared.
- **Checked:** robot and physics replayed from the recorded want.jsonl; 2143 of 2143 state lines identical. True heights .66, -2.78, -1.81, 23.57 in; program -.22, -3.18, -2.77, 23.88. 16 of 16 outcomes right.
- **Also:** garage seed 13 the same way (4661 lines identical): 36 of 36 outcomes right in 9 measured bursts, but nearly all heights at the 36 and 45 in stops are .2 to 1.1 in too high: shared, so pose, not noise. Cause not looked for.

## 14 · EVALUATION (rehearse/world.py) · the still pictures between bursts were identical, noise and all · 12-30 18:26 · FIXED
- **Effect:** the poses of one stop shared one noise, so sessions recorded before 18:26 (also finding 13) may exaggerate the pose wobble. Now 16 still pictures, each with its own noise.

## 13 · POSE (hive.py `refine`) · good bursts thrown away because the fit wobbles · 12-30 17:56 · FIXED 12-31. The same room on the frozen final files: 15 of 15 bursts counted
- **Seen:** practice session garage seed 13 (dim, grainy, blue HIVE hidden): bursts 3 and 4 refused, "The HIVE is not where it was". The HIVE hung still.
- **Cause:** the fresh fit is .312 / .311 in from the stored one, limit .300 (`_far` against MAX_HALVES). The pictures: slid .01 in, .98 alike. Bursts 1 and 2: .000-.028.
- **Reproduce:** data/eval/matrix/sessions/garage-own-none-13-1798674002, `hive._refine` on the last 8 pictures of burst 3; picture data/eval/why/b13.jpg

## 12 · FLIGHTS (flight.py `together`), APP (trust.py `odd_air`) · unknown row time looks like drag and stops a healthy session · 12-30 17:40 · FIXED 12-31 (row time in the fit, flight 8d7bce1f). Session with 30 ms: no false alarm, table .97 of best
- **Seen:** practice session garage seed 10, measured world: 6 good bursts, then red for good, "My ruler is off: the balls fly in a way POLLEN can't". Drag .764 +- .068, limit .62; true drag .547.
- **Cause (the same pictures fitted again, only the row time changed; true 13.2 ms, assumed 20 +- 6):**

| row time | drag | lift | heights |
|---|---|---|---|
| 13.2 ms | .664 | .001 | within .1 in of the others |
| 20 ms | .760 | -.052 | |
| 26 ms | .850 | -.098 | within .1 in |

- **So** the heights and the table are right, but the check doesn't know that 6 ms of row time are worth .085 of drag. Wanted: that part in `cd_sd` and `cl_sd`.
- **Still unknown:** even with the true row time the drag is 1.7 sd high.
- **Reproduce:** data/eval/matrix/sessions/garage-own-none-10-*, the newest

## 11 · EVALUATION (rehearse/world.py) · the simulated person tips the HIVE again and again · 12-30 17:09 · FIXED
- **Seen:** practice session garage seed 10 hung after burst 3. **Cause:** my person obeyed "TIP THE HIVE BACK" while the HIVE was already swinging back. Not the program. New test: tests/test_world.py `Person`.

## 10 · FLIGHTS (search.py `null`), APP (worker.py line 408) · the burst's own balls count as noise, the whole burst is lost · 12-30 15:05 · FIXED (search 790bd3c7), confirmed on glare-backlight-3-53
- **Seen:** "I saw none of the 4 balls" on light-test glare-backlight-3-53 and glare-clip-1-21, in glare and in the ordinary-light twin alike: not the light.
- **Cause:** the noise is measured on the same pictures run backwards, with the balls in them. Null 66.5 and 40.7, so need = 1.5 x null = 100 and 61: no ball reaches that.
- **How often:** 4 of the first 46 light-test bursts (2 scenes with their twins). In the 60 normal bursts none was lost so; largest null between 10 and 30.
- **Not proven:** which backwards mark sits on which template.
- **Reproduce:** data/eval/sim/film_light-test_d4570b87.jsonl, field `null`; pictures in data/render/light-test/<name>

## 9 · POSE (hive.py), CAMERA · dark garage against a bright window: no pose, exact clicks refused · 12-30 15:00 · OPEN
- **Seen:** burst 843 of the normal set, all 4 missing balls of that gate. "Too little of the HIVE is seen"; 4 corners + 2 feet exactly right: refused (support 0); 5 px off: accepted in one draw, refused in another.
- **Picture:** data/eval/why/n843.jpg. Two of the clicked corners are 2 px apart there.
- **Stays in the set:** it is a backlight scene drawn by the kind `window`, but the set isn't changed after its result is known.

## 8 · APP (app.py `lens`, trust.py `camera`) · false "Windows is cropping the picture" ends a healthy session · 12-30 12:53 · FIXED 12:57 by APP (limit from both poses' own uncertainty, second look, clears by itself); new run started 12:58
- **Seen:** first whole session with the real net in the full world. Burst 1: 4 of 4 found, heights 6.4 / 8.1 / 9.2 / 3.6 in against true 6.1 / 8.1 / 9.1 / 3.5, all "in", right. Then the red HIVE is tipped empty, the next pose job runs, the light goes red and stays red.
- **Cause:** the newest pose's focal length is compared with the learned one, over 3 % = cropping. Two good poses differ by more.

| | focal length | off the truth (1386) |
|---|---|---|
| pose 1, HIVE at rest; the learned lens comes from it alone and claims 1.7 % | 1419 | +2.4 % |
| pose 4, HIVE tipped, CELL 2.3 px off the truth | 1364 | -1.6 % |
| pose 4 again with the learned lens as prior (the one thing changed) | 1396 | +0.8 % |

- **It never clears:** the number changes only with a new pose, and none is asked for while the light is red.
- **Reproduce:** session data/eval/matrix/sessions/garage-own-none-1-1798655272: `worker.follow(hive, pictures of pose_004, pose 1)`

## 7 · FLIGHTS (flight.py line 146), APP (worker.py) · evidence of every burst stays in memory · 12-30 12:38 · OPEN
- **Seen by FLIGHTS:** my gate N4 held 22 GB at 12:00 and starved the other jobs. Many "out of memory" ends of my own runs today were at least partly this.
- **Cause (read, not measured in the worker):** `ev.maps = Maps(ev)` and `Maps.ev = ev` hold each other, so only Python's cycle collector frees them. It counts objects, not megabytes, and comes late.
- **Why it matters:** worker.py makes 2-3 of them a burst, about 350 MB each (computed: 240 pictures, box 1280 x 1080), and never collects.
- **Wanted:** no reference back from Maps to the evidence. My gates call `gc.collect()` now.

## 6 · POSE (hive.py `_advise`) · dark sodium room: right to refuse, wrong reason · 12-30 12:36 · FIXED 12:50 by the owner (grain is measured now), not confirmed by a new run yet
- **Seen (first S2 room with the real net that the app ended itself):** sodium, seed 5: "Too little of the HIVE is seen. The picture is washed out: turn the laptop away from the light behind the HIVE."
- **The picture:** nearly dark, very noisy, red and blue ribs the same orange (data/eval/why/sodium5.jpg).
- **Cause:** "washed out" = the darkest 5 % of the shrunk picture over 95. Here 109, because noise lifts the black curtain. Half the light: refused as well, without that sentence. Grey balance: refused as well.
- **What works there:** 4 clicks ask for feet; 4 clicks + 2 feet 5 px off: ok, CELL .20 in off the truth.
- **Counts as:** S2 room failed (no true reason).
- **Reproduce:** `python -m rehearse.matrix one sodium none 5`; session folder data/eval/matrix/sessions/sodium-own-none-5-1798655307

## 5 · FLIGHTS (search.py NEED) · need 4 finds flights on real footage where nobody shoots · 12-30 12:28 · FIXED 12:37 by FLIGHTS, but on the same pictures
- **Seen (gate N4, net a1_s0, search code 8ea1cb6a, 357 of 399 bursts, 26 min):** the real net on 4.4 s stretches of dev clips without a labelled shot, 3 made-up laptop and robot spots each, first burst (wide bank).

| need | ghosts | a burst (limit .02) | a minute (limit .2) |
|---|---|---|---|
| 4 | 17 in 11 bursts | .048 | .66 |
| 8 | 4 in 3 bursts | .011 | .15 |

- **Looked at all 11 bursts:** no real throw along any path. Many POLLEN move at once: out of a tipped CELL, rolling, carried by robots. Mostly match videos, so harder than one robot practising.
- **The noise measure doesn't warn:** the same pictures run backwards gave 0 in 9 of the 11.
- **Scores:** ghosts 4.0-11.0, real shots 85-106 (5 shots of 0fcxhiDK4ik, launch known). Three ghosts of 10-11 appear with need 4 only: the second look finds them round a first ghost of 4-8 or of the same burst.
- **After the fix** (few strong marks on a mostly empty path is no ball; a second ball within 60 ms has to be clear by itself): need 4 gives 4 ghosts in 399 bursts, .010 a burst, .14 a minute: N4 passes. The rule was made from these ghosts, so this pass is not an independent proof.
- **Before it** neither 4 nor 8 passed both F1 and N4. (My message to FLIGHTS said null 0 in 8 of 11 and real scores up to 112: this here is right.)
- **Reproduce:** `python -m eval.gate N4 --net data/eval/nets/a1_s0_5571ee56`; pictures data/eval/why/ghosts_0.jpg, ghosts_1.jpg

## 4 · APP (worker.py line 30) · balls lost in F1: the program asks for twice the evidence the search was set to · 12-30 11:35 · FIXED 11:36 by APP (one NEED, 4)
- **Seen:** gate F1 fails in every row (.71-.76 found on the evidence of DESIGN, .95 on clear evidence, limits .90-.97). Losses are almost all at 33 and 36 in, balls with under 6 marks.
- **Cause (one thing changed, the same 60 bursts = 240 balls, everything else as the program does it):** `worker.py` has `NEED = 8.0` and hands it to `search.find`, whose own `NEED` is 4.0 (FLIGHTS, flight_rounds.md round 1).

| Evidence | need 8 (as it is) | need 4 |
|---|---|---|
| balls .10-.9 s apart, half the marks missing | 171/240 = .71, 0 ghosts | 200/240 = .83, 0 ghosts |
| clear, 15 % missing, 3 false a frame | 230/240 = .958, 0 ghosts | 240/240 = 1.000, 0 ghosts |

- **What it doesn't explain:** with need 4 the hard row is still under its .90. The rest has too few marks (3 or fewer), as FLIGHTS found. The noise measured on the frames before the burst never lifted `need` in need 8 runs, once (to 5.5) in need 4 runs.
- **Changed by APP 11:35** (worker takes search.NEED). **But see finding 5:** on real footage need 4 makes too many ghosts.
- **Reproduce:** `sim.many(name, {**sim.F1[name], 'floor': 4.}, 60)` against `'floor': 8.`

## 3 · F (tune.py) · silent wrongs of S1, opened one by one · 12-30 05:43 · OPEN
S1 so far: 1214 sessions, tuner code 051e5bf0, 11 silent wrong = 0.9 % (all faults; limit 1 %). `gain` 3 of 82 and `slip` 2 of 82 are over their 2 %. Same robot without its fault: 8 of the 11 are fine there (worst .95-.99).
- **a) A check that failed doesn't count when the tuner then thinks the shooter changed, so it checks again until one passes (3 of 11).** Robot 50010 with `gain`: check p = .11 / .0001 / 3e-11 / .23 -> PASS after 112 balls, table .64 of the
  best at 49.5 in. The same robot with `camdrift` (4 checks) and `garbage` (3 checks) too. Its twin without a fault was rightly withheld.
  Cause in the code: `judge()` calls `decide()` only `if not self.changed()`, so `fails` stays 0. DESIGN 7: "Second FAIL: old table stays". Every pass on a 3rd or later check: 80, silent wrong 3; on the 1st or 2nd: 973, silent wrong 8.
- **b) The shooter changes while it is being checked (3 of 11: seeds 50042, 50046 `gain`, 50045 `slip`).** The fault starts at burst 11 or 12 of 12; 4-8 balls can't show 4 %, and the damage sits at 66-72 in, where no check distance is
  (40.5 / 51 / 61.5). Partly a limit of 12 balls, not a bug. Worth trying: one check stop at 69 in, or a ratio of launch to wheel speed over the check balls against the learning ones.
- **c) 5 of 11 are single cases at .73-.80** (50047 slip, 50051 and 50064 cam2, 50064 lost, 50079 bounce; the last robot reaches only .83 without a fault). One check each, all p > .2. No common cause found yet: unknown.
- **Reproduce:** `fast.session(50010, 'gain', keep=True)` with tuner code 051e5bf0. The code of 05:41 (a3bf7437) passes that robot with .92 after one check, but the line that skips `decide()` is still there. S1 runs again on it.

## 2 · D (hive.py) · the HIVE finder crashes on every picture · 12-30 05:22 · FIXED 05:24 by the owner (`kernel/load.py`: the source's hash is in the dll's name; the dll was built again)
- **Seen:** first whole session of the real app in the full world never got a pose: `OSError: access violation reading ...` in `rim_search`, again on every try.
- **Cause (one thing changed):** `kernel/rim.c` is from 05:20, `kernel/rim.dll` from 04:50. `_lib()` compiles only when NO dll is there, so new Python calls an old kernel with other arguments.
  Same 8 pictures: shipped dll = crash; today's `rim.c` built into a scratch folder = pose ok, support .66, rms .75, margin .43, feet 2.0 px.
- **Why it matters after today too:** any update of `rim.c` on a laptop that already has a dll does this. `flight.dll` and the tuner's `aim.dll` need the same look (`aim-<hash>.dll` already does it right).
- **Fix that would hold:** the source's hash in the dll's name, or in a file beside it.
- **Reproduce:** `python -m rehearse.world 1 garage` with a dll older than `rim.c`.

## 1 · C (net.py), A (app) · another net without a word · 12-30 04:54 · OPEN
- **Seen:** in `vision/.venv` neither DirectML nor CUDA starts, and `Eyes` goes to the CPU, which is ANOTHER net (int8; the card says p differs by up to .39 and places by 1.7 px from the full net).
- **Cause:** `Eyes.next()` takes the next device and the file that belongs to it. That is as designed, but nothing outside learns which net made a number. `rank()` hides the reason (`except Exception: inf`).
- **Effect:** my first N1 / N2 rows were int8 on the CPU and I took them for fp16. They are thrown away; the gate now names file, precision and device and stops when a device doesn't start.
- **Wanted:** `Eyes.device` and the file's hash in the session's log and on the page; a note when the first choice failed, with the reason.
- The training venv needs `import torch` before onnxruntime finds CUDA; `.run` (DirectML) doesn't exist yet, so **the product's own runtime has not been measured by any gate.**
