#!/usr/bin/env python3
"""Robot Gate: 1 gate on every push (tools/gate/GATE.md). Compiles TeamCode, Sim and tools/, runs the Sim and TeamCode
tests, safety_lint and test_guard, then the 5 checks taken from the repo's own history (names, signs, drift, tests, keys).

  python -I tools/robot_gate.py                 the whole gate on the working tree, against where it left origin/main
  python -I tools/robot_gate.py --no-build      everything but Gradle (seconds)
  python -I tools/robot_gate.py --base REV      compare against REV instead
  python -I tools/robot_gate.py --ci            GitHub Actions (.github/workflows/robot-gate.yml; base from GATE_BASE)
  python -I tools/robot_gate.py --hook          the pre-push hook (tools/hooks/pre-push; refs on stdin)
  python -I tools/robot_gate.py checks --all    every finding of the 5 checks on this tree, old ones too
  python -I tools/robot_gate.py keys --write    regenerate docs/KEYBINDS.md from the code
  python -I tools/robot_gate.py drift-branches  constants, signs and names open branches hold that main does not

Warn mode until tools/gate/gate_config.json "block_from" (the owner's day): a failure is reported, a push still goes.
CI's own run is red when a build or test step fails (a CI run never blocks a push). :Sim:analyzeTuning never runs here:
it pulls over adb and rewrites TunedConstants.java, which a gate must not do.
"""
import datetime
import glob
import importlib.util
import json
import os
import re
import subprocess
import sys
import time
import xml.etree.ElementTree as ET

sys.dont_write_bytecode = True
ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
sys.path.insert(0, os.path.join(ROOT, 'tools'))

from gate.common import Tree, added_lines, changed_paths, git, key, messages  # noqa: E402

MODS = {}
for _n in ('names', 'signs', 'drift', 'tests', 'keys', 'toolsrc'):
    try:
        MODS[_n] = importlib.import_module('gate.' + _n)
    except ImportError:
        pass

OUT = os.path.join(ROOT, 'build', 'robot-gate')
SKIP = ['-x', ':Sim:analyzeTuning', '-x', ':TeamCode:pullTuningData']
ZERO = '0' * 40


def gradle(args, log):
    if os.name == 'nt':
        cmd = ['cmd', '/c', os.path.join(ROOT, 'gradlew.bat')]
    else:
        cmd = ['bash', os.path.join(ROOT, 'gradlew')]
    for attempt in (1, 2):
        with open(log, 'w', encoding='utf-8') as f:
            r = subprocess.run(cmd + ['--console=plain'] + SKIP + args, cwd=ROOT, stdout=f, stderr=subprocess.STDOUT)
        #a download refused by the network (Maven Central's 429 on 2026-12-11) says nothing about the code: try once more
        if r.returncode == 0 or attempt == 2 or not NETWORK.search(open(log, encoding='utf-8', errors='replace').read()):
            return r.returncode
        time.sleep(30)
    return r.returncode


NETWORK = re.compile(r'status code (429|5\d\d)|Could not (GET|HEAD) \'https?://|Connection (reset|refused|timed out)|Read timed out')


def tail(path, n=25):
    try:
        with open(path, encoding='utf-8', errors='replace') as f:
            lines = f.read().split('\n')
    except OSError:
        return ''
    errs = [l for l in lines if re.search(r'error:|FAILED|What went wrong|\.java:\d+', l)]
    return '\n'.join((errs or lines)[-n:])


def junit(pattern):
    t = fl = sk = 0
    failed = []
    for p in glob.glob(pattern):
        try:
            r = ET.parse(p).getroot()
        except ET.ParseError:
            continue
        t += int(r.get('tests', 0))
        fl += int(r.get('failures', 0)) + int(r.get('errors', 0))
        sk += int(r.get('skipped', 0))
        for c in r.iter('testcase'):
            if c.find('failure') is not None or c.find('error') is not None:
                failed.append('%s.%s' % (c.get('classname', '').split('.')[-1], c.get('name')))
    return t, fl, sk, failed


def valid(rev):
    return bool(rev) and rev != ZERO and git(ROOT, 'cat-file', '-e', rev + '^{commit}').returncode == 0


def default_base():
    mb = git(ROOT, 'merge-base', 'HEAD', 'origin/main').stdout.strip()
    head = git(ROOT, 'rev-parse', 'HEAD').stdout.strip()
    dirty = bool(git(ROOT, 'status', '--porcelain', '--untracked-files=no').stdout.strip())
    if mb and (mb != head or dirty):
        return mb
    parent = git(ROOT, 'rev-parse', 'HEAD~1').stdout.strip()
    return parent or None


def hook_base(stdin):
    for line in stdin.split('\n'):
        parts = line.split()
        if len(parts) == 4 and parts[1] != ZERO:
            if valid(parts[3]):
                return parts[3]
    return default_base()


def mode():
    try:
        with open(os.path.join(ROOT, 'tools', 'gate', 'gate_config.json'), encoding='utf-8') as f:
            cfg = json.load(f)
    except (OSError, ValueError):
        cfg = {}
    day = cfg.get('block_from')
    blocking = bool(day) and datetime.date.today().isoformat() >= day
    return ('block' if blocking else 'warn'), day


def load_lint():
    spec = importlib.util.spec_from_file_location('safety_lint_gate', os.path.join(ROOT, 'tools', 'safety_lint.py'))
    m = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(m)
    m.ROOT = ROOT
    m.CODE = os.path.join(ROOT, 'TeamCode', 'src', 'main', 'java', 'org', 'firstinspires', 'ftc', 'teamcode')
    return m


def lint_step(base_tree):
    """safety_lint's findings that this push adds (a finding whose line already stood in the base is old)."""
    if not os.path.isfile(os.path.join(ROOT, 'tools', 'safety_lint.py')):
        return [], 0
    found = load_lint().findings()
    new = []
    for f in found:
        m = re.match(r'^(.+?):(\d+): ', f)
        if not m:
            continue
        path, n = m.group(1), int(m.group(2))
        if base_tree is not None:
            try:
                with open(os.path.join(ROOT, path), encoding='utf-8', errors='replace') as fh:
                    text = fh.read().split('\n')[n - 1].strip()
            except (OSError, IndexError):
                text = None
            old = base_tree.read(path)
            if text and old and text in [l.strip() for l in old.split('\n')]:
                continue
        new.append({'check': 'safety_lint', 'kind': 'M1/M10', 'path': path, 'line': n, 'msg': f[m.end():]})
    return new, len(found)


def guard_step(base):
    tg = os.path.join(ROOT, 'tools', 'test_guard.py')
    if not os.path.isfile(tg):
        return []
    args = [sys.executable, '-I', tg] + (['--base', base] if base else [])
    r = subprocess.run(args, cwd=ROOT, capture_output=True, text=True, encoding='utf-8', errors='replace')
    out = []
    for l in r.stdout.split('\n'):
        if l.startswith('ERROR '):
            path = l[6:].split(':')[0].split('::')[0]
            out.append({'check': 'test_guard', 'kind': 'ledger', 'path': path, 'line': 0, 'msg': l[6:]})
    return out


def checks(base, every=False):
    """The 5 checks plus tools/: new static findings (head minus base) and findings about the change itself."""
    head = Tree(ROOT)
    base_tree = Tree(ROOT, base) if base else None
    changed = changed_paths(ROOT, base)
    msgs = messages(ROOT, base)
    added = added_lines(ROOT, base)
    out = []
    for name, mod in MODS.items():
        now = mod.static(head)
        if base_tree is not None and not every:
            before = {key(f) for f in mod.static(base_tree)}
            now = [f for f in now if key(f) not in before]
        out += now
        if name in ('names', 'tests', 'keys'):
            out += mod.change(base_tree, head, changed)
        elif name in ('signs', 'drift'):
            out += mod.change(base_tree, head, msgs, added)
    return out


def run(base, build=True):
    os.makedirs(OUT, exist_ok=True)
    steps = []
    t0 = time.time()
    if build:
        plan = [('compile', [':TeamCode:compileDebugSources', ':Sim:compileTestJava']), ('sim tests', [':Sim:test'])]
        if os.path.isdir(os.path.join(ROOT, 'TeamCode', 'src', 'test')):
            plan.append(('teamcode tests', [':TeamCode:testDebugUnitTest']))
        for name, args in plan:
            s = time.time()
            log = os.path.join(OUT, name.replace(' ', '_') + '.log')
            rc = gradle(args, log)
            step = {'step': name, 'ok': rc == 0, 'seconds': round(time.time() - s, 1), 'log': os.path.relpath(log, ROOT)}
            if name == 'sim tests':
                t, fl, sk, failed = junit(os.path.join(ROOT, 'Sim', 'build', 'test-results', 'test', '*.xml'))
                step.update(tests=t, failed=fl, skipped=sk, failures=failed[:20])
            if name == 'teamcode tests':
                t, fl, sk, failed = junit(os.path.join(ROOT, 'TeamCode', 'build', 'test-results', 'testDebugUnitTest', '*.xml'))
                step.update(tests=t, failed=fl, skipped=sk, failures=failed[:20])
            if rc != 0:
                step['tail'] = tail(log)
            steps.append(step)
            if name == 'compile' and rc != 0:
                break
    base_tree = Tree(ROOT, base) if base else None
    s = time.time()
    lint, lint_all = lint_step(base_tree)
    steps.append({'step': 'safety_lint', 'ok': not lint, 'seconds': round(time.time() - s, 1), 'new': len(lint), 'all': lint_all})
    s = time.time()
    guard = guard_step(base)
    steps.append({'step': 'test_guard', 'ok': not guard, 'seconds': round(time.time() - s, 1), 'errors': len(guard)})
    s = time.time()
    found = checks(base)
    tool = [f for f in found if f['check'] == 'tools']
    flags = [f for f in found if f['check'] != 'tools']
    steps.append({'step': 'tools', 'ok': not tool, 'seconds': 0, 'findings': len(tool)})
    steps.append({'step': 'checks', 'ok': not flags, 'seconds': round(time.time() - s, 1), 'findings': len(flags)})
    core = [x for x in steps if x['step'] != 'checks' and not x['ok']]
    short = git(ROOT, 'rev-parse', '--short', base).stdout.strip() if base else ''
    return {'base': short or base, 'head': git(ROOT, 'rev-parse', '--short', 'HEAD').stdout.strip(), 'steps': steps,
            'findings': lint + guard + tool + flags, 'core_ok': not core, 'flags': len(flags),
            'seconds': round(time.time() - t0, 1)}


def report(res, gate_mode, day):
    verdict = 'PASS' if res['core_ok'] and not res['flags'] else ('FAIL' if not res['core_ok'] else 'FLAGGED')
    lines = ['# Robot Gate: %s' % verdict, '',
             'mode **%s**%s; head %s against %s; %.0f s' % (gate_mode, (' (blocking from %s)' % day) if day else ' (no blocking day set: O10)', res['head'], (res['base'] or 'nothing')[:10], res['seconds']), '',
             '| step | result | time | detail |', '|---|---|---|---|']
    for s in res['steps']:
        detail = ''
        if 'tests' in s:
            detail = '%d tests, %d failed, %d skipped' % (s['tests'], s['failed'], s['skipped'])
        elif 'new' in s:
            detail = '%d new (%d on the tree)' % (s['new'], s['all'])
        elif 'errors' in s:
            detail = '%d ledger errors' % s['errors']
        elif 'findings' in s:
            detail = '%d findings' % s['findings']
        bad = 'FLAGGED' if s['step'] == 'checks' else 'FAIL'
        lines.append('| %s | %s | %ss | %s |' % (s['step'], 'ok' if s['ok'] else bad, s['seconds'], detail))
    for s in res['steps']:
        if s.get('tail'):
            lines += ['', '%s failed:' % s['step'], '```', s['tail'], '```']
        if s.get('failures'):
            lines += ['', '%s failing: %s' % (s['step'], ', '.join(s['failures']))]
    if res['findings']:
        lines += ['', '## Findings', '']
        for f in res['findings']:
            lines.append('- %s/%s %s:%s %s' % (f['check'], f['kind'], f['path'], f['line'], f['msg']))
    return verdict, '\n'.join(lines) + '\n'


def annotate(res):
    for f in res['findings']:
        level = 'error' if f['check'] in ('safety_lint', 'test_guard', 'tools') else 'warning'
        loc = 'file=%s' % f['path'] + (',line=%d' % f['line'] if f['line'] else '')
        print('::%s %s,title=Robot Gate %s/%s::%s' % (level, loc, f['check'], f['kind'], f['msg'].replace('\n', ' ')))


def main():
    a = sys.argv[1:]
    keys, drift = MODS.get('keys'), MODS.get('drift')
    if a[:1] == ['keys']:
        text = keys.render(keys.table_rows(Tree(ROOT)))
        if '--write' in a:
            with open(os.path.join(ROOT, keys.TABLE), 'w', encoding='utf-8', newline='\n') as f:
                f.write(text + '\n')
            print('wrote ' + keys.TABLE)
        else:
            print(text)
        return 0
    if a[:1] in (['keys'], ['drift-branches']) and not (keys and drift):
        print('the keys and drift checks are not in this tree (tools/gate/)')
        return 0
    if a[:1] == ['drift-branches']:
        for l in drift.branches(ROOT):
            print(l)
        return 0
    if '--base' in a:
        base = a[a.index('--base') + 1]
    elif '--ci' in a:
        b = os.environ.get('GATE_BASE', '')
        base = b if valid(b) else default_base()
    elif '--hook' in a:
        base = hook_base(sys.stdin.read() if not sys.stdin.isatty() else '')
    else:
        base = default_base()
    if a[:1] == ['checks']:
        fs = checks(None if '--all' in a else base, every='--all' in a)
        for f in fs:
            print('%s/%s %s:%s %s' % (f['check'], f['kind'], f['path'], f['line'], f['msg']))
        print('checks: %d findings' % len(fs))
        return 0
    gate_mode, day = mode()
    res = run(base, build='--no-build' not in a)
    verdict, text = report(res, gate_mode, day)
    os.makedirs(OUT, exist_ok=True)
    with open(os.path.join(OUT, 'report.md'), 'w', encoding='utf-8') as f:
        f.write(text)
    with open(os.path.join(OUT, 'result.json'), 'w', encoding='utf-8') as f:
        json.dump(dict(res, verdict=verdict, mode=gate_mode), f, indent=1)
    print(text)
    if '--ci' in a:
        annotate(res)
        summary = os.environ.get('GITHUB_STEP_SUMMARY')
        if summary:
            with open(summary, 'a', encoding='utf-8') as f:
                f.write(text)
    blocking = gate_mode == 'block'
    if '--hook' in a:
        if verdict != 'PASS' and not blocking:
            print('Robot Gate is in warn mode: the push goes ahead. Read the findings above (build/robot-gate/report.md).')
            return 0
        return 0 if verdict == 'PASS' else 1
    if not res['core_ok']:
        return 1
    return 1 if (blocking and res['flags']) else 0


if __name__ == '__main__':
    sys.exit(main())
