# MATCH_REVIEW.md

How the agent reviews our played matches from the event livestream, together with our robot logs and the event data, and
turns every problem into a fixed, verified, recorded change. Tool: `tools/match_review.py` (data in
`tuning-data/match-reviews/<event>/`). Game facts and plans: [STRATEGY.md](./STRATEGY.md). Shot-by-shot flywheel review of a
phone video is the older [docs/VIDEO_SHOT_REVIEW.md](./docs/VIDEO_SHOT_REVIEW.md).

## Inputs (ask for what's missing)

- **Video**: the event's livestream VOD file(s), or a URL. The tool reads local files only; downloading one needs the user's OK
  for that file (name, source, size), and `yt-dlp` isn't installed. One review folder per event; several VODs (days, fields)
  are `--video 0, 1, ...`.
- **Event code + our team number** -> `scout` pulls every match from FTCScout (no key): teams per alliance, scores with the
  BIOBUZZ breakdown, `actualStartTime`. Our matches, our alliance and partner come from that, not from guessing.
- **Our robot logs** for those matches (the build pulls them; `robot_log.py list`): one auto run + one TeleOp run per match.
- What the drive team remembers (driver notes beat nothing; ask).

## Steps

1. `new EVENT VOD... --team N`, `scout EVENT CODE`.
2. **Find the overlay** (bottom band: red left, blue right, timer centre; STRATEGY.md "Overlay"). `sheet` a few minutes, look,
   then `overlay --timer --red --blue` boxes; `glyphs` + `teach` until every digit 0-9 is known (from several frames); `read`.
3. **Split matches**: `matches` (timer 2:30->2:00 = AUTO, 2:00->0:00 = TELEOP; 8 s between). Check each with `sheet`. Pair them
   with FTCScout's list by order and `actualStartTime` (one known match fixes the clock offset; re-anchor each day). Fix by hand
   with `match`. `audio` finds horns/buzzers when the overlay is hidden.
4. **Find our robot, never guess**:
   - the overlay/FTCScout says our alliance and station; our auto's start pose (Constants/Autos) says where we start;
   - `field K --corners` (4 field corners, FieldConstants frame: (0,0) = audience-left red corner), then attach our runs
     (`match K --auto-run --teleop-run --alliance`) and `track`: our logged pose drawn on the video. Circle on a robot all
     match = that robot is ours and the sync is right. Tune `--auto-lag/--teleop-lag` (drivers press START a little after the
     field starts) until the circle sits on it from the first move;
   - circle drifts off later = **odometry drift** (a finding: measure it with `follow` on our robot);
   - our look (bumper colour, flag, shape) is in REALITY.md "How we look"; add it the first time.
   - Other robots: `follow K T --box` gives any robot's field path (partner, opponents, defence).
5. **Timeline**: `timeline K` merges score changes (both alliances) with our log events (auto steps, faults, shots, cell
   switches, relocalizations). Spot-check each score change with `sheet --roi` around it (OCR can misread a glyph; teach it).
6. **Look at everything**, period by period, with `sheet` around each event:
   - AUTO: did the plan run (steps, timing, shots, TIP, LEAVE, PARK)? Where did time go?
   - TELEOP: every cycle (collect -> shoot -> TIP): cycle time, balls per cycle, misses (log contacts + video), aim on the
     **upward** CELL, waits, collisions, defence, penalties (G407 5+ balls, pins, HIVE contact, crossing in AUTO).
   - Last 60 s: NECTAR, FLOWERS, PARK, the final TIP: right calls given the score?
   - Robot health from logs: loop time, battery, faults, brownouts, turret/flywheel errors (system knowledge in `evolution/`).
   - Strategy: our points vs the alliance's, the opponent's rate, what-if (STRATEGY.md numbers).

## For every problem (this is the review)

| Question | How to answer |
|---|---|
| What went wrong? | the moment on video + the log channels at that time; points it cost (STRATEGY.md values) |
| Why? (root cause, keep asking why) | logs, sims, code; human/strategy/mechanical/software/electrical |
| Why wasn't it fixed before? | search `evolution/`, DEV_NOTES, REALITY.md: unknown / known but untested on robot / deprioritized / regression / regime never tested (defence, low battery, match field) |
| How could it have been prevented? | the test, sim, checklist, log alarm or practice that would have caught it; add that too |
| Fix | code (sim-tested, switchable when it's control), constants, driver practice, strategy change, or a hardware request to the team |
| Verified? | Sim test / tool rerun / a test OpMode; then on the robot next time (say what to watch) |

Then **fix it** in the same session (code, tests, docs), ask first for hardware-affecting or driver-facing changes. Rank by points
lost × how often.

## Outputs

- `tuning-data/match-reviews/<event>/REPORT.md`: per match (score, our points, what went wrong, why, fix, status) and the event
  summary (biggest point losses, trends, what changed). Tracked in git; frames, glyphs and OCR CSVs are not.
- Lessons into `evolution/` (robot behaviour), STRATEGY.md (game plans, numbers), REALITY.md (how the robot really is), DEV_NOTES
  (decisions). The talk with the user starts from REPORT.md's top 3 point losses.
