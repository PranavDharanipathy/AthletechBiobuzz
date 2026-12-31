# TESTING.md — test integrity (forced regulation)

A test is evidence about the robot. A test made to pass instead of made true is worse than no test: it says "works" when
nobody knows. Every agent and person follows this; `bb guard` enforces it (pre-commit hook, `bb check`,
the Claude Code Stop hook). No exceptions, no bypass flags (`--no-verify` included).

## Cheating (never)
- Deleting, skipping, renaming away or `Assume`-skipping a failing test.
- Loosening a tolerance, threshold or margin, or lowering a count, so a test passes.
- Editing an expected value to whatever the code now outputs, without an independent source (a tool, a hand calculation, a
  measurement, a log).
- Giving a test more time, more tries, a friendlier seed or an easier scenario so it passes.
- Changing the Sim's model of the world (the plant, the person, the balls) to suit the code instead of the robot's data.
- Setting a field of the code under test inside a test so it passes, when the robot doesn't run that way.
- Catching an exception in a test, or asserting less, so a failure can't show.
- Bending the translator, `go/jrt` or the sim's stand-ins so the Go does something the robot's Java doesn't.
- Reporting "tests pass" when some fail, were skipped, or weren't run. Calling a failure "pre-existing" without running it on
  the clean commit.

## Instead
- A test fails: find out why. The code is wrong -> fix the code. The test is wrong -> prove it (independent source) and fix
  the test without weakening what it checks. Can't tell -> ask the user.
- A feature is removed: its tests go with it, and the ledger says what coverage is lost and what replaces it.
- A test must change: keep or raise its strength. Measure the real value first, then set the bar from it (not from the old bar).
- `bb test` keeps a pass only while the program, its variables and its files are the same, and says how many it kept; `-fresh` runs all.
- Say exactly what ran: "N of M pass; X fails (also fails on HEAD: checked)".

## The ledger (`TEST_LEDGER.md`)
`./bb guard` compares every test file (`go/simtest`, every other `_test.go` and `testdata` in `go/`, `go/jrt`'s asserts, `TeamCode/src/test`) with HEAD and finds: deleted
files, removed tests, fewer asserts, changed or removed assert lines, changed numbers, added skips / `Assume` / `recover` / early returns,
fields of the code set inside an existing test, and changed shared helpers/fields (they move every test). Each finding needs
`## <key>` in `TEST_LEDGER.md` with `change:`, `why:`, `evidence:`, `approved:`.
- No entry: **error** (commit blocked, `bb check` fails, the agent can't end its turn).
- `approved: pending`: **warning**. The agent tells the user, who reads it and writes `approved: <name> <date>` or reverts.
- **Agents only ever write `approved: pending`.** Approving your own weakening is cheating.
- **Standing approval (Pranav, 2026-12-11: "i approve of this always, stop asking me for approval"):** an agent writes
  `approved: Pranav <date> (standing approval)` on an entry it adds and doesn't ask. Everything else holds: every weakened, removed or
  rewritten test still gets its full entry (change, why, evidence), never weaken or re-fit a test to make code pass, and the final
  message still names each new entry in one line so Pranav can veto it.
- A new test that sets a field of the code under test (a Sim stand-in for a real value) gets an entry too, unasked.
- Entries stay as history after commit; the guard only checks changes against HEAD.
