"""the 2D ball maker: POLLEN thrown over real backgrounds, in linear light, through a made-up webcam. Everything on the GPU.

render(bg, ...) takes linear RGB frames (B, 3, 3, m, m) and gives YCbCr (B, 9, c, c) in 0..1 plus labels.
label kinds: 0 none, 1 flying, 2 resting, 3 don't care, 4 not POLLEN (NECTAR and others)
"""
import math
import torch, torch.nn.functional as F

M = 6      # balls a picture
PAD = 16   # room to shift the JPEG grid
NEC = 3.6 / 2.8


def sprites(n=128, s=64, dev='cuda'):
    """holed plastic balls: shade, alpha, square covers 2.3 radii"""
    g = (torch.arange(s, device=dev) + .5) / s * 2.3 - 1.15
    y, x = torch.meshgrid(g, g, indexing='ij')
    r2 = x * x + y * y
    z = (1 - r2).clamp(0).sqrt()
    nrm = torch.stack([x, y, z], -1)
    k = 26
    i = torch.arange(k, device=dev) + .5
    ph, th = torch.acos(1 - 2 * i / k), math.pi * (1 + 5 ** .5) * i
    h = torch.stack([torch.cos(th) * torch.sin(ph), torch.sin(th) * torch.sin(ph), torch.cos(ph)], -1)
    out = []
    for j in range(n):
        q = torch.linalg.qr(torch.randn(3, 3, device=dev))[0]
        d = (nrm @ (h @ q).T).amax(-1)
        hole = torch.sigmoid((d - .975) * 220) * (0 if j % 8 == 0 else 1)
        li = F.normalize(torch.randn(3, device=dev) * .8 + torch.tensor([0., -1.3, .8], device=dev), dim=0)
        amb = .25 + .5 * torch.rand(1, device=dev)
        sh = amb + (1 - amb) * (nrm @ li).clamp(0) + .3 * torch.rand(1, device=dev) * (nrm @ li).clamp(0) ** 24
        a = torch.sigmoid((1 - r2.sqrt()) * s / 2.3)
        out.append(torch.stack([sh * (1 - .6 * hole) * a, a]))
    return torch.stack(out)


def hsv(h, s, v):
    """OpenCV hue 0..180, display values -> linear rgb"""
    h = (h % 180) / 30
    k = (torch.stack([h + 5, h + 3, h + 1], -1)) % 6
    return (v[..., None] * (1 - s[..., None] * torch.minimum(k, 4 - k).clamp(0, 1))).clamp(0) ** 2.2


def _dct(dev):
    n = torch.arange(8, device=dev).float()
    m = torch.cos((2 * n[None] + 1) * n[:, None] * math.pi / 16) * .5
    m[0] *= .5 ** .5
    return m


QY = [16, 11, 10, 16, 24, 40, 51, 61, 12, 12, 14, 19, 26, 58, 60, 55, 14, 13, 16, 24, 40, 57, 69, 56, 14, 17, 22, 29, 51, 87, 80, 62, 18, 22, 37, 56, 68, 109, 103, 77,
      24, 35, 55, 64, 81, 104, 113, 92, 49, 64, 78, 87, 103, 121, 120, 101, 72, 92, 95, 98, 112, 100, 103, 99]
QC = [17, 18, 24, 47, 99, 99, 99, 99, 18, 21, 26, 66, 99, 99, 99, 99, 24, 26, 56, 99, 99, 99, 99, 99, 47, 66, 99, 99, 99, 99, 99, 99] + [99] * 32


def blocks(x, q, tab, D):
    """x (B, H, W) 0..255, H and W multiples of 8, q quality (B,)"""
    B, H, W = x.shape
    s = torch.where(q < 50, 5000 / q, 200 - 2 * q)
    t = ((tab[None] * s[:, None, None] + 50) / 100).floor().clamp(1, 255)[:, None, None]
    z = (x - 128).view(B, H // 8, 8, W // 8, 8).permute(0, 1, 3, 2, 4)
    z = ((D @ z @ D.T) / t).round() * t
    return (D.T @ z @ D).permute(0, 1, 3, 2, 4).reshape(B, H, W) + 128


class Maker:
    def __init__(s, crop=256, seed=0, dev='cuda'):
        s.c, s.dev = crop, dev
        s.g = torch.Generator(dev).manual_seed(seed)
        s.sp = sprites(dev=dev)
        s.D = _dct(dev)
        s.qy, s.qc = (torch.tensor(q, device=dev).float().view(8, 8) for q in (QY, QC))
        s.m = crop + PAD
        s.levels, s.sigmas = 7., 4.
        s.extras = 0.
        s.rmin = 3.3
        s.glare, s.warm = 0., 0.     # share of the pictures with glare, with lamps left warm
        s.tan, s.wood = 0., None     # share of the painted pictures with wood or a warm wall behind pale balls
        t = torch.arange(s.m, device=dev) + .5
        s.yy, s.xx = torch.meshgrid(t, t, indexing='ij')

    def u(s, *sh, a=0., b=1.):
        return torch.rand(*sh, generator=s.g, device=s.dev) * (b - a) + a

    def lu(s, *sh, a=.1, b=1.):
        return torch.exp(s.u(*sh, a=math.log(a), b=math.log(b)))

    def n(s, *sh):
        return torch.randn(*sh, generator=s.g, device=s.dev)

    def pick(s, B, p):
        return torch.multinomial(torch.tensor(p, device=s.dev).float(), B, True, generator=s.g)

    # ------------------------------------------------ balls

    def streak(s, ctr, hv, r, K=24, la=144, lb=44):
        """N streaks as (N, 2, m, m): shade * alpha, alpha"""
        N, m = len(r), s.m
        L = hv.norm(dim=-1) * 2
        d = torch.where((L > 1e-3)[:, None], hv * 2 / L.clamp(1e-3)[:, None], hv.new_tensor([1., 0.]))
        nn = torch.stack([-d[:, 1], d[:, 0]], -1)
        ea, eb = L / 2 + 1.2 * r, 1.2 * r
        a = ((torch.arange(la, device=s.dev) + .5) / la * 2 - 1)[None] * ea[:, None]
        b = ((torch.arange(lb, device=s.dev) + .5) / lb * 2 - 1)[None] * eb[:, None]
        sk = ((torch.arange(K, device=s.dev) + .5) / K - .5)[None] * L[:, None]
        q = (a[:, None, None, :] - sk[:, :, None, None])[..., None] * d[:, None, None, None] + b[:, None, :, None, None] * nn[:, None, None, None]
        q = q / (1.15 * r[:, None, None, None, None])
        si = torch.randint(0, len(s.sp), (N, 1), generator=s.g, device=s.dev).expand(N, K).clone()
        spin = s.u(N, 1) < .7
        si = torch.where(spin, torch.randint(0, len(s.sp), (N, K), generator=s.g, device=s.dev), si)
        o = F.grid_sample(s.sp[si.reshape(-1)], q.view(N * K, lb, la, 2), align_corners=False).view(N, K, 2, lb, la).mean(1)
        out = 0
        for dx, dy in ((-.25, -.25), (.25, -.25), (-.25, .25), (.25, .25)):
            x, y = s.xx[None] + dx - ctr[:, 0, None, None], s.yy[None] + dy - ctr[:, 1, None, None]
            ga = (x * d[:, 0, None, None] + y * d[:, 1, None, None]) / ea[:, None, None]
            gb = (x * nn[:, 0, None, None] + y * nn[:, 1, None, None]) / eb[:, None, None]
            out = out + F.grid_sample(o, torch.stack([ga, gb], -1), align_corners=False) / 4
        return out

    def plan(s, B, nmax=4, empty=.12):
        """who is where. positions at mid exposure of frame 0, speeds in px a frame"""
        m = s.m
        kind = torch.zeros(B, M, dtype=torch.long, device=s.dev)
        r0 = torch.where(s.u(B) < .15, s.u(B, a=14, b=32), s.lu(B, a=s.rmin, b=19))
        r = r0[:, None] * s.u(B, M, a=.9, b=1.1)
        fast = s.u(B) < .45
        sp = torch.where(fast, s.u(B, a=3.5, b=7.6), s.u(B, a=.25, b=4.)) * r0
        sp = sp.clamp(max=165)
        an = s.u(B) * 2 * math.pi
        own = s.u(B, M)
        # half of the time every ball has its own way, else they fly in a row like a burst
        row = s.u(B) < .5
        an2, sp2 = s.u(B, M) * 2 * math.pi, (s.u(B, M, a=.25, b=7.) * r0[:, None]).clamp(max=165)
        A, S = torch.where(row[:, None], an[:, None] + s.n(B, M) * .06, an2), torch.where(row[:, None], sp[:, None] * s.u(B, M, a=.93, b=1.07), sp2)
        v = torch.stack([S * A.cos(), S * A.sin()], -1)
        p = s.u(B, M, 2) * (m + 4) - 2
        gap = torch.where(s.u(B, 1) < .35, s.u(B, M, a=.9, b=1.3), s.u(B, M, a=1.3, b=6)) * 2 * r0[:, None]
        k = torch.cumsum(gap, 1) - gap[:, :1]
        d = torch.stack([an.cos(), an.sin()], -1)
        side = torch.stack([-d[:, 1], d[:, 0]], -1)[:, None] * (s.n(B, M, 1) * .3 * r0[:, None, None])
        p = torch.where(row[:, None, None], p[:, :1] - d[:, None] * k[..., None] + side, p)
        nb = 1 + s.pick(B, [.52, .22, .14, .12][:nmax])
        nb = torch.where(s.u(B) < empty, torch.zeros_like(nb), nb)
        i = torch.arange(M, device=s.dev)[None]
        kind[i.expand(B, M) < nb[:, None]] = 1
        # resting balls: single or in a heap, in the last slots
        nr = torch.where(s.u(B) < .3, 1 + s.pick(B, [.5, .3, .2]), 0)
        rest = (i >= M - nr[:, None]) & (kind == 0)
        c = s.u(B, 1, 2) * m
        hp = c + s.n(B, M, 2) * 1.6 * r0[:, None, None]
        p = torch.where(rest[..., None], hp, p)
        v = torch.where(rest[..., None], torch.zeros_like(v), v)
        kind[rest] = 2
        # some of them are NECTAR or other balls
        oth = (own < .16) & (kind > 0)
        r = torch.where(oth, r * NEC, r)
        kind[oth] = 4
        # creeping balls count as neither
        acc = torch.stack([torch.zeros_like(r), .31 * r], -1) * (kind != 2)[..., None]
        return dict(kind=kind, p=p, v=v, r=r, acc=acc)

    def colour(s, B, kind):
        """what the paint looks like in white light"""
        h = (27 + s.n(B, 1) * 5.5 + s.n(B, M) * .7).clamp(14, 41)
        sat = s.u(B, 1, a=.6, b=1.).expand(B, M)
        pol = hsv(h, sat, s.u(B, M, a=.88, b=1.))
        w = s.u(B, M)
        ho = torch.where(w < .45, s.n(B, M) * 4 + 177, torch.where(w < .9, s.n(B, M) * 6 + 111, s.u(B, M, a=60, b=160)))
        oth = hsv(ho, s.u(B, M, a=.65, b=1.), s.u(B, M, a=.6, b=1.))
        return torch.where((kind == 4)[..., None], oth, pol)

    def things(s, fr, tex, ts, ex, n=3):
        """moving and still things that aren't balls, many of them yellow"""
        B, m = len(fr), s.m
        for _ in range(n):
            on = (s.u(B) < .4)
            i = on.nonzero()[:, 0]
            if not len(i):
                continue
            N = len(i)
            flat = s.u(N) < .6
            yel = s.u(N) < .5
            col = torch.where(yel[:, None], hsv(s.u(N, a=16, b=38), s.u(N, a=.4, b=1.), s.u(N, a=.5, b=1.)), s.u(N, 3) ** 1.7)
            t = tex[i][:, torch.randperm(3, device=s.dev)] * s.lu(N, 1, 1, 1, a=.5, b=2)
            shade = (.75 + .5 * t.mean(1, True) / t.mean((1, 2, 3), True).clamp(1e-3)).clamp(.4, 1.5)
            t = torch.where(flat[:, None, None, None], col[:, :, None, None] * shade, t)
            ax = s.lu(N, 2, a=4, b=80)
            pw = torch.tensor([2., 3., 8.], device=s.dev)[torch.randint(0, 3, (N,), generator=s.g, device=s.dev)]
            # a round yellow thing of ball size would be a ball
            rnd = ax.amin(1) < 40
            asp = ax.amax(1) / ax.amin(1)
            ax[:, 0] = torch.where(rnd & (asp < 2), ax[:, 1] * s.u(N, a=2., b=6.), ax[:, 0])
            p = s.u(N, 2) * m
            v = s.n(N, 2) * s.lu(N, 1, a=1, b=40) * (s.u(N, 1) < .7)
            ph, w = s.u(N) * math.pi, s.n(N) * .08
            for k in range(3):
                a = 0
                for z in (-.375, -.125, .125, .375):
                    tt = ts[i, k] + z * ex[i]
                    q = p + v * tt[:, None]
                    dx, dy = s.xx[None] - q[:, 0, None, None], s.yy[None] - q[:, 1, None, None]
                    ca, sa = (ph + w * tt).cos()[:, None, None], (ph + w * tt).sin()[:, None, None]
                    e = ((dx * ca + dy * sa) / ax[:, 0, None, None]).abs().clamp(max=9) ** pw[:, None, None] + ((dy * ca - dx * sa) / ax[:, 1, None, None]).abs().clamp(max=9) ** pw[:, None, None]
                    a = a + torch.sigmoid((1 - e) * ax.amin(1)[:, None, None] * .8) / 4
                fr[i, k] = fr[i, k] * (1 - a[:, None]) + a[:, None] * t
        return fr

    def lookalikes(s, fr, ts, ex):
        """what fired falsely on the fit clips: toothed yellow wheels, small yellow bits on a robot, lamps and LEDs, things that pop up for one frame"""
        B, m = len(fr), s.m
        for what in ('wheel', 'bit', 'bit', 'led', 'led'):
            i = (s.u(B) < s.extras).nonzero()[:, 0]
            if not len(i):
                continue
            N = len(i)
            p = s.u(N, 2) * m
            v = s.n(N, 2) * s.lu(N, 1, a=.5, b=25) * (s.u(N, 1) < .8)
            ph, w = s.u(N) * 2 * math.pi, s.n(N) * .6
            R = s.lu(N, a=5, b=30) if what == 'wheel' else s.lu(N, a=2.5, b=14) if what == 'bit' else s.lu(N, a=1.2, b=6)
            yel = hsv(s.u(N, a=14, b=40), s.u(N, a=.6, b=1.), s.u(N, a=.45, b=1.))
            sc = fr[i, 1].mean((1, 2, 3))[:, None].clamp(.03, .6) / .2
            teeth = torch.randint(5, 14, (N,), generator=s.g, device=s.dev).float()
            asp = s.u(N, a=.4, b=1.)
            led = torch.tensor([[.05, 1., .15], [1., .06, .02], [1., .35, .02], [.05, .2, 1.], [1., 1., .9]], device=s.dev)[torch.randint(0, 5, (N,), generator=s.g, device=s.dev)] * s.lu(N, 1, a=1, b=14)
            pop = s.u(N) < .2
            for k in range(3):
                q = p + v * ts[i, k][:, None]
                a, glow = 0, 0
                for z in (-.33, 0, .33):
                    c = q + v * (z * ex[i])[:, None]
                    dx, dy = s.xx[None] - c[:, 0, None, None], s.yy[None] - c[:, 1, None, None]
                    t = (ph + w * (ts[i, k] + z * ex[i]))[:, None, None]
                    x, y = dx * t.cos() + dy * t.sin(), dy * t.cos() - dx * t.sin()
                    r_ = R[:, None, None]
                    if what == 'wheel':
                        y = y / asp[:, None, None]
                        rho, an = torch.hypot(x, y), torch.atan2(y, x)
                        rim = r_ * (.86 + .14 * torch.tanh(3 * torch.cos(an * teeth[:, None, None])))
                        a = a + torch.sigmoid((rim - rho) * 1.5) * torch.sigmoid((rho - .42 * r_) * 1.5) / 3
                    elif what == 'bit':
                        a = a + torch.sigmoid((r_ - x.abs()) * 1.5) * torch.sigmoid((r_ * asp[:, None, None] - y.abs() + .5 * x * (asp[:, None, None] - .5)) * 1.5) / 3
                    else:
                        d2 = x * x + (y / asp[:, None, None]) ** 2
                        glow = glow + (torch.exp(-d2 / (2 * r_ ** 2)) + .08 * torch.exp(-d2 / (2 * (4 * r_) ** 2))) / 3
                on = torch.where(pop & (k != 1), 0., 1.)[:, None, None, None]
                if what == 'led':
                    fr[i, k] = fr[i, k] + on * glow[:, None] * (led * sc.clamp(max=1.5))[:, :, None, None]
                else:
                    fr[i, k] = fr[i, k] * (1 - a[:, None] * on) + on * a[:, None] * (yel * sc * .8)[:, :, None, None]
        return fr

    def glares(s, B, p, r):
        """one kind of glare a picture (0 none): lamps mirrored in clear plastic, a bright window behind, veil and flare, sun stripes, clipped, gloss on the ball.
        light on the room (B, m, m), light on the balls (B, m, m), what lies in front: how much gets through (B), what it adds (B, m, m); gloss, exposure"""
        m, dev = s.m, s.dev
        k = torch.where(s.u(B) < s.glare, 1 + s.pick(B, [.28, .2, .16, .14, .1, .12]), 0)
        room, balls, add = torch.ones(B, m, m, device=dev), torch.ones(B, m, m, device=dev), torch.zeros(B, m, m, device=dev)
        thru, over = torch.ones(B, device=dev), torch.ones(B, device=dev)
        X, Y = s.xx[None], s.yy[None]
        # most of it where the first ball is: that is the case that matters
        c0 = torch.where((s.u(B, 1) < .75), p + s.n(B, 2) * r[:, None], s.u(B, 2) * m)
        i = (k == 1).nonzero()[:, 0]
        if len(i):
            N, rf = len(i), 0
            for j in range(3):
                c = c0[i] if j == 0 else s.u(N, 2) * m
                t, l, w = s.u(N, 1, 1) * math.pi, s.u(N, 1, 1, a=4, b=170), s.u(N, 1, 1, a=2.5, b=13)
                dx, dy = X - c[:, 0, None, None], Y - c[:, 1, None, None]
                a, b = dx * t.cos() + dy * t.sin(), dy * t.cos() - dx * t.sin()
                d = torch.hypot((a.abs() - l).clamp(0), b + s.n(N, 1, 1) * .002 * a * a)
                rf = rf + torch.sigmoid((w - d) * s.u(N, 1, 1, a=.25, b=1.5)) * s.u(N, 1, 1, a=.4, b=1.) * (1 if j == 0 else (s.u(N, 1, 1) < .6))
            add[i] = rf * s.lu(N, 1, 1, a=.4, b=16) + .03
            thru[i] = s.u(N, a=.6, b=.92)
        i = (k == 2).nonzero()[:, 0]
        if len(i):
            N = len(i)
            c, h = c0[i] + s.n(N, 2) * 30, s.u(N, 2, a=20, b=150)
            e = torch.minimum(h[:, 0, None, None] - (X - c[:, 0, None, None]).abs(), h[:, 1, None, None] - (Y - c[:, 1, None, None]).abs())
            q = s.lu(N, 1, 1, a=3, b=50)
            room[i] = 1 + q * torch.sigmoid(e * 1.2)
            add[i] = q * .025 * torch.sigmoid(e / 22) * s.u(N, 1, 1)
        i = (k == 3).nonzero()[:, 0]
        if len(i):
            N = len(i)
            c = s.u(N, 2, a=-70, b=m + 70.)
            d2 = (X - c[:, 0, None, None]) ** 2 + (Y - c[:, 1, None, None]) ** 2
            g2 = (X - m + c[:, 0, None, None]) ** 2 + (Y - m + c[:, 1, None, None]) ** 2
            add[i] = s.lu(N, 1, 1, a=.08, b=1.4) * (.5 + 1 / (1 + d2 / s.lu(N, 1, 1, a=20, b=110) ** 2) + .35 * s.u(N, 1, 1) * torch.sigmoid((s.lu(N, 1, 1, a=12, b=50) - g2.sqrt()) * .5))
        i = (k == 4).nonzero()[:, 0]
        if len(i):
            N = len(i)
            t, per = s.u(N, 1, 1) * math.pi, s.lu(N, 1, 1, a=22, b=140)
            f = ((X * t.cos() + Y * t.sin()) / per + s.u(N, 1, 1)) % 1
            on = 1 + s.lu(N, 1, 1, a=2, b=22) * torch.sigmoid(((s.u(N, 1, 1, a=.25, b=.7) / 2) - (f - .5).abs()) * per * 1.2)
            room[i] = on
            balls[i] = on
        over = torch.where(k == 5, s.lu(B, a=1.8, b=9), over)
        gloss = torch.where(k == 6, s.lu(B, a=1., b=18), torch.zeros(B, device=dev))
        return k, room, balls, thru, add, gloss, over

    def front(s, B):
        """static things in front of the balls: how much of a ball comes through (B, m, m)"""
        m = s.m
        th, off = s.u(B) * math.pi, s.u(B, a=.1, b=.9) * m
        ax = s.xx[None] * th.cos()[:, None, None] + s.yy[None] * th.sin()[:, None, None]
        per, wid = s.lu(B, a=12, b=90), s.u(B, a=.1, b=.45)
        k = s.pick(B, [.5, .2, .2, .1])[:, None, None]
        half = torch.sigmoid((ax - m * .3 * (th.cos() + th.sin())[:, None, None] - off[:, None, None] * .4) * 1.5)
        bar = torch.sigmoid(((ax / per[:, None, None] % 1 - .5).abs() - .5 + wid[:, None, None] / 2) * per[:, None, None] * 1.5)
        ay = -s.xx[None] * th.sin()[:, None, None] + s.yy[None] * th.cos()[:, None, None]
        bar2 = torch.sigmoid(((ay / per[:, None, None] % 1 - .5).abs() - .5 + wid[:, None, None] / 2) * per[:, None, None] * 1.5)
        f = torch.where(k == 0, torch.zeros_like(half), torch.where(k == 1, half, torch.where(k == 2, bar, 1 - (1 - bar) * (1 - bar2 * .8))))
        return 1 - f * torch.where(s.u(B) < .6, s.u(B, a=.85, b=1.), s.u(B, a=.15, b=.85))[:, None, None]

    # ------------------------------------------------ the camera

    def lights(s, B, mild, gk=None):
        """per picture numbers of light and camera. mild: the frames went through a camera already"""
        k = s.pick(B, [.20, .20, .10, .10, .40])     # sodium, dark, washed out, coloured, ordinary
        k = torch.where(mild, torch.where(s.u(B) < .25, k, torch.full_like(k, 4)), k)
        warm = s.u(B, a=-.25, b=.75)
        L = torch.stack([1 + .75 * warm.clamp(0) + .3 * warm.clamp(max=0), torch.ones_like(warm), 1 - .8 * warm.clamp(0) - .9 * warm.clamp(max=0)], -1)
        sod = torch.stack([s.u(B, a=1.5, b=2.1), torch.ones(B, device=s.dev), s.u(B, a=.02, b=.2)], -1)
        L = torch.where((k == 0)[:, None], sod, L)
        L = torch.where((k == 3)[:, None], torch.exp(s.n(B, 3) * .55).clamp(.12, 3.5), L)
        mono = torch.where(k == 0, s.u(B, a=0, b=.9), torch.where(k == 3, s.u(B, a=0, b=.4), torch.zeros_like(warm)))
        Ne = torch.where(k == 1, s.lu(B, a=8, b=110), torch.where(k == 0, s.lu(B, a=60, b=1500), s.lu(B, a=120, b=8000)))
        cor = torch.where(k == 0, s.u(B, a=.1, b=1.), torch.where(k == 3, s.u(B, a=0, b=.9), s.u(B, a=.5, b=1.05)))
        if s.warm:
            # lamps of 2000-3000 K the camera didn't (fully) balance; ordinary otherwise
            w = (k == 4) & (s.u(B) < (s.warm if s.wood is None else torch.where(s.wood, .6, s.warm)))
            t = s.u(B, a=.55, b=1.05)
            L = torch.where(w[:, None], torch.stack([1 + .75 * t, torch.ones_like(t), 1 - .84 * t], -1), L)
            cor = torch.where(w, s.u(B, a=0., b=.8), cor)
        if gk is not None:
            # glare comes with enough light
            Ne = torch.where((gk > 0) & (k == 1), s.lu(B, a=150, b=4000), Ne)
        return k, L, mono, Ne, cor

    def camera(s, x, mild, ts, cols=None, gk=None, over2=None, dim=None):
        """linear (B, 3 frames, 3, m, m) -> YCbCr 0..1 (B, 3, 3, m, m). cols (B, M, 2, 3): what lies under a ball without and with it -> how well it can be seen"""
        B = len(x)
        k, L, mono, Ne, cor = s.lights(B, mild, gk)
        w = torch.tensor([.55, .42, .03], device=s.dev)
        one = (x * w[None, None, :, None, None]).sum(2, True)
        x = (x * (1 - mono[:, None, None, None, None]) + one * mono[:, None, None, None, None]) * L[:, None, :, None, None]
        if cols is not None:
            q = (cols * w).sum(-1, True)
            cols = (cols * (1 - mono[:, None, None, None]) + q * mono[:, None, None, None]) * L[:, None, None]
        fl = 1 + (s.u(B, 3, 1, 1, 1) - .5) * .06 * (s.u(B, 1, 1, 1, 1) < .5)
        # bands of a flickering lamp
        bd = (s.u(B) < .2).float() * s.u(B, a=0, b=.12)
        ph = s.yy[None, None] * (2 * math.pi / s.lu(B, 1, 1, 1, a=90, b=900)) + (s.u(B, 1) * 6.3 + ts * s.u(B, 1) * 6.3)[..., None, None]
        x = x * (fl * (1 + bd[:, None, None, None] * ph.sin())[:, :, None])
        ps = torch.where(s.u(B) < .5, s.u(B, a=.3, b=.9), s.u(B, a=.6, b=1.5))
        x = s.gauss(x, ps)
        # noise in electrons
        wb0 = torch.tensor([.55, 1., .62], device=s.dev)[None, None, :, None, None]
        Nf = torch.where(mild, Ne.clamp(min=1500), Ne)[:, None, None, None, None]
        e = x * wb0 * Nf
        rd = s.u(B, 1, 1, 1, 1, a=1., b=4.)
        x = (e + s.n(*e.shape) * (e.clamp(0) + rd * rd).sqrt() + s.n(B, 3, 1, s.m, 1) * .3 * rd * (s.u(B, 1, 1, 1, 1) < .3)) / Nf / wb0
        # white balance, exposure
        wb = L.clamp(.05) ** -cor[:, None] * torch.exp(s.n(B, 3) * .05)
        wb = (wb / wb[:, 1:2]).clamp(.3, 6)
        x = x * wb[:, None, :, None, None]
        mean = (x * torch.tensor([.3, .6, .1], device=s.dev)[None, None, :, None, None]).mean((1, 2, 3, 4)).clamp(1e-3)
        over = torch.where(k == 2, s.lu(B, a=1.8, b=5), torch.where(k == 1, s.lu(B, a=.12, b=1.1), s.lu(B, a=.35, b=1.5)))
        g = torch.where(mild, s.lu(B, a=.55, b=1.5), .19 / mean * over)
        if over2 is not None:
            g = g * over2 * torch.where(mild, dim, 1.)
        x = (x * g[:, None, None, None, None]).clamp(0, 1)
        seen = None
        if cols is not None:
            f = (wb * g[:, None])[:, None, None]
            w0 = wb0.view(1, 1, 1, 3)
            sd = ((cols * w0 * Nf[..., 0]).clamp(0) + rd[..., 0] ** 2).sqrt() / Nf[..., 0] / w0
            a0, a1 = (cols * f).clamp(0, 1) ** (1 / 2.2), ((cols + sd) * f).clamp(0, 1.5) ** (1 / 2.2)
            seen = ((a0[:, :, 1] - a0[:, :, 0]).norm(dim=-1), (a1 - a0)[:, :, 0].norm(dim=-1))
        ct = torch.where(mild, torch.zeros(B, device=s.dev), s.u(B, a=0, b=.8))[:, None, None, None, None]
        x = x ** (1 / 2.2)
        x = (1 - ct) * x + ct * (3 * x * x - 2 * x ** 3)
        y = (x * torch.tensor([.299, .587, .114], device=s.dev)[None, None, :, None, None]).sum(2, True)
        c = x - y
        # denoise: chroma gets smeared, more so in the dark; luma a little
        dk = (20 / Ne.sqrt()).clamp(0, 2.5)
        c = s.gauss(c, .5 + s.u(B, a=.3, b=1.6) * dk)
        ys = s.gauss(y, .5 + .4 * dk)
        a = (s.u(B) * (dk / 1.2).clamp(0, .85))[:, None, None, None, None]
        y = y * (1 - a) + ys * a
        # ghosts of a temporal denoiser
        gh = (s.u(B) < .15).float() * s.u(B, a=.1, b=.6) * (~mild)
        pr = torch.cat([y[:, :1], y[:, :2]], 1)
        kk = gh[:, None, None, None, None] * torch.sigmoid((.05 - s.gauss((y - pr).abs(), torch.full((B,), 1.2, device=s.dev))) * 120)
        y = y * (1 - kk) + pr * kk
        # sharpening halos
        am = torch.where(s.u(B) < .6, s.u(B, a=0, b=1.) * 1.6, torch.zeros(B, device=s.dev)) * torch.where(mild, .3, 1.)
        y = y + am[:, None, None, None, None] * (y - s.gauss(y, s.u(B, a=.8, b=1.9))).clamp(-.13, .13)
        sat = torch.where(k == 2, s.u(B, a=.3, b=1.), s.u(B, a=.75, b=1.35))[:, None, None, None, None]
        blk = torch.where(k == 2, s.u(B, a=.05, b=.35), s.u(B, a=0, b=.06) * (~mild))[:, None, None, None, None]
        x = (blk + (1 - blk) * (y + c * sat)).clamp(0, 1)
        y = (x * torch.tensor([.299, .587, .114], device=s.dev)[None, None, :, None, None]).sum(2)
        return torch.stack([y, (x[:, :, 2] - y) * .564 + .5, (x[:, :, 0] - y) * .713 + .5], 2), k, Ne, seen

    def gauss(s, x, sd):
        """each picture its own sigma, x (B, T, C, m, m)"""
        B, T, C, H, W = x.shape
        R = 4
        t = torch.arange(-R, R + 1, device=s.dev).float()
        w = torch.exp(-.5 * (t[None] / sd[:, None].clamp(.15)) ** 2)
        w = w / w.sum(1, True)
        z = x.reshape(B, T * C, H, W).transpose(0, 1)
        z = F.conv2d(F.pad(z, (R, R, 0, 0), 'replicate'), w[:, None, None, :], groups=B)
        z = F.conv2d(F.pad(z, (0, 0, R, R), 'replicate'), w[:, None, :, None], groups=B)
        return z.transpose(0, 1).reshape(B, T, C, H, W)

    def codec(s, x, p):
        """4:2:0 or 4:2:2, 8 bit, JPEG for some, then the crop at a random place of the 8 x 8 grid"""
        B, T, _, m, _ = x.shape
        x = x.flatten(0, 1) * 255
        half = (s.u(B) < .5).repeat_interleave(T)
        c2 = F.avg_pool2d(x[:, 1:], (2, 2)).repeat_interleave(2, 2)
        c1 = F.avg_pool2d(x[:, 1:], (1, 2))
        c = torch.where(half[:, None, None, None], c1, c2)
        q = torch.where(s.u(B) < .7, s.u(B, a=68, b=96), s.u(B, a=35, b=70)).round()
        j = s.u(B) < .75
        q, j = q.repeat_interleave(T), j.repeat_interleave(T)
        i = j.nonzero()[:, 0]
        y = x[:, 0].round()
        if len(i):
            y[i] = blocks(y[i], q[i], s.qy, s.D)
            for h in (0, 1):
                z = i[half[i] == bool(h)]
                if not len(z):
                    continue
                w = c[z] if h else c[z][:, :, ::2]
                assert w.shape[2] % 8 == 0 and w.shape[3] % 8 == 0
                w = blocks(w.flatten(0, 1), q[z].repeat_interleave(2), s.qc, s.D).view(w.shape)
                c[z] = w if h else w.repeat_interleave(2, 2)
        x = torch.cat([y[:, None], c.repeat_interleave(2, 3)], 1).round().clamp(0, 255) / 255
        o = torch.randint(0, PAD // 2 + 1, (B, 2), generator=s.g, device=s.dev) * 2
        rr = torch.arange(s.c, device=s.dev)
        x = x.view(B, T * 3, m, m)
        x = x[torch.arange(B, device=s.dev)[:, None, None, None], torch.arange(T * 3, device=s.dev)[None, :, None, None], (o[:, 1, None] + rr)[:, None, :, None], (o[:, 0, None] + rr)[:, None, None, :]]
        return x, o

    # ------------------------------------------------ all of it

    @torch.no_grad()
    def render(s, bg, mild=None, paste=None, times=None):
        """bg linear (B, 3, 3, m, m). mild (B,) bool: real frames. paste (B,) bool: put balls in"""
        B, dev = len(bg), s.dev
        mild = torch.zeros(B, dtype=torch.bool, device=dev) if mild is None else mild
        paste = torch.ones(B, dtype=torch.bool, device=dev) if paste is None else paste
        fr = bg.clone()
        ts = torch.tensor([[-1., 0., 1.]], device=dev).repeat(B, 1)
        gp = torch.tensor([1., 2., .5], device=dev)
        for k, sg in ((0, -1), (2, 1)):
            ts[:, k] = sg * gp[s.pick(B, [.84, .1, .06])] * s.u(B, a=.97, b=1.03)
        if times is not None:
            ts = torch.where(mild[:, None], times, ts)
        ex = torch.where(s.u(B) < .3, s.lu(B, a=.5, b=1.), s.lu(B, a=.05, b=.5))
        P = s.plan(B)
        P['kind'] = P['kind'] * paste[:, None]
        kind, p, v, r, acc = (P[q] for q in ('kind', 'p', 'v', 'r', 'acc'))
        gone = ~((p > -40) & (p < s.m + 40)).all(-1)
        kind[gone] = 0
        # not too many things over the real frames
        z = (~mild | (s.u(B) < .2)).nonzero()[:, 0]
        if len(z):
            tex = fr[torch.randint(0, B, (len(z),), generator=s.g, device=dev), 1].flip(3)
            fr[z] = s.things(fr[z], tex, ts[z], ex[z])
        if s.extras:
            fr = s.lookalikes(fr, ts, ex)
        if s.tan:
            s.wood = ~mild & (s.u(B) < s.tan)
            wall = hsv(s.u(B, a=16, b=34), s.u(B, a=.2, b=.75), torch.ones(B, device=dev))[:, None, :, None, None]
            mix = s.u(B, 1, 1, 1, 1, a=.4, b=1.) * s.wood[:, None, None, None, None]
            fr = fr * (1 - mix) + fr.mean(2, True) * wall / wall.mean(2, True) * mix
        gk = None
        if s.glare:
            gk, room, onball, thru, add, gloss, over2 = s.glares(B, p[:, 0], r[:, 0])
            m0 = fr.mean((1, 2, 3, 4))
            fr = fr * room[:, None, None]
        col = s.colour(B, kind)
        sc = bg[:, 1].mean((1, 2, 3)).clamp(.02, .8)
        lit = (sc[:, None] / .2) ** .8 * s.lu(B, 1, a=.5, b=2.2) * s.lu(B, M, a=.85, b=1.18)
        lit = torch.where(mild[:, None], lit.clamp(max=1.4), lit)
        if s.tan:
            # pale orange, about as bright as what is behind
            pale = hsv((25 + s.n(B, 1) * 4 + s.n(B, M) * .7).clamp(16, 36), s.u(B, 1, a=.3, b=.8).expand(B, M), s.u(B, M, a=.88, b=1.))
            near = s.wood[:, None] & (kind != 4)
            col = torch.where(near[..., None], pale, col)
            lit = torch.where(near, (sc[:, None] / .6).clamp(max=1.4) * s.lu(B, M, a=.7, b=2.4), lit)
        fro = s.front(B)
        behind = (s.u(B, M) < .55).float()
        # a bounce between the frames
        bn = (s.u(B, M) < .07) & (kind == 1)
        v2 = v * torch.stack([s.u(B, M, a=.3, b=1.), -s.u(B, M, a=.3, b=.8)], -1)
        late = s.u(B, M) < .5
        left = torch.ones(B, M, device=dev)
        full = torch.ones(B, M, device=dev)
        amap = torch.zeros(B, M, s.m // 2, s.m // 2, device=dev)
        cols = torch.zeros(B, M, 2, 3, device=dev)
        for b in range(M):
            i = (kind[:, b] > 0).nonzero()[:, 0]
            if not len(i):
                continue
            cs, hs = [], []
            for k in range(3):
                t = ts[i, k][:, None]
                w = torch.where((bn[i, b] & (late[i, b] == (k == 2)) & (k != 1))[:, None], v2[i, b], v[i, b])
                cs.append(p[i, b] + w * t + .5 * acc[i, b] * t * t)
                hs.append((w + acc[i, b] * t) * ex[i][:, None] / 2)
            o = s.streak(torch.cat(cs), torch.cat(hs), r[i, b].repeat(3))
            o = o.view(3, len(i), 2, s.m, s.m)
            full[i, b] = math.pi * r[i, b] ** 2
            o = o * (1 - behind[i, b][:, None, None] * (1 - fro[i]))[None, :, None]
            paint = (col[i, b] * lit[i, b][:, None])[:, :, None, None]
            wa = o[1][:, 1:2] / o[1][:, 1:2].sum((2, 3), True).clamp(1e-3)
            cols[i, b, 0] = (fr[i, 1] * wa).sum((2, 3))
            sun = onball[i][:, None] if s.glare else 1.
            for k in range(3):
                fr[i, k] = fr[i, k] * (1 - o[k][:, 1:2]) + o[k][:, :1] * paint * sun
            if s.glare:
                j = (gloss[i] > 0).nonzero()[:, 0]
                if len(j):
                    z = i[j]
                    off = torch.stack([s.u(len(j), a=-.45, b=.45), s.u(len(j), a=-.65, b=.25)], -1) * r[z, b][:, None]
                    h = s.streak(torch.cat([c[j] + off for c in cs]), torch.cat([q[j] for q in hs]), (r[z, b] * s.u(len(j), a=.14, b=.4)).repeat(3)).view(3, len(j), 2, s.m, s.m)[:, :, 1:2]
                    h = h * (1 - behind[z, b][:, None, None] * (1 - fro[z]))[None, :, None]
                    for k in range(3):
                        fr[z, k] = fr[z, k] + h[k] * (gloss[z] * lit[z, b])[:, None, None, None]
            cols[i, b, 1] = (fr[i, 1] * wa).sum((2, 3))
            am = F.avg_pool2d(o[1][:, 1:2], 2)
            amap[i] = amap[i] * (1 - am)
            amap[i, b] = am[:, 0]
        vis = (amap.sum((2, 3)) * 4 / full).clamp(0, 1.05)
        # clear plastic with lamps mirrored in it
        z = ((s.u(B) < .1) & ~mild).nonzero()[:, 0]
        if len(z):
            th, w = s.u(len(z), 1, 1) * math.pi, s.u(len(z), 1, 1, a=3, b=14)
            d = (s.xx[None] * th.cos() + s.yy[None] * th.sin() - s.u(len(z), 1, 1) * s.m).abs()
            rf = torch.sigmoid((w - d) * .7) * s.lu(len(z), 1, 1, a=.1, b=2.5) + .03
            al = s.u(len(z), 1, 1, a=.08, b=.35)
            fr[z] = fr[z] * (1 - al[:, None, None]) + (rf * al)[:, None, None]
        dim = None
        if s.glare:
            # the same still layer in all three frames
            fr = fr * thru[:, None, None, None, None] + add[:, None, None]
            q = (p / 4).long().clamp(0, s.m // 4 - 1)
            ad = F.avg_pool2d(F.avg_pool2d(add[:, None], 4), 5, 1, 2, count_include_pad=False)[:, 0]
            ad = ad[torch.arange(B, device=dev)[:, None], q[..., 1], q[..., 0]]
            cols = cols * thru[:, None, None, None] + ad[:, :, None, None]
            dim = (m0 / fr.mean((1, 2, 3, 4)).clamp(1e-3)).clamp(max=1) ** s.u(B, a=.4, b=1.)
        else:
            over2 = None
        x, lk, Ne, seen = s.camera(fr, mild, ts, cols, gk, over2, dim)
        # a copy of the frame before or after
        d = s.u(B)
        x[:, 0] = torch.where((d < .035)[:, None, None, None], x[:, 1], x[:, 0])
        x[:, 2] = torch.where((d > .965)[:, None, None, None], x[:, 1], x[:, 2])
        x, o = s.codec(x, None)
        p = p - o[:, None].float()
        inside = ((p > .5) & (p < s.c - .5)).all(-1)
        sp = v.norm(dim=-1) / r
        care = kind.clone()
        care[(kind == 1) & (sp < .12)] = 3
        care[((kind == 1) | (kind == 2)) & ((vis < .25) | ~inside)] = 3
        # nobody could see these: too few grey levels, or drowned in the noise even when the whole ball is averaged
        dif, sd = seen
        lev, sig = torch.full((B, 1), float(s.levels), device=dev), torch.full((B, 1), float(s.sigmas), device=dev)
        if s.glare:
            # a ball glare has swallowed must not be taught as one that can be found
            lev, sig = torch.where(gk[:, None] > 0, 6., lev), torch.where(gk[:, None] > 0, 4., sig)
        if s.tan:
            lev, sig = torch.where(s.wood[:, None], 5., lev), torch.where(s.wood[:, None], 4., sig)
        hid = (dif < lev / 255) | (dif * r * 1.77 * vis.clamp(0, 1).sqrt() < sig * sd)
        care[((kind == 1) | (kind == 2)) & hid] = 3
        # what is what can't be told by colour in sodium or in the dark
        care[(kind == 4) & ((lk == 0) | (lk == 3) | (Ne < 60))[:, None]] = 3
        lab = dict(kind=care, true=kind, p=p, hv=v * ex[:, None, None] / 2, r=r, vis=vis, speed=sp * (kind == 1), light=lk, ne=Ne, ex=ex, shift=o, hid=hid, glare=gk if gk is not None else lk * 0)
        return x, lab
