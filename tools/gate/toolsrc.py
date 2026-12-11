"""tools: every script in tools/ still compiles: Python by its own parser, Java by its TeamCode imports resolving to a
class that exists (tools/AutoPathGeometryCheck.java imported classes 08b6ee5 deleted and stayed broken for a month)."""
import re

from gate.common import finding

IMPORT = re.compile(r'^\s*import\s+(?:static\s+)?(org\.firstinspires\.ftc\.teamcode\.[\w.]+)\s*;', re.M)
MAIN = 'TeamCode/src/main/java/'


def static(tree):
    out = []
    have = set(tree.files(MAIN))
    for p in tree.files('tools/', '.py'):
        try:
            compile(tree.read(p) or '', p, 'exec')
        except SyntaxError as e:
            out.append(finding('tools', 'python', p, e.lineno or 0, 'does not parse: %s' % e.msg))
    for p in tree.files('tools/', '.java'):
        src = tree.read(p) or ''
        for m in IMPORT.finditer(src):
            parts = m.group(1).split('.')
            ok = False
            for k in range(len(parts), 4, -1):
                if MAIN + '/'.join(parts[:k]) + '.java' in have:
                    ok = True
                    break
            if not ok:
                out.append(finding('tools', 'missing_import', p, src.count('\n', 0, m.start()) + 1, 'imports %s, which no longer exists: the tool cannot compile' % m.group(1)))
    return out
