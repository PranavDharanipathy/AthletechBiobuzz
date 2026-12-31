"""Labels against pixels: the centroid of a flying ball's rendered coverage must sit on the predicted center, and the streak ends on its ends."""
import numpy as np
from shotsim import Renderer, make, truth

R, rng = Renderer(1280, 720), np.random.default_rng(3)
R.load_env("garage", rng)
err, ext, vis = [], [], []
for k in range(60):
    S, cam, kp, nfly = make(rng)
    S.balls = S.balls[:1] + S.balls[nfly:]          # one flying ball, everything else as it was
    S.groups = [(c, r, a, n, max(b - nfly + 1, 0) if i else 0, m if i else 1) for i, (c, r, a, n, b, m) in enumerate(S.groups)]
    R.upload(S, cam, rng)
    R.set("psf", 0.0)
    R.trace(1, cam, 64, k)
    t = truth(S, cam, 1, 1280, 720, R.seen(1))
    if not t or t[0]["vis"] < .97 or not (60 < t[0]["c"][0] < 1220 and 60 < t[0]["c"][1] < 660):
        continue
    t = t[0]
    c = np.frombuffer(R.info.read(), "f2").reshape(720, 1280, 4)[:, :, 0].astype("f8")
    y, x = np.mgrid[:720, :1280] + .5
    cen = np.array([(c * x).sum(), (c * y).sum()]) / c.sum()
    err.append(cen - t["c"])
    if np.abs(err[-1]).max() > .5:
        print('off', err[-1].round(2), 'c', t['c'].round(0), 'r', round(t['r'], 1), 'streak', (t['b'] - t['a']).round(1), 'vis', round(t['vis'], 3), 'k1 k2', round(cam['k1'], 3), round(cam['k2'], 3), 'cover sum / area', round(c.sum() / (3.1416 * t['r'] ** 2), 3))
    ys, xs = np.where(c > .004)
    lo = np.minimum(t["a"], t["b"]) - t["r"]
    hi = np.maximum(t["a"], t["b"]) + t["r"]
    ext.append([xs.min() - lo[0], ys.min() - lo[1], xs.max() + 1 - hi[0], ys.max() + 1 - hi[1]])
err, ext = np.array(err), np.array(ext)
print(len(err), "balls; center error px: mean", err.mean(0).round(3), "rms", np.sqrt((err ** 2).mean(0)).round(3), "max", np.abs(err).max().round(2))
print("streak box error px: mean", ext.mean(0).round(2), "max", np.abs(ext).max(0).round(2))
