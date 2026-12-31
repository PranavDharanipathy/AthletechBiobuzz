"""F2, F3 on evidence made from truth. The big runs: vision/eval/flight_rounds.md"""
import copy
import unittest
from dataclasses import replace

import numpy as np

from shotcam import flight, geom, search
from shotcam.types import Burst
from tests import fakes
from tests import flightworld as fw

STOPS = [(45, 1), (45, -1), (54, 1), (66, 1), (72, 1), (54, -1)]
CLEAR = dict(miss=.15, false=3., clump=0, weak=2., blur_px=1., jitter=.001)


def burst(seed, d=None, side=1, wrong_pose=True, row_err=0., speed_sd=.03, eyes=CLEAR, **kw):
    if d is None:
        d, side = STOPS[seed % 6]
    rng = np.random.default_rng(seed)
    w = fw.world(rng, d, side, gap=(.2, .5), speed_sd=speed_sd, **kw)
    ev = fw.Eyes(w, seed=seed, **eyes).see(search.region(w.pose, w.launch, w.op))
    pose = w.pose
    if wrong_pose:
        cov = fw.pose_error(pose, w.op)
        pose = fw.moved_pose(pose, rng.multivariate_normal(np.zeros(8), cov), cov)
    pose = replace(pose, cal=replace(pose.cal, row_s=pose.cal.row_s + row_err))
    got = search.find(ev, pose, w.launch, w.op)
    balls = [flight.fit(ev, pose, g, w.launch, w.op) for g in got]
    pairs, _, _ = fw.match([b.t0 for b in balls], w.shots)
    return w, ev, pose, balls, [(balls[i], w.shots[j]) for i, j in pairs]


def pairs_of(a):
    return burst(a)[4]


def words(seed):
    w, ev, pose, balls, pairs = burst(seed, speed_sd=.05)
    return [(*flight.outcome(ev, b, pose, w.op), t.end) for b, t in pairs]


class Kernel(unittest.TestCase):
    def test_flight_is_the_reference_flight(self):
        t, X, V = fakes.flight([59, 141, 11.6], -88., 59., 262., cd=.45, cl=.17)
        b = np.array([59, 141, 11.6, 262., np.radians(59), np.radians(-88), .45, .17, 0.])
        np.testing.assert_allclose(flight.points(b, t[::25]), X[::25], atol=.02)

    def test_crossing(self):
        l, op, (t, X, V) = fakes.shot(54, side_deg=20)
        want = fakes.crossing(op, t, X)
        tc, u, h, *_ = flight.crossing(flight.nominal(l, flight.Air(cl=.17)), op)
        np.testing.assert_allclose([tc[0], u[0], h[0]], want, atol=.03)

    def test_a_ball_is_seen_where_its_row_is_exposed(self):
        pose = fakes.true_pose(row_s=.03)
        l, op, path = fakes.shot(54)
        eyes = fakes.FakeEyes(pose, [])
        for s in (.06, .2, .4):
            x, y, r = eyes.ball_px(0., path[0], path[1], s)
            o = flight.seen_path(flight.nominal(l, flight.Air(cl=.17)), pose, [s])[0, 0]
            np.testing.assert_allclose(o[:3], [x, y, r], atol=.1)
            self.assertAlmostEqual(o[3], s + y / 1080 * .03, places=4)


class F2(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.pairs = [p for r in fw.several(pairs_of, range(100, 118)) for p in r]

    def test_height(self):
        e = np.array([abs(b.h - s.h) for b, s in self.pairs if b.grade != 'X'])
        self.assertGreater(len(e), 65)
        self.assertLessEqual(np.median(e), .35)
        self.assertLessEqual(np.quantile(e, .9), 1.0)

    def test_the_claimed_error_is_honest(self):
        z = np.array([abs(b.h - s.h) / np.sqrt(b.cov[1, 1]) for b, s in self.pairs if b.grade != 'X'])
        self.assertTrue(.7 <= 1 / np.quantile(z, .68) <= 1.4, 1 / np.quantile(z, .68))

    def test_height_without_a_flight_model(self):
        e = np.array([abs(b.h_img - s.h) for b, s in self.pairs])
        self.assertLessEqual(np.nanmedian(e), .5)
        self.assertLess(np.isnan(e).mean(), .1)

    def test_marks_stop_at_the_opening(self):
        for b, s in self.pairs:
            self.assertLess(b.marks[-1].t - b.t0, s.tc + .006)

    def test_a_wrong_row_time_shows_between_the_two_heights_or_in_the_claim(self):
        """10 ms wrong moves the height; told that row_sd is 10 ms the claim must grow with it"""
        w, ev, pose, balls, _ = burst(130, 54, 1)
        told = replace(pose, cal=replace(pose.cal, row_sd=.010))
        b = flight.fit(ev, told, (balls[0].b, 1.), w.launch, w.op)
        self.assertGreater(b.cov[1, 1], balls[0].cov[1, 1])


class Together(unittest.TestCase):
    def test_a_session_beats_single_balls(self):
        alone, all_, dist = [], [], []
        for seed in (3, 4):
            rng = np.random.default_rng(seed)
            pose = fakes.true_pose(target=(66., 96., 42.))
            pose = replace(pose, cov=fw.pose_error(pose, None))
            air = dict(cd=rng.uniform(.36, .56), cl=rng.uniform(-.05, .3), mass=.0249, z=11.7)
            bursts, truth = [], []
            for i, d in enumerate((45, 66, 54, 72)):
                w = fw.world(rng, d, 1, gap=(.2, .5), pose=pose, air=air)
                w.launch.target = w.true.v_guess / .18
                w.launch.v_guess = .18 * w.launch.target
                ev = fw.Eyes(w, seed=seed * 10 + i, **CLEAR).see(search.region(pose, w.launch, w.op))
                balls = [flight.fit(ev, pose, g, w.launch, w.op) for g in search.find(ev, pose, w.launch, w.op)]
                bursts.append(Burst(i, d, w.launch.dist, 0., w.launch.target, [], balls, pose_before=pose, pose_after=pose))
                truth.append(w)
            got, again = flight.together(bursts)
            self.assertLess(abs(got.cd - air['cd']), 3 * got.note['cd_sd'])
            self.assertLess(abs(got.note['speed_a_tick'] / .18 - 1), .03)
            for w, b, c in zip(truth, bursts, again):
                self.assertEqual(len(b.balls), len(c.balls))
                for i, j in fw.match([k.t0 for k in b.balls], w.shots)[0]:
                    alone.append(b.balls[i].h - w.shots[j].h)
                    all_.append(c.balls[i].h - w.shots[j].h)
        rms = lambda e: np.sqrt(np.mean(np.square(e)))
        self.assertLess(rms(all_), rms(alone))
        self.assertLess(np.median(np.abs(all_)), .3)

    def test_the_drag_is_honest_when_the_cameras_row_time_is_a_guess(self):
        """a webcam that reads a picture in 13 ms, told 20 +- 6: 7 ms move the drag by .09, and a healthy session was stopped for it"""
        for seed in (5, 6, 7):
            rng = np.random.default_rng(seed)
            true = fakes.true_pose(target=(66., 96., 42.), row_s=.013)
            told = replace(true, cal=replace(true.cal, row_s=.020, row_sd=.006))
            told = replace(told, cov=fw.pose_error(told, None))
            air, bursts = dict(cd=rng.uniform(.4, .55), cl=rng.uniform(-.2, .2), mass=.0249, z=11.7), []
            for i, d in enumerate((45, 66, 54, 72, 40, 60)):
                w = fw.world(rng, d, 1, gap=(.2, .5), pose=true, air=air)
                w.launch.target = w.true.v_guess / .18
                w.launch.v_guess = .18 * w.launch.target
                ev = fw.Eyes(w, seed=seed * 10 + i, **CLEAR).see(search.region(told, w.launch, w.op))
                balls = [flight.fit(ev, told, g, w.launch, w.op) for g in search.find(ev, told, w.launch, w.op)]
                bursts.append(Burst(i, d, w.launch.dist, 0., w.launch.target, [], balls, pose_before=told, pose_after=told))
            note = flight.together(bursts)[0].note
            self.assertLess(abs(note['cd'] - air['cd']), 2.5 * note['cd_sd'], (seed, air, note['cd'], note['cd_sd'], note['row_s']))
            self.assertLess(note['cd_sd'], .2)
            self.assertLess(abs(note['row_s'] - .013), 2.5 * note['row_sd'], (seed, note['row_s'], note['row_sd']))

    def test_survives_the_log(self):
        """bursts come back from the session folder as plain numbers"""
        from shotcam.session import plain, revive
        b = [Burst(i, 45, 45, 0., 1450., [], burst(140 + i, 45, 1, wrong_pose=False)[3], pose_before=fakes.true_pose(target=(66., 96., 42.))) for i in range(2)]
        a1, r1 = flight.together(b)
        a2, r2 = flight.together(revive(plain(b)))
        self.assertEqual(a1.cd, a2.cd)
        self.assertEqual([k.h for q in r1 for k in q.balls], [k.h for q in r2 for k in q.balls])


class F3(unittest.TestCase):
    def test_in_or_out(self):
        """spread wide enough that a third misses and many touch the rim"""
        sure = wrong = n = 0
        for r in fw.several(words, range(200, 290)):
            for word, p, end in r:
                n += 1
                sure += p is not None
                wrong += p is not None and (p > .5) != (end in ('in', 'bounced'))
        self.assertGreaterEqual(sure / n, .8)
        self.assertLessEqual(wrong / sure, .02)

    def test_a_ball_that_comes_back_out_isnt_in_and_its_neighbour_stays(self):
        """it rattles in the CELL and leaves .2-.5 s after the crossing, anywhere through the opening (rendered with measured bounces: 35 of 178 misses were called in).
        Whoever came out must not be the ball beside it"""
        said = []
        for s in range(40):
            rng, (d, side) = np.random.default_rng(3000 + s), STOPS[s % 6]
            w = fw.world(rng, d, side, n=3, gap=(.25, .6), speed_sd=0.)
            a = np.radians(w.true.aim_deg)
            w.shots = [fw.throw(rng, w.op, w.true.turret, a, np.radians(59), w.true.v_guess * rng.uniform(.99, 1.04), b.t0, bounce=1.1 if i == s % 3 else .1) for i, b in enumerate(w.shots)]
            ev = fw.Eyes(w, seed=s, **CLEAR).see(search.region(w.pose, w.launch, w.op))
            got = search.find(ev, w.pose, w.launch, w.op)
            for i, j in fw.match([g[0][8] for g in got], w.shots)[0]:
                b = flight.fit(ev, w.pose, got[i], w.launch, w.op)
                said.append((w.shots[j].end, flight.outcome(ev, b, w.pose, w.op)[0]))
        back, stay = [q for e, q in said if e == 'bounced'], [q for e, q in said if e == 'in']
        self.assertGreater(min(len(back), len(stay)), 12, said)
        self.assertLessEqual(back.count('in') / len(back), .05, said)
        self.assertLessEqual((stay.count('out') + stay.count('bounced')) / len(stay), .05, said)
        self.assertGreater(back.count('bounced') / len(back), .33, said)  # the rest: not sure which of two it was

    def test_the_height_is_no_input(self):
        """the same frames, the ball's height and place claimed elsewhere: the same answer"""
        w, ev, pose, balls, pairs = burst(231, 54, 1)
        for b, t in pairs:
            want = flight.outcome(ev, b, pose, w.op)
            for h, u in ((-9., 0.), (3., 0.), (30., 0.), (7.6, 25.)):
                c = copy.copy(b)
                c.h, c.u, c.h_img, c.cov, c.grade, c.p_in = h, u, h, np.eye(2) * 9, 'B', 0.
                self.assertEqual(flight.outcome(ev, c, pose, w.op), want)

    def test_only_the_frames_after_the_crossing_decide(self):
        """same flight to the opening. Frames after it: empty, or a ball that flies on"""
        w, ev, pose, balls, pairs = burst(232, 54, 1, n=1, speed_sd=0.)
        b, t = pairs[0]
        after = ev.t + .02 > b.t0 + t.tc
        blank = replace(ev, L=np.where(after[:, None, None], -1.5, ev.L).astype('f2'))
        blank.seen = ev.seen & ~after
        self.assertEqual(flight.outcome(blank, b, pose, w.op), ('?', None))
        on = replace(ev, L=blank.L.copy())
        q = flight.seen_path(b.b, pose, ev.t)[0]
        for k in np.flatnonzero(after & (q[:, 3] < t.tc + .5)):
            fw.Eyes.put(on, k, q[k, 0], q[k, 1], q[k, 2], 4.)
        self.assertEqual(flight.outcome(on, b, pose, w.op)[0], 'out')

    def test_no_frames_no_answer(self):
        w, ev, pose, balls, pairs = burst(233, 45, 1, n=1)
        b, t = pairs[0]
        k = ev.t < b.t0 + t.tc - .02
        cut = replace(ev, t=ev.t[k], L=ev.L[k], dx=ev.dx[k], dy=ev.dy[k], rad=ev.rad[k], seen=ev.seen[k])
        self.assertEqual(flight.outcome(cut, b, pose, w.op), ('?', None))


class Forecast(unittest.TestCase):
    def test_side_beats_behind(self):
        def h(camera):
            p = fakes.true_pose(camera=camera, target=(66, 96, 42))
            p.cov = fw.pose_error(p, None)
            return {(d, s): e for d, s, e, _ in flight.forecast(p, [36, 45, 54, 66, 72], geom.opening('red', 'scoring', 30.))}
        side, behind = h((-50, 100, 45)), h((59, 215, 45))
        self.assertLess(max(side.values()), .6)
        self.assertGreater(behind[45, 'left'], 1.5)
        self.assertLess(side[66, 'right'], behind[66, 'right'])

    def test_what_it_says_is_what_comes(self):
        """forecast against the claimed error of real fits from the same spot"""
        w, ev, pose, balls, pairs = burst(240, 66, 1)
        want = [e for d, s, e, _ in flight.forecast(pose, [66], w.op) if s == 'right'][0]
        got = np.median([np.sqrt(b.cov[1, 1]) for b in balls])
        self.assertTrue(.5 < got / want < 2, (got, want))


if __name__ == '__main__':
    unittest.main()
