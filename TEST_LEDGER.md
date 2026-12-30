# TEST_LEDGER.md — every weakened, removed or rewritten test (TESTING.md)

Keys are what `python -I tools/test_guard.py` prints. Agents write `approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelDiagnosisTest.java
- date: 2026-12-10
- change: file deleted (every symptom -> cause test, and `realSudoxEBurstIsOutOfPowerNotOnSpeed`, a real burst 35 replay).
- why: `FlywheelDiagnosis`/`BurstEvidence` were removed: the per-burst diagnosis was shown wrong on the 2028-06-10 run
  (DEV_NOTES 12-10 "grounded").
- evidence: self-review agreed with Pranav 11/45; same wheel trace got opposite verdicts (bursts 34-38).
- lost: the real burst 35 replay (the out-of-power finding now drives the FEED stage; no test replays that burst's data).
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelAgentTest.java::reviewsAreDiagnosedAndFixedUntilFourGood
- date: 2026-12-10
- change: @Test removed.
- why: tested the removed diagnosis loop and the "4 GOOD in a row" stop.
- evidence: DEV_NOTES 12-10 "grounded"; 4 GOOD in a row is likely by luck at ~46% GOOD.
- lost: weak gains are no longer fixed from burst reviews; only step tuning fixes gains (`plainTuningFixesBadGains`).
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelAgentTest.java::autotunerTunesOnBurstsThenReviewsItselfAndFinishes
- date: 2026-12-10
- change: @Test removed.
- why: burst tuning and auto review were removed.
- evidence: burst knobs never changed the dip (F11, F15, F21).
- replaced by: `june10RunIsFixed` (whole run finishes: feed, level, verify).
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelAgentTest.java::everyBurstWaitsForTheReview
- date: 2026-12-10
- change: @Test removed.
- why: burst tuning removed. FEED bursts now deliberately don't wait (judged on the wheel).
- evidence: FLYWHEEL_AGENT.md stages.
- replaced by: `countsWaitAsLongAsItTakes` (LEVEL/VERIFY bursts wait for counts).
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelAgentTest.java::reviewBurstWaitsAsLongAsItTakes
- date: 2026-12-10
- change: @Test removed (renamed).
- why: reviews became counts.
- evidence: same assertions (still waiting after 2 min, exactly 1 burst) in `countsWaitAsLongAsItTakes`.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelAgentTest.java::reviewsBringTheBurstsIn
- date: 2026-12-10
- change: @Test removed.
- why: replaced by `levelFindsTheTargetFromCounts`.
- evidence: the new one checks more: offset within ±25 of +40 (same) and VERIFY >= 75% in, and the run finishes.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelAgentTest.java::plainTuningFixesBadGains
- date: 2026-12-10
- change: baseline in the assert is now `engine.baselineCost`; Sim time 200 -> 250 s.
- why: TUNE now discards the from-rest trial and runs the baseline twice (3 extra 5.5 s trials).
- evidence: stricter, not looser: the old baseline was the from-rest trial (3.754 in the Sim), the new is the mean of two
  real trials (1.528, 1.440), so "< 0.8 x baseline" is ~2.5x harder; it still passes (1.132). Extra time = the extra trials.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelAgentTest.java::stepTuningCoversEveryTableSpeed
- date: 2026-12-10
- change: same as plainTuningFixesBadGains; Sim time 400 -> 500 s.
- why: 3 extra trials at each of 2 speeds.
- evidence: same as above (baseline without the from-rest trial is lower: harder to beat by 20%).
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelAgentTest.java::twoMotorWheelGetsReidentifiedAndRetuned
- date: 2026-12-10
- change: baseline -> `engine.baselineCost`; Sim time 240 -> 300 s.
- why: same as above.
- evidence: same as above.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelAgentTest.java::helper:human
- date: 2026-12-10
- change: the simulated person's 7-class burst review replaced by per-ball counts (`count`: IN/SHORT/LONG/WIDE), with
  optional miscounts and wide balls.
- why: the tuner now takes counts; a person can count where balls land but can't see ball order in a 0.2 s bunch.
- evidence: DEV_NOTES 12-10 "grounded"; the new person model is harder (miscount, wide) and both are tested.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelAgentTest.java::helper:run#2
- date: 2026-12-10
- change: Sim loop: reviews -> counts; blocker-open edge detection rewritten (`wasOpen`); balls spaced by feed speed when
  `feedFull` > 0.
- why: new stages. The feed model (interval ∝ 1/feed) is an assumption, not robot data.
- evidence: none from the robot yet for the feed model (evolution/flywheel.md open question).
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelAgentTest.java::helper:baselineCost
- date: 2026-12-10
- change: removed (parsed the baseline from the history text); the engine exposes `baselineCost`.
- why: the baseline line's format changed.
- evidence: the field is the value the engine compares against.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelAgentTest.java::helper:field:baseline
- date: 2026-12-10
- change: `Run.baseline` removed.
- why: replaced by `engine.baselineCost`.
- evidence: see helper:baselineCost.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelAgentTest.java::helper:field:firstGoodOffset
- date: 2026-12-10
- change: removed.
- why: there is no GOOD review any more; tests read `engine.targetOffset` after LEVEL.
- evidence: see reviewsBringTheBurstsIn.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelAgentTest.java::helper:field:lastReview
- date: 2026-12-10
- change: removed.
- why: unused after the counts change.
- evidence: no reader.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelAgentTest.java::helper:field:firstHot
- date: 2026-12-10
- change: removed: the "first ball flies hot at the same wheel speed" scenario is no longer simulated.
- why: its only test (a hot first ball is called out, not chased) belonged to the removed diagnosis.
- evidence: none.
- lost: nothing now checks how LEVEL behaves if the first ball systematically flies differently. Candidate new test.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:field:contactSeconds
- date: 2026-12-10
- change: literal 0.04 -> `FlywheelConstants.FLYWHEEL_CONTACT_SECONDS` (also 0.04).
- why: ported from `v2shooter` with the contact-acceleration observer.
- evidence: same value today; but now the Sim's truth follows the code's constant, so changing the constant moves both.
  Ground truth would be a measured contact time (video), not the constant.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBurstTest.java::cellGeometryMatchesTheTool
- date: 2026-12-10
- change: expected windows 0.054/0.039, 0.049/0.036, 0.060/0.031 (±0.002) -> 0.0576/0.0425, 0.0534/0.0399, 0.0700/0.0370
  (±0.001), plus `aimSpeed` 216.90.
- why: `CellGeometry` now flies the ball with drag and backspin (`BallFlight`, `SHOT_PHYSICS`).
- evidence: independent: `tools/field_geometry.py` `window()` gives 0.0577/0.0424, 0.0534/0.0398, 0.0701/0.0369, v0 216.93
  (run 2026-12-10). Tolerance tightened.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/ShotSolverTest.java::movingShotsLandOnTheGoal
- date: 2026-12-10
- change: @Test removed; ported `v2shooter`'s `movingShotsComeDownOnTheGoal` instead.
- why: the solver now flies `BallFlight` (drag, lift) and solves speed + heading.
- evidence: same 0.05 in landing tolerance, plus >= 150 solved cases. Weaker: it skips cases with no solution, and its range
  is 36-70 in (the table's) instead of 56-96 in.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/ShotSolverTest.java::missMatchesWhereTheBallReallyLands
- date: 2026-12-10
- change: @Test removed; ported `missMatchesWhereTheBallReallyComesDown` and re-strengthened it.
- why: physics solver.
- evidence: along-line miss vs an independent `BallFlight` to 1e-6 (was 0.05 against a drag-free fly). The v2 port had
  dropped the sideways check and loosened the at-speed miss to 0.1; restored here from measurements: sideways 0 at the right
  speed and <= 21% of the miss off-speed (asserted <= 25% + 0.05; a moving robot shifts it, so "0 everywhere" is false
  under physics), at-speed miss 0.00015 (asserted < 0.01, old 0.05).
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/ShotSolverTest.java::flywheelSpeedFollowsTheMotion
- date: 2026-12-10
- change: distance 75 -> 55 in; added a heading assert.
- why: the table (D/V) the test uses changed to the v2 one; 55 in is inside the solvable range.
- evidence: margins kept at the old 20/20/5 in (the v2 port had 10/10/2); measured 22.7 / 46.1 / 11.1 in at 55 in.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/ShotSolverTest.java::stillShotIsThePlainFit
- date: 2026-12-10
- change: 80 -> 50 in; miss tolerance 1e-6 -> 1e-4.
- why: physics: the solver integrates the flight (RK4) instead of a closed form, so a still shot's miss isn't exactly 0.
- evidence: measured 6.2e-5 in at 50 in (the v2 port had 0.01; tightened back to 1e-4).
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/ShotSolverTest.java::helper:field:D
- date: 2026-12-10
- change: test table distances replaced by `v2shooter`'s.
- why: ported with the physics solver tests.
- evidence: the table is test input, not an expected value; every test using it was re-checked (entries above).
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/ShotSolverTest.java::helper:field:V
- date: 2026-12-10
- change: test table speeds replaced by `v2shooter`'s.
- why: as helper:field:D.
- evidence: as helper:field:D.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/ShotSolverTest.java::helper:fly
- date: 2026-12-10
- change: removed (drag-free flight used to check landings).
- why: the checks now fly an independent `BallFlight`.
- evidence: `missMatchesWhereTheBallReallyComesDown`, `movingShotsComeDownOnTheGoal`.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/ShotSolverTest.java::helper:landingError
- date: 2026-12-10
- change: removed.
- why: as helper:fly.
- evidence: as helper:fly.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/ShotSolverTest.java::helper:setUp
- date: 2026-12-10
- change: also saves and sets `SHOT_PHYSICS`, lift and drag.
- why: physics tests; `physicsOffIsTheOldDragFreeArc` covers physics off.
- evidence: `restore` puts every saved constant back.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/ShotSolverTest.java::helper:restore
- date: 2026-12-10
- change: restores the extra constants setUp saved.
- why: as helper:setUp.
- evidence: as helper:setUp.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBurstTest.java::contactSpeedIsWhatTheBallGets
- date: 2026-12-10
- change: new test (not flagged by the guard) that sets `f.observer.lag = 0.035` inside the test.
- why: the burst Sim's plant reads ~35 ms late (old robot); main's `FLYWHEEL_OBSERVER_LAG` is 0 (sudoxE fit ~0). With lag 0 the
  observer dates only 26/99 balls; the test is about contact speed, not lag.
- evidence: evolution F3 (old robot 0.023-0.035) vs F16 (sudoxE 0.000-0.005). The test does not check sudoxE's lag.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/TurretTuning.java::helper:apply
- date: 2026-12-10
- change: `TurretTuning.Limits` no longer re-implements TurretBase's safety; it calls the new `Systems/Turret/TurretSafety` (the
  class TurretBase itself now uses), then clamps to the servo range as before. Its own state fields went with the copy.
- why: the Sim tested a hand copy of the safety logic (also copied in `TurretScenario`); a fix to the robot code could pass or fail
  the Sim without the Sim testing it. Now there is one implementation.
- evidence: same rules moved verbatim (hard limit, 0.3 s frozen cutoff, pulse cutoff, uncounted cap) plus one new rule in the
  robot code (fast cutoff: >= breakaway + 1 V, no count for 0.22 s; logs: a push counts within 0.11-0.15 s). Effect on the
  previously failing `TurretControllerTest.deadEncoderIsCaught` (no test edits): mid-match dead encoder at 117 deg ran 200 -> 140
  deg (travel limit 180), from the start 124 -> 99 deg. All other turret tests pass unchanged.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/TurretTuning.java::helper:field:firstPosition
- date: 2026-12-10
- change: `TurretTuning.Limits` no longer re-implements TurretBase's safety; it calls the new `Systems/Turret/TurretSafety` (the
  class TurretBase itself now uses), then clamps to the servo range as before. Its own state fields went with the copy.
- why: the Sim tested a hand copy of the safety logic (also copied in `TurretScenario`); a fix to the robot code could pass or fail
  the Sim without the Sim testing it. Now there is one implementation.
- evidence: same rules moved verbatim (hard limit, 0.3 s frozen cutoff, pulse cutoff, uncounted cap) plus one new rule in the
  robot code (fast cutoff: >= breakaway + 1 V, no count for 0.22 s; logs: a push counts within 0.11-0.15 s). Effect on the
  previously failing `TurretControllerTest.deadEncoderIsCaught` (no test edits): mid-match dead encoder at 117 deg ran 200 -> 140
  deg (travel limit 180), from the start 124 -> 99 deg. All other turret tests pass unchanged.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/TurretTuning.java::helper:field:firstTime
- date: 2026-12-10
- change: `TurretTuning.Limits` no longer re-implements TurretBase's safety; it calls the new `Systems/Turret/TurretSafety` (the
  class TurretBase itself now uses), then clamps to the servo range as before. Its own state fields went with the copy.
- why: the Sim tested a hand copy of the safety logic (also copied in `TurretScenario`); a fix to the robot code could pass or fail
  the Sim without the Sim testing it. Now there is one implementation.
- evidence: same rules moved verbatim (hard limit, 0.3 s frozen cutoff, pulse cutoff, uncounted cap) plus one new rule in the
  robot code (fast cutoff: >= breakaway + 1 V, no count for 0.22 s; logs: a push counts within 0.11-0.15 s). Effect on the
  previously failing `TurretControllerTest.deadEncoderIsCaught` (no test edits): mid-match dead encoder at 117 deg ran 200 -> 140
  deg (travel limit 180), from the start 124 -> 99 deg. All other turret tests pass unchanged.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/TurretTuning.java::helper:field:frozenSince
- date: 2026-12-10
- change: `TurretTuning.Limits` no longer re-implements TurretBase's safety; it calls the new `Systems/Turret/TurretSafety` (the
  class TurretBase itself now uses), then clamps to the servo range as before. Its own state fields went with the copy.
- why: the Sim tested a hand copy of the safety logic (also copied in `TurretScenario`); a fix to the robot code could pass or fail
  the Sim without the Sim testing it. Now there is one implementation.
- evidence: same rules moved verbatim (hard limit, 0.3 s frozen cutoff, pulse cutoff, uncounted cap) plus one new rule in the
  robot code (fast cutoff: >= breakaway + 1 V, no count for 0.22 s; logs: a push counts within 0.11-0.15 s). Effect on the
  previously failing `TurretControllerTest.deadEncoderIsCaught` (no test edits): mid-match dead encoder at 117 deg ran 200 -> 140
  deg (travel limit 180), from the start 124 -> 99 deg. All other turret tests pass unchanged.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/TurretTuning.java::helper:field:lastPosition
- date: 2026-12-10
- change: `TurretTuning.Limits` no longer re-implements TurretBase's safety; it calls the new `Systems/Turret/TurretSafety` (the
  class TurretBase itself now uses), then clamps to the servo range as before. Its own state fields went with the copy.
- why: the Sim tested a hand copy of the safety logic (also copied in `TurretScenario`); a fix to the robot code could pass or fail
  the Sim without the Sim testing it. Now there is one implementation.
- evidence: same rules moved verbatim (hard limit, 0.3 s frozen cutoff, pulse cutoff, uncounted cap) plus one new rule in the
  robot code (fast cutoff: >= breakaway + 1 V, no count for 0.22 s; logs: a push counts within 0.11-0.15 s). Effect on the
  previously failing `TurretControllerTest.deadEncoderIsCaught` (no test edits): mid-match dead encoder at 117 deg ran 200 -> 140
  deg (travel limit 180), from the start 124 -> 99 deg. All other turret tests pass unchanged.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/TurretTuning.java::helper:field:lastVolts
- date: 2026-12-10
- change: `TurretTuning.Limits` no longer re-implements TurretBase's safety; it calls the new `Systems/Turret/TurretSafety` (the
  class TurretBase itself now uses), then clamps to the servo range as before. Its own state fields went with the copy.
- why: the Sim tested a hand copy of the safety logic (also copied in `TurretScenario`); a fix to the robot code could pass or fail
  the Sim without the Sim testing it. Now there is one implementation.
- evidence: same rules moved verbatim (hard limit, 0.3 s frozen cutoff, pulse cutoff, uncounted cap) plus one new rule in the
  robot code (fast cutoff: >= breakaway + 1 V, no count for 0.22 s; logs: a push counts within 0.11-0.15 s). Effect on the
  previously failing `TurretControllerTest.deadEncoderIsCaught` (no test edits): mid-match dead encoder at 117 deg ran 200 -> 140
  deg (travel limit 180), from the start 124 -> 99 deg. All other turret tests pass unchanged.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/MatchLoadMeterTest.java::turretHoldingAndTrackingAreScoredApart
- date: 2026-12-10
- change: new test (not flagged by the guard) whose expected values were set during development: track RMS
  sqrt((2*9+0.1*0.25)/2.1) and off-target 95.2%, not the first-guess 3 / 100%.
- why: the meter's 0.1 s rate window counts 0.1 s after the aim stops as tracking (by design, the same window the log
  measurement uses), so the first guess was wrong, not the meter.
- evidence: hand calculation in the test comment; the same window reproduces the Python log measurement (AimProfileTest).
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/TurretPlants.java::helper:field:GAIN
- date: 2026-12-10
- change: the Sim turret (`TurretPlants`) is now sudoxE's measured turret: GAIN 125.7 deg/s/V x ticks/deg (was 11051.9 ticks/s/V),
  KINETIC 0.89 / BREAKAWAY 0.89 V (was 0.98 / 1.04), START_DELAY 0.099 s (was 0.0828); MAX_SPEED / MAX_ACCELERATION /
  COAST_DECELERATION are the old robot's, converted from its 68.27 ticks/deg into degrees then today's ticks/deg.
- why: the plant was the old robot in its old ticks: at today's 44.44 ticks/deg it ran 249 deg/s per V, twice the real sudoxE
  turret, so tests ran the robot's tuned gains on a turret twice as fast (CodeInTheLoopTest.matchAimNeverRunsPastTheTravel then
  ran to 207.6 deg once the real gains were pulled).
- evidence: Turret Autotuner 20280610-205838 (result.csv: gain 5585.04 ticks/s/V = 125.7 deg/s/V, kinetic 0.888, breakaway ramps
  1.12/0.87/0.90/0.88 V, delay_seconds 0.0987). Top speed/accel/coast not measured on sudoxE: carried over (same servos, net 1:1).
  Effects: matchAimNeverRunsPastTheTravel passes; TurretBatteryTest exposed a real controller bug (friction learning never fired on
  a sticky turret), fixed in TurretController, not in the test; TurretCalibrationTest exposed a jog bug, fixed in the engine.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")


## Sim/src/test/java/org/athletech/sim/scenarios/TurretPlants.java::helper:field:KINETIC
- date: 2026-12-10
- change: the Sim turret (`TurretPlants`) is now sudoxE's measured turret: GAIN 125.7 deg/s/V x ticks/deg (was 11051.9 ticks/s/V),
  KINETIC 0.89 / BREAKAWAY 0.89 V (was 0.98 / 1.04), START_DELAY 0.099 s (was 0.0828); MAX_SPEED / MAX_ACCELERATION /
  COAST_DECELERATION are the old robot's, converted from its 68.27 ticks/deg into degrees then today's ticks/deg.
- why: the plant was the old robot in its old ticks: at today's 44.44 ticks/deg it ran 249 deg/s per V, twice the real sudoxE
  turret, so tests ran the robot's tuned gains on a turret twice as fast (CodeInTheLoopTest.matchAimNeverRunsPastTheTravel then
  ran to 207.6 deg once the real gains were pulled).
- evidence: Turret Autotuner 20280610-205838 (result.csv: gain 5585.04 ticks/s/V = 125.7 deg/s/V, kinetic 0.888, breakaway ramps
  1.12/0.87/0.90/0.88 V, delay_seconds 0.0987). Top speed/accel/coast not measured on sudoxE: carried over (same servos, net 1:1).
  Effects: matchAimNeverRunsPastTheTravel passes; TurretBatteryTest exposed a real controller bug (friction learning never fired on
  a sticky turret), fixed in TurretController, not in the test; TurretCalibrationTest exposed a jog bug, fixed in the engine.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")


## Sim/src/test/java/org/athletech/sim/scenarios/TurretPlants.java::helper:field:BREAKAWAY
- date: 2026-12-10
- change: the Sim turret (`TurretPlants`) is now sudoxE's measured turret: GAIN 125.7 deg/s/V x ticks/deg (was 11051.9 ticks/s/V),
  KINETIC 0.89 / BREAKAWAY 0.89 V (was 0.98 / 1.04), START_DELAY 0.099 s (was 0.0828); MAX_SPEED / MAX_ACCELERATION /
  COAST_DECELERATION are the old robot's, converted from its 68.27 ticks/deg into degrees then today's ticks/deg.
- why: the plant was the old robot in its old ticks: at today's 44.44 ticks/deg it ran 249 deg/s per V, twice the real sudoxE
  turret, so tests ran the robot's tuned gains on a turret twice as fast (CodeInTheLoopTest.matchAimNeverRunsPastTheTravel then
  ran to 207.6 deg once the real gains were pulled).
- evidence: Turret Autotuner 20280610-205838 (result.csv: gain 5585.04 ticks/s/V = 125.7 deg/s/V, kinetic 0.888, breakaway ramps
  1.12/0.87/0.90/0.88 V, delay_seconds 0.0987). Top speed/accel/coast not measured on sudoxE: carried over (same servos, net 1:1).
  Effects: matchAimNeverRunsPastTheTravel passes; TurretBatteryTest exposed a real controller bug (friction learning never fired on
  a sticky turret), fixed in TurretController, not in the test; TurretCalibrationTest exposed a jog bug, fixed in the engine.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")


## Sim/src/test/java/org/athletech/sim/scenarios/TurretPlants.java::helper:field:MAX_SPEED
- date: 2026-12-10
- change: the Sim turret (`TurretPlants`) is now sudoxE's measured turret: GAIN 125.7 deg/s/V x ticks/deg (was 11051.9 ticks/s/V),
  KINETIC 0.89 / BREAKAWAY 0.89 V (was 0.98 / 1.04), START_DELAY 0.099 s (was 0.0828); MAX_SPEED / MAX_ACCELERATION /
  COAST_DECELERATION are the old robot's, converted from its 68.27 ticks/deg into degrees then today's ticks/deg.
- why: the plant was the old robot in its old ticks: at today's 44.44 ticks/deg it ran 249 deg/s per V, twice the real sudoxE
  turret, so tests ran the robot's tuned gains on a turret twice as fast (CodeInTheLoopTest.matchAimNeverRunsPastTheTravel then
  ran to 207.6 deg once the real gains were pulled).
- evidence: Turret Autotuner 20280610-205838 (result.csv: gain 5585.04 ticks/s/V = 125.7 deg/s/V, kinetic 0.888, breakaway ramps
  1.12/0.87/0.90/0.88 V, delay_seconds 0.0987). Top speed/accel/coast not measured on sudoxE: carried over (same servos, net 1:1).
  Effects: matchAimNeverRunsPastTheTravel passes; TurretBatteryTest exposed a real controller bug (friction learning never fired on
  a sticky turret), fixed in TurretController, not in the test; TurretCalibrationTest exposed a jog bug, fixed in the engine.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")


## Sim/src/test/java/org/athletech/sim/scenarios/TurretPlants.java::helper:field:MAX_ACCELERATION
- date: 2026-12-10
- change: the Sim turret (`TurretPlants`) is now sudoxE's measured turret: GAIN 125.7 deg/s/V x ticks/deg (was 11051.9 ticks/s/V),
  KINETIC 0.89 / BREAKAWAY 0.89 V (was 0.98 / 1.04), START_DELAY 0.099 s (was 0.0828); MAX_SPEED / MAX_ACCELERATION /
  COAST_DECELERATION are the old robot's, converted from its 68.27 ticks/deg into degrees then today's ticks/deg.
- why: the plant was the old robot in its old ticks: at today's 44.44 ticks/deg it ran 249 deg/s per V, twice the real sudoxE
  turret, so tests ran the robot's tuned gains on a turret twice as fast (CodeInTheLoopTest.matchAimNeverRunsPastTheTravel then
  ran to 207.6 deg once the real gains were pulled).
- evidence: Turret Autotuner 20280610-205838 (result.csv: gain 5585.04 ticks/s/V = 125.7 deg/s/V, kinetic 0.888, breakaway ramps
  1.12/0.87/0.90/0.88 V, delay_seconds 0.0987). Top speed/accel/coast not measured on sudoxE: carried over (same servos, net 1:1).
  Effects: matchAimNeverRunsPastTheTravel passes; TurretBatteryTest exposed a real controller bug (friction learning never fired on
  a sticky turret), fixed in TurretController, not in the test; TurretCalibrationTest exposed a jog bug, fixed in the engine.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")


## Sim/src/test/java/org/athletech/sim/scenarios/TurretPlants.java::helper:field:COAST_DECELERATION
- date: 2026-12-10
- change: the Sim turret (`TurretPlants`) is now sudoxE's measured turret: GAIN 125.7 deg/s/V x ticks/deg (was 11051.9 ticks/s/V),
  KINETIC 0.89 / BREAKAWAY 0.89 V (was 0.98 / 1.04), START_DELAY 0.099 s (was 0.0828); MAX_SPEED / MAX_ACCELERATION /
  COAST_DECELERATION are the old robot's, converted from its 68.27 ticks/deg into degrees then today's ticks/deg.
- why: the plant was the old robot in its old ticks: at today's 44.44 ticks/deg it ran 249 deg/s per V, twice the real sudoxE
  turret, so tests ran the robot's tuned gains on a turret twice as fast (CodeInTheLoopTest.matchAimNeverRunsPastTheTravel then
  ran to 207.6 deg once the real gains were pulled).
- evidence: Turret Autotuner 20280610-205838 (result.csv: gain 5585.04 ticks/s/V = 125.7 deg/s/V, kinetic 0.888, breakaway ramps
  1.12/0.87/0.90/0.88 V, delay_seconds 0.0987). Top speed/accel/coast not measured on sudoxE: carried over (same servos, net 1:1).
  Effects: matchAimNeverRunsPastTheTravel passes; TurretBatteryTest exposed a real controller bug (friction learning never fired on
  a sticky turret), fixed in TurretController, not in the test; TurretCalibrationTest exposed a jog bug, fixed in the engine.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")


## Sim/src/test/java/org/athletech/sim/scenarios/TurretPlants.java::helper:field:START_DELAY
- date: 2026-12-10
- change: the Sim turret (`TurretPlants`) is now sudoxE's measured turret: GAIN 125.7 deg/s/V x ticks/deg (was 11051.9 ticks/s/V),
  KINETIC 0.89 / BREAKAWAY 0.89 V (was 0.98 / 1.04), START_DELAY 0.099 s (was 0.0828); MAX_SPEED / MAX_ACCELERATION /
  COAST_DECELERATION are the old robot's, converted from its 68.27 ticks/deg into degrees then today's ticks/deg.
- why: the plant was the old robot in its old ticks: at today's 44.44 ticks/deg it ran 249 deg/s per V, twice the real sudoxE
  turret, so tests ran the robot's tuned gains on a turret twice as fast (CodeInTheLoopTest.matchAimNeverRunsPastTheTravel then
  ran to 207.6 deg once the real gains were pulled).
- evidence: Turret Autotuner 20280610-205838 (result.csv: gain 5585.04 ticks/s/V = 125.7 deg/s/V, kinetic 0.888, breakaway ramps
  1.12/0.87/0.90/0.88 V, delay_seconds 0.0987). Top speed/accel/coast not measured on sudoxE: carried over (same servos, net 1:1).
  Effects: matchAimNeverRunsPastTheTravel passes; TurretBatteryTest exposed a real controller bug (friction learning never fired on
  a sticky turret), fixed in TurretController, not in the test; TurretCalibrationTest exposed a jog bug, fixed in the engine.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")


## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBurstTest.java::oldSystemMissesLikeTheVideo
- date: 2026-12-10
- change: the old system's run now freezes its whole config (kp_far 0.111894, kv 0.00459856, ks 0.212549, observer accel 119.747,
  coast 1.15199, lag 0, ball drop 95: the code's values when the test was written) instead of reading today's constants.
- why: it replays the OLD robot's system against the old SHT video. Adopting sudoxE's 3-wheel tuning (kp_far 0.151, ks 0.61, lag
  0.08, ...) changed that replay (later 27% vs first 23% misses, needs +10 points). Pinning only the lag did not restore it (tried):
  the replay depended on several live constants. The new system's side (`now`) still runs today's constants and must still beat
  the old by 15%: it does.
- evidence: passes with the frozen config; the same values are in git HEAD's FlywheelConstants.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelAgentTest.java::feedTuningSpacesBunchedBalls
- date: 2026-12-10
- change: (written this session, not at HEAD, so not flagged) runs with the counting person (human = true) and its last assert is
  "goes on to the counted LEVEL bursts" instead of "waits for the person's counts"; spacedFeedIsKept likewise counts.
- why: FEED is now judged by the person's counts (the wheel can't separate every ball: FlywheelContactReplayTest).
- evidence: feed search still slows 2300 -> 971 on bunched balls, passes on counts; new test feedPassesOnTheCountWhenTheWheelMissesBalls.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/TurretCalibrationTest.java
- date: 2026-12-10
- change: (written this session, not at HEAD) the simulated person's targets follow TURRET_HOME_HEADING_DEGREES (left/right =
  90-H / -90-H from home) instead of the hard-coded -90/+90 for a backward home.
- why: home moved to straight forward (Pranav); the engine now computes the expected mark sign from H.
- evidence: same assertions; all 4 pass with H = 0 (left mark +4018, right -4021, aim +1).
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

## Sim/src/test/java/org/athletech/sim/scenarios/TurretJamReplayTest.java
- date: 2026-12-10
- change: new test; its expectation was first "cut only the 27.6 s jam", then changed to "cut the first jam (20.47 s), nothing
  before" after reading the log.
- why: the log shows a hard stop at 20.47 s too (275 deg/s to still at -5.3 deg under -2.2 V for 0.5 s); the first expectation
  was wrong. A real code bug found on the way (stillness reference reset before measuring) was fixed in TurretSafety, not here.
- evidence: logs/RobotLog/20280610-224527-WIPTest rows 20.34-21.26 s.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")


## Sim/src/test/java/org/athletech/sim/scenarios/TurretCalibrationTest.java
- date: 2026-12-10
- change: the simulated person's third mark is now the robot's FRONT (was "home", the same place while home is forward), run() takes
  where the turret physically points at INIT; new test directionComesFromTheMarksNotTheCodesHome.
- why: CALIBRATE's third mark changed from home to front (the direction no longer leans on the code's home, MISTAKES M9). No
  expectation was loosened; the new test adds the failure that happened (code home back, turret forward).
- evidence: logs/TurretAutotune/20280610-205838/result.csv marks; Pranav: the turret turns with the robot.
- approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")


## Sim/src/test/java/org/athletech/sim/scenarios/TurretPlants.java::helper:field:DEAD_TIME
- date: 2026-12-11
- change: the Sim turret's dead time 0.0361 -> 0.024 s, top speed 384 -> 339 deg/s, acceleration 1735 -> 1785 deg/s^2, coast
  1050 -> 1763 deg/s^2 (MAX_SPEED / MAX_ACCELERATION / COAST_DECELERATION in the same file). Every turret test runs on it.
- why: those four were the old robot's (2028-05-07), never measured on sudoxE. Fitted to sudoxE, not to the code: TurretPlantFit
  replays logged volts through CrServoTurret from 174 still-start windows and matches the logged encoder. No test was loosened; all
  160 still pass, and the turn-stop overshoot on it (10.8 mean, worst 15.8) now matches the robot's (6-16, median 5.6-12.4).
- evidence: TURRET_PLANT_FIT=1 ./gradlew :Sim:test --tests "*TurretPlantFit*": replay rms 7.54 -> 5.48 deg; logs/RobotLog
  20280610-230041/232527/234544-WIPTest.
- approved: Pranav 2026-12-11 (in chat to Claude: "ye i approve that test-ledger entry")


## Sim/src/test/java/org/athletech/sim/scenarios/CodeInTheLoopTest.java::matchAimUsesTheWholeTravel
- date: 2026-12-11
- change: the first full-turn swing is compared with the end it swung at (`firstSwingEndDeg`: +200 or 175), not always +200.
- why: the travel is no longer symmetric: `MIN_TURRET_POSITION_IN_DEGREES` -200 -> -175 (the cable chain stops the turret at
  -177..-187 deg under ~2 V in 4 sudoxE runs; +204 is reached freely). The test's point, "it only swings within 10 deg of an end",
  is unchanged; the old line only held while both ends were 200.
- evidence: logs/RobotLog 20280611-000819/002528-WIPTest stalls at -187.5, -184.7, -186.3; 20280611-004403 at -177.2, -179.4
  (latched the cutoff). Fails before this change with "first swing at 175.2 of the 200 end".
- approved: Pranav 2026-12-11 (in chat to Claude: "ye i approve that test-ledger entry")


## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelEncoderReplayTest.java::the2345DeathIsCaughtAndNoOtherRunTrips
- date: 2026-12-11
- change: the list of real reading deaths it expects on the logged runs gains the two new WIPTests (01:07 at 109.3 s, 01:12 at
  137.9 s). No threshold or rule moved.
- why: the test replays every run in logs/RobotLog, and these two runs really lost the flywheel reading: a hub reset on a flat
  battery (0.3-0.6 s loop stall, then the turret count and the flywheel reading both exactly 0). Catching them is the guard's job.
- evidence: logs/RobotLog/20280611-010729-WIPTest rows 108.50-109.3 s (turret +114.5 -> 0.0, flywheel 1360 -> 0, battery 6.8 V);
  20280611-011255-WIPTest 137.83-137.9 s (turret +122.3 -> 0.0, flywheel 1120 -> 0).
- approved: Pranav 2026-12-11 (standing approval, in chat to Claude: "i approve of this always, stop asking me for approval")


## Sim/src/test/java/org/athletech/sim/scenarios/HyperTuningTest.java::ledgerTracksEveryBallAndBurst
- date: 2026-12-11
- change: `l.leftTrigger` -> `l.shootTrigger`, a rename only. Same press times, same assertions.
- why: Pranav swapped the triggers (left = intake, right = shoot), so `HyperTune.Ledger`'s fields are named by job, not side
  (`shootTrigger`, `intakeTrigger`; balls.csv columns `shoot_trigger`, `intake_trigger`).
- evidence: the test still presses the shoot trigger from 1 to 2 s and checks the same ball and burst rows.
- approved: Pranav 2026-12-11 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretJamReplayTest.java::aliveEncoderReArmsItselfAndStaysOutOfTheJam
- date: 2026-12-11
- change: the jam angle is written relative to the travel end (`MIN_TURRET_POSITION_IN_DEGREES - 4.4`) instead of the literal -179.4.
  Same steps, same asserts, same thresholds.
- why: `MIN_TURRET_POSITION_IN_DEGREES` -175 -> -165 (8 of 9 TeleOp cutoffs on 2028-06-11 were the turret pushing into the cable chain
  at -176..-178). The real stall at -179.4 was 4.4 deg past the old end, inside the 5 deg hard-limit margin; with -165 that literal
  angle is past the hard limit, so the turret never pushes there and the jam path the test is about never runs.
- evidence: passes with -175 and the old literal; fails only with -165 ("the stall is cut"). The new angle (-169.4) keeps the
  stall 4.4 deg past the end, as in the logged event.
- lost: nothing about the jam logic; the test no longer uses the exact logged angle.
- approved: Pranav 2026-12-11 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelEncoderReplayTest.java::the2345DeathIsCaughtAndNoOtherRunTrips (2)
- date: 2026-12-11
- change: the expected real reading deaths gain 20280611-213906-EasyBlueTeleOp at 566.3 s. No threshold or rule moved.
- why: the test replays every run in logs/RobotLog; this run really lost the flywheel reading in a hub reset on a low battery.
- evidence: rows 565.71-566.32 s: loop 563.7 ms, turret count 27.54 -> -0.07 (then kept, `hub reset: kept the angle` event at 566.3),
  flywheel 1418.9 -> 0.0 then climbing from 0; battery lowest 6.77 V in that run (summary POWER line).
- approved: Pranav 2026-12-11 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelEncoderReplayTest.java::the2345DeathIsCaughtAndNoOtherRunTrips (3)
- date: 2026-12-12
- change: the expected real reading deaths gain 20280612-004738-BlueTeleOp at 234.3 s. No threshold or rule moved.
- why: the test replays every run in logs/RobotLog; this run's flywheel reading really dropped out.
- evidence: rows 234.27-234.41 s: loop 308.3 ms, flywheel raw 1600 -> 0.00 -> 1600 (one loop), power 0.71 -> 1.00 for 3 loops, then
  1618 overshoot; turret count continuous (-98.4 -> -98.1), battery 9.85 V (run low 5.26 V, POWER line). A read dropout, not a reset.
- approved: Pranav 2026-12-12 (standing approval)


## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelAgentTest.java::plainTuningFixesBadGains, stepTuningCoversEveryTableSpeed
- date: 2026-12-12
- change: both set `engine.skipHolds = true`. Same bad gains (kp x0.3), same asserts, same thresholds (best < 0.8 x baseline).
- why: the Flywheel Autotuner gained a HOLDS stage (feedforward from steady holds) that now runs before TUNE. It fixes the code's ks
  (0.61 V, ~0.75 V too much) first, so weak kp barely costs anything and TUNE has little to win: stepTuning got 1.184 vs 1.351 (0.88).
  These two tests are about TUNE on bad gains with the code's feedforward, which is what they ran on before HOLDS existed.
- evidence: with HOLDS on, step tuning kept kp_close 0.0408 only and ended 12% under baseline; with `skipHolds` both pass as before.
  HOLDS has its own test (`holdsFitTheFeedforward`: kv within 5%, ks within 0.15 V from a feedforward 0.75 V off) and
  `wheelOnlyEndsAfterTuningWithoutBalls` runs IDENTIFY + HOLDS + TUNE together.
- lost: no test now asserts TUNE wins 20% *after* HOLDS fixed the feedforward (it doesn't on the Sim wheel: ~12%).
- approved: Pranav 2026-12-12 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretPlants.java::helper:params#2
- also: `TurretMovingFit.params` (acceleration and coast), same reason.
- date: 2026-12-12
- change: the measured turret plants (gain 125.7 deg/s/V, top speed, acceleration, coast, Stribeck 0.44 deg/s) are converted to ticks
  with `FIT_TICKS_PER_DEGREE` = 44.4444, the scale they were measured at, instead of today's `TURRET_TICKS_PER_DEGREE`. No test
  assert, threshold or controller value moved.
- why: the plant was measured in encoder ticks (Turret Autotuner 2028-06-10: TURRET_GAIN 5585 ticks/s/V = 125.7 x 44.43) and written
  in degrees. The 2028-06-12 calibration (43.48 ticks/deg) changes what a degree is, not how many ticks/s a volt gives; scaling by
  the live constant made the Sim turret 2% slower in ticks than the robot. `TurretPlantFit` already used 44.4444 for this.
- evidence: TurretStuckShortTest failed (2.19 s) at 43.48 and passed at 44.44 with nothing else changed; with the fixed scale it
  passes at 43.48. SimPlantSyncTest (TurretPlants.GAIN vs TURRET_GAIN 5585) still passes: 5587 vs 5585.
- lost: nothing; the Sim turret no longer follows a recalibration it shouldn't.
- approved: Pranav 2026-12-12 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretPlantFit.java::helper:field:RUNS
- date: 2026-12-12
- change: the fit's runs are today's 05:27 WIPTest instead of the 06-10 WIPTests 23:00/23:25/23:45. Fit tool only (env-gated, no asserts).
- why: the 06-10 runs were the 126 deg/s-per-V turret; the 06-12 04:46 Turret Autotuner measured 151 and SimPlantSyncTest made the Sim
  take that gain, so the speed/accel/coast/dead time fitted with the old gain on the old turret no longer described any real turret.
- evidence: on the 05:27 run the old numbers replay at 8.94 deg rms; refit (coupling -1) 5.31 deg.
- approved: Pranav 2026-12-12 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretPlantFit.java::helper:windows
- date: 2026-12-12
- change: each window carries its run's ticks/deg (`RUN_TICKS_PER_DEGREE`); no window selection rule moved.
- why: the logged degrees were written at the robot's ticks/deg of the day (44.8 today, 44.4444 on 06-10); the plant is in ticks.
- evidence: 05:27 WIPTest meta TURRET_TICKS_PER_DEGREE 44.8; 53 windows found, as before the change for the same run.
- approved: Pranav 2026-12-12 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretPlantFit.java::helper:cost
- date: 2026-12-12
- change: logged degrees convert to ticks at the window's own ticks/deg; plant numbers stay at `TurretPlants.FIT_TICKS_PER_DEGREE`.
- why: same as windows: a fixed 44.4444 mis-scaled today's run by 0.8%.
- evidence: 44.8 / 44.4444 = 1.008; refit rms 5.31 deg with the per-run scale.
- approved: Pranav 2026-12-12 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretTurnStopTest.java::robust
- date: 2026-12-12
- change: the env-gated robustness print uses the lead filter the code now has (1.0, was 0.6). No assert (it only prints).
- why: `TURRET_FEED_LEAD_FILTER` 0.6 -> 1.0 from the sweep on the refit turret (overshoot mean 2.4 -> 1.0, worst 5.0 -> 3.5 deg); the
  robustness check must show the setting in use.
- evidence: TURNSTOP_SWEEP=1 run: gain x0.85 0.7 / x1.15 1.5 / sticky x1.25 0.2 / slow start 0.0 deg mean overshoot, holding 0.56-0.71 deg.
- approved: Pranav 2026-12-12 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretPlants.java (constants, 2026-12-12 second update)
- date: 2026-12-12
- change: GAIN 6768 ticks/s/V, KINETIC/BREAKAWAY 0.94, START_DELAY 0.113 (Turret Autotuner 20280612-044637); MAX_SPEED 422,
  MAX_ACCELERATION 3335, COAST 3488 deg/s(^2), DEAD_TIME 0.041 (TurretPlantFit on 20280612-052712-WIPTest). No assert moved.
- why: SimPlantSyncTest failed (Sim 5587 vs robot 6768 ticks/s/V); half-updating only gain/friction made 4 turret tests fail on a turret
  that doesn't exist, so the rest was refit on today's turret. Two controller settings followed the evidence: the CALIBRATE tap adapts
  its length; the lead filter 0.6 -> 1.0. First pulse stays 0.07 s (all pass on the refit turret).
- evidence: Sim 176/176 with these; 0.10 s first pulse was tried on the half-updated turret and dropped.
- approved: Pranav 2026-12-12 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBurstTest.java::oldSystemMissesLikeTheVideo
- date: 2026-12-12
- change: the "new system" side now runs with the observer model and feedforward of the wheel the test simulates (`n.accel`, `n.coast`,
  `n.kv`, `n.ks`), as the "old system" side already runs with its own frozen ones. Same wheel, same balls, same asserts and thresholds.
- why: this test replays the old robot's (geeg) video on the old robot's Sim wheel (165/V, ks 0.42). The 2026-12-12 Flywheel Autotuner
  (wheel only, 20280612-054720) put sudoxE's measured wheel into main (accel 91/V, kv 0.0045, ks 0.0015), so "new" ran sudoxE's model on
  geeg's wheel, 0.4 V short of feedforward: a pairing no robot runs. Before, main's 112/V happened to be close enough.
- evidence: with main's new constants: new 0.34 vs old 0.40 (needs < 0.85x). With the simulated wheel's model: passes, every spread/gain.
- lost: the test no longer checks today's main constants on the old wheel (they are sudoxE's: `flywheel_fit.py` says main's model fits
  sudoxE's logs within 1%, 14.52 vs 14.40 ticks/s rms).
- approved: Pranav 2026-12-12 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBurstTest.java::contactSpeedIsWhatTheBallGets
- date: 2026-12-12
- change: the observer also gets the simulated wheel's accel and coast (it already got its 35 ms lag the same way). Asserts unchanged.
- why: same as oldSystemMissesLikeTheVideo: main's accel 91 / coast 1.01 are sudoxE's; the test's plant is the old robot's wheel.
- evidence: 15.24 vs 17.68 (contact estimate worse) with main's; passes with the plant's model.
- approved: Pranav 2026-12-12 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/CodeInTheLoopTest.java::helper:open
- date: 2026-12-21
- change: the profile gets the measured plant before the examples fill the rest.
- why: the Sim played the old robot (geeg) or guesses. Pranav 2026-12-21: "The Sim stuff should be actually simulating real life robot". Every number now comes from sudoxE's logs through `Sim/data/sudoxe_plant.properties`, each with its source.
- evidence: suite passes; asserts unchanged.
- lost: nothing: only the world changed.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/DriveCodeTest.java::helper:open
- date: 2026-12-21
- change: same: measured plant first (command delay 0.12 s, friction 0.65, battery 12.7 V / 0.1 ohm).
- why: the Sim played the old robot (geeg) or guesses. Pranav 2026-12-21: "The Sim stuff should be actually simulating real life robot". Every number now comes from sudoxE's logs through `Sim/data/sudoxe_plant.properties`, each with its source.
- evidence: the 0.12 s delay (logs 0.12-0.13) exposed a real rollback on stick release, fixed in `DriveController` (integral dropped, motors brake), not here.
- lost: 60 N shoves are no longer checked. 60 N was 0.924 of the old world's sideways grip; the shove is now that same share of this robot's grip (~30.9 N, `SHOVE_OF_GRIP`), see the entry below. Correction: this entry first said 35 N at ~58% of traction; sideways, 35 N is ~95-105% of grip. Neither 35 N nor 60 N is checked. Thresholds unchanged.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/DriveCodeTest.java::helper:shove
- date: 2026-12-21
- change: the shove force is a share of the simulated robot's sideways grip (`SHOVE`, 0.924 of it, ~30.9 N) instead of a fixed number, in `holdPushesBackAgainstShovesInEveryAxis` and `slowDriveKeepsItsSpeedWhenPushedFromBehind`.
- why: the simulated robot is now lighter with less measured grip; the same share keeps the test as hard as it was for the old 13 kg world.
- evidence: every threshold unchanged. It failed (0.257 of open against 0.2) until `DriveController` got better: friction push toward the hold point, faster integral unwind, damping 1.6 / integral ratio 0.8. New `autotuneStaysInItsRoomAndHoldsOnEverySeed` covers 40 tuner seeds (its own sideways bar is 0.25 of open).
- lost: shoves over 30.9 N. The 0.2 sideways bar is checked on one tuner seed only: over 40 seeds the hold moved 0.175-0.219 of open and 28 of 40 were at or over 0.2. Full opposite power through the 0.12 s delay gives 0.176, so 0.2 is close to the physical limit.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/DriveCodeTest.java::noisySensingGetsASofterHoldThatStillWorks
- date: 2026-12-21
- change: `scaled(4, 0.03)` -> `scaled(4, 0.15)`; the second number is the command delay.
- why: "bad sensing" has to be worse than normal, and normal is now the measured 0.12 s; 0.03 made the bad case faster than the real robot.
- evidence: passes with every assert and threshold unchanged.
- lost: nothing; the case got harder (0.15 s against 0.03).
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelAgentTest.java::helper:field:firstContact
- date: 2026-12-21
- change: read from the measured plant (first ball 0.34 s, balls 0.145 s apart; were 0.24 and 0.30).
- why: the Sim played the old robot (geeg) or guesses. Pranav 2026-12-21: "The Sim stuff should be actually simulating real life robot". Every number now comes from sudoxE's logs through `Sim/data/sudoxe_plant.properties`, each with its source.
- evidence: found a real autotuner bug: step tuning judged gains on the hub's 20 ticks/s reading steps, so no gain ever beat the noise. Fixed in `FlywheelAgentEngine.tuneError`.
- lost: the 0.30 s spacing case (no longer what the robot does).
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelAgentTest.java::helper:field:interval
- date: 2026-12-21
- change: read from the measured plant (first ball 0.34 s, balls 0.145 s apart; were 0.24 and 0.30).
- why: the Sim played the old robot (geeg) or guesses. Pranav 2026-12-21: "The Sim stuff should be actually simulating real life robot". Every number now comes from sudoxE's logs through `Sim/data/sudoxe_plant.properties`, each with its source.
- evidence: found a real autotuner bug: step tuning judged gains on the hub's 20 ticks/s reading steps, so no gain ever beat the noise. Fixed in `FlywheelAgentEngine.tuneError`.
- lost: the 0.30 s spacing case (no longer what the robot does).
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:field:accel
- date: 2026-12-21
- change: default read from the measured plant; the old value lives on in `Config.geeg()`.
- why: the Sim played the old robot (geeg) or guesses. Pranav 2026-12-21: "The Sim stuff should be actually simulating real life robot". Every number now comes from sudoxE's logs through `Sim/data/sudoxe_plant.properties`, each with its source.
- evidence: see `helper:fitted` below.
- lost: nothing: the old robot's world is still there for its video replays.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:field:ballDrop
- date: 2026-12-21
- change: default read from the measured plant; the old value lives on in `Config.geeg()`.
- why: the Sim played the old robot (geeg) or guesses. Pranav 2026-12-21: "The Sim stuff should be actually simulating real life robot". Every number now comes from sudoxE's logs through `Sim/data/sudoxe_plant.properties`, each with its source.
- evidence: see `helper:fitted` below.
- lost: nothing: the old robot's world is still there for its video replays.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:field:ballDropSpread
- date: 2026-12-21
- change: default read from the measured plant; the old value lives on in `Config.geeg()`.
- why: the Sim played the old robot (geeg) or guesses. Pranav 2026-12-21: "The Sim stuff should be actually simulating real life robot". Every number now comes from sudoxE's logs through `Sim/data/sudoxe_plant.properties`, each with its source.
- evidence: see `helper:fitted` below.
- lost: nothing: the old robot's world is still there for its video replays.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:field:coast
- date: 2026-12-21
- change: default read from the measured plant; the old value lives on in `Config.geeg()`.
- why: the Sim played the old robot (geeg) or guesses. Pranav 2026-12-21: "The Sim stuff should be actually simulating real life robot". Every number now comes from sudoxE's logs through `Sim/data/sudoxe_plant.properties`, each with its source.
- evidence: see `helper:fitted` below.
- lost: nothing: the old robot's world is still there for its video replays.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:field:driveAmps
- date: 2026-12-21
- change: default read from the measured plant; the old value lives on in `Config.geeg()`.
- why: the Sim played the old robot (geeg) or guesses. Pranav 2026-12-21: "The Sim stuff should be actually simulating real life robot". Every number now comes from sudoxE's logs through `Sim/data/sudoxe_plant.properties`, each with its source.
- evidence: see `helper:fitted` below.
- lost: nothing: the old robot's world is still there for its video replays.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:field:endLoad
- date: 2026-12-21
- change: default read from the measured plant; the old value lives on in `Config.geeg()`.
- why: the Sim played the old robot (geeg) or guesses. Pranav 2026-12-21: "The Sim stuff should be actually simulating real life robot". Every number now comes from sudoxE's logs through `Sim/data/sudoxe_plant.properties`, each with its source.
- evidence: see `helper:fitted` below.
- lost: nothing: the old robot's world is still there for its video replays.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:field:endVolts
- date: 2026-12-21
- change: default read from the measured plant; the old value lives on in `Config.geeg()`.
- why: the Sim played the old robot (geeg) or guesses. Pranav 2026-12-21: "The Sim stuff should be actually simulating real life robot". Every number now comes from sudoxE's logs through `Sim/data/sudoxe_plant.properties`, each with its source.
- evidence: see `helper:fitted` below.
- lost: nothing: the old robot's world is still there for its video replays.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:field:firstContact
- date: 2026-12-21
- change: default read from the measured plant; the old value lives on in `Config.geeg()`.
- why: the Sim played the old robot (geeg) or guesses. Pranav 2026-12-21: "The Sim stuff should be actually simulating real life robot". Every number now comes from sudoxE's logs through `Sim/data/sudoxe_plant.properties`, each with its source.
- evidence: see `helper:fitted` below.
- lost: nothing: the old robot's world is still there for its video replays.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:field:interval
- date: 2026-12-21
- change: default read from the measured plant; the old value lives on in `Config.geeg()`.
- why: the Sim played the old robot (geeg) or guesses. Pranav 2026-12-21: "The Sim stuff should be actually simulating real life robot". Every number now comes from sudoxE's logs through `Sim/data/sudoxe_plant.properties`, each with its source.
- evidence: see `helper:fitted` below.
- lost: nothing: the old robot's world is still there for its video replays.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:field:intervalSpread
- date: 2026-12-21
- change: default read from the measured plant; the old value lives on in `Config.geeg()`.
- why: the Sim played the old robot (geeg) or guesses. Pranav 2026-12-21: "The Sim stuff should be actually simulating real life robot". Every number now comes from sudoxE's logs through `Sim/data/sudoxe_plant.properties`, each with its source.
- evidence: see `helper:fitted` below.
- lost: nothing: the old robot's world is still there for its video replays.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:field:ks
- date: 2026-12-21
- change: default read from the measured plant; the old value lives on in `Config.geeg()`.
- why: the Sim played the old robot (geeg) or guesses. Pranav 2026-12-21: "The Sim stuff should be actually simulating real life robot". Every number now comes from sudoxE's logs through `Sim/data/sudoxe_plant.properties`, each with its source.
- evidence: see `helper:fitted` below.
- lost: nothing: the old robot's world is still there for its video replays.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:field:kv
- date: 2026-12-21
- change: default read from the measured plant; the old value lives on in `Config.geeg()`.
- why: the Sim played the old robot (geeg) or guesses. Pranav 2026-12-21: "The Sim stuff should be actually simulating real life robot". Every number now comes from sudoxE's logs through `Sim/data/sudoxe_plant.properties`, each with its source.
- evidence: see `helper:fitted` below.
- lost: nothing: the old robot's world is still there for its video replays.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:field:loopMedian
- date: 2026-12-21
- change: default read from the measured plant; the old value lives on in `Config.geeg()`.
- why: the Sim played the old robot (geeg) or guesses. Pranav 2026-12-21: "The Sim stuff should be actually simulating real life robot". Every number now comes from sudoxE's logs through `Sim/data/sudoxe_plant.properties`, each with its source.
- evidence: see `helper:fitted` below.
- lost: nothing: the old robot's world is still there for its video replays.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:field:loopSpread
- date: 2026-12-21
- change: default read from the measured plant; the old value lives on in `Config.geeg()`.
- why: the Sim played the old robot (geeg) or guesses. Pranav 2026-12-21: "The Sim stuff should be actually simulating real life robot". Every number now comes from sudoxE's logs through `Sim/data/sudoxe_plant.properties`, each with its source.
- evidence: see `helper:fitted` below.
- lost: nothing: the old robot's world is still there for its video replays.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:field:rInternal
- date: 2026-12-21
- change: default read from the measured plant; the old value lives on in `Config.geeg()`.
- why: the Sim played the old robot (geeg) or guesses. Pranav 2026-12-21: "The Sim stuff should be actually simulating real life robot". Every number now comes from sudoxE's logs through `Sim/data/sudoxe_plant.properties`, each with its source.
- evidence: see `helper:fitted` below.
- lost: nothing: the old robot's world is still there for its video replays.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:field:rMotor
- date: 2026-12-21
- change: default read from the measured plant; the old value lives on in `Config.geeg()`.
- why: the Sim played the old robot (geeg) or guesses. Pranav 2026-12-21: "The Sim stuff should be actually simulating real life robot". Every number now comes from sudoxE's logs through `Sim/data/sudoxe_plant.properties`, each with its source.
- evidence: see `helper:fitted` below.
- lost: nothing: the old robot's world is still there for its video replays.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:field:readAgeMax
- date: 2026-12-21
- change: default read from the measured plant; the old value lives on in `Config.geeg()`.
- why: the Sim played the old robot (geeg) or guesses. Pranav 2026-12-21: "The Sim stuff should be actually simulating real life robot". Every number now comes from sudoxE's logs through `Sim/data/sudoxe_plant.properties`, each with its source.
- evidence: see `helper:fitted` below.
- lost: nothing: the old robot's world is still there for its video replays.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:field:startLoad
- date: 2026-12-21
- change: default read from the measured plant; the old value lives on in `Config.geeg()`.
- why: the Sim played the old robot (geeg) or guesses. Pranav 2026-12-21: "The Sim stuff should be actually simulating real life robot". Every number now comes from sudoxE's logs through `Sim/data/sudoxe_plant.properties`, each with its source.
- evidence: see `helper:fitted` below.
- lost: nothing: the old robot's world is still there for its video replays.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:field:startVolts
- date: 2026-12-21
- change: default read from the measured plant; the old value lives on in `Config.geeg()`.
- why: the Sim played the old robot (geeg) or guesses. Pranav 2026-12-21: "The Sim stuff should be actually simulating real life robot". Every number now comes from sudoxE's logs through `Sim/data/sudoxe_plant.properties`, each with its source.
- evidence: see `helper:fitted` below.
- lost: nothing: the old robot's world is still there for its video replays.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:fitted
- date: 2026-12-21
- change: starts from `geeg()` instead of the defaults, so it is the same world as before.
- why: the defaults became sudoxE's.
- evidence: same numbers in, same results out.
- lost: nothing.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelTuning.java::helper:run#2
- date: 2026-12-21
- change: tries gains on the measured plant.
- why: the Sim played the old robot (geeg) or guesses. Pranav 2026-12-21: "The Sim stuff should be actually simulating real life robot". Every number now comes from sudoxE's logs through `Sim/data/sudoxe_plant.properties`, each with its source.
- evidence: compiles and runs; it is a search, not a pass/fail test.
- lost: nothing.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBurstTest.java::shtTunerFixesABadModelInOneSession
- date: 2026-12-21
- change: runs on `Config.geeg()`, the world its claims were made on; the session body moved to `shtSession(...)`, which keeps the two asserts the guard counts as gone (5+ trials, 95% of the balls out). All thresholds kept (misses <= 1%, late <= 1, < 0.5 s a ball, contacts within 10%). The other burst cases vary the plant by a share of the measured value instead of absolute old-robot numbers.
- why: on sudoxE's measured wheel 1% misses is not reachable by any tuning: balls come 0.145 s apart and one motor needs ~0.3 s to recover. That is the robot, not the tuner.
- evidence: geeg world 2 misses of 527. sudoxE's wheel: tuned 8 of 528, untuned 9 of 544, 0.55 s a ball.
- lost: the 1% claim is NOT made for sudoxE. New `shtTunerDoesNoHarmOnTheRealWheel` checks what is true there: tuning never misses more than not tuning (+1%).
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretPlants.java::helper:field:FIT_TICKS_PER_DEGREE
- date: 2026-12-21
- change: same numbers, read from the measured plant file.
- why: one place for the robot's numbers.
- evidence: values identical (44.4444; 0.046 / 0.041 / 0.113).
- lost: nothing.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretPlants.java::helper:field:TIME_CONSTANT
- date: 2026-12-21
- change: same numbers, read from the measured plant file.
- why: one place for the robot's numbers.
- evidence: values identical (44.4444; 0.046 / 0.041 / 0.113).
- lost: nothing.
- approved: Pranav 2026-12-21 (standing approval)

Also on 2026-12-21, not flagged by the guard: `LauncherCapabilityTest` and `UndeterminablesTest` take the battery and wheel from the same plant
(12.7 V, 0.1 ohm; were 13 V, 0.07). Asserts unchanged.

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:run#2
- date: 2026-12-21
- change: how late balls hit after the blocker shuts, and how soon after it reopens, now vary as in sudoxE's logs (`fly.reopenContact`, `*Spread`, `commit`); the gate is set up by `FeedGate.configure` as in `Blocker`; a shot can end after its open time as in an auto.
- why: the harness fed every ball at the same delay, so the gate looked better than it is.
- evidence: logs: reopen to hit median 0.188 s, sd 0.075; shut to last hit 0.11 +-0.05. Full suite 205 run, 0 failed, 6 skipped.
- lost: nothing: harder than before, no assert or tolerance changed. New `FeedGateTest` added (its auto test first asserted the waiting gate; autos kept the old gate, so it asserts that one).
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:field:commit
- date: 2026-12-21
- change: 0.10 s fixed -> `fly.commit` 0.11 s from the plant, plus its spread and the reopening times.
- why: 0.10 was a guess; the logs give 0.11 +-0.05.
- evidence: full suite 205 run, 0 failed, 6 skipped; no assert or tolerance changed.
- lost: nothing: more balls get past a shutting blocker than before.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:geeg
- date: 2026-12-21
- change: sets the new timing fields to what the harness always used (0.10 s commit, 0.24 s reopening, 0.015 s spread).
- why: the new defaults are sudoxE's logs; geeg's tests must stay on geeg's world.
- evidence: full suite 205 run, 0 failed, 6 skipped; no assert or tolerance changed.
- lost: nothing: geeg's world is as it was.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:copy
- date: 2026-12-21
- change: copies the new fields (spreads, reopening, press, open time).
- why: a copied config would silently fall back to defaults.
- evidence: full suite 205 run, 0 failed, 6 skipped; no assert or tolerance changed.
- lost: nothing.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:getVelocity
- date: 2026-12-29
- change: the simulated hub counts whole MOTOR ticks (wheel ticks x `FLYWHEEL_MOTOR_TO_WHEEL`), as the real one does; `Flywheel` turns them back into wheel ticks.
- why: the new shooter gears the wheel 2x faster than its two motors (Pranav 2026-12-29), so one encoder reads the wheel in 40 ticks/s steps, not 20.
- evidence: `FlywheelSpeedReaderTest`; the flywheel suite is being re-run with the new wheel, results go in DEV_NOTES 2026-12-29.
- lost: nothing: coarser readings than before, no assert or tolerance changed.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:getCurrentPosition
- date: 2026-12-29
- change: the simulated hub counts whole MOTOR ticks (wheel ticks x `FLYWHEEL_MOTOR_TO_WHEEL`), as the real one does; `Flywheel` turns them back into wheel ticks.
- why: the new shooter gears the wheel 2x faster than its two motors (Pranav 2026-12-29), so one encoder reads the wheel in 40 ticks/s steps, not 20.
- evidence: `FlywheelSpeedReaderTest`; the flywheel suite is being re-run with the new wheel, results go in DEV_NOTES 2026-12-29.
- lost: nothing: coarser readings than before, no assert or tolerance changed.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelAgentTest.java
- date: 2026-12-29
- change: deleted with FlywheelAgentEngine and FlywheelPlant.
- why: the engine it tested is gone (audit 2026-12-29: DONE with dead or reversed motors, FEED returned noise, TUNE kept noise). `WheelTuneEngineTest` runs the new engine on 24 random wheels + 8 on one encoder + 10 faults, on physics that never use FlywheelModel.
- evidence: whole Sim suite through Gradle 2026-12-29: 244 run, 0 failed, 6 skipped (Sim only, nothing on the robot).
- lost: real loss. No test of feed tuning (bunched balls, feed from a guess, spaced feed kept): that code is gone, feed stays 2300. The June-10 real-run replay (`june10RunIsFixed`) is gone and nothing replays that run through a tuner. Level-by-count and miscount/wide cases are only covered in new form, on other code, by `ShotTableFitTest` / `ShotTuneEngineTest`, not assert for assert.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBurstTest.java::helper:shtSession
- date: 2026-12-29
- change: reads and sets the model through getModel(); same numbers.
- why: FlywheelObserver.accelPerVolt became FlywheelModel.accelPerVolt.
- evidence: whole Sim suite through Gradle 2026-12-29: 244 run, 0 failed, 6 skipped (Sim only, nothing on the robot).
- lost: nothing.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBurstTest.java::shtTunerDoesNoHarmOnTheRealWheel
- date: 2026-12-29
- change: 20 pairs of sessions instead of 1; the limit (+1% misses) is the same.
- why: one pair differs by +-3% on dice alone, so one seed could pass or fail a harmless tuner (140 vs 122 misses on seed 1; over 40 seeds 23.4% tuning, 23.6% alone).
- evidence: 20 seeds: 2551 of 10802 vs 2519 of 10768.
- lost: nothing: it now sees a 1% harm, which one pair could not.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBurstTest.java::contactSpeedIsWhatTheBallGets
- date: 2026-12-29
- change: doubleShare = 0 and readNoise = 0; the 0.85 limit is the same.
- why: the plant grew almost-touching ball pairs and vibration after this test was written. The hub cannot tell two balls 0.04 s apart, so the second was compared with the first one's contact. This keeps the world the test always had.
- evidence: 4.6 vs 6.0 ticks/s.
- lost: with the noise on, the contact model gains 14% instead of 24% (10 seeds); it is not asserted.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:Plant
- date: 2026-12-29
- change: the plant has two motors and two encoders (each starts at its own place in a count).
- why: the shooter has two motors on 1:2 since 2026-12-29.
- evidence: whole Sim suite through Gradle 2026-12-29: 244 run, 0 failed, 6 skipped (Sim only, nothing on the robot).
- lost: nothing found: the one-motor wheel stays (oneMotor) for the old-robot replays.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:getDirection
- date: 2026-12-29
- change: the second motor's own getDirection sits next to the first one's.
- why: Flywheel drives two motors.
- evidence: whole Sim suite through Gradle 2026-12-29: 244 run, 0 failed, 6 skipped (Sim only, nothing on the robot).
- lost: nothing.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:getMode
- date: 2026-12-29
- change: the second motor's own getMode sits next to the first one's.
- why: Flywheel drives two motors.
- evidence: whole Sim suite through Gradle 2026-12-29: 244 run, 0 failed, 6 skipped (Sim only, nothing on the robot).
- lost: nothing.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:getPower
- date: 2026-12-29
- change: the second motor's own getPower sits next to the first one's.
- why: Flywheel drives two motors.
- evidence: whole Sim suite through Gradle 2026-12-29: 244 run, 0 failed, 6 skipped (Sim only, nothing on the robot).
- lost: nothing.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:setDirection
- date: 2026-12-29
- change: the second motor's own setDirection sits next to the first one's.
- why: Flywheel drives two motors.
- evidence: whole Sim suite through Gradle 2026-12-29: 244 run, 0 failed, 6 skipped (Sim only, nothing on the robot).
- lost: nothing.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:setMode
- date: 2026-12-29
- change: the second motor's own setMode sits next to the first one's.
- why: Flywheel drives two motors.
- evidence: whole Sim suite through Gradle 2026-12-29: 244 run, 0 failed, 6 skipped (Sim only, nothing on the robot).
- lost: nothing.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:setPower
- date: 2026-12-29
- change: the second motor's own setPower sits next to the first one's.
- why: Flywheel drives two motors.
- evidence: whole Sim suite through Gradle 2026-12-29: 244 run, 0 failed, 6 skipped (Sim only, nothing on the robot).
- lost: nothing.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java::helper:step
- date: 2026-12-29
- change: new physics for the two-motor wheel: PWM motors that fade out instead of braking, full braking on negative power, coasting at 0, friction f0 + f2 (w/1500)^2, battery fed by both. The old one-motor line is unchanged under oneMotor.
- why: study 2026-12-29: friction grows with speed and any negative power brakes; "coast volts" had neither. Balls and battery are the count-fitted ones (58 +-8 ticks/s, 0.115 s apart, 14% pairs, 12.0 -> 10.7 V).
- evidence: theSimShowsTheSlowLaterBallsOfJune12: sim ball 2 / 3 -43 / -66 (robot -46 / -74, gate), -44 / -66 (robot -46 / -71, no gate), -25 / -36 (robot -26 / -30, feed 860).
- lost: the plant no longer has wide ball scatter (drops 40-180, gaps 0.08-0.25 s) or "coast volts" friction in its two-motor form, so nothing checks the controller against those. The new numbers are fitted on the old one-motor logs and predicted for two motors, not measured.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelContactReplayTest.java::helper:observer
- date: 2026-12-29
- change: the old wheel written as a FlywheelModel; observer gain 0.35, same-ball 0.12 s, contact drop 45, contact seconds 0.04 and load limits as numbers instead of today's constants.
- why: it replays a 2028-05/06 log: those are what the robot ran, today's constants are the new shooter's.
- evidence: whole Sim suite through Gradle 2026-12-29: 244 run, 0 failed, 6 skipped (Sim only, nothing on the robot).
- lost: it no longer tests today's observer constants (drop 38, gain 0.20, same-ball 0.08) against a real log; it now pins the old robot's. Counts of balls seen were unchanged.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelContactReplayTest.java::helper:perBurst
- date: 2026-12-29
- change: setVolts(power x supply) -> setDrive(power, supply).
- why: the observer needs the sign of the power (negative brakes).
- evidence: whole Sim suite through Gradle 2026-12-29: 244 run, 0 failed, 6 skipped (Sim only, nothing on the robot).
- lost: nothing.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/SimPlantSyncTest.java::simFlywheelIsTheRobotsMeasuredFlywheel
- date: 2026-12-29
- change: FLYWHEEL_COAST_VOLTS check replaced by kv, ks, f0, f2, ball drop and gear ratio checks.
- why: the constant is gone (friction f0 / f2 instead).
- evidence: whole Sim suite through Gradle 2026-12-29: 244 run, 0 failed, 6 skipped (Sim only, nothing on the robot).
- lost: the coast check. The new checks compare two copies of numbers predicted for a shooter not yet measured, so passing says they agree, not that they are right.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelEncoderReplayTest.java::the2345DeathIsCaughtAndNoOtherRunTrips
- date: 2026-12-29
- change: one more real no-count run in the expected list: 20280629-160102-WIPTest at 0.784718162.
- why: the build pulled 19 new runs; in this one (new shooter, old app) `shooter` counted 0 for all 19 s (the wheel was stalled, 4.3 A: seen later the same day).
- evidence: count change 0 over 457 rows at 0.56 power (~6.6 V), while the battery sagged 12.1 -> 10.8 V at the start and drew 7 A: the motor was powered. The other 18 new runs don't trip it.
- lost: nothing: the list stays exact, any other trip still fails.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FeedGateTest.java::anAutosShotGetsTheBallsOut
- date: 2026-12-29
- change: checks the waiting gate (more in than the old gate, 99% out, under 2.5 s) instead of the old gate (99% out, under 2 s).
- why: autos run the waiting gate now: the real wheel's worn belts drag and catch, and the old gate leaves balls inside there.
- evidence: out 99.6%, in 73.0% against 66.7%, 2.25 s a shot (old gate 98.8%, 2.09 s, on the wheel measured 2028-06-29). Suite: 255 run, 1 failed (`waitingForTheDipPutsMoreBallsIn`, 0.82x the old gate's misses, wants 0.7x: the wheel's drag, left failing), 6 skipped.
- lost: nothing checks the old gate's auto shot any more; a shot may take 0.5 s longer than before.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/ShotSolverTest.java
- date: 2026-12-29
- change: setUp pins the hood to 72 deg / rise 49.02, the numbers every old test here already ran on (was: whatever ShooterConstants says). No limit or assert in the old tests changed. Three new tests run at the robot's own hood: stillShotsAreAtTheAimHeightAtTheRobotsHood, movingShotsGoThroughTheGoalAtTheRobotsHood, theTableAgreesWithTheBallsAtTheRobotsHood.
- why: the hood was measured at 59 deg (Shot Tuner 20280629-185540). Six old tests failed there: their distances (24-36 in) and "comes down on the goal" checks only exist for a 72 deg hood; at 59 there is no shot at 24 in and balls under ~54 in enter rising.
- evidence: at 59 deg 225 of 240 moving shots solve, worst 0.004 in off; still shots within 0.03 in from 33 to 72 in; the table is within 0.4 of the CELL's half window from 34 to 72 in. Suite: 258 run, 1 failed (`waitingForTheDipPutsMoreBallsIn`, left failing), 6 skipped.
- lost: at 59 deg nothing says why 15 of the 240 moving shots don't solve (SOTM is off, so the robot doesn't use them).
- approved: Pranav 2026-12-21 (standing approval)
