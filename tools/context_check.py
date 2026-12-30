"""Keeps the docs true to the code (CONTEXT.md). python -I tools/context_check.py [check | route <file> | index]"""
import os
import re
import subprocess
import sys
import time

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
TC = 'TeamCode/src/main/java/org/firstinspires/ftc/teamcode'
GUIDES = ['CONTEXT.md', 'ARCHITECTURE.md', 'FTC.md', 'SIMS.md', 'REALITY.md', 'EVOLUTION.md', 'STRATEGY.md', 'MATCH_REVIEW.md', 'LOGS.md', 'AGENTS.md', 'AGENTOPS.md']
NEW_GUIDES = ['CONTEXT.md', 'ARCHITECTURE.md', 'FTC.md', 'SIMS.md', 'REALITY.md', 'EVOLUTION.md', 'STRATEGY.md', 'MATCH_REVIEW.md', 'LOGS.md']
INDEX_START, INDEX_END = '<!-- DOC INDEX START (python -I tools/context_check.py index) -->', '<!-- DOC INDEX END -->'
INDEX_SKIP = ('FtcRobotController/', 'doc/', 'logs/', '.claude/', 'libs/')
KNOWLEDGE = 'evolution'
KNOWLEDGE_BUDGET = 120
ROOT_BUDGET, LOCAL_BUDGET = 150, 60
LEGACY_LONG = ('Vision/README.md', 'SYSTEM_EVOLUTION.md')
NOT_FILES = {'findings.md', 'NAME.md'}  # written by the robot / a template name
NO_MD_OK = ('Tuners/pedro',)  # vendor tuning procedures
ROUTE_STOP = {'teamcode', 'main', 'java', 'firstinspires', 'systems', 'tuners', 'constants', 'testing'}
WIP = TC + '/Testing/WIPTest.java'
# device field -> text that shows WIPTest drives it
WIP_TOKENS = {
    'leftIntakeMotorDeviceName': ['IntakeMotor'], 'rightIntakeMotorDeviceName': ['IntakeMotor'],
    'flywheelMotorDeviceName': ['flywheelMotorDeviceName', 'Flywheel('],
    'blockerServoDeviceName': ['blockerServoDeviceName', 'Blocker('],
    'dropdownLeftServoDeviceName': ['Dropdown('], 'dropdownRightServoDeviceName': ['Dropdown('],
    'fiArmServoDeviceName': ['FIArm('],
    'pinpointDeviceName': ['createFollower('],
    'leftTurretCRServoDeviceName': ['new TurretBase('],
    'rightTurretCRServoDeviceName': ['new TurretBase('],
    'turretEncoderDeviceName': ['new TurretBase('],
}
# devices WIPTest leaves out on purpose: (why, check that must still hold). A skip whose check fails is an ERROR, so a skip can't
# outlive its reason (MISTAKES.md M2: the turret's "not in WIPTest yet" stayed after it was tuned, and Pranav had to ask)
WIP_SKIP = {
    'limelightCameraDeviceName': ('vision not in WIPTest', lambda: not any('limelight' in read(f).lower() for f in code_files('Systems', 'TeleOp') if 'Vision/' not in f)),
}
WIP_REVIEW = 'WIPTEST_REVIEW.md'


def code_files(*subs):
    out = []
    for sub in subs:
        for d, _, files in os.walk(os.path.join(ROOT, TC, sub)):
            out += [os.path.relpath(os.path.join(d, f), ROOT).replace(os.sep, '/') for f in files if f.endswith(('.java', '.kt'))]
    return out


def mechanism_diff_key(mech):
    import hashlib
    # the files themselves, not git's diff text: that came out different in the Stop hook's shell, so a recorded review didn't count
    h = hashlib.sha1()
    for m in sorted(mech):
        path = os.path.join(ROOT, m)
        h.update(m.encode())
        if os.path.isfile(path):
            with open(path, 'rb') as f:
                h.update(f.read().replace(b'\r\n', b'\n'))
    return h.hexdigest()[:12]


def wip_reviewed(key):
    path = os.path.join(ROOT, WIP_REVIEW)
    return os.path.isfile(path) and ('## ' + key) in read(WIP_REVIEW)


def cmd_wip_reviewed(why):
    changed = set(l[3:].strip().strip('"') for l in git('status', '--porcelain').splitlines())
    mech = [c for c in changed if '/Systems/' in c or '/Constants/' in c]
    if not mech:
        sys.exit('no mechanism change to review')
    if len(why.strip()) < 25:
        sys.exit('say why WIPTest still matches the robot after these changes (one real sentence)')
    key = mechanism_diff_key(mech)
    path = os.path.join(ROOT, WIP_REVIEW)
    head = '' if os.path.isfile(path) else '# WIPTEST_REVIEW.md\n\nMechanism changes that left WIPTest as it was, and why (CONTEXT.md duty 1; context_check reads this).\n'
    with open(path, 'a', encoding='utf-8', newline='\n') as f:
        f.write('%s\n## %s\n- %s\n- files: %s\n- why WIPTest still matches: %s\n' % (head, key, time.strftime('%Y-%m-%d'), ', '.join(sorted(os.path.basename(m) for m in mech)), why.strip()))
    print('recorded %s in %s' % (key, WIP_REVIEW))
    return 0


def read(rel):
    with open(os.path.join(ROOT, rel), encoding='utf-8') as f:
        return f.read()


def git(*args):
    try:
        return subprocess.run(['git', '-C', ROOT] + list(args), capture_output=True, text=True).stdout
    except OSError:
        return ''


def local_mds():
    out = []
    for base in (TC, 'docs', 'Sim', 'tuning-data'):
        for d, _, files in os.walk(os.path.join(ROOT, base)):
            if os.sep + 'build' in d or os.sep + 'out' in d:
                continue
            out += [os.path.relpath(os.path.join(d, f), ROOT).replace(os.sep, '/') for f in files if f.endswith('.md')]
    return out


def resolve(target, src, mds):
    target = target.split('#')[0]
    if not target or '://' in target or target in NOT_FILES:
        return True
    for base in (os.path.dirname(src), '', TC, TC + '/Systems', TC + '/Tuners'):
        if os.path.exists(os.path.join(ROOT, base, target)):
            return True
    return '/' not in target and any(m.endswith('/' + target) for m in mds)


def unlearned(warns, errors):
    folder = os.path.join(ROOT, KNOWLEDGE)
    if not os.path.isdir(folder):
        errors.append('missing %s/' % KNOWLEDGE)
        return
    routed = read('EVOLUTION.md')
    for f in sorted(os.listdir(folder)):
        if not f.endswith('.md'):
            continue
        rel = KNOWLEDGE + '/' + f
        text = read(rel)
        if f not in routed:
            warns.append('%s not indexed in EVOLUTION.md' % rel)
        if text.count('\n') > KNOWLEDGE_BUDGET:
            warns.append('%s: %d lines > %d, merge or supersede old lessons' % (rel, text.count('\n'), KNOWLEDGE_BUDGET))
        when = re.search(r'^learned-through: (\d{4}-\d{2}-\d{2})', text, re.M)
        sources = re.search(r'^sources: (.+)$', text, re.M)
        if not when or not sources:
            errors.append('%s needs "learned-through: YYYY-MM-DD" and "sources: dir, dir" lines' % rel)
            continue
        since = time.mktime(time.strptime(when.group(1), '%Y-%m-%d')) + 86400
        for src in [x.strip() for x in sources.group(1).split(',')]:
            path = os.path.join(ROOT, src)
            if not os.path.isdir(path):
                continue
            new = sorted(e for e in os.listdir(path) if os.path.getmtime(os.path.join(path, e)) > since)
            if new:
                warns.append('%s: %d unlearned in %s (%s%s): read them, update the lessons, bump learned-through' % (rel, len(new), src, ', '.join(new[:3]), ' ...' if len(new) > 3 else ''))


def check():
    sys.dont_write_bytecode = True
    sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
    errors, warns = [], []
    mds = local_mds()
    unlearned(warns, errors)
    old, _ = current_index()
    if old is None:
        errors.append('AGENTS.md has no doc index markers')
    elif old != index_text():
        warns.append('AGENTS.md doc index is stale (a md/txt was added, moved or deleted): python -I tools/context_check.py index')
    for g in GUIDES:
        if not os.path.exists(os.path.join(ROOT, g)):
            errors.append('missing guide ' + g)
            continue
        text = read(g)
        for t in re.findall(r'\]\(([^)\s]+)\)', text) + re.findall(r'`([\w./-]+\.md)`', text):
            if '...' not in t and not resolve(t, g, mds):
                errors.append('%s: broken doc link %s' % (g, t))
        n = text.count('\n')
        if g in NEW_GUIDES and n > ROOT_BUDGET:
            warns.append('%s: %d lines > %d, split it' % (g, n, ROOT_BUDGET))
    routed = read('CONTEXT.md') + read('AGENTS.md')
    for md in mds:
        if md.startswith(TC):
            n = read(md).count('\n')
            if n > LOCAL_BUDGET and not md.endswith(LEGACY_LONG):
                warns.append('%s: %d lines > %d' % (md, n, LOCAL_BUDGET))
            if os.path.basename(md) not in routed:
                warns.append('%s is not routed from CONTEXT.md or AGENTS.md' % md)
    for sub in ('Systems', 'Tuners'):
        for d, dirs, files in os.walk(os.path.join(ROOT, TC, sub)):
            code = [f for f in files if f.endswith(('.java', '.kt'))]
            rel = os.path.relpath(d, ROOT).replace(os.sep, '/')
            if d != os.path.join(ROOT, TC, sub) and len(code) >= 3 and not any(f.endswith('.md') for f in files) and not any(x in rel for x in NO_MD_OK):
                warns.append('%s: %d classes, no system md' % (rel, len(code)))
    if os.path.exists(os.path.join(ROOT, WIP)):
        wip = read(WIP)
        for field in re.findall(r'public static String (\w+)\s*=', read(TC + '/Constants/DeviceConstants.java')):
            driven = any(t in wip for t in WIP_TOKENS.get(field, [field]))
            if field in WIP_SKIP:
                why, still = WIP_SKIP[field]
                if driven:
                    warns.append('WIPTest drives %s now: drop its WIP_SKIP entry' % field)
                elif not still():
                    errors.append('WIPTest skips %s ("%s") but that is no longer true: add it to WIPTest (CONTEXT.md duty 1)' % (field, why))
                continue
            if not driven:
                errors.append('WIPTest does not drive %s: add it (CONTEXT.md duty 1), or a WIP_SKIP entry with a reason AND a check that expires' % field)
    else:
        errors.append('missing ' + WIP)
    changed = set(l[3:].strip().strip('"') for l in git('status', '--porcelain').splitlines())
    consts = [c for c in changed if '/Constants/' in c and 'TunedConstants' not in c and '/Autos/' not in c]
    if consts and 'REALITY.md' not in changed:
        warns.append('Constants changed (%s) but REALITY.md not: record any robot-measured value' % ', '.join(os.path.basename(c) for c in consts))
    mech = [c for c in changed if '/Systems/' in c or '/Constants/' in c]
    if mech:
        newest = max(os.path.getmtime(os.path.join(ROOT, m)) for m in mech if os.path.isfile(os.path.join(ROOT, m))) if any(os.path.isfile(os.path.join(ROOT, m)) for m in mech) else 0
        wip_after = os.path.isfile(os.path.join(ROOT, WIP)) and os.path.getmtime(os.path.join(ROOT, WIP)) >= newest
        if not wip_after and not wip_reviewed(mechanism_diff_key(mech)):
            errors.append('mechanism code changed after WIPTest (%s): update WIPTest to match the robot, or record why it still does: python -I tools/context_check.py wiptest-reviewed "<why>" (CONTEXT.md duty 1, MISTAKES.md M2)' % ', '.join(sorted(os.path.basename(m) for m in mech)[:6]))
    import safety_lint  # MISTAKES.md: checks for mistakes that already happened once
    errors += ['safety lint: ' + f for f in safety_lint.findings()]
    #MISTAKES.md M13: auto poses must clear walls, FLOWERS and the FIArm's sweep (tools/auto_clearance.py, CAD-based outline)
    import subprocess
    ac = subprocess.run([sys.executable, '-I', '-B', os.path.join(ROOT, 'tools', 'auto_clearance.py')], capture_output=True, text=True)
    if ac.returncode != 0:
        errors.append('auto clearance: a 2 Tips path or FIArm drop is under 1 in from something it must not touch: python -I tools/auto_clearance.py (MISTAKES.md M13)')
    #MISTAKES.md M15: a Pinpoint setPosition is 3 unchecked I2C writes; one axis kept snapping back and the turret aimed off the field.
    #The follower's localizer must be SoftPoseLocalizer (relocalizing moves a software offset, never writes the Pinpoint)
    dc = open(os.path.join(ROOT, 'TeamCode', 'src', 'main', 'java', 'org', 'firstinspires', 'ftc', 'teamcode', 'Constants', 'DrivetrainConstants.java'), encoding='utf-8').read()
    if 'SoftPoseLocalizer(new PinpointLocalizer' not in dc:
        errors.append('DrivetrainConstants.createFollower must wrap the PinpointLocalizer in SoftPoseLocalizer (MISTAKES.md M15)')
    import test_guard  # TESTING.md: weakened tests need a TEST_LEDGER.md entry
    tg_errors, tg_warns = test_guard.judge(test_guard.check('HEAD', False))
    errors += ['test guard: ' + e for e in tg_errors]
    #pending approvals are the user's to clear, one line: N separate warnings buried the real ones (MISTAKES.md M3)
    pending = len(tg_warns)
    if pending:
        print('note  %d TEST_LEDGER.md entries await the user\'s approval (tell them; agents never approve)' % pending)
    for e in errors:
        print('ERROR ' + e)
    for w in warns:
        print('warn  ' + w)
    print('%d errors, %d warnings' % (len(errors), len(warns)))
    return 1 if errors else 0


def all_docs():
    names = git('ls-files', '--cached', '--others', '--exclude-standard', '--', '*.md', '*.txt').split()
    return sorted(n for n in set(names) if not n.startswith(INDEX_SKIP) and os.path.isfile(os.path.join(ROOT, n)))


def index_text():
    lines = [INDEX_START, '']
    last = None
    for n in all_docs():
        d = os.path.dirname(n) or '(root)'
        if d != last:
            lines.append('- **%s**' % d)
            last = d
        lines.append('  - [%s](./%s)' % (os.path.basename(n), n))
    return '\n'.join(lines + ['', INDEX_END])


def current_index():
    text = read('AGENTS.md')
    if INDEX_START not in text or INDEX_END not in text:
        return None, text
    i, j = text.index(INDEX_START), text.index(INDEX_END) + len(INDEX_END)
    return text[i:j], text


def cmd_index():
    old, text = current_index()
    new = index_text()
    if old is None:
        sys.exit('AGENTS.md has no index markers')
    with open(os.path.join(ROOT, 'AGENTS.md'), 'w', encoding='utf-8', newline='\n') as f:
        f.write(text.replace(old, new))
    print('AGENTS.md index: %d docs' % len(all_docs()))
    return 0


def route(path):
    rel = os.path.relpath(os.path.abspath(path), ROOT).replace(os.sep, '/')
    hits = []
    d = os.path.dirname(rel)
    while d:
        full = os.path.join(ROOT, d)
        if os.path.isdir(full):
            hits += [d + '/' + f for f in sorted(os.listdir(full)) if f.endswith('.md')]
        d = os.path.dirname(d)
    words = set(w.lower() for w in re.split(r'[/._]', rel) if len(w) > 3) - ROUTE_STOP
    for row in read('CONTEXT.md').splitlines():
        cols = row.split('|')
        if row.startswith('|') and len(cols) > 2 and any(w in cols[1].lower() for w in words):
            hits.append('CONTEXT row: ' + cols[1].strip() + ' -> ' + cols[2].strip())
    print('\n'.join(hits) if hits else 'no local md: ARCHITECTURE.md + AGENTS.md')
    return 0


if __name__ == '__main__':
    a = sys.argv[1:]
    sys.exit(route(a[1]) if a[:1] == ['route'] and len(a) > 1 else cmd_index() if a[:1] == ['index'] else cmd_wip_reviewed(' '.join(a[1:])) if a[:1] == ['wiptest-reviewed'] else check())
