---
name: controller-tuning
description: How to tune controllers on this robot - system identification, feedforward first, step/relay tests, paired ABBA trials against battery drift, holistic per-ball judging, autotuners and sim replays. Use when tuning or re-tuning any gain/constant, reading a tuner's output, or deciding whether a change really helped.
when_to_use: "tune", "gains", "kp", autotuner, "is it better", A/B, re-tune after hardware change, tuner results, SHT session.
---

# Controller tuning

## Rules (in order)
1. **Power first** (M8): fresh battery (>12.5 V rest); judge only on > 10 V data. Sag fakes "better/worse".
2. **Hardware changed? Re-identify** before tuning (memory: hardware-changes-first). Ask if a mechanism changed.
3. **Identify, then feedforward, then feedback.** Open-loop holds give kV and kS; ramps give breakaway; steps give tau and delay.
   Fit, don't eyeball. Then kp from margin (`control-theory/scripts/loop_margin.py maxkp`), then kd/ki only if data says.
4. **Tune in context** (holistic, AGENTS.md): in the full TeleOp at match load (`Tuners/Load/MatchLoad`), judged on the outcome
   (per ball: `HyperTune.Ledger`), weakest link first. A turret tuned on a quiet bench fails with the flywheel and intake on.
5. **Paired trials (ABBA)**: alternate old/new burst by burst, judge differences, stop at a clear win (1.5 sigma). Never compare
   a morning run to an afternoon run.
6. **Score what matters**: settle time, overshoot, final error, holding jitter, volt flips (shake), and outcome (balls in).
   One number hides trade-offs; log them all.
7. **Small steps, one knob at a time** unless the tuner searches jointly; keep the previous value to revert.
8. **Sim before robot when the Sim runs the code**: replay logs (`TURRET_TUNE=1 ./gradlew :Sim:test --tests "*TurretTuning*"`,
   `FLYWHEEL_TUNE=1`), check against stickier/worse plants too (robustness), then the robot decides.
9. **Write it down**: `evolution/<system>.md` after any data (what, numbers, kept/dropped, why). Tests aren't re-fit to pass (TESTING.md).

## Repo tuners (use these, don't write new ones)
| System | Tuner | Output path |
|---|---|---|
| Turret | Turret Autotuner (kicks, CALIBRATE, breakaway, speed holds, step trials, match course) | SD -> build pull -> `TunedConstants.TURRET_*` |
| Flywheel | Flywheel Autotuner (identify, FF, steps, feed, target) / Manual | FLYWHEEL_AGENT.md, `tools/flywheel_fit.py` |
| Shooter as a whole | Shooter Hyper Tuner (live ABBA, probes, ledger) | SHT.md, `tools/tune_loop.py`, `tools/shot_video.py` |
| Drive | Drivetrain Autotuner | `TunedConstants.DRIVE_*` |
| Intake | Intake Tuner | INTAKE.md |
| Match load | Match Load Tuner | `tools/match_load.py apply` |

## Methods (when no tuner exists)
- **Step test**: command a step, log 2-3 s at the loop rate. Delay = first motion; tau = 63% time; K = final/step.
- **Relay (Astrom) test**: bang-bang +-d around the target; oscillation amplitude a, period Pu -> Ku = 4d/(pi a). Start kp ~ 0.3-0.45 Ku
  (no-overshoot side, since delay dominates here); ki = kp/(0.5..1 Pu).
- **Friction ramp**: slow volt ramp each way; breakaway = volts at first count; it drifts (1.16 -> 2.3 -> 1.18 V seen), so make the
  code learn or tolerate it rather than trusting one number.
- **Noise floor first**: measure still error std (`vibration-noise`) so you don't tune to noise.
