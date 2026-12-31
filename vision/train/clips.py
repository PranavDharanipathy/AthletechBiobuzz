"""the video clips: who is hold / dev / fit, frames with real neighbours, saved as YCbCr 4:2:0 (JFIF, full range)

    python -I clips.py frames dev      every checked frame of the dev videos, 5 frames each (t-2..t+2, copies dropped)
    python -I clips.py frames fit
"""
import collections, csv, ctypes, json, os, sys
import cv2, numpy as np

R = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))).replace(os.sep, '/') + '/'
V = R + 'vision/data/videos/'
T = R + 'vision/data/train/'
# videos the net is judged on. Everything else outside hold may be trained on.
DEV = ('495akYrSr2U DnMONDSvPd8 OWhxMzci9P4 VlaRRecj1-A cC5v2OGcwso gudMYylSM-U 0xuCGAAgc4k R7aMMV7TSXI bGphou3cJjw Cw-tVeKDDIo '
       'o4KXMoj3d74 0fcxhiDK4ik SBdDiMB-QHU 2SspkRy6XVw 8sWHOID8hF8 9H1gg_0h4Tw S1qn8NhtOgA VJnJ6ZrE0mM').split()
RENDER = ('cRtMfEy-1wI', 'sUH3z5a5S9I')


def low():
    ctypes.windll.kernel32.SetPriorityClass(ctypes.windll.kernel32.GetCurrentProcess(), 0x4000)
    cv2.setNumThreads(2)


def sources():
    out = {}
    for r in csv.DictReader(open(V + 'SOURCES.tsv', encoding='utf8'), delimiter='\t'):
        k = os.path.splitext(r['file'])[0]
        r['path'] = V + 'raw/' + r['file']
        vid = k[:11]
        r['set'] = 'hold' if r['split'] == 'hold' else 'dev' if vid in DEV else 'render' if vid in RENDER else 'fit'
        out[k] = r
    hold = {k[:11] for k, r in out.items() if r['set'] == 'hold'}
    for k, r in out.items():
        if k[:11] in hold:
            r['set'] = 'hold'
    out['match-20261114'] = dict(path=R + 'tuning-data/videos/match-20261114.mp4', set='hold', light='gym (match)', camera='static', split='hold')
    return out


def manifest():
    return {d['file']: d for d in map(json.loads, open(V + 'frames/manifest.jsonl', encoding='utf8'))}


def labels():
    lab = collections.defaultdict(list)
    for r in csv.DictReader(open(V + 'labels/balls_checked.tsv', encoding='utf8'), delimiter='\t'):
        lab[r['file']].append((int(r['id']), float(r['x']), float(r['y']), float(r['w']), float(r['h']), r['label']))
    return lab


def light(l):
    l = l.lower()
    for name, keys in (('washed out', ('washed', 'overexposed', 'bright white')), ('dark', ('dark', 'dim', 'black')), ('coloured', ('purple', 'pink', 'red/')),
                       ('daylight', ('window', 'daylight', 'sun', 'backlight')), ('warm', ('warm', 'orange', 'yellow'))):
        if any(k in l for k in keys):
            return name
    return 'plain'


def pack(bgr):
    H, W = bgr.shape[0] // 4 * 4, bgr.shape[1] // 2 * 2
    z = cv2.cvtColor(bgr[:H, :W], cv2.COLOR_BGR2YCrCb)
    c = cv2.resize(z[..., 1:], (W // 2, H // 2), interpolation=cv2.INTER_AREA)
    return np.concatenate([z[..., 0], np.concatenate([c[..., 1], c[..., 0]], 1)])


def unpack(a):
    """(..., H * 3 / 2, W) uint8 -> (..., 3, H, W): Y, Cb, Cr, chroma repeated"""
    H, W = a.shape[-2] * 2 // 3, a.shape[-1]
    c = a[..., H:, :]
    c = np.stack([c[..., :W // 2], c[..., W // 2:]], -3).repeat(2, -1).repeat(2, -2)
    return np.concatenate([a[..., None, :H, :], c], -3)


def rgb(yuv):
    """(3, H, W) uint8 YCbCr -> BGR for looking at"""
    return cv2.cvtColor(np.stack([yuv[0], yuv[2], yuv[1]], -1), cv2.COLOR_YCrCb2BGR)


def small(im):
    return cv2.resize(im, None, fx=.5, fy=.5, interpolation=cv2.INTER_AREA).astype(np.int16)


def windows(path, want, fps, B=9):
    """want: frame numbers. gives n, [5 bgr frames t-2..t+2 about 1/30 s apart, copies dropped], [their numbers]"""
    st = max(1, int(round(fps / 30)))
    B = max(B, 4 * st + 2)
    cap = cv2.VideoCapture(path)
    cap.set(cv2.CAP_PROP_ORIENTATION_AUTO, 0)
    want, buf, sm, df, i = sorted(want), {}, {}, {}, -1
    need = set(j for n in want for j in range(n - B, n + B + 1))
    end = False
    while want:
        n = want[0]
        if i < n + B and not end:
            if not cap.grab():
                end = True
                continue
            i += 1
            if i in need:
                buf[i] = cap.retrieve()[1]
                sm[i] = small(buf[i])
                if i - 1 in sm:
                    df[i] = float(np.abs(sm[i] - sm[i - 1]).mean())
            continue
        want.pop(0)
        if n in buf:
            ks = [k for k in range(n - B, n + B + 1) if k in buf]
            med = np.median([df[k] for k in ks if k in df] or [0])
            un = [k for k in ks if not (k in df and df[k] < .25 * med)]
            me = max([k for k in un if k <= n], default=n)
            if me in un:
                a = un.index(me)
                q = [un[int(np.clip(a + d * st, 0, len(un) - 1))] for d in (-2, -1, 0, 1, 2)]
                if q[1] != q[2] and q[2] != q[3]:
                    yield n, [buf[k] for k in q], q
        lo = (want[0] if want else i) - B
        for k in [k for k in buf if k < lo]:
            del buf[k], sm[k]


def frames(which):
    src, man, lab = sources(), manifest(), labels()
    by = collections.defaultdict(dict)
    for f in lab:
        by[man[f]['clip']][man[f]['frame']] = f
    d = T + 'real/'
    os.makedirs(d, exist_ok=True)
    for clip in sorted(by):
        if src[clip]['set'] != which or os.path.exists(d + clip + '.json'):
            continue
        idx, a = [], None
        for n, fr, q in windows(src[clip]['path'], by[clip], man[next(iter(by[clip].values()))]['fps']):
            z = np.stack([pack(f) for f in fr])
            if a is None:
                a = np.lib.format.open_memmap(d + clip + '.npy', 'w+', np.uint8, (len(by[clip]),) + z.shape)
            a[len(idx)] = z
            f = by[clip][n]
            idx.append(dict(file=f, clip=clip, frame=n, use=q, fps=man[f]['fps'], lab=lab[f], light=light(src[clip].get('light', '')), camera=src[clip].get('camera', '')))
        json.dump(idx, open(d + clip + '.json', 'w'))
        print(clip, len(idx), 'of', len(by[clip]), a.shape if a is not None else '', flush=True)
    print('done', flush=True)


SKIP2 = ('DTSpZ8U72m0', 'l5GS25HqDsw', 'SA53hjnD1UE', 'Yoyxeg78M-I')     # the same rooms as hold (WRq9) or dev clips (0fcx, bGph)
V2 = R + 'vision/data/videos2/'


def rows2(f):
    return list(csv.DictReader(open(V2 + 'labels/' + f, encoding='utf8'), delimiter='\t'))


def train2():
    """the newer clips that may be trained on, by the footage agent's split as it is now"""
    S = rows2('clips.tsv')
    no = {r['clip'][:11] for r in S if r['set'] != 'train'} | {k[:11] for k, r in sources().items() if r['set'] != 'fit'} | set(SKIP2)
    return {r['clip'] for r in S if r['set'] == 'train' and r['clip'][:11] not in no}


def frames2():
    """the footage agent's newer clips (data/videos2) -> real2/"""
    d, rows, ok = T + 'real2/', rows2, train2()
    F, B = collections.defaultdict(list), collections.defaultdict(list)
    for r in rows('frames.tsv'):
        if r['clip'] in ok and r['set'] == 'train':
            F[r['clip']].append(r)
    for i, r in enumerate(rows('balls.tsv')):
        if r['what'] != 'd':
            B[r['file']].append((1000000 + i, *(float(r[k]) for k in 'xywh'), 'ball' if r['what'] == 'f' else 'unclear'))
    os.makedirs(d, exist_ok=True)
    for clip, fs in sorted(F.items()):
        by, idx, a = {int(r['frame']): r for r in fs}, [], None
        for n, fr, q in windows(V2 + 'raw/' + clip + '.mp4', by, float(fs[0]['fps'])):
            z, r = np.stack([pack(f) for f in fr]), by[n]
            assert fr[0].shape[1] == int(r['w']), (clip, fr[0].shape, r['w'])
            if a is None:
                a = np.lib.format.open_memmap(d + clip + '.npy', 'w+', np.uint8, (len(by),) + z.shape)
            a[len(idx)] = z
            idx.append(dict(file=r['file'], clip=clip, frame=n, use=q, fps=float(r['fps']), lab=B[r['file']], light=r['light'], camera=r['camera']))
        json.dump(idx, open(d + clip + '.json', 'w'))
        print(clip, len(idx), 'of', len(by), sum(q[5] == 'ball' for i in idx for q in i['lab']), 'balls', flush=True)


if __name__ == '__main__':
    low()
    frames2() if sys.argv[2] == 'new' else frames(sys.argv[2])
