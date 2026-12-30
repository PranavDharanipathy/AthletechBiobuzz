# CONTEXT.md

How an agent loads, keeps and writes project knowledge. **Knowledge lives in these md files, not in a chat's context.** If you
learned something a later session needs, it goes in a doc before the turn ends. Nobody should have to repeat it.

## Load only what the task needs

AGENTS.md is always loaded (CLAUDE.md imports it). Then read by task, smallest first:

| Task | Read |
|---|---|
| any code change | [ARCHITECTURE.md](./ARCHITECTURE.md), then the md in or above the folder you touch (`python -I tools/context_check.py route <file>`) |
| hardware, wiring, ports, hubs, servos, firmware | [FTC.md](./FTC.md), [REALITY.md](./REALITY.md) |
| what the robot really is (vs CAD), measured values, bring-up | [REALITY.md](./REALITY.md) |
| how a system really behaves, lessons, what worked/failed, before changing or tuning it | [EVOLUTION.md](./EVOLUTION.md) -> `evolution/<system>.md` |
| sims, tests, models, real-vs-sim | [SIMS.md](./SIMS.md), [Sim/README.md](./Sim/README.md), [TESTING.md](./TESTING.md) (forced) |
| build, deploy, run | [AGENTOPS.md](./AGENTOPS.md) |
| flywheel / shots | `Systems/Flywheel/FLYWHEEL.md`, `Tuners/FlywheelAgent/FLYWHEEL_AGENT.md` |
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
| logs + video tuning | [docs/TUNE_LOOP.md](./docs/TUNE_LOOP.md), [docs/VIDEO_SHOT_REVIEW.md](./docs/VIDEO_SHOT_REVIEW.md) |
| why something was decided | DEV_NOTES.md: **grep its `## ` headings, read only that entry** (2000+ lines; never read whole) |

Budgets: system md ≤ 60 lines, root guide ≤ 150 (AGENTS.md and DEV_NOTES.md are the legacy exceptions). Over budget: split by
folder, don't grow. `context_check.py` reports sizes.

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
7. **Logs**: robot on adb (or the user says it's plugged in) -> `python -I tools/logs.py move`, then tell the user its last line
   word for word; then learn the new runs (duty 5).
8. **Doc index**: a md/txt added, moved or deleted -> `python -I tools/context_check.py index`.
9. **Tests** ([TESTING.md](./TESTING.md), forced): any test you weaken, delete or rewrite gets a [TEST_LEDGER.md](./TEST_LEDGER.md)
   entry (`approved: pending`) and you tell the user; report exactly what ran and what failed (a "pre-existing" failure is run on
   HEAD first). Never approve your own entry.
10. **Mistakes** ([MISTAKES.md](./MISTAKES.md)): read it before robot-code or robot-data work. A claim about a robot log cites the
   run and rows and is confirmed by a second, independent signal. A mistake Pranav catches gets an entry and a blocking check, same
   turn.
11. **WIPTest is checked, not remembered:** after any mechanism change, update WIPTest or run
   `python -I tools/context_check.py wiptest-reviewed "<why it still matches>"`. A device WIPTest leaves out needs a `WIP_SKIP`
   with a check that expires.
12. Before ending: `python -I tools/context_check.py` (the Stop hook runs it too) and fix every ERROR; a warning you can't fix, tell
   Pranav.

## Coding goes to several agents at once (Pranav, 2026-12-29)

**Opus swarms command, Sonnet 5.6 swarms code**, so big changes finish faster. Small fixes (one file, a few lines) the lead does alone.
1. **Lead (Opus)** studies first (parallel Opus agents if there are several questions) and writes one contract file: units,
   interfaces, numbers, rules. Every agent reads it first.
2. **Squads**: one Opus commander each, with 2-4 Sonnet coders (`.claude/agents/robot-coder.md`) working at once. Split by files:
   every file has one owner.
3. The commander reads its coders' files line by line, fixes them and tests them hard. Only one agent runs gradle in this tree.
4. **Integrate**: one Opus agent makes everything build and pass. **Attack**: Opus agents that wrote nothing try to break it.
5. The lead runs the whole suite itself, reads the diff and answers for it. Docs, ledger and git stay with the lead.

Run it as one Workflow (squads in parallel). The `orchestrating-swarms` skill describes the same patterns for the older team tools.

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
