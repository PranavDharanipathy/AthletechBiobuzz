---
name: ftc-mechanical-design-review
description: Review FTC mechanical concepts, CAD, BOMs, load paths, serviceability, manufacturability, and robot-rule constraints.
when_to_use: CAD review, mechanism design choices, BOM, serviceability, rule-legal size
---

# FTC mechanical design review

**In this repo:** REALITY.md (as built vs CAD), AGENTS.md "Porting" procedure, `motor-actuator-models`.

## Inputs
Request CAD/screenshots, dimensions, materials, fasteners, mass estimates, motor/servo specifications, gear ratios, linkage geometry, BOM, wiring plan, and current manual rule references.

## Review areas
- Functional fit to the game task.
- Rule and inspection constraints.
- Strength, stiffness, deflection, and fatigue.
- Motor torque/speed and duty cycle.
- Center of gravity and stability.
- Collision envelope and field interaction.
- Cable routing and strain relief.
- Fastener access and serviceability.
- Manufacturability with available tools.
- Repeatability and adjustment features.
- Pinch, shear, and entanglement hazards.

## Engineering discipline
Show equations, units, assumptions, safety factors, and source data. Distinguish hand estimates from validated FEA or physical tests. Do not fabricate material properties or actuator ratings.

## Review output
Provide a prioritized issue list, evidence, proposed measurement/prototype, and acceptance criteria. Mechanical changes must be checked against software limits, sensor placement, and autonomous collision assumptions.
