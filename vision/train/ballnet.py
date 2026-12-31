"""StreakNet S: uint8 Y [B, 3, H, W] and CbCr [B, 6, H/2, W/2] of t-1, t, t+1 in, stride-4 maps out"""
import torch, torch.nn as nn, torch.nn.functional as F

# output maps
FLY, DX, DY, LRAD, VIS, REST = range(6)
STRIDE = 4
WIDTHS = dict(s=(32, 48, 64, 96), xs=(20, 32, 44, 64))


def cbr(i, o, k=3, s=1):
    return nn.Sequential(nn.Conv2d(i, o, k, s, k // 2, bias=False), nn.BatchNorm2d(o), nn.ReLU(True))


class Res(nn.Module):
    def __init__(s, c):
        super().__init__()
        s.a = cbr(c, c)
        s.b = nn.Sequential(nn.Conv2d(c, c, 3, 1, 1, bias=False), nn.BatchNorm2d(c))

    def forward(s, x):
        return F.relu(x + s.b(s.a(x)))


class Level(nn.Module):
    """Y by mean and spread, chroma against the scene's own grey (a mean that outliers can't pull far). What was taken off comes back as 4 flat maps.
    wob: while training a small crop must not know the statistics of a big one"""

    def forward(s, y, c, wob=None):
        y, c = y.float() / 255, c.float() / 255 - .5
        B = y.shape[0]
        m = y.mean((1, 2, 3), True)
        sd = ((y - m) ** 2).mean((1, 2, 3), True).sqrt().clamp(min=.02)
        q = c.view(B, 3, 2, c.shape[2], c.shape[3]) if not torch.jit.is_tracing() else c.reshape(-1, 3, 2, c.shape[2], c.shape[3])
        g = q.mean((1, 3, 4), True)
        g = g + (q - g).clamp(-.06, .06).mean((1, 3, 4), True)
        if wob is not None:
            m = m + wob[:, 0].view(-1, 1, 1, 1) * sd
            sd = sd * torch.exp(wob[:, 1]).view(-1, 1, 1, 1)
            g = g + wob[:, 2:4].view(-1, 1, 2, 1, 1)
        q = ((q - g) * 8).reshape(-1, 6, c.shape[2], c.shape[3])
        flat = torch.cat([m * 4 - 2, torch.log(sd) + 2, g.reshape(-1, 2, 1, 1) * 8], 1)
        return (y - m) / sd, q, flat


class StreakNet(nn.Module):
    def __init__(s, size='s', n=(1, 1, 2, 2), out=6):
        super().__init__()
        w = WIDTHS[size]
        s.level = Level()
        s.stem = cbr(76, w[0])
        s.e = nn.ModuleList([nn.Sequential(*[Res(w[i]) for _ in range(n[i])]) for i in range(4)])
        s.d = nn.ModuleList([cbr(w[i], w[i + 1], 3, 2) for i in range(3)])
        s.u = nn.ModuleList([nn.Conv2d(w[i + 1], w[i], 1) for i in range(3)])
        s.m = nn.ModuleList([Res(w[i]) for i in range(3)])
        s.h = nn.Sequential(cbr(w[0], w[0]), nn.Conv2d(w[0], out, 1))
        s.h[-1].bias.data.zero_()
        s.h[-1].bias.data[[FLY, REST]] = -4.6

    def body(s, y, c, flat):
        x = torch.cat([F.pixel_unshuffle(y, 4), F.pixel_unshuffle(c, 2)], 1)
        x = s.stem(torch.cat([x, flat.expand(-1, -1, x.shape[2], x.shape[3])], 1))
        k = []
        for i in range(4):
            x = s.e[i](x)
            if i < 3:
                k.append(x)
                x = s.d[i](x)
        for i in (2, 1, 0):
            x = s.m[i](k[i] + F.interpolate(s.u[i](x), scale_factor=2.0, mode='nearest'))
        return s.h(x)

    def forward(s, y, c, wob=None):
        with torch.autocast(y.device.type, enabled=False):
            z = s.level(y, c, wob)
        return s.body(*z)


def split(x):
    """(B, 9, H, W) 0..1 with repeated chroma -> the two uint8 inputs"""
    y = (x[:, [0, 3, 6]] * 255).round().byte()
    c = (F.avg_pool2d(x[:, [1, 2, 4, 5, 7, 8]], 2) * 255).round().byte()
    return y, c


def fuse(m):
    """batch norm into the convolutions, for the export"""
    m = m.eval()
    for mod in m.modules():
        if isinstance(mod, nn.Sequential):
            ks = list(mod._modules)
            for a, b in zip(ks, ks[1:]):
                if isinstance(mod._modules[a], nn.Conv2d) and isinstance(mod._modules[b], nn.BatchNorm2d):
                    mod._modules[a] = nn.utils.fusion.fuse_conv_bn_eval(mod._modules[a], mod._modules[b])
                    mod._modules[b] = nn.Identity()
    return m


def decode(o, topk=40, ch=FLY):
    """peaks of a map: dict of (B, K). x, y, r in pixels"""
    o = o.float()
    s = o[:, ch].sigmoid()
    pk = (F.max_pool2d(s[:, None], 3, 1, 1)[:, 0] == s) * s
    v, i = pk.flatten(1).topk(min(topk, pk[0].numel()))
    W = s.shape[-1]
    q = o.flatten(2).gather(2, i[:, None].expand(-1, o.shape[1], -1))
    return dict(p=v, x=(i % W + .5 + q[:, DX]) * STRIDE, y=(torch.div(i, W, rounding_mode='floor') + .5 + q[:, DY]) * STRIDE, r=q[:, LRAD].clamp(-2, 5).exp(), vis=q[:, VIS].sigmoid())
