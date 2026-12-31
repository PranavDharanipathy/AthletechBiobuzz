"""real shots out of the scanner's tracks: which ones, and strips of how each one ends (looked at by eye -> labels/shots.tsv).

    python -I shots.py list              labels/flights.tsv: every rise-and-fall track near 1 g that climbs 4+ ball widths
    python -I shots.py strips 0|1        the ends as pictures, data/eval/shots<look>. Look 1 has another cut and order, so it is a fresh look
"""
import csv, json, random, sys
from pathlib import Path

import cv2
import numpy as np

HERE = Path(__file__).resolve().parent
sys.path[:0] = [str(HERE.parent / 'train'), str(HERE.parent)]
import clips
from eval import split

LAB, PIC = HERE / 'labels', HERE.parent / 'data' / 'eval'
COLS = 'k clip set first last n x0 y0 x1 y1 size fps rise'.split()
AT = ((-.1, 0, .07, .13, .2, .3, .45, .7), (-.17, -.05, .05, .1, .17, .25, .37, .55))


def when(j, n):
    return j['times'][n] if n < len(j['times']) else n / j['fps']


def tracks(j):
    """(track, ball size px) of shots only: goes up, comes down with 1 g when the ball itself is the ruler"""
    s = max(j['w'], j['h']) / 1920
    for t in j['tracks']:
        P = t['pts']
        if len(P) < 8 or t.get('yel', 0) < 24 or t['rms'] > .05 * t['travel'] + s:
            continue
        size = float(np.median([min(q[3], q[4]) for q in P]))
        tm = np.array([when(j, q[0]) for q in P])
        g = 2 * np.polyfit(tm - tm[0], [q[2] for q in P], 2)[0] / (386.09 * size / 2.8)
        if .5 < g < 1.7 and P[0][2] - min(q[2] for q in P) > 4 * size:
            yield t, size


def listing():
    src, out = clips.sources(), []
    for f in sorted(Path(clips.V + 'tracks').glob('*.json')):
        j = json.loads(f.read_text())
        if not j or j['name'] not in src or src[j['name']]['set'] == 'render':
            continue
        for t, size in tracks(j):
            P = t['pts']
            out.append([len(out), j['name'], split.group(j['name'], src), P[0][0], P[-1][0], len(P), *P[0][1:3], *P[-1][1:3], round(size, 1), round(j['fps'], 2), round((P[0][2] - min(q[2] for q in P)) / size, 1)])
    with open(LAB / 'flights.tsv', 'w', encoding='utf8', newline='\n') as f:
        f.write('\t'.join(COLS) + '\n')
        f.writelines('\t'.join(map(str, r)) + '\n' for r in out)
    print(len(out), 'shots')


def flights():
    with open(LAB / 'flights.tsv', encoding='utf8') as f:
        return list(csv.DictReader(f, delimiter='\t'))


def row(r, look, buf):
    """one shot: where it flew, then its end"""
    fps, T, P = float(r['fps']), 186, r['pts']
    last, x, y, size = int(r['last']), float(r['x1']), float(r['y1']), float(r['size'])
    got = [buf.get(max(0, last + int(round(t * fps)))) for t in AT[look]]
    base = next((g for g in got if g is not None), None)
    if base is None:
        return None
    over = base.copy()
    for q in P:
        cv2.circle(over, (int(q[1]), int(q[2])), max(3, int(size / 4)), (255, 0, 255), 2)
    top, low = min(q[2] for q in P), max(q[2] for q in P)
    R = max(abs(float(r['x0']) - x) * .62, low - top, 9 * size)
    M = np.float32([[150 / R, 0, 150 - (float(r['x0']) + x) / 2 * 150 / R], [0, 150 / R, T / 2 - (top + low) / 2 * 150 / R]])
    out = [cv2.warpAffine(over, M, (300, T), flags=cv2.INTER_AREA, borderValue=(60, 0, 60))]
    k = T / 2 / ((7.5, 10)[look] * size)
    M = np.float32([[k, 0, T / 2 - x * k], [0, k, T / 2 - y * k]])
    for g in got:
        t = np.full((T, T, 3), 60, np.uint8) if g is None else cv2.warpAffine(g, M, (T, T), flags=cv2.INTER_CUBIC, borderValue=(60, 0, 60))
        t[:, 0] = 255
        out.append(t)
    im = np.hstack(out)
    for c, w in (((255, 255, 255), 3), ((0, 0, 0), 1)):
        cv2.putText(im, f"{r['k']} {r['clip'][:11]}", (4, 14), 0, .45, c, w, cv2.LINE_AA)
    return im


def strips(look):
    look = int(look)
    d = PIC / f'shots{look}'
    d.mkdir(parents=True, exist_ok=True)
    src, by, rows = clips.sources(), {}, {}
    from eval.label import codes
    skip = {k for k, v in codes('shots1.txt').items() if v == 'n'} if look else set()
    for r in flights():
        if look == 0 or r['set'] != 'train' and int(r['k']) not in skip:
            by.setdefault(r['clip'], []).append(r)
    for clip, L in by.items():
        with open(clips.V + 'tracks/' + clip + '.json') as f:
            T = {(t['pts'][0][0], t['pts'][-1][0], t['pts'][0][1]): t['pts'] for t in json.load(f)['tracks']}
        need = set()
        for r in L:
            r['pts'] = T[(int(r['first']), int(r['last']), float(r['x0']))]
            need |= {max(0, int(r['last']) + int(round(t * float(r['fps'])))) for t in AT[look]}
        cap = cv2.VideoCapture(src[clip]['path'])
        cap.set(cv2.CAP_PROP_ORIENTATION_AUTO, 0)
        fps, buf, i, todo = float(L[0]['fps']), {}, -1, sorted(L, key=lambda r: int(r['last']))
        while todo:
            ok = cap.grab()
            i += ok
            if ok and i in need:
                buf[i] = cap.retrieve()[1]
            while todo and (not ok or i >= int(todo[0]['last']) + .72 * fps):
                r = todo.pop(0)
                rows[int(r['k'])] = row(r, look, buf)
            lo = (int(todo[0]['last']) if todo else i) - .2 * fps
            for n in [n for n in buf if n < lo]:
                del buf[n]
        cap.release()
        print(clip, len(L), flush=True)
    ks = [k for k in sorted(rows) if rows[k] is not None]
    if look:
        random.Random(5).shuffle(ks)
    for a in range(0, len(ks), 6):
        cv2.imwrite(str(d / f'{a // 6:03d}.jpg'), np.vstack([rows[k] for k in ks[a:a + 6]]), [cv2.IMWRITE_JPEG_QUALITY, 88])
    print(len(ks), 'of', len(rows))


def third(n=16, T=220):
    """where the two looks differ: 16 frames in a row, 0.05 s apart, two rows a shot"""
    from eval.label import codes
    a, b, src = codes('shots1.txt'), codes('shots2.txt'), clips.sources()
    d = PIC / 'shots2'
    d.mkdir(exist_ok=True)
    out = []
    for r in flights():
        k = int(r['k'])
        if k not in b or a[k] == b[k]:
            continue
        cap = cv2.VideoCapture(src[r['clip']]['path'])
        cap.set(cv2.CAP_PROP_ORIENTATION_AUTO, 0)
        want = [max(0, int(r['last']) + int(round((.05 * i - .1) * float(r['fps'])))) for i in range(n)]
        got, i = [], -1
        q = T / 2 / (9 * float(r['size']))
        M = np.float32([[q, 0, T / 2 - float(r['x1']) * q], [0, q, T / 2 - float(r['y1']) * q]])
        while len(got) < n and cap.grab():
            i += 1
            while len(got) < n and want[len(got)] == i:
                got.append(cv2.warpAffine(cap.retrieve()[1], M, (T, T), flags=cv2.INTER_CUBIC, borderValue=(60, 0, 60)))
        got += [np.zeros((T, T, 3), np.uint8)] * (n - len(got))
        cv2.putText(got[0], f"{k} {a[k]}{b[k]}", (4, 16), 0, .55, (255, 255, 255), 2)
        out += [np.hstack(got[:n // 2]), np.hstack(got[n // 2:])]
    for i in range(0, len(out), 6):
        cv2.imwrite(str(d / f'{i // 6}.jpg'), np.vstack(out[i:i + 6]), [cv2.IMWRITE_JPEG_QUALITY, 90])
    print(len(out) // 2)


def final():
    """labels/shots.tsv: in | out | bounced | ? | none, how many looks. Clips the trainer saw had one look only"""
    from collections import Counter
    from eval.label import codes
    a, b, c = (codes(f'shots{i}.txt') for i in (1, 2, 3))
    word = dict(i='in', o='out', b='bounced', u='?', n='none')
    out = [[r['k'], r['clip'], r['set'], r['first'], r['last'], word[c.get(k, b.get(k, a[k]))], 3 if k in c else 2 if k in b else 1] for r in flights() for k in [int(r['k'])] if k in a]
    with open(LAB / 'shots.tsv', 'w', encoding='utf8', newline='\n') as f:
        f.write('k\tclip\tset\tfirst\tlast\tends\tlooks\n')
        f.writelines('\t'.join(map(str, r)) + '\n' for r in out)
    print(sorted(Counter((r[2], r[5]) for r in out).items()))


if __name__ == '__main__':
    clips.low()
    dict(list=listing, strips=strips, third=third, final=final)[sys.argv[1]](*sys.argv[2:])
