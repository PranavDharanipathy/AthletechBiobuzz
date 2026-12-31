"""contact sheet of what the net is shown: python -I peek.py out.jpg MIX [seed]
magenta flying, cyan resting, grey don't care, red not POLLEN; box green = checked ball, grey tint = cells left out"""
import argparse, os, sys, time
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import cv2, numpy as np, torch
import clips
from train import Stream

if __name__ == '__main__':
    clips.low()
    a = argparse.Namespace(batch=32, crop=256, seed=int(sys.argv[3]) if len(sys.argv) > 3 else 1, mix=sys.argv[2], maker=sys.argv[4] if len(sys.argv) > 4 else '', reuse=1, shards='crops-v1', teacher='')
    st = Stream(a)
    for _ in range(4):
        torch.cuda.synchronize()
        t = time.time()
        l = st.fresh()
        g = st.last.get('glare') if 'vis' in l and hasattr(st, 'last') else None
        x, L, unk = l['x'], l['L'], l['unk']
        torch.cuda.synchronize()
        print('%.0f ms' % (1000 * (time.time() - t)))
    C = {1: (255, 0, 255), 2: (255, 255, 0), 3: (128, 128, 128), 4: (0, 0, 255)}
    im = []
    for i in range(len(x)):
        z = x[i].cpu().numpy()
        f = clips.rgb(z[3:6]).astype(float)
        if i % 8 > 3:
            f = (f + clips.rgb(z[:3]) + clips.rgb(z[6:])) / 3
        if i % 2:
            u = unk[i, 0].cpu().numpy().repeat(4, 0).repeat(4, 1)
            f[u] = f[u] * .6 + 60
        f = f.astype(np.uint8).copy()
        if i % 2:
            for b in range(l['kind'].shape[1]):
                k = int(l['kind'][i, b])
                if k:
                    c = l['p'][i, b].cpu().numpy()
                    cv2.circle(f, tuple(int(q) for q in c), int(l['r'][i, b]) + 3, C[k], 1)
            for q in L[i].cpu().numpy():
                if q[4]:
                    cv2.rectangle(f, tuple(int(v) for v in q[:2] - q[2:4] / 2), tuple(int(v) for v in q[:2] + q[2:4] / 2), {1: (0, 255, 0), 3: (128, 128, 128), 4: (0, 0, 255)}[int(q[4])], 1)
        cv2.putText(f, 'glare %d' % (g[i] if g is not None else 0), (4, 30), 0, .45, (0, 255, 255), 1)
        cv2.putText(f, '%d %.0f' % (l.get('light', x)[i].float().mean(), l.get('ne', x)[i].float().mean()), (4, 14), 0, .45, (255, 255, 255), 1)
        im.append(f)
    cv2.imwrite(sys.argv[1], np.vstack([np.hstack(im[j:j + 8]) for j in range(0, len(im), 8)]))
