# Turret

How it behaves, the numbers and their history: AGENTS.md "Turret control and tuning" (the long form) and DEV_NOTES turret entries.
Hardware: 2 Axon Max CR (`lturret`, `rturret`) 80T->20T, 18T->72T (net 1:1); ELC Encoder V2 quadrature (motor port) on the 18T
shaft (4 turns per turret turn).

- `TurretBase`: hardware. Volts out through `TurretSafety` (hard limit, dead-encoder cutoffs, servo wake, uncounted cap; pure, the
  Sim runs it), angle in via `Utility/Encoder` (relative: zeroed at INIT, or `continueFrom` the auto's offset in TeleOp).
- `TurretAbsolute` (pure): the encoder's analog output -> turret degrees within ±45° at INIT (home exact when `turretAbsolute` is
  wired and calibrated); `Tracker` fits it against the counts during CALIBRATE. Travel −200° (right)…+165° (left): the drag chain runs out ~40° sooner to the left (REALITY.md). Logs show encoder degrees = minus these.
- Handoff: `Utility/HandoffState` (pose + turret offset, glitch filter) via `AutoHandoff`. TeleOp holds home until the pose is known.
- `TurretController`: pure Java (Sim runs it). Position PID -> speed -> volts through `TURRET_GAIN` + friction; pulse hold near a
  still aim; friction learned during the match. Error judged at position + speed × `TURRET_PREDICT_SECONDS` (0.033).
- Ringing fix (2026-12-11): the turret moves ~0.08 s after a command (closed-loop replay of the 19:15 log matched only at
  0.075-0.085 s); with the tuned kp that rang ±10° at ~3 Hz after turn-stops. kp = `TURRET_KP_SCALE` × TunedConstants, 0.6 + 0.03 s then: replay
  overshoot 6.4 -> 1.1° mean, reversals 0.93 -> 0.04, tracking 13.1 -> 12.4° rms, holding same (`TurretRingingReplay`). The
  Autotuner writes `kp_scale` and the build pull / `bb tune-loop apply` divide it out, so TunedConstants stays unscaled.
- **0.7 / 0.033 since 2026-12-30** (evolution T39, Sim on the logged aim, not on the robot yet). Back: `TURRET_KP_SCALE = 0.6`, `TURRET_PREDICT_SECONDS = 0.03`. Go back if the next log's turn-stops pass the goal by more
  than the 2.8 deg mean of the runs before. The scale is read once at the start: on the dashboard change `TURRET_KP_FAR` / `_CLOSE`.
- `TurretSpeedCheck` (pure, inside `TurretSafety`): degrees turned on pushes of 3 V or more against a speed table; every 60 deg due is one stretch, under 0.4 a jam (ignored), under 0.84 +1, else -2, told at 4. On the logs: 7 of 9 half-speed
  runs told after 12-57 s, none of the 88 others; needs hard pushes, so autos rarely tell. 20 deg against a push of 1.5 V = the encoder counts backwards: off until the OpMode starts again (most in 99 runs: 6.8 deg).
  Told? Turret free, power on, push one servo at a time (`TurretBase.setVolts(left, right)`), check both plugs, power cycle and note if it comes back.
- **Y after a cutoff** (`TurretSafety.rearm`): one short push (`TURRET_KICK_*`: 2 V over breakaway, 0.2 s, then a 0.2 s look), on again only if the encoder counts 1 deg. First away from where it was pushing (off the jam, or back
  the way a dead encoder let it go), the next press the other way for as long, never outward within 35 deg of an end. Sim: a dead encoder ends at most one push (50 deg) from where the cutoff left it after 18 presses, where it went
  round and round before; after a jam it is back on the aim as fast. Counting backwards: Y does nothing until the OpMode starts again (`TurretRearmPromiseTest`). The first cutoff itself is as before: a dead encoder in a fast turn has
  already let it go 80-110 deg.
- **The ends:** toward an end it asks for at most (degrees left + `TURRET_END_PAST_DEGREES` (6)) / `TURRET_END_LONG_LOOP_SECONDS` (0.37), and when it is faster than its limit it asks for `TURRET_END_BRAKE` (0.5) of the excess less. One loop of
  0.12 s or more comes 22 times in 293000 TeleOp loops, 0.25 s or more 9 times, and the last volts go on through it. Sim: one of 0.2-0.34 s anywhere in a turn to an end carried it over 18 deg past in 141 of 1440 turns, now 0 (13 deg
  at most). The price: in a steady spin the turret is 9 deg short of the end when the aim swings round (2-8 before; over 10 fails `matchAimUsesTheWholeTravel`, which 0.4 / 5 did). Seconds or brake at 0 = off.
  Pushed that slowly for 0.2 s without moving it asks for 0.55 V over breakaway: less starts no stiff turret and hides a dead encoder from the cutoff (evolution T44, `TurretCutoffTest`).
- Timing: angle read, volts at the servos 0.019 s later (HardwareMonitor events, `turret.readToSend`), motion 0.057 s after that (`turret.deadTime`). The Sim sends them that late. It is an average: a push against the way it turns bites after ~0.033 s, coasting is slower than the Sim's (evolution T44).
- Plants: `TurretPlants` (still starts) and `TurretMovingFit.params` (fitted moving: tc 0.03, 2500/2600 deg/s^2; delay from the replay).
- Autotuner in slow loops: refused over 50 ms (mean; before the tuning starts, and at the end), a warning over 45. Sim, 16 tunes each, matches with the same loops against the code's gains: 50 ms no gain (ready -0.002 s), 55 ms +0.039 s,
  70 ms +0.029 s, always more passes of the ends. In 33 ms matches those same tunes are better (-0.055 s), but loops that slow in the tuner mean slow ones in the match. Real runs had 9-42 ms.
- `TurretRoute`: picks the in-travel angle for an aim, swings only past an end, re-picks after relocalization jumps.
- Aim comes from `Systems/Shooter` (goal, home heading 0 = forward, rate feedforward). The controller leads that rate by its change
  over `TURRET_FEED_LEAD_SECONDS` (0.12: the ~0.12 s command delay; turn-stop overshoot 10.8 -> 4.6 deg in Sim, evolution T18).
- Tuners: `Tuners/TurretAutotuner` + `TurretAutotuneEngine` (encoder check, CALIBRATE ticks/deg + directions, delay, friction,
  gains, match course; build pulls results into `TunedConstants`), `TurretManualTuner`, the Match Load Tuner (`Tuners/Load`,
  turret holding/tracking under match load). Offline: `bb turret-fit`.
- `SpinPredictor` (pure): robot spin from the drive's turn command (`Drivetrain.lastTurnCommand`, 0.06 s delay, 0.13 s lag); Shooter feeds
  the turret the spin due in `TURRET_STICK_LEAD_SECONDS` (TeleOp only; `TurretBase.rateLeadOff` drops the controller's own rate lead).
- Aim gate (`Blocker.aimGate`): within `TURRET_AIM_GATE_ENTER_DEGREES` 1.5 feeds at once; after 0.4 s 4 deg is enough; after 1.2 s, or with the encoder dead, it feeds anyway.
- Pose: `SoftPoseLocalizer` -> `PoseFilter` (zeros, jumps, pod skew). Walls correct it: `WallFix` (gamepad 1 A, and by itself when the pose is through a wall).
- Hub reset: `TurretBase` keeps the angle, `HubRecovery` turns the outputs back on.
- Pulses: longest `TURRET_PULSE_LONGEST_SECONDS`, shorter near the travel ends; learned friction also raises the cutoff's threshold.
- Encoder dead in a hold: each push without a count adds (its strength, x1-4) x (its length / `TURRET_PULSE_MAX_SECONDS`); at `TURRET_PULSE_DEAD_ENCODER_PUSHES` (12) it is cut. Counting 8 pushes of any kind turned it 99-125 deg blind at 4 deg off (35-49 now) and cut good turrets on stiff spots.
