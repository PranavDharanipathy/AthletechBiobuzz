# Shooter hypertuning findings: 20280515-002941

535 s played, 39 bursts scored.

## flywheel stability

Cost 9.077 -> 11.33 (-25% better), 52 trials, 6 kept.

| knob | now | bounds | kept | kept at a bound |
|---|---|---|---|---|
| kp_close | 0.077256 | 0.01440..0.2160 | 3 | 0 |
| kd | 0.00032600 | 0.000..0.002000 | 3 | 0 |

## flywheel shots

Cost 363.6 -> 363.6 (0% better), 7 trials, 0 kept.

| knob | now | bounds | kept | kept at a bound |
|---|---|---|---|---|
| feed_boost_volts | 0.0000 | 0.000..3.000 | 0 | 0 |
| shot_kick_volts | 0.0000 | 0.000..6.000 | 0 | 0 |
| shot_kick_time | 0.080000 | 0.02000..0.3000 | 0 | 0 |
| kp_far | 0.068600 | 0.02058..0.2058 | 0 | 0 |
| max_p | 7.0000 | 2.000..12.00 | 0 | 0 |
| pre_kick_volts | 0.0000 | 0.000..4.000 | 0 | 0 |
| pre_kick_lead | 0.040000 | 0.000..0.1500 | 0 | 0 |

## turret hold

Cost 10.01 -> 10.01 (0% better), 11 trials, 0 kept.

| knob | now | bounds | kept | kept at a bound |
|---|---|---|---|---|
| turret_kp_close | 9.6400 | 1.000..20.00 | 0 | 0 |
| turret_kd_close | 0.46500 | 0.000..1.500 | 0 | 0 |
| turret_friction_deadband_degrees | 0.96000 | 0.000..3.000 | 0 | 0 |
| turret_pulse_over_breakaway_volts | 0.12000 | 0.000..0.6000 | 0 | 0 |
| turret_pulse_wait_seconds | 0.15000 | 0.08000..0.4000 | 0 | 0 |
| turret_pulse_zone_degrees | 6.0000 | 0.000..15.00 | 0 | 0 |

## turret track

Cost 8.635 -> 7.257 (16% better), 31 trials, 0 kept.

| knob | now | bounds | kept | kept at a bound |
|---|---|---|---|---|
| turret_kp_far | 7.9200 | 0.5000..20.00 | 0 | 0 |
| turret_kd_far | 0.19000 | 0.000..1.500 | 0 | 0 |
| turret_friction_ramp_degrees_per_second | 60.000 | 0.000..200.0 | 0 | 0 |
| turret_rate_feedforward_scale | 0.97840 | 0.5000..1.300 | 0 | 0 |

## Principle candidates

- **turret track: no knob moved the cost** in 31 trials. Something these knobs can't reach sets it (noise, mechanics, timing): look at the worst windows in loop.csv and add a principle for that.
