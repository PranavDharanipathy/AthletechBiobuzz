"""cd vision; python -m unittest tests.test_net"""
import glob
import os
import unittest

import cv2
import numpy as np

from shotcam import net
from shotcam.types import Frame

GOLD = os.path.join(os.path.dirname(__file__), 'golden')


def picture(w=640, h=448, ball=None, seed=0):
    rng = np.random.default_rng(seed)
    im = cv2.resize(rng.integers(60, 130, (h // 32, w // 32, 3), np.uint8), (w, h), interpolation=cv2.INTER_CUBIC)
    if ball:
        x, y, r = ball
        cv2.circle(im, (int((x - .5) * 16), int((y - .5) * 16)), int(r * 16), (30, 200, 235), -1, cv2.LINE_AA, 4)
    return im


def jpeg(im, sampling=cv2.IMWRITE_JPEG_SAMPLING_FACTOR_422, q=92):
    return cv2.imencode('.jpg', im, [cv2.IMWRITE_JPEG_QUALITY, q, cv2.IMWRITE_JPEG_SAMPLING_FACTOR, sampling])[1].tobytes()


class Planes(unittest.TestCase):
    def test_same_numbers_as_opencv(self):
        im = picture(ball=(200.5, 150.5, 14))
        for s in (cv2.IMWRITE_JPEG_SAMPLING_FACTOR_422, cv2.IMWRITE_JPEG_SAMPLING_FACTOR_420, cv2.IMWRITE_JPEG_SAMPLING_FACTOR_444):
            j = jpeg(im, s)
            Y, C = net.planes(j)
            self.assertEqual((Y.shape, C.shape, Y.dtype, C.dtype), ((448, 640), (2, 224, 320), np.uint8, np.uint8))
            z = cv2.cvtColor(cv2.imdecode(np.frombuffer(j, np.uint8), 1), cv2.COLOR_BGR2YCrCb).astype(int)
            self.assertLess(np.abs(z[..., 0] - Y).mean(), 1.0)
            c = cv2.resize(z[..., 1:].astype(np.float32), (320, 224), interpolation=cv2.INTER_AREA)
            self.assertLess(np.abs(c[..., 1] - C[0]).mean(), 1.5)
            self.assertLess(np.abs(c[..., 0] - C[1]).mean(), 1.5)

    def test_broken(self):
        j = jpeg(picture())
        with self.assertRaises(ValueError):
            net.planes(b'no jpeg at all')
        self.assertEqual(net.planes(j)[0].shape, (448, 640))

    def test_box_over_the_edge(self):
        p = net.planes(jpeg(picture()))
        Y, C = net.cut(p, (-32, 416, 128, 64))
        self.assertEqual((Y.shape, C.shape), ((64, 128), (2, 32, 64)))
        self.assertTrue((Y[:, :32] == Y[:, 32:33]).all())


class Net(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.eyes = net.Eyes(device='cpu')

    def throw(self, n=7, copy=None):
        out = []
        for k in range(n):
            f = Frame(k, k / 30, k / 30, 'device', jpeg(picture(ball=(100 + 40 * k, 300 - 45 * k + 5 * k * k, 13))))
            if k == copy:
                f.copy = True
            out.append(f)
        return out

    def test_finds_a_ball(self):
        ev = self.eyes.evidence(self.throw(), (0, 0, 640, 448))
        self.assertEqual(ev.L.shape, (7, 112, 160))
        self.assertEqual(ev.L.dtype, np.float16)
        self.assertTrue(ev.seen.all())
        self.assertTrue(ev.L.min() >= -1.5 and ev.L.max() <= 6)
        for k in range(1, 6):
            j, i = np.unravel_index(int(ev.L[k].argmax()), ev.L[k].shape)
            x, y = (i + .5) * 4 + ev.dx[k, j, i], (j + .5) * 4 + ev.dy[k, j, i]
            self.assertLess(np.hypot(x - (100 + 40 * k), y - (300 - 45 * k + 5 * k * k)), 3.0, k)
            self.assertAlmostEqual(ev.rad[k, j, i], 13, delta=4)
            self.assertGreater(ev.L[k, j, i], 2)

    def test_copies_are_not_seen(self):
        ev = self.eyes.evidence(self.throw(copy=3), (0, 0, 640, 448))
        self.assertEqual(ev.seen.tolist(), [True, True, True, False, True, True, True])
        self.assertTrue((ev.L[3] == -1.5).all())
        self.assertGreater(ev.L[4].max(), 2)

    def test_box_moves_the_answer_not_the_ball(self):
        a = self.eyes.evidence(self.throw(3), (0, 0, 640, 448))
        b = self.eyes.evidence(self.throw(3), (32, 64, 320, 320))
        P = []
        for ev in (a, b):
            j, i = np.unravel_index(int(ev.L[1].argmax()), ev.L[1].shape)
            P.append((ev.x0 + (i + .5) * 4 + ev.dx[1, j, i], ev.y0 + (j + .5) * 4 + ev.dy[1, j, i]))
        self.assertLess(np.hypot(P[0][0] - P[1][0], P[0][1] - P[1][1]), 1.5)

    def test_golden(self):
        fs = sorted(glob.glob(os.path.join(GOLD, 'ball_*.npz')))
        self.assertTrue(fs)
        for f in fs:
            z = np.load(f)
            o = self.eyes.maps(z['y'], z['c'])
            p, q = 1 / (1 + np.exp(-o[0])), 1 / (1 + np.exp(-z['maps_int8'][0, 0]))
            self.assertLess(np.abs(p - q).max(), .02)

    def test_same_picture_same_answer(self):
        """a replay must give the same numbers: 6 calls, bit for bit, on every device that starts here, both nets"""
        ran = []
        x = {'y': np.stack([np.random.default_rng(k).integers(0, 255, (640, 768), np.uint8) for k in range(3)])[None], 'c': np.random.default_rng(3).integers(90, 160, (1, 6, 320, 384), np.uint8)}
        b = {'bgr': np.random.default_rng(4).integers(0, 255, (1, 3, 544, 960), np.uint8)}
        for d in net.devices():
            for path, q in ((self.eyes.path(d), x), (os.path.join(net.MODELS, 'corners.onnx'), b)):
                try:
                    s = net.session(path, d)
                except Exception:
                    continue
                a = s.run(None, q)[0]
                for _ in range(5):
                    self.assertEqual(float(np.abs(s.run(None, q)[0] - a).max()), 0.0, d + ' ' + os.path.basename(path))
                ran.append(d)
        self.assertIn('cpu', ran)
        print('same answer six times on', sorted(set(ran)))

    def test_corner_peaks(self):
        yy, xx = np.mgrid[:136, :240] + .5
        want = np.random.default_rng(1).uniform(20, 500, (44, 2))
        heat = np.exp(-((xx - want[:, 0, None, None] / 4) ** 2 + (yy - want[:, 1, None, None] / 4) ** 2) / (2 * 1.3 ** 2)).astype(np.float32)
        got = net.peaks(heat)
        self.assertLess(np.abs(got[:, :2] - want).max(), .05)

    def test_corners_answer(self):
        c = self.eyes.corners(picture(1920, 1088)[:1080])
        self.assertEqual(c.shape, (44, 3))
        self.assertTrue(((c[:, 2] >= 0) & (c[:, 2] <= 1)).all())

    def test_card(self):
        import hashlib
        c = self.eyes.card
        for f, h in c['sha256'].items():
            with open(os.path.join(net.MODELS, f), 'rb') as b:
                self.assertEqual(hashlib.sha256(b.read()).hexdigest(), h, f)


if __name__ == '__main__':
    unittest.main()
