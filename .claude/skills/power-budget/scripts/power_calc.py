#!/usr/bin/env python3
"""Battery sag / motor current / brownout margin for an FTC robot.

Motor model per motor (brushed DC): R = Vnom/Istall, Ke = (Vnom - Ifree*R)/free_rpm.
Motor current I = (duty*Vbus - Ke*rpm)/R; bus current = duty*I (PWM average).
Bus: Vbus = Voc - (Rint+Rwire)*Ibus, solved in closed form (Ibus is linear in Vbus).

load spec  name:count:stall_a:free_rpm:free_a:duty:speed_frac
  speed_frac = motor speed / free_rpm (0 stalled, 1 free, negative = turned backwards, e.g. pushed).

  python -I power_calc.py sag --load drive:4:9.2:6000:0.25:1:0.6 --base 1.5
  python -I power_calc.py sag --load drive:4:9.2:6000:0.25:1:0 --keep 8.5      # duty cap that keeps 8.5 V
  python -I power_calc.py pushed --duty 1 --speed -0.4                          # driving forward, shoved back
  python -I power_calc.py sag ... --profile Sim/data/robot_profile.db           # battery numbers from the profile
  python -I power_calc.py fit run.csv --v power.battery_v --i power.current_a   # Voc + total resistance from a log
"""
import argparse
import csv
import sqlite3
import sys

DEFAULTS = {"voc": 12.6, "rint": 0.07, "rwire": 0.0, "brownout": 7.0}
UNVERIFIED = "default, not measured: fill battery.* in the profile (profile import-monitor)"


class Load:
    def __init__(self, name, count, stall_a, free_rpm, free_a, duty, speed_frac, vnom=12.0):
        self.name = name
        self.count = count
        self.stall_a = stall_a
        self.free_rpm = free_rpm
        self.free_a = free_a
        self.duty = duty
        self.speed_frac = speed_frac
        self.r = vnom / stall_a
        self.ke = (vnom - free_a * self.r) / free_rpm

    @staticmethod
    def parse(spec):
        p = spec.split(":")
        if len(p) != 7:
            raise ValueError("load needs name:count:stall_a:free_rpm:free_a:duty:speed_frac, got " + spec)
        return Load(p[0], int(p[1]), float(p[2]), float(p[3]), float(p[4]), float(p[5]), float(p[6]))

    def motor_current(self, vbus):
        return (self.duty * vbus - self.ke * self.speed_frac * self.free_rpm) / self.r

    def bus_current(self, vbus):
        return self.count * self.duty * self.motor_current(vbus)


def solve(loads, base_a, voc, rtot):
    a = base_a
    b = 0.0
    for l in loads:
        a -= l.count * l.duty * l.ke * l.speed_frac * l.free_rpm / l.r
        b += l.count * l.duty * l.duty / l.r
    v = (voc - rtot * a) / (1.0 + rtot * b)
    return v, a + b * v


def scale(loads, k):
    out = []
    for l in loads:
        n = Load(l.name, l.count, l.stall_a, l.free_rpm, l.free_a, l.duty * k, l.speed_frac)
        out.append(n)
    return out


def duty_cap_for(loads, base_a, voc, rtot, keep_v):
    v, _ = solve(loads, base_a, voc, rtot)
    if v >= keep_v:
        return 1.0
    lo, hi = 0.0, 1.0
    for _ in range(60):
        mid = (lo + hi) / 2
        v, _ = solve(scale(loads, mid), base_a, voc, rtot)
        if v >= keep_v:
            lo = mid
        else:
            hi = mid
    return lo


def profile_values(path):
    got = {}
    try:
        c = sqlite3.connect("file:" + path + "?mode=ro", uri=True)
        for key, name in (("battery.open_circuit_v", "voc"), ("battery.internal_resistance_ohm", "rint")):
            row = c.execute("select value from parameters where key=?", (key,)).fetchone()
            if row and row[0] is not None:
                got[name] = row[0]
        c.close()
    except sqlite3.Error as e:
        print("profile not read: %s" % e, file=sys.stderr)
    return got


def battery(args):
    vals = dict(DEFAULTS)
    src = {k: UNVERIFIED for k in DEFAULTS}
    src["rwire"] = "default 0: this robot's logs suggest ~0.2 ohm connector/switch, measure it"
    src["brownout"] = "default 7.0 V guess: REV hub minimum is 8 V, real reset lower and unpublished"
    if args.profile:
        for k, v in profile_values(args.profile).items():
            vals[k] = v
            src[k] = "profile"
    for k in DEFAULTS:
        given = getattr(args, k)
        if given is not None:
            vals[k] = given
            src[k] = "given"
    return vals, src


def cmd_sag(args):
    vals, src = battery(args)
    loads = [Load.parse(s) for s in args.load]
    rtot = vals["rint"] + vals["rwire"]
    v, i = solve(loads, args.base, vals["voc"], rtot)
    for k in ("voc", "rint", "rwire", "brownout"):
        print("%-9s %7.3f  (%s)" % (k, vals[k], src[k]))
    print("bus       %7.2f V   %6.1f A total   margin to brownout %+.2f V" % (v, i, v - vals["brownout"]))
    for l in loads:
        im = l.motor_current(v)
        tag = " REGEN" if im * l.duty < 0 else ""
        tag += " >STALL" if abs(im) > l.stall_a else ""
        print("  %-10s x%d  motor %6.2f A  (%.0f%% stall)  bus %6.2f A%s" % (l.name, l.count, im, 100 * abs(im) / l.stall_a, l.bus_current(v), tag))
    if args.keep is not None:
        k = duty_cap_for(loads, args.base, vals["voc"], rtot, args.keep)
        print("duty scale to keep >= %.2f V: %.3f" % (args.keep, k))
    if v < vals["brownout"]:
        print("BROWNOUT: bus under the reset threshold")
        return 2
    return 0


def cmd_pushed(args):
    l = Load("motor", 1, args.stall_a, args.free_rpm, args.free_a, args.duty, args.speed)
    im = l.motor_current(args.vbus)
    print("motor current %.2f A at duty %.2f, speed %.2f of free, bus %.1f V" % (im, args.duty, args.speed, args.vbus))
    print("= %.0f%% of stall" % (100 * abs(im) / args.stall_a))
    if args.duty * args.speed < 0:
        print("plugging: pushed against its command, current can exceed stall (heat, breaker, sag)")
    elif args.speed > args.duty * args.vbus / 12.0:
        print("overrunning: pushed faster than commanded, current reverses (regen into the bus, braking torque)")
    brake = -l.ke * args.speed * args.free_rpm / l.r
    print("duty 0 BRAKE mode current %.2f A (shorted windings; FLOAT = ~0)" % brake)
    return 0


def fit_line(pairs):
    n = len(pairs)
    mi = sum(i for i, _ in pairs) / n
    mv = sum(v for _, v in pairs) / n
    sii = sum((i - mi) ** 2 for i, _ in pairs)
    siv = sum((i - mi) * (v - mv) for i, v in pairs)
    svv = sum((v - mv) ** 2 for _, v in pairs)
    slope = siv / sii if sii > 0 else 0.0
    r2 = siv * siv / (sii * svv) if sii > 0 and svv > 0 else 0.0
    return mv - slope * mi, -slope, r2


def cmd_fit(args):
    pairs = []
    with open(args.file, newline="") as f:
        for row in csv.DictReader(f):
            try:
                v = float(row[args.v])
                i = float(row[args.i])
            except (KeyError, TypeError, ValueError):
                continue
            if v == v and i == i and i >= 0:
                pairs.append((i, v))
    if len(pairs) < 20:
        print("not enough rows with both columns (%d)" % len(pairs))
        return 1
    imax = max(i for i, _ in pairs)
    if imax < 3:
        print("current never above 3 A: can't separate sag from noise")
        return 1
    voc, r, r2 = fit_line(pairs)
    print("rows %d  current 0..%.1f A  Voc %.2f V  total resistance %.3f ohm  r2 %.2f" % (len(pairs), imax, voc, r, r2))
    print("resistance = battery + wires + connectors + switch; > ~0.12 ohm points at a bad battery or connector")
    print("sampled V and I aren't simultaneous and the battery recovers slowly: treat as +-30%; profile import-monitor does it properly")
    return 0


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = ap.add_subparsers(dest="cmd", required=True)
    s = sub.add_parser("sag")
    s.add_argument("--load", action="append", required=True)
    s.add_argument("--base", type=float, default=1.0, help="hubs, servos, sensors, A")
    s.add_argument("--keep", type=float)
    s.add_argument("--profile")
    for k in DEFAULTS:
        s.add_argument("--" + k, type=float)
    p = sub.add_parser("pushed")
    p.add_argument("--duty", type=float, required=True)
    p.add_argument("--speed", type=float, required=True, help="speed / free speed, negative = backwards")
    p.add_argument("--vbus", type=float, default=12.0)
    p.add_argument("--stall-a", type=float, default=9.2)
    p.add_argument("--free-rpm", type=float, default=6000)
    p.add_argument("--free-a", type=float, default=0.25)
    fi = sub.add_parser("fit")
    fi.add_argument("file")
    fi.add_argument("--v", default="power.battery_v")
    fi.add_argument("--i", default="power.current_a")
    a = ap.parse_args(argv)
    return {"sag": cmd_sag, "pushed": cmd_pushed, "fit": cmd_fit}[a.cmd](a)


if __name__ == "__main__":
    sys.exit(main())
