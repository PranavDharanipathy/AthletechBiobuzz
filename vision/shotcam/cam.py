"""Pictures: LiveCam (the webcam), FolderCam (session folders, videos), their times and copies. DESIGN 4, how it works: notes/camera.md.
python -m shotcam.cam --check   measures the real webcam (only when the user allows it)"""
import collections
import ctypes
import math
import os
import queue
import shutil
import struct
import subprocess
import sys
import threading
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

import av
import cv2
import numpy as np

from . import camctl, geom
from .types import Check, Frame, H, W

FPS = 30
HEAD = struct.Struct('<ddI')
MJPEG = {'mjpeg', 'jpeg'}
VIDEO = {'.avi', '.mp4', '.mkv', '.webm', '.mov', '.mjpeg', '.mjpg', '.nut', '.m4v'}
HIDE = 0x08000000 if os.name == 'nt' else 0
HOME = Path(os.environ.get('LOCALAPPDATA') or Path.home()) / 'shotcam'
RHYTHM = 0.18  # of a period: random times give 0.4 and more, beyond this there's no grid to put frames on
QUALITY = [cv2.IMWRITE_JPEG_QUALITY, 95]


class Clock:
    now = staticmethod(time.perf_counter)
    sleep = staticmethod(time.sleep)


# --- times

def _index(x):
    """rising whole numbers: a frame that came late can't have a later place than the next one"""
    j = np.arange(len(x))
    return np.minimum.accumulate((np.round(x) - j)[::-1])[::-1] + j


def grid(s, period):
    """times on an even grid: s_i = a + b k_i + error. k has holes where frames are missing; frames that came late are put back
    -> k, a, b, rms, bulk (s; bulk: the same without the few that are far off). Needs 5 or more"""
    s = np.asarray(s, float)
    s0, x = s[0], s - s[0]
    tries = period * (1 + np.linspace(-0.003, 0.003, 19 if x[-1] > 1 else 1 if x[-1] < 0.3 else 5) * (x[-1] > 0.3))
    beat = np.exp(2j * np.pi * x / tries[:, None]).mean(1)  # the rhythm all of them share
    best = np.argmax(np.abs(beat))
    b = tries[best]
    a = np.angle(beat[best]) / (2 * np.pi) * b
    for _ in range(4):
        k = _index((x - a) / b)
        r = x - a - b * k
        mid = np.median(r)
        keep = np.abs(r - mid) <= max(0.0015, 3.7 * np.median(np.abs(r - mid)))
        kk, xx = k[keep], x[keep]
        if len(kk) >= 5 and kk[-1] > kk[0]:
            c = kk - kk.mean()
            slope = (c @ xx) / (c @ c)
            b = slope if abs(slope / period - 1) < 0.01 else b
            a = xx.mean() - b * kk.mean()
    k = _index((x - a) / b)
    r = x - a - b * k
    return k.astype(int), a + s0, b, float(np.sqrt(np.mean(r * r))), float(1.48 * np.median(np.abs(r - np.median(r))))


def restamp(arrive, period=1 / FPS):
    """better times for a whole burst that has arrival stamps only: looks both ways, so a late frame is put back exactly"""
    if len(arrive) < 5:
        return np.asarray(arrive, float)
    k, a, b, _, bulk = grid(arrive, period)
    return a + b * k if bulk < RHYTHM * b else np.asarray(arrive, float)


class Stamps:
    """one frame after the other -> its time on the laptop's clock. The device's own zero is found from the fastest deliveries"""
    SPAN, GOOD, SLEW, WARM = 10.0, 0.003, 0.0002, 1.0  # s, s rms, s per s, s

    def __init__(self, fps=FPS):
        self.period = 1 / fps
        self.s, self.kinds = collections.deque(), collections.deque(maxlen=60)
        self.low = collections.deque()  # (arrive, arrive - pts), smallest first
        self.off = self.pts = self.arrive = self.t = self.first = None
        self.strange, self.odd, self.rms, self.rate, self.gaps, self.liar = 0, [], float('nan'), float('nan'), 0, False

    @property
    def warm(self):
        """the first second: packets that waited while the camera opened, their times mean little"""
        return self.arrive is None or self.arrive - self.first < self.WARM

    def _device(self, pts, arrive):
        """device seconds -> laptop seconds, or None: this stamp is no good"""
        if self.liar or pts is None or not np.isfinite(pts):
            return None
        d = arrive - pts
        if self.low:
            best = self.low[0][1]
            early = d < best - 0.03 and not self.warm  # before it was taken
            if pts <= self.pts or early or d > best + 2:
                self.strange += 1
                if self.strange < 5:
                    return None
                self.low.clear()  # not a bad stamp but a new zero
                self.off = None
        self.strange, self.pts = 0, pts
        while self.low and self.low[-1][1] >= d:
            self.low.pop()
        self.low.append((arrive, d))
        while self.low[0][0] < arrive - self.SPAN:
            self.low.popleft()
        best = self.low[0][1]
        if self.off is None or self.warm:
            self.off = best
        elif abs(best - self.off) > 0.015:  # its clock runs at another speed than ours: no use
            self.liar = True
            return None
        else:
            step = self.SLEW * max(0.0, arrive - self.arrive)
            self.off += min(step, max(-step, best - self.off))
        return pts + self.off

    def add(self, pts, arrive):
        """-> t, 'device' | 'arrival'"""
        self.first = arrive if self.first is None else self.first
        s = self._device(pts, arrive)
        kind = 'arrival' if s is None else 'device'
        self.kinds.append(kind)
        s = arrive if s is None else s
        warm, self.arrive = self.warm, arrive
        if warm:
            return s, kind
        self.s.append(s)
        while self.s[0] < s - self.SPAN:
            self.s.popleft()
        t = self._line(s) if len(self.s) >= FPS else s
        self.t = t if self.t is None else max(t, self.t + 1e-4)
        return self.t, kind

    def _line(self, s):
        x = np.maximum.accumulate(np.asarray(self.s))
        step = float(np.median(np.diff(x)))
        n = max(1, round(step / self.period))
        k, a, b, self.rms, bulk = grid(x, self.period if abs(step / n / self.period - 1) < 0.08 else step)
        self.rate, self.gaps = 1 / b, int(k[-1] - k[0] + 1 - len(k))
        on = a + b * k[-1]
        far = abs(s - on) > 2 * self.GOOD
        self.odd = [*self.odd, s - on][-5:] if far else []
        if len(self.odd) == 5 and np.ptp(self.odd) < self.GOOD:  # the camera started its rhythm anew
            self.s = collections.deque(list(self.s)[-5:])
            self.odd = []
            return s
        if bulk > RHYTHM * b:
            return s
        return on if far or self.rms > self.GOOD else s


# --- pictures

def small(jpeg):
    """luma at 1/8 size, None when the JPEG is broken"""
    if len(jpeg) < 200 or jpeg[:2] != b'\xff\xd8' or b'\xff\xd9' not in jpeg[-64:]:
        return None
    return cv2.imdecode(np.frombuffer(jpeg, 'u1'), cv2.IMREAD_REDUCED_GRAYSCALE_8)


def same(a, b):
    """the camera sent this picture twice. The mean alone would also throw out a still, clean scene in which only a ball moves"""
    if a is None or b is None or a.shape != b.shape:
        return False
    d = cv2.absdiff(a, b)
    return float(d.mean()) < 0.05 and np.partition(d.ravel(), -6)[-6] < 10


RAW = {'nv12': (cv2.COLOR_YUV2BGR_NV12, 1.5), 'yuv420p': (cv2.COLOR_YUV2BGR_I420, 1.5), 'yuyv422': (cv2.COLOR_YUV2BGR_YUY2, 2), 'uyvy422': (cv2.COLOR_YUV2BGR_UYVY, 2),
       'bgr24': (None, 3), 'bgra': (cv2.COLOR_BGRA2BGR, 4), 'bgr0': (cv2.COLOR_BGRA2BGR, 4)}


def layout(n, w, h, k):
    """bytes a row and rows a driver really used for n bytes: some fill rows up to 32, 64, .. bytes, or the height to 1088. None: can't be such a picture"""
    b = w if k == 1.5 else w * k
    if n == b * h * (1.5 if k == 1.5 else 1):
        return b, h
    for rows in (h, (h + 15) // 16 * 16, (h + 31) // 32 * 32):
        row = n / (rows * (1.5 if k == 1.5 else 1))
        if row == int(row) and b <= row <= b * 1.2 + 64 and row % 16 == 0:
            return int(row), rows
    return (b, h) if b * h * (1.5 if k == 1.5 else 1) < n < 1.01 * b * h * (1.5 if k == 1.5 else 1) else None  # a few bytes behind the picture


def tight(data, w, h, k):
    """the picture without the padding, or None"""
    at = layout(len(data), w, h, k)
    if at is None:
        return None
    row, rows = at
    a = np.frombuffer(data, 'u1')
    if k != 1.5:
        return a[:row * h].reshape(h, row)[:, :w * k]
    if (row, rows) == (w, h):
        return a[:w * h * 3 // 2].reshape(-1, w)
    y, c = a[:row * rows].reshape(rows, row)[:h, :w], a[row * rows:row * rows * 3 // 2]
    return y, c


def to_jpeg(data, pix, w, h):
    """a camera that sends raw pictures: JPEG 95. None: unknown or broken"""
    if pix not in RAW:
        return None
    code, k = RAW[pix]
    a = tight(data, w, h, k)
    if a is None:
        return None
    if isinstance(a, tuple):
        y, c = a
        row = len(c) * 2 // ((h + 15) // 16 * 16 if len(c) % (h // 2) else h)
        if pix == 'nv12':
            c = c[:row * (h // 2)].reshape(h // 2, row)[:, :w]
        else:
            q = c.reshape(2, -1, row // 2)[:, :h // 2, :w // 2]
            c = q.reshape(h // 2, w)
        a = np.concatenate([y, c])
    a = np.ascontiguousarray(a)
    if k == 1.5:
        a = a.reshape(h * 3 // 2, w)
    else:
        a = a.reshape(h, w, k)
        if pix.startswith('bgr'):  # DirectShow's RGB lies upside down
            a = a[::-1]
    return cv2.imencode('.jpg', a if code is None else cv2.cvtColor(a, code), QUALITY)[1].tobytes()


def bigger(jpeg):
    """a 1280x720 camera: everybody after us counts in 1920x1080"""
    im = cv2.imdecode(np.frombuffer(jpeg, 'u1'), 1)
    return None if im is None else cv2.imencode('.jpg', cv2.resize(im, (W, H), interpolation=cv2.INTER_LINEAR), QUALITY)[1].tobytes()


def unpack(dev, data):
    """-> JPEG, small luma; None, None: broken"""
    jpeg = data if dev.codec in MJPEG else to_jpeg(data, dev.pix, dev.w, dev.h)
    pic = small(jpeg) if jpeg else None
    if pic is not None and pic.shape != (H // 8, W // 8) and (dev.w, dev.h) != (W, H) and pic.shape == ((dev.h + 7) // 8, (dev.w + 7) // 8):
        jpeg = bigger(jpeg)
        pic = small(jpeg) if jpeg else None
    return jpeg, pic


def hurry(level):
    """this thread before others: 1 above normal, 2 highest"""
    if os.name == 'nt':
        k = ctypes.WinDLL('kernel32')
        k.SetThreadPriority(ctypes.c_void_p(k.GetCurrentThread()), level)


def aside(f, *args, limit=20):
    """f in a thread of its own: a Windows call that hangs can't hold the camera, and FFmpeg finds its thread without our COM"""
    got = {}

    def go():
        try:
            got['value'] = f(*args)
        except BaseException as x:
            got['x'] = x

    t = threading.Thread(target=go, daemon=True)
    t.start()
    t.join(limit)
    if 'x' in got:
        raise got['x']
    if 'value' not in got:
        raise TimeoutError(f'Windows did not answer in {limit} s')
    return got['value']


# --- devices: codec, pix, w, h, fps, read() -> (bytes, pts s or None) | None = nothing yet, raises when it's gone, close()

class AvDevice:
    def __init__(self, file, fmt=None, options=None, wait=False):
        self.c = av.open(file, format=fmt, container_options={'fflags': '-genpts', **(options or {})})  # no invented times
        v = self.v = self.c.streams.video[0]
        cc = v.codec_context
        self.codec, self.pix, self.w, self.h, self.fps = cc.name, cc.pix_fmt, cc.width, cc.height, float(v.average_rate or 0)
        if not wait:
            self.c.flags |= int(getattr(av.container.Flags.non_block, 'value', av.container.Flags.non_block))

    def read(self):
        try:
            for p in self.c.demux(self.v):
                if p.size:
                    return bytes(p), None if p.pts is None else float(p.pts * p.time_base)
        except BlockingIOError:
            return None
        raise EOFError('no more pictures')

    def close(self):
        self.c.close()


class _Stream:
    """a pipe with nothing but read: PyAV would try to seek in it"""

    def __init__(self, f):
        self.read = f.read


class PipeDevice:
    """ffmpeg.exe beside us, hidden: it can insist on MJPEG, PyAV can't"""

    def __init__(self, cmd, open_s=15):
        self.p = subprocess.Popen(cmd, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.PIPE, creationflags=HIDE)
        self.q, self.said, ready = queue.Queue(maxsize=240), collections.deque(maxlen=20), threading.Event()
        self.d = self.x = None

        def pump():
            try:
                self.d = AvDevice(_Stream(self.p.stdout), 'nut', wait=True)
                ready.set()
                while True:
                    self.q.put(self.d.read())
            except Exception as x:
                self.x = x
            ready.set()

        threading.Thread(target=lambda: [self.said.append(s.decode(errors='replace').strip()) for s in self.p.stderr], daemon=True).start()
        threading.Thread(target=pump, daemon=True).start()
        if not ready.wait(open_s) or self.d is None:
            self.close()
            raise OSError('ffmpeg: ' + (' '.join(self.said) or str(self.x or 'no picture'))[-300:])
        self.codec, self.pix, self.w, self.h, self.fps = self.d.codec, self.d.pix, self.d.w, self.d.h, self.d.fps

    def read(self):
        try:
            return self.q.get_nowait()
        except queue.Empty:
            if self.x is not None:
                raise EOFError(str(self.x) or 'ffmpeg ended') from None
            return None

    def close(self):
        self.p.terminate()


def dshow_options(rate=True, size=(W, H)):
    o = dict(video_size=f'{size[0]}x{size[1]}', rtbufsize='200000000', use_video_device_timestamps='1')
    return {**o, 'framerate': str(FPS)} if rate else o


def ffmpeg_command(exe, name, size=(W, H)):
    head = [exe, '-hide_banner', '-nostdin', '-loglevel', 'warning', '-f', 'dshow', '-vcodec', 'mjpeg']
    return head + [x for k, v in dshow_options(size=size).items() for x in ('-' + k, v)] + ['-i', f'video={name}', '-map', '0:v:0', '-c', 'copy', '-copyts', '-flush_packets', '1', '-f', 'nut', 'pipe:1']


def open_real(name, how):
    """how: one of HOWS"""
    camctl.allowed()
    size = SMALL if how.endswith('-720') else (W, H)
    if how.startswith('ffmpeg'):
        exe = shutil.which('ffmpeg')
        if not exe:
            raise OSError('no ffmpeg on this PC')
        return PipeDevice(ffmpeg_command(exe, name, size))
    return AvDevice(f'video={name}', 'dshow', dshow_options(how != 'dshow-any', size))


def names_real():
    camctl.allowed()
    return [n for n, _ in camctl.devices()]


SMALL = (1280, 720)
HOWS = ('dshow', 'ffmpeg', 'dshow-720', 'ffmpeg-720', 'dshow-any')  # best first; -any: 1080p at whatever rate it has


def zone(pose, color, end, stations=(33.0, 45.0, 54.0, 66.0, 72.0)):
    """where balls fly and land, as convex pieces in px, for settle(): the flights from both sides of the up CELL, and the CELL"""
    op = geom.opening(color, end, pose.tilt[color])
    aim, back = geom.aim_point(op), -op.N[:2] / np.linalg.norm(op.N[:2])
    s, k, paths = np.linspace(0, 1.1, 23), math.tan(math.radians(59)), []
    for d in stations:
        for a in (-40, 0, 40):
            c, n = math.cos(math.radians(a)), math.sin(math.radians(a))
            start = aim[:2] + d * np.array([c * back[0] - n * back[1], n * back[0] + c * back[1]])
            if not (8 < start[0] < 136 and 8 < start[1] < 136):
                continue
            z0, x = 11.6, s * d
            z = z0 + k * x - (k * d - (aim[2] - z0)) / d ** 2 * x ** 2
            paths.append(np.column_stack([start + s[:, None] * (aim[:2] - start), z]))
    cell = np.concatenate([geom.rim(color, end, q, pose.tilt[color]) for q in geom.RIMS])
    out = [geom.project(pose, cell)[0]]
    if paths:
        p = np.concatenate(paths)
        out.append(geom.project(pose, p[p[:, 2] > 20])[0])
    return [q[np.isfinite(q).all(1)] for q in out]


def plates(pose):
    """the HIVE's white stickers as pieces in px, for the white balance"""
    q, out = np.array(geom.FIELD['sticker']['corners'], float), []
    for c in geom.COLORS:
        for end in (1, -1):
            uv = geom.project(pose, geom.to_field(c, q * [1, end, 1], pose.tilt[c]))[0]
            if np.isfinite(uv).all():
                out.append(uv)
    return out


class Source:
    info = {}

    def read(self, timeout=1.0):
        raise NotImplementedError

    def close(self):
        pass

    def __enter__(self):
        return self

    def __exit__(self, *_):
        self.close()


class LiveCam(Source):
    """The webcam. Never raises after the start: what's wrong is in info['why'] and health(), and it goes on trying.
    One thread takes packets (nothing else, so arrival times stay honest), one puts Frames in order, three unpack: a raw 1080p picture
    costs 20 ms and more when the PC is busy, one thread fell behind then."""
    AGAIN_S, SILENT_S, KEEP, HELPERS = 1.0, 3.0, 300, 3

    def __init__(self, name=None, open=open_real, names=names_real, ctl=camctl.Dshow, effects=camctl.effects_off, clock=Clock, threads=True):
        self.want_name, self._open, self._names, self._ctl, self._effects, self.clock = name, open, names, ctl, effects, clock
        self.info = dict(kind='live', name=None, w=W, h=H, fps=FPS, codec=None, via=None, why='opening', stamp=None, opened=0, bad=0, copies=0, late=0, effects={}, settings={}, metered={}, auto=True)
        self.raw, self.out, self.more, self.lock = collections.deque(), collections.deque(), threading.Condition(), threading.RLock()
        self.dev = self.ctl = self.stamps = self.pic = None
        self.n = self.epoch = self.seen_epoch = 0
        self.retry = self.last_packet = self.start = clock.now()
        self.seen = collections.deque(maxlen=20 * FPS)  # (t arrive, copy)
        self.spoilt, self.want_how, self.jpeg, self.ref = 0, None, None, None  # broken pictures in a row; ref: the light it was set for
        self.jobs, self.pool = collections.deque(), ThreadPoolExecutor(self.HELPERS, 'cam-unpack', hurry, (1,)) if threads else None
        self.want, self.alive, self.threads, self.lies = {}, True, [], False  # lies: exposure is accepted but does nothing
        if threads:
            self.threads = [threading.Thread(target=f, name=n, daemon=True) for f, n in ((self._grab, 'cam-grab'), (self._work, 'cam-work'))]
            for t in self.threads:
                t.start()

    # taking packets

    def _choose(self, name):
        """MJPEG untouched if there's a way to it, else raw"""
        if self.info['via']:  # what worked before
            try:
                d = self._open(name, self.info['via'])
                if (d.w, d.h) in ((W, H), SMALL) and (d.codec in MJPEG or d.pix in RAW):
                    return d, self.info['via']
                d.close()
            except camctl.CameraOff:
                raise
            except Exception:
                pass
        kept, errors = None, []
        for how in HOWS:
            if kept and how != 'ffmpeg':
                break
            if kept:  # one program at a time gets the camera
                kept.close()
            try:
                d = self._open(name, how)
            except camctl.CameraOff:
                raise
            except Exception as x:
                errors.append(f'{how}: {x}')
                continue
            if (d.w, d.h) not in ((W, H), SMALL) or (d.w, d.h) == SMALL and how == 'ffmpeg':
                errors.append(f'{how}: {d.w}x{d.h}')
                d.close()
                continue
            if d.codec in MJPEG:
                return d, how
            if d.pix not in RAW:
                errors.append(f'{how}: {d.codec} {d.pix}')
                d.close()
                continue
            if how == 'dshow':
                kept = d
                continue
            return d, how
        if kept:
            return self._open(name, 'dshow'), 'dshow'
        raise OSError('; '.join(errors))

    def _step(self):
        """one small piece of the grab thread's work. False: nothing to do now"""
        now = self.clock.now()
        if self.dev is None:
            if now < self.retry:
                return False
            try:
                name = camctl.pick(aside(self._names), self.want_name)
                if name is None:
                    raise OSError('Windows lists no webcam')
                self.info['name'] = name
                if not self.info['opened']:
                    try:
                        self.info['effects'] = aside(self._effects, name)
                    except TimeoutError as x:
                        self.info['effects'] = {'error': str(x)}
                d, how = self._choose(name)
            except Exception as x:
                self.info['why'], self.retry = str(x) or type(x).__name__, self.clock.now() + self.AGAIN_S
                if isinstance(x, camctl.CameraOff):
                    self.alive = False
                return True
            if d.codec not in MJPEG:
                cv2.setNumThreads(1)  # our own three are enough; OpenCV's 24 wait for each other on a busy PC
            self.epoch += 1
            self.dev, self.last_packet = d, self.clock.now()
            self.spoilt = 0
            self.info.update(why='', size=(d.w, d.h), codec=d.codec, via=how, fps=d.fps or FPS, opened=self.info['opened'] + 1, pix=d.pix)
            return True
        if self.spoilt >= 12:
            return self._lost('the webcam changed its picture format')
        if self.want_how and self.want_how != self.info['via']:
            self.info['via'], self.retry = self.want_how, now
            why = self._lost('trying another picture size')
            self.retry = now
            return why
        try:
            got = self.dev.read()
        except Exception as x:
            return self._lost(str(x) or type(x).__name__)
        now = self.clock.now()
        if got is None:
            return self._lost('the webcam went silent') if now - self.last_packet > self.SILENT_S else False
        self.last_packet = now
        if len(self.raw) > 2 * FPS:
            self.raw.popleft()
            self.info['late'] += 1
        self.raw.append((self.epoch, self.dev, *got, now))
        return True

    def _lost(self, why):
        self.info['why'], self.retry = why, self.clock.now() + self.AGAIN_S
        d, self.dev = self.dev, None
        try:
            d.close()
        except Exception:
            pass
        return True

    def _grab(self):
        hurry(2)
        while self.alive:
            if not self._step():
                self.clock.sleep(0.001)
        if self.dev:
            self.dev.close()

    # making frames

    def _digest(self):
        if self.epoch != self.seen_epoch:
            self.seen_epoch, again = self.epoch, self.seen_epoch > 0
            if again:
                self._put_back()
        while self.raw and len(self.jobs) < (2 * self.HELPERS if self.pool else 1):
            x = self.raw.popleft()
            self.jobs.append((x, self.pool.submit(unpack, x[1], x[2]) if self.pool else None))
        if not self.jobs or self.pool and not self.jobs[0][1].done():
            return False
        (epoch, dev, data, pts, arrive), job = self.jobs.popleft()
        if self.stamps is None or self.stamps.epoch != epoch:
            self.stamps, self.pic = Stamps(), None
            self.stamps.epoch = epoch
        t, kind = self.stamps.add(pts, arrive)
        warm = self.stamps.warm
        self.n += 1
        jpeg, pic = job.result() if job else unpack(dev, data)
        if pic is None or pic.shape != (H // 8, W // 8):
            self.info['bad'] += 1
            self.spoilt += epoch == self.epoch
            return True
        self.spoilt = 0
        copy, self.pic, self.jpeg = same(pic, self.pic), pic, jpeg
        if warm:
            return True
        self.info['copies'] += copy
        self.info['stamp'] = 'device' if self.stamps.kinds.count('device') * 2 > len(self.stamps.kinds) else 'arrival'
        self.info['rms_ms'], self.info['rate'] = round(self.stamps.rms * 1e3, 2), self.stamps.rate
        f = Frame(self.n, t, arrive, kind, jpeg, copy)
        with self.more:
            self.seen.append((arrive, copy))
            self.out.append(f)
            if len(self.out) > self.KEEP:
                self.out.popleft()
            self.more.notify_all()
        return True

    def _work(self):
        hurry(1)
        while self.alive:
            try:
                busy = self._digest()
            except Exception as x:  # one bad picture or setting must not end the camera
                self.info['why'], busy = f'{type(x).__name__}: {x}', False
            if not busy:
                self.clock.sleep(0.002)

    def read(self, timeout=1.0):
        """the next frame, in order; copies have .copy set. None after timeout"""
        end = self.clock.now() + timeout
        if not self.threads:
            while not self.out and self.clock.now() < end:
                self._turn()
        with self.more:
            while not self.out and self.threads:
                left = end - self.clock.now()
                if left <= 0:
                    return None
                self.more.wait(left)
            return self.out.popleft() if self.out else None

    def _turn(self):
        a = self._step()
        if not (self._digest() or a):
            self.clock.sleep(0.002)

    def wait(self, s):
        end = self.clock.now() + s
        while self.clock.now() < end:
            self.clock.sleep(0.01) if self.threads else self._turn()

    # settings

    def controls(self, want):
        with self.lock:
            try:
                self.ctl = self.ctl or self._ctl(self.info['name'] or '')
                got = camctl.apply(self.ctl, want)
            except camctl.CameraOff:
                raise
            except Exception as x:
                self.ctl = None
                got = {k: dict(want=v, value=None, auto=None, ok=False, why=str(x)) for k, v in want.items()}
            self.want |= {k: r['value'] if v == 'lock' else v for (k, v), r in zip(want.items(), got.values()) if r['value'] is not None}
            self.info['settings'] |= got
            e = self.info['settings'].get('exposure')
            self.info['auto'] = self.lies or not (e and e['ok'] and not e['auto'])
            return got

    def _put_back(self):
        """the device was away: it has forgotten its settings"""
        with self.lock:
            old, self.ctl = self.ctl, None
            if old:
                old.close()
            if self.want:
                self.controls(dict(self.want))

    def read_controls(self):
        with self.lock:
            self.ctl = self.ctl or self._ctl(self.info['name'] or '')
            return {k: self.ctl.read(k) for k in camctl.NAMES}

    def settler(self, box=None, zone=None, plates=None):
        return camctl.Settler(_Through(self), lambda: self.pic, self.wait, box, self.colour, zone, plates)

    def colour(self):
        """the newest picture, BGR 480x270"""
        j = self.jpeg
        return None if j is None else cv2.imdecode(np.frombuffer(j, 'u1'), cv2.IMREAD_REDUCED_COLOR_4)

    def settle(self, box=None, again=False, zone=None, plates=None, force=False):
        """the whole order of DESIGN 4 (about 6 s). Call it as often as you like: with a setting that still fits it only looks (1 s) and says why='kept'.
        box, zone (cam.zone): where balls fly and land, plates (cam.plates): what is white, as soon as they're known. again: exposure and gain only"""
        s = self.settler(box, zone, plates)
        if self.ref is not None and not force:
            reason = self.changed(box, zone)
            if not reason:
                self.info['metered'] = self.info['metered'] | {'reason': ''}
                if plates and not self.ref['plates']:  # the first look at the HIVE's own white
                    self.ref['plates'] = True
                    self.info['white'] = s.white()
                    if self.info['white']['why'] == 'set':
                        self.wait(0.3)
                        self.ref['pic'] = self.pic
                        return {'metered': self.info['metered'] | {'why': 'white'}, 'white': self.info['white']}  # other colours: not kept
                return {'metered': self.info['metered'] | {'why': 'kept'}}
            again = again or reason not in ('light', 'device')
        else:
            reason = 'first'
        s.awake()
        got = s.meter() if again else s.run()
        if plates and 'white' not in got and not (self.ref and self.ref['plates']) and got['metered'].get('why') != 'no picture':
            got['white'] = s.white()
        m = self.info['metered'] = got.get('metered', {}) | {'reason': reason}
        if 'white' in got:
            self.info['white'] = got['white']
        if m.get('why') not in ('refused', 'no picture'):
            if reason == 'first':
                m['step'] = s.step()
                self.lies = m['step'] < 1.4 or m['step'] > 3.2  # a strong tone curve shows a true step as 1.9 to 2.5
                self.info['auto'] = self.info['auto'] or self.lies
                if self.lies:  # its own automatic is better than a number it ignores
                    g = _Through(self).read('gain')
                    self.controls({'exposure': 'auto', **({'gain': g['default']} if g else {})})
                    m['why'] = 'refused'
        if reason == 'first':
            self._faster()
        self.wait(0.3)
        if self.pic is not None:
            c = self.colour()
            self.ref = dict(pic=self.pic, epoch=self.epoch, lamps=s.lost, burnt=camctl.burnt(c, camctl.zone_mask(c.shape, box, zone)), zoned=bool(box or zone), plates=bool(plates) and 'white' in got)
        self.info['exposure_s'] = self.exposure_s()
        return got | {'metered': m}

    def changed(self, box=None, zone=None):
        """why the camera should be set again, '' = it shouldn't: a person, a tipped HIVE or a cloud for a second is no reason"""
        ref, why = self.ref, []
        for _ in range(3):
            self.wait(0.33)
            pic, c = self.pic, self.colour()
            if pic is None or c is None:
                return ''
            a, b = ref['pic'], pic
            ok = (a > 25) & (a < 235) & (b > 12) & (b < 250)
            if ok.sum() < 0.05 * a.size:  # nearly all black or burnt now
                why.append('light')
                continue
            step = np.log2(camctl.linear(b[ok]) / camctl.linear(a[ok]))
            now = camctl.burnt(c, camctl.zone_mask(c.shape, box, zone), None if ref['lamps'] is None else cv2.resize(ref['lamps'].astype('u1'), (c.shape[1], c.shape[0]), interpolation=cv2.INTER_NEAREST) > 0)
            p95 = camctl.level(pic, box, ref['lamps'])[0]
            low = self.info['metered'].get('why') not in ('dim', 'dark') and not self.info['metered'].get('spared')
            if abs(float(np.median(step))) > 0.4 and float(np.mean(np.abs(step) > 0.25)) > 0.7:
                why.append('light')
            elif not ref['zoned'] and (box or zone) and (p95 > camctl.HIGH + 20 or low and p95 < camctl.LOW - 40):
                why.append('zone')  # the balls' place is known now, and it isn't what the camera was set for
            elif now > (0.01 if not ref['zoned'] else 0.02) and (not ref['zoned'] or now > 2 * ref['burnt'] + 0.01):
                why.append('burnt')
            else:
                return ''
        if (box or zone) and not ref['zoned'] and not why:
            ref['zoned'] = True
        return max(set(why), key=why.count) if why else ''

    def _faster(self):
        """locked and still slow: fewer dots may come faster. Goes back when they don't"""
        if self.want_how or self.info['size'] != (W, H) or self.info['opened'] != 1:
            return
        self.wait(1.6)
        was = self.distinct(1.5)
        if was >= 20:
            return
        first = self.info['via']
        for how in ('dshow-720', first):
            self.want_how, n = how, self.info['opened']
            end = self.clock.now() + 12
            while self.info['opened'] == n and self.clock.now() < end:
                self.wait(0.2)
            self.wait(3.0)
            if how == first or self.distinct(1.5) > 1.3 * was:
                break
        self.info['rate_tried'] = round(was, 1)

    def exposure_s(self):
        """seconds the shutter is open, and how that's known: set (and the picture agreed) | read | guess"""
        e = camctl.usable(_Through(self).read('exposure'), 'exposure')
        if e and not e['auto'] and not self.lies:
            return 2.0 ** e['value'], 'set'
        if e and not self.lies:
            return 2.0 ** e['value'], 'read'
        return 1 / 30, 'guess'

    def brightness(self, box=None):
        return camctl.level(self.pic, box)[0] if self.pic is not None else float('nan')

    # is it fine

    def distinct(self, span=2.0):
        """real pictures a second over the last span"""
        now = self.clock.now()
        with self.more:
            return sum(1 for t, c in self.seen if now - t <= span and not c) / span

    def health(self):
        now, i = self.clock.now(), self.info
        age = now - (self.seen[-1][0] if self.seen else self.start)
        out = []
        if not i['opened'] and age < 10 and i['why'] == 'opening':
            out.append(Check('camera', 1, age, 10, 'Opening the webcam', 'Wait a few seconds'))
        elif age > 1:
            out.append(Check('camera', 2, age, 1, 'No picture from the webcam', _cure(i['why'])))
        elif now - self.seen[0][0] >= 2 and self.distinct() < 25:
            n = self.distinct()
            out.append(Check('camera', 1 if n >= 12 else 2, n, 25, f'The webcam gives only {n:.0f} pictures a second', 'It works, balls count a little less. More light on the HIVE helps, and closing other programs'))
        else:
            out.append(Check('camera', 0, self.distinct(), 25, 'Webcam runs'))
        if i['stamp'] == 'arrival':
            out.append(Check('stamps', 1, i.get('rms_ms', float('nan')), 3, "The webcam doesn't say when a picture was taken", 'Close other programs'))
        on = [k for k, v in i['effects'].items() if v and k != 'error']
        if on:
            out.append(Check('effects', 1, len(on), 0, 'Windows may crop or change the picture', 'Switch off the camera effects in the Windows camera settings'))
        if i['settings'] and i['auto']:
            out.append(Check('exposure', 1, 1, 0, "The webcam chooses its exposure itself", 'It works, balls count a little less. Keep the light steady'))
        if i.get('size') == SMALL:
            out.append(Check('size', 1, 720, 1080, 'The webcam gives a smaller picture', 'It works, balls count a little less. Closing other programs may help'))
        if (i.get('white') or {}).get('why') in ('refused', 'does nothing'):
            out.append(Check('white', 1, 1, 0, "The webcam's colors can't be locked", 'It works. Keep the light steady'))
        lo, hi = np.percentile(self.pic, (5, 95)) if self.pic is not None else (0, 255)
        if age <= 1 and hi < 40 and hi - lo < 12:  # dark and nothing in it but noise
            out.append(Check('light', 1, float(hi), 40, 'The picture is black', 'Open the cover at the lens or press the camera key'))
            return out
        why = i['metered'].get('why')
        if why in ('dark', 'clipped'):
            say, cure = (('The HIVE is too dark', 'Turn a lamp on the HIVE') if why == 'dark' else ('The HIVE is too bright', 'Take the lamp or the sun off the HIVE'))
            out.append(Check('light', 1, i['metered'].get('p95', float('nan')), camctl.DARK if why == 'dark' else camctl.HIGH, say, cure))
        return out

    def close(self):
        self.alive = False
        for t in self.threads:
            t.join(3)
        if self.pool:
            self.pool.shutdown(wait=False, cancel_futures=True)
        if not self.threads and self.dev:
            self.dev.close()
        with self.lock:
            if self.ctl:
                self.ctl.close()
            self.ctl = None


class _Through:
    """what the Settler writes is remembered, so it can be put back after the device was away"""

    def __init__(self, cam):
        self.cam = cam

    def read(self, k):
        with self.cam.lock:
            try:
                self.cam.ctl = self.cam.ctl or self.cam._ctl(self.cam.info['name'] or '')
                return self.cam.ctl.read(k)
            except camctl.CameraOff:
                raise
            except Exception:
                return None

    def write(self, k, v, auto=False):
        r = self.cam.controls({k: 'auto' if auto else 'lock' if v is None else v})
        return r[k]['ok']


def _cure(why):
    w = why.lower()
    if 'no webcam' in w:
        return 'Switch the webcam on (camera key, or the slider at the lens)'
    if 'not allowed' in w or 'denied' in w:
        return 'Windows Settings, Privacy, Camera: allow desktop apps'
    if any(k in w for k in ('i/o error', 'input/output', 'in use', 'run graph')):
        return 'Close the other program that uses the webcam. None open: Windows Settings, Privacy, Camera, allow desktop apps'
    return 'Close other camera programs, then start Shot Cam again'


def controls(source, want):
    """what was read back: name -> dict(want, value, auto, ok). Files have no settings: {}"""
    return source.controls(want) if hasattr(source, 'controls') else {}


# --- files

def read_bin(path):
    """[(t, t_arrive, jpeg)] of frames/<burst>.bin; a tail torn off by a crash is left out"""
    raw, out, i = Path(path).read_bytes(), [], 0
    while i + HEAD.size <= len(raw):
        t, arrive, n = HEAD.unpack_from(raw, i)
        if i + HEAD.size + n > len(raw):
            break
        out.append((t, arrive, raw[i + HEAD.size:i + HEAD.size + n]))
        i += HEAD.size + n
    return out


def _order(p):
    return [int(x) if x.isdigit() else x for x in ''.join(c if c.isdigit() else f' {c} ' if not c.isalnum() else c for c in p.stem).split()], p.name


class FolderCam(Source):
    """A session folder, its frames folder, one .bin, one video or a folder of videos, as a camera.
    pace: as fast as it was filmed, times moved to now; else at once with the file's own times. Videos: other sizes are scaled to 1920 wide."""

    def __init__(self, path, pace=False, loop=False, clock=Clock, start=0.0, seconds=None):
        p = Path(path)
        d = p / 'frames' if (p / 'frames').is_dir() else p
        self.files = [p] if p.is_file() else sorted([f for f in d.iterdir() if f.suffix.lower() in {'.bin', *VIDEO}], key=_order)
        if not self.files:
            raise FileNotFoundError(f'no pictures in {path}')
        self.pace, self.loop, self.clock, self.start, self.seconds = pace, loop, clock, start, seconds
        self.info = dict(kind='file', name=str(p), w=W, h=H, fps=FPS, codec=None, file=None, stamp='file', copies=0, bad=0, why='')
        self.n, self.pic, self.shift, self.held, self.gen = 0, None, None, None, self._all()

    def _all(self):
        while True:
            for f in self.files:
                self.info['file'], self.pic, self.shift = f.name, None, None
                yield from self._bin(f) if f.suffix == '.bin' else self._video(f)
            if not self.loop:
                return

    def _bin(self, f):
        self.info['codec'] = 'mjpeg'
        yield from read_bin(f)

    def _video(self, f):
        with av.open(str(f)) as c:
            v = c.streams.video[0]
            cc = v.codec_context
            native = cc.name in MJPEG and (cc.width, cc.height) == (W, H)
            self.info.update(codec=cc.name, fps=float(v.average_rate or FPS), size=(cc.width, cc.height))
            if self.start:
                c.seek(int(self.start * 1e6))
            if not native:
                v.thread_type = 'AUTO'
            for x in c.demux(v) if native else c.decode(v):
                if x.pts is None or native and not x.size:
                    continue
                t = float(x.pts * x.time_base)
                if t < self.start - 1e-6:
                    continue
                if self.seconds is not None and t >= self.start + self.seconds:
                    return
                yield t, t, bytes(x) if native else self._scaled(x)

    @staticmethod
    def _scaled(x):
        im = x.to_ndarray(format='bgr24')
        h, w = im.shape[:2]
        if (w, h) != (W, H):
            k = min(W / w, H / h)
            nw, nh = round(w * k), round(h * k)
            im = cv2.resize(im, (nw, nh), interpolation=cv2.INTER_AREA if k < 1 else cv2.INTER_LINEAR)
            im = cv2.copyMakeBorder(im, (H - nh) // 2, (H - nh + 1) // 2, (W - nw) // 2, (W - nw + 1) // 2, cv2.BORDER_CONSTANT)
        return cv2.imencode('.jpg', im, QUALITY)[1].tobytes()

    def read(self, timeout=1.0):
        """None: the end (or, with pace, nothing within timeout)"""
        while True:
            self.held = self.held or next(self.gen, None)
            if self.held is None:
                self.info['why'] = 'end'
                return None
            t, arrive, jpeg = self.held
            if self.pace:
                now = self.clock.now()
                if self.shift is None:
                    self.shift = now - arrive
                if arrive + self.shift > now + timeout:
                    self.clock.sleep(timeout)
                    return None
                self.clock.sleep(max(0.0, arrive + self.shift - now))
                t, arrive = t + self.shift, arrive + self.shift
            self.held, pic = None, small(jpeg)
            self.n += 1
            if pic is not None:
                break
            self.info['bad'] += 1
        copy, self.pic = same(pic, self.pic), pic
        self.info['copies'] += copy
        return Frame(self.n, t, arrive, 'file', jpeg, copy)

    def __iter__(self):
        while (f := self.read()) is not None:
            yield f

    def health(self):
        return [Check('camera', 0, say='Pictures from a file')]


def open_source(path=None, **kw):
    return FolderCam(path, **kw) if path else LiveCam(**kw)


if __name__ == '__main__':
    from . import camcheck
    sys.exit(camcheck.main(sys.argv[1:]))
