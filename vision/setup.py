"""Makes Shot Cam run on this laptop: python vision/setup.py   (again after an update: only what changed is done)
.run (its own Python with pinned packages, about 155 MB from PyPI), the C kernels, a check of everything, the desktop icon. Never opens the camera, never a window."""
import argparse
import base64
import ctypes
import hashlib
import json
import os
import shutil
import subprocess
import sys
import time
from pathlib import Path

HERE = Path(__file__).resolve().parent
KERNEL = HERE / 'shotcam' / 'kernel'
HIDE = 0x08000000 if os.name == 'nt' else 0
PYTHONS = ((3, 12), (3, 13), (3, 14))
# sha256 of the win_amd64 wheels for Python 3.12, 3.13, 3.14 (pypi.org, 2026-12-30)
PINS = {
    'numpy==2.4.6': ['d8e8286dd7cea7895157318d1b91cdacac64c479f3cbc8dce548331728484751', 'c4fc99836233ea196540b17ab0983aff60ed07941751930f5f4d05bc3b3b7359',
                     'b507f5c4c1d508876d1819b6bf9a49d365b96320b5d4993426b33a23ca4b8261'],
    'scipy==1.18.1': ['5e4d44984abc0020154ea81b247adeddcc3ac5527b975ff798bd1ba0adc513c2', '559ed65f60c1af5a03f3912605a1b5114f522c7c32fb23c3376ae8f03219fe28',
                      '78a0d7c918e74a232394117160e7e3db503377572a45bcef8826e4ab8a35feba'],
    'opencv-python==5.1.0.95': ['ab505983b1c1e21e89b5c43bf59cccc805b8aa7981f4385a17812efa63ceccb9'],
    'av==19.1.0': ['08f65c244f6101d295d0562d7fccec842322c6835559054408d5a07a47b85bd7'],
    'onnxruntime-directml==1.24.4': ['f2ecb68b7b7b259d2ef3112ae760149f9b5a1e7c0fbb73d539da6250a648a614', '2f1031cb2281e5b27cca9efe0b9399317c7286e4d226f7a79d4ab79bbd94d19e',
                                     '51d86bb949488e572b00422f344990a4a81d982416d73b6c0e4ced2bcd423d19'],
}
# only when Windows lacks Microsoft's C++ files, which onnxruntime.dll needs
MSVC = {'msvc-runtime==14.51.36231': ['89f70d1a37bb64164cdb09d02dd82d6b1400e1310be2995b4ed5a9f23efe2222', 'f3c3ac4f733a774f6ae209567e533bfde6f72dc1c10977733bfe09ce01e5b624',
                                      '55a017355394fa78f87dbab6967cf2131398671ca0a77f8c97dadfc6c6f3de38']}
CONV = ('CAg6lgEKIgoBeAoBdxIBeSIEQ29udioRCgRwYWRzQAFAAUABQAGgAQcSAWcqMwgBCAEIAwgDEAFCAXdKJM3MzD3NzMw9zczMPc3MzD3NzMw9zczMPc3MzD3NzMw9zczMPVobCgF4EhYKFAgBEhAKAggBCgIIAQoCCAgKAggI'
        'YhsKAXkSFgoUCAESEAoCCAEKAggBCgIICAoCCAhCBAoAEBE=')


class Stop(Exception):
    pass


class Say:
    def __init__(self, file):
        file.parent.mkdir(parents=True, exist_ok=True)
        self.f = open(file, 'a', encoding='utf-8')
        self.f.write(time.strftime('\n== %Y-%m-%d %H:%M:%S\n'))

    def __call__(self, text):
        self.f.write(text + '\n')
        self.f.flush()
        if sys.stdout:
            print(text, flush=True)


def run(cmd, log, **kw):
    """hidden, output into the log"""
    p = subprocess.run([str(c) for c in cmd], stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, creationflags=HIDE, **kw)
    text = p.stdout.decode(errors='replace')
    log.f.write('> ' + ' '.join(str(c) for c in cmd) + '\n' + text + '\n')
    log.f.flush()
    return p.returncode, text


def console_python():
    """python.exe even when we run in pythonw.exe: that one has no hidden console to hand on, so venv's own child would open a terminal window"""
    p = Path(sys.executable)
    return p.with_name('python.exe') if p.name.lower() == 'pythonw.exe' and p.with_name('python.exe').exists() else p


def python_of(env):
    return env / ('Scripts/python.exe' if os.name == 'nt' else 'bin/python')


def packages(env, log):
    if sys.version_info[:2] not in PYTHONS or sys.maxsize < 2 ** 32:
        raise Stop(f'this is Python {sys.version.split()[0]}. Shot Cam needs 64-bit Python 3.12, 3.13 or 3.14 (python.org)')
    if os.name != 'nt':
        raise Stop('Shot Cam runs on Windows only')
    need = dict(PINS)
    if not (Path(os.environ['SystemRoot']) / 'System32' / 'msvcp140.dll').exists():
        need |= MSVC
    text = ''.join(f'{p}' + ''.join(f' \\\n    --hash=sha256:{h}' for h in hs) + '\n' for p, hs in need.items())
    want = hashlib.sha256((text + sys.version).encode()).hexdigest()
    mark = env / 'packages.sha256'
    if mark.exists() and mark.read_text() == want and python_of(env).exists():
        return log('packages: already there')
    t = time.time()
    if not python_of(env).exists():
        code, out = run([console_python(), '-m', 'venv', env], log)
        if code:
            raise Stop('making the Python folder failed: ' + out.strip()[-300:])
    wanted = env / 'requirements.txt'
    wanted.write_text(text)
    log('packages: getting them (about 155 MB the first time)')
    code, out = run([python_of(env), '-m', 'pip', 'install', '--disable-pip-version-check', '--no-input', '--require-hashes', '--no-deps', '--only-binary', ':all:', '--index-url', 'https://pypi.org/simple', '-r', wanted], log)
    if code:
        why = 'no internet?' if 'Max retries' in out or 'connection' in out.lower() else out.strip()[-400:]
        raise Stop('getting the packages failed: ' + why)
    mark.write_text(want)
    log(f'packages: done in {time.time() - t:.0f} s')


def find_gcc():
    for g in (shutil.which('gcc'), 'C:/msys64/ucrt64/bin/gcc.exe', 'C:/msys64/mingw64/bin/gcc.exe', 'C:/mingw64/bin/gcc.exe'):
        if g and Path(g).exists():
            return Path(g)
    return None


def loader():
    sys.path.insert(0, str(HERE))
    from shotcam.kernel import load
    return load


def swap(new, dll):
    """new takes dll's place, also while Shot Cam runs with the old one"""
    try:
        os.replace(new, dll)
    except OSError:
        try:
            os.rename(dll, dll.with_name(f'kernel-{int(time.time())}.old.dll'))
            os.replace(new, dll)
        except OSError:
            raise Stop('kernel.dll is in use: close Shot Cam and run setup again') from None


def kernels(log, folder=KERNEL):
    """all kernel/*.c -> kernel.dll through kernel/load.py. With gcc a copy goes to kernel/bin (in git) with the stamps of its sources; without gcc that copy is used, if it fits"""
    load, src, dll, mark, ship = loader(), sorted(folder.glob('*.c')), folder / 'kernel.dll', folder / 'kernel.json', folder / 'bin'
    if not src:
        return log('kernels: no C files yet')
    want = {f.stem: load.stamp(f.stem, folder) for f in src}

    def made(d, m):
        """the stamps d was made from, {} if d isn't the file m tells of"""
        try:
            x = json.loads(m.read_text(encoding='utf-8'))
            return x['sources'] if x['dll'] == hashlib.sha256(d.read_bytes()).hexdigest() else {}
        except (OSError, ValueError, KeyError):
            return {}

    def tell(d, m):
        m.write_text(json.dumps({'sources': want, 'dll': hashlib.sha256(d.read_bytes()).hexdigest()}, indent=1) + '\n', encoding='utf-8')

    shipped, gcc = made(ship / 'kernel.dll', ship / 'kernel.json'), find_gcc()
    if made(dll, mark) != want:
        part = folder / f'kernel-{os.getpid()}.new.dll'
        if shipped == want:
            shutil.copyfile(ship / 'kernel.dll', part)
            how = 'the ready one from kernel/bin'
        elif gcc:
            os.environ['PATH'] = f'{gcc.parent}{os.pathsep}{os.environ["PATH"]}'
            try:
                load.build(list(want), part, here=folder)
            except load.Stale as x:
                raise Stop(f'building the kernels failed: {x}') from None
            how = 'built from ' + ', '.join(f.name for f in src)
        else:
            old = [f'{n}.c' for n in want if shipped.get(n) != want[n]]
            raise Stop('no gcc on this PC, and the ready library in shotcam/kernel/bin ' + (f'is older than {", ".join(old)}' if shipped else 'is missing or damaged') +
                       ': run setup once on a laptop with gcc and commit kernel/bin, or install MSYS2 (msys2.org) with mingw-w64-ucrt-x86_64-gcc')
        swap(part, dll)
        tell(dll, mark)
        log('kernels: ' + how)
    else:
        log('kernels: already there')
    if shipped != want:
        ship.mkdir(exist_ok=True)
        shutil.copyfile(dll, ship / 'kernel.dll')
        tell(ship / 'kernel.dll', ship / 'kernel.json')
        log('kernels: copy for laptops without gcc in kernel/bin (commit it)')


def shortcut(where, env, log, icon=None):
    """Shot Cam.lnk: pythonw (no console) -m shotcam, in vision/"""
    sys.path.insert(0, str(HERE))
    from shotcam import camctl as c
    c.ole()
    link, file = ctypes.c_void_p(), None
    clsid, iid, ifile = c.guid('00021401-0000-0000-C000-000000000046'), c.guid('000214F9-0000-0000-C000-000000000046'), c.guid('0000010B-0000-0000-C000-000000000046')
    if ctypes.WinDLL('ole32').CoCreateInstance(ctypes.byref(clsid), None, 1, ctypes.byref(iid), ctypes.byref(link)):
        raise Stop('Windows made no shortcut')
    text = ctypes.c_wchar_p
    try:
        for slot, value in ((20, env / 'Scripts' / 'pythonw.exe'), (11, '-m shotcam'), (9, HERE), (7, 'Shot Cam: tunes the flywheel table with the webcam')):
            if c.call(link, slot, text(str(value))):
                raise Stop('Windows made no shortcut')
        if icon:
            c.call(link, 17, text(str(icon)), ctypes.c_int(0))
        file, target = c.ask(link, ifile), Path(where) / 'Shot Cam.lnk'
        if file is None or c.call(file, 6, text(str(target)), ctypes.c_int(1)):
            raise Stop(f'no shortcut could be put into {where}')
    finally:
        c.drop(file)
        c.drop(link)
    log(f'icon: {target}')
    return target


def desktop():
    """also right when OneDrive has moved it"""
    sys.path.insert(0, str(HERE))
    from shotcam import camctl as c
    p = ctypes.c_void_p()
    ctypes.WinDLL('shell32').SHGetKnownFolderPath(ctypes.byref(c.guid('B4BFCC3A-DB2C-424C-B029-7FE99A87C641')), 0, None, ctypes.byref(p))
    if not p.value:
        return Path.home() / 'Desktop'
    s = ctypes.wstring_at(p.value)
    ctypes.WinDLL('ole32').CoTaskMemFree(p)
    return Path(s)


# --- the check, run by .run's own Python

def check():
    """-> [(name, ok, text)]"""
    out = []

    def test(name):
        def go(f):
            t = time.perf_counter()
            try:
                out.append((name, True, f'{f()} ({time.perf_counter() - t:.1f} s)'))
            except Exception as x:
                out.append((name, False, f'{type(x).__name__}: {x}'))
        return go

    @test('versions')
    def _():
        from importlib.metadata import version
        got = {p.split('==')[0]: version(p.split('==')[0]) for p in PINS}
        wrong = [f'{k} {v}' for k, v in got.items() if f'{k}=={v}' not in PINS]
        if wrong:
            raise RuntimeError('not the pinned ones: ' + ', '.join(wrong))
        return ', '.join(f'{k} {v}' for k, v in got.items())

    @test('pictures')
    def _():
        import cv2
        import numpy as np
        im = np.random.default_rng(0).integers(0, 255, (1080, 1920, 3), 'u1')
        j = cv2.imencode('.jpg', cv2.GaussianBlur(im, (0, 0), 3), [1, 95])[1]
        if cv2.imdecode(j, cv2.IMREAD_REDUCED_GRAYSCALE_8).shape != (135, 240):
            raise RuntimeError('JPEG does not work')
        return 'JPEG works'

    @test('camera driver')
    def _():
        import av
        if 'dshow' not in av.formats_available:
            raise RuntimeError('PyAV without DirectShow')
        return 'DirectShow is in PyAV; the camera itself was not opened'

    @test('maths')
    def _():
        import numpy as np
        from scipy import optimize
        r = optimize.least_squares(lambda x: np.array([x[0] - 3, 10 * (x[1] - x[0] ** 2)]), [0, 0])
        if not np.allclose(r.x, [3, 9], atol=1e-4):
            raise RuntimeError('SciPy is wrong')
        return 'SciPy works'

    def net(provider):
        import numpy as np
        import onnxruntime as ort
        ort.set_default_logger_severity(3)
        s = ort.InferenceSession(base64.b64decode(CONV), providers=[provider])
        if s.get_providers()[0] != provider:
            raise RuntimeError(f'{provider} did not start')
        y = s.run(None, {'x': np.ones((1, 1, 8, 8), 'f4')})[0]
        if abs(y[0, 0, 4, 4] - 0.9) > 1e-3:
            raise RuntimeError(f'wrong result {y[0, 0, 4, 4]}')
        return f'{provider} works'

    test('net on the processor')(lambda: net('CPUExecutionProvider'))
    test('net on the graphics card')(lambda: net('DmlExecutionProvider'))

    @test('kernels')
    def _():
        if not (KERNEL / 'kernel.dll').exists():
            if not list(KERNEL.glob('*.c')):
                return 'none yet'
            raise RuntimeError('kernel.dll is missing')
        k, load = ctypes.CDLL(str(KERNEL / 'kernel.dll')), loader()
        for n in exported(KERNEL):
            getattr(k, n)
        said, bad = [], []
        for n in sorted(f.stem for f in KERNEL.glob('*.c')):
            has, want = load.built_from(k, n), load.stamp(n)
            said.append(f'{n} {has}')
            if n not in load.sources():
                bad.append(f'{n}.c has no {n}_stamp() (kernel/README.md)')
            elif has != want:
                bad.append(f'{n}: the library is from {has or "nothing"}, the source is {want}')
        if bad:
            raise RuntimeError('; '.join(bad))
        return ', '.join(said) + ' = their sources'

    @test('trained nets')
    def _():
        d = HERE / 'shotcam' / 'models'
        gone = [n for n in ('ball.onnx', 'ball_int8.onnx', 'card.json') if not (d / n).exists()]
        if gone:
            raise RuntimeError('missing in shotcam/models: ' + ', '.join(gone))
        wrong = [k for k, h in hashes(json.loads((d / 'card.json').read_text(encoding='utf-8'))) if (d / k).exists() and hashlib.sha256((d / k).read_bytes()).hexdigest() != h]
        if wrong:
            raise RuntimeError('not the files card.json tells of: ' + ', '.join(wrong))
        return 'there'

    @test('own modules')
    def _():
        sys.path.insert(0, str(HERE))
        import importlib
        mods = sorted(p.stem for p in (HERE / 'shotcam').glob('*.py') if p.stem not in ('__main__', '__init__'))
        bad = []
        for m in mods:
            try:
                importlib.import_module('shotcam.' + m)
            except Exception as x:
                bad.append(f'{m} ({type(x).__name__}: {x})')
        if bad:
            raise RuntimeError(', '.join(bad))
        return f'{len(mods)} load'

    @test('space')
    def _():
        free = shutil.disk_usage(HERE).free / 1e9
        if free < 3:
            raise RuntimeError(f'only {free:.1f} GB free, 3 are needed')
        return f'{free:.0f} GB free'

    return out


def hashes(card):
    """(file.onnx, sha256) wherever card.json has them"""
    if isinstance(card, dict):
        for k, v in card.items():
            h = v.get('sha256') if isinstance(v, dict) else v
            if k.endswith('.onnx') and isinstance(h, str) and len(h) == 64:
                yield k, h
            yield from hashes(v)


def selftest(env, log):
    """the program's own: loads every part and times the net on this laptop's devices"""
    if not (HERE / 'shotcam' / '__main__.py').exists():
        return
    try:
        code, out = run([python_of(env), '-m', 'shotcam', '--selftest'], log, cwd=HERE, timeout=300)
    except subprocess.TimeoutExpired:
        raise Stop("the program's own test did not end in 5 minutes") from None
    for x in out.strip().splitlines()[-12:]:
        log('     ' + x)
    if code:
        raise Stop("the program's own test failed")


def exported(folder):
    """names after API in the C files"""
    import re
    return [n for c in sorted(folder.glob('*.c')) for n in re.findall(r'^API\s+(?:const\s+)?\w+[\s*]+(\w+)\s*\(', c.read_text(encoding='utf-8'), re.M)]


SOFT = {'net on the graphics card'}  # slower without it, not broken


def main(argv=None):
    a = argparse.ArgumentParser(description=__doc__)
    a.add_argument('--env', type=Path, default=HERE / '.run', help='where the Python folder goes')
    a.add_argument('--desktop', type=Path, help='where the icon goes (default: the desktop)')
    a.add_argument('--no-icon', action='store_true')
    a.add_argument('--no-pip', action='store_true', help='leave the packages as they are')
    a.add_argument('--check', action='store_true', help='only check what is there')
    a.add_argument('--inside', action='store_true', help=argparse.SUPPRESS)
    a = a.parse_args(argv)
    if a.inside:
        print(json.dumps(check()))
        return 0
    log = Say(a.env / 'setup.log')
    try:
        if not a.check:
            if not a.no_pip:
                packages(a.env, log)
            kernels(log)
        if not python_of(a.env).exists():
            raise Stop(f'{a.env} is not there yet: run setup.py without --check and --no-pip')
        code, out = run([python_of(a.env), HERE / 'setup.py', '--inside'], log, cwd=HERE)
        line = next((x for x in reversed(out.splitlines()) if x.startswith('[[')), None)
        if line is None:
            raise Stop(f'the check broke off (code {code & 0xFFFFFFFF:#x}): ' + out.strip()[-400:])
        bad = []
        for name, ok, text in json.loads(line):
            log(f"{'ok  ' if ok else 'slow' if name in SOFT else 'BAD '} {name}: {text}")
            bad += [] if ok or name in SOFT else [name]
        if bad:
            raise Stop('not ready: ' + ', '.join(bad))
        selftest(a.env, log)
        if not a.check and not a.no_icon:
            shortcut(a.desktop or desktop(), a.env, log)
        log('Shot Cam is ready.')
        return 0
    except Stop as x:
        log('STOPPED: ' + str(x))
        return 1


if __name__ == '__main__':
    sys.exit(main())
