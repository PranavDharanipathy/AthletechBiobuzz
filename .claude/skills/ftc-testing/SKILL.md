---
name: ftc-testing
description: Create layered FTC software, simulation, bench, field, and regression tests with measurable acceptance criteria.
when_to_use: writing tests, sim tests, bench/field test plans, regressions
---

# FTC testing and verification

**In this repo:** TESTING.md (never weaken tests; TEST_LEDGER.md), the tests (`go/simtest`, `./bb test`) run TeamCode's own classes, translated from the Java each time.

## Testing layers
1. Compile/lint/static checks.
2. Pure Java unit tests for math, state machines, conversions, and decision logic.
3. Hardware-adapter tests using fakes/mocks where practical.
4. Simulation/trajectory visualization where supported.
5. Bench tests with robot safely supported.
6. Controlled field tests.
7. Match-like end-to-end tests.

Do not claim a simulation validates real motor physics, traction, wiring, battery sag, or mechanical reliability unless those are explicitly modeled and validated.

## Test design
Every test has a purpose, setup, procedure, expected result, measured result, pass/fail threshold, and evidence. Use fixed seeds for randomized tests where possible.

## Essential test cases
- OpMode init/start/stop.
- Missing or misnamed hardware.
- Motor direction and encoder sign.
- Sensor unplugged/stale/invalid.
- Mechanism timeout and jam.
- Autonomous cancellation and deadline.
- Low battery behavior.
- Driver input edge cases.
- Localization reset and drift.
- Vision unavailable or delayed.
- Emergency stop / stop request.

## Regression policy
Every fixed bug should gain a reproducible test or documented manual regression procedure. Run the relevant suite after changes and the full suite before event releases.

## Reporting
Never say "tested" without saying which test, on what hardware/software, and the result. Clearly label untested physical behavior.
