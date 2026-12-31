"""The session folder. Raw files are the truth: jobs.jsonl says what was asked in which order, frames/ and state.jsonl what was seen."""
import dataclasses
import json
import os
import shutil
import struct
import threading
import time
import zlib
from pathlib import Path

import numpy as np

from . import types
from .types import Frame

ROOT = Path(__file__).resolve().parents[1] / 'sessions'
HEAD = struct.Struct('<ddI')
GO_ON_S = 6 * 3600
MIN_FREE = 3e9
KINDS = {c.__name__: c for c in vars(types).values() if dataclasses.is_dataclass(c)}


def plain(o):
    """dataclasses and arrays -> json, exact: floats survive the round trip bit for bit"""
    if dataclasses.is_dataclass(o) and not isinstance(o, type):
        names = [f.name for f in dataclasses.fields(o)]
        more = {k: plain(v) for k, v in vars(o).items() if k not in names and k != 'ref'}  # what a module hung on it for a later step
        if 'ref' in vars(o):
            more['had_ref'] = True  # a whole picture: Brain makes it again from the job's frames
        return {'_': type(o).__name__, **{k: plain(getattr(o, k)) for k in names}, **({'_more': more} if more else {})}
    if isinstance(o, np.ndarray):
        return {'_a': o.astype(float).tolist()}
    if isinstance(o, np.generic):
        return o.item()
    if isinstance(o, dict):
        return {str(k): plain(v) for k, v in o.items()}
    if isinstance(o, (list, tuple)):
        return [plain(v) for v in o]
    return o


def revive(o):
    if isinstance(o, list):
        return [revive(v) for v in o]
    if not isinstance(o, dict):
        return o
    if '_a' in o:
        return np.array(o['_a'], float)
    if o.get('_') in KINDS:
        kind = KINDS[o['_']]
        names = {f.name for f in dataclasses.fields(kind)}
        x = kind(**{k: revive(v) for k, v in o.items() if k in names})
        vars(x).update(revive(o.get('_more', {})))
        return x
    return {k: revive(v) for k, v in o.items()}


def line(o):
    s = json.dumps(plain(o), separators=(',', ':'))
    return f'{zlib.crc32(s.encode()):08x} {s}\n'


def read(path):
    """-> records, number of broken lines. A line torn by a crash is skipped, never guessed"""
    out, bad = [], 0
    if not Path(path).exists():
        return out, bad
    for raw in Path(path).read_bytes().split(b'\n'):
        if not raw.strip():
            continue
        try:
            if int(raw[:8], 16) != zlib.crc32(raw[9:]):
                raise ValueError
            out.append(json.loads(raw[9:]))
        except ValueError:
            bad += 1
    return out, bad


class Log:
    def __init__(self, path, sync=False):
        self.path, self.sync, self.lock = Path(path), sync, threading.Lock()
        torn = self.path.exists() and self.path.stat().st_size and self.path.read_bytes()[-1:] != b'\n'
        self.f = open(self.path, 'ab')
        if torn:
            self.f.write(b'\n')

    def add(self, o):
        raw = line(o).encode()
        with self.lock:
            if self.f.closed:
                return
            self.f.write(raw)
            self.f.flush()
            if self.sync:
                os.fsync(self.f.fileno())

    def close(self):
        with self.lock:
            self.f.close()


def write_whole(path, data):
    """there or not there, never half"""
    part = Path(str(path) + '.part')
    with open(part, 'wb') as f:
        f.write(data)
        f.flush()
        os.fsync(f.fileno())
    for n in range(20):
        try:
            return os.replace(part, path)
        except PermissionError:
            # Windows' virus scanner looks at a new file for a moment
            if n == 19:
                raise
            time.sleep(.05)


class Session:
    LOGS = {'jobs': True, 'pose': True, 'bursts': True, 'checks': True, 'state': False, 'want': False}

    def __init__(self, folder, write=True, log='log.txt'):
        self.dir, self.log = Path(folder), log
        self.write = write
        self.logs = {}
        if write:
            (self.dir / 'frames').mkdir(parents=True, exist_ok=True)
            self.logs = {k: Log(self.dir / f'{k}.jsonl', sync) for k, sync in self.LOGS.items()}

    @classmethod
    def new(cls, root=ROOT, name=None):
        name = name or time.strftime('%Y%m%d-%H%M%S')
        folder, i = Path(root) / name, 1
        while folder.exists():
            i += 1
            folder = Path(root) / f'{name}-{i}'
        return cls(folder)

    @classmethod
    def unfinished(cls, root=ROOT, now=None):
        """the newest folder if it's from the last hours, has a burst in it and no end"""
        now = now or time.time()
        for d in sorted((p for p in Path(root).glob('*') if p.is_dir() and p.name[:1].isdigit()), key=lambda p: p.name, reverse=True)[:1]:
            jobs = d / 'jobs.jsonl'
            if jobs.exists() and now - jobs.stat().st_mtime < GO_ON_S and not (d / 'end.json').exists() and any(j['job'] == 'burst' for j in read(jobs)[0]):
                return cls(d)
        return None

    def add(self, log, o):
        if self.write:
            self.logs[log].add(o)

    def read(self, log):
        return read(self.dir / f'{log}.jsonl')[0]

    def end(self, why):
        if self.write:
            write_whole(self.dir / 'end.json', json.dumps({'why': why, 'at': time.strftime('%Y-%m-%d %H:%M:%S')}).encode())

    def table(self, o):
        if self.write:
            write_whole(self.dir / 'table.json', json.dumps(plain(o)).encode())

    def say(self, text):
        if not self.write:
            return
        with open(self.dir / self.log, 'a', encoding='utf-8') as f:
            f.write(time.strftime('%H:%M:%S ') + text.rstrip() + '\n')

    def save_frames(self, name, frames):
        raw = b''.join(HEAD.pack(f.t, f.t_arrive, len(f.jpeg)) + f.jpeg for f in frames)
        write_whole(self.dir / 'frames' / f'{name}.bin', raw)
        return zlib.crc32(raw)

    def frames(self, name, crc=None):
        """n counts inside this file only: the camera's own isn't kept. Copies were left out before writing, gaps show in t"""
        raw = (self.dir / 'frames' / f'{name}.bin').read_bytes()
        if crc is not None and zlib.crc32(raw) != crc:
            raise OSError(f'the pictures of {name} are damaged on the disk')
        out, i = [], 0
        while i + HEAD.size <= len(raw):
            t, arrive, n = HEAD.unpack_from(raw, i)
            i += HEAD.size
            out.append(Frame(len(out), t, arrive, 'file', raw[i:i + n]))
            i += n
        return out

    def size(self):
        return sum(p.stat().st_size for p in self.dir.rglob('*') if p.is_file())

    def close(self):
        for log in self.logs.values():
            log.close()


def free(root=ROOT):
    p = Path(root)
    while not p.exists():
        p = p.parent
    return shutil.disk_usage(p).free


def pictures(root=ROOT):
    """every file with a picture in it"""
    return [p for d in Path(root).glob('*') if d.is_dir() for p in [*d.glob('frames/*.bin'), *d.glob('sheet_*.jpg')]]
