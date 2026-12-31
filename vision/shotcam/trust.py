"""Yes, no, or "I don't know because". Every number that reaches the table has a second witness here (DESIGN 9)."""
import math
from dataclasses import replace

import numpy as np

from .types import Check

GREEN, YELLOW, RED, UNKNOWN = 0, 1, 2, 3
H_B, H_X = 1.0, 2.5  # in between the flight's height and the picture's
THROWN_X = 0.25
WHEEL_OFF = 80
ROBOT_OFF, ODO_SAY = 3.0, 1.0
FIRST_START, FIRST_SCATTER = 6.0, 3.0
GLARE = 0.01  # share of the place where balls fly
RESTS = 0.7  # of the painted balls that end in or beside the CELL, judged right
CD, LIFT = (0.30, 0.62), 0.40
SLIP_ODDS, SLIPPED = 1.5, 3  # ln, chosen on 150 made-up robots with and without slip (rehearse/fast.py, seeds 50000+)
LABELS_OFF, EDGE = 0.15, 1.0
LOST = 0.20
HELPS = 'Move the laptop 2 ft along the wall, turn it away from the lamp, or put another lamp on the HIVE, then Try again. '
STARTS = "The balls don't start where the robot says it is."
ELSEWHERE = 'Look at the drawing on the HIVE. Put the laptop 2 ft farther left or right, then press Start over.'
FULL = 4
UNSURE = "I couldn't confirm the size of the HIVE. Before a match shoot 4 balls from 42 in and 4 from 72 in. If more than 2 of the 8 miss, don't use this table."
UNSURE_HUB = "Test: 4 balls at 42 in, 4 at 72 in. 3 miss: don't use it"
BY_HAND = 'Last way: unplug the laptop, start Flywheel Shot Tuner again and count by hand.'


def ok(name, say='', value=math.nan, limit=math.nan):
    return Check(name, GREEN, value, limit, say)


def median(v):
    v = [x for x in v if x is not None and math.isfinite(x)]
    return float(np.median(v)) if v else math.nan


def worst(checks):
    """red over "don't know" over yellow over green"""
    rank = {RED: 3, UNKNOWN: 2, YELLOW: 1, GREEN: 0}
    return max(checks, key=lambda c: rank[c.state], default=None)


# ---- the five lights

def camera(fps, age, zoom=0.0, notes=()):
    if not age < 1.0:
        return Check('camera', RED, age, 1.0, 'The camera sends no pictures.', 'Close other programs that use the camera, then start Shot Cam again.')
    if zoom:
        return Check('camera', RED, zoom, 0.03, 'Windows is cropping the picture.', "Windows camera settings: turn off Automatic framing. Can't find it? Press Try again, I take the picture as it is.")
    if not math.isfinite(fps):
        return Check('camera', UNKNOWN, fps, 25, "I don't know yet: the camera has just started.", 'Wait 2 seconds.')
    if fps < 12:
        return Check('camera', RED, fps, 12, f'Only {fps:.0f} new pictures a second.', 'Turn on more light and close other programs.')
    if fps < 25:
        return Check('camera', YELLOW, fps, 25, f'Only {fps:.0f} new pictures a second: the balls count less.', 'You can go on. More light and fewer open programs make it better.')
    if notes:
        return Check('camera', YELLOW, fps, 25, str(notes[0]), 'You can go on: the balls count a little less.')
    return ok('camera', f'{fps:.0f} pictures a second', fps, 25)


def place(pose, yes=None, error=None):
    """yes: the person's answer to "does the green drawing sit on the HIVE" """
    if pose is None and error:
        return Check('place', RED, say=f'My HIVE finder broke: {error[:90]}.', cure="It tries again by itself. If it stays: this isn't your fault, tell the programmer.")
    if pose is None:
        return Check('place', UNKNOWN, say="I don't know where I am: no HIVE found yet.", cure='Turn the laptop until the whole HIVE is in the picture.')
    if yes is False:
        return Check('place', RED, say="The drawing doesn't fit.", cure='Press Click corners.')
    if not pose.ok and pose.why.startswith('ask'):
        return Check('place', UNKNOWN, pose.feet_px, 10, "I don't know if the place is right: the HIVE's feet are hidden.", 'Look at the drawing, then answer above.')
    if not pose.ok:
        # hive.py's sentence is "what is wrong: what to do"
        cut = min([k for k in (pose.why.find(': '), pose.why.find('; ')) if k > 0], default=0)
        say, cure = (pose.why[:cut], pose.why[cut + 2:]) if cut else (pose.why, '')
        up = lambda t: t[:1].upper() + t[1:] + '.' if t else ''
        return Check('place', RED, pose.support, 0.4, up(say) or 'The HIVE in the picture and my drawing of it disagree.', up(cure) or 'Turn the laptop until the whole HIVE is in the picture, or press Click corners.')
    if yes:
        return ok('place', 'You said the drawing fits', pose.support, 0.4)
    return ok('place', 'HIVE found, its feet agree', pose.feet_px, 10)


BEST = {'red': -50.0, 'blue': 194.0}, {'scoring': 100.0, 'audience': 44.0}, 45.0


def spot(camera, color, end, rows):
    """how well this place will measure. rows: flight.forecast. Close shots are hard to see from everywhere, so 42 in and up count"""
    sd = {}
    for d, _, h, _ in rows:
        if d >= 42:
            sd[d] = min(h, sd.get(d, math.inf))
    if not sd:
        return Check('spot', UNKNOWN, say="I don't know yet how good this place is.")
    v = max(sd.values())
    if v < .6:
        return ok('spot', 'Good place', v, .6)
    if v < 1.5:
        return ok('spot', 'Usable place', v, .6)
    dx, dy, dz = BEST[0][color] - camera[0], BEST[1][end] - camera[1], BEST[2] - camera[2]
    out = -dx if color == 'red' else dx
    k = max((abs(dx), f'{abs(dx):.0f} in {"away from" if out > 0 else "closer to"} the field'), (abs(dy), f'{abs(dy):.0f} in {"away from" if dy > 0 else "toward"} the audience'), (abs(dz), f'{abs(dz):.0f} in {"up" if dz > 0 else "down"}'))
    return Check('spot', YELLOW, v, 1.5, 'Far shots are hard to measure from here.', f'Move the laptop {k[1]}, or go on.')


def light(found, of=40, glare=None, across=None, rest=None):
    """found: painted balls in all; across: (found, of) that fly through glare; rest: (right, of) that lie in the CELL"""
    g = glare or {}
    cure = (g.get('cure') or '') if g.get('share', 0) >= GLARE else ''  # a bright spot where no ball flies is not the reason
    crossing = bool(across and across[1] >= 5)  # fewer say nothing about the glare
    if found is not None and crossing and across[0] < .9 * across[1]:
        return Check('light', RED, across[0], .9 * across[1], f'Glare hides the balls: I find {across[0]} of {across[1]} that cross it.', (cure.rstrip('. ') + '. ' if cure else '') + HELPS + BY_HAND)
    if found is not None and of and found >= round((.7 if crossing else .85) * of):
        if resting_unseen(rest):
            return Check('light', YELLOW, rest[0], RESTS * rest[1], 'I can measure the height but not always whether it stayed in.', cure or 'You can go on. A lamp on the HIVE makes it better.')
        if crossing and found < round(.85 * of):
            return Check('light', YELLOW, found, 38, f'I find {found} of {of} painted balls, also those that cross the glare.', cure or 'You can go on. A lamp on the HIVE makes it better.')
        if crossing and found >= round(.95 * of):
            return ok('light', f'{found} of {of} painted balls found, {across[0]} of {across[1]} across the glare', found, 38)
    if found is None:
        return Check('light', UNKNOWN, say="I don't know yet: the light isn't tested.", cure='Wait: it takes a few seconds.')
    if of and found >= round(.95 * of):
        return ok('light', f'{found} of {of} painted balls found', found, 38)
    if of and found >= round(.85 * of):
        return Check('light', YELLOW, found, 38, f'I find {found} of {of} painted balls: a little dark.', 'You can go on. A lamp on the HIVE makes it better.')
    return Check('light', RED, found, 34, f'I find only {found} of {of} painted balls: too dark or washed out by the CELL.', (cure.rstrip('. ') + '. ' if cure else '') + HELPS + BY_HAND)


def resting_unseen(rest):
    return bool(rest and rest[1] >= 4 and rest[0] < RESTS * rest[1])


def proof(b):
    """the first burst that counts: does everything agree?"""
    found = good(b)
    gap, off = median([abs(k.h - k.h_img) for k in found]), median([k.dist for k in found]) - b.odo_dist
    two = f'the height two ways {gap:.1f} in apart' if math.isfinite(gap) else 'the height one way only'
    return f'First burst: {len(found)} of {b.loaded} balls seen, {two}, the distance {abs(off):.1f} in off the robot\'s'


def robot(state, age, say=''):
    if state is None:
        return Check('robot', UNKNOWN, say=say or "I don't see the robot.", cure='' if say else 'Plug the USB cable in (A to C) and start Flywheel Shot Tuner on the Driver Hub.')
    if not age < 1.0:
        return Check('robot', RED, age, 1.0, 'The robot stopped talking.', 'Plug the cable in again. If it is in: start Flywheel Shot Tuner again.')
    if state.get('fault'):
        return Check('robot', RED, say=f"The robot says: {state['fault']}", cure='Fix that, then go on.')
    if state.get('step') in ('INIT', 'BY_HAND'):
        return Check('robot', YELLOW, say='The robot waits for the Driver Hub.', cure='Press START on the Driver Hub and choose the CAMERA page.')
    return ok('robot', 'connected')


def battery(state):
    v = (state or {}).get('battery')
    if v is None:
        return Check('battery', UNKNOWN, say="I don't know: no robot yet.")
    if v < 10.5:
        return Check('battery', RED, v, 10.5, f'{v:.1f} V: the wheel can\'t hold its speed.', 'Put in a charged battery.')
    if v < 11.5:
        return Check('battery', YELLOW, v, 11.5, f'{v:.1f} V', 'Charge it soon.')
    return ok('battery', f'{v:.1f} V', v, 11.5)


# ---- one ball, one burst

def lower(b, grade, why):
    if 'ABX'.index(grade) > 'ABX'.index(b.grade):
        b.grade = grade
    if why not in b.why:
        b.why.append(why)


def ball(b, stamp='device'):
    """can only make a grade worse than flight.py's"""
    gap = abs(b.h - b.h_img)
    if not math.isfinite(b.h) or not np.isfinite(b.cov).all():
        lower(b, 'X', 'no height')
    if gap > H_X:
        lower(b, 'X', f'two ways to measure the height differ by {gap:.1f} in')
    elif gap > H_B:
        lower(b, 'B', f'two ways to measure the height differ by {gap:.1f} in')
    elif not math.isfinite(gap):
        lower(b, 'B', 'height measured one way only')
    if b.thrown > THROWN_X:
        lower(b, 'X', f'{b.thrown:.0%} of its marks don\'t fit')
    if stamp == 'arrival':
        lower(b, 'B', 'the camera gives no exact times')
    return b


def good(burst):
    return [b for b in burst.balls if b.grade != 'X']


def sure_heights(found):
    """a wide spread is the shooter's, not mine, if the balls' own errors are small and both ways to measure agree"""
    return bool(median([float(k.cov[1, 1]) ** .5 for k in found]) < FIRST_SCATTER / 3 and median([abs(k.h - k.h_img) for k in found]) <= H_B)


def start_off(b):
    return median([k.dist for k in good(b)]) - b.odo_dist


def burst(b, moved=0.0, lost=0.0, tipped=False, first=False, before=None):
    """-> checks. A red one = the burst isn't used. before: start_off() of the burst before this one, if that was the reason it wasn't used"""
    out = []
    found, wheel = good(b), median(b.wheel)
    if not moved <= 0.3:
        out.append(Check('moved', RED, moved, 0.3, 'The laptop or the HIVE moved while the balls flew.' if math.isfinite(moved) else 'The HIVE is not where it was. Finding it again.', 'Same spot again: load 4.'))
    if lost > LOST:
        out.append(Check('pictures', RED, lost, LOST, f'{lost:.0%} of the pictures were lost.', 'Close other programs. Same spot again: load 4.'))
    if not abs(wheel - b.target) <= WHEEL_OFF:
        out.append(Check('wheel', RED, wheel - b.target, WHEEL_OFF, "The wheel didn't hold its speed.", 'Charge the battery or run Flywheel Autotuner. Then the same spot again.'))
    if not found:
        out.append(Check('balls', RED, 0, 3, f'I saw none of the {b.loaded} balls.', 'Same spot again: load 4.'))
    elif len(found) < min(3, b.loaded):
        out.append(Check('balls', YELLOW, len(found), 3, f'{b.loaded - len(found)} of {b.loaded} balls not seen. They don\'t count as misses.', 'Keep people out of the way.'))
    if found:
        off = median([k.dist for k in found]) - b.odo_dist
        if abs(off) > FIRST_START and (not first or len(found) >= 3):  # in every burst: one of the two is wrong, and the table would believe both
            out.append(Check('first', RED, off, FIRST_START, STARTS, f'Again {abs(off):.0f} in. Is the HIVE on its mark, does the drawing sit on it (Click corners)? ' + BY_HAND if before is not None
                             else 'Drive out, square into the GARDEN corner once more, slowly, press MAIN. Same spot again.'))
        elif first:
            h = [k.h for k in found]
            if len(found) < 3:
                out.append(Check('first', RED, len(found), 3, f'First burst: I found only {len(found)} balls. The ball finder is the weak part.', 'More light on the HIVE, nobody in front. Same spot again.'))
            elif np.std(h) > FIRST_SCATTER and not sure_heights(found):
                out.append(Check('first', RED, float(np.std(h)), FIRST_SCATTER, 'First burst: the heights scatter too much.', 'Look at the drawing on the HIVE and at the belts. Same spot again.'))
        spread = float(np.std([k.h for k in found]))
        if len(found) > 2 and spread > FIRST_SCATTER and sure_heights(found):
            out.append(Check('spread', YELLOW, spread, FIRST_SCATTER, f'The balls came {max(k.h for k in found) - min(k.h for k in found):.0f} in apart in height, and I measured them well: the shooter spreads that much.', 'Look at the belts, the wheel and the balls.'))
        if abs(off) > ROBOT_OFF:
            out.append(Check('distance', YELLOW, off, ROBOT_OFF, f'The robot thinks it is {abs(off):.0f} in {"closer" if off > 0 else "farther"} than it is. I use what I see.', 'Drive into the GARDEN corner, press MAIN.'))
    if tipped:
        out.append(Check('tip', YELLOW, say='The HIVE tipped during the burst. Later balls count by height only.', cure='Tip it back.'))
    return out


# ---- all balls so far

def ratios(bursts):
    """launch speed over wheel speed of each ball, its trend over the wheel's speed taken out"""
    w, r = [], []
    for b in bursts:
        m = median(b.wheel)
        for k in good(b):
            if m > 0 and math.isfinite(k.v):
                w.append(m), r.append(k.v / m)
    w, r = np.array(w), np.array(r)
    if len(set(np.round(w))) >= 3:
        i, j = np.triu_indices(len(w), 1)
        far = abs(w[i] - w[j]) > 20
        if far.any():
            slope = np.median((r[i] - r[j])[far] / (w[i] - w[j])[far])
            r = r - slope * (w - np.median(w))
    return r


def belts(bursts):
    r, stop = speeds(bursts)
    if len(r) < 8:
        return Check('belts', UNKNOWN, len(r), 8, "I don't know yet: too few balls.", 'Go on shooting.')
    odds, slow, of = slipping(r, stop)
    if odds > SLIP_ODDS and slow >= SLIPPED:
        return Check('belts', RED, odds, SLIP_ODDS, f'BELTS SLIPPING: {slow} of the last {of} balls left too slowly.', 'Stop the robot, look at both flywheel belts. Changed one: Start over. Tight and dry: press I looked, then only new balls count.')
    return ok('belts', 'balls leave as fast as the wheel says', odds, SLIP_ODDS)


def speeds(bursts):
    """ln(launch speed / wheel speed) of each ball, without what a healthy shooter and the camera do to it -> (values, which stop)"""
    y, X, stop = [], [], []
    for n, b in enumerate(bursts):
        m = median(b.wheel)
        for i, k in enumerate(sorted(good(b), key=lambda k: k.t0)):
            if m > 0 and math.isfinite(k.v) and k.v > 0:
                x = math.log(m / 1500)
                y.append(math.log(k.v / m)), stop.append(n)
                X.append([1, x, x * x, (b.odo_dist - 52) / 20, float(i > 0)])
    y, X = np.array(y), np.array(X)
    if len(y) >= 8:
        # the gain bends over speed, the camera's speed leans over distance, later balls meet a slower wheel
        mean, sd = np.array([0, 0, 0, 0, -.015]), np.array([9, .5, .45, .012, .01])
        w, q = np.ones(len(y)), None
        for _ in range(12):
            q = np.linalg.solve(X.T @ (X * w[:, None]) / .02 ** 2 + np.diag(sd ** -2.), X.T @ (w * y) / .02 ** 2 + mean / sd ** 2)
            w = 6 / (5 + ((y - X @ q) / .02) ** 2)
        y = y - X @ q
    return y, np.array(stop)


def slipping(y, stop):
    """two stories: one shooter with its own two-sided spread, or from some stop on a part of the balls loses 5-15 %. In both the balls of a stop share an error of the camera.
    -> ln of how much better the second tells it, slow balls, of the last"""
    line, sd, part = np.linspace(-.03, .165, 14), np.array([.01, .015, .021, .029, .04]), np.array([.3, .6, .9])
    loss, same = -np.log(1 - np.array([0, .05, .08, .11, .15])), np.array([-.016, -.008, 0, .008, .016])
    z = (y - line[:, None, None, None, None] - same[:, None, None] + loss[:, None]) / sd[:, None, None, None]
    p = (1 + z * z / 5) ** -3 / sd[:, None, None, None]  # Student, 5: a wrong speed now and then. line, sd, same, loss, ball
    at, weight = np.flatnonzero(np.diff(stop, prepend=-1)), np.exp(-.5 * (same / .008) ** 2)[:, None, None, None]

    def told(q):
        """a stop's balls together, over the error they share"""
        s = np.add.reduceat(np.log(q), at, -1)
        top = s.max(2, keepdims=True)
        return np.log((np.exp(s - top) * weight).sum(2) / weight.sum()) + top[:, :, 0]

    steady = told(p[:, :, :, :1, None])  # line, sd, 1, 1, stop
    mixed = told((1 - part[:, None]) * p[:, :, :, :1, None] + part[:, None] * p[:, :, :, 1:, None])  # line, sd, loss, part, stop
    alone = steady.sum(-1, keepdims=True)
    both = alone + np.cumsum((mixed - steady)[..., ::-1], -1)[..., ::-1]  # it began at this stop
    mean = lambda v: v.max() + np.log(np.exp(v - v.max()).mean())
    a, _, c, _, k = np.unravel_index(both.argmax(), both.shape)
    slow = int((y[at[k]:] < line[a] - loss[c + 1] / 2).sum())
    return float(mean(both) - mean(alone)), slow, len(y) - int(at[k])


def inside(k, opening):
    """distance in inches from the ball's middle to the opening's edge, + = inside"""
    p, q = np.array([k.u, k.h]), np.asarray(opening.poly)
    d = np.roll(q, -1, 0) - q
    n = np.stack([-d[:, 1], d[:, 0]], 1) / np.linalg.norm(d, axis=1, keepdims=True)
    s = ((p - q) * n).sum(1)
    area = np.cross(np.append(q[1] - q[0], 0), np.append(q[2] - q[0], 0))[2]
    return float((s if area > 0 else -s).min())


def labels(bursts, opening):
    """what the balls did after the opening against the measured heights: they never saw each other"""
    clear = wrong = 0
    for b in bursts:
        for k in good(b):
            m = inside(k, opening)
            if k.p_in is None or .1 < k.p_in < .9 or abs(m) < EDGE:
                continue
            clear += 1
            wrong += (m > 0) != (k.p_in > .5)
    if clear < 8:
        return Check('labels', UNKNOWN, clear, 8, "I don't know yet if IN and the heights agree: too few clear balls.", 'Go on shooting.')
    if wrong > LABELS_OFF * clear and wrong >= 3:  # two can be chance
        return Check('labels', RED, wrong / clear, LABELS_OFF, f"{wrong} of {clear} balls: what I saw and the measured height don't agree.", 'I look for the HIVE again. Check the marked balls.')
    return ok('labels', 'IN and the heights agree', wrong / clear, LABELS_OFF)


def odometry(bursts):
    stops = [median([k.dist for k in good(b)]) - b.odo_dist for b in bursts if good(b)]
    if len(stops) < 3:
        return Check('odometry', UNKNOWN, len(stops), 3, "I don't know yet: fewer than 3 stops.", 'Go on shooting.')
    m = median(stops)
    if abs(m) > ODO_SAY and sum(s * m > 0 and abs(s) > ODO_SAY for s in stops) >= 3:
        return Check('odometry', YELLOW, m, ODO_SAY, f'The robot thinks it is {abs(m):.1f} in {"closer" if m > 0 else "farther"} than it is.', 'The GARDEN corner or the HIVE is off its mark. The table uses my distances.')
    return ok('odometry', 'robot and camera agree on the distance', m, ODO_SAY)


def unseen(bursts):
    """two bursts in a row with under 3 of 4 found: stop"""
    last = bursts[-2:]
    if len(last) == 2 and all(len(good(b)) < min(3, b.loaded) for b in last):
        n = sum(len(good(b)) for b in last)
        return Check('seeing', RED, n, 6, f"I can't see the balls well: {n} of the last {sum(b.loaded for b in last)}.", 'More light on the HIVE, nobody in front, or move the laptop. Then press Try again.')
    return ok('seeing')


def odd_air(air):
    """drag or lift POLLEN can't have: (looks like it, sure: by 2 of its own sds)"""
    cd, cl, note = air['cd'], air.get('cl') or 0.0, air.get('note') or {}
    out = max(CD[0] - cd, cd - CD[1]), abs(cl) - LIFT
    if not all(map(math.isfinite, out)):
        return True, True
    return max(out) > 0, any(o > 2 * (note.get(k) or 0.0) for o, k in zip(out, ('cd_sd', 'cl_sd')))


def ruler(air):
    if not air or air.get('cd') is None:
        return Check('ruler', UNKNOWN, say="I don't know yet: too few balls.", cure='Go on shooting.')
    cd, (looks, sure) = air['cd'], odd_air(air)
    if looks and not sure:
        return Check('ruler', UNKNOWN, cd, CD[1], "I don't know yet if my ruler is right: the balls seem to fly oddly.", 'Go on shooting.')
    if sure:
        return Check('ruler', RED, cd, CD[1], 'My ruler is off: the balls fly in a way POLLEN can\'t.', ELSEWHERE + ' ' + BY_HAND)
    return ok('ruler', 'the balls fly like POLLEN', cd, CD[1])


def session(bursts, opening=None, air=None, looked=0):
    """looked: the last burst before a person looked at the belts"""
    out = [belts([b for b in bursts if b.id > looked]), unseen(bursts), odometry(bursts), ruler(air)]
    if looked and out[0].state == RED:
        out[0] = replace(out[0], say='The belts slip, also after you looked.', cure='Tighten or change them first. No table is right before that, counted by hand neither. Then Start over.')
    if opening is not None:
        out.append(labels(bursts, opening))
    return out


# ---- the doctor: what is seen -> likely cause -> cure. First row that fits speaks

def facts(bursts, air=None, height_error=None):
    """height_error(burst, ball) in: measured minus what the fitted model expects. Without a model: minus the stop's own mean"""
    rows = [(i, j, b, k) for i, b in enumerate(bursts) for j, k in enumerate(sorted(good(b), key=lambda k: k.t0))]
    f = dict(n=len(rows), stops=len({i for i, *_ in rows}), air=bool(air and air.get('cd') is not None and odd_air(air)[1]))
    if not rows:
        return f
    gap = np.array([k.h - k.h_img for *_, k in rows])
    d = np.array([k.dist for *_, k in rows])
    seen = np.isfinite(gap)
    f['gap'] = float(np.median(gap[seen])) if seen.any() else 0.0
    f['gap_same'] = float(np.mean(np.sign(gap[seen]) == np.sign(f['gap']))) if seen.any() else 0.0
    f['gap_slope'] = float(np.polyfit(d[seen], gap[seen], 1)[0] * 20) if seen.sum() > 5 and np.ptp(d[seen]) > 10 else 0.0  # in per 20 in
    f['side'] = float(np.median([k.u for *_, k in rows]))
    f['side_same'] = float(np.mean([k.u * f['side'] > 0 for *_, k in rows]))
    mean = {i: np.mean([k.h for a, _, _, k in rows if a == i]) for i, *_ in rows}
    e = np.array([height_error(b, k) if height_error else k.h - mean[i] for i, _, b, k in rows])
    f['shift'] = float(np.median(e)) if height_error else 0.0
    order = np.array([j for _, j, *_ in rows], float)
    f['drift'] = float(np.polyfit(order, e, 1)[0]) if np.ptp(order) else 0.0  # in a ball
    f['noise'] = float(np.std(e) / max(1, math.sqrt(len(e))) / max(np.std(order), .5))
    return f


DOCTOR = [
    ('air', lambda f: f['air'],
     'My ruler is off: focal length or missing pictures.', ELSEWHERE, 'place'),
    ('lens', lambda f: abs(f['gap_slope']) > 1.0,
     'The two ways to measure height drift apart with distance: lens or row time.', ELSEWHERE, 'place'),
    ('pose', lambda f: abs(f['gap']) > H_B and f['gap_same'] > .8,
     'My picture of the HIVE is off.', "Press Click corners. If it stays: measure the up CELL's bottom edge, it should be 53.5 in up.", 'place'),
    ('side', lambda f: abs(f['side']) > 3 and f['side_same'] > .8,
     'All balls go to one side: turret or robot place.', 'Drive into the GARDEN corner, press MAIN.', 'relocalize'),
    ('drift', lambda f: abs(f['drift']) > .5 and abs(f['drift']) > 3 * f['noise'],
     'Each ball of a burst lands lower or higher than the one before: belts or battery.', 'Charge the battery, look at the belts.', 'anchor'),
    ('shooter', lambda f: abs(f['shift']) > 1.5 and abs(f['gap']) <= H_B,
     'The shooter changed: every ball is off the same way.', 'Look at the belts and the hood.', 'anchor'),
]


def doctor(bursts, air=None, height_error=None):
    """-> (name, what it is, cure, action) or None"""
    f = facts(bursts, air, height_error)
    if f['n'] < 8:
        return None
    for name, test, say, cure, action in DOCTOR:
        if test(f):
            return name, say, cure, action
    return None


# ---- the table

def echo(speeds, back):
    """79 speeds as we interpolate them against the robot's own"""
    speeds, back = np.asarray(speeds, float), np.asarray(back, float)
    if speeds.shape != back.shape or not np.isfinite(back).all():
        return Check('echo', RED, say="The robot didn't answer with the whole table.", cure='I send it again.')
    off = float(np.max(abs(back / speeds - 1)))
    if off > .001:
        return Check('echo', RED, off, .001, f'The table changed on the way to the robot by {off:.1%}.', 'It is not used. I send it again.')
    return ok('echo', 'the robot has the same table', off, .001)
