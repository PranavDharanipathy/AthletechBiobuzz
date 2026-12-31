"""The camera without a camera: files played through a pretend DirectShow device, pretend COM objects with real vtables, real ffmpeg on files."""
import ctypes as ct
import os
import shutil
import tempfile
import unittest
from fractions import Fraction
from pathlib import Path

os.environ['SHOTCAM_CAMERA_OFF'] = '1'  # whatever goes wrong in here, the real one stays shut

import av
import cv2
import numpy as np

import setup
from shotcam import cam, camcheck, camctl
from shotcam.types import H, W, Frame

CLIPS = Path(__file__).resolve().parents[1] / 'data' / 'videos' / 'raw'
TMP = Path(tempfile.gettempdir()) / 'shotcam-test'
TMP.mkdir(exist_ok=True)
LAMP, ROWS = 120, 0.0185


class Time:
    def __init__(self, t=5000.0):
        self.t = t

    def now(self):
        return self.t

    def sleep(self, s):
        self.t += max(s, 1e-4)


def room(seed=0):
    """a workshop-like picture in linear light: walls, boards, white plates, red and blue bars"""
    r = np.random.default_rng(seed)
    im = np.full((H, W, 3), 0.18, 'f4')
    for _ in range(260):
        x, y, w, h = r.integers(0, W), r.integers(0, H), r.integers(20, 260), r.integers(12, 160)
        cv2.rectangle(im, (int(x), int(y)), (int(x + w), int(y + h)), [float(v) for v in r.uniform(0.03, 0.55) * r.uniform(0.7, 1.3, 3)], -1)
    cv2.rectangle(im, (700, 300), (1250, 420), (0.85, 0.85, 0.85), -1)
    cv2.rectangle(im, (700, 520), (1250, 560), (0.05, 0.05, 0.6), -1)
    return cv2.GaussianBlur(im, (0, 0), 1.2)


ROOM = room()
HALF = cv2.resize(ROOM, (W // 2, H // 2), interpolation=cv2.INTER_AREA)  # the pretend camera draws at half size: 4 times as fast


class Camera:
    """a webcam as DirectShow shows it. Everything that can go wrong is a parameter"""

    def __init__(self, clock, fps=30.0, light=1.0, formats=('mjpeg',), device_stamps=True, jitter=0.0005, delay=0.03, late=0.0, copies=(), drops=(), bad_pts=(), no_pts=(), broken=(),
                 away=(), silent=(), refuse=(), auto_fps=False, gain='linear', flicker=0.0, zoom=None, size=(W, H), effects=None, seed=0,
                 scene=None, kelvin=None, lies=(), limits=None, ranges=None, sun=None, black=0.0, busy=0.0, flip=None, stride=0, clock_rate=1.0, zero=None, stuck=False, big=True, big_fps=None):
        self.__dict__.update({k: v for k, v in locals().items() if k != 'self'})
        self.r, self.pool, self.opened, self.t0 = np.random.default_rng(seed), {}, [], clock.now()
        self.noise = [self.r.normal(0, 1, HALF.shape).astype('f4') for _ in range(3)]
        self.effects = dict(effects or {})
        self.RANGE = {**self.RANGE, **(ranges or {})}
        self.scene = HALF if scene is None else scene
        self.reset()

    def reset(self):
        self.set = dict(exposure=[-5, True], gain=[20, False], white_balance=[4600, True], backlight=[1, False], powerline=[3, False], priority=[1, False], zoom=[100, False])
        self.start = {k: list(v) for k, v in self.set.items()}

    RANGE = dict(exposure=(-11, -2, 1, -6, True), gain=(0, 100, 1, 0, False), white_balance=(2800, 6500, 10, 4600, True), backlight=(0, 2, 1, 1, False), powerline=(0, 3, 1, 2, False),
                 priority=(0, 1, 1, 0, False), zoom=(100, 400, 1, 100, False))

    # settings, as camctl.Dshow

    def read(self, k):
        if k not in self.set or k in self.refuse and self.gain == 'none':
            return None
        lo, hi, st, d, auto = self.RANGE[k]
        return dict(value=self.set[k][0], auto=self.set[k][1], min=lo, max=hi, step=st, default=d, can_auto=auto)

    def write(self, k, v, auto=False):
        if k not in self.set or k in self.refuse:
            return False
        if v is not None and self.limits and k in self.limits:
            v = min(v, self.limits[k])  # its range said more
        if v is None and k == 'white_balance' and not auto and self.set[k][1] and self.kelvin:
            v = int(1e6 / (1e6 / 6000 + .7 * (1e6 / self.kelvin - 1e6 / 6000)))  # its own choice, right by 70 %
        self.set[k] = [self.set[k][0] if v is None else v, auto]
        return True

    def true(self, k):
        """what the sensor really does, whatever reads back"""
        return self.start[k] if k in self.lies else self.set[k]

    def effect(self, k, off=False):
        if off and k in self.effects:
            self.effects[k] = 0
        return self.effects.get(k)

    def ctl(self, name):
        return self

    def close(self):
        pass

    # pictures

    def light_now(self):
        e, auto = self.true('exposure')
        g = self.true('gain')[0]
        amp = {'linear': 1 + g / 100 * 15, 'db': 10 ** (g / 100 * 30 / 20), 'none': 1.0}[self.gain]
        if auto:
            e = -5
        return e, 2.0 ** (e + 7) * amp * self.light * (self.sun(self.clock.now() - self.t0) if self.sun else 1.0), amp

    def jpeg(self, i):
        e, k, amp = self.light_now()
        z = self.zoom(self.clock.now() - self.t0) if self.zoom else 1.0
        tint = 0.0
        if self.kelvin:
            v, auto = self.true('white_balance')
            v = 1e6 / (1e6 / 6000 + .7 * (1e6 / self.kelvin - 1e6 / 6000)) if auto else v
            tint = (1e6 / self.kelvin - 1e6 / v) / 250  # ln red against blue
        key = (e, round(k, 4), i % 6, round(z, 3), round(tint, 3))
        if key not in self.pool:
            im = self.scene * k
            if tint:
                im = im * np.exp(np.array([-tint / 2, 0, tint / 2], 'f4'))
            h, w = im.shape[:2]
            if self.flicker:
                T, y = 2.0 ** e, np.arange(h)[:, None, None] / h * ROWS
                left = np.sinc(LAMP * T)
                im = im * (1 + self.flicker * left * np.cos(2 * np.pi * LAMP * (y + T / 2) + 0.7)).astype('f4')
            if z != 1:
                im = cv2.warpAffine(im, np.float32([[z, 0, w / 2 * (1 - z)], [0, z, h / 2 * (1 - z)]]), (w, h))
            cv2.circle(im, (150 + 68 * (i % 6), 350 - 30 * (i % 6)), 7, (0.05 * k, 0.6 * k, 0.75 * k), -1)
            full = 600 * 2.0 ** (e + 7) * self.light / max(k, 1e-9)  # electrons at white
            im = im + self.noise[i % 3] * np.sqrt(np.maximum(im, 0) / max(full, 1e-6) + (2 / max(full, 1e-6)) ** 2)
            im = cv2.resize(camctl.display(im).astype('u1'), (W, H))
            self.pool[key] = cv2.imencode('.jpg', im, [1, 88])[1].tobytes()
        return self.pool[key]

    def names(self):
        now = self.clock.now() - self.t0
        return ['ASUS IR camera'] + ([] if any(a <= now < b for a, b in self.away) else ['ASUS FHD webcam'])

    def open(self, name, how):
        self.opened.append((how, round(self.clock.now() - self.t0, 2)))
        if name not in self.names():
            raise OSError('Could not find video device')
        if self.clock.now() - self.t0 < self.busy:
            raise OSError('[Errno 5] I/O error')
        if not self.big and not how.endswith('-720'):
            raise OSError('Could not set video options')
        if how.endswith('-720') and self.formats[0] == 'mjpeg' and self.size == (W, H):
            return Device(self, 'mjpeg', None, (1280, 720), self.fps)
        self.clock.sleep(0.4)
        if how == 'ffmpeg':
            if 'mjpeg' not in self.formats:
                raise OSError('ffmpeg: could not set video options')
            return Device(self, 'mjpeg', None)
        f = self.formats[0]
        if f == 'none':
            raise OSError('[Errno 5] I/O error')
        return Device(self, 'mjpeg', 'yuvj422p') if f == 'mjpeg' else Device(self, 'rawvideo', f)


class Device:
    """what AvDevice offers. Pictures are taken at t0 + i / fps and can be had later"""

    def __init__(self, c, codec, pix, size=None, fps=None):
        self.c, self.codec, self.pix, (self.w, self.h), self.fps = c, codec, pix, size or c.size, fps or c.big_fps or c.fps
        self.i, self.since = int((c.clock.now() - c.t0 - 0.35) * self.fps), c.clock.now() - c.t0  # some waited while it opened
        self.last, self.held, self.ready = None, None, 0.0
        self.shut = False

    def read(self):
        c, now = self.c, self.c.clock.now()
        rel = now - c.t0
        if self.shut or any(a <= rel < b for a, b in c.away):
            raise OSError('[Errno 5] I/O error')
        if any(a <= rel < b for a, b in c.silent):
            self.i = int(rel * self.fps)
            return None
        if self.held is None:
            while True:
                self.i += 1
                if self.i not in c.drops:
                    break
            i = self.i
            taken = c.t0 + i / self.fps
            self.ready = max(self.ready, taken + c.delay + c.r.exponential(0.001) + (c.r.uniform(0, 0.05) if c.r.random() < c.late else 0))
            self.held = i, taken
        if now < self.ready:
            return None
        (i, taken), self.held = self.held, None
        c.truth[len(c.truth)] = taken
        if i in c.copies and self.last:
            data = self.last
        else:
            data = c.jpeg(i)
        if i in c.broken:
            data = data[:len(data) // 3]
        self.last = data
        if taken - c.t0 < c.black:
            data = cv2.imencode('.jpg', np.zeros((H, W, 3), 'u1'))[1].tobytes()
        if (self.w, self.h) != (W, H) and (self.w, self.h) == (1280, 720) or c.flip and self.since < c.flip <= rel:
            data = cv2.imencode('.jpg', cv2.resize(cv2.imdecode(np.frombuffer(data, 'u1'), 1), (1280, 720)))[1].tobytes()
        c.sent.append(taken)
        pts = (taken - c.t0) * c.clock_rate + (c.zero if c.zero is not None else c.t0 - 4000) + c.r.normal(0, c.jitter)
        if c.stuck:
            pts = 12.5
        if not c.device_stamps or i in c.no_pts:
            pts = None
        elif i in c.bad_pts:
            pts += c.r.choice([-7.0, 0.4, 3.0, -0.04])
        if self.codec != 'mjpeg':
            data = raw(cv2.imdecode(np.frombuffer(data, 'u1'), 1), self.pix, c.stride)
        return data, pts

    def close(self):
        self.shut = True


def raw(im, pix, stride=0):
    if pix == 'bgr24':
        return im[::-1].tobytes()
    if pix == 'yuyv422':
        return cv2.cvtColor(im, cv2.COLOR_BGR2YUV_YUY2).tobytes()
    y = cv2.cvtColor(im, cv2.COLOR_BGR2YUV_I420)
    if pix == 'nv12':
        y = np.concatenate([y[:H], np.stack([y[H:H * 5 // 4].ravel(), y[H * 5 // 4:].ravel()], 1).reshape(H // 2, W)])
        if stride:  # padded rows, and the height filled up to 1088
            a, b = np.full((1088, stride), 7, 'u1'), np.full((544, stride), 200, 'u1')
            a[:H, :W], b[:H // 2, :W] = y[:H], y[H:]
            return a.tobytes() + b.tobytes()
    return y.tobytes()


def live(c, **kw):
    c.truth, c.sent = {}, []
    return cam.LiveCam(open=c.open, names=c.names, ctl=c.ctl, effects=lambda n: {k: c.effect(k, True) for k in camctl.EFFECTS}, clock=c.clock, threads=False, **kw)


def collect(lc, s):
    out, end = [], lc.clock.now() + s
    while lc.clock.now() < end:
        f = lc.read(0.2)
        if f:
            out.append(f)
    return out


def errors(frames, c):
    """ms off the truth, a constant taken out"""
    sent = np.array(c.sent)
    e = np.array([f.t - sent[np.argmin(np.abs(sent + c.delay - f.t))] for f in frames])
    return (e - np.median(e)) * 1e3


class Times(unittest.TestCase):
    def play(self, pts, arrive):
        s = cam.Stamps()
        return np.array([s.add(p, a)[0] for p, a in zip(pts, arrive)]), s

    def made(self, n=900, jitter=0.002, late=0.0, drop=0.0, ppm=80, seed=0):
        r = np.random.default_rng(seed)
        k = np.arange(n)[r.random(n) >= drop]
        true = 100 + k / 29.97
        a = true + 0.02 + r.exponential(jitter, len(k)) + np.where(r.random(len(k)) < late, r.uniform(0, 0.05, len(k)), 0)
        return r, true, np.maximum.accumulate(a) + np.arange(len(k)) * 1e-6, true * (1 + ppm * 1e-6) - 77

    def spread(self, t, true, skip=60):
        e = (t - true)[skip:]
        return np.abs(e - np.median(e)).max() * 1e3

    def test_device_times_ignore_late_delivery(self):
        r, true, a, pts = self.made(late=0.1, drop=0.03)
        t, s = self.play(pts, a)
        self.assertLess(self.spread(t, true), 1.5)
        self.assertTrue((np.diff(t) > 0).all())

    def test_missing_and_mad_device_times(self):
        r, true, a, pts = self.made()
        pts = list(pts)
        bad = set(r.choice(np.arange(100, 880), 60, replace=False))
        for i in bad:
            pts[i] = [None, float('nan'), 0.0, pts[i] + 0.6, pts[i] - 5, pts[i] + 900][i % 6]
        t, s = self.play(pts, a)
        good = np.array([i for i in range(60, len(t)) if i not in bad])
        e = t - true
        e -= np.median(e[60:])
        self.assertLess(np.abs(e[good]).max() * 1e3, 2)
        self.assertLess(np.abs(e[60:]).max() * 1e3, 12)

    def test_device_clock_set_back(self):
        r, true, a, pts = self.made()
        pts = pts.copy()
        pts[400:] -= 50
        t, s = self.play(pts, a)
        self.assertLess(self.spread(t[420:], true[420:], 0), 3)

    def test_jittery_device_times_are_put_on_the_line(self):
        r, true, a, pts = self.made()
        t, s = self.play(pts + r.normal(0, 0.005, len(pts)), a)
        e = (t - true)[90:]
        self.assertLess(np.std(e) * 1e3, 2.5)

    def test_burst_with_arrival_times_only(self):
        """late frames, holes: looking both ways puts them back"""
        for seed in range(5):
            r, true, a, _ = self.made(n=90, late=0.08, seed=seed)
            t = cam.restamp(a)
            self.assertLess(self.spread(t, true, 0), 2, seed)

    def test_no_rhythm_no_line(self):
        a = np.sort(np.random.default_rng(0).uniform(0, 3, 90))
        np.testing.assert_array_equal(cam.restamp(a), a)

    def test_other_rates(self):
        for fps in (15, 24, 25, 60):
            true = 5 + np.arange(400) / fps
            t, s = self.play([None] * 400, true + np.random.default_rng(1).exponential(0.001, 400))
            self.assertLess(self.spread(t, true, 80), 9, fps)


class Copies(unittest.TestCase):
    def pic(self, im, q=90):
        return cam.small(cv2.imencode('.jpg', im, [1, q])[1].tobytes())

    def test_ball_in_a_still_clean_room_is_no_copy(self):
        base = camctl.display(ROOM).astype('u1')
        a, b = base.copy(), base.copy()
        cv2.circle(a, (400, 700), 12, (40, 200, 220), -1)
        cv2.circle(b, (470, 660), 12, (40, 200, 220), -1)
        d = cv2.absdiff(self.pic(a), self.pic(b))
        self.assertLess(d.mean(), 0.05)  # DESIGN's rule alone would call it a copy
        self.assertFalse(cam.same(self.pic(a), self.pic(b)))

    def test_same_picture_packed_again(self):
        base = camctl.display(ROOM).astype('u1')
        self.assertTrue(cam.same(self.pic(base), self.pic(base)))
        again = cv2.imdecode(cv2.imencode('.jpg', base, [1, 95])[1], 1)
        self.assertTrue(cam.same(self.pic(base, 95), self.pic(again, 95)))

    def test_broken(self):
        j = cv2.imencode('.jpg', camctl.display(ROOM).astype('u1'))[1].tobytes()
        for x in (b'', j[:5000], j[1:], j[:-2]):
            self.assertIsNone(cam.small(x))
        self.assertEqual(cam.small(j + b'\0' * 30).shape, (H // 8, W // 8))

    def test_jpeg_without_huffman_tables(self):
        """many webcams leave the standard tables out"""
        j = cv2.imencode('.jpg', camctl.display(ROOM).astype('u1'), [1, 88, cv2.IMWRITE_JPEG_OPTIMIZE, 0])[1].tobytes()
        i, out = 2, j[:2]
        while j[i + 1] != 0xDA:
            n = int.from_bytes(j[i + 2:i + 4], 'big') + 2
            out += b'' if j[i + 1] == 0xC4 else j[i:i + n]
            i += n
        out += j[i:]
        self.assertLess(len(out), len(j))
        np.testing.assert_array_equal(cam.small(out), cam.small(j))

    def test_raw_formats(self):
        im = camctl.display(ROOM).astype('u1')
        for pix in ('nv12', 'yuv420p', 'yuyv422', 'bgr24'):
            back = cv2.imdecode(np.frombuffer(cam.to_jpeg(raw(im, pix), pix, W, H), 'u1'), 1)
            self.assertLess(np.abs(back.astype(int) - im).mean(), 2.5, pix)
        self.assertIsNone(cam.to_jpeg(b'123', 'nv12', W, H))
        self.assertIsNone(cam.to_jpeg(b'123', 'p010le', W, H))


class Live(unittest.TestCase):
    def test_plain(self):
        c = Camera(Time(), late=0.05, drops=range(100, 104))
        with live(c) as lc:
            fs = collect(lc, 8)
            self.assertGreater(len(fs), 180)
            self.assertLess(np.abs(errors(fs, c)).max(), 2.5)
            self.assertEqual({f.stamp for f in fs}, {'device'})
            self.assertIn(fs[50].jpeg, c.pool.values())  # untouched
            t = np.diff([f.t for f in fs])
            self.assertAlmostEqual(t.max(), 5 / 30, delta=0.004)  # the hole stays
            self.assertEqual([x.state for x in lc.health()], [0])
            self.assertEqual([h for h, _ in c.opened], ['dshow'])

    def test_infrared_camera_is_never_taken(self):
        self.assertEqual(camctl.pick(['ASUS IR camera', 'OBS Virtual Camera', 'ASUS FHD webcam']), 'ASUS FHD webcam')
        self.assertIsNone(camctl.pick(['ASUS IR camera']))
        self.assertEqual(camctl.pick(['HP 5MP Camera', 'HP IR Camera']), 'HP 5MP Camera')
        self.assertEqual(camctl.pick(['a', 'USB cam'], 'usb'), 'USB cam')

    def test_copies_and_broken_ones(self):
        c = Camera(Time(), light=0.1, copies=range(90, 150, 5), broken=(160, 161))  # bright enough, not washed out
        with live(c) as lc:
            fs = collect(lc, 7)
            self.assertEqual(sum(f.copy for f in fs), 12)
            self.assertEqual(lc.info['bad'], 2)
            self.assertLess(np.abs(errors(fs, c)).max(), 2.5)

    def test_bad_and_missing_stamps(self):
        c = Camera(Time(), bad_pts=range(100, 200, 9), no_pts=range(104, 200, 9), jitter=0.001)
        with live(c) as lc:
            e = errors(collect(lc, 8), c)
            self.assertLess(np.quantile(np.abs(e), 0.9), 2.5)
            self.assertLess(np.abs(e).max(), 12)

    def test_no_stamps_at_all(self):
        c = Camera(Time(), device_stamps=False)
        with live(c) as lc:
            fs = collect(lc, 6)
            self.assertEqual({f.stamp for f in fs}, {'arrival'})
            self.assertEqual([x.name for x in lc.health()], ['camera', 'stamps'])

    def test_raw_listed_first_ffmpeg_gets_the_jpeg(self):
        c = Camera(Time(), formats=('nv12', 'mjpeg'))
        with live(c) as lc:
            self.assertTrue(collect(lc, 3))
            self.assertEqual((lc.info['via'], lc.info['codec']), ('ffmpeg', 'mjpeg'))

    def test_only_raw(self):
        c = Camera(Time(), formats=('nv12',))
        with live(c) as lc:
            fs = collect(lc, 3)
            self.assertEqual((lc.info['via'], lc.info['pix']), ('dshow', 'nv12'))
            self.assertEqual(cv2.imdecode(np.frombuffer(fs[0].jpeg, 'u1'), 1).shape, (H, W, 3))

    def test_wrong_size_or_nonsense_format(self):
        for kw in (dict(size=(1440, 1080)), dict(formats=('gray10le',)), dict(formats=('none',))):
            c = Camera(Time(), **kw)
            with live(c) as lc:
                self.assertEqual(collect(lc, 5), [])
                h = lc.health()[0]
                self.assertEqual((h.state, h.say), (2, 'No picture from the webcam'))
                self.assertTrue(h.cure)
                self.assertGreater(len(c.opened), 3)  # still trying

    def test_away_and_back(self):
        c = Camera(Time(), away=[(6, 9)])
        with live(c) as lc:
            collect(lc, 2)
            lc.controls(dict(powerline=2, exposure=-7, gain=30))
            collect(lc, 4)
            c.reset()
            seen = []
            for _ in range(20):
                collect(lc, 0.1)
                seen.append(lc.health()[0].state)
            self.assertEqual(seen[-1], 2)
            fs = collect(lc, 6)
            self.assertGreater(len(fs), 90)
            self.assertEqual(lc.info['opened'], 2)
            self.assertEqual((c.set['exposure'], c.set['gain'][0], c.set['powerline'][0]), ([-7, False], 30, 2))
            self.assertLess(np.abs(errors(fs, c)).max(), 2.5)
            self.assertEqual(lc.health()[0].state, 0)
            n = [f.n for f in fs]
            self.assertEqual(n, sorted(set(n)))

    def test_silent_camera_is_opened_again(self):
        c = Camera(Time(), silent=[(5, 9.5)])
        with live(c) as lc:
            collect(lc, 14)
            self.assertGreaterEqual(lc.info['opened'], 2)
            self.assertEqual(lc.health()[0].state, 0)

    def test_dim_camera_drops_to_15(self):
        c = Camera(Time(), fps=15.0)
        with live(c) as lc:
            collect(lc, 5)
            h = lc.health()[0]
            self.assertEqual(h.state, 1)  # goes on: there will be no other camera at the field
            self.assertIn('only', h.say)
        c = Camera(Time(), fps=8.0)
        with live(c) as lc:
            collect(lc, 5)
            self.assertEqual(lc.health()[0].state, 2)

    def test_covered_lens_and_opening(self):
        c = Camera(Time(), light=1e-5)
        with live(c) as lc:
            self.assertEqual([(x.state, x.say) for x in lc.health()], [(1, 'Opening the webcam')])
            collect(lc, 4)
            self.assertIn('The picture is black', [x.say for x in lc.health()])
        c = Camera(Time(), light=0.004)  # dark, but a room
        with live(c) as lc:
            collect(lc, 4)
            self.assertEqual([x.say for x in lc.health()], ['Webcam runs'])

    def test_not_allowed(self):
        with self.assertRaises(camctl.CameraOff):
            cam.open_real('ASUS FHD webcam', 'dshow')
        with self.assertRaises(camctl.CameraOff):
            camctl.Dshow('ASUS FHD webcam')
        with self.assertRaises(camctl.CameraOff):
            camctl.Effects('ASUS FHD webcam')
        with cam.LiveCam() as lc:
            self.assertIsNone(lc.read(0.3))
            self.assertIn('not allowed', lc.info['why'])
        self.assertEqual(camcheck.main(['--check']), 2)

    def test_windows_that_hangs(self):
        with self.assertRaises(TimeoutError):
            cam.aside(cam.Clock.sleep, 3, limit=0.1)
        with self.assertRaises(ZeroDivisionError):
            cam.aside(lambda: 1 / 0)
        c = Camera(Time())

        def never(name):
            raise TimeoutError('no answer')

        c.truth, c.sent = {}, []
        with cam.LiveCam(open=c.open, names=c.names, ctl=c.ctl, effects=never, clock=c.clock, threads=False) as lc:
            self.assertTrue(collect(lc, 3))
            self.assertEqual([x.state for x in lc.health()], [0])

    def test_real_threads(self):
        c = Camera(cam.Clock, late=0.05)
        for i in range(6):
            c.jpeg(i)
        c.truth, c.sent, c.t0 = {}, [], cam.Clock.now()
        with cam.LiveCam(open=c.open, names=c.names, ctl=c.ctl, effects=lambda n: {}, clock=cam.Clock) as lc:
            fs = collect(lc, 4)
            self.assertGreater(len(fs), 50)
            self.assertLess(np.quantile(np.abs(errors(fs, c)), 0.9), 4)
        self.assertFalse(any(t.is_alive() for t in lc.threads))


class FirstStart(unittest.TestCase):
    """the camera's first run is at the field, with nobody who knows cameras: each thing that may fail or lie, and the way on"""

    def start(self, first=2, **kw):
        c = Camera(Time(), **{'light': 0.35, **kw})
        lc = live(c)
        self.addCleanup(lc.close)
        t = c.clock.now()
        while not lc.out and c.clock.now() - t < 20:
            lc._turn()
        got = lc.settle()
        self.assertLess(c.clock.now() - t, 32)
        lc.out.clear()
        fs = collect(lc, 3)
        self.assertGreater(len(fs), 35)
        self.assertEqual(cv2.imdecode(np.frombuffer(fs[-1].jpeg, 'u1'), 1).shape, (H, W, 3))
        self.assertTrue(all(h.say and (h.cure or not h.state) for h in lc.health()))
        self.assertLess(max(h.state for h in lc.health()), 2)
        return c, lc, got, fs

    def say(self, lc):
        return [h.name for h in lc.health() if h.state]

    def test_all_right(self):
        c, lc, got, fs = self.start()
        self.assertEqual(self.say(lc), [])
        self.assertEqual((got['metered']['why'], got['metered']['exposure'], lc.info['exposure_s']), ('good', -7, (1 / 128, 'set')))

    def test_only_720(self):
        c, lc, got, fs = self.start(big=False)
        self.assertEqual((lc.info['via'], self.say(lc)), ('dshow-720', ['size']))
        self.assertLess(np.abs(errors(fs, c)).max(), 2.5)

    def test_1080_too_slow_720_fast(self):
        c, lc, got, fs = self.start(big_fps=10.0)
        self.assertEqual((lc.info['via'], self.say(lc)), ('dshow-720', ['size']))
        self.assertGreater(len(fs), 80)

    def test_slow_whatever_it_does(self):
        c, lc, got, fs = self.start(fps=15.0)
        self.assertEqual((lc.info['via'], self.say(lc)), ('dshow', ['camera']))

    def test_raw_with_padding(self):
        plain = self.start(formats=('nv12',))[3]
        for stride in (1920, 1984, 2048):
            c, lc, got, fs = self.start(formats=('nv12',), stride=stride)
            a, b = (cv2.imdecode(np.frombuffer(f[-1].jpeg, 'u1'), 1) for f in (plain, fs))
            self.assertLess(np.abs(a.astype(int)[700:] - b[700:]).mean(), 12, stride)
            self.assertLess(abs(a[-40:].mean() - b[-40:].mean()), 4, stride)

    def test_layout(self):
        self.assertEqual(cam.layout(W * H * 3 // 2, W, H, 1.5), (W, H))
        self.assertEqual(cam.layout(2048 * H * 3 // 2, W, H, 1.5), (2048, H))
        self.assertEqual(cam.layout(1920 * 1088 * 3 // 2, W, H, 1.5), (1920, 1088))
        self.assertEqual(cam.layout(4096 * H, W, H, 2), (4096, H))
        self.assertIsNone(cam.layout(1000, W, H, 1.5))
        self.assertIsNone(cam.layout(1280 * 720 * 3 // 2, W, H, 1.5))

    def test_first_pictures_black(self):
        c, lc, got, fs = self.start(black=4.0)
        self.assertEqual((got['metered']['why'], self.say(lc)), ('good', []))

    def test_another_program_has_it(self):
        c, lc, got, fs = self.start(busy=6.0)
        self.assertEqual(self.say(lc), [])
        c = Camera(Time(), busy=99)
        with live(c) as lc:
            collect(lc, 5)
            self.assertIn('Close the other program', lc.health()[0].cure)

    def test_format_changes_while_it_runs(self):
        c = Camera(Time(), flip=5.0, light=0.35)
        with live(c) as lc:
            collect(lc, 4)
            collect(lc, 4)
            self.assertEqual(lc.info['opened'], 2)
            self.assertGreater(len(collect(lc, 2)), 50)

    def test_strange_device_clocks(self):
        for kw, kind in ((dict(zero=0.0), 'device'), (dict(clock_rate=1.01), 'arrival'), (dict(clock_rate=2.0), 'arrival'), (dict(clock_rate=1000.0), 'arrival'), (dict(stuck=True), 'arrival')):
            c = Camera(Time(), light=0.35, **kw)
            with live(c) as lc:
                collect(lc, 14)
                fs = collect(lc, 6)
                self.assertEqual(lc.info['stamp'], kind, kw)
                self.assertLess(np.quantile(np.abs(errors(fs, c)), 0.95), 6, kw)
                self.assertGreater(len(fs), 170)

    def test_exposure_ranges_that_mean_nothing(self):
        for q in ((0, 0, 0, 0, True), (1, 10000, 1, 156, True), (-3, 5, 1, 0, True), (5, -5, 1, 0, True)):
            c, lc, got, fs = self.start(ranges=dict(exposure=q))
            self.assertEqual((got['metered']['why'], self.say(lc), lc.info['auto']), ('refused', ['exposure'], True), q)
            self.assertEqual(lc.info['exposure_s'][1], 'guess')
            self.assertTrue(c.set['exposure'][1])

    def test_short_exposure_range(self):
        c, lc, got, fs = self.start(ranges=dict(exposure=(-9, -5, 1, -6, True)))
        self.assertEqual((got['metered']['exposure'], self.say(lc)), (-7, []))

    def test_gain_ends_earlier_than_it_says(self):
        c, lc, got, fs = self.start(light=0.06, limits=dict(gain=40))
        self.assertEqual((c.set['gain'][0], got['metered']['gain']), (40, 40))
        self.assertIn(got['metered']['why'], ('dim', 'dark'))

    def test_controls_that_lie(self):
        c, lc, got, fs = self.start(lies=('exposure',))
        self.assertEqual(self.say(lc), ['exposure'])
        c, lc, got, fs = self.start(lies=('gain',), light=0.1)
        self.assertIn(got['metered']['why'], ('dim', 'dark', 'good'))
        c, lc, got, fs = self.start(lies=('white_balance',), kelvin=3000)
        lc.settle(plates=White.PLATE)
        self.assertEqual((lc.info['white']['why'], self.say(lc)), ('does nothing', ['white']))

    def test_nothing_can_be_set(self):
        c, lc, got, fs = self.start(refuse=('exposure', 'gain', 'white_balance', 'backlight', 'powerline', 'priority', 'zoom'))
        self.assertEqual(self.say(lc), ['exposure', 'white'])

    def test_zoomed_in(self):
        c = Camera(Time(), light=0.35)
        c.set['zoom'] = [140, False]
        with live(c) as lc:
            collect(lc, 2)
            lc.settle()
            self.assertEqual(c.set['zoom'][0], 100)


def with_light(what, k=1.0):
    """the room with something bright in it, HALF size, 1 = white"""
    a = HALF.copy()
    if what == 'lamp':
        cv2.circle(a, (150, 60), 45, (60, 60, 60), -1)
    elif what == 'window':
        cv2.rectangle(a, (640, 40), (900, 300), (12, 12, 12), -1)
    elif what == 'sheen':  # a half-mirrored lamp over the CELL
        m = np.zeros(a.shape[:2], 'f4')
        cv2.ellipse(m, (480, 300), (70, 50), 0, 0, 360, 1, -1)
        a += cv2.GaussianBlur(m, (0, 0), 5)[..., None] * k
    elif what == 'mirror':
        cv2.line(a, (430, 300), (530, 312), (40, 40, 40), 24)
    return a


ZONE = [np.array([[760, 440], [1160, 440], [1160, 760], [760, 760]], float), np.array([[300, 1000], [900, 200], [1100, 500]], float)]


class Highlights(unittest.TestCase):
    def go(self, zone=ZONE, **kw):
        c = Camera(Time(), **{'light': 0.35, **kw})
        with live(c) as lc:
            collect(lc, 2)
            got = lc.settle(zone=zone)
            hot = lc.colour().max(2) >= camctl.BURNT
            return c, got['metered'], [float(hot[z].mean()) for z in camctl.zone_mask(hot.shape, None, zone)]

    def plain(self, **kw):
        """the meter as it was: no lamps, no zone"""
        c = Camera(Time(), **{'light': 0.35, **kw})
        with live(c) as lc:
            collect(lc, 2)
            s = lc.settler()
            s.colour, s._find_lamps = lambda: None, lambda best: 0.0
            return s.run()['metered']

    def test_ordinary_light_ends_where_it_always_did(self):
        for light in (0.03, 0.1, 0.35, 0.8, 2.0):
            a, b = self.plain(light=light), self.go(light=light)[1]
            self.assertEqual((a['exposure'], a['gain']), (b['exposure'], b['gain']), light)
            self.assertNotIn('spared', b)

    def test_burnt_cell_is_saved(self):
        for k in (0.6, 1.0, 1.6):
            a, (c, b, hot) = self.plain(scene=with_light('sheen', k)), self.go(scene=with_light('sheen', k))
            self.assertGreater(b['burnt_before'], 0.02)
            self.assertLess(max(hot), 0.02, (k, b))
            self.assertLess(b['p95'], a['p95'])
            self.assertGreater(b['p95'], 100)

    def test_strong_mirror_image_over_the_cell(self):
        """with the room behind it 4 to 4.8 times white, the most a dark picture saves (camctl.SAVED): done when it covers the CELL, a small one isn't worth that"""
        white = float(np.percentile(cv2.cvtColor(HALF, cv2.COLOR_BGR2GRAY), 95))
        lost, small = with_light('sheen', 9 * white), HALF.copy()
        self.assertGreater(self.go(scene=lost)[1]['p95'], 140)  # nothing brings that back: no dark picture for it
        c, b, hot = self.go(scene=with_light('sheen', 3.6 * white))
        self.assertGreater(b['burnt_before'], 0.05)
        self.assertLess(max(hot), 0.35 * b['burnt_before'], b)
        cv2.rectangle(small, (470, 290), (482, 296), (4.0, 4.0, 4.0), -1)
        a, d = self.plain(scene=small), self.go(scene=small)[1]
        self.assertEqual((a['exposure'], a['gain']), (d['exposure'], d['gain']))

    def test_lamp_or_window_has_no_say(self):
        a = self.plain()
        for what in ('lamp', 'window', 'mirror'):
            b = self.go(scene=with_light(what))[1]
            self.assertLess(abs(np.log2(camctl.linear(b['p95']) / camctl.linear(a['p95']))), 0.4, (what, b))
            self.assertEqual(b['exposure'], a['exposure'])
            self.assertLess(abs(b['gain'] - a['gain']), 6, (what, a, b))

    def test_dark_room_with_a_big_window_before_the_hive_is_found(self):
        """the whole picture is metered then: a window over 13, 25 or 35 % of it must not leave the HIVE black"""
        dark = HALF * 0.25
        want = self.plain(scene=dark)['p95']
        for w in (260, 480, 680):
            a = dark.copy()
            a[:270, 960 - w:] = 9.0
            c = Camera(Time(), light=0.35, scene=a)
            with live(c) as lc:
                collect(lc, 2)
                m = lc.settle()['metered']
                room = float(np.percentile(lc.pic[70:], 95))  # below the window
            self.assertGreater(camctl.linear(room) / camctl.linear(want), 0.6, (w, m, room, want))

    def test_no_hunting(self):
        for name, sun, moves in (('steady', None, 0), ('cloud for a second', lambda t: 0.6 if 24 < t < 25 else 1.0, 0), ('a little darker', lambda t: 0.85 if t > 20 else 1.0, 0), ('lamp off', lambda t: 0.4 if t > 20 else 1.0, 1),
                                 ('sun comes in', lambda t: 3.0 if t > 20 else 1.0, 1)):
            c = Camera(Time(), light=0.35, sun=sun)
            with live(c) as lc:
                collect(lc, 2)
                lc.settle(zone=ZONE)
                self.assertLess(c.clock.now() - c.t0, 19)
                was, n = (list(c.set['exposure']), list(c.set['gain'])), 0
                while c.clock.now() - c.t0 < 60:
                    collect(lc, 3)
                    n += lc.settle(zone=ZONE)['metered']['why'] != 'kept'
                self.assertEqual(n, moves, name)
                self.assertEqual((c.set['exposure'], c.set['gain']) == was, not moves, name)

    def test_the_zone_found_later(self):
        for what, moves in ((None, False), ('sheen', True)):
            c = Camera(Time(), light=0.35, scene=with_light(what))
            with live(c) as lc:
                collect(lc, 2)
                lc.settle(box=None)  # the HIVE isn't found yet
                self.assertEqual(lc.settle(zone=ZONE)['metered']['why'] != 'kept', moves, what)
                self.assertEqual(lc.settle(zone=ZONE)['metered']['why'], 'kept', what)

    def test_a_person_is_no_reason(self):
        c = Camera(Time(), light=0.35)
        with live(c) as lc:
            collect(lc, 2)
            lc.settle(zone=ZONE)
            c.scene = HALF.copy()
            cv2.rectangle(c.scene, (300, 100), (520, 540), (0.02, 0.02, 0.03), -1)
            c.pool.clear()
            collect(lc, 1)
            self.assertEqual(lc.settle(zone=ZONE)['metered']['why'], 'kept')


class White(unittest.TestCase):
    PLATE = [np.array([[710, 310], [1240, 310], [1240, 410], [710, 410]], float)]

    def test_kelvin_of_the_room_is_found_and_locked(self):
        for k in (2900, 3200, 4000, 5000, 6300):
            c = Camera(Time(), light=0.35, kelvin=k)
            with live(c) as lc:
                collect(lc, 2)
                w = lc.settle()['white']
                self.assertTrue(w['ok'], w)
                self.assertFalse(c.set['white_balance'][1])
                self.assertLess(abs(1e6 / c.set['white_balance'][0] - 1e6 / k), 90, (k, w))  # the room's grey things: only a clear mistake counts
                before, why = c.set['white_balance'][0], lc.settle(zone=ZONE, plates=self.PLATE)['metered']['why']
                w = lc.info['white']
                self.assertTrue(w['ok'] and w['plates'], w)
                self.assertEqual(why == 'kept', c.set['white_balance'][0] == before, (k, w))  # whoever compares pictures must hear of it
                self.assertLess(abs(1e6 / c.set['white_balance'][0] - 1e6 / k), 35, (k, w))
                n = c.set['white_balance'][0]
                self.assertEqual(lc.settle(zone=ZONE, plates=self.PLATE)['metered']['why'], 'kept')
                self.assertEqual(c.set['white_balance'][0], n)

    def test_blue_light_never_flips_to_the_other_end(self):
        c = Camera(Time(), light=0.35, scene=HALF * np.array([2.2, 1, 0.5], 'f4'), kelvin=6500)
        with live(c) as lc:
            collect(lc, 2)
            lc.settle()
            self.assertGreaterEqual(c.set['white_balance'][0], 5500)

    def test_the_hives_plates_count_more_than_the_room(self):
        """a room full of wood under white light: the plates say it's right, the grey things say it's warm"""
        wood = HALF * np.array([0.55, 0.9, 1.3], 'f4')
        plate = np.array([[700, 300], [1250, 300], [1250, 420], [700, 420]], float)
        wood[150:210, 350:625] = 0.85
        c = Camera(Time(), light=0.35, kelvin=5000, scene=wood)
        with live(c) as lc:
            collect(lc, 2)
            lc.settle()
            lc.settle(zone=ZONE, plates=[plate])
            self.assertTrue(lc.info['white']['plates'])
            self.assertLess(abs(1e6 / c.set['white_balance'][0] - 200), 35, lc.info['white'])

    def test_right_already_is_left_alone(self):
        c = Camera(Time(), light=0.35, kelvin=5900)
        with live(c) as lc:
            collect(lc, 2)
            w = lc.settle()['white']
            self.assertEqual((w['why'], w['from']), ('right already', w['value']))


class Glare(unittest.TestCase):
    BOX = (560, 160, 1024, 896)

    def pic(self, a, k=0.6):
        return cv2.resize(camctl.display(a * k).astype('u1'), (W, H))

    def test_nothing(self):
        g = camctl.glare([self.pic(HALF)], self.BOX)
        self.assertEqual((g['say'], g['cure'], g['spots']), ('', '', []))

    def test_each_kind(self):
        veil = with_light('lamp') + 0.25 * np.exp(-((np.arange(960)[None, :, None] - 150) ** 2 + (np.arange(540)[:, None, None] - 60) ** 2) / 2 / 330 ** 2).astype('f4') + 0.06
        for a, kind, place, word in ((veil, 'lens', 'top left', 'shade'), (with_light('mirror'), 'mirror', 'middle', 'one step to the side'), (with_light('window'), 'behind', 'right', 'curtain')):
            g = camctl.glare([self.pic(a)], self.BOX)
            self.assertEqual(g['kind'], kind, g)
            self.assertIn(place, g['where'])
            self.assertIn(word, g['cure'])
            self.assertTrue(g['spots'])
            for x0, y0, x1, y1, how in g['spots']:
                self.assertTrue(0 <= x0 < x1 <= W and 0 <= y0 < y1 <= H and 0 < how <= 1)

    def test_lamp_outside_the_balls_place_is_nobodys_business(self):
        g = camctl.glare([self.pic(with_light('lamp'))], self.BOX)
        self.assertEqual((g['say'], g['share']), ('', 0.0))
        self.assertEqual(len(g['spots']), 1)

    def test_a_small_spot_is_shown_but_not_talked_about(self):
        a = HALF.copy()
        cv2.line(a, (460, 300), (500, 306), (40, 40, 40), 8)
        g = camctl.glare([self.pic(a)], self.BOX)
        self.assertEqual((g['say'], len(g['spots'])), ('', 1))

    def test_same_answer_and_fast(self):
        a = [self.pic(with_light('window'))]
        one = camctl.glare(a, self.BOX)
        t = cam.Clock.now()
        for _ in range(10):
            self.assertEqual(camctl.glare(a, self.BOX), one)
        self.assertLess((cam.Clock.now() - t) / 10, 0.05)


class Settings(unittest.TestCase):
    def settle(self, box=None, **kw):
        c = Camera(Time(), **kw)
        with live(c) as lc:
            collect(lc, 2)
            return c, lc, lc.settle(box)

    def test_order_and_lock(self):
        c, lc, got = self.settle(light=0.35)
        self.assertEqual((c.set['priority'][0], c.set['powerline'][0], c.set['backlight'][0], c.set['white_balance'][1], c.set['exposure']), (0, 2, 0, False, [-7, False]))
        self.assertEqual(got['metered']['why'], 'good')
        self.assertIsNone(got['focus']['value'])  # this camera hasn't got one: no error
        self.assertFalse(lc.info['auto'])
        self.assertAlmostEqual(got['metered']['step'], 2, delta=0.15)

    @staticmethod
    def rule(see):
        """DESIGN 4 worked out by trying everything: see(exposure, gain 0..100) -> p95 without noise"""
        e = -7
        while see(e, 0) > camctl.HIGH and e > -11:
            e -= 1
        if e == -7 and see(e, 100) < camctl.DARK:
            e = -6
        top = see(e, 100)
        return ('good' if top >= camctl.LOW else 'dim' if top >= camctl.DARK else 'dark'), e

    def test_ladder_over_all_light(self):
        """light 1 = white just clips at 1/128 without gain. From a dark garage to the sun"""
        tiny = HALF[::4, ::4]
        whys = set()
        for gain, amp in (('linear', lambda g: 1 + g / 100 * 15), ('db', lambda g: 10 ** (g / 100 * 30 / 20))):
            for light in (0.002, 0.007, 0.03, 0.1, 0.3, 0.6, 1.7, 4):
                with self.subTest(gain=gain, light=light):
                    why, e = self.rule(lambda e, g: float(np.percentile(camctl.display(tiny * light * 2.0 ** (e + 7) * amp(g)) @ [0.114, 0.587, 0.299], 95)))
                    m = self.settle(light=light, gain=gain)[2]['metered']
                    self.assertEqual((m['why'], m['exposure']), (why, e), m)
                    self.assertLessEqual(m['tries'], 10)
                    whys.add(why)
                    if why == 'good':
                        self.assertTrue(camctl.LOW <= m['p95'] <= camctl.HIGH, m)
        self.assertEqual(whys, {'good', 'dim', 'dark'})

    def test_camera_without_gain(self):
        for light, e in ((0.5, -7), (2, -8), (0.05, -6)):
            m = self.settle(light=light, gain='none', refuse=('gain',))[2]['metered']
            self.assertEqual(m['exposure'], e, m)

    def test_a_dark_room_is_no_lie(self):
        """noise made the exposure step look dead, and the camera went back to its automatic: long streaks where they hurt most"""
        for light in (0.001, 0.002, 0.004):
            c, lc, got = self.settle(light=light)
            self.assertNotEqual(got['metered']['why'], 'refused', got['metered'])
            self.assertEqual((c.set['exposure'], lc.info['auto']), ([-6, False], False))
        c = Camera(Time(), light=0.004, lies=('exposure',))
        with live(c) as lc:
            collect(lc, 2)
            self.assertEqual(lc.settle()['metered']['why'], 'refused')

    def test_exposure_that_does_nothing(self):
        c = Camera(Time(), light=0.35)
        real = c.light_now
        c.light_now = lambda: (lambda e, k, a: (-6, 2.0 * a * c.light, a))(*real())
        with live(c) as lc:
            collect(lc, 2)
            got = lc.settle()
            self.assertAlmostEqual(got['metered']['step'], 1, delta=0.05)
            self.assertTrue(lc.info['auto'])
            self.assertIn('exposure', [x.name for x in lc.health()])

    def test_refused_exposure_goes_on_with_auto(self):
        c, lc, got = self.settle(refuse=('exposure',))
        self.assertEqual(got['metered']['why'], 'refused')
        self.assertTrue(lc.info['auto'])
        self.assertIn('exposure', [x.name for x in lc.health()])

    def test_metered_in_the_box_only(self):
        a = self.settle(box=(700, 300, 550, 120), light=0.2)[2]['metered']
        b = self.settle(box=(700, 520, 550, 40), light=0.2)[2]['metered']
        self.assertLess(a['gain'], b['gain'])

    def test_real_pictures_made_brighter_and_darker(self):
        """a real clip as the room: light is scaled in linear light, the meter only sees the result"""
        f = CLIPS / 'BZ2lYRYFeu8_2800_2870.mp4'
        if not f.exists():
            self.skipTest('clip not here')
        y = cam.small(cam.FolderCam(f).read().jpeg)
        base = camctl.linear(y)
        for light in (0.02, 0.1, 0.5, 1, 3, 8):
            g, e = dict(min=0, max=255, step=1), dict(min=-11, max=-2, step=1)
            m = camctl.Meter(g, e)
            see = lambda at: float(np.percentile(camctl.display(base * light * 2.0 ** (at['exposure'] + 7) * (1 + at['gain'] / 16)), 95))
            at, n = m.at, 0
            while at is not None:
                at, n = m.next(see(at)), n + 1
            self.assertEqual(m.why, 'good' if see(dict(exposure=-7, gain=255)) >= camctl.LOW else 'dim', light)
            self.assertLessEqual(n, 9)

    def test_proof(self):
        c = Camera(Time(), light=0.35)
        with live(c) as lc:
            collect(lc, 2)
            lc.settle()
            p = lc.settler().prove()
            self.assertTrue(p['step_ok'] and p['drift_ok'], p)
            self.assertAlmostEqual(p['step'], 2, delta=0.2)

    def test_drift_sees_a_changing_light(self):
        base = cv2.resize(camctl.display(ROOM).astype('u1'), (240, 135))[..., 1]
        self.assertLess(camctl.drift([base] * 5), 0.002)
        self.assertGreater(camctl.drift([camctl.display(camctl.linear(base) * k) for k in (1, 1.02, 1.05)]), 0.035)

    def test_files_have_no_settings(self):
        self.assertEqual(cam.controls(object(), dict(gain=1)), {})


# a pretend COM object: vtable of real function pointers, called through the same ABI as Windows' own

P, L, U = ct.c_void_p, ct.c_long, ct.c_ulong


def com(slots, faces=None, refs=None):
    """slots: {number: (restype, argtypes, function)}; faces: {iid bytes: other object}"""
    refs = refs if refs is not None else [1]
    me = {}

    def query(this, iid, out):
        got = (faces or {}).get(ct.string_at(iid, 16))
        ct.cast(out, ct.POINTER(P))[0] = got
        if got:
            refs[0] += 1
        return 0 if got else -2147467262

    def add(this):
        refs[0] += 1
        return refs[0]

    def drop(this):
        refs[0] -= 1
        return max(0, refs[0])

    every = {0: (L, (P, P), query), 1: (U, (), add), 2: (U, (), drop), **slots}
    fs = {i: ct.WINFUNCTYPE(r, P, *a)(f) for i, (r, a, f) in every.items()}
    table = (P * (max(fs) + 1))(*[ct.cast(fs[i], P) if i in fs else None for i in range(max(fs) + 1)])
    box = (P * 1)(ct.addressof(table))
    me.update(fs=fs, table=table, box=box, refs=refs)
    return P(ct.addressof(box)), me


def put(p, v, kind=L):
    ct.cast(p, ct.POINTER(kind))[0] = v


@unittest.skipUnless(os.name == 'nt', 'Windows only')
class Com(unittest.TestCase):
    def filter(self):
        state, refs, keep = {('cam', 4): [-5, 1], ('amp', 9): [10, 2], 'power': 1, ('fx', 43): 1}, [1], []

        def props(k):
            def rng(this, prop, *out):
                if (k, prop) not in state:
                    return -1
                for p, v in zip(out, (-11, -2, 1, -6, 3) if k == 'cam' else (0, 64, 4, 0, 2)):
                    put(p, v)
                return 0

            def write(this, prop, v, flags):
                state[k, prop] = [v, flags]
                return 0

            def read(this, prop, v, flags):
                put(v, state[k, prop][0]), put(flags, state[k, prop][1])
                return 0

            return com({3: (L, (L, P, P, P, P, P), rng), 4: (L, (L, L, L), write), 5: (L, (L, P, P), read)}, refs=refs)

        def sup(this, set_, prop, out):
            s = ct.string_at(set_, 16)
            if s == bytes(camctl.IPROCAMP) and prop == 13 or s == bytes(camctl.SETS['ext']) and prop == 43:
                put(out, 3, U)
                return 0
            return -1

        def kset(this, set_, prop, inst, ni, data, n):
            if prop == 13:
                self.assertEqual((n, ni), (36, 36))
                d = ct.cast(data, ct.POINTER(camctl.KsValue))[0]
                self.assertEqual((d.p.id, d.p.kind, d.flags), (13, 2, 2))
                state['power'] = d.value
            else:
                self.assertEqual((n, ni), (40, 0))
                state['fx', 43] = ct.cast(data, ct.POINTER(camctl.Extended))[0].flags
            return 0

        def kget(this, set_, prop, inst, ni, data, n, got):
            if prop == 13:
                ct.cast(data, ct.POINTER(camctl.KsValue))[0].value = state['power']
            else:
                ct.cast(data, ct.POINTER(camctl.Extended))[0].flags = state['fx', 43]
            put(got, n, U)
            return 0

        faces = {}
        for iid, (p, me) in ((camctl.ICAMERA, props('cam')), (camctl.IPROCAMP, props('amp')),
                             (camctl.IKS, com({3: (L, (P, U, P, U, P, U), kset), 4: (L, (P, U, P, U, P, U, P), kget), 5: (L, (P, U, P), sup)}, refs=refs))):
            faces[bytes(iid)] = p.value
            keep.append(me)
        f, me = com({}, faces, refs)
        return f, state, refs, [keep, me]

    def test_settings(self):
        f, state, refs, keep = self.filter()
        d = camctl.Dshow('x', f)
        self.assertEqual(d.read('exposure'), dict(value=-5, auto=True, min=-11, max=-2, step=1, default=-6, can_auto=True))
        got = camctl.apply(d, dict(powerline=2, priority=0, exposure=-7, gain=33, focus='lock'))
        self.assertEqual({k: (v['ok'], v['value']) for k, v in got.items()}, dict(powerline=(True, 2), priority=(False, None), exposure=(True, -7), gain=(True, 32), focus=(False, None)))
        self.assertEqual((state['cam', 4], state['amp', 9], state['power']), ([-7, 2], [32, 2], 2))
        self.assertTrue(camctl.apply(d, dict(exposure='auto'))['exposure']['ok'])
        self.assertEqual((d.effect('framing'), d.effect('framing', off=True), d.effect('blur')), (1, 0, None))
        d.close()
        self.assertEqual(refs[0], 0)  # every reference given back

    def test_effects(self):
        flags, refs, asked = {43: 1, 41: 4, 1: 1}, [1], []

        def control(prop):
            new = [None]

            def set_(this, v):
                new[0] = v
                return 0

            def commit(this):
                flags[prop] = new[0]
                return 0

            return com({3: (ct.c_ulonglong, (), lambda t: 1), 4: (L, (ct.c_ulonglong,), set_), 5: (ct.c_ulonglong, (), lambda t: flags[prop]), 8: (L, (), commit)}, refs=refs)

        controls = {p: control(p) for p in (43, 41)}

        def get(this, stream, prop, out):
            asked.append((stream, prop))
            if prop not in controls or prop == 41 and stream != 0:
                return -1
            refs[0] += 1
            put(out, controls[prop][0].value, P)
            return 0

        ext, k1 = com({3: (L, (U, U, P), get)}, refs=refs)

        def service(this, a, b, out):
            self.assertEqual(ct.string_at(b, 16), bytes(camctl.IEXT))
            refs[0] += 1
            put(out, ext.value, P)
            return 0

        def ks(this, prop, n, data, nd, got):
            p = ct.cast(prop, ct.POINTER(camctl.Prop))[0]
            if p.id != 1 or n != 24 or nd != 40:
                return -1
            x = ct.cast(data, ct.POINTER(camctl.Extended))[0]
            if p.kind == 1:
                x.flags = flags[1]
            else:
                flags[1] = x.flags
            return 0

        gs, k2 = com({3: (L, (P, P, P), service)}, refs=refs)
        kc, k3 = com({3: (L, (P, U, P, U, P), ks)}, refs=refs)
        src, k4 = com({}, {bytes(camctl.IGETSERVICE): gs.value, bytes(camctl.IKSCONTROL): kc.value}, refs)
        got = camctl.effects_off('x', lambda n: camctl.Effects(source=src))
        self.assertEqual(got, dict(framing=0, blur=0, eye_contact=None, portrait_light=0, filter=None))
        self.assertEqual(flags, {43: 0, 41: 0, 1: 0})
        self.assertEqual(refs[0], 0)

    def test_real_attributes_and_audio_list(self):
        """Windows' own objects behind the same calls; nothing with a lens"""
        camctl.ole()
        mf, at, g = ct.WinDLL('mfplat'), P(), (ct.c_ubyte * 16)()
        self.assertEqual(mf.MFStartup(0x00020070, 1), 0)
        self.assertEqual(mf.MFCreateAttributes(ct.byref(at), 2), 0)
        self.assertEqual(camctl.call(at, 24, ct.byref(camctl.SOURCE_TYPE), ct.byref(camctl.VIDCAP)), 0)
        self.assertEqual(camctl.call(at, 10, ct.byref(camctl.SOURCE_TYPE), ct.byref(g)), 0)
        self.assertEqual(bytes(g), bytes(camctl.VIDCAP))
        self.assertEqual(camctl.call(at, 25, ct.byref(camctl.FRIENDLY), ct.c_wchar_p('a name')), 0)
        self.assertEqual(camctl.mf_string(at, camctl.FRIENDLY), 'a name')
        camctl.drop(at)
        mf.MFShutdown()
        self.assertTrue(all(isinstance(n, str) for n, _ in camctl.devices(camctl.AUDIO)))


class Files(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        c = Camera(Time(), light=0.5)
        cls.jpegs = [c.jpeg(i) for i in range(6)] * 5
        cls.avi = TMP / 'a.avi'
        o = av.open(str(cls.avi), 'w')
        s = o.add_stream('mjpeg', rate=30)
        s.width, s.height, s.pix_fmt = W, H, 'yuvj420p'
        for i, j in enumerate(cls.jpegs):
            p = av.Packet(j)
            p.pts = p.dts = i
            p.time_base, p.stream = Fraction(1, 30), s
            o.mux(p)
        o.close()

    def test_pyav_hands_packets_over_untouched(self):
        d = cam.AvDevice(str(self.avi))
        self.assertEqual((d.codec, d.w, d.h, round(d.fps)), ('mjpeg', W, H, 30))
        got = []
        with self.assertRaises(EOFError):
            while True:
                got.append(d.read())
        d.close()
        self.assertEqual([g[0] for g in got], self.jpegs)
        np.testing.assert_allclose(np.diff([g[1] for g in got]), 1 / 30, atol=1e-3)

    @unittest.skipUnless(shutil.which('ffmpeg'), 'no ffmpeg')
    def test_ffmpeg_pipe(self):
        """the real program, a file where the camera would be"""
        cmd = cam.ffmpeg_command(shutil.which('ffmpeg'), 'X')
        i = cmd.index('-i')
        self.assertEqual(cmd[i + 1], 'video=X')
        d = cam.PipeDevice([cmd[0], '-hide_banner', '-nostdin', '-loglevel', 'warning', '-re', '-i', str(self.avi), *cmd[i + 2:]])
        got, t = [], cam.Clock.now()
        try:
            while cam.Clock.now() - t < 20:
                g = d.read()
                if g:
                    got.append(g)
                else:
                    cam.Clock.sleep(0.002)
        except EOFError:
            pass
        d.close()
        self.assertEqual([g[0] for g in got], self.jpegs)
        np.testing.assert_allclose(np.diff([g[1] for g in got]), 1 / 30, atol=2e-3)

    @unittest.skipUnless(shutil.which('ffmpeg'), 'no ffmpeg')
    def test_ffmpeg_says_why(self):
        with self.assertRaisesRegex(OSError, 'ffmpeg: .*[Nn]o such file'):
            cam.PipeDevice([shutil.which('ffmpeg'), '-hide_banner', '-nostdin', '-loglevel', 'warning', '-i', 'nothere.avi', '-c', 'copy', '-f', 'nut', 'pipe:1'])

    def test_dshow_knows_our_options(self):
        """a device text without 'video=' is refused before Windows is asked for any device, but after the options were read"""
        good = cam.dshow_options()
        with self.assertRaises(OSError) as x:
            av.open('nonsense', format='dshow', container_options=good)
        plain = x.exception.errno
        for k in ('video_size', 'rtbufsize', 'use_video_device_timestamps'):
            with self.assertRaises((OSError, ValueError)) as x:
                av.open('nonsense', format='dshow', container_options={**good, k: 'garbage'})
            self.assertNotEqual(getattr(x.exception, 'errno', None), plain, k)

    def test_bin(self):
        d = TMP / 'session' / 'frames'
        d.mkdir(parents=True, exist_ok=True)
        for b in (1, 2, 10):
            raw_ = b''.join(cam.HEAD.pack(b + i / 30, b + i / 30 + 0.03, len(j)) + j for i, j in enumerate(self.jpegs[:5]))
            (d / f'{b}.bin').write_bytes(raw_ + (b'' if b != 10 else cam.HEAD.pack(9, 9, 50000) + b'torn'))
        fs = list(cam.FolderCam(TMP / 'session'))
        self.assertEqual([round(f.t) for f in fs], [1] * 5 + [2] * 5 + [10] * 5)
        self.assertEqual([f.jpeg for f in fs[:5]], self.jpegs[:5])
        self.assertAlmostEqual(fs[1].t_arrive - fs[1].t, 0.03)
        self.assertEqual([f.n for f in fs], list(range(1, 16)))

    def test_session_writes_what_we_read(self):
        try:
            from shotcam.session import Session
        except ImportError:
            self.skipTest('session.py not there yet')
        s = Session.new(TMP / 'sessions')
        fs = [Frame(i, 5 + i / 30, 5.1 + i / 30, 'device', j) for i, j in enumerate(self.jpegs[:6])]
        s.save_frames('3', fs)
        s.close()
        got = list(cam.FolderCam(s.dir))
        self.assertEqual([(f.t, f.t_arrive, f.jpeg) for f in got], [(f.t, f.t_arrive, f.jpeg) for f in fs])

    def test_mjpeg_video_untouched_and_paced(self):
        self.assertEqual([f.jpeg for f in cam.FolderCam(self.avi)], self.jpegs)
        c = Time()
        t0 = c.now()
        fs = list(cam.FolderCam(self.avi, pace=True, clock=c))
        self.assertAlmostEqual(c.now() - t0, 29 / 30, delta=0.05)
        self.assertAlmostEqual(fs[0].t, t0, delta=0.01)

    def test_real_clips(self):
        for name, copies in (('A7WxsoxWdxE_3720_3790.mp4', 1), ('Wcge4h-PBww_2110_2190.webm', 6), ('SBdDiMB-QHU_5640_5730.webm', 1)):
            f = CLIPS / name
            if not f.exists():
                self.skipTest('clips not here')
            src = cam.FolderCam(f, seconds=2.0)
            fs = list(src)
            self.assertGreater(len(fs), 55)
            self.assertEqual(cv2.imdecode(np.frombuffer(fs[0].jpeg, 'u1'), 1).shape, (H, W, 3))
            self.assertAlmostEqual(src.info['copies'], copies, delta=1, msg=name)  # counted beforehand on the decoded pictures


class FirstMinute(unittest.TestCase):
    def go(self, seconds=20, **kw):
        c, said = Camera(Time(), flicker=0.35, **kw), []
        with live(c) as lc:
            r = camcheck.Run(lc, said.append, seconds)
            ok = r.all()
        return ok, r, '\n'.join(said)

    def test_good_camera(self):
        ok, r, text = self.go(light=0.35, effects=dict(framing=1, blur=1))
        self.assertTrue(ok, text)
        self.assertIn('stood still', text)
        self.assertAlmostEqual(r.out['rows']['row_s'], ROWS, delta=0.0015, msg=text)
        self.assertAlmostEqual(r.out['stamps']['distinct'], 30, delta=0.3)
        self.assertNotIn('WATCH', text)

    def test_row_time_on_another_camera_model(self):
        """py/isp.py by the lighting work: its own tone curve, noise, denoiser and lamps"""
        import sys
        sys.path.insert(0, str(Path(__file__).resolve().parents[1] / 'py'))
        try:
            import isp
        except ImportError:
            self.skipTest('py/isp.py not here')
        bg = cv2.resize(ROOM, (480, 270), interpolation=cv2.INTER_AREA)[..., ::-1].copy()
        for row, depth, shape in ((0.010, 0.3, 'sine'), (0.019, 0.15, 'pwm'), (0.031, 0.45, 'rect'), (0.02, 0.0, 'sine')):
            c = isp.Camera(480, 270, readout=row)
            light = isp.Light(400, [isp.Lamp(hz=120, depth=depth, shape=shape, phase=0.3)])
            g = isp.Webcam(c, exposure=1 / 128).gain_for(bg, light)

            def shots(e, gain, n):
                w = isp.Webcam(c, seed=n, exposure=e, gain=gain)
                return [w.shoot(bg, light=light, t0=i / 29.97) for i in range(n)]

            long, short = ([cv2.cvtColor(x if x.dtype == np.uint8 else (x * 255).astype('u1'), cv2.COLOR_RGB2GRAY) for x in s] for s in (shots(1 / 128, g, 8), shots(1 / 1024, 4 * g, 16)))
            s, fit, deep = camcheck.row_time(short, long)
            self.assertEqual(fit > 0.6 and deep > 0.01, depth > 0, (row, fit, deep))
            if depth:
                self.assertAlmostEqual(s, row, delta=0.0015)

    def test_bad_cameras_are_named(self):
        for kw, word in ((dict(zoom=lambda t: 1 + min(0.12, 0.01 * int(max(0, t - 6)))), 'crops'), (dict(fps=15.0), 'different pictures'), (dict(refuse=('exposure',)), 'exposure'),
                         (dict(formats=('none',)), 'no picture')):
            ok, r, text = self.go(seconds=12, light=0.35, **kw)
            self.assertIn(word, text)
            self.assertTrue(any(h in ('BAD', 'WATCH') and word in t for h, t in r.verdicts), text)
            if 'refuse' not in kw:
                self.assertFalse(ok, text)


class Setup(unittest.TestCase):
    def setUp(self):
        self.dir = Path(tempfile.mkdtemp(dir=TMP))
        self.log = setup.Say(self.dir / 'setup.log')
        self.addCleanup(self.log.f.close)

    def said(self):
        return (self.dir / 'setup.log').read_text(encoding='utf-8')

    def sources(self, body='x * x'):
        for n in ('a', 'b'):  # two files may use the same private names
            (self.dir / f'{n}.c').write_text(f'#define API __declspec(dllexport)\nAPI const char *{n}_stamp(void) {{ return {n.upper()}_STAMP; }}\n'
                                             f'static double k(double x) {{ return {body if n == "b" else "x * x"}; }}\nAPI double sq{n}(double x) {{ return k(x); }}\n')

    def loaded(self, name):
        """under a new name: Windows hands a loaded path out again"""
        k = ct.CDLL(shutil.copy(self.dir / 'kernel.dll', self.dir / name))
        k.sqb.restype, k.sqb.argtypes = ct.c_double, [ct.c_double]
        return k

    def without_gcc(self):
        old, setup.find_gcc = setup.find_gcc, lambda: None
        self.addCleanup(setattr, setup, 'find_gcc', old)

    @unittest.skipUnless(setup.find_gcc(), 'no gcc')
    def test_kernels(self):
        self.sources()
        setup.kernels(self.log, self.dir)
        self.assertEqual(setup.exported(self.dir), ['a_stamp', 'sqa', 'b_stamp', 'sqb'])
        self.assertEqual(self.loaded('one.dll').sqb(3), 9)
        setup.kernels(self.log, self.dir)
        self.assertIn('already there', self.said())
        used = ct.CDLL(str(self.dir / 'kernel.dll'))
        self.sources('x * x * x')
        setup.kernels(self.log, self.dir)  # while the old one is loaded
        self.assertEqual(self.loaded('two.dll').sqb(3), 27)
        self.assertIsNotNone(used.sqb)
        (self.dir / 'b.c').write_text('int broken(')
        with self.assertRaisesRegex(setup.Stop, 'building the kernels failed'):
            setup.kernels(self.log, self.dir)
        self.assertEqual(self.loaded('three.dll').sqb(3), 27)

    @unittest.skipUnless(setup.find_gcc(), 'no gcc')
    def test_laptop_without_gcc(self):
        """gets the shipped library, if it was made from the sources that lie there; else a sentence that says what is wrong"""
        from shotcam.kernel import load
        self.sources()
        setup.kernels(self.log, self.dir)
        for f in ('kernel.dll', 'kernel.json'):
            os.rename(self.dir / f, self.dir / f'{f}.gone')
        self.without_gcc()
        old, load.build = load.build, None
        self.addCleanup(setattr, load, 'build', old)
        for f in self.dir.glob('*.c'):
            f.write_bytes(f.read_bytes().replace(b'\r\n', b'\n'))  # another laptop's git
        setup.kernels(self.log, self.dir)
        self.assertIn('the ready one from kernel/bin', self.said())
        for n in 'ab':
            self.assertEqual(Path(load.load(n, here=self.dir)._name).name, 'kernel.dll')  # the program takes it too
        self.sources('x + 1')
        with self.assertRaisesRegex(setup.Stop, r'older than b\.c:'):
            setup.kernels(self.log, self.dir)
        self.sources()
        (self.dir / 'kernel.json').write_text('{}')
        (self.dir / 'bin' / 'kernel.dll').write_bytes(b'half a file')
        with self.assertRaisesRegex(setup.Stop, 'missing or damaged'):
            setup.kernels(self.log, self.dir)

    @unittest.skipUnless(os.name == 'nt', 'Windows only')
    def test_shortcut(self):
        f = setup.shortcut(self.dir, Path('C:/some where/.run'), self.log)
        link, buf = P(), ct.create_unicode_buffer(400)
        self.assertEqual(ct.WinDLL('ole32').CoCreateInstance(ct.byref(camctl.guid('00021401-0000-0000-C000-000000000046')), None, 1,
                                                             ct.byref(camctl.guid('000214F9-0000-0000-C000-000000000046')), ct.byref(link)), 0)
        file = camctl.ask(link, camctl.guid('0000010B-0000-0000-C000-000000000046'))
        self.assertEqual(camctl.call(file, 5, ct.c_wchar_p(str(f)), ct.c_ulong(0)), 0)
        got = []
        for slot in (3, 10, 8):
            args = (ct.c_int(400), P(), ct.c_ulong(4)) if slot == 3 else (ct.c_int(400),)
            camctl.call(link, slot, buf, *args)
            got.append(buf.value)
        self.assertEqual(got, ['C:\\some where\\.run\\Scripts\\pythonw.exe', '-m shotcam', str(setup.HERE)])
        self.assertTrue(setup.desktop().is_dir())

    def test_pythonw_hands_over_to_python(self):
        """started by a double click, setup once opened a terminal window through venv's child"""
        import sys
        old = sys.executable
        self.addCleanup(setattr, sys, 'executable', old)
        (self.dir / 'python.exe').touch()
        sys.executable = str(self.dir / 'pythonw.exe')
        self.assertEqual(setup.console_python().name, 'python.exe')
        sys.executable = old
        self.assertEqual(setup.console_python(), Path(old))

    def test_pins(self):
        for p, hs in {**setup.PINS, **setup.MSVC}.items():
            self.assertRegex(p, r'^[a-z-]+==[0-9.]+$')
            self.assertTrue(hs and all(len(h) == 64 and int(h, 16) for h in hs))


if __name__ == '__main__':
    unittest.main()
