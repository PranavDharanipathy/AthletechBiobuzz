# robot_link: laptop <-> robot over USB (Shot Cam)

2026-12-29. Design only: no service code written, no adb, no robot touched. Tags: [M] measured here (team logs / SDK 12.0.0 source read here),
[S] stated by a source, [Sim] my simulation on assumed delays, [G] guess to test. SDK paths are inside the `*-12.0.0-sources.jar` in the gradle cache.

## 1. Decisions
1. **Same OpMode, new page.** Add a CAMERA page to `FlywheelInterpolationTuner` ("Flywheel Shot Tuner"). No laptop = today's tuner, unchanged.
2. **Deadman = hold gamepad 1 RIGHT TRIGGER, a fresh press per burst.** Laptop permits, person holds, robot shoots; letting go stops. It is
   what the tuner already does ("hold RIGHT TRIGGER until empty"), so intake / FIArm / Blocker code paths stay the same.
   It must be a trigger, not a button: the Driver Station stops re-sending a pad whose sticks and triggers are at rest after 1 s (buttons
   don't count, `Gamepad.atRest`), so a held bumper or A can't be told from a dead radio. A held trigger is re-sent every ~40 ms. [M: source]
3. **Both must be alive to open the blocker:** trigger packets < 250 ms old AND a laptop "I'm watching" message < 400 ms old. Checked on the loop thread.
4. **One port, 31666, one thread, own small protocol** (length-prefixed little-endian frames; `GET` gets a read-only status page).
5. **Laptop talks to the adb server's socket itself** (127.0.0.1:5037: `host:transport:<serial>`, then `tcp:31666`), not `adb forward`.
   Fallback, same protocol: straight TCP to 192.168.43.1:31666. `adb forward` only if a browser should open the page over USB.
6. **Clock: hub `System.nanoTime()` and laptop `time.perf_counter_ns()`**, never wall clocks. 10 pings/s, low-RTT filter + drift line.
7. **Laptop owns the plan and the score; robot owns safety, aim and the burst.** Everything the laptop sends is a request the robot may refuse.
8. **Robot ball contacts are a hint, not the ball count** (section 2). Camera counts; stream raw encoder counts so the laptop can find dips itself.

## 2. What the team's logs say [M]
Run `logs/RobotLog/20280629-185540-FlywheelInterpolationTuner` (new two-motor wheel, 16650 loops, 541 s):
- Loop p50 28.1 / p95 44.6 / p99 56.6 / max 130.9 ms. While the trigger is held 29.5 / 45.8 / max 75. So a command waits 0-45 ms for a loop.
- A ball contact is known ~94.5 ms after it happened (p50; p95 112, min 80, max 147). It is dated back (`lastContactTime`), so use its time, not arrival.
- **Contacts don't count balls on this wheel.** Trigger presses vs contacts (driver submitted 4 balls each): 9 contacts over 3 presses, 7, 4, 4;
  at 1946 ticks/s presses gave 5, 2, 7, 1. In the 7.25 s press at 1946 the blocker stayed open and contacts came with the wheel 34-54 OVER target
  (belts catching and letting go, DEV_NOTES 12-29). A burst must not end on "N contacts".
- The feed gate opens and shuts 10-17 times in a 4 ball burst; 4 balls took 3.3-5.2 s. Shot spacing is seconds/ball here, not 0.15-0.4 s.
- Battery fell to 10.16 V (median 11.74). Low battery = wheel can't hold; must be a gate, not a footnote.
- Pose drifts ~4.6 in per axis between relocalizations (AGENTS.md, LM3 audit). Bigger than the 4 in station tolerance: force a relocalize every
  station (or let the camera check the robot's spot), and stream pose age.

## 3. What the SDK does [M: source, 12.0.0]
- **DS lost -> OpMode stopped after 2.0 s** (`SendOnceRunnable.ASSUME_DISCONNECT_TIMER`, `EventLoopManager.onPeerDisconnected`). Until then
  `gamepad1` keeps its last values: a held trigger stays held for 2 s. Hence our own 250 ms check.
- DS sends a gamepad each 40 ms tick while not at rest or < 1 s since a change (`MS_BATCH_TRANSMISSION_INTERVAL`, `GAMEPAD_UPDATE_THRESHOLD`).
- Freshness hook: `NetworkConnectionHandler.getInstance().pushReceiveLoopCallback(...)`; in `gamepadEvent` store `System.nanoTime()` when user is ONE,
  return `NOT_HANDLED`. Internal package, public method: recheck on SDK upgrades. Remove it at stop.
- That also ignores a browser: slothboard's dashboard can write `gamepad1` when no real pad is assigned (`FtcDashboard.updateGamepads`, 500 ms watchdog).
  Those never arrive as gamepad packets, so they can't hold the deadman.
- **stop() can't shut the blocker:** `callActiveOpModeStop` sets `preventDangerousHardwareAccess` and fail-safes the hubs before user `stop()`; servo
  pulse writes are refused then, motor power 0 is allowed. Fail-safe kills motors and servo outputs, so nothing feeds; the wheel coasts.
- stop() stuck > 900 ms = app restart. Thread join must be short (<= 200 ms).
- App dies: Lynx modules time out after 2.5 s without messages (`msKeepAliveTimeout`), so motors may run that long. Nothing on the laptop can shorten it.
- Hub wall clock is set from the DS on connect (`heartbeatEvent` -> `setWallClockTime`). It jumps; logs are named 2028.
- SDK web server: NanoHTTPD on 8080 (thread per request), websockets on 8081 with 1 decoder thread, messages handed to the default thread pool.
  Usable, but no control over latency or threads: own port is better. Keep 8080 `/hwmonitor/api/live` to learn which OpMode is running.
- Telemetry goes out at most every 250 ms: fine for text, use rumble for "now".

## 4. The service (`Utility/ShotLink/ShotLink.java`)
- **Life:** opens in the OpMode's `init`, closes in `stop` and from `onOpModePostStop` (crash). Not app-lifetime: standing rule (threads stop with the
  OpMode), no open port in a match, and a Sloth hot reload would leave an old class holding the port. Laptop tells "wrong OpMode" from port 8080.
- **Thread:** one daemon, `MIN_PRIORITY`, NIO `Selector` (copy `LimelightBridge`): accept, read, write, up to 4 clients. Blocks when idle.
  Java priority 1 also puts it in Android's background group, so wakeups can be late: only the clock filter and the RTT cope with that.
- **Loop -> thread:** `publish()` once per loop, at the end: copies ~45 doubles into a preallocated ring (64 frames) under a short lock (as `Recorder`), then
  `selector.wakeup()` if a client is on. Events: ring of 256 preallocated slots with ids. No allocation, no hardware reads: only cached state.
- **Thread -> loop:** commands are parsed on the I/O thread, checked, left in one `AtomicReference` slot; STOP is a volatile flag that wins over all.
  The loop takes the slot once, applies or refuses, acks. Alive time is a volatile long.
- Slow client: its oldest STATE frames are dropped (counter), events never; > 256 KB queued = closed.
- Bind 0.0.0.0:31666, `SO_REUSEADDR`, `TCP_NODELAY`. Bind fails: DS shows "port 31666 busy: restart the robot app"; the tuner still works by hand.
- `GET /` = one asset page (state, read only), `GET /state` = JSON. No `POST`: a web page in some browser can't command the robot. Commands need the
  first line `SHOTCAM/1 ...`, which a browser can't send. Anyone on the robot's Wi-Fi can still watch, or ask to take control; none can shoot without the trigger.

## 5. Protocol (v1)
Client's first line: `SHOTCAM/1 <view|control> <client id, 8 hex> <name>\n`. Then frames both ways, little-endian:
`u16 length | u8 type | u8 flags | u32 seq | i64 t_ns (sender's clock) | payload`.

Robot -> laptop
| type | payload |
|---|---|
| 1 HELLO | JSON: proto, session (id made at INIT), run folder, opmode, alliance, limits (min/max speed, max burst s), channels [[name, unit]...], next event id, controller name |
| 2 STATE | f64 x channels, once per loop. `t_ns` = loop start |
| 3 EVENT | u32 id, i64 t_ns (when it happened), u8 kind, u32 burst, f64 a, b, c, short text |
| 4 ACK | u32 command id, u8 code (0 done, 1 refused, 2 bad, 3 not controller, 4 old session, 5 wrong step), text for the person |
| 5 PONG | i64 t1 (echo), i64 t2 (read), i64 t3 (just before write) |

STATE channels (hub time everywhere, s; inches; degrees; wheel ticks/s): `t, step, burst, pose.x, y, heading, vx, vy, omega, pose_age_s, inches_since_reloc, still, distance,
wanted_distance, goal.x, goal.y, scoring_side, turret.x, turret.y, turret.angle, turret.target, turret.error, turret.on_target, turret.cut, wheel.target, wheel.speed, wheel.count1,
wheel.count2, wheel.count_time, wheel.power, wheel.load_v, wheel.encoder_dead, contacts, blocker.open, feeding, gate_error, intake.speed, battery, trigger, pad_age_ms,
laptop_age_ms, loop_ms, fault_bits, dropped`. ~45 x 8 B x 35 Hz = 13 kB/s.
- Raw `count1/count2/count_time` are the point: the laptop fits wheel speed with past AND future samples at the launch time it saw. Better than the live
  observer, and it survives false contacts.

EVENT kinds: CONTACT (a = speed the ball met, b = target, c = wheel accel), BLOCKER (a = 1 open), BURST_START, BURST_END (text = why), STEP, RELOCALIZED (a, b, c = x, y, heading),
POSE_JUMP, CELL_SIDE, FAULT, CLEARED, HUB_RESET, BUTTON, COMMAND (every accepted command, for the log). All also go to `Recorder.note`.

Laptop -> robot (JSON payload, except PING and ALIVE, which are fixed binary)
| type | fields | robot's checks |
|---|---|---|
| 129 PING | i64 t1 | - |
| 130 ALIVE, 10/s | u8 eyes_ok, u16 frame_age_ms, u32 last state seq | counts only if eyes_ok and frame_age <= 300 ms, from the controller |
| 131 TAKE / 132 RELEASE | name | free, or owner silent > 3 s and not shooting |
| 133 GOTO | id, session, distance_in, tolerance_in, side, text | 30-75 in; not while shooting |
| 134 SPEED | id, session, ticks_s | clamp (section 7); not while shooting; 0 = stop wheel |
| 135 BURST | id, session, burst, balls 1-4, speed, distance_in, max_s | step must be READY-able; replaces an unused one; dies after 60 s |
| 136 BURST_DONE | burst, seen | "I saw them all": blocker shut. Normal end of a burst |
| 137 STOP | reason | always obeyed, any client, any step |
| 138 RESULT | burst, in, short, long, wide, stayed, text | stored + shown |
| 139 TABLE | id, session, distances[], velocities[], valid, checks in/balls, angle, gain, shots | section 6 |
| 140 SAY | two lines, 60 chars | shown on the DS |
| 141 EVENTS_FROM | id | re-sends the ring from there |
Same command id twice = same ACK, done once. A command from an older `session` is refused, so nothing queued before a cable pull or restart acts later.

## 6. OpMode state machine
| step | DS says (big line) | leaves when |
|---|---|---|
| 0 INIT | existing INIT screen + "Laptop: plug USB / not needed" | START |
| 1 LOCATE | drive into the GARDEN corner, press MAIN | relocalized while still |
| 2 WAIT_LAPTOP | "PLUG IN THE LAPTOP" + why | controller alive. START/options = by hand page |
| 3 DRIVE | "DRIVE TO 45 in: now 52, 7 closer. LOAD 4" | in tolerance and still 0.3 s |
| 4 AIM | "WAIT: turret / wheel 1390 of 1450" | on target, wheel in band 0.3 s, no fault, BURST waiting, laptop alive, trigger seen released |
| 5 READY | "HOLD RIGHT TRIGGER" + 1 rumble | trigger pressed fresh |
| 6 SHOOT | "SHOOTING 2 of 4. Let go = stop" | BURST_DONE, release, stop reason, or max_s (default 8) |
| 7 SETTLE | "DON'T MOVE, watching" | 1.5 s after the blocker shut (flight up to 1 s + late contacts 0.6 s) |
| 8 JUDGE | "scoring..." then "3 IN, 1 SHORT" + 2 rumbles | RESULT, or 10 s without one: burst thrown away |
| 9 CHECK | as 3-8, on the new table | laptop says passed / missed |
| 10 DONE | table + "connect and build to use in matches" | - |
| 11 FAULT | what broke, what to do | cleared, then back to DRIVE (never straight to SHOOT) |
- Code: `Blocker.update` gets one extra condition, `permit` (shoot = trigger && permit && aim gate && feed gate). `permit` also drives `intakeSystem.shootOnRightTrigger`,
  so no permit = no feed. Default `permit = true` keeps every other OpMode as is. Pressing the trigger outside READY: long rumble, nothing moves.
- Max feed is 4 balls: the robot holds 4, so an overrun costs nothing. "Exactly N" with N < 4 can't be promised: a ball within 0.12 s of the wheel is past the blocker.
- **TABLE:** 2-20 points, distances rising in 30-75, speeds 800-2300 (the build's own limits, `TuningAnalyzer.flywheelShots`) and <= `ShotTuneEngine.maxSpeed()`. Live
  in this OpMode only, for the check bursts. `valid = true` is accepted only after CHECK passed on that very table; then `FlywheelSession.save` writes
  `result.properties` (`shooter=two_motor_1_2, kind=shots, valid, distances, velocities, angle, exit_gain, shots, verify_in, verify_balls, wheel_run`) and the
  existing build pull puts it in `ShooterConstants`. Not into the statics: it would silently vanish at the next app restart.
- Shot physics (`shotMissInches`, feed window) read `ShooterConstants`' own table: give the tuner's table to `Shooter` through `manualFlywheelVelocity`, as today.

## 7. Safety
- Shoots only: person pressed START, page is CAMERA, step READY, fresh trigger press, all gates true. INIT never moves anything from the laptop. The laptop can't INIT or START.
- **Stops (blocker shut + intake stopped the same loop):** trigger released; any stick over 0.1 or any other button on either pad; STOP; laptop age > 400 ms or eyes not ok;
  pad age > 250 ms; robot moved > 1 in or > 2 deg; turret off > 4 deg, cut off or turning; flywheel encoder dead, overspeed or wheel fault; hub reset; battery < 9.5 V; max_s.
- Worst case from cause to blocker command: limit + one loop: pad 250 + 45 = ~0.3 s, laptop 400 + 45 = ~0.45 s, trigger let go = DS tick 40 + loop 45 = ~0.09 s. Then servo travel [G ~0.1 s].
  **One ball already past the blocker can still fly** (commit 0.12 s).
- After any stop: the same burst never resumes; new BURST and new press.
- Speed: `[1200, min(2250, wheelTop)]`, and within +-12% of the fit's (or current table's) speed at the measured distance; change <= 150 between bursts at one distance [G, tune].
  `FLYWHEEL_MAX_SPEED` 2400 cut stays underneath. Laptop silent > 10 s outside a burst: wheel off.
- **No drivetrain command exists in the protocol.** The person drives; sticks always work; pose hold off on this page.
- People: page and DS say "nobody behind the HIVE, eyes covered". (I did not find or check a rule text for practice.)

## 8. Clock sync
- offset = ((t2-t1)+(t3-t4))/2, rtt = (t4-t1)-(t3-t2); the error can't exceed rtt/2 whatever the delays do. NTP keeps the lowest-delay of 8 samples (RFC 5905).
- Ours: 10 pings/s; every 2 s keep the lowest-RTT one; weighted line through the last 60 s of those, slope held to +-200 ppm; under 10 s of data use the best ping.
  Convert at the event's own time. Report `bound = best rtt / 2`; if bound > 2 ms say "clock not good" and don't score speed from this burst.
- [Sim] 15 min, 80 ppm drift, scheduler spikes up to >50 ms, one-way base picked to give RTT p50 1.7 ms: error p95 0.02 ms, max 0.24; with 0.6 ms constant one-sided delay 0.30 (as theory: half the
  asymmetry). Wi-Fi-like (rtt p50 7, p95 37): p95 0.26-0.49, max 0.84. After a 2 min gap max 1.5 ms (USB). Using the last ping raw: p95 ~3 ms, max > 50 ms.
  First try fell back to a median when the slope was off: 4.8 ms error on Wi-Fi with drift. Clamp the slope instead.
- Published adb echo: 1.7 ms p50, 2.8 ms p95 (Mac to an Android tablet, 2026-11). Control Hub: unknown [G], and Android 7's background group can only add delay, which the bound shows.
- Drift: PC crystals +-30-50 ppm [S]; two of them 100 ppm = 6 ms/min, so the line matters across a pull.
- `perf_counter` = QPC, which keeps counting through sleep; hub `nanoTime` stops only in deep sleep (hub has none in use [G]). App restart keeps nanoTime (since boot); reboot resets it -> new session id -> drop the clock.
- Cross-check without trusting pings: launches seen by the camera against dips in the raw counts, one shift per session. If it disagrees by > 15 ms, the CAMERA time stamp is wrong
  (exposure, driver buffering, rolling shutter), not the link. At 30 fps the camera is the weak clock by ~10x.

## 9. Laptop side
- One connection thread + one ALIVE thread. ALIVE's `eyes_ok` comes from the detector (new frame processed, HIVE pose locked, up CELL seen), so a frozen vision process stops the robot even with a healthy socket.
- `host:track-devices` on one kept socket: plug / unplug is pushed, no polling. Pick the device with `getprop persist.ftcandroid.serialasusb` = true (what the SDK calls a Control Hub); none or 2 = ask.
- Start the server only if 5037 is shut: `adb start-server` with CREATE_NO_WINDOW. Never `kill-server`; use the SDK's platform-tools adb. Another program with a different adb version kills the server
  ("doesn't match this client; killing..."): every stream drops; reconnect loop handles it.
- Connecting: `OKAY` to `tcp:31666` = someone listens; `FAIL closed` = OpMode not in INIT/run. (With `adb forward` a connect always succeeds and then closes, and the forward itself is deleted at each unplug.)
- Retry 0.25, 0.5, 1, 1 ... s; USB first, then 192.168.43.1. Same session id = go on, `EVENTS_FROM` last id.
- `SetThreadExecutionState(ES_CONTINUOUS | ES_SYSTEM_REQUIRED | ES_DISPLAY_REQUIRED)` while tuning. It can't stop a closed lid.
- Stay on normal Wi-Fi with USB in: internet stays for `claude -p`. On the robot's Wi-Fi there is none; the tuner must not need it.
- **Cable: USB A-to-C only.** C-to-C "do not work properly with the Control Hub" [S, FIRST]. Port is USB 2.0 [S, REV].
- Plugging only for the shots is a supported way of working: a cable round a driving robot is a snag. Link lost in DRIVE isn't an error.
- Person sees: the DS's big line, link light (USB / Wi-Fi, clock bound ms, battery), robot dot on the field, last burst's balls, next spot, one STOP button (space bar).

## 10. Failures
| what happens | robot | laptop / person |
|---|---|---|
| cable pulled mid-burst | adb closes the stream (EOF) or 400 ms silence: shut, BURST_END "laptop lost", wheel holds 10 s | burst thrown away unless all 4 were already seen; reconnects, replays events |
| cable pulled while driving | shows "LAPTOP: unplugged, plug in at the spot" | keeps the plan |
| OpMode stopped mid-burst | SDK fail-safe; port closes | "OpMode stopped"; finished bursts are safe (laptop file per burst + RobotLog on the hub) |
| OpMode restarted | new session id, must relocalize | resends plan and finished bursts' fit, not commands; distance checked again |
| wrong OpMode | port shut | reads 8080 `/hwmonitor/api/live`: "RedTeleOp is running: pick Flywheel Shot Tuner" |
| app or hub reboot | nanoTime may restart | new boot/session: clock dropped, 10 s before scoring |
| robot off / no adb | - | "No robot: cable A-to-C, robot on". adb `unauthorized` / `offline` named |
| DS Wi-Fi lost, trigger held | shut at 250 ms; SDK stops the OpMode at 2 s | "Driver Hub lost" |
| gamepad unplugged | DS sends an at-rest pad: released = stop | "pad" |
| laptop asleep / lid | 400 ms: shut | on wake: gap in QPC > 1 s, drop camera buffer, resync, new burst |
| laptop busy, vision frozen | eyes_ok false or age > 300 ms: shut | shows "camera stopped" |
| two laptops | second is view-only, ACK 3 with the first's name | takes over after 3 s of silence, never mid-burst |
| same laptop twice | same: different client ids | second start says so |
| adb server killed (Studio, REV client) | as a pulled cable | restart server, reconnect in ~1 s |
| two adb devices | - | picks the Control Hub, else asks |
| port busy | manual page works, DS line | "port busy" |
| slow loop > 100 ms | stream shows it; gates use nanoTime so limits hold at the next loop | burst flagged |
| loop frozen | nothing on the loop can act; hub module times out in 2.5 s | STATE silent > 300 ms: "ROBOT NOT ANSWERING: press STOP on the Driver Hub" |
| turret cut off / jam | FAULT, shut; Y re-arms (as now) | text |
| encoder dead / overspeed / wheel fault | FAULT, wheel feedforward or off (as now) | names the cable |
| hub reset | `HubRecovery`; burst ended | burst thrown away |
| battery < 11.5 V warn, wheel not in band for 5 s | AIM says "WHEEL CAN'T REACH 1950: charge" | skips far/near stations until swapped |
| pose jump / wall fix / > 4 min or > 300 in since relocalize | FAULT "RELOCALIZE" | bursts since the last good pose marked doubtful |
| CELL down | - | camera: SAY "reset the HIVE", no BURST until up |
| person shoots without permit | nothing feeds, long rumble | - |
| fewer than 4 balls come | max_s, or release | counts what it saw; "stayed" = 4 - seen |
| ALIVE ok but RESULT never comes | 10 s: thrown away | - |
| table refused | ACK 2 with the reason; old table stays | shows reason |
| bad bytes | frame > 4 KB, unknown type, NaN: close that client | logs |

## 11. Build order and tests (before the robot)
1. `ShotLinkCore` pure Java (frames, rings, commands, permit logic; no SDK, no Android) so `Sim` compiles it (`copyTeamCodeSources`) with `Clock`.
2. JUnit: every row above that has a robot reaction, each stop cause on each step, duplicate ids, old session, 10^5 random byte frames, slow client.
3. PC loopback: real server + the Python client + a delay/cut proxy (0-60 ms jitter, 80 ppm fake clock): sync error < 2 ms, no missed event, blocker shut within limits.
4. A fake robot on 127.0.0.1:31666 played from RobotLog frames, for the laptop UI and the vision agents.
5. On the robot, no balls, wheel off (needs the user): RTT over USB / Wi-Fi, `publish()` cost, loop time with and without a client, pull the cable, close the lid, drop DS Wi-Fi, time from each to blocker shut.
Repo duties: new thread + SDK internal hook go in ARCHITECTURE / DEV_NOTES; `RobotRecording` channels `link.*`; WIPTest untouched (no mechanism change).

## Sources
Repo (read 2026-12-29): `Tuners/FlywheelInterpolationTuner.java`, `Tuners/FlywheelAgent/{ShotTuneEngine,FlywheelSession}.java`, `FLYWHEEL_AGENT.md`, `TeleOp/TeleOpBaseOpMode.java`, `Systems/{Blocker,Shooter}.java`,
`Systems/Flywheel/{Flywheel,FeedGate}.java`, `Systems/Intake/{Intake,FIArm}.java`, `Systems/Vision/LimelightBridge.java`, `Utility/Recording/Recorder.kt`, `Utility/Monitoring/{MonitorWebServer,MonitorOpModeHook}.java`,
`Constants/*`, DEV_NOTES.md, evolution/robot.md, LOGS.md, Sim `TuningAnalyzer.java`.
FTC SDK 12.0.0 sources: RobotCore `EventLoopManager`, `OpModeManagerImpl`, `OpModeInternal`, `OpMode`, `SendOnceRunnable`, `NetworkConnectionHandler`, `Gamepad`, `AppUtil`, `LynxConstants`, `TelemetryImpl`; Hardware `LynxModule`, `LynxSetServoPulseWidthCommand`,
`LynxSetMotorConstantPowerCommand`; RobotServer `CoreRobotWebServer`, `TooTallWebSocketServer`. slothboard 0.3.2+0.6.0 `FtcDashboard`.
- adb services: https://android.googlesource.com/platform/packages/modules/adb/+/refs/heads/main/docs/dev/services.md
- adb client-server protocol: https://android.googlesource.com/platform/packages/modules/adb/+/refs/heads/main/docs/dev/overview.md
- adb wire protocol, one WRITE per READY, Android 7: https://android.googlesource.com/platform/system/core/+/refs/heads/nougat-release/adb/protocol.txt
- forward removed on disconnect: https://android.googlesource.com/platform/system/core/+/refs/heads/nougat-release/adb/adb_listeners.cpp
- streams closed when offline: https://android.googlesource.com/platform/system/core/+/refs/heads/nougat-release/adb/adb.cpp
- device `tcp:` service, Nagle off: https://android.googlesource.com/platform/system/core/+/refs/heads/nougat-release/adb/services.cpp
- FAIL reasons: https://android.googlesource.com/platform/packages/modules/adb/+/refs/heads/main/sockets.cpp
- server killed on version mismatch: https://android.googlesource.com/platform/packages/modules/adb/+/refs/heads/main/client/adb_client.cpp
- Java priority -> background group, Android 7: https://android.googlesource.com/platform/art/+/refs/heads/nougat-release/runtime/thread_android.cc
- adb echo measured (2026-11-22, one tablet, no sample count): https://github.com/roeehrl/streamcore/pull/59
- NTP: https://www.rfc-editor.org/rfc/rfc5905.txt
- QPC (sleep, 30-50 ppm; updated 2025-12-13): https://learn.microsoft.com/en-us/windows/win32/sysinfo/acquiring-high-resolution-time-stamps
- Python clocks: https://docs.python.org/3/library/time.html
- Android clocks: https://developer.android.com/reference/android/os/SystemClock
- keep awake: https://learn.microsoft.com/en-us/windows/win32/api/winbase/nf-winbase-setthreadexecutionstate
- C-to-C cables: https://ftc-docs.firstinspires.org/tech_tips/tech-tips/tech-tip-hub-tips/tech-tip-hub-tips.html
- Control Hub ports: https://docs.revrobotics.com/duo-control/control-system-overview/control-hub-basics
- Control Hub Wi-Fi adb 5555: https://ftc-docs.firstinspires.org/en/latest/programming_resources/shared/managing_control_hub/Managing-a-Control-Hub.html
Web pages were read through a summarizing fetch tool; adb/ART code was seen as its quotes, not whole files. My scripts: `robot_link/{loop,contacts,sync,sync2}.py` beside this file.
