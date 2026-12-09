# Intake, dropdown, FIArm

Three mechanisms (Pranav 2026-12-06: the dropdown is not the FIArm).
- `Intake`: the intake rollers. TeleOp: gamepad 1 right trigger in, right bumper reverse.
- `IntakeMotor`: the 2 intake motors (`leftintake`, `rightintake`), same power, opposite directions (`LEFT_` FORWARD / `RIGHT_INTAKE_MOTOR_DIRECTION` REVERSE), velocity P + D + FF (`INTAKE_PDF_COEFFICIENTS`). Encoder on `leftintake` only. Both run `RUN_WITHOUT_ENCODER` (the old single motor ran the hub's velocity mode, so its coefficients need re-measuring).
- `IntakeTuner`: like GeneralVeloMotorTuner: dashboard `VELOCITY`, `KP`, `KD`, `KFF`; telemetry velocity, power, p, d, ff. Match load runs the rest.
- `Dropdown`: the intake dropdown, 2 Axon Minis (`dropdownleft`, `dropdownright`) through a non-Grashof four-bar each. TeleOp: down whenever the intake motor runs (in or reverse), up when idle. `DROPDOWN_DOWN` {left, right} = each at its down dead point; up = +`DROPDOWN_RAISE_SERVO_DEGREES` (55) / `DROPDOWN_SERVO_RANGE_DEGREES` (355). Never the -55 deg way: that's its other toggle.
- `FIArm`: flower-intaking arm, 1 goBILDA Speed Servo (`flower`) through a Grashof four-bar. TeleOp: down while gamepad 1 left bumper is held. `FIARM_DEPLOY` = down dead point; up = +150 / 300.
- Autos (for now, unchanged physically): `AutoSubsystems.FIArm` deploys both the FIArm and the dropdown at the FLOWER stages and in `collect()`; the FLOWER poses were built from the dropdown's reach (roller 12.19 in ahead down, 13.77 in mid-swing). Splitting them in the autos waits on Pranav.
- Linkage geometry and calibration: DEV_NOTES "sudoxE: every mechanism, and the FIArm linkages".
- Logs: `dropdown.down/left/right`, `fiarm.deployed/servo`. `MatchLoad` holds the dropdown down when it loads the intake, else up.
