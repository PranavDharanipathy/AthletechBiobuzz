"""StreakNet S trainer.

    python -I train.py TAG --steps 30000 --mix pano=.5,labelled=.12,looks=.06,scenes=.12,wild=.2 [--init other.pt] [--seed 0] ...

runs/TAG: args.json, log.txt, ck.pt (everything to go on, every 500 steps), ema.pt (weights to use). Started again it goes on.
"""
import argparse, json, math, os, sys, time
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import numpy as np, torch, torch.nn.functional as F
import clips
from data import Feed, Rendered
from maker import Maker, PAD, M
from ballnet import *

RUNS = clips.T + 'runs/'


def arguments():
    a = argparse.ArgumentParser()
    a.add_argument('tag')
    a.add_argument('--steps', type=int, default=30000)
    a.add_argument('--batch', type=int, default=64)
    a.add_argument('--crop', type=int, default=256)
    a.add_argument('--lr', type=float, default=2e-3)
    a.add_argument('--seed', type=int, default=0)
    a.add_argument('--mix', default='pano=.5,labelled=.12,looks=.06,scenes=.12,wild=.2')
    a.add_argument('--init', default='')
    a.add_argument('--reuse', type=float, default=8, help='how often a made crop is shown')
    a.add_argument('--fast', type=float, default=3.)
    a.add_argument('--size', default='s')
    a.add_argument('--chunk', type=int, default=32)
    a.add_argument('--shards', default='crops-v1', help='folders with their shares: crops-v1:.6+crops-glare:.4')
    a.add_argument('--teacher', default='', help='weights that say where an unlabelled ball may be; without: anything yellow that moves')
    a.add_argument('--wob', type=float, default=1.)
    a.add_argument('--neg', type=float, default=2.)
    a.add_argument('--maker', default='', help='json of Maker settings')
    a.add_argument('--keep', default='', help='weights whose fly and rest maps stay the target on every picture without glare')
    a.add_argument('--keepw', type=float, default=2.)
    a.add_argument('--stop', type=int, default=0, help='leave the schedule early at this step')
    return a.parse_args()


def unknown(x, L):
    """real frames as they came, 0..1 YCbCr (B, 3, 3, m, m) -> (B, m, m) bool pairs: flying / resting ball possible but nobody checked"""
    y, cb = x[:, :, 0], x[:, 1, 1]
    y = F.avg_pool2d(y, 3, 1, 1)
    d = torch.minimum((y[:, 1] - y[:, 0]).abs(), (y[:, 1] - y[:, 2]).abs())
    d2 = torch.maximum((y[:, 1] - y[:, 0]).abs(), (y[:, 1] - y[:, 2]).abs())
    grow = lambda q, k: F.max_pool2d(q[:, None].float(), k, 1, k // 2)[:, 0]
    move = grow((d > .018) | (d2 > .06), 13) > 0
    # paler than this is a ball only in a washed out hall: those pictures have a grey average and get no benefit of the doubt
    yel = grow(cb < .5 - .02, 9) > 0
    return move & yel, yel


def targets(l, L, unk, H):
    """l from the maker, L real boxes (B, n, 5) already shifted, unk (B, 2, H, H) cells to leave out"""
    dev = l['p'].device
    g = torch.arange(H, device=dev) + .5
    yy, xx = torch.meshgrid(g, g, indexing='ij')
    p = l['p'] / STRIDE
    d2 = (xx - p[..., 0, None, None]) ** 2 + (yy - p[..., 1, None, None]) ** 2
    k = l['kind']
    bump = torch.exp(-d2 / (2 * .81))
    near = d2 < ((l['r'] / STRIDE).clamp(1.5)[..., None, None] + 1.5) ** 2
    T, W = [], []
    lp = L[..., :2] / STRIDE
    hw = L[..., 2:4] / STRIDE / 2
    lk = L[..., 4]
    ld2 = (xx - lp[..., 0, None, None]) ** 2 + (yy - lp[..., 1, None, None]) ** 2
    inb = ((xx - lp[..., 0, None, None]).abs() < hw[..., 0, None, None] + 1) & ((yy - lp[..., 1, None, None]).abs() < hw[..., 1, None, None] + 1)
    lb = torch.exp(-ld2 / (2 * .81))
    for c, kind in ((0, 1), (1, 2)):
        t = (bump * (k == kind)[..., None, None]).amax(1)
        w = (~unk[:, c]).float()
        look = (near & (k == 4)[..., None, None]).any(1)
        w = torch.where(look, torch.full_like(w, 2.), w)
        w = torch.where((near & (k == 3)[..., None, None]).any(1), torch.zeros_like(w), w)
        if c == 0:
            w = torch.where((inb & (lk == 4)[..., None, None]).any(1), torch.full_like(w, 3.), w)
            w = torch.where((inb & (lk == 3)[..., None, None]).any(1), torch.zeros_like(w), w)
            # a checked ball: its box centre is good to 2-3 px, so only the middle and the outside count
            ball = (lk == 1)[..., None, None]
            ring = (inb & ball).any(1) & (t < .1)
            w = torch.where(ring, torch.zeros_like(w), w)
            hit = ((ld2 < 1.1) & ball).any(1)
            t = torch.maximum(t, (lb * ball).amax(1))
            w = torch.where(hit, torch.full_like(w, 1.5), w)
        w = torch.where(t > .3, w.clamp(min=1.), w)
        T.append(t)
        W.append(w)
    return torch.stack(T, 1), torch.stack(W, 1), d2


def loss_fn(o, l, L, unk, a):
    B, _, H, _ = o.shape
    t, w, d2 = targets(l, L, unk, H)
    k = l['kind']
    good = (k == 1) | (k == 2)
    fast = (l['speed'] > 4)
    if a.fast != 1:
        w = w.clone()
        f = ((d2 < 6) & (fast & (k == 1))[..., None, None]).any(1)
        w[:, 0] = torch.where(f, w[:, 0] * a.fast, w[:, 0])
    h = o[:, [FLY, REST]]
    s = h.sigmoid()
    hl = F.binary_cross_entropy_with_logits(h, t, reduction='none') * (t - s).abs() ** 2 * w
    n1 = ((k == 1).sum() + (L[..., 4] == 1).sum()).clamp(4)
    out = dict(fly=hl[:, 0].sum() / n1 * 2, rest=hl[:, 1].sum() / (k == 2).sum().clamp(4) * .7)
    m, j = torch.where((d2 < 1.6 ** 2) & good[..., None, None], d2, torch.full_like(d2, 99.)).min(1)
    b, y, x = torch.where(m < 90)
    j = j[b, y, x]
    q = o[b, :, y, x]
    c = torch.stack([x + .5, y + .5], -1)
    e = ((c + q[:, [DX, DY]]) * STRIDE - l['p'][b, j]).norm(dim=-1)
    out['centre'] = e.clamp(max=20).mean() * .4
    out['rad'] = F.smooth_l1_loss(q[:, LRAD], torch.log(l['r'][b, j]), beta=.1) * .7
    out['vis'] = F.binary_cross_entropy_with_logits(q[:, VIS], l['vis'][b, j].clamp(0, 1)) * .2
    return out


def keep_fn(o, o0, l):
    """ordinary light: stay with what the old net said (soft focal cross entropy)"""
    on = l['old'][:, None, None, None]
    h, s0 = o[:, [FLY, REST]], o0[:, [FLY, REST]].sigmoid()
    q = F.binary_cross_entropy_with_logits(h, s0, reduction='none') * (h.sigmoid() - s0).abs() ** 2 * on
    return q.sum() / ((l['kind'] == 1) & (l['old'][:, None] > 0)).sum().clamp(4)


def turn(x, l, L, unk, k):
    c = x.shape[-1]
    l = dict(l)
    p, L = l['p'], L.clone()
    if k & 1:
        x, unk, p = x.flip(3), unk.flip(3), torch.stack([c - p[..., 0], p[..., 1]], -1)
        L[..., 0] = c - L[..., 0]
    if k & 2:
        x, unk, p = x.flip(2), unk.flip(2), torch.stack([p[..., 0], c - p[..., 1]], -1)
        L[..., 1] = c - L[..., 1]
    if k & 4:
        x, unk, p = x.transpose(2, 3), unk.transpose(2, 3), p.flip(-1)
        L = L[..., [1, 0, 3, 2, 4]]
    l.update(p=p)
    return x, l, L, unk


def again(f, *q):
    """others use the GPU too: when it is full, let go of what is cached and try again"""
    for k in range(300):
        try:
            return f(*q)
        except (torch.OutOfMemoryError, torch.AcceleratorError) as e:
            if 'memory' not in str(e):
                raise
        try:
            torch.cuda.empty_cache()
        except torch.AcceleratorError as e:
            leave(type(e), e, e.__traceback__)
        time.sleep(1 + k % 5)
    raise RuntimeError('the GPU stayed full')


class Stream:
    """a pool of made crops on the GPU: every few steps some new ones go in; a batch is drawn, turned or mirrored"""

    def __init__(s, a, chunk=32, pool=640):
        mix = {k: float(v) for k, v in (q.split('=') for q in a.mix.split(','))}
        t = sum(mix.values())
        mix = {k: v / t for k, v in mix.items()}
        s.g = Maker(a.crop, a.seed * 100 + 7)
        for k, v in (json.loads(a.maker) if a.maker else {}).items():
            setattr(s.g, k, v)
        s.t = None
        if a.teacher:
            s.t = StreakNet().cuda().eval().to(memory_format=torch.channels_last)
            s.t.load_state_dict(torch.load(a.teacher, weights_only=True))
        s.share = mix.pop('render', 0)
        q = [(f + ':1').split(':')[:2] for f in a.shards.split('+')]
        s.r = [(Rendered(clips.R + 'vision/data/render/' + f, chunk, a.crop, M, a.seed + 29 + i), float(w), 'glare' in f) for i, (f, w) in enumerate(q)] if s.share else None
        s.f = Feed(chunk, a.crop + PAD, mix, a.seed + 17)
        s.a, s.n, s.pool, s.rng = a, pool, None, np.random.default_rng(a.seed + 3)

    def fresh(s):
        if s.r is None or s.rng.random() > s.share:
            return s.make()
        w = np.array([q[1] for q in s.r])
        r, _, glare = s.r[s.rng.choice(len(w), p=w / w.sum())]
        x, l, L = r.get()
        l = {k: torch.from_numpy(v).cuda() for k, v in l.items()}
        H = s.a.crop // STRIDE
        return dict(l, old=torch.full((len(x),), 0. if glare else 1., device='cuda'), x=torch.from_numpy(x).cuda(), L=torch.from_numpy(L).cuda(), unk=torch.zeros(len(x), 2, H, H, dtype=torch.bool, device='cuda'))

    @torch.no_grad()
    def make(s):
        Y, C, P, real, L, ts, paste = (torch.from_numpy(q).cuda(non_blocking=True) for q in s.f.get())
        y, c = Y.float()[:, :, None] / 255, C.float() / 255
        c = c.repeat_interleave(2, 3).repeat_interleave(2, 4)
        x = torch.cat([y, c], 2)
        cb, cr = c[:, :, :1] - .5, c[:, :, 1:] - .5
        rgb = torch.cat([y + 1.402 * cr, y - .344136 * cb - .714136 * cr, y + 1.772 * cb], 2).clamp(0, 1)
        rgb = torch.where(real[:, None, None, None, None], rgb, P.permute(0, 3, 1, 2)[:, None].float() / 255)
        z, l = s.g.render(rgb ** 2.2, real, paste, ts)
        fu, ru = unknown(x, L)
        unk = torch.stack([fu & real[:, None, None], ru & real[:, None, None]], 1).float()
        i = torch.arange(len(x), device='cuda')[:, None, None]
        rr = torch.arange(s.a.crop, device='cuda')
        o = l['shift']
        unk = unk.permute(0, 2, 3, 1)[i, (o[:, 1, None] + rr)[:, :, None], (o[:, 0, None] + rr)[:, None, :]].permute(0, 3, 1, 2)
        unk = F.max_pool2d(unk, STRIDE) > 0
        if s.t is not None:
            v = x.flatten(1, 2)[i[..., None], torch.arange(9, device='cuda')[None, :, None, None], (o[:, 1, None] + rr)[:, None, :, None], (o[:, 0, None] + rr)[:, None, None, :]]
            with torch.autocast('cuda', torch.bfloat16):
                q = s.t(*split(v))[:, FLY].float().sigmoid()
            unk[:, 0] = (F.max_pool2d(q[:, None], 7, 1, 3)[:, 0] > .15) & real[:, None, None]
        L[..., :2] -= o[:, None].float()
        s.last = l
        old = (l['glare'] == 0).float()
        l = {k: l[k] for k in ('kind', 'p', 'r', 'vis', 'speed')}
        return dict(l, old=old, x=(z * 255).round().byte(), L=L, unk=unk)

    def __iter__(s):
        rng = np.random.default_rng(s.a.seed + 5)
        at, i = 0, 0
        while True:
            if s.pool is None:
                q = [again(s.fresh) for _ in range(s.n // s.f.B)]
                s.pool = {k: torch.cat([z[k] for z in q]) for k in q[0]}
            elif i % max(1, round(s.a.reuse * s.f.B / s.a.batch)) == 0:
                for k, v in again(s.fresh).items():
                    s.pool[k][at:at + s.f.B] = v
                at = (at + s.f.B) % s.n
            i += 1
            j = torch.from_numpy(rng.permutation(s.n)[:s.a.batch]).cuda()
            l = {k: v[j] for k, v in s.pool.items()}
            yield turn(l.pop('x').float() / 255, l, l.pop('L'), l.pop('unk'), int(rng.integers(8)))


def main():
    a = arguments()
    clips.low()
    torch.set_num_threads(2)
    torch.backends.cudnn.benchmark = True
    torch.manual_seed(a.seed)
    d = RUNS + a.tag + '/'
    os.makedirs(d, exist_ok=True)
    json.dump(vars(a), open(d + 'args.json', 'w'), indent=1)
    log = open(d + 'log.txt', 'a')

    def say(*q):
        print(*q, flush=True)
        print(*q, file=log, flush=True)

    m = again(StreakNet(a.size).cuda).to(memory_format=torch.channels_last)
    if a.init:
        m.load_state_dict(torch.load(a.init, weights_only=True))
    m0 = None
    if a.keep:
        m0 = StreakNet(a.size).cuda().eval().to(memory_format=torch.channels_last)
        m0.load_state_dict(torch.load(a.keep, weights_only=True))
    opt = torch.optim.AdamW(m.parameters(), a.lr, weight_decay=.02)
    ema = {k: v.detach().clone() for k, v in m.state_dict().items()}
    i = 0
    if os.path.exists(d + 'ck.pt'):
        z = torch.load(d + 'ck.pt', weights_only=True)
        m.load_state_dict(z['m'])
        opt.load_state_dict(z['o'])
        ema, i = z['e'], z['i']
        a.seed += 1000 + i      # new pictures, not the same ones again
        say('goes on at', i)
    st, t0, i0, run = iter(Stream(a, a.chunk)), time.time(), i, {}
    end = a.stop or a.steps
    while i < end:
        lr = a.lr * min(1, (i + 1) / 300) * (.02 + .98 * .5 * (1 + math.cos(math.pi * i / a.steps)))
        for q in opt.param_groups:
            q['lr'] = lr
        x, l, L, unk = next(st)

        def go():
            opt.zero_grad(set_to_none=True)
            with torch.autocast('cuda', torch.bfloat16):
                wob = torch.randn(len(x), 4, device='cuda') * torch.tensor([.25, .2, .15 / 8, .15 / 8], device='cuda') * a.wob
                o = m(*split(x), wob)
            p = loss_fn(o.float(), l, L, unk, a)
            if m0 is not None:
                with torch.no_grad(), torch.autocast('cuda', torch.bfloat16):
                    o0 = m0(*split(x))
                p['keep'] = keep_fn(o.float(), o0.float(), l) * a.keepw
            sum(p.values()).backward()
            return p

        p = again(go)
        gn = torch.nn.utils.clip_grad_norm_(m.parameters(), 5.)
        if torch.isfinite(gn):
            opt.step()
        dc = min(.999, (i + 1) / (i + 10))
        with torch.no_grad():
            for k, v in m.state_dict().items():
                if v.dtype.is_floating_point:
                    ema[k].lerp_(v, 1 - dc)
                else:
                    ema[k].copy_(v)
        i += 1
        if i % 20 == 0 and os.path.exists(d + 'STOP'):      # a file ends it: stopping the shell leaves the trainer running
            os._exit(0)
        if i % 20 == 0:
            for k, v in p.items():
                run[k] = .9 * run.get(k, v.item()) + .1 * v.item()
        if i % 200 == 0:
            say('%6d %5.0fs %.0f ms/step  %s  mem %.1f GB' % (i, time.time() - t0, 1000 * (time.time() - t0) / (i - i0), ' '.join('%s %.3f' % q for q in run.items()), torch.cuda.max_memory_reserved() / 2 ** 30))
        if i % 200 == 0 or i == end:
            torch.save(dict(m=m.state_dict(), o=opt.state_dict(), e=ema, i=i), d + 'ck.tmp')
            os.replace(d + 'ck.tmp', d + 'ck.pt')
            torch.save(ema, d + 'ema.tmp')
            os.replace(d + 'ema.tmp', d + 'ema.pt')
            if i % 5000 == 0:
                torch.save(ema, d + 'ema_%d.pt' % i)
    say('done', i)
    os._exit(0)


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
    main()
