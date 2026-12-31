"""What stands in the room: the HIVE from shotcam/field.json, field, balls, people, junk. Code field frame, inches."""
import json, math, os
import numpy as np
from render import project

HERE = os.path.dirname(os.path.abspath(__file__))
DATA = os.path.join(HERE, "..", "data")
J = json.load(open(os.path.join(HERE, "..", "shotcam", "field.json")))
CX = J["centers_x"]
PY, PZ = J["pivot"]
RIB_A = [J["rims"][r]["a"] for r in ("opening", "back")]
RIB_W = .5                          # half depth of the coloured moulding along the arm (band + the tongue that holds the sheets)
G = np.array([0, 0, -386.09])
R_POLLEN, R_NECTAR = 1.4, 1.81
X, Y, Z = np.eye(3)
# layers of the texture array: 0-31 patches of rooms, 32-47 fabric and prints, then the named ones
SIGN, STICKERS, BOARDS, STRIPES = 48, (49, 50, 51, 52), (53, 54, 55, 56), 57


def unit(v):
    v = np.asarray(v, float)
    return v / max(np.linalg.norm(v), 1e-9)


def srgb(c):
    c = np.asarray(c, float)
    return np.where(c <= .04045, c / 12.92, ((np.maximum(c, 0) + .055) / 1.055) ** 2.4)


def outline_planes(kind):
    """23 planes (u, h, offset): 5 sides and the round corners"""
    o = np.array(J["rims"]["opening"][kind + "_line"])
    keep = [i for i in range(35) if i % 7 in (0, 2, 4, 6)]          # 6 arc steps -> 3
    p = o[keep]
    mid = p.mean(0)
    out = []
    for i in range(len(p)):
        a, b = p[i], p[(i + 1) % len(p)]
        n = np.array([(b - a)[1], -(b - a)[0]])
        n /= np.linalg.norm(n)
        if n @ (a - mid) < 0:
            n = -n
        arc = i % 4 != 3
        out.append([*n, n @ a + (.015 if arc else 0)])
    out += [out[-1]] * (23 - len(out))
    return np.array(out)


class Hive:
    """red or blue HIVE at a tilt (rad); + = scoring side up"""

    def __init__(s, name, tilt, rate=0.0, build=None):
        """build: per rib (0-3 as in rib_corners) a 3x4 map of (u, a, h): how it really stands, against the CAD"""
        s.build = build if build is not None else [np.eye(3, 4)] * 4
        s.name, s.tilt, s.rate, s.cx = name, tilt, rate, CX[name]
        c, n = math.cos(tilt), math.sin(tilt)
        s.o, s.a, s.h = np.array([s.cx, PY, PZ]), np.array([0, c, n]), np.array([0, -n, c])

    def at(s, p):
        p = np.asarray(p, float)
        return s.o + p[..., :1] * X + p[..., 1:2] * s.a + p[..., 2:] * s.h

    def turned(s, dt):
        return Hive(s.name, s.tilt + s.rate * dt, s.rate, s.build)


def rib_corners(hive, deeper=0.0):
    """(4 ribs, 5 corners, outer / inner, 3): scoring opening, scoring back, audience opening, audience back"""
    p = np.zeros((4, 5, 2, 3))
    for i in range(4):
        r = J["rims"][("opening", "back")[i % 2]]
        for j, line in enumerate(("outer", "inner")):       # corners as in shotcam/geom.py
            p[i, :, j] = np.insert(np.array(r[line]), 1, (r["a"] + deeper * (-1 if i % 2 == 0 else 1)) * (1 if i < 2 else -1), 1)
        p[i] = p[i] @ hive.build[i][:, :3].T + hive.build[i][:, 3]
    return hive.at(p)


def crooked(rng, sd):
    """a HIVE put together by hand: every rib moved, turned and bent so that its corners are off by about sd inches"""
    out = []
    for i in range(4):
        a = RIB_A[i % 2] * (1 if i < 2 else -1)
        m = rng.normal(0, sd * .39, (3, 3)) * [1 / 10, 0, 1 / 8]        # per inch of u and of h
        mid = np.array([0, a, 5.5])
        out.append(np.column_stack([np.eye(3) + m, rng.normal(0, sd * .39, 3) - m @ mid]))
    return out


FEET = np.array(J["feet"], float)


class Scene:
    def __init__(s):
        s.prims, s.balls, s.groups, s.glass, s.lights = [], [], [], [], []
        s.kind, s.ball_move, s.nfly = [], [], 0
        s.alike = []                # (point, size): yellow or round things that aren't POLLEN
        s.hives = {}
        s.flicker = []              # (middle, radius) where the light changes from picture to picture
        s.p0 = s.b0 = s.g0 = 0
        s.panes = []
        s.move = (0, 0, 0, 0)

    def prim(s, c, k, x, hx, y, hy, z, hz, col, mix=0, spec=.04, metal=0, tex=-1, uv=.05):
        s.prims.append([*c, k, *x, hx, *y, hy, *z, hz, *col, mix, spec, metal, tex, uv])

    def box(s, c, x, y, z, h, col, **k):
        s.prim(c, 0, x, h[0], y, h[1], z, h[2], col, **k)

    def bar(s, a, b, w, d, up, col, **k):
        a, b = np.asarray(a, float), np.asarray(b, float)
        x = unit(b - a)
        y = unit(np.cross(up, x))
        s.box((a + b) / 2, x, y, np.cross(x, y), (np.linalg.norm(b - a) / 2, w / 2, d / 2), col, **k)

    def caps(s, a, b, r, col, kind=1, **k):
        a, b = np.asarray(a, float), np.asarray(b, float)
        x = unit(b - a + 1e-7)
        y = unit(np.cross(x, Z if abs(x[2]) < .9 else X))
        s.prim((a + b) / 2, kind, x, np.linalg.norm(b - a) / 2, y, r, np.cross(x, y), r, col, **k)

    def ball(s, p, col, rng, kind=0, r=None, v=(0, 0, 0), spin=(0, 0, 0), acc=(0, 0, 0), kink=1e6, v2=(0, 0, 0)):
        r = r or (R_POLLEN if kind == 0 else R_NECTAR)
        q = rng.normal(size=4)
        big = kind in (1, 2)
        s.balls.append([*p, r, *v, .9853 if big else .9872, *(q / np.linalg.norm(q)), *spin, 0, *col, float(big), *acc, kink, *v2, 0])
        s.kind.append(kind)
        s.ball_move.append(s.move)

    def quad(s, c, u, v, haze=.02, tri=0, wobble=.03, cell=1):
        s.glass.append([*c, 0, *u, 0, *v, 0, haze, tri, wobble, cell, *s.move])

    def light(s, c, u, v, e):
        s.lights.append([*c, 0, *u, 0, *v, 0, *e, 0])

    def end(s, everywhere=False):
        """closes a group: what was added since the last one moves together and shares a bounding ball"""
        ps, bs = s.prims[s.p0:], s.balls[s.b0:]
        if ps or bs:
            pts = np.array([p[:3] for p in ps] + [b[:3] for b in bs])
            rad = np.array([p[7] + p[11] if p[3] == 1 else 14.6 if p[3] == 2 else math.sqrt(p[7] ** 2 + p[11] ** 2 + p[15] ** 2) for p in ps] + [b[3] for b in bs])
            c = ((pts - rad[:, None]).min(0) + (pts + rad[:, None]).max(0)) / 2
            r = 1e9 if everywhere else (np.linalg.norm(pts - c, axis=1) + rad).max() + .01
            s.groups.append((c, r, s.p0, len(ps), s.b0, len(bs), s.move))
        gs = np.array(s.glass[s.g0:])
        if len(gs):
            c = gs[:, :3].mean(0)
            r = (np.linalg.norm(gs[:, :3] - c, axis=1) + np.linalg.norm(gs[:, 4:7], axis=1) + np.linalg.norm(gs[:, 8:11], axis=1)).max()
            s.panes.append((*c, r + (4 if any(s.move) else .1), s.g0, len(s.glass)))
        s.p0, s.b0, s.g0, s.move = len(s.prims), len(s.balls), len(s.glass), (0, 0, 0, 0)

    def at(s, j, t):
        """ball j's centre at times t"""
        b, t = s.balls[j], np.atleast_1d(np.asarray(t, float))[:, None]
        p = np.array(b[:3])
        if j < s.nfly:
            v, a, k, v2 = np.array(b[4:7]), np.array(b[20:23]), b[23], np.array(b[24:27])
            q = p + v * t + .5 * a * t * t
            u = t - k
            return np.where(u <= 0, q, p + v * k + .5 * a * k * k + v2 * u + .5 * a * u * u)
        mv = s.ball_move[j]
        if not any(mv):
            return np.repeat(p[None], len(t), 0)
        a = mv[3] * t[:, 0]
        d = p - [0, PY, PZ]
        return np.stack([np.full(len(t), d[0]), d[1] * np.cos(a) - d[2] * np.sin(a) + PY, d[1] * np.sin(a) + d[2] * np.cos(a) + PZ], 1) + np.array(mv[:3]) * t


# ---------------------------------------------------------------- the field

def colours(rng):
    j = lambda c, s: srgb(np.clip(np.array(c) / 255 + rng.normal(0, s, 3), .01, .99))
    y = np.array([rng.uniform(.86, .96), rng.uniform(.72, .88), rng.uniform(.05, .27)])
    return dict(pollen=srgb(y) * rng.uniform(1.2, 1.9),        # real ones look 1.6x brighter in flight than a matt ball would (notes/lighting.md)
                 red=j((236, 50, 62), .03), blue=j((45, 88, 215), .03), rib_red=j((192, 46, 48), .045), rib_blue=j((44, 54, 172), .045),
                alu=np.array([.50, .51, .52]) * rng.uniform(.6, 1.15), black=srgb(np.full(3, rng.uniform(.08, .24))), pipe=j((100, 175, 70), .05), ring=j((250, 185, 60), .03),
                gold=j((205, 180, 60), .04))


def add_hive(S, rng, hive, C, heap, plastic, sticker):
    """heap: {'scoring': [kinds], 'audience': [kinds]}"""
    haze, wob = plastic
    mv = (0, 0, 0, hive.rate)
    for side, k in (("scoring", 1), ("audience", -1)):
        S.move = mv
        col = C["rib_" + hive.name]
        rid = (0 if hive.name == "red" else 4) + (0 if side == "scoring" else 2)
        for i, a in enumerate((RIB_A[0] - RIB_W, RIB_A[1] + RIB_W)):
            F = hive.build[(0 if side == "scoring" else 2) + i]
            c0 = np.array([0, k * a, 0])
            D = np.linalg.inv(F[:, :3]) @ np.stack([X, hive.a, hive.h])      # rows: world -> the rib's own (u, a, h)
            S.prim(hive.at(F[:, :3] @ c0 + F[:, 3]), 2, D[0], 11, D[1], RIB_W, D[2], 14, col, spec=.05, uv=rid + i + 1)
            inward = -1 if i == 0 else 1
            for sg in (-1, 1):
                p, q = hive.at([sg * 2.6, k * a, -1.75]), hive.at([sg * .75, k * a, -2.75])
                S.bar(p, q, .56, .45, hive.h, col)
            S.box(hive.at([0, k * (a + inward * .7), -2.3]), X, hive.a, hive.h, (.72, 1.0, .68), col)
        for u in (-9.75, 9.75):
            S.caps(hive.at([u, k * 10, 6.22]), hive.at([u, k * 21, 6.22]), .2, C["alu"], spec=.3, metal=.4)
        S.bar(hive.at([0, k * 4.7, -2.212]), hive.at([0, k * 21.4, -2.212]), 1, 1, hive.h, C["alu"], spec=.2, metal=.4)
        S.bar(hive.at([0, k * 1.0, -.2]), hive.at([0, k * 5.2, -2.1]), 1.1, 1.3, hive.h, C["alu"], spec=.2, metal=.4)
        if sticker[side] is not None:
            shift = rng.normal(0, .25, 2)
            S.box(hive.at([shift[0], k * 14.02 + shift[1], -1.52]), X, hive.a, hive.h, (8.5, 2.5, .015), srgb(np.full(3, rng.uniform(.86, .97))), tex=sticker[side], uv=-2, mix=1)
        for name in ("bottom", "right", "left", "roof_right", "roof_left"):
            q = hive.at(np.array(J["skins"][name], float) * [1, k, 1])
            S.quad(q.mean(0), (q[1] - q[0] + q[2] - q[3]) / 4, (q[3] - q[0] + q[2] - q[1]) / 4, haze, 0, wob)
        b = lambda u, h: hive.at([u, k * 9.43, h])
        S.quad(b(0, 2.6), X * 10.2, hive.h * 4.1, haze, 0, wob * .6)
        S.quad(b(0, 9.7), X * 10.2, hive.h * 3.2, haze, 1, wob * .6)
        for j, kd in enumerate(heap.get(side, ())):
            r = R_POLLEN if kd == 0 else R_NECTAR
            row, col_ = j // 6, j % 6
            u = -8.3 + 3.2 * col_ + rng.uniform(-.2, .2)
            lift = (0, 1.9)[row % 2] if row else 0
            p = hive.at([np.clip(u + (1.4 if row % 2 else 0), -8.4, 8.4), k * (9.5 + r + (0 if row == 0 else .9 + 2.4 * ((row + 1) // 2) * (row % 2 == 0))), -1.45 + r + lift])
            S.ball(p, C[("pollen", "red", "blue")[kd]] * rng.uniform(.92, 1.04), rng, kd)
        S.end()
    S.hives[hive.name] = hive


def add_frame(S, rng, C, sign):
    alu = C["alu"]
    for l in J["legs"]:
        a, b = l["line"]
        S.bar(a, b, 1, 1, X, alu, spec=.15, metal=.4)
        S.box(np.add(a, (0, 0, .4)), X, Y, Z, (.8, .9, .7), C["black"])
    for i, l in enumerate(J["foot_bars"]):
        a, b = l["line"]
        S.bar(a, b, 1.98, 2.15, Z, alu, spec=.15, metal=.4, uv=9 + i)        # uv without a texture = the number in the id picture
    S.bar(*J["top_bar"]["line"], 1, 1, Z, alu, spec=.15, metal=.4)
    for x in (59, 85):
        S.box((x, 72, 42.6), X, Y, Z, (.9, 1.6, 1.7), C["black"] if rng.random() < .7 else alu)
        S.caps((x - 1.4, 72, PZ), (x + 1.4, 72, PZ), .5, alu, spec=.2, metal=.4)
    if sign:
        for s in (1, -1):
            n = unit((0, s * .9, .42))
            d = unit(np.cross(X, n)) * -s
            d = d if d[2] > 0 else -d
            S.box((72, 72 + s * 2.95, 37), X * s * -1, n, d, (14.2, .06, 3.1), C["gold"], tex=SIGN, uv=-1, mix=1)
            S.alike += [((72 + rng.uniform(-13, 13), 72 + s * 2.95, 37), 6)] * 2
    S.end()


def add_flowers(S, rng, C, stock):
    for f in J["flowers"]:
        if rng.random() < .1:
            continue
        x, y = f["xy"]
        o = np.array([x, y, 0]) + [*rng.normal(0, .6, 2), 0]
        for dx, dy in ((1, 1), (1, -1), (-1, 1), (-1, -1)):
            S.caps(o + (dx * 1.725, dy * 1.725, 1), o + (dx * 1.725, dy * 1.725, 20.6), .525, C["pipe"])
        c = [o + (2.95 * math.cos(q), 2.4 * math.sin(q), 0) for q in np.arange(6) * math.pi / 3]
        for i in range(6):
            S.bar(c[i] + (0, 0, 20.8), c[(i + 1) % 6] + (0, 0, 20.8), .55, 1.15, Z, C["ring"])
            S.bar(c[i] + (0, 0, 4.5), c[(i + 1) % 6] + (0, 0, 4.5), .55, 1.35, Z, C["black"])
        S.box(o + (0, 0, .1), X, Y, Z, (2.9, 2.4, .3), C["black"])
        S.box(o + (0, 0, 22.5), X, Y, Z, (2.7, 1.0, .12), srgb([.54, .36, .52]))
        for j in range(int(rng.integers(0, stock + 1))):
            S.ball(o + (*rng.normal(0, .2, 2), 1.9 + 2.82 * j), C["pollen"] * rng.uniform(.92, 1.04), rng)
        S.alike.append((o + (0, 0, 20.8), 4))
        S.end()


def add_walls(S, rng, C, kind, haze):
    half = 71.3
    h = 11.6
    wood = srgb(np.array([.82, .70, .50]) * rng.uniform(.75, 1.05))
    for dx, dy in ((1, 0), (-1, 0), (0, 1), (0, -1)):
        c, t, n = np.array([72 + dx * half, 72 + dy * half, 0]), np.array([-dy, dx, 0.0]), np.array([dx, dy, 0.0])
        if kind == "wood":
            S.box(c + (0, 0, 4.7), t, n, Z, (half + 1, .6, 4.7), wood, tex=int(rng.integers(32)), uv=.03, mix=rng.uniform(0, .25))
            continue
        rail = C["black"] if kind != "alu" else C["alu"]
        for z in (.5, h):
            S.box(c + (0, 0, z), t, n, Z, (half + 1, .5, .45), rail, spec=.08)
        for i in range(7):
            S.box(c + t * (i - 3) * 23.5 + (0, 0, h / 2), t, n, Z, (.4, .45, h / 2), rail, spec=.08)
        if kind == "film":      # white protective film with print, still on the panels
            S.box(c + (0, 0, h / 2), t, n, Z, (half, .06, h / 2 - .5), srgb([.86, .84, .83]), tex=int(rng.integers(32, 48)), uv=.06, mix=.25)
        else:
            S.quad(c + (0, 0, h / 2), t * half, Z * (h / 2 - .4), haze * .7, 0, .03, 0)
    S.end(True)


def add_floor_things(S, rng, C, n):
    tape = [srgb([.80, .16, .18]), srgb([.16, .36, .82]), srgb([.9, .9, .9])]
    for x0, y0, x1, y1, blue in ((11.9, 96.9, 12.9, 117.6, 0), (1.9, 95.9, 12.9, 96.9, 0), (1.9, 117.6, 12.9, 118.6, 0), (1.9, 1.9, 24.6, 3.9, 0),
                                 (131.1, 26.4, 132.1, 47.1, 1), (131.1, 47.1, 142.1, 48.1, 1), (131.1, 25.4, 142.1, 26.4, 1), (119.4, 140.1, 142.1, 142.1, 1)):
        if rng.random() > .15:
            S.box(((x0 + x1) / 2, (y0 + y1) / 2, .01), X, Y, Z, ((x1 - x0) / 2, (y1 - y0) / 2, .012), tape[blue])
    for _ in range(int(rng.integers(0, 5))):
        q, w = rng.uniform(15, 129, 2), rng.uniform(0, math.pi)
        S.box((*q, .01), (math.cos(w), math.sin(w), 0), (-math.sin(w), math.cos(w), 0), Z, (rng.uniform(4, 40), rng.uniform(.2, .6), .015), tape[rng.integers(3)] * rng.uniform(.5, 1))
    S.end()
    spots = []
    def put(p, kd):
        r = R_POLLEN if kd == 0 else R_NECTAR
        p = np.clip(p, 3.2, 140.8)
        if any(np.hypot(*(p - q)) < r + s + .05 for q, s in spots):
            return
        spots.append((p, r))
        S.ball((*p, r), C[("pollen", "red", "blue")[kd]] * rng.uniform(.9, 1.04), rng, kd)
        if kd:
            S.alike.append(((*p, r), 2))
    kd = lambda: 0 if rng.random() < .72 else int(rng.integers(1, 3))
    left = n
    while left > 0:
        w = rng.random()
        if w < .5:
            put(rng.uniform(4, 140, 2), kd())
            left -= 1
        elif w < .75:           # a row along a wall, as staged or as they roll
            m, side, k0 = int(rng.integers(3, 9)), rng.integers(4), kd()
            a = rng.uniform(8, 110)
            for i in range(m):
                q = np.array([a + i * rng.uniform(2.85, 3.6), 3.3 + rng.exponential(.4)])
                q = q if side % 2 else q[::-1]
                put(q if side < 2 else 144 - q, k0)
            left -= m
        else:                   # a clump, touching
            m, o = int(rng.integers(2, 7)), rng.uniform(8, 136, 2)
            for i in range(m):
                put(o + rng.normal(0, 2.6, 2), kd())
            left -= m
    if S.p0 < len(S.prims) or S.b0 < len(S.balls):
        S.end()


def add_robot(S, rng, C, at, facing, yellow):
    c, n = math.cos(facing), math.sin(facing)
    x, y, B = np.array([c, n, 0]), np.array([-n, c, 0]), np.array([at[0], at[1], 0.0])
    base = [C["alu"] * .6, C["black"], srgb(rng.uniform(0, .8, 3))][rng.integers(3)]
    S.box(B + Z * 3.4, x, y, Z, (8, 7.2, .3), base, spec=.1)
    for s in (-1, 1):
        S.box(B + y * s * 6.2 + Z * 4, x, y, Z, (8.6, .3, 1.8), base, spec=.1, tex=int(rng.integers(32)), mix=.3)
        for k in (-1, 1):
            w = B + x * k * 6 + y * s * 7.6 + Z * 2.05
            col = srgb([.93, .78, .12]) if yellow and rng.random() < .8 else C["black"]
            S.caps(w - y * .8, w + y * .8, 2.05, col, kind=3)
            S.caps(w - y * .85, w + y * .85, 1.1, C["alu"], kind=3)
    for _ in range(int(rng.integers(8, 18))):
        p = B + x * rng.uniform(-7, 7) + y * rng.uniform(-6, 6) + Z * rng.uniform(4, 13)
        q = rng.random()
        col = srgb([.95, .8, .1]) if yellow and q < .25 else C["alu"] if q < .55 else srgb(rng.uniform(0, .7, 3)) if q < .8 else C["black"]
        if rng.random() < .75:
            S.box(p, x, y, Z, np.exp(rng.uniform(-1.3, 1.2, 3)), col, tex=int(rng.integers(32)), mix=rng.uniform(0, .7), uv=.12)
        else:
            d = [x, y, Z][rng.integers(3)]
            S.caps(p - d * rng.uniform(.3, 4), p + d, rng.uniform(.2, 1.6), col, kind=int(rng.choice([1, 3])))
    if rng.random() < .5:
        S.box(B + Z * rng.uniform(5, 12) + x * 8, x, y, Z, (.05, .4, .15), srgb([.2, 1, .3]) if rng.random() < .5 else srgb([1, .2, .1]), metal=-4)
    S.alike.append((B + Z * 6, 14 if not yellow else 6))
    S.end()


SKIN = [(.93, .76, .66), (.86, .66, .53), (.75, .54, .40), (.55, .37, .26), (.36, .24, .18)]


def add_person(S, rng, C, at, facing, yellow=False, crouch=0.0, holds=None, move=None, stripes=False):
    """capsules in clothes: a shape to hide things and to carry colours, nobody in particular"""
    S.move = move or (0, 0, 0, 0)
    k = rng.uniform(.88, 1.08)
    p0 = len(S.prims)
    f, r = np.array([math.cos(facing), math.sin(facing), 0]), np.array([math.sin(facing), -math.cos(facing), 0])
    O = np.array([at[0], at[1], 0.0])
    skin = srgb(np.array(SKIN[rng.integers(5)]) * rng.uniform(.93, 1.05))
    shirt = srgb([rng.uniform(.88, .98), rng.uniform(.68, .88), rng.uniform(.05, .25)]) if yellow else srgb(np.clip(rng.uniform(0, 1) * np.ones(3) + rng.normal(0, .22, 3), .03, .95))
    pants = srgb(np.clip(np.array([.18, .2, .28]) * rng.uniform(.3, 2.2) + rng.normal(0, .05, 3), .02, .8))
    tex = dict(tex=STRIPES, mix=1, uv=.16) if stripes else dict(tex=int(rng.integers(32, 48)), mix=float(rng.choice([0, .15, .5])), uv=rng.uniform(.03, .09))
    hip = 36 * k * (1 - .45 * crouch)
    P = lambda a, b, h: O + r * a + f * b + Z * h
    for s in (-1, 1):
        kn = P(s * 4.2, 3 + 9 * crouch + rng.uniform(-2, 3), hip * .52)
        S.caps(P(s * 3.6, 0, hip), kn, 3.1 * k, pants)
        S.caps(kn, P(s * 4.4, rng.uniform(-1, 1), 3.5), 2.3 * k, pants if rng.random() < .8 else skin)
        S.caps(P(s * 4.6, -1.5, 1.6), P(s * 5, 5.5, 1.5), 1.7, srgb(rng.choice([.06, .9, .4]) * np.ones(3)))
    sh = hip + 19 * k
    lean = 6 * crouch + rng.uniform(-1, 2.5)
    S.caps(P(-3.2, 0, hip + 1), P(-4.4, lean, sh - 1), 4.3 * k, shirt, **tex)
    S.caps(P(3.2, 0, hip + 1), P(4.4, lean, sh - 1), 4.3 * k, shirt, **tex)
    S.caps(P(-6, lean, sh), P(6, lean, sh), 2.7 * k, shirt, **tex)
    if rng.random() < .55:
        S.box(P(0, lean * .6 + 4.4 * k, sh - 8), r, f, Z, (rng.uniform(2, 5), .15, rng.uniform(2, 5)), shirt, tex=int(rng.integers(32, 48)), mix=rng.uniform(.4, 1), uv=.1)
    pose = rng.random()
    for s in (-1, 1):
        a = P(s * 7.6, lean, sh - .5)
        if pose < .45:          # gamepad, phone, laptop
            e, h = P(s * 9, lean + 3, sh - 11 * k), P(s * 2.6, lean + 11, sh - 9 * k + rng.uniform(-1, 2))
        elif pose < .8:         # hanging
            e, h = P(s * 9.2, lean - 1, sh - 11.5 * k), P(s * 9.4, lean + 2.5, sh - 21 * k)
        else:                   # reaching
            d = unit(f * rng.uniform(.2, 1.5) + r * s * rng.uniform(0, 1) + Z * rng.uniform(-.8, 1.1))
            e = a + d * 11 * k
            h = e + unit(d + rng.normal(0, .3, 3)) * 10 * k
        S.caps(a, e, 2.1 * k, shirt, **tex)
        S.caps(e, h, 1.5 * k, skin if rng.random() < .6 else shirt)
        S.caps(h, h + unit(h - e) * 3, 1.6 * k, skin)
        if s == 1 and holds is not None:
            holds(h + unit(h - e) * 4.5)
    if pose < .45:
        S.box(P(0, lean + 12, sh - 8.5 * k), r, f, Z, (3, 1.6, .7) if rng.random() < .7 else (6.5, .3, 4.5), srgb(np.full(3, rng.uniform(.03, .2))))
    nk = P(0, lean + .8, sh + 2)
    hd = nk + Z * 6.2 * k + f * 1.0
    S.caps(nk, hd, 2.1, skin)
    S.caps(hd - Z * .9, hd + Z * 1.4, 3.5 * k, skin)
    hair = srgb(np.array([(.06, .05, .05), (.22, .14, .09), (.55, .42, .24), (.6, .6, .6)][rng.integers(4)]))
    S.caps(hd + Z * 2.2 - f * 1.1, hd + Z * 1.0 - f * 1.3, 3.75 * k, hair)
    for q in S.prims[p0:]:
        q[20] = 0.0             # cloth and skin don't shine
    if yellow:
        S.alike += [(P(0, 0, sh - 6), 8)] * 2
    S.end()


def add_junk(S, rng, C, cam, n):
    """things round and over the field, some of them yellow"""
    for _ in range(n):
        p = np.array([rng.uniform(-90, 234), rng.uniform(-90, 234), rng.uniform(0, 70)])
        if np.all(np.abs(p[:2] - 72) < 76) and rng.random() < .8:
            p[rng.integers(2)] = 72 + rng.choice([-1, 1]) * rng.uniform(80, 140)
        near = np.linalg.norm(p - cam["pos"])
        if near < 25:
            continue
        size = .3 if near < 70 else 1.0
        yel = rng.random() < .4
        col = srgb([rng.uniform(.85, 1), rng.uniform(.62, .9), rng.uniform(.02, .3)]) if yel else srgb(rng.uniform(0, .85, 3) * rng.uniform(.3, 1.1))
        w = rng.uniform(0, 6.28)
        x, y = np.array([math.cos(w), math.sin(w), 0]), np.array([-math.sin(w), math.cos(w), 0])
        if rng.random() < .25:
            x, y, z = np.linalg.qr(rng.normal(size=(3, 3)))[0]
        else:
            z = Z
        k = rng.random()
        if k < .5:
            h = np.exp(rng.uniform(-.6, 2.5, 3)) * size
            if not near < 70 and rng.random() < .5:
                p[2] = h[2]
            S.box(p, x, y, z, h, col, tex=int(rng.integers(48)), uv=rng.uniform(.02, .1), mix=float(rng.choice([0, .5, 1])) if not yel else rng.choice([0, .2]), spec=.05)
        elif k < .75:
            S.caps(p, p + x * rng.uniform(.5, 24) * size, rng.uniform(.4, 5) * size, col, kind=int(rng.choice([1, 3])))
        elif k < .9:
            m = int(rng.integers(3, 7))      # a glove, a cable, a bunch
            for _ in range(m):
                S.caps(p, p + rng.normal(0, 3.5, 3) * size, rng.uniform(.4, 1.3) * size, col)
        else:                                # another ball: tennis size to basket ball, holes or not, never like POLLEN
            c2 = srgb([[.45, .15, .6], [.1, .55, .25], [.93, .93, .92], [.9, .35, .1], [.1, .1, .1]][rng.integers(5)])
            S.ball(p, c2, rng, 3, r=float(rng.choice([1.45, 1.45, 2.5, 4.7])) * (1 if size == 1 else .5))
            if rng.random() < .5:
                S.balls[-1][7] = 2.0
        if yel or k >= .9:
            S.alike.append((p, 3))
        S.end()


def add_net(S, rng, cam):
    f = rng.uniform(.12, .5)
    c = cam["pos"] + (np.array([72, 72, 45]) - cam["pos"]) * f
    n = unit(cam["Z"] + rng.normal(0, .25, 3) * [1, 1, 0])
    u = unit(np.cross(n, Z))
    if rng.random() < .4:
        c = c + u * rng.choice([-1, 1]) * 120        # covers a part of the picture
    S.glass.append([*c, 0, *(u * 120), 0, *(np.cross(u, n) * 90), 0, rng.uniform(1.5, 2.2), 2 + rng.uniform(.03, .07), float(rng.choice([.03, .05, .8], p=[.5, .35, .15])), 2, 0, 0, 0, 0])
    S.end()


def add_screen(S, rng, at, facing):
    c, n = math.cos(facing), math.sin(facing)
    S.box((*at, rng.uniform(55, 90)), np.array([-n, c, 0]), np.array([c, n, 0]), Z, (rng.uniform(14, 34), .8, rng.uniform(9, 19)), (.5, .5, .5), tex=int(rng.choice(BOARDS)), uv=-1, mix=1, metal=-rng.uniform(1, 2.5))
    S.end()


# ---------------------------------------------------------------- flights

def fly(p, v, t, lift=0.0, k=.0011, dt=.004):
    """drag and backspin lift, to time t -> place, speed, acceleration there"""
    p, v = np.array(p, float), np.array(v, float)
    def acc(v):
        s = np.linalg.norm(v)
        side = np.cross(v, Z)
        up = np.cross(unit(side), v / max(s, 1e-6))
        return G - k * s * v + lift * k / .45 * s * s * up
    n = max(int(t / dt), 1)
    for _ in range(n):
        a = acc(v)
        p, v = p + v * t / n + .5 * a * (t / n) ** 2, v + a * t / n
    return p, v, acc(v)


def shot_speed(d, up, hood=math.radians(59)):
    k = d * math.tan(hood) - up
    return math.sqrt(386.09 * d * d / (2 * math.cos(hood) ** 2 * max(k, 4))) * 1.05


def add_flights(S, rng, C, hives, shooter, how, n):
    """n balls in the air. shooter: (x, y) of the robot. They must be the scene's first balls"""
    start = len(S.balls)
    ups = []
    for h in hives.values():
        for side, k in (("scoring", 1), ("audience", -1)):
            if k * math.sin(h.tilt) > .3:
                ups.append(h.at([0, k * 21.456, 5.9]))
    aim = ups[rng.integers(len(ups))] if ups else np.array([72, 90, 60.0])
    bot = np.array([*shooter, 11.6])
    d = aim[:2] - bot[:2]
    L = max(np.linalg.norm(d), 20)
    hd = math.atan2(d[1], d[0])
    t = rng.uniform(.03, .75)
    v0 = shot_speed(L, aim[2] - 11.6) * rng.normal(1, .03)
    while len(S.balls) - start < n:
        w = rng.random()
        kd = 0 if rng.random() < .88 else int(rng.integers(1, 3))
        r = R_POLLEN if kd == 0 else R_NECTAR
        kink, v2 = 1e6, (0, 0, 0)
        if how == "tip":        # a CELL empties itself
            h = hives[("red", "blue")[rng.integers(2)]]
            k = -1 if math.sin(h.tilt) > 0 else 1
            p = h.at([rng.uniform(-8.5, 8.5), k * rng.uniform(18, 27), rng.uniform(-.5, 4)])
            v = h.a * k * rng.uniform(20, 70) + rng.normal(0, 14, 3)
            p, v, a = fly(p, v, abs(rng.normal(0, .16)))
        elif w < .74 or how == "burst":
            if len(S.balls) - start and how == "burst":
                t += rng.uniform(.1, .4) if rng.random() < .8 else rng.uniform(.0, .06)
                t = t if t < .95 else rng.uniform(.02, .9)
            else:
                t = rng.uniform(.02, .95)
            b, e = hd + rng.normal(0, .035), math.radians(rng.normal(59, 2.2))
            v = v0 * rng.normal(1, .02) * np.array([math.cos(e) * math.cos(b), math.cos(e) * math.sin(b), math.sin(e)])
            p, v, a = fly(bot, v, t, rng.uniform(-.05, .3))
            if rng.random() < .1:
                kink = rng.uniform(-.03, .05)
                m = unit(rng.normal(size=3))
                v2 = (v - 1.6 * (v @ m) * m) * rng.uniform(.5, .9)
        elif w < .86:           # bounces on the floor
            p = np.array([*rng.uniform(10, 134, 2), 0.0])
            v = np.array([*rng.normal(0, 45, 2), -rng.uniform(40, 190)])
            kink = rng.uniform(-.06, .09)
            a = G
            p[2] = r - v[2] * kink - .5 * a[2] * kink * kink
            v2 = v * [.8, .8, 0] + Z * -(v[2] + a[2] * kink) * rng.uniform(.5, .66)
        elif w < .93:           # off a rib, or thrown
            p = aim + rng.normal(0, [11, 9, 9])
            v, a = rng.normal(0, [70, 80, 80]), G
        else:                   # rolls
            p, v, a = np.array([*rng.uniform(8, 136, 2), r]), np.array([*rng.normal(0, 40, 2), 0]), np.zeros(3)
        if p[2] < r and kink > 1e5:
            p[2] = r + rng.uniform(0, 12)
        if kd == 0 and rng.random() < .16 and len(S.balls) - start < n - 1:      # a second one, touching or nearly
            q = p + unit(rng.normal(size=3)) * rng.uniform(2.82, 4.4)
            S.ball(q, C["pollen"] * rng.uniform(.92, 1.05), rng, 0, v=v + rng.normal(0, 9, 3), spin=rng.normal(0, 40, 3), acc=a)
        ax = np.cross(Z, [*unit([*v[:2], 1e-6])[:2], 0]) * -rng.uniform(20, 160) + rng.normal(0, 12, 3)
        S.ball(p, C[("pollen", "red", "blue")[kd]] * rng.uniform(.92, 1.05), rng, kd, v=v, spin=ax, acc=a, kink=kink, v2=v2)
    S.nfly = len(S.balls)
    S.end(True)
    return aim


def camera(rng, dist=None, hfov=None):
    A = rng.uniform(0, 2 * math.pi)
    D = dist or float(np.clip(np.exp(rng.normal(math.log(135), .38)), 60, 300))
    pos = np.array([72 + D * math.cos(A), 72 + D * math.sin(A), float(np.clip(rng.normal(38, 14), 10, 95))])
    fov = hfov or math.radians(rng.uniform(56, 88))
    slack = math.tan(fov / 2) * D
    tgt = np.array([72, 72, 46]) + [*rng.normal(0, .16 * slack, 2), rng.normal(0, .08 * slack)]
    return aim_camera(pos, tgt, rng.normal(0, .025), dict(fx=960 / math.tan(fov / 2), cx=960 + rng.normal(0, 8), cy=540 + rng.normal(0, 8), k1=float(np.clip(rng.normal(0, .045), -.12, .12)),
                      k2=rng.normal(0, .012), readout=rng.uniform(.008, .032), aperture=(float(rng.choice([0, .03, .05])), D * rng.uniform(.7, 1.6))))


def aim_camera(pos, tgt, roll, cam):
    pos = np.asarray(pos, float)
    f = unit(np.asarray(tgt, float) - pos)
    r = unit(np.cross(f, Z))
    d = np.cross(f, r)
    cam.update(pos=pos, X=r * math.cos(roll) + d * math.sin(roll), Y=d * math.cos(roll) - r * math.sin(roll), Z=f)
    return cam


# ---------------------------------------------------------------- everything together


def room(rng, kind=None, cam=None):
    from isp_gpu import light
    S, C = Scene(), colours(rng)
    u = rng.uniform
    t30 = math.radians(30)
    up = rng.choice([-1, 1], 2)
    if rng.random() < .55:
        up[1] = up[0]
    tilt = {"red": up[0] * t30 + rng.normal(0, .012), "blue": up[1] * t30 + rng.normal(0, .012)}
    rate = {"red": 0.0, "blue": 0.0}
    how = str(rng.choice(["burst", "mixed", "tip"], p=[.45, .42, .13]))
    if how == "tip" or rng.random() < .05:
        k = ("red", "blue")[rng.integers(2)]
        if rng.random() < .7:
            tilt[k] = u(-t30, t30)
            rate[k] = float(rng.choice([-1, 1]) * u(.2, 2.5))
    hives = {k: Hive(k, tilt[k], rate[k], crooked(rng, float(rng.choice([0, .05, .15])))) for k in tilt}
    cam = cam or camera(rng)
    to_cam = math.atan2(cam["pos"][1] - 72, cam["pos"][0] - 72)

    # shots first: a robot 33-72 in from an open CELL
    side = 1 if math.sin(tilt["red"]) > 0 else -1
    a, d = rng.normal(0, .45), u(33, 72)
    shooter = np.clip([72 + math.sin(a) * d + rng.normal(0, 8), 72 + side * (15 + math.cos(a) * d)], 10, 134)
    n = 0 if rng.random() < .04 else int(rng.integers(1, 7)) if how != "tip" else int(rng.integers(3, 9))
    add_flights(S, rng, C, hives, shooter, how, n)

    plastic = (float(np.exp(u(math.log(.01), math.log(.14)))), u(.015, .11))
    for k, h in hives.items():
        heap = {}
        for s, g in (("scoring", 1), ("audience", -1)):
            if g * math.sin(h.tilt) > .15 and rng.random() < .75:
                m = int(rng.integers(0, 10))
                nect = rng.random()
                heap[s] = [0 if rng.random() > (.9 if nect < .2 else .08) else 1 + (k == "blue") for _ in range(m)]
        st = {s: None if rng.random() < .12 else int(rng.choice(STICKERS)) for s in ("scoring", "audience")}
        add_hive(S, rng, h, C, heap, plastic, st)
    add_frame(S, rng, C, rng.random() < .7)
    if rng.random() < .85:
        add_flowers(S, rng, C, 5)
    walls = str(rng.choice(["black", "alu", "wood", "film", "none"], p=[.42, .1, .22, .14, .12]))
    if walls != "none":
        add_walls(S, rng, C, walls, plastic[0])
    add_floor_things(S, rng, C, int(rng.integers(0, 26)))
    add_robot(S, rng, C, shooter, math.atan2(72 - shooter[1], 72 - shooter[0]), rng.random() < .25)
    for _ in range(int(rng.integers(0, 3))):
        add_robot(S, rng, C, rng.uniform(12, 132, 2), u(0, 6.28), rng.random() < .3)

    crowd = rng.random()
    people = 0 if crowd < .2 else int(rng.integers(1, 4)) if crowd < .6 else int(rng.integers(4, 13))
    pos = cam["pos"]
    for i in range(people):
        yellow = rng.random() < .18
        w = rng.random()
        if w < .5:                  # round the field, mostly behind the HIVE as the camera sees it
            q = to_cam + math.pi + rng.normal(0, .8)
            r = u(80, 150)
            at = np.array([72 + r * math.cos(q), 72 + r * math.sin(q)])
            face = q + math.pi + rng.normal(0, .7)
        elif w < .8:
            q = u(0, 2 * math.pi)
            at, face = np.array([72 + u(80, 110) * math.cos(q), 72 + u(80, 110) * math.sin(q)]), q + math.pi + rng.normal(0, 1)
        elif w < .92:               # inside the field
            at, face = rng.uniform(12, 132, 2), u(0, 6.28)
        else:                       # between the lens and the HIVE
            f = u(.3, .75)
            at = pos[:2] * (1 - f) + 72 * f + rng.normal(0, 18, 2)
            face = to_cam + rng.normal(0, 2)
        gap = np.linalg.norm(at - pos[:2])
        if gap < 38 or (np.abs(at - 72) < [30, 26]).all():
            continue
        mv = (*(rng.normal(0, 25, 2)), rng.normal(0, 3), 0.0) if rng.random() < .15 else None
        def holds(p):
            if rng.random() < .5:
                S.ball(p, C["pollen"], rng)
            else:
                S.caps(p, p + rng.normal(0, 4, 3), u(.6, 2.2), srgb([u(.85, 1), u(.65, .88), .1]))
                S.alike.append((p, 2))
        add_person(S, rng, C, at, face, yellow, u(.3, 1) if rng.random() < .12 else 0.0, holds if rng.random() < .12 else None, mv, rng.random() < .1)
    add_junk(S, rng, C, cam, int(rng.integers(1, 14)))
    if rng.random() < .3:
        q = to_cam + math.pi + rng.normal(0, .6)
        add_screen(S, rng, (72 + 130 * math.cos(q), 72 + 130 * math.sin(q)), q + math.pi)
    if rng.random() < .06:
        add_net(S, rng, cam)
    look, lt = light(rng, S, cam, kind)
    if "passer" in lt:          # he covers the lamp more or less, so the CELL's sheets flicker
        at, d, sp = lt["passer"]
        way = rng.choice([-1, 1])
        add_person(S, rng, C, at + d * rng.normal(0, 14), math.atan2(d[1], d[0]), False, 0.0, None, (*(d * sp * way), 0.0, 0.0))
        S.flicker = [g[:2] for g in S.groups if any(g[2] <= i < g[2] + g[3] and p[3] == 2 for i, p in enumerate(S.prims))]
    return S, cam, look, lt


def ball_rows(S, cam, exposure, t0, first=None):
    """every ball: centre at its row's mid exposure, streak half vector, radius, depth (full frame px)"""
    n = len(S.balls) if first is None else first
    if not n:
        return np.zeros((0, 6))
    out = np.zeros((n, 6))
    for j in range(n):
        def at(frac):
            t = t0 + cam["readout"] / 2 + exposure * frac
            q = None
            for _ in range(5 if j < S.nfly or any(S.ball_move[j]) or "turn" in cam else 1):
                q = project(S.at(j, t), cam, t - t0)[0]
                t = t0 + cam["readout"] * min(max(q[1] / 1080, 0), 1) + exposure * frac
            return q
        m = at(.5)
        if j < S.nfly or any(S.ball_move[j]) or "turn" in cam:
            a, b = at(0.0), at(1.0)
            h = (b[:2] - a[:2]) / 2
        else:
            h = (0, 0)
        out[j] = [m[0], m[1], *h, S.balls[j][3] / max(m[2], 1e-3) * cam["fx"], m[2]]
    return out


def corners(S, cam):
    """(8 ribs, 5 corners, outer / inner, xyz-depth) in px, ribs: red scoring opening, back, audience opening, back, blue the same"""
    p = np.concatenate([rib_corners(S.hives[k]) for k in ("red", "blue")])
    return project(p.reshape(-1, 3), cam).reshape(8, 5, 2, 3)


def points44(S, cam):
    """the corners net's 44 points (geom.corners44 order) as this room really has them: x, y, depth in px"""
    p = [rib_corners(S.hives[k])[:, :, 0].reshape(-1, 3) for k in ("red", "blue")]
    return project(np.concatenate(p + [FEET]), cam)


def paint44(S):
    """for each of the 44 a place on its paint that must be seen for the corner to count as seen, and its number in the id picture"""
    o, i_ = (np.array(J["rims"]["opening"][k + "_line"]) for k in ("outer", "inner"))
    mid = ((o + i_) / 2)[[31, 3, 10, 17, 24]]          # middles of the five arcs: bottom left, bottom right, shoulder right, peak, shoulder left
    out, ids = [], []
    for c, k in enumerate(("red", "blue")):
        h = S.hives[k]
        for r in range(4):
            q = np.insert(mid, 1, RIB_A[r % 2] * (1 if r < 2 else -1), 1) @ h.build[r][:, :3].T + h.build[r][:, 3]
            out.append(h.at(q))
            ids += [c * 4 + r + 1] * 5
    ft = FEET + (FEET[[1, 0, 3, 2]] - FEET) * .025 + [0, 0, 1.1]
    near = [int(np.argmin([abs(l["line"][0][0] - f[0]) for l in J["foot_bars"]])) for f in FEET]
    return np.concatenate(out + [ft]), np.array(ids + [9 + n for n in near])


def shapes(E):
    E.shapes(holes=J["ball"]["holes"], holes2=J["ball"]["holes"], ribIn=outline_planes("inner"), ribOut=outline_planes("outer"))
