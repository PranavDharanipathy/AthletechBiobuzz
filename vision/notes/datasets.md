# Shot Cam: datasets (2026-12-30)

[M] = measured here, [S] = the source says so, [G] = my guess or by eye.

## Answer
No open POLLEN dataset can be downloaded without an account. All of them are on Roboflow, whose pages also answered 403 to our
fetch, so they were left alone. Train on rendered POLLEN; use the sets below to (a) mix in real sensor noise, compression and
blur, (b) check blur and tracking against real ground truth, (c) light and background the renders. The only real POLLEN test set
is the team's own footage plus YouTube.

Data: vision/data/datasets/ (git-ignored), SOURCES.tsv in it. 2476 MB downloaded.
Scripts: tools/ in the same folder (fetch.py, convert.py, measure.py, align.py, check.py, sheet.py, exr2hdr.py, rz.py).

## Label format: <set>/labels.jsonl, one image a line
{"image","width","height","split","seq","frame","balls":[[cx,cy,w,h,blur,visible],...],"kind","complete"}
- pixels. blur = [dx,dy], the FULL streak travelled in the exposure, or null. Sign: opentt = exposure start->end. fmo = axis only.
- w,h null when the source has only a point (tracknet_tennis, pickleball_p2, opentt).
- visible 1 / 0.5 partly hidden or cut by the edge / 0 hidden.
- kind: box, point or mask. complete=false: other balls may be unlabelled, so don't use the rest of the image as background.
- "measured" (some point sets): the same six numbers from my motion blob at that label. Use it for sub-pixel centres.
- "vel_px_per_frame" (opentt).

## What was downloaded
| set | images | balls | label | licence | use |
|---|---|---|---|---|---|
| fmo (13 sequences downloaded, 12 used) | 1636 | 2680 | mask -> box + blur axis | none stated | BEST blur truth; more_balls is nearest to our scene |
| opentt (test_2) | 779 | 773 | centre point, 120 fps | CC BY-NC-SA 4.0 | real blur at FHD, blur vector derived |
| pickleball_p2 | 656 | 587 | centre point | MIT (uploader) | nearest ball: holed plastic, FHD, 41-frame bursts x 16 |
| pickleball_full | 700 | 880 | box, made by a YOLO model | CC BY 4.0 | same ball, varied courts; loose boxes |
| pingpong_dual | 1507 | 1095 | box, automatic | CC BY 4.0 | dim, noisy indoor frames, 2.5-3 ms exposure |
| tracknet_tennis | 1479 | 1425 | point | MIT (uploader), original terms unknown | 10 clips, 10 matches, 1280x720 |
| box2boxcam | 390 | 348 | box, human reviewed | CC BY 4.0 | 8-16 px balls from a phone; 60 empties |
| baseball_pitch | 608 | 608 | box | CC BY 4.0 | 3-14 px balls, 512x512 |
| openimages | 156 | 229 | box, human | boxes CC BY 4.0, images CC BY 2.0 | tennis and other balls, varied |
| frc_fuel | 22 | 45 | box, human | AGPL-3.0 | the right yellow, smooth foam, mostly too large |
| hdri1k | 105 maps | - | - | CC0 | real indoor light, 1024x512, .exr and .hdr |
| pano8k | 39 | - | - | CC0 | 8192x4096 tonemapped indoor panoramas for backgrounds |

## Label quality (looked at crops of every set)
- **fmo**: masks fit the streaks tightly. The file header's offset matters: video frame = label frame - offset [M]. Mean motion
  inside the mask: more_balls 39.2 at the right frame, 2.7 at the next; blue 15.0 against 2.4. Without it blue is 13 frames off.
  Bounce frames are V-shaped: their straight blur vector is wrong. william_tell is an arrow, left out.
- **fmo/more_balls**: indoor hall, fixed side camera, 5 coloured balls in 220 of 287 frames, box 21-42 px (p5-p95), blur 23 px median, 35 px p95 [M],
  orange shirts as hard negatives. 1280x720. Our burst of 4 in miniature.
- **opentt**: point is on the streak's centre with a bias of +0.5, +1.7 px (label - measured, 334 clean streaks) [M].
  Streak = 0.87 x speed per frame, about 7.2 ms of 8.33 ms, residual 0.9 px, direction right on 98 % [M]. (First try against
  adjacent frames gave 0.80: the ball's own streaks overlap there. Frames 5 apart fixed it.) Blur in labels = 0.87 x velocity.
  White ball over white banner is close to invisible in single frames: only motion finds it.
- **tracknet_tennis**: labels sit +1.4, +1.4 px off and 1.1 px ahead of the streak's centre; error p50 2.6, p95 6.8 px (921) [M].
  The convention is "latest position of the trace" [S], not the middle. Don't mix it with the others: use "measured".
- **pickleball_p2**: centre of the blur, bias 0.1, -0.5 px, error p50 1.3, p95 4.0 px (442) [M]. Broadcast, one court. Colour is
  greener than POLLEN. At this size the holes can't be seen: the ball is a plain blob [G], and so will POLLEN's be.
- **pickleball_full**: found the right thing in all 24 crops, boxes about 1.3-2x too big [G]. Fine for "where", not for size.
- **pingpong_dual**: boxes tight in all 32 crops. The source says heavily blurred balls were left unlabelled, so blur is
  under-represented [S]. "unlabeled" images were not taken.
- **box2boxcam**: boxes a little loose, some very faint balls, a few doubtful. **baseball_pitch**: tight, down to 3 px.
- **openimages**: sound, but also marbles and rugby balls: keep cls == tennis_ball for our use (56 images).
- **frc_fuel**: loose by a few %; the pile in one image is only partly labelled. The 22 smallest of 53 PNGs (195 MB of 695 MB).

## Closeness to POLLEN
- POLLEN in the team's frame: OpenCV HSV about (28, 146-188, 187-207) [M, 3 balls on the floor]. Median ball hue: frc_fuel 25,
  openimages 35, tracknet 41, pickleball_p2 43, pickleball_full 49, pingpong 17 (orange). Shift hue towards 28 before mixing.
- Size: FHD webcam with 74 deg horizontal view [G, lens unknown] = 1274 px focal: 2.8 in ball = 45 px at 80 in, 20 px at 180 in,
  15 px at 240 in.
- Blur at 250 in/s across the view at 180 in: 1770 px/s = 59 px at 1/30 s, 18 px at 1/100 s, 7 px at 1/250 s. So in a dim garage
  the streak is 3 ball widths. fmo (median streak 23 px, max 172) and opentt cover that; the photo sets don't.

## HDR maps and backgrounds
- OpenCV 5.1.0 from pip has "OpenEXR: NO" [M]: it returns None for every .exr. All 105 were converted to hdri1k/hdr/*.hdr (OpenCV
  reads those; median error under 0.5 %). hdri1k/index.json has category, lighting, peak/median, mean colour. OpenEXR is now in
  vision/.venv.
- Peak over median radiance p10/p50/p90: 138 / 1673 / 24637; mean red/blue 0.85-1.73 [M]: cool to very warm rooms.
- Lighting labels: 63 daylight, 28 artificial, 13 overcast, 1 night. They come from an AI and some "indoor" ones are outdoors
  (balcony, courtyard_night, aloe_farm_shade_house). Drop by name. For night rooms, scale and tint the artificial ones.
- 1K maps are for light only: a 74 deg view of one is 210 px wide. Use pano8k (1680 px across the same view) as the background.
  Leave out yaris_interior_garage (a car's inside), cinema and music halls.
- 36 or so useful rooms is few: vary crop, exposure and colour, and hold out whole rooms for testing.

## Not downloaded
**Needs a login (Roboflow)**, numbers from search results, pages not opened (403):
- biobuzz/biobuzz-pollen-detection (3094 images in v6; author warns that the newer synthetic versions overfit, use 2026-05-19)
- botman4809/biobuzz-pollen-uzarr (668), junipers-workspace/biobuzz-pollen (638), hassana-go-lisd-net/... (251, 320x240)
- FRC fuel: 2026-wiredcat-fuel-detection (2784), testing-frfr/frc-2026-mldc0 (12965); DECODE artifacts (~1500-3500)
If the user ever exports one himself from his own account, convert.py's yolo() reads it as is. That is the biggest single win left.
**Dryad sport balls** (doi 10.5061/dryad.3bk3j9m13): login, and the videos are CC BY-NC-ND.
**BlurBall** (table tennis, 64,119 frames with centre, blur angle and half length; exactly our label): free, but
cloud.cs.uni-tuebingen.de refused connections from here on 5 tries over 1.5 h. Try again: link below.
**Too big or not worth it**: OpenTTGames training videos (29 GB), TbD / TbD-3D (2-15 GB), falling objects (1 GB, not balls),
TrackNetV2 badminton, SoccerNet, Kaggle table-tennis (66 GB), malabecourt-pickleball (8.2 GB PNG), pickleball-1 and
tracknetv5-pickleball (same rallies as p2 by their frame counts [G]), infactory soccer (CC BY-NC), pickleball-serve (gated).
**No BIOBUZZ images** on Hugging Face (one path-planning benchmark) or found on GitHub or Kaggle by name.

## What went wrong, and why
- First ping-pong download had no balls: session names start with a date and the filter wanted "throw" at the start. Fixed, refetched.
- FMO kept one ball of several per frame (one line per ball, not per frame). Found because 1290 lines gave 287 images. Fixed.
- pickleball_p2 windows were meant to be the busiest; the column is "Ball", not "Visibility", so they were random. 587 of 656
  have a ball anyway.

## Lessons for the design
1. Label and predict the MIDDLE of the streak plus its vector. BlurBall: F1 95.58 -> 96.00, accuracy 91.90 -> 92.56 from that
   alone (WASB, 1 step) [S]. It also gives the centre at mid-exposure, which the trajectory fit needs.
2. Give the model several frames: single frames lose light balls on light backgrounds (opentt crops).
3. Known streak length / speed gives the exposure time, as measured here on opentt and usable on the webcam while it runs.
4. Real test sets: fmo/more_balls + ping_pong_side (blur, several balls), opentt (centre accuracy), pickleball_p2 val+test (nearest
   ball), the team's own frames (the only one that counts). Split by sequence: neighbouring frames are near copies.

## Licences
Private use on this PC is fine for all of them [G]. If the weights or the tool get shared: opentt is NonCommercial-ShareAlike,
frc_fuel AGPL, fmo states nothing, tracknet and pickleball_p2 are uploads of broadcast footage with the uploader's own licence.
Keep those five for testing, or drop them from the training of a shared model. People are visible in most sets: don't upload.

## Sources
- FMO, TbD: https://cmp.felk.cvut.cz/fmo/ , formats https://cmp.felk.cvut.cz/fmo/formats/ (2017-2021)
- OpenTTGames: https://lab.osai.ai/ (2020-04-15), paper https://arxiv.org/abs/2004.09927
- BlurBall: https://arxiv.org/html/2509.18387v2 , https://cogsys-tuebingen.github.io/blurball/ ,
  https://github.com/cogsys-tuebingen/BlurBall (code MIT), data https://cloud.cs.uni-tuebingen.de/index.php/s/C3pJEPKWQAkono7
- WASB: https://github.com/nttcom/WASB-SBDT/blob/main/GET_STARTED.md , https://arxiv.org/abs/2311.05237
- TrackNet: https://arxiv.org/abs/1907.03698 ; label rule https://dataroom.liris.cnrs.fr/vizvid/tt-game1-clip1.docx (seen through
  search only); copy https://huggingface.co/datasets/oweng/tracknet_preprocessd_data
- https://huggingface.co/datasets/bryce301best/pingpong-ball-dual-camera (2026-11-24)
- https://huggingface.co/datasets/Totorotibo84/box2boxcam-football-ball-detection-dataset (2026-11-14)
- https://huggingface.co/datasets/berkimren/baseball-pitch-ball-yolo , https://zenodo.org/records/24597201
- https://huggingface.co/datasets/project516/rebuilt-fuel-dataset , https://github.com/Project516/rebuilt-fuel
- https://huggingface.co/datasets/leodriesch/open-hdri-1k (2026-07-11)
- Poly Haven: https://polyhaven.com/our-api (CC0 assets)
- Open Images V7: https://storage.googleapis.com/openimages/web/factsfigures_v7.html
- https://www.kaggle.com/datasets/nduongctu/pickleball-p2 , https://www.kaggle.com/datasets/kailucks/pickleball-full-data-imgs
  (= https://universe.roboflow.com/pickleball-wavrj/auto_label_yolo_s v6)
- https://universe.roboflow.com/biobuzz/biobuzz-pollen-detection , https://universe.roboflow.com/botman4809/biobuzz-pollen-uzarr ,
  https://universe.roboflow.com/junipers-workspace/biobuzz-pollen ,
  https://universe.roboflow.com/hassana-go-lisd-net/biobuzz-pollen-detection-tv7ho
- https://datadryad.org/dataset/doi:10.5061/dryad.3bk3j9m13 (2026-04-30)
- https://data.mendeley.com/datasets/ppr8rdw98w/2 (150 tennis balls, CC BY 4.0, not taken)
- https://huggingface.co/datasets/Reedy-Creek-Robotics/2026-BioBuzz-Movement-Benchmark (no images)
