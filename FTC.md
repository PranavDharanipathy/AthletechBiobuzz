# FTC.md

The FTC platform as this robot uses it: hardware, software, firmware. What the robot *really* has: [REALITY.md](./REALITY.md).
Versions and dependency rules: AGENTS.md "Toolchain" / "Key dependencies".

## Hardware

- **Control Hub** (Android RC, Wi-Fi to the Driver Station, ADB at 192.168.43.1) + **Expansion Hub** (RS485). Each hub: 4 motor
  ports (encoders), 6 servo ports (regulated 5-6 V, not battery), 4 analog, 8 digital, 4 I2C buses. One serial link per hub:
  every read/write is a transaction, so reads are bulk-cached (`HardwareMonitor.update()` once per loop).
- **Devices** (names = `Constants/DeviceConstants`, set the same in the RC configuration):

| Name | Type | Mechanism |
|---|---|---|
| `lf` `rf` `lb` `rb` | motor (goBILDA 6000 rpm bare) | mecanum drive |
| `pinpoint` | I2C goBILDA Pinpoint | odometry (2 pods) |
| `shooter` | motor | flywheel (v1: one motor on `main`) |
| `leftintake` (encoder) `rightintake` | motors, opposite ways | intake |
| `blocker` | servo (goBILDA Speed) | ball blocker linkage |
| `lturret` `rturret` | CR servos (Axon Max) | turret |
| `turretEncoder` | **motor** on the free motor port (ELC Encoder V2 quadrature, no motor plugged in) | turret angle |
| `dropdownleft` `dropdownright` | servos (Axon Mini) | intake dropdown |
| `flower` | servo (goBILDA Speed) | FIArm (flower linkage) |
| `ll` | Limelight 3A (USB Ethernet) | vision |

- Ports per hub are not recorded yet: put them in REALITY.md when known.

## Software

- FTC SDK 12.0.0; OpModes are `OpMode` (`init`/`init_loop`/`loop`/`stop`) or NextFTC v2 for autos. `@TeleOp`/`@Autonomous` with a
  `group`.
- `Servo.setPosition` 0..1 maps to the servo's programmed range; `setDirection(REVERSE)` maps p -> 1-p. A servo holds its last
  command; nothing moves until a position is sent. CR servos take power -1..1.
- `DcMotor.setPower` -1..1 of battery volts; `RUN_WITHOUT_ENCODER` + our own PID everywhere (the SDK's velocity PID isn't used).
- Gamepads: `BetterGamepad`; a controller is gamepad 1 after Start+A (Start+B = 2).
- FTC Dashboard (slothboard) at 192.168.43.1:8080/dash: `@Config` statics live-edit; HardwareMonitor at `/hwmonitor`.
- Threads, allocation, I/O: AGENTS.md conventions + DEV_NOTES threading rule.

## Firmware (record versions in REALITY.md when seen)

- Hub firmware and Control Hub OS: updated with the REV Hardware Client. Unknown on this robot.
- Servo programming (Axon via its programmer, goBILDA Speed via its own): range and mode (servo vs continuous) change what a
  position means. A servo that ignores positions may be in continuous mode.
- Pinpoint, Limelight 3A: own firmware; Limelight pipelines in `Systems/Vision/README.md`.
- Seen on this robot: the turret servos ignore commands ~1.1 s after START (AGENTS.md "Turret control").

## Bring-up of a new device

1. Add the name to `DeviceConstants` and the RC configuration. 2. Spin it alone (`Testing/SpinMotor`, `SpinServo`,
`SpinCRServo`, `DropdownTest`). 3. Record direction/positions in Constants + REALITY.md. 4. Add it to `Testing/WIPTest`.
