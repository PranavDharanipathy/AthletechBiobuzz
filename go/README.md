# go/: everything that isn't robot code

One Go program, `bb`: it checks that TeamCode compiles, runs the tests and sims on the robot's own code, reviews it, tries changes to
it, reads the logs and writes tuned numbers back. The robot itself stays Java 8 in `TeamCode`.

**Install:** Go 1.27+ (`winget install GoLang.Go`, Mac: `brew install go`) and Android Studio (its JDK and SDK are found on their own;
else set `JAVA_HOME`). ffmpeg on PATH for the video tools. Nothing else: standard library only.
**Run**, from the repo root: `./bb <command>` (Git Bash, Mac), `bb <command>` (cmd). It rebuilds itself when its sources change, so the
first call takes a while.
**Mac, Linux:** nobody has run it there yet. The sims and tests link the system's SQLite, so they need a C compiler (Mac: `xcode-select --install`; Debian, Ubuntu:
`sudo apt install gcc libsqlite3-dev`); bb says so if it's missing, and `build`, `check`, `lint`, `guard`, `review` work without. Go rounds `a*b + c` once on new Macs, Java twice: bb
builds with `-gcflags=all=-d=fmahash=qn` there, and a `go` command of your own needs `GOFLAGS=-gcflags=all=-d=fmahash=qn` too.

## The ten that matter

| Command | What |
|---|---|
| `bb cycle` | after every edit: build, tests, every check. Last line = verdict; exit 0 green, 1 red, 3 red with only the known failure. `bb watch` does it on each save |
| `bb test [regex]` | the tests alone. Regex on `Class.method`; `-v` prints, `-fresh` uses no cached passes |
| `bb build` | does all of TeamCode compile, for the Android the hub has |
| `bb apk` | the real app through Gradle. Only this proves the apk builds |
| `bb review` | instant code review; `--pack <dir>` cuts a big diff for the fast-review workflow |
| `bb evolve` | is another constant or another version of the code really better, on seeds it never saw |
| `bb sim`, `bb profile` | the sims, predictions and the robot profile ([Sim/README.md](../Sim/README.md)) |
| `bb check` | docs, WIPTest, safety lint, auto clearance, test guard. Has to be clean before a turn ends |
| `bb logs move` | every log off the robot, verified ([LOGS.md](../LOGS.md)) |
| `bb robotlog summary last` | what happened in the newest run |

`bb help` lists the rest (swarm, tuning, fmt, the video and tuner tools). The Python tools and the Java Sim they replaced: DEV_NOTES 2026-12-30.

## Layout

| Folder | What |
|---|---|
| `cmd/bb` | the program; `imports.go` names every package with a command |
| `gen/robot` | the robot's Java as Go. Generated on every cycle, git-ignored, never edited |
| `translate` | the translator (Java, on javac's own trees), `robot-files.txt`, SDK stand-ins in `stubs`: [TRANSLATE.md](./translate/TRANSLATE.md) |
| `jrt` | what the JDK does, in Go, bit for bit: [API.md](./jrt/API.md), [COLLECTIONS.md](./jrt/COLLECTIONS.md) |
| `sim` | the sims. Never imports `gen/robot`, or every robot edit compiles all of it again |
| `sim/simcode` | the sims that run the robot's code, and `bb sim`'s command line |
| `simtest` | the tests, one file per old JUnit class, test data in `testdata` |
| `internal/cycle`, `daemon`, `gotest` | build, javac server, test runner: [CYCLE.md](./internal/cycle/CYCLE.md) |
| `internal/known` | reads `simtest/known-failures.txt`: failures that aren't news |
| `internal/evolve`, `review`, `swarm` | [EVOLVE.md](./internal/evolve/EVOLVE.md), `bb review --rules`, the `swarm` skill |
| `internal/tools/<name>` | one package per tool |
| `internal/logdirs`, `robotlog` | where logs are, how to read them |
| `.bb` | caches and the built programs, git-ignored |

## How the robot's Java becomes Go

`translate/robot-files.txt` lists the classes the sims run. On every cycle a hot javac reads them and `translate` writes `gen/robot`, so a
test always runs the code that goes on the robot; nobody writes a Go copy of a robot class. `velocity` becomes `Velocity`,
`Foo.bar()` `Foo_bar()`, a constructor `NewFoo()`. Math is fdlibm, as `StrictMath`; `GOAMD64=v1` stays, v3 changes the last bits.

## Adding things

- **A robot class to the sims:** its path into `robot-files.txt`. No hardware beyond `translate/stubs`; time from `Utility/Clock`.
- **A test:** `simtest/<name>_test.go`, `package simtest`:
  ```go
  func TestHoodTest_staysInTravel(t *testing.T) {
  	jrt.RunTest(t, "HoodTest.staysInTravel", func(r *jrt.TestRun) {
  		r.Test(func() { /* robot.NewHood()..., jrt.Assert_... */ })
  	})
  }
  ```
  Many seeds: `atOnce(n, f)`. A log: `replayColumns`. Changing or removing a test: [TESTING.md](../TESTING.md) and a ledger entry.
- **A sim:** `sim/` for physics, `sim/simcode` if it runs robot code; its command goes in `simcode/main.go`.
- **A tool:** `internal/tools/<name>/` with `cli.Register("<name>", "help", run)` in `init`, plus a line in `cmd/bb/imports.go`. Child
  processes through `internal/proc` (hidden on Windows).
- **A rule:** a mistake that happened: `internal/tools/safetylint` (blocks through `bb check`). Something a reviewer should see:
  `internal/review/rules_*.go`, its name in `ruleList`, a case in `rules_test.go`.
- **A scorer for evolve:** EVOLVE.md.

`bb cycle` also runs bb's own tests (`jrt`, `translate`, `internal`) when something in there changed since they passed, `bb selftest` only those. For one package while you work:
`go test ./<package>` from `go/`. `./jrt` and `./translate` compare with real Java.
