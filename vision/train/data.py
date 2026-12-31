"""training sources: panorama crops, real crops (labelled, look-alikes, unlabelled scenes), later rendered crops

    python -I data.py cut             cuts the real crops out of the fit frames and the unlabelled fit clips into vision/data/train/crops
    python -I data.py recut TAG [2]   the labelled ones again, labels moved onto TAG's marks, judged marks added
"""
import glob, json, os, queue, sys, threading
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import cv2, numpy as np
import clips

S = 320
C = clips.T + 'crops/'
NL = 16    # labels a crop
KIND = dict(ball=1, multi=3, unclear=3, held=3, label=3, no=4, nectar=4)


def hot(z):
    """where something yellow moves: (H / 2, W / 2) score, z five packed frames"""
    H = z.shape[1] * 2 // 3
    W = z.shape[2]
    cb = z[1:4, H:, :W // 2].astype(np.int16)
    q = np.minimum(cb[0], cb[2]) - cb[1]
    y = z[1:4, :H:2, ::2].astype(np.int16)
    d = np.minimum(np.abs(y[1] - y[0]), np.abs(y[1] - y[2]))
    return cv2.blur((q.clip(0, 40) * 2 + d.clip(0, 40)).astype(np.float32), (15, 15))


def cutout(z, cx, cy, labs):
    H, W = z.shape[1] * 2 // 3, z.shape[2]
    x0, y0 = (int(np.clip(q - S / 2, 0, lim - S)) // 2 * 2 for q, lim in ((cx, W), (cy, H)))
    a = np.concatenate([z[:, y0:y0 + S, x0:x0 + S], np.concatenate([z[:, H + y0 // 2:H + (y0 + S) // 2, k + x0 // 2:k + (x0 + S) // 2] for k in (0, W // 2)], 2)], 1)
    L = []
    for i, x, y, w, h, l in labs:
        if x0 - w / 2 < x < x0 + S + w / 2 and y0 - h / 2 < y < y0 + S + h / 2:
            L.append((x - x0, y - y0, w, h, KIND[l], i))
    L.sort(key=lambda q: np.hypot(q[0] - S / 2, q[1] - S / 2))
    return a, L[:NL]


class Out:
    def __init__(s, name, n):
        os.makedirs(C, exist_ok=True)
        s.name, s.k, s.meta = name, 0, []
        s.a = np.lib.format.open_memmap(C + name + '.npy', 'w+', np.uint8, (n, 5, S * 3 // 2, S))
        s.L = np.zeros((n, NL, 5), np.float32)

    def add(s, a, L, **m):
        if s.k == len(s.a):
            return
        s.a[s.k] = a
        for j, q in enumerate(L):
            s.L[s.k, j] = q[:5]
        s.meta.append(dict(m, ids=[q[5] for q in L]))
        s.k += 1

    def close(s):
        s.a.flush()
        np.save(C + s.name + '_lab.npy', s.L[:s.k])
        json.dump(s.meta, open(C + s.name + '.json', 'w'))
        print(s.name, s.k, flush=True)


def better(d, M, J):
    """the labels of a fit frame: balls moved onto the net's mark that covers them (the first boxes are 2-15 px off), judged marks added"""
    L = []
    for i, x, y, w, h, l in d['lab']:
        if l == 'ball':
            c = [(np.hypot(m['x'] - x, m['y'] - y), m) for m in M if m['p'] > .25]
            c = [q for q in c if q[0] < max(8, max(w, h) / 2, .95 * min(q[1]['r'], 45))]
            if c:
                m = max(c, key=lambda q: q[1]['p'])[1]
                x, y, w, h = m['x'], m['y'], 2 * m['r'], 2 * m['r']
        L.append((i, x, y, w, h, l))
    for q in J:
        l = dict(fly='ball', rest='unclear', multi='multi', unsure='unclear', no='no')[q['v']]
        s = 2 * max(6, q['r'])
        if l == 'ball' and any(k[5] == 'ball' and np.hypot(k[1] - q['x'], k[2] - q['y']) < .7 * max(6, q['r']) for k in L):
            continue
        L.append((-1, q['x'], q['y'], s, s, l))
    return L


def recut(tag, suffix='2', *sets):
    """the labelled fit frames again, with the better labels (sets: fit new = the newer clips too)"""
    from itertools import chain
    from evaluate import RUNS, dev, judged
    rng, sets = np.random.default_rng(1), sets or ('fit',)
    M, J = {k: v for w in sets for k, v in json.load(open(RUNS + tag + '/%s.json' % w)).items()}, judged()
    o, neg, sc = Out('labelled' + suffix, 1500), Out('looks' + suffix, 1500), Out('scenes' + suffix, 1000 * len(sets))
    for d, z in chain(*map(dev, sets)):
        z = np.asarray(z)
        H, W = z.shape[1] * 2 // 3, z.shape[2]
        L = better(d, M[d['file']][0], J.get(d['file'], []))
        m = dict(clip=d['clip'], frame=d['frame'], light=d['light'])
        for q in L:
            if q[5] == 'ball':
                o.add(*cutout(z, q[1] + rng.uniform(-70, 70), q[2] + rng.uniform(-70, 70), L), **m)
            elif KIND[q[5]] == 4:
                for _ in range(2):
                    neg.add(*cutout(z, q[1] + rng.uniform(-70, 70), q[2] + rng.uniform(-70, 70), L), **m)
        for _ in range(4):
            sc.add(*cutout(z, rng.uniform(0, W), rng.uniform(0, H), L), **m)
    for q in (o, neg, sc):
        q.close()


def cut():
    rng = np.random.default_rng(0)
    if not os.path.exists(C + 'labelled.json'):
        o, neg, sc = Out('labelled', 1200), Out('looks', 700), Out('scenes', 1600)
        src = clips.sources()
        for f in sorted(glob.glob(clips.T + 'real/*.json')):
            k = os.path.basename(f)[:-5]
            if src[k]['set'] != 'fit':
                continue
            a = np.load(f[:-5] + '.npy', mmap_mode='r')
            for i, d in enumerate(json.load(open(f))):
                z = np.asarray(a[i])
                H, W = z.shape[1] * 2 // 3, z.shape[2]
                m = dict(clip=k, frame=d['frame'], light=d['light'])
                for q in d['lab']:
                    if q[5] == 'ball':
                        o.add(*cutout(z, q[1] + rng.uniform(-70, 70), q[2] + rng.uniform(-70, 70), d['lab']), **m)
                    elif KIND[q[5]] == 4:
                        neg.add(*cutout(z, q[1] + rng.uniform(-50, 50), q[2] + rng.uniform(-50, 50), d['lab']), **m)
                h = hot(z)
                for _ in range(2):
                    y, x = np.unravel_index(int(h.argmax()), h.shape)
                    cv2.circle(h, (int(x), int(y)), 90, 0, -1)
                    sc.add(*cutout(z, x * 2, y * 2, d['lab']), **m)
                sc.add(*cutout(z, rng.uniform(0, W), rng.uniform(0, H), d['lab']), **m)
        for q in (o, neg, sc):
            q.close()
    if not os.path.exists(C + 'wild.json'):
        # clips nobody labelled: moving scenes, with unlabelled balls in them
        o = Out('wild', 3600)
        lab = clips.labels()
        man = clips.manifest()
        has = {man[f]['clip'] for f in lab}
        for k, r in sorted(clips.sources().items()):
            if r['set'] != 'fit':
                continue
            cap = cv2.VideoCapture(r['path'])
            n, fps = int(cap.get(cv2.CAP_PROP_FRAME_COUNT)), cap.get(cv2.CAP_PROP_FPS) or 30
            n = min(n if n > 0 else 1800, int(75 * fps))
            m = 14 if k in has else 26
            want = sorted(set(int(q) for q in np.linspace(25, max(40, n - 25), m) + rng.uniform(-8, 8, m)))
            c = 0
            for t, fr, q in clips.windows(r['path'], want, fps):
                z = np.stack([clips.pack(f) for f in fr])
                H, W = z.shape[1] * 2 // 3, z.shape[2]
                h = hot(z)
                for _ in range(3):
                    y, x = np.unravel_index(int(h.argmax()), h.shape)
                    cv2.circle(h, (int(x), int(y)), 90, 0, -1)
                    o.add(*cutout(z, x * 2, y * 2, []), clip=k, frame=t, light=clips.light(r['light']))
                o.add(*cutout(z, rng.uniform(0, W), rng.uniform(0, H), []), clip=k, frame=t, light=clips.light(r['light']))
                c += 1
            print(k, c, o.k, flush=True)
        o.close()


class File:
    """pieces of a .npy read as they are needed: a mapped file read at random ends up whole in the process (6.6 GB once)"""

    def __init__(s, path):
        a = np.load(path, mmap_mode='r')
        s.shape, s.off, s.f = a.shape, a.offset, open(path, 'rb', 0)

    def __len__(s):
        return s.shape[0]

    def rows(s, at, y0, y1):
        """uint8 [at.., y0:y1]"""
        k = len(at)
        w = int(np.prod(s.shape[k + 1:]))
        s.f.seek(s.off + (int(np.ravel_multi_index([int(q) for q in at], s.shape[:k])) * s.shape[k] + int(y0)) * w)
        return np.frombuffer(s.f.read(int(y1 - y0) * w), np.uint8).reshape(int(y1 - y0), *s.shape[k + 1:])


class Feed:
    """a thread that keeps a few batches of raw crops ready: numpy, no GPU"""

    def __init__(s, B, m, mix, seed=0, val=False):
        s.B, s.m, s.rng = B, m, np.random.default_rng(seed)
        s.pano = File(clips.R + 'vision/data/detector/bg_%s.npy' % ('val' if val else 'train'))
        s.src = {}
        ok = {k for k, r in clips.sources().items() if r['set'] == 'fit'} | clips.train2()
        for k in mix:
            if k != 'pano':
                meta = json.load(open(C + k + '.json'))
                n = len(meta)
                bad = {q['clip'] for q in meta} - ok
                assert not bad, ('not for training any more, cut again', k, bad)
                s.src[k] = (File(C + k + '.npy'), np.load(C + k + '_lab.npy'), n)
        s.names = list(mix)
        s.p = np.array([mix[k] for k in s.names], float)
        s.p /= s.p.sum()
        s.q = queue.Queue(12)
        s.err = None
        threading.Thread(target=s.loop, daemon=True).start()

    def one(s):
        """Y (B, 3, m, m), CbCr (B, 3, 2, m/2, m/2) of the real ones, RGB (B, m, m, 3) of the panoramas, who is real, boxes, times, paste balls?"""
        r, B, m, h = s.rng, s.B, s.m, s.m // 2
        Y, Cc, P = np.zeros((B, 3, m, m), np.uint8), np.zeros((B, 3, 2, h, h), np.uint8), np.zeros((B, m, m, 3), np.uint8)
        real, L, times = np.zeros(B, bool), np.zeros((B, NL, 5), np.float32), np.tile(np.float32([-1, 0, 1]), (B, 1))
        paste = np.ones(B, bool)
        for i, k in enumerate(r.choice(len(s.names), B, p=s.p)):
            k = s.names[k]
            if k == 'pano':
                j, y, x = r.integers(len(s.pano)), r.integers(0, 1080 - m), r.integers(0, 1920 - m)
                P[i] = s.pano.rows((j,), y, y + m)[:, x:x + m, ::-1]
                continue
            a, lab, n = s.src[k]
            j = int(r.integers(n))
            t = [(1, 2, 3), (0, 2, 3), (1, 2, 4), (0, 2, 4), (1, 2, 2), (2, 2, 3)][r.choice(6, p=[.76, .07, .07, .04, .03, .03])]
            x, y = (int(q) for q in r.integers(0, (S - m) // 2 + 1, 2) * 2)
            for q, f in enumerate(t):
                z = a.rows((j, f), 0, a.shape[2])
                Y[i, q] = z[y:y + m, x:x + m]
                for w in (0, 1):
                    Cc[i, q, w] = z[S + y // 2:S + y // 2 + h, w * S // 2 + x // 2:w * S // 2 + x // 2 + h]
            L[i, :lab.shape[1]] = lab[j]
            L[i, :, :2] -= np.float32([x, y]) * (L[i, :, 4:] > 0)
            real[i] = True
            times[i] = np.float32(t) - 2
            paste[i] = r.random() < (.35 if k in ('labelled', 'looks') else .75)
        return Y, Cc, P, real, L, times, paste

    def loop(s):
        try:
            while True:
                s.q.put(s.one())
        except Exception as e:
            s.err = e
            s.q.put(None)

    def get(s):
        z = s.q.get()
        if z is None:
            raise s.err
        return z


class Rendered:
    """chunks out of the render agent's shards (FORMAT.md): JPEGs as the webcam would send them, never touched again. New shards are picked up while it runs"""

    def __init__(s, d, B, c, M, seed=0, tag='train'):
        from concurrent.futures import ThreadPoolExecutor
        s.d, s.B, s.c, s.M, s.tag, s.rng = d, B, c, M, tag, np.random.default_rng(seed)
        s.S, s.names, s.n = [], set(), 0
        s.look()
        s.pool = ThreadPoolExecutor(3)
        s.q, s.err = queue.Queue(8), None
        threading.Thread(target=s.loop, daemon=True).start()

    def look(s):
        from shards import Shard, names
        for f in names(s.d, s.tag):
            if f not in s.names:
                s.names.add(f)
                q = Shard(f)
                q.bin, q.meta, q.balls = open(f + '.bin', 'rb', 0), q.meta.astype(np.float32), q.balls.astype(np.float32)
                s.S.append(q)
        s.n = sum(map(len, s.S))

    def one(s):
        sys.path.insert(0, clips.R + 'vision')
        from shotcam.net import planes
        r, c, M = s.rng, s.c, s.M
        x = np.zeros((s.B, 9, c, c), np.uint8)
        o = dict(kind=np.zeros((s.B, M), np.int64), p=np.zeros((s.B, M, 2), np.float32), r=np.ones((s.B, M), np.float32), vis=np.zeros((s.B, M), np.float32), speed=np.zeros((s.B, M), np.float32))
        L = np.zeros((s.B, NL, 5), np.float32)
        w = np.array([len(q) for q in s.S], float)
        for b in range(s.B):
            q = s.S[r.choice(len(w), p=w / w.sum())]
            i = int(r.integers(len(q)))
            balls, meta = q.balls[q.ptr[i]:q.ptr[i + 1]].copy(), q.meta[i]
            # a ball of the asked kind stays in the picture where there is one
            u, v = (int(k) * 2 for k in r.integers(0, (320 - c) // 2 + 1, 2))
            jp = []
            for o_, n_ in q.off[i]:
                q.bin.seek(int(o_))
                jp.append(q.bin.read(int(n_)))
            for k, (Y, C) in enumerate(s.pool.map(planes, jp)):
                x[b, 3 * k] = Y[v:v + c, u:u + c]
                x[b, 3 * k + 1:3 * k + 3] = C[:, v // 2:(v + c) // 2, u // 2:(u + c) // 2].repeat(2, 1).repeat(2, 2)
            balls[:, [0, 10, 12]] -= u
            balls[:, [1, 11, 13]] -= v
            pol, fly, vis = balls[:, 7] == 0, balls[:, 6] == 1, balls[:, 5]
            inside = (balls[:, :2] > .5).all(1) & (balls[:, :2] < c - .5).all(1)
            ok = pol & (vis >= .25) & (balls[:, 9] >= .5) & inside
            kind = np.where(ok & fly, 1, np.where(ok, 2, np.where(pol & (vis > 0), 3, np.where(~pol & (vis >= .25), 4, 0))))
            j = [k for k in np.argsort(np.choose(kind, [9, 0, 1, 2, 3])) if kind[k]]
            gp = meta[5] if meta[5] > 0 else 1
            for k, a in enumerate(j[:M]):
                z = balls[a]
                o['kind'][b, k], o['p'][b, k], o['r'][b, k], o['vis'][b, k] = kind[a], z[:2], max(z[4], 1), z[5]
                o['speed'][b, k] = np.hypot(z[0] - z[10], z[1] - z[11]) / gp / max(z[4], 1) if kind[a] == 1 else 0
            for k, a in enumerate([a for a in j[M:] if kind[a] < 4][:NL]):
                z = balls[a]
                L[b, k] = z[0], z[1], 2 * (z[4] + abs(z[2])) + 4, 2 * (z[4] + abs(z[3])) + 4, 3
        return x, o, L

    def loop(s):
        try:
            k = 0
            while True:
                s.q.put(s.one())
                k += 1
                if k % 500 == 0:
                    s.look()
        except Exception as e:
            s.err = e
            s.q.put(None)

    get = Feed.get


if __name__ == '__main__':
    clips.low()
    dict(cut=cut, recut=recut)[sys.argv[1]](*sys.argv[2:])
