# Shot Cam: the renderer

## The product renderer, `vision/train/` (2026-12-30, M)
`render.py` (GPU engine), `trace.glsl` (path tracer), `isp.glsl` + `isp_gpu.py` (lamps, webcam), `scenes.py` (everything in the room, from `shotcam/field.json`), `rooms.py` (39 + 7 panoramas, prints), `crops.py` (triples for the ball net),
`corners.py` (views for the corners net), `player.py` + `balls.py` (bursts, tips for the rehearsal), `shards.py` (reader), `check_labels.py`, `look.py`, `side.py` (real against rendered). Formats: `vision/train/FORMAT.md`.
- **The room is traced once, the flying balls are laid over it** in every frame of a triple. So nothing flickers but the sensor noise, and a triple costs little more than one picture. Where people or a HIVE move, everything is traced again.
- **All pixels share their sample pattern.** Random samples per pixel became coloured speckle behind the Bayer filter: balls looked like sand. The pattern's mean must be exactly 0, else every label is off by up to 0.2 px (`jitter()`).
- What made rendered balls look real, measured against 300 real `dev` balls (median Lab of the ball, and ball minus its ring; ordinary, warm, glare light): real L 80, b 61, dL 26, db 53. crops-v1 68 / 53 / 17 / 43, crops-v2 from shard 100 on 82 / 60 / 24 / 43.
  It took: no per-pixel noise, balls 1.2-1.9x brighter than a matt ball would be, a bright inside (0.6-1.0), exposure at 40-66 % grey, more colour. Judge on 200 rooms or more: 40 rooms once said 72 / 62 where 400 said 66 / 40.
- Checked against the product's own code: `search.find` + `flight.fit` on evidence made from `Player`'s truth gave 8 of 8 balls back, crossing height within 0.09 in, rms under 0.04 px. `hive.refine` from the true pose, 21 rooms: corners 0.5-0.6 px too HIGH on average
  (light from above fades the ribs' lower edges; without lamps, only even light, the mean is 0).
- **Below-normal priority starves a process here** (0.02 of a core while the PC is at 100 %): long renders run at normal priority.
- Glare (`isp_gpu.add_glare`): eight kinds, strength 1-3. A lamp's image in a clear sheet is .3 / 1 / 5 white sheets x .7-2 (Fresnel, thin sheet; a bare tube straight on is about 7, a guess). `plain` = ordinary light with no added lamp in the picture or mirrored in a CELL; lamps in the background photo stay.
- Real sheets throw a lamp back as many flecks and broken lines, hardly ever as a clean image (seen in new real videos). `crinkle` does that, a bit coarser than real; `mirror` gives big white patches: harsh, not typical.
- `data/render/light-test`: 40 warm + 72 glare bursts, each with a `-plain` twin (same room, webcam, throws). Judging only, seeds 700000-700039 and 710000-710071. In 9 twins over 5 % of the CELL is still blown out, by bright spots of the background photo.
- `balls.py` until 12-30 17:54: walls only stopped balls that were "in", so short balls rose into the CELL from outside and balls falling back from the opening could drop through it. In light-test: 1 ball out through a wall (`walls.tsv`), 10 short ones in from outside (`walls-from-outside.tsv`), no bounced one.
- Pink instead of white where a lamp clips: the gain could fall to .7 of full scale, so green clipped early. Fixed 12-30 14:22 (`expose`, floor 1). crops-v1, crops-v2, corners-v1 and the first 15000 of crops-glare were made before that (5 % of 1431 glare crops are pink).
- Freeze the code, look at the frozen file, and only then launch the long run: light-test ran 10 minutes on old code because both went off together.
- `corners.py` died 3 times out of 10 runs with a segmentation fault (free memory was under 1 GB; cause not found). Finished shards are safe: run it in parts of 750 with their own seed and `--first`.
- Panoramas were mirrored in the prototype (text ran backwards). Fixed here.
- `vision/py/isp.py` `random_camera()` passes its positional arguments one off since `ccm_miss` came in: black = 0.8-1.4, codec = the quality number. `isp_gpu.module()` is the right version; nothing else in `vision/` calls the broken one.
- `Hive(build=crooked(rng, .15))`: each rib moved and bent on its own, corners 0.15 in off.
- Speed on the Radeon beside other jobs: 470-720 triples a minute, 190 corner views a minute (four rooms a wait), `Player` 0.25-0.6 s a frame.

# The prototype and the comparison (2026-12-29)
M = measured here, S = a source says so, G = my guess.

## Recommendation
**Use our own GLSL analytic path tracer (moderngl compute shader).** A working prototype is in `vision/py/render_proto/`:
`trace.glsl` (path tracer), `isp.glsl` (webcam model), `shotsim.py` (scene, camera, labels), `gen.py` (dataset writer),
`check_truth.py`, `bench.py`, `nvpython.c`. Install = moderngl + glcontext, 0.15 MB, MIT, wheels for Python 3.14 (M).
- Every sample ray has its own time: exposure position + pixel row x sensor readout. So motion streaks, ball spin and rolling
  shutter are exact, not N blended frames, and cost nothing extra.
- Balls, bars, tubes and panels are formulas, not meshes: new scene = 6 small buffers, no BVH/shader rebuild.
- Labels come out of the same formulas: center at mid exposure, both streak ends, radius, depth, share of the ball visible (counted ray
  by ray in the shader), coverage mask, projected corners of all 4 CELL openings.
- Blender (Cycles) stays as the reference picture and for hero shots only.

## Speed (M). RTX 5070 Laptop / Radeon 890M, 1280x720, other jobs were using the GPU, so these are low rather than high
| Renderer | Per frame | Scene change | Notes |
|---|---|---|---|
| **Ours, RTX 5070** | 13 / 27 / 75 / 147 ms at 8 / 16 / 32 / 64 spp | 14 ms (Python) | GPU timer queries, mean of 12 scenes |
| **Ours, Radeon 890M (iGPU)** | 39 / 68 / 108 / 186 ms | 18 ms | leaves the RTX free for training |
| Mitsuba 3.10 cuda_ad_rgb, 32 spp, no denoiser | 2.1-2.8 s, 0.2 s when the kernel was cached | 0.45-1.6 s | naive port (one BSDF per object); no blur in my test |
| Blender 5.3.1 Cycles OptiX, 32 spp + denoise, blur, rolling shutter | 1.6-2.8 s (first 12.7 s) | 0.2-0.6 s | JPEG write included |
| Blender 5.3.1 EEVEE, 32 samples, blur | 0.5-2.3 s (first 47 s, shader compile) | 0.2-0.4 s | no rolling shutter in EEVEE that I found |
- 1080p: 27 / 71 / 150 ms at 8 / 16 / 32 spp. 640x360: 2.9 / 6.3 / 13.4 ms.
- **End to end, one process, with scene, webcam model, labels, JPEG:** 402-421 images/min at 720p 16 spp over 1000-image runs (239 in
  one run while another job had the GPU); 466/min at 32 spp without the ghost pass; 1514/min at 640x360 32 spp; iGPU 317/min at 720p 32 spp.
- So "thousands per minute" holds for small frames or crops, not for full 720p. What limits it, by profile: waiting for the GPU,
  decoding 8K panoramas (~1-1.8 s each, do it in a thread), 14 ms of Python per scene. Rendering only 256-320 px crops around balls
  should give several thousand a minute (G, from pixels x ms).
- Noise against a 1024 spp frame: 32.4 / 35.8 / 38.9 / 42.7 dB at 8 / 16 / 32 / 64 spp. 16 is enough: the sensor noise added after is larger.
- VRAM about 1 GB (3 panoramas at 8K), our own RAM under 1 GB.

## Compared
| | Licence | Install | Headless on Windows | Clear plastic | Area lights / HDR | Motion blur | Rolling shutter | Labels |
|---|---|---|---|---|---|---|---|---|
| Ours (moderngl 5.13) | MIT | 0.15 MB | yes, hidden context (M) | thin sheet: Fresnel, haze, warp, tint | yes / yes | exact | exact | all, exact |
| Blender 5.3.1 | GPL-3 (the program, not its images) | 425 MB zip, 1 GB on disk | yes, `-b` (M) | full | yes / yes | yes | Cycles only, "Top-Bottom" (S) | via passes |
| bpy 5.3.1 | GPL-3 | 356 MB, **Python 3.13 only**, we have 3.14 | - | | | | | |
| Mitsuba 3.10.0 (2026-12-23) | BSD | 53 MB, abi3 wheel works on 3.14 (M) | yes (M) | thindielectric | yes / yes | new in 3.10 (S) | not found | AOVs |
| nvdiffrast 0.4 | **non-commercial research only** (licence 3.3) | not on PyPI; Visual C++ + CUDA toolkit build | yes | none, rasterizer | write it yourself | none | none | easy |
| pyrender 0.1.45 | MIT | last release 2021-02-18 | EGL/OSMesa are Linux paths | weak | point lights | none | none | depth, seg |
| wgpu 0.33 | BSD-2 | 3.5 MB | yes, and it can pick the GPU | same shader work as ours | | | | fallback |
| Taichi 1.7.4 | Apache-2 | no Python 3.14 wheel | | | | | | |

**GPU choice.** OpenGL on this laptop starts on the Radeon. Two ways to the RTX, both tried (M): the environment variable
`SHIM_MCCOMPAT=0x800000001` (undocumented), or an exe that exports `NvOptimusEnablement` (NVIDIA's documented way, `nvpython.c`).
Good split: render on the iGPU, train on the RTX.

## Is it right? (M)
- **Labels against pixels:** 35 flying balls, rendered coverage centroid against the predicted center: 34 within 0.5 px, mean
  (0.11, 0.16) px. The outlier (6.4 px) is a 183 px streak at the frame's bottom, where the rolling shutter stretches the streak unevenly:
  the label is still the center at mid exposure of its row, the centroid is what moves.
- **Geometry:** the same 3 scenes in Mitsuba, Cycles and EEVEE put HIVE, FLOWERS and balls in the same place (`cmp.png`).
- **Look:** `samples12.png` (4 real frames on top, 12 rendered), `crops.png` (real ball crops on top).
- **What the photos showed, and is modelled:** each CELL has colored rims at both ends, clear walls and a **white floor plate** that glares;
  scored balls heap at the inner end; ghost copies of fast balls (temporal noise reduction / compression);
  **yellow things that aren't POLLEN: FLOWER top rings, the BIOBUZZ sign**, gloves, crates; wood or clear perimeter.
- **Still missing:** people (big in every real frame), real ball hole pattern, tag stickers, printed-rim teeth, the bent arm,
  reflections of the room in the floor, H.264 artefacts, flicker banding, autofocus breathing. HIVE bars are placed from FIELD.md, not CAD
  (the field_cad topic can replace them).

## Does it transfer? (M, small test)
A 1M-class heatmap net (stride 4, from scratch) trained ONLY on our renders, tested on 4 real frames (2 garage, 2 match) with 35 POLLEN I labelled by
hand; heaps, balls in FLOWERS and NECTAR ignored. AP, two seeds each (`s2r.log`, `s2r_long.log`):

| Training set | 700 steps | 2500 steps |
|---|---|---|
| full simulator, 1000 images | 0.77 / 0.81 | 0.83 / 0.85 (best F1 0.80 / 0.86) |
| no blur, softness, noise, tone or ghosting | **0.59 / 0.69** | - |
| no distractors, one background, one light | 0.78 / 0.84 | 0.84 / 0.85 |
| full, only 250 images | 0.71 / 0.79 | - |
| full, no color jitter on top | 0.74 / 0.78 | - |

- **It transfers without one real training image.** The camera model is what clearly matters (about -0.15 AP without it, both seeds worse than both full seeds).
- **Distractors and background variety made no measurable difference here**, against the literature. 35 balls in 2 rooms can't settle it (seeds alone
  differ by 0.04-0.10), and neither room tests new places. Keep them for "any lighting, any place", but it's unproven until there's a bigger real test set.
- **What it gets wrong** (looked at every frame, 700-step net, `det.png`): FLOWER rings, the BIOBUZZ sign's edges, yellow tools, a hand, and touching balls
  merging into one. Nearly all false ones stand still, so a motion cue or background median removes them. More of these as decoys + stride 2 for heaps.

## What matters for sim-to-real (primary sources, their numbers)
- **Light is the big one.** Tremblay 2018 (car AP@0.5 on KITTI, full 73.7): fixed light 67.6, no random textures 69.0, half the
  textures 71.5, no augmentation 72.0, no distractors -1.1. 100K images; pretrained backbones saturate far earlier, from scratch ~50K.
  Freezing early layers hurt; fine-tune everything.
- **Blur and light color:** Hinterstoisser 2019 (64 products, mAP, read off Figs. 6-11): full 0.67; no light color 0.55; no blur 0.58; less light
  variation 0.60; no background color change 0.65; no focal length change 0.67. Background fully made of rendered clutter 0.405 against 0.285
  for mostly real photos; clutter as big as or bigger than the object works best. **Many objects per image:** at most 1 gives 0.14, 20 gives
  0.62. Synthetic only beat 2000 real images (0.67 against 0.54).
- **Path-traced beats paste-on.** Hodan 2019: +24 mAP@.75 on Rutgers APC, +11 on LineMOD-O over OpenGL objects pasted on photos; the right
  scene context +13 to +16; high against low render quality: +6 where materials are shiny, nothing where they aren't. BOP 2020: path-traced
  beat render-and-paste by 35.9 points on average for CosyPose; 50K images were enough, 1M gave no clear gain.
- **Context:** Prakash 2018, KITTI AP@0.7 easy/moderate/hard: structured randomization 77.3/65.6/52.2, plain 56.7/38.8/24.0, 25K images each.
  So: put the ball on real arcs over a real field, and add floating junk on top.
- **Camera model:** Carlson 2018, KITTI: blur + chromatic aberration + exposure + noise + color shift gave +7.3 AP (2975 VKITTI images), +6.1 on
  GTA; 3K augmented images beat 21K plain ones (61.9 against 58.3). Generic augmentation gave far less.
- **Industrial PBR study** (Eversberg 2021): HDR maps 0.642 against point lights 0.635 AP; photo (COCO) backgrounds 0.642 against HDRI backgrounds
  0.589; realistic texture 0.653; random cubes as distractors 0.669; saturates at 5000 images; 5000 synthetic + 200 real: 0.785 against 0.709 real only.
- **A few real frames help most of all.** Dwibedi 2017: 10% real + synthetic beat all real. Nowruzi 2019: fine-tuning on the real part beat mixing.
  Tremblay: synthetic + all 6000 real 98.5 AP, +2.1 over real only.
- **A warning:** Isaac Sim fruit study (2026, YOLOv8s): a narrow simulator with fixed intrinsics and small jitter got only 0.63-0.66 mAP@0.5
  synthetic-only, 50 real images got 0.98; 5000 synthetic wasn't better than 1000. YOLOv11 soup cans (2025): 0.91 synthetic-only, and the
  synthetic validation score (0.995) said nothing about the real one. **Always select on real frames.**
- **Self-training:** Unbiased Teacher 2021 (COCO 1% labels: 9.05 -> 20.75 mAP; pseudo-label threshold 0.7, EMA teacher, focal loss, weak/strong
  augmentation). Adaptive Teacher 2022: a teacher trained on the source domain makes bad labels on the target unless the domains are aligned.
  For us, physics is the better filter (G): keep a pseudo-label only if a gravity arc passes through it in 5+ frames.
- **Blurred balls:** DeFMO 2021 trained only on synthetic streaks (ShapeNet + textures) and transferred to real fast objects; background = median of
  earlier frames. Sayed 2021: how blur is labelled matters more than deblurring. So label both ends of the streak.

## Scene randomisation list (what to use)
1. **Light:** panorama turned randomly, brightness over about 6x, 0-5 area lights (strip, panel, bulb) with their own color (2700-6500 K and
   green tint), one hard window light sometimes, dim scenes on purpose.
2. **Camera:** 75-190 in from the HIVE, 18-62 in up, 58-88 deg wide, roll +-3 deg, k1/k2, exposure 1/800-1/30 s, readout 8-32 ms, softness
   0.2-1.3 px. Then: exposure, white balance, shot + read noise, noise reduction, sharpening halo, tone curve, ghosting 0-30%, JPEG 45-95. Add
   real H.264/MJPEG, 4:2:0, 50/60 Hz banding, clipped highlights.
3. **Balls:** arcs from the shooter model (59 deg hood, 220-300 in/s, +-5%), 1-5 in the air, spin, 25% bounces; 0-12 scored in the CELL; loose ones;
   NECTAR red/blue; color from lemon to orange; hole size and inner brightness.
4. **HIVE:** tilt +-30 deg, mid-tip, both sides; rim color, wear; panel haze 2-16%, warp, scratches, glare; frame +-1 in.
5. **Background:** panoramas for half, flat real photos for half (COCO-like beat panoramas in Eversberg), hanging people cut-outs in front and behind.
6. **Decoys, always in some frames:** yellow boxes, gloves, tennis balls, lamps, FLOWER rings, the sign; plus frames with no ball at all.
7. **Sequences:** render triples (t-1, t, t+1) of the same scene, since a detector that sees motion needs them; it costs only 2 more traces.

## Dataset size
- Start: **20K frames at 720p** (about 50 min on the RTX, ~65-100 min on the iGPU) = 300K+ crops. Check the curve at 2.5K / 5K / 10K / 20K on
  real frames; stop where it's flat. Literature: 5K (industrial parts), 25K (structured), 50K (BOP). Better than a fixed set: a render process
  feeding fresh frames while it trains.
- Real: 200-300 labelled frames from team footage and public videos, split by VIDEO: a third only for testing. Fine-tune last, all layers.
- Then one round of self-training on unlabelled video with the arc filter.

## Files
Prototype: `vision/py/render_proto/`. Data: `vision/data/render/` (25 CC0 Poly Haven panoramas 600 MB, Blender 5.3.1 zip + unpacked 1.4 GB on disk,
`gen/` 3 x 1000 test images). Pictures and logs: `scratchpad/shotcam/render/` (`samples12.png`, `crops.png`, `cmp.png`, `bench_nv.txt`,
`s2r.py`, `s2r.log`). Downloaded about 1.08 GB of my 1.5. Blender can be deleted once nobody wants reference renders.

## Sources
- Tobin 2017 https://arxiv.org/abs/1703.06907 ; Tremblay 2018 https://arxiv.org/abs/1804.06516 ; Prakash 2018 https://arxiv.org/abs/1810.10093
- Hinterstoisser 2019 https://arxiv.org/abs/1902.09967 ; Hodan 2019 https://arxiv.org/abs/1902.03334
- BOP 2020 https://arxiv.org/abs/2009.07378 ; BOP 2023 https://arxiv.org/abs/2403.09799
- Dwibedi 2017 https://arxiv.org/abs/1708.01642 ; Nowruzi 2019 https://arxiv.org/abs/1907.07061 ; Movshovitz-Attias 2016 https://arxiv.org/abs/1603.08152
- Carlson 2018 https://arxiv.org/abs/1803.07721 ; Eversberg 2021 https://pmc.ncbi.nlm.nih.gov/articles/PMC8659618
- Isaac Sim fruit 2026 https://arxiv.org/abs/2603.28670 ; YOLOv11 domain randomization 2025 https://arxiv.org/abs/2509.15045
- Unbiased Teacher 2021 https://arxiv.org/abs/2102.09480 ; Adaptive Teacher 2022 https://arxiv.org/abs/2111.13216
- FMO 2016 https://arxiv.org/abs/1611.07889 ; DeFMO 2021 https://arxiv.org/abs/2012.00595 ; Sayed 2021 https://arxiv.org/abs/2011.14448
- Mitsuba notes https://mitsuba.readthedocs.io/en/stable/release_notes.html ; Blender https://download.blender.org/release/Blender5.3/
- Cycles motion blur https://docs.blender.org/manual/en/dev/render/cycles/render_settings/motion_blur.html
- nvdiffrast licence https://raw.githubusercontent.com/NVlabs/nvdiffrast/main/LICENSE.txt ; install https://nvlabs.github.io/nvdiffrast/
- Optimus export https://archive.docs.nvidia.com/gameworks/content/technologies/desktop/optimus.htm
- Panoramas (CC0) https://polyhaven.com/license ; package facts from https://pypi.org/pypi/NAME/json (2026-12-29)
