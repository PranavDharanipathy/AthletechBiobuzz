"""A whole field for the app without a camera, a net or a robot: every picture carries its truth behind the JPEG's end, so a replay from disk sees the same.
The parts have the real modules' names and arguments. Numbers here are toys; the real worlds are in rehearse/."""
import json
import math
import zlib
from collections import deque
from dataclasses import dataclass, field, replace

import cv2
import numpy as np

from shotcam import geom, worker
from shotcam.types import Ball, Check, Evidence, Frame, Mark, Table
from tests import fakes

MAGIC = b'\nTRUTH'
SLOPE = 0.11  # in of height per tick/s
D = np.arange(33, 72.1, 1.5)
OLD = 1440 + 0.55 * (D - 51) ** 2
PARTS = {k: 'tests.fastworld:' + v for k, v in dict(eyes='Eyes', hive='hive', search='search', flight='flight', tuner='Tuner', light='light', image='image', glare='glare').items()}


def rnd(*key):
    return np.random.default_rng(zlib.crc32(repr(key).encode()))


class Pic(np.ndarray):
    pass


def image(jpeg):
    p = np.full((16, 16, 3), 110 * truth(jpeg)['lux']).view(Pic)
    p.jpeg = jpeg
    return p


def truth(jpeg):
    jpeg = getattr(jpeg, 'jpeg', jpeg)
    return json.loads(jpeg[jpeg.rindex(MAGIC) + len(MAGIC):])


def pose_of(tr):
    tilt = {'red': 30.0 if tr['up'] == 'scoring' else -30.0, 'blue': -30.0}
    return fakes.true_pose(camera=tr['cam'], tilt=tilt)


class Eyes:
    device = 'toy'

    def __init__(self, models=None, device='auto'):
        pass

    def evidence(self, frames, box):
        n = len(frames)
        zero = np.zeros((n, 1, 1), 'f4')
        ev = Evidence(np.array([f.t for f in frames]), box[0], box[1], 4, zero, zero, zero, zero, np.ones(n, bool))
        ev.truth = [truth(f.jpeg) for f in frames]
        return ev

    def corners(self, im):
        return np.zeros((44, 3))


class hive:
    @staticmethod
    def solve(imgs, cal=None, corners=None, clicks=None, person=None, color=None):
        tr = truth(imgs[-1])
        p = pose_of(tr)
        asked = tr.get('no_feet') or tr.get('pale') and clicks is not None and len(clicks) >= 6
        if asked and person and tr.get('twin'):
            return replace(p, ok=False, support=.3, why='the drawing could be its mirror image: click the corners again')
        if asked and person:
            p = replace(p, support=.3, ok=True)
            if tr.get('pale'):
                p.ref, p.weak = b'jpeg', True
            return p
        if tr.get('pale'):
            # its colors can't be read: only a person's points help, and four aren't enough
            if clicks is None:
                return replace(p, ok=False, support=.2, why='too little of the HIVE is seen: ask everybody to step out of the picture, or click the corners')
            if len(clicks) < 6:
                return replace(p, ok=False, support=.3, why='four points are not enough here: now click the feet of its legs too, 2 or 3 of them')
            p = replace(p, ok=False, support=.3, why='ask: does the green drawing sit on the HIVE?')
            p.ref, p.weak = b'jpeg', True
            return p
        if tr.get('hidden') and clicks is None:
            return replace(p, ok=False, support=.1, why='too little of the HIVE is seen')
        if tr.get('no_feet'):
            return replace(p, feet_px=math.nan, ok=False, why='ask: does the green drawing sit on the HIVE?')
        return replace(p, feet_px=2.0)

    @staticmethod
    def learn(cal, poses):
        return poses[-1].cal

    @staticmethod
    def tip(im, pose):
        up = pose_of(truth(im)).up
        return {c: (up[c], .5) for c in up}

    @staticmethod
    def refine(imgs, pose, color=None):
        tr = truth(imgs[-1])
        p = pose_of(tr)
        if tr.get('pale'):
            if not hasattr(pose, 'ref'):
                return replace(p, ok=False, why='too little of the HIVE is seen')
            why = '' if p.up == pose.up and np.linalg.norm(p.camera - pose.camera) < .3 else 'somebody is in front, or the HIVE moved: click the corners again'
            q = replace(pose, ok=pose.ok and not why, why=why)
            q.ref, q.weak = pose.ref, True
            return q
        if color and pose.up.get(color) == '?':
            return replace(pose, ok=False, why='the %s HIVE was too hidden: find the HIVE again' % color)
        why = 'too little of the HIVE is seen' if tr.get('hidden') or np.linalg.norm(p.camera - pose.camera) > 6 else 'the HIVE tipped' if p.up != pose.up else ''
        return replace(p, ok=pose.ok and not why, why=why, feet_px=pose.feet_px)

    @staticmethod
    def moved(a, b, color=None):
        return float(np.linalg.norm(a.camera - b.camera))


class search:
    @staticmethod
    def null(ev, pose, launch, opening, wide=False, air=None):
        return 2.0

    @staticmethod
    def find(ev, pose, launch, opening, wide=False, air=None, need=8.0):
        n = {}
        for tr in ev.truth:
            for b in tr['balls']:
                if b['s'] < b['meets']:
                    n.setdefault(b['id'], [b, 0])[1] += 1
        return [([b['t0'], b['id']], 5.0 * k) for b, k in n.values() if k >= 4]


class flight:
    @dataclass
    class Air:
        cd: float = 0.45
        cl: float = 0.17
        gain: float = 1.0
        note: dict = field(default_factory=dict)

    @staticmethod
    def fit(ev, pose, seed, launch, opening, air=None):
        seen = [(t, b) for t, tr in zip(ev.t, ev.truth) for b in tr['balls'] if b['id'] == seed[0][1] and b['s'] < b['meets']]
        b, r = seen[0][1], rnd('fit', seed[0][1])
        h = b['h'] + r.normal(0, .35)
        marks = [Mark(i, float(t), q['x'], q['y'], 1.5) for i, (t, q) in enumerate(seen)]
        return Ball(b['t0'], b['u'], h, np.diag([.2, .2]), h + r.normal(0, .3), b['d'] + r.normal(0, .3), .7, b['v'], 59.0, marks, len(seen) + 1, .9, 0.0, seed[1])

    @staticmethod
    def outcome(ev, ball, pose, opening):
        for tr in ev.truth:
            for b in tr['balls']:
                if b['t0'] == ball.t0:
                    return ('in', .97) if b['in'] else ('out', .03)
        return '?', None

    @staticmethod
    def forecast(pose, stations, opening=None):
        return [(d, s, .2 + abs(pose.camera[1] - 100) / 40, .5) for d in stations for s in ('left', 'right')]

    @staticmethod
    def together(bursts):
        return flight.Air(), bursts


def glare(imgs, box=None):
    spots = truth(imgs[-1]).get('glare', [])
    return {'spots': spots, 'share': .1 * len(spots), 'say': 'A lamp mirrors in the CELL.' if spots else '', 'cure': 'Turn the lamp away from the CELL.' if spots else ''}


def light(frames, eyes, pose, opening, box, spots=(), told=None):
    tr = truth(frames[-1].jpeg)
    if told is not None and spots:
        told.update(across=(round(12 * tr.get('through', 1)), 12), rest=(round(8 * tr.get('rests', 1)), 8))
    return int(min(40, 40 * tr['lux'])), 40


def ten_rounds(frames, eyes, pose, opening, box):
    for _ in range(10):
        eyes.evidence(frames, box)
    return 40, 40


def hangs(frames, eyes, pose, opening, box):
    import time
    time.sleep(600)


class Tuner:
    """offset + tilt against the old table"""
    PLAN = [(45, 1, 'right'), (66, 1, 'right'), (36, 1, 'left'), (54, 1.035, 'right'), (33, 1, 'left'), (72, .965, 'right'), (42, 1, 'left'), (60, 1.035, 'right'), (45, 1, 'left')]
    CHECK = [40.5, 51, 61.5]

    def __init__(self, away='right'):
        self.b = []

    def add(self, burst):
        self.b.append(burst)

    def table(self):
        # the camera's distance, as the real one: after a bump the robot's own is inches off
        rows = [(k.dist, b.target, k.h) for b in self.b if b.role != 'check' for k in b.balls if k.grade != 'X']
        off, tilt = 0.0, 0.0
        if rows:
            d, v, h = np.array(rows).T
            want = v - (h - 7.61) / SLOPE - np.interp(d, D, OLD)
            A = np.column_stack([np.ones(len(d)), (d - 50) / 20])
            off, tilt = np.linalg.solve(A.T @ A + np.diag([.02, .5]), A.T @ want)
        sd = 3 / math.sqrt(1 + len(rows) / 4)
        p = np.clip(.95 - .004 * abs(D - 52), 0, 1)
        return Table(D, OLD + off + tilt * (D - 50) / 20, p, p - .05 * sd, .02 * sd, len(self.b))

    def next(self):
        n = len(self.b)
        if n < len(self.PLAN):
            d, f, side = self.PLAN[n]
            return d, f, 'anchor' if n == len(self.PLAN) - 1 else 'learn', side
        k = n - len(self.PLAN)
        return (self.CHECK[k], 1.0, 'check', 'right') if k < 3 else None

    def verdict(self):
        c = [b for b in self.b if b.role == 'check']
        if len(c) < 3:
            return None
        t = self.table()
        off = max(abs(np.mean([k.h - SLOPE * (b.target - np.interp(k.dist, t.d, t.v)) for k in b.balls if k.grade != 'X']) - 7.61) for b in c)
        good = off < 3
        return Check('check', 0 if good else 2, float(off), 3.0, 'The 12 check balls landed where the table said.' if good else 'The check balls missed twice.', '' if good else 'The old table stays.')

    def describe(self):
        c = [k for b in self.b if b.role == 'check' for k in b.balls]
        return {'balls': sum(len(b.balls) for b in self.b), 'stops': len(self.b), 'most': 12, 'covers': [33, 72], 'angle': 59.0, 'gain': .5, 'shots': '', 'verify_in': sum(k.outcome == 'in' for k in c), 'verify_balls': len(c)}


class Clock:
    def __init__(self, t=1000.0):
        self.t = t

    def __call__(self):
        return self.t


HUB = 512.25


class World:
    """hidden shooter, a robot that follows SHOTLINK.md, a person who does what the big sentence says. Is the app's Source and its Robot"""

    def __init__(self, clock, seed=1, draw=False, better=1.03, bend=-12.0, spread=0.9, feet=True, quick=1.0, only=None):
        self.clock, self.seed, self.draw, self.better, self.bend, self.spread, self.quick = clock, seed, draw, better, bend, spread, quick
        self.info = {'name': 'toy'}
        self.cam, self.up, self.lux, self.hidden, self.no_feet = [-50.0, 100.0, 45.0], 'scoring', 1.0, False, not feet
        self.frozen = self.unplugged = self.blind_robot = self.pale = False
        self.alliance = 'RED'
        self.shine = {}  # glare: spots, through: share of balls seen across them, rests: share judged at rest
        self.session = f's{seed}'
        self.op = geom.opening('red', 'scoring', 30.0)
        self.at, self.pos, self.table = 60.0, None, OLD
        self.step, self.since, self.b, self.spent, self.end = 'WAIT_LAPTOP', clock(), 0, 0, ''
        self.w, self.w_at, self.halt = {}, -9.0, False
        self.trigger = self.loaded = self.blocker = 0
        self.armed, self.open_t, self.fly, self.landed, self.shot = False, 0.0, [], 0, 0
        self.inside, self.tilt_until, self.saved, self.bad = 0, None, 0, ''
        self.echo, self.echo_id = [], 0
        self.n = self.fn = 0
        self.next_frame = clock()
        self.log, self.ev, self.open = [], deque(), {}
        self.hands = True  # the person
        self.fed = []  # (burst, permit reasons) for the safety test
        self.wheel, self.battery, self.fault = 0.0, 12.4, ''
        self.back = None
        self.moved_at = clock()

    # ---- the app's Robot

    def state(self):
        if self.unplugged:
            return {}
        x, y = self.spot()
        t = self.clock() + HUB
        return {'v': 1, 'session': self.session, 'n': self.n, 't': t, 'tx': t, 'alliance': self.alliance, 'step': self.step, 'burst': self.b, 'spent': self.spent, 'end': self.end, 'x': x, 'y': y, 'h': 270.0, 'tx_in': x, 'ty_in': y,
                'turret': 0.0, 'turret_err': .2, 'dist': self.at, 'phi': 0.0, 'on': 1, 'still': int(self.clock() - self.moved_at > .3), 'target': float(self.w.get('speed', 0) or 0), 'wheel': self.wheel, 'permit': self.blocker,
                'blocker': self.blocker, 'open_t': self.open_t, 'trigger': float(self.trigger), 'pad_ms': 30, 'battery': self.battery, 'top': 2250, 'pose_age': 50.0, 'fault': self.fault,
                'line': 'WAIT: wheel' if self.step == 'AIM' else self.step, 'table_saved': self.saved, 'table_bad': self.bad, 'echo_id': self.echo_id, 'echo': self.echo}

    def want(self, d):
        if self.unplugged or d['session'] != self.session:
            return False
        self.w, self.w_at = dict(d), self.clock()
        if d.get('stop') or self.halt:
            self.spent = max(self.spent, self.b, d.get('burst', 0))
        self.log.append(('want', self.clock(), json.dumps(d).encode()))
        return True

    def stop(self):
        self.halt = True

    def go(self):
        self.halt = False

    def clock_(self):
        return HUB, .001

    def laptop(self, hub):
        return hub - HUB

    def events(self):
        out = list(self.ev)
        self.ev.clear()
        return out

    def spans(self, burst):
        return [(a, b, True) for a, b in self.open.get(burst, [])]

    def records(self):
        out, self.log = self.log, []
        return out

    def link(self):
        up = not self.unplugged
        return {'up': up, 'how': 'toy', 'why': '' if up else 'cable', 'say': '' if up else 'Plug the laptop into the robot', 'age': 0.01 if up else 9.0, 'bound': .001}

    def close(self):
        pass

    # ---- the app's Source

    def read(self, timeout=0.2):
        now = self.clock()
        if self.frozen or now < self.next_frame:
            return None
        t = self.next_frame
        self.next_frame = max(t + 1 / 30, now - .1)
        self.fn += 1
        return Frame(self.fn, t, now, 'device', self.picture(t))

    # ---- what happens

    def spot(self):
        q = [p for _, _, p in worker.spots(self.op, max(self.at, 28))]
        return tuple(map(float, max(q, key=lambda p: p[0]))) if q else (60.0, 130.0)

    def alive(self):
        return self.w.get('eyes') and not self.w.get('stop') and not self.halt and self.clock() - self.w_at < .4 and not self.unplugged

    def to(self, step):
        self.step, self.since, self.armed = step, self.clock(), False
        self.blocker = 0

    def advance(self, dt):
        """one loop of the robot, one moment of the person"""
        now, w = self.clock(), self.w
        self.n += 1
        q = self.quick
        if not self.unplugged:
            self.log.append(('state', now, json.dumps({'n': self.n, 'step': self.step, 'burst': self.b, 'dist': round(self.at, 2)}).encode()))
        self.wheel = float(w.get('speed') or 0) if self.alive() or self.step in ('SHOOT', 'SETTLE', 'JUDGE', 'READY') else 0.0
        near = abs(self.at - w.get('dist', 0)) <= 4 and now - self.moved_at > .3
        good = self.alive() and w.get('burst', 0) > self.spent and near and self.battery > 10.5 and (w.get('speed') or 0) >= 1200
        if w.get('table_id') and not self.bad and w.get('ok') and self.saved != w['table_id']:
            self.echo_id = w['table_id']
            from scipy.interpolate import PchipInterpolator
            self.echo = [round(float(v), 3) for v in PchipInterpolator(w['d'], w['s'])(np.arange(33, 72.01, .5))]
            if w.get('echo_ok') == self.echo_id:
                self.saved, self.echo, self.echo_id = self.echo_id, [], 0
                self.to('DONE')
        s, age = self.step, (now - self.since) * q
        if s == 'WAIT_LAPTOP' and self.alive() or s == 'FAULT' and not self.fault:
            self.to('DRIVE')
        elif self.fault and s not in ('SHOOT', 'SETTLE', 'JUDGE', 'FAULT'):
            self.to('FAULT')
        elif s == 'DRIVE' and self.alive() and near and age > .3:
            self.to('AIM')
        elif s == 'AIM':
            if not (self.alive() and near):
                self.to('DRIVE')
            elif good and age > .3:
                self.b = w['burst']
                self.to('READY')
        elif s == 'READY':
            if not good or w['burst'] != self.b:
                self.to('AIM')
            elif self.trigger and self.armed:
                self.to('SHOOT')
                self.spent, self.end, self.shot = self.b, '', 0
                self.ev.append({'kind': 'burst_start', 'hub': now + HUB, 'burst': self.b, 'session': self.session})
        elif s == 'SHOOT':
            why = '' if self.alive() else ('STOP on the laptop' if w.get('stop') or self.halt else 'laptop silent or unplugged' if now - self.w_at >= .4 or self.unplugged else "the laptop doesn't see the HIVE")
            why = why or ('trigger let go' if not self.trigger else 'all seen' if w['burst'] != self.b else 'time is up' if age > 8 else self.fault)
            if why:
                if self.blocker:
                    self.open[self.b][-1][1] = now
                self.end = why
                self.to('SETTLE')
            else:
                if not self.blocker:
                    self.blocker, self.open_t = 1, now + HUB
                    self.open.setdefault(self.b, []).append([now, math.nan])
                self.fed.append((now, bool(self.alive()), bool(self.trigger)))
                if self.loaded and age > .3 + .55 * self.shot:
                    self.launch(now)
        elif s == 'SETTLE' and age > 1.5:
            self.to('JUDGE')
        elif s == 'JUDGE' and (w.get('burst', 0) > self.spent and self.alive() or now - self.since > 10):
            self.to('DRIVE')
        if self.step == 'READY' and not self.trigger:
            self.armed = True
        self.fly = [b for b in self.fly if now - b['t0'] < 1.6]
        if self.hands:
            self.person(now, dt * q)

    def launch(self, now):
        x, y = self.spot()
        d, i = self.at, self.shot
        r = rnd(self.seed, 'ball', round(self.w['speed']), round(d, 1), i)
        want = float(np.interp(d, D, OLD)) * self.better + self.bend * (d - 50) / 20
        h = 7.61 + SLOPE * (self.w['speed'] - want) + r.normal(0, self.spread)
        u = r.normal(0, 1.2)
        inside = 1 < h < 13 - abs(u) * .4
        path = worker.sketch(self.op, (x, y)) + np.linspace(0, 1, 27)[:, None] * (h - 7.61) * self.op.H + np.linspace(0, 1, 27)[:, None] * u * self.op.U
        meets = float(np.interp(0, (path - self.op.bottom) @ self.op.N, np.arange(27) / 26 * .95))
        self.fly.append({'id': f'{self.b}-{i}', 't0': now, 'h': h, 'u': u, 'd': d, 'v': self.w['speed'] * .178 * (1 + r.normal(0, .01)), 'in': bool(inside), 'meets': meets, 'path': path})
        self.shot += 1
        self.loaded -= 1
        self.inside += inside

    def person(self, now, dt):
        w = self.w
        words = w.get('l1', '')
        if 'TIP THE HIVE to' in words and self.tilt_until is None and self.back is None:
            self.tilt_until, self.up = now + 1.0 / self.quick, 'audience'
        if self.tilt_until and now > self.tilt_until:
            self.tilt_until, self.up, self.inside, self.back = None, 'scoring', 0, now
        if self.back and now - self.back > 2:
            self.back = None
        if self.step in ('DRIVE', 'WAIT_LAPTOP', 'DONE') and w.get('dist'):
            goal = w['dist'] + rnd(self.seed, 'park', w['burst']).uniform(-1.5, 1.5)
            if abs(goal - self.at) > .05:
                self.at += max(-40 * dt, min(40 * dt, goal - self.at))
                self.moved_at = now
            else:
                self.loaded = 4
        if self.step == 'READY' and self.armed and (now - self.since) * self.quick > .4:
            self.trigger = 1
        if self.trigger and (self.step == 'SHOOT' and not self.loaded and (now - self.fly[-1]['t0'] if self.fly else 9) * self.quick > .3 or self.step not in ('READY', 'SHOOT')):
            self.trigger = 0

    # ---- pictures

    def picture(self, t):
        pose = pose_of({'up': self.up, 'cam': self.cam})
        balls = []
        for b in self.fly:
            s = (t - b['t0']) * self.quick
            if not 0 <= s < 1.3:
                continue
            k = s / .95 * 26
            p = np.array([np.interp(min(k, 26), np.arange(27), b['path'][:, i]) for i in range(3)])
            if s > b['meets']:
                p = p if not b['in'] else self.op.bottom + 3 * self.op.N + 2 * self.op.H
            (x, y), z = geom.project(pose, p)
            if np.isfinite(x):
                balls.append({k: b[k] for k in ('id', 't0', 'h', 'u', 'd', 'v', 'in', 'meets')} | {'s': s, 'x': float(x), 'y': float(y)})
        tr = {'t': t, 'up': self.up, 'cam': self.cam, 'lux': self.lux, 'balls': balls}
        if self.hidden:
            tr['hidden'] = 1
        if self.no_feet:
            tr['no_feet'] = 1
        if self.pale:
            tr['pale'] = 1
        if self.shine:
            tr.update(self.shine)
        return (self.paint(pose, balls) if self.draw else self.blank()) + MAGIC + json.dumps(tr).encode()

    def blank(self):
        key = round(self.lux, 2)
        if getattr(self, '_blank', (None,))[0] != key:
            self._blank = key, cv2.imencode('.jpg', np.full((1080, 1920, 3), int(110 * min(self.lux, 2)), 'u1'))[1].tobytes()
        return self._blank[1]

    def paint(self, pose, balls):
        key = (self.up, tuple(self.cam), self.lux, self.hidden)
        if getattr(self, '_room', (None,))[0] != key:
            im = np.full((1080, 1920, 3), (150, 152, 158), 'u1')
            floor = geom.project(pose, [[0, 0, 0], [144, 0, 0], [144, 144, 0], [0, 144, 0]])[0]
            if np.isfinite(floor).all():
                cv2.fillPoly(im, [floor.astype(int)], (112, 112, 112))
            if not self.hidden:
                for c in geom.COLORS:
                    ink = (60, 50, 200) if c == 'red' else (190, 90, 40)
                    for e in geom.ENDS:
                        a, b = (geom.project(pose, geom.rim(c, e, r, pose.tilt[c]))[0].astype(int) for r in geom.RIMS)
                        cv2.fillPoly(im, [b], (205, 208, 210))
                        for i in range(5):
                            cv2.line(im, a[i], b[i], (190, 190, 190), 3, cv2.LINE_AA)
                        for q in (a, b):
                            cv2.polylines(im, [q], True, ink, 12, cv2.LINE_AA)
            im = np.clip(im * min(self.lux, 1.6), 0, 255).astype('u1')
            self._room = key, im
        im = self._room[1].copy()
        for b in balls:
            cv2.circle(im, (int(b['x']), int(b['y'])), 13, (30, 200, 250), -1, cv2.LINE_AA)
        return cv2.imencode('.jpg', im, [cv2.IMWRITE_JPEG_QUALITY, 80])[1].tobytes()


class Field(World):
    """toy pictures round LINK's made-up robot and person (rehearse/robot.py). laptop(hub s) -> s on the app's clock"""

    def __init__(self, clock, robot, laptop, wait=None, **kw):
        super().__init__(clock, **kw)
        self.robot, self.when, self.wait = robot, laptop, wait
        robot.ball = self.left
        self.tips = 0

    def left(self, b):
        """a ball leaves, as the robot tells it"""
        d, i = b['dist'], sum(q['burst'] == b['burst'] for q in self.robot.launches) - 1
        r = rnd(self.seed, 'ball', round(b['target']), round(d, 1), i)
        want = float(np.interp(d, D, OLD)) * self.better + self.bend * (d - 50) / 20
        h, u = 7.61 + SLOPE * (b['target'] - want) + r.normal(0, self.spread), r.normal(0, 1.2)
        s = np.linspace(0, 1, 27)[:, None]
        path = worker.sketch(self.op, b['turret'][:2]) + s * (h - 7.61) * self.op.H + s * u * self.op.U
        meets = float(np.interp(0, (path - self.op.bottom) @ self.op.N, np.arange(27) / 26 * .95))
        goes = bool(1 < h < 13 - abs(u) * .4)
        self.fly = [q for q in self.fly if self.clock() - q['t0'] < 1.6]
        self.fly.append({'id': f"{b['burst']}-{i}", 't0': self.when(b['hub']), 'h': h, 'u': u, 'd': d, 'v': b['target'] * .178 * (1 + r.normal(0, .01)), 'in': goes, 'meets': meets, 'path': path})
        self.inside += goes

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
