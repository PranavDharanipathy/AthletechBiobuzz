#!/usr/bin/env python3
"""Match Load Tuner sessions -> MatchLoadConstants (the duty every tuner loads the robot with) and the flywheel voltage filter.

  python -I tools/match_load.py list                 every session in logs/MatchLoadTuner: play time, duty, holds, fit
  python -I tools/match_load.py show [SESSION]       one session's report.md (default: newest)
  python -I tools/match_load.py apply [--last N] [--voltage] [--dry]
      pools the valid sessions (>= 60 s of play; newest N, default all) weighted by play time and writes MatchLoadConstants:
      INTAKE_DUTY, INTAKE_CYCLE_SECONDS, FLYWHEEL_VELOCITY, and the turret aim profile (TURRET_MOVE/STILL_SECONDS,
      TURRET_RATE_MEDIAN/SIGMA) scaled from the measured motion (see REF). --voltage also writes FlywheelConstants'
      FLYWHEEL_VOLTAGE_SAMPLE_PERIOD / FILTER_TAU from the newest session whose fit is trusted.

Sessions come off the robot with tools/logs.py move (or the build's pullTuningData). Steps: Tuners/Load/LOAD.md.
"""
import argparse
import os
import re
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import logdirs  # noqa: E402

CONSTANTS = os.path.join(logdirs.ROOT, 'TeamCode', 'src', 'main', 'java', 'org', 'firstinspires', 'ftc', 'teamcode', 'Constants')
MATCH_LOAD = os.path.join(CONSTANTS, 'MatchLoadConstants.java')
FLYWHEEL = os.path.join(CONSTANTS, 'FlywheelConstants.java')
MIN_SECONDS = 60

# AimProfile's inputs are not what MatchLoadMeter measures (the 0.1 s rate window merges short stills into moves). The
# defaults (0.32, 0.32, 72, 1.2) measure like the 2028-05-15 matches did (0.531 s, 0.359 s, 56.9 deg/s, 1.19; AimProfileTest),
# so a new measurement scales them by measured / REF.
REF = {
    'TURRET_MOVE_SECONDS': ('duty.turret_move_seconds', 0.531, 0.32),
    'TURRET_STILL_SECONDS': ('duty.turret_still_seconds', 0.359, 0.32),
    'TURRET_RATE_MEDIAN': ('duty.turret_rate_median', 56.9, 72.0),
    'TURRET_RATE_SIGMA': ('duty.turret_rate_sigma', 1.19, 1.2),
}
DIRECT = {
    'INTAKE_DUTY': ('duty.INTAKE_DUTY', 3),
    'INTAKE_CYCLE_SECONDS': ('duty.INTAKE_CYCLE_SECONDS', 2),
    'FLYWHEEL_VELOCITY': ('duty.FLYWHEEL_VELOCITY', 0),
}


def sessions():
    root = logdirs.MATCH_LOAD
    if not os.path.isdir(root):
        return []
    out = []
    for name in sorted(os.listdir(root)):
        path = os.path.join(root, name, 'result.properties')
        if logdirs.exists(path):
            out.append((name, read(path)))
    return out


def read(path):
    r = {}
    for line in logdirs.open_text(path):
        if '=' in line:
            k, v = line.rstrip('\n').split('=', 1)
            r[k] = v
    return r


def num(r, key):
    try:
        v = float(r.get(key, 'nan'))
    except ValueError:
        return float('nan')
    return v


def valid(r):
    return r.get('valid') == 'true' and num(r, 'seconds') >= MIN_SECONDS


def cmd_list(_):
    found = sessions()
    if not found:
        print('no sessions in %s (run the Match Load Tuner, then tools/logs.py move)' % logdirs.MATCH_LOAD)
        return
    for name, r in found:
        print('%s %s %5.0f s | intake %s cycle %s | aim moving %s at %s deg/s | flywheel hold rms %s | turret hold rms %s track rms %s'
              ' | loop %s ms | battery %s->%s V | fit period %s tau %s%s' % (
                  name, 'ok ' if valid(r) else 'short', num(r, 'seconds'), r.get('duty.INTAKE_DUTY'), r.get('duty.INTAKE_CYCLE_SECONDS'),
                  r.get('duty.turret_moving_share'), r.get('duty.turret_rate_median'), r.get('flywheel.rms_error'),
                  r.get('turret.hold_rms_deg'), r.get('turret.track_rms_deg'), r.get('loop.mean_ms'), r.get('battery.start_v'),
                  r.get('battery.min_v'), r.get('fit.FLYWHEEL_VOLTAGE_SAMPLE_PERIOD'), r.get('fit.FLYWHEEL_VOLTAGE_FILTER_TAU'),
                  ' (trusted)' if r.get('fit.trusted') == 'true' else ''))


def cmd_show(a):
    found = sessions()
    if not found:
        sys.exit('no sessions')
    hits = [n for n, _ in found if a.session in n] if a.session else [found[-1][0]]
    if not hits:
        sys.exit('no session like %r' % a.session)
    path = os.path.join(logdirs.MATCH_LOAD, hits[-1], 'report.md')
    print(logdirs.open_text(path).read() if logdirs.exists(path) else 'no report.md in ' + hits[-1])


def pooled(found):
    total = sum(num(r, 'seconds') for _, r in found)
    out = {}
    for name, (key, digits) in DIRECT.items():
        pairs = [(num(r, key), num(r, 'seconds')) for _, r in found if num(r, key) == num(r, key)]
        if pairs:
            out[name] = round(sum(v * w for v, w in pairs) / sum(w for _, w in pairs), digits)
    for name, (key, ref, default) in REF.items():
        pairs = [(num(r, key), num(r, 'seconds')) for _, r in found if num(r, key) == num(r, key)]
        if pairs:
            measured = sum(v * w for v, w in pairs) / sum(w for _, w in pairs)
            out[name] = round(default * measured / ref, 3 if 'SECONDS' in name or 'SIGMA' in name else 1)
    if out.get('FLYWHEEL_VELOCITY', 0) <= 0:
        out.pop('FLYWHEEL_VELOCITY', None)
    if out.get('INTAKE_CYCLE_SECONDS', 0) <= 0:
        out.pop('INTAKE_CYCLE_SECONDS', None)
    return out, total


def set_constant(src, key, value):
    text = ('%d' % value) if float(value).is_integer() else repr(value)
    new, n = re.subn(r'(public static (?:double|int) ' + key + r' = )([^;]*)(;)', lambda m: m.group(1) + text + m.group(3), src, count=1)
    return new, n == 1


def write(path, changes, dry):
    with open(path, encoding='utf-8', newline='') as f:
        src = f.read()
    for key, value in changes.items():
        src, ok = set_constant(src, key, value)
        print('  %s %s = %s%s' % (os.path.basename(path), key, value, '' if ok else '  (NOT FOUND, skipped)'))
    if not dry:
        with open(path, 'w', encoding='utf-8', newline='') as f:
            f.write(src)


def cmd_apply(a):
    found = [(n, r) for n, r in sessions() if valid(r)]
    if a.last:
        found = found[-a.last:]
    if not found:
        sys.exit('no valid session (>= %d s of play) in %s: nothing written' % (MIN_SECONDS, logdirs.MATCH_LOAD))
    changes, total = pooled(found)
    print('%d sessions, %.0f s of play: %s' % (len(found), total, ', '.join(n for n, _ in found)))
    write(MATCH_LOAD, changes, a.dry)
    if a.voltage:
        fits = [(n, r) for n, r in found if r.get('fit.trusted') == 'true']
        if not fits:
            print('  no trusted voltage fit (needs >= 0.2 V of sag and a better fit than now): FlywheelConstants unchanged')
        else:
            name, r = fits[-1]
            print('  voltage filter from %s (rms %s V vs %s V now)' % (name, r.get('fit.rms_v'), r.get('fit.current_rms_v')))
            write(FLYWHEEL, {'FLYWHEEL_VOLTAGE_SAMPLE_PERIOD': num(r, 'fit.FLYWHEEL_VOLTAGE_SAMPLE_PERIOD'), 'FLYWHEEL_VOLTAGE_FILTER_TAU': num(r, 'fit.FLYWHEEL_VOLTAGE_FILTER_TAU')}, a.dry)
    print('dry run: nothing written' if a.dry else 'written. Build and deploy; every tuner loads the robot with it from then on.')


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = p.add_subparsers(dest='cmd', required=True)
    sub.add_parser('list').set_defaults(f=cmd_list)
    s = sub.add_parser('show')
    s.add_argument('session', nargs='?')
    s.set_defaults(f=cmd_show)
    s = sub.add_parser('apply')
    s.add_argument('--last', type=int, default=0)
    s.add_argument('--voltage', action='store_true')
    s.add_argument('--dry', action='store_true')
    s.set_defaults(f=cmd_apply)
    a = p.parse_args()
    a.f(a)


if __name__ == '__main__':
    main()
