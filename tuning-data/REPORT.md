# Tuning report

From TunerTeleOp sessions: 20280507-230429 (6640 rows)

Written into `TeamCode/.../Constants/TunedConstants.java`. The flywheel model, gains and shot table come from the two-motor flywheel tuners, the turret model from the Turret Autotuner.

- **Loop time** (logging reads removed): median 29.4 ms, p95 41.8 ms, p99 48.7 ms, worst 76.9 ms over 6639 loops.
- **Flywheel voltage filter:** period 0.020 s, tau 0.040 s. Tracking error 0.1488 V vs 0.1746 V with the old one. Sag seen 3.21 V.
- **Turret voltage filter:** period 0.020 s, tau 0.040 s.
- **flywheel velocity filter:** 0.25-13.6 Hz, memory 0.80, stale 0.112 s (hub updates every 0.045 s). Next-reading error 20.9 ticks/s (was 20.9).
- **turret velocity filter:** 0.50-32.0 Hz, memory 0.90, stale 0.085 s (hub updates every 0.034 s). Next-reading error 2031.3 ticks/s (was 2031.3).
- **Flywheel vibration** (shooter on, settled, not feeding): 13.2 ticks/s RMS, about 1.7 Hz. Shot gate bands 26 / 52, dwell 0.060 s.
- TURRET_VIBRATION_RMS kept: not enough turret holding time.
- Drivetrain model kept: no finished Drivetrain Autotuner run pulled yet.
- Turret ticks/deg kept at 44.8000: 20280612-044637 measured 44.878, within 2% (marks by eye).
- **Turret calibration** from Turret Autotuner 20280612-044637: 44.878 ticks/deg, aim direction -1, encoder sign +1.
- **Turret** from Turret Autotuner 20280612-044637: 151.1 deg/s per V, friction 0.94 / 0.94 V, score 7.193921366274834 -> 1.5297234327622966, match course 7.518965376401587 -> 6.568361240296658.
- Flywheel model and gains kept: 20280629-185133 is already in, nothing newer is usable.
