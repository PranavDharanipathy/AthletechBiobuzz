"""the test that decides: real frames of the dev videos

    python -I evaluate.py refs                 speed, size, a colour-made centre for every checked ball (no net involved)
    python -I evaluate.py run TAG [WEIGHTS]    marks of a net on every dev frame -> runs/TAG/dev.json
    python -I evaluate.py score TAG [TAG2 ..]  recall at 0.5 / 1 / 2 false marks a frame, by light, speed, size, clip; TAG against the others, paired

What counts: checked moving balls (balls_checked.tsv) plus balls found later by looking (judged.jsonl). False = judged "no" or not judged yet.
Marks on resting POLLEN, on boxes with several balls and on doubtful things count as nothing.
"""
import collections, glob, json, os, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import cv2, numpy as np
import clips

RUNS = clips.T + 'runs/'
JUDGED = clips.T + 'judged.jsonl'


def dev(which='dev'):
    src = {k: dict(set='new') for k in clips.train2()} if which == 'new' else clips.sources()
    for f in sorted(glob.glob(clips.T + ('real2/*.json' if which == 'new' else 'real/*.json'))):
        k = os.path.basename(f)[:-5]
        if k in src and src[k]['set'] == which:
            a = np.load(f[:-5] + '.npy', mmap_mode='r')
            for i, d in enumerate(json.load(open(f))):
                yield d, a[i]


def moment(z, x, y, w, h):
    """how much yellower than both neighbours: its middle"""
    H, W = z.shape[1] * 2 // 3, z.shape[2]
    cb = z[1:4, H:, :W // 2].astype(np.float32)
    q = (np.minimum(cb[0], cb[2]) - cb[1]).clip(0)
    R = int(max(w, h) / 4 + 3)
    x0, y0 = max(0, int(x / 2) - R), max(0, int(y / 2) - R)
    q = q[y0:int(y / 2) + R + 1, x0:int(x / 2) + R + 1]
    if not q.size or q.max() < 8:
        return None
    q = (q - .3 * q.max()).clip(0, .4 * q.max())
    yy, xx = np.mgrid[:q.shape[0], :q.shape[1]] + .5
    return [float((x0 + (q * xx).sum() / q.sum()) * 2), float((y0 + (q * yy).sum() / q.sum()) * 2)]


def refs(which='dev'):
    out, tr = {}, {}
    for d, z in dev(which):
        c = d['clip']
        if c not in tr:
            f = clips.V + 'tracks/' + c + '.json'
            tr[c] = json.load(open(f)) if os.path.exists(f) else None
        for i, x, y, w, h, l in d['lab']:
            if l != 'ball':
                continue
            o = dict(ref=moment(z, x, y, w, h), size=min(w, h) * 1920 / z.shape[2], speed=None)
            j = tr[c]
            for t in (j['tracks'] if j else []):
                P = t['pts']
                for n, p in enumerate(P):
                    if p[0] == d['frame'] and abs(p[1] - x) < 6 and abs(p[2] - y) < 6:
                        a, b = P[max(0, n - 1)], P[min(len(P) - 1, n + 1)]
                        tm = j['times']
                        dt = tm[b[0]] - tm[a[0]] if b[0] < len(tm) else (b[0] - a[0]) / j['fps']
                        if dt > 0:
                            o['speed'] = float(np.hypot(b[1] - a[1], b[2] - a[2]) / dt / 30 / max(4, min(w, h)))
            out[str(i)] = o
    json.dump(out, open(clips.T + 'refs_%s.json' % which, 'w'))
    print(len(out), 'balls,', sum(o['speed'] is not None for o in out.values()), 'with a speed,', sum(o['ref'] is not None for o in out.values()), 'with a centre')


def load(tag, weights=None):
    import torch
    if tag.startswith('proto'):
        # the research nets: 12 channels in, other channel order out
        sys.path.insert(0, os.environ['PROTO'])
        import nets
        m = nets.StreakNet().cuda().eval()
        m.load_state_dict(torch.load(clips.R + 'vision/data/detector/streak_%s.pt' % tag.split(':')[1], weights_only=True))
        bg = 'nobg' not in tag

        def f(x, z=None):
            b = z if bg else x[:, 3:6] * 0
            o = m(torch.cat([x, b], 1))
            return torch.cat([o[:, :3], o[:, 7:9], o[:, :1] * 0 - 9], 1)
        f.bg = bg
        return f
    from ballnet import StreakNet, split
    a = RUNS + tag + '/args.json'
    m = StreakNet(json.load(open(a)).get('size', 's') if os.path.exists(a) else 's').cuda().eval().to(memory_format=torch.channels_last)
    m.load_state_dict(torch.load(weights or RUNS + tag + '/ema.pt', weights_only=True))
    return lambda x, z=None: m(*split(x))


def marks(f, z, floor=.03, k=60):
    """packed frames (3, H * 3 / 2, W) -> list of dicts for the fly and the rest map"""
    import torch, torch.nn.functional as F
    from ballnet import decode, FLY, REST
    x = torch.from_numpy(clips.unpack(np.ascontiguousarray(z[1:4] if len(z) == 5 else z))).cuda().float() / 255
    x = x.reshape(1, 9, *x.shape[-2:])
    H, W = x.shape[2:]
    x = F.pad(x, (0, -W % 32, 0, -H % 32), 'replicate')
    b = None
    if len(z) == 5 and getattr(f, 'bg', False):
        y = torch.from_numpy(clips.unpack(np.asarray(z[[0, 4]]))).cuda().float() / 255
        b = F.pad(torch.cat([x.view(1, 3, 3, *x.shape[2:])[0], F.pad(y, (0, -W % 32, 0, -H % 32), 'replicate')]).median(0)[0][None], (0, 0))
    with torch.no_grad(), torch.autocast('cuda', torch.bfloat16):
        o = f(x, b)
    out = []
    for ch in (FLY, REST):
        d = {q: v[0].cpu().numpy() for q, v in decode(o, k, ch).items()}
        i = np.nonzero((d['p'] > floor) & (d['x'] < W + 4) & (d['y'] < H + 4))[0]
        out.append([{q: round(float(d[q][j]), 3) for q in d} for j in i])
    return out


def run(tag, weights=None, which='dev'):
    f = load(tag, weights)
    out = {}
    for d, z in dev(which):
        out[d['file']] = marks(f, np.asarray(z))
    os.makedirs(RUNS + tag.replace(':', '_'), exist_ok=True)
    json.dump(out, open(RUNS + tag.replace(':', '_') + '/%s.json' % which, 'w'))
    print(tag, len(out), 'frames')


def judged():
    """later lines win"""
    o = {}
    if os.path.exists(JUDGED):
        for l in open(JUDGED):
            q = json.loads(l)
            o[q['key']] = q
    by = collections.defaultdict(list)
    for q in o.values():
        by[q['file']].append(q)
    return by


def truth(which='dev'):
    """file -> balls [(id, x, y, w, h)], neutral boxes, no boxes"""
    J, T = judged(), {}
    rf = json.load(open(clips.T + 'refs_%s.json' % which))
    for d, z in dev(which):
        B, N, No = [], [], []
        for i, x, y, w, h, l in d['lab']:
            if l == 'ball':
                r = rf[str(i)]
                B.append(dict(id=str(i), x=x, y=y, w=w, h=h, size=r['size'], speed=r['speed'], ref=r['ref'], new=False))
            elif l in ('no', 'nectar'):
                No.append((x, y, w, h))
            else:
                N.append((x, y, w, h))
        k = 1920 / z.shape[2]
        for q in J.get(d['file'], []):
            if q['v'] == 'fly':
                if not any(np.hypot(q['x'] - b['x'], q['y'] - b['y']) < max(8, max(b['w'], b['h']) / 2) for b in B):
                    s = max(8, 2 * q['r'])
                    B.append(dict(id=q['key'], x=q['x'], y=q['y'], w=s, h=s, size=s * k, speed=None, ref=None, new=True))
            elif q['v'] in ('rest', 'unsure', 'multi'):
                s = max(16, 2.4 * q['r'])
                N.append((q['x'], q['y'], s, s))
            else:
                No.append((q['x'], q['y'], 12, 12))
        T[d['file']] = dict(balls=B, neutral=N, no=No, clip=d['clip'], light=d['light'])
    return T


def match(M, T):
    """every ball's best score, the false marks, every mark that fits nothing known"""
    rows, false, open_ = [], [], []
    for f, t in T.items():
        P = M[f][0]
        free = np.ones(len(P), bool)
        xy = np.array([(q['x'], q['y']) for q in P]).reshape(-1, 2)
        p = np.array([q['p'] for q in P])
        # the first labels' boxes often hold only the part of a ball that left its old place: a mark whose ball covers the label is right too
        rad = np.array([.95 * min(q['r'], 45) for q in P])
        for b in sorted(t['balls'], key=lambda b: b['new']):
            d = np.hypot(*(xy - (b['x'], b['y'])).T) if len(P) else np.zeros(0)
            lim = np.maximum(max(8, max(b['w'], b['h']) / 2), rad)
            ok = (d < lim) & free
            i = int(np.argmax(np.where(ok, p, -1))) if ok.any() else -1
            r = dict(b, file=f, clip=t['clip'], light=t['light'], p=0., err=None)
            if i >= 0:
                r['p'] = float(p[i])
                r['m'] = P[i]
                if b['ref']:
                    r['err'] = float(np.hypot(P[i]['x'] - b['ref'][0], P[i]['y'] - b['ref'][1]))
                free &= ~(d < lim)
            rows.append(r)
        for i in np.nonzero(free)[0]:
            x, y = xy[i]
            if any(abs(x - a) < w / 2 + 6 and abs(y - b) < h / 2 + 6 for a, b, w, h in t['neutral']):
                continue
            k = any(abs(x - a) < w / 2 + 6 and abs(y - b) < h / 2 + 6 for a, b, w, h in t['no'])
            false.append((float(p[i]), f, P[i], k))
            if not k:
                open_.append((float(p[i]), f, P[i]))
    return rows, false, open_


def at(false, n, per):
    s = sorted((q[0] for q in false), reverse=True)
    k = int(per * n)
    return max(.03, s[k]) if k < len(s) else .03


GLARE = clips.T + 'glare_ids.json'     # balls in glare, picked by eye out of the 108 with the most blown-out pixels round them
GLARE = set(json.load(open(GLARE))) if os.path.exists(GLARE) else set()


def hardness(r):
    c = r['clip'][:11]
    return 'glare' if r['id'] in GLARE or c == 'DnMONDSvPd8' else 'warm lamps' if c in ('8sWHOID8hF8', '9H1gg_0h4Tw') else 'ordinary'


def groups(r):
    yield 'hard', hardness(r)
    s = r['speed']
    yield 'light', r['light']
    yield 'speed', 'unknown' if s is None else '<.5' if s < .5 else '.5-1' if s < 1 else '1-2' if s < 2 else '>2'
    yield 'size', '<12' if r['size'] < 12 else '12-18' if r['size'] < 18 else '18-27' if r['size'] < 27 else '>27'
    yield 'clip', r['clip'][:11]


def paired(A, B, seed=0):
    """difference of recall, 95 % by video, and the sign test on balls only one of them has"""
    vid = collections.defaultdict(list)
    for (r, a), (_, b) in zip(A, B):
        vid[r['clip'][:11]].append((a, b))
    v = [np.array(q, float) for q in vid.values()]
    rng = np.random.default_rng(seed)
    bo = []
    for _ in range(4000):
        z = np.concatenate([v[i] for i in rng.integers(0, len(v), len(v))])
        bo.append((z[:, 0] - z[:, 1]).mean())
    z = np.concatenate(v)
    n10, n01 = int(((z[:, 0] > z[:, 1])).sum()), int((z[:, 0] < z[:, 1]).sum())
    from scipy.stats import binomtest
    return (z[:, 0] - z[:, 1]).mean(), np.percentile(bo, [2.5, 97.5]), n10, n01, binomtest(n10, max(1, n10 + n01)).pvalue


def score(tags, which='dev', pers=(.5, 1, 2)):
    T = truth(which)
    n = len(T)
    R = {}
    for t in tags:
        M = json.load(open(RUNS + t.replace(':', '_') + '/%s.json' % which))
        R[t] = match(M, T)
    for t in tags:
        rows, false, op = R[t]
        print('== %s: %d frames, %d moving balls (%d found by looking later)' % (t, n, len(rows), sum(r['new'] for r in rows)))
        print('  p >=   ' + '  '.join('%.1f: recall %.3f, false %.2f a frame' % (q, np.mean([r['p'] >= q for r in rows]), sum(f[0] >= q for f in false) / n) for q in (.1, .2, .3, .5, .7)))
        for per in pers:
            th = at(false, n, per)
            hit = [r['p'] >= th for r in rows]
            old = [h for h, r in zip(hit, rows) if not r['new']]
            un = sum(q[0] >= th for q in op)
            print('  %.1f false a frame (thr %.2f, %d of %d marks not judged): recall %.3f, on the first labels %.3f' % (per, th, un, sum(q[0] >= th for q in false), np.mean(hit), np.mean(old)))
            if per == 1:
                g = collections.defaultdict(list)
                for r, h in zip(rows, hit):
                    for k in groups(r):
                        g[k].append(h)
                for kind in ('hard', 'light', 'speed', 'size', 'clip'):
                    print('    %-5s' % kind, '  '.join('%s %.2f (%d)' % (k[1], np.mean(v), len(v)) for k, v in sorted(g.items()) if k[0] == kind))
                e = np.array([r['err'] for r, h in zip(rows, hit) if h and r['err'] is not None])
                print('    centre against the colour centre: median %.2f, p90 %.2f px (%d)' % (np.median(e), np.percentile(e, 90), len(e)))
    a = tags[0]
    for b in tags[1:]:
        for per in pers:
            ta, tb = at(R[a][1], n, per), at(R[b][1], n, per)
            d, ci, x, y, p = paired([(r, r['p'] >= ta) for r in R[a][0]], [(r, r['p'] >= tb) for r in R[b][0]])
            print('%s - %s at %.1f: %+.3f [%+.3f %+.3f by video], only one has it %d : %d, p %.3f' % (a, b, per, d, *ci, x, y, p))
            for h in ('ordinary', 'warm lamps', 'glare'):
                A, B_ = ([(r, r['p'] >= th) for r in R[t][0] if hardness(r) == h] for t, th in ((a, ta), (b, tb)))
                print('      %-10s %d balls: %.3f against %.3f, only one has it %d : %d' % (h, len(A), np.mean([q[1] for q in A]), np.mean([q[1] for q in B_]), sum(x[1] and not y[1] for x, y in zip(A, B_)), sum(y[1] and not x[1] for x, y in zip(A, B_))))


def rest(tag):
    """the resting map against the still balls of the whole-labelled dev frames (eval/labels: s still, d carried or rolling, g NECTAR)"""
    import csv
    M, B, n = json.load(open(RUNS + tag + '/dev.json')), collections.defaultdict(list), 0
    L = clips.R + 'vision/eval/labels/'
    for r in csv.DictReader(open(L + 'balls.tsv', encoding='utf8'), delimiter='\t'):
        B[r['file']].append(r)
    F = [r['file'] for r in csv.DictReader(open(L + 'frames.tsv', encoding='utf8'), delimiter='\t') if r['set'] == 'dev']
    for th in (.2, .3, .5, .7):
        hit = got = false = 0
        for f in F:
            P = [m for m in M[f][1] if m['p'] >= th] if f in M else []
            use = [False] * len(P)
            for r in B[f]:
                x, y, k = float(r['x']), float(r['y']), None
                for i, m in enumerate(P):
                    if np.hypot(m['x'] - x, m['y'] - y) < max(8, .8 * min(m['r'], 45)):
                        use[i] = True
                        k = i
                if r['what'] == 's':
                    got += 1
                    hit += k is not None
            false += len(P) - sum(use)
        print('  resting map at %.1f: %d of %d still balls, %.2f marks a frame on nothing labelled' % (th, hit, got, false / len(F)))


if __name__ == '__main__':
    clips.low()
    k, a = sys.argv[1], sys.argv[2:]
    dict(refs=refs, run=run, rest=rest, score=lambda *t: score(list(t)))[k](*a)
