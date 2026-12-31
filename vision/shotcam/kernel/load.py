"""load('rim') -> the C library built from the kernel/rim.c that lies here now, never another one (README.md). Only the standard library, so setup.py can use it too."""
import ctypes
import hashlib
import os
import platform
import re
import shutil
import subprocess
import tempfile
import time
from pathlib import Path

HERE = Path(__file__).resolve().parent
EXT = '.dll' if os.name == 'nt' else '.so'


class Stale(RuntimeError):
    pass


def stamp(name, here=HERE):
    """of the source text; line ends don't count, git may change them"""
    return hashlib.sha256((Path(here) / f'{name}.c').read_bytes().replace(b'\r\n', b'\n')).hexdigest()[:12]


def built_from(lib, name):
    """the stamp compiled into a loaded library, '' if it has none"""
    try:
        f = getattr(lib, f'{name}_stamp')
    except AttributeError:
        return ''
    f.restype, f.argtypes = ctypes.c_char_p, []
    return f().decode()


def command(names, out, here=HERE):
    """the gcc call for these sources; every one gets its stamp"""
    x86 = platform.machine().lower() in ('amd64', 'x86_64')
    gcc = shutil.which('gcc')
    if not gcc:
        raise Stale(f'the C kernel ({", ".join(names)}) has to be built and there is no gcc: install MSYS2, then python vision/setup.py')
    return [gcc, '-O3', *(['-march=x86-64-v3'] if x86 else []), '-fno-math-errno', '-shared', '-fPIC', *(['-static'] if os.name == 'nt' else []),
            *[f'-D{n.upper()}_STAMP="{stamp(n, here)}"' for n in names], '-o', str(out), *[str(Path(here) / f'{n}.c') for n in names], '-lm']


def build(names, out, here=HERE):
    """whole or not at all; a library somebody has loaded is never written to"""
    out = Path(out)
    part = out.with_name(f'{out.stem}-{os.getpid()}.part{EXT}')
    for k in range(5):  # on a full PC gcc loses its own object file now and then: its own folder, and again. An error in the source isn't tried twice
        with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as d:
            p = subprocess.run(command(names, part, here), capture_output=True, text=True, env={**os.environ, 'TMP': d, 'TEMP': d, 'TMPDIR': d}, creationflags=getattr(subprocess, 'CREATE_NO_WINDOW', 0))
        if p.returncode == 0 or ' error: ' in p.stderr:
            break
        time.sleep(.3 * k)
    if p.returncode:
        raise Stale(f'gcc could not build {", ".join(names)} (exit {p.returncode}):\n{p.stderr[-2000:]}')
    try:
        os.replace(part, out)
    except OSError:
        if not out.exists():
            raise
    return out


def load(name, abi=None, here=HERE):
    """abi: the number the Python side was written for, if the source has <name>_abi()"""
    here = Path(here)
    want = stamp(name, here)
    own = here / f'{name}-{want}{EXT}'
    for p in (here / f'kernel{EXT}', own):
        if p.exists():
            try:
                lib = ctypes.CDLL(str(p))
            except OSError:
                continue
            if built_from(lib, name) == want:
                break
    else:
        lib = ctypes.CDLL(str(build([name], own, here)))
        if built_from(lib, name) != want:
            raise Stale(f'{name}.c must have: API const char *{name}_stamp(void) {{ return {name.upper()}_STAMP; }}')
    if abi is not None:
        has = getattr(lib, f'{name}_abi')()
        if has != abi:
            raise Stale(f'{name}.c has interface {has}, this program was written for {abi}: restart it')
    return lib


def sources(here=HERE):
    """names of the kernels that carry a stamp"""
    return sorted(p.stem for p in Path(here).glob('*.c') if re.search(rf'\b{p.stem}_stamp\b', p.read_text(encoding='utf-8')))
