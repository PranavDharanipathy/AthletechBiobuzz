"""Put vision/train on sys.path, then import player. The rehearsal's camera: a room with a HIVE, a lens and lamps that stay the same for a session, and bursts filmed in it.

    P = Player(pose, tilt={'red': 30, 'blue': 30}, light='garage', seed=1, people=3, walkers=1, build=.15, f_err=.03, k1_err=.02, readout=.028, jitter=.002, robot=(64, 125, -1.6))
    import balls; out = balls.burst([...], tilt, ('red', 'scoring'), rng)            # or paths of your own
    frames, truth = P.burst(out['balls'], out['tilt'], t0=100.0, seconds=2.5)

pose: shotcam.types.Pose = where the program BELIEVES the lens is and what it is; the picture is made with f * (1 + f_err), k1 + k1_err and `readout`.
light: a kind of isp_gpu.KINDS; the GLARE kinds come in strength 1-3 and are made for the CELL whose first sheet is `cell` (0 red scoring, 7 red audience, 14, 21 blue). kelvin, balance (1 = white balance right,
0 = left at daylight) for 'warm'. The same seed gives the same room, balls and webcam in every light.
balls: dicts with t (s), p (N x 3, in), kind 'pollen' | 'red' | 'blue'. A ball is there from its first to its last t. At most 24 at once.
tilt: {'red': deg or (times, degs), 'blue': ...}. All times are the laptop clock.
frames: shotcam.types.Frame, t = middle of the first row's exposure + jitter. truth: dict, see burst()."""
import math, os, sys
from concurrent.futures import ThreadPoolExecutor
import cv2
import numpy as np
sys.path[:0] = [os.path.dirname(os.path.abspath(__file__)), os.path.join(os.path.dirname(os.path.abspath(__file__)), "..")]
import isp_gpu as L, rooms, scenes
from render import Engine, View, project, spin
from scenes import Hive, Scene

from shotcam.types import Frame  # noqa: E402

W, H, TW, TH = 1920, 1080, 160, 120
KIND = {"pollen": 0, "red": 1, "blue": 2}


def engine():
    E = Engine(W, 3 * H)
    scenes.shapes(E)
    return E


def piece(t, p, a, b):
    """a path between a and b as place, speed, acceleration at a, and a kink (time after a, speed after it)"""
    if a < t[0] or b > t[-1]:
        return None
    s = np.arange(a - .001, b + .0021, .001)
    q = np.stack([np.interp(s, t, p[:, k]) for k in range(3)], 1)
    n = max(3, int(round(np.median(np.diff(t)) * 1000)) + 1)
    s2 = s[::n] if len(s) > 3 * n else s
    q2 = np.stack([np.interp(s2, t, p[:, k]) for k in range(3)], 1)
    v = np.diff(q2, axis=0) / np.diff(s2)[:, None]
    jump = np.linalg.norm(np.diff(v, axis=0), axis=1) if len(v) > 1 else np.zeros(1)
    k = int(jump.argmax())
    if jump[k] < 40:
        c = np.polyfit(s - a, q, 2)
        return c[2], c[1], 2 * c[0], 1e6, np.zeros(3)
    lo, hi = s2[k], s2[k + 2]
    fine = np.nonzero((t >= lo - .003) & (t <= hi + .003))[0]
    if len(fine) > 3:
        w = np.diff(p[fine], axis=0) / np.diff(t[fine])[:, None]
        tk = t[fine][int(np.linalg.norm(np.diff(w, axis=0), axis=1).argmax()) + 1]
    else:
        tk = s2[k + 1]
    pk = np.array([np.interp(tk, t, p[:, i]) for i in range(3)])
    v1 = (pk - q[0]) / (tk - s[0]) if tk - s[0] > .002 else v[min(k + 1, len(v) - 1)]
    v2 = (q[-1] - pk) / (s[-1] - tk) if s[-1] - tk > .002 else v1
    return pk + v1 * (a - tk), v1, np.zeros(3), tk - a, v2


class Player:
    def __init__(s, pose, tilt=None, light=None, lux=None, exposure=1 / 128, seed=0, people=2, walkers=0, build=0.0, f_err=0.0, k1_err=0.0, readout=.020, fps=30.0, jitter=.0005, drop=0.0, copy=0.0,
                 late=.04, strength=None, kelvin=None, balance=None, cell=0, robot=(72, 125, -math.pi / 2), quality=None, room=None, spp=20, engine_=None, floor_balls=8, decoys=6, shake=0.0):
        s.rng = np.random.default_rng([seed, 77])
        s.E = engine_ or engine()
        s.seed, s.build_sd, s.people, s.walkers, s.robot, s.spp, s.floor_balls, s.decoys = seed, build, people, walkers, robot, spp, floor_balls, decoys
        s.fps, s.jitter, s.drop, s.copy, s.late, s.shake = fps, jitter, drop, copy, late, shake
        c = pose.cal
        R, C = np.asarray(pose.R, float), pose.camera
        s.cam = dict(pos=C, X=R[0], Y=R[1], Z=R[2], fx=c.f * (1 + f_err), cx=W / 2, cy=H / 2, k1=c.k1 + k1_err, k2=0.0, readout=readout, aperture=(.03, float(np.linalg.norm(C - [72, 72, 48]))))
        s.exposure = exposure
        s.base_key = None
        s.tilt0 = {k: float(v) for k, v in (tilt or pose.tilt).items()}
        b = np.random.default_rng([seed, 1])
        s.build = {k: scenes.crooked(b, build) for k in ("red", "blue")}
        all_ = rooms.rooms()
        s.room = room or sorted(all_)[s.rng.integers(len(all_))]
        if getattr(s.E, "stands", None) != (seed, s.room):       # the same room again in another light needs no reading
            for e in s.E.envs:
                e[0].release(), e[1].release()
            s.E.envs = []
            name, bg, hdr = rooms.read(s.room, all_[s.room])
            s.E.add_env(bg, hdr, name, 1)
            rooms.prints(s.E, np.random.default_rng([seed, 9]), bg)
            s.E.stands = (seed, s.room)
            del bg, hdr
        S = s._scene(0.0, s.tilt0, {}, [])
        lr = np.random.default_rng([seed, 2])
        s.look, s.light = L.light(lr, S, s.cam, light, lux, exposure, strength, kelvin, cell)
        s.lamps, s.passer, s.base_key = S.lights, s.light.get("passer"), None
        s.walkers += s.passer is not None
        s.set = L.camera_settings(np.random.default_rng([seed, 8]), s.light, None, quality, balance)      # the same webcam in every light
        s.up = None
        s.still, s.still_key = None, None
        s.n, s.last = 0, None
        s.ex = ThreadPoolExecutor(3)

    def _scene(s, t, tilt, rate, fly):
        """the room at laptop time t: its flying balls first, then what only changes when a HIVE or a person moves"""
        key = None if s.walkers or any(rate.values()) or not hasattr(s, "lamps") else (tilt["red"], tilt["blue"])
        if key is None or key != s.base_key:
            s.base, s.base_key = s._room(t, tilt, rate), key
        A = s.base
        S, r = Scene(), np.random.default_rng([s.seed, 3])
        C = scenes.colours(r)
        for k, (p, v, a, tk, v2) in fly:
            S.ball(p, C[("pollen", "red", "blue")[k]] * r.uniform(.97, 1.03), np.random.default_rng([s.seed, len(S.balls), 4]), k, v=v, acc=a, kink=tk, v2=v2, spin=(30, 25, 5) if np.linalg.norm(v) > 60 else (0, 0, 0))
        S.nfly = len(S.balls)
        if S.nfly:
            S.end(True)
        n, g = S.nfly, len(S.groups)
        s.hive_groups, s.walk = s.base_hives + g, [i + g for i in s.base_walk]
        S.prims, S.glass, S.lights, S.panes, S.hives = A.prims, A.glass, A.lights, A.panes, A.hives
        S.balls, S.kind, S.ball_move = S.balls + A.balls, S.kind + A.kind, S.ball_move + A.ball_move
        S.groups = S.groups + [(c, rad, p, m, b + n, k, mv) for c, rad, p, m, b, k, mv in A.groups]
        return S

    def _room(s, t, tilt, rate):
        S = Scene()
        C = scenes.colours(np.random.default_rng([s.seed, 3]))
        r = np.random.default_rng([s.seed, 5])
        plastic = (float(np.exp(r.uniform(math.log(.01), math.log(.12)))), r.uniform(.015, .1))
        for k in ("red", "blue"):
            h = Hive(k, math.radians(tilt[k]), math.radians(rate.get(k, 0.0)), s.build[k])
            scenes.add_hive(S, r, h, C, {}, plastic, {e: int(r.choice(scenes.STICKERS)) for e in ("scoring", "audience")})
        s.base_hives = len(S.groups)
        scenes.add_frame(S, r, C, r.random() < .8)
        scenes.add_flowers(S, r, C, 4)
        w = str(r.choice(["black", "wood", "film", "none"]))
        if w != "none":
            scenes.add_walls(S, r, C, w, plastic[0])
        scenes.add_floor_things(S, r, C, s.floor_balls)
        scenes.add_robot(S, r, C, s.robot[:2], s.robot[2], False)
        to_cam = math.atan2(s.cam["pos"][1] - 72, s.cam["pos"][0] - 72)
        s.base_walk = []
        for i in range(s.people + s.walkers):
            r = np.random.default_rng([s.seed, 6, i])
            pas = getattr(s, "passer", None) if i == s.people + s.walkers - 1 else None
            q = to_cam + math.pi + r.normal(0, .7) if r.random() < .7 else r.uniform(0, 6.28)
            at = np.array([72 + r.uniform(82, 140) * math.cos(q), 72 + r.uniform(82, 140) * math.sin(q)])
            mv, face = None, q + math.pi + r.normal(0, .6)
            if i >= s.people:           # walks to and fro across the view
                d = np.array([-math.sin(q), math.cos(q)]) * r.uniform(18, 48)
                T, ph = r.uniform(2, 5), r.uniform(0, 1)
                x = (t / T + ph) % 2
                fw = x < 1
                at = at + d * T * ((x if fw else 2 - x) - .5)
                mv = (*(d if fw else -d), 0.0, 0.0)
                face = math.atan2(d[1], d[0]) + (0 if fw else math.pi)
            if pas:
                at, d, sp = pas
                x = (t / 1.6 + .5) % 2          # past the lamp every 1.6 s
                fw = x < 1
                at, mv = at + d * sp * 1.6 * ((x if fw else 2 - x) - .5), (*(d * sp if fw else -d * sp), 0.0, 0.0)
                face = math.atan2(d[1], d[0]) + (0 if fw else math.pi)
            if np.linalg.norm(at - s.cam["pos"][:2]) < 45 and not pas:
                continue
            g = len(S.groups)
            scenes.add_person(S, r, C, at, face, r.random() < .25, 0.0, None, mv)
            if mv:
                s.base_walk.append(g)
        scenes.add_junk(S, np.random.default_rng([s.seed, 7]), C, s.cam, s.decoys)
        if hasattr(s, "lamps"):
            S.lights = s.lamps
        return S

    def move(s, pose=None, turn=(0, 0, 0), shift=(0, 0, 0)):
        """the laptop is somewhere else from now on: a new pose, or bumped by turn (deg: yaw, pitch, roll) and shift (in)"""
        c = s.cam
        if pose is not None:
            R = np.asarray(pose.R, float)
            c.update(pos=pose.camera, X=R[0], Y=R[1], Z=R[2])
        a = np.radians(turn)
        w = c["Y"] * a[0] + c["X"] * a[1] + c["Z"] * a[2]
        X, Y, Z = np.stack([c["X"], c["Y"], c["Z"]]) if not np.linalg.norm(w) else spin(np.stack([c["X"], c["Y"], c["Z"]]), w, 1.0)
        c.update(X=X, Y=Y, Z=Z, pos=c["pos"] + np.asarray(shift, float))
        s.still = None

    def _tiles(s, S, moved):
        """tiles of the picture where the room itself changes"""
        live = np.zeros((H // TH, W // TW), bool)
        for g in moved:
            c, r, *_ = S.groups[g]
            q = project(np.array(c), s.cam)[0]
            if q[2] < 5:
                live[:] = True
                continue
            e = r / max(q[2] - r * .7, 5) * s.cam["fx"] + 6
            a, b = int((q[0] - e) // TW), int((q[0] + e) // TW) + 1
            c_, d = int((q[1] - e) // TH), int((q[1] + e) // TH) + 1
            live[max(c_, 0):max(d, 0), max(a, 0):max(b, 0)] = True
        return live

    def _film(s, t_open, tilt, rate, fly, dim, noise):
        E, cam = s.E, s.cam
        S = s._scene(t_open, tilt, rate, fly)
        key = tuple(round(tilt[k], 3) for k in ("red", "blue"))
        first = s.still is None
        hives = [i for i in range(len(S.groups)) if (1 if S.nfly else 0) <= i < s.hive_groups]
        moving = any(abs(v) > .5 for v in rate.values())
        if first or (key != s.still_key and not moving):
            E.scene(S, cam, s.look)
            v = View(0, 0, W, H, 0.0, cam, s.exposure, s.seed, 0, 0, 0)
            E.load([v])
            E.trace(v, 1, s.spp)
            E.barrier()
            s.still, s.still_key, s.still_live = v, key, s._tiles(S, s.walk)
            if first:
                lin = E.read(0, 0, W, H, "col")[::6, ::6, :3].astype("f4")
                x = np.minimum(lin, 4)
                h, w = x.shape[:2]
                s.up, s.noise = L.expose(s.light, s.set, x[h // 6:-h // 6, w // 6:-w // 6].mean((0, 1)))
        live = s._tiles(S, s.walk + (hives if key != s.still_key or moving or s.passer else [])) | s.still_live
        cur = View(0, 0, W, H, 0.0, cam, s.exposure, s.seed, noise, 0, H * (1 + s.n % 2))
        prev = View(0, 0, W, H, 0.0, cam, s.exposure, s.seed, noise, 0, H * (1 + (s.n + 1) % 2))
        part = [View(x * TW, y * TH, TW, TH, 0.0, cam, s.exposure, s.seed, noise, x * TW, cur.oy + y * TH) for y, x in zip(*np.nonzero(live))]
        E.scene(S, cam, s.look)
        E.load([cur, prev, s.still, *part])
        E.trace(cur, 2, 64, s.still)
        E.barrier()
        for v in part:
            E.trace(v, 0, s.spp)
        E.barrier()
        up = dict(s.up, electrons=s.up["electrons"] * dim)
        E.develop([[(cur, prev if s.last == s.n - 1 else None)]], up, np.repeat(L.rows(s.light, cam["readout"], t_open, 0, H)[None], 2, 0))
        im = E.read(0, cur.oy, W, H)
        s.last = s.n
        s.n += 1
        seen = E.seen()
        vis = seen[0] + seen[3:].sum(0) if len(part) else seen[0]
        return S, im, vis

    def burst(s, paths, tilt=None, t0=0.0, seconds=2.0, dim=1.0, first_n=0):
        """truth: cam (true lens), fps, exposure, noise, frames = one dict a returned frame: n, t (true time of Frame.t), tilt {}, balls = rows [path index, x, y, hx, hy, r, visible share, depth]
        (px at mid exposure of its own row), corners44 px; missed = numbers of frames that never came"""
        tilt = tilt or s.tilt0
        at = lambda k, t: float(np.interp(t, *tilt[k])) if isinstance(tilt[k], (tuple, list)) else float(tilt[k])
        paths = [(KIND[b.get("kind", "pollen")], np.asarray(b["t"], float), np.asarray(b["p"], float)) for b in paths]
        out, info, missed, last = [], [], [], None
        for i in range(int(seconds * s.fps)):
            n = first_n + i
            t = t0 + i / s.fps
            if s.rng.random() < s.drop:
                missed.append(n)
                continue
            stamp = t + s.exposure / 2 + s.rng.normal(0, s.jitter)
            if last is not None and s.rng.random() < s.copy:
                out.append((n, stamp, stamp + s.late, last))
                info.append(dict(info[-1], n=n, copy=True))
                continue
            end = t + s.cam["readout"] + s.exposure
            tl = {k: at(k, t) for k in ("red", "blue")}
            rate = {k: (at(k, end) - tl[k]) / (end - t) for k in tl}
            fly, who = [], []
            for j, (k, tt, pp) in enumerate(paths):
                q = piece(tt, pp, t, end)
                if q is not None and len(fly) < 24:
                    fly.append((k, q))
                    who.append(j)
            S, im, vis = s._film(t, tl, rate, fly, dim, n + 1)
            R = scenes.ball_rows(S, s.cam, s.exposure, 0.0, S.nfly)
            rows = [[who[j], *R[j, :5], float(vis[j, 0] / max(vis[j, 1], 1)), R[j, 5]] for j in range(S.nfly) if R[j, 5] > 3 and vis[j, 1] > 0]
            job = s.ex.submit(jpeg, im, s.set["q"], s.set["s"])
            out.append((n, stamp, stamp + s.late + abs(s.rng.normal(0, .004)), job))
            info.append(dict(n=n, t=t + s.exposure / 2, tilt=tl, balls=rows, corners=scenes.points44(S, s.cam)[:, :2], copy=False))
            last = job
        frames = [Frame(n, a, b, "device", j.result(), info[i]["copy"]) for i, (n, a, b, j) in enumerate(out)]
        c = s.cam
        return frames, dict(cam=dict(R=np.stack([c["X"], c["Y"], c["Z"]]), C=c["pos"], f=c["fx"], k1=c["k1"], row_s=c["readout"]), fps=s.fps, exposure=s.exposure, noise=s.noise, light=s.light["kind"], strength=s.light["strength"], lux=s.light["lux"],
                            room=s.room, frames=info, missed=missed)


def jpeg(im, q, sampling):
    o = [cv2.IMWRITE_JPEG_QUALITY, q, cv2.IMWRITE_JPEG_SAMPLING_FACTOR, cv2.IMWRITE_JPEG_SAMPLING_FACTOR_422 if sampling == 422 else cv2.IMWRITE_JPEG_SAMPLING_FACTOR_420]
    return cv2.imencode(".jpg", im[:, :, 2::-1], o)[1].tobytes()


# ---------------------------------------------------------------- bursts on disk, to judge the program under warm light and glare. Seeds from 700000 on: never for training or tuning

GLARES = [(k, n) for n in (2, 3, 1) for k in L.KINDS[10:18]] * 2 + [(k, n) for k in ("mirror", "backlight", "flare", "clip") for n in (1, 2, 3)] + [("crinkle", n) for n in (2, 3, 1)] * 4


def right_speed(bot, aim, op):
    """in/s that goes through the aim point"""
    import balls
    lo, hi = 170.0, 330.0
    for _ in range(14):
        v = (lo + hi) / 2
        q = balls.shot(bot, aim[:2], v)
        p, w = np.array(q["p"]), np.array(q["v"])
        while (p - op.bottom) @ op.N < 0 and p[2] > 0:
            n = np.linalg.norm(w)
            f = np.array([-w[1], w[0], 0]) / math.hypot(w[0], w[1])
            w = w + (balls.G - balls.K * .45 * n * w + balls.K * .17 * n * np.cross(w, f)) * .004
            p = p + w * .004
        lo, hi = (v, hi) if (p - op.bottom) @ op.H < 7.6 else (lo, v)
    return v


def test_burst(E, out, what, i):
    """burst i of 'warm' (0-39) or 'glare' (0-59, 60-71 creased sheets) and its twin in ordinary light"""
    import json, struct
    import balls
    from shotcam import geom
    from shotcam.types import Cal, Pose
    seed = (700000 if what == "warm" else 710000) + i
    r = np.random.default_rng([seed, 50])
    R, t = geom.look_at(np.array([-50, 100, 45.0]) + r.uniform(-1, 1, 3) * [15, 15, 9], np.array([66, 94, 46.0]) + r.normal(0, 3, 3), r.normal(0, 1.5))
    tilt = dict(red=30 + float(r.normal(0, .5)), blue=float(r.choice([-30, 30]) + r.normal(0, .5)))
    pose = Pose(R, t, Cal(f=960 / math.tan(math.radians(r.uniform(62, 88)) / 2), k1=float(r.uniform(-.04, .04)), row_s=float(r.uniform(.010, .030))), tilt, {}, ok=True)
    op = geom.opening("red", "scoring", tilt["red"])
    aim, a, d = geom.aim_point(op), math.radians(r.normal(0, 7)), r.uniform(36, 70)
    bot = np.array([aim[0] + math.sin(a) * d, aim[1] + math.cos(a) * d])
    v, at, shots = right_speed(bot, aim, op), 10.0, []
    for _ in range(4):
        off = r.normal(0, .015) if r.random() < .65 else r.choice([-1, 1]) * r.uniform(.05, .11)
        shots.append(balls.shot(bot, aim[:2], v * (1 + off), hood=59 + r.normal(0, .8), side=r.normal(0, .8), t0=at, cd=.45 + r.normal(0, .03), lift=.17 + r.normal(0, .04)))
        at += float(np.clip(r.normal(.31, .07), .16, .55))
    inside = int(r.integers(0, 4))
    o = balls.burst(shots, tilt, ("red", "scoring"), r, inside, ["bounce" if r.random() < .1 else None for _ in shots])
    kind, strength = ("warm", None) if what == "warm" else GLARES[i]
    kelvin, balance, lux = (float(r.uniform(2500, 3200)), float((1, 0, .5, 1)[i % 4]), float((30, 80, 250, 700)[i // 4 % 4] * r.uniform(.8, 1.25))) if what == "warm" else (None, None, None)
    name = f"warm-{i:02d}" if what == "warm" else f"glare-{kind}-{strength}-{i:02d}"
    people = int(r.integers(0, 4))
    for tail in ("", "-plain"):
        folder = os.path.join(out, name + tail)
        if os.path.exists(folder + "/truth.json"):
            continue
        os.makedirs(folder, exist_ok=True)
        lit = dict(light="plain", lux=500.0) if tail else dict(light=kind, lux=lux, strength=strength, kelvin=kelvin, balance=balance)
        P = Player(pose, tilt=tilt, seed=seed, people=people, build=.08, readout=pose.cal.row_s, jitter=.001, robot=(*bot, math.atan2(aim[1] - bot[1], aim[0] - bot[0])), engine_=E, spp=14, **lit)
        t0 = shots[0]["t0"] - 1.5
        fr, tr = P.burst(o["balls"], tilt, t0, shots[-1]["t0"] + 1.2 - t0)
        with open(folder + "/frames.bin", "wb") as f:
            for q in fr:
                f.write(struct.pack("<ddI", q.t, q.t_arrive, len(q.jpeg)) + q.jpeg)
        ribs = np.concatenate([scenes.rib_corners(Hive(k, math.radians(tilt[k]), 0.0, P.build[k])) for k in ("red", "blue")])
        n = len(o["balls"]) - 4
        full = dict(name=name + tail, seed=seed, cam=dict(tr["cam"], k2=0.0, cx=W / 2, cy=H / 2), exposure=tr["exposure"], noise=tr["noise"], room=tr["room"], people=people,
                    light=dict(kind="plain" if tail else kind, strength=strength or 0, lux=tr["lux"], kelvin=kelvin, balance=balance, measured=measure(fr, tr, op)), tilt=tilt, ribs=ribs, inside=inside,
                    launch=dict(turret=[*bot, 11.6], aim_deg=math.degrees(math.atan2(aim[1] - bot[1], aim[0] - bot[0])), dist=d, target=1460.0, v_guess=v * (1 + r.normal(0, .04)) if not tail else v, open_s=[shots[0]["t0"] - .06, shots[-1]["t0"] + .05]),
                    balls=[dict(t0=q["t0"], p=q["p"], v=q["v"], speed=float(np.linalg.norm(q["v"])), elev=math.degrees(math.asin(q["v"][2] / np.linalg.norm(q["v"]))), **{k: b[k] for k in ("u", "h", "t_cross", "clear", "outcome")}) for q, b in zip(shots, o["balls"][n:])],
                    frames=[dict(n=f["n"], t=f["t"], balls=[[b[0] - n, *b[1:]] for b in f["balls"]]) for f in tr["frames"]])
        json.dump(full, open(folder + "/truth.tmp", "w"), default=lambda x: x.tolist() if hasattr(x, "tolist") else float(x))
        os.replace(folder + "/truth.tmp", folder + "/truth.json")
    return name


def measure(fr, tr, op):
    """how bad it really came out, from the first picture: share of the up CELL's outline that is blown out, contrast there (sd of luma)"""
    im = cv2.imdecode(np.frombuffer(fr[0].jpeg, "u1"), 1)
    c = np.array(tr["frames"][0]["corners"][:10], "f4")
    m = np.zeros(im.shape[:2], "u1")
    cv2.fillConvexPoly(m, cv2.convexHull(c).astype("i4"), 1)
    px = im[m > 0]
    return dict(blown=float((px.min(1) > 250).mean()), contrast=float(px.mean(1).std())) if len(px) else {}


if __name__ == "__main__":
    """player.py OUT.jpg [SEED] [light]: one burst with a tip, a sheet of frames with the truth drawn in
    player.py set OUT warm|glare FIRST LAST: test bursts on disk"""
    import time
    if sys.argv[1] == "set":
        E, out, what = engine(), sys.argv[2], sys.argv[3]
        for i in range(int(sys.argv[4]), int(sys.argv[5])):
            t1 = time.time()
            print(test_burst(E, out, what, i), f"{time.time() - t1:.0f} s", flush=True)
        sys.exit()
    import balls
    from shotcam import geom
    from shotcam.types import Cal, Pose
    out, seed = sys.argv[1], int(sys.argv[2]) if len(sys.argv) > 2 else 1
    R, t = geom.look_at((-50, 100, 45), (72, 74, 46))
    pose = Pose(R, t, Cal(f=1274), dict(red=30, blue=30), {})
    rng = np.random.default_rng(seed)
    bot = np.array([64, 130.0])
    shots = [balls.shot(bot, geom.aim_point(geom.opening("red", "scoring", 30))[:2], 234 * rng.normal(1, .02), side=rng.normal(0, 1), t0=10 + .3 * i, spin=100) for i in range(4)]
    b = balls.burst(shots, pose.tilt, ("red", "scoring"), rng, inside=5)
    t1 = time.time()
    P = Player(pose, light=sys.argv[3] if len(sys.argv) > 3 else "garage", seed=seed, people=3, walkers=1, build=.15, robot=(*bot, -1.6), drop=.03, copy=.03)
    print(P.E.name, P.room, f"ready {time.time() - t1:.1f} s; outcomes", [x["outcome"] for x in b["balls"]], "tipped", b["tipped"])
    t1 = time.time()
    fr, tr = P.burst(b["balls"], b["tilt"], 9.9, 2.6)
    print(f"{len(fr)} frames in {time.time() - t1:.1f} s, {np.mean([len(f.jpeg) for f in fr]) / 1e3:.0f} kB each, noise {tr['noise']:.1f}, missed {tr['missed']}")
    tiles = []
    for i in range(0, len(fr), max(len(fr) // 12, 1)):
        im = cv2.imdecode(np.frombuffer(fr[i].jpeg, "u1"), 1)
        for r in tr["frames"][i]["balls"]:
            if r[6] > .2:
                cv2.circle(im, (int(r[1]), int(r[2])), int(r[5]) + 3, (0, 255, 0), 1, cv2.LINE_AA)
        for p in tr["frames"][i]["corners"]:
            cv2.circle(im, (int(p[0]), int(p[1])), 2, (0, 255, 255), -1)
        tiles.append(im[200:920, 560:1680])
    tiles = tiles[:12]
    cv2.imwrite(out, np.vstack([np.hstack(tiles[i:i + 3]) for i in range(0, len(tiles) // 3 * 3, 3)]))
