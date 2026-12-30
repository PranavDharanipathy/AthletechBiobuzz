# WIPTEST_REVIEW.md

Mechanism changes that left WIPTest as it was, and why (CONTEXT.md duty 1; context_check reads this).

## 9a09bcb361a6
- 2026-12-10
- files: AthletechRobot.java, BallFlight.java, Blocker.java, CellGeometry.java, DeviceConstants.java, FLYWHEEL.md, Flywheel.java, FlywheelConstants.java, FlywheelObserver.java, FlywheelPIDVSCoefficients.java, INTAKE.md, Intake.java, IntakeConstants.java, MatchLoadConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, TURRET.md, TunedConstants.java, TurretBase.java, TurretConstants.java, TurretController.java, TurretSafety.java
- why WIPTest still matches: WIPTest drives every mechanism through the same subsystems these changes live in (Shooter for aim and forward home, TurretBase/TurretSafety for the stall cutoff, Flywheel/FlywheelConstants for the adopted 3-wheel tuning and ball drop), so each change reaches WIPTest with no edit; checked 2026-12-10.

## 5e2018816976
- 2026-12-10
- files: AthletechRobot.java, BallFlight.java, Blocker.java, CellGeometry.java, DeviceConstants.java, FLYWHEEL.md, Flywheel.java, FlywheelConstants.java, FlywheelObserver.java, FlywheelPIDVSCoefficients.java, INTAKE.md, Intake.java, IntakeConstants.java, MatchLoadConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, TURRET.md, TunedConstants.java, TurretBase.java, TurretConstants.java, TurretController.java, TurretSafety.java
- why WIPTest still matches: Re-arm lives in Shooter.update (gamepad 1 Y when the turret is cut off) and TurretBase/TurretSafety, which WIPTest runs as-is; WIPTest's own Turret telemetry line was updated this round to say Y re-arms. Nothing else WIPTest drives changed.

## b404bb4bb583
- 2026-12-10
- files: AthletechRobot.java, BallFlight.java, Blocker.java, CellGeometry.java, DeviceConstants.java, FLYWHEEL.md, Flywheel.java, FlywheelConstants.java, FlywheelObserver.java, FlywheelPIDVSCoefficients.java, INTAKE.md, Intake.java, IntakeConstants.java, MatchLoadConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, TURRET.md, TunedConstants.java, TurretBase.java, TurretConstants.java, TurretController.java, TurretSafety.java
- why WIPTest still matches: Only TunedConstants.TURRET_AIM_DIRECTION changed (+1 to -1) for driving; WIPTest aims through the match Shooter, which reads it via ShooterConstants, so WIPTest gets the fix with no edit. The CALIBRATE change is Turret Autotuner only.

## 3d091d06a639
- 2026-12-10
- files: AthletechRobot.java, BallFlight.java, Blocker.java, CellGeometry.java, DeviceConstants.java, FLYWHEEL.md, Flywheel.java, FlywheelConstants.java, FlywheelObserver.java, FlywheelPIDVSCoefficients.java, INTAKE.md, Intake.java, IntakeConstants.java, IntakeEncoderCheck.java, IntakeMotor.java, MatchLoadConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, TURRET.md, TunedConstants.java, TurretBase.java, TurretConstants.java, TurretController.java, TurretSafety.java
- why WIPTest still matches: WIPTest now calls intake.update() after setPower so the intake encoder is read and logged (it logged 0 before). IntakeMotor gained a dead-encoder fallback that WIPTest doesn't use (it drives setPower). Turret aim -1 installed. Everything else unchanged; controls same.

## 8a61b861d692
- 2026-12-11
- files: AthletechRobot.java, BallFlight.java, Blocker.java, CellGeometry.java, DeviceConstants.java, FLYWHEEL.md, Flywheel.java, FlywheelConstants.java, FlywheelEncoderCheck.java, FlywheelObserver.java, FlywheelPIDVSCoefficients.java, INTAKE.md, Intake.java, IntakeConstants.java, IntakeEncoderCheck.java, IntakeMotor.java, MatchLoadConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, TURRET.md, TunedConstants.java, TurretBase.java, TurretConstants.java, TurretController.java, TurretSafety.java
- why WIPTest still matches: WIPTest code unchanged except a Driver Station line when the flywheel encoder dies. Mechanism code changed under it: Flywheel gets a dead-encoder guard (feedforward only, FlywheelEncoderCheck), TurretController leads the aim-rate feedforward by 0.12 s (TURRET_FEED_LEAD_SECONDS) — both run in WIPTest through Flywheel/Shooter as in the match, controls unchanged.

## 29ec0d065175
- 2026-12-11
- files: AthletechRobot.java, BallFlight.java, Blocker.java, CellGeometry.java, DeviceConstants.java, FLYWHEEL.md, Flywheel.java, FlywheelConstants.java, FlywheelEncoderCheck.java, FlywheelObserver.java, FlywheelPIDVSCoefficients.java, INTAKE.md, Intake.java, IntakeConstants.java, IntakeEncoderCheck.java, IntakeMotor.java, MatchLoadConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, TURRET.md, TunedConstants.java, TurretBase.java, TurretConstants.java, TurretController.java, TurretSafety.java
- why WIPTest still matches: Same review as 8a61b861d692 plus doc text in FLYWHEEL.md (FlywheelEncoderCheck described). WIPTest controls and devices unchanged; flywheel guard and turret feedforward lead run inside Flywheel/Shooter as in the match.

## ab8b6a344597
- 2026-12-11
- files: AthletechRobot.java, BallFlight.java, Blocker.java, CellGeometry.java, DeviceConstants.java, DrivetrainConstants.java, FLYWHEEL.md, Flywheel.java, FlywheelConstants.java, FlywheelEncoderCheck.java, FlywheelObserver.java, FlywheelPIDVSCoefficients.java, INTAKE.md, Intake.java, IntakeConstants.java, IntakeEncoderCheck.java, IntakeMotor.java, MatchLoadConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, TURRET.md, TunedConstants.java, TurretBase.java, TurretConstants.java, TurretController.java, TurretSafety.java
- why WIPTest still matches: DrivetrainConstants: Pinpoint strafe pod direction REVERSED (logs: turns read 13.1 in/rad sideways). WIPTest builds its follower from DrivetrainConstants.createFollower, so it gets the fix with no WIPTest change; controls unchanged.

## 72f2850baf19
- 2026-12-11
- files: AthletechRobot.java, BallFlight.java, Blocker.java, CellGeometry.java, DeviceConstants.java, DrivetrainConstants.java, FLYWHEEL.md, FieldConstants.java, Flywheel.java, FlywheelConstants.java, FlywheelEncoderCheck.java, FlywheelObserver.java, FlywheelPIDVSCoefficients.java, INTAKE.md, Intake.java, IntakeConstants.java, IntakeEncoderCheck.java, IntakeMotor.java, MatchLoadConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, TURRET.md, TunedConstants.java, TurretBase.java, TurretConstants.java, TurretController.java, TurretSafety.java
- why WIPTest still matches: WIPTest gained gamepad 2 aim marks (X/B trim the aim 0.5 deg, A notes 'aim on target'; telemetry 'Aim trim'); Shooter.aimTrimDegrees (0 in matches). FieldConstants side 7.65 (relocalization). Drive, mechanisms and other controls unchanged; AGENTS WIPTest line updated.

## e804f19156da
- 2026-12-11
- files: AthletechRobot.java, BallFlight.java, Blocker.java, BlueParkConstants.java, BluePreloadParkConstants.java, BlueTwoTipGardenConstants.java, CellGeometry.java, DeviceConstants.java, DrivetrainConstants.java, FLYWHEEL.md, FieldConstants.java, Flywheel.java, FlywheelConstants.java, FlywheelEncoderCheck.java, FlywheelObserver.java, FlywheelPIDVSCoefficients.java, INTAKE.md, Intake.java, IntakeConstants.java, IntakeEncoderCheck.java, IntakeMotor.java, MatchLoadConstants.java, RedParkConstants.java, RedPreloadParkConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, TURRET.md, TunedConstants.java, TurretBase.java, TurretConstants.java, TurretController.java, TurretSafety.java
- why WIPTest still matches: Only field geometry changed: relocalization pose (Garden: wall inset 1.42 + CAD outline, front 8.11 dropdown down, side 7.65) and the 6 autos' START. WIPTest relocalizes through Shooter/Garden so it gets the new pose; its devices and controls are unchanged.

## e1840605f3bd
- 2026-12-11
- files: AthletechRobot.java, BallFlight.java, Blocker.java, BlockerConstants.java, BlueParkConstants.java, BluePreloadParkConstants.java, BlueTwoTipGardenConstants.java, CellGeometry.java, DeviceConstants.java, DrivetrainConstants.java, FLYWHEEL.md, FieldConstants.java, Flywheel.java, FlywheelConstants.java, FlywheelEncoderCheck.java, FlywheelObserver.java, FlywheelPIDVSCoefficients.java, INTAKE.md, Intake.java, IntakeConstants.java, IntakeEncoderCheck.java, IntakeMotor.java, MatchLoadConstants.java, RedParkConstants.java, RedPreloadParkConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, TURRET.md, TunedConstants.java, TurretAbsolute.java, TurretBase.java, TurretConstants.java, TurretController.java, TurretSafety.java
- why WIPTest still matches: WIPTest unchanged. Under it: turret travel -175..+200 (measured stop), TurretSafety re-arms itself when the encoder counts while cut, optional absolute home from the encoder's analog output (turretAbsolute) - all inside TurretBase/Shooter as in the match; controls unchanged.

## b5e41385b8e7
- 2026-12-11
- files: AthletechRobot.java, BallFlight.java, Blocker.java, BlockerConstants.java, BlueParkConstants.java, BluePreloadParkConstants.java, BlueTwoTipGardenConstants.java, CellGeometry.java, DeviceConstants.java, DrivetrainConstants.java, FLYWHEEL.md, FieldConstants.java, Flywheel.java, FlywheelConstants.java, FlywheelEncoderCheck.java, FlywheelObserver.java, FlywheelPIDVSCoefficients.java, INTAKE.md, Intake.java, IntakeConstants.java, IntakeEncoderCheck.java, IntakeMotor.java, MatchLoadConstants.java, RedParkConstants.java, RedPreloadParkConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, TURRET.md, TunedConstants.java, TurretAbsolute.java, TurretBase.java, TurretConstants.java, TurretController.java, TurretSafety.java
- why WIPTest still matches: Docs and constants only since e1840605f3bd (TURRET.md, AGENTS); WIPTest unchanged, controls unchanged.

## 3b94d1fc0644
- 2026-12-11
- files: AthletechRobot.java, BallFlight.java, Blocker.java, BlockerConstants.java, BlueParkConstants.java, BluePreloadParkConstants.java, BlueTwoTipGardenConstants.java, CellGeometry.java, DeviceConstants.java, DrivetrainConstants.java, Dropdown.java, FLYWHEEL.md, FieldConstants.java, Flywheel.java, FlywheelConstants.java, FlywheelEncoderCheck.java, FlywheelObserver.java, FlywheelPIDVSCoefficients.java, INTAKE.md, Intake.java, IntakeConstants.java, IntakeEncoderCheck.java, IntakeMotor.java, MatchLoadConstants.java, RedParkConstants.java, RedPreloadParkConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, TURRET.md, TunedConstants.java, TurretAbsolute.java, TurretBase.java, TurretConstants.java, TurretController.java, TurretSafety.java
- why WIPTest still matches: Dropdown rule changed per Pranav: always down, up only while the FIArm is down (gamepad 1 left bumper). WIPTest uses Dropdown.stateFor in init and loop; AGENTS WIPTest/intake lines updated; other controls unchanged.

## ac35aac9e476
- 2026-12-11
- files: AthletechRobot.java, BallFlight.java, Blocker.java, BlockerConstants.java, BlueParkConstants.java, BluePreloadParkConstants.java, BlueTwoTipGardenConstants.java, CellGeometry.java, DeviceConstants.java, DrivetrainConstants.java, Dropdown.java, FLYWHEEL.md, FieldConstants.java, Flywheel.java, FlywheelConstants.java, FlywheelEncoderCheck.java, FlywheelObserver.java, FlywheelPIDVSCoefficients.java, INTAKE.md, Intake.java, IntakeConstants.java, IntakeEncoderCheck.java, IntakeMotor.java, MatchLoadConstants.java, RedParkConstants.java, RedPreloadParkConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, TURRET.md, TunedConstants.java, TurretAbsolute.java, TurretBase.java, TurretConstants.java, TurretController.java, TurretSafety.java
- why WIPTest still matches: WIPTest unchanged; TurretBase now keeps the turret angle through a hub reset (brownout). Controls and devices unchanged.

## 8d7032b7b972
- 2026-12-11
- files: AthletechRobot.java, BallFlight.java, Blocker.java, BlockerConstants.java, BlueParkConstants.java, BluePreloadParkConstants.java, BlueTwoTipGardenConstants.java, CellGeometry.java, DeviceConstants.java, DrivetrainConstants.java, Dropdown.java, FLYWHEEL.md, FieldConstants.java, Flywheel.java, FlywheelConstants.java, FlywheelEncoderCheck.java, FlywheelObserver.java, FlywheelPIDVSCoefficients.java, INTAKE.md, Intake.java, IntakeConstants.java, IntakeEncoderCheck.java, IntakeMotor.java, MatchLoadConstants.java, RedParkConstants.java, RedPreloadParkConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, TURRET.md, TunedConstants.java, TurretAbsolute.java, TurretBase.java, TurretConstants.java, TurretController.java, TurretSafety.java
- why WIPTest still matches: WIPTest intake now on speed control (INTAKE / SHOOT_INTAKE (860) / REVERSE velocities) instead of open-loop power; dashboard INTAKE_POWER/REVERSE_INTAKE_POWER gone; default FLYWHEEL_VELOCITY follows the table (now 1459). Buttons unchanged; AGENTS updated.

## 69455a71675c
- 2026-12-11
- files: AthletechRobot.java, BallFlight.java, Blocker.java, BlockerConstants.java, BlueParkConstants.java, BluePreloadParkConstants.java, BlueTwoTipGardenConstants.java, CellGeometry.java, DeviceConstants.java, DrivetrainConstants.java, Dropdown.java, FIArm.java, FLYWHEEL.md, FieldConstants.java, Flywheel.java, FlywheelConstants.java, FlywheelEncoderCheck.java, FlywheelObserver.java, FlywheelPIDVSCoefficients.java, INTAKE.md, Intake.java, IntakeConstants.java, IntakeEncoderCheck.java, IntakeMotor.java, MatchLoadConstants.java, RedParkConstants.java, RedPreloadParkConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, TURRET.md, TunedConstants.java, TurretAbsolute.java, TurretBase.java, TurretConstants.java, TurretController.java, TurretSafety.java
- why WIPTest still matches: triggers swapped in WIPTest too (left intake, right shoot); the other listed changes were reviewed before

## a53a5876a0b8
- 2026-12-11
- files: AthletechRobot.java, BlueTwoTipGardenConstants.java, FLYWHEEL.md, FlywheelVelocityModel.java, RedTwoTipGardenConstants.java, ShooterConstants.java, ShotSolver.java, TURRET.md, TurretConstants.java, TurretController.java
- why WIPTest still matches: 2026-12-11: no device/position/button change. Turret kp x0.6 + 0.03 s lead reach WIPTest through TurretConstants via the match Shooter; flywheel table via ShooterConstants (WIPTest default now the table's slowest); auto-only changes (2 Tips, AthletechRobot.shoot aim wait) don't touch WIPTest

## 8b28016d3ea8
- 2026-12-11
- files: AthletechRobot.java, BlueTwoTipGardenConstants.java, FLYWHEEL.md, FlywheelVelocityModel.java, RedTwoTipGardenConstants.java, ShooterConstants.java, ShotSolver.java, TURRET.md, TurretConstants.java, TurretController.java
- why WIPTest still matches: 2026-12-11 (2nd): auto-only changes (2 Tips re-plan, AthletechRobot.secondsLeft); no device/position/button change; WIPTest untouched by them

## 15b6463b254b
- 2026-12-11
- files: AthletechRobot.java, BlueTwoTipGardenConstants.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelVelocityModel.java, RedTwoTipGardenConstants.java, ShooterConstants.java, ShotSolver.java, TURRET.md, TurretConstants.java, TurretController.java
- why WIPTest still matches: Already-uncommitted changes from before this session: auto-only shoot command (turret-on-target gate, shootHereLeaving) + TwoTipGarden auto constants, Pedro foresight drive gains (numbers only), FlywheelVelocityModel.distanceFor overload used by ShotSolver (WIPTest gets it through the match Shooter). No device, position, direction, button or mechanism change; WIPTest still matches the robot.

## f4b7904ae385
- 2026-12-11
- files: AthletechRobot.java, BlueTwoTipGardenConstants.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelVelocityModel.java, RedTwoTipGardenConstants.java, ShooterConstants.java, ShotSolver.java, TURRET.md, TurretConstants.java, TurretController.java
- why WIPTest still matches: Auto-only changes: 2 Tips poses/route, autos start stowed (FIArm+dropdown up at INIT) and open the blocker at INIT for the preload, shootPreload keeps it open. No device, position, direction or button changed; TeleOp FIArm/dropdown/blocker behaviour unchanged, so WIPTest still matches.

## ccd2112bccac
- 2026-12-11
- files: AthletechRobot.java, Blocker.java, BlueTwoTipGardenConstants.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelVelocityModel.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, TURRET.md, TurretConstants.java, TurretController.java
- why WIPTest still matches: WIPTest relocalizes and aims through the match Shooter, so it gets the still-only relocalize and the -165 travel automatically; its blocker has no turret so no aim gate (plain). FIArm shot position change is auto-only. No device, direction or button changed.

## 35ec5e1dceb2
- 2026-12-11
- files: AthletechRobot.java, Blocker.java, BlueTwoTipGardenConstants.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelVelocityModel.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, TURRET.md, TurretConstants.java, TurretController.java
- why WIPTest still matches: Only the 2 Tips auto poses changed (new SIDE_FLOWER_SHOT, back-out before the FIArm); no device, position, direction or button; WIPTest unchanged.

## 9b84d0ec8b8c
- 2026-12-12
- files: AthletechRobot.java, Blocker.java, BlueTwoTipGardenConstants.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelVelocityModel.java, INTAKE.md, IntakeConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, TURRET.md, TurretConstants.java, TurretController.java
- why WIPTest still matches: WIPTest shoots at SHOOT_INTAKE_VELOCITY, so it follows the 2300 feed automatically; the rest is auto-only (creeps, FIArm up for auto shots, poses) and turret pulse tuning it runs through TurretBase. No device, position, direction or button changed.

## 4a33062ba073
- 2026-12-12
- files: AthletechRobot.java, Blocker.java, BlueTwoTipGardenConstants.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelVelocityModel.java, INTAKE.md, IntakeConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, TURRET.md, TurretConstants.java, TurretController.java
- why WIPTest still matches: Auto-only: 2 Tips sequence after the side FLOWER (dropdown down with FIArm down, intake, side shot) and the auto FIArm.dropdownDown command. TeleOp/WIPTest controls and positions unchanged.

## 1486b1d9de6f
- 2026-12-12
- files: AthletechRobot.java, Blocker.java, BlueTwoTipGardenConstants.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelVelocityModel.java, INTAKE.md, IntakeConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, TURRET.md, TurretConstants.java, TurretController.java
- why WIPTest still matches: Auto-only: 2 Tips side-shot pose moved 6 in the other way (away from the goal). Nothing TeleOp/WIPTest uses changed.

## 8543e60aa47c
- 2026-12-12
- files: AthletechRobot.java, Blocker.java, BlueTwoTipGardenConstants.java, Drivetrain.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelVelocityModel.java, INTAKE.md, IntakeConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, SpinPredictor.java, TURRET.md, TurretBase.java, TurretConstants.java, TurretController.java
- why WIPTest still matches: Drivetrain only records its turn command for the TeleOp turret's stick lead; WIPTest drives robot-centric without Drivetrain, so the lead stays off there (stale). Turret pulse settings apply through TurretBase as before. No device, direction or button changed.

## 2418b63627b7
- 2026-12-12
- files: AthletechRobot.java, Blocker.java, BlueTwoTipGardenConstants.java, Drivetrain.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelVelocityModel.java, INTAKE.md, IntakeConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, SpinPredictor.java, TURRET.md, TurretBase.java, TurretConstants.java, TurretController.java
- why WIPTest still matches: Auto-only: 2 Tips park poses moved toward the field (1.5 in inside the zone edge). Nothing WIPTest uses changed.

## 45fb074f1a7b
- 2026-12-12
- files: AthletechRobot.java, Blocker.java, BlueTwoTipGardenConstants.java, Drivetrain.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelVelocityModel.java, INTAKE.md, IntakeConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, SpinPredictor.java, TURRET.md, TurretBase.java, TurretConstants.java, TurretController.java
- why WIPTest still matches: Auto-only: 2 Tips park poses and FLOWER creep distances. The dropdown still uses DROPDOWN_UP 0.13 (Pranav confirmed), same as WIPTest/TeleOp.

## 4ffb16be2a5a
- 2026-12-12
- files: AthletechRobot.java, Blocker.java, BlueTwoTipGardenConstants.java, Drivetrain.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelConstants.java, FlywheelVelocityModel.java, INTAKE.md, IntakeConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, SpinPredictor.java, TURRET.md, TurretBase.java, TurretConstants.java, TurretController.java
- why WIPTest still matches: FEED_GATE on: WIPTest's own blocker doesn't use the FeedGate (plain), match TeleOps do; the rest is 2 Tips auto routing. No device, position, direction or button changed.

## 1a9cb6c69ee0
- 2026-12-12
- files: AthletechRobot.java, Blocker.java, BlueTwoTipGardenConstants.java, Drivetrain.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelConstants.java, FlywheelVelocityModel.java, INTAKE.md, IntakeConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, SpinPredictor.java, TURRET.md, TurretBase.java, TurretConstants.java, TurretController.java
- why WIPTest still matches: Turret pulse-hold learning fix applies everywhere through TurretController (WIPTest included, same behaviour, safer); the homed-quiet rule is auto-only. No device, position, direction or button changed.

## 798363957e59
- 2026-12-12
- files: AthletechRobot.java, Blocker.java, BlueTwoTipGardenConstants.java, Drivetrain.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelConstants.java, FlywheelVelocityModel.java, INTAKE.md, IntakeConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, SpinPredictor.java, TURRET.md, TurretBase.java, TurretConstants.java, TurretController.java
- why WIPTest still matches: Auto-only: GARDEN corner approach (stage off the side wall, forward+sideways creeps), straight wall-shot moves. No device, direction or button changed.

## 3058def4c634
- 2026-12-12
- files: AthletechRobot.java, Blocker.java, BlueTwoTipGardenConstants.java, Drivetrain.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelConstants.java, FlywheelVelocityModel.java, INTAKE.md, IntakeConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, SpinPredictor.java, TURRET.md, TurretBase.java, TurretConstants.java, TurretController.java
- why WIPTest still matches: Auto-only: GARDEN approach arrives straight (no sideways creep), lane ends at the wall-shot spot. No device, direction or button changed.

## 579d435206b3
- 2026-12-12
- files: AthletechRobot.java, Blocker.java, BlueTwoTipGardenConstants.java, Drivetrain.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelConstants.java, FlywheelVelocityModel.java, INTAKE.md, IntakeConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, SpinPredictor.java, TURRET.md, TurretBase.java, TurretConstants.java, TurretController.java
- why WIPTest still matches: Auto-only: GARDEN strafe back, FLOWER stage 4 in farther, FIArm-down wall shot. No device, direction or button changed.

## cb2612daa8fe
- 2026-12-12
- files: AthletechRobot.java, Blocker.java, BlueTwoTipGardenConstants.java, Drivetrain.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelConstants.java, FlywheelVelocityModel.java, INTAKE.md, IntakeConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, SpinPredictor.java, TURRET.md, TurretBase.java, TurretConstants.java, TurretController.java
- why WIPTest still matches: Auto-only: GARDEN path strafes to 2 in off the wall, smaller side creep, deeper FLOWER creep. No device, direction or button changed.

## 3c59d6c9cfba
- 2026-12-12
- files: AthletechRobot.java, Blocker.java, BlueTwoTipGardenConstants.java, Drivetrain.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelConstants.java, FlywheelVelocityModel.java, INTAKE.md, IntakeConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, SpinPredictor.java, TURRET.md, TurretBase.java, TurretConstants.java, TurretController.java
- why WIPTest still matches: TurretController pulse cut (control only, same devices/buttons) and auto creep power ramp; WIPTest unchanged in devices, directions, buttons.

## 5687df9c2686
- 2026-12-12
- files: AthletechRobot.java, Blocker.java, BlueTwoTipGardenConstants.java, Drivetrain.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelConstants.java, FlywheelVelocityModel.java, INTAKE.md, IntakeConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, SpinPredictor.java, TURRET.md, TurretBase.java, TurretConstants.java, TurretController.java
- why WIPTest still matches: Auto-only: FLOWER 4 shot from against the wall with the FIArm lifted at the stage. No device, direction or button changed.

## ce04187c62a0
- 2026-12-12
- files: AthletechRobot.java, Blocker.java, BlueTwoTipGardenConstants.java, Drivetrain.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelConstants.java, FlywheelVelocityModel.java, INTAKE.md, IntakeConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, SpinPredictor.java, TURRET.md, TunedConstants.java, TurretBase.java, TurretConstants.java, TurretController.java
- why WIPTest still matches: Turret Autotuner encoder-mode choice (tuner only) + TurretBase.homeHereQuadratureOnly used only by it; WIPTest devices/buttons unchanged.

## ce04187c62a0
- 2026-12-12
- files: AthletechRobot.java, Blocker.java, BlueTwoTipGardenConstants.java, Drivetrain.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelConstants.java, FlywheelVelocityModel.java, INTAKE.md, IntakeConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, SpinPredictor.java, TURRET.md, TunedConstants.java, TurretBase.java, TurretConstants.java, TurretController.java
- why WIPTest still matches: Flywheel Autotuner only (mode pick, HOLDS stage, TUNE cost); no device, position, direction or button change.

## ca5263e407ac
- 2026-12-12
- files: AthletechRobot.java, Blocker.java, BlueTwoTipGardenConstants.java, Drivetrain.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelConstants.java, FlywheelVelocityModel.java, INTAKE.md, IntakeConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, SpinPredictor.java, TURRET.md, TunedConstants.java, TurretBase.java, TurretConstants.java, TurretController.java
- why WIPTest still matches: TurretController feed-lead fade (control only); no device, direction or button change.

## ac91c811724f
- 2026-12-12
- files: AthletechRobot.java, Blocker.java, BlueTwoTipGardenConstants.java, Drivetrain.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelConstants.java, FlywheelVelocityModel.java, INTAKE.md, IntakeConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, SpinPredictor.java, TURRET.md, TunedConstants.java, TurretBase.java, TurretConstants.java, TurretController.java
- why WIPTest still matches: Turret Autotuner only: keeps tuning on a small measured scale error; no device, direction or button change.

## a8964d90cd7f
- 2026-12-12
- files: AthletechRobot.java, Blocker.java, BlueTwoTipGardenConstants.java, Drivetrain.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelConstants.java, FlywheelVelocityModel.java, INTAKE.md, IntakeConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, SpinPredictor.java, TURRET.md, TunedConstants.java, TurretBase.java, TurretConstants.java, TurretController.java
- why WIPTest still matches: Turret Autotuner CALIBRATE tap + first pulse length (control only); TunedConstants from the 04:46 autotune; no device, direction or button change.

## 2ea736d61088
- 2026-12-12
- files: AthletechRobot.java, Blocker.java, BlueTwoTipGardenConstants.java, Drivetrain.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelConstants.java, FlywheelVelocityModel.java, INTAKE.md, IntakeConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, SpinPredictor.java, TURRET.md, TunedConstants.java, TurretBase.java, TurretConstants.java, TurretController.java
- why WIPTest still matches: Turret lead filter + autotuner tap only; no device, direction or button change.

## f4eb025c2365
- 2026-12-12
- files: AthletechRobot.java, Blocker.java, BlueTwoTipGardenConstants.java, Drivetrain.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelConstants.java, FlywheelVelocityModel.java, INTAKE.md, IntakeConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, SpinPredictor.java, TURRET.md, TunedConstants.java, TurretBase.java, TurretConstants.java, TurretController.java
- why WIPTest still matches: FlywheelConstants feedforward/observer from the Flywheel Autotuner; no device, direction or button change.

## f4eb025c2365
- 2026-12-12
- files: AthletechRobot.java, Blocker.java, BlueTwoTipGardenConstants.java, Drivetrain.java, DrivetrainConstants.java, FLYWHEEL.md, FlywheelConstants.java, FlywheelVelocityModel.java, INTAKE.md, IntakeConstants.java, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, ShotSolver.java, SpinPredictor.java, TURRET.md, TunedConstants.java, TurretBase.java, TurretConstants.java, TurretController.java
- why WIPTest still matches: Auto only: dropdown down at START for the preload; no device, direction or button change.

## 48585933557b
- 2026-12-12
- files: BlueTwoTipGardenConstants.java, RedTwoTipGardenConstants.java
- why WIPTest still matches: auto-only constant: 2 Tips side FLOWER creep +1 in; WIPTest has no auto creep

## af970359b28c
- 2026-12-12
- files: BlueTwoTipGardenConstants.java, RedTwoTipGardenConstants.java
- why WIPTest still matches: auto-only path change: 2 Tips lane moved off the partners' wall tiles; WIPTest has no autos

## 1a389231c1a3
- 2026-12-12
- files: BlueTwoTipGardenConstants.java, RedTwoTipGardenConstants.java
- why WIPTest still matches: auto-only: 2 Tips preload backs off the wall before the dropdown drops, lane loop turn; WIPTest has no autos

## 9a3c935b24c6
- 2026-12-12
- files: BlueTwoTipGardenConstants.java, DrivetrainConstants.java, RedTwoTipGardenConstants.java
- why WIPTest still matches: auto-only lane change (straight lines) + SoftPoseLocalizer in createFollower: WIPTest uses the same follower, no mechanism change

## 5e25ce7ff705
- 2026-12-21
- files: AthletechRobot.java, Blocker.java, BlueTwoTipGardenConstants.java, DriveController.java, Drivetrain.java, DrivetrainConstants.java, Dropdown.java, FIArm.java, FeedGate.java, FieldConstants.java, Flywheel.java, FlywheelConstants.java, INTAKE.md, RedTwoTipGardenConstants.java, Shooter.java, ShooterConstants.java, TURRET.md, TurretBase.java, TurretConstants.java, TurretController.java, TurretRoute.java, TurretSafety.java
- why WIPTest still matches: live CAD read 12-21 found no mechanism change; only DriveController/DriveAutotuneEngine/drive hold gains changed since the last review and WIPTest drives with RobotCentricDrive, no hold

## fb25f6955190
- 2026-12-21
- files: Blocker.java, FLYWHEEL.md, FeedGate.java, FlywheelConstants.java
- why WIPTest still matches: FeedGate/Blocker only: WIPTest has no feed gate on purpose (WIPTEST_REVIEW.md), no device, position or button changed

## e44c09b3d9f4
- 2026-12-29
- files: DeviceConstants.java, Flywheel.java, FlywheelActuator.java, FlywheelConstants.java, FlywheelSpeedReader.java
- why WIPTest still matches: WIPTest now builds the two-motor Flywheel(shooter, shooter2) itself in this same change; the later edits are inside the Flywheel classes it uses

## e44c09b3d9f4
- 2026-12-29
- files: DeviceConstants.java, Flywheel.java, FlywheelActuator.java, FlywheelConstants.java, FlywheelSpeedReader.java
- why WIPTest still matches: WIPTest already builds the two-motor Flywheel(shooter, shooter2) in this change; the checker only sees that the Flywheel classes were saved after it

## f16d50914adf
- 2026-12-29
- files: DeviceConstants.java, Flywheel.java, FlywheelActuator.java, FlywheelConstants.java, FlywheelSpeedReader.java
- why WIPTest still matches: WIPTest already builds the two-motor Flywheel(shooter, shooter2) in this same change; the Flywheel classes were only saved after it

## 9bd0ac152bcb
- 2026-12-29
- files: DeviceConstants.java, Flywheel.java, FlywheelActuator.java, FlywheelConstants.java, FlywheelSpeedReader.java
- why WIPTest still matches: WIPTest was rewritten today as the flywheel bench test on this same two-motor Flywheel; this only makes the speed reader and overspeed cut work with shooter's encoder cable out

## fdc0d10505d2
- 2026-12-29
- files: DeviceConstants.java, Flywheel.java, FlywheelActuator.java, FlywheelConstants.java, FlywheelSpeedReader.java
- why WIPTest still matches: WIPTest builds the flywheel through FlywheelActuator, which reads FLYWHEEL_MOTOR_2_DIRECTION, so the FORWARD change reaches it by itself

## cf17149e3f98
- 2026-12-29
- files: AthletechRobot.java, BallFlight.java, CellGeometry.java, DeviceConstants.java, FLYWHEEL.md, FeedGate.java, Flywheel.java, FlywheelActuator.java, FlywheelConstants.java, FlywheelModel.java, FlywheelObserver.java, FlywheelSpeedReader.java, ShooterConstants.java, ShotLaunchGrid.java, ShotSolver.java, ShotTableFit.java, TunedConstants.java
- why WIPTest still matches: WIPTest stays the flywheel bench test Pranav asked for (open-loop power); the new model, observer and wheel-fault cut only act in closed loop, both motors and encoders are built the same way

## d0b75ff55295
- 2026-12-29
- files: AthletechRobot.java, BallFlight.java, CellGeometry.java, DeviceConstants.java, FLYWHEEL.md, FeedGate.java, Flywheel.java, FlywheelActuator.java, FlywheelConstants.java, FlywheelModel.java, FlywheelObserver.java, FlywheelSpeedReader.java, Intake.java, ShooterConstants.java, ShotLaunchGrid.java, ShotSolver.java, ShotTableFit.java, TunedConstants.java
- why WIPTest still matches: only the intake's optional shoot-on-right-trigger flag (off, shot tuner only) changed; WIPTest drives IntakeMotor itself

## f7c6ea8ea674
- 2026-12-29
- files: AthletechRobot.java, BallFlight.java, CellGeometry.java, DeviceConstants.java, FLYWHEEL.md, FeedGate.java, Flywheel.java, FlywheelActuator.java, FlywheelConstants.java, FlywheelModel.java, FlywheelObserver.java, FlywheelSpeedReader.java, Intake.java, ShooterConstants.java, ShotLaunchGrid.java, ShotSolver.java, ShotTableFit.java, TunedConstants.java
- why WIPTest still matches: the mirrored shooter2 encoder is handled inside Flywheel, which WIPTest uses, so its shooter2 speed now reads positive too

## 6de1e001e99e
- 2026-12-29
- files: AthletechRobot.java, BallFlight.java, CellGeometry.java, DeviceConstants.java, FLYWHEEL.md, FeedGate.java, Flywheel.java, FlywheelActuator.java, FlywheelConstants.java, FlywheelCounts.java, FlywheelModel.java, FlywheelObserver.java, FlywheelSpeedReader.java, Intake.java, ShooterConstants.java, ShotLaunchGrid.java, ShotSolver.java, ShotTableFit.java, TunedConstants.java, TurretBase.java
- why WIPTest still matches: WIPTest is the open-loop flywheel bench test and builds the same Flywheel; the new count observer, drag model and dated hub reads are inside the classes it already uses

## e7ef8ee93a6a
- 2026-12-29
- files: AthletechRobot.java, BallFlight.java, CellGeometry.java, DeviceConstants.java, FLYWHEEL.md, FeedGate.java, Flywheel.java, FlywheelActuator.java, FlywheelConstants.java, FlywheelCounts.java, FlywheelModel.java, FlywheelObserver.java, FlywheelSpeedReader.java, Intake.java, ShooterConstants.java, ShotLaunchGrid.java, ShotSolver.java, ShotTableFit.java, TunedConstants.java, TurretBase.java
- why WIPTest still matches: WIPTest runs the flywheel on plain dpad power with no gate and no tuner; the auto gate, rough tuning and belt handling don't touch it

## bf66322eaef9
- 2026-12-29
- files: AthletechRobot.java, BallFlight.java, CellGeometry.java, DeviceConstants.java, FLYWHEEL.md, FeedGate.java, Flywheel.java, FlywheelActuator.java, FlywheelConstants.java, FlywheelCounts.java, FlywheelModel.java, FlywheelObserver.java, FlywheelSpeedReader.java, FlywheelVelocityModel.java, Intake.java, ShooterConstants.java, ShotLaunchGrid.java, ShotSolver.java, ShotTableFit.java, TunedConstants.java, TurretBase.java
- why WIPTest still matches: WIPTest is the full one again (493568e) with both flywheel motors: drive, intake, blocker, dropdown, FIArm, turret, pose, flywheel at the tuned table's slowest speed
