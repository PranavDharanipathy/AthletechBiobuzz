# Edit -> verdict (`bb build | test | cycle | watch | apk | server`)

Run from anywhere: `./bb cycle` (Git Bash), `bb cycle` (cmd). **The last line is the verdict, and the exit code says the same:**

| Last line | Exit | Means |
|---|---|---|
| `GREEN` | 0 | all of it |
| `RED, only the known failure` | 3 | nothing new: each failing test is in `go/simtest/known-failures.txt` and says to the letter what's written there |
| `RED  <time>  test, lint` | 1 | those steps have something new, or a known failure passes, is gone, is skipped or says something else |
| (error) | 2 | couldn't run |

`bb test` ends the same way. A new or changed line in `known-failures.txt` is a weakened test to `bb guard`: it needs its own TEST_LEDGER.md entry, one per message.
The verdict is about the files as they are when it's printed: a save during the run = it looks again; saves during three looks = `MOVED`
(exit 1). With a regex it says `only the tests like ...`: the rest wasn't looked at.

| Command | What |
|---|---|
| `bb build` | all of TeamCode through javac against the real SDK, in memory. Java 8 only, and only calls Android 7.1 (the hub) has |
| `bb test [regex] [-v] [-n 8] [-timeout 60s] [-fresh] [-now]` | the robot's Java -> Go -> the tests of `go/simtest`. Regex on `Class.method` |
| `bb cycle [--apk]` | both, plus every registered check (`check`, `lint`, `guard`; `fmt` only reports), at once |
| `bb selftest [-fresh] [-now]` | bb's own Go tests alone (below) |
| `bb watch` | a cycle on every save; a newer save drops the running one |
| `bb apk [-v] [gradle arguments]` | the real app, `--offline` first. Only this proves the apk builds |
| `bb server [stop]` | the hot javac: is it there, end it |

**Everything it keeps is in `go/.bb`** (git-ignored, safe to delete): `last.json` (the last test run), `times.tsv`, the executables,
`simtest.steps` (each step of the last build: from, to, processor time).

- **bb itself** (`build/self`): `bb.current` names the newest `bb-<hash>.exe`. It checks its own sources first and hands over to a
  new build, so it's never stale. A bb source that doesn't compile stops every command.
- **javac server** (`daemon`, `go/translate/Server.java`): one per repo, 127.0.0.1, random port and token, gone after 30 idle
  minutes. Checks only the changed files when nothing others can see of them changed.
- **Kotlin, R, FtcRobotController** (`daemon/products.go`): only gradle makes those classes. Changed bytes of the Kotlin, the resources,
  the vendor module or a gradle file (or no classes yet) = gradle `compileDebugKotlin` first, 6 to 45 s, and its errors count.
- **Compiling** (`build/fast.go`): the go command recompiles every package above a changed one. Here a package is compiled again only
  when its files or the export data below it changed, each as soon as what it imports is there. A longer method moves the lines under
  it, and those are in the export data, so declarations are padded to multiples of 512 lines first (`spread.go`; traces are turned
  back). `jrt` has assembler (C on a Mac), so the go command compiles it. `BB_PLAIN=1` = `go test -c`.
- **Macs, Linux** (`build/golang.go`): every go command and bb's own compile calls get the same settings. Not amd64: `-d=fmahash=qn`, or `a*b + c` is rounded once. Not Windows: cgo for
  SQLite (`jrt/sql_cgo.go`), but not for bb itself. `TestMac` builds a Mac's program on any PC, `TestWithC` a package in C; nothing has run on a real Mac.
- **What a robot change compiles**: a method's body: `robot` + link. What others see (a new field, method or constant, a method short
  enough to be inlined): also `sim/simcode` (the sims that run the robot's code) and `simtest`. Never `sim`: keep it free of
  `gen/robot` imports.
- **Tests** (`gotest`): static state is per process, so a slow test has its own and quick ones share one per class. Last run's
  failures first, then longest first. As many at once as processors and free memory allow (300 MB worth whatever is free), below normal priority: on a PC that other
  builds keep busy they wait their turn, `-now` runs them at normal priority.
- **Seeds at once** (`simtest/at_once_test.go`): `for i, r := range atOnce(n, f)` runs f(0..n-1) on goroutines; results, prints and the first
  failure come in order, as in a plain loop. Each has its own `SimClock`. f may not write anything shared (a new one: `go test -race`).
- **Log replays** (`simtest/replay_log_test.go`): `replayColumns` keeps the channels a test reads in `go/.bb/logs`, tied to the .gz by its
  size, time and checksum, with a checksum of their own. `-fresh` unpacks the logs again.
- **bb's own tests** (`own`, the step `go`): when a byte of `go/jrt`, `go/translate`, `go/internal`, `go/cmd`, `go/sim` or Go itself isn't what it was when they last passed, `go test` for the packages
  the change can reach: imports, and files of `go/` that code or a test names in a string (`graph.go`). What each package passed with is written to `go/.bb/own.passed` as it passes, so a stopped run counts as far as it got. Nothing changed =
  only file times are looked at, so a robot edit pays nothing. A change low down (`repo`, `job`, `build`) reaches nearly all of them, minutes on a busy PC: the cycle waits one
  minute longer than its other steps, then says in the verdict that they aren't through (the next one goes on from there, `bb selftest` stays until the end). Out of time (20 min) on a busy PC = once more at normal priority. If another bb is at it
  already, the same. Docs don't count. They don't see that the robot's code (`go/gen`) or a file outside `go/` changed: `bb selftest -fresh`.
- **Cached passes**: only when the executable, every variable and the bytes of every file the test looked at are the same (Go's test
  log plus all of `Sim/data`), and the line says so. Failures never. `-fresh` runs everything.
- **What can't fool it** (`build/wrong_test.go`): size and time stand for a file's bytes, but not after the PC was started again (a power cut
  keeps those and loses the bytes): then everything is read once, programs and packages by their hash. Saved and undone while it was
  read, a copied folder with its `go/.bb`, `go/gen` edited by hand, a cut list of tests, `BB_ROOT`, `BB_SET`, `JRT_*`, `GOFLAGS`,
  `GOOS` left in the shell: all noticed or ignored.
- **What can**: a file replaced by another one with the same size *and* time (`cp -p`), and what only the app's build sees (manifest,
  dexing): `bb apk`.
- **Timeout**: 60 s a test, with the line it hangs at. One that was only starved by a busy PC (its processor time against its usual, and whether any
  processor was free) gets a second try: five times as long, at normal priority.
