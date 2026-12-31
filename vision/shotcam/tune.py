"""From measured balls to the wheel speed table (DESIGN.md 7). A small physics model with priors + a smooth rest, fitted to the balls' heights at the
opening and to in/out; the table is the target speed with the best mean P(in). Everything is refitted from the raw balls every time."""
import ctypes
import math
import re
import zlib
from pathlib import Path

import numpy as np
from scipy.special import bdtr, chdtrc, ndtr

from .kernel.load import load
from .types import Check, Table

HERE = Path(__file__).parent
SURF = 2 * math.pi * (36 / 25.4) / 28  # in of wheel edge per tick
AIR = 0.5 * 1.2 * math.pi * 0.0356 ** 2 / 0.025 * 0.0254  # 1/in at Cd 1. Mass and drag can't be told apart
EXIT_Z, W_REF, W_TOP = 11.6, 1500.0, 2250.0
KNOTS = np.arange(33, 72.1, 1.5)
KN = np.array([33., 39., 46., 54., 63., 72.])
LW = np.linspace(math.log(1150), math.log(2330), 41)
GX, GW = np.polynomial.hermite_e.hermegauss(5)
GW = GW / GW.sum()
X3, W3 = np.array([-1.7321, 0, 1.7321]), np.array([1 / 6, 2 / 3, 1 / 6])
MATCH_DIST_SD = 0.8  # a match pose's own error

_A = np.ctypeslib.ndpointer(dtype=np.float64, flags='C_CONTIGUOUS')


def _load():
    k = load('aim')
    k.cross_plane.argtypes, k.cross_plane.restype = [ctypes.c_int, _A, _A], None
    i, d = ctypes.c_int, ctypes.c_double
    k.in_grid.argtypes = [i, _A, _A, i, _A, _A, i, _A, d, d, d, d, _A, _A, _A, d, d, d, _A]
    return k


_K = _load()


def cross(v, th_deg, zexit, k, cd, cds, cl0, cls, s0, d, phi_deg):
    """-> h, u, into, along, t, ok"""
    a = np.broadcast_arrays(v, np.radians(th_deg), zexit, k, cd, cds, cl0, cls, s0, d, np.radians(phi_deg))
    x = np.ascontiguousarray(np.stack([np.asarray(q, float).ravel() for q in a], 1))
    o = np.empty((len(x), 6))
    _K.cross_plane(len(x), x, o)
    return [o[:, i].reshape(a[0].shape) for i in range(6)]


_PU, _PH = [-10, 10, 10, 0, -10], [0, 0, 7.61, 14, 7.61]


def margin(u, h, into, along):
    """in, how far inside the pentagon; a rising ball sees the bottom lip on the slant"""
    m = np.full(np.broadcast(u, h).shape, 1e9)
    for i in range(5):
        j = (i + 1) % 5
        ex, ey = _PU[j] - _PU[i], _PH[j] - _PH[i]
        e = ((h - _PH[i]) * ex - (u - _PU[i]) * ey) / math.hypot(ex, ey)
        if i == 0:
            e = np.where(along > 0, e * into / np.hypot(into, along), e)
        m = np.minimum(m, e)
    return m


def phi_of(d):
    """deg, the least angle off straight-on the field's wall allows"""
    return np.degrees(np.arccos(np.minimum(1, 45.5 / np.asarray(d, float))))


def _rbf(a, b, sd, L):
    return sd * sd * np.exp(-.5 * ((np.asarray(a)[..., None] - np.asarray(b)) / L) ** 2)


def pchip(x, y, q):
    """Fritsch-Butland through every point, flat outside: what FlywheelVelocityModel does with more than 20 points"""
    x, y, q = (np.asarray(k, float) for k in (x, y, q))
    h, d = np.diff(x), np.diff(y) / np.diff(x)
    m = np.zeros(len(x))
    w1, w2 = 2 * h[1:] + h[:-1], h[1:] + 2 * h[:-1]
    same = d[:-1] * d[1:] > 0
    m[1:-1][same] = ((w1 + w2)[same]) / (w1[same] / d[:-1][same] + w2[same] / d[1:][same])

    def end(h0, h1, d0, d1):
        s = ((2 * h0 + h1) * d0 - h0 * d1) / (h0 + h1)
        if np.sign(s) * np.sign(d0) <= 0:
            return 0.
        return 3 * d0 if np.sign(d0) * np.sign(d1) <= 0 and abs(s) > 3 * abs(d0) else s
    m[0], m[-1] = end(h[0], h[1], d[0], d[1]), end(h[-1], h[-2], d[-1], d[-2])
    q = np.clip(q, x[0], x[-1])
    i = np.clip(np.searchsorted(x, q, side='right') - 1, 0, len(x) - 2)
    s, t = q - x[i], (m[i] + m[i + 1] - 2 * d[i]) / h[i]
    return y[i] + s * (m[i] + s * ((d[i] - m[i]) / h[i] - t + s * (t / h[i])))


def current_table(java=None):
    """the match's table now, out of ShooterConstants.java -> f(distance)"""
    java = Path(java or HERE.parents[1] / 'TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Constants/ShooterConstants.java')
    text = java.read_text(encoding='utf-8')
    x, y = (np.array([float(v) for v in re.search(n + r'\s*=\s*new ArrayList<>\(Arrays\.asList\(([^)]*)\)', text).group(1).split(',')]) for n in ('FLYWHEEL_DISTANCES', 'FLYWHEEL_VELOCITIES'))
    if len(x) > 20:
        return lambda q: pchip(x, y, q)
    deg = min(int(re.search(r'FLYWHEEL_FIT_DEGREE\s*=\s*(\d+)', text).group(1)), 6, len(x) - 1)
    out = float(re.search(r'FLYWHEEL_FIT_EXTRAPOLATE_INCHES\s*=\s*([\d.]+)', text).group(1))
    c = np.polyfit((x - x.mean()) / np.ptp(x) * 2, y, deg)
    return lambda q: np.polyval(c, (np.clip(q, x[0] - out, x[-1] + out) - x.mean()) / np.ptp(x) * 2)


# ---------------------------------------------------------------- the fit
JUMP = 4.  # in between two stops' camera - odometry: 0.86 in of noise each never gives that
ANGLE, GAIN, SLOPE, DRAG, LIFT, CAM, ODO = range(7)
REST = slice(7, 13)
CAM_SLOPE, CAM_DIST, WEAR, WAS_GAIN, WAS_ANGLE, V_BIAS, V_SLOPE, E_BIAS, E_SLOPE, BEND, CURVE = range(13, 24)
NS, NP = 13, 24  # the shooter + odometry, all shared unknowns. The shooter is the one of the last stop: WEAR and WAS_* say how it was before

PRIOR = dict(mean=dict(angle=59.5, gain=math.log(.5), slope=0., drag=math.log(.45), lift=0.),
             angle=3., gain=.08, slope=.2, drag=.3, lift=.25, cam=1., odo=1., rest=.015, rest_len=10., cam_slope=.5, cam_dist=.3, cam_stop=.35, stop_dist=.5, bend=4., curve=.5, wear=.0015, was_gain=.05, was_angle=2.5,
             launch=True, see_v=.01, see_e=.45, v_bias=.025, v_slope=.012, v_stop=.008, e_bias=.6, e_slope=.35, e_stop=.3,
             ball_v=.018, most_v=.04, ball_angle=1.5, ball_side=1., ball_h=1., floor_h=.5, floor_dist=.7, garbage=.05, robust_odo=True)


class Data:
    """the bursts as arrays: K stops, n balls"""

    def __init__(self, bursts, prior):
        self.K = len(bursts)
        self.w = np.array([b.target for b in bursts], float)
        self.odo = np.array([b.odo_dist for b in bursts], float)
        self.phi = np.array([b.phi for b in bursts], float)
        self.cam, self.cam_sd = np.full(self.K, np.nan), np.ones(self.K)
        stop, h, sd, y, stay, idx, v, e, dim = ([] for _ in range(9))
        for k, b in enumerate(bursts):
            d = [(q.dist, q.dist_sd) for q in b.balls if q.grade != 'X' and np.isfinite(q.dist) and np.isfinite(q.dist_sd)]
            if d:
                self.cam[k], self.cam_sd[k] = np.median([v[0] for v in d]), max(prior['floor_dist'], np.median([v[1] for v in d]))
            for i, q in enumerate(sorted(b.balls, key=lambda q: q.t0)):
                good, judged = q.grade != 'X' and np.isfinite(q.h), q.outcome != '?' and q.p_in is not None
                if not good and not judged:
                    continue
                stop.append(k)
                idx.append(i)
                h.append(q.h if good else np.nan)
                s = math.sqrt(max(0., q.cov[1, 1])) if good else 1.
                dim.append(2. if q.grade == 'B' else 1.)
                sd.append(max(prior['floor_h'], s * dim[-1]))
                left = good and prior['launch'] and np.isfinite(q.v) and q.v > 0 and np.isfinite(q.elev)
                v.append(math.log(q.v / (b.target * SURF)) if left else np.nan)
                e.append(q.elev if left else np.nan)
                y.append(np.nan if not judged else 1. if q.outcome == 'bounced' else q.p_in)
                stay.append(np.nan if y[-1] != y[-1] or y[-1] < .5 else q.outcome != 'bounced')
        self.stop, self.idx = np.array(stop, int), np.array(idx, int)
        self.h, self.sd, self.y, self.stay, self.v, self.e, self.dim = (np.array(q, float) for q in (h, sd, y, stay, v, e, dim))
        self.n = len(stop)


class Fit:
    """Gauss-Newton + Fisher for in/out, 95/5 mixture for wrong heights, Laplace covariance. Unknowns: the NP shared ones, then per stop: camera
    height, distance, launch speed and launch angle errors"""

    def __init__(self, prior=None):
        self.o = p = {**PRIOR, **(prior or {})}
        m = p['mean']
        self.mu0 = np.array([m['angle'], m['gain'], m['slope'], m['drag'], m['lift'], 0, 0] + [0.] * (NP - 7))
        C = np.diag(np.array([p['angle'], p['gain'], p['slope'], p['drag'], p['lift'], p['cam'], p['odo']] + [1.] * len(KN) + [p[k] for k in ('cam_slope', 'cam_dist', 'wear', 'was_gain', 'was_angle', 'v_bias', 'v_slope', 'e_bias', 'e_slope', 'bend', 'curve')]) ** 2)
        C[REST, REST] = _rbf(KN, KN, p['rest'], p['rest_len']) + 1e-8 * np.eye(len(KN))
        self.gp = np.linalg.inv(C[REST, REST])
        self.P0 = np.linalg.inv(C)
        self.mu, self.C = self.mu0.copy(), C
        self.sv, self.sa, self.through, self.stays, self.kept = p['ball_v'], p['ball_angle'], .96, .95, (0., 0.)  # sv, sa: how much balls differ in ln speed and in angle (deg)
        self.m0, self.ms = .9, .7
        self.data, self.stop_dist, self.offset = None, p['stop_dist'], 0.

    def rest(self, d):
        return _rbf(d, KN, self.o['rest'], self.o['rest_len']) @ self.gp

    def model(self, par, w, d, phi):
        x = np.log(w / W_REF)
        lg = par[..., GAIN] + par[..., SLOPE] * x + par[..., CURVE] * x * x + (par[..., REST] * self.rest(np.asarray(d, float))).sum(-1)
        return cross(w * SURF * np.exp(lg), par[..., ANGLE] + par[..., BEND] * np.log(w / W_REF), EXIT_Z, AIR, np.exp(par[..., DRAG]), 0., par[..., LIFT], 0., 0., d + par[..., ODO], phi)

    def then(self, par, age, before):
        """the shooter at each stop. age: stops after the last one (<= 0), before: is it before the change"""
        p = np.tile(par, (len(age), 1))
        p[:, GAIN] += par[WEAR] * age + par[WAS_GAIN] * before
        p[:, ANGLE] += par[WAS_ANGLE] * before
        return p

    def jac(self, par, w, d, phi, age=None, before=None):
        """h and dh/d(shared unknowns), the flight's part only: the camera's columns stay 0"""
        age, before = (np.zeros(len(w)) if q is None else np.asarray(q, float) for q in (age, before))
        step = {ANGLE: .3, GAIN: .004, DRAG: .05, LIFT: .03, ODO: .2}
        pars = np.tile(self.then(par, age, before), (1 + 2 * len(step), 1, 1))
        for i, (k, s) in enumerate(step.items()):
            pars[1 + 2 * i, :, k] += s
            pars[2 + 2 * i, :, k] -= s
        h = self.model(pars, *(np.broadcast_to(q, pars.shape[:2]) for q in (w, d, phi)))[0]
        J = np.zeros((len(w), NP))
        for i, (k, s) in enumerate(step.items()):
            J[:, k] = (h[1 + 2 * i] - h[2 + 2 * i]) / (2 * s)
        J[:, SLOPE], J[:, BEND] = J[:, GAIN] * np.log(w / W_REF), J[:, ANGLE] * np.log(w / W_REF)
        J[:, REST], J[:, CURVE] = J[:, GAIN:GAIN + 1] * self.rest(d), J[:, GAIN] * np.log(w / W_REF) ** 2
        J[:, WEAR], J[:, WAS_GAIN], J[:, WAS_ANGLE] = J[:, GAIN] * age, J[:, GAIN] * before, J[:, ANGLE] * before
        return h[0], J

    def goes(self, h, u, into, along, ok):
        return ndtr((margin(u, h, into, along) - self.m0) / self.ms) * (ok > 0) * self.through

    def tau2(self, J):
        return (J[:, GAIN] * self.sv) ** 2 + (J[:, ANGLE] * self.sa) ** 2

    def camera_columns(self, D):
        """what the camera adds to a height, per ball"""
        c = np.zeros((D.n, NP + 4 * D.K))
        c[:, CAM], c[:, CAM_SLOPE] = 1, (D.odo[D.stop] - 52) / 20
        c[np.arange(D.n), NP + D.stop] = 1
        return c

    def launch_rows(self, D, par, d, age, before):
        """the camera's launch speed and angle, balls x 2: residual, variance, derivatives. The flight's height is told what they say"""
        o, K, s, x, lw = self.o, D.K, D.stop, (D.odo - 52) / 20, np.log(D.w / W_REF)
        P = np.zeros((2, K, NP + 4 * K))
        P[0][:, [GAIN, SLOPE, CURVE, WEAR, WAS_GAIN, V_BIAS, V_SLOPE]] = np.stack([np.ones(K), lw, lw * lw, age, before, np.ones(K), x], 1)
        P[0][:, REST] = self.rest(d)
        P[1][:, [ANGLE, WAS_ANGLE, E_BIAS, E_SLOPE, BEND]] = np.stack([np.ones(K), before, np.ones(K), x, lw], 1)
        for j in (0, 1):
            P[j][np.arange(K), NP + (2 + j) * K + np.arange(K)] = 1
        P = P[:, s]
        seen = np.stack([D.v, D.e])
        r = np.where(np.isfinite(seen), np.nan_to_num(seen) - P @ par, 0)
        own = np.array([[self.sv], [self.sa]]) ** 2
        R = own + (np.array([[o['see_v']], [o['see_e']]]) * D.dim) ** 2
        wide = np.array([[.5], [40.]])
        good = np.exp(-.5 * r ** 2 / R) / np.sqrt(2 * np.pi * R) * (1 - o['garbage'])
        w = good / (good + o['garbage'] / wide) * np.isfinite(seen)
        return r, R, P, w, own / R * w

    def fit(self, bursts, iters=8, change=0):
        """change: the first stop of the shooter as it is now, 0 = it never changed"""
        D = self.data = Data(bursts, self.o)
        age, before = np.arange(D.K) - D.K + 1., (np.arange(D.K) < change) * 1.
        K, n, N, s = D.K, D.n, NP + 4 * D.K, D.stop
        x0 = np.concatenate([self.mu0, np.zeros(4 * K)])
        x = np.concatenate([self.mu, np.zeros(4 * K)])
        P0, C = np.zeros((N, N)), np.zeros((N, N))
        P0[:NP, :NP], C[:NP, :NP] = self.P0, self.C
        off = (D.cam - D.odo)[np.isfinite(D.cam)]
        jumped = self.o['robust_odo'] and len(off) > 1 and np.ptp(off) > JUMP
        self.stop_dist = 3. if jumped else self.o['stop_dist']  # odometry that jumped tells one stop nothing about another: the camera's distance alone
        own = np.repeat([self.o['cam_stop'], self.stop_dist, self.o['v_stop'], self.o['e_stop']], K) ** 2
        P0[NP:, NP:], C[NP:, NP:] = np.diag(1 / own), np.diag(own)
        c, have, lab, at = self.camera_columns(D), np.isfinite(D.h), np.isfinite(D.y), np.arange(n)
        m, y = np.where(have, D.h, 0), np.where(lab, D.y, .5)
        seen, H = np.isfinite(D.cam), np.zeros((K, N))
        H[:, ODO] = H[:, CAM_DIST] = 1
        H[np.arange(K), NP + K + np.arange(K)] = 1
        H = H[seen] / D.cam_sd[seen, None]
        p0 = np.full(n, np.nan)
        for it in range(iters):
            par, jit = x[:NP], x[NP + K:NP + 2 * K]
            d = D.odo + jit
            hs, Js = self.jac(par, D.w, d, D.phi, age, before)
            h, J = hs[s], np.zeros((n, N))
            J[:, :NP] = Js[s]
            J[at, NP + K + s] = Js[s, ODO]
            tau2, raw = self.tau2(Js)[s], np.where(have, m - h - c @ x, 0)
            plain = J, tau2, tau2 + D.sd ** 2
            rl, Rl, Jl, wl, tell = self.launch_rows(D, x, d, age, before)
            by = tell * np.stack([J[:, GAIN], J[:, ANGLE]])  # in of height per unit of launch residual
            h = h + (by * rl).sum(0)
            J = J - np.einsum('jn,jnk->nk', by, Jl)
            tau2 = tau2 - (by ** 2 / np.maximum(tell, 1e-12) * np.array([[self.sv], [self.sa]]) ** 2).sum(0)
            Jo = J + c
            R = tau2 + D.sd ** 2
            res = np.where(have, m - h - c @ x, 0)
            # the fit's own doubt belongs in the outlier test: early on a big miss is the model's fault, not the camera's
            S = R + (np.einsum('ij,jk,ik->i', Jo, C, Jo) if it == 0 or n <= 8 else 0)
            inl = (1 - self.o['garbage']) * np.exp(-.5 * res ** 2 / S) / np.sqrt(2 * np.pi * S)
            rw = inl / (inl + self.o['garbage'] / 60) * have
            P = P0
            if self.o['robust_odo']:
                P = P0.copy()
                at_d = np.arange(NP + K, NP + 2 * K)
                P[at_d, at_d] *= 5 / (4 + (jit / self.stop_dist) ** 2)
            A = P + (Jo * (rw / R)[:, None]).T @ Jo + H.T @ H
            g = Jo.T @ (rw / R * res) - P @ (x - x0)
            for j in (0, 1):
                A = A + (Jl[j] * (wl[j] / Rl[j])[:, None]).T @ Jl[j]
                g = g + Jl[j].T @ (wl[j] / Rl[j] * rl[j])
            g = g + H.T @ (((D.cam - D.odo) - par[ODO] - par[CAM_DIST] - jit)[seen] / D.cam_sd[seen])
            if it >= 1 and lab.any():
                # P(through) along each ball's own path as a function of its height, by sweeping the speed
                sw = np.exp(np.linspace(-.16, .16, 17))
                r = self.model(np.broadcast_to(self.then(par, age, before)[:, None], (K, 17, NP)), D.w[:, None] * sw, np.broadcast_to(d[:, None], (K, 17)), np.broadcast_to(D.phi[:, None], (K, 17)))
                Q = self.goes(*r[:4], r[5])
                mono = np.all(np.diff(r[0], axis=1) > 0, axis=1)
                kal = rw * tau2 / R
                sd, e = np.sqrt(tau2 * (1 - kal)), .25
                mid = (h + kal * res)[:, None] + (1 - kal)[:, None] * [0, e, -e, 0, 0] - kal[:, None] * [0, 0, 0, e, -e]
                q = np.array([np.interp(mid[i][:, None] + sd[i] * GX, r[0][k], Q[k]) @ GW for i, k in enumerate(s)]) * .96 + .02
                p0 = q[:, 0]
                D1 = J * ((q[:, 1] - q[:, 2]) / (2 * e))[:, None] + c * ((q[:, 3] - q[:, 4]) / (2 * e))[:, None]
                lk = y * p0 + (1 - y) * (1 - p0)
                a = (2 * y - 1) * mono[s]
                A = A + (D1 * (a ** 2 / (p0 * (1 - p0)))[:, None]).T @ D1
                g = g + D1.T @ (a / lk)
            dx = np.linalg.solve(A, g)
            dx = dx * min(1, 1 / max(1e-9, np.max(np.abs(dx[:5] / np.array([3, .1, .3, .4, .3])))))
            x = x + dx
            C = np.linalg.inv(A)
            if have.sum() >= 4 and it >= 1:
                # ball scatter: what camera, angle and pose don't explain, shrunk to the prior
                Jh, R1 = plain[0], plain[2]
                ex = (raw ** 2 + np.einsum('ij,jk,ik->i', Jh + c, C, Jh + c) - D.sd ** 2 - (Jh[:, ANGLE] * self.sa) ** 2) / Jh[:, GAIN] ** 2
                ew = rw * (Jh[:, GAIN] ** 2 / R1) ** 2
                ew = np.minimum(ew / max(1e-9, np.quantile(ew, .9)), 1)
                self.sv = float(np.clip(math.sqrt(max(1e-6, (8 * self.o['ball_v'] ** 2 + (ew * ex).sum()) / (8 + ew.sum()))), .006, self.o['most_v']))
            if it >= 1 and self.o['launch']:
                # against the mean of its own stop: a hood that moved between stops isn't scatter
                n1 = np.maximum(np.bincount(s, wl[1], K), 1e-9)
                dev = (rl[1] - (np.bincount(s, wl[1] * rl[1], K) / n1)[s]) ** 2
                left = np.maximum(1 - 1 / np.maximum(n1, 1), 0)[s]
                ex = dev - left * (self.o['see_e'] * D.dim) ** 2
                self.sa = float(np.clip(math.sqrt(max(.01, (8 * self.o['ball_angle'] ** 2 + (wl[1] * ex).sum()) / (8 + (wl[1] * left).sum()))), .4, 3.))
        self.rows = np.concatenate([Jo, *Jl]), np.concatenate([res, *rl]), np.concatenate([rw / R, *(wl / Rl)]), np.tile(s, 3)
        clear = p0 > .85 * (self.through * .96 + .02)
        self.through = float(np.clip((6 * .93 + (D.y[clear & lab] > .5).sum()) / (6 + (clear & lab).sum()), .3, .98))
        kept = np.isfinite(D.stay)
        self.kept = float(D.stay[kept].sum()), float((1 - D.stay[kept]).sum())
        self.stays = float((9.5 + self.kept[0]) / (10 + sum(self.kept)))
        self.offset = float(x[ODO] + (x[NP + 2 * K - 1] if jumped else 0))  # what to add to the odometry now
        self.x, self.full, self.mu, self.C, self.rw, self.res, self.p0 = x, C, x[:NP], C[:NP, :NP], rw, res, p0
        return self

    def changes(self):
        """ln Bayes factor per stop: gain, hood or both jumped just before it, against no change (linearised round the fit)"""
        D, S, out = self.data, np.diag([1 / self.o['was_gain'] ** 2, 1 / self.o['was_angle'] ** 2]), np.full(self.data.K, -np.inf)
        J, res, W, stop = self.rows
        per, back = J[:, [GAIN, ANGLE]], J @ self.full
        for k in range(1, D.K):
            a = per * (stop < k)[:, None]
            wa = a * W[:, None]
            M, b = S + wa.T @ a - (wa.T @ back) @ (J.T @ wa), wa.T @ res
            one = .5 * b ** 2 / np.diag(M) - .5 * np.log(np.diag(M) / np.diag(S))
            both = .5 * b @ np.linalg.solve(M, b) - .5 * np.linalg.slogdet(M @ np.linalg.inv(S))[1]
            out[k] = np.logaddexp.reduce([one[0] + math.log(.4), one[1] + math.log(.4), both + math.log(.2)])
        return out

    def predict(self, ds, draws=10, seed=1, lw=LW, phi=None):
        """P(in | target speed) per draw of what is still unknown, for a match: [draws, distances, speeds]. Distance here is the true one"""
        r = np.random.default_rng(seed)
        ds, of = np.asarray(ds, float), [*range(NS), BEND, CURVE]
        z = np.concatenate([r.normal(size=(draws // 2, NS)), r.normal(size=(draws // 2, 2))], 1)
        par = self.mu[of] + np.concatenate([z, -z]) @ np.linalg.cholesky(self.C[np.ix_(of, of)] + 1e-12 * np.eye(len(of))).T
        p7 = np.stack([np.radians(par[:, ANGLE]), np.exp(par[:, DRAG]), par[:, LIFT], par[:, GAIN], par[:, SLOPE], np.radians(par[:, -2]), par[:, -1]], 1)
        q, c = np.empty((len(par), len(ds), len(lw))), np.ascontiguousarray
        phi = phi_of(ds) + 4 if phi is None else np.asarray(phi, float)
        if _K.in_grid(len(par), c(p7), c(par[:, REST] @ self.rest(ds).T), len(ds), c(ds), c(np.radians(phi)), len(lw), c(lw), math.log(SURF), math.log(W_REF), AIR, EXIT_Z,
                      np.radians(self.sa * X3), MATCH_DIST_SD * X3, W3, self.m0, self.ms, math.radians(self.o['ball_side']), q):
            raise MemoryError
        q *= self.through * self.stays
        out, step = np.zeros_like(q), lw[1] - lw[0]
        for a, wa in zip(GX, GW):
            t = np.clip((np.log(np.maximum(200, np.exp(lw))) + self.sv * a - lw[0]) / step, 0, len(lw) - 1.001)
            i = t.astype(int)
            out += wa * ((1 - (t - i)) * q[:, :, i] + (t - i) * q[:, :, i + 1])
        return out

    def stay_draws(self, n):
        """share of the balls that stay in, as far as it is known, over the share in use"""
        a, b = self.kept
        return np.random.default_rng(3).beta(9.5 + a, .5 + b, n)[:, None] / self.stays

    def best(self, ds=KNOTS, draws=40, top=W_TOP, lw=LW, **kw):
        """-> best target speed, its mean P(in), and per draw: P(in) there, the best P(in) possible"""
        q = self.predict(ds, draws, lw=lw, **kw)
        x = min((math.log(top) - lw[0]) / (lw[1] - lw[0]), len(lw) - 1.001)
        edge = q[:, :, int(x)] * (1 - x % 1) + q[:, :, int(x) + 1] * (x % 1)  # as fast as the wheel goes: between two speeds of the grid
        ok = np.exp(lw) <= top + 1
        q, mean, n = np.where(ok, q, 0), np.where(ok, q.mean(0), 0), np.arange(len(ds))
        k = np.clip(mean.argmax(1), 1, len(lw) - 2)
        a, b, c = mean[n, k - 1], mean[n, k], mean[n, k + 1]
        den = a - 2 * b + c
        v = lw[k] + np.where(den < -1e-9, np.clip(.5 * (a - c) / np.where(den < -1e-9, den, 1), -1, 1), 0) * (lw[1] - lw[0])
        flat = edge.mean(0) > b + 1e-9
        return np.where(flat, top, np.minimum(np.exp(v), top)), np.maximum(b, edge.mean(0)), np.where(flat, edge, q[:, n, k]), np.maximum(q.max(2), edge)


# ---------------------------------------------------------------- the session
LEARN = [(45., 1.), (66., 1.), (36., 1.), (54., 1.035), (33., 1.), (72., .965), (42., 1.), (60., 1.035), (45., 1.)]
MORE = [(39., 1.), (48., .965), (72., 1.)]
# the ends of 42-72 in are where a table goes wrong; the near one last: it feels a moved hood most
CHECKS = [(70.5, 51., 42.), (72., 57., 40.5)]
LOSS_MORE, COVERED, P_CHECK, GOOD, RISK = .06, .35, .02, .8, .03
EXTRA = 2  # stops at the weakest distance while the risk is over RISK
TOO_RISKY = .1  # still this likely to be bad somewhere after the extra stops: no PASS
ROBOT_LOW, ROBOT_TOP, ROBOT_SHARE, SPOT = 1200., 2250., .118, 4.  # CameraBurst: 1200-2250, within 12 % of the table it holds, within 4 in of the spot
SURE, DOUBT, LATE, LOOKS = .3, .1, -.5, 3  # a missed change costs a wrong table, a false one 8 balls. Between them, or if the last stop alone smells: one more look from 45 in
CHANGED = .15  # how often a shooter changes during a session, before any ball is seen
FAR = KNOTS >= 42


def one_dip(v):
    """the nearest speeds that fall, then rise: the robot refuses a second dip"""
    def rising(y):
        out = []
        for q in y:
            out.append([q, 1])
            while len(out) > 1 and out[-2][0] > out[-1][0]:
                b, a = out.pop(), out.pop()
                out.append([(a[0] * a[1] + b[0] * b[1]) / (a[1] + b[1]), a[1] + b[1]])
        return np.concatenate([[m] * n for m, n in out]) if out else np.zeros(0)
    tries = [np.concatenate([rising(v[:k][::-1])[::-1], rising(v[k:])]) for k in range(len(v) + 1)]
    return min(tries, key=lambda t: ((t - v) ** 2).sum())


def ask_speed(wish, held, station, stands, role='learn', top=None):
    """what to ask for from where the robot really stands (its own odometry), inside what CameraBurst takes -> (ticks/s, '') or (None, 'Closer by 2 in').
    wish(d): the speed the tuner wants at d; held: the table the robot holds speeds against, f(d) or (d, v).
    A check is shot with exactly the table's speed, a learning ball may be up to 3 % off"""
    limit = min(ROBOT_TOP, top or ROBOT_TOP)
    usual = held if callable(held) else lambda d: float(pchip(*held, d))

    def at(d):
        want, base = wish(d), usual(d)
        got = min(max(want, ROBOT_LOW, base * (1 - ROBOT_SHARE)), limit, base * (1 + ROBOT_SHARE))
        return float(got) if abs(got / want - 1) <= (.03 if role != 'check' else 1e-6) else None
    speed = at(stands) if abs(stands - station) <= SPOT else None
    if speed is not None:
        return speed, ''
    fit = [d for d in station + np.arange(-SPOT + .5, SPOT, .5) if at(d) is not None]
    if not fit:
        return None, 'The table on the robot is too far from the new one: send it the new one first'
    by = min(fit, key=lambda d: abs(d - stands)) - stands
    return None, f'{"Closer" if by < 0 else "Farther"} by {max(1, round(abs(by)))} in'


class Tuner:
    """a pure function of the bursts added, in their order: replay gives the same table.
    away: the side of the HIVE away from the laptop, for far spots. left = smaller x in the field (a laptop at x 194 wants 'left')"""

    def __init__(self, away='right', top=W_TOP, prior=None, current=None):
        self.away, self.top, self.prior, self.current = away, top, prior, current
        self.learned, self.checking, self.todo = [], [], [(d, f, 'learn') for d, f in LEARN[:-1]] + [(*LEARN[-1], 'anchor')]
        self.phase, self.tries, self.notes = 'learn', 0, []
        self.more = self.again = False
        self.since = 0  # the first stop of the shooter as it is now
        self.fit, self._table = Fit(prior), None
        self.stat, self.odd, self.fails, self.missed, self.checked_stops, self.looks, self.extra = {}, [], 0, '', 0, 0, 0
        self.now = None
        self.held = None  # a judged check that waits for one more stop

    # ---- the table

    def table(self):
        if self._table is None:
            v, p, at, best = self.fit.best(draws=16 if self.phase == 'learn' and self.todo else 40, top=self.top)
            ratio = at / np.maximum(best, .05)
            good = np.flatnonzero(p >= COVERED)
            lo = np.quantile(at * self.fit.stay_draws(len(at)), .1, axis=0)
            loss = 1.
            if len(good):
                near = good[np.abs(np.arange(len(v))[:, None] - good).argmin(1)]
                v, loss = np.round(one_dip(v[near]), 1), float((1 - ratio[:, good].mean(0)).max())
            self.covered = p >= COVERED
            self.covered[v <= ROBOT_LOW] = False  # it wants less than the robot is asked for: nobody could check that
            v = np.maximum(v, ROBOT_LOW)
            self._table = Table(KNOTS.copy(), v, p, lo, loss, zlib.crc32(np.round(v * 10).astype('<i4').tobytes()) & 0x7fffffff or 1)  # same speeds, same id, whoever computes them
        return self._table

    def risk(self, draws=100):
        """chance that some covered distance in 42-72 in makes under 80 % of the best possible, and the distance it would most likely be"""
        t = self.table()
        at = np.flatnonzero(self.covered & FAR)
        if not len(at):
            return 1., 45.
        q = np.where(np.exp(LW) <= self.top + 1, self.fit.predict(KNOTS[at], draws, seed=2), 0)
        x = np.clip((np.log(t.v[at]) - LW[0]) / (LW[1] - LW[0]), 0, len(LW) - 1.001)
        i, n = x.astype(int), np.arange(len(at))
        ratio = ((1 - (x - i)) * q[:, n, i] + (x - i) * q[:, n, i + 1]) / np.maximum(q.max(2), .02)
        return float((ratio.min(1) < GOOD).mean()), float(KNOTS[at][(ratio < GOOD + .05).mean(0).argmax()])

    def speed(self, d, factor=1.):
        """target for a robot that stands d in away by its own odometry"""
        t = self.table()
        return float(max(ROBOT_LOW, min(self.top, pchip(t.d, t.v, d + self.fit.offset) * factor)))

    def ask(self, station, factor, stands, role='learn', held=None, top=None):
        """ask_speed() with this tuner's own table. held: none = the match's"""
        if held is None:
            held = self.now = self.now or current_table()
        return ask_speed(lambda d: self.speed(d, factor), held, station, stands, role, top)

    def reach(self, d):
        t = self.table()
        good = t.d[self.covered]
        return d if not len(good) or np.abs(good - d).min() < 1 else float(good[np.abs(good - d).argmin()])

    # ---- what to shoot

    def next(self):
        if not self.todo:
            return None
        d, f, role = self.todo[0]
        d = self.reach(d)
        return d, f, role, self.away if d >= 50 else 'either'

    def add(self, b):
        if not b.used or not self.todo or not any(np.isfinite(q.h) and q.grade != 'X' for q in b.balls):
            return
        k = self.which(b)
        if k is not None:
            self.todo.pop(k)
        if self.phase == 'check':
            if k is None:
                return
            self.checking.append(b)
            if not self.todo:
                self.judge()
            return
        self.learned.append(b)
        self.refit()
        if not self.todo:
            self.after_learning()

    def which(self, b):
        """the planned spot this burst was: the first one, unless an earlier stop was taken out and the list starts over. None: one more ball to learn from"""
        if abs(b.station - self.next()[0]) < .01 and (b.role == 'check') == (self.phase == 'check'):
            return 0
        near = [(abs(self.reach(d) - b.station), k) for k, (d, _, role) in enumerate(self.todo) if (role == 'check') == (b.role == 'check')]
        return min(near)[1] if near and min(near)[0] <= SPOT else None

    def refit(self):
        self.fit, self._table = Fit(self.prior).fit(self.learned, change=self.since), None

    def after_learning(self):
        if self.changed():
            return
        if self.held is not None:
            held, self.held = self.held, None
            return self.decide(*held)
        if not self.again:
            self.again = True
            k = self.odd_one()
            if k is not None:
                b = self.learned.pop(k)
                self.notes.append('The stop at %.0f in fits no other' % b.station)
                self.odd.append(b.station)
                self.refit()
                self.todo = [(b.station, 1., 'learn')]
                return
        if self.table().loss >= LOSS_MORE and not self.more:
            self.more = True
            self.todo = [(d, f, 'learn') for d, f in MORE]
            return
        self.freeze()

    def freeze(self):
        self.phase, self.checking = 'check', []
        self.checked = self.table()
        self.todo = [(d, 1., 'check') for d in CHECKS[min(self.tries, 1)]]

    # ---- does it hold

    def heights(self, bursts, fit=None):
        """per burst: mean height error against the fit, its variance from balls and spot alone, its row of derivatives"""
        f = fit or self.fit
        D = Data(bursts, f.o)
        extra = np.zeros(D.K)
        see = np.isfinite(D.cam)
        a, b = f.stop_dist ** 2, D.cam_sd ** 2
        extra[see] = ((D.cam - D.odo - f.mu[ODO] - f.mu[CAM_DIST]) * a / (a + b))[see]
        v_d = np.where(see, a * b / (a + b), a)
        h, J = f.jac(f.mu, D.w, D.odo + extra, D.phi)
        J[:, CAM], J[:, CAM_SLOPE] = 1, (D.odo - 52) / 20
        r, v = np.full(D.K, np.nan), np.full(D.K, np.nan)
        off = h + f.mu[CAM] + f.mu[CAM_SLOPE] * J[:, CAM_SLOPE]
        for k in range(D.K):
            i = np.flatnonzero((D.stop == k) & np.isfinite(D.h))
            if not len(i):
                continue
            R = f.tau2(J[k:k + 1])[0] + D.sd[i] ** 2
            e = D.h[i] - off[k]
            keep = np.abs(e - np.median(e)) < 4 * np.sqrt(R)
            if not keep.any():
                keep[:] = True
            r[k], v[k] = e[keep].mean(), R[keep].mean() / keep.sum() + J[k, ODO] ** 2 * v_d[k] + f.o['cam_stop'] ** 2
        return r, v, J

    def changed(self):
        """did belts or hood change during the session? Then the old stops only tell how the ball flies"""
        lb = self.fit.changes()
        lb[:self.since + 1] = -np.inf
        top = lb.max(initial=-np.inf)
        if not np.isfinite(top):
            return False
        odds = CHANGED / (1 - CHANGED) / (len(lb) - 1) * np.exp(lb - top).sum() * math.exp(min(top, 50))
        self.stat.setdefault('change', []).append(round(odds / (1 + odds), 3))
        if odds / (1 + odds) < SURE:
            if odds / (1 + odds) < DOUBT and lb[-1] < LATE or self.looks >= LOOKS:
                return False
            self.looks += 1
            self.phase, self.todo = 'learn', [(45., 1., 'anchor')]
            return True
        self.since = int(lb.argmax())
        self.notes.append('The shooter changed before stop %d' % (self.since + 1))
        self.refit()
        self.phase, self.todo = 'learn', [(d, f, 'learn') for d, f in ((66., 1.), (42., 1.), (54., 1.))[:max(2, 4 - len(self.learned) + self.since)]]
        return True

    def odd_one(self):
        r, v, _ = self.heights(self.learned)
        z = []
        for k in range(len(self.learned)):
            if k < self.since or not abs(r[k]) > math.sqrt(v[k]):  # fits even with itself in: leaving it out can't make it 3.5 sd
                z.append(0.)
                continue
            f = Fit(self.prior).fit(self.learned[:k] + self.learned[k + 1:], iters=5, change=self.since - (k < self.since))
            e, w, J = self.heights([self.learned[k]], f)
            z.append(abs(e[0]) / math.sqrt(w[0] + J[0] @ f.C @ J[0]))
        self.stat['left_out'] = [round(float(q), 2) for q in z]
        k = int(np.argmax(z))
        return k if z[k] > 3.5 else None

    def judge(self):
        f, c = self.fit, self.checking
        r, v, J = self.heights(c)
        chi = r @ np.linalg.solve(np.diag(v) + J @ f.C @ J.T, r)
        seen = [(b, q) for b in c for q in b.balls if q.grade != 'X' and q.p_in is not None and q.outcome != '?']
        d = np.array([b.odo_dist + f.offset for b in c])
        q = f.predict(d, 20, phi=[b.phi for b in c]).mean(0)
        exp = {id(b): np.interp(math.log(b.target), LW, q[k]) for k, b in enumerate(c)}
        got, n = sum(q.p_in for _, q in seen if q.outcome != 'bounced'), len(seen)
        p_h, p_n = float(chdtrc(len(c), chi)), float(bdtr(round(got), n, np.mean([exp[id(b)] for b, _ in seen]))) if n else 1.
        self.stat.setdefault('check', []).append((p_h, p_n, [round(float(x), 2) for x in r]))
        k = int(np.argmax(np.abs(r) / np.sqrt(v)))
        self.missed = f'At {c[k].station:.0f} in the balls came {abs(r[k]):.1f} in too {"high" if r[k] > 0 else "low"}.' if p_h < P_CHECK else f'{got:.0f} of {n} balls went in, {np.mean(list(exp.values())) * n:.0f} were expected.'
        worst = [c[k].station for k in np.argsort(-np.abs(r / np.sqrt(v)))[:2]]
        self.learned, self.checking = self.learned + c, []
        self.tries += 1
        self.checked_stops += len(c)
        self.refit()
        looks = self.looks
        if not self.changed():
            self.decide(p_h >= P_CHECK and p_n >= P_CHECK, self.checked, worst)
        elif self.looks > looks:
            self.held = p_h >= P_CHECK and p_n >= P_CHECK, self.checked, worst

    def decide(self, good, old, worst):
        if not good:
            self.fails += 1
            self.phase = 'fail' if self.fails >= 2 else 'learn'
            self.todo = [] if self.fails >= 2 else [(d, 1., 'learn') for d in worst]
            return
        new = self.table()
        both = self.covered & (old.p >= COVERED)
        self.stat['risk'] = self.risk()
        if self.stat['risk'][0] >= RISK and self.extra < EXTRA:
            self.extra += 1
            self.held = good, old, worst
            self.phase, self.todo = 'learn', [(self.stat['risk'][1], 1., 'learn')]
            return
        if (np.abs(new.v / old.v - 1) / np.where(FAR, .01, .03))[both].max(initial=0) <= 1 or self.tries >= 3:
            self.phase = 'pass' if self.stat['risk'][0] < TOO_RISKY else 'fail'
            if self.phase == 'fail':
                self.missed = f'The balls scatter too much: at {self.stat["risk"][1]:.0f} in I can not tell a good speed from a bad one.'
        else:
            self.freeze()

    # ---- what it says

    def verdict(self):
        n, risk = 4 * len(self.learned), self.stat.get('risk', (math.nan,))[0]
        if self.phase == 'pass':
            t = self.table()
            good = t.d[self.covered]
            return Check('table', 0, risk, RISK, f'Table checked with {4 * self.checked_stops} new balls, not proven. From {good[0]:.0f} to {good[-1]:.0f} in I expect {100 * (1 - t.loss):.0f} % or more of the best this shooter can do.')
        if self.phase == 'fail':
            return Check('table', 2, risk, RISK, ('The new table failed its check twice' if self.fails >= 2 else 'The new table is not safe enough') + ', so the old one stays. ' + self.missed, self.hint())
        if self.phase == 'check':
            return Check('table', 3, risk, RISK, f'I check the table: {len(self.checking)} of {len(self.checking) + len(self.todo)} spots done.', 'Shoot the next spot.')
        why = self.notes[-1] + '. ' if self.notes else ''
        return Check('table', 3, risk, RISK, f'{why}I am still learning: {n} balls so far.', 'Shoot the next spot.')

    def hint(self):
        h = self.hints()
        return h[0]['cure'] if h else 'Look at belts, hood and battery, then press Start over.'

    def hints(self):
        """what the fit itself found out, for the doctor: name, value, its sd, sentence, cure"""
        f, out = self.fit, []
        if not self.learned:
            return out
        sd = np.sqrt(np.diag(f.C))

        def say(name, value, s, text, cure=''):
            out.append(dict(name=name, value=float(value), sd=float(s), say=text, cure=cure))
        if self.since:
            say('changed', self.since + 1, 0, f'The shooter changed before stop {self.since + 1}: hood or belts. Older stops only tell me how the ball flies.', 'Look at the hood screws and the flywheel belts.')
        o, cam, drag = f.mu[ODO], f.mu[CAM], math.exp(f.mu[DRAG])
        if abs(o) > 1 and abs(o) > 2 * sd[ODO] and len(self.learned) >= 3:
            say('odometry', o, sd[ODO], f'The robot thinks it is {abs(o):.1f} in {"closer" if o > 0 else "farther"} than it is.', 'Drive into the GARDEN corner and press MAIN. If it stays: the corner or the HIVE is off its mark.')
        if abs(cam) > 1 and abs(cam) > 2.5 * sd[CAM]:
            say('height', cam, sd[CAM], f'In and out say I measure {abs(cam):.1f} in too {"high" if cam > 0 else "low"}.', "Measure the up CELL's bottom edge: it should be 53.5 in high.")
        if not .30 <= drag <= .62 and abs(f.mu[DRAG] - f.mu0[DRAG]) > 1.5 * sd[DRAG]:
            say('drag', drag, drag * sd[DRAG], 'The balls seem to fly through much thinner or thicker air: my ruler is off.', 'Press Click corners, so I find the HIVE again.')
        if abs(f.mu[E_BIAS]) > 1.2 or abs(f.mu[V_BIAS]) > .05:
            say('launch', f.mu[E_BIAS], sd[E_BIAS], 'Launch angle or speed as I see them do not fit where the balls arrive.', "Press Click corners, so I find the HIVE again. If it stays: measure the up CELL's bottom edge, it should be 53.5 in high.")
        if f.sv > .024:
            say('spread', f.sv, 0, f'The balls leave with {100 * f.sv:.1f} % spread in speed. No table can make that good.', 'Look at the belts, the wheel and the balls.')
        if f.stays < .85:
            say('bounce', 1 - f.stays, 0, f'{100 * (1 - f.stays):.0f} % of the balls that go through the opening bounce back out. The table cannot fix that.')
        for k in self.odd:
            say('odd', k, 0, f'The stop at {k:.0f} in fits no other. I shoot it again.')
        return out

    def describe(self):
        t, f = self.table(), self.fit
        good = t.d[self.covered]
        now = None
        try:
            now = (self.current or current_table())(t.d)
        except (OSError, AttributeError, ValueError):
            pass
        return {'phase': self.phase, 'balls': f.data.n if f.data else 0, 'stops': len(self.learned), 'left': [list(q) for q in self.todo], 'covered': [float(good[0]), float(good[-1])] if len(good) else [],
                'rate': t.p.tolist(), 'rate_low': t.lo.tolist(), 'now': None if now is None else now.tolist(), 'hints': self.hints(), 'notes': list(self.notes),
                'shooter': dict(angle=float(f.mu[ANGLE]), gain=math.exp(f.mu[GAIN]), drag=math.exp(f.mu[DRAG]), lift=float(f.mu[LIFT]), spread=f.sv, stays=f.stays), **self.stat}
