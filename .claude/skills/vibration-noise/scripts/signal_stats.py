#!/usr/bin/env python3
"""Loop timing + sensor noise + vibration spectrum from a logged signal (CSV/TSV, header row).

  python -I signal_stats.py dt   log.csv --t time_s                 # loop period stats and spikes
  python -I signal_stats.py noise log.csv --t time_s --y turret_deg  # noise std, spectrum peaks, aliasing warning
  python -I signal_stats.py filter --fc 5 --dt 0.03                  # EMA alpha, lag and attenuation for a cutoff
Time column may be seconds or ms (--ms). Rows with blank/NaN values are skipped.
"""
import argparse
import cmath
import csv
import math
import statistics
import sys


def read(path, tcol, ycol, ms):
    with open(path, newline="") as f:
        head = f.readline()
        delim = "\t" if head.count("\t") > head.count(",") else ","
        f.seek(0)
        r = csv.DictReader(f, delimiter=delim)
        ts = []
        ys = []
        for row in r:
            try:
                t = float(row[tcol])
                y = float(row[ycol]) if ycol else 0.0
            except (KeyError, TypeError, ValueError):
                continue
            if t != t or y != y:
                continue
            ts.append(t / 1000.0 if ms else t)
            ys.append(y)
    return ts, ys


def pct(xs, p):
    s = sorted(xs)
    k = (len(s) - 1) * p
    lo = int(math.floor(k))
    hi = min(lo + 1, len(s) - 1)
    return s[lo] + (s[hi] - s[lo]) * (k - lo)


def dt_stats(ts, spike=2.0):
    d = [b - a for a, b in zip(ts, ts[1:]) if b > a]
    med = statistics.median(d)
    spikes = [x for x in d if x > spike * med]
    return {
        "n": len(d), "median": med, "mean": statistics.fmean(d), "p95": pct(d, 0.95), "p99": pct(d, 0.99),
        "max": max(d), "spikes": len(spikes), "spike_share": len(spikes) / len(d), "hz": 1.0 / med,
    }


def resample(ts, ys, dt):
    out = []
    j = 0
    t = ts[0]
    while t <= ts[-1]:
        while j + 1 < len(ts) and ts[j + 1] < t:
            j += 1
        if j + 1 < len(ts) and ts[j + 1] > ts[j]:
            f = (t - ts[j]) / (ts[j + 1] - ts[j])
            out.append(ys[j] + f * (ys[j + 1] - ys[j]))
        else:
            out.append(ys[j])
        t += dt
    return out


def fft(x):
    n = len(x)
    if n == 1:
        return [complex(x[0])]
    ev = fft(x[0::2])
    od = fft(x[1::2])
    out = [0j] * n
    for k in range(n // 2):
        tw = cmath.exp(-2j * math.pi * k / n) * od[k]
        out[k] = ev[k] + tw
        out[k + n // 2] = ev[k] - tw
    return out


def spectrum(ys, dt):
    n = 1
    while n * 2 <= len(ys) and n < 65536:
        n *= 2
    seg = ys[-n:]
    m = statistics.fmean(seg)
    win = [0.5 - 0.5 * math.cos(2 * math.pi * i / (n - 1)) for i in range(n)]
    xs = [(v - m) * w for v, w in zip(seg, win)]
    f = fft(xs)
    return [(k / (n * dt), abs(f[k]) ** 2) for k in range(1, n // 2)]


def peaks(spec, count=5):
    pk = []
    for i in range(1, len(spec) - 1):
        if spec[i][1] > spec[i - 1][1] and spec[i][1] >= spec[i + 1][1]:
            pk.append(spec[i])
    pk.sort(key=lambda p: -p[1])
    total = sum(p for _, p in spec) or 1.0
    return [(f, p / total) for f, p in pk[:count]]


def noise_std(ys):
    d = [b - a for a, b in zip(ys, ys[1:])]
    return statistics.pstdev(d) / math.sqrt(2) if len(d) > 1 else 0.0


def ema(fc, dt):
    alpha = 1.0 - math.exp(-2 * math.pi * fc * dt)
    return alpha


def ema_response(alpha, f, dt):
    z = cmath.exp(1j * 2 * math.pi * f * dt)
    h = alpha / (1 - (1 - alpha) / z)
    return abs(h), -math.degrees(cmath.phase(h)) / 360.0 / f if f > 0 else 0.0


def cmd_dt(a):
    ts, _ = read(a.file, a.t, None, a.ms)
    s = dt_stats(ts, a.spike)
    print("loops %d  median %.1f ms (%.1f Hz)  mean %.1f  p95 %.1f  p99 %.1f  max %.1f ms" % (
        s["n"], 1000 * s["median"], s["hz"], 1000 * s["mean"], 1000 * s["p95"], 1000 * s["p99"], 1000 * s["max"]))
    print("spikes > %.1fx median: %d (%.2f%%)" % (a.spike, s["spikes"], 100 * s["spike_share"]))
    print("design for the p99, not the median: integrate with measured dt, derivative over measured dt")
    return 0


def cmd_noise(a):
    ts, ys = read(a.file, a.t, a.y, a.ms)
    s = dt_stats(ts)
    print("samples %d  loop median %.1f ms -> Nyquist %.1f Hz" % (len(ys), 1000 * s["median"], 0.5 / s["median"]))
    print("noise std (from sample-to-sample differences) %.4g  total std %.4g" % (noise_std(ys), statistics.pstdev(ys)))
    if s["p95"] > 1.5 * s["median"]:
        print("jittery sampling: spectrum below is from a resampled signal, peaks near Nyquist are unreliable")
    spec = spectrum(resample(ts, ys, s["median"]), s["median"])
    for f, share in peaks(spec):
        print("  peak %6.2f Hz  %5.1f%% of power" % (f, 100 * share))
    print("anything vibrating above %.1f Hz shows up ALIASED to a lower frequency; filter it mechanically or sample faster" % (0.5 / s["median"]))
    return 0


def cmd_filter(a):
    alpha = ema(a.fc, a.dt)
    print("EMA alpha %.4f for %.2f Hz at dt %.4f s (y += alpha*(x - y))" % (alpha, a.fc, a.dt))
    for f in (0.5 * a.fc, a.fc, 2 * a.fc, 0.25 / a.dt):
        g, lag = ema_response(alpha, f, a.dt)
        print("  %6.2f Hz: gain %.3f  delay %.1f ms" % (f, g, 1000 * lag))
    print("dt changes -> recompute alpha each loop from measured dt, or the cutoff moves with loop time")
    return 0


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = ap.add_subparsers(dest="cmd", required=True)
    d = sub.add_parser("dt")
    d.add_argument("file")
    d.add_argument("--t", required=True)
    d.add_argument("--ms", action="store_true")
    d.add_argument("--spike", type=float, default=2.0)
    n = sub.add_parser("noise")
    n.add_argument("file")
    n.add_argument("--t", required=True)
    n.add_argument("--y", required=True)
    n.add_argument("--ms", action="store_true")
    f = sub.add_parser("filter")
    f.add_argument("--fc", type=float, required=True)
    f.add_argument("--dt", type=float, required=True)
    a = ap.parse_args(argv)
    return {"dt": cmd_dt, "noise": cmd_noise, "filter": cmd_filter}[a.cmd](a)


if __name__ == "__main__":
    sys.exit(main())
