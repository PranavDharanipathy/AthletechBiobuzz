"""the worst of a net on dev, as one sheet to look at: python -I top.py TAG false|miss OUT.jpg [n]
tiles as in judge.py; text: p, clip, radius"""
import json, os, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import cv2, numpy as np
import clips
from evaluate import RUNS, dev, truth, match
from judge import tile, NX, Z

if __name__ == '__main__':
    clips.low()
    tag, what, out = sys.argv[1:4]
    n = int(sys.argv[4]) if len(sys.argv) > 4 else 54
    T = truth()
    rows, false, _ = match(json.load(open(RUNS + tag + '/dev.json')), T)
    if what == 'false':
        L = [(p, f, m['x'], m['y'], m['r'], '' if k else '?') for p, f, m, k in sorted(false, key=lambda q: -q[0])[:n]]
    else:
        L = [(r['p'], r['file'], r['x'], r['y'], max(r['w'], r['h']) / 2, '') for r in sorted(rows, key=lambda r: r['p'])[:n]]
    Zs = {d['file']: z for d, z in dev()}
    S = np.zeros((-(-n // NX) * (Z + 6), NX * (3 * Z + 8), 3), np.uint8)
    for i, (p, f, x, y, r, k) in enumerate(L):
        a, b = i // NX * (Z + 6), i % NX * (3 * Z + 8)
        for j, t in enumerate(tile(Zs[f], x, y, int(np.clip(r * 6, 64, 200)))):
            S[a:a + Z, b + j * Z:b + (j + 1) * Z] = t
        cv2.putText(S, '%.2f%s %s r%.0f' % (p, k, f[:4], r), (b + 2, a + 11), 0, .4, (0, 255, 0), 1, cv2.LINE_AA)
    cv2.imwrite(out, S)
