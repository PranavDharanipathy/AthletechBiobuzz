"""look.py OUT.jpg SEED N [kind]: native-size cut-outs of the HIVE from N random views, one sheet"""
import sys
import cv2
import numpy as np
import isp_gpu as L, rooms, scenes
from render import Engine, View

out, seed, n = sys.argv[1], int(sys.argv[2]), int(sys.argv[3])
E, rng = Engine(640, 480), np.random.default_rng(seed)
scenes.shapes(E)
P = rooms.Pool(E, rng, size=1)
tiles = []
for k in range(n):
    if k % 3 == 2:
        P.swap()
    while True:
        S, cam, look, lt = scenes.room(rng, (sys.argv[4].split(",")[k % len(sys.argv[4].split(","))] if len(sys.argv) > 4 else None))
        c = scenes.corners(S, cam)
        if (c[..., 2] > 1).all():
            m, w = c[..., :2].reshape(-1, 2).mean(0), np.ptp(c[..., 0])
            if 250 < w < 700:
                break
    x0, y0 = int(np.clip(m[0] - 320, 0, 1280)) // 16 * 16, int(np.clip(m[1] - 200, 0, 600)) // 16 * 16
    E.scene(S, cam, look)
    v = View(x0, y0, 640, 480, 0.0, cam, lt["exposure"], k, k)
    E.load([v])
    E.trace(v, 0, 32)
    E.barrier()
    st = L.camera_settings(rng, lt)
    up, noise = L.expose(lt, st, np.minimum(E.read(0, 0, 640, 480, "col")[::4, ::4, :3].astype("f4"), 4).mean((0, 1)))
    E.develop([[(v, None)]], up, L.rows(lt, cam["readout"], 0, y0, 480)[None])
    im = cv2.imdecode(cv2.imencode(".jpg", E.read(0, 0, 640, 480)[:, :, 2::-1], [1, st["q"]])[1], 1)
    cv2.putText(im, f"{lt['kind']} {lt['strength']:.1f} {lt['lux']:.0f} lx 1/{1 / lt['exposure']:.0f}", (6, 472), 0, .55, (0, 255, 255), 1, cv2.LINE_AA)
    tiles.append(im)
while len(tiles) % 4:
    tiles.append(tiles[0] * 0)
cv2.imwrite(out, np.vstack([np.hstack(tiles[i:i + 4]) for i in range(0, len(tiles), 4)]))
