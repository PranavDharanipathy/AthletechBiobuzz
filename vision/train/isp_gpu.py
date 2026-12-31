"""Lamps, exposure and the webcam of one scene; isp.glsl does the work. A white sheet at the HIVE is 1.0 in the traced picture.
The lamp, colour and sensor formulas come from vision/py/isp.py, which was checked against real footage (notes/lighting.md)."""
import math
from dataclasses import dataclass, field
from typing import Sequence
import numpy as np
from scenes import Z, srgb, unit

PHOTONS_PER_LUX = 9.0e15
LUMA = np.array([0.2126, 0.7152, 0.0722], np.float32)


@dataclass
class Lamp:
    rgb: tuple = (1.0, 1.0, 1.0)
    share: float = 1.0
    hz: float = 0.0  # twice the mains: 120 US, 100 EU; 0 = steady
    depth: float = 0.0  # percent flicker / 100: (max - min) / (max + min)
    shape: str = "sine"  # sine | rect (|sin|, magnetic ballast) | pwm
    duty: float = 0.5
    phase: float = 0.0

    def _wave(self, n=2048):
        p = (np.arange(n) + 0.5) / n
        if self.shape == "rect":
            w = np.abs(np.sin(np.pi * p))
        elif self.shape == "pwm":
            w = (p < self.duty).astype(float)
        else:
            w = 0.5 + 0.5 * np.sin(2 * np.pi * p)
        w = (w - w.min()) / (w.max() - w.min())
        lo = (1 - self.depth) / (1 + self.depth)
        w = lo + (1 - lo) * w
        return w / w.mean()

    def integral(self, t):
        """Integral of the relative brightness (mean 1) from 0 to t."""
        t = np.asarray(t, float)
        if self.hz <= 0 or self.depth <= 0:
            return t
        w = self._wave()
        c = np.concatenate([[0.0], np.cumsum(w)]) / len(w)
        p = t * self.hz + self.phase
        k = np.floor(p)
        return (k + np.interp(p - k, np.linspace(0, 1, len(c)), c)) / self.hz

    def mean(self, a, b):
        return (self.integral(b) - self.integral(a)) / (np.asarray(b, float) - a)


@dataclass
class Light:
    lux: float = 300.0
    lamps: Sequence[Lamp] = field(default_factory=lambda: [Lamp()])

    def rgb(self, a, b):
        """Mean light colour over [a, b] (arrays ok) -> (..., 3). Its long-run green is 1."""
        g = sum(l.share * l.rgb[1] for l in self.lamps)
        return sum(np.multiply.outer(l.mean(a, b) * l.share / g, np.array(l.rgb)) for l in self.lamps)

    def white(self):
        g = sum(l.share * l.rgb[1] for l in self.lamps)
        return np.array([sum(l.share * l.rgb[i] for l in self.lamps) / g for i in range(3)])


def kelvin(t):
    """Blackbody / daylight colour as linear sRGB with green 1 (Kim et al. 2002 locus, 1667-25000 K)."""
    t = float(np.clip(t, 1667, 25000))
    if t < 4000:
        x = -0.2661239e9 / t**3 - 0.2343589e6 / t**2 + 0.8776956e3 / t + 0.179910
    else:
        x = -3.0258469e9 / t**3 + 2.1070379e6 / t**2 + 0.2226347e3 / t + 0.240390
    if t < 2222:
        y = -1.1063814 * x**3 - 1.34811020 * x**2 + 2.18555832 * x - 0.20219683
    elif t < 4000:
        y = -0.9549476 * x**3 - 1.37418593 * x**2 + 2.09137015 * x - 0.16748867
    else:
        y = 3.0817580 * x**3 - 5.87338670 * x**2 + 3.75112997 * x - 0.37001483
    X, Z = x / y, (1 - x - y) / y
    m = np.array([[3.2406, -1.5372, -0.4986], [-0.9689, 1.8758, 0.0415], [0.0557, -0.2040, 1.0570]])
    c = np.maximum(m @ [X, 1.0, Z], 0.02)
    return tuple(c / c[1])


@dataclass
class Camera:
    width: int = 1920
    height: int = 1080
    fps: float = 30.0
    readout: float = 0.020  # first row's start to last row's start
    # sensor (a guess at a 2 MP laptop module, see lighting.md)
    pixel_um: float = 1.4
    fnumber: float = 2.0
    lens: float = 0.9
    quantum: float = 0.25  # green pixel: colour filter x quantum efficiency over the visible
    full_well: float = 6000.0
    read_e: float = 2.0
    row_e: float = 0.3
    bits: int = 10
    # lens
    psf: float = 0.7
    chromatic: float = 0.0005
    vignette: float = 0.25
    # colour
    sensor_wb: tuple = (0.55, 1.0, 0.65)
    crosstalk: float = 0.18
    ccm_miss: float = 0.3  # 0 = the colour matrix fits this light, 1 = always the daylight one
    # processing
    denoise: float = 1.0
    temporal: float = 0.0  # share of the last frame kept where nothing seems to move
    contrast: float = 0.35
    black: float = 0.0
    saturation: float = 1.1
    sharpen: float = 0.8
    sharpen_px: float = 1.0
    matrix: str = "601"
    
    def electrons(self, lux, exposure):
        """Electrons in a green pixel looking at a white sheet."""
        plane = lux * self.lens / (4 * self.fnumber**2)
        return plane * (self.pixel_um * 1e-6) ** 2 * PHOTONS_PER_LUX * self.quantum * exposure

    def row_start(self, y):
        return np.asarray(y, float) / self.height * self.readout


def _ccm(cross):
    m = np.full((3, 3), cross / 2, np.float32)
    np.fill_diagonal(m, 1 - cross)
    return m


def tone(x, contrast):
    """sRGB curve, then an S curve (Brooks et al. use the whole smoothstep; contrast 1 is that)."""
    x = np.clip(x, 0, 1)
    y = np.where(x <= 0.0031308, 12.92 * x, 1.055 * np.power(x, 1 / 2.4, where=x > 0, out=np.zeros_like(x)) - 0.055)
    return (1 - contrast) * y + contrast * (3 * y**2 - 2 * y**3)


_CURVES = {}


def _tone_lut(contrast):
    key = round(float(contrast), 4)
    if key not in _CURVES:
        _CURVES[key] = tone(np.linspace(0, 1, 65536, dtype=np.float32), key).astype(np.float32)
    return _CURVES[key]


def _colour_matrix(cam, wb):
    """Undoes the colour filters' overlap for the light the white balance believes in."""
    inv = np.linalg.inv(_ccm(cam.crosstalk).astype(float))
    sees = 1 / (np.array(wb, float) * np.array(cam.sensor_wb))
    lamp = np.maximum(inv @ sees, 0.05 * sees.max())
    fit = (inv * sees[None]) / lamp[:, None]
    m = (1 - cam.ccm_miss) * fit + cam.ccm_miss * inv
    return (m / m.sum(1, keepdims=True)).astype(np.float32)



KINDS = ("garage", "gym", "window", "coloured", "sodium", "dark", "washed", "glare", "half", "warm", "mirror", "plate", "backlight", "stripes", "flare", "clip", "gloss", "passing", "plain", "crinkle")
GLARE = KINDS[10:18] + ("crinkle",)       # each in strengths 1-3; random() below for a strength between
SHARE = (.10, .10, .07, .05, .15, .15, .10, .10, .05, .13) + (0,) * 10
LINE = np.array([2.75, .594, .02])          # 589 nm as linear sRGB
SEES = np.array([.62, .37, .01])            # how bright a colour is in that light


def tint(k, rng, s=.03):
    c = np.array(kelvin(k)) * np.exp(rng.normal(0, s, 3))
    return c / c[1]


def pick_exposure(rng):
    e = rng.choice([1 / 64, 1 / 128, 1 / 256, 1 / 512, 1 / 30], p=[.17, .42, .19, .07, .15])
    return float(e * np.exp(rng.normal(0, .06)))


def light(rng, S, cam, kind=None, lux=None, exposure=None, strength=None, kelvin_=None, cell=None):
    """adds the lamps to the scene; returns (look for the tracer, light dict for develop). strength 1-3 for a GLARE kind; cell = first glass quad of the CELL the glare is for"""
    own = np.random.default_rng(int(rng.integers(1 << 31)))     # what belongs to the room, not to the lamps
    kind = kind or str(rng.choice(KINDS, p=SHARE))
    if kind not in KINDS:
        raise ValueError(f"light {kind!r}: one of {KINDS}")
    u = rng.uniform
    glare = kind if kind in GLARE else None
    strength = float(strength or u(.7, 3.2)) if glare else 0.0
    lamps, env_share, env_t, narrow = int(rng.integers(1, 4)), u(.25, .6), None, 0.0
    logu = lambda a, b: float(np.exp(u(math.log(a), math.log(b))))
    lamp_t = tint(u(2700, 6500), rng)
    if kind == "garage":
        L = logu(60, 500)
    elif kind == "gym":
        L, lamp_t, lamps = logu(200, 1000), tint(u(3800, 5700), rng), int(rng.integers(3, 6))
    elif kind == "window":
        L, lamp_t, lamps, env_share = logu(300, 6000), tint(u(5000, 9000), rng), 1, u(.35, .7)
    elif kind == "coloured":
        L = logu(50, 500)
        lamp_t = np.clip(np.exp(rng.normal(0, .5, 3)), .15, 3)
        env_t = lamp_t ** u(.4, 1)
    elif kind == "sodium":
        L, narrow = logu(20, 400), u(.55, 1.0) if rng.random() < .75 else 1.0
        lamp_t = tint(u(2000, 2700), rng)
    elif kind == "dark":
        L, lamp_t, env_share = logu(4, 50), tint(u(2500, 6000), rng), u(.3, .8)
    elif kind == "washed":
        L = logu(150, 1500)
    elif kind == "warm":
        L, lamp_t = logu(30, 800), tint(kelvin_ or u(2400, 3300), rng)
    elif kind == "glare":
        L, env_share = logu(100, 1000), u(.15, .45)
    elif kind == "plain":
        L, lamp_t, env_share = 500.0, tint(u(4000, 5000), rng), .5
    elif glare:
        L, lamp_t, env_share = logu(150, 1200), tint(u(2900, 6500), rng), u(.3, .6)
    else:
        L, lamp_t, env_t, lamps, env_share = logu(150, 1500), tint(u(2700, 4200), rng), tint(u(5500, 9000), rng), 2, u(.4, .6)
    lux = lux or L
    env_t = lamp_t ** u(.6, 1) if env_t is None else env_t
    ref = np.array([72.0, 72, 48])
    w = rng.dirichlet(np.ones(lamps) * 2) * (1 - env_share)
    white = env_t * env_share
    for i in range(lamps):
        a = u(0, math.pi)
        lu, lv = float(rng.choice([24, 12, 48, 5])), float(rng.choice([1.5, 6, 12]))
        c = np.array([u(-30, 174), u(-30, 174), u(95, 230)])
        ax, ay = np.array([math.cos(a), math.sin(a), 0]), np.array([-math.sin(a), math.cos(a), 0])
        if kind in ("window", "half") and i == 0:      # a window or the open door: upright, from the side
            q = u(0, 2 * math.pi)
            c = np.array([72 + 170 * math.cos(q), 72 + 170 * math.sin(q), u(45, 90)])
            ax, ay, lu, lv = np.array([-math.sin(q), math.cos(q), 0]), Z, u(15, 50), u(20, 40)
        if (kind == "glare" or rng.random() < .12) and i == 0 and S.glass:      # mirrored by a panel into the lens
            for _ in range(20):
                g = S.glass[rng.integers(len(S.glass))]
                if g[15] != 1:
                    continue
                p = np.array(g[:3]) + np.array(g[4:7]) * u(-.8, .8) + np.array(g[8:11]) * u(-.8, .8)
                n = unit(np.cross(g[4:7], g[8:11]))
                d = unit(p - cam["pos"])
                r = d - 2 * (d @ n) * n
                if r[2] > .02 or kind == "glare" and r[2] > -.05:
                    c = p + r * u(70, 200)
                    n = unit(-r + rng.normal(0, .2, 3))
                    ax = unit(np.cross(n, Z + rng.normal(0, .1, 3)))
                    ay = np.cross(n, ax)
                    lu, lv = u(4, 40), u(3, 16)
                    break
        t = lamp_t * np.exp(rng.normal(0, .05, 3)) if i else lamp_t
        d = c - ref
        r2 = d @ d
        cl = max(abs(unit(np.cross(ax, ay)) @ d) / math.sqrt(r2), .15)
        e = w[i] * math.pi * r2 / (4 * lu * lv * cl * .55)      # .55: what a surface turned any which way gets of it
        e = min(e, 400.0 if kind != "glare" else 150.0)
        S.light(c, ax * lu, ay * lv, t * e)
        white = white + w[i] * t
    if kind == "half" and rng.random() < .5:
        white = env_t * env_share + lamp_t * (1 - env_share)
    exposure = exposure or pick_exposure(rng)
    u = own.uniform
    look = dict(envYaw=u(0, 1), envGain=env_share, envPitch=own.normal(0, .03), envTint=env_t, psf=u(.35, 1.4), inner=u(.6, 1.0), amb=.55, thru=u(.1, .45), field=71.2,
                floorCol=(*(srgb([.43, .43, .44]) * u(.5, 1.5)), 1), outCol=(*srgb(u(.25, .75) * np.array([1, u(.8, 1), u(.6, 1)])), float(own.choice([0, u(85, 260)]))),
                floorKind=(u(.15, .5), float(own.integers(32)) if own.random() < .6 else -1.0, u(.02, .06), u(.3, .9)), bg=float(np.exp(own.normal(math.log(.22), .4))))
    u = rng.uniform
    hz = float(rng.choice([120, 100], p=[.85, .15]))
    depth = 0.0 if kind in ("window",) else u(.5, 1) if kind == "sodium" else u(0, .45) if rng.random() < .7 else 0.0
    if rng.random() < .04:
        depth = 1.0
    share = 1 - env_share if kind in ("window", "half") else 1.0
    flick = Light(lux, [Lamp((1, 1, 1), share, hz, depth, str(rng.choice(["sine", "rect"])), .5, u()), Lamp((1, 1, 1), 1 - share + 1e-6)])
    lt = dict(kind=kind, lux=lux, exposure=exposure, white=white, narrow=narrow, flick=flick, strength=strength)
    if kind == "plain":         # ordinary light to compare with: no lamp in the picture, none mirrored in a sheet
        del S.lights[:]
        for _ in range(200):
            c = np.array([u(-60, 204), u(-60, 204), u(130, 230)])
            e = .5 * (1 - env_share) * math.pi * (c - ref) @ (c - ref) / (4 * 24 * 6 * .55)
            if len(S.lights) < 2 and not shows(S, cam, c, 30):
                S.light(c, np.array([24.0, 0, 0]), np.array([0, 6.0, 0]), lamp_t * e)
    if glare:
        add_glare(rng, S, cam, glare, strength, look, lt, cell)
    return look, lt


def shows(S, cam, c, room):
    """does the lens see a lamp at c, itself or in one of the CELLs' sheets, within `room` inches"""
    d = c - cam["pos"]
    z = d @ cam["Z"]
    if z > 0 and abs(d @ cam["X"]) < z * 1100 / cam["fx"] and abs(d @ cam["Y"]) < z * 700 / cam["fx"]:
        return True
    for g in S.glass[:28]:
        n = unit(np.cross(g[4:7], g[8:11]))
        for a in (-.9, 0, .9):
            for b in (-.9, 0, .9):
                p = np.array(g[:3]) + a * np.array(g[4:7]) + b * np.array(g[8:11])
                v = unit(p - cam["pos"])
                v = v - 2 * (v @ n) * n
                t = (c - p) @ v
                if t > 0 and np.linalg.norm(p + v * t - c) < room + .25 * t:
                    return True
    return False


def pane(rng, S, cam, cell, which=None):
    """a sheet of a CELL that faces the lens, a point on it and where a lamp must hang to be mirrored there"""
    first = [c for c in range(0, 28, 7) if cell is None or c == cell]
    if which is None and rng.random() < .85:        # just where the lens sees a ball fly in or lie
        f = first[int(rng.integers(len(first)))]
        b, op = np.array(S.glass[f][:12], float), np.array(S.glass[f + 5][:3], float)
        mid, x, a = b[:3], b[4:7], b[8:11]          # the CELL's floor: across, along the arm
        a = a if (mid + a - op) @ (mid + a - op) > (mid - a - op) @ (mid - a - op) else -a         # toward the opening
        n = unit(np.cross(x, a))
        n = n if n[2] > 0 else -n
        q = mid + x * rng.uniform(-.8, .8) + (a * rng.uniform(-.95, -.4) + n * rng.uniform(1.4, 4) if rng.random() < .55 else a * rng.uniform(-.6, 1.0) + n * rng.uniform(3, 11))
        d = unit(q - cam["pos"])
        for i in rng.permutation([f + 1, f + 2, f + 3, f + 4]):
            g = np.array(S.glass[i], float)
            m = unit(np.cross(g[4:7], g[8:11]))
            t = (g[:3] - cam["pos"]) @ m / (d @ m) if abs(d @ m) > .05 else -1
            p = cam["pos"] + d * t
            k = p - g[:3]
            if t > 0 and t < np.linalg.norm(q - cam["pos"]) and abs(k @ g[4:7]) < g[4:7] @ g[4:7] and abs(k @ g[8:11]) < g[8:11] @ g[8:11]:
                r = d - 2 * (d @ m) * m
                if r[2] > -.25:
                    return p, r
    for _ in range(60):
        i = int(rng.choice(first)) + int(rng.choice(which if which is not None else [1, 2, 3, 4, 5]))
        g = S.glass[i]
        p = np.array(g[:3]) + np.array(g[4:7]) * rng.uniform(-.7, .7) + np.array(g[8:11]) * rng.uniform(-.8, .5)
        n, d = unit(np.cross(g[4:7], g[8:11])), unit(p - cam["pos"])
        r = d - 2 * (d @ n) * n
        if abs(d @ n) > .15 and (which is not None or r[2] > -.03):
            return p, r
    return p, r


def add_glare(rng, S, cam, kind, k, look, lt, cell):
    """what really happens around a HIVE, k = 1 mild, 2 strong, 3 as bad as in the worst videos. All brightness against a white sheet at the HIVE = 1"""
    u, W = rng.uniform, lt["white"]
    if cell is None:            # an open CELL: what the balls fly to
        ups = [c for c in range(0, 28, 7) if S.glass[c][10] * S.glass[c + 1][2] > -1e9 and S.glass[c + 1][2] > 48]
        cell = int(rng.choice(ups)) if ups else None

    def lamp(p, r, dist, lu, lv, e, col=None, stripes=(0, 0)):
        c = p + r * dist
        n = unit(-r + rng.normal(0, .1, 3))
        ax = unit(np.cross(n, Z + rng.normal(0, .08, 3)))
        S.lights.append([*c, 0, *(ax * lu), stripes[0], *(np.cross(n, ax) * lv), stripes[1], *((W if col is None else col) * e), 0])

    def seen(want, p, r):
        """how bright a lamp must be so that its mirror image in a clear sheet at p is `want` white sheets"""
        d = unit(p - cam["pos"])
        c = math.sqrt(max((1 - d @ r) / 2, 1e-4))       # cos of the angle to the sheet
        f = .04 + .96 * (1 - c) ** 5
        return want / (2 * f / (1 + f))

    def weak(e, lu, lv, dist):
        """how much light the lamp may throw besides being mirrored: at most half a white sheet"""
        return min(e, .5 * math.pi * dist * dist / (4 * lu * lv))

    if kind in ("mirror", "passing"):
        look["hot"], n = 400.0, 1 if kind == "passing" else int(rng.integers(2, 5))
        for g in S.glass[:28]:
            g[14] = max(g[14], u(.05, .16))         # sheets that aren't flat: streaks and sparkle, as in every real picture
        for _ in range(n):
            p, r = pane(rng, S, cam, cell)
            dist, lu, lv = u(90, 190), u(5, 26), u(3, 14)
            lamp(p, r, dist, lu, lv, weak(seen((.3, 1.0, 5)[int(np.clip(round(k), 1, 3)) - 1] * u(.7, 2), p, r), lu, lv, dist))      # a bare tube straight on is about 7 white sheets
        if kind == "passing":           # somebody goes to and fro between that lamp and the CELL
            lo = max(min(dist * .5, (58 - p[2]) / r[2] if r[2] > .02 else 60), 14)
            at = p + r * lo
            side = unit(np.cross(r, Z))
            lt["passer"] = (at[:2], side[:2], float(u(28, 60)))
    elif kind == "crinkle":             # creased sheets under bare tubes: flecks all over the CELLs, some as big as a ball
        look["hot"], look["crinkle"] = 400.0, u(2.5, 6)
        for g in S.glass[:28]:
            g[14] = max(g[14], u(.06, .14))
        for _ in range(int(rng.integers(4, 9))):
            p, r = pane(rng, S, cam, cell)
            r = unit(r + rng.normal(0, .2, 3) + [0, 0, .15])
            dist, lu, lv = u(90, 190), u(10, 26), u(.8, 3)
            lamp(p, r, dist, lu, lv, weak(seen((.5, 1.6, 6)[int(np.clip(round(k), 1, 3)) - 1] * u(.7, 1.6), p, r), lu, lv, dist))
    elif kind == "plate":               # the white tag sheet and the CELL's floor throw a lamp back
        look["hot"], n = 120.0, 2
        for i in range(n):
            p, r = pane(rng, S, cam, cell, [0])
            r = np.array([r[0], r[1], abs(r[2])])
            dist, lu, lv = u(80, 170), u(12, 40), u(8, 20)
            lamp(p, r, dist, lu, lv, weak((6, 15, 45)[int(np.clip(round(k), 1, 3)) - 1], lu, lv, dist))
        lamp(np.array([72, 72, 58.0]), unit([u(-.3, .3), u(-.3, .3), 1]), 90, 14, 14, .55 * k * math.pi * 90 * 90 / (4 * 14 * 14))
        lt["over"] = 1 + .25 * k
    elif kind == "backlight":           # a window, an open door, a screen behind the HIVE
        look["hot"] = 80.0
        g = np.array([72, 72, 52.0]) if cell is None else np.array(S.glass[cell][:3])
        d = unit((g - cam["pos"]) * [1, 1, .35])
        side = unit(np.cross(d, Z))
        for i in range(int(rng.integers(1, 4))):
            c = g + d * u(95, 150) + side * rng.normal(0, 45) * (i > 0) + Z * u(-12, 22)
            e = (2.5, 6, 16)[int(np.clip(round(k), 1, 3)) - 1] * u(.8, 1.3)
            S.lights.append([*c, 0, *(side * u(22, 60)), 0, *(Z * u(20, 45)), 0, *(np.array(tint(u(5000, 8500), rng)) * e), 0])
        lt["veil"] = (.03, .09, .22)[int(np.clip(round(k), 1, 3)) - 1]
    elif kind == "stripes":             # low sun through blinds, across HIVE and floor
        look["hot"] = 60.0
        q, el = u(0, 6.28), u(.2, .8)
        r = np.array([math.cos(q) * math.cos(el), math.sin(q) * math.cos(el), math.sin(el)])
        e = (1.5, 4, 10)[int(np.clip(round(k), 1, 3)) - 1]
        lamp(np.array([72, 80, 45.0]), r, 900, 9, 9, e * math.pi * 900 * 900 / (4 * 81), np.array(tint(u(4300, 5600), rng)), (float(u(5, 26)), float(u(.3, .7))))
    elif kind == "flare":               # a lamp shines into the lens, in the picture or just outside
        a = rng.uniform(0, 6.28)
        near = rng.random() < .6
        x, y = 960 + math.cos(a) * u(300, 900) * (1 if near else 1.25), 540 + math.sin(a) * u(250, 480) * (1 if near else 1.5)
        amp = (.12, .4, 1.1)[int(np.clip(round(k), 1, 3)) - 1] * u(.8, 1.25)
        f = [[x, y, u(500, 1100), amp], [x, y, u(60, 160), 9 * amp]]
        for _ in range(int(rng.integers(2, 6))):      # ghosts on the line through the picture's middle
            m = u(-1.4, .7)
            f.append([960 + (x - 960) * m, 540 + (y - 540) * m, -u(18, 120), amp * u(.08, .5)])
        lt["flares"], lt["flareCol"] = np.array((f + [[0, 0, 1, 0]] * 8)[:8]), W * np.exp(rng.normal(0, .06, 3))
        lt["veil"] = .1 * amp
    elif kind == "clip":                # a spot on the CELL from the lens' side, exposure too long: white swallows the ball
        look["hot"] = 60.0
        r = unit(cam["pos"] - [72, 72, 50] + rng.normal(0, 30, 3) + [0, 0, 60])
        e = (1.2, 2.6, 6)[int(np.clip(round(k), 1, 3)) - 1]
        lamp(np.array([72, 80, 55.0]), r, 170, 9, 9, e * math.pi * 170 * 170 / (4 * 81))
        lt["over"] = 1 + .45 * k
    elif kind == "gloss":               # shiny balls under small hard lamps
        look["hot"], look["gloss"], look["sharp"] = 250.0, .04 + .05 * k, 3.0
        for _ in range(3):
            r = unit([rng.normal(), rng.normal(), u(.5, 2)])
            lamp(np.array([72, 80, 50.0]), r, 150, 4, 4, .8 * k * math.pi * 150 * 150 / (4 * 16) / 3)
        lt["over"] = 1 + .15 * k


def module(rng):
    u = rng.uniform
    return Camera(pixel_um=u(1.1, 2.4), fnumber=u(1.8, 2.8), quantum=u(.18, .3), full_well=float(np.exp(u(math.log(4000), math.log(12000)))), read_e=u(1.2, 5), row_e=u(0, .35), vignette=u(0, .45),
                      sensor_wb=(u(.45, .7), 1.0, u(.5, .8)), crosstalk=u(.05, .35), ccm_miss=u(0, .8), denoise=u(.7, 2.6), temporal=u(.2, .8) if rng.random() < .4 else 0.0, contrast=u(0, .8), black=u(0, .06),
                      saturation=u(.95, 1.7), sharpen=u(0, 1.4), sharpen_px=u(.7, 1.8))


def camera_settings(rng, light, sampling=None, quality=None, balance=None):
    """the webcam: one random module, processing and JPEG; everything but the gain (that needs the picture)"""
    c = module(rng)
    kind = light["kind"]
    if kind == "washed":
        c.contrast *= .4
        c.saturation = rng.uniform(.5, 1.0)
    N = light["narrow"]
    M = (1 - N) * np.eye(3) + N * np.outer(LINE, SEES)
    white = M @ light["white"]
    white = white / white[1]
    strength = rng.uniform(.75, 1.0) if rng.random() < (.55 if kind == "warm" else .75) else rng.uniform(0, .8)
    strength = strength if balance is None else balance        # 1 = white balance right for this lamp, 0 = set for daylight
    s = np.array(c.sensor_wb) * (_ccm(c.crosstalk) @ white ** strength)
    wb = np.clip(s[1] / s, .35, 3.6 if N < .5 else rng.uniform(2, 5))
    return dict(cam=c, M=M, wb=wb, ccm=_colour_matrix(c, wb), q=quality or int(np.clip(rng.normal(80, 10), 60, 95)), s=sampling or int(rng.choice([422, 420], p=[.7, .3])),
                target=rng.uniform(.4, .66), wash=rng.uniform(.1, 1) if kind == "washed" else 0.0, veil=(rng.uniform(.02, .25) if kind == "washed" else rng.exponential(.01)) + light.get("veil", 0.0),
                max_gain=float(np.exp(rng.uniform(math.log(40), math.log(260)))))


def expose(light, st, mean, gain=None):
    """mean: linear RGB of the metered picture (under lights of 1.0). Returns the uniforms of glsl"""
    c = st["cam"]
    E = c.electrons(light["lux"], light["exposure"])
    veil = st["veil"] * light["white"]
    m = np.minimum(st["M"] @ np.asarray(mean) + st["M"] @ veil, 4.0)
    y = float(((_ccm(c.crosstalk) @ m) * c.sensor_wb * st["wb"]) @ LUMA)
    lin = float(np.interp(st["target"], _tone_lut(c.contrast), np.linspace(0, 1, 65536)))
    want = lin / max(y * E, 1e-3) * (1 + 2.2 * st["wash"]) * light.get("over", 1.0)
    g = float(np.clip(want, 1 / c.full_well, st["max_gain"] / c.full_well)) if gain is None else gain
    mid = .18 / g
    sd = float(.86 * math.sqrt(mid + c.read_e ** 2 + c.row_e ** 2) * g)     # noise in a mid grey patch, display units
    up = dict(lightMat=st["M"].T, veil=st["M"] @ veil, swb=c.sensor_wb, electrons=E, vign=c.vignette, cross_=c.crosstalk, readE=c.read_e, rowE=c.row_e, well=c.full_well, gain=g, top=1023.0,
              frame=(1920.0, 1080.0), ccm=st["ccm"].T, wb=st["wb"], contrast=c.contrast, sdY=max(3.5 * c.denoise * sd, 1e-3), sdC=.8 + min(70 * sd * c.denoise, 3.2), temporal=c.temporal,
              sharpen=c.sharpen, sharpenPx=c.sharpen_px, sat=c.saturation, black=c.black, washOut=.55 * st["wash"], flares=light.get("flares", np.zeros((8, 4))), flareCol=light.get("flareCol", (0, 0, 0)))
    return up, sd * 255


def rows(light, readout, t0, y0, n):
    """the lamps' brightness over n rows from y0, relative to steady light"""
    a = t0 + (y0 + np.arange(n)) / 1080 * readout
    v = light["flick"].rgb(a, a + light["exposure"])
    return (v / light["flick"].white()).astype("f4")
