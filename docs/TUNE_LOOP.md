# The tune loop: SHT logs + a video -> tuning

You play one **Shooter Hyper Tuner** (SHT) session like a match, driving and shooting, and film it. The agent puts the
logs and the video together and changes the code. One round should be enough; repeat it whenever you want. Tool:
`bb tune-loop`. It runs `bb shot-video`, `bb flywheel-fit` and `bb robotlog` for you
([VIDEO_SHOT_REVIEW.md](./VIDEO_SHOT_REVIEW.md) explains those).

## What you do

1. Run **Shooter Hyper Tuner** for 5+ minutes:
   - shoot a lot, in bursts, from different spots (8+ bursts, or the SHT's gains aren't used);
   - drive like a match;
   - **turn in place** a few full turns each way, sticks only turning, at least twice (this measures the Pinpoint pods);
   - stop the OpMode properly, so `findings.md` gets written.
2. Film it with a phone with sound on. Keep the robot in view, and the goal if you can. A second phone from another spot
   helps (POVs).
3. Plug the robot in (adb), and give the agent the video file(s). Put them in `tuning-data/videos/` or give the path.

## What the agent does

```
./bb tune-loop start L1 tuning-data/videos/l1.mp4 [second.mp4]
```
- Pulls robot logs, temporal logs and SHT sessions.
- Pairs the newest SHT session with its robot-log run (same start, ±20 s) and temporal log.
- Makes one review per video (`L1`, or `L1-a`, `L1-b`), syncs it on sound, links the temporal log, lists the balls and
  draws an overview sheet.
- Use `--sht`, `--run` or `--temporal` to choose other sessions, and `--no-pull` without a robot.

Then, by eye, as in VIDEO_SHOT_REVIEW.md:
- **Check the sync:** the `shot` strip of a few balls must show the ball leaving 0..+100 ms after its time.
- **Mark every ball** (`bb shot-video shot` / `mark`). A burst the video shows was spoiled gets `jam`, `hit`, `rattled`,
  `double` or `stuck` in its note (or `blocked` / `none` as the outcome). That's how the video vetoes a gain the SHT kept
  because of it.
- **Pose checks** (a few): where the video shows the robot, counted in tiles:
  `bb tune-loop checkpoint L1 VIDEO_S X Y [--heading DEG] --note "..."`.
- **Turns in place:** look at one in the video. The robot must stay on its tiles. That decides whether the pod fit (below)
  is the pods or the robot really turning about another point.

```
./bb tune-loop analyze L1     # tuning-data/tune-loop/L1/PLAN.md + plan.json
./bb tune-loop apply L1       # table, flywheel, turret; --pods also writes the pods (ask first)
```

## What `analyze` judges

| Link | Evidence | Changes |
|---|---|---|
| Flywheel table | marked balls since the Shot Tuner run that made the table (`bb shot-video fit`) | `ShooterConstants.FLYWHEEL_DISTANCES` / `VELOCITIES`, max 25, only near the balls, not if they went in |
| Flywheel gains | the SHT's kept values (last `gains.csv` row) | `FlywheelConstants` (`kp_far`, `kp_close`, `kd`, `max_p` in the coefficients, observer and burst fields) |
| Turret gains | same | `TunedConstants.TURRET_*` + `tuning-data/tune-loop/accepted.csv` |
| Video veto | every SHT keep, with the balls marked during its trial | a vetoed knob stays at the code's value |
| Turret aim | `left` / `right` marks against turret error at contact | none: on-target misses point at heading, pods or the goal position |
| Flywheel model | `bb flywheel-fit fit RUN --no-save` | by hand, when it says 5%+ better |
| Pinpoint pods | logged velocity while turning in place, against heading | `DrivetrainConstants` pod offsets, only with `--pods` |
| Pose | checkpoints against the logged pose | none: a report |

- **Lining up SHT time with the log:** cross-correlation of the flywheel speed, which both logged every loop. It has to
  reach 0.5 (it gives 0.98-0.99), or no gain is ready.
- **Video veto:** a kept trial is vetoed when at least 25% of its marked balls were spoiled.
- **SHT gains are only ready when:** 8+ bursts, every ball marked, and the times lined up.
- **Never over a newer tuner:** gains stay out when the code has another Flywheel or Turret Autotuner run than the SHT was played on (`from.txt`), when a newer one waits for the next build, or (flywheel) when the SHT is from before format 5.
  If the code changes between `analyze` and `apply`, `apply` stops: analyze again.
- **Pods:**
  - Model: wrong offsets make the logged center slide while the robot turns in place: v = R(heading) · e · omega.
  - e (in, robot frame) is the offset error: new `xPodOffset` = old − e_forward, new `yPodOffset` = old + e_left
    (goBILDA signs, which Pedro passes straight to the Pinpoint).
  - Synthetic check: offsets wrong by 0.7 in came back within 0.01 in.
  - Ready only with 720+ degrees turned in 3+ separate turns, a change of 0.3+ in and 3 standard errors.
  - Over 2 in means something else is wrong (pod directions, CAD offsets): it won't propose that.
  - These are offsets measured on the robot, so they replace the CAD ones. Ask the user before `--pods`.

## How the rounds connect

- `apply` sets `TunedConstants.TUNE_LOOP_SHT` to the reviewed session. The SHT doesn't resume from that session (or older
  ones) any more. It starts from the code, which now holds what the video backed.
- The build regenerates `TunedConstants` every time (`bb tuning`). It re-applies `accepted.csv`, unless a Turret
  Autotuner run is newer than the reviewed session; then the autotune wins.
- Every apply is a line in `tuning-data/tune-loop/CHANGES.md`. `loop.json`, `PLAN.md`, `plan.json`, the fit outputs and
  `accepted.csv` are tracked.
- Next round: new SHT session, new video, `start L2 ...`. Earlier reviews still count in the table fit, back to the last Shot Tuner run. Start over only if
  the shooter hardware changed (VIDEO_SHOT_REVIEW.md).

## Not yet covered

- **Drive gains:** the pose hold is off, and its model comes from the Drivetrain Autotuner. The loop only checks pose and
  pods.
- **Auto paths:** the loop uses TeleOp play only.
