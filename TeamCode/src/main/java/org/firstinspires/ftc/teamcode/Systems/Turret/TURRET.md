# Turret

How it behaves, the numbers and their history: AGENTS.md "Turret control and tuning" (the long form) and DEV_NOTES turret entries.
Hardware: 2 Axon Max CR (`lturret`, `rturret`) 80T->20T, 18T->72T (net 1:1); ELC Encoder V2 quadrature (motor port) on the 18T
shaft (4 turns per turret turn).

- `TurretBase`: hardware. Volts out through `TurretSafety` (hard limit, dead-encoder cutoffs, servo wake, uncounted cap; pure, the
  Sim runs it), angle in via `Utility/Encoder` (relative: zeroed at INIT, or `continueFrom` the auto's offset in TeleOp).
- `TurretAbsolute` (pure): the encoder's analog output -> turret degrees within ±45° at INIT (home exact when `turretAbsolute` is
  wired and calibrated); `Tracker` fits it against the counts during CALIBRATE. Travel −175°…+200° (cable chain).
- Handoff: `Utility/HandoffState` (pose + turret offset, glitch filter) via `AutoHandoff`. TeleOp holds home until the pose is known.
- `TurretController`: pure Java (Sim runs it). Position PID -> speed -> volts through `TURRET_GAIN` + friction; pulse hold near a
  still aim; friction learned during the match.
- `TurretRoute`: picks the in-travel angle (±200°) for an aim, swings only past an end, re-picks after relocalization jumps.
- Aim comes from `Systems/Shooter` (goal, home heading 0 = forward, rate feedforward). The controller leads that rate by its change
  over `TURRET_FEED_LEAD_SECONDS` (0.12: the ~0.12 s command delay; turn-stop overshoot 10.8 -> 4.6 deg in Sim, evolution T18).
- Tuners: `Tuners/TurretAutotuner` + `TurretAutotuneEngine` (encoder check, CALIBRATE ticks/deg + directions, delay, friction,
  gains, match course; build pulls results into `TunedConstants`), `TurretManualTuner`, the Match Load Tuner (`Tuners/Load`,
  turret holding/tracking under match load). Offline: `tools/turret_fit.py`.
