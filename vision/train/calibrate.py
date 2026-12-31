"""what a peak of the flying map is worth: share of real balls among the marks of a given logit, on dev frames

    python -I calibrate.py TAG       prints a, b for export.py --calib a,b (logit -> a * logit + b) and the table before and after

Only the frames where every ball was labelled (eval/labels, 100 dev frames) count, plus marks judged one by one on the others.
"""
import csv, json, math, os, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import numpy as np
import clips
from evaluate import RUNS, truth, match

LAB = clips.R + 'vision/eval/labels/'


def marks(tag):
    """logit, real? for every mark that is known to be one or the other"""
    T, M = truth(), json.load(open(RUNS + tag + '/dev.json'))
    full = {}
    for r in csv.DictReader(open(LAB + 'balls.tsv', encoding='utf8'), delimiter='\t'):
        if r['set'] == 'dev':
            full.setdefault(r['file'], []).append((r['what'], float(r['x']), float(r['y']), float(r['w'] or 0), float(r['h'] or 0)))
    whole = {r['file'] for r in csv.DictReader(open(LAB + 'frames.tsv', encoding='utf8'), delimiter='\t') if r['set'] == 'dev'}
    X, Y = [], []
    rows, false, _ = match(M, T)
    for r in rows:
        if r['p'] > 0:
            X.append(r['p'])
            Y.append(1)
    for p, f, m, no in false:
        if f in whole:
            near = [w for w, x, y, bw, bh in full.get(f, []) if math.hypot(m['x'] - x, m['y'] - y) < max(10, bw / 2, bh / 2, .95 * min(m['r'], 45))]
            if near:
                if 'f' in near:
                    X.append(p)
                    Y.append(1)
                continue
        elif not no:
            continue
        X.append(p)
        Y.append(0)
    p = np.clip(np.array(X), 1e-4, 1 - 1e-4)
    return np.log(p / (1 - p)), np.array(Y, float), len(whole)


def fit(x, y):
    a, b = 1., 0.
    for _ in range(50):
        p = 1 / (1 + np.exp(-(a * x + b)))
        g = np.array([((p - y) * x).sum(), (p - y).sum()])
        w = p * (1 - p)
        H = np.array([[(w * x * x).sum(), (w * x).sum()], [(w * x).sum(), w.sum()]]) + 1e-6 * np.eye(2)
        d = np.linalg.solve(H, g)
        a, b = a - d[0], b - d[1]
    return a, b


def main(tag):
    x, y, n = marks(tag)
    # the marks of whole-labelled and of singly judged frames are pooled: balls are all there, false ones only where somebody looked, so low p is a little too high
    a, b = fit(x, y)
    print('%s: %d marks, %d real; a %.3f b %.3f' % (tag, len(x), y.sum(), a, b))
    for nm, z in (('as it is', x), ('calibrated', a * x + b)):
        p = 1 / (1 + np.exp(-z))
        print('  %-10s' % nm, '  '.join('%.2f-%.2f: said %.2f, is %.2f (%d)' % (l, h, p[k].mean(), y[k].mean(), k.sum()) for l, h in ((.0, .05), (.05, .1), (.1, .2), (.2, .4), (.4, .6), (.6, .8), (.8, 1.)) for k in [(p >= l) & (p < h)] if k.any()))


if __name__ == '__main__':
    clips.low()
    main(sys.argv[1])
