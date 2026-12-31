"""Bad cables and a made-up adb server, for tests. Both listen on 127.0.0.1 with a free port."""
import random
import select
import socket
import threading
from collections import deque
from time import perf_counter


def _end(*socks):
    for s in socks:
        try:
            s.shutdown(socket.SHUT_RDWR)
        except OSError:
            pass


def _both(way, a, b):
    """way(a, b) and way(b, a) at once; closed when both are done"""
    t = threading.Thread(target=way, args=(b, a), daemon=True)
    t.start()
    way(a, b)
    t.join()
    a.close()
    b.close()


class Proxy:
    """passes bytes on, late (base + 0..jitter s, order kept), now and then broken. cut(): both ends closed. mute(s): nothing passes, nothing closes"""

    def __init__(self, target, base=0.0, jitter=0.0, garble=0.0, twice=0.0, seed=0):
        self.target, self.base, self.jitter, self.garble, self.twice = target, base, jitter, garble, twice
        self.rng, self.muted, self.pairs, self.closed, self.refuse = random.Random(seed), 0.0, [], False, False
        self.server = socket.create_server(('127.0.0.1', 0))
        self.port = self.server.getsockname()[1]
        threading.Thread(target=self._accept, daemon=True).start()

    def _accept(self):
        while not self.closed:
            try:
                a, _ = self.server.accept()
                if self.refuse:
                    a.close()
                    continue
                b = socket.create_connection(('127.0.0.1', self.target), 2)
            except OSError:
                if not self.closed:
                    a.close()
                continue
            for s in (a, b):
                s.setsockopt(socket.IPPROTO_TCP, socket.TCP_NODELAY, 1)
            self.pairs.append((a, b))
            threading.Thread(target=_both, args=(self._pass, a, b), daemon=True).start()

    def _spoil(self, data):
        if self.garble and self.rng.random() < self.garble:
            data = bytearray(data)
            for _ in range(self.rng.randint(1, 4)):
                data[self.rng.randrange(len(data))] = self.rng.randrange(256)
        if self.twice and self.rng.random() < self.twice and data.endswith(b'\n'):
            data = bytes(data) * 2
        return bytes(data)

    def _pass(self, a, b):
        q, last = deque(), 0.0
        try:
            while not self.closed:
                now = perf_counter()
                wait = max(0.0, min(0.05, q[0][0] - now)) if q else 0.05
                if select.select([a], [], [], wait)[0]:
                    data = a.recv(65536)
                    if not data:
                        break
                    last = max(last, perf_counter() + self.base + self.rng.random() * self.jitter)
                    q.append((last, self._spoil(data)))
                if perf_counter() < self.muted:
                    continue
                while q and q[0][0] <= perf_counter():
                    b.sendall(q.popleft()[1])
        except (OSError, ValueError):
            pass
        _end(a, b)

    def cut(self):
        pairs, self.pairs = self.pairs, []
        for a, b in pairs:
            _end(a, b)

    def mute(self, seconds):
        self.muted = perf_counter() + seconds

    def close(self):
        self.closed = True
        self.cut()
        self.server.close()


class FakeAdb:
    """an adb server as adb's docs describe it: 4 hex digits + text in, OKAY / FAIL out. asked: everything anyone wanted"""

    def __init__(self, devices=(), ports=None, port=0):
        self.devices, self.ports, self.asked, self.trackers, self.streams = list(devices), dict(ports or {}), [], [], []
        self.closed = False
        self.server = socket.create_server(('127.0.0.1', port))
        self.address = self.server.getsockname()
        threading.Thread(target=self._accept, daemon=True).start()

    def _accept(self):
        while not self.closed:
            try:
                s, _ = self.server.accept()
            except OSError:
                return
            threading.Thread(target=self._serve, args=(s,), daemon=True).start()

    def _list(self):
        t = ''.join(f'{a}\t{b}\n' for a, b in self.devices)
        return f'{len(t):04x}{t}'.encode()

    def set(self, *devices):
        gone = {a for a, _ in self.devices} - {a for a, _ in devices}
        self.devices = list(devices)
        for t in list(self.trackers):
            try:
                t.sendall(self._list())
            except OSError:
                self.trackers.remove(t)
        for serial, s in list(self.streams):
            if serial in gone:
                _end(s)

    def _serve(self, s):
        serial = None
        f = s.makefile('rb')

        def fail(why):
            s.sendall(f'FAIL{len(why):04x}{why}'.encode())
            s.close()

        try:
            while True:
                n = f.read(4)
                if len(n) < 4:
                    return s.close()
                q = f.read(int(n, 16)).decode()
                self.asked.append(q)
                state = dict(self.devices)
                if q == 'host:track-devices':
                    s.sendall(b'OKAY' + self._list())
                    self.trackers.append(s)
                    return
                if q.startswith('host:transport:'):
                    serial = q[15:]
                    if state.get(serial) != 'device':
                        return fail(f"device '{serial}' not found" if serial not in state else f'device {state[serial]}.')
                    s.sendall(b'OKAY')
                elif q.startswith('tcp:') and serial:
                    to = self.ports.get(serial)
                    try:
                        b = socket.create_connection(('127.0.0.1', to), 0.3)
                    except (OSError, TypeError):
                        return fail('closed')
                    s.sendall(b'OKAY')
                    self.streams.append((serial, s))
                    f.close()
                    return _both(self._pipe, s, b)
                else:
                    return fail('unknown host service')
        except (OSError, ValueError):
            pass

    @staticmethod
    def _pipe(a, b):
        try:
            while data := a.recv(65536):
                b.sendall(data)
        except OSError:
            pass
        _end(a, b)

    def close(self):
        """as if another program ended it"""
        self.closed = True
        self.server.close()
        for s in [*self.trackers, *(s for _, s in self.streams)]:
            _end(s)
            s.close()
