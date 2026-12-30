#!/usr/bin/env python3
"""New shooter's distance -> WHEEL ticks/s table from geometry, and its fit from counted bursts (same rules as ShotTableFit.java).

  python -I tools/shot_table.py table                        starting table: launch angle unknown (58-76 deg), nothing counted
  python -I tools/shot_table.py table --angle 68 [--exit Z] [--eta 0.485] [--angle-band 4] [--eta-band 0.04]
  python -I tools/shot_table.py fit counts.csv [--angle A --angle-sd S]      counts.csv: distance,wheel,short,in,long (wheel = ticks/s at contact)
  python -I tools/shot_table.py next counts.csv DISTANCE [--angle A]         speed for the next burst there
  python -I tools/shot_table.py grid                         writes ShotLaunchGrid.java (angle x distance -> aim/lo/hi launch in/s)

Flight = tools/field_geometry.py Flight (= BallFlight.java). eta = launch speed / wheel surface speed (rolling on a fixed hood = 0.5).
Nothing has been measured on the new shooter."""
import argparse
import csv
import math
import os
import re
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import field_geometry as fg  # noqa: E402

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
GRID = os.path.join(ROOT, 'TeamCode', 'src', 'main', 'java', 'org', 'firstinspires', 'ftc', 'teamcode', 'Systems', 'Flywheel', 'ShotLaunchGrid.java')
SURF = 2 * math.pi * (36 / 25.4) / 28          # in/s of wheel surface per wheel tick/s
AXLE = 10.24
RADIUS = fg.POLLEN_DIAMETER / 2
# steeper than 76 the far windows blow up or vanish (backspin lift) and the wheel can't reach them anyway
ANGLES = [float(a) for a in range(58, 77)]
DISTANCES = [float(d) for d in range(33, 73, 3)]
ETAS = [0.30 * math.exp(0.01 * j) for j in range(80)]
SIGMA, MISS, CAD_SD = 0.02, 0.06, 1.5
ETA_PRIOR, ETA_PRIOR_SD = 0.485, 0.05


def exit_z(angle):
    return AXLE + (36 / 25.4 + RADIUS - 0.12) * math.cos(math.radians(angle))


def height_at(f, speed, d):
    """(z, vertical angle deg) at horizontal distance d, None if it never gets there"""
    s, sx, sy, w0 = f._launch(speed, 0, 0, 0, 0, 0)
    t = 0.0
    while t < f.MAX_T:
        p = s
        s = f._step(s, t, sx, sy, w0)
        t += f.DT
        if s[0] >= d:
            u = (d - p[0]) / (s[0] - p[0])
            return p[2] + u * (s[2] - p[2]), math.degrees(math.atan2(p[5] + u * (s[5] - p[5]), p[3] + u * (s[3] - p[3])))
        if s[2] < 0:
            return None
    return None


def edges(angle, exit_height, d):
    """(aim, lo, hi) launch speeds in/s straight on from d away, then the vertical angle there. NaN if there is none"""
    nan = float('nan')
    f = fg.Flight(angle, exit_height, table=False)
    cell = fg.Cell('STRAIGHT', 0.0, 100.0)
    turret = (0.0, 100.0 + d)

    def reaches(u):
        r = height_at(f, u, d)
        return r is not None and r[0] >= fg.AIM_Z

    def good(u):
        p = f.to_plane(u, -math.pi / 2, turret, cell.bottom, cell.n)
        if p is None:
            return False
        across, up, _ = cell.local(p)
        # rising: the bottom lip needs more room, same as field_geometry.window / CellGeometry
        if p[5] > 0:
            into, along = -fg.dot(p[3:6], cell.n), fg.dot(p[3:6], cell.h)
            if up * into < RADIUS * math.hypot(into, along):
                return False
        return fg.inside(across, up, RADIUS)

    # scan up: at steep angles a very fast ball is pushed back by its spin and never gets there, so the first speed that does is the one
    hi = next((u for u in range(100, 601, 5) if reaches(u)), None)
    if hi is None:
        return nan, nan, nan, nan
    lo = hi - 5.0
    while hi - lo > 0.02:
        mid = 0.5 * (lo + hi)
        if reaches(mid):
            hi = mid
        else:
            lo = mid
    aim = hi
    seed = next((u for k in range(40) for u in (aim - 2 * k, aim + 2 * k) if good(u)), None)
    if seed is None:
        return aim, nan, nan, nan

    def edge(step):
        inner, outer = seed, seed + step
        while good(outer) and abs(outer - seed) < 200:
            inner, outer = outer, outer + step
        while abs(outer - inner) > 0.02:
            mid = 0.5 * (inner + outer)
            if good(mid):
                inner = mid
            else:
                outer = mid
        return inner

    return aim, edge(-4.0), edge(4.0), height_at(f, aim, d)[1]


def number(x):
    return '%.1f' % x if x == x else 'Double.NaN'


def write_grid():
    rows = []
    for a in ANGLES:
        cells = [edges(a, exit_z(a), d)[:3] for d in DISTANCES]
        rows.append('            {%s},' % ', '.join('{%s}' % ', '.join(number(v) for v in c) for c in cells))
        print('%.0f: %s' % (a, ' '.join('%.0f/%.0f/%.0f' % c if c[1] == c[1] else '-' for c in cells)))
    text = ['package org.firstinspires.ftc.teamcode.Systems.Flywheel;', '',
            '//made by: python -I tools/shot_table.py grid. dont edit',
            '//[angle][distance][aim, lo, hi] launch speed in in/s, straight on',
            'public final class ShotLaunchGrid {', '',
            '    public static final double ANGLE_MIN = %.1f, ANGLE_STEP = 1.0, DISTANCE_MIN = %.1f, DISTANCE_STEP = 3.0;' % (ANGLES[0], DISTANCES[0]), '',
            '    public static final double[][][] LAUNCH = {'] + rows + ['    };', '', '    private ShotLaunchGrid() {}', '}', '']
    with open(GRID, 'w', encoding='utf-8', newline='\n') as out:
        out.write('\n'.join(text))
    print('wrote ' + GRID)


def read_grid():
    if not os.path.exists(GRID):
        sys.exit('no %s: run "python -I tools/shot_table.py grid" first' % GRID)
    src = open(GRID, encoding='utf-8').read()
    body = src[src.index('LAUNCH = {') + 10:src.index('private ShotLaunchGrid')]
    v = [float('nan') if x == 'Double.NaN' else float(x) for x in re.findall(r'Double\.NaN|[0-9]+\.[0-9]+', body)]
    if len(v) != len(ANGLES) * len(DISTANCES) * 3:
        sys.exit('%s has %d numbers, not the expected %d: run grid again' % (GRID, len(v), len(ANGLES) * len(DISTANCES) * 3))
    n = len(DISTANCES) * 3
    return [[v[i * n + k * 3:i * n + k * 3 + 3] for k in range(len(DISTANCES))] for i in range(len(ANGLES))]


def cdf(x):
    return 0.5 * (1 + math.erf(x / math.sqrt(2)))


class Fit:
    def __init__(self, angle=None, angle_sd=CAD_SD):
        self.grid = read_grid()
        self.lp = [[-0.5 * (math.log(e / ETA_PRIOR) / (ETA_PRIOR_SD / ETA_PRIOR)) ** 2
                    - (0 if angle is None else 0.5 * ((a - angle) / angle_sd) ** 2) for e in ETAS] for a in ANGLES]

    def lines_at(self, d, k):
        """ln(wheel*eta) of aim/lo/hi edge k per angle at distance d, None where there is no window"""
        x = min(max((d - DISTANCES[0]) / 3, -0.5), len(DISTANCES) - 0.5)
        i = max(0, min(int(x), len(DISTANCES) - 2))
        u = x - i
        out = []
        for row in self.grid:
            v = row[i][k] if u == 0 else row[i + 1][k] if u == 1 else (1 - u) * row[i][k] + u * row[i + 1][k]
            out.append(math.log(v / SURF) if v == v else None)
        return out

    def chances(self, ln_w, lo, hi):
        x = 0.0 if lo is None else cdf((ln_w - lo) / SIGMA)
        y = 0.0 if hi is None else cdf((ln_w - hi) / SIGMA)
        return [p * (1 - MISS) + MISS / 3 for p in (1 - x, max(0.0, x - y), y)]

    def add(self, d, wheel, short, inside, long):
        lo, hi = self.lines_at(d, 1), self.lines_at(d, 2)
        for a in range(len(ANGLES)):
            for j, e in enumerate(ETAS):
                ln_e = math.log(e)
                p = self.chances(math.log(wheel), None if lo[a] is None else lo[a] - ln_e, None if hi[a] is None else hi[a] - ln_e)
                self.lp[a][j] += short * math.log(p[0]) + inside * math.log(p[1]) + long * math.log(p[2])

    def weights(self):
        top = max(max(r) for r in self.lp)
        p = [[math.exp(v - top) for v in r] for r in self.lp]
        total = sum(sum(r) for r in p)
        return [[v / total for v in r] for r in p]

    def at(self, d):
        """(speed, relative sd, half window) at d"""
        lo, hi = self.lines_at(d, 1), self.lines_at(d, 2)
        p = self.weights()
        cells = [(p[a][j], lo[a] - math.log(e), hi[a] - math.log(e)) for a in range(len(ANGLES)) for j, e in enumerate(ETAS)
                 if lo[a] is not None and hi[a] is not None]
        total = sum(c[0] for c in cells)
        if total <= 0:
            return float('nan'), float('nan'), float('nan')
        m = sum(c[0] * (c[1] + c[2]) / 2 for c in cells) / total
        sd = math.sqrt(sum(c[0] * ((c[1] + c[2]) / 2 - m) ** 2 for c in cells) / total)
        half = sum(c[0] * (c[2] - c[1]) / 2 for c in cells) / total
        if sd > 0.035:
            run = 0.0
            for mid, w in sorted(((c[1] + c[2]) / 2, c[0]) for c in cells):
                run += w
                if run >= 0.5 * total:
                    return math.exp(mid), sd, half
        best = max((m - 0.06 + 0.006 * k for k in range(21)), key=lambda x: sum(c[0] * self.chances(x, c[1], c[2])[1] for c in cells))
        return math.exp(best), sd, half

    def mean(self):
        p = self.weights()
        a = sum(sum(r) * ANGLES[i] for i, r in enumerate(p))
        e = sum(p[i][j] * ETAS[j] for i in range(len(ANGLES)) for j in range(len(ETAS)))
        return (a, math.sqrt(sum(sum(r) * (ANGLES[i] - a) ** 2 for i, r in enumerate(p))),
                e, math.sqrt(sum(p[i][j] * (ETAS[j] - e) ** 2 for i in range(len(ANGLES)) for j in range(len(ETAS)))))


def java_lines(distances, wheel):
    print('FLYWHEEL_DISTANCES = new ArrayList<>(Arrays.asList(%s));' % ', '.join('%.1f' % x for x in distances))
    print('FLYWHEEL_VELOCITIES = new ArrayList<>(Arrays.asList(%s));' % ', '.join('%.1f' % round(x) for x in wheel))


def angle_table(args):
    def cells(angle):
        return [edges(angle, exit_z(angle) if args.exit is None else args.exit, d) for d in DISTANCES]

    def speed(c, eta):
        return 0.5 * (c[1] + c[2]) / (SURF * eta)

    a = args.angle
    mid = cells(a)
    band = [(cells(x), eta) for x in (a - args.angle_band, a, a + args.angle_band) for eta in (args.eta - args.eta_band, args.eta, args.eta + args.eta_band)]
    print('angle %.1f exit %.1f in eta %.3f\n  in  wheel  band(angle+-%.0f, eta+-%.2f)  window      entry deg' % (
        a, exit_z(a) if args.exit is None else args.exit, args.eta, args.angle_band, args.eta_band))
    for k, d in enumerate(DISTANCES):
        others = [speed(c[k], eta) for c, eta in band if c[k][1] == c[k][1]]
        if mid[k][1] != mid[k][1]:
            print('%4.0f  no shot goes in' % d)
            continue
        print('%4.0f %6.0f  %5.0f..%5.0f   %4.0f..%4.0f   %+4.0f' % (d, speed(mid[k], args.eta), min(others), max(others),
                                                             mid[k][1] / (SURF * args.eta), mid[k][2] / (SURF * args.eta), mid[k][3]))
    java_lines(DISTANCES, [speed(c, args.eta) for c in mid])


def read_counts(path):
    try:
        with open(path, newline='') as f:
            return [tuple(float(r[k]) for k in ('distance', 'wheel', 'short', 'in', 'long')) for r in csv.DictReader(f)]
    except (OSError, KeyError, TypeError, ValueError) as e:
        sys.exit('cannot read %s (%r). It needs the header distance,wheel,short,in,long' % (path, e))


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument('cmd', choices=('table', 'fit', 'next', 'grid'))
    p.add_argument('file', nargs='?')
    p.add_argument('distance', nargs='?', type=float)
    p.add_argument('--angle', type=float)
    p.add_argument('--angle-sd', type=float, default=CAD_SD)
    p.add_argument('--exit', type=float)
    p.add_argument('--eta', type=float, default=ETA_PRIOR)
    p.add_argument('--angle-band', type=float, default=4)
    p.add_argument('--eta-band', type=float, default=.04)
    a = p.parse_args()
    if a.cmd == 'grid':
        write_grid()
        return
    if a.cmd == 'table' and a.angle is not None:
        angle_table(a)
        return
    if a.cmd != 'table' and (a.file is None or (a.cmd == 'next' and a.distance is None)):
        p.error('%s needs %s' % (a.cmd, 'counts.csv DISTANCE' if a.cmd == 'next' else 'counts.csv'))
    fit = Fit(a.angle, a.angle_sd)
    if a.cmd != 'table':
        for d, w, s, i, l in read_counts(a.file):
            if not (31.5 <= d <= 73.5 and w > 0 and min(s, i, l) >= 0):
                sys.exit('bad row: distance %s wheel %s counts %s/%s/%s' % (d, w, s, i, l))
            fit.add(d, w, s, i, l)
        angle, angle_sd, eta, eta_sd = fit.mean()
        print('launch angle %.1f +- %.1f deg, eta %.3f +- %.3f' % (angle, angle_sd, eta, eta_sd))
    speeds = []
    for d in [a.distance] if a.cmd == 'next' else DISTANCES:
        v, sd, half = fit.at(d)
        speeds.append(v)
        print('%5.1f in %6.0f  sd %3.0f (%.1f%%)  window +-%.0f' % (d, v, sd * v, 100 * sd, half * v))
    if a.cmd != 'next':
        java_lines(DISTANCES, speeds)


if __name__ == '__main__':
    main()
