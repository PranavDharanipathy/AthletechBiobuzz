"""The renderer's truth against its own pixels, and the rehearsal's balls. Needs the training venv (moderngl) and a GPU: vision/.venv/Scripts/python -m unittest vision/tests/test_render.py"""
import sys, unittest
from pathlib import Path

import numpy as np

V = Path(__file__).resolve().parents[1]
sys.path[:0] = [str(V), str(V / 'train')]
try:
    import cv2
    import balls, player, scenes
    from shotcam import geom
    from shotcam.types import Cal, Pose
except ImportError as e:
    raise unittest.SkipTest(f'training venv only: {e}')

AIM = geom.aim_point(geom.opening('red', 'scoring', 30))
BOT = np.array([62.0, 128.0])


def pose():
    R, t = geom.look_at((-50, 100, 45), (72, 74, 46), 2)
    return Pose(R, t, Cal(f=1274), dict(red=30, blue=-30), {})


class Balls(unittest.TestCase):
    def one(self, speed, **kw):
        return balls.burst([balls.shot(BOT, AIM[:2], speed)], dict(red=30, blue=30), ('red', 'scoring'), np.random.default_rng(1), **kw)['balls'][-1]

    def test_heights_rise_with_speed_and_outcomes_follow(self):
        r = [self.one(v) for v in range(200, 300, 6)]
        h = [b['h'] for b in r if b['h'] is not None]
        self.assertEqual(h, sorted(h))
        said = set()
        for b in r:
            if b['h'] is None:
                self.assertEqual(b['outcome'], 'short')
            elif b['h'] < -1.5 or 2 < b['h'] < 11.5 or b['h'] > 16:        # clear of the rim
                want = 'short' if b['h'] < 0 else 'in' if b['h'] < 14 else 'over'
                self.assertEqual(b['outcome'], want, b['h'])
                said.add(want)
        self.assertEqual(said, {'short', 'in', 'over'})

    def test_a_ball_that_stays_ends_inside(self):
        b = self.one(234, fates=['stay'])
        q = (b['p'][-1] - [geom.CX['red'], geom.PIVOT_Y, geom.PIVOT_Z]) @ balls._frame('red', 30).T
        self.assertTrue(balls.BACK < q[1] < balls.OPEN and abs(q[0]) < 10)

    def test_a_ball_that_bounces_comes_out(self):
        b = self.one(234, fates=['bounce'])
        self.assertEqual(b['outcome'], 'bounced')
        self.assertLess(b['p'][-1][2], 40)

    def test_no_ball_goes_through_a_wall(self):
        O, M = np.array([geom.CX['red'], geom.PIVOT_Y, geom.PIVOT_Z]), balls._frame('red', 30)
        through, said = [], set()
        for s in range(150):
            r = np.random.default_rng(s)
            shot = balls.shot(BOT, AIM[:2], r.uniform(222, 262), side=r.normal(0, 3))
            b = balls.burst([shot], dict(red=30, blue=30), ('red', 'scoring'), r, tip_at=None, fates=['bounce' if s % 2 else None])['balls'][0]
            q = (b['p'] - O) @ M.T
            clear = (q[:, [0, 2]] @ balls.WALL[:, :2].T - balls.WALL[:, 2]).min(1)
            a = q[:, 1]
            deep = (a[:-1] < balls.OPEN - .1) & (a[1:] < balls.OPEN - .1) & (a[:-1] > balls.BACK)
            if (deep & (clear[:-1] > 0) & ((clear[1:] < 0) | (a[1:] < balls.BACK))).any():
                through.append((s, b['outcome']))
            inside = balls.BACK < a[-1] < balls.OPEN + .6 and clear[-1] > 0
            self.assertEqual(inside, b['outcome'] == 'in', (s, b['outcome']))
            said.add(b['outcome'])
        self.assertEqual(through, [])
        self.assertTrue({'in', 'bounced'} <= said, said)

    def test_the_eighth_ball_tips(self):
        s = [balls.shot(BOT, AIM[:2], 234, t0=.3 * i, side=1.5 * i - 2) for i in range(4)]
        o = balls.burst(s, dict(red=30, blue=30), ('red', 'scoring'), np.random.default_rng(1), inside=4)
        self.assertIsNotNone(o['tipped'])
        self.assertAlmostEqual(o['tilt']['red'][1][-1], -30, delta=2)
        self.assertIsNone(balls.burst(s, dict(red=30, blue=30), ('red', 'scoring'), np.random.default_rng(1), inside=3)['tipped'])


class Pixels(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        try:
            cls.E = player.engine()
        except Exception as e:
            raise unittest.SkipTest(f'no OpenGL 4.3: {e}')
        cls.P = player.Player(pose(), light='gym', seed=4, people=0, walkers=0, decoys=0, floor_balls=0, readout=.024, engine_=cls.E, spp=8)

    def test_corners_are_geoms_corners(self):
        S = self.P._scene(0.0, dict(red=30, blue=-30), {}, [])
        xy, _ = geom.project(pose(), geom.corners44(dict(red=30, blue=-30)))
        self.assertLess(np.abs(scenes.points44(S, self.P.cam)[:, :2] - xy).max(), .01)

    def test_ball_truth_is_where_the_pixels_are(self):
        t = np.arange(0, .2, .002)
        for v, z in (((60, 20, 30), 75), ((0, 0, 0), 60), ((120, -40, -60), 68)):
            p = np.array([30, 80, z]) + np.outer(t, v)
            fr, tr = self.P.burst([dict(t=t, p=p)], dict(red=30, blue=-30), t0=.05, seconds=.04)
            b = tr['frames'][0]['balls'][0]
            m = self.P.E.read(0, player.H * (1 + (self.P.n - 1) % 2), player.W, player.H, 'mask')[:, :, 2].astype(float)
            y, x = np.nonzero(m)
            w = m[y, x]
            c = np.array([((x + .5) * w).sum(), ((y + .5) * w).sum()]) / w.sum()
            self.assertLess(np.hypot(*(c - b[1:3])), .4)
            self.assertEqual(cv2.imdecode(np.frombuffer(fr[0].jpeg, 'u1'), 1).shape, (1080, 1920, 3))

    def test_ball_truth_agrees_with_the_products_camera(self):
        t = np.arange(0, .2, .002)
        p = np.array([30, 80, 75.0]) + np.outer(t, (60, 20, 30))
        fr, tr = self.P.burst([dict(t=t, p=p)], dict(red=30, blue=-30), t0=.05, seconds=.04)
        c, b = tr['cam'], tr['frames'][0]['balls'][0]
        P = pose()
        P.cal = Cal(f=c['f'], k1=c['k1'], row_s=c['row_s'])
        when = tr['frames'][0]['t'] + b[2] / 1080 * c['row_s']
        xy, _ = geom.project(P, np.array([np.interp(when, t, p[:, k]) for k in range(3)]))
        self.assertLess(np.hypot(*(xy - b[1:3])), .05)


if __name__ == '__main__':
    unittest.main()
