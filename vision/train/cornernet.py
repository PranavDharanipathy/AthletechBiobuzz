"""the HIVE's 44 named corners in one 960 x 544 picture (order: FORMAT.md section 2, shotcam/geom.py corners44)

    python -I cornernet.py train TAG [--steps 40000] [--init W] [--seed 0]
    python -I cornernet.py test TAG          val renders: found, wrong, error in px of the 1920 x 1080 picture
    python -I cornernet.py export TAG        shotcam/models/corners.onnx, card "corners"
    python -I cornernet.py look TAG OUT.jpg  real dev frames with what it says
"""
import argparse, json, math, os, queue, sys, threading, time
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import cv2, numpy as np, torch, torch.nn as nn, torch.nn.functional as F
import clips
from ballnet import cbr, Res, fuse
from shards import names
from train import again, leave

D = clips.R + 'vision/data/render/corners-v1'
RUNS = clips.T + 'runs/'
W, H = 960, 544


class CornerNet(nn.Module):
    """uint8 BGR [B, 3, 544, 960] -> 44 heats at stride 4. Five levels: which corner it is can only be told from the whole HIVE"""

    def __init__(s, w=(32, 48, 64, 96, 128), n=(1, 1, 2, 2, 4), out=44):
        super().__init__()
        k = len(w)
        s.stem = cbr(48 + 4, w[0])
        s.e = nn.ModuleList([nn.Sequential(*[Res(w[i]) for _ in range(n[i])]) for i in range(k)])
        s.d = nn.ModuleList([cbr(w[i], w[i + 1], 3, 2) for i in range(k - 1)])
        s.u = nn.ModuleList([nn.Conv2d(w[i + 1], w[i], 1) for i in range(k - 1)])
        s.m = nn.ModuleList([Res(w[i]) for i in range(k - 1)])
        s.h = nn.Sequential(cbr(w[0], w[1]), nn.Conv2d(w[1], out, 1))
        s.h[-1].bias.data.fill_(-6.)
        s.h[-1].weight.data.mul_(.1)

    def level(s, x):
        x = x.float() / 255
        m = x.mean((2, 3), True)
        a = m.mean(1, True)
        sd = ((x - a) ** 2).mean((1, 2, 3), True).sqrt().clamp(min=.03)
        return ((x - a) / sd).clamp(-5, 5), torch.cat([(m - a) / sd, torch.log(sd) + 1.5], 1)

    def body(s, x, flat):
        x = F.pixel_unshuffle(x, 4)
        x = s.stem(torch.cat([x, flat.expand(-1, -1, x.shape[2], x.shape[3])], 1))
        k = []
        for i in range(len(s.e)):
            x = s.e[i](x)
            if i < len(s.d):
                k.append(x)
                # 17 rows at stride 32: one more at the bottom makes the last halving even
                x = s.d[i](x)
        for i in reversed(range(len(s.d))):
            u = F.interpolate(s.u[i](x), scale_factor=2.0, mode='nearest')
            x = s.m[i](k[i] + u[:, :, :k[i].shape[2], :k[i].shape[3]])
        return s.h(x)

    def forward(s, x):
        with torch.autocast(x.device.type, enabled=False):
            z = s.level(x)
        return s.body(*z)


def peaks(o):
    """(B, 44, 3): x, y in px of the 960 x 544 picture, p. The top cell and a parabola through the logs of its neighbours"""
    B, C, h, w = o.shape
    s = F.pad(o.float().sigmoid().clamp(1e-6), (1, 1, 1, 1), value=1e-6)
    v, i = o.float().flatten(2).max(2)
    y, x = i // w, i % w
    b, c = torch.arange(B, device=o.device)[:, None], torch.arange(C, device=o.device)[None]
    L = torch.log(s)
    g = lambda dy, dx: L[b, c, y + 1 + dy, x + 1 + dx]
    m = g(0, 0)
    f = lambda a, z: ((a - z) / (2 * (a - 2 * m + z)).clamp(max=-1e-4)).clamp(-.5, .5) * 1.
    dx, dy = f(g(0, -1), g(0, 1)), f(g(-1, 0), g(1, 0))
    return torch.stack([(x + .5 + dx) * 4, (y + .5 + dy) * 4, v.sigmoid()], -1)


class Views:
    def __init__(s, tag, B, seed=0, once=False):
        s.B, s.tag, s.rng, s.once = B, tag, np.random.default_rng(seed), once
        s.got, s.S = set(), []
        s.look()
        if not once:
            s.q, s.err = queue.Queue(6), None
            for _ in range(2):
                threading.Thread(target=s.loop, daemon=True).start()

    def look(s):
        for f in names(D if s.tag == 'train' else clips.T + 'corners-val', s.tag):
            if f not in s.got:
                s.got.add(f)
                z = np.load(f + '.npz')
                s.S.append((np.memmap(f + '.bin', 'u1', 'r'), z['off'], z['pts'], z['cam']))

    def read(s, k, i):
        b, off, pts, cam = s.S[k]
        o, n = off[i]
        return cv2.imdecode(np.asarray(b[o:o + n]), 1), pts[i]

    def loop(s):
        rng = np.random.default_rng(s.rng.integers(1 << 40))
        n = 0
        try:
            while True:
                w = np.array([len(q[1]) for q in s.S], float)
                X, P = np.zeros((s.B, H, W, 3), np.uint8), np.zeros((s.B, 44, 4), np.float32)
                for b in range(s.B):
                    k = rng.choice(len(w), p=w / w.sum())
                    im, p = s.read(k, int(rng.integers(w[k])))
                    X[b], P[b] = im, p
                s.q.put((X, P))
                n += 1
                if n % 300 == 0:
                    s.look()
        except Exception as e:
            s.err = e
            s.q.put(None)

    def get(s):
        z = s.q.get()
        if z is None:
            raise s.err
        return z


def augment(x, p, rng):
    """small shifts, zooms and turns, light and colour of another camera, something in front"""
    B = len(x)
    dev = x.device
    u = lambda *s, a=0., b=1.: torch.rand(*s, device=dev) * (b - a) + a
    x = x.permute(0, 3, 1, 2).float() / 255
    sc, th = torch.exp(u(B, a=-.25, b=.25)), u(B, a=-.07, b=.07)
    t = torch.stack([u(B, a=-.12, b=.12) * W, u(B, a=-.12, b=.12) * H], -1)
    on = (u(B) < .6).float()
    sc, th, t = 1 + (sc - 1) * on, th * on, t * on[:, None]
    R = torch.stack([torch.stack([th.cos(), -th.sin()], -1), torch.stack([th.sin(), th.cos()], -1)], 1) * sc[:, None, None]
    c = torch.tensor([W / 2, H / 2], device=dev)
    q = ((p[..., :2] - c) @ R.transpose(1, 2)) + c + t[:, None]
    inv = torch.linalg.inv(R)
    g = F.affine_grid(torch.eye(2, 3, device=dev).expand(B, 2, 3), (B, 3, H, W), align_corners=False)
    g = ((g * c - t[:, None, None]).view(B, -1, 2) @ inv.transpose(1, 2)).view(B, H, W, 2) / c
    x = F.grid_sample(x, g, align_corners=False, padding_mode='reflection')
    seen = p[..., 2].clone()
    out = (q[..., 0] < 2) | (q[..., 0] > W - 2) | (q[..., 1] < 2) | (q[..., 1] > H - 2)
    # a mirror image at the border would be a second HIVE: black there instead
    m = (g.abs() > 1).any(-1)[:, None]
    x = torch.where(m, x.mean((2, 3), True), x)
    seen[out] = -1
    # patches in front
    yy, xx = torch.meshgrid(torch.arange(H, device=dev), torch.arange(W, device=dev), indexing='ij')
    for _ in range(2):
        a = u(B) < .3
        cx, cy, w, h = u(B) * W, u(B) * H, u(B, a=15, b=130), u(B, a=30, b=260)
        k = a[:, None, None] & ((xx - cx[:, None, None]).abs() < w[:, None, None] / 2) & ((yy - cy[:, None, None]).abs() < h[:, None, None] / 2)
        tex = x[torch.randperm(B, device=dev)].flip(3) * u(B, 3, 1, 1, a=.4, b=1.3)
        x = torch.where(k[:, None], tex, x)
        hid = a[:, None] & ((q[..., 0] - cx[:, None]).abs() < w[:, None] / 2 + 3) & ((q[..., 1] - cy[:, None]).abs() < h[:, None] / 2 + 3)
        seen[hid & (seen > 0)] = 0
    x = x.clamp(1e-4, 1) ** torch.exp(u(B, 1, 1, 1, a=-.4, b=.4)) * u(B, 1, 1, 1, a=.55, b=1.25) * (1 + (u(B, 3, 1, 1) - .5) * .25)
    if rng.random() < .3:
        x = F.avg_pool2d(F.pad(x, (1, 1, 1, 1), 'replicate'), 3, 1)
    x = x + torch.randn_like(x) * u(B, 1, 1, 1, b=.03)
    return (x.clamp(0, 1) * 255).round().byte(), q, seen


def loss_fn(o, q, seen):
    B, C, h, w = o.shape
    yy, xx = torch.meshgrid(torch.arange(h, device=o.device) + .5, torch.arange(w, device=o.device) + .5, indexing='ij')
    d2 = (xx - q[..., 0, None, None] / 4) ** 2 + (yy - q[..., 1, None, None] / 4) ** 2
    t = torch.exp(-d2 / (2 * 1.3 ** 2)) * (seen > 0)[..., None, None]
    # hidden ones: no opinion near their place
    wt = 1 - ((d2 < 25) & (seen == 0)[..., None, None]).float()
    s = o.sigmoid()
    l = F.binary_cross_entropy_with_logits(o, t, reduction='none') * (t - s).abs() ** 2 * wt
    return l.sum() / (seen > 0).sum().clamp(1)


def train(a):
    torch.set_num_threads(2)
    torch.backends.cudnn.benchmark = True
    torch.manual_seed(a.seed)
    d = RUNS + a.tag + '/'
    os.makedirs(d, exist_ok=True)
    m = CornerNet().cuda().to(memory_format=torch.channels_last)
    if a.init:
        m.load_state_dict(torch.load(a.init, weights_only=True))
    opt = torch.optim.AdamW(m.parameters(), a.lr, weight_decay=.02)
    ema, i = {k: v.detach().clone() for k, v in m.state_dict().items()}, 0
    if os.path.exists(d + 'ck.pt'):
        z = torch.load(d + 'ck.pt', weights_only=True)
        m.load_state_dict(z['m'])
        opt.load_state_dict(z['o'])
        ema, i = z['e'], z['i']
    st, rng = Views('train', a.batch, a.seed + i), np.random.default_rng(a.seed + i)
    t0, i0, run = time.time(), i, None
    while i < a.steps:
        for g in opt.param_groups:
            g['lr'] = a.lr * min(1, (i + 1) / 300) * (.02 + .98 * .5 * (1 + math.cos(math.pi * i / a.steps)))
        X, P = st.get()

        def go():
            with torch.no_grad():
                x, q, seen = augment(torch.from_numpy(X).cuda(), torch.from_numpy(P).cuda(), rng)
            opt.zero_grad(set_to_none=True)
            with torch.autocast('cuda', torch.bfloat16):
                o = m(x)
            L = loss_fn(o.float(), q, seen)
            L.backward()
            return L

        L = again(go)
        if torch.isfinite(torch.nn.utils.clip_grad_norm_(m.parameters(), 5.)):
            opt.step()
        dc = min(.999, (i + 1) / (i + 10))
        with torch.no_grad():
            for k, v in m.state_dict().items():
                ema[k].lerp_(v, 1 - dc) if v.dtype.is_floating_point else ema[k].copy_(v)
        i += 1
        if i % 20 == 0 and os.path.exists(d + 'STOP'):      # a file ends it: stopping the shell leaves the trainer running
            os._exit(0)
        if i % 20 == 0:
            run = L.item() if run is None else .9 * run + .1 * L.item()
        if i % 200 == 0:
            print('%6d %5.0fs %.0f ms/step loss %.3f, %d views, mem %.1f GB' % (i, time.time() - t0, 1000 * (time.time() - t0) / (i - i0), run, sum(len(q[1]) for q in st.S), torch.cuda.max_memory_reserved() / 2 ** 30), flush=True)
        if i % 200 == 0 or i == a.steps:
            for f, v in (('ck', dict(m=m.state_dict(), o=opt.state_dict(), e=ema, i=i)), ('ema', ema)):
                torch.save(v, d + f + '.tmp')
                os.replace(d + f + '.tmp', d + f + '.pt')
    print('done', i)


def load(tag, dev='cuda'):
    m = CornerNet().to(dev).eval()
    m.load_state_dict(torch.load(RUNS + tag + '/ema.pt', weights_only=True, map_location=dev))
    return m


def test(tag, n=400):
    m, v = load(tag), Views('val', 1, once=True)
    E, wrong, seen, said, L = [], 0, 0, 0, {}
    todo = [(k, i) for k, q in enumerate(v.S) for i in range(len(q[1]))][:n]
    for k, i in todo:
        im, p = v.read(k, i)
        with torch.no_grad(), torch.autocast('cuda', torch.bfloat16):
            q = peaks(m(torch.from_numpy(im).cuda().permute(2, 0, 1)[None]))[0].cpu().numpy()
        e = np.hypot(*(q[:, :2] - p[:, :2]).T) * 2
        on, vis = q[:, 2] > .3, p[:, 2] > 0
        E += e[on & vis].tolist()
        said += int(on.sum())
        wrong += int((on & (e > 20)).sum())
        seen += int(vis.sum())
        good = int((on & vis & (e < 12)).sum())
        L.setdefault(int(v.S[k][3][i][21]), []).append((good, int(vis.sum()), good >= 8 or vis.sum() < 8))
    E = np.array(E)
    print('%s: %d views, %d corners to see: found (p > .3, within 12 px) %.3f; median error %.2f px, p90 %.2f; %.3f of %d answers more than 20 px off; views with 8 right ones where 8 can be seen %.3f' % (
        tag, len(todo), seen, (E < 12).sum() / seen, np.median(E), np.percentile(E, 90), wrong / max(1, said), said, np.mean([q[2] for z in L.values() for q in z])))
    print('  by light', {k: round(sum(q[0] for q in z) / max(1, sum(q[1] for q in z)), 3) for k, z in sorted(L.items())})


def export(tag):
    import hashlib, onnxruntime as ort
    from export import OUT, C_TRASH

    class Half(nn.Module):
        def __init__(s, m, half):
            super().__init__()
            s.m, s.half = m, half

        def forward(s, bgr):
            z = s.m.level(bgr)
            return s.m.body(*[q.half() for q in z] if s.half else z).float().sigmoid()

    m = fuse(load(tag, 'cpu'))
    x = torch.randint(0, 255, (1, 3, H, W), dtype=torch.uint8)
    for half, path in ((False, C_TRASH + 'corners_fp32.onnx'), (True, OUT + 'corners.onnx')):
        n = Half(m.half() if half else m, half)
        torch.onnx.export(n, (x,), path, input_names=['bgr'], output_names=['heat'], opset_version=17, dynamo=False)
    a, b = (ort.InferenceSession(p, providers=['CPUExecutionProvider']) for p in (C_TRASH + 'corners_fp32.onnx', OUT + 'corners.onnx'))
    v, d = Views('val', 1, once=True), 0
    for i in range(6):
        z = v.read(0, i)[0].transpose(2, 0, 1)[None]
        d = max(d, float(np.abs(a.run(None, {'bgr': z})[0] - b.run(None, {'bgr': z})[0]).max()))
    c = json.load(open(OUT + 'card.json'))
    c['files']['corners'] = 'corners.onnx'
    c['sha256']['corners.onnx'] = hashlib.sha256(open(OUT + 'corners.onnx', 'rb').read()).hexdigest()
    c['corners'] = dict(name=tag, input='bgr uint8 [1,3,544,960]: the 1920 x 1080 picture halved (INTER_AREA), 4 rows of its last line repeated below', output='heat float32 [1,44,136,240], p of each corner; order geom.corners44',
                        fp16_against_fp32_p_max=round(d, 4), data='path-traced views only, CC0 rooms')
    json.dump(c, open(OUT + 'card.json', 'w'), indent=1)
    print('p differs at most', d)


def look(tag, out):
    from evaluate import dev
    m = load(tag)
    S, last = [], None
    for d, z in dev():
        if d['clip'] == last:
            continue
        last = d['clip']
        im = clips.rgb(clips.unpack(np.asarray(z[2])))
        k = min(960 / im.shape[1], 540 / im.shape[0])
        s = cv2.resize(im, None, fx=k, fy=k, interpolation=cv2.INTER_AREA)
        b = np.zeros((544, 960, 3), np.uint8)
        b[:s.shape[0], :s.shape[1]] = s
        with torch.no_grad(), torch.autocast('cuda', torch.bfloat16):
            q = peaks(m(torch.from_numpy(b).cuda().permute(2, 0, 1)[None]))[0].cpu().numpy()
        for r in range(8):
            c = [(60, 60, 255), (0, 160, 255), (255, 80, 0), (255, 220, 0)][r // 2]
            P = q[r * 5:r * 5 + 5]
            for j in range(5):
                if P[j, 2] > .3:
                    cv2.circle(b, (int(P[j, 0]), int(P[j, 1])), 4, c, 2 if r % 2 == 0 else 1, cv2.LINE_AA)
                    if P[(j + 1) % 5, 2] > .3:
                        cv2.line(b, tuple(int(t) for t in P[j, :2]), tuple(int(t) for t in P[(j + 1) % 5, :2]), c, 1, cv2.LINE_AA)
        for j in range(40, 44):
            if q[j, 2] > .3:
                cv2.drawMarker(b, (int(q[j, 0]), int(q[j, 1])), (0, 255, 0), cv2.MARKER_CROSS, 12, 2)
        cv2.putText(b, d['clip'][:11], (6, 20), 0, .6, (0, 255, 0), 1)
        S.append(cv2.resize(b, (640, 363)))
    S += [np.zeros_like(S[0])] * (-len(S) % 3)
    cv2.imwrite(out, np.vstack([np.hstack(S[i:i + 3]) for i in range(0, len(S), 3)]))


def leave(*e):
    """out of memory in CUDA breaks the process for good, and even os._exit hangs in the driver: end it hard, go.sh starts it again from the checkpoint"""
    import ctypes, traceback
    traceback.print_exception(*e)
    sys.stdout.flush()
    sys.stderr.flush()
    k = ctypes.WinDLL('kernel32')
    k.GetCurrentProcess.restype = ctypes.c_void_p
    k.TerminateProcess(ctypes.c_void_p(k.GetCurrentProcess()), 3)


if __name__ == '__main__':
    sys.excepthook = leave
    clips.low()
    p = argparse.ArgumentParser()
    p.add_argument('what')
    p.add_argument('tag')
    p.add_argument('out', nargs='?')
    p.add_argument('--steps', type=int, default=40000)
    p.add_argument('--batch', type=int, default=8)
    p.add_argument('--lr', type=float, default=2e-3)
    p.add_argument('--seed', type=int, default=0)
    p.add_argument('--init', default='')
    a = p.parse_args()
    dict(train=lambda: train(a), test=lambda: test(a.tag), export=lambda: export(a.tag), look=lambda: look(a.tag, a.out))[a.what]()
