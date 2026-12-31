"""Truth for the flight tests. Its own physics (knuckle force, dying spin, balls that differ, walls that throw a ball back), nothing from shotcam.flight.
Never tuned to help the program (TESTING.md)."""
import math
from dataclasses import dataclass

import numpy as np

from shotcam import geom
from shotcam.types import Evidence, Launch
from tests import fakes

G, BR, DEPTH = fakes.G, geom.BALL_R, geom.FIELD['depth']
WALL = 45.3  # in from the aim point back to where the field's wall stops the robot
FRAME = 1 / 30


def least_side(dist):
    return np.degrees(np.arccos(min(1.0, WALL / dist)))


@dataclass
class Shot:
    t0: float
    t: np.ndarray
    X: np.ndarray
    slow: np.ndarray  # True: lies or crawls, no flying ball for the net
    tc: float  # free flight through the opening's plane; nan: never
    u: float
    h: float
    v: float
    end: str  # in | out | bounced
    touch: float  # first contact, nan: none


def walls(op, c):
    """ball centre (u, h, n) -> [(distance, outward unit vector)] to the CELL's 5 plates and its back"""
    out = []
    for i in range(5):
        a, b = op.poly[i], op.poly[(i + 1) % 5]
        e = b - a
        s = np.clip(((c[:2] - a) @ e) / (e @ e), 0, 1)
        q = np.array([*(a + s * e), np.clip(c[2], 0, DEPTH)])
        out.append(c - q)
    back = np.array([c[0], c[1], DEPTH])
    if inside(op, c[:2]):
        out.append(c - back)
    d = [np.linalg.norm(v) for v in out]
    return [(x, v / (x + 1e-9)) for x, v in zip(d, out)]


def inside(op, p):
    for i in range(5):
        a, b = op.poly[i], op.poly[(i + 1) % 5]
        if (b[0] - a[0]) * (p[1] - a[1]) - (b[1] - a[1]) * (p[0] - a[0]) < 0:
            return False
    return True


def throw(rng, op, start, az, el, v, t0, mass=.0249, cd=.45, cl=.17, knuckle=.03, bounce=None, dt=.002, t_end=1.35):
    k = .5 * 1.204 * np.pi * .03556 ** 2 / mass * .0254
    side, spin = np.array([np.sin(az), -np.cos(az), 0]), .8 * v / BR
    wob, wf, wp = rng.normal(size=3) * knuckle, 10 * rng.random(), 6.28 * rng.random(3)
    e = rng.uniform(.3, .7) if bounce is None else bounce
    M = np.stack([op.U, op.H, op.N])

    (sx, sy, _), (w1, w2, w3), (p1, p2, p3) = side.tolist(), wob.tolist(), wp.tolist()
    full = 1 - math.exp(-.8 / .3)

    def acc(t, V):
        x, y, z = V
        s = math.sqrt(x * x + y * y + z * z)
        c = k * s * cl * (1 - math.exp(-BR * spin * math.exp(-t / 3) / (s + 1e-9) / .3)) / full
        d, q = -k * cd * s, k * s * s
        return np.array([d * x + c * sy * z + q * w1 * math.sin(wf * t + p1), d * y - c * sx * z + q * w2 * math.sin(wf * t + p2),
                         d * z + c * (sx * y - sy * x) + q * w3 * math.sin(wf * t + p3) - G])

    def go(solid, end):
        x, V = np.array(start, float), v * np.array([np.cos(el) * np.cos(az), np.cos(el) * np.sin(az), np.sin(el)])
        T, X, S, tc, uh, went, first, calm = [], [], [], np.nan, (np.nan, np.nan), False, np.nan, 0
        n0 = (x - op.bottom) @ op.N
        for i in range(int(end / dt) + 1):
            t = i * dt
            T.append(t), X.append(x), S.append(V @ V < 625)
            calm = calm + 1 if S[-1] and went else 0
            if calm > 60:  # it lies
                continue
            a = acc(t, V)
            a2 = acc(t + dt, V + dt * a)
            y = x + dt * V + dt * dt / 2 * a
            V = V + dt / 2 * (a + a2)
            c = M @ (y - op.bottom)
            if np.isnan(tc) and n0 < 0 <= c[2]:
                f = -n0 / (c[2] - n0)
                q = M @ (x + f * (y - x) - op.bottom)
                tc, uh = t + f * dt, (q[0], q[1])
                if not solid:
                    break
            n0 = c[2]
            if solid and abs(c[2]) < 16 and abs(c[0]) < 14 and -4 < c[1] < 17:
                went |= c[2] > 1.5 and inside(op, c[:2])
                for d, m in walls(op, c):
                    if d < BR:
                        m = M.T @ m
                        vn = V @ m
                        if vn < 0:
                            V = V - (1 + e) * vn * m
                            V = V - .15 * (V - (V @ m) * m)
                            first = t if np.isnan(first) else first
                        y = y + (BR - d) * m
            if y[2] < BR:
                y, V = np.array([y[0], y[1], BR]), np.array([V[0] * .7, V[1] * .7, abs(V[2]) * .4])
            x = y
        c = M @ (x - op.bottom)
        return np.array(T), np.array(X), np.array(S), tc, uh, first, 'in' if 0 < c[2] < DEPTH and inside(op, c[:2]) else 'bounced' if went else 'out'

    T, X, S, tc, uh, first, end = go(True, t_end)
    if not first > tc:  # a rim met on the way changes the crossing: u, h, tc are those of the free flight
        *_, tc, uh, _, _ = go(False, .9)
    return Shot(t0, T, X, S, tc, *uh, v, end, first)


@dataclass
class World:
    pose: object
    launch: Launch  # as the program is told it
    true: Launch
    op: object
    shots: list
    cd: float
    cl: float


def right_speed(launch, op, cd, cl, mass):
    """speed that meets the aim point"""
    k, lo, hi, a, b = .0249 / mass, 150., 420., None, None
    for _ in range(22):
        m = (lo + hi) / 2 if a is None or b is None else lo + (hi - lo) * min(.9, max(.1, a / (a - b)))
        t, X, V = fakes.flight(launch.turret, launch.aim_deg, 59., m, cd * k, cl * k, dt=.01)
        c = fakes.crossing(op, t, X)
        e = -30. if c is None else c[2] - geom.AIM_H
        if abs(e) < .02:
            return m
        lo, a, hi, b = (m, e, hi, b) if e < 0 else (lo, a, m, e)
    return m


def world(rng, dist, side=1, n=4, gap=(.1, .9), guess=1., aim_h=0., speed_sd=.02, odo=1., camera=(-50., 100., 45.), f=1274., row_s=.02, color='red', end='scoring', least=None, pose=None, air=None):
    """a burst of n balls. side: +1 = robot on the +x side of straight on. guess: v_guess / truth. aim_h: speed off, share"""
    pose = pose or fakes.true_pose(camera=camera, target=(66., 96., 42.), f=f, row_s=row_s)
    op = geom.opening(color, end, pose.tilt[color])
    into = np.degrees(np.arctan2(op.N[1], op.N[0]))
    off = side * (least_side(dist) if least is None else least)
    aim = geom.aim_point(op)
    a = np.radians(into + off)
    air = air or dict(cd=rng.uniform(.36, .56), cl=rng.uniform(-.6, .35), mass=rng.uniform(.0235, .0262), z=11.6 + rng.normal(0, .25))  # one shooter, one box of balls
    cd, cl, mass = air['cd'], air['cl'], air['mass']
    start = np.array([*(aim[:2] - dist * np.array([np.cos(a), np.sin(a)])), air['z']])
    true = Launch(start, into + off, dist, 1450., 0., (0, 0))
    true.v_guess = v = right_speed(true, op, cd, cl, mass)
    t0 = .3 + np.concatenate([[0], np.cumsum(rng.uniform(*gap, n - 1))]) + rng.uniform(0, FRAME)
    shots = [throw(rng, op, start, a + np.radians(rng.normal(0, .8)), np.radians(59 + rng.normal(0, 2.1)), v * (1 + aim_h + rng.normal(0, speed_sd)), s, mass,
                   cd * (1 + rng.normal(0, .06)), cl * (1 + rng.normal(0, .15))) for s in t0]
    told = Launch(start * [1, 1, 0] + [rng.normal(0, odo), rng.normal(0, odo), 11.6], into + off + rng.normal(0, .6), dist + rng.normal(0, odo), 1450., v * guess,
                  (t0[0] - rng.uniform(.05, .2), t0[-1] + rng.uniform(.03, .15)))
    return World(pose, told, true, op, shots, cd, cl)


class Eyes(fakes.FakeEyes):
    """FakeEyes that also knows balls that lie still, a walking clump, frames that never came, and evidence that is weak instead of absent"""

    def __init__(self, w, miss=.5, false=10., clump=3, weak=0., jitter=0., blur_px=.7, seed=0, late_miss=None, lost=0., cell_miss=None):
        super().__init__(w.pose, [], miss, false, blur_px, seed=seed)
        self.w, self.clump, self.weak, self.jitter, self.late, self.lost, self.cell = w, clump, weak, jitter, late_miss, lost, cell_miss

    def see(self, box, stamps=None):
        x0, y0, bw, bh = box
        w, r = self.w, self.rng
        stamps = np.arange(0, w.shots[-1].t0 + 1.35, FRAME) if stamps is None else stamps
        ev = self.evidence(stamps, box)
        self.marks, self.frames = [0] * len(w.shots), [0] * len(w.shots)  # before the crossing: seen, could have been
        c = np.array([x0 + r.random() * bw, y0 + r.random() * bh])
        v = r.normal(size=2) * [10, 2]
        for k, s in enumerate(stamps):
            for j, b in enumerate(w.shots):
                q = self.ball_px(b.t0, b.t, b.X, s)
                if q is None:
                    continue
                i = min(len(b.t) - 1, int((s + geom.row_time(w.pose, q[1]) - b.t0) / .002))
                miss = self.miss if self.late is None or np.isnan(b.tc) or b.t[i] < b.tc else self.late
                if self.cell is not None and 0 < (b.X[i] - w.op.bottom) @ w.op.N < DEPTH and inside(w.op, np.array([(b.X[i] - w.op.bottom) @ w.op.U, (b.X[i] - w.op.bottom) @ w.op.H])):
                    miss = self.cell  # behind plastic, in glare: a ball in the CELL is hardly seen
                if b.slow[i]:
                    continue
                early = b.t[i] < (b.tc if np.isfinite(b.tc) else .6)
                self.frames[j] += early
                top = r.uniform(2, 6)
                if r.random() < miss:
                    if not self.weak:
                        continue
                    top = r.uniform(-1, self.weak)
                self.marks[j] += early
                self.put(ev, k, q[0] + r.normal(0, self.blur), q[1] + r.normal(0, self.blur), q[2], top)
            c += v
            for _ in range(r.binomial(self.clump, .7) if self.clump else 0):
                self.put(ev, k, *(c + 18 * r.normal(size=2)), 10, r.uniform(0, 5))
        ev.t[:] = ev.t + r.normal(0, self.jitter, len(ev.t))
        ev.seen[r.random(len(ev.t)) < self.lost] = False
        return ev

    @staticmethod
    def put(ev, k, x, y, rad, top):
        st, (_, h, w) = ev.stride, ev.L.shape
        cx, cy = (x - ev.x0) / st, (y - ev.y0) / st
        for j in range(max(0, int(cy) - 3), min(h, int(cy) + 4)):
            for i in range(max(0, int(cx) - 3), min(w, int(cx) + 4)):
                v = top - 1.2 * ((i + .5 - cx) ** 2 + (j + .5 - cy) ** 2)
                if v > ev.L[k, j, i]:
                    ev.L[k, j, i], ev.dx[k, j, i], ev.dy[k, j, i], ev.rad[k, j, i] = v, x - ev.x0 - (i + .5) * st, y - ev.y0 - (j + .5) * st, rad


def several(f, jobs):
    """in 2 processes: worlds are slow to make"""
    from concurrent.futures import ProcessPoolExecutor
    with ProcessPoolExecutor(2) as ex:
        return list(ex.map(f, jobs))


def match(found, shots, within=.05):
    """launch times paired one to one -> [(i found, j shot)], lost, ghosts. Only balls that flew to the plane count"""
    pairs, left = [], list(range(len(found)))
    for j, s in enumerate(shots):
        near = [i for i in left if abs(found[i] - s.t0) < within]
        if near:
            i = min(near, key=lambda i: abs(found[i] - s.t0))
            pairs.append((i, j)), left.remove(i)
    return pairs, len(shots) - len(pairs), len(left)


def moved_pose(pose, e, cov=None):
    """e: rotation (rad, camera frame), t, ln f, k1 added"""
    w = e[:3]
    K = np.array([[0, -w[2], w[1]], [w[2], 0, -w[0]], [-w[1], w[0], 0]])
    U, _, Vt = np.linalg.svd(np.eye(3) + K)
    c = pose.cal
    cal = type(c)(**{**vars(c), 'f': c.f * np.exp(e[6]), 'k1': c.k1 + e[7]})
    return type(pose)(**{**vars(pose), 'R': U @ Vt @ pose.R, 't': pose.t + e[3:6], 'cal': cal, 'cov': pose.cov if cov is None else cov})


def pose_error(pose, op, size=1.):
    """covariance of a pose solved from the HIVE's 40 rim corners: 1 px a corner, each .15 in off its place, focal +-1.5 %, k1 +-.01"""
    X = geom.corners44(pose.tilt)[:40]
    xy, z = geom.project(pose, X)
    sd = np.sqrt(1 + (.15 * pose.cal.f / z) ** 2)
    J = []
    for k in range(8):
        e = np.zeros(8)
        e[k] = 1e-5
        J.append(((geom.project(moved_pose(pose, e), X)[0] - xy) / 1e-5 / sd[:, None]).ravel())
    J = np.array(J).T
    return size ** 2 * np.linalg.inv(J.T @ J + np.diag([0, 0, 0, 0, 0, 0, .015 ** -2, .01 ** -2]))
