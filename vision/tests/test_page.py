"""Who may see the pictures and press the buttons. Each test is somebody who may not, except the first"""
import http.client
import json
import re
import unittest

import numpy as np

from shotcam import page
from shotcam.page import Page, clean


class V:
    def state(self):
        return {'big': 'x'}

    def picture(self):
        return b'jpg'

    still = picture


class Doors(unittest.TestCase):
    def setUp(self):
        self.pressed = []
        self.p = Page(V(), lambda name, **k: self.pressed.append((name, k)), 0, 'secret')
        self.p.start()
        self.host = f'127.0.0.1:{self.p.port}'

    def tearDown(self):
        self.p.close()

    def ask(self, method, path, body=None, **headers):
        c = http.client.HTTPConnection('127.0.0.1', self.p.port, timeout=5)
        h = {'Host': self.host, **{k.replace('_', '-'): v for k, v in headers.items()}}
        c.request(method, path, body, h)
        r = c.getresponse()
        out = r.status, r.read(), dict(r.getheaders())
        c.close()
        return out

    def enter(self):
        s, _, h = self.ask('GET', self.p.link().split(self.host)[1])
        self.assertEqual(s, 303)
        self.assertIn('HttpOnly', h['Set-Cookie'])
        self.assertIn('SameSite=Strict', h['Set-Cookie'])
        return h['Set-Cookie'].split(';')[0]

    def push(self, cookie, body=None, **kw):
        h = {'Cookie': cookie, 'Origin': f'http://{self.host}', 'Content_Type': 'application/json', **kw}
        return self.ask('POST', '/press', json.dumps(body or {'do': 'stop'}), **{k: v for k, v in h.items() if v is not None})[0]

    def test_our_own_page_works(self):
        c = self.enter()
        for path in ('/', '/state', '/live.jpg', '/still.jpg'):
            self.assertEqual(self.ask('GET', path, Cookie=c)[0], 200, path)
        self.assertEqual(self.push(c), 200)
        self.assertEqual(self.push(c, {'do': 'corners', 'xy': [[1, 2], [3, 4], [5, 6], [7, 8.5]]}), 200)
        self.assertEqual(self.push(c, {'do': 'corners', 'xy': [[1, 2], [3, 4]], 'feet': True}), 200)
        self.assertEqual(self.pressed, [('stop', {}), ('corners', {'xy': [[1, 2], [3, 4], [5, 6], [7, 8.5]]}), ('corners', {'xy': [[1, 2], [3, 4]], 'feet': True})])

    def test_the_link_works_once(self):
        path = self.p.link().split(self.host)[1]
        self.assertEqual(self.ask('GET', path)[0], 303)
        self.assertEqual(self.ask('GET', path)[0], 403)

    def test_without_the_cookie_nothing(self):
        for path in ('/', '/state', '/live.jpg', '/still.jpg', '/?k=wrong'):
            s, body, _ = self.ask('GET', path)
            self.assertEqual(s, 403, path)
        self.assertEqual(self.push('shotcam=wrong'), 403)
        self.assertEqual(self.push(''), 403)

    def test_another_web_page_cannot_press(self):
        c = self.enter()
        for origin in ('https://evil.example', 'null', None, f'http://127.0.0.1:{self.p.port + 1}', f'https://{self.host}'):
            self.assertEqual(self.push(c, Origin=origin), 403, origin)
        for kind in ('text/plain', 'application/x-www-form-urlencoded', None):
            self.assertEqual(self.push(c, Content_Type=kind), 403, kind)
        self.assertEqual(self.pressed, [])

    def test_a_name_that_points_here_from_outside(self):
        c = self.enter()
        for host in ('evil.example', f'evil.example:{self.p.port}', '', '127.0.0.1', f'127.0.0.1.evil.example:{self.p.port}'):
            self.assertEqual(self.ask('GET', '/state', Cookie=c, Host=host)[0], 403, host)
            self.assertEqual(self.push(c, Host=host, Origin=f'http://{host}'), 403, host)

    def test_no_other_site_may_read_or_frame(self):
        _, _, h = self.ask('GET', '/state', Cookie=self.enter())
        self.assertNotIn('Access-Control-Allow-Origin', h)
        self.assertEqual(h['X-Frame-Options'], 'DENY')
        self.assertIn("default-src 'none'", h['Content-Security-Policy'])

    def test_nonsense(self):
        c = self.enter()
        for b in ({'do': 'shoot'}, {'x': 1}, [1], 'x', {'do': 'corners', 'xy': [[1, 2]]}, {'do': 'corners', 'xy': [[1, 2], [3, 4], [5, 6], [7, 9999]]}, {'do': 'corners', 'xy': 'abcd'},
                  {'do': 'tap', 'burst': 'x', 'ball': 1, 'outcome': 'in'}, {'do': 'tap', 'burst': 1, 'ball': 1, 'outcome': 'maybe'}):
            self.assertEqual(self.push(c, b), 400, b)
        self.assertEqual(self.ask('POST', '/press', 'x' * 5000, Cookie=c)[0], 413)
        self.assertEqual(self.ask('GET', '/../page.py', Cookie=c)[0], 404)
        self.assertEqual(self.pressed, [])

    def test_a_second_start_needs_the_secret(self):
        opened = []
        self.p.open = lambda: opened.append(1)
        self.assertEqual(self.ask('POST', '/again', 'guess')[0], 403)
        self.assertEqual(self.ask('POST', '/again', 'secret')[0], 200)
        self.assertEqual(opened, [1])

    def test_only_this_computer_and_only_one(self):
        self.assertEqual(self.p.server.server_address[0], '127.0.0.1')
        with self.assertRaises(OSError):
            Page(V(), None, self.p.port)

    def test_no_button_shoots(self):
        self.assertFalse([b for b in page.BUTTONS if re.search('shoot|fire|feed|drive|open', b)])


class File(unittest.TestCase):
    TEXT = page.HTML.read_text(encoding='utf-8')

    def test_needs_nothing_from_outside(self):
        self.assertEqual(re.findall(r'(?:src|href)="([^"]+)"', self.TEXT), [])
        self.assertNotIn('https://', self.TEXT)

    def test_every_button_in_the_page_exists(self):
        self.assertTrue(set(re.findall(r"press\('(\w+)'", self.TEXT)) <= page.BUTTONS)
        labels = re.search(r'LABEL = \{(.*?)\}', self.TEXT).group(1)
        self.assertTrue(set(re.findall(r'(\w+):', re.sub(r'"[^"]*"|\'[^\']*\'', '', labels))) <= page.BUTTONS)

    def test_plain_ascii(self):
        self.assertTrue(self.TEXT.isascii())

    def test_nan_never_reaches_the_browser(self):
        json.dumps(clean({'a': float('nan'), 'b': np.array([1, np.inf]), 'c': (np.float64(2), np.int64(3)), 'd': [None, True, 'x']}), allow_nan=False)


if __name__ == '__main__':
    unittest.main()
