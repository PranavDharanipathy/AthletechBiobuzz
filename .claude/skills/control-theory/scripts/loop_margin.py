#!/usr/bin/env python3
"""Discrete PID on a motor plant with dead time and loop-time jitter: margins + step response.

Plant: vel  P(s) = K/(tau s + 1)            (flywheel / wheel speed, u in volts or power)
       pos  P(s) = K/(s (tau s + 1))        (turret / arm / heading)
Loop delay = dead time + dt/2 (zero-order hold) + one loop if the command lands next loop.

  python -I loop_margin.py margins --plant pos --K 40 --tau 0.08 --kp 0.05 --kd 0.002 --dead 0.12 --dt 0.029 0.042 0.049 0.077
  python -I loop_margin.py step --plant vel --K 150 --tau 0.4 --kp 0.02 --ki 0.1 --dead 0.035 --dt 0.029 --jitter 0.029 0.042 0.077
  python -I loop_margin.py step ... --assume-dt 0.02      # controller integrates with a fixed dt (the classic bug)
  python -I loop_margin.py maxkp --plant pos --K 40 --tau 0.08 --dead 0.12 --dt 0.03 --pm 45
"""
import argparse
import cmath
import math
import random
import sys


def plant(kind, k, tau, s):
    p = k / (tau * s + 1.0)
    return p / s if kind == "pos" else p


def pid(kp, ki, kd, tf, s):
    return kp + ki / s + kd * s / (1.0 + tf * s)


def loop_gain(a, w, delay, kp=None):
    s = 1j * w
    c = pid(a.kp if kp is None else kp, a.ki, a.kd, a.tf, s)
    return c * plant(a.plant, a.K, a.tau, s) * cmath.exp(-s * delay)


def unwrapped_phase(a, w, delay, kp, ref):
    ph = math.degrees(cmath.phase(loop_gain(a, w, delay, kp)))
    while ph - ref > 180:
        ph -= 360
    while ph - ref < -180:
        ph += 360
    return ph


def refine(f, lo, hi):
    flo = f(lo)
    for _ in range(60):
        mid = math.sqrt(lo * hi)
        fm = f(mid)
        if (fm > 0) == (flo > 0):
            lo, flo = mid, fm
        else:
            hi = mid
    return math.sqrt(lo * hi)


def margins(a, delay, kp=None):
    ws = [10 ** (i / 100.0) for i in range(-300, 401)]
    wc = None
    w180 = None
    ph_prev = None
    prev = None
    track = []
    for w in ws:
        ref = ph_prev if ph_prev is not None else math.degrees(cmath.phase(loop_gain(a, w, delay, kp)))
        ph = unwrapped_phase(a, w, delay, kp, ref)
        mag = abs(loop_gain(a, w, delay, kp))
        if prev is not None:
            if wc is None and prev[1] >= 1.0 > mag:
                wc = refine(lambda x: abs(loop_gain(a, x, delay, kp)) - 1.0, prev[0], w)
            if w180 is None and prev[2] > -180.0 >= ph:
                p0 = prev[2]
                w180 = refine(lambda x: unwrapped_phase(a, x, delay, kp, p0) + 180.0, prev[0], w)
        track.append((w, ph))
        prev = (w, mag, ph)
        ph_prev = ph
    pm = None
    if wc is not None:
        ref = min(track, key=lambda t: abs(math.log(t[0] / wc)))[1]
        pm = 180.0 + unwrapped_phase(a, wc, delay, kp, ref)
    gm = None if w180 is None else -20 * math.log10(abs(loop_gain(a, w180, delay, kp)))
    return wc, pm, gm


def cmd_margins(a):
    print("delay = dead %.3f + dt/2 (+ dt if --late)" % a.dead)
    worst = None
    for dt in a.dt:
        d = a.dead + dt / 2.0 + (dt if a.late else 0.0)
        wc, pm, gm = margins(a, d)
        if wc is None:
            print("dt %.3f  delay %.3f  no crossover (gain < 1 everywhere)" % (dt, d))
            continue
        ok = "ok" if pm >= 45 else ("thin" if pm >= 30 else ("RINGS" if pm > 0 else "UNSTABLE"))
        gms = "%.1f dB" % gm if gm is not None else "n/a"
        print("dt %.3f  delay %.3f  crossover %.1f Hz  phase margin %6.1f deg  gain margin %s  %s" % (dt, d, wc / (2 * math.pi), pm, gms, ok))
        worst = pm if worst is None else min(worst, pm)
    return 0 if worst is None or worst > 0 else 2


def cmd_maxkp(a):
    d = a.dead + a.dt[0] / 2.0 + (a.dt[0] if a.late else 0.0)
    lo, hi = 1e-9, 1e6
    for _ in range(200):
        mid = math.sqrt(lo * hi)
        wc, pm, _ = margins(a, d, kp=mid)
        if wc is None or pm >= a.pm:
            lo = mid
        else:
            hi = mid
    print("max kp for phase margin >= %.0f deg at delay %.3f s: %.6g" % (a.pm, d, lo))
    return 0


def simulate(a, rng):
    h = 0.0005
    t = 0.0
    x = 0.0
    v = 0.0
    queue = []
    u_applied = 0.0
    integ = 0.0
    prev_e = None
    dfilt = 0.0
    next_ctrl = 0.0
    last_ctrl = 0.0
    xs = []
    while t < a.time:
        if t >= next_ctrl:
            meas = x if a.plant == "pos" else v
            e = a.target - meas
            dt_real = t - last_ctrl if t > 0 else (a.dt[0])
            dt_c = a.assume_dt if a.assume_dt else dt_real
            integ += e * dt_c
            if a.imax is not None:
                integ = max(-a.imax, min(a.imax, integ))
            raw_d = 0.0 if prev_e is None else (e - prev_e) / dt_c
            alpha = dt_c / (a.tf + dt_c) if a.tf > 0 else 1.0
            dfilt += alpha * (raw_d - dfilt)
            prev_e = e
            u = a.kp * e + a.ki * integ + a.kd * dfilt + a.kf * a.target
            u = max(-a.umax, min(a.umax, u))
            queue.append((t + a.dead, u))
            last_ctrl = t
            step = rng.choice(a.jitter) if a.jitter else a.dt[0]
            next_ctrl = t + step
        while queue and queue[0][0] <= t:
            u_applied = queue.pop(0)[1]
        v += h * (a.K * u_applied - v) / a.tau
        if a.plant == "pos":
            x += h * v
        xs.append((t, x if a.plant == "pos" else v))
        t += h
    return xs


def step_stats(xs, target, band):
    peak = max(y for _, y in xs) if target >= 0 else min(y for _, y in xs)
    over = 100.0 * (peak - target) / abs(target) if target else 0.0
    settle = None
    for t, y in reversed(xs):
        if abs(y - target) > band * abs(target):
            settle = t
            break
    final = xs[-1][1] - target
    tail = [y for t, y in xs if t > xs[-1][0] * 0.8]
    swing = max(tail) - min(tail)
    return over, settle, final, swing


def cmd_step(a):
    rng = random.Random(a.seed)
    xs = simulate(a, rng)
    if any(abs(y) > 1e6 or y != y for _, y in xs):
        print("UNSTABLE: diverged")
        return 2
    over, settle, final, swing = step_stats(xs, a.target, a.band)
    print("overshoot %.1f%%  settle(%.0f%%) %s  final error %.4g  last-20%% swing %.4g" % (
        over, 100 * a.band, "%.3f s" % settle if settle is not None else "immediately", final, swing))
    if swing > 0.05 * abs(a.target):
        print("still oscillating at the end (limit cycle / too little margin)")
        return 1
    return 0


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("cmd", choices=["margins", "step", "maxkp"])
    ap.add_argument("--plant", choices=["vel", "pos"], default="vel")
    ap.add_argument("--K", type=float, required=True, help="steady-state speed per unit command")
    ap.add_argument("--tau", type=float, required=True, help="mechanical time constant, s")
    ap.add_argument("--kp", type=float, default=0.0)
    ap.add_argument("--ki", type=float, default=0.0)
    ap.add_argument("--kd", type=float, default=0.0)
    ap.add_argument("--kf", type=float, default=0.0, help="feedforward per unit target (step only)")
    ap.add_argument("--tf", type=float, default=0.0, help="derivative filter time constant, s")
    ap.add_argument("--dead", type=float, default=0.0, help="command->motion dead time, s")
    ap.add_argument("--dt", type=float, nargs="+", default=[0.03], help="loop periods to check")
    ap.add_argument("--late", action="store_true", help="command applied a full loop late")
    ap.add_argument("--jitter", type=float, nargs="*", help="step: loop periods to draw from at random")
    ap.add_argument("--assume-dt", type=float, help="step: controller uses this fixed dt instead of the measured one")
    ap.add_argument("--target", type=float, default=1.0)
    ap.add_argument("--umax", type=float, default=1e9)
    ap.add_argument("--imax", type=float)
    ap.add_argument("--band", type=float, default=0.02)
    ap.add_argument("--time", type=float, default=3.0)
    ap.add_argument("--pm", type=float, default=45.0)
    ap.add_argument("--seed", type=int, default=1)
    a = ap.parse_args(argv)
    if a.cmd == "margins":
        return cmd_margins(a)
    if a.cmd == "maxkp":
        return cmd_maxkp(a)
    return cmd_step(a)


if __name__ == "__main__":
    sys.exit(main())
