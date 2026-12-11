"""signs: a direction, sign or home value that changes needs a calibration line naming what depends on it (about 11 flips in
the history; M9: a home change left its calibration stale); drive directions are defined once, and copies that disagree
with Pedro's constants are flagged (they disagreed from b174773 to 8bd52e9).

A calibration line, in a commit message of the push or in any file it adds to:
  calibration: <NAME> <old> -> <new>; depends: <what reads it>; evidence: <run, log or measurement>
"""
import re

from gate.common import TEAM, finding, line_of, strip_comments

CONST = re.compile(r'\b([A-Z][A-Z0-9_]*(?:_DIRECTION|_SIGN|HOME[A-Z0-9_]*))\s*=\s*([^;]+);')
FIELD = re.compile(r'\b([a-z]\w*Direction)\s*=\s*([^;=][^;]*);')
SET = re.compile(r'\b(?:\w+\.)*(\w*Direction)\.set\(([^;]+)\);')
SETDIR = re.compile(r'([\w\[\]]+)\.setDirection\(([^;]+)\);')
DRIVE = {'leftFront': 'lf', 'rightFront': 'rf', 'leftBack': 'lb', 'rightBack': 'rb'}
PEDRO = {'frontLeft': 'lf', 'frontRight': 'rf', 'backLeft': 'lb', 'backRight': 'rb'}


def norm(v):
    v = re.sub(r'\s+', '', v)
    m = re.match(r'^(?:\w+\.)*(FORWARD|REVERSE|REVERSED)$', v)
    return m.group(1) if m else v


def defs(src):
    """{key: [(line, value)]} for every sign or direction definition in 1 file."""
    out = {}
    for pat in (CONST, FIELD, SET, SETDIR):
        for m in pat.finditer(src):
            line = src[src.rfind('\n', 0, m.start()) + 1:src.find('\n', m.start())]
            if '//' in line and line.strip().startswith('//'):
                continue
            out.setdefault(m.group(1), []).append((line_of(src, m.start()), norm(m.group(2))))
    return out


def calibrated(name, texts):
    bare = name.split('.')[-1]
    for t in texts:
        for l in t.split('\n'):
            if 'calibration:' in l and 'depends:' in l and bare in l:
                return True
    return False


def change(base_tree, head_tree, msgs, added):
    if base_tree is None:
        return []
    out = []
    texts = [msgs, '\n'.join(added)]
    for p in head_tree.files(TEAM):
        new = head_tree.read(p) or ''
        old = base_tree.read(p)
        if old is None:
            continue
        a, b = defs(old), defs(new)
        for k, rows in b.items():
            was = a.get(k)
            if not was or len(was) != len(rows):
                continue
            for (n, v), (_, w) in zip(rows, was):
                if v != w and not calibrated(k, texts):
                    out.append(finding('signs', 'flip', p, n, '%s %s -> %s with no calibration line (calibration: %s ...; depends: ...; evidence: ...)' % (k, w, v, k)))
    return out


def drive_sets(src):
    """{device: direction} a file sets on the drive motors, or None when it sets none."""
    order = [DRIVE[m.group(1)] for m in re.finditer(r'DeviceConstants\.(leftFront|rightFront|leftBack|rightBack)MotorDeviceName', src)]
    found = {}
    code = '\n'.join(strip_comments(l) for l in src.split('\n'))
    for m in re.finditer(r'\bc\.(frontLeft|frontRight|backLeft|backRight)Direction\.set\(([^;]+)\);', code):
        found[PEDRO[m.group(1)]] = norm(m.group(2))
    for m in SETDIR.finditer(code):
        r = m.group(1)
        idx = re.match(r'^motors\[(\d)\]$', r)
        named = re.match(r'^(left|right)_?(front|back)$', r, re.I)
        if idx and len(order) >= 4 and int(idx.group(1)) < 4:
            found[order[int(idx.group(1))]] = norm(m.group(2))
        elif named:
            found[DRIVE[named.group(1).lower() + named.group(2).capitalize()]] = norm(m.group(2))
    found = {d: v for d, v in found.items() if v in ('FORWARD', 'REVERSE')}
    if not found:
        return None
    for d in DRIVE.values():
        found.setdefault(d, 'FORWARD')
    return found


def static(tree):
    out = []
    places = {}
    for p in tree.files(TEAM):
        s = drive_sets(tree.read(p) or '')
        if s:
            places[p] = s
    pedro = [p for p in places if p.endswith('DrivetrainConstants.java')]
    if len(places) > 1:
        out.append(finding('signs', 'defined_twice', sorted(places)[0], 0, 'drive motor directions are set in %d files (%s): define them once' % (len(places), ', '.join(sorted(q.split('/')[-1] for q in places)))))
    if pedro:
        ref = places[pedro[0]]
        for p, s in sorted(places.items()):
            bad = [d for d in sorted(s) if s[d] != ref[d]]
            if p != pedro[0] and bad:
                out.append(finding('signs', 'disagree', p, 0, 'drive directions disagree with Pedro\'s DrivetrainConstants for %s' % ', '.join('%s %s vs %s' % (d, s[d], ref[d]) for d in bad)))
    return out
