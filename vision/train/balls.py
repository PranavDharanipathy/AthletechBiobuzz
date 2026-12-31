"""What balls do at and inside the HIVE: go in, stay, bounce out, miss, and the CELL that tips. Only for the rehearsal's truth and its pictures.

    out = burst(shots, tilt, up, rng, inside=3, fates=None, tip_at=8)
shots: list of dict(t0, p, v, cd=.45, lift=.17, spin) = a ball leaving the robot (s, in, in/s). tilt: {'red': 30, 'blue': 30} deg. up: ('red', 'scoring') = the CELL aimed at.
fates[i]: None = as the physics says, 'stay' = dead bounce, 'bounce' = comes back out, 'pass' = the ball doesn't touch the HIVE.
out: balls = [dict(t, p, kind, outcome, u, h, t_cross)] one path each (2 ms steps, first the ones already inside), tilt = {'red': (t, deg), ...}, tipped = time or None.
u, h = where the centre goes through the opening's plane (h from the inner bottom lip)."""
import math
import numpy as np
from scenes import CX, J, PY, PZ, X

R, DT = J["ball"]["diameter"] / 2, .002
OPEN, BACK = J["rims"]["opening"]["a"], J["rims"]["back"]["a"]
LIP = J["rims"]["opening"]["inner"][0][1]
G = np.array([0, 0, -386.09])
# match clips, 12-30: a tip 2.7 s in 51 (7 clips, .3 s of that is the ruler's), clip medians 1.9-3.2, level after about 2/3 of it; 4 balls kept .02-.32 of their speed off the back skin;
# floor .52 in 46 bounces (10-90 % .33-.67), .61 in 79 by an independent check, .58 in 40 hold ones: .60
SWING, CREEP, SKIN, FLOOR = (1.6, 2.9), 1.6, (.02, .32), (.60, .13)
K = 1.2 * math.pi * .0355 ** 2 / 2 / (J["ball"]["mass_g"] / 1000) * .0254      # per inch, times Cd


def _planes():
    """inside of a CELL in (u, h): normal pointing in, offset"""
    p = np.array(J["rims"]["opening"]["inner"], float)
    out = []
    for i in range(5):
        a, b = p[i], p[(i + 1) % 5]
        n = np.array([-(b - a)[1], (b - a)[0]])
        n /= np.linalg.norm(n)
        out.append((*n, n @ a))
    return np.array(out)


WALL = _planes()


def _frame(color, deg):
    t = math.radians(deg)
    c, s = math.cos(t), math.sin(t)
    return np.array([[1, 0, 0], [0, c, s], [0, -s, c]])         # rows: u, a, h


def burst(shots, tilt, up, rng, inside=0, fates=None, tip_at=8, seconds=None):
    color, end = up
    sg = 1 if end == "scoring" else -1
    O = np.array([CX[color], PY, PZ])
    t0 = min([s["t0"] for s in shots], default=0.0) - .3
    T = seconds or max([s["t0"] for s in shots], default=0.0) + 2.2 - t0
    n, m = int(T / DT), inside + len(shots)
    own, own2 = rng.spawn(2)  # the rim's draws stay what they were, and a ball keeps its numbers when more follow
    swing, skin, floor = own.uniform(*SWING), own.uniform(*SKIN, m), np.clip(own2.normal(*FLOOR, m), .25, .9)
    end, n = n, n + (int((SWING[1] + .5) / DT) if tip_at and m >= tip_at else 0)
    fates = list(fates or [None] * len(shots))
    deg, rate, tipped = {k: float(v) for k, v in tilt.items()}, 0.0, None
    M = _frame(color, deg[color])
    pos, vel = np.zeros((m, 3)), np.zeros((m, 3))
    for i in range(inside):         # rows against the back wall
        q = np.array([-7.2 + 2.9 * (i % 6), sg * (BACK + R + .05 + 2.5 * (i // 6)), LIP + R + .02])
        pos[i] = O + q @ M
    alive = np.array([True] * inside + [False] * len(shots))
    state = ["in"] * inside + ["fly"] * len(shots)       # fly -> in (went through) -> out (came back)
    outcome, cross = ["in"] * inside + ["short"] * len(shots), [None] * m
    path, degs = np.full((n, m, 3), np.nan), np.zeros(n)
    birth = np.array([-1.0] * inside + [s["t0"] for s in shots])
    fate = [None] * inside + fates

    for k in range(n):
        t = t0 + k * DT
        if k >= end and (tipped is None or t > tipped + swing + .4):
            path, degs, n = path[:k], degs[:k], k
            break
        M = _frame(color, deg[color])
        for i in np.nonzero(~alive & (birth <= t))[0]:
            s = shots[i - inside]
            alive[i], pos[i], vel[i] = True, np.array(s["p"], float), np.array(s["v"], float)
        turn = np.array([math.radians(rate), 0, 0])
        for i in np.nonzero(alive)[0]:
            s = shots[i - inside] if i >= inside else {}
            v = vel[i]
            sp = float(np.linalg.norm(v))
            a = G - K * s.get("cd", .45) * sp * v
            if state[i] == "fly" and sp > 1:
                f = np.array([-v[1], v[0], 0]) / max(math.hypot(v[0], v[1]), 1e-6)     # left of the flight
                a = a + K * s.get("lift", .17) * sp * np.cross(v, f)
            old = M @ (pos[i] - O)
            vel[i] = v + a * DT
            pos[i] = pos[i] + vel[i] * DT
            q = M @ (pos[i] - O)
            was, now = old[1] * sg, q[1] * sg
            if state[i] in ("fly", "out") and was > OPEN >= now:        # "out": falls back
                g, first = (was - OPEN) / max(was - now, 1e-9), state[i] == "fly"
                c = old + (q - old) * g
                clear = (WALL[:, :2] @ c[[0, 2]] - WALL[:, 2]).min()
                if first:
                    cross[i] = (t + g * DT, c[0], c[2] - LIP, clear)
                if first and fate[i] == "pass" or clear < -R:
                    outcome[i] = outcome[i] if not first else "over" if c[2] > 5 else "short" if c[2] < LIP else "wide"
                    state[i] = "miss"
                elif clear < .35 * R:            # hits the rim: thrown back, dropped in or past it
                    j = int(np.argmin(WALL[:, :2] @ c[[0, 2]] - WALL[:, 2]))
                    way = 1 if first or clear > 0 else -1
                    nrm = M.T @ np.array([way * WALL[j, 0], sg * .8 * rng.uniform(.2, 1), way * WALL[j, 1]])
                    nrm /= np.linalg.norm(nrm)
                    vn = vel[i] @ nrm
                    vel[i] = vel[i] - min(vn, 0) * 1.6 * nrm + rng.normal(0, 8, 3)
                    outcome[i] = "rim" if first else outcome[i]
                    if vel[i] @ M[1] * sg >= 0:
                        state[i], q = "out", c + [0, sg * .02, 0]
                        pos[i], now = O + q @ M, OPEN + .02
                    elif way > 0:
                        state[i], outcome[i] = "in", "in"
                    else:
                        state[i] = "miss"
                else:
                    state[i], outcome[i] = "in", "in"
            if state[i] != "in" and fate[i] != "pass" and BACK - R < now < OPEN:        # the CELL from outside
                far = WALL[:, :2] @ q[[0, 2]] - WALL[:, 2]
                j = int(np.argmin(far))
                deep, nr = min((far[j] + R, (-WALL[j, 0], 0, -WALL[j, 1])), (now - BACK + R, (0, -sg, 0)))
                if deep > 0:
                    nw = M.T @ np.array(nr)
                    pos[i] = pos[i] + nw * min(deep, .05)
                    vel[i] = vel[i] - min(vel[i] @ nw, 0) * 1.4 * nw
            if state[i] == "in":
                e = .12 if fate[i] == "stay" else .85 if fate[i] == "bounce" else skin[i]
                wall = np.cross(turn, pos[i] - O)
                rel = vel[i] - wall
                hits = [(WALL[j, :2] @ q[[0, 2]] - WALL[j, 2], np.array([WALL[j, 0], 0, WALL[j, 1]])) for j in range(5)]
                if now < BACK + 3 * R:
                    hits.append((now - BACK, np.array([0, sg, 0])))
                for d, nr in hits:
                    if d < R:
                        nw = M.T @ nr
                        vn = rel @ nw
                        pos[i] = pos[i] + nw * (R - d)
                        if vn < 0:
                            back = nr[1] != 0
                            rel = rel - vn * (1 + (e if vn < -12 else 0)) * nw
                            if fate[i] == "bounce" and back and vn < -20:
                                rel = rel + M.T @ np.array([0, sg * 45, 30.0])       # enough to clear the lip again
                            rel = rel * (1 - (.02 if vn > -12 else .12))
                vel[i] = rel + wall
                if now > OPEN + .5:
                    state[i] = "out"
                    outcome[i] = "tipped" if tipped is not None else "bounced"
            elif state[i] != "fly" or pos[i][2] < 4:
                if pos[i][2] < R:
                    pos[i][2] = R
                    if vel[i][2] < 0:
                        vel[i] = vel[i] * [.86, .86, -floor[i] if vel[i][2] < -15 else 0]
        live = np.nonzero(alive)[0]
        for x in range(len(live)):               # balls push each other apart
            for y in range(x + 1, len(live)):
                i, j = live[x], live[y]
                d = pos[i] - pos[j]
                l2 = d @ d
                if l2 < 4 * R * R:
                    l = max(math.sqrt(l2), 1e-6)
                    nr = d / l
                    gap = (2 * R - l) / 2
                    pos[i], pos[j] = pos[i] + nr * gap, pos[j] - nr * gap
                    vn = (vel[i] - vel[j]) @ nr
                    if vn < 0:
                        vel[i], vel[j] = vel[i] - .7 * vn * nr, vel[j] + .7 * vn * nr
        if tipped is None and tip_at and sum(s == "in" and abs(vel[i] @ X) + np.linalg.norm(vel[i]) < 260 and alive[i] for i, s in enumerate(state)) >= tip_at:
            tipped = t
        if tipped is not None:                   # creeps to level, then falls
            s, by = min((t - tipped) / swing, 1), -2 * tilt[color]
            rate = by * CREEP * s ** (CREEP - 1) / swing if s < 1 else 0.0
            deg[color] = tilt[color] + by * s ** CREEP
        path[k][alive], degs[k] = pos[alive], deg[color]
    tt = t0 + np.arange(n) * DT
    out = []
    for i in range(m):
        ok = ~np.isnan(path[:, i, 0])
        c = cross[i]
        out.append(dict(t=tt[ok], p=path[ok, i], kind="pollen", inside=i < inside, outcome=outcome[i], t_cross=c and c[0], u=c and float(c[1]), h=c and float(c[2]), clear=c and float(c[3])))
    tl = {k: (tt, degs if k == color else np.full(n, tilt[k])) for k in tilt}
    return dict(balls=out, tilt=tl, tipped=tipped)


def shot(robot, aim, speed, hood=59.0, side=0.0, t0=0.0, z=11.6, **kw):
    """a ball from robot (x, y) toward aim (x, y): speed in/s, hood deg over the floor, side deg to the left"""
    a = math.atan2(aim[1] - robot[1], aim[0] - robot[0]) + math.radians(side)
    h = math.radians(hood)
    return dict(t0=t0, p=[robot[0], robot[1], z], v=[speed * math.cos(h) * math.cos(a), speed * math.cos(h) * math.sin(a), speed * math.sin(h)], **kw)
