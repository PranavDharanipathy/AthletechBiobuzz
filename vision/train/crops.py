"""crops.py OUT N SEED [val] : triples of 320 px cut-outs for the ball net, FORMAT.md section 1. Several may run at once with their own seeds and --first."""
import argparse, json, os, time
from concurrent.futures import ThreadPoolExecutor
import cv2
import numpy as np
import isp_gpu as L, rooms, scenes
from render import Engine, View, project

SZ, ROWS, COLS = 320, 14, 5        # an atlas row is one triple: still, t-2, t-1, t, t+1
BALLS = "cx cy hx hy r vis fly kind plastic snr px py nx ny depth id vprev vnext clip r0 r1 r2".split()
META = "scene sort light lux exposure gap_prev gap_next x0 y0 f readout quality sampling noise wash sodium panorama nfly behind strength".split()
SORTS = ("flying", "resting", "look-alike", "anything")


def places(rng, S, cam, R, n):
    """n crop corners on the JPEG grid, with why"""
    out = []
    r_ok = lambda j: R[j, 5] > 5 and -20 < R[j, 0] < 1940 and -20 < R[j, 1] < 1100 and R[j, 4] < 70
    fly = [j for j in range(S.nfly) if r_ok(j) and S.kind[j] == 0]
    rest = [j for j in range(S.nfly, len(S.balls)) if r_ok(j) and S.kind[j] == 0]
    like = project(np.array([p for p, _ in S.alike]), cam) if S.alike else np.zeros((0, 3))
    like = [q for q in like if q[2] > 20 and 0 < q[0] < 1920 and 0 < q[1] < 1080]
    k = 0
    while len(out) < n and k < 4 * n:
        k += 1
        w = rng.random()
        if w < .58 and fly:
            c, sort = R[fly[k % len(fly)], :2], 0
        elif w < .74 and rest:
            c, sort = R[rest[rng.integers(len(rest))], :2], 1
        elif w < .90 and like:
            c, sort = like[rng.integers(len(like))][:2], 2
        else:
            c, sort = np.array([rng.uniform(100, 1820), rng.uniform(100, 980)]), 3
        o = np.round((c - SZ / 2 + rng.uniform(-118, 118, 2)) / 16).astype(int) * 16
        o = np.clip(o, 0, [1600, 752])
        if not any(abs(o - q).max() < 48 and sort == s for q, s in out):
            out.append((o, sort))
    return out


def snr(im, r, E, light, st, well_at):
    """ball against its ring in raw noise sigmas; share of its middle blown out"""
    cx, cy, hx, hy, rad = r[:5]
    R = max(rad, 1.2)
    x0, x1 = int(max(cx - abs(hx) - 2 * R - 2, 0)), int(min(cx + abs(hx) + 2 * R + 2, SZ))
    y0, y1 = int(max(cy - abs(hy) - 2 * R - 2, 0)), int(min(cy + abs(hy) + 2 * R + 2, SZ))
    if x1 - x0 < 2 or y1 - y0 < 2:
        return 0.0, 0.0
    y, x = np.mgrid[y0:y1, x0:x1] + .5
    dx, dy, hh = x - cx, y - cy, hx * hx + hy * hy
    t = np.clip((dx * hx + dy * hy) / hh, -1, 1) if hh > .01 else 0.0
    d = np.hypot(dx - t * hx, dy - t * hy) / R
    a, b = d < .7, (d > 1.35) & (d < 1.95)
    if a.sum() < 1 or b.sum() < 3:
        return 0.0, 0.0
    p = im[y0:y1, x0:x1]
    f = lambda m: np.maximum(st["X"] @ np.median(p[m], 0) + st["V"], 0) * E
    A, B = np.minimum(f(a), well_at), np.minimum(f(b), well_at)      # white on white: nobody sees it
    s = np.abs(A - B) / np.sqrt(B + st["cam"].read_e ** 2 + 1)
    full = (p[a] @ st["X"].T + st["V"]) * E > well_at
    return float(np.sqrt((s ** 2).sum())), float(full.all(1).mean())


class Shards:
    def __init__(s, out, tag, first, per=1000):
        s.out, s.tag, s.k, s.per = out, tag, first, per
        s.clear()

    def clear(s):
        s.jobs, s.balls, s.meta = [], [], []

    def add(s, jpgs, balls, meta):
        s.jobs.append(jpgs)
        s.balls.append(balls)
        s.meta.append(meta)
        if len(s.jobs) >= s.per:
            s.flush()

    def flush(s):
        if not s.jobs:
            return
        name = os.path.join(s.out, f"{s.tag}-{s.k:05d}")
        off, at = np.zeros((len(s.jobs), 3, 2), "i8"), 0
        with open(name + ".bin", "wb") as f:
            for i, js in enumerate(s.jobs):
                for j, b in enumerate(js):
                    b = b.result()
                    f.write(b)
                    off[i, j] = at, len(b)
                    at += len(b)
        np.savez(name + ".tmp.npz", off=off, ptr=np.concatenate([[0], np.cumsum([len(b) for b in s.balls])]).astype("i8"), balls=np.concatenate(s.balls).astype("f4"), meta=np.array(s.meta, "f4"))
        os.replace(name + ".tmp.npz", name + ".npz")
        s.k += 1
        s.clear()


def jpeg(a, q, sampling):
    o = [cv2.IMWRITE_JPEG_QUALITY, q, cv2.IMWRITE_JPEG_SAMPLING_FACTOR, cv2.IMWRITE_JPEG_SAMPLING_FACTOR_422 if sampling == 422 else cv2.IMWRITE_JPEG_SAMPLING_FACTOR_420]
    return cv2.imencode(".jpg", a[:, :, 2::-1], o)[1].tobytes()


def one_scene(E, rng, sid, shards, ex, kind=None, names=None, per=12):
    S, cam, look, lt = scenes.room(rng, kind)
    st = L.camera_settings(rng, lt)
    exp = lt["exposure"]
    gp = float(rng.choice([1, 2, 0, 3], p=[.84, .09, .05, .02]))
    gn = float(rng.choice([1, 2, 0, 3], p=[.84, .09, .05, .02]))
    dt = 1 / 30
    t = {-2: -(max(gp, 1) + 1) * dt, -1: -gp * dt, 0: 0.0, 1: gn * dt}
    Rm = scenes.ball_rows(S, cam, exp, 0.0)
    where = places(rng, S, cam, Rm, per)
    if not where:
        return 0
    Rp, Rn = scenes.ball_rows(S, cam, exp, t[-1]), scenes.ball_rows(S, cam, exp, t[1])
    E.scene(S, cam, look)
    moving = [g for g in S.groups if any(g[6])]
    views, trip = [], []
    for i, (o, sort) in enumerate(where):
        box = np.array([o[0] - 4, o[1] - 4, o[0] + SZ + 4, o[1] + SZ + 4])
        live = False
        for g in moving:
            for tt in (t[-1], t[1]):
                c = np.asarray(g[0]) + np.array(g[6][:3]) * tt
                q = project(c, cam)[0]
                rr = g[1] / max(q[2], 5) * cam["fx"] + 6
                live |= q[2] > -g[1] and box[0] - rr < q[0] < box[2] + rr and box[1] - rr < q[1] < box[3] + rr
        for c, rr in S.flicker:
            q = project(np.asarray(c), cam)[0]
            rr = rr / max(q[2], 5) * cam["fx"] + 6
            live |= q[2] > 5 and box[0] - rr < q[0] < box[2] + rr and box[1] - rr < q[1] < box[3] + rr
        vs = {}
        for c, k in enumerate(("still", -2, -1, 0, 1)):
            if k == -2 and st["cam"].temporal == 0:
                continue
            vs[k] = View(int(o[0]), int(o[1]), SZ, SZ, 0.0 if k == "still" else t[k], cam, exp, sid * 64 + i, sid * 320 + i * 5 + c, c * SZ, i * SZ)
            views.append(vs[k])
        trip.append((vs, live, sort))
    E.load(views)
    lx = lt["lux"] * exp * 128
    spp = 14 if lx > 150 else 12 if lx > 40 else 8
    for vs, live, _ in trip:
        if not live:
            E.trace(vs["still"], 1, spp)
    E.barrier()
    frames = [k for k in (-2, -1, 0, 1) if k in trip[0][0]]
    for vs, live, _ in trip:
        for k in frames:
            E.trace(vs[k], 0 if live else 2, max(spp * 2 // 3, 8) if live else 64, vs["still"])
    E.barrier()
    n = len(trip)
    mid = E.read(3 * SZ, 0, SZ, n * SZ, "col")[:, :, :3].astype("f4")
    mean = np.minimum(mid[::6, ::6], 4).mean((0, 1))
    up, noise = L.expose(lt, st, mean)
    rows = np.ones((len(views), SZ, 3), "f4")
    for v in views:
        rows[v.i] = L.rows(lt, cam["readout"], v.t0, v.y0, SZ)
    steps, last = [], None
    for k in frames:
        steps.append([(vs[k], vs[last] if last is not None else None) for vs, _, _ in trip])
        last = k
    E.develop(steps, up, rows)
    pic = E.read(2 * SZ, 0, 3 * SZ, n * SZ)
    seen = E.seen()
    c = st["cam"]
    st["X"] = np.diag(c.sensor_wb) @ L._ccm(c.crosstalk) @ st["M"]
    st["V"] = np.diag(c.sensor_wb) @ L._ccm(c.crosstalk) @ (st["M"] @ (st["veil"] * lt["white"]))
    full = np.minimum(1 / (up["gain"] * np.maximum(st["wb"], 1e-3)), c.full_well) * .97
    nb = len(S.balls)
    kinds = np.array(S.kind) if nb else np.zeros(0)
    for i, (vs, live, sort) in enumerate(trip):
        x0, y0 = vs[0].x0, vs[0].y0
        rowsb = []
        if nb:
            ext = np.abs(Rm[:, 2:4]) + Rm[:, 4:5]
            hit = (Rm[:, 5] > 3) & (Rm[:, 0] + ext[:, 0] > x0) & (Rm[:, 0] - ext[:, 0] < x0 + SZ) & (Rm[:, 1] + ext[:, 1] > y0) & (Rm[:, 1] - ext[:, 1] < y0 + SZ)
            for j in np.nonzero(hit)[0]:
                cnt = lambda k: seen[vs[k].i, j] if live or j < S.nfly else seen[vs["still"].i, j]
                share = lambda k: float(cnt(k)[0] / cnt(k)[1]) if cnt(k)[1] > 0 else -1.0
                a = cnt(0)
                if a[1] == 0:
                    continue
                r = Rm[j].copy()
                r[:2] -= x0, y0
                step = max(np.hypot(*(Rm[j, :2] - Rp[j, :2])) / max(gp, 1), np.hypot(*(Rm[j, :2] - Rn[j, :2])) / max(gn, 1))
                s, clip = snr(mid[i * SZ:(i + 1) * SZ], r, up["electrons"], lt, st, full)
                rowsb.append([*r[:5], a[0] / a[1], float(j < S.nfly or step > .15 * r[4]), kinds[j], a[2] / max(a[0], 1), s, Rp[j, 0] - x0, Rp[j, 1] - y0, Rn[j, 0] - x0, Rn[j, 1] - y0, r[5], j, share(-1), share(1), clip, 0, 0, 0])
        im = pic[i * SZ:(i + 1) * SZ]
        f = {k: ex.submit(jpeg, im[:, q * SZ:(q + 1) * SZ], st["q"], st["s"]) for q, k in enumerate((-1, 0, 1))}
        if gp == 0:
            f[-1] = f[0]
        if gn == 0:
            f[1] = f[0]
        shards.add([f[-1], f[0], f[1]], np.array(rowsb, "f4").reshape(-1, len(BALLS)),
                   [sid, sort, L.KINDS.index(lt["kind"]), lt["lux"], exp, gp, gn, x0, y0, cam["fx"], cam["readout"], st["q"], st["s"], noise, st["wash"], lt["narrow"], names.index(E.env_name) if names else 0, S.nfly,
                    np.linalg.norm(cam["pos"] - [72, 72, 48]), lt["strength"]])
    return n


def manifest(out):
    sh = []
    for f in sorted(os.listdir(out)):
        if f.endswith(".npz") and ".tmp" not in f:
            with np.load(os.path.join(out, f)) as z:
                sh.append(dict(name=f[:-4], triples=len(z["meta"]), balls=len(z["balls"]), bytes=os.path.getsize(os.path.join(out, f[:-4] + ".bin"))))
    d = dict(format=1, size=SZ, balls=BALLS, meta=META, light=L.KINDS, light_share=L.SHARE, sort=SORTS, panorama=sorted(rooms.rooms()), val_panoramas=sorted(rooms.VAL), shards=sh,
             triples={k: sum(s["triples"] for s in sh if s["name"].startswith(k)) for k in ("train", "val")})
    tmp = os.path.join(out, f"manifest.{os.getpid()}.tmp")
    json.dump(d, open(tmp, "w"), indent=1)
    os.replace(tmp, os.path.join(out, "manifest.json"))


def main():
    a = argparse.ArgumentParser()
    a.add_argument("out")
    a.add_argument("n", type=int)
    a.add_argument("seed", type=int)
    a.add_argument("--val", action="store_true")
    a.add_argument("--first", type=int, default=0)
    a.add_argument("--kind", help="one light, or several with commas: each scene draws one")
    a = a.parse_args()
    os.makedirs(a.out, exist_ok=True)
    cv2.setNumThreads(1)
    E, rng = Engine(COLS * SZ, ROWS * SZ), np.random.default_rng(a.seed)
    scenes.shapes(E)
    names = sorted(rooms.rooms())
    P = rooms.Pool(E, rng, [n for n in names if (n in rooms.VAL) == a.val], 1)
    sh, ex = Shards(a.out, "val" if a.val else "train", a.first), ThreadPoolExecutor(3)
    done, sid, t0, last = 0, a.seed * 100000, time.time(), 0
    while done < a.n and not os.path.exists(os.path.join(a.out, "stop")):
        if sid % 12 == 11:
            P.swap()
        try:
            done += one_scene(E, np.random.default_rng([a.seed, sid]), sid % (1 << 24), sh, ex, a.kind and str(rng.choice(a.kind.split(","))), names)
        except Exception as e:
            print("scene", sid, "failed:", repr(e), flush=True)
            if E.ctx.error != "GL_NO_ERROR":
                raise
        sid += 1
        if time.time() - last > 60:
            last = time.time()
            print(f"{done} triples, {done / (last - t0 + 1e-6) * 60:.0f}/min, shard {sh.k}", flush=True)
            manifest(a.out)
    sh.flush()
    manifest(a.out)
    print(f"done {done} in {time.time() - t0:.0f} s = {done / (time.time() - t0) * 60:.0f}/min on {E.name}", flush=True)


if __name__ == "__main__":
    main()
