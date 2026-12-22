import os
import sys
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import power_calc as pc


class PowerCalcTest(unittest.TestCase):

    def test_stalled_motor_draws_stall_current_at_nominal(self):
        l = pc.Load("m", 1, 9.2, 6000, 0.25, 1.0, 0.0)
        self.assertAlmostEqual(l.motor_current(12.0), 9.2, places=6)

    def test_free_motor_draws_free_current(self):
        l = pc.Load("m", 1, 9.2, 6000, 0.25, 1.0, 1.0)
        self.assertAlmostEqual(l.motor_current(12.0), 0.25, places=6)

    def test_closed_form_matches_fixed_point(self):
        loads = [pc.Load("d", 4, 9.2, 6000, 0.25, 0.8, 0.3), pc.Load("f", 1, 9.2, 6000, 0.25, 0.9, 0.85)]
        v, i = pc.solve(loads, 1.5, 12.6, 0.27)
        vb = 12.6
        for _ in range(500):
            ib = 1.5 + sum(l.bus_current(vb) for l in loads)
            vb = 12.6 - 0.27 * ib
        self.assertAlmostEqual(v, vb, places=6)
        self.assertAlmostEqual(i, 1.5 + sum(l.bus_current(v) for l in loads), places=6)

    def test_zero_resistance_no_sag(self):
        v, _ = pc.solve([pc.Load("d", 4, 9.2, 6000, 0.25, 1, 0)], 0, 12.6, 0.0)
        self.assertAlmostEqual(v, 12.6)

    def test_pushed_backwards_exceeds_stall(self):
        l = pc.Load("m", 1, 9.2, 6000, 0.25, 1.0, -0.5)
        self.assertGreater(l.motor_current(12.0), 9.2)

    def test_overrun_regens(self):
        l = pc.Load("m", 1, 9.2, 6000, 0.25, 0.3, 0.8)
        self.assertLess(l.motor_current(12.0), 0)

    def test_duty_cap_keeps_voltage(self):
        loads = [pc.Load("d", 4, 9.2, 6000, 0.25, 1, 0)]
        k = pc.duty_cap_for(loads, 1.0, 12.6, 0.27, 9.0)
        self.assertLess(k, 1.0)
        v, _ = pc.solve(pc.scale(loads, k), 1.0, 12.6, 0.27)
        self.assertAlmostEqual(v, 9.0, places=3)

    def test_fit_recovers_resistance(self):
        pairs = [(i * 0.1, 12.8 - 0.25 * i * 0.1) for i in range(200)]
        voc, r, r2 = pc.fit_line(pairs)
        self.assertAlmostEqual(voc, 12.8, places=6)
        self.assertAlmostEqual(r, 0.25, places=6)
        self.assertAlmostEqual(r2, 1.0, places=6)

    def test_cli_runs(self):
        self.assertIn(pc.main(["sag", "--load", "drive:4:9.2:6000:0.25:1:0.6", "--base", "1.5"]), (0, 2))
        self.assertEqual(pc.main(["pushed", "--duty", "1", "--speed", "-0.4"]), 0)


if __name__ == "__main__":
    unittest.main()
