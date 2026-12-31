"""check the integrator against tools/field_geometry.Flight, then the main error table"""
import time

from traj import *

torch.manual_seed(1)

# integrator == Flight
fl = fg.flight(59.0, 11.6)
k = k_air(20.0)
for d, off in ((45, 0), (60, 30)):
    o = math.radians(off)
    tx, ty = float(AIM[0]) + d * math.sin(o), float(AIM[1]) + d * math.cos(o)
    v = fl.still_speed(d)
    psi = math.atan2(float(AIM[1]) - ty, float(AIM[0]) - tx)
    p = fl.to_plane(v, psi, (tx, ty), CELL.bottom, CELL.n)
    e = math.radians(59)
    v0 = torch.tensor([[v * math.cos(e) * math.cos(psi), v * math.cos(e) * math.sin(psi), v * math.sin(e)]])
    P, V = fly(torch.tensor([[tx, ty, 11.6]]), v0, torch.tensor([[k * fl.drag_k / k]]), torch.tensor([[fl.lift_k]]), torch.tensor([[math.sin(psi), -math.cos(psi), 0.0]]), None, (torch.tensor([[fl.spin_ratio * v / R]]), 3.0))
    c = crossing(P, V)
    print('Flight check d %d off %d: speed %.1f, Flight (u, h) %.3f %.3f, here %.3f %.3f, t %.3f' % (d, off, v, *CELL.local(p)[:2], c[0], c[1], c[2]))

B = 1000
SIDE = (-15, 105, 45)


def run(name, pos=SIDE, fit={}, ob={}, cal=dict(px=1.0, geom=0.25), sh={}, robot=(0.5, 0.5, 0.2), f=1400.0, px=1.0):
    s = shots(B, **sh)
    true = camera(B, pos, f=f)
    k1 = ob.get('k1', 0.0)
    cam = true if cal is None else calibrate(*true, k1=k1, **cal)[0]
    o = observe(s, *true, px=px, **ob)
    where = s['turret'] + torch.randn(B, 3) * torch.tensor(robot)
    psi = s['psi'] + torch.deg2rad(rnd(B, 0.7))
    vg = s['table'] * (1 + rnd(B, 0.05))
    t = time.time()
    F = Fit(where, psi, vg, o, cam, px=px, **fit).solve()
    return report(name, s, F, 'frames %.0f  %.2f ms/ball' % (o['n'].double().median(), 1000 * (time.time() - t) / B))


if __name__ == '__main__':
    part = sys.argv[1] if len(sys.argv) > 1 else 'all'
    if part in ('all', '1'):
        print('--- side camera (-15, 105, 45), median/90%. Default: 1 px, pose from the HIVE (1 px corners, 0.25 in corner error), robot xy 0.5 in, 10% missed, 3% outliers')
        run('default')
        run('perfect camera pose', cal=None)
        run('perfect pose, robot exact', cal=None, robot=(0, 0, 0))
        for px in (0.5, 2.0, 3.0):
            run('%.1f px' % px, px=px)
        run('HIVE corners 0.5 in off nominal', cal=dict(px=1.0, geom=0.5))
        run('HIVE corners 1.0 in, 2 px', cal=dict(px=2.0, geom=1.0))
        run('robot pose 1.5 in off', robot=(1.5, 1.5, 0.3))
        run('robot 1.5 in off, exit prior 2 in', robot=(1.5, 1.5, 0.3), fit=dict(prior=torch.tensor([8.0, 3.0, 2.0, 3.0, 0.30, 0.5, 2.0, 2.0, 0.6])))
        print('--- what must be modelled')
        run('fit: rolling shutter ignored', fit=dict(readout=0.0))
        run('30 ms readout, modelled', ob=dict(readout=0.03), fit=dict(readout=0.03))
        run('30 ms readout, thought 20', ob=dict(readout=0.03))
        run('lens k1 -0.05 ignored', ob=dict(k1=-0.05))
        run('lens k1 -0.15 ignored', ob=dict(k1=-0.15))
        run('stamp jitter 2 ms, modelled', ob=dict(jitter=0.002), fit=dict(jitter=0.002))
        run('stamp jitter 8 ms, modelled', ob=dict(jitter=0.008), fit=dict(jitter=0.008))
        run('stamp jitter 8 ms, not modelled', ob=dict(jitter=0.008))
        run('exposure 1/30', ob=dict(exposure=1 / 30))
        run('no robust loss', fit=dict(robust=False))
        print('--- parameter sets (index: 0 v 1 el 2 az 3 t0 4 drag 5 lift 6-8 exit)')
        run('v el az t0', fit=dict(free=[0, 1, 2, 3]))
        run('v el az t0 drag', fit=dict(free=[0, 1, 2, 3, 4]))
        run('v el az t0 exit', fit=dict(free=[0, 1, 2, 3, 6, 7, 8]))
        run('v el az t0 drag exit', fit=dict(free=[0, 1, 2, 3, 4, 6, 7, 8]))
        run('all 9')
        run('all 9, priors x4', fit=dict(prior=PRIOR * 4))
    if part in ('all', '2'):
        run('default')
        run('all 9, priors x4', fit=dict(prior=PRIOR * 4))
        print('--- extra cues')
        run('+ diameter 1.5 px', fit=dict(use_diam=True))
        run('+ diameter, 1.5 px biased', fit=dict(use_diam=True), ob=dict(diam_bias=1.5))
        run('+ streak length 1/60', ob=dict(exposure=1 / 60), fit=dict(use_streak=True, exposure=1 / 60))
        print('--- lost frames')
        run('30% missed', ob=dict(miss=0.3))
        run('60% missed', ob=dict(miss=0.6))
        run('gap of 6 frames', ob=dict(gap=6))
        run('first 0.25 s unseen', ob=dict(blind_start=0.25))
        run('last 0.10 s unseen', ob=dict(blind_end=0.10))
        run('last 0.20 s unseen', ob=dict(blind_end=0.20))
        run('last 0.30 s unseen', ob=dict(blind_end=0.30))
