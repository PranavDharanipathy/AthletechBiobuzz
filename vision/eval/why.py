"""the cause finder of DESIGN 11: the same case again with ONE thing changed; the change that brings the ball back is its cause. Dev frames and simulation only.

    python -m eval.why net [--net DIR]       missed balls and false marks of the 100 dev frames -> data/eval/why/, why.md
    python -m eval.why flights               lost balls, ghosts and wrong outcomes of the last F1 / F3 runs
A change that mends most balls of a kind says where to work, not that it is the only reason: several may mend the same ball, then all are listed."""
import json, math, sys
from collections import Counter, defaultdict
from pathlib import Path

import cv2
import numpy as np

from eval import label, real, split

HERE = Path(__file__).resolve().parent
OUT = real.PIC / 'why'
SZ, TH = 256, .3


# ---- pictures. A case: five BGR crops t-2 .. t+2 as float, the ball at the middle

def cut(im, x, y, n=SZ):
    """n x n round x, y (even corner, so the colour grid stays)"""
    a, b = int(x) // 2 * 2 - n // 2, int(y) // 2 * 2 - n // 2
    p = cv2.copyMakeBorder(im, n, n, n, n, cv2.BORDER_REPLICATE)
    return p[b + n:b + 2 * n, a + n:a + 2 * n].copy(), (x - a, y - b)


def disc(c, r, grow=1.0, n=SZ):
    yy, xx = np.mgrid[:n, :n] + .5
    return np.hypot(xx - c[0], yy - c[1]) < r * grow


def bright(f, c, r):
    return [255 * (np.clip(4 * (q / 255) ** 2.2, 0, 1)) ** (1 / 2.2) for q in f]


def darker(f, c, r):
    return [255 * (.4 * (q / 255) ** 2.2) ** (1 / 2.2) for q in f]


def quiet(f, c, r):
    return [cv2.bilateralFilter(q.astype(np.float32), 7, 22, 3) for q in f]


def neutral(f, c, r):
    m = np.median(np.concatenate([q.reshape(-1, 3) for q in f]), 0)
    return [np.clip(q * (m.mean() / np.maximum(m, 1)), 0, 255) for q in f]


def yellower(f, c, r):
    """the ball's own colour stronger, nothing else touched"""
    q, m = f[2].copy(), disc(c, r, 1.0)
    grey = q.mean(-1, keepdims=True)
    q[m] = np.clip(grey + 1.8 * (q - grey), 0, 255)[m]
    return [f[0], f[1], q, f[3], f[4]]


def twice(f, c, r):
    """2 x as large. Only the middle of the crop is left"""
    M = np.float32([[2, 0, SZ / 2 - 2 * c[0]], [0, 2, SZ / 2 - 2 * c[1]]])
    return [cv2.warpAffine(q, M, (SZ, SZ), flags=cv2.INTER_CUBIC, borderMode=cv2.BORDER_REPLICATE) for q in f]


def half(f, c, r):
    M = np.float32([[.5, 0, SZ / 2 - .5 * c[0]], [0, .5, SZ / 2 - .5 * c[1]]])
    return [cv2.warpAffine(q, M, (SZ, SZ), flags=cv2.INTER_AREA, borderMode=cv2.BORDER_REFLECT) for q in f]


def round_ball(f, c, r, box=None):
    """a streak pressed together until it is as long as it is wide"""
    w, h = box
    if max(w, h) < 1.4 * min(w, h):
        return None
    k = np.float32([min(w, h) / w, min(w, h) / h])
    M = np.float32([[k[0], 0, c[0] * (1 - k[0])], [0, k[1], c[1] * (1 - k[1])]])
    return [cv2.warpAffine(q, M, (SZ, SZ), flags=cv2.INTER_AREA, borderMode=cv2.BORDER_REFLECT) for q in f]


def alone(f, c, r, others=()):
    """the other balls painted over with what is behind them"""
    if not len(others):
        return None
    m = np.zeros((SZ, SZ), np.uint8)
    for x, y, s in others:
        m[disc((x, y), s, 1.3)] = 255
    m[disc(c, r, 1.15)] = 0
    if not m.any():
        return None
    q = cv2.inpaint(np.clip(f[2], 0, 255).astype(np.uint8), m, 5, cv2.INPAINT_TELEA).astype(np.float32)
    return [f[0], f[1], q, f[3], f[4]]


def plain(f, c, r):
    """the room behind the ball soft and without edges"""
    q, m = f[2], cv2.GaussianBlur(disc(c, r, 1.25).astype(np.float32), (0, 0), 1.5)[..., None]
    b = [cv2.GaussianBlur(z, (0, 0), 18) for z in f]
    return [b[0], b[1], m * q + (1 - m) * b[2], b[3], b[4]]


def held(f, c, r):
    """the camera's own motion taken out of the neighbours"""
    g = [cv2.cvtColor(np.clip(q, 0, 255).astype(np.uint8), cv2.COLOR_BGR2GRAY) for q in f]
    out = []
    for i, q in enumerate(f):
        if i == 2:
            out.append(q)
            continue
        (dx, dy), _ = cv2.phaseCorrelate(np.float32(g[2]), np.float32(g[i]))
        if math.hypot(dx, dy) > 60:
            return None
        out.append(cv2.warpAffine(q, np.float32([[1, 0, -dx], [0, 1, -dy]]), (SZ, SZ), borderMode=cv2.BORDER_REPLICATE))
    return out


def farther(f, c, r):
    """the pictures two steps away as neighbours: the ball has left its old place"""
    return [f[0], f[0], f[2], f[4], f[4]]


def frozen(f, c, r):
    return [f[2]] * 5


def grey(f, c, r):
    return [np.repeat(q.mean(-1, keepdims=True), 3, -1) for q in f]


def soft(f, c, r):
    return [cv2.GaussianBlur(q, (0, 0), 6) for q in f]


MISS = {'too dark: 4 x the light': bright, 'too bright: .4 x the light': darker, 'noise or blocks: smoothed': quiet, 'light has a colour: made neutral': neutral, 'ball too pale: its colour x 1.8': yellower,
        'too small: 2 x the size': twice, 'too large: half the size': half, 'long streak: pressed round': round_ball, 'another ball near: removed': alone, 'busy room behind: made plain': plain,
        'camera moves: held still': held, 'overlaps its old place: pictures 2 steps away': farther}
FALSE = {'its motion: held still': frozen, 'its colour: made grey': grey, 'its small shape: blurred': soft, 'the camera moves: held still': held}


def look(eyes, frames, at, reach):
    """best p of the flying map within reach of a place"""
    c = split._clips()
    P = real.peaks(*real.maps(eyes, np.stack([c.pack(np.clip(q, 0, 255).astype(np.uint8)) for q in frames[1:4]])), .003)
    d = np.hypot(P[:, 0] - at[0], P[:, 1] - at[1]) if len(P) else np.zeros(0)
    return float(P[d <= reach, 3].max()) if (d <= reach).any() else 0.


def cases(eyes):
    """misses and false marks of the net at TH on the dev frames"""
    F = {r['file']: r for r in label.frames()}
    B = defaultdict(list)
    for b in real.rows(real.LAB / 'balls.tsv'):
        B[b['file']].append(b)
    miss, false = [], []
    for r in real.whole_frames(eyes, 'dev'):
        i = int(F[r['file']]['i'])
        fly = [b for b in B[r['file']] if b['what'] == 'f']
        for b, p in zip(fly, r['p']):
            if p < TH:
                miss.append(dict(i=i, file=r['file'], clip=r['clip'], light=r['light'], x=float(b['x']), y=float(b['y']), w=float(b['w']), h=float(b['h']), p=p,
                                 others=[(float(q['x']), float(q['y']), max(float(q['w']), float(q['h'])) / 2) for q in B[r['file']] if q is not b and q['what'] in 'fgs']))
        for (x, y, rad, p), k in zip(r['P'], r['kind']):
            if p >= TH and k in 'nsg':
                false.append(dict(i=i, file=r['file'], clip=r['clip'], light=r['light'], x=float(x), y=float(y), w=2 * float(rad), h=2 * float(rad), p=float(p), kind=k))
    return miss, false


def experiment(eyes, q, tests):
    five = label.five(q['i'])
    f, c = zip(*[cut(im, q['x'], q['y']) for im in five])
    f, c = [z.astype(np.float32) for z in f], c[0]
    r = max(q['w'], q['h']) / 2
    out = {'crop alone': look(eyes, f, c, max(8, r))}
    a = (q['x'] - c[0], q['y'] - c[1])
    for name, g in tests.items():
        k = dict(box=(q['w'], q['h'])) if g is round_ball else dict(others=[(x - a[0], y - a[1], s) for x, y, s in q['others'] if abs(x - q['x']) < SZ / 2 and abs(y - q['y']) < SZ / 2]) if g is alone else {}
        z = g(list(f), c, r, **k)
        if z is None:
            continue
        mid = (SZ / 2, SZ / 2) if g in (twice, half) else c
        out[name] = look(eyes, z, mid, max(8, r * (2 if g is twice else .5 if g is half else 1)))
    return out, f


def sheet(path, rows, names):
    """a line a case: t-1, t, t+1 and what p became"""
    page = np.full((len(rows) * 134, 402 + 640, 3), 35, np.uint8)
    for n, (q, p, f) in enumerate(rows):
        k = max(28, 2.2 * max(q['w'], q['h']))
        M = np.float32([[65 / k, 0, 65 - SZ / 2 * 65 / k], [0, 65 / k, 65 - SZ / 2 * 65 / k]])
        for j in range(3):
            page[n * 134:n * 134 + 130, j * 134:j * 134 + 130] = cv2.warpAffine(np.clip(f[1 + j], 0, 255).astype(np.uint8), M, (130, 130), flags=cv2.INTER_CUBIC)
        lines = [f"{q['clip'][:11]} f{q['i']} {q['x']:.0f},{q['y']:.0f} {q['w']:.0f}x{q['h']:.0f} p {q['p']:.2f}"] + [f'{v:.2f} {s[:52]}' for s, v in sorted(p.items(), key=lambda t: -t[1])[:5]]
        for m, s in enumerate(lines):
            cv2.putText(page, s, (412, n * 134 + 20 + 20 * m), 0, .47, (120, 255, 120) if m and float(s[:4]) >= TH else (230, 230, 230), 1, cv2.LINE_AA)
    cv2.imwrite(str(path), page, [cv2.IMWRITE_JPEG_QUALITY, 90])


def net(src=split.MODELS):
    models, _ = split.pin(src)
    eyes, name = split.eyes(models)
    OUT.mkdir(parents=True, exist_ok=True)
    miss, false = cases(eyes)
    text = [f'# Why: {name}, 100 dev frames, p >= {TH}', f'{len(miss)} flying balls missed, {len(false)} false marks. Written by `python -m eval.why net`; pictures in data/eval/why.', '']
    M = [(q, *experiment(eyes, q, MISS)) for q in miss]
    text += ['## Missed balls', '| one thing changed | balls it brings back | only this one does |', '|---|---|---|']
    back = [{k for k, v in p.items() if v >= TH} for _, p, _ in M]
    for k, n in Counter(k for b in back for k in b).most_common():
        text.append(f"| {k} | {n} of {sum(k in p for _, p, _ in M)} | {sum(b == {k} for b in back)} |")
    none = [q for (q, _, _), b in zip(M, back) if not b]
    text += [f'| nothing: unknown | {len(none)} | {", ".join(str(q["i"]) + ":" + format(q["x"], ".0f") + "," + format(q["y"], ".0f") for q in none)} |', '']
    text += ['Missed by clip: ' + ', '.join(f'{k[:11]} {n}' for k, n in Counter(q['clip'] for q in miss).most_common()), '']
    rng = np.random.default_rng(1)
    pick = false if len(false) <= 240 else [false[i] for i in sorted(rng.choice(len(false), 240, replace=False))]
    W = [(q, *experiment(eyes, q, FALSE)) for q in pick]
    W = [w for w in W if w[1]['crop alone'] >= TH]
    kinds = Counter(q['kind'] for q in false)
    text += ['## False marks', f"no ball {kinds['n']}, resting POLLEN {kinds['s']}, rolling or carried {kinds['g']}. {len(pick)} drawn, {len(W)} of them also fire on the crop alone:", '| one thing changed | marks it takes away |', '|---|---|']
    gone = [{k for k, v in p.items() if v < TH and k != 'crop alone'} for _, p, _ in W]
    for k in FALSE:
        text.append(f"| {k} | {sum(k in g for g in gone)} of {sum(k in p for _, p, _ in W)} |")
    text += ['', 'Most false marks by clip: ' + ', '.join(f'{k[:11]} {n}' for k, n in Counter(q['clip'] for q in false).most_common(8)), '']
    (HERE / 'why.md').write_text('\n'.join(text), encoding='utf8', newline='\n')
    for a in range(0, len(M), 9):
        sheet(OUT / f'miss_{a // 9}.jpg', M[a:a + 9], MISS)
    W.sort(key=lambda w: -w[0]['p'])
    for a in range(0, min(36, len(W)), 9):
        sheet(OUT / f'false_{a // 9}.jpg', W[a:a + 9], FALSE)
    (OUT / 'net.json').write_text(json.dumps(dict(net=name, miss=[dict(q, tests=p) for q, p, _ in M], false=[dict(q, tests=p) for q, p, _ in W]), default=float))
    print('\n'.join(text))


# ---- lost balls and wrong outcomes on evidence made from truth

EASIER = {'no frame missed': dict(miss=0.), 'no false marks': dict(false=0.), 'no walking clump': dict(clump=0), 'right speed guess': dict(off=False), 'balls .5 s apart': dict(gap=(.5, .5001)), 'exact pose': dict(wrong_pose=False)}


def flights():
    from eval import sim
    from multiprocessing import Pool
    text = ['']
    for f in sorted(sim.OUT.glob('f[13]*.json')):
        R = json.loads(f.read_text())
        name = R[0]['rows'][0]['set']
        kw = sim.F1.get(name, dict(gap=(.25, .6), miss=.15, false=3., clump=0, off=False, spread=.045, wrong_pose=True))
        what = 'outcome' if name == 'f3' else 'lost'
        bad = [(r['seed'], j) for r in R for j, b in enumerate(r['rows']) if (b['found'] and b['got'] not in ('?', b['end']) if what == 'outcome' else not b['found'])]
        text += [f'## {name}: {len(bad)} balls {"with a wrong outcome" if what == "outcome" else "lost"}']
        if not bad:
            continue
        seeds = sorted({s for s, _ in bad})
        with Pool(4, sim.low) as p:
            for k, v in EASIER.items():
                got = {r['seed']: r['rows'] for r in p.map(sim.burst, [(s, name, {**kw, **v}) for s in seeds])}
                ok = sum(got[s][j]['found'] and (what == 'lost' or got[s][j]['got'] in ('?', got[s][j]['end'])) for s, j in bad)
                text.append(f'- {k}: {ok} of {len(bad)} right again')
        B = [R[[r['seed'] for r in R].index(s)]['rows'][j] for s, j in bad]
        text.append('- by distance: ' + ', '.join(f'{d:g} in {n}' for d, n in sorted(Counter(b['d'] for b in B).items())) + f"; marks before the crossing, median {np.median([b['marks'] for b in B]):.0f}")
        if what == 'outcome':
            text.append('- said / true: ' + ', '.join(f'{a} / {b} {n}' for (a, b), n in Counter((b['got'], b['end']) for b in B).most_common()))
    (OUT / 'flights.md').write_text('\n'.join(text), encoding='utf8')
    print('\n'.join(text))


def replay(folder, seed, light):
    """the made-up robot again from the recorded page messages, no pictures -> the World after it, its launches with their true path. Refuses when it differs from what was recorded"""
    import types
    from collections import deque
    sys.path.append(str(HERE.parent / '.venv' / 'Lib' / 'site-packages'))
    sys.modules.setdefault('player', types.SimpleNamespace(Player=lambda *a, **k: types.SimpleNamespace(exposure=1 / 128)))
    from rehearse import world

    def rows(name):
        for l in open(folder / name, encoding='utf8'):
            try:
                yield json.loads(l[9:])
            except ValueError:
                pass
    want, state = deque(rows('want.jsonl')), list(rows('state.jsonl'))
    w = world.World(seed=seed, light=light)
    w.fake.session = json.loads(state[0]['line'])['session']

    def one():
        r = want.popleft()
        w._post('up', (r['line'].strip() + '\n').encode())
        w.words = json.loads(r['line']).get('l1', w.words)
    w._send = lambda: one() if want and want[0]['t'] <= w.t + 1e-6 else None
    fly = w.fly

    def keep():
        fly()
        for q, l, s in zip(w.paths[len(w.rest):], w.launches[-len(w.shots):], w.shots):
            l.update(path=(np.array(q['t']), np.array(q['p'])), shot=s)
    w.fly = keep
    while w.t < state[-1]['t'] - 1e-6:
        w.step()
        while want and want[0]['t'] <= w.t + 1e-6:
            one()
    got = [(r[2].decode() if isinstance(r[2], bytes) else r[2]).strip() for r in w._records if r[0] == 'state']
    same = sum(a == b['line'].strip() for a, b in zip(got, state))
    if same < len(state) - 1:
        raise ValueError(f'replay differs: {same} of {len(state)} state lines equal')
    return w, list(rows('bursts.jsonl')), list(rows('jobs.jsonl'))


def offset(folder, seed, light='garage', *only):
    """a height error all balls share: every ball fitted again with ONE thing of the truth put in"""
    from dataclasses import replace
    from shotcam import flight, geom
    from shotcam.types import Launch
    w, bursts, jobs = replay(Path(folder), int(seed), light)
    A = lambda v: np.array(v['_a'] if isinstance(v, dict) else v, float)
    true, names = w.pose, ['as it was', 'row time', 'lens', 'pose', 'pose + row', 'marks', 'drag, lift', 'launch point', 'launch height', 'aim', 'place loose 2', 'place loose 4', 'all but marks', 'all']
    print('true row %.1f ms, exit height %.2f in' % (1000 * true.cal.row_s, w.bot.z))
    for r in bursts:
        b, job = r['result']['burst'], next(j for j in jobs if j['k'] == r['k'])
        if only and str(b['id']) not in only or not b['balls']:
            continue
        q = b.get('pose_before') or b.get('pose_after')
        said = replace(true, R=A(q['R']), t=A(q['t']), tilt=q['tilt'], cal=replace(true.cal, **{k: q['cal'][k] for k in ('f', 'k1', 'row_s')}))
        E, D = {n: [] for n in ['recorded', *names]}, []
        for k in b['balls']:
            l = min(w.launches, key=lambda l: abs(l['t0'] - k['t0']))
            if abs(l['t0'] - k['t0']) > .06 or l.get('h') is None:
                continue
            m0 = np.array([[m['t'] - m['y'] / 1080 * said.cal.row_s, m['x'], m['y'], m['sd']] for m in k['marks']])
            m1, (T, P), sh = m0.copy(), l['path'], l['shot']
            for i, s in enumerate(m0[:, 0]):  # where the ball really was in that picture, at the moment its row was read
                y = 540.0
                for _ in range(6):
                    at = np.array([np.interp(s + y / 1080 * true.cal.row_s, T, P[:, j]) for j in range(3)])
                    m1[i, 1:3] = geom.project(true, at)[0]
                    y = m1[i, 2]
            D.append(np.median(m0[:, 1:3] - m1[:, 1:3], 0).round(1).tolist())
            E['recorded'].append(k['h'] - l['h'])
            for n in names:
                most = n.startswith('all')
                p = replace(said, R=true.R, t=true.t, tilt={**said.tilt, 'red': math.copysign(30.0, said.tilt['red'])}, cal=replace(true.cal, row_s=said.cal.row_s)) if most or n.startswith('pose') else said
                if most or n in ('row time', 'pose + row'):
                    p = replace(p, cal=replace(p.cal, row_s=true.cal.row_s))
                if n == 'lens':
                    p = replace(p, cal=replace(p.cal, f=true.cal.f, k1=true.cal.k1))
                air, at, aim = flight.Air(), np.array(job['turret'], float), job['aim_deg']
                if most or n == 'drag, lift':
                    air.cd, air.cl, air.sd[4], air.sd[5] = sh['cd'], sh['lift'], .001, .0001
                if most or n == 'launch point':
                    at[:2] = sh['p'][:2]
                if most or n == 'launch height':
                    at[2] = sh['p'][2]
                if most or n == 'aim':
                    aim = l['aim']
                if n.startswith('place loose'):
                    air.sd[6:8] = float(n[-1])
                b0 = flight.nominal(Launch(at, aim, job['dist'], job['target'], k['v'], tuple(job['open_s'])), air, k['t0'])
                f = flight.solve(b0, air.sd, np.zeros(9), flight.cam15(p), m1 if n in ('marks', 'all') else m0, air.jit)[0]
                E[n].append(flight.crossing(flight.applied(b0, f)[0], geom.opening('red', 'scoring', p.tilt['red']))[2][0] - l['h'])
        if not D:
            continue
        print(f"burst {b['id']} at {b['station']:g} in: turret said {np.round(job['turret'], 1)} true {np.round(sh['p'], 1)}, aim {job['aim_deg']:.1f} true {l['aim']:.1f}, true drag {sh['cd']:.2f} lift {sh['lift']:.2f}")
        for n, e in E.items():
            print(f'   {n:14}', ' '.join(f'{v:+.2f}' for v in e), f'  mean {np.mean(e):+.2f}')
        print('   marks off, px', *D, flush=True)


if __name__ == '__main__':
    split._clips().low()
    a = sys.argv[1:]
    if a[0] == 'offset':  # offset <session folder> <seed> [light] [burst ...]
        offset(*a[1:])
    elif a[0] == 'net':
        net(a[2] if len(a) > 2 else split.MODELS)
    else:
        flights()
