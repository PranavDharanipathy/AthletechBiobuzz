# Code notes

The reasoning that used to sit in code comments, by file (`TeamCode/src/main/java/org/firstinspires/ftc/teamcode/`).
Code keeps a comment only when a person working on the robot would otherwise get it wrong (AGENTS.md, code style). Line numbers are
from when the note was moved (2026-12-05) and drift as the code changes.

## `Autonomous/AutoSubsystems/Drive.java`

- line 91: for touching things (the FLOWER with the dropdown): ends at the end, when it stops moving (it touched), or at maxSeconds, never a fault; then holds where it really is, so it doesn't keep pushing into what it touched
- line 106: ignore the start, it has to get going first

## `Constants/Autos/BlueParkConstants.java`

- line 8: back on the wall: sudoxE drive center is 7.62 in from its back (CAD)

## `Constants/Autos/BluePreloadParkConstants.java`

- line 8: the 2 Tip Garden start: in line with the upward CELL, so this one tips it too
- line 11: back on the wall: sudoxE drive center is 7.62 in from its back (CAD)
- line 23: blocker stays open this long after the intake stops, then closes, then it drives

## `Constants/Autos/BlueTwoTipGardenConstants.java`

- line 10: back on the wall: sudoxE drive center is 7.62 in from its back (CAD)
- line 12: both FLOWERS on our half. At each: stop at the stage (far enough out that the dropdown swinging down, 13.77 in ahead of the drive center mid-swing, misses the FLOWER), drop it, creep in until its roller (12.19 in ahead when down) touches, take the POLLEN, back out to the stage, raise it Blue Alliance FLOWER (blue wall, face x 137.7, y 94.75): stage 137.7 - 13.77 - 2.9 (it grazed the FLOWER with 1.9), touch 137.7 - 12.19 + 3.5; y 93.75: it sat too far right from the drivers' side (-y is their left)
- line 20: tip 2 is shot at this FLOWER: dropdown down at the stage, in to the shot pose (closer to the FLOWER, farther from the goal) to shoot what the alliance FLOWER gave, then sitting in it every ball as it comes in Audience-Side FLOWER (audience wall, face y 3.8, x 94.475): stage 3.8 + 13.77 + 1.9, touch 3.8 + 12.19 - 5.5, shot 3.8 + 12.19 + 1 (roller 1 in short of the face, dropdown already down); x 94.475 - 2: the FLOWER 2 in left of the robot's center
- line 31: slow enough that touching the FLOWER can't hurt the dropdown; the touch ends when it's stopped this long
- line 34: sitting in the side FLOWER, blocker open and intake on: long enough for balls that bounce off the walls to roll in and go out
- line 44: blocker stays open this long after the intake stops, then closes, then it drives

## `Constants/Autos/RedParkConstants.java`

- line 8: back on the wall: sudoxE drive center is 7.62 in from its back (CAD)

## `Constants/Autos/RedPreloadParkConstants.java`

- line 8: the 2 Tip Garden start: in line with the upward CELL, so this one tips it too
- line 11: back on the wall: sudoxE drive center is 7.62 in from its back (CAD)
- line 23: blocker stays open this long after the intake stops, then closes, then it drives

## `Constants/Autos/RedTwoTipGardenConstants.java`

- line 10: back on the wall: sudoxE drive center is 7.62 in from its back (CAD)
- line 12: both FLOWERS on our half. At each: stop at the stage (far enough out that the dropdown swinging down, 13.77 in ahead of the drive center mid-swing, misses the FLOWER), drop it, creep in until its roller (12.19 in ahead when down) touches, take the POLLEN, back out to the stage, raise it Red Alliance FLOWER (red wall, face x 3.8, y 47): stage 3.8 + 13.77 + 2.9 (it grazed the FLOWER with 1.9), touch 3.8 + 12.19 - 3.5; y 48: it sat too far right from the drivers' side (+y is their left)
- line 20: tip 2 is shot at this FLOWER: dropdown down at the stage, in to the shot pose (closer to the FLOWER, farther from the goal) to shoot what the alliance FLOWER gave, then sitting in it every ball as it comes in Scoring-Side FLOWER (far wall, face y 137.7, x 46.75): stage 137.7 - 13.77 - 1.9, touch 137.7 - 12.19 + 5.5, shot 137.7 - 12.19 - 1 (roller 1 in short of the face, dropdown already down); x 46.75 + 2: the FLOWER 2 in left of the robot's center
- line 31: slow enough that touching the FLOWER can't hurt the dropdown; the touch ends when it's stopped this long
- line 34: sitting in the side FLOWER, blocker open and intake on: long enough for balls that bounce off the walls to roll in and go out
- line 44: blocker stays open this long after the intake stops, then closes, then it drives

## `Constants/DrivetrainConstants.java`

- line 73: autos: a path whose end it can't reach exactly (pushed into a wall or POLLEN) still counts as there once it's this close and has stopped this long; before, it sat until the path timeout faulted and the whole auto stopped

## `Constants/FieldConstants.java`

- line 13: sudoxE CAD, from the drive center: frame front 10.23 (dropdown up), back 7.62, sides 8.07
- line 17: aim at the top middle of the opening's rectangle (7.61 in up the face, under the roof), not its middle: 0.3 in toward the pivot

## `Constants/FlywheelConstants.java`

- line 12: motor turns per wheel turn: 20T motor pulley -> 40T on the wheel (sudoxE CAD). Speeds stay in motor ticks/s (the encoder is on a motor)
- line 19: kp close 0.072 -> 0.09, kd 0.0003 -> 0.00027 (2026-11-14, Sim on the 2028-05-15 logs' balls: FlywheelTuning)
- line 40: control on FlywheelObserver's speed (volts sent + the hub's reading carried over its lag) instead of the filtered one: the filter lags and runs past the end of a recovery, and the hub can't brake the wheel back down (2028-05-15: +30..+55 for ~0.4 s after balls)
- line 43: cut the power and it only coasts down (~100 ticks/s^2): the most the model lets it slow, in volts' worth
- line 45: the hub's speed is a 50 ms average read a bit later; gain: how much of each surprise goes into the speed, load gain into the load
- line 47: a reading this far under the model while a ball can hit = a ball (all of it goes into the speed); balls past the blocker hit up to CONTACT_AFTER_CLOSE after it shuts
- line 51: FeedGate: holds a ball back when the wheel won't be inside the shot's window when that ball gets there. Off in the match TeleOps until an SHT run backs it (the Shooter Hyper Tuner turns it on): the old ShotGate stuttered the autos (2026-11-07)
- line 55: the window: CellGeometry's (drag-free, aim at the top middle of the rectangle) x WINDOW_SCALE, kept in MIN..MAX; DEFAULT when the model has no way in from there. SCALE is exit gain: 0.3-1 all fit the 2028-05-15 video, 0.6 until the SHT probes say
- line 61: a push just before each ball should hit, from when the blocker opened (logs 2028-05-10..12: first ball 0.24 s after the trigger, then one every 0.34 s, medians of 131 bursts); the times are learned from every contact, the SHT tuner tunes the push Flywheel: while feeding, aim this share of the shot's fast-side window over the target (0 = off). Balls come ~0.17 s apart (2028-05-15 logs), so every one after the first hits slow, but with the table's own error in, the Sim says it only trades first balls long for later ones short (14.7% out at 0, 16.1% at 0.3). The SHT tries it (burst_lift)
- line 67: Flywheel: one continuous shot. While balls flow, push this share of what they take on average (learned drop / learned gap, ~2.5 V at 70 ticks/s every 0.17 s), from LEAD before the first ball is due until they stop coming (0 = off). Sim on the logs' balls: it centers later balls (-15 -> -1 at 0.75) but the gaps (0.08-0.25 s) and drops (40-180) scatter them, so misses don't fall (14.7% at 0, 15.0% at 0.5, 17.1% at 0.75). The SHT tries it (burst_feed)

## `Constants/ShooterConstants.java`

- line 21: encoder on the 18T pinion's shaft, 18T -> 72T turret gear = 4:1 (sudoxE CAD), TurretConstants.TURRET_ENCODER_TICKS_PER_REV a turn
- line 26: turret axis ahead (+) / behind (-) the drive center, inches (sudoxE CAD: 0.33 behind, centered left/right)
- line 42: 48.58 on the old bot; sudoxE's flywheel axle is 0.94 in higher (10.24 in, CAD)

## `Constants/TurretConstants.java`

- line 11: enables/disables turret
- line 21: off: both turret servos are on hub servo ports, a regulated supply, so dividing by the battery pushed ~10-20% harder late in a match
- line 28: measured by the Turret Autotuner
- line 40: holding near a still aim: short timed pushes, their length learned from where each one lands (real logs 2028-05-12: 50-100 ms at 2.3 V moved it ~0.7 deg; pushing till it's seen moving threw it ~10 deg)
- line 46: that many pushes in a row without one count = dead encoder (pushes never stay over the cutoff for long)
- line 48: friction learned in the match from the pulses (full-length push that didn't move: up, shortest that overshot: down)
- line 51: breakaway push while the encoder says it's still: there's no velocity loop to wind up and break it free
- line 61: sudoxE: ELC Encoder V2 in analog mode on an analog port ("turretEncoder"), on the 18T shaft (4 turns a turret turn). Unwrapped into TICKS_PER_REV counts a turn so ShooterConstants.TURRET_TICKS_PER_DEGREE and the tuned gains stay in ticks. false = quadrature on a motor port
- line 64: its quadrature CPR, so both modes count the same datasheet: 0-3.3 V over one encoder turn, 0 at the notch; deadband: ticks of analog noise ignored (~1.2 ticks a mV)
- line 67: encoder volts with the turret exactly straight back (read "Turret encoder" at INIT). The encoder turns 4x the turret, so its reading repeats every 90 deg: at INIT the turret is taken at the angle that reads this and is nearest the auto's handoff, or straight back, so it only has to start within 45 deg of straight back. Below 0 = not measured: home is wherever it points at INIT
- line 75: dead encoder: pushing this much over breakaway with no count; a turret 40% stickier than tuned would trip it too
- line 79: push cap until the encoder has counted once this OpMode, so an unplugged one can't spin it far before the cutoff

## `Systems/AthletechRobot.java`

- line 161: shoots where the robot already is (it stays held there), feeding for seconds: every ball the intake takes in goes straight out
- line 194: intake stops after the feed, the blocker stays open a moment so the last ball clears, then shuts before it drives off

## `Systems/Flywheel/CellGeometry.java`

- line 3: tools/field_geometry.py in Java (docs/FIELD.md): the CELL's pentagon opening leaning back 30 deg, a drag-free ball at the launch angle, and how much slower / faster than the speed that hits the aim point still goes in from where the turret is
- line 11: lo = 1 - slow, hi = 1 + fast, as ratios of aimSpeed (in/s); NaN = no way in from here
- line 20: goal = the aim point (FieldConstants); close CELLs open toward +y, far ones toward -y
- line 63: where the ball first crosses the opening's plane coming from the front, clear of every edge by its radius
- line 68: the later root: from low down the arc first rises out through the face's plane below the CELL, then comes back in

## `Systems/Flywheel/FeedGate.java`

- line 3: holds a ball back when the wheel won't be inside this shot's window by the time that ball reaches it. Balls closer than `commit` to the wheel are already past the blocker: they'll hit no matter what, so the prediction takes their speed off first. Open: it judges the first ball it can still stop; shut: one let go now, firstContact later
- line 9: the wheel's speed `seconds` from now, with a ball hitting at each of the first `balls` of `hits` (seconds from now)
- line 13: early: balls come up to this much sooner than expected, judge them then (a recovering wheel is slower earlier); margins keep clear of the window's edges, more to let one go than to keep going
- line 16: a trigger press at least this long that got no ball out (the blocker never stayed open long enough to send one)
- line 18: the first ball of an opening only counts as past the blocker this long after `commit` says so: shutting for the next ball while the first one isn't really through stops both, and a gate that does that every time never lets a ball out
- line 30: nextContact: when the next ball is due while open (NaN = unknown)
- line 79: the balls already through still land

## `Systems/Flywheel/Flywheel.java`

- line 26: second motor on the same wheel (sudoxE), encoder stays on the first; null on one-motor setups and in the Sim
- line 67: always runs (ball contacts and logs come from it); the controller uses it instead of the filtered speed when on
- line 70: this shot's window, ticks/s under / over the target that still go in (Shooter, from CellGeometry)
- line 125: while feeding it aims this share of the shot's fast-side window over the target: balls come ~0.17 s apart (2028-05-15 logs), faster than it can see a ball and win the speed back, so every ball after the first hits it slow
- line 128: one continuous shot: this share of what the balls take on average (learned drop / learned gap) pushed from lead before the first ball until they stop coming
- line 241: balls already past the blocker still hit after it closes
- line 300: reopened with balls still on the way (the feed gate): the first ball to hit isn't one this opening sent
- line 316: the observer dates a ball best; the filtered drop also fires on recovery wobble, so it's only for when the observer is off. One dip spans a few loops: a new ball only after 80 ms
- line 333: balls come faster than it can see one and catch up (~60-85 ms), so it carries them instead
- line 405: the encoder's filtered speed, whichever one the controller uses
- line 414: speed `seconds` from now if the controller does its job and balls hit at the first `balls` of `hits`, for the feed gate

## `Systems/Flywheel/FlywheelObserver.java`

- line 5: the wheel's speed now, from the volts sent and the hub's reading. The hub's speed is a 50 ms average read a bit later, so it's the speed about `lag` ago; the model carries it to now. The hub can't brake the wheel: with the power cut it only coasts down (~100 ticks/s^2, 2028-05-15 logs), so the model never slows it faster than coastVolts' worth
- line 12: the reading that shows a ball is a 50 ms average, so the ball hit about this much before the time it stands for
- line 14: how much speed a ball takes, learned from every contact: what the model couldn't explain in the contactWindow after it
- line 16: predictions speed it back up this much slower than the model: at full power the battery sags more than the reading shows
- line 39: what the motor gets from now to the next update
- line 48: feeding: a ball can hit now (blocker open, or just closed with balls still on the way)
- line 68: a ball takes speed at once: all of it is speed, none of it load
- line 80: the rest of a ball isn't load either
- line 90: model badly off (encoder unplugged, a jam): start over from the reading
- line 114: speed after `seconds` if the controller (kp on the speed, feedforward, capped at maxVolts) does its job and a ball takes ballDrop at each of the first `balls` times in `hits` (seconds from now)
- line 154: the estimate at time t, between stored updates

## `Systems/Flywheel/FlywheelVelocityModel.java`

- line 35: bit compare so NaN doesn't look changed

## `Systems/Intake/Intake.java`

- line 108: down only while gamepad 1 left bumper is held

## `Systems/Shooter.java`

- line 99: added to the table's speed (the SHT's probes)
- line 101: a live tuner's TURRET_RATE_FEEDFORWARD_SCALE, NaN = the constant
- line 126: flywheel always on from START
- line 210: keep cuz wrap around can overshoot and take a long time to settle so use its log to see how we can improve tuning
- line 235: how far under / over the target still goes in from here, for the feed gate and the logs

## `Systems/Turret/TurretBase.java`

- line 120: true: its angle came from the analog encoder's reading, not from where it pointed at INIT
- line 125: NaN without an analog encoder
- line 130: the INIT line: angle from home, volts, and where the angle came from
- line 157: runs right after the constants every loop, so a live tuner's values stick

## `Systems/Turret/TurretController.java`

- line 23: learned in the match from the pulses: battery, servo supply and friction drift; kept across reset()
- line 100: small error, still aim: timed pushes shorter than the ~110 ms it takes to see motion, so a correction can't throw it far past only once slowed down: coming in fast, the normal loop brakes it
- line 122: never toward an end faster than it can still coast to a stop before it
- line 131: once on target, no friction push until it's off by the release band: re-kicking every small drift is the shake
- line 136: moving push shrinks with the asked speed, so a small correction can't run on friction push alone when friction is lower than thought
- line 148: the normal loop's last push hasn't shown yet
- line 157: learn the push length from where the last one landed

## `Systems/Turret/TurretRoute.java`

- line 52: the aim's turn nearest the turret is within 180 of it; if that's past an end the next turn in is the closest legal one

## `TeleOp/TeleOpBaseOpMode.java`

- line 95: keeps the turret reading live at INIT, so turning it by hand shows the encoder works

## `TeleOp/TemporalLogRedTeleOp.java`

- line 29: open before hardware so INIT's writes are in
- line 58: same instant in both logs: lines this log up with the robot log, and through it with a video (tools/shot_video.py link)

## `Tuners/FlywheelInterpolationTuner.java`

- line 123: turret to the CELL, the number the match's flywheel lookup uses

## `Tuners/FlywheelTuner.java`

- line 77: before any hardware

## `Tuners/FlywheelVoltageFilterTuner.java`

- line 41: before any hardware

## `Tuners/GeneralVeloMotorTuner.java`

- line 38: before any hardware

## `Tuners/ShooterHyperTuning/HyperTune.java`

- line 204: a trigger press the feed gate let no ball out of scores as a burst at the window's edge, or a value it won't feed is never judged
- line 370: bit 1: doneBallRow is new, bit 2: burstRow is

## `Tuners/ShooterHyperTuning/OnlineTuner.java`

- line 32: paired: a trial alternates the new value and the old one sample by sample (ABBA) and judges the differences, so a battery running down or a motor warming up over the session can't make a change look better or worse (2028-05-15: the baseline drifted 9.1 -> 11.3 while 6 changes were kept)
- line 39: cost spread / cost, squared, learned from every trial (one trial's few samples alone can't say)
- line 72: what to run now: the knob on trial reads its old value on the old half of a pair
- line 101: how many samples depends on the noise: stop once it's clearly better or clearly not, else keep measuring up to the max
- line 140: nothing on trial yet: that sample ran the old values, start the first trial
- line 145: ABBA: new-old, old-new, new-old, ...
- line 166: a few pairs can look quiet by luck: never trust less spread than the noise learned so far

## `Tuners/TurretAutotuneEngine.java`

- line 12: no hardware: the OpMode feeds it the turret position (ticks from home) and sends out its volts, the sim does the same
- line 21: step moves tune these, then the match course tunes the hold and tracking ones
- line 26: trial moves, deg from home; each target is held SEGMENT s
- line 33: each kick that shows no count is retried longer; any real count (MOVED_DEGREES) passes
- line 84: callers may pass only the step-move knobs: the rest start from TurretConstants
- line 112: the servos ignore commands for ~1.1 s after START
- line 158: away from the side it's on, so it stays near home
- line 169: short push each way first: no counts after every try, or counts the wrong way, faults before anything long runs
- line 181: retries alternate, so a dead encoder can't carry it far one way
- line 253: crawl to the far side so the hold has room to reach its speed
- line 362: trials must compare the knobs, not a friction guess that drifted
- line 409: the match course, deg from home: {seconds, kind, from, to}. kind 0 settle (not scored), 1 hold, 2 linear, 3 quadratic, 4 cubic, 5 wobble (sine round "from", amplitude "to"), 6 slow drift with aim jitter; the holds include no move at all and 0.5-2 deg nudges
- line 509: lower is better; holding counts most, shake is what this is for
- line 531: lower is better: settle time, overshoot past 0.5 deg, final error, holding jitter and volt flips (shake), stalls
- line 589: true when this phase is over: done, or the match course starts
- line 635: B once the step moves are done: keep what's tuned so far instead of throwing it all away

## `Tuners/TurretAutotuner.java`

- line 97: B after the step moves keeps what's tuned; before that, nothing is used

## `Tuners/TurretManualTuner.java`

- line 47: before any hardware

## `Tuners/pedro/procedures/ForesightTuner.java`

- line 709: < 2 samples gives NaN slope

## `Tuners/pedro/procedures/PinpointTuner.java`

- line 146: after Stop the Pinpoint reports x = 0, keep the last reading
- line 195: after Stop the Pinpoint reports y = 0, keep the last reading

## `Utility/AnalogEncoder.java`

- line 5: absolute encoder on an analog port (volts = shaft angle), unwrapped into a continuous count so it drops in for a quadrature Encoder
- line 25: 0..1 of a shaft turn
- line 48: sets the count from the absolute reading: the count that reads like this (home reads homeVolts) nearest the hint, since the reading repeats every encoder turn
- line 71: analog noise would look like counts to the dead-encoder check and the pulse hold

## `Utility/Monitoring/MonitorStore.java`

- line 379: noinspection ResultOfMethodCallIgnored
- line 506: noinspection ResultOfMethodCallIgnored

## `Utility/Monitoring/MonitorWebServer.java`

- line 244: %XX and + in a query string, UTF-8

## `Utility/TickRateChecker.java`

- line 5: tick() once per loop; telemetry is only sent ~4 times a second, so read what the loop measured

## `Utility/opmodes/LimelightLab.java`

- line 200: the SDK doesn't expose the Limelight's address
