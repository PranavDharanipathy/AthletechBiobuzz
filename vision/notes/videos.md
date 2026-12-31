# Topic videos: the real-footage test set (2026-12-30)

All under `vision/data/videos/` (git-ignored). Nothing uploaded, nobody identified.
[M] = measured here, [C] = claimed by a source, [G] = my guess.

## What is there
| Thing | Path | Amount |
|---|---|---|
| Clips | `raw/` | 85 files, 1.84 GB, 75 YouTube videos, native fps, <=1080p, no audio |
| Source list | `SOURCES.tsv` | url, title, channel, licence, size, dates, fps, duplicate frames, light, view, use, split |
| My catalogue | `clips.tsv` | light / view / camera / use A-D / note per video (judged by eye from previews) |
| Frames | `frames/*.jpg` + `frames/manifest.jsonl` | 1515 frames, 552 MB, 76 videos (75 + the team's match) |
| Checked balls | `labels/balls_checked.tsv` | 966 single balls in 44 videos; 88 "multi" (box covers 2+ balls), 287 "no", 80 unclear, 3 NECTAR, 3 in a hand |
| HIVE views | `labels/hive_views.tsv` | 248 views, box in full-frame pixels, which CELL is up for red and blue, camera side |
| Flight paths | `tracks/*.json` | frame number, x, y, w, h per step; frame times; NOT checked one by one |
| Check sheets | `labels/sheets/` | the crops I looked at (s*.jpg balls, c*.jpg HIVE) |
| Scripts | `tools/` | scan, runall2, stub, sample, extra, sheets, labels, colour, hivesheets, hivecrops, hivelabels, finish |

`manifest.jsonl`: file, clip, video, frame (index in the raw clip), t_clip, t_video, kind (709 `flight` / 806 `spread`), luma, p1, p99,
sharp, bgr, cand (scanner candidates). Neighbour frames for a 3-frame detector: read frame-1 / frame+1 from `raw/<clip>`.

`split` in SOURCES.tsv: 14 `hold` videos (329 frames), by video, never to train on: pZip (home garage), SN1G (basement), _FnE (dim lab),
A7Wx (washed out), BZ2l (purple stage), 4rCR (480p), kmB- (yellow bins), WRq9 (yellow cast), xQvE, MyN-, 34lH, 5aMx, KIsx, the team's match.

## Limits of the labels (read before scoring a detector)
- The ball labels are NOT every ball in a frame. They answer "does it find these?" (recall on known balls) and, with the 287 "no"
  crops, "does it fire on these?". They can't give a full false-alarm count per frame. For that somebody must label whole frames.
- They come from a scanner that needs the ball to be at least ~20 Cb steps yellower than grey and moving. So the weakest balls (faint,
  white-clipped, still) are missing from the set, and every recall number on it is optimistic.
- Boxes come from the half-resolution colour plane: centre good to about 2-3 px [G], size to about 4 px, streaks included.
- One person (me) checked each crop once, at 134 px. Ids 438-447 were never looked at (marked unclear).
- HIVE states: judged once by eye. 8 views marked `??`, 5 with blue unknown, 7 tipping (T).
- Light/view text is from small previews, not measured. Luma/sharpness in the manifest are measured.

## What the footage says
1. **POLLEN has no fixed colour.** [M, 959 checked balls] Hue (OpenCV 0-180) 1/5/50/95/99 % = 18/20/25/32/36. Per-video median hue 18
   (orange, 8sWH) to 34 (green-yellow, the team's own match). Median saturation per video 72 (A7Wx, looks white) to 254.
   Fixed HSV 20-35, S and V >= 100 keeps 86.9 %; 15-40, S and V >= 60 keeps 98.5 % (of balls already picked for being yellow).
2. **Cb is the best single plane and it is free**: webcam NV12 already carries it at half resolution. Median ball is 72 steps below
   neutral, 95 % at least 32, weakest 20-23 in washed-out halls. The scan used only Cb(t) against Cb(t-1) and Cb(t+1).
3. **It is fast enough on the CPU**: ~8 ms a 1080p frame including decode, Python + OpenCV, on a loaded PC [M, one clip, 2262 frames 19 s].
4. **Gravity is a strong ball test.** [M] 1146 static-camera tracks: fall / (1 g using the ball's own width as the 2.8 in ruler) has
   median 0.94, 10-90 % 0.49-1.51, 71 % inside 0.6-1.4. Per-video medians mostly 0.8-1.15. Washed-out (A7Wx 1.5-1.9) and strongly
   backlit (OWhx 1.45) videos read high because the visible ball shrinks; s3Wh reads 0.6 (likely square crop / zoom, not checked).
5. **Size and speed** [M, static cameras, scaled to 1920 wide]: short side 5/50/95 % = 10/22/38 px. Speed per 1/30 s 50/95/99 % =
   25/54/65 px, so a ball can move 2-3 diameters between frames. Long/short side 50/95 % = 1.2/2.2: streaks are normal indoors.
6. **CELL state is readable without AprilTag decoding.** From the front: near CELL up = big upper pentagon with the black/white tag strip
   under it; near CELL down = big lower pentagon with a bright white floor panel inside. From the side: the high end is obvious.
   This uses the strip's presence, not the tags' positions, so badly placed tags don't matter much. [seen in all front views]
7. **The two HIVEs hide each other from the side** (0xuC, cC5v, 9H1g): both pentagons overlap. A 3/4 corner view (kmB-, _FnE, MyN-, R7aM,
   Cw-t) shows both openings and the tilt. For localization and scoring the corner view looks best [G].
8. **Red left / blue right means the camera is on the audience side**, red right means the scoring side (37 of 248 views).
9. **Uploads repeat frames.** cC5v says 59 fps but 69 % of the scanned steps show no change in the colour plane; bGph, kwYU, SN1G, _FnE 35-41 % (a very still scene could also read as "no change", so an upper bound).
   YouTube fps is not a camera's fps: use `times` and skip copies, or a tracker sees a ball stop and jump.
10. Balls bounce, and most airborne balls in matches fall OUT of a tipping CELL (8 at once) rather than being shot. A scorer that counts
    "yellow falling near the HIVE" will count a tip as misses.

## Hard negatives that really fired or really look like POLLEN (videos)
Yellow parts bins (pZip, kmB-, bGph, S5Xv), yellow gym floor (gudM, 7xOA, WRq9), yellow shirts and jackets (o5qM, NnJI, kpfs), BIOBUZZ sign on
the HIVE itself (all), FLOWER's orange top ring, gecko/mecanum wheels in yellow, wooden walls (UJOe, S1qn), green LEDs (20wW, s3Wh, aPRE),
orange battery/hub (S1qn, xQvE), yellow 3D-printed flywheel guard (s3Wh), FIRST win animation (match), red NECTAR in orange light (8sWH),
person's hair/face near yellow (o5qM), lamp (R7aM). NECTAR next to POLLEN: 8sWH, BZ2l, bGph, kwYU, xdcg, cC5v.

## Best clips per need
- Closest to the user's garage: pZipWS-UwEc (garage door, clutter, dim LED, 3/4 corner), SN1GbuT4C2A (basement, low camera), _FnEyh9Na4g.
- Dark: Ps_wltBUN5w, TI_qINDaiVI, DGVi8I9fBiU, 6QfTErERblc, BZ2lYRYFeu8 (coloured stage light, 77 + 26 flights).
- Sun / daylight: JlENWq5iSrI (only outdoor one, mostly NECTAR), xdcgfDddstE (backlit), R7aMMV7TSXI, U5TY2FS0CRE.
- Washed out: A7WxsoxWdxE, DnMONDSvPd8. Bad video: 4rCRI_QJA-8, 4feqssjnC-I, xdcgfDddstE (480p).
- Side view like the planned laptop spot: 0xuCGAAgc4k, cC5v2OGcwso, xQvEtIjN2Rw, 9H1gg_0h4Tw, s3WhRWQtQTw, 34lHvuqy0YM.
- HIVE geometry: 47X9sYnPijw (official tour, 60 frames), glnVBEtVzj4 (AndyMark, plain wall, every tip), sUH3z5a5S9I (render), UJOeOhYaB2U (top).

## Team footage
- `review.json` names `Downloads/oldsht_video.MOV` (1920x1080, stored rotation -90, 581.9 s, 30 fps variable). **It is gone**: not in Downloads; no file named
  `oldsht*` in StudioProjects, Videos, Desktop, Documents, OneDrive. Only the 65 images in `tuning-data/video-reviews/sht-20280515/frames` remain.
  If the user still has it on the phone it is the single most valuable clip: real garage, real HIVE, 52 marked shots with robot logs.
- `match-20261114.mp4`: used in place (21 frames, 19 checked balls). Last ~10 s are the FIRST win animation: cut at about 208 s.

## Another team did part of this
FTC 36563 "Hive Shot Lab" (Apache-2.0, Python, https://github.com/boltonftc/hive-shot-lab): one 36h11 tag in the flight plane, 120/240 fps phone from the side, HSV blobs, nearest-prediction linking, projectile + drag fit.
Shot = falls ~1 g, fits within 1.5 in, starts within 18 in of the turret, rises >= 6 in. [C] a plain parabola reads speed ~2 % low; a tag 9 in nearer than the
ball at 10 ft gives 7 % error; 0.3 % / 0.3 deg on a generated video. No results on real footage given. It needs a tag and a clean
background, so it can't be used as is, but the gates are good defaults. I read its page, not its code.

## What went wrong and why
- 403 on some links: no JS runtime for yt-dlp. Fixed with node + yt-dlp-ejs. One 442-byte file was reported "ok"; I now test every file.
- At ~00:12 YouTube asked for a sign-in ("not a bot"). No cookies allowed, so I stopped there. Missing: pY7lDVwHnJA (same league as the
  team), cskSlKVRI5s, 449If-2_WJA, RIt5xxJ2Yxs, second part of Wcge4h-PBww. They stay in clips.tsv but have no frames.
- The PC ran at 100 % CPU with 0.4-1.7 GB free from all jobs together; my scan's first version was also 10x too slow (Python loop over
  noise blobs). Scans were then capped at the first 70 s per clip (45 s on others), so later flights are not in `tracks/`.
- Stopping a background task ends only its shell: two old scans ran on for a while, and two throttled ffmpeg downloads (PIDs 60680, 40904,
  parent python 62712) may still be there. They pull ~0.3 MB a minute. A `find / -name src.zip` (PID 83608, since 20:27) is not mine.

## Licence
No video states a reuse licence (all YouTube standard). Fine as a private local test; don't ship the frames, and training a model that gets
published on them is a question for the user. Students are visible in most match clips.

## Sources
Every video url is in SOURCES.tsv. Main ones: https://www.youtube.com/watch?v=sUH3z5a5S9I (animation), https://www.youtube.com/watch?v=47X9sYnPijw (field tour),
https://www.youtube.com/watch?v=U5TY2FS0CRE (calibration), https://www.youtube.com/watch?v=glnVBEtVzj4 (balancing), https://www.youtube.com/watch?v=pZipWS-UwEc (garage),
https://www.youtube.com/watch?v=ey66BTnn23U (Hive Shot Lab demo). Tools: https://github.com/yt-dlp/yt-dlp (2026.12.12), https://github.com/boltonftc/hive-shot-lab, https://boltonftc.github.io/hive-shot-lab/
