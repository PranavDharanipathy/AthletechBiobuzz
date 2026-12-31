"""Panoramas and the texture array: room patches, cloth, stickers with wrong patterns, the BIOBUZZ sign, score boards."""
import glob, os
from concurrent.futures import ThreadPoolExecutor
import cv2
import numpy as np
from scenes import BOARDS, DATA, SIGN, STICKERS, STRIPES

VAL = {"garage", "school_hall", "autoshop_01", "old_hall", "crossfit_gym", "machine_shop_02"}
SKIP = {"yaris_interior_garage"}


def rooms():
    """name -> (8K jpg, hdr or None)"""
    hdr = {}
    for d in ("datasets/hdri1k/hdr", "render/hdri"):
        for f in glob.glob(os.path.join(DATA, d, "*.hdr")):
            hdr[os.path.basename(f)[:-4].removesuffix("_1k")] = f
    out = {}
    for d in ("datasets/pano8k", "render/hdri"):
        for f in sorted(glob.glob(os.path.join(DATA, d, "*.jpg"))):
            n = os.path.basename(f)[:-4]
            if n not in SKIP:
                out[n] = (f, hdr.get(n))
    return out


def read(name, files):
    jpg, hdr = files
    bg = cv2.imread(jpg)
    if bg.shape[1] > 8192:
        bg = cv2.resize(bg, (8192, 4096), interpolation=cv2.INTER_AREA)
    bg = cv2.cvtColor(bg, cv2.COLOR_BGR2RGB)
    if hdr:
        h = cv2.imread(hdr, cv2.IMREAD_UNCHANGED)[:, :, :3][:, :, ::-1].astype("f4")
        h = cv2.resize(h, (1024, 512), interpolation=cv2.INTER_AREA)
    else:                       # no HDR of this one: the lamps are what the photo has blown out
        h = (cv2.resize(bg, (1024, 512), interpolation=cv2.INTER_AREA) / 255.0).astype("f4") ** 2.2
        h *= 1 + 12 * np.clip((h.min(2, keepdims=True) - .8) / .2, 0, 1)
    return name, bg, np.clip(h, 0, 2e4)


class Pool:
    """keeps a few panoramas on the GPU, reads the next one on the side"""

    def __init__(s, eng, rng, names=None, size=3):
        s.eng, s.rng, s.size = eng, rng, size
        s.all = rooms()
        s.names = sorted(names or s.all)
        s.ex = ThreadPoolExecutor(1)
        s.next = None
        for i in range(size):
            s.swap()

    def _ask(s):
        n = s.names[s.rng.integers(len(s.names))]
        s.next = s.ex.submit(read, n, s.all[n])

    def swap(s):
        if s.next is None:
            s._ask()
        name, bg, h = s.next.result()
        s._ask()
        s.eng.add_env(bg, h, name, s.size)
        prints(s.eng, s.rng, bg)


def lin(a):
    return (np.asarray(a, "f4") / 255) ** 2.2


def patch(rng, bg, sizes=(200, 1000)):
    s = int(rng.integers(*sizes))
    y, x = int(rng.integers(800, max(bg.shape[0] - 900 - s, 801))), int(rng.integers(0, bg.shape[1] - s))
    return cv2.resize(bg[y:y + s, x:x + s], (256, 256), interpolation=cv2.INTER_AREA)


def cloth(rng):
    c = rng.integers(0, 255, (2, 3)).astype(float)
    im = np.full((256, 256, 3), c[0], "u1")
    k = rng.random()
    if k < .3:
        for x in range(0, 256, int(rng.integers(16, 64))):
            im[:, x:x + int(rng.integers(4, 24))] = c[1]
    elif k < .7:
        for _ in range(int(rng.integers(1, 4))):
            cv2.putText(im, "".join(chr(rng.integers(65, 91)) for _ in range(int(rng.integers(2, 7)))), (int(rng.integers(0, 90)), int(rng.integers(60, 240))), int(rng.integers(0, 5)), rng.uniform(1, 4),
                        [float(q) for q in c[1]], int(rng.integers(3, 14)), cv2.LINE_AA)
    else:
        im = np.clip(im + cv2.resize(rng.normal(0, 40, (12, 12, 3)), (256, 256), interpolation=cv2.INTER_CUBIC), 0, 255)
    return im


def sticker(rng):
    """four black squares with random cells: never a real tag, never the same twice"""
    im = np.full((256, 256, 3), int(rng.uniform(215, 252)), "u1")
    for u in (-6.5, -2.75, 2.75, 6.5):
        n, s = int(rng.integers(6, 11)), 3.25 * rng.uniform(.9, 1.05)
        cell = np.zeros((n, n)) + rng.uniform(5, 45)
        cell[1:-1, 1:-1] = np.where(rng.random((n - 2, n - 2)) < .5, 245, cell[0, 0])
        w, h = int(s / 17 * 256), int(s / 5 * 256)
        x, y = int((u + rng.normal(0, .12)) / 17 * 256 + 128 - w / 2), int(128 - h / 2 + rng.normal(0, 5))
        x, y = np.clip(x, 0, 256 - w), np.clip(y, 0, 256 - h)
        im[y:y + h, x:x + w] = cv2.resize(cell, (w, h), interpolation=cv2.INTER_NEAREST)[..., None]
        if rng.random() < .8:
            cv2.putText(im, "ID %d" % rng.integers(1, 99), (int(x), int(min(y + h + 14, 252))), 0, .35, (40, 40, 40), 1, cv2.LINE_AA)
    im[:24] = rng.choice([(200, 40, 45), (40, 50, 190), (240, 240, 240)])
    return im


def sign(rng):
    im = (np.zeros((256, 256, 3)) + [214, 190, 78]).astype("u1")
    dark = (30, 28, 22)
    for cx in list(range(0, 40, 9)) + list(range(216, 262, 9)):
        for cy in range(0, 262, 48):
            cv2.ellipse(im, (cx, cy + (24 if cx % 2 else 0)), (5, 26), 0, 0, 360, dark, 2, cv2.LINE_AA)
    cv2.rectangle(im, (40, 0), (216, 255), (222, 200, 96), -1)
    word = (np.zeros((90, 470, 3)) + [222, 200, 96]).astype("u1")
    cv2.putText(word, "BIOBUZZ", (6, 74), 1, 6.3, dark, 14, cv2.LINE_AA)
    im[70:200, 112:212] = cv2.resize(word, (100, 130), interpolation=cv2.INTER_AREA)
    cv2.putText(im, "::", (50, 170), 0, 2.6, dark, 7, cv2.LINE_AA)
    cv2.rectangle(im, (74, 80), (104, 100), dark, -1)
    cv2.rectangle(im, (74, 118), (98, 134), dark, -1)
    cv2.rectangle(im, (74, 152), (106, 170), dark, -1)
    im[:6] = im[250:] = dark
    return im


def board(rng):
    im = (np.zeros((256, 256, 3)) + rng.choice([(20, 40, 90), (10, 10, 10), (30, 90, 160), (240, 240, 240)])).astype("u1")
    for _ in range(int(rng.integers(2, 7))):
        a, b = rng.integers(0, 256, 2), rng.integers(20, 160, 2)
        c = [(235, 200, 30), (200, 30, 40), (30, 60, 200), (250, 250, 250), (15, 15, 15)][rng.integers(5)]
        cv2.rectangle(im, [int(q) for q in a], [int(q) for q in a + b], c, -1)
    cv2.rectangle(im, (70, 60), (190, 180), (245, 245, 245), -1)
    cv2.putText(im, "%d:%02d" % (rng.integers(0, 3), rng.integers(60)), (72, 140), 0, 1.7, (10, 10, 10), 5, cv2.LINE_AA)
    return im


def prints(eng, rng, bg):
    for i in rng.choice(32, 12, replace=False):
        eng.layer(int(i), lin(patch(rng, bg)))
    for i in 32 + rng.choice(16, 6, replace=False):
        eng.layer(int(i), lin(cloth(rng)))
    for i in STICKERS:
        eng.layer(i, lin(sticker(rng)))
    for i in BOARDS:
        eng.layer(i, lin(board(rng)))
    if eng.envs and len(eng.envs) == 1:
        for i in range(32):
            eng.layer(i, lin(patch(rng, bg)))
        for i in range(32, 48):
            eng.layer(i, lin(cloth(rng)))
        eng.layer(SIGN, lin(sign(rng)))
        s = np.full((256, 256, 3), 240.0)
        for x in range(0, 256, 32):
            s[:, x:x + 16] = 20
        eng.layer(STRIPES, lin(s))
