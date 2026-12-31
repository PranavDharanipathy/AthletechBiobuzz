"""Whole sessions on the toy field, on a clock that isn't the wall's. The two real processes are in Processes"""
import json
import shutil
import tempfile
import time
import unittest
from pathlib import Path
from unittest import mock

import numpy as np

from shotcam import page, trust, worker
from shotcam.app import App
from shotcam.session import Session, plain, read
from tests import fakes, fastworld
from tests.fastworld import PARTS, Clock, World

DT = 1 / 30


class Run:
    """one App with everything it needs, stepped by hand"""

    def __init__(self, folder=None, world=None, clock=None, **kw):
        self.root = Path(tempfile.mkdtemp(prefix='shotcam-')) if folder is None else Path(folder).parent
        self.clock = clock or Clock()
        self.world = world or World(self.clock, **kw)
        self.session = Session(folder) if folder else Session.new(self.root, 'a')
        self.clicks = True  # somebody does what the page asks for first
        self.app = App(self.session, self.world, self.world, worker.Inline(self.session.dir, PARTS, self.session), self.clock)

    def step(self):
        self.clock.t += DT
        self.world.advance(DT)
        while (f := self.world.read()) is not None:
            self.app.on_frame(f)
        self.app.tick()
        self.app.pulse()
        if self.clicks and self.app.big.startswith('Click the 4') and not self.app.clicks and not self.app.pending:
            self.app.press('corners', xy=[[1, 1], [2, 2], [3, 3], [4, 4]])

    def go(self, seconds, until=lambda r: False):
        for _ in range(int(seconds / DT)):
            self.step()
            if until(self):
                return True
        return False

    def finish(self, seconds=900):
        return self.go(seconds, lambda r: r.app.saved or r.app.failed)

    def seen(self):
        return self.app.phase, self.app.big


def table_of(folder):
    return json.loads((Path(folder) / 'table.json').read_text())['table']


class Whole(unittest.TestCase):
    def tearDown(self):
        for r in getattr(self, 'runs', []):
            r.session.close()
            shutil.rmtree(r.root, ignore_errors=True)

    def run_(self, *a, **kw):
        r = Run(*a, **kw)
        self.runs = getattr(self, 'runs', []) + [r]
        return r

    def test_start_to_saved_table(self):
        r = self.run_()
        self.assertTrue(r.finish(), r.seen())
        self.assertIsNotNone(r.app.saved, r.seen())
        self.assertEqual(len(r.app.plan['bursts']), 12)
        self.assertEqual(r.world.saved, r.app.sent['id'])
        self.assertEqual([len(b.balls) for b in r.app.plan['bursts']], [4] * 12)
        for j in r.session.read('jobs'):
            if j['job'] == 'burst':
                t0, t1 = j['open_s']
                f = r.session.frames(j['frames'], j['crc'])
                self.assertTrue(1.5 < t1 - t0 < 4 and f[0].t < t0 - 3 and f[-1].t > t1 + 1.6, (j['id'], t0, t1, f[0].t, f[-1].t))
        want = np.interp(fastworld.D, fastworld.D, fastworld.OLD) * r.world.better + r.world.bend * (fastworld.D - 50) / 20
        self.assertLess(np.abs(np.array(r.app.saved.v) - want).max(), 12)
        self.assertTrue((r.session.dir / 'end.json').exists())
        self.assertTrue(json.loads((r.session.dir / 'table.json').read_text())['saved'])

    def test_replay_is_bit_identical(self):
        r = self.run_(seed=5)
        self.assertTrue(r.finish())
        brain, diff = worker.replay(r.session.dir, PARTS)
        self.assertEqual(diff, [])
        self.assertEqual(json.dumps(plain(brain.tuner.table())), json.dumps(table_of(r.session.dir)))

    def test_replay_notices_a_changed_picture(self):
        r = self.run_(seed=5)
        r.go(300, lambda r: len(r.app.plan.get('bursts', [])) >= 2)
        f = next(r.session.dir.glob('frames/burst_*.bin'))
        raw = bytearray(f.read_bytes())
        raw[len(raw) // 2] ^= 1
        f.write_bytes(raw)
        self.assertTrue(worker.replay(r.session.dir, PARTS)[1])

    def test_never_shoots_blind(self):
        """whatever breaks in a burst: the blocker is shut within the robot's 0.4 s and the burst isn't counted"""
        def camera(r): r.world.frozen = True
        def hive(r): r.world.hidden = True
        def cable(r): r.world.unplugged = True
        def stop(r): r.app.press('stop')
        def crash(r): r.app.plan = None
        def tip(r): r.world.up = 'audience'
        for name, fault in dict(camera=camera, hive=hive, cable=cable, stop=stop, crash=crash, tip=tip).items():
            with self.subTest(name):
                r = self.run_(seed=2)
                self.assertTrue(r.go(300, lambda r: r.world.step == 'SHOOT' and r.world.shot == 1), r.seen())
                before, t = len(r.app.plan['bursts']), r.clock()
                fault(r)
                for _ in range(30):
                    r.clock.t += DT
                    r.world.advance(DT)
                    while (f := r.world.read()) is not None:
                        r.app.on_frame(f)
                    try:
                        r.app.tick()
                    except Exception as e:
                        r.app.safe.trip(str(e))
                    r.app.pulse()
                self.assertNotEqual(r.world.step, 'SHOOT')
                self.assertLess(max(a for a, *_ in r.world.fed) - t, .55)
                r.world.frozen = r.world.hidden = r.world.unplugged = False
                r.world.up = 'scoring'
                if name == 'crash':
                    r.app.plan = r.app.brain.brain.plan()
                r.app.press('go')
                spent = r.world.spent
                self.assertTrue(r.go(200, lambda r: len(r.app.plan['bursts']) > before), r.seen())
                if name != 'tip':  # what flew before a tip counts: test_a_hive_that_tips_under_the_balls_...
                    self.assertGreater(r.app.plan['bursts'][-1].id, spent)

    def test_the_page_never_sees_half_a_change(self):
        """while STOPPED is on, no moment shows anything else"""
        r = self.run_()
        r.go(60, lambda r: r.app.phase == 'drive')
        r.app.press('stop')
        r.step()
        seen, real = set(), r.app.show
        r.app.show = lambda *a: (real(*a), seen.add(r.app.phase))
        r.go(2)
        self.assertEqual(seen, {'stopped'})

    def test_no_memory_is_a_stop_with_a_cure(self):
        from shotcam.app import Threads
        r = self.run_()
        t = Threads(r.app)

        def breaks():
            if r.app.safe.why:
                r.app.stop.set()
                return
            raise MemoryError
        t.guard(breaks, 'camera')
        self.assertTrue(r.world.halt)
        self.assertIn('close other programs', r.app.safe.why)

    def test_stop_goes_out_before_the_brain_wakes(self):
        r = self.run_()
        r.go(300, lambda r: r.world.step == 'SHOOT')
        r.app.press('stop')
        self.assertTrue(r.world.halt)
        self.assertEqual((r.world.w['eyes'], r.world.w['stop']), (0, 1))

    def test_an_empty_battery_is_the_big_sentence(self):
        r = self.run_()
        r.go(60, lambda r: r.app.phase == 'drive')
        r.world.battery = 10.2
        r.go(1)
        self.assertNotEqual(r.app.phase, 'battery', 'a short dip is normal')
        r.go(4)
        self.assertEqual((r.app.phase, r.app.big), ('battery', 'Put in a charged battery'))
        r.world.battery = 12.5
        self.assertTrue(r.go(100, lambda r: len(r.app.plan['bursts']) == 1))

    def test_no_speed_the_robot_would_take_from_here(self):
        """wheel off and the way to go, on both screens, until the robot stands better"""
        from unittest import mock

        from shotcam import tune
        r = self.run_()
        r.go(60, lambda r: r.app.phase == 'drive')
        with mock.patch.object(tune, 'ask_speed', lambda *a: (None, 'Closer by 2 in')):
            r.go(5)
            self.assertEqual((r.app.big, r.world.w['l1'], r.world.w['speed']), ('Closer by 2 in', 'Closer by 2 in', 0))
        self.assertTrue(r.go(60, lambda r: len(r.app.plan['bursts']) == 1), r.seen())

    def test_a_hive_that_tips_under_the_balls_keeps_what_flew_before(self):
        r = self.run_(seed=8)
        r.go(100, lambda r: r.world.step == 'SHOOT' and r.world.shot == 3)
        r.go(.2, lambda r: False)
        r.world.up = 'audience'
        self.assertTrue(r.go(20, lambda r: len(r.app.plan['bursts']) == 1), r.seen())
        self.assertIn('see the HIVE', r.world.end)
        b = r.app.plan['bursts'][0]
        self.assertTrue(b.used)
        self.assertGreaterEqual(len(b.balls), 3)
        self.assertTrue(any(k.outcome != '?' for k in b.balls))
        self.assertTrue(r.go(30, lambda r: r.app.phase == 'tip'), r.seen())
        r.world.up = 'scoring'
        self.assertTrue(r.go(100, lambda r: len(r.app.plan['bursts']) == 2), r.seen())
        self.assertEqual(worker.replay(r.session.dir, PARTS)[1], [])

    def test_no_burst_starts_on_the_drawing_of_a_tipped_hive(self):
        """a quick person: back from the tip and the trigger at once. The app holds until the drawing is right, and the worker finds the HIVE from a tipped one too"""
        r = self.run_(seed=5, quick=4.0)
        self.assertTrue(r.go(200, lambda r: len(r.app.plan.get('bursts', [])) == 6 and not r.app.pending), r.seen())
        self.assertTrue(all(b.used for b in r.app.plan['bursts']), [b.why for b in r.app.plan['bursts']])
        # and if it happens all the same
        brain = r.app.brain.brain
        job = [j for j in r.session.read('jobs') if j['job'] == 'burst'][-1]
        p = brain.pose
        brain.pose = worker.changed(p, up={**p.up, 'red': 'audience'}, tilt={**p.tilt, 'red': -30.0})
        got = brain.run_burst(job)['burst']
        self.assertTrue(got.used, got.why)
        self.assertEqual(got.pose_before.up['red'], 'scoring')

    def test_a_burst_on_the_hive_that_was_hidden(self):
        """the drawing was made for the other HIVE: ours is found from nothing before anything is judged"""
        r = self.run_(seed=5)
        self.assertTrue(r.go(200, lambda r: len(r.app.plan.get('bursts', [])) == 2 and not r.app.pending), r.seen())
        brain = r.app.brain.brain
        job = [j for j in r.session.read('jobs') if j['job'] == 'burst'][-1]
        p = brain.pose
        brain.pose = worker.changed(p, up={**p.up, 'red': '?'}, tilt={**p.tilt, 'red': -30.0})
        got = brain.run_burst(job)['burst']
        self.assertTrue(got.used, got.why)
        self.assertEqual((got.pose_before.up['red'], got.pose_before.tilt['red']), ('scoring', 30.0))

    def test_follow_leaves_a_hidden_hive_alone(self):
        """a '?' is no tip: its tilt stays"""
        p = fakes.true_pose()
        p.up['blue'] = '?'
        asked = []

        class hive:
            @staticmethod
            def refine(imgs, pose, color=None):
                asked.append(pose)
                return worker.changed(pose, ok=len(asked) > 1, up={'red': 'audience', 'blue': '?'})
        q = worker.follow(hive, [None], p, 'red')
        self.assertTrue(q.ok)
        self.assertEqual(asked[1].tilt, {'red': -30.0, 'blue': -30.0})
        p.tilt['blue'] = 30.0
        asked.clear()
        worker.follow(hive, [None], p, 'red')
        self.assertEqual(asked[1].tilt, {'red': -30.0, 'blue': 30.0})

    def test_the_lens(self):
        """noise between two good poses is no cropping, 12 % is, and it goes green again by itself"""
        import numpy as np
        from shotcam import trust
        real, k, sd = fastworld.hive.solve, [1.0], [.02]

        def lensed(p):
            cov = np.eye(8) * 1e-6
            cov[6, 6] = sd[0] ** 2
            return worker.changed(p, cov=cov, cal=worker.changed(p.cal, f=p.cal.f * k[0]))
        from unittest import mock
        refine = fastworld.hive.refine
        with mock.patch.object(fastworld.hive, 'solve', staticmethod(lambda *a, **q: lensed(real(*a, **q)))), mock.patch.object(fastworld.hive, 'refine', staticmethod(lambda *a, **q: lensed(refine(*a, **q)))):
            r = self.run_(seed=5)
            self.assertTrue(r.go(200, lambda r: len(r.app.plan.get('bursts', [])) == 1 and not r.app.pending), r.seen())
            f = r.app.cal.f
            k[0] = 1.04
            self.assertTrue(r.go(200, lambda r: len(r.app.plan['bursts']) == 3 and not r.app.pending), r.seen())
            self.assertEqual(r.app.zoom, 0)
            k[0] = 1.12
            self.assertTrue(r.go(200, lambda r: 'cropping' in r.app.big), r.seen())
            self.assertEqual(r.world.w['eyes'], 0)
            k[0] = 1.0
            n = len(r.app.plan['bursts'])
            self.assertTrue(r.go(30, lambda r: r.app.checks[0].state == trust.GREEN), r.seen())
            self.assertLess(abs(r.app.cal.f / f - 1), .05, 'the cropped looks teach nothing')
            self.assertTrue(r.go(200, lambda r: len(r.app.plan['bursts']) > n), r.seen())

    def test_windows_crops_the_picture(self):
        """the still picture's own size says it, whatever the lens numbers are; green again by itself, or taken as it is"""
        from unittest import mock
        k = [1.0]
        with mock.patch.object(worker, 'framing', lambda a, b: (k[0], .3)):
            r = self.run_(seed=5)
            self.assertTrue(r.go(200, lambda r: len(r.app.plan.get('bursts', [])) == 2 and not r.app.pending), r.seen())
            self.assertEqual(r.app.zoom, 0)
            k[0] = 1.12
            r.app.look(fresh=True)
            self.assertTrue(r.go(10, lambda r: 'cropping' in r.app.big), r.seen())
            r.go(1, lambda r: False)
            self.assertEqual((r.world.w['eyes'], r.app.buttons), (0, ['again']))
            k[0] = 1.0
            self.assertTrue(r.go(20, lambda r: r.app.checks[0].state == trust.GREEN), r.seen())
            self.assertTrue(r.go(200, lambda r: len(r.app.plan['bursts']) == 3 and not r.app.pending), r.seen())
            k[0] = 1.12
            r.app.look(fresh=True)
            self.assertTrue(r.go(10, lambda r: 'cropping' in r.app.big), r.seen())
            r.app.press('again')
            r.step()
            self.assertTrue([j for j in r.session.read('jobs') if j.get('base')])
            k[0] = 1.0  # against the new picture
            self.assertTrue(r.go(200, lambda r: len(r.app.plan['bursts']) == 4 and not r.app.pending), r.seen())
            self.assertEqual(r.app.zoom, 0)

    def test_no_healthy_picture_is_called_cropped(self):
        """every recorded session without that fault: warm, glare, dark, gym, tipped HIVEs, people; as it is, as 720p, darker and brighter. SHOTCAM_ALL=folder;folder: every recording in there"""
        import os

        import cv2
        many = os.environ.get('SHOTCAM_ALL')
        roots = [Path(p) for p in many.split(';')] if many else [Path(__file__).resolve().parents[1] / 'data' / 'eval' / 'matrix' / 'sessions']
        folders = [d for root in roots if root.exists() for d in sorted(root.iterdir()) if 'cropped' not in d.name and (d / 'jobs.jsonl').exists()]
        if not folders:
            self.skipTest('no recordings on this PC')
        curve = lambda im, g: cv2.LUT(im, np.uint8(255 * (np.arange(256) / 255) ** g))
        looks = {'as it is': lambda im: im, '720p': lambda im: cv2.resize(im, (1280, 720), interpolation=cv2.INTER_AREA), 'darker': lambda im: curve(im, 1.6), 'brighter': lambda im: curve(im, .6)}
        n, blind, wrong, far = 0, 0, [], 0.0
        for d in folders:
            s = Session(d, write=False)
            jobs = [j for j in s.read('jobs') if j.get('frames') and (d / 'frames').exists() and list((d / 'frames').glob(j['frames'] + '*'))]
            if len(jobs) < 2:
                continue
            first = worker.small(worker.image(s.frames(jobs[0]['frames'])[-1].jpeg))
            for j in jobs[1:] if many else [jobs[1], jobs[-1]]:
                im = worker.image(s.frames(j['frames'])[-1].jpeg)
                for name, look in looks.items():
                    seen = worker.framing(first, worker.small(look(im)))
                    n += 1
                    blind += seen is None
                    if seen is not None:
                        far = max(far, abs(seen[0] - 1))
                        if abs(seen[0] - 1) >= worker.ZOOMED:
                            wrong.append((d.name, j['k'], name, seen))
        if many:
            print(f'{len(folders)} sessions, {n} pictures, {blind} too little to see, farthest from 1: {far:.4f}, called cropped: {wrong}')
        self.assertEqual(wrong, [])

    def test_framing_measures_a_zoom(self):
        import cv2
        rng = np.random.default_rng(0)
        im = np.kron(rng.integers(0, 255, (54, 96), 'u1'), np.ones((20, 20), 'u1'))[..., None].repeat(3, 2)
        for k in (1.0, 1.06, 1.12, 1 / 1.12):
            z = cv2.warpAffine(im, np.float32([[k, 0, (1 - k) * 960], [0, k, (1 - k) * 540]]), (1920, 1080))
            scale, shift = worker.framing(worker.small(im), worker.small(z))
            self.assertAlmostEqual(scale, k, delta=.005)
            self.assertLess(shift, 2)
        self.assertIsNone(worker.framing(worker.small(im * 0), worker.small(im)))

    def test_a_wobbling_pose_is_no_moved_laptop(self):
        """the poses say .35 in; the picture says whether it slid"""
        p = fakes.true_pose()
        q = worker.changed(p, weak=False, ref=b'x')

        class hive:
            OWN = .7
            slid, own, by = .003, .9, .35
            moved = staticmethod(lambda a, b, color=None: hive.by)
            _still = staticmethod(lambda imgs, pose: (pose, hive.slid, {'red': hive.own, 'blue': 0, 'frame': 1}))
        self.assertEqual(worker.shift(hive, q, p, 'red', [None]), .003)
        hive.slid = .18
        self.assertEqual(worker.shift(hive, q, p, 'red', [None]), .35)
        hive.slid, hive.own = .003, .5
        self.assertEqual(worker.shift(hive, q, p, 'red', [None]), .35, 'the CELL itself moved')
        hive.slid, hive.own = float('nan'), .9
        self.assertEqual(worker.shift(hive, q, p, 'red', [None]), .35, "can't tell = moved")

    def test_the_replay_command(self):
        import contextlib
        import io

        from shotcam import __main__ as main
        r = self.run_(seed=5)
        self.assertTrue(r.go(200, lambda r: len(r.app.plan.get('bursts', [])) == 2 and not r.app.pending), r.seen())
        said = io.StringIO()
        with contextlib.redirect_stdout(said):
            code = main.replay(str(r.session.dir), PARTS)
        self.assertEqual((code, said.getvalue().strip().splitlines()[-1]), (0, 'identical'), said.getvalue())

    def test_replay_compares_what_was_written_down(self):
        """a later step that works on the balls of a result is no difference"""
        from unittest import mock
        real = worker.Brain.apply_burst

        def works_on(self, job, res):
            real(self, job, res)
            for k in res['burst'].balls:
                k.cov = k.cov * 1.5
        with mock.patch.object(worker.Brain, 'apply_burst', works_on):
            r = self.run_(seed=5)
            self.assertTrue(r.go(200, lambda r: len(r.app.plan.get('bursts', [])) == 2 and not r.app.pending), r.seen())
            self.assertEqual(worker.replay(r.session.dir, PARTS)[1], [])

    def test_replay_tells_rounding_from_a_decision(self):
        """a digit far behind the point is said but is no failure; a ball judged otherwise or a moved table is"""
        from unittest import mock
        r = self.run_(seed=5)
        self.assertTrue(r.go(200, lambda r: len(r.app.plan.get('bursts', [])) == 5 and not r.app.pending), r.seen())
        brain, diff = worker.replay(r.session.dir, PARTS)
        self.assertEqual((diff, brain.wrong), ([], []))
        self.assertIn('the table is the same to the last bit', brain.report)
        self.assertIn('program: the same', brain.report)
        fit, outcome = fastworld.flight.fit, fastworld.flight.outcome

        def nudged(by):
            def f(*a):
                k = fit(*a)
                k.h += by
                return k
            return staticmethod(f)
        with mock.patch.object(fastworld.flight, 'fit', nudged(1e-7)):
            brain, diff = worker.replay(r.session.dir, PARTS)
        self.assertTrue(diff)
        self.assertEqual(brain.wrong, [])
        with mock.patch.object(fastworld.flight, 'fit', nudged(2.0)):
            self.assertTrue(any('table' in w for w in worker.replay(r.session.dir, PARTS)[0].wrong))
        with mock.patch.object(fastworld.flight, 'outcome', staticmethod(lambda *a: ('?', None))):
            self.assertTrue(any('outcomes' in w for w in worker.replay(r.session.dir, PARTS)[0].wrong))
        self.assertIs(fastworld.flight.outcome, outcome)

    def test_glare(self):
        """balls lost in it stop everything; found across it: go on; not judged at rest: heights without outcomes; glare that moves is tested again"""
        spot, other = [900.0, 300.0, 1100.0, 460.0, .9], [600.0, 600.0, 820.0, 760.0, 1.0]
        r = self.run_(seed=5)
        r.world.shine = {'glare': [spot], 'through': .8}
        self.assertTrue(r.go(40, lambda r: 'Glare hides' in r.app.big), r.seen())
        self.assertEqual((r.app.small, r.world.w['eyes']), ('Turn the lamp away from the CELL. ' + trust.HELPS + trust.BY_HAND, 0))
        self.assertEqual(r.app.glare['spots'], [spot])
        r.go(5, lambda r: False)
        self.assertEqual(len(r.world.launches) if hasattr(r.world, 'launches') else 0, 0)
        r.world.shine = {'glare': [spot], 'through': 1, 'rests': .5}
        r.app.press('again')
        self.assertTrue(r.go(200, lambda r: len(r.app.plan.get('bursts', [])) == 1 and not r.app.pending), r.seen())
        light = r.app.checks[2]
        self.assertEqual(light.state, trust.YELLOW)
        self.assertIn('not always whether it stayed in', light.say)
        b = r.app.plan['bursts'][0]
        self.assertTrue(b.used)
        self.assertEqual({k.outcome for k in b.balls}, {'?'})
        self.assertTrue(all(np.isfinite(k.h) for k in b.balls))
        n = sum(j['job'] == 'light' for j in r.session.read('jobs'))
        r.world.shine = {'glare': [other], 'through': 1, 'rests': 1}
        self.assertTrue(r.go(200, lambda r: len(r.app.plan['bursts']) == 8 and not r.app.pending), r.seen())
        self.assertEqual(sum(j['job'] == 'light' for j in r.session.read('jobs')), n + 1, 'once, not again and again')
        self.assertEqual(r.app.checks[2].state, trust.GREEN)
        self.assertNotEqual({k.outcome for k in r.app.plan['bursts'][-1].balls}, {'?'})
        self.assertEqual(worker.replay(r.session.dir, PARTS)[1], [])

    def test_fresh_glare(self):
        from shotcam.app import fresh_glare
        box, a = (0, 0, 1280, 1080), [400.0, 400.0, 600.0, 520.0, .9]
        self.assertEqual(fresh_glare([a], [a], box), 0)
        self.assertEqual(fresh_glare([a], [[430.0, 420.0, 630.0, 540.0, .9]], box), 0, 'it trembles')
        self.assertGreater(fresh_glare([a], [[900.0, 400.0, 1100.0, 520.0, .9]], box), .01)
        self.assertEqual(fresh_glare([a], [], box), 0)
        self.assertEqual(fresh_glare([], [[1500.0, 400.0, 1700.0, 520.0, .9]], box), 0, 'no ball flies there')
        self.assertEqual(fresh_glare([], [a], None), 0)

    def test_the_folder_tells_everything(self):
        """one bad first session has to be understood at home: versions, model, camera asked and read back, robot, and the pictures of a spoilt burst"""
        r = self.run_(seed=5)
        r.world.info = {'name': 'Webcam', 'settings': {'exposure': {'want': -7, 'value': -6, 'ok': False}}, 'metered': {}, 'effects': {}}
        self.assertTrue(r.go(100, lambda r: r.world.step == 'SHOOT'), r.seen())
        r.app.care()
        r.app.drop('The cable came out')
        self.assertTrue(r.go(100, lambda r: any(j['job'] == 'lost' for j in r.session.read('jobs'))), r.seen())
        r.world.info['settings']['exposure']['ok'] = True
        r.app.care()
        r.app.care()
        about = json.loads((r.session.dir / 'about.json').read_text())
        for k in ('code', 'net', 'python', 'windows', 'packages', 'device', 'camera', 'health', 'robot', 'worker_restarts'):
            self.assertIn(k, about)
        self.assertIn('numpy', about['packages'])
        self.assertEqual([c['camera']['settings']['exposure']['ok'] for c in r.session.read('checks') if (c.get('camera') or {}).get('settings')], [False, True])
        lost = next(j for j in r.session.read('jobs') if j['job'] == 'lost')
        self.assertGreater(len(r.session.frames(lost['frames'], lost['crc'])), 20)
        self.assertTrue(r.go(100, lambda r: len(r.app.plan.get('bursts', [])) == 1 and not r.app.pending), r.seen())
        self.assertIn('First burst: 4 of 4 balls seen', r.app.word)

    def test_the_camera_is_looked_at_again_and_again(self):
        """before the HIVE is found, then for the place where balls fly, then after every burst; only a changed setting costs a light test"""
        calls, why = [], ['set']

        def settle(box=None):
            calls.append(box)
            return {'metered': {'why': why[0]}}
        r = self.run_(seed=5)
        app = r.app
        r.world.settle, r.world.info = settle, {'exposure_s': (1 / 64, 'read')}
        app.settled = app.weighed = False

        def wait(f, seconds=200):
            # settle() has a thread of real time, the rest runs on the toy clock
            for _ in range(400):
                if r.go(seconds / 400, f):
                    return True
                time.sleep(.002)
            return False
        lights = lambda: [j for j in r.session.read('jobs') if j['job'] == 'light']
        self.assertTrue(wait(lambda r: len(lights()) == 1 and not app.pending), r.seen())
        self.assertIsNone(calls[0])
        self.assertIsNotNone(calls[1])
        self.assertEqual(lights()[0]['exposure'], 1 / 64)
        why[0] = 'kept'
        self.assertTrue(wait(lambda r: len(app.plan.get('bursts', [])) == 3 and not app.pending), r.seen())
        self.assertGreaterEqual(len(calls), 4)
        self.assertEqual(len(lights()), 1, 'nothing changed')
        why[0] = 'white'
        self.assertTrue(wait(lambda r: app.unlit), r.seen())
        why[0] = 'kept'
        self.assertTrue(wait(lambda r: len(lights()) == 2 and not app.pending), r.seen())
        jobs = r.session.read('jobs')
        k = lights()[1]['k']
        before = [j for j in jobs if j['k'] < k][-1]
        self.assertEqual((before['job'], before.get('relit')), ('pose', True), 'the pose first, then the light')
        for j in (before, lights()[1]):
            self.assertGreaterEqual(min(f.t for f in r.session.frames(j['frames'], j['crc'])), app.set_at, 'no picture from before')
        self.assertEqual(app.checks[2].state, trust.GREEN)

    def test_a_new_setting_gives_the_pose_a_new_picture(self):
        """a HIVE only a person can see is watched by its picture: after a new camera setting by the new one, without asking again"""
        r = self.run_(seed=7)
        r.world.pale = True
        self.assertTrue(r.go(20, lambda r: r.app.phase == 'place' and 'corners' in r.app.buttons), r.seen())
        r.app.press('corners', xy=[[1, 1], [2, 2], [3, 3], [4, 4], [5, 5], [6, 6]][:4])
        self.assertTrue(r.go(20, lambda r: 'Four points' in r.app.big), r.seen())
        r.app.press('corners', xy=[[5, 5], [6, 6]], feet=True)
        self.assertTrue(r.go(20, lambda r: r.app.phase == 'confirm'), r.seen())
        r.app.press('fits')
        self.assertTrue(r.go(200, lambda r: len(r.app.plan['bursts']) == 1 and r.app.phase == 'drive' and not r.app.pending), r.seen())
        brain, n = r.app.brain.brain, len(r.session.read('jobs'))
        tests = sum(j['job'] == 'light' for j in r.session.read('jobs'))
        mine = brain.ref
        r.app.set_at, r.app.relit = r.clock(), True
        self.assertTrue(r.go(60, lambda r: sum(j['job'] == 'light' for j in r.session.read('jobs')) == tests + 1 and not r.app.pending), r.seen())
        self.assertEqual([j['job'] for j in r.session.read('jobs')[n:]][:2], ['pose', 'light'])
        self.assertEqual(brain.ref, mine, 'the picture the person judged stays, or a slow creep adds up unseen')
        self.assertTrue(brain.pose.ok and brain.pose.weak)
        self.assertTrue(r.go(100, lambda r: len(r.app.plan['bursts']) == 2), r.seen())

    def test_no_burst_with_a_pose_from_other_camera_settings(self):
        """settle() after every burst: whenever it isn't 'kept' a new pose and light test come before the next burst, all from new pictures. Also when it breaks, and when the HIVE is hidden just then"""
        answers, changes = ['set', 'white', 'kept', 'format', None, 'kept', 'exposure'], []
        r = self.run_(seed=5)
        app = r.app

        def settle(box=None):
            why = answers.pop(0) if answers else 'kept'
            if why != 'kept':
                changes.append(why)
            if why == 'format':
                r.world.hidden = True
            if why is None:
                raise OSError('the camera went away')
            return {'metered': {'why': why}}
        r.world.settle = settle
        app.settled = app.weighed = False
        marks = []

        def see(r):
            if app.set_at > (marks[-1][0] if marks else -1e9):
                marks.append((app.set_at, app.k))
            if r.world.hidden and app.phase == 'place' and not app.pending:
                r.world.hidden = False
            return len(app.plan.get('bursts', [])) == 7 and not app.pending
        for _ in range(3000):
            if r.go(.2, see):
                break
            time.sleep(.001)
        self.assertEqual(len(app.plan['bursts']), 7, r.seen())
        self.assertEqual((changes, len(marks)), (['set', 'white', 'format', None, 'exposure'], 5))
        jobs = r.session.read('jobs')
        for at, k in marks:
            burst = next((j['k'] for j in jobs if j['k'] > k and j['job'] == 'burst'), None)
            between = [j for j in jobs if k < j['k'] < burst]
            kinds = [j['job'] for j in between if j['job'] in ('pose', 'light')]
            # looks at a tipped HIVE may follow
            self.assertIn('light', kinds[kinds.index('pose'):] if 'pose' in kinds else [], (k, [(j['k'], j['job']) for j in between]))
            for j in between:
                if j['job'] in ('pose', 'light'):
                    self.assertGreaterEqual(min(f.t for f in r.session.frames(j['frames'], j['crc'])), at, (j['job'], j['k']))

    def test_no_solve_before_the_robot_says_the_alliance(self):
        r = self.run_(seed=5)
        r.world.alliance = ''
        r.go(15, lambda r: False)
        self.assertEqual([j['job'] for j in r.session.read('jobs')], [])
        self.assertEqual((r.app.phase, r.world.w['eyes']), ('robot', 0))
        r.app.press('corners', xy=[[1, 1], [2, 2], [3, 3], [4, 4]])
        r.go(3, lambda r: False)
        self.assertEqual([j['job'] for j in r.session.read('jobs')], [])
        r.world.alliance = 'RED'
        self.assertTrue(r.go(20, lambda r: r.session.read('jobs')), r.seen())
        self.assertEqual(r.session.read('jobs')[0]['color'], 'red')

    def test_another_alliance_is_solved_from_nothing(self):
        r = self.run_(seed=5)
        self.assertTrue(r.go(200, lambda r: len(r.app.plan.get('bursts', [])) == 2 and not r.app.pending), r.seen())
        n = len(r.session.read('jobs'))
        r.world.alliance = 'BLUE'
        shut = []

        def tested(r):
            new = [j['job'] for j in r.session.read('jobs')[n:]]
            if new[:3] == ['pose', 'pose', 'light'] and not r.app.pending:  # found, then the four clicks
                return True
            shut.append(r.app.safe.shut)
            return False
        self.assertTrue(r.go(20, tested), r.seen())
        self.assertTrue(shut and all(shut), shut)
        j = r.session.read('jobs')[n]
        self.assertEqual((j['job'], j['color'], j['fresh']), ('pose', 'blue', True))
        self.assertEqual(r.app.plan['cell'][0], 'blue')
        self.assertEqual(r.app.plan['inside'], 0)
        r.go(5, lambda r: False)
        self.assertEqual(sum(q['job'] == 'pose' and q.get('fresh', False) for q in r.session.read('jobs')), 1, 'once')
        self.assertEqual(worker.replay(r.session.dir, PARTS)[1], [])

    def test_a_yes_can_be_refused(self):
        """the reason and the way on, and no loop"""
        r = self.run_(seed=5, feet=False)
        r.world.shine = {'twin': 1}
        self.assertTrue(r.go(30, lambda r: r.app.phase == 'confirm'), r.seen())
        r.app.press('fits')
        self.assertTrue(r.go(10, lambda r: r.app.phase == 'place'), r.seen())
        self.assertEqual((r.app.big, r.app.small), ('The drawing could be its mirror image.', 'Click the corners again.'))
        self.assertIn('corners', r.app.buttons)
        n = len(r.session.read('jobs'))
        r.go(20, lambda r: False)
        self.assertEqual((len(r.session.read('jobs')), r.app.phase, r.world.w['eyes']), (n, 'place', 0))
        r.world.shine = {}
        r.app.press('corners', xy=[[1, 1], [2, 2], [3, 3], [4, 4]])
        self.assertTrue(r.go(20, lambda r: r.app.phase == 'confirm'), r.seen())
        r.app.press('fits')
        self.assertTrue(r.go(100, lambda r: len(r.app.plan.get('bursts', [])) == 1), r.seen())
        self.assertEqual(worker.replay(r.session.dir, PARTS)[1], [])

    def test_a_tip_is_one_story(self):
        """no sentence comes twice while the CELL is emptied"""
        r = self.run_(seed=5)
        said, tips = [], []

        def watch(r):
            if r.app.phase == 'tip':
                if not said or said[-1] != r.app.big:
                    said.append(r.app.big)
            elif said:
                tips.append(list(said))
                said.clear()
            return len(tips) == 4
        self.assertTrue(r.go(400, watch), (tips, said))
        for t in tips:
            self.assertEqual(len(t), len(set(t)), t)
            self.assertLessEqual(len(t), 3, t)

    def test_a_new_setting_is_solved_anew(self):
        """after other camera settings the pose doesn't lean on the old one"""
        r = self.run_(seed=5)
        self.assertTrue(r.go(200, lambda r: len(r.app.plan.get('bursts', [])) == 1 and r.app.phase == 'drive' and not r.app.pending), r.seen())
        n = len(r.session.read('jobs'))
        r.app.brain.brain.sure = None  # with a person's clicks the old place counts more, see test_four_clicks_come_first
        r.app.set_at, r.app.relit = r.clock(), True
        self.assertTrue(r.go(30, lambda r: len(r.session.read('jobs')) > n + 1), r.seen())
        k = r.session.read('jobs')[n]['k']
        self.assertEqual(next(q for q in r.session.read('pose') if q['k'] == k)['result']['how'], 'templates')

    def slipping(self, seed=6):
        r = self.run_(seed=seed)
        self.assertTrue(r.go(400, lambda r: len(r.app.plan.get('bursts', [])) == 5 and r.app.phase == 'drive' and not r.app.pending), r.seen())
        brain = r.app.brain.brain
        for b in list(brain.bursts.values())[-3:]:
            for k in b.balls[1:3]:
                k.v *= .9
        r.app.plan = brain.plan()
        self.assertTrue(r.go(5, lambda r: r.app.phase == 'check'), r.seen())
        self.assertIn('BELTS SLIPPING', r.app.big)
        return r, brain

    def test_i_looked_at_the_belts(self):
        """from there on new balls only: tight belts go on to a table, slipping ones are red again and then there is no third round"""
        r, brain = self.slipping()
        self.assertEqual(r.app.buttons, ['looked', 'over'])
        r.app.press('looked')
        self.assertTrue(r.go(200, lambda r: len(r.app.plan['bursts']) == 8 and not r.app.pending), r.seen())
        self.assertEqual(next(c for c in r.app.plan['checks'] if c.name == 'belts').state, trust.GREEN)
        self.assertEqual(len(brain.bursts), 8, 'the old ones stay')
        self.assertEqual([b.used for b in r.app.plan['bursts']], [False] * 5 + [True] * 3)
        self.assertEqual({b.why for b in r.app.plan['bursts'][:5]}, {'Shot before you looked at the belts.'})
        for b in list(brain.bursts.values())[-3:]:
            for k in b.balls[1:3]:
                k.v *= .9
        r.app.plan = brain.plan()
        self.assertTrue(r.go(5, lambda r: r.app.phase == 'check'), r.seen())
        self.assertEqual((r.app.big, r.app.buttons), ('The belts slip, also after you looked.', ['over']))
        self.assertEqual(r.world.w['eyes'], 0)

    def test_four_clicks_come_first(self):
        """also when the HIVE was found by itself. A tip and new light don't ask again, a move does. Clicks that don't fit: neither pose counts, and it says why"""
        r = self.run_(seed=5)
        r.clicks = False
        four = [[1, 1], [2, 2], [3, 3], [4, 4]]
        self.assertTrue(r.go(40, lambda r: r.app.big.startswith('Click the 4')), r.seen())
        self.assertEqual(r.app.buttons, ['corners'])
        self.assertTrue(r.app.small.startswith("So I'm sure where I am. "), r.app.small)
        self.assertIn('20 in wide', r.app.small)
        r.go(30)
        self.assertEqual((r.app.big[:11], r.world.w['eyes']), ('Click the 4', 0))
        def three():
            left = [3]

            def agree(auto, clicked, clicks, color):
                left[0] -= 1
                return 'the clicks and the ribs disagree: click the outer edge' if left[0] >= 0 else ''
            return mock.patch.object(fastworld.hive, 'agree', staticmethod(agree), create=True)
        with three():
            for i in range(3):
                r.app.press('corners', xy=four)
                r.go(15)
        self.assertTrue(r.app.big.startswith('Click the 4'), r.seen())
        self.assertIn('The clicks and the ribs disagree. Click the outer edge.', r.app.small)
        self.assertIn(trust.BY_HAND, r.app.small)
        self.assertEqual(r.world.w['eyes'], 0)
        r.app.press('corners', xy=four)
        self.assertTrue(r.go(200, lambda r: len(r.app.plan.get('bursts', [])) == 5 and r.app.phase == 'drive' and not r.app.pending), r.seen())
        self.assertGreater(sum(j['job'] == 'tip' for j in r.session.read('jobs')), 0, 'it was tipped meanwhile')
        r.app.set_at, r.app.relit = r.clock(), True
        r.go(20)
        self.assertTrue(r.app.plan['sure'])
        clicked = [j for j in r.session.read('jobs') if j.get('clicks')]
        self.assertEqual(len(clicked), 4)
        r.app.look(fresh=True)
        self.assertTrue(r.go(20, lambda r: r.app.big.startswith('Click the 4')), r.seen())
        self.assertIn('The laptop moved', r.app.small)
        with three():
            self.assertEqual(worker.replay(r.session.dir, PARTS)[1], [])

    def room(self):
        """the toy's pictures are blank: here the room itself says how far the laptop went, 8 px an inch"""
        far = lambda a, b: (1.0, 8 * float(np.linalg.norm(np.subtract(fastworld.truth(a)['cam'], fastworld.truth(b)['cam']))))
        for name, f in (('small', lambda im: im), ('framing', far)):
            p = mock.patch.object(worker, name, f)
            p.start()
            self.addCleanup(p.stop)

    def test_a_move_asks_again_a_wobble_does_not(self):
        self.room()
        r = self.run_(seed=5)
        self.assertTrue(r.go(60, lambda r: r.app.plan.get('sure')), r.seen())
        brain, job = r.app.brain.brain, r.session.read('jobs')[0]
        for went, sure in ((.04, True), (1.0, True), (8.5, False)):
            brain.pose = worker.changed(brain.pose)
            brain.clicked(job, {'how': 'refine', 'went': went})
            self.assertEqual(brain.sure is not None, sure, went)

    def wrong_place(self, cam):
        """three bursts, then it turns out that the HIVE was drawn 3 in beside its place"""
        self.room()
        r = self.run_(seed=5)
        self.assertTrue(r.go(200, lambda r: len(r.app.plan.get('bursts', [])) == 3 and r.app.phase == 'drive' and not r.app.pending), r.seen())
        brain = r.app.brain.brain
        for i in (1, 2, 3):
            b = brain.bursts[i]
            brain.bursts[i] = worker.changed(b, pose_before=worker.changed(b.pose_before, t=b.pose_before.t + [0, 3.0, 0]))
            for k in brain.bursts[i].balls:
                k.h += 2.9
        r.world.cam = cam or r.world.cam
        return r, brain

    def test_bursts_from_a_wrong_place_are_measured_again(self):
        r, brain = self.wrong_place(None)
        high = {i: brain.bursts[i].balls[0].h for i in (1, 2, 3)}
        r.app.press('corners', xy=[[1, 1], [2, 2], [3, 3], [4, 4]])
        self.assertTrue(r.go(30, lambda r: r.session.read('jobs')[-1]['job'] == 'anew' and not r.app.pending), r.seen())
        self.assertEqual(r.session.read('jobs')[-1]['ids'], [1, 2, 3])
        for i in (1, 2, 3):
            self.assertTrue(brain.bursts[i].used)
            self.assertAlmostEqual(brain.bursts[i].balls[0].h, high[i] - 2.9, 3)
        self.assertIn('the old place was wrong, bursts [1, 2, 3]', (r.session.dir / 'log.txt').read_text())
        n = len(r.session.read('jobs'))
        r.go(20)
        self.assertNotIn('anew', [j['job'] for j in r.session.read('jobs')[n:]], 'once')

    def test_a_burst_measured_again_has_a_witness_of_its_own(self):
        """the new pose may be made of the burst's own last pictures: they can't be asked whether it still stands"""
        self.room()
        r = self.run_(seed=5)
        self.assertTrue(r.go(200, lambda r: len(r.app.plan.get('bursts', [])) == 1 and r.app.phase == 'drive' and not r.app.pending), r.seen())
        brain, job = r.app.brain.brain, next(j for j in r.session.read('jobs') if j['job'] == 'burst')
        frames = r.session.frames(job['frames'], job['crc'])
        name = 'pose_099'
        crc = r.session.save_frames(name, frames[-8:])
        brain.solved = {**brain.solved[0], 'frames': name, 'crc': crc}, 'clicks'
        asked, real = [], worker.follow
        with mock.patch.object(worker, 'follow', lambda hive, imgs, *a: asked.append([im.jpeg for im in imgs]) or real(hive, imgs, *a)):
            brain.run_burst({**job, 'anew': 'place'})
        self.assertEqual(len(asked[1]), 8)
        self.assertFalse(set(asked[1]) & {f.jpeg for f in frames[-8:]})
    def test_what_cant_be_measured_again_is_thrown_out(self):
        r, brain = self.wrong_place(None)
        with mock.patch.object(worker.Brain, 'run_burst', side_effect=OSError('the pictures are gone')):
            r.app.press('corners', xy=[[1, 1], [2, 2], [3, 3], [4, 4]])
            self.assertTrue(r.go(30, lambda r: r.session.read('jobs')[-1]['job'] == 'anew' and not r.app.pending), r.seen())
        self.assertEqual([(b.used, b.why) for b in r.app.plan['bursts']], [(False, worker.WRONG_PLACE)] * 3)
        self.assertIn('Stop 1, 2, 3 could not be: not counted', r.app.word)

    def test_after_a_real_move_the_old_bursts_keep_their_place(self):
        r, brain = self.wrong_place([-47.0, 100.0, 45.0])
        self.assertTrue(r.go(60, lambda r: r.app.plan.get('sure') and brain.since == 3 and not r.app.pending), r.seen())
        self.assertNotIn('anew', [j['job'] for j in r.session.read('jobs')])
        self.assertTrue(all(brain.bursts[i].used for i in (1, 2, 3)))
        self.assertIn('the laptop moved', (r.session.dir / 'log.txt').read_text())
    def test_a_tip_nobody_sees(self):
        """practice 22: the tipped HIVE can't be told from people in front. The button is there from the first moment, then one question, then on"""
        self.room()
        r = self.run_(seed=5)
        r.world.back = 0  # this one isn't tipped by the words
        self.assertTrue(r.go(300, lambda r: r.app.big.startswith('TIP THE HIVE to')), r.seen())
        self.assertEqual(r.app.buttons, ['emptied'])
        said = set()

        def look(r):
            said.add((r.app.phase, r.app.big, tuple(r.app.buttons)))
            self.assertEqual(r.world.w['eyes'], 0)
            return False
        r.world.hidden = True
        r.go(25, look)
        self.assertEqual(said, {('tip', "TIP THE HIVE to empty it, tip it back, press: It's empty", ('emptied',))}, 'nothing else meanwhile, never new clicks')
        self.assertTrue(r.app.plan['sure'])
        r.app.press('emptied')
        self.assertTrue(r.go(20, lambda r: look(r) or r.app.buttons == ['back']), r.seen())
        self.assertIn('back in its place', r.app.big)
        self.assertEqual(r.app.plan['inside'], 0)
        n = len(r.app.plan['bursts'])
        r.app.press('back')
        r.go(3, look)
        r.world.hidden, r.world.inside = False, 0
        self.assertTrue(r.go(100, lambda r: len(r.app.plan['bursts']) == n + 1 and not r.app.pending), r.seen())
        self.assertTrue(r.app.plan['bursts'][-1].used)
        self.assertIn("a person's word", (r.session.dir / 'log.txt').read_text())
        self.assertEqual(worker.replay(r.session.dir, PARTS)[1], [])

    def test_a_tip_only_the_search_sees(self):
        """no live picture can tell, but the search does: it goes on by itself, nobody presses anything"""
        self.room()
        r = self.run_(seed=5)
        r.world.back = 0
        real = r.app.seen
        r.app.seen = r.app.brain.on_live = lambda m: real({**m, 'ok': False, 'up': {'red': '?', 'blue': '?'}, 'why': 'somebody is in front'} if r.world.up == 'audience' else m)
        self.assertTrue(r.go(300, lambda r: r.app.big.startswith('TIP THE HIVE to')), r.seen())
        r.world.up = 'audience'
        r.go(12)
        self.assertEqual((r.app.tipping, r.world.w['eyes']), (True, 0))
        r.world.up, r.world.inside = 'scoring', 0
        self.assertTrue(r.go(20, lambda r: r.app.plan['inside'] == 0 and r.app.phase == 'drive'), r.seen())
        self.assertNotIn('back', [j['job'] for j in r.session.read('jobs')])

    def test_the_hives_own_word_is_enough_for_the_tip(self):
        """hive.hangs() knows it although no pose stands: tipped, back, on, without a press. It never opens the eyes"""
        self.room()
        r = self.run_(seed=5)
        r.world.back = 0
        self.assertTrue(r.go(300, lambda r: r.app.big.startswith('TIP THE HIVE to')), r.seen())
        word, asked = ['rest'], []
        with mock.patch.object(fastworld.hive, 'hangs', staticmethod(lambda imgs, pose, color: asked.append([fastworld.truth(im)['t'] for im in imgs]) or word[0]), create=True):
            r.world.hidden = True
            for word[0], tipping in (('?', False), ('moving', False), ('tipped', True)):
                r.go(9)
                self.assertEqual((r.app.tipping, r.app.phase, r.world.w['eyes']), (tipping, 'tip', 0), word)
            word[0] = 'rest'
            self.assertTrue(r.go(8, lambda r: r.app.plan['inside'] == 0), r.seen())
            r.go(2)
            self.assertEqual(r.world.w['eyes'], 0, 'hidden still')
            self.assertTrue(all(q[-1] - q[0] < .35 for q in asked), 'the newest ones: is it still now')
            self.assertGreaterEqual(max(map(len, asked)), 2)
            self.assertGreater(min(b[-1] - a[-1] for a, b in zip(asked, asked[1:])), .44)
            r.world.hidden, r.world.inside = False, 0
            asked.clear()
            self.assertTrue(r.go(60, lambda r: r.app.phase == 'shoot'), r.seen())
            self.assertEqual(asked, [], 'it takes 40 ms: never while somebody may shoot')

    def test_a_press_during_a_look_is_not_lost(self):
        r = self.run_(seed=5)
        r.world.back = 0
        self.assertTrue(r.go(300, lambda r: r.app.big.startswith('TIP THE HIVE to')), r.seen())
        r.app.pending = r.app.k, 'pose', r.clock()
        r.app.press('emptied')
        r.app.buttons_pressed(r.clock())
        self.assertIsNotNone(r.app.later)
        r.app.pending = None
        r.go(3)
        self.assertEqual((r.app.later, r.app.plan['inside']), (None, 0))

    def test_a_tip_does_not_ask_for_new_clicks(self):
        """a search that puts the tipped HIVE elsewhere: only how it hangs is taken from it, the laptop stood still"""
        self.room()
        r = self.run_(seed=5)
        self.assertTrue(r.go(60, lambda r: r.app.plan.get('sure')), r.seen())
        brain, job = r.app.brain.brain, {**r.session.read('jobs')[0], 'fresh': True}
        off = fastworld.pose_of({'cam': [-44.0, 104.0, 45.0], 'up': 'audience'})
        with mock.patch.object(fastworld.hive, 'solve', staticmethod(lambda *a, **k: worker.changed(off))):
            got = brain.run_pose(job)
            self.assertEqual(got['pose'].up['red'], 'audience')
            self.assertTrue(np.allclose(got['pose'].camera, brain.sure.camera))
            brain.apply_pose(job, got)
        self.assertIsNotNone(brain.sure)
        with mock.patch.object(fastworld.hive, 'solve', staticmethod(lambda *a, **k: worker.changed(off, ok=False, why='too little of the HIVE is seen'))):
            brain.apply_pose(job, brain.run_pose(job))
        self.assertIsNotNone(brain.sure, 'found by nobody, but the laptop still stands there')

    def test_old_clicks_never_hide_a_tip(self):
        """the room stands still, the HIVE doesn't: the clicks of the upright HIVE are not used on it"""
        self.room()
        r = self.run_(seed=5)
        self.assertTrue(r.go(60, lambda r: r.app.plan.get('sure')), r.seen())
        brain, asked = r.app.brain.brain, []
        brain.sure.ref = b'x'
        job = {**r.session.read('jobs')[0], 'fresh': True}
        for own, used in ((.98, True), (.6, False)):
            real = fastworld.hive.solve
            still = staticmethod(lambda imgs, pose, own=own: (pose, 0.0, {'red': own, 'blue': own}))
            with mock.patch.object(fastworld.hive, '_still', still, create=True), mock.patch.object(fastworld.hive, 'solve', staticmethod(lambda *a, clicks=None, **k: asked.append(clicks is not None) or real(*a, clicks=clicks, **k))):
                asked.clear()
                brain.find(job)
            self.assertEqual(asked[0], used, own)

    def test_no_waiting_where_the_robot_wont_shoot(self):
        """seed 3: 75.015 in at the 72 in stop. The page said "LOAD 4, then wait", the robot takes nothing over 75 in, and both waited for ever"""
        from rehearse import camera_burst

        from shotcam.app import takes
        self.assertEqual((camera_burst.NEAR_INCHES, camera_burst.MIN_DISTANCE, camera_burst.MAX_DISTANCE), (4, 30, 75), 'the robot has another rule now: takes() has to follow')
        r = self.run_(seed=5)
        self.assertTrue(r.go(100, lambda r: r.app.phase == 'drive' and r.app.state.get('step') == 'DRIVE'), r.seen())
        a, was = r.app, dict(r.app.state)
        for d, n, words, shoots in ((75.02, 72, 'DRIVE TO 72 in. LOAD 4', False), (29.98, 33, 'DRIVE TO 33 in. LOAD 4', False), (74.9, 72, 'DRIVE TO 72 in. LOAD 4', True), (74.5, 72, 'LOAD 4, then wait', True), (30.4, 33, 'LOAD 4, then wait', True), (68.0, 72, 'LOAD 4, then wait', True), (67.9, 72, 'DRIVE TO 72 in. LOAD 4', False)):
            after = {'dist': float(n), 'factor': 1.0, 'role': 'learn', 'side': None}
            a.state, a.safe.wish, wish = {**was, 'dist': d, 'still': 1}, {}, {}
            asked = []
            with mock.patch('shotcam.tune.ask_speed', lambda wish, held, station, stands, *more: asked.append(stands) or (1500.0, '')):
                a.wish_for(after, wish)
            self.assertEqual((takes(d, n), asked), (shoots, [d if shoots else float(n)]), d)
            a.shoot_words(trust.Check('robot', trust.GREEN), trust.Check('battery', trust.GREEN), after)
            self.assertEqual(a.draft[1], words, d)
        a.state = {**was, 'dist': 75.015, 'still': 1}
        a.shoot_words(trust.Check('robot', trust.GREEN), trust.Check('battery', trust.GREEN), {'dist': 72.0, 'factor': 1.0, 'role': 'learn', 'side': None})
        self.assertTrue(a.draft[2].startswith('Now 75 in: 3 closer'), a.draft[2])
        self.assertFalse(takes(float('nan'), 72))

    def test_everything_the_robot_waits_for_has_a_sentence(self):
        """every condition of CameraBurst.walk(), one by one"""
        from shotcam.app import held_up
        wish = {'dist': 54.0, 'burst': 3}
        good = {'step': 'AIM', 'dist': 54.5, 'still': 1, 'on': 1, 'turret_err': .3, 'spent': 2, 'battery': 12.1, 'wheel': 1400.0, 'target': 1500.0, 'line': 'WAIT: wheel 1400 of 1500', 'trigger': 0.0, 'pad_ms': 20}
        for change, blind, said in (
                ({'step': 'DRIVE', 'still': 0}, '', 'Let go of the sticks'), ({'step': 'DRIVE'}, '', 'stands right but does not start'), ({'step': 'DRIVE'}, 'no fresh pictures', 'no fresh pictures'),
                ({'on': 0}, '', 'turret does not reach'), ({'turret_err': -5.0}, '', 'turret does not reach'), ({'battery': 10.2}, '', 'charged battery'), ({}, '', 'wheel does not get'),
                ({'line': "REFUSED: speed 1700 is over 12% from the table's 1450"}, '', 'refuses this speed'), ({'spent': 3}, '', 'waits for a new burst'), ({'step': 'WAIT_LAPTOP'}, "I don't see the HIVE", "I don't see the HIVE"),
                ({'step': 'READY', 'trigger': .9}, '', 'LET GO of the trigger'), ({'step': 'READY', 'pad_ms': 900}, '', 'does not hear the gamepad')):
            what, cure = held_up({**good, **change}, wish, blind)
            self.assertIn(said, what)
            self.assertGreater(len(cure), 15)
        for change in ({'step': 'READY'}, {'step': 'SHOOT'}, {'step': 'SETTLE'}, {'step': 'DRIVE', 'dist': 60.0}):
            self.assertIsNone(held_up({**good, **change}, wish, ''), 'the next step is the person\'s')

    def test_a_wait_is_named_after_five_seconds(self):
        r = self.run_(seed=5)
        self.assertTrue(r.go(100, lambda r: r.app.phase == 'drive' and r.app.state.get('step') == 'DRIVE'), r.seen())
        a, green = r.app, trust.Check('x', trust.GREEN)
        a.state = {**a.state, 'step': 'AIM', 'dist': 54.0, 'still': 1, 'on': 0, 'turret_err': 9.0, 'line': 'WAIT: turret still aiming'}
        a.safe.wish, a.safe.said, a.closer = {**a.safe.wish, 'dist': 54.0, 'burst': 9}, '', ''
        after = {'dist': 54.0, 'factor': 1.0, 'role': 'learn', 'side': None}
        a.shoot_words(green, green, after)
        self.assertEqual(a.draft[1], 'WAIT: turret still aiming')
        r.clock.t += 5.1
        a.shoot_words(green, green, after)
        self.assertEqual(a.draft[1], 'The turret does not reach the HIVE')

    def test_three_bursts_in_a_row_that_dont_count(self):
        """"same spot again" has an end: it stops and says why, a person may try again. One that counts starts from zero"""
        r = self.run_(seed=5)
        self.assertTrue(r.go(200, lambda r: len(r.app.plan.get('bursts', [])) == 1 and r.app.phase == 'drive' and not r.app.pending), r.seen())
        for _ in range(3):
            r.app.rec = {'id': r.app.burst + 1, 'shot': True}
            r.app.drop('The laptop or the HIVE moved')
        self.assertTrue(r.go(10, lambda r: r.app.phase == 'check'), r.seen())
        self.assertEqual((r.app.big, r.app.buttons), ("3 bursts in a row don't count", ['again', 'over']))
        self.assertIn('stands still', r.app.small)
        self.assertIn(trust.BY_HAND, r.app.small)
        self.assertEqual(r.world.w['eyes'], 0)
        r.app.press('again')
        self.assertTrue(r.go(200, lambda r: len(r.app.plan['bursts']) == 2 and not r.app.pending), r.seen())
        self.assertEqual(r.app.broken, [])

    def test_a_nudge_is_called_a_nudge(self):
        """the robot only knows that nobody sees; the last look knows why"""
        for why, said in (('the laptop moved: find the HIVE again', 'The laptop moved while the balls flew'), ('somebody is in front', "The laptop doesn't see the HIVE")):
            r = self.run_(seed=5)
            self.assertTrue(r.go(200, lambda r: r.app.phase == 'shoot'), r.seen())
            r.world.hidden = True
            real = r.app.seen
            r.app.seen = r.app.brain.on_live = lambda m, real=real, why=why: real({**m, 'why': why} if not m['ok'] else m)
            self.assertTrue(r.go(10, lambda r: "doesn't count" in r.app.word), r.seen())
            self.assertIn(said, r.app.word)
        r = self.run_(seed=5)
        self.assertTrue(r.go(200, lambda r: r.app.phase == 'shoot'), r.seen())
        r.clock.t += 1.5  # the whole program stood still
        r.app.pulse()
        self.assertTrue(r.go(10, lambda r: "doesn't count" in r.app.word), r.seen())
        self.assertIn('too slow for a moment', r.app.word)

    def test_a_red_ruler_measures_everything_again(self):
        """the HIVE and the lens anew, then every recorded burst with them. Red again = the reason and another way"""
        r = self.run_(seed=6)
        self.assertTrue(r.go(400, lambda r: len(r.app.plan.get('bursts', [])) == 4 and r.app.phase == 'drive' and not r.app.pending), r.seen())
        r.app.press('tap', burst=2, ball=1, outcome='out')
        r.go(3)
        before = {b.id: [k.h for k in b.balls] for b in r.app.plan['bursts']}
        red = trust.Check('ruler', trust.RED, say='My ruler is off.', cure=trust.BY_HAND)
        with mock.patch.object(trust, 'ruler', lambda air: red):
            r.app.plan = r.app.brain.brain.plan()
            self.assertTrue(r.go(60, lambda r: r.app.phase == 'check'), r.seen())
            self.assertEqual((r.app.big, r.app.buttons), ('My ruler is off.', ['over']))
            jobs = r.session.read('jobs')[-3:]  # a toy picture can't say that the laptop stood still, so the clicks are asked for again
            self.assertEqual([(j['job'], j.get('fresh'), j.get('base'), bool(j.get('clicks'))) for j in jobs], [('pose', True, True, False), ('pose', None, None, True), ('anew', None, None, False)])
            self.assertIsNone(jobs[0]['cal'])
        after = {b.id: [k.h for k in b.balls] for b in r.app.plan['bursts']}
        self.assertGreaterEqual(after.keys(), before.keys())
        self.assertTrue(all(b.used for b in r.app.plan['bursts']))
        self.assertLess(max(abs(a - b) for i in before for a, b in zip(after[i], before[i])), .5)
        self.assertEqual(r.app.plan['bursts'][1].balls[1].outcome, 'out', "the person's word stays")
        self.assertEqual(worker.replay(r.session.dir, PARTS)[1], [])

    def test_a_table_that_owes_a_test_says_so(self):
        """passed, but the size of the HIVE isn't sure: on the page, the hub, in the folder and in the next session"""
        r = self.run_(seed=6)
        with mock.patch.object(trust, 'odd_air', lambda air: (True, False)):
            self.assertTrue(r.go(900, lambda r: r.app.phase == 'done'), r.seen())
            r.go(1)
        self.assertEqual(r.app.big, 'SAVED, BUT TEST IT FIRST')
        self.assertIn(trust.UNSURE, r.app.small)
        self.assertEqual(r.app.safe.wish['l2'], trust.UNSURE_HUB)
        self.assertLessEqual(len(trust.UNSURE_HUB), 60)
        t = json.loads((r.session.dir / 'table.json').read_text())
        self.assertEqual((t['saved'], t['unsure']), (True, 'ruler'))
        from shotcam.app import unproven
        self.assertIn(trust.UNSURE, unproven(r.session.dir.parent / 'zzz'))

    def test_a_first_burst_that_starts_elsewhere_twice_stops(self):
        r = self.run_(seed=5)
        self.assertTrue(r.go(200, lambda r: len(r.app.plan.get('bursts', [])) == 1 and r.app.phase == 'drive' and not r.app.pending), r.seen())
        off = trust.Check('first', trust.RED, 8, 6, trust.STARTS, 'Again 8 in. ' + trust.BY_HAND)
        real = r.app.brain.brain.plan
        r.app.brain.brain.plan = lambda: {**real(), 'last': [off]}
        r.app.plan = r.app.brain.brain.plan()
        self.assertTrue(r.go(5, lambda r: r.app.phase == 'check'), r.seen())
        self.assertEqual((r.app.big, r.app.buttons), (trust.STARTS, ['corners', 'again', 'over']))
        self.assertEqual(r.world.w['eyes'], 0)
        r.app.press('again')
        self.assertTrue(r.go(5, lambda r: r.app.phase != 'check'), r.seen())

    def test_every_red_has_a_way_on(self):
        """what the light, a wrong corner and a failed table say at the end"""
        for c in (trust.light(20), trust.light(40, 40, {'share': .1, 'cure': 'Turn the lamp'}, (3, 9))):
            self.assertIn('count by hand', c.cure)
            self.assertLess(c.cure.index('Move the laptop'), c.cure.index('count by hand'))
        r = self.run_(seed=5)
        r.app.failed = trust.Check('table', trust.RED, say='Failed twice.', cure='Look at the hood.')
        r.app.over()
        self.assertTrue(r.app.draft[2].endswith('count by hand.'))

    def test_a_hung_brain_is_blind(self):
        r = self.run_()
        r.go(300, lambda r: r.world.step == 'SHOOT')
        for _ in range(12):
            r.clock.t += DT
            while (f := r.world.read()) is not None:
                r.app.on_frame(f)
            r.app.pulse()
        self.assertEqual(r.world.w['eyes'], 0)

    def test_a_moved_laptop_is_found_again(self):
        r = self.run_(seed=3)
        r.go(300, lambda r: len(r.app.plan.get('bursts', [])) == 2 and r.world.step == 'DRIVE')
        r.world.cam = [-48.0, 100.0, 45.0]
        self.assertTrue(r.go(20, lambda r: abs(r.app.plan['pose'].camera[0] + 48) < .1), r.seen())
        r2 = self.run_(seed=3)
        r2.go(300, lambda r: r.world.step == 'SHOOT' and r.world.shot == 2 and len(r.app.plan['bursts']) == 1)
        r2.world.cam = [-49.0, 100.0, 45.0]
        self.assertTrue(r2.go(60, lambda r: len(r.app.plan['bursts']) == 2))
        self.assertFalse(r2.app.plan['bursts'][-1].used)
        self.assertIn('moved', r2.app.word)
        self.assertTrue(r2.go(100, lambda r: len(r.app.plan['bursts']) == 3 and r.app.plan['bursts'][-1].used))

    def test_restarted_opmode_keeps_the_stops(self):
        r = self.run_(seed=4)
        r.go(300, lambda r: len(r.app.plan.get('bursts', [])) == 3 and r.world.step == 'DRIVE')
        w = r.world
        w.session, w.spent, w.b, w.step = 'other', 0, 0, 'WAIT_LAPTOP'
        self.assertTrue(r.finish(), r.seen())
        self.assertEqual(len(r.app.plan['bursts']), 12)

    def test_dark_is_said_and_cured(self):
        r = self.run_()
        r.world.lux = .5
        self.assertTrue(r.go(30, lambda r: r.app.phase == 'light' and 'only' in r.app.big), r.seen())
        self.assertEqual(r.world.w.get('eyes', 0), 0)
        r.world.lux = 1.0
        r.app.press('again')
        self.assertTrue(r.go(30, lambda r: r.app.phase == 'drive'), r.seen())

    def test_hidden_feet_ask_once(self):
        r = self.run_(feet=False)
        self.assertTrue(r.go(30, lambda r: r.app.phase == 'confirm'), r.seen())
        r.app.press('fits')
        self.assertTrue(r.go(60, lambda r: r.app.phase == 'drive'), r.seen())
        self.assertTrue(r.go(300, lambda r: len(r.app.plan['bursts']) == 2), r.seen())

    def test_no_hive_then_clicks(self):
        r = self.run_()
        r.world.hidden = True
        self.assertTrue(r.go(20, lambda r: r.app.phase == 'place' and 'corners' in r.app.buttons), r.seen())
        r.world.hidden = False
        r.app.press('corners', xy=[[1, 1], [2, 2], [3, 3], [4, 4]])
        self.assertTrue(r.go(30, lambda r: r.app.phase == 'drive'), r.seen())

    def test_a_doubt_may_go_on_but_never_becomes_a_table(self):
        r = self.run_(seed=6)
        self.assertTrue(r.go(400, lambda r: len(r.app.plan.get('bursts', [])) == 11 and r.app.phase == 'drive'))
        real = r.app.brain.brain.plan
        belts = trust.Check('belts', trust.RED, say='BELTS SLIPPING.', cure='Fix them.')
        r.app.brain.brain.plan = lambda: {**real(), 'checks': [belts]}
        r.go(100, lambda r: r.app.phase == 'check')
        self.assertEqual(len(r.app.plan['bursts']), 12)
        self.assertEqual(r.app.plan['verdict'].state, trust.GREEN)
        r.app.press('again')
        r.go(10)
        self.assertEqual((r.app.phase, r.app.buttons, r.app.saved), ('check', ['over'], None))
        self.assertEqual((r.world.w['eyes'], r.world.saved), (0, 0))

    def test_go_on_lasts_one_burst(self):
        r = self.run_(seed=6)
        r.go(400, lambda r: len(r.app.plan.get('bursts', [])) == 2 and r.app.phase == 'drive')
        real = r.app.brain.brain.plan
        seeing = trust.Check('seeing', trust.RED, say='I cannot see.', cure='More light.')
        r.app.brain.brain.plan = lambda: {**real(), 'checks': [seeing]}
        r.app.plan = r.app.brain.brain.plan()
        self.assertTrue(r.go(5, lambda r: r.app.phase == 'check'))
        r.app.press('again')
        self.assertTrue(r.go(100, lambda r: len(r.app.plan['bursts']) == 3))
        self.assertTrue(r.go(5, lambda r: r.app.phase == 'check'))

    def test_a_hive_only_a_person_can_see(self):
        """four corners, then the feet, then "it fits": from there the picture itself is watched, through tips, a crash and a replay"""
        r = self.run_(seed=7)
        r.world.pale = True
        four, feet = [[1, 1], [2, 2], [3, 3], [4, 4]], [[5, 5], [6, 6]]
        self.assertTrue(r.go(20, lambda r: r.app.phase == 'place' and 'corners' in r.app.buttons), r.seen())
        r.app.press('corners', xy=four)
        self.assertTrue(r.go(20, lambda r: 'Four points' in r.app.big), r.seen())
        self.assertIn('feet', r.app.small)
        r.app.press('corners', xy=feet, feet=True)
        self.assertTrue(r.go(20, lambda r: r.app.phase == 'confirm'), r.seen())
        self.assertEqual([j['clicks'] for j in r.session.read('jobs') if j.get('clicks')], [four, four + feet])
        r.app.press('fits')
        self.assertTrue(r.go(200, lambda r: len(r.app.plan['bursts']) == 3 and not r.app.pending), r.seen())
        self.assertTrue(all(b.used for b in r.app.plan['bursts']))
        self.assertLess(max(p.stat().st_size for p in r.session.dir.glob('*.jsonl')), 3e6, 'no picture in the logs')
        r.session.close()
        r2 = self.run_(r.session.dir, r.world, r.clock)
        self.assertTrue(r2.go(200, lambda r: len(r.app.plan['bursts']) == 5 and not r.app.pending), r2.seen())
        self.assertEqual(worker.replay(r.session.dir, PARTS)[1], [])
        r2.world.cam = [-45.0, 100.0, 45.0]
        self.assertTrue(r2.go(30, lambda r: r.app.phase == 'place' and 'corners' in r.app.buttons), r2.seen())
        self.assertEqual(r2.world.w['eyes'], 0)

    def test_a_ball_that_came_back_out_did_not_miss_the_opening(self):
        """OUT on it is right in plain words, but the table has to know that it went through"""
        r = self.run_(seed=6)
        r.go(300, lambda r: len(r.app.plan.get('bursts', [])) == 2 and not r.app.pending)
        b = r.app.brain.brain.bursts[1]
        b.balls[0].outcome, b.balls[0].p_in = 'bounced', .97
        r.app.press('tap', burst=1, ball=0, outcome='out')
        r.go(1)
        r.app.press('tap', burst=1, ball=1, outcome='bounced')
        r.go(1)
        k = r.app.plan['bursts'][0].balls
        self.assertEqual([(q.outcome, q.p_in) for q in k[:2]], [('bounced', .97), ('bounced', 1.0)])

    def test_rounds_of_clicks(self):
        """a correction replaces what it corrects, a round from nothing is averaged with it, three that disagree start again"""
        r = self.run_(seed=5)
        r.clicks = False
        self.assertTrue(r.go(40, lambda r: r.app.big.startswith('Click the 4')), r.seen())
        got, view = [], page.View(r.app)
        mean = staticmethod(lambda rounds: got.append(len(rounds)) or np.mean(rounds, axis=0))
        no = staticmethod(lambda auto, clicked, clicks, color: 'they disagree: click again')
        with mock.patch.object(fastworld.hive, 'mean_clicks', mean, create=True), mock.patch.object(fastworld.hive, 'agree', no, create=True):
            shown = []
            for i in range(4):
                r.app.press('corners', xy=[[10. * i + 1, 1], [2, 2], [3, 3], [4, 4]])
                r.go(15)
                shown.append(view.state()['points'] is not None)
        self.assertEqual(got, [1, 1, 2, 1])
        self.assertEqual(shown, [True, False, False, True])
        self.assertEqual(r.world.w['eyes'], 0)

    def test_a_persons_word_and_undo(self):
        r = self.run_(seed=6)
        r.go(300, lambda r: len(r.app.plan.get('bursts', [])) == 2 and not r.app.pending)
        b = r.app.plan['bursts'][0]
        r.app.press('tap', burst=b.id, ball=0, outcome='out')
        r.go(1)
        k = r.app.plan['bursts'][0].balls[0]
        self.assertEqual((k.outcome, k.p_in), ('out', 0.0))
        r.app.press('undo')
        r.go(1)
        self.assertEqual(len(r.app.plan['bursts']), 1)
        self.assertEqual(worker.replay(r.session.dir, PARTS)[1], [])


class WithTheirRobot(unittest.TestCase):
    """the same with rehearse/robot.py: the robot's own rules, the real link's code, a person who makes mistakes"""

    def session(self, seed, mistakes, change=lambda fake: None, until=lambda app: False):
        from rehearse.robot import Direct, FakeRobot
        fake = FakeRobot(seed=seed, mistakes=mistakes, quick=.3)
        change(fake)
        link = Direct(fake, seed=seed)
        clock = lambda: link.t
        field = fastworld.Field(clock, fake, lambda hub: (hub - link.h0) / (1 + link.ppm * 1e-6), seed=seed)
        root = Path(tempfile.mkdtemp(prefix='shotcam-'))
        s = Session.new(root)
        app = App(s, link, field, worker.Inline(s.dir, PARTS, s), clock)
        try:
            for i in range(int(1500 / DT)):
                link.advance(DT)
                while (f := field.read()) is not None:
                    app.on_frame(f)
                app.tick()
                if app.big.startswith('Click the 4') and not app.clicks and not app.pending:
                    app.press('corners', xy=[[1, 1], [2, 2], [3, 3], [4, 4]])
                if i % 3 == 0:
                    app.pulse()
                if app.saved or app.failed or until(app):
                    break
            for b in fake.launches:
                # past the blocker when it shut: one ball at most, within 0.12 s of the wheel
                self.assertTrue(b['permit'] or any(0 <= b['hub'] - t < .2 for t, *_ in fake.ends), b)
            return app, fake, worker.replay(s.dir, PARTS)[1]
        finally:
            s.close()
            shutil.rmtree(root, ignore_errors=True)

    def test_a_careful_person(self):
        app, fake, diff = self.session(1, 0)
        self.assertTrue(app.saved, (app.phase, app.big, app.small))
        self.assertEqual(diff, [])
        self.assertEqual(fake.rules.saved_id, app.sent['id'])
        self.assertEqual([b.loaded - len(b.balls) for b in app.plan['bursts'] if b.used], [0] * 12)

    def test_a_sloppy_spot_near_the_hive_is_shot_from(self):
        """up to 3.4 in off at 45, 66, 36, 54 and 33 in, on the team's own steep table: the speed is the one for the place the robot really stands at, so it never refuses"""
        from unittest import mock

        from shotcam import tune
        robot = []
        for off in (3.4, -3.4):
            lines, ratio = set(), {}

            def change(fake):
                robot.append(fake.rules)
                pick = fake.person.pick

                def sloppy(burst):
                    pick(burst)
                    fake.person.spot = off if fake.wish['dist'] + off > 30.5 else 0
                fake.person.pick = sloppy

            def until(app):
                s = app.state
                lines.add(s.get('line', ''))
                if s.get('step') == 'SHOOT':
                    ratio[s['burst']] = s['target'] / robot[-1].table_speed(s['dist']) / app.plan['next']['factor']
                return len(app.plan.get('bursts', [])) == 5
            with self.subTest(off), mock.patch.object(fastworld, 'OLD', tune.current_table()(fastworld.D)):
                app, fake, diff = self.session(3, 0, change, until)
                self.assertEqual([b.station for b in app.plan['bursts']], [45, 66, 36, 54, 33], (app.big, app.small, app.state.get('line')))
                self.assertGreater(max(abs(b.odo_dist - b.station) for b in app.plan['bursts']), 3)
                self.assertFalse([q for q in lines if 'REFUSED' in q])
                self.assertLess(max(abs(q - 1) for q in ratio.values()), .02, ratio)

    def test_a_driver_who_parks_outside_the_robots_range(self):
        """75.4 in at the 72 in stop, 29.6 at 33: within 4 in of the stop, but the robot takes nothing outside 30 to 75 in. The page has to send him on, seed 3 waited there for ever"""
        said, parked = set(), {}

        def change(fake):
            person, live = fake.person, fake.person.live

            def follows(dt):
                live(dt)
                w, d = fake.wish, fake.believed_dist()
                n = round(w['dist']) if w and w['dist'] == w['dist'] else 0
                if n not in (72, 33) or fake.rules.step != 'DRIVE' or person.goal or person.next or person.holding or fake.speed > .1 or not abs(d - n) <= 4:
                    return
                if n not in parked:
                    parked[n] = fake.now
                    for _ in range(3):  # exactly there, by the robot's own number
                        k = {72: 75.4, 33: 29.6}[n] / fake.believed_dist()
                        fake.x, fake.y = (a + k * (q - a) for a, q in zip(fake.aim, (fake.x, fake.y)))
                elif w['l1'].startswith('DRIVE TO') and fake.now > parked[n] + 2 and n not in {q for q, _ in said}:
                    said.add((n, w['l2'][:20]))
                    person.next, person.at = person.stand(w['dist'], w['side']), person.soon(1, 2)
            person.live = follows
        app, fake, diff = self.session(1, 0, change)
        self.assertEqual({n for n, _ in said}, {33, 72}, said)
        self.assertTrue(app.saved, (app.phase, app.big, app.small))
        self.assertEqual(diff, [])

    def test_a_person_who_makes_mistakes(self):
        app, fake, diff = self.session(2, .5)
        self.assertTrue(fake.person.made)
        self.assertTrue(app.saved, (app.phase, app.big, app.small))
        self.assertEqual(diff, [])


class Eyes(unittest.TestCase):
    """Safety alone: every part has to have proved itself just now"""

    def setUp(self):
        from shotcam.app import Safety
        self.sent = []

        class Link:
            state = staticmethod(lambda: {'session': 's'})
            want = staticmethod(self.sent.append)
            stop = staticmethod(lambda: self.sent.append('stop'))
            go = staticmethod(lambda: self.sent.append('go'))
        self.clock = Clock()
        self.s = Safety(Link, self.clock)
        self.good()

    def good(self):
        self.s.shut = self.s.why = ''
        self.s.brain_at = self.s.frame_t = self.s.pose_at = self.s.up_at = self.clock()

    def eyes(self):
        self.s.send()
        return self.sent[-1]['eyes'], self.sent[-1]['stop']

    def test_one_missing_proof_is_enough(self):
        self.assertEqual(self.eyes(), (1, 0))
        for part, old in dict(brain_at=.31, frame_t=.31, pose_at=.51, up_at=.51).items():
            for at in (self.clock() - old, float('nan'), -float('inf')):
                self.good()
                setattr(self.s, part, at)
                self.assertEqual(self.eyes(), (0, 0), (part, at))
        self.good()
        self.s.shut = 'x'
        self.assertEqual(self.eyes(), (0, 0))
        self.good()
        self.assertEqual(self.eyes(), (1, 0))

    def test_time_alone_shuts_it(self):
        self.clock.t += .31
        self.assertEqual(self.eyes(), (0, 0))

    def test_new_is_shut(self):
        from shotcam.app import Safety
        self.assertTrue(Safety(self.s.robot, self.clock).blind(self.clock()))

    def test_a_stop_holds_until_go_and_goes_out_even_if_the_link_breaks(self):
        self.s.trip('a')
        self.assertEqual(self.sent[-2], 'stop')
        self.assertEqual((self.sent[-1]['eyes'], self.sent[-1]['stop']), (0, 1))
        self.good()
        self.s.why = 'a'
        self.assertEqual(self.eyes(), (0, 1))
        self.s.trip('b')
        self.assertEqual(self.s.why, 'a', 'the first cause is the one to read')

        def broken(d):
            raise OSError
        self.s.robot.want = broken
        self.s.trip('c')
        self.assertIn('stop', self.sent)


class Crash(unittest.TestCase):
    """S3"""

    @classmethod
    def setUpClass(cls):
        cls.whole = Run(seed=9)
        assert cls.whole.finish()
        cls.whole.session.close()

    @classmethod
    def tearDownClass(cls):
        shutil.rmtree(cls.whole.root, ignore_errors=True)

    def test_any_cut_of_the_logs_gives_the_same_table(self):
        """50 cuts at a random byte: what came back + the rest of the jobs = the uninterrupted session, bit for bit"""
        src = self.whole.session.dir
        jobs, want = read(src / 'jobs.jsonl')[0], json.dumps(table_of(src))
        rng = np.random.default_rng(1)
        for i in range(50):
            root = Path(tempfile.mkdtemp(prefix='shotcam-'))
            try:
                d = root / 'a'
                d.mkdir()
                shutil.copytree(src / 'frames', d / 'frames', copy_function=lambda a, b: Path(b).hardlink_to(a))
                part = rng.random()
                for f in ('jobs', 'pose', 'bursts', 'checks'):
                    raw = (src / f'{f}.jsonl').read_bytes()
                    cut = int(len(raw) * part) if f != 'jobs' else int(len(raw) * min(1, part * rng.uniform(.9, 1.1)))
                    (d / f'{f}.jsonl').write_bytes(raw[:cut])
                s = Session(d)
                brain = worker.Brain(s, PARTS).restore()
                for j in jobs:
                    if j['k'] > brain.done:
                        s.add('jobs', j)
                        brain.do(j)
                self.assertEqual(json.dumps(plain(brain.tuner.table())), want, f'cut {i} at {part:.3f}')
                self.assertEqual([b.id for b in brain.kept()], [b.id for b in self.whole.app.plan['bursts']])
                s.close()
            finally:
                shutil.rmtree(root, ignore_errors=True)

    def test_killed_and_started_again_with_the_robot_running(self):
        """the app dies 12 times at random moments, the robot and the person go on"""
        rng = np.random.default_rng(3)
        r = Run(seed=11)
        try:
            for _ in range(12):
                r.go(rng.uniform(3, 40))
                if r.app.saved:
                    break
                r.session.close()
                for _ in range(int(rng.uniform(.1, 3) / DT)):
                    r.clock.t += DT
                    r.world.advance(DT)
                    r.world.read()
                self.assertNotEqual(r.world.step == 'SHOOT' and r.world.clock() - r.world.w_at > .5, True)
                r = Run(r.session.dir, r.world, r.clock)
            self.assertTrue(r.finish(), r.seen())
            ids = [b.id for b in r.app.plan['bursts']]
            self.assertEqual(len(ids), len(set(ids)))
            self.assertEqual(sum(b.used for b in r.app.plan['bursts']), 12)
            self.assertIsNotNone(r.app.saved)
        finally:
            r.session.close()
            shutil.rmtree(r.root, ignore_errors=True)


class Camera(unittest.TestCase):
    def test_a_locked_camera_is_one_sentence(self):
        import os
        from unittest import mock
        with mock.patch.dict(os.environ, SHOTCAM_CAMERA_OFF='1'):
            from shotcam import cam
            source = cam.LiveCam()
            r = Run()
            try:
                r.app.source = source
                time.sleep(.3)
                self.assertIsNone(source.read(.1))
                for _ in range(100):  # no pictures from the toy either
                    r.clock.t += DT
                    r.world.advance(DT)
                    r.app.tick()
                    r.app.pulse()
                self.assertEqual((r.app.phase, r.app.big), ('camera', 'The camera is switched off on purpose.'))
                self.assertIn('Nothing is broken', r.app.small)
                self.assertEqual(r.world.w['eyes'], 0)
            finally:
                source.close()
                r.session.close()
                shutil.rmtree(r.root, ignore_errors=True)

    def test_replay_and_rehearsal_need_no_camera(self):
        """they never even import it"""
        import subprocess
        import sys
        code = 'import sys; from shotcam import app, page, worker, session, trust, rehearsal, __main__; print("shotcam.cam" in sys.modules, "shotcam.camctl" in sys.modules)'
        out = subprocess.run([sys.executable, '-c', code], cwd=Path(__file__).parents[1], capture_output=True, text=True, creationflags=getattr(subprocess, 'CREATE_NO_WINDOW', 0))
        self.assertEqual(out.stdout.split(), ['False', 'False'], out.stderr)

    def test_arrival_times_are_straightened_and_the_majority_names_them(self):
        from shotcam.app import timed
        from shotcam.types import Frame
        rng = np.random.default_rng(0)
        late = rng.uniform(0, .012, 90) * (rng.random(90) < .5)
        f = [Frame(i, i / 30 + late[i], i / 30 + late[i], 'arrival', b'') for i in range(90)]
        kind, g = timed(f)
        self.assertEqual(kind, 'arrival')
        self.assertLess(np.std([q.t - i / 30 for i, q in enumerate(g)]), .5 * np.std(late))
        f[-1].stamp = 'device'
        self.assertEqual(timed(f)[0], 'arrival', 'one good frame at the end changes nothing')
        for q in f[:50]:
            q.stamp = 'device'
        self.assertEqual(timed(f)[0], 'device')
        self.assertIs(timed(f)[1], f)


class RealHive(unittest.TestCase):
    """hive.py itself on a painted room, through the worker's own doors"""

    def test_a_tipped_hive_is_followed_there_and_back(self):
        import cv2

        from shotcam import hive
        from tests import fakes, paperworld
        rng = np.random.default_rng(0)

        def shot(red):
            im = paperworld.room(fakes.true_pose(tilt={'red': red, 'blue': -30.0}))
            return np.clip(cv2.GaussianBlur(im, (3, 3), .7) + rng.normal(0, 2, im.shape), 0, 255).astype(np.uint8)
        p = hive.solve([shot(30.0) for _ in range(3)])
        self.assertTrue(p.ok, p.why)
        q = worker.follow(hive, [shot(-30.0)], p)
        self.assertEqual((q.ok, q.up['red']), (True, 'audience'), q.why)
        self.assertLess(q.tilt['red'], 0)
        self.assertLess(np.linalg.norm(q.camera - p.camera), 2)
        b = worker.follow(hive, [shot(30.0)], q)
        self.assertEqual((b.ok, b.up['red']), (True, 'scoring'), b.why)
        self.assertLess(hive.moved(p, b), worker.MOVED)
        # half way: whatever the pose says, no live picture may call our CELL up
        import cv2 as cv
        brain = worker.Brain.__new__(worker.Brain)
        brain.pose, brain.color, brain.end, brain.mods = p, 'red', 'scoring', {'hive': hive, 'image': worker.image}
        from shotcam.types import Frame
        live = lambda red: brain.watch(Frame(1, 0.0, 0.0, 'device', cv.imencode('.jpg', shot(red), [cv.IMWRITE_JPEG_QUALITY, 92])[1].tobytes()), False)
        brain.blind, brain.sure = 0, None
        m = live(30.0)
        self.assertTrue(m['ok'] and m['up']['red'] == 'scoring')
        for red in (15.0, 0.0, -15.0):
            m = live(red)
            self.assertFalse(m['ok'] and m['up']['red'] == 'scoring', (red, m['up'], m['why']))


class Broken(unittest.TestCase):
    def test_a_job_that_ends_the_process_is_given_up(self):
        """two tries, then an error result: no endless restarts, and the session goes on"""
        r = Run(seed=9)
        try:
            r.go(100, lambda r: len(r.app.plan.get('bursts', [])) == 1)
            s = r.session
            f = s.dir / 'bursts.jsonl'
            f.write_bytes(b'')
            burst = next(j for j in s.read('jobs') if j['job'] == 'burst')

            class Dies(worker.Brain):
                def run_burst(self, job):
                    raise SystemExit('as a crash in C would')
            for _ in range(worker.TRIES - 1):  # it was tried once already
                with self.assertRaises(SystemExit):
                    Dies(s, PARTS).restore()
            brain = Dies(s, PARTS).restore()
            self.assertIn('ended the worker', brain.results()[burst['k']]['error'])
            self.assertEqual((len(brain.kept()), brain.done), (0, max(j['k'] for j in s.read('jobs'))))
        finally:
            r.session.close()
            shutil.rmtree(r.root, ignore_errors=True)

    def test_no_memory_costs_no_burst(self):
        """a full PC is no result: nothing is written, the next process computes the same burst"""
        r = Run(seed=9)
        try:
            r.go(100, lambda r: len(r.app.plan.get('bursts', [])) == 1)
            s = r.session
            want = (s.dir / 'bursts.jsonl').read_bytes()
            (s.dir / 'bursts.jsonl').write_bytes(b'')

            class Full(worker.Brain):
                def run_burst(self, job):
                    raise np._core._exceptions._ArrayMemoryError((1080, 1920, 3), np.dtype('u1'))
            with self.assertRaises(MemoryError):
                Full(s, PARTS).restore()
            self.assertEqual((s.dir / 'bursts.jsonl').read_bytes(), b'')
            worker.Brain(s, PARTS).restore()
            self.assertEqual((s.dir / 'bursts.jsonl').read_bytes(), want)
        finally:
            r.session.close()
            shutil.rmtree(r.root, ignore_errors=True)

    def test_a_broken_finder_says_so(self):
        c = trust.place(None, None, 'OSError: x')
        self.assertEqual(c.state, trust.RED)
        self.assertIn('OSError', c.say)


class Processes(unittest.TestCase):
    """the worker as its own process, wall clock"""

    @classmethod
    def setUpClass(cls):
        cls.r = Run(seed=5)
        cls.r.go(300, lambda r: len(r.app.plan.get('bursts', [])) == 2 and not r.app.pending)
        cls.table = json.dumps(plain(cls.r.app.plan['table']))
        cls.r.session.close()

    @classmethod
    def tearDownClass(cls):
        shutil.rmtree(cls.r.root, ignore_errors=True)

    def wait(self, w, kind, seconds=90):
        t = time.time()
        while time.time() - t < seconds:
            for k, body in w.poll():
                self.seen.append(k)
                if k == kind:
                    return body
            time.sleep(.02)
        self.fail(f'no {kind} in {seconds} s: {self.seen}, stage {w.stage}')

    def setUp(self):
        self.seen = []

    def test_ended_by_force_it_comes_back_with_everything(self):
        w = worker.Remote(self.r.session.dir, PARTS)
        try:
            self.assertEqual(json.dumps(plain(self.wait(w, 'plan')['table'])), self.table)
            live = []
            w.on_live = live.append
            f = self.r.app.last(n=1)[0]
            t = time.time()
            while not live and time.time() - t < 20:
                w.frame(f)
                time.sleep(.05)
            self.assertTrue(live[0]['ok'])
            w.proc.terminate()
            self.wait(w, 'restart')
            self.assertFalse(w.ready)
            s = Session(self.r.session.dir)
            job = {'k': 1000, 'job': 'undo', 'burst': 2}
            s.add('jobs', job)
            w.submit(job)
            while True:
                p = self.wait(w, 'plan')
                if p['done'] == 1000:
                    break
            self.assertEqual([b.id for b in p['bursts']], [1])
            time.sleep(1)
            w.poll()
            self.assertEqual(sum(q.get('k') == 1000 for q in s.read('checks')), 1, 'done once')
            self.assertFalse(w.busy)
            s.close()
        finally:
            w.close()
        self.assertFalse(w.proc.is_alive())

    def test_the_light_test_says_how_far_it_is(self):
        """from the worker's process to the big sentence"""
        root = Path(tempfile.mkdtemp(prefix='shotcam-'))
        shutil.copytree(self.r.session.dir, root / 'a')
        w = worker.Remote(root / 'a', {**PARTS, 'light': 'tests.fastworld:ten_rounds'})
        try:
            self.wait(w, 'plan')
            s = Session(root / 'a')
            job = {**next(j for j in s.read('jobs') if j['job'] == 'light'), 'k': 2000}
            s.add('jobs', job)
            w.submit(job)
            got, t = [], time.time()
            while not any(k == 'done' for k, _ in got) and time.time() - t < 60:
                got += w.poll()
                time.sleep(.02)
            self.assertEqual([b for k, b in got if k == 'part'], [n / 10 for n in range(1, 11)])
            s.close()
        finally:
            w.close()
            shutil.rmtree(root, ignore_errors=True)
        app = self.r.app
        app.pending, app.part = (1000, 'light', 0.0), .3
        app.tick()
        self.assertEqual(app.big, 'Testing the light: 30 %')
        app.pending, app.part = None, 0.0

    def test_a_job_that_hangs_is_ended_twice_then_given_up(self):
        from unittest import mock
        root = Path(tempfile.mkdtemp(prefix='shotcam-'))
        shutil.copytree(self.r.session.dir, root / 'a')
        with mock.patch.dict(worker.STUCK_S, light=1.5):
            w = worker.Remote(root / 'a', {**PARTS, 'light': 'tests.fastworld:hangs'})
            try:
                self.wait(w, 'plan')
                s = Session(root / 'a')
                job = {**next(j for j in s.read('jobs') if j['job'] == 'light'), 'k': 1000}
                s.add('jobs', job)
                w.submit(job)
                self.assertIn('stuck in light', self.wait(w, 'restart'))
                self.assertIn('stuck in light', self.wait(w, 'restart'))
                while (p := self.wait(w, 'plan'))['done'] != 1000:
                    pass
                self.assertIn('ended the worker 2 times', p['error'])
                s.close()
            finally:
                w.close()
                shutil.rmtree(root, ignore_errors=True)


class Buttons(unittest.TestCase):
    """extra.py with other programs in the place of Gradle and Claude Code"""

    class A:
        def __init__(self, d):
            t = fastworld.Tuner().table()
            self.saved, self.state, self.work, self.big, self.small = t, {}, {}, 'x', 'y'
            self.plan, self.session = {'bursts': [], 'checks': []}, type('S', (), {'dir': Path(d)})()
            self.said = []

        def say(self, t):
            self.said.append(t)

    def java(self, d, t, scale=1.0):
        p = Path(d) / 'S.java'
        lists = [', '.join(f'{v:.1f}' for v in q) for q in (t.d, np.array(t.v) * scale)]
        p.write_text('FLYWHEEL_DISTANCES = new ArrayList<>(Arrays.asList(%s));\nFLYWHEEL_VELOCITIES = new ArrayList<>(Arrays.asList(%s));\nFLYWHEEL_FIT_DEGREE = 6;' % tuple(lists))
        return p

    def test_install(self):
        import sys
        from shotcam import extra
        with tempfile.TemporaryDirectory() as d:
            a = self.A(d)
            fine, broken = [sys.executable, '-c', 'print("BUILD SUCCESSFUL")'], [sys.executable, '-c', 'print("> No connected devices!"); raise SystemExit(1)']
            self.assertEqual(extra.install(a, fine, self.java(d, a.saved)), (True, 'Matches use the new table now.'))
            ok, say = extra.install(a, fine, self.java(d, a.saved, 1.01))
            self.assertFalse(ok)
            self.assertIn('another table', say)
            ok, say = extra.install(a, broken, self.java(d, a.saved))
            self.assertFalse(ok)
            self.assertIn('No connected devices', say)
            a.state = {'step': 'DONE'}
            self.assertIn('Press STOP', extra.install(a, fine)[1])

    def test_explain_sends_numbers_and_no_key(self):
        import os
        import sys
        from unittest import mock

        from shotcam import extra
        echo = [sys.executable, '-c', 'import os,sys; print([k for k in os.environ if k.startswith("ANTHROPIC")], sys.stdin.read())']
        with tempfile.TemporaryDirectory() as d, mock.patch.dict(os.environ, ANTHROPIC_API_KEY='k'):
            ok, text = extra.explain(self.A(d), echo)
            self.assertTrue(ok and text.startswith('[]'), text)
            self.assertIn('"aim_height"', text)
            self.assertFalse(extra.explain(self.A(d), [sys.executable, '-c', ''])[0])

    def test_explain_starts_what_npm_installs(self):
        """a claude.cmd on the PATH; nothing there is one plain sentence"""
        import os
        from unittest import mock

        from shotcam import extra
        with tempfile.TemporaryDirectory() as d:
            (Path(d) / 'claude.cmd').write_text('@more > nul\r\n@echo asked %1 %2\r\n')
            windows = os.path.join(os.environ['SystemRoot'], 'System32')
            with mock.patch.dict(os.environ, PATH=f'{d}{os.pathsep}{windows}'):
                self.assertEqual(extra.explain(self.A(d)), (True, 'asked -p --tools'))
            with mock.patch.dict(os.environ, PATH=windows):
                self.assertEqual(extra.explain(self.A(d)), (False, 'No answer. It needs the internet and Claude Code on this laptop.'))


if __name__ == '__main__':
    unittest.main()
