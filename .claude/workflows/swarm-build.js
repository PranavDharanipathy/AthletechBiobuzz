export const meta = {
  name: 'swarm-build',
  description: 'Many agents build one job at once: a coder per slice (races on hard ones), Opus reviewers as slices finish, one integrator, then attackers',
  whenToUse: 'The lead has a written contract and 3 or more slices that can be coded at the same time. args: {contract, slices:[{id, spec, files, race?}], check, rules?, job?, reviewEvery?, attack?, heavy?}. See the swarm skill.',
  phases: [
    { title: 'Code', detail: 'robot-coder per slice, all at once; races where asked' },
    { title: 'Review', detail: 'an Opus reviewer per few slices, as soon as they finish' },
    { title: 'Integrate', detail: 'one Opus agent makes the check pass' },
    { title: 'Attack', detail: 'Opus agents that wrote nothing try to break it' },
  ],
}

const input = typeof args === 'string' ? JSON.parse(args) : args
if (!input || !input.contract || !Array.isArray(input.slices) || !input.slices.length || !input.check) {
  throw new Error('swarm-build needs args {contract, slices:[{id, spec, files, race?}], check}: contract is the text or the path of the contract, check the command that must pass')
}
// ./go/a.go and go\\a.go are one file: two coders who spell it differently must still get the shared-file rules
const plain = f => String(f).replace(/\\/g, '/').replace(/^(\.\/)+/, '').replace(/\/{2,}/g, '/')
const slices = input.slices.map(s => s && Array.isArray(s.files) ? { ...s, files: [...new Set(s.files.map(plain))] } : s)
const job = input.job || 'build'
const heavy = input.heavy || 2
const reviewEvery = input.reviewEvery || 3
const ids = {}
for (const s of slices) {
  if (!s.id || !s.spec || !Array.isArray(s.files) || !s.files.length) throw new Error(`slice ${JSON.stringify(s.id)} needs id, spec and files`)
  if (!/^[A-Za-z0-9_-]{1,40}$/.test(s.id)) throw new Error(`slice id ${JSON.stringify(s.id)}: letters, digits, _ and - only`)
  if (s.race && s.files.some(f => /_test\.go$|\/src\/test\/|(^|\/)simtest\/|\/testdata\//i.test(f))) throw new Error(`slice ${s.id} races a test file: versions of code race against the tests, tests don't race`)
  if (ids[s.id.toLowerCase()]) throw new Error(`two slices are called ${s.id}`)
  ids[s.id.toLowerCase()] = true
}
if (!/^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/.test(job)) throw new Error(`job name ${JSON.stringify(job)}: letters, digits, . _ - only`)

const users = {}, seen = {}
for (const s of slices) for (const f of s.files) {
  const k = f.toLowerCase()
  ;(users[k] = users[k] || []).push(s.id)
  seen[k] = seen[k] || f
}
const shared = f => users[f.toLowerCase()].length > 1
const sharedFiles = Object.values(seen).filter(shared)
// bb takes job names of 64 characters at most
const raceJob = (s, k) => `${job.slice(0, 63 - s.id.length - (k ? 3 : 0))}-${s.id}${k ? '-' + k : ''}`
if (sharedFiles.length) log(`edited by several coders at once through bb swarm: ${sharedFiles.join(', ')}`)
if (!input.rules) log('no args.rules: agents get no word on how to run commands on this PC (hidden launcher)')
if (slices.length > 16) log(`${slices.length} slices, 16 agents run at a time; the rest queue`)

const contract = input.contract.length < 400 && !input.contract.includes('\n')
  ? `THE CONTRACT: read ${input.contract} completely before anything else. It is the spec: interfaces, units, numbers, rules.`
  : `THE CONTRACT (the spec: interfaces, units, numbers, rules):\n${input.contract}`
const head = `You are one of several agents building one job ("${job}") in this repo at the same moment.
${input.rules ? input.rules + '\n' : ''}${contract}

Rules for everyone:
- Speed matters more than tokens: run independent commands and reads at the same time, don't wait for others, don't ask; decide, and say what you decided.
- Never weaken, skip, delete or re-fit a test, never tune the Sim's world to suit the code (TESTING.md). A test that fails for a real reason is reported, not quieted.
- No git command that changes anything. At most ${heavy} heavy processes of yours at once.
- Your report is data for the lead: what you ran and its exact output. "Not done" beats a claim.
`
const swarmHow = by => `Files several coders change at once: ${sharedFiles.join(', ')}. Change those ONLY with \`bb swarm edit <file> --by ${by} --job ${job}\` (or replace-member); it reads old text -> new text from stdin or --from <file>, applies it to the file as it is now, and shows what's there if your anchor moved. Never write such a file whole and never use Edit or Write on it.\n`

const REPORT = {
  type: 'object',
  properties: {
    done: { type: 'string' },
    files: { type: 'array', items: { type: 'string' } },
    evidence: { type: 'string', description: 'exact commands and their output' },
    decisions: { type: 'string', description: 'what the contract did not cover, numbers that were guessed' },
    not_done: { type: 'string' },
  },
  required: ['done', 'files', 'evidence', 'decisions', 'not_done'],
}
const REVIEW = {
  type: 'object',
  properties: {
    fixed: { type: 'array', items: { type: 'string' }, description: 'file:line, what was wrong, what it is now' },
    open: { type: 'array', items: { type: 'string' }, description: 'what is still wrong and who has to act' },
    evidence: { type: 'string', description: 'exact commands and their output' },
  },
  required: ['fixed', 'open', 'evidence'],
}
const CHECKED = {
  type: 'object',
  properties: {
    pass: { type: 'boolean', description: 'true only if the check command itself just passed on the tree as it is' },
    output: { type: 'string', description: 'the end of the check output, as printed' },
    changed: { type: 'array', items: { type: 'string' } },
    open: { type: 'array', items: { type: 'string' } },
  },
  required: ['pass', 'output', 'changed', 'open'],
}
const BUGS = {
  type: 'object',
  properties: {
    bugs: {
      type: 'array',
      items: {
        type: 'object',
        properties: {
          file: { type: 'string' },
          line: { type: 'integer' },
          what: { type: 'string', description: 'input or state -> wrong result' },
          repro: { type: 'string', description: 'command or test that shows it, with its output' },
          severity: { type: 'string', enum: ['breaks', 'wrong', 'minor'] },
        },
        required: ['file', 'what', 'repro', 'severity'],
      },
    },
    tried: { type: 'string', description: 'what was attacked and held' },
  },
  required: ['bugs', 'tried'],
}

const quoted = t => `'${t.replace(/'/g, `'\\''`)}'`

const mine = s => {
  const own = s.files.filter(f => !shared(f))
  const both = s.files.filter(shared)
  return `${own.length ? `You own, and touch only: ${own.join(', ')}.\n` : ''}${both.length ? swarmHow(s.id) : ''}`
}

// one more try when an agent dies: its files are still there
const insist = async (prompt, opts) => {
  const r = await agent(prompt, opts)
  if (r) return r
  log(`${opts.label} died, starting another`)
  return agent(`${prompt}\nAn agent before you died on this same task. Its files may be in the tree: read them, keep what is good, finish the rest.`, { ...opts, label: `${opts.label} again` })
}

const code = s => insist(`${head}
YOUR SLICE "${s.id}":
${s.spec}

${mine(s)}Other coders build the other slices right now; code against the contract, not against their files. Compile and test your own part before you report.`,
{ label: `code ${s.id}`, phase: 'Code', agentType: 'robot-coder', schema: REPORT })

const race = async s => {
  const r = typeof s.race === 'object' ? s.race : { n: s.race === true ? 3 : s.race }
  const ways = r.ways || []
  const n = Math.max(2, r.n || ways.length || 3)
  const dir = k => `go/.bb/swarm/${job}/entries/${s.id}-${k}`
  const runs = await parallel(Array.from({ length: n }, (_, k) => () => insist(`${head}
YOU RACE on slice "${s.id}" against ${n - 1} other coders with the same task. The best version that passes every check goes in, whole.
${s.spec}

${ways[k] ? `Your way: ${ways[k]}` : `You are number ${k + 1} of ${n}: take an approach the obvious first idea would not be${k ? ', and not a small variation of it' : ', or do the obvious one as well as it can be done'}.`}
Do NOT touch ${s.files.join(', ')} in the repo. Write your complete version of each into ${dir(k + 1)}/<the same repo path>. Test it there with: bb swarm race ${raceJob(s, k + 1)} ${s.files.join(' ')} --entries ${dir(k + 1)} --score ${quoted(r.score || input.check)}`,
  { label: `race ${s.id} ${k + 1}/${n}`, phase: 'Code', agentType: 'robot-coder', schema: REPORT })))
  const inIt = runs.map((x, k) => x && k + 1).filter(Boolean)
  if (!inIt.length) return null
  const verdict = await insist(`${head}
Slice "${s.id}" was raced by ${inIt.length} coders. Their versions: ${inIt.map(dir).join(', ')}.
${s.spec}

Read all of them. A version that cheats (special-cases the tests, prints its own score, drops a requirement) is out: leave it off the entry list and say why. Then run
  bb swarm race ${raceJob(s)} ${s.files.join(' ')} --entries ${inIt.map(dir).join(',')} --score ${quoted(r.score || input.check)}${r.best ? ` --best ${r.best}` : ''}
and take the winner with bb swarm take ${raceJob(s)} --by ${s.id}. If a loser does one thing better, put that into the winner afterwards, and only keep it if the same race command still passes with a score at least as good. Their reports:
${JSON.stringify(runs.filter(Boolean))}`,
  { label: `judge ${s.id}`, phase: 'Code', model: 'opus', schema: REPORT })
  return verdict
}

const review = batch => insist(`${head}
You review and fix the work of ${batch.length} coder${batch.length > 1 ? 's' : ''}: ${batch.map(b => b.slice.id).join(', ')}. You did not write it. Read every line they wrote against the contract: wrong numbers, units, signs, interfaces, edge cases, missing parts, claims in the report that the code does not back. Test it hard, with inputs they did not think of. FIX what is wrong yourself, in their files (they are finished)${sharedFiles.length ? '; files several coders share only with bb swarm edit --by review-' + batch[0].slice.id + ' --job ' + job + ' (a refusal that names a claim: bb swarm status ' + job + ' says whose, bb swarm release it for a coder who is finished)' : ''}.
${batch.map(b => `--- ${b.slice.id}\nspec: ${b.slice.spec}\nfiles: ${b.slice.files.join(', ')}\nreport: ${JSON.stringify(b.report)}`).join('\n')}`,
{ label: `review ${batch.map(b => b.slice.id).join('+')}`, phase: 'Review', model: 'opus', schema: REVIEW })

phase('Code')
const ready = []
const reviews = []
const built = {}
const failed = []
let left = slices.length
const finished = (s, report) => {
  left--
  built[s.id] = report
  if (report) ready.push({ slice: s, report })
  else {
    failed.push(s.id)
    log(`slice ${s.id} was NOT built`)
  }
  while (ready.length >= reviewEvery || (left === 0 && ready.length)) {
    const batch = ready.splice(0, reviewEvery)
    reviews.push(review(batch).then(r => ({ slices: batch.map(b => b.slice.id), ...(r || { fixed: [], open: ['the reviewer died: this was not reviewed'], evidence: '' }) }),
      e => ({ slices: batch.map(b => b.slice.id), fixed: [], open: [`not reviewed: ${e.message}`], evidence: '' })))
  }
}
await parallel(slices.map(s => () => (s.race ? race(s) : code(s)).then(r => finished(s, r), e => {
  log(`slice ${s.id}: ${e.message}`)
  finished(s, null)
})))
const reviewed = await Promise.all(reviews)

const integrate = (why, label) => insist(`${head}
You integrate. Every coder and reviewer is finished; you are the only one who writes and the only one who runs the full build now. Make this pass, by fixing the code:
  ${input.check}
${why}
Run it again after your last change: pass is true only for a run of exactly that command on the tree you leave.`,
{ label, phase: 'Integrate', model: 'opus', schema: CHECKED })

phase('Integrate')
const notBuilt = failed.length ? `These slices were NOT built by their coders; build them first: ${JSON.stringify(slices.filter(s => failed.includes(s.id)))}\n` : ''
let state = await integrate(`${notBuilt}Reports: ${JSON.stringify(built)}\nReviews: ${JSON.stringify(reviewed)}`, 'integrate')
if (!state || !state.pass) {
  log('the check does not pass yet, a second integrator with fresh eyes')
  state = await integrate(`The integrator before you did not get there. What it left: ${JSON.stringify(state)}\n${notBuilt}`, 'integrate 2') || state
}

phase('Attack')
const lenses = Array.isArray(input.attack) ? input.attack : [
  'Edge inputs, wrong numbers, units, signs, empty and huge data, and everything the contract promises that the code does not do.',
  'Timing and failure: many at once, slow, killed half way, files or devices missing, stale state, restarts.',
  'Honesty: tests that were weakened, skipped or cannot fail, special cases for the tests, claims in the reports that do not hold. Break the code on purpose in a copy: a test must notice.',
]
const all = Object.values(seen)
const strike = round => parallel(lenses.slice(0, input.attack === 0 ? 0 : lenses.length).map((l, i) => () => agent(`${head}
You attack; you wrote none of this. Files: ${all.join(', ')}. Your angle: ${l}
Find real bugs and PROVE each with a command or a test you ran in a scratch folder. Change nothing in the repo. No style remarks, no maybes.${round > 1 ? ' Bugs of the last round were just fixed: check those fixes first.' : ''}`,
{ label: `attack ${round}.${i + 1}`, phase: 'Attack', model: 'opus', schema: BUGS })))

const found = []
let open = []
let unattacked = 0
for (let round = 1; round <= 2; round++) {
  const hits = await strike(round)
  unattacked += hits.filter(h => !h).length
  open = hits.filter(Boolean).flatMap(h => h.bugs)
  found.push(...open)
  if (!open.length) break
  log(`round ${round}: ${open.length} bugs`)
  const fixed = await integrate(`Attackers found these bugs. Reproduce each one first (one you can't reproduce goes to open with why), fix it, and keep its repro as a test where the repo has tests for that part:\n${JSON.stringify(open)}`, `fix ${round}`)
  if (!fixed) break
  state = fixed
  open = []
  if (round === 2) log('the fixes of round 2 were not attacked again')
}
if (unattacked) log(`${unattacked} attackers died; their angles were not covered`)

return {
  pass: !!(state && state.pass),
  check: input.check,
  output: state ? state.output : 'no integrator finished',
  open: [...(state ? state.open : []), ...open.map(b => `${b.file}: ${b.what}`)],
  not_built_by_coders: failed,
  attackers_that_died: unattacked,
  bugs_found: found,
  reviews: reviewed,
  slices: built,
}
