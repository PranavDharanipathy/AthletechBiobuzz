# Why: a1_s0@5571ee56 fp16 cuda:0, 100 dev frames, p >= 0.3
23 flying balls missed, 191 false marks. Written by `python -m eval.why net`; pictures in data/eval/why.

## Missed balls
| one thing changed | balls it brings back | only this one does |
|---|---|---|
| busy room behind: made plain | 17 of 23 | 0 |
| ball too pale: its colour x 1.8 | 15 of 23 | 1 |
| too large: half the size | 13 of 23 | 1 |
| overlaps its old place: pictures 2 steps away | 12 of 23 | 0 |
| light has a colour: made neutral | 8 of 23 | 1 |
| too bright: .4 x the light | 8 of 23 | 0 |
| too small: 2 x the size | 7 of 23 | 0 |
| crop alone | 7 of 23 | 0 |
| another ball near: removed | 6 of 19 | 0 |
| noise or blocks: smoothed | 6 of 23 | 0 |
| camera moves: held still | 6 of 23 | 0 |
| too dark: 4 x the light | 3 of 23 | 0 |
| long streak: pressed round | 1 of 4 | 0 |
| nothing: unknown | 1 | 58:1111,583 |

Missed by clip: DnMONDSvPd8 4, OWhxMzci9P4 4, 0fcxhiDK4ik 3, 0xuCGAAgc4k 3, R7aMMV7TSXI 3, S1qn8NhtOgA 2, VlaRRecj1-A 2, 8sWHOID8hF8 1, bGphou3cJjw 1

## False marks
no ball 86, resting POLLEN 69, rolling or carried 36. 191 drawn, 160 of them also fire on the crop alone:
| one thing changed | marks it takes away |
|---|---|
| its motion: held still | 160 of 160 |
| its colour: made grey | 160 of 160 |
| its small shape: blurred | 76 of 160 |
| the camera moves: held still | 48 of 151 |

Most false marks by clip: 9H1gg_0h4Tw 32, VJnJ6ZrE0mM 29, S1qn8NhtOgA 18, o4KXMoj3d74 16, 8sWHOID8hF8 15, 2SspkRy6XVw 13, VlaRRecj1-A 12, 0fcxhiDK4ik 9
