#!/usr/bin/env python3
"""Flywheel Autotuner (kind=wheel) and Shot Tuner (kind=shots) results -> the code.

  python -I tools/flywheel_agent.py list
  python -I tools/flywheel_agent.py show [SESSION]            result, decisions, what the next build does on its own
  python -I tools/flywheel_agent.py apply [SESSION] [--apply] write it (dry run without --apply):
                                                             wheel -> TunedConstants FLYWHEEL_*, shots -> the ShooterConstants table

SESSION is part of a folder name; default: the newest. Sessions come off the robot into logs/FlywheelAgent/<kind>/<time>/.
Refused: the old shooter, valid=false, numbers that can't be, already applied.
"""
import argparse
import datetime
import math
import os
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
sys.dont_write_bytecode = True
import logdirs  # noqa: E402
import tune_loop  # noqa: E402

LOCAL = logdirs.FLYWHEEL_AGENT
SHOOTER = os.path.join(tune_loop.CONSTANTS, 'ShooterConstants.java')
TAG = 'two_motor_1_2'
# lowest, highest: the build's own limits (TuningAnalyzer.WHEEL_KEYS and flywheelShots), so both take and refuse the same runs
LIMITS = {'accel_per_volt': (20, 500), 'kv': (0.0008, 0.009), 'ks': (-0.3, 3), 'friction_f0': (0, 6), 'friction_f1': (0, 8), 'friction_f2': (0, 6), 'softness': (0.4, 1.8)}
SPEEDS = (800, 2300)
WHEEL = (('accel_per_volt', 'FLYWHEEL_ACCEL_PER_VOLT'), ('kv', 'FLYWHEEL_KV'), ('ks', 'FLYWHEEL_KS'),
         ('friction_f0', 'FLYWHEEL_FRICTION_F0'), ('friction_f1', 'FLYWHEEL_FRICTION_F1'), ('friction_f2', 'FLYWHEEL_FRICTION_F2'), ('softness', 'FLYWHEEL_SOFTNESS'),
         ('kp_far', 'FLYWHEEL_KP_FAR'), ('kp_close', 'FLYWHEEL_KP_CLOSE'), ('kd', 'FLYWHEEL_KD'))
MARKER = {'wheel': 'FLYWHEEL_AUTOTUNE', 'shots': 'FLYWHEEL_SHOT_TUNE'}


def sessions():
    """[(name, folder, result)] oldest first"""
    out = []
    for kind in sorted(os.listdir(LOCAL)) if os.path.isdir(LOCAL) else []:
        root = os.path.join(LOCAL, kind)
        if not os.path.isdir(root):
            continue
        for name in os.listdir(root):
            folder = os.path.join(root, name)
            if os.path.isdir(folder):
                out.append((name, folder, props(os.path.join(folder, 'result.properties'))))
    return sorted(out, key=lambda s: s[0])


def pick(name):
    hits = [s for s in sessions() if not name or name in s[0]]
    if not hits:
        sys.exit('no session%s in %s: run the Flywheel Autotuner or Shot Tuner, then tools/logs.py move' % (' like %r' % name if name else '', LOCAL))
    return hits[-1]


def props(path):
    out = {'ignored': 'true'} if os.path.isfile(os.path.join(os.path.dirname(path), 'IGNORED')) else {}
    if os.path.isfile(path):
        for line in open(path, encoding='utf-8'):
            if '=' in line and not line.startswith('#'):
                k, v = line.split('=', 1)
                out[k.strip()] = v.strip()
    return out


def numbers(text):
    return [float(x) for x in text.split(',')]


def problem(r):
    """why this result must never reach the code, or None"""
    if not r:
        return 'no result.properties: the session never finished'
    if 'ignored' in r:
        return 'an IGNORED file is in its folder'
    if r.get('shooter') != TAG:
        return 'old shooter (shooter=%s, this robot is %s)' % (r.get('shooter', 'not written'), TAG)
    if r.get('valid') != 'true':
        return 'valid=%s: %s' % (r.get('valid'), r.get('failure') or 'no reason written')
    kind = r.get('kind')
    try:
        if kind == 'wheel':
            v = {k: float(r[k]) for k, _ in WHEEL}
            bad = [k for k, x in v.items() if not math.isfinite(x) or (not LIMITS[k][0] <= x <= LIMITS[k][1] if k in LIMITS else x <= 0)]
            return 'impossible numbers: ' + ', '.join('%s=%s' % (k, r[k]) for k in bad) if bad else None
        if kind == 'shots':
            d, v = numbers(r['distances']), numbers(r['velocities'])
            if len(d) != len(v) or len(d) < 2 or not all(b > a for a, b in zip([0] + d, d)):
                return 'the table is broken: %d distances, %d speeds, distances must rise' % (len(d), len(v))
            if not all(SPEEDS[0] <= x <= SPEEDS[1] for x in v):
                return 'the table has speeds outside %d..%d ticks/s' % SPEEDS
            return None
    except (KeyError, ValueError) as e:
        return 'missing or unreadable key %s' % e
    return 'unknown kind=%s' % kind


def marker(kind):
    f = tune_loop.java_field(open(tune_loop.TUNED, encoding='utf-8').read(), MARKER[kind])
    return f[0].strip('"') if f else None


def build_plan():
    for kind, what in (('wheel', 'TunedConstants FLYWHEEL_*'), ('shots', 'the ShooterConstants shot table')):
        good = [s for s in sessions() if s[2].get('kind') == kind and problem(s[2]) is None]
        if not good:
            print('next build, %s: no valid %s result here, %s stays as it is' % (kind, kind, what))
        elif (marker(kind) or '') >= good[-1][0]:
            print('next build, %s: %s already holds %s' % (kind, what, marker(kind)))
        else:
            print('next build, %s: puts %s into %s on its own (now: %s)' % (kind, good[-1][0], what, marker(kind) or 'none'))


def cmd_list(a):
    for name, folder, r in sessions():
        why = problem(r)
        applied = r.get('kind') in MARKER and marker(r['kind']) == name
        print('%s %-6s %s' % (name, r.get('kind', '?'), 'applied' if applied else 'ok' if why is None else 'refused: ' + why))


def cmd_show(a):
    name, folder, r = pick(a.session)
    print('session', folder)
    print(', '.join('%s %s' % kv for kv in r.items()) or 'no result.properties')
    why = problem(r)
    print('usable' if why is None else 'REFUSED: ' + why)
    dec = os.path.join(folder, 'decisions.txt')
    if os.path.isfile(dec):
        print(open(dec, encoding='utf-8').read().rstrip())
    build_plan()


def replace_list(src, name, values):
    m = re.search(r'(\b' + name + r'\s*=\s*new ArrayList<>\(Arrays\.asList\()([^)]*)(\)\))', src)
    if not m:
        sys.exit('ShooterConstants has no %s list' % name)
    print('%s [%s] -> %s' % (name, m.group(2), values))
    return src[:m.start(2)] + ', '.join('%.1f' % x for x in values) + src[m.end(2):]


def cmd_apply(a):
    name, folder, r = pick(a.session)
    print('session', folder)
    why = problem(r)
    if why:
        sys.exit('REFUSED %s: %s' % (name, why))
    kind = r['kind']
    if marker(kind) == name:
        sys.exit('REFUSED %s: already applied (TunedConstants.%s)' % (name, MARKER[kind]))
    tuned = open(tune_loop.TUNED, encoding='utf-8').read()
    needed = [MARKER[kind]] + ([c for _, c in WHEEL] if kind == 'wheel' else [])
    missing = [k for k in needed if tune_loop.java_field(tuned, k) is None]
    if missing:
        sys.exit('TunedConstants has no %s: build once so it is generated with them' % ', '.join(missing))
    done = []
    shooter = None
    if kind == 'wheel':
        for key, constant in WHEEL:
            value = float(r[key])
            old = tune_loop.java_field(tuned, constant)[0]
            tuned = tune_loop.set_tuned(tuned, constant, value)
            done.append('%s %s -> %s' % (constant, old, tune_loop.fmt(value)))
        print('\n'.join(done))
    else:
        d, v = numbers(r['distances']), numbers(r['velocities'])
        shooter = open(SHOOTER, encoding='utf-8').read()
        shooter = replace_list(shooter, 'FLYWHEEL_DISTANCES', d)
        shooter = replace_list(shooter, 'FLYWHEEL_VELOCITIES', v)
        done.append('shot table %d points (angle %s, exit gain %s)' % (len(d), r.get('angle', '?'), r.get('exit_gain', '?')))
    tuned = tune_loop.set_tuned(tuned, MARKER[kind], name, string=True)
    build_plan()
    newer = [s for s in sessions() if s[0] > name and s[2].get('kind') == kind and problem(s[2]) is None]
    if newer:
        print('WARNING: %s is newer and valid: the next build replaces what you apply here with it' % newer[-1][0])
    if not a.apply:
        print('(dry run: add --apply to write)')
        return
    open(tune_loop.TUNED, 'w', encoding='utf-8', newline='\n').write(tuned)
    if shooter is not None:
        open(SHOOTER, 'w', encoding='utf-8', newline='\n').write(shooter)
    with open(os.path.join(LOCAL, 'CHANGES.md'), 'a', encoding='utf-8') as f:
        f.write('- %s, %s: %s\n' % (datetime.date.today().isoformat(), name, '; '.join(done)))
    print('written. Build and test on the robot.')


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = p.add_subparsers(dest='cmd', required=True)
    s = sub.add_parser('list')
    s.set_defaults(f=cmd_list)
    s = sub.add_parser('show')
    s.add_argument('session', nargs='?')
    s.set_defaults(f=cmd_show)
    s = sub.add_parser('apply')
    s.add_argument('session', nargs='?')
    s.add_argument('--apply', action='store_true')
    s.set_defaults(f=cmd_apply)
    a = p.parse_args()
    a.f(a)


if __name__ == '__main__':
    main()
