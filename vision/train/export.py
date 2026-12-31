"""weights -> vision/shotcam/models: ball.onnx (fp16 inside), ball_int8.onnx (QDQ, both ends float), card.json, golden tensors

    python -I export.py TAG [--out DIR] [--n 3] [--note text]
    python -I export.py proto:long2          a research net behind today's inputs and outputs, so others can start
"""
import argparse, hashlib, json, os, sys, time
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import numpy as np, torch, torch.nn as nn
import clips
from ballnet import *

OUT = clips.R + 'vision/shotcam/models/'
GOLD = clips.R + 'vision/tests/golden/'


class Proto(nn.Module):
    """the 12-channel research nets"""

    def __init__(s, name):
        super().__init__()
        sys.path.insert(0, os.environ['PROTO'])
        import nets
        s.net = nets.StreakNet()
        s.net.load_state_dict(torch.load(clips.R + 'vision/data/detector/streak_%s.pt' % name, weights_only=True, map_location='cpu'))
        s.half_ = False

    def forward(s, y, c):
        y, c = y.float() / 255, F.interpolate(c.float() / 255, scale_factor=2.0, mode='nearest')
        f = [torch.cat([y[:, i:i + 1], c[:, 2 * i:2 * i + 2]], 1) for i in range(3)]
        med = torch.maximum(torch.minimum(f[0], f[1]), torch.minimum(torch.maximum(f[0], f[1]), f[2]))
        x = torch.cat(f + [med], 1)
        o = s.net(x.half() if s.half_ else x).float()
        return torch.cat([o[:, :3], o[:, 7:9], o[:, :1] * 0 - 9], 1)


class Ours(nn.Module):
    """body in half precision, the levelling in full. a, b: calibration of the two heats, logit -> a * logit + b"""

    def __init__(s, net, a=1., b=0.):
        super().__init__()
        s.net, s.half_, s.a, s.b = net, False, a, b

    def forward(s, y, c):
        z = s.net.level(y, c)
        o = s.net.body(*[q.half() for q in z] if s.half_ else z).float()
        return torch.cat([o[:, :1] * s.a + s.b, o[:, 1:]], 1)


def build(tag, weights=None, calib=(1., 0.)):
    if tag.startswith('proto:'):
        m = Proto(tag[6:])
        fuse(m.net)
        return m
    d = clips.T + 'runs/' + tag + '/'
    net = StreakNet(json.load(open(d + 'args.json')).get('size', 's'))
    net.load_state_dict(torch.load(weights or d + 'ema.pt', weights_only=True, map_location='cpu'))
    return Ours(fuse(net), *calib)


def to_onnx(m, path, half):
    m.half_ = half
    m.net.half() if half else m.net.float()
    if half and isinstance(m, Ours):
        m.net.level.float()
    y, c = torch.randint(0, 255, (1, 3, 256, 256), dtype=torch.uint8), torch.randint(0, 255, (1, 6, 128, 128), dtype=torch.uint8)
    ax = {'y': {0: 'n', 2: 'h', 3: 'w'}, 'c': {0: 'n', 2: 'hc', 3: 'wc'}, 'maps': {0: 'n', 2: 'hm', 3: 'wm'}}
    with torch.no_grad():
        torch.onnx.export(m, (y, c), path, input_names=['y', 'c'], output_names=['maps'], opset_version=17, dynamo=False, dynamic_axes=ax)


def pairs(n, seed=0):
    """real triples of fit clips cut at random, for calibrating int8 and for the golden files"""
    import glob
    rng = np.random.default_rng(seed)
    src = clips.sources()
    fs = [f for f in sorted(glob.glob(clips.T + 'real/*.npy')) if src[os.path.basename(f)[:-4]]['set'] == 'fit']
    for i in range(n):
        a = np.load(fs[i % len(fs)], mmap_mode='r')
        z = np.asarray(a[rng.integers(len(a)), 1:4])
        H, W = z.shape[1] * 2 // 3, z.shape[2]
        x, y = int(rng.integers(0, (W - 320) // 2)) * 2, int(rng.integers(0, (H - 256) // 2)) * 2
        Y = z[:, y:y + 256, x:x + 320]
        C = np.stack([z[:, H + y // 2:H + y // 2 + 128, k + x // 2:k + x // 2 + 160] for k in (0, W // 2)], 1).reshape(6, 128, 160)
        # some of them as dark or flat as the field may be
        g = [1, 1, .4, .15][i % 4]
        yield (Y * g).astype(np.uint8)[None], ((C.astype(float) - 128) * max(g, .5) + 128).round().astype(np.uint8)[None]


def int8(src, dst, n=128):
    from onnxruntime.quantization import quantize_static, CalibrationDataReader, QuantType, QuantFormat, CalibrationMethod
    from onnxruntime.quantization.shape_inference import quant_pre_process
    import onnx
    pre = dst + '.pre'
    quant_pre_process(src, pre, skip_symbolic_shape=True)
    g = onnx.load(pre).graph
    conv = [q.name for q in g.node if q.op_type == 'Conv']
    # levelling, first convolution and head stay float: p is then at most .02 off instead of .39 (r1, 40 fit crops)
    level = [q.name for q in g.node][:[q.name for q in g.node].index(conv[0])]

    class Rd(CalibrationDataReader):
        def __init__(s):
            s.i = ({'y': y, 'c': c} for y, c in pairs(n))

        def get_next(s):
            return next(s.i, None)

    quantize_static(pre, dst, Rd(), quant_format=QuantFormat.QDQ, per_channel=True, activation_type=QuantType.QUInt8, weight_type=QuantType.QInt8, calibrate_method=CalibrationMethod.MinMax,
                    op_types_to_quantize=['Conv', 'Add', 'Relu', 'Resize'], nodes_to_exclude=[conv[-1], conv[-2], conv[0]] + level)
    os.replace(pre, C_TRASH + os.path.basename(pre))


C_TRASH = clips.T + 'old/'


def sha(p):
    return hashlib.sha256(open(p, 'rb').read()).hexdigest()


def main():
    a = argparse.ArgumentParser()
    a.add_argument('tag')
    a.add_argument('--out', default=OUT)
    a.add_argument('--n', type=int, default=0)
    a.add_argument('--weights', default='')
    a.add_argument('--calib', default='1,0')
    a.add_argument('--note', default='')
    a = a.parse_args()
    for d in (a.out, GOLD, C_TRASH):
        os.makedirs(d, exist_ok=True)
    torch.set_num_threads(4)
    cal = tuple(float(q) for q in a.calib.split(','))
    m = build(a.tag, a.weights, cal)
    f32, f16, q8 = C_TRASH + 'ball_fp32.onnx', a.out + 'ball.onnx', a.out + 'ball_int8.onnx'
    to_onnx(m, f32, False)
    int8(f32, q8)
    to_onnx(m, f16, True)
    import onnxruntime as ort
    S = {k: ort.InferenceSession(p, providers=['CPUExecutionProvider']) for k, p in (('fp32', f32), ('fp16', f16), ('int8', q8))}
    m.half_ = False
    m.net.float()
    D = {k: [] for k in S}
    for i, (y, c) in enumerate(pairs(24, 9)):
        with torch.no_grad():
            t = m(torch.from_numpy(y), torch.from_numpy(c)).numpy()
        o = {k: s.run(None, {'y': y, 'c': c})[0] for k, s in S.items()}
        for k in S:
            p, q = 1 / (1 + np.exp(-t[0, 0])), 1 / (1 + np.exp(-o[k][0, 0]))
            on = p > .2
            D[k].append((np.abs(p - q).max(), np.abs(t[0, 1:3] - o[k][0, 1:3])[:, on].max() * 4 if on.any() else 0))
    par = {k: dict(p_max=round(float(max(q[0] for q in v)), 4), p_median=round(float(np.median([q[0] for q in v])), 4), xy_px_max=round(float(max(q[1] for q in v)), 3)) for k, v in D.items()}
    # golden files: made pictures only (CC0 rooms, painted balls), they are tracked in git
    for k in ('garage', 'sodium', 'dark', 'washed'):
        z = np.load(clips.T + 'lights/%s.npy' % k, mmap_mode='r')[7]
        y, c = z[None, :, :256], np.stack([z[:, 256:, :128], z[:, 256:, 128:]], 1).reshape(1, 6, 128, 128)
        o = {q: S[q].run(None, {'y': np.asarray(y), 'c': c})[0] for q in ('fp16', 'int8')}
        np.savez_compressed(GOLD + 'ball_%s.npz' % k, y=y, c=c, maps=o['fp16'].astype(np.float32), maps_int8=o['int8'].astype(np.float32))
    card = dict(name=a.tag, n=a.n, made=time.strftime('%Y-%m-%d %H:%M'), files=dict(fp16='ball.onnx', int8='ball_int8.onnx'), sha256={'ball.onnx': sha(f16), 'ball_int8.onnx': sha(q8)},
                inputs=dict(y='uint8 [1,3,H,W], Y of t-1, t, t+1, full range as in the JPEG, H and W multiples of 32, never resized', c='uint8 [1,6,H/2,W/2]: Cb, Cr of t-1, then t, then t+1'),
                outputs=dict(maps='float32 [1,6,H/4,W/4]: 0 logit of a flying ball centred in this cell, 1 dx, 2 dy, 3 ln radius (px), 4 logit of the visible share, 5 logit of a resting ball',
                             centre='x = (column + 0.5 + dx) * 4, y = (row + 0.5 + dy) * 4; the picture starts at 0, the middle of pixel i is i + 0.5; ball at mid exposure',
                             evidence='clip(logit - ln(0.02 / 0.98), -1.5, 6)'),
                calibration=dict(a=cal[0], b=cal[1], what='already inside the graph'), parity_against_torch_fp32=par, note=a.note)
    old = a.out + 'card.json'
    if os.path.exists(old):
        z = json.load(open(old))
        if 'corners' in z:
            card['corners'], card['files']['corners'], card['sha256']['corners.onnx'] = z['corners'], z['files']['corners'], z['sha256']['corners.onnx']
        if z.get('name') == a.tag:
            card.update({k: z[k] for k in ('dev', 'data', 'licences') if k in z})
    json.dump(card, open(old, 'w'), indent=1)
    print(json.dumps(par, indent=1), os.path.getsize(f16), os.path.getsize(q8))


if __name__ == '__main__':
    clips.low()
    main()
