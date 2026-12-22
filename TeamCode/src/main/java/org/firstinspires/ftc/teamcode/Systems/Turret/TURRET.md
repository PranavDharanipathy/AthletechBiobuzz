# Turret

How it behaves, the numbers and their history: AGENTS.md "Turret control and tuning" (the long form) and DEV_NOTES turret entries.
Hardware: 2 Axon Max CR (`lturret`, `rturret`) 80T->20T, 18T->72T (net 1:1); ELC Encoder V2 quadrature (motor port) on the 18T
shaft (4 turns per turret turn).

- `TurretBase`: hardware. Volts out through `TurretSafety` (hard limit, dead-encoder cutoffs, servo wake, uncounted cap; pure, the
  Sim runs it), angle in via `Utility/Encoder` (relative: zeroed at INIT, or `continueFrom` the auto's offset in TeleOp).
- `TurretAbsolute` (pure): the encoder's analog output -> turret degrees within ±45° at INIT (home exact when `turretAbsolute` is
  wired and calibrated); `Tracker` fits it against the counts during CALIBRATE. Travel −165°…+200° (cable chain at −177..−187).
- Handoff: `Utility/HandoffState` (pose + turret offset, glitch filter) via `AutoHandoff`. TeleOp holds home until the pose is known.
- `TurretController`: pure Java (Sim runs it). Position PID -> speed -> volts through `TURRET_GAIN` + friction; pulse hold near a
  still aim; friction learned during the match. Error judged at position + speed × `TURRET_PREDICT_SECONDS` (0.03).
- Ringing fix (2026-12-11): the turret moves ~0.08 s after a command (closed-loop replay of the 19:15 log matched only at
  0.075-0.085 s); with the tuned kp that rang ±10° at ~3 Hz after turn-stops. kp = `TURRET_KP_SCALE` 0.6 × TunedConstants: replay
  overshoot 6.4 -> 1.1° mean, reversals 0.93 -> 0.04, tracking 13.1 -> 12.4° rms, holding same (`TurretRingingReplay`). The
  Autotuner writes `kp_scale` and the build pull / `tune_loop.py apply` divide it out, so TunedConstants stays unscaled.
- Plants: `TurretPlants` (still starts) and `TurretMovingFit.params` (fitted moving: tc 0.03, 2500/2600 deg/s^2; delay from the replay).
- `TurretRoute`: picks the in-travel angle (±200°) for an aim, swings only past an end, re-picks after relocalization jumps.
- Aim comes from `Systems/Shooter` (goal, home heading 0 = forward, rate feedforward). The controller leads that rate by its change
  over `TURRET_FEED_LEAD_SECONDS` (0.12: the ~0.12 s command delay; turn-stop overshoot 10.8 -> 4.6 deg in Sim, evolution T18).
- Tuners: `Tuners/TurretAutotuner` + `TurretAutotuneEngine` (encoder check, CALIBRATE ticks/deg + directions, delay, friction,
  gains, match course; build pulls results into `TunedConstants`), `TurretManualTuner`, the Match Load Tuner (`Tuners/Load`,
  turret holding/tracking under match load). Offline: `tools/turret_fit.py`.
- `SpinPredictor` (pure): robot spin from the drive's turn command (`Drivetrain.lastTurnCommand`, 0.06 s delay, 0.13 s lag); Shooter feeds
  the turret the spin due in `TURRET_STICK_LEAD_SECONDS` (TeleOp only; `TurretBase.rateLeadOff` drops the controller's own rate lead).
- Aim gate (`Blocker.aimGate`): within `TURRET_AIM_GATE_ENTER_DEGREES` 1.5 feeds at once; after 0.4 s 4 deg is enough; after 1.2 s, or with the encoder dead, it feeds anyway.
- Pose: `SoftPoseLocalizer` -> `PoseFilter` (zeros, jumps, pod skew). Walls correct it: `WallFix` (gamepad 1 A, and by itself when the pose is through a wall).
- Hub reset: `TurretBase` keeps the angle, `HubRecovery` turns the outputs back on.
- Pulses: longest `TURRET_PULSE_LONGEST_SECONDS`, shorter near the travel ends; learned friction also raises the cutoff's threshold.
