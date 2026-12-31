"""every row of DESIGN section 13 that can run, one line each: value, limit, count, 95 % range, verdict -> gates.tsv. Limits stand here and nowhere else.

    python -m eval.gate                       what is in gates.tsv, and what never ran
    python -m eval.gate N1 N2 ...             run these (dev footage or simulation)
    python -m eval.gate N1 --cpu              the int8 net on the CPU instead of fp16 on the GPU
    python -m eval.gate N1 --net DIR          with a net kept in data/eval/nets instead of today's
    python -m eval.gate N1 --hold "why"       the same on hold: only for a release candidate, logged first
"""
import csv, datetime, json, math, sys, time, traceback
from pathlib import Path

import numpy as np

HERE = Path(__file__).resolve().parent
sys.path[:0] = [p for p in (str(HERE.parent),) if p not in sys.path]
from eval import split

DEVICE = ['cuda:0']  # cpu = the int8 net
NET = [None]  # name of the pinned net of this run, set before anything is measured
OUT = HERE / 'gates.tsv'
COLS = 'gate what on value limit n lo hi verdict net when note'.split()
GATES = {}
ROWS = """N1 checked real balls|N2 fully labelled frames|N3 real flights|N4 clips without shots|N5 outcome on real clips|P1 real HIVE views|P2 garage frames|L1 light sets|L2 light test's verdict
P3 pose on renders|P4 pose from clicks|P5 wave|F1 search on evidence|F2 height on rendered bursts|F3 outcome near an edge|T1 tuner port|T2 fast sessions|T3 fast sessions, camera off|T4 PCHIP
S1 fast world, every fault|S2 full world|S3 crash, resume, replay|R1 CameraBurst|R2 link through a bad proxy|R3 bb cycle, check, apk|Q1 speed|Q2 page screenshots""".replace('\n', '|').split('|')


def gate(name):
    def put(f):
        GATES[name] = f
        return f
    return put


def world():
    """the truth numbers a simulated row stands on: they may be corrected from measured footage, and then older rows are about another world"""
    import hashlib
    v = HERE.parent
    return hashlib.sha256(b''.join((v / f).read_bytes() for f in ('rehearse/fast.py', 'rehearse/world.py', 'rehearse/faults.py', 'train/balls.py', 'tests/flightworld.py'))).hexdigest()[:6]


def row(gate, what, value, op, limit, n, lo=math.nan, hi=math.nan, note='', on='dev', net=True, need=0):
    """op '>=' or '<='; limit None = only reported; need = how many the row asks for: fewer can fail, but not pass"""
    note = f'{note}; world {world()}'.strip('; ') if on == 'sim' else note
    if limit is None:
        v = 'reported'
    elif not np.isfinite(value):
        v = 'FAIL'
    else:
        v = 'pass' if (value >= limit if op == '>=' else value <= limit) else 'FAIL'
        v = 'too few' if v == 'pass' and n < need else v
    return dict(gate=gate, what=what, on=on, value=value, limit='' if limit is None else op + ' %g' % limit, n=n, lo=lo, hi=hi, verdict=v, net=NET[0] if net else '-',
                when=datetime.datetime.now().strftime('%m-%d %H:%M'), note=note)


def show(v):
    return '%.4g' % v if isinstance(v, (float, np.floating)) and np.isfinite(v) else '' if isinstance(v, (float, np.floating)) else str(v)


def load():
    if not OUT.exists():
        return []
    with open(OUT, encoding='utf8') as f:
        return list(csv.DictReader(f, delimiter='\t'))


def save(new):
    """new rows replace the old ones of the same gate, line and footage"""
    key = lambda r: (r['gate'], r['what'], r['on'], r['net'])
    fresh = {key(r) for r in new}
    gates = {(r['gate'], r['on'], r['net']) for r in new}
    old = [r for r in load() if key(r) not in fresh and (r['gate'], r['on'], r['net']) not in gates]
    order = {q.split()[0]: i for i, q in enumerate(ROWS)}
    out = sorted(old + [{c: show(r[c]) for c in COLS} for r in new], key=lambda r: (order.get(r['gate'], 99), r['on'], r['net']))
    with open(OUT, 'w', encoding='utf8', newline='\n') as f:
        f.write('\t'.join(COLS) + '\n')
        f.writelines('\t'.join(' '.join(r[c].split()) for c in COLS) + '\n' for r in out)


def table(R):
    for r in R:
        s = {c: show(r[c]) for c in COLS}
        print(f"{s['verdict']:8} {s['gate']:3} {s['on']:5} {s['what'][:58]:58} {s['value']:>8} {s['limit']:>9}  n {s['n']:<6} [{s['lo']} .. {s['hi']}]  {s['note']}")


@gate('N1')
def n1(on, eyes):
    from eval import real
    R = real.recall(eyes, on)
    V = real.videos(R)
    f = lambda th: lambda q: float(np.mean([r['p'] >= th for r in q]))
    e = lambda q: float(np.median([r['err'] for r in q if r['err'] is not None and r['p'] >= .2] or [np.nan]))
    out = [row('N1', 'recall at p .2, mark within 8 px', f(.2)(R), '>=', .93, len(R), *real.by_video(V, f(.2)), on=on, note='%d videos' % len(V)),
           row('N1', 'median centre error, px', e(R), '<=', 1.5, sum(r['err'] is not None and r['p'] >= .2 for r in R), *real.by_video(V, e), on=on, note='against the middle of the colour')]
    for l in sorted({r['light'] for r in R}):
        q = [r for r in R if r['light'] == l]
        out.append(row('N1', 'recall at .2, light: ' + l, f(.2)(q), '>=', None, len(q), *real.wilson(sum(r['p'] >= .2 for r in q), len(q)), on=on))
    return out


@gate('N2')
def n2(on, eyes):
    from eval import real
    R = real.whole_frames(eyes, on)
    V, n = real.videos(R), len(R)
    out = []
    for th in (.3, .1, .2, .4, .5, .6, .7):
        m = lambda q, th=th: float(np.mean(real.false_marks(q, th)))
        c = {w: sum(int(((r['P'][:, 3] >= th) & (r['kind'] == w)).sum()) for r in R) / n for w in 'nsgud'}
        out.append(row('N2', 'false marks a frame at %.1f' % th, m(R), '<=', 2. if th == .3 else None, n, *real.by_video(V, m), on=on,
                       note='whole frame, not only the flight area; no ball %.2f, resting %.2f, rolling %.2f; not counted: can\'t tell %.2f, second mark %.2f' % tuple(c[w] for w in 'nsgud')))
    P = [(p, r) for r in R for p in r['p']]
    g = {k: [p for r in q for p in r['p']] for k, q in V.items()}
    for th in (.2, .3, .5):
        f = lambda q, th=th: float(np.mean([p >= th for p in q])) if q else math.nan
        out.append(row('N2', 'recall of EVERY flying ball at %.1f' % th, f([p for p, _ in P]), '>=', None, len(P), *real.by_video(g, f), on=on, note='N1 knows only balls a scanner had found'))
    still = [r for r in R if r['camera'] == 'static']
    out.append(row('N2', 'false marks at 0.3, still cameras only', float(np.mean(real.false_marks(still, .3))), '<=', None, len(still), on=on))
    return out


def share(k, n):
    from eval import real
    return real.wilson(k, n)


@gate('N3')
def n3(on, eyes):
    """marks on the ball along each real shot, and the program's search on the shots of still clips whose camera hive.py finds"""
    from eval import real, sim
    R = real.flights(eyes, on)
    V = real.videos(R)
    out = []
    for th in (.2, .3):
        f = lambda q, th=th: float(np.mean([sum(p >= th for p in r['p']) >= 5 for r in q]))
        out.append(row('N3', 'real shots with 5+ marks at p %.1f' % th, f(R), '>=', .97 if th == .2 else None, len(R), *real.by_video(V, f), on=on, note='tracks come from a colour scanner, so faint balls are not in them'))
    f = lambda q: float(np.mean([p >= .2 for r in q for p in r['p']]))
    out.append(row('N3', "share of a shot's pictures with a mark at .2", f(R), '>=', None, sum(len(r['p']) for r in R), *real.by_video(V, f), on=on))
    P = real.paths(eyes, on, on + '_' + NET[0].split()[0].replace('@', '_') + '_' + sim.code(*sim.FLIGHT)[5:])
    Q = [r for r in P if 'found' in r]
    W, f = real.videos(Q), lambda q: float(np.mean([r['found'] for r in q]))
    out.append(row('N3', 'path search finds the shot', f(Q), '>=', .97, len(Q), *share(sum(r['found'] for r in Q), len(Q)), on=on, note=f"{len(W)} still clips; {len(P) - len(Q)} of {len(P)} shots left out: no pose or no throw at a CELL. "
                   "Launch as the robot would tell it: 3D fit of the scanner's track + 1 in, 1 deg, 10 % speed; path within 12 px of the track"))
    return out


@gate('N4')
def n4(on, eyes):
    from eval import real, sim
    R = real.ghosts(eyes, on, on + '_' + NET[0].split()[0].replace('@', '_') + '_' + sim.code(*sim.FLIGHT)[5:])
    m, out = sum(r['seconds'] for r in R) / 60, []
    note = f"{len({(r['clip'], r['first']) for r in R})} stretches x 3 made-up spots, first burst (wide), noise only from the same pictures backwards"
    for f in ('need4', 'need8'):
        g = [len(r[f]) for r in R]
        out.append(row('N4', f'false paths a minute, {f}', sum(g) / m, '<=', .2 if f == 'need4' else None, len(R), on=on, note=note))
        V = {}
        for r, k in zip(R, g):
            V.setdefault(r['clip'][:11], []).append(k)
        lo, hi = real.by_video(V, np.mean)
        out.append(row('N4', f'ghosts a burst, {f}', np.mean(g), '<=', .02 if f == 'need4' else None, len(R), lo, hi, on=on))
        still = [k for r, k in zip(R, g) if r['moved'] < 4]
        out.append(row('N4', f'ghosts a burst, {f}, camera within 4 px', np.mean(still), '<=', None, len(still), on=on))
    return out


POSES = ['spot901', 'wide902', 'wide903sodium', 'wide904']  # my own seeds, 80 60 40 60 scenes


def poses(gate, sets, how, share_ok, eyes=None):
    """accepted, wrong, distance and the smallest margin. Wrong = any state or place a pose claims, of either HIVE, isn't so"""
    from eval import real, sim
    out = []
    for name in sets:
        R = real.scenes(sim.OUT.parent / 'pose' / name, how, eyes)
        sim.keep(f'{gate}_{name}_{how}', R)
        ok, good = [r for r in R if r['ok']], sum(r['good'] for r in R)
        e = [d for r in ok for _, _, d in r['claims']]
        near = min(ok, key=lambda r: r['margin'], default=None)
        note = f"scenes POSE never saw; {len(e)} claims on {len(ok)} accepted; smallest margin {near['margin']:.3f} (scene {near['id']}); largest claimed error {max(e):.2f} in" if e else 'nothing accepted'
        lo, hi = share(len(ok) - good, len(R))
        out += [row(gate, f'{name}, {how}: accepted and right', good / len(R), '>=', share_ok, len(R), *share(good, len(R)), on='sim', note=note),
                row(gate, f'{name}, {how}: wrong accepted', len(ok) - good, '<=', 0, len(R), lo * len(R), hi * len(R), on='sim', note='; '.join(f"{r['id']} {r['kind']}: {r['wrong']}" for r in ok if not r['good']))]
        if e and gate == 'P3':
            out.append(row(gate, f'{name}, {how}: CELL off, 90 % within, in', float(np.quantile([r['shot'] for r in ok if r['shot'] is not None], .9)), '<=', .5, len(ok), on='sim'))
    return out


def pose_name(eyes=None):
    import hashlib
    from shotcam import hive
    h = lambda f: hashlib.sha256(Path(f).read_bytes()).hexdigest()[:8]
    c = Path(split.MODELS) / 'corners.onnx'
    return f'hive.py {h(hive.__file__)}' + (f' + corners net {h(c)}' if eyes is not None and c.exists() else '')


@gate('P3')
def p3():
    from shotcam import net
    e = net.Eyes(models=str(split.MODELS), device='cpu')
    NET[0] = pose_name(e)
    return poses('P3', POSES, 'net', .95, e)


@gate('P4')
def p4():
    NET[0] = pose_name()
    return poses('P4', POSES, 'clicks', 1.) + poses('P4', POSES, 'clicksF', 1.)


@gate('retry')
def retry():
    """beside P3 and P4, never instead: how far a person gets who does what the page says"""
    from eval import real, sim
    from shotcam import net
    e, out = net.Eyes(models=str(split.MODELS), device='cpu'), []
    NET[0] = pose_name(e)
    for light, first in (('garage', 910), ('warm', 940), ('sodium', 970)):
        R = real.retries(light, first, 20, e)
        sim.keep('retry_' + light, R)
        for k, what in enumerate(('by itself', 'after clicks', 'after a step and fresh clicks', 'after a lamp too'), 1):
            g = sum(0 < r['tried'] <= k for r in R)
            out.append(row('retry', f'{light}: has a pose {what}', g / len(R), '>=', None, len(R), *share(g, len(R)), on='sim', note='laptop near the planned spot'))
        out.append(row('retry', f'{light}: wrong poses accepted over all tries', sum(len(r['wrong']) for r in R), '<=', 0, len(R), on='sim', note=str([(r['seed'], r['wrong']) for r in R if r['wrong']])[:300]))
    return out


@gate('P1')
def p1(on):
    """real HIVE views, one picture each, focal length unknown. Truth is only the label's tip state; the place is judged by eye on data/eval/pose/p1_*.jpg"""
    import cv2
    from eval import real, sim
    from shotcam import hive, net
    from shotcam.types import Cal
    if on != 'dev':
        raise PermissionError('hold views: POSE used the look for hive.py')
    e = net.Eyes(models=str(split.MODELS), device='cpu')
    NET[0], R, tiles = pose_name(e), [], []
    dev = {k[:11] for k, r in split._clips().sources().items() if r['set'] == 'dev'}
    far = {'audience': 'scoring', 'scoring': 'audience'}
    for r in real.rows(real.V / 'labels' / 'hive_views.tsv'):
        if r['video'][:11] not in dev:
            continue
        im = cv2.imread(str(real.V / 'frames' / r['file']))
        z = 1920 / im.shape[1]
        im = im if z == 1 else cv2.resize(im, None, fx=z, fy=z)
        p = real.solved([im], Cal(f=1250, f_sd=330), None, e)
        said = {c: r['camera_side'] if r[c + '_up'] == 'N' else far[r['camera_side']] for c in ('red', 'blue') if r['camera_side'] in far and r[c + '_up'] in ('N', 'F')}
        bad = [c for c, v in said.items() if p.up.get(c) in far and p.up[c] != v]
        R.append(dict(file=r['file'], clip=r['video'][:11], ok=bool(p.ok), why=p.why, bad=bad, checked=sum(p.up.get(c) in far for c in said), margin=float(p.margin)))
        if p.ok:
            x, y, X, Y = (float(r[k]) * z for k in ('x0', 'y0', 'x1', 'y1'))
            o = hive.draw(im, p)[max(0, int(y) - 60):int(Y) + 200, max(0, int(x) - 80):int(X) + 80]
            o = cv2.resize(o, (400, 300))
            tiles.append(cv2.putText(o, f"{len(R) - 1} {r['video'][:5]} {'BAD' if bad else ''}", (5, 290), 0, .6, (0, 255, 255), 2))
    for i in range(0, len(tiles), 20):
        q = tiles[i:i + 20] + [np.zeros((300, 400, 3), 'u1')] * (-len(tiles[i:i + 20]) % 5)
        cv2.imwrite(str(sim.OUT.parent / 'pose' / f'p1_{i // 20}.jpg'), np.vstack([np.hstack(q[k:k + 5]) for k in range(0, len(q), 5)]))
    sim.keep('P1', R)
    ok, V = [r for r in R if r['ok']], real.videos(R)
    f = lambda q: float(np.mean([r['ok'] for r in q]))
    return [row('P1', 'real views accepted', f(R), '>=', .85, len(R), *real.by_video(V, f), on=on, note=f"{len(V)} dev videos; the rest asks for clicks; smallest margin {min(r['margin'] for r in ok):.3f}"),
            row('P1', 'accepted against the label (tip state of either HIVE)', sum(bool(r['bad']) for r in ok), '<=', 0, len(ok), on=on, note=f"{sum(r['checked'] for r in ok)} claims had a label; place by eye only; no pictures without a HIVE run")]


@gate('L1')
def l1(on, eyes):
    """the painted half: the program's light test in every kind of light, on rendered still pictures, true pose. Each room is kept as soon as it is done"""
    import gc, json
    from eval import real, sim
    from rehearse import matrix, world
    from shotcam import geom, search, worker
    book = sim.OUT / f"l1_{NET[0].split()[0].replace('@', '_')}_{sim.code(*sim.FLIGHT)[5:]}.jsonl"
    R = [json.loads(l) for l in open(book)] if book.exists() else []
    done, out = {(r['light'], r['lux'], r['seed']) for r in R}, []

    def room(light, lux, seed):
        w, fr = world.World(seed=seed, light=light, lux=lux), []
        while len(fr) < 75:
            w.step()
            while (f := w.read()) is not None:
                fr.append(f)
        told, op = {}, geom.opening('red', 'scoring', w.pose.tilt['red'])
        n, of = search.light_test(fr, eyes, w.pose, op, worker.crop(w.pose, 'red'), seed=seed, told=told)
        return dict(light=light, lux=lux, seed=seed, found=n, of=of, ghosts=told['ghosts'], bursts=told['bursts'])
    for seed in (300, 301):
        for i, (light, lux) in enumerate(matrix.ROOMS):
            if (light, lux, seed + 10 * i) not in done:
                r = real.patient(lambda: room(light, lux, seed + 10 * i))
                gc.collect()
                R.append(r)
                with open(book, 'a') as f:
                    f.write(json.dumps(r, default=float) + '\n')
                print({k: r[k] for k in r if k != 'bursts'}, flush=True)
    for light, lux in matrix.ROOMS:
        q = [r for r in R if (r['light'], r['lux']) == (light, lux)]
        k, n = sum(r['found'] for r in q), sum(r['of'] for r in q)
        out.append(row('L1', f"painted balls found: {light}{f' {lux} lux' if lux else ''}", k / n, '>=', .90 if lux == 4 else .97, n, *share(k, n), on='sim',
                       note=f"{len(q)} rendered rooms, painted balls, true pose; rendered balls not run; ghosts {sum(r['ghosts'] for r in q)} in {10 * len(q)} bursts"))
    return out


# found, thrown away for pose, sure, wrong among sure; height is absolute for normal light, against the paired ordinary-light twin for the others
LIGHT = dict(normal=(.99, .02, .90), warm=(.98, .03, .85), glare=(.99, .03, .85))


def light_rows(what, R, plain=None, need=0):
    """the limits set on 12-30 for one kind of light. Balls of a burst without a pose count as not found: nobody scores them"""
    f, thrown, sure_ = LIGHT[what.split()[0]]
    B = [b for r in R for b in r['balls']] + [dict(found=False)] * sum(4 for r in R if not r['balls'])
    got = [b for b in B if b['found']]
    sure = [b for b in got if b['got'] != '?']
    err = lambda q: [abs(b['h_got'] - b['h']) for b in q if b['found'] and b['h'] is not None and np.isfinite(b['h']) and np.isfinite(b['h_got'])]
    k, w, lost = len(got), sum(b['got'] != b['outcome'] for b in sure), sum(not r['used'] and not r['why'].startswith('First burst') for r in R)
    kw = dict(on='sim')
    e = err(B)
    out = [row(what, 'balls found', k / len(B), '>=', f, len(B), *share(k, len(B)), need=4 * need, **kw),
           row(what, 'balls found and good enough to use', sum(b.get('grade') != 'X' for b in got) / len(B), '>=', None, len(B), note='grade X left out: the program shows such a ball but does not learn from it', **kw),
           row(what, 'ghosts a burst', sum(r['ghosts'] for r in R) / len(R), '<=', .02, len(R), need=need, **kw),
           row(what, 'outcome sure', len(sure) / max(k, 1), '>=', sure_, k, *share(len(sure), max(k, 1)), **kw),
           row(what, 'wrong among sure', w / max(len(sure), 1), '<=', .02, len(sure), *share(w, max(len(sure), 1)), note='in or not in is wrong for %d of %d; said/true: %s' % (sum((b['got'] == 'in') != (b['outcome'] == 'in') for b in sure), w, ', '.join(f"{b['got']}/{b['outcome']}" for b in sure if b['got'] != b['outcome'])[:200]), **kw),
           row(what, 'misses called in', sum(b['got'] == 'in' for b in got if b['outcome'] != 'in') / max(1, sum(b['outcome'] != 'in' for b in got)), '<=', .02, sum(b['outcome'] != 'in' for b in got),
               *share(sum(b['got'] == 'in' for b in got if b['outcome'] != 'in'), max(1, sum(b['outcome'] != 'in' for b in got))), note='of all found balls that missed or bounced out; flatters a table', **kw),
           row(what, 'bursts thrown away', lost / len(R), '<=', thrown, len(R), *share(lost, len(R)), need=need, note='; '.join(f"{r['seed']}: {(r['why'] or r['pose_why'])[:50]}" for r in R if not r['used'] and not r['why'].startswith('First burst'))[:600], **kw),
           row(what, 'thrown away only by the rule for a first burst', sum(r['why'].startswith('First burst') for r in R) / len(R), '<=', None, len(R), note='here every burst is a first one, in a session one in about 15', **kw),
           row(what, 'pose without a click', sum(r['pose'] for r in R) / len(R), '>=', None, len(R), **kw),
           row(what, 'wrong poses accepted', sum(bool(r.get('pose_wrong')) for r in R), '<=', 0, len(R), **kw),
           row(what, 'light test green though under 90 % found', sum((r.get('light_found') or 0) >= 38 and sum(b['found'] for b in r['balls']) < 3.6 for r in R) if what != 'normal' else math.nan, '<=', None, len(R),
               note='one burst has 4 balls, so this counts bursts with a miss; the limit is judged on the whole set below', **kw)]
    if e and plain is None:
        out += [row(what, 'height, median in', float(np.median(e)), '<=', .2, len(e), **kw), row(what, 'height, 90 % in', float(np.quantile(e, .9)), '<=', .6, len(e), **kw)]
    elif e:
        a = err([b for r in plain for b in r['balls']])
        out += [row(what, 'height, median: worse than its ordinary twin by, in', float(np.median(e) - np.median(a)), '<=', .1, len(e), note=f'{np.median(e):.2f} against {np.median(a):.2f}', **kw),
                row(what, 'height, 90 %: worse than its ordinary twin by, in', float(np.quantile(e, .9) - np.quantile(a, .9)), '<=', .3, len(e), note=f'{np.quantile(e, .9):.2f} against {np.quantile(a, .9):.2f}', **kw)]
    return out


@gate('normal')
def normal(eyes):
    """60 fresh bursts in plain light: a veto. The same pictures for every version of the program"""
    from eval import sim
    tag = sim.program_code()
    NET[0] = f'program {tag}, {NET[0]}'
    return light_rows('normal', sim.films('normal', eyes, tag), need=60)


@gate('light')
def light(eyes):
    """RENDER's warm and glare bursts and their ordinary twins"""
    from eval import sim
    tag, out = sim.program_code(), []
    NET[0] = f'program {tag}, {NET[0]}'
    R = {r['seed']: r for r in sim.films('light-test', eyes, tag)}
    pairs = [(r, R[k + '-plain']) for k, r in R.items() if k + '-plain' in R]
    twins = [r for k, r in R.items() if k.endswith('-plain')]
    if twins:
        out += light_rows('normal twins', twins, need=60)
    M = {q['seed']: q['measured'] for q in sim.rendered(split.VISION / 'data' / 'render' / 'light-test')}
    of = lambda a, what: a['seed'].startswith(what.split()[0]) and (a['light'] == 'crinkle') == ('crinkle' in what) and ('balance' not in what or M.get(a['seed'], {}).get('balance') == float(what.split()[-1]))
    for what, n in (('warm', 40), ('warm balance 1', 0), ('warm balance 0.5', 0), ('warm balance 0', 0), ('glare', 60), ('glare crinkle', 0)):
        q = [p for p in pairs if of(p[0], what)]
        if q:
            out += light_rows(what, [a for a, _ in q], [b for _, b in q], need=n)
        c = [p for p in q if M.get(p[1]['seed'], {}).get('blown', 0) <= .05]  # ordinary twins that have no bright spot of the room's own
        if len(c) < len(q) and what in ('warm', 'glare'):
            out += light_rows(what + ' with clean twins', [a for a, _ in c], [b for _, b in c])
    for kind in sorted({a['light'] + f" {a['strength']}" for a, _ in pairs if a['seed'].startswith('glare')}):
        q = [a for a, _ in pairs if a['light'] + f" {a['strength']}" == kind]
        k, n = sum(b['found'] for a in q for b in a['balls']), 4 * len(q)
        out.append(row('glare', 'balls found: ' + kind, k / n, '>=', None, n, *share(k, n), on='sim'))
    for lo, hi in ((0, .02), (.02, .1), (.1, .3), (.3, 1.01)):
        q = [a for a, _ in pairs if a['seed'].startswith('glare') and lo <= M.get(a['seed'], {}).get('blown', math.nan) < hi]
        if q:
            k, n = sum(b['found'] for a in q for b in a['balls']), 4 * len(q)
            out.append(row('glare', f'balls found, {lo:.0%}-{min(hi, 1):.0%} of the CELL outline blown out', k / n, '>=', None, n, *share(k, n), on='sim', note=f"{len(q)} bursts, thrown away {sum(not a['used'] for a in q)}"))
    return out


REAL_LIGHT = {  # dev clips by what is written in clips.py and what I see in them
    'warm': ('9H1gg_0h4Tw', '8sWHOID8hF8', 'gudMYylSM-U', 'cC5v2OGcwso', 'R7aMMV7TSXI'),
    'glare': ('495akYrSr2U', 'OWhxMzci9P4', 'DnMONDSvPd8', 'S1qn8NhtOgA'),
    'normal': ('0xuCGAAgc4k', 'VJnJ6ZrE0mM', 'o4KXMoj3d74', 'Cw-tVeKDDIo', '0fcxhiDK4ik', '2SspkRy6XVw', 'SBdDiMB-QHU', 'bGphou3cJjw', 'VlaRRecj1-A')}


@gate('clips')
def clips(eyes):
    """the real dev clips with warm light or glare, by name; the rest beside them. Few balls each: read the counts"""
    from eval import real, sim
    tag = sim.program_code()
    NET[0] = f'program {tag}, {NET[0]}'
    A, B, out = real.recall(eyes, 'dev'), real.whole_frames(eyes, 'dev'), []
    C = [r for r in real.paths(eyes, 'dev', f'dev_{tag}') if 'found' in r]
    for what, names in REAL_LIGHT.items():
        for name in (*names, 'all'):
            mine = lambda r: r['clip'][:11] in (names if name == 'all' else (name,))
            a, b, c = [r['p'] >= .2 for r in A if mine(r)], [r for r in B if mine(r)], [r['found'] for r in C if mine(r)]
            p = [q >= .2 for r in b for q in r['p']]
            for label, v in (('scanner\'s balls with a mark at .2', a), ('every labelled flying ball with a mark at .2', p), ('path search finds the shot', c)):
                if v:
                    out.append(row(what, f'{name}: {label}', float(np.mean(v)), '>=', None, len(v), *share(sum(v), len(v)), on='dev'))
            if b:
                out.append(row(what, f'{name}: false marks a frame at .3', float(np.mean(real.false_marks(b, .3))), '<=', None, len(b), on='dev'))
    N = real.whole_frames(eyes, 'new')
    for what in ('warm', 'glare', 'normal'):
        mine = [r for r in N if r['light'] == what]
        for name in (*sorted({r['clip'] for r in mine}), 'all'):
            q = [r for r in mine if name in (r['clip'], 'all')]
            p = [v for r in q for v in r['p']]
            for th in (.2, .3):
                if p:
                    k = sum(v >= th for v in p)
                    out.append(row(what, f'{name}: labelled flying ball with a mark at {th}', k / len(p), '>=', None, len(p), *share(k, len(p)), on='new', note='videos nobody trained on; one look by one person, so flattered'))
            out.append(row(what, f'{name}: marks on nothing labelled, a frame at .3', sum(int(((r['P'][:, 3] >= .3) & (r['kind'] == 'n')).sum()) for r in q) / len(q), '<=', None, len(q), on='new',
                           note='an upper limit: resting and rolling balls are not all labelled'))
        # two nets are only comparable at the same number of false marks: each gets its own threshold
        first = [r for r in mine if r['clip'][:4] in ('DMpg', '_5pU', 'RYQP', 'xkQm', 'faEW')] if what == 'warm' else []
        for name, q in (('all', mine), ('the first 5 clips', first)):
            p = [v for r in q for v in r['p']]
            wrong = sorted((float(v) for r in q for v in r['P'][r['kind'] == 'n'][:, 3]), reverse=True)
            for much in (.5, 1, 2) if p else ():
                n = int(much * len(q))
                th = wrong[n] if n < len(wrong) else 0.
                k = sum(v > max(th, .01) for v in p)
                out.append(row(what, f'{name}: labelled flying balls found at {much:g} false a frame', k / len(p), '>=', None, len(p), *share(k, len(p)), on='new', note=f'{k} balls, threshold {th:.3f}'))
    sim.keep('new_frames_' + tag, [dict(file=r['file'], light=r['light'], p=r['p']) for r in N])
    return out


@gate('F1')
def f1():
    from eval import sim
    out = []
    NET[0] = sim.code(*sim.FLIGHT)
    for name, kw in sim.F1.items():
        R = sim.many(name, kw, 60)
        sim.keep('f1_' + name.split(',')[0].replace(' ', '_').replace(':', ''), R)
        B = [b for r in R for b in r['rows']]
        k, g = sum(b['found'] for b in B), sum(r['ghosts'] for r in R)
        out.append(row('F1', 'found: ' + name, k / len(B), '>=', .90 if name.startswith('balls .10 s') else .97, len(B), *share(k, len(B)), on='sim'))
        out.append(row('F1', 'ghosts a burst: ' + name, g / len(R), '<=', .02, len(R), on='sim'))
    return out


@gate('F3')
def f3():
    """balls with twice the usual spread of speed; near an edge = centre within 2 in of the opening's edge"""
    from eval import sim
    NET[0] = sim.code(*sim.FLIGHT)
    R = sim.many('f3', dict(gap=(.25, .6), miss=.15, false=3., clump=0, off=False, spread=.045, wrong_pose=True), 100, first=1000)
    sim.keep('f3', R)
    B = [b for r in R for b in r['rows'] if b['found'] and b['edge'] == b['edge']]
    near = [b for b in B if abs(b['edge']) < 2]
    out = [row('F3', 'share of balls within 2 in of the edge', len(near) / len(B), '>=', None, len(B), on='sim', note='the row asks for half')]
    for name, q in (('all', B), ('near an edge', near)):
        sure = [b for b in q if b['got'] != '?']
        bad = sum(b['got'] != b['end'] for b in sure)
        side = sum((b['got'] == 'out') != (b['end'] == 'out') for b in sure)
        out += [row('F3', 'wrong among sure, ' + name, bad / max(1, len(sure)), '<=', .02, len(sure), *share(bad, len(sure)), on='sim', note='through the opening or not is wrong for %d of them' % side),
                row('F3', 'sure, ' + name, len(sure) / max(1, len(q)), '>=', .80, len(q), *share(len(sure), len(q)), on='sim')]
    return out


@gate('T2')
def t2():
    from eval import sim
    NET[0] = sim.code(*sim.TUNER)
    R = [r for r in sim.sessions('t2', ['none'], 200, 70000) if 'crash' not in r]
    out = []
    for k, what, med, p10 in (('w42', '42-72 in', .94, .86), ('w33', '33-72 in', .92, .80)):
        v = [r[k] for r in R]
        out += [row('T2', 'worst make rate / best, %s: median' % what, float(np.median(v)), '>=', med, len(v), on='sim'),
                row('T2', 'worst make rate / best, %s: worst tenth' % what, float(np.quantile(v, .1)), '>=', p10, len(v), on='sim')]
    return out


@gate('T3')
def t3():
    from eval import sim
    NET[0] = sim.code(*sim.TUNER)
    lim = dict(cam2=.92, camdrift=.90, labels5=.92)
    R = [r for r in sim.sessions('t3', list(lim), 100, 71000) if 'crash' not in r]
    return [row('T3', 'worst of 42-72 in, median: ' + f, float(np.median([r['w42'] for r in R if r['fault'] == f])), '>=', m, sum(r['fault'] == f for r in R), on='sim') for f, m in lim.items()]


@gate('S1')
def s1():
    """reads what the long run (python -m eval.sim s1 ...) has so far; the count says how far it is"""
    import json
    from collections import defaultdict
    from eval import sim
    files = sorted(sim.OUT.glob(f's1_{sim.code(*sim.TUNER)[5:]}.jsonl'))  # an older tuner's run says nothing about this one
    if not files:
        raise FileNotFoundError('no S1 run of this tuner code yet: python -m eval.sim s1 ...')
    NET[0] = 'code ' + files[-1].stem[3:]
    g = defaultdict(list)
    with open(files[-1]) as f:
        for l in f:
            r = json.loads(l)
            g[r['fault']].append(r)
    out, tot, bad = [], 0, 0
    for f, R in g.items():
        k = sum(sim.silent(r) for r in R)
        tot, bad = tot + len(R), bad + k
        out.append(row('S1', 'silent wrong: ' + f, k / len(R), '<=', .02, len(R), *share(k, len(R)), on='sim', need=300, note='passed %d, crashed %d; the row asks for 300' % (sum(r['passed'] for r in R), sum('crash' in r for r in R))))
    out.append(row('S1', 'silent wrong: all', bad / tot, '<=', .01, tot, *share(bad, tot), on='sim', need=300 * len(g)))
    k = sum(not r['passed'] for r in g['none'])
    out.append(row('S1', 'PASS withheld without a fault', k / len(g['none']), '<=', .15, len(g['none']), *share(k, len(g['none'])), on='sim', need=300))
    return out


SUITES = {  # rows that stand as tests of their owners. They say less than the row: the note says so
    'T1': ('tests.test_tune.Port', '50 saved logs against the prototype, .1 %'),
    'R1': ('tests.test_robot', 'the Python copy of the rules; the Java itself is bb cycle'),
    'R2': ('tests.test_link', 'through rehearse/wire.py'),
    'S3': ('tests.test_app.Whole', 'toy pictures, not 50 random moments'),
    'P5': ('tests.test_wave', 'not the 40 cameras of the row'),
}


def suite(g):
    def f():
        import re, subprocess
        name, what = SUITES[g]
        if not (HERE.parent / 'tests' / (name.split('.')[1] + '.py')).exists():
            return [dict(row(g, 'no such test yet: ' + name, math.nan, '>=', None, 0, on='sim', net=False), verdict='not run')]
        q = subprocess.run([sys.executable, '-W', 'ignore', '-m', 'unittest', name], cwd=HERE.parent, capture_output=True, text=True, errors='replace', creationflags=getattr(subprocess, 'CREATE_NO_WINDOW', 0), timeout=1500)
        n = int((re.findall(r'Ran (\d+) test', q.stderr) or [0])[0])
        bad = sum(map(int, re.findall(r'(?:failures|errors)=(\d+)', q.stderr.splitlines()[-1] if q.stderr else '')))
        names = re.findall(r'^(?:FAIL|ERROR): (\S+)', q.stderr, re.M)
        return [row(g, "owner's test " + name, (n - bad) / n if n else math.nan, '>=', 1., n, on='sim', net=False, note=f"{what}; failed: {', '.join(names) or 'none'}")]
    return f


for _g in SUITES:
    GATES[_g] = suite(_g)


FREEZES = {'e77f65b7': ('first freeze 12-31 01:52', (2, 3, 5)), '7c390549': ('second freeze 12-31 03:23', (15, 16, 18))}  # program -> its counting seeds, fixed before any of them ran


@gate('S2')
def whole_sessions():
    """whole sessions of the frozen programs out of data/eval/matrix/one.jsonl. Clean = saved, no wrong sure outcome, table >= .85 of the best from 42 to 72 in, no burst thrown away (read from the session's own log)"""
    import re
    book = HERE.parent / 'data' / 'eval' / 'matrix'
    R = [r for r in map(json.loads, open(book / 'one.jsonl', encoding='utf8')) if r.get('code') in FREEZES and r.get('folder') and r['fault'] not in ('parks_edge',)]
    out = []
    for code, (name, seeds) in FREEZES.items():
        streak = 0
        for r in sorted((r for r in R if r['code'] == code), key=lambda r: (not (r['fault'] == 'none' and r['seed'] in seeds), seeds.index(r['seed']) if r['seed'] in seeds else 0)):
            t, log = r['truth'] or {}, (book / 'sessions' / r['folder'] / 'log.txt').read_text(encoding='utf8')
            share = min((g / b for g, b in zip(t.get('got', [])[6:], t.get('best', [])[6:])), default=0.)
            gone = re.findall(r"burst (\d+)(?: thrown away: |: (?=[^\n]*(?:doesn't count|Same spot again)))([^\n]{0,60})", log)
            counts = r['fault'] == 'none' and r['light'] == 'garage' and r['seed'] in seeds
            clean = r['end'] == 'saved' and not r['wrong'] and share >= .85 and not gone
            streak += counts and clean
            what = f"{r['light']} {r['fault'] if r['fault'] != 'none' else ''} seed {r['seed']}".replace('  ', ' ')
            note = f"{name}; {r['end'][:60]}; {log.count('burst_start')} bursts shot, thrown away {gone or 'none'}; {r['found']} of {r['flew']} found, {r['wrong']} wrong of {r['sure']} sure, height {r['h_median'] or 0:.2f} in; page: {r['story'][-1][2]}"
            if counts:
                out.append(row('S2', what + ', counts: clean', float(clean), '>=', 1, 1, on='sim', net=False, note=note + f'; table {share:.3f}'))
            else:
                out.append(row('S2', what + ': table against the best, 42-72 in', share if r['saved'] else math.nan, '>=', .85 if r['saved'] else None, 1, on='sim', net=False, note=note))
        out.append(row('S2', f'{name}: clean counting sessions of the three', streak, '>=', 3, 3, on='sim', net=False, note='seeds ' + ', '.join(map(str, seeds)) + '; the first that is not clean ends the count'))
    for r in out:  # run before this row was written, some of them on older files of rehearse/
        r['note'] = r['note'].rsplit('; world ', 1)[0]
    return out


def run(names, on='dev', models=None):
    eyes, out = None, []
    for g in names:
        t = time.time()
        try:
            needs = GATES[g].__code__.co_varnames[:GATES[g].__code__.co_argcount]
            if 'eyes' in needs and eyes is None:
                eyes, NET[0] = split.eyes(models, DEVICE[0])
                print('net', NET[0], flush=True)
            R = GATES[g](**{k: v for k, v in dict(on=on, eyes=eyes).items() if k in needs})
        except Exception as e:
            traceback.print_exc()
            full = isinstance(e, MemoryError) or 'out of memory' in repr(e).lower()       # the PC was full: says nothing about the program
            R = [dict(row(g, 'the PC ran out of memory' if full else 'crashed', math.nan, '>=', None if full else 0, 0, on='sim' if g[0] in 'FTSRLQ' else on, note=repr(e)[:200]), verdict='not run' if full else 'FAIL')]
        table(R)
        print('   %s took %.0f s' % (g, time.time() - t), flush=True)
        save(R)
        out += R
    return out


def main(a):
    on, why, src = 'dev', None, split.MODELS
    if '--cpu' in a:
        a = [q for q in a if q != '--cpu']
        DEVICE[0] = 'cpu'
    if '--net' in a:
        i = a.index('--net')
        src = a[i + 1]
        a = a[:i] + a[i + 2:]
    if '--product' in a:
        DEVICE[0] = 'product'
        a.remove('--product')
    if '--hold' in a:
        i = a.index('--hold')
        on, why = 'hold', ' '.join(a[i + 1:i + 2])
        a = a[:i] + a[i + 2:]
        if not why:
            sys.exit('--hold needs a reason')
    if a:
        bad = [g for g in a if g not in GATES]
        if bad:
            sys.exit('not built: ' + ' '.join(bad))
        models, NET[0] = split.pin(src)
        if on == 'hold':
            for g in a:
                split.look(g, why, True, NET[0])
        run(a, on, models)
        return
    R = load()
    for r in R:
        r['value'] = r['value'] or 'nan'
    table(R)
    have = {r['gate'] for r in R}
    for q in ROWS:
        if q.split()[0] not in have:
            print('not run  ' + q)


if __name__ == '__main__':
    split._clips().low()
    main(sys.argv[1:])
