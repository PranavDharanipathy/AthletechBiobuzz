"""Ball flights: kernel, fit, crossing, outcome, session fit, forecast (vision/notes/DESIGN.md 6).
A ball is b[9] = x y z v elev az cd cl t0; its fit is p[9] = changes of ln v, elev, az, t0, ln cd, cl, ex, ey, ez."""
import ctypes
from dataclasses import dataclass, field, replace
from types import SimpleNamespace

import cv2
import numpy as np

from . import geom
from .kernel.load import load
from .types import Ball, Launch, Mark, Opening

AREA_K = 0.5 * 1.204 * np.pi * 0.03556 ** 2 / 0.0249 * 0.0254  # 1/in for Cd 1: 24.9 g, 2.8 in
ELEV, CD, CL, EXIT_Z = np.radians(59.0), 0.45, 0.0, 11.6  # lift: + holds the ball up. 88 real shots: -.13, .28 from robot to robot
SD = np.array([.08, np.radians(3), np.radians(1.5), .03, .30, .25, 1.0, 1.0, 0.4])  # prior of one ball round the robot's aim: turret gate 1.5 deg, odometry 1 in
PX, JIT = 1.2, .002  # noise to start from; every ball then measures its own
P = ctypes.POINTER(ctypes.c_double)


class _Ev(ctypes.Structure):
    _fields_ = [('n', ctypes.c_int), ('h', ctypes.c_int), ('w', ctypes.c_int), ('x0', ctypes.c_double), ('y0', ctypes.c_double), ('st', ctypes.c_double)] + [
        (k, ctypes.c_void_p) for k in ('L', 'dx', 'dy', 't', 'seen')]


def _load():
    k = load('flight')
    k.set_air.argtypes = [ctypes.c_double]
    k.set_air(AREA_K)
    k.fitball.restype = k.walk.restype = ctypes.c_double
    return k


lib = _load()


def _d(a):
    return a.ctypes.data_as(P)


def _c(a):
    return np.ascontiguousarray(a, float)


def cam15(pose):
    c = pose.cal
    return np.concatenate([pose.R.ravel(), pose.t, [c.f, c.k1, c.row_s]]).astype(float)


def plane6(op):
    return np.concatenate([op.bottom, op.N]).astype(float)


@dataclass
class Air:
    """what a burst or a session has learned about this shooter; the prior until then"""
    gain: float = 1.0  # launch speed / guess
    elev: float = ELEV
    cd: float = CD
    cl: float = CL
    z: float = 0.0  # exit height above the robot's own number
    sd: np.ndarray = field(default_factory=lambda: SD.copy())
    px: float = PX
    jit: float = JIT
    note: dict = field(default_factory=dict)


def nominal(launch, air=None, t0=0.0):
    a = air or Air()
    x, y, z = launch.turret
    return np.array([x, y, z + a.z, launch.v_guess * a.gain, a.elev, np.radians(launch.aim_deg), a.cd, a.cl, t0])


def applied(b, p):
    p = _c(np.atleast_2d(p))
    q = np.zeros_like(p)
    lib.applied(len(p), _d(_c(b)), _d(p), _d(q))
    return q


def params(b, q):
    """the p that turns b into q"""
    return np.array([np.log(q[3] / b[3]), q[4] - b[4], q[5] - b[5], q[8] - b[8], np.log(q[6] / b[6]), q[7] - b[7], q[0] - b[0], q[1] - b[1], q[2] - b[2]])


def crossing(b, op):
    """[n, 9] -> t after launch (nan: never), u, h, X [n, 3], V [n, 3]"""
    b = _c(np.atleast_2d(b))
    o = np.zeros((len(b), 7))
    lib.crossings(len(b), _d(b), _d(plane6(op)), _d(o))
    X, V, t = o[:, 1:4], o[:, 4:], np.where(o[:, 0] < 0, np.nan, o[:, 0])
    u, h = (X - op.bottom) @ op.U, (X - op.bottom) @ op.H
    return t, np.where(np.isnan(t), np.nan, u), np.where(np.isnan(t), np.nan, h), X, V


def seen_path(b, pose, stamps):
    """[n, 9] -> [n, len(stamps), 4]: x, y, radius px, time since launch"""
    b, s = _c(np.atleast_2d(b)), _c(stamps)
    o = np.zeros((len(b), len(s), 4))
    lib.paths(len(b), _d(b), _d(cam15(pose)), len(s), _d(s), _d(o))
    return o


def points(b, t):
    b, t = _c(b), _c(t)
    o = np.zeros((len(t), 3))
    lib.points(_d(b), len(t), _d(t), _d(o))
    return o


class Maps:
    """evidence ready for the kernel. A frame that misses the ball must cost little: ln(miss + (1 - miss) e^L)"""

    def __init__(self, ev, miss=.35):
        self.ev = SimpleNamespace(x0=ev.x0, y0=ev.y0, stride=ev.stride)  # not ev itself: it holds these maps, and two that hold each other stay in memory
        self.L = np.log(miss + (1 - miss) * np.exp(np.asarray(ev.L, 'f4'))).astype('f4')
        self.L[~np.asarray(ev.seen, bool)] = 0
        self.dx, self.dy = np.ascontiguousarray(ev.dx, 'f4'), np.ascontiguousarray(ev.dy, 'f4')
        self.t, self.seen = _c(ev.t), np.ascontiguousarray(ev.seen, 'u1')
        n, h, w = self.L.shape
        self.c = _Ev(n, h, w, ev.x0, ev.y0, ev.stride, *(a.ctypes.data for a in (self.L, self.dx, self.dy, self.t, self.seen)))

    def walk(self, b, pose, tau0, tau1, r=10., grow=0., px=0., jit=0.):
        """best evidence near the path in each frame -> marks [n, 6]: x, y, L (-9: none), tau, path x, y; sum, frames over 0, possible frames"""
        o, c = np.zeros((len(self.t), 6)), (ctypes.c_int * 2)()
        s = lib.walk(_d(_c(b)), _d(cam15(pose)), ctypes.byref(self.c), *(ctypes.c_double(v) for v in (tau0, tau1, r, grow, px, jit)), _d(o), c)
        return o, s, c[0], c[1]


def solve(b, sd, p, cam, marks, jit, cauchy=3., rounds=12):
    """marks [m, 4]: stamp, x, y, px sd -> p, chi, weights, residuals [m, 2] (in sds: along, across), cov, J"""
    m = len(marks)
    p, w, r, cov, J = np.array(p, float), np.zeros(m), np.zeros((m, 2)), np.zeros((9, 9)), np.zeros((m, 2, 9))
    chi = lib.fitball(_d(_c(b)), _d(_c(sd)), _d(p), _d(cam), m, _d(_c(marks)), ctypes.c_double(jit), ctypes.c_double(cauchy), rounds, _d(w), _d(r), _d(cov), _d(J))
    return p, chi, w, r, cov, J


def whiten(b, p, cam, marks, jit):
    r = np.zeros((len(marks), 2))
    lib.whiten(_d(_c(b)), _d(_c(p)), _d(cam), len(marks), _d(_c(marks)), ctypes.c_double(jit), _d(r))
    return r


def maps_of(ev, miss=.35):
    m = getattr(ev, 'maps', None)
    if m is None:
        m = ev.maps = Maps(ev, miss)
    return m


SURE = np.log(.35 + .65 * .25 / .0204)  # Maps' value of a net that says p .2
Y_STEP = np.array([1e-4, 1e-4, 1e-4, 1e-4, 1e-3, 1e-3, 1e-2, 1e-2, 1e-2])
CAM_STEP = np.array([1e-5, 1e-5, 1e-5, 1e-2, 1e-2, 1e-2, 1e-5, 1e-4, 1e-4])


def turned(cam, k, d):
    """cam15 with number k of (rotation, t, ln f, k1, row_s) changed by d"""
    c = cam.copy()
    if k < 3:
        w = np.zeros(3)
        w[k] = d
        c[:9] = (cam[:9].reshape(3, 3) + np.cross(w, cam[:9].reshape(3, 3), axisb=0, axisc=0)).ravel()
    elif k < 6:
        c[6 + k] += d
    elif k == 6:
        c[12] *= np.exp(d)
    else:
        c[6 + k] += d
    return c


def pose_cov(pose):
    c = np.zeros((9, 9))
    c[:8, :8] = pose.cov
    c[8, 8] = pose.cal.row_sd ** 2
    return c


def aims(b, op):
    """[n, 9] -> [n, 3]: u, h at the opening, floor distance to the aim point"""
    b = np.atleast_2d(b)
    t, u, h, *_ = crossing(b, op)
    a = geom.aim_point(op)
    return np.stack([u, h, np.hypot(b[:, 0] - a[0], b[:, 1] - a[1])], -1)


def spread(b0, p, cov, J, w, cam, marks, jit, op, pose):
    """covariance of u, h, distance: the ball's own marks, then the camera's place, lens and row time"""
    P1 = p + np.diag(Y_STEP)
    y0 = aims(applied(b0, p), op)[0]
    Jy = ((aims(applied(b0, P1), op) - y0) / Y_STEP[:, None]).T
    r0 = whiten(b0, p, cam, marks, jit)
    Jc = np.stack([(whiten(b0, p, turned(cam, k, d), marks, jit) - r0).ravel() / d for k, d in enumerate(CAM_STEP)], -1)
    back = -cov @ (J.reshape(-1, 9) * np.repeat(w, 2)[:, None]).T @ Jc
    S = Jy @ back
    return Jy @ cov @ Jy.T + S @ pose_cov(pose) @ S.T, S


def noise(b0, p, cam, marks, w, base, jit0, n0=4.):
    """px across the path and s along it, from this ball's own residuals; a ball with few marks stays at the start values"""
    r = whiten(b0, p, cam, marks, 0.) * marks[:, 3:4]  # px
    k = marks[:, 3] / base
    q = applied(b0, p)[0]
    t = marks[:, 0] + marks[:, 2] / 1080 * cam[14] - q[8]
    X = points(q, np.concatenate([t, t + .002])) @ cam[:9].reshape(3, 3).T + cam[9:12]
    xy = X[:, :2] / X[:, 2:] * cam[12]
    speed = np.linalg.norm(xy[len(t):] - xy[:len(t)], axis=1) / .002
    use = max(0., 1 - 2.5 / max(3, len(marks)))  # the fit has eaten some of the spread
    s2 = (n0 * base ** 2 + (w * (r[:, 1] / k) ** 2).sum()) / (n0 + w.sum() * use)
    j2 = (n0 * jit0 ** 2 + (w * (r[:, 0] ** 2 - s2 * k * k) / speed ** 2).sum()) / (n0 + w.sum() * use)
    return float(np.clip(np.sqrt(s2), .4, 6)), float(np.sqrt(np.clip(j2, 2.5e-7, 4e-4)))


def height_by_picture(marks, tc, t0, u, pose, op):
    """the picture path against the line up the opening at u: no gravity, no drag, no start"""
    t = marks[:, 0] + geom.row_time(pose, marks[:, 2]) - t0 - tc
    k = t > -.26
    if k.sum() < 4 or t.max() < -.12:
        return float('nan')
    t, x = t[k], marks[k, 1:3]
    deg = 2 if k.sum() >= 5 else 1
    w = 1 / marks[k, 3]
    c = [np.polyfit(t, x[:, i], deg, w=w) for i in (0, 1)]
    s = np.linspace(-.08, .08, 161)
    path = np.stack([np.polyval(q, s) for q in c], -1)
    hs = np.array([-30., 40.])
    a, b = geom.project(pose, op.bottom + u * op.U + hs[:, None] * op.H)[0]
    e = (b - a) / np.linalg.norm(b - a)
    side = (path - a) @ [-e[1], e[0]]
    i = np.flatnonzero(side[:-1] * side[1:] <= 0)
    if not len(i):
        return float('nan')
    i = i[np.argmin(abs(s[i]))]
    v = path[i + 1] - path[i]
    if abs(v @ [-e[1], e[0]]) < .2 * np.linalg.norm(v):  # runs along the opening: no crossing to read
        return float('nan')
    f = side[i] / (side[i] - side[i + 1])
    q = path[i] + f * v
    hh = np.linspace(-30, 40, 1401)
    line = geom.project(pose, op.bottom + u * op.U + hh[:, None] * op.H)[0]
    return float(hh[np.argmin(((line - q) ** 2).sum(1))])


def fit(ev, pose, seed, launch, opening, air=None):
    """seed: what search.find gives, (b, score)"""
    air, maps, cam = air or Air(), maps_of(ev), cam15(pose)
    b, score = (seed[0], float(seed[1])) if isinstance(seed, tuple) else (seed, float('nan'))
    b = np.asarray(b, float)
    b0 = nominal(launch, air, b[8])
    p, sd = params(b0, b), air.sd.copy()
    sd[0] = max(sd[0], abs(p[0]) / 1.5)
    px, jit = air.px, air.jit
    marks, res = np.zeros((0, 4)), None
    for r in (14., 10., 10.):
        q = applied(b0, p)[0]
        tc = crossing(q, opening)[0][0]
        o, _, _, poss = maps.walk(q, pose, 0, (tc if np.isfinite(tc) else .9) - .004, r, 0, 2 * px, jit)
        k = np.flatnonzero(o[:, 2] > 0)
        if len(k) < 3:
            break
        base = air.px
        marks = np.column_stack([maps.t[k], o[k, 0], o[k, 1], px * np.where(o[k, 2] < SURE, 2, 1)])
        p, _, w, res, cov, J = solve(b0, sd, p, cam, marks, jit)
        px1, jit = noise(b0, p, cam, np.column_stack([marks[:, :3], marks[:, 3] / px * base]), w, base, air.jit)
        marks[:, 3] *= px1 / px
        px = px1
        p, _, w, res, cov, J = solve(b0, sd, p, cam, marks, jit, rounds=5)
    q = applied(b0, p)[0]
    nan = float('nan')
    ball = Ball(float(q[8]), nan, nan, np.full((2, 2), nan), nan, nan, nan, float(q[3]), float(np.degrees(q[4])), [], poss, nan, 1., score, grade='X')
    ball.b = q  # the whole flight, for outcome and together
    ball.seat = np.array([*launch.turret, launch.aim_deg, launch.v_guess, jit])
    ball.face = np.concatenate([opening.bottom, opening.U, opening.H, opening.N, opening.poly.ravel()]).astype(float)
    if res is None:
        ball.why = ['fewer than 3 marks']
        return ball
    ball.marks = [Mark(int(n), float(m[0] + geom.row_time(pose, m[2])), float(m[1]), float(m[2]), float(m[3])) for n, m in zip(k, marks)]
    ball.rms = float(np.sqrt((w[:, None] * (res * marks[:, 3:4]) ** 2).sum() / (2 * w.sum())))
    ball.thrown = float((w < .5).mean())
    tc = crossing(q, opening)[0][0]
    if not np.isfinite(tc):
        ball.why = ['never reaches the opening']
        return ball
    ball.u, ball.h, ball.dist = map(float, aims(q, opening)[0])
    C, _ = spread(b0, p, cov, J, w, cam, marks, jit, opening, pose)
    ball.cov, ball.dist_sd = C[:2, :2], float(np.sqrt(C[2, 2]))
    ball.h_img = height_by_picture(marks[w > .3], tc, q[8], ball.u, pose, opening)
    last = tc - (ball.marks[-1].t - q[8])
    ball.grade, ball.why = grade(ball, last)
    return ball


def grade(b, last):
    bad, soft = [], []
    if b.thrown > .25:
        bad.append(f'{b.thrown:.0%} of its marks don\'t fit')
    if last > .15:
        bad.append(f'not seen in the last {last:.2f} s')
    d = abs(b.h - b.h_img)
    if d > 2.5:
        bad.append(f'two ways to measure the height differ by {d:.1f} in')
    elif d > 1:
        soft.append(f'two ways to measure the height differ by {d:.1f} in')
    if len(b.marks) < 4:
        soft.append('only 3 marks')
    if len(b.marks) < .4 * b.possible:
        soft.append('hidden half of the time')
    if np.sqrt(b.cov[1, 1]) > 2.5:
        soft.append('height unsure')
    return ('X' if bad else 'B' if soft else 'A'), bad + soft



# ---------- in or out: only what the pictures show after the opening ----------
AFTER = .80  # s watched
FACE = [(u, h) for h in (2.5, 7., 11.5) for u in (-6.5, 0., 6.5) if h < 10 or u == 0]  # places on the opening
FREE = np.array([40., 40., 40., 4., 4., 4., .04])
EDGE = -3.5  # in: a ball that crossed further outside the walls than this was never in the CELL
RIM, SPREAD, KNOCKED, ALONE = 6., .30, .01, .9  # how likely each way out is, against each other; ALONE: a rim ball beside another one's way out has to be this sure of it
TRACK, STRAY = 13., 1.  # stray marks reach 14 with 4 or 5 of them, real ones 40 and more in rendered pictures: evidence of a ball that leaves the CELL; weight of a faint one that is nobody known
LEAVES = 6.  # what a bounce back out costs before anything is seen: most balls that got in stay in
LATE = np.array([.06, .10, .15])  # s: a wall met behind the opening
CLEAR = 1.5  # evidence of a mark that counts as somebody (p > .08). 3 was worse in pairs
WEAK = 25.  # the sum of a story that five or more clear marks carry
SILENCE = False  # nothing seen any more counts as evidence that it stayed
SURE_P = .9  # under it the answer is ?
SIZES = np.array([2, 3, 5, 8, 12, 16])  # cells


class Rest:
    """the frames after a crossing without the other balls that search.find saw in them"""

    def __init__(self, ev, b, pose, frames):
        self.ev, self.L, self.wide, st = ev, {}, {}, ev.stride
        self.others = [seen_path(q, pose, ev.t)[0] for q in getattr(ev, 'paths', []) if abs(q[8] - b[8]) > .03]
        for k in frames:
            L = np.asarray(ev.L[k], 'f4').copy()
            for o in self.others:
                if 0 <= o[k, 3] < 1.0:
                    x, y, r = (o[k, 0] - ev.x0) / st, (o[k, 1] - ev.y0) / st, 1.6 * o[k, 2] / st
                    if x > -r and y > -r:
                        L[max(0, int(y - r)):int(y + r) + 1, max(0, int(x - r)):int(x + r) + 1] = -1.5
            self.L[k] = L

    def look(self, k, xy, r, miss):
        """best evidence of frames k [n] within r [n] px of xy [..., n, 2]; the wider the look the less it says. No frame, outside the picture: 0"""
        ev, out = self.ev, np.zeros(xy.shape[:-1])
        for i, f in enumerate(k):
            if not ev.seen[f]:
                continue
            n = int(SIZES[np.abs(SIZES - r[i] / ev.stride).argmin()])
            if (f, n) not in self.wide:
                self.wide[f, n] = cv2.dilate(self.L[f], cv2.getStructuringElement(cv2.MORPH_ELLIPSE, (2 * n + 1, 2 * n + 1)))
            D = self.wide[f, n]
            x, y = (xy[..., i, 0] - ev.x0) / ev.stride, (xy[..., i, 1] - ev.y0) / ev.stride
            ok = (x >= 0) & (y >= 0) & (x < D.shape[1]) & (y < D.shape[0])
            v = D[np.where(ok, y, 0).astype(int), np.where(ok, x, 0).astype(int)] - np.log1p((n * ev.stride / 10) ** 2)
            m = miss[i] if np.ndim(miss) else miss
            out[..., i] = np.where(ok, np.log(m + (1 - m) * np.exp(np.minimum(v, 6))), 0)
        return out

    def peak(self, f, xy, r):
        """where the best evidence within r px sits, None: nothing there"""
        ev, st = self.ev, self.ev.stride
        x, y, n = (xy[0] - ev.x0) / st, (xy[1] - ev.y0) / st, r / st
        i0, j0 = max(0, int(x - n)), max(0, int(y - n))
        c = self.L[f][j0:max(0, int(y + n) + 1), i0:max(0, int(x + n) + 1)]
        if not c.size or not ev.seen[f]:
            return None
        j, i = np.unravel_index(c.argmax(), c.shape)
        if c[j, i] <= 0:
            return None
        j, i = j + j0, i + i0
        return ev.x0 + (i + .5) * st + ev.dx[f, j, i], ev.y0 + (j + .5) * st + ev.dy[f, j, i]


def inner(op, X):
    """points -> how far inside the CELL's 5 walls (in, + = inside), depth behind the opening"""
    d = X - op.bottom
    uh, n = np.stack([d @ op.U, d @ op.H], -1), d @ op.N
    e = np.roll(op.poly, -1, 0) - op.poly
    m = np.stack([-e[:, 1], e[:, 0]], -1) / np.linalg.norm(e, axis=1)[:, None]
    return ((uh[..., None, :] - op.poly) * m).sum(-1).min(-1), n


def outcome(ev, ball, pose, opening):
    """-> in | out | bounced | ?, p(it went through the opening, None: can't be said). Stories told by the frames after the crossing: it stays in the CELL's room,
    it flies on as if nothing were there, it falls from the rim at once, it comes back from behind the opening later (bounced: p says that it had been through the opening; None: whether it had been
    through the opening or beside it only the height can say, so p is None). The height is no input."""
    b = getattr(ball, 'b', None)
    ball.stories = {}
    if b is None or ball.grade == 'X':  # a flight nobody trusts can't say where the ball went
        return '?', None
    t, _, _, X, _ = crossing(b, opening)
    if not np.isfinite(t[0]):
        return '?', None
    tc, X = t[0], X[0]
    miss = float(np.clip(1 - (len(ball.marks) + 1) / (ball.possible + 2), .1, .7))  # this ball's own share of blank frames
    o = seen_path(b, pose, ev.t)[0]
    k = np.flatnonzero((o[:, 3] > tc) & (o[:, 3] < tc + AFTER))
    if ev.seen[k].sum() < 2:
        return '?', None
    rest, s, px = Rest(ev, b, pose, k), o[k, 3] - tc, o[k, 2] / geom.BALL_R  # px: px an inch
    # stays: along the path until a wall, then anywhere near there. At rest it is no flying ball any more, so later silence costs little
    path = points(b, o[k, 3])
    room, deep = inner(opening, path)
    met = np.maximum.accumulate((room < geom.BALL_R) | (deep > geom.FIELD['depth'] - geom.BALL_R))
    since = np.cumsum(np.diff(s, prepend=0.) * met)
    held = np.stack([hold(opening, x) for x in path])
    inside = rest.look(k, geom.project(pose, held)[0], 10 + px * np.minimum(4., 60 * since), np.where(s < .12, miss, .8))
    inside = np.where(s < .4, inside, np.maximum(inside, 0))  # by then it lies, and a ball at rest is no flying ball for the net: silence says nothing any more
    free = rest.look(k, o[k, :2], 10 + px * 6 * s, miss)
    at_rim = rest.look(k, np.broadcast_to(geom.project(pose, X)[0], (len(k), 2)), 10 + px * 1.5, miss)
    later = points(b, tc + LATE)
    see = See(rest, opening, pose, k, s, miss, px, inside)
    rim, again, kept = see.falls([(at_rim, t1, X + n1 * opening.N) for t1, n1 in ((-.02, -1.), (.01, 0.), (.035, 0.))])
    _, _, stay = see.falls([(inside, t1, hold(opening, x)) for t1, x in zip(LATE, later)] + [(free, t1, x) for t1, x in zip(LATE, later) if inner(opening, x)[0] < 3])  # well inside the walls nothing passes the back
    at_once, later = who(ev, pose, opening, b[8])
    clear = float(inner(opening, X)[0])  # in, of the walls. Only what can't be is ruled out here, near an edge the height stays no input
    if clear > 3.2:
        rim = -14.  # no rim to throw it out
    both = clear > EDGE and max(inside.sum(), stay, kept) > 0 and rim > max(inside.sum(), stay, kept, free.sum()) + 3 and at_once < ALONE and any(abs(q[0] - b[8] - tc) < .25 for q in leavers(ev, pose, opening))  # its rim marks may be another ball's way out
    F = np.array([max(inside.sum(), stay, kept) if clear > EDGE else -14., free.sum(), rim, -9.])
    gone = at_once + later
    ball.stories = dict(zip(('stay', 'on', 'rim'), map(float, F)), again=again, at_once=at_once, later=later)
    p = np.append(np.exp((F[:3] - F.max()) / 1.5), 0.)
    odds = p[0] / max(1 - gone, 1e-3)  # a ball seen to come out: its share of that track against having stayed
    p[2], p[3] = max(p[2], at_once * odds), later * odds
    p /= max(p.sum(), 1e-9)
    if both:
        return '?', None
    stays, off = float(p[0] + p[2] * again), float(p[1] + p[2] * (1 - again))
    if F.max() < 2 and gone < .5 and not SILENCE:
        return '?', None
    if F.max() < 2 and gone < .5:  # hardly anything was seen. That is a ball that stayed only if one that left would have been seen
        gone = nobody_left(ev, rest, ball, pose, opening, b, tc, X, miss, F)
        ball.stories['nobody_left'] = gone
        q = float(1 / (1 + np.exp(-gone / 1.5)))
        return ('in', q) if gone > 0 and q >= SURE_P and F[0] >= F[1:].max() else ('?', None)
    if SILENCE and off > stays and F.max() < WEAK:  # it left, says a path of a few marks: is there really somebody outside?
        gone = nobody_left(ev, rest, ball, pose, opening, b, tc, X, miss, F)
        ball.stories['nobody_left'] = gone
        if gone > 4:
            return '?', None
    if max(stays, off) >= SURE_P:
        return ('in', stays) if stays > off else ('out', 1 - off)
    if p[3] >= SURE_P:  # seen to come out of the CELL a while after it crossed: it had been through the opening
        return 'bounced', float(p[3] + p[0])
    if stays > 1 - SURE_P:
        return '?', None
    return ('bounced', None) if p[3] > off else ('out', None)  # it left; from where can't be said


def leavers(ev, pose, op):
    """every ball seen to leave the CELL's opening or its rim, one after the other -> [(stamp, x, v, evidence, marks)]: a new flight from anywhere on the opening, at least 6 marks on it"""
    paths = np.array(ev.paths)
    key = tuple(np.round(paths[:, 8], 4))
    if getattr(ev, 'gone', (None,))[0] == key:
        return ev.gone[1]
    tc, _, _, X, _ = crossing(paths, op)
    into = np.isfinite(tc) & (inner(op, np.nan_to_num(X))[0] > -2)
    first, out = float((paths[:, 8] + np.nan_to_num(tc, nan=.5)).min()), []
    ev.gone = key, out
    frames = np.flatnonzero((ev.t > first - .03) & np.asarray(ev.seen, bool))
    if len(frames) < 4:
        return out
    rest = Rest(ev, np.full(9, -1e3), pose, [])
    rest.L = {k: np.asarray(ev.L[k], 'f4').copy() for k in frames}
    for q, t, i in zip(paths, tc, into):  # the flights that are known. A ball that went in flies no further
        o = seen_path(q, pose, ev.t)[0]
        for k in frames:
            if 0 <= o[k, 3] < (t + .03 if i else 1.):
                blank(rest, k, o[k, :2], 1.6 * o[k, 2])
    flat = -op.N * [1, 1, 0]
    flat = flat / np.linalg.norm(flat)
    vs = np.stack(np.meshgrid([20., 55., 90., 125.], [-90., -45., 0, 45., 90.], [-60., -10., 40., 90.], indexing='ij'), -1).reshape(-1, 3)
    W = vs[:, :1] * flat + vs[:, 1:2] * op.U + vs[:, 2:] * [0, 0, 1]
    xy, z = geom.project(pose, op.bottom + 6 * op.H)
    px, row = float(pose.cal.f / z), float(geom.row_time(pose, xy[1]))
    x0s = [op.bottom + u * op.U + h * op.H - 1.4 * op.N for u, h in FACE]

    def see(T):
        s = ev.t[frames] + row - T
        k = (s > -.03) & (s < .5)
        if (s[k] > 0).sum() < 3:
            return None
        e = See(rest, op, pose, frames[k], s[k], .3, px, np.zeros(k.sum()))
        e.anywhere = True
        return e

    grid = np.arange(first, ev.t[frames[-1]] - .05, .04)
    todo, best = list(range(len(grid))), {}
    for _ in range(7):
        for i in todo:
            e, best[i] = see(grid[i]), []
            for x0 in x0s if e else ():
                v, _ = e.tell(x0, W, 0., e.inside, 10 + px * np.minimum(6., 2.5 + 22 * np.maximum(0, e.s)))
                best[i] += [(float(v[j]), i, x0, W[j]) for j in np.argsort(-v)[:2]]
        top = []
        for n, (v0, i, x0, v) in enumerate(sorted((q for b in best.values() for q in b), key=lambda q: -q[0])[:120]):  # neighbours of one guess fail together: on to the next
            if n >= 14 and sum(q[0] >= TRACK for q in top) >= 4:
                break
            e = see(grid[i]) if v0 > -6 else None
            if e:
                score, *_ = e.sharpen(x0, v, 0., e.inside, FREE)
                if e.last:
                    top.append((float(score), float(grid[i] + e.last[0]), *e.last[1:]))
        if not top or max(q[0] for q in top) < TRACK:
            break
        score, T, x, v = max(top, key=lambda q: q[0])
        s = ev.t[frames] + row - T
        xy = geom.project(pose, x + v * s[:, None] - np.array([0, 0, .5 * 386.09]) * (s * s)[:, None])[0]
        hit = [(k, p, d) for k, d, p in zip(frames, s, xy) if 0 < d < .8 and np.isfinite(p).all() and rest.peak(k, p, 14.)]
        for k, p, _ in hit:
            blank(rest, k, p, 26.)
        rest.wide = {}
        if len(hit) >= 6:
            out.append((T, x, v, score, len(hit)))
        if not hit:
            break
        todo = [i for i in range(len(grid)) if ev.t[hit[0][0]] - .6 < grid[i] < ev.t[hit[-1][0]] + .1]
    return out


def blank(rest, k, xy, r):
    st, L = rest.ev.stride, rest.L[k]
    x, y, r = (xy[0] - rest.ev.x0) / st, (xy[1] - rest.ev.y0) / st, r / st
    if x > -r and y > -r:
        L[max(0, int(y - r)):int(y + r) + 1, max(0, int(x - r)):int(x + r) + 1] = -1.5


def who(ev, pose, op, t0):
    """the leavers shared out over the balls, each ball one at most: all ways to do it, weighted
    -> P(the ball launched at t0 was thrown out by the rim or the front at once), P(it came out of the CELL later)"""
    if not len(getattr(ev, 'paths', [])):
        return 0., 0.
    tracks, paths = leavers(ev, pose, op), np.array(ev.paths)
    tc, _, _, X, _ = crossing(paths, op)
    room, n = inner(op, np.nan_to_num(X))[0], len(paths)
    P = {0: (1., np.zeros((n, 2)))}  # balls already given away (bits) -> weight, weight of ball j gone this or that way
    for T, x, _, score, hits in tracks:
        off, deep = inner(op, x)
        if off < -6 or abs(deep + 1.4) > 6:  # it doesn't begin on the opening: a ball that comes up from the floor again
            continue
        W = np.zeros((n, 2))
        for j in np.flatnonzero(np.isfinite(tc)):
            d = T - paths[j, 8] - tc[j]
            if room[j] < 3.2:  # more than its radius and the doubt clear of the walls: no rim to throw it out
                W[j, 0] = RIM * np.exp(-.5 * (d / .035) ** 2 - .5 * float(((x - X[j]) ** 2).sum()) / 9)
            if room[j] > EDGE and d > .05:  # it was clear .20-.51 s after the crossing with the measured bounces
                W[j, 1] = .6 * np.exp(-.5 * (np.log(d / .29) / SPREAD) ** 2) + KNOCKED * (d < 1.6)  # or knocked out by another one
        new = {}
        for used, (w, G) in P.items():
            for j, h, f in [(-1, 0, STRAY * np.exp(-(hits / 9) ** 4))] + [(j, h, W[j, h]) for j in range(n) for h in (0, 1) if W[j, h] > 0 and not used >> j & 1]:
                u = used if j < 0 else used | 1 << j
                a, B = new.get(u, (0., np.zeros((n, 2))))
                B = B + f * G
                if j >= 0:
                    B[j, h] += f * w
                new[u] = a + f * w, B
        P = new
    total, G = sum(w for w, _ in P.values()), sum(g for _, g in P.values())
    j = np.abs(paths[:, 8] - t0).argmin()  # the fit moves a launch a little
    return tuple(map(float, G[j] / total)) if abs(paths[j, 8] - t0) < .06 else (0., 0.)


def nobody_left(ev, rest, ball, pose, op, b, tc, X, miss, F):
    """log odds, from the frames .1 to .4 s after the crossing, that no ball flies round the CELL's outside: ln P(what was seen | it stayed) - ln P(.. | it left).
    A frame counts only if a ball that left would show there: in the picture, clear of the CELL's outline. How often such a ball is seen comes from this ball's own
    marks up to the opening, how often something else is seen there from the frames before it arrived. 0: nothing can be said"""
    seen = np.array([m.t for m in ball.marks]) - b[8]
    if len(ball.marks) < 5 or 1 - miss < .6 or (seen > tc - .11).sum() < 2:
        return 0.
    box = np.stack([op.bottom + u * op.U + h * op.H + n * op.N for u, h in op.poly for n in (0., geom.FIELD['depth'])])
    hull = cv2.convexHull(geom.project(pose, box)[0].astype('f4'))
    o = seen_path(b, pose, ev.t)[0]
    st, (h, w) = ev.stride, ev.L.shape[1:]
    down = -op.N * [1, 1, 0]
    down = down / np.linalg.norm(down)
    yy, xx = np.mgrid[:h, :w]
    cell = np.zeros((h, w), 'u1')
    cv2.fillConvexPoly(cell, np.round((hull[:, 0] - [ev.x0, ev.y0]) / st).astype('i4'), 1)
    rad = float(np.nanmedian(o[:, 2]))
    cell = cv2.dilate(cell, np.ones((2 * int(rad / st) + 3,) * 2, 'u1')) > 0
    total = 0.
    mid = geom.project(pose, X)[0]
    px = rad / geom.BALL_R

    def zone(s):
        """cells a ball that left the opening s seconds ago can be in"""
        c = mid + [0, .5 * 386.09 * s * s * px * .5]
        z = ((xx + .5) * st + ev.x0 - c[0]) ** 2 + ((yy + .5) * st + ev.y0 - c[1]) ** 2 < (px * (4 + 90 * s)) ** 2
        return z & ~cell

    k = [i for i in np.flatnonzero((o[:, 3] > tc + .1) & (o[:, 3] < tc + AFTER)) if ev.seen[i]]
    quiet = [i for i in np.flatnonzero(ev.t < b[8] - .02) if ev.seen[i]][-12:]
    if len(quiet) < 6:  # the first ball: the pictures after it do too, the other balls are taken out of them
        quiet += [i for i in np.flatnonzero(ev.t > b[8] + tc + AFTER + .1) if ev.seen[i]][:12 - len(quiet)]
    if len(k) < 4 or len(quiet) < 3:
        return 0.
    before = Rest(ev, b, pose, quiet).L
    clear = np.mean([float(ev.L[m.n, min(h - 1, max(0, int((m.y - ev.y0) / st))), min(w - 1, max(0, int((m.x - ev.x0) / st)))]) > CLEAR for m in ball.marks])  # of its own marks
    see = .85 * (1 - miss) * clear
    for i in k:
        s = o[i, 3] - tc
        drop = geom.project(pose, X + down * (25 * s + 2) - np.array([0, 0, .5 * 386.09 * s * s]))[0]  # the ball hardest to see: it just falls in front
        c, d = int((drop[0] - ev.x0) / st), int((drop[1] - ev.y0) / st)
        if not (0 <= c < w and 0 <= d < h) or cell[d, c]:
            continue
        z = zone(s)
        on = float(rest.L[i][z].max(initial=-1.5)) > CLEAR
        q = (sum(float(before[j][z].max(initial=-1.5)) > CLEAR for j in quiet) + .5) / (len(quiet) + 1)
        left = 1 - (1 - see) * (1 - q)
        total += np.log((q / left) if on else ((1 - q) / (1 - left)))
    return float(total)


def hold(op, x):
    """the nearest place for the ball's centre inside the CELL"""
    d = x - op.bottom
    c = np.array([d @ op.U, d @ op.H, np.clip(d @ op.N, geom.BALL_R, geom.FIELD['depth'] - geom.BALL_R)])
    e = np.roll(op.poly, -1, 0) - op.poly
    m = np.stack([-e[:, 1], e[:, 0]], -1) / np.linalg.norm(e, axis=1)[:, None]
    for _ in range(12):
        g = ((c[:2] - op.poly) * m).sum(1) - geom.BALL_R
        i = g.argmin()
        if g[i] >= 0:
            break
        c[:2] -= g[i] * m[i]
    return op.bottom + c[0] * op.U + c[1] * op.H + c[2] * op.N


CHOICE = 5.0  # two stray peaks can always be joined by some new path


class See:
    anywhere = False  # True: a way out that begins on the opening; it may fall beside or under the CELL
    def __init__(self, rest, op, pose, k, s, miss, px, inside):
        self.rest, self.op, self.pose, self.k, self.s, self.miss, self.px, self.inside = rest, op, pose, k, s, miss, px, inside

    def falls(self, turns):
        """a new flight that begins at one of the turns (what the frames before it say, when, where) -> its evidence, P(it drops into the CELL after all),
        the evidence if it is held by the CELL's walls where it would leave"""
        flat = -self.op.N * [1, 1, 0]
        flat = flat / np.linalg.norm(flat)
        vs = np.stack(np.meshgrid([-110., -50., 10., 50., 90., 140.], [-60., 0, 60.], [-120., -60., 0, 60., 120.], indexing='ij'), -1).reshape(-1, 3)
        V, top = vs[:, :1] * flat + vs[:, 1:2] * self.op.U + vs[:, 2:] * [0, 0, 1], []
        for before, t1, x0 in turns:
            v, h = self.tell(x0, V, t1, before, 10 + self.px * np.minimum(5., 1.5 + 25 * np.maximum(0, self.s - t1)))
            both = np.maximum(v, h)  # left or held, whichever the frames like better
            top += [(both[i], v[i], i, before, t1, x0) for i in np.argsort(-both)[:3]]
        best, held = (-9., 0.), -9.
        for _, v0, i, before, t1, x0 in sorted(top, key=lambda q: -q[0])[:6]:
            v, again, h = self.sharpen(x0, V[i], t1, before)
            best, held = max(best, (v0, .5), (v, again)), max(held, h)
        return best[0] - CHOICE, best[1], held - CHOICE

    def tell(self, x0, V, t1, before, r):
        """-> evidence of each path as it flies, and held by the walls"""
        dt = self.s - t1
        x = (x0 if x0.ndim == 1 else x0[:, None]) + V[:, None] * dt[None, :, None] - np.array([0, 0, .5 * 386.09]) * (dt ** 2)[None, :, None]
        room, deep = inner(self.op, x)
        v = np.where(x[..., 2] > 2, self.rest.look(self.k, geom.project(self.pose, x)[0], r, self.miss), 0)
        v = np.where(dt > 0, v, before)
        was = np.logical_or.accumulate((room > 0) & (deep > .7) & (deep < 12) & (dt > 0), 1)
        away = ((room < -.7) | (deep < -.7) | (deep > 13)) & (dt > 0)
        gone = np.logical_or.accumulate(was & away, 1)
        if before is self.inside and not self.anywhere:  # a ball inside comes out through the opening, not through a wall
            far = (deep < -3) & (dt > 0) & ~np.logical_or.accumulate((dt > 0) & (deep > 0) & ((room < -2) | (deep > 14)), 1)
        else:
            far = ((room < -3) | (deep < -3) | (deep > 15)) & (dt > 0)
        seen_out = ((v > 0) & far).sum(1) >= 2  # nobody left the CELL who wasn't seen clear of it
        return np.where(seen_out, v.sum(1), -9.), np.where(was.any(1), np.where(gone, self.inside, v).sum(1), -9.)

    def sharpen(self, x0, V, t1, before, sd=None):
        """the new path pulled onto the marks near it"""
        k, s, q, sd, self.last = self.k, self.s, np.zeros(7), np.array([60., 60., 60., 2.5, 2.5, 2.5, .03]) if sd is None else sd, None

        def at(q):
            dt = (s - t1 - q[6])[:, None]
            return geom.project(self.pose, x0 + q[3:6] + (V + q[:3]) * dt - np.array([0, 0, .5 * 386.09]) * dt * dt)[0]

        for r in (40., 24., 14.):
            xy = at(q)
            hit = [(i, self.rest.peak(k[i], xy[i], r)) for i in range(len(k)) if s[i] > t1 + q[6] and np.isfinite(xy[i]).all()]
            hit = [(i, m) for i, m in hit if m]
            if len(hit) < 2:
                return -9., 0., -9.
            i, m = np.array([a for a, _ in hit]), np.array([b for _, b in hit])
            for _ in range(3):
                xy = at(q)
                d = (xy[i] - m).ravel() / 3
                J = np.stack([(at(q + e)[i] - xy[i]).ravel() / 3 / e.max() for e in np.diag(sd * 1e-3)], -1)
                w = np.repeat(1 / (1 + (d.reshape(-1, 2) ** 2).sum(1) / 9), 2)
                q = q - np.linalg.solve((J * w[:, None]).T @ J + np.diag(sd ** -2.), (J * w[:, None]).T @ d + q / sd ** 2)
        x1, v1 = x0 + q[3:6], V + q[:3]
        self.last = float(q[6]), x1, v1
        v, held = self.tell(x1, v1[None], t1 + q[6], before, np.full(len(k), 12.))
        odd = .5 * float((q ** 2 / sd ** 2).sum())  # a path that begins away from the rim or the wall isn't one that began there
        C = np.linalg.inv((J * w[:, None]).T @ J + np.diag(sd ** -2.))[:6, :6]
        again = drops_in(self.op, x1, v1, C, (s - t1 - q[6])[i])
        if before is self.inside:  # one camera can't see depth: of all paths that fit as well, one that the walls would hold is enough
            d = DRAWS @ np.linalg.cholesky(C + 1e-6 * np.eye(6)).T
            _, more = self.tell(x1 + d[:, 3:], v1 + d[:, :3], t1 + q[6], before, np.full(len(k), 12.))
            held = max(held[0], (more - .5 * (DRAWS ** 2).sum(1).clip(0, 6)).max()),
        return float(v[0]) - odd, again, float(held[0]) - odd


DRAWS = np.random.default_rng(0).normal(size=(64, 6))


def drops_in(op, x, v, C, hits):
    """share of the paths that fit as well (C: covariance of v, x) on which the CELL keeps the ball: 2 in behind the opening inside the walls, and at most one of the
    marks (hits: s after the turn) beyond a wall. Touching the rim again counts half. A camera in the shot's plane can't tell in front from behind: then the paths disagree"""
    d = DRAWS @ np.linalg.cholesky(C + 1e-6 * np.eye(6)).T
    dt = np.arange(0, 1.0, .01)

    def at(t):
        return inner(op, x + d[:, None, 3:] + (v + d[:, :3])[:, None] * t[None, :, None] - np.array([0, 0, .5 * 386.09]) * (t * t)[None, :, None])

    room, deep = at(dt)
    through = (room[:, :-1] > 0) & (room[:, 1:] <= 0) & (deep[:, 1:] > .7) & (deep[:, 1:] < 12)  # a side wall
    inn = (room > 0) & (deep > 2) & (deep < 12)
    inn[:, 1:] |= through
    into, when = inn.any(1), dt[inn.argmax(1)]
    touch = ((room > -1.4) & (deep > -1.4) & (deep < 12))[:, 6:].any(1)
    if len(hits):
        room, deep = at(np.asarray(hits))
        beyond = (((room < -.7) | (deep < -.7) | (deep > 13)) & (np.asarray(hits) > when[:, None])).sum(1) >= 2
        into &= ~beyond
        touch &= ~beyond
    return float(np.where(into, 1., .5 * touch).mean())


# ---------- all bursts at once ----------
SHARED = np.array([.10, np.radians(3), .30, .25, .4])  # prior sd of what every ball shares: ln speed a tick, elev, ln cd, cl, exit z
STOP = np.array([1.5, 1.5, np.radians(2)])  # of one stop: robot x, y, aim
OWN = np.array([.025, np.radians(2.1), np.radians(1), .03, .06, .04])  # of one ball: ln v, elev, az, t0, ln cd, cl


def face(a):
    return Opening(a[:3], a[3:6], a[6:9], a[9:12], a[12:].reshape(5, 2))


def together(bursts):
    """-> (Air, bursts with their balls fitted again): one drag, lift, exit height and speed a tick for all, one robot place per stop, a little freedom per ball"""
    rows = [(n, b, k) for n, b in enumerate(bursts) for k in b.balls if hasattr(k, 'seat') and len(k.marks) >= 3 and np.isfinite(k.h)]
    air = Air()
    if len(rows) < 3:
        return air, bursts
    gain = float(np.median([k.v / b.target for _, b, k in rows]))
    stops = sorted({n for n, *_ in rows})
    nS, nB = len(SHARED), len(rows)
    size = nS + 3 * len(stops) + 1  # the last: how much longer than believed the camera takes to read a picture. Nobody measured it, and .06 of drag hides in 4 ms
    row = max(1e-4, rows[0][1].pose_before.cal.row_sd)
    sd, D, M = np.concatenate([SHARED, np.tile(STOP, len(stops)), [row]]), np.zeros((9, 6)), np.zeros((9, nS))
    D[[0, 1, 2, 3, 4, 5], range(6)] = 1  # own and shared numbers -> p
    M[[0, 1, 4, 5, 8], range(nS)] = 1
    work = []
    for n, b, k in rows:
        s, pose = k.seat, b.pose_before
        A, c = np.zeros((9, size)), nS + 3 * stops.index(n)
        A[:, :nS] = M
        A[6, c] = A[7, c + 1] = A[2, c + 2] = 1
        b0 = np.array([s[0], s[1], s[2], gain * b.target, ELEV, np.radians(s[3]), CD, CL, k.t0])
        m = np.array([[q.t - geom.row_time(pose, q.y), q.x, q.y, q.sd] for q in k.marks])
        work.append((b, k, pose, cam15(pose), face(k.face), b0, m, A))
    x, own = np.zeros(size), np.zeros((nB, 6))
    jit = float(np.median([k.seat[5] for _, _, k in rows]))
    free = np.full(9, 1e3)
    for it in range(8):
        H, g, got = np.diag(sd ** -2.), x / sd ** 2, []
        for i, (b, k, pose, cam, op, b0, m, A) in enumerate(work):
            cam = np.append(cam[:14], cam[14] + x[-1])
            p, _, _, r, _, J = solve(b0, free, A @ x + D @ own[i], cam, m, jit, rounds=0)
            w = 1 / (1 + (r ** 2).sum(1) / 9)
            G, E = J.reshape(-1, 9) @ A, J.reshape(-1, 9) @ D  # what the shared numbers and the ball's own six do to the misses
            G[:, -1] = -(J[:, :, 3] * m[:, 2:3] / geom.H).ravel()
            GW, EW = G * np.repeat(w, 2)[:, None], E * np.repeat(w, 2)[:, None]
            B = np.linalg.inv(EW.T @ E + np.diag(OWN ** -2.))  # the ball's own six, taken out
            K, z = B @ EW.T @ G, EW.T @ r.ravel() + own[i] / OWN ** 2
            H += GW.T @ G - GW.T @ E @ K
            g += GW.T @ r.ravel() - K.T @ z
            got.append((p, w, r, J, B, K, z))
        C = np.linalg.inv(H)
        if it == 7:
            break
        d = -C @ g
        d *= min(1., 4 / max(1e-9, np.abs(d / sd).max()))
        x += d
        x[-1] = np.clip(work[0][3][14] + x[-1], .008, .032) - work[0][3][14]
        for i, (*_, B, K, z) in enumerate(got):
            own[i] -= B @ z + K @ d
    out = {n: [] for n in range(len(bursts))}
    trend = []
    for (n, *_), (b, k, pose, cam, op, b0, m, A), (p, w, r, J, B, K, _) in zip(rows, work, got):
        q = applied(b0, p)[0]
        T = A - D @ K
        cam = np.append(cam[:14], cam[14] + x[-1])
        pose = replace(pose, cal=replace(pose.cal, row_s=float(cam[14]), row_sd=0.))  # its doubt is in C now
        cov = T @ C @ T.T + D @ B @ D.T
        new = replace(k, t0=float(q[8]), v=float(q[3]), elev=float(np.degrees(q[4])))
        for a in ('seat', 'face', 'stories'):
            if hasattr(k, a):
                setattr(new, a, getattr(k, a))
        new.b = q
        y = aims(q, op)[0]
        if np.isfinite(y).all():
            S, _ = spread(b0, p, cov, J, w, cam, m, jit, op, pose)
            new.u, new.h, new.dist = map(float, y)
            new.cov, new.dist_sd = S[:2, :2], float(np.sqrt(S[2, 2]))
            tc = crossing(q, op)[0][0]
            new.h_img = height_by_picture(m[w > .3], tc, q[8], new.u, pose, op)
            new.rms = float(np.sqrt((w[:, None] * (r * m[:, 3:4]) ** 2).sum() / (2 * w.sum())))
            new.thrown = float((w < .5).mean())
            new.grade, new.why = grade(new, tc - (m[-1, 0] + geom.row_time(pose, m[-1, 2]) - q[8]))
        out[n].append(new)
        trend.append(np.column_stack([r[:, 1] * m[:, 3], m[:, 2] - 540, m[:, 1] - 960, m[:, 0] - q[8], w]))
    for n, b in enumerate(bursts):  # balls that could not be fitted stay as they were
        out[n] = sorted(out[n] + [k for k in b.balls if not (hasattr(k, 'seat') and len(k.marks) >= 3 and np.isfinite(k.h))], key=lambda k: k.t0)
    s2 = np.sqrt(np.diag(C)[:nS])
    air = Air(1.0, ELEV + x[1], CD * np.exp(x[2]), CL + x[3], x[4], SD.copy(), PX, max(.001, jit))
    air.sd[[0, 1, 4, 5, 8]] = np.hypot([.03, np.radians(2.1), .06, .04, .05], s2[[0, 1, 2, 3, 4]])
    # lift: on made-up sessions with known lift the claim was 1.3 times too small
    air.note = {'speed_a_tick': gain * float(np.exp(x[0])), 'elev': float(np.degrees(air.elev)), 'cd': float(air.cd), 'cd_sd': float(air.cd * s2[2]), 'cl': float(air.cl), 'cl_sd': float(1.3 * s2[3]), 'z': float(x[4]),
                'row_s': float(work[0][3][14] + x[-1]), 'row_sd': float(np.sqrt(C[-1, -1])), 'balls': nB, 'trend': trends(np.concatenate(trend))}
    return air, [replace_balls(b, out[n]) for n, b in enumerate(bursts)]


def replace_balls(b, balls):
    new = replace(b, balls=balls)
    vars(new).update({k: v for k, v in vars(b).items() if k not in vars(new)})
    return new


def trends(a):
    """does the miss across the path grow with row, column or time? -> {name: (px over the whole range, how many sds)}: a wrong row time, lens or drag shows here, not in the rms"""
    out = {}
    for name, c, full in (('row', 1, 1080), ('column', 2, 1920), ('time', 3, .6)):
        X = np.column_stack([np.ones(len(a)), a[:, c]])
        W = a[:, 4]
        H = np.linalg.inv((X * W[:, None]).T @ X)
        k = H @ (X * W[:, None]).T @ a[:, 0]
        s = np.sqrt((W * (a[:, 0] - X @ k) ** 2).sum() / max(1, W.sum() - 2) * H[1, 1])
        out[name] = (float(k[1] * full), float(k[1] / (s + 1e-12)))
    return out


# ---------- before a shot ----------
WALL = 45.3  # in from the aim point to where the field's wall stops the robot


def meet(launch, op, air=None):
    """launch speed that meets the aim point"""
    b = np.repeat(nominal(launch, air)[None], 111, 0)
    b[:, 3] = np.linspace(180, 400, 111)
    h = crossing(b, op)[2]
    i = np.flatnonzero(np.nan_to_num(h, nan=-99) >= geom.AIM_H)
    if not len(i):
        return float('nan')
    i = i[0]
    return float(b[i, 3]) if i == 0 or np.isnan(h[i - 1]) else float(np.interp(geom.AIM_H, h[i - 1:i + 1], b[i - 1:i + 1, 3]))


def forecast(pose, stations, opening=None, fps=30., seen=.85, air=None):
    """how well this laptop spot will measure -> [(station, side, sd of the height, sd of the distance), in]. side: which way the robot stands off straight on,
    looking at the opening. opening None: the up CELL nearest to the camera"""
    if opening is None:
        up = [geom.opening(c, 'scoring' if pose.tilt[c] > 0 else 'audience', pose.tilt[c]) for c in geom.COLORS]
        opening = min(up, key=lambda o: np.linalg.norm(o.bottom - pose.camera))
    air, cam, out = air or Air(), cam15(pose), []
    aim, into = geom.aim_point(opening), np.degrees(np.arctan2(opening.N[1], opening.N[0]))
    for d in stations:
        off = np.degrees(np.arccos(min(1., WALL / d))) + 1e-9
        for side, sign in (('right', 1), ('left', -1)):
            a = np.radians(into + sign * off)
            turret = np.array([*(aim[:2] - d * np.array([np.cos(a), np.sin(a)])), EXIT_Z])
            l = Launch(turret, into + sign * off, d, 0., 0., (0., 0.))
            l.v_guess = meet(l, opening, air)
            if not np.isfinite(l.v_guess):
                out.append((d, side, float('inf'), float('inf')))
                continue
            b0 = nominal(l, air)
            tc = crossing(b0, opening)[0][0]
            stamps = np.arange(-pose.cal.row_s, tc, 1 / fps)
            o = seen_path(b0, pose, stamps)[0]
            k = (o[:, 3] > .01) & (o[:, 3] < tc) & (o[:, 0] > 5) & (o[:, 0] < 1915) & (o[:, 1] > 5) & (o[:, 1] < 1075)
            if k.sum() < 4:
                out.append((d, side, float('inf'), float('inf')))
                continue
            m = np.column_stack([stamps[k], o[k, :2], np.full(k.sum(), 1.2 / np.sqrt(seen))])
            p, _, w, _, cov, J = solve(b0, air.sd, np.zeros(9), cam, m, .002, rounds=0)
            C, _ = spread(b0, p, cov, J, np.ones(len(m)), cam, m, .002, opening, pose)
            out.append((d, side, float(np.sqrt(C[1, 1])), float(np.sqrt(C[2, 2]))))
    return out
