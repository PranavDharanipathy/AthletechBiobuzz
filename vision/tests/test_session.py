import json
import math
import os
import shutil
import tempfile
import time
import unittest
from pathlib import Path

import numpy as np

from shotcam import session
from shotcam.session import Log, Session, plain, read, revive
from shotcam.types import Burst, Check, Frame
from tests import fakes


class Folder(unittest.TestCase):
    def setUp(self):
        self.root = Path(tempfile.mkdtemp(prefix='shotcam-'))

    def tearDown(self):
        shutil.rmtree(self.root, ignore_errors=True)

    def test_every_float_comes_back_the_same(self):
        rng = np.random.default_rng(0)
        ball = fakes.fake_ball(h=rng.normal(), u=1 / 3, p_in=None)
        ball.b = rng.normal(size=9)
        pose = fakes.true_pose()
        b = Burst(3, 45.0, 45.1, .3, 1460.0, rng.normal(1460, 5, 20).tolist(), [ball], pose_before=pose)
        c = revive(json.loads(json.dumps(plain(b))))
        self.assertEqual(json.dumps(plain(b)), json.dumps(plain(c)))
        np.testing.assert_array_equal(c.pose_before.R, pose.R)
        np.testing.assert_array_equal(c.balls[0].b, ball.b)
        self.assertIsNone(c.balls[0].p_in)

    def test_nan_and_infinity_survive(self):
        c = revive(json.loads(json.dumps(plain(Check('x', 0, math.nan, math.inf)))))
        self.assertTrue(math.isnan(c.value) and c.limit == math.inf)

    def test_a_torn_or_changed_line_is_left_out(self):
        p = self.root / 'a.jsonl'
        log = Log(p)
        for i in range(5):
            log.add({'i': i})
        log.close()
        raw = p.read_bytes()
        p.write_bytes(raw[:-4])
        self.assertEqual(([r['i'] for r in read(p)[0]], read(p)[1]), ([0, 1, 2, 3], 1))
        log = Log(p)
        log.add({'i': 9})
        log.close()
        self.assertEqual([r['i'] for r in read(p)[0]], [0, 1, 2, 3, 9])
        p.write_bytes(raw.replace(b'"i":2', b'"i":7'))
        self.assertEqual([r['i'] for r in read(p)[0]], [0, 1, 3, 4])

    def test_any_single_changed_byte_is_noticed(self):
        p = self.root / 'a.jsonl'
        log = Log(p)
        log.add({'speed': 1455.5, 'name': 'a'})
        log.close()
        raw = p.read_bytes()
        for i in range(len(raw) - 1):
            p.write_bytes(raw[:i] + bytes([raw[i] ^ 1]) + raw[i + 1:])
            got = read(p)[0]
            self.assertTrue(got == [] or got == [{'speed': 1455.5, 'name': 'a'}], (i, got))

    def test_frames_come_back(self):
        s = Session.new(self.root)
        v = [Frame(i, i / 30, i / 30 + .04, 'device', os.urandom(1000 + i)) for i in range(20)]
        crc = s.save_frames('burst_001', v)
        w = s.frames('burst_001', crc)
        self.assertEqual([(f.t, f.t_arrive, f.jpeg) for f in v], [(f.t, f.t_arrive, f.jpeg) for f in w])
        p = s.dir / 'frames' / 'burst_001.bin'
        p.write_bytes(p.read_bytes()[:-1])
        with self.assertRaises(OSError):
            s.frames('burst_001', crc)
        s.close()

    def test_which_session_goes_on(self):
        self.assertIsNone(Session.unfinished(self.root))
        s = Session.new(self.root, '20261230-100000')
        s.add('jobs', {'k': 1, 'job': 'pose'})
        self.assertIsNone(Session.unfinished(self.root), 'nothing shot yet: a new one is as good')
        s.add('jobs', {'k': 2, 'job': 'burst', 'id': 1})
        (self.root / 'rehearsal').mkdir()
        got = Session.unfinished(self.root)
        self.assertEqual(got.dir, s.dir)
        got.close()
        self.assertIsNone(Session.unfinished(self.root, time.time() + session.GO_ON_S + 9), 'yesterday')
        s.end('saved')
        self.assertIsNone(Session.unfinished(self.root))
        s.close()

    def test_two_starts_in_one_second(self):
        a, b = Session.new(self.root, 'x'), Session.new(self.root, 'x')
        self.assertNotEqual(a.dir, b.dir)
        a.close(), b.close()

    def test_a_reader_writes_nothing(self):
        s = Session.new(self.root, 'x')
        s.close()
        before = sorted(p.name for p in s.dir.rglob('*'))
        r = Session(s.dir, write=False)
        r.add('jobs', {}), r.say('x'), r.end('x'), r.table({})
        self.assertEqual(before, sorted(p.name for p in s.dir.rglob('*')))

    def test_pictures_are_only_pictures(self):
        s = Session.new(self.root, 'x')
        s.save_frames('pose_001', [])
        s.add('jobs', {'k': 1})
        self.assertEqual([p.name for p in session.pictures(self.root)], ['pose_001.bin'])
        s.close()


if __name__ == '__main__':
    unittest.main()
