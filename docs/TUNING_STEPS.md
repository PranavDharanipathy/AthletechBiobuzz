# Flywheel and shot table: from robot off to match code

About 30 minutes, 60 POLLEN shots. All buttons are gamepad 1. Buttons and screen texts are checked against the code (2026-12-31); these steps haven't been done on the robot yet.
What the tuners do inside: [FLYWHEEL_AGENT.md](../TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Tuners/FlywheelAgent/FLYWHEEL_AGENT.md).

## 1. Robot off: check these
- [ ] **Left intake motor's power lead** (`leftintake`, Expansion Hub 2, motor port 0). It had no power on 06-29.
- [ ] Both flywheel motors (`shooter`, `shooter2`): power lead and encoder cable, motor end and hub end. Tug each one.
- [ ] New belts on, tight. The wheel turns freely by hand, nothing rubs, no ball in it.
- [ ] Hood screws tight, hood where it stays. Moved it later = do all of this again.
- [ ] Charged battery, 12.5 V or more, and a second one ready.

## 2. Put today's code on the robot
1. Connect the robot, press Run in Android Studio, wait until it's installed. Old code on the robot has none of the new checks.
2. Unplug the computer.

## 3. Intake check (1 min)
1. `RedTeleOp`, START (**the flywheel spins from START**). Hold **left trigger** 10 s, nothing in the intake.
2. "Intake encoder" says **ok**: go on. **"LEFT / RIGHT INTAKE MOTOR GETS NO POWER"**: STOP, fix that lead, again.

## 4. `Flywheel Autotuner` (1-3 min, no balls)
1. INIT: read BATTERY. Under 12.3 V: other battery. Hands, hair and cables away from the wheel.
2. **START. Press nothing.** It goes to full speed by itself. **B** = stop.
3. **PASS**: go on. If it also says "TOO SLOW FOR: 33 in ...": charged battery or freer belts, or live without those distances.
4. **FAILED**: do what the "Why" line says, run it again. Don't go on without a PASS: the next tuner would take the last wheel that passed, the one with the old belts.

## 5. `Flywheel Shot Tuner` (10-15 min, about 60 shots)
1. Turret straight forward by hand, no ball touching the wheel. INIT: **X** = blue, **B** = red. It has to say "wheel result ... on the flywheel" with a number higher than 20280629-185133 (that's the old belts).
2. START. The CELL on your half has to be **up**. It tips after about 8 balls: put it back up every 2 bursts.
3. **Corner:** into your GARDEN corner, front on the GARDEN's wall, side on the other wall, stop, **MAIN** (PS / guide). Drive out, square in again, **MAIN**. Nothing may lie in the corner. It asks again before 33 in, before the check up close, and after a lot of driving.
4. **Each burst:** drive where the big line says, stop, wait for **"LOAD 4"**, put 4 in (**left trigger** takes them in), hold **right trigger** until it's empty, let go.
5. **Count:** only the misses. **Dpad up / down** = row, **right / left** = number, then **Y**. All 4 in = just **Y**.
   - SHORT = too low, LONG = too high, WIDE = left or right, STAYED = still in the robot. Never swap SHORT and LONG.
   - Not sure, or the CELL was down: **X** throws the burst away. Already entered: **X** takes the last one back.
   - It didn't notice the shots: **A**, then count.
6. It goes 45 in, 66, 33, one burst at 38, three at 54. **Stay until it says DONE.** Stopped before that = matches keep the old table.
7. DONE says what's missing ("Not closer than 42 in" = the wheel is too slow, or it missed there).

If something is on the screen:

| It says | Do |
|---|---|
| "GETS NO POWER" or "DOESN'T TURN OR ISN'T READ" | **STOP the OpMode before you touch it** (it tries the wheel again every 5 s). Plug it in, start this tuner again |
| "RELOCALIZE" | the corner, MAIN twice |
| "FLYWHEEL OFF (B)" | you pressed B: press it again |
| "TURRET CUT OFF" | free the turret, **Y** |
| "the wheel can't do ..." | nothing: it moves the station and looks again |
| "FAILED: ..." | nothing is used. Do what it says, start this tuner again |

## 6. Try it before you build
Still in the Shot Tuner after DONE: shoot 4 from 36, 45 and 60 in. **36 in is the weak spot**: in the Sim about 1 table in 15 is wrong at 36-39 in without saying so. Misses there: run step 5 again.

## 7. Into the match code
1. Connect the robot, press Run. The Build window has to say both:
   - `flywheel model and gains from <run>`
   - `shot table from <run> written into ...ShooterConstants.java`
2. It says "fits a hood of ... deg, the code has ...": tell the agent, the build doesn't change that number.
3. Neither line, or "skipped": `./bb flywheel-agent list` shows the runs and why.
4. `RedTeleOp` / `BlueTeleOp`: corner, **MAIN** once, then **left + right trigger** to shoot. "SHOT" says ok, "Flywheel motors" says ok. Shoot 4 from 36, 45 and 60 in.
5. Commit `TunedConstants.java`, `ShooterConstants.java` and `logs/`.

Do it all again after new belts, another wheel, motor or hood. The autos use the same table.
