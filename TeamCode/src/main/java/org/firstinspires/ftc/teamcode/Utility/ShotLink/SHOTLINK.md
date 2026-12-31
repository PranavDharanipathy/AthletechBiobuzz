# ShotLink: the robot's end of Shot Cam (design: `vision/notes/DESIGN.md` 8)

Only the Flywheel Shot Tuner opens it, INIT to Stop. **Never run on a robot yet.** The other end: `vision/shotcam/link.py`; the fake robot: `vision/rehearse/robot.py`.
- `Tuners/FlywheelAgent/CameraBurst` (pure): steps, permit, speed limits, table check, the big sentence. The only place that may let the CAMERA page feed.
- `ShotWire`, `FlatJson` (pure): the two lines below, byte for byte. `ShotLink`: port 31666, one MIN_PRIORITY daemon, 64 STATEs in a ring. `PadWatch`: gamepad 1's right trigger from the Driver Station's own packets.
- The pure ones are in `go/translate/robot-files.txt`; tests `go/simtest/{camera_burst,shot_pchip}_test.go`. A change here: `vision/rehearse/camera_burst.py` follows (`test_link.py`).

## Connection
- Plain TCP, port 31666. A message is one line of ASCII JSON ending in `\n`, flat, at most 4096 bytes without the `\n`.
- The robot says nothing until the laptop sent its first good WANT. For that one `"session":""` and `"seen":0`: it asks for nothing, STATE starts to come.
- **One laptop.** The connection that sent a good WANT holds the place until it closes or is silent for 3 s. A second one gets `{"v":1,"busy":1}\n` and is closed.
  `"app"`: any text made anew each time the program starts. A new connection with the same `app` takes its old one's place at once (pulled cable).
- Closed without an answer: a line that isn't a WANT, over 4096 bytes, nothing good within 3 s of connecting.
- First bytes `GET `: a browser. `/` = status page, `/state` = the newest STATE as JSON, else 404. Read only.

## STATE, robot -> laptop, one per loop (~35 a second)
```
{"v":1,"session":"18c2f0a1b3","n":412,"t":812.402113,"tx":812.409870,"rx_seq":118,"rx_t":812.371002,"alliance":"RED","step":"READY","burst":3,"spent":2,"end":"","x":60.120,"y":118.004,"h":270.300,"vx":0.00,"vy":0.00,"om":0.00,"tx_in":60.118,"ty_in":118.334,"turret":-1.250,"turret_err":0.310,"dist":45.300,"phi":2.10,"on":1,"still":1,"target":1468.0,"wheel":1465.2,"c1":120034.0,"c2":120031.0,"ct":812.398800,"power":0.412,"contacts":8,"permit":0,"blocker":0,"open_t":790.100000,"trigger":0.00,"pad_ms":31,"battery":12.10,"top":2250,"pose_age":81.0,"pose_in":120,"loop_ms":28.1,"fault":"","line":"HOLD RIGHT TRIGGER","table_saved":0,"table_bad":"","echo_id":0,"echo":[]}
```
- All keys always, in this order, with the decimals shown, rounded half up. **Not known = `null`** (`dist` without a goal, `pose_age` before relocalizing, `trigger` and `pad_ms` without a real pad packet). Yes/no is 1/0.
- Times are hub seconds (`System.nanoTime`), no wall clock. `t` = start of the loop, `tx` = line written, `ct` = wheel counts read, `open_t` = blocker last opened (0 = never).
- `n` counts loops; a gap = the laptop read too slowly, the oldest were dropped. `rx_seq`, `rx_t`: `seq` of the newest WANT and when it was read (0, 0 before). Clock: `((rx_t - sent(rx_seq)) + (tx - received)) / 2`.
- `session`: new at every INIT. A new one = started again: nothing of the old one counts, `spent` is 0, times may have started again.
- `step`: `INIT` (before START), `REFUSED` (no wheel result: Flywheel Autotuner first), `BY_HAND` (another page is up: WANTs do nothing), else `WAIT_LAPTOP DRIVE AIM READY SHOOT SETTLE JUDGE DONE FAULT`.
- `burst`: the one being got ready or shot last. `spent`: **no number up to this one will be shot (again)**: use `spent + 1` or higher.
- `end`: why the last burst ended, "" while it runs. Normal: `all seen`. Else `trigger let go`, `Driver Hub or gamepad lost`, `a stick or another button`, `laptop silent or unplugged`, `the laptop doesn't see the HIVE`,
  `STOP on the laptop`, `the robot moved`, `turret off the aim`, `the robot's loop hung`, `time is up`, `the page was changed`, or a fault's text.
- `x y tx_in ty_in` in, field; `h` deg, field; `turret` deg from home; `om` deg/s; `target wheel` wheel ticks/s; `c1 c2` wheel ticks; `permit` = may feed, `blocker` = is open (the feed gate shuts it in between); `pose_age` s, `pose_in` in driven since relocalizing; `line` = the big sentence.

## WANT, laptop -> robot, 10 a second, always the whole wish
```
{"v":1,"session":"18c2f0a1b3","app":"7f3a90c2","seq":118,"seen":812.409870,"eyes":1,"stop":0,"burst":4,"balls":4,"dist":54.0,"speed":1455.0,"side":"right","l1":"DRIVE TO 54 in","l2":"3 IN, 1 SHORT","table_id":0,"ok":0,"echo_ok":0}
```
- `v seq seen eyes stop session` have to be there, or the connection is closed. `seq` rises by 1. Another `session` than STATE's: the wish is ignored, the connection still counts as in use.
- `seen`: **the `tx` of the newest STATE read so far**, exactly as it came. So the robot knows a WANT's age whatever sat in a cable or buffer. Not a time of the laptop.
- `eyes`: 1 = the vision works right now (DESIGN 3), anything else = no. `stop`: 0 = go on, anything else = shut now, wheel off, the burst wished for is spent; stays until a WANT says 0.
- `burst`: the number to shoot next, over `spent`. **0, or any number but the one being shot, ends that burst: "all seen"**: keep it until the balls were seen. Missing = 0. `balls`: 1-4, else nothing is shot.
- `dist`: where the robot has to stand, 30-75 in, right within 4 in. `side l1 l2`: shown to the driver, 20, 60, 60 characters.
- `speed`: wheel ticks/s for the burst, and for the wheel outside one. 0 or missing = off. Shot only inside 1200 to min(2250, `top`) and within 12 % of the table at the robot's real `dist`. Any change in READY = back to AIM, new press.
- `table_id` (1 and up, new for every table, also after a `table_bad`) with `d` and `s`: 2-40 distances (rising, 30-75 in) and speeds (800-2250), rounded to 0.1 by the robot, never falling again once they rose.
  Over 20 = PCHIP through every point, up to 20 = the polynomial. Not taken in READY, SHOOT, SETTLE: send it until `echo_id` or `table_bad` answers.
- `ok`: 0 = the table is only what `speed` is held against, 1 = it passed the check, echo and save it (0 -> 1 with the same id is fine). `echo`: the robot's own speeds at 33, 33.5 ... 72 in (79), in every STATE until `echo_ok`.
- `echo_ok`: the `table_id` whose `echo` is right. Then it is saved: `table_saved` becomes that id, or `table_bad` says why not. `angle gain shots verify_in verify_balls` go into `result.properties` (`shots`: `distance:wheel:short:in:long:wide:stayed;...`).
- Printable ASCII; `\uXXXX` is read as `?`. No `NaN`, `true`, objects or double keys: that closes the connection. `null` = missing. Unknown keys are fine.
- **Alive** = the last WANT was for this session, `eyes` 1, `stop` 0, `seen` under 0.40 s old. Normal: 0.05-0.2 s. A dropped connection counts at once. Silent 10 s: wheel off. Of several between two loops the newest counts, but a `stop` or `eyes:0` isn't lost.

## A burst
DRIVE (alive, within 4 in, still 0.3 s) -> AIM (0.3 s of `burst` > `spent`, speed allowed, turret on target, wheel within 25, battery >= 10.5 V) -> READY -> **a press that began after READY did** -> SHOOT -> SETTLE 1.5 s -> JUDGE until a higher `burst`, 10 s at most -> DRIVE.
- `permit` ends in the loop that sees it, the number is spent: trigger up, no real pad packet for 0.25 s, WANT over 0.40 s, eyes, stop, a stick over 0.1 or another button on either pad, 1 in or 2 deg moved, turret over 4 deg off or cut off, a wheel fault, battery < 9.5 V, a loop over 0.3 s, 8 s.
- **Fresh press:** seen up in a real packet of the same pad, the Driver Station heard without a 0.25 s gap, then two packets that say held, all after READY began. A press with something in its way is used up: let go, press again.
  A press is told up to 0.08 s late (40 ms tick, one lost packet) and a heartbeat can slip in before it, so "up" is only believed until 0.08 s before the last but one sign of life; the rumble and "HOLD RIGHT TRIGGER" come 0.35 s after READY began.
  After a gap two heartbeats without a pad packet are as good as a release (a held trigger is sent every 40 ms). Made-up packets and packets older than the last one never count.
- From the CAMERA page to a by-hand page nothing feeds until the trigger was seen up. Without a laptop the tuner never gets here. No drive command exists. One ball already past the blocker can still fly.
