# check3: trying to refute the open claims of lighting.md and trajectory.md (2026-12-30)

The webcam was never opened, no ball was shot. So every claim about this webcam or this shooter that needs one stays "unproven"; below is what
could be tried without them. M = measured here (simulation or public/team footage), S = source. Scripts: `check3/`.

## What changed because of this check
1. **Studio Effects is on this PC and hooked to this very webcam** (M, registry + driver list, camera shut): "Windows Studio Effects Camera", driver 2.0.28.0,
   the webcam's own keys `FSMEnableMsEffects = 1`, `EnablePlatformDmft = 1`. lighting.md said "may be there". Whether framing is switched on now is unknown.
2. **The webcam most likely sends MJPEG at 1080p30**, not raw NV12/YUY2: its key `MJPGTranslationSubType = YUY2` (Windows unpacks it) and a Linux user lists the same
   USB id as "MJPG up to 1920x1080" (S). So train with MJPEG blocks, don't expect clean chroma, and don't measure photon noise on it as if raw.
3. **"Residual within 2x the pixel noise, else flight or lens is wrong" doesn't work** (M, sim below). Wrong lens, wrong row time and a HIVE 1 in off all pass.
4. **Flywheel dips are not launch times on this wheel** (M, robot log). And one clock offset isn't enough for a long session.
5. **The present detector fails under sodium light and near dark** (M).

## Residual as an alarm (600 balls, 1 px noise, their simulator)
| fault left in | rms, px | balls over 2x noise | speed error | height error med / p90, in |
|---|---|---|---|---|
| none | .85 | 0 % | .5 % | .17 / .44 |
| row time ignored (20 ms) | .93 | 0 | **4.1 %** | .41 / .88 |
| row time 10 ms off | .87 | 0 | 2.2 % | .25 / .61 |
| lens k1 -.05 / -.15 ignored | .98 / 1.27 | 0 / 0 | .8 / 1.6 % | .23 / .53 med; **u 1.1 / 3.3 in** |
| HIVE corners 1 in off | .86 | 0 | .9 % | .37 / .97 |
| drag, lift, exit frozen | 1.39 | 2 % | .9 % | .32 / .98 |
| stamps jitter 5 / 8 / 20 ms | 1.15 / 1.03 / .75 | 0-.5 % | 1.7 / 2.3 / 3.0 % | up to .73 / 2.12 |
(rms counts only accepted points, so with 20 ms jitter it even FALLS: also watch how many points were thrown out.)
Use instead: a static lens + row time calibration, a held-out known point (ball on a known spot, thrown ball with known start), left/right and row trends in the residual.

## Row time out of the flights (14 made sessions each, true readout 10-30 ms, wide prior)
| set-up | rms error | within 2 ms |
|---|---|---|
| 40 balls, side | 3.6 ms | 7 of 14 |
| 20 balls, side | 2.5 | 6 of 14 |
| 40 balls, HIVE 1 in off | 6.5 | 2 of 14 |
| 40 balls, 45 deg camera | 5.0 | 3 of 14 |
Its error goes with the speed error (correlation .82-.96): a wrong row time hides as a wrong launch speed. So the flights can't check the lamp bands to 10 %. Measure the row
time by bands or an LED and hold it fixed.

## Rows on real footage
449 flying-ball tracks, 39 YouTube clips (static or partly static cameras), parabola with a free row time: best -8 ms, 95 % by clip -24...+12 ms; 19 of 39 clips prefer a positive one. Nothing to see at
1.4 px track noise with cameras of unknown readout and a plain parabola. In their simulator row timing lowers the residual .93 -> .85 px.

## Lamp bands at 1/128 s (own integral, isp.Lamp)
Share of 120 Hz left: 6.6 %. Depth (max-min)/(max+min) stays under 3 % only for lamps with less than ~45 % flicker (37 % for 30 %-duty dimmed LEDs). 100 % flicker: 5-12 %.
Peak to peak it is twice that. If the camera's "1/128" is really 7.7 ms, 8.2 % is left; 8.3 ms would leave .4 %. PNNL lists lamps with 100 % flicker. 100 Hz lamps: 26 % left.

## The detector that exists (streak_long2, 7000 steps)
- **Real balls** (492 frames, 664 checked balls, 49 clips; its own net centre against a hand-checked colour box): median 1.30 px (round) and 1.52 px (streaks), p90 3.0 and 3.3, 77 % and 66 %
  within 2 px, median offset (+.6, +.8) px. The box itself is only good to ~2 px and sits on a half-size plane, so this is an upper limit, not the detector's error.
- **Recall by light, same threshold, 6 detections a frame:** .94 over all (.90-.97 by clip); plain .95, dim .94, daylight .94, warm .96, coloured .98, **washed out .63 (2 videos, 35 balls)**.
  At 3 a frame: .81 over all, washed out .23. These balls were picked by a yellow detector, so all numbers are flattering.
- **isp.py frames, 1/128 s, the same 60 balls under each light** (recall at .4): white, gym, daylight, door, coloured, stage 1.00, garage .98, **near dark .53, sodium .07**.
  Longer exposure (1/32) didn't rescue near dark (.33). The net never saw random_light, so this is the baseline to beat, not proof it can't be done.
- **Behind clear plastic with mirrored lamps** (alpha .18): garage .98 -> .95 / .90 / .73 at reflections .3 / 1 / 3x white; gym 1.00 -> .93. Centre error grows .65 -> .95 px. Made plastic, not real.

## Linear light against display values in training (M)
Same net, same maker (detector/gen.py, not isp.py itself), 2000 steps, 2 seeds each; only blur + mixing + noise done in linear light or in display values. Tested on the 664 real balls:
| detections a frame | linear (2 seeds) | display (2 seeds) | difference, 95 % by clip |
|---|---|---|---|
| 1 | .446 .395 | .413 .404 | +.012 (-.012...+.038) |
| 3 | .836 .745 | .822 .789 | -.015 (-.030...0) |
| 6 | .922 .893 | .919 .904 | -.004 (-.022...+.014) |
No gain, also not on the 111 long boxes. Two seeds of one recipe differ more than the two recipes. The streak look is better in linear light (lighting.md), but it hasn't bought recall. Don't spend time
on porting isp.py for this reason alone; spend it on dark, sodium, washed-out and plastic scenes, where recall really falls.

## Labels
- BlurBall's gain is for the middle against the FRONT of the streak (F1 90.4 -> 91.6 TrackNetV2, 95.6 -> 96.0 WASB). It never tried box centres from a colour mask.
- Made streaks (96): the colour mask's box centre is .78 px (median, fully visible) from the true middle, 2.2 px when partly hidden, p90 up to 8 px on 10 long ones, and 20 of 96 weren't found.
  So the gain is in hidden and long balls, not in ordinary ones.

## Counted balls on the new shooter: what they can say about gain and lift
45.4 in at 1459 and 1472 in, 66.3 in at 1469 in, 1582 long, 33.1 in at ~1950 by the driver's word. Own 2D flight, straight on, exit 11.6 in:
- Lift -.30 (topspin) to +.32 (backspin) ALL explain them, with hood 53-68 deg and gain .48-.58. The sign can't be read from these.
- Exit gain at 1460 alone is known to +-6-8 %, at 1950 to +-2-11 %. ".5 % constant" is 10x finer than the data. 1.5 % ball spread needs 18 balls at each end to see .5 % (one sd).
- **Sign from the CAD numbers in DEV_NOTES: backspin.** Axle 10.24 in up, the ball leaves on a 2.82 in arc round it: at 59 deg that is 10.24 + 2.82 cos 59 = 11.69 in, the 11.6 in exit
  everybody uses. So the ball goes OVER the wheel with the hood behind and above it: its lower front is dragged forward = backspin. (Below the wheel it would leave at 8.8 in.) The old undershooter's
  topspin doesn't carry over. Holds if the shooter was built as the CAD; the size still needs flights.

## Sample sizes
- 8 balls, 2.5 % spread: their mean is good to +-.88 %. A perfect table then looks within 1 % in 74 % of tries; paired with the wheel (1.5 %): 94 %, and a table 2 % off is passed 3 %.
- 20 of 20 in only proves more than 86 %; 95 % needs 59 of 59.
- "What a person sees" can't check 1 in: the ball enters at 110-175 in/s = 4-6 in between 30 fps frames.

## P(in), 1200 made shots, half of them misses
Said >= .95: center inside 99.4 % with everything right, 96.2 % with the row time ignored, 96.5 % with 8 ms unmodelled jitter, 96.6 % with lens -.15, 96.8 % with drag/lift/exit frozen. So "the center is inside"
survives. But only 85 % (79-88) are also clear of the rim by a ball radius: P(in) must be computed for the ball, not its center, before it can mean "goes in".

## Clocks and dips
- Log 20280629-185540: 4 balls loaded each time, contacts found 9 (three presses), 7, 4, 4; at 1946 ticks/s 5, then 2 + 7 + 1. Several with the blocker shut or the wheel over target (belts catching).
- Two crystals at +-50 ppm (S, Microsoft: 30-50 ppm typical, rarely 500) drift up to 100 ppm = 54 ms over that 541 s run, 90 ms in 15 min. Use offset AND rate, as robot_link.md does.
- The "+-20 ms jitter" trajectory.md quotes was taken with Python's `datetime.now()` on arrival, not with device stamps. It says nothing about Media Foundation's stamps, whose page gives no jitter figure either.

## Mass
0.055 lb = 24.9 g on AndyMark's and Hardware Depot's listings, as shown by search (AndyMark's page answered 429 each time). A team's simulator: 25 g. Cross-check: the 5 in ResisDent ball is 0.156 lb (S);
the same skin scaled to 2.8 in gives 22 g. So ~25 g is likelier than 20 g; weigh some.

## Sources
- https://learn.microsoft.com/en-us/windows/win32/medfound/mfsampleextension-devicetimestamp (read), https://learn.microsoft.com/en-us/windows/win32/sysinfo/acquiring-high-resolution-time-stamps (read, 2025-12-13)
- https://community.osr.com/t/internal-buffering-within-the-standard-usb-webcam-driver/58450 (read), https://github.com/GunduLabs/gaze/issues/1150 (read)
- https://support.microsoft.com/en-us/windows/ai/ai-features/windows-studio-effects (read)
- BlurBall https://arxiv.org/abs/2509.18387 Table (PDF text), PNNL flicker report 2016 (PDF text), UVC 1.5
- https://twu.tennis-warehouse.com/learning_center/pickleball/pickleball_aerodynamics.php (read: Cd .45 sd .092 / .33 sd .083, Cl -.24 top, +.17 back)
- https://trajectory.infinitytechrobotics.com/ (read: 25 g, Cd .47), https://arxiv.org/html/2612.00691v1 (read: 7.1 cm, no mass)
- https://andymark.com/products/ftc-2026-27-game-preview-pack (search extract only), https://www.andymark.com/products/5-inch-diameter-gopher-sport-screamin-yellow-resisdent-fuel-ball (search extract)
