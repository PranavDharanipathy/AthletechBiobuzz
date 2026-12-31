"""how much one filmed ball tells about the speed table compared with an in/out count, or short/in/long"""
import numpy as np
from scipy.stats import norm

from traj import *

rng = np.random.default_rng(3)
fl = fg.flight(59.0, 11.6)


def slope(d, off=0.0):
    """inches up the opening per 1% speed, per degree of launch angle, and the window in %"""
    o = math.radians(off)
    tur = (float(AIM[0]) + d * math.sin(o), float(AIM[1]) + d * math.cos(o))
    lo, hi, _, v0 = fg.window(CELL, tur, 11.6, 59.0)
    c = lambda r, a: fg.crossing(CELL, tur, 11.6, a, v0 * r)
    f = lambda r, a: float('nan') if c(r, a) is None else c(r, a)[1]
    return (f(1.01, 59) - f(0.99, 59)) / 2, (f(1, 60) - f(1, 58)) / 2, 100 * (lo - 1), 100 * (hi - 1), v0


print('distance: in up the opening per 1% speed, per deg of launch angle, window %, launch speed')
W_ = {}
for d in (36, 42, 48, 54, 60, 66, 72):
    W_[d] = slope(d)
    print('%d in: %.2f in/%%  %.2f in/deg  window %.1f..+%.1f%%  %.0f in/s' % ((d,) + W_[d]))

print('\nFisher information about the mean speed error mu (%), per ball: camera / in-out count / short-in-long')
for d in (45, 60, 70):
    ih, ia, lo, hi, _ = slope(d)
    for sd_v in (1.5, 2.5, 4.0):
        sd = math.hypot(sd_v, 0.8 * ia / ih)
        for sh in (0.25, 0.6):
            meas = sh / abs(ih)
            row = []
            for mu in (0.0, 1.0, 2.0, 3.0, 5.0, 8.0):
                a, b = (lo - mu) / sd, (hi - mu) / sd
                pin, ps, pl = norm.cdf(b) - norm.cdf(a), norm.cdf(a), 1 - norm.cdf(b)
                din, ds, dl = (norm.pdf(a) - norm.pdf(b)) / sd, -norm.pdf(a) / sd, norm.pdf(b) / sd
                cont = 1 / (sd ** 2 + meas ** 2)
                b2 = din ** 2 / max(1e-12, pin * (1 - pin))
                b3 = din ** 2 / max(1e-12, pin) + ds ** 2 / max(1e-12, ps) + dl ** 2 / max(1e-12, pl)
                row.append('mu %+.0f: %5.0f / %4.1f' % (mu, cont / max(b2, 1e-9) if b2 > 1e-5 else float('inf'), cont / b3))
            print('d %d, ball spread %.1f%% (total %.1f%%), crossing err %.2f in: balls of counting worth one filmed ball (in-out / short-in-long)  %s' % (d, sd_v, sd, sh, '   '.join(row)))

print('\nBayes simulation at 54 in: table starts off by N(0, 4%), ball spread 2.5%, 4 balls a set, table moved to the posterior mean after each set. RMS error of the table (%), and shots made')
ih, ia, lo, hi, _ = slope(54)
sd = math.hypot(2.5, 0.8 * ia / ih)
grid = np.linspace(-15, 15, 601)
RUNS = 1500
for mode in ('camera 0.25 in', 'camera 1.0 in', 'short/in/long', 'in/out only'):
    err = np.zeros((RUNS, 7))
    made = np.zeros((RUNS, 7))
    for r in range(RUNS):
        bias = rng.normal(0, 4)
        logp = -0.5 * (grid / 4) ** 2
        corr = 0.0
        for k in range(7):
            err[r, k] = bias + corr
            x = bias + corr + rng.normal(0, sd, 4)
            made[r, k] = np.mean((x > lo) & (x < hi))
            if mode.startswith('camera'):
                m = float(mode.split()[1]) / abs(ih)
                y = x + rng.normal(0, m, 4)
                logp = logp - 0.5 * ((y[:, None] - corr - grid) ** 2).sum(0) / (sd ** 2 + m ** 2)
            else:
                a, b = norm.cdf((lo - corr - grid) / sd), norm.cdf((hi - corr - grid) / sd)
                s, l = np.sum(x <= lo), np.sum(x >= hi)
                if mode == 'in/out only':
                    logp = logp + (4 - s - l) * np.log(b - a + 1e-12) + (s + l) * np.log(1 - b + a + 1e-12)
                else:
                    logp = logp + (4 - s - l) * np.log(b - a + 1e-12) + s * np.log(a + 1e-12) + l * np.log(1 - b + 1e-12)
            p = np.exp(logp - logp.max())
            corr = -float((p * grid).sum() / p.sum())
    print('%-16s rms error after 0,4,8..24 balls: %s   made %%: %s' % (mode, ' '.join('%.2f' % v for v in np.sqrt((err ** 2).mean(0))), ' '.join('%.0f' % v for v in 100 * made.mean(0))))
