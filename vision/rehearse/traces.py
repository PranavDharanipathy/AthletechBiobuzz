"""Random lives of a CameraBurst, run by the Python copy and by the robot's Java. python -m rehearse.traces 10000 [seed]"""
import collections
import functools
import os
import random
import shutil
import struct
import subprocess
import sys
import tempfile
import zlib
from pathlib import Path

from rehearse.camera_burst import CameraBurst, Pads
from rehearse.lines import DECIMALS, read_want, write_state
from shotcam.link import Wish

REPO = Path(__file__).resolve().parents[2]
JAVA = [Path(__file__).parent / 'java' / f'{n}.java' for n in ('BurstTrace', 'WireTrace', 'RealLink')]
HIDE = getattr(subprocess, 'CREATE_NO_WINDOW', 0)


def trace(seed):
    """lines of one life: mostly a sensible session, everything can go wrong"""
    r = random.Random(seed)
    out = [f'N s{seed}']
    now = r.choice([0.0, 5.0, 812.4]) + r.random()
    wild = r.choice([0.0, 0.002, 0.01, 0.05])
    dist = r.choice([33, 40, 45.0, 54.0, 66, 72])
    speeds = {33: 1960, 40: 1550, 45.0: 1468, 54.0: 1440, 66: 1477, 72: 1507}
    w = {'burst': 1, 'balls': 4, 'dist': dist, 'speed': speeds[dist] * r.choice([1, 1, 1, 1, 1.05, 0.95, 1.13, 0.88]), 'eyes': 1, 'stop': 0}
    x, y, h, true = 60.0, 120.0, 270.0, float(dist)
    trigger, pressing, until, stamp, pad, seen = 0.0, False, 0.0, 0, 1, now
    wheel, battery, fault, other = 0.0, r.choice([12.5, 12.5, 11, 10.4]), '-', 0
    c, p = CameraBurst(f's{seed}'), Pads()  # only to know when a person would press
    next_want = next_pad = now
    lost_want = lost_pad = -1.0
    table_id = 0

    def add(line):
        out.append(line)
        run(c, p, line.split(' '))

    long = r.random() < 0.04  # nobody lets go: 'time is up'
    for _ in range(600 if long else r.randint(60, 260)):
        now += r.choice([0.028, 0.028, 0.03, 0.045, 0.057]) if r.random() > 0.005 else r.choice([0.13, 0.299, 0.31, 1.0])
        while next_pad <= now:
            if next_pad > lost_pad:
                stamp += 40
                if r.random() < 0.7 or trigger > 0:
                    add(f'P {next_pad!r} {1 if r.random() > wild else 2} {pad if r.random() > wild else r.choice([-1, 2])} {stamp - (100 if r.random() < wild else 0)} {trigger!r} {int(other)}')
                if r.random() < 0.35:
                    add(f'H {next_pad + r.choice([-0.02, 0.0, 0.01, 0.039])!r}')
            next_pad += 0.04
        if now >= next_want:
            next_want = now + 0.1
            if now > lost_want:
                late = seen - (r.uniform(0, 0.5) if r.random() < wild * 3 else r.uniform(0, 0.08))
                s = f's{seed}' if r.random() > wild else 'other'
                add(f"W {late!r} {s} {w['burst']} {w['balls']} {w['dist']!r} {w['speed']!r} {w['eyes']} {w['stop']}")
        if fault == '-' and r.random() < wild:
            fault = r.choice(['TURRET', 'ENCODER'])
        elif r.random() < 0.1:
            fault = '-'
        speed = c.speed()
        wheel += (speed - wheel) * 0.25 if speed == speed else 0
        on = r.random() > wild
        still = r.random() > wild
        if r.random() < wild:
            x += r.uniform(-1.5, 1.5)
            h += r.uniform(-3, 3)
        if c.step == 'SHOOT' and r.random() < (0 if long else 0.15):
            # close to every limit, from both sides
            what = r.choice(['x', 'h', 'pad', 'want', 'turret', 'volts'])
            if what == 'x':
                x = c.x + r.uniform(0.9, 1.1)
            elif what == 'h':
                h = c.heading + r.choice([-1, 1]) * r.uniform(1.9, 2.1)
            elif what == 'pad':
                lost_pad = now + r.uniform(0.18, 0.3)
            elif what == 'want':
                lost_want = now + r.uniform(0.1, 0.4)
            edge = r.uniform(3.8, 4.2) if what == 'turret' else None
        else:
            edge = None
        add(f"U {now!r} {int(still)} {int(on)} {edge if edge else r.uniform(-1, 1) if r.random() > wild else r.uniform(-6, 6)!r} {true if r.random() > wild else 'nan'} {(c.burst_speed + r.choice([-1, 1]) * r.uniform(50, 70) if c.step == 'READY' and r.random() < 0.04 else wheel + r.uniform(-5, 5))!r} "
            f"{2310.0 if r.random() > wild else r.choice(['nan', '1400.0'])} {battery - (1.5 if r.random() < wild else 0)!r} {x!r} {y!r} {h!r} {fault}")
        seen = now
        # the person
        if c.step == 'READY' and not pressing and r.random() < (0.3 if c.told else 0.05):
            pressing, until = True, now + (99 if long else r.choice([0.2, 1.0, 2.0, 9.0]))
        elif not pressing and r.random() < wild:
            pressing, until = True, now + 0.5
        if pressing and now > until:
            pressing = False
        trigger = r.choice([0.15, 0.2, 0.6, 1.0]) if pressing and trigger < 0.2 else trigger if pressing else r.choice([0.0, 0.0, 0.05, 0.12]) if trigger > 0.05 else 0.0
        other = r.random() < wild / 3
        # the laptop
        if c.step == 'SHOOT' and r.random() < (0 if long else 0.03) or c.step == 'JUDGE' and r.random() < 0.3 or r.random() < wild:
            w['burst'] = r.choice([0, c.spent, c.spent + 1, c.spent + 1, c.spent + 1])
        if w['burst'] <= c.spent and c.step in ('DRIVE', 'AIM', 'DONE'):
            w['burst'] = c.spent + 1
        for k, bad in (('eyes', 0), ('stop', 1), ('balls', 0), ('dist', dist + r.choice([3, 5])), ('dist', float('nan')), ('speed', r.choice([0.0, 1100.0, 1450.0, 2400.0]))):
            if r.random() < wild:
                w[k] = bad
            elif r.random() < 0.1:
                w[k] = {'eyes': 1, 'stop': 0, 'balls': 4, 'dist': dist, 'speed': w['speed']}[k]
        if r.random() < wild:
            lost_want = now + r.choice([0.2, 0.5, 11.0])
        if r.random() < wild:
            lost_pad = now + r.choice([0.1, 0.24, 0.26, 2])
        if c.step == 'SHOOT' and r.random() < 0.002:
            add(f'L {now!r}')
        q = r.random()
        if q < wild:
            table_id = r.choice([table_id, table_id + 1])
            n = r.choice([1, 2, 5, 14, 27, 40])
            d = sorted(r.uniform(31, 74) for _ in range(n))
            v = [1430 + 0.5 * (q - r.choice([50, 50, 40])) ** 2 + (r.choice([-300, 1000]) if r.random() < 0.01 else 0) for q in d]
            add(f"T {table_id} {r.choice([0, 1])} {','.join(map(repr, d))} {','.join(map(repr, v))}")
        elif q < 1.3 * wild:
            add(r.choice(['G', f'L {now!r}', f'B {now!r} {trigger!r}', f'C {table_id}', f'S {table_id} {r.choice(["-", "full"])}']))
    return out


def num(s):
    return float(s)


def run(c, p, a):
    k, said = a[0], ''
    if k == 'H':
        p.heard(num(a[1]))
    elif k == 'P':
        p.packet(num(a[1]), int(a[2]), int(a[3]), int(a[4]), num(a[5]), a[6] == '1')
    elif k == 'W':
        said = str(c.want(num(a[1]), a[2], int(a[3]), int(a[4]), num(a[5]), num(a[6]), a[7] == '1', a[8] == '1')).lower()
    elif k == 'G':
        c.gone()
    elif k == 'U':
        now = num(a[1])
        c.update(now, p.trigger(), now - p.packet_at(), p.up_until(), now - p.other_at() <= 0.1, a[2] == '1', a[3] == '1', *map(num, a[4:12]), '' if a[12] == '-' else a[12])
    elif k == 'L':
        c.leave_page(num(a[1]))
    elif k == 'B':
        said = str(c.by_hand(num(a[1]), p.trigger(), num(a[2]))).lower()
    elif k == 'T':
        c.table(int(a[1]), a[2] == '1', *(list(map(num, q.split(','))) for q in a[3:5]))
    elif k == 'C':
        said = str(c.confirm(int(a[1]))).lower()
    elif k == 'S':
        c.saved(int(a[1]), '' if a[2] == '-' else a[2])
    return said


def bits(v):
    return 'nan' if v != v else f"{struct.unpack('>q', struct.pack('>d', v + 0.0))[0] & 0xffffffffffffffff:x}"


def python(lines, seen=None):
    """every step's text, as BurstTrace.java prints it"""
    c, p, out = CameraBurst(lines[0].split(' ')[1]), Pads(), []
    for l in lines[1:]:
        a = l.split(' ')
        said = run(c, p, a)
        out.append('|'.join([said, c.step, '1' if c.permit() else '0', bits(c.speed()), str(c.burst), str(c.spent), c.end, c.fault, str(c.take_rumble() if a[0] == 'U' else 0), c.line(), str(c.echo_id), str(c.saved_id),
                             c.table_problem, bits(p.trigger()), bits(p.packet_at()), bits(p.up_until()), bits(p.other_at()), ''.join(bits(v) + ',' for v in c.echo) if a[0] == 'T' else '']) + '\n')
        if seen is not None:
            seen[c.step] += 1
            seen['permit'] += c.permit()
            if a[0] == 'U' and c.end and c.step == 'SETTLE' and c.since == c.now:
                seen['end: ' + c.end] += 1
    return out


def tools():
    """(javac, java) or None"""
    return next(((shutil.which('javac', path=h), shutil.which('java', path=h)) for h in [os.environ.get('JAVA_HOME', '') + '/bin', os.environ.get('PATH', '')] if shutil.which('javac', path=h)), None)


@functools.cache
def classes():
    """the Java as it is now, compiled once for this process. Small heaps: this PC is always short of memory"""
    folder = tempfile.TemporaryDirectory(prefix='shotcam-java-')
    out = subprocess.run([tools()[0], '-J-Xmx300m', '-J-XX:+UseSerialGC', '-nowarn', '-proc:none', '-d', folder.name, '-sourcepath', os.pathsep.join(map(str, (REPO / 'go/translate/stubs', REPO / 'TeamCode/src/main/java'))), *map(str, JAVA)],
                         creationflags=HIDE, capture_output=True, text=True, timeout=300)
    if out.returncode:
        raise RuntimeError('javac: ' + out.stderr[-2000:])
    return folder


def run_java(main, *args):
    return [tools()[1], '-Xmx300m', '-XX:+UseSerialGC', '-cp', classes().name, main, *map(str, args)]


def java(traces, *args, main='BurstTrace'):
    text = '\n'.join('\n'.join(t) for t in traces) + '\n'
    return subprocess.run(run_java(main, *args), input=text, check=True, creationflags=HIDE, capture_output=True, text=True, timeout=600).stdout


def real_link(port, seconds):
    """the robot's own ShotLink on 127.0.0.1"""
    p = subprocess.Popen(run_java('org.firstinspires.ftc.teamcode.Utility.ShotLink.RealLink', port, seconds), stdout=subprocess.PIPE, text=True, creationflags=HIDE)
    if p.stdout.readline().strip() != 'listening':
        raise OSError('port')
    return p


def compare(n, seed=0):
    """-> (what was reached, [(seed, step, python, java)])"""
    seen, bad = collections.Counter(), []
    for k in range(seed, seed + n, 500):
        traces = [trace(s) for s in range(k, min(k + 500, seed + n))]
        sums = java(traces).split()
        for t, s in zip(traces, sums, strict=True):
            mine = python(t, seen)
            seen['steps'] += len(mine)
            if f'{zlib.crc32("".join(mine).encode()):x}' != s:
                if len(bad) >= 5:
                    bad.append(t[0])
                    continue
                real = java([t], 'all').splitlines(keepends=True)
                bad.append(next(((t[0], t[i + 1], a, b) for i, (a, b) in enumerate(zip(mine, real)) if a != b), (t[0], 'length')))
    return seen, bad


def spoiled(r, line):
    """a WANT with something wrong with it"""
    b = bytearray(line)
    for _ in range(r.choice([0, 1, 1, 2, 5])):
        k = r.randrange(len(b))
        what = r.random()
        if what < 0.4:
            b[k] = r.choice(b'0123456789-+.eE,:"[]{}\\nul aNI\x00\xff\t')
        elif what < 0.7:
            del b[k:k + r.choice([1, 1, 3, 20])]
        else:
            b[k:k] = r.choice([b'0', b'"', b',', b'}', b'null', b'NaN', b'1e999', b'[1,2]', b'"v":1,', b'\\u0041', b'\\/', b' ', b'true', b'-', b'01'])
        if not b:
            return b'{'
    return bytes(b)


def wire(n, seed=0):
    """[(line, python, java)] that differ: WANTs, most of them broken, and STATEs with odd numbers"""
    r = random.Random(seed)
    lines, mine = [], []
    for k in range(n):
        w = Wish('app1')
        want = {'session': 'abc', 'eyes': r.choice([0, 1]), 'burst': r.randrange(9), 'balls': 4, 'dist': r.uniform(30, 75), 'speed': r.uniform(1200, 2250), 'side': 'left', 'l1': 'A "quote" \\ and é', 'l2': 'x' * r.choice([1, 70])}
        if r.random() < 0.3:
            want |= {'table_id': 3, 'ok': 1, 'd': [33 + i for i in range(27)], 's': [1500.123 + i for i in range(27)]}
        w.set(want, 'abc', 0.0)
        line = spoiled(r, w.line('abc', r.uniform(0, 1e5), 0.1)[:-1])
        lines.append('P ' + line.hex())
        q = read_want(line)
        mine.append('no' if q is None else '|'.join([q['session'], q['app'][:40], str(q['seq']), bits(q['seen']), str(int(q['eyes'])), str(int(q['stop'])), str(q['burst']), str(q['balls']), bits(q['dist']), bits(q['speed']), q['side'][:20],
                                                     q['l1'][:60], q['l2'][:60], str(q['table_id']), str(int(q['ok'])), str(q['echo_ok']), *('-' if q[i] is None else ''.join(bits(float(v)) + ',' for v in q[i]) for i in 'ds')]))
        if k % 4 == 0:
            v = [r.choice([0.0, -0.0, 0.5, -0.0004, 1e12, float('nan'), r.uniform(-1, 1), r.uniform(-1e4, 1e5)]) for _ in range(33)]
            for i in (13, 14, 22, 23):
                v[i] = float(r.randrange(2))
            v[21] = float(r.randrange(99))
            s = dict(zip([a for a, _ in DECIMALS], v[1:32])) | {'t': v[0], 'alliance': 'RED', 'step': 'READY', 'burst': 7, 'spent': 6, 'end': 'all seen', 'fault': 'a "b" \\ c', 'line': 'HOLD RIGHT TRIGGER', 'table_saved': 1, 'table_bad': '', 'echo_id': 2, 'echo': v[1:3]}
            lines.append('S ' + ' '.join(map(repr, v)))
            mine.append(write_state(s, 'abc', 12, v[32], 99, v[19]).decode()[:-1])
    real = java([lines], main='WireTrace').split('\n')[:-1]
    if len(real) != len(mine):
        return [('length', len(mine), len(real))], 0
    return [(bytes.fromhex(l[2:]) if l[0] == 'P' else l, a, b) for l, a, b in zip(lines, mine, real) if a != b], sum(a != 'no' for l, a in zip(lines, mine) if l[0] == 'P')


if __name__ == '__main__':
    seen, bad = compare(int(sys.argv[1]), int(sys.argv[2]) if len(sys.argv) > 2 else 0)
    print(*sorted(seen.items()), sep='\n')
    print(len(bad), 'different', *bad[:5], sep='\n')
