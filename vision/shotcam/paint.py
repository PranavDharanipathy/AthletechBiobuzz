"""Puts virtual balls into real frames: right streak, this room's light and noise, the camera's own JPEG (vision/notes/DESIGN.md 6, light test).
It can't prove that a painted ball looks like a real one; it measures whether this light, noise and background hide a yellow ball."""
from dataclasses import dataclass, replace

import cv2
import numpy as np

POLLEN = np.array([.78, .55, .05], 'f4')  # linear RGB of the ball under white light, white paper = .85
WHITE = .85
LUM = np.array([.299, .587, .114], 'f4')
SHOW = 2.2
VEIL = .11  # share of the picture's light that lies over everything: below it the lens is clean
FLOODED = .35
BURNT = .002  # of the picture white in every colour: a lamp or a window can be seen
CLEAR = .85  # the CELL's plastic lets this much through


def to_linear(v):
    return np.clip(np.asarray(v, 'f4') / 255, 0, 1) ** SHOW


def to_shown(v):
    return 255 * np.clip(v, 0, 1) ** (1 / SHOW)


def rgb_of(Y, C):
    """Y [h, w], C [2, h/2, w/2] -> RGB float"""
    c = [cv2.resize(p.astype('f4'), (Y.shape[1], Y.shape[0]), interpolation=cv2.INTER_LINEAR) - 128 for p in C]
    y = Y.astype('f4')
    return np.stack([y + 1.402 * c[1], y - .344136 * c[0] - .714136 * c[1], y + 1.772 * c[0]], -1)


def quality(jpeg):
    """the IJG quality of a JPEG's own luma table; 85 when there is none"""
    b = bytes(jpeg[:4096])
    i = b.find(b'\xff\xdb')
    if i < 0 or b[i + 4] >> 4 or len(b) < i + 69:
        return 85
    s = 100 * np.frombuffer(b[i + 5:i + 69], 'u1').mean() / 57.625  # mean of the standard table
    return int(np.clip(round((200 - s) / 2 if s <= 100 else 5000 / s), 30, 98))


def before_jpeg(sd, q):
    """how much noise has to go in for sd to be left after a JPEG of this quality"""
    s, left, rng = np.array([.3, .6, 1, 1.5, 2, 3, 4, 6, 9, 14.]), [], np.random.default_rng(0)
    g = rng.normal(size=(128, 128))
    for v in s:
        p = np.repeat(np.clip(118.4 + v * g, 0, 255)[..., None], 3, 2).astype('u1')
        left.append(cv2.imdecode(cv2.imencode('.jpg', p, [cv2.IMWRITE_JPEG_QUALITY, q])[1], cv2.IMREAD_GRAYSCALE).astype('f4').std())
    left = np.maximum.accumulate(left) + 1e-6 * np.arange(len(s))
    return np.interp(sd, left, s)


@dataclass
class Room:
    """what the still frames say about the light and the camera"""
    white: np.ndarray  # linear RGB of white paper near the HIVE
    noise: tuple  # variance of Y = a + b Y, before the JPEG ate its share
    chroma: float  # sd of Cb, Cr
    quality: int
    veil: object = None  # stray light over everything [135, 240, 3] linear, None = a clean lens


def veil(Y, C):
    """stray light in the lens [135, 240, 3] linear: it lies over everything, a ball in the air too. A blurred copy of the whole picture, as strong as the darkest things near the light allow:
    a white wall is bright as well, but there is always something dark before it -> the light, its share of the picture's (0.0 - .02 in a clean lens)"""
    small = to_linear(rgb_of(cv2.resize(Y, (480, 270), interpolation=cv2.INTER_AREA), np.stack([cv2.resize(c, (240, 135), interpolation=cv2.INTER_AREA) for c in C])).astype('f4')).astype('f4')
    if (small.min(-1) > .95).mean() < BURNT:  # no light shines into the lens. An evenly grey room has nothing dark either
        return np.zeros((135, 240, 3), 'f4'), 0.
    dark = cv2.erode(cv2.GaussianBlur(small.min(-1), (0, 0), 1.), np.ones((25, 25), 'u1'))[::2, ::2]
    half, best = cv2.resize(small, (240, 135), interpolation=cv2.INTER_AREA), (0., None, 0.)
    for sd in (10, 22, 45, 90):
        b = cv2.GaussianBlur(half, (0, 0), sd, borderType=cv2.BORDER_REPLICATE)
        k = float(np.quantile(dark / (b.min(-1) + 1e-3), .04))
        v = float(np.minimum(k * b.min(-1), dark).mean())
        if v > best[0]:
            best = v, k * b, k
    if best[2] > FLOODED:  # nothing is dark any more near the light: all that is bright there is stray light
        near = cv2.dilate(cv2.erode(small.min(-1), np.ones((11, 11), 'u1')), np.ones((11, 11), 'u1'))[::2, ::2]
        best = 0., np.maximum(best[1], near[..., None]), best[2]
    return best[1] if best[1] is not None else np.zeros((135, 240, 3), 'f4'), best[2]


def room(frames, planes, box):
    """frames: a few still ones, planes: their (Y, C), a list or a function of the number, box: where the HIVE is"""
    x, y, w, h = (int(v) // 2 * 2 for v in box)
    get, n = planes if callable(planes) else planes.__getitem__, len(frames)
    a, d, dc, old = [], [], [], None
    for i in range(n):
        Y, C = get(i)
        c = Y[y:y + h, x:x + w], C[:, y // 2:(y + h) // 2, x // 2:(x + w) // 2]
        if i == n // 2:
            rgb, (over, share) = rgb_of(*c), veil(Y, C)
        c = c[0].ravel()[::7].astype('f4'), c[1].astype('f4')
        if old is not None:
            a.append(old[0]), d.append(old[0] - c[0]), dc.append((old[1] - c[1]).ravel()[::3])
        old = c
    a, d, dc = np.concatenate(a), np.concatenate(d), np.concatenate(dc)
    lum, spread = rgb @ LUM, rgb.max(-1) - rgb.min(-1)
    # white plates: bright, and of the least coloured of the bright ones (warm light colours white too)
    hi = lum >= np.quantile(lum, .97)
    pale = spread[hi] <= np.quantile(spread[hi], .5)
    white = np.median(to_linear(rgb[hi][pale]), 0)
    ok = np.abs(d) < 6 * max(1., 1.4826 * np.median(np.abs(d)))  # people move
    bins, var, mid, q = np.digitize(a, np.arange(30, 240, 30)), [], [], quality(frames[0].jpeg)
    for i in range(8):
        k = ok & (bins == i)
        if k.sum() > 500:
            var.append(before_jpeg(d[k].std() / 2 ** .5, q) ** 2), mid.append(a[k].mean())
    f = np.polyfit(mid, var, 1) if len(var) > 1 else (0., var[0] if var else 1.)
    return Room(white, (float(f[1]), float(f[0])), float(1.4826 * np.median(np.abs(dc)) + .15) / 2 ** .5, q, over if share > VEIL else None)


def ball_look(rng, n=48):
    """a lit ball with holes: RGB of its paint [n, n, 3], cover [n, n]"""
    y, x = np.mgrid[-1:1:n * 1j, -1:1:n * 1j].astype('f4')
    r2 = x * x + y * y
    cover = np.clip((1 - np.sqrt(r2)) * n / 2 + .5, 0, 1)
    a = rng.uniform(-.7, .7)
    lit = .5 + .5 * np.clip(np.sqrt(np.clip(1 - r2, 0, 1)) * .7 - y * .6 + x * a * .5 + .1, 0, 1)
    c = POLLEN * lit[..., None]
    for _ in range(9):
        t, p = rng.uniform(0, 6.28), np.sqrt(rng.uniform(0, .8))
        c = np.where((((x - p * np.cos(t)) ** 2 + (y - p * np.sin(t)) ** 2) < .15 ** 2 * (1 - .6 * p * p))[..., None], c * .4, c)
    return c.astype('f4'), cover.astype('f4')


def streak(look, xy, rad, x0, y0, w, h):
    """the ball at every moment of the exposure, averaged -> light [h, w, 3] (already times its cover), cover [h, w]"""
    c, a = look
    n = a.shape[0]
    col, cov = np.zeros((h, w, 3), 'f4'), np.zeros((h, w), 'f4')
    src = np.dstack([c * a[..., None], a])
    spin = np.linspace(0, 40, len(xy))
    k = rad * 2 / n
    # shrinking by more than 2 needs a smaller picture first
    while k < .5:
        src, n, k = cv2.resize(src, (n // 2, n // 2), interpolation=cv2.INTER_AREA), n // 2, rad * 2 / (n // 2)
    for (x, y), s in zip(xy, spin):
        M = cv2.getRotationMatrix2D(((n - 1) / 2, (n - 1) / 2), float(s), float(k))
        M[:, 2] += [x - x0 - .5 - (n - 1) / 2, y - y0 - .5 - (n - 1) / 2]
        p = cv2.warpAffine(src, M, (w, h), flags=cv2.INTER_LINEAR)
        col += p[..., :3]
        cov += p[..., 3]
    return col / len(xy), cov / len(xy)


def on_top(lin, x0, y0, spots, behind, lens=False):
    """the light that lies over a ball here [h, w, 3]: a mirrored lamp on the plastic before it, stray light in the lens. In the marked spots only, what is brighter than round them.
    A ball before a bright window hides it: nothing on top. lens: the light is in the lens, so before every ball"""
    h, w = lin.shape[:2]
    top = np.zeros_like(lin)
    for a, b, c, d, how in spots:
        if not behind and how >= .75 and not lens:
            continue
        i, j = slice(int(max(0, b - y0)), int(max(0, min(h, d - y0)))), slice(int(max(0, a - x0)), int(max(0, min(w, c - x0))))
        if i.start < i.stop and j.start < j.stop:
            base = np.quantile(lin.reshape(-1, 3), .2, 0)
            top[i, j] = np.maximum(top[i, j], lin[i, j] - base)
    return top


def paint(Y, C, balls, room, rng, blur=.7, spots=()):
    """balls: [(look, xy [n, 2] positions during the exposure, radius px, light, behind the plastic)] into the planes, in place"""
    H, W = Y.shape
    for look, xy, rad, light, behind in balls:
        m = rad + 4
        x0, y0 = int(max(0, xy[:, 0].min() - m)) // 2 * 2, int(max(0, xy[:, 1].min() - m)) // 2 * 2
        x1, y1 = int(min(W, xy[:, 0].max() + m + 2)) // 2 * 2, int(min(H, xy[:, 1].max() + m + 2)) // 2 * 2
        if x1 - x0 < 4 or y1 - y0 < 4:
            continue
        col, cov = streak(look, xy, rad, x0, y0, x1 - x0, y1 - y0)
        col, cov = cv2.GaussianBlur(col, (0, 0), blur), cv2.GaussianBlur(cov, (0, 0), blur)
        cy, cx = slice(y0 // 2, y1 // 2), slice(x0 // 2, x1 // 2)
        old = rgb_of(Y[y0:y1, x0:x1], C[:, cy, cx])
        lin, ball = to_linear(old), col * (room.white / WHITE * light)
        if behind:
            ball = ball * CLEAR
        top = on_top(lin, x0, y0, spots, behind, room.veil is not None) if len(spots) else 0.
        if room.veil is not None:
            i, j = np.clip((y0 + np.arange(lin.shape[0])) // 8, 0, 134), np.clip((x0 + np.arange(lin.shape[1])) // 8, 0, 239)
            top = np.maximum(top, room.veil[i][:, j])
        ball = ball + top * cov[..., None]
        new = to_shown(lin * (1 - cov[..., None]) + ball)
        y = new @ LUM
        cb, cr = 128 + (new[..., 2] - y) / 1.772, 128 + (new[..., 0] - y) / 1.402
        # the picture under the ball brought its noise along; the covered part gets new noise of its own brightness
        a, b = room.noise
        y = y + np.sqrt(np.maximum(.05, a + b * y)) * np.sqrt(np.clip(1 - (1 - cov) ** 2, 0, 1)) * rng.normal(size=y.shape)
        seen = cov > .004
        Y[y0:y1, x0:x1] = np.where(seen, np.clip(y, 0, 255) + .5, Y[y0:y1, x0:x1])
        half = lambda p: cv2.resize(p.astype('f4'), ((x1 - x0) // 2, (y1 - y0) // 2), interpolation=cv2.INTER_AREA)
        c2, s2 = half(cov), half(cov) > .004
        for i, p in enumerate((cb, cr)):
            v = half(p) + room.chroma * np.sqrt(np.clip(1 - (1 - c2) ** 2, 0, 1)) * rng.normal(size=c2.shape)
            C[i][cy, cx] = np.where(s2, np.clip(v, 0, 255) + .5, C[i][cy, cx])


def encode(Y, C, q):
    c = [cv2.resize(p, (Y.shape[1], Y.shape[0]), interpolation=cv2.INTER_LINEAR) for p in C]
    bgr = cv2.cvtColor(cv2.merge([Y, c[1], c[0]]), cv2.COLOR_YCrCb2BGR)
    return cv2.imencode('.jpg', bgr, [cv2.IMWRITE_JPEG_QUALITY, q])[1].tobytes()


DT = .004


def flown(b, end):
    """a flight b[9] as a path until end s after its launch"""
    from .flight import points
    t = np.arange(0, end + DT, DT)
    return dict(t0=float(b[8]), t=t, X=points(b, t), inside=np.zeros(len(t), bool))


def settle(path, op, seconds=1.2, bounce=.35):
    """the path goes on inside the CELL: against its five walls and its back, down to the bottom, until it lies"""
    from .geom import BALL_R, FIELD
    M = np.stack([op.U, op.H, op.N])
    c, v = M @ (path['X'][-1] - op.bottom), M @ (path['X'][-1] - path['X'][-2]) / DT
    g = M @ np.array([0, 0, -386.09])
    e = np.roll(op.poly, -1, 0) - op.poly
    m = np.stack([-e[:, 1], e[:, 0]], -1) / np.linalg.norm(e, axis=1)[:, None]
    m = np.concatenate([np.column_stack([m, np.zeros(5)]), [[0, 0, -1.]]])
    off = np.concatenate([(m[:5, :2] * op.poly).sum(1), [-FIELD['depth']]]) + BALL_R
    X, lies = [], False
    for _ in range(int(seconds / DT)):
        if not lies:
            v = v + g * DT
            c = c + v * DT
            for i in np.flatnonzero(m @ c < off):
                c = c + (off[i] - m[i] @ c) * m[i]
                vn = v @ m[i]
                if vn < 0:
                    v = v - (1 + (bounce if vn < -25 else 0)) * vn * m[i]
                    v = v - .12 * (v - (v @ m[i]) * m[i])
            lies = np.linalg.norm(v) < 4 and (m @ c < off + .1).any()
        X.append(op.bottom + c @ M)
    n = len(X)
    return dict(t0=path['t0'], t=np.concatenate([path['t'], path['t'][-1] + DT * np.arange(1, n + 1)]), X=np.concatenate([path['X'], X]), inside=np.concatenate([path['inside'], np.ones(n, bool)]))


def exposed(path, pose, stamp, exposure, n=9):
    """where the ball is during the exposure of its row in the frame stamped stamp -> [n, 2] or None, radius px, in the CELL"""
    from . import geom
    t = stamp + np.linspace(-.5, .5, n) * exposure - path['t0'] + .5 * pose.cal.row_s
    for _ in range(3):
        X = np.stack([np.interp(t, path['t'], path['X'][:, i]) for i in range(3)], -1)
        xy, z = geom.project(pose, X)
        if not np.isfinite(xy).all():
            return None, 0., False
        t = stamp + np.linspace(-.5, .5, n) * exposure - path['t0'] + np.clip(xy[:, 1], -200, 1300) / 1080 * pose.cal.row_s
    if t[0] <= 0 or t[-1] > path['t'][-1]:
        return None, 0., False
    return xy, float(pose.cal.f * geom.BALL_R / z[n // 2]), bool(np.interp(t[n // 2], path['t'], path['inside']) > .5)


def with_balls(frames, planes, stamps, flights, pose, rm, rng, exposure=1 / 128, until=None, spots=(), workers=3, pool=None):
    """frames i as if they had been taken at stamps, with flights in them -> [Frame]. flights: b[9], gone after until (s after the launch), or paths of flown() / settle().
    planes: their (Y, C), None = decoded here, one picture at a time. pool: paint there and don't wait"""
    from concurrent.futures import ThreadPoolExecutor
    from .net import planes as decode
    paths = [p if isinstance(p, dict) else flown(p, until[j] if until is not None else 1.) for j, p in enumerate(flights)]
    looks = [ball_look(rng) for _ in paths]
    light = [float(rng.uniform(.5, 1.05)) for _ in paths]  # a lamp shines better on the HIVE than on the way to it
    seeds = rng.integers(1 << 31, size=len(stamps))  # one a picture: the same result whoever paints it

    def one(i):
        t, put = float(stamps[i]), []
        for j, p in enumerate(paths):
            if not 0 < t + .02 - p['t0'] < p['t'][-1] + .02:
                continue
            xy, r, behind = exposed(p, pose, t, exposure)
            if xy is None or xy[:, 0].max() < -r or xy[:, 1].max() < -r or xy[:, 0].min() > 1920 + r or xy[:, 1].min() > 1080 + r:
                continue
            put.append((looks[j], xy, r, light[j], behind))
        jpeg = frames[i].jpeg
        if put:
            Y, C = decode(jpeg) if planes is None else (planes[i][0].copy(), planes[i][1].copy())
            C = C.copy()
            paint(Y, C, put, rm, np.random.default_rng(int(seeds[i])), spots=spots)
            jpeg = encode(Y, C, rm.quality)
        return replace(frames[i], n=i, t=t, t_arrive=t, jpeg=jpeg, copy=False)

    if pool is not None:
        return Later([pool.submit(one, i) for i in range(len(stamps))])
    with ThreadPoolExecutor(workers) as ex:
        return list(ex.map(one, range(len(stamps))))


class Later:
    """pictures that are still being painted: the net takes the first ones while the last are on their way"""

    def __init__(self, jobs):
        self.jobs = jobs

    def __len__(self):
        return len(self.jobs)

    def __getitem__(self, i):
        return self.jobs[i].result()

    def __iter__(self):
        return (j.result() for j in self.jobs)
