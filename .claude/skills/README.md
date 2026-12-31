# Skills: what loads when

32 skills. Claude sees only each skill's `description` + `when_to_use` (~2.1k tokens total, every turn). A skill's body loads
only when it is used, its `references/` and `scripts/` only when the body points there. `./bb skills` lists, lints,
tests and switches them.

## Load / unload
| Mechanism | What it does | Used by |
|---|---|---|
| description match | body loads only when the task matches | all |
| `paths:` globs | offered only when matching files are touched | limelight, pinpoint, pedro-pathing |
| `context: fork` | runs in a subagent; its whole context is thrown away, only the report comes back (true unload) | robustness-audit, log-power-analysis |
| references/ + scripts/ | read or run on demand; script source never enters context, only its output | power-budget, control-theory, vibration-noise |
| `bb skills off/on/focus` | moves skills to `.claude/skills-off/`: gone from the listing, can't load | any; `focus control` keeps core + control |

An invoked (non-fork) body stays for the rest of the session; keep bodies short (< 5k tokens, key rules first, checked by
`bb skills check`). Run `./bb skills all` before committing so nothing stays off.

## Groups
- **electrical**: power-budget, electrical-transients, motor-actuator-models, log-power-analysis
- **control**: control-theory, controller-tuning, prediction-estimation, loop-timing-dt, vibration-noise, robustness-audit
- **libs** (repo-adapted from ncssm-robotics/ftc-claude, MIT): pedro-pathing (Pedro 3), pinpoint, limelight, ftc-dashboard (slothboard)
- **ftc**: 17 `ftc-*` skills from ftc-claude-code-biobuzz, each with a "In this repo" line
- **swarm**: many agents on one job (`bb swarm`)
- **core** (never focused away): robustness-audit, log-power-analysis, ftc-code-review, ftc-diagnostics

## Scripts (stdlib only, `python -I`, tested by `bb skills test`)
- `power-budget/scripts/power_calc.py`: `sag` (bus volts under loads, brownout margin, duty that keeps a floor), `pushed`
  (current when shoved), `fit` (Voc + resistance from a log)
- `control-theory/scripts/loop_margin.py`: `margins`, `maxkp`, `step` (PID + dead time + jittered dt)
- `vibration-noise/scripts/signal_stats.py`: `dt` (loop stats), `noise` (std, spectrum, aliasing), `filter` (EMA alpha/lag)

`bb skills check` also blocks banned deps (NextFTC v1, Pedro 2 `com.pedropathing:ftc`, stock dashboard) unless the line warns
against them. Rejected from GitHub: ncssm nextftc (v1), generic control/motor skills assuming 1 kHz loops.
