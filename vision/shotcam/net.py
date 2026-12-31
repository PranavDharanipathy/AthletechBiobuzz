"""The ball net: camera JPEGs in, evidence for flying balls out (vision/notes/DESIGN.md 3 and 6)."""
import json, os, threading, time
from collections import deque
from concurrent.futures import ThreadPoolExecutor

import av
import cv2
import numpy as np

from shotcam.types import Evidence

MODELS = os.path.join(os.path.dirname(os.path.abspath(__file__)), 'models')
STRIDE, GRID = 4, 32
BASE = float(np.log(.02 / .98))
_tls = threading.local()


def planes(jpeg):
    """-> Y [H, W], C [2, H/2, W/2] uint8 (Cb, Cr), the JPEG's own numbers. 4:2:2 loses every second chroma row"""
    if not hasattr(_tls, 'dec'):
        _tls.dec = av.CodecContext.create('mjpeg', 'r')
    try:
        f = _tls.dec.decode(av.Packet(bytes(jpeg)))[0]
    except (av.FFmpegError, IndexError):
        del _tls.dec
        raise ValueError('broken JPEG')
    W, H = f.width, f.height
    k = {'yuvj422p': 2, 'yuv422p': 2, 'yuvj420p': 1, 'yuv420p': 1}.get(f.format.name)
    if k is None:
        z = cv2.cvtColor(f.to_ndarray(format='bgr24'), cv2.COLOR_BGR2YCrCb)
        c = cv2.resize(z[..., 1:], (W // 2, H // 2), interpolation=cv2.INTER_AREA)
        return z[..., 0], np.stack([c[..., 1], c[..., 0]])
    p = [np.frombuffer(q, np.uint8).reshape(q.height, q.line_size)[:, :q.width] for q in f.planes[:3]]
    c = np.stack(p[1:])
    if k == 2:
        c = ((c[:, ::2].astype(np.uint16) + c[:, 1::2] + 1) >> 1).astype(np.uint8)
    return p[0].copy(), c


def cut(p, box):
    """the box out of one frame's planes, edges repeated where it hangs over"""
    (Y, C), (x, y, w, h) = p, box
    i, j = np.arange(y, y + h).clip(0, Y.shape[0] - 1), np.arange(x, x + w).clip(0, Y.shape[1] - 1)
    if i[0] == y and i[-1] == y + h - 1 and j[0] == x and j[-1] == x + w - 1:
        return Y[y:y + h, x:x + w], C[:, y // 2:(y + h) // 2, x // 2:(x + w) // 2]
    return Y[np.ix_(i, j)], C[np.ix_([0, 1], i[::2] // 2, j[::2] // 2)]


def devices():
    import onnxruntime as ort
    have = ort.get_available_providers()
    out = []
    if 'DmlExecutionProvider' in have:
        out += ['dml:0', 'dml:1']
    if 'CUDAExecutionProvider' in have:
        out.append('cuda:0')
    return out + ['cpu']


def session(path, dev):
    import onnxruntime as ort
    o = ort.SessionOptions()
    o.log_severity_level = 3
    kind, _, n = dev.partition(':')
    if kind == 'cpu':
        o.intra_op_num_threads = min(4, max(1, (os.cpu_count() or 4) // 2))
        return ort.InferenceSession(path, o, providers=['CPUExecutionProvider'])
    if kind == 'dml':
        o.enable_mem_pattern = False
        o.execution_mode = ort.ExecutionMode.ORT_SEQUENTIAL
        p = ('DmlExecutionProvider', {'device_id': int(n)})
    else:
        o.use_deterministic_compute = True  # else two calls differ by up to .05; costs 1.7 ms a picture
        p = ('CUDAExecutionProvider', {'device_id': int(n), 'cudnn_conv_algo_search': 'HEURISTIC'})
    s = ort.InferenceSession(path, o, providers=[p])
    if s.get_providers()[0] == 'CPUExecutionProvider':
        raise RuntimeError(dev + ' not there')
    return s


class Eyes:
    def __init__(self, models=MODELS, device='auto', shape=(1024, 896), workers=4):
        self.models = models
        with open(os.path.join(models, 'card.json')) as f:
            self.card = json.load(f)
        self.pool = ThreadPoolExecutor(workers, 'decode')
        self.times, self.device, self.speed, self.cs = deque(maxlen=30), None, {}, None
        self.order = self.rank(shape) if device in ('auto', None, '') else [device] + [d for d in devices() if d != device]
        self.next()

    def path(self, dev):
        return os.path.join(self.models, self.card['files']['int8' if dev == 'cpu' else 'fp16'])

    def rank(self, shape):
        """20 runs on every device that starts, the fastest first"""
        w, h = shape
        x = {'y': np.random.default_rng(0).integers(0, 255, (1, 3, h, w), np.uint8), 'c': np.full((1, 6, h // 2, w // 2), 128, np.uint8)}
        for d in devices():
            try:
                s = session(self.path(d), d)
                t = []
                for _ in range(22):
                    a = time.perf_counter()
                    s.run(None, x)
                    t.append(time.perf_counter() - a)
                self.speed[d] = 1000 * float(np.median(t[2:]))
            except Exception as e:
                self.speed[d] = float('inf')
        return sorted((d for d in self.speed if self.speed[d] < float('inf')), key=self.speed.get)

    def next(self):
        """the next device that starts"""
        why = ''
        while self.order:
            d = self.order.pop(0)
            try:
                self.s, self.device = session(self.path(d), d), d
                self.times.clear()
                return
            except Exception as e:
                why = str(e)
        raise RuntimeError('no device runs the ball net: ' + why)

    def ms(self):
        return 1000 * float(np.median(self.times)) if self.times else float('nan')

    def maps(self, y, c):
        """[1, 3, H, W], [1, 6, H/2, W/2] uint8 -> [6, H/4, W/4]: logit of flying, dx, dy, log radius, logit of the visible share, logit of resting"""
        while True:
            try:
                a = time.perf_counter()
                o = self.s.run(None, {'y': y, 'c': c})[0][0]
                self.times.append(time.perf_counter() - a)
                if not np.isfinite(o).all():
                    raise RuntimeError('not a number')
            except Exception:
                self.next()
                continue
            if self.order and len(self.times) == 30 and np.percentile(self.times, 95) > .1:
                self.next()
            return o

    def evidence(self, frames, box):
        """frames in order, box x, y, w, h. Copies and broken frames are not seen, their neighbours are the next real ones"""
        x0, y0 = (int(np.floor(q / STRIDE)) * STRIDE for q in box[:2])
        w, h = (int(np.ceil(q / GRID)) * GRID for q in box[2:])
        N, sh = len(frames), (h // STRIDE, w // STRIDE)

        def one(f):
            if f is None or f.copy or not f.jpeg:
                return None
            try:
                return cut(planes(f.jpeg), (x0, y0, w, h))
            except ValueError:
                return None

        jobs = deque()
        todo = iter(frames)
        P, L, seen = {}, np.full((N, *sh), -1.5, np.float16), np.zeros(N, bool)
        dx, dy, rad = (np.zeros((N, *sh), np.float32) for _ in range(3))
        # decoding runs a few frames ahead, the net takes them in order
        got, k, last, cur = 0, 0, None, None

        def decoded():
            nonlocal got
            while len(jobs) < 8:
                f = next(todo, self)
                if f is self:
                    break
                jobs.append(self.pool.submit(one, f))
            if not jobs:
                return None
            got += 1
            return got - 1, jobs.popleft().result()

        def real():
            while True:
                q = decoded()
                if q is None or q[1] is not None:
                    return q

        cur = real()
        while cur is not None:
            nxt = real()
            n = cur[0]
            tri = [(last or cur)[1], cur[1], (nxt or cur)[1]]
            o = self.maps(np.stack([q[0] for q in tri])[None], np.concatenate([q[1] for q in tri])[None]).astype(np.float32)
            L[n], dx[n], dy[n], rad[n], seen[n] = np.clip(o[0] - BASE, -1.5, 6), o[1] * STRIDE, o[2] * STRIDE, np.exp(np.clip(o[3], -2, 5)), True
            last, cur = cur, nxt
        t = np.array([getattr(f, 't', np.nan) for f in frames], float)
        return Evidence(t, x0, y0, STRIDE, L, dx, dy, rad, seen)

    def corners(self, img):
        """BGR picture -> 44 x (x, y, score) in its pixels, order geom.corners44. All scores 0 when there is no corners net or it fails"""
        f = self.card['files'].get('corners')
        if not f:
            return np.zeros((44, 3))
        if self.cs is None:
            for d in dict.fromkeys([self.device, 'cpu']):
                try:
                    self.cs = session(os.path.join(self.models, f), d)
                    break
                except Exception:
                    continue
            if self.cs is None:
                return np.zeros((44, 3))
        k = min(960 / img.shape[1], 540 / img.shape[0])
        q = cv2.resize(img, None, fx=k, fy=k, interpolation=cv2.INTER_AREA if k < 1 else cv2.INTER_LINEAR)
        q = cv2.copyMakeBorder(q, 0, 544 - q.shape[0], 0, 960 - q.shape[1], cv2.BORDER_REPLICATE)
        try:
            h = self.cs.run(None, {'bgr': q.transpose(2, 0, 1)[None]})[0][0].astype(np.float32)
        except Exception:
            self.cs = None
            return np.zeros((44, 3))
        return peaks(h) * [1 / k, 1 / k, 1]


def peaks(heat):
    """[44, h, w] -> [44, 3]: the best cell of each map, finer by a parabola through the logs of its neighbours"""
    n, h, w = heat.shape
    L = np.log(np.pad(np.clip(heat, 1e-6, 1), ((0, 0), (1, 1), (1, 1)), constant_values=1e-6))
    y, x = np.divmod(heat.reshape(n, -1).argmax(1), w)
    i = np.arange(n)
    m = L[i, y + 1, x + 1]

    def fine(a, z):
        return np.clip((a - z) / (2 * np.minimum(a - 2 * m + z, -1e-4)), -.5, .5)

    dx, dy = fine(L[i, y + 1, x], L[i, y + 1, x + 2]), fine(L[i, y, x + 1], L[i, y + 2, x + 1])
    return np.column_stack([(x + .5 + dx) * STRIDE, (y + .5 + dy) * STRIDE, heat[i, y, x]])
