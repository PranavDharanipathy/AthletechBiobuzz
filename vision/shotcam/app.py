"""The main process: camera, robot, page, disk, words, and the only place that may say eyes 1. Nothing heavy, nothing that can hang."""
import inspect
import json
import platform
import math
import queue
import threading
import time
import traceback
from importlib import metadata
from collections import deque
from dataclasses import replace

import numpy as np
from scipy.interpolate import PchipInterpolator

from . import geom, trust, tune, worker
from .session import MIN_FREE, free, pictures, plain, write_whole
from .types import Check

EYES_S, POSE_S, HUNG_S = 0.3, 0.5, 0.3
RING_S = 18.0
QUIET_S = 1.5
WAIT_S = 5.0  # what the robot waits for is named when it lasts longer
BROKEN = 3  # bursts in a row that don't count: then it stops and says why
BACK_S = 8.0  # so long the program looks by itself whether the emptied HIVE is back
BEFORE_S, AFTER_S = 3.3, 2.0
POSE_FRAMES, LIGHT_S = 8, 3.0
RETRY_S = 4.0
LOADED = 4
LUMA = 0.15
GLARE_NEW, GLARE_S, GLARE_REST = 0.015, 2.0, 30.0  # new glare, share of the box; for so long; tested again no sooner
GOOD_END = ('all seen', 'trigger let go', 'time is up')
WAIVE = ('seeing', 'labels')
ECHO_D = np.arange(33, 72.01, .5)


def speeds(table, d):
    """as the robot does it: rounded to 0.1, PCHIP through every point, flat outside"""
    x, y = np.round(np.asarray(table.d, float), 1), np.round(np.asarray(table.v, float), 1)
    return PchipInterpolator(x, y)(np.clip(d, x[0], x[-1]))


def takes(d, stop, room=0.0):
    """would the robot shoot from here for this stop? Its own rule, CameraBurst.there(): within 4 in of it and 30 to 75 in from the HIVE. room: so much inside, so that the words don't flicker at the border"""
    return abs(d - stop) <= 4 and 30 + room <= d <= 75 - room


def held_up(s, wish, blind):
    """what the robot waits for right now, condition by condition as in CameraBurst.walk() -> (what, what to do), or None = nothing but the person's own next step"""
    step, d, n = s.get('step'), s.get('dist', math.nan), wish.get('dist', math.nan)
    if step in ('WAIT_LAPTOP', 'DRIVE', 'AIM', 'READY') and blind:
        return f'The robot stays shut: {blind}', 'Nobody in front of the camera, laptop still, other programs closed.'
    if step == 'DRIVE' and takes(d, n):
        if not s.get('still'):
            return 'Let go of the sticks: the robot still moves', 'It has to stand still before it aims.'
        return 'The robot stands right but does not start', f"It says: {s.get('line', '')}. If it stays: plug the cable out and in."
    if step == 'AIM':
        if not int(s.get('spent') or 0) < int(wish.get('burst') or 0):
            return 'The robot waits for a new burst from the laptop', 'If it stays: plug the cable out and in.'
        if not s.get('on', True) or abs(s.get('turret_err') or 0.0) > 4:
            return 'The turret does not reach the HIVE', 'Turn the front of the robot more toward the HIVE. Still not: look whether the turret is free.'
        if 'REFUSED' in s.get('line', ''):
            return 'The robot refuses this speed', f"{s['line']}. Drive exactly to {n:.0f} in."
        if s.get('battery', 99) < 10.5:
            return 'Put in a charged battery', f"{s['battery']:.1f} V: the robot starts nothing under 10.5 V."
        return 'The wheel does not get to its speed', f"{s.get('wheel') or 0:.0f} of {s.get('target') or 0:.0f}. Charged battery? Both motors plugged in, belts on?"
    if step == 'READY' and (s.get('pad_ms') or 0) > 250:
        return 'The robot does not hear the gamepad', 'Wake it up, look at the Driver Hub.'
    if step == 'READY' and (s.get('trigger') or 0) >= .2:
        return 'LET GO of the trigger, then hold it again', 'Every burst needs a new press, without touching a stick.'
    return None


class Safety:
    """eyes 1 only while every part has just proved it works. Any doubt: stop goes out before anything else happens"""

    def __init__(self, robot, clock=time.perf_counter):
        self.robot, self.clock = robot, clock
        self.wish = {}
        self.why = ''  # latched stop
        self.shut = 'starting'  # what the app itself knows against shooting
        self.brain_at = self.frame_t = self.pose_at = self.up_at = -math.inf
        self.said, self.changed = '', lambda why: None

    def trip(self, why):
        """from any thread, never waits, never raises"""
        self.why = self.why or why
        try:
            self.robot.stop()
        except Exception:
            pass
        try:
            self.send()
        except Exception:
            pass

    def clear(self):
        self.why = ''
        self.robot.go()

    def blind(self, now):
        """why eyes is 0, '' = it sees"""
        if self.why:
            return self.why
        if self.shut:
            return self.shut
        if not now - self.brain_at < HUNG_S:
            return 'the program is stuck'
        if not now - self.frame_t < EYES_S:
            return 'no fresh pictures'
        if not now - self.pose_at < POSE_S:
            return "I don't see the HIVE"
        if not now - self.up_at < POSE_S:
            return "I can't see that our CELL is up"
        return ''

    def send(self):
        now = self.clock()
        blind = self.blind(now)
        session = (self.robot.state() or {}).get('session')
        if blind != self.said:
            self.said = blind
            self.changed(blind)
        if session:
            self.robot.want({**self.wish, 'session': session, 'eyes': int(not blind), 'stop': int(bool(self.why))})
        return blind


class App:
    def __init__(self, session, robot, source, brain, clock=time.perf_counter, notes=(), rehearsal=False):
        self.session, self.robot, self.source, self.brain, self.clock = session, robot, source, brain, clock
        self.safe = Safety(robot, clock)
        self.shut_by = ''  # why the eyes were shut last while a burst went on
        self.safe.changed = self.blinked
        self.lock = threading.RLock()
        self.ages = deque(maxlen=900)  # s from a picture's exposure to "I looked at it"
        self.ring, self.fresh = deque(), deque()
        self.presses = queue.Queue()
        self.plan, self.live, self.state = {}, {}, {}
        self.color = None  # the alliance, only ever from the robot
        self.notes, self.rehearsal = list(notes), rehearsal
        robot.go()
        self.began, self.last_frame = clock(), -math.inf
        jobs = session.read('jobs')
        self.k = max((j['k'] for j in jobs), default=0)
        self.burst = max((j['id'] for j in jobs if j['job'] in ('burst', 'lost')), default=0)
        self.table_id = max([j.get('table_id', 0) for j in jobs], default=0)
        self.pending = None  # job on its way: (k, name, since)
        self.part = 0.0  # how much of it is done, if it says so
        self.rec = None
        self.tried = -math.inf
        self.lost_since = self.moved_since = self.dark_since = self.flip_since = self.low_since = None
        self.luma = self.luma0 = math.nan
        self.tipping = False
        self.sent = None  # table on the robot: dict(id, table, ok)
        self.saved = self.failed = None
        self.word = ''  # the last burst in words
        self.owed = None  # a thrown away burst that isn't written down yet
        self.waits = None, 0.0  # what the robot waits for, since when
        self.broken = []  # why the last bursts in a row didn't count: (what, what to do)
        self.later = None  # a press that waits for the job before it
        self.emptied_at = None  # a person pressed It's empty, and the HIVE isn't seen at rest yet
        self.anew = False  # the HIVE was looked for again: the recorded bursts come next
        self.hub = ''  # for the Driver Hub, when the page's sentence is longer than its 60 letters
        self.asked = set()  # checks for which the HIVE was looked for again already
        self.waived = set()  # (check, bursts so far): a person's "go on" ends with the next burst
        self.clicks, self.four, self.fix = None, [], False
        self.settled, self.settling = not hasattr(source, 'settle'), False
        self.weighed = self.settled  # the camera set for the place where balls fly, looked at again after every burst
        self.unlit = False  # the light changed since the last test
        self.set_at = -math.inf  # older pictures were taken with another setting
        self.settling_at, self.relit = 0.0, False  # since when; it was set otherwise, so the light is tested again
        self.glare, self.shone_since, self.lit = None, None, -math.inf  # glare on the live picture; new glare since; last light test
        self.spoilt, self.camera_was, self.told = None, None, {}
        self.cal, self.cal_file = None, None
        self.net_live = False
        self.device = ''
        self.face = self.draft = ('start', 'Getting ready', '', [])
        self.robot_id, self.sped_at = None, math.nan
        self.held, self.closer = None, ''  # the match's table; "Closer by 2 in"
        self.stop = threading.Event()
        self.work = {}  # explain / install: text and state
        self.zoom, self.proven = 0.0, False
        self.odd = 0  # looks in a row with another focal length
        self.space, self.size = math.inf, 0
        self.care()
        brain.on_live = self.seen
        if jobs:
            self.say(f'goes on with this session: {self.burst} bursts')
        else:
            self.word = unproven(session.dir)

    def blinked(self, why):
        if self.rec:
            self.shut_by = why or self.shut_by
            self.say(f'eyes shut: {why}' if why else 'eyes open')

    # ---- from other threads
    def on_frame(self, f):
        """camera thread. f None: no picture came"""
        if f is None:
            return
        self.last_frame = f.t_arrive
        if f.copy:
            return
        with self.lock:
            self.ring.append(f)
            self.fresh.append(f.t_arrive)
            while self.ring and f.t - self.ring[0].t > RING_S:
                self.ring.popleft()
            while self.fresh and f.t_arrive - self.fresh[0] > 2:
                self.fresh.popleft()
        if not self.pending:
            self.brain.frame(f, self.net_live and self.rec is not None)

    def press(self, name, **more):
        """page thread. STOP doesn't wait for anybody"""
        if name == 'stop':
            self.safe.trip('You pressed STOP')
        self.presses.put((name, more))

    def pulse(self):
        """safety thread, 10 a second"""
        self.safe.send()

    # ---- helpers

    def say(self, text):
        self.session.say(text)

    def check(self, c):
        self.session.add('checks', {'t': self.clock(), 'check': c})

    def last(self, seconds=None, n=None):
        with self.lock:
            v = list(self.ring)
        if n:  # for a pose: none from before the camera was set otherwise
            return [f for f in v if f.t >= self.set_at][-n:]
        return [f for f in v if f.t > v[-1].t - seconds] if seconds and v else v

    def job(self, name, frames=None, **more):
        """written down first, then done"""
        self.k += 1
        self.pending, self.part = (self.k, name, self.clock()), 0.0
        j = {'k': self.k, 'job': name, **({'device': self.device} if name in ('light', 'burst', 'pose') else {}), **more}
        if self.brain.inline:
            self.write(j, frames)
        else:
            # a busy disk may take seconds for 60 MB
            threading.Thread(target=self.write, args=(j, frames), daemon=True).start()

    def write(self, j, frames):
        try:
            if frames is not None:
                j['frames'] = f"{j['job']}_{j['k']:03d}"
                j['stamp'], frames = timed(frames)
                j['crc'] = self.session.save_frames(j['frames'], frames)
            self.session.add('jobs', j)
            self.brain.submit(j)
        except Exception as e:
            self.safe.trip(f"I can't write to the disk: {e}")
            self.say(traceback.format_exc())
            self.pending = None

    # ---- the loop, about 30 a second

    def tick(self):
        now = self.clock()
        t = [now]
        for step in (self.listen, self.read_robot, self.record, self.buttons_pressed):
            step(now)
            t.append(self.clock())
        self.hub = ''
        self.safe.shut = self.decide(now)
        t.append(self.clock())
        self.safe.brain_at = t[-1]
        if t[-1] - t[0] > .15:
            self.say('slow: ' + ', '.join(f'{n} {1000 * (b - a):.0f}' for n, a, b in zip(('worker', 'robot', 'burst', 'buttons', 'decide'), t, t[1:])) + ' ms')

    def care(self):
        """what may take long and is never urgent"""
        self.space, self.size = free(self.session.dir), self.session.size()
        try:
            self.about()
        except Exception:
            self.say(traceback.format_exc())  # only a note for home, never a reason to stop

    def about(self):
        """what is needed to understand this folder on another PC: about.json, and every change of the camera in checks.jsonl"""
        safe = lambda o: json.loads(json.dumps(o, default=str))
        if not self.told:
            packages = {}
            for name in ('numpy', 'scipy', 'opencv-python', 'av', 'onnxruntime-directml', 'onnxruntime', 'onnxruntime-gpu'):
                try:
                    packages[name] = metadata.version(name)
                except metadata.PackageNotFoundError:
                    pass
            self.told = {**worker.made(), 'python': platform.python_version(), 'windows': platform.platform(), 'cpu': platform.processor(), 'packages': packages, 'rehearsal': self.rehearsal}
        info = getattr(self.source, 'info', {})
        health = [plain(c) for c in self.source.health()] if hasattr(self.source, 'health') else []
        asked = safe({k: info.get(k) for k in ('name', 'via', 'codec', 'pix', 'stamp', 'opened', 'why', 'effects', 'settings', 'metered', 'auto')}) if info else None
        if asked != self.camera_was:
            self.camera_was = asked
            self.session.add('checks', {'t': self.clock(), 'camera': asked, 'health': safe(health)})
        write_whole(self.session.dir / 'about.json', json.dumps(safe({**self.told, 'device': self.device, 'camera': dict(info), 'health': health, 'lens': plain(self.cal), 'robot': self.robot.link(), 'worker_restarts': self.brain.restarts}), indent=1).encode())

    def buttons_pressed(self, now):
        while not self.presses.empty():
            press = self.presses.get()
            if press[0] in ('emptied', 'back') and self.pending:
                self.later = press  # it looks at the HIVE every few seconds just then: the word waits, it isn't lost
            else:
                self.pressed(now, *press)
        if self.later and not self.pending:
            press, self.later = self.later, None
            self.pressed(now, *press)

    def listen(self, now):
        for kind, body in self.brain.poll():
            if kind == 'ready':
                self.device = body['device']
                self.net_live = bool(body.get('fast'))
            elif kind == 'plan':
                if self.pending and self.pending[1] == 'light' and body['done'] >= self.pending[0]:
                    self.unlit = False
                self.plan = {**body, 'light': trust.light(None)} if self.unlit else body  # the worker only knows the old test
                if self.pending and body['done'] >= self.pending[0]:
                    k, name, since = self.pending
                    self.pending = None
                    self.finished(name, now)
            elif kind == 'live':
                self.seen(body)
            elif kind == 'part':
                self.part = body
            elif kind == 'restart':
                self.part = 0.0
                self.say(f'worker restarted: {body}')
                self.live = {}

    def seen(self, m):
        self.live = m
        self.ages.append(self.clock() - m['t'])
        self.safe.frame_t = m['t']
        if 'luma' in m:
            self.luma = m['luma']
        if 'glare' in m:
            self.glare = m['glare']
            new = fresh_glare((self.plan.get('glare') or {}).get('spots', []), self.glare['spots'], self.plan.get('box')) > GLARE_NEW
            self.shone_since = (self.shone_since or m['t']) if new else None
        if not m['ok']:
            self.lost_since = self.lost_since or m['t']
            return
        self.lost_since = None
        self.safe.pose_at = m['t']
        cell = self.plan.get('cell')
        up = m['up'].get(cell[0]) if cell else None
        if up == (cell and cell[1]):
            self.safe.up_at = m['t']
        # the drawing has to follow a tipped HIVE
        flip = up in geom.ENDS and up != self.plan['pose'].up.get(cell[0])
        self.flip_since = (self.flip_since or m['t']) if flip else None
        if up in geom.ENDS and up != cell[1] and self.plan.get('inside', 0) >= 4 and self.rec is None:
            self.tipping = True  # seen here, whatever sentence is on: a quick person tips it only once
        self.moved_since = (self.moved_since or m['t']) if m.get('moved', 0) > worker.MOVED else None

    def finished(self, name, now):
        if name == 'light':
            self.luma0 = self.luma
            self.lit, self.shone_since, self.glare = now, None, self.plan.get('glare')
            self.check(self.plan['light'])
        elif name == 'anew':
            bad = [b.id for b in self.plan['bursts'] if b.why.startswith(worker.WRONG_PLACE)]
            self.word = 'Your shots are measured again' + (f'. Stop {", ".join(map(str, bad))} could not be: not counted' if bad else '')
        elif name == 'pose':
            self.tried = now
            self.lost_since = self.moved_since = self.flip_since = None
            pose, cell = self.plan.get('pose'), self.plan.get('cell')
            if self.emptying() and pose is not None and pose.ok and pose.up.get(cell[0]) in geom.ENDS and pose.up[cell[0]] != cell[1]:
                self.tipping = True  # the search saw it tipped, also where a single live picture can't tell
            self.lens(self.plan.get('cal'))
            self.check(self.plan['place'])
        elif name == 'burst':
            b = self.plan['bursts'][-1] if self.plan['bursts'] else None
            if b is None or b.id != self.burst:
                self.broken.append(('I could not work it out', str(self.plan.get('error') or '')))
                self.word = f"I could not work that burst out ({self.plan.get('error') or 'no result'}). Same spot again"
            else:
                bad = next((c for c in self.plan.get('last', []) if c.state == trust.RED and c.say == b.why), None)
                self.broken = [] if b.used else [*self.broken, (b.why, bad.cure if bad else '')]
                self.word = 'Last: ' + words(b, self.plan.get('opening')) if b.used else f'{b.why} {bad.cure if bad else "Same spot again."}'
                wide = next((c for c in self.plan.get('last', []) if c.name == 'spread'), None)
                if b.used and sum(q.used for q in self.plan['bursts']) == 1:
                    self.word += '. ' + trust.proof(b)
                if b.used and wide:
                    self.word += '. ' + wide.say
            for c in self.plan.get('last', []):
                self.check(c)
            self.say(f'burst {self.burst}: {self.word}')
            self.weighed = not hasattr(self.source, 'settle')
        self.session.table({'table': self.plan.get('table'), 'verdict': self.plan.get('verdict'), 'describe': self.plan.get('describe'), 'saved': bool(self.saved)})

    def lens(self, cal):
        """what this webcam's focal length has been in all accepted places"""
        pose, zoomed = self.plan.get('pose'), self.plan.get('zoomed')
        if zoomed is not None:  # the still picture itself says it, far sharper than two poses can
            self.odd, self.zoom = self.odd + 1 if zoomed else 0, zoomed
        elif self.cal is not None and self.cal.f_sd < .02 * self.cal.f and pose is not None and pose.support > 0:
            # two good poses easily differ by 4 %: one place alone knows it to 2 or 3
            own = pose.cov[6, 6] if pose.cov is not None else 0.0
            off = abs(math.log(pose.cal.f / self.cal.f))
            self.odd = self.odd + 1 if off > max(.03, 2.5 * math.sqrt(own + (self.cal.f_sd / self.cal.f) ** 2)) else 0
            # red only when a second look, from nothing, says the same
            self.zoom = off if self.odd > 1 else 0.0
        if cal is None or self.odd:
            return
        self.cal = cal
        if self.cal_file:
            write_whole(self.cal_file, json.dumps(plain(cal)).encode())

    # ---- the robot

    def read_robot(self, now):
        for kind, t, line in self.robot.records():
            self.session.add(kind, {'t': t, 'line': line.decode('ascii', 'replace').strip()})
        s = self.robot.state() or {}
        if s and s['session'] != self.robot_id:
            if self.robot_id is not None:
                self.say('the OpMode was started again')
                self.drop('The robot program was started again')
            self.robot_id = s['session']
            self.sent = None
        self.state = s
        a = (s.get('alliance') or '').lower()
        self.color = a if a in geom.COLORS else self.color
        for e in self.robot.events():
            if e['kind'] in ('burst_start', 'burst_end', 'session', 'lost', 'fault', 'table_saved', 'table_bad'):
                self.say(f"robot: {e['kind']} {({k: v for k, v in e.items() if k not in ('kind', 'session')})}")
            if e['kind'] == 'lost' and self.rec:
                self.drop('The cable came out')

    def record(self, now):
        """one burst from READY until the balls are down"""
        s, step, r = self.state, self.state.get('step'), self.rec
        if r is None:
            if step in ('READY', 'SHOOT') and s['burst'] == self.safe.wish.get('burst') and s['burst'] > self.burst:
                self.shut_by = ''
                self.rec = {'id': s['burst'], 'ready': now, 'states': [], 'end': None, 'next': self.plan.get('next'), 'spec': dict(self.safe.wish), 'shot': step == 'SHOOT'}
            return
        if not s:
            if now - self.robot.link()['age'] > 0 and r['shot']:
                self.drop('The cable came out')
            return
        if s['burst'] != r['id'] or not r['shot'] and step not in ('READY', 'SHOOT'):
            self.rec = None
            return
        if step == 'SHOOT':
            if not r['shot']:
                self.word = ''
            r['shot'] = True
            r['states'].append(s)
            n = s.get('contacts', 0)
            if n != r.get('contacts'):
                r['first'], r['contacts'], r['contact_at'] = r.get('first', n), n, now
            # the wheel felt 4 or more and then nothing: empty. It can feel too many, so this only ends a burst, it counts nothing
            r['empty'] = n - r['first'] >= LOADED and now - r['contact_at'] > QUIET_S
        elif r['shot'] and r['end'] is None:
            r['end'], r['why'] = now, s['end']
            # a HIVE that tips under the balls shuts the robot, but what flew before it is good: the worker looks when it began
            tipped = 'see the HIVE' in s['end'] and self.safe.pose_at - self.safe.up_at > 0.1 and now - self.safe.pose_at < POSE_S
            if s['end'] not in GOOD_END and not tipped:
                # the robot only knows that nobody looked
                own = '' if 'see the HIVE' not in s['end'] else 'The laptop moved while the balls flew' if not self.live.get('ok') and str(self.live.get('why')).startswith('the laptop moved') \
                    else 'The laptop was too slow for a moment, close other programs' if self.shut_by in ('the program is stuck', 'no fresh pictures') else ''
                self.drop(own or s['end'][:1].upper() + s['end'][1:])
                return
        if r['end'] is not None and now - r['end'] > AFTER_S:
            self.take(now)

    def drop(self, why):
        """a broken burst is never looked at and never counted"""
        if self.rec and self.rec['shot']:
            self.broken.append((why, 'Put the laptop on something that stands still, nobody leans on the table or the HIVE.' if 'moved' in why else 'That is what to look at first.'))
            self.burst = self.rec['id']
            self.word = f'{why}. That burst doesn\'t count: same spot again'
            self.say(f"burst {self.rec['id']} thrown away: {why}")
            self.owed = self.rec['id']
            self.spoilt = self.last(10.0)  # not judged, but whoever looks for the reason at home needs them
        self.rec = None

    def take(self, now):
        r, self.rec = self.rec, None
        self.burst = r['id']
        spans = [(a, b) for a, b, _ in self.robot.spans(r['id']) if math.isfinite(a)]
        if not spans or not r['states']:
            self.word = 'No ball left the robot. Load 4, hold the trigger until it is empty'
            self.say(f"burst {r['id']}: the blocker never opened")
            return
        t0, t1 = min(a for a, _ in spans), max(b if math.isfinite(b) else r['end'] for _, b in spans)
        s, plan = r['states'][0], r['next']
        frames = [f for f in self.last() if t0 - BEFORE_S <= f.t <= t1 + AFTER_S]
        color, end = self.plan['cell']
        aim = geom.aim_point(self.plan['opening'])
        turret = [s['tx_in'], s['ty_in'], worker.EXIT_Z]
        wheel = [q['wheel'] for q in r['states'] if t0 <= self.robot.laptop(q['t']) <= t1] or [q['wheel'] for q in r['states']]
        self.job('burst', frames, id=r['id'], role=plan['role'], station=plan['dist'], factor=plan['factor'], side=plan['side'], color=color, end=end, loaded=LOADED,
                 turret=turret, aim_deg=math.degrees(math.atan2(aim[1] - turret[1], aim[0] - turret[0])), dist=float(math.hypot(aim[0] - turret[0], aim[1] - turret[1])), phi=s['phi'] if s['phi'] == s['phi'] else 0.0,
                 target=float(s['target']), wheel=[float(w) for w in wheel], open_s=[t0, t1], why=r['why'], battery=s['battery'], robot=self.robot_id, quick=self.device.startswith('cpu'))

    # ---- buttons

    def count(self):
        return len(self.plan.get('bursts', []))

    def pressed(self, now, name, more):
        self.say(f'button: {name} {more or ""}')
        if name == 'go':
            self.safe.clear()
        elif name == 'again':
            if self.phase == 'camera' and self.zoom and not self.pending and self.color and len(self.last(n=POSE_FRAMES)) >= POSE_FRAMES:
                # the setting can't be found: the picture is taken as it is now, its lens is measured anew
                self.zoom, self.odd, self.cal = 0.0, 0, None
                self.look(fresh=True, base=True)
                return
            self.tried, self.broken = -math.inf, []
            if self.phase == 'camera':
                self.settled = not hasattr(self.source, 'settle')  # set anew as soon as pictures come
            self.waived = {(c.name, self.count()) for c in self.plan.get('checks', []) if c.state == trust.RED and c.name in WAIVE} | {('start', self.burst)}
            if self.phase == 'light' and not self.pending:
                self.settled = not hasattr(self.source, 'settle')
                self.dim()
        elif name == 'looked' and not self.pending and not self.rec and self.plan.get('bursts'):
            self.job('looked', burst=self.plan['bursts'][-1].id)
        elif name in ('fits', 'doesnt') and self.plan.get('pose') is not None and not self.pending:
            self.job('yes', yes=name == 'fits')
        elif name == 'clicking':
            self.tried = now + 60
        elif name == 'corners':
            xy = [[float(x), float(y)] for x, y in more['xy']]
            # the feet of the legs come after the four corners, in one list
            self.clicks = self.four + xy if more.get('feet') and self.four else xy
            # the page shows the old four once more after the first doubt; the feet come with the same four
            self.fix = bool(more.get('feet') and self.four) or self.plan.get('refused', 0) % 3 == 1
            self.four = self.clicks[:4]
            self.waived = self.waived | {('start', self.burst)}
        elif name == 'tap' and not self.pending:
            self.job('tap', burst=int(more['burst']), ball=int(more['ball']), outcome=more['outcome'] if more['outcome'] in ('in', 'out', 'bounced', 'not a ball') else None)
        elif name == 'undo' and not self.pending and self.plan.get('bursts'):
            self.job('undo', burst=self.plan['bursts'][-1].id)
            self.word = 'The last stop is gone'
        elif name == 'emptied' and not self.pending:
            self.job('tip', burst=self.burst)
            self.tipping, self.emptied_at = False, now
        elif name == 'back' and not self.pending and self.plan.get('sure') and len(self.last(n=POSE_FRAMES)) >= POSE_FRAMES:
            self.emptied_at = None
            self.job('back', self.last(n=POSE_FRAMES), color=self.color)
        elif name == 'pictures':
            here = str(self.session.dir)
            for p in pictures(self.session.dir.parent):
                if not str(p).startswith(here):
                    p.unlink(missing_ok=True)
        elif name in ('explain', 'install'):
            from . import extra
            extra.start(self, name)
        elif name == 'over':
            self.session.end('started over')
            self.stop.set()
            self.work['next'] = 'over'
        elif name == 'quit':
            self.stop.set()

    # ---- what now. Returns why the robot may not shoot, '' = it may

    def lights(self, now):
        with self.lock:
            fps = len(self.fresh) / 2 if now - self.began > 2.5 and self.fresh and self.fresh[-1] - self.fresh[0] > 1.5 else math.nan
        age = now - max(self.last_frame, self.began)
        s = self.state
        link = self.robot.link()
        cam = trust.camera(fps, age, self.zoom, self.notes)
        if 'CAMERA_OFF' in str(getattr(self.source, 'info', {}).get('why')):
            cam = Check('camera', trust.RED, say='The camera is switched off on purpose.', cure='Shot Cam is still being built. Nothing is broken, there is nothing to look for: the lock goes when it is finished.')
        elif hasattr(self.source, 'health') and not self.zoom:
            own = trust.worst(self.source.health())
            if own is not None and own.state in (trust.YELLOW, trust.RED):
                cam = Check('camera', own.state, own.value, own.limit, own.say + '.', own.cure + '.')
        return [cam, self.plan.get('place') or trust.place(None), self.plan.get('light') or trust.light(None),
                trust.robot(s or None, link['age'] if s else math.inf, link['say'] and link['say'] + '.'), trust.battery(s or None)]

    def show(self, phase, big, small='', *buttons):
        self.draft = phase, big, small, list(buttons)

    # what the page and the Driver Hub say: changed at once, never half
    phase, big, small, buttons = (property(lambda self, i=i: self.face[i]) for i in range(4))

    def decide(self, now):
        cam, place, light, rob, bat = self.checks = self.lights(now)
        wish = {'burst': 0, 'balls': LOADED, 'side': '', 'l1': '', 'l2': ''}
        shut = self.next_step(now, cam, place, light, rob, bat, wish)
        spot = self.plan.get('spot')
        if place.state == trust.GREEN and spot:
            self.checks[1] = Check('place', max(spot.state, 0) if spot.state != trust.UNKNOWN else 0, spot.value, spot.limit, spot.say if spot.state == trust.YELLOW else f'{place.say}. {spot.say}', spot.cure)
        wish['l1'], wish['l2'] = self.draft[1], self.hub or self.draft[2] or self.word
        if self.rec and not shut:
            # nothing may change under a burst
            wish = {**self.rec['spec'], 'l1': wish['l1'], 'l2': wish['l2']}
            if self.rec.get('empty'):
                wish['burst'] = 0
        self.safe.wish = {**wish, **self.table_wish()}
        if self.safe.why:
            self.show('stopped', 'STOPPED', self.safe.why + '. Nothing can shoot now.', 'go')
        self.face = self.draft
        return shut

    def next_step(self, now, cam, place, light, rob, bat, wish):
        if self.saved or self.failed:
            return self.over()
        if self.space < MIN_FREE:
            self.show('disk', 'The disk is nearly full', 'Free 3 GB, or press Delete old pictures.', 'pictures')
            return 'the disk is full'
        if not self.plan or not self.brain.ready:
            if self.brain.restarts > 2:
                self.show('camera', 'The ball finder keeps stopping', 'Close other programs, then Start over. If it stays: restart the laptop. ' + trust.BY_HAND, 'over')
            else:
                self.show('start', 'Getting ready', 'The ball finder is starting. The first time takes a minute.')
            return 'getting ready'
        if self.odd and self.color and self.rec is None and not self.pending and now - self.tried > RETRY_S and len(self.last(n=POSE_FRAMES)) >= POSE_FRAMES:
            self.job('pose', self.last(n=POSE_FRAMES), color=self.color, fresh=True, lens=True)  # also while it is red: that is how it gets green again
        if cam.state in (trust.RED, trust.UNKNOWN):
            off = 'on purpose' in cam.say or cam.state == trust.UNKNOWN
            self.show('camera', cam.say, cam.cure if off or self.zoom else f'{cam.cure} {trust.BY_HAND}', *([] if off else ['again'] if self.zoom else ['again', 'over']))
            return cam.say
        if not self.settled and not self.rec and not self.pending:
            self.set_camera(now)
        if self.settling:
            if now - self.settling_at > 1.5:  # a mere look isn't worth a sentence
                self.show('light', 'Setting the camera for this light', 'About 10 seconds. Keep the laptop still.')
            return 'the camera is being set'
        if self.relit and not self.pending:
            # other colors: the pose's own picture, then the light. The old pose is where it starts from
            self.luma0 = math.nan
            self.dim()
            if self.plan.get('pose') is not None and self.plan['pose'].ok:
                v = self.last(n=POSE_FRAMES)
                if len(v) < POSE_FRAMES or v[0].t < self.set_at:
                    return 'the camera was just set'
                self.look(relit=True)
            self.relit = False
            return 'the camera was just set'
        if self.owed and not self.pending:
            self.job('lost', self.spoilt or None, id=self.owed, loaded=LOADED)
            self.owed = self.spoilt = None
            return 'one moment'
        if self.pending:
            k, name, since = self.pending
            big, small = {'pose': ('Looking for the HIVE', 'Keep the laptop still.'), 'light': ('Testing the light' + (f': {100 * self.part:.0f} %' if self.part else ''), 'I paint 40 balls into the picture and look for them. That takes ' + ('a minute or two without a graphics card.' if self.device.startswith('cpu') else 'up to a minute.') + ' Keep the laptop still.'),
                          'burst': ("DON'T MOVE. Scoring", 'I follow each ball.'), 'anew': (f'Measuring your shots again: {100 * self.part:.0f} %', 'With the new place of the HIVE. Nothing is lost.')}.get(name, ('One moment', ''))
            if self.emptied_at is not None and name in ('pose', 'tip'):
                self.empty_words(now)
            elif name in ('pose', 'tip') and self.emptying():
                self.show('tip', self.emptying(), self.word, 'emptied')
            else:
                self.show('judge' if name in ('burst', 'anew') else name, big, small)
            return big
        if not self.color:
            # a HIVE looks the same from both sides of the field: which one is ours only the robot knows
            self.show('robot', rob.say, rob.cure)
            return "I don't know the alliance"
        if self.plan.get('cell') and self.plan['cell'][0] != self.color:
            self.drop('The alliance was changed')
            self.clicks, self.four = None, []
            self.show('place', f'You are {self.color.upper()} now. Looking for that HIVE', 'Keep the laptop still.')
            if len(self.last(n=POSE_FRAMES)) >= POSE_FRAMES:
                self.look(fresh=True)
            return 'the alliance was changed'
        if self.clicks and not self.rec and len(self.last(n=POSE_FRAMES)) >= POSE_FRAMES:
            self.look(clicks=self.clicks, fix=self.fix)
            self.clicks = None
            return 'looking'
        if self.plan.get('sure') and not self.rec and self.hidden_tip(now, place):
            return 'the HIVE is being emptied'
        if place.state == trust.UNKNOWN and self.plan.get('pose') is not None and not self.plan.get('by_clicks'):
            return self.ask_clicks()
        if place.state == trust.UNKNOWN and self.plan.get('pose') is not None:
            self.show('confirm', 'Does the drawing sit on the HIVE?', 'Its feet are hidden, so I need your eyes once.', 'fits', 'doesnt')
            return 'the drawing is not confirmed'
        if place.state != trust.GREEN:
            waited = now - self.tried > RETRY_S
            if waited and place.state != trust.RED or waited and self.plan.get('yes') is None:
                if len(self.last(n=POSE_FRAMES)) >= POSE_FRAMES:
                    self.look()
            self.show('place', place.say, place.cure, 'corners')
            return place.say
        if self.flip_since and self.rec is None:
            if self.live.get('t', now) - self.flip_since > .7:
                self.look()
            self.show('tip', self.emptying() or 'The HIVE tipped. Looking at it again', self.word)
            return 'the HIVE tipped'
        if self.moved_since and self.live.get('t', now) - self.moved_since > 1 and self.rec is None \
                or self.lost_since and self.live.get('t', now) - self.lost_since > 2 and self.rec is None and not self.plan.get('by_eye'):
            self.drop('The laptop or the HIVE moved')
            self.look()
            if self.emptying():
                self.show('tip', self.emptying(), self.word, 'emptied')
                return 'the HIVE is being emptied'
            self.show('place', 'Something moved. Looking for the HIVE again', 'Keep the laptop still.')
            return 'something moved'
        if self.plan.get('by_eye') and self.lost_since and self.live.get('t', now) - self.lost_since > (2 if self.plan.get('inside', 0) < 4 else 15) and self.rec is None:
            # nothing to solve it from again but a person's clicks: first wait for the same picture to come back
            c = trust.place(worker.changed(self.plan['pose'], ok=False, why=self.live.get('why') or 'the HIVE is hidden'))
            self.show('place', c.say, c.cure, 'corners')
            return c.say
        if not self.plan.get('sure') and not self.rec:
            return self.ask_clicks()
        if self.plan.get('stale') and not self.rec:
            self.job('anew', ids=self.plan['stale'])
            return 'measuring again'
        cell = self.plan.get('cell')
        if not self.weighed and self.plan.get('box') and not self.rec and self.plan['pose'].up.get(cell[0]) == cell[1]:
            self.set_camera(now)
            return 'the camera is being set'
        if light.state == trust.UNKNOWN and cell and self.plan['pose'].up.get(cell[0]) != cell[1]:
            self.show('tip', 'TIP THE HIVE BACK', 'The CELL we shoot at has to be up.')
            return 'the HIVE is tipped'
        if light.state == trust.UNKNOWN:
            v = [f for f in self.last(LIGHT_S) if f.t > self.set_at]
            self.show('light', 'Testing the light', 'Keep the laptop still.')
            if v and v[-1].t - v[0].t > LIGHT_S * .9:
                open_s = getattr(self.source, 'info', {}).get('exposure_s')
                self.job('light', v, **({'exposure': float(open_s[0])} if open_s else {}))
            return 'the light is not tested'
        if light.state == trust.RED and 'light' not in self.waived:
            self.show('light', light.say, light.cure, 'again')
            return light.say
        if self.darker(now):
            return 'the light changed'
        if self.shone_since and self.live.get('t', now) - self.shone_since > GLARE_S and now - self.lit > GLARE_REST and self.rec is None:
            self.shone_since = None
            self.dim()
            self.show('light', 'The glare moved. Testing the light again', 'Keep the laptop still.')
            return 'the glare moved'
        return self.shooting(now, rob, bat, wish)

    def ask_clicks(self):
        """a pose that looks good can still sit on red seats behind the HIVE (practice 22). Each new place gets a person's four points"""
        p = self.plan
        why = "So I'm sure where I am. Once per HIVE, with a tape: the CELL's opening is 20 in wide between the inner edges of its colored sides." if not p.get('again') else "The laptop moved. Once more, so I'm sure where I am."
        if p.get('doubt'):
            c = trust.place(worker.changed(p['pose'], ok=False, why=p['doubt']))
            why = f"That didn't fit. {c.say} {c.cure}" + (' Click all four anew, without looking at the old ones.' if p['refused'] % 3 == 2 else '') + (' ' + trust.BY_HAND if p['refused'] >= 3 else '')
        self.show('place', f"Click the 4 lower corners of the {self.color.upper()} HIVE's upper CELL", why, 'corners')
        return 'the place is not sure yet'

    def look(self, **more):
        self.job('pose', self.last(n=POSE_FRAMES), color=self.color, cal=self.cal, **more)

    def settle(self):
        """its own thread: the camera takes seconds for each step, or 1 s to see that nothing changed"""
        why = ''
        try:
            p, more = self.plan, {}
            if p.get('box'):
                more['box'] = p['box']
                if 'zone' in inspect.signature(self.source.settle).parameters:
                    from . import cam
                    more.update(zone=cam.zone(p['pose'], *p['cell']), plates=cam.plates(p['pose']))
            got = self.source.settle(**more)
            why = ((got or {}).get('metered') or {}).get('why')
            self.say(f'camera: {got}')
        except Exception:
            self.say('camera: ' + traceback.format_exc())
        if why != 'kept':
            self.set_at, self.relit = self.clock(), True
        self.settling = False

    def dim(self):
        self.unlit = True
        self.plan = {**self.plan, 'light': trust.light(None)}

    def set_camera(self, now):
        self.settled = self.settling = True
        self.weighed = bool(self.plan.get('box')) or self.weighed
        self.settling_at = now
        threading.Thread(target=self.settle, daemon=True).start()

    def darker(self, now):
        """a switched lamp: the light is tested again"""
        if self.rec or not self.luma0 == self.luma0 or abs(self.luma / max(self.luma0, 1) - 1) <= LUMA:
            self.dark_since = None
            return False
        self.dark_since = self.dark_since or now
        if now - self.dark_since > 2:
            self.dark_since, self.luma0 = None, math.nan
            self.dim()
            self.settled = not hasattr(self.source, 'settle')
            self.show('light', 'The light changed. Testing it again', 'Keep the laptop still.')
            return True
        return False

    def shooting(self, now, rob, bat, wish):
        verdict = self.plan.get('verdict')
        if 'MAIN' in (self.state.get('fault') or ''):
            self.show('robot', 'Drive into the GARDEN corner, press MAIN', "The robot isn't sure where it is.")
            return ''
        if rob.state in (trust.RED, trust.UNKNOWN):
            self.show('robot', rob.say, rob.cure)
            return '' if self.state.get('fault') else 'no robot'
        if self.anew and not self.rec:
            self.anew = False
            self.job('anew')
            return 'measuring again'
        passed = verdict is not None and verdict.state == trust.GREEN
        # a waived doubt may go on shooting, it may not become a table
        red = next((c for c in self.plan.get('checks', []) if c.state == trust.RED and (passed and c.name != 'seeing' or (c.name, self.count()) not in self.waived)), None)
        if red and not self.rec:
            if red.name in ('labels', 'ruler') and red.name not in self.asked:
                self.asked.add(red.name)
                self.anew = True
                if red.name == 'ruler':
                    self.cal, self.zoom, self.odd = None, 0.0, 0  # the lens may be what is wrong
                self.look(fresh=True, **({'base': True} if red.name == 'ruler' else {}))
                return 'looking again'
            self.show('check', red.say, red.cure, *(['again'] if red.name in WAIVE and not passed else ['looked'] if red.name == 'belts' and not passed and not self.plan.get('looked') else []), 'over')
            return red.say
        if len(self.broken) >= BROKEN and not self.rec and not passed:
            what, cure = self.broken[-1]
            self.show('check', f"{len(self.broken)} bursts in a row don't count", f'The last one: {what.rstrip(".")}. {cure} {trust.BY_HAND}', 'again', 'over')
            return 'bursts in a row do not count'
        off = next((c for c in self.plan.get('last', []) if c.name == 'first' and c.say == trust.STARTS and c.cure.startswith('Again')), None)
        if off and not self.rec and ('start', self.burst) not in self.waived:
            self.show('check', off.say, off.cure, 'corners', 'again', 'over')
            return off.say
        if passed:
            return self.save()
        if verdict is not None and verdict.state == trust.RED:
            self.failed = verdict
            self.session.end('failed: ' + verdict.say)
            return self.over()
        self.low_since = (self.low_since or now) if bat.state == trust.RED else None
        if self.low_since and now - self.low_since > 3 and not self.rec:
            # not at every dip while the wheel spins up. The robot refuses under 10.5 V by itself
            self.show('battery', 'Put in a charged battery', bat.say)
            return ''
        if self.tip(now):
            return 'the CELL has to be emptied'
        after = self.plan.get('next')
        if not after:
            self.show('check', "I don't know what to shoot next.", 'Press Start over. This session stays on the disk.', 'over')
            return 'no next stop'
        self.wish_for(after, wish)
        self.shoot_words(rob, bat, after)
        return ''

    def hung(self, cell):
        """which end is up, for the story of the tip only. None = nobody can say"""
        swing = self.live.get('swing')
        if swing in geom.ENDS:
            return swing
        return self.live.get('up', {}).get(cell[0]) if self.live.get('ok') and cell else None

    def swung(self, cell):
        """seen at the other end, then back: emptied. -> True when the job is on its way"""
        up = self.hung(cell)
        if up in geom.ENDS and up != cell[1] or self.plan.get('by_eye') and self.lost_since and self.live['t'] - self.lost_since > .5:
            self.tipping = True
        elif up == cell[1] and self.tipping:
            self.tipping = False
            self.job('tip', burst=self.burst)
            return True
        return False

    def emptying(self):
        """one story for the whole tip, however often the HIVE is looked at meanwhile. '' = nothing to empty"""
        cell = self.plan.get('cell')
        if self.rec or not cell or self.plan.get('inside', 0) < 4 or self.plan.get('pose') is None:
            return ''
        if self.pending and self.pending[1] == 'tip':
            return 'Good. Looking at the HIVE'
        if not self.tipping:
            return "TIP THE HIVE to empty it, tip it back, press: It's empty"
        return 'Good. Looking at the HIVE' if self.hung(cell) == cell[1] else 'Now tip it back'

    def hidden_tip(self, now, place):
        """in some rooms nobody can tell a tipped HIVE from people in front of it. Then the person's word has to do, never an endless sentence"""
        cell, seen = self.plan.get('cell'), self.live.get('ok') and place.state == trust.GREEN
        if self.emptied_at is not None and seen and cell and self.live.get('up', {}).get(cell[0]) in geom.ENDS:
            self.emptied_at = None
        lost = self.lost_since and self.live.get('t', now) - self.lost_since > 2 and self.emptied_at is not None
        if (place.state != trust.GREEN or lost) and now - self.tried > RETRY_S and len(self.last(n=POSE_FRAMES)) >= POSE_FRAMES and (self.emptied_at is not None or self.emptying()):
            self.look()
        if self.emptied_at is not None:
            self.empty_words(now)
            return True
        if place.state != trust.GREEN and self.emptying():
            if not self.pending:
                self.swung(cell)
            self.show('tip', self.emptying(), self.word, 'emptied')
            return True
        return False

    def empty_words(self, now):
        if now - self.emptied_at > BACK_S:
            self.show('tip', 'Is the HIVE back in its place and still?', 'I can not tell from the picture. Look at it, then answer.', 'back')
        else:
            self.show('tip', 'Good. Looking at the HIVE', 'Keep it still.')

    def tip(self, now):
        """4 loaded and 4 inside: the 8th tips the HIVE"""
        cell = self.plan.get('cell')
        up = self.hung(cell)
        full = self.plan.get('inside', 0) >= 4
        if self.rec or not cell or not full and not (up in geom.ENDS and up != cell[1]):
            self.tipping = False
            return False
        if not full:
            self.show('tip', 'TIP THE HIVE BACK', 'The CELL we shoot at has to be up.')
            return True
        self.swung(cell)
        self.show('tip', self.emptying() or 'One moment', self.word, 'emptied')
        return True

    def wish_for(self, after, wish):
        s = self.state
        wish.update(burst=max(self.burst, int(s.get('spent') or 0)) + 1, dist=after['dist'], side=self.side(after))
        old, d = self.safe.wish, s.get('dist', math.nan)
        near = takes(d, after['dist'])
        same = old.get('burst') == wish['burst'] and old.get('speed')
        # the robot refuses a speed over 12 % off its table where it really stands: near the HIVE that is 2 in
        frozen = same and (s.get('step') in ('READY', 'SHOOT', 'SETTLE') or s.get('step') == 'AIM' and abs(d - self.sped_at) < .3)
        self.closer = ''
        if frozen:
            wish['speed'] = old['speed']
            return
        self.sped_at = at = d if near else after['dist']
        if self.sent is None:
            self.held = self.held or tune.current_table()
        held = (self.sent['d'], self.sent['v']) if self.sent else self.held
        speed, self.closer = tune.ask_speed(lambda x: float(np.interp(x, np.arange(30, 75.01, .5), self.plan['curve']) * after['factor']), held, after['dist'], at, after['role'], s.get('top') or None)
        # nothing it would take from here: wheel off, and the way to go on both screens
        wish['speed'] = round(speed) if speed is not None else 0

    def side(self, after):
        q = worker.stand(self.plan['opening'], after, self.plan['pose'].camera)
        return q[0] if q else ''

    def shoot_words(self, rob, bat, after):
        s, step = self.state, self.state.get('step')
        d, n = s.get('dist', math.nan), after['dist']
        now = self.clock()
        what = held_up(s, self.safe.wish, self.safe.said if self.safe.said != self.safe.shut else '')
        self.waits = (what and what[0], self.waits[1] if what and what[0] == self.waits[0] else now)
        if what and not self.closer and now - self.waits[1] > WAIT_S:
            self.show('robot', *what)
            return
        warn = bat.say + ' ' + bat.cure if bat.state in (trust.RED, trust.YELLOW) else self.word
        if rob.state == trust.YELLOW:
            self.show('robot', rob.cure, rob.say)
        elif step == 'READY':
            self.show('ready', 'HOLD THE RIGHT TRIGGER until it is empty', 'Nobody in front of the robot.')
        elif step == 'SHOOT':
            self.show('shoot', 'SHOOTING. Let go = stop', '')
        elif step == 'SETTLE':
            self.show('settle', "DON'T MOVE. Watching", '')
        elif step == 'AIM' and not self.closer:
            self.show('aim', s['line'], warn)
        elif not d == d:
            self.show('drive', 'Drive into the GARDEN corner, press MAIN', "The robot doesn't know where it is.")
        elif takes(d, n, .3) and self.closer:
            self.show('drive', self.closer, f'I want {n:.0f} in. {warn}')
        elif takes(d, n, .3) and not s.get('still'):
            self.show('drive', f'STAY HERE. LOAD {LOADED}', warn)
        elif takes(d, n, .3):
            self.show('drive', f'LOAD {LOADED}, then wait', warn)
        else:
            check = 'CHECK: ' if after['role'] == 'check' else ''
            where = {'left': ', on the RED wall side', 'right': ', on the BLUE wall side'}.get(self.side(after), '')
            self.show('drive', f'{check}DRIVE TO {n:.0f} in. LOAD {LOADED}', f'Now {d:.0f} in: {abs(d - n):.0f} {"closer" if d > n else "farther"}{where}. {warn}')

    # ---- the table

    def table_wish(self):
        """every new table goes to the robot: its speeds are held against it"""
        t = self.plan.get('table')
        if t is None or not self.state:
            return {}
        key = (np.round(t.v, 1).tolist(), bool(self.sent and self.sent['ok']))
        if self.sent is None or self.sent['v'] != key[0]:
            self.table_id += 1
            self.sent = {'id': self.table_id, 'v': key[0], 'd': np.round(t.d, 1).tolist(), 'ok': 0, 'echo_ok': 0, 'tries': 0}
        w = {'table_id': self.sent['id'], 'd': self.sent['d'], 's': self.sent['v'], 'ok': self.sent['ok'], 'echo_ok': self.sent['echo_ok']}
        if self.sent['ok']:
            e = self.plan.get('describe') or {}
            w.update({k: e[k] for k in ('angle', 'gain', 'shots', 'verify_in', 'verify_balls') if e.get(k) is not None})
        return w

    def save(self):
        """PASS: the robot repeats the table, we compare, it saves"""
        s = self.state
        self.show('save', 'CHECK PASSED. Saving the table', 'Leave the cable in.')
        if self.sent is None:
            return 'saving'
        self.sent['ok'] = 1
        if s.get('table_saved') == self.sent['id']:
            self.saved = self.plan['table']
            self.session.table({'table': self.saved, 'verdict': self.plan['verdict'], 'describe': self.plan['describe'], 'saved': True, 'unsure': self.plan.get('unsure'), 'corner_off': self.plan.get('corner_off')})
            self.session.end('saved')
            return self.over()
        if s.get('table_bad'):
            self.failed = Check('table', trust.RED, say=f"The robot refused the table: {s['table_bad']}", cure='The old table stays.')
            self.session.end(self.failed.say)
            return self.over()
        if s.get('echo_id') == self.sent['id'] and s.get('echo') and not self.sent['echo_ok']:
            c = trust.echo(speeds(self.plan['table'], ECHO_D), s['echo'])
            self.check(c)
            if c.state == trust.GREEN:
                self.sent['echo_ok'] = self.sent['id']
            elif self.sent['tries'] < 3:
                self.table_id += 1
                self.sent.update(id=self.table_id, tries=self.sent['tries'] + 1)
            else:
                self.failed = c
                self.session.end(c.say)
        return 'saving'

    def over(self):
        if self.saved:
            if self.plan.get('unsure'):
                self.hub = trust.UNSURE_HUB
                self.show('done', 'SAVED, BUT TEST IT FIRST', f'{trust.UNSURE} Good? Press STOP on the Driver Hub, then Put it into matches.', 'install', 'over')
                return 'finished'
            self.show('done', 'DONE. The table is on the robot', 'Matches still use the old table. Press STOP on the Driver Hub, then Put it into matches.', 'install', 'over')
        else:
            self.show('failed', 'The old table stays', f'{self.failed.say} {self.failed.cure} {trust.BY_HAND}', 'explain', 'over')
        return 'finished'


def unproven(folder):
    """what the last saved table still owes, said until the first burst of a new session"""
    for d in sorted((q for q in folder.parent.iterdir() if q.is_dir() and q.name < folder.name), key=lambda q: q.name, reverse=True):
        try:
            t = json.loads((d / 'table.json').read_text())
        except (OSError, ValueError):
            continue
        if t.get('saved'):
            return 'About the last table: ' + trust.UNSURE if t.get('unsure') else ''
    return ''


def timed(frames):
    """-> (device | arrival, by majority; the frames). Without the camera's own times the whole row of arrivals gives better ones than each alone"""
    if 2 * sum(f.stamp == 'device' for f in frames) > len(frames):
        return 'device', frames
    from .cam import restamp
    return 'arrival', [replace(f, t=float(t)) for f, t in zip(frames, restamp([f.t_arrive for f in frames]))]


def fresh_glare(old, new, box=None):
    """share of the box that glares now and didn't, a hand's width round the old spots forgiven"""
    if not box:
        return 0.0
    x0, y0, w, h = box
    grid = np.zeros((27, 48))
    for spots, pad, v in ((new, 0, 1.0), (old, 40, 0.0)):
        for a, b, c, d, how in spots:
            if v and how < .5:
                continue
            grid[max(0, int((b - pad) // 40)):max(0, math.ceil((d + pad) / 40)), max(0, int((a - pad) // 40)):max(0, math.ceil((c + pad) / 40))] = v
    part = grid[int(y0 // 40):math.ceil((y0 + h) / 40), int(x0 // 40):math.ceil((x0 + w) / 40)]
    return float(part.mean()) if part.size else 0.0


def words(b, opening=None):
    """3 IN, 1 SHORT"""
    n = {}
    for k in b.balls:
        w = 'NOT SURE' if k.grade == 'X' else verdict(k, opening)
        n[w] = n.get(w, 0) + 1
    if b.loaded > len(b.balls):
        n['NOT SEEN'] = b.loaded - len(b.balls)
    return ', '.join(f'{v} {w}' for w, v in sorted(n.items(), key=lambda q: ('IN', 'BOUNCED OUT', 'SHORT', 'LONG', 'WIDE', 'NOT SURE', 'NOT SEEN').index(q[0])))


def verdict(k, opening=None):
    """a ball in one word. In or out comes from what it did, short or long from where it crossed"""
    if k.outcome == 'in':
        return 'IN'
    if k.outcome == 'bounced':
        return 'BOUNCED OUT'
    if k.outcome == '?':
        return 'NOT SURE'
    top = 7.61 + (1 - min(1, abs(k.u) / 10)) * 6.4
    if k.h < 1.4:
        return 'SHORT'
    if k.h > top - 1.4 and abs(k.u) < 10:
        return 'LONG'
    return 'WIDE' if abs(k.u) > 7 else 'SHORT' if k.h < 7 else 'LONG'


class Threads:
    """camera, safety and brain of one App, each guarded: whatever breaks, STOP goes out first"""

    def __init__(self, app):
        self.app = app
        self.threads = [threading.Thread(target=self.guard, args=(f, n), name=n, daemon=True) for f, n in ((self.camera, 'camera'), (self.safety, 'safety'), (self.brain, 'brain'), (self.care, 'care'))]

    def start(self):
        for t in self.threads:
            t.start()

    def guard(self, f, name):
        broke = deque(maxlen=5)
        while not self.app.stop.is_set():
            try:
                f()
            except BaseException as e:
                self.app.safe.trip('The laptop has no memory left: close other programs' if isinstance(e, MemoryError) else f'Something broke ({name}): {type(e).__name__} {e}'[:110])
                self.app.say(f'{name}: ' + traceback.format_exc())
                broke.append(time.perf_counter())
                self.app.stop.wait(1 if len(broke) == 5 and broke[-1] - broke[0] < 10 else .05)

    def camera(self):
        while not self.app.stop.is_set():
            self.app.on_frame(self.app.source.read(0.2))

    def care(self):
        while not self.app.stop.wait(5):
            self.app.care()

    def safety(self):
        while not self.app.stop.is_set():
            self.app.pulse()
            self.app.stop.wait(0.08)

    def brain(self):
        while not self.app.stop.is_set():
            t = time.perf_counter()
            self.app.tick()
            self.app.stop.wait(0.03)
            if time.perf_counter() - t > .2:
                self.app.say(f'late: {1000 * (time.perf_counter() - t):.0f} ms for one round')

    def close(self, last=True):
        """last: the robot and the camera go too, not only this session"""
        self.app.stop.set()
        self.app.safe.shut = 'the program ends'
        for part in (self.app.robot, self.app.source, self.app.brain) if last else (self.app.brain,):
            try:
                part.close()
            except Exception:
                self.app.say(traceback.format_exc())
        for t in self.threads:
            t.join(2)
        self.app.session.close()
