# GATE.md: the Robot Gate

1 gate on every push, the same locally and on GitHub. It says what it flagged; it never claims the code is error-free.
| Run | Command |
|---|---|
| local, all steps | `python -I tools/robot_gate.py` (needs local.properties or ANDROID_HOME, like any build) |
| local, no Gradle | `python -I tools/robot_gate.py --no-build` (about 1 s) |
| every finding on the tree | `python -I tools/robot_gate.py checks --all` |
| keybind table | `python -I tools/robot_gate.py keys --write` -> `docs/KEYBINDS.md` |
| open branches vs main | `python -I tools/robot_gate.py drift-branches` (CI runs it every Monday) |
| replay past faults | `python -I tools/gate_replay.py` |
| pre-push hook | once per clone: `git config core.hooksPath tools/hooks` (also turns on test_guard's pre-commit hook) |
| CI | `.github/workflows/robot-gate.yml`: every push and pull request; report in the run's summary and the `robot-gate` artifact |

Time (2026-12-11, Pranav's PC, JDK 21): 22 s warm, 1 min 52 s on a first build, `--no-build` 7 s; GitHub 2 min 27 s a run.
Report: `build/robot-gate/report.md` and `result.json`; each Gradle step's log next to them.

## Steps

| Step | Fails when |
|---|---|
| compile | `:TeamCode:compileDebugSources`, `:Sim:compileTestJava` fail |
| sim tests | `:Sim:test` fails (164 tests on 2026-12-11) |
| teamcode tests | `:TeamCode:testDebugUnitTest` fails (TeamCode/src/test: TurretSafety, VoltageCompensator, ShotSolver) |
| safety_lint | the push adds a MISTAKES.md M1 or M10 finding |
| test_guard | a weakened test has no TEST_LEDGER.md entry (base = the push's base) |
| tools | a tools/ script does not parse, or a tools/*.java imports a TeamCode class that is gone |
| checks | the 5 checks below add a finding (flags: reported, never failing, until the blocking day) |

`:Sim:analyzeTuning` never runs in the gate (`-x`): it pulls over adb and rewrites TunedConstants.java.

## The 5 checks (tools/gate/*.py; each finding names its file and line)

- **names**: every hardware name in TeamCode is in `tools/gate/robot_config.json` (the single list of devices) with a type
  that fits; blank names, shared names the config does not explain, and config devices nothing uses are flagged; a name
  changed in code with no config change in the same push is flagged. Replace the config's "unknown" hubs and ports from the
  Control Hub's configuration XML.
- **signs**: a changed `*_DIRECTION`, `*_SIGN`, `*HOME*`, `...Direction.set(...)` or `setDirection(...)` needs a calibration
  line in a commit message or an added doc line: `calibration: <NAME> <old> -> <new>; depends: <what reads it>; evidence: <run>`.
  Drive directions set in more than 1 file are flagged; a copy that disagrees with Pedro's DrivetrainConstants too.
- **drift**: a hand-kept constant with the same name as a generated TunedConstants value must equal it; a TunedConstants
  value that changes with no new run id (SESSIONS, *_CALIBRATION, *_AUTOTUNE) is a hand edit; a *Constants.java tuned value
  that changes needs a run id (yyyymmdd-hhmmss) in the commit message or the changed lines.
- **tests**: the number of @Test methods may fall only when TEST_LEDGER.md names each file in the same push; TeamCode keeps
  unit tests.
- **keys**: `docs/KEYBINDS.md` is generated from the code (every gamepad read each match TeleOp reaches); a binding that moves
  without the table moving with it is flagged (a swap says swapped); 1 button read on 2 lines of 1 class, and a toggle with no
  telemetry, rumble or light, are flagged.

## Modes

Warn mode until `tools/gate/gate_config.json` `block_from` (yyyy-mm-dd, the owner's pick: O10). In warn mode the hook prints
the report and lets the push go; CI's run is red only when a build or test step fails (a run never blocks a push). From the
blocking day the hook stops a push that fails or adds a finding, and CI goes red on findings too.

## Replay (tools/gate_replay.py)

Runs the gate (no Gradle) in a temporary worktree at each of 10 past fault commits, against its parent, with today's gate
code, and says which check caught each. Results with the date: `tools/gate/replay.md`. Every finding on main, marked real
or false alarm by hand: `tools/gate/MAIN_FINDINGS.md`.
