#!/usr/bin/env python3
"""BIOBUZZ field geometry (Competition Manual TU09, section 9 figures; field CAD is the official version, +-1 in) and what the
CELL's pentagon opening does to a shot. Numbers and where each one comes from: docs/FIELD.md.

  python -I tools/field_geometry.py window X Y [--goal RED_SCORING] [--angle 72] [--exit-height 11.5]
        the speeds (as a ratio of the speed that hits the opening's center) that go in from turret position X, Y
  python -I tools/field_geometry.py map [--goal RED_SCORING] [-o map.png]
        the same over the field: how much faster / slower than a center hit still scores, and the approach angle
  python -I tools/field_geometry.py fit-angle
        the launch angle that best explains the flywheel table, drag-free and with drag + backspin lift

Frame: Pedro inches, (0,0) the audience-left corner, x toward blue, y away from the audience, z up from the tiles.
"""
import argparse
import math
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SHOOTER = os.path.join(ROOT, 'TeamCode', 'src', 'main', 'java', 'org', 'firstinspires', 'ftc', 'teamcode', 'Constants', 'ShooterConstants.java')
FIELD = os.path.join(ROOT, 'TeamCode', 'src', 'main', 'java', 'org', 'firstinspires', 'ftc', 'teamcode', 'Constants', 'FieldConstants.java')

G = 386.09
POLLEN_DIAMETER = 2.8
HIVE_TILT_DEG = 30.0                  # Fig 9-10
PIVOT_HEIGHT = 43.95                  # 9.6.1
OPENING_BOTTOM_Z = 53.5               # Fig 9-10
OPENING_TOP_Z = 65.6                  # Fig 9-10
CELL_DEPTH = 12.04                    # Fig 9-9 (text: ~12 in)
# the opening, looking into the CELL: flat bottom 20 in, straight sides to 7.61 in, roof up to a peak 14 in above the bottom (Fig 9-11)
PENTAGON = [(-10.0, 0.0), (10.0, 0.0), (10.0, 7.61), (0.0, 14.0), (-10.0, 7.61)]
AIM_H = 7.61                          # the aim point (FieldConstants goals): top middle of the pentagon's rectangle, under the roof


def field_goals():
    src = open(FIELD, encoding='utf-8').read()
    out = {}
    for side in ('RED', 'BLUE'):
        for cell in ('SCORING', 'AUDIENCE'):
            x = float(re.search(r'%s_GOAL_%s_X\s*=\s*([-0-9.]+)' % (side, cell), src).group(1))
            y = float(re.search(r'%s_GOAL_%s_Y\s*=\s*([-0-9.]+)' % (side, cell), src).group(1))
            out[side + '_' + cell] = (x, y)
    return out


def shot_constants():
    src = open(SHOOTER, encoding='utf-8').read()
    angle = float(re.search(r'SHOT_LAUNCH_ANGLE_DEGREES\s*=\s*([0-9.]+)', src).group(1))
    rise = float(re.search(r'SHOT_RISE_INCHES\s*=\s*([0-9.]+)', src).group(1))
    return angle, rise


def constant(name, default, src=None):
    src = src or open(SHOOTER, encoding='utf-8').read()
    m = re.search(r'\b%s\s*=\s*([-0-9.eE]+|true|false)' % name, src)
    if not m:
        return default
    v = m.group(1)
    return v == 'true' if v in ('true', 'false') else float(v)


AIM_Z = OPENING_BOTTOM_Z + AIM_H * math.cos(math.radians(HIVE_TILT_DEG))


class Flight:
    """The ball in the air, the same model as TeamCode's Systems/Flywheel/BallFlight (keep them equal; FlywheelBurstTest checks):
    gravity, drag and backspin lift (Magnus). It rolls off the fixed hood, so its spin ratio r w / v starts near 1.
    Lift coefficient = LIFT_MAX (1 - exp(-spin ratio / LIFT_SPIN_SCALE)), across the path; spin decays over SPIN_DECAY s.
    RK4, 0.01 s steps, inches and seconds."""
    DT, MAX_T, TABLE_TOP, TABLE_NEAR, TABLE_STEP, TABLE, UNDER_SLOWEST = 0.01, 3.0, 700.0, 24.0, 1.5, 85, 0.98

    def __init__(self, angle_deg=None, exit_height=None, physics=None, table=True, **over):
        src = open(SHOOTER, encoding='utf-8').read()
        c = {k: constant(k, d, src) for k, d in (
            ('SHOT_PHYSICS', True), ('SHOT_BALL_DIAMETER_INCHES', 2.8), ('SHOT_BALL_MASS_GRAMS', 20.0), ('SHOT_AIR_DENSITY', 1.2),
            ('SHOT_DRAG_COEFF', 0.5), ('SHOT_LIFT_MAX', 0.35), ('SHOT_LIFT_SPIN_SCALE', 0.3), ('SHOT_SPIN_RATIO', 0.8), ('SHOT_SPIN_DECAY_SECONDS', 3.0))}
        c.update(over)
        a, rise = shot_constants()
        self.physics = c['SHOT_PHYSICS'] if physics is None else physics
        self.angle = a if angle_deg is None else angle_deg
        self.exit_z = AIM_Z - rise if exit_height is None else exit_height
        self.radius = c['SHOT_BALL_DIAMETER_INCHES'] / 2
        area = math.pi * (c['SHOT_BALL_DIAMETER_INCHES'] * 0.0254 / 2) ** 2
        mass = c['SHOT_BALL_MASS_GRAMS'] / 1000
        per_inch = 0.5 * c['SHOT_AIR_DENSITY'] * area / mass * 0.0254 if mass > 0 else 0
        self.drag_k = per_inch * c['SHOT_DRAG_COEFF'] if self.physics else 0
        self.lift_k = per_inch * c['SHOT_LIFT_MAX'] if self.physics else 0
        self.lift_scale = max(1e-6, c['SHOT_LIFT_SPIN_SCALE'])
        self.spin_ratio = c['SHOT_SPIN_RATIO']
        self.spin_decay = c['SHOT_SPIN_DECAY_SECONDS'] if c['SHOT_SPIN_DECAY_SECONDS'] > 0 else float('inf')
        self.speed, self.dist, self.time, self.entry, self.slowest = [], [], [], [], float('nan')
        self.slowest_index = 0
        if table:
            self._table()

    def _deriv(self, q, t, sx, sy, w0):
        ux, uy, uz = q[3], q[4], q[5]
        v = math.sqrt(ux * ux + uy * uy + uz * uz)
        ax, ay, az = 0.0, 0.0, -G
        if self.drag_k > 0:
            ax -= self.drag_k * v * ux
            ay -= self.drag_k * v * uy
            az -= self.drag_k * v * uz
        if self.lift_k > 0 and v > 1e-6:
            omega = w0 * math.exp(-t / self.spin_decay)
            cl = 1 - math.exp(-self.radius * omega / v / self.lift_scale)
            f = self.lift_k * cl * v
            ax += f * sy * uz
            ay -= f * sx * uz
            az += f * (sx * uy - sy * ux)
        return (ux, uy, uz, ax, ay, az)

    def _launch(self, speed, psi, rvx, rvy, ox, oy):
        a = math.radians(self.angle)
        s = [ox, oy, self.exit_z, speed * math.cos(a) * math.cos(psi) + rvx, speed * math.cos(a) * math.sin(psi) + rvy, speed * math.sin(a)]
        return s, math.sin(psi), -math.cos(psi), self.spin_ratio * speed / max(1e-6, self.radius)

    def _step(self, s, t, sx, sy, w0):
        h = self.DT
        k1 = self._deriv(s, t, sx, sy, w0)
        k2 = self._deriv([s[i] + 0.5 * h * k1[i] for i in range(6)], t + 0.5 * h, sx, sy, w0)
        k3 = self._deriv([s[i] + 0.5 * h * k2[i] for i in range(6)], t + 0.5 * h, sx, sy, w0)
        k4 = self._deriv([s[i] + h * k3[i] for i in range(6)], t + h, sx, sy, w0)
        return [s[i] + h / 6 * (k1[i] + 2 * k2[i] + 2 * k3[i] + k4[i]) for i in range(6)]

    def to_height(self, speed, psi, rvx, rvy, height):
        """from (0, 0, exit): (x, y, t) where it comes down through height, or None"""
        s, sx, sy, w0 = self._launch(speed, psi, rvx, rvy, 0, 0)
        t, down = 0.0, False
        while t < self.MAX_T:
            p = s
            s = self._step(s, t, sx, sy, w0)
            t += self.DT
            down = down or s[5] < 0
            if down and p[2] >= height > s[2]:
                f = (p[2] - height) / (p[2] - s[2])
                return p[0] + f * (s[0] - p[0]), p[1] + f * (s[1] - p[1]), t - self.DT + f * self.DT
            if down and s[2] < height:
                return None
        return None

    def height_at(self, speed, d):
        """still shot: (z, entry deg (+ rising), t) where it is d away horizontally, on either side of the peak, or None"""
        q, sx, sy, w0 = self._launch(speed, 0, 0, 0, 0, 0)
        t = 0.0
        while t < self.MAX_T:
            p = q
            q = self._step(q, t, sx, sy, w0)
            t += self.DT
            if q[0] >= d:
                f = (d - p[0]) / (q[0] - p[0])
                z, vx, vy, vz = (p[k] + f * (q[k] - p[k]) for k in (2, 3, 4, 5))
                return z, math.degrees(math.atan2(vz, math.hypot(vx, vy))), t - self.DT + f * self.DT
        return None

    def exact_speed(self, d, guess=float('nan')):
        """still-shot launch speed that is at the aim height d away (height only goes up with speed), no table"""
        def error(v):
            r = self.height_at(v, d)
            return float('nan') if r is None else r[0] - AIM_Z
        if guess == guess:
            s0, s1 = guess, guess + 1
            e0, e1 = error(s0), error(s1)
            for _ in range(10):
                if not (e0 == e0 and e1 == e1 and e1 != e0):
                    break
                s2 = s1 - e1 * (s1 - s0) / (e1 - e0)
                if not 1 < s2 < self.TABLE_TOP:
                    break
                e2 = error(s2)
                if abs(e2) < 1e-5:
                    return s2
                s0, e0, s1, e1 = s1, e1, s2, e2
        lo, hi = 1.0, self.TABLE_TOP
        if not error(hi) >= 0:
            return float('nan')
        for _ in range(32):
            mid = 0.5 * (lo + hi)
            if error(mid) >= 0:
                hi = mid
            else:
                lo = mid
        return hi if error(hi) < 0.01 else float('nan')

    def to_plane(self, speed, psi, origin, point, normal):
        """from origin (x, y): where it passes through the plane from its + side, (x, y, z, vx, vy, vz) or None"""
        s, sx, sy, w0 = self._launch(speed, psi, 0, 0, origin[0], origin[1])
        side = lambda q: sum(normal[k] * (q[k] - point[k]) for k in range(3))
        t, before = 0.0, side(s)
        while t < self.MAX_T and s[2] > 0:
            p = s
            s = self._step(s, t, sx, sy, w0)
            t += self.DT
            after = side(s)
            if before > 0 >= after:
                f = before / (before - after)
                return tuple(p[k] + f * (s[k] - p[k]) for k in range(3)) + tuple(s[3:6])
            before = after
        return None

    def _table(self):
        """still shots by distance, TABLE_NEAR on in TABLE_STEP steps: speed (U-shaped against distance), time, entry angle"""
        self.speed, self.dist, self.time, self.entry, self.slowest, self.slowest_index = [], [], [], [], float('nan'), 0
        v = float('nan')
        for i in range(self.TABLE):
            d = self.TABLE_NEAR + self.TABLE_STEP * i
            v = self.exact_speed(d, v)
            if not v == v:
                if self.dist:
                    break
                continue
            r = self.height_at(v, d)
            self.speed.append(v)
            self.dist.append(d)
            self.entry.append(r[1])
            self.time.append(r[2])
            if v < self.speed[self.slowest_index]:
                self.slowest_index = len(self.speed) - 1
        if not self.dist:
            return
        m = self.slowest_index
        self.slowest = self.speed[m]
        if 0 < m < len(self.speed) - 1:
            a, b, c = self.speed[m - 1], self.speed[m], self.speed[m + 1]
            if a - 2 * b + c > 0:
                self.slowest = b - (a - c) * (a - c) / (8 * (a - 2 * b + c))

    def _look_up(self, table, d):
        if len(self.dist) < 3 or not (self.dist[0] <= d <= self.dist[-1]):
            return float('nan')
        i = min(len(self.dist) - 3, int((d - self.dist[0]) / self.TABLE_STEP))
        u = (d - self.dist[i]) / self.TABLE_STEP
        return table[i] + u * (table[i + 1] - table[i]) + 0.5 * u * (u - 1) * (table[i + 2] - 2 * table[i + 1] + table[i])

    def still_speed(self, d, time=False):
        """launch speed of a still shot that is at the aim height d away (or its flight time)"""
        return self._look_up(self.time if time else self.speed, d)

    def still_entry(self, d):
        """its vertical angle there, deg, + = rising"""
        return self._look_up(self.entry, d)

    def still_distance(self, speed, near=float('nan')):
        """one speed can be two distances: the one nearest near (no near: the far one)"""
        if len(self.dist) < 3 or not speed >= self.UNDER_SLOWEST * self.slowest:
            return float('nan')
        m, last = self.slowest_index, len(self.dist) - 1
        if speed <= self.speed[m]:
            return self.dist[m]

        def branch(end):
            if m == end or not speed <= self.speed[end]:
                return float('nan')
            lo, hi = self.dist[m], self.dist[end]
            for _ in range(24):
                mid = 0.5 * (lo + hi)
                if self._look_up(self.speed, mid) < speed:
                    lo = mid
                else:
                    hi = mid
            return 0.5 * (lo + hi)
        far, close = branch(last), branch(0)
        if not close == close:
            return far
        if not far == far:
            return close if near == near or m == last else float('nan')
        return close if near == near and abs(close - near) < abs(far - near) else far


_FLIGHTS = {}


def flight(angle_deg=None, exit_height=None):
    key = (angle_deg, exit_height)
    if key not in _FLIGHTS:
        _FLIGHTS[key] = Flight(angle_deg, exit_height)
    return _FLIGHTS[key]


class Cell:
    """One CELL tipped up. Scoring-side cells (y > 72) open toward +y, audience-side ones toward -y; the opening leans back 30 deg, peak toward the pivot."""

    def __init__(self, name, x, y):
        self.name = name
        out = 1.0 if y > 72 else -1.0
        t = math.radians(HIVE_TILT_DEG)
        self.u = (1.0, 0.0, 0.0)                                    # across the opening (field x)
        self.h = (0.0, -out * math.sin(t), math.cos(t))             # up the opening, toward the peak
        self.n = (0.0, out * math.cos(t), math.sin(t))              # out of the opening
        cz = OPENING_BOTTOM_Z + AIM_H * math.cos(t)
        self.center = (x, y, cz)
        self.bottom = (x, y + out * AIM_H * math.sin(t), OPENING_BOTTOM_Z)

    def local(self, p):
        d = [p[k] - self.bottom[k] for k in range(3)]
        return dot(d, self.u), dot(d, self.h), dot(d, self.n)


def dot(a, b):
    return a[0] * b[0] + a[1] * b[1] + a[2] * b[2]


def inside(u, h, margin):
    """ball center at (u, h) on the opening: inside the pentagon by at least margin (the ball's radius) from every edge"""
    n = len(PENTAGON)
    for k in range(n):
        x0, y0 = PENTAGON[k]
        x1, y1 = PENTAGON[(k + 1) % n]
        ex, ey = x1 - x0, y1 - y0
        # inward normal of a counterclockwise polygon
        nx, ny = -ey, ex
        length = math.hypot(nx, ny)
        if ((u - x0) * nx + (h - y0) * ny) / length < margin:
            return False
    return True


def crossing(cell, turret, exit_height, angle_deg, speed):
    """where the ball (Flight: drag, backspin lift) first crosses the opening's plane coming in from the front: (u, h, z, velocity) or None"""
    cx, cy, _ = cell.center
    psi = math.atan2(cy - turret[1], cx - turret[0])
    p = flight(angle_deg, exit_height).to_plane(speed, psi, turret, cell.bottom, cell.n)
    if p is None:
        return None
    u, h, _ = cell.local(p)
    return u, h, p[2], p[3:6]


def center_speed(cell, turret, exit_height, angle_deg):
    cx, cy, _ = cell.center
    return flight(angle_deg, exit_height).still_speed(math.hypot(cx - turret[0], cy - turret[1]))


def window(cell, turret, exit_height=None, angle_deg=None, radius=POLLEN_DIAMETER / 2):
    """(lo, hi): ratios of the aim-point-hit speed that still go in (ball clear of every edge). NaN if none.
    Also the approach angle off straight-on (deg) and the center-hit speed (in/s)."""
    if angle_deg is None or exit_height is None:
        a, rise = shot_constants()
        angle_deg = a if angle_deg is None else angle_deg
        exit_height = cell.center[2] - rise if exit_height is None else exit_height
    v0 = center_speed(cell, turret, exit_height, angle_deg)
    cx, cy, _ = cell.center
    approach = math.degrees(math.atan2(abs(cx - turret[0]), abs(cy - turret[1])))
    if not v0 == v0:
        return float('nan'), float('nan'), approach, v0

    def ok(r):
        c = crossing(cell, turret, exit_height, angle_deg, v0 * r)
        if c is None:
            return False
        u, h, _, vel = c
        # a rising ball comes at the bottom lip on a slant: its center has to cross higher to clear it
        if vel[2] > 0:
            into, up = -dot(vel, cell.n), dot(vel, cell.h)
            if h * into < radius * math.hypot(into, up):
                return False
        return inside(u, h, radius)
    if not ok(1.0):
        return float('nan'), float('nan'), approach, v0

    def edge(direction):
        lo, hi = 1.0, 1.0 + direction * 0.3
        for _ in range(20):
            mid = 0.5 * (lo + hi)
            if ok(mid):
                lo = mid
            else:
                hi = mid
        return lo
    return edge(-1), edge(1), approach, v0


def cells():
    return {k: Cell(k, x, y) for k, (x, y) in field_goals().items()}


def cmd_window(a):
    cell = cells()[a.goal]
    lo, hi, approach, v0 = window(cell, (a.x, a.y), a.exit_height, a.angle)
    d = math.hypot(cell.center[0] - a.x, cell.center[1] - a.y)
    print('%s from (%.1f, %.1f): %.1f in away, %.0f deg off straight-on, center hit at %.0f in/s' % (a.goal, a.x, a.y, d, approach, v0))
    print('goes in from %.1f%% slow to %.1f%% fast' % (100 * (1 - lo), 100 * (hi - 1)))
    for r in (lo, 1.0, hi):
        c = crossing(cell, (a.x, a.y), a.exit_height or cell.center[2] - shot_constants()[1], a.angle or shot_constants()[0], v0 * r)
        if c:
            print('  x%.3f crosses the opening %.1f in across, %.1f in up (peak 14, shoulders 7.61)' % (r, c[0], c[1]))


def cmd_map(a):
    from PIL import Image, ImageDraw, ImageFont
    cell = cells()[a.goal]
    out = 1 if cell.center[1] > 72 else -1
    scale = 6
    im = Image.new('RGB', (144 * scale, 144 * scale + 40), 'white')
    d = ImageDraw.Draw(im)
    f = ImageFont.load_default(size=13)
    worst = 0.08
    for gx in range(2, 144, 4):
        for gy in range(2, 144, 4):
            if (gy - 72) * out < 8:
                continue
            lo, hi, approach, _ = window(cell, (gx, gy))
            if lo != lo:
                col = (120, 120, 120)
            else:
                # green = room long, red = little room long
                room = max(0.0, min(1.0, (hi - 1) / worst))
                col = (int(255 * (1 - room)), int(200 * room), 40)
            x0, y0 = gx * scale - 2 * scale, (144 - gy) * scale - 2 * scale
            d.rectangle((x0, y0, x0 + 4 * scale - 1, y0 + 4 * scale - 1), fill=col)
            if lo == lo and gx % 12 == 2 and gy % 12 == 2:
                d.text((x0 + 1, y0 + 2), '+%.0f' % (100 * (hi - 1)), fill='white', font=f)
                d.text((x0 + 1, y0 + 12), '-%.0f' % (100 * (1 - lo)), fill='white', font=f)
    cx, cy, _ = cell.center
    d.rectangle((cx * scale - 10 * scale, (144 - cy) * scale - 3, cx * scale + 10 * scale, (144 - cy) * scale + 3), fill='black')
    d.text((6, 144 * scale + 4), '%s: %% faster (top) / slower (bottom) than a center hit that still goes in. Red = little room long. Grey = no way in.' % a.goal, fill='black', font=f)
    d.text((6, 144 * scale + 20), 'audience at the bottom; launch %.0f deg; drag + backspin lift (Flight)' % shot_constants()[0], fill='black', font=f)
    im.save(a.o)
    print(a.o)


def flywheel_table():
    src = open(SHOOTER, encoding='utf-8').read()

    def lst(name):
        return [float(x) for x in re.search(r'%s\s*=\s*new ArrayList<>\(Arrays\.asList\(([^)]*)\)\)' % name, src).group(1).split(',')]
    return lst('FLYWHEEL_DISTANCES'), lst('FLYWHEEL_VELOCITIES')


def cmd_fit_angle(a):
    """the launch angle that makes the launch speed most nearly proportional to the wheel speed over the flywheel table"""
    ds, vs = flywheel_table()
    print('flywheel table: %s' % ', '.join('%.0f in %.0f' % dv for dv in zip(ds, vs)))
    for physics in (False, True):
        best = None
        for k in range(int((a.max - a.min) / a.step) + 1):
            ang = a.min + k * a.step
            f = Flight(ang, physics=physics, table=False)
            s = [f.exact_speed(d) for d in ds]
            if any(x != x for x in s):
                continue
            r = [si / vi for si, vi in zip(s, vs)]
            mean = sum(r) / len(r)
            cv = math.sqrt(sum((x - mean) ** 2 for x in r) / len(r)) / mean
            if best is None or cv < best[0]:
                best = (cv, ang, mean, s)
        if best is None:
            print('%s: no angle reaches every table distance' % ('physics' if physics else 'drag-free'))
            continue
        cv, ang, mean, s = best
        # surface speed of the wheel per wheel tick/s (the table is wheel ticks/s, 28 a turn)
        surface = 2 * math.pi * a.wheel_radius / 28
        print('%s: best launch angle %.1f deg (launch speed / wheel speed spread %.2f%%); launch speed = %.4f in/s per tick/s = %.2f of the wheel surface'
              % ('physics (drag, backspin lift)' if physics else 'drag-free', ang, 100 * cv, mean, mean / surface))
        print('   launch speeds: %s' % ', '.join('%.0f' % x for x in s))


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = p.add_subparsers(dest='cmd', required=True)
    s = sub.add_parser('fit-angle', help='launch angle that best explains the flywheel table, drag-free and with physics')
    s.add_argument('--min', type=float, default=55)
    s.add_argument('--max', type=float, default=85)
    s.add_argument('--step', type=float, default=0.5)
    s.add_argument('--wheel-radius', type=float, default=1.42, help='flywheel wheel radius, in (72 mm wheels; check the CAD)')
    s.set_defaults(f=cmd_fit_angle)
    s = sub.add_parser('window')
    s.add_argument('x', type=float)
    s.add_argument('y', type=float)
    s.add_argument('--goal', default='RED_SCORING')
    s.add_argument('--angle', type=float)
    s.add_argument('--exit-height', type=float)
    s.set_defaults(f=cmd_window)
    s = sub.add_parser('map')
    s.add_argument('--goal', default='RED_SCORING')
    s.add_argument('-o', default='cell_window_map.png')
    s.set_defaults(f=cmd_map)
    a = p.parse_args()
    a.f(a)


if __name__ == '__main__':
    main()
