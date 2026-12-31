"""paint.py: where, how long, how bright, how noisy; and the light test's verdict with eyes that see and eyes that don't"""
import unittest

import cv2
import numpy as np

from shotcam import flight, geom, net, paint, search
from shotcam.types import Evidence, Frame
from tests import fakes


def grey_room(n=12, level=110, noise=2., q=90, seed=0):
    """a grey wall with a white plate on it"""
    rng = np.random.default_rng(seed)
    out = []
    for i in range(n):
        im = np.full((1080, 1920, 3), level, 'f4')
        im[300:420, 800:1100] = 200
        im += rng.normal(0, noise, im.shape[:2])[..., None]
        out.append(Frame(i, i / 30, i / 30, 'device', cv2.imencode('.jpg', np.clip(im, 0, 255).astype('u1'), [cv2.IMWRITE_JPEG_QUALITY, q])[1].tobytes()))
    return out


def yellow(f):
    """how much bluer-less than grey each pixel is, full size"""
    return 128. - cv2.resize(net.planes(f.jpeg)[1][0].astype('f4'), (1920, 1080), interpolation=cv2.INTER_LINEAR)


class Paint(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.pose = fakes.true_pose(target=(66., 96., 42.))
        cls.launch, cls.op, _ = fakes.shot(54)
        cls.frames = grey_room()
        cls.P = [net.planes(f.jpeg) for f in cls.frames]
        cls.room = paint.room(cls.frames, cls.P, (640, 200, 640, 640))
        cls.b = flight.nominal(cls.launch, t0=.05)

    def painted(self, exposure, stamps=(.2, .3)):
        return paint.with_balls(self.frames, self.P, stamps, [self.b], self.pose, self.room, np.random.default_rng(1), exposure)

    def test_the_ball_is_where_the_flight_says(self):
        for f in self.painted(1 / 128):
            c = yellow(f)
            y, x = np.nonzero(c > .5 * c.max())
            o = flight.seen_path(self.b, self.pose, [f.t])[0, 0]
            self.assertLess(np.hypot(x.mean() - o[0], y.mean() - o[1]), 2.5)

    def test_a_longer_exposure_gives_a_longer_and_paler_streak(self):
        def look(e):
            c = yellow(self.painted(e, (.2,))[0])
            y, x = np.nonzero(c > .4 * c.max())
            return np.hypot(np.ptp(x), np.ptp(y)), c.max()
        (short, strong), (long, weak) = look(1 / 256), look(1 / 32)
        v = flight.seen_path(self.b, self.pose, [.2 - 1 / 64, .2 + 1 / 64])[0]
        self.assertAlmostEqual(long - short, np.hypot(*(v[1] - v[0])[:2]) * 7 / 8, delta=22)
        self.assertGreater(strong, weak)

    def test_white_noise_and_quality_are_read_off_the_frames(self):
        shown = paint.to_shown(self.room.white)
        np.testing.assert_allclose(shown, 200, atol=4)
        a, b = self.room.noise
        self.assertAlmostEqual(np.sqrt(a + b * 110), 2., delta=.7)
        for q in (60, 75, 90):
            self.assertAlmostEqual(paint.quality(grey_room(1, q=q)[0].jpeg), q, delta=2)

    def test_the_rest_of_the_picture_stays(self):
        f = self.painted(1 / 128, (.2,))[0]
        a, b = net.planes(f.jpeg)[0].astype(int), self.P[0][0].astype(int)
        o = flight.seen_path(self.b, self.pose, [.2])[0, 0]
        far = np.hypot(*(np.mgrid[:1080, :1920] - np.array([o[1], o[0]])[:, None, None])) > 90
        self.assertLess(np.abs(a - b)[far].mean(), 1.5)

    def test_one_picture_at_a_time_gives_the_same_bytes(self):
        a = paint.room(self.frames, lambda i: net.planes(self.frames[i].jpeg), (640, 200, 640, 640))
        np.testing.assert_array_equal(a.white, self.room.white)
        self.assertEqual((a.noise, a.chroma), (self.room.noise, self.room.chroma))
        q = [paint.with_balls(self.frames, P, (.2, .3), [self.b], self.pose, self.room, np.random.default_rng(1), workers=n) for P, n in ((self.P, 3), (None, 1))]
        self.assertEqual([x.jpeg for x in q[0]], [x.jpeg for x in q[1]])

    def test_a_ball_that_goes_in_comes_to_rest_in_the_cell(self):
        paths = search.painted_burst(np.random.default_rng(3), self.pose, self.op, 54., 1, True)[2]
        for p in paths:
            self.assertTrue(p['inside'][-1])
            q = p['X'][-1] - self.op.bottom
            self.assertGreater(float(flight.inner(self.op, p['X'][-1])[0]), geom.BALL_R - .3)
            self.assertTrue(0 < q @ self.op.N < geom.FIELD['depth'] - geom.BALL_R + .3, q @ self.op.N)
            self.assertLess(np.linalg.norm(p['X'][-1] - p['X'][-20]), .5)
        self.assertFalse(any(p['inside'].any() for p in search.painted_burst(np.random.default_rng(3), self.pose, self.op, 54., 1, False)[2]))

    def test_a_reflection_lies_over_a_ball_behind_plastic_only(self):
        lin = np.full((60, 60, 3), .1, 'f4')
        lin[20:40, 20:40] = .9
        spots = [[20, 20, 40, 40, 1.]]
        self.assertAlmostEqual(float(paint.on_top(lin, 0, 0, spots, True)[30, 30, 0]), .8, delta=.02)
        self.assertEqual(float(paint.on_top(lin, 0, 0, spots, False).max()), 0.)
        self.assertEqual(float(paint.on_top(lin, 0, 0, spots, True)[5, 5].max()), 0.)

    def test_an_even_grey_room_is_not_a_flooded_lens(self):
        self.assertIsNone(self.room.veil)
        Y, C = self.P[0][0].copy(), self.P[0][1]
        Y[200:700, 700:1300] = 255  # a lamp, and nothing dark anywhere
        self.assertGreater(paint.veil(Y, C)[1], paint.VEIL)

    def test_before_the_launch_there_is_nothing(self):
        f = self.painted(1 / 128, (.0,))[0]
        self.assertEqual(f.jpeg, self.frames[0].jpeg)


class ColourEyes:
    """a stand-in for the net: evidence where it is yellow. blind: the share of frames it sees nothing in"""

    def __init__(self, blind=0.):
        self.blind, self.rng = blind, np.random.default_rng(0)

    def evidence(self, frames, box):
        x0, y0, w, h = (int(v) // 4 * 4 for v in box)
        L, dx, dy = [], [], []
        for f in frames:
            c = yellow(f)[y0:y0 + h, x0:x0 + w].clip(0)
            s = cv2.resize(cv2.GaussianBlur(c, (0, 0), 4), (w // 4, h // 4), interpolation=cv2.INTER_AREA)
            v = np.clip(s / 6 - 2.5, -1.5, 6)
            top = cv2.dilate(v, np.ones((9, 9))) - v
            L.append(np.full_like(v, -1.5) if self.rng.random() < self.blind else np.where(v > -1, np.clip(v - 2 * top, -1.5, 6), -1.5))
        z = np.zeros((len(frames), h // 4, w // 4), 'f4')
        return Evidence(np.array([f.t for f in frames]), x0, y0, 4, np.array(L, 'f2'), z, z, z + 10, np.ones(len(frames), bool))


class LightTest(unittest.TestCase):
    def run_it(self, eyes, **kw):
        pose, op = fakes.true_pose(target=(66., 96., 42.)), geom.opening('red', 'scoring', 30.)
        told = {}
        n, of = search.light_test(grey_room(), eyes, pose, op, (128, 0, 1280, 1056), bursts=3, told=told, **kw)
        return n, of, told

    def test_eyes_that_see(self):
        n, of, told = self.run_it(ColourEyes())
        self.assertEqual(of, 12)
        self.assertGreaterEqual(n, 11, told)
        self.assertEqual(told['ghosts'], 0)

    def test_half_of_them_cross_the_marked_spot(self):
        pose, op = fakes.true_pose(target=(66., 96., 42.)), geom.opening('red', 'scoring', 30.)
        x, y = geom.project(pose, op.bottom + 7 * op.H - 4 * op.N)[0]
        n, of, told = self.run_it(ColourEyes(), spots=[[x - 60, y - 60, x + 60, y + 60, .9]])
        self.assertGreaterEqual(told['across'][1], 4, told)
        self.assertGreaterEqual(told['across'][0], told['across'][1] - 1, told)
        self.assertEqual(self.run_it(ColourEyes())[2]['across'], (0, 0))

    def test_eyes_that_dont(self):
        n, of, told = self.run_it(ColourEyes(blind=.95))
        self.assertLess(n, 4, told)


if __name__ == '__main__':
    unittest.main()
