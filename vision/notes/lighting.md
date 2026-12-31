# Shot Cam: lighting, exposure, blur, image formation (2026-12-29)

M = measured here, S = a source says it, C = computed, G = guess. The webcam was never opened, so nothing here is measured on it.

## Short answer
- Lock the camera: exposure -7 (1/128 s), gain set once, white balance and focus manual, anti-flicker 60 Hz, backlight compensation off, Studio Effects off.
- Go to -8 (1/256) only with lots of steady light (daylight or a lamp without flicker). Go to -6 only when it is too dark, or add a lamp.
- Never leave auto exposure on: at 1/30 s a 300 in/s ball is a streak 3.6 balls long with 28% of the ball's colour in it, and in the dark the camera may also drop frames.
- A pixel's time depends on its row. Ignoring that costs up to ~6 in of ball position (20 ms readout, 300 in/s, full height).
- Train on images made in linear light: blur, then noise, then colour/tone/compression. `vision/py/isp.py` does it. Blurring display values made streaks 35% too weak against the team's real gym video.

## The camera (what Windows says, no opening)
- M: "ASUS FHD webcam" USB\VID_3277&PID_0059&MI_00, beside "ASUS IR camera" MI_02. ProArt P16 H7606WP. Driver = Microsoft usbvideo 10.0.26100.10248, no ASUS filter driver listed.
- S: vendor 3277 = Shinetech; same module in Zenbook S14/S16, ProArt P16/PX13 (186 probes on linux-hardware.org). No public dump of its controls: the site's usb log is hidden. Sibling 3277:009e needed a kernel fix for its power-line control.
- Unknown: exposure range, whether gain is settable, focus (probably fixed), lens, readout time, sensor.

## Exposure control on Windows
- S (Microsoft): KSPROPERTY_CAMERACONTROL_EXPOSURE is a LONG, log2 seconds: -5 = 1/32, -6 = 1/64, -7 = 1/128. Range and default are up to the driver.
- S (UVC 1.5, 4.2.2.1.4): the camera itself takes 100 us units. So through Windows' normal interface only powers of two are reachable: 1/120 exactly is not. Manual exposure is limited by the frame interval. Setting it in auto mode is refused.
- S: a CamControl developer measured a camera whose real exposure was ~10x the nominal one. So measure it, don't believe it.
- S (Microsoft): AUTO_EXPOSURE_PRIORITY 0 = the frame rate must stay constant; it is "Low Light Compensation" in the property page; only valid in auto mode. POWERLINE_FREQUENCY 0 off, 1 = 50 Hz, 2 = 60 Hz, 3 auto (not on UVC 1.1).
- S (Chromium source): sets the power line through IKsPropertySet after QuerySupported; exposure through IAMCameraControl; auto framing off through IMFExtendedCameraController + KSPROPERTY_CAMERACONTROL_EXTENDED_DIGITALWINDOW = MANUAL (also BACKGROUNDSEGMENTATION, EYEGAZECORRECTION).
- S (Microsoft): Studio Effects "automatic framing" crops and zooms to follow a person. This PC has an NPU, so it may be there. It would ruin the camera's calibration: must be off, and checked.

### OpenCV traps (read in the 5.x source)
- MSMF: `set(CAP_PROP_AUTO_EXPOSURE, 0)` writes exposure VALUE 0 (= 1 s) with the manual flag. Don't call it. `set(CAP_PROP_EXPOSURE, -7)` alone already switches to manual.
- MSMF: `get(CAP_PROP_AUTO_EXPOSURE)` compares the exposure value with the flag, so it's wrong. And `readComplexProperty` calls GetRange into the same variables after Get, so `get(CAP_PROP_EXPOSURE)` returns the DEFAULT, not the present value. Readback through MSMF proves nothing.
- MSMF: manual white balance is `CAP_PROP_TEMPERATURE` (kelvin); `WB_TEMPERATURE` and `AUTO_WB` aren't handled, so there's no way back to auto.
- DSHOW: `AUTO_EXPOSURE` 1 = auto, anything else manual (0.25/0.75 are V4L2 habits; issue 17019). EXPOSURE is written with flags 0, neither Auto nor Manual, so set AUTO_EXPOSURE 0 first; WB_TEMPERATURE and AUTO_WB work.
- So: use our own control code. `scratchpad/shotcam/lighting/camctl.py` (ctypes, no packages) reads ranges, locks, and sets power line and exposure priority. Its COM calls work (tested on the audio input list only). Property numbers 13 and 19 checked in the Windows SDK's ksmedia.h.
- OpenCV's NV12 -> BGR uses BT.601 and repeats chroma instead of smoothing. UVC's default matrix is BT.601 with BT.709 primaries, so that's right unless the camera's descriptor says otherwise.

### Setup order
1. Studio Effects off. 2. Exposure priority 0, power line 60 Hz (still in auto). 3. Let it settle 2 s on the HIVE. 4. Freeze focus and white balance. 5. Exposure -7, then gain so that white tape isn't clipped. 6. Read everything back; check with pixels: one step of exposure must halve the linear brightness, a second of frames must not drift, 30 real frames/s.
7. Recheck between bursts (a mean over a still patch). If the light changed, re-gain between bursts, never during one.

## Streaks (C)
Length = f * v * T / Z px. f = 1371 px for a 70 deg wide lens (G; 1186 at 78 deg, 1663 at 60). Ball: 64 px at 60 in, 38 at 100, 26 at 150, 19 at 200.

| T | balls at 150 / 220 / 300 in/s | px at 300 in/s, 60 / 100 / 150 / 200 in | px at 150 in/s, same |
|---|---|---|---|
| 1/30 | 1.8 / 2.6 / 3.6 | 229 / 137 / 91 / 69 | 114 / 69 / 46 / 34 |
| 1/64 | 0.84 / 1.2 / 1.7 | 107 / 64 / 43 / 32 | 54 / 32 / 21 / 16 |
| 1/128 | 0.42 / 0.61 / 0.84 | 54 / 32 / 21 / 16 | 27 / 16 / 11 / 8 |
| 1/256 | 0.21 / 0.31 / 0.42 | 27 / 16 / 11 / 8 | 13 / 8 / 5 / 4 |
| 1/512 | 0.10 / 0.15 / 0.21 | 13 / 8 / 5 / 4 | 7 / 4 / 3 / 2 |
| 1/1000 | 0.05 / 0.08 / 0.11 | 7 / 4 / 3 / 2 | 3 / 2 / 1 / 1 |

- Only motion across the view counts. Balls (not px) don't depend on distance.
- The ball's share of the colour in the streak's middle = min(1, 1 / balls). At 1/128 the middle is always full colour. At 1/30 it's 28%.
- Between frames a 300 in/s ball moves 10 in: 137 px at 100 in. Detection must not assume overlap.

## Rolling shutter (C)
- Row y opens at t0 + y * readout / height. Middle of what it saw = that + T / 2. Position error of ignoring it at 300 in/s: 3 / 6 / 9 in top to bottom for 10 / 20 / 30 ms readout.
- S: measured row times elsewhere: 0.0154 ms (IP camera), 0.0394-0.0417 ms (others) (Smid 2017); 0.00658 ms (phone, 2026). 1080 rows: 7 to 45 ms. A 30 fps camera can't exceed 33.
- How to get ours without equipment: (a) lamp bands: band pitch in rows = 1 / (120 * row time), at a short exposure; (b) make it a free number in the ball-flight fit. isp.py's test recovers the pitch.

## Lamp flicker (C, tested in isp.py)
- Share of the lamp's flicker left as bands = |sin(pi f T) / (pi f T)|:

| | 1/32 | 1/64 | 1/128 | 1/256 | 1/512 |
|---|---|---|---|---|---|
| 120 Hz (US) | 6% | 6.5% | 6.6% | 68% | 91% |
| 100 Hz | 4% | 20% | 26% | 77% | 94% |

- So 1/128 is the fastest step that nearly hides US mains flicker. A 40% lamp gives 2.6% bands there, 27% at 1/256.
- 120 Hz at exactly 30 fps = 4 cycles a frame: bands stand still (they look like the scene; background subtraction ignores them). At 29.97 they crawl, one pitch per 8 s. 100 Hz jumps a third of a pitch every frame.
- S (PNNL): incandescent 6-10%, other lamps usually 20-45%, some LEDs 100% ("percent flicker"); some LED A-lamps as bad as magnetic fluorescent. Sodium: no number found; G 50-100%.

## How much light (C on G sensor: 1.4 um, f/2, QE x filter 0.25, 2 e read noise)
Electrons of a white sheet, and signal/noise of an 18% grey pixel:

| lux | 1/32 | 1/128 | 1/256 | 1/512 |
|---|---|---|---|---|
| 10 near dark | 78, 3.2 | 19, 1.2 | 10, 0.7 | 5, 0.4 |
| 100 dim garage | 775, 11.6 | 194, 5.5 | 97, 3.7 | 48, 2.4 |
| 300 workshop | 2326, 20 | 581, 10 | 291, 6.9 | 145, 4.7 |
| 500 school gym | 3876, 26 | 969, 13 | 484, 9 | 242, 6 |
| 5000 by an open door | clipped | clipped | 4845, 29 | 2422, 21 |

- Good to 1/128 from ~100 lux, 1/256 from ~500. Under ~50 lux: ask for a light rather than a longer exposure.
- S: gym 300-500 lux, workshop 300-750, indoor parking 50-100 (secondary tables of IES values).

## Colour (C with isp.py; HSV on OpenCV's scale, H/S/V)
| light, white balance | POLLEN | wood | white | POLLEN 30% over tile (long streak) |
|---|---|---|---|---|
| 6500 K, right | 27/216/136 | 18/121 | -/3 | 28/78 |
| 2700 K, right | 26/165/140 | 15/101 | -/5 | 28/66 |
| 2700 K, 70% corrected | 22/194 | 14/150 | 16/77 | 20/129 |
| 2700 K, daylight balance | 17/254 | 13/230 | 16/192 | 16/222 |
| sodium, as good as it gets | 22/84 | 11/57 | -/10 | 26/40 |
| sodium, uncorrected | 14/255 | 12/254 | 17/247 | 14/254 |
| blue stage light, uncorrected | 41/152 | 110/70 | 111/142 | 106/115 |

- One fixed yellow range can't work: hue runs 14-41 and under sodium everything is the same colour. A detector needs motion and shape; colour helps, and must be relative to the scene's own light.
- M: gym floor is grey-green, floor boards, BIOBUZZ banner, FLOWER rims and wheels are all yellow in the match video.
- M: a colour threshold also shortens streaks: the same gym balls gave 20 ms exposure by threshold, 31 ms by half-height in linear light.
- NV12/YUY2 colour is half resolution (NV12: quarter the samples): a 19 px ball has ~70 colour samples, its edge colour is mixed over 2 px. Take position from luma.
- Clear CELL plastic adds reflections of lamps and dims the ball; `expose(front=...)` puts a layer in front.

## Does isp.py look like the real thing? (M, on the team's two phone videos; not the webcam)
- 10 physics checks pass (`python vision/py/test_isp.py`): streak length = v T, light kept, rows timed right, band pitch and depth, photon noise, greys, NV12 = OpenCV, tone inverse, auto exposure hunting.
- Gym match video, 15 clean flying balls. Exposure fitted on half (1/32 s) and brightness; the other 6 usable ones predicted only from speed:

| | length error, median abs | peak yellow, sim / real | hue / sat / value error |
|---|---|---|---|
| isp.py (linear) | 1.5 px of 17-46 | 1.01 | 1.5 / 7.5 / 8 |
| blur on display values, own best brightness | 2.7 px | 0.65 | 3.5 / 24.5 / 19 |

  Width: 1.4 px narrow (the width came from the same ball, so it's not a prediction). The ball in flight had to be 1.63x brighter than balls lying on the floor: not explained (lamp from above, clipped highlights, phone tone mapping).
- Background statistics after fitting 7 camera numbers by random search, sim vs real: noise in flat patches within 0.1 grey levels in the gym (0.18/0.56/0.52/0.59/0.22/0.16 vs 0.18/0.60/0.58/0.67/0.24/0.16 at levels 35..185); garage within ~2x (0.98 vs 0.56 at 155). Spectrum rms 0.22 (garage), 0.37 decades (gym, sim loses mid detail; its input was already blurred once). It's a fit, not a test.
- The gym video repeats some frames (30 fps file, fewer real pictures). Any video tool must drop repeats before taking speeds.
- Pictures: vision/data/lighting/lights.png, streaks_real_sim_gammablur.png, match_crops.png.
- Speed: ~1.1 s for 1080p, 0.2-0.3 s for a 640 crop on this busy PC, one process. Too slow to run live in training: make crops ahead, or port to torch.

## What the papers say about training
- Rim 2022 (blur synthesis, tested on real blur): averaging frames in display space 30.12 dB, in linear 30.90, + noise 31.77, + clipping, Poisson noise and ISP 32.06; real training data 32.53.
- Yoshimura 2023 (detection in the dark and blur): changing brightness/colour after the ISP gives 19.3 AP with their simplest gamma ISP, before it 40.9, with the right noise 44.6. Adding blur without putting its noise back: 43.4, with it 45.3. (An elaborate black-box ISP with ordinary augmentation: 46.8; their best: 48.3.)
- Carlson 2018 (synthetic cars -> real): sensor effects +6.5 AP (54.6 -> 61.1), GTA +2.1. Extra gaussian noise alone: about nothing or worse.
- Carlson 2019: random sensor effects can hurt (KITTI -2.1), effects fitted to the target camera +1.7, Cityscapes +5.4. So measure the webcam, then randomise around it.
- Tremblay 2018: light changes matter most (fixed light 73.7 -> 67.6), textures 69.0; a little real data on top: 98.5 vs 96.4 for real only.
- Hinterstoisser 2019: blur and random light colour matter most of the simple effects.
- Liu 2019: going from render to camera costs about what going from camera to camera costs.
- Brooks 2019: noise levels to sample: shot log-uniform 0.0001-0.012, log read = 2.18 log shot + 1.20 +- 0.26; tone = smoothstep; gains red 1.9-2.4, blue 1.5-1.9.
- Wei 2020: in very low light add row noise and long-tailed read noise to Poisson-Gaussian.
- Buckler 2017: vision needs demosaicing and gamma; the rest of the ISP matters little.
- Afifi 2019: wrong white balance costs ImageNet classifiers ~10% accuracy in most cases; augment with real WB errors, not hue jitter.
- Gossard 2025 (BlurBall): label the MIDDLE of the streak, plus length and angle: F1 up for all 8 detectors (TrackNetV2 90.4 -> 91.6, WASB 94.2 -> 95.8). Length error 1.2 px, angle 6.8 deg, 1.5 M parameters.
- Rozumnyi 2017: a streak gives the speed and the exposure from one frame.

## For the build
1. Render linear, spin the ball during the exposure (real streaks have no hole stripes, ours without spin do), blur by exposure + rows in `expose`, then `sensor` + `develop`.
2. Randomise with `random_light` / `random_camera` (8 kinds of light), but weight exposures 1/64-1/512: that's what we lock. Keep 10-20% at 1/30 for YouTube and phones.
3. Labels: streak middle, length, angle, and the row for the time.
4. When the camera may be turned on: 5 minutes to measure exposure steps, row time (bands), noise against brightness (photon transfer), black level; put them in `Camera` and narrow the random ranges.

## Sources
- UVC 1.5 spec, USB-IF, 2012-08-09: https://www.usb.org/document-library/video-class-v15-document-set
- Microsoft: [exposure](https://learn.microsoft.com/en-us/windows-hardware/drivers/stream/ksproperty-cameracontrol-exposure), [exposure priority](https://learn.microsoft.com/en-us/windows-hardware/drivers/stream/ksproperty-cameracontrol-auto-exposure-priority), [power line](https://learn.microsoft.com/en-us/windows-hardware/drivers/stream/ksproperty-videoprocamp-powerline-frequency), [Studio Effects](https://support.microsoft.com/en-us/windows/ai/ai-features/windows-studio-effects)
- OpenCV 5.x [cap_msmf.cpp](https://github.com/opencv/opencv/blob/5.x/modules/videoio/src/cap_msmf.cpp), [cap_dshow.cpp](https://github.com/opencv/opencv/blob/5.x/modules/videoio/src/cap_dshow.cpp), [issue 17019](https://github.com/opencv/opencv/issues/17019) (Apache 2.0)
- Chromium [DirectShow](https://chromium.googlesource.com/chromium/src/+/refs/heads/main/media/capture/video/win/video_capture_device_win.cc) and [Media Foundation](https://chromium.googlesource.com/chromium/src/+/refs/heads/main/media/capture/video/win/video_capture_device_mf_win.cc) capture (BSD)
- [linux-hardware 3277:0059](https://linux-hardware.org/?id=usb:3277-0059), [Lenovo/Shine power line patch](https://patchwork.kernel.org/project/linux-media/patch/20240108-shine-v1-1-9d7b03a1a901@chromium.org/), [Kurokesu exposure table](https://www.kurokesu.com/blog/uvc-camera-exposure-timing-in-opencv-on-windows), [CamControl](https://github.com/EthanBlake417/CamControl)
- Brooks 2019 [1811.11127](https://arxiv.org/abs/1811.11127) + [code](https://github.com/timothybrooks/unprocessing); Wei 2020 [2003.12751](https://arxiv.org/abs/2003.12751); Rim 2022 [2202.08771](https://arxiv.org/abs/2202.08771); Yoshimura 2023 [2210.16046](https://arxiv.org/abs/2210.16046)
- Carlson 2018 [1803.07721](https://arxiv.org/abs/1803.07721), 2019 [1809.06256](https://arxiv.org/abs/1809.06256); Tremblay 2018 [1804.06516](https://arxiv.org/abs/1804.06516); Hinterstoisser [1710.10710](https://arxiv.org/abs/1710.10710), [1902.09967](https://arxiv.org/abs/1902.09967); Liu 2019 [1912.03604](https://arxiv.org/abs/1912.03604); Buckler 2017 [1705.04352](https://arxiv.org/abs/1705.04352); Afifi 2019 [1912.06960](https://arxiv.org/abs/1912.06960)
- Gossard 2025 [2509.18387](https://arxiv.org/abs/2509.18387); Rozumnyi 2017 [1611.07889](https://arxiv.org/abs/1611.07889); Huang 2019 TrackNet [1907.03698](https://arxiv.org/abs/1907.03698)
- Smid 2017 [1902.11084](https://arxiv.org/abs/1902.11084); Vierinen 2026 [2605.29118](https://arxiv.org/abs/2605.29118); [Sheinin patent US11212459](https://patents.google.com/patent/US11212459) (whole flicker periods cancel; the papers themselves didn't download)
- [PNNL flicker 2016](https://www.energy.gov/sites/prod/files/2016/03/f30/characterizing-photometric-flicker.pdf), [flicker review](https://www.energy.gov/eere/ssl/articles/flicker-review-temporal-light-modulation-stimulus-responses-and-measures), [CALiPER 3.1](https://www.energy.gov/sites/prod/files/2015/01/f19/caliper_retail-study_3-1.pdf); [light levels](https://archtoolbox.com/recommended-lighting-levels)
