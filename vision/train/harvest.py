"""new labels from footage nobody labelled: the net's own marks that lie on a path falling at 1 g

    python -I harvest.py marks TAG [seconds]    every frame of the static fit clips -> harvest/TAG/<clip>.npz
    python -I harvest.py tracks TAG             paths near 1 g -> harvest/TAG/tracks.json
    python -I harvest.py crops TAG NAME         crops/NAME.npy: balls on paths (weak ones and gaps first), look-alikes on no path
1 g is measured with the ball's own radius as the ruler, so a wheel or a shirt can't pass by chance often.
"""
import json, os, sys, time
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import cv2, numpy as np
import clips

O = clips.T + 'harvest/'
G30 = 386.09 / 900 / 1.4      # in radii a frame^2 at 30 frames a second


def reader(path, fps, seconds):
    """distinct frames about 1/30 s apart: number, packed picture"""
    st = max(1, int(round(fps / 30)))
    cap = cv2.VideoCapture(path)
    cap.set(cv2.CAP_PROP_ORIENTATION_AUTO, 0)
    last, i, run = None, -1, []
    while i < seconds * fps and cap.grab():
        i += 1
        if i % st:
            continue
        f = cap.retrieve()[1]
        if f is None or not f.size:
            continue
        s = cv2.resize(f, (240, 136), interpolation=cv2.INTER_AREA).astype(np.int16)
        if last is not None:
            d = float(np.abs(s - last).mean())
            run = (run + [d])[-31:]
            if d < .2 * np.median(run):
                continue
        last = s
        yield i, clips.pack(f)


def marks(tag, seconds=60):
    import torch, torch.nn.functional as F
    from ballnet import StreakNet, decode
    from evaluate import RUNS
    m = StreakNet(json.load(open(RUNS + tag + '/args.json')).get('size', 's')).cuda().eval().to(memory_format=torch.channels_last)
    m.load_state_dict(torch.load(RUNS + tag + '/ema.pt', weights_only=True))
    os.makedirs(O + tag, exist_ok=True)
    for k, r in sorted(clips.sources().items()):
        fn = O + tag + '/' + k + '.npz'
        if os.path.exists(O + tag + '/STOP'):
            return
        if r['set'] != 'fit' or r['camera'] not in ('static', 'mixed') or os.path.exists(fn):
            continue
        t0, buf, out = time.time(), [], []
        fps = float(cv2.VideoCapture(r['path']).get(cv2.CAP_PROP_FPS)) or 30
        for n, z in reader(r['path'], fps, float(seconds)):
            buf.append((n, torch.from_numpy(z)))
            if len(buf) < 3:
                continue
            a = torch.stack([q[1] for q in buf]).cuda()
            H, W = a.shape[1] * 2 // 3, a.shape[2]
            y = F.pad(a[None, :, :H], (0, -W % 32, 0, -H % 32))
            c = torch.stack([a[:, H:, :W // 2], a[:, H:, W // 2:]], 1).reshape(1, 6, H // 2, W // 2)
            c = F.pad(c, (0, (-W % 32) // 2, 0, (-H % 32) // 2), value=128)
            with torch.no_grad(), torch.autocast('cuda', torch.bfloat16):
                d = {q: v[0].cpu().numpy() for q, v in decode(m(y, c), 80).items()}
            i = d['p'] > .06
            out.append(np.stack([np.full(i.sum(), buf[1][0]), d['x'][i], d['y'][i], d['r'][i], d['p'][i]], 1))
            buf.pop(0)
        if out:
            np.savez(fn, m=np.concatenate(out).astype(np.float32), fps=fps, w=W, h=H)
            print(k, len(out), 'frames', sum(map(len, out)), 'marks %.0fs' % (time.time() - t0), flush=True)


def paths(m, fps, seed=0):
    """greedy search for parabolas: three marks make one, the rest have to agree"""
    fr = np.unique(m[:, 0])
    t30 = m[:, 0] / fps * 30
    idx = {f: np.nonzero(m[:, 0] == f)[0] for f in fr}
    used = np.zeros(len(m), bool)
    out = []
    order = np.argsort(-m[:, 4])
    for a in order:
        if used[a] or m[a, 4] < .35:
            continue
        ta, ra = t30[a], m[a, 3]
        g0 = G30 * ra
        best = None
        near = np.nonzero((np.abs(t30 - ta) < 14) & ~used & (m[:, 4] > .1))[0]
        if len(near) < 6:
            continue
        P, T = m[near], t30[near] - ta
        for b in near[(np.abs(t30[near] - ta) > 1.5) & (np.abs(t30[near] - ta) < 6.5) & (m[near, 4] > .3) & (np.abs(np.log(m[near, 3] / ra)) < .5)]:
            tb = t30[b] - ta
            vx = (m[b, 1] - m[a, 1]) / tb
            for k in (.65, .85, 1.05, 1.3):
                g = g0 * k
                vy = (m[b, 2] - m[a, 2]) / tb - g * tb / 2
                if np.hypot(vx, vy) < .6 * ra:
                    continue
                ex = P[:, 1] - (m[a, 1] + vx * T)
                ey = P[:, 2] - (m[a, 2] + vy * T + g * T * T / 2)
                e = np.hypot(ex, ey)
                ok = (e < 2.5 + .25 * ra + .04 * ra * np.abs(T)) & (np.abs(np.log(P[:, 3] / ra)) < .6)
                n = len(np.unique(P[ok, 0]))
                if n >= 6 and (best is None or n > best[0]):
                    best = (n, near[ok])
        if best is None:
            continue
        i = best[1]
        # one mark a frame, then a free fit
        for _ in range(3):
            T = t30[i] - ta
            wx, wy = np.polyfit(T, m[i, 1], 2 if len(i) > 7 else 1), np.polyfit(T, m[i, 2], 2)
            T2 = t30[near] - ta
            e = np.hypot(m[near, 1] - np.polyval(wx, T2), m[near, 2] - np.polyval(wy, T2))
            c = near[e < 2.5 + .2 * ra]
            keep = {}
            for q, v in zip(c, e[e < 2.5 + .2 * ra]):
                f = m[q, 0]
                if f not in keep or v < keep[f][0]:
                    keep[f] = (v, q)
            if len(keep) < 6:
                break
            i = np.array([q for _, q in keep.values()])
        if len(i) < 6:
            continue
        i = i[np.argsort(m[i, 0])]
        r = float(np.median(m[i, 3]))
        rel = 2 * wy[0] / (G30 * r)
        T = t30[i] - ta
        span = T[-1] - T[0]
        rms = float(np.sqrt(np.mean((m[i, 1] - np.polyval(wx, T)) ** 2 + (m[i, 2] - np.polyval(wy, T)) ** 2)))
        way = float(np.hypot(np.ptp(m[i, 1]), np.ptp(m[i, 2])))
        if not (.55 < rel < 1.6) or rms > 1.5 + .12 * r or way < 5 * r or len(i) < .6 * (span + 1):
            continue
        used[i] = True
        out.append(dict(i=i.tolist(), wx=wx.tolist(), wy=wy.tolist(), t0=float(ta), r=r, g=float(rel), rms=rms, n=len(i), span=float(span)))
    return out


def tracks(tag):
    out = {}
    for f in sorted(os.listdir(O + tag)):
        if not f.endswith('.npz'):
            continue
        z = np.load(O + tag + '/' + f)
        t0 = time.time()
        p = paths(z['m'].astype(float), float(z['fps']))
        out[f[:-4]] = p
        print(f[:-4], len(p), 'paths, g %.2f' % (np.median([q['g'] for q in p]) if p else 0), '%.0fs' % (time.time() - t0), flush=True)
    json.dump(out, open(O + tag + '/tracks.json', 'w'))
    print(sum(map(len, out.values())), 'paths')


def crops(tag, name, n=2400):
    from data import Out, cutout
    rng = np.random.default_rng(0)
    TR = json.load(open(O + tag + '/tracks.json'))
    src = clips.sources()
    want = {}
    for k, P in TR.items():
        m = np.load(O + tag + '/' + k + '.npz')
        fps, m = float(m['fps']), m['m']
        fr = np.unique(m[:, 0])
        for p in P:
            on = {m[i, 0]: i for i in p['i']}
            f0, f1 = min(on), max(on)
            for f in fr[(fr >= f0) & (fr <= f1)]:
                T = f / fps * 30 - p['t0']
                x, y = float(np.polyval(p['wx'], T)), float(np.polyval(p['wy'], T))
                q = float(m[on[f], 4]) if f in on else 0.
                if f in on:
                    x, y = float(m[on[f], 1]), float(m[on[f], 2])
                want.setdefault(k, {}).setdefault(int(f), []).append((x, y, p['r'], q))
    o = Out(name, int(n))
    # weak marks are worth more than strong ones: they get picked first
    A = [(q[3] + .3 * rng.random(), k, f) for k, F in want.items() for f, L in F.items() for q in [min(L, key=lambda q: q[3])]]
    A.sort()
    per, take = {}, {}
    for _, k, f in A:
        if per.get(k, 0) < 220 and sum(map(len, take.values())) < n and all(abs(f - g) > 1 for g in take.get(k, [])):
            per[k] = per.get(k, 0) + 1
            take.setdefault(k, []).append(f)
    for k, F in sorted(take.items()):
        fps = float(cv2.VideoCapture(src[k]['path']).get(cv2.CAP_PROP_FPS)) or 30
        for f, fr, q in clips.windows(src[k]['path'], F, fps):
            z = np.stack([clips.pack(a) for a in fr])
            L = want[k].get(f)
            if not L:
                continue
            # a gap in the path: a ball is expected there, but nobody saw it. Not taught as a ball, only left out
            lab = [(0, x, y, 2 * r, 2 * r, 'ball' if p > 0 else 'unclear') for x, y, r, p in L]
            c = min((l for l in L if l[3] > 0), key=lambda l: l[3], default=L[0])
            o.add(*cutout(z, c[0] + rng.uniform(-70, 70), c[1] + rng.uniform(-70, 70), lab), clip=k, frame=int(f), light=clips.light(src[k]['light']))
        print(k, len(F), o.k, flush=True)
    o.close()


if __name__ == '__main__':
    clips.low()
    dict(marks=marks, tracks=tracks, crops=crops)[sys.argv[1]](*sys.argv[2:])
