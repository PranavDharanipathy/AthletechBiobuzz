# The webcam part: cam.py, camctl.py, camcheck.py, setup.py (2026-12-30)
Built and tested without the camera. What only the camera can show: `python -m shotcam.cam --check` (about 2 minutes, plain verdicts, numbers in `%LOCALAPPDATA%/shotcam/camcheck-*.json`).

**The guard.** While `vision/CAMERA_OFF` exists or `SHOTCAM_CAMERA_OFF` is set, nothing here opens a camera (or lists the cameras). Pranav allows it: the file goes away. Tests always set the variable.

**Use**
```python
cam = LiveCam()                       # never raises; cam.info['why'] and cam.health() -> [Check] say what's wrong, it keeps trying
f = cam.read(1.0)                     # Frame in order or None; f.copy: the camera sent the last picture again
cam.settle()                          # the whole order of DESIGN 4, 6-10 s. Then as often as you like: it looks for 1 s and says why='kept'
cam.settle(box=box, zone=zone(pose, color, end), plates=plates(pose))   # once the HIVE is found: weighs the place where balls fly, whitens the HIVE's own white
camctl.glare(imgs, box)               # -> spots, share, say, cure, kind, where. Pixels only, same answer for the same pictures
controls(cam, dict(exposure=-7, white_balance='lock', gain='auto'))   # -> name -> dict(want, value, auto, ok); value None: not there
FolderCam(path, pace=False)           # session folder, .bin, video, folder of videos
restamp([f.t_arrive ...])             # bursts with stamp 'arrival': do this before saving
```

**Which way in.** PyAV can't ask for MJPEG: it takes the first 1080p30 format Windows lists. If that's raw, hidden ffmpeg.exe (if there) asks for MJPEG; else raw is stored as JPEG 95 by three threads (~17 ms a frame on the busy PC; with one thread and OpenCV's own 24, 145 of 544 pictures were lost there).
With Studio Effects chained in, Microsoft's sample says the camera may offer NV12 only, so raw may well be the normal case here. What worked is tried first after a reconnect.

**Times.** t = device time + offset. The offset is the fastest delivery of the last 10 s (moves at most 0.2 ms a second), so t is late by the camera's constant shortest delay; nobody can know that one from the laptop.
Then an even grid is fitted over 10 s: more than 3 ms rms off it, or a single frame more than 6 ms off, and the grid's time is used. A stamp that's missing, goes back, or lies before its own delivery isn't believed; 5 strange ones in a row are a new clock.
Nothing is given out in the first second after opening (packets that waited).

**Copies.** Mean difference under 0.05 at 1/8 size AND the 6th largest cell under 10. The mean alone also throws out a clean still room in which only a ball moves.

**Highlights first.** The plain meter below runs as always. Then one look 3 stops darker tells lamps, windows and their mirror images (over 4x the room's white: no setting saves those) from white things;
if they take 2 % of the box, the meter runs again without them, and looks once more (a room that was black behind a big window shows more then; proven up to a window over 35 % of the picture). Then, only while over 1 % of the balls' place (flights, up CELL) is burnt in any color, half a stop less light, three times at most, and back again if even the third doesn't help. That saves mirror images up to 4.8x the room's white, not more.
**No hunting.** A new setting needs a reason in 3 looks in a row: most of the picture 0.4 stops brighter or darker, or the balls' place newly burnt. A person, a tipped HIVE, a cloud of a second are none.

**After anything but 'kept'** (a new exposure, gain or white balance; 'white' = colours only) pictures from before can't be compared with new ones: pose, light test and luma reference are taken anew.

**White balance.** Starts from the camera's own choice. With a pose the HIVE's white stickers are made white (from 0.12 off, ln red/blue). Without one the room's grey things stand in; those are only good to 0.23, so from 0.35 off, and never over 120 mired from the camera's choice.

**When the camera fails or lies** (each one a fault in `tests/test_cam.py`, class FirstStart; `health()` has the sentence)
| what | way on |
|---|---|
| no MJPEG | ffmpeg asks for it, else raw as JPEG 95, padded rows (stride, 1088) taken off |
| no 1080p, or 1080p under 20 pictures a second | 720p blown up to 1080p; back if that isn't faster |
| 12-25 pictures a second | goes on, yellow; under 12 red |
| another program has it, driver hangs (25 s), silent, format changes while running | tries again every second, the next way in, opens anew |
| first pictures black | waits until the picture stands (4 s) |
| no times, stuck, jumping, another speed, from 0 | arrival times; `restamp()` per burst |
| exposure refused, nonsense range, or reads back and does nothing | the camera's automatic, `info['exposure_s']` says 'guess' |
| gain ends early or does nothing | its real end is learned; exposure alone |
| white balance refused or dead | goes on, yellow |
| zoomed | set back |

**Exposure.** -7, gain until the HIVE's p95 is 170-200. Too bright at the lowest gain: one step shorter, as often as needed (to -12). Under 60 at full gain: -6, never slower. 60-170 at full gain stays at -7 ("dim"): noise is better than a longer streak.

**Windows' effects** are written before the stream opens: Windows then keeps the program's value instead of the user's default, and two programs that want control would lock each other out.

**Row time from the lamp** (`camcheck.row_time`): short exposures against the same view at 1/128 s leave the bands of a flickering lamp; their pitch gives the time for all rows. Needs a lamp that flickers.
On `py/isp.py`'s camera (other tone curve, noise, lamps): 0.3 ms off at most from 11 ms up, 1.4 ms below; steady lamps were never taken for an answer.

**setup.py** (`python vision/setup.py`, again after every update: only what changed is done): `vision/.run` with pinned, hashed packages, `kernel.dll` through `kernel/load.py`, a check of every part
(each kernel's stamp against its source), the program's own `--selftest`, the desktop icon. `--check`: only look. `--no-pip`: leave the packages. Everything it said: `.run/setup.log`.
- Laptops without gcc take `shotcam/kernel/bin/kernel.dll`, if `bin/kernel.json` names today's sources. So after a change in `kernel/*.c`: run setup on a laptop with gcc and commit `kernel/bin`.
- Started without a console (pythonw), it must call `python.exe` for the rest: `pythonw -m venv` opened a terminal window.
