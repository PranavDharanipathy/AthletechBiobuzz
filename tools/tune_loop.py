#!/usr/bin/env python3
"""The tune loop: one Shooter Hyper Tuner (SHT) session + a video of it -> reviewed changes in the code. Repeat as often as wanted.

  python -I tools/tune_loop.py start NAME VIDEO [VIDEO ...] [--sht S] [--run R] [--temporal T] [--no-pull]
      pulls the robot (robot logs, temporal logs, SHT sessions), pairs the newest SHT session with its robot-log run and
      temporal log, makes one shot_video review per video (NAME, or NAME-a, NAME-b, ... for several POVs), syncs it
      (audio), links the temporal log, lists the balls and draws an overview sheet
  (mark every ball with shot_video.py shot / mark; add video pose checks with `checkpoint`)
  python -I tools/tune_loop.py checkpoint NAME VIDEO_S X Y [--heading DEG] [--review R] [--conf C] [--note TEXT]
      where the video shows the robot (tiles counted), against the log's pose at that moment
  python -I tools/tune_loop.py analyze NAME
      every link, into tuning-data/tune-loop/NAME/PLAN.md + plan.json:
        table    flywheel table from the marked balls (shot_video fit, every review, older loops' too)
        flywheel the SHT's kept flywheel gains, minus any keep the video shows was judged on spoiled bursts
        turret   the same for the turret gains, plus left/right misses against turret error
        physics  the flywheel model from the logs (flywheel_fit)
        pods     Pinpoint pod offsets from every turn in place (logged velocity against heading)
        pose     video checkpoints against the logged pose
  python -I tools/tune_loop.py apply NAME [--only table,flywheel,turret] [--pods]
      writes the ready items: ShooterConstants (table), FlywheelConstants, TunedConstants + tuning-data/tune-loop/accepted.csv
      (turret; the build keeps them), and with --pods only, DrivetrainConstants' pod offsets. Logs tuning-data/tune-loop/CHANGES.md.
  python -I tools/tune_loop.py status [NAME]

Steps: docs/TUNE_LOOP.md.
"""
import argparse
import csv
import datetime
import json
import math
import os
import re
import subprocess
import sys

import numpy as np

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
sys.dont_write_bytecode = True
import robot_log  # noqa: E402

ROOT = os.path.dirname(HERE)
DATA = os.path.join(ROOT, 'tuning-data')
LOOPS = os.path.join(DATA, 'tune-loop')
import logdirs  # noqa: E402
SHT_LOCAL = logdirs.SHT
SHT_REMOTE = '/sdcard/FIRST/data/ShooterHyperTuning'
REVIEWS = os.path.join(DATA, 'video-reviews')
TEMPORAL = os.path.join(ROOT, 'temporal-logs')
CONSTANTS = os.path.join(ROOT, 'TeamCode', 'src', 'main', 'java', 'org', 'firstinspires', 'ftc', 'teamcode', 'Constants')
FLYWHEEL = os.path.join(CONSTANTS, 'FlywheelConstants.java')
TUNED = os.path.join(CONSTANTS, 'TunedConstants.java')
DRIVE = os.path.join(CONSTANTS, 'DrivetrainConstants.java')
ACCEPTED = os.path.join(LOOPS, 'accepted.csv')
SHT_FORMAT = '3'

#SHT knob -> where it lives. ('coef', i) = FLYWHEEL_PIDVS_COEFFICIENTS' i-th argument (kpFar, kpClose, kiFar, kiClose, kd, ..., maxP is 12)
FLYWHEEL_KNOBS = {
    'kp_far': ('coef', 0),
    'kp_close': ('coef', 1),
    'kd': ('coef', 4),
    'max_p': ('coef', 12),
    'observer_load_gain': ('field', 'FLYWHEEL_OBSERVER_LOAD_GAIN'),
    'accel_per_volt': ('field', 'FLYWHEEL_ACCEL_PER_VOLT'),
    'observer_lag': ('field', 'FLYWHEEL_OBSERVER_LAG'),
    'observer_gain': ('field', 'FLYWHEEL_OBSERVER_GAIN'),
    'burst_lift': ('field', 'FLYWHEEL_BURST_LIFT_SHARE'),
    'burst_feed': ('field', 'FLYWHEEL_BURST_FEED_SHARE'),
}
TURRET_KNOBS = ['turret_kp_close', 'turret_kd_close', 'turret_friction_deadband_degrees', 'turret_pulse_over_breakaway_volts', 'turret_pulse_wait_seconds', 'turret_pulse_zone_degrees', 'turret_kp_far', 'turret_kd_far', 'turret_friction_ramp_degrees_per_second', 'turret_rate_feedforward_scale']
TUNER_NAMES = ['flywheel stability', 'flywheel shots', 'turret hold', 'turret track']
SPOILED = re.compile(r'jam|hit|rattl|spoil|defend|double|stuck|bump|pushed', re.I)
MIN_BURSTS = 8
VETO_SHARE = 0.25
POD_MIN_TURN_DEG = 720
POD_MIN_CHANGE = 0.3
POD_MAX_CHANGE = 2.0



def kp_scale():
    """TurretConstants.TURRET_KP_SCALE (1 if absent): TurretConstants' kp = scale x TunedConstants'"""
    src = open(os.path.join(ROOT, 'TeamCode', 'src', 'main', 'java', 'org', 'firstinspires', 'ftc', 'teamcode', 'Constants', 'TurretConstants.java'), encoding='utf-8').read()
    m = re.search(r'TURRET_KP_SCALE\s*=\s*([0-9.]+)', src)
    return float(m.group(1)) if m and float(m.group(1)) > 0 else 1.0

def tool(script, *args, capture=False):
    cmd = [sys.executable, '-I', os.path.join(HERE, script)] + [str(a) for a in args]
    print('$', ' '.join(cmd[2:]))
    if capture:
        out = subprocess.run(cmd, capture_output=True, text=True, cwd=ROOT)
        return out.returncode, out.stdout + out.stderr
    return subprocess.run(cmd, cwd=ROOT).returncode, ''


def stamp(name):
    m = re.match(r'(\d{8}-\d{6})', os.path.basename(name))
    return datetime.datetime.strptime(m.group(1), '%Y%m%d-%H%M%S') if m else None


def loop_dir(name):
    return os.path.join(LOOPS, name)


def load_loop(name):
    path = os.path.join(loop_dir(name), 'loop.json')
    if not os.path.isfile(path):
        sys.exit('no tune loop %r: run start first' % name)
    with open(path, encoding='utf-8') as f:
        return json.load(f)


def save_loop(loop):
    os.makedirs(loop_dir(loop['name']), exist_ok=True)
    with open(os.path.join(loop_dir(loop['name']), 'loop.json'), 'w', encoding='utf-8') as f:
        json.dump(loop, f, indent=1)


def pull_sht():
    adb = robot_log.adb()
    out = subprocess.run([adb, 'shell', 'ls', SHT_REMOTE], capture_output=True, text=True)
    if out.returncode != 0:
        print('adb: no SHT sessions pulled (%s)' % out.stderr.strip())
        return
    os.makedirs(SHT_LOCAL, exist_ok=True)
    for name in out.stdout.split():
        local = os.path.join(SHT_LOCAL, name, 'loop.csv')
        remote = subprocess.run([adb, 'shell', 'stat', '-c', '%s', SHT_REMOTE + '/' + name + '/loop.csv'], capture_output=True, text=True).stdout.strip()
        if os.path.isfile(local) and remote.isdigit() and int(remote) == os.path.getsize(local) and os.path.isfile(os.path.join(SHT_LOCAL, name, 'findings.md')):
            continue
        subprocess.run([adb, 'pull', SHT_REMOTE + '/' + name, SHT_LOCAL], capture_output=True)
        print('pulled SHT', name)


def sht_sessions():
    if not os.path.isdir(SHT_LOCAL):
        return []
    out = []
    for d in sorted(os.listdir(SHT_LOCAL)):
        p = os.path.join(SHT_LOCAL, d)
        if os.path.isfile(os.path.join(p, 'loop.csv')) and os.path.isfile(os.path.join(p, 'gains.csv')):
            out.append(d)
    return out


def sht_format(session):
    p = os.path.join(SHT_LOCAL, session, 'format.txt')
    return open(p, encoding='utf-8').read().strip() if os.path.isfile(p) else ''


def pick_run(session):
    t = stamp(session)
    best = None
    for r in sorted(os.listdir(robot_log.LOCAL)) if os.path.isdir(robot_log.LOCAL) else []:
        s = stamp(r)
        if s is None:
            continue
        d = abs((s - t).total_seconds())
        if d <= 20 and (best is None or d < best[0]):
            best = (d, r)
    return best[1] if best else None


def pick_temporal(run):
    t = stamp(run)
    best = None
    for d in sorted(os.listdir(TEMPORAL)) if os.path.isdir(TEMPORAL) else []:
        s = stamp(d)
        if s is None or not os.path.isfile(os.path.join(TEMPORAL, d, 'events.bin')):
            continue
        lead = (t - s).total_seconds()
        if -5 <= lead <= 900 and (best is None or lead < best[0]):
            best = (lead, d)
    return best[1] if best else None


def cmd_start(a):
    if not a.no_pull:
        tool('robot_log.py', 'pull')
        tool('temporal_log.py', 'pull')
        pull_sht()
    sessions = sht_sessions()
    session = a.sht or (sessions[-1] if sessions else None)
    if session is None:
        sys.exit('no SHT session in %s: pull it (robot on adb) or give --sht' % SHT_LOCAL)
    if session not in sessions:
        hits = [s for s in sessions if a.sht in s]
        if not hits:
            sys.exit('no SHT session like %r' % a.sht)
        session = hits[-1]
    if sht_format(session) != SHT_FORMAT:
        print('warning: SHT %s is format %r, not %s: its gains may be an older layout' % (session, sht_format(session), SHT_FORMAT))
    run = a.run or pick_run(session)
    if run is None:
        sys.exit('no robot-log run within 20 s of SHT %s: give --run' % session)
    run = os.path.basename(robot_log.find(run))
    temporal = a.temporal or pick_temporal(run)
    print('SHT session %s, robot-log run %s, temporal log %s' % (session, run, temporal or 'none'))

    reviews = []
    for k, video in enumerate(a.videos):
        review = a.name if len(a.videos) == 1 else '%s-%s' % (a.name, chr(ord('a') + k))
        if not os.path.isfile(os.path.join(REVIEWS, review, 'review.json')):
            code, _ = tool('shot_video.py', 'new', review, video, run)
            if code:
                sys.exit('shot_video new failed for ' + video)
        tool('shot_video.py', 'audio', review)
        tool('shot_video.py', 'sync', review, '--run', run, '--audio')
        if temporal:
            tool('shot_video.py', 'link', review, '--run', run, temporal)
        tool('shot_video.py', 'balls', review)
        with open(os.path.join(REVIEWS, review, 'review.json'), encoding='utf-8') as f:
            duration = json.load(f)['video']['duration']
        tool('shot_video.py', 'sheet', review, '--from', 0, '--to', '%.1f' % duration, '--fps', '%.3f' % min(0.5, 36 / max(duration, 1)), '--cols', 6)
        reviews.append(review)

    loop = {'name': a.name, 'made': datetime.datetime.now().isoformat(timespec='seconds'), 'sht': session, 'run': run, 'temporal': temporal, 'reviews': reviews, 'videos': a.videos, 'checkpoints': [], 'status': 'marking'}
    save_loop(loop)
    print('\nTune loop %s started. Next (docs/TUNE_LOOP.md):' % a.name)
    print('  1. check each sync: the `shot` strip of a few balls must show the ball leaving 0..+100 ms after its time')
    print('  2. mark every ball: shot_video.py shot / mark (spoiled bursts: say jam / hit / rattled in the note)')
    print('  3. a few pose checks: tune_loop.py checkpoint %s VIDEO_S X Y' % a.name)
    print('  4. tune_loop.py analyze %s, then apply' % a.name)


def cmd_checkpoint(a):
    loop = load_loop(a.name)
    loop['checkpoints'].append({'video_t': a.t, 'x': a.x, 'y': a.y, 'heading': a.heading, 'review': a.review or loop['reviews'][0], 'conf': a.conf, 'note': a.note or ''})
    save_loop(loop)
    print('checkpoint %d saved' % len(loop['checkpoints']))


def read_csv(path):
    with logdirs.open_text(path) as f:
        rows = list(csv.reader(f))
    if not rows:
        return [], {}
    head = [h.strip() for h in rows[0]]
    cols = {h: [] for h in head}
    for r in rows[1:]:
        if len(r) != len(head):
            continue
        for h, v in zip(head, r):
            try:
                cols[h].append(float(v))
            except ValueError:
                cols[h].append(float('nan'))
    return head, {h: np.array(v) for h, v in cols.items()}


def review_shots(review):
    path = os.path.join(REVIEWS, review, 'shots.csv')
    if not os.path.isfile(path):
        return []
    with open(path, newline='', encoding='utf-8') as f:
        return list(csv.DictReader(f))


def review_offset(review, run):
    with open(os.path.join(REVIEWS, review, 'review.json'), encoding='utf-8') as f:
        r = json.load(f)
    for x in r['runs']:
        if x['name'] == run and x.get('offset') is not None:
            return x['offset']
    return None


def sht_to_log(session, run):
    _, s = read_csv(os.path.join(SHT_LOCAL, session, 'loop.csv'))
    r = robot_log.Run(robot_log.find(run))
    lt, lv = np.array(r.col('time.t')), np.array(r.col('flywheel.velocity'))
    st, sv = s['t'], s['fw_vel']
    ok = np.isfinite(st) & np.isfinite(sv)
    st, sv = st[ok], sv[ok]
    ok = np.isfinite(lt) & np.isfinite(lv)
    lt, lv = lt[ok], lv[ok]
    if len(st) < 100 or len(lt) < 100:
        return None, 0
    dt = 0.01
    grid = np.arange(st[0], st[-1], dt)
    k = int(0.5 / dt)

    def hp(x):
        return x - np.convolve(x, np.ones(k) / k, mode='same')

    a = hp(np.interp(grid, st, sv))
    guess = lt[0] - st[0]
    best = (-2, None)
    for lag in np.arange(guess - 3, guess + 3, dt):
        inside = (grid + lag >= lt[0]) & (grid + lag <= lt[-1])
        if inside.sum() < 1000:
            continue
        b = hp(np.interp(grid + lag, lt, lv))
        c = np.corrcoef(a[inside], b[inside])[0, 1]
        if c > best[0]:
            best = (c, lag)
    if best[1] is None or best[0] < 0.5:
        return None, best[0]
    return float(best[1]), float(best[0])


def last_row(path):
    head, cols = read_csv(path)
    return {h: cols[h][-1] for h in head if len(cols[h])}, {h: cols[h][0] for h in head if len(cols[h])}


def java_field(src, name):
    """(text after `name =` up to the ; or , that ends it, its span) or None"""
    m = re.search(r'\b' + name + r'\s*=\s*([^;,]+)', src)
    return (m.group(1).strip(), m.span(1)) if m else None


def number(text):
    try:
        return float(text)
    except ValueError:
        return None


def constant_value(name):
    """A FlywheelConstants number, followed into TunedConstants when it points there. None if the code has no such constant."""
    f = java_field(open(FLYWHEEL, encoding='utf-8').read(), name)
    text = f[0] if f else 'TunedConstants.' + name
    if text.startswith('TunedConstants.'):
        f = java_field(open(TUNED, encoding='utf-8').read(), text.split('.', 1)[1])
        text = f[0] if f else ''
    return number(text)


def coefficient_spans(src):
    """[(text, start, end)] of FLYWHEEL_PIDVS_COEFFICIENTS' arguments, in order (numbers or names)"""
    m = re.search(r'FLYWHEEL_PIDVS_COEFFICIENTS\s*=\s*new FlywheelPIDVSCoefficients\((.*?)\);', src, re.S)
    out = []
    for a in re.finditer(r'[^,\s][^,]*', re.sub(r'//[^\n]*', lambda c: ' ' * len(c.group(0)), m.group(1))):
        text = a.group(0).rstrip()
        out.append((text, m.start(1) + a.start(), m.start(1) + a.start() + len(text)))
    return out


def coefficient(index):
    text = coefficient_spans(open(FLYWHEEL, encoding='utf-8').read())[index][0]
    if not text.startswith('TunedConstants.'):
        return number(text)
    f = java_field(open(TUNED, encoding='utf-8').read(), text.split('.', 1)[1])
    return number(f[0]) if f else None


def flywheel_code():
    out = {}
    for knob, (kind, where) in FLYWHEEL_KNOBS.items():
        v = coefficient(where) if kind == 'coef' else constant_value(where)
        out[knob] = float('nan') if v is None else v
    return out


def turret_code():
    src = open(TUNED, encoding='utf-8').read()
    out = {}
    for knob in TURRET_KNOBS:
        f = re.search(r'\b' + knob.upper() + r'\s*=\s*(-?[\d.eE-]+)', src)
        out[knob] = float(f.group(1)) if f else float('nan')
    return out


def fmt(v):
    if v == round(v) and abs(v) < 1e9:
        return '%d' % round(v)
    s = '%.6g' % v
    if 'e' in s:
        return s
    return s.rstrip('0').rstrip('.') if '.' in s else s


def pods_fit(run_name):
    r = robot_log.Run(robot_log.find(run_name))
    need = ['time.t', 'pose.vx', 'pose.vy', 'pose.omega', 'pose.heading']
    if not all(r.has(c) for c in need):
        return None
    t = np.array(r.col('time.t'))
    vx, vy = np.array(r.col('pose.vx')), np.array(r.col('pose.vy'))
    w = np.radians(np.array(r.col('pose.omega')))
    th = np.radians(np.array(r.col('pose.heading')))
    if r.has('drive.cmd_forward'):
        fwd, strafe = np.array(r.col('drive.cmd_forward')), np.array(r.col('drive.cmd_strafe'))
    else:
        fwd, strafe = np.array(r.col('gamepad1.left_y')), np.array(r.col('gamepad1.left_x'))
    ok = np.isfinite(t) & np.isfinite(vx) & np.isfinite(vy) & np.isfinite(w) & np.isfinite(th)
    ok &= (np.abs(w) >= math.radians(60)) & (np.abs(fwd) <= 0.05) & (np.abs(strafe) <= 0.05) & (np.hypot(vx, vy) < 40)
    for et, src, what, _ in r.events():
        if 'relocaliz' in what:
            ok &= np.abs(t - et) > 0.5
    idx = np.nonzero(ok)[0]
    if len(idx) < 30:
        return {'samples': int(len(idx)), 'turned_deg': 0.0}
    dt = np.diff(t, prepend=t[0])
    turned = float(np.degrees(np.sum(np.abs(w[idx] * np.clip(dt[idx], 0, 0.1)))))
    seg = np.cumsum(np.concatenate([[1], (np.diff(idx) > 1).astype(int)]))
    c, s = np.cos(th[idx]), np.sin(th[idx])
    W = w[idx]
    A = np.vstack([np.column_stack([W * c, -W * s]), np.column_stack([W * s, W * c])])
    y = np.concatenate([vx[idx], vy[idx]])
    sg = np.concatenate([seg, seg])
    keep = np.ones(len(y), bool)
    for _ in range(3):
        e = np.linalg.lstsq(A[keep], y[keep], rcond=None)[0]
        res = y - A @ e
        mad = np.median(np.abs(res[keep] - np.median(res[keep]))) + 1e-9
        keep = np.abs(res) < 4 * 1.4826 * mad
    rng = np.random.default_rng(1)
    segs = np.unique(seg)
    boots = []
    for _ in range(200):
        pick = rng.choice(segs, len(segs))
        rows = np.concatenate([np.nonzero((sg == g) & keep)[0] for g in pick])
        if len(rows) > 10:
            boots.append(np.linalg.lstsq(A[rows], y[rows], rcond=None)[0])
    se = np.std(boots, axis=0) if boots else np.array([np.nan, np.nan])
    return {'samples': int(len(idx)), 'segments': int(len(segs)), 'turned_deg': turned, 'forward_err': float(e[0]), 'left_err': float(e[1]), 'forward_se': float(se[0]), 'left_se': float(se[1]), 'resid_in_s': float(np.std(res[keep]))}


def pod_code():
    src = open(DRIVE, encoding='utf-8').read()
    x = float(re.search(r'xPodOffset\.set\((-?[\d.]+)\)', src).group(1))
    y = float(re.search(r'yPodOffset\.set\((-?[\d.]+)\)', src).group(1))
    return x, y


def cmd_analyze(a):
    loop = load_loop(a.name)
    out = loop_dir(a.name)
    session, run = loop['sht'], loop['run']
    plan = {'loop': a.name, 'sht': session, 'run': run, 'items': [], 'notes': []}
    md = ['# Tune loop %s' % a.name, '', 'SHT session `%s`, robot-log run `%s`, reviews %s. Analyzed %s.' % (session, run, ', '.join('`%s`' % r for r in loop['reviews']), datetime.datetime.now().isoformat(timespec='minutes')), '']

    shots = []
    for review in loop['reviews']:
        for s in review_shots(review):
            s['review'] = review
            shots.append(s)
    marked = [s for s in shots if s['outcome'] not in ('', 'unknown')]
    counts = {}
    for s in marked:
        counts[s['outcome']] = counts.get(s['outcome'], 0) + 1
    md += ['## Balls', '', '%d balls logged, %d marked: %s.' % (len(shots), len(marked), ', '.join('%s %d' % kv for kv in sorted(counts.items())) or 'none'), '']
    unmarked = len(shots) - len(marked) - sum(1 for s in shots if s['outcome'] == 'unknown')
    if unmarked:
        md += ['**%d balls are not marked yet.** Mark them before applying.' % unmarked, '']
        plan['notes'].append('%d balls unmarked' % unmarked)

    #table
    code, text = tool('shot_video.py', 'fit', capture=True) if loop['reviews'] else (1, 'no reviews')
    open(os.path.join(out, 'table-fit.txt'), 'w', encoding='utf-8').write(text)
    moved = re.search(r'proposed FLYWHEEL_VELOCITIES: .*', text)
    table_ready = code == 0 and bool(moved) and 'no change:' not in text and not unmarked
    plan['items'].append({'kind': 'table', 'key': 'FLYWHEEL_VELOCITIES', 'ready': table_ready, 'why': moved.group(0).strip() if moved else 'see table-fit.txt'})
    md += ['## Flywheel table', '', '`shot_video.py fit` over every review, this loop\'s and older ones (`table-fit.txt`): %s' % ('**will move** ' + (moved.group(0).strip() if moved else '') if table_ready else 'no change.'), '']

    #SHT keeps against the video
    lag, corr = sht_to_log(session, run)
    events_head, ev = read_csv(os.path.join(SHT_LOCAL, session, 'events.csv'))
    final, first = last_row(os.path.join(SHT_LOCAL, session, 'gains.csv'))
    bursts = 0
    bp = os.path.join(SHT_LOCAL, session, 'bursts.csv')
    fp = os.path.join(SHT_LOCAL, session, 'findings.md')
    if os.path.isfile(bp):
        bursts = max(0, sum(1 for _ in open(bp, encoding='utf-8')) - 1)
    elif os.path.isfile(fp):
        m = re.search(r'(\d+) bursts scored', open(fp, encoding='utf-8').read())
        bursts = int(m.group(1)) if m else 0
    head, _ = read_csv(os.path.join(SHT_LOCAL, session, 'gains.csv'))
    knob_names = head[1:]
    md += ['## SHT keeps', '', 'SHT time -> log time: %s (flywheel speed cross-correlation %.2f). %d bursts.' % ('%+.3f s' % lag if lag is not None else 'not found', corr, bursts), '']
    vetoed = {}
    rows = ['| t | tuner | knob | from -> to | balls in the trial | spoiled | verdict |', '|---|---|---|---|---|---|---|']
    run_shots = [s for s in shots if s['run'] == run]
    if events_head:
        last_t = {}
        for i in range(len(ev['t'])):
            t, tuner, knob = ev['t'][i], int(ev['tuner'][i]), int(ev['knob'][i])
            kept = ev['baseline_kept'][i] > 0
            start = last_t.get(tuner, 0.0)
            last_t[tuner] = t
            if not kept:
                continue
            name = knob_names[knob] if knob < len(knob_names) else str(knob)
            inside, spoiled = [], []
            if lag is not None:
                for s in run_shots:
                    lt = float(s['log_t']) - lag
                    if start <= lt <= t and s['outcome'] not in ('', 'unknown'):
                        inside.append(s)
                        if s['outcome'] in ('blocked', 'none') or SPOILED.search(s.get('note', '')):
                            spoiled.append(s)
            veto = bool(spoiled) and len(spoiled) >= VETO_SHARE * len(inside)
            if veto:
                vetoed[name] = 'kept at %.0f s on %d balls, %d spoiled in the video (%s)' % (t, len(inside), len(spoiled), ', '.join(s['ball'] for s in spoiled))
            rows.append('| %.0f | %s | %s | %s -> %s | %d | %d | %s |' % (t, TUNER_NAMES[tuner] if tuner < 4 else tuner, name, fmt(ev['from'][i]), fmt(ev['to'][i]), len(inside), len(spoiled), 'VETOED' if veto else 'ok'))
    md += rows + ['']
    if lag is None:
        md += ['No SHT-to-log alignment, so no keep could be checked against the video: SHT gains are **not ready**.', '']
    if bursts < MIN_BURSTS:
        md += ['Only %d bursts (< %d): SHT gains are **not ready**, play longer.' % (bursts, MIN_BURSTS), '']

    fly, tur = flywheel_code(), turret_code()
    md += ['## Gains', '', '| knob | code | SHT start | SHT end | proposed | why |', '|---|---|---|---|---|---|']
    gains_ok = lag is not None and bursts >= MIN_BURSTS and not unmarked and bool(loop['reviews'])
    for knob in list(FLYWHEEL_KNOBS) + TURRET_KNOBS:
        if knob not in final:
            continue
        now = fly[knob] if knob in fly else tur[knob]
        end = final[knob]
        if knob in vetoed:
            why, to = 'vetoed: ' + vetoed[knob], now
        elif abs(end - now) <= 1e-12 * max(1, abs(now)):
            why, to = 'same', now
        else:
            why, to = 'SHT kept it', end
        ready = gains_ok and to != now
        plan['items'].append({'kind': 'flywheel' if knob in fly else 'turret', 'key': knob, 'from': now, 'to': to, 'ready': ready, 'why': why})
        md.append('| %s | %s | %s | %s | %s | %s |' % (knob, fmt(now), fmt(first.get(knob, float('nan'))), fmt(end), '**%s**' % fmt(to) if to != now else fmt(to), why))
    code_now = dict(fly, **tur)
    differs = [k for k in code_now if k in first and abs(first[k] - code_now[k]) > 1e-9 * max(1, abs(code_now[k]))]
    md += ['', 'The SHT session started from %s. After `apply` the next SHT starts from the code (`TunedConstants.TUNE_LOOP_SHT`).' % ('the code' if not differs else 'an older session, not the code (%s differed)' % ', '.join(differs)), '']

    #turret aim
    lr = [s for s in marked if s['outcome'] in ('left', 'right')]
    good = [s for s in marked if s['outcome'] == 'score']

    def med(rows, key):
        v = [abs(float(s[key])) for s in rows if s.get(key) not in (None, '', 'nan', 'NaN')]
        return np.median(v) if v else float('nan')

    md += ['## Turret aim', '', '%d left, %d right misses. |turret error| at contact: misses %.1f deg, scores %.1f deg.' % (sum(1 for s in lr if s['outcome'] == 'left'), sum(1 for s in lr if s['outcome'] == 'right'), med(lr, 'turret_error'), med(good, 'turret_error'))]
    if lr and med(lr, 'turret_error') < 2 and len(lr) >= 3:
        side = max(('left', 'right'), key=lambda o: sum(1 for s in lr if s['outcome'] == o))
        md.append('Aim misses with the turret on target, mostly %s: the aim point is off (heading, pods, goal position), not the turret gains. Check the pods below and the pose checkpoints.' % side)
    md.append('')

    #flywheel physics
    code, text = tool('flywheel_fit.py', 'fit', run, '--no-save', capture=True)
    open(os.path.join(out, 'flywheel-fit.txt'), 'w', encoding='utf-8').write(text)
    md += ['## Flywheel model', '', '`flywheel_fit.py fit %s --no-save` -> `flywheel-fit.txt`. The wheel model comes from the Flywheel Autotuner (`flywheel_agent.py apply`): `flywheel_fit.py compare` shows where it is wrong; never edit it by hand.' % run, '']

    #pods
    p = pods_fit(run)
    xo, yo = pod_code()
    md += ['## Pinpoint pods', '']
    if not p or p['turned_deg'] < POD_MIN_TURN_DEG:
        md += ['Not enough turning in place (%.0f deg, need %d): spin in place a few turns each way during the next SHT.' % (p['turned_deg'] if p else 0, POD_MIN_TURN_DEG), '']
    else:
        nx, ny = xo - p['forward_err'], yo + p['left_err']
        enough = p['segments'] >= 3
        dx_ok = enough and abs(p['forward_err']) >= POD_MIN_CHANGE and abs(p['forward_err']) > 3 * p['forward_se']
        dy_ok = enough and abs(p['left_err']) >= POD_MIN_CHANGE and abs(p['left_err']) > 3 * p['left_se']
        too_big = abs(p['forward_err']) > POD_MAX_CHANGE or abs(p['left_err']) > POD_MAX_CHANGE
        md += ['%d samples in %d turns in place, %.0f deg turned. While turning, the logged center slides %.2f +- %.2f in forward and %.2f +- %.2f in left per radian (residual %.1f in/s).' % (p['samples'], p['segments'], p['turned_deg'], p['forward_err'], p['forward_se'], p['left_err'], p['left_se'], p['resid_in_s']), '']
        if too_big:
            md += ['**Over %.0f in: not a small offset error.** Check the pod directions and the CAD offsets first (DEV_NOTES), not ready.' % POD_MAX_CHANGE, '']
        md += ['| | code | fit | change |', '|---|---|---|---|', '| xPodOffset (forward pod, left +) | %s | %.2f | %s |' % (fmt(xo), nx, 'yes' if dx_ok and not too_big else 'no'), '| yPodOffset (strafe pod, forward +) | %s | %.2f | %s |' % (fmt(yo), ny, 'yes' if dy_ok and not too_big else 'no'), '']
        md += ['A robot that really turns about another point looks the same in the log. The video decides: in a turn in place it must stay put on its tiles. Pods are written only with `apply --pods`, after asking.', '']
        if (dx_ok or dy_ok) and not too_big:
            plan['items'].append({'kind': 'pods', 'key': 'xPodOffset,yPodOffset', 'from': [xo, yo], 'to': [round(nx if dx_ok else xo, 2), round(ny if dy_ok else yo, 2)], 'ready': True, 'why': 'turns in place: %.2f / %.2f in per rad' % (p['forward_err'], p['left_err'])})
        plan['pods'] = p

    #pose checkpoints
    if loop['checkpoints']:
        r = robot_log.Run(robot_log.find(run))
        t, x, y, h = (np.array(r.col(c)) for c in ('time.t', 'pose.x', 'pose.y', 'pose.heading'))
        md += ['## Pose checks (video vs log)', '', '| video s | video x, y | log x, y | off (in) | heading off | note |', '|---|---|---|---|---|---|']
        for c in loop['checkpoints']:
            off = review_offset(c['review'], run)
            if off is None:
                continue
            lt = c['video_t'] - off
            k = int(np.argmin(np.abs(t - lt)))
            hd = '' if c['heading'] is None else '%+.0f' % (((h[k] - c['heading']) + 180) % 360 - 180)
            md.append('| %.1f | %.0f, %.0f | %.1f, %.1f | %.1f | %s | %s |' % (c['video_t'], c['x'], c['y'], x[k], y[k], math.hypot(x[k] - c['x'], y[k] - c['y']), hd, c['note']))
        md.append('')

    md += ['## Apply', '', 'Ready: ' + (', '.join('%s %s' % (i['kind'], i['key']) for i in plan['items'] if i['ready']) or 'nothing') + '.', '', '`python -I tools/tune_loop.py apply %s` (`--pods` for the pod offsets, after asking).' % a.name, '']
    open(os.path.join(out, 'PLAN.md'), 'w', encoding='utf-8').write('\n'.join(md))
    with open(os.path.join(out, 'plan.json'), 'w', encoding='utf-8') as f:
        json.dump(plan, f, indent=1)
    loop['status'] = 'analyzed'
    save_loop(loop)
    print('\n'.join(md))


def set_flywheel(src, knob, value):
    """src is FlywheelConstants. A knob that lives in TunedConstants is written there right away."""
    kind, where = FLYWHEEL_KNOBS[knob]
    if kind == 'coef':
        text, start, end = coefficient_spans(src)[where]
    else:
        f = java_field(src, where)
        if f is None:
            sys.exit('FlywheelConstants has no %s: %s not written' % (where, knob))
        text, (start, end) = f
    if text.startswith('TunedConstants.'):
        tuned = open(TUNED, encoding='utf-8').read()
        open(TUNED, 'w', encoding='utf-8', newline='\n').write(set_tuned(tuned, text.split('.', 1)[1], value))
        return src
    return src[:start] + fmt(value) + src[end:]


def set_tuned(src, key, value, string=False):
    v = '"%s"' % value if string else fmt(value)
    return re.sub(r'(public static \w+ ' + key + r' = )([^;]*)(;)', lambda m: m.group(1) + v + m.group(3), src, count=1)


def cmd_apply(a):
    loop = load_loop(a.name)
    path = os.path.join(loop_dir(a.name), 'plan.json')
    if not os.path.isfile(path):
        sys.exit('run analyze first')
    with open(path, encoding='utf-8') as f:
        plan = json.load(f)
    only = set(a.only.split(',')) if a.only else {'table', 'flywheel', 'turret'}
    if a.pods:
        only.add('pods')
    done = []

    items = [i for i in plan['items'] if i['ready'] and i['kind'] in only]
    if any(i['kind'] == 'table' for i in items):
        code, text = tool('shot_video.py', 'fit', '--apply', capture=True)
        print(text)
        m = re.search(r'proposed FLYWHEEL_VELOCITIES: .*', text)
        if code == 0 and m:
            done.append(m.group(0).strip())

    fly = [i for i in items if i['kind'] == 'flywheel']
    if fly:
        src = open(FLYWHEEL, encoding='utf-8').read()
        for i in fly:
            src = set_flywheel(src, i['key'], i['to'])
            done.append('%s %s -> %s' % (i['key'], fmt(i['from']), fmt(i['to'])))
        open(FLYWHEEL, 'w', encoding='utf-8', newline='\n').write(src)

    tuned = open(TUNED, encoding='utf-8').read()
    scale = kp_scale()
    for i in (i for i in items if i['kind'] == 'turret'):
        #the SHT tuned kp as TurretConstants runs them (x TURRET_KP_SCALE): TunedConstants holds them unscaled, or they compound
        to = i['to'] / scale if i['key'].upper() in ('TURRET_KP_FAR', 'TURRET_KP_CLOSE') else i['to']
        tuned = set_tuned(tuned, i['key'].upper(), to)
        done.append('%s %s -> %s' % (i['key'].upper(), fmt(i['from']), fmt(i['to'])))
    tuned = set_tuned(tuned, 'TUNE_LOOP_SHT', plan['sht'], string=True)
    open(TUNED, 'w', encoding='utf-8', newline='\n').write(tuned)
    now = turret_code()
    os.makedirs(LOOPS, exist_ok=True)
    with open(ACCEPTED, 'w', encoding='utf-8', newline='\n') as f:
        f.write('loop,%s\nsht_session,%s\n' % (a.name, plan['sht']))
        for k in TURRET_KNOBS:
            f.write('%s,%s\n' % (k.upper(), fmt(now[k])))

    pods = [i for i in items if i['kind'] == 'pods']
    if pods:
        src = open(DRIVE, encoding='utf-8').read()
        x, y = pods[0]['to']
        src = re.sub(r'(xPodOffset\.set\()(-?[\d.]+)(\))', lambda m: m.group(1) + fmt(x) + m.group(3), src, count=1)
        src = re.sub(r'(yPodOffset\.set\()(-?[\d.]+)(\))', lambda m: m.group(1) + fmt(y) + m.group(3), src, count=1)
        open(DRIVE, 'w', encoding='utf-8', newline='\n').write(src)
        done.append('pods xPodOffset %s -> %s, yPodOffset %s -> %s' % (fmt(pods[0]['from'][0]), fmt(x), fmt(pods[0]['from'][1]), fmt(y)))

    line = '- %s, tune loop %s (SHT %s, reviews %s): %s' % (datetime.date.today().isoformat(), a.name, plan['sht'], ', '.join(loop['reviews']), '; '.join(done) if done else 'no changes; the SHT now starts from the code')
    with open(os.path.join(LOOPS, 'CHANGES.md'), 'a', encoding='utf-8') as f:
        f.write(line + '\n')
    loop['status'] = 'applied'
    loop['applied'] = done
    save_loop(loop)
    print(line)
    print('Build and test on the robot. Next round: another SHT session + video, tune_loop.py start NAME2 ...')


def cmd_status(a):
    names = [a.name] if a.name else (sorted(d for d in os.listdir(LOOPS) if os.path.isfile(os.path.join(LOOPS, d, 'loop.json'))) if os.path.isdir(LOOPS) else [])
    for n in names:
        loop = load_loop(n)
        shots = [s for r in loop['reviews'] for s in review_shots(r)]
        print('%s: %s, SHT %s, run %s, %d/%d balls marked, %d checkpoints' % (n, loop['status'], loop['sht'], loop['run'], sum(1 for s in shots if s['outcome']), len(shots), len(loop['checkpoints'])))


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = p.add_subparsers(dest='cmd', required=True)
    s = sub.add_parser('start')
    s.add_argument('name')
    s.add_argument('videos', nargs='+')
    s.add_argument('--sht')
    s.add_argument('--run')
    s.add_argument('--temporal')
    s.add_argument('--no-pull', action='store_true')
    s.set_defaults(f=cmd_start)
    s = sub.add_parser('checkpoint')
    s.add_argument('name')
    s.add_argument('t', type=float)
    s.add_argument('x', type=float)
    s.add_argument('y', type=float)
    s.add_argument('--heading', type=float)
    s.add_argument('--review')
    s.add_argument('--conf', type=float, default=1)
    s.add_argument('--note')
    s.set_defaults(f=cmd_checkpoint)
    s = sub.add_parser('analyze')
    s.add_argument('name')
    s.set_defaults(f=cmd_analyze)
    s = sub.add_parser('apply')
    s.add_argument('name')
    s.add_argument('--only', help='table,flywheel,turret (default all three)')
    s.add_argument('--pods', action='store_true', help='also write the pod offsets (hardware: ask first)')
    s.set_defaults(f=cmd_apply)
    s = sub.add_parser('status')
    s.add_argument('name', nargs='?')
    s.set_defaults(f=cmd_status)
    a = p.parse_args()
    a.f(a)


if __name__ == '__main__':
    main()
