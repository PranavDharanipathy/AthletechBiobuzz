"""What the parts hand to each other (vision/notes/DESIGN.md 3). Only the lead changes this file.
in, s, deg, wheel ticks/s, px of the 1920x1080 picture. Field frame = Pedro: x to blue, y away from the audience, z up."""
from dataclasses import dataclass, field

import numpy as np

W, H = 1920, 1080


@dataclass
class Frame:
    n: int
    t: float  # laptop perf_counter clock, first row's middle of exposure
    t_arrive: float
    stamp: str  # device | arrival
    jpeg: bytes
    copy: bool = False


@dataclass
class Cal:
    mode: str = 'default'
    f: float = 1274.0
    f_sd: float = 100.0
    k1: float = 0.0
    k1_sd: float = 0.03
    row_s: float = 0.020  # all 1080 rows
    row_sd: float = 0.006
    source: str = 'prior'


@dataclass
class Pose:
    R: np.ndarray  # X_cam = R @ X_field + t
    t: np.ndarray
    cal: Cal
    tilt: dict  # red, blue: +30 scoring CELL up, -30 audience CELL up
    up: dict  # red, blue: scoring | audience | ?
    cov: np.ndarray = field(default_factory=lambda: np.zeros((8, 8)))  # rotation (rad, camera frame), t, ln f, k1
    support: float = 0.0
    rms: float = 0.0
    margin: float = 0.0
    feet_px: float = float('nan')
    ok: bool = False
    why: str = ''

    @property
    def camera(self):
        return -self.R.T @ self.t


@dataclass
class Opening:
    bottom: np.ndarray  # middle of the inner bottom lip
    U: np.ndarray  # across
    H: np.ndarray  # up the face
    N: np.ndarray  # into the CELL
    poly: np.ndarray  # 5x2 (u, h)


@dataclass
class Evidence:
    t: np.ndarray  # [N]
    x0: int
    y0: int
    stride: int
    L: np.ndarray  # float16 [N,h,w]: log odds of a flying ball, clip(logit(p) - logit(.02), -1.5, 6)
    dx: np.ndarray  # px from the cell's middle to the ball's
    dy: np.ndarray
    rad: np.ndarray  # px
    seen: np.ndarray  # [N] False: no such frame


@dataclass
class Launch:
    turret: np.ndarray  # field, 3
    aim_deg: float  # heading of the shot in the field, 0 = +x, 90 = +y
    dist: float  # turret centre to the aim point on the floor plan, by odometry
    target: float
    v_guess: float  # in/s
    open_s: tuple  # blocker open from, to (laptop s)


@dataclass
class Mark:
    n: int
    t: float  # stamp + y / 1080 * row_s
    x: float
    y: float
    sd: float


@dataclass
class Ball:
    t0: float
    u: float
    h: float  # 0 = inner bottom lip, aim point 7.61
    cov: np.ndarray  # u, h
    h_img: float
    dist: float
    dist_sd: float
    v: float
    elev: float
    marks: list
    possible: int
    rms: float
    thrown: float
    score: float
    p_in: float | None = None
    outcome: str = '?'  # in | out | bounced | ?
    grade: str = 'A'  # A | B | X
    why: list = field(default_factory=list)


@dataclass
class Burst:
    id: int
    station: float
    odo_dist: float
    phi: float  # deg between the shot and straight on
    target: float
    wheel: list
    balls: list
    loaded: int = 4
    pose_before: Pose | None = None
    pose_after: Pose | None = None
    used: bool = True
    why: str = ''
    role: str = 'learn'  # learn | anchor | check


@dataclass
class Table:
    d: np.ndarray  # 27 knots, 33..72
    v: np.ndarray  # TARGET ticks/s
    p: np.ndarray  # mean P(in)
    lo: np.ndarray  # its 10 % bound
    loss: float  # expected worst loss, 0..1
    id: int = 0


@dataclass
class Check:
    name: str
    state: int  # 0 green, 1 yellow, 2 red, 3 not run
    value: float = float('nan')
    limit: float = float('nan')
    say: str = ''
    cure: str = ''
