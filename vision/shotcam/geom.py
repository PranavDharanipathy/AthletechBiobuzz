"""The HIVE and the camera as formulas. Everyone uses these, nobody copies them. Shapes: field.json (made by eval/make_field.py)."""
import json
from pathlib import Path

import numpy as np

from .types import Opening, H, W

FIELD = json.loads((Path(__file__).parent / 'field.json').read_text())
PIVOT_Y, PIVOT_Z = FIELD['pivot']
CX = FIELD['centers_x']
BALL_R = FIELD['ball']['diameter'] / 2
AIM_H = FIELD['aim_h']
COLORS, ENDS, RIMS = ('red', 'blue'), ('scoring', 'audience'), ('opening', 'back')


def to_field(color, p, tilt):
    """hive frame (u across, a along the arm, + = scoring, h square to it) -> field"""
    p = np.asarray(p, float)
    t = np.radians(tilt)
    c, s = np.cos(t), np.sin(t)
    return np.stack([CX[color] + p[..., 0], PIVOT_Y + p[..., 1] * c - p[..., 2] * s, PIVOT_Z + p[..., 1] * s + p[..., 2] * c], -1)


def rim(color, end, rim, tilt, line='outer'):
    """5 sharp corners in the field: bottom left, bottom right, shoulder right, peak, shoulder left (left = small x). line: outer | inner"""
    a = FIELD['rims'][rim]['a'] * (1 if end == 'scoring' else -1)
    uh = np.asarray(FIELD['rims'][rim][line])
    return to_field(color, np.column_stack([uh[:, 0], np.full(5, a), uh[:, 1]]), tilt)


def feet():
    """the 4 feet: outer ends of the two foot bars, middle of the bar at floor height"""
    return np.asarray(FIELD['feet'], float)


def corners44(tilt):
    """the corners net's order: for red, blue / scoring, audience / opening, back: 5 rim corners; then 4 feet"""
    return np.concatenate([rim(c, e, r, tilt[c]) for c in COLORS for e in ENDS for r in RIMS] + [feet()])


def opening(color, end, tilt):
    s = 1 if end == 'scoring' else -1
    a = FIELD['rims']['opening']['a'] * s
    uh = np.asarray(FIELD['rims']['opening']['inner'])
    lip = uh[0, 1]
    o, u, h, n = to_field(color, [[0, a, lip], [1, a, lip], [0, a, lip + 1], [0, a - s, lip]], tilt)
    return Opening(o, u - o, h - o, n - o, uh - [0, lip])


def aim_point(op):
    return op.bottom + AIM_H * op.H


def project(pose, X):
    """field points -> px (x, y) and depth (in). Behind the camera: nan"""
    c = pose.cal
    Y = np.asarray(X, float) @ pose.R.T + pose.t
    z = np.where(Y[..., 2] > 1, Y[..., 2], np.nan)
    a, b = Y[..., 0] / z, Y[..., 1] / z
    d = c.f * (1 + c.k1 * (a * a + b * b))
    return np.stack([a * d + W / 2, b * d + H / 2], -1), z


def ray(pose, xy):
    """px -> direction in the field (unit)"""
    c = pose.cal
    p = (np.asarray(xy, float) - [W / 2, H / 2]) / c.f
    q = p
    for _ in range(8):
        q = p / (1 + c.k1 * (q * q).sum(-1, keepdims=True))
    d = np.concatenate([q, np.ones(q.shape[:-1] + (1,))], -1) @ pose.R
    return d / np.linalg.norm(d, axis=-1, keepdims=True)


def row_time(pose, y):
    return np.asarray(y) / H * pose.cal.row_s


def look_at(camera, target, roll_deg=0.0):
    """R, t of a camera at a field point looking at another"""
    c, z = np.asarray(camera, float), np.asarray(target, float) - np.asarray(camera, float)
    z = z / np.linalg.norm(z)
    x = np.cross(z, [0, 0, 1.0])
    x /= np.linalg.norm(x)
    y = np.cross(z, x)
    r = np.radians(roll_deg)
    R = np.stack([np.cos(r) * x + np.sin(r) * y, -np.sin(r) * x + np.cos(r) * y, z])
    return R, -R @ c
