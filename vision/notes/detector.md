# Detector / tracker: research, prototype, recommendation (2026-12-30)

Tags: [M] measured here, [S] claimed by a source, [G] my guess.

## Recommendation
A small own network ("StreakNet S", 0.85 M parameters) on 3 full-resolution frames, plus a motion fallback, plus a tracker that owns speed and direction.

- **Input:** Y, Cb, Cr of frames t-1, t, t+1 at native 1920x1080 (9 channels, padded to 1088). A 12-channel form with the median background was
  prototyped; the background added nothing (table below), so make it optional. Drop duplicate frames BEFORE making the window.
- **Stem:** space-to-depth 4 (pixel unshuffle), then 3x3 conv, so nothing is thrown away before the first conv and the net works at 480x272.
- **Body:** residual U-Net, widths 32/48/64/96 at strides 4/8/16/32, plain 3x3 conv + BN + ReLU, add-skips, nearest upsample. Fully
  convolutional: same weights run full frame on the GPU and 256x256 crops on the CPU.
- **Output, stride 4:** heat (centre at MID exposure), centre offset, streak as length x (cos 2a, sin 2a), log radius, visible fraction, log sigma of the centre.
- **Speed and sign of motion come from the track,** not a velocity head.
- **Tracker:** gate detections against a ballistic 3D/2D prediction, accept low heat (0.2-0.3) only inside the gate, weight each centre by its sigma.
  One frame of look-ahead costs 33 ms and is harmless: a shot is judged after it lands.
- **CPU only:** half-resolution motion proposals, then the same net on up to 4 crops of 256 around proposals and predicted positions. Full frame offline.

## What the ball looks like to this camera [M, geometry; lens unknown so HFOV 78 is a guess]
| Distance | Ball | Moves per frame (134 / 260 / 300 in/s) | Streak at 1/30, 1/60, 1/250 s (260 in/s) | 1 px is |
|---|---|---|---|---|
| 72 in | 46 px | 74 / 143 / 165 px | 143 / 71 / 17 px | 0.061 in |
| 108 in | 31 px | 49 / 95 / 110 | 95 / 48 / 11 | 0.091 in |
| 144 in | 23 px | 37 / 71 / 82 | 71 / 36 / 9 | 0.121 in |
| 192 in | 17 px | 28 / 54 / 62 | 54 / 27 / 6 | 0.162 in |
| 240 in | 14 px | 22 / 43 / 49 | 43 / 21 / 5 | 0.202 in |

At 512x288 (what every TrackNet uses) a 23 px ball is 6 px and 1 px is 0.45 in. That is why native resolution matters here.

## What the literature says
- **Several frames beat one.** TrackNetV6's appendix: YOLOv7 single frame recall 0.56,
  F1 0.70 on fast badminton, against 0.96 for its own net, "severe missed detections under strong motion blur" [S].
- **Resolution matters for position.** Uplifting Table Tennis (2511.20250), same V100, within 2 px / 5 px / 10 px: Segformer++ B0 1920x1088 75.0 / 85.9 / 90.3 %, B2 1600x896
  75.0 / 87.1 / 91.8, WASB 1280x704 72.4 / 87.4 / 91.3, ViTPose 1152x640 38.0 / 50.3 / 52.1 [S].
- **Label the middle of the streak.** BlurBall: moving labels from the front to the middle raised F1 for every model tried (TrackNetV2 90.4 -> 91.6, WASB 95.6 -> 96.0).
  Streak length error 1.2-1.5 px, angle 6.5-7.3 deg for half length > 3 px, 1.5 M parameters, 72-79 FPS on a 2080 Ti at 512x288 [S]. Length and angle come
  from PCA of the heatmap, so no sign. It fails at bounces (streak isn't straight) and on white look-alikes [S].
- **Signed frame differences** (TrackNetV5): recall 0.9225 (V4) -> 0.9797, F1 0.9859, 117 GFLOPs, 114 FPS on a T4 with 3 outputs per pass [S, preprint, single group].
- **Background as input:** TrackNetV3 on badminton: F1 97.03 -> 97.44 with it, 98.56 after mixup and track repair, 25 FPS [S]. RacketVision (2511.17045): with it, 4 frames, best distance error
  1.5-3.4 px on three sports [S]. My small test saw none.
- **Occlusion:** TOTNet masks the ball in the target frame while training: full-occlusion RMSE 37.3 (WASB) -> 7.2 px on its own TTA set with optical flow; 8.65 M, 28 FPS [S].
- **Domain shift is the real danger.** A YOLOv8 shuttle detector: F1 0.86 in similar places, 0.70 in unseen ones, recall falls once the box is under 20 px [S, 2603.06691].
  TrackNet V1 tennis -> badminton: recall 22.9 % [S].
- **Fast moving objects (blur as signal):** FMODetect 20 fps at 600x960 on a 1080 Ti, recall 0.97 on TbD but 48.8 % / precision 84.9 % on the FMO set [S].
- **Published numbers do not compare across papers:** WASB is F1 91.6-93.1 on badminton in its own paper, 90.1 and 94.7 on the two badminton sets in TrackNetV6's appendix.

### Family table
| Family | Size, speed (source's hardware) | Licence | Verdict |
|---|---|---|---|
| TrackNetV2 | 11.3 M, 112 GMAC at 512x288 [M] | V3 repo MIT | 6x the work of ours at 1/14 of the pixels |
| TrackNetV5 | 117 GFLOPs, 114 FPS T4 | no repo found (404) | borrow signed difference idea only |
| TrackNetV6 (ICMR 2026) | 35.8 M light, 183 FPS; 58 M full, 86 FPS | repo without a licence file seen; demo only, no training code | don't use code or weights |
| WASB | 1.5 M, 16-35 FPS step 1 | MIT | good baseline, heavy full-res branches |
| BlurBall | 1.5 M | MIT code; paper CC BY-SA; data on the uni's cloud | best source for labels and real blur tests |
| TOTNet | 8.65 M | MIT; TTA data by signed request | borrow the occlusion masking |
| YOLO26n | 2.4 M, 1.7 ms T4, 38.9 ms CPU at 640 | AGPL-3.0 | no |
| D-FINE-N | 4 M, 2.12 ms T4 at 640 | Apache-2.0 | usable for robot/HIVE boxes, not the ball |
| RF-DETR Nano..Large | 30.5 M, 2.3 ms T4 at 384 | Apache-2.0 (Atto/Femto/Pico/XL/2XL are PML 1.0) | same |
| DEIMv2 | Pico 1.5 M, 2.13 ms | own licence, non-commercial only (2026) | no |
Box detectors give no mid-exposure centre, no streak, no occlusion estimate, and at 640 px the ball is under 8 px.

## Prototype [M]
Files: `detector/nets.py`, `gen.py` (GPU data maker), `train.py`, `classic.py`, `real.py`, `bench*.py`, `parity.py`. Data: `vision/data/detector`.
- **Training data is synthetic:** 30 CC0 indoor panoramas + 6 gym frames as backgrounds; holed shaded balls (radius 3.5-20 px, up to 95 px/frame, gravity), true exposure
  integration, moving distractors, shake, flicker, gain 0.08-1.6, white balance, noise, 4:2:0, 8 bit. 70 % yellow.
- **Tests:** `val` = 6 other panoramas, `garage` = the team's two garage frames (never trained on). 1268 balls each, hit = within 4 px. The BALL renderer is the same as in
  training, so these numbers are optimistic about real balls.

| Model (garage) | P | R | F1 | Centre med / p90 | Half streak err med | Angle med |
|---|---|---|---|---|---|---|
| Classical motion, any colour | .488 | .685 | .570 | 0.64 / 2.25 px | 2.10 px | 5.7 deg |
| Classical motion + yellow | .822 | .656 | .730 | 0.62 / 2.12 | 2.02 | 6.3 |
| Net, 7000 steps | .939 | .934 | **.936** | **0.44 / 1.40** | 2.50 | 26 |
| 2000 steps: 3 frames + background | .916 | .875 | .895 | 0.55 / 1.71 | 2.67 | 37 |
| 2000: 3 frames, no background | .917 | .868 | .892 | 0.55 / 1.72 | 2.62 | 33 |
| 2000: ONE frame | .813 | .733 | .771 | 0.52 / 1.50 | 2.46 | 39 |
| 2000: half resolution | .917 | .858 | .887 | 0.83 / 2.29 | 2.78 | 38 |
| 2000: streak loss x10 | .921 | .838 | .878 | 0.68 / 1.88 | **1.58** | **9.3** |

(Classical ran on 1723 balls from the same maker with other settings; compare it loosely. One seed per row: differences under ~0.01 F1 mean nothing.)
- 7000-step net, recall by condition (garage): speed 0-20 / 20-45 / 45-70 / 70+ px a frame .956 / .954 / .901 / .863; visible 50-80 % .864, over 95 % .954; darkest gain bin .944.
- Its sigma is ranked right but about 2x too small: predicted 0.20 / 0.26 / 0.37 / 0.76, real rms 0.44 / 0.61 / 0.95 / 1.56 px. Calibrate before weighting a fit with it.

### Real footage
- **Garage sheets** (4 shots, 12 tiles, 100 ms apart, never trained on), judged by my eye, no labels: it marks every flying ball I can see, including balls behind the
  polycarbonate and in front of a white shirt, and skips resting balls. One or two doubtful marks at a crop edge.
- **Match video** (gym; its frames were training backgrounds, so not held out): flying and rolling balls found in 3 of 4 frames shown, the fourth had none, see below.
- **FMO set** (13 sequences with masks, white/dark balls, early 2200-step net, threshold 0.3): bad. Net P .02 R .17, classical P .02 R .54. Most balls are radius 2-6 px, not yellow,
  streaks longer than I trained. It is a POLLEN detector, not a general one. Not rerun with the final net.

### Failures and why
1. **A whole frame with no detections:** the video has duplicate frames (difference 0.01 against ~1.5). No motion, so the net sees nothing. 6 of 90 frames there were duplicates.
   Fix: drop them and carry real timestamps; train with uneven gaps.
2. **Streak direction random (46 deg):** I regressed a signed vector; with the sign unlearned the L1 answer is zero. Double angle -> 26 deg, loss x10 -> 9 deg (costs ~0.02 F1 at 2000 steps).
3. **Velocity head learned nothing** in every joint run (error = size of the truth). Not a label bug: trained alone it reaches ~5 px/frame in 2000 steps. The joint loss starves it. The track
   gives velocity for free, so drop it.
4. **Classical misses big slow balls:** the ball overlaps itself between frames and the 3-frame minimum hollows it (recall .49 over 15 px radius); people make its false alarms.

## Speed on this laptop [M], always with other jobs running (CPU 70-100 % busy, GPU shared at times)
| Net | GMAC | torch fp16, single call min / med | ORT CUDA fp16, arrays in and out | ORT CPU 4 / 12 threads |
|---|---|---|---|---|
| TrackNetV2 512x288 (own rewrite) | 112 | 8.5 / 10.2 ms | 12.5 | 1323 / 771 ms |
| StreakNet S, 1088x1920 | 19.3 | **5.4 / 6.3** | 8.9 | 196 / 134 |
| StreakNet S, 544x960 | 4.8 | 2.2 / 4.6 | 4.7 | 45 / 36 |
| StreakNet S, 1 crop 256 | 0.6 | 1.6 / 3.7 | 14.2 (noisy) | 6.5 / 5.5 |
| StreakNet S, 4 crops 256 | 2.4 | - / 9.5 (noisy) | 10.9 | 30 / 22 |
| StreakNet S, 10 tiles | 17.3 | - / 8.0 | 15.0 | 188 / 137 |
| StreakNet M, 1088x1920 | 44 | 8.2 / 9.0 | 13.6 | 549 / 418 |
| depthwise S, 1088x1920 | 11.9 | 5.7 / 7.1 | 13.0 | 170 / 125 |
- Tiles are no faster than the full frame. Depthwise is no faster on this GPU and only ~10 % on the CPU. Plain convs win.
- NV12 1080p upload 0.25-0.32 ms. Classical: 28-32 ms full, **5-7 ms half resolution**, 4 threads.
- p95 reached 10-40 ms under load: keep a frame queue with timestamps, never drop. Repeat the timing on an idle PC.
- ONNX fp16 on CUDA against torch fp32: centre differs 0.025 px at most (21 balls).
- onnxruntime-gpu 1.32 from PyPI is built for CUDA 13 and shares torch cu130's DLLs. TensorRT RTX EP is said to be faster than CUDA EP; not tried.
- **NPU: not tried.** Driver here is 32.0.20102.3930, above Windows ML's minimum 32.0.203.280. A GitHub report on the same chip family and driver: FP32 fails to compile, INT8 QDQ works.
  AMD's Python examples say 3.10-3.12, we have 3.14. Treat it as a bonus; GPU and CPU are enough.

## Training recipe for the product [G where not tested]
- Loss: heat BCE x |t-p|^2 (quality focal), centre L1 + Laplace NLL with sigma, double-angle streak L1 at 3-5x my first weight, log radius, visibility BCE.
- AdamW 2e-3 cosine, EMA 0.998, bf16, crops 192-256, 40-60 k steps of 64. Mine was 7000 of 32 and still improving.
- Data: render agent's 3D scenes + this 2D maker + hand-checked real garage/YouTube frames as test first, training second. Resting balls as a second heat channel (needed to count what stayed in a CELL).
- Add: rolling-shutter shear, MJPEG blocks, sharpening halos, duplicate/uneven frames, yellow non-balls (crate, tape, BIOBUZZ sign), balls touching each other, bounces, masked target frame.
- Augment by flips and transposes: each made batch can be used 3 times.
- Gate for release: labelled REAL frames, split by place. Synthetic F1 alone must not decide.

## Expected accuracy [G]
Real, unseen place, ball 15-45 px: recall 0.90-0.95 a frame, centre 0.5-1 px median. A ball is seen 15-25 frames, so losing one whole is rare. At 144 in 0.5 px is 0.06 in across the view;
lens, pose and rolling-shutter errors will be larger than the detector's.

## What the static camera gives
Median background for the CPU fallback and for resting balls; one exposure/frame-time ratio shared by all balls (streak length / track step), which checks blur and shutter; a fixed mask for screens and
crowd; crops along a predictable path. If the laptop is bumped the background must be rebuilt: watch the still-pixel residual.

## Honesty notes
- WebSearch summaries were used to find papers; numbers above were read from the papers/repos except where marked.
- I made and then deleted one empty test folder, `vision/.venv.tmp-detector-check`, through Python. The later hook text says not to delete by other means; nothing else was deleted.
- Added to the shared venv: onnxruntime-gpu 1.32.0, onnx, onnxscript.

## Sources
- WASB https://arxiv.org/abs/2311.05237, code (MIT) https://github.com/nttcom/WASB-SBDT
- BlurBall https://arxiv.org/abs/2509.18387, code (MIT) https://github.com/cogsys-tuebingen/blurball
- TOTNet https://arxiv.org/abs/2508.09650, code (MIT) https://github.com/AugustRushG/TOTNet
- TrackNet V1 https://arxiv.org/abs/1907.03698, V3 https://people.cs.nycu.edu.tw/~yushuen/data/TrackNetV3.pdf (code MIT https://github.com/qaz812345/TrackNetV3)
- TrackNet V4 https://arxiv.org/abs/2409.14543, V5 https://arxiv.org/abs/2512.02789, V6 https://dl.acm.org/doi/10.1145/3805622.3810690 (page blocked; read the appendix in https://github.com/Gi-gigi/TrackNetV6)
- MonoTrack https://arxiv.org/abs/2204.01899, DeepBall https://arxiv.org/abs/1902.07304, RacketVision https://arxiv.org/abs/2511.17045
- Uplifting Table Tennis https://arxiv.org/abs/2511.20250, One-shot shuttle https://arxiv.org/abs/2603.06691
- FMODetect https://arxiv.org/abs/2012.08216, Temporal Shift https://arxiv.org/abs/1811.08383, SPD-Conv https://arxiv.org/abs/2208.03641 (search summary only)
- YOLO26 https://docs.ultralytics.com/models/yolo26/ and https://arxiv.org/abs/2606.03748; D-FINE https://github.com/Peterande/D-FINE
- RF-DETR https://github.com/roboflow/rf-detr; DEIMv2 https://github.com/Intellindust-AI-Lab/DEIMv2 (LICENSE.md, 2026)
- ORT CUDA EP https://onnxruntime.ai/docs/execution-providers/CUDA-ExecutionProvider.html, TensorRT RTX EP https://onnxruntime.ai/docs/execution-providers/TensorRTRTX-ExecutionProvider.html
- Windows ML EPs https://learn.microsoft.com/en-us/windows/ai/new-windows-ml/supported-execution-providers, NPU report https://github.com/amd/RyzenAI-SW/issues/413, https://ryzenai.docs.amd.com/projects/WinML/en/latest/installation.html
