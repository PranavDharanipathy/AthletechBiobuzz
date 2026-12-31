"""A made-up robot with a made-up person: the CAMERA page of Flywheel Shot Tuner, lines as in SHOTLINK.md, rules = the robot's (camera_burst.py).
Truth lives here and is never tuned to help the program. No real robot was ever compared with it.

    python -m rehearse.robot [port] [mistakes 0..1]      on 127.0.0.1:31666, real time
    Direct(FakeRobot(seed=3))                            shotcam.link.Robot's functions in simulated time, .advance(seconds)
"""
import heapq
import math
import random
import select
import socket
import sys
import threading
from collections import deque
from math import cos, hypot, nan, radians, sin
from time import perf_counter

from rehearse.camera_burst import CameraBurst, Pads
from rehearse.lines import MAX_LINE, read_want, write_state
from shotcam import geom
from shotcam.link import PORT, Track, Wish, parse_state

RING = 64
EXIT = 0.18  # in/s of the ball per tick/s of the wheel
TURRET_Z, TURRET_BACK = 11.6, -0.33
MAX_POSE_AGE, MAX_POSE_INCHES = 240, 300
CORNER = {'RED': (9.0, 9.0, 270.0), 'BLUE': (135.0, 135.0, 90.0)}
MISTAKES = ('lets go early', 'touches a stick', 'three balls', 'presses early', 'off the spot', 'bumps the robot', 'holds on', 'late press', 'one ball stays')


def wrap(d):
    return (d + 180) % 360 - 180


# ---- the person

class Person:
    """reads the Driver Hub, drives, loads, presses. quick: 1 = like a person, 0.1 = ten times as fast between bursts"""

    def __init__(self, robot, mistakes=0.0, quick=1.0):
        self.r, self.mistakes, self.quick, self.rng = robot, mistakes, quick, robot.rng
        self.trigger, self.stick, self.main = 0.0, False, False
        self.todo, self.at, self.made = 'corner', 0.0, []
        self.press_at = self.release_at = None
        self.mistake, self.spot, self.goal, self.load_at, self.saw = '', 0.0, None, None, ''
        self.asked, self.loaded, self.holding, self.pressed, self.next = ('', ''), None, False, 0.0, None

    def soon(self, a, b):
        return self.r.now + self.rng.uniform(a, b)

    def drive(self, x, y, h):
        self.goal = (x, y, h)

    def stand(self, dist, side):
        """a place dist in from the aim point, as straight on as the walls allow. left = smaller x"""
        r = self.r
        ax, ay = r.aim[:2]
        out = 1 if r.end == 'scoring' else -1
        s = -1 if side == 'left' else 1
        phi = self.rng.uniform(2, 8)
        while True:
            x, y = ax + s * dist * sin(radians(phi)), ay + out * dist * cos(radians(phi))
            if 9 < y < 135 or phi > 80:
                return x, y, self.rng.uniform(-10, 10) + (270 if out > 0 else 90)
            phi += 1

    def pick(self, burst):
        self.mistake = self.rng.choice(MISTAKES) if self.rng.random() < self.mistakes else ''
        if self.mistake:
            self.made.append((burst, self.mistake))
        self.spot = self.rng.gauss(0, 0.8) + (self.rng.choice([-5.5, 5.5]) if self.mistake == 'off the spot' else 0)

    def live(self, dt):
        r, step = self.r, self.r.rules.step
        self.main = False
        if not r.running:
            self.trigger, self.stick, self.goal = 0.0, False, None
            return
        w = r.wish
        l1 = r.rules.fault or (w['l1'] if w else '')
        if 'MAIN' in l1 and self.saw != l1:
            self.todo = 'corner'
        self.saw = l1
        if self.todo == 'corner':
            if self.goal is None:
                self.drive(*CORNER[r.alliance])
            elif r.speed < 0.1 and r.near_goal():
                self.main, self.goal, self.todo, self.asked = True, None, 'work', ('', '')
            return
        # pressing is quick, thinking isn't
        if self.press_at and r.now >= self.press_at:
            self.press_at = None
            self.release_at = self.soon(0.4, 2.0) if self.mistake == 'lets go early' else None
            self.pressed = r.now
            self.holding = True
        if self.holding:
            self.trigger = min(1.0, self.trigger + dt / 0.08)
            if self.mistake == 'touches a stick' and r.now - self.pressed > 1:
                self.stick, self.mistake = True, ''
            elif self.mistake == 'bumps the robot' and r.now - self.pressed > 1:
                r.shove(1.6, 1)
                self.mistake = ''
            else:
                self.stick = False
            if step != 'SHOOT' and self.release_at is None and r.now - self.pressed > 0.3:
                self.release_at = self.soon(5, 9) if self.mistake == 'holds on' else self.soon(0.2, 0.6)
            if self.release_at and r.now >= self.release_at:
                self.holding, self.release_at = False, None
        else:
            self.trigger = max(0.0, self.trigger - dt / 0.05)
            self.stick = self.goal is not None
        if step == 'DRIVE' and w and w['dist'] == w['dist'] and not self.holding:
            key = (w['burst'], w['dist'], w['side'])
            if key != self.asked:
                self.asked = key
                self.pick(w['burst'])
                self.load_at = None
                x, y, h = self.stand(w['dist'] + self.spot, w['side'])
                if abs(r.believed_dist() - w['dist']) > 3 or self.mistake == 'off the spot':
                    self.at = self.soon(0.4 * self.quick, 1.5 * self.quick)
                    self.next = (x, y, h)
                else:
                    self.next = None
            if self.next and r.now >= self.at:
                # by the robot's own number: he watches "now 52, 7 closer"
                ex, ey, _ = r.error
                self.drive(self.next[0] - ex, self.next[1] - ey, self.next[2])
                self.next = None
            if self.goal is None and self.next is None and abs(r.believed_dist() - w['dist']) > 4 and r.speed < 0.1 and r.now > self.at + 1:
                self.mistake = '' if self.mistake == 'off the spot' else self.mistake
                self.spot, self.at = self.rng.gauss(0, 0.8), self.soon(1, 2)
                self.next = self.stand(w['dist'] + self.spot, w['side'])
        if self.goal and r.near_goal():
            self.goal = None
        burst = w['burst'] if w else 0
        full = r.balls == 4 or self.loaded == (r.session, burst)
        if not full and self.goal is None and step in ('DRIVE', 'AIM', 'READY') and self.press_at is None and not self.holding:
            if self.load_at is None:
                self.load_at = self.soon(3 * self.quick, 8 * self.quick)
            elif r.now >= self.load_at:
                r.balls, self.load_at, self.loaded = 3 if self.mistake == 'three balls' else 4, None, (r.session, burst)
        early = self.mistake == 'presses early' and step == 'AIM'
        if (step == 'READY' and r.rules.told or early) and full and self.press_at is None and not self.holding and self.trigger == 0:
            self.press_at = self.soon(4, 6) if self.mistake == 'late press' else self.soon(0.3, 1.2)
            if early:
                self.mistake = ''


# ---- the robot

class FakeRobot:
    """advance(hub s). ball(launch): called for every ball that leaves, with the truth"""

    def __init__(self, seed=0, alliance='RED', end='scoring', tilt=30.0, mistakes=0.0, quick=1.0, odometry=1.0, battery=12.6, exit=None, ball=None, start=812.4):
        self.rng = random.Random(seed)
        self.alliance, self.end = alliance, end
        op = geom.opening(alliance.lower(), end, tilt if end == 'scoring' else -tilt)
        self.aim, self.into = geom.aim_point(op), math.degrees(math.atan2(op.N[1], op.N[0]))
        self.odometry, self.volts, self.exit, self.ball = odometry, battery, exit or self._exit, ball
        self.now = self.next_loop = self.next_pad = self.next_think = start
        self.x, self.y, self.h = CORNER[alliance][0] + 12, CORNER[alliance][1] + 12 * (1 if alliance == 'RED' else -1), 250.0
        self.speed = self.yaw = 0.0
        self.error = [3.0, -4.0, 2.0]  # believed - true
        self.wheel = self.wobble = self.counts = self.turret = 0.0
        self.turret_err = nan
        self.balls, self.launches, self.sessions, self.rumbles, self.ends = 0, [], [], [], []
        self.fault, self.turret_off, self.ds_lost, self.pad_lost, self.hung = '', 0.0, -math.inf, -math.inf, 0.0
        self.top_of = 2310 / 12.5
        self.running = False
        self.person = Person(self, mistakes, quick)
        self.restart_at = None
        self.restart()

    # ---- what can go wrong

    def restart(self):
        """stop and INIT + START again"""
        self.session = f'{self.rng.getrandbits(40):010x}'
        self.sessions.append((self.now, self.session))
        self.rules, self.pads = CameraBurst(self.session), Pads()
        self.running, self.localized, self.localized_at, self.driven = True, False, nan, 0.0
        self.ring, self.n = deque(maxlen=RING), 0
        self.wish, self.waiting, self.is_gone = None, None, False
        self.blocker, self.open_t, self.contacts, self.known = False, 0.0, 0, []
        self.contact_at, self.gate_until, self.dipped = None, 0.0, False
        self.on_since, self.last_loop, self.changed_at, self.stamp = None, self.now, self.now, 0
        self.last_pad = (0.0, False)
        self.person.todo, self.person.goal, self.person.asked = 'corner', None, ('', '')
        self.person.holding, self.person.press_at = False, None
        self.next_loop = self.now + 0.03

    def stop(self, again=None):
        """the OpMode ends; again: seconds until somebody starts it"""
        self.running, self.blocker, self.contact_at = False, False, None
        self.ring.clear()
        self.restart_at = None if again is None else self.now + again

    def lose_driver_hub(self, seconds):
        self.ds_lost = self.now + seconds
        self.ds_since = self.now

    def lose_pad(self, seconds):
        """the Driver Station then makes up one packet at rest"""
        self.pad_lost = self.now + seconds
        self.pads.packet(self.now, 1, -2, 0, 0.0, False)

    def hang(self, seconds):
        self.next_loop = max(self.next_loop, self.now + seconds)

    def shove(self, inches, degrees):
        a = self.rng.uniform(0, 2 * math.pi)
        self.x, self.y, self.h = self.x + inches * cos(a), self.y + inches * sin(a), self.h + degrees

    # ---- truth

    def _exit(self, wheel, ball, rng):
        """-> speed in/s, elevation deg"""
        return EXIT * wheel * (1 + rng.gauss(0, 0.015)), 59.5 + rng.gauss(0, 0.4)

    def turret_xy(self, believed=False):
        e = self.error if believed else (0, 0, 0)
        h = radians(self.h + e[2])
        return self.x + e[0] + TURRET_BACK * cos(h), self.y + e[1] + TURRET_BACK * sin(h)

    def believed_dist(self):
        x, y = self.turret_xy(True)
        return hypot(self.aim[0] - x, self.aim[1] - y) if self.localized else nan

    def true_dist(self):
        x, y = self.turret_xy()
        return hypot(self.aim[0] - x, self.aim[1] - y)

    def near_goal(self):
        g = self.person.goal
        return g is not None and hypot(g[0] - self.x, g[1] - self.y) < 0.15 and abs(wrap(g[2] - self.h)) < 0.5

    def _move(self, dt):
        g, was = self.person.goal, (self.x, self.y, self.h)
        if g:
            far, turn = hypot(g[0] - self.x, g[1] - self.y), wrap(g[2] - self.h)
            self.speed = min(45.0, self.speed + 120 * dt, 4 * far)
            k = min(1, self.speed * dt / far) if far > 0 else 0
            self.x, self.y = self.x + k * (g[0] - self.x), self.y + k * (g[1] - self.y)
            self.yaw = max(-200.0, min(200.0, 5 * turn))
            self.h += self.yaw * dt
        else:
            self.speed = self.yaw = 0.0
        ds = hypot(self.x - was[0], self.y - was[1])
        if ds > 0:
            s = self.odometry * math.sqrt(ds)
            self.error = [self.error[0] + self.rng.gauss(0, 0.12 * s), self.error[1] + self.rng.gauss(0, 0.12 * s), self.error[2] + self.rng.gauss(0, 0.02 * s)]
            self.driven += ds

    def top(self):
        return self.top_of * self.volts

    def _wheel(self, dt):
        want = min(self.rules.speed(), self.top()) if self.running and self.localized else 0
        self.wheel += max(-250 * dt, min(900 * dt, (want - self.wheel) * min(1, dt / 0.12)))
        self.wobble += -self.wobble * dt / 0.5 + self.rng.gauss(0, 3 * math.sqrt(2 * dt / 0.5))
        self.counts += self.wheel * dt

    def _turret(self, dt):
        if not (self.running and self.localized):
            return
        x, y = self.turret_xy(True)
        want = wrap(math.degrees(math.atan2(self.aim[1] - y, self.aim[0] - x)) - self.h - self.error[2] - 17) + 17
        e = want - self.turret
        self.turret += max(-300 * dt, min(300 * dt, e * min(1, dt / 0.1)))
        self.turret_err = e + self.turret_off

    def _launch(self):
        """one ball meets the wheel"""
        w = self.wheel + self.wobble
        v, elev = self.exit(w, 4 - self.balls, self.rng)
        x, y = self.turret_xy()
        self.balls -= 1
        self.wheel *= 1 - self.rng.uniform(0.06, 0.09)
        self.volts -= 0.002
        self.known.append(self.now + self.rng.uniform(0.08, 0.115))
        b = {'hub': self.now, 'session': self.session, 'burst': self.rules.burst, 'wheel': w, 'target': self.rules.speed(), 'turret': (x, y, TURRET_Z), 'aim': self.h + self.turret + self.turret_off + self.rng.gauss(0, 0.3), 'v': v, 'elev': elev,
             'dist': self.true_dist(), 'permit': self.rules.permit()}
        self.launches.append(b)
        if self.ball:
            self.ball(b)

    # ---- time

    def advance(self, to, step=0.01):
        while self.now < to:
            t = min(to, self.now + step, max(self.next_loop, self.now + 1e-6))
            if self.contact_at and self.contact_at > self.now:
                t = min(t, self.contact_at)
            dt, self.now = t - self.now, t
            self._move(dt)
            self._wheel(dt)
            self._turret(dt)
            if self.contact_at and t >= self.contact_at:
                self.contact_at = None
                if self.balls > (1 if self.person.mistake == 'one ball stays' else 0):
                    self._launch()
                    if self.balls and self.blocker:
                        self.contact_at = self.now + self.rng.uniform(0.25, 0.6)
            self.person.live(dt)
            self._pads()
            if self.person.main and self.running and self.speed < 2:
                x, y, h = CORNER[self.alliance]
                self.error = [x - self.x + self.rng.gauss(0, 0.25), y - self.y + self.rng.gauss(0, 0.25), h - self.h + self.rng.gauss(0, 0.4)]
                self.localized, self.localized_at, self.driven = True, self.now, 0.0
            if self.running and t >= self.next_loop:
                self._loop()
                self.next_loop = self.now + min(0.131, 0.0281 * math.exp(self.rng.gauss(0, 0.28))) if self.next_loop <= self.now else self.next_loop
            if self.restart_at and t >= self.restart_at:
                self.restart_at = None
                self.restart()

    def _pads(self):
        while self.next_pad <= self.now:
            t, self.next_pad = self.next_pad, self.next_pad + 0.04
            if t < self.ds_lost:
                if self.running and t - self.ds_since > 2.0:
                    self.stop(again=self.ds_lost - t + 4)
                continue
            if t < self.pad_lost:
                self.stamp += 40
                if self.stamp % 120 == 0:
                    self.pads.heard(t)
                continue
            p = (self.person.trigger, self.person.stick or self.person.main)
            if p != self.last_pad:
                self.last_pad, self.changed_at = p, t
            self.stamp += 40
            if any(p) or t - self.changed_at < 1:
                self.pads.packet(t, 1, 1, self.stamp, *p)
            if self.stamp % 120 == 0:
                self.pads.heard(t + 0.013)

    def _loop(self):
        r, p, now = self.rules, self.pads, self.now
        if self.is_gone:
            r.gone()
            self.is_gone = False
        w, self.waiting = self.waiting, None
        if w:
            r.want(w['seen'], w['session'], w['burst'], w['balls'], w['dist'], w['speed'], w['eyes'], w['stop'])
            self.wish = w
            r.table(w['table_id'], w['ok'], w['d'], w['s'])
            if w['echo_ok'] and r.confirm(w['echo_ok']):
                r.saved(w['echo_ok'], '')
        x, y = self.turret_xy(True)
        dist = self.believed_dist()
        still = self.speed <= 2 and abs(self.yaw) <= 5
        err = self.turret_err if self.localized else nan
        self.on_since = (self.on_since or now) if abs(err) <= 1.5 else None
        on = self.on_since is not None and now - self.on_since >= 0.06
        measured = self.wheel + self.wobble + self.rng.gauss(0, 1.5)
        volts = self.volts - (0.8 if r.speed() - self.wheel > 60 else 0.2)
        was = r.step
        r.update(now, p.trigger(), now - p.packet_at(), p.up_until(), p.other_at() > self.last_loop or self.last_pad[1], still, on, err, dist, measured, self.top(), volts, self.x + self.error[0], self.y + self.error[1], self.h + self.error[2], self._fault())
        if was == 'SHOOT' and r.step != 'SHOOT':
            self.ends.append((now, r.burst, r.end))
        if k := r.take_rumble():
            self.rumbles.append((now, k))
        self._feed(r.permit(), measured, now)
        while self.known and self.known[0] <= now:
            self.known.pop(0)
            self.contacts += 1 + (self.rng.random() < 0.15)  # worn belts: more contacts than balls
        self.n += 1
        into = wrap(math.degrees(math.atan2(self.aim[1] - y, self.aim[0] - x)) - self.into) if self.localized else nan
        self.ring.append((self.n, {
            't': now, 'alliance': self.alliance, 'step': r.step, 'burst': r.burst, 'spent': r.spent, 'end': r.end, 'x': self.x + self.error[0], 'y': self.y + self.error[1], 'h': (self.h + self.error[2]) % 360, 'vx': self.speed, 'vy': 0.0,
            'om': self.yaw, 'tx_in': x, 'ty_in': y, 'turret': self.turret, 'turret_err': err, 'dist': dist, 'phi': into, 'on': on, 'still': still, 'target': r.speed(), 'wheel': measured, 'c1': self.counts, 'c2': self.counts + 3, 'ct': now - 0.004,
            'power': min(1.0, self.wheel / self.top()), 'contacts': self.contacts, 'permit': r.permit(), 'blocker': self.blocker, 'open_t': self.open_t, 'trigger': p.trigger(), 'pad_ms': (now - p.packet_at()) * 1000, 'battery': volts,
            'top': min(2250, self.top()), 'pose_age': now - self.localized_at, 'pose_in': self.driven if self.localized else nan, 'loop_ms': (now - self.last_loop) * 1000, 'fault': r.fault, 'line': r.line(), 'table_saved': r.saved_id,
            'table_bad': r.table_problem, 'echo_id': r.echo_id, 'echo': r.echo}))
        self.last_loop = now

    def _fault(self):
        if not self.localized:
            return 'DRIVE INTO THE GARDEN CORNER, press MAIN'
        if self.fault:
            return self.fault
        old = self.now - self.localized_at > MAX_POSE_AGE or self.driven > MAX_POSE_INCHES
        return 'RELOCALIZE: GARDEN corner, press MAIN' if old and self.rules.step != 'SHOOT' else ''

    def _feed(self, permit, wheel, now):
        """the feed gate: open, a ball, shut until the wheel is back, open"""
        if self.known and self.known[0] <= now:
            self.dipped, self.gate_until = True, now + 0.05
        if self.dipped and now >= self.gate_until and abs(wheel - self.rules.speed()) <= 25:
            self.dipped = False
        go = permit and not self.dipped and self.rng.random() > 0.03
        if go and not self.blocker:
            self.open_t = now
            if self.contact_at is None and self.balls:
                self.contact_at = now + self.rng.uniform(0.15, 0.45)
        elif not go and self.blocker and self.contact_at and self.contact_at - now > 0.12:
            self.contact_at = None  # not past the blocker yet
        self.blocker = go

    # ---- the port's side

    def since(self, n):
        """the states after number n that are still in the ring"""
        return [self.ring[k] for k in range(-min(len(self.ring), max(0, self.n - n)), 0)]

    def hear(self, w):
        """a WANT of the laptop that has the place"""
        if w['session'] != self.session:
            return
        if self.waiting:
            w = {**w, 'stop': w['stop'] or self.waiting['stop'], 'eyes': w['eyes'] and self.waiting['eyes']}
        self.waiting = w

    def left(self):
        self.is_gone, self.waiting = True, None


# ---- real time, a socket

class Client:
    def __init__(self, sock, now):
        self.sock, self.since, self.heard, self.app = sock, now, now, ''
        self.buffer, self.out, self.closing = b'', b'', False


class Port:
    """ShotLink.java's thread and the clock of a hub: hub s = start + (1 + ppm) x laptop s. truth(t) is what the clock test wants"""

    def __init__(self, robot, port=PORT, ppm=40.0):
        self.robot, self.ppm = robot, ppm
        self.t0, self.h0 = perf_counter(), robot.now
        self.server = socket.create_server(('127.0.0.1', port))
        self.server.setblocking(False)
        self.port = self.server.getsockname()[1]
        self.clients, self.owner, self.sent, self.rx = [], None, 0, (0, 0.0)
        self.heard, self.wants, self.lock, self.closed = [], 0, threading.RLock(), False
        self.listening = True
        self.thread = threading.Thread(target=self._run, daemon=True, name='fake-robot')
        self.thread.start()

    def hub(self, t=None):
        return self.h0 + ((perf_counter() if t is None else t) - self.t0) * (1 + self.ppm * 1e-6)

    def offset(self, t):
        return self.hub(t) - t

    def close(self):
        self.closed = True
        self.thread.join(2)

    def _run(self):
        session = self.robot.session
        while not self.closed:
            readable = select.select([self.server, *(c.sock for c in self.clients)], [], [], 0.004)[0]
            with self.lock:
                self.robot.advance(self.hub())
                if not self.robot.running or self.robot.session != session:
                    session, self.rx = self.robot.session, (0, 0.0)
                    for c in list(self.clients):
                        self._drop(c)
                if self.server in readable:
                    s, _ = self.server.accept()
                    if not self.robot.running or not self.listening:
                        s.close()
                    else:
                        s.setblocking(False)
                        s.setsockopt(socket.IPPROTO_TCP, socket.TCP_NODELAY, 1)
                        self.clients.append(Client(s, perf_counter()))
                for c in list(self.clients):
                    if c.sock in readable and c in self.clients:
                        self._read(c)
                now = perf_counter()
                if self.owner:
                    self._states()
                for c in list(self.clients):
                    late = now - c.heard > 3 if c is self.owner else now - c.since > (5 if c.closing else 3)
                    if late or not self._write(c) or c.closing and not c.out:
                        self._drop(c)
        for c in list(self.clients):
            self._drop(c)
        self.server.close()

    def _drop(self, c):
        if c in self.clients:
            self.clients.remove(c)
        c.sock.close()
        if c is self.owner:
            self.owner = None
            self.robot.left()

    def _read(self, c):
        try:
            data = c.sock.recv(8192)
        except BlockingIOError:
            return
        except OSError:
            data = b''
        if not data:
            return self._drop(c)
        at = self.hub()
        if c.closing:
            return
        c.buffer += data
        if c.buffer.startswith(b'GET '):
            if c.buffer.endswith(b'\r\n\r\n'):
                body = write_state(self.robot.ring[-1][1], '', self.robot.ring[-1][0], at, 0, 0) if c.buffer.startswith(b'GET /state ') and self.robot.ring else b'fake robot\n'
                c.out, c.closing = b'HTTP/1.1 200 OK\r\nContent-Length: %d\r\nConnection: close\r\n\r\n' % len(body) + body, True
            return
        *lines, c.buffer = c.buffer.split(b'\n')
        for line in lines:
            w = read_want(line)
            if w is None or not self._hear(c, w, at):
                if not c.closing:
                    self._drop(c)
                return
        if len(c.buffer) > MAX_LINE:
            self._drop(c)

    def _hear(self, c, w, at):
        now = perf_counter()
        if self.owner and self.owner is not c:
            if not (w['app'] and w['app'] == self.owner.app) and now - self.owner.heard <= 3:
                c.out, c.closing = b'{"v":1,"busy":1}\n', True
                return False
            self._drop(self.owner)
        if self.owner is not c:
            self.owner, self.sent = c, self.robot.n
        c.app, c.heard, self.rx = w['app'], now, (w['seq'], at)
        self.wants += 1
        self.heard.append((at, w))
        self.robot.hear(w)
        return True

    def _states(self):
        for n, s in self.robot.since(self.sent):
            if len(self.owner.out) < 29000:
                self.sent = n
                self.owner.out += write_state(s, self.robot.session, n, self.hub(), *self.rx)

    def _write(self, c):
        try:
            if c.out:
                c.out = c.out[c.sock.send(c.out):]
            return True
        except BlockingIOError:
            return True
        except OSError:
            return False


# ---- simulated time, no socket

class Direct:
    """state, want, stop, go, clock, laptop, events, spans, records, link as shotcam.link.Robot. Laptop time starts at 0"""

    def __init__(self, robot, delay=(0.002, 0.012), ppm=40.0, seed=0):
        self.robot, self.delay, self.ppm, self.rng = robot, delay, ppm, random.Random(seed)
        self.t, self.h0, self.due = 0.0, robot.now, 0.0
        self.track, self.wish = Track(), Wish('direct')
        self.air, self.order, self.sent, self.rx, self.session = [], 0, 0, (0, 0.0), robot.session
        self.last = {'up': 0.0, 'down': 0.0}
        self.up, self._records = True, []

    def hub(self, t):
        return self.h0 + t * (1 + self.ppm * 1e-6)

    def _post(self, way, line):
        # one line can't overtake another
        at = self.last[way] = max(self.last[way], self.t + self.rng.uniform(*self.delay))
        self.order += 1
        heapq.heappush(self.air, (at, self.order, way, line))

    def cut(self):
        self.up, self.air = False, []
        self.robot.left()

    def join(self):
        self.up, self.sent = True, self.robot.n

    def advance(self, seconds, step=0.01):
        end = self.t + seconds
        while self.t < end - 1e-9:
            self.t = min(end, self.t + step)
            self.robot.advance(self.hub(self.t))
            if self.robot.session != self.session:
                self.session, self.sent, self.rx = self.robot.session, 0, (0, 0.0)
            if not self.up:
                continue
            if self.t >= self.due:
                self.due = self.t + 0.1
                self._send()
            for n, s in self.robot.since(self.sent):
                if n > self.sent:
                    self.sent = n
                    self._post('down', write_state(s, self.session, n, self.hub(self.t), *self.rx))
            while self.air and self.air[0][0] <= self.t:
                at, _, way, line = heapq.heappop(self.air)
                if way == 'up':
                    w = read_want(line[:-1])
                    self.rx = (w['seq'], self.hub(self.t))
                    if self.robot.running:
                        self.robot.hear(w)
                elif self.track.got(parse_state(line), self.t):
                    self._records.append(('state', self.t, line[:-1]))

    def _send(self):
        s = self.track.state
        line = self.wish.line(s.get('session', ''), s.get('tx', 0.0), self.t)
        self.track.sent(self.wish.seq, self.t)
        self._records.append(('want', self.t, line))
        self._post('up', line)

    def state(self):
        return self.track.fresh(self.t) if self.up else {}

    def want(self, d):
        taken, now = self.wish.set(d, self.track.state.get('session', '') if self.up else '', self.t)
        if now and self.up:
            self._send()
        return taken

    def stop(self):
        self.wish.stop()
        if self.up:
            self._send()

    def go(self):
        self.wish.go()

    def clock(self):
        return self.track.clock.at(self.t)

    def laptop(self, hub):
        return self.track.laptop(hub)

    def events(self):
        return self.track.events()

    def spans(self, burst):
        return self.track.spans(burst)

    def records(self):
        out, self._records = self._records, []
        return out

    def link(self):
        up = bool(self.state())
        return {'up': up, 'how': 'direct', 'why': '' if up else 'cable', 'say': '', 'age': self.track.age(self.t), 'bound': self.clock()[1], 'good': self.track.good, 'bad': 0, 'lost': self.track.lost, 'sent': self.wish.seq, 'late': 0}

    def close(self):
        self.stop()


if __name__ == '__main__':
    port = Port(FakeRobot(seed=random.randrange(1 << 30), mistakes=float(sys.argv[2]) if len(sys.argv) > 2 else 0.1), int(sys.argv[1]) if len(sys.argv) > 1 else PORT)
    said = ''
    while True:
        threading.Event().wait(0.2)
        if port.robot.rules.line() != said:
            said = port.robot.rules.line()
            print(f'{port.hub():.1f}', port.robot.rules.step, said, flush=True)
