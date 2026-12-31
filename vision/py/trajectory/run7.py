"""the number the tuner needs: which WHEEL speed hits the aim point at distances nobody shot from. Wheel speeds are known (2 encoders, 0.5% noise a ball).
Session of 4 spots x n balls; launch speed = gain x wheel speed. Predict the wheel speed at 42..72 in from the fitted gain, angle, drag, lift, exit height."""
import run3
from run3 import *

torch.manual_seed(21)
DS = torch.arange(42.0, 73.0, 5.0)
VG = torch.linspace(190, 300, 45)


def needed(el, kd, kl, z):
    """launch speed that crosses at the aim height, straight on, at each distance"""
    n, m = len(DS), len(VG)
    d = DS.repeat_interleave(m)
    v = VG.repeat(n)
    e = math.radians(el)
    B = n * m
    p0 = torch.stack([torch.full((B,), float(AIM[0])), AIM[1] + d, torch.full((B,), z)], -1)
    v0 = torch.stack([torch.zeros(B), -v * math.cos(e), v * math.sin(e)], -1)
    ax = torch.tensor([-1.0, 0.0, 0.0]).expand(B, 3)
    P, V = fly(p0, v0, torch.full((B, 1), kd), torch.full((B, 1), kl), ax)
    _, h, t, _ = crossing(P, V)
    h = torch.where(torch.isfinite(t), h, torch.full_like(h, -99)).reshape(n, m)
    out = []
    for i in range(n):
        k = int((h[i] >= 7.61).to(torch.int64).argmax())
        if k == 0 or h[i, k - 1] < -50:
            out.append(float('nan'))
            continue
        out.append(float(VG[k - 1] + (7.61 - h[i, k - 1]) / (h[i, k] - h[i, k - 1]) * (VG[k] - VG[k - 1])))
    return torch.tensor(out)


def study(per, sessions=14, iters=8, pos=(-15, 105, 45), geom=0.25, tight=False, px=1.0):
    ea, ej, zs, sv = [], [], [], []
    for k in range(sessions):
        run3.SESSION_EL = rnd(1, 1.0)
        s = make(4, per)
        B = len(s['v'])
        wheel = s['v'] / 0.5 * (1 + rnd(B, 0.005))            # the launch speed really follows the wheel; what's left is grip spread
        ro = 0.020 + float(rnd(1, 0.002))
        true = camera(B, pos)
        cam, _, cov = calibrate(*tuple(a[:1] for a in true), geom=geom, px=px)
        cam = tuple(a.expand((B,) + a.shape[1:]).clone() for a in cam)
        spot = torch.arange(4).repeat_interleave(per)
        where = s['turret'] + (torch.randn(4, 3) * torch.tensor([0.5, 0.5, 0.0]))[spot] + torch.tensor([0, 0, 1.0]) * rnd(1, 0.2)
        psi = s['psi'] + torch.deg2rad(rnd(4, 0.5))[spot]
        o = observe(s, *true, readout=ro, px=px)
        # truth's session means (mean over its own balls)
        kd_t = float(s['kd'].mean())
        F = Fit(where, psi, s['table'] * (1 + rnd(1, 0.04)), o, cam, px=px).solve()
        res = {}
        res['alone'] = (float((F.v / wheel).median()), float(F.el.median()), KD0 * (1 + float(F.x[:, 4].median())), KD0 * float(F.x[:, 5].median()), float(where[0, 2] + F.x[:, 8].median()))
        j = Joint(F, spot, torch.linalg.inv(cov[0]))
        if tight:
            g = 6 * j.B + 3 * j.S
            j.L[g, g], j.L[g + 1, g + 1] = 1 / 0.18 ** 2, 1 / 0.31 ** 2
        j.solve(iters)
        g = 6 * j.B + 3 * j.S
        res['joint'] = (float((F.v / wheel).median()), float(F.el.mean()), KD0 * (1 + float(j.g[g])), KD0 * float(j.g[g + 1]), float(where[0, 2] + j.g[g + 2]))
        sv.append(float(100 * (F.v / s['v'] - 1).mean()))
        tr = needed(float(s['el'].mean()), kd_t, float(s['kl'].mean()) * 0.94, 11.6) / 0.5
        for name, lst in (('alone', ea), ('joint', ej)):
            gain, el, kd, kl, z = res[name]
            lst.append(100 * (needed(el, kd, kl, z) / gain / tr - 1))
    A, J = torch.stack(ea), torch.stack(ej)
    f = lambda x: ' '.join('%5.2f' % math.sqrt(float(torch.nanmean(x[:, i] ** 2))) for i in range(x.shape[1]))
    print('%2d balls x 4 spots, %d iterations%s%s: launch speed bias rms %.2f%%' % (per, iters, ', drag prior 18%' if tight else '', ', HIVE %.2f in' % geom if geom != 0.25 else '', math.sqrt(sum(v * v for v in sv) / len(sv))))
    print('   distance               ' + ' '.join('%5.0f' % d for d in DS))
    print('   wheel speed error %% rms, every ball alone: %s\n   wheel speed error %% rms, joint fit:        %s' % (f(A), f(J)), flush=True)


print('window is about -5.5%..+4.5% wide; 1% = 15 wheel ticks/s')
study(10)
study(10, iters=25)
study(10, tight=True)
study(4, tight=True)
study(20, tight=True, sessions=8)
study(10, tight=True, geom=1.0)
study(10, tight=True, pos=(-18.5, 177.8, 45))
