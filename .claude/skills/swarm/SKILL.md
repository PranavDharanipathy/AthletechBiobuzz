---
name: swarm
description: Many agents build one job at once, even in one file (bb swarm, swarm-build workflow). Use for coding jobs with 3+ separable parts, one big file to change in many places, or a hard part worth racing.
---

# Swarm

**Speed matters more than token cost** (Pranav, 2026-12-29): use as many agents as there are parts that don't wait for each other.
Tests are never weakened for it (TESTING.md), and the lead answers for the result.

## Worth it?
- Yes: 3+ parts of ~100+ lines each that meet at interfaces you can write down; the same change in many files; a hard part with
  several plausible designs (race it).
- No: under ~150 lines in all, or every part needs the one before it. Do those alone. Not sure how the code works yet: first a few
  readers at once, then decide.

## The lead, in minutes
1. **Contract** (one file, 1-3 pages). It's what makes parallel work fit, so every interface is exact:
   - each function another slice calls: full signature, units (ticks/s, in, deg, s), sign, ranges, what null/NaN/empty does;
   - numbers with their source; file formats with an example line; who owns which file; what "done" is: the check command;
   - the repo rules that apply, and how to run commands on this PC (no terminal windows: the hidden launcher, spelled out).
   Compile the interfaces (stubs) before anyone starts: a typo there costs everyone.
2. **Slices**: `bb swarm plan <job> <file>... --agents N` cuts by members and prints what each slice uses of the others: put those
   signatures in the contract. Split by file first, inside a file second. Slices of equal work: the slowest one is the wait.
3. **Start all of them in one message** (or the workflow). Don't wait for a slice to start one that doesn't need it.
4. While they build: write the integration test, answer questions, don't code in their files.

## Several agents in one file
| Case | Tool |
|---|---|
| File exists, agents change different parts | `plan`, each agent `claim`s, then `edit` / `replace-member` |
| New file, or a rewrite | contract with `// @@part <id>` lines around signatures: `parts --contract`, `parts --put`, then `weave` |
| Hard part, several designs | `race`: whole versions, one score command, best that passes everything wins |

```
bb swarm plan hood Sys/A.java --agents 4          slices, line ranges, members, what each uses of the others
bb swarm claim hood s2 --by coder2                 others' edits can't get into it now
bb swarm read Sys/A.java update                    text + id for --was
bb swarm edit Sys/A.java --by coder2 --job hood <<'EOF'
@@old
exact current text
@@new
new text
@@end
EOF
bb swarm status hood                               who has what, idle claims, CONFLICT lines
bb swarm release hood s2 --by coder2 --done
bb swarm undo hood --by lead                       every file as before (--agent coder2: only that one's edits)
```
- `edit` finds the old text in the file **as it is now**, under a lock, all edits or none. Refused = read what it prints, merge, send
  again. Never answer a refusal by writing the whole file with Write or Edit: that is how work gets lost.
- `--from <file>` instead of stdin when the text can't go in a command line. JSON works too: `[{"old": "...", "new": "..."}]`.
- Everyone may add to `s0` (imports, fields). A new method belongs to whoever adds it.
- Edits made outside the tool are noticed (`status`: "changed outside bb swarm") and never overwritten.
- A claim idle over 15 min can be taken with `claim --force`; look at the agent first.

## Racing
`bb swarm race <job> <file> --entries dirA,dirB --check "go test ./x" --score "go test -run NONE -bench Solve ./x" --best low [--take --by lead]`
- Each entry is a folder with its whole version of the file. Each runs in isolation: an overlay on the live tree when it's Go and the
  commands are all `go ...`, else a copy of the repo (no logs: `--with logs/x`). Commands run from `go/` for Go files, else the root.
- The score command prints `score: <number>` (a count of work or an error is best), or ns/op of Go benchmarks counts: those run 3 times,
  the last 2 taking turns. Any failure = can't win. The current file runs too (`now`) and stays unless it's beaten by more than the
  noise. Test files can't be raced. With 15 agents on the PC, times are mostly noise.
- Write the score **before** the entries, from what the robot needs, and don't change it once they run. Give each racer a different
  approach, not the same prompt. Read the winner for cheating (special cases for the test).

## Who does what
- **Coders**: Sonnet, `robot-coder`, one slice each. **Reviewers**: Opus, one per 2-4 slices, start the moment those finish, read every
  line and fix it themselves. **Integrator**: one Opus, the only one running the full build. **Attackers**: 2-3 Opus that wrote nothing,
  each with its own angle, prove bugs with a repro. **Lead**: reads the diff, runs the whole check itself, docs, ledger, git.
- Only one agent runs gradle in the tree.

## The PC (24 threads, 32 GB, Pranav works on it)
- 16 agents think at once at no cost; builds are what hurts: 2 heavy processes per agent, 1 with 10+ agents, below normal priority.
- Coders compile their package, not the repo. `race` runs 3 at a time and limits their threads (`--jobs`).
- No windows: every process hidden, servers too.

## Workflow tool
`.claude/workflows/swarm-build.js` does all of the above:
```
Workflow({name: 'swarm-build', args: {
  contract: 'C:/.../CONTRACT.md',                  // path, or the text itself
  check: 'bb check',                               // must pass at the end
  rules: 'how to run commands on this PC ...',     // goes to every agent, word for word
  job: 'hood',
  slices: [
    {id: 'model', files: ['go/sim/hood.go'], spec: '...'},
    {id: 'fit', files: ['go/internal/tools/hood/fit.go'], spec: '...', race: {n: 3, score: 'go test ...', best: 'low', ways: ['least squares', 'grid + polish', 'table']}},
  ]}})
```
Two slices may name the same file: their coders then get the `bb swarm edit` rules. A raced slice has a job of its own,
`<job>-<slice>` (two races of one job would take each other's winner): undo it there too. It returns `pass`, `open`, the bugs found and all reports.
`pass: true` is an agent's word: run the check yourself.

## Prompts to paste
**Coder**: "Read <contract> completely first. Build slice <id>: <spec>. You own <files>; touch nothing else. Others build the other slices
now: code against the contract, not their files. [Shared file: change it only with `bb swarm edit <file> --by <id> --job <job>`.] Compile
and test your part. Never loosen a test. Report: files, decisions the contract didn't cover, exact output of what you ran, what isn't done."

**Racer**: "... Write your whole version into <dir>/<file path>, not into the repo. Your approach: <way>. It's judged by `<score command>`."

**Reviewer**: "Read <contract>. These slices are finished: <ids, files, reports>. You wrote none of it. Check every line against the contract:
numbers, units, signs, edge cases, claims the code doesn't back. Test with inputs they didn't think of. Fix it yourself. Report what was wrong."

**Integrator**: "Everyone is finished; only you write now. Make `<check>` pass by fixing code, never tests. Give its exact last output."

**Attacker**: "You wrote none of this. Angle: <edge inputs | timing and failure | tests that can't fail>. Prove every bug with a command
you ran in a scratch folder. Change nothing in the repo."
