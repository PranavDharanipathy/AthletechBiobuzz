# Ball net: rounds

Judge: `evaluate.py` on the 18 `dev` videos (256 frames, never trained on). Recall = checked moving POLLEN found at a fixed number of false marks a frame.
False = judged "no" by eye, or not judged yet. Marks on resting POLLEN don't count. Looker: the agent, once per tile (`judged.jsonl`).
"First labels" = only the 341 balls the colour scanner found: no net chose them, so no net is flattered.
Light sets: `lights.py`, `isp.py` pictures (another image maker than the training's), 120 balls a light, 1/128 s, MJPEG.
`hold`: one look, at the end, for the candidate only (last section).

## Before: the research nets
| net | recall at .5 / 1 / 2 false a frame | first labels, 1 false | sodium, near dark 5-50 lux, 4 lux (at .3) |
|---|---|---|---|
| nobg2 (3 frames, 2000 steps) | .683 / .748 / .812 | .789 | .25 / .78 / .11, 2-7 false a crop |
| long2 (7000 steps, + background) | .568 / .702 / .817 | .765 | .31 / .72 / .02 |

Finding before any training: **about half of the "false marks" on real footage were moving POLLEN nobody had labelled** (287 of 603 looked at; 206 were no POLLEN, 70 POLLEN at rest or carried, 40 can't tell or several at once).
Every precision number in the older notes is too low because of it. And 12 of the first labels are boxes round a part of a big ball (it overlaps its old place), so a mark was called a miss 10-20 px away;
now a mark whose own radius covers the label counts.

## Round 1 (r1): product net, new maker, real scenes behind painted balls
- **What:** uint8 inputs, levelling in the graph (Y by mean and spread, chroma against the scene's grey), 6 maps. Maker: linear light, 20 % sodium, 20 % 8-110 electrons on white, 10 % washed out, lamps, webcam with noise,
  denoising, halos, ghosts, 4:2:2 / 4:2:0, real JPEG blocks; NECTAR and yellow things as negatives; half of the pictures have real frames of the training clips behind the painted balls.
- **Brought (5000 steps):** recall at 1 false a frame .748 -> .914. Sodium .25 -> .77, near dark .78 -> .97, 4 lux .11 -> .52 at p .3.
- **Then nothing more:** 5000 -> 15000 -> 25500 steps: .914 -> .883 -> .900 (same judged marks). So steps weren't the limit, the data was.
- p was far off: marks said .27 were right in 2 % of the cases. Fixed at export by a logistic fit on dev (`calibrate.py`); a flat grey room no longer adds evidence.
- int8 was up to .39 off in p. Cause: the levelling and the first layer were quantized. Both ends float: .03.

## Round 2 (r2): + 35 % path-traced crops
- r2 against r1 at the same 5000 steps: -.020 at 1 false a frame (95 % -.064..+.015): **no gain on real dev frames.** r2 at 20500 against r1 at 25500: +.026 at .5 false, -.004 at 1. One seed.
- Kept anyway, not proven: the renders are the only source with balls inside CELLs and FLOWERs and behind plastic.

## Round 3: the causes, looked at (54 worst false marks and misses of r1 at 15000 steps)
| cause | share of what was seen | fix |
|---|---|---|
| false: yellow or orange bits of 3-6 px radius (robot parts, flecks under a moving camera) | about 35 of 54 | a2: no painted balls under 9 px, painted bits as negatives |
| false: toothed yellow wheels | 8 | a2: painted wheels; a1: judged wheels of the training clips |
| misses: pale long streaks, p .4-.6 | most of 54 | a1: see below |
| labels: box round a part of the ball, 2-20 px off | 12 of 341 | a1 |

**Found by reading the loss, not the pictures:** in real frames everything that moved and wasn't clearly yellow counted as "no ball". Pale streaks of real, unlabelled balls were therefore taught as background.
Now a teacher (r1) says where an unlabelled ball may be, and those cells are left out.
- **a1** = better labels (307 more balls and 82 look-alikes judged by eye on the training clips, first labels moved onto the net's mark) + teacher. Three things in one step, so which of them did it isn't known.
- a1 (seed 0, 6000 steps from r2 at 8500) at .5 / 1 / 2 false a frame: **.943 / .961 / .975** against r1 at 25500: .816 / .923 / .957. Paired at .5: +.127 (.080...180 by video), 101 balls only a1 has, 4 only r1.
  dark .89, washed out 1.00, over 2 widths a frame .75. The fair control (a0, same steps, old data) is below.
- **a0 (control: same start, same 6000 steps, old data)** at .5 / 1 / 2: .791 / .910 / .966. a1 on the same marks: .935 / .966 / .975. **a1 - a0 at .5: +.145 (95 % by video +.085..+.219), 115 balls only a1 has, 3 only a0.** The gain is the data's, not the steps'.
- Light sets with a1, one frame, at .2 false a crop (long2 before): sodium .94 (.13), 5-50 lux .97 (.61), 4 lux .74 (.01), washed out 1.00 (.98), plastic .97 (.93), the other seven 1.00.

- **Second seed (a1_s1):** .922 / .960 / .972, against a1_s0 -.008 / -.003 / -.001 (noise), against the control a0 +.136 at .5 (+.086..+.193). The gain repeats.

## Round 4 (a2): look-alikes and unseeable balls in the maker
- **What:** a1 + no painted ball under 9 px, toothed wheels, yellow bits, lamps painted as negatives, balls nobody could see (under 7 grey levels, or under 4 sigma over the whole ball) left out instead of taught.
- **Brought: nothing that can be told from noise.** a2 - a1 at .5 / 1 / 2 false a frame: +.003 (-.017..+.021) / -.006 / +.001. Light sets the same within .03. **Not kept**, a1 stays.
- a2's marks are less sure of themselves (raw p at .7: recall .52 against .65); its new false marks are mostly one tape line under a moving camera, cut into many marks. The product's camera stands still.

## Round 5 (g1, g2, g3): glare and warm light, fine-tuned from a1_s0
**Before (a1_s0), real dev balls sorted by eye:**
| light | balls | .5 false a frame | 1 false |
|---|---|---|---|
| ordinary | 638 | .933 | .964 |
| warm lamps (8sWH, 9H1g) | 76 | .934 | .947 |
| glare (DnMO + 43 picked from the most blown-out) | 69 | .855 | .928 |

- **Glare on made pictures** (`lights.py glare`, `hard`; 100 balls, the same scenes in every kind, own maker isp.py, threshold of 1 false a dev frame), weak / middle / strong:
  veil 1.00 / 1.00 / 1.00, stripes 1.00 / 1.00 / .91, gloss 1.00 / .97 / .94, window behind .98 / .94 / .81, clipped 1.00 / .97 / .67, **lamps mirrored in plastic .95 / .36 / .22**. False marks at most .03 a crop.
- **Cause, by changing one thing in the same scenes:**
  - Without the mirror every ball is found (100 of 100).
  - Lamps cut to grey 150: .36 -> .39. So it isn't the brightness, it's what they cover and how they squash the exposure.
  - Contrast doubled: .36 -> .46 in the middle strength, .22 -> .22 in the strong one.
  - Where under 10 % of the ball differs from its background by 10 levels nothing is found (0 of 16, 0 of 24); where over 40 % does, .64 and .59. Those balls can be had, the others can't.
- **It does use the neighbour frames:** with t-1 and t+1 replaced by t it finds 0 of 100 in every made kind and 0 of the 145 real warm and glare balls. That is probably also why still glare hardly gives false marks.

**Tried:**
- **g1:** maker with 30 % glare (6 kinds) and 20 % lamps left warm; 3000 steps, lr 5e-4.
- **g2:** half the step, path-traced glare crops (crops-glare), a1_s0's own maps as the target on every picture without glare (`--keep`).
- Weights averaged with a1_s0 (30 %, 60 %, half g2, four nets).

| net, on dev | .5 false | 1 false | ordinary .5 | warm .5 | glare .5 | mirror weak / middle / strong |
|---|---|---|---|---|---|---|
| a1_s0 | .926 | .959 | .933 | .934 | .855 | .95 / .36 / .22 |
| g1_s0 | .907 | .955 | .912 | .921 | .841 | .96 / .55 / .36 |
| g2_s0 | .916 | .954 | .920 | .908 | .884 | .96 / .46 / .25 |
| half a1_s0 + half g2_s0 | .925 | .962 | .931 | .934 | .855 | not run |

g1 - a1_s0 at .5: -.019 (-.028..-.010 by video), 6 balls won, 21 lost. **Neither ships:** better behind made mirrors, worse on real ordinary light. The lost balls went from p .55 to .47, just over to just under the threshold.

- **g3, the warm round (seed 0 shipped as n = 4, 2026-12-30 16:45):** from a1_s0, 5000 steps, lr 5e-4, two seeds. What is new in it (all at once, so which part did it is not known):
  - crops-v2 .7 + crops-glare .3 in place of crops-v1 (almost no creased plastic in crops-glare yet, .8 %);
  - 590 marks of a1_s0 on training frames judged by eye: 51 flying balls nobody had labelled, 170 look-alikes (toothed wheels, FLOWER rings, HIVE hexagons, yellow robot parts, wires);
  - 7 newer real clips (videos2: XRIt, vYML, dSKk_4030, w0Js, PeLO, 0dpw, PmJC). l5GS, SA53, Yoyx, DTSp were withdrawn before any training step (same rooms as hold or dev). No video states a licence for reuse: whether weights trained on them may be published was the decision of Pranav: yes (2026-12-31), without the clips;
  - maker: 25 % wood or warm walls behind pale balls, 25 % lamps left warm, 15 % glare.
  - Rule fixed before the result: not better than a1_s0 on dev in pairs -> a1_s0 stays and the round ends.

| dev, paired, 789 balls | a1_s0 | g3_s0 | g3_s1 |
|---|---|---|---|
| .5 false a frame | .919 | **.956** (32 won, 3 lost) | .954 (30 won, 2 lost) |
| 1 false | .952 | .970 (17 : 3) | .966 (16 : 5) |
| .5, first labels only | .962 | .977 | .979 |
| ordinary, .5 (644) | .924 | .963 | .960 |
| glare, .5 (69) | .855 | .942 | .942 |
| **warm lamps, .5 (76)** | .934 | **.908** (0 won, 2 lost) | .921 (0 : 1) |
| centre median / p90, px | 1.40 / 5.36 | 1.37 / 5.44 | 1.40 / 4.99 |

- g3_s0 - a1_s0 at .5: +.037 (+.011..+.067 by video), seed 1 +.035. a1_s0 is lower than in the table above because 6 more flying balls were judged on dev, found among g3's marks: that helps g3 a little, the first-labels line is free of it.
- **Made sets, g3_s0 (a1_s0) at 1 false a dev frame:** mirror .97 / .63 / .37 (.95 / .36 / .22), warm mirror .95 / .52 / .41 (.84 / .43 / .26), clipped strong .74 (.67), gloss strong 1.00 (.94), window .99 / .93 / .80 (.98 / .94 / .81), sodium .92 (.89), 4 lux .57 (.53), ordinary lights 1.00 both.
- **Warm lamps did not improve on dev.** Some of the balls missed there sit in or under a FLOWER or are cut by the picture's edge.
- **EVALUATION: pass** (only the net swapped, a1_s0 -> g3_s0). Test clips no net trained on, at .5 / 1 / 2 false a frame: warm 64 / 90 / 97 -> 74 / 95 / 104 of 109, glare 86 / 95 / 100 -> 86 / 98 / 101 of 104, normal 82 / 90 / 91 -> 89 / 91 / 91 of 94. 60 normal bursts: 236 of 240 both, height median .221 -> .224 in. N2 on dev 1.91 -> 1.34. **Narrow: N4 ghosts .0125 a burst (limit .02), a1_s0 .010.** Hold not run for g3. Way back: data/train/shipped_a1_s0.
- Memory: 3.0 GB in RAM (6.6 before, mapped files), 6.0 GB reserved.

## Not done
- **Self-training:** `harvest.py` (paths near 1 g on unlabelled clips) is written; the marks ran on 3 of about 35 clips and was stopped for the corners net. No net has been trained from it.
- crops-v2 (closer to real frames, says the render owner): only g3 has seen it.
- 0.36 M control net, second seeds of a0 and a2, resting balls (7 of 189 found at .5: no real resting ball was ever labelled for training).
- 2 false kinds stay: toothed yellow wheels (.6-.8) and yellow bits of 4-5 px radius.

## The candidate on hold (a1, seed 0, shipped as n = 3; 2026-12-30 12:45, run by the evaluation owner)
| gate | limit | dev | hold |
|---|---|---|---|
| N1 recall at p .2 | .93 | .947 of 341 | **.978 of 322** (.960-.993) |
| N1 centre, median | 1.5 px | 1.35 | 1.13 |
| N2 false marks a frame at .3 | 2 | 1.91 | **1.21** (.73-1.72) |
| N2 recall of every flying ball at .2 (no limit) | - | .898 of 196 | .906 of 224 (.821-.959) |
| N3 shots with 5+ marks at .2 | .97 | 102 of 102 | 166 of 166 |
| N3 path search finds the shot | .97 | - | 31 of 31; 88 of 119 shots left out, and not a first look |

Hold isn't harder than dev here, so its better numbers say "no overfit", not "the net is better than .95". About 1 flying ball in 10 is still missed in a single frame.

## Corners net (cornernet.py): the HIVE's 44 named corners
Body as the ball net plus a stride-64 level (which corner it is can only be told from the whole HIVE), one 960 x 544 picture. Trained on path-traced views only. Test: 400 views in rooms it never saw.
| run | views, steps | visible corners found within 12 px | median | answers over 20 px off | 8 right where 8 can be seen |
|---|---|---|---|---|---|
| c1 | up to 11,000, 16,000 | .785 | 4.1 px | .164 | .963 |
| c2 | c1 + 14,000 steps, up to 13,500 | .830 | 3.7 px | .131 | .965 |
Weakest: sodium .65, dark .77. The remaining far-off answers are thrown out by hive.py's own checks.
**c1 is shipped, not c2:** in the pose owner's check (hive.solve on 100 renders from the laptop spots) both put 87 in the right place and accept 0 wrong poses, but c1 gets 62 accepted and c2 60. More corners found didn't help the pose; what refuses it now is hive.py's own gates. Two scenes are noise, but the rule was fixed before the run.

