# EVOLUTION.md

The agent's own growing knowledge of how this robot's systems really behave, built from **everything**: robot logs, tuner runs,
videos, sims, CAD, versions of a system, failed ideas, the user's corrections. The agent keeps it **without being asked**
(CONTEXT.md duty 6). System mds say how the code works now; DEV_NOTES says what happened when; this says **what is true and how
sure we are**, so each new version starts from the last one's lessons.

## Knowledge files (`evolution/`)

| File | System |
|---|---|
| [evolution/flywheel.md](./evolution/flywheel.md) | flywheel, feed, shot speed, SHT flywheel side, every shooter version |
| [evolution/turret.md](./evolution/turret.md) | turret control, autotuning, routing, encoder |
| [evolution/robot.md](./evolution/robot.md) | drive, localization, autos, intake mechanisms, loop/threads, build, sims, process |

New system with its own evidence (e.g. vision, a new mechanism) -> new file here + a row above.

Each file: `learned-through: YYYY-MM-DD` and `sources: <tuning-data dirs>` at the top (the checker flags data pulled after that
date), then the sections **Versions, Lessons, Worked / failed, Cost-benefit, Accuracy & precision, Superseded, Open questions &
next experiments**. Budget 120 lines: merge and supersede instead of growing.

## A lesson

`- **F7** [measured|sim|assumed] <the truth, with numbers>. Evidence: <source, date>. Held on: <versions>.`

- `measured` = robot data; `sim` = only a sim says it; `assumed` = reasoning or a datasheet. Raise it when evidence arrives;
  never quote a `sim` lesson as fact.
- Wrong lesson: move it to **Superseded** with what disproved it. Don't delete: the mistake is knowledge too.
- Ids never get reused, so DEV_NOTES, code reviews and the user can cite them ("F7 says ...").

## When (no one asks)

- `context_check.py` says a knowledge file has unlearned data (new logs, tuner runs, video reviews pulled by the build).
- After any robot result the user reports, a tuner/SHT session, a video review, a sim that disagrees with the robot.
- When a system gets a new version (new hardware, a branch, a restore) or an idea is tried and kept or dropped.
- When the user corrects the agent: that's a lesson about the robot or about how to work (`evolution/robot.md` Process).

## How

1. **Ingest** with the tools (`flywheel_fit.py fit/compare`, `turret_fit.py`, `robot_log.py summary`, `shot_video.py`,
   tuner `REPORT.md` / `findings.md`).
2. **Compare** with what the knowledge predicted. Agreement raises confidence; disagreement is the valuable part: find why,
   and fix the sim model (SIMS.md) or the lesson.
3. **Write** lessons, superseded ones, accuracy numbers, cost-benefit; bump `learned-through`.
4. **Evolve the system** when a lesson calls for it, by the protocol in
   `Tuners/ShooterHyperTuning/SYSTEM_EVOLUTION.md`: evidence first, switchable, sim-tested, the robot decides. Record the cost
   (loop ms, complexity, tuning time, risk) against the benefit (misses, error, time) before and after.
5. **Carry across versions**: when hardware changes, sort lessons into *physics that transfers* (friction that grows with speed, read lag,
   servo dead time) and *numbers that don't* (gains, tables, ratios). The new version's file starts from the first kind.

## Cross-system lessons

See the "Cross-system" section of [evolution/robot.md](./evolution/robot.md).
