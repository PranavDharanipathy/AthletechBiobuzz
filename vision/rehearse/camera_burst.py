"""CameraBurst.java and FlywheelVelocityModel.java line by line, for the fake robot. Never improve anything here: tests/test_link.py runs the
real Java on the same traces and any difference fails."""
import math
from math import inf, nan

PRESSED, RELEASED = 0.2, 0.1
PAD_SECONDS, WANT_SECONDS, LOOP_SECONDS, BURST_SECONDS, SETTLE_SECONDS, JUDGE_SECONDS, STEADY_SECONDS, TELL_SECONDS, SILENT_WHEEL_SECONDS = 0.25, 0.4, 0.3, 8, 1.5, 10, 0.3, 0.35, 10
NEAR_INCHES, MOVE_INCHES, MOVE_DEGREES, TURRET_DEGREES, AIM_TICKS, READY_TICKS, START_BATTERY, STOP_BATTERY = 4, 1, 2, 4, 25, 60, 10.5, 9.5
MIN_SPEED, TOP_SPEED, SPEED_SHARE = 1200, 2250, 0.12
MIN_DISTANCE, MAX_DISTANCE, TABLE_MIN_SPEED, ECHO_FROM, ECHO_STEP = 30, 75, 800, 33, 0.5
MAX_BALLS, MAX_POINTS, ECHOES = 4, 40, 79
NONE, SHORT, TWICE, LONG = 0, 1, 2, 3
NEVER, DIP_TICKS, FUTURE = -inf, 0.5, 1

# ShooterConstants
MATCH_D = [33.0, 36.0, 39.0, 42.0, 45.0, 48.0, 51.0, 54.0, 57.0, 60.0, 63.0, 66.0, 69.0, 72.0]
MATCH_V = [1966.0, 1696.0, 1570.0, 1504.0, 1468.0, 1450.0, 1440.0, 1440.0, 1445.0, 1453.0, 1464.0, 1477.0, 1492.0, 1507.0]
FIT_DEGREE, FIT_EXTRAPOLATE = 6, 0.5


def half_up(v, digits=0):
    """String.format's and Math.round's rounding, not Python's"""
    from decimal import ROUND_HALF_UP, Decimal
    return str(Decimal(v).quantize(Decimal(1).scaleb(-digits), ROUND_HALF_UP)) if math.isfinite(v) else 'NaN' if v != v else 'Infinity' if v > 0 else '-Infinity'


def java_round(v):
    return math.floor(v + 0.5) if abs(v) < 2 ** 52 else int(v)


class Curve:
    """FlywheelVelocityModel"""

    def __init__(self, d, v):
        self.xs, self.ys, n = list(d), list(v), len(d)
        self.lo, self.hi = min(d), max(d)
        self.curve = n >= 21 and all(d[i] > d[i - 1] for i in range(1, n))
        if self.curve:
            self.m = self._slopes()
            return
        self.degree = max(0, min(FIT_DEGREE, n - 1))
        total = 0
        for x in d:
            total += x
        self.mean, self.scale = total / n, max(1e-9, (self.hi - self.lo) / 2)
        m = self.degree + 1
        a = [[0.0] * (m + 1) for _ in range(m)]
        for x, y in zip(d, v):
            u = (x - self.mean) / self.scale
            p = [1.0]
            for _ in range(2 * m - 2):
                p.append(p[-1] * u)
            for r in range(m):
                for c in range(m):
                    a[r][c] += p[r + c]
                a[r][m] += p[r] * y
        for col in range(m):
            pivot = col
            for r in range(col + 1, m):
                if abs(a[r][col]) > abs(a[pivot][col]):
                    pivot = r
            a[col], a[pivot] = a[pivot], a[col]
            for r in range(m):
                if r != col:
                    f = a[r][col] / a[col][col]
                    for c in range(col, m + 1):
                        a[r][c] -= f * a[col][c]
        self.c = [a[r][m] / a[r][r] for r in range(m)]

    def velocity(self, distance):
        if distance != distance:
            return nan
        return self.evaluate(max(self.lo - FIT_EXTRAPOLATE, min(self.hi + FIT_EXTRAPOLATE, distance)))

    def evaluate(self, x):
        if self.curve:
            return self._along(x)
        u, y = (x - self.mean) / self.scale, 0
        for k in range(self.degree, -1, -1):
            y = y * u + self.c[k]
        return y

    def _slopes(self):
        x, y, n = self.xs, self.ys, len(self.xs)
        m = [0.0] * n
        for i in range(1, n - 1):
            h0, h1 = x[i] - x[i - 1], x[i + 1] - x[i]
            d0, d1 = (y[i] - y[i - 1]) / h0, (y[i + 1] - y[i]) / h1
            w1, w2 = 2 * h1 + h0, h1 + 2 * h0
            m[i] = (w1 + w2) / (w1 / d0 + w2 / d1) if d0 * d1 > 0 else 0
        m[0] = self._end(x[1] - x[0], x[2] - x[1], (y[1] - y[0]) / (x[1] - x[0]), (y[2] - y[1]) / (x[2] - x[1]))
        m[-1] = self._end(x[-1] - x[-2], x[-2] - x[-3], (y[-1] - y[-2]) / (x[-1] - x[-2]), (y[-2] - y[-3]) / (x[-2] - x[-3]))
        return m

    @staticmethod
    def _end(h0, h1, d0, d1):
        def sign(v):
            return (v > 0) - (v < 0)

        m = ((2 * h0 + h1) * d0 - h0 * d1) / (h0 + h1)
        if sign(m) * sign(d0) <= 0:
            return 0
        return 3 * d0 if sign(d0) * sign(d1) <= 0 and abs(m) > 3 * abs(d0) else m

    def _along(self, x):
        xs, ys, m = self.xs, self.ys, self.m
        lo, hi = 0, len(xs) - 1
        if not x > xs[lo]:
            return x if x != x else ys[lo]
        if x >= xs[hi]:
            return ys[hi]
        while hi - lo > 1:
            mid = (lo + hi) // 2
            if xs[mid] <= x:
                lo = mid
            else:
                hi = mid
        h = xs[hi] - xs[lo]
        s = x - xs[lo]
        d = (ys[hi] - ys[lo]) / h
        t = (m[lo] + m[hi] - 2 * d) / h
        return ys[lo] + s * (m[lo] + s * ((d - m[lo]) / h - t + s * (t / h)))


class Pads:
    GAP, LATE = 0.25, 0.08

    def __init__(self):
        self.heard_at = self.heard_before = self.heard_first = self._packet_at = self.left_up = self._up_until = self._other_at = NEVER
        self.value = nan
        self.up = self.held = self.came = False
        self.stamp, self.id, self.quiet, self.times = -inf, -1, 0, 0

    def heard(self, at):
        if not at > self.heard_at:
            return
        self.quiet = 0 if self.came or at - self.heard_at > self.GAP else self.quiet + 1
        self.came = False
        self._sign(at)
        if self.quiet < 2 or self.id < 0:
            return
        self.held = False
        self.up = True
        self.value = 0.0
        self.left_up = NEVER

    def _sign(self, at):
        if not at > self.heard_at:
            return
        if at - self.heard_at > self.GAP:
            self.up = False
        self.heard_first = self.heard_before
        self.heard_before = self.heard_at
        self.heard_at = at

    def packet(self, at, user, id, stamp, trigger, other):
        if other:
            self._other_at = at
        if user != 1:
            return
        surely = (self.heard_before if self.heard_at < at else self.heard_first) - self.LATE
        self._sign(at)
        self.came = True
        older, another = stamp < self.stamp, id != self.id
        if id < 0 or older or trigger != trigger:
            if id < 0:
                self.id = id
            self.held = self.up = False
            self.value = nan
            return
        self.id, self.stamp, self._packet_at = id, stamp, at
        self.value = trigger
        if trigger < RELEASED:
            self.held = False
            self.up = True
            self.left_up = NEVER
            return
        if another:
            self.up = False
        if self.left_up == NEVER:
            self.left_up = surely
        if trigger < PRESSED:
            self.held = False
            return
        if not self.held:
            self._up_until = self.left_up if self.up else NEVER
            self.times = 0
        self.times += 1
        self.held = True
        self.up = False

    def trigger(self):
        return self.value

    def packet_at(self):
        return self._packet_at

    def up_until(self):
        return self._up_until if self.held and self.times >= 2 else NEVER

    def other_at(self):
        return self._other_at


class CameraBurst:
    match = None

    def __init__(self, session):
        self.session, self.step = session, 'WAIT_LAPTOP'
        self.now = self.since = self.last_update = NEVER
        self.armed_at, self.steady_since, self.started_at = inf, nan, 0.0
        self._permit, self.hand, self.was_held, self.told = False, True, False, False
        self.rumble, self.end, self.fault = NONE, '', ''
        self.want_at, self.wish_distance, self.wish_speed = NEVER, nan, nan
        self.wish_burst = self.wish_balls = 0
        self.eyes = self.stop = False
        self.burst = self.spent = 0
        self.burst_speed, self._speed, self.limit, self.battery = nan, 0.0, TOP_SPEED, nan
        self.x = self.y = self.heading = 0.0
        self.distance = self.wheel = self.trigger = nan
        self.on_target = self.still = False
        self.table_d, self.table_v, self.mine, self.echo = [], [], None, []
        self.echo_id = self.saved_id = self.seen_id = 0
        self.seen_ok = False
        self.table_problem = ''

    def want(self, t, session, burst, balls, distance, speed, eyes, stop):
        if self.session != session:
            return False
        if stop:
            self.stop = True
            self.spent = max(self.spent, max(self.burst, burst))
        if not eyes:
            self.eyes = False
        if not t > self.want_at or t > self.now + FUTURE:
            return False
        self.want_at, self.eyes, self.stop = t, eyes, stop
        self.wish_burst, self.wish_balls, self.wish_distance, self.wish_speed = burst, balls, distance, speed
        return True

    def gone(self):
        self.want_at = NEVER

    def update(self, now, trigger, pad_age, up_until, other_input, still, on_target, turret_error, distance, wheel, top, battery, x, y, heading, fault):
        self.now, self.trigger, self.distance, self.wheel, self.on_target, self.still = now, trigger, distance, wheel, on_target, still
        self.fault = fault if fault else f'BATTERY {half_up(battery, 1)} V: charge it' if not battery >= STOP_BATTERY else ''
        self._permit = False
        held = trigger >= PRESSED
        if held and not self.was_held and self.step not in ('READY', 'SHOOT'):
            self.rumble = LONG
        self.was_held = held
        self.limit = top if top != top else min(TOP_SPEED, top)
        self.battery = battery
        if self.step == 'SHOOT':
            why = self._stop_reason(trigger, pad_age, other_input, turret_error, x, y, heading)
            if not why:
                self._permit = True
            else:
                self._finish(why)
        elif self.step == 'SETTLE':
            if now - self.since >= SETTLE_SECONDS:
                self._enter('JUDGE')
        elif self.step == 'JUDGE':
            if self.wish_burst > self.spent and self._alive() or now - self.since >= JUDGE_SECONDS:
                self._enter('DRIVE')
        elif self.fault:
            if self.step != 'FAULT':
                self._enter('FAULT')
                self.rumble = LONG
        elif self.step == 'FAULT':
            self._enter('DRIVE')
        else:
            self._walk(pad_age, up_until, other_input, turret_error, x, y, heading)
        self._spin()
        self.last_update = now

    def _walk(self, pad_age, up_until, other_input, turret_error, x, y, heading):
        if self.step == 'WAIT_LAPTOP':
            if self._alive():
                self._enter('DRIVE')
        elif self.step == 'DONE':
            if self._wished():
                self._enter('DRIVE')
        elif self.step == 'DRIVE':
            if self._steady(self._alive() and self._there()):
                self._enter('AIM')
        elif self.step == 'AIM':
            if not self._alive() or not self._there():
                self._enter('DRIVE')
            elif self._steady(self._wished() and not self._speed_problem() and self.on_target and abs(turret_error) <= TURRET_DEGREES
                              and abs(self.wheel - self.wish_speed) <= AIM_TICKS and self.battery >= START_BATTERY):
                self.burst, self.burst_speed = self.wish_burst, self.wish_speed
                self._enter('READY')
                self.told = False
        elif self.step == 'READY':
            if not self.told and self.now - self.since >= TELL_SECONDS:
                self.told = True
                self.rumble = SHORT
            if not self._alive() or not self._there():
                self._enter('DRIVE')
            elif (not self._wished() or self.wish_burst != self.burst or abs(self.wish_speed - self.burst_speed) > 0 or not self.on_target
                  or not abs(turret_error) <= TURRET_DEGREES or not abs(self.wheel - self.burst_speed) <= READY_TICKS):
                self._enter('AIM')
            elif self.trigger >= PRESSED and pad_age <= PAD_SECONDS and up_until >= self.armed_at:
                self._press(pad_age, other_input, turret_error, x, y, heading)

    def _press(self, pad_age, other_input, turret_error, x, y, heading):
        self.x, self.y, self.heading, self.started_at = x, y, heading, self.now
        if self._stop_reason(self.trigger, pad_age, other_input, turret_error, x, y, heading):
            self.armed_at = self.now
            self.rumble = LONG
            return
        self.spent = self.burst
        self.end = ''
        self.step = 'SHOOT'
        self.since = self.now
        self._permit = True

    def _stop_reason(self, trigger, pad_age, other_input, turret_error, x, y, heading):
        now = self.now
        if self.stop:
            return 'STOP on the laptop'
        if not now - self.want_at <= WANT_SECONDS or self.want_at > now:
            return 'laptop silent or unplugged'
        if not self.eyes:
            return "the laptop doesn't see the HIVE"
        if not trigger >= PRESSED:
            return 'trigger let go'
        if not pad_age <= PAD_SECONDS:
            return 'Driver Hub or gamepad lost'
        if other_input:
            return 'a stick or another button'
        if not now - self.last_update <= LOOP_SECONDS:
            return "the robot's loop hung"
        if self.fault:
            return self.fault
        if not math.hypot(x - self.x, y - self.y) <= MOVE_INCHES or not abs(_wrap(heading - self.heading)) <= MOVE_DEGREES:
            return 'the robot moved'
        if not abs(turret_error) <= TURRET_DEGREES:
            return 'turret off the aim'
        if self.wish_burst != self.burst:
            return 'all seen'
        return 'time is up' if now - self.started_at > BURST_SECONDS else ''

    def _finish(self, why):
        self.end = why
        self.rumble = TWICE if why == 'all seen' else LONG
        self._enter('SETTLE')

    def _enter(self, step):
        self._permit = False
        self.armed_at = self.since = self.now
        self.step = step
        self.steady_since = nan

    def _alive(self):
        return self.eyes and not self.stop and self.now - self.want_at <= WANT_SECONDS and self.want_at <= self.now

    def _there(self):
        return self.still and abs(self.distance - self.wish_distance) <= NEAR_INCHES and MIN_DISTANCE <= self.distance <= MAX_DISTANCE

    def _wished(self):
        return self._alive() and self.wish_burst > self.spent and 1 <= self.wish_balls <= MAX_BALLS

    def _steady(self, good):
        if not good:
            self.steady_since = nan
        elif self.steady_since != self.steady_since:
            self.steady_since = self.now
        return good and self.now - self.steady_since >= STEADY_SECONDS

    def _speed_problem(self):
        w = self.wish_speed
        if not MIN_SPEED <= w <= self.limit:
            return f'speed {half_up(w)} is outside {half_up(MIN_SPEED)}-{half_up(self.limit)}'
        usual = self.table_speed(self.distance)
        return '' if abs(w / usual - 1) <= SPEED_SHARE else f"speed {half_up(w)} is over 12% from the table's {half_up(usual)}"

    def _spin(self):
        if self.step in ('READY', 'SHOOT', 'SETTLE'):
            return
        if self.step in ('FAULT', 'DONE') or self.stop or not self.now - self.want_at <= SILENT_WHEEL_SECONDS or not self.wish_speed > 0:
            self._speed = 0.0
        else:
            low = self.limit if self.limit != self.limit else min(self.limit, self.wish_speed)
            self._speed = low if low != low else max(MIN_SPEED, low)

    def permit(self):
        return self._permit

    def speed(self):
        if self.step in ('READY', 'SHOOT', 'SETTLE'):
            return self.burst_speed
        return self._speed if self._speed == self._speed else 0.0

    def take_rumble(self):
        r, self.rumble = self.rumble, NONE
        return r

    def leave_page(self, now):
        self.now = now
        if self.step == 'SHOOT':
            self._finish('the page was changed')
        self._enter('WAIT_LAPTOP')
        self._speed = 0.0
        self.hand = False

    def by_hand(self, now, trigger, gamepad):
        self.now = now
        self._permit = False
        if gamepad < RELEASED and not trigger >= RELEASED:
            self.hand = True
        return self.hand

    # ---- the table

    def table_speed(self, distance):
        if self.table_d:
            return self.mine.velocity(distance)
        if CameraBurst.match is None:
            CameraBurst.match = Curve(MATCH_D, MATCH_V)
        return CameraBurst.match.velocity(distance)

    def table(self, id, ok, d, v):
        if id <= 0 or d is None or v is None or id == self.seen_id and ok == self.seen_ok or self.step in ('READY', 'SHOOT', 'SETTLE'):
            return
        self.seen_id, self.seen_ok = id, ok
        d, v = ([java_round(q * 10) / 10.0 for q in l] for l in (d, v))
        self.table_problem = _bad_table(d, v)
        self.echo, self.echo_id = [], 0
        if self.table_problem:
            return
        self.table_d, self.table_v, self.mine = d, v, Curve(d, v)
        if not ok:
            return
        self.echo = [self.table_speed(ECHO_FROM + k * ECHO_STEP) for k in range(ECHOES)]
        self.echo_id = id

    def confirm(self, id):
        if self.echo_id == 0 or id != self.echo_id or self.step in ('READY', 'SHOOT', 'SETTLE'):
            return False
        self.echo, self.echo_id = [], 0
        return True

    def saved(self, id, problem):
        self.table_problem = problem
        if problem:
            return
        self.saved_id = id
        self._enter('DONE')

    def line(self):
        s = self.step
        if s == 'WAIT_LAPTOP':
            return 'PLUG IN THE LAPTOP and start Shot Cam'
        if s == 'DRIVE':
            if not self._alive():
                if self.stop:
                    return 'STOPPED on the laptop'
                if not self.now - self.want_at <= WANT_SECONDS:
                    return 'LAPTOP: unplugged or silent. Plug it in at the spot'
                return "WAIT: the laptop doesn't see the HIVE"
            w, d = self.wish_distance, self.distance
            if w != w:
                return 'WAIT for the laptop'
            if d != d:
                return f'DRIVE TO {half_up(w)} in: no distance yet'
            if abs(d - w) <= NEAR_INCHES and MIN_DISTANCE <= d <= MAX_DISTANCE:
                return 'STOP the robot'
            return f'DRIVE TO {half_up(w)} in: now {half_up(d)}, {half_up(abs(d - w))} {"closer" if d > w else "farther"}. LOAD {MAX_BALLS}'
        if s == 'AIM':
            if not self._wished():
                return 'WAIT for the laptop'
            if not self.on_target:
                return 'WAIT: turret still aiming'
            if not self.wish_speed > 0:
                return 'REFUSED from here: MOVE as far as the laptop says'
            if self._speed_problem():
                return 'REFUSED: ' + self._speed_problem()
            if not self.battery >= START_BATTERY:
                return f'BATTERY {half_up(self.battery, 1)} V: charge it'
            return f'WAIT: wheel {half_up(self.wheel)} of {half_up(self.wish_speed)}'
        if s == 'READY':
            if not self.told:
                return 'ALMOST: keep still'
            return 'LET GO, then hold RIGHT TRIGGER' if self.trigger >= RELEASED else 'HOLD RIGHT TRIGGER'
        return {'SHOOT': 'SHOOTING. Let go = stop', 'SETTLE': "DON'T MOVE, watching", 'JUDGE': 'scoring...', 'DONE': 'DONE: table saved. Connect and build to use it in matches'}.get(s, self.fault)


def _wrap(degrees):
    r = degrees * 0.017453292519943295
    return math.atan2(math.sin(r), math.cos(r)) * 57.29577951308232


def _bad_table(d, v):
    if len(d) != len(v) or len(d) < 2 or len(d) > MAX_POINTS:
        return f'a table has 2-{MAX_POINTS} distances with one speed each'
    rose, low, high = False, inf, -inf
    for k in range(len(d)):
        if not MIN_DISTANCE <= d[k] <= MAX_DISTANCE or k > 0 and not d[k] > d[k - 1]:
            return 'distances have to rise inside 30-75 in'
        if not TABLE_MIN_SPEED <= v[k] <= TOP_SPEED:
            return 'speeds have to be 800-2250'
        low = min(low, v[k])
        if v[k] > low + DIP_TICKS:
            rose = True
        if rose:
            high = max(high, v[k])
        if rose and v[k] < high - DIP_TICKS:
            return 'the speeds go down again after they rose'
    return ''
