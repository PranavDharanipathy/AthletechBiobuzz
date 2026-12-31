"""labelling by eye: which frames, the pictures to look at, the label files. Pictures go to data/eval (never tracked).

    python -I label.py pick             frames.tsv (once) + 5 real neighbours of each
    python -I label.py full A B         whole frames A..B, 1920 wide, nothing drawn on them (first look, blind)
    python -I label.py cand             candidates of every kind for the second look
"""
import csv, json, os, random, sys
from pathlib import Path

import cv2
import numpy as np

HERE = Path(__file__).resolve().parent
sys.path[:0] = [str(HERE.parent / 'train'), str(HERE.parent)]
LAB = HERE / 'labels'
PIC = HERE.parent / 'data' / 'eval'
COLS = 'i file set clip kind frame w h fps light camera use'.split()


def low():
    import ctypes
    ctypes.windll.kernel32.SetPriorityClass(ctypes.windll.kernel32.GetCurrentProcess(), 0x4000)
    cv2.setNumThreads(3)


def read(p):
    return list(csv.DictReader(open(p, encoding='utf8'), delimiter='\t'))


def frames():
    return read(LAB / 'frames.tsv')


def pick(n=100, share=.7, gap=20):
    """dev from the videos the trainer promised not to train on. Random with a fixed seed, spread over videos"""
    import clips
    src, man = clips.sources(), clips.manifest()
    rng = random.Random(20261230)
    rows = []
    for which in ('dev', 'hold'):
        by = {}
        for f, d in sorted(man.items()):
            if src[d['clip']]['set'] == which:
                by.setdefault(d['clip'][:11], {}).setdefault(d['kind'], []).append(d)
        got = []
        order = sorted(by)
        rng.shuffle(order)
        for v in by.values():
            for k in v.values():
                rng.shuffle(k)
        while len(got) < n:
            for v in order:
                if len(got) >= n:
                    break
                kinds = ('flight', 'spread') if rng.random() < share else ('spread', 'flight')
                for k in kinds:
                    q = [d for d in by[v].get(k, []) if all(d['clip'] != g['clip'] or abs(d['frame'] - g['frame']) > gap for g in got)]
                    if q:
                        got.append(q[0])
                        by[v][k].remove(q[0])
                        break
        rows += [(which, d) for d in sorted(got, key=lambda d: (d['clip'], d['frame']))]
    (PIC / 'frames').mkdir(parents=True, exist_ok=True)
    out = []
    todo = {}
    for i, (which, d) in enumerate(rows):
        out.append([i, d['file'], which, d['clip'], d['kind'], d['frame'], d['w'], d['h'], d['fps'], clips.light(src[d['clip']].get('light', '')), src[d['clip']].get('camera', ''), ''])
        todo.setdefault(d['clip'], {})[d['frame']] = i
    for clip, want in todo.items():
        done = set()
        for f, fr, q in clips.windows(src[clip]['path'], want, float(out[next(iter(want.values()))][8])):
            i = want[f]
            done.add(f)
            out[i][11] = ' '.join(map(str, q))
            for k, im in enumerate(fr):
                cv2.imwrite(str(PIC / 'frames' / f'{i:03d}_{k}.jpg'), im, [cv2.IMWRITE_JPEG_QUALITY, 98, cv2.IMWRITE_JPEG_SAMPLING_FACTOR, cv2.IMWRITE_JPEG_SAMPLING_FACTOR_444])
        print(clip, len(done), 'of', len(want), 'missing', sorted(set(want) - done), flush=True)
    LAB.mkdir(exist_ok=True)
    with open(LAB / 'frames.tsv', 'w', encoding='utf8', newline='\n') as f:
        f.write('\t'.join(COLS) + '\n')
        f.writelines('\t'.join(map(str, r)) + '\n' for r in out)


def five(i):
    return [cv2.imread(str(PIC / 'frames' / f'{int(i):03d}_{k}.jpg')) for k in range(5)]


def full(a, b):
    d = PIC / 'full'
    d.mkdir(exist_ok=True)
    for r in frames()[int(a):int(b) + 1]:
        im = cv2.imread(str(PIC / 'frames' / f"{int(r['i']):03d}_2.jpg"))
        s = 1920 / im.shape[1]
        if s != 1:
            im = cv2.resize(im, None, fx=s, fy=s, interpolation=cv2.INTER_CUBIC)
        cv2.imwrite(str(d / f"{int(r['i']):03d}.jpg"), im, [cv2.IMWRITE_JPEG_QUALITY, 92])


def look1():
    out = {}
    for l in open(LAB / 'look1.txt', encoding='utf8'):
        if l[0].isdigit():
            i, _, q = l.partition(':')
            out[int(i)] = [(*map(float, w.rstrip('?').split(',')), w[-1] == '?') for w in q.split()]
    return out


def ncb(im):
    """how yellow: below the neutral blue-difference, half size"""
    h, w = im.shape[0] // 2, im.shape[1] // 2
    return 128 - cv2.cvtColor(cv2.resize(im, (w, h), interpolation=cv2.INTER_AREA), cv2.COLOR_BGR2YCrCb)[..., 2].astype(np.int16)


def blobs(m, lo, s):
    """compact spots of a map: x, y, w, h in the frame's px"""
    b = (cv2.GaussianBlur(m.clip(0, 255).astype(np.uint8), (3, 3), 0) > lo).astype(np.uint8)
    n, _, st, ce = cv2.connectedComponentsWithStats(b, connectivity=8)
    for (x, y, w, h, a), c in zip(st[1:], ce[1:]):
        if a >= max(5, 14 * s * s) and max(w, h) <= 75 * s and a >= .35 * w * h and max(w, h) <= 4 * min(w, h) + 2:
            yield float(c[0] * 2 + 1), float(c[1] * 2 + 1), w * 2, h * 2


def cand():
    """every spot anything found: today's net at p .05, yellow that moves, yellow that lies still and is round, my first look"""
    from shotcam import net
    from shotcam.types import Frame
    eyes = net.Eyes(device='cuda:0')
    L1, out = look1(), []
    for r in frames():
        i, W, H = int(r['i']), int(r['w']), int(r['h'])
        k = 1920 / W
        im = five(i)
        raw = [Frame(n, n / 30, n / 30, 'arrival', open(PIC / 'frames' / f'{i:03d}_{n + 1}.jpg', 'rb').read()) for n in range(3)]
        ev = eyes.evidence(raw, (0, 0, W, H))
        got = []

        def add(x, y, w, h, src, p=0.0):
            for g in got:
                if np.hypot(g[0] - x, g[1] - y) * k < 9:
                    g[4] += src if src not in g[4] else ''
                    g[5] = max(g[5], p)
                    return
            got.append([x, y, w, h, src, p])

        for x, y, sure in L1.get(i, []):
            add(x / k, y / k, 24 / k, 24 / k, 'e')
        for x, y, rad, l in peaks(ev, 1, float(np.log(.05 / .95)) - net.BASE):
            if x < W and y < H:
                add(x, y, 2 * rad, 2 * rad, 'n', float(1 / (1 + np.exp(-(l + net.BASE)))))
        y = [ncb(q) for q in im[1:4]]
        s = 1 / k
        for q in blobs(np.minimum(y[1] - y[0], y[1] - y[2]), 10, s):
            add(*q, 'm')
        for q in blobs(y[1], 34, s):
            if .55 < q[2] / q[3] < 1.8:
                add(*q, 'y')
        out += [[i, j, *(round(v, 1) for v in g[:4]), g[4], round(g[5], 3)] for j, g in enumerate(got)]
    with open(PIC / 'cand.tsv', 'w', newline='\n') as f:
        f.write('i\tj\tx\ty\tw\th\tsrc\tp\n')
        f.writelines('\t'.join(map(str, q)) + '\n' for q in out)
    import collections
    print(len(out), collections.Counter(q[6] for q in out))


def chosen():
    """second look: my first look, marks of the net from .3, everything yellow that moves. Numbered 0.. in this order"""
    q = [r for r in read(PIC / 'cand.tsv') if 'e' in r['src'] or 'm' in r['src'] or float(r['p']) >= .3]
    return [dict(r, n=n) for n, r in enumerate(q)]


def sheets(cols=5, rows=8, T=120, Q=None, name='look2'):
    """t-1, t, t+1 of every chosen spot at 2x and more. The source isn't written on it"""
    d = PIC / name
    d.mkdir(exist_ok=True)
    fr, last, im = frames(), -1, None
    Q = Q or chosen()
    for a in range(0, len(Q), cols * rows):
        page = np.full((rows * (T + 16), cols * (3 * T + 8), 3), 40, np.uint8)
        for c, r in enumerate(Q[a:a + cols * rows]):
            i = int(r['i'])
            if i != last:
                last, im = i, five(i)[1:4]
            k = 1920 / int(fr[i]['w'])
            R = max(28 / k, 1.1 * max(float(r['w']), float(r['h'])))
            M = np.float32([[T / 2 / R, 0, T / 2 - float(r['x']) * T / 2 / R], [0, T / 2 / R, T / 2 - float(r['y']) * T / 2 / R]])
            X, Y = c % cols * (3 * T + 8), c // cols * (T + 16)
            for j in range(3):
                page[Y + 16:Y + 16 + T, X + j * T:X + j * T + T] = cv2.warpAffine(im[j], M, (T, T), flags=cv2.INTER_CUBIC, borderValue=(90, 0, 90))
            page[Y + 16:Y + 16 + T, X + T] = page[Y + 16:Y + 16 + T, X + 2 * T] = 255
            cv2.putText(page, f"{r['n']}  f{i} {float(r['x']) * k:.0f},{float(r['y']) * k:.0f}", (X + 3, Y + 12), 0, .42, (255, 255, 255), 1, cv2.LINE_AA)
        cv2.imwrite(str(d / f'{a:04d}.jpg'), page, [cv2.IMWRITE_JPEG_QUALITY, 90])
    print(len(Q), 'spots', len(range(0, len(Q), cols * rows)), 'sheets')


def codes(name):
    out = {}
    for l in open(LAB / name, encoding='utf8'):
        if l[0] != '#':
            for w in l.split():
                a, b = w.split(':')
                if a in out:
                    raise ValueError(f'{name}: {a} twice')
                out[a] = b
    return {int(a): b for a, b in out.items()}


def disputed():
    """spots where the two looks disagree or one of them couldn't tell"""
    L1, L2, fr = look1(), codes('look2.txt'), frames()
    for q in chosen():
        c, k = L2.get(q['n'], 'n'), 1920 / int(fr[int(q['i'])]['w'])
        near = [u for x, y, u in L1.get(int(q['i']), []) if np.hypot(x - float(q['x']) * k, y - float(q['y']) * k) < 9]
        sure = 'e' in q['src'] and near and not near[0]
        if c == 'u' or sure != (c == 'f') and (sure or c == 'f'):
            yield q


def strips(name, Q, cols=2, rows=7, T=150, R0=36):
    """t-2 .. t+2, bigger, for the third look"""
    d = PIC / name
    d.mkdir(exist_ok=True)
    fr, last, im, Q = frames(), -1, None, list(Q)
    for a in range(0, len(Q), cols * rows):
        page = np.full((rows * (T + 16), cols * (5 * T + 10), 3), 40, np.uint8)
        for c, r in enumerate(Q[a:a + cols * rows]):
            i = int(r['i'])
            if i != last:
                last, im = i, five(i)
            k = 1920 / int(fr[i]['w'])
            R = max(R0 / k, 1.2 * max(float(r['w']), float(r['h'])))
            M = np.float32([[T / 2 / R, 0, T / 2 - float(r['x']) * T / 2 / R], [0, T / 2 / R, T / 2 - float(r['y']) * T / 2 / R]])
            X, Y = c % cols * (5 * T + 10), c // cols * (T + 16)
            for j in range(5):
                page[Y + 16:Y + 16 + T, X + j * T:X + j * T + T] = cv2.warpAffine(im[j], M, (T, T), flags=cv2.INTER_CUBIC, borderValue=(90, 0, 90))
                page[Y + 16:Y + 16 + T, X + j * T] = 255
            cv2.rectangle(page, (X + 2 * T, Y + 16), (X + 3 * T, Y + 15 + T), (0, 255, 0), 1)
            cv2.putText(page, f"{r['n']}  f{i} {float(r['x']) * k:.0f},{float(r['y']) * k:.0f}", (X + 3, Y + 12), 0, .42, (255, 255, 255), 1, cv2.LINE_AA)
        cv2.imwrite(str(d / f'{a:04d}.jpg'), page, [cv2.IMWRITE_JPEG_QUALITY, 90])
    print(name, len(Q), 'spots')


def third():
    strips('look3', disputed())


def missed():
    """spots nobody chose: weaker motion of yellow, weaker marks of the net. A sample of 280: how many balls did both looks miss?"""
    have, fr = {}, frames()
    for q in chosen():
        have.setdefault(int(q['i']), []).append((float(q['x']), float(q['y'])))
    out = []
    for r in fr:
        i, k = int(r['i']), 1920 / int(r['w'])
        y = [ncb(q) for q in five(i)[1:4]]
        for x, yy, w, h in blobs(np.minimum(y[1] - y[0], y[1] - y[2]), 5, 1 / k):
            if all(np.hypot(x - a, yy - b) * k > 14 for a, b in have.get(i, [])):
                out.append(dict(i=i, x=x, y=yy, w=w, h=h))
    for q in read(PIC / 'cand.tsv'):
        if .15 <= float(q['p']) < .3 and 'e' not in q['src'] and 'm' not in q['src']:
            out.append(q)
    n = len(out)
    out = sorted(random.Random(7).sample(out, min(280, n)), key=lambda q: int(q['i']))
    print(n, 'weaker spots')
    strips('missed', [dict(q, n=m) for m, q in enumerate(out)], cols=2, rows=7)


def colour_middle(y, x, yy, w, h):
    """middle of the yellow that is only here now; y: three half-size maps. None when it can't be told. Never the net's own mark"""
    m = np.minimum(y[1] - y[0], y[1] - y[2]).clip(0).astype(np.float32)
    R = int(max(w, h) / 4 + 4)
    X, Y = int(x / 2), int(yy / 2)
    a, b = max(0, X - R), max(0, Y - R)
    q = m[b:Y + R + 1, a:X + R + 1]
    if not q.size or q.max() < 9:
        return None
    n, lab, st, _ = cv2.connectedComponentsWithStats((q > .35 * q.max()).astype(np.uint8), connectivity=8)
    if n < 2:
        return None
    # the piece nearest to the spot
    d = [np.hypot(*(np.argwhere(lab == k) - [Y - b, X - a]).T).min() for k in range(1, n)]
    k = 1 + int(np.argmin(d))
    if d[k - 1] > 4 or st[k][4] < 4:
        return None
    q = np.where(lab == k, (q - .3 * q.max()).clip(0, .4 * q.max()), 0)
    v, u = np.mgrid[:q.shape[0], :q.shape[1]] + .5
    return float((a + (q * u).sum() / q.sum()) * 2), float((b + (q * v).sum() / q.sum()) * 2), int(st[k][2] * 2), int(st[k][3] * 2)


WAIST = .94  # area / hull: touching pairs .79-.92, balls and streaks .945-.995 (30 looked at)


def whole_ball(y, x, yy):
    """the yellow round thing at a place in ONE picture (half-size map): centre and box, None when it isn't one compact thing. For balls that overlap their old place:
    what is 'only here now' is then a crescent at the edge"""
    R, X, Y = 36, int(x / 2), int(yy / 2)
    a, b = max(0, X - R), max(0, Y - R)
    q = cv2.GaussianBlur(y[b:Y + R + 1, a:X + R + 1].clip(0).astype(np.float32), (3, 3), 0)
    v = q[max(0, Y - b - 2):Y - b + 3, max(0, X - a - 2):X - a + 3]
    if not v.size or v.max() < 20:
        return None
    n, lab, st, ce = cv2.connectedComponentsWithStats((q > .55 * v.max()).astype(np.uint8), connectivity=4)
    near = lab[max(0, Y - b - 2):Y - b + 3, max(0, X - a - 2):X - a + 3]
    k = np.bincount(near[near > 0], minlength=1).argmax() if (near > 0).any() else 0
    if not k:
        return None
    l, t, w, h, area = st[k]
    if l == 0 or t == 0 or l + w >= q.shape[1] or t + h >= q.shape[0] or max(w, h) > 2.2 * min(w, h) or not .62 < area / (w * h) < .95:
        return None
    big = (cv2.GaussianBlur(cv2.resize((lab == k).astype(np.float32), None, fx=4, fy=4, interpolation=cv2.INTER_LINEAR), (0, 0), 3) > .5).astype(np.uint8)
    c = max(cv2.findContours(big, cv2.RETR_EXTERNAL, cv2.CHAIN_APPROX_NONE)[0], key=cv2.contourArea)
    solid = cv2.contourArea(c) / cv2.contourArea(cv2.convexHull(c))
    if solid < WAIST:       # a waist: two balls that touch
        return None
    return float((a + l + w / 2) * 2), float((b + t + h / 2) * 2), int(w * 2), int(h * 2)


def final():
    """balls.tsv: every spot that isn't plain 'no POLLEN', px of the clip's own frame"""
    fr, L2, L3, last = frames(), codes('look2.txt'), codes('look3.txt'), -1
    crescents = 0
    out = []
    todo = [(q, L3.get(q['n'], L2.get(q['n'], 'n'))) for q in chosen()]
    for f in sorted(LAB.glob('more_*.tsv')):        # spots a later net brought up, one look
        c = codes(f.stem + '.txt')
        todo += [(dict(q, src='n', n=-1), c.get(int(q['n']), 'n')) for q in read(f)]
    for q, c in sorted(todo, key=lambda t: int(t[0]['i'])):
        i = int(q['i'])
        x, y, w, h = (float(q[k]) for k in 'xywh')
        how = 'colour' if 'e' not in q['src'] and q['src'][0] == 'm' else 'eye' if 'e' in q['src'] else 'net'
        if c == 'n':
            continue
        if c == 'f':
            if i != last:
                last, maps = i, [ncb(z) for z in five(i)[1:4]]
            m = colour_middle(maps, x, y, w, h)
            full = whole_ball(maps[1], x, y)
            if m and full and m[2] * m[3] < .5 * full[2] * full[3]:
                crescents += 1
                m = full
            twin = [r for r in out if m and r[0] == i and r[3] == 'f' and np.hypot(r[4] - m[0], r[5] - m[1]) < 6]
            if twin:        # two touching balls make one patch: both keep the place I pointed at
                twin[0][4:9] = [*twin[0].pop(), 'eye']
            elif m:
                keep = (round(x, 1), round(y, 1), round(w), round(h))
                (x, y, w, h), how = m, 'colour'
                out.append([i, fr[i]['file'], fr[i]['set'], c, round(x, 1), round(y, 1), w, h, how, 1 if q['n'] < 0 else 3 if q['n'] in L3 else 2, keep])
                continue
        out.append([i, fr[i]['file'], fr[i]['set'], c, round(x, 1), round(y, 1), round(w), round(h), how, 1 if q['n'] < 0 else 3 if q['n'] in L3 else 2])
    out = [r[:10] for r in out]
    with open(LAB / 'balls.tsv', 'w', encoding='utf8', newline='\n') as f:
        f.write('i\tfile\tset\twhat\tx\ty\tw\th\tcentre\tlooks\n')
        f.writelines('\t'.join(map(str, r)) + '\n' for r in out)
    import collections
    print(len(out), collections.Counter((r[2], r[3]) for r in out))
    print(crescents, 'crescents replaced by the whole ball')
    print('flying balls, centre from', collections.Counter(r[8] for r in out if r[3] == 'f'))


def peaks(ev, n, floor):
    """marks of one frame: x, y, radius, L"""
    L = ev.L[n].astype(np.float32)
    top = cv2.dilate(L, np.ones((3, 3), np.uint8))
    for j, i in zip(*np.nonzero((L == top) & (L > floor))):
        yield ev.x0 + (i + .5) * ev.stride + float(ev.dx[n, j, i]), ev.y0 + (j + .5) * ev.stride + float(ev.dy[n, j, i]), float(ev.rad[n, j, i]), float(L[j, i])


if __name__ == '__main__':
    low()
    dict(pick=pick, full=full, cand=cand, sheets=sheets, third=third, missed=missed, final=final)[sys.argv[1]](*sys.argv[2:])
