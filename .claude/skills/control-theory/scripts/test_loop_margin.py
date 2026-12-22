import math
import os
import random
import sys
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import loop_margin as lm


def ns(**kw):
    base = dict(plant="vel", K=1.0, tau=1.0, kp=0.0, ki=0.0, kd=0.0, kf=0.0, tf=0.0, dead=0.0, dt=[0.03], late=False,
                jitter=None, assume_dt=None, target=1.0, umax=1e9, imax=None, band=0.02, time=3.0, pm=45.0, seed=1)
    base.update(kw)
    import argparse
    return argparse.Namespace(**base)


class LoopMarginTest(unittest.TestCase):

    def test_first_order_p_loop_has_known_margin(self):
        # L = kp K/(tau s+1), kp K = 10 -> crossover at sqrt(99)/tau, PM = 180 - atan(sqrt(99)) deg
        a = ns(kp=10.0)
        wc, pm, _ = lm.margins(a, 0.0)
        self.assertAlmostEqual(wc, math.sqrt(99), delta=0.05)
        self.assertAlmostEqual(pm, 180 - math.degrees(math.atan(math.sqrt(99))), delta=0.3)

    def test_delay_eats_phase(self):
        a = ns(kp=10.0)
        _, pm0, _ = lm.margins(a, 0.0)
        wc, pm1, _ = lm.margins(a, 0.05)
        self.assertAlmostEqual(pm0 - pm1, math.degrees(wc * 0.05), delta=0.5)

    def test_maxkp_shrinks_with_delay(self):
        a = ns(plant="pos", K=40, tau=0.08, dt=[0.03], dead=0.0)
        lo = []
        for dead in (0.0, 0.12):
            a.dead = dead
            hi_kp = None
            l, h = 1e-6, 1e3
            for _ in range(80):
                m = math.sqrt(l * h)
                wc, pm, _ = lm.margins(a, dead + 0.015, kp=m)
                if wc is None or pm >= 45:
                    l = m
                else:
                    h = m
            lo.append(l)
        self.assertLess(lo[1], lo[0])

    def test_stable_pi_settles(self):
        a = ns(plant="vel", K=150, tau=0.4, kp=0.01, ki=0.03, kf=1 / 150.0, target=100.0, dead=0.035, time=4.0)
        xs = lm.simulate(a, random.Random(1))
        over, settle, final, swing = lm.step_stats(xs, 100.0, 0.02)
        self.assertLess(abs(final), 2.0)
        self.assertLess(swing, 5.0)

    def test_too_much_gain_with_delay_oscillates(self):
        a = ns(plant="pos", K=40, tau=0.08, kp=0.5, dead=0.12, target=10.0, time=3.0)
        self.assertNotEqual(lm.main(["step", "--plant", "pos", "--K", "40", "--tau", "0.08", "--kp", "0.5", "--dead", "0.12", "--target", "10"]), 0)

    def test_cli(self):
        self.assertIn(lm.main(["margins", "--plant", "pos", "--K", "40", "--tau", "0.08", "--kp", "0.05", "--dead", "0.12", "--dt", "0.029", "0.077"]), (0, 2))
        self.assertEqual(lm.main(["maxkp", "--plant", "pos", "--K", "40", "--tau", "0.08", "--dead", "0.12"]), 0)


if __name__ == "__main__":
    unittest.main()
