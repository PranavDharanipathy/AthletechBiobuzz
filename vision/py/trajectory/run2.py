"""camera placement: angle round the HIVE's front, distance, height, lens. Straight-on shots (off 0 +- 15). Pose always from that camera's own view of the HIVE."""
from traj import *

torch.manual_seed(2)
B = 300
MID = (59.25, 100.0, 45.0)
print('azimuth 0 = behind the robot looking at the opening, 90 = side-on to the shot, 180 = behind the HIVE')
print('%5s %5s %5s %6s | %6s %6s %6s %6s | %6s %6s | %s' % ('az', 'dist', 'high', 'f px', 'v % md', 'h md', 'h 90', 'u md', 'u 90', 'in/out', 'pose err in / deg, frames seen'))


def one(az, dist, high, f=1400.0):
    a = math.radians(az)
    pos = (MID[0] - dist * math.sin(a), MID[1] + dist * math.cos(a), high)
    s = shots(B)
    s = shots(B, off=0) if B else s
    true = camera(B, pos, MID, f)
    cam, _, _ = calibrate(*true, px=1.0, geom=0.25)
    o = observe(s, *true)
    F = Fit(s['turret'] + torch.randn(B, 3) * torch.tensor([0.5, 0.5, 0.2]), s['psi'] + torch.deg2rad(rnd(B, 0.7)), s['table'] * (1 + rnd(B, 0.05)), o, cam).solve(9)
    m = torch.isfinite(s['t']) & torch.isfinite(F.tc)
    dv, du, dh = 100 * (F.v / s['v'] - 1).abs(), (F.u - s['u']).abs()[m], (F.h - s['h']).abs()[m]
    d, e = edge_distance(s['u'], s['h'])[m], edge_distance(F.u, F.h)[m]
    dc = (cam[1] - true[1]).norm(dim=-1)
    rel = cam[0] @ true[0].transpose(1, 2)
    ang = torch.rad2deg(torch.arccos(((rel.diagonal(dim1=1, dim2=2).sum(-1) - 1) / 2).clamp(-1, 1)))
    print('%5.0f %5.0f %5.0f %6.0f | %6.2f %6.2f %6.2f %6.2f | %6.2f %5.1f%% | %.1f in %.2f deg, %.0f' % (
        az, dist, high, f, q(dv, .5), q(dh, .5), q(dh, .9), q(du, .5), q(du, .9), 100 * ((d > 0) == (e > 0)).double().mean(), q(dc, .5), q(ang, .5), o['n'].double().median()), flush=True)


for az in (0, 15, 30, 45, 60, 75, 90, 110, 135, 180):
    one(az, 110, 45)
print()
for az in (30, 60, 90):
    for dist in (70, 160, 220):
        one(az, dist, 45)
print()
for az in (30, 60, 90):
    for high in (12, 28, 80):
        one(az, 110, high)
print()
for f in (1000, 1800):
    for az in (30, 60, 90):
        one(az, 110, 45, f)
