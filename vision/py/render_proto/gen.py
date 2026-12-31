"""gen.py OUT N SEED SPP [mode]: jpg + labels.jsonl (every ball: center at mid exposure, blur ends, radius, visible share).
mode for ablations: full | nocam (no blur, softness, noise, tone or ghost) | nodist (no distractors, one background, one light setup)"""
import json, os, sys, time
from concurrent.futures import ThreadPoolExecutor
import cv2
import numpy as np
from shotsim import Renderer, isp_params, make, project, truth

out, n, seed, spp = sys.argv[1], int(sys.argv[2]), int(sys.argv[3]), int(sys.argv[4])
mode = sys.argv[5] if len(sys.argv) > 5 else "full"
os.makedirs(out, exist_ok=True)
R, rng, w, h = Renderer(1280, 720), np.random.default_rng(seed), 1280, 720
print(R.ctx.info["GL_RENDERER"], mode, flush=True)
def save(k, im, q):
    cv2.imwrite(f"{out}/{k:05d}.jpg", cv2.cvtColor(im, cv2.COLOR_RGB2BGR), [cv2.IMWRITE_JPEG_QUALITY, q])
lab = open(out + "/labels.jsonl", "w")
R.load_env("garage" if mode == "nodist" else R.names[rng.integers(len(R.names))], rng)
t0 = time.perf_counter()
with ThreadPoolExecutor(3) as ex:
    for k in range(n):
        if k % 50 == 49 and mode != "nodist":
            R.load_env(R.names[rng.integers(len(R.names))], rng)
        S, cam, kp, nfly = make(rng)
        if mode == "nodist":
            while len(S.groups) and S.groups[-1][5] == 0 and S.groups[-1][3] == 1:   # single-prim groups are the distractors
                S.groups.pop()
            S.lights = S.lights[:1]
        if mode == "nocam":
            cam["exposure"], cam["readout"] = 1e-5, 1e-5
        R.upload(S, cam, rng)
        if mode == "nocam":
            R.set("psf", 0.0)
        ghost = float(rng.choice([0, 0, .15, .3]))
        ip = None
        if ghost > 0 and mode != "nocam":
            R.trace(nfly, cam, 6, k + 500000, -1 / 30)
            ip = isp_params(rng, R.mean_light())
            R.develop(ip, k + 500000)
        R.trace(nfly, cam, spp, k)
        ip = ip or isp_params(rng, R.mean_light())
        if mode == "nocam":
            ip.update(shot=0.0, read=0.0, nr=0.0, sharp=0.0, vign=0.0, sat=1.0, wb=(1.0, 1.0, 1.0), gammaP=1 / 2.2, shoulder=.5)
            ghost = 0.0
        im = R.develop(ip, k, ghost).copy()
        T = truth(S, cam, nfly, w, h, R.seen(len(S.balls)), every=True)
        lab.write(json.dumps(dict(k=k, exp=cam["exposure"], env=R.env_name, balls=[[round(float(v), 2) for v in (*t["c"], *t["a"], *t["b"], t["r"], t["vis"])] + [int(t["nectar"]), int(t["i"] < nfly)] for t in T],
                                  hive={f"{c}{s}": project(p, cam, w, h).round(1).tolist() for (c, s), p in kp.items()})) + "\n")
        ex.submit(save, k, im, int(rng.integers(45, 96)) if mode != "nocam" else 95)
lab.close()
dt = time.perf_counter() - t0
print(f"{n} images in {dt:.1f} s = {n / dt * 60:.0f}/min at {spp} spp")
