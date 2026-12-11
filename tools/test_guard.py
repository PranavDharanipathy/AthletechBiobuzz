#!/usr/bin/env python3
"""Test integrity guard (TESTING.md). Finds every way a test change could make a test easier to pass, against a base commit,
and demands a TEST_LEDGER.md entry for each one.

  python -I tools/test_guard.py                 check the working tree against HEAD (exit 1 if any finding has no ledger entry)
  python -I tools/test_guard.py --staged        check what is staged (the pre-commit hook)
  python -I tools/test_guard.py --base REV      check against another commit
  python -I tools/test_guard.py install-hook    install the git pre-commit hook (tools/hooks/pre-commit)

Findings (key -> what it means):
  PATH                         test file deleted
  PATH::METHOD                 @Test removed, fewer asserts, an assert line changed/removed, numbers changed, @Ignore/Assume/catch
                               added, or a field of the code under test set inside an existing test
  PATH::helper:NAME            a shared helper/field of the test class changed (it moves every test that uses it)
A ledger entry "## KEY" with "approved: pending" is a warning (tell the user); no entry is an error. Only the user approves.
"""
import difflib
import os
import re
import shutil
import subprocess
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
TEST_DIRS = ('Sim/src/test/', 'TeamCode/src/test/')
LEDGER = 'TEST_LEDGER.md'
HOOK = 'tools/hooks/pre-commit'

METHOD = re.compile(r'^\s*(?:(?:public|private|protected|static|final|synchronized)\s+)*[\w<>\[\],.? ]+\s+(\w+)\s*\([^;{]*\)\s*(?:throws\s+[\w.,\s]+)?\{\s*$')
ASSERT = re.compile(r'\bassert\w*\s*\(|\bfail\s*\(')
NUMBER = re.compile(r'(?<![\w.])-?\d+(?:\.\d+)?(?:[eE][-+]?\d+)?[dDfFlL]?')
OVERRIDE = re.compile(r'\b[a-z]\w*(?:\.\w+)+\s*(?:[-+*/]?=)(?!=)')
ESCAPES = (('@Ignore', '@Ignore added'), ('Assume.', 'Assume added (the test can skip itself)'), ('catch (', 'catch added (can swallow a failure)'))


def git(*args):
    return subprocess.run(['git'] + list(args), cwd=ROOT, capture_output=True, text=True, encoding='utf-8', errors='replace')


def is_test(path):
    return path.endswith('.java') and path.startswith(TEST_DIRS)


def files_at(rev):
    out = git('ls-tree', '-r', '--name-only', rev).stdout.split('\n')
    return {p for p in out if is_test(p)}


def files_now(staged):
    if staged:
        return {p for p in git('ls-files').stdout.split('\n') if is_test(p)}
    found = set()
    for d in TEST_DIRS:
        for dirpath, _, names in os.walk(os.path.join(ROOT, d)):
            for n in names:
                p = os.path.relpath(os.path.join(dirpath, n), ROOT).replace('\\', '/')
                if is_test(p):
                    found.add(p)
    return found


def text_at(rev, path):
    r = git('show', '%s:%s' % (rev, path))
    return r.stdout if r.returncode == 0 else None


def text_now(path, staged):
    if staged:
        return text_at('', path)
    full = os.path.join(ROOT, path)
    return open(full, encoding='utf-8', errors='replace').read() if os.path.isfile(full) else None


def strip_strings(line):
    return re.sub(r'"(?:\\.|[^"\\])*"', '""', re.sub(r"'(?:\\.|[^'\\])'", "''", line))


def members(src):
    """name -> (is_test, body lines) for methods; name -> line for fields. Top level of each class only is enough here."""
    lines = src.split('\n')
    out = {}
    i = 0
    while i < len(lines):
        line = lines[i]
        m = METHOD.match(strip_strings(line))
        if m and not re.match(r'^\s*(if|for|while|switch|catch|else|try|do|return|new)\b', line):
            name = m.group(1)
            before = ' '.join(lines[max(0, i - 3):i])
            depth, j, body = 0, i, []
            while j < len(lines):
                s = strip_strings(lines[j].split('//')[0])
                depth += s.count('{') - s.count('}')
                body.append(lines[j].strip())
                if depth <= 0 and j > i:
                    break
                if depth <= 0 and j == i and '{' in s:
                    break
                j += 1
            key = name
            n = 2
            while key in out:
                key = '%s#%d' % (name, n)
                n += 1
            out[key] = ('@Test' in before, body)
            i = j + 1
            continue
        for name, decl in fields(line):
            out['field:' + name] = (False, [decl])
        i += 1
    return out


def split_top(s):
    parts, depth, cur = [], 0, ''
    for ch in s:
        if ch in '([{<':
            depth += 1
        elif ch in ')]}>':
            depth -= 1
        if ch == ',' and depth == 0:
            parts.append(cur)
            cur = ''
        else:
            cur += ch
    parts.append(cur)
    return parts


def fields(line):
    """every name a field declaration line declares, each with its own type + initializer, so adding a name to a line
    doesn't count as changing the others"""
    code = strip_strings(line.split('//')[0]).strip()
    #called only at member level (method bodies are consumed first), so modifiers are optional: nested model classes have none
    m = re.match(r'^((?:(?:public|private|protected|static|final)\s+)*[A-Za-z_][\w<>\[\],.? ]*?[\w>\]])\s+(\w+\s*(?:=|,|;).*)$', code)
    if not m or not code.endswith(';') or '(' in code.split('=')[0] or m.group(1).split()[-1] in ('return', 'package', 'import', 'throw'):
        return []
    out = []
    for piece in split_top(m.group(2).rstrip(';')):
        n = re.match(r'\s*(\w+)\s*(?:=\s*(.*))?$', piece)
        if n:
            out.append((n.group(1), '%s %s = %s' % (m.group(1), n.group(1), (n.group(2) or '').strip())))
    return out


def method_findings(path, name, old, new):
    found = []
    old_asserts = sum(len(ASSERT.findall(l)) for l in old)
    new_asserts = sum(len(ASSERT.findall(l)) for l in new)
    if new_asserts < old_asserts:
        found.append('fewer asserts (%d -> %d)' % (old_asserts, new_asserts))
    new_set = set(new)
    for l in old:
        if ASSERT.search(l) and l not in new_set:
            found.append('assert changed or removed: %s' % l[:140])
    sm = difflib.SequenceMatcher(a=old, b=new, autojunk=False)
    for op, a1, a2, b1, b2 in sm.get_opcodes():
        if op in ('replace', 'insert'):
            added = new[b1:b2]
            removed = old[a1:a2] if op == 'replace' else []
            for r_line, a_line in zip(removed, added):
                if r_line != a_line and NUMBER.sub('#', r_line) == NUMBER.sub('#', a_line) and not ASSERT.search(r_line):
                    found.append('numbers changed: %s  ->  %s' % (r_line[:90], a_line[:90]))
            for a_line in added:
                code = strip_strings(a_line.split('//')[0])
                for token, what in ESCAPES:
                    if token in code:
                        found.append(what + ': ' + a_line[:120])
                if OVERRIDE.search(code) and not re.match(r'^\s*(?:final\s+)?[\w<>\[\],.? ]+\s+\w+\s*=', code):
                    found.append('existing test now sets a field: ' + a_line[:120])
    return found


def check(base, staged):
    findings = {}
    old_files, new_files = files_at(base), files_now(staged)
    for path in sorted(old_files | new_files):
        old_src = text_at(base, path) if path in old_files else None
        new_src = text_now(path, staged) if path in new_files else None
        if old_src is None:
            continue
        if new_src is None:
            findings[path] = ['test file deleted']
            continue
        if old_src == new_src:
            continue
        old_m, new_m = members(old_src), members(new_src)
        for name, (was_test, old_body) in old_m.items():
            if name not in new_m:
                if was_test:
                    findings['%s::%s' % (path, name)] = ['@Test removed']
                else:
                    findings['%s::helper:%s' % (path, name)] = ['helper removed']
                continue
            is_test_now, new_body = new_m[name]
            if old_body == new_body:
                continue
            if was_test:
                f = method_findings(path, name, old_body, new_body)
                if was_test and not is_test_now:
                    f.insert(0, '@Test annotation removed')
                if f:
                    findings['%s::%s' % (path, name)] = f
            else:
                findings['%s::helper:%s' % (path, name)] = ['helper changed (every test using it moves): %d -> %d lines' % (len(old_body), len(new_body))]
    return findings


def ledger():
    path = os.path.join(ROOT, LEDGER)
    entries = {}
    if not os.path.isfile(path):
        return entries
    key = None
    for line in open(path, encoding='utf-8').read().split('\n'):
        if line.startswith('## '):
            key = line[3:].strip().strip('`')
            entries[key] = ''
        elif key is not None:
            entries[key] += line + '\n'
    return entries


def judge(findings):
    entries = ledger()
    errors, warns = [], []
    for key, what in sorted(findings.items()):
        e = entries.get(key)
        if e is None:
            errors.append('%s: %s. No %s entry: undo it, or add "## %s" (change, why, evidence, approved: pending) and tell the user' % (key, '; '.join(what[:3]) + (' (+%d more)' % (len(what) - 3) if len(what) > 3 else ''), LEDGER, key))
            continue
        missing = [f for f in ('change:', 'why:', 'evidence:', 'approved:') if f not in e]
        if missing:
            errors.append('%s: %s entry lacks %s' % (key, LEDGER, ', '.join(missing)))
        elif re.search(r'approved:\s*pending', e):
            warns.append('%s: weakened test awaiting the user\'s approval (%s)' % (key, LEDGER))
    return errors, warns


def install_hook():
    src = os.path.join(ROOT, HOOK)
    hooks = git('rev-parse', '--git-path', 'hooks').stdout.strip()
    dst_dir = hooks if os.path.isabs(hooks) else os.path.join(ROOT, hooks)
    os.makedirs(dst_dir, exist_ok=True)
    dst = os.path.join(dst_dir, 'pre-commit')
    if os.path.isfile(dst) and open(dst, encoding='utf-8', errors='replace').read() != open(src, encoding='utf-8').read():
        sys.exit('%s exists and differs: merge it with %s by hand' % (dst, HOOK))
    shutil.copyfile(src, dst)
    os.chmod(dst, 0o755)
    print('installed ' + dst)


def main():
    a = sys.argv[1:]
    if a[:1] == ['install-hook']:
        install_hook()
        return 0
    staged = '--staged' in a
    base = a[a.index('--base') + 1] if '--base' in a else 'HEAD'
    errors, warns = judge(check(base, staged))
    for w in warns:
        print('warn  ' + w)
    for e in errors:
        print('ERROR ' + e)
    print('test guard: %d errors, %d warnings (TESTING.md)' % (len(errors), len(warns)))
    return 1 if errors else 0


if __name__ == '__main__':
    sys.exit(main())
