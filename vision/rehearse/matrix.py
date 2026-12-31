"""whole sessions of the real app in the full world: 12 rooms and lights, then the faults. One line a session -> data/eval/matrix/<name>.jsonl

    python -m rehearse.matrix rooms [first seed]          the 12 rooms
    python -m rehearse.matrix faults [first seed]         every fault once, in an easy room
    python -m rehearse.matrix one LIGHT FAULT SEED        a single session, told step by step
    python -m rehearse.matrix show
    ... --truth     evidence from what was drawn, no net and no light test: 10 x faster, and NOT gate S2"""
import json
import os
import sys
import time
import traceback
from pathlib import Path

import numpy as np

VISION = Path(__file__).resolve().parents[1]
OUT = VISION / 'data' / 'eval' / 'matrix'
TRUTH, CODE = [False], ['']
# kinds of train/isp_gpu.light and lux; None = what the kind draws. Any other word would quietly become 'half'
ROOMS = [('garage', None), ('gym', None), ('warm', None), ('window', None), ('sodium', None), ('dark', 10), ('dark', 4), ('garage', 60), ('washed', None), ('half', None), ('glare', None), ('coloured', None)]


def session(light, lux, fault, seed, say=print, most=1500):
    """-> one row: how it ended and how good the table really is"""
    from rehearse import faults, world  # world puts train/ on the path
    t = time.time()
    row = dict(light=light, lux=lux, fault=fault, seed=seed, code=CODE[0])
    run = None
    import isp_gpu
    if light not in isp_gpu.KINDS:
        raise ValueError(f'{light}: no such light')
    try:
        w = world.World(seed=seed, light=light, lux=lux, fault=fault if fault in faults.SHOOTER else 'none')
        faults.put(w, fault)
        run = world.Run(w, OUT / 'sessions', f'{light}-{lux or "own"}-{fault}-{seed}-{int(t)}', world.TRUTH if TRUTH[0] else None)
        row['end'] = run.finish(most, log=say)
        balls, ghosts = run.balls()
        used = [b for b in balls if b['used']]
        err = [b['h_got'] - b['h'] for b in used if b['found'] and b['h'] is not None and b.get('grade') != 'X' and np.isfinite(b['h_got'])]
        sure = [b for b in used if b['found'] and b['got'] != '?']
        name = dict(over='out', short='out', wide='out', rim='out', tipped='in')
        row.update(net=world.NET['name'], clicked=run.clicked, kept=getattr(w, 'kept', 0), again=getattr(w, 'again', 0), emptied_by_hand=getattr(w, 'by_hand', 0), saved=run.app.saved is not None, bursts=len(run.app.plan.get('bursts', [])), flew=len(balls), found=sum(b['found'] for b in balls), ghosts=ghosts,
                   h_median=float(np.median(np.abs(err))) if err else None, h_mean=float(np.mean(err)) if err else None, h_p90=float(np.quantile(np.abs(err), .9)) if err else None,
                   sure=len(sure), wrong=sum(name.get(b['truth'], b['truth']) != b['got'] for b in sure), seconds=round(w.t), pictures=w.rendered, truth=run.judge(),
                   pose=pose_error(run), folder=run.session.dir.name, balls=balls)
        said = (run.session.dir / 'log.txt').read_text(encoding='utf8').splitlines()
        row.update(shot=sum('burst_start' in q for q in said), lost_bursts=[q[9:160] for q in said if 'thrown away' in q or "doesn't count" in q or 'Same spot again' in q])  # one that is broken off while it flies isn't in the plan
        row['silent_wrong'] = bool(row['saved'] and row['truth'] and row['truth']['worst'] < .8)
    except Exception as e:
        row.update(end='crash: ' + repr(e)[:300], trace=traceback.format_exc()[-1500:], saved=False, silent_wrong=False)
    row['wall'] = round(time.time() - t)
    if run:
        row['story'] = run.story[-60:]
        run.session.close()
    return row


def pose_error(run):
    """where the program believes the up CELL's aim point is against the truth, px and in at the CELL; None: never found"""
    from shotcam import geom
    p, true = run.app.plan.get('pose'), run.world.pose
    if p is None:
        return None
    x = geom.aim_point(geom.opening('red', 'scoring', 30.0))
    (a, za), (b, _) = geom.project(p, x), geom.project(true, x)
    px = float(np.hypot(*(a - b)))
    return dict(px=px, inches=px * float(za) / p.cal.f, f=p.cal.f / true.cal.f - 1, camera=float(np.linalg.norm(p.camera - true.camera)), ok=bool(p.ok))


def run(name, todo):
    OUT.mkdir(parents=True, exist_ok=True)
    name += '_truth' * TRUTH[0]
    f = OUT / f'{name}.jsonl'
    done = {(r['light'], r['lux'], r['fault'], r['seed']) for r in load(name)}
    for q in todo:
        if tuple(q) in done and not name.startswith('one'):
            continue
        print('==', *q, flush=True)
        r = session(*q, say=lambda s: print(s, flush=True))
        with open(f, 'a', encoding='utf8') as o:
            o.write(json.dumps(r, default=float) + '\n')
        print(line(r), flush=True)


def load(name):
    f = OUT / f'{name}.jsonl'
    return [json.loads(l) for l in open(f, encoding='utf8')] if f.exists() else []


def clicks_of(true, seed, feet=True):
    """like world.Run.mouse: 4 corners and up to 3 feet, 5 px off"""
    from shotcam import geom
    X = np.concatenate([np.concatenate([geom.rim('red', 'scoring', e, true.tilt['red'])[:2] for e in geom.RIMS]), geom.feet()])
    px, z = geom.project(true, X)
    f = [i for i in range(4, 8) if z[i] > 10 and 8 < px[i][0] < 1912 and 8 < px[i][1] < 1072][:3]
    return (px + np.random.default_rng([seed, 66, 0]).normal(0, 5 / 2 ** .5, px.shape))[[0, 1, 2, 3, *(f if feet and len(f) > 1 else [])]]


SETUP = OUT.parent / os.environ.get('SETUP', 'setup')  # rooms an owner must not have seen: another folder


def heights_off(p, true, stations=(36, 45, 54, 66)):
    """in: how much too high and too far along U the program measures a perfect flight with pose p: a true path seen by the true camera, no noise, fitted by flight.solve like a burst's ball"""
    from shotcam import flight, geom
    op, mine = (geom.opening('red', 'scoring', q.tilt['red']) for q in (true, p))
    aim, out = geom.aim_point(op), -op.N * [1, 1, 0]
    out, e, air = out / np.linalg.norm(out), [], flight.Air()
    for d in stations:
        b = np.array([*(aim + d * out)[:2], 11.6, 0, np.radians(62), np.arctan2(-out[1], -out[0]), air.cd, air.cl, 0.0])
        q = np.repeat(b[None], 400, 0)
        q[:, 3] = np.linspace(170, 330, 400)
        _, u, h, *_ = flight.crossing(q, op)
        i = int(np.nanargmin(np.abs(h - geom.AIM_H)))
        t = np.arange(.03, flight.crossing(q[i], op)[0][0] - .004, 1 / 30)
        o = flight.seen_path(q[i], true, t)[0]
        k = (o[:, 0] > 0) & (o[:, 0] < 1920) & (o[:, 1] > 0) & (o[:, 1] < 1080)
        if k.sum() < 4:
            e.append(None)
            continue
        m = np.column_stack([t, o[:, :2], np.full(len(t), air.px)])[k]
        f = flight.solve(q[i], air.sd, np.zeros(9), flight.cam15(p), m, air.jit)[0]
        _, u1, h1, *_ = flight.crossing(flight.applied(q[i], f)[0], mine)
        e.append((float(h1[0] - h[i]), float(u1[0] - u[i])))
    return [v and v[0] for v in e], [v and v[1] for v in e]


def setups(light, first, n):
    """the first 8 pictures of n Worlds and their true pose on disk: rendered once, judged by every version of the program"""
    from rehearse import world
    d = SETUP / light
    d.mkdir(parents=True, exist_ok=True)
    for seed in range(first, first + n):
        if (d / f'{seed}.json').exists():
            continue
        t = time.time()
        w = world.World(seed=seed, light=light)
        tilt = {k: float(w.deg(k, 0)) for k in w.tl}
        for i in range(8):
            (d / f'{seed}_{i}.jpg').write_bytes(w.film(1 + i / world.FPS, [], tilt, 100000 + i)[0])
        p = w.pose
        (d / f'{seed}.json').write_text(json.dumps(dict(seed=seed, R=p.R.tolist(), t=p.t.tolist(), f=p.cal.f, k1=p.cal.k1, row_s=p.cal.row_s, tilt=p.tilt)))
        print(light, seed, round(time.time() - t), 's', flush=True)


def tipped(light, first, n):
    """the same rooms with the RED CELL tipped, 8 pictures"""
    from rehearse import world
    d = SETUP / light
    for seed in range(first, first + n):
        if (d / f'{seed}_t7.jpg').exists() or not (d / f'{seed}.json').exists():
            continue
        w = world.World(seed=seed, light=light)
        for i in range(8):
            (d / f'{seed}_t{i}.jpg').write_bytes(w.film(3 + i / world.FPS, [], {**w.pose.tilt, 'red': -w.pose.tilt['red']}, 200000 + i)[0])
        print(light, seed, 'tipped', flush=True)


def tips(light, first, n):
    """a clicked pose, then: is the CELL seen up, and tipped"""
    import cv2
    from shotcam import geom, hive, worker
    d, f = SETUP / light, SETUP / f'{light}_{CODE[0]}_tips.jsonl'
    done = {json.loads(l)['seed'] for l in open(f)} if f.exists() else set()
    for seed in range(first, first + n):
        if seed in done or not (d / f'{seed}_t7.jpg').exists():
            continue
        clicks = clicks_of(true_pose(light, seed), seed)
        up, down = ([cv2.imread(str(d / f'{seed}_{k}{i}.jpg')) for i in range(8)] for k in ('', 't'))
        p = hive.solve(up, None, clicks=clicks, color='red')
        r = dict(seed=seed, ok=bool(p.ok))
        if p.ok:
            for name, q in (('up', up), ('tipped', down)):
                a = [worker.follow(hive, [im], p, 'red') for im in q[:4]]
                r[name] = dict(vote=hive.vote([hive.tip(im, p) for im in q])['red'], live=[k.up['red'] if k.ok else 'no' for k in a])
                if hasattr(hive, 'hangs'):
                    r[name]['hangs'] = [hive.hangs(q[k:k + 3], p, 'red') for k in (0, 4)]
            if hasattr(hive, 'hangs'):  # somebody steps in front of the HIVE at rest: never a tip
                x, _ = geom.project(true_pose(light, seed), geom.aim_point(geom.opening('red', 'scoring', 30.0)))
                r['front'] = []
                for side in (-150, -60, 0, 60, 150):
                    q = [im.copy() for im in up[:3]]
                    for k, im in enumerate(q):
                        a, b = int(x[0] + side + 12 * k), int(x[1])
                        cv2.rectangle(im, (a - 105, b - 60), (a + 105, 1079), (62, 48, 44), -1)
                        cv2.circle(im, (a, b - 120), 80, (104, 132, 176), -1)
                    r['front'].append(hive.hangs(q, p, 'red'))
        with open(f, 'a') as o:
            o.write(json.dumps(r) + '\n')
        print(light, r, flush=True)


def true_pose(light, seed):
    from dataclasses import replace
    from rehearse import world
    q = json.loads((SETUP / light / f'{seed}.json').read_text())
    a = world.camera(np.random.default_rng(0))
    return replace(a, R=np.array(q['R']), t=np.array(q['t']), tilt=q['tilt'], cal=replace(a.cal, f=q['f'], k1=q['k1'], row_s=q['row_s']))


def places(light, first, n, how=''):
    """the pose the program accepts in those pictures against the truth. how: '' the search alone | net: like the app, the net's corners first | strict: the same, but no search alone after a refusal | clicks: 4 corners | feet: and up to 3 feet | app: feet, and they agree with the automatic pose"""
    import cv2
    from shotcam import geom, hive
    d, f = SETUP / light, SETUP / f'{light}_{CODE[0]}{how and "_" + how}.jsonl'
    done = {json.loads(l)['seed'] for l in open(f)} if f.exists() else set()
    if how in ('net', 'strict', 'app'):
        from eval import real
        from rehearse import world
        eyes = world.Eyes()
    for seed in range(first, first + n):
        if seed in done or not (d / f'{seed}.json').exists():
            continue
        true, clicks = true_pose(light, seed), None
        imgs = [cv2.imread(str(d / f'{seed}_{i}.jpg')) for i in range(8)]
        if how in ('clicks', 'feet', 'app'):  # like world.Run.mouse
            X = np.concatenate([np.concatenate([geom.rim('red', 'scoring', e, true.tilt['red'])[:2] for e in geom.RIMS]), geom.feet()])
            px, z = geom.project(true, X)
            feet = [i for i in range(4, 8) if z[i] > 10 and 8 < px[i][0] < 1912 and 8 < px[i][1] < 1072][:3]
            px = px + np.random.default_rng([seed, 66, 0]).normal(0, 5 / 2 ** .5, px.shape)
            clicks = px[[0, 1, 2, 3, *(feet if how in ('feet', 'app') and len(feet) > 1 else [])]]
        t = time.time()
        said = ''
        if how == 'strict':  # what the net's corners refuse stays refused
            n = eyes.corners(imgs[0])
            p = hive.solve(imgs, None, corners=n if (n[:, 2] > .3).sum() >= 6 else None, color='red')
        elif how == 'net':
            p = real.solved(imgs, None, 'red', eyes)
        else:
            p = hive.solve(imgs, None, clicks=clicks, color='red')
        if how == 'app' and p.ok:  # the automatic pose first, then the clicks, then do they agree
            auto = real.solved(imgs, None, 'red', eyes)
            said = hive.agree(auto, p, clicks, 'red')
        facts = getattr(p, 'facts', None) or {}
        r = dict(seed=seed, ok=bool(p.ok) and not said, why=p.why or said, asks=str(facts.get('reason', '')).startswith('ask'), support=float(p.support or 0), margin=float(p.margin or 0), feet=float(p.feet_px), s=round(time.time() - t, 1))
        if p.support:
            balls, side = heights_off(p, true)
            r.update(balls=balls, side=side, up=p.up['red'], f=p.cal.f / true.cal.f - 1, camera=float(np.linalg.norm(p.camera - true.camera)), **{k: facts.get(k) for k in ('bars', 'total', 'halves', 'cell_sd', 'reason', 'ribs')})
        with open(f, 'a') as o:
            o.write(json.dumps(r, default=float) + '\n')
        print(light, seed, 'ok ' if r['ok'] else 'ASK' if r['asks'] else 'no ', 'balls ' + ' '.join('  -  ' if b is None else '%+.2f' % b for b in r.get('balls', [])) + '  side ' + ' '.join('  -  ' if b is None else '%+.1f' % b for b in r.get('side', [])) + '  support %.2f' % r['support'], r['why'], flush=True)


def line(r):
    t = r.get('truth') or {}
    return f"{r['light']:9} {str(r['lux'] or ''):4} {r['fault']:16} {r['seed']:3}  {r['end'][:70]:70}  bursts {r.get('bursts', 0):2} found {r.get('found', 0)}/{r.get('flew', 0)} ghosts {r.get('ghosts', 0)}" \
           f"  h {r.get('h_median') or float('nan'):.2f}  worst {t.get('worst', float('nan')):.2f} at {t.get('at', 0):.0f}  {'SILENT WRONG' if r['silent_wrong'] else ''} {r['wall']} s"


def settle():
    """all of the program at one moment (its owners go on editing) and room to stand: a full PC trims a process with a render window to 10 MB, 100 x slower"""
    import ctypes
    import hashlib
    import importlib
    import shotcam
    files = sorted(Path(shotcam.__file__).parent.glob('*.py'))  # a frozen copy may stand first on the path
    CODE[0] = hashlib.sha256(b''.join(f.read_bytes() for f in files)).hexdigest()[:8]
    print('program', CODE[0], files[0].parent, flush=True)
    for f in files:
        if f.stem not in ('__init__', '__main__'):
            importlib.import_module('shotcam.' + f.stem)
    sys.modules["shotcam.hive"]._lib()
    ctypes.windll.kernel32.SetProcessWorkingSetSizeEx(ctypes.c_void_p(-1), ctypes.c_size_t(900 << 20), ctypes.c_size_t(2600 << 20), 1)


if __name__ == '__main__':
    fast_ = __import__('rehearse.fast', fromlist=['low_priority'])
    fast_.low_priority()
    settle()
    from rehearse import faults, world
    TRUTH[0] = '--truth' in sys.argv
    if '--product' in sys.argv:
        import shotcam
        world.NET.update(device='product', models=Path(shotcam.__file__).parent / 'models')
        sys.path.append(str(VISION / '.venv' / 'Lib' / 'site-packages'))  # only the renderer's OpenGL comes from there: last on the path
        sys.argv.remove('--product')
    what, a = sys.argv[1], [q for q in sys.argv[2:] if q != '--truth']
    s0 = int(a[0]) if a and what in ('rooms', 'faults') else 1
    if what == 'rooms':
        run('rooms', [(l, x, 'none', s0 + i) for i, (l, x) in enumerate(ROOMS)])
    elif what == 'faults':
        run('faults', [('garage', None, f, s0 + 100 + i) for i, f in enumerate([*faults.FIELD, *faults.SHOOTER])])
    elif what == 'one':
        run('one', [(a[0], None, a[1], int(a[2]))])
    elif what == 'old':  # old <first> <n>: how good these robots' old table is, to pick seeds before any session
        from shotcam import worker
        t = worker.load(worker.REAL['tuner'])(away='right').table()
        for s in range(int(a[0]), int(a[0]) + int(a[1])):
            j = world.World(seed=s, light='garage').judge(t)
            print(s, 'old table: worst %.2f at %.0f' % (j['worst'], j['at']), flush=True)
    elif what == 'setups':  # setups <light> <first> <n>
        setups(a[0], int(a[1]), int(a[2]))
    elif what in ('tipped', 'tips'):  # tipped | tips <light> <first> <n>
        globals()[what](a[0], int(a[1]), int(a[2]))
    elif what == 'places':  # places <light> <first> <n> [clicks | feet]
        places(a[0], int(a[1]), int(a[2]), *a[3:4])
    else:
        for n in ('rooms', 'faults', 'one', 'rooms_truth', 'faults_truth', 'one_truth'):
            for r in load(n):
                print(line(r))
