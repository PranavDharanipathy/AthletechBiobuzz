"""drift: a tuned value changes only with a tuning run behind it; the generated TunedConstants and hand-kept constants of
the same name agree (FLYWHEEL_VOLTAGE_SAMPLE_PERIOD 0.026 vs 0.02 s, ef48e65); a hand edit of the generated file is
flagged (10 commits did it; M5: a by-eye 44.67 over the exact 44.44 ticks/deg). `branches` lists what open branches
hold that main does not (the power vs volts fix on 2144ebc, the old strafe-pod direction on v2shooter)."""
import re

from gate.common import TEAM, finding, git, line_of, Tree
from gate import signs

TUNED = TEAM + '/Constants/TunedConstants.java'
CONSTS = TEAM + '/Constants/'
NUM = re.compile(r'public\s+static\s+(?:final\s+)?(?:double|float|int|long)\s+(\w+)\s*=\s*(-?[\d.]+(?:[eE][-+]?\d+)?)[dDfFlL]?\s*;')
STR = re.compile(r'public\s+static\s+(?:final\s+)?String\s+(\w+)\s*=\s*"([^"]*)"\s*;')
RUN = re.compile(r'\b\d{8}-\d{6}\b')
TOLERANCE = {'TURRET_TICKS_PER_DEGREE': 0.02}


def numbers(src):
    return {m.group(1): (float(m.group(2)), line_of(src, m.start())) for m in NUM.finditer(src or '')}


def static(tree):
    out = []
    tuned = numbers(tree.read(TUNED))
    for p in tree.files(CONSTS):
        if p == TUNED:
            continue
        for name, (v, n) in numbers(tree.read(p)).items():
            if name in tuned and abs(tuned[name][0] - v) > 1e-12:
                out.append(finding('drift', 'disagree', p, n, '%s = %g here but %g in the generated TunedConstants: 1 source, 1 value' % (name, v, tuned[name][0])))
    return out


def change(base_tree, head_tree, msgs, added):
    if base_tree is None:
        return []
    out = []
    old_src, new_src = base_tree.read(TUNED), head_tree.read(TUNED)
    if old_src is not None and new_src is not None:
        a, b = numbers(old_src), numbers(new_src)
        sa = dict(STR.findall(old_src))
        sb = dict(STR.findall(new_src))
        provenance = [k for k in sb if k == 'SESSIONS' or 'CALIBRATION' in k or 'AUTOTUNE' in k or k.startswith('TUNE_LOOP')]
        new_run = any(sa.get(k) != sb.get(k) for k in provenance)
        for name, (v, n) in sorted(b.items()):
            if name not in a or abs(a[name][0] - v) < 1e-12 or new_run:
                continue
            msg = 'TunedConstants.%s %g -> %g with no new tuning run (SESSIONS, *_CALIBRATION, *_AUTOTUNE unchanged): the generated file was edited by hand' % (name, a[name][0], v)
            tol = TOLERANCE.get(name)
            if tol and a[name][0] and abs(v - a[name][0]) / abs(a[name][0]) < tol:
                msg += '; the change is inside its %d%% measurement tolerance (MISTAKES.md M5)' % round(tol * 100)
            out.append(finding('drift', 'hand_edit', TUNED, n, msg))
    runs = bool(RUN.search(msgs)) or any(RUN.search(l) for l in added)
    for p in head_tree.files(CONSTS):
        if p == TUNED or not p.endswith('Constants.java'):
            continue
        old = base_tree.read(p)
        if old is None:
            continue
        a, b = numbers(old), numbers(head_tree.read(p))
        moved = [(k, a[k][0], v, n) for k, (v, n) in b.items() if k in a and abs(a[k][0] - v) > 1e-12]
        if moved and not runs:
            names = ', '.join('%s %g -> %g' % (k, x, y) for k, x, y, _ in moved[:4]) + (' and %d more' % (len(moved) - 4) if len(moved) > 4 else '')
            out.append(finding('drift', 'no_run_id', p, moved[0][3], '%d tuned value(s) changed with no run id (yyyymmdd-hhmmss) in the commit message or the changed lines: %s' % (len(moved), names)))
    return out


def branches(root, main='origin/main'):
    """Report lines: per open branch, the constants, signs and device names that differ from main."""
    refs = [r.strip() for r in git(root, 'for-each-ref', '--format=%(refname:short)', 'refs/remotes/origin').stdout.split('\n')]
    refs = [r for r in refs if r and r not in (main, 'origin/HEAD', 'origin')]
    base = Tree(root, main)
    lines = []
    for r in refs:
        t = Tree(root, r)
        ahead = git(root, 'rev-list', '--count', '%s..%s' % (main, r)).stdout.strip()
        rows = []
        for p in sorted(set(t.files(CONSTS)) & set(base.files(CONSTS))):
            a, b = numbers(base.read(p)), numbers(t.read(p))
            for k in sorted(set(a) & set(b)):
                if abs(a[k][0] - b[k][0]) > 1e-12:
                    rows.append('  const %s.%s: main %g, branch %g' % (p.split('/')[-1][:-5], k, a[k][0], b[k][0]))
        for p in sorted(set(t.files(TEAM)) & set(base.files(TEAM))):
            a, b = signs.defs(base.read(p) or ''), signs.defs(t.read(p) or '')
            for k in sorted(set(a) & set(b)):
                if [v for _, v in a[k]] != [v for _, v in b[k]]:
                    rows.append('  sign %s %s: main %s, branch %s' % (p.split('/')[-1], k, [v for _, v in a[k]], [v for _, v in b[k]]))
        from gate import names
        mine = {n for _, _, _, n, _ in names.uses(base)}
        theirs = {n for _, _, _, n, _ in names.uses(t)}
        for n in sorted(theirs - mine):
            rows.append('  name "%s" only on the branch' % n)
        lines.append('%s (%s commits not on main): %d differences' % (r, ahead, len(rows)))
        lines.extend(rows)
    return lines
