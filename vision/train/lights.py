"""the same balls under every kind of light, made with isp.py (not the training maker), 1/128 s, webcam with MJPEG

    python -I lights.py make [N]       vision/data/train/lights/<kind>.npy + truth.json
    python -I lights.py score TAG ..   recall at threshold .3 and at one false mark per 5 crops, centre error
    python -I lights.py glare KIND ..   vision/data/train/glare/<kind><strength>.npy, the same 100 balls in every one
    python -I lights.py hard TAG ..     recall by kind and strength at the net's own threshold for 1 false mark a dev frame; the same with the neighbour frames frozen
"""
import json, os, sys
sys.path[:0] = [os.path.dirname(os.path.abspath(__file__)), os.path.dirname(os.path.dirname(os.path.abspath(__file__))) + '/py']
import cv2, numpy as np
import clips

O = clips.T + 'lights/'
S = 256
KINDS = ['white', 'garage', 'gym', 'daylight', 'door', 'sodium', 'coloured', 'stage', 'dark', 'dark4', 'washed', 'plastic']


def ball(rgb, n=96, seed=0):
    """from the lighting research: lit from above, darker holes"""
    g = (np.arange(n) + .5) / n * 2 - 1
    x, y = np.meshgrid(g, g)
    r2 = x * x + y * y
    N = np.dstack([x, y, np.sqrt(np.clip(1 - r2, 0, 1))])
    shade = .55 + .45 * np.clip(-N[..., 1] * .8 + N[..., 2] * .6, 0, 1)
    k = np.arange(26) + .5
    ph, th = np.arccos(1 - 2 * k / 26), np.pi * (1 + 5 ** .5) * k
    d = np.vstack([np.cos(th) * np.sin(ph), np.sin(th) * np.sin(ph), np.cos(ph)]).T
    q, _ = np.linalg.qr(np.random.default_rng(seed).normal(size=(3, 3)))
    near = (N.reshape(-1, 3) @ (d @ q).T).max(1).reshape(n, n)
    shade = shade * (1 - .5 * np.clip((near - np.cos(.19)) / .004, 0, 1))
    a = np.clip((1 - np.sqrt(r2)) * n / 2 + .5, 0, 1)
    return np.dstack([shade * c * a for c in rgb] + [a]).astype(np.float32)


def make(N=120):
    import isp
    from dataclasses import replace
    N = int(N)
    os.makedirs(O, exist_ok=True)
    BG = np.load(clips.R + 'vision/data/detector/bg_val.npy', mmap_mode='r')
    sp = [ball((1, 1, 1), 96, i) for i in range(12)]
    T, truth = 1 / 128, []
    for kind in KINDS:
        if os.path.exists(O + kind + '.npy'):
            continue
        out = np.zeros((N, 3, S * 3 // 2, S), np.uint8)
        truth = []
        for i in range(N):
            r = np.random.default_rng(1000 + i)
            b = BG[r.integers(len(BG))]
            y, x = r.integers(0, 1080 - S), r.integers(0, 1920 - S)
            bg = isp.untone(np.asarray(b[y:y + S, x:x + S]), .35).astype(np.float32)
            rad = r.uniform(8, 20)
            sd = rad * r.uniform(2, 7)
            a = r.uniform(0, 2 * np.pi)
            p = r.uniform(60, S - 60, 2)
            v = np.array([np.cos(a), np.sin(a)]) * sd
            tex = sp[i % 12].copy()
            tex[..., :3] *= np.float32([.95, .62, .03]) * r.uniform(.8, 1.2)
            q = np.random.default_rng(5000 + i)
            L = isp.Light(400) if kind == 'white' else isp.Light(4, [isp.Lamp(isp.kelvin(3000), 1, 120, .3)]) if kind == 'dark4' else \
                isp.random_light(q, dict(washed='daylight', plastic='garage').get(kind, kind))[1]
            cam = isp.Camera(S, S, readout=.020 * S / 1080, codec='mjpeg', quality=int(q.integers(70, 95)))
            if kind == 'washed':
                cam = replace(cam, black=.25, saturation=.6)
            w = isp.Webcam(cam, seed=i, exposure=T, target=.75 if kind == 'washed' else .42)
            front = None
            if kind == 'plastic':
                rf = np.zeros((S, S, 3), np.float32)
                for _ in range(3):
                    e, f = q.uniform(0, S, 2), q.uniform(0, S, 2)
                    cv2.line(rf, tuple(int(z) for z in e), tuple(int(z) for z in f), (1, 1, 1), int(q.integers(4, 16)), cv2.LINE_AA)
                front = (cv2.GaussianBlur(rf, (0, 0), 2) * q.uniform(.5, 1.5) + .03, np.full((S, S), .18, np.float32))
            for k in range(3):
                t0 = (k - 1) / 30
                mv = isp.Mover(lambda t: (*(p + v * 30 * (t - T / 2 - cam.readout * p[1] / S)), rad), tex)
                out[i, k] = clips.pack(w.shoot(bg, [mv], L, t0, front))
            truth.append([float(p[0]), float(p[1]), float(rad), float(v[0]), float(v[1])])
        np.save(O + kind + '.npy', out)
        json.dump(truth, open(O + 'truth.json', 'w'))
        print(kind, flush=True)
    im = [np.hstack([clips.rgb(clips.unpack(np.load(O + k + '.npy', mmap_mode='r')[i, 1])) for i in range(7)]) for k in KINDS]
    cv2.imwrite(O + 'sheet.jpg', np.vstack(im))


def score(*tags):
    from evaluate import load, marks, RUNS
    T = np.array(json.load(open(O + 'truth.json')))
    for tag in tags:
        f = load(tag)
        res = {}
        for kind in KINDS:
            a = np.load(O + kind + '.npy')
            P, E, F = [], [], []
            for i in range(len(a)):
                m = marks(f, np.stack([a[i, 0], a[i, 0], a[i, 1], a[i, 2], a[i, 2]]), .02)[0]
                d = np.array([np.hypot(q['x'] - T[i, 0], q['y'] - T[i, 1]) for q in m])
                p = np.array([q['p'] for q in m])
                j = np.where(d < 6, p, 0) if len(p) else np.zeros(1)
                P.append(j.max())
                E.append(d[j.argmax()] if j.max() > .3 else np.nan)
                F += [q for q, e, r in zip(p, d, [T[i, 2]] * len(p)) if e > r + 8]
            P, F = np.array(P), np.sort(F)[::-1]
            th = F[len(a) // 5] if len(F) > len(a) // 5 else .02
            res[kind] = dict(r30=float((P > .3).mean()), rf=float((P > th).mean()), th=float(th), fa=float((F > .3).sum() / len(a)), med=float(np.nanmedian(E)))
        print(tag, '\n   ' + '\n   '.join('%-9s at .3: recall %.2f, false a crop %.2f; at .2 false a crop: %.2f (thr %.2f); centre median %.2f px' % (k, v['r30'], v['fa'], v['rf'], v['th'], v['med']) for k, v in res.items()))
        json.dump(res, open(RUNS + tag.replace(':', '_') + '/lights.json', 'w'))


# ------------------------------------------------ warm light and glare, by kind and strength

G = clips.T + 'glare/'
HARD = dict(none=[0], mirror=[1, 4, 12], window=[4, 12, 40], veil=[.15, .5, 1.2], stripes=[3, 8, 20], clipped=[2, 4, 8], gloss=[2, 6, 15], warm=[.9, .5, 0], amber=[.6, .3, 0], warmmirror=[1, 4, 12])


def hard_scene(isp, kind, k, i, sp):
    """one ball, three frames. k: how strong (white sheet = 1); for warm (2700 K) and amber (2100 K): the share of the colour the camera takes out"""
    BG = hard_scene.bg
    r, q = np.random.default_rng(31000 + i), np.random.default_rng(77000 + i)
    b = BG[r.integers(len(BG))]
    y, x = r.integers(0, 1080 - S), r.integers(0, 1920 - S)
    bg = isp.untone(np.asarray(b[y:y + S, x:x + S]), .35).astype(np.float32)
    rad, a, p = r.uniform(7, 20), r.uniform(0, 2 * np.pi), r.uniform(64, S - 64, 2)
    sd = rad * r.uniform(2, 7)
    v = np.array([np.cos(a), np.sin(a)]) * sd
    tex = sp[i % 12].copy()
    tex[..., :3] *= np.float32([.95, .62, .03]) * r.uniform(.8, 1.2)
    T = float(r.choice([1 / 128, 1 / 128, 1 / 64]))
    lux = float(np.exp(q.uniform(np.log(150), np.log(900))))
    K, cor = (2700, k) if kind == 'warm' else (2100, k) if kind == 'amber' else (2700, .6) if kind == 'warmmirror' else (q.uniform(3500, 6000), .9)
    L = isp.Light(lux, [isp.Lamp(isp.kelvin(K), 1, 120, q.uniform(0, .4))])
    cam = isp.Camera(S, S, readout=.020 * S / 1080, codec='mjpeg', quality=int(q.integers(70, 95)))
    w = isp.Webcam(cam, seed=i, exposure=T, target=.42)
    w.wb, w.wb_locked = w.balance(L, cor), True
    yy, xx = np.mgrid[:S, :S].astype(np.float32) + .5
    front, lit, texs = None, None, [tex] * 3
    if kind in ('mirror', 'warmmirror'):
        rf = np.zeros((S, S, 3), np.float32)
        for j in range(3):
            c = p + q.normal(0, rad * .6, 2) if j == 0 else q.uniform(0, S, 2)
            t, l = q.uniform(0, np.pi), q.uniform(25, 160)
            d = np.array([np.cos(t), np.sin(t)]) * l
            cv2.line(rf, tuple(int(z) for z in c - d), tuple(int(z) for z in c + d), (1, 1, 1), int(q.integers(5, 20)), cv2.LINE_AA)
        front = (cv2.GaussianBlur(rf, (0, 0), 1.5) * k + .03, np.full((S, S), .18, np.float32))
    if kind == 'window':
        h, ww = q.uniform(60, 130), q.uniform(50, 120)
        c = p + q.uniform(-.7, .7, 2) * [ww, h]
        m = cv2.GaussianBlur(((np.abs(xx - c[0]) < ww) & (np.abs(yy - c[1]) < h)).astype(np.float32), (0, 0), 1)
        bg = bg * (1 - m[..., None]) + m[..., None] * k * (.6 + .4 * bg / max(bg.mean(), .02)).clip(.3, 1.6)
        front = (np.repeat((cv2.GaussianBlur(m, (0, 0), 25) * k * .02)[..., None], 3, 2), np.zeros((S, S), np.float32))
    if kind == 'veil':
        c = q.uniform(-60, S + 60, 2)
        glow = 1 / (1 + ((xx - c[0]) ** 2 + (yy - c[1]) ** 2) / 70 ** 2)
        g2 = np.exp(-((xx - (S - c[0])) ** 2 + (yy - (S - c[1])) ** 2) / (2 * 28 ** 2)) * .3
        front = (np.repeat((k * (.6 + glow + g2))[..., None], 3, 2).astype(np.float32), np.zeros((S, S), np.float32))
    if kind == 'stripes':
        t, per, ph = q.uniform(0, np.pi), q.uniform(30, 110), q.uniform()
        on = lambda X, Y: ((X * np.cos(t) + Y * np.sin(t)) / per + ph) % 1 < .45
        m = cv2.GaussianBlur(on(xx, yy).astype(np.float32), (0, 0), 1.2)
        bg = bg * (1 + k * m[..., None])
        texs = []
        g = (np.arange(96) + .5) / 48 - 1
        for f in (-1, 0, 1):
            X, Y = np.meshgrid(p[0] + v[0] * f + g * rad, p[1] + v[1] * f + g * rad)
            z = tex.copy()
            z[..., :3] *= (1 + k * on(X, Y))[..., None]
            texs.append(z)
    if kind == 'gloss':
        g = (np.arange(96) + .5) / 48 - 1
        X, Y = np.meshgrid(g, g)
        c, z = q.uniform(-.45, .45, 2) - [0, .2], tex.copy()
        z[..., :3] += (k * np.exp(-((X - c[0]) ** 2 + (Y - c[1]) ** 2) / (2 * q.uniform(.12, .3) ** 2)) * z[..., 3])[..., None].astype(np.float32)
        texs = [z] * 3
    seen = bg if front is None else bg * (1 - front[1][..., None]) + front[0]
    w.gain = w.gain_for(seen * np.float32(L.white()), L) * (k if kind == 'clipped' else 1)
    out = np.zeros((3, S * 3 // 2, S), np.uint8)
    for f in range(3):
        t0 = (f - 1) / 30
        mv = isp.Mover(lambda t: (*(p + v * 30 * (t - T / 2 - cam.readout * p[1] / S)), rad), texs[f])
        out[f] = clips.pack(w.shoot(bg, [mv], L, t0, front))
    return out, [float(p[0]), float(p[1]), float(rad), float(v[0]), float(v[1])]


def glare(*kinds, N=100):
    import isp
    os.makedirs(G, exist_ok=True)
    hard_scene.bg = np.load(clips.R + 'vision/data/detector/bg_val.npy', mmap_mode='r')
    sp = [ball((1, 1, 1), 96, i) for i in range(12)]
    for kind in kinds:
        for j, k in enumerate(HARD[kind]):
            z = [hard_scene(isp, kind, k, i, sp) for i in range(N)]
            np.save(G + '%s%d.npy' % (kind, j), np.stack([q[0] for q in z]))
            json.dump([q[1] for q in z], open(G + 'truth.json', 'w'))
            cv2.imwrite(G + '%s%d.jpg' % (kind, j), np.hstack([clips.rgb(clips.unpack(q[0][1])) for q in z[:9]]))
        print(kind, flush=True)


def hard(*tags):
    """first net against last, the same pictures: glare and warm by strength, then the ordinary light sets"""
    from evaluate import load, marks, RUNS, truth, match, at
    D, R = truth(), {}
    sets = [('%s%d' % (k, j), '%s %s' % (k, v), G) for k in HARD for j, v in enumerate(HARD[k])] + [('=' + k, 'light set: ' + k, O) for k in KINDS]
    for tag in tags:
        th = at(match(json.load(open(RUNS + tag + '/dev.json')), D)[1], len(D), 1)
        f = load(tag)
        R[tag] = dict(th=th)
        for n, _, d0 in sets:
            T, a = np.array(json.load(open(d0 + 'truth.json'))), np.load(d0 + n.strip('=') + '.npy')
            H, Z, F, E = [], [], 0, []
            for i in range(len(a)):
                for frozen in (False, True) if d0 == G else (False,):
                    m = marks(f, a[i][[1, 1, 1]] if frozen else a[i], .02)[0]
                    d = np.array([np.hypot(q['x'] - T[i, 0], q['y'] - T[i, 1]) for q in m])
                    q = np.array([q['p'] for q in m])
                    on = (d < max(6, .5 * T[i, 2])) & (q >= th) if len(m) else np.zeros(0, bool)
                    if frozen:
                        Z.append(bool(on.any()))
                        continue
                    H.append(bool(on.any()))
                    E.append(float(d[np.argmax(np.where(on, q, -1))]) if on.any() else None)
                    F += int(((q >= th) & (d > T[i, 2] + 8)).sum()) if len(m) else 0
            R[tag][n] = dict(hit=H, frozen=float(np.mean(Z)) if Z else 0., false=F / len(a), err=E)
        json.dump(R[tag], open(RUNS + tag + '/hard.json', 'w'))
    print('threshold (1 false a dev frame):', {t: round(R[t]['th'], 3) for t in tags})
    A, B = R[tags[0]], R[tags[-1]]
    for n, name, _ in sets:
        x, y = A[n], B[n]
        both = [(u, v) for u, v in zip(x['err'], y['err']) if u is not None and v is not None]
        c = np.median(np.array(both), 0) if both else (9, 9)
        print('%-22s %3d balls: found %.2f -> %.2f (only new %2d, only old %2d), false a crop %.2f -> %.2f, centre %.2f -> %.2f px, neighbours frozen %.2f -> %.2f' % (
            name, len(x['hit']), np.mean(x['hit']), np.mean(y['hit']), sum(v and not u for u, v in zip(x['hit'], y['hit'])), sum(u and not v for u, v in zip(x['hit'], y['hit'])), x['false'], y['false'], *c, x['frozen'], y['frozen']), flush=True)


if __name__ == '__main__':
    clips.low()
    dict(make=make, score=score, glare=glare, hard=hard)[sys.argv[1]](*sys.argv[2:])
