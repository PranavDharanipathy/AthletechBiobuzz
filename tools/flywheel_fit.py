#!/usr/bin/env python3
"""Robot logs -> the flywheel's wheel model (the one in Systems/Flywheel/FlywheelModel.java), fitted on encoder COUNTS.

  python -I tools/flywheel_fit.py fit RUN...       fit each run (and all of them together), say if it can be trusted
  python -I tools/flywheel_fit.py fit RUN --no-save   print only
  python -I tools/flywheel_fit.py compare RUN...   the code's constants, the session's result and a fresh fit flown open
                                                   loop for 0.3 / 1 / 3 s against what the wheel really did
  python -I tools/flywheel_fit.py balls RUN...     what each ball took and how far apart they were

New logs have flywheel.count1 / count2 / count_time. Old logs (the one-motor shooter, labelled) give counts as
cumsum(round(estimate x loop_dt)). Old Autotuner runs are fitted on their IDENTIFY stage (--all: every ball-free stretch).
Writes tuning-data/flywheel-fit/<run>.properties. plant.properties there is the old robot's and is never touched.
"""
import argparse
import math
import os
import sys

import numpy as np

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
sys.dont_write_bytecode = True
import logdirs  # noqa: E402
import robot_log  # noqa: E402
import tune_loop  # noqa: E402

OUT = os.path.join(os.path.dirname(HERE), 'tuning-data', 'flywheel-fit')
SHOOTER = 'two_motor_1_2'
REF = 1500.0
CMD = 0.005
MAX_STEP = 0.0125
SPAN = 0.1
SIGMA = 12.0
NAMES = ('accel_per_volt', 'kv', 'ks', 'friction_f0', 'friction_f1', 'friction_f2', 'softness')
LOW = [math.log(20), math.log(0.0008), -0.3, 0.0, 0.0, 0.4]
HIGH = [math.log(500), math.log(0.009), 2.0, 3.0, 3.0, 1.8]
PRIOR = [None, None, 0.6, 0.5, 0.4, 1.0]
PRIOR_SD = [None, None, 0.4, 0.5, 0.5, 0.2]
DIFF = [0.01, 0.01, 0.02, 0.02, 0.02, 0.03]
HORIZONS = (0.3, 1.0, 3.0)
BIAS_LIMIT = {0.3: 10, 1.0: 20, 3.0: 35}
RMS_LIMIT = {0.3: 20, 1.0: 35, 3.0: 60}


# ---------------------------------------------------------------- loading

def increments(one, two):
    """wheel ticks per sample from both encoders: their mean, or the one that is still turning"""
    a = np.nan_to_num(np.diff(one, prepend=one[0]))
    b = np.nan_to_num(np.diff(two, prepend=two[0]))
    total_a, total_b = np.sum(np.abs(a)), np.sum(np.abs(b))
    if total_b < 0.5 * total_a:
        return a, 'encoder 2 is not counting: encoder 1 only'
    if total_a < 0.5 * total_b:
        return b, 'encoder 1 is not counting: encoder 2 only'
    mean = (a + b) / 2
    mean = np.where((np.abs(a) < 0.25) & (np.abs(b) > 4), b, mean)
    mean = np.where((np.abs(b) < 0.25) & (np.abs(a) > 4), a, mean)
    return mean, ''


def clean(step, t, raw):
    """a hub reseed or reset shows up as one absurd jump in the counts: put the reading there instead"""
    dt = np.diff(t, prepend=t[0])
    bad = (np.abs(step) > 5000 * np.maximum(dt, 0) + 20) | ~np.isfinite(step)
    return np.where(bad, raw * np.clip(dt, 0, 0.25), step)


def load(name):
    r = robot_log.Run(robot_log.find(name))
    label = os.path.basename(r.folder)

    def g(c, fill=np.nan):
        return np.array(r.col(c), float) if r.has(c) else np.full(r.rows, fill)

    if not r.has('flywheel.power') or not r.has('flywheel.volts'):
        sys.exit('%s has no flywheel channels' % label)
    d = {'name': label, 'auto': 'Autotuner' in label, 'new': r.has('flywheel.count1') and r.has('flywheel.count_time')}
    d['p'] = np.nan_to_num(g('flywheel.power'))
    d['v'] = g('flywheel.volts')
    d['raw'] = np.nan_to_num(g('flywheel.raw_velocity'))
    d['stage'] = g('agent.stage')
    battery = g('power.battery_v')
    clear = np.nan_to_num(g('blocker.clear'))
    feeding = np.nan_to_num(g('flywheel.feeding'))
    if d['new']:
        step, d['note'] = increments(g('flywheel.count1'), g('flywheel.count2', 0))
        d['t'] = np.nan_to_num(g('flywheel.count_time'))
        d['tu'] = d['t']
        d['pos'] = np.cumsum(clean(step, d['t'], d['raw']))
        low_limit = 5.7
    else:
        dt = np.nan_to_num(g('flywheel.loop_dt'))
        clock = np.cumsum(dt)
        d['pos'] = np.cumsum(clean(np.rint(np.nan_to_num(g('flywheel.estimate') * dt)), clock, d['raw']))
        d['t'] = clock
        d['tu'] = clock
        if not d['auto']:
            # a TeleOp's count belongs to the bulk read, about the previous record
            rec = g('time.t')
            read = np.concatenate([[rec[0] - 0.03], rec[:-1]]) + 0.002
            d['t'] = read
            d['tu'] = clock + np.median(read - clock) + 0.010
        d['note'] = 'OLD one-motor shooter'
        low_limit = 8.2
    low = np.isfinite(battery) & (battery < low_limit)
    if not d['new']:
        # the old code froze flywheel.volts under 8 V
        d['v'] = np.where(low, battery, d['v'])
    ball = np.zeros(r.rows, bool)
    last = -1e9
    for i in range(r.rows):
        if clear[i] > 0.5 or feeding[i] > 0.5:
            last = d['t'][i]
        ball[i] = d['t'][i] - last <= 0.6
    d['feeding'] = (feeding > 0.5) if r.has('flywheel.feeding') else (clear > 0.5)
    d['good'] = ~ball & ~low & np.isfinite(d['v']) & np.isfinite(d['pos']) & np.isfinite(d['t'])
    d['low_share'] = float(np.mean(low))
    return d


def title(d):
    return d['name'] + (' [%s]' % d['note'] if d['note'] else '')


def speed_at(d, i, lo, hi):
    """wheel speed at row i from the counts around it (a parabola through up to 11 rows in [lo, hi))"""
    a, b = max(lo, i - 5), min(hi, i + 6)
    if b - a < 3:
        return float(d['raw'][i])
    t = d['t'][a:b] - d['t'][i]
    return max(0.0, float(np.polyfit(t, d['pos'][a:b] - d['pos'][i], 2)[1]))


def stretches(mask, t, seconds):
    out = []
    start = None
    for i in range(len(t) + 1):
        ok = i < len(t) and mask[i] and (start is None or 0 < t[i] - t[i - 1] < 0.25)
        if ok and start is None:
            start = i
        elif not ok and start is not None:
            if t[i - 1] - t[start] >= seconds:
                out.append((start, i))
            start = i if i < len(t) and mask[i] else None
    return out


def segment(d, a, b):
    w0 = 0.0 if d['pos'][min(b - 1, a + 1)] - d['pos'][a] < 1 else speed_at(d, a, a, b)
    return {'t': (d['t'][a:b] - d['t'][a]).tolist(), 'p': d['p'][a:b].tolist(), 'v': d['v'][a:b].tolist(),
            'pos': (d['pos'][a:b] - d['pos'][a]).tolist(), 'w0': w0, 'rows': (a, b)}


def identify_rows(d):
    """old Autotuner: first powered row to the end of IDENTIFY"""
    powered = np.flatnonzero(np.abs(d['p']) > 0.05)
    stage = np.flatnonzero(d['stage'] == 0)
    if d['new'] or not d['auto'] or len(powered) == 0 or len(stage) == 0:
        return None
    a = int(powered[0])
    stage = stage[stage >= a]
    if len(stage) == 0:
        return None
    if a > 0 and d['raw'][a - 1] == 0:
        a -= 1
    return a, int(stage[-1]) + 1


def fit_segments(d, whole):
    rows = None if whole else identify_rows(d)
    if rows:
        return [segment(d, *rows)], 'IDENTIFY stage'
    segs = [segment(d, a, b) for a, b in stretches(d['good'], d['t'], 1.5) if np.max(np.abs(d['p'][a:b])) > 0.05]
    return segs, 'every ball-free stretch'


# ---------------------------------------------------------------- the model

def acceleration(m, w, p, v):
    """FlywheelModel.java; an old-shooter model (with 'coast') is accel * max(volts left over, -coast)"""
    if 'coast' in m:
        return m['accel_per_volt'] * max(p * v - m['kv'] * w - m['ks'] * math.tanh(w / 35), -m['coast'])
    r = w / REF
    friction = (m['friction_f0'] + m.get('friction_f1', 0) * r + m['friction_f2'] * r * r) * (w / 20 if w < 20 else 1)
    if p == 0:
        drive = 0.0
    elif p < 0:
        drive = p * v - m['kv'] * w
    else:
        s = m['softness']
        z = (p * v - m['ks'] - m.get('load', 0.0) - m['kv'] * w) / s
        drive = s * (z + math.log1p(math.exp(-z)) if z > 0 else math.log1p(math.exp(z)))
    return m['accel_per_volt'] * (drive - friction)


def fly(m, seg):
    """open loop from the segment's first speed with the logged power and volts: (position, speed) at each row"""
    t, p, v = seg['t'], seg['p'], seg['v']
    delay = 0.0 if 'coast' in m else CMD
    w, x = seg['w0'], 0.0
    xs, ws = [0.0], [w]
    for i in range(len(t) - 1):
        dt = t[i + 1] - t[i]
        first = min(delay, dt)
        for length, power in ((first, p[i - 1] if i else 0.0), (dt - first, p[i])):
            if length <= 0:
                continue
            n = int(length / MAX_STEP) + 1
            h = length / n
            for _ in range(n):
                k1 = acceleration(m, w, power, v[i])
                k2 = acceleration(m, max(0.0, w + 0.5 * h * k1), power, v[i])
                new = max(0.0, w + h * k2)
                x += 0.5 * (w + new) * h
                w = new
        xs.append(x)
        ws.append(w)
    return xs, ws


def unpack(q):
    return dict(zip(NAMES, (math.exp(q[0]), math.exp(q[1]), float(q[2]), float(q[3]), float(q[4]), float(q[5]))))


def windows(seg):
    out = [0]
    for i in range(1, len(seg['t'])):
        if seg['t'][i] - seg['t'][out[-1]] >= SPAN:
            out.append(i)
    return out


def residuals(m, segs):
    """model minus measured mean speed between samples 0.1 s apart"""
    r = []
    for s in segs:
        x, _ = fly(m, s)
        j = windows(s)
        for a, b in zip(j, j[1:]):
            r.append(((x[b] - x[a]) - (s['pos'][b] - s['pos'][a])) / (s['t'][b] - s['t'][a]))
    return np.array(r)


def fit(segs, accel=100.0, kv=0.0021, use=None, fixed_softness=False):
    """Levenberg-Marquardt on count differences: Huber, weak priors on the friction terms. -> (model, residuals)"""
    sd = list(PRIOR_SD)
    if fixed_softness:
        sd[5] = 1e-4
    q = [math.log(accel), math.log(kv), 0.6, 0.5, 0.4, 1.0]

    def res(z):
        return residuals(unpack(z), segs)

    r = res(q)
    use = np.arange(len(r)) if use is None else use

    def cost(z, rr):
        e = np.abs(rr[use]) / SIGMA
        c = float(np.sum(np.where(e < 4, 0.5 * e * e, 4 * e - 8)))
        return c + sum(0.5 * ((z[k] - PRIOR[k]) / sd[k]) ** 2 for k in range(2, 6))

    c = cost(q, r)
    lam = 1e-2
    for _ in range(15):
        jac = []
        for k in range(6):
            z = list(q)
            h = DIFF[k] if q[k] + DIFF[k] <= HIGH[k] else -DIFF[k]
            z[k] += h
            jac.append((res(z)[use] - r[use]) / h)
        jac = np.array(jac).T
        e = np.abs(r[use]) / SIGMA
        weight = np.where(e < 4, 1.0, 4 / np.maximum(e, 1e-9)) / SIGMA ** 2
        normal = jac.T @ (jac * weight[:, None])
        grad = jac.T @ (weight * r[use])
        for k in range(2, 6):
            normal[k, k] += 1 / sd[k] ** 2
            grad[k] += (q[k] - PRIOR[k]) / sd[k] ** 2
        better = False
        for _ in range(6):
            try:
                step = np.linalg.solve(normal + lam * np.diag(np.diag(normal)), -grad)
            except np.linalg.LinAlgError:
                lam *= 10
                continue
            step = np.clip(step, -0.7, 0.7)
            z = [max(LOW[k], min(HIGH[k], q[k] + step[k])) for k in range(6)]
            rz = res(z)
            cz = cost(z, rz)
            if cz < c:
                better = True
                break
            lam *= 5
        if not better:
            break
        small = max(abs(z[k] - q[k]) for k in range(6)) < 2e-3 or c - cz < 1e-3 * c
        q, r, c = z, rz, cz
        lam = max(lam / 5, 1e-5)
        if small:
            break
    return unpack(q), r


def rms(r):
    return float(np.sqrt(np.mean(np.square(r)))) if len(r) else float('nan')


def hold_volts(m, w):
    if 'coast' in m:
        return m['kv'] * w + m['ks']
    f = max(0.02, m['friction_f0'] + m.get('friction_f1', 0) * (w / REF) + m['friction_f2'] * (w / REF) ** 2) / m['softness']
    return m['kv'] * w + m['ks'] + m.get('load', 0.0) + m['softness'] * math.log(math.expm1(f))


def describe(m):
    if 'coast' in m:
        return 'accel %.0f/V, kv %.5f, ks %.2f V, coast %.2f V (old-shooter model), holds 1500 at %.2f V' % (
            m['accel_per_volt'], m['kv'], m['ks'], m['coast'], hold_volts(m, 1500))
    return 'accel %.0f/V, kv %.5f, ks %.2f V, friction %.2f + %.2f V, softness %.2f, holds 1500 at %.2f V' % (
        tuple(m[n] for n in NAMES) + (hold_volts(m, 1500),))


# ---------------------------------------------------------------- fit

def judge(d, segs):
    """study_plant.md section 3, 'Trust it only if' -> (model, rms, held-out rms, [why not])"""
    model, r = fit(segs)
    cut = int(0.65 * len(r))
    held = fit(segs, use=np.arange(cut), fixed_softness=True)[1]
    held_rms = rms(held[cut:])
    other = fit(segs, 200.0, 0.00105)[0]
    why = []
    if not rms(r) <= 20:
        why.append('fit rms %.1f ticks/s, over 20' % rms(r))
    if not held_rms <= 35:
        why.append('rms on the part it did not see %.1f, over 35' % held_rms)
    for n, i in (('accel_per_volt', 0), ('kv', 1)):
        if min(abs(math.log(model[n]) - LOW[i]), abs(math.log(model[n]) - HIGH[i])) < 0.01:
            why.append('%s is stuck on its bound' % n)
        if abs(other[n] / model[n] - 1) > 0.03:
            why.append('a second starting point gives %s %.4g, not %.4g' % (n, other[n], model[n]))
    peak = max(max(speed_at(d, i, *s['rows']) for i in range(s['rows'][0], s['rows'][1], 3)) for s in segs)
    if peak <= 1200:
        why.append('peak speed only %.0f ticks/s, needs over 1200' % peak)
    first = segs[0]
    k = next((i for i, p in enumerate(first['p']) if p > 0.05), None)
    if k is None or first['pos'][min(len(first['pos']) - 1, k + 15)] - first['pos'][k] < 20:
        why.append('the counts did not rise on the first power step (encoder, or motor direction)')
    return model, rms(r), held_rms, why


def cmd_fit(a):
    every = []
    for name in a.runs:
        d = load(name)
        segs, what = fit_segments(d, a.all)
        if not segs:
            print('%s: no ball-free stretch of 1.5 s with the wheel powered, nothing to fit' % title(d))
            continue
        every += segs
        model, fit_rms, held_rms, why = judge(d, segs)
        print('%s: %s, %.0f s%s' % (title(d), what, sum(s['t'][-1] for s in segs),
                                    ', battery too low to use %.0f%% of the run' % (100 * d['low_share']) if d['low_share'] > 0.01 else ''))
        print('  %s' % describe(model))
        print('  rms %.1f ticks/s, on the last 35%% unseen %.1f: %s' % (fit_rms, held_rms, 'TRUST IT' if not why else 'DO NOT TRUST IT: ' + '; '.join(why)))
        if not a.no_save:
            os.makedirs(OUT, exist_ok=True)
            path = os.path.join(OUT, d['name'] + '.properties')
            with open(path, 'w', encoding='utf-8', newline='\n') as f:
                f.write('# tools/flywheel_fit.py, %s of %s\n' % (what, d['name']))
                f.write('kind=fit\nshooter=%s\n' % (SHOOTER if d['new'] else 'one_motor_old'))
                for n in NAMES:
                    f.write('%s=%.6g\n' % (n, model[n]))
                f.write('fit_rms=%.3g\nheld_out_rms=%.3g\ntrusted=%s\n' % (fit_rms, held_rms, 'false' if why else 'true'))
                if why:
                    f.write('why_not=%s\n' % '; '.join(why))
            print('  wrote', path)
    if len(a.runs) > 1 and every:
        model, r = fit(every)
        print('all %d runs together (not saved): %s; rms %.1f ticks/s' % (len(a.runs), describe(model), rms(r)))


# ---------------------------------------------------------------- compare

def properties(path):
    out = {}
    if os.path.isfile(path):
        for line in open(path, encoding='utf-8'):
            if '=' in line and not line.startswith('#'):
                k, v = line.split('=', 1)
                out[k.strip()] = v.strip()
    return out


def code_model():
    """(label, model) from TunedConstants / FlywheelConstants"""
    c = tune_loop.constant_value
    m = {'accel_per_volt': c('FLYWHEEL_ACCEL_PER_VOLT'), 'kv': tune_loop.coefficient(5), 'ks': tune_loop.coefficient(6),
         'friction_f0': c('FLYWHEEL_FRICTION_F0'), 'friction_f1': c('FLYWHEEL_FRICTION_F1'), 'friction_f2': c('FLYWHEEL_FRICTION_F2'), 'softness': c('FLYWHEEL_SOFTNESS')}
    if None not in m.values():
        return 'code', m
    coast = c('FLYWHEEL_COAST_VOLTS')
    if coast is None or None in (m['accel_per_volt'], m['kv'], m['ks']):
        sys.exit('FlywheelConstants / TunedConstants lack the wheel constants')
    return 'code (old-shooter model)', {'accel_per_volt': m['accel_per_volt'], 'kv': m['kv'], 'ks': m['ks'], 'coast': coast}


def session_model(run):
    stamp = tune_loop.stamp(run)
    root = os.path.join(logdirs.FLYWHEEL_AGENT, 'agent')
    for s in sorted(os.listdir(root)) if stamp and os.path.isdir(root) else []:
        t = tune_loop.stamp(s)
        if t is None or abs((t - stamp).total_seconds()) > 30:
            continue
        p = properties(os.path.join(root, s, 'result.properties'))
        try:
            if 'friction_f0' in p:
                m = {n: float(p[n]) for n in NAMES}
                load = float(p.get('load_volts', 0))
                m['load'] = load if math.isfinite(load) else 0.0
                return 'session result', m
            return 'session result (old-shooter model)', {'accel_per_volt': float(p['accel_per_volt']), 'kv': float(p['kv']),
                                                          'ks': float(p['ks']), 'coast': float(p['coast_volts'])}
        except (KeyError, ValueError):
            return None
    return None


def regime(p, rise, horizon):
    if min(p) < -0.001:
        return 'braking'
    if max(p) <= 0.001:
        return 'coasting'
    limit = max(40.0, 100 * horizon)
    return 'spin-up' if rise > limit else 'slowing' if rise < -limit else 'holding'


def free_windows(d, mask, horizon):
    out = []
    for lo, hi in stretches(mask, d['t'], horizon):
        i = lo
        while True:
            j = int(np.searchsorted(d['t'][lo:hi], d['t'][i] + horizon)) + lo
            if j >= hi:
                break
            w0, w1 = speed_at(d, i, lo, hi), speed_at(d, j, lo, hi)
            if w0 > 200 and d['t'][j] - d['t'][i] <= horizon + 0.3:
                seg = segment(d, i, j + 1)
                seg['w0'] = w0
                seg['w1'] = w1
                seg['regime'] = regime(seg['p'], w1 - w0, horizon)
                out.append(seg)
            i = j
    return out


def errors(model, segs):
    """real - model at the end of each window, by regime (+ = the real wheel is faster)"""
    out = {}
    for s in segs:
        w = fly(model, s)[1]
        out.setdefault(s['regime'], []).append(s['w1'] - w[-1])
    out['all'] = [e for v in list(out.values()) for e in v]
    return {k: np.array(v) for k, v in out.items()}


def verdict(table):
    """table[horizon] = errors() of one model"""
    wrong = {}
    seen = False
    for h, by in table.items():
        for name, e in by.items():
            if name == 'all' or len(e) < 3:
                continue
            seen = True
            bias = float(np.mean(e))
            if abs(bias) > BIAS_LIMIT[h]:
                wrong.setdefault(name, '%s (real wheel %.0f %s after %g s)' % (name, abs(bias), 'faster' if bias > 0 else 'slower', h))
            elif rms(e) > RMS_LIMIT[h]:
                wrong.setdefault(name, '%s (scatter %.0f rms after %g s)' % (name, rms(e), h))
    if not seen:
        return 'not enough data to say'
    if wrong:
        return 'the model is wrong in ' + ', '.join(wrong.values())
    powered = [k for by in table.values() for k, e in by.items() if k in ('spin-up', 'holding') and len(e) >= 3]
    if not powered:
        return 'not enough to say: no powered windows were judged (only %s)' % ', '.join(sorted({k for by in table.values() for k in by if k != 'all'}))
    return 'the model is right'


def cmd_compare(a):
    total = {}
    for name in a.runs:
        d = load(name)
        rows = identify_rows(d)
        mask = d['good'].copy()
        if rows:
            mask[:rows[1]] = False
            fitted, where = [segment(d, *rows)], 'after IDENTIFY (the fresh fit saw only IDENTIFY)'
        else:
            end = d['t'][0] + 0.65 * (d['t'][-1] - d['t'][0])
            early = d['good'] & (d['t'] < end)
            fitted = [segment(d, lo, hi) for lo, hi in stretches(early, d['t'], 1.5) if np.max(np.abs(d['p'][lo:hi])) > 0.05]
            mask &= d['t'] >= end
            where = 'in the last 35% of the run (the fresh fit saw only the first 65%)'
        models = [code_model()]
        session = session_model(d['name'])
        if session:
            models.append(session)
        if fitted:
            models.append(('fresh fit', fit(fitted)[0]))
        print('%s: judged on ball-free windows %s' % (title(d), where))
        frees = {h: free_windows(d, mask, h) for h in HORIZONS}
        if not frees[0.3]:
            print('  nothing left to judge on')
            continue
        for label, m in models:
            table = {h: errors(m, frees[h]) for h in HORIZONS}
            print('  %s: %s' % (label, describe(m)))
            for reg in ('all', 'spin-up', 'holding', 'slowing', 'coasting', 'braking'):
                if not any(len(table[h].get(reg, [])) for h in HORIZONS):
                    continue
                cells = []
                for h in HORIZONS:
                    e = table[h].get(reg, [])
                    cells.append('%g s: %+4.0f / %3.0f (%d)' % (h, np.mean(e), rms(e), len(e)) if len(e) else '%g s: -' % h)
                print('    %-8s %s' % (reg, ' | '.join('%-22s' % c for c in cells)))
            print('    -> %s' % verdict(table))
            for h in HORIZONS:
                if len(table[h]['all']):
                    total.setdefault(label.split(' (')[0], {}).setdefault(h, []).append(rms(table[h]['all']))
    print('cells: bias (real - model) / rms in ticks/s (windows)')
    if len(a.runs) > 1:
        print('over all runs, rms of each run\'s rms:')
        for key, by in total.items():
            print('  %-15s %s' % (key, ', '.join('%g s: %.0f (%d runs)' % (h, rms(v), len(v)) for h, v in sorted(by.items()))))


# ---------------------------------------------------------------- balls (scratch balls/est.py)

H = 0.005
SIGMA_COUNT, SIGMA_READING = 3.5, 9.0


def wheel_grid(d, m, a, b):
    """rows read in [a, b], a 5 ms grid around them and the model's speed on it from the real speed at the start"""
    rows = np.where((d['tr'] >= a) & (d['tr'] <= b))[0]
    grid = np.arange(d['tr'][rows[0]] - 0.09, d['tr'][rows[-1]] + H, H)
    j = np.clip(np.searchsorted(d['tu'] + 0.004, grid, side='right') - 1, 0, None)
    first = d['raw'][rows[d['tr'][rows] < a + 0.3]]
    w = float(first.mean()) if len(first) else float(d['raw'][rows[0]])
    out = np.empty(len(grid))
    for i in range(len(grid)):
        out[i] = w
        w = max(0.0, w + H * acceleration(m, w, d['p'][j[i]], d['v'][j[i]]))
    return rows, grid, out


def lost(t, tau, decay, on_wheel=0.02):
    """count and 50 ms reading taken by one unit of speed lost at tau"""
    def gone(x):
        x = np.maximum(x, 0)
        return -(1 - np.exp(-decay * x)) / decay

    def count(x):
        return (gone(x) + gone(x - on_wheel)) / 2
    return count(t - tau), (count(t - 0.004 - tau) - count(t - 0.054 - tau)) / 0.05


def fit_burst(d, m, a, b, low, high, most=6, threshold=15):
    if not np.any((d['tr'] >= a) & (d['tr'] <= b)):
        return None
    rows, grid, w = wheel_grid(d, m, a, b)
    tr = d['tr'][rows]
    if len(rows) < 15 or np.max(np.diff(tr)) > 0.15 or np.any(d['raw'][rows] < 900):
        return None
    pos = np.concatenate([[0], np.cumsum((w[1:] + w[:-1]) / 2) * H])
    model_count = np.interp(tr, grid, pos)
    model_reading = (np.interp(tr - 0.004, grid, pos) - np.interp(tr - 0.054, grid, pos)) / 0.05
    y = np.r_[(d['pos'][rows] - d['pos'][rows[0]] - (model_count - model_count[0])) / SIGMA_COUNT, (d['raw'][rows] - model_reading) / SIGMA_READING]
    x = tr - tr[0]
    n = len(x)
    zero, one = np.zeros(n), np.ones(n)
    base = np.vstack([np.r_[one / SIGMA_COUNT, zero], np.r_[x / SIGMA_COUNT, one / SIGMA_READING],
                      np.r_[x * x / 2 / SIGMA_COUNT, np.maximum(x - 0.029, 0) / SIGMA_READING]]).T
    decay = max(0.05, m['accel_per_volt'] * m['kv'])

    def column(tau):
        c, r = lost(tr, tau, decay)
        return np.r_[c / SIGMA_COUNT, r / SIGMA_READING]

    grid_tau = np.arange(low, high, 0.01)
    if len(grid_tau) == 0:
        return None
    candidates = np.array([column(g) for g in grid_tau]).T

    def design(taus):
        return np.column_stack([base] + [column(g) for g in taus]) if taus else base

    def solve(taus, weight):
        xx = design(taus)
        prior = np.r_[0, 0, 1 / 60.0, np.zeros(len(taus))]
        s = np.linalg.lstsq(np.vstack([xx * weight[:, None], prior]), np.r_[y * weight, 0], rcond=None)[0]
        e = y - xx @ s
        return s, e, float(np.where(np.abs(e) < 2, e * e, 4 * np.abs(e) - 4).sum())

    def robust(taus):
        weight = np.ones(2 * n)
        for _ in range(4):
            s, e, c = solve(taus, weight)
            weight = np.sqrt(np.minimum(1, 2 / np.maximum(np.abs(e), 1e-9)))
        return s, e, c, weight

    taus = []
    s, e, c, weight = robust(taus)
    while len(taus) < most:
        q = np.linalg.qr(design(taus) * weight[:, None])[0]
        cw = candidates * weight[:, None]
        cp = cw - q @ (q.T @ cw)
        yw = y * weight
        yq = yw - q @ (q.T @ yw)
        size = (cp ** 2).sum(0)
        amount = (cp.T @ yq) / np.maximum(size, 1e-9)
        gain = np.where((amount > 0) & (size > 1e-3), amount * amount * size, 0)
        for g in taus:
            gain[np.abs(grid_tau - g) < 0.05] = 0
        if gain.max() < threshold * 0.5:
            break
        new = sorted(taus + [float(grid_tau[np.argmax(gain)])])
        best = robust(new)
        for step in (0.02, 0.01, 0.005):
            for _ in range(2):
                for j in range(len(new)):
                    for move in (-step, step):
                        z = list(new)
                        z[j] += move
                        if not low <= z[j] <= high + 0.02 or any(abs(z[j] - z[k]) < 0.045 for k in range(len(z)) if k != j):
                            continue
                        if solve(z, best[3])[2] < best[2] - 1e-6:
                            new = z
                            best = robust(z)
        if best[2] > c - threshold or np.any(best[0][3:] < 12):
            break
        taus = new
        s, e, c, weight = best
    return {'taus': taus, 'drops': [float(v) for v in s[3:]]}


def openings(d, gap=0.7):
    f, t = d['feeding'], d['tu']
    up = t[1:][f[1:] & ~f[:-1]]
    down = t[1:][~f[1:] & f[:-1]]
    out = []
    for u in up:
        e = down[down > u]
        e = e[0] if len(e) else t[-1]
        if out and u - out[-1][1] < gap:
            out[-1][1] = e
        else:
            out.append([u, e])
    return out


def ball_model(d, wanted):
    """the wheel to hold the balls against: the named saved fit, this run's own fit if it can be trusted, else the newest
    trusted saved fit of the same shooter. A fit on a match with a bad wheel model gives bad ball sizes."""
    saved = sorted(f for f in os.listdir(OUT) if f.endswith('.properties') and f != 'plant.properties') if os.path.isdir(OUT) else []
    if not wanted:
        segs = fit_segments(d, False)[0]
        if segs:
            model, _, _, why = judge(d, segs)
            if not why:
                return model, 'this run\'s own fit'
    shooter = SHOOTER if d['new'] else 'one_motor_old'
    for name in reversed(saved):
        p = properties(os.path.join(OUT, name))
        if (wanted and wanted not in name) or p.get('shooter') != shooter or (not wanted and p.get('trusted') != 'true'):
            continue
        return {n: float(p[n]) for n in NAMES}, 'saved fit ' + name[:-len('.properties')]
    sys.exit('%s: no wheel model to hold the balls against: run `fit` on an Autotuner run of this shooter first' % title(d))


def cmd_balls(a):
    for name in a.runs:
        d = load(name)
        d['tr'] = d['t']
        model, what = ball_model(d, a.model)
        print('%s: wheel from %s: %s' % (title(d), what, describe(model)))
        bursts = openings(d)
        drops, gaps, counts = [], [], []
        for k, (up, end) in enumerate(bursts):
            after = bursts[k + 1][0] if k + 1 < len(bursts) else d['tr'][-1]
            before = bursts[k - 1][1] + 0.5 if k else d['tr'][0]
            start = max(up - 0.5, before)
            stop = min(end + 0.9, after - 0.02)
            if up - start < 0.2 or stop - end < 0.35:
                continue
            q = fit_burst(d, model, start, stop, up + 0.10, min(end + 0.45, stop - 0.1))
            if q is None:
                continue
            counts.append(len(q['taus']))
            drops += q['drops']
            gaps += list(np.diff(q['taus']))
        if not drops:
            print('  %d openings, %d usable, no balls seen' % (len(bursts), len(counts)))
            continue
        print('  %d openings, %d usable, %d balls; bursts by ball count: %s' % (
            len(bursts), len(counts), len(drops), ', '.join('%d x %d' % (counts.count(n), n) for n in sorted(set(counts)))))
        print('  per ball: median %.0f ticks/s (middle half %.0f-%.0f)' % (np.median(drops), np.percentile(drops, 25), np.percentile(drops, 75)))
        if gaps:
            print('  apart: median %.0f ms (middle half %.0f-%.0f, %d gaps)' % (
                1000 * np.median(gaps), 1000 * np.percentile(gaps, 25), 1000 * np.percentile(gaps, 75), len(gaps)))
        print('  balls under 60 ms apart read as one; one ball alone is only good to about 14 ticks/s')


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = p.add_subparsers(dest='cmd', required=True)
    s = sub.add_parser('fit')
    s.add_argument('runs', nargs='+')
    s.add_argument('--all', action='store_true', help='old Autotuner runs: every ball-free stretch, not just IDENTIFY')
    s.add_argument('--no-save', action='store_true')
    s.set_defaults(f=cmd_fit)
    s = sub.add_parser('compare')
    s.add_argument('runs', nargs='+')
    s.set_defaults(f=cmd_compare)
    s = sub.add_parser('balls')
    s.add_argument('runs', nargs='+')
    s.add_argument('--model', help='part of a saved fit\'s run name (default: own fit if trusted, else the newest trusted one)')
    s.set_defaults(f=cmd_balls)
    a = p.parse_args()
    a.f(a)


if __name__ == '__main__':
    main()
