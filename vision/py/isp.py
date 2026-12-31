"""Linear light in, webcam frame out: exposure, streaks, rolling shutter, flicker, noise, colour, NV12, compression.

Images are float32 RGB, linear, 1.0 = a white sheet in the scene's light. Output is uint8 BGR (what cv2.VideoCapture gives).
"""
from __future__ import annotations

from dataclasses import dataclass, field, replace
from typing import Callable, Sequence

import cv2
import numpy as np

PHOTONS_PER_LUX = 9.0e15  # visible photons / s / m2 per lux, white light at ~300 lm/W
LUMA = np.array([0.2126, 0.7152, 0.0722], np.float32)


# ---------------------------------------------------------------- light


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


# ---------------------------------------------------------------- moving things


@dataclass
class Mover:
    """A small thing that moves during the exposure. where(t) -> (x, y, radius) in px, t in seconds."""

    where: Callable
    rgba: np.ndarray  # linear, premultiplied, square, the ball touches the edges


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
    codec: str = "none"  # none | mjpeg
    quality: int = 85

    def electrons(self, lux, exposure):
        """Electrons in a green pixel looking at a white sheet."""
        plane = lux * self.lens / (4 * self.fnumber**2)
        return plane * (self.pixel_um * 1e-6) ** 2 * PHOTONS_PER_LUX * self.quantum * exposure

    def row_start(self, y):
        return np.asarray(y, float) / self.height * self.readout


def expose(bg, movers, cam: Camera, light: Light, exposure, t0=0.0, front=None, step_px=0.5):
    """What each pixel collects, relative to a steady light. front = (premultiplied rgb, alpha), e.g. the CELL's plastic."""
    h, w = bg.shape[:2]
    a = t0 + np.arange(h) / h * (cam.readout * h / cam.height)
    rows = light.rgb(a, a + exposure).astype(np.float32)[:, None, :]
    out = bg * rows
    for m in movers:
        _streak(out, bg, rows, m, a, exposure, light, step_px)
    if front is not None:
        rgb, alpha = front
        out = out * (1 - alpha[..., None]) + rgb * rows
    return out


def _streak(out, bg, rows, m, a, exposure, light, step_px):
    h, w = out.shape[:2]
    t_end = a[-1] + exposure
    probe = np.linspace(a[0], t_end, 33)
    path = np.array([m.where(t) for t in probe], float)
    length = np.hypot(np.diff(path[:, 0]), np.diff(path[:, 1])).sum()
    n = int(np.clip(np.ceil(length / step_px), 8, 4000))
    # a few steps per flicker period and per exposure too
    fast = max([l.hz for l in light.lamps if l.depth > 0] + [0.0])
    n = max(n, int(np.ceil((t_end - a[0]) * max(fast * 12, 8 / exposure))))
    edges = np.linspace(a[0], t_end, n + 1)
    mid = (edges[1:] + edges[:-1]) / 2
    lit = light.rgb(edges[:-1], edges[1:]).astype(np.float32)
    path = np.array([m.where(t) for t in mid], float)
    rmax = path[:, 2].max() + 2

    x0, x1 = int(max(np.floor(path[:, 0].min() - rmax), 0)), int(min(np.ceil(path[:, 0].max() + rmax) + 1, w))
    y0, y1 = int(max(np.floor(path[:, 1].min() - rmax), 0)), int(min(np.ceil(path[:, 1].max() + rmax) + 1, h))
    if x1 <= x0 or y1 <= y0:
        return
    got = np.zeros((y1 - y0, x1 - x0, 3), np.float32)
    hid = np.zeros_like(got)
    ra, rb = a[y0:y1], a[y0:y1] + exposure
    src = m.rgba.astype(np.float32)
    scale0 = None

    for k in range(n):
        x, y, r = path[k]
        open_ = np.clip(np.minimum(rb, edges[k + 1]) - np.maximum(ra, edges[k]), 0, None) / exposure
        lo, hi = int(max(np.floor(y - r - 2) - y0, 0)), int(min(np.ceil(y + r + 3) - y0, y1 - y0))
        cl, ch = int(max(np.floor(x - r - 2) - x0, 0)), int(min(np.ceil(x + r + 3) - x0, x1 - x0))
        if hi <= lo or ch <= cl or not open_[lo:hi].any():
            continue
        if scale0 is None or abs(r / scale0 - 1) > 0.02:
            size = max(int(round(2 * r)), 2)
            tex = cv2.resize(src, (size, size), interpolation=cv2.INTER_AREA if size < src.shape[0] else cv2.INTER_LINEAR)
            scale0 = r
        s = 2 * r / tex.shape[0]
        mat = np.float32([[s, 0, x - r - x0 - cl + (s - 1) / 2], [0, s, y - r - y0 - lo + (s - 1) / 2]])
        spr = cv2.warpAffine(tex, mat, (ch - cl, hi - lo), flags=cv2.INTER_LINEAR, borderValue=0)
        wt = open_[lo:hi, None, None].astype(np.float32) * lit[k]
        got[lo:hi, cl:ch] += spr[..., :3] * wt
        hid[lo:hi, cl:ch] += spr[..., 3:4] * wt
    part = out[y0:y1, x0:x1]
    # several movers: the later one hides the earlier in proportion
    still = np.maximum(rows[y0:y1], 1e-6)
    part *= 1 - hid / still
    part += got


# ---------------------------------------------------------------- sensor and processing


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


def untone(img8, contrast=0.35):
    """uint8 BGR photo -> linear RGB, the inverse of tone()."""
    lut = _tone_lut(contrast)
    inv = np.interp(np.arange(256) / 255, lut, np.linspace(0, 1, len(lut))).astype(np.float32)
    return inv[img8[..., ::-1]]


def to_nv12(rgb, matrix="601"):
    """Display RGB 0..1 -> Y (h, w) and UV (h/2, w/2, 2), 8 bit, limited range."""
    kr, kb = (0.299, 0.114) if matrix == "601" else (0.2126, 0.0722)
    l = np.array([kr, 1 - kr - kb, kb])
    m = np.array([l, (np.array([0, 0, 1]) - l) / (2 * (1 - kb)), (np.array([1, 0, 0]) - l) / (2 * (1 - kr))], np.float32)
    yuv = cv2.transform(rgb, m)
    y = yuv[..., 0]
    h, w = y.shape
    uv = cv2.resize(yuv[..., 1:], (w // 2, h // 2), interpolation=cv2.INTER_AREA)
    return np.clip(np.rint(16 + 219 * y), 0, 255).astype(np.uint8), np.clip(np.rint(128 + 224 * uv), 0, 255).astype(np.uint8)


def from_nv12(y, uv, matrix="601"):
    kr, kb = (0.299, 0.114) if matrix == "601" else (0.2126, 0.0722)
    h, w = y.shape
    c = (cv2.resize(uv.astype(np.float32), (w, h), interpolation=cv2.INTER_LINEAR) - 128) / 224
    y = (y.astype(np.float32) - 16) / 219
    cr, cb = 2 * (1 - kr), 2 * (1 - kb)
    kg = 1 - kr - kb
    m = np.float32([[1, cb, 0], [1, -kb * cb / kg, -kr * cr / kg], [1, 0, cr]]) * 255
    return cv2.convertScaleAbs(np.maximum(cv2.transform(cv2.merge([y, c[..., 0], c[..., 1]]), m), 0))


def _u16(x):
    return (np.clip(x, 0, 1) * 65535).astype(np.uint16)


def _colour_matrix(cam, wb):
    """Undoes the colour filters' overlap for the light the white balance believes in."""
    inv = np.linalg.inv(_ccm(cam.crosstalk).astype(float))
    sees = 1 / (np.array(wb, float) * np.array(cam.sensor_wb))
    lamp = np.maximum(inv @ sees, 0.05 * sees.max())
    fit = (inv * sees[None]) / lamp[:, None]
    m = (1 - cam.ccm_miss) * fit + cam.ccm_miss * inv
    return (m / m.sum(1, keepdims=True)).astype(np.float32)


def sensor(light_img, cam: Camera, lux, exposure, rng):
    """Collected light -> Bayer raw, 0..1 of full well after noise, RGGB."""
    h, w = light_img.shape[:2]
    x = light_img
    if cam.psf > 0:
        x = cv2.GaussianBlur(x, (0, 0), cam.psf)
    if cam.chromatic > 0:
        planes = [x[..., i] for i in range(3)]
        for i, s in ((0, 1 + cam.chromatic), (2, 1 - cam.chromatic)):
            m = np.float32([[s, 0, (1 - s) * w / 2], [0, s, (1 - s) * h / 2]])
            planes[i] = cv2.warpAffine(planes[i], m, (w, h), flags=cv2.INTER_LINEAR, borderMode=cv2.BORDER_REPLICATE)
        x = np.dstack(planes)
    if cam.vignette > 0:
        yy = np.linspace(-1, 1, h, dtype=np.float32)[:, None] * (h / w)
        xx = np.linspace(-1, 1, w, dtype=np.float32)[None, :]
        x = x * (1 - cam.vignette * (xx**2 + yy**2) / (1 + (h / w) ** 2))[..., None]
    x = cv2.transform(x, _ccm(cam.crosstalk)) * np.float32(cam.sensor_wb)

    raw = np.empty((h, w), np.float32)
    raw[0::2, 0::2] = x[0::2, 0::2, 0]
    raw[0::2, 1::2] = x[0::2, 1::2, 1]
    raw[1::2, 0::2] = x[1::2, 0::2, 1]
    raw[1::2, 1::2] = x[1::2, 1::2, 2]
    e = np.maximum(raw * cam.electrons(lux, exposure), 0)
    if e.mean() < 40:
        n = rng.poisson(e).astype(np.float32)
        sd = np.float32(cam.read_e)
    else:
        n = e
        sd = np.sqrt(e + cam.read_e**2)
    cv2.setRNGSeed(int(rng.integers(1 << 30)))
    n = n + cv2.randn(np.empty((h, w), np.float32), 0, 1) * sd
    n += rng.standard_normal((h, 1), np.float32) * cam.row_e
    return np.minimum(n, cam.full_well)


def develop(electrons_, cam: Camera, gain, wb, rng=None, last=None):
    """Bayer electrons -> display RGB 0..1. gain: electrons that give white = 1 / gain."""
    top = 2**cam.bits - 1
    ped = top * 0.0625
    dn = np.clip(np.rint(electrons_ * gain * (top - ped) + ped), 0, top)
    rgb = cv2.cvtColor((dn * (65535 // top)).astype(np.uint16), cv2.COLOR_BayerBG2RGB_EA)  # OpenCV names RGGB 'BG'
    rgb = (rgb.astype(np.float32) / (65535 // top) - ped) / (top - ped)
    rgb *= np.float32(wb)
    np.minimum(rgb, 1.0, out=rgb)
    rgb = cv2.transform(rgb, _colour_matrix(cam, wb))
    rgb = np.take(_tone_lut(cam.contrast), _u16(rgb))

    y = cv2.transform(rgb, LUMA[None])
    c = rgb - y[..., None]
    if cam.denoise > 0:
        sd = float(np.median(np.abs(y[1:, 1:] - y[:-1, 1:] - y[1:, :-1] + y[:-1, :-1]))) / 0.6745 / 2
        y = cv2.bilateralFilter(y, 5, max(3 * cam.denoise * sd, 1e-3), 1.5)
        c = cv2.GaussianBlur(c, (0, 0), 0.8 + min(60 * sd * cam.denoise, 3.0))
    if last is not None and cam.temporal > 0:
        ly, lc = last
        d = cv2.GaussianBlur(np.abs(y - ly), (0, 0), 1.5)
        k = (cam.temporal * np.clip(1.5 - d / 0.03, 0, 1)).astype(np.float32)
        y = y * (1 - k) + ly * k
        c = c * (1 - k[..., None]) + lc * k[..., None]
    keep = (y, c)
    if cam.sharpen > 0:
        y = y + cam.sharpen * np.clip(y - cv2.GaussianBlur(y, (0, 0), cam.sharpen_px), -0.12, 0.12)
    out = cam.black + (1 - cam.black) * (y[..., None] + cam.saturation * c)
    return np.clip(out, 0, 1).astype(np.float32), keep


class Webcam:
    """One camera over time: exposure, white balance and the denoiser's memory carry from frame to frame."""

    def __init__(self, cam=Camera(), seed=0, exposure=None, gain=None, wb=None, target=0.42, longest=None, max_gain=16.0,
                 mains_hz=0.0, speed=0.25):
        self.cam, self.rng = cam, np.random.default_rng(seed)
        self.locked = exposure is not None
        self.exposure = exposure if self.locked else 1 / 60
        self.gain = gain
        self.wb = None if wb is None else np.array(wb, float)
        self.wb_locked = wb is not None
        self.target, self.max_gain, self.speed = target, max_gain, speed
        self.longest = longest or 1 / cam.fps
        self.mains_hz = mains_hz
        self.last = None

    def base_gain(self):
        return 1 / self.cam.full_well

    def meter(self, light_img, light: Light):
        """Exposure and gain that put the mean at the target; whole mains half-periods when anti-flicker is on."""
        x = cv2.resize(light_img, (64, 36), interpolation=cv2.INTER_AREA)
        lin = float(np.interp(self.target, _tone_lut(self.cam.contrast), np.linspace(0, 1, 65536)))
        need = lin / max(float(np.minimum(x @ LUMA, 4.0).mean()), 1e-4)
        one = self.cam.electrons(light.lux, 1.0)
        t = need / (one * self.base_gain())
        if self.mains_hz:
            t = max(np.floor(t * self.mains_hz), 1) / self.mains_hz if t > 1 / self.mains_hz else t
        t = float(np.clip(t, 1e-4, self.longest))
        return t, float(np.clip(need / (one * t), self.base_gain(), self.base_gain() * self.max_gain * 8))

    def balance(self, light: Light, strength=0.9):
        w = light.white() ** strength
        s = np.array(self.cam.sensor_wb) * (_ccm(self.cam.crosstalk) @ w)
        g = 1 / s
        return g / g[1]

    def shoot(self, bg, movers=(), light=Light(), t0=0.0, front=None, nv12=False):
        cam = self.cam
        still = bg * np.float32(light.white())
        t, g = self.meter(still, light)
        if self.gain is None or self.last is None and not self.locked:
            self.gain = g if not self.locked else self.gain_for(still, light)
            self.exposure = self.exposure if self.locked else t
        elif not self.locked:
            self.exposure *= (t / self.exposure) ** self.speed
            self.gain *= (g / self.gain) ** self.speed
        want = self.balance(light)
        if self.wb is None:
            self.wb = want
        elif not self.wb_locked:
            self.wb = self.wb * (want / self.wb) ** (self.speed / 3)

        got = expose(bg, movers, cam, light, self.exposure, t0, front)
        e = sensor(got, cam, light.lux, self.exposure, self.rng)
        rgb, self.last = develop(e, cam, self.gain, self.wb, self.rng, self.last)
        y, uv = to_nv12(rgb, cam.matrix)
        if nv12:
            return y, uv
        out = from_nv12(y, uv, cam.matrix)
        if cam.codec == "mjpeg":
            opts = [cv2.IMWRITE_JPEG_QUALITY, cam.quality, cv2.IMWRITE_JPEG_SAMPLING_FACTOR, cv2.IMWRITE_JPEG_SAMPLING_FACTOR_420]
            out = cv2.imdecode(cv2.imencode(".jpg", out, opts)[1], cv2.IMREAD_COLOR)
        return out

    def gain_for(self, still, light):
        """Gain that puts the mean at the target with the exposure as it is (locked shutter, gain set once)."""
        x = cv2.resize(still, (64, 36), interpolation=cv2.INTER_AREA)
        lin = float(np.interp(self.target, _tone_lut(self.cam.contrast), np.linspace(0, 1, 65536)))
        need = lin / max(float(np.minimum(x @ LUMA, 4.0).mean()), 1e-4)
        g = need / self.cam.electrons(light.lux, self.exposure)
        return float(np.clip(g, self.base_gain(), self.base_gain() * self.max_gain * 8))


def h264(frames, crf=23, fps=30, preset="veryfast"):
    """Round trip through x264, for footage that was recorded (phones, YouTube). Needs PyAV."""
    import io

    import av

    buf = io.BytesIO()
    with av.open(buf, "w", "mp4") as f:
        s = f.add_stream("libx264", rate=fps, options={"crf": str(crf), "preset": preset})
        s.height, s.width = frames[0].shape[:2]
        s.pix_fmt = "yuv420p"
        for im in frames:
            f.mux(s.encode(av.VideoFrame.from_ndarray(im, "bgr24")))
        f.mux(s.encode())
    buf.seek(0)
    with av.open(buf) as f:
        return [fr.to_ndarray(format="bgr24") for fr in f.decode(video=0)]


# ---------------------------------------------------------------- randomisation


def random_light(rng, kind=None):
    kinds = ["garage", "gym", "sodium", "daylight", "door", "stage", "dark", "coloured"]
    kind = kind or str(rng.choice(kinds, p=[0.25, 0.25, 0.05, 0.1, 0.15, 0.05, 0.1, 0.05]))
    hz = float(rng.choice([120, 100], p=[0.8, 0.2]))
    u = rng.uniform

    def lamp(k, share=1.0, depth=None, shape=None):
        d = u(0, 0.45) if depth is None else depth
        tint = np.array(kelvin(k)) * np.exp(rng.normal(0, 0.04, 3))
        return Lamp(tuple(tint), share, hz, d if rng.random() < 0.6 or depth is not None else 0.0,
                    shape or str(rng.choice(["sine", "rect"])), 0.5, u())

    sun = Lamp(kelvin(u(5000, 9000)), 1.0)
    if kind == "garage":
        return kind, Light(float(np.exp(u(np.log(60), np.log(400)))), [lamp(u(2700, 6500))])
    if kind == "gym":
        return kind, Light(float(np.exp(u(np.log(200), np.log(1000)))), [lamp(u(3800, 5700))])
    if kind == "sodium":
        return kind, Light(u(80, 400), [lamp(2050, depth=u(0.5, 1.0), shape="rect")])
    if kind == "daylight":
        return kind, Light(float(np.exp(u(np.log(500), np.log(10000)))), [sun])
    if kind == "door":
        return kind, Light(float(np.exp(u(np.log(150), np.log(1500)))), [replace(sun, share=u(0.2, 0.8)), lamp(u(2700, 5000), u(0.2, 0.8))])
    if kind == "stage":
        return kind, Light(u(200, 2000), [Lamp(tuple(np.array(kelvin(u(3000, 6500))) * np.exp(rng.normal(0, 0.12, 3))), 1.0, u(400, 3000), u(0, 1.0), "pwm", u(0.2, 0.9), u())])
    if kind == "dark":
        return kind, Light(float(np.exp(u(np.log(5), np.log(50)))), [lamp(u(2500, 5000))])
    return kind, Light(u(50, 400), [Lamp(tuple(np.clip(np.exp(rng.normal(0, 0.5, 3)), 0.15, 3)), 1.0), lamp(4000, u(0.1, 0.8))])


def random_camera(rng, width=1920, height=1080):
    u = rng.uniform
    return Camera(width, height, 30.0, u(0.008, 0.032), u(1.1, 2.8), u(1.8, 2.8), 0.9, u(0.18, 0.3), float(np.exp(u(np.log(4000), np.log(12000)))),
                  u(1.2, 5.0), u(0, 1.0), 10, u(0.4, 1.6), u(0, 0.0012), u(0, 0.45), (u(0.45, 0.7), 1.0, u(0.5, 0.8)), u(0.05, 0.35),
                  u(0, 2.0), float(rng.choice([0, u(0.2, 0.8)])), u(0, 0.9), u(0, 0.06), u(0.8, 1.4), u(0, 2.0), u(0.7, 1.8), str(rng.choice(["601", "709"], p=[0.8, 0.2])),
                  str(rng.choice(["none", "mjpeg"])), int(rng.integers(55, 96)))
