"""Pinpoint pod skew from the driver's own relocalizations (GARDEN corner, ROBOT known there).

Between two relocalizations the pose only comes from the pods, so what a relocalization moves the pose is the pods' error.
Driving forward leaking into left (and left into forward) is what a pod mounted at a slight angle does.

  python tools/pod_skew.py [--from 20280611] [--to 20991231]

Prints the raw error, the fitted leak and the value for DrivetrainConstants.POD_LEFT_PER_FORWARD / POD_FORWARD_PER_LEFT.
Only the SUM of the two is well measured here (robots mostly face the same way); the split comes from driving straight at a wall.
"""
import argparse
import math
import os
import sys

import numpy as np

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import robot_log as r

SPOTS = [(134.93, 134.47, 90.0), (144 - 134.93, 134.47, 90.0)]


def applied(run):
    """the correction already in the code that logged the run (0 before 2026-12-21)"""
    text = '\n'.join('\t'.join(map(str, x)) if not isinstance(x, str) else x for x in list_meta(run))
    out = []
    for name in ('POD_LEFT_PER_FORWARD', 'POD_FORWARD_PER_LEFT'):
        v = 0.0
        for line in text.splitlines():
            if name in line:
                try:
                    v = float(line.split('\t')[-1])
                except ValueError:
                    pass
        out.append(v)
    return tuple(out)


def list_meta(run):
    m = run.meta()
    return [(k, v) for k, v in m.items()] if isinstance(m, dict) else list(m)


def intervals(run, name):
    if not run.has('shooter.relocalizations'):
        return
    n = np.array(run.col('shooter.relocalizations'), float)
    t, x, y = (np.array(run.col(c), float) for c in ('time.t', 'pose.x', 'pose.y'))
    h = np.radians(np.array(run.col('pose.heading'), float))
    ks = [k for k in range(1, run.rows) if n[k] > n[k - 1]]
    for a, b in zip(ks, ks[1:]):
        if t[b] - t[a] < 15:
            continue
        s, e = a + 4, b - 1
        dx, dy, dt = np.diff(x[s:e + 1]), np.diff(y[s:e + 1]), np.diff(t[s:e + 1])
        if (np.hypot(dx, dy) > 4 + 110 * np.maximum(dt, 0.02)).any():
            continue  # a Pinpoint glitch or a pose write in between
        after = min(run.rows - 1, b + 2)
        spot = min(SPOTS, key=lambda q: math.hypot(x[after] - q[0], y[after] - q[1]))
        if math.hypot(x[after] - spot[0], y[after] - spot[1]) > 6:
            continue
        err = (spot[0] - x[e], spot[1] - y[e])
        if math.hypot(*err) > 16:
            continue
        m = (h[s + 1:e + 1] + h[s:e]) / 2
        f, l = dx * np.cos(m) + dy * np.sin(m), -dx * np.sin(m) + dy * np.cos(m)
        yield name, err, ((-(f * np.sin(m)).sum(), (f * np.cos(m)).sum()), ((l * np.cos(m)).sum(), (l * np.sin(m)).sum())), np.hypot(dx, dy).sum(), t[e] - t[s]


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument('--from', dest='first', default='20280611')
    p.add_argument('--to', dest='last', default='20991231')
    a = p.parse_args()
    groups = {}
    for d in sorted(os.listdir(r.LOCAL)):
        if not a.first <= d[:8] <= a.last:
            continue
        run = r.Run(os.path.join(r.LOCAL, d))
        got = list(intervals(run, d))
        if got:
            groups.setdefault(applied(run), []).extend(got)
    if not groups:
        print('no run has two relocalizations with clean driving between them')
        return 1
    for used, rows in groups.items():
        e = np.array([v for q in rows for v in q[1]])
        path = np.array([q[3] for q in rows])
        print('%d intervals, correction in the code then: left/forward %.4f, forward/left %.4f' % (len(rows), *used))
        print('  pose error at the relocalization: rms %.2f in per axis, mean x %+.1f y %+.1f, after a median %.0f in driven' % (np.sqrt((e ** 2).mean()), e[::2].mean(), e[1::2].mean(), np.median(path)))
        if len(rows) < 6:
            print('  too few to fit (6+)')
            continue
        both = np.array([[q[2][0][i] + q[2][1][i]] for q in rows for i in (0, 1)])
        c = np.linalg.lstsq(both, e, rcond=None)[0][0]
        res = e - both[:, 0] * c
        se = math.sqrt((res @ res) / (len(e) - 1) / (both[:, 0] @ both[:, 0]))
        slip = np.sqrt(np.mean([(res[2 * i] ** 2 + res[2 * i + 1] ** 2) / 2 / (path[i]) for i in range(len(rows))]))
        print('  shared leak each way %+.4f +- %.4f, leaves rms %.2f in; slip %.4f m per sqrt(m)' % (c, se, np.sqrt((res ** 2).mean()), slip * math.sqrt(0.0254)))
        print('  -> total %.4f (now %.4f)%s' % (sum(used) + 2 * c, sum(used), '' if abs(c) > 2 * se else ': within noise, leave it'))
    return 0


if __name__ == '__main__':
    sys.exit(main())
