# TEST_LEDGER.md — every weakened, removed or rewritten test (TESTING.md)

Keys are what `./bb guard` prints. Agents write `approved: Pranav 2026-12-10 (in chat to Claude: "i approve of all tests")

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

## go/simtest (all 258 tests moved from JUnit to Go)
- date: 2026-12-30
- change: the 52 files of `Sim/src/test/java` (50 with tests, 2 helpers) became `go/simtest/*_test.go`, the Sim they use `go/sim`, their CSVs `go/simtest/testdata`; the Java
  files go. The robot classes under test aren't ported: they are translated from TeamCode's Java on every run. After the conversion the Go was changed by hand for speed:
  seeds of one test run at once (`atOnce`), log replays read only the channels they need, `TurretStickLeadReplay`'s globals are arguments, `WheelTuneEngineTest`'s wheels each have
  their own copy of the gains. No assert, seed, limit or printed line changed.
- why: edit -> verdict was gradle + a JVM; now it's one program. One source for the Sim instead of two.
- evidence, parity (reference: the Java suite on fdlibm math, `-XX:-UseLibmIntrinsic`): 258 of 258 the same verdict (251 pass, 6 skip,
  `FeedGateTest.waitingForTheDipPutsMoreBallsIn` fails in both with the same message) and the same stdout, with temp folder names masked and one line different:
  `ProjectileRobustnessTest.flightAllocationDoesNotGrowWithIntegrationSteps` prints allocated bytes, 752 in Java, 104 in Go.
- evidence, does it judge like Java: every test on broken robot code, and with other random seeds:

  | | mutants |
  |---|---|
  | valid (219 changed lines in 43 robot classes, 16 dirty statics) | 235 |
  | caught by both | 113 |
  | missed by both | 122 |
  | Java and Go differ | 1 (st07: caught by both, Java survives running out of memory, the Go process was ended) |
  | differed at first, fixed except st07 | 17 (15 of the dirty statics, which `atOnce` hid; st01; st07) |

  Six seed shifts: the same verdict and stdout in both on every test run. About 3,350 random Java programs: the same output.
- found, not changed: 9 tests that pass today fail with other seeds, in Java too. In all five listed shifts: `DriveCodeTest.noisySensingGetsASofterHoldThatStillWorks`,
  `WheelTuneEngineTest.aWheelWhoseBeltsCatchTunes`, `FlywheelIdentifierTest.madeUpWheels`. In some: `CodeInTheLoopTest.flywheelExpectsTheBall`,
  `WheelTuneEngineTest.theRealDraggingWheelTunes`, `FlywheelBurstTest.shtTunerDoesNoHarmOnTheRealWheel`, `FeedGateTest.anAutosShotGetsTheBallsOut`,
  `TurretTrimRecoveryTest.noLurchesAfterAStickySpell`, `TurretAutotuneTest.fromTheCurrentGains`.
- lost:
  - nothing runs the robot's Java on a JVM any more. A translator or `go/jrt` bug could hide one of ours; `go test ./translate ./jrt` compares them with real Java, but `bb cycle` doesn't
    run those.
  - `TurretTuningPullTest` and `FlywheelTuningPullTest` test the Sim's copy (`go/sim/simcode/tuning_analyzer.go`). The build now runs `go/internal/tools/tuningpull`, which only
    its own `go test` checks (against what the Java wrote).
  - a null array reads as an empty one (index error instead of NullPointerException, `.length` 0).
  - out of memory ends the whole process instead of failing one test. A static left dirty by one test shows less, because slow tests have their own process.
  - on a Mac the tests that open the profile DB can't run yet (no SQLite in the build there).
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/PhysicsTest.java
- date: 2026-12-30. change: file deleted, 11 tests -> `go/simtest/physics_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/PredictTest.java
- date: 2026-12-30. change: file deleted, 5 tests -> `go/simtest/predict_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/ProfileDbTest.java
- date: 2026-12-30. change: file deleted, 17 tests -> `go/simtest/profile_db_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/ProjectileRobustnessTest.java
- date: 2026-12-30. change: file deleted, 4 tests -> `go/simtest/projectile_robustness_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/AimProfileTest.java
- date: 2026-12-30. change: file deleted, 5 tests -> `go/simtest/aim_profile_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/CodeInTheLoopTest.java
- date: 2026-12-30. change: file deleted, 5 tests -> `go/simtest/code_in_the_loop_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/DriveCodeTest.java
- date: 2026-12-30. change: file deleted, 8 tests -> `go/simtest/drive_code_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FeedGateTest.java
- date: 2026-12-30. change: file deleted, 2 tests -> `go/simtest/feed_gate_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBursts.java
- date: 2026-12-30. change: file deleted, helper -> `go/simtest/flywheel_bursts_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelBurstTest.java
- date: 2026-12-30. change: file deleted, 7 tests -> `go/simtest/flywheel_burst_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelContactReplayTest.java
- date: 2026-12-30. change: file deleted, 1 test -> `go/simtest/flywheel_contact_replay_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelCountObserverTest.java
- date: 2026-12-30. change: file deleted, 4 tests -> `go/simtest/flywheel_count_observer_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelEncoderReplayTest.java
- date: 2026-12-30. change: file deleted, 2 tests -> `go/simtest/flywheel_encoder_replay_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelIdentifierTest.java
- date: 2026-12-30. change: file deleted, 10 tests -> `go/simtest/flywheel_identifier_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelSpeedReaderTest.java
- date: 2026-12-30. change: file deleted, 13 tests -> `go/simtest/flywheel_speed_reader_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelTuning.java
- date: 2026-12-30. change: file deleted, 2 tests -> `go/simtest/flywheel_tuning_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelTuningPullTest.java
- date: 2026-12-30. change: file deleted, 4 tests -> `go/simtest/flywheel_tuning_pull_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/FlywheelVelocityModelTest.java
- date: 2026-12-30. change: file deleted, 6 tests -> `go/simtest/flywheel_velocity_model_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/HandoffTest.java
- date: 2026-12-30. change: file deleted, 3 tests -> `go/simtest/handoff_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/HyperTuningTest.java
- date: 2026-12-30. change: file deleted, 13 tests -> `go/simtest/hyper_tuning_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/IntakeEncoderCheckTest.java
- date: 2026-12-30. change: file deleted, 2 tests -> `go/simtest/intake_encoder_check_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/LauncherCapabilityTest.java
- date: 2026-12-30. change: file deleted, 1 test -> `go/simtest/launcher_capability_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/LoadScheduleTest.java
- date: 2026-12-30. change: file deleted, 5 tests -> `go/simtest/load_schedule_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/MatchFixesTest.java
- date: 2026-12-30. change: file deleted, 6 tests -> `go/simtest/match_fixes_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/MatchLoadMeterTest.java
- date: 2026-12-30. change: file deleted, 8 tests -> `go/simtest/match_load_meter_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/PoseFilterTest.java
- date: 2026-12-30. change: file deleted, 6 tests -> `go/simtest/pose_filter_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/PoseOffsetTest.java
- date: 2026-12-30. change: file deleted, 2 tests -> `go/simtest/pose_offset_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/ShotSolverTest.java
- date: 2026-12-30. change: file deleted, 12 tests -> `go/simtest/shot_solver_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/ShotTableFitTest.java
- date: 2026-12-30. change: file deleted, 4 tests -> `go/simtest/shot_table_fit_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/ShotTuneEngineTest.java
- date: 2026-12-30. change: file deleted, 9 tests -> `go/simtest/shot_tune_engine_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/SimPlantSyncTest.java
- date: 2026-12-30. change: file deleted, 7 tests -> `go/simtest/sim_plant_sync_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretAbsoluteTest.java
- date: 2026-12-30. change: file deleted, 1 test -> `go/simtest/turret_absolute_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretAutotuneTest.java
- date: 2026-12-30. change: file deleted, 5 tests -> `go/simtest/turret_autotune_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretBatteryTest.java
- date: 2026-12-30. change: file deleted, 1 test -> `go/simtest/turret_battery_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretCalibrationTest.java
- date: 2026-12-30. change: file deleted, 6 tests -> `go/simtest/turret_calibration_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretControllerTest.java
- date: 2026-12-30. change: file deleted, 2 tests -> `go/simtest/turret_controller_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretJamReplayTest.java
- date: 2026-12-30. change: file deleted, 4 tests -> `go/simtest/turret_jam_replay_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretMovingFit.java
- date: 2026-12-30. change: file deleted, 1 test -> `go/simtest/turret_moving_fit_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretPlantFit.java
- date: 2026-12-30. change: file deleted, 1 test -> `go/simtest/turret_plant_fit_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretPlants.java
- date: 2026-12-30. change: file deleted, helper -> `go/simtest/turret_plants_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretRingingReplay.java
- date: 2026-12-30. change: file deleted, 2 tests -> `go/simtest/turret_ringing_replay_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretRouteTest.java
- date: 2026-12-30. change: file deleted, 3 tests -> `go/simtest/turret_route_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretStickLeadReplay.java
- date: 2026-12-30. change: file deleted, 1 test -> `go/simtest/turret_stick_lead_replay_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretStuckShortTest.java
- date: 2026-12-30. change: file deleted, 1 test -> `go/simtest/turret_stuck_short_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretTrimRecoveryTest.java
- date: 2026-12-30. change: file deleted, 1 test -> `go/simtest/turret_trim_recovery_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretTuning.java
- date: 2026-12-30. change: file deleted, 1 test -> `go/simtest/turret_tuning_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretTuningPullTest.java
- date: 2026-12-30. change: file deleted, 3 tests -> `go/simtest/turret_tuning_pull_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/TurretTurnStopTest.java
- date: 2026-12-30. change: file deleted, 3 tests -> `go/simtest/turret_turn_stop_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/WallFixTest.java
- date: 2026-12-30. change: file deleted, 5 tests -> `go/simtest/wall_fix_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/scenarios/WheelTuneEngineTest.java
- date: 2026-12-30. change: file deleted, 17 tests -> `go/simtest/wheel_tune_engine_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/UndeterminablesTest.java
- date: 2026-12-30. change: file deleted, 12 tests -> `go/simtest/undeterminables_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## Sim/src/test/java/org/athletech/sim/UtilTest.java
- date: 2026-12-30. change: file deleted, 4 tests -> `go/simtest/util_test.go`. why: the Sim and its tests are Go now. evidence: parity and mutants in the entry "go/simtest (all 258 tests ...)" above. lost: see there.
- approved: Pranav 2026-12-21 (standing approval)

## go/simtest/known-failures.txt::FeedGateTest.waitingForTheDipPutsMoreBallsIn@f3dcbdc7
- date: 2026-12-30
- change: the one test that has failed since 2026-12-29 is written down with its message. `bb cycle` and `bb test` stay red, but say "only the known failure" and exit 3 instead of 1.
- why: a red that is always there hid new ones: an agent couldn't tell the old failure from its own.
- evidence: fails with this message to the letter in Java (reference run on fdlibm math) and in Go. Exact match: when it passes, is skipped, is gone or says anything else (another number is enough), that's exit 1, and a new message needs its own entry (the key has its hash). `gotest/known_test.go`, `testguard` `TestKnownFailures`.
- lost: nothing: the test, its limits and its FAIL stay. The fix is still the wheel's drag (DEV_NOTES 2026-12-29 evening).
- approved: Pranav 2026-12-30 (standing approval)

## vision/tests/test_trust.py::test_a_wide_spread_is_the_shooters_unless_the_measuring_is_bad
- date: 2026-12-30
- change: a first burst whose heights lie 12 in apart was red (thrown away), now a yellow note when each ball's own error is under 1 in and
  the two ways of measuring the height agree. Red stays, and stays tested, when the measuring is bad.
- why: the check blamed the camera for the shooter's real spread and threw away good bursts.
- evidence: two rendered bursts whose balls were all within 0.4 in of the truth were rejected by it (FLIGHTS' report, 2026-12-30).
- lost: a camera error that moves both height measures the same way and only spreads the balls is no longer stopped here (the pose and distance checks remain).
- approved: Pranav 2026-12-21 (standing approval)

## go/simtest/code_in_the_loop_test.go::TestCodeInTheLoopTest_matchAimNeverRunsPastTheTravel
- date: 2026-12-30
- change: compared the largest angle either way with MAX + margin only; now each side with its own end + margin (`PastEndDeg`). `TurretScenario_matchSpin` gives the route the aim and the
  turret in aim degrees and turns its answer into encoder ticks, as `Shooter.update` does (it mixed the two frames, MISTAKES M20).
- why: red since the travel became -200..165: the swap in the sim only showed once the ends weren't where it had them, and MAX is the shorter end now.
- evidence: `matchAimUsesTheWholeTravel`, unchanged, passes with the same sim fix. Shooter.java, TurretTuning_replay do it this way.
- lost: nothing. Stricter: the old one let it run to 205 on the side that ended at -165.
- approved: Pranav 2026-12-21 (standing approval)

## vision/tests/test_cam.py (slow camera and 720p)
- date: 2026-12-30
- change: 15 pictures a second is now yellow instead of red (red under 12), and a camera that only gives 720p is accepted instead of refused.
- why: the first real run is at the field with nobody to repair a camera; a weaker picture that still measures is better than a stop. The page says that it is weaker, and the light test still has to find the balls before anything is shot.
- evidence: `camera.md`; the fallbacks are tested on simulated cameras only.
- lost: a camera that is slow or coarse no longer stops the program by itself.
- approved: Pranav 2026-12-21 (standing approval)

## vision/tests/test_tune.py (the moved-hood test)
- date: 2026-12-30
- change: the made shooter in it now has 0.75 deg of launch angle scatter instead of the world's measured spread (about 2 deg).
- why: the world got the scatter measured on 48 real balls (2.1 deg, other teams' robots). Behind that much scatter a 2 deg hood move mostly can't be seen by anybody, so the test asked for the impossible; it still proves that a steady shooter's moved hood is noticed.
- evidence: `vision/eval/tuner_rounds.md`, footage study 2026-12-30.
- lost: that a moved hood is noticed on a shooter that scatters a lot. It isn't, mostly; the S1 runs with the fault "hood" keep measuring what that costs (silent wrong stays under the limit).
- approved: Pranav 2026-12-21 (standing approval)

## go/simtest/wheel_tune_engine_test.go::WheelTuneEngineTest_Motor.Slip
- date: 2026-12-30
- change: the made robot's motors can count too many or too few of their turns from some moment on (`Slip`, `SlipFrom`), used by `WheelTuneFaultsTest`. 0 = as before, not a bit changes for the older tests.
- why: a belt that starts slipping or a cable that comes loose after the steps ended in PASS, and no test could show it.
- evidence: the older WheelTune tests print the same with and without it. `WheelTuneFaultsTest` failed on the engine of that morning (42 of 48 slips passed) and passes now.
- lost: nothing. Its limits: healthy catching wheels may fail 1 of 40 (398 of 400 passed before the change too); `reach` within 200 ticks/s = 1 V of drag, what the tuner lets it wander.
- approved: Pranav 2026-12-21 (standing approval)

## go/simtest: FixedBugTest in flywheel_fixes, hyper_fixes and shot_tune_fixes
- date: 2026-12-30
- change: new tests that set fields of the code: the flywheel's model (a wheel with free belts, the code knowing it, as after a tune), `Hub`, `CountStamps`, `TunedConstants.FLYWHEEL_AUTOTUNE` / `TURRET_AUTOTUNE`
  (a newer run was pulled) and `ShotTuneEngine.wheelTop` (what the engine sets itself). All put back afterwards.
- why: the bugs only show with a dead encoder and a late read, a new autotune, or a wheel too slow for the table.
- evidence: each failed on the code of that morning (kept wrong, 2410 of 1477 ticks/s, 5 of 100 sessions thrown away and 17 with a bad distance) and passes now.
- lost: nothing.
- approved: Pranav 2026-12-21 (standing approval)

## go/simtest: the turret's volts go out 19 ms after its angle is read (`turretSent`, turret_late_test.go)
- date: 2026-12-30
- change: every closed-loop turret test (autotune, battery, calibration, controller, ringing, stick lead, stuck short, trim recovery, tuning, turn-stop) gives the servos their volts 0.019 s after the encoder read, not at the
  same instant. No limit, seed or case changed.
- why: the robot does. Without it the Sim's turret was too quick and `TurretRingingReplay` couldn't make the old controller ring as in the log.
- evidence: HardwareMonitor events of 54 TeleOps, 293150 loops: 17.8 ms left, 19.6 right; `turret.p` worked back in 47 TeleOps gives the same loop (35 ms angle to angle). Harder, not easier: with TURRET_KP_SCALE 0.6 / predict 0.03
  `TurretTrimRecoveryTest` then fails (mean 1.57 deg, limit 1.5) and so does the hold in `TurretRingingReplay` (0.708 against 0.597 + 0.1); its first check, the old controller at least 3 deg past the goal, now passes (5.4, robot 4.2).
  Both are green with 0.7 / 0.033, which was chosen on logged turn-stops (evolution/turret.md T39), not on them.
- lost: nothing.
- approved: Pranav 2026-12-21 (standing approval)

## go/simtest/turret_calibration_test.go::TurretCalibrationTest.aSmallScaleErrorKeepsTuningOnTheMeasuredScale
- date: 2026-12-30
- change: now `marksAFewPercentOffKeepTuningOnTheGears`: it still must not stop for a rebuild and still reports what was measured (within 2%), but tunes on the gears' 44.444 instead of the marks' number. Added: 15% off is marked twice and stops.
  The person in this file marks what the screen asks for, so a second set if it asks (it knew only one).
- why: teeth and encoder make exactly 44.444. Marks by eye read 43.48, 44.67, 44.80 and 44.88, and the robot ran on 43.48 (meta of 20280612-043429): 5 deg off at 165.
- evidence: CAD teeth 18 / 72, datasheet 4000 counts; those four runs.
- lost: a turret whose real scale is 2-10% off the gears isn't followed any more. With whole teeth there is none.
- approved: Pranav 2026-12-21 (standing approval)

## go/simtest/drive_autotune_promise_test.go::TestDriveAutotunePromiseTest_itMeasuresTheTraction
- date: 2026-12-30
- change: the most acceleration is compared with the mean over 10-90 % of a full-power push on a drive without noise or delay (`hardestPush`), for all three axes, still within 20%. The old comparison (best single ms) stays for forward and left, and as an upper
  limit for the turn. Braking unchanged.
- why: in a turn the wheels slip 40 ms only, so the best ms (61 rad/s^2) isn't what the robot can hold.
- evidence: the robot's own 31.5 rad/s^2 over the first 0.1 s of 83 hard turns (evolution/robot.md D-sim); tuner 35, by the new yardstick within 20%.
- lost: that the turn's number is near its best ms. It never was on the robot.
- approved: Pranav 2026-12-21 (standing approval)

## go/internal/tools/tuningpull: analyze_test.go::TestCalibrationWithoutTheFrontMarkIsRefused, golden_test.go and testdata/java
- date: 2026-12-30
- change: the made calibration says 52 ticks/deg instead of 46 (golden: 52.0005), with the two expected lines to match.
- why: 46 is within 10% of the gears, so the pull keeps the gears' number now; the tests are about a calibration that does get written.
- evidence: `TestMarksByEyeKeepTheGearsTicks` (new) covers 43.5, 45.9, 46.5 and puts a wrong 23.7 back.
- lost: nothing.
- approved: Pranav 2026-12-21 (standing approval)

## go/internal/tools/robotlogcmd/testdata/summary.txt
- date: 2026-12-30
- change: turret error at 60-150 deg/s 12.5 -> 16.6 deg (p90 13.0 -> 17.4), one row moves between the bands, the last turn is left out of the overshoot (its log ends 0.6 s after it) and a line says so.
- why: a row's target is one loop older than its angle; overshoot counted swings and the next turn (median 8.4 deg for 805 turns, 1.1 where the aim stood).
- evidence: by hand: the made run turns at 120 deg/s with 34 ms loops, 4.1 deg more. LOGS.md "What one RobotLog row is".
- lost: that this file is the old Python's output to the letter; every other one still is.
- approved: Pranav 2026-12-21 (standing approval)

## go/simtest/code_in_the_loop_test.go::TestCodeInTheLoopTest_flywheelExpectsTheBall
- date: 2026-12-30
- change: the ball's mass x4.5 instead of x9, and a new check that the dip without the pre-kick is 100 +-20 ticks/s. "The pre-kick makes it smaller" is unchanged.
- why: the test says it plays the robot's real dip of ~100 ticks/s. Since the Sim's wheel, launcher and battery are the measured ones, x9 dipped 250, with the power at full: no pre-kick can add to that.
- evidence: logs 2028-05-15 (~100), `bb sim-vs-log` bursts of 06-11..16 (deepest dip median 80-100). Dips by mass: x3 64.4 -> 64.1, x3.6 78 -> 73, x4.5 98.8 -> 92.6, x6 137 -> 131, x7.5 189.4 -> 189.9, x9 248.7 -> 248.3 (without -> with; the test's own seed 247.7 -> 248.3).
- lost: that a pre-kick helps against dips over ~150. It doesn't, and the robot's aren't.
- approved: Pranav 2026-12-21 (standing approval)

## go/simtest/known-failures.txt::FeedGateTest.waitingForTheDipPutsMoreBallsIn@2e45c11a
- date: 2026-12-30
- change: the message of the one known failing test, as it reads since the Sim has the measured battery. The test, its limits and its FAIL are untouched.
- why: it still fails, in fewer places: before, "as measured" (26.3% misses against 30.2%, wants 0.7x); now that passes, and only "reopens 0.30 s" and "10 V" of the 11 worlds don't.
- evidence: three full runs on 2026-12-30 (16:48, 17:20, 17:25), the same message to the letter. In both the waiting gate misses less (18.3 / 18.8, 61.6 / 63.9 %) but gets 0.7 / 0.6 points fewer of the asked balls in.
- lost: nothing. The gate is the flywheel's (Systems/Flywheel): waiting costs a ball now and then when they come late or the battery is low.
- approved: Pranav 2026-12-21 (standing approval)

## vision/tests/test_hive.py::Hive.test_the_whole_swing_and_no_witness_is_overruled
- date: 2026-12-30
- change: "only the new fit says it moved, the picture is unchanged -> refused" became two checks: a NEW picture that stands (slide < .05 in, likeness >= .95, own pixels >= .9) outvotes the fit and the stored pose is kept with a note; the same fit still refuses when any of the three is worse, or when the camera repeats its picture. The swing part (every 4 deg, both rooms) is unchanged.
- why: in dim, grainy rooms the fit alone wobbles over the .30 in limit while nothing moves; three healthy recorded bursts were thrown away (garage-own-none-13 ids 3 and 4: .312, .311; garage-own-none-1 id 6: .325). The lead of the Shot Cam work allowed it.
- evidence: 24 rendered swings, a frame every 2 deg: all refused from 2 deg on, there likeness is .80 and own pixels .68 at most. 16 renders in normal, dim, warm and glare: .5 deg (.22 in at the opening) kept, 1 and 1.5 deg refused in all. New `test_a_slow_creep_adds_up`.
- lost: that the fit alone can refuse. A movement that leaves the picture within all three limits is no longer noticed.
- approved: Pranav 2026-12-21 (standing approval)

## go/simtest/turret_tuning_pull_test.go (all three) and go/internal/tools/tuningpull: analyze_test.go, golden_test.go
- date: 2026-12-30
- change: the made TunedConstants these tests start from has no turret run in it (TURRET_AUTOTUNE / TURRET_CALIBRATION empty). What they expect is unchanged.
- why: they started from today's constants (run 20280612-044637) and pulled made runs of May. The build no longer puts an older run over a newer one that isn't on this computer.
- evidence: older_test.go, new: 7 of its tests fail on the old pull, and on the real logs the old pull replaced the turret run in the code with 20280610-205838 when the newer ones were missing.
- lost: nothing. That an older run is refused has its own test.
- approved: Pranav 2026-12-21 (standing approval)

## go/internal/tools/tuningpull/pull_test.go
- date: 2026-12-30
- change: the made robot also answers md5sum, and a result saved again with the same length must be pulled again. The old checks are as they were.
- why: Shot Cam's page saves the next table over the last one, often to the byte as long: it was never pulled.
- evidence: fails on the old pull.
- lost: nothing.
- approved: Pranav 2026-12-21 (standing approval)

## go/internal/tools/shotvideo/testdata/golden.json: the four fit steps
- date: 2026-12-30
- change: their expected text and files are bb's own now, not the Python's. Every other step still is the Python's.
- why: the Python (and bb) moved the whole table for balls at 46-51 in, and worked it out on a cubic; the robot runs degree 6, up to 49 ticks/s apart at 33 in.
- evidence: table_test.go: of made sessions on right tables 7 of 10 scored worse after the old fit, 0 of 7 after the new; tables that scored under 70%: 6 of 6 better. go/simtest/table_curve_test.go holds the curve to the robot's class.
- lost: parity with the Python for that command.
- approved: Pranav 2026-12-21 (standing approval)

## go/internal/tools/tuneloop/tuneloop_test.go, testdata/loop/in/logs/ShooterHyperTuning/20280601-100005/format.txt
- date: 2026-12-30
- change: the made session is dated 20280630-100000 instead of 20280515-002941, and the other one says format 5. Expected gains unchanged.
- why: gains of a session older than the Autotuner run in the code, or from before format 5, aren't applied any more.
- evidence: stale_test.go, new: 9 cases, all fail on the old tune loop.
- lost: nothing.
- approved: Pranav 2026-12-21 (standing approval)

## go/internal/evolve/pool_test.go::TestStopAndResume
- date: 2026-12-30
- change: the run is stopped after its 3rd, 5th, 7th... line of output instead of after fixed times. "Stopped at least 3 times" and "ends with what an undisturbed run says" are unchanged.
- why: a whole run takes 0.7 s on a fast PC, so the clock came after the end and it counted too few stops.
- evidence: passes with the PC idle and busy. It showed a real fault too, fixed in cmd.go: a run that finished just as Ctrl-C came said it was stopped.
- lost: nothing.
- approved: Pranav 2026-12-21 (standing approval)

## go/internal/tools/flywheelfit/parity_test.go
- date: 2026-12-30
- change: TestMain sets everyRow, so the comparison with the Python goes on using every row of the log. No expected number changed.
- why: the Python fitted the Autotuner's one-motor stage and the minutes with the wheel standing still. bb leaves both out now; the arithmetic is still held to the Python's.
- evidence: tuner_run_test.go, new, on the real run 20280629-185134: rms 117 -> 25, accel 120 (the Autotuner found 127) instead of 106. Both tests fail on the old code.
- lost: nothing; the rows left out have their own test.
- approved: Pranav 2026-12-21 (standing approval)

## go/simtest/turret_chain_test.go::TestTurretChainTest_theLoadedTurretStaysOffTheChain
- date: 2026-12-30
- change: the controller gets the load's fence (`AimProfile.fence`, as `MatchLoad` does now), and the worlds grew from 64 runs to 900: 20 seeds instead of 8, 20 ms loops too, a half-speed turret too, and the long loops it left out (none, as many as the logs have, 25 times that). Both limits (165 deg, over 100 deg) are unchanged.
- why: it passed by luck of its seeds: a span of 115 instead of 120 reached 175 deg, and the plant's corrected delay (0.057 s) took seed 7 to 168.
- evidence: without the fence 9000 runs reach 170-190 deg; with it 149 at most in the 900 (20 seeds). evolution/turret.md T43.
- lost: nothing. The comment "in one of those no swing is short enough" is no longer true.
- approved: Pranav 2026-12-21 (standing approval)

## go/simtest/turret_late_test.go and go/sim/simcode/turret_scenario.go: when the volts get to the turret
- date: 2026-12-30
- change: the 0.019 s from the encoder read to the servos comes out of the plant file (`turret.readToSend`) instead of a constant in the test, and the Sim's own turret scenarios have it now too. `turret.deadTime` 0.048 -> 0.057, `turret.startDelay` stays 0.09.
- why: the scenarios sent the volts at the read, a loop part too soon; 0.048 was counted from log rows that mix two loops.
- evidence: 59 fit runs, 28 held-out runs, two signals each (the plant file's own line, evolution/turret.md T40). It makes every turret test harder; the one that failed at first was theLoadedTurretStaysOffTheChain (above), fixed in the robot's code.
- lost: nothing.
- approved: Pranav 2026-12-21 (standing approval)
