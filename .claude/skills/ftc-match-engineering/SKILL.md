---
name: ftc-match-engineering
description: Analyze BIOBUZZ match strategy, scoring cycle reliability, alliance coordination, and engineering tradeoffs using verified rules and measured robot performance.
when_to_use: strategy, what to score, cycle times, alliance plans, match review
---

# FTC match engineering

**In this repo:** STRATEGY.md, MATCH_REVIEW.md (`tools/match_review.py`).

## Rule-grounded strategy
Start from the latest official BIOBUZZ manual and team updates. Build a scoring/action matrix with rule citations. Do not assume scoring values, timings, or interaction permissions from unofficial summaries.

## Robot performance model
Use measured values for cycle time, success rate, travel time, mechanism reliability, autonomous completion, endgame actions, and recovery time. Keep estimates clearly labeled.

## Compare strategies
Evaluate expected score contribution, probability of completion, time, failure modes, traffic/interference, mechanism wear, and alliance compatibility. Show assumptions and uncertainty; do not overfit to one perfect run.

## Alliance planning
Define roles, shared-space risks, communication signals, and fallback plans with the partner team. Avoid strategies that depend on an opponent or partner behaving exactly as expected.

## Iteration
After each match, record observed events, actual cycle counts, failures, and rule/field interactions. Convert recurring failures into engineering tasks and regression tests.
