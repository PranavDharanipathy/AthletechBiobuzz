---
name: power-budget
description: Battery sag, current draw, brownout margin, voltage compensation and power-aware software design for the FTC robot. Use when code commands motors hard, when logs show low voltage/brownouts/resets, or before adding a motor/servo load.
when_to_use: "voltage", "battery", "brownout", "current draw", "sag", "amps", hub reset mid-match, mechanisms weak late in a match.
---

# Power budget

**Rule zero (MISTAKES M8):** any misbehaviour analysis starts with power: `power.battery_v`, `power.current_a`, hub resets,
latched cutoffs. Only then blame control values. Judge control only on data above 10 V. Fresh battery (>12.5 V rest) before tuning.

## This robot, measured
- Start 13.2-14.2 V; sessions sag to 8.5-9.7 V; weak battery runs hit 5.3-5.8 V at 7-23 A -> hub brownouts, turret cutoffs,
  encoder counts zeroed (hub reset), flywheel short. Battery+wiring fitted 0.08-0.10 ohm on good runs; worse runs implied
  ~0.2 ohm extra (connector/switch). Below ~9 V turret tracking falls apart.
- Reading the battery costs 2.54 ms (a hub transaction): sample every ~26-50 ms and filter (`HubVoltage`,
  `DRIVE_VOLTAGE_SAMPLE_PERIOD`/`_FILTER_TAU`), never read it every loop.
- Servos on hub servo ports run from a regulated 5-6 V rail, not the battery: never divide their command by battery volts
  (turret compensation was removed for this; DEV_NOTES).
- Profile: `battery.open_circuit_v`, `battery.internal_resistance_ohm`, `electrical.*`, `disconnect.*.brownout_v` in
  `Sim/data/robot_profile.db` (mostly unfilled: fill with `profile import-monitor`).

## Tools
`python -I .claude/skills/power-budget/scripts/power_calc.py`:
- `sag --load name:count:stall_a:free_rpm:free_a:duty:speed_frac ... --base A [--rwire 0.2] [--keep 8.5] [--profile Sim/data/robot_profile.db]`
  -> bus volts, currents, brownout margin, duty scale that keeps a floor. Example: 4 drive motors stalled at full with 0.27 ohm
  -> 6.7 V (= the brownouts seen).
- `pushed --duty 1 --speed -0.4` -> current when shoved against the command (above stall!) or overrun (regen).
- `fit run.csv` (from `tools/robot_log.py csv RUN -c time.t,power.battery_v,power.current_a`) -> Voc and total resistance.

## Design rules
1. **Budget by worst case, not average.** Peak = drive accel or pushing match + flywheel spin-up + intake stall + turret.
   Stagger: don't start the flywheel spin-up on the same loop as a full-power drive launch if margin < 1.5 V.
2. **Current-limit by slew, not only by cap.** A step 0->1 on 4 drive motors is a ~stall-current spike. Ramp drive power
   (the drivetrain's accel limit / reference already does), and limit reversals (1 -> -1 = plugging, ~2x stall).
3. **Brownout-aware degradation:** when the filtered voltage < ~9 V, lower non-scoring loads first (intake speed, drive accel),
   keep the flywheel. Don't let a controller's integrator chase sag (clamp I, freeze it under a voltage floor).
4. **Voltage compensation** (`power * 12 / Vbatt`) only for motors fed from the battery, with the filtered reading, clamped to
   [-1, 1]. It raises current when sagging = more sag: cap the gain (e.g. Vbatt floor 9 V).
5. **Detect resets, recover:** a hub brownout zeroes encoder counts, resets motor modes, may re-init the Pinpoint (pose 0,0,0).
   Watch for impossible jumps; re-apply modes; never trust a pose of exactly (0,0,0) (AutoHandoff does this).
6. **Measure, then model:** after any wiring change, run `fit` on a log. Over ~0.12 ohm total = check the battery, XT30/
   Anderson connectors, the switch, then the code.
7. **Don't poll extra sensors for power data in matches.** HardwareMonitor samples hub current already; each extra read is loop time.

Deeper: `references/electrical-facts.md` (motor currents, hub limits, what is and isn't known).
