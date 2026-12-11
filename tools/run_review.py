#!/usr/bin/env python3
"""Run review (Auto Lab): what a match's logs say about aim and autos, run against the run before it when asked.

  python -I tools/run_review.py shots <MatchLog folder>       each shot: turret error when the blocker opened, auto aim on or off
  python -I tools/run_review.py auto <HardwareMonitor session> how long the turret stayed still during the 30 s auto
  python -I tools/run_review.py day <yyyymmdd>                 both, for every match log and auto session of that robot-clock day

The robot clock runs ahead (logs dated 2028): a day is the folder's date as written. Numbers only; the why is the reader's
(MISTAKES.md M4: a claim cites the run and rows and a second signal).
"""
import csv
import json
import os
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
MATCHLOG = os.path.join(ROOT, 'logs', '_other', 'MatchLog')
SESSIONS = os.path.join(ROOT, 'logs', 'HardwareMonitor', 'sessions')


def meta(folder):
    out = {}
    p = os.path.join(folder, 'meta.csv')
    if os.path.isfile(p):
        for r in csv.reader(open(p, encoding='utf-8')):
            if len(r) == 2:
                out[r[0]] = r[1]
    return out


def shots(folder):
    """[(t, error deg, auto aim on)] at each blocker opening; error = turret target minus position."""
    tpd = float(meta(folder).get('turret_ticks_per_degree', 'nan'))
    rows = list(csv.DictReader(open(os.path.join(folder, 'loop.csv'), encoding='utf-8')))
    out = []
    for i in range(1, len(rows)):
        if rows[i - 1]['blocker_clear'] == '0' and rows[i]['blocker_clear'] == '1':
            r = rows[i]
            e = (float(r['tu_target']) - float(r['tu_pos'])) / tpd
            out.append((float(r['t']), (e + 180) % 360 - 180, r['auto_aim'] == '1'))
    return out


def auto_turret(session):
    """(auto seconds, turret moving from, to, still seconds after it stopped) from 1 HardwareMonitor session."""
    s = json.load(open(os.path.join(session, 'summary.json'), encoding='utf-8'))['session']
    start, end = s.get('initS', 0), s['durationS']
    moving = [float(r['t_s']) for r in csv.DictReader(open(os.path.join(session, 'motors.csv'), encoding='utf-8'))
              if r['motor'] in ('turretEncoder', 'lf') and r['velocity_tps'] not in ('', '0.0', '-0.0') and float(r['t_s']) >= start]
    if not moving:
        return end - start, None, None, end - start
    return end - start, min(moving) - start, max(moving) - start, end - max(moving)


def print_shots(folder):
    s = shots(folder)
    aimed = [x for x in s if x[2]]
    off = [x for x in aimed if abs(x[1]) >= 1.0]
    print('%s: %d shots, %d with auto aim off' % (os.path.basename(folder), len(s), len(s) - len(aimed)))
    for t, e, on in s:
        print('  %6.1f s  turret %+5.2f deg off  auto aim %s' % (t, e, 'on' if on else 'OFF'))
    if aimed:
        print('  auto-aimed shots 1 deg or more off: %d of %d, %.1f to %.1f deg' % (len(off), len(aimed), min(abs(x[1]) for x in off) if off else 0, max(abs(x[1]) for x in off) if off else 0))


def recording(session):
    """The Recording (logs/RobotLog) of the same run, when there is one: started within 2 s of the session."""
    stamp = os.path.basename(session)[:15]
    runs = os.path.join(ROOT, 'logs', 'RobotLog')
    for f in sorted(os.listdir(runs)) if os.path.isdir(runs) else []:
        if f[:9] == stamp[:9] and abs(int(f[9:15]) - int(stamp[9:15])) <= 2:
            return os.path.join(runs, f)
    return None


def holding(folder, after_s):
    """From a Recording: after the routine, did the turret hold its target (alive) or sit off it with no volts (dead)?"""
    sys.path.insert(0, os.path.join(ROOT, 'tools'))
    import robot_log
    r = robot_log.Run(folder)
    done = [e[0] for e in r.events() if 'status=done' in e[2]]
    if not done or not r.has('turret.error'):
        return None
    t, err = r.col('time.t'), r.col('turret.error')
    errs = sorted(abs(err[i]) for i in range(r.rows) if t[i] > done[0] and robot_log.finite(err[i]))
    return errs[len(errs) // 2] if errs else None


def print_auto(session):
    total, a, b, still = auto_turret(session)
    name = os.path.basename(session)
    if a is None:
        print('%s: turret never moved in the %.0f s auto' % (name, total))
        return
    line = '%s: %.0f s auto; turret moved %.1f to %.1f s, then still %.1f s' % (name, total, a, b, still)
    rec = recording(session)
    med = holding(rec, b) if rec else None
    if med is not None:
        line += '; its Recording: median %.1f deg off its target after the routine (%s)' % (med, 'held: alive' if med < 2 else 'off target: DEAD')
    elif still > 10:
        line += '  TURRET DEAD AFTER THE ROUTINE (no target recorded: still from the routine\'s end to the auto\'s)'
    print(line)


def main():
    a = sys.argv[1:]
    if a[:1] == ['shots'] and len(a) == 2:
        print_shots(a[1])
    elif a[:1] == ['auto'] and len(a) == 2:
        print_auto(a[1])
    elif a[:1] == ['day'] and len(a) == 2:
        for f in sorted(os.listdir(MATCHLOG)) if os.path.isdir(MATCHLOG) else []:
            if f.startswith(a[1]):
                print_shots(os.path.join(MATCHLOG, f))
        for f in sorted(os.listdir(SESSIONS)) if os.path.isdir(SESSIONS) else []:
            if f.startswith(a[1]) and f.endswith('_BoundNextOpMode'):
                d = os.path.join(SESSIONS, f)
                s = json.load(open(os.path.join(d, 'summary.json'), encoding='utf-8'))['session']
                if 25 <= s.get('runS', 0) <= 31:
                    print_auto(d)
    else:
        print(__doc__)
        return 2
    return 0


if __name__ == '__main__':
    sys.exit(main())
