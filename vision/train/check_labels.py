"""check_labels.py [N] [SEED]: rendered pixels against the labels. Balls: coverage centroid and streak box. Ribs: outline of the visible paint against the projected corners."""
import sys
import numpy as np
import rooms, scenes
from render import Engine, View, project

SZ = 480


def balls(E, rng, n):
    err, box, half, vis = [], [], [], []
    k = 0
    while len(err) < n and k < 12 * n:
        k += 1
        S, cam, look, lt = scenes.room(rng, "garage")
        if not S.nfly:
            continue
        j = int(rng.integers(S.nfly))
        for i in range(S.nfly):         # the others leave
            if i != j:
                S.balls[i][2] = -1e5
        r = scenes.ball_rows(S, cam, lt["exposure"], 0.0)[j]
        if r[5] < 10 or not (200 < r[0] < 1720 and 200 < r[1] < 880) or max(abs(r[2:4])) > 150:
            continue
        v = View(int(r[0]) - SZ // 2, int(r[1]) - SZ // 2, SZ, SZ, 0.0, cam, lt["exposure"], k, k)
        E.scene(S, cam, look)
        E.load([v])
        E.trace(v, 0, 64)
        E.barrier()
        s = E.seen()[0, j]
        if s[0] < .95 * s[1]:
            continue
        m = E.read(0, 0, SZ, SZ, "mask")[:, :, 2].astype("f8")
        y, x = np.mgrid[:SZ, :SZ] + .5
        c = r[:2] - [v.x0, v.y0]
        err.append([(m * x).sum() / m.sum() - c[0], (m * y).sum() / m.sum() - c[1]])
        half.append(np.hypot(r[2], r[3]))
        ys, xs = np.nonzero(m > .02)
        e = np.abs(r[2:4]) + r[4] + 1.5 * look["psf"]
        box.append([xs.min() - (c[0] - e[0]), ys.min() - (c[1] - e[1]), xs.max() + 1 - (c[0] + e[0]), ys.max() + 1 - (c[1] + e[1])])
        vis.append(m.sum() / (np.pi * r[4] ** 2))
    err, box, half = np.array(err), np.array(box), np.array(half)
    d = np.hypot(*err.T)
    for a, b in ((0, 5), (5, 15), (15, 40), (40, 999)):
        q = (half >= a) & (half < b)
        if q.any():
            print(f"balls, half streak {a}-{b} px: {q.sum()}, centroid - label median {np.median(d[q]):.2f} p90 {np.percentile(d[q], 90):.2f} max {d[q].max():.2f} mean {err[q].mean(0).round(2)}, box error median {np.median(np.abs(box[q])):.2f} max {np.abs(box[q]).max():.2f}")


def ribs(E, rng, n):
    """for visible straight sides: distance of the paint's outer border from the label's line"""
    out = []
    for k in range(n):
        S, cam, look, lt = scenes.room(rng, "gym")
        look["psf"], cam["aperture"] = 0.0, (0.0, 100.0)
        c = scenes.corners(S, cam)
        deep = {k: scenes.rib_corners(h, 1.0) for k, h in S.hives.items()}
        deep = project(np.concatenate([deep["red"], deep["blue"]]).reshape(-1, 3), cam).reshape(8, 5, 2, 3)
        m0 = c[..., :2].reshape(-1, 2).mean(0)
        if (c[..., 2] < 20).any() or not (300 < m0[0] < 1600 and 200 < m0[1] < 880):
            continue
        v = View(int(m0[0]) - SZ // 2, int(m0[1]) - SZ // 2, SZ, SZ, 0.0, cam, 1e-4, k, k)
        E.scene(S, cam, look)
        E.load([v])
        E.trace(v, 0, 32)
        E.barrier()
        id_ = E.read_rib(SZ, SZ)
        for rib in range(8):
            p = c[rib, :, 0, :2] - [v.x0, v.y0]
            mid = p.mean(0)
            for i in range(5):
                a, b = p[i], p[(i + 1) % 5]
                if i == 0 or np.hypot(*(b - a)) < 25:      # the bottom carries the V
                    continue
                n_ = np.array([(b - a)[1], -(b - a)[0]])
                n_ /= np.hypot(*n_)
                n_ = n_ if n_ @ (a - mid) > 0 else -n_
                if max(n_ @ (deep[rib, (i + e) % 5, 0, :2] - [v.x0, v.y0] - a) for e in (0, 1)) > -.4:
                    continue            # the rim's depth shows outside its face
                for f in np.linspace(.3, .7, 5):
                    o = a + (b - a) * f
                    if not (12 < o[0] < SZ - 12 and 12 < o[1] < SZ - 12):
                        continue
                    t = np.arange(-6, 6, .1)
                    s = o[None] + n_[None] * t[:, None]
                    z = id_[s[:, 1].astype(int), s[:, 0].astype(int)] == rib + 1
                    if z.sum() < 5 or z[-5:].any():       # hidden
                        continue
                    out.append(t[z].max())
    out = np.array(out)
    print(f"ribs: {len(out)} border samples, paint ends at label {np.median(out):+.2f} px (median), 5-95 % {np.percentile(out, [5, 95]).round(2)}")


if __name__ == "__main__":
    n, seed = int(sys.argv[1]) if len(sys.argv) > 1 else 60, int(sys.argv[2]) if len(sys.argv) > 2 else 3
    E, rng = Engine(SZ, SZ), np.random.default_rng(seed)
    scenes.shapes(E)
    rooms.Pool(E, rng, size=1)
    balls(E, rng, n)
    ribs(E, rng, n)
