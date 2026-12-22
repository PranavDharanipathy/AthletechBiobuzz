---
name: ftc-season-context
description: Interpret BIOBUZZ 2026-2027 rules, scoring, field constraints, inspection requirements, and season updates before proposing robot designs or code.
when_to_use: BIOBUZZ rules, scoring, field, inspection questions
---

# FTC season context — BIOBUZZ 2026–2027

**In this repo:** STRATEGY.md (rules in numbers), docs/FIELD.md (field measurements).

## Purpose
Keep all robot engineering aligned with the current FIRST Tech Challenge season. This skill is the season-specific source-of-truth layer; it does not replace reading the official manual.

## Authoritative-source hierarchy
1. Latest official BIOBUZZ Competition Manual and its revision history.
2. Official Team Updates, Q&A rulings, official field drawings, and official technical bulletins.
3. Official FTC SDK documentation and release notes for software behavior.
4. Team measurements, inspection feedback, and controlled experiments.
5. Community examples and videos, used as non-authoritative implementation references.

Always verify the publication/revision date before relying on a rule. If sources conflict, identify the conflict and defer to the latest official FIRST source. Never silently resolve ambiguity in favor of a convenient design.

## Required workflow
- Before a game-specific design or strategy, inspect the latest manual and team updates.
- Extract relevant rules into a compact requirements table: rule ID, requirement, affected subsystem, verification method, source revision.
- Distinguish explicit rules from interpretations and engineering assumptions.
- For ambiguous rules, state the uncertainty and recommend asking the official Q&A or event staff. Do not present speculation as a ruling.
- Re-check rules after major design changes and before each event.

## BIOBUZZ context
BIOBUZZ is a two-alliance game involving collection and scoring of POLLEN and NECTAR, launching scoring elements into HIVE CELLS, and placing elements into FLOWERS. The autonomous period is the first 30 seconds of a match. These are orientation notes, not a substitute for the full current manual.

Do not infer dimensions, legal mechanisms, contact permissions, scoring values, penalties, timing details, or robot constraints from this summary. Retrieve them from the current manual and official updates.

## Output format
For game-specific recommendations, include:
- Source revision/date checked.
- Applicable rule IDs.
- Design/code implications.
- Open interpretations.
- A concrete inspection or test plan.

## Guardrails
Never optimize scoring by exploiting an unverified interpretation. Never advise a mechanism or action as legal without a cited current rule basis. Revalidate any strategy affected by manual revisions.
