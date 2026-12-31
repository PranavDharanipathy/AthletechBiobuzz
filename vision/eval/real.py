"""numbers on real footage, only through eval/split.py: dev = the 18 videos the trainer leaves alone, hold = with a flag and a line in hold_log.tsv.
The truth is what I saw (labels/), never a net's mark. Everything a net says that isn't a labelled flying ball counts as false, resting balls too."""
import csv, gc, json, math
from collections import defaultdict
from pathlib import Path

import cv2
import numpy as np

from eval import split
from shotcam import net

HERE = Path(__file__).resolve().parent
VISION = HERE.parent
LAB, PIC = HERE / 'labels', VISION / 'data' / 'eval'
V = VISION / 'data' / 'videos'
FLOOR = .05


def rows(p):
    with open(p, encoding='utf8') as f:
        return list(csv.DictReader(f, delimiter='\t'))


def wilson(k, n, z=1.96):
    if not n:
        return 0., 1.
    p = k / n
    m, s = (p + z * z / 2 / n) / (1 + z * z / n), z * math.sqrt(p * (1 - p) / n + z * z / 4 / n / n) / (1 + z * z / n)
    return max(0., m - s), min(1., m + s)


def by_video(groups, stat, n=2000, seed=0):
    """95 % range of stat(list of items) when whole videos are drawn, not single balls: balls of one video are alike"""
    g, r = [q for q in groups.values() if len(q)], np.random.default_rng(seed)
    if len(g) < 2:
        return float('nan'), float('nan')
    out = [stat([x for i in r.integers(0, len(g), len(g)) for x in g[i]]) for _ in range(n)]
    return tuple(float(v) for v in np.nanpercentile(out, [2.5, 97.5]))


def maps(eyes, tri):
    """three packed frames (Y over Cb | Cr, clips.pack) -> the net's maps, whole picture"""
    H, W = tri.shape[1] * 2 // 3, tri.shape[2]
    y = tri[:, :H]
    c = np.concatenate([np.stack([t[H:, :W // 2], t[H:, W // 2:]]) for t in tri])
    p, q = -H % 32, -W % 32
    y = np.pad(y, ((0, 0), (0, p), (0, q)), 'edge')
    c = np.pad(c, ((0, 0), (0, p // 2), (0, q // 2)), 'edge')
    return eyes.maps(np.ascontiguousarray(y)[None], np.ascontiguousarray(c)[None]).astype(np.float32), H, W


def peaks(o, H, W, floor=FLOOR):
    """marks of the flying map: [n, 4] x, y, radius, p"""
    L = o[0]
    top = cv2.dilate(L, np.ones((3, 3), np.uint8))
    j, i = np.nonzero((L == top) & (L > math.log(floor / (1 - floor))))
    x, y = (i + .5 + o[1][j, i]) * 4, (j + .5 + o[2][j, i]) * 4
    ok = (x < W) & (y < H) & (x > 0) & (y > 0)
    return np.column_stack([x, y, np.exp(o[3][j, i]), 1 / (1 + np.exp(-L[j, i]))])[ok]


def assign(P, balls, reach):
    """best mark for every ball, a mark serves one ball only. -> index per ball or -1"""
    out = np.full(len(balls), -1)
    if not len(P) or not len(balls):
        return out
    d = np.hypot(P[:, None, 0] - balls[None, :, 0], P[:, None, 1] - balls[None, :, 1])
    ok = d <= np.asarray(reach)[None]
    for i, b in sorted(zip(*np.nonzero(ok)), key=lambda q: d[q]):
        if out[b] < 0 and i not in out:
            out[b] = i
    return out


def frames200(which):
    """(row of frames.tsv, packed t-1 t t+1, labels of that frame)"""
    c = split._clips()
    if which == 'new':  # FOOTAGE's test videos of 12-30 (data/videos2): one look by one person, resting and rolling balls not complete
        D, L = VISION / 'data' / 'videos2', defaultdict(list)
        for b in rows(D / 'labels' / 'balls.tsv'):
            L[b['file']].append(b)
        for r in rows(D / 'labels' / 'frames.tsv'):
            if r['set'] == 'test':
                yield r, np.stack([c.pack(cv2.imread(str(D / 'frames' / r['file'].replace('_2.jpg', f'_{k}.jpg')))) for k in (1, 2, 3)]), L[r['file']]
        return
    F = [r for r in rows(LAB / 'frames.tsv') if r['set'] == which]
    split.only([r['clip'] for r in F], which)
    L = defaultdict(list)
    for b in rows(LAB / 'balls.tsv'):
        L[int(b['i'])].append(b)
    for r in F:
        i = int(r['i'])
        yield r, np.stack([c.pack(cv2.imread(str(PIC / 'frames' / f'{i:03d}_{k}.jpg'))) for k in (1, 2, 3)]), L[i]


def whole_frames(eyes, which, marks=None):
    """N2 and recall on every flying ball. marks: other people's marks {file: [n, 4]} instead of a net"""
    out = []
    for r, tri, labs in frames200(which):
        k = 1920 / int(r['w'])
        P = marks[r['file']] if marks else peaks(*maps(eyes, tri))
        xy = lambda w: np.array([[float(b['x']), float(b['y']), max(float(b['w']), float(b['h']))] for b in labs if b['what'] in w]).reshape(-1, 3)
        fly = xy('f')
        reach = np.maximum(8 / k, fly[:, 2] / 2)
        hit = assign(P, fly, reach)
        kind = np.full(len(P), 'n', object)
        for what in 'sgud':         # later wins: a spot I couldn't tell is nobody's fault
            q = xy(what)
            if len(q) and len(P):
                near = (np.hypot(P[:, None, 0] - q[None, :, 0], P[:, None, 1] - q[None, :, 1]) <= np.maximum(8 / k, q[None, :, 2] / 2)).any(1)
                kind[near] = what
        if len(fly) and len(P):     # a second mark on a ball that has one
            near = (np.hypot(P[:, None, 0] - fly[None, :, 0], P[:, None, 1] - fly[None, :, 1]) <= reach[None]).any(1)
            kind[near] = 'd'
        for b, i in enumerate(hit):
            if i >= 0:
                kind[i] = 'f'
        size = [min(float(b['w']), float(b['h'])) * k for b in labs if b['what'] == 'f']
        colour = [b['centre'] == 'colour' for b in labs if b['what'] == 'f']
        out.append(dict(file=r['file'], clip=r['clip'], light=r['light'], camera=r['camera'], k=k, P=P, kind=kind, size=size,
                        p=[float(P[i, 3]) if i >= 0 else 0. for i in hit], xy=fly[:, :2].tolist(),
                        err=[float(np.hypot(*(P[i, :2] - fly[b, :2]))) * k if i >= 0 and colour[b] else None for b, i in enumerate(hit)]))
    return out


def false_marks(R, th):
    """a frame's false marks at a threshold; 'can't tell' and second marks on a ball are left out and counted apart"""
    return [int(sum(1 for q, w in zip(r['P'], r['kind']) if q[3] >= th and w in 'nsg')) for r in R]


def checked(which):
    """N1: the scanner's checked single balls: (file, clip, light, id, x, y, w, h), and packed t-1 t t+1. hold frames are cut fresh into data/eval, never into the training folder"""
    c = split._clips()
    src, man = c.sources(), c.manifest()
    lab = {f: [b for b in L if b[5] == 'ball'] for f, L in c.labels().items()}
    want = defaultdict(dict)
    for f, L in lab.items():
        clip = man[f]['clip']
        if L and split.group(clip, src) == which:
            want[clip][man[f]['frame']] = f
    split.only(want, which, src)
    d = PIC / ('checked_' + which)
    d.mkdir(parents=True, exist_ok=True)
    for clip, W in sorted(want.items()):
        a, idx = d / (clip + '.npy'), d / (clip + '.json')
        if not idx.exists():
            got, files = [], []
            for n, fr, _ in c.windows(src[clip]['path'], W, float(man[next(iter(W.values()))]['fps'])):
                got.append(np.stack([c.pack(q) for q in fr[1:4]]))
                files.append(W[n])
            np.save(a, np.stack(got))
            idx.write_text(json.dumps(files))
        z = np.load(a, mmap_mode='r')
        for i, f in enumerate(json.loads(idx.read_text())):
            yield dict(file=f, clip=clip, light=c.light(src[clip].get('light', '')), balls=lab[f]), np.asarray(z[i])


def recall(eyes, which, reach=8.):
    """one dict a checked ball: best mark inside `reach` px of the checked centre"""
    from eval.label import colour_middle
    out = []
    for d, tri in checked(which):
        P = peaks(*maps(eyes, tri))
        H, W = tri.shape[1] * 2 // 3, tri.shape[2]
        cb = [128 - t[H:, :W // 2].astype(np.int16) for t in tri]
        for i, x, y, w, h, _ in d['balls']:
            m = colour_middle(cb, x, y, w, h)
            q = np.hypot(P[:, 0] - x, P[:, 1] - y) if len(P) else np.zeros(0)
            ok = np.flatnonzero(q <= reach)
            b = ok[np.argmax(P[ok, 3])] if len(ok) else -1
            out.append(dict(id=i, file=d['file'], clip=d['clip'], light=d['light'], x=x, y=y, w=w, h=h, p=float(P[b, 3]) if b >= 0 else 0., mark=P[b].tolist() if b >= 0 else None,
                            err=float(np.hypot(P[b, 0] - m[0], P[b, 1] - m[1])) if b >= 0 and m else None))
    return out


def flights(eyes, which):
    """the net on every picture of every real shot (labels/flights.tsv without those I called 'no shot'): best mark near the scanner's path"""
    c = split._clips()
    src = c.sources()
    ends = {r['k']: r['ends'] for r in rows(LAB / 'shots.tsv')}
    F = [r for r in rows(LAB / 'flights.tsv') if r['set'] == which and ends.get(r['k'], 'none') != 'none']
    split.only([r['clip'] for r in F], which, src)
    out = []
    for name in sorted({r['clip'] for r in F}):
        Q = [r for r in F if r['clip'] == name]
        with open(V / 'tracks' / (name + '.json')) as f:
            T = {(t['pts'][0][0], t['pts'][-1][0], t['pts'][0][1]): t['pts'] for t in json.load(f)['tracks']}
        want = defaultdict(list)
        for r in Q:
            r['p'] = []
            for q in T[(int(r['first']), int(r['last']), float(r['x0']))]:
                want[q[0]].append((r, q))
        for n, fr, _ in c.windows(src[name]['path'], want, float(Q[0]['fps'])):
            P = peaks(*maps(eyes, np.stack([c.pack(z) for z in fr[1:4]])))
            for r, q in want[n]:
                ok = np.hypot(P[:, 0] - q[1], P[:, 1] - q[2]) <= max(8, max(q[3], q[4]) / 2) if len(P) else np.zeros(0, bool)
                r['p'].append(float(P[ok, 3].max()) if ok.any() else 0.)
        out += [dict(clip=name, k=int(r['k']), p=r['p']) for r in Q]
    return out


def videos(R, key='clip'):
    g = defaultdict(list)
    for r in R:
        g[r[key][:11]].append(r)
    return g


def quiet(which, secs=4.4, most=8):
    """stretches without a labelled shot (1 s round each) -> clip, first frame, last frame, fps"""
    src, out = split._clips().sources(), []
    shot = defaultdict(list)
    ends = {r['k']: r['ends'] for r in rows(LAB / 'shots.tsv')}
    for r in rows(LAB / 'flights.tsv'):
        if ends.get(r['k'], 'none') != 'none':
            shot[r['clip']].append((int(r['first']), int(r['last'])))
    for name, s in sorted(src.items()):
        if s['set'] != which:
            continue
        cap = cv2.VideoCapture(s['path'])
        fps, n = cap.get(cv2.CAP_PROP_FPS), int(cap.get(cv2.CAP_PROP_FRAME_COUNT))
        k, free = int(secs * fps), []
        for a in range(0, n - k, k):
            if all(b < a - fps or f > a + k + fps for f, b in shot[name]):
                free.append((name, a, a + k, fps))
        out += [free[i] for i in np.unique(np.linspace(0, len(free) - 1, min(most, len(free))).astype(int))] if free else []
    split.only([q[0] for q in out], which, src)
    return out


def ghosts(eyes, which, name, floors=(4., 8.), spots=3, log=print):
    """the program's search where nobody shoots: made-up laptop and robot spots over real footage -> one row a stretch and spot. Goes on where it stopped"""
    src = split._clips().sources()
    (PIC / 'ghosts').mkdir(exist_ok=True)
    book = PIC / 'ghosts' / f'{name}.jsonl'
    out = [json.loads(l) for l in open(book)] if book.exists() else []
    done = {r['i'] for r in out}
    for i, q in enumerate(quiet(which)):
        if i in done:
            continue
        R = patient(lambda: stretch(eyes, src, i, *q, floors, spots))
        with open(book, 'a') as f:
            f.writelines(json.dumps(r) + '\n' for r in R)
        out += R
        log(i, q[0], [(r['d'], round(r['noise'], 1), r['need4'], r['need8']) for r in R], flush=True)
    return out


def patient(f):
    """a full PC says nothing about the program: again, later"""
    import time
    for k in range(20):
        try:
            return f()
        except (MemoryError, cv2.error, SystemError) as e:
            if k == 19:
                raise MemoryError(str(e)[:80]) from e
            print('  no memory, again', str(e)[:60], flush=True)
            gc.collect()
            time.sleep(15)


def stretch(eyes, src, i, name, a, b, fps, floors, spots):
    from dataclasses import replace
    from shotcam import search, worker
    from tests import flightworld as fw
    fr, out = film(src[name]['path'], a, b, fps), []
    if len(fr) < 60:
        return []
    gray = [cv2.resize(cv2.imdecode(np.frombuffer(f.jpeg, 'u1'), 0), (480, 270), interpolation=cv2.INTER_AREA).astype('f4') for f in fr[::10]]
    moved = max(4 * float(np.hypot(*cv2.phaseCorrelate(gray[0], g)[0])) for g in gray[1:])  # px of the full picture
    ev = eyes.evidence(fr, (0, 0, 1920, 1080))
    for j in range(spots):
        rng = np.random.default_rng([i, j, 4])
        d, side = (33., 36., 45., 54., 66., 72.)[(i + 2 * j) % 6], 1 if (i + j) % 2 else -1
        w = fw.world(rng, d, side)
        x, y, bw, bh = worker.crop(w.pose, 'red')
        cut = np.s_[:, y // 4:(y + bh) // 4, x // 4:(x + bw) // 4]
        e = lambda: replace(ev, x0=x, y0=y, **{q: getattr(ev, q)[cut].copy() for q in ('L', 'dx', 'dy', 'rad')})
        l = replace(w.launch, open_s=(fr[0].t + .15, fr[-1].t - .9))
        noise = float(search.null(e(), w.pose, l, w.op, wide=True))
        r = dict(i=i, j=j, clip=name, moved=moved, first=a, d=d, side=side, noise=noise, seconds=fr[-1].t - fr[0].t)
        for f in floors:
            g = search.find(e(), w.pose, l, w.op, wide=True, need=max(f, 1.5 * noise))
            r[f'need{f:g}'] = [(float(q[8]), float(s)) for q, s in g]
            if f == floors[0] and g:
                ghost_sheet(fr, w.pose, g, PIC / 'ghosts' / f'{i:03d}_{j}_{name[:11]}.jpg')
            gc.collect()  # evidence and its maps point at each other: 200 MB a look stay otherwise
        out.append(r)
    return out


def film(path, a, b, fps):
    """pictures a..b of a clip as the program gets them: 1920 x 1080 JPEG, about 30 a second"""
    from shotcam.types import Frame
    cap, out, step = cv2.VideoCapture(path), [], max(1, round(fps / 30))
    cap.set(cv2.CAP_PROP_POS_FRAMES, a)
    for k in range(a, b):
        if not cap.grab():
            break
        if (k - a) % step == 0:
            im = cap.retrieve()[1]
            if im is None:
                raise MemoryError('picture')
            z = max(1920 / im.shape[1], 1080 / im.shape[0])
            if z != 1:
                im = cv2.resize(im, None, fx=z, fy=z)[:1080, :1920]
            out.append(Frame(k, k / fps, 0., 'file', cv2.imencode('.jpg', im, [cv2.IMWRITE_JPEG_QUALITY, 92])[1].tobytes()))
    return out


def thrown(t, xy, pose):
    """where a shot was thrown from, out of the scanner's track and gravity: 14 in up, drag as usual -> b[9], median px off, opening. The robot tells the program this"""
    from scipy.optimize import least_squares
    from shotcam import flight, geom
    best = None
    for color in geom.COLORS:
        op = geom.opening(color, pose.up[color], pose.tilt[color])
        into, aim = np.arctan2(op.N[1], op.N[0]), geom.aim_point(op)

        def off(p):
            b = np.array([p[0], p[1], 14., p[2], p[3], p[4], flight.CD, flight.CL, 0.])
            q = flight.seen_path(b[None], pose, t - p[5])[0]
            return np.nan_to_num(np.where(q[:, 3:] >= 0, q[:, :2] - xy, 200.), nan=500.).ravel() / 3
        for d in (35, 55, 80):
            for s in (-50, -20, 20, 50):
                a = into + np.radians(s)
                at = [np.clip(aim[0] - d * np.cos(a), -9, 153), np.clip(aim[1] - d * np.sin(a), -9, 153), 180 + d, np.radians(58), a, t[0] - .1]
                r = least_squares(off, at, loss='soft_l1', max_nfev=60, x_scale=[10, 10, 20, .1, .1, .05], bounds=([-10, -10, 80, .5, -9, t[0] - .6], [154, 154, 420, 1.45, 9, t[0] + .01]))
                p, px = r.x, float(np.median(np.hypot(*(off(r.x) * 3).reshape(-1, 2).T)))
                b = np.array([p[0], p[1], 14., p[2], p[3], p[4], flight.CD, flight.CL, p[5]])
                tc, u, h = (float(v[0]) for v in flight.crossing(b, op)[:3])
                if np.isfinite(tc) and abs(u) < 25 and -20 < h < 30 and (best is None or px < best[1]):
                    best = b, px, op
    return best


def paths(eyes, which, name, log=print):
    """N3's other half: the program's search on real shots, told what a robot would tell it, 1 in, 1 deg and 10 % of speed off -> one row a shot"""
    from shotcam import flight, hive, search
    from shotcam.types import Cal, Launch
    src = split._clips().sources()
    ends = {r['k']: r['ends'] for r in rows(LAB / 'shots.tsv')}
    F = [r for r in rows(LAB / 'flights.tsv') if r['set'] == which and ends.get(r['k'], 'none') != 'none' and src[r['clip']]['camera'] == 'static']
    split.only([r['clip'] for r in F], which, src)
    (PIC / 'ghosts').mkdir(exist_ok=True)
    book = PIC / 'ghosts' / f'paths_{name}.jsonl'
    out = [json.loads(l) for l in open(book)] if book.exists() else []
    done, stood = {r['k'] for r in out}, {}
    for r in F:
        k, path = int(r['k']), src[r['clip']]['path']
        if k in done:
            continue
        cap, rng = cv2.VideoCapture(path), np.random.default_rng([k, 3])
        fps, z = cap.get(cv2.CAP_PROP_FPS), max(1920 / cap.get(3), 1080 / cap.get(4))
        with open(V / 'tracks' / (r['clip'] + '.json')) as f:
            pts = next(np.array([p[:3] for p in q['pts']], float) for q in json.load(f)['tracks']
                       if (q['pts'][0][0], q['pts'][-1][0], q['pts'][0][1]) == (int(r['first']), int(r['last']), float(r['x0'])))
        fr = patient(lambda: film(path, max(0, int(r['first']) - int(.7 * fps)), int(r['last']) + int(1.3 * fps), fps))
        q, t, xy = dict(k=k, clip=r['clip'], n=len(pts)), pts[:, 0] / fps, pts[:, 1:] * z
        im = cv2.imdecode(np.frombuffer(fr[0].jpeg, 'u1'), 1)
        pose = hive.solve([im], Cal(f=1250, f_sd=330))
        if pose.ok:
            stood[r['clip']] = pose
        elif r['clip'] in stood:  # the camera stands still: from where it was a moment ago
            pose = hive.refine([im], stood[r['clip']])
        got = thrown(t, xy, pose) if pose.ok else None
        if got is None or got[1] > 4:
            q.update(skip='no pose: ' + pose.why if not pose.ok else 'the track is no throw at a CELL', px=got and got[1])
        else:
            b, px, op = got
            turret = np.array([b[0] + rng.normal(), b[1] + rng.normal(), 14.])
            l = Launch(turret, float(np.degrees(b[5]) + rng.normal()), float(np.hypot(*(op.bottom - turret)[:2])), 1450., b[3] * rng.uniform(.9, 1.1), (b[8] - .15, b[8] + .35))
            air = flight.Air(elev=float(b[4] + np.radians(rng.normal())))
            ev = patient(lambda: eyes.evidence(fr, search.region(pose, l, op)))
            noise = float(patient(lambda: search.null(ev, pose, l, op, wide=True, air=air)))
            need, hits = max(search.NEED, 1.5 * noise), []
            for w, s in patient(lambda: search.find(ev, pose, l, op, wide=True, air=air, need=need)):
                p = flight.seen_path(np.asarray(w)[None], pose, t)[0]
                hits.append((float(np.median(np.hypot(*(p[:, :2] - xy).T))), float(s)))
            q.update(px=px, dist=l.dist, speed=b[3], elev=float(np.degrees(b[4])), noise=noise, need=need, hits=hits, found=any(h[0] < 12 for h in hits))
        ev = None
        gc.collect()
        out.append(q)
        with open(book, 'a') as f:
            f.write(json.dumps(q) + '\n')
        log(q, flush=True)
    return out


def ghost_sheet(fr, pose, found, path):
    """each find: 6 pictures along its path, the path's place ringed"""
    from shotcam import flight
    t, lines = np.array([f.t for f in fr]), []
    for b, _ in found[:4]:
        q = flight.seen_path(np.asarray(b)[None], pose, t)[0]
        on = np.flatnonzero((q[:, 3] >= 0) & (q[:, 3] < .5) & (q[:, 0] > 0) & (q[:, 0] < 1920) & (q[:, 1] > 0) & (q[:, 1] < 1080))
        if not len(on):
            continue
        row = []
        for k in on[np.linspace(0, len(on) - 1, 6).astype(int)]:
            im = cv2.imdecode(np.frombuffer(fr[k].jpeg, 'u1'), 1)
            x, y = int(q[k, 0]), int(q[k, 1])
            im = cv2.copyMakeBorder(im, 90, 90, 90, 90, cv2.BORDER_CONSTANT)[y:y + 180, x:x + 180]
            row.append(cv2.circle(cv2.resize(im, (270, 270)), (135, 135), 40, (255, 0, 255), 1))
        lines.append(np.hstack(row))
    if lines:
        cv2.imwrite(str(path), np.vstack(lines))


def claims(pose, r):
    """what a pose says about each HIVE against the renderer's truth: [(color, right state, CELL off across the view, in)]. '?' says nothing"""
    from shotcam import geom
    out = []
    for c in geom.COLORS:
        if pose.up.get(c) not in geom.ENDS:
            continue
        end = 'scoring' if r['tilt'][c] > 0 else 'audience'
        lip = np.array(r['ribs'][c])[0 if end == 'scoring' else 2][:, 1]  # inner corners: 0 1 the lip, 2 4 the shoulders
        low, high = lip[:2].mean(0), lip[[2, 4]].mean(0)
        px, z = seen_at(low + (high - low) * geom.AIM_H / float(np.linalg.norm(high - low)), r)
        got = geom.project(pose, geom.aim_point(geom.opening(c, end, pose.tilt[c])))[0]
        out.append((c, pose.up[c] == end, float(np.hypot(*(got - px)) * z / r['f'])))
    return out


def seen_at(X, r):
    """field point -> px, distance, with the renderer's camera"""
    q = (np.asarray(X, float) - r['C']) @ np.array(r['R']).T
    a = q[..., :2] / q[..., 2:]
    s = (a * a).sum(-1, keepdims=True)
    return a * (1 + r['k1'] * s + r['k2'] * s * s) * r['f'] + [r['cx'], r['cy']], q[..., 2]


def solved(imgs, cal, color, eyes=None, clicks=None):
    """the pose the app would get (worker.run_pose): clicks, or the corners net and then the templates"""
    from shotcam import hive
    if clicks is not None:
        return hive.solve(imgs, cal, clicks=clicks, color=color)
    named = eyes.corners(imgs[0]) if eyes is not None else np.zeros((44, 3))
    if (named[:, 2] > .3).sum() >= 6:
        p = hive.solve(imgs, cal, corners=named, color=color)
        if p.ok or p.why.startswith('ask'):
            return p
    return hive.solve(imgs, cal, color=color)


def scenes(folder, how, eyes=None, log=print):
    """rendered scenes with truth -> one row each. how: net | clicks | clicksF (+ up to 3 feet). Every state and place that is claimed counts, for both HIVEs"""
    from shotcam import geom
    from shotcam.types import Cal
    out, spot = [], folder.name.startswith('spot')
    for r in map(json.loads, open(folder / 'truth.jsonl')):
        rng = np.random.default_rng([r['id'], 77])
        imgs = [cv2.imread(str(folder / f)) for f in r['files']]
        color, clicks = 'red' if r['C'][0] < geom.PIVOT_Y else 'blue', None
        if how != 'net':
            i = 0 if r['tilt'][color] > 0 else 2
            X = np.concatenate([np.array(r['ribs'][color])[[i, i, i + 1, i + 1], [0, 1, 0, 1], 0], geom.feet()])
            px, z = seen_at(X, r)
            feet = [k for k in range(4, len(px)) if how == 'clicksF' and z[k] > 10 and 8 < px[k, 0] < 1912 and 8 < px[k, 1] < 1072]
            use = [0, 1, 2, 3, *map(int, rng.permutation(feet)[:3])]
            clicks = px[use] + rng.normal(0, 5 / 2 ** .5, (len(use), 2))
        p = solved(imgs, Cal() if spot else Cal(f=1340, f_sd=270), color, eyes, clicks)
        C = claims(p, r) if p.support else []
        q = dict(id=r['id'], kind=r['kind'], lux=r['lux'], ok=bool(p.ok), why=p.why, margin=float(p.margin), support=float(p.support), color=color, claims=C,
                 wrong=[c for c, s, e in C if not s or e > 1], shot=next((e for c, s, e in C if c == color), None))
        q['good'] = q['ok'] and not q['wrong'] and q['shot'] is not None
        out.append(q)
        if q['ok'] and not q['good']:
            log('WRONG ACCEPTED', q, flush=True)
    return out


STUDY = VISION / 'data' / 'study'


def spans(rest):
    """what `export_marks` looks at -> [(clip, first, last)]: moments round every shot a scanner saw, or with rest everything in pieces of 8 s, clip by clip in turn. hold last"""
    src = split._clips().sources()
    turn = defaultdict(list)
    if rest:
        for c, s in src.items():
            cap = cv2.VideoCapture(s['path'])
            n, k = int(cap.get(cv2.CAP_PROP_FRAME_COUNT)), int(8 * cap.get(cv2.CAP_PROP_FPS))
            turn[c] = [(a, min(n, a + k) - 1) for a in range(0, n, k)]
    else:
        for r in sorted(rows(LAB / 'flights.tsv'), key=lambda r: (r['clip'], int(r['first']))):
            f, m = float(r['fps']), turn[r['clip']]
            a, b = max(0, int(int(r['first']) - .3 * f)), int(int(r['last']) + 1.2 * f)
            if m and a <= m[-1][1] + 5:
                m[-1] = (m[-1][0], max(b, m[-1][1]))
            else:
                m.append((a, b))
    order, out = sorted(turn, key=lambda c: (src[c]['camera'] != 'static', c)), []
    for hold in (False, True):
        cs = [c for c in order if (src[c]['set'] == 'hold') == hold]
        for i in range(max((len(turn[c]) for c in cs), default=0)):
            out += [(c, *turn[c][i]) for c in cs if i < len(turn[c])]
    return out


def triples(clip, a, b, pack):
    """pictures a..b of a clip -> (n, t, packed t-1 t t+1), about 30 a second, 1/30 s apart, copies dropped"""
    cap = cv2.VideoCapture(split._clips().sources()[clip]['path'])
    cap.set(cv2.CAP_PROP_ORIENTATION_AUTO, 0)
    cap.set(cv2.CAP_PROP_POS_FRAMES, a)
    st, F, last, dif = max(1, round(cap.get(cv2.CAP_PROP_FPS) / 30)), [], None, []
    for n in range(a, b + 1):
        if not cap.grab():
            return
        t, im = cap.get(cv2.CAP_PROP_POS_MSEC) / 1000, cap.retrieve()[1]
        if im is None:
            return
        s = cv2.resize(im, None, fx=.25, fy=.25, interpolation=cv2.INTER_AREA).astype(np.int16)
        d = float(np.abs(s - last).mean()) if last is not None else 1e9
        last = s
        if len(dif) > 4 and d < .25 * np.median(dif[-15:]):
            continue
        if d < 1e9:
            dif.append(d)
        F.append((n, t, pack(im)))
        i = len(F) - 1 - st
        if i >= st and i % st == 0:
            yield F[i][0], F[i][1], np.stack([F[i - st][2], F[i][2], F[i + st][2]])
            for j in range(max(0, i - 2 * st), i):
                F[j] = None


def add(path, head, lines):
    new = not path.exists()
    with open(path, 'a', encoding='utf8', newline='\n') as f:
        f.write((head if new else '') + ''.join(lines))


def export_marks(eyes, rest=False, floor=.1):
    """marks/<clip>.tsv, seen/<clip>.tsv (every picture the net looked at), chunks.tsv (what is done: goes on where it stopped). Places in px of the clip"""
    import queue, threading
    c, book = split._clips(), STUDY / 'chunks.tsv'
    for d in ('marks', 'seen'):
        (STUDY / d).mkdir(parents=True, exist_ok=True)
    seen = {(f.stem, int(q['n'])) for f in (STUDY / 'seen').glob('*.tsv') for q in rows(f)}
    done = {(r['clip'], r['first'], r['last']) for r in rows(book)} if book.exists() else set()
    todo, Q = [s for s in spans(rest) if tuple(map(str, s)) not in done], queue.Queue(16)

    def read():
        for s in todo:
            if (STUDY / 'stop').exists():
                break
            for q in triples(*s, c.pack):
                if (s[0], q[0]) not in seen:
                    Q.put((s, q))
            Q.put((s, None))
        Q.put(None)
    threading.Thread(target=read, daemon=True).start()
    M, S = [], []
    while (q := Q.get()) is not None:
        (clip, a, b), one = q
        if one is not None:
            n, t, tri = one
            P = peaks(*maps(eyes, tri), floor)
            M += [f'{n}\t{t:.4f}\t{x:.2f}\t{y:.2f}\t{r:.2f}\t{p:.3f}\n' for x, y, r, p in P]
            S.append(f'{n}\t{t:.4f}\t{len(P)}\n')
            continue
        add(STUDY / 'marks' / (clip + '.tsv'), 'n\tt\tx\ty\tr\tp\n', M)
        add(STUDY / 'seen' / (clip + '.tsv'), 'n\tt\tmarks\n', S)
        add(book, 'clip\tfirst\tlast\n', [f'{clip}\t{a}\t{b}\n'])
        print(clip, a, b, len(S), len(M), flush=True)
        M, S = [], []


def export_poses(part=0, parts=1):
    """poses/<clip>.json: where the camera stands from the HIVE at 4 moments (6 when it is carried), and which CELL is up every second while it stands still"""
    from shotcam import hive
    from shotcam.types import Cal
    src = split._clips().sources()
    (STUDY / 'poses').mkdir(parents=True, exist_ok=True)
    order = sorted((c for c in src if src[c]['set'] != 'render'), key=lambda c: (src[c]['set'] == 'hold', src[c]['camera'] != 'static', c))
    for clip in order[part::parts]:
        out = STUDY / 'poses' / (clip + '.json')
        if out.exists():
            continue
        cap = cv2.VideoCapture(src[clip]['path'])
        n, fps, z = int(cap.get(cv2.CAP_PROP_FRAME_COUNT)), cap.get(cv2.CAP_PROP_FPS), max(1920 / cap.get(3), 1080 / cap.get(4))
        still, G, best = src[clip]['camera'] == 'static', [], None

        def look(k):
            cap.set(cv2.CAP_PROP_POS_FRAMES, k)
            im = cap.read()[1]
            return None if im is None else im if z == 1 else cv2.resize(im, None, fx=z, fy=z)[:1080, :1920]
        for k in (np.linspace(.04, .94, 4 if still else 6) * n).astype(int).tolist():
            im = look(k)
            if im is None or im.shape[:2] != (1080, 1920):
                continue
            try:
                p = hive.solve([im], Cal(f=1250, f_sd=330))
            except Exception as e:
                G.append(dict(n=k, ok=False, why='crashed: ' + repr(e)[:80]))
                continue
            G.append(dict(n=k, t=k / fps, ok=bool(p.ok), why=p.why, support=float(p.support), rms=float(p.rms), margin=float(p.margin), R=p.R.tolist(), T=p.t.tolist(),
                          f=float(p.cal.f), k1=float(p.cal.k1), tilt={c: float(v) for c, v in p.tilt.items()}, up=p.up, camera=p.camera.tolist(), sd=np.sqrt(np.clip(np.diag(p.cov), 0, None)).tolist()))
            if p.ok and (best is None or p.support > best.support):
                best = p
        tips = []
        for k in range(0, n, max(1, int(2 * fps))) if best is not None and still else ():
            im = look(k)
            if im is not None:
                q = hive.tip(im, best)
                tips.append([k, q['red'][0], round(q['red'][1], 2), q['blue'][0], round(q['blue'][1], 2)])
        out.write_text(json.dumps(dict(clip=clip, set=src[clip]['set'], camera=src[clip]['camera'], light=src[clip].get('light', ''), fps=fps, frames=n, scale=z, poses=G, tips=tips)), encoding='utf8')
        print(clip, [(g['ok'], round(g.get('support', 0), 2), g['why'][:40]) for g in G], len(tips), flush=True)


if __name__ == '__main__':
    import sys
    split._clips().low()
    if sys.argv[1] == 'poses':
        export_poses(int(sys.argv[2]), int(sys.argv[3]))
    elif sys.argv[1] in ('marks', 'rest'):
        d, name = split.pin()
        split.look('study export', 'marks and poses for the ball study: hold clips go last and serve only its last check', True, name)
        export_marks(split.eyes(d)[0], sys.argv[1] == 'rest')


def retries(light, first, n, eyes, log=print):
    """what a person feels: a laptop near the planned spot; 1 the app alone, 2 clicks as asked (4 corners, up to 3 feet, 5 px off), 3 fresh clicks after a step to the planned spot, 4 the same with a lamp on.
    -> per scene the try that gave a pose (0 none) and every wrong pose accepted on the way"""
    import player
    from rehearse import world
    from shotcam import geom
    from shotcam.types import Cal
    out, engine = [], None

    def look(pose, kind, lux, seed):
        nonlocal engine
        p = player.Player(pose, light=kind, lux=lux, seed=seed, build=.15, readout=pose.cal.row_s, spp=14, engine_=engine)
        engine = p.E
        return [cv2.imdecode(np.frombuffer(f.jpeg, 'u1'), 1) for f in p.burst([], seconds=4.01 / 30)[0]]
    for seed in range(first, first + n):
        r = np.random.default_rng([seed, 65])
        pose = world.camera(r, float(r.choice([-30, 30])))
        R, t = geom.look_at(np.array([-50., 100, 45]), np.array([66., 94, 44]), 0.)
        there = world.replace(pose, R=R, t=t)
        row = dict(seed=seed, light=light, tried=0, wrong=[])
        for k, (true, kind, lux) in enumerate(((pose, light, None), (pose, light, None), (there, light, None), (there, 'gym', 500)), 1):
            if k != 2:
                imgs = look(true, kind, lux, seed)
            clicks = None
            if k > 1:
                X = np.concatenate([np.concatenate([geom.rim('red', 'scoring', e, true.tilt['red'])[:2] for e in geom.RIMS]), geom.feet()])
                px, z = geom.project(true, X)
                feet = [i for i in range(4, 8) if z[i] > 10 and 8 < px[i][0] < 1912 and 8 < px[i][1] < 1072][:3]
                clicks = px[[0, 1, 2, 3, *feet]] + r.normal(0, 5 / 2 ** .5, (4 + len(feet), 2))
            p = solved(imgs, Cal(), 'red', eyes, clicks)
            if p.ok:
                off = [np.hypot(*(geom.project(p, x)[0] - geom.project(true, x)[0])) * geom.project(true, x)[1] / true.cal.f for x in [geom.aim_point(geom.opening('red', 'scoring', true.tilt['red']))]][0]
                bad = [c for c in geom.COLORS if p.up[c] in geom.ENDS and p.up[c] != true.up[c]] + ['place'] * bool(off > 1)
                row['wrong'] += [[k, *bad]] if bad else []
                row['tried'] = k
                break
        out.append(row)
        log(row, flush=True)
    return out
