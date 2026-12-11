#!/usr/bin/env python3
"""Robot-code checks for mistakes that already happened once (MISTAKES.md). Run by context_check (errors block a turn).

  python -I tools/safety_lint.py        list findings (exit 1 if any)

M1 exact equality on a sensor reading: `position == lastPosition` decided "not moving" in the turret's dead-encoder cutoff; the
   encoder flickers +-1 count, so a jammed turret was pushed at 5.7 V for 3 s and never cut (2026-12-10). Compare against a
   tolerance. A line that really means exact (an integer count, a NaN test `x == x`) says why: `//exact ok: <why>`.
M10 recorded but never read: WIPTest recorded `intake_motor.velocity` but never called `intake.update()` (the only read), so it
   logged 0 and the agent called a working encoder dead (2026-12-10). A file that records an IntakeMotor
   (`RobotRecording.intakeMotor(r, x)`) must call `x.update()` or hand x to an `Intake` subsystem (`new Intake(x`), or say
   on that line who reads it: `//read by: <who>`.
"""
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
CODE = os.path.join(ROOT, 'TeamCode', 'src', 'main', 'java', 'org', 'firstinspires', 'ftc', 'teamcode')
SENSOR = r'\w*(?:[Pp]osition|[Vv]elocity|[Rr]eading|[Mm]easured|[Rr]aw[A-Z]\w*|[Ee]ncoder|[Ss]peed|[Hh]eading|[Vv]olts?)\w*'
PATTERN = re.compile(r'\b(' + SENSOR + r')\s*(==|!=)\s*([A-Za-z_]\w*(?:\.\w+)*(?:\(\))?)')
LITERALS = {'null', 'true', 'false'}


def findings():
    out = []
    for d, _, files in os.walk(CODE):
        for f in files:
            if not f.endswith('.java'):
                continue
            path = os.path.join(d, f)
            rel = os.path.relpath(path, ROOT).replace(os.sep, '/')
            for n, line in enumerate(open(path, encoding='utf-8', errors='replace'), 1):
                if 'exact ok' in line:
                    continue
                code = re.sub(r'"(?:\\.|[^"\\])*"', '""', line.split('//')[0])
                for m in PATTERN.finditer(code):
                    a, b = m.group(1), m.group(3)
                    if a == b or b in LITERALS or re.match(r'^[A-Z_]+$', b):
                        continue
                    out.append('%s:%d: exact %s on a sensor value (%s %s %s): use a tolerance, or mark `//exact ok: why` (MISTAKES.md M1)' % (rel, n, m.group(2), a, m.group(2), b))
    for d, _, files in os.walk(CODE):
        for f in files:
            if not f.endswith('.java'):
                continue
            path = os.path.join(d, f)
            rel = os.path.relpath(path, ROOT).replace(os.sep, '/')
            src = open(path, encoding='utf-8', errors='replace').read()
            for m in re.finditer(r'RobotRecording\.intakeMotor\(\s*[\w.]+\s*,\s*([\w.]+)\s*\)', src):
                v = m.group(1)
                line = src[m.start():].split('\n', 1)[0]
                if 'read by:' in line or v.endswith('.motor') or (v + '.update()') in src or ('new Intake(' + v) in src:
                    continue
                n = src[:m.start()].count('\n') + 1
                out.append('%s:%d: records IntakeMotor %s but never calls %s.update(), its only encoder read: it logs 0 (MISTAKES.md M10)' % (rel, n, v, v))
    return out


def main():
    f = findings()
    for x in f:
        print('ERROR ' + x)
    print('safety lint: %d findings' % len(f))
    return 1 if f else 0


if __name__ == '__main__':
    sys.exit(main())
