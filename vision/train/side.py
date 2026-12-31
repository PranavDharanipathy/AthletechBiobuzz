"""side.py DIR OUT.jpg [SEED] [light numbers]: real checked balls (never from hold videos) above rendered ones, 96 px windows at 2x, and their colour numbers"""
import csv, os, sys
import cv2
import numpy as np
from shards import Shard, names

V = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "data", "videos")
d, out, seed = sys.argv[1], sys.argv[2], int(sys.argv[3]) if len(sys.argv) > 3 else 0
rng, w, cols, rows = np.random.default_rng(seed), 48, 16, 5
src = list(csv.DictReader(open(f"{V}/SOURCES.tsv", encoding="utf8"), delimiter="\t"))
hold = {r["file"][:11] for r in src if r["split"] == "hold"}


def numbers(im, x, y, r):
    """ball against its ring in Lab, sharpness, noise of the picture"""
    yy, xx = np.mgrid[:im.shape[0], :im.shape[1]]
    e = np.hypot(xx - x, yy - y)
    lab = cv2.cvtColor(im.astype("f4") / 255, cv2.COLOR_BGR2Lab)
    a, b = np.median(lab[e < .6 * r], 0), np.median(lab[(e > 1.5 * r) & (e < 2.3 * r)], 0)
    g = cv2.cvtColor(im, cv2.COLOR_BGR2GRAY).astype("f4")
    n = np.abs(g[1:, 1:] - g[:-1, 1:] - g[1:, :-1] + g[:-1, :-1])
    return [*a, *(a - b), np.median(n) / .6745 / 2, np.abs(cv2.Laplacian(g, cv2.CV_32F)).mean()]


real, rn = [], []
lab = [r for r in csv.DictReader(open(f"{V}/labels/balls_checked.tsv", encoding="utf8"), delimiter="\t") if r["label"] == "ball" and r["file"][:11] not in hold and not r["file"].startswith("match")]
for i in rng.permutation(len(lab)):
    r = lab[i]
    im = cv2.imread(f"{V}/frames/{r['file']}")
    if im is None or im.shape[1] < 1800:
        continue
    x, y, s = float(r["x"]) + float(r["w"]) / 2 * 0, float(r["y"]), min(float(r["w"]), float(r["h"])) / 2
    x, y = int(np.clip(x, w, im.shape[1] - w)), int(np.clip(y, w, im.shape[0] - w))
    c = im[y - w:y + w, x - w:x + w]
    real.append(c)
    rn.append(numbers(c, w, w, max(s, 4)))
    if len(real) >= 300:
        break
fake, fn = [], []
S = [Shard(n) for n in names(d, "train") + names(d, "val")]
while len(fake) < 300:
    s = S[rng.integers(len(S))]
    i = int(rng.integers(len(s)))
    b = s.balls[s.ptr[i]:s.ptr[i + 1]]
    if len(sys.argv) > 4 and str(int(s.meta[i][2])) not in sys.argv[4].split(","):
        continue
    b = b[(b[:, 7] == 0) & (b[:, 4] < 28) & (b[:, 6] == 1) & (b[:, 5] > .5) & (b[:, 9] > 1) & (b[:, 0] > w) & (b[:, 0] < 320 - w) & (b[:, 1] > w) & (b[:, 1] < 320 - w)]
    if not len(b):
        continue
    b = b[rng.integers(len(b))]
    im = cv2.imdecode(s.jpeg(i, 1), 1)
    x, y = int(b[0]), int(b[1])
    c = im[y - w:y + w, x - w:x + w]
    fake.append(c)
    fn.append(numbers(c, w, w, max(b[4], 4)))
grid = lambda t: np.vstack([np.hstack(t[k * cols:(k + 1) * cols]) for k in range(rows)])
cv2.imwrite(out, cv2.resize(np.vstack([grid(real), np.full((8, cols * 2 * w, 3), 255, "u1"), grid(fake)]), None, fx=1.6, fy=1.6, interpolation=cv2.INTER_CUBIC))
print("                 L     a     b    dL    da    db  noise  lapl   (10 / 50 / 90 %)")
for n, a in (("real", np.array(rn)), ("rendered", np.array(fn))):
    for p in (10, 50, 90):
        print(f"{n:9s} {p:3d}", *(f"{q:6.1f}" for q in np.percentile(a, p, axis=0)))
