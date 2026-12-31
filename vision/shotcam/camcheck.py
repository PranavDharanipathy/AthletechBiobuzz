"""The first minutes with the real webcam: python -m shotcam.cam --check. It measures by itself what no file can show and says it plainly.
Put the laptop on something firm, the HIVE (or any lit room) in the picture, and walk through the picture once: automatic framing shows itself then."""
import argparse
import json
import time

import cv2
import numpy as np

from . import cam as C
from . import camctl

GOOD, WATCH, BAD = 'GOOD ', 'WATCH', 'BAD  '


def decode(jpeg, scale=2):
    return cv2.imdecode(np.frombuffer(jpeg, 'u1'), {2: cv2.IMREAD_REDUCED_GRAYSCALE_2, 4: cv2.IMREAD_REDUCED_GRAYSCALE_4}[scale])


def framing(a, b):
    """how the still part of picture b lies against a: scale, shift in px of 1920. None: too little to see"""
    p = cv2.goodFeaturesToTrack(a, 600, 0.01, 12)
    if p is None or len(p) < 20:
        return None
    q, ok, _ = cv2.calcOpticalFlowPyrLK(a, b, p, None, winSize=(31, 31), maxLevel=4)
    ok = ok.ravel() == 1
    if ok.sum() < 20:
        return None
    m, inside = cv2.estimateAffinePartial2D(p[ok], q[ok], method=cv2.RANSAC, ransacReprojThreshold=1.0)
    if m is None or inside.sum() < 20:
        return None
    k, mid = 1920 / a.shape[1], np.array([a.shape[1], a.shape[0], 2]) / 2
    return float(np.hypot(m[0, 0], m[1, 0])), float(np.hypot(*(m @ mid - mid[:2])) * k)


def row_time(short, long, lamp_hz=120):
    """seconds for all rows from the bands a flickering lamp leaves in short exposures (luma pictures); long: the same view at 1/128 s, where the bands
    are gone. -> row_s, how much of the pattern is explained (0..1), depth of the bands. 7 to 33 ms are 0.8 to 4 waves over the picture, so nothing may be
    flattened first: that ate a short readout's single wave"""
    base = np.mean([camctl.linear(x) for x in long], 0)
    ok = (base > camctl.linear(30)) & (base < camctl.linear(235))
    use = ok.sum(1) > 0.1 * base.shape[1]
    rows = []
    for s in short:
        q = np.where(ok, camctl.linear(s) / np.maximum(base, 1e-6), np.nan)
        r = np.full(len(q), np.nan)
        r[use] = np.nanmedian(q[use], 1)
        rows.append(np.log(np.maximum(r / np.nanmedian(r), 1e-3)))
    y = (np.arange(base.shape[0]) + 0.5) / base.shape[0]
    if use.sum() < 0.6 * len(use):
        return float('nan'), 0.0, 0.0
    Y, y = np.array(rows)[:, use].T, y[use]
    waves = np.arange(0.6, 4.3, 0.02)

    def fit(w):
        A = np.column_stack([np.ones_like(y), np.sin(2 * np.pi * w * y), np.cos(2 * np.pi * w * y)])
        c = np.linalg.lstsq(A, Y, rcond=None)[0]
        return ((Y - A @ c) ** 2).sum(), float(np.median(np.hypot(c[1], c[2])))

    total, left = ((Y - Y.mean(0)) ** 2).sum(), np.array([fit(w)[0] for w in waves])
    i = int(np.argmin(left))
    if total <= 0 or i in (0, len(waves) - 1):
        return float('nan'), 0.0, 0.0
    return float(waves[i] / lamp_hz), float(1 - left[i] / total), fit(waves[i])[1]


class Run:
    def __init__(self, cam, say=print, seconds=60.0):
        self.cam, self.say, self.seconds, self.out, self.verdicts = cam, say, seconds, {}, []

    def tell(self, how, text):
        self.verdicts.append((how.strip(), text))
        self.say(f'{how} {text}')

    def all(self):
        if self.opens():
            for part in (self.settings, self.stamps, self.steps, self.gains, self.rows, self.effects, self.settled):
                try:
                    part()
                except Exception as x:
                    self.tell(BAD, f'{part.__name__}: the check itself failed: {x!r}')
        bad = [t for h, t in self.verdicts if h == 'BAD']
        self.say('')
        self.say('RESULT: ' + ('ready' if not bad else f'{len(bad)} thing(s) to fix: ' + ' | '.join(bad)))
        self.out['verdicts'] = self.verdicts
        return not bad

    def opens(self):
        i, t = self.cam.info, self.cam.clock.now()
        while (not i['opened'] or self.cam.pic is None) and self.cam.clock.now() - t < 40:
            self.cam.wait(0.2)
        self.out['open'] = {k: v for k, v in i.items() if k not in ('settings',)}
        self.out['open_s'] = self.cam.clock.now() - t
        if not i['opened'] or self.cam.pic is None:
            self.tell(BAD, f"no picture: {i['why']}. {C._cure(i['why'])}")
            return False
        self.say(f"      {i['name']}, opened after {self.out['open_s']:.1f} s")
        if i['codec'] in C.MJPEG:
            self.tell(GOOD, f"1920x1080, the camera's own JPEG through {i['via']}, says {i['fps']:.1f} pictures a second")
        else:
            self.tell(WATCH, f"1920x1080 but raw ({i['pix']}) through {i['via']}: stored as JPEG 95, costs processor time")
        return True

    def settings(self):
        r = self.out['settings'] = self.cam.read_controls()
        for k, v in r.items():
            if v:
                self.say(f"      {k:14} {v['value']:6}{' auto' if v['auto'] else '':5}  {v['min']} .. {v['max']} step {v['step']}")
        self.say('      not there: ' + ', '.join(k for k, v in r.items() if not v))
        if not r['exposure']:
            self.tell(BAD, "exposure can't be set: balls will be long streaks indoors")
        z = r['zoom']
        if z and z['value'] != z['min']:
            self.tell(WATCH, f"zoom stands at {z['value']}")

    def pictures(self, s):
        got, end = [], self.cam.clock.now() + s
        while (now := self.cam.clock.now()) < end:
            f = self.cam.read(min(0.5, end - now + 0.01))
            if f:
                got.append(f)
        return got

    def newest(self, s=0.5, n=1):
        """n pictures from after a change had s to arrive"""
        self.cam.wait(s)
        while self.cam.out:
            self.cam.out.popleft()
        got, end = [], self.cam.clock.now() + 3
        while len(got) < n and self.cam.clock.now() < end:
            f = self.cam.read(0.5)
            if f and not f.copy:
                got.append(f)
        return got

    def stamps(self):
        self.newest(0)
        fs = self.pictures(self.seconds)
        if len(fs) < 60:
            return self.tell(BAD, f'only {len(fs)} pictures in {self.seconds:.0f} s')
        t, arrive, copy = np.array([f.t for f in fs]), np.array([f.t_arrive for f in fs]), np.array([f.copy for f in fs])
        rms, gaps, late = [], 0, []
        for k in range(0, len(t) - 59, 300):
            w = slice(k, k + 300)
            n, a, b, r, _ = C.grid(t[w], 1 / C.FPS)
            gaps += int(n[-1] - n[0] + 1 - len(n))
            rms.append(r)
            late.append(np.std(arrive[w] - t[w]))
        o = self.out['stamps'] = dict(pictures=len(t), seconds=float(t[-1] - t[0]), rate=float((len(t) - 1) / (t[-1] - t[0])), distinct=float((~copy).sum() / (t[-1] - t[0])), copies=int(copy.sum()),
                                      gaps=gaps, device=float(np.mean([f.stamp == 'device' for f in fs])), rms_ms=float(np.median(rms) * 1e3), worst_ms=float(np.max(rms) * 1e3), arrival_ms=float(np.median(late) * 1e3),
                                      kb=float(np.mean([len(f.jpeg) for f in fs]) / 1024), bad=self.cam.info['bad'])
        self.tell(GOOD if o['distinct'] >= 29 else WATCH if o['distinct'] >= 25 else BAD, f"{o['distinct']:.1f} different pictures a second ({o['copies']} copies, {gaps} missing, {o['bad']} broken of {len(t)}), {o['kb']:.0f} kB each")
        if o['device'] > 0.95:
            self.tell(GOOD if o['rms_ms'] <= 3 else WATCH, f"the camera's own times, {o['rms_ms']:.2f} ms off an even beat (worst 10 s: {o['worst_ms']:.2f}); pictures arrive +-{o['arrival_ms']:.1f} ms")
        else:
            self.tell(WATCH, f"only {o['device'] * 100:.0f} % of the pictures carry the camera's own time: arrival is used, {o['rms_ms']:.1f} ms off an even beat")
        self.first, self.last = fs[0], fs[-1]
        zooms = [framing(decode(fs[0].jpeg), decode(f.jpeg)) for f in fs[len(fs) // 12::max(1, len(fs) // 12)]]
        zooms = [z for z in zooms if z]
        if not zooms:
            return self.tell(WATCH, 'zoom: too little to see in the picture')
        o['scale'], o['shift_px'] = max((z[0] for z in zooms), key=lambda z: abs(z - 1)), max(z[1] for z in zooms)
        still = abs(o['scale'] - 1) < 0.004 and o['shift_px'] < 3
        self.tell(GOOD if still else BAD, f"over {self.seconds:.0f} s the picture " + ('stood still' if still else f"changed size by {(o['scale'] - 1) * 100:+.1f} % and moved {o['shift_px']:.0f} px: the laptop was moved, or Windows crops"))

    def steps(self):
        r = self.cam.read_controls()['exposure']
        if not r:
            return
        self.cam.controls(camctl.LOCK)
        lo, hi = max(r['min'], -9), min(r['max'], -4)
        seen, table = {}, []
        for e in range(hi, lo - 1, -1):
            got = self.cam.controls({'exposure': e})['exposure']
            fs = self.newest(0.6, 4)
            if not got['ok'] or not fs:
                table.append((e, None, None))
                continue
            seen[e] = np.mean([C.small(f.jpeg) for f in fs], 0)
            self.cam.wait(1.0)
            table.append((e, camctl.step_ratio(seen[e], seen[e + 1]) if e + 1 in seen else None, self.cam.distinct(1.0)))
        self.out['exposure'] = table
        for e, k, fps in table:
            self.say(f"      exposure {e:3} (1/{2 ** -e:<4}) " + ('refused' if fps is None else f"{fps:4.0f} pictures/s" + (f', light x{1 / k:.2f} of the step above' if k and np.isfinite(k) else '')))
        ks = [k for e, k, _ in table if k and np.isfinite(k) and e <= -5]
        if not ks:
            return self.tell(WATCH, 'exposure steps: nothing to compare (too dark, too bright, or refused)')
        right = [1.6 <= k <= 2.5 for k in ks]
        self.tell(GOOD if all(right) else WATCH if any(right) else BAD, f"one exposure step changes the light {min(ks):.2f} to {max(ks):.2f} times (should be 2)")

    def gains(self):
        g = self.cam.read_controls()['gain']
        if not g or g['max'] <= g['min']:
            return self.tell(WATCH, 'no gain setting: only the exposure can be chosen')
        self.cam.controls({'exposure': -7})
        out = []
        for k in (0, 0.1, 0.25, 0.5, 1):
            v = camctl.snap(g['min'] + k * (g['max'] - g['min']), g)
            self.cam.controls({'gain': v})
            fs = self.newest(0.5, 2)
            if fs:
                out.append((v, camctl.level(C.small(fs[-1].jpeg))[0]))
        self.out['gain'] = out
        rising = len(out) > 2 and out[-1][1] > out[0][1] + 8 and all(b[1] >= a[1] - 4 for a, b in zip(out, out[1:]))
        self.tell(GOOD if rising else WATCH, 'gain ' + ', '.join(f'{v}: {p:.0f}' for v, p in out) + ' (brightness of the light parts)')

    def rows(self):
        r = self.cam.read_controls()
        if not r['exposure']:
            return
        self.cam.controls({'exposure': -7, **({'gain': r['gain']['max']} if r['gain'] else {})})
        long = [decode(f.jpeg, 4) for f in self.newest(0.6, 8)]
        self.cam.controls({'exposure': max(-10, r['exposure']['min'])})
        short = [decode(f.jpeg, 4) for f in self.newest(0.6, 24)]
        if len(long) < 4 or len(short) < 8:
            return self.tell(WATCH, 'row time: too few pictures')
        s, fit, depth = row_time(short, long)
        self.out['rows'] = dict(row_s=s, explained=fit, depth=depth)
        if fit > 0.6 and depth > 0.01:
            self.tell(GOOD, f'the picture is read in {s * 1e3:.1f} ms from top to bottom (lamp bands {depth * 100:.0f} % deep, {fit * 100:.0f} % explained)')
        else:
            self.tell(WATCH, 'row time: this lamp leaves no clear bands. Try again under a plain LED or tube lamp')

    def effects(self):
        before = self.cam.info['effects']
        after = {}
        with self.cam.lock:
            f = getattr(self.cam.ctl, 'effect', None)
            after = {k: f(k) for k in camctl.EFFECTS} if f else {}
        self.out['effects'] = dict(before=before, running=after)
        on = [k for k in camctl.EFFECTS if (after.get(k) if after.get(k) is not None else before.get(k))]
        known = [k for k in camctl.EFFECTS if after.get(k) is not None or before.get(k) is not None]
        if on:
            self.tell(BAD, f"Windows' effects still on: {', '.join(on)}. Switch them off: Windows Settings, Bluetooth & devices, Cameras")
        elif 'framing' in known:
            self.tell(GOOD, f"Windows' effects are off ({', '.join(known)})")
        else:
            self.tell(WATCH, "Windows' effects can't be read" + (f" ({before['error']})" if 'error' in before else '') + ': look at the camera page of the Windows settings')

    def settled(self):
        s = self.cam.settler()
        got = s.run()
        m = self.out['metered'] = got['metered']
        for k in ('exposure', 'gain', 'white_balance', 'powerline', 'priority', 'backlight'):
            v = got.get(k)
            if v and not v['ok']:
                self.tell(WATCH, f'{k}: ' + ('not there' if v['value'] is None else f"asked for {v['want']}, it says {v['value']}{' auto' if v['auto'] else ''}"))
        self.tell(GOOD if m['why'] == 'good' else WATCH, f"light: {m['why']}, exposure {m.get('exposure')}, gain {m.get('gain')}, light parts at {m.get('p95', float('nan')):.0f} of 255")
        p = self.out['proof'] = s.prove()
        self.tell(GOOD if p['drift_ok'] else WATCH, f"locked, the light of a still wall changes {p['drift'] * 100:.1f} % in 10 s (should be under 2)")


def main(argv=None, **kw):
    a = argparse.ArgumentParser(prog='python -m shotcam.cam')
    a.add_argument('--check', action='store_true', help='measure the real webcam')
    a.add_argument('--seconds', type=float, default=60)
    a.add_argument('--name')
    a = a.parse_args(argv)
    if not a.check:
        print('python -m shotcam.cam --check  measures the webcam (about 2 minutes). Nothing was opened.')
        return 0
    try:
        camctl.allowed()
    except camctl.CameraOff as x:
        print(x)
        return 2
    with C.LiveCam(a.name, **kw) as cam:
        r = Run(cam, seconds=a.seconds)
        ok = r.all()
    C.HOME.mkdir(parents=True, exist_ok=True)
    f = C.HOME / f"camcheck-{time.strftime('%Y%m%d-%H%M%S')}.json"
    f.write_text(json.dumps(r.out, indent=1, default=str))
    print('All numbers:', f)
    return 0 if ok else 1
