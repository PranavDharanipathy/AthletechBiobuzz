import unittest

import numpy as np

from shotcam import geom
from tests import fakes


class Geom(unittest.TestCase):
    def test_aim_point_is_the_fields(self):
        p = geom.aim_point(geom.opening('red', 'scoring', 30))
        np.testing.assert_allclose(p, [59.258, 87.485, 60.041], atol=.02)
        p = geom.aim_point(geom.opening('blue', 'audience', -30))
        np.testing.assert_allclose(p, [84.758, 56.515, 60.041], atol=.02)

    def test_ray_undoes_project(self):
        pose = fakes.true_pose(k1=-.05, roll=3)
        X = geom.corners44(pose.tilt)
        xy, z = geom.project(pose, X)
        d = geom.ray(pose, xy)
        away = X - pose.camera
        np.testing.assert_allclose(d, away / np.linalg.norm(away, axis=1, keepdims=True), atol=1e-6)

    def test_look_at_is_level(self):
        pose = fakes.true_pose()
        np.testing.assert_allclose(pose.R @ pose.R.T, np.eye(3), atol=1e-12)
        self.assertAlmostEqual(np.linalg.det(pose.R), 1)
        a, b = geom.project(pose, [[59, 72, 40], [59, 72, 60]])[0]
        self.assertLess(b[1], a[1])

    def test_a_shot_meets_the_aim_point(self):
        for d in (45, 54, 66):
            launch, op, (t, X, V) = fakes.shot(d)
            c = fakes.crossing(op, t, X)
            self.assertAlmostEqual(c[2], geom.AIM_H, places=1)
            self.assertAlmostEqual(c[1], 0, places=6)
            self.assertTrue(200 < launch.v_guess < 330, launch.v_guess)

    def test_fake_evidence_peaks_where_the_ball_is(self):
        pose = fakes.true_pose()
        launch, op, (t, X, V) = fakes.shot(54)
        eyes = fakes.FakeEyes(pose, [(0.0, t, X)], miss=0, false=0, blur_px=0)
        stamps = np.arange(.05, .45, 1 / 30)
        ev = eyes.evidence(stamps, (0, 0, 1920, 1080))
        for k, s in enumerate(stamps):
            x, y, r = eyes.ball_px(0.0, t, X, s)
            j, i = np.unravel_index(ev.L[k].argmax(), ev.L[k].shape)
            self.assertAlmostEqual((i + .5) * 4 + ev.dx[k, j, i], x, places=3)
            self.assertAlmostEqual((j + .5) * 4 + ev.dy[k, j, i], y, places=3)


if __name__ == '__main__':
    unittest.main()
