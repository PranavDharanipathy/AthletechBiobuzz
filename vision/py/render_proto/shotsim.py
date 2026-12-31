"""Prototype renderer for Shot Cam: a GLSL analytic path tracer (moderngl, hidden context).
Frame: Pedro inches, x toward blue, y away from the audience, z up. Geometry from docs/FIELD.md."""
import glob, math, os, time
import cv2
import moderngl
import numpy as np

HERE = os.path.dirname(os.path.abspath(__file__))
HDRI = os.path.join(HERE, "..", "..", "data", "render", "hdri")
INF = 1e9
PIVOT_Z = 43.95
H0 = -1.36          # opening bottom below the arm line, so the up opening's bottom is at 53.5 in
S_IN, S_OUT = 9.42, 21.455
PENTA = np.array([(-10, 0), (10, 0), (10, 7.61), (0, 14), (-10, 7.61)], float)
GRAV = -386.09


def unit(v):
    v = np.asarray(v, float)
    return v / np.linalg.norm(v)


def srgb(c):
    return np.asarray(c, float) ** 2.2


def fib(n):
    i = np.arange(n) + 0.5
    z, a = 1 - 2 * i / n, math.pi * (1 + 5 ** 0.5) * i
    r = np.sqrt(1 - z * z)
    return np.stack([r * np.cos(a), r * np.sin(a), z], 1).astype("f4")


class Scene:
    def __init__(self):
        self.prims, self.balls, self.groups, self.glass, self.lights = [], [], [], [], []
        self.gp = 0

    def box(self, c, x, y, z, h, col, spec=0.04, metal=0.0, tex=-1, uv=0.05, mix=1.0):
        self.prims.append([*c, 0, *x, h[0], *y, h[1], *z, h[2], *col, mix, spec, metal, tex, uv])

    def bar(self, a, b, w, d, up, col, **k):
        a, b = np.asarray(a, float), np.asarray(b, float)
        x = unit(b - a)
        y = unit(np.cross(up, x))
        self.box((a + b) / 2, x, y, np.cross(x, y), (np.linalg.norm(b - a) / 2, w / 2, d / 2), col, **k)

    def caps(self, a, b, r, col, spec=0.05, metal=0.0):
        a, b = np.asarray(a, float), np.asarray(b, float)
        self.prims.append([*((a + b) / 2), 1, *unit(b - a), np.linalg.norm(b - a) / 2, 0, 0, 0, r, 0, 0, 0, 0, *col, 0, spec, metal, -1, 1])

    def ball(self, p, r, col, v=(0, 0, 0), spin=(0, 0, 0), rng=None, holes=0.9925):
        q = unit(rng.normal(size=4)) if rng is not None else (0, 0, 0, 1)
        self.balls.append([*p, r, *v, holes, *q, *spin, 0, *col, 0])

    def quad(self, c, u, v, haze=0.02, tri=0, wobble=0.03, cell=1):
        self.glass.append([*c, 0, *u, 0, *v, 0, haze, tri, wobble, cell])

    def light(self, c, u, v, e):
        self.lights.append([*c, 0, *u, 0, *v, 1, *e, 0])

    def end_group(self, b0):
        ps = self.prims[self.gp:]
        pts, rad = [], []
        for p in ps:
            pts.append(p[:3])
            rad.append(p[7] + p[11] if p[3] else math.sqrt(p[7] ** 2 + p[11] ** 2 + p[15] ** 2))
        for b in self.balls[b0:]:
            pts.append(b[:3])
            rad.append(b[3])
        if pts:
            pts, rad = np.array(pts), np.array(rad)
            c = (pts.min(0) + pts.max(0)) / 2
            r = (np.linalg.norm(pts - c, axis=1) + rad).max()
            self.groups.append((c, r, self.gp, len(ps), b0, len(self.balls) - b0))
        self.gp = len(self.prims)


def hive_frame(cx, theta):
    a = np.array([0, math.cos(theta), math.sin(theta)])
    u = np.array([0, -math.sin(theta), math.cos(theta)])
    return np.array([cx, 72.0, PIVOT_Z]), a, u


def opening_corners(cx, theta, k, s):
    o, a, u = hive_frame(cx, theta)
    return np.array([o + a * k * s + np.array([x, 0, 0]) + u * (H0 + h) for x, h in PENTA])


def make(rng, bg=None):
    S = Scene()
    kp = {}
    pollen = srgb([rng.uniform(.86, .98), rng.uniform(.78, .92), rng.uniform(.03, .22)])
    nect = {"red": srgb([rng.uniform(.75, .9), .1, .16]), "blue": srgb([.12, .16, rng.uniform(.6, .85)])}
    # flying balls first: a burst seen at one instant
    nfly = int(rng.integers(1, 6))
    side = rng.choice([-1, 1])
    goal_x = rng.choice([59.25, 84.75])
    th = {"red": side * math.radians(30), "blue": side * math.radians(30)}
    if rng.random() < 0.3:
        th["blue"] = -th["blue"]
    if rng.random() < 0.2:
        k = rng.choice(["red", "blue"])
        th[k] = math.radians(rng.uniform(-30, 30))
    aim = np.array([goal_x, 72 + side * 15.47, 60.1])
    ang, dist = rng.uniform(-1.0, 1.0), rng.uniform(35, 70)
    bot = np.array([aim[0] + math.sin(ang) * dist, aim[1] + side * math.cos(ang) * dist, 11.6])
    bot[:2] = np.clip(bot[:2], 12, 132)
    d = np.linalg.norm(aim[:2] - bot[:2])
    hood = math.radians(59)
    for i in range(nfly):
        # drag-free speed to reach the aim point, then scattered
        v = math.sqrt(max(-GRAV * d * d / (2 * math.cos(hood) ** 2 * max(d * math.tan(hood) - (aim[2] - 11.6), 4)), 1)) * rng.normal(1.0, 0.05)
        t = rng.uniform(0.02, 0.95)
        dirxy = unit(aim[:2] - bot[:2])
        a = rng.normal(0, 0.04)
        dirxy = np.array([dirxy[0] * math.cos(a) - dirxy[1] * math.sin(a), dirxy[0] * math.sin(a) + dirxy[1] * math.cos(a)])
        vel = np.array([*(dirxy * v * math.cos(hood)), v * math.sin(hood)])
        p = bot + vel * t + np.array([0, 0, .5 * GRAV * t * t])
        vel = vel + np.array([0, 0, GRAV * t])
        if rng.random() < 0.25:     # bounced off something
            p = aim + rng.normal(0, 12, 3)
            vel = rng.normal(0, 90, 3)
        p[2] = max(p[2], 1.4)
        nec = rng.random() < 0.15
        S.ball(p, 1.8 if nec else 1.4, nect[rng.choice(["red", "blue"])] if nec else pollen * rng.uniform(.9, 1.05), vel, np.cross([0, 0, 1], [*dirxy, 0]) * -rng.uniform(20, 160), rng)
    S.groups.append((np.zeros(3), INF, 0, 0, 0, nfly))
    alu = np.array([.62, .63, .64]) * rng.uniform(.6, 1.1)
    rim = {"red": srgb([rng.uniform(.75, .92), rng.uniform(.08, .2), rng.uniform(.08, .2)]), "blue": srgb([rng.uniform(.08, .2), rng.uniform(.08, .25), rng.uniform(.6, .9)])}
    haze, wob = rng.uniform(.02, .16), rng.uniform(.0, .15)
    for name, cx in (("red", 59.25), ("blue", 84.75)):
        o, a, u = hive_frame(cx, th[name])
        X = np.array([1.0, 0, 0])
        for k in (-1, 1):
            b0 = len(S.balls)
            w, dp = rng.uniform(.6, .9), rng.uniform(.7, 1.1)
            for s in (S_IN, S_OUT):
                c = opening_corners(cx, th[name], k, s)
                mid = c.mean(0)
                c2 = c + np.array([unit(q - mid) for q in c]) * w * .6
                for i in range(5):
                    S.bar(c2[i], c2[(i + 1) % 5], w, dp, a, rim[name], spec=.06)
                if s == S_OUT:
                    kp[(name, int(k))] = c
            ci, co = opening_corners(cx, th[name], k, S_IN), opening_corners(cx, th[name], k, S_OUT)
            for i in range(5):
                S.caps(ci[i], co[i], .16, alu, .3, .5)
            fl = (ci[0] + ci[1] + co[0] + co[1]) / 4 - u * .1
            S.box(fl, X, a, u, (10, (S_OUT - S_IN) / 2, .06), srgb([.93, .94, .96]) * rng.uniform(.7, 1), spec=.05)
            for i in range(1, 5):
                p = [ci[i], ci[(i + 1) % 5], co[i], co[(i + 1) % 5]]
                S.quad(sum(p) / 4, (p[1] - p[0]) / 2, (p[2] - p[0]) / 2, haze, 0, wob)
            m = (ci[0] + ci[1]) / 2
            S.quad(m + u * 3.805, X * 10, u * 3.805, haze, 0, wob)
            S.quad(m + u * (7.61 + 3.195), X * 10, u * 3.195, haze, 1, wob)
            up = k * math.sin(th[name]) > 0
            if up:      # scored balls lie against the inner end
                for j in range(int(rng.integers(0, 12))):
                    row = j // 7
                    q = m + X * (-8.4 + 2.8 * (j % 7) + rng.uniform(-.1, .1)) + a * k * (1.4 + 2.5 * row) + u * 1.45
                    S.ball(q, 1.4, pollen, rng=rng)
            S.end_group(b0)
        b0 = len(S.balls)
        for sx in (-6, 6):
            S.bar(o + X * sx - a * 9.6 - u * 2.2, o + X * sx + a * 9.6 - u * 2.2, 1.0, 1.8, u, alu, spec=.2, metal=.5)
        S.end_group(b0)
    b0 = len(S.balls)
    for x in (72 - 24, 72 + 24):
        for sy in (-1, 1):
            S.bar((x, 72, PIVOT_Z), (x, 72 + sy * 18.6, .8), 1.1, 1.9, (1, 0, 0), alu, spec=.15, metal=.5)
        S.bar((x, 72 - 19, .8), (x, 72 + 19, .8), 1.5, 1.2, (0, 0, 1), alu, spec=.15, metal=.5)
    S.bar((48, 72, PIVOT_Z), (96, 72, PIVOT_Z), 1.4, 1.4, (0, 0, 1), alu, spec=.15, metal=.5)
    if rng.random() < .6:       # the yellow sign: a real distractor
        S.box((72, 71, 38), (1, 0, 0), (0, 1, 0), (0, 0, 1), (rng.uniform(8, 12), .1, 2.6), srgb([.95, .82, .1]))
    S.end_group(b0)
    # FLOWERS: green posts, yellow rings
    for fx, fy in ((94.475, 3.8), (46.75, 137.7), (3.8, 47), (137.7, 94.75)):
        if rng.random() < .15:
            continue
        b0 = len(S.balls)
        for i in range(4):
            q = i * math.pi / 2 + .785
            S.caps((fx + 2.1 * math.cos(q), fy + 2.1 * math.sin(q), 3), (fx + 2.1 * math.cos(q), fy + 2.1 * math.sin(q), 20.5), .5, srgb([.3, .72, .12]))
        for i in range(8):
            q, r = i * math.pi / 4, (i + 1) * math.pi / 4
            S.caps((fx + 2.4 * math.cos(q), fy + 2.4 * math.sin(q), 21), (fx + 2.4 * math.cos(r), fy + 2.4 * math.sin(r), 21), .5, srgb([.97, .75, .1]))
        S.box((fx, fy, 1.5), (1, 0, 0), (0, 1, 0), (0, 0, 1), (2.4, 2.4, 1.5), (.03, .03, .03))
        for j in range(int(rng.integers(0, 5))):
            S.ball((fx, fy, 4.5 + 2.85 * j), 1.4, pollen, rng=rng)
        S.end_group(b0)
    # perimeter: official clear panels with black rails, or wooden boards
    half, wood = 70.58, rng.random() < .4
    b0 = len(S.balls)
    for dx, dy in ((1, 0), (-1, 0), (0, 1), (0, -1)):
        c = np.array([72 + dx * (half + .6), 72 + dy * (half + .6), 0])
        t = np.array([-dy, dx, 0.0])
        if wood:
            S.box(c + (0, 0, 5), t, (dx, dy, 0), (0, 0, 1), (half + 1, .6, 5), srgb(np.array([.80, .68, .48]) * rng.uniform(.7, 1.1)))
        else:
            for z in (.5, 12.2):
                S.box(c + (0, 0, z), t, (dx, dy, 0), (0, 0, 1), (half + 1, .5, .5), (.02, .02, .02), spec=.08)
            S.quad(c + (0, 0, 6.3), t * half, np.array([0, 0, 5.8]), haze * .6, 0, .02, 0)
    S.end_group(b0)
    b0 = len(S.balls)
    for _ in range(int(rng.integers(3, 14))):      # loose balls and tape
        p = rng.uniform(5, 139, 2)
        if rng.random() < .25:
            S.ball((*p, 1.8), 1.8, nect[rng.choice(["red", "blue"])], rng=rng)
        else:
            S.ball((*p, 1.4), 1.4, pollen, rng=rng)
    for _ in range(int(rng.integers(2, 9))):
        q = rng.uniform(10, 134, 2)
        w = rng.uniform(0, math.pi)
        S.box((*q, .01), (math.cos(w), math.sin(w), 0), (-math.sin(w), math.cos(w), 0), (0, 0, 1), (rng.uniform(5, 24), .5, .02), srgb([[.9, .9, .9], [.4, .6, .9], [.85, .2, .2]][rng.integers(3)]))
    S.end_group(b0)
    # robot, crude
    b0 = len(S.balls)
    f = rng.uniform(0, 6.28)
    x, y, Z = np.array([math.cos(f), math.sin(f), 0]), np.array([-math.sin(f), math.cos(f), 0]), np.array([0, 0, 1.0])
    B = np.array([bot[0], bot[1], 0])
    S.box(B + Z * 4, x, y, Z, (8.5, 8.5, 1.5), alu * .5, spec=.1, tex=int(rng.integers(32)), mix=.6)
    for sx in (-6, 6):
        for sy in (-8, 8):
            S.caps(B + x * sx + y * (sy - .6) + Z * 2, B + x * sx + y * (sy + .6) + Z * 2, 1.9, (.03, .03, .03))
    for _ in range(14):
        S.box(B + x * rng.uniform(-7, 7) + y * rng.uniform(-7, 7) + Z * rng.uniform(4, 11), x, y, Z, rng.uniform(.4, 3.0, 3), rng.uniform(0, .6, 3) if rng.random() < .5 else alu * .8, tex=int(rng.integers(32)), mix=rng.uniform(0, .9))
    S.end_group(b0)
    # camera: laptop on a table or box beside the field
    A = rng.uniform(0, 2 * math.pi)
    D = rng.uniform(75, 190)
    pos = np.array([72 + D * math.cos(A), 72 + D * math.sin(A), rng.uniform(18, 62)])
    tgt = np.array([72, 72, 48]) + rng.normal(0, [14, 14, 9])
    fwd = unit(tgt - pos)
    roll = rng.normal(0, .03)
    right = unit(np.cross(fwd, [0, 0, 1]))
    down = np.cross(fwd, right)
    right, down = right * math.cos(roll) + down * math.sin(roll), down * math.cos(roll) - right * math.sin(roll)
    cam = dict(pos=pos, X=right, Y=down, Z=fwd, hfov=math.radians(rng.uniform(58, 88)), k1=rng.normal(0, .05), k2=rng.normal(0, .015),
               exposure=float(np.exp(rng.uniform(math.log(1 / 800), math.log(1 / 30)))), readout=rng.uniform(.008, .032))
    # distractors and foreground clutter
    for _ in range(int(rng.integers(2, 12))):
        b0 = len(S.balls)
        far = rng.random() < .75
        p = np.array([rng.uniform(-60, 204), rng.uniform(-60, 204), rng.uniform(0, 50)])
        if far and np.all(np.abs(p[:2] - 72) < 74):
            p[rng.integers(2)] = rng.choice([-1, 1]) * rng.uniform(76, 120) + 72
        size = 1.0
        if np.linalg.norm(p - cam["pos"]) < 60:
            size = .25
        R = np.linalg.qr(rng.normal(size=(3, 3)))[0]
        if rng.random() < .3:
            R = np.eye(3)
        col = srgb([.95, rng.uniform(.6, .9), .1]) if rng.random() < .25 else rng.uniform(0, .8, 3)
        if rng.random() < .6:
            S.box(p, R[0], R[1], R[2], rng.uniform(.5, 14, 3) * size, col, tex=int(rng.integers(32)), uv=rng.uniform(.02, .1), mix=rng.choice([0, 1, rng.uniform(.2, .9)]))
        else:
            S.caps(p, p + R[0] * rng.uniform(.5, 20), rng.uniform(.4, 5) * size, col)
        S.end_group(b0)
    # lights: shop strips or panels, each its own color
    for _ in range(int(rng.integers(1, 5))):
        w = rng.uniform(0, math.pi)
        lu, lv = rng.choice([24, 12, 48, 5]), rng.choice([1.5, 6, 12])
        tint = np.array([rng.uniform(.8, 1.3), 1, rng.uniform(.6, 1.25)])
        c = np.array([rng.uniform(-30, 174), rng.uniform(-30, 174), rng.uniform(100, 260)])
        r2 = ((c - [72, 72, 40]) ** 2).sum()
        e = tint * rng.uniform(.1, 1.6) * r2 * math.pi / (4 * lu * lv) * r2 / (c[2] - 40) ** 2   # set by the light it gives at the HIVE
        S.light(c, np.array([math.cos(w), math.sin(w), 0]) * lu, np.array([-math.sin(w), math.cos(w), 0]) * lv, e)
    return S, cam, kp, nfly


class Renderer:
    def __init__(self, w=1280, h=720, pool=3):
        self.ctx = moderngl.create_standalone_context(require=430)
        self.w, self.h = w, h
        src = lambda n: open(os.path.join(HERE, n)).read()
        self.tr, self.isp = self.ctx.compute_shader(src("trace.glsl")), self.ctx.compute_shader(src("isp.glsl"))
        self.col, self.info = self.ctx.texture((w, h), 4, dtype="f2"), self.ctx.texture((w, h), 4, dtype="f2")
        self.out, self.prev = self.ctx.texture((w, h), 4), self.ctx.texture((w, h), 4)
        self.buf = [self.ctx.buffer(reserve=1 << 18, dynamic=True) for _ in range(6)]
        self.tr["holes"].write(fib(26).tobytes())
        self.names = sorted(os.path.basename(f)[:-4] for f in glob.glob(HDRI + "/*.jpg") if "yaris" not in f)
        self.envs, self.pool = [], pool
        self.tex = self.ctx.texture_array((256, 256, 32), 3, dtype="f2")
        self.tex.build_mipmaps()

    def load_env(self, name, rng):
        jpg = cv2.imread(f"{HDRI}/{name}.jpg")[:, :, ::-1]
        hdr = cv2.imread(f"{HDRI}/{name}_1k.hdr", cv2.IMREAD_UNCHANGED)[:, :, ::-1]
        lum = np.minimum(hdr, 40.0).mean()
        bg = self.ctx.texture((jpg.shape[1], jpg.shape[0]), 3, jpg.tobytes(), internal_format=0x8C41)
        bg.build_mipmaps()
        ht = self.ctx.texture((hdr.shape[1], hdr.shape[0]), 3, (hdr / lum).astype("f2").tobytes(), dtype="f2")
        ht.build_mipmaps()
        ht.repeat_y = bg.repeat_y = False
        for i in range(8):
            y, x, s = rng.integers(900, 2700), rng.integers(0, 7000), rng.integers(256, 1000)
            c = cv2.resize(jpg[y:y + s, x:x + s], (256, 256), interpolation=cv2.INTER_AREA)
            self.tex.write(((c / 255.0) ** 2.2).astype("f2").tobytes(), viewport=(0, 0, int(rng.integers(32)), 256, 256, 1))
        if len(self.envs) >= self.pool:
            for t in self.envs.pop(0)[:2]:
                t.release()
        small = (cv2.resize(jpg, (64, 32), interpolation=cv2.INTER_AREA) / 255.0) ** 2.2
        self.envs.append((bg, ht, name, small.mean()))

    def set(self, k, v):
        if k in self.tr:
            self.tr[k].value = v if np.isscalar(v) else tuple(float(q) for q in v)

    def upload(self, S, cam, rng):
        bg, ht, self.env_name, bgm = self.envs[rng.integers(len(self.envs))]
        env_gain = float(np.exp(rng.normal(-.3, .5)))
        for L in S.lights:
            L[11] = env_gain * .8
        g = np.zeros((len(S.groups), 8), "f4")
        gi = g.view("i4")
        for i, (c, r, a, n, b, m) in enumerate(S.groups):
            g[i, :3], g[i, 3] = c, r
            gi[i, 4:] = a, n, b, m
        for b, d in zip(self.buf, (S.prims, S.balls, g, S.glass, S.lights)):
            b.write(np.asarray(d, "f4").tobytes())
        for i, b in enumerate(self.buf):
            b.bind_to_storage_buffer(i)
        fx = self.w / 2 / math.tan(cam["hfov"] / 2)
        cam["fx"] = fx
        for k, v in dict(nGroups=len(S.groups), nGlass=len(S.glass), nLights=len(S.lights), nBalls=len(S.balls), camPos=cam["pos"], camX=cam["X"], camY=cam["Y"], camZ=cam["Z"],
                         lens=(fx, fx, self.w / 2, self.h / 2), dist=(cam["k1"], cam["k2"]), aperture=(rng.choice([0., .03, .05]), rng.uniform(60, 200)), envYaw=float(rng.random()),
                         envGain=env_gain, bgGain=float(env_gain * .5 / max(bgm, .05)), envPitch=float(rng.normal(0, .04)), bgMode=0, psf=float(rng.uniform(.2, 1.3)), inner=float(rng.uniform(.35, .85)), field=70.58, grav=(0, 0, GRAV)).items():
            self.set(k, v)
        self.set("floorCol", (*(srgb([.55, .56, .57]) * rng.uniform(.6, 1.4)), 1))
        self.set("outCol", (*srgb(rng.uniform(.3, .8) * np.array([1, rng.uniform(.8, 1), rng.uniform(.6, 1)])), float(rng.choice([0, rng.uniform(78, 200)]))))
        self.tr["res"].value = self.isp["res"].value = (self.w, self.h)
        ht.use(0)
        bg.use(1)
        self.tex.use(2)
        self.tr["envHdr"].value, self.tr["envBg"].value, self.tr["tex"].value = 0, 1, 2

    def trace(self, nfly, cam, spp, seed, t0=0.0):
        self.buf[5].write(np.zeros(1024, "u4").tobytes())
        self.set("nFly", nfly)
        self.set("spp", spp)
        self.set("seed", seed)
        self.set("timing", (cam["exposure"], cam["readout"], t0))
        self.col.bind_to_image(0, read=False, write=True)
        self.info.bind_to_image(1, read=False, write=True)
        self.tr.run((self.w + 7) // 8, (self.h + 7) // 8)
        self.ctx.memory_barrier()

    def develop(self, cam_isp, seed, ghost=0.0):
        self.col.bind_to_image(0, read=True, write=False)
        self.out.bind_to_image(2, read=False, write=True)
        self.prev.bind_to_image(3, read=True, write=False)
        for k, v in dict(cam_isp, seed=seed, ghost=ghost).items():
            if k in self.isp:
                self.isp[k].value = v
        self.isp.run((self.w + 7) // 8, (self.h + 7) // 8)
        self.ctx.memory_barrier()
        a = np.frombuffer(self.out.read(), "u1").reshape(self.h, self.w, 4)[:, :, :3]
        self.out, self.prev = self.prev, self.out
        return a

    def seen(self, n):
        return np.frombuffer(self.buf[5].read(size=n * 8), "u4").reshape(-1, 2).astype(float)

    def mean_light(self):
        # metering on an 1/16 sample of the linear frame
        a = np.frombuffer(self.col.read(), "f2").reshape(self.h, self.w, 4)[::8, ::8, :3].astype("f4")
        return float(np.minimum(a, 4).mean())


def isp_params(rng, mean):
    n = float(np.exp(rng.uniform(math.log(.008), math.log(.09))))
    return dict(gain=float(rng.uniform(.18, .55) / max(mean, 1e-3)), shot=n, read=n * .25, gammaP=1 / float(rng.uniform(1.9, 2.4)), shoulder=float(rng.uniform(.2, .8)), sat=float(rng.uniform(.75, 1.35)),
                vign=float(rng.uniform(0, .35)), sharp=float(rng.uniform(0, 1.4)), nr=float(rng.uniform(0, 1)), wb=tuple(float(q) for q in np.exp(rng.normal(0, [.09, .02, .12]))))


def project(p, cam, w, h):
    p = np.atleast_2d(p) - cam["pos"]
    z = p @ cam["Z"]
    x, y = p @ cam["X"] / z, p @ cam["Y"] / z
    r2 = x * x + y * y
    k = 1 + cam["k1"] * r2 + cam["k2"] * r2 * r2
    return np.stack([x * k * cam["fx"] + w / 2, y * k * cam["fx"] + h / 2, z], 1)


def truth(S, cam, nfly, w, h, seen, t0=0.0, every=False):
    out = []
    for i in range(len(S.balls) if every else nfly):
        b = S.balls[i]
        p, v = np.array(b[:3]), np.array(b[4:7])
        at = lambda t: project(p + v * t + np.array([0, 0, .5 * GRAV * t * t * (i < nfly)]), cam, w, h)[0]
        def row(frac):      # time at which the row the ball sits on is exposed
            t = t0
            for _ in range(6):
                t = t0 + cam["readout"] * np.clip(at(t)[1] / h, 0, 1) + cam["exposure"] * frac
            return t, at(t)
        tm, c = row(.5)
        a, e = row(0)[1], row(1)[1]
        if c[2] < 5 or not (-20 < c[0] < w + 20 and -20 < c[1] < h + 20):
            continue
        out.append(dict(i=i, c=c[:2], a=a[:2], b=e[:2], r=b[3] / c[2] * cam["fx"], t=tm, z=c[2], vis=seen[i, 0] / max(seen[i, 1], 1), nectar=b[3] > 1.5))
    return out


def main(n=12, w=1280, h=720, spp=48, seed=5, out="."):
    R = Renderer(w, h)
    rng = np.random.default_rng(seed)
    os.makedirs(out, exist_ok=True)
    for k in range(n):
        R.load_env(R.names[rng.integers(len(R.names))], rng)
        S, cam, kp, nfly = make(rng)
        R.upload(S, cam, rng)
        R.trace(nfly, cam, spp, k, -1 / 30)
        ip = isp_params(rng, R.mean_light())
        R.develop(ip, 2 * k)
        R.trace(nfly, cam, spp, k + 1000)
        im = R.develop(ip, 2 * k + 1, rng.choice([0, 0, .15, .3])).copy()
        tr = truth(S, cam, nfly, w, h, R.seen(nfly))
        q = int(rng.integers(45, 96))
        im = cv2.imdecode(cv2.imencode(".jpg", im[:, :, ::-1], [cv2.IMWRITE_JPEG_QUALITY, q])[1], 1)
        cv2.imwrite(f"{out}/s{k:02d}.png", im)
        an = im.copy()
        for t in tr:
            c = (0, 255, 0) if t["vis"] > .3 else (0, 0, 255)
            cv2.circle(an, tuple(int(q) for q in t["c"]), int(t["r"]) + 3, c, 1, cv2.LINE_AA)
            cv2.line(an, tuple(int(q) for q in t["a"]), tuple(int(q) for q in t["b"]), (255, 0, 255), 1, cv2.LINE_AA)
        for c in kp.values():
            p = project(c, cam, w, h)
            if (p[:, 2] > 1).all():
                cv2.polylines(an, [p[:, :2].astype(int)], True, (0, 255, 255), 1, cv2.LINE_AA)
        cv2.imwrite(f"{out}/g{k:02d}.png", an)
        print(k, R.env_name, len(S.prims), "prims", len(S.balls), "balls", f"exp 1/{1 / cam['exposure']:.0f}", [(round(t["vis"], 2), round(t["r"], 1)) for t in tr], flush=True)


if __name__ == "__main__":
    import sys
    main(int(sys.argv[2]), seed=int(sys.argv[3]), out=sys.argv[1], spp=int(sys.argv[4]) if len(sys.argv) > 4 else 48)
