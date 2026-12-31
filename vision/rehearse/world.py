"""The full world (DESIGN 12): rendered pictures of what the made-up robot really shoots, for the real app. Truth lives here and is never tuned to help the program (TESTING.md).

    w = World(seed=3, light='garage')      is the app's Source and its Robot, on its own clock
    r = Run(w); r.finish(); r.judge()      a whole session of the real app; how good its table really is

The shooter's physics is rehearse/fast.py's Robot (the tuner doesn't know it), robot and person are rehearse/robot.py, flights and the CELL train/balls.py, pictures train/player.py.
Only pictures in which something moves are rendered; between bursts five pictures of the still room go round."""
import gc
import json
import math
import re
import sys
import time
from dataclasses import replace
from pathlib import Path

import cv2
import numpy as np

VISION = Path(__file__).resolve().parents[1]
sys.path[:0] = [p for p in (str(VISION), str(VISION / 'train')) if p not in sys.path]

from rehearse import fast
from rehearse.robot import Direct, FakeRobot
from shotcam import geom
from shotcam.types import Cal, Frame, Pose, H, W

FPS, LATE, IDLE = 30.0, .075, 16
STAY = .35 * geom.BALL_R  # train/balls.py: closer to the edge than this it's a rim hit


def camera(rng, blue=30.0):
    """a laptop near the planned spot, a lens and a readout of its own"""
    f = 960 / math.tan(math.radians(rng.uniform(62, 88)) / 2)
    at = np.array([-50, 100, 45.0]) + rng.uniform(-1, 1, 3) * [15, 15, 9]
    R, t = geom.look_at(at, np.array([66, 94, 44.0]) + rng.normal(0, 3, 3), rng.normal(0, 1.5))
    tilt = {'red': 30.0, 'blue': float(blue)}
    cal = Cal('made up', f, 0.0, float(rng.uniform(-.05, .05)), 0.0, float(rng.uniform(.010, .030)), 0.0, 'truth')
    return Pose(R, t, cal, tilt, {k: 'scoring' if v > 0 else 'audience' for k, v in tilt.items()}, ok=True)


class World(Direct):
    """shotcam.link.Robot's functions from Direct, shotcam.cam.Source's read(), one clock"""

    def __init__(self, seed=0, light=None, lux=None, fault='none', quick=.3, mistakes=0.0, people=2, build=.15, jitter=.002, drop=0.0, copy=0.0, pose=None, spp=14, exposure=1 / 128, engine=None):
        import player
        r = self.rng_w = np.random.default_rng([seed, 40])
        self.seed, self.fault = seed, fault
        self.pose = pose or camera(r, 30 if r.random() < .5 else -30)
        self.bot = fast.Robot(seed, fault)
        self.fake = FakeRobot(seed=seed, quick=quick, mistakes=mistakes, exit=self.exit, ball=self.left)
        super().__init__(self.fake, seed=seed)
        place = (*self.fake.turret_xy(), -math.pi / 2)
        self.player = player.Player(self.pose, tilt=self.pose.tilt, light=light, lux=lux, exposure=exposure, seed=seed, people=people, build=build, readout=self.pose.cal.row_s, jitter=0.0, robot=place, spp=spp, engine_=engine)
        self.info = {'name': 'made-up camera'}
        self.jitter, self.drop, self.copy = jitter, drop, copy
        self.n, self.next, self.first = 0, 0.0, None
        self.tl = {k: ([-1.0], [v]) for k, v in self.pose.tilt.items()}  # deg of both HIVEs over time
        self.shots, self.rest, self.paths, self.busy = [], [], [], 0.0
        self.launches, self.seen, self.idle, self.idle_key = [], [], [], None
        self.words, self.tip_at, self.back_at = '', None, None
        self.parked, self.by_hub = 0.0, False
        self.frozen_until, self.spoil, self.dim = -1.0, None, 1.0
        self.rendered, self.spent = 0, 0.0
        self.hooks = []  # f(world), called every step: rehearse/faults.py

    # ---- truth

    def exit(self, wheel, idx, rng):
        """fast.Robot's own launch: speed in/s, hood deg"""
        b, x = self.bot, math.log(max(wheel, 300) / 1500)
        lg = math.log(b.g) + b.s * x + b.q * x * x + b.later_gain * (idx > 0) + rng.gauss(0, b.sv) - b.wear * len(self.launches) / 4
        lg += b.bump * math.exp(-.5 * ((self.fake.true_dist() - b.bump_d) / 5) ** 2) + (math.log(1 - b.slip_by) if rng.random() < b.slip else 0)
        return wheel * fast.SURF * math.exp(lg), b.angle + b.angle_slope * 3 * x + rng.gauss(0, b.sth)

    @property
    def lift(self):
        return self.bot.cl0 + self.bot.cls

    def left(self, b):
        """a ball leaves the robot"""
        import balls
        t0 = (b['hub'] - self.h0) / (1 + self.ppm * 1e-6)
        x, y, _ = b['turret']
        e, a = math.radians(b['elev']), math.radians(b['aim'])
        thin = self.bot.k / balls.K  # heavier or lighter than the field's ball
        r = np.random.default_rng([self.seed, 41, len(self.launches)])
        self.shots.append(dict(t0=t0, p=[x, y, self.bot.z], v=[b['v'] * math.cos(e) * math.cos(a), b['v'] * math.cos(e) * math.sin(a), b['v'] * math.sin(e)],
                               cd=thin * (self.bot.cd + r.normal(0, self.bot.scd)), lift=thin * (self.lift + r.normal(0, self.bot.scl)), spin=100))
        self.launches.append(dict(b, t0=t0, burst_id=b['burst']))
        self.fly()

    def fly(self):
        import balls
        now = {k: float(self.deg(k, self.shots[0]['t0'] - .3)) for k in self.tl}
        self.out = balls.burst(self.shots, now, ('red', 'scoring'), np.random.default_rng([self.seed, 42, len(self.launches) - len(self.shots)]), inside=len(self.rest))
        self.paths = self.out['balls']
        for q, l in zip(self.paths[len(self.rest):], self.launches[-len(self.shots):]):
            l.update(outcome=q['outcome'], u=q['u'], h=q['h'], t_cross=q['t_cross'])
        if self.out['tipped'] is not None:
            self.tl['red'] = tuple(np.asarray(v) for v in self.out['tilt']['red'])
        self.busy = self.shots[-1]['t0'] + 2.0
        if self.out['tipped'] is not None:
            a, b = self.tl['red']  # a real CELL takes 2-3 s to come down
            self.busy = max(self.busy, float(a[np.flatnonzero(np.diff(b))[-1] + 1]) + .4)

    def deg(self, k, t):
        return np.interp(t, *self.tl[k])

    def landed(self):
        """the burst is over: what lies in the CELL stays there"""
        up = self.deg('red', self.t) > 0
        self.rest = [q['p'][-1] for q in self.paths if q['outcome'] == 'in'] if up else []
        self.shots, self.paths = [], []
        self.tl['red'] = ([self.t], [30.0 if up else -30.0])

    @property
    def inside(self):
        return len(self.rest)

    # ---- the person at the HIVE

    def want(self, d):
        self.words = d.get('l1', '')
        return super().want(d)

    def drive_again(self):
        """the driver has parked and still reads DRIVE TO: they move to where it says. by_hub: they read the Driver Hub, not the page"""
        f, p, w = self.fake, self.fake.person, self.fake.wish
        words = f.rules.line() if self.by_hub else self.words
        by = re.match(r'(Farther|Closer) by (\d+) in', self.words)  # only the page says this one
        if not ((by or words.startswith(('DRIVE TO', 'CHECK: DRIVE TO')) or ' closer' in words or ' farther' in words) and w and w['dist'] == w['dist'] and f.localized and f.speed < .1 and p.goal is None and p.next is None and p.todo == 'work' and not p.holding and not self.shots):
            self.parked = self.t
        elif self.t - self.parked > 3:
            to = f.believed_dist() + int(by[2]) * (1 if by[1] == 'Farther' else -1) if by else w['dist']
            self.parked, (x, y, h) = self.t, p.stand(to + p.rng.gauss(0, .3 if by else .8), w['side'])
            p.drive(x - f.error[0], y - f.error[1], h)

    def hand(self):
        t = self.t
        up = self.deg('red', t) > 0
        if self.shots or t < self.tl['red'][0][-1]:  # nobody pushes a HIVE that still swings because the page is a picture late
            return
        if self.tip_at is None and self.back_at is None:
            if up and self.words.startswith('TIP THE HIVE to') and self.rest:  # an empty one isn't tipped again: the page has a button for that
                self.tip_at = t + 1.0
            elif not up and ('tip it back' in self.words.lower() or self.words == 'TIP THE HIVE BACK'):
                self.back_at = t + 1.5
        if self.tip_at is not None and t >= self.tip_at:
            self.tl['red'], self.rest, self.tip_at = ([t, t + .7], [30.0, -30.0]), [], None
        if self.back_at is not None and t >= self.back_at:
            self.tl['red'], self.rest, self.back_at = ([t, t + .7], [-30.0, 30.0]), [], None

    # ---- time

    def step(self, dt=1 / FPS):
        self.advance(dt)
        if self.shots and self.t > self.busy:
            self.landed()
        self.drive_again()
        self.hand()
        for f in self.hooks:
            f(self)

    # ---- pictures

    def film(self, t, paths, tilt, n=None):
        a = time.time()
        f, tr = self.player.burst(paths, tilt, t0=t, seconds=1.01 / FPS, dim=self.dim, first_n=self.n if n is None else n)
        self.rendered, self.spent = self.rendered + 1, self.spent + time.time() - a
        return f[0].jpeg, tr['frames'][0]

    def still(self):
        """IDLE pictures of the room as it stands, forward and back"""
        tilt = {k: float(self.deg(k, self.t)) for k in self.tl}
        key = (tuple(tilt.values()), len(self.rest), self.dim, id(self.player))
        if key != self.idle_key:
            paths = [dict(t=np.array([-1.0, 1e9]), p=np.stack([p, p]), kind='pollen') for p in self.rest]
            self.idle = [self.film(1.0 + i / FPS, paths, tilt, 100000 + self.n * IDLE + i)[0] for i in range(IDLE)]  # noise of its own for each
            self.idle_key = key
        i = self.n % (2 * IDLE - 2)
        return self.idle[i if i < IDLE else 2 * IDLE - 2 - i]

    def moving(self, t):
        if any(np.ptp(self.deg(k, np.linspace(t - .02, t + .06, 5))) > .05 for k in self.tl):
            return True
        return bool(self.shots) and self.shots[0]['t0'] - .06 < t < self.busy

    def read(self, timeout=0.0):
        """the next picture that has had time to arrive"""
        t = self.next
        if self.t < t + LATE:
            return None
        self.next = t + 1 / FPS
        self.n += 1
        r = self.rng_w
        if t < self.frozen_until or r.random() < self.drop:
            return None if t < self.frozen_until else self.read()
        if r.random() < self.copy and self.first is not None:
            return Frame(self.n, t, t + LATE, 'device', self.first, True)
        moving = self.moving(t)
        if moving:
            # balls that lie still since long fly as paths of one place
            tilt = {k: (np.asarray(a, float), np.asarray(b, float)) if len(a) > 1 else float(b[0]) for k, (a, b) in self.tl.items()}
            jpeg, truth = self.film(t, self.paths, tilt)
            self.seen.append(dict(n=self.n, t=t, balls=[[self.n_ball(b[0]), *b[1:]] for b in truth['balls']]))
        else:
            jpeg = self.still()
        if self.spoil:
            jpeg = self.spoil(jpeg, t)
        self.first = jpeg
        stamp = t + self.player.exposure / 2 + r.normal(0, self.jitter)
        if moving:
            self.seen[-1]['stamp'] = stamp
        return Frame(self.n, stamp, t + LATE, 'device', jpeg)

    def n_ball(self, j):
        """path number -> number in launches, -1 = lay inside before"""
        return len(self.launches) - len(self.shots) + j - len(self.rest) if j >= len(self.rest) else -1

    def moved(self, pose):
        """the laptop stands somewhere else now"""
        c = self.player.cam
        self.pose = pose
        c.update(pos=pose.camera, X=pose.R[0], Y=pose.R[1], Z=pose.R[2])
        self.player.still = self.player.still_key = self.idle_key = None

    # ---- how good is a table, really

    def contacts(self):
        """wheel at contact / target, by ball number, from this robot's own bursts"""
        g, last = {}, None
        for l in self.launches:
            k = 0 if last is None or l['burst_id'] != last else k + 1
            last = l['burst_id']
            g.setdefault(min(k, 3), []).append(l['wheel'] / l['target'])
        return [np.array(g.get(k) or g.get(0) or [1.0]) for k in range(4)]

    def rate(self, d, v, n=480):
        """P(goes in and stays) at distances d [k], targets v [k, m]: fresh pose error, 4 balls a press, the robot as it is NOW"""
        b, r = self.bot, np.random.default_rng(5)
        idx, c = np.arange(n) % 4, self.contacts()
        w = np.asarray(v, float)[..., None] * np.array([c[i][r.integers(len(c[i]))] for i in idx])
        e, slips = r.normal(size=(5, n)), r.random(n)
        D = np.asarray(d, float)[:, None, None] + .8 * e[4]
        x = np.log(w / 1500)
        lg = np.log(b.g) + b.s * x + b.q * x * x + b.later_gain * (idx > 0) + b.sv * e[0] + b.bump * np.exp(-.5 * ((D - b.bump_d) / 5) ** 2) + np.where(slips < b.slip, math.log(1 - b.slip_by), 0)
        D = np.broadcast_to(D, w.shape)
        h, u, into, along, _, ok = fast.cross(w * fast.SURF * np.exp(lg), b.angle + b.angle_slope * 3 * x + b.sth * e[1], b.z, b.k, b.cd + b.scd * e[2], 0.0, self.lift, 0.0, .8, D, fast.phi_of(D) + 4)
        op = geom.opening('red', 'scoring', 30.0)
        q = np.roll(op.poly, -1, 0) - op.poly
        m = np.stack([-q[:, 1], q[:, 0]], -1) / np.linalg.norm(q, axis=1)[:, None]
        p = np.stack([u + D * np.radians(.3 * e[3]), h], -1)
        inside = ((p[..., None, :] - op.poly) * m).sum(-1).min(-1)
        return ((ok > 0) & (inside > STAY)).mean(-1)

    def judge(self, table):
        """-> worst make rate / best possible over the covered distances of 42-72 in, where, the whole curve"""
        d = np.asarray(table.d, float)
        grid = np.exp(np.linspace(math.log(1150), math.log(fast.W_TOP), 36))
        best = self.rate(d, np.tile(grid, (len(d), 1))).max(1)
        got = self.rate(d, np.asarray(table.v, float)[:, None])[:, 0]
        ratio, use = got / np.maximum(best, .02), (d >= 42) & (best >= .5)
        i = int(np.argmin(np.where(use, ratio, 9)))
        return dict(worst=float(ratio[i]), at=float(d[i]), got=got.round(3).tolist(), best=best.round(3).tolist())


# ---- parts for the app: today's net on a device of our choice, never quietly another one

NET = {'models': None, 'device': 'cuda:0', 'name': ''}


class Eyes:
    def __new__(cls, models=None, device='auto'):
        from eval import split
        d = NET['models'] or split.pin()[0]
        e, NET['name'] = split.eyes(d, NET['device'])
        return e


PARTS = {'eyes': 'rehearse.world:Eyes'}
NOW = [None]  # the world whose truth TruthEyes may read


class TruthEyes:
    """evidence from what the renderer really drew instead of the net: seconds instead of minutes a burst. Tests everything but the net. Says so in every row"""
    device, order = 'truth', []

    def __init__(self, models=None, device='auto'):
        NET['name'] = 'truth, no net'

    def corners(self, img):
        return np.zeros((44, 3))

    def ms(self):
        return 1.0

    def evidence(self, frames, box):
        from shotcam.types import Evidence
        w, st = NOW[0], 4
        x0, y0 = int(box[0]) // st * st, int(box[1]) // st * st
        nw, nh = -(-int(box[2]) // 32) * 32, -(-int(box[3]) // 32) * 32
        N, r = len(frames), np.random.default_rng([w.seed, 45, int(frames[0].t * 1000) if frames else 0])
        L = r.normal(-1.3, .15, (N, nh // st, nw // st)).astype('f4')
        dx, dy, rad = (np.zeros_like(L) for _ in range(3))
        truth = {q['stamp']: q['balls'] for q in w.seen}  # by time: a frame read from the session's file has another number

        def put(k, x, y, s, top):
            cx, cy = (x - x0) / st, (y - y0) / st
            for j in range(max(0, int(cy) - 3), min(nh // st, int(cy) + 4)):
                for i in range(max(0, int(cx) - 3), min(nw // st, int(cx) + 4)):
                    v = top - 1.2 * ((i + .5 - cx) ** 2 + (j + .5 - cy) ** 2)
                    if v > L[k, j, i]:
                        L[k, j, i], dx[k, j, i], dy[k, j, i], rad[k, j, i] = v, x - x0 - (i + .5) * st, y - y0 - (j + .5) * st, s
        for k, f in enumerate(frames):
            for who, x, y, hx, hy, s, seen, z in truth.get(f.t, ()):
                # as often as the real net on real shots (gate N3): .97 of the pictures, less when half hidden, not when it lies still
                if who >= 0 and r.random() < .97 * min(1, seen / .4) and max(abs(hx), abs(hy)) > .3:
                    put(k, x + r.normal(0, 1.2), y + r.normal(0, 1.2), s, r.uniform(1.5, 6))
            for _ in range(r.poisson(2)):
                put(k, x0 + r.random() * nw, y0 + r.random() * nh, 10, r.uniform(0, 5))
        return Evidence(np.array([f.t for f in frames]), x0, y0, st, L.clip(-1.5, 6).astype('f2'), dx, dy, rad, np.array([not f.copy for f in frames], bool))


def no_light_test(frames, eyes, pose, opening, box, **kw):
    return 40, 40


TRUTH = {'eyes': 'rehearse.world:TruthEyes', 'light': 'rehearse.world:no_light_test'}


class Clock:
    def __init__(self, world):
        self.w = world

    def __call__(self):
        return self.w.t


def patient(inline):
    """a full PC: the product starts a fresh process and tries the job again, here the same process waits"""
    real = inline.submit

    def submit(job):
        for k in range(5):
            try:
                return real(job)
            except Exception as e:
                if 'memory' not in f'{type(e).__name__} {e}'.lower() or k == 4:
                    raise
                gc.collect()
                time.sleep(20)
    inline.submit = submit
    return inline


class Run:
    """the real App on a World, stepped by hand: a second of the session costs what it costs"""

    def __init__(self, world, root, name='a', parts=None):
        from shotcam import worker
        from shotcam.app import App
        from shotcam.session import Session
        self.world, self.root, self.parts = world, Path(root), {**PARTS, **(parts or {})}
        NOW[0] = world
        folder = self.root / name
        self.session = Session(folder) if folder.exists() else Session.new(self.root, name)
        self.app = App(self.session, world, world, patient(worker.Inline(self.session.dir, self.parts, self.session)), Clock(world))
        self.story, self.said = [], None
        self.moused, self.asked, self.clicked, self.told, self.told_tip = -99.0, None, 0, 0, 0.0

    def step(self):
        w = self.world
        w.step()
        while (f := w.read()) is not None:
            self.app.on_frame(f)
        self.app.tick()
        self.app.pulse()
        self.mouse()
        if w.launches and not w.shots and self.told != len(w.launches):  # a session that is stopped can be judged too
            self.told = len(w.launches)
            (self.session.dir / 'world_truth.json').write_text(json.dumps(dict(seed=w.seed, camera=w.pose.camera, f=w.pose.cal.f, k1=w.pose.cal.k1, row_s=w.pose.cal.row_s, nudges=getattr(w, 'nudges', []), balls=w.launches), default=lambda v: v.tolist() if hasattr(v, 'tolist') else str(v)))
        now = (self.app.phase, self.app.big)
        if now != self.said:
            self.said = now
            self.story.append((round(w.t, 1), *now, self.app.small))

    def mouse(self):
        """the person at the laptop: clicks what the page asks for, 5 px off, and says honestly whether the drawing fits"""
        w, a = self.world, self.app
        if w.t - self.moused < 6 or a.pending or a.rec:
            return
        true, view = w.pose, getattr(w, 'view', lambda px: px)
        if a.phase == 'camera' and 'again' in a.buttons and getattr(w, 'keeps', False):
            self.moused, w.kept = w.t, getattr(w, 'kept', 0) + 1
            a.press('again')
            return
        if a.phase == 'check' and 'again' in a.buttons and 'in a row' in f'{a.big} {a.small}':  # nothing is wrong that he could see: once more
            self.moused, w.again = w.t, getattr(w, 'again', 0) + 1
            a.press('again')
            return
        up = 'scoring' if w.deg('red', w.t) > 0 else 'audience'
        still = up == 'scoring' and not w.shots and w.t > w.tl['red'][0][-1]
        if not still or w.rest or not {'emptied', 'back'} & set(a.buttons):
            self.told_tip = w.t
        elif w.t - self.told_tip > 2:  # emptied, tipped back and at rest, and the page asks for a word
            self.moused, self.told_tip, w.by_hand = w.t, w.t, getattr(w, 'by_hand', 0) + 1
            a.press('back' if 'back' in a.buttons else 'emptied')
            return
        if 'fits' in a.buttons and a.plan.get('pose') is not None:
            p, x = a.plan['pose'], geom.aim_point(geom.opening('red', up, float(w.deg('red', w.t))))
            off = np.hypot(*(geom.project(p, x)[0] - view(geom.project(true, x)[0])))
            self.moused = w.t
            a.press('fits' if off < 25 and p.up['red'] == up else 'doesnt')
        elif 'corners' in a.buttons:
            if self.asked is None:
                self.asked = w.t
            if w.t - self.asked < 5:  # finding the corners takes a while
                return
            r, self.moused, self.asked, self.clicked = np.random.default_rng([w.seed, 66, self.clicked]), w.t, None, self.clicked + 1
            X = np.concatenate([np.concatenate([geom.rim('red', up, e, float(w.deg('red', w.t)))[:2] for e in geom.RIMS]), geom.feet()])
            px, z = geom.project(true, X)
            px = view(px)
            feet = [i for i in range(4, 8) if z[i] > 10 and 8 < px[i][0] < 1912 and 8 < px[i][1] < 1072][:3]
            xy = px + r.normal(0, 5 / 2 ** .5, px.shape)
            a.press('corners', xy=xy[:4].tolist())
            if len(feet) > 1:
                a.press('corners', xy=xy[feet].tolist(), feet=True)
        else:
            self.asked = None

    def finish(self, seconds=900, stuck=90, log=None):
        """-> why it ended: saved | failed | stuck: <what the page says> | time"""
        last, at = None, 0.0
        while self.world.t < seconds:
            self.step()
            if self.app.saved:
                return 'saved'
            if self.app.failed:
                return 'failed'
            n = (len(self.app.plan.get('bursts', [])), self.app.burst)
            if n != last:
                last, at = n, self.world.t
                if log:
                    log(f'{self.world.t:6.1f} s  burst {n[1]}  {self.app.word}  [{self.world.rendered} pictures, {self.world.spent:.0f} s]')
            if self.world.t - at > stuck:
                return f'stuck: {self.app.big}. {self.app.small}'
        return 'time'

    def judge(self):
        t = self.app.saved or self.app.plan.get('table')
        return self.world.judge(t) if t is not None else None

    def balls(self):
        """what the program found against what flew: one row a launch that the app took a burst of"""
        bursts, out = {b.id: b for b in self.app.plan.get('bursts', [])}, []
        for l in self.world.launches:
            b = bursts.get(l['burst_id'])
            if b is None:
                continue
            near = [k for k in b.balls if abs(k.t0 - l['t0']) < .06]
            k = min(near, key=lambda k: abs(k.t0 - l['t0'])) if near else None
            out.append(dict(burst=b.id, used=b.used, d=l['dist'], t0=l['t0'], h=l.get('h'), u=l.get('u'), truth=l.get('outcome'), found=k is not None,
                            **(dict(h_got=k.h, sd=float(math.sqrt(k.cov[1, 1])), got=k.outcome, grade=k.grade, marks=len(k.marks), possible=k.possible) if k else {})))
        ghosts = sum(len(b.balls) for b in bursts.values()) - sum(q['found'] for q in out)
        return out, ghosts


# ---- bursts on disk for the light gates: a seed fixes room, camera, robot and throws, only the light differs. Rendered once, judged by every version of the program

FILMS = Path(__file__).resolve().parents[1] / 'data' / 'eval' / 'film'
SETS = {'normal': ('garage', 'gym', 'window')}  # warm and glare: data/render/light-test, made by RENDER


def throws(seed):
    """what is thrown and what the robot says about it"""
    import balls
    from tests.flightworld import least_side
    r, b = np.random.default_rng([seed, 60]), fast.Robot(seed, 'none')
    op = geom.opening('red', 'scoring', 30.0)
    aim, into = geom.aim_point(op), math.atan2(op.N[1], op.N[0])
    d = (34., 36., 45., 54., 66., 72.)[seed % 6]
    a = into + math.radians((1 if seed // 6 % 2 else -1) * (least_side(d) + r.uniform(0, 8)))
    at = aim[:2] - d * np.array([math.cos(a), math.sin(a)])
    thin = b.k / balls.K

    def shot(v, t0, hood, side, cd, lift):
        return balls.shot(at, aim[:2], v, hood=hood, side=side, t0=t0, z=b.z, cd=thin * cd, lift=thin * lift)
    go = lambda s, k: balls.burst(s, {'red': 30, 'blue': 30}, ('red', 'scoring'), np.random.default_rng([seed, 61, k]), tip_at=99)
    lift = b.cl0 + b.cls
    grid = np.arange(170, 340, 4.)
    h = np.array([go([shot(v, 0., b.angle, 0., b.cd, lift)], 0)['balls'][0]['h'] for v in grid], float)
    v = grid[np.nanargmin(np.abs(h - 5.5))] * (1 + r.normal(0, .02))
    t0 = 3.3 + np.concatenate([[0], np.cumsum(r.uniform(.15, .6, 3))])
    shots = [shot(v * (1 + r.normal(0, .015)), t, b.angle + r.normal(0, b.sth), r.normal(0, .6), b.cd + r.normal(0, b.scd), lift + r.normal(0, b.scl)) for t in t0]
    out = go(shots, 1)
    told = dict(turret=[float(at[0] + r.normal(0, .7)), float(at[1] + r.normal(0, .7)), 11.6], aim_deg=math.degrees(a) + r.normal(0, .6), v=float(v * r.uniform(.9, 1.1)), open_s=[float(t0[0] - .12), float(t0[-1] + .1)])
    told['dist'] = float(np.hypot(*(op.bottom[:2] - told['turret'][:2])))
    return dict(d=d, at=(float(at[0]), float(at[1]), a), out=out, told=told)


def films(name, first, n):
    """-> data/eval/film/<name>/<seed>.bin as a session keeps pictures, truth.jsonl one line a burst. Goes on where it stopped"""
    import player
    from shotcam.session import HEAD
    folder = FILMS / name
    folder.mkdir(parents=True, exist_ok=True)
    book = folder / 'truth.jsonl'
    done = {json.loads(l)['seed'] for l in open(book)} if book.exists() else set()
    engine = None
    for seed in range(first, first + n):
        if seed in done:
            continue
        a, q = time.time(), throws(seed)
        kind = SETS[name][seed // 6 % len(SETS[name])]
        pose = camera(np.random.default_rng([seed, 62]))
        p = player.Player(pose, light=kind, seed=seed, people=2, build=.15, readout=pose.cal.row_s, jitter=.002, robot=q['at'], spp=14, engine_=engine)
        engine = p.E
        quiet, _ = p.burst([], t0=0., seconds=8.01 / FPS)
        fly, tr = p.burst(q['out']['balls'], t0=3.0, seconds=q['told']['open_s'][1] + 1.6 - 3.0, first_n=90)
        frames = [Frame(i, i / FPS + p.exposure / 2 + p.rng.normal(0, .002), i / FPS + LATE, 'device', quiet[7 - abs(7 - i % 14)].jpeg) for i in range(90)] + fly
        seen = np.zeros(4, int)
        for f in tr['frames']:
            for j, *_ in f['balls']:
                seen[j] += 1
        (folder / f'{seed}.bin').write_bytes(b''.join(HEAD.pack(f.t, f.t_arrive, len(f.jpeg)) + f.jpeg for f in frames))
        row = dict(seed=seed, set=name, light=tr['light'], lux=tr['lux'], noise=tr['noise'], room=tr['room'], lamps=len(p.lamps), d=q['d'], told=q['told'], R=pose.R, t=pose.t, f=pose.cal.f, k1=pose.cal.k1, row_s=pose.cal.row_s, tilt=pose.tilt,
                   balls=[dict(t0=float(s0['t'][0]), u=s0['u'], h=s0['h'], t_cross=s0['t_cross'], outcome=s0['outcome'], seen=int(k)) for s0, k in zip(q['out']['balls'], seen)], secs=time.time() - a)
        with open(book, 'a') as o:
            o.write(json.dumps(row, default=lambda v: v.tolist() if isinstance(v, np.ndarray) else float(v)) + '\n')
        print(name, seed, row['light'], round(row['lux']), [(b['outcome'], b['seen'], round(b['h'], 1) if b['h'] is not None and np.isfinite(b['h']) else None) for b in row['balls']], round(row['secs']), 's', flush=True)


def live(seed=None):
    """for shotcam --rehearse: a camera and a robot port in real time. Pictures that aren't ready in time are missing, as from a slow camera"""
    raise NotImplementedError('rendering takes .4 s a picture: use matrix.py, or --rehearse --fast')


if __name__ == '__main__' and sys.argv[1:2] == ['films']:
    fast.low_priority()
    films(sys.argv[2], int(sys.argv[3]), int(sys.argv[4]))
elif __name__ == '__main__':
    import tempfile
    seed = int(sys.argv[1]) if len(sys.argv) > 1 else 1
    w = World(seed=seed, light=sys.argv[2] if len(sys.argv) > 2 else 'garage')
    run = Run(w, tempfile.mkdtemp(prefix='shotcam-world-'))
    print(run.finish(log=lambda s: print(s, flush=True)), run.judge(), run.session.dir)
    for s in run.story:
        print(*s)
