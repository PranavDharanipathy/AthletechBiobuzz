"""Speed: GPU time per frame (timer queries), CPU scene time, end to end images per minute; and noise against a 1024 spp frame."""
import sys, time
import cv2
import numpy as np
from shotsim import Renderer, isp_params, make, truth

for w, h in ((1280, 720), (1920, 1080), (640, 360)):
    R = Renderer(w, h, pool=3)
    rng = np.random.default_rng(1)
    t = time.perf_counter()
    for _ in range(3):
        R.load_env(R.names[rng.integers(len(R.names))], rng)
    print(w, h, R.ctx.info["GL_RENDERER"], f"env load {(time.perf_counter() - t) / 3 * 1e3:.0f} ms", flush=True)
    scenes = [make(rng) for _ in range(12)]
    for spp in (8, 16, 32, 64):
        ms = []
        for k, (S, cam, kp, nfly) in enumerate(scenes):
            R.upload(S, cam, rng)
            q = R.ctx.query(time=True)
            with q:
                R.trace(nfly, cam, spp, k)
            ms.append(q.elapsed / 1e6)
        print(f"  {spp} spp: {np.mean(ms):.1f} ms mean, {np.max(ms):.1f} max", flush=True)
    if w == 1280:
        S, cam, kp, nfly = scenes[2]
        R.upload(S, cam, rng)
        lin = lambda spp, sd: (R.trace(nfly, cam, spp, sd), np.frombuffer(R.col.read(), "f2").reshape(h, w, 4)[:, :, :3].astype("f4"))[1]
        ref = sum(lin(256, 100 + i) for i in range(4)) / 4
        f = lambda a: np.clip(a * .4 / ref.mean(), 0, 1) ** (1 / 2.2)
        for spp in (8, 16, 32, 64, 128):
            print(f"  noise {spp} spp: PSNR {-10 * np.log10(((f(lin(spp, 7)) - f(ref)) ** 2).mean()):.1f} dB")
    N, spp = 60, 32
    t0 = time.perf_counter()
    parts = np.zeros(5)
    for k in range(N):
        a = time.perf_counter()
        S, cam, kp, nfly = make(rng)
        b = time.perf_counter()
        R.upload(S, cam, rng)
        R.trace(nfly, cam, spp, k)
        ip = isp_params(rng, R.mean_light())
        c = time.perf_counter()
        im = R.develop(ip, k)
        d = time.perf_counter()
        truth(S, cam, nfly, w, h, R.seen(nfly))
        e = time.perf_counter()
        cv2.imencode(".jpg", im, [cv2.IMWRITE_JPEG_QUALITY, 90])
        parts += [b - a, c - b, d - c, e - d, time.perf_counter() - e]
    dt = time.perf_counter() - t0
    print(f"  end to end {spp} spp: {N / dt:.1f} img/s = {N / dt * 60:.0f}/min; ms scene/trace/isp/truth/jpeg", (parts / N * 1e3).round(1), flush=True)
    R.ctx.release()
