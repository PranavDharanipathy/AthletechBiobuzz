#!/usr/bin/env python3
"""Replay: today's Robot Gate (no Gradle) at 10 past faults, each in a temporary worktree at the fault commit, against its
parent, exactly as the pre-push hook would have run it. Says which check caught each fault and how many other findings
came with it. Writes tools/gate/replay.md.

  python -I tools/gate_replay.py              all 10
  python -I tools/gate_replay.py F3 F9        some

A fault is caught only by a finding of the check named for it whose words name the fault's own item (not by any finding).
F8 is reconstructed: the by-eye 44.67 was caught by hand before it was committed (MISTAKES.md M5), so the replay writes it
over the 44.4444 of cce3414 in the worktree and gates that change.
"""
import datetime
import json
import os
import shutil
import subprocess
import sys
import tempfile

sys.dont_write_bytecode = True
ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
TUNED = 'TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Constants/TunedConstants.java'

#id, commit, what broke, [(check, kind or None, words the finding must hold or None)]
FAULTS = [
    ('F1', '8bd52e9', 'TeamCode/src/test deleted: 16 files, 82 tests, while its notes said "Kept"', [('tests', 'fell', None), ('test_guard', None, None)]),
    ('F2', '08b6ee5', 'tools/AutoPathGeometryCheck.java left importing classes this commit deleted', [('tools', 'missing_import', 'AutoPathGeometryCheck')]),
    ('F3', 'cce3414', 'strafe pod direction flipped (yPodDirection) with nothing naming what depends on it', [('signs', 'flip', 'yPodDirection')]),
    ('F4', 'ef48e65', 'FLYWHEEL_VOLTAGE_SAMPLE_PERIOD 0.026 s by hand against the generated 0.02 s', [('drift', 'disagree', 'FLYWHEEL_VOLTAGE_SAMPLE_PERIOD')]),
    ('F5', 'f9661f4', 'flywheel motor renamed "flywheel" -> "shooter"', [('names', 'rename', '"flywheel"')]),
    ('F6', 'cce3414', 'turret encoder renamed "turretEncoder" -> "lf"', [('names', 'rename', '"turretEncoder"')]),
    ('F7', '7d66872', 'M1: exact == on encoder positions in the dead-encoder cutoff', [('safety_lint', None, 'position == lastPosition')]),
    ('F8', 'cce3414+M5', 'M5: a tuner wrote a by-eye 44.67 over the exact 44.44 ticks/deg (reconstructed)', [('drift', 'hand_edit', 'TURRET_TICKS_PER_DEGREE')]),
    ('F9', 'cce3414', 'shoot and intake triggers swapped', [('keys', 'swapped', 'trigger')]),
    ('F10', 'cce3414', 'gamepad 1 Y given a 2nd job (re-arm after a cutoff, besides the turret lock)', [('keys', 'two_jobs', 'gamepad 1 y')]),
]
COPY = ['tools/robot_gate.py', 'tools/safety_lint.py', 'tools/test_guard.py', 'tools/gate/__init__.py', 'tools/gate/common.py',
        'tools/gate/names.py', 'tools/gate/signs.py', 'tools/gate/drift.py', 'tools/gate/tests.py', 'tools/gate/keys.py',
        'tools/gate/toolsrc.py', 'tools/gate/gate_config.json']


def git(*args, cwd=ROOT):
    return subprocess.run(['git', '-C', cwd] + list(args), capture_output=True, text=True, encoding='utf-8', errors='replace')


def matches(f, rule):
    check, kind, words = rule
    if f['check'] != check or (kind and f['kind'] != kind):
        return False
    return words is None or words.lower() in (f['msg'] + ' ' + f['path']).lower()


def replay(fid, ref, rules, scratch):
    commit = ref.split('+')[0]
    full = git('rev-parse', commit).stdout.strip()
    wt = os.path.join(scratch, fid)
    r = git('worktree', 'add', '--detach', wt, full)
    if r.returncode != 0:
        return {'id': fid, 'error': r.stderr.strip()}
    try:
        for rel in COPY:
            dst = os.path.join(wt, rel)
            os.makedirs(os.path.dirname(dst), exist_ok=True)
            shutil.copyfile(os.path.join(ROOT, rel), dst)
        if ref.endswith('+M5'):
            base = full
            p = os.path.join(wt, TUNED)
            with open(p, encoding='utf-8') as f:
                src = f.read()
            assert 'TURRET_TICKS_PER_DEGREE = 44.4444;' in src
            with open(p, 'w', encoding='utf-8', newline='') as f:
                f.write(src.replace('TURRET_TICKS_PER_DEGREE = 44.4444;', 'TURRET_TICKS_PER_DEGREE = 44.67;'))
        else:
            base = git('rev-parse', full + '^1').stdout.strip()
        run = subprocess.run([sys.executable, '-I', os.path.join(wt, 'tools', 'robot_gate.py'), '--no-build', '--base', base],
                             cwd=wt, capture_output=True, text=True, encoding='utf-8', errors='replace')
        with open(os.path.join(wt, 'build', 'robot-gate', 'result.json'), encoding='utf-8') as f:
            res = json.load(f)
        found = res['findings']
        hits = [f for f in found if any(matches(f, rule) for rule in rules)]
        return {'id': fid, 'commit': ref, 'base': base[:7], 'caught': bool(hits), 'by': hits[:3], 'all': len(found),
                'checks': sorted({f['check'] for f in found}), 'exit': run.returncode}
    finally:
        git('worktree', 'remove', '--force', wt)


def main():
    want = set(sys.argv[1:])
    scratch = tempfile.mkdtemp(prefix='gate-replay-')
    rows = []
    try:
        for fid, ref, what, rules in FAULTS:
            if want and fid not in want:
                continue
            r = replay(fid, ref, rules, scratch)
            r['what'] = what
            rows.append(r)
            if 'error' in r:
                print('%s %s: could not replay: %s' % (fid, ref, r['error']))
                continue
            by = '; '.join('%s/%s: %s' % (f['check'], f['kind'], f['msg'][:110]) for f in r['by'][:1])
            print('%-4s %-11s %-6s %s' % (fid, ref, 'CAUGHT' if r['caught'] else 'missed', by or ('(%d other findings: %s)' % (r['all'], ', '.join(r['checks'])))))
    finally:
        git('worktree', 'prune')
        shutil.rmtree(scratch, ignore_errors=True)
    caught = sum(1 for r in rows if r.get('caught'))
    print('replay: caught %d of %d' % (caught, len(rows)))
    if not want:
        write(rows, caught)
    return 0


def write(rows, caught):
    head = git('rev-parse', '--short', 'HEAD').stdout.strip()
    lines = ['# Robot Gate replay', '',
             'Generated by `python -I tools/gate_replay.py` on %s at %s (gate code of that commit, no Gradle). Each fault runs in a' % (datetime.date.today().isoformat(), head),
             'temporary worktree at its commit against its parent, as the pre-push hook would have. **Caught %d of %d.**' % (caught, len(rows)),
             'The checks were written from these same faults, so this shows they catch what they were built for, not unseen faults;',
             'the "other findings" column is the noise a teammate would have read in that push.', '',
             '| fault | commit | what broke | caught | by | other findings in that push |', '|---|---|---|---|---|---|']
    for r in rows:
        if 'error' in r:
            lines.append('| %s | | %s | error | %s | |' % (r['id'], r['what'], r['error']))
            continue
        by = '<br>'.join('%s/%s: %s' % (f['check'], f['kind'], f['msg'].replace('|', '/')) for f in r['by'][:2])
        lines.append('| %s | %s | %s | %s | %s | %d (%s) |' % (r['id'], r['commit'], r['what'], 'yes' if r['caught'] else 'no', by or '-', r['all'] - len(r['by']), ', '.join(r['checks'])))
    with open(os.path.join(ROOT, 'tools', 'gate', 'replay.md'), 'w', encoding='utf-8', newline='\n') as f:
        f.write('\n'.join(lines) + '\n')


if __name__ == '__main__':
    sys.exit(main())
