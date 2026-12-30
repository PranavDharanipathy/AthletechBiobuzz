"""Move every log off the robot into logs/ (LOGS.md): pull, md5-verify, compress big files, then delete from the robot.

python -I tools/logs.py move      pull + verify everything, delete verified copies from the robot, say if it's safe to unplug
python -I tools/logs.py copy      the same without deleting anything on the robot
python -I tools/logs.py status    what's on the robot vs here
python -I tools/logs.py migrate   one-time: old tuning-data/* log folders -> logs/
python -I tools/logs.py compress  gzip (verified) frames.bin / events.bin / events.csv over 1 MB
"""
import gzip
import hashlib
import os
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from logdirs import GZIP_NAMES, GZIP_OVER, KEEP_FILES, KEEP_NEWEST, KINDS, LOGS, ROBOT_DATA, ROOT  # noqa: E402

ACTIVE_SECONDS = 60
SERIAL = []


def adb():
    sdk = os.environ.get('ANDROID_HOME') or os.path.join(os.environ.get('LOCALAPPDATA', ''), 'Android', 'Sdk')
    exe = os.path.join(sdk, 'platform-tools', 'adb.exe' if os.name == 'nt' else 'adb')
    return exe if os.path.isfile(exe) else 'adb'


def run(args, timeout=600):
    out = subprocess.run([adb()] + (['-s', SERIAL[0]] if SERIAL and args[0] != 'devices' else []) + args, capture_output=True, text=True, timeout=timeout)
    return out.returncode, out.stdout, out.stderr


def shell(cmd, timeout=600):
    code, out, err = run(['shell', cmd], timeout)
    return out


def device():
    code, out, _ = run(['devices'], 15)
    serials = [l.split()[0] for l in out.splitlines()[1:] if l.strip().endswith('device')]
    if not serials:
        sys.exit('no robot on adb (USB or Wi-Fi adb connect 192.168.43.1:5555)')
    if len(serials) > 1:
        sys.exit('more than one device on adb: unplug the others')
    SERIAL[:] = [serials[0]]
    return serials[0]


def md5_local(path):
    h = hashlib.md5()
    if path.endswith('.gz'):
        with gzip.open(path, 'rb') as f:
            for chunk in iter(lambda: f.read(1 << 20), b''):
                h.update(chunk)
    else:
        with open(path, 'rb') as f:
            for chunk in iter(lambda: f.read(1 << 20), b''):
                h.update(chunk)
    return h.hexdigest()


def local_file(rel):
    p = os.path.join(LOGS, *rel.split('/'))
    return p if os.path.isfile(p) else (p + '.gz' if os.path.isfile(p + '.gz') else None)


def compress(path):
    if path.endswith('.gz') or os.path.basename(path) not in GZIP_NAMES or os.path.getsize(path) <= GZIP_OVER:
        return path
    want = md5_local(path)
    with open(path, 'rb') as f, gzip.open(path + '.gz', 'wb', 6) as g:
        shutil.copyfileobj(f, g, 1 << 20)
    if md5_local(path + '.gz') != want:
        os.remove(path + '.gz')
        return path
    os.remove(path)
    return path + '.gz'


def remote_listing(kind):
    now = int(shell('date +%s').strip() or 0)
    sums = shell("cd %s 2>/dev/null && find %s -type f -exec md5sum {} + 2>/dev/null" % (ROBOT_DATA, kind))
    times = shell("cd %s 2>/dev/null && find %s -type f -exec stat -c '%%Y %%s %%n' {} + 2>/dev/null" % (ROBOT_DATA, kind))
    files = {}
    for line in sums.splitlines():
        p = line.split(None, 1)
        if len(p) == 2:
            files[p[1].strip()] = {'md5': p[0]}
    for line in times.splitlines():
        p = line.split(None, 2)
        if len(p) == 3 and p[2].strip() in files:
            files[p[2].strip()].update(mtime=int(p[0]), size=int(p[1]))
    return files, now


def top(rel):
    parts = rel.split('/')
    if parts[0] in ('FlywheelAgent', 'HardwareMonitor') and len(parts) > 2:
        return '/'.join(parts[:3])
    return '/'.join(parts[:2])


def kinds_on_robot():
    names = shell('ls %s 2>/dev/null' % ROBOT_DATA).split()
    return [n for n in names if n in KINDS], [n for n in names if n not in KINDS]


def cmd_move(delete=True):
    serial = device()
    print('robot %s: moving logs into %s' % (serial, os.path.relpath(LOGS, ROOT)))
    known, unknown = kinds_on_robot()
    total, total_bytes, bad, kept, removed, active = 0, 0, [], [], 0, []
    for kind in known:
        files, now = remote_listing(kind)
        if not files:
            continue
        items = {}
        for rel, info in files.items():
            items.setdefault(top(rel), {})[rel] = info
        newest = sorted(k for k in items if k.count('/') == 1 and '.' not in k.split('/')[1])[-1:] if kind in KEEP_NEWEST else []
        for item in sorted(items):
            group = items[item]
            # under 0 = 'from the future': the hub's clock was reset, not an OpMode running
            if any(0 <= now - f.get('mtime', 0) < ACTIVE_SECONDS for f in group.values()):
                active.append(item)
                continue
            if any(local_file(rel) is None or md5_local(local_file(rel)) != f['md5'] for rel, f in group.items()):
                dest = os.path.join(LOGS, *item.split('/')[:-1])
                os.makedirs(dest, exist_ok=True)
                code, _, err = run(['pull', ROBOT_DATA + '/' + item, dest], 1800)
                if code != 0:
                    bad.append('%s (pull: %s)' % (item, err.strip()[-120:]))
                    continue
            ok = True
            for rel, f in group.items():
                path = local_file(rel)
                if path is None or md5_local(path) != f['md5']:
                    ok = False
                    bad.append(rel + ' (md5 differs)')
                    continue
                compress(path)
                total += 1
                total_bytes += f.get('size', 0)
            if not ok:
                continue
            if item in newest or any(rel in KEEP_FILES for rel in group):
                kept.append(item)
                continue
            if delete:
                shell("rm -r '%s/%s'" % (ROBOT_DATA, item))
                removed += 1
    for name in unknown:
        dest = os.path.join(LOGS, '_other')
        os.makedirs(dest, exist_ok=True)
        run(['pull', ROBOT_DATA + '/' + name, dest], 1800)
    print('%d files, %.1f MB on the robot, now here and md5-verified' % (total, total_bytes / 1e6))
    if delete:
        print('deleted %d verified run folders from the robot' % removed)
    if kept:
        print('kept on the robot (it reads them back): ' + ', '.join(kept))
    if unknown:
        print('copied, not deleted (not a known log folder): ' + ', '.join(unknown) + ' -> logs/_other')
    if active:
        print('NOT moved, written in the last %d s (an OpMode running?): %s' % (ACTIVE_SECONDS, ', '.join(active[:8])))
    if bad:
        print('NOT SAFE TO UNPLUG: %d problems, nothing of theirs was deleted:' % len(bad))
        for b in bad[:20]:
            print('  ' + b)
        sys.exit(1)
    print('ALL LOGS LOADED: every log on the robot is on this computer and verified. Safe to unplug.' if not active else
          'Loaded and verified everything not being written. Stop the OpMode and run again before unplugging.')


def cmd_status():
    serial = device()
    known, unknown = kinds_on_robot()
    for kind in known:
        files, _ = remote_listing(kind)
        here = sum(1 for rel, f in files.items() if local_file(rel) and md5_local(local_file(rel)) == f['md5'])
        mb = sum(f.get('size', 0) for f in files.values()) / 1e6
        print('%-20s on robot %4d files %7.1f MB, already here %4d' % (kind, len(files), mb, here))
    if unknown:
        print('other folders on the robot: ' + ', '.join(unknown))
    print('robot %s' % serial)


MIGRATE = {
    'tuning-data/robot-logs': 'RobotLog', 'tuning-data/sessions': 'TunerTeleOp', 'tuning-data/turret-autotune': 'TurretAutotune',
    'tuning-data/drive-autotune': 'DriveAutotune', 'tuning-data/hypertuning': 'ShooterHyperTuning',
    'tuning-data/flywheel-agent': 'FlywheelAgent', 'tuning-data/hardware-monitor': 'HardwareMonitor', 'temporal-logs': 'TemporalLog',
}


def cmd_migrate():
    for old, kind in MIGRATE.items():
        src = os.path.join(ROOT, *old.split('/'))
        if not os.path.isdir(src):
            continue
        dest = os.path.join(LOGS, kind)
        os.makedirs(dest, exist_ok=True)
        n = 0
        for name in os.listdir(src):
            target = os.path.join(dest, name)
            if os.path.exists(target):
                continue
            shutil.move(os.path.join(src, name), target)
            n += 1
        print('%s -> logs/%s: %d moved' % (old, kind, n))
    cmd_compress()


def cmd_compress():
    n, before, after = 0, 0, 0
    for d, _, files in os.walk(LOGS):
        for f in files:
            p = os.path.join(d, f)
            if p.endswith('.gz') or f not in GZIP_NAMES or os.path.getsize(p) <= GZIP_OVER:
                continue
            before += os.path.getsize(p)
            q = compress(p)
            after += os.path.getsize(q)
            n += 1
    print('compressed %d files: %.0f MB -> %.0f MB (verified)' % (n, before / 1e6, after / 1e6))
    big = [os.path.join(d, f) for d, _, fs in os.walk(LOGS) for f in fs if os.path.getsize(os.path.join(d, f)) > 90e6]
    if big:
        print('over 90 MB (GitHub refuses 100 MB files): ' + ', '.join(os.path.relpath(b, ROOT) for b in big))


if __name__ == '__main__':
    c = sys.argv[1] if len(sys.argv) > 1 else 'status'
    {'move': lambda: cmd_move(True), 'copy': lambda: cmd_move(False), 'status': cmd_status, 'migrate': cmd_migrate,
     'compress': cmd_compress}.get(c, lambda: sys.exit(__doc__))()
