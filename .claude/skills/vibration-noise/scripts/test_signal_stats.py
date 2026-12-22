import math
import os
import random
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import signal_stats as ss


class SignalStatsTest(unittest.TestCase):

    def test_dt_stats_finds_spikes(self):
        ts = [0.0]
        for i in range(1000):
            ts.append(ts[-1] + (0.1 if i % 100 == 0 else 0.03))
        s = ss.dt_stats(ts)
        self.assertAlmostEqual(s["median"], 0.03, places=9)
        self.assertEqual(s["spikes"], 10)

    def test_spectrum_finds_sine(self):
        dt = 0.01
        ys = [math.sin(2 * math.pi * 7.0 * i * dt) for i in range(2048)]
        f, share = ss.peaks(ss.spectrum(ys, dt), 1)[0]
        self.assertAlmostEqual(f, 7.0, delta=0.1)
        self.assertGreater(share, 0.3)

    def test_aliasing_folds_high_frequency(self):
        dt = 0.03
        ys = [math.sin(2 * math.pi * 30.0 * i * dt) for i in range(2048)]
        f, _ = ss.peaks(ss.spectrum(ys, dt), 1)[0]
        self.assertAlmostEqual(f, abs(30.0 - round(30.0 * dt) / dt), delta=0.1)

    def test_noise_std_ignores_slow_trend(self):
        rng = random.Random(3)
        ys = [0.01 * i + rng.gauss(0, 0.5) for i in range(20000)]
        self.assertAlmostEqual(ss.noise_std(ys), 0.5, delta=0.03)

    def test_ema_half_power_at_cutoff(self):
        a = ss.ema(5.0, 0.001)
        g, _ = ss.ema_response(a, 5.0, 0.001)
        self.assertAlmostEqual(g, 1 / math.sqrt(2), delta=0.02)

    def test_cli_on_file(self):
        fd, p = tempfile.mkstemp(suffix=".csv")
        with os.fdopen(fd, "w") as f:
            f.write("time_s,v\n")
            for i in range(600):
                f.write("%f,%f\n" % (i * 0.03, math.sin(i * 0.5)))
        try:
            self.assertEqual(ss.main(["dt", p, "--t", "time_s"]), 0)
            self.assertEqual(ss.main(["noise", p, "--t", "time_s", "--y", "v"]), 0)
            self.assertEqual(ss.main(["filter", "--fc", "5", "--dt", "0.03"]), 0)
        finally:
            os.remove(p)


if __name__ == "__main__":
    unittest.main()
