import json
import unittest
from pathlib import Path
from unittest import mock
from dataclasses import replace

import cv2
import numpy as np

from shotcam import geom, hive
from shotcam.types import Cal, Pose
from tests import fakes, paperworld

SPOT = (-50.0, 100.0, 45.0)


def picture(pose, seed=0, noise=4.0, hide=(), wall=(170, 175, 180), hive_too=True, only=geom.COLORS, grain=0):
    """a drawn HIVE, far things first. Its own shapes, not hive.py's samples"""
    rng = np.random.default_rng(seed)
    im = np.full((1080, 1920, 3), wall, np.uint8)
    im[650:] = (95, 95, 100)
    for _ in range(40):
        a = rng.integers(0, [1900, 1000])
        cv2.rectangle(im, a.tolist(), (a + rng.integers(10, 220, 2)).tolist(), rng.integers(40, 220, 3).tolist() if rng.random() < .3 else [int(rng.integers(60, 220))] * 3, -1)
    parts = []
    if hive_too:
        for c, col in (('red', (48, 46, 190)), ('blue', (170, 54, 46))):
            if c not in only:
                continue
            for e in (1, -1):
                for r, back in (('opening', -1), ('back', 1)):
                    g = geom.FIELD['rims'][r]
                    i, o = np.array(g['inner_line']), np.array(g['outer_line'])
                    for k in range(len(i)):
                        m = (k + 1) % len(i)
                        P = [[p[0], e * (g['a'] + back * d), p[1]] for p in (i[k], o[k], i[m], o[m]) for d in (0, 1.0)]
                        parts.append((geom.to_field(c, np.array(P), pose.tilt[c]), col))
        for b in geom.FIELD['legs'] + geom.FIELD['foot_bars']:
            a, z = np.array(b['line'], float)
            for q in np.linspace(0, 1, 30)[:-1]:
                p0, p1 = a + (z - a) * q, a + (z - a) * (q + 1 / 29)
                w, d = np.array(b['size']) / 2
                P = [p + [x * w, y * d if abs(z[1] - a[1]) < 30 else 0, 0 if abs(z[1] - a[1]) < 30 else y * d] for p in (p0, p1) for x in (-1, 1) for y in (-1, 1)]
                parts.append((np.array(P), (200, 200, 198)))
    parts.sort(key=lambda s: -np.linalg.norm(s[0].mean(0) - pose.camera))
    for P, col in parts:
        uv, _ = geom.project(pose, P)
        cv2.fillConvexPoly(im, np.round(cv2.convexHull((uv - .5).astype(np.float32)) * 16).astype(np.int32), col, cv2.LINE_AA, 4)
    for x0, y0, x1, y1, col in hide:
        im[y0:y1, x0:x1] = col
    im = cv2.GaussianBlur(im, (0, 0), .8)
    return np.clip(im + np.random.default_rng([seed, 7, grain]).normal(0, noise, im.shape), 0, 255).astype(np.uint8)


def off(a, b):
    return hive.moved(a, b)

EDGE = [-62.0, 90.0, 55.0]  # two lower corners of the red CELL in one spot of the picture


class Hive(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.true = fakes.true_pose(SPOT, k1=-.02, roll=1.0)
        cls.im = picture(cls.true)

    def near(self, deg=.3, inch=1.0, seed=1):
        rng = np.random.default_rng(seed)
        return hive.step(self.true, np.concatenate([np.radians(rng.normal(0, deg, 3)), rng.normal(0, inch, 3), [.01, 0]]))

    def test_refine_comes_back(self):
        p = hive.refine([self.im], self.near(), radii=(20, 10, 6, 5))
        self.assertTrue(p.ok, p.why)
        self.assertLess(off(p, self.true), .15)

    def test_refine_says_when_it_lost_it(self):
        p = hive.refine([picture(self.true, hive_too=False)], self.near())
        self.assertFalse(p.ok)

    def test_four_clicks(self):
        for k, (c, e) in enumerate((('red', 'scoring'), ('blue', 'audience'))):
            t = self.true.tilt[c]
            q = np.concatenate([geom.rim(c, e, r, t)[:2] for r in geom.RIMS])
            rng = np.random.default_rng(k)
            uv = geom.project(self.true, q)[0] + rng.normal(0, 3.5, (4, 2))
            p = hive.solve([self.im], Cal(), clicks=rng.permutation(uv))
            self.assertTrue(p.ok, p.why)
            self.assertEqual(p.up, self.true.up)
            self.assertLess(off(p, self.true), .2)

    def test_clicked_feet_settle_it_without_colour(self):
        grey = cv2.cvtColor(cv2.cvtColor(self.im, cv2.COLOR_BGR2GRAY), cv2.COLOR_GRAY2BGR)
        q = np.concatenate([geom.rim('red', 'scoring', r, 30.0)[:2] for r in geom.RIMS])
        rng = np.random.default_rng(5)
        four = geom.project(self.true, q)[0] + rng.normal(0, 3.5, (4, 2))
        feet = geom.project(self.true, geom.feet())[0][[2, 0, 3]] + rng.normal(0, 3.5, (3, 2))
        p = hive.solve([grey], Cal(), clicks=four, color='red')
        self.assertFalse(p.ok)
        self.assertIn('click the feet', p.why)
        p = hive.solve([grey], Cal(), clicks=np.concatenate([four, feet]), color='red')
        self.assertTrue(p.why.startswith('ask'), p.why)
        p = hive.solve([grey], Cal(), clicks=np.concatenate([four, feet]), color='red', person=True)
        self.assertTrue(p.ok, p.why)
        self.assertEqual(p.up['red'], 'scoring')
        self.assertLess(hive.moved(p, replace(self.true, up=p.up), 'red'), .6)
        self.assertFalse(hive.solve([grey], Cal(), clicks=np.concatenate([four, feet]), color='red', person=False).ok)

    def test_refine_without_colour_watches_the_picture(self):
        grey = lambda im: cv2.cvtColor(cv2.cvtColor(im, cv2.COLOR_BGR2GRAY), cv2.COLOR_GRAY2BGR)
        q = np.concatenate([geom.project(self.true, geom.rim('red', 'scoring', r, 30.0)[:2])[0] for r in geom.RIMS] + [geom.project(self.true, geom.feet()[[2, 0, 3]])[0]])
        p = hive.solve([grey(self.im)], Cal(), clicks=q, color='red', person=True)
        self.assertTrue(p.ok, p.why)
        again = hive.refine([grey(picture(self.true, grain=1, noise=9))], p, color='red')
        self.assertTrue(again.ok, (again.why, again.facts['went']))
        self.assertEqual(hive.moved(p, again, 'red'), 0)
        self.assertTrue(hive.refine([grey(self.im)], again, color='red').ok)
        E = cv2.Rodrigues(np.radians([.25, 0, 0]))[0]
        K = np.array([[1274, 0, 960], [0, 1274, 540], [0, 0, 1.0]])
        lid = cv2.warpPerspective(grey(self.im), K @ E @ np.linalg.inv(K), (1920, 1080), borderMode=cv2.BORDER_REPLICATE)
        self.assertIn('laptop moved', hive.refine([lid], p, color='red').why)
        self.assertFalse(hive.refine([grey(picture(fakes.true_pose(SPOT, k1=-.02, roll=1.0, tilt={'red': -30.0, 'blue': 30.0})))], p, color='red').ok)
        self.assertIn('blue HIVE was too hidden', hive.refine([grey(self.im)], p).why)  # both asked for, one never known

    def test_somebody_in_front_is_not_a_bump(self):
        c = np.column_stack([geom.project(self.true, geom.corners44(self.true.tilt))[0], np.ones(44)])
        p = hive.solve([self.im], Cal(), corners=c)
        uv = geom.project(self.true, geom.corners44(self.true.tilt)[:40])[0]
        x0, x1 = int(uv[:, 0].min()), int(uv[:, 0].max())
        man = [(x0 - 20, 0, x0 + int(.45 * (x1 - x0)), 1080, (60, 90, 60))]
        a = hive.refine([picture(self.true, grain=1, hide=man)], p)
        self.assertTrue(a.ok, a.why)
        self.assertLess(hive.moved(p, a), .2)
        self.assertTrue(a.ref)
        wall = [(x0 - 60, 0, x1 + 60, 1080, (60, 90, 60))]
        self.assertFalse(hive.refine([picture(self.true, grain=1, hide=wall)], p).ok)

    def test_a_tipping_hive_is_never_at_rest(self):
        # APP found refine() ok with the red HIVE hanging half way: the still background had vouched for it
        for draw in (lambda t: picture(t, grain=int(t.tilt['red']) + 90), paperworld.room):
            p = hive.solve([draw(self.true)], Cal(), corners=np.column_stack([geom.project(self.true, geom.corners44(self.true.tilt))[0], np.ones(44)]))
            self.assertTrue(p.ok, p.why)
            for red in (15.0, 10.0, 0.0, -10.0, -20.0):
                now = draw(fakes.true_pose(SPOT, k1=-.02, roll=1.0, tilt={'red': red, 'blue': -30.0}))
                for color in ('red', None):
                    a = hive.refine([now], p, color=color)
                    self.assertFalse(a.ok, (red, color, a.up, a.facts))
            a = hive.refine([draw(self.true)], p, color='red')
            self.assertTrue(a.ok)
            self.assertNotIn('slid', a.facts)  # worker.look: 'slid' = the paint doesn't say which CELL is up

    def test_the_whole_swing_and_no_witness_is_overruled(self):
        # a warm render, 12 deg off: the fit said .07 in and talked the picture out of it
        for draw in (lambda t: picture(t, grain=int(abs(t.tilt['red']) * 7) + 3), paperworld.room):
            p = hive.solve([draw(self.true)], Cal(), corners=np.column_stack([geom.project(self.true, geom.corners44(self.true.tilt))[0], np.ones(44)]))
            self.assertTrue(p.ok, p.why)
            for red in range(26, -31, -4):
                a = hive.refine([draw(fakes.true_pose(SPOT, k1=-.02, roll=1.0, tilt={'red': float(red), 'blue': -30.0}))], p, color='red')
                self.assertFalse(a.ok, (red, a.facts))
            now = draw(fakes.true_pose(SPOT, k1=-.02, roll=1.0, tilt={'red': 18.0, 'blue': -30.0}))
            fit = replace(p, why='')
            fit.facts = p.facts
            gone = draw(fakes.true_pose(SPOT, k1=-.02, roll=1.0, tilt={'red': 18.0, 'blue': -30.0}))
            self.assertFalse(hive.refine([draw(self.true), gone], p, color='red').ok)  # it left while we looked
            far = replace(p, t=p.t + (.6, 0, 0))
            far.facts = p.facts
            again = picture(self.true, grain=77) if draw is not paperworld.room else np.clip(draw(self.true) + np.random.default_rng(4).normal(0, 2, self.im.shape), 0, 255).astype(np.uint8)
            with mock.patch.object(hive, '_refine', lambda *a: far):  # only the fit says so: a new picture that stands knows better, and then the stored pose counts
                a = hive.refine([again], p, color='red')
                self.assertTrue(a.ok, (a.why, a.facts))
                self.assertEqual(hive.moved(p, a, 'red'), 0)
                self.assertIn('picture still', a.facts['note'])
                self.assertFalse(hive.refine([again, again], p, color='red').ok)  # a camera that repeats itself is no witness
                other = np.clip(again.astype(int) + np.random.default_rng(6).integers(-2, 3, again.shape), 0, 255).astype(np.uint8)
                self.assertTrue(hive.refine([again, other, again, other], p, color='red').ok)  # the practice world: a few still pictures go round
                self.assertFalse(hive.refine([again, other, draw(self.true)], p, color='red').ok)  # the pose's own picture again
                for name, low in (('_alike', {'red': .94, 'blue': .99}), ('_own', {'red': .89, 'blue': .99, 'frame': 1.0}), ('_slid', (.06, np.zeros(2)))):
                    with mock.patch.object(hive, name, lambda *a: low):
                        self.assertFalse(hive.refine([again], p, color='red').ok, name)
            self.assertLess(hive._still([draw(self.true)], p)[1], .1)  # worker.shift asks this
            with mock.patch.object(hive, '_refine', lambda *a: fit):
                self.assertFalse(hive.refine([now], p, color='red').ok)

    def test_bad_light_rest_and_tipping(self):
        def dim(im, seed):
            im = cv2.cvtColor(cv2.cvtColor(im, cv2.COLOR_BGR2GRAY), cv2.COLOR_GRAY2BGR) * .12
            return [np.clip(im + np.random.default_rng([seed, k]).normal(0, 7, im.shape), 0, 255).astype(np.uint8) for k in range(8)]

        q = np.concatenate([geom.project(self.true, geom.rim('red', 'scoring', r, 30.0)[:2])[0] for r in geom.RIMS] + [geom.project(self.true, geom.feet()[[2, 0, 3]])[0]])
        p = hive.solve(dim(self.im, 1), Cal(), clicks=q, color='red', person=True)
        self.assertTrue(p.ok, p.why)
        self.assertTrue(p.weak)
        for k in range(3):
            a = hive.refine(dim(self.im, 2 + k), p, color='red')
            self.assertTrue(a.ok, (a.why, a.facts))
        for red in (25.0, 15.0, 10.0, 0.0, -10.0, -20.0, -30.0):
            t = fakes.true_pose(SPOT, k1=-.02, roll=1.0, tilt={'red': red, 'blue': -30.0})
            self.assertFalse(hive.refine(dim(picture(t), 9), p, color='red').ok, red)

    def test_nothing_is_said_about_a_hidden_hive(self):
        # three accepted renders named the wrong CELL of the far HIVE, 21-24 in off, while the near one was right
        im = picture(self.true, only=('red',))
        q = np.concatenate([geom.project(self.true, geom.rim('red', 'scoring', r, 30.0)[:2])[0] for r in geom.RIMS] + [geom.project(self.true, geom.feet()[[2, 0, 3]])[0]])
        p = hive.solve([im], Cal(), clicks=q, color='red', person=True)
        self.assertTrue(p.ok, p.why)
        self.assertEqual(p.up, {'red': 'scoring', 'blue': '?'})
        a = hive.refine([picture(self.true, only=('red',), grain=1)], p, color='red')
        self.assertTrue(a.ok, a.why)
        self.assertEqual(a.up, p.up)
        for color in ('blue', None):
            b = hive.refine([im], p, color=color)
            self.assertFalse(b.ok)
            self.assertIn('blue HIVE was too hidden', b.why)

    def test_two_corners_in_one_spot(self):
        # EVALUATION's burst 843: from there two lower corners lie 2 px apart, so good clicks were taken by luck only
        t = fakes.true_pose(EDGE, k1=0.0, tilt={'red': 30.0, 'blue': -30.0})
        q = geom.project(t, geom.to_field('red', hive._low_corners('red', 'scoring'), 30.0))[0]
        self.assertLess(min(np.linalg.norm(q[i] - q[j]) for i in range(4) for j in range(i)), 9)
        f = geom.project(t, geom.feet())[0]
        f = f[(f > 8).all(1) & (f[:, 0] < 1912) & (f[:, 1] < 1072)][:2]
        im, rng = picture(t), np.random.default_rng(1)
        for k in range(4):
            x = np.concatenate([q, f])
            p = hive.solve([im], Cal(), clicks=x + rng.normal(0, 3.5 * (k > 0), x.shape), color='red')
            self.assertTrue(p.ok or p.why.startswith('ask'), p.why)
            self.assertLess(hive.moved(replace(p, up=t.up), t, 'red'), 1)

    def test_the_opposite_side_of_the_field_is_never_taken(self):
        # a sodium render, the red CELL clicked: it was read as the blue one from the opposite side, 50 in off, with all points and feet fitting
        im = cv2.imread(str(Path(__file__).parent / 'data' / 'opposite_side.jpg'))
        clicks = np.array([[999.6, 413.0], [965.5, 442.5], [983.2, 432.3], [939.8, 461.6], [883.3, 605.7], [823.2, 666.7], [985.4, 678.1]])
        for color in (None, 'red'):
            for person in (None, True):
                p = hive.solve([im], Cal(f=1340, f_sd=270), clicks=clicks, color=color, person=person)
                self.assertFalse(p.ok or p.why.startswith('ask'), (color, person, p.camera, p.up))
        q = np.concatenate([geom.project(self.true, geom.rim('red', 'scoring', r, 30.0)[:2])[0] for r in geom.RIMS] + [geom.project(self.true, geom.feet()[[2, 0, 3]])[0]])
        grey = cv2.cvtColor(cv2.cvtColor(self.im, cv2.COLOR_BGR2GRAY), cv2.COLOR_GRAY2BGR)
        self.assertFalse(hive.solve([grey], Cal(), clicks=q, person=True).ok)  # no paint, no color named
        self.assertTrue(hive.solve([self.im], Cal(), clicks=q).ok)

    def test_a_slow_creep_adds_up(self):
        # 20 steps of .03 in: always held against the picture the pose was made from
        p = first = hive.solve([self.im], Cal(), corners=np.column_stack([geom.project(self.true, geom.corners44(self.true.tilt))[0], np.ones(44)]))
        self.assertTrue(p.ok, p.why)
        side, kept = self.true.R[0], []
        for k in range(1, 21):
            t = replace(self.true, t=-self.true.R @ (self.true.camera + side * .03 * k))
            a = hive.refine([picture(t, grain=k)], p, color='red')
            kept.append(a.ok and hive.moved(first, a, 'red') < .3)
            p = a if a.ok else p
        self.assertTrue(kept[0])
        self.assertFalse(any(kept[11:]), kept)  # .36 in and more

    def test_red_seats_behind_the_red_hive(self):
        # practice 22: accepted without a word 12 in beside the camera, every height 2.9 in too high, two of five legs and foot bars 17 and 27 px off
        here = Path(__file__).parent / 'data'
        im, J = cv2.imread(str(here / 'red_seats.jpg')), json.loads((here / 'red_seats.json').read_text())
        true = Pose(np.array(J['R']), np.array(J['t']), Cal(f=J['f'], k1=J['k1']), J['tilt'], {'red': 'scoring', 'blue': 'scoring'})
        true.ok = True
        for corners in (None, np.array(J['corners'])):
            p = hive.solve([im], None, corners=corners, color='red')
            self.assertFalse(p.ok and hive.moved(true, p, 'red') > 1, (p.camera, p.facts))
        self.assertLess(hive.moved(true, p, 'red'), 1)  # with the net's corners it finds the place, accepted or not
        q = geom.project(true, geom.to_field('red', hive._low_corners('red', 'scoring'), 30.0))[0]
        rng = np.random.default_rng(2)
        p = hive.solve([im], None, clicks=q + rng.normal(0, 3.5, q.shape), color='red')
        self.assertTrue(p.ok, p.why)
        self.assertLess(hive.moved(true, p, 'red'), .5)
        self.assertEqual(hive.agree(true, p, q, 'red'), '')
        self.assertEqual(hive.agree(None, p, q, 'red'), '')
        wrong = replace(true, t=true.t - true.R @ np.array([8.4, -6.0, 7.2]))  # the camera where the program had it
        wrong.ok = True
        self.assertIn('click the corners again', hive.agree(wrong, p, q, 'red'))
        self.assertIn('another place', hive.agree(true, p, q, 'blue'))

    def test_a_leg_wider_than_the_search(self):
        # a guessed camera right in front of a leg: solve() broke off with an error
        edge = lambda X: (np.stack([960 + 160 * np.array([-1, 1, -1, 1]) + 0 * X[..., 0], 200 + 600 * X[..., 2]], -1), np.ones(X.shape[:2]))
        a, e = np.zeros((4, 3)), np.tile([0, 0, 1.0], (4, 1))
        self.assertIsNone(hive._find_bar(np.full((1080, 1920, 3), 90, np.uint8), edge, a, e, .02, .98))

    def test_a_tipped_cell_is_seen_from_the_stored_place(self):
        # practice 22: tipped and still, only .19 of the red ribs matched from the stored place, and the page asked for the tip for ever
        up, a, b = [cv2.imread(str(Path(__file__).parent / 'data' / f'{n}.jpg')) for n in ('tip_up', 'tip_away_0', 'tip_away_1')]
        p = hive.solve([up], None, clicks=np.array([[1071.7, 351.2], [1032.3, 382.6], [1243.3, 442.7], [1164.4, 459.7], [1405.7, 976.1], [990.4, 989.9]]), color='red')
        self.assertTrue(p.ok, p.why)
        self.assertEqual(hive.hangs([a, b], p, 'red'), 'tipped')
        self.assertEqual(hive.hangs([up, up], p, 'red'), 'rest')
        self.assertEqual(hive.hangs([a, b, up], p, 'red'), 'rest')  # back again: the last picture counts
        self.assertEqual(hive.hangs([b], p, 'red'), '?')
        self.assertNotEqual(hive.hangs([up, b], p, 'red'), 'tipped')  # not still
        hidden = up.copy()
        hidden[150:900, 500:1500] = a[150:900, 500:1500][::-1, ::-1]
        self.assertEqual(hive.hangs([hidden, hidden], p, 'red'), '?')
        self.assertEqual(hive.hangs([a, b], replace(p), 'red'), '?')  # no picture from then

    def test_four_corners_read_from_the_opposite_side(self):
        # practice room 1080: four clicked corners fit from the other side of the field too, accepted with heights 2.2 in off
        here = Path(__file__).parent / 'data'
        im, J = [cv2.imread(str(here / f'wrong_side_{i}.jpg')) for i in (0, 1)], json.loads((here / 'wrong_side.json').read_text())
        true = Pose(np.array(J['R']), np.array(J['t']), Cal(f=J['f'], k1=J['k1']), J['tilt'], {'red': 'scoring', 'blue': 'scoring'})
        q = geom.project(true, geom.to_field('red', hive._low_corners('red', 'scoring'), 30.0))[0]
        good = 0
        for seed in (1080, 1, 2):
            p = hive.solve(im, None, clicks=q + np.random.default_rng(seed).normal(0, 3.5355339, q.shape), color='red')
            self.assertFalse(p.ok and (p.up['red'] != 'scoring' or np.linalg.norm(p.camera - true.camera) > 24), (seed, p.camera, p.facts))
            good += p.ok
        self.assertGreaterEqual(good, 1)

    def test_rounds_of_clicks_are_averaged(self):
        q = np.array([[900.0, 400], [1000, 420], [950, 500], [1060, 530]])
        rng = np.random.default_rng(0)
        far = [np.abs(hive.mean_clicks([(q + rng.normal(0, 7, q.shape))[rng.permutation(4)] for _ in range(n - 1)] + [q + rng.normal(0, 7, q.shape)]) - q).mean() for n in (1, 3) for _ in range(200)]
        self.assertLess(np.mean(far[200:]), .7 * np.mean(far[:200]))
        slip = q.copy()
        slip[2] += 90
        np.testing.assert_allclose(hive.mean_clicks([slip, q]), q)

    def test_a_click_beside_the_corner_is_named(self):
        q = np.concatenate([geom.rim('red', 'scoring', r, 30.0)[:2] for r in geom.RIMS])
        uv = geom.project(self.true, q)[0]
        uv[2] += (0, 40)
        p = hive.solve([self.im], Cal(), clicks=uv, color='red')
        self.assertFalse(p.ok)
        self.assertIn('click', p.why)

    def test_every_refusal_says_what_to_do(self):
        for start, cure in hive.CURES:
            self.assertIn(': ', hive._advise(start + ' x', self.im))
        self.assertIn('lamp', hive._advise('no HIVE found', self.im // 8))

    def test_a_noisy_dark_room_is_not_called_washed_out(self):
        # EVALUATION's sodium room: black curtain, the noise lifts its darkest parts over 95
        rng = np.random.default_rng(3)
        dark = np.clip(self.im * .4 + 70 + rng.normal(0, 14, self.im.shape), 0, 255).astype(np.uint8)
        self.assertIn('needs more light', hive._advise('no HIVE found', dark))
        washed = np.clip(self.im * .3 + 170 + rng.normal(0, .7, self.im.shape), 0, 255).astype(np.uint8)
        self.assertIn('washed out', hive._advise('no HIVE found', washed))
        self.assertEqual(hive._light(self.im), '')
        for size in ((1280, 720), (640, 480), (1921, 1083)):
            self.assertIn('needs more light', hive._light(np.clip(cv2.resize(self.im, size) * .4 + 70 + rng.normal(0, 14, (size[1], size[0], 3)), 0, 255).astype(np.uint8)), size)

    def test_corners_with_wrong_and_missing_ones(self):
        rng = np.random.default_rng(3)
        uv = geom.project(self.true, geom.corners44(self.true.tilt))[0] + rng.normal(0, 3, (44, 2))
        s = np.where(rng.random(44) < .3, 0, .9)
        uv[[3, 17, 30]] += 90
        p = hive.solve([self.im], Cal(), corners=np.column_stack([uv, s]))
        self.assertTrue(p.ok, p.why)
        self.assertLess(off(p, self.true), .2)

    def test_found_with_nothing_given(self):
        p = hive.solve([self.im], Cal())
        self.assertTrue(p.ok, p.why)
        self.assertEqual(p.up, self.true.up)
        self.assertLess(off(p, self.true), .2)

    def test_no_hive_no_pose(self):
        for s in range(3):
            p = hive.solve([picture(self.true, seed=s, hive_too=False)], Cal())
            self.assertFalse(p.ok)
            self.assertTrue(p.why)

    def test_without_feet_the_person_decides(self):
        im = picture(self.true, hide=[(0, 560, 1920, 1080, (90, 90, 90))])
        c = np.column_stack([geom.project(self.true, geom.corners44(self.true.tilt))[0], np.ones(44)])
        self.assertIn('ask', hive.solve([im], Cal(), corners=c).why)
        self.assertTrue(hive.solve([im], Cal(), corners=c, person=True).ok)
        self.assertFalse(hive.solve([self.im], Cal(), corners=c, person=False).ok)

    def test_a_hive_nobody_can_see_is_never_vouched_for(self):
        im = picture(self.true, only=('red',))
        c = np.column_stack([geom.project(self.true, geom.corners44(self.true.tilt))[0], np.ones(44)])
        c[20:40, 2] = 0
        self.assertFalse(hive.solve([im], Cal(), corners=c).ok)
        self.assertFalse(hive.solve([im], Cal(), corners=c, color='blue').ok)
        p = hive.solve([im], Cal(), corners=c, color='red')
        self.assertTrue(p.ok, p.why)
        self.assertLess(hive.moved(p, self.true, 'red'), .3)
        self.assertGreater(p.facts['cell_sd']['blue'], p.facts['cell_sd']['red'])

    def test_tip_state_and_its_question_mark(self):
        self.assertEqual({c: v[0] for c, v in hive.tip(self.im, self.true).items()}, self.true.up)
        other = fakes.true_pose(SPOT, k1=-.02, roll=1.0, tilt={'red': -30.0, 'blue': -30.0})
        self.assertEqual({c: v[0] for c, v in hive.tip(picture(other), self.true).items()}, {'red': 'audience', 'blue': 'audience'})
        half = fakes.true_pose(SPOT, k1=-.02, roll=1.0, tilt={'red': 2.0, 'blue': -30.0})
        self.assertEqual({c: v[0] for c, v in hive.tip(picture(half), self.true).items()}, {'red': '?', 'blue': 'audience'})
        gone = hive.tip(picture(self.true, hive_too=False), self.true)
        self.assertEqual({c: v[0] for c, v in gone.items()}, {'red': '?', 'blue': '?'})

    def test_vote(self):
        a, b, q = {'red': ('scoring', .4), 'blue': ('audience', .4)}, {'red': ('audience', .3), 'blue': ('audience', .4)}, {'red': ('?', 0), 'blue': ('?', 0)}
        self.assertEqual(hive.vote([a] * 8 + [b] * 2), {'red': 'scoring', 'blue': 'audience'})
        self.assertEqual(hive.vote([a] * 2 + [q] * 8), {'red': '?', 'blue': '?'})
        self.assertEqual(hive.vote([a] * 5 + [b] * 5)['blue'], 'audience')

    def test_moved_is_inches_at_the_cell(self):
        self.assertEqual(hive.moved(self.true, self.true), 0)
        E = cv2.Rodrigues(np.radians([.25, 0, 0]))[0]
        lid = replace(self.true, R=E @ self.true.R, t=E @ self.true.t)  # the lid tips, the lens stays where it is
        z = geom.project(self.true, hive._ups(self.true.tilt))[1].max()
        self.assertAlmostEqual(hive.moved(self.true, lid), np.radians(.25) * z, delta=.08)
        tipped = fakes.true_pose(SPOT, tilt={'red': -30.0, 'blue': -30.0})
        self.assertGreater(hive.moved(self.true, tipped), 50)

    def test_jacobian(self):
        X = geom.corners44(self.true.tilt)[::7]
        J = hive.jacobian(self.true, X)
        for k in range(8):
            d = np.zeros(8)
            d[k] = 1e-5
            up, lo = geom.project(hive.step(self.true, d), X)[0], geom.project(hive.step(self.true, -d), X)[0]
            np.testing.assert_allclose(J[:, :, k], (up - lo) / 2e-5, atol=.02, rtol=1e-4)

    def test_spread_is_the_scatter_of_draws(self):
        p = hive.refine([self.im], self.near(), radii=(20, 10, 6, 5))
        X = hive._ups(p.tilt)
        C, sd = hive.spread(p, X)
        q = np.array([geom.project(d, X)[0] for d in hive.draws(p, 3000, np.random.default_rng(0))])
        for i in range(2):
            np.testing.assert_allclose(np.cov(q[:, i].T), C[i], rtol=.25, atol=.05)
        self.assertTrue((sd > .02).all() and (sd < 1).all(), sd)

    def test_learn_narrows_the_focal(self):
        p = hive.solve([self.im], Cal(), corners=np.column_stack([geom.project(self.true, geom.corners44(self.true.tilt))[0], np.ones(44)]))
        c = hive.learn(Cal(), [p, p, p])
        self.assertLess(c.f_sd, 50)
        self.assertLess(abs(c.f - 1274), 3 * p.cov[6, 6] ** .5 * 1274)

    def test_draw_leaves_the_picture_alone(self):
        before = self.im.copy()
        o = hive.draw(self.im, self.true)
        np.testing.assert_array_equal(self.im, before)
        self.assertGreater((o != before).any(2).sum(), 3000)


if __name__ == '__main__':
    unittest.main()
