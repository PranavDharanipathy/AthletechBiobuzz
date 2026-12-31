"""everything of DESIGN 10 and 12 that can go wrong, one function each, put on a rehearse/world.py World. They break the world, never the program.

SHOOTER   changes of the shooter or of the numbers: rehearse/fast.py's own faults, given to World(fault=...)
FIELD     put(world) -> hooks and settings on the full world
A fault that a World can't show says so in ELSEWHERE, with the test that has it."""
import math
from dataclasses import replace

import cv2
import numpy as np

from shotcam import geom

SHOOTER = ('slip', 'gain', 'hood', 'wear', 'three')  # fast.Robot changes itself between bursts
ELSEWHERE = {
    'odo, cam2, camdrift, labels, labels5, lost, bounce, shape, garbage': 'fast world, eval/gate.py S1',
    'port busy, no adb, two laptops, wrong OpMode': 'tests/test_link.py',
    'worker stuck, worker ended': 'tests/test_app.py (two real processes)',
    'table byte flip, table refused': 'tests/test_app.py, tests/test_link.py',
    'disk full, unknown exception': 'tests/test_app.py',
}


def at_shot(world, burst, ball, act):
    """act() once, when that ball of that burst has left"""
    done = []

    def hook(w):
        if not done and sum(l['burst_id'] == burst for l in w.launches) >= ball:
            done.append(1)
            act(w)
    world.hooks.append(hook)


def at_burst(world, burst, act):
    """act() once, when the robot is ready for that burst"""
    done = []

    def hook(w):
        s = w.track.state
        if not done and s.get('burst') == burst and s.get('step') == 'READY':
            done.append(1)
            act(w)
    world.hooks.append(hook)


def later(world, seconds, act):
    t, done = world.t + seconds, []

    def hook(w):
        if not done and w.t >= t:
            done.append(1)
            act(w)
    world.hooks.append(hook)


def pixels(world, change, when=lambda w: True):
    """change(picture BGR, t) -> picture, packed again like the camera does"""
    before = world.spoil

    def spoil(jpeg, t):
        if before:
            jpeg = before(jpeg, t)
        if not when(world):
            return jpeg
        im = change(cv2.imdecode(np.frombuffer(jpeg, np.uint8), cv2.IMREAD_COLOR), t)
        return cv2.imencode('.jpg', im, [cv2.IMWRITE_JPEG_QUALITY, 92, cv2.IMWRITE_JPEG_SAMPLING_FACTOR, cv2.IMWRITE_JPEG_SAMPLING_FACTOR_422])[1].tobytes()
    world.spoil = spoil


# ---- the cable, the hub, the camera

def cable_out(w):
    def cut(w):
        w.cut()
        later(w, 4, lambda w: w.join())
    at_shot(w, 2, 2, cut)


def camera_frozen(w):
    at_shot(w, 2, 2, lambda w: setattr(w, 'frozen_until', w.t + 3))


def driver_hub_lost(w):
    at_shot(w, 2, 2, lambda w: w.fake.lose_driver_hub(3))


def opmode_restart(w):
    at_shot(w, 3, 2, lambda w: w.fake.stop(again=3))


def loop_hangs(w):
    at_shot(w, 2, 1, lambda w: w.fake.hang(.4))


def battery_low(w):
    at_burst(w, 3, lambda w: setattr(w.fake, 'volts', 10.2))


# ---- the place

def laptop_bumped(w, inches=2.0, burst=3):
    def bump(w):
        a = w.rng_w.uniform(0, 2 * math.pi)
        c = w.pose.camera + inches * np.array([math.cos(a), math.sin(a), .2])
        turn = np.radians(w.rng_w.normal(0, .8, 2))
        z = w.pose.R[2] + turn[0] * w.pose.R[0] + turn[1] * w.pose.R[1]
        R, t = geom.look_at(c, c + z)
        w.moved(replace(w.pose, R=R, t=t))
    at_shot(w, burst, 2, bump)


def laptop_nudged(w):
    """touched twice: .8 in and a little turn after the first burst, 1 in while the second ball of burst 3 flies"""
    def nudge(inches):
        a = w.rng_w.uniform(0, 2 * math.pi)
        c = w.pose.camera + inches * np.array([math.cos(a), math.sin(a), 0])
        turn = np.radians(w.rng_w.normal(0, .3, 2))
        R, t = geom.look_at(c, c + w.pose.R[2] + turn[0] * w.pose.R[0] + turn[1] * w.pose.R[1])
        w.moved(replace(w.pose, R=R, t=t))
        w.nudges = [*getattr(w, 'nudges', []), (round(w.t, 2), inches)]
    done = []

    def between(w):
        if not done and w.launches and not w.shots and w.t > w.launches[-1]['t0'] + 6:
            done.append(1)
            nudge(.8)
    w.hooks.append(between)
    at_shot(w, 3, 2, lambda w: nudge(1.0))


def hive_misplaced(w):
    """the whole HIVE stands 2 in beside its marks: the robot aims at where it should be"""
    w.fake.error = [w.fake.error[0] + 2.0, w.fake.error[1], w.fake.error[2]]
    off = np.array([2.0, 0, 0])

    def keep(w):
        # odometry is told the field's truth in the corner; the HIVE isn't part of it
        if w.fake.localized and not getattr(w, 'misplaced', False):
            w.misplaced = True
            w.fake.error = [w.fake.error[0] + off[0], w.fake.error[1], w.fake.error[2]]
    w.hooks.append(keep)


def parks_edge(w):
    """counting seed 3, 12-31: just out of the robot's 30 to 75 in though within 4 in of the stop, at the nearest and the farthest stop, the first time each"""
    p, pick, done = w.fake.person, w.fake.person.pick, set()

    def off(burst):
        pick(burst)
        d = w.fake.wish['dist']
        side = 1 if d >= 71.5 else -1 if d <= 33.5 else 0
        if side and side not in done:
            p.spot = (75.4 if side > 0 else 29.6) - d

    def stood(w):
        f = w.fake
        if f.localized and f.speed < .1 and f.wish and abs(f.believed_dist() - f.wish['dist']) <= 4 and not 30 <= f.believed_dist() <= 75:
            done.add(1 if f.believed_dist() > 75 else -1)
        elif f.localized and f.speed < .1 and p.goal is None and p.next is None and f.rules.step == 'DRIVE' and f.wish and 1 not in done and f.wish['dist'] >= 71.5 and abs(f.believed_dist() - f.wish['dist']) <= 4:
            x, y = f.turret_xy(True)  # odometry walks up to 1 in on the way: put where the case is
            k = 75.4 / f.believed_dist() - 1
            f.x, f.y = f.x + k * (x - f.aim[0]), f.y + k * (y - f.aim[1])
    p.pick = off
    w.hooks.append(stood)


def parks_off(w):
    """the driver always parks 3 to 3.9 in beside the stop, just inside what page and robot accept"""
    p, pick = w.fake.person, w.fake.person.pick

    def off(burst):
        pick(burst)
        p.spot = p.rng.choice([-1, 1]) * p.rng.uniform(3.0, 3.9)
    p.pick = off


def parks_off_hub(w):
    """the same driver, who does what the Driver Hub says when page and hub differ"""
    parks_off(w)
    w.by_hub = True


def robot_lost(w):
    """odometry jumps 5 in at the third stop"""
    at_burst(w, 3, lambda w: setattr(w.fake, 'error', [w.fake.error[0] + 3.5, w.fake.error[1] - 3.5, w.fake.error[2]]))


def tips_early(w):
    """something heavy lies in the CELL: it goes over on the 5th ball instead of the 8th"""
    def load(w):
        if not getattr(w, 'heavy', False) and w.launches:
            w.heavy = True
            up = np.asarray([geom.aim_point(geom.opening('red', 'scoring', 30.0))])
            w.rest = [*w.rest, *(up[0] + [x, -9.0, -5.0] for x in (-6, -3, 0, 3))]
    w.hooks.append(load)


# ---- the picture

def person_in_front(w):
    """somebody walks through the middle of the picture during the 2nd and 5th burst"""
    def walk(im, t):
        x = int((t * 420) % 2400) - 240
        cv2.rectangle(im, (x, 330), (x + 210, 1079), (62, 48, 44), -1)
        cv2.circle(im, (x + 105, 270), 80, (104, 132, 176), -1)
        return im
    pixels(w, walk, lambda w: bool(w.shots) and w.launches[-1]['burst_id'] in (2, 5))


def cropped(w):
    """Windows' framing zooms in after the first stop"""
    def zoom(im, t):
        h, k = im.shape[:2], 1.12
        return cv2.warpAffine(im, np.float32([[k, 0, (1 - k) * h[1] / 2], [0, k, (1 - k) * h[0] / 2]]), (h[1], h[0]))
    on = []

    def begun(w):
        if not on and w.launches and not w.shots:
            on.append(w.t)
            w.view = lambda px: px * 1.12 - .12 * np.array([960, 540])  # the person clicks in the cropped picture
        return bool(on)  # it stays: framing doesn't let go while balls fly
    pixels(w, zoom, begun)


def cropped_kept(w):
    """the same, and the person can't find the Windows setting: presses Try again and goes on with the cropped picture"""
    w.keeps = True
    cropped(w)


def lamp_off(w):
    at_burst(w, 3, lambda w: setattr(w, 'dim', .45))


def copies(w):
    w.copy = .12


def gaps(w):
    w.drop = .15


def gaps_burst(w):
    """a quarter of the pictures is lost while burst 3 flies, none before or after"""
    def some(w):
        w.drop = .25 if w.fake.rules.burst == 3 and w.track.state.get('step') == 'SHOOT' else 0.0
    w.hooks.append(some)


def late_stamps(w):
    w.jitter = .012


def row_time(w):
    """the program's prior is 20 ms: here it's 30"""
    w.pose = replace(w.pose, cal=replace(w.pose.cal, row_s=.030))
    w.player.cam['readout'] = .030


# ---- the shooter

def _slow_wheel(w, steps):
    real = w.fake._wheel

    def wheel(dt):
        r = w.fake.rules
        if r.wish_burst != 3 or r.step not in steps:
            return real(dt)
        speed = r.speed
        r.speed = lambda: speed() - 130
        try:
            real(dt)
        finally:
            del r.speed
    w.fake._wheel = wheel


def wheel_low(w):
    """the wheel sags 130 ticks/s as soon as burst 3 is shot; the feed gate does with it what it does"""
    _slow_wheel(w, ('SHOOT',))


def wheel_weak(w):
    """for 40 s the wheel doesn't come within 130 ticks/s of burst 3's speed: the robot can't get ready and has to say why"""
    _slow_wheel(w, ('DRIVE', 'AIM', 'READY', 'SHOOT'))
    weak, seen = w.fake._wheel, []

    def wheel(dt):
        if w.fake.rules.wish_burst == 3 and w.fake.rules.step == 'AIM' and not seen:
            seen.append(w.fake.now)
        if seen and w.fake.now - seen[0] > 40:  # belts put right
            r, was = w.fake.rules, w.fake.rules.wish_burst
            r.wish_burst = -1
            try:
                return weak(dt)
            finally:
                r.wish_burst = was
        weak(dt)
    w.fake._wheel = wheel


def guess_far(w):
    """every ball leaves 15 % slower than the program expects before it saw one"""
    w.bot.g *= .85


def bounce_out(w):
    w.fake.odometry = 1.0
    import balls
    old = w.fly

    def fly():
        real = balls.burst

        def often(shots, *a, **k):
            r = np.random.default_rng([w.seed, 43, len(w.launches)])
            return real(shots, *a, fates=['bounce' if np.random.default_rng([w.seed, 44, round(1000 * s['t0'])]).random() < .3 else None for s in shots], **k)
        balls.burst = often
        try:
            old()
        finally:
            balls.burst = real
    w.fly = fly


FIELD = {f.__name__: f for f in (cable_out, camera_frozen, driver_hub_lost, opmode_restart, loop_hangs, battery_low, laptop_bumped, laptop_nudged, hive_misplaced, parks_edge, parks_off, parks_off_hub, robot_lost, tips_early,
                                 person_in_front, cropped, cropped_kept, lamp_off, copies, gaps, gaps_burst, late_stamps, row_time, wheel_low, wheel_weak, guess_far, bounce_out)}


def put(world, name):
    if name in FIELD:
        FIELD[name](world)
    elif name not in SHOOTER and name != 'none':
        raise ValueError(name + ': ' + next((v for k, v in ELSEWHERE.items() if name in k), 'no such fault'))
    return world
