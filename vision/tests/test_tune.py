import json
import math
import unittest
from pathlib import Path

import numpy as np

from rehearse import fast
from shotcam import tune
from shotcam.types import Ball, Burst

DATA = Path(__file__).parent / 'data'
SAME = dict(mean=dict(angle=59.5, gain=math.log(.5), slope=0., drag=math.log(.45), lift=0.), cam_slope=1e-6, cam_dist=1e-6, cam_stop=1e-6, wear=1e-7, ball_v=.015, most_v=.03, ball_angle=.8, lift=.2, bend=1e-6, curve=1e-6, cam=.5, robust_odo=False, launch=False, ball_side=0.)


def logged(stop, k):
    balls = [Ball(i, 0., math.nan if h is None else h, np.eye(2), 0., stop['dcam'], .7, 260., 59., [], 14, .8, 0., 50., float(y), 'in' if y else 'out')
             for i, (h, y) in enumerate(zip(stop['h'], stop['inside']))]
    return Burst(k, stop['odo'], stop['odo'], stop['phi'], stop['target'], [], balls)


class Port(unittest.TestCase):
    def test_same_tables_as_the_prototype_on_50_logs(self):
        worst, at = 0, None
        for log in json.loads((DATA / 'tuner_logs.json').read_text()):
            f, bursts = tune.Fit(SAME), [logged(s, k) for k, s in enumerate(log['stops'])]
            for k in range(len(bursts)):
                f.fit(bursts[:k + 1], iters=6)
            # the prototype's top was the last speed of its grid under 2250; the real top is tested below
            v = f.best(np.arange(33, 73, 3.), draws=10, top=math.exp(tune.LW[tune.LW <= math.log(2251)][-1]))[0]
            e = np.abs(v / log['table'] - 1).max()
            if e > worst:
                worst, at = e, log['seed']
        print('port: worst table difference %.4f %% (log %s)' % (100 * worst, at))
        self.assertLess(worst, .001)


class Curve(unittest.TestCase):
    def test_scipys_own_answers(self):
        for t in json.loads((DATA / 'pchip.json').read_text())['tables']:
            np.testing.assert_allclose(tune.pchip(t['x'], t['y'], t['q']), t['v'], atol=1e-6)

    def test_one_dip(self):
        r = np.random.default_rng(1)
        for _ in range(50):
            v = 1450 + .3 * (np.arange(27) - 12.) ** 2 + r.normal(0, 4, 27)
            w = tune.one_dip(v)
            k = w.argmin()
            self.assertTrue((np.diff(w[:k + 1]) <= 1e-9).all() and (np.diff(w[k:]) >= -1e-9).all())
            np.testing.assert_allclose(tune.one_dip(w), w, atol=1e-9)
        same = np.array([5., 3, 2, 2, 4, 9])
        np.testing.assert_array_equal(tune.one_dip(same), same)

    def test_reads_the_matches_table(self):
        now = tune.current_table()
        v = now(np.arange(33, 72.1, .5))
        self.assertTrue(((v > 1100) & (v < 2300)).all())


class Maths(unittest.TestCase):
    def burst(self, bot, d=54., w=1480., k=0):
        return bot.shoot(d, d, w)

    def test_slopes_are_the_flights(self):
        f, w, d, phi = tune.Fit(), np.array([1500., 1480., 1460.]), np.array([39., 54., 70.]), np.array([3., 35., 50.])
        par = f.mu0.copy()
        par[tune.WEAR], par[tune.WAS_GAIN], par[tune.WAS_ANGLE], par[tune.BEND], par[tune.CURVE] = .001, .02, 1., 3., -.5
        age, before = np.array([-4., -2, 0]), np.array([1., 1, 0])
        h, J = f.jac(par, w, d, phi, age, before)
        for k in list(range(5)) + [tune.ODO, 8, 11, tune.WEAR, tune.WAS_GAIN, tune.WAS_ANGLE, tune.BEND, tune.CURVE]:
            e = {tune.ANGLE: .1, tune.WAS_ANGLE: .1, tune.ODO: .1, tune.WEAR: .001, tune.BEND: 1., tune.CURVE: .1}.get(k, .005)
            up, dn = par.copy(), par.copy()
            up[k] += e
            dn[k] -= e
            num = (f.jac(up, w, d, phi, age, before)[0] - f.jac(dn, w, d, phi, age, before)[0]) / (2 * e)
            np.testing.assert_allclose(J[:, k], num, rtol=.06, atol=.05, err_msg=str(k))

    def test_in_and_out_take_the_cameras_error_out(self):
        off = []
        for use in (True, False):
            e = []
            for seed in range(300, 316):
                bot = fast.Robot(seed)
                bot.cam, bot.garbage, bot.wrong = 2., 0., 0.
                b = [bot.shoot(d, d, 1500. * f) for d, f in ((45, 1), (66, 1), (54, 1.03), (42, 1), (60, .97), (50, 1), (48, 1.03), (69, 1))]
                for x in b:
                    for q in x.balls:
                        if not use:
                            q.outcome, q.p_in = '?', None
                e.append(tune.Fit(dict(cam=2.)).fit(b).mu[tune.CAM] - 2)
            off.append(np.abs(np.mean(e)))
        self.assertLess(off[0], .6 * off[1])

    def test_lost_and_unusable_balls_change_nothing_but_the_count(self):
        bot = fast.Robot(5)
        b = [bot.shoot(d, d, 1500.) for d in (45., 66., 54., 42.)]
        a = tune.Fit().fit(b)
        x = b[0].balls[0]
        b[1].balls.append(Ball(9., 0., math.nan, np.eye(2), 0., math.nan, math.nan, math.nan, 59., [], 14, .8, 0., 1., None, '?', 'X'))
        c = tune.Fit().fit(b)
        np.testing.assert_allclose(a.mu, c.mu, atol=1e-9)
        self.assertTrue(np.isfinite(x.h) or x.grade == 'X')


class Shooter(unittest.TestCase):
    def test_a_hood_that_moves_is_noticed_and_a_still_one_isnt_blamed(self):
        found = []
        for by in (0., 2.):
            for seed in range(8000, 8010):
                bot = fast.Robot(seed)
                bot.sv, bot.sth = .015, .75  # a steady shooter: with the 2 deg of other teams' balls 4 of them can't show a hood that moved 2 deg
                b = []
                for k, d in enumerate((45., 66., 36., 54., 72., 42., 60., 45., 66.)):
                    if k == 5:
                        bot.angle += by
                    b.append(bot.shoot(d, d, 1500.))
                lb = tune.Fit().fit(b).changes()
                found.append(lb.max() > 3 and abs(int(lb.argmax()) - 5) <= 1)
        self.assertLessEqual(sum(found[:10]), 1)
        self.assertGreaterEqual(sum(found[10:]), 8)

    def test_the_table_is_for_the_shooter_as_it_is_now(self):
        e = []
        for seed in range(8020, 8026):
            bot = fast.Robot(seed)
            bot.garbage = bot.wrong = 0.
            b = [bot.shoot(d, d, 1500.) for d in (45., 66., 54., 72., 42.)]
            bot.g *= .95
            b += [bot.shoot(d, d, 1550.) for d in (66., 45., 54.)]
            for change in (0, 5):
                v = tune.Fit().fit(b, change=change).best(np.arange(45, 70, 6.))[0]
                got, best = bot.judge(v, np.arange(45, 70, 6.))
                e.append((got / best).min())
        self.assertGreater(np.mean(e[1::2]), np.mean(e[::2]) + .02)


class Session(unittest.TestCase):
    def test_replay_gives_the_same_table(self):
        row, bot, tuner, bursts, got, best = fast.session(1000, keep=True)
        again = tune.Tuner()
        for b in bursts:
            again.add(b)
        np.testing.assert_array_equal(again.table().v, tuner.table().v)
        self.assertEqual(again.table().id, tuner.table().id)
        self.assertEqual(repr(again.verdict()), repr(tuner.verdict()))
        self.assertEqual(again.next(), tuner.next())

    def test_as_fast_as_the_wheel_goes_means_that(self):
        f = tune.Fit()
        f.mu = f.mu0.copy()
        f.mu[tune.GAIN] -= .41
        f.C = np.eye(tune.NP) * 1e-9
        v, p, at, best = f.best(np.array([42., 45., 60.]), draws=4)
        self.assertEqual(v[0], 2250)
        self.assertLess(v[2], 2240)
        self.assertTrue((at <= best + 1e-9).all())

    def test_what_the_robot_takes(self):
        t = tune.Tuner()
        self.assertEqual(t.next()[0], 45)
        v = t.table().v
        self.assertEqual(len(v), 27)
        self.assertTrue(((v >= 800) & (v <= 2250)).all())
        np.testing.assert_array_equal(v, np.round(v, 1))

    def test_never_asks_for_what_the_robot_refuses(self):
        r, now = np.random.default_rng(2), tune.current_table()
        said = {'speed': 0, 'move': 0}
        for seed in range(6):
            t, bot = tune.Tuner(), fast.Robot(7000 + seed)
            for _ in range(5):
                station, factor, role, _ = t.next()
                for stands in station + r.uniform(-7, 7, 12):
                    for as_role in ('learn', 'check'):
                        v, word = t.ask(station, factor, stands, as_role, now, 2240.)
                        if v is None:
                            self.assertRegex(word, r'^(Closer|Farther) by \d+ in$|^The table on the robot')
                            said['move'] += 1
                            continue
                        said['speed'] += 1
                        self.assertLess(abs(v / now(stands) - 1), .12)
                        self.assertTrue(1200 <= v <= 2240)
                        self.assertLessEqual(abs(stands - station), 4)
                        if as_role == 'check':
                            self.assertAlmostEqual(v, t.speed(stands, factor), places=2)
                t.add(bot.shoot(station, station, t.speed(station, factor)))
        self.assertGreater(min(said.values()), 50)

    def test_following_the_word_gets_a_speed(self):
        t = tune.Tuner()
        for station in (33., 45., 66.):
            v, word = t.ask(station, 1., station + 9)
            self.assertIsNone(v)
            self.assertRegex(word, '^Closer by')
            v, word = t.ask(station, 1., station + 9 - int(word.split()[2]))
            self.assertIsNotNone(v, (station, word))

    def test_a_stop_taken_out_is_asked_for_again(self):
        t, bot = tune.Tuner(), fast.Robot(1006)
        for d in (45., 66., 54., 33., 72., 42., 60., 45.):  # the plan without 36
            t.add(bot.shoot(d, d, t.speed(d)))
        self.assertEqual([q[2] for q in t.todo], ['learn'])
        self.assertLess(t.todo[0][0], 40)
        self.assertEqual(t.verdict().state, 3)
        d = t.next()[0]
        t.add(bot.shoot(d, d, t.speed(d)))
        self.assertGreaterEqual(len(t.learned), 9)
        self.assertNotIn(36., [q[0] for q in t.todo])

    def test_a_burst_with_nothing_seen_is_shot_again(self):
        t, bot = tune.Tuner(), fast.Robot(3)
        b = bot.shoot(45., 45., 1500.)
        b.balls = []
        before = t.next()
        t.add(b)
        self.assertEqual(t.next(), before)


if __name__ == '__main__':
    unittest.main()
