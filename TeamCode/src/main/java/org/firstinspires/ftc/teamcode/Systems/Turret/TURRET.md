# Turret

How it behaves, the numbers and their history: AGENTS.md "Turret control and tuning" (the long form) and DEV_NOTES turret entries.
Hardware: 2 Axon Max CR (`lturret`, `rturret`) 80T->20T, 18T->72T (net 1:1); ELC Encoder V2 analog on the 18T shaft (4 turns
per turret turn).

- `TurretBase`: hardware. Volts out (friction, hard limit, dead-encoder cutoff, servo wake), angle in via `Utility/AnalogEncoder`
  (absolute within ±45° of straight back at INIT).
- `TurretController`: pure Java (Sim runs it). Position PID -> speed -> volts through `TURRET_GAIN` + friction; pulse hold near a
  still aim; friction learned during the match.
- `TurretRoute`: picks the in-travel angle (±200°) for an aim, swings only past an end, re-picks after relocalization jumps.
- Aim comes from `Systems/Shooter` (goal, home heading 180, rate feedforward).
- Tuners: `Tuners/TurretAutotuner` + `TurretAutotuneEngine` (build pulls results into `TunedConstants`), `TurretManualTuner`,
  `TurretLoadTuner`. Offline: `tools/turret_fit.py`.
