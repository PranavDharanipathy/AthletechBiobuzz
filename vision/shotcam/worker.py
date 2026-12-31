"""Everything heavy. Brain = jobs in, results out, the same code live, resumed and replayed. Remote = Brain in its own process, ended and restarted when it hangs."""
import copy
import ctypes
import faulthandler
import hashlib
import importlib
import inspect
import math
import multiprocessing as mp
import os
import queue
import re
import sys
import threading
import time
import traceback
from collections import OrderedDict
from dataclasses import replace
from pathlib import Path

import cv2
import numpy as np

from . import geom, trust
from .session import KINDS, Session, plain, revive
from .types import Burst, Cal, Launch, H, W

REAL = {'eyes': 'shotcam.net:Eyes', 'hive': 'shotcam.hive', 'search': 'shotcam.search', 'flight': 'shotcam.flight', 'tuner': 'shotcam.tune:Tuner', 'light': 'shotcam.search:light_test', 'image': 'shotcam.worker:image', 'glare': 'shotcam.camctl:glare'}
EXIT_Z = 11.6
GAIN = 0.18  # in/s of the ball per wheel tick/s, before the first ball
STATIONS = (33.0, 45.0, 54.0, 66.0, 72.0)
CROPS = ((1024, 896), (1280, 1088), (1920, 1088))
MOVED, SAME_PLACE, REST = 0.3, 8.0, 3.0  # in, in, deg
ZOOMED = 0.02  # a still picture is the same size to .001, also with a tipped HIVE and people in it
SWING_S = 0.45  # between two questions to hive.hangs(), which takes 40 to 290 ms
SLID = 0.1  # in: a picture that stands still says .00-.01, 2 px of push .18
TABLE_SAME = 0.1  # ticks/s, the robot rounds to it
TRIES, FULL = 2, 5  # of a job that ends the process; of one that found no memory
AFTER_S, BEFORE_S, NULL_S = 1.0, 0.15, 3.0


def load(spec):
    mod, _, name = spec.partition(':')
    o = importlib.import_module(mod)
    return getattr(o, name) if name else o


def changed(o, **new):
    """a copy, with what others hung on it"""
    c = copy.copy(o)
    vars(c).update(new)
    return c


def image(jpeg):
    im = cv2.imdecode(np.frombuffer(jpeg, np.uint8), cv2.IMREAD_COLOR)
    if im is None:
        raise ValueError('broken picture')
    return im


RESTS_PX, SEAT_PX = .5, 12  # px of 1920: how far the room went (at rest .06 at most in 60 poses, a nudge of .8 in 8.5); how far a second pose may put the HIVE's feet (good 7 at most, on red seats 50)
WRONG_PLACE = 'I had the HIVE in a wrong place, and this burst can not be measured again.'


def small(im):
    return cv2.resize(cv2.cvtColor(np.asarray(im, np.uint8), cv2.COLOR_BGR2GRAY), (960, 540), interpolation=cv2.INTER_AREA)


def framing(a, b):
    """how the still part of picture b lies against a: scale, shift in px of 1920. None: too little to see. camcheck.py's, which can't be loaded without the camera's modules"""
    p = cv2.goodFeaturesToTrack(a, 600, 0.01, 12)
    if p is None or len(p) < 20:
        return None
    q, ok, _ = cv2.calcOpticalFlowPyrLK(a, b, p, None, winSize=(31, 31), maxLevel=4)
    ok = ok.ravel() == 1
    if ok.sum() < 20:
        return None
    m, inside = cv2.estimateAffinePartial2D(p[ok], q[ok], method=cv2.RANSAC, ransacReprojThreshold=1.0)
    if m is None or inside.sum() < 20:
        return None
    mid = np.array([a.shape[1], a.shape[0], 2]) / 2
    return float(np.hypot(m[0, 0], m[1, 0])), float(np.hypot(*(m @ mid - mid[:2])) * 1920 / a.shape[1])


def follow(hive, imgs, pose, color=None):
    """refine(), also through a tipped HIVE"""
    p = hive.refine(imgs, pose, color=color)
    up = {c: p.up[c] if p.up[c] in geom.ENDS else pose.up[c] for c in pose.up}
    # a HIVE that tipped mostly reads as "too little of the HIVE is seen": what counts is which CELL it sees up
    if not p.ok and up != pose.up:
        p = hive.refine(imgs, changed(pose, up=up, tilt={c: abs(pose.tilt[c]) * (1 if up[c] == 'scoring' else -1) if up[c] in geom.ENDS else pose.tilt[c] for c in up}), color=color)
    return p


def shift(hive, a, b, color, after, before=None):
    """how far the camera or the HIVE went from pose a to b, in. In weak light the poses alone wobble by .3 in: then the pictures say whether they slid"""
    moved = float(hive.moved(a, b, color))
    if not moved > MOVED or not hasattr(hive, '_still') or a.up != b.up:
        return moved
    ref = a
    if before is not None:
        ref = changed(a, weak=False, ref=cv2.imencode('.jpg', cv2.cvtColor(np.mean(before, axis=0).astype(np.uint8), cv2.COLOR_BGR2GRAY), [cv2.IMWRITE_JPEG_QUALITY, 92])[1].tobytes())
    if getattr(ref, 'ref', None) is None:
        return moved
    _, whole, own = hive._still(after, ref)
    return float(whole) if whole < SLID and own[color] >= hive.OWN else moved


def scoring_end(pose, color):
    """the up CELL of our color"""
    up = pose.up.get(color)
    return up if up in geom.ENDS else ('scoring' if pose.tilt[color] > 0 else 'audience')


def spots(op, d):
    """where the turret may stand d in from the aim point, both sides, inside the field"""
    aim, out = geom.aim_point(op), []
    straight = math.atan2(-op.N[1], -op.N[0])
    for side in (-1, 1):
        for a in range(0, 66, 3):
            q = straight + side * math.radians(a)
            p = aim[:2] + d * np.array([math.cos(q), math.sin(q)])
            if 11 <= p[0] <= 133 and 11 <= p[1] <= 133:
                out.append((side, float(a), p))
                break
    return out


def stand(op, after, camera):
    """-> (left | right, x and y) for the next stop. Left = smaller x, the red wall's side. Either: the side away from the laptop"""
    ways = [('right' if p[0] >= geom.aim_point(op)[0] else 'left', a, p) for _, a, p in spots(op, after['dist'])]
    if not ways:
        return None
    straight = [w for w in ways if w[1] < 1]
    want = after.get('side')
    if want in ('left', 'right') and any(w[0] == want for w in ways):
        ways = [w for w in ways if w[0] == want]
    elif straight:
        return '', straight[0][2]
    side, a, p = max(ways, key=lambda w: np.linalg.norm(w[2] - np.asarray(camera)[:2]))
    return side if a >= 1 else '', p


def sketch(op, start):
    """a rough flight from start through the aim point, 59 deg, no air: only for boxes and drawings"""
    aim = geom.aim_point(op)
    a = np.array([*start[:2], EXIT_Z])
    d = np.linalg.norm(aim[:2] - a[:2])
    rise, k = aim[2] - EXIT_Z, math.tan(math.radians(59))
    s = np.linspace(0, 1.3, 27)
    x = a[:2] + s[:, None] * (aim[:2] - a[:2])
    drop = (k * d - rise) / d ** 2
    return np.column_stack([x, EXIT_Z + k * s * d - drop * (s * d) ** 2])


def crop(pose, color):
    """box round every flight of every station"""
    op = geom.opening(color, scoring_end(pose, color), pose.tilt[color])
    pts = [sketch(op, p) for d in STATIONS for _, _, p in spots(op, d)] + [geom.rim(color, scoring_end(pose, color), r, pose.tilt[color]) for r in geom.RIMS]
    xy, _ = geom.project(pose, np.concatenate(pts))
    xy = xy[np.isfinite(xy).all(1)]
    lo = np.clip(xy.min(0) - 40, 0, [W, H])
    hi = np.clip(xy.max(0) + 40, 0, [W, H])
    w, h = next(((w, h) for w, h in CROPS if w >= hi[0] - lo[0] and h >= min(hi[1] - lo[1], H)), CROPS[-1])
    x0 = int(np.clip((lo[0] + hi[0] - w) / 2, 0, W - w)) // 8 * 8
    y0 = int(np.clip((lo[1] + hi[1] - h) / 2, 0, max(0, H - h))) // 8 * 8
    return x0, y0, w, min(h, H)


class Counted:
    """the same eyes, telling how often they were asked"""

    def __init__(self, eyes, tell):
        self.eyes, self.tell, self.n = eyes, tell, 0

    def __getattr__(self, name):
        return getattr(self.eyes, name)

    def evidence(self, *a):
        ev = self.eyes.evidence(*a)
        self.n += 1
        self.tell(self.n)
        return ev


class Brain:
    """jobs change the state only through apply(), and apply() only reads the job and its result. So a log is enough to come back"""

    def __init__(self, session, parts=None, device='auto', beat=lambda *a: None):
        self.session, self.sign, self.device = session, beat, device
        self.stage, self.spent = ('idle', time.perf_counter()), {}
        self.parts = {**REAL, **(parts or {})}
        self.mods, self._eyes = {}, None
        self.pose = self.ref = None
        self.stood = []  # where the camera was when it was last found
        self.yes = None
        self.solved = None  # the job that found the HIVE from nothing, and how
        self.sure = self.points = None  # the pose a person's four clicks agree with, and the clicks
        self.rounds = []  # of four clicks each, in this place
        self.refused, self.doubt = 0, ''  # clicks in a row that didn't fit, and why
        self.view, self.since = None, 0  # the picture of this place; the last burst before the laptop was moved here
        self.stale, self.spoilt = [], set()  # bursts judged with a pose that was wrong; those that couldn't be repaired
        self.tale = ''
        self.base = self.zoomed = None  # a picture of this place, its lens and camera; how much Windows has cropped since
        self.poses = []  # each from scratch
        self.seen_from = None  # camera, CELL, how good that is
        self.light = None
        self.air = None
        self.color = self.end = None  # the CELL stays the same all session
        self.bursts, self.said, self.gone = OrderedDict(), {}, set()
        self.checks = {}
        self.tuner = None
        self.emptied, self.lost, self.looked = 0, {}, 0
        self.tries, self.full, self.error = {}, {}, None
        self.recent, self.swing, self.swung_at = [], '?', -math.inf  # the last few live pictures with their time, how the HIVE hangs in them, when that was asked
        self.blind = 0  # live pictures in a row that broke
        self.shone = -math.inf  # when glare was looked for
        self.tell = lambda part: None  # how much of a long job is done, 0..1
        self.done = 0
        self.part('flight')

    def beat(self, stage):
        """a sign of life, and where the time goes"""
        now, (old, at) = time.perf_counter(), self.stage
        self.spent[old] = self.spent.get(old, 0) + now - at
        self.stage = stage, now
        self.sign(stage)

    def part(self, name):
        if name not in self.mods:
            self.mods[name] = load(self.parts[name])
            if hasattr(self.mods[name], 'Air'):
                KINDS['Air'] = self.mods[name].Air
        return self.mods[name]

    @property
    def eyes(self):
        if self._eyes is None:
            was = self.stage[0]
            self.beat('start')
            self._eyes = self.part('eyes')(device=self.device)
            if hasattr(self._eyes, 'maps'):
                # a sign of life with every picture: a slow computer is not a stuck one
                maps = self._eyes.maps

                def alive(*a):
                    self.beat('net')
                    return maps(*a)
                self._eyes.maps = alive
            self.beat(was)
        return self._eyes

    @property
    def placed(self):
        return self.pose is not None and self.pose.support > 0

    def where(self):
        """color, end and opening of the CELL we shoot at"""
        color = self.color or ('red' if self.pose.camera[0] < geom.PIVOT_Y else 'blue')
        end = self.end or scoring_end(self.pose, color)
        tilt, rest = self.pose.tilt[color], 30.0 if end == 'scoring' else -30.0
        return color, end, geom.opening(color, end, tilt if tilt * rest > 0 else rest)

    # ---- jobs

    def run(self, job):
        return getattr(self, 'run_' + job['job'])(job)

    def apply(self, job, result, quick=False):
        self.error = result.get('error')
        getattr(self, 'apply_' + job['job'])(job, result)
        self.done = job['k']
        if not quick:
            self.refold()

    def do(self, job):
        """run, write down, apply. An unknown error is a result too, so a replay meets it at the same place"""
        k = job['k']
        self.stage, self.spent = ('idle', time.perf_counter()), {}
        self.beat(job['job'])
        self.tries[k] = self.tries.get(k, 0) + 1
        self.session.add('checks', {'try': k})
        try:
            if self.tries[k] > TRIES:
                raise RuntimeError(f'the {job["job"]} job ended the worker {TRIES} times')
            result = self.run(job)
        except Exception as e:
            self.session.say(traceback.format_exc())
            if re.search(r'MemoryError|[Uu]nable to allocate|[Ii]nsufficient memory|paging file', traceback.format_exc()) and self.full.get(k, 0) < FULL:
                # says nothing about this burst: a fresh process tries it again
                self.session.add('checks', {'full': k})
                raise
            result = {'error': f'{type(e).__name__}: {e}'}
        self.raw = plain(result)  # as it is written down: apply() goes on working on the balls
        result = revive(self.raw)
        self.session.add('bursts' if job['job'] == 'burst' else 'pose' if job['job'] == 'pose' else 'checks', {'k': job['k'], 'job': job['job'], 'result': result})
        b = result.get('burst')
        for p in (result.get('pose'), getattr(b, 'pose_before', None), getattr(b, 'pose_after', None)):
            if (getattr(p, 'facts', None) or {}).get('note'):
                self.session.say(f"{job['job']} {k}: {p.facts['note']}")
        self.tale = ''
        self.apply(job, result)
        if self.tale:
            self.session.say(self.tale)
        self.beat('idle')
        self.session.say(f"{job['job']} {k}: " + ', '.join(f'{n} {t:.1f}' for n, t in sorted(self.spent.items(), key=lambda q: -q[1]) if t > .05) + ' s')
        return result

    def results(self):
        return {r['k']: r['result'] for log in ('pose', 'bursts', 'checks') for r in self.session.read(log) if 'k' in r}

    def restore(self):
        """back to where the folder ends. A job without its result is run again from the raw files"""
        known = self.results()
        self.session.add('checks', {'made': made()})
        for r in self.session.read('checks'):
            if 'try' in r:
                self.tries[r['try']] = self.tries.get(r['try'], 0) + 1
            if 'full' in r:
                self.full[r['full']] = self.full.get(r['full'], 0) + 1
                self.tries[r['full']] -= 1
        for job in self.session.read('jobs'):
            if job['k'] in known:
                self.apply(job, revive(known[job['k']]), quick=True)
            else:
                self.do(job)
        self.refold()
        return self

    def run_pose(self, job):
        r = self.find(job)
        r['went'] = self.went(job)
        r['zoomed'] = self.zoom_of(job, r['pose']) if r['how'] != 'refine' and self.base and not job.get('base') else None
        return r

    def went(self, job):
        """px the room went since this place's first picture, None = can't tell. The HIVE may tip meanwhile and people may walk"""
        if self.view is None:
            return None
        seen = framing(self.view, small(self.part('image')(self.session.frames(job['frames'], job['crc'])[-1].jpeg)))
        return None if seen is None else seen[1] + abs(seen[0] - 1) * 960

    def zoom_of(self, job, pose):
        """Windows' own framing: the whole still picture is another size and the laptop stands where it stood. 0 = no, None = can't tell"""
        gray, f, camera = self.base
        seen = framing(gray, small(self.part('image')(self.session.frames(job['frames'], job['crc'])[-1].jpeg)))
        if seen is None:
            return None
        k, shift = seen
        if abs(k - 1) < ZOOMED:
            return 0.0
        same = pose.support > 0 and abs(pose.cal.f / f - k) < .04 and np.linalg.norm(pose.camera - camera) < SAME_PLACE
        return abs(k - 1) if same or shift < 3 else None

    def find(self, job):
        hive = self.part('hive')
        frames = self.session.frames(job['frames'], job['crc'])
        imgs = [self.part('image')(f.jpeg) for f in frames]
        self.beat('pose')
        color = job.get('color') or self.color  # the HIVE that is shot at has to be seen well, the other one may hide behind it
        cal, clicks = revive(job['cal']) if job.get('cal') else None, job.get('clicks')
        known = self.pose is not None and self.pose.ok and not clicks and not job.get('fresh')
        # other camera settings: found anew, so the picture it is watched by is a new one too. What only a person can see keeps the person's picture
        anew = known and job.get('relit') and not getattr(self.pose, 'weak', False) and self.sure is None
        if known and not anew:
            pose = follow(hive, imgs, self.pose, color)
            if pose.ok:
                return {'pose': pose, 'how': 'refine'}
        if self.sure is not None and not clicks and not job.get('lens') and self.rests(self.went(job)) and self.hangs(hive, imgs, color):
            # nobody touched the laptop, and the HIVE hangs as it did when it was clicked: the same clicks are still right
            r = self.solve(hive, imgs, cal, self.points, color)
            if r['pose'].ok:
                return r
        if clicks and hasattr(hive, 'mean_clicks'):
            clicks = np.concatenate([np.asarray(hive.mean_clicks([np.array(q, float) for q in self.clicked_so_far(job)]), float), np.array(clicks[4:], float).reshape(-1, 2)]).tolist()
        r = self.solve(hive, imgs, cal, clicks, color)
        if clicks:
            r['clicks'] = clicks
        elif self.sure is not None and not job.get('lens') and r['pose'].ok and self.rests(self.went(job)) and self.seat(r['pose'], self.sure) >= SEAT_PX:
            # the laptop stands where it was clicked: from the search only how the HIVE hangs now, not another place
            ref, r['pose'] = getattr(r['pose'], 'ref', None), changed(self.sure, ok=True, why='', up=r['pose'].up, tilt=r['pose'].tilt)
            if ref is not None:
                r['pose'].ref = ref
        if clicks and r['pose'].ok and hasattr(hive, 'agree'):
            auto = self.pose if self.pose is not None and self.pose.ok and self.sure is None else None
            why = hive.agree(auto, r['pose'], np.array(clicks, float), color)
            if why:  # neither of the two
                r['pose'] = changed(r['pose'], ok=False, why=why)
        if anew and not r['pose'].ok:
            pose = follow(hive, imgs, self.pose, color)
            if pose.ok:
                return {'pose': pose, 'how': 'refine'}
        return r

    def clicked_so_far(self, job):
        """a correction takes the place of what it corrects, only a round from nothing is one more witness"""
        four = [list(q) for q in job['clicks'][:4]]
        return (self.rounds[:-1] if job.get('fix') else self.rounds) + [four]

    def hangs(self, hive, imgs, color):
        """do the HIVE's own ribs look as in the clicked picture? A still room says nothing about a HIVE that tips (practice 22)"""
        if not hasattr(hive, '_still') or getattr(self.sure, 'ref', None) is None:
            return False
        return hive._still(imgs, self.sure)[2][color] >= getattr(hive, 'OWN_STILL', .9)

    @staticmethod
    def rests(went):
        return went is not None and went < RESTS_PX

    def solve(self, hive, imgs, cal, clicks, color):
        if clicks:
            return {'pose': hive.solve(imgs, cal, clicks=np.array(clicks, float), color=color), 'how': 'clicks'}
        named = self.named(imgs)
        if (named[:, 2] > .3).sum() >= 6:
            return {'pose': hive.solve(imgs, cal, corners=named, color=color), 'how': 'corners'}  # it tries the templates itself and holds them against the corners
        return {'pose': hive.solve(imgs, cal, color=color), 'how': 'templates'}

    def named(self, imgs):
        return self.eyes.corners(imgs[0]) if hasattr(self.eyes, 'corners') else np.zeros((44, 3))

    def apply_pose(self, job, r):
        color = job.get('color') or self.color
        if self.color and color != self.color:
            # the other HIVE: another CELL, and nothing of ours in it
            self.end, self.light, self.emptied = None, None, max([*self.bursts, *self.lost, self.emptied])
        self.color = color
        if r.get('how') != 'refine':
            self.solved = {**job, 'clicks': r['clicks']} if r.get('clicks') else job, r.get('how')
            self.yes, self.zoomed = None, r.get('zoomed')
            if job.get('base'):
                self.base, self.poses = None, []
            new = r.get('pose')
            if new is None or not self.stood or np.linalg.norm(new.camera - self.stood[0]) > SAME_PLACE and new.support > 0:
                self.light = None  # another place, another light. A HIVE that tipped is none
            if new is not None and new.ok and not self.zoomed and (self.base is None or np.linalg.norm(new.camera - self.base[2]) > SAME_PLACE):
                self.base = small(self.part('image')(self.session.frames(job['frames'], job['crc'])[-1].jpeg)), new.cal.f, new.camera
            if r.get('pose') is not None and r.get('how') != 'word' and not job.get('lens') and not self.zoomed and (r['pose'].ok or r['pose'].why.startswith('ask')):
                self.poses.append(r['pose'])
        same = r.get('how') == 'refine' and self.ref is not None and self.pose.up == r['pose'].up
        self.pose = r.get('pose')
        if getattr(self.pose, 'had_ref', False) and not same:
            # the picture this pose belongs to, as hive.py makes it: refine() asks whether it slides
            imgs = [self.part('image')(f.jpeg) for f in self.session.frames(job['frames'], job['crc'])][-8:]
            self.ref = cv2.imencode('.jpg', cv2.cvtColor(np.mean(imgs, axis=0).astype(np.uint8), cv2.COLOR_BGR2GRAY), [cv2.IMWRITE_JPEG_QUALITY, 92])[1].tobytes()
        elif not same:
            self.ref = None
        self.with_ref()
        self.clicked(job, r)
        if self.placed:
            self.stood = [self.pose.camera]
        self.checks.pop('labels', None)

    def clicked(self, job, r):
        """is this place sure, did the laptop move, and were the bursts so far judged from the right place?"""
        how, p, went = r.get('how'), self.pose, r.get('went')
        if p is None or p.support <= 0:
            self.sure = self.sure if self.rests(went) else None
            return
        far = went is not None and went * np.linalg.norm(p.camera - [geom.PIVOT_Y, geom.PIVOT_Y, 50]) / p.cal.f > MOVED
        if self.view is None or far:
            if far:
                self.since, self.rounds, self.refused, self.doubt = max([*self.bursts, *self.lost, 0]), [], 0, ''
                self.tale = f'the laptop moved ({went:.1f} px): the bursts up to {self.since} keep their own place'
            self.view = small(self.part('image')(self.session.frames(job['frames'], job['crc'])[-1].jpeg)) if job.get('frames') else None
        if how == 'clicks':
            if p.ok:
                self.sure, self.refused, self.doubt, self.rounds = p, 0, '', []
                self.points = r.get('clicks') or job.get('clicks') or self.points
                self.compare(p, far)
            elif not p.why.startswith(('ask', 'four points')):
                self.sure, self.refused, self.doubt = None, self.refused + 1, p.why
                self.rounds = self.clicked_so_far(job) if job.get('clicks') and self.refused % 3 else []  # three that disagree: from the beginning
        elif far or how != 'refine' and not (self.sure is not None and self.rests(went) and (not p.ok or self.seat(p, self.sure) < SEAT_PX)):  # a tipped HIVE may be found by nobody, the laptop still stands where it stood
            self.sure = None

    @staticmethod
    def seat(a, b):
        """px between where two poses put the HIVE's feet: about the laptop's place only"""
        d = np.linalg.norm(geom.project(a, geom.feet())[0] - geom.project(b, geom.feet())[0], axis=1)
        return float(d.max()) if np.isfinite(d).all() else math.inf

    def compare(self, p, far):
        """a person's clicks say where the HIVE really is, and the laptop stood still: then what differs was wrong before"""
        color, moved = self.color or 'red', self.part('hive').moved
        old = [b for b in self.bursts.values() if b.used and b.id > self.since and b.id not in self.gone | self.spoilt and b.pose_before is not None and not far]
        self.stale = [b.id for b in old if moved(b.pose_before, changed(p, up=b.pose_before.up, tilt=b.pose_before.tilt), color) > MOVED]
        if self.stale:
            self.tale = f'the laptop stood still but the HIVE is elsewhere now: the old place was wrong, bursts {self.stale} are measured again'
    def with_ref(self):
        if self.ref is not None and self.pose is not None:
            self.pose.ref = self.ref

    def run_back(self, job):
        """a person says the HIVE hangs in its place: the clicked pose again, and from here on its picture is watched, not its ribs"""
        if self.sure is None:
            return {}
        pose = changed(self.sure, ok=True, why='')
        pose.ref, pose.weak = getattr(self.sure, 'ref', None) or b'-', True
        return {'pose': pose, 'how': 'word', 'went': self.went(job)}

    def apply_back(self, job, r):
        if r.get('pose') is not None:
            self.apply_pose(job, r)
            self.tale = "the HIVE's place is a person's word: I could not tell from the picture"

    def run_yes(self, job):
        """a yes is one more witness: the same pictures are solved again with it, and it may still be refused"""
        if not job['yes'] or self.solved is None:
            return {}
        was, how = self.solved
        imgs = [self.part('image')(f.jpeg) for f in self.session.frames(was['frames'], was['crc'])]
        self.beat('pose')
        more = {'clicks': np.array(was.get('clicks') or self.points, float)} if how == 'clicks' else {'corners': self.named(imgs)} if how == 'corners' else {}
        return {'pose': self.part('hive').solve(imgs, revive(was['cal']) if was.get('cal') else None, color=was.get('color') or self.color, person=True, **more), 'how': how}

    def apply_yes(self, job, r):
        if r.get('pose') is not None:
            self.apply_pose(self.solved[0], r)
            self.yes = True
            if self.pose.why.startswith('ask'):  # it was asked and answered
                self.pose.ok, self.pose.why = True, ''
                self.clicked(self.solved[0], r)
            return
        self.yes = job['yes']
        if self.placed:
            self.pose.ok, self.pose.why = self.yes, '' if self.yes else 'you said the drawing does not fit'

    def run_light(self, job):
        frames = self.session.frames(job['frames'], job['crc'])
        color, end, op = self.where()
        self.beat('light')
        test, box, told, more = self.part('light'), crop(self.pose, color), {}, {}
        glare = self.glare([self.part('image')(f.jpeg) for f in frames[-4:]], box)
        takes = inspect.signature(test).parameters
        if 'spots' in takes:
            more['spots'] = [s for s in (glare or {}).get('spots', [])]
        if 'exposure' in takes and job.get('exposure'):
            more['exposure'] = job['exposure']
        if 'told' in takes:
            more['told'] = told
        rounds = getattr(takes.get('bursts'), 'default', 10)
        found, of = test(frames, Counted(self.eyes, lambda n: (self.beat('light'), self.tell(n / rounds))), self.pose, op, box, **more)
        pair = lambda q: None if q is None else [int(v) for v in q]
        return {'found': int(found), 'of': int(of), 'glare': glare, 'across': pair(told.get('across')), 'rest': pair(told.get('rest'))}

    def glare(self, imgs, box):
        """where it sits, in px; None: nobody can say"""
        if 'glare' not in self.mods:
            try:
                self.part('glare')
            except AttributeError:
                self.mods['glare'] = None
        if self.mods['glare'] is None:
            return None
        g = self.mods['glare'](imgs, box)
        return {'spots': [[float(v) for v in s] for s in g['spots']], 'share': float(g['share']), 'say': str(g['say']), 'cure': str(g['cure'])}

    def apply_light(self, job, r):
        self.light = r

    def evidence(self, frames, box):
        """a frame's map needs its two neighbours only, so maps made live are the same ones"""
        return self.eyes.evidence(frames, box)

    def gain(self):
        note = getattr(self.air, 'note', None) or {}
        if note.get('speed_a_tick'):
            return float(note['speed_a_tick'])
        r = trust.ratios([b for b in self.kept() if b.used])
        return float(np.median(r)) if len(r) else GAIN

    def run_burst(self, job):
        hive, search, flight = self.part('hive'), self.part('search'), self.part('flight')
        frames = self.session.frames(job['frames'], job['crc'])
        self.beat('pose')
        t0, t1 = job['open_s']
        last = frames
        if job.get('anew') and self.solved is not None:
            # the new pose may be made of this burst's own last pictures: those can't be asked whether it still stands
            mine = {hash(f.jpeg) for f in self.session.frames(self.solved[0]['frames'], self.solved[0]['crc'])}
            last = [f for f in frames if hash(f.jpeg) not in mine]
        before, after = [self.part('image')(f.jpeg) for f in frames if f.t < t0][-8:], [self.part('image')(f.jpeg) for f in last[-8:]]
        # the drawing may still be the one of the tipped HIVE: the person can be quicker than the next look
        a = follow(hive, before, self.pose, job['color'])
        if not a.ok and (job.get('anew') == 'all' or job.get('anew') is None and self.pose.up.get(job['color']) not in geom.ENDS):
            # the drawing was made for the other HIVE, ours was hidden then
            a = hive.solve(before, self.part('hive').learn(Cal(), self.poses) if self.poses else None, color=job['color'])
        b = follow(hive, after, a, job['color']) if a.ok else a
        if a.ok and b.ok and b.up[job['color']] != a.up[job['color']]:
            # it tipped under the balls: the laptop is judged by where the camera is
            b = changed(b, tilt=a.tilt, up=a.up)
        moved = shift(hive, a, b, job['color'], after, before) if a.ok and b.ok else math.inf
        del before, after  # 100 MB
        out = Burst(job['id'], job['station'], job['dist'], job['phi'], job['target'], job['wheel'], [], job['loaded'], a, b, False, '', job['role'])
        color = job['color']
        end = job['end']
        checks, how = [], {}
        flying = [f for f in frames if f.t >= t0 - BEFORE_S]
        steps = np.diff([f.t for f in flying])
        lost = float(1 - len(steps) * np.median(steps) / (flying[-1].t - flying[0].t)) if len(steps) > 5 else 1.0
        tipped = None
        if a.ok and scoring_end(a, color) == end:
            op = geom.opening(color, end, a.tilt[color])
            tipped = self.tip_time(hive, flying, a, color)
            launch = Launch(np.array(job['turret'], float), job['aim_deg'], job['dist'], job['target'], job['target'] * self.gain(), (t0, t1))
            box = crop(a, color)
            wide = not any(k.used for k in self.kept())
            self.beat('net')
            ev = self.evidence(flying, box)
            # what does the search find where no shot can be? A slow computer asks only the frames run backwards
            quiet = [] if job.get('quick') else [f for f in frames if t0 - NULL_S <= f.t < t0 - BEFORE_S]
            self.beat('search')
            noise = float(search.null(ev, a, launch, op, wide=wide, air=self.air))
            if len(quiet) > 20:
                still = replace(launch, open_s=(quiet[0].t + .15, quiet[-1].t - .9))
                noise = max(noise, float(search.null(self.evidence(quiet, box), a, still, op, wide=wide, air=self.air)))
            need = max(getattr(search, 'NEED', 4.0), 1.5 * noise)
            seeds = search.find(ev, a, launch, op, wide=wide, air=self.air, need=need)
            if not seeds and not wide:
                seeds, wide = search.find(ev, a, launch, op, wide=True, air=self.air, need=need), True
            for seed in seeds:
                self.beat('fit')
                k = flight.fit(ev, a, seed, launch, op, self.air)
                k.outcome, k.p_in = flight.outcome(ev, k, a, op)
                if tipped is not None and k.t0 + 0.5 > tipped or trust.resting_unseen((self.light or {}).get('rest')):
                    k.outcome, k.p_in = '?', None
                out.balls.append(trust.ball(k, job['stamp']))
            out.balls.sort(key=lambda k: k.t0)
            how = {'null': noise, 'wide': wide, 'box': box}
        checks = trust.burst(out, moved, lost, tipped is not None, first=not any(k.used for k in self.kept()), before=self.last_start())
        bad = trust.worst(checks)
        out.used = bad is None or bad.state != trust.RED
        out.why = '' if out.used else bad.say
        r = {'burst': out, 'checks': checks, 'moved': moved, 'lost': lost, 'tipped': tipped, **how}
        used = [k for k in self.kept() if k.used] + ([out] if out.used else [])
        if len(used) >= 2:
            self.beat('together')
            r['air'], again = flight.together(revive(plain(used)))
            r['refit'] = {str(k.id): k.balls for k in again}
        return r

    def last_start(self):
        """how far from the robot's own place the balls of the burst before started, if that is why it wasn't used"""
        b = next(reversed(self.bursts.values()), None)
        return trust.start_off(b) if b is not None and b.why == trust.STARTS else None

    def run_anew(self, job):
        """every recorded burst measured again with the pose and lens of now"""
        jobs = {j['id']: j for j in self.session.read('jobs') if j['job'] == 'burst'}
        ids = [i for i in job.get('ids') or self.bursts if i in jobs and i not in self.gone and i > self.looked]
        rest = OrderedDict((i, b) for i, b in self.bursts.items() if job.get('ids') and i not in ids)
        names = 'bursts', 'air', 'pose', 'end', 'checks'
        was = {n: getattr(self, n) for n in names}
        try:
            self.bursts, self.air, self.checks = rest, None, {}
            for n, i in enumerate(ids):
                self.tell(n / len(ids))
                j = {**jobs[i], 'anew': 'place' if job.get('ids') else 'all'}
                self.apply_burst(j, self.run_burst(j))
                if job.get('ids') and i in self.bursts and not self.bursts[i].used:
                    self.bursts[i].why = f'{WRONG_PLACE} {self.bursts[i].why}'
                self.pose = was['pose']  # each from the new one: the laptop may have stood elsewhere then
            return {'bursts': list(self.bursts.values()), 'air': self.air}
        finally:
            for n, v in was.items():
                setattr(self, n, v)

    def apply_anew(self, job, r):
        self.stale = []
        if 'bursts' not in r:
            self.spoilt |= set(job.get('ids') or [])
            return
        if job.get('ids'):
            self.spoilt |= set(job['ids']) - {b.id for b in r['bursts']}
        for b in r['bursts']:
            old = self.bursts[b.id]
            said = {n: self.said.pop((b.id, n)) for n in range(len(old.balls)) if (b.id, n) in self.said}
            for n, word in said.items():
                near = min(range(len(b.balls)), key=lambda m: abs(b.balls[m].t0 - old.balls[n].t0), default=None)
                if near is not None and abs(b.balls[near].t0 - old.balls[n].t0) < .06:
                    self.said[(b.id, near)] = word
            self.bursts[b.id] = b
        self.air = r['air']

    def run_looked(self, job):
        return {}

    def apply_looked(self, job, r):
        """a person looked at the belts: from here on they are judged by new balls only"""
        self.looked = job['burst']

    def tip_time(self, hive, frames, pose, color):
        """when the HIVE began to move, None = it stood"""
        seen = []
        for f in frames[::3]:
            self.beat('tip')
            seen.append((f.t, hive.tip(self.part('image')(f.jpeg), pose)[color][0]))
        for i in range(len(seen) - 2):
            if all(s in geom.ENDS and s != pose.up[color] for _, s in seen[i:i + 3]):
                while i and seen[i - 1][1] == '?':
                    i -= 1
                return seen[i][0]
        return None

    def apply_burst(self, job, r):
        if 'burst' not in r:
            return
        b = r['burst']
        self.end = self.end or job['end']
        self.bursts[b.id] = b
        if b.used:
            self.pose = b.pose_after
            self.with_ref()
        self.checks['burst'] = r['checks']
        for i, balls in (r.get('refit') or {}).items():
            if int(i) in self.bursts:
                old = self.bursts[int(i)]
                same = len(old.balls) == len(balls)
                for n, k in enumerate(balls):
                    k.p_in, k.outcome = (old.balls[n].p_in, old.balls[n].outcome) if same else (k.p_in, k.outcome)
                    trust.ball(k, job['stamp'])
                old.balls = balls
        if r.get('air'):
            self.air = r['air']

    def run_tap(self, job):
        return {}

    def apply_tap(self, job, r):
        """a person's word: in, out, or "not a ball" """
        self.said[(job['burst'], job['ball'])] = job['outcome']

    def run_undo(self, job):
        return {}

    def apply_undo(self, job, r):
        self.gone.add(job['burst'])

    def run_lost(self, job):
        return {}

    def apply_lost(self, job, r):
        """a burst thrown away: nobody looked where its balls went"""
        self.lost[job['id']] = job['loaded']

    def run_tip(self, job):
        return {}

    def apply_tip(self, job, r):
        """the CELL was tipped empty after this burst"""
        self.emptied = job['burst']

    def inside(self):
        """balls that may lie in the CELL: all that weren't seen to miss"""
        return sum(b.loaded - sum(k.outcome in ('out', 'bounced') for k in b.balls) for b in self.bursts.values() if b.id > self.emptied) + sum(n for i, n in self.lost.items() if i > self.emptied)

    # ---- what follows from all of it

    def kept(self):
        """bursts with the person's word on top, none of it written back"""
        out = []
        for b in self.bursts.values():
            if b.id in self.gone:
                continue
            balls = []
            for n, k in enumerate(b.balls):
                word = self.said.get((b.id, n))
                if word == 'not a ball':
                    k = changed(k, grade='X', why=k.why + ['you said it is no ball'])
                elif word == 'out' and k.outcome == 'bounced':
                    k = changed(k, why=k.why + ['your word'])  # it went through and came back: out, but no miss of the opening
                elif word:
                    k = changed(k, outcome=word, p_in=float(word != 'out'), why=k.why + ['your word'])
                balls.append(k)
            old = {'used': False, 'why': WRONG_PLACE} if b.id in self.spoilt else {'used': False, 'why': 'Shot before you looked at the belts.'} if b.used and b.id <= self.looked else {}
            out.append(changed(b, balls=balls, **old))
        return out

    def refold(self):
        self.beat('table')
        self.tuner = self.part('tuner')(away='right' if not self.placed or self.pose.camera[0] < geom.PIVOT_Y else 'left')
        for b in self.kept():
            if b.used:
                self.tuner.add(b)

    def plan(self):
        """what the main process needs to know"""
        self.beat('table')
        kept = self.kept()
        used = [b for b in kept if b.used]
        op = self.where()[2] if self.placed else None
        table = self.tuner.table()
        verdict = self.tuner.verdict()
        after = self.tuner.next()
        dist, factor, role, side = after if after else (None, 1.0, None, None)
        out = self.tuner.describe()
        air = vars(self.air) if self.air is not None else None
        checks = trust.session(used, op, air, self.looked)
        sick = trust.doctor(used, air)
        if sick is None and out.get('hints'):
            h = out['hints'][0]
            sick = h['name'], h['say'], trust.ELSEWHERE if 'Wave' in h['cure'] else h['cure'], ''
        cells = list(self.where()[:2]) if self.placed else []
        if self.placed and (self.seen_from is None or np.linalg.norm(self.seen_from[0] - self.pose.camera) > 3 or self.seen_from[1] != cells):
            rows = self.part('flight').forecast(self.pose, STATIONS, op) if hasattr(self.part('flight'), 'forecast') else []
            self.seen_from = self.pose.camera, cells, trust.spot(self.pose.camera, *cells, rows)
        cal = self.part('hive').learn(Cal(), self.poses) if self.poses else None
        pose = changed(self.pose) if self.pose is not None else None
        if pose is not None:
            vars(pose).pop('ref', None)  # the main process has no use for a picture
        return {'done': self.done, 'error': self.error, 'pose': pose, 'zoomed': self.zoomed, 'looked': self.looked, 'sure': self.sure is not None, 'by_clicks': bool(self.solved and self.solved[1] == 'clicks'), 'again': self.points is not None, 'refused': self.refused, 'stale': self.stale, 'doubt': self.doubt, 'unsure': 'ruler' if air and trust.odd_air(air) == (True, False) else None, 'corner_off': float(np.median([trust.start_off(b) for b in used if trust.good(b)])) if any(trust.good(b) for b in used) else None, 'by_eye': bool(getattr(pose, 'weak', False)), 'spot': self.seen_from and self.seen_from[2], 'cal': cal, 'yes': self.yes, 'place': trust.place(self.pose, self.yes, self.error), 'light': trust.light(*(self.light.get(k) for k in ('found', 'of', 'glare', 'across', 'rest'))) if self.light else trust.light(None), 'glare': (self.light or {}).get('glare'),
                'cell': cells, 'opening': op, 'box': crop(self.pose, cells[0]) if cells else None, 'air': air, 'gain': self.gain(),
                'next': after and {'dist': float(dist), 'factor': float(factor), 'role': role, 'side': side}, 'table': table, 'verdict': verdict, 'describe': {**self.facts(used), **out}, 'curve': self.curve(table), 'band': self.band(),
                'bursts': kept, 'checks': checks, 'last': self.checks.get('burst', []), 'doctor': sick, 'inside': self.inside()}

    def curve(self, table):
        """target speeds by the robot's own distance: 30, 30.5 ... 75 in"""
        d = np.arange(30, 75.01, .5)
        return [self.tuner.speed(float(q)) for q in d] if hasattr(self.tuner, 'speed') else np.interp(d, table.d, table.v).tolist()

    def band(self):
        """80 % of the best speeds the fit still thinks possible"""
        fit = getattr(self.tuner, 'fit', None)
        if fit is None:
            return None
        from .tune import KNOTS, LW
        q = fit.predict(KNOTS, 40)
        v = np.exp(LW[q.argmax(2)])
        return {'low': np.quantile(v, .1, axis=0).tolist(), 'high': np.quantile(v, .9, axis=0).tolist()}

    def facts(self, used):
        """for the robot's result file"""
        from .app import verdict
        fit, rows = getattr(self.tuner, 'fit', None), []
        for b in used:
            w = [verdict(k) for k in trust.good(b)]
            rows.append(f"{b.odo_dist:.1f}:{trust.median(b.wheel):.0f}:{w.count('SHORT')}:{w.count('IN')}:{w.count('LONG')}:{w.count('WIDE')}:{w.count('BOUNCED OUT')}")
        test = [k for b in used if b.role == 'check' for k in trust.good(b) if k.outcome != '?']
        out = {'shots': ';'.join(rows), 'verify_in': sum(k.outcome == 'in' for k in test), 'verify_balls': len(test)}
        if fit is not None:
            out.update(angle=float(fit.mu[0]), gain=float(math.exp(fit.mu[1])))
        return out

    # ---- live

    def watch(self, frame, net):
        """a picture that can't be looked at (no memory, broken) shuts the eyes, it doesn't end the worker"""
        try:
            r = self.look(frame, net)
            self.blind = 0
        except Exception as e:
            self.blind += 1
            if self.blind in (1, 30):
                self.session.say(traceback.format_exc())
            if self.blind >= 30:
                raise
            r = {'n': frame.n, 't': frame.t, 'ok': False, 'why': f'{type(e).__name__}: {e}'}
        return r

    def look(self, frame, net):
        """one live frame: is the HIVE where it was, which CELL is up"""
        r = {'n': frame.n, 't': frame.t, 'ok': False}
        if self.pose is None or not self.pose.ok and self.sure is None:
            return r
        im = self.part('image')(frame.jpeg)
        color = self.where()[0]
        if self.sure is None or not hasattr(self.part('hive'), 'hangs') or self.inside() < 4:
            self.recent, self.swing = [], '?'
        else:
            # only while the CELL has to be emptied, nobody may shoot then: 40 ms and more a picture. It needs no pose that stands and never opens the eyes
            # the newest pictures, close together: is it still right now?
            self.recent = [*[q for q in self.recent[-3:] if frame.t - q[0] < .35], (frame.t, im)]
            if frame.t - self.swung_at >= SWING_S:
                self.swung_at = frame.t
                word, up = self.part('hive').hangs([q for _, q in self.recent], self.sure, color), self.sure.up[color]
                self.swing = up if word == 'rest' else {'scoring': 'audience', 'audience': 'scoring'}.get(up, '?') if word == 'tipped' else word
            r['swing'] = self.swing
        if not self.pose.ok:
            return r
        p = follow(self.part('hive'), [im], self.pose, color)
        now = getattr(p, 'facts', None) or {}
        up = dict(p.up)
        only_still = now is not getattr(self.pose, 'facts', None) and 'slid' in now and not getattr(p, 'weak', False)
        if only_still or abs(abs(p.tilt[color]) - 30) > REST:
            up[color] = '?'  # the laptop stands still, but the ribs don't say that the CELL is up: somebody in front, or it is on its way
        r.update(ok=bool(p.ok), up=up, support=p.support, why=p.why)
        if p.ok:
            r.update(R=p.R, t_vec=p.t, tilt=p.tilt, moved=shift(self.part('hive'), self.pose, p, color, [im]))
        if frame.n % 10 == 0:
            r['luma'] = float(im[::8, ::8].mean())
            if frame.t - self.shone > 1:
                self.shone = frame.t
                g = self.glare([im], crop(self.pose, self.where()[0]))
                if g:
                    r['glare'] = g
        if net:
            self.eyes.evidence([frame], crop(self.pose, self.where()[0]))
        return r


def made():
    """which program and which net"""
    here, out = Path(__file__).parent, {}
    for name, files in (('code', [*here.glob('*.py'), *(here / 'kernel').glob('*.c')]), ('net', (here / 'models').glob('*.onnx'))):
        h = hashlib.sha256()
        for p in sorted(files):
            h.update(p.name.encode() + p.read_bytes())
        out[name] = h.hexdigest()[:10]
    return out


def decisions(job, r):
    """what a result decides, without its decimals"""
    b, p = r.get('burst'), r.get('pose')
    side = lambda q: None if q is None else (bool(q.ok), q.up)
    out = {'failed': bool(r.get('error'))}
    if job['job'] == 'burst' and b is not None:
        out.update(used=b.used, balls=len(b.balls), outcomes=[k.outcome for k in b.balls], grades=[k.grade for k in b.balls], before=side(b.pose_before), after=side(b.pose_after))
    if job['job'] == 'pose':
        out.update(pose=side(p), asks=bool(p is not None and p.why.startswith('ask')))
    if job['job'] == 'light':
        out.update(found=r.get('found'), of=r.get('of'))
    return out


def farthest(a, b, at=''):
    """the largest difference between two results: (size, where)"""
    if isinstance(a, dict) and isinstance(b, dict):
        return max([farthest(a.get(k), b.get(k), f'{at}.{k}') for k in {**a, **b}], default=(0.0, at))
    if isinstance(a, list) and isinstance(b, list) and len(a) == len(b):
        return max([farthest(x, y, f'{at}[{i}]') for i, (x, y) in enumerate(zip(a, b))], default=(0.0, at))
    if repr(a) == repr(b):
        return 0.0, at
    if type(a) in (int, float) and type(b) in (int, float) and a == a and b == b:
        return abs(a - b), at
    return math.inf, at  # another word, another length


def replay(folder, parts=None, device=None, out=None):
    """every burst and the table again from the raw files. -> (Brain, lines that say what isn't the same to the last bit).
    Brain.report: the counts; Brain.wrong: what is decided otherwise"""
    old = Session(folder, write=False)
    # another graphics card rounds differently in the 6th digit, so the same one is asked for
    was = [j['device'] for j in old.read('jobs') if j.get('device')]
    device = device or (was[-1] if was else 'auto')
    new = Session(out) if out else Session(folder, write=False)
    if out:
        new.frames = old.frames
    brain = Brain(new, parts, device)
    known, diff = brain.results() if not out else Brain(old, parts).results(), []
    wrong, same, far = [], 0, []
    then = Brain(old, parts, device)  # the table the folder's own results give
    for job in old.read('jobs'):
        brain.do(job)
        got = brain.raw
        want = known.get(job['k'])
        if want is None:
            diff.append(f"job {job['k']} ({job['job']}): no result in the folder")
        elif repr(got) != repr(want):
            diff.append(f"job {job['k']} ({job['job']}): {first_difference(want, got)}")
            far.append((*farthest(want, got), f"job {job['k']} ({job['job']})"))
            a, b = decisions(job, revive(want)), decisions(job, revive(got))
            wrong += [f"job {job['k']} ({job['job']}): {k} was {a[k]}, is {b.get(k)}" for k in a if a[k] != b.get(k)]
        else:
            same += 1
        if want is None:
            wrong.append(diff[-1])
        else:
            then.apply(job, revive(want), quick=True)
    now = getattr(brain._eyes, 'device', None)
    if diff and len(set(was) | {now} - {None}) > 1:
        diff.append(f"the session was computed on {', '.join(sorted(set(was)))}, this one on {now}: tiny differences are normal then")
    if brain.tuner is None:
        brain.refold()
    then.refold()
    a, b = then.tuner.table(), brain.tuner.table()
    apart = float(np.abs(np.asarray(a.v) - np.asarray(b.v)).max()) if len(a.v) == len(b.v) else math.inf
    if apart > TABLE_SAME + 1e-6:
        wrong.append(f'the table is up to {apart:.2f} ticks/s apart')
    was_made, is_made = [r['made'] for r in old.read('checks') if 'made' in r], made()
    brain.report = [f'{same} of {same + len(far)} results are the same to the last bit', f'the table is {"the same to the last bit" if apart == 0 else f"up to {apart:.2g} ticks/s apart"}',
                  f"device: then {', '.join(sorted(set(was))) or '?'}, now {now}"]
    if far:
        words, sizes = [f for f in far if f[0] == math.inf], [f for f in far if f[0] < math.inf]
        if sizes:
            brain.report.insert(1, 'largest difference %.2g in %s%s' % (max(sizes)[0], max(sizes)[2], max(sizes)[1]))
        if words:
            brain.report.insert(1, f'{len(words)} results have another word or length, first {words[0][2]}{words[0][1]}')
    for k, name in (('code', 'program'), ('net', 'ball net')):
        seen = {m[k] for m in was_made}
        brain.report.append(f"{name}: " + ("the session didn't write down which" if not seen else 'the same' if seen == {is_made[k]} else 'has changed since the session'))
    brain.wrong = wrong
    return brain, diff


def first_difference(a, b, at=''):
    if isinstance(a, dict) and isinstance(b, dict):
        for k in {**a, **b}:
            if repr(a.get(k)) != repr(b.get(k)):
                return first_difference(a.get(k), b.get(k), f'{at}.{k}')
    if isinstance(a, list) and isinstance(b, list) and len(a) == len(b):
        for i, (x, y) in enumerate(zip(a, b)):
            if repr(x) != repr(y):
                return first_difference(x, y, f'{at}[{i}]')
    return f'{at} was {str(a)[:80]}, is {str(b)[:80]}'


# ---- its own process

SILENT_S = 5.0  # eyes are shut after 0.3 s anyway; a restart costs 10 s and more, so not for a busy moment
STUCK_S = {'start': 90, 'burst': 60, 'yes': 60, 'tap': 60, 'undo': 60, 'lost': 60, 'net': 30, 'pose': 90, 'light': 60, 'search': 60, 'together': 60, 'table': 60, 'fit': 30, 'tip': 20, 'live': 2.0, 'idle': 1e9}


def priority(high):
    """the main process a step above the PC's other programs: a late picture shuts the robot. The worker as everybody"""
    if sys.platform == 'win32':
        k = ctypes.WinDLL('kernel32')
        k.GetCurrentProcess.restype = ctypes.c_void_p
        k.SetPriorityClass(ctypes.c_void_p(k.GetCurrentProcess()), 0x8000 if high else 0x20)


def process(conn, folder, parts, device):
    priority(False)
    state = {'stage': 'start', 'since': time.perf_counter(), 'on': True}
    lock = threading.Lock()

    def send(kind, body):
        with lock:
            conn.send((kind, body))

    def beat(stage):
        state.update(stage=stage, since=time.perf_counter())

    def pulse():
        if sys.platform == 'win32':
            k = ctypes.WinDLL('kernel32')
            k.GetCurrentThread.restype = ctypes.c_void_p
            k.SetThreadPriority(ctypes.c_void_p(k.GetCurrentThread()), 2)
        while state['on']:
            try:
                send('beat', (state['stage'], time.perf_counter() - state['since']))
            except OSError:
                os._exit(0)
            time.sleep(0.1)

    threading.Thread(target=pulse, daemon=True).start()
    session = Session(folder, log='worker.txt')
    trace = open(session.dir / 'worker.txt', 'a', encoding='utf-8')
    faulthandler.enable(trace)  # a crash in C leaves its place
    if os.environ.get('SHOTCAM_TRACE'):
        faulthandler.dump_traceback_later(float(os.environ['SHOTCAM_TRACE']), file=trace)
    try:
        brain = Brain(session, parts, device, beat)
        brain.tell = lambda part: send('part', part)
        brain.restore()
        brain.eyes
        plan = brain.plan()
        send('ready', {'device': getattr(brain.eyes, 'device', device), 'done': brain.done})
        send('plan', plan)
        while True:
            beat('idle')
            kind, body = conn.recv()
            if kind == 'job':
                if body['k'] > brain.done:  # else restore() has met it in the folder already
                    brain.do(body)
                send('done', body['k'])
                send('plan', brain.plan())
            elif kind == 'frame':
                beat('live')
                send('live', brain.watch(*body))
            elif kind == 'end':
                break
    except (EOFError, OSError):
        pass
    except Exception:
        session.say('worker: ' + traceback.format_exc())
        try:
            send('broke', traceback.format_exc(limit=3))
        except OSError:
            pass
    finally:
        state['on'] = False


class Remote:
    """the main process's end. Never blocks: a sender and a receiver thread stand between, a restart has its own"""
    inline = False

    def __init__(self, folder, parts=None, devices=('auto',)):
        self.folder, self.parts, self.devices = str(folder), parts or {}, list(devices)
        self.at, self.jobs, self.restarts = 0, OrderedDict(), 0
        self.inbox = queue.Queue()
        self.on_live = None  # called at once, from the receiver's thread
        self.on, self.ready, self.quick, self.born = True, False, 0, -99.0
        self.heard, self.stage, self.stage_s = time.perf_counter(), 'start', 0.0
        self.changing = threading.Lock()  # one start at a time
        self.launch()

    def launch(self):
        ctx = mp.get_context('spawn')
        self.conn, far = ctx.Pipe()
        self.proc = ctx.Process(target=process, args=(far, self.folder, self.parts, self.devices[min(self.at, len(self.devices) - 1)]), daemon=True)
        self.proc.start()
        far.close()
        self.ready = False
        self.heard = self.born = time.perf_counter()
        self.stage, self.stage_s = 'start', 0.0
        self.outbox, self.newest = queue.Queue(), None
        me = self.conn
        self.hands = [threading.Thread(target=self.sender, args=(me, self.outbox), daemon=True), threading.Thread(target=self.receiver, args=(me,), daemon=True)]
        for t in self.hands:
            t.start()

    def sender(self, conn, box):
        while True:
            m = box.get()
            if m is None:
                return
            if m == 'frame':
                # only the newest one: an old picture proves nothing
                m, self.newest = self.newest, None
                if m is None:
                    continue
            try:
                conn.send(m)
            except (OSError, ValueError):
                return

    def receiver(self, conn):
        while True:
            try:
                kind, body = conn.recv()
            except (EOFError, OSError, TypeError):
                return
            if conn is not self.conn:
                return
            self.heard = time.perf_counter()
            if kind == 'beat':
                self.stage, self.stage_s = body
                continue
            if kind == 'ready':
                self.ready = True
            if kind == 'live' and self.on_live:
                self.on_live(body)
                continue
            self.inbox.put((kind, body))

    @property
    def busy(self):
        return bool(self.jobs) or not self.ready

    def submit(self, job):
        """the job is in jobs.jsonl already: a restarted worker finds it there by itself"""
        self.jobs[job['k']] = job
        if self.ready:
            self.outbox.put(('job', job))

    def frame(self, frame, net=False):
        if self.busy:
            return
        waiting, self.newest = self.newest, ('frame', (frame, net))
        if waiting is None:
            self.outbox.put('frame')

    def poll(self):
        out = []
        while not self.inbox.empty():
            kind, body = self.inbox.get()
            if kind == 'done':
                self.jobs.pop(body, None)
            if kind == 'ready':
                for k, job in list(self.jobs.items()):
                    if k <= body['done']:
                        self.jobs.pop(k)
                    else:
                        self.outbox.put(('job', job))
            out.append((kind, body))
        now = time.perf_counter()
        broke = any(k == 'broke' for k, _ in out)
        # a PC that needs a minute to load it needs it again: every new start gets longer
        silent = now - self.heard > (60 * min(4, 1 + self.restarts) if not self.ready else SILENT_S)
        stuck = self.stage_s > STUCK_S.get(self.stage, 60)
        if self.on and not self.changing.locked() and (broke or silent or stuck or not self.proc.is_alive()):
            why = 'broke' if broke else 'silent' if silent else f'stuck in {self.stage}' if stuck else 'ended'
            if self.stage in ('start', 'net', 'light', 'live') and (broke or stuck):
                self.at += 1  # the graphics card may be the trouble
            self.restarts += 1
            self.ready = False
            self.changing.acquire()
            threading.Thread(target=self.restart, daemon=True).start()
            out.append(('restart', why))
        return out

    def restart(self):
        try:
            # one that dies at once (no memory) isn't started twenty times a minute
            self.quick = self.quick + 1 if time.perf_counter() - self.born < 20 else 0
            self.stop_process()
            time.sleep(min(10, .5 * 2 ** self.quick) if self.quick > 1 else 0)
            if self.on:
                self.launch()
        finally:
            self.changing.release()

    def stop_process(self):
        self.outbox.put(None)
        self.proc.terminate()
        self.proc.join(5)
        # never close a pipe under a thread that still reads: its number may go to the next pipe
        for t in self.hands:
            t.join(5)
        if not any(t.is_alive() for t in self.hands):
            self.conn.close()

    def close(self):
        self.on = False
        with self.changing:
            self.stop_process()


class Inline:
    """the same without a process: replay, tests"""
    busy, ready, restarts, inline = False, True, 0, True
    stage = 'idle'

    def __init__(self, folder, parts=None, session=None):
        self.brain = Brain(session or Session(folder), parts).restore()
        self.out = [('ready', {'device': getattr(self.brain.eyes, 'device', 'inline'), 'done': self.brain.done}), ('plan', self.brain.plan())]

    def submit(self, job):
        self.brain.do(job)
        self.out += [('done', job['k']), ('plan', self.brain.plan())]

    def frame(self, frame, net=False):
        self.out.append(('live', self.brain.watch(frame, net)))

    def poll(self):
        out, self.out = self.out, []
        return out

    def close(self):
        pass
