export const meta = {
  name: 'fast-review',
  description: 'Parallel code review of a packed diff: several lenses per pack at once, then a skeptic that has to reproduce or refute each finding',
  whenToUse: 'After `bb review --pack <dir>`: pass <dir>/index.json as args (its packs, base and findings), then hand the returned findings and instant to ReportFindings',
  phases: [
    { title: 'Review', detail: 'every pack, 1-4 reviewers with different lenses' },
    { title: 'Refute', detail: 'one skeptic per batch of up to 6 findings' },
  ],
}

// args: {packs: [{id, path, lines, changed?, kinds?}], base, findings?, shell?, lenses?}
//   findings = what bb review found by itself: handed back as "instant", the agents are told not to repeat it
//   shell = how an agent may run commands here (left out: they only read), lenses = agents per pack (left out: by size)
const input = typeof args === 'string' ? JSON.parse(args) : args || {}
const packs = (input.packs || []).filter(p => p && p.path)
const base = input.base || 'HEAD'
//only what ReportFindings takes
const instant = (input.findings || []).map(f => ({ file: f.file, line: f.line, summary: f.summary, failure_scenario: f.failure_scenario || '', category: String(f.category).slice(0, 40), severity: f.severity === 'important' ? 'important' : 'nit' }))
if (!packs.length) return { findings: [], more: [], refuted: [], instant, note: 'no packs: run bb review --pack <dir> and pass its index.json' }

const LENS = {
  correctness: `CORRECTNESS. Walk every changed line with real values: wrong branch, wrong variable, sign, unit (ticks / degrees / radians / inches, motor or wheel speed, s / ms / ns), off by one, null, NaN (every comparison with it is false), integer division, division by 0, a caller that still expects the old behaviour, state left over from the last call, the last OpMode or the auto, something a "-" line did that nothing does any more, Red and Blue or left and right that no longer match.`,
  control: `CONTROL AND TIMING. The loop runs at about 33 Hz with spikes to 150 ms, commands take 0.12-0.17 s to act. Look for: a time step that is 0 or huge, integrals nothing bounds or that wind up while the output is clipped or cut off, derivatives of steps or noise, filters and timers that assume a loop rate, stale or late readings used as now, gains or limits that ring with that delay, two things driving one actuator, order inside the loop (caches cleared first, pose before drive), work or garbage every loop that slows it.`,
  hardware: `HARDWARE SAFETY. What does the robot do when this goes wrong: an actuator pushed past its travel or into a jam, power left on after Stop, a fault or a timeout, an encoder unplugged or reading 0, a hub reset in a match (outputs off, counts 0, pose 0), a servo never commanded again, one motor of a belt pair left behind or fighting the other, a wait with no time limit, a missing device that throws, hardware called from another thread, a dashboard value that is unsafe.`,
  sim: `SIM, TESTS AND DOCS. Does the Sim still run the code the robot runs, with the same constants, order and delays? Would the tests listed fail if this change were wrong, or do they only check what the code does now? Was a test, tolerance or simulated world weakened to pass? Is a changed behaviour untested? Does an md that describes this (or a number it states) no longer hold? Can the logs still show what changed?`,
  tool: `TOOLS. Wrong output, wrong exit code, an error swallowed or reported as success, files read or written in the wrong place or half written, a race between goroutines or processes, output order that depends on a map or on timing, something that only works on one OS or from one folder, a child process that shows a window or outlives its parent, input that is empty, huge, CRLF or broken, and tests that would pass with the code wrong.`,
}

const SEVERITY = `severity: "important" = wrong behaviour this change adds or makes worse; "pre_existing" = the bug was there before; "nit" = small. No style remarks, no praise, no "consider". An empty list is a fine answer; a wrong finding costs more than a missed nit.`
const TOOLS = input.shell ? `Commands only like this: ${input.shell}. Change no file of the repo.` : `Use only Read, Grep and Glob: no shell commands, no edits.`

const FINDING = {
  type: 'object',
  additionalProperties: false,
  required: ['file', 'line', 'summary', 'failure_scenario', 'category', 'severity', 'short_summary'],
  properties: {
    file: { type: 'string', description: 'repo-relative path' },
    line: { type: 'integer', description: 'line in the file as it is now' },
    summary: { type: 'string', description: 'the defect in one sentence' },
    failure_scenario: { type: 'string', description: 'concrete inputs or state -> what the code does -> what goes wrong' },
    category: { type: 'string', description: 'kebab-case, at most 40 characters' },
    severity: { type: 'string', enum: ['important', 'pre_existing', 'nit'] },
    short_summary: { type: 'string', description: 'at most 60 characters' },
  },
}
const FOUND = { type: 'object', additionalProperties: false, required: ['findings'], properties: { findings: { type: 'array', items: FINDING } } }
const VERDICTS = {
  type: 'object',
  additionalProperties: false,
  required: ['verdicts'],
  properties: {
    verdicts: {
      type: 'array',
      items: {
        type: 'object',
        additionalProperties: false,
        required: ['n', 'verdict', 'proof'],
        properties: {
          n: { type: 'integer' },
          verdict: { type: 'string', enum: ['CONFIRMED', 'PLAUSIBLE', 'REFUTED'] },
          proof: { type: 'string', description: 'the trace with values and file:line, or what makes it impossible' },
          line: { type: 'integer', description: 'the right line if the finding has the wrong one' },
          severity: { type: 'string', enum: ['important', 'pre_existing', 'nit'] },
          failure_scenario: { type: 'string', description: 'corrected, if the finding had it partly wrong' },
        },
      },
    },
  },
}

// who reads a pack: each inner list is one agent. Few packs get an agent a lens, many packs share
function lenses(p) {
  const kinds = p.kinds && p.kinds.length ? p.kinds : ['robot']
  const robot = kinds.some(k => k === 'robot' || k === 'sim')
  const only = k => kinds.every(x => x === k)
  if (only('docs')) return [['sim']]
  let all = robot ? ['correctness', 'control', 'hardware', 'sim'] : only('test') ? ['correctness', 'sim'] : ['correctness', 'tool']
  if (robot && kinds.includes('tool')) all = [...all, 'tool']
  const changed = p.changed || p.lines || 0
  let n = packs.length <= 5 ? all.length : packs.length <= 25 ? 2 : robot ? 2 : 1
  if (changed < 60) n = Math.min(n, 2)
  if (changed < 12) n = 1
  if (input.lenses) n = input.lenses
  n = Math.max(1, Math.min(n, all.length))
  const out = Array.from({ length: n }, () => [])
  all.forEach((l, i) => out[i % n].push(l))
  return out
}

function readIt(p) {
  const step = 500
  const parts = Math.max(1, Math.ceil((p.lines || 1) / step))
  if (parts === 1) return `Read ${p.path} (all of it).`
  const at = Array.from({ length: Math.min(parts, 12) }, (_, i) => i * step + 1).join(', ')
  return `Read all of ${p.path}: ${p.lines} lines, so ${parts} Read calls with limit ${step} at once, offsets ${at}${parts > 12 ? ', ...' : ''}.`
}

function reviewPrompt(p, set) {
  return `You review one pack of a diff against ${base} in an FTC robot repo. ${readIt(p)} It holds the changed code with its callers, callees, constants, tests and docs; you need no other file. Only when a finding hangs on something that isn't in it, look that one thing up. ${TOOLS}

Look at it through ${set.length > 1 ? 'these lenses, one after the other' : 'this lens; other reviewers have the others'}:
${set.map(l => '- ' + LENS[l]).join('\n')}

Report only what you can give a concrete failing case for: these values or this state, this line does that, so this goes wrong. Follow the value through the code in the pack before you report; if a guard elsewhere in the pack stops it, it isn't one. file:line is the number printed in front of the line. Leave out what the pack lists as already found.
${SEVERITY}`
}

function refutePrompt(p, batch) {
  return `You are the skeptic for ${batch.length} finding${batch.length > 1 ? 's' : ''} from a code review (diff against ${base}). The code under review is packed in ${p.path} (${p.lines} lines); the repo itself is the truth, so open the files the findings name and whatever they call. ${TOOLS}

For each one try to prove it wrong: look for the guard, the caller that never passes that value, the constant that makes it impossible, the order that prevents it, the test that covers it. Then decide:
- CONFIRMED: you traced it with concrete values through the real lines and it does fail (write the trace), or you ran it.
- PLAUSIBLE: nothing rules it out, but it hangs on something only the robot can show (say what).
- REFUTED: it can't happen, the line doesn't say that, it is meant that way (a comment or md says so), or the failing case doesn't follow.
Not sure and no trace = REFUTED. Correct the line, the severity or the scenario when they are off. One verdict for every n.

${batch.map((f, i) => `n=${i} [${f.severity}, ${f.category}] ${f.file}:${f.line}\n  ${f.summary}\n  ${f.failure_scenario}`).join('\n')}

${SEVERITY}`
}

const RANK = { important: 0, pre_existing: 1, nit: 2 }
const words = s => new Set(String(s).toLowerCase().match(/[a-z_][a-z0-9_]{3,}/g) || [])
function alike(a, b) {
  if (a.file !== b.file) return false
  const gap = Math.abs((a.line || 0) - (b.line || 0))
  if (gap > 12) return false
  const x = words(a.summary), y = words(b.summary)
  let same = 0
  for (const w of x) if (y.has(w)) same++
  const share = same / Math.max(1, Math.min(x.size, y.size))
  //one line can have two bugs of one category: only the same words make them one
  return share >= (gap <= 2 ? 0.4 : 0.6)
}
//an absolute path: from the repo's folder on, else from the first folder of the repo that is in it
const clean = f => {
  let file = String(f.file).replace(/\\/g, '/').replace(/^\.\//, '')
  if (/^([A-Za-z]:)?\//.test(file)) file = file.replace(/^.*?\/AthletechBiobuzz[^/]*\//, '').replace(/^([A-Za-z]:)?\/.*?\/(?=(TeamCode|Sim|go|tools|docs|evolution|tuning-data|\.claude)\/)/, '')
  return { ...f, file }
}
function dedup(list) {
  const out = []
  for (const f of list) {
    const old = out.find(o => alike(o, f))
    if (!old) {
      out.push({ ...f, votes: f.votes || 1 })
      continue
    }
    old.votes += f.votes || 1
    if (RANK[f.severity] < RANK[old.severity]) old.severity = f.severity
    if (f.verdict === 'CONFIRMED') old.verdict = 'CONFIRMED'
    if (f.failure_scenario.length > old.failure_scenario.length && f.failure_scenario.length < 900) old.failure_scenario = f.failure_scenario
  }
  return out
}

const plan = packs.map(lenses)
const total = packs.reduce((n, p) => n + (p.changed || 0), 0)
log(`${packs.length} packs, ${total || '?'} changed lines, ${plan.reduce((n, l) => n + l.length, 0)} reviewers`)

const lost = []
const unread = []
const refuted = []
const done = await pipeline(
  packs,
  async (p, _, i) => {
    const got = await parallel(plan[i].map(set => () =>
      agent(reviewPrompt(p, set), { label: `pack ${p.id}: ${set.join(' + ')}`, phase: 'Review', schema: FOUND, effort: 'medium' })))
    got.forEach((g, k) => { if (!g) lost.push(`pack ${p.id}: ${plan[i][k].join(' + ')}`) })
    if (!got.some(Boolean)) unread.push(p.id)
    return dedup(got.filter(Boolean).flatMap(g => g.findings || []).map(clean))
  },
  async (found, p) => {
    if (!found.length) return []
    // the ones that matter first, together with what is next to them in the file
    const order = [...found].sort((a, b) => a.file.localeCompare(b.file) || a.line - b.line)
    const size = 6
    const batches = []
    for (let i = 0; i < order.length; i += size) batches.push(order.slice(i, i + size))
    const judged = await parallel(batches.map((b, k) => () =>
      agent(refutePrompt(p, b), { label: `pack ${p.id}: skeptic${batches.length > 1 ? ' ' + (k + 1) : ''} (${b.length})`, phase: 'Refute', schema: VERDICTS, effort: 'high' })))
    return batches.flatMap((b, k) => b.map((f, n) => {
      const v = judged[k] && (judged[k].verdicts || []).find(x => x.n === n)
      if (!v) return { ...f, verdict: 'PLAUSIBLE', unverified: true }
      const g = { ...f, verdict: v.verdict, line: v.line || f.line, severity: v.severity || f.severity, failure_scenario: v.failure_scenario || f.failure_scenario, proof: v.proof }
      if (v.verdict !== 'REFUTED') return g
      refuted.push(`${f.file}:${f.line} ${f.short_summary}: ${v.proof}`)
      return null
    })).filter(Boolean)
  },
)

const broken = packs.filter((p, i) => !done[i] || unread.includes(p.id)).map(p => p.id)
const all = dedup(done.filter(Boolean).flat())
all.sort((a, b) => RANK[a.severity] - RANK[b.severity] || (a.verdict === 'CONFIRMED' ? 0 : 1) - (b.verdict === 'CONFIRMED' ? 0 : 1) || b.votes - a.votes || a.file.localeCompare(b.file) || a.line - b.line)
const shape = f => ({
  file: f.file,
  line: f.line,
  summary: f.summary,
  failure_scenario: f.failure_scenario,
  category: String(f.category).slice(0, 40),
  verdict: f.verdict,
  severity: f.severity,
  short_summary: String(f.short_summary).slice(0, 60),
})
if (lost.length) log(`reviewers that returned nothing, their lenses are missing: ${lost.join('; ')}`)
if (broken.length) log(`packs ${broken.join(', ')} were NOT reviewed: run them again`)
if (all.length > 32) log(`${all.length} findings: ReportFindings takes 32, the rest are in "more"`)
log(`${all.length} findings stand, ${refuted.length} refuted`)
return {
  findings: all.slice(0, 32).map(shape),
  more: all.slice(32).map(shape),
  unverified: all.filter(f => f.unverified).map(f => `${f.file}:${f.line}`),
  proofs: all.map(f => ({ at: `${f.file}:${f.line}`, votes: f.votes, proof: f.proof || '' })),
  refuted,
  instant,
  not_reviewed: broken,
  lost_reviewers: lost,
}
