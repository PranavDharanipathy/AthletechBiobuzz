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
