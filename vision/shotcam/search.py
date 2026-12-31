"""Finds the balls of a burst: known flights slid over the evidence of all frames (vision/notes/DESIGN.md 6)."""
import ctypes
from dataclasses import replace

import cv2
import numpy as np

from . import flight, geom
from .flight import _c, _d, lib
from .types import Launch

NEED = 4.0
LOOSE = np.array([0, 0, np.radians(2), 0, 0, 0, 2., 2., 0])  # the search only has to find it: place and aim looser than the fit takes them
FALL = .9  # s: a flight that never meets the opening is followed this long
SPARSE = .36  # share of the frames a surely marked ball must have been seen in
DOUBT = 8.  # a null above this may be the balls themselves
CLEARLY = 20.  # score of a ball nobody doubts
AFTER, FAST = 1., 200.  # s, in/s: how long and how fast a ball moves on behind the opening
PAST = .05  # s: behind the opening's plane it flies on this long before it can meet a wall
RADII = (14, 24, 40)  # px, for a ball up to .12, .35 s old and older


def bank(wide=False, narrow=False):
    v = np.linspace(-.18, .18, 13) if wide else np.linspace(-.09, .09, 7)
    e, a = np.radians([-3., -1.5, 0, 1.5, 3.]), np.radians([-2., 0, 2.])
    if narrow:
        v, e, a = np.linspace(-.06, .06, 7), np.radians([-2., -.7, .7, 2.]), np.radians([-1., 1.])
    g = np.stack(np.meshgrid(v, e, a, indexing='ij'), -1).reshape(-1, 3)
    p = np.zeros((len(g), 9))
    p[:, 0], p[:, 1], p[:, 2] = np.log1p(g[:, 0]), g[:, 1], g[:, 2]
    return p


def region(pose, launch, opening, wide=True, pad=40):
    """box round every path of the bank and the opening: x, y, w, h (whole 32s, inside the picture)"""
    b = flight.applied(flight.nominal(launch), bank(wide))
    q = flight.seen_path(b, pose, np.arange(0, .8, .02))
    t = flight.crossing(b, opening)[0]
    ok = (q[..., 3] >= 0) & (q[..., 3] <= np.where(np.isnan(t), FALL, t)[:, None] + .12)
    face = geom.project(pose, opening.bottom + opening.poly @ np.stack([opening.U, opening.H]))[0]
    xy = np.concatenate([q[ok][:, :2], face])
    lo, hi = np.nanmin(xy, 0) - pad, np.nanmax(xy, 0) + pad
    x0, y0 = (max(0, int(v) // 32 * 32) for v in lo)
    x1, y1 = min(1920, int(-(-hi[0] // 32)) * 32), min(1080, int(-(-hi[1] // 32)) * 32)
    return x0, y0, x1 - x0, y1 - y0


class Pools:
    """evidence spread over the tolerance of a template, three sizes, a disc each. 20 = 0, 20 a unit"""

    def __init__(self, maps):
        self.maps, st = maps, maps.ev.stride
        self.k = [cv2.getStructuringElement(cv2.MORPH_ELLIPSE, (2 * n + 1, 2 * n + 1)) for n in (round((r - q) / st) for r, q in zip(RADII, (0,) + RADII))]
        n, h, w = maps.L.shape
        self.M = np.zeros((3, n, h, w), 'u1')
        for i in range(n):
            self.fresh(i)

    def fresh(self, i, box=None):
        """box: cells whose evidence changed, y0, y1, x0, x1"""
        n, h, w = self.maps.L.shape
        a, b, c, d = box or (0, h, 0, w)
        m = 0 if box is None else 13
        A, C = slice(max(0, a - m), min(h, b + m)), slice(max(0, c - m), min(w, d + m))
        P, Q = slice(max(0, A.start - m), min(h, A.stop + m)), slice(max(0, C.start - m), min(w, C.stop + m))
        q = cv2.convertScaleAbs(np.maximum(self.maps.L[i][P, Q], -1), alpha=20, beta=20)
        for j, k in enumerate(self.k):
            q = cv2.dilate(q, k)
            self.M[j, i][A, C] = q[A.start - P.start:A.stop - P.start, C.start - Q.start:C.stop - Q.start]


def slide(maps, pools, b, pose, opening, g0, g1, dg=.01):
    """-> score [templates, launch times], launch times"""
    ds, ev = .0025, maps.ev
    row = pose.cal.row_s
    s = np.arange(-row, FALL + .02, ds)
    q = flight.seen_path(b, pose, s)
    tc = flight.crossing(b, opening)[0]
    tc = np.where(np.isnan(tc), FALL, tc + PAST)
    on = (q[..., 3] >= 0) & (q[..., 3] <= tc[:, None])
    first, last = on.argmax(1).astype('i4'), (on.shape[1] - on[:, ::-1].argmax(1)).astype('i4')
    path = np.stack([(q[..., 0] - ev.x0) / ev.stride, (q[..., 1] - ev.y0) / ev.stride], -1).astype('f4')
    pick = np.searchsorted([.12, .35], s + row / 2).astype('u1')
    ng = int(round((g1 - g0) / dg)) + 1
    n, h, w = maps.L.shape
    score, hits = np.zeros((len(b), ng), 'i4'), np.zeros((len(b), ng), 'i4')
    D, V = ctypes.c_double, lambda a: a.ctypes.data_as(ctypes.c_void_p)
    lib.slide(len(b), len(s), V(path), V(first), V(last), V(pick), D(s[0]), D(ds), ng, D(g0), D(dg), n, h, w, V(maps.t), V(pools.M), V(score), V(hits), 0)
    return score / 20., g0 + dg * np.arange(ng)


def climb(maps, base, sd, seeds, pose, opening, px=2., jit=.002, gates=(36., 18., 10., 10.)):
    """seeds [n, 9] p -> p, [n, 4]: evidence sum, hits, possible, crossing time"""
    p, info = _c(seeds).copy(), np.zeros((len(seeds), 4))
    D = ctypes.c_double
    lib.climb(len(p), _d(_c(base)), _d(_c(sd)), _d(p), _d(flight.cam15(pose)), _d(flight.plane6(opening)), ctypes.byref(maps.c), D(px), D(jit), len(gates) - 1,
              _d(np.array(gates, float)), D(FALL), D(PAST), _d(info))
    return p, info


FREE = [0, 1, 2, 4, 5, 6, 7, 8]


def odd(p, sd):
    """how unlike this robot the launch is, in the units of the evidence"""
    return .5 * float((np.minimum(np.abs(p / sd), 5)[FREE] ** 2).sum())


def enough(g, need):
    score, p, (total, hits, poss, tc) = g
    if score < need or hits < 3 or hits == 3 and poss > 6:  # three marks in seven pictures: noise does that too
        return False
    # a net this sure of its marks sees a real ball in most pictures: a few strong marks on an empty path are other balls (gate N4: 3 of 17, 4 of 15, 3 of 9)
    strong = (total + .65 * (poss - hits)) / hits > 3.9
    return not strong or hits >= SPARSE * poss


def twin(g, out):
    """a second ball within 60 ms of one already found: the feeder can't, stray marks can. It has to be clear on its own"""
    return any(abs(g[1][3] - q[0][3]) < .06 for q in out)


def rounds(maps, pose, launch, opening, air, sd, grid, need, most=7, tops=20, trace=None, floor=None):
    """best flight, its evidence wiped, again -> [(p, score, hits, possible)], the best score seen at all"""
    base = flight.nominal(launch, air)
    g0, g1 = launch.open_s[0] - .15, launch.open_s[1] + .2
    pools, L0, out, best = Pools(maps), maps.L.copy(), [], 0.
    b = flight.applied(base, grid)
    against = .5 * ((grid[:, :3] / sd[:3]) ** 2).sum(1)[:, None]
    for _ in range(most):
        S, t = slide(maps, pools, b, pose, opening, g0, g1)
        Q, got = S - against, []
        for _ in range(tops):
            a, k = np.unravel_index(Q.argmax(), Q.shape)
            if Q[a, k] < (need * .5 if floor is None else floor):
                break
            near = np.abs(grid[:, 0] - grid[a, 0]) < .035
            Q[near, max(0, k - 2):k + 3] = -99
            bs = base.copy()  # the launch time is free: its prior sits on the seed
            bs[8] = t[k]
            p, info = climb(maps, bs, sd, grid[a][None], pose, opening)
            p[0, 3] += t[k]
            got.append((info[0, 0] - odd(p[0], sd), p[0], info[0]))
        ok = [g for g in got if enough(g, need) and (not twin(g, out) or g[0] >= 3 * need and g[2][1] >= .5 * g[2][2])]
        best = max([best] + [g[0] for g in got if g[2][1] >= 3])
        if trace is not None:
            trace.append(got)
        if not ok:
            break
        score, p, info = max(ok, key=lambda g: g[0])
        out.append((p, score, int(info[1]), int(info[2])))
        wipe(maps, pools, flight.applied(base, p)[0], pose, info[3])
    maps.L[:] = L0
    return out, best


def wipe(maps, pools, b, pose, tc):
    tc += PAST
    o, *_ = maps.walk(b, pose, 0, tc, 8.)
    rad = flight.seen_path(b, pose, maps.t)[0, :, 2]
    st, (n, h, w) = maps.ev.stride, maps.L.shape
    for k in np.flatnonzero((o[:, 3] >= 0) & (o[:, 3] <= tc)):
        x, y = o[k, :2] if o[k, 2] > 0 else o[k, 4:6]
        cx, cy, r = (x - maps.ev.x0) / st, (y - maps.ev.y0) / st, 1.5 * rad[k] / st
        j0, j1, i0, i1 = max(0, int(cy - r)), min(h, int(cy + r) + 2), max(0, int(cx - r)), min(w, int(cx + r) + 2)
        if j0 >= j1 or i0 >= i1:
            continue
        jj, ii = np.ogrid[j0:j1, i0:i1]
        c = maps.L[k][j0:j1, i0:i1]
        c[((ii + .5 - cx) ** 2 + (jj + .5 - cy) ** 2 <= r * r) & (c > 0)] = 0
        if pools is not None:
            pools.fresh(k, (j0, j1, i0, i1))


def afterlife(maps, pose, opening, balls, need):
    """balls [(b, score, hits, possible)] without those made of the marks that clearly stronger ones leave behind the opening, where they rattle in the CELL.
    Seen along the shot line the CELL lies on the flight paths: such marks lined up as a ball in every third burst"""
    if len(balls) < 2:
        return balls
    L0, out = maps.L.copy(), []
    tc = [float(t) if np.isfinite(t) else np.nan for t in flight.crossing(np.array([g[0] for g in balls]), opening)[0]]
    for g, t in zip(balls, tc):
        big = [(q, u) for q, u in zip(balls, tc) if q[1] >= 2 * g[1]]
        end, keep = t if np.isfinite(t) else FALL, True
        if big:
            for q, u in big:
                wipe(maps, None, q[0], pose, u if np.isfinite(u) else FALL)
            own = maps.walk(g[0], pose, 0, end, 10.)
            for q, u in big:
                if np.isfinite(u):
                    chase(maps, None, q[0], pose, u)
            left = maps.walk(g[0], pose, 0, end, 10.)
            keep = g[1] - (own[1] - left[1]) >= need and left[2] >= .5 * own[2]
            maps.L[:] = L0
        if keep:
            out.append(g)
    return out


def middle(x, w):
    i = np.argsort(x)
    c = np.cumsum(w[i]) - w[i] / 2
    return float(np.interp(w.sum() / 2, c, x[i]))


def find(ev, pose, launch, opening, wide=False, air=None, need=NEED, second=True, trace=None):
    """-> [(ball b[9], score)] in order of launch"""
    maps, air = flight.maps_of(ev), air or flight.Air()
    sd = np.maximum(air.sd, LOOSE)
    if wide:
        sd[0] = max(sd[0], .12)
    got, _ = rounds(maps, pose, launch, opening, air, sd, bank(wide), need, trace=trace)
    if second and got:
        # the balls of a burst leave alike: look again round what the first look found
        w, q = np.array([g[1] for g in got]), np.array([g[0] for g in got])
        c, k = [middle(q[:, i], w) for i in range(3)], len(got) ** -.5
        a2 = replace(air, gain=air.gain * np.exp(c[0]), elev=air.elev + c[1])
        l2 = replace(launch, aim_deg=launch.aim_deg + np.degrees(c[2]))
        sd2 = sd.copy()
        sd2[:3] = np.hypot([.035, np.radians(1.5), np.radians(1.2)], k * np.array([.02, np.radians(1), np.radians(1)]))
        again, _ = rounds(maps, pose, l2, opening, a2, sd2, bank(narrow=True), need, trace=trace)
        if len(again) > len(got) or sum(g[1] for g in again) >= sum(g[1] for g in got):
            got, launch, air = again, l2, a2
    base = flight.nominal(launch, air)
    got = afterlife(maps, pose, opening, [(flight.applied(base, g[0])[0], *g[1:]) for g in got], need)
    out = sorted([(g[0], float(g[1])) for g in got], key=lambda q: q[0][8])
    ev.paths = [b for b, _ in out]
    return out


def chase(maps, pools, b, pose, tc):
    """what a ball does behind the opening (bounce, fall, roll) taken out as well: from mark to mark, no faster than FAST"""
    st, (n, h, w) = maps.ev.stride, maps.L.shape
    o = flight.seen_path(b, pose, b[8] + np.array([max(0., tc - .02), tc]))[0]
    x, y, rad = o[1, :3]
    t, r = b[8] + tc, max(1.5 * rad / st, 2.)
    for k in np.flatnonzero((maps.t > b[8] + tc - .02) & (maps.t < b[8] + tc + AFTER)):
        cx, cy = (x - maps.ev.x0) / st, (y - maps.ev.y0) / st
        far = (rad + FAST * rad / geom.BALL_R * max(0., maps.t[k] - t)) / st + 1
        far = min(far, 8 * r)
        j0, j1, i0, i1 = max(0, int(cy - far)), min(h, int(cy + far) + 2), max(0, int(cx - far)), min(w, int(cx + far) + 2)
        if j0 >= j1 or i0 >= i1:
            continue
        c = maps.L[k][j0:j1, i0:i1]
        j, i = np.unravel_index(c.argmax(), c.shape)
        if c[j, i] <= .5:
            continue
        x, y, t = maps.ev.x0 + (i0 + i + .5) * st, maps.ev.y0 + (j0 + j + .5) * st, maps.t[k]
        jj, ii = np.ogrid[:h, :w]
        spot = (ii - i0 - i) ** 2 + (jj - j0 - j) ** 2 <= r * r
        maps.L[k][spot & (maps.L[k] > 0)] = 0
        if pools is not None:
            pools.fresh(k)


def null(ev, pose, launch, opening, wide=False, air=None, own=True):
    """the best score where no shot can be: the same frames run backwards.
    own: the burst's clear balls are taken out first. Seen along its line a lob goes up and down the same way backwards, so a ball would count as noise (100 needed: all 4 lost).
    Weak finds stay in: they may be the noise that is measured here"""
    turn = ev.t[0] + ev.t[-1]
    back = replace(ev, t=turn - ev.t[::-1], L=ev.L[::-1], dx=ev.dx[::-1], dy=ev.dy[::-1], rad=ev.rad[::-1], seen=ev.seen[::-1])
    air = air or flight.Air()
    l2 = replace(launch, open_s=(turn - launch.open_s[1], turn - launch.open_s[0]))
    maps = flight.Maps(back)
    top = CLEARLY / 1.5 if own else np.inf  # more than CLEARLY is never asked of a ball
    high = min(top, rounds(maps, pose, l2, opening, air, air.sd, bank(wide), 1e9, floor=0.)[1])
    if not own or high < DOUBT:
        return high
    fore, sd = flight.Maps(ev), np.maximum(air.sd, LOOSE)
    got = [g for g in rounds(fore, pose, launch, opening, air, sd, bank(wide), CLEARLY)[0] if g[2] >= .7 * g[3]]
    pools = Pools(fore)
    for g in got:
        b = flight.applied(flight.nominal(launch, air), g[0])
        tc = float(flight.crossing(b, opening)[0][0])
        wipe(fore, pools, b[0], pose, tc if np.isfinite(tc) else FALL)
        if np.isfinite(tc):
            chase(fore, pools, b[0], pose, tc)
    maps.L[:] = fore.L[::-1]
    return min(high, rounds(maps, pose, l2, opening, air, air.sd, bank(wide), 1e9, floor=0.)[1])


# ---------- light test ----------

def crosses(path, pose, spots, pad=6.):
    """does a painted ball fly through a marked spot: two pictures' worth of its way to the opening"""
    X = path['X'][~path['inside']][::4]
    xy = geom.project(pose, X)[0]
    return any(((xy[:, 0] > a - pad) & (xy[:, 0] < c + pad) & (xy[:, 1] > b - pad) & (xy[:, 1] < d + pad)).sum() * .016 > .05 for a, b, c, d, _ in spots)


def painted_burst(rng, pose, opening, d, side, goes_in):
    """4 made-up balls from d in away -> what the robot would say, their flights b[9], paths"""
    from . import paint
    aim, into = geom.aim_point(opening), np.degrees(np.arctan2(opening.N[1], opening.N[0]))
    off = (np.degrees(np.arccos(min(1., flight.WALL / d))) + rng.uniform(0, 8)) * side
    a = np.radians(into + off)
    turret = np.array([*(aim[:2] - d * np.array([np.cos(a), np.sin(a)])), flight.EXIT_Z])
    l = Launch(turret, into + off, d, 0., 0., (0., 0.))
    v = np.linspace(170, 420, 126)
    b = np.repeat(flight.nominal(l)[None], len(v), 0)
    b[:, 3] = v
    h = flight.crossing(b, opening)[2]
    ok = np.isfinite(h)
    want = 7. if goes_in else (-6. if rng.random() < .5 else 20.)
    l.v_guess = float(v[ok][np.abs(h[ok] - want).argmin()])
    t0 = .25 + np.concatenate([[0], np.cumsum(rng.uniform(.15, .3, 3))])
    B, paths = [], []
    for t in t0:
        for _ in range(30):  # near the edge nobody could say who is right
            q = flight.nominal(l, None, t)
            q[3] *= 1 + rng.normal(0, .015)
            q[4:6] += np.radians(rng.normal(0, .8, 2))
            q[6] *= np.exp(rng.normal(0, .15))
            tc, u, hh, *_ = flight.crossing(q, opening)
            room = float(flight.inner(opening, opening.bottom + u[0] * opening.U + hh[0] * opening.H)[0]) if np.isfinite(tc[0]) else -9.
            if room > 1.8 if goes_in else room < -2.2:
                break
        end = float(tc[0]) if np.isfinite(tc[0]) else .6
        p = paint.flown(q, end if goes_in else end + .4)
        B.append(q), paths.append(paint.settle(p, opening) if goes_in else p)
    return l, np.array(B), paths


def light_test(frames, eyes, pose, opening, box, bursts=10, exposure=1 / 128, seed=0, told=None, spots=None):
    """10 bursts of 4 painted balls fly through the last still frames; the real net and the real search look for them -> (found, of).
    spots: [[x0, y0, x1, y1, how]] px where the light takes something away (camctl.glare): every second burst flies through them if any can. 7 bursts land in the CELL, 3 miss it.
    told: a dict that gets across=(found, of) of those that cross a spot, rest=(right, of) of the ends judged by flight.outcome, and the details"""
    from concurrent.futures import ThreadPoolExecutor
    from . import paint
    from .net import planes
    rng, spots = np.random.default_rng(seed), [list(map(float, q)) for q in spots or ()]
    real = [f for f in frames if not f.copy][-90:]
    rm = paint.room(real, lambda i: planes(real[i].jpeg), box)
    step = float(np.median(np.diff([f.t for f in real]))) if len(real) > 2 else 1 / 30
    n, rows, i0, across, rest = 0, [], 0, [0, 0], [0, 0]

    def burst(q):
        nonlocal i0
        goes_in = q % 10 not in (2, 5, 8)
        l, b, paths = painted_burst(rng, pose, opening, float(np.linspace(38, 72, bursts)[q]), 1 if q % 2 else -1, goes_in)
        over = [crosses(p, pose, spots) for p in paths]
        for _ in range(12 if spots and q % 2 else 0):
            if sum(over) == 4:
                break
            c = painted_burst(rng, pose, opening, float(rng.uniform(36, 72)), float(rng.choice([-1, 1])), goes_in)
            k = [crosses(p, pose, spots) for p in c[2]]
            if sum(k) > sum(over):
                (l, b, paths), over = c, k
        t0 = b[:, 8]
        tc = flight.crossing(b, opening)[0]
        tc = np.where(np.isnan(tc), .6, tc)
        stamps = np.arange(0, t0[-1] + tc[-1] + .42, step)
        k = np.arange(i0, i0 + len(stamps)) % (2 * len(real))
        k, i0 = np.where(k < len(real), k, 2 * len(real) - 1 - k), i0 + len(stamps)  # there and back: no jump
        l = replace(l, v_guess=l.v_guess * rng.uniform(.95, 1.05), open_s=(t0[0] - .1, t0[-1] + .1))
        return l, b, tc, over, goes_in, paint.with_balls([real[i] for i in k], None, stamps, paths, pose, rm, rng, exposure, spots=spots, pool=pool)

    with ThreadPoolExecutor(2) as pool:  # the next burst is painted while this one is looked at
        ahead = burst(0)
        for q in range(bursts):
            (l, b, tc, over, goes_in, shot), ahead = ahead, None
            ahead = burst(q + 1) if q + 1 < bursts else None
            ev = eyes.evidence(shot, box)
            left, hit = find(ev, pose, l, opening), 0
            for i, (c, end) in enumerate(zip(b, tc)):
                s = np.arange(.05, end, .03)
                true = flight.seen_path(c, pose, c[8] + s)[0]
                mine = next((g for g in left if np.median(np.hypot(*(flight.seen_path(g[0], pose, c[8] + s)[0][:, :2] - true[:, :2]).T)) < 10), None)
                across[1] += over[i]
                if mine is None:
                    continue
                left = [g for g in left if g is not mine]
                hit += 1
                across[0] += over[i]
                if i % 2 == q % 2:
                    p = flight.outcome(ev, flight.fit(ev, pose, mine, l, opening), pose, opening)[1]
                    rest[0] += p is not None and (p > .5) == goes_in
                    rest[1] += 1
            n += hit
            rows.append((round(l.dist, 1), hit, len(left), sum(over)))
            del ev
    if told is not None:
        told.update(across=tuple(across), rest=tuple(rest), bursts=rows, white=rm.white.tolist(), noise=rm.noise, chroma=rm.chroma, quality=rm.quality, ghosts=sum(r[2] for r in rows))
    return n, 4 * bursts
