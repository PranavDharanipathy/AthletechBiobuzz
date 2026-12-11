#!/usr/bin/env python3
"""Flywheel Autotuner sessions (and old Agent / Human Tuner ones) -> the code.

  python -I tools/flywheel_agent.py list
  python -I tools/flywheel_agent.py show [SESSION]           model, result, decisions (default: newest agent session)
  python -I tools/flywheel_agent.py apply [SESSION] [--apply] write result.properties into FlywheelConstants / ShooterConstants /
                                                             IntakeConstants (SHOOT_INTAKE_VELOCITY, if feed-tuned)
                                                             (dry run without --apply)

Sessions come off the robot into logs/FlywheelAgent/{agent,human}/<time>/ (tools/logs.py move, or any build).
Steps: TeamCode/.../Tuners/FlywheelAgent/FLYWHEEL_AGENT.md
"""
import argparse
import datetime
import os
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
sys.dont_write_bytecode = True
import tune_loop  # noqa: E402

ROOT = os.path.dirname(HERE)
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import logdirs  # noqa: E402
LOCAL = logdirs.FLYWHEEL_AGENT
SHOOTER = os.path.join(tune_loop.CONSTANTS, 'ShooterConstants.java')
KNOBS = dict(tune_loop.FLYWHEEL_KNOBS)
KNOBS.update({
    'kv': ('coef', 5),
    'ks': ('coef', 6),
    'pre_kick': ('field', 'FLYWHEEL_PRE_KICK_VOLTS'),
    'coast_volts': ('field', 'FLYWHEEL_COAST_VOLTS'),
})


def sessions(kind):
    d = os.path.join(LOCAL, kind)
    return sorted(x for x in os.listdir(d) if os.path.isdir(os.path.join(d, x))) if os.path.isdir(d) else []


def newest(name):
    if name:
        for kind in ('agent', 'human'):
            hits = [x for x in sessions(kind) if name in x]
            if hits:
                return os.path.join(LOCAL, kind, hits[-1])
        sys.exit('no session like %r in %s' % (name, LOCAL))
    agent = sessions('agent')
    if not agent:
        sys.exit('no agent sessions in %s: run the Flywheel Autotuner, then tools/logs.py move' % LOCAL)
    return os.path.join(LOCAL, 'agent', agent[-1])


def props(path):
    out = {}
    if os.path.isfile(path):
        for line in open(path, encoding='utf-8'):
            if '=' in line and not line.startswith('#'):
                k, v = line.split('=', 1)
                try:
                    out[k.strip()] = float(v.strip())
                except ValueError:
                    out[k.strip()] = v.strip()
    return out


def cmd_list(a):
    for kind in ('agent', 'human'):
        for s in sessions(kind):
            r = props(os.path.join(LOCAL, kind, s, 'result.properties'))
            print('%-5s %s %s' % (kind, s, '%d bursts' % r['bursts'] if 'bursts' in r else ''))


def cmd_show(a):
    d = newest(a.session)
    print('session', d)
    for f in ('plant.properties', 'result.properties'):
        p = props(os.path.join(d, f))
        if p:
            print('%s: %s' % (f, ', '.join('%s %s' % kv for kv in p.items())))
    dec = os.path.join(d, 'decisions.txt')
    if os.path.isfile(dec):
        print(open(dec, encoding='utf-8').read())


def cmd_apply(a):
    d = newest(a.session)
    r = props(os.path.join(d, 'result.properties'))
    if not r:
        sys.exit('no result.properties in %s (an old Human Tuner session has no result: use show)' % d)
    changes = os.path.join(LOCAL, 'CHANGES.md')
    if os.path.isfile(changes) and (', %s:' % os.path.basename(d)) in open(changes, encoding='utf-8').read():
        sys.exit('%s is already applied (CHANGES.md): its target offset is relative and would be added twice' % os.path.basename(d))
    src = open(tune_loop.FLYWHEEL, encoding='utf-8').read()
    done = []
    for key, value in r.items():
        knob = key
        if knob not in KNOBS or not isinstance(value, float):
            continue
        src = set_knob(src, knob, value)
        done.append('%s=%s' % (knob, tune_loop.fmt(value)))
    offset = r.get('target_offset', 0.0)
    if r.get('level_done') == 'false':
        print('target_offset %s not applied: the LEVEL stage (counted bursts) never finished' % offset)
        offset = 0.0
    shooter = open(SHOOTER, encoding='utf-8').read()
    m = re.search(r'(FLYWHEEL_VELOCITIES = new ArrayList<>\(Arrays\.asList\()([^)]*)(\)\))', shooter)
    if isinstance(offset, float) and abs(offset) >= 1 and m:
        table = [float(x) for x in m.group(2).split(',')]
        new = [round(x + offset) for x in table]
        shooter = shooter[:m.start(2)] + ', '.join('%.1f' % x for x in new) + shooter[m.end(2):]
        done.append('FLYWHEEL_VELOCITIES %s -> %s' % ([round(x) for x in table], new))
    intake = os.path.join(tune_loop.CONSTANTS, 'IntakeConstants.java')
    intake_src = open(intake, encoding='utf-8').read()
    feed = r.get('feed_velocity')
    if r.get('feed_tuned') == 'true' and isinstance(feed, float):
        intake_src, n = re.subn(r'(SHOOT_INTAKE_VELOCITY\s*=\s*)[0-9.]+', lambda m: m.group(1) + str(int(round(feed))), intake_src)
        if n:
            done.append('SHOOT_INTAKE_VELOCITY=%d (a burst took %s s)' % (round(feed), r.get('burst_seconds')))
    print('\n'.join(done) or 'nothing to apply')
    if not a.apply:
        print('(dry run: add --apply to write)')
        return
    open(tune_loop.FLYWHEEL, 'w', encoding='utf-8', newline='\n').write(src)
    open(SHOOTER, 'w', encoding='utf-8', newline='\n').write(shooter)
    open(intake, 'w', encoding='utf-8', newline='\n').write(intake_src)
    os.makedirs(LOCAL, exist_ok=True)
    with open(os.path.join(LOCAL, 'CHANGES.md'), 'a', encoding='utf-8') as f:
        f.write('- %s, %s: %s\n' % (datetime.date.today().isoformat(), os.path.basename(d), '; '.join(done)))
    print('written. Build and test on the robot.')


def set_knob(src, knob, value):
    saved = tune_loop.FLYWHEEL_KNOBS
    tune_loop.FLYWHEEL_KNOBS = KNOBS
    try:
        return tune_loop.set_flywheel(src, knob, value)
    finally:
        tune_loop.FLYWHEEL_KNOBS = saved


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
