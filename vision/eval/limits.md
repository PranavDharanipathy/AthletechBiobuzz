# Every check that can stop a session
Measured 2026-12-30 over all healthy recordings: 77 bursts of 25 sessions, 308 balls, first poses of 35 sessions (normal, dim, warm, glare,
sodium, gym, window), light test in 21, 720p in 31. Program: app 34d7840f, worker 0244828b, trust 0886f5f0, flight e6e0e558, tune 2414426a.
hive 5333bb99 for all of it, the bursts that wobble again with 4008fe10 (it only got stricter there).
All of it is rendered film, none is a real webcam.

**Share** = worst healthy value / limit. Over .7 = the next false alarm. No limit was loosened.

## Close, or false alarms
| check | where | limit | healthy worst | share | false alarms | state |
|---|---|---|---|---|---|---|
| ruler: drag | trust 17, 362, 378 | .62, red if 2 sd over | .72 (+-.09) | 1.1 sd over | none since flight a7195797 (00:23) | before: garage 10 red (.765 +-.068). Now it says "I don't know yet", and a table that passes is saved as TEST IT FIRST. Warm 3 .627 the same, gym 2 .591 and garage 13 .489 ok. TUNER: 0 of 200 healthy made-up sessions stopped |
| HIVE or laptop moved: fit | hive 1044, 1099; worker 33 | .30 in | .392 | 1.31 | was 5 of 70 bursts, now 2 of 77 | a picture that stands decides. The 2 left: a frozen picture of the old practice world, and a HIVE that really looks different (warm 5) |
| height spread, first burst | trust 14, 228 | 3.0 in | 4.2 (later bursts), 3.5 (first) | 1.4 | 0 | the balls' own errors are asked too; that second look is at .70 of 1.0 |
| pose: sd of our HIVE | hive 571, 777 | .40 | .39 (warm 58), .33, .32 | .97 | 0 | POSE |
| pose: support | hive 571, 762 | .40 | .408 (warm 58), .427 | .98 | see below | POSE |
| pose: margin to the twin | hive 571, 775 | .10 | .125 (warm 58), .197 | .80 | 1 room (garage 41) asks for clicks | POSE |
| pose: rms | hive 571, 773 | 1.2 px | .98 | .82 | 0 | POSE |
| ruler: lift | trust 17, 362 | .40, red if 2 sd over | .313 | .78 | 0 | TUNER |
| IN against height | trust 19, 339 | .15 of 8 clear balls | .111 | .74 | 0 | now also needs 3 wrong balls |

**First pose refused, a person has to click:** 6 of 35 sessions (garage 41, glare 54, sodium 5 and 15, washed 16; dark 3 only asks).
At 720p two more of 31 (coloured 22, support .45 -> .35; warm 58).

## Far from the limit
| check | where | limit | healthy worst | share |
|---|---|---|---|---|
| balls start where the robot says | trust 14, 221 | 6 in | 3.4 | .57 |
| marks thrown out of a flight | trust 11 | .25 | .125 | .50 |
| height two ways | trust 10 | 2.5 in | .71 | .28 |
| error of a ball | trust 10 | 2.5 in | .70 | .28 |
| found where no ball can be | search 12 | 1 | .25 | .25 |
| ball score | search 12 | at least 4 | 27 | .15 |
| wheel speed | trust 12, 213 | 80 ticks/s | 7.4 | .09 |
| lost pictures | trust 20, 211 | .20 | .012 | .06 |
| belts | trust 18, 265 | odds 1.5 | -.77 | below 0 |
| cropping | worker 34, 328 | .02 | .004 (4036 looks) | .20 |
| two halves of the HIVE | hive 571, 779 | .30 | .04 | .13 |
| CELL at rest | worker 33 | 3 deg | 1.2 | .39 |
| light test | trust 112, 126 | 34 of 40 | 40 of 40 in all 21, all at rest right | - |
| live look during a burst | app 21 | .5 s | nothing refused | 0 |

## Real faults
| fault | value | limit | said |
|---|---|---|---|
| Windows crops 12 % | .119 | .02 | red, right |
| laptop nudged .8 in between bursts | - | .3 in | new pose, next burst counts |
| wrong pose found by itself (practice 22, red seats) | 2.9 in too high, all witnesses silent: start .8 in off, heights within the table's normal spread | - | since 00:31 four clicks come first, and bursts from a wrong place are measured again |
| laptop nudged 1 in while a ball flies | - | .3 in | burst thrown away, right. Named "doesn't see the HIVE", since 23:48 "The laptop moved" |
| belts slip, wear, hood | made-up robots only (tuner_rounds.md) | | |

Not recorded yet, so nobody knows how far over the limit they are: person in front, lamp off, lost pictures, wheel, battery.
EVALUATION is making them.

## Can't be measured from recordings
| check | where | limit |
|---|---|---|
| no picture / few pictures | trust 49, 55 | 1 s / 12 a second |
| the safety: picture, pose, program | app 21 | .3 s, .5 s, .3 s |
| light changed / glare moved | app 28, 29 | 15 % for 2 s / .015 |
| robot silent, battery | trust 145, 158 | 1 s, 10.5 V |
| table: check balls, scatter | tune 393, 395 | p .02 twice, risk .1 |
| echo of the table | trust 450 | .001, 3 tries |
| disk | app 548 | 3 GB |
| ball finder stopped | app 552 | 3 restarts |

## What the person can do
| red | way on | when that doesn't help |
|---|---|---|
| BELTS SLIPPING | I looked: only new balls count, the old ones stay and are marked | red again: fix them first. Hand count would be wrong too |
| ruler, IN against height | by itself, once: HIVE (for the ruler also the lens) from nothing, then every recorded burst again. 6 bursts: 61 s, all kept | 2 ft farther and Start over (IN: tap the balls); hand count |
| balls start elsewhere | one careful MAIN | again: Click corners, Try again, or hand count. Over 6 in the camera is never believed. Under it this check doesn't find a wrong pose: practice 22 was .8 in off |
| light | what the test says, 2 ft along the wall, away from the lamp, another lamp, Try again | hand count. The limit stays |
| table failed | Explain, Start over | hand count |
| moved, wheel, pictures, no balls | same spot again, with the cure in the same sentence | no counter: it can repeat without end |
| few pictures, ball finder stops | goes on by itself when it's better | no button. Restart the laptop |
| drag over its limit but not surely, table passed | saved as "TEST IT FIRST": 4 balls from 42 in, 4 from 72 in, more than 2 of 8 miss = don't use | - |

Hand count = laptop out, Flywheel Shot Tuner started again.
