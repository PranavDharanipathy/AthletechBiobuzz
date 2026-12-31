"""Where the laptop is, from the HIVE's painted ribs alone (vision/notes/DESIGN.md 5).
solve() from corners, clicks or nothing; refine() from the last pose; Pose.ok only when every check holds."""
import ctypes
import threading
import zlib
from concurrent.futures import ThreadPoolExecutor
from dataclasses import dataclass, replace
from itertools import permutations

import cv2
import numpy as np

from . import geom
from .kernel.load import load
from .types import Cal, H, Pose, W

STATES = [{'red': a, 'blue': b} for a in (30.0, -30.0) for b in (30.0, -30.0)]
RIB_DEPTH = 1.0  # in of colour along the arm: band + tongue. The garage photos want 1.0, not the band's 0.56
TILT_SD = np.radians(1.5)


def bgr(img):
    """a picture as the kernel wants it, from BGR, JPEG bytes or a Frame"""
    img = getattr(img, 'jpeg', img)
    if isinstance(img, (bytes, bytearray, memoryview)):
        img = cv2.imdecode(np.frombuffer(img, np.uint8), cv2.IMREAD_COLOR)
        if img is None:
            raise ValueError('not a JPEG')
    return np.ascontiguousarray(img)


# ---------------------------------------------------------------- kernel

_dll, _once = None, threading.Lock()


def _lib(path=None):
    global _dll
    if _dll is None:
        with _once:  # several threads fit at once: nobody may see the library before its argument types are set
            if _dll is None:
                k = load('rim', abi=9) if path is None else ctypes.CDLL(str(path))
                D, I, i, d = np.ctypeslib.ndpointer(np.float64, flags='C'), np.ctypeslib.ndpointer(np.int32, flags='C'), ctypes.c_int, ctypes.c_double
                k.rim_refine.argtypes = [i, ctypes.POINTER(ctypes.c_void_p), D, i, i, i, D, D, I, I, D, i, ctypes.c_void_p, D, i, D, D, D, D, D]
                k.rim_look.argtypes = [ctypes.c_void_p, D, i, i, i, D, D, I, I, D, d, d, d, D, D]
                k.rim_search.argtypes = [ctypes.c_void_p, i, i, i, i, np.ctypeslib.ndpointer(np.int16, flags='C'), np.ctypeslib.ndpointer(np.uint8, flags='C'), ctypes.c_void_p, d, np.ctypeslib.ndpointer(np.float32, flags='C')]
                _dll = k
    return _dll


# ---------------------------------------------------------------- the ribs as samples

def _make_ribs(step=0.9):
    X, D, tag = [], [], []
    for c in range(2):
        for e in range(2):
            for r in range(2):
                g = geom.FIELD['rims'][geom.RIMS[r]]
                s, back = (1, -1)[e], (-1, 1)[r]
                i, o = np.array(g['inner_line']), np.array(g['outer_line'])
                k2 = np.roll(np.arange(len(i)), -1)
                for k in np.flatnonzero(np.linalg.norm(i - i[k2], axis=1) > 2):
                    L = np.linalg.norm(o[k2[k]] - o[k])
                    side = 0 if abs(i[k, 1] - i[k2[k], 1]) < .01 else 1 if abs(i[k, 0] - i[k2[k], 0]) < .01 else 2
                    for q in np.arange(step / 2, L, step) / L:
                        a, b = i[k] + (i[k2[k]] - i[k]) * q, o[k] + (o[k2[k]] - o[k]) * q
                        if side == 0 and abs(a[0]) < 3.3:  # the tube's bracket hangs there
                            continue
                        X.append([[p[0], s * (g['a'] + back * d), p[1]] for p in (a, b) for d in (0, RIB_DEPTH)])
                        D.append([o[k2[k]][0] - o[k][0], 0, o[k2[k]][1] - o[k][1]])
                        tag.append((c, e, r, side))
    return np.array(X, float), np.array(D, float), np.array(tag, np.int32)


_X, _D, TAG = _make_ribs()
_COL = np.ascontiguousarray(TAG[:, 0])
RIB = np.ascontiguousarray(TAG[:, 0] * 4 + TAG[:, 1] * 2 + TAG[:, 2]).astype(np.int32)  # 0..7
N = len(_X)


def _ribs(tilt):
    X, D = np.empty_like(_X), np.empty_like(_D)
    for k, c in enumerate(geom.COLORS):
        m = _COL == k
        X[m] = geom.to_field(c, _X[m], tilt[c])
        D[m] = geom.to_field(c, _D[m], tilt[c]) - geom.to_field(c, np.zeros(3), tilt[c])
    return X, D


# ---------------------------------------------------------------- one fit

@dataclass
class Fit:
    R: np.ndarray
    t: np.ndarray
    f: float
    k1: float
    tilt: dict
    H: np.ndarray  # 10x10: rotation, t, ln f, k1, tilts
    rec: np.ndarray  # [pictures, samples, 3]: offset px (nan = not asked), clearness (-1 = two ribs in one line), half width
    rms: float
    support: float
    ribs: np.ndarray  # share of each rib found
    color: np.ndarray  # the same for red, blue
    inside: float  # share of the samples inside the picture
    pins: object = None  # the clicks and legs that held it

    @property
    def camera(self):
        return -self.R.T @ self.t


def _score(rec):
    off, con = rec[..., 0], rec[..., 1]
    asked = np.isfinite(off)
    room = np.maximum(2, .35 * rec[..., 2])  # px: wide ribs are near ones, and no HIVE is built that exactly
    good = asked & (con > 0) & (np.abs(np.where(asked, off, 99)) < room)
    n = np.bincount(np.tile(RIB, len(rec)), asked.ravel(), 8)
    g = np.bincount(np.tile(RIB, len(rec)), good.ravel(), 8)
    rms = float(np.sqrt(np.mean((off[good] * 2 / room[good]) ** 2))) if good.any() else 99.0
    return rms, float(g.sum() / max(n.sum(), 1)), g / np.maximum(n, 1), g.reshape(2, 4).sum(1) / np.maximum(n.reshape(2, 4).sum(1), 1), float((asked | (con < 0)).mean())


def _fit(imgs, gains, R, t, f, k1, tilt, cal, radii=(24, 12, 6, 5), use=None, tilt_sd=3 * TILT_SD, weight=9.0, pins=None):
    L = _lib()
    if isinstance(pins, tuple):  # clicks: one CELL's corners, then feet
        c, q, uv, sd, floor = pins
        w, k = len(imgs) * (COV_PX / sd) ** 2, geom.COLORS.index(c)
        pins = [[*X, *u, w, k, 0, 0] for X, u in zip(geom.to_field(c, q, 30.0 if tilt[c] > 0 else -30.0), uv)] + [[*X, *u, w, -1, 0, 0] for X, u in floor]
    pins = np.ascontiguousarray(pins, float) if pins is not None and len(pins) else None
    rest = {c: 30.0 if tilt[c] > 0 else -30.0 for c in tilt}
    X, D = _ribs(rest)
    h, w = imgs[0].shape[:2]
    p = np.concatenate([np.ravel(R), t, [np.log(f), k1], [np.radians(tilt[c] - rest[c]) for c in geom.COLORS]])
    rec, Hm, out = np.zeros((len(imgs), N, 3)), np.zeros((10, 10)), np.zeros(4)
    ptr = (ctypes.c_void_p * len(imgs))(*[i.ctypes.data for i in imgs])
    prior = np.array([np.log(cal.f), max(cal.f_sd / cal.f, .002), cal.k1, max(cal.k1_sd, .001), tilt_sd, weight, geom.PIVOT_Y, geom.PIVOT_Z])
    bad = L.rim_refine(len(imgs), ptr, np.ascontiguousarray(gains, float), w, h, N, X, D, _COL, RIB, np.ones(N) if use is None else use.astype(float), 0 if pins is None else len(pins), None if pins is None else pins.ctypes.data, p, len(radii), np.array(radii, float), prior, rec, Hm, out)
    if bad == 2:
        raise MemoryError('the rib fit got no memory')
    if bad or not np.isfinite(p).all():
        return None
    q = p[:9].reshape(3, 3)
    u, _, v = np.linalg.svd(q)
    return Fit(u @ v, p[9:12].copy(), float(np.exp(p[12])), float(p[13]), {c: rest[c] + float(np.degrees(p[14 + i])) for i, c in enumerate(geom.COLORS)}, Hm, rec, *_score(rec), pins)


def _look(img, gains, R, t, f, k1, tilt, radius=5.0):
    """rec [samples, 3], geo [samples, 5] with everything fixed"""
    X, D = _ribs(tilt)
    p = np.concatenate([np.ravel(R), t, [np.log(f), k1, 0, 0]])
    rec, geo = np.zeros((N, 3)), np.zeros((N, 5))
    if _lib().rim_look(img.ctypes.data, np.ascontiguousarray(gains, float), img.shape[1], img.shape[0], N, X, D, _COL, RIB, p, geom.PIVOT_Y, geom.PIVOT_Z, float(radius), rec, geo):
        raise MemoryError('the rib fit got no memory')
    return rec, geo


# ---------------------------------------------------------------- corners -> starts

def _sane(R, t, f, slack=1.0):
    """a laptop near a field: where it stands and how it is held. '' = fine"""
    C = -R.T @ t
    d = float(np.linalg.norm(C - [72, 72, 45]))
    roll = float(np.degrees(np.arcsin(np.clip(abs(R[0, 2]), 0, 1))))
    if not 60 - 15 * slack <= d <= 300 + 60 * slack:
        return 'the camera would be %.0f in from the HIVE' % d
    if not 10 - 6 * slack <= C[2] <= 95 + 15 * slack:
        return 'the camera would be %.0f in up' % C[2]
    if roll > 15 + 5 * slack or R[1, 2] > 0:
        return 'the camera would be tipped by %.0f deg' % roll
    return ''


def _reproject(p, X, uv, w, cal, c0):
    f = np.exp(p[6])
    Y = X @ cv2.Rodrigues(p[:3])[0].T + p[3:6]
    z = np.maximum(Y[:, 2], 1)
    a = Y[:, :2] / z[:, None]
    e = (a * f * (1 + p[7] * (a * a).sum(1, keepdims=True)) + c0 - uv) * w[:, None]
    return np.concatenate([e.ravel(), [(p[6] - np.log(cal.f)) / (cal.f_sd / cal.f), (p[7] - cal.k1) / cal.k1_sd]])


def _lsq(X, uv, w, R, t, f, cal, c0, soft=4.0, rounds=12):
    """Levenberg on pose, ln f, k1; Cauchy on the points"""
    p = np.concatenate([cv2.Rodrigues(R)[0].ravel(), t, [np.log(f), cal.k1]])
    lam, n = 1e-3, 2 * len(X)

    def cost(e):
        return float((soft * soft * np.log1p((e[:n] / soft) ** 2)).sum() + (e[n:] ** 2).sum())

    e = _reproject(p, X, uv, w, cal, c0)
    c = cost(e)
    for _ in range(rounds):
        J = np.empty((len(e), 8))
        for k in range(8):
            q, h = p.copy(), (1e-6, 1e-6, 1e-6, 1e-4, 1e-4, 1e-4, 1e-6, 1e-6)[k]
            q[k] += h
            J[:, k] = (_reproject(q, X, uv, w, cal, c0) - e) / h
        s = np.ones(len(e))
        s[:n] = 1 / (1 + (e[:n] / soft) ** 2)
        A, g = (J * s[:, None]).T @ J, J.T @ (s * e)
        for _ in range(6):
            q = p - np.linalg.solve(A + lam * np.diag(np.diag(A) + 1e-9), g)
            e2 = _reproject(q, X, uv, w, cal, c0)
            c2 = cost(e2)
            if c2 < c:
                break
            lam *= 6
        else:
            break
        done, p, e, c, lam = c - c2 < 1e-4 * c, q, e2, c2, max(lam / 6, 1e-9)
        if done:
            break
    return cv2.Rodrigues(p[:3])[0], p[3:6], float(np.exp(p[6])), float(p[7]), np.linalg.norm(e[:n].reshape(-1, 2) / np.maximum(w, 1e-9)[:, None], axis=1), c


def _focals(cal):
    lo, hi = cal.f * np.exp(-2.2 * cal.f_sd / cal.f), cal.f * np.exp(2.2 * cal.f_sd / cal.f)
    return np.geomspace(lo, hi, max(1, int(np.ceil(np.log(hi / lo) / .07))))


def _pnp(X, uv, f, c0, ransac_px=0.0):
    K = np.array([[f, 0, c0[0]], [0, f, c0[1]], [0, 0, 1.0]])
    try:
        if ransac_px:
            ok, r, t, inl = cv2.solvePnPRansac(X, uv, K, None, iterationsCount=80, reprojectionError=ransac_px, flags=cv2.SOLVEPNP_SQPNP)
            return [(cv2.Rodrigues(r)[0], t.ravel())] if ok else []
        n, r, t, _ = cv2.solvePnPGeneric(X, uv, K, None, flags=cv2.SOLVEPNP_IPPE if len(X) == 4 else cv2.SOLVEPNP_SQPNP)
    except cv2.error:
        return []
    return [(cv2.Rodrigues(a)[0], b.ravel()) for a, b in zip(r, t)]


def from_corners(corners, cal, size=(W, H), px=6.0):
    """the net's 44 named corners -> per tip state the best start (inliers, rims, px, state, R, t, f, k1)"""
    corners = np.asarray(corners, float)
    c0, out = np.array(size) / 2.0, []
    seen = corners[:40, 2] > .3
    rim = np.repeat(np.arange(8), 5)
    if seen.sum() < 6:
        return out
    for st in STATES:
        X = geom.corners44(st)[:40]
        best = None
        for f in _focals(cal):
            for R, t in _pnp(X[seen], corners[:40][seen, :2], f, c0, 2.5 * px):
                if _sane(R, t, f, 2):
                    continue
                R, t, g, k1, e, c = _lsq(X[seen], corners[:40][seen, :2], corners[:40][seen, 2] / 2, R, t, f, cal, c0)
                ok = e < px
                s = (int(ok.sum()), len(set(rim[seen][ok])), float(np.sqrt(np.mean(e[ok] ** 2))) if ok.any() else 99.0, st, R, t, g, k1)
                if best is None or s[0] - s[2] / 10 > best[0] - best[2] / 10:
                    best = s
        if best:
            out.append(best)
    return sorted(out, key=lambda s: s[2] / 10 - s[0])


# ---------------------------------------------------------------- the witness: legs and foot bars, never fitted

def _bars():
    """2 foot bars, 4 legs: (4 long edges as [4,3] at the start, the same at the end), which feet they carry at start and end"""
    out = []
    for k, b in enumerate(geom.FIELD['foot_bars'] + geom.FIELD['legs']):
        a, e = np.array(b['line'], float)
        z = (e - a) / np.linalg.norm(e - a)
        x = np.array([1.0, 0, 0]) - z[0] * z
        x /= np.linalg.norm(x)
        y = np.cross(z, x)
        w, d = np.array(b['size']) / 2
        off = np.array([[i * w * x + j * d * y] for i in (-1, 1) for j in (-1, 1)])[:, 0]
        ends = [int(np.argmin(np.linalg.norm(geom.feet()[:, :2] - p[:2], axis=1))) for p in (a, e)] if k < 2 else [int(np.argmin(np.linalg.norm(geom.feet()[:, :2] - a[:2], axis=1))), -1]
        out.append((a + off, e + off, ends, k < 2))
    return out


BARS = _bars()


def _find_bar(img, proj, a, e, lo, hi, reach=30.0, n=48):
    """the bar near where it should be: both edges, right width. -> None (outside the picture) or dict: offset px at lo and hi, share of its length seen, how much better than the next line"""
    q = np.linspace(lo, hi, n)
    uv, z = proj(a[None] + (e - a)[None] * q[:, None, None])  # n,4,2
    if not np.isfinite(uv).all():
        return None
    c = uv.mean(1)
    d = c[-1] - c[0]
    L = np.linalg.norm(d)
    if L < 40:
        return None
    nx = np.array([-d[1], d[0]]) / L
    o = (uv - c[:, None]) @ nx
    mid, hw = (o.min(1) + o.max(1)) / 2, np.maximum((o.max(1) - o.min(1)) / 2, 1.0)
    c = c + mid[:, None] * nx
    h, w = img.shape[:2]
    inn = (c[:, 0] > 8) & (c[:, 0] < w - 8) & (c[:, 1] > 8) & (c[:, 1] < h - 8)
    if inn.sum() < n * .4:
        return None
    m = int(np.ceil(reach + hw.max() + 6))
    t = np.arange(-m, m + 1, dtype=np.float32)
    P = c[:, None] + t[None, :, None] * nx - .5
    v = cv2.remap(img, P[..., 0].astype(np.float32), P[..., 1].astype(np.float32), cv2.INTER_LINEAR, borderMode=cv2.BORDER_REPLICATE).astype(np.float32)
    v = cv2.blur(v, (1, 3))
    g = np.zeros_like(v)
    g[:, 2:-2] = v[:, 3:-1] - v[:, 1:-3]
    G = np.linalg.norm(g, axis=2)
    noise = np.median(G, axis=1, keepdims=True) + 1.5
    G = np.clip(G / noise - 1, 0, 4)
    G = np.maximum(G, np.maximum(np.pad(G, ((0, 0), (1, 0)))[:, :-1], np.pad(G, ((0, 0), (0, 1)))[:, 1:]) * .8)
    S = np.arange(-reach, reach + .1, 1.0)
    A = np.empty((n, len(S)), np.float32)
    for i in range(n):
        l, r = np.interp(S - hw[i], t, G[i]), np.interp(S + hw[i], t, G[i])
        A[i] = np.minimum(l, r)
    A[~inn] = 0
    k = (q - lo) / (hi - lo)
    B = np.arange(-12, 13, 1.0)  # how far the far end may differ from the near one
    idx = S[None, :, None] + B[None, None, :] * (k[:, None, None] - .5)
    J = np.clip(np.round(idx + reach).astype(int), 0, len(S) - 1)
    V = A[np.arange(n)[:, None, None], J]  # n, S, B
    sc = V.sum(0) / inn.sum()
    i, j = np.unravel_index(sc.argmax(), sc.shape)
    far = np.abs(S - S[i]) > max(4.0, hw.mean())
    if not far.any():  # wider than the search: nothing to compare it with
        return None
    hit = V[:, i, j] > .8
    return dict(at=(a.mean(0) + (e - a).mean(0) * lo, a.mean(0) + (e - a).mean(0) * hi), uv=(c[0] + nx * (S[i] - B[j] / 2), c[-1] + nx * (S[i] + B[j] / 2)), mid=(mid[0], mid[-1]), off=(S[i] - B[j] / 2, S[i] + B[j] / 2), score=float(sc[i, j]), next=float(sc[far].max()), share=float(hit[inn].mean()), n=nx, c=c, hw=hw)


# ---------------------------------------------------------------- nothing known: templates of the HIVE over thin red and blue lines

SW, DIRS = 480, 6
MID = np.array([72.0, 72.0, 46.0])


def _chroma(img, gains):
    f = cv2.resize(img, (SW, round(img.shape[0] * SW / img.shape[1])), interpolation=cv2.INTER_AREA).astype(np.float32) * np.asarray(gains, np.float32)
    b, g, r = cv2.split(f)
    m = cv2.max(cv2.max(b, g), r) + 25
    return (r - cv2.max(b, g)) / m, (b - cv2.max(r, g)) / m


def _lines(img, gains):
    """[2 colours x DIRS, h, w] uint8 at half of SW: how much of a thin line of that colour runs that way"""
    out = []
    yy, xx = np.mgrid[-7:8, -7:8].astype(np.float32)
    for s in _chroma(img, gains):
        s = np.clip(s, -.1, None)
        L = []
        for k in range(DIRS):
            a = np.pi * k / DIRS
            u, v = xx * np.cos(a) + yy * np.sin(a), -xx * np.sin(a) + yy * np.cos(a)
            K = np.exp(-(u / 4.5) ** 2 - (v / .7) ** 2)
            c = cv2.filter2D(s, -1, K / K.sum(), borderType=cv2.BORDER_REPLICATE)
            best = None
            for d in (2.6, 4.6):
                M = [np.float32([[1, 0, -z * np.sin(a) * d], [0, 1, z * np.cos(a) * d]]) for z in (-1, 1)]
                side = [cv2.warpAffine(c, m, c.shape[::-1], flags=cv2.INTER_LINEAR | cv2.WARP_INVERSE_MAP, borderMode=cv2.BORDER_REPLICATE) for m in M]
                q = c - cv2.max(*side)
                best = q if best is None else cv2.max(best, q)
            L.append(best)
        L = np.stack(L)
        scale = np.clip(np.quantile(L[:, ::4, ::4], .995), .03, .25)
        for q in L:
            q = cv2.dilate(np.clip(q / scale, 0, 1), np.ones((3, 3), np.uint8))
            out.append((cv2.resize(q, (SW // 2, q.shape[0] // 2), interpolation=cv2.INTER_AREA) * 100).astype(np.uint8))
    return np.ascontiguousarray(np.stack(out))


_views = {}


def _templates(cal):
    """viewpoints of a laptop at this focal: (state, camera, R, f), points [T, P, 2] px round the HIVE's middle at SW / 2, channel [T, P]"""
    key = round(np.log(cal.f), 2), round(cal.f_sd / cal.f, 2)
    if key in _views:
        return _views[key]
    fs = [cal.f] if cal.f_sd / cal.f < .1 else list(cal.f * np.exp(np.array([-1, 0, 1]) * 1.2 * cal.f_sd / cal.f))
    cams = [(f, MID + [d * np.cos(a), d * np.sin(a), z - MID[2]]) for f in fs for d in np.geomspace(68, 290, 9) for a in np.radians(np.arange(0, 360, 7.5)) for z in (16, 34, 52, 72, 92)]
    looks = [geom.look_at(C, MID) for _, C in cams]
    R, t, f = np.array([r for r, _ in looks], np.float32), np.array([v for _, v in looks], np.float32), np.array([c[0] for c in cams], np.float32)
    view, pts, ch = [], [], []
    for k, st in enumerate(STATES):
        A, B, col = [], [], []
        for i, c in enumerate(geom.COLORS):
            for e in geom.ENDS:
                for r in geom.RIMS:
                    p = (geom.rim(c, e, r, st[c]) + geom.rim(c, e, r, st[c], 'inner')) / 2
                    q = np.roll(p, -1, 0)
                    for s in (.12, .31, .5, .69, .88):
                        A.append(p + (q - p) * (s - .02)), B.append(p + (q - p) * (s + .02)), col.append(np.full(5, i))
        col = np.concatenate(col)
        a, b = [np.concatenate(P).astype(np.float32) @ R.transpose(0, 2, 1) + t[:, None] for P in (A, B)]
        a, b = a[..., :2] / a[..., 2:], b[..., :2] / b[..., 2:]
        d = b - a
        pts.append(np.round((a + b) / 2 * f[:, None, None] * (SW / 2 / W)).astype(np.int16))
        ch.append((col * DIRS + np.round(np.arctan2(d[..., 1], d[..., 0]) / np.pi * DIRS).astype(int) % DIRS).astype(np.uint8))
        view += [(k, C, looks[n][0], F) for n, (F, C) in enumerate(cams)]
    _views.clear()
    _views[key] = view, np.concatenate(pts), np.concatenate(ch)
    return _views[key]


def search(img, gains, cal, keep=120):
    """the likeliest places without any hint: (score, state, R, t, f)"""
    L = _lib()
    view, pts, ch = _templates(cal)
    M = _lines(img, gains)
    small = np.ascontiguousarray(np.stack([cv2.resize(m, (m.shape[1] // 2, m.shape[0] // 2), interpolation=cv2.INTER_AREA) for m in M]))
    n, out = len(view), np.zeros((len(view), 3), np.float32)
    parts = np.array_split(np.arange(n), 48)

    def run(maps, scale, idx, near, res):
        q, c = np.ascontiguousarray(pts[idx] if scale == 1 else np.floor_divide(pts[idx] + 1, 2)), np.ascontiguousarray(ch[idx])
        if L.rim_search(maps.ctypes.data, maps.shape[2], maps.shape[1], len(idx), pts.shape[1], q, c, None if near is None else near.ctypes.data, 25, res):
            raise MemoryError('the search got no memory')

    def first(idx):
        r = np.zeros((len(idx), 3), np.float32)
        run(small, .5, idx, None, r)
        out[idx] = r

    with ThreadPoolExecutor(8) as ex:
        list(ex.map(first, parts))
    top = np.argsort(-out[:, 0])[:1500]
    fine = np.zeros((len(top), 3), np.float32)
    run(M, 1.0, top, np.ascontiguousarray(out[top, 1:] * 2 + .5, np.float32), fine)
    res, seen = [], []
    for j in np.argsort(-fine[:, 0]):
        k, C, R, f = view[top[j]]
        px = (fine[j, 1:] + .5) / (SW / 2) * W
        if any(k == a and np.linalg.norm(C - b) < 30 and np.linalg.norm(px - c) < 40 for a, b, c in seen):
            continue
        seen.append((k, C, px))
        v = np.array([(px[0] - W / 2) / f, (px[1] - H / 2) / f, 1.0])
        v /= np.linalg.norm(v)
        ax = np.cross([0, 0, 1.0], v)
        s = np.linalg.norm(ax)
        R2 = (cv2.Rodrigues(ax / s * np.arcsin(s))[0] if s > 1e-9 else np.eye(3)) @ R
        res.append((float(fine[j, 0]), STATES[k], R2, -R2 @ C, f))
        if len(res) >= keep:
            break
    return res


# ---------------------------------------------------------------- four clicks -> starts

def from_clicks(clicks, cal, size=(W, H), keep=48, color=None):
    """clicks: the 4 lower corners of one up CELL (opening and back rim), any order; more points = feet of the legs. color: whose CELL, None = any -> [(px, colour, end, R, t, f, k1)]
    Every place a laptop can stand is tried, so a flat view of the CELL's floor can't end in a silly pose"""
    uv, floor, ours = np.asarray(clicks, float)[:4], np.asarray(clicks, float)[4:], color
    c0 = np.array(size) / 2.0
    mid = uv.mean(0)
    ring = uv[np.argsort(np.arctan2(*(uv - mid).T[::-1]))]
    orders = [np.roll(np.arange(4)[::s], k) for s in (1, -1) for k in range(4)]
    near = [(i, j) for i in range(4) for j in range(i) if np.linalg.norm(ring[i] - ring[j]) < CLICK_PX]
    for i, j in near:  # two corners in one spot, or the CELL's floor seen edge on: their order round the CELL can't be told
        swap = np.arange(4)
        swap[[i, j]] = j, i
        orders += [swap[o] for o in orders[:8]]
    orders = np.unique(orders, axis=0)
    n = max(1, int(np.ceil(3 * cal.f_sd / cal.f / .12)))
    fs = [cal.f] if n < 2 else cal.f * np.exp(np.linspace(-1.5, 1.5, n) * cal.f_sd / cal.f)
    a, d, z = np.meshgrid(np.radians(np.arange(0, 360, 10)), np.geomspace(68, 290, 8), (16, 36, 56, 80), indexing='ij')
    C = np.stack([72 + d * np.cos(a), 72 + d * np.sin(a), z], -1).reshape(-1, 3)
    unit = lambda v: v / np.linalg.norm(v, axis=-1, keepdims=True)
    found = []
    for color in [ours] if ours else geom.COLORS:
        for end in geom.ENDS:
            tilt = 30.0 if end == 'scoring' else -30.0
            o, b = geom.rim(color, end, 'opening', tilt), geom.rim(color, end, 'back', tilt)
            P = np.array([o[0], o[1], b[1], b[0]])
            w = unit(P[None] - C[:, None])  # cams, 4, 3
            for f in fs:
                v = unit(np.concatenate([(ring[orders] - c0) / f, np.ones((len(orders), 4, 1))], -1))  # orders, 4, 3
                M = np.einsum('oki,ckj->coij', v, w)
                U, S, V = np.linalg.svd(M)
                D = np.ones(S.shape)
                D[..., 2] = np.sign(np.linalg.det(U @ V))
                R = (U * D[..., None, :]) @ V
                e = f * np.sqrt(np.maximum(2 * (4 - (S * D).sum(-1)) / 4, 0))
                e = e + 60 * np.maximum(np.abs(R[..., 0, 2]) - .05, 0) / .1 + np.where(R[..., 1, 2] > -.5, 1e3, 0)
                for j in np.argsort(e, axis=None)[:keep]:
                    c, k = np.unravel_index(j, e.shape)
                    found.append((float(e[c, k]), color, end, P, ring[orders[k]], R[c, k], C[c], f))
    out, seen, tried = [], [], []
    group = lambda end, cam: (end, cam[0] > 72)  # the CELL's end and the side of the field: four corners alone can look the same from the opposite side
    count, got = {}, {}
    for e, color, end, P, q, R, cam, f in sorted(found, key=lambda s: s[0]):
        g0 = color, *group(end, cam)
        if count.get(g0, 0) >= 15 or any(a == (color, end) and np.linalg.norm(cam - b) < 25 for a, b in tried):
            continue
        tried.append(((color, end), cam))
        count[g0] = count.get(g0, 0) + 1
        R, t, g, k1, px, _ = _lsq(P, q, np.ones(4) / 4, R, -R @ cam, f, cal, c0, soft=8.0, rounds=8)
        if len(floor):  # whose foot is it? the likeliest few ways, the best stays
            u, _ = geom.project(Pose(R, t, Cal(f=g, k1=k1), {}, {}), geom.feet())
            ways = sorted(permutations(range(4), len(floor)), key=lambda w: np.nan_to_num(np.linalg.norm(u[list(w)] - floor, axis=1), nan=1e4).sum())[:3]
            tries = [_lsq(np.concatenate([P, geom.feet()[list(w)]]), np.concatenate([q, floor]), np.ones(4 + len(w)) / 4, R, t, g, cal, c0, soft=8.0, rounds=10) for w in ways]
            R, t, g, k1, px, _ = min(tries, key=lambda s: s[5])
        cam = -R.T @ t
        if not _sane(R, t, g, 1) and px.max() < 25 and not any(a == (color, end) and np.linalg.norm(cam - b) < 12 for a, b in seen):
            g1 = color, *group(end, cam)
            if got.get(g1, 0) >= 4:
                continue
            got[g1] = got.get(g1, 0) + 1
            seen.append(((color, end), cam))
            out.append((float(px.max()), color, end, R, t, g, k1))
    return out


def _low_corners(color, end):
    """of one CELL in its hive's own frame: opening left, right, back left, right"""
    s = 1 if end == 'scoring' else -1
    return np.array([[*geom.FIELD['rims'][r]['outer'][i], s * geom.FIELD['rims'][r]['a']] for r in geom.RIMS for i in (0, 1)])[:, [0, 2, 1]]


def _pins(F, clicks):
    """which click is which corner of the CELL that is up in this pose, or which foot: for _fit(pins=). None if they are nowhere near"""
    uv, floor = np.asarray(clicks, float)[:4], np.asarray(clicks, float)[4:]
    P = Pose(F.R, F.t, Cal(f=F.f, k1=F.k1), F.tilt, {})
    u, _ = geom.project(P, geom.feet())
    d = np.linalg.norm(floor[:, None] - u[None], axis=2) if len(floor) else np.zeros((0, 4))
    way = d.argmin(1)
    if not np.isfinite(d).all() or len(set(way)) < len(floor) or (len(floor) and d.min(1).max() > 2 * CLICK_PX):
        return None
    for c, tilt in F.tilt.items():
        q = _low_corners(c, 'scoring' if tilt > 0 else 'audience')
        d = np.linalg.norm(uv[:, None] - geom.project(P, geom.to_field(c, q, tilt))[0][None], axis=2)
        if not np.isfinite(d).all():
            continue
        o = list(min(permutations(range(4)), key=lambda o: (d[o, range(4)] ** 2).sum()))  # each click one corner, also where two corners lie in one spot
        if d[o, range(4)].max() < CLICK_PX:
            return c, q, uv[o], CLICK_SD, [(geom.feet()[k], x) for k, x in zip(way, floor)]
    return None


def _click_off(F, clicks):
    """px, rms and worst, of the clicks against the drawing"""
    p = _pins(F, clicks)
    if p is None:
        return 99.0, 99.0
    c, q, uv, _, floor = p
    X = np.concatenate([geom.to_field(c, q, F.tilt[c])] + [x[None] for x, _ in floor])
    d = np.linalg.norm(geom.project(Pose(F.R, F.t, Cal(f=F.f, k1=F.k1), F.tilt, {}), X)[0] - np.concatenate([uv] + [u[None] for _, u in floor]), axis=1)
    return float(np.sqrt(np.mean(d ** 2))), float(d.max())


CLICK_PX, CLICK_SD = 18.0, 4.0


def _grow(img, gains, start, cal, clicks):
    """from one CELL's four corners to the whole HIVE: its two ribs first, then its HIVE, then both"""
    _, color, end, R, t, f, k1 = start
    c, e = geom.COLORS.index(color), geom.ENDS.index(end)
    tilt = {color: 30.0 if end == 'scoring' else -30.0}
    other = geom.COLORS[1 - c]
    cell = (TAG[:, 0] == c) & (TAG[:, 1] == e)
    near = replace(cal, k1_sd=.005)
    here = Fit(R, t, f, k1, {**tilt, other: -tilt[color]}, None, None, 0, 0, None, None, 0)
    pins = _pins(here, clicks)
    if pins is None or pins[0] != color:
        return []
    a = _fit([img], gains, R, t, f, k1, {**tilt, other: 30.0}, near, (22, 14, 8, 5), cell, .002, pins=pins)
    if a is None:
        return []
    out = []
    for o in (30.0, -30.0):
        st = {**tilt, other: o}
        b = _fit([img], gains, a.R, a.t, a.f, a.k1, st, near, (30, 16, 9, 6), TAG[:, 0] == c, .002, pins=pins)
        b = b and _fit([img], gains, b.R, b.t, b.f, b.k1, st, cal, (26, 14, 8, 5), pins=pins)
        if b:
            out.append(b)
    return out


# ---------------------------------------------------------------- is it true?

MIN_SUPPORT, MIN_RIBS, MAX_RMS, MIN_MARGIN, MAX_HALVES, MAX_FOOT, MAX_CELL = .40, 4, 1.2, .10, .3, 10.0, .40
MAX_CLICK = 14.0
MAX_SPLIT, MIN_NAMED = .8, .5  # in; share of the net's corners within 15 px
MAX_OTHER = .30  # in, claimed: what is said about the HIVE nobody shoots at. Up to here .75 off at most (165 renders), up to .40 it was 1.01
WEAK = ('too little of the HIVE is seen', 'the HIVE could also be tipped the other way', 'the red HIVE is too hidden', 'the blue HIVE is too hidden', 'the picture is not still', 'the feet are not where they should be')
BAR = .04  # what one leg or foot bar in its place is worth in support; in a wrong place it costs as much


def _white(imgs):
    """gains that make the picture's nearly grey things grey; the webcam's own balance is only helped, by 1.6x at most"""
    f = np.concatenate([cv2.resize(i, (160, 90), interpolation=cv2.INTER_AREA).reshape(-1, 3) for i in imgs[:3]]).astype(np.float32)
    f = f[(f.max(1) < 246) & (f.max(1) > 18)]
    g = np.zeros(3)
    if len(f) < 300:
        return np.ones(3)
    L = np.log(f + 2)
    for _ in range(8):
        d = L + g
        d = d - d.mean(1, keepdims=True)
        w = np.exp(-(d ** 2).sum(1) / (2 * .12 ** 2)) + 1e-6
        g = np.clip(g - .7 * (d * w[:, None]).sum(0) / (w.sum() + 200), -.47, .47)
    return np.exp(g - g.mean())


def _pose(F, cal, why='', **kw):
    c = replace(cal, f=F.f, k1=F.k1)
    p = Pose(F.R, F.t, c, dict(F.tilt), {k: 'scoring' if v > 0 else 'audience' for k, v in F.tilt.items()}, support=F.support, rms=F.rms, why=why)
    for k, v in kw.items():
        setattr(p, k, v)
    return p


def _ups(tilt):
    return np.array([geom.aim_point(geom.opening(c, 'scoring' if v > 0 else 'audience', v)) for c, v in tilt.items()])


def _apart(a, b, use=(0, 1)):
    """in at the CELLs, across the view; use: 0 red, 1 blue"""
    pa, pb = (_pose(x, Cal()) if isinstance(x, Fit) else x for x in (a, b))
    X = _ups({c: pa.tilt[c] for c in geom.COLORS})
    Y = _ups({c: pb.tilt[c] for c in geom.COLORS})
    (u, z), (v, _) = geom.project(pa, X), geom.project(pb, Y)
    d = np.linalg.norm(u - v, axis=1) * z / pa.cal.f
    return float(np.max(np.where(np.isfinite(d), d, 99.0)[list(use)]))


def moved(a, b, color=None):
    """how far the CELLs' aim points went between two poses, in across the view; color: only that HIVE's"""
    use = [i for i, c in enumerate(geom.COLORS) if color in (None, c)]
    if any(a.up[geom.COLORS[i]] != b.up[geom.COLORS[i]] for i in use):
        return 99.0
    return _apart(a, b, use)


def _same(a, b):
    if any((a.tilt[c] > 0) != (b.tilt[c] > 0) for c in a.tilt):
        return False
    turn = np.degrees(np.arccos(np.clip((np.trace(a.R @ b.R.T) - 1) / 2, -1, 1)))
    return turn < 12 and _apart(a, b) < 2


def _settle(imgs, gains, F, cal, pins=None):
    """each HIVE hangs at its own angle, up to 2 deg off 30: at the opening that is wider than a rib, so one HIVE can fit while the other sits a rib off"""
    if F is None:
        return None
    here = {c: F.color[i] for i, c in enumerate(geom.COLORS)}
    tilt = dict(F.tilt)
    for d in (-3, -2, -1, 1, 2, 3):
        rec, _ = _look(imgs[0], gains[0], F.R, F.t, F.f, F.k1, {c: v + d for c, v in F.tilt.items()})
        share = _score(rec[None])[3]
        for i, c in enumerate(geom.COLORS):
            if share[i] > here[c] + .05:
                here[c], tilt[c] = share[i], F.tilt[c] + d
    if tilt == F.tilt:
        return F
    G = _fit(imgs, gains, F.R, F.t, F.f, F.k1, tilt, cal, (7, 5, 5), pins=pins)
    return G if G and G.support > F.support else F


def _around(imgs, gains, F, cal, pins=None):
    """the same place from starts a little to every side: thin ribs lie so close together that a fit can settle one rib off"""
    out = [_settle(imgs, gains, F, cal, pins)]
    for az, el, far in ((9, 0, 0), (-9, 0, 0), (0, 8, 0), (0, -8, 0), (18, 0, 0), (-18, 0, 0), (0, 0, .15), (0, 0, -.13)):
        a, e = np.radians(az), np.radians(el)
        A = cv2.Rodrigues(np.array([0, 0, a]))[0] @ cv2.Rodrigues(F.R[0] * e)[0]
        R = F.R @ A
        t = F.t + F.R @ MID - R @ MID
        m = R @ MID + t
        q = _fit(imgs, gains, R, t + m * far, F.f, F.k1, F.tilt, cal, (18, 12, 7, 5), pins=pins)
        if q and not _sane(q.R, q.t, q.f, 0):
            out.append(_settle(imgs, gains, q, cal, pins))
    return out


def _rivals(imgs, gains, F, cal, pins=None):
    """the same picture read another way: every other tip state from here, and the whole HIVE rolled over its pivot"""
    out = []
    P = np.array([72.0, geom.PIVOT_Y, geom.PIVOT_Z])
    for st in STATES:
        starts = [(F.R, F.t)]
        turn = [st[c] - (30.0 if F.tilt[c] > 0 else -30.0) for c in geom.COLORS]
        if turn == [0, 0]:
            continue
        if turn[0] == turn[1]:
            a = np.radians(turn[0])
            A = np.array([[1, 0, 0], [0, np.cos(a), -np.sin(a)], [0, np.sin(a), np.cos(a)]])  # what turns the HIVE from F's state into st
            R = F.R @ A.T
            starts.append((R, F.R @ P + F.t - R @ P))
        for R, t in starts:
            q = _settle(imgs, gains, _fit(imgs, gains, R, t, F.f, F.k1, st, cal, pins=pins if pins and (st[pins[0]] > 0) == (F.tilt[pins[0]] > 0) else None), cal, pins)
            if q and not _sane(q.R, q.t, q.f, 0):
                out.append(q)
    return out


def bars(img, pose):
    """2 foot bars and 4 legs looked for where the pose puts them -> {name: what _find_bar saw} of the ones that are clearly there"""
    out = {}
    for k, (a, e, ends, bar) in enumerate(BARS):
        b = _find_bar(img, lambda X: geom.project(pose, X), a, e, *((.02, .98) if bar else (.04, .85)))
        if b and b['score'] > BAR_SCORE and b['share'] > BAR_SHARE and b['score'] - b['next'] > BAR_LEAD:
            out[('foot bar', 'leg')[k > 1] + ' %d' % k] = b
    return out


def feet(img, pose):
    """the witness: how far off each bar is, px at its worse end (a leg's foot end reaches the floor)"""
    return {k: float(max(abs(b['off'][0]), abs(b['off'][1]))) for k, b in bars(img, pose).items()}


def _with_legs(imgs, gains, F, cal, mean):
    """F again with the legs as loose lines: half an inch, because people bolt them on. They know where down is, the ribs hardly do. The foot bars stay out of the fit.
    Only if three legs or more agree with each other and with the ribs (two stripes on a shirt once passed for legs) -> (Fit, foot bar in its place too?) or None"""
    rows = []
    for k, b in bars(mean, _pose(F, cal)).items():
        if k.startswith('leg') and max(abs(b['off'][0]), abs(b['off'][1])) < 25:
            for X, uv, mid in zip(b['at'], b['uv'], b['mid']):
                sd = np.hypot(.5 * F.f / max((F.R @ X + F.t)[2], 10), 2)
                rows.append([*X, *(uv - b['n'] * mid), len(imgs) * (COV_PX / sd) ** 2, -1, *b['n']])
    if len(rows) < 6:
        return None
    rows = rows if F.pins is None else rows + list(F.pins)
    G = _fit(imgs, gains, F.R, F.t, F.f, F.k1, F.tilt, cal, (6, 5, 5), pins=np.array(rows))
    if G is None or G.support < .9 * F.support or _sane(G.R, G.t, G.f, 0):
        return None
    left = feet(mean, _pose(G, cal))
    legs = [v for k, v in left.items() if k.startswith('leg')]
    if len(legs) < 3 or max(legs) > 6:
        return None
    return G, any(v <= MAX_FOOT for k, v in left.items() if not k.startswith('leg'))


# at true poses 73 % of the bars are found, 95 % of those within 10 px; at wrong ones 2.4 % are found there (renders, 130 scenes)
BAR_SCORE, BAR_SHARE, BAR_LEAD = 1.0, .4, .3


def _bars_say(img, F, cal):
    seen = feet(img, _pose(F, cal))
    near = sum(v <= MAX_FOOT for v in seen.values())
    return seen, near, len(seen) - near


def _lead(F, o, say, other, use=(0, 1)):
    """how far F is ahead of another reading o. The same place with one HIVE tipped the other way: only that HIVE's ribs can tell"""
    turn = np.degrees(np.arccos(np.clip((np.trace(F.R @ o.R.T) - 1) / 2, -1, 1)))
    flipped = [i for i, c in enumerate(geom.COLORS) if (F.tilt[c] > 0) != (o.tilt[c] > 0)]
    if flipped and turn < 12 and np.linalg.norm(F.camera - o.camera) < 25:
        return min([F.color[i] - o.color[i] for i in flipped if i in use] + [1.0])  # how the HIVE nobody shoots at hangs may stay open
    return F.support - o.support + BAR * ((say[1] - say[2]) - (other[1] - other[2]))


def _verdict(imgs, gains, F, others, cal, person, clicks=None, color=None, twin=None, split=0.0, named=None):
    """every check of DESIGN 5.4 -> Pose"""
    P = _pose(F, cal)
    P.cov = _cov(F, cal)[:8, :8]
    clicked = clicks is not None
    mean = np.mean(imgs, axis=0).astype(np.uint8) if len(imgs) > 1 else imgs[0]
    say = seen, near, far = _bars_say(mean, F, cal)
    use = [i for i, c in enumerate(geom.COLORS) if color in (None, c)]
    P.margin = float(min([_lead(F, o, say, _bars_say(mean, o, cal), use) for o in others if not _same(o, F)] + [F.support]))
    if len(imgs) > 1:
        half = [_fit(imgs[k::2], gains[k::2], F.R, F.t, F.f, F.k1, F.tilt, cal, (5, 5), pins=F.pins) for k in (0, 1)]
        halves = _apart(*half, use) if all(half) else 99.0
    else:
        halves = 0.0
    P.feet_px = float(np.median(list(seen.values()))) if seen else float('nan')
    total = F.support + BAR * (near - far)
    sd = _cell_sd(F, cal)
    loose = max((geom.COLORS[i] for i in use), key=sd.get)
    G = _with_legs(imgs, gains, F, cal, mean)
    legs = G is not None and G[1]  # three legs and a foot bar tell one story, only the way down was off
    strong = F.support >= .6 and P.margin >= .2
    need = MIN_SUPPORT - .1 * clicked  # who clicked four corners has said where the HIVE is: the rest only has to agree
    off = _click_off(F, clicks) if clicked else (0, 0)
    why = _sane(F.R, F.t, F.f, 0)
    if why:
        pass
    elif twin is not None and F.support - twin.support < MIN_MARGIN:  # nobody can see this in the drawing: no asking
        why = 'red and blue can not be told apart'
    elif off[1] > MAX_CLICK:
        why = 'one of the points is %.0f px off' % off[1]
    elif far >= 2:  # what is seen of the frame contradicts: never outvoted (practice 22: 17 and 27 px)
        why = 'the feet are not where they should be'
    elif (total if not far else min(total, F.support)) < need or F.support < need - .15 or (F.ribs >= need - .15).sum() < MIN_RIBS or F.inside < .6:
        why = 'too little of the HIVE is seen'
    elif F.rms > MAX_RMS:
        why = 'the drawing does not sit on the HIVE'
    elif P.margin < MIN_MARGIN:
        why = 'the HIVE could also be tipped the other way'
    elif clicked and len(clicks) < 6 and near < 3 and min(F.color[i] for i in range(2)) < .3:  # one HIVE fits its four corners from the wrong side too: the other one or the frame has to say so as well
        why = 'too little of the HIVE is seen'
    elif sd[loose] > MAX_CELL:  # legs and bars in place don't help here: they don't know how the HIVE hangs (wideF 60: all five right, the HIVE read the wrong way round)
        why = 'the %s HIVE is too hidden' % loose
    elif split > MAX_SPLIT:
        why = 'two places fit about equally well'
    elif named is not None and named < MIN_NAMED:
        why = 'the corners are not where they should be'
    elif halves > MAX_HALVES:
        why = 'the picture is not still'
    elif person is False:
        why = 'the person says the drawing does not fit'
    elif person is None and near <= far and far and not legs:
        why = 'the feet are not where they should be'
    elif not clicked and not legs and near < 2 and min(F.ribs.reshape(2, 2, 2).max((0, 2))) < .4:  # one end can lie on the other: only the second end or the legs tell
        why = 'only one end of the HIVE is seen'
    elif person is None and not clicked and not legs and near < (1 if strong else 2):
        why = 'ask: does the green drawing sit on the HIVE?'
    by_eye = clicked and why in WEAK  # too little colour for the program, but a person has pointed at it: then a person may also judge the drawing
    if by_eye and len(clicks) < 6:  # the CELL at the other end can fit the same four points: 5 of 74
        why = 'four points are not enough here'
    elif by_eye and max(sd[loose], off[0] * .12) <= MAX_CELL + .2:
        why = 'ask: does the green drawing sit on the HIVE?' if person is None else 'the person says the drawing does not fit' if person is False else ''
    if not why and G and not by_eye:
        F = G[0]
        P = replace(_pose(F, cal), cov=_cov(F, cal)[:8, :8], margin=P.margin, feet_px=P.feet_px)
        sd = {c: max(v, .6 * sd[c]) for c, v in _cell_sd(F, cal).items()}
    P.up = {c: '?' if geom.COLORS.index(c) not in use and sd[c] > MAX_OTHER else v for c, v in P.up.items()}  # the one that isn't shot at may be hidden, but then nothing is said about it
    P.ok, P.why = not why, _advise(why, imgs[0], F, clicked)
    P.weak = by_eye  # refine() can't see the ribs either
    P.ref = cv2.imencode('.jpg', cv2.cvtColor(mean, cv2.COLOR_BGR2GRAY), [cv2.IMWRITE_JPEG_QUALITY, 92])[1].tobytes()
    P.facts = dict(reason=why, split=round(split, 2), named=named, seen=_seen(F), pics=_sums(imgs), ref_up={c: 'scoring' if v > 0 else 'audience' for c, v in F.tilt.items()}, ribs=[round(float(v), 2) for v in F.ribs], inside=round(F.inside, 2), halves=round(halves, 2), bars={k: round(v, 1) for k, v in seen.items()}, camera=[round(float(v), 1) for v in F.camera], total=round(total, 2), click_px=[round(v, 1) for v in off], cell_sd={c: round(v, 2) for c, v in sd.items()}, share={c: round(float(F.color[i]), 2) for i, c in enumerate(geom.COLORS)})
    if not why or why.startswith('ask'):  # the app may turn a yes into ok by itself
        P.facts['fit'] = _packed(_refine(imgs, P, (6, 5)))
    return P


def _jac10(F, X, k):
    """d px / d(pose, ln f, k1, tilts) of one field point; k: which HIVE it hangs on, -1 = none"""
    J = np.zeros((2, 10))
    J[:, :8] = jacobian(_pose(F, Cal()), X)[0]
    if k >= 0:
        J[:, 8 + k] = J[:, 3:6] @ (F.R @ np.array([0, -(X[2] - geom.PIVOT_Z), X[1] - geom.PIVOT_Y]))
    return J


def _cov(F, cal, share=None):
    """10x10: Pose.cov and the two tilts. share: of the ribs found; few found = some of them are something else"""
    d = np.array([0] * 6 + [(cal.f_sd / cal.f) ** -2, cal.k1_sd ** -2, TILT_SD ** -2, TILT_SD ** -2])
    n, px = max(F.rec.shape[0], 1), COV_PX * max(1, .6 / max(F.support if share is None else share, .02))
    A = F.H / (n * px ** 2) + np.diag(d) + 1e-9 * np.eye(10)
    for x, y, z, _, _, w, k, nx, ny in F.pins if F.pins is not None else ():
        J = _jac10(F, np.array([x, y, z]), int(k))
        J = np.array([[nx, ny]]) @ J if nx or ny else J
        A += J.T @ J * w / (n * COV_PX ** 2)
    return np.linalg.inv(A)


def _cell_sd(F, cal):
    """in across the view at each HIVE's upper CELL, its own angle included: a HIVE half hidden behind the other is known worse"""
    out = {}
    for i, c in enumerate(geom.COLORS):
        X = geom.aim_point(geom.opening(c, 'scoring' if F.tilt[c] > 0 else 'audience', F.tilt[c]))
        J = _jac10(F, X, i)
        out[c] = float(np.sqrt(np.linalg.eigvalsh(J @ _cov(F, cal, min(F.support, F.color[i])) @ J.T)[-1]) * (F.R @ X + F.t)[2] / F.f)
    return out


COV_PX = 4.5  # one sample counts as that many px: neighbours along a rib err together, no HIVE is built like the CAD (renders: claimed against real error)


# ---------------------------------------------------------------- what the others call

def solve(imgs, cal=None, corners=None, clicks=None, person=None, color=None):
    """BGR pictures of a laptop that stands still -> Pose. corners: the net's [44,3]; clicks: px points, the 4 lower corners of the CELL that is up, then any feet of the legs; neither: templates.
    color: the HIVE that will be shot at, only it has to be known well then; None = both, with clicks the clicked one. facts['cell_sd'] says how well each is known, in.
    person: True / False = the answer to 'does the green drawing sit on the HIVE?'"""
    P = _solve(imgs, cal, corners, corners, clicks, person, color)
    if corners is not None and clicks is None and not P.ok and not P.why.startswith('ask'):  # the net's corners led nowhere: templates, but what they find still has to agree with them
        Q = _solve(imgs, cal, None, corners, None, person, color)
        return Q if Q.ok or Q.why.startswith('ask') else P
    return P


def _held(corners, R, t, f, k1, st):
    """the net's corners that fit its own place, as measurements for _fit(pins=)"""
    c = np.asarray(corners, float)[:40]
    u, _ = geom.project(Pose(R, t, Cal(f=f, k1=k1), st, {}), geom.corners44(st)[:40])
    ok = (c[:, 2] > .3) & (np.linalg.norm(u - c[:, :2], axis=1) < 15)
    rest = geom.corners44({k: 30.0 if v > 0 else -30.0 for k, v in st.items()})[:40]
    return np.array([[*x, *v[:2], (COV_PX / 6) ** 2, i // 20, 0, 0] for i, (x, v) in enumerate(zip(rest, c)) if ok[i]])


def _named(F, corners):
    """share of the net's corners that lie where this pose has them; nan = too few named"""
    c = np.asarray(corners, float)[:40]
    ok = c[:, 2] > .3
    if ok.sum() < 12:
        return float('nan')
    u, _ = geom.project(Pose(F.R, F.t, Cal(f=F.f, k1=F.k1), F.tilt, {}), geom.corners44(F.tilt)[:40])
    return float((np.linalg.norm(u - c[:, :2], axis=1)[ok] < 15).mean())


def _solve(imgs, cal, corners, named, clicks, person, color):
    imgs, cal = [bgr(i) for i in imgs[-8:]], cal or Cal()
    gains = np.tile(_white(imgs), (len(imgs), 1))
    size = imgs[0].shape[1::-1]
    one, g1 = imgs[:1], gains[:1]
    fits = []
    if clicks is not None:
        with ThreadPoolExecutor(8) as ex:
            fits = sum(ex.map(lambda s: _grow(imgs[0], g1, s, cal, clicks), from_clicks(clicks, cal, size, color=color)), [])
    elif corners is not None:
        fits = []
        for _, _, _, st, R, t, f, k1 in from_corners(corners, cal, size):
            # a wide search from a good place can slide off to something of the same color behind it (red seats, practice 22)
            fits += [_fit(one, g1, R, t, f, k1, st, cal), _fit(one, g1, R, t, f, k1, st, cal, (10, 6, 5))]
            held = _held(corners, R, t, f, k1, st)
            held = _fit(one, g1, R, t, f, k1, st, cal, (10, 6, 5), pins=held) if len(held) >= 6 else None
            fits.append(held and _fit(one, g1, held.R, held.t, held.f, held.k1, held.tilt, cal, (6, 5, 5)))
    else:
        some = np.arange(N) % 3 == 0
        with ThreadPoolExecutor(6) as ex:
            fits = [F for F in ex.map(lambda s: _fit(one, g1, s[2], s[3], s[4], 0.0, s[1], cal, (36, 20, 10), some), search(imgs[0], gains[0], cal)) if F]
            fits = sorted(fits, key=lambda F: -F.support)[:36]
            fits = list(ex.map(lambda F: _fit(one, g1, F.R, F.t, F.f, F.k1, F.tilt, cal, (24, 12, 7)), fits))
    pin = lambda F: None if clicks is None else _pins(F, clicks)
    may = (lambda F: True) if clicks is None else (lambda F: (p := _pins(F, clicks)) is not None and color in (None, p[0]))  # who names the HIVE has said whose corners these are
    worth = lambda F: F.support - (0 if clicks is None else .02 * _click_off(F, clicks)[0])
    told = {}

    def whole(F):
        """ribs, clicks, and the bare metal of legs and foot bars: that has no color a wall or a seat could have"""
        if id(F) not in told:
            _, near, far = _bars_say(imgs[0], F, cal)
            told[id(F)] = F, worth(F) + BAR * (near - far)
        return told[id(F)][1]
    fits = sorted((F for F in fits if F and may(F) and not _sane(F.R, F.t, F.f, 1)), key=worth, reverse=True)
    best = []
    for F in fits:
        here = [i for i, b in enumerate(best) if _same(F, b)]
        if not here:
            if len(best) >= 6:
                break
            best.append(F)
        elif corners is not None and whole(F) > whole(best[here[0]]):
            best[here[0]] = F
    if not best:
        return _nothing(cal, 'no HIVE found' if clicks is None else 'these points are not the lower corners of a CELL that is up', imgs[0])
    two, g2 = imgs[:2], gains[:2]
    tried = [_around(one, g1, F, cal, pin(F)) for F in best[:3]]
    best = [max(L, key=whole) for L in tried] + best[3:]
    tried = [q for L in tried for q in L]
    best = [q for q in (_fit(two, g2, F.R, F.t, F.f, F.k1, F.tilt, cal, (10, 6, 5), pins=pin(F)) for F in best) if q]
    best = sorted((q for q in best if may(q) and not _sane(q.R, q.t, q.f, 0)), key=whole, reverse=True)
    if not best:
        return _nothing(cal, 'no HIVE found' if clicks is None else 'these points do not fit a HIVE', imgs[0])
    known, top = list(best), best[0]
    for _ in range(4):
        known += [r for r in _rivals(two, g2, top, cal, pin(top)) if may(r) and not any(_same(r, k) for k in known)]
        new = max(known, key=whole)
        if new is top:
            break
        top = new
    others = [k for k in known if k is not top]
    F = _fit(imgs, gains, top.R, top.t, top.f, top.k1, top.tilt, cal, (6, 5, 5), pins=pin(top))
    if F is None:
        return _nothing(cal, 'no HIVE found', imgs[0])
    twin = None if clicks is not None and color else _twin(imgs, gains, F, cal, clicks)
    use = color or (pin(F) or [None])[0] if clicks is not None else color
    # another place near this one that fits about as well: nobody knows then which
    level = whole(F) - .04
    split = max([_apart(F, q, [i for i, c in enumerate(geom.COLORS) if use in (None, c)]) for q in tried if may(q) and _same(F, q) and whole(q) > level] + [0.0])
    return _verdict(imgs, gains, F, others, cal, person, clicks, use, twin, split, None if named is None else _named(F, named))


def _sums(imgs):
    return [zlib.crc32(i) for i in imgs]


def _seen(F):
    """the samples whose paint was found, packed for the log"""
    good = (F.rec[..., 1] > 0) & (np.abs(np.nan_to_num(F.rec[..., 0], nan=99)) < np.maximum(2, .35 * F.rec[..., 2]))
    return np.packbits(good.mean(0) > .5).tobytes().hex()


def _twin(imgs, gains, F, cal, clicks=None):
    """the same picture read from the opposite side of the field: legs, feet and clicked corners fit it just as well, only red and blue change places"""
    turn, m = np.diag([-1.0, -1.0, 1.0]), np.array([144.0, 144.0, 0])
    R, t, tilt = F.R @ turn, F.R @ m + F.t, {'red': -F.tilt['blue'], 'blue': -F.tilt['red']}
    pins = None if clicks is None else _pins(Fit(R, t, F.f, F.k1, tilt, None, None, 0, 0, None, None, 0), clicks)
    return _fit(imgs, gains, R, t, F.f, F.k1, tilt, cal, (10, 6, 5), pins=pins)


def mean_clicks(rounds):
    """the four corners from up to three independent rounds of clicks, each in any order: the mean at each corner. A point more than 30 px from the newest one was a slip"""
    last = np.asarray(rounds[-1], float)
    all_ = [last]
    for r in rounds[:-1]:
        r = np.asarray(r, float)
        d = np.linalg.norm(r[:, None] - last[None], axis=2)
        o = list(min(permutations(range(4)), key=lambda o: d[list(o), range(4)].sum()))
        all_.append(np.where((d[o, range(4)] > 30)[:, None], np.nan, r[o]))
    return np.nanmean(all_, axis=0)


MEAN_CLICK, MAX_APART = 8.0, .8  # px all four together, in at the CELL


def agree(auto, clicked, clicks, color=None):
    """'' if the automatic pose (or None) and the one from the person's clicks are the same place as far as clicks can tell, else what is wrong and what to do"""
    if not clicked.ok:
        return clicked.why
    if auto is None or not auto.ok:
        return ''
    p = _pins(Fit(auto.R, auto.t, auto.cal.f, auto.cal.k1, auto.tilt, None, None, 0, 0, None, None, 0), clicks)
    if p is None or color not in (None, p[0]):
        return 'the program had the HIVE in another place: click the corners again, zoomed in'
    c, q, uv = p[:3]
    d = geom.project(auto, geom.to_field(c, q, auto.tilt[c]))[0] - uv
    worst = np.linalg.norm(d, axis=1).max()
    if worst > MAX_CLICK or np.linalg.norm(d.mean(0)) > MEAN_CLICK or moved(auto, clicked, c) > MAX_APART:
        return 'the program and your clicks are %.0f px apart: click the corners again, zoomed in' % worst
    return ''


def _light(img):
    """what is wrong with the light, or ''. In a dark room the camera turns itself up until the picture looks bright: the grain tells"""
    lo, mid, hi = np.quantile(cv2.resize(img, (96, 54), interpolation=cv2.INTER_AREA).max(2), [.05, .5, .95])
    h, w = img.shape[0] // 32, img.shape[1] // 32
    b = cv2.cvtColor(img, cv2.COLOR_BGR2GRAY).astype(np.float32)[:h * 32, :w * 32].reshape(h, 32, w, 32).transpose(0, 2, 1, 3)
    m, e = b.mean((2, 3)), np.abs(b[..., 4:] - b[..., :-4]).mean((2, 3)) / 1.128
    use = (m > 25) & (m < 230)
    noise = float(np.quantile(e[use], .1)) if use.sum() > 50 else 0.0  # in the flattest blocks: carpet is no noise
    cure = 'put a white lamp on the HIVE, or click the corners and the feet'
    if hi < 90 or mid < 28:
        return 'it is too dark: ' + cure
    if noise > 9:
        return 'the picture is too grainy for the colors, it needs more light: ' + cure
    return 'the picture is washed out: turn the laptop away from the light behind the HIVE' if lo > 95 and noise < 2.5 else ''


def _advise(why, img, F=None, clicked=False):
    """the reason and what to do about it, one sentence each"""
    if not why or why.startswith('ask'):
        return why
    light = _light(img)
    for start, cure in CURES:
        if why.startswith(start):
            if start in ('too little', 'no HIVE') and light:
                return why + '; ' + light
            return why + ': ' + (cure if not (clicked and 'click the corners' in cure) else CLICKED.get(start, 'click them again, zoomed in, on the outer edge of the color'))
    return why


CURES = (('too little', 'ask everybody to step out of the picture, or click the corners'), ('no HIVE', 'turn the laptop until all of it is in the picture, or click the corners'),
         ('the drawing', 'click the corners'), ('red and blue', 'put a white lamp on the HIVE, or choose the color you shoot at and click its corners'), ('only one', 'ask everybody to step out of the picture, or click the corners'), ('the HIVE could', 'click the 4 lower corners of the CELL that is up'), ('the red HIVE', 'move the laptop toward the red side, or click the corners'),
         ('the blue HIVE', 'move the laptop toward the blue side, or click the corners'), ('the picture is not', 'leave the laptop alone for a moment'), ('the feet', 'click the corners'), ('the corners', 'click the corners'), ('two places', 'click the corners'),
         ('the person', 'click the corners'), ('four points', 'now click the feet of its legs too, 2 or 3 of them'), ('one of the points', 'click them again'), ('these', 'click them again'),
         ('the camera', 'put it about 4 ft outside your side wall, the lens 3 to 4.5 ft up'))
CLICKED = {'too little': 'ask everybody to step out of the picture and click again', 'the person': 'click again, with the feet of the legs'}


def _nothing(cal, why, img=None):
    p = Pose(np.eye(3), np.zeros(3), cal, {'red': 30.0, 'blue': 30.0}, {'red': '?', 'blue': '?'}, why=_advise(why, img) if img is not None else why)
    p.facts = {'reason': why}
    return p


def _slid(ref, now, pose):
    """how far the picture round the frame's legs went since ref, in at the HIVE (nan = can't tell), and the px. About the laptop only"""
    X = np.concatenate([geom.corners44(pose.tilt)[:40], geom.feet(), [[59, 72, 41], [84, 72, 41]]])
    uv, z = geom.project(pose, X)
    inch = float(np.nanmedian(z)) / pose.cal.f
    a, b = [cv2.GaussianBlur(g.astype(np.float32), (0, 0), 1.5) for g in (ref, now)]
    a, b = a - cv2.GaussianBlur(a, (0, 0), 12), b - cv2.GaussianBlur(b, (0, 0), 12)

    def tile(m, size):
        x, y = [int(np.clip(v - size / 2, 0, s - size)) for v, s in zip(m, a.shape[::-1])]
        p, q = [np.clip(g[y:y + size, x:x + size], -40, 40) for g in (a, b)]
        d, sure = cv2.phaseCorrelate(p, q, cv2.createHanningWindow((size, size), cv2.CV_32F))
        return (*d, sure)

    legs = [tile((uv[f] * w + uv[t] * (1 - w)), 160) for f, t in ((40, 45), (41, 45), (42, 44), (43, 44)) for w in (.25, .7) if np.isfinite(uv[[f, t]]).all()]
    legs = np.array([v for v in legs if v[2] > .06])
    d = np.median(legs[:, :2], 0) if len(legs) >= 4 else np.full(2, np.nan)
    return float(np.linalg.norm(d)) * inch, d


def _painted(pose, hull):
    """mask of what the hulls (field points, each a convex piece) cover in the picture"""
    m = np.zeros((H, W), np.uint8)
    for X in hull:
        uv, _ = geom.project(pose, X)
        if np.isfinite(uv).all() and np.abs(uv).max() < 6000:
            cv2.fillConvexPoly(m, np.round(cv2.convexHull(uv.astype(np.float32))).astype(np.int32), 1)
    return m


def _pieces(color, tilt):
    out = []
    for e in (1, -1):
        for r, back in (('opening', -1), ('back', 1)):
            g = geom.FIELD['rims'][r]
            i, o = np.array(g['inner_line']), np.array(g['outer_line'])
            for k in range(len(i)):
                n = (k + 1) % len(i)
                out.append(geom.to_field(color, [[p[0], e * (g['a'] + back * d), p[1]] for p in (i[k], o[k], i[n], o[n]) for d in (0, RIB_DEPTH)], tilt))
    return out


def _own(ref, now, pose, only=None):
    """does each HIVE still look as it did, judged on its own ribs' pixels alone? -> {'red': correlation, 'blue': .., 'frame': the same for legs and foot bars, which never move}.
    What is behind and around doesn't count: a still wall says nothing about a HIVE that tips"""
    parts = {c: _pieces(c, pose.tilt[c]) for c in geom.COLORS if only in (None, c)}
    if only is None:
        parts['frame'] = [np.concatenate([s + (e - s) * u, s + (e - s) * v]) for s, e, _, _ in BARS for u, v in ((0, .5), (.5, 1))]
    masks = {k: _painted(pose, hull) > 0 for k, hull in parts.items()}
    every = np.any(list(masks.values()), axis=0)
    ys, xs = np.flatnonzero(every.any(1)), np.flatnonzero(every.any(0))
    if not len(ys):
        return {k: float('nan') for k in parts}
    cut = slice(max(ys[0] - 64, 0), ys[-1] + 65), slice(max(xs[0] - 64, 0), xs[-1] + 65)  # 64 px: as far as the blurs reach
    a, b = [cv2.GaussianBlur(g[cut].astype(np.float32), (0, 0), 1.5) for g in (ref, now)]
    a, b = [np.clip(g - cv2.GaussianBlur(g, (0, 0), 14), -40, 40) for g in (a, b)]
    out = {}
    for k, m in masks.items():
        x, y = a[m[cut]], b[m[cut]]
        if len(x) < 300:
            out[k] = float('nan')
            continue
        x, y = x - x.mean(), y - y.mean()
        out[k] = float((x * y).mean() / np.sqrt((x * x).mean() * (y * y).mean() + 1e-6))
    return out


def _alike(a, b, pose, seen):
    """{'red': how alike the second best of its four ribs looks in two grey pictures, where the paint was seen, 'blue': ..}; nan = too little paint to tell.
    Still HIVEs .75 and up, 12 deg off .62 at most (renders, warm and glare). The second best, because somebody may stand in front of the others"""
    a, b = [cv2.GaussianBlur(g.astype(np.float32), (0, 0), 1.5) for g in (a, b)]
    a, b = [np.clip(g - cv2.GaussianBlur(g, (0, 0), 14), -40, 40) for g in (a, b)]
    seen = np.unpackbits(np.frombuffer(bytes.fromhex(seen), np.uint8))[:N] > 0
    out = {}
    for i, c in enumerate(geom.COLORS):
        v = []
        for k in range(4 * i, 4 * i + 4):
            j = np.flatnonzero(seen & (RIB == k))
            if len(j) < 6:
                continue
            along = _D[j] / np.linalg.norm(_D[j], axis=1, keepdims=True) * .6
            m = _painted(pose, [geom.to_field(c, np.concatenate([_X[n] - d, _X[n] + d]), pose.tilt[c]) for n, d in zip(j, along)]) > 0
            x, y = a[m], b[m]
            if len(x) >= 150:
                x, y = x - x.mean(), y - y.mean()
                v.append(float((x * y).mean() / np.sqrt((x * x).mean() * (y * y).mean() + 1e-6)))
        out[c] = sorted(v)[-2] if len(v) > 1 else float('nan')
    return out


OWN = .7  # a pose without paint: at rest .89 and up in any light with 2 frames, .64 at 6 lux; 1.5 deg off is under it, half way 0
ALIKE = .7
STILL, ALIKE_STILL, OWN_STILL = .05, .95, .9  # in; 16 renders in 4 lights: 1 deg off rest (.44 in at the opening) .92 and .88 at most, still bursts .97 and .94 at least


def refine(imgs, pose, radii=(6, 5), color=None):
    """the same place, looked at again. ok only if the HIVE that is shot at (color; None = both) still hangs there at rest in the same tip state; else solve() again.
    Three witnesses: the picture from then, which CELL's paint is up, a new fit. Whoever says 'it moved' wins; none may talk another out of it"""
    imgs = [bgr(i) for i in imgs]
    use = [c for c in geom.COLORS if color in (None, c)]
    facts = getattr(pose, 'facts', {})
    now = tip(imgs[-1], pose)
    ups = {c: '?' if pose.up.get(c) == '?' else now[c][0] for c in geom.COLORS}

    def no(why, up=None):
        P = replace(pose, ok=False, why=why, up=dict(up or pose.up))
        P.ref, P.weak, P.facts = getattr(pose, 'ref', None), getattr(pose, 'weak', False), said
        return P

    said = facts
    hidden = [c for c in use if pose.up.get(c) == '?']
    if hidden:
        return no('the %s HIVE was too hidden: find the HIVE again' % hidden[0])
    if not getattr(pose, 'ref', None) or not facts.get('seen'):  # a pose made by hand: only the paint can tell
        P = _refine(imgs, pose, radii)
        if P.ok and any(P.up[c] == '?' for c in use):
            P.ok, P.why = False, UNSURE
        return P
    if any(facts['ref_up'][c] != pose.up[c] for c in use):
        return _tipped(imgs, pose, radii, use, now)
    ref = cv2.imdecode(np.frombuffer(pose.ref, np.uint8), cv2.IMREAD_GRAYSCALE)
    grey = cv2.cvtColor(np.mean(imgs[len(imgs) // 2:], axis=0).astype(np.uint8), cv2.COLOR_BGR2GRAY)  # the later half: while it tips the first pictures still show it at rest
    whole, d = _slid(ref, grey, pose)
    if .03 < whole < MAX_HALVES:
        grey = cv2.warpAffine(grey, np.array([[1, 0, -d[0]], [0, 1, -d[1]]]), grey.shape[::-1], borderMode=cv2.BORDER_REPLICATE)
    same = _alike(ref, grey, pose, facts['seen'])
    own = _own(ref, grey, pose)
    said = {**{k: v for k, v in facts.items() if k not in ('slid', 'note')}, 'went': round(whole, 2), 'own': {k: round(v, 2) for k, v in own.items()}, 'alike': {k: round(v, 2) for k, v in same.items()}}
    if pose.weak or any(now[c][0] == '?' for c in use):
        said['slid'] = said['went']  # worker.look reads this key as: only the picture vouches for it, the paint doesn't say which CELL is up
    if whole >= MAX_HALVES:
        return no('the laptop moved: ' + ('click the corners again' if pose.weak else 'find the HIVE again'))
    if any(now[c][0] not in ('?', pose.up[c]) for c in use):
        return no('the HIVE tipped', ups)
    if pose.weak:
        return no('somebody is in front, or the HIVE moved: click the corners again') if not (whole < MAX_HALVES and min(own[c] for c in use) >= OWN) else _kept(pose, said)
    if not all((same[c] if np.isfinite(same[c]) else own[c]) >= ALIKE for c in use):
        return no(UNSURE, ups)
    P = _refine(imgs, pose, radii)
    P.facts = said
    if P.why == 'the HIVE tipped':
        return P
    off = _far(_unpacked(facts.get('fit'), pose), P, use) if P.ok else 0.0
    if off >= MAX_HALVES:
        # in a grainy room the fit alone wobbles by .3 in. The picture the pose was made from is the more direct witness: neither the room nor the HIVE's own pixels moved. Never by an old or repeated picture
        pics = _sums(imgs)
        new = set(pics) - set(facts.get('pics', ()))
        new = pics[-1] in new and len(new) >= min(2, len(pics))  # a stuck camera sends one picture, or an old one
        if not (new and whole < STILL and all(same[c] >= ALIKE_STILL and own[c] >= OWN_STILL for c in use)):
            return no('the laptop moved: find the HIVE again' if whole >= .15 else UNSURE, ups)
        said['note'] = 'fit %.2f in off, picture still' % off
        return _kept(pose, said)
    if whole < .15 or not np.isfinite(whole) and all(same[c] >= .9 for c in use):
        return _kept(pose, said)
    if P.ok and any(P.up[c] == '?' for c in use):
        P.ok, P.why = False, UNSURE
    return P


UNSURE = 'the HIVE does not hang still, or somebody is in front of it'


def _packed(p):
    """the fit without clicks, of the pictures from then: the only one a later fit can be held against"""
    return [float(v) for v in (*np.ravel(p.R), *p.t, p.cal.f, p.cal.k1, *(p.tilt[c] for c in geom.COLORS))] if p.support else None


def _unpacked(v, pose):
    return pose if v is None else replace(pose, R=np.array(v[:9]).reshape(3, 3), t=np.array(v[9:12]), cal=replace(pose.cal, f=v[12], k1=v[13]), tilt=dict(zip(geom.COLORS, v[14:])))


def _far(a, b, use):
    return max(moved(a, replace(b, up=a.up), c) for c in use)


def _still(imgs, pose):
    """for worker.shift: the pose as it was, how far the picture went since, in, and how alike each HIVE's own pixels are"""
    ref = cv2.imdecode(np.frombuffer(pose.ref, np.uint8), cv2.IMREAD_GRAYSCALE)
    grey = cv2.cvtColor(np.mean([bgr(i) for i in imgs], axis=0).astype(np.uint8), cv2.COLOR_BGR2GRAY)
    return pose, _slid(ref, grey, pose)[0], _own(ref, grey, pose)


def _kept(pose, facts):
    P = replace(pose, why='')
    P.ref, P.weak, P.facts = pose.ref, pose.weak, facts
    return P


def _tipped(imgs, pose, radii, use, now):
    """after a tip the picture from then says nothing any more: the paint has to be clear, and the HIVE has to hang still from the first of these pictures to the last"""
    P = _refine(imgs, pose, radii)
    if not P.ok:
        return P
    F = Fit(P.R, P.t, P.cal.f, P.cal.k1, P.tilt, None, None, 0, 0, None, None, 0)
    F.rec = _look(imgs[-1], _white(imgs), F.R, F.t, F.f, F.k1, F.tilt)[0][None]
    a, b = [cv2.cvtColor(i, cv2.COLOR_BGR2GRAY) for i in (imgs[0], imgs[-1])]
    same = _alike(a, b, P, _seen(F))
    if not all(now[c][0] == pose.up[c] and now[c][1] >= .4 for c in use) or len(imgs) > 1 and not all(same[c] >= ALIKE for c in use):
        P.ok, P.why = False, UNSURE
        return P
    mean = cv2.cvtColor(np.mean(imgs, axis=0).astype(np.uint8), cv2.COLOR_BGR2GRAY)
    P.ref, P.weak = cv2.imencode('.jpg', mean, [cv2.IMWRITE_JPEG_QUALITY, 92])[1].tobytes(), False
    P.facts = {**P.facts, 'pics': _sums(imgs), 'fit': _packed(P), 'seen': _seen(F), 'ref_up': {c: 'scoring' if v > 0 else 'audience' for c, v in P.tilt.items()}}
    return P


def _refine(imgs, pose, radii):
    gains = np.tile(_white(imgs), (len(imgs), 1))
    c = pose.cal
    F = _fit(imgs, gains, pose.R, pose.t, c.f, c.k1, pose.tilt, c, radii)
    G = F and _with_legs(imgs, gains, F, c, np.mean(imgs, axis=0).astype(np.uint8))
    F = G[0] if G else F
    if F is None:
        return replace(pose, ok=False, why='lost the HIVE')
    P = _pose(F, c)
    P.cov, P.feet_px, P.margin = _cov(F, c)[:8, :8], pose.feet_px, pose.margin
    now = tip(imgs[-1], P)
    P.up = {k: '?' if pose.up.get(k) == '?' else v[0] for k, v in now.items()}
    if F.support < max(.7 * MIN_SUPPORT, .6 * pose.support) or (F.ribs >= .7 * MIN_SUPPORT).sum() < 3:
        P.why = 'too little of the HIVE is seen'
    elif F.rms > MAX_RMS:
        P.why = 'the drawing does not sit on the HIVE'
    elif any(P.up[k] not in ('?', pose.up[k]) for k in P.up):
        P.why = 'the HIVE tipped'
    P.ok = pose.ok and not P.why
    P.ref, P.weak, P.facts = getattr(pose, 'ref', None), False, getattr(pose, 'facts', {})
    return P


def tip(img, pose, gains=None):
    """which CELL is up with the camera where it was: {'red': ('scoring' | 'audience' | '?', margin), ...}"""
    img = bgr(img)
    gains = _white([img]) if gains is None else gains
    share = {}
    for sign in (1, -1):
        off = {c: abs(pose.tilt[c]) - 30 if (pose.tilt[c] > 0) == (sign > 0) else 0.0 for c in geom.COLORS}
        rec, _ = _look(img, gains, pose.R, pose.t, pose.cal.f, pose.cal.k1, {c: sign * (30 + off[c]) for c in geom.COLORS})
        asked = np.isfinite(rec[:, 0])
        good = asked & (rec[:, 1] > 0) & (np.abs(rec[:, 0]) < np.maximum(2.5, .35 * rec[:, 2]))
        for k, c in enumerate(geom.COLORS):
            m = asked & (_COL == k)
            share[c, sign] = good[m].mean() if m.sum() > 40 else 0.0
    out = {}
    for c in geom.COLORS:
        a, b = share[c, 1], share[c, -1]
        out[c] = ('scoring' if a > b else 'audience') if abs(a - b) >= MIN_MARGIN and max(a, b) >= .25 else '?', float(abs(a - b))
    return out


MIN_LEAD, MIN_OTHER = .17, .25  # somebody in front of a HIVE at rest: the other end leads by .14 at most (356 covered renders)


def hangs(imgs, pose, color):
    """for the live picture, camera where it was, no search: 'rest' = as in the picture the pose was made from, 'tipped' = still at the other end, 'moving' = neither and still going, '?' = can't tell.
    imgs: the last 1 to 4 pictures, oldest first; one alone never says 'tipped'"""
    imgs = [bgr(i) for i in imgs][-4:]
    home = (getattr(pose, 'facts', None) or {}).get('ref_up', {}).get(color)
    if not getattr(pose, 'ref', None) or home not in geom.ENDS or home != pose.up.get(color):
        return '?'
    ref = cv2.imdecode(np.frombuffer(pose.ref, np.uint8), cv2.IMREAD_GRAYSCALE)
    last = cv2.cvtColor(imgs[-1], cv2.COLOR_BGR2GRAY)
    own = _own(ref, last, pose, color)[color]
    if own >= OWN:
        return 'rest' if tip(imgs[-1], pose)[color][0] in ('?', home) else '?'
    if not own < .5 or len(imgs) < 2:
        return '?'
    away = replace(pose, tilt={**pose.tilt, color: -pose.tilt[color]})
    first = cv2.cvtColor(imgs[0], cv2.COLOR_BGR2GRAY)
    if not _own(ref, last, away, color)[color] < .5:  # nothing new where the CELL would hang now: somebody is in front
        return '?'
    still = _own(first, last, away, color)[color]
    if still < .5:
        return 'moving'
    if not still >= OWN:
        return '?'
    gains, k = np.tile(_white(imgs), (len(imgs), 1)), geom.COLORS.index(color)
    for radii in ((6, 5), (12, 6, 5)):  # the place is some px off at the end it was not made from: both ends get the same small fit
        F = [_fit(imgs, gains, pose.R, pose.t, pose.cal.f, pose.cal.k1, t, pose.cal, radii) for t in (pose.tilt, away.tilt)]
        a, b = [float(f.color[k]) if f is not None else 0.0 for f in F]
        if b >= MIN_OTHER and b - a >= MIN_LEAD:
            return 'tipped'
    return '?'


def vote(tips):
    """the last ten tip() answers -> {'red': 'scoring' | 'audience' | '?'}"""
    out = {}
    for c in geom.COLORS:
        s = sum((1 if t[c][0] == 'scoring' else -1) * t[c][1] for t in tips[-10:] if t[c][0] != '?')
        n = sum(t[c][0] != '?' for t in tips[-10:])
        out[c] = '?' if n < max(1, .4 * len(tips[-10:])) or abs(s) < .1 * n else 'scoring' if s > 0 else 'audience'
    return out


# ---------------------------------------------------------------- how sure

def jacobian(pose, X):
    """d(px) / d(rotation in the camera frame, t, ln f, k1): [n, 2, 8], the order of Pose.cov"""
    X, c = np.atleast_2d(np.asarray(X, float)), pose.cal
    U = X @ pose.R.T
    Y = U + pose.t
    z = 1 / Y[:, 2]
    a, b = Y[:, 0] * z, Y[:, 1] * z
    r2 = a * a + b * b
    d, o = 1 + c.k1 * r2, np.zeros_like(a)
    duv = c.f * np.array([[d + 2 * c.k1 * a * a, 2 * c.k1 * a * b], [2 * c.k1 * a * b, d + 2 * c.k1 * b * b]]).transpose(2, 0, 1)
    dY = np.array([[z, o, -a * z], [o, z, -b * z]]).transpose(2, 0, 1)
    G = duv @ dY
    S = np.array([[o, U[:, 2], -U[:, 1]], [-U[:, 2], o, U[:, 0]], [U[:, 1], -U[:, 0], o]]).transpose(2, 0, 1)  # w x U = S w
    ab = np.stack([a, b], -1)
    return np.concatenate([G @ S, G, (c.f * d[:, None] * ab)[..., None], (c.f * r2[:, None] * ab)[..., None]], 2)


def spread(pose, X):
    """sd of field points in the picture from the pose alone: px [n, 2, 2] covariance, and the same as in across the view (largest axis)"""
    J = jacobian(pose, X)
    C = J @ pose.cov @ J.transpose(0, 2, 1)
    _, z = geom.project(pose, np.atleast_2d(X))
    return C, np.sqrt(np.linalg.eigvalsh(C)[:, -1]) * z / pose.cal.f


def step(pose, d):
    """the pose moved by d in the order of Pose.cov"""
    return replace(pose, R=cv2.Rodrigues(np.asarray(d[:3], float))[0] @ pose.R, t=pose.t + d[3:6], cal=replace(pose.cal, f=pose.cal.f * float(np.exp(d[6])), k1=pose.cal.k1 + float(d[7])))


def draws(pose, n, rng):
    """poses as they could also be, for forecasts"""
    return [step(pose, d) for d in rng.multivariate_normal(np.zeros(8), pose.cov, n, method='svd')]


def learn(cal, poses):
    """focal and k1 of this webcam mode after some accepted poses"""
    good = [p for p in poses if p.ok]
    if not good:
        return cal
    w = np.array([1 / max(p.cov[6, 6], 1e-6) for p in good])
    lf = np.array([np.log(p.cal.f) for p in good])
    m = float((w * lf).sum() / w.sum())
    sd = max(np.sqrt(1 / w.sum()), float(np.sqrt((w * (lf - m) ** 2).sum() / w.sum() / max(len(good) - 1, 1))) if len(good) > 1 else 0, .005)
    k = np.array([p.cal.k1 for p in good])
    v = np.array([1 / max(p.cov[7, 7], 1e-7) for p in good])
    return replace(cal, f=float(np.exp(m)), f_sd=float(np.exp(m) * sd), k1=float((v * k).sum() / v.sum()), k1_sd=float(max(np.sqrt(1 / v.sum()), .004)), source='poses')


# ---------------------------------------------------------------- the drawing

def draw(img, pose, colour=None, thick=2):
    """the HIVE as the pose has it, over a copy of the picture: green = accepted, yellow = not sure, red = wrong, thin grey = a HIVE too hidden to say anything about"""
    col = {'green': (60, 220, 60), 'yellow': (0, 220, 255), 'red': (50, 50, 255)}[colour or ('green' if pose.ok else 'yellow' if pose.support >= .25 else 'red')]
    o = img.copy()

    def line(X, closed, th, col=col):
        uv, _ = geom.project(pose, X)
        if closed:
            uv = np.concatenate([uv, uv[:1]])
        for a, b in zip(uv[:-1], uv[1:]):
            if np.isfinite(a).all() and np.isfinite(b).all() and max(np.abs(a).max(), np.abs(b).max()) < 8000:
                cv2.line(o, *[tuple(int(round((v - .5) * 8)) for v in p) for p in (a, b)], col, th, cv2.LINE_AA, 3)

    for c in geom.COLORS:
        ink, wide = ((150, 150, 150), 1) if pose.up.get(c) == '?' else (col, thick)
        for e in geom.ENDS:
            s = 1 if e == 'scoring' else -1
            for r in geom.RIMS:
                g = geom.FIELD['rims'][r]
                for kind, th in (('outer_line', wide), ('inner_line', 1)):
                    q = np.array(g[kind])
                    line(geom.to_field(c, np.column_stack([q[:, 0], np.full(len(q), s * g['a']), q[:, 1]]), pose.tilt[c]), True, th, ink)
    for a, e, _, bar in BARS:
        for i in range(4):
            line(np.array([a[i], e[i]]), False, 1)
    return o
