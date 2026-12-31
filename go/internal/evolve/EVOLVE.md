# bb evolve

Tries changes to the robot's constants (no rebuild: `BB_SET`) or code (`bb evolve code`) in the sims, many at once, and says whether
one is really better. Never writes to TeamCode. `bb evolve help` lists everything.

    bb evolve scorers | knobs TURRET_KP
    bb evolve sweep  FlywheelConstants.FEED_GATE_UNSEEN_MARGIN=10,20,34 --score flywheel-bursts
    bb evolve search TunedConstants.TURRET_KP_CLOSE=x0.5..x2 TurretConstants.TURRET_PREDICT_SECONDS=0..0.08 --score turret-course
    bb evolve compare --set "" --set "TurretConstants.TURRET_KP_SCALE=0.8" --score turret-match
    bb evolve code ../ideaA ../ideaB --score flywheel-bursts      (folders of changed Java files)
    bb evolve show | resume

**What a word means.** BETTER = on held-out seeds the search never saw, cost lower with p <= 2.5% (shared between finalists) in *every*
world, no guard worse, no test that fails with it and not without it, and the same bits from a fresh process. Everything else means keep
the code: NOT PROVEN (also when a world doesn't change at all), WORSE, OUT. BETTER is still only a sim: ask before deploying.

**Refused:** constants the sim's own robot or judge reads (moving the ruler; found in the scorer's Go files), and limits, directions and
cutoffs (`safety` in follow.go; `--allow-safety` to look).

**Constants that follow.** Java copies constants into others when classes load (`TURRET_KP_FAR = SCALE * TunedConstants...`), before
`BB_SET` acts. `follow.go` reads the Java and sets those too, or refuses if it can't. What it set is in the report.

**How it runs.** Scorers live in `scorers/_simtest/*.go` (tag `wire`), put into `go/simtest` with `-overlay` because they call test
files. The test binary is the worker: one process, one job at a time, jobs on stdin, answers on stdout with a checksum; statics go back
to their start values before each job. A job that kills its process is tried once more elsewhere, then it's out. Results are kept by
build + data + job, so a stopped run resumes and a repeated one is instant.

**A new scorer:** `Register` in `_simtest`, everything random from the seed, cost lower = better in a unit that means something,
worlds from what the logs leave room for, `Sim` = the types of the world and judge, `Guard` for what may not get worse.
