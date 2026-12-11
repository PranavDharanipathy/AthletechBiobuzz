"""Shared helpers for the Robot Gate checks: read a tree (the working tree or a git commit), git calls, findings."""
import os
import re
import subprocess

TEAM = 'TeamCode/src/main/java/org/firstinspires/ftc/teamcode'
TESTS = ('Sim/src/test/', 'TeamCode/src/test/')
SKIP_DIRS = {'build', '.gradle', '.git', '.idea', 'logs', 'tuning-data', 'node_modules', 'out'}


def git(root, *args):
    return subprocess.run(['git', '-C', root] + list(args), capture_output=True, text=True, encoding='utf-8', errors='replace')


class Tree:
    """Files of 1 version: rev None = the working tree at root, else the commit rev."""

    def __init__(self, root, rev=None):
        self.root = root
        self.rev = rev
        self._cache = {}
        self._list = None

    def all(self):
        if self._list is None:
            if self.rev:
                out = git(self.root, 'ls-tree', '-r', '--name-only', self.rev).stdout
            else:
                out = git(self.root, 'ls-files', '-co', '--exclude-standard').stdout
            self._list = [p for p in out.split('\n') if p and not (set(p.split('/')[:-1]) & SKIP_DIRS)]
        return self._list

    def files(self, prefix, ext='.java'):
        return [p for p in self.all() if p.startswith(prefix) and p.endswith(ext)]

    def read(self, rel):
        if rel in self._cache:
            return self._cache[rel]
        text = None
        if self.rev:
            r = git(self.root, 'show', '%s:%s' % (self.rev, rel))
            if r.returncode == 0:
                text = r.stdout
        else:
            p = os.path.join(self.root, rel)
            if os.path.isfile(p):
                with open(p, encoding='utf-8', errors='replace') as f:
                    text = f.read()
        self._cache[rel] = text
        return text


def finding(check, kind, path, line, msg):
    return {'check': check, 'kind': kind, 'path': path, 'line': line, 'msg': msg}


def key(f):
    """Identity of a finding across versions: line numbers move, the words don't."""
    return (f['check'], f['kind'], f['path'], re.sub(r'\d+:\s', '', f['msg']))


def changed_paths(root, base, head='HEAD'):
    """Paths changed from base to head plus anything uncommitted."""
    out = set()
    if base:
        out |= set(git(root, 'diff', '--name-only', base, head).stdout.split())
    out |= set(git(root, 'diff', '--name-only', 'HEAD').stdout.split())
    return out


def messages(root, base, head='HEAD'):
    if not base:
        return ''
    return git(root, 'log', '--format=%B', '%s..%s' % (base, head)).stdout


def added_lines(root, base):
    """Every line added from base to the working tree (commits and uncommitted)."""
    if not base:
        return []
    diff = git(root, 'diff', '-U0', base).stdout
    return [l[1:] for l in diff.split('\n') if l.startswith('+') and not l.startswith('+++')]


def strip_comments(line):
    line = re.sub(r'"(?:\\.|[^"\\])*"', '""', line)
    return line.split('//')[0]


def line_of(text, index):
    return text.count('\n', 0, index) + 1
