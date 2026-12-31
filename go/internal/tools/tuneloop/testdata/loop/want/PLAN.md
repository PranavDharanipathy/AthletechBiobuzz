# Tune loop L

SHT session `20280601-100005`, robot-log run `20280601-100003-ShooterHyperTuner`, reviews `rev`. Analyzed NOW.

## Balls

24 balls logged, 22 marked: left 7, none 1, one 2, one odd 2, right 2, score 5, short 3.

## Flywheel table

`bb shot-video fit` over every review, this loop's and older ones (`table-fit.txt`): **will move** proposed FLYWHEEL_VELOCITIES: 1440, 1475

## SHT keeps

SHT time -> log time: +1.240 s (flywheel speed cross-correlation 1.00). 11 bursts.

| t | tuner | knob | from -> to | balls in the trial | spoiled | verdict |
|---|---|---|---|---|---|---|
| 8 | flywheel shots | kp_close | 0.08 -> 0.09 | 5 | 0 | ok |
| 14 | flywheel stability | kd | 0.0003 -> 0.0005 | 4 | 2 | VETOED |
| 15 | turret hold | turret_kp_close | 6.6 -> 7.6 | 12 | 2 | ok |
| 20 | flywheel shots | accel_per_volt | 110 -> 123.457 | 11 | 2 | ok |
| 22 | 7 | 40 | 1 -> 2 | 18 | 3 | ok |

## Gains

| knob | code | SHT start | SHT end | proposed | why |
|---|---|---|---|---|---|
| kp_far | 0.12 | 0.12 | 0.12 | 0.12 | same |
| kp_close | 0.08 | 0.08 | 0.09 | **0.09** | SHT kept it |
| kd | 0.0003 | 0.0003 | 0.0005 | 0.0003 | vetoed: kept at 14 s on 4 balls, 2 spoiled in the video (B09, B11) |
| max_p | 8.5 | 8.5 | 8.5 | 8.5 | same |
| accel_per_volt | 110 | 110 | 123.457 | **123.457** | SHT kept it |
| observer_lag | 0.035 | 0.035 | 0.035 | 0.035 | same |
| turret_kp_close | 6.6 | 6.6 | 7.6 | **7.6** | SHT kept it |
| turret_kd_close | 0.46 | 0.46 | 0.46 | 0.46 | same |
| turret_kp_far | 5.252 | 5.252 | 5.252 | 5.252 | same |

The SHT session started from the code. After `apply` the next SHT starts from the code (`TunedConstants.TUNE_LOOP_SHT`).

## Turret aim

7 left, 2 right misses. |turret error| at contact: misses 0.7 deg, scores 0.7 deg.
Aim misses with the turret on target, mostly left: the aim point is off (heading, pods, goal position), not the turret gains. Check the pods below and the pose checkpoints.

## Flywheel model

`bb flywheel-fit fit 20280601-100003-ShooterHyperTuner --no-save` -> `flywheel-fit.txt`. The wheel model comes from the Flywheel Autotuner (`bb flywheel-agent apply`): `bb flywheel-fit compare` shows where it is wrong; never edit it by hand.

## Pinpoint pods

522 samples in 4 turns in place, 3430 deg turned. While turning, the logged center slides 0.61 +- 0.00 in forward and -0.45 +- 0.00 in left per radian (residual 0.1 in/s).

| | code | fit | change |
|---|---|---|---|
| xPodOffset (forward pod, left +) | -3.5 | -4.11 | yes |
| yPodOffset (strafe pod, forward +) | 1.25 | 0.80 | yes |

A robot that really turns about another point looks the same in the log. The video decides: in a turn in place it must stay put on its tiles. Pods are written only with `apply --pods`, after asking.

## Pose checks (video vs log)

| video s | video x, y | log x, y | off (in) | heading off | note |
|---|---|---|---|---|---|
| 14.5 | 64, 36 | 63.5, 37.5 | 1.1 | +115 | on tile 2 |
| 21.0 | 70, 30 | 66.7, 35.2 | 6.3 |  |  |

## Apply

Ready: table FLYWHEEL_VELOCITIES, flywheel kp_close, flywheel accel_per_volt, turret turret_kp_close, pods xPodOffset,yPodOffset.

`bb tune-loop apply L` (`--pods` for the pod offsets, after asking).
