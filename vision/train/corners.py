"""corners.py OUT N SEED [--val]: whole webcam views for the corners net, FORMAT.md section 2."""
import argparse, json, math, os, time
from concurrent.futures import ThreadPoolExecutor
import cv2
import numpy as np
import isp_gpu as L, rooms, scenes
from crops import BALLS
from player import jpeg
from render import Engine, View

W, H = 1920, 1080
CAM = "r00 r01 r02 r10 r11 r12 r20 r21 r22 x y z f k1 k2 cx cy readout exposure tilt_red tilt_blue light lux seed".split()


def lens(rng):
    """anywhere a laptop may stand, the HIVE in the picture"""
    while True:
        A, D, z = rng.uniform(0, 2 * math.pi), float(np.clip(np.exp(rng.normal(math.log(135), .38)), 60, 300)), float(np.clip(rng.normal(42, 16), 10, 95))
        fov = math.radians(rng.uniform(56, 88))
        half = math.atan2(24, D)
        if half > fov / 2 * 1.3:
            continue
        cut = .55 if rng.random() < .2 else 1.1         # one in five: the HIVE is cut off by the edge
        room = max(fov / 2 - half * cut, .02)
        yaw, pitch = rng.uniform(-1, 1) * room, rng.uniform(-1, 1) * max(math.atan(math.tan(fov / 2) * 9 / 16) - math.atan2(21, D) * cut, .02)
        pos = np.array([72 + D * math.cos(A), 72 + D * math.sin(A), z])
        f = scenes.unit(np.array([72, 72, 47]) - pos)
        az, el = math.atan2(f[1], f[0]) + yaw, math.asin(f[2]) + pitch
        tgt = pos + 100 * np.array([math.cos(el) * math.cos(az), math.cos(el) * math.sin(az), math.sin(el)])
        return scenes.aim_camera(pos, tgt, rng.normal(0, .05), dict(fx=960 / math.tan(fov / 2), cx=960 + rng.normal(0, 8), cy=540 + rng.normal(0, 8), k1=float(np.clip(rng.normal(0, .04), -.1, .1)), k2=rng.normal(0, .01),
                                 readout=rng.uniform(.008, .032), aperture=(float(rng.choice([0, .03])), D)))


def shrink(jpg):
    im = cv2.resize(cv2.imdecode(np.frombuffer(jpg, "u1"), 1), (960, 540), interpolation=cv2.INTER_AREA)
    return cv2.copyMakeBorder(im, 0, 4, 0, 0, cv2.BORDER_REPLICATE)


def finish(im, mask, q, s):
    if im.shape[1] == W:
        small = shrink(jpeg(im, q, s))
    else:                       # drawn at half size: its JPEG marks are what is left of the big picture's
        small = cv2.copyMakeBorder(cv2.imdecode(np.frombuffer(jpeg(im, min(q + 12, 96), s), "u1"), 1), 0, 4, 0, 0, cv2.BORDER_REPLICATE)
    small = cv2.imencode(".jpg", small, [cv2.IMWRITE_JPEG_QUALITY, 95])[1].tobytes()
    m = np.zeros((272, 480, 3), "u1")
    r = cv2.resize(mask[:, :, :2].astype("f4"), (480, 270), interpolation=cv2.INTER_AREA)
    m[:270, :, 0], m[:270, :, 2] = np.rint(r[:, :, 1] * 255), np.rint(r[:, :, 0] * 255)
    return small, cv2.imencode(".png", m)[1].tobytes()


def views(E, rngs, kinds=None):
    """four rooms at once, drawn at 960 x 540 (4x the light a pixel, half the blur) in the corners of one 1920 x 1080 picture: the GPU is waited for twice, not twice a room"""
    w, h, jobs = W // 2, H // 2, []
    if not hasattr(E, "kept"):
        E.kept = E.ctx.buffer(reserve=1 << 14)
    for i, rng in enumerate(rngs):
        S, big, look, lt = scenes.room(rng, kinds and str(rng.choice(kinds)), lens(rng))
        st, seed = L.camera_settings(rng, lt), int(rng.integers(1 << 15))
        cam = dict(big, fx=big["fx"] / 2, cx=big["cx"] / 2, cy=big["cy"] / 2, readout=big["readout"] * 2)
        look["psf"] = max(look["psf"] / 2, .25)
        v = View(0, 0, w, h, 0.0, cam, lt["exposure"], seed, seed, i % 2 * w, i // 2 * h)
        E.scene(S, cam, look)
        E.load([v])
        E.trace(v, 0, 8)
        E.barrier()
        E.ctx.copy_buffer(E.kept, E.buf[5], min(len(S.balls), 300) * 12, write_offset=i * 4096)
        jobs.append((S, big, lt, st, seed, v))
    lin = E.read(0, 0, W, H, "col")
    ups = []
    for *_, lt, st, _, v in jobs:
        up, _ = L.expose(lt, st, np.minimum(lin[v.oy:v.oy + h:8, v.ox:v.ox + w:8, :3].astype("f4"), 4).mean((0, 1)))
        up.update(electrons=up["electrons"] * 4, well=up["well"] * 4, gain=up["gain"] / 4, frame=(960.0, 540.0), sdY=up["sdY"] / 2, sdC=max(up["sdC"] / 2, .8), sharpenPx=max(up["sharpenPx"] / 2, .6))
        ups.append(up)
    E.nfly = 0
    E.load([j[-1] for j in jobs])
    for i, (*_, lt, st, _, v) in enumerate(jobs):
        E.develop([[(v, None)]], ups[i], np.repeat(L.rows(lt, v.cam["readout"], 0, 0, h)[None], len(jobs), 0))
    pic, masks, idp, kept = E.read(0, 0, W, H), E.read(0, 0, W, H, "mask"), E.read_rib(W, H), np.frombuffer(E.kept.read(), "u4").reshape(4, -1)
    out = []
    for i, (S, cam, lt, st, seed, v) in enumerate(jobs):
        q = np.s_[v.oy:v.oy + h, v.ox:v.ox + w]
        n = len(S.balls)
        out.append(label(S, cam, lt, st, seed, pic[q], masks[q], idp[q], kept[i, :n * 3].reshape(-1, 3).astype("f4")))
    return out


def label(S, cam, lt, st, seed, im, mask, ids, seen):
    h, w = ids.shape
    p, half = scenes.points44(S, cam) * [.5, .5, 1], w / W
    q, num = scenes.paint44(S)
    q = scenes.project(q, cam) * [half, half, 1]
    pts = np.zeros((44, 4), "f4")
    for i in range(44):
        x, y = int(q[i, 0]), int(q[i, 1])
        see = 0.0
        if q[i, 2] > 5 and 3 <= x < w - 3 and 3 <= y < h - 3 and (ids[y - 2:y + 3, x - 2:x + 3] == num[i]).sum() >= 4:
            see = .5 if mask[y - 1:y + 2, x - 1:x + 2, 3].mean() > .5 else 1.0
        pts[i] = [p[i, 0], p[i, 1], see, 0] if p[i, 2] >= 5 else [-1e4, -1e4, 0, 0]
    R = scenes.ball_rows(S, cam, lt["exposure"], 0.0)
    rows = np.zeros((0, len(BALLS)), "f4")
    if len(R):
        ok = (R[:, 5] > 3) & (seen[:, 1] > 0)
        rows = np.zeros((ok.sum(), len(BALLS)), "f4")
        rows[:, :5], rows[:, 5] = R[ok, :5], seen[ok, 0] / seen[ok, 1]
        rows[:, 6], rows[:, 7], rows[:, 8], rows[:, 14] = np.nonzero(ok)[0] < S.nfly, np.array(S.kind)[ok], seen[ok, 2] / np.maximum(seen[ok, 0], 1), R[ok, 5]
    row = [*cam["X"], *cam["Y"], *cam["Z"], *cam["pos"], cam["fx"], cam["k1"], cam["k2"], cam["cx"], cam["cy"], cam["readout"], lt["exposure"], *(math.degrees(S.hives[k].tilt) for k in ("red", "blue")), L.KINDS.index(lt["kind"]), lt["lux"], seed]
    return im, mask, st, pts, rows, row


def main():
    a = argparse.ArgumentParser()
    a.add_argument("out")
    a.add_argument("n", type=int)
    a.add_argument("seed", type=int)
    a.add_argument("--val", action="store_true")
    a.add_argument("--first", type=int, default=0)
    a.add_argument("--kind", help="lights with commas")
    a = a.parse_args()
    os.makedirs(a.out, exist_ok=True)
    cv2.setNumThreads(1)
    E, rng = Engine(W, H), np.random.default_rng(a.seed)
    scenes.shapes(E)
    P = rooms.Pool(E, rng, [n for n in rooms.rooms() if (n in rooms.VAL) == a.val], 1)
    ex, per, k, tag, t0 = ThreadPoolExecutor(3), 250, a.first, "val" if a.val else "train", time.time()
    jobs, i, done = [], 0, 0
    ready = []
    while done < a.n and not os.path.exists(os.path.join(a.out, "stop")):
        if not ready:
            if i % 12 == 8:
                P.swap()
            ready = views(E, [np.random.default_rng([a.seed, i + j]) for j in range(4)], a.kind and a.kind.split(","))
            i += 4
        im, mask, st, pts, rows, row = ready.pop()
        if (pts[:40, 2] > 0).sum() < 3 and rng.random() < .7:       # a few without a HIVE are enough
            continue
        jobs.append((ex.submit(finish, im.copy(), mask.copy(), st["q"], st["s"]), pts, rows, row))
        done += 1
        if len(jobs) == per or done == a.n:
            name, at, off, ribs = os.path.join(a.out, f"{tag}-{k:05d}"), 0, [], []
            with open(name + ".bin", "wb") as f:
                for j, *_ in jobs:
                    x, y = j.result()
                    f.write(x + y)
                    off.append((at, len(x)))
                    ribs.append((at + len(x), len(y)))
                    at += len(x) + len(y)
            np.savez(name + ".tmp.npz", off=np.array(off, "i8"), ribs=np.array(ribs, "i8"), pts=np.array([j[1] for j in jobs]), cam=np.array([j[3] for j in jobs], "f8"), balls=np.concatenate([j[2] for j in jobs]),
                     ptr=np.concatenate([[0], np.cumsum([len(j[2]) for j in jobs])]).astype("i8"))
            os.replace(name + ".tmp.npz", name + ".npz")
            jobs, k = [], k + 1
            sh = [f[:-4] for f in sorted(os.listdir(a.out)) if f.endswith(".npz") and ".tmp" not in f]
            json.dump(dict(format=1, width=960, height=544, points=44, cam=CAM, balls=BALLS, light=L.KINDS, shards=[dict(name=s, views=len(np.load(os.path.join(a.out, s + ".npz"))["off"])) for s in sh]),
                      open(os.path.join(a.out, "manifest.json"), "w"), indent=1)
            print(f"{done} views, {done / (time.time() - t0) * 60:.0f}/min", flush=True)


if __name__ == "__main__":
    main()
