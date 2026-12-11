"""names: every hardwareMap name the code uses resolves in the committed robot config (tools/gate/robot_config.json)
with a type that fits; blank and shared names are flagged; a name changed in code without the config changing in the
same push is flagged (8 commits renamed devices: flywheel -> shooter, turretEncoder -> lf, ...)."""
import json
import re

from gate.common import TEAM, finding, line_of

CONFIG = 'tools/gate/robot_config.json'
FIELD = re.compile(r'(?:public|private|protected)?\s*static\s+(?:final\s+)?String\s+(\w*(?:DeviceName|DEVICE_NAME)\w*)\s*=\s*"([^"]*)"')
LITERAL = re.compile(r'hardwareMap(?:\.\w+)?\.get\(\s*(?:\w+\.class\s*,\s*)?"([^"]*)"|new\s+Monitored\w+\(\s*hardwareMap\s*,\s*"([^"]*)"')
FITS = {'motor': {'motor'}, 'encoder': {'motor', 'encoder'}, 'servo': {'servo'}, 'crservo': {'crservo'},
        'pinpoint': {'pinpoint'}, 'limelight': {'limelight'}, 'unknown': None}


def usage_type(field):
    f = field.lower()
    if 'crservo' in f:
        return 'crservo'
    if 'servo' in f:
        return 'servo'
    if 'encoder' in f:
        return 'encoder'
    if 'motor' in f:
        return 'motor'
    if 'pinpoint' in f:
        return 'pinpoint'
    if 'camera' in f or 'limelight' in f:
        return 'limelight'
    return 'unknown'


def uses(tree):
    """[(path, line, field or None, name, type)] for every hardware name in TeamCode."""
    out = []
    for p in tree.files(TEAM):
        src = tree.read(p) or ''
        for m in FIELD.finditer(src):
            out.append((p, line_of(src, m.start()), m.group(1), m.group(2), usage_type(m.group(1))))
        for m in LITERAL.finditer(src):
            out.append((p, line_of(src, m.start()), None, m.group(1) or m.group(2) or '', 'unknown'))
    return out


def config(tree):
    text = tree.read(CONFIG)
    if text is None:
        return None
    return json.loads(text)


def static(tree):
    out = []
    cfg = config(tree)
    found = uses(tree)
    if cfg is None:
        out.append(finding('names', 'no_config', CONFIG, 0, 'no committed robot config: hardware names are unchecked'))
        devices, shared = {}, {}
    else:
        devices = {d['name']: d for d in cfg.get('devices', [])}
        shared = cfg.get('shared', {})
    by_name = {}
    for p, n, field, name, kind in found:
        who = field or 'a literal'
        if name == '':
            out.append(finding('names', 'blank', p, n, '%s is a blank hardware name: the OpMode fails at init' % who))
            continue
        by_name.setdefault(name, set()).add((field, kind))
        if cfg is None:
            continue
        if name not in devices:
            out.append(finding('names', 'unknown_name', p, n, '%s = "%s" is not in the robot config' % (who, name)))
            continue
        fits = FITS.get(kind)
        if fits is not None and devices[name].get('type') not in fits:
            out.append(finding('names', 'type', p, n, '%s = "%s" is used as a %s but the robot config says %s' % (who, name, kind, devices[name].get('type'))))
    for name, users in sorted(by_name.items()):
        fields = sorted(f for f, _ in users if f)
        kinds = {k for _, k in users if k != 'unknown'}
        if len(set(fields)) > 1 and len(kinds) > 1 and name not in shared:
            out.append(finding('names', 'shared', CONFIG, 0, '"%s" is shared by %s (%s) and the robot config does not say why' % (name, ', '.join(fields), ', '.join(sorted(kinds)))))
    if cfg is not None:
        used = set(by_name)
        for name in sorted(devices):
            if name not in used:
                out.append(finding('names', 'unused', CONFIG, 0, 'robot config device "%s" is used by no code (renamed or removed?)' % name))
    return out


def change(base_tree, head_tree, changed):
    """A device name changed in code while the robot config did not change in the same push."""
    if base_tree is None:
        return []
    before = {(p, f): v for p, _, f, v, _ in uses(base_tree) if f}
    out = []
    for p, n, f, v, _ in uses(head_tree):
        if f and (p, f) in before and before[(p, f)] != v and CONFIG not in changed:
            out.append(finding('names', 'rename', p, n, '%s renamed "%s" -> "%s": change the robot config (and the Control Hub) in the same push' % (f, before[(p, f)], v)))
    return out
