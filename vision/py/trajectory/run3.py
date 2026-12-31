"""1) hard in/out test: half the balls miss. 2) joint fit of a whole session: 4 spots x 10 balls share drag, lift, exit height, row time and camera pose; each spot
its robot pose + turret aim; each ball its speed, angle, side angle, time and small drag/lift differences. Against fitting every ball alone."""
from traj import *

torch.manual_seed(5)


def cat(ds):
    return {k: torch.cat([d[k] for d in ds]) for k in ds[0]}


def hard(name, pos, **ob):
    B = 1200
    s = shots(B, speed_sd=0.09, side_sd=3.0)
    true = camera(B, pos)
    cam = calibrate(*true)[0]
    o = observe(s, *true, **ob)
    F = Fit(s['turret'] + torch.randn(B, 3) * torch.tensor([0.5, 0.5, 0.2]), s['psi'] + torch.deg2rad(rnd(B, 0.7)), s['table'] * (1 + rnd(B, 0.05)), o, cam,
            prior=torch.tensor([12.0, 3.0, 4.0, 3.0, 0.30, 0.5, 0.75, 0.75, 0.4])).solve()
    report(name, s, F)
    # calibrated probability of the center being inside, by sampling the fitted (u, h) covariance
    m = torch.isfinite(s['t']) & torch.isfinite(F.tc)
    L = torch.linalg.cholesky(F.uh_cov[m] + 1e-6 * torch.eye(2))
    e = torch.randn(400, int(m.sum()), 2) @ torch.eye(2)
    pts = torch.stack([F.u[m], F.h[m]], -1) + (L @ e[..., None])[..., 0]
    p = (edge_distance(pts[..., 0], pts[..., 1]) > 0).double().mean(0)
    t = (edge_distance(s['u'], s['h'])[m] > 0).double()
    out = []
    for a, b in ((0, .05), (.05, .3), (.3, .7), (.7, .95), (.95, 1.01)):
        k = (p >= a) & (p < b)
        out.append('%.2f-%.2f: %d balls, %.0f%% in' % (a, b, k.sum(), 100 * t[k].mean() if k.any() else 0))
    sure = (p < .05) | (p >= .95)
    print('    said p(in) -> really in: ' + '; '.join(out) + '. Sure on %.0f%%, right on %.2f%% of those' % (100 * sure.double().mean(), 100 * ((p > .5) == (t > .5))[sure].double().mean()))


def session(joint_sets, sess, spots=4, per=10, pos=(-15, 105, 45)):
    parts = [shots(per, dist=38 + 34 * torch.rand(1), off=-40 + 80 * torch.rand(1), same_robot=True) for _ in range(spots)]
    return parts


def make(spots=4, per=10, pos=(-15, 105, 45), geom=0.25, ro=0.02):
    st = torch.random.get_rng_state()
    big = shots(spots * per, same_robot=True)       # one ball type for the session
    kd, cl = big['kd'], None
    parts = []
    mass, cd, clv = 20 + 6 * torch.rand(1), 0.33 + 0.27 * torch.rand(1), -0.2 + 0.5 * torch.rand(1)
    fl = fg.flight(59.0, 11.6)
    for i in range(spots):
        d, off = 38 + 34 * (i + torch.rand(1)) / spots, -40 + 80 * torch.rand(1)
        o = torch.deg2rad(off)
        tur = torch.cat([AIM[0] + d * torch.sin(o), AIM[1] + d * torch.cos(o), torch.tensor([11.6])])[None].expand(per, 3)
        tab = torch.full((per,), fl.still_speed(float(d)))
        v = tab * (1 + rnd(1, 0.03) + rnd(per, 0.025))
        el = 59 + SESSION_EL + rnd(per, 0.8)
        psi = torch.atan2(AIM[1] - tur[:, 1], AIM[0] - tur[:, 0])
        az = psi + torch.deg2rad(rnd(1, 0.5) + rnd(per, 0.8))
        e = torch.deg2rad(el)
        v0 = v[:, None] * torch.stack([torch.cos(e) * torch.cos(az), torch.cos(e) * torch.sin(az), torch.sin(e)], -1)
        axis = torch.stack([torch.sin(az), -torch.cos(az), torch.zeros(per)], -1)
        k = k_air(mass)
        kdb, klb = k * cd * (1 + rnd(per, 0.05)), k * clv * (1 + rnd(per, 0.12))
        wob = (torch.randn(per, 3) * 0.03 * k, (10 * torch.rand(per))[:, None], (2 * PI * torch.rand(per))[:, None])
        P, V = fly(tur, v0, kdb[:, None], klb[:, None], axis, wob, ((0.8 * v / R)[:, None], 3.0))
        cu, ch, ct, cv = crossing(P, V)
        parts.append(dict(P=P, V=V, turret=tur, psi=psi, v=v, el=el, az=az, u=cu, h=ch, t=ct, table=tab, kd=kdb, kl=klb))
    return cat(parts)


class Joint:
    """local parameters per ball: 9 of Fit + 7 camera + row time (ms); global = per ball [v el az t0 drag lift] + spot [x y aim] + session [drag lift z cam7 row]"""

    def __init__(self, F, spot, cam_info, cam_on=True, ro_on=True):
        self.F, self.spot, B, S = F, spot, len(spot), int(spot.max()) + 1
        self.B, self.S = B, S
        self.n = 6 * B + 3 * S + 11
        M = torch.zeros(B, 17, self.n)
        b = torch.arange(B)
        g = 6 * B + 3 * S
        for j in range(6):
            M[b, j, 6 * b + j] = 1
        M[b, 6, 6 * B + 3 * spot] = 1
        M[b, 7, 6 * B + 3 * spot + 1] = 1
        M[b, 2, 6 * B + 3 * spot + 2] = 1
        M[b, 4, g], M[b, 5, g + 1], M[b, 8, g + 2] = 1, 1, 1
        for j in range(8):
            M[b, 9 + j, g + 3 + j] = 1
        self.M = M
        L = torch.zeros(self.n, self.n)
        sd = torch.tensor([8.0, 2.5, 1.0, 3.0, 0.06, 0.08]).repeat(B)
        sd = torch.cat([sd, torch.tensor([0.75, 0.75, 0.7]).repeat(S), torch.tensor([0.35, 0.5, 0.35])])
        L[:g + 3, :g + 3] = torch.diag(1 / sd ** 2)
        L[g + 3:g + 10, g + 3:g + 10] = cam_info if cam_on else 1e8 * torch.eye(7)
        L[-1, -1] = 1 / 5.0 ** 2 if ro_on else 1e8
        self.L = L

    def res(self, y):
        F, m = self.F, len(y) // self.B
        s = y[:, 9:16]
        keep_cam, keep_t = F.cam, F.t
        cam = (rodrigues(s[:, :3] / 100) @ keep_cam[0].repeat(m, 1, 1), keep_cam[1].repeat(m, 1) + s[:, 3:6], keep_cam[2].repeat(m) * torch.exp(s[:, 6] / 100))
        P, V = F.launch(y[:, :9])
        obs = F.o['obs'].repeat(m, 1, 1)
        t = keep_t.repeat(m, 1) - y[:, 3:4] / 100 + y[:, 16:17] / 1000 * obs[..., 1] / H
        qq, _ = project(at(P, V, t), *cam)
        return (qq - obs) / F.px

    def solve(self, iters=8):
        F = self.F
        g = torch.zeros(self.n)
        x0 = F.x
        for j in range(6):
            g[6 * torch.arange(self.B) + j] = x0[:, j] if j < 4 else 0
        gg = 6 * self.B + 3 * self.S
        g[gg], g[gg + 1] = x0[:, 4].mean(), x0[:, 5].mean()
        E = torch.eye(17)
        for it in range(iters):
            y = torch.einsum('bij,j->bi', self.M, g)
            r = self.res(y)
            J = ((self.res((y[None] + 1e-4 * E[:, None]).reshape(-1, 17)).reshape((17,) + r.shape) - r) / 1e-4).movedim(0, -1)
            w = F.o['ok'] / (1 + (r ** 2).sum(-1) / 9)
            Jw = J * w[..., None, None]
            A = torch.einsum('bkci,bkcj->bij', Jw, J)
            c = torch.einsum('bkci,bkc->bi', Jw, r)
            AA = torch.einsum('bim,bij,bjn->mn', self.M, A, self.M) + self.L
            gr = torch.einsum('bim,bi->m', self.M, c) + self.L @ g
            g = g - torch.linalg.solve(AA, gr)
        y = torch.einsum('bij,j->bi', self.M, g)
        self.y, self.g = y, g
        cov = torch.linalg.inv(AA)
        F.x = y[:, :9]
        F.cov = torch.einsum('bim,mn,bjn->bij', self.M, cov, self.M)[:, :9, :9]
        F._cross()
        return F


if __name__ == '__main__':
    print('--- hard set: speed spread 9%, side 3 deg')
    hard('side camera', (-15, 105, 45))
    hard('45 deg camera', (-18.5, 177.8, 45))
    hard('side, 30% missed, last 0.1 s unseen', (-15, 105, 45), miss=0.3, blind_end=0.1)
    print('--- sessions of 4 spots x 10 balls: every ball alone / joint')
    for pos, nm in (((-15, 105, 45), 'side'), ((-18.5, 177.8, 45), '45 deg')):
        alone, joint, truth, ros, kds = [], [], [], [], []
        for k in range(16):
            SESSION_EL = rnd(1, 1.0)
            s = make()
            B = len(s['v'])
            ro = 0.020 + float(rnd(1, 0.004))
            true = camera(B, pos)
            one = tuple(a[:1] for a in true)
            cam, _, cov = calibrate(*one)
            cam = tuple(a.expand((B,) + a.shape[1:]).clone() for a in cam)
            o = observe(s, *true, readout=ro)
            spot = torch.arange(4).repeat_interleave(10)
            where = s['turret'] + (torch.randn(4, 3) * torch.tensor([0.5, 0.5, 0.0]))[spot] + torch.tensor([0, 0, 1.0]) * rnd(1, 0.2)
            psi = s['psi'] + torch.deg2rad(rnd(4, 0.5))[spot]
            F = Fit(where, psi, s['table'] * (1 + rnd(1, 0.04)), o, cam).solve()
            alone.append((F.v, F.el, F.az, F.u, F.h, F.tc, F.x, F.uh_cov, F.rms))
            Joint(F, spot, torch.linalg.inv(cov[0])).solve()
            joint.append((F.v, F.el, F.az, F.u, F.h, F.tc, F.x, F.uh_cov, F.rms))
            truth.append(s)
            ros.append(0)
        T = cat(truth)

        class Out:
            pass
        for nm2, lst in (('alone', alone), ('joint', joint)):
            F = Out()
            F.v, F.el, F.az, F.u, F.h, F.tc, F.x, F.uh_cov, F.rms = (torch.cat([a[i] for a in lst]) for i in range(9))
            report('%s, %s' % (nm, nm2), T, F)
            sp = (F.v / T['v'] - 1).reshape(-1, 10).mean(1) * 100
            hh = (F.h - T['h']).reshape(-1, 10).mean(1)
            el = (F.el - T['el']).reshape(-1, 40).mean(1)
            print('    error of a spot\'s mean: speed rms %.2f%%, height rms %.2f in; session launch angle rms %.2f deg' % (sp.pow(2).mean().sqrt(), hh.pow(2).mean().sqrt(), el.pow(2).mean().sqrt()))
