#!/usr/bin/env python3
"""Read the robot's recordings (TeamCode Utility/Recording): /sdcard/FIRST/data/RobotLog/<time>-<OpMode>/
   frames.bin (float64 rows), channels.tsv (columns), events.tsv, meta.tsv.

  python tools/robot_log.py pull                 copy runs off the robot into logs/RobotLog (tools/logs.py move does every log)
  python tools/robot_log.py list                 runs here, newest last
  python tools/robot_log.py channels RUN         the columns
  python tools/robot_log.py events RUN           swings, relocalizations, toggles, status changes
  python tools/robot_log.py meta RUN [filter]    constants, hardware, start (filter = substring)
  python tools/robot_log.py csv RUN [-c turret.error,pose.omega] [-o out.csv]
  python tools/robot_log.py summary RUN          the review: loop, shots, turret, flywheel, swings

RUN = a folder, a run name, or 'last' (newest). The build also pulls runs whenever a robot is on adb.
"""
import argparse
import array
import math
import os
import statistics
import subprocess
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import logdirs  # noqa: E402
LOCAL = logdirs.RUNS
REMOTE = '/sdcard/FIRST/data/RobotLog'


def adb():
    sdk = os.environ.get('ANDROID_HOME') or os.path.join(os.environ.get('LOCALAPPDATA', ''), 'Android', 'Sdk')
    exe = os.path.join(sdk, 'platform-tools', 'adb.exe' if os.name == 'nt' else 'adb')
    return exe if os.path.isfile(exe) else 'adb'


def find(run):
    if os.path.isdir(run):
        return run
    runs = sorted(os.listdir(LOCAL)) if os.path.isdir(LOCAL) else []
    if run == 'last' and runs:
        return os.path.join(LOCAL, runs[-1])
    hits = [r for r in runs if run in r]
    if not hits:
        sys.exit('no run like %r in %s' % (run, LOCAL))
    return os.path.join(LOCAL, hits[-1])


class Run:
    def __init__(self, folder):
        self.folder = folder
        self.channels = []
        with open(os.path.join(folder, 'channels.tsv'), encoding='utf-8') as f:
            next(f)
            for line in f:
                p = line.rstrip('\n').split('\t')
                self.channels.append((p[1] + '.' + p[2], p[3], p[4] if len(p) > 4 else ''))
        self.index = {c[0]: k for k, c in enumerate(self.channels)}
        data = array.array('d')
        raw = logdirs.read_bytes(os.path.join(folder, 'frames.bin'))
        n = len(self.channels)
        size = len(raw) // 8 // n * n
        data.frombytes(raw[:size * 8])
        if sys.byteorder != 'little':
            data.byteswap()
        self.data = data
        self.rows = size // n
        self.n = n

    def has(self, name):
        return name in self.index

    def col(self, name):
        k = self.index[name]
        return self.data[k::self.n]

    def events(self):
        out = []
        path = os.path.join(self.folder, 'events.tsv')
        if os.path.isfile(path):
            with open(path, encoding='utf-8') as f:
                next(f)
                for line in f:
                    p = line.rstrip('\n').split('\t')
                    out.append((float(p[0]), p[1], p[2], p[3] if len(p) > 3 else ''))
        return out

    def meta(self):
        out = {}
        path = os.path.join(self.folder, 'meta.tsv')
        if os.path.isfile(path):
            with open(path, encoding='utf-8') as f:
                next(f)
                for line in f:
                    p = line.rstrip('\n').split('\t', 1)
                    if len(p) == 2:
                        out[p[0]] = p[1]
        return out


def finite(x):
    return x == x and not math.isinf(x)


def pct(values, p):
    v = sorted(x for x in values if finite(x))
    return v[min(len(v) - 1, int(p * (len(v) - 1)))] if v else float('nan')


def cmd_pull(_):
    os.makedirs(LOCAL, exist_ok=True)
    out = subprocess.run([adb(), 'shell', 'ls', REMOTE], capture_output=True, text=True)
    if out.returncode != 0:
        sys.exit('adb: ' + out.stderr.strip())
    for name in out.stdout.split():
        if os.path.isfile(os.path.join(LOCAL, name, 'meta.tsv')):
            local = logdirs.size(os.path.join(LOCAL, name, 'frames.bin'))
            remote = subprocess.run([adb(), 'shell', 'stat', '-c', '%s', REMOTE + '/' + name + '/frames.bin'], capture_output=True, text=True).stdout.strip()
            if remote.isdigit() and int(remote) == local:
                continue
        subprocess.run([adb(), 'pull', REMOTE + '/' + name, LOCAL], capture_output=True)
        print('pulled', name)


def cmd_list(_):
    for r in sorted(os.listdir(LOCAL)) if os.path.isdir(LOCAL) else []:
        path = os.path.join(LOCAL, r, 'frames.bin')
        path = path if os.path.isfile(path) else path + '.gz'
        print(r, '%.1f MB' % (os.path.getsize(path) / 1e6) if os.path.isfile(path) else '')


def cmd_channels(a):
    run = Run(find(a.run))
    for name, unit, what in run.channels:
        print('%-34s %-10s %s' % (name, unit, what))
    print('%d channels, %d rows' % (run.n, run.rows))


def cmd_events(a):
    for t, source, what, value in Run(find(a.run)).events():
        print('%8.3f  %-8s %s %s' % (t, source, what, '' if value in ('NaN', '') else value))


def cmd_meta(a):
    for k, v in Run(find(a.run)).meta().items():
        if not a.filter or a.filter.lower() in k.lower():
            print('%s = %s' % (k, v))


def cmd_csv(a):
    run = Run(find(a.run))
    names = a.c.split(',') if a.c else [c[0] for c in run.channels]
    cols = [run.col(n) for n in names]
    out = open(a.o, 'w', encoding='utf-8') if a.o else sys.stdout
    out.write(','.join(names) + '\n')
    for i in range(run.rows):
        out.write(','.join(repr(c[i]) for c in cols) + '\n')
    if a.o:
        out.close()
        print('wrote', a.o)


def cmd_summary(a):
    run = Run(find(a.run))
    meta = run.meta()
    t = run.col('time.t')
    print('%s: %s, %d rows, %.0f s, %d channels' % (os.path.basename(run.folder), meta.get('opmode', '?'), run.rows, t[-1] if run.rows else 0, run.n))
    print('start:', meta.get('start_from', '?'))
    if run.has('loop.loop_ms'):
        lm = run.col('loop.loop_ms')
        print('loop: median %.1f ms, p95 %.1f, p99 %.1f, worst %.1f' % (pct(lm, .5), pct(lm, .95), pct(lm, .99), pct(lm, 1)))
    if run.has('power.battery_v'):
        b = run.col('power.battery_v')
        print('battery: %.2f V at start, lowest %.2f V' % (next((x for x in b if finite(x) and x > 0), float('nan')), pct([x for x in b if x > 0], 0)))
    events = run.events()
    kinds = {}
    for e in events:
        kinds[e[2].split(' to')[0].split('=')[0]] = kinds.get(e[2].split(' to')[0].split('=')[0], 0) + 1
    if kinds:
        print('events:', ', '.join('%s x%d' % kv for kv in sorted(kinds.items())))

    if run.has('turret.error'):
        err = run.col('turret.error')
        om = run.col('pose.omega') if run.has('pose.omega') else None
        aiming = run.col('shooter.auto_aim') if run.has('shooter.auto_aim') else None
        locked = run.col('shooter.locked') if run.has('shooter.locked') else None
        usable = run.col('shooter.aim_usable') if run.has('shooter.aim_usable') else None
        print('turret error by how fast the robot turns (aiming, inside the travel):')
        for lo, hi in ((0, 10), (10, 60), (60, 150), (150, 1e9)):
            s = [abs(err[i]) for i in range(run.rows) if finite(err[i]) and (om is None or lo <= abs(om[i]) < hi)
                 and (aiming is None or aiming[i] == 1) and (locked is None or locked[i] == 0) and (usable is None or usable[i] == 1)]
            if s:
                print('  %4d-%-5s deg/s: %5d rows, median %.1f deg, p90 %.1f' % (lo, '' if hi > 1e8 else int(hi), len(s), pct(s, .5), pct(s, .9)))
        target = run.col('turret.target')
        pos = run.col('turret.position')
        settle = []
        i = 0
        while i < run.rows - 1:
            j = i
            while j < run.rows and abs(target[j] - target[i]) < 0.7 and t[j] - t[i] < 1.2:
                j += 1
            if j < run.rows and t[j] - t[i] >= 1.2:
                k = i
                while k > 0 and t[i] - t[k] < 1.0:
                    k -= 1
                if abs(target[k] - target[i]) > 5 and abs(target[i] - pos[i]) > 2:
                    row = []
                    for dt in (0.25, 0.5, 1.0):
                        m = i
                        while m < run.rows and t[m] - t[i] < dt:
                            m += 1
                        row.append(abs(target[min(m, run.rows - 1)] - pos[min(m, run.rows - 1)]))
                    settle.append(row)
                    i = j
                    continue
            i += 1
        if settle:
            print('after the aim stops moving (%d times): off %.1f / %.1f / %.1f deg (median) at 0.25 / 0.5 / 1 s' % (len(settle), *[statistics.median(r[k] for r in settle) for k in range(3)]))

    if run.has('blocker.clear'):
        clear = run.col('blocker.clear')
        shots = [i for i in range(1, run.rows) if clear[i] == 1 and clear[i - 1] == 0]
        print('shots: %d' % len(shots))
        for i in shots:
            def v(name):
                return run.col(name)[i] if run.has(name) else float('nan')
            j = i
            aim = run.col('shooter.aim') if run.has('shooter.aim') else None
            while aim is not None and j > 0 and abs(aim[j] - aim[i]) < 2:
                j -= 1
            k = i
            while k < run.rows and clear[k] == 1:
                k += 1
            print('  %6.1f s  turret off %5.1f deg (%s)  aim still %.1f s  flywheel %5.0f / %5.0f  robot %3.0f in/s %4.0f deg/s  open %.2f s  dist %3.0f in' % (
                t[i], v('turret.error'), 'on target' if v('turret.on_target') == 1 else 'NOT on target', t[i] - t[j] if aim is not None else float('nan'),
                v('flywheel.velocity'), v('flywheel.target'), v('pose.speed'), v('pose.omega'), t[min(k, run.rows - 1)] - t[i], v('shooter.distance')))

    if run.has('flywheel.error') and run.has('shooter.on'):
        fe = run.col('flywheel.error')
        on = run.col('shooter.on')
        s = [abs(fe[i]) for i in range(run.rows) if on[i] == 1 and finite(fe[i])]
        if s:
            print('flywheel while on: error median %.0f ticks/s, p90 %.0f' % (pct(s, .5), pct(s, .9)))
    power_check(run)
    pose_check(run)
    odometry_check(run)
    turret_turns(run, meta)
    for enc, pw in (('intake_motor.velocity', 'intake_motor.power'), ('turret.position', 'turret.volts')):
        if run.has(enc) and run.has(pw):
            e, w = run.col(enc), run.col(pw)
            pushed = [i for i in range(run.rows) if finite(w[i]) and abs(w[i]) > 0.3]
            if len(pushed) > 50 and len(set(round(e[i], 3) for i in pushed if finite(e[i]))) <= 1:
                print('ENCODER DEAD: %s never changed in %d pushed rows (%s): dead or never read (MISTAKES.md M10: check the OpMode reads it before blaming the sensor)' % (enc, len(pushed), pw))


def power_check(run):
    if not (run.has('power.battery_v') and run.has('time.t')):
        return
    t, v = run.col('time.t'), run.col('power.battery_v')
    under7 = sum(t[i] - t[i - 1] for i in range(1, run.rows) if finite(v[i]) and 0 < v[i] < 7)
    under9 = sum(t[i] - t[i - 1] for i in range(1, run.rows) if finite(v[i]) and 0 < v[i] < 9)
    resets = []
    if run.has('turret.position') and run.has('flywheel.raw_velocity'):
        p, fw = run.col('turret.position'), run.col('flywheel.raw_velocity')
        for i in range(1, run.rows):
            if t[i] - t[i - 1] > 0.15 and finite(p[i]) and abs(p[i]) < 0.1 and abs(p[i - 1]) > 2:
                resets.append('%.1f s' % t[i])
    if under7 > 1 or resets:
        print('POWER: battery under 9 V for %.0f s, under 7 V for %.0f s%s. Brownouts reset the hubs: charge/replace the battery, check the '
              'main connector and switch' % (under9, under7, ('; hub reset (counts zeroed after a stall) at ' + ', '.join(resets)) if resets else ''))


#the pose was 4-5 in off all through LM3 and nothing said so (MISTAKES M17)
def pose_check(run):
    if not (run.has('pose.x') and run.has('pose.y') and run.has('time.t')):
        return
    t, x, y = run.col('time.t'), run.col('pose.x'), run.col('pose.y')
    #the center can't be nearer a wall than half the robot: 1.4 in of field edge + 7.6
    low, high, worst, zeros = 9.0, 144 - 9.0, 0, []
    for i in range(1, run.rows):
        if not (finite(x[i]) and finite(y[i]) and finite(x[i - 1]) and finite(y[i - 1])):
            continue
        if (x[i] == 0 and abs(x[i - 1]) > 2) or (y[i] == 0 and abs(y[i - 1]) > 2):
            zeros.append('%.1f s' % t[i])
        elif x[i] != 0 and y[i] != 0:
            worst = max(worst, low - x[i], x[i] - high, low - y[i], y[i] - high)
    fixes = [e for e in run.events() if any(w in str(e).lower() for w in ('relocaliz', 'wall snap: moved'))]
    print('POSE: %d relocalizations / wall snaps%s%s%s' % (len(fixes), '' if fixes or t[run.rows - 1] < 60 else ' in %.0f s: it drifts ~4.6 in, so aim is off by degrees' % t[run.rows - 1],
          '; center got %.1f in past where a wall allows' % worst if worst > 1 else '', '; ZERO reads at ' + ', '.join(zeros[:6]) if zeros else ''))


def odometry_check(run):
    need = ('pose.vx', 'pose.vy', 'pose.omega', 'pose.heading', 'gamepad1.left_x', 'gamepad1.left_y')
    if not all(run.has(n) for n in need):
        return
    vx, vy, om, hd, lx, ly = [run.col(n) for n in need]
    fwd, left = [], []
    for i in range(run.rows):
        if all(finite(c[i]) for c in (vx, vy, om, hd, lx, ly)) and abs(om[i]) > 60 and abs(lx[i]) < 0.1 and abs(ly[i]) < 0.1:
            h, w = math.radians(hd[i]), math.radians(om[i])
            fwd.append((vx[i] * math.cos(h) + vy[i] * math.sin(h)) / w)
            left.append((-vx[i] * math.sin(h) + vy[i] * math.cos(h)) / w)
    if len(fwd) < 20:
        return
    f, l = pct(fwd, .5), pct(left, .5)
    bad = max(abs(f), abs(l)) >= 2
    print('odometry: turning in place reads %+.1f in/rad forward, %+.1f sideways (median of %d rows; 0 = right)%s' % (f, l, len(fwd), '' if not bad else
          '. WRONG: about 2x a pod offset = that pod direction is reversed, else the offset is off by that much (MISTAKES M12)'))


def turret_turns(run, meta):
    need = ('time.t', 'pose.heading', 'pose.omega', 'turret.position', 'turret.target')
    if not all(run.has(n) for n in need):
        return
    t, h, om, pos, tgt = [run.col(n) for n in need]
    aim = float(meta.get('ShooterConstants.TURRET_AIM_DIRECTION', 1) or 1)
    lines = []
    i = 0
    while i < run.rows:
        if not (finite(om[i]) and abs(om[i]) > 60):
            i += 1
            continue
        i0 = i
        while i0 > 0 and finite(om[i0 - 1]) and abs(om[i0 - 1]) > 10:
            i0 -= 1
        i1 = i
        while i1 < run.rows - 1 and finite(om[i1]) and abs(om[i1]) > 10:
            i1 += 1
        turn = h[i1] - h[i0]
        if abs(turn) >= 20 and all(finite(x) for x in (pos[i0], pos[i1], tgt[i0], tgt[i1])):
            sgn = 1 if turn > 0 else -1
            j = i1
            past = 0.0
            while j < run.rows and t[j] - t[i1] <= 1.0:
                if finite(pos[j]) and finite(tgt[j]):
                    past = min(past, sgn * aim * (pos[j] - tgt[j]))
                j += 1
            end = j - 1
            moved = aim * (pos[i1] - pos[i0])
            wanted = aim * (tgt[i1] - tgt[i0])
            lines.append((t[i0], turn, wanted, moved, past, aim * (pos[end] - tgt[end])))
        i = i1 + 1
    if not lines:
        return
    print('turret on robot turns (code frame; turret deg per robot deg: -1.00 = holds the goal; field drift = robot + turret):')
    for t0, turn, wanted, moved, past, settle in [x for x in lines if abs(x[2]) > 5][:12]:
        print('  %6.1f s  robot %+6.0f deg  turret asked %+6.0f, did %+6.0f (%+.2f/deg)  overshoot after stop %5.1f deg  off at +1 s %+5.1f' % (t0, turn, wanted, moved, moved / turn, -past, settle))
    aiming = [x for x in lines if abs(x[2]) > 5]
    if aiming:
        o = sorted(-x[4] for x in aiming)
        print('  overshoot after the robot stops (aiming turns): median %.1f deg, p90 %.1f, worst %.1f over %d turns' % (o[len(o) // 2], o[int(len(o) * .9)], o[-1], len(o)))
    r = sorted(m / tu for _, tu, _, m, _, _ in (aiming or lines))
    print('  median %+.2f turret deg per robot deg over %d turns. Only the code frame: a wrong aim sign, ticks/deg or Pinpoint heading scale' % (r[len(r) // 2], len(lines)))
    print('  looks right here; check those against the robot (MISTAKES M11)')


def cmd_interp(a):
    """Flywheel Interpolation Tuner points (A records, X removes the last) as ShooterConstants lines, sorted."""
    run = Run(find(a.run))
    pts = []
    for e in run.events():
        if e[1] != 'interp':
            continue
        if e[2].startswith('point '):
            pts.append((float(e[3]), float(e[2].split()[1])))
        elif e[2] == 'removed last' and pts:
            pts.pop()
    if not pts:
        print('no interpolation points in this run')
        return
    pts.sort()
    for d, v in pts:
        print('  %6.1f in -> %5.0f ticks/s' % (d, v))
    print('FLYWHEEL_DISTANCES = new ArrayList<>(Arrays.asList(%s));' % ', '.join('%.1f' % d for d, _ in pts))
    print('FLYWHEEL_VELOCITIES = new ArrayList<>(Arrays.asList(%s));' % ', '.join('%.1f' % v for _, v in pts))


def cmd_aim_marks(a):
    """WIPTest aim marks (gamepad 2 A = turret dead on the goal, after trimming with X/B): the trim at each mark is the aim error
    there. Fits trim = offset + scale * turret angle + k * robot heading, and lists distance, so a constant (turret not forward at
    INIT), a ratio (ticks/deg) and a pose/goal error (by place or heading) can be told apart."""
    run = Run(find(a.run))
    t = run.col('time.t')
    names = ('pose.x', 'pose.y', 'pose.heading', 'turret.position', 'shooter.aim', 'shooter.distance', 'shooter.relocalizations', 'pose.speed')
    cols = {n: run.col(n) for n in names if run.has(n)}
    aim_dir = float(run.meta().get('ShooterConstants.TURRET_AIM_DIRECTION', 1) or 1)
    marks = [(float(e[0]), float(e[3])) for e in run.events() if e[1] == 'aim' and e[2] == 'on target']
    if not marks:
        print('no aim marks in this run (WIPTest: gamepad 2 X/B trim, A marks)')
        return
    rows = []
    print('   t s     x      y   heading  turret  dist  trim (deg, + = had to aim further left)')
    for tm, trim in marks:
        i = min(range(run.rows), key=lambda k: abs(t[k] - tm))
        g = lambda n: cols[n][i] if n in cols else float('nan')
        turret = aim_dir * g('turret.position')
        rows.append((trim, turret, g('pose.heading'), g('shooter.distance')))
        print('%6.1f %6.1f %6.1f %8.1f %7.1f %5.0f %+6.1f%s' % (tm, g('pose.x'), g('pose.y'), g('pose.heading'), turret, g('shooter.distance'), trim, '  (moving)' if g('pose.speed') > 2 else ''))
    tr = [r[0] for r in rows]
    print('trim: mean %+.2f deg, spread %.2f (sd) over %d marks' % (sum(tr) / len(tr), (sum((x - sum(tr) / len(tr)) ** 2 for x in tr) / len(tr)) ** 0.5, len(tr)))
    if len(rows) >= 4:
        X = [[1.0, r[1], math.sin(math.radians(r[2])), math.cos(math.radians(r[2]))] for r in rows]
        n = len(X[0])
        A = [[sum(X[k][i] * X[k][j] for k in range(len(X))) for j in range(n)] for i in range(n)]
        b = [sum(X[k][i] * tr[k] for k in range(len(X))) for i in range(n)]
        for i in range(n):
            A[i][i] += 1e-6
        for i in range(n):
            piv = A[i][i]
            for j in range(i + 1, n):
                f = A[j][i] / piv
                for k in range(i, n):
                    A[j][k] -= f * A[i][k]
                b[j] -= f * b[i]
        c = [0.0] * n
        for i in range(n - 1, -1, -1):
            c[i] = (b[i] - sum(A[i][k] * c[k] for k in range(i + 1, n))) / A[i][i]
        res = [tr[k] - sum(c[i] * X[k][i] for i in range(n)) for k in range(len(X))]
        print('fit: offset %+.2f deg, %+.4f deg per turret deg (ticks/deg x %.4f), heading terms %+.2f sin %+.2f cos, residual sd %.2f deg' % (
            c[0], c[1], 1 / (1 + c[1]) if abs(1 + c[1]) > 1e-9 else float('nan'), c[2], c[3], (sum(x * x for x in res) / len(res)) ** 0.5))
        print('read it: big offset = turret not forward at INIT; scale = ticks/deg; heading terms = pose/goal error; residual = what is left')


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = p.add_subparsers(dest='cmd', required=True)
    sub.add_parser('pull').set_defaults(f=cmd_pull)
    sub.add_parser('list').set_defaults(f=cmd_list)
    for name, f in (('channels', cmd_channels), ('events', cmd_events), ('summary', cmd_summary), ('aim-marks', cmd_aim_marks), ('interp', cmd_interp)):
        s = sub.add_parser(name)
        s.add_argument('run')
        s.set_defaults(f=f)
    s = sub.add_parser('meta')
    s.add_argument('run')
    s.add_argument('filter', nargs='?')
    s.set_defaults(f=cmd_meta)
    s = sub.add_parser('csv')
    s.add_argument('run')
    s.add_argument('-c')
    s.add_argument('-o')
    s.set_defaults(f=cmd_csv)
    a = p.parse_args()
    a.f(a)


if __name__ == '__main__':
    main()
