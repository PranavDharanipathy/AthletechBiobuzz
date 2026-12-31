import math
import unittest
from dataclasses import replace

import numpy as np

from shotcam import geom, trust
from shotcam.trust import GREEN, RED, UNKNOWN, YELLOW
from shotcam.types import Burst
from tests import fakes

OP = geom.opening('red', 'scoring', 30.0)
STOPS = (45, 66, 36, 54, 72, 42)


def ball(n=0, **kw):
    r = np.random.default_rng(n)
    b = fakes.fake_ball(h=kw.pop('h', 7.6) + r.normal(0, .5), u=kw.pop('u', 0) + r.normal(0, .8), dist=kw.pop('dist', 45.0), t0=float(n))
    b.h_img = b.h + r.normal(0, .2)
    for k, v in kw.items():
        setattr(b, k, v)
    return b


def burst(i=0, d=45.0, n=4, target=1460.0, **kw):
    return Burst(i + 1, d, d, 0.0, target, [target - 3, target, target + 3], [ball(10 * i + j, dist=d, v=target * .178, **{k: v(j) if callable(v) else v for k, v in kw.items()}) for j in range(n)])


def session(**kw):
    return [burst(i, d, target=1440 + .5 * (d - 50) ** 2, **kw) for i, d in enumerate(STOPS)]


class Lights(unittest.TestCase):
    def all(self):
        pose = fakes.true_pose()
        s = fakes.fake_state()
        yield from (trust.camera(*a) for a in ((30, .03), (20, .03), (30, 3), (math.nan, .1), (30, .1, .05), (30, .1, 0, ['No exact times.'])))
        yield from (trust.place(*a) for a in ((None,), (pose,), (pose, False), (replace(pose, ok=False, why='too little of the HIVE is seen'),), (replace(pose, ok=False, why='ask: x'),), (pose, True)))
        yield from (trust.light(n) for n in (None, 40, 35, 20, 0))
        yield from (trust.robot(*a) for a in ((None, math.inf), (s, .1), (s, 5), ({**s, 'fault': 'TURRET CUT OFF'}, .1), ({**s, 'step': 'BY_HAND'}, .1)))
        yield from (trust.battery(b) for b in (None, s, {'battery': 11}, {'battery': 10}))

    def test_every_answer_is_a_sentence_and_every_trouble_has_one_cure(self):
        seen = set()
        for c in self.all():
            seen.add((c.name, c.state))
            self.assertTrue(c.say, c)
            if c.state == RED:
                self.assertTrue(c.cure.endswith('.'), c)
            if c.state == UNKNOWN:
                self.assertIn("I don't", c.say)
        for name in ('camera', 'place', 'light', 'robot', 'battery'):
            self.assertTrue({(name, GREEN), (name, UNKNOWN)} <= seen, name)

    def test_limits(self):
        self.assertEqual([trust.light(n).state for n in (38, 37, 34, 33)], [GREEN, YELLOW, YELLOW, RED])
        self.assertEqual([trust.battery({'battery': v}).state for v in (11.5, 11.4, 10.5, 10.4)], [GREEN, YELLOW, YELLOW, RED])
        self.assertEqual(trust.camera(30, math.nan).state, RED)


class Spot(unittest.TestCase):
    def test_words(self):
        rows = lambda h: [(d, s, h + (s == 'left'), .5) for d in (33.0, 45.0, 72.0) for s in ('left', 'right')]
        self.assertEqual(trust.spot((-50, 100, 45), 'red', 'scoring', rows(.3)).say, 'Good place')
        self.assertEqual(trust.spot((-50, 100, 45), 'red', 'scoring', rows(1)).say, 'Usable place')
        for camera, color, end, hint in (((-50, 20, 45), 'red', 'scoring', 'away from the audience'), ((-50, 130, 45), 'red', 'audience', 'toward the audience'), ((-120, 100, 45), 'red', 'scoring', 'closer to the field'),
                                         ((160, 100, 45), 'blue', 'scoring', 'away from the field'), ((194, 100, 10), 'blue', 'scoring', '35 in up')):
            c = trust.spot(camera, color, end, rows(2))
            self.assertEqual(c.state, YELLOW)
            self.assertIn(hint, c.cure)
        self.assertEqual(trust.spot((0, 0, 0), 'red', 'scoring', []).state, UNKNOWN)


class OneBall(unittest.TestCase):
    def grade(self, **kw):
        return trust.ball(ball(**kw)).grade

    def test_grades(self):
        self.assertEqual(self.grade(), 'A')
        self.assertEqual(trust.ball(replace(ball(), h=7.0, h_img=8.5)).grade, 'B')
        self.assertEqual(trust.ball(replace(ball(), h=7.0, h_img=9.6)).grade, 'X')
        self.assertEqual(self.grade(h_img=math.nan), 'B')
        self.assertEqual(self.grade(thrown=.3), 'X')
        self.assertEqual(trust.ball(replace(ball(), h=math.nan)).grade, 'X')
        self.assertEqual(trust.ball(ball(), 'arrival').grade, 'B')

    def test_never_makes_a_grade_better(self):
        for g in 'ABX':
            b = trust.ball(replace(ball(), grade=g))
            self.assertEqual(b.grade, g)
            self.assertEqual(trust.ball(trust.ball(replace(ball(), h=1, h_img=5))).why.__len__(), 1, 'said once')


class OneBurst(unittest.TestCase):
    def red(self, b, **kw):
        return {c.name for c in trust.burst(b, **kw) if c.state == RED}

    def test_good(self):
        self.assertEqual(trust.burst(burst(), first=True), [])

    def test_what_stops_it(self):
        self.assertEqual(self.red(burst(), moved=.31), {'moved'})
        self.assertEqual(self.red(burst(), moved=math.inf), {'moved'})
        self.assertEqual(self.red(burst(), moved=math.nan), {'moved'})
        self.assertEqual(self.red(burst(), lost=.21), {'pictures'})
        self.assertEqual(self.red(replace(burst(), wheel=[1300.0] * 9)), {'wheel'})
        self.assertEqual(self.red(replace(burst(), wheel=[])), {'wheel'})
        self.assertEqual(self.red(replace(burst(), balls=[])), {'balls'})

    def test_unseen_is_no_miss(self):
        c = trust.burst(burst(n=2))
        self.assertEqual([(k.name, k.state) for k in c], [('balls', YELLOW)])
        self.assertIn("don't count as misses", c[0].say)

    def test_first_burst_names_the_part(self):
        self.assertIn('ball finder', self.first(burst(n=2)))
        self.assertIn('robot says', self.first(replace(burst(), odo_dist=52.0)))

    def test_light_and_glare(self):
        g = {'share': .05, 'cure': 'Turn the lamp.'}
        self.assertEqual(trust.light(40, 40, g, (12, 12), (8, 8)).state, GREEN)
        self.assertEqual(trust.light(40, 40, g, (10, 12), (8, 8)).state, RED, 'under 90 % across')
        self.assertEqual(trust.light(30, 40, g, (12, 12), (8, 8)).state, YELLOW)
        self.assertEqual(trust.light(20, 40, g, (12, 12), (8, 8)).state, RED, 'the flying balls are lost')
        self.assertEqual(trust.light(30, 40, g).state, RED, 'nobody looked across the glare')
        self.assertEqual(trust.light(40, 40, g, (12, 12), (4, 8)).state, YELLOW)
        self.assertEqual(trust.light(20, 40, g).cure, 'Turn the lamp. ' + trust.HELPS + trust.BY_HAND)
        self.assertEqual(trust.light(40, 40, g, (3, 4), (8, 8)).state, GREEN, 'under 5 balls say nothing about glare')
        self.assertEqual(trust.light(40, 40, g, (4, 5), (8, 8)).state, RED)
        self.assertEqual(trust.light(40, 40, g, (12, 12), (14, 20)).state, GREEN, '70 % judged right is enough')
        flare = trust.light(35, 40, g, (10, 11), (3, 18))
        self.assertEqual(flare.state, YELLOW)
        self.assertIn('not always whether it stayed in', flare.say)
        self.assertIn('lamp on the HIVE', trust.light(20, 40, {**g, 'share': 0.0}).cure)

    def test_a_wide_spread_is_the_shooters_unless_the_measuring_is_bad(self):
        b = burst(h=lambda j: 4.0 * j)
        for j, k in enumerate(b.balls):
            k.h = k.h_img = 4.0 * j
            k.cov = np.eye(3) * .09
        c = {c.name: c for c in trust.burst(b, first=True)}
        self.assertNotIn('first', c)
        self.assertEqual(c['spread'].state, YELLOW)
        self.assertIn('12 in apart', c['spread'].say)
        for k in b.balls:
            k.cov = np.eye(3) * 4.0
        self.assertIn('scatter', self.first(b))
        for k in b.balls:
            k.cov, k.h_img = np.eye(3) * .09, k.h + 2.0
        self.assertIn('scatter', self.first(b))

    def first(self, b):
        c = [c for c in trust.burst(b, first=True) if c.name == 'first']
        self.assertEqual(len(c), 1)
        return c[0].say

    def test_a_first_burst_that_starts_elsewhere_twice(self):
        """one careful MAIN more, then the reason and another way. It is never believed"""
        b = replace(burst(), odo_dist=53.0)
        once, twice = (next(c for c in trust.burst(b, first=True, before=q) if c.name == 'first') for q in (None, trust.start_off(b)))
        self.assertEqual((once.state, twice.state), (RED, RED))
        self.assertIn('once more', once.cure)
        self.assertIn('Again 8 in', twice.cure)
        self.assertIn('count by hand', twice.cure)

    def test_a_later_burst_from_nowhere(self):
        """7 in apart is no drift, whichever of the two is wrong: not only the first burst may say so"""
        c = {c.name: c for c in trust.burst(replace(burst(), odo_dist=52.0))}
        self.assertEqual(c['first'].state, RED)
        self.assertNotIn('first', {c.name for c in trust.burst(replace(burst(), odo_dist=49.0))})

    def test_labels_need_three(self):
        s = session()
        for k in s[0].balls[:2]:
            k.p_in, k.outcome = .02, 'out'
        self.assertEqual(trust.labels(s[:2], OP).state, GREEN, 'two of eight can be chance')
        s[1].balls[0].p_in = .02
        self.assertEqual(trust.labels(s[:2], OP).state, RED)

    def test_a_wrong_robot_place_is_said_not_hidden(self):
        c = trust.burst(replace(burst(), odo_dist=48.5))
        self.assertEqual([(k.name, k.state) for k in c], [('distance', YELLOW)])
        self.assertIn('farther', c[0].say)


class Session(unittest.TestCase):
    def test_nothing_wrong(self):
        self.assertEqual({c.name: c.state for c in trust.session(session(), OP, {'cd': .45, 'cl': .17})}, dict(belts=0, seeing=0, odometry=0, ruler=0, labels=0))

    def test_too_early_to_say(self):
        c = {c.name: c for c in trust.session(session()[:1], OP, None)}
        for name in ('belts', 'odometry', 'ruler', 'labels'):
            self.assertEqual(c[name].state, UNKNOWN)
            self.assertIn("I don't know yet", c[name].say)

    def test_belts(self):
        s = session()
        for b in s[-3:]:
            b.balls[2].v *= .93
        self.assertEqual(trust.belts(s).state, RED)
        for b in s:
            for k in b.balls:
                k.v = k.v * (1 + (trust.median(b.wheel) - 1500) * 1e-4)
        s = session()
        self.assertEqual(trust.belts([replace(b, balls=[replace(k, v=k.v * (1 + (b.target - 1500) * 3e-4)) for k in b.balls]) for b in s]).state, GREEN, 'a gain that changes with speed is no slip')

    def test_a_wide_spread_is_no_slip(self):
        """shooters whose balls differ by 3 %, with a bent gain, a camera error per stop and slower later balls: hardly ever red. The same ones with every second ball 10 % slow from stop 5 on: nearly always"""
        def shooter(n, slip):
            r = np.random.default_rng(n)
            bend, s = r.normal(0, .4), []
            for i in range(12):
                t = float(r.choice([1300, 1400, 1500, 1650, 1900, 2200]))
                x, stop = math.log(t / 1500), r.normal(0, .008)
                lose = [math.log(.9) if slip and i > 4 and r.random() < .5 else 0 for _ in range(4)]
                s.append(burst(i, target=t))
                for j, k in enumerate(s[-1].balls):
                    k.v *= math.exp(bend * x * x + stop + r.normal(0, .03) - .015 * (j > 0) + lose[j])
            return trust.belts(s).state
        self.assertLessEqual(sum(shooter(n, False) == RED for n in range(60)), 3)
        self.assertGreaterEqual(sum(shooter(n, True) == RED for n in range(60)), 48)

    def test_labels_against_heights(self):
        s = session()
        for b in s[:2]:
            for k in b.balls:
                k.p_in, k.outcome = .02, 'out'
        self.assertEqual(trust.labels(s, OP).state, RED)
        s = session()
        s[0].balls[0].p_in = .02
        self.assertEqual(trust.labels(s, OP).state, GREEN, '1 of 24')

    def test_inside(self):
        self.assertAlmostEqual(trust.inside(fakes.fake_ball(h=3, u=0), OP), 3, places=1)
        self.assertAlmostEqual(trust.inside(fakes.fake_ball(h=-2, u=0), OP), -2, places=1)
        self.assertGreater(trust.inside(fakes.fake_ball(h=7.6, u=0), OP), 4)
        self.assertLess(trust.inside(fakes.fake_ball(h=7.6, u=14), OP), -3)

    def test_odometry(self):
        self.assertEqual(trust.odometry([replace(b, odo_dist=b.odo_dist + 1.6) for b in session()]).state, YELLOW)
        self.assertIn('farther', trust.odometry([replace(b, odo_dist=b.odo_dist + 1.6) for b in session()]).say)
        s = [replace(b, odo_dist=b.odo_dist + (1.6 if i % 2 else -1.6)) for i, b in enumerate(session())]
        self.assertEqual(trust.odometry(s).state, GREEN)

    def test_two_blind_bursts_stop(self):
        s = session()
        self.assertEqual(trust.unseen(s[:2] + [burst(9, n=2)]).state, GREEN)
        self.assertEqual(trust.unseen(s[:2] + [burst(8, n=2), burst(9, n=1)]).state, RED)

    def test_ruler(self):
        self.assertEqual([trust.ruler({'cd': c, 'cl': .1}).state for c in (.25, .45, .7)], [RED, GREEN, RED])
        self.assertEqual(trust.ruler({'cd': .45, 'cl': .5}).state, RED)
        self.assertEqual(trust.ruler({'cd': math.nan, 'cl': .1}).state, RED)
        # 8 balls can't tell .65 from .5; 40 can
        self.assertEqual([trust.ruler({'cd': .65, 'cl': .1, 'note': {'cd_sd': s}}).state for s in (.08, .01)], [UNKNOWN, RED])
        self.assertEqual([trust.ruler({'cd': .45, 'cl': .5, 'note': {'cd_sd': .01, 'cl_sd': s}}).state for s in (.08, .02)], [UNKNOWN, RED])

    def test_echo(self):
        v = np.linspace(1400, 1900, 79)
        self.assertEqual(trust.echo(v, v.round(3)).state, GREEN)
        for bad in (v[:-1], [], v * np.where(np.arange(79) == 40, 1.002, 1), np.where(np.arange(79) == 3, np.nan, v)):
            self.assertEqual(trust.echo(v, bad).state, RED)


class Doctor(unittest.TestCase):
    """one test per row"""

    def says(self, s, air=None, **kw):
        d = trust.doctor(s, air or {'cd': .45, 'cl': .1}, **kw)
        return d and d[0]

    def test_healthy(self):
        self.assertIsNone(self.says(session()))
        self.assertIsNone(self.says(session()[:1]), 'too early')

    def test_air(self):
        self.assertEqual(self.says(session(), {'cd': .7, 'cl': .1}), 'air')

    def test_lens(self):
        s = session()
        for b in s:
            for k in b.balls:
                k.h_img = k.h - (k.dist - 40) * .1
        self.assertEqual(self.says(s), 'lens')

    def test_pose(self):
        s = session()
        for b in s:
            for k in b.balls:
                k.h_img = k.h - 1.6
        self.assertEqual(self.says(s), 'pose')

    def test_side(self):
        self.assertEqual(self.says(session(u=4.5)), 'side')

    def test_drift(self):
        self.assertEqual(self.says(session(h=lambda j: 10 - 1.2 * j)), 'drift')

    def test_shooter(self):
        self.assertEqual(self.says(session(h=5.0), height_error=lambda b, k: k.h - 7.6), 'shooter')

    def test_every_row_has_a_test(self):
        for name, *_ in trust.DOCTOR:
            self.assertTrue(hasattr(self, 'test_' + name), name)


if __name__ == '__main__':
    unittest.main()
