"""The laptop's end of the robot link: DESIGN.md 8, lines in TeamCode .../Utility/ShotLink/SHOTLINK.md.
It reads the robot's states and repeats the wish 10 times a second. It can't drive, install or push anything, and never ends an adb server.

    r = Robot()
    s = r.state()                       {} = no robot right now. s['age'] s: up to 1, so look at it before believing a step
    r.want({'session': s['session'], 'eyes': 1, 'burst': 4, 'balls': 4, 'dist': 54, 'speed': 1455, 'l1': ..})   at least 5 times a second: see EYES_S
    r.stop() ... r.go()                 the red button
    r.link()['say']                     one sentence when something is wrong, else ''
    r.clock(), r.laptop(hub_s), r.events(), r.spans(burst), r.records()
"""
import ctypes
import json
import math
import os
import re
import select
import shutil
import socket
import subprocess
import sys
import threading
import uuid
from collections import deque
from pathlib import Path
from time import perf_counter

PORT = 31666
WIFI = '192.168.43.1'
ADB = ('127.0.0.1', 5037)
MAX_WANT = 4096
MAX_LINE = 16384
EVERY_S = 0.1
EYES_S = 0.3  # eyes 1 counts this long after the last want(): the caller hung = blind
WISH_S = 5.0  # no want() for so long: wheel off
FRESH_S = 1.0  # state() is {} after that
SILENT_S = 3.0  # then connect again
ANSWER_S = 1.5

NUMBERS = ('t tx rx_seq rx_t burst spent x y h vx vy om tx_in ty_in turret turret_err dist phi on still target wheel c1 c2 ct power contacts permit blocker open_t trigger pad_ms '
           'battery top pose_age pose_in loop_ms table_saved echo_id').split()
SURE = ('n', 't', 'tx', 'rx_seq', 'rx_t', 'burst', 'spent', 'permit', 'blocker', 'open_t')
TEXTS = ('session', 'alliance', 'step', 'end', 'fault', 'line', 'table_bad')
AFTER = ('SETTLE', 'JUDGE')


def parse_state(line):
    """a STATE line -> dict with every key, null = nan. {'busy': 1}: another laptop has the robot. None: not one"""
    try:
        s = json.loads(line)
    except (ValueError, RecursionError):
        return None
    if not isinstance(s, dict) or s.get('v') != 1:
        return None
    if s.get('busy') == 1:
        return s
    for k in ('n', *NUMBERS):
        v = s.get(k, '')
        if v is None and k not in SURE:
            s[k] = math.nan
        elif isinstance(v, bool) or not isinstance(v, (int, float)) or not math.isfinite(v):
            return None
    if not all(isinstance(s.get(k), str) for k in TEXTS) or not s['session'] or not re.fullmatch('[A-Z_]{1,20}', s['step']):
        return None
    e = s.get('echo')
    if not isinstance(e, list) or not all(type(v) in (int, float) and math.isfinite(v) for v in e):
        return None
    return s


class Clock:
    """hub time - laptop time. A WANT the robot has read says "not more than", a STATE "not less than": no delay can break the bound,
    only a drift over PPM. The estimate is the line through the middles, kept inside"""
    BIN, KEEP, PPM, EPS = 2.0, 60.0, 200e-6, 2e-6

    def __init__(self):
        self.clear()

    def clear(self):
        self.bins = deque()  # [bin, t of hi, hi, t of lo, lo]
        self.line = None

    def _bin(self, t):
        k = int(t // self.BIN)
        if not self.bins or k > self.bins[-1][0]:
            self.bins.append([k, t, math.inf, t, -math.inf])
            while self.bins[0][0] < k - self.KEEP / self.BIN:
                self.bins.popleft()
        self.line = None
        return self.bins[-1]

    def not_more(self, t, v):
        b = self._bin(t)
        if v < b[2]:
            b[1], b[2] = t, v

    def not_less(self, t, v):
        b = self._bin(t)
        if v > b[4]:
            b[3], b[4] = t, v

    def limits(self, t):
        lo, hi = -math.inf, math.inf
        for _, th, h, tl, l in self.bins:
            hi = min(hi, h + self.PPM * abs(t - th))
            lo = max(lo, l - self.PPM * abs(t - tl))
        return lo - self.EPS, hi + self.EPS

    def _fit(self):
        p = [((b[1] + b[3]) / 2, (b[2] + b[4]) / 2, 1 / (b[2] - b[4] + 5e-4) ** 2) for b in self.bins if math.isfinite(b[2] - b[4]) and b[2] >= b[4]]
        if not p:
            return None
        w = sum(q[2] for q in p)
        t0, v0 = sum(q[0] * q[2] for q in p) / w, sum(q[1] * q[2] for q in p) / w
        slope = 0.0
        if p[-1][0] - p[0][0] > 10:
            slope = sum(q[2] * (q[0] - t0) * (q[1] - v0) for q in p) / sum(q[2] * (q[0] - t0) ** 2 for q in p)
        return t0, v0, max(-self.PPM, min(self.PPM, slope))

    def at(self, t):
        """(offset s, bound s) at laptop time t; (nan, inf) before both directions were heard"""
        lo, hi = self.limits(t)
        if not math.isfinite(hi - lo):
            return math.nan, math.inf
        self.line = self.line or self._fit()
        v = (lo + hi) / 2
        if self.line:
            t0, v0, slope = self.line
            v = max(lo, min(hi, v0 + slope * (t - t0)))
        return v, max(hi - v, v - lo)

    def broken(self, t):
        lo, hi = self.limits(t)
        return lo > hi


class Track:
    """STATE lines and the times WANTs left -> newest state, clock, events. Pure: live, replay and simulation use the same one"""
    ODD = 5  # so many lines in a row that don't fit what came before: believe them

    def __init__(self):
        self.clock = Clock()
        self.state = {}
        self.got_at = -math.inf
        self.good = self.bad = self.lost = 0
        self._events = deque(maxlen=20000)
        self.bursts = {}  # (session, burst) -> {'start','end','why','open': [[hub, hub|None, sure], ...]}
        self._sent = {}
        self._rx = (0, 0.0)
        self._other = None
        self._odd = 0

    def sent(self, seq, t):
        self._sent[seq] = t
        self._sent.pop(seq - 600, None)

    def event(self, kind, hub=None, **more):
        self._events.append({'kind': kind, 'hub': hub, 'session': self.state.get('session', ''), **more})

    def got(self, s, t):
        """a parsed STATE that came at laptop time t. False: thrown away"""
        old = self.state
        if old and s['session'] != old['session']:
            # one garbled line must not look like a restart
            again = self._other == s['session']
            self._other = s['session']
            if not again:
                return False
            self._restart(old, s)
            old = {}
        elif old and not (s['tx'] > old['tx'] and s['t'] > old['t'] and s['n'] > old['n'] and s['tx'] - old['tx'] < t - self.got_at + 5):
            self._odd += 1
            if self._odd < self.ODD:
                return False
            self.clock.clear()
        self._other, self._odd = None, 0
        self._times(s, old, t)
        self.state, self.got_at = s, t
        self.good += 1
        if old:
            self.lost += max(0, int(s['n'] - old['n']) - 1)
            self._changes(old, s)
        else:
            self._begin(s)
        return True

    def _restart(self, old, s):
        if old['step'] == 'SHOOT':
            self._end(old, old['t'], 'the OpMode was started again', False)
        self.state = {}
        self.clock.clear()
        self._sent.clear()
        self._rx = (0, 0.0)

    def _times(self, s, old, t):
        # each number is used once a second line agrees with it
        if old and 0 <= old['tx'] - old['t'] and old['tx'] < s['tx']:
            self.clock.not_less(self.got_at, old['tx'] - self.got_at)
        rx = (s['rx_seq'], s['rx_t'])
        if rx == self._rx and rx[0] in self._sent and rx[1] <= s['tx']:
            at = self._sent.pop(rx[0])
            self.clock.not_more(at, rx[1] - at)
        self._rx = rx
        if self.clock.broken(t):
            self.clock.clear()

    def _burst(self, s):
        return self.bursts.setdefault((s['session'], s['burst']), {'start': None, 'end': None, 'why': '', 'open': []})

    def _begin(self, s):
        self.state = s
        self.event('session', s['t'], step=s['step'], burst=s['burst'])
        if s['step'] == 'SHOOT':
            self._start(s, False)
        if s['blocker']:
            self._open(s, True)

    def _start(self, s, sure):
        self._burst(s)['start'] = s['t']
        self.event('burst_start', s['t'], burst=s['burst'], sure=sure)

    def _end(self, s, hub, why, sure):
        b = self._burst(s)
        if b['open'] and b['open'][-1][1] is None:
            self._shut(s, hub, False)
        b['end'], b['why'] = hub, why
        self.event('burst_end', hub, burst=s['burst'], why=why, sure=sure)

    def _open(self, s, sure):
        self._burst(s)['open'].append([s['open_t'], None, sure])
        self.event('open', s['open_t'], burst=s['burst'], sure=sure)

    def _shut(self, s, hub, sure):
        o = self._burst(s)['open']
        if o and o[-1][1] is None:
            o[-1][1:] = [hub, sure and o[-1][2]]
        self.event('shut', hub, burst=s['burst'], sure=sure)

    def _changes(self, a, b):
        near = b['n'] - a['n'] <= 3
        shot, now = a['step'] == 'SHOOT', b['step'] == 'SHOOT'
        if shot and (not now or b['burst'] != a['burst']):
            if a['blocker']:
                self._shut(a, b['t'], near)
                a = {**a, 'blocker': 0}
            self._end(a, b['t'], b['end'] if not now else '?', near)
            shot = False
        if now and not shot:
            self._start(b, near)
        elif b['step'] in AFTER and a['step'] not in ('SHOOT', *AFTER):
            # all of it fell into a gap
            self._start(b, False)
            self._end(b, b['t'], b['end'], False)
        if a['blocker'] and (not b['blocker'] or b['open_t'] != a['open_t']):
            self._shut(a, b['t'] if not b['blocker'] else b['open_t'], near and not b['blocker'])
        if b['open_t'] != a['open_t']:
            self._open(b, near)
            if not b['blocker']:
                self._shut(b, b['t'], False)
        if a['step'] != b['step']:
            self.event('step', b['t'], step=b['step'], was=a['step'], burst=b['burst'])
        if a['contacts'] != b['contacts']:
            self.event('contact', b['t'], count=b['contacts'], burst=b['burst'])
        if a['fault'] != b['fault']:
            self.event('fault', b['t'], fault=b['fault'])
        if b['pose_age'] < a['pose_age'] or a['pose_age'] != a['pose_age'] and b['pose_age'] == b['pose_age']:
            self.event('relocalized', b['t'], x=b['x'], y=b['y'], h=b['h'])
        if a['table_saved'] != b['table_saved']:
            self.event('table_saved', b['t'], id=b['table_saved'])
        if b['table_bad'] and a['table_bad'] != b['table_bad']:
            self.event('table_bad', b['t'], why=b['table_bad'])

    def age(self, t):
        """of the newest state at laptop time t. By the clock: lines that waited in a cable come fresh and are old"""
        off, bound = self.clock.at(t)
        quiet = t - self.got_at
        return max(quiet, t + off - bound - self.state['tx']) if math.isfinite(bound) and self.state else quiet

    def fresh(self, t):
        """the newest state and its 'age' s, {} once that is over FRESH_S"""
        age = self.age(t)
        return {**self.state, 'age': age} if age <= FRESH_S and self.state else {}

    def laptop(self, hub):
        """hub s -> laptop s"""
        if hub is None:
            return math.nan
        off = self.clock.at(self.got_at)[0]
        return hub - self.clock.at(hub - off)[0] if off == off else math.nan

    def events(self):
        out = []
        while self._events:
            e = self._events.popleft()
            e['t'] = self.laptop(e['hub']) if e['session'] == self.state.get('session') else math.nan
            out.append(e)
        return out

    def spans(self, burst):
        """[(open, shut, sure)] in laptop s, of this session's burst. A shut still to come is nan"""
        b = self.bursts.get((self.state.get('session'), burst))
        return [(self.laptop(o), self.laptop(c), sure) for o, c, sure in b['open']] if b else []


def _plain(s, most):
    return ''.join(c if ' ' <= c <= '~' else '?' for c in str(s))[:most]


class Wish:
    """what the laptop wants, and its line. Thread-safe by replacing, never by waiting"""
    WHOLE = ('burst', 'balls', 'table_id', 'ok', 'echo_ok', 'verify_in', 'verify_balls')
    REAL = ('dist', 'speed', 'angle', 'gain')
    TEXT = {'side': 20, 'l1': 60, 'l2': 60, 'shots': 2000}
    ANY = {'session', 'eyes', 'stop', 'd', 's', *WHOLE, *REAL, *TEXT}

    def __init__(self, app=''):
        self.app = app or uuid.uuid4().hex[:8]
        self.seq = 0
        self._now = ('', 0, 0, -math.inf, '', 0)  # session, eyes, stop, when, rest of the line, burst
        self._halt = False
        self._owed_stop = self._owed_blind = False

    def set(self, d, session, now):
        """-> (taken, has to go out at once)"""
        if not self.ANY >= d.keys():
            raise ValueError(f'WANT has no {sorted(d.keys() - self.ANY)}')
        if d['session'] != session or not session:
            return False, False
        out = {}
        for k in self.WHOLE:
            if d.get(k) is not None:
                out[k] = int(d[k])
                if out[k] != d[k] or not 0 <= out[k] <= 1000000:
                    raise ValueError(f'{k} {d[k]}')
        for k in self.REAL:
            if d.get(k) is not None:
                out[k] = round(float(d[k]), 3)
                if not math.isfinite(out[k]):
                    raise ValueError(f'{k} {d[k]}')
        for k, most in self.TEXT.items():
            if d.get(k):
                out[k] = _plain(d[k], most)
        if d.get('d') is not None:
            out['d'], out['s'] = ([round(float(v), 1) for v in d[k]] for k in 'ds')
            if not len(out['d']) == len(out['s']) <= 40 or not all(map(math.isfinite, out['d'] + out['s'])):
                raise ValueError('a table has up to 40 distances with one speed each')
        rest = ''.join(f',{json.dumps(k)}:{json.dumps(v, separators=(",", ":"))}' for k, v in out.items() if k != 'burst')
        if len(rest) > MAX_WANT - 200:
            raise ValueError(f'WANT of {len(rest)} characters')
        old = self._now
        eyes, stop, burst = int(d.get('eyes') == 1), int(bool(d.get('stop'))), out.get('burst', 0)
        self._now = (session, eyes, stop, now, rest, burst)
        if stop:
            self._owed_stop = True
        if not eyes:
            self._owed_blind = True
        return True, bool(stop and not old[2] or old[1] and not eyes or burst != old[5])

    def stop(self):
        self._halt = self._owed_stop = True

    def go(self):
        self._halt = False

    def stopped(self):
        return self._halt

    def line(self, session, seen, now):
        """the next WANT. A stop or a blind moment that nobody has sent yet goes out even if it is over again"""
        # another thread may set them right now: only clear what was seen
        owed_stop, owed_blind = self._owed_stop, self._owed_blind
        if owed_stop:
            self._owed_stop = False
        if owed_blind:
            self._owed_blind = False
        of, eyes, stop, when, rest, burst = self._now
        if of != session or not session:
            # nothing wished in an earlier start of the OpMode goes to this one
            eyes, stop, rest, burst = 0, 0, '', 0
        if now - when > WISH_S:
            rest, burst = '', 0
        eyes = int(eyes and now - when <= EYES_S and not owed_blind)
        stop = int(bool(stop or self._halt or owed_stop))
        if stop:
            burst = 0  # the robot spends every number that comes with a STOP: an app that wishes spent + 1 would count up 20 a second
        self.seq += 1
        return f'{{"v":1,"app":"{self.app}","session":{json.dumps(session)},"seq":{self.seq},"seen":{seen!r},"eyes":{eyes},"stop":{stop},"burst":{burst}{rest}}}\n'.encode('ascii')

    def unsent(self, line):
        """it never left: what it carried is still owed"""
        self._owed_stop |= b'"stop":1' in line
        self._owed_blind |= b'"eyes":0' in line


def _dial(address, timeout):
    s = socket.create_connection(address, timeout)
    s.setsockopt(socket.IPPROTO_TCP, socket.TCP_NODELAY, 1)
    return s


def _exactly(s, n):
    b = b''
    while len(b) < n:
        more = s.recv(n - len(b))
        if not more:
            raise ConnectionError('adb closed the connection')
        b += more
    return b


class Refused(Exception):
    pass


class Adb:
    """the adb server's own socket. Asks for the device list and for a stream to the robot's port, nothing else"""

    def __init__(self, address=ADB, exe=None, may_start=True):
        self.address, self.exe, self.may_start = address, exe, may_start
        self.tracker, self.buffer, self.devices = None, b'', []
        self.started = False
        self.problem = ''

    @staticmethod
    def find():
        name = 'adb.exe' if os.name == 'nt' else 'adb'
        roots = [os.environ.get('ANDROID_HOME'), os.environ.get('ANDROID_SDK_ROOT'), Path(os.environ.get('LOCALAPPDATA', '~')) / 'Android/Sdk', '~/Library/Android/sdk', '~/Android/Sdk']
        for r in roots:
            if r and (p := Path(r).expanduser() / 'platform-tools' / name).is_file():
                return str(p)
        return shutil.which(name)

    def ask(self, s, what):
        s.sendall(f'{len(what):04x}{what}'.encode())
        a = _exactly(s, 4)
        if a == b'OKAY':
            return
        why = _exactly(s, int(_exactly(s, 4), 16)).decode('ascii', 'replace') if a == b'FAIL' else f'said {a!r}'
        raise Refused(why)

    def close(self):
        if self.tracker:
            self.tracker.close()
        self.tracker, self.buffer, self.devices = None, b'', []

    def _start_server(self):
        """once for each time it is found shut"""
        if self.started or not self.may_start:
            return
        self.started = True
        exe = self.exe or self.find()
        if not exe:
            self.problem = 'no adb'
            return
        try:
            self.process = subprocess.Popen([exe, 'start-server'], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, creationflags=getattr(subprocess, 'CREATE_NO_WINDOW', 0))
        except OSError as e:
            self.problem = f'adb does not start ({e.strerror})'

    def track(self):
        """keeps the device list. False: no adb server"""
        if not self.tracker:
            try:
                s = _dial(self.address, 0.4)
            except OSError:
                self._start_server()
                return False
            try:
                s.settimeout(1.0)
                self.ask(s, 'host:track-devices')
            except (OSError, ValueError, Refused) as e:
                s.close()
                self.problem = f'adb answers strangely ({e})'
                return False
            self.tracker, self.buffer, self.started, self.problem = s, b'', False, ''
            self.wait(0.5)
        return self.wait(0)

    def wait(self, seconds):
        """until the list changes, at most so long"""
        try:
            while select.select([self.tracker], [], [], seconds)[0]:
                more = self.tracker.recv(65536)
                if not more:
                    raise ConnectionError
                self.buffer += more
                seconds = 0
            while len(self.buffer) >= 4 and len(self.buffer) >= 4 + (n := int(self.buffer[:4], 16)):
                text, self.buffer = self.buffer[4:4 + n].decode('ascii', 'replace'), self.buffer[4 + n:]
                self.devices = [tuple(l.split('\t')[:2]) for l in text.splitlines() if '\t' in l]
            return True
        except (OSError, ValueError):
            self.close()
            return False

    def open(self, serial):
        s = _dial(self.address, 0.4)
        try:
            s.settimeout(1.0)
            self.ask(s, f'host:transport:{serial}')
            self.ask(s, f'tcp:{PORT}')
            return s
        except BaseException:
            s.close()
            raise


def on_robot_wifi():
    """no packet leaves for this"""
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as s:
        try:
            s.connect((WIFI, PORT))
            return s.getsockname()[0].startswith(WIFI.rpartition('.')[0] + '.')
        except OSError:
            return False


SAY = {
    'cable': 'Plug the laptop into the robot: USB A-to-C cable, robot switched on',
    'opmode': 'Start Flywheel Shot Tuner on the Driver Hub (INIT is enough)',
    'busy': 'Another laptop or a second Shot Cam has the robot. Close it',
    'mute': "The robot's port opens but nothing answers. Stop Flywheel Shot Tuner and INIT it again",
    'strange': "The robot's Shot Tuner and this program don't fit together. Install the robot code again",
    'frozen': 'ROBOT NOT ANSWERING. Press STOP on the Driver Hub',
    'unauthorized': 'The robot asks if it may trust this laptop: pull the cable, plug it in again',
    'offline': 'adb sees the robot but gets no answer. Pull the cable, wait 3 s, plug it in again',
    'no adb': "This laptop has no adb. Install Android Studio, or join the robot's Wi-Fi",
    'lost': 'The robot is gone: cable out, or the OpMode was stopped. Looking for it',
}


class Robot:
    """ways: None = USB, then the robot's Wi-Fi. A list of (host, port) = only those (rehearsal)"""

    def __init__(self, ways=None, adb=None, wifi=on_robot_wifi):
        self.ways, self.adb, self.wifi = ways, adb or Adb(), wifi
        self.track, self.wish = Track(), Wish()
        self._lock = threading.RLock()  # track only; the sender never takes it
        self._records = deque(maxlen=40000)
        self._left = deque(maxlen=600)  # (seq, laptop s), sender -> reader
        self._sock = self._how = None
        self._up = False
        self._why = 'cable'
        self._strange = 0
        self._seen = ('', 0.0)  # session, tx of the newest STATE on THIS connection
        self._wake, self._end = threading.Event(), threading.Event()
        self.sends = self.late = 0
        # 5 ms, Python's own, starves a sender next to 3 busy threads: 'laptop silent' in the middle of a burst
        sys.setswitchinterval(min(sys.getswitchinterval(), 0.0005))
        self._threads = [threading.Thread(target=f, name=n, daemon=True) for f, n in ((self._send, 'link-send'), (self._read, 'link-read'))]
        for t in self._threads:
            t.start()

    # ---- the app's side, never waits for the network

    def state(self):
        with self._lock:
            return self.track.fresh(perf_counter()) if self._up else {}

    def want(self, d):
        """False: made for another start of the OpMode, or no robot"""
        taken, now = self.wish.set(d, self._seen[0] if self._up else '', perf_counter())
        if now:
            self._wake.set()
        return taken

    def stop(self):
        self.wish.stop()
        self._wake.set()

    def go(self):
        self.wish.go()

    def clock(self):
        with self._lock:
            return self.track.clock.at(perf_counter())

    def laptop(self, hub):
        with self._lock:
            return self.track.laptop(hub)

    def events(self):
        with self._lock:
            return self.track.events()

    def spans(self, burst):
        with self._lock:
            return self.track.spans(burst)

    def records(self):
        """('state' | 'want', laptop s, line) since the last call, for the session's folder"""
        out = []
        while self._records:
            out.append(self._records.popleft())
        return out

    def link(self):
        with self._lock:
            age = self.track.age(perf_counter())
            bound = self.track.clock.at(perf_counter())[1]
            counts = {'good': self.track.good, 'bad': self.track.bad, 'lost': self.track.lost}
        why = self._why if not self._up else 'frozen' if age > FRESH_S else ''
        return {'up': self._up and not why, 'how': self._how or '', 'why': why, 'say': SAY.get(why, why), 'age': age, 'bound': bound, 'sent': self.sends, 'late': self.late, **counts}

    def close(self):
        """STOP first, then the line"""
        self.stop()
        t = perf_counter()
        while self._up and self.wish._owed_stop and perf_counter() - t < 0.3:
            self._end.wait(0.005)
        self._end.set()
        self._wake.set()
        for th in self._threads:
            th.join(2)

    # ---- sender: its own thread, a socket that never blocks, no lock anybody holds for long

    def _send(self):
        _faster()
        due, on, tail = perf_counter(), None, b''
        while not self._end.is_set():
            self._wake.wait(max(0.0, due - perf_counter()))
            self._wake.clear()
            now = perf_counter()
            if now > due + 0.1:
                self.late += 1
            if now >= due:
                due = max(due + EVERY_S, now)
            sock = self._sock
            if sock is not on:
                on, tail = sock, b''
            if sock is None:
                continue
            session, seen = self._seen
            line = self.wish.line(session, seen, now)
            if len(tail) > 2 * MAX_WANT:
                self.wish.unsent(line)
                self._cut(sock)
                continue
            tail += line
            try:
                at = perf_counter()
                tail = tail[sock.send(tail):]
            except (BlockingIOError, InterruptedError):
                continue
            except OSError:
                self.wish.unsent(line)
                self._cut(sock)
                continue
            self.sends += 1
            self._records.append(('want', at, line))
            self._left.append((self.wish.seq, at))

    def _cut(self, sock):
        if self._sock is sock:
            self._sock = None
        try:
            sock.shutdown(socket.SHUT_RDWR)
        except OSError:
            pass

    # ---- reader: finds the robot, then only reads

    def _read(self):
        while not self._end.is_set():
            t = perf_counter()
            try:
                self._round()
            except Exception as e:  # noqa: whatever it is, the next round starts from nothing
                self._why = f'link: {type(e).__name__} {e}'
            self._pause(1.0 - (perf_counter() - t))
        self.adb.close()

    def _pause(self, s):
        """a robot being plugged in ends it early"""
        until = perf_counter() + max(0.05, s)
        while (left := until - perf_counter()) > 0 and not self._end.is_set():
            if self.adb.tracker and self.ways is None:
                before = self.adb.devices
                self.adb.wait(min(left, 0.2))
                if any(st == 'device' and (sn, st) not in before for sn, st in self.adb.devices):
                    return
            else:
                self._end.wait(min(left, 0.2))

    def _round(self):
        why = []
        for how, dial in self._dials(why):
            if self._end.is_set():
                return
            try:
                sock = dial()
            except Refused as e:
                why.append('opmode' if 'closed' in str(e) or 'refused' in str(e) or 'cannot connect' in str(e) else 'offline' if 'offline' in str(e) else 'unauthorized' if 'unauthorized' in str(e) else 'lost')
                continue
            except OSError:
                why.append('offline' if how == 'usb' else 'opmode')
                continue
            said = self._talk(sock, how)
            if said is None:
                return
            why.append(said)
        for w in ('busy', 'strange', 'mute', 'opmode', 'unauthorized', 'offline', 'lost', 'no adb'):
            if w in why:
                self._why = w
                return
        self._why = why[0] if why else 'cable'

    def _dials(self, why):
        if self.ways is not None:
            yield from ((f'{h}:{p}', lambda h=h, p=p: _dial((h, p), 0.4)) for h, p in self.ways)
            return
        if self.adb.track():
            for serial, st in list(self.adb.devices):
                if serial.startswith('emulator-'):
                    continue
                if st == 'device':
                    yield 'usb', lambda serial=serial: self.adb.open(serial)
                else:
                    why.append(st if st in SAY else f"adb says '{st}' about the robot: pull the cable, plug it in again")
        elif self.adb.problem:
            why.append(self.adb.problem)
        if self.wifi():
            yield 'wifi', lambda: _dial((WIFI, PORT), 0.6)

    def _talk(self, sock, how):
        """until it ends. None: this was the robot. Else why it wasn't"""
        sock.setblocking(False)
        self._seen = ('', 0.0)
        self._strange = 0
        self._sock = sock
        self._wake.set()
        start, buffer, first = perf_counter(), b'', True
        odd = False
        try:
            while not self._end.is_set():
                ready = select.select([sock], [], [], 0.1)[0]
                now = perf_counter()
                if ready:
                    try:
                        data = sock.recv(65536)
                    except (BlockingIOError, InterruptedError):
                        continue
                    if not data:
                        break
                    *lines, buffer = (buffer + data).split(b'\n')
                    for line in lines:
                        said = self._line(line, now, how, first)
                        if said == 'busy':
                            return 'busy'
                        first = first and said != 'good'
                    if len(buffer) > MAX_LINE:
                        odd = True
                        break
                if self._sock is not sock:
                    break
                if first and now - start > ANSWER_S or not first and now - self.track.got_at > SILENT_S:
                    break
                if self._strange > 40 and (first or now - self.track.got_at > FRESH_S):
                    break
        except OSError:
            pass
        finally:
            self._cut(sock)
            sock.close()
            was, self._up, self._seen = self._up, False, ('', 0.0)
            if was:
                self._why = 'lost'
                _awake(False)
                with self._lock:
                    self.track.event('lost', None, burst=self.track.state.get('burst'), step=self.track.state.get('step'))
        if not first:
            return None
        return 'strange' if odd or self._strange else 'mute'

    def _line(self, line, now, how, first):
        s = parse_state(line)
        if s is None:
            self._strange += 1
            self.track.bad += 1
            return 'bad'
        if 'busy' in s:
            return 'busy'
        with self._lock:
            while self._left:
                self.track.sent(*self._left.popleft())
            if not self.track.got(s, now):
                return 'odd'
            # order matters: no wish for an old session can go out with the new one's name
            self._seen = (s['session'], s['tx'])
            if first:
                self._how, self._up, self._why = how, True, ''
                self.track.event('found', s['t'], how=how)
        if first:
            _awake(True)
        self._records.append(('state', now, line))
        self._strange = 0
        return 'good'


def _faster():
    if os.name == 'nt':
        k = ctypes.WinDLL('kernel32')
        k.GetCurrentThread.restype = ctypes.c_void_p
        k.SetThreadPriority.argtypes = [ctypes.c_void_p, ctypes.c_int]
        k.SetThreadPriority(k.GetCurrentThread(), 2)


def _awake(on):
    """no sleep, no dark screen while a robot is there (a shut lid still wins)"""
    if os.name == 'nt':
        ctypes.WinDLL('kernel32').SetThreadExecutionState(0x80000003 if on else 0x80000000)


def replay(records):
    """records() of a session, in order -> Track, the same states, clock and events as live"""
    tr = Track()
    for kind, t, line in records:
        if kind == 'want':
            tr.sent(int(re.search(rb'"seq":(\d+)', line).group(1)), t)
        elif s := parse_state(line):
            tr.got(s, t)
    return tr


if __name__ == '__main__':
    r = Robot()
    try:
        while True:
            threading.Event().wait(1)
            print(r.link(), {k: r.state().get(k) for k in ('step', 'line', 'dist', 'battery')}, flush=True)
    except KeyboardInterrupt:
        sys.exit(r.close())
