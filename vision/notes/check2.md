# check2: skeptic on detector, render, runtime (2026-12-30)

M = measured by me, S = read in the primary source, E = judged by my eye. Scripts and raw results: `scratchpad/shotcam/check2/`.
Every timing was taken with other jobs on the PC (CPU 54-79 % busy, GPU anywhere from 15 to 100 %).

## The test I built
The videos agent's 966 checked real POLLEN + 287 checked non-balls (739 frames, 56 clips, 44 videos with balls). I read the neighbour frames
from the raw clips (30 fps spacing; every middle frame matched its jpg) and ran all trained nets on them. `realrun.py`, `ana.py`.
Limits: labels are MOVING yellow balls a colour + motion scanner found, so faint balls are missing and recall is optimistic; box centres are good to 2-3 px.

### Recall on the real balls (hit = inside 8 px or half the long side) M
| Net | thr 0.3 | thr 0.5 | detections a frame at 0.5 |
|---|---|---|---|
| 3 frames + background, 7000 steps (long2) | .925 | .836 | 6.3 |
| 3 frames + background, 2000 | .927 | .853 | 6.6 |
| 3 frames, no background, 2000 | .930 | .832 | 3.9 |
| ONE frame, 2000 | .732 | .438 | 8.6 |
| half resolution, 2000 | .884 | .712 | 4.2 |
| render agent's one-frame net (renders only) | .828 | .611 | 15.9 (also finds resting balls) |
- Strict 4 px to the box centre, long2: .857 / .798.
- Precision, static clips (563 frames), 120 / 60 random unlabelled detections judged by eye: long2 at 0.5 about .68; one-frame net at 0.5 about .72; render net at 0.5 about .88,
  at 0.2 about .57 (recall there .908). What fires falsely: NECTAR, shirts, score graphics, dark edges, blue plastic.
- So today's nets are far from "recall .90 at precision .95".
- The 14 `hold` videos (static ones): long2 .894 / .808. Washed-out hall A7Wx is the worst: 17 of its balls missed.

### Whole flights (24 clips, 202 rise-and-fall tracks near 1 g; 6 were wheels, a sock, a shirt, a hopper: removed by eye) M
- 6+ detections: 194 of 196 at threshold 0.3 (99.0 %, 95 % interval about 96.4-99.9); 181 of 196 (92.3 %) at 0.5. Tracks have only 12 usable frames in the median.
- Recall by speed in ball widths a frame (thr 0.5): 0.5-1: .934, 1-2: .865, over 2: .623. Slow balls near the top are the EASY ones; fast streaks are lost.
- Streak x10 net: angle against the track's direction 7.2 deg median (p90 28) on 1078 real balls moving 20+ px a frame; the x1 net 22.5. But at 0.5 it finds 30 % of the fastest balls (x1 net: 62 %).
- Predicted streak length / track step inside one frame with 2+ balls: median relative spread .31 (x10) and .49 (x1); within 10 % in 14-18 % of frames.

### Centres M/E
- Against a chroma-moment centre, 516 balls found by all nets: 3 frames 2000 steps 0.89 px, half resolution 1.26 (paired bootstrap 95 % of the gap 0.28-0.46), long2 1.08, one frame 1.17.
- Against my own blind hand labels, 17 balls 15-45 px: long2 1.65 px, half resolution 2.65. My labels sit about 1.5 px higher than every net, so part of that is me.
- Sigma of long2: predicted .28 / .39 / .55 / .92, real rms 1.31 / 1.60 / 2.13 / 3.28 (reference noise included). Factor 3.6-4.7, near constant: one scale factor would do most of it.

### Copies of frames M
- Match clip at 40 s: 16 copies in 90 frames. Balls counted next to copies 63 -> 73 after dropping; empty frames 17 of 88 -> 10 of 72.
- Labelled balls with a copy in the triple: 99 of 104 found as is, 101 after dropping. One good neighbour is usually enough.

### INT8 M
- Static QDQ of long2 (per channel, minmax, 192 calibration crops), CPU provider, held-out synthetic crops: centre moves 0.10 px median, 0.37 p99, F1 .942 -> .927; last conv left in float: .944, 0.06 px.
- The NPU itself was not run. S: issue 413 says FP32 fails to compile and INT8 QDQ runs, on the HX PRO 370 with the driver this PC has; it reports no accuracy.

## Render M
- Ablation retrained (1000 images, 1200 steps, seeds 0/1), judged on the 966 balls + 287 look-alikes:
| Set | recall at 20 detections a frame | recall when 10 % of look-alikes fire | AUC against look-alikes | AP on their 35 balls |
|---|---|---|---|---|
| full | .734 / .814 | .689 / .855 | .893 / .922 | .716 / .768 |
| no distractors | .728 / .716 | .695 / .755 | .885 / .910 | .768 / .828 |
| no webcam model | .423 / .505 | .577 / .594 | .814 / .828 | .541 / .633 |
- The webcam model holds up on 44 videos. Distractors: better on average, but one seed shows nothing.
- Label centre against rendered coverage: streaks under 25 px fine (0 of 241 over 0.5 px); 25-50: 6 of 56 over; 50-100: 10 of 13 over, median 0.6, max 0.98. Cause (G): rolling shutter and
  gravity make the ball spend uneven time along the streak. Not a bug, but the centroid is not the mid-exposure point.
- Renderer's own CELL corners against the localize agent's hand picks: garage69 fit rms 3.8 px, max 7.6; garage196 3.0; match20 2.7. Each rim predicted from the others: median 5.3 / 5.4 / 3.3, p90 6.5-9.4.
- 320 px crops of a 1080p view, 16 spp, webcam model, jpeg: Radeon 1599 a minute with 1 crop a scene, 3389 with 6; RTX (busy) 1714 / 2219. No ghost pass, no neighbour frames, no label step.

## Runtime
- M, 0.53 M net, 640 crop, DirectML: RTX p95 2.3-7.8 ms (last three runs, GPU nearly free), 10.6-17.7 with others on it, 56 once. Radeon p95 8.2-12.8 (one paced run 168).
- M, ready times with files already in the disk cache: CPU int8 0.53 s, DirectML 0.8-3.7 s.
- M, int8 640 crop, 4 CPU threads, paced 30 fps: p95 21.4 ms, 1 of 75 late, on this 24-thread CPU at 68 % load. 320 crop: p95 5.7.
- M, whole 1080p path on the RTX (JPEG decode, upload, colour, net, peaks): see `fullbench.py`; best single frame 16.8 ms, p95 31-45.
- M, `onnxruntime.dll` (all three builds) imports MSVCP140, MSVCP140_1, VCRUNTIME140, VCRUNTIME140_1. S: ORT's install page asks for the Visual C++ 2019 runtime. Not part of Windows. Ship the four DLLs too.
- **The webcam's own USB descriptors are public** (S, two probes of other ASUS laptops with the same 3277:0059): MJPEG 1920x1080 at 30 and 15 fps; uncompressed 1920x1080 at 5 fps only,
  1280x720 at 10. Camera controls bitmap 0x0024000e: auto-exposure mode, auto-exposure priority, exposure time absolute; NO focus control, manual or auto. So: 1080p30 is MJPEG, exposure is settable
  (range not in a descriptor), focus is fixed. Priority is the low-light frame drop: switch it off.
- S: DeviceTimestamp is "set on media samples created by a media source for a capture device", QPC epoch, 100 ns. "Every sample" is not promised.
- S: Studio Effects can be set by any app; Microsoft describes setting blur OFF at stream start. Not tried here.
- Claude CLI: every flag exists in today's docs; `--bare` ignores the plan login. The combination was not run (this job's shell refuses the command).

## Not tested, and why
Camera behaviour (camera must stay off), second laptop, clock offset over a session (no robot), 20K-frame curve, real fine-tuning, Radeon render + RTX train side by side (GPU too noisy), streak loss at 3-5x with
full training (started, stopped at about 1000 steps: 2 h at the speed left over).

## Sources
- https://linux-hardware.org/?probe=2b5056fe92&log=lsusb and https://linux-hardware.org/?probe=f729d398f3&log=lsusb (USB descriptors), https://github.com/archledger/irlume/pull/1573 (MJPG 1080p decoded from this camera)
- https://learn.microsoft.com/en-us/windows/win32/medfound/mfsampleextension-devicetimestamp
- https://learn.microsoft.com/en-us/windows/apps/develop/windows-integration/studio-effects (2026-12-18)
- https://learn.microsoft.com/en-us/windows-hardware/drivers/stream/uvc-camera-implementation-guide
- https://learn.microsoft.com/en-us/windows/win32/api/strmif/ne-strmif-cameracontrolproperty
- https://learn.microsoft.com/en-us/windows/ai/new-windows-ml/supported-execution-providers , https://github.com/amd/RyzenAI-SW/issues/413
- https://onnxruntime.ai/docs/install/ , https://code.claude.com/docs/en/cli-reference , https://code.claude.com/docs/en/headless
