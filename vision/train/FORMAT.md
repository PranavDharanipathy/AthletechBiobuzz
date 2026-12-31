# Render output formats (v1)

Pixels everywhere: x right, y down, **the picture's left/top edge is 0, so the middle of pixel i is i + 0.5** (cv2/numpy index = value - 0.5).
World: code field frame, inches (docs/FIELD.md). Time: seconds, 0 = the middle frame's first row opens. Reader: `vision/train/shards.py` (numpy + cv2 only).

## 1. Crop triples: `vision/data/render/crops-v1/` (then `crops-v2`)
```
manifest.json           names of every column below, light and sort names, shards with their count, total, split rule
train-00000.bin/.npz    up to 1000 triples each; a shard exists only when it is complete (.npz is written last, by rename)
val-00000.bin/.npz      other panoramas and other scenes than train. Select on REAL frames, this only shows overfitting
```
- `.bin`: the JPEGs one after the other. 320 x 320, cut out of a 1920 x 1080 frame on the JPEG's own 16 px block grid, so they are exactly the blocks
  the webcam's MJPEG would have. 4:2:2 or 4:2:0. Decode them, never re-encode them. Cut 256 (or any size) out of them at any offset.
- `.npz` (N triples, M ball rows):

| array | shape | what |
|---|---|---|
| `off` | N,3,2 int64 | byte offset and length in the .bin for t-1, t, t+1 |
| `ptr` | N+1 int64 | ball rows of triple i are `ptr[i]:ptr[i+1]` |
| `balls` | M,22 float32 | columns below, all for the MIDDLE frame |
| `meta` | N,20 float32 | columns below |

`balls` columns:

| # | name | what |
|---|---|---|
| 0,1 | cx cy | centre at mid exposure of its own row, px in the crop. Can lie outside 0..320 when only its edge is in the crop |
| 2,3 | hx hy | streak half vector: centre +- (hx, hy) are the ball's centres when its row opens and closes. Sign = direction of flight. 0 at rest |
| 4 | r | radius, px (a streak is a capsule of this radius) |
| 5 | vis | share of the ball's rays in this crop that reach the camera (0 = hidden). Clear plastic doesn't lower it |
| 6 | fly | 1 in the air (or bouncing), 0 resting or rolling slower than 0.15 r a frame |
| 7 | kind | 0 POLLEN, 1 red NECTAR, 2 blue NECTAR, 3 some other ball (purple, green, white, big yellow): 1-3 are NOT to be found |
| 8 | plastic | share of its rays that came through clear CELL plastic |
| 9 | snr | ball against its surroundings in this light, in noise sigmas of one pixel (before denoising, JPEG). Under about 0.5 nobody can see it in one frame. In crops-v1/v2 a ball blown out on a blown-out background still has a high number: also ask `clip` < 0.9 there |
| 10,11 | px py | centre in frame t-1 (same crop) |
| 12,13 | nx ny | centre in frame t+1 |
| 14 | depth | in along the optical axis |
| 15 | id | ball number in the scene |
| 16,17 | vprev vnext | vis in t-1, t+1; -1 = not in that crop |
| 18 | clip | share of its middle that is blown out to white |
| 19-21 | | reserved, 0 |

- Rows exist for every ball whose capsule touches the crop, also hidden ones (vis 0): ignore those (don't count them as background if 0 < vis < 0.25).
- Train "find" on kind 0. Suggested: positive fly = 1, vis >= 0.25, snr >= 0.5; the same with fly = 0 for the second (resting) heat; anything else of kind 0 = ignore.

`meta` columns: scene, sort, light, lux, exposure (s), gap_prev, gap_next (frames; 1 normal, 2 = one missing, 0 = a copy of the middle frame), x0, y0 (crop's corner in the
1920 x 1080 frame), f (px), readout (s for 1080 rows), jpeg quality, sampling (422 or 420), noise (grey levels, sigma in a mid grey patch before denoising), wash (0..1),
sodium (0..1 narrow band share), panorama, nfly (balls flying in the scene), behind (camera-HIVE distance, in), and last: the seed in crops-v1/v2, `strength` of the glare (0, or 0.7-3.2) from crops-glare on.
- `sort`: why the crop is there: 0 flying ball, 1 resting ball / heap, 2 look-alike (yellow thing, FLOWER ring, sign, NECTAR, person in yellow), 3 anything.
- `light`: 0 garage, 1 gym, 2 window, 3 coloured, 4 sodium, 5 dark (4-50 lux), 6 washed out, 7 glare on the panels, 8 half daylight half lamp, 9 warm, 10-17 glare: mirror (lamps in the CELL's clear sheets), plate (white sheets thrown back), backlight, stripes (sun through slats), flare (lamp into the lens), clip (overexposed), gloss
  (highlights on the balls), passing (a person walks before the mirrored lamp). 18 plain (ordinary, no added lamp in view or mirrored), 19 crinkle (creased sheets: flecks and broken lines).
- Triples of one `scene` share the room: never split them between train and val.

## 2. Views for the corners net: `vision/data/render/corners-v1/`
Same shards (`train-*.bin/.npz`, `val-*`, `manifest.json`), one picture an entry: 960 x 544 JPEG (q 95) = a 1920 x 1080 MJPEG frame decoded, halved (cv2 INTER_AREA) and
4 rows of its last line repeated below (nearly all are drawn at 960 x 540 directly, with 4 x the light a pixel; same look, 4 x faster). A point of the big frame is at half its coordinates.

| array | shape | what |
|---|---|---|
| `off` | N,2 | byte offset, length |
| `pts` | N,44,4 float32 | x, y (px in the 960 x 544 picture, edge based as above), seen, reserved |
| `ribs` | N,2 int64 | offset, length of a PNG in the same .bin: 480 x 272, B = visible blue rib share, G = 0, R = red |
| `cam` | N,24 | R (9, rows = camera right, down, forward in the field), C (3), f, k1, k2, cx, cy (1920 x 1080 px), readout, exposure, tilt red, tilt blue (deg), light, lux, seed |
| `balls` / `ptr` | as in 1 | ball rows, 1920 x 1080 px |

- Point order = `shotcam/geom.py` `corners44`: CELL (red scoring, red audience, blue scoring, blue audience) x rim (opening, back) x corner (bottom left, bottom right, shoulder right, peak,
  shoulder left; left = small x), then `field.json` `feet`. A point is where the OUTER outline's straight sides would meet, on the rim's outer face.
- `seen`: 1 visible, 0.5 through plastic only, 0 hidden or outside the picture. Hidden ones keep their true place.
- World to pixel (1920 x 1080): q = R (p - C); a = q.xy / q.z; r2 = |a|^2; pixel = f a (1 + k1 r2 + k2 r2^2) + (cx, cy).

## 3. Bursts for the rehearsal
No files (but `player.py set` writes the warm/glare test bursts `vision/data/render/light-test`, for judging only): `vision/train/player.py`, class `Player` (camera, room, faults) and `vision/train/balls.py`, `burst()` (flights, stay / bounce / pass, tip). See their docstrings.
