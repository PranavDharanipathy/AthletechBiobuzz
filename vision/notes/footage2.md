# New real footage: warm, glare, normal (2026-12-30)

[M] = measured here, [S] = a source says so, [C] = computed, [E] = seen by eye, [G] = guess.
Everything in `vision/data/videos2/` (git-ignored). Nothing uploaded, nobody identified. All from public YouTube pages without sign-in; no video states a reuse licence: private use only.

## What is there
| | |
|---|---|
| `raw/` | 33 clips of 24 s or so, 31 videos, 286 MB, up to 1080p, untouched stream copies (no new compression, no sound) |
| `SOURCES.tsv` | url, title, channel, licence, bytes, size, seconds taken, light, set, room |
| `labels/clips.tsv` | light, strength 1-4, where the glare sits, view, **set (test / train)**, room |
| `labels/frames.tsv`, `balls.tsv` | 194 whole frames, columns as in `vision/eval/labels` (+ strength, where) |
| `labels/look.txt` | what I wrote down; `tools/final.exe` makes the tables from it |
| `frames/<clip>_<frame>_0..4.jpg` | the frame (`_2`) and its neighbours, about 1/30 s apart, copies skipped |
| `tracks/` | the old scanner's flights, not checked |

| Light | test: frames / flying balls | train | rooms test / train |
|---|---|---|---|
| warm | 57 / 109 | 7 / 0 | 6 / 1 |
| glare | 45 / 104 | 15 / 20 | 5 / 2 |
| normal | 42 / 94 | 28 / 57 | 6 / 4 |

Split by video and by room: `test` is never trained on. Four more test videos and a reveal are there without labels.

## Limits
- One looker, one look. I judged the spots a yellow-that-moves finder brought up and looked over the whole frame at half size: **pale balls it misses are the likely gap, worst in glare, so recall is flattered.**
- 80 spots are "can't tell" (mostly balls bouncing low after a tip): count for nobody. Resting and rolling balls aren't complete.
- 25 of 384 flying boxes have a side under 14 px: far balls or crescents of slow ones. Not for centre error.
- Most flying balls fall out of a tipping CELL, they aren't shots.
- Frames of one clip aren't independent: give errors by clip.
- Light classes: warm = colour of the bright, unclipped areas at Cb -9 or lower and Cr +8 or higher [M]. Exceptions by eye: xkQm (dark hall, orange floor) and faEW (naked warm lamp, Cr +6). Glare is by eye.
- Camera distances are guesses from the picture. None of these is a laptop webcam; dSKk looks most like one.

## Nearest to the laptop's spot
jMs5 (side, low, ceiling lamps right behind the CELLs), vYML (side corner, tubes), faEW (basement, naked lamp), Qc98 and Yoyx (home garages), TC2X (side, yellow walls), qrNio (white wall).

## What real glare looks like [E]
1. The CELL's thin walls are crinkled: a lamp comes back as many flecks and broken streaks, rarely as a clean tube.
2. The white floor plate of the lower CELL burns out under any overhead lamp, and falling balls pass right in front of it.
3. In front of windows balls get darker and browner, not paler.
4. Hardest: a pale ball behind two walls in front of a white wall.
5. A naked lamp in view lays a haze over the top of the picture.

## Clear sheets
- PETG: n 1.57, 86-90 % through, haze 1 % or less [S]. Polycarbonate: n 1.585-1.586, 86-91 % at 0.118 in, haze under 1 % [S]. Which one the skins are: unknown. Nothing found for 0.020 in sheet or its gloss.
- One smooth sheet, n 1.57, both faces, no absorption [C]: mirrors 9 % at 0 deg, 11 % at 45, 17 % at 60, 28 % at 70, 55 % at 80.

## The webcam, USB 3277:0059
- 186 entries on linux-hardware.org, Shinetech, plain uvc driver [S]. Reviews of the ProArt P16 call its pictures mediocre [S, search snippets only].
- **Not found anywhere: tone curve, noise, sharpening, white balance in warm light, exposure steps, flare, sample pictures.** Only our own camera can tell.

## Not found
Sunset light, orange sodium gyms, sun stripes on the field, a lamp shining straight into the lens. No new BIOBUZZ pictures on Wikimedia Commons, Hugging Face or Zenodo. Internet Archive has three event videos (local TV), not taken: 1.3 GB and more each. GitHub repos had no sample frames.
Three streams (six sections) did not download (no data within 400 s): 6Jrt-wViBsg (windows behind the HIVE, worth another try), 4mXHj0qt1S4, rZ988MTkb5U.

## Budget
`vision/data` downloads before this, from the SOURCES files: videos 1.84 GB, datasets 2.48, render about 1.08, runtime 0.34, papers and field files about 0.12 = **5.9 GB**. pip packages in `vision/.venv` come on top, about 0.5 GB [G]. This round about 0.33 GB.

## Tools (Go, `videos2/tools/`)
`pick` (moments + neighbours), `page` (frame + strips, `zoom`), `quad`, `final` (tables), `sheet`, `board` (YouTube preview strips), `ends` (how shots end); `get.sh`, `sources.sh`.

## Sources
- https://linux-hardware.org/?id=usb:3277-0059 , https://github.com/OpenGamingCollective/asusctl/issues/108
- https://plaskolite.com/docs/default-source/pds/pds323_viv_metric.pdf , https://www.spartech.com/media/tds/UltraTuf-PETG.pdf , https://plaskolite.com/docs/default-source/pds/pds329_tuf_gp_metric.pdf
- https://arxiv.org/abs/2504.05623 (white balance people prefer differs from neutral by 2.7 deg on average)
- every video: SOURCES.tsv

## Ends of shots (`labels/shots.tsv`, columns as in `vision/eval/labels`)
98 tracks looked at once: in 41, bounced 3, out 3, can't tell 28, no shot 23. 53 more tracks (Nk9w, hoRH, l5GS, SA53 and the last four of xkQm) weren't looked at. Only 6 sure misses: too few to say anything about "out".
Balls of a burst cross each other near the rim; which one the track followed is often unclear, so these want a second look.

## Rooms
Test and train share no room here. **Corrected 14:59:** l5GS and SA53 (same hall and event as the `hold` video WRq9), Yoyx (garage of bGph, dev) and DTSp (shop of 0fcx, dev) were `train` for about 20 minutes, now `test`. That leaves warm training without new flying balls. faEW is the basement of SN1G (`hold`), TC2X the room of cC5v (dev): both test, so they are not new rooms for whoever tunes on dev. Compare rooms with the OLD set before splitting, not only channels inside the new one. One team is in both sets (36563: qrNio test, XRIt train), so its robot is known.
