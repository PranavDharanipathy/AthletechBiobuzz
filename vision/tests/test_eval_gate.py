import hashlib
import json
import sys
import tempfile
import unittest
from pathlib import Path

import numpy as np

VISION = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(VISION))
from eval import gate, real, split


def folder(d, weights, name='a'):
    d = Path(d)
    d.mkdir(parents=True, exist_ok=True)
    (d / 'ball.onnx').write_bytes(weights)
    (d / 'card.json').write_text(json.dumps(dict(name=name, files=dict(fp16='ball.onnx'), sha256={'ball.onnx': hashlib.sha256(weights).hexdigest()})))
    return d


class Net(unittest.TestCase):
    def setUp(self):
        self.t = tempfile.TemporaryDirectory()
        self.old, split.VISION = split.VISION, Path(self.t.name)

    def tearDown(self):
        split.VISION = self.old
        self.t.cleanup()

    def test_new_weights_during_a_run_change_neither_the_net_nor_its_name(self):
        src = folder(Path(self.t.name) / 'm', b'one')
        d, name = split.pin(src)
        folder(src, b'two', 'b')
        self.assertEqual((d / 'ball.onnx').read_bytes(), b'one')
        self.assertEqual(split.net_name(d), name)
        self.assertNotEqual(split.pin(src)[1], name)

    def test_a_row_carries_the_pinned_name_not_the_one_on_disk(self):
        old, gate.NET[0] = gate.NET[0], 'pinned@1'
        try:
            self.assertEqual(gate.row('N1', 'x', 1., '>=', 0, 1)['net'], 'pinned@1')
        finally:
            gate.NET[0] = old


class Rows(unittest.TestCase):
    def test_limits_and_nan(self):
        self.assertEqual(gate.row('N1', 'x', .93, '>=', .93, 1, net=False)['verdict'], 'pass')
        self.assertEqual(gate.row('N1', 'x', .9299, '>=', .93, 1, net=False)['verdict'], 'FAIL')
        self.assertEqual(gate.row('N1', 'x', float('nan'), '<=', 2, 1, net=False)['verdict'], 'FAIL')

    def test_two_nets_stand_side_by_side(self):
        old, gate.OUT = gate.OUT, None
        with tempfile.TemporaryDirectory() as t:
            gate.OUT = Path(t) / 'g.tsv'
            try:
                for n, v in (('a', .5), ('b', .6), ('a', .7)):
                    gate.NET[0] = n
                    gate.save([gate.row('N1', 'x', v, '>=', .93, 1)])
                self.assertEqual({r['net']: r['value'] for r in gate.load()}, {'a': '0.7', 'b': '0.6'})
            finally:
                gate.OUT, gate.NET[0] = old, None


class Marks(unittest.TestCase):
    def test_one_mark_serves_one_ball(self):
        P = np.array([[10., 10, 5, .9]])
        self.assertEqual(real.assign(P, np.array([[9., 10], [12., 10]]), [8, 8]).tolist(), [0, -1])

    def test_only_inside_the_reach(self):
        P = np.array([[10., 10, 5, .9]])
        self.assertEqual(real.assign(P, np.array([[18.1, 10]]), [8]).tolist(), [-1])

    def test_range_draws_videos_not_balls(self):
        g = {'a': [1.] * 100, 'b': [0.] * 100}
        lo, hi = real.by_video(g, lambda q: float(np.mean(q)))
        self.assertEqual((lo, hi), (0., 1.))


class Poses(unittest.TestCase):
    """the judge of P3 and P4: everything a pose claims counts, for both HIVEs"""

    def scene(self):
        import numpy as np
        from shotcam import geom
        from shotcam.types import Cal, Pose
        R, t = geom.look_at(np.array([-50., 100, 45]), np.array([72., 72, 42]), 0.)
        tilt = {'red': -30., 'blue': 30.}
        inner = lambda o: o.bottom + o.poly @ np.stack([o.U, o.H])
        ribs = {c: [np.stack([inner(geom.opening(c, e, tilt[c]))] * 2, 1).tolist() for e in ('scoring', 'audience') for _ in geom.RIMS] for c in tilt}
        r = dict(R=np.asarray(R).tolist(), C=(-np.asarray(R).T @ t).tolist(), f=1274., k1=.02, k2=0., cx=960., cy=540., tilt=tilt, ribs=ribs)
        return r, Pose(R, t, Cal(f=1274., k1=.02), dict(tilt), {'red': 'audience', 'blue': 'scoring'})

    def test_the_true_pose_is_right(self):
        from eval import real
        r, p = self.scene()
        self.assertEqual([(c, s) for c, s, _ in real.claims(p, r)], [('red', True), ('blue', True)])
        self.assertLess(max(e for _, _, e in real.claims(p, r)), .05)

    def test_the_other_hive_counts_too_and_silence_does_not(self):
        from eval import real
        r, p = self.scene()
        p.up['blue'] = 'audience'
        self.assertFalse(dict((c, s) for c, s, _ in real.claims(p, r))['blue'])
        p.up['blue'] = '?'
        self.assertEqual([c for c, _, _ in real.claims(p, r)], ['red'])

    def test_a_shifted_camera_is_seen(self):
        from eval import real
        r, p = self.scene()
        p.t = p.t + [1.5, 0, 0]
        self.assertGreater(min(e for _, _, e in real.claims(p, r)), 1.3)


if __name__ == '__main__':
    unittest.main()
