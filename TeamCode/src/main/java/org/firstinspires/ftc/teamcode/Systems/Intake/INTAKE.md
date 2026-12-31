# Intake, dropdown, FIArm

Three mechanisms (Pranav 2026-12-06: the dropdown is not the FIArm).
- `Intake`: the intake rollers. TeleOp: gamepad 1 left trigger in, right bumper reverse.
- `IntakeMotor`: the 2 intake motors (`leftintake`, `rightintake`), same power, opposite directions (`LEFT_` FORWARD / `RIGHT_INTAKE_MOTOR_DIRECTION` REVERSE), velocity P + D + FF (`INTAKE_PDF_COEFFICIENTS`). Encoder on `leftintake` only, read in `update()` (an OpMode on `setPower` must still call it, or it logs 0). No counts while pushed
  (`INTAKE_DEAD_ENCODER_POWER/SECONDS`) latches feedforward only (`IntakeEncoderCheck`). Both run `RUN_WITHOUT_ENCODER` (the old single motor ran the hub's velocity mode, so its coefficients need re-measuring).
- `IntakePowerCheck`: one motor draws nothing (< 0.1 A) while the other pulls (> 1 A) in 20 current samples in a row = "LEFT / RIGHT INTAKE MOTOR GETS NO POWER" on the
  "Intake encoder" line and in the Shot Tuner. Uses HardwareMonitor's samples, no reads of its own. **2028-06-29: the left one had none** (its encoder still turned).
- `IntakeTuner`: like GeneralVeloMotorTuner: dashboard `VELOCITY`, `KP`, `KD`, `KFF`; telemetry velocity, power, p, d, ff. Match load runs the rest.
- `Dropdown`: the intake dropdown, 2 Axon Minis (`dropdownleft`, `dropdownright`) through a non-Grashof four-bar each. TeleOp, autos and tuners: always down, up only while the FIArm is down at a FLOWER (`Dropdown.stateFor`). Both servos REVERSE (`DROPDOWN_LEFT/RIGHT_DIRECTION`); `DROPDOWN_DOWN` 0.0, `DROPDOWN_UP` 0.13.
- `FIArm`: flower-intaking arm, 1 goBILDA Speed Servo (`flower`, FORWARD) through a Grashof four-bar. `FIARM_RETRACT` 0.8 all the way up, `FIARM_SHOOT` 0.6 while shooting (gamepad 1 right trigger; precaution so balls can't hit it), `FIARM_DEPLOY` 0.222 down feeding from a flower (gamepad 1 left bumper, wins over shooting). While it's down the dropdown goes UP so the robot drives deep into the flower.
- Autos follow the same rule: `AutoSubsystems.FIArm.deploy()` / `collect()` put the FIArm down and the dropdown up.
- Belts (CAD 12-21): each motor is a bare 6000 rpm one, 20T -> 60T (3:1 down), then 40T-40T 1:1.
- Linkage geometry and calibration: DEV_NOTES "sudoxE: every mechanism, and the FIArm linkages".
- Logs: `dropdown.down/left/right`, `fiarm.deployed/servo`. `MatchLoad` holds the dropdown down.
- Shooting (left + right trigger, auto `shoot`): `SHOOT_INTAKE_VELOCITY`, now 2300 = intaking (Pranav 2028-06-11: at 860 the last ball stayed in). Was slower so the flywheel recovers between
  balls. Set by the Flywheel Autotuner's FEED stage.
