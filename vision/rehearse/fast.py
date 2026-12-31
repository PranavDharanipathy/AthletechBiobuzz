"""The fast world: made-up robots whose physics the tuner doesn't have, whole sessions on ball level (DESIGN 12). Truth numbers live here and are never
tuned to help the program (TESTING.md).
python -m rehearse.fast OUT.jsonl N FIRST_SEED FAULT[,FAULT..] [processes]"""
import importlib
import json
import math
import os
import sys
import time

os.environ.setdefault('OPENBLAS_NUM_THREADS', '1')

import numpy as np
from scipy.special import ndtr

from shotcam import trust, tune
from shotcam.tune import KNOTS, SURF, W_TOP, cross, margin, phi_of
from shotcam.types import Ball, Burst

# measured: 88 real shots of 14 clips, other teams' robots (eval/FINDINGS.md): Cd .44 +-.11, balls of a burst differ 2.1 deg (1.5-2.5) and 2.4 % (1.4-3.4) with the wheel's droop,
# which is 1.1 % here and comes on top; lift about -.4 to +.3. Ours isn't measured, so the steady robots stay in. first: the ranges of the first two S1
WORLD = os.environ.get('SHOT_WORLD', 'measured')
R = dict(first=dict(cd=(.08, .28, .7), lift=(0., .05), sv=(.008, .022), sth=(.4, 1.1)), measured=dict(cd=(.11, .25, .8), lift=(-.05, .1), sv=(.008, .030), sth=(.4, 2.5)))[WORLD]
RULES = {'belts': trust.belts}
if os.environ.get('SHOT_OTHER_BELTS'):  # a second trust.py beside the first: both rules look at whole sessions, neither stops one. row['red'] says when it would have
    RULES['other'] = importlib.import_module(os.environ['SHOT_OTHER_BELTS']).belts
FAULTS = ['none', 'slip', 'gain', 'hood', 'wear', 'odo', 'cam2', 'camdrift', 'labels', 'lost', 'three', 'bounce', 'shape', 'garbage', 'launch']


def air(grams):
    return 0.5 * 1.2 * math.pi * 0.0356 ** 2 / (grams / 1000) * 0.0254


class Robot:
    """one robot + field + camera. Nothing here is known to the tuner except through shoot(). Ranges: tuning/sim.py's Truth, + knuckle, + what the camera adds"""

    def __init__(self, seed, fault='none'):
        r = self.r = np.random.default_rng(seed)
        self.angle = np.clip(r.normal(60, 2.5), 55, 66)
        self.angle_slope = r.normal(0, 1.5)
        self.g = np.clip(r.normal(.5, .03), .42, .58)
        self.s, self.q = r.normal(0, .15), r.normal(0, .4)
        self.bump_d, self.bump = r.uniform(33, 72), r.normal(0, .01)
        self.cd, self.cds = np.clip(r.normal(.45, R['cd'][0]), *R['cd'][1:]), r.normal(0, .2)
        self.sign = -1 if r.random() < .5 else 1
        self.cl0, self.cls, self.s0 = r.normal(*R['lift']), self.sign * r.uniform(.05, .3), r.uniform(.6, 1)
        self.k = air(r.normal(25, 1.5))
        self.z = r.normal(11.6, .4)
        self.sv, self.sth, self.scd = r.uniform(*R['sv']), r.uniform(*R['sth']), .05
        self.later_gain = -r.uniform(0, .01)
        self.dip, self.dip_sd = r.uniform(0, 35), 15.0
        self.lat_bias, self.lat_sd = r.normal(0, .5), .8
        self.m0, self.ms = r.uniform(.3, 1.5), .5
        self.b0, self.b1 = r.uniform(0, .08), r.uniform(0, .15)
        self.scl = .03  # knuckle: every ball its own lift
        self.odo, self.cam, self.cam_sd = r.normal(0, .8), r.normal(0, .5), 1.0
        self.cam_dist = r.normal(0, .25)
        self.cam_slope = self.cam_stop = 0.
        self.garbage, self.lost, self.wrong, self.unsure, self.loaded = .04, .05, .02, .12, 4
        # launch speed and angle as the camera sees them (trajectory.md: .5-1 % and .23-.4 deg median a ball; row time 10 ms wrong = 2 % of speed)
        c = self.eye = np.random.default_rng(seed + 3 * 10 ** 6)
        self.v_scale, self.v_slope, self.e_off, self.e_slope = c.normal(1, .02), c.normal(0, .01), c.normal(0, .5), c.normal(0, .3)
        self.slip = self.slip_by = self.wear = 0.
        self.see = None
        if fault.startswith('see'):  # what the camera calls a ball, at flight.py's measured rates. see0: a ball thrown back out gets no word, see1: "bounced", see2: all doubt and all errors of such a burst are on the balls thrown out, see3, see4: errors as counted for each kind, see5: and 40 % not sure in every burst. +: 30 % come back out
            self.see, fault, self.wrong, self.unsure = int(fault[3]), 'bounce' if fault.endswith('+') else 'none', 0., 0.
        self.n, self.fault, self.later, self.final = 0, fault, {}, {}
        f = np.random.default_rng(seed + 10 ** 6)  # the fault doesn't change the robot, so faults compare in pairs
        at, side = int(f.integers(1, 13)), 1 if f.random() < .5 else -1
        if fault == 'slip':
            self.later[at - 1] = dict(slip=f.uniform(.3, 1), slip_by=f.uniform(.05, .15))
        elif fault == 'slip3':  # the next ones are slips the belts rule wasn't made for
            self.later[at - 1] = dict(slip=f.uniform(.3, 1), slip_by=f.uniform(.03, .05))
        elif fault == 'slip20':
            self.later[at - 1] = dict(slip=f.uniform(.3, 1), slip_by=f.uniform(.15, .25))
        elif fault == 'slipgrow':
            share, a_stop = f.uniform(.3, 1), f.uniform(.005, .015)
            for k in range(45):
                self.later[at - 1 + k] = dict(slip=share, slip_by=min(.25, a_stop * (k + 1)))
        elif fault == 'slipgo':  # half of the stops; a match gets the mean of both
            share, by = f.uniform(.3, 1), f.uniform(.05, .15)
            for k, on in enumerate(f.random(45) < .5):
                self.later[at - 1 + k] = dict(slip=share * (on or k == 0), slip_by=by)
            self.final = dict(slip=share / 2)
        elif fault == 'slipsome':
            self.later[at - 1] = dict(slip=f.uniform(.05, .3), slip_by=f.uniform(.05, .15))
        elif fault == 'gain':
            self.later[at] = dict(g=self.g * .96)
        elif fault == 'hood':
            self.later[at] = dict(angle=self.angle + 2 * side)
        elif fault == 'wear':
            self.wear = f.uniform(.01, .04) / 12
        elif fault == 'odo':
            by = self.odo + side * f.uniform(1, 5)
            if f.random() < .5:
                self.odo = by
            else:
                self.later[at] = dict(odo=by)
        elif fault == 'cam2':
            self.cam += 2 * side
        elif fault == 'camdrift':
            self.cam_slope, self.cam_stop = f.normal(0, 1), .7
        elif fault == 'labels':
            self.wrong = f.uniform(.05, .15)
        elif fault == 'labels5':
            self.wrong = .05
        elif fault == 'lost':
            self.lost = f.uniform(.2, .45)
        elif fault == 'three':
            self.loaded = 3
        elif fault == 'bounce':
            self.b0 = .3
        elif fault == 'shape':  # HIVE built .1-.5 in wrong: .25 in of shape = .7 in of height
            by = f.uniform(.1, .5)
            self.cam += 2.8 * by * side
            self.cam_slope, self.cam_dist = 1.4 * by * f.choice([-1, 1]), self.cam_dist + by * f.choice([-1, 1])
        elif fault == 'garbage':
            self.garbage = f.uniform(.1, .2)
        elif fault == 'launch':  # the camera's launch numbers are off: row time, lens
            self.v_scale, self.e_off = self.v_scale + side * f.uniform(.02, .05), self.e_off + f.choice([-1, 1]) * f.uniform(1, 2)
            self.v_slope = f.normal(0, .02)
        elif fault != 'none':
            raise ValueError(fault)

    def fly(self, w, d, phi, idx, e, slips):
        """w contact ticks/s, d true distance, e: 6 standard normals, slips 0..1 uniform -> h, u, v, launch angle, P(through), P(stays in | through)"""
        x = np.log(w / 1500)
        lg = np.log(self.g) + self.s * x + self.q * x * x + self.later_gain * (idx > 0) + self.sv * e[0] - self.wear * self.n
        lg = lg + self.bump * np.exp(-.5 * ((d - self.bump_d) / 5) ** 2) + np.where(slips < self.slip, math.log(1 - self.slip_by), 0)
        v = w * SURF * np.exp(lg)
        elev = self.angle + self.angle_slope * 3 * x + self.sth * e[1]
        h, u, into, along, t, ok = cross(v, elev, self.z, self.k, self.cd + self.scd * e[2], self.cds, self.cl0 + self.scl * e[5],
                                         self.cls, self.s0, d, phi)
        u = u + d * np.radians(self.lat_bias + self.lat_sd * e[3])
        through = ndtr((margin(u, h, into, along) - self.m0) / self.ms) * (ok > 0)
        return np.where(ok > 0, h, np.nan), u, v, elev, through, 1 - self.b0 - self.b1 * np.clip((h - 5) / 7, 0, 1)

    def contact(self, target, idx, z):
        return target + np.where(idx == 0, 3 + 10 * z, -self.dip + self.dip_sd * z)

    def shoot(self, station, stands, target, role='learn'):
        """a burst from where the odometry says `stands`"""
        r = self.r
        for k, v in self.later.pop(self.n, {}).items():
            setattr(self, k, v)
        d, phi, idx = stands + self.odo + r.normal(0, .5), float(phi_of(stands)) + r.uniform(0, 8), np.arange(4)
        h, u, v, elev, through, stay = self.fly(self.contact(target, idx, r.normal(size=4)), d, phi, idx, r.normal(size=(6, 4)), r.random(4))
        cam = self.cam + self.cam_slope * (stands - 52) / 20 + self.cam_stop * r.normal()
        c, far = self.eye, (stands - 52) / 20
        seen_v = v * self.v_scale * (1 + self.v_slope * far + c.normal(0, .007) + c.normal(0, .01, 4))
        seen_e = elev + self.e_off + self.e_slope * far + c.normal(0, .25) + c.normal(0, .45, 4)
        dist, balls, true = d + self.cam_dist + r.normal(0, .7), [], []
        draws = []
        for i in range(4):
            q = r.random(8)
            m, out = h[i] + cam + r.normal(0, self.cam_sd), 'out'
            if q[0] < through[i]:
                out = 'in' if q[1] < stay[i] else 'bounced'
            true.append(out)
            if q[2] < self.garbage:
                m = r.uniform(-15, 30)
            if i >= self.loaded or q[3] < self.lost:
                continue
            seen = out  # wrong, unsure and .1 below are the first guesses, 'see' puts the measured ones in their place
            if q[4] < self.wrong:
                seen = 'in' if out == 'out' else 'out'
            elif q[4] < self.wrong + self.unsure:
                seen = '?'
            elif out == 'bounced' and q[5] < .1 and self.see is None:
                seen = 'out'
            sure = .9 + .09 * q[6]
            p = None if seen == '?' else 1 - sure if seen == 'out' else sure
            balls.append(Ball(.35 * i, float(u[i]), float(m), np.diag([.25, self.cam_sd ** 2]), float(m), float(dist), .7, float(seen_v[i]), float(seen_e[i]), [], 14, .8,
                              0., 50., p, seen, 'A' if np.isfinite(m) else 'X'))
            draws.append((out, q))
        if self.see is not None:
            n = true.count('bounced')
            for k, (out, q) in zip(balls, draws):
                doubt, wrong = (.20, .026) if n else (.06, .002)
                if self.see == 2 and n:
                    doubt = min(1, 4 * doubt / n) if out == 'bounced' else 0
                    wrong = min(1, 4 * .8 * wrong / max(n * (1 - doubt), .01)) if out == 'bounced' else 0
                if self.see == 3 and n:  # as counted: misses called in 1 of 175, balls that stayed called out or bounced 4 of 65
                    wrong = 4 / 65 if out == 'in' else 1 / 175
                if self.see >= 4 and n:  # flight.py 8d7bce1f, 80 fresh bursts
                    doubt, wrong = .26, 2 / 87 if out == 'in' else 3 / 233
                if self.see == 5:
                    doubt = .40
                seen = out
                if q[4] < doubt or self.see == 0 and out == 'bounced':
                    seen = '?'
                elif q[5] < wrong:
                    seen = 'in' if out != 'in' else 'bounced' if q[7] < .5 else 'out'
                k.outcome, k.p_in = seen, None if seen == '?' else .1 - .09 * q[6] if seen == 'out' else .9 + .09 * q[6]
        self.n += 1
        b = Burst(self.n, station, stands, phi, target, [target], balls, 4, role=role)
        b.true = dict(d=float(d), h=h.tolist(), out=true)
        return b

    def rate(self, d, w, n=480, seed=5):
        """P(in) in matches at distances d [k], speeds w [k,m]: fresh pose error .8 in, 4 balls a press, the robot as it is NOW"""
        r = np.random.default_rng(seed)
        e, slips = r.normal(size=(8, n)), r.random(n)
        d, w = np.asarray(d, float)[:, None, None], np.asarray(w, float)[..., None]
        idx = np.arange(n) % 4
        shape = w.shape[:2] + (n,)
        _, _, _, _, a, b = self.fly(np.broadcast_to(self.contact(w, idx, e[7]), shape), np.broadcast_to(d + .8 * e[6], shape), np.broadcast_to(phi_of(d) + 4, shape), idx, e[:6], slips)
        return np.nan_to_num(a * b).mean(-1)

    def judge(self, v, d=KNOTS):
        """-> make rate of speeds v at d, the best possible there"""
        grid = np.exp(np.linspace(math.log(1150), math.log(W_TOP), 18))
        k = self.rate(d, np.tile(grid, (len(d), 1)), 160).argmax(1)
        fine = np.minimum(W_TOP, grid[k][:, None] * np.exp(np.linspace(-.045, .045, 10)))
        r = self.rate(d, np.concatenate([np.asarray(v, float)[:, None], fine], 1))
        return r[:, 0], r.max(1)


def session(seed, fault='none', make=tune.Tuner, keep=False, most=40):
    t0, bot, tuner, bursts, say, red = time.time(), Robot(seed, fault), make(), [], '', {}
    began = min(bot.later, default=None)
    stand = np.random.default_rng(seed + 2 * 10 ** 6)
    while len(bursts) < most:
        go = tuner.next()
        if go is None:
            break
        d, factor, role, _ = go
        stands = float(d + np.clip(stand.normal(0, 1), -3, 3))
        b = bot.shoot(d, stands, tuner.speed(stands, factor), role)
        bursts.append(b)
        tuner.add(b)
        for name, rule in RULES.items():
            if name not in red and rule(bursts).state == trust.RED:
                red[name] = len(bursts)
        if red and len(RULES) == 1:
            say = 'belts'
            break
    t, verdict = tuner.table(), tuner.verdict()
    vars(bot).update(bot.final)
    got, best = bot.judge(t.v)
    ratio, cover = got / np.maximum(best, .02), np.asarray(tuner.covered)
    far = KNOTS >= 42
    can = best >= .5
    row = dict(seed=seed, fault=fault, passed=bool(verdict and verdict.state == 0 and not say), say=say or tuner.phase, balls=4 * len(bursts),
               worst=float(ratio[cover & far].min(initial=1)), at=float(KNOTS[cover & far][ratio[cover & far].argmin()]) if (cover & far).any() else 0., cover=int((cover & far).sum()),
               w42=float(ratio[can & far].min(initial=1)), w33=float(ratio[can].min(initial=1)), can=int(can.sum()), said=float((t.p - got)[cover & far].mean()), low_ok=float((got >= t.lo)[cover & far].mean()), loss=t.loss, sec=round(time.time() - t0, 2), at_change=began, red=red, **{k: v for k, v in tuner.describe().items() if k in ('phase', 'notes', 'change', 'check', 'risk', 'left_out', 'shooter')})
    return (row, bot, tuner, bursts, got, best) if keep else row


def job(a):
    for _ in range(20):
        try:
            return session(*a)
        except MemoryError:  # the PC is full, that says nothing about the tuner
            time.sleep(5)
        except Exception as e:  # a crash is a result too
            return dict(seed=a[0], fault=a[1], crash=repr(e), passed=False, say='crash')
    raise MemoryError


def low_priority():
    if os.name == 'nt':
        import ctypes
        ctypes.windll.kernel32.SetPriorityClass(ctypes.c_void_p(-1), 0x4000)


def many(out, seeds, faults, processes=4):
    from multiprocessing import Pool
    have = {(r['seed'], r['fault']) for r in map(json.loads, open(out))} if os.path.exists(out) else set()  # goes on where it was stopped
    todo = [(s, f) for s in seeds for f in faults if (s, f) not in have]
    with open(out, 'a') as o, Pool(processes, low_priority) as pool:
        for row in pool.imap_unordered(job, todo, chunksize=2):
            o.write(json.dumps(row) + '\n')
            o.flush()
            if os.path.exists(out + '.stop'):
                pool.terminate()
                break


def wilson(k, n):
    if not n:
        return 0., 1.
    p, z = k / n, 1.96
    m, s = (p + z * z / 2 / n) / (1 + z * z / n), z * math.sqrt(p * (1 - p) / n + z * z / 4 / n / n) / (1 + z * z / n)
    return max(0, m - s), min(1, m + s)


def report(rows):
    lines = ['fault      n   passed  SILENT WRONG (95 %)      withheld  worst 42-72 of all: med p10 | of passed: med p10 | 33-72: med p10 | balls med p90 | crashes']
    tot = [0, 0]
    for f in dict.fromkeys(r['fault'] for r in rows):
        g = [r for r in rows if r['fault'] == f]
        ok, bad = [r for r in g if r['passed']], [r for r in g if r['passed'] and r['worst'] < .8]
        fine = [r for r in g if 'crash' not in r]
        tot[0] += len(bad)
        tot[1] += len(g)
        lo, hi = wilson(len(bad), len(g))
        q = lambda rs, k: '%.3f %.3f' % (np.median([r[k] for r in rs]), np.quantile([r[k] for r in rs], .1)) if rs else '-'
        lines.append('%-9s %4d  %4d  %3d = %4.1f %% (%.1f-%.1f)  %5.1f %%  %s | %s | %s | %3.0f %3.0f | %d' % (
            f, len(g), len(ok), len(bad), 100 * len(bad) / len(g), 100 * lo, 100 * hi, 100 - 100 * len(ok) / len(g), q(fine, 'w42'), q(ok, 'w42'), q(fine, 'w33'), np.median([r['balls'] for r in fine]),
            np.quantile([r['balls'] for r in fine], .9), len(g) - len(fine)))
    lo, hi = wilson(*tot)
    lines.append('all       %4d        %3d = %.2f %% (%.2f-%.2f)' % (tot[1], tot[0], 100 * tot[0] / tot[1], 100 * lo, 100 * hi))
    return '\n'.join(lines)


if __name__ == '__main__':
    out, n, first = sys.argv[1], int(sys.argv[2]), int(sys.argv[3])
    names = FAULTS if sys.argv[4] == 'all' else sys.argv[4].split(',')
    low_priority()
    many(out, range(first, first + n), names, int(sys.argv[5]) if len(sys.argv) > 5 else 4)
    print(report([json.loads(x) for x in open(out)]))
