"""The judge's own instruments: a wrong ruler here would pass bad work. No rendering in this file, matrix.py does that"""
import math
import sys
import unittest
from pathlib import Path

import numpy as np

VISION = Path(__file__).resolve().parents[1]
sys.path[:0] = [str(VISION), str(VISION / 'train')]
from eval import sim
from rehearse import fast, faults, matrix, world
from shotcam import geom
from shotcam.types import Table

OP = geom.opening('red', 'scoring', 30.0)


def bare(seed=1, fault='none'):
    """a World without its renderer"""
    w = world.World.__new__(world.World)
    w.bot, w.launches, w.seed = fast.Robot(seed, fault), [], seed
    return w


class Edge(unittest.TestCase):
    def test_how_far_inside(self):
        self.assertAlmostEqual(sim.clear(OP, 0, 1.0), 1.0)
        self.assertAlmostEqual(sim.clear(OP, 9.5, 4.0), OP.poly[1][0] - 9.5)  # the inner width is 20.06 in, not 20
        self.assertLess(sim.clear(OP, 0, -.5), 0)
        self.assertLess(sim.clear(OP, 11, 4), 0)
        self.assertTrue(math.isnan(sim.clear(OP, math.nan, 4)))


class Judge(unittest.TestCase):
    def test_agrees_with_the_flights_the_pictures_are_made_from(self):
        """P(in) of the ruler against balls.burst, the physics the camera sees: same robot, same speeds"""
        import balls
        w = bare(3)
        for d in (45., 60.):
            v = np.linspace(1250, 1750, 11)
            p = w.rate([d], v[None], n=400)[0]
            if p.max() < .5:
                continue
            mid = v[int(p.argmax())]
            aim, r = geom.aim_point(OP), np.random.default_rng(1)
            b, hit = w.bot, 0
            into = math.atan2(OP.N[1], OP.N[0]) + math.radians(float(fast.phi_of(d)) + 4)
            start = aim[:2] - d * np.array([math.cos(into), math.sin(into)])
            thin = b.k / balls.K
            for i in range(24):
                x = math.log(mid / 1500)
                s = mid * fast.SURF * math.exp(math.log(b.g) + b.s * x + b.q * x * x + b.later_gain * (i % 4 > 0) + b.sv * r.normal() + b.bump * math.exp(-.5 * ((d - b.bump_d) / 5) ** 2))
                q = balls.shot(start, aim[:2], s, hood=b.angle + b.angle_slope * 3 * x + b.sth * r.normal(), t0=0., z=b.z, cd=thin * b.cd, lift=thin * w.lift)
                hit += balls.burst([q], {'red': 30, 'blue': 30}, ('red', 'scoring'), np.random.default_rng(i), tip_at=0, seconds=1.4)['balls'][0]['outcome'] == 'in'
            lo, hi = fast.wilson(hit, 24)
            self.assertTrue(lo - .08 <= p.max() <= hi + .08, (d, mid, p.max(), hit / 24))

    def test_a_bad_table_is_called_bad(self):
        w = bare(4)
        d = np.arange(33, 72.1, 1.5)
        grid = np.exp(np.linspace(math.log(1150), math.log(fast.W_TOP), 60))
        best = grid[w.rate(d, np.tile(grid, (27, 1))).argmax(1)]
        good = w.judge(Table(d, best, best, best, 0.))
        bad = w.judge(Table(d, best * np.where(d == 54, .9, 1), best, best, 0.))
        self.assertGreater(good['worst'], .9)
        self.assertLess(bad['worst'], .5)
        self.assertEqual(bad['at'], 54)

    def test_silent_wrong(self):
        self.assertTrue(sim.silent(dict(passed=True, worst=.79)))
        self.assertFalse(sim.silent(dict(passed=True, worst=.80)))
        self.assertFalse(sim.silent(dict(passed=False, worst=.1)))


class Truth(unittest.TestCase):
    def test_truth_evidence_survives_the_session_file(self):
        import tempfile
        from types import SimpleNamespace
        from shotcam.session import Session
        from shotcam.types import Frame
        s = Session.new(tempfile.mkdtemp(), 'a')
        live = [Frame(700 + i, 8.1 + i / 30, 0., 'device', b'x') for i in range(12)]
        old = world.NOW[0]
        world.NOW[0] = SimpleNamespace(seed=1, seen=[dict(n=f.n, stamp=f.t, balls=[[0, 200. + 20 * i, 200., 10., 0., 14., 1., 0.]]) for i, f in enumerate(live)])
        try:
            s.save_frames('burst_001', live)
            back = s.frames('burst_001')
            ev = world.TruthEyes().evidence(back, (0, 0, 640, 480))
        finally:
            world.NOW[0] = old
            s.close()
        on = [max(ev.L[i, 47:54, int((200 + 20 * i) / 4) - 3:int((200 + 20 * i) / 4) + 4].ravel()) > 0 for i in range(12)]
        self.assertGreaterEqual(sum(on), 9)


class Idle(unittest.TestCase):
    def test_every_still_picture_has_its_own_noise_number(self):
        w = world.World.__new__(world.World)
        w.n, w.t, w.dim, w.rest, w.idle_key, w.player, seen = 7, 3.0, 1.0, [], None, object(), []
        w.tl = {'red': ([-1.0], [30.0]), 'blue': ([-1.0], [30.0])}
        w.film = lambda t, paths, tilt, n=None: (seen.append(n) or b'%d' % n, None)
        got = set()
        for _ in range(2 * world.IDLE - 2):
            got.add(w.still())
            w.n += 1
        self.assertEqual(len(set(seen)), world.IDLE)
        self.assertEqual(len(got), world.IDLE)


class Person(unittest.TestCase):
    def test_a_late_page_does_not_make_the_person_tip_twice(self):
        w = world.World.__new__(world.World)
        w.shots, w.rest, w.tip_at, w.back_at, w.t = [], [], None, None, 10.0
        w.tl, w.words = {'red': ([-1.0], [-30.0])}, 'TIP THE HIVE BACK'
        swings, last = 0, w.tl['red']
        for i in range(300):
            w.t = 10 + i / 30
            w.hand()
            if w.tl['red'] is not last:
                swings, last = swings + 1, w.tl['red']
                late = w.t + .5
            if swings and w.t > late:
                w.words = 'LOAD 4, then wait'
        self.assertEqual(swings, 1)
        self.assertGreater(w.deg('red', w.t), 29)

    def test_parked_just_beside_the_stop_the_driver_follows_the_page(self):
        """counting seed 3, 12-31: 75.0 in away, 72 wanted, nobody moved"""
        w = world.World.__new__(world.World)
        w.fake, w.shots, w.parked, w.t, w.by_hub = world.FakeRobot(seed=3, quick=.3), [], 0.0, 0.0, False
        f = w.fake
        while not f.localized or f.person.todo != 'work' or f.speed:
            f.advance(f.now + .1)
        x, y, h = f.person.stand(75.0, 'right')
        f.x, f.y, f.h, f.person.goal = x, y, h, None
        f.wish = dict(f.wish or {}, dist=72.0, side='right', burst=6, l1='', eyes=1, stop=0)
        for words, moves in (('LOAD 4, then wait', False), ('DRIVE TO 72 in. LOAD 4', True)):
            w.words = words
            for i in range(150):
                w.t += 1 / 30
                w.drive_again()
            self.assertEqual(f.person.goal is not None, moves, words)
        f.person.goal, w.words, there = None, 'Closer by 2 in', f.believed_dist()  # glare 10, 12-31: "Farther by 2 in", and nobody moved
        for i in range(150):
            w.t += 1 / 30
            w.drive_again()
        gx, gy, gh = f.person.goal
        f.x, f.y, f.h = gx, gy, gh
        self.assertAlmostEqual(f.believed_dist(), there - 2, delta=1.6)


class Faults(unittest.TestCase):
    def test_every_name_is_a_fault_or_says_where_it_is(self):
        with self.assertRaisesRegex(ValueError, 'fast world'):
            faults.put(None, 'camdrift')
        with self.assertRaises(ValueError):
            faults.put(None, 'nonsense')
        for f in faults.SHOOTER:
            fast.Robot(1, f)

    def test_the_rooms_name_real_lights(self):
        import isp_gpu
        self.assertEqual(len(matrix.ROOMS), 12)
        self.assertTrue({l for l, _ in matrix.ROOMS} <= set(isp_gpu.KINDS))

    def test_cameras_see_the_cell(self):
        for s in range(30):
            p = world.camera(np.random.default_rng(s))
            xy, _ = geom.project(p, geom.rim('red', 'scoring', 'opening', 30.0))
            self.assertTrue(((xy > 0) & (xy < [1920, 1080])).all(), s)


if __name__ == '__main__':
    unittest.main()
