"""F1: templates over undecided evidence. The big runs behind these numbers: vision/eval/flight_rounds.md"""
import unittest
from dataclasses import replace

import numpy as np

from shotcam import flight, search
from tests import flightworld as fw

STOPS = [(33, 1), (45, 1), (45, -1), (54, 1), (66, 1), (72, 1), (54, -1)]


def burst(seed, gap=(.1, .9), guess=None, **kw):
    """-> balls 4 x (marks it left before the opening, found), ghosts, null, world, evidence, found"""
    d, side = STOPS[seed % 7]
    w = fw.world(np.random.default_rng(seed), d, side, gap=gap, guess=guess or (1.15 if seed // 7 % 2 else .85))
    eyes = fw.Eyes(w, seed=seed, **kw)
    ev = eyes.see(search.region(w.pose, w.launch, w.op))
    got = search.find(ev, w.pose, w.launch, w.op, wide=True)
    pairs, _, ghosts = fw.match([g[0][8] for g in got], w.shots)
    hit = {j for _, j in pairs}
    return [(eyes.marks[j], j in hit) for j in range(4)], ghosts, w, ev, got


def score(a):
    return burst(a[0], **a[1])[:2]


class F1(unittest.TestCase):
    def rate(self, seeds, **kw):
        r = fw.several(score, [(s, kw) for s in seeds])
        return [b for q in r for b in q[0]], sum(q[1] for q in r) / len(r)

    def test_half_the_frames_undecided(self):
        """half the frames under the net's threshold, 10 false peaks a frame, a walking clump, speed guess 15 % off, .1-.9 s apart"""
        balls, ghosts = self.rate(range(500, 535), miss=.5, weak=2.)
        self.assertGreaterEqual(np.mean([f for _, f in balls]), .97)
        self.assertLessEqual(ghosts, .02)

    def test_half_the_frames_empty(self):
        """the ball leaves nothing at all in half the frames. A ball that left 4 marks must be found; under that nobody can tell it from noise,
        and at 33 in, with 6 frames in the air, that is every third ball: over all balls the 97 % of F1 is NOT met here (see flight_rounds.md)"""
        balls, ghosts = self.rate(range(600, 635), miss=.5)
        self.assertGreaterEqual(np.mean([f for m, f in balls if m >= 4]), .97)
        self.assertLessEqual(ghosts, .03)

    def test_a_tenth_of_a_second_apart(self):
        balls, ghosts = self.rate(range(700, 721), miss=.5, weak=2., gap=(.09, .11))
        self.assertGreaterEqual(np.mean([f for _, f in balls]), .90)
        self.assertLessEqual(ghosts, .05)

    def test_nobody_shoots(self):
        for s in range(800, 807):
            w = fw.world(np.random.default_rng(s), *STOPS[s % 7])
            w.shots, last = [], w.shots[-1].t0
            ev = fw.Eyes(w, seed=s, miss=.5).see(search.region(w.pose, w.launch, w.op), np.arange(0, last + 1.2, fw.FRAME))
            self.assertEqual(search.find(ev, w.pose, w.launch, w.op, wide=True), [], s)

    def test_backwards_is_quiet(self):
        """the null score of a burst stays under every ball in it"""
        for s in (901, 902, 903, 904):
            _, _, w, ev, got = burst(s, miss=.2)
            self.assertLess(search.null(ev, w.pose, w.launch, w.op, wide=True), min(g[1] for g in got), s)

    def test_the_balls_are_not_their_own_noise(self):
        """seen along the shot line a ball goes up and down the same way backwards too: the null took the burst's own balls for noise and all 4 were refused"""
        was = []
        for s in range(8):
            d, back = (54, 66)[s % 2], 60. + 12 * s
            w = fw.world(np.random.default_rng(s), d, 1)
            a = np.radians(w.launch.aim_deg)
            cam = w.true.turret - back * np.array([np.cos(a), np.sin(a), 0]) + [0, 0, 34.]
            w = fw.world(np.random.default_rng(s), d, 1, camera=tuple(cam))
            ev = fw.Eyes(w, seed=s, miss=.1).see(search.region(w.pose, w.launch, w.op))
            was.append(search.null(ev, w.pose, w.launch, w.op, wide=True, own=False))
            now = search.null(ev, w.pose, w.launch, w.op, wide=True)
            got = search.find(ev, w.pose, w.launch, w.op, wide=True, need=max(search.NEED, 1.5 * now))
            pairs, _, ghosts = fw.match([g[0][8] for g in got], w.shots)
            self.assertEqual((len(pairs), ghosts), (4, 0), (s, was[-1], now))
        self.assertGreater(max(was), 25, was)  # the case is real: without the wiping this scene asks 1.5 x that of every ball

    def test_nothing_that_flies_backwards_costs_a_clear_ball(self):
        """balls that jump out of the CELL and one thrown back along the way of a shot: noise of 66 and 80 (light-test 53) cost all 4 balls"""
        was = []
        for s in range(12):
            d, side = STOPS[s % 7]
            rng = np.random.default_rng(s)
            w = fw.world(rng, d, side, camera=[(-50., 100., 45.), (-40., 40., 45.), (180., 60., 45.)][s % 3])
            a = np.radians(w.true.aim_deg)
            w.shots = [fw.throw(rng, w.op, w.true.turret, a, np.radians(59), w.true.v_guess * rng.uniform(1., 1.04), b.t0, bounce=rng.uniform(.8, 1.2)) for b in w.shots]
            free = fw.throw(rng, w.op, w.true.turret, a, np.radians(59), w.true.v_guess, w.shots[1].t0 + .1, bounce=0.)
            m = free.t <= free.tc
            w.shots.append(replace(free, X=np.concatenate([free.X[m][::-1], free.X[m][:1].repeat((~m).sum(), 0)])))  # and somebody throws one back along the way of a shot
            ev = fw.Eyes(w, seed=s, miss=.1).see(search.region(w.pose, w.launch, w.op))
            was.append(search.null(ev, w.pose, w.launch, w.op, wide=True, own=False))
            now = search.null(ev, w.pose, w.launch, w.op, wide=True)
            got = search.find(ev, w.pose, w.launch, w.op, wide=True, need=max(search.NEED, 1.5 * now))
            sure = [g[0][8] for g in search.find(ev, w.pose, w.launch, w.op, wide=True) if g[1] >= search.CLEARLY]
            pairs, _, ghosts = fw.match([g[0][8] for g in got], w.shots[:4])
            least = len(fw.match(sure, w.shots[:4])[0])
            with self.subTest(seed=s, was=round(was[-1], 1), now=round(now, 1), ends=[b.end for b in w.shots], scores=[round(g[1]) for g in got]):
                self.assertEqual((len(pairs) >= least, ghosts), (True, 0), (least, len(pairs)))
        self.assertGreater(max(was), 25, was)

    def test_a_weak_ball_beside_strong_ones_stays(self):
        """marks that strong balls leave in the CELL are no ball, but a ball seen in 4 or 5 pictures between three clear ones is"""
        kept = 0
        for s in range(8):
            w = fw.world(np.random.default_rng(1200 + s), 54, 1, gap=(.25, .6))
            eyes = fw.Eyes(w, seed=s, miss=.05, false=3., clump=0)
            weak = w.shots.pop(s % 4)
            ev = eyes.see(search.region(w.pose, w.launch, w.op), np.arange(0, max(weak.t0, w.shots[-1].t0) + 1.2, fw.FRAME))
            own = [k for k in range(len(ev.t)) if 0 < ev.t[k] - weak.t0 < weak.tc - .03]
            for k in own[1::3] + own[2::6]:
                q = eyes.ball_px(weak.t0, weak.t, weak.X, ev.t[k])
                eyes.put(ev, k, *q, 4.)
            got = search.find(ev, w.pose, w.launch, w.op, wide=True)
            kept += any(abs(b[8] - weak.t0) < .05 for b, _ in got)
            self.assertEqual(sum(any(abs(b[8] - q.t0) < .05 for b, _ in got) for q in w.shots), 3, s)
        self.assertGreaterEqual(kept, 7)

    def test_no_twin_out_of_stray_marks(self):
        """real clips (gate N4): marks of other balls beside a flight made a second one 10 ms later"""
        for seed in range(3):
            w = fw.world(np.random.default_rng(seed), 54, 1, n=1)
            eyes = fw.Eyes(w, seed=seed, miss=0., false=0., clump=0)
            ev = eyes.see(search.region(w.pose, w.launch, w.op))
            s = w.shots[0]
            for k in np.flatnonzero((ev.t > s.t0 + .02) & (ev.t < s.t0 + .4))[::3]:
                x, y, r = eyes.ball_px(s.t0, s.t, s.X, ev.t[k])
                eyes.put(ev, k, x + 34, y + 12, r, 6.)
            self.assertEqual(len(search.find(ev, w.pose, w.launch, w.op, wide=True)), 1, seed)

    def test_a_few_strong_marks_are_no_ball(self):
        """real clips (gate N4): 3 to 5 sure marks of other balls on a path that is empty in the other 12"""
        for seed in range(3):
            w = fw.world(np.random.default_rng(seed), 54, 1, n=1)
            eyes = fw.Eyes(w, seed=seed, miss=1., false=0., clump=0)
            ev = eyes.see(search.region(w.pose, w.launch, w.op))
            s = w.shots[0]
            for k in np.flatnonzero((ev.t > s.t0 + .02) & (ev.t < s.t0 + .45))[::4]:
                x, y, r = eyes.ball_px(s.t0, s.t, s.X, ev.t[k])
                eyes.put(ev, k, x, y, r, 6.)
            self.assertEqual(search.find(ev, w.pose, w.launch, w.op, wide=True), [], seed)

    def test_lost_frames_count_nothing(self):
        d, ghosts = self.rate(range(940, 947), miss=.1, false=3., lost=.3)
        self.assertGreaterEqual(np.mean([f for m, f in d if m >= 6]), .97)
        self.assertEqual(ghosts, 0)

    def test_the_maps_are_left_as_they_were(self):
        _, _, w, ev, got = burst(1001, miss=.2)
        again = search.find(ev, w.pose, w.launch, w.op, wide=True)
        for (a, s), (b, t) in zip(got, again):
            np.testing.assert_array_equal(a, b)
            self.assertEqual(s, t)

    def test_evidence_is_let_go(self):
        """350 MB a burst: it must be gone with its last name, not when the collector comes by"""
        import gc
        import weakref
        _, _, w, ev, got = burst(1001, miss=.2)
        gone = weakref.ref(flight.maps_of(ev).L.base if flight.maps_of(ev).L.base is not None else flight.maps_of(ev)), weakref.ref(ev)
        gc.disable()
        try:
            del ev
            self.assertIsNone(gone[1]())
            self.assertIsNone(gone[0]())
        finally:
            gc.enable()

    def test_region_holds_the_whole_flight(self):
        for d, side in STOPS:
            w = fw.world(np.random.default_rng(5), d, side, n=1, guess=1.1)
            x, y, bw, bh = search.region(w.pose, w.launch, w.op)
            s = w.shots[0]
            for t in np.arange(0, .45, .03):
                q = fw.fakes.FakeEyes(w.pose, []).ball_px(s.t0, s.t, s.X, s.t0 + t)
                if q and 0 < q[0] < 1920 and 0 < q[1] < 1080 and t < s.tc:
                    self.assertTrue(x <= q[0] <= x + bw and y <= q[1] <= y + bh, (d, side, t, q))


if __name__ == '__main__':
    unittest.main()
