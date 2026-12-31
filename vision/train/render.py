"""The GPU side: scenes and views in, webcam pictures out. OpenGL compute, a hidden context, small dispatches so the desktop stays smooth."""
import math, os
from pathlib import Path
import cv2
import moderngl
import numpy as np

HERE = os.path.dirname(os.path.abspath(__file__))
MAXFLY = 24
LAYERS = 64


def spin(v, w, t):
    a = np.linalg.norm(w) * t
    if abs(a) < 1e-9:
        return v
    k = np.asarray(w) / np.linalg.norm(w)
    return v * math.cos(a) + np.cross(k, v) * math.sin(a) + np.multiply.outer(v @ k, k) * (1 - math.cos(a))


class View:
    """a rectangle of the full frame, seen at one time. seed = tracing noise, noise = sensor noise"""

    def __init__(s, x0, y0, w, h, t0, cam, exposure, seed=0, noise=0, ox=0, oy=0):
        s.x0, s.y0, s.w, s.h, s.t0, s.cam, s.exposure, s.seed, s.noise, s.ox, s.oy = x0, y0, w, h, t0, cam, exposure, seed, noise, ox, oy
        s.i = 0


_JIT = {}


def jitter(spp, psf):
    """spp places round a pixel's middle: a box pixel and a round Gaussian of psf px, and places on the lens (radius 1). Same for all pixels, so their mean must be 0"""
    k = (spp, round(psf, 3))
    if k not in _JIT:
        r = np.random.default_rng(spp)
        i = np.arange(spp)
        rad = np.sqrt(-2 * np.log(1 - (i + .5) / spp * .995))
        a = i * 2.39996
        g = np.stack([rad * np.cos(a), rad * np.sin(a)], 1)
        d = np.sqrt((i + .5) / spp)[r.permutation(spp)]
        b = r.permutation(spp) * 2.39996
        q = np.stack([d * np.cos(b), d * np.sin(b)], 1)
        g = (g - g.mean(0)) @ np.linalg.inv(np.linalg.cholesky(np.cov(g.T, bias=True))).T * math.sqrt(psf * psf + 1 / 12)
        o = np.zeros((64, 4), "f4")
        o[:spp] = np.column_stack([g, q - q.mean(0)])[r.permutation(spp)]      # shuffled: place must not go with time
        # what is left of place against time would shift a fast ball
        t = i - i.mean()
        o[:spp, :2] -= np.outer(t, t @ o[:spp, :2]) / (t @ t)
        if len(_JIT) > 200:
            _JIT.clear()
        _JIT[k] = o.tobytes()
    return _JIT[k]


def rot(cam, t=0.0):
    R = np.stack([cam["X"], cam["Y"], cam["Z"]])
    return spin(R, cam["turn"], t) if "turn" in cam else R


def project(p, cam, dt=0.0):
    q = (np.atleast_2d(p) - cam["pos"]) @ rot(cam, dt).T
    z = q[:, 2]
    a = q[:, :2] / np.where(np.abs(z) < 1e-6, 1e-6, z)[:, None]
    r2 = (a * a).sum(1)
    k = 1 + cam["k1"] * r2 + cam["k2"] * r2 * r2
    return np.column_stack([a * k[:, None] * cam["fx"] + [cam["cx"], cam["cy"]], z])


class Engine:
    def __init__(s, aw, ah):
        s.ctx = moderngl.create_standalone_context(require=430)
        s.name = s.ctx.info["GL_RENDERER"]
        s.aw, s.ah = aw, ah
        src, isp = (Path(HERE, n).read_text(encoding="utf8") for n in ("trace.glsl", "isp.glsl"))
        s.tr = s.ctx.compute_shader(src)
        s.isp = [s.ctx.compute_shader(isp.replace("#define PASS 0", f"#define PASS {k}")) for k in range(4)]
        T = lambda c, d: s.ctx.texture((aw, ah), c, dtype=d)
        s.col, s.mask, s.raw, s.rgb, s.keep, s.out, s.rib = T(4, "f2"), T(4, "f2"), T(1, "f4"), T(4, "f2"), T(4, "f2"), T(4, "f1"), T(1, "u1")
        s.fbo = {"out": (s.ctx.framebuffer([s.out]), "f1", "u1"), "col": (s.ctx.framebuffer([s.col]), "f2", "f2"), "mask": (s.ctx.framebuffer([s.mask]), "f2", "f2")}
        s.buf = [s.ctx.buffer(reserve=n, dynamic=True) for n in (1 << 18, 1 << 16, 1 << 16, 1 << 15, 1 << 12, 1 << 20, 1 << 16, 1 << 18, 1 << 21, 1 << 19)]
        s.tex = s.ctx.texture_array((256, 256, LAYERS), 3, dtype="f2")
        s.envs, s.views, s.psf = [], [], 1.0

    def put(s, prog, **kv):
        for k, v in kv.items():
            if k in prog:
                prog[k].value = v if np.isscalar(v) else float(v) if np.size(v) == 1 else tuple(float(q) for q in np.ravel(v))

    def add_env(s, bg8, hdr, name, pool):
        while len(s.envs) >= pool:
            for t in s.envs.pop(0)[:2]:
                t.release()
        lum = np.minimum(hdr, 40.0).mean()
        bg = s.ctx.texture((bg8.shape[1], bg8.shape[0]), 3, np.ascontiguousarray(bg8), internal_format=0x8C41, alignment=1)
        ht = s.ctx.texture((hdr.shape[1], hdr.shape[0]), 3, np.minimum(hdr / lum, 6e4).astype("f2").tobytes(), dtype="f2", alignment=1)
        for t in (bg, ht):
            t.build_mipmaps()
            t.repeat_y = False
        small = (cv2.resize(bg8, (64, 32), interpolation=cv2.INTER_AREA) / 255.0) ** 2.2
        s.envs.append((bg, ht, name, float(small.mean())))

    def layer(s, i, rgb):
        s.tex.write(np.ascontiguousarray(rgb).astype("f2").tobytes(), viewport=(0, 0, i, 256, 256, 1), alignment=1)

    def shapes(s, **kv):
        for n, a in kv.items():
            s.tr[n].write(np.asarray(a, "f4").tobytes())

    def scene(s, S, cam, look, env=0):
        s.S, s.nfly, s.psf = S, S.nfly, look["psf"]
        bg, ht, s.env_name, bgm = s.envs[env]
        g = np.zeros((max(len(S.groups), 1), 12), "f4")
        gi = g.view("i4")
        for i, (c, r, a, n, b, m, mv) in enumerate(S.groups):
            g[i, :3], g[i, 3], g[i, 8:] = c, r, mv
            gi[i, 4:8] = a, n, b, m
        for b, d in zip(s.buf, (S.prims, S.balls, g, S.glass, S.lights)):
            if len(d):
                b.write(np.asarray(d, "f4").tobytes())
        pb, pr = np.zeros((12, 4), "f4"), np.zeros((12, 2), "i4")
        for i, p in enumerate(S.panes):
            pb[i], pr[i] = p[:4], p[4:]
        s.tr["paneBound"].write(pb.tobytes())
        s.tr["paneRange"].write(pr.tobytes())
        s.put(s.tr, nPanes=len(S.panes))
        for i, b in enumerate(s.buf):
            b.bind_to_storage_buffer(i)
        s.put(s.tr, nGroups=len(S.groups), nGlass=len(S.glass), nLights=len(S.lights), nBalls=len(S.balls), nFly=S.nfly, lens=(cam["fx"], cam["fx"], cam["cx"], cam["cy"]),
              dist=(cam["k1"], cam["k2"]), aperture=cam.get("aperture", (0.0, 100.0)), bgGain=look["bg"] / max(bgm, .03), **{k: look[k] for k in
              ("envYaw", "envGain", "envPitch", "envTint", "psf", "inner", "amb", "field", "thru", "floorCol", "outCol", "floorKind")}, hot=look.get("hot", 20.0), crinkle=look.get("crinkle", 0.0), gloss=look.get("gloss", .05), sharp=look.get("sharp", 1.0))
        ht.use(0)
        bg.use(1)
        s.tex.use(2)
        s.tr["envHdr"].value, s.tr["envBg"].value, s.tr["tex"].value = 0, 1, 2

    def load(s, views):
        s.views, nb = views, len(s.S.balls)
        a = np.zeros((len(views), 32), "f4")
        caps = np.full((len(views), MAXFLY, 4), -1e6, "f4")
        for i, v in enumerate(views):
            v.i, c = i, v.cam
            a[i] = [v.x0, v.y0, v.ox, v.oy, v.w, v.h, v.seed % 65536, v.noise % 65536, v.exposure, c["readout"] / 1080, v.t0, i * nb, *c["pos"], 0, *c["X"], 0, *c["Y"], 0, *c["Z"], 0, *c.get("turn", (0, 0, 0)), 0]
            for j in range(min(s.nfly, MAXFLY)):
                p = project(s.S.at(j, v.t0 + np.linspace(0, c["readout"] + v.exposure, 7)), c)
                if (p[:, 2] < 3).any():
                    continue
                r = s.S.balls[j][3] / p[:, 2].min() * c["fx"] * 1.25 + 4 + 3.5 * s.psf
                caps[i, j] = [p[:, 0].min() - r, p[:, 1].min() - r, p[:, 0].max() + r, p[:, 1].max() + r]
        s.buf[6].write(a.tobytes())
        lst = np.zeros((len(views), 256), "i4")
        gc, gr = np.array([g[0] for g in s.S.groups]), np.array([g[1] for g in s.S.groups])
        gm = np.array([np.linalg.norm(g[6][:3]) * .15 + abs(g[6][3]) * .15 * 22 for g in s.S.groups])
        for i, v in enumerate(views):
            c = v.cam
            q = (gc - c["pos"]) @ np.stack([c["X"], c["Y"], c["Z"]]).T
            r = gr + gm + (25 if "turn" in c else 0) + .1
            # cone round the view: angle between its middle and the group, against both sizes
            m = np.array([(v.x0 + v.w / 2 - c["cx"]) / c["fx"], (v.y0 + v.h / 2 - c["cy"]) / c["fx"], 1])
            m[:2] /= 1 + c["k1"] * (m[0] ** 2 + m[1] ** 2)
            half = math.atan(math.hypot(v.w / 2 + 12 + 4 * s.psf, v.h / 2 + 12 + 4 * s.psf) / c["fx"] * 1.12)
            d = np.maximum(np.linalg.norm(q, axis=1), 1e-6)
            ang = np.arccos(np.clip(q @ m / d / np.linalg.norm(m), -1, 1))
            see = (d <= r) | (ang - np.arcsin(np.clip(r / d, 0, 1)) < half)
            k = np.nonzero(see)[0][:255]
            lst[i, 0], lst[i, 1:1 + len(k)] = len(k), k
        s.buf[9].write(lst.tobytes())
        s.buf[7].write(caps.tobytes())
        s.buf[5].write(np.zeros(len(views) * nb * 3, "u4").tobytes())

    def _run(s, prog, v, step):
        """a view in strips of about `step` pixels: no dispatch may hold the screen's GPU for long"""
        rows = max(8, int(step / v.w) // 8 * 8)
        s.put(prog, view=v.i)
        for y in range(0, v.h, rows):
            prog["base"].value = (0, y)
            prog.run((v.w + 7) // 8, (min(rows, v.h - y) + 7) // 8)

    def trace(s, v, mode, spp, still=None):
        """mode 0 everything, 1 without the flying balls, 2 flying balls over the view `still`"""
        s.put(s.tr, mode=mode, spp=int(spp), seed=0)
        s.tr["jit"].write(jitter(int(spp), s.psf))
        if still is not None:
            s.tr["stillOff"].value = (still.ox - v.ox, still.oy - v.oy)
        s.col.bind_to_image(0, read=True, write=True)
        s.mask.bind_to_image(1, read=True, write=True)
        s.rib.bind_to_image(2, read=False, write=True)
        s.col.bind_to_image(3, read=True, write=True)
        s._run(s.tr, v, 1.6e6 / max(spp, 1) if mode != 2 else 1 << 19)

    def barrier(s):
        s.ctx.memory_barrier()

    def develop(s, steps, isp, rows):
        """steps: lists of (view, previous view or None); the lists run in order. rows: (views, rows, 3) = the lamps' light over the rows"""
        r = np.ones((*rows.shape[:2], 4), "f4")
        r[:, :, :3] = rows
        s.buf[8].write(r.tobytes())
        for p in s.isp:
            if "flare" in p:
                p["flare"].write(np.asarray(isp.get("flares", np.zeros((8, 4))), "f4").tobytes())
            if "rowStep" in p:
                p["rowStep"].value = rows.shape[1]
            s.put(p, **isp)
        order = [v for st in steps for v, _ in st]
        for k, a, b in ((0, s.col, s.raw), (1, s.raw, s.rgb)):
            a.bind_to_image(0, read=True, write=False)
            b.bind_to_image(1, read=False, write=True)
            for v in order:
                s._run(s.isp[k], v, 1 << 19)
            s.barrier()
        s.rgb.bind_to_image(0, read=True, write=False)
        s.keep.bind_to_image(1, read=True, write=True)
        for st in steps:
            for v, p in st:
                s.put(s.isp[2], prevView=-1 if p is None else p.i)
                s._run(s.isp[2], v, 1 << 18)
            s.barrier()
        s.keep.bind_to_image(0, read=True, write=False)
        s.out.bind_to_image(1, read=False, write=True)
        for v in order:
            s._run(s.isp[3], v, 1 << 19)
        s.barrier()

    def seen(s):
        n = len(s.views) * len(s.S.balls)
        return np.frombuffer(s.buf[5].read(size=n * 12), "u4").reshape(len(s.views), -1, 3).astype("f4")

    def read(s, x, y, w, h, what="out"):
        f, d, t = s.fbo[what]
        return np.frombuffer(f.read(viewport=(x, y, w, h), components=4, dtype=d, alignment=1), t).reshape(h, w, 4)

    def read_rib(s, w, h):
        return np.frombuffer(s.rib.read(alignment=1), "u1").reshape(s.ah, s.aw)[:h, :w]
