"""The page, 127.0.0.1 only. Its buttons work from this page alone: a one-time link makes a cookie, and Host and Origin have to be ours."""
import hmac
import json
import math
import secrets
import socket
import threading
import webbrowser
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import parse_qs, urlsplit

import cv2
import numpy as np

from . import app as words
from . import geom, trust, worker

PORT = 31667
HTML = Path(__file__).with_name('page.html')
BUTTONS = {'stop', 'go', 'again', 'fits', 'doesnt', 'corners', 'clicking', 'tap', 'undo', 'emptied', 'back', 'looked', 'pictures', 'explain', 'install', 'over', 'quit'}
GRADES = {'A': '', 'B': 'counts half', 'X': "doesn't count"}
PATH_S = np.arange(0, 1.0, .04)


def clean(o):
    """json a browser can read: no nan"""
    if isinstance(o, dict):
        return {str(k): clean(v) for k, v in o.items()}
    if isinstance(o, np.ndarray):
        return clean(o.tolist())
    if isinstance(o, (list, tuple)):
        return [clean(v) for v in o]
    if isinstance(o, (float, np.floating)):
        return round(float(o), 3) if math.isfinite(o) else None
    if isinstance(o, np.generic):
        return o.item()
    return o


def drawing(pose):
    """the HIVE as lines in the picture, px"""
    out = []
    for c in geom.COLORS:
        for e in geom.ENDS:
            a, b = (geom.project(pose, geom.rim(c, e, r, pose.tilt[c]))[0] for r in geom.RIMS)
            out += [[*a, a[0]], [*b, b[0]]] + [[a[i], b[i]] for i in range(5)]
    return [np.round(q, 1).tolist() for q in map(np.array, out) if np.isfinite(q).all()]


class View:
    """what the page shows, made from the app's state. Reads only"""

    def __init__(self, app, old=None):
        self.app, self.old = app, old

    def state(self):
        a = self.app
        p, s, live = a.plan or {}, a.state, a.live
        pose = p.get('pose')
        out = {'color': a.color, **dict(zip(('phase', 'big', 'small', 'buttons'), a.face)), 'word': a.word, 'rehearsal': a.rehearsal, 'stopped': bool(a.safe.why), 'burst': a.burst,
               'lights': [{'name': c.name, 'state': c.state, 'say': c.say, 'cure': c.cure} for c in getattr(a, 'checks', [])],
               'device': a.device, 'session': a.session.dir.name, 'size': round(a.size / 1e6), 'eyes': a.safe.blind(a.clock()), 'work': a.work, 'proven': a.proven}
        if pose is not None and pose.support > 0:
            now = pose
            if live.get('ok'):
                now = worker.changed(pose, R=live['R'], t=live['t_vec'], tilt=live['tilt'])
            place = p['place'].state
            out['hive'] = {'lines': drawing(now), 'state': 1 if place in (trust.YELLOW, trust.UNKNOWN) else 2 if a.lost_since else place}
            out['laptop'] = pose.camera
        out['glare'] = [s for s in ((a.glare or {}).get('spots') or []) if s[4] >= .3 and a.glare['share'] >= trust.GLARE]
        out['feet'] = bool(pose is not None and pose.why.startswith('four points') and len(a.four) == 4)
        out['points'] = a.four if p.get('doubt') and p.get('refused', 0) % 3 == 1 and len(a.four) == 4 else None  # clicks that didn't fit: looked at once more, not started anew
        if p.get('opening') is not None:
            self.field(out, p, s)
        if p.get('bursts') is not None:
            self.balls(out, p, pose)
        t = p.get('table')
        if t is not None:
            out['table'] = {'d': t.d, 'v': t.v, 'p': t.p, 'lo': t.lo, 'old': self.old(t.d) if self.old else None, **(p.get('band') or {}), 'balls': sum(len(trust.good(b)) for b in p['bursts'] if b.used),
                            'id': t.id, 'dots': [[b.odo_dist, b.target, b.role] for b in p['bursts'] if b.used]}
            e = p.get('describe') or {}
            out['left'] = len(e.get('left') or []) + 3 * (e.get('phase') == 'learn')
        v = p.get('verdict')
        out['verdict'] = v and {'state': v.state, 'say': v.say}
        d = p.get('doctor')
        out['doctor'] = d and {'say': d[1], 'cure': d[2]}
        out['checks'] = [{'name': c.name, 'state': c.state, 'say': c.say, 'cure': c.cure} for c in p.get('checks', [])]
        return clean(out)

    def field(self, out, p, s):
        op, after = p['opening'], p.get('next')
        out['aim'] = geom.aim_point(op)[:2]
        out['cell'] = p['cell']
        if s and s.get('x') == s.get('x') and s.get('dist') == s.get('dist'):
            out['robot'] = {'x': s['x'], 'y': s['y'], 'h': s['h'], 'dist': s['dist']}
        if after:
            q = worker.stand(op, after, p['pose'].camera)
            if q:
                out['next'] = {'dist': after['dist'], 'role': after['role'], 'at': q[1], 'side': q[0]}

    def balls(self, out, p, pose):
        op = p['opening']
        out['poly'] = op.poly if op is not None else []
        rows = []
        for b in p['bursts'][-3:]:
            for i, k in enumerate(b.balls):
                rows.append({'burst': b.id, 'ball': i, 'u': k.u, 'h': k.h, 'word': words.verdict(k, op) if k.grade != 'X' else 'NOT SURE', 'grade': GRADES[k.grade], 'why': '; '.join([*k.why, *(['not sure if it touched'] if k.p_in is None and k.outcome in ('out', 'bounced') else ['its height counts, but I could not see if it stayed in'] if k.outcome == '?' and k.grade != 'X' else [])]), 'dist': b.odo_dist, 'used': b.used})
            for i in range(b.loaded - len(b.balls)):
                rows.append({'burst': b.id, 'ball': None, 'word': 'NOT SEEN', 'dist': b.odo_dist, 'used': b.used})
        out['balls'] = rows
        out['paths'] = []
        if p['bursts'] and pose is not None:
            for k in p['bursts'][-1].balls:
                out['paths'].append({'word': words.verdict(k, op), 'px': [[m.x, m.y] for m in k.marks]})

    def still(self):
        with self.app.lock:
            return self.app.ring[-1].jpeg if self.app.ring else None

    def picture(self):
        """the newest frame, small, or None"""
        with self.app.lock:
            f = self.app.ring[-1] if self.app.ring else None
        if f is None:
            return None
        if getattr(self, '_pic', (None,))[0] != f.n:
            im = cv2.imdecode(np.frombuffer(f.jpeg, np.uint8), cv2.IMREAD_REDUCED_COLOR_2)
            if im is None:
                return None
            self._pic = f.n, cv2.imencode('.jpg', im, [cv2.IMWRITE_JPEG_QUALITY, 75])[1].tobytes()
        return self._pic[1]


class Page:
    """serves View, passes presses on"""

    def __init__(self, view, press, port=PORT, secret=None):
        self.view, self.press, self.port = view, press, port
        self.keys, self.cookie = set(), secrets.token_urlsafe(24)
        self.secret = secret  # lets a second start of the program ask for a new link
        page = self

        class Handler(BaseHTTPRequestHandler):
            protocol_version = 'HTTP/1.1'
            timeout = 20

            def do_GET(self):
                page.get(self)

            def do_POST(self):
                page.post(self)

            def log_message(self, *a):
                pass

        class Server(ThreadingHTTPServer):
            daemon_threads = True
            # on Windows "reuse" would let a second program sit on our port
            allow_reuse_address = False

            def server_bind(self):
                if hasattr(socket, 'SO_EXCLUSIVEADDRUSE'):
                    self.socket.setsockopt(socket.SOL_SOCKET, socket.SO_EXCLUSIVEADDRUSE, 1)
                super().server_bind()

            def handle_error(self, request, address):
                pass

        self.server = Server(('127.0.0.1', port), Handler)
        self.port = self.server.server_address[1]
        self.hosts = {f'127.0.0.1:{self.port}', f'localhost:{self.port}'}
        self.thread = threading.Thread(target=self.server.serve_forever, args=(0.2,), name='page', daemon=True)

    def start(self):
        self.thread.start()

    def close(self):
        self.server.shutdown()
        self.server.server_close()

    def link(self):
        """works once"""
        k = secrets.token_urlsafe(24)
        self.keys.add(k)
        return f'http://127.0.0.1:{self.port}/?k={k}'

    def open(self):
        webbrowser.open(self.link())

    # ---- answers

    def send(self, h, code, body=b'', kind='text/plain; charset=utf-8', **more):
        h.send_response(code)
        h.send_header('Content-Type', kind)
        h.send_header('Content-Length', str(len(body)))
        h.send_header('Cache-Control', 'no-store')
        h.send_header('X-Content-Type-Options', 'nosniff')
        h.send_header('X-Frame-Options', 'DENY')
        h.send_header('Referrer-Policy', 'no-referrer')
        h.send_header('Cross-Origin-Resource-Policy', 'same-origin')
        h.send_header('Content-Security-Policy', "default-src 'none'; img-src 'self' blob:; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
        for k, v in more.items():
            h.send_header(k.replace('_', '-'), v)
        h.end_headers()
        if h.command != 'HEAD':
            h.wfile.write(body)

    def ours(self, h):
        """a name that points here from outside (DNS rebinding) has another Host"""
        return h.headers.get('Host', '') in self.hosts

    def known(self, h):
        for part in h.headers.get('Cookie', '').split(';'):
            k, _, v = part.strip().partition('=')
            if k == 'shotcam' and hmac.compare_digest(v.encode(), self.cookie.encode()):
                return True
        return False

    def get(self, h):
        if not self.ours(h):
            return self.send(h, 403, b'no')
        u = urlsplit(h.path)
        key = parse_qs(u.query).get('k', [''])[0]
        if u.path == '/' and key in self.keys:
            self.keys.discard(key)
            return self.send(h, 303, Location='/', Set_Cookie=f'shotcam={self.cookie}; HttpOnly; SameSite=Strict; Path=/')
        if not self.known(h):
            return self.send(h, 403, b'Start Shot Cam from its shortcut: it opens this page itself.')
        try:
            if u.path == '/':
                return self.send(h, 200, HTML.read_bytes(), 'text/html; charset=utf-8')
            if u.path == '/state':
                return self.send(h, 200, json.dumps(self.view.state()).encode(), 'application/json')
            if u.path == '/still.jpg':
                pic = self.view.still()
                return self.send(h, 200, pic, 'image/jpeg') if pic else self.send(h, 404)
            if u.path == '/live.jpg':
                pic = self.view.picture()
                return self.send(h, 200, pic, 'image/jpeg') if pic else self.send(h, 404)
        except (BrokenPipeError, ConnectionError):
            return None
        except Exception as e:
            return self.send(h, 500, f'{type(e).__name__}: {e}'.encode())
        return self.send(h, 404)

    def post(self, h):
        size = h.headers.get('Content-Length', '')
        size = int(size) if size.isdigit() else -1
        if not 0 <= size <= 4096:
            h.close_connection = True
            return self.send(h, 413)
        body = h.rfile.read(size)
        if not self.ours(h):
            return self.send(h, 403, b'no')
        if urlsplit(h.path).path == '/again' and self.secret and hmac.compare_digest(body, self.secret.encode()):
            self.open()
            return self.send(h, 200, b'ok')
        # a page of another site can send a form here, but not with our Origin and not with this type
        if h.headers.get('Origin') not in {f'http://{k}' for k in self.hosts} or h.headers.get('Content-Type') != 'application/json' or not self.known(h):
            return self.send(h, 403, b'no')
        try:
            m = json.loads(body)
            name = m.pop('do')
            if urlsplit(h.path).path != '/press' or name not in BUTTONS:
                raise ValueError
            if name == 'corners' and not (len(m['xy']) in ((2, 3) if m.get('feet') else (4,)) and all(len(q) == 2 and 0 <= float(q[0]) <= 1920 and 0 <= float(q[1]) <= 1080 for q in m['xy'])):
                raise ValueError
            if name == 'tap' and not (isinstance(m['burst'], int) and isinstance(m['ball'], int) and m['outcome'] in ('in', 'out', 'bounced', 'not a ball', '')):
                raise ValueError
        except (ValueError, KeyError, TypeError, AttributeError):
            return self.send(h, 400, b'no such button')
        self.press(name, **{k: v for k, v in m.items() if k in ('xy', 'feet', 'burst', 'ball', 'outcome')})
        return self.send(h, 200, b'{}', 'application/json')
