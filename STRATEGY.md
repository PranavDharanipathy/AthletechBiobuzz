# STRATEGY.md

How we win BIOBUZZ: the game in numbers, what's worth doing, plans for AUTO / TELEOP / the last minute, and how we spend build,
test and tune time. Sources: Competition Manual TU12 [CM] (ftc-resources.firstinspires.org/ftc/game/manual), FTCScout records
(to 2026-12-05), Escape Velocity's build thread (Chief Delphi), biobuzz-strategy-lab (community, unofficial). Researched
2026-12-09. Re-check the manual's Team Updates each event; mark anything new with its source.

## The game in numbers [CM 10.1-10.5, Tables 10-2..10-4]

- **Timing**: AUTO 30 s (timer 2:30->2:00), 8 s transition, TELEOP 2:00. At **1:00** FLOWER scoring opens and all NECTAR may
  enter. 0:20 whistle, 0:00 buzzer. No powered movement in the transition or after 0:00.
- **Points**:

| Action | AUTO | TELEOP | Judged |
|---|---|---|---|
| LEAVE (off the perimeter wall) | 3 | - | end of AUTO |
| PARK (partly in own LOADING ZONE) | 5 | 5 | end of AUTO / end of match |
| HIVE TIP (up CELL becomes down, damper touches) | 20 | 20 | tips done before TELEOP count AUTO |
| each element in our upward CELL | - | 2 | after the match, at rest |
| each element in an owned FLOWER (owner = top-most NECTAR) | - | 2 | after |
| Bottom NECTAR bonus (per FLOWER, lowest NECTAR) | - | 5 | after |
| each element in a GARDEN (garden's colour) | - | 1 | after |

- **RP**: win 3, tie 1; **SWARM** 1 (alliance LEAVE + PARK ≥ 16); **POLLINATOR** 1 at ≥ 4 TIPS, another at ≥ 7. Rank ties: avg
  points without fouls, then avg TIPS, then avg AUTO.
- **Fouls**: MINOR 5, MAJOR 20 to the opponent. 2 yellows = red = DQ for that match.
- **Elements**: 40 POLLEN (2.8 in): 4 per FLOWER, 4 per GARDEN, 4 preload per robot. 16 NECTAR (3.6 in): 3 start in each
  alliance's up CELL, 5 per alliance area; the human player enters **one per TIP of our HIVE**, the rest at 1:00, into our
  LOADING ZONE.
- **TIP threshold**: not official. Community: 7 POLLEN don't tip it, 8 do; 1 NECTAR ≈ 1.67 POLLEN. **The first TIP (3 NECTAR
  already in) goes on the 4 preload alone (Pranav 2026-12-11)**; later TIPs start from an empty CELL: ~8 POLLEN.

## What's worth doing (points per ball and per second)

- HIVE: ~20 / 8 = **2.5 per POLLEN**, all match, uncontested, and it builds RP. NECTAR in a TIP is worth ~1.67 POLLEN.
- Up CELL at the end: 2 per element (an unfinished TIP still pays). A TIP spills the old CELL, but 20 > 8 × 2.
- FLOWER: 2 per element, last 60 s only, stolen by a higher NECTAR. GARDEN: 1. Bottom NECTAR: 7 (5 + 2), cheap if a robot can.
- **So: TIPS are the game.** Elite alliances reach ~13 TIPS (288 points: AUTO 56-76, TELEOP 212-232, FLOWER 0). A TIP every
  ~9 s of TELEOP per alliance is the bar. Escape Velocity: 8-POLLEN TIP in 4.76 s from first ball, ~44% bounce-outs with
  backspin.
- Cycle limit: **≤ 4 elements controlled** (G407; our LM3 M10 DQ was a 5th). A TIP is 2 loads of POLLEN (or 1 load + NECTAR). Cycle time = drive +
  collect 4 + shoot; our shooting is fast (balls 0.17 s apart), so **collecting and driving decide our TIP rate**.

## The upward CELL alternates halves (affects code and driving)

Each HIVE's two CELLs open toward opposite halves of the field; only the **up** CELL scores, and every TIP swaps which one is up.
At setup red's up CELL faces the audience half, blue's the scoring half [CM; FIELD.md]. So after TIP 1 the scoring robot must
be on the **other half**, and so on each TIP.
- **Our code today** (`Shooter`) picks the CELL by the robot's half, not by which CELL is up. On the wrong half it aims at the
  down CELL: wasted balls, possible foul for hitting the HIVE's outside, and it can stop a TIP mid-swing (10.5.1). **S1 (to
  build, ask Pranav)**: track the up CELL (start state per alliance, toggle per TIP from a driver button and/or AprilTag
  orientation under the CELL) and warn/rumble when on the wrong half.
- **Alliance plan**: one robot scores per half and they alternate, or both follow the up CELL. Agree before each match.

## AUTO plan

- Solo floor: preload TIP (20) + LEAVE (3) + PARK (5) = **28**. Our Preload + Park does exactly this; 2 Tip Flowers adds a second
  TIP from FLOWER POLLEN (48 + whatever stays in the CELL).
- Both robots shoot at **our one HIVE**: the first preloads TIP it, then the up CELL is on the other half; the second robot's 4
  don't TIP alone. Best pair: we TIP with preload, partner shoots its preload into the new up CELL and adds 4+ more, or vice
  versa. Decide who goes first by start positions.
- Stay on our side (columns A-C red, D-F blue; G402). Don't launch at a HIVE that's mid-TIP. AUTO PARK both robots: SWARM needs
  16 and LEAVE 6 + AUTO PARK 10 = 16 already.

## TELEOP plan

1. Cycle TIPS on the up CELL; switch halves after each TIP (S1). Collect from the floor (spilled POLLEN, every TIP spills one
   CELL), FLOWERS (FIArm) early, GARDENS when near.
2. NECTAR: the human player enters one per TIP; use it in the HIVE if our intake/shooter can take 3.6 in NECTAR (Q2), else leave
   it to a partner who can, or for a FLOWER at 1:00.
3. Last minute: keep TIPPING if a TIP can finish; at the end the up CELL still pays 2 per ball. **PARK** (5) only when no TIP can
   complete: from our cycle times, leave ~4-6 s for the drive (measure). Bottom NECTAR in a FLOWER is 7 if a robot can do it.
4. Never: hold 5+ elements, pin > 3 s, touch/push the HIVE, catch falling balls under a tipping HIVE (G409), eject balls
   off the field (G405, MAJOR each), cross into the other side in AUTO.

## How we spend our time (build, code, test, tune, drive)

- Rank work by **points per match it adds × how sure**: TIP rate first (collect speed, then shot %), then AUTO reliability (28-48
  points every match), then SWARM/PARK habits, then FLOWER/NECTAR extras.
- Every event: MATCH_REVIEW.md on all our matches -> top 3 point losses -> fixed and sim-tested before the next event.
- Measure, don't assume: cycle time, balls per TIP, shot %, AUTO success rate, park time, fouls. Track them per event in the
  review REPORTs; knowledge into `evolution/`.
- Driver practice is a system too: practice the half switch, the 4-ball limit, the 1:00 calls and park timing.
- Testing ladder: single-mechanism tests -> WIPTest -> tuners at match load -> full TeleOp with a timer -> practice matches.

## Scouting and alliances

- FTCScout per event (`match_review.py scout`): OPR, avg TIPS, AUTO points. Pick partners whose AUTO doesn't fight ours for the
  same preload TIP, who can TIP alone, and ideally handle NECTAR/FLOWERS (what we don't).
- In a match: agree who TIPS first in AUTO, who works which half, who parks when, who handles NECTAR.

## Open questions (answer with experiments; write the result here)

- Q1 First TIP: 4 preload (Pranav 2026-12-11). Still open: how many POLLEN tip it from empty (~8?), how long a TIP takes to register.
- Q2 Can our intake and shooter take NECTAR (3.6 in)? What CELL speeds score it?
- Q3 How many elements can our robot hold? Must be ≤ 4 by design (G407).
- Q4 Our cycle time from each source (floor, FLOWER, GARDEN) and park time from typical spots.
- Q5 Where do bounce-outs come from with our (backspin) shot? Does a flatter/slower shot stay in?
