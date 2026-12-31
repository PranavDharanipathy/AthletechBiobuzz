"""4 balls close together: which detection is whose. Soft assignment (JPDA-like weights) + the same Gauss-Newton, started from the robot's launch times.
Detections: every ball seen or missed, false ones near the path, nobody says which is which."""
import itertools

from traj import *

torch.manual_seed(7)
NB = 4


def burst(Gn, gap, miss, clutter, px, common_sd, each_sd, pos, wide=False, speed_sd=0.025, exact=False):
    """returns detections [G, K, D, 2] with owner id, frame stamps, launch-time guesses"""
    B = Gn * NB
    s = shots(B, speed_sd=speed_sd)
    # one robot per burst: rebuild with the first ball's spot
    d, off = s['dist'][::NB], s['off'][::NB]
    parts = [shots(NB, dist=float(d[i]), off=float(off[i]), speed_sd=speed_sd) for i in range(Gn)]
    s = {k: torch.cat([p[k] for p in parts]) for k in parts[0]}
    lo, hi = gap
    launch = torch.cumsum(torch.cat([torch.zeros(Gn, 1), lo + (hi - lo) * torch.rand(Gn, NB - 1)], 1), 1) + 0.1
    true = camera(Gn, pos)
    cam = calibrate(*true)[0]
    camB = tuple(a.repeat_interleave(NB, 0) for a in true)
    K = int((0.1 + hi * 3 + 0.9) * FPS)
    tf = torch.arange(K)[None] / FPS + torch.rand(Gn, 1) / FPS
    tfb = tf.repeat_interleave(NB, 0)
    L = launch.reshape(-1, 1)
    t = tfb - L
    for _ in range(4):
        qq, z = project(at(s['P'], s['V'], t), *camB)
        t = tfb - L + 0.02 * qq[..., 1] / H
    end = torch.nan_to_num(s['t'], nan=1.2)[:, None]
    ok = (t > 0) & (t < end) & (torch.rand_like(t) > miss) & (qq[..., 0] > 0) & (qq[..., 0] < W) & (qq[..., 1] > 0) & (qq[..., 1] < H)
    det = (qq + px * torch.randn_like(qq)).reshape(Gn, NB, K, 2).transpose(1, 2)
    okd = ok.reshape(Gn, NB, K).transpose(1, 2)
    C = 4
    center = torch.nan_to_num(qq.reshape(Gn, -1, 2)).clamp(0, 1920)
    lo2, hi2 = center.min(1).values, center.max(1).values
    fake = lo2[:, None, None] + (hi2 - lo2)[:, None, None] * torch.rand(Gn, K, C, 2)
    okf = torch.rand(Gn, K, C) < clutter / C
    guess = launch + common_sd * torch.randn(Gn, 1) + each_sd * torch.randn(Gn, NB)
    return s, cam, tf, torch.cat([det, fake], 2), torch.cat([okd, okf], 2), launch, guess


def track(s, cam, tf, det, ok, guess, px, iters=16, t0_sd=0.04, vg_err=0.05):
    Gn, K, D = ok.shape
    where = s['turret'] + (torch.randn(Gn, 3) * torch.tensor([0.5, 0.5, 0.2])).repeat_interleave(NB, 0)
    psi = s['psi'] + torch.deg2rad(rnd(Gn, 0.7)).repeat_interleave(NB, 0)
    vg = s['table'] * (1 + rnd(Gn, vg_err).repeat_interleave(NB, 0))
    camB = tuple(a.repeat_interleave(NB, 0) for a in cam)
    stamp = tf.repeat_interleave(NB, 0) - guess.reshape(-1, 1)
    o = dict(stamp=stamp, obs=torch.zeros(Gn * NB, K, 2), ok=torch.ones(Gn * NB, K))
    prior = PRIOR.clone()
    prior[3] = 100 * t0_sd
    F = Fit(where, psi, vg, o, camB, px=1.0, prior=prior)
    x = torch.zeros(Gn * NB, 9)
    E = torch.eye(9)
    lam = torch.diag(1 / prior ** 2)
    cov = torch.diag(prior ** 2).expand(Gn * NB, 9, 9)
    det_b = det.repeat_interleave(NB, 0)
    okb = ok.repeat_interleave(NB, 0)

    def pred(x):
        P, V = F.launch(x)
        m = len(x) // (Gn * NB)
        c = tuple(a.repeat((m,) + (1,) * (a.dim() - 1)) for a in camB)
        t = stamp.repeat(m, 1) - x[:, 3:4] / 100
        for _ in range(2):
            qq, _ = project(at(P, V, t), *c)
            t = stamp.repeat(m, 1) - x[:, 3:4] / 100 + 0.02 * qq[..., 1].clamp(0, H) / H
        qq, _ = project(at(P, V, t), *c)
        side = ((at(P, V, t) - BOTTOM) * N).sum(-1)
        return qq, t, side
    for it in range(iters):
        q0, t, side = pred(x)
        J = ((pred((x[None] + 1e-4 * E[:, None]).reshape(-1, 9))[0].reshape((9,) + q0.shape) - q0) / 1e-4).movedim(0, -1)
        spread = torch.einsum('bkci,bij,bkdj->bkcd', J, cov, J) * max(0.02, 0.5 ** it) + (px ** 2 + 4.0 * 0.5 ** it) * torch.eye(2)
        air = (t > 0) & (side > -3)
        e = det_b - q0[:, :, None]
        inv = torch.linalg.inv(spread)
        d2 = torch.einsum('bkdi,bkij,bkdj->bkd', e, inv, e)
        lik = torch.exp(-0.5 * d2) * torch.sqrt(torch.linalg.det(inv))[..., None] / (2 * PI) * okb * air[..., None] * 0.9
        LL = lik.reshape(Gn, NB, K, D)
        dens = 2e-6
        by_det = LL / (LL.sum(1, keepdim=True) + dens)
        by_ball = LL / (LL.sum(3, keepdim=True) + 0.1 * dens * 10)
        w = (by_det * by_ball).reshape(Gn * NB, K, D)
        r = -e / px
        rob = w / (1 + (r ** 2).sum(-1) / 25)
        Jp = J / px
        A = torch.einsum('bkd,bkci,bkcj->bij', rob, Jp, Jp) + lam
        c = torch.einsum('bkd,bkdc,bkci->bi', rob, r, Jp) + x @ lam
        dx = -torch.linalg.solve(A, c[..., None])[..., 0]
        nrm = (dx / prior).norm(dim=-1, keepdim=True)
        x = x + dx * (3 / nrm.clamp_min(3))
        cov = torch.linalg.inv(A)
    F.x, F.cov = x, cov
    F._cross()
    F.rms = torch.zeros(Gn * NB)
    return F, w.reshape(Gn, NB, K, D)


def test(name, gap=(0.15, 0.4), miss=0.1, clutter=0.5, px=1.0, common=0.03, each=0.01, pos=(-15, 105, 45), Gn=120, t0_sd=0.04):
    s, cam, tf, det, ok, launch, guess = burst(Gn, gap, miss, clutter, px, common, each, pos)
    F, w = track(s, cam, tf, det, ok, guess, px, t0_sd=t0_sd)
    own = w.argmax(3)
    has = w.max(3).values > 0.5
    truth = torch.arange(NB)[None, :, None]
    right = ((own == truth) & has).sum()
    wrong = ((own != truth) & has).sum()
    seen = ok[:, :, :NB].sum()
    dh = (F.h - s['h']).abs()
    lost = (dh > 3) | ~torch.isfinite(F.tc)
    print('%-44s detections right %.1f%%, wrong %.1f%%, balls lost (>3 in off) %.1f%%, h median %.2f 90%% %.2f in, u %.2f in, v %.2f%%' % (
        name, 100 * right / seen, 100 * wrong / (right + wrong), 100 * lost.double().mean(), q(dh, .5), q(dh, .9), q((F.u - s['u']).abs(), .5), q(100 * (F.v / s['v'] - 1).abs(), .5)), flush=True)


test('default: 0.15-0.4 s apart, 0.5 false a frame')
test('0.15 s apart', gap=(0.15, 0.16))
test('0.10 s apart', gap=(0.10, 0.11))
test('no false ones', clutter=0)
test('2 false a frame', clutter=2)
test('30% missed', miss=0.3)
test('2 px', px=2.0)
test('45 deg camera', pos=(-18.5, 177.8, 45))
test('behind the robot', pos=(59, 210, 45))
test('launch times +-60 ms', common=0.06, t0_sd=0.07)
test('launch times +-150 ms', common=0.15, t0_sd=0.16)
