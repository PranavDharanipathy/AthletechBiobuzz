"""Stand-ins so nobody waits for anybody. Truth here is simple on purpose; the real test worlds are in rehearse/."""
import numpy as np

from shotcam import geom
from shotcam.types import Ball, Cal, Evidence, Launch, Pose, Table

G = 386.09
AREA_K = 0.5 * 1.204 * np.pi * 0.03556 ** 2 / 0.0249 * 0.0254  # 1/in for Cd 1


def true_pose(camera=(-50.0, 100.0, 45.0), target=(59.26, 72.0, 48.0), f=1274.0, k1=0.0, row_s=0.020, tilt=None, roll=0.0):
    tilt = tilt or {'red': 30.0, 'blue': -30.0}
    R, t = geom.look_at(camera, target, roll)
    up = {c: 'scoring' if v > 0 else 'audience' for c, v in tilt.items()}
    return Pose(R, t, Cal('fake', f, 5, k1, 0.003, row_s, 0.001, 'truth'), tilt, up, support=1, rms=0.3, margin=0.5, feet_px=1.0, ok=True)


def flight(start, aim_deg, elev_deg, speed, cd=0.45, cl=0.17, dt=0.002, t_end=1.6):
    """-> t [K], X [K,3], V [K,3]. Lift square to the velocity, up"""
    a, e = np.radians([aim_deg, elev_deg])
    x, v = np.array(start, float), speed * np.array([np.cos(e) * np.cos(a), np.cos(e) * np.sin(a), np.sin(e)])
    side = np.array([np.sin(a), -np.cos(a), 0])
    T, X, V = [0.0], [x], [v]

    def acc(v):
        s = np.linalg.norm(v)
        return -AREA_K * cd * s * v + AREA_K * cl * s * np.cross(side, v) - [0, 0, G]

    while T[-1] < t_end and x[2] > 1.4:
        k1 = acc(v)
        k2 = acc(v + dt * k1)
        x, v = x + dt * v + dt * dt / 2 * k1, v + dt / 2 * (k1 + k2)
        T.append(T[-1] + dt), X.append(x), V.append(v)
    return np.array(T), np.array(X), np.array(V)


def shot(dist=54.0, color='red', end='scoring', speed=None, elev=59.0, side_deg=0.0, tilt=None, **kw):
    """a launch dist in from the aim point and its flight. speed None: the one that meets the aim point"""
    tilt = tilt or {'red': 30.0, 'blue': -30.0}
    op = geom.opening(color, end, tilt[color])
    aim = geom.aim_point(op)
    into = np.degrees(np.arctan2(op.N[1], op.N[0])) + side_deg
    d = np.array([np.cos(np.radians(into)), np.sin(np.radians(into))])
    start = np.array([*(aim[:2] - dist * d), 11.6])

    def height(s):
        t, X, V = flight(start, into, elev, s, **kw)
        c = crossing(op, t, X)
        return -99 if c is None else c[2]

    if speed is None:
        lo, hi = 150.0, 420.0
        for _ in range(40):
            mid = (lo + hi) / 2
            lo, hi = (mid, hi) if height(mid) < geom.AIM_H else (lo, mid)
        speed = (lo + hi) / 2
    t, X, V = flight(start, into, elev, speed, **kw)
    return Launch(start, into, dist, speed / 0.18, speed, (0.0, 1.0)), op, (t, X, V)


def crossing(op, t, X):
    """(t, u, h) where the path first meets the opening's plane from outside"""
    n = (X - op.bottom) @ op.N
    i = np.flatnonzero((n[:-1] < 0) & (n[1:] >= 0))
    if not len(i):
        return None
    i = i[0]
    a = -n[i] / (n[i + 1] - n[i])
    p = X[i] + a * (X[i + 1] - X[i]) - op.bottom
    return t[i] + a * (t[i + 1] - t[i]), float(p @ op.U), float(p @ op.H)


class FakeEyes:
    """evidence straight from truth: paths = [(t0 laptop s, t, X)]"""

    def __init__(self, pose, paths, miss=0.05, false=2.0, blur_px=0.7, stride=4, seed=0):
        self.pose, self.paths, self.miss, self.false, self.blur, self.stride = pose, paths, miss, false, blur_px, stride
        self.rng = np.random.default_rng(seed)

    def ball_px(self, t0, t, X, stamp):
        """the row a ball is in decides when it is exposed: a few rounds"""
        y = 540.0
        for _ in range(4):
            s = stamp + geom.row_time(self.pose, y) - t0
            if s < 0 or s > t[-1]:
                return None
            p = np.array([np.interp(s, t, X[:, k]) for k in range(3)])
            (x, y), z = geom.project(self.pose, p)
            if not np.isfinite(x):
                return None
        return x, y, self.pose.cal.f * geom.BALL_R / z

    def evidence(self, stamps, box):
        x0, y0, w, h = box
        st, N = self.stride, len(stamps)
        L = self.rng.normal(-1.3, 0.15, (N, h // st, w // st)).clip(-1.5, 6)
        dx, dy, rad = (np.zeros_like(L) for _ in range(3))

        def put(k, x, y, r, top):
            cx, cy = (x - x0) / st, (y - y0) / st
            for j in range(int(cy) - 3, int(cy) + 4):
                for i in range(int(cx) - 3, int(cx) + 4):
                    if 0 <= j < h // st and 0 <= i < w // st:
                        d2 = (i + .5 - cx) ** 2 + (j + .5 - cy) ** 2
                        v = top - d2 * 1.2
                        if v > L[k, j, i]:
                            L[k, j, i], dx[k, j, i], dy[k, j, i], rad[k, j, i] = v, x - x0 - (i + .5) * st, y - y0 - (j + .5) * st, r

        for k, s in enumerate(stamps):
            for path in self.paths:
                q = self.ball_px(*path, s)
                if q and self.rng.random() > self.miss:
                    put(k, q[0] + self.rng.normal(0, self.blur), q[1] + self.rng.normal(0, self.blur), q[2], self.rng.uniform(2, 6))
            for _ in range(self.rng.poisson(self.false)):
                put(k, x0 + self.rng.uniform(0, w), y0 + self.rng.uniform(0, h), 10, self.rng.uniform(0, 5))
        return Evidence(np.asarray(stamps, float), x0, y0, st, L.astype('f2'), dx.astype('f4'), dy.astype('f4'), rad.astype('f4'), np.ones(N, bool))


def fake_ball(h=7.61, u=0.0, dist=54.0, p_in=1.0, **kw):
    d = dict(t0=0.0, u=u, h=h, cov=np.diag([.25, .25]), h_img=h, dist=dist, dist_sd=.7, v=262.0, elev=59.0, marks=[], possible=14, rms=.8, thrown=0.0, score=50.0,
             p_in=p_in, outcome='in' if p_in and p_in > .5 else 'out')
    return Ball(**{**d, **kw})


class FakeTuner:
    def __init__(self):
        self.n = 0

    def add(self, burst):
        self.n += 1

    def table(self):
        d = np.arange(33, 72.1, 1.5)
        v = 1430 + 0.55 * (d - 50) ** 2
        return Table(d, v, np.full(27, .93), np.full(27, .85), .05, self.n)

    def next(self):
        plan = [(45, 1), (66, 1), (36, 1), (54, 1.035)]
        d, k = plan[min(self.n, 3)]
        return d, k, 'learn', 'left'

    def verdict(self):
        return None

    def describe(self):
        return {'balls': 4 * self.n}


def fake_state(**kw):
    """one STATE line of the robot (Utility/ShotLink/SHOTLINK.md)"""
    s = {'v': 1, 'session': 'fake', 'n': 1, 't': 100.0, 'tx': 100.01, 'rx_seq': 0, 'rx_t': 0.0, 'alliance': 'RED', 'step': 'DRIVE', 'burst': 0, 'spent': 0, 'end': '',
         'x': 60.0, 'y': 130.0, 'h': 270.0, 'vx': 0.0, 'vy': 0.0, 'om': 0.0, 'tx_in': 60.0, 'ty_in': 130.0, 'turret': 0.0, 'turret_err': 0.1, 'dist': 45.0, 'phi': 0.0,
         'on': 1, 'still': 1, 'target': 1460.0, 'wheel': 1460.0, 'c1': 0.0, 'c2': 0.0, 'ct': 100.0, 'power': 0.4, 'contacts': 0, 'permit': 0, 'blocker': 0, 'open_t': 0.0,
         'trigger': 0.0, 'pad_ms': 30, 'battery': 12.6, 'top': 2250, 'pose_age': 10.0, 'pose_in': 0, 'loop_ms': 28.0, 'fault': '', 'line': '', 'table_saved': 0,
         'table_bad': '', 'echo_id': 0, 'echo': []}
    return {**s, **kw}
