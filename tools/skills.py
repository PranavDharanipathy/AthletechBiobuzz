"""Claude Code skills in .claude/skills: list, lint, test, and switch them on/off (.claude/skills/README.md).

  python -I tools/skills.py list              name, listing chars, body tokens, paths, fork, on/off
  python -I tools/skills.py check             lint every skill (exit 1 on ERROR)
  python -I tools/skills.py test              run every skill's scripts/test_*.py
  python -I tools/skills.py off NAME|GROUP..  move to .claude/skills-off (out of the listing, never loads)
  python -I tools/skills.py on NAME|GROUP..   move back
  python -I tools/skills.py focus GROUP..     only CORE + these groups on
  python -I tools/skills.py all               everything on
Groups: electrical, control, libs, ftc, core.
"""
import os
import re
import shutil
import subprocess
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
ON = os.path.join(ROOT, '.claude', 'skills')
OFF = os.path.join(ROOT, '.claude', 'skills-off')
DESC_CAP = 1536
BODY_TOKENS = 5000
LISTING_CHARS = 12000
GROUPS = {
    'core': ['robustness-audit', 'log-power-analysis', 'ftc-code-review', 'ftc-diagnostics'],
    'electrical': ['power-budget', 'electrical-transients', 'motor-actuator-models', 'log-power-analysis'],
    'control': ['control-theory', 'controller-tuning', 'prediction-estimation', 'loop-timing-dt', 'vibration-noise', 'robustness-audit'],
    'libs': ['pedro-pathing', 'pinpoint', 'limelight', 'ftc-dashboard'],
}
BANNED = [
    (r'dev\.nextftc:ftc', 'NextFTC v1'),
    (r'dev\.nextftc\.extensions:pedro', 'NextFTC Pedro extension'),
    (r'com\.pedropathing:ftc', 'Pedro 2 artifact'),
    (r'com\.acmerobotics\.dashboard:dashboard', 'stock FTC Dashboard'),
]
WARN_WORDS = re.compile(r'never|not |don\'t|banned|absent|wrong|instead|only', re.I)


def skill_dirs(base):
    if not os.path.isdir(base):
        return []
    return sorted(d for d in os.listdir(base) if os.path.isfile(os.path.join(base, d, 'SKILL.md')))


def groups():
    g = dict(GROUPS)
    g['ftc'] = [d for d in skill_dirs(ON) + skill_dirs(OFF) if d.startswith('ftc-')]
    return g


def parse(path):
    text = open(path, encoding='utf-8').read()
    m = re.match(r'---\r?\n(.*?)\r?\n---\r?\n', text, re.S)
    if not m:
        return None, text
    meta = {}
    key = None
    for line in m.group(1).splitlines():
        km = re.match(r'([A-Za-z_-]+):\s*(.*)$', line)
        if km and not line.startswith(' '):
            key = km.group(1)
            meta[key] = km.group(2).strip()
        elif key:
            meta[key] += ' ' + line.strip()
    return meta, text[m.end():]


def tokens(text):
    return len(text) // 4


def listing_chars(meta):
    return len(meta.get('description', '')) + len(meta.get('when_to_use', ''))


def cmd_list(_):
    total = 0
    rows = [(d, ON, 'on') for d in skill_dirs(ON)] + [(d, OFF, 'off') for d in skill_dirs(OFF)]
    print('%-30s %4s %6s %6s %-5s %s' % ('skill', 'on', 'list', 'body', 'fork', 'paths'))
    for d, base, state in rows:
        meta, body = parse(os.path.join(base, d, 'SKILL.md'))
        meta = meta or {}
        chars = listing_chars(meta)
        if state == 'on' and meta.get('disable-model-invocation', '') != 'true':
            total += chars
        print('%-30s %4s %6d %6d %-5s %s' % (d, state, chars, tokens(body), 'fork' if meta.get('context') == 'fork' else '',
                                             meta.get('paths', '')[:50]))
    print('listing: %d chars on (~%d tokens, kept every turn); bodies load only when a skill is used' % (total, total // 4))
    return 0


def check_one(base, d, errors, warns):
    path = os.path.join(base, d, 'SKILL.md')
    meta, body = parse(path)
    where = os.path.relpath(path, ROOT).replace('\\', '/')
    if meta is None:
        errors.append(where + ': no frontmatter')
        return 0
    if meta.get('name', d) != d:
        errors.append('%s: name %r != folder %r' % (where, meta.get('name'), d))
    if not re.match(r'^[a-z0-9-]{1,64}$', d):
        errors.append(where + ': folder name must be lowercase letters, digits, hyphens')
    if not meta.get('description'):
        errors.append(where + ': no description')
    chars = listing_chars(meta)
    if chars > DESC_CAP:
        errors.append('%s: description + when_to_use %d chars > %d (cut off in the listing)' % (where, chars, DESC_CAP))
    if tokens(body) > BODY_TOKENS:
        warns.append('%s: body ~%d tokens > %d: move detail to references/' % (where, tokens(body), BODY_TOKENS))
    if meta.get('context') == 'fork' and '$ARGUMENTS' not in body:
        warns.append(where + ': forked skill without $ARGUMENTS gets no task')
    for root, _, files in os.walk(os.path.join(base, d)):
        for f in files:
            if not f.endswith(('.md', '.py', '.java', '.kt', '.gradle')):
                continue
            fp = os.path.join(root, f)
            rel = os.path.relpath(fp, ROOT).replace('\\', '/')
            lines = open(fp, encoding='utf-8', errors='replace').read().splitlines()
            for n, line in enumerate(lines, 1):
                near = ' '.join(lines[max(0, n - 2):n + 1])
                for pat, what in BANNED:
                    if re.search(pat, line) and not WARN_WORDS.search(near):
                        errors.append('%s:%d: %s (%s) recommended, banned in this repo (AGENTS.md)' % (rel, n, what, pat))
    for link in re.findall(r'\]\(([^)#]+)\)', body):
        if '://' in link:
            continue
        if not os.path.exists(os.path.join(base, d, link)):
            errors.append('%s: broken link %s' % (where, link))
    for ref in re.findall(r'(?:scripts|references)/[\w./-]+\.(?:py|md)', body):
        if not os.path.exists(os.path.join(base, d, ref)) and not os.path.exists(os.path.join(ROOT, ref)):
            if not any(os.path.exists(os.path.join(base, o, ref)) for o in skill_dirs(base)):
                warns.append('%s: mentions %s, not found in the skill' % (where, ref))
    return chars if meta.get('disable-model-invocation', '') != 'true' else 0


def cmd_check(_):
    errors = []
    warns = []
    total = 0
    for d in skill_dirs(ON):
        total += check_one(ON, d, errors, warns)
    if total > LISTING_CHARS:
        warns.append('listing %d chars > %d: trim descriptions or turn groups off' % (total, LISTING_CHARS))
    off = skill_dirs(OFF)
    if off:
        warns.append('off now (python -I tools/skills.py all before committing): ' + ', '.join(off))
    for w in warns:
        print('WARN  ' + w)
    for e in errors:
        print('ERROR ' + e)
    print('skills: %d on, %d off, listing %d chars, %d errors, %d warnings' % (len(skill_dirs(ON)), len(off), total, len(errors), len(warns)))
    return 1 if errors else 0


def cmd_test(_):
    failed = 0
    ran = 0
    for base in (ON, OFF):
        for d in skill_dirs(base):
            sd = os.path.join(base, d, 'scripts')
            if not os.path.isdir(sd):
                continue
            for f in sorted(os.listdir(sd)):
                if f.startswith('test_') and f.endswith('.py'):
                    ran += 1
                    r = subprocess.run([sys.executable, '-I', os.path.join(sd, f)], capture_output=True, text=True)
                    tail = (r.stderr or r.stdout).strip().splitlines()
                    line = [t for t in tail if t.startswith('Ran ')]
                    print('%-4s %s/%s  %s' % ('ok' if r.returncode == 0 else 'FAIL', d, f, line[0] if line else ''))
                    if r.returncode != 0:
                        failed += 1
                        print('\n'.join(tail[-15:]))
    print('%d test files, %d failed' % (ran, failed))
    return 1 if failed else 0


def expand(names):
    g = groups()
    out = []
    for n in names:
        out += g.get(n, [n])
    return sorted(set(out))


def move(names, src, dst):
    os.makedirs(dst, exist_ok=True)
    for n in expand(names):
        s = os.path.join(src, n)
        if os.path.isdir(s):
            shutil.move(s, os.path.join(dst, n))
            print('%s -> %s' % (n, os.path.basename(dst)))
        elif not os.path.isdir(os.path.join(dst, n)):
            print('no skill ' + n)
    if os.path.isdir(OFF) and not os.listdir(OFF):
        os.rmdir(OFF)
    return 0


def cmd_focus(names):
    keep = set(expand(names) + GROUPS['core'])
    move([d for d in skill_dirs(OFF) if d in keep], OFF, ON)
    return move([d for d in skill_dirs(ON) if d not in keep], ON, OFF)


def main(argv):
    if not argv or argv[0] in ('-h', '--help'):
        print(__doc__)
        return 0
    cmd, rest = argv[0], argv[1:]
    if cmd == 'list':
        return cmd_list(rest)
    if cmd == 'check':
        return cmd_check(rest)
    if cmd == 'test':
        return cmd_test(rest)
    if cmd == 'off':
        return move(rest, ON, OFF)
    if cmd == 'on':
        return move(rest, OFF, ON)
    if cmd == 'focus':
        return cmd_focus(rest)
    if cmd == 'all':
        return move(skill_dirs(OFF), OFF, ON)
    print(__doc__)
    return 2


if __name__ == '__main__':
    sys.exit(main(sys.argv[1:]))
