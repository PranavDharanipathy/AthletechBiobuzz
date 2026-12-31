"""why the joint fit's launch speed is worse than fitting alone: switch each unknown off in turn"""
import run3
from run3 import *

torch.manual_seed(11)
SETS = []
for k in range(12):
    run3.SESSION_EL = rnd(1, 1.0)
    s = make()
    B = len(s['v'])
    ro = 0.020 + float(rnd(1, 0.004))
    true = camera(B, (-15, 105, 45))
    cam, _, cov = calibrate(*tuple(a[:1] for a in true))
    cam = tuple(a.expand((B,) + a.shape[1:]).clone() for a in cam)
    spot = torch.arange(4).repeat_interleave(10)
    where = s['turret'] + (torch.randn(4, 3) * torch.tensor([0.5, 0.5, 0.0]))[spot] + torch.tensor([0, 0, 1.0]) * rnd(1, 0.2)
    psi = s['psi'] + torch.deg2rad(rnd(4, 0.5))[spot]
    st = torch.random.get_rng_state()
    obs = {}
    for name, r in (('real', ro), ('exact', 0.020)):
        torch.random.set_rng_state(st)
        obs[name] = observe(s, *true, readout=r)
    SETS.append((s, true, cam, cov, spot, where, psi, obs, ro, s['table'] * (1 + rnd(1, 0.04))))


def go(name, joint=True, ro='real', cam_on=True, ro_on=True, exact_cam=False, aero=None):
    ev, eh, rows = [], [], []
    for s, true, cam, cov, spot, where, psi, obs, r, vg in SETS:
        F = Fit(where, psi, vg, obs[ro], true if exact_cam else cam).solve()
        if joint:
            j = Joint(F, spot, torch.linalg.inv(cov[0]), cam_on, ro_on)
            if aero:
                g = 6 * j.B + 3 * j.S
                j.L[g, g], j.L[g + 1, g + 1] = 1 / aero[0] ** 2, 1 / aero[1] ** 2
            j.solve()
            g = 6 * j.B + 3 * j.S
            rows.append([float(100 * (F.v / s['v'] - 1).mean()), float(j.g[g] - (s['kd'].mean() / KD0 - 1)), float(j.g[g + 1]), float(j.g[-1]), 1000 * (r - 0.020)])
        ev.append(100 * (F.v / s['v'] - 1))
        eh.append(F.h - s['h'])
    e = torch.stack(ev)
    h = torch.stack(eh)
    print('%-44s speed: session bias rms %.2f%%, ball to ball %.2f%%; height median %.2f in' % (name, e.mean(1).pow(2).mean().sqrt(), (e - e.mean(1, keepdim=True)).pow(2).mean().sqrt(), h.abs().median()))
    return rows


go('alone', joint=False)
go('alone, row time exact', joint=False, ro='exact')
rows = go('joint, all free')
print('   per session: speed bias %, drag error, lift, row time found, row time true (ms)')
for r in rows:
    print('   ' + '  '.join('%6.2f' % v for v in r))
go('joint, row time held at 20 (true 20 +- 4)', ro_on=False)
go('joint, row time held and exact', ro='exact', ro_on=False)
go('joint, camera held', cam_on=False)
go('joint, camera exact and held', cam_on=False, exact_cam=True)
go('joint, all exact', cam_on=False, exact_cam=True, ro='exact', ro_on=False)
go('joint, tight drag/lift prior .15/.2', aero=(0.15, 0.2))
