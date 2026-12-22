# Electrical facts (verify before relying on a number)

| Thing | Value | Source / confidence |
|---|---|---|
| FTC battery | 12 V NiMH, 3000 mAh, 20 A fuse in the battery lead | game manual / REV; fuse is the hard cap on sustained current |
| goBILDA 5203 bare motor | 6000 rpm free, 9.2 A stall, 0.25 A free, 0.144 N*m stall @12 V | profile `drive.motor_*` (manual) |
| Brushed DC | I = (V - Ke*w)/R, torque = Kt*I, R = Vnom/Istall | physics |
| Pushed against command | V and back-EMF add: I up to (V + Ke*w)/R > stall | physics (`power_calc.py pushed`) |
| BRAKE at power 0 | windings shorted: I = -Ke*w/R, decelerates, no bus current | physics |
| FLOAT at power 0 | coasts, ~no current | physics |
| REV hub low-voltage | spec minimum 8 V; actual reset lower, unpublished; this robot reset near 5.3-5.8 V | REV docs + logs |
| Hub servo ports | regulated 5-6 V rail shared by all 6 ports (current-limited) | REV docs; many stalled servos sag it |
| Battery read | 2.54 ms per read on this robot | HardwareMonitor |
| Resistance budget | good battery ~0.03-0.06 ohm + wiring; robot fitted 0.08-0.10 (good) and ~0.27 (bad) | logs, `power_calc.py fit` |

Unknown until measured: hub motor-port current limit behaviour on this firmware, the servo rail's current limit, battery
internal resistance per pack (label packs, fit each).
