"""spots a newer net marks that nobody looked at yet: they could be balls I missed. Looked at like the others, then part of labels/balls.tsv.

    python -m eval.more sheets NAME [NETDIR]     marks from p .3, more than 10 px from every spot judged so far -> data/eval/more_NAME + labels/more_NAME.tsv
Codes go to labels/more_NAME.txt (label.py's letters); label.final() reads them."""
import sys

import numpy as np

from eval import label, real, split


def judged():
    have = {}
    for q in label.chosen():
        have.setdefault(int(q['i']), []).append((float(q['x']), float(q['y'])))
    for f in sorted(label.LAB.glob('more_*.tsv')):
        for q in label.read(f):
            have.setdefault(int(q['i']), []).append((float(q['x']), float(q['y'])))
    return have


def sheets(name, src=split.MODELS):
    models, net = split.pin(src)
    eyes, net = split.eyes(models)
    have, out = judged(), []
    for which in ('dev', 'hold'):
        if which == 'hold':
            split.look('labelling', 'spots of this net shown to be judged by eye; no score was computed', True, net)
        for r, tri, _ in real.frames200(which):
            i, k = int(r['i']), 1920 / int(r['w'])
            for x, y, rad, p in real.peaks(*real.maps(eyes, tri), .3):
                if all(np.hypot(x - a, y - b) * k > 10 for a, b in have.get(i, [])):
                    out.append([i, round(float(x), 1), round(float(y), 1), round(2 * float(rad), 1), round(2 * float(rad), 1)])
    with open(label.LAB / f'more_{name}.tsv', 'w', encoding='utf8', newline='\n') as f:
        f.write('n\ti\tx\ty\tw\th\n')
        f.writelines('\t'.join(map(str, [n, *q])) + '\n' for n, q in enumerate(out))
    print(net, len(out), 'spots')
    label.sheets(Q=label.read(label.LAB / f'more_{name}.tsv'), name='more_' + name)


if __name__ == '__main__':
    label.low()
    dict(sheets=sheets)[sys.argv[1]](*sys.argv[2:])
