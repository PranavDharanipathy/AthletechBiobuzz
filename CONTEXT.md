# CONTEXT.md

How an agent loads, keeps and writes project knowledge. **Knowledge lives in these md files, not in a chat's context.** If you
learned something a later session needs, it goes in a doc before the turn ends. Nobody should have to repeat it.

## Load only what the task needs

AGENTS.md is always loaded (CLAUDE.md imports it). Then read by task, smallest first:

| Task | Read |
|---|---|
| any code change | [ARCHITECTURE.md](./ARCHITECTURE.md), then the md in or above the folder you touch (`./bb check route <file>`) |
| hardware, wiring, ports, hubs, servos, firmware | [FTC.md](./FTC.md), [REALITY.md](./REALITY.md) |
| what the robot really is (vs CAD), measured values, bring-up | [REALITY.md](./REALITY.md) |
| how a system really behaves, lessons, what worked/failed, before changing or tuning it | [EVOLUTION.md](./EVOLUTION.md) -> `evolution/<system>.md` |
| `bb`, the Go side: adding a test, sim, tool or rule | [go/README.md](./go/README.md) |
| sims, tests, models, real-vs-sim | [SIMS.md](./SIMS.md), [Sim/README.md](./Sim/README.md), [TESTING.md](./TESTING.md) (forced) |
| build, deploy, run | [AGENTOPS.md](./AGENTOPS.md) |
| flywheel / shots | `Systems/Flywheel/FLYWHEEL.md`, `Tuners/FlywheelAgent/FLYWHEEL_AGENT.md` |
| Shot Cam: the robot's end, the lines to the laptop | `Utility/ShotLink/SHOTLINK.md` |
| intake, dropdown, FIArm | `Systems/Intake/INTAKE.md` |
| turret | `Systems/Turret/TURRET.md`, AGENTS.md "Turret control and tuning" |
| match load in tuners | `Tuners/Load/LOAD.md` |
| vision, Limelight | `Systems/Vision/README.md` |
| WIPTest, bring-up | AGENTS.md "WIPTest", [REALITY.md](./REALITY.md) |
| SHT, holistic tuning | `Tuners/ShooterHyperTuning/SHT.md`, `Tuners/ShooterHyperTuning/SYSTEM_EVOLUTION.md` |
| autos | [docs/AUTOS.md](./docs/AUTOS.md), `Autonomous/README.md` |
| field, CELL, goals | [docs/FIELD.md](./docs/FIELD.md) |
| game rules, points, AUTO/TELEOP plans, what's worth building, scouting | [STRATEGY.md](./STRATEGY.md) |
| reviewing played matches (livestream + logs + event data) | [MATCH_REVIEW.md](./MATCH_REVIEW.md) |
| logs: getting them off the robot, where they are, reading them, new log kinds | [LOGS.md](./LOGS.md) |
| any doc you can't find | AGENTS.md "Every doc in the repo" (all md/txt, generated) |
| tune the flywheel and the shots on the robot, step by step (for the driver) | [docs/TUNING_STEPS.md](./docs/TUNING_STEPS.md) |
| logs + video tuning | [docs/TUNE_LOOP.md](./docs/TUNE_LOOP.md), [docs/VIDEO_SHOT_REVIEW.md](./docs/VIDEO_SHOT_REVIEW.md) |
| why something was decided | DEV_NOTES.md: **grep its `## ` headings, read only that entry** (2000+ lines; never read whole) |

Budgets: system md ≤ 60 lines, root guide ≤ 150 (AGENTS.md and DEV_NOTES.md are the legacy exceptions). Over budget: split by
folder, don't grow. `bb check` reports sizes.

## Standing duties (no one asks; do them every time)

1. **WIPTest** (`Testing/WIPTest`) = the plain TeleOp of whatever the robot has right now. Any change to a mechanism (new
   device, new position or direction, new button, a mechanism working or removed) updates WIPTest in the same turn. Keep it
   plain: powers and constants, no PID it doesn't need, controls the same as the match TeleOp. Update its AGENTS.md section.
2. **REALITY.md**: a value the user measured or said about the real robot (direction, position, port, ratio, "it's built
   different") goes in its table with the date, in the same turn as the constant.
3. **The folder's md**: a change to how a system works updates that system's md (and nothing longer).
4. **DEV_NOTES.md**: a decision or a gotcha with its why, newest at top, terse.
5. **EVOLUTION** (`evolution/*.md`): any robot data, tuning result, sim-vs-robot gap, system version or user correction becomes
   a lesson (or raises/supersedes one), per [EVOLUTION.md](./EVOLUTION.md). The checker flags data pulled but not learned.
6. **STRATEGY**: a rule change (Team Update), a match result, or a measured cycle/TIP number updates STRATEGY.md; a new
   feature is ranked by its points (STRATEGY.md "How we spend our time").
7. **Logs**: robot on adb (or the user says it's plugged in) -> `./bb logs move`, then tell the user its last line
   word for word; then learn the new runs (duty 5).
8. **Doc index**: a md/txt added, moved or deleted -> `./bb check index`.
9. **Tests** ([TESTING.md](./TESTING.md), forced): any test you weaken, delete or rewrite gets a [TEST_LEDGER.md](./TEST_LEDGER.md)
   entry (`approved: pending`) and you tell the user; report exactly what ran and what failed (a "pre-existing" failure is run on
   HEAD first). Never approve your own entry.
10. **Mistakes** ([MISTAKES.md](./MISTAKES.md)): read it before robot-code or robot-data work. A claim about a robot log cites the
   run and rows and is confirmed by a second, independent signal. A mistake Pranav catches gets an entry and a blocking check, same
   turn.
11. **WIPTest is checked, not remembered:** after any mechanism change, update WIPTest or run
   `./bb check wiptest-reviewed "<why it still matches>"`. A device WIPTest leaves out needs a `WIP_SKIP`
   with a check that expires.
12. Before ending: `./bb check` (the Stop hook runs it too) and fix every ERROR; a warning you can't fix, tell
   Pranav.

## The cycle: every code change, any agent (Pranav, 2026-12-29)

Speed over token cost. Tests are never weakened for it, nobody waits for memory (smaller batches, `-n 2`, keep going), no terminal windows.
1. **Slices**: 3+ parts that don't need each other -> one agent each, even in one file (`swarm` skill). Otherwise alone.
2. **Edit** with `./bb watch` running, or `./bb cycle` after each edit: compiles, tests, checks, one verdict. Red = fix it before the next
   edit. The last line is the verdict: `RED, only the known failure` (exit 3) is as good as it gets while SIMS.md names one; plain `RED` (exit 1) is something new, yours until
   shown otherwise. Changes in `go/` run bb's own tests too. `./bb test <regex>` for just the tests you're at.
3. **Review** at once: `./bb review`. Over ~150 changed lines: `./bb review --pack <dir>`, then the `fast-review` workflow with its `index.json`.
4. **Evolve**: a constant or control change is compared with the code as it is: `./bb evolve`. Only BETTER (held-out seeds, every world)
   counts; it's still a sim, so say so, and ask before it goes on the robot.
5. **Attack**: an agent that wrote none of it tries to break it, each bug with a repro.
6. **Docs, ledger**: the duties above, then `./bb check` clean. `./bb apk` when the app has to build; only that proves it.

Details: [CYCLE.md](./go/internal/cycle/CYCLE.md), [EVOLVE.md](./go/internal/evolve/EVOLVE.md).

## Coding goes to several agents at once (Pranav, 2026-12-29)

**Opus swarms command, Sonnet 5.6 swarms code**, so big changes finish faster. Small fixes (one file, a few lines) the lead does alone.
1. **Lead (Opus)** studies first (parallel Opus agents if there are several questions) and writes one contract file: units,
   interfaces, numbers, rules. Every agent reads it first.
2. **Squads**: one Opus commander each, with 2-4 Sonnet coders (`.claude/agents/robot-coder.md`) working at once. Split by files:
   every file has one owner, or slices of it do (`bb swarm`: claims, edits under a lock, races).
3. The commander reads its coders' files line by line, fixes them and tests them hard. Only one agent runs gradle in this tree.
4. **Integrate**: one Opus agent makes everything build and pass. **Attack**: Opus agents that wrote nothing try to break it.
5. The lead runs the whole suite itself, reads the diff and answers for it. Docs, ledger and git stay with the lead.

Run it as one Workflow: `swarm-build` (coders, reviewers as slices finish, integrator, attackers), steps in the `swarm` skill.

## Where a doc goes

- **Root** (`*.md`): cross-cutting guides only (this file, ARCHITECTURE, FTC, SIMS, REALITY, EVOLUTION, STRATEGY,
  MATCH_REVIEW, LOGS, AGENTS, AGENTOPS, DEV_NOTES).
- **`logs/`**: robot logs only (LOGS.md), never docs.
- **`evolution/<system>.md`**: the knowledge base (lessons with confidence, versions, cost-benefit), EVOLUTION.md's format.
- **`docs/`**: procedures and references that span systems (field, autos, video review, tune loop).
- **Directory-local `NAME.md`** (upper-case system name, e.g. `INTAKE.md`) next to the code, when a folder has a system with
  behavior that isn't obvious from its code: what each class does, the rules, the numbers' meaning. Make one when a folder gets
  its 2nd class or its first non-obvious rule. Route to it from this table, AGENTS.md and DEV_NOTES.md.
- **`.txt`**: only for data a tool reads or writes (formats, raw measurements), never prose.
- **`tuning-data/<thing>/REPORT.md`**: results of one data set (generated or written by the tool that read it).
- Never: paragraph comments, Javadoc or KDoc in code (they go in the folder md).

## Writing style

Facts, numbers, sources and dates; one idea per bullet; no history in system mds (history is DEV_NOTES). Say "unknown" instead
of guessing. Point to a doc rather than copy it: one fact lives in one place.
