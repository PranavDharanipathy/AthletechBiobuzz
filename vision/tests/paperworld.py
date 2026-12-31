"""Painted pictures good enough for the REAL parts (net, hive, search, flight, tuner), so the app is tried with them before the rendered world exists.
Flat colours, straight physics of tests/fakes.py: it proves the wiring, never the accuracy."""
import cv2
import numpy as np

from shotcam import geom, trust, worker
from tests import fakes
from tests.fastworld import World

SHIFT = 4
PARTS = {}
TRUE_POSE = {'hive': 'tests.paperworld:known', 'image': 'tests.paperworld:image'}  # a flag for paper.py and the tests: everything real but the pose
UP = b'\nUP '


class Pic(np.ndarray):
    pass


def image(jpeg):
    im = worker.image(jpeg).view(Pic)
    im.up = jpeg[jpeg.rindex(UP) + len(UP):].decode()
    return im


class known:
    """hive.py's answers without looking: the pose of the painted room"""
    @staticmethod
    def solve(imgs, cal=None, corners=None, clicks=None, person=None, color=None):
        up = imgs[-1].up
        return fakes.true_pose(tilt={'red': 30.0 if up == 'scoring' else -30.0, 'blue': -30.0})

    @staticmethod
    def refine(imgs, pose, color=None):
        p = known.solve(imgs)
        return p if p.up == pose.up else worker.changed(p, ok=False, why='the HIVE tipped')

    @staticmethod
    def tip(im, pose):
        return {c: (u, .5) for c, u in known.solve([im]).up.items()}

    @staticmethod
    def moved(a, b, color=None):
        return 0.0 if a.up == b.up else 99.0

    @staticmethod
    def learn(cal, poses):
        return poses[-1].cal


def poly(im, q, color):
    if np.isfinite(q).all():
        cv2.fillPoly(im, [np.round(q * (1 << SHIFT)).astype(np.int32)], color, cv2.LINE_AA, SHIFT)


def room(pose, seed=0):
    """BGR floor, wall, both HIVEs with ribs, legs and feet"""
    r = np.random.default_rng(seed)
    im = np.full((1080, 1920, 3), (168, 172, 176), np.uint8)
    for _ in range(40):
        x, y, w, h = r.integers(0, 1920), r.integers(0, 620), r.integers(30, 300), r.integers(20, 200)
        im[y:y + h, x:x + w] = r.integers(70, 190) + r.integers(-9, 9, 3)
    g = np.stack(np.meshgrid(np.arange(-12, 170, 12), np.arange(-12, 170, 12), indexing='ij'), -1).reshape(-1, 2)
    for x, y in g:
        c = geom.project(pose, [[x, y, 0], [x + 11.8, y, 0], [x + 11.8, y + 11.8, 0], [x, y + 11.8, 0]])[0]
        poly(im, c, (96, 97, 98) if (x + y) % 24 else (104, 105, 106))
    for bar in geom.FIELD['legs'] + geom.FIELD['foot_bars']:
        a, b = np.array(bar['line'])
        w = np.mean(bar['size']) / 2
        (p, q), z = geom.project(pose, [a, b])
        n = (q - p)[::-1] * [-1, 1] / np.linalg.norm(q - p)
        poly(im, np.array([p + n * w * pose.cal.f / z[0], q + n * w * pose.cal.f / z[1], q - n * w * pose.cal.f / z[1], p - n * w * pose.cal.f / z[0]]), (40, 40, 42))
    cells = [(c, e) for c in geom.COLORS for e in geom.ENDS]
    far = lambda k: -np.linalg.norm(geom.opening(k[0], k[1], pose.tilt[k[0]]).bottom - pose.camera)
    for c, e in sorted(cells, key=far):
        s, ink = (1 if e == 'scoring' else -1), (52, 40, 190) if c == 'red' else (170, 80, 30)
        put = lambda uh, a: geom.project(pose, geom.to_field(c, np.column_stack([uh[:, 0], np.full(len(uh), s * a), uh[:, 1]]), pose.tilt[c]))[0]
        for name, back in (('back', 1), ('opening', -1)):
            rim = geom.FIELD['rims'][name]
            i, o = np.array(rim['inner_line']), np.array(rim['outer_line'])
            if name == 'back':
                poly(im, put(i, rim['a']), (212, 214, 216))
            for a, b in ((rim['a'], rim['a'] + back * 1.0),):
                n = len(i)
                for k in range(n):
                    m = (k + 1) % n
                    poly(im, np.array([put(o, a)[k], put(o, a)[m], put(o, b)[m], put(o, b)[k]]), ink)
                    poly(im, np.array([put(i, a)[k], put(i, a)[m], put(i, b)[m], put(i, b)[k]]), ink)
                    poly(im, np.array([put(o, a)[k], put(o, a)[m], put(i, a)[m], put(i, a)[k]]), ink)
    return im


class Paper(World):
    """pictures of LINK's robot (rehearse/robot.py) as a webcam would send them"""

    def __init__(self, clock, robot, laptop, wait=None, seed=1, camera=(-50.0, 100.0, 45.0), row_s=.020, quality=88):
        super().__init__(clock, seed=seed)
        self.robot, self.when, self.wait, self.tips = robot, laptop, wait, 0
        robot.ball = self.left
        self.cam, self.row_s, self.quality = list(camera), row_s, quality
        self.rng = np.random.default_rng(seed)
        g = np.repeat(self.rng.normal(0, 2.2, (1080, 1920, 1)).astype(np.float32), 3, 2)
        self.grain = np.round(np.maximum(g, 0)).astype(np.uint8), np.round(np.maximum(-g, 0)).astype(np.uint8)
        self.truth = []  # (burst, u, h, in) of every ball

    def left(self, b):
        t, X, V = fakes.flight(b['turret'], b['aim'], b['elev'], b['v'])
        op = geom.opening('red', 'scoring', 30.0)
        c = fakes.crossing(op, t, X)
        goes = c is not None and trust.inside(fakes.fake_ball(h=c[2], u=c[1]), op) > .7
        if goes:
            k = t > c[0] + .04
            X[k] = op.bottom + op.poly.mean(0)[0] * op.U + 1.5 * op.H + 7 * op.N
        self.fly = [q for q in self.fly if self.clock() - q['t0'] < 2]
        self.fly.append({'t0': self.when(b['hub']), 't': t, 'X': X})
        self.inside += goes
        self.truth.append((b['burst'], c and c[1], c and c[2], goes, b['dist'], b['v']))

    def hive(self):
        now, w = self.clock(), self.robot.wish or {}
        if self.tilt_until is None and (self.back is None or now - self.back > 3) and ('TIP THE HIVE to' in w.get('l1', '') or self.inside >= 8):
            self.tilt_until, self.up, self.tips = now + 1.2, 'audience', self.tips + 1
        elif self.tilt_until and now > self.tilt_until:
            self.tilt_until, self.up, self.inside, self.back = None, 'scoring', 0, now

    def read(self, timeout=0.2):
        self.hive()
        if self.wait and self.clock() < self.next_frame:
            self.wait(min(timeout, self.next_frame - self.clock()))
        return super().read(timeout)

    def pose(self):
        return fakes.true_pose(camera=self.cam, row_s=self.row_s, tilt={'red': 30.0 if self.up == 'scoring' else -30.0, 'blue': -30.0})

    def seen_at(self, pose, b, stamp, dt):
        y = 540.0
        for _ in range(4):
            s = stamp + dt + geom.row_time(pose, y) - b['t0']
            if not 0 <= s <= b['t'][-1]:
                return None
            (x, y), z = geom.project(pose, np.array([np.interp(s, b['t'], b['X'][:, k]) for k in range(3)]))
            if not np.isfinite(x):
                return None
        return x, y, pose.cal.f * geom.BALL_R / z

    def picture(self, t):
        pose, key = self.pose(), (self.up, tuple(self.cam))
        if getattr(self, '_room', (None,))[0] != key:
            self._room = key, room(pose)
        im = self._room[1].copy()
        for b in self.fly:
            a, z = self.seen_at(pose, b, t, -1 / 256), self.seen_at(pose, b, t, 1 / 256)
            if a and z:
                r = 2 * a[2] + 4
                x0, y0 = (int(max(0, min(a[i], z[i]) - r)) for i in (0, 1))
                part = im[y0:int(max(a[1], z[1]) + r), x0:int(max(a[0], z[0]) + r)]
                if not part.size:
                    continue
                over = part.copy()
                p, q = (tuple(np.round((np.array(k[:2]) - [x0, y0]) * 16).astype(int).tolist()) for k in (a, z))
                cv2.line(over, p, q, (40, 190, 235), max(2, round(2 * a[2])), cv2.LINE_AA, 4)
                blur = np.hypot(a[0] - z[0], a[1] - z[1])
                w = min(1, 2 * a[2] / (blur + 1.4 * a[2]))
                part[:] = cv2.addWeighted(over, w, part, 1 - w, 0)
        im = cv2.GaussianBlur(im, (3, 3), .7)
        plus, minus = (np.roll(g, 37 * (self.fn % 5), 0) for g in self.grain)
        im = cv2.subtract(cv2.add(im, plus), minus)
        return cv2.imencode('.jpg', im, [cv2.IMWRITE_JPEG_QUALITY, self.quality])[1].tobytes() + UP + self.up.encode()


def clicks(pose, color='red'):
    """where a careful person clicks"""
    e = worker.scoring_end(pose, color)
    return np.concatenate([geom.project(pose, geom.rim(color, e, r, pose.tilt[color])[:2])[0] for r in geom.RIMS]).round().tolist()
