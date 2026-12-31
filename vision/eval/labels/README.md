# Labels: what they are and how sure

One looker (agent L), 2026-12-30, no second person. No people identified; pictures stay in `vision/data` (git-ignored), only text is here.
Frames: `frames.tsv`, 100 `dev` (only from the 18 videos in `train/clips.py` DEV) + 100 `hold`, drawn at random with a fixed seed, about 70 % from moments with flights. The dev part checked against the trainer's list and folder: no overlap.

| File | What |
|---|---|
| `look1.txt` | first look: whole frames at 1920 px, nothing drawn on them |
| `look2.txt` | second look: t-1, t, t+1 at 2 x and more of 2328 spots (my first look, a net from p .3, everything yellow that moves), source not shown |
| `look3.txt` | third look, five frames, for the 143 spots where the two differed or couldn't tell |
| `more_*.tsv/.txt` | marks of a later net nobody had judged, ONE look |
| `balls.tsv` | the result. f flying, g rolling or carried, s still, d second spot on a ball, u can't tell. px of the clip's frame |
| `flights.tsv`, `shots.tsv` | 458 scanner tracks that rise and fall near 1 g; how each ends: in, out, bounced, ?, none (no shot at a CELL) |

**Flying balls: 420 (196 dev, 224 hold)**
- Of 355 I was sure of in the first look, 341 were flying in the second (96 %). 38 flying balls were unsure in the first look, 22 not seen in it.
- Both looks missed some: a later net's marks showed 6 more (1 dev, 5 hold: pale balls in the washed-out hall and one over a screen). In a random 280 of 3100 weaker spots I found none, so up to 1.1 % of those
  (about 33 balls) could still be missing at 95 %. Pale balls in front of white are the likely ones: recall there is flattered.
- 52 spots "can't tell" count for nobody. Balls found through a net's mark (6) flatter that net a little.
- Resting and rolling balls are NOT complete: only those some detector or I pointed at. Piles in CELLs and FLOWERs are labelled in part. Good enough to say what a false mark is, not for a recall of resting balls.
- Centres: from the ball's colour (about 1-2 px), some by eye (3-5 px), a handful from a net's mark (`centre` in balls.tsv). Only the colour ones enter a centre error. A large ball that overlaps its old place shows
  only a crescent as 'new': found on 12-30 by the cause finder, about 30 centres sat 5-20 px off. They are now the middle of the whole ball, checked by eye.

**Ends of shots: 348 dev and hold tracks, two looks (another cut, other moments, shuffled), 11 of 268 differed and were settled with 16 frames in a row**
- in 203, out 13, bounced 4, can't tell 48, no shot 80. **Only 17 of the 220 sure ones aren't "in"**: a program that always says "in" gets 92 %. N5 on these clips must be read by kind, never as one number.
- "none" had one look. The 80 `train` tracks had one look and give no number.
