"""the simulation rows of DESIGN 13 on evidence made from truth (tests/flightworld.py) and on whole tuning sessions (rehearse/fast.py). The program's own way through a burst is
copied from worker.run_burst: same box, same null, same limits. Nothing here chooses a threshold."""
import gc, hashlib, json, math, os, sys, time, zlib
from collections import Counter
from dataclasses import replace
from multiprocessing import Pool
from pathlib import Path

import numpy as np

HERE = Path(__file__).resolve().parent
VISION = HERE.parent
OUT = VISION / 'data' / 'eval' / 'sim'
DISTS = (33, 36, 45, 54, 66, 72)
F1 = {  # DESIGN's row: half the frames missed, 10 false a frame, a walking clump, guess 15 % off
    'as in DESIGN, balls .10-.9 s apart': dict(gap=(.1, .9)),
    'balls .10 s apart': dict(gap=(.1, .1001)),
    'balls .3-.9 s apart': dict(gap=(.3, .9)),
    'clear: 15 % missed, 3 false, no clump': dict(gap=(.2, .5), miss=.15, false=3., clump=0),
}


def code(*names):
    """which code the number belongs to"""
    h = hashlib.sha256()
    for n in names:
        h.update((VISION / n).read_bytes())
    return 'code ' + h.hexdigest()[:8]


FLIGHT = ('shotcam/search.py', 'shotcam/flight.py', 'shotcam/kernel/flight.c', 'tests/flightworld.py')
TUNER = ('shotcam/tune.py', 'shotcam/trust.py', 'rehearse/fast.py')


def low():
    os.environ.setdefault('OPENBLAS_NUM_THREADS', '1')
    if os.name == 'nt':
        import ctypes
        ctypes.windll.kernel32.SetPriorityClass(ctypes.c_void_p(-1), 0x4000)


def program(w, ev, pose, wide=True, floor=None):
    """what worker.run_burst does with a burst -> need, balls"""
    from shotcam import flight, search, worker
    noise = float(search.null(ev, pose, w.launch, w.op, wide=wide))
    need = max(search.NEED if floor is None else floor, 1.5 * noise)
    out = []
    for seed in search.find(ev, pose, w.launch, w.op, wide=wide, need=need):
        b = flight.fit(ev, pose, seed, w.launch, w.op)
        b.outcome, b.p_in = flight.outcome(ev, b, pose, w.op)
        out.append(b)
    return need, out


def burst(a):
    """one made-up burst -> one dict a ball that flew, ghosts"""
    seed, name, kw = a
    from shotcam import geom, worker
    from tests import flightworld as fw
    kw = dict(kw)
    eyes = {k: kw.pop(k, d) for k, d in dict(miss=.5, false=10., clump=3).items()}
    spread, wrong, floor = kw.pop('spread', None), kw.pop('wrong_pose', False), kw.pop('floor', None)
    rng = np.random.default_rng([seed, 991])
    d, side = DISTS[seed % 6], 1 if seed // 6 % 2 else -1
    guess = 1 + (.15 if seed // 12 % 2 else -.15) if kw.pop('off', True) else 1.
    if spread:
        kw['speed_sd'] = spread
    w = fw.world(rng, d, side, guess=guess, **kw)
    maker = fw.Eyes(w, seed=seed, **eyes)
    ev = maker.see(worker.crop(w.pose, 'red'))
    pose = w.pose
    if wrong:
        cov = fw.pose_error(pose, w.op)
        pose = fw.moved_pose(pose, rng.multivariate_normal(np.zeros(8), cov), cov)
    need, balls = program(w, ev, pose, floor=floor)
    ev = None
    gc.collect()
    pairs, lost, ghosts = fw.match([b.t0 for b in balls], w.shots)
    P = {j: balls[i] for i, j in pairs}
    from eval.sim import clear
    rows = []
    for j, s in enumerate(w.shots):
        b = P.get(j)
        rows.append(dict(seed=seed, set=name, d=d, side=side, found=b is not None, marks=maker.marks[j], frames=maker.frames[j], h=s.h, u=s.u, end=s.end, edge=clear(w.op, s.u, s.h),
                         **(dict(got=b.outcome, p=b.p_in, h_got=b.h, sd=float(np.sqrt(b.cov[1, 1])), grade=b.grade, score=b.score) if b else {})))
    return dict(rows=rows, ghosts=ghosts, need=need, seed=seed)


def clear(op, u, h):
    """how far the ball's centre passes inside the opening's edge, in. nan: never came there"""
    if not np.isfinite(u):
        return math.nan
    e = np.roll(op.poly, -1, 0) - op.poly
    m = np.stack([-e[:, 1], e[:, 0]], -1) / np.linalg.norm(e, axis=1)[:, None]
    return float(((np.array([u, h]) - op.poly) * m).sum(1).min())


def patient(a):
    """a full PC says nothing about a burst: again, later"""
    for _ in range(10):
        try:
            return burst(a)
        except MemoryError:
            time.sleep(15)
    return burst(a)


def many(name, kw, n, first=0, processes=1):
    """goes on where a run with the same code and settings stopped"""
    OUT.mkdir(parents=True, exist_ok=True)
    f = OUT / ('bursts_' + hashlib.sha256((repr((name, sorted(kw.items()))) + code(*FLIGHT)).encode()).hexdigest()[:12] + '.jsonl')
    old = {r['seed']: r for r in map(json.loads, open(f))} if f.exists() else {}
    todo = [(s, name, kw) for s in range(first, first + n) if s not in old]
    with open(f, 'a') as o, Pool(processes, low) as p:
        for r in p.imap_unordered(patient, todo):
            o.write(json.dumps(r, default=float) + '\n')
            o.flush()
    old = {r['seed']: r for r in map(json.loads, open(f))}
    return [old[s] for s in range(first, first + n)]


def keep(name, what):
    OUT.mkdir(parents=True, exist_ok=True)
    (OUT / f'{name}.json').write_text(json.dumps(what, default=float))


def sessions(name, faults, n, first, processes=4):
    """rehearse/fast.py sessions; one that stands in the file already isn't run again as long as the code is the same"""
    from rehearse import fast
    OUT.mkdir(parents=True, exist_ok=True)
    f = OUT / f"{name}_{code(*TUNER)[5:]}.jsonl"
    old = [json.loads(l) for l in open(f)] if f.exists() else []
    have = {(r['seed'], r['fault']) for r in old}
    todo = [(s, q) for s in range(first, first + n) for q in faults if (s, q) not in have]  # seed by seed: a run cut short still has every fault
    with open(f, 'a') as o, Pool(processes, low) as pool:
        for i, r in enumerate(pool.imap_unordered(fast.job, todo, chunksize=2)):
            r = json.loads(json.dumps(r, default=float))
            old.append(r)
            o.write(json.dumps(r) + '\n')
            o.flush()
            # the processes keep the code they loaded at their first session: an edit after that doesn't touch this run
            if i < 4 * processes and f.name != f"{name}_{code(*TUNER)[5:]}.jsonl" or Path(str(f) + '.stop').exists():
                pool.terminate()
                break
    want = {(s, q) for s in range(first, first + n) for q in faults}
    return [r for r in old if (r['seed'], r['fault']) in want]


def program_code():
    """everything that ships: programs, kernels, nets"""
    import shotcam
    d = Path(shotcam.__file__).parent  # a frozen copy may stand first on the path
    return hashlib.sha256(b''.join(p.read_bytes() for p in sorted([*d.glob('*.py'), *d.glob('kernel/*.c'), *d.glob('models/*')]) if p.is_file())).hexdigest()[:8]


TWIN = [False]


def twin(p):
    """the laptop believed on the opposite side of the field: half a turn round its middle, red and blue swap, and so do the ends"""
    from shotcam import geom
    half, other, far = np.diag([-1., -1., 1.]), dict(red='blue', blue='red'), dict(scoring='audience', audience='scoring')
    q = replace(p, R=p.R @ half, t=p.t + p.R @ [144., 144., 0.], tilt={c: -p.tilt[other[c]] for c in geom.COLORS}, up={c: far.get(p.up[other[c]], '?') for c in geom.COLORS})
    return q


def film(folder, row, eyes):
    """one burst from disk through the app's own Brain: pose, light test, burst -> what it found against the truth"""
    import tempfile
    from shotcam import geom, session, worker
    from shotcam.types import Cal, Frame, Pose
    raw, F, i = (folder / row.get('file', f"{row['seed']}.bin")).read_bytes(), [], 0
    while i < len(raw):
        t, arrive, n = session.HEAD.unpack_from(raw, i)
        i += session.HEAD.size
        F.append(Frame(len(F), t, arrive, 'file', raw[i:i + n]))
        i += n
    s = session.Session.new(Path(tempfile.mkdtemp(prefix='film-')), str(row['seed']))
    s.frames = lambda name, crc=None: {'pose': F[:8], 'light': [f for f in F if f.t < row['told']['open_s'][0] - .05][-90:], 'burst': F}[name]
    b = worker.Brain(s)
    b._eyes = eyes
    true = Pose(np.array(row['R']), np.array(row['t']), Cal(f=row['f'], k1=row['k1'], row_s=row['row_s']), row['tilt'], {c: 'scoring' if v > 0 else 'audience' for c, v in row['tilt'].items()})
    out = dict(seed=row['seed'], light=row['light'], strength=row.get('strength'), lux=row['lux'], d=row['d'], room=row['room'])
    try:
        b.do(dict(k=1, job='pose', color='red', cal=None, frames='pose', crc=0, stamp='device'))
        p = b.pose
        out.update(pose=bool(p.ok), pose_why=p.why)
        # the page always asks: the four corners and two or three feet, 5 px off; again when they don't fit, three times at most
        r = np.random.default_rng([row['seed'] if isinstance(row['seed'], int) else zlib.crc32(row['seed'].encode()), 63])
        low = np.concatenate([geom.rim('red', 'scoring', k, true.tilt['red'])[:2] for k in geom.RIMS])
        px, z = geom.project(true, np.concatenate([low, geom.feet()]))
        use = [0, 1, 2, 3] + [k for k in range(4, len(px)) if z[k] > 10 and (px[k] > 8).all() and px[k][0] < 1912 and px[k][1] < 1072][:3]
        for k in range(3):
            b.do(dict(k=10 + k, job='pose', color='red', cal=None, frames='pose', crc=0, stamp='device', clicks=(px[use] + r.normal(0, 5 / 2 ** .5, (len(use), 2))).tolist()))
            out['clicked'] = k + 1
            if b.pose.ok:
                break
        p = b.pose
        if p.ok:
            off = lambda c: float(np.hypot(*(np.subtract(*(geom.project(q, geom.aim_point(geom.opening(c, true.up[c], q.tilt[c])))[0] for q in (p, true))))) * geom.project(true, geom.aim_point(geom.opening(c, true.up[c], true.tilt[c])))[1] / true.cal.f)
            out['pose_wrong'] = [c for c in geom.COLORS if p.up[c] in geom.ENDS and (p.up[c] != true.up[c] or off(c) > 1)]
            out['pose_off'] = off('red')
        if TWIN[0] and b.pose.ok:
            b.pose = twin(b.pose)
            out['up_twin'] = dict(b.pose.up)
        if not b.pose.ok:
            return dict(out, used=False, why='no pose', balls=[], ghosts=0)
        T, target = row['told'], row['told']['v'] / worker.GAIN
        R = b.do(dict(k=4, job='burst', id=1, role='learn', station=row['d'], factor=1., side='either', color='red', end='scoring', loaded=4, turret=T['turret'], aim_deg=T['aim_deg'], dist=T['dist'], phi=0.,
                      target=target, wheel=[target] * 20, open_s=T['open_s'], quick=False, frames='burst', crc=0, stamp='device'))
        if 'burst' not in R:
            return dict(out, used=False, why='error: ' + str(R.get('error')), balls=[], ghosts=0)
        got, B = list(R['burst'].balls), []
        for q in row['balls']:
            k = min(got, key=lambda k: abs(k.t0 - q['t0']), default=None)
            k = k if k is not None and abs(k.t0 - q['t0']) < .06 else None
            if k is not None:
                got.remove(k)
            q = dict(q, outcome=dict(over='out', short='out', wide='out', rim='out', tipped='in').get(q['outcome'], q['outcome']))
            B.append(dict(q, found=k is not None, **(dict(h_got=float(k.h), got=k.outcome, grade=k.grade, marks=len(k.marks)) if k is not None else {})))
        if sum(q['found'] for q in B) < 4 and not str(row['seed']).endswith('-plain'):  # was the light test green there? Half a minute, and only a burst with a miss can break its limit
            b.do(dict(k=5, job='light', frames='light', crc=0, stamp='device'))
            out['light_found'] = (b.light or {}).get('found')
        return dict(out, used=bool(R['burst'].used), why=R['burst'].why, balls=B, ghosts=len(got), null=R.get('null'))
    finally:
        s.close()


def rendered(folder):
    """RENDER's test bursts (data/render/light-test) as rows of film(). The robot's own errors come from here: 0.7 in, 0.6 deg, as in the normal set"""
    out = []
    for f in sorted(folder.glob('*/truth.json')):
        q = json.loads(f.read_text())
        c, l = q['cam'], q['launch']
        r = np.random.default_rng([zlib.crc32(f.parent.name.replace('-plain', '').encode()), 64])
        at = [l['turret'][0] + r.normal(0, .7), l['turret'][1] + r.normal(0, .7), l['turret'][2]]
        R = np.array(c['R'])
        out.append(dict(truth=zlib.crc32(f.read_bytes()), seed=f.parent.name, file=f.parent.name + '/frames.bin', light=q['light']['kind'], strength=q['light'].get('strength'), measured=dict(q['light'].get('measured') or {}, balance=q['light'].get('balance')), lux=q['light']['lux'], room='', d=l['dist'], R=R.tolist(), t=(-R @ c['C']).tolist(), f=c['f'], k1=c['k1'],
                        k2=c['k2'], cx=c['cx'], cy=c['cy'], row_s=c['row_s'], tilt=q['tilt'], ribs=q['ribs'], balls=q['balls'], inside=q.get('inside', 0),
                        told=dict(turret=at, aim_deg=l['aim_deg'] + r.normal(0, .6), v=l['v_guess'], open_s=l['open_s'], dist=l['dist'] + r.normal(0, .7))))
    return out


def films(name, eyes, tag, log=print, only=None):
    """every burst of a set with this version of the program; goes on where it stopped"""
    from eval import real
    from rehearse import world
    folder, book = VISION / 'data' / 'render' / 'light-test' if name == 'light-test' else world.FILMS / name, OUT / f'film_{name}_{tag}.jsonl'
    old = {r['seed']: r for r in map(json.loads, open(book))} if book.exists() else {}
    for row in rendered(folder) if name == 'light-test' else map(json.loads, open(folder / 'truth.jsonl')):
        if only and str(row['seed']) not in only:
            continue
        there = folder / row.get('file', f"{row['seed']}.bin")
        if row['seed'] in old and old[row['seed']].get('truth') == row.get('truth') or not there.exists():
            continue
        r = json.loads(json.dumps(real.patient(lambda: film(folder, row, eyes)), default=float))
        r['truth'] = row.get('truth')  # a burst made anew is judged anew
        old[r['seed']] = r
        with open(book, 'a') as f:
            f.write(json.dumps(r) + '\n')
        log(name, r['seed'], r['light'], 'pose', r['pose'], 'used', r['used'], r['why'], f"{sum(b['found'] for b in r['balls'])}/4 ghosts {r['ghosts']} light {r.get('light_found')}", flush=True)
        gc.collect()
    return [old[k] for k in sorted(old)]


def silent(r):
    return bool(r['passed'] and r['worst'] < .8)


if __name__ == '__main__':
    low()
    if sys.argv[1] == 'films':  # films <set> [burst,burst]: the installed runtime and the net beside the program that is first on the path
        import shotcam
        from eval import split
        e, n = split.eyes(Path(shotcam.__file__).parent / 'models', 'product')
        print(n, program_code(), Path(shotcam.__file__).parent, flush=True)
        TWIN[0] = 'twin' in sys.argv
        films(sys.argv[2], e, program_code() + '_twin' * TWIN[0], only=next((q.split(',') for q in sys.argv[3:] if q != 'twin'), None))
        sys.exit()
    name, faults, n, first = sys.argv[1], sys.argv[2].split(','), int(sys.argv[3]), int(sys.argv[4])
    R = sessions(name, faults, n, first, int(sys.argv[5]) if len(sys.argv) > 5 else 4)
    print(len(R), Counter(r['fault'] for r in R if silent(r)))
