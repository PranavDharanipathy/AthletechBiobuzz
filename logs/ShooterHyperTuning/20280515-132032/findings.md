# Shooter hypertuning findings: 20280515-132032

275 s played, 15 bursts scored.

## flywheel stability

Cost 14.28 -> 20.09 (-41% better), 14 trials, 2 kept.

| knob | now | bounds | kept | kept at a bound |
|---|---|---|---|---|
| kd | 0.00012168 | 0.000..0.002000 | 2 | 1 |
| observer_load_gain | 0.00050000 | 0.000..0.003000 | 0 | 0 |

## flywheel shots

Cost 133.6 -> 128.1 (4% better), 1 trials, 0 kept.

| knob | now | bounds | kept | kept at a bound |
|---|---|---|---|---|
| kp_close | 0.072000 | 0.01800..0.2700 | 0 | 0 |
| accel_per_volt | 165.00 | 100.0..260.0 | 0 | 0 |
| observer_lag | 0.032000 | 0.000..0.08000 | 0 | 0 |
| kp_far | 0.068600 | 0.02058..0.2058 | 0 | 0 |
| observer_gain | 0.44000 | 0.1000..0.8000 | 0 | 0 |
| max_p | 8.0000 | 2.000..12.00 | 0 | 0 |
| burst_lift | 0.0000 | 0.000..0.7000 | 0 | 0 |
| burst_feed | 0.0000 | 0.000..1.200 | 0 | 0 |

## turret hold

Cost 41.32 -> 4.830 (88% better), 3 trials, 1 kept.

| knob | now | bounds | kept | kept at a bound |
|---|---|---|---|---|
| turret_kp_close | 10.640 | 1.000..20.00 | 1 | 0 |
| turret_kd_close | 0.46500 | 0.000..1.500 | 0 | 0 |
| turret_friction_deadband_degrees | 1.2100 | 0.000..3.000 | 0 | 0 |
| turret_pulse_over_breakaway_volts | 0.12000 | 0.000..0.6000 | 0 | 0 |
| turret_pulse_wait_seconds | 0.15000 | 0.08000..0.4000 | 0 | 0 |
| turret_pulse_zone_degrees | 8.0000 | 0.000..15.00 | 0 | 0 |

## turret track

Cost 9.704 -> 9.523 (2% better), 6 trials, 3 kept.

| knob | now | bounds | kept | kept at a bound |
|---|---|---|---|---|
| turret_kp_far | 7.6200 | 0.5000..20.00 | 1 | 0 |
| turret_kd_far | 0.29000 | 0.000..1.500 | 1 | 0 |
| turret_friction_ramp_degrees_per_second | 80.000 | 0.000..200.0 | 1 | 0 |
| turret_rate_feedforward_scale | 1.0000 | 0.5000..1.300 | 0 | 0 |

## Principle candidates

None: every tuner moved its cost and nothing is pinned at a bound.
