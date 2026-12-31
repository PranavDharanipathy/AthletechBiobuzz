# Tuning report

From TunerTeleOp sessions: 20280601-100000 (2289 rows) 20280602-100000 (2687 rows) 20280603-100000 (3085 rows)

Written into `TeamCode/.../Constants/TunedConstants.java`. The flywheel model, gains and shot table come from the two-motor flywheel tuners, the turret model from the Turret Autotuner.

- **Loop time** (logging reads removed): median 27.1 ms, p95 31.1 ms, p99 31.4 ms, worst 31.4 ms over 8061 loops.
- **Flywheel voltage filter:** period 0.011 s, tau 0.040 s. Tracking error 0.0105 V vs 0.0146 V with the old one. Sag seen 1.42 V.
- **Turret voltage filter:** period 0.021 s, tau 0.020 s.
- **flywheel velocity filter:** 0.50-14.8 Hz, memory 0.98, stale 0.072 s (hub updates every 0.029 s). Next-reading error 14.4 ticks/s (was 14.8).
- **turret velocity filter:** 0.50-14.8 Hz, memory 0.80, stale 0.068 s (hub updates every 0.027 s). Next-reading error 35.2 ticks/s (was 37.4).
- **Flywheel vibration** (shooter on, settled, not feeding): 8.8 ticks/s RMS, about 6.7 Hz. Shot gate bands 18 / 36, dwell 0.055 s.
- **Turret vibration** (holding a still target): 1.56 deg/s RMS.
- DRIVE_FORWARD_MAX_DECEL kept: the autotuner didn't measure it.
- DRIVE_STRAFE_KV kept: the autotuner didn't measure it.
- DRIVE_STRAFE_KA kept: the autotuner didn't measure it.
- DRIVE_STRAFE_MAX_ACCEL kept: the autotuner didn't measure it.
- DRIVE_STRAFE_MAX_DECEL kept: the autotuner didn't measure it.
- DRIVE_STRAFE_BANDWIDTH kept: the autotuner didn't measure it.
- DRIVE_TURN_KA kept: the autotuner didn't measure it.
- DRIVE_TURN_MAX_ACCEL kept: the autotuner didn't measure it.
- DRIVE_TURN_MAX_DECEL kept: the autotuner didn't measure it.
- DRIVE_TURN_BANDWIDTH kept: the autotuner didn't measure it.
- **Drivetrain model** from Drivetrain Autotuner 20280602-110000: top speed 70 / null in/s, null rad/s; hold bandwidth 6.5 / null / null rad/s.
- **Turret calibration** from Turret Autotuner 20280602-100000: 52.001 ticks/deg, aim direction -1, encoder sign +1.
- **Turret absolute home** from 20280602-100000: forward at 1.235 V, direction -1 (-0.0905 shaft deg/tick).
- **Turret** from Turret Autotuner 20280602-100000: 153.8 deg/s per V, friction 2.10 / 2.40 V, score 1.1 -> 0.8, match course 7 -> 6.5.
- **Tune loop** first (SHT 20280603-090000, video-reviewed): 2 turret gains.
- Flywheel run 99990101-110000 skipped: accel_per_volt = '900' is missing or out of range.
- **Flywheel model and gains** from 99990101-100000: 112.5 ticks/s2 per V, kv 0.0021, ks 0.55.
- **Shot table** from 99990101-120000: 3 distances written into ShooterConstants.
