"""marks nobody has judged yet -> contact sheets, and what the looker says -> judged.jsonl

    python -I judge.py sheets PER TAG [TAG ..]     marks above the threshold of PER false a frame -> judge/s<k>.jpg + judge/todo.json (SET=fit: the training clips)
    python -I judge.py say K "abc..."              one letter a tile: f flying POLLEN, r resting or rolling or held POLLEN, m several, n not POLLEN, u can't tell
A tile = the same place in t-1, t, t+1; the mark is in the middle of the middle one.
"""
import json, os, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import cv2, numpy as np
import clips
from evaluate import RUNS, JUDGED, dev, truth, match, at

O = clips.T + 'judge/'
NX, NY, A, Z = 6, 9, 72, 100
WORD = dict(f='fly', r='rest', m='multi', n='no', u='unsure')


def tile(z, x, y, a=A):
    H, W = z.shape[1] * 2 // 3, z.shape[2]
    a = max(a, 8)
    out = []
    for k in (1, 2, 3):
        p = clips.rgb(clips.unpack(np.asarray(z[k])))
        p = cv2.copyMakeBorder(p, a, a, a, a, cv2.BORDER_CONSTANT)
        q = p[int(y) + a - a // 2:int(y) + a + a // 2, int(x) + a - a // 2:int(x) + a + a // 2]
        out.append(cv2.resize(q, (Z, Z), interpolation=cv2.INTER_CUBIC))
    return out


def sheets(per, *tags):
    os.makedirs(O, exist_ok=True)
    which = os.environ.get('SET', 'dev')
    T = truth(which)
    pool = {}
    for t in tags:
        M = json.load(open(RUNS + t.replace(':', '_') + '/%s.json' % which))
        rows, false, op = match(M, T)
        th = at(false, len(T), float(per))
        for p, f, m in op:
            if p >= th:
                q = pool.setdefault(f, [])
                if not any(np.hypot(m['x'] - a['x'], m['y'] - a['y']) < max(8, a['r']) for a in q):
                    q.append(dict(m, p=p, tag=t))
    todo = [dict(file=f, x=m['x'], y=m['y'], r=m['r'], p=m['p'], tag=m['tag'], key='%s:%d:%d' % (f, m['x'], m['y'])) for f in sorted(pool) for m in pool[f]]
    json.dump(todo, open(O + 'todo.json', 'w'))
    Zs = {d['file']: z for d, z in dev(which)}
    n = NX * NY
    for k in range(0, len(todo), n):
        S = np.zeros((NY * (Z + 6), NX * (3 * Z + 8), 3), np.uint8)
        for i, q in enumerate(todo[k:k + n]):
            y, x = i // NX * (Z + 6), i % NX * (3 * Z + 8)
            t = tile(Zs[q['file']], q['x'], q['y'], int(np.clip(q['r'] * 5, 56, 160)))
            for j in range(3):
                S[y:y + Z, x + j * Z:x + (j + 1) * Z] = t[j]
            cv2.rectangle(S, (x + Z, y), (x + 2 * Z - 1, y + Z - 1), (255, 255, 0), 1)
            cv2.putText(S, str(i), (x + 2, y + 12), 0, .42, (0, 255, 0), 1, cv2.LINE_AA)
        cv2.imwrite(O + 's%d.jpg' % (k // n), S, [cv2.IMWRITE_JPEG_QUALITY, 92])
    print(len(todo), 'marks,', -(-len(todo) // n), 'sheets')


def say(k, letters):
    todo = json.load(open(O + 'todo.json'))[int(k) * NX * NY:][:NX * NY]
    letters = letters.replace(' ', '')
    assert len(letters) == len(todo), (len(letters), len(todo))
    with open(JUDGED, 'a') as f:
        for q, c in zip(todo, letters):
            f.write(json.dumps(dict(key=q['key'], file=q['file'], x=q['x'], y=q['y'], r=q['r'], v=WORD[c])) + '\n')
    print({v: letters.count(c) for c, v in WORD.items()})


if __name__ == '__main__':
    clips.low()
    dict(sheets=sheets, say=say)[sys.argv[1]](*sys.argv[2:])
