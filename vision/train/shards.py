"""Reads crop shards (FORMAT.md). Needs numpy and cv2 only.
    for (prev, now, nxt), balls, meta in Shard("train-00000"): ...
python shards.py DIR            counts
python shards.py DIR sheet OUT.jpg [n] [filter]   a contact sheet; filter e.g. "light=4", "sort=0" """
import json, os, sys
import cv2
import numpy as np


class Shard:
    def __init__(s, path):
        path = path[:-4] if path.endswith((".npz", ".bin")) else path
        z = np.load(path + ".npz")
        s.off, s.ptr, s.balls, s.meta = z["off"], z["ptr"], z["balls"], z["meta"]
        s.bin = np.memmap(path + ".bin", "u1", "r")

    def __len__(s):
        return len(s.meta)

    def jpeg(s, i, k):
        o, n = s.off[i, k]
        return s.bin[o:o + n]

    def __getitem__(s, i):
        if i >= len(s):
            raise IndexError
        return [cv2.imdecode(s.jpeg(i, k), 1) for k in range(3)], s.balls[s.ptr[i]:s.ptr[i + 1]], s.meta[i]


def names(d, tag="train"):
    return [os.path.join(d, f[:-4]) for f in sorted(os.listdir(d)) if f.startswith(tag) and f.endswith(".npz") and ".tmp" not in f]


def draw(im, balls, scale=1):
    im = cv2.resize(im, None, fx=scale, fy=scale, interpolation=cv2.INTER_NEAREST) if scale != 1 else im.copy()
    P = lambda x, y: (int(round(x * scale * 16 - 8)), int(round(y * scale * 16 - 8)))
    for b in balls:
        if not (-50 < b[0] < 370 and -50 < b[1] < 370):
            continue
        c = (0, 255, 0) if b[7] == 0 and b[5] >= .25 and b[9] >= .5 else (128, 128, 128) if b[7] == 0 else (0, 0, 255)
        if b[6] == 0 and b[7] == 0:
            c = (255, 255, 0) if b[5] >= .25 else c
        for k in (-1, 1):
            cv2.circle(im, P(b[0] + k * b[2], b[1] + k * b[3]), int(b[4] * scale * 16), c, 1, cv2.LINE_AA, 4)
        cv2.line(im, P(b[0] - b[2], b[1] - b[3]), P(b[0] + b[2], b[1] + b[3]), (255, 0, 255), 1, cv2.LINE_AA, 4)
    return im


if __name__ == "__main__":
    d = sys.argv[1]
    m = json.load(open(os.path.join(d, "manifest.json")))
    if len(sys.argv) < 3:
        for tag in ("train", "val"):
            S = [Shard(n) for n in names(d, tag)]
            if not S:
                continue
            M, B = np.concatenate([s.meta for s in S]), np.concatenate([s.balls for s in S])
            good = (B[:, 7] == 0) & (B[:, 5] >= .25) & (B[:, 9] >= .5)
            print(tag, len(M), "triples", len(np.unique(M[:, 0])), "scenes", len(B), "ball rows; findable: flying", int((good & (B[:, 6] == 1)).sum()), "resting", int((good & (B[:, 6] == 0)).sum()),
                  "GB", round(sum(len(s.bin) for s in S) / 1e9, 2))
            for c, key in ((1, "sort"), (2, "light")):
                print("  ", key, {n: round(float((M[:, c] == i).mean()), 3) for i, n in enumerate(m[key])})
            f = good & (B[:, 6] == 1)
            if f.any():
                print("   flying: radius 5/50/95", np.percentile(B[f, 4], [5, 50, 95]).round(1), "half streak", np.percentile(np.hypot(B[f, 2], B[f, 3]), [5, 50, 95]).round(1), "snr", np.percentile(B[f, 9], [5, 50, 95]).round(1))
    else:
        out, n = sys.argv[3], int(sys.argv[4]) if len(sys.argv) > 4 else 24
        flt = [q.split("=") for q in sys.argv[5:]]
        rng, S, tiles = np.random.default_rng(0), [Shard(q) for q in names(d, "train") + names(d, "val")], []
        for _ in range(20000):
            s = S[rng.integers(len(S))]
            i = int(rng.integers(len(s)))
            if any(s.meta[i][m["meta"].index(k)] != float(v) for k, v in flt):
                continue
            (a, b, c), balls, meta = s[i]
            t = np.hstack([a, draw(b, balls), c])
            cv2.putText(t, f"{m['light'][int(meta[2])]} {meta[3]:.0f} lx 1/{1 / meta[4]:.0f} gaps {meta[5]:.0f} {meta[6]:.0f}", (4, 312), 0, .5, (0, 255, 255), 1, cv2.LINE_AA)
            tiles.append(t)
            if len(tiles) == n:
                break
        cv2.imwrite(out, np.vstack([np.hstack(tiles[i:i + 3]) for i in range(0, len(tiles) // 3 * 3, 3)]))
