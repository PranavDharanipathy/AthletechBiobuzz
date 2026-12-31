# Shot Cam: the laptop tunes the flywheel table

The webcam watches your shots, measures where each ball crosses the CELL's opening and works out the wheel speed for every distance, 33 to 72 in.
You drive, load 4 and hold the trigger. **Only tried on a made-up robot and painted pictures so far, never with a real webcam, robot or ball**: count along and don't trust it blindly.

## Set up (5 minutes)
1. Flywheel Autotuner has passed on these belts, battery charged, nobody behind the HIVE.
   Once per HIVE: measure the CELL's opening with a tape. **20 in** between the inner edges of the two straight colored sides of the front ring, where the balls go in (over the outer edges
   it is 21, don't take those, nor the frame). More than 1/2 in off: tell the programmer first. Shot Cam takes its scale from the HIVE, and from a small one it makes a wrong table, mostly without a warning.
2. Laptop on a table beside the field: about 4 ft outside YOUR alliance's side wall, one tile from the middle toward the half you shoot from, camera 3 to 4.5 ft up. Your whole
   HIVE is in the picture. Then nobody touches the laptop or the table.
3. Driver Hub: **Flywheel Shot Tuner**, INIT, START. Drive into the GARDEN corner, press MAIN.
4. USB cable from the laptop (A) to the robot (C). Double-click **Shot Cam**. The page opens by itself.
5. Press **Click corners** and click the 4 lower corners of the CELL that is up: 2 at the opening, 2 at the back rim, outer edge, any order. Always, also when the drawing looks right: the
   program can mistake red seats for the HIVE. Be exact, the round magnifier helps: drag a point, or move the yellow one with the arrow keys, then **Use these**. They don't fit: the points
   come back, check each one. Sometimes it asks for 2 or 3 feet of the HIVE's legs too. If somebody moves the laptop, you click once more; for a tipped HIVE or new light you don't.
You don't have to test anything before: the first minutes are the test. By itself it sets the camera and reads back whether it obeyed, finds the HIVE, paints 40 balls into the picture and
looks for them, and talks to the robot. Then your first 4 balls are the proof: `First burst: 4 of 4 balls seen, the height two ways 0.3 in apart, the distance 0.8 in off the robot's`. Load
all 4 and count what really went in. Small numbers (under 1 and 3) are good. What is off is said in one sentence with one thing to do.

## Shoot
Do what the big sentence says (the Driver Hub shows it too):
1. **DRIVE TO 54 in. LOAD 4.** Within 4 in is fine. The blue ring on the field picture shows a good spot.
2. **HOLD THE RIGHT TRIGGER until it is empty.** Every burst needs a new press. Letting go stops it.
3. **DON'T MOVE.** It watches and says `3 IN, 1 SHORT`.
4. **TIP THE HIVE to empty it, tip it back, press: It's empty.** If the program sees the tip it goes on by itself. In some rooms it can't: then the button, and maybe one question (is the
   HIVE back in its place and still?). Use the same CELL all session.

About 9 stops to learn, then 3 to check. If the check passes the table is saved on the robot. Then STOP the OpMode and press **Put it into matches**: until that says so, matches
use the old table. If the check fails twice, the old table stays and the page says why.

**STOP: the space bar** (click the page once first) or the red button. Letting go of the trigger stops too. One ball already past the blocker can still fly.

## The five lights
Green OK, yellow LOOK (goes on), red FIX (doesn't shoot), `?` it doesn't know yet. The words under a light say what to do.

| It says | Do |
|---|---|
| The camera sends no pictures | Close Zoom, Teams, the Camera app; start Shot Cam again |
| The camera is switched off on purpose | Nothing is broken: Shot Cam is still being built, the lock goes when it is finished |
| Windows is cropping the picture | Windows camera settings: Automatic framing off. Can't find it: press Try again, it takes the picture as it is |
| Only 18 new pictures a second | You can go on, the balls count less. More light helps |
| No HIVE found / too little of the HIVE is seen | Turn the laptop until the whole HIVE is in the picture, or Click corners. Under orange (sodium) lamps expect to click |
| Closer by 2 in / Farther by 3 in | The robot won't take a speed for where it stands. Drive that far |
| Does the drawing sit on the HIVE? | Look closely at the edges, answer honestly |
| I find only 20 of 40 painted balls | Too dark: move the laptop 2 ft, turn it away from the lamp, or a lamp on the HIVE, then Try again |
| Glare hides the balls | The pink boxes in the picture show where. Do the one thing it says, then Try again. If the glare moves later, it tests again by itself |
| I can measure the height but not always whether it stayed in | You can go on: the heights alone make the table. Those balls say NOT SURE |
| Start Flywheel Shot Tuner / plug the laptop in | As it says. USB A-to-C, not C-to-C |
| Drive into the GARDEN corner, press MAIN | The robot has lost its place |
| The laptop or the HIVE moved / The HIVE is not where it was | That burst doesn't count. Same spot again |
| Your shots are measured again | Your clicks put the HIVE elsewhere, and the laptop had not moved: the old place was wrong. What can't be measured again isn't counted |
| 3 bursts in a row don't count | It says what the last one was: look at that first, then Try again |
| Let go of the sticks / The turret does not reach / The wheel does not get to its speed / ... | What the robot has been waiting for over 5 seconds, with what to do |
| 2 of 4 balls not seen | They don't count as misses. Keep people out of the way |
| BELTS SLIPPING | Stop the robot, look at both belts. Changed one: Start over. Tight and dry: **I looked**, then only new balls count. Red again: they slip, fix them first |
| The balls don't start where the robot says | Square into the GARDEN corner once more, slowly, MAIN. Again: is the HIVE on its mark, does the drawing sit on it (Click corners)? |
| SAVED, BUT TEST IT FIRST | It couldn't confirm the size of the HIVE. 4 balls from 42 in, 4 from 72 in: more than 2 of 8 miss = don't use the table |
| My ruler is off | It has already measured the HIVE, the lens and all your shots again by itself. Does the drawing sit on the HIVE? Put the laptop 2 ft farther left or right, Start over |
| A yellow line under the picture (balls all to one side, the shooter changed, ...) | What I suspect, and what to look at. You can go on |
| SHOT CAM IS NOT RUNNING | Start it again: it goes on at the same stop |

A ball judged wrong: click it in "Last balls" and say what it was. Wrong stop: **Undo last stop**. It's stuck on something: **Start over** (the old session stays on the disk).

Nothing helps: unplug the laptop, start Flywheel Shot Tuner again and count by hand. Not with slipping belts, fix those first.

## Something went wrong: send this folder
Everything can be worked out again at home, also when the first try was bad. The name is at the bottom of the page, the folder is `vision/sessions/<that name>`. Close Shot Cam, right-click the
folder, Compress to ZIP, and give the ZIP to Pranav on a USB stick or in a private message. Write down what you saw and how many balls really went in. People can be in the pictures: don't
post it anywhere public. Don't press **Delete old pictures** before.
Inside: the camera's pictures of every burst (also thrown-away ones), `about.json` (versions, net, camera, settings asked and read back), all the robot sent, every decision.

## For the curious
- Everything is in `vision/sessions/<time>/`: the camera's own pictures, the robot's numbers, each decision. Pictures of people stay on this laptop; **Delete old pictures** removes them.
- `python -m shotcam` from `vision/`: `--rehearse` (made-up robot, person and pictures, no camera, no cable: try it at home; `--fast` = quicker person), `--replay DIR` (the same session computed again: it says what differs, and `DIFFERENT` if a ball, a decision or the table does), `--selftest`.
- The program can't drive and can't shoot: only a person's fresh press on the trigger opens the blocker, and only while the laptop sees the HIVE.
- How it works: [notes/DESIGN.md](./notes/DESIGN.md). Robot side: `Utility/ShotLink/SHOTLINK.md`.

| File | What |
|---|---|
| `app.py` | the steps, the words, `Safety` (the only place that may say "the laptop sees it") |
| `worker.py` | `Brain`: jobs in, results out; its own process, restarted when it hangs |
| `session.py` | the folder. `jobs.jsonl` + raw files are the truth, all else follows from them |
| `trust.py` | the checks, grades and the doctor |
| `page.py`, `page.html` | 127.0.0.1:31667, only for the browser Shot Cam opened |
| `rehearsal.py`, `extra.py` | `--rehearse`; the Explain and Put-it-into-matches buttons |
