"""python -m shotcam [--rehearse [--fast]] [--replay DIR] [--selftest]"""
import argparse
import ctypes
import http.client
import json
import os
import secrets
import sys
import time
import traceback
from pathlib import Path

# before numpy: it sets memory aside for each of 24 threads, in both processes, and our matrices are small
os.environ.setdefault('OPENBLAS_NUM_THREADS', '2')

from . import app, page, session, worker

HOME = Path(os.environ.get('LOCALAPPDATA', Path.home() / '.cache')) / 'shotcam'


def said(text):
    """pythonw has no stdout"""
    if sys.stdout:
        print(text, flush=True)


def ask_running(home=HOME):
    """a second start only opens the page of the first"""
    try:
        run = json.loads((home / 'run.json').read_text())
        c = http.client.HTTPConnection('127.0.0.1', run['port'], timeout=2)
        c.request('POST', '/again', run['secret'])
        return c.getresponse().status == 200
    except (OSError, ValueError, KeyError, http.client.HTTPException):
        return False


def box(text):
    """the last way to say something when no page can"""
    said(text)
    if sys.platform == 'win32' and not sys.stdout:
        ctypes.windll.user32.MessageBoxW(None, text, 'Shot Cam', 0x40)


def live(args, robot, source, parts=None, root=session.ROOT, old=None, rehearsal=False, show=True, port=page.PORT, devices=('auto',)):
    """one session after the other until the person quits. -> the last App"""
    home = HOME if not rehearsal else Path(root)
    home.mkdir(parents=True, exist_ok=True)
    worker.priority(True)
    secret = secrets.token_urlsafe(24)
    server = web = None
    fresh = getattr(args, 'fresh', False)
    while True:
        folder = None if fresh else session.Session.unfinished(root)
        folder = folder or session.Session.new(root)
        if parts:
            session.write_whole(folder.dir / 'parts.json', json.dumps(parts).encode())
        brain = worker.Remote(folder.dir, parts, devices)
        a = app.App(folder, robot, source, brain, rehearsal=rehearsal, notes=getattr(source, 'notes', ()))
        a.proven = (home / 'real_balls.txt').exists()
        a.cal_file = home / 'cal.json'
        try:
            a.cal = session.revive(json.loads(a.cal_file.read_text()))
        except (OSError, ValueError):
            pass
        view = page.View(a, old)
        if server is None:
            server = page.Page(view, a.press, port, secret)
            web = server
            session.write_whole(home / 'run.json', json.dumps({'port': server.port, 'secret': secret}).encode())
            server.start()
            if show:
                server.open()
        server.view, server.press = view, a.press
        t = app.Threads(a)
        t.start()
        try:
            while not a.stop.wait(0.5):
                pass
        except KeyboardInterrupt:
            a.stop.set()
        again = a.work.get('next') == 'over'
        t.close(last=not again)
        fresh = True
        if not again:
            break
    if web:
        web.close()
    return a


def replay(folder, parts=None):
    toy = Path(folder) / 'parts.json'
    if parts is None and toy.exists():
        parts = json.loads(toy.read_text())
    brain, diff = worker.replay(folder, parts, out=Path(folder) / f'replay-{time.strftime("%H%M%S")}')
    t = brain.tuner.table()
    said(f'{len(brain.bursts)} bursts, {sum(b.used for b in brain.kept())} used')
    said('table: ' + ' '.join(f'{d:g}:{v:.1f}' for d, v in zip(t.d, t.v)))
    for line in brain.report:
        said(line)
    for line in brain.wrong:
        said('DIFFERENT ' + line)
    said('DIFFERENT: something is decided otherwise' if brain.wrong else 'identical' if not diff else 'the same decisions, balls and table, not the same bits')
    return int(bool(brain.wrong))


def selftest():
    """every part loads and does one small thing. No camera, no robot"""
    bad = 0

    def step(name, f):
        nonlocal bad
        t = time.perf_counter()
        try:
            say = f() or 'ok'
        except Exception as e:
            bad += 1
            say = f'FAILED {type(e).__name__}: {e}'
        said(f'{name:10} {say} ({time.perf_counter() - t:.1f} s)')

    def eyes():
        e = worker.load(worker.REAL['eyes'])()
        return f"{e.device}, " + ', '.join(f'{k} {v:.0f} ms' for k, v in e.speed.items())

    def disk():
        free = session.free() / 1e9
        if free < 3:
            raise OSError(f'only {free:.1f} GB free')
        return f'{free:.0f} GB free'

    step('disk', disk)
    for name in ('hive', 'search', 'flight'):
        step(name, lambda name=name: worker.load(worker.REAL[name]) and None)
    step('tuner', lambda: f"{worker.load(worker.REAL['tuner'])().table().v[14]:.0f} ticks/s at 54 in before the first ball")
    step('ball net', eyes)
    step('page', lambda: f'{len(page.HTML.read_bytes()) // 1024} kB')
    return int(bool(bad))


def main(argv=None):
    p = argparse.ArgumentParser(prog='shotcam')
    p.add_argument('--replay', metavar='DIR')
    p.add_argument('--rehearse', action='store_true', help='a made-up field, robot and person instead of the real ones')
    p.add_argument('--fast', action='store_true', help='the made-up person drives and loads 3 times as fast')
    p.add_argument('--selftest', action='store_true')
    p.add_argument('--fresh', action='store_true', help="don't go on with an unfinished session")
    args = p.parse_args(argv)
    if args.replay:
        return replay(args.replay)
    if args.selftest:
        return selftest()
    if ask_running():
        return 0
    if args.rehearse:
        from . import rehearsal
        return rehearsal.main(args, live)
    from . import cam, link, tune
    robot = link.Robot()
    source = cam.LiveCam()
    live(args, robot, source, old=tune.current_table())
    return 0


if __name__ == '__main__':
    try:
        sys.exit(main())
    except SystemExit:
        raise
    except BaseException as e:
        HOME.mkdir(parents=True, exist_ok=True)
        (HOME / 'crash.txt').write_text(traceback.format_exc(), encoding='utf-8')
        box(f'Shot Cam could not start: {e}\n\nMore in {HOME / "crash.txt"}')
        sys.exit(1)
