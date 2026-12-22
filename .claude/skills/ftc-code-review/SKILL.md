---
name: ftc-code-review
description: Review FTC Java changes for correctness, safety, maintainability, season compliance, control-loop behavior, and test coverage.
when_to_use: reviewing a diff or PR of robot code, before deploying, 'check my code'
---

# FTC code review

**In this repo:** Also run `robustness-audit` for control code and `python -I tools/context_check.py`; rules in AGENTS.md, MISTAKES.md, TESTING.md.

## Review order
1. Does it compile against the checked-out SDK/dependencies?
2. Does it respect the current BIOBUZZ rules where game behavior is affected?
3. Are hardware names, directions, ports, units, and coordinate frames correct?
4. Are OpMode lifecycle and stop behavior correct?
5. Are loops bounded and responsive?
6. Can commands conflict over the same actuator?
7. Are sensor failures, timeouts, and cancellation handled?
8. Are constants calibrated/documented?
9. Are tests and telemetry sufficient?
10. Is the change understandable to the team?

## Findings format
For each finding: severity (blocker/high/medium/low), file/line, concrete failure scenario, evidence, suggested correction direction, and test needed.

Do not invent issues to fill a quota. Separate definite defects from questions and style suggestions. Do not silently rewrite broad architecture during a focused bug fix.

## Merge gate
Block merge for unsafe actuator behavior, unbounded autonomous motion, broken stop handling, unverified game-rule violations, or missing tests for critical control changes.
