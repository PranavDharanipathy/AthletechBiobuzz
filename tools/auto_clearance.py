#!/usr/bin/env python3
"""2 Tips autos: every path swept with sudoxE's real outline against the walls, the FLOWERS and the HIVE leg, plus a time estimate.

  python -I tools/auto_clearance.py [red|blue]     (default both)

Reads Constants/Autos/<Red|Blue>TwoTipGardenConstants.java, builds the same paths as the auto (cubic Bezier / line, Pedro linear
heading = shortest turn; the GARDEN -> side FLOWER chain is checked part by part, timed as two moves: a little pessimistic), and checks the robot rectangle (front 8.11 with the dropdown down, 7.88 with it up for the FIArm, back
7.62, sides 7.65; CAD 12-11) every 0.25 in. Obstacles: walls 1.42 in inside 0/144 (field CAD), FLOWERS and HIVE legs as in the
Pedro visualizer's BIOBUZZ field. Touch paths are meant to end on a FLOWER / wall: they're reported, not failed.
Time: trapezoid at MAX_SPEED / ACCEL (not measured on sudoxE yet: an estimate), slow paths at their cap, plus the waits.
"""
import math
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
CONSTANTS = os.path.join(ROOT, 'TeamCode', 'src', 'main', 'java', 'org', 'firstinspires', 'ftc', 'teamcode', 'Constants', 'Autos')
WALL = 1.42
FRONT_DOWN, FRONT_UP, BACK, SIDE = 8.11, 7.88, 7.62, 7.65
#FIArm four-bar (CAD 12-11, MISTAKES M13): lowering, the bar swings out to 14.51 in ahead of the center; at the shot position (0.6)
#10.4-11.4 in at ~10 in high (autos shoot with it up: 6-7 in). Where it lowers, the FLOWER's tip must be past the sweep
FIARM_SWEEP, FLOWER_TIP_FROM_STAGE, FIARM_DOWN_REACH = 14.51, 16.67, 13.47
MAX_SPEED, ACCEL, TURN_RATE = 45.0, 40.0, 180.0
OBSTACLES = {
    'Red HIVE leg': [(46, 50), (48.6, 50), (48.6, 91.4), (46, 91.4)],
    'Blue HIVE leg': [(96.5, 91.4), (93.9, 91.4), (93.9, 50), (96.5, 50)],
    'Scoring-Side FLOWER': [(43.4, 141.5), (50.1, 141.5), (50.1, 139.4), (46.75, 137.7), (43.4, 139.4)],
    'Blue Alliance FLOWER': [(141.5, 98.1), (139.4, 98.1), (137.7, 94.75), (139.4, 91.4), (141.5, 91.4)],
    'Audience-Side FLOWER': [(91.15, 0), (97.8, 0), (97.8, 2.1), (94.5, 3.8), (91.15, 2.1)],
    'Red Alliance FLOWER': [(0, 50.35), (2.1, 50.35), (3.8, 47), (2.1, 43.65), (0, 43.65)],
}


def constants(color):
    src = open(os.path.join(CONSTANTS, '%sTwoTipGardenConstants.java' % color.capitalize()), encoding='utf-8').read()
    out = {}
    for m in re.finditer(r'public static double\[\]\s+(\w+)\s*=\s*\{([^}]*)\}', src):
        out[m.group(1)] = [float(x) for x in m.group(2).split(',')]
    for m in re.finditer(r'public static double\s+([^;]+);', src):
        for part in m.group(1).split(','):
            k, v = part.split('=')
            out[k.strip()] = float(v)
    return out


def bezier(p0, c1, c2, p3, t):
    u = 1 - t
    return tuple(u * u * u * p0[k] + 3 * u * u * t * c1[k] + 3 * u * t * t * c2[k] + t * t * t * p3[k] for k in range(2))


def turn(a, b):
    d = (b - a + 180) % 360 - 180
    return d


def outline(x, y, h, front):
    c, s = math.cos(math.radians(h)), math.sin(math.radians(h))
    pts = [(front, SIDE), (front, -SIDE), (-BACK, -SIDE), (-BACK, SIDE)]
    return [(x + c * px - s * py, y + s * px + c * py) for px, py in pts]


def seg_dist(p, a, b):
    ax, ay, bx, by = a[0], a[1], b[0], b[1]
    dx, dy = bx - ax, by - ay
    t = max(0, min(1, ((p[0] - ax) * dx + (p[1] - ay) * dy) / max(1e-12, dx * dx + dy * dy)))
    return math.hypot(p[0] - ax - t * dx, p[1] - ay - t * dy)


def inside(p, poly):
    n, c = len(poly), False
    for i in range(n):
        a, b = poly[i], poly[(i + 1) % n]
        if (a[1] > p[1]) != (b[1] > p[1]) and p[0] < a[0] + (p[1] - a[1]) * (b[0] - a[0]) / (b[1] - a[1]):
            c = not c
    return c


def clearance(rect, poly):
    """distance between two convex polygons (0 if touching/overlapping)"""
    if any(inside(p, poly) for p in rect) or any(inside(p, rect) for p in poly):
        return 0.0
    best = float('inf')
    for P, Q in ((rect, poly), (poly, rect)):
        for p in P:
            for i in range(len(Q)):
                best = min(best, seg_dist(p, Q[i], Q[(i + 1) % len(Q)]))
    return best


def check(name, p0, ctrl, p1, front, touch=False, leaves=False, under=False):
    under = under and touch
    n = max(2, int(math.hypot(p1[0] - p0[0], p1[1] - p0[1]) / 0.25))
    worst = (float('inf'), '')
    length, last = 0.0, None
    dh = turn(p0[2], p1[2])
    for k in range(n + 1):
        t = k / n
        xy = bezier(p0, ctrl[0], ctrl[1], p1, t) if ctrl else (p0[0] + t * (p1[0] - p0[0]), p0[1] + t * (p1[1] - p0[1]))
        if last:
            length += math.hypot(xy[0] - last[0], xy[1] - last[1])
        last = xy
        #a touch path aims ~1 in past the contact: the first 2.5 in are the robot backing off what it touched
        if leaves and length < 2.5:
            continue
        rect = outline(xy[0], xy[1], p0[2] + t * dh, front)
        wall = min(min(px - WALL, 144 - WALL - px, py - WALL, 144 - WALL - py) for px, py in rect)
        if wall < worst[0]:
            worst = (wall, 'wall at t %.2f' % t)
        for oname, poly in OBSTACLES.items():
            #FIArm down: its bar slides under the FLOWERS on purpose; walls and HIVE legs still count
            if under and 'FLOWER' in oname:
                continue
            c = clearance(rect, poly)
            if c < worst[0]:
                worst = (c, '%s at t %.2f' % (oname, t))
    flag = 'touch' if touch else ('OK' if worst[0] >= 1.0 else 'TIGHT' if worst[0] > 0 else 'HIT')
    print('  %-34s %5.1f in, turns %+4.0f deg, closest %5.2f in (%s)  %s' % (name, length, dh, worst[0], worst[1], flag))
    return length, abs(dh), flag


def move_time(length, dh, cap=None):
    v = min(MAX_SPEED, cap) if cap else MAX_SPEED
    ramp = v * v / ACCEL
    t = 2 * v / ACCEL + (length - ramp) / v if length > ramp else 2 * math.sqrt(length / ACCEL)
    return max(t, dh / TURN_RATE)


def run(color):
    c = constants(color)
    P = lambda k: c[k]
    C = lambda k: [(c[k][0], c[k][1]), (c[k][2], c[k][3])]
    print('%s 2 Tips (tip 1 preload, tip 2 GARDEN + side FLOWER)' % color.upper())
    feed = c['SHOT_FEED_SECONDS'] + c['SHOT_SETTLE_SECONDS']
    def ahead(k, d, name):
        x, y, h = c[k]
        c[name] = [x + d * math.cos(math.radians(h)), y + d * math.sin(math.radians(h)), h]
    #creeps (Drive.creep) as the moves they plan: stalls end them sooner. Into a FLOWER: the FIArm bar (on the floor) ends 0.5 in off the
    #wall behind it, meant: reported as a touch. Touch = front 1 in past the FLOWER tip (16.67 in from the stage)
    ahead('WALL_SHOT_STAGE', 3.0, '_WALL')
    x, y, h = c['GARDEN_STAGE']
    c['_GFRONT'] = [x, c['GARDEN_TOUCH'][1], h]
    w, st = c['WALL_SHOT_STAGE'], c['SIDE_FLOWER_STAGE']
    c['_BACKOFF'] = [w[0], w[1] + 0.6 * (st[1] - w[1]), st[0] + 0.4 * (w[0] - st[0]), st[1]]
    ahead('SIDE_FLOWER_STAGE', c['SIDE_FLOWER_CREEP_INCHES'], '_TOUCH')
    ahead('ALLIANCE_FLOWER_STAGE', c['ALLIANCE_FLOWER_CREEP_INCHES'], '_ATOUCH')
    creep, back = c['FLOWER_CREEP_INCHES_PER_SECOND'], c['BACK_OUT_INCHES_PER_SECOND']
    main = [
        ('shoot preload at START (tip 1)', None, c['SHOT_TIMEOUT_SECONDS'] * 0.5 + feed),
        ('START -> GARDEN stage', ('START', 'GARDEN_CONTROLS', 'GARDEN_STAGE', FRONT_DOWN, False, None), 0),
        ('GARDEN creep straight in', ('GARDEN_STAGE', None, '_GFRONT', FRONT_DOWN, True, c['GARDEN_CREEP_INCHES_PER_SECOND']), 0.25),
        ('GARDEN creep right to the side wall', ('_GFRONT', None, 'GARDEN_TOUCH', FRONT_DOWN, True, c['GARDEN_SIDE_INCHES_PER_SECOND']), c['GARDEN_DWELL_SECONDS'] + 0.25),
        ('GARDEN -> lane end (no stop)', ('GARDEN_TOUCH', 'LANE_CONTROLS', 'LANE_END', FRONT_DOWN, False, None), 0),
        ('lane end -> wall shot stage (turn, no stop)', ('LANE_END', None, 'WALL_SHOT_STAGE', FRONT_DOWN, False, None), 0),
        ('creep to the wall', ('WALL_SHOT_STAGE', None, '_WALL', FRONT_DOWN, True, c['GARDEN_CREEP_INCHES_PER_SECOND']), 0.25),
        ('shoot GARDEN 4 from the wall (tip 2)', None, feed + 0.3),
        ('wall -> side FLOWER stage (curve)', ('_WALL', '_BACKOFF', 'SIDE_FLOWER_STAGE', FRONT_DOWN, False, None), c['FIARM_SETTLE_SECONDS']),
        ('creep into the FLOWER (by distance)', ('SIDE_FLOWER_STAGE', None, '_TOUCH', FIARM_DOWN_REACH, True, creep), c['FLOWER_DWELL_SECONDS']),
        ('back out, dropdown down (FIArm down)', ('_TOUCH', None, 'SIDE_FLOWER_STAGE', FIARM_DOWN_REACH, True, back), c['INTAKE_FROM_FIARM_SECONDS']),
        ('FIArm up at the stage', None, c['FIARM_SETTLE_SECONDS']),
        ('stage -> wall shot stage (FIArm up)', ('SIDE_FLOWER_STAGE', None, 'WALL_SHOT_STAGE', FRONT_DOWN, False, None), 0),
        ('creep to the wall (FIArm up)', ('WALL_SHOT_STAGE', None, '_WALL', FRONT_DOWN, True, c['GARDEN_CREEP_INCHES_PER_SECOND']), 0.25),
        ('shoot the FLOWER 4 (tip 2 = 8)', None, feed + 0.3),
    ]
    park = [('wall -> PARK', ('WALL_SHOT_STAGE', None, 'PARK', FRONT_DOWN, False, None), 0)]
    bonus = [
        ('wall -> alliance FLOWER stage', ('WALL_SHOT_STAGE', 'ALLIANCE_FLOWER_CONTROLS', 'ALLIANCE_FLOWER_STAGE', FRONT_DOWN, False, None), c['FIARM_SETTLE_SECONDS']),
        ('creep into the alliance FLOWER (by distance)', ('ALLIANCE_FLOWER_STAGE', None, '_ATOUCH', FIARM_DOWN_REACH, True, creep), c['FLOWER_DWELL_SECONDS']),
        ('back out', ('_ATOUCH', None, 'ALLIANCE_FLOWER_STAGE', FIARM_DOWN_REACH, True, back), 0),
        ('alliance stage -> PARK_LOW', ('ALLIANCE_FLOWER_STAGE', 'PARK_LOW_CONTROLS', 'PARK_LOW', FRONT_DOWN, False, None), 0),
    ]

    def walk(plan, total):
        bad = 0
        for name, path, wait in plan:
            t = wait
            if path:
                a, ctrl, b, front, touch, cap = path
                length, dh, flag = check(name, P(a), C(ctrl) if ctrl else None, P(b), front, touch, a == 'START' or a.endswith('TOUCH') or a in ('_WALL', '_GFRONT'), front == FIARM_DOWN_REACH)
                bad += flag == 'HIT' or flag == 'TIGHT'
                t += move_time(length, dh, cap)
            else:
                print('  %-34s' % name)
            total += t
            print('      %5.1f s (at %5.1f s)' % (t, total))
        return total, bad

    bad = 0
    #M13: the FIArm lowers at the side and alliance stages; its sweep must clear the FLOWER's tip
    side_gap = FLOWER_TIP_FROM_STAGE + abs(c['SIDE_FLOWER_STAGE'][1] - (121.03 if color == 'red' else 20.47))
    for where, gap in (('side FLOWER', side_gap), ('alliance FLOWER', FLOWER_TIP_FROM_STAGE)):
        ok = gap - FIARM_SWEEP >= 1.0
        print('  FIArm lowers %.2f in from the %s tip: sweep %.2f, %s' % (gap, where, FIARM_SWEEP, 'OK' if ok else 'HIT'))
        bad += not ok
    t_main, b0 = walk(main, 0.0)
    bad += b0
    t_park, b1 = walk(park, t_main)
    print('  -- or, with >= %.1f s left after tip 2 (%.1f s left here):' % (c['ALLIANCE_FLOWER_NEEDS_SECONDS'], c['AUTO_LIMIT_SECONDS'] - t_main))
    t_bonus, b2 = walk(bonus, t_main)
    bad += b1 + b2
    print('  estimated: tip 2 done %.1f s, parked %.1f s; with the alliance FLOWER %.1f s (limit %.1f). %d path(s) under 1 in from something they shouldn\'t touch'
          % (t_main, t_park, t_bonus, c['AUTO_LIMIT_SECONDS'], bad))
    return bad


def main():
    colors = sys.argv[1:] or ['red', 'blue']
    sys.exit(1 if sum(run(k) for k in colors) else 0)


if __name__ == '__main__':
    main()
