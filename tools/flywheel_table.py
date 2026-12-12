#!/usr/bin/env python3
"""sudoxE's FLYWHEEL table from geeg's (same undershooter, mounted 1.93 in lower) by ball flight. Method: docs/FLYWHEEL_TABLE.md.

  python -I tools/flywheel_table.py fit                 sweep launch angle / exit point, how well each explains geeg's table
  python -I tools/flywheel_table.py table [--angle 69 --exit -0.69]   the sudoxE table, the 68-70 deg band, ShooterConstants lines
  python -I tools/flywheel_table.py video [--angle 69 --exit -0.69]   check against the geeg video's marked balls (sht-20280515)

Flight = tools/field_geometry.py Flight (drag, no spin: the undershooter's topspin is unmeasured), aim = the CELL's top middle.
A ball can enter rising near its peak, so the speed is solved through the aim point on either side of the peak.
"""
import argparse
import csv
import math
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import field_geometry as fg  # noqa: E402

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
GEEG_D = [36.0, 42.0, 51.0, 53.0, 58.8]
GEEG_W = [1450.0, 1450.0, 1460.0, 1485.0, 1520.0]          # LM2 table on geeg (commit 8042619), 5-0
ANCHOR = [w + 9 for w in GEEG_W]                             # on sudoxE before 12-11: "far good, close short" (Pranav)
ANCHOR_AT = [52.0, 55.0, 58.8]
PLATE_GEEG, PLATE_SUDOXE = 8.02, 6.09                        # turret plate top above the tiles (CAD bounding boxes, 12-11)
OUT = [33, 36, 39, 42, 45, 48, 51, 54, 57, 60, 63, 66, 69, 72]
VIDEO = os.path.join(ROOT, 'tuning-data', 'video-reviews', 'sht-20280515', 'shots.csv')


def flight(angle, exit_z):
    return fg.Flight(angle, exit_z, table=False, SHOT_SPIN_RATIO=0.0)


def through(f, d):
    """launch speed whose path is at the aim height d away (either side of the peak), and its angle there"""
    def at(u):
        s, sx, sy, w0 = f._launch(u, 0, 0, 0, 0, 0)
        t = 0.0
        while t < 3 and s[2] >= 0:
            p = s
            s = f._step(s, t, sx, sy, w0)
            t += f.DT
            if s[0] >= d:
                k = (d - p[0]) / (s[0] - p[0])
                return p[2] + k * (s[2] - p[2]), math.degrees(math.atan2(p[5] + k * (s[5] - p[5]), p[3] + k * (s[3] - p[3])))
        return -1.0, 0.0
    lo, hi = 50.0, 900.0
    for _ in range(36):
        mid = 0.5 * (lo + hi)
        if at(mid)[0] >= fg.AIM_Z:
            hi = mid
        else:
            lo = mid
    return hi, at(hi)[1]


def lsq(x, y):
    mx, my = sum(x) / len(x), sum(y) / len(y)
    b = sum((a - mx) * (c - my) for a, c in zip(x, y)) / sum((a - mx) ** 2 for a in x)
    return my - b * mx, b


def old_line(d):
    a, b = lsq(GEEG_D, ANCHOR)
    return a + b * max(GEEG_D[0] - 2.5, min(GEEG_D[-1] + 2.5, d))


class Model:
    """wheel = exp(c + gain ln(launch speed)), fitted to geeg's table at geeg's exit; moved to sudoxE's exit; + k so the far end
    matches what scored there"""

    def __init__(self, angle, exit_above_plate):
        self.geeg, self.sudoxe = flight(angle, PLATE_GEEG + exit_above_plate), flight(angle, PLATE_SUDOXE + exit_above_plate)
        u = [through(self.geeg, d)[0] for d in GEEG_D]
        self.c, self.gain = lsq([math.log(x) for x in u], [math.log(w) for w in GEEG_W])
        self.rms = math.sqrt(sum((self.wheel(x) - w) ** 2 for x, w in zip(u, GEEG_W)) / len(u))
        self.k = sum(old_line(d) - self.wheel(through(self.sudoxe, d)[0]) for d in ANCHOR_AT) / len(ANCHOR_AT)

    def wheel(self, u):
        return math.exp(self.c + self.gain * math.log(u)) if u > 0 and self.gain == self.gain else float('nan')

    def geeg_wheel(self, d):
        return self.wheel(through(self.geeg, d)[0])

    def sudoxe_wheel(self, d):
        u, a = through(self.sudoxe, d)
        return self.wheel(u) + self.k, a


def cmd_fit(a):
    print('angle  exit  gain  geeg rms   (exit = ball center above the turret plate at launch, in)')
    for angle in range(64, 76):
        for e in (-0.69, 0.7, 2.1):
            m = Model(angle, e)
            print('%5d %5.2f %5.2f %8.1f' % (angle, e, m.gain, m.rms))


def cmd_table(a):
    m = Model(a.angle, a.exit)
    rows = [m.sudoxe_wheel(d) for d in OUT]
    band = [0.0] * len(OUT)
    for angle in (a.angle - 1, a.angle + 1):
        for e in (a.exit, a.exit + 1.4):
            o = Model(angle, e)
            band = [max(b, abs(o.sudoxe_wheel(d)[0] - r[0])) for b, d, r in zip(band, OUT, rows)]
    print('angle %.1f, exit %.2f in above the plate (%.2f in off the tiles), gain %.2f, geeg rms %.1f, far anchor k %+.1f'
          % (a.angle, a.exit, PLATE_SUDOXE + a.exit, m.gain, m.rms, m.k))
    print('   in   speed   +-band   entry deg   old line')
    for d, (w, ang), b in zip(OUT, rows, band):
        print('%5d %7.0f %7.0f %+10.0f %10.0f' % (d, w, b, ang, old_line(d)))
    print('FLYWHEEL_DISTANCES = new ArrayList<>(Arrays.asList(%s));' % ', '.join('%.1f' % d for d in OUT))
    print('FLYWHEEL_VELOCITIES = new ArrayList<>(Arrays.asList(%s));' % ', '.join('%.1f' % round(w) for w, _ in rows))


def cmd_video(a):
    m = Model(a.angle, a.exit)
    by = {}
    for r in csv.DictReader(open(VIDEO, encoding='utf-8')):
        if r['outcome'] in ('score', 'short', 'long') and r['distance'] and r['speed_at_contact']:
            d, s = float(r['distance']), float(r['speed_at_contact'])
            by.setdefault(r['outcome'], []).append((d, s - m.geeg_wheel(d)))
    for o in ('short', 'score', 'long'):
        xs = sorted(x for _, x in by.get(o, []))
        if xs:
            print('%-5s n=%2d  speed - model %+6.1f median, %+.0f..%+.0f' % (o, len(xs), xs[len(xs) // 2], xs[0], xs[-1]))
    sc = by.get('score', [])
    if len(sc) > 2:
        c, b = lsq([d for d, _ in sc], [x for _, x in sc])
        print('scored balls vs distance: %+.2f ticks/s per in (0 = the model has the right shape)' % b)


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = p.add_subparsers(dest='cmd', required=True)
    sub.add_parser('fit')
    for name in ('table', 'video'):
        s = sub.add_parser(name)
        s.add_argument('--angle', type=float, default=69.0)
        s.add_argument('--exit', type=float, default=-0.69)
    a = p.parse_args()
    {'fit': cmd_fit, 'table': cmd_table, 'video': cmd_video}[a.cmd](a)


if __name__ == '__main__':
    main()
