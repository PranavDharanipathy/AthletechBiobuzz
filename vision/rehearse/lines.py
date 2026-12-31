"""FlatJson.java and ShotWire.java line by line: what the robot reads and writes. tests/test_link.py compares them with the Java."""
import json
import math
import re
from math import nan

MAX_LINE = 4096


def flat(b):
    """FlatJson: {key: float | str | [float] | None}, or None if the robot would refuse it"""
    at, end = 0, len(b)

    def peek():
        nonlocal at
        while at < end and b[at] in b' \n\r\t':
            at += 1
        return b[at:at + 1]

    def take(c):
        nonlocal at
        if peek() != c:
            return False
        at += 1
        return True

    def string():
        nonlocal at
        if not take(b'"'):
            raise ValueError
        s = ''
        while True:
            c, at = b[at], at + 1
            if c == 34:
                return s
            if c == 92:
                c, at = b[at], at + 1
                if c in b'ntrbf':
                    c = 32
                elif c == 117 and re.match(rb'[0-9a-fA-F]{4}', b[at:at + 4]):
                    c, at = 63, at + 4
                elif c not in b'"\\/':
                    raise ValueError
            if not 32 <= c <= 126:
                raise ValueError
            s += chr(c)

    def numeral():
        nonlocal at
        peek()
        m = re.match(rb'[-+.eE0-9]{1,32}', b[at:at + 32])
        v = float(m[0]) if m else math.nan
        if not math.isfinite(v):
            raise ValueError
        at += len(m[0])
        return v

    def value():
        nonlocal at
        c = peek()
        if c == b'"':
            return string()
        if c == b'[':
            at += 1
            out = []
            if take(b']'):
                return out
            while True:
                out.append(numeral())
                if len(out) > 64:
                    raise ValueError
                if not take(b','):
                    break
            if not take(b']'):
                raise ValueError
            return out
        if b[at:at + 4] == b'null':
            at += 4
            return None
        return numeral()

    out = {}
    try:
        if not take(b'{'):
            return None
        if not take(b'}'):
            while True:
                k = string()
                if k in out or not take(b':'):
                    return None
                out[k] = value()
                if not take(b','):
                    break
            if not take(b'}'):
                return None
        return None if peek() else out
    except (ValueError, IndexError):
        return None


def read_want(line):
    """ShotWire.parse: None = not a WANT"""
    w = flat(line) if len(line) <= MAX_LINE else None
    if w is None:
        return None

    def number(k):
        return w[k] if isinstance(w.get(k), float) else nan

    def whole(k):
        v = number(k)
        return int(v) if 0 <= v <= 2 ** 53 and v == math.floor(v) else -1

    def small(k):
        return max(0, whole(k)) if whole(k) <= 1000000 else 0

    if whole('v') != 1 or whole('seq') < 0 or not isinstance(w.get('session'), str) or any(number(k) != number(k) for k in ('seen', 'stop', 'eyes')):
        return None
    out = {k: small(k) for k in ('burst', 'balls', 'table_id', 'echo_ok')}
    out |= {k: w[k][:most] if isinstance(w.get(k), str) else '' for k, most in (('session', None), ('app', 40), ('side', 20), ('l1', 60), ('l2', 60), ('shots', None))}
    table = isinstance(w.get('d'), list) and isinstance(w.get('s'), list)
    return out | {'seq': whole('seq'), 'seen': number('seen'), 'eyes': number('eyes') == 1, 'stop': number('stop') != 0, 'ok': small('ok') == 1, 'dist': number('dist'), 'speed': number('speed'),
                  'd': w['d'] if table else None, 's': w['s'] if table else None}


DECIMALS = [('x', 3), ('y', 3), ('h', 3), ('vx', 2), ('vy', 2), ('om', 2), ('tx_in', 3), ('ty_in', 3), ('turret', 3), ('turret_err', 3), ('dist', 3), ('phi', 2), ('on', None), ('still', None), ('target', 1), ('wheel', 1),
            ('c1', 1), ('c2', 1), ('ct', 6), ('power', 3), ('contacts', None), ('permit', None), ('blocker', None), ('open_t', 6), ('trigger', 2), ('pad_ms', 0), ('battery', 2), ('top', 0), ('pose_age', 1), ('pose_in', 0),
            ('loop_ms', 1)]


def fixed(v, decimals):
    if decimals is None:
        return str(int(v))
    if v != v or abs(v) > 1e11:
        return 'null'
    n = math.floor(abs(v) * 10 ** decimals + 0.5)
    a = str(n).rjust(decimals + 1, '0')
    return ('-' if v < 0 and n else '') + (a[:-decimals] + '.' + a[-decimals:] if decimals else a)


def write_state(s, session, n, tx, seq, rx):
    """ShotWire.write"""
    q = json.dumps
    return (f'{{"v":1,"session":{q(session)},"n":{n},"t":{fixed(s["t"], 6)},"tx":{fixed(tx, 6)},"rx_seq":{seq},"rx_t":{fixed(rx, 6)},"alliance":{q(s["alliance"])},"step":{q(s["step"])},"burst":{s["burst"]},"spent":{s["spent"]},"end":{q(s["end"])},'
            + ','.join(f'"{k}":{fixed(s[k], d)}' for k, d in DECIMALS)
            + f',"fault":{q(s["fault"])},"line":{q(s["line"])},"table_saved":{s["table_saved"]},"table_bad":{q(s["table_bad"])},"echo_id":{s["echo_id"]},"echo":[{",".join(fixed(v, 3) for v in s["echo"])}]}}\n').encode('ascii')
