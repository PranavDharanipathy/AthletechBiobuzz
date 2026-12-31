"""One static camera + known robot pose -> each ball's 3D path. Batched Gauss-Newton over a few physical parameters.
Research prototype. Inches, seconds, Pedro frame (z up). Truth and fitter use different aerodynamics on purpose."""
import ctypes
import math
import os
import sys

import torch

if os.name == 'nt':
    ctypes.windll.kernel32.SetPriorityClass(ctypes.windll.kernel32.GetCurrentProcess(), 0x4000)
torch.set_num_threads(6)
torch.set_default_dtype(torch.float64)

G = 386.09
W, H = 1920, 1080
FPS = 30.0
DT = 1 / 40
STEPS = 52
R = 1.4
PI = math.pi

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), '..', '..', '..'))
sys.path.insert(0, os.path.join(ROOT, 'tools'))
import field_geometry as fg  # noqa: E402

CELL = fg.cells()['RED_SCORING']
BOTTOM = torch.tensor(CELL.bottom)
U, HH, N = torch.tensor(CELL.u), torch.tensor(CELL.h), torch.tensor(CELL.n)
AIM = torch.tensor(CELL.center)
PENT = torch.tensor(fg.PENTAGON)


def k_air(mass_g):
    """0.5 rho A / m in 1/in"""
    return 0.5 * 1.2 * PI * (0.0711 / 2) ** 2 / (mass_g / 1000) * 0.0254


# ---------- flight ----------

def fly(p0, v0, kd, kl, axis, wiggle=None, spin=None):
    """RK4. acc = -g - kd v v_vec + kl v (axis x v_vec). spin = (ratio0 * v0 / R, decay) makes kl follow Flight's 1 - exp(-S / 0.3).
    returns P, V: [B, STEPS + 1, 3]"""
    def acc(v, t):
        s = v.norm(dim=-1, keepdim=True)
        kk = kl
        if spin is not None:
            w = spin[0] * math.exp(-t / spin[1])
            kk = kl * (1 - torch.exp(-R * w / s / 0.3))
        a = -kd * s * v + kk * s * torch.linalg.cross(axis, v)
        if wiggle is not None:
            a = a + wiggle[0] * torch.sin(wiggle[1] * t + wiggle[2]) * s * s
        a = a.clone()
        a[..., 2] -= G
        return a
    p, v, P, V = p0, v0, [p0], [v0]
    for i in range(STEPS):
        t = i * DT
        a1 = acc(v, t)
        v2 = v + 0.5 * DT * a1
        a2 = acc(v2, t + 0.5 * DT)
        v3 = v + 0.5 * DT * a2
        a3 = acc(v3, t + 0.5 * DT)
        v4 = v + DT * a3
        a4 = acc(v4, t + DT)
        p = p + DT / 6 * (v + 2 * v2 + 2 * v3 + v4)
        v = v + DT / 6 * (a1 + 2 * a2 + 2 * a3 + a4)
        P.append(p)
        V.append(v)
    return torch.stack(P, 1), torch.stack(V, 1)


def at(P, V, t):
    """cubic Hermite at times t [B, K] after launch"""
    x = torch.nan_to_num(t / DT).clamp(0, STEPS - 1e-6)
    i = x.floor().long()
    u = (x - i)[..., None]
    g = lambda A, j: torch.gather(A, 1, j[..., None].expand(-1, -1, 3))
    a, b, va, vb = g(P, i), g(P, i + 1), g(V, i) * DT, g(V, i + 1) * DT
    u2, u3 = u * u, u * u * u
    return (2 * u3 - 3 * u2 + 1) * a + (u3 - 2 * u2 + u) * va + (3 * u2 - 2 * u3) * b + (u3 - u2) * vb


def crossing(P, V):
    """first pass through the opening's plane from outside while coming down or not: (u, h, t, vel). t = nan if never"""
    side = ((P - BOTTOM) * N).sum(-1)
    hit = (side[:, :-1] > 0) & (side[:, 1:] <= 0)
    never = ~hit.any(1)
    i = hit.to(torch.int64).argmax(1)
    b = torch.arange(len(P))
    f = side[b, i] / (side[b, i] - side[b, i + 1])
    t = ((i + f) * DT)[:, None]
    for _ in range(2):
        p = at(P, V, t)
        v = V[b, i] + f[:, None] * (V[b, i + 1] - V[b, i])
        t = t - ((p - BOTTOM) * N).sum(-1) / (v * N).sum(-1)[:, None]
    p = at(P, V, t)[:, 0]
    t = t[:, 0]
    t = torch.where(never, torch.full_like(t, float('nan')), t)
    d = p - BOTTOM
    return (d * U).sum(-1), (d * HH).sum(-1), t, v


def edge_distance(u, h):
    """signed distance (in) from the pentagon's nearest edge line, + inside"""
    out = []
    for k in range(5):
        a, b = PENT[k], PENT[(k + 1) % 5]
        e = b - a
        out.append(((u - a[0]) * -e[1] + (h - a[1]) * e[0]) / e.norm())
    return torch.stack(out).min(0).values


# ---------- camera ----------

def look_at(cam, target):
    f = target - cam
    f = f / f.norm(dim=-1, keepdim=True)
    up = torch.tensor([0.0, 0.0, 1.0]).expand_as(f)
    r = torch.linalg.cross(f, up)
    r = r / r.norm(dim=-1, keepdim=True)
    d = torch.linalg.cross(f, r)
    return torch.stack([r, d, f], -2)


def rodrigues(w):
    th = w.norm(dim=-1).clamp_min(1e-12)[..., None, None]
    z = torch.zeros_like(w[..., 0])
    K = torch.stack([z, -w[..., 2], w[..., 1], w[..., 2], z, -w[..., 0], -w[..., 1], w[..., 0], z], -1).reshape(w.shape[:-1] + (3, 3))
    return torch.eye(3) + torch.sin(th) / th * K + (1 - torch.cos(th)) / th ** 2 * (K @ K)


def project(X, Rm, C, f, k1=0.0):
    """X [B, K, 3], Rm [B, 3, 3], C [B, 3], f [B] -> px [B, K, 2], depth"""
    q = (X - C[:, None]) @ Rm.transpose(-1, -2)
    z = q[..., 2].clamp_min(1.0)
    xy = q[..., :2] / z[..., None]
    if not isinstance(k1, float) or k1 != 0.0:
        xy = xy * (1 + k1 * (xy ** 2).sum(-1, keepdim=True))
    return xy * f[:, None, None] + torch.tensor([W / 2, H / 2]), z


def hive_points():
    """corners a camera can use: both rims of the up and the down CELL of red and blue (inner rim 12.04 in behind), + pivot axis ends"""
    pts = []
    for name in ('RED_SCORING', 'BLUE_SCORING'):
        c = fg.cells()[name]
        b, u, h, n = (torch.tensor(q) for q in (c.bottom, c.u, c.h, c.n))
        for x, y in PENT:
            for depth in (0.0, -12.04):
                pts.append(b + x * u + y * h + depth * n)
        piv = torch.tensor([c.center[0], 72.0, 43.95])
        for x, y in PENT:            # the down CELL: the up one turned 180 deg about the pivot axis' arm (approx, mirrored through the pivot)
            for depth in (0.0, -12.04):
                q = b + x * u + (14 - y if False else y) * h + depth * n - piv
                pts.append(piv + torch.stack([q[0], -q[1], -q[2]]))
    return torch.stack(pts)


def calibrate(Rm, C, f, px=1.0, geom=0.25, focal_sd=0.05, extra=None, k1=0.0):
    """realistic camera error: solve pose + focal from noisy HIVE corners. px: corner noise, geom: how far each corner is from nominal (in).
    extra: further field points [M, 3] (perimeter corners). Returns the wrong (R, C, f) the fitter will use."""
    B = len(C)
    X = hive_points()
    if extra is not None:
        X = torch.cat([X, extra])
    X = X[None].expand(B, -1, -1)
    obs, z = project(X + geom * torch.randn(X.shape), Rm, C, f, k1)
    obs = obs + px * torch.randn_like(obs)
    ok = ((obs[..., 0] > 0) & (obs[..., 0] < W) & (obs[..., 1] > 0) & (obs[..., 1] < H)).double()
    s = torch.zeros(B, 7)

    def cam(s):
        return rodrigues(s[:, :3] / 100) @ Rm, C + s[:, 3:6], f * torch.exp(s[:, 6] / 100)

    def res(s):
        q, _ = project(X, *cam(s))
        sig = torch.sqrt(px ** 2 + (geom * f[:, None] / z) ** 2)
        return torch.cat([((q - obs) * (ok / sig)[..., None]).reshape(B, -1), s[:, 6:7] / 100 / focal_sd], 1)
    for _ in range(8):
        r = res(s)
        J = torch.stack([(res(s + 1e-4 * torch.eye(7)[k]) - r) / 1e-4 for k in range(7)], -1)
        s = s - torch.linalg.solve(J.transpose(1, 2) @ J + 1e-9 * torch.eye(7), (J.transpose(1, 2) @ r[..., None]))[..., 0]
    return cam(s), s, torch.linalg.inv(J.transpose(1, 2) @ J + 1e-9 * torch.eye(7))


# ---------- truth ----------

def rnd(B, sd):
    return sd * torch.randn(B)


def shots(B, dist=None, off=None, speed_sd=0.025, angle_sd=0.8, side_sd=0.8, bias=0.0, knuckle=0.03, same_robot=False):
    """truth: Flight's physics with its own drag, lift, mass, plus a random slowly turning side force (holes). dist in from the aim, off deg off straight-on"""
    dist = 38 + 34 * torch.rand(B) if dist is None else torch.full((B,), float(dist))
    off = -50 + 100 * torch.rand(B) if off is None else torch.full((B,), float(off))
    if same_robot:
        dist[:], off[:] = dist[0].clone(), off[0].clone()
    o = torch.deg2rad(off)
    turret = torch.stack([AIM[0] + dist * torch.sin(o), AIM[1] + dist * torch.cos(o), torch.full((B,), 11.6)], -1)
    fl = fg.flight(59.0, 11.6)
    v = torch.tensor([fl.still_speed(float(d)) for d in dist]) * (1 + bias + rnd(B, speed_sd))
    el = 59.0 + rnd(B, angle_sd)
    psi = torch.atan2(AIM[1] - turret[:, 1], AIM[0] - turret[:, 0])
    az = psi + torch.deg2rad(rnd(B, side_sd))
    mass = 20 + 6 * torch.rand(B)
    cd = 0.33 + 0.27 * torch.rand(B)
    cl = -0.2 + 0.5 * torch.rand(B)
    if same_robot:
        mass[:], cd[:], cl[:] = mass[0].clone(), cd[0].clone() * (1 + rnd(B, 0.06)), cl[0].clone() * (1 + rnd(B, 0.15))
    k = k_air(mass)
    e = torch.deg2rad(el)
    v0 = v[:, None] * torch.stack([torch.cos(e) * torch.cos(az), torch.cos(e) * torch.sin(az), torch.sin(e)], -1)
    axis = torch.stack([torch.sin(az), -torch.cos(az), torch.zeros(B)], -1)
    wob = (torch.randn(B, 3) * (knuckle * k)[:, None], (10 * torch.rand(B))[:, None], (2 * PI * torch.rand(B))[:, None])
    spin = ((0.8 * v / R)[:, None], 3.0)
    P, V = fly(turret, v0, (k * cd)[:, None], (k * cl)[:, None], axis, wob, spin)
    cu, ch, ct, cv = crossing(P, V)
    return dict(P=P, V=V, turret=turret, psi=psi, v=v, el=el, az=az, u=cu, h=ch, t=ct, cv=cv, dist=dist, off=off, kd=k * cd, table=torch.tensor([fl.still_speed(float(d)) for d in dist]))


def observe(s, Rm, C, f, px=1.0, readout=0.02, exposure=1 / 120, miss=0.1, outlier=0.03, gap=0, jitter=0.0, k1=0.0, blind_start=0.0, blind_end=0.0, diam_sd=1.5, diam_bias=0.0):
    """30 fps detections. exposure centre is the time of a streak's midpoint; row time added. gap: consecutive frames lost at a random place"""
    B = len(C)
    K = int(1.25 * FPS)
    phase = torch.rand(B, 1) / FPS
    tf = torch.arange(K)[None] / FPS + phase
    t = tf.expand(B, -1)
    for _ in range(4):
        q, z = project(at(s['P'], s['V'], t), Rm, C, f, k1)
        t = tf + readout * (q[..., 1] / H)
    a, _ = project(at(s['P'], s['V'], t - exposure / 2), Rm, C, f, k1)
    b, _ = project(at(s['P'], s['V'], t + exposure / 2), Rm, C, f, k1)
    mid = (a + b) / 2
    end = torch.where(torch.isfinite(s['t']), s['t'], torch.full_like(s['t'], 1.2))[:, None]
    ok = (t > blind_start) & (t < end - blind_end) & (mid[..., 0] > 0) & (mid[..., 0] < W) & (mid[..., 1] > 0) & (mid[..., 1] < H)
    ok &= torch.rand(B, K) > miss
    if gap:
        n = (end * FPS)
        g0 = (torch.rand(B, 1) * (n - gap)).floor()
        idx = torch.arange(K)[None]
        ok &= ~((idx >= g0) & (idx < g0 + gap))
    obs = mid + px * torch.randn_like(mid)
    bad = torch.rand(B, K) < outlier
    obs = torch.where(bad[..., None], mid + 40 * torch.randn_like(mid), obs)
    stamp = tf + jitter * torch.randn_like(tf)
    streak = (b - a).norm(dim=-1) + 1.5 * torch.randn(B, K)
    diam = f[:, None] * 2 * R / z + diam_sd * torch.randn(B, K) + diam_bias
    return dict(obs=obs, ok=ok.double(), stamp=stamp, streak=streak, diam=diam, n=ok.sum(1))


# ---------- fitter ----------
# parameters: 0 speed %, 1 elevation deg, 2 azimuth deg, 3 t0 (10 ms), 4 drag (of nominal), 5 lift (of nominal drag), 6-8 exit x y z (in)
NAMES = ['speed_%', 'elev_deg', 'azim_deg', 't0_10ms', 'drag', 'lift', 'ex', 'ey', 'ez']
PRIOR = torch.tensor([8.0, 3.0, 2.0, 3.0, 0.30, 0.5, 0.75, 0.75, 0.4])
KD0 = k_air(23.0) * 0.46


class Fit:
    def __init__(self, turret, psi, v_guess, o, cam, px=1.0, readout=0.02, free=range(9), prior=None, use_diam=False, use_streak=False, exposure=1 / 120, robust=True, k1=0.0, jitter=0.0, t0=0.0):
        self.turret, self.psi, self.vg, self.o, self.cam, self.px = turret, psi, v_guess, o, cam, px
        self.free = list(free)
        self.prior = PRIOR.clone() if prior is None else prior
        self.diam, self.streak, self.exp, self.robust, self.k1 = use_diam, use_streak, exposure, robust, k1
        self.t = o['stamp'] + readout * (o['obs'][..., 1] / H) - t0
        self.jitter = jitter

    def launch(self, x):
        m = len(x) // len(self.psi)
        v = self.vg.repeat(m) * (1 + x[:, 0] / 100)
        el = torch.deg2rad(59.0 + x[:, 1])
        az = self.psi.repeat(m) + torch.deg2rad(x[:, 2])
        v0 = v[:, None] * torch.stack([torch.cos(el) * torch.cos(az), torch.cos(el) * torch.sin(az), torch.sin(el)], -1)
        axis = torch.stack([torch.sin(az), -torch.cos(az), torch.zeros_like(az)], -1)
        return fly(self.turret.repeat(m, 1) + x[:, 6:9], v0, (KD0 * (1 + x[:, 4]))[:, None], (KD0 * x[:, 5])[:, None], axis)

    def res(self, x):
        P, V = self.launch(x)
        m = len(x) // len(self.psi)
        t = self.t.repeat(m, 1) - x[:, 3:4] / 100
        cam = (self.cam[0].repeat(m, 1, 1), self.cam[1].repeat(m, 1), self.cam[2].repeat(m))
        obs = self.o['obs'].repeat(m, 1, 1)
        q, z = project(at(P, V, t), *cam, self.k1)
        sig = self.px
        if self.jitter:
            q2, _ = project(at(P, V, t + 1e-3), *cam, self.k1)
            sig = torch.sqrt(self.px ** 2 + ((q2 - q).norm(dim=-1, keepdim=True) * 1e3 * self.jitter) ** 2 / 2)
        r = [((q - obs) / sig)]
        if self.diam:
            r.append(((cam[2][:, None] * 2 * R / z - self.o['diam'].repeat(m, 1)) / 1.5)[..., None])
        if self.streak:
            a, _ = project(at(P, V, t - self.exp / 2), *cam)
            b, _ = project(at(P, V, t + self.exp / 2), *cam)
            r.append((((b - a).norm(dim=-1) - self.o['streak'].repeat(m, 1)) / 1.5)[..., None])
        return torch.cat(r, -1)

    def solve(self, iters=12):
        B, F = len(self.psi), self.free
        x = torch.zeros(B, 9)
        E = torch.eye(9)[F]
        step = 1e-4
        lam = 1 / self.prior[F] ** 2
        for it in range(iters):
            r = self.res(x)
            J = ((self.res((x[None] + step * E[:, None]).reshape(-1, 9)).reshape((len(F),) + r.shape) - r) / step).movedim(0, -1)
            d2 = (r[..., :2] ** 2).sum(-1)
            c = 9.0 if it > 4 else 400.0 / 4 ** it + 9.0
            w = self.o['ok'] * (1 / (1 + d2 / c) if self.robust else 1.0)
            Jw = J * w[..., None, None]
            A = torch.einsum('bkci,bkcj->bij', Jw, J) + torch.diag(lam)
            g = torch.einsum('bkci,bkc->bi', Jw, r) + lam * x[:, F]
            dx = -torch.linalg.solve(A, g[..., None])[..., 0]
            n = (dx / self.prior[F]).norm(dim=-1, keepdim=True)
            dx = dx * (3 / n.clamp_min(3))
            x = x.clone()
            x[:, F] += dx
        self.x, self.cov = x, torch.linalg.inv(A)
        d2 = (self.res(x)[..., :2] ** 2).sum(-1)
        self.inlier = self.o['ok'] * (d2 < 16).double()
        self.rms = torch.sqrt((d2 * self.inlier).sum(1) / (2 * self.inlier.sum(1)).clamp_min(1)) * self.px
        self._cross()
        return self

    def _cross(self):
        F = self.free
        f = lambda x: torch.stack(crossing(*self.launch(x))[:3], -1)
        y = f(self.x)
        E = torch.eye(9)[F]
        J = ((f((self.x[None] + 1e-3 * E[:, None]).reshape(-1, 9)).reshape((len(F),) + y.shape) - y) / 1e-3).movedim(0, -1)
        self.u, self.h, self.tc = y.unbind(-1)
        self.J_cross = J
        self.uh_cov = J[:, :2] @ self.cov @ J[:, :2].transpose(1, 2)
        self.v = self.vg * (1 + self.x[:, 0] / 100)
        self.el = 59.0 + self.x[:, 1]
        self.az = self.psi + torch.deg2rad(self.x[:, 2])


def q(x, p):
    x = x[torch.isfinite(x)]
    return float(torch.quantile(x, p)) if len(x) else float('nan')


def report(name, s, F, extra=''):
    dv, da, ds = 100 * (F.v / s['v'] - 1), F.el - s['el'], torch.rad2deg(F.az - s['az'])
    du, dh = F.u - s['u'], F.h - s['h']
    m = torch.isfinite(s['u']) & torch.isfinite(s['t']) & torch.isfinite(F.tc)
    e = torch.sqrt(du ** 2 + dh ** 2)[m]
    d, dhat = edge_distance(s['u'], s['h']), edge_distance(F.u, F.h)
    cls = lambda d: (d > R).long() + (d > -R).long()          # 2 clean in, 1 touches the rim, 0 clean miss
    acc3 = (cls(d) == cls(dhat))[m].double().mean()
    io = ((d > 0) == (dhat > 0))[m].double().mean()
    wrong = ((cls(d) - cls(dhat)).abs() == 2)[m].double().mean()
    near = m & (d.abs() < R)
    ion = ((d > 0) == (dhat > 0))[near].double().mean()
    z = (dh / torch.sqrt(F.uh_cov[:, 1, 1]))[m]
    zu = (du / torch.sqrt(F.uh_cov[:, 0, 0]))[m]
    print('%-34s v %.2f/%.2f%%  el %.2f/%.2f  az %.2f  u %.2f/%.2f in  h %.2f/%.2f in  time %.1f ms  center in/out %.1f%%  3-class %.1f%%  in<->miss %.2f%%  z68 u %.2f h %.2f  rms %.2f  truth in %.0f%% rim %.0f%%, rim balls right side %.0f%% %s' % (
        name, q(dv.abs(), .5), q(dv.abs(), .9), q(da.abs(), .5), q(da.abs(), .9), q(ds.abs(), .5), q(du[m].abs(), .5), q(du[m].abs(), .9), q(dh[m].abs(), .5), q(dh[m].abs(), .9),
        1000 * q((F.tc - s['t'] + F.x[:, 3] / 100)[m].abs(), .5), 100 * io, 100 * acc3, 100 * wrong, q(zu.abs(), .68), q(z.abs(), .68), q(F.rms, .5), 100 * (d > 0)[m].double().mean(), 100 * near[m].double().mean(), 100 * ion, extra), flush=True)
    return dict(v=q(dv.abs(), .5), u=q(du[m].abs(), .5), h=q(dh[m].abs(), .5), u90=q(du[m].abs(), .9), h90=q(dh[m].abs(), .9))


def camera(B, pos, target=(59.25, 100.0, 45.0), f=1400.0):
    C = torch.tensor([float(x) for x in pos]).expand(B, 3).clone()
    T = torch.tensor([float(x) for x in target]).expand(B, 3)
    return look_at(C, T), C, torch.full((B,), float(f))
