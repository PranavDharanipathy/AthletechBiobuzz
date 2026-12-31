# field_cad: HIVE, field and ball geometry for Shot Cam (2026-12-29)

M = measured by me here, C = claimed by the source, G = guess.

## What was found
- **The official field CAD is public as STEP, no login**: `ftc-resources.firstinspires.org/ftc/archive/2027/field/field-cad-step`
  (6.6 MB zip, v26-27.2, posted 2026-09-15). docs/FIELD.md says it needs an Onshape login: only the Onshape document does.
- Everything is now in `vision/data/field/`:
  - `hive.json`: both HIVEs in both tilt states, every rib outline, corner, skin, tube, sticker; frame, FLOWERs, walls, tiles,
    tape; ball models; materials; aero numbers; uncertainty; sources. Code frame (docs/FIELD.md), inches.
  - `mesh/`: `hive_red.glb`, `hive_blue.glb` (in the hive frame: rotate them yourself), `hive_frame.glb`, `flowers.glb`,
    `perimeter_tiles_tape.glb`, `pollen.glb`, `nectar.glb`. Inches. Mesh/material name = part look (rib_blue, skin_clear...).
  - `check_overlay.png`, `build_hive_json.py`, `check_overlay.py`, `materials.json`, `sources.json`, `SOURCES.tsv`, `src/`.
  - Rebuild: `src/parts.py STEP parts.pkl` (needs cadquery-ocp, 4 min), then `build_hive_json.py parts.pkl`.

## Frames
- Code: x to blue, y away from the audience, z up from the tile top. STEP: x = code x - 72, y = code z, z = 72 - code y.
- Hive frame: u across, a along the arm (+ = scoring side), h square to it. Origin = pivot axis at the hive centre.
  `x = cx + u; y = 72 + a cos t - h sin t; z = 43.95 + a sin t + h cos t`, t = +30 scoring up, -30 audience up. cx 59.258 / 84.758.
- Match start (and the CAD): red audience CELL up, blue scoring CELL up.

## The CELL (M from the CAD, all exact B-rep edges)
- Two identical coloured ribs: opening rib face at |a| = 21.456, back rib face at |a| = 9.438 (12.02 apart).
- Inner outline: 20.055 wide, h from -1.417 to 12.639 (14.06 tall), straight sides to h 5.861, corner radius 1.028.
- Outer outline: 20.96 wide, h -1.870 to 13.092, corner radius 1.48, so the coloured face is 0.45 in wide.
  The visible coloured band is 0.56 in deep along the arm, the tongue holding the skins 1.0 in, 2.0 in only at the tube socket.
  Bottom middle: a V down to h -2.962 round the 1 x 1 in tube.
- Skins: 0.020 in clear sheet. Bottom at h -1.478, sides at u +-10.09, two roof planes, back skin at |a| 9.43 (the back wall).
- Two aluminium rods at u +-9.75, h 6.2. Tag sticker 17 x 5 in white under the bottom, 11.52-16.52 from the pivot.
- 22 + 8 cable ties per CELL in the alliance colour, tails and heads visible as small ticks.

| CELL | opening z | aim point (7.61 up the face) |
|---|---|---|
| scoring, up | 53.45-65.62 | y 87.485, z 60.04 |
| audience, up | 53.45-65.62 | y 56.515, z 60.04 |
| scoring, down | 32.00-44.17 | y 93.678, z 38.59 |
| audience, down | 32.00-44.17 | y 50.322, z 38.59 |

Agrees with the code's 87.47 / 56.53 and with the checklist's controlled size: opening bottom 53.5 +-0.50 in.

## Frame, FLOWERs, field (M from the CAD)
- 4 legs 1 x 1 x 45.75 in, feet at x 48.2 / 95.8, y 53.4 / 90.6; foot bars 38.94 long at x 48.26 / 95.74; top bar z 41.45.
- FLOWER centres: scoring (48.61, 140.04), audience (95.39, 3.96), red side (3.96, 48.61), blue side (140.04, 95.39).
  docs/FIELD.md has 46.75, 94.475, 47, 94.75 for the along-wall coordinate: up to 1.9 in different. Not mine to fix, worth a look.
- Tile seams at 25.0, 48.5, 72, 95.5, 119.0; tile edges 1.415 / 142.585; wall panels inside 1.33 / 142.67.
- The team's garage has wooden walls and hand-placed FLOWERs: walls, tape and FLOWERs there are not at CAD places.

## Check on the real HIVE (M)
Garage frame 69.310, fitted to the red/blue rib pixels (cap 2 px) with camera, focal length and both tilts free:
- camera 140 in from the HIVE, f 912 px (1920 wide), 6.5 px/in.
- 8 ribs fit to 0.79 px mean = 0.12 in. Tilts 30.8 (blue) and 30.0 (red) with the legs in the fit.
- Ribs only leave a common rotation about the pivot free (28.7 / -32.2 came out): the tilt needs the legs, floor or plumb.
- 3 legs within 3 px, the near scoring-side leg up to 5.5 px (0.9 in) off. So trust ribs, use legs with a loose weight.
- One photo, eye-read leg centres, team-built kit: this says the CAD is right to ~0.1-0.2 in, not better.

## Balls
- POLLEN: Gopher ResisDent polyethylene, "approximately 2.8 in", "not perfectly spherical and may vary" (manual). No tolerance
  anywhere. AndyMark's old listing and Plex say 2.9 in. 26 holes, 0.44 in, 16% open (M from CAD). Hole directions in the JSON.
- **POLLEN mass 0.055 lb = 24.9 g** (C, AndyMark and Plex). `ShooterConstants.SHOT_BALL_MASS_GRAMS` is 20.
  CAD plastic volume 22.3 cm3 gives only 20.5-21.2 g, so the 20 g guess is the CAD's thin wall, not the ball.
- NECTAR 0.091 lb = 41.3 g (C), 3.62 in in the CAD, 26 holes 0.63 in; CAD volume gives 39.7-41.0 g.
- Cross-check: the setup guide says 6 POLLEN < 3 NECTAR + 2 POLLEN and 3+3 < 8 POLLEN, so NECTAR/POLLEN is 1.333-1.667. Listed: 1.655.
- Nobody has published weighed POLLEN or a spread. G: sd 1-1.5 g. **Weigh 10.**
- Bounce: none published for POLLEN. Pickleballs (same build): 30-34 in from 78 in on granite = 0.62-0.66 (C).

## Tipping (C, Setup Guide 12.3, checklist 2.3-2.6)
7 POLLEN must hold, the 8th tossed in must tip. So **two all-in bursts of 4 tip the HIVE and dump the CELL**; a 9th ball sees
the other CELL up. The tuner must watch the tilt, and either empty the CELL every burst or swap sides. Balls already in the CELL
also hide and deflect new ones.

## Drag and lift
| Source | Ball | Cd | Cl |
|---|---|---|---|
| Lindsey, TWU 2025, 86 free flights, Re 29k-57k | 26 holes | 0.45, sd 0.092, se 0.013 | backspin ~0.17-0.19 flat to S 0.37; topspin 0.24 + 0.44 S (plot) |
| same | 40 holes | 0.33, sd 0.083 | |
| Steyn 2025, 6 shots, S 0.03-0.3 | 40 holes | 0.30 +-0.02 | 0.195 S |
| Rossmann and Rau 2007, wind tunnel (abstract) | Wiffle | ~1 slow, 0.4-0.6 faster, by orientation | turns with no spin |

- POLLEN has the 26-hole pattern and a shot is Re 27k-36k, so 0.45 is the right prior; code has 0.5.
- The code's lift at spin 0.8 is 0.33. Data for backspin says ~0.18, but none beyond S 0.37. Fit it from tracks.
- sd 0.09 is shot to shot including their fit error, so part of it is real scatter from hole orientation.
- Sims (59 deg, exit 11.6 in up, aim 60.04): speed to hit, code model against 24.9 g / 0.45 / 0.18:

| exit to aim | code | new | flight code / new |
|---|---|---|---|
| 45 in | 235.0 | 237.7 | 0.414 / 0.392 s |
| 54 in | 230.9 | 231.0 | 0.512 / 0.487 s |
| 66 in | 236.5 | 234.5 | 0.622 / 0.593 s |

  Cd +-0.09 moves it +-1.6-1.9 in/s; no lift at all +2-5. The speed barely moves (errors cancel), the flight time does (5%), so
  moving shots and the shape of the table are what a wrong mass spoils. At 45 in the ball is still rising at the opening.

## Looks
sRGB medians from AndyMark studio photos (+-10 G): red rib 163 48 51, blue rib 45 48 141, POLLEN 232 199 50, NECTAR 254 54 71 / 45 90 231,
pipe 141 214 117, top ring 255 193 79, aluminium 187 188 190. In the garage video POLLEN is 197 185 56, blue rib 56 53 162.
Skins: clear, glossy, mirror streaks from the lights; tried to measure transmission in the photo and couldn't (reflections add
as much as the plastic takes: 1.14x brighter through it). 0.89 is a Fresnel guess. Material isn't published.

## Not done / not found
- AndyMark's scoring-element page answered 429 every time: its numbers come through the search index and two projects quoting it.
- Rossmann and Rau full text, Creer's CFD thesis, printables ball gauge: 403 or not found.
- Skin material and gloss, ball spread, POLLEN bounce, the tipping speed: only measurable on the real thing.

## Sources
- Field STEP, guides: https://ftc-resources.firstinspires.org/ftc/archive/2027/field
- Manual section 9: https://ftc-resources.firstinspires.org/ftc/game/manual-09
- Checklist: https://ftc-resources.firstinspires.org/ftc/archive/2027/field/field-check
- Setup guide: https://ftc-resources.firstinspires.org/ftc/archive/2027/field/eventfieldguide
- https://andymark.com/products/biobuzz-hive-structure , /biobuzz-hive-cells , /biobuzz-scoring-elements
- https://plexrobotics.com/en/products/ftc-2026-27-biobuzz%E2%84%A2-game-preview-pack (through search)
- https://github.com/teddytennant/ftc-biobuzz-sim (MIT code, docs/hive-calibration.md)
- https://github.com/40-60magnesiumtoalluminiumratio/pollen-shooter-sim (no license seen)
- https://twu.tennis-warehouse.com/learning_center/pickleball/pickleball_aerodynamics.php
- https://arxiv.org/html/2501.00163v1
- https://doi.org/10.1119/1.2787013
- https://www.pickleball.ph/uploads/1/2/5/9/125919777/-_official_equipment_standards_manual.pdf
- https://gophersport.com/resisdent-balls
