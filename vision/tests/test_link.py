"""The link against the fake robot, bad cables and a made-up adb server. No real robot, no real adb. SHOT_TRACES=10000 for the long comparison with the Java."""
import os
import random
import socket
import threading
import time
import unittest
from unittest import mock

from rehearse import traces
from rehearse.lines import read_want, write_state
from rehearse.robot import Direct, FakeRobot, Port
from rehearse.wire import FakeAdb, Proxy
from shotcam import link
from shotcam.link import SAY, Adb, Clock, Robot, Track, Wish, parse_state, replay

SPEED = {33: 1960, 36: 1690, 45: 1468, 54: 1440, 66: 1477, 72: 1507}


def at_the_spot(seed=1, dist=45, **kw):
    """a robot that stands right, loaded, wheel up: shoots about 2 s after the first wish"""
    r = FakeRobot(seed=seed, quick=0.05, **kw)
    r.x, r.y, r.h = r.person.stand(dist, 'left')
    r.error, r.localized, r.localized_at, r.balls, r.wheel, r.person.todo = [0.3, -0.2, 0.1], True, r.now, 4, SPEED[dist], 'work'
    return r


class App:
    """the smallest app: wishes one burst after the other, says it is seen when the truth has 4 balls down"""

    def __init__(self, robot, truth, dists=(45,)):
        self.robot, self.truth, self.dists = robot, truth, dists
        self.eyes, self.on, self.events, self.done = 1, True, [], 0

    def wish(self, **more):
        s = self.robot.state()
        self.events += self.robot.events()
        self.done = sum(e['kind'] == 'burst_end' and e['why'] == 'all seen' for e in self.events)
        if not s:
            return False
        t = self.truth
        burst = int(s['spent']) + 1
        if s['step'] == 'SHOOT':
            mine = [b for b in t.launches if b['burst'] == s['burst'] and b['session'] == s['session']]
            burst = 0 if len(mine) >= 4 and t.now - mine[-1]['hub'] > 0.9 else int(s['burst'])
        dist = self.dists[self.done % len(self.dists)]
        return self.robot.want({'session': s['session'], 'eyes': self.eyes, 'burst': burst, 'balls': 4, 'dist': dist, 'speed': SPEED[dist], 'side': 'left', 'l1': 'GO', **more})

    def run(self):
        while self.on:
            self.wish()
            time.sleep(0.05)

    def start(self):
        threading.Thread(target=self.run, daemon=True).start()
        return self


class RobotsOwnCode(unittest.TestCase):
    """the fake robot's rules and lines are the Java's"""

    def setUp(self):
        if not traces.tools():
            self.skipTest('no javac here: the copy is NOT compared with the Java')

    def test_rules(self):
        n = int(os.environ.get('SHOT_TRACES', 400))
        seen, bad = traces.compare(n)
        self.assertEqual(bad, [])
        for k in ('SHOOT', 'JUDGE', 'DONE', 'FAULT', 'end: all seen', 'end: trigger let go', 'end: laptop silent or unplugged', 'end: Driver Hub or gamepad lost', 'end: the robot moved', 'end: turret off the aim'):
            self.assertGreater(seen[k], 0, k)

    def test_a_wrong_copy_is_noticed(self):
        with mock.patch('rehearse.camera_burst.WANT_SECONDS', 0.42):
            self.assertGreater(len(traces.compare(100)[1]), 0)

    def test_lines(self):
        bad, understood = traces.wire(4000)
        self.assertEqual(bad, [])
        self.assertGreater(understood, 1000)


class RobotsOwnSocket(unittest.TestCase):
    def test_all_of_it(self):
        """link.py against the Java ShotLink, ShotWire and CameraBurst: a burst, a cable out, a table. Both clocks are this PC's, so the true offset is 0"""
        if not traces.tools():
            self.skipTest('no javac here: link.py is NOT tried against the Java')
        with socket.create_server(('127.0.0.1', 0)) as s:
            port = s.getsockname()[1]
        p = traces.real_link(port, 60)
        proxy = Proxy(port)
        r = Robot(ways=[('127.0.0.1', proxy.port)])
        why, table, shot, back, cut = [], {}, None, None, None
        t0 = time.perf_counter()
        try:
            while time.perf_counter() - t0 < 45:
                s = r.state()
                if s:
                    off, bound = r.clock()
                    self.assertFalse(abs(off) > bound)
                    back = back or (time.perf_counter() - cut if cut else None)
                    shot = (shot or time.perf_counter()) if s['step'] == 'SHOOT' else None
                    r.want({'session': s['session'], 'eyes': 1, 'burst': 0 if shot and time.perf_counter() - shot > 1 else s['burst'] if shot else s['spent'] + 1, 'balls': 4, 'dist': 45, 'speed': 1468, 'l1': 'say "x"', **table})
                    if shot and len(why) == 1 and not cut:
                        proxy.cut()
                        cut = time.perf_counter()
                    if len(why) == 2:
                        table = {'d': [33 + 1.5 * k for k in range(27)], 's': [1430 + 0.55 * (1.5 * k - 17) ** 2 for k in range(27)], 'table_id': 1, 'ok': 1, 'echo_ok': int(len(s['echo']) == 79 or bool(table.get('echo_ok')))}
                    if s['table_saved'] == 1:
                        break
                why += [e['why'] for e in r.events() if e['kind'] == 'burst_end']
                time.sleep(0.02)
        finally:
            r.close()
            proxy.close()
            p.terminate()
            p.communicate()
        self.assertEqual(why[:2], ['all seen', 'laptop silent or unplugged'])
        self.assertLess(back, 3)
        self.assertEqual(s.get('table_saved'), 1)
        self.assertEqual(r.track.bad, 0)


class ClockTest(unittest.TestCase):
    def run_clock(self, seed, delays, ppm, minutes=10):
        rng, c, worst, bounds = random.Random(seed), Clock(), 0.0, []
        t, true = 0.0, lambda t: 812.4 + ppm * 1e-6 * t
        while t < minutes * 60:
            t += 0.1
            c.not_more(t, true(t) + delays(rng))
            for _ in range(3):
                q = t + rng.random() * 0.1
                c.not_less(q, true(q) - delays(rng))
            if t > 3:
                off, bound = c.at(t)
                self.assertLessEqual(abs(off - true(t)), bound, (t, seed))
                if t > 20:
                    worst = max(worst, abs(off - true(t)))
                    bounds.append(bound)
        return worst, max(bounds)

    def test_bound_holds(self):
        for k, ppm in enumerate((-180, -60, 0, 60, 180)):
            with self.subTest(ppm=ppm):
                err, bound = self.run_clock(k, lambda r: 0.001 + r.expovariate(1 / 0.002) + (0.05 if r.random() < 0.02 else 0), ppm)
                self.assertLess(err, 0.002)
                self.assertLess(bound, 0.006)
                err, bound = self.run_clock(k, lambda r: r.random() * 0.06, ppm)
                self.assertLess(err, 0.006)
                self.assertLess(bound, 0.02)

    def test_one_sided_delay_stays_in_the_bound(self):
        c = Clock()
        for k in range(600):
            c.not_more(k * 0.1, 5 + 0.03)
            c.not_less(k * 0.1, 5 - 0.001)
        off, bound = c.at(60)
        self.assertLessEqual(abs(off - 5), bound)
        self.assertLess(bound, 0.017)

    def test_nothing_known(self):
        self.assertEqual(Clock().at(1.0)[1], float('inf'))


def states(n=5, session='a', start=1, **kw):
    r = at_the_spot()
    r.session = session
    r.advance(r.now + 0.5)
    s = r.ring[-1][1]
    return [parse_state(write_state({**s, 't': 10 + 0.03 * (start + k), **kw}, session, start + k, 10.005 + 0.03 * (start + k), 0, 0)[:-1]) for k in range(n)]


class TrackTest(unittest.TestCase):
    def test_broken_lines(self):
        good = write_state(at_the_spot_state(), 'abc', 5, 11.0, 0, 0)[:-1]
        self.assertTrue(parse_state(good))
        for bad in (b'', b'{', b'[]', b'5', good[:-1], good.replace(b'"v":1', b'"v":2'), good.replace(b'"t":', b'"T":'), good.replace(b'"burst":0', b'"burst":null'), good.replace(b'"session":"abc"', b'"session":""'),
                    good.replace(b'"n":5', b'"n":"5"'), good.replace(b'"echo":[]', b'"echo":["a"]'), b'\xff' + good, good.replace(b'"n":5', b'"n":NaN'), good.replace(b'"n":5', b'"n":true')):
            self.assertIsNone(parse_state(bad), bad[:60])

    def test_null_is_nan(self):
        s = parse_state(write_state({**at_the_spot_state(), 'dist': float('nan')}, 'abc', 5, 11.0, 0, 0)[:-1])
        self.assertNotEqual(s['dist'], s['dist'])

    def test_repeated_and_late_lines(self):
        tr, s = Track(), states(4)
        took = [tr.got(dict(x), 1 + 0.03 * k) for k, x in enumerate([s[0], s[1], s[1], s[0], s[2], s[3]])]
        self.assertEqual(took, [True, True, False, False, True, True])

    def test_one_garbled_session_is_no_restart(self):
        tr, a, b = Track(), states(6), states(6, 'b')
        for k, x in enumerate([a[0], a[1], b[2], a[3], a[4]]):
            tr.got(x, 1 + 0.03 * k)
        self.assertEqual(tr.state['session'], 'a')
        self.assertEqual([e['kind'] for e in tr.events()], ['session'])
        tr.got(b[0], 2)
        tr.got(b[1], 2.03)
        self.assertEqual(tr.state['session'], 'b')

    def test_restart_in_a_burst(self):
        tr = Track()
        for k, x in enumerate(states(3, step='SHOOT', burst=4, blocker=1, open_t=10.02) + states(3, 'b')):
            tr.got(x, 1 + 0.03 * k)
        e = tr.events()
        self.assertEqual([(x['kind'], x['session']) for x in e], [('session', 'a'), ('burst_start', 'a'), ('open', 'a'), ('shut', 'a'), ('burst_end', 'a'), ('session', 'b')])
        self.assertIn('started again', e[4]['why'])

    def test_a_number_that_never_fits_is_believed_in_the_end(self):
        tr = Track()
        for x in states(3):
            tr.got(x, 1.0)
        tr.state['tx'] = tr.state['t'] = 1e9
        took = [tr.got(x, 1.1) for x in states(8, start=10)]
        self.assertEqual(took, [False] * 4 + [True] * 4)

    def test_a_whole_burst_in_a_gap(self):
        tr = Track()
        seq = states(2, step='READY', burst=3) + states(2, start=300, step='SETTLE', burst=3, spent=3, end='all seen', open_t=12.0)
        for x in seq:
            tr.got(x, x['tx'])
        e = [(x['kind'], x.get('sure')) for x in tr.events() if x['kind'] != 'step']
        self.assertIn(('burst_start', False), e)
        self.assertIn(('burst_end', False), e)
        self.assertEqual(e.count(('open', False)), 1)


def at_the_spot_state():
    r = at_the_spot()
    r.advance(r.now + 0.2)
    return r.ring[-1][1]


class WishTest(unittest.TestCase):
    D = {'session': 'a', 'eyes': 1, 'burst': 3, 'balls': 4, 'dist': 54, 'speed': 1455.12345}

    def test_the_line(self):
        w = Wish('me')
        self.assertEqual(w.set(self.D, 'a', 1.0)[0], True)
        q = read_want(w.line('a', 812.40987, 1.05)[:-1])
        self.assertEqual((q['session'], q['app'], q['seq'], q['seen'], q['eyes'], q['stop'], q['burst'], q['balls'], q['dist'], q['speed']), ('a', 'me', 1, 812.40987, True, False, 3, 4, 54, 1455.123))

    def test_eyes_run_out_when_the_app_hangs(self):
        w = Wish()
        w.set(self.D, 'a', 1.0)
        self.assertTrue(read_want(w.line('a', 1, 1.29)[:-1])['eyes'])
        q = read_want(w.line('a', 1, 1.31)[:-1])
        self.assertEqual((q['eyes'], q['burst']), (False, 3))
        q = read_want(w.line('a', 1, 7)[:-1])
        self.assertNotEqual(q['speed'], q['speed'])

    def test_a_short_stop_or_blind_moment_is_not_lost(self):
        w = Wish()
        w.set({**self.D, 'eyes': 0}, 'a', 1.0)
        w.set(self.D, 'a', 1.001)
        self.assertEqual([read_want(w.line('a', 1, 1.01)[:-1])['eyes'] for _ in range(2)], [False, True])
        w.stop()
        w.go()
        self.assertEqual([read_want(w.line('a', 1, 1.01)[:-1])['stop'] for _ in range(2)], [True, False])
        w.stop()
        self.assertTrue(w.set({**self.D, 'stop': 0}, 'a', 1.0)[0])
        self.assertEqual([read_want(w.line('a', 1, 1.01)[:-1])['stop'] for _ in range(3)], [True] * 3)
        line = w.line('a', 1, 1.01)
        w.go()
        w.unsent(line)
        self.assertTrue(read_want(w.line('a', 1, 1.01)[:-1])['stop'])

    def test_a_stop_uses_up_no_new_numbers(self):
        r = at_the_spot()
        d = Direct(r)
        app = App(d, r)
        while r.rules.step != 'SHOOT':
            app.wish()
            d.advance(0.05)
        d.stop()
        for _ in range(100):
            app.wish()
            d.advance(0.05)
        self.assertEqual((r.rules.spent, r.rules.speed(), r.ends[0][2]), (1, 0, 'STOP on the laptop'))
        d.go()
        while r.rules.step != 'SHOOT':
            app.wish()
            d.advance(0.05)
        self.assertEqual(r.rules.burst, 2)

    def test_nothing_goes_to_another_start(self):
        w = Wish()
        self.assertFalse(w.set({**self.D, 'session': 'old'}, 'a', 1.0)[0])
        w.set(self.D, 'a', 1.0)
        q = read_want(w.line('b', 1, 1.01)[:-1])
        self.assertEqual((q['eyes'], q['burst'], q['speed'] == q['speed']), (False, 0, False))

    def test_nonsense_is_refused_here(self):
        w = Wish()
        for bad in ({'speed': float('nan')}, {'dist': float('inf')}, {'burst': 1.5}, {'burst': -1}, {'d': [33, 36], 's': [1500]}, {'typo': 1}, {'d': [1.0] * 41, 's': [1.0] * 41}):
            with self.assertRaises(ValueError):
                w.set({**self.D, **bad}, 'a', 1.0)
        w.set({**self.D, 'l1': 'é\n"x"\\' + 'y' * 99, 'd': [33 + k for k in range(40)], 's': [2222.25] * 40, 'shots': '54.0:1440.0:0:4:0:0:0;' * 90}, 'a', 1.0)
        line = w.line('a', 123456.654321, 1.0)
        self.assertLessEqual(len(line), 4097)
        q = read_want(line[:-1])
        self.assertEqual((q['l1'][:7], len(q['l1']), len(q['d'])), ('??"x"\\y', 60, 40))


class FastSessions(unittest.TestCase):
    def test_link_and_truth_agree(self):
        """made-up people making mistakes: what the link says happened is what happened"""
        for seed in range(4):
            with self.subTest(seed=seed):
                r = FakeRobot(seed=seed, mistakes=0.6, quick=0.4)
                d = Direct(r, delay=(0.001, 0.06), seed=seed)
                app = App(d, r, (45, 66, 36, 54))
                while d.t < 160:
                    app.wish()
                    d.advance(0.05)
                ends = [(e['burst'], e['why']) for e in app.events if e['kind'] == 'burst_end']
                truth = [(b, w) for _, b, w in r.ends]
                self.assertGreaterEqual(len(ends), 3)
                self.assertEqual(ends, truth[:len(ends)])
                self.assertEqual(len({b for b, _ in ends}), len(ends))
                off, bound = d.clock()
                self.assertLessEqual(abs(off - (d.hub(d.t) - d.t)), bound)
                for b in r.launches:
                    if not b['permit']:
                        self.assertLess(b['hub'] - max(t for t, _, _ in r.ends if t <= b['hub']), 0.121)
                for burst in {b['burst'] for b in r.launches[:-4]}:
                    # every ball left while the link says the blocker was open, or right after
                    spans = d.spans(burst)
                    for b in (b for b in r.launches if b['burst'] == burst):
                        t = d.laptop(b['hub'])
                        self.assertTrue(any(o - 0.03 <= t <= c + 0.16 for o, c, _ in spans), (burst, t, spans))

    def test_restarts_and_lost_driver_hub(self):
        r = FakeRobot(seed=3, quick=0.3)
        d = Direct(r)
        app = App(d, r)
        said = []
        while d.t < 260:
            app.wish()
            d.advance(0.05)
            if r.rules.step == 'SHOOT' and r.launches and r.launches[-1]['burst'] == r.rules.burst:
                k = len(said) % 4
                if len(said) < 8 and (not said or d.t - said[-1] > 8):
                    said.append(d.t)
                    [lambda: r.lose_driver_hub(1.0), lambda: r.stop(again=2.0), lambda: r.lose_driver_hub(3.0), lambda: r.lose_pad(1.0)][k]()
        self.assertEqual(len(said), 8)
        self.assertEqual(len(r.sessions), 5)
        sessions = {s for _, s in r.sessions}
        self.assertEqual({e['session'] for e in app.events if e['kind'] == 'session'}, sessions)
        self.assertGreaterEqual(app.done, 2)

    def test_replay_gives_the_same(self):
        r = FakeRobot(seed=9, quick=0.3)
        d = Direct(r, delay=(0.001, 0.06))
        app = App(d, r)
        while app.done < 2 and d.t < 200:
            app.wish()
            d.advance(0.05)
        self.assertEqual(app.done, 2)
        t = replay(d.records())
        self.assertEqual(repr(t.bursts), repr(d.track.bursts))
        self.assertEqual(t.clock.at(d.t), d.clock())
        self.assertEqual(repr(t.state), repr(d.track.state))

    def test_table_is_echoed_and_saved(self):
        r = at_the_spot()
        d = Direct(r)
        app = App(d, r)
        knots = [33 + 1.5 * k for k in range(27)]
        table = {'d': knots, 's': [1430 + 0.55 * (x - 50) ** 2 for x in knots], 'table_id': 1, 'ok': 1}
        echo = None
        for _ in range(60):
            app.wish(burst=0, **table, echo_ok=1 if echo else 0)
            d.advance(0.05)
            echo = echo or d.state()['echo']
        self.assertEqual(len(echo), 79)
        for k, x in enumerate(knots):
            self.assertAlmostEqual(echo[3 * k], table['s'][k], delta=0.06)
        self.assertEqual((d.state()['table_saved'], d.state()['step']), (1, 'DONE'))
        self.assertIn('table_saved', [e['kind'] for e in app.events + d.events()])


    def test_a_bad_table_is_refused(self):
        r = at_the_spot()
        d = Direct(r)
        app = App(d, r)
        knots = [33 + 1.5 * k for k in range(27)]
        good = [1430 + 0.55 * (x - 50) ** 2 for x in knots]
        for id, (s, why) in enumerate((([*good[:20], good[20] - 300, *good[21:]], 'go down again'), ([*good[:5], 5000, *good[6:]], '800-2250'), (good[:1] * 2, '')), 1):
            for _ in range(8):
                app.wish(burst=0, d=knots[:len(s)], s=s, table_id=id, ok=1, echo_ok=id if why else 0)
                d.advance(0.05)
            self.assertIn(why, d.state()['table_bad'])
            self.assertEqual((d.state()['table_saved'], len(d.state()['echo'])), (0, 0 if why else 79))
        self.assertEqual(sum(e['kind'] == 'table_bad' for e in app.events + d.events()), 2)


class Live(unittest.TestCase):
    """real sockets, real time"""

    def rig(self, seed=1, **wire):
        self.port = Port(at_the_spot(seed), 0)
        self.proxy = Proxy(self.port.port, **wire)
        self.robot = Robot(ways=[('127.0.0.1', self.proxy.port)])
        self.app = App(self.robot, self.port.robot).start()
        self.addCleanup(self.port.close)
        self.addCleanup(self.proxy.close)
        self.addCleanup(self.robot.close)
        self.addCleanup(lambda: setattr(self.app, 'on', False))
        return self.port.robot

    def until(self, what, seconds=12.0, why=''):
        t = time.perf_counter()
        while not (v := what()):
            if time.perf_counter() - t > seconds:
                self.fail(f'{why or "waited"} {seconds} s: {self.robot.link()} {self.port.robot.rules.step} {self.port.robot.rules.line()}')
            time.sleep(0.001)
        return time.perf_counter() - t

    def shooting(self, r):
        self.until(lambda: r.rules.permit(), why='never shot')
        time.sleep(0.3)
        self.assertTrue(r.rules.permit())

    def shut_after(self, r, cause, limit):
        self.shooting(r)
        burst, balls = r.rules.burst, None
        cause()
        took = self.until(lambda: not r.rules.permit(), 3)
        self.assertLess(took, limit)
        n = len([b for b in r.launches if b['burst'] == burst])
        time.sleep(0.4)
        self.assertLessEqual(len([b for b in r.launches if b['burst'] == burst]), n + 1)
        self.assertGreaterEqual(r.rules.spent, burst)
        return took

    def test_a_burst_and_the_clock(self):
        r = self.rig()
        self.until(lambda: self.app.done >= 1, 15)
        t = time.perf_counter()
        off, bound = self.robot.clock()
        self.assertLessEqual(abs(off - self.port.offset(t)), bound)
        self.assertLess(bound, 0.01)
        self.assertEqual(self.robot.link()['bad'], 0)
        self.assertEqual(r.ends[0][2], 'all seen')

    def test_cable_out_and_in(self):
        r = self.rig()
        took = self.shut_after(r, self.proxy.cut, 0.2)
        self.assertGreater(took, 0)
        self.until(lambda: self.robot.link()['up'], 3)
        self.until(lambda: any(e['kind'] == 'burst_end' for e in self.app.events), 3)
        self.assertEqual([e['why'] for e in self.app.events if e['kind'] == 'burst_end'], ['laptop silent or unplugged'])
        self.assertIn('lost', [e['kind'] for e in self.app.events])
        self.until(lambda: self.app.done >= 1, 15)

    def test_silence_without_an_end(self):
        """laptop asleep, a cable that hangs: nothing closes"""
        r = self.rig()
        seen = []
        self.shut_after(r, lambda: self.proxy.mute(1.8), 0.5)
        t = time.perf_counter()
        while time.perf_counter() - t < 2.5:
            if s := self.robot.state():
                seen.append(self.port.hub() - s['tx'])
            time.sleep(0.001)
        # the lines that waited come all at once: never shown as if they were now
        self.assertLess(max(seen), 1.1)
        self.assertLess(seen[-1], 0.2)
        self.until(lambda: self.app.done >= 1, 15)

    def test_app_hangs(self):
        r = self.rig()
        self.shut_after(r, lambda: setattr(self.app, 'on', False), 0.55)
        self.assertEqual(r.ends[0][2], "the laptop doesn't see the HIVE")

    def test_blind_and_stop(self):
        r = self.rig()

        def blind():
            self.app.eyes = 0

        self.shut_after(r, blind, 0.25)
        self.app.eyes = 1
        self.shooting(r)
        self.shut_after(r, self.robot.stop, 0.15)
        self.assertEqual(r.ends[1][2], 'STOP on the laptop')
        n = len(r.launches)
        time.sleep(2)
        self.assertEqual((len(r.launches), r.rules.speed()), (n, 0))
        self.robot.go()
        self.shooting(r)

    def test_opmode_started_again(self):
        r = self.rig()
        self.shooting(r)
        old = self.robot.state()['session']
        with self.port.lock:
            r.stop(again=0.5)
        self.until(lambda: self.robot.state().get('session') not in (None, old), 5)
        self.assertFalse(self.robot.want({'session': old, 'eyes': 1, 'burst': 9, 'speed': 1468, 'dist': 45}))
        new = r.session
        self.assertTrue(all(w['session'] != new or w['burst'] == 1 for _, w in self.port.heard[-5:]))
        self.until(lambda: any(e['kind'] == 'burst_end' and 'started again' in e['why'] for e in self.app.events), 2)

    def test_garbled_doubled_late(self):
        """2 % of the pieces broken, 5 % twice, 60 ms jitter: it keeps coming back and never believes nonsense"""
        r = self.rig(jitter=0.06, garble=0.02, twice=0.05, seed=4)
        t0, down, longest = time.perf_counter(), None, 0.0
        while (now := time.perf_counter()) - t0 < 15:
            if self.robot.state():
                down = None
                off, bound = self.robot.clock()
                self.assertFalse(abs(off - self.port.offset(time.perf_counter())) > bound)
                self.assertIn(self.robot.state()['session'], [s for _, s in r.sessions])
            else:
                down = down or now
                longest = max(longest, now - down)
            time.sleep(0.01)
        self.assertLess(longest, 3)
        self.assertEqual({b['session'] for b in r.launches} - {s for _, s in r.sessions}, set())

    def test_busy_threads_next_to_it(self):
        """3 threads that never rest must not silence the sender"""
        self.rig()
        stop = threading.Event()

        def spin():
            while not stop.is_set():
                sum(k * k for k in range(2000))

        for _ in range(3):
            threading.Thread(target=spin, daemon=True).start()
        try:
            self.until(lambda: self.robot.state(), 5)
            n, t = self.robot.link()['sent'], time.perf_counter()
            time.sleep(3)
            self.assertGreater((self.robot.link()['sent'] - n) / (time.perf_counter() - t), 9)
        finally:
            stop.set()

    def test_close_says_stop(self):
        r = self.rig()
        self.shooting(r)
        self.robot.close()
        self.until(lambda: r.ends, 1)
        self.assertTrue(self.port.heard[-1][1]['stop'])


class Connecting(unittest.TestCase):
    """one sentence for every way it can fail"""

    def robot(self, adb, wifi=False):
        r = Robot(adb=Adb(adb.address if isinstance(adb, FakeAdb) else adb, may_start=False), wifi=lambda: wifi)
        self.addCleanup(r.close)
        return r

    def says(self, r, key, seconds=4.0):
        t = time.perf_counter()
        while r.link()['say'] != SAY.get(key, key):
            if time.perf_counter() - t > seconds:
                self.fail(f'{r.link()} instead of {key}')
            time.sleep(0.01)

    def adb(self, *devices, ports=None):
        a = FakeAdb(devices, ports)
        self.addCleanup(a.close)
        return a

    def port(self, **kw):
        p = Port(at_the_spot(), 0, **kw)
        self.addCleanup(p.close)
        return p

    def test_plugging_in_and_out(self):
        p, a = self.port(), self.adb()
        r = self.robot(a)
        self.says(r, 'cable')
        a.ports['HUB1'] = p.port
        t = time.perf_counter()
        a.set(('HUB1', 'device'))
        self.says(r, '')
        self.assertLess(time.perf_counter() - t, 1.5)
        self.assertEqual((r.link()['how'], r.link()['up']), ('usb', True))
        a.set()
        self.says(r, 'cable')
        a.set(('HUB1', 'device'))
        self.says(r, '')
        self.assertEqual({q.split(':')[0] + ':' + q.split(':')[1] for q in a.asked}, {'host:track-devices', 'host:transport', 'tcp:31666'})

    def test_what_adb_says(self):
        a = self.adb(('HUB1', 'unauthorized'))
        r = self.robot(a)
        self.says(r, 'unauthorized')
        a.set(('HUB1', 'offline'))
        self.says(r, 'offline')
        a.set(('HUB1', 'recovery'))
        self.says(r, "adb says 'recovery' about the robot: pull the cable, plug it in again")
        a.set(('HUB1', 'device'))
        self.says(r, 'opmode')
        a.set(('emulator-5554', 'device'))
        self.says(r, 'cable')

    def test_phone_next_to_the_robot(self):
        p = self.port()
        r = self.robot(self.adb(('PHONE', 'device'), ('HUB1', 'device'), ports={'HUB1': p.port}))
        self.says(r, '')

    def server(self, answer):
        s = socket.create_server(('127.0.0.1', 0))
        self.addCleanup(s.close)

        def serve():
            while True:
                try:
                    c, _ = s.accept()
                    c.recv(4096)
                    c.sendall(answer)
                    time.sleep(0.3)
                    c.close()
                except OSError:
                    return

        threading.Thread(target=serve, daemon=True).start()
        return s.getsockname()[1]

    def test_somebody_else_answers(self):
        for answer, key in ((b'HTTP/1.1 400 Bad Request\r\n\r\n', 'strange'), (b'', 'mute'), (b'{"v":1,"busy":1}\n', 'busy'), (b'x' * 40000, 'strange'), (b'{"v":2,"t":1}\n' * 60, 'strange')):
            with self.subTest(answer=answer[:20]):
                r = self.robot(self.adb(('HUB1', 'device'), ports={'HUB1': self.server(answer)}))
                self.says(r, key)
                self.assertFalse(r.state())
                r.close()

    def test_two_laptops(self):
        p = self.port()
        a = self.adb(('HUB1', 'device'), ports={'HUB1': p.port})
        first, second = self.robot(a), None
        self.says(first, '')
        second = self.robot(a)
        self.says(second, 'busy')
        time.sleep(1.2)
        self.assertTrue(first.link()['up'])
        first.close()
        self.says(second, '', 3)

    def test_same_program_gets_its_place_back(self):
        """the old connection hangs, the robot still believes in it"""
        p = self.port()
        a = socket.create_connection(('127.0.0.1', p.port))
        self.addCleanup(a.close)
        r = Robot(ways=[('127.0.0.1', p.port)])
        self.addCleanup(r.close)
        time.sleep(0.2)
        a.sendall(Wish(r.wish.app).line('', 0.0, 0.0))
        self.says(r, '', 3)

    def test_adb_ended_by_another_program(self):
        p = self.port()
        a = self.adb(('HUB1', 'device'), ports={'HUB1': p.port})
        r = self.robot(a)
        self.says(r, '')
        a.close()
        t = time.perf_counter()
        while r.link()['up']:
            self.assertLess(time.perf_counter() - t, 2)
            time.sleep(0.01)
        b = FakeAdb([('HUB1', 'device')], {'HUB1': p.port}, a.address[1])
        self.addCleanup(b.close)
        self.says(r, '', 4)

    def test_adb_is_started_once_and_hidden(self):
        with socket.create_server(('127.0.0.1', 0)) as s:
            address = s.getsockname()
        p, started = self.port(), []

        def popen(args, **kw):
            started.append((args, kw))
            if len(started) == 1:
                a = FakeAdb([('HUB1', 'device')], {'HUB1': p.port}, address[1])
                self.addCleanup(a.close)

        with mock.patch.object(link.subprocess, 'Popen', popen):
            r = Robot(adb=Adb(address, exe='C:/x/adb.exe'), wifi=lambda: False)
            self.addCleanup(r.close)
            self.says(r, '', 5)
        self.assertEqual([a for a, _ in started], [['C:/x/adb.exe', 'start-server']])
        if os.name == 'nt':
            self.assertEqual(started[0][1]['creationflags'], link.subprocess.CREATE_NO_WINDOW)

    def test_a_server_that_never_comes_is_not_started_again_and_again(self):
        with socket.create_server(('127.0.0.1', 0)) as s:
            address = s.getsockname()
        with mock.patch.object(link.subprocess, 'Popen') as popen:
            r = Robot(adb=Adb(address, exe='adb'), wifi=lambda: False)
            self.addCleanup(r.close)
            time.sleep(3.5)
            self.assertEqual(popen.call_count, 1)
        self.says(r, 'cable')

    def test_no_adb_at_all(self):
        with mock.patch.object(Adb, 'find', staticmethod(lambda: None)):
            r = Robot(adb=Adb(('127.0.0.1', 1)), wifi=lambda: False)
            self.addCleanup(r.close)
            self.says(r, 'no adb')

    def test_only_reads(self):
        """nothing in the module can change a robot"""
        text = open(link.__file__, encoding='utf-8').read()
        for word in ("'push'", "'install'", "'shell'", 'kill-server', 'shell:', 'exec:', 'sync:', 'reverse:', 'root:', 'reboot'):
            self.assertNotIn(word, text)


if __name__ == '__main__':
    unittest.main()
