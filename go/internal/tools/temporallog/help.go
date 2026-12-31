package temporallog

import "biobuzz/internal/logdirs/pycompat"

const usage = `usage: bb temporal [-h] {pull,csv,decisions,summary,keys} ...
`

const help = usage + `
Read Temporal Log sessions (TeamCode/Utility/TemporalLog): time -> every read, write, variable change and decision.

  bb temporal pull                          adb pull every session into temporal-logs/
  bb temporal summary  SESSION              what's in it: loops, loop time, busiest keys, drops
  bb temporal csv      SESSION [-o out.csv] [--grep REGEX] [--kinds read,write,var,...] [--from S] [--to S]
  bb temporal decisions SESSION [--grep REGEX] [--from S] [--to S]
  bb temporal keys     SESSION [--grep REGEX]

SESSION is a session folder (events.bin(.gz) + keys.tsv), or "latest" for the newest one in logs/TemporalLog/.
csv columns: t_s, kind, name, value, label, duration_us, flag (cached read / redundant write).
decisions = every change of a boolean or enum variable (shooter on, intake reverse, blocker open, turret route swing, ...),
plus the phase marks, as "12.345 s  teleop.shooter.shooterToggle -> true".

positional arguments:
  {pull,csv,decisions,summary,keys}

options:
  -h, --help            show this help message and exit
`

var (
	grep = pycompat.Opt{Long: "--grep"}
	from = pycompat.Opt{Long: "--from", Float: true}
	to   = pycompat.Opt{Long: "--to", Float: true}
)

var parser = &pycompat.Parser{Prog: "bb temporal", Usage: usage, Help: help, Subs: []pycompat.Sub{
	{Name: "pull", Help: `usage: bb temporal pull [-h]

options:
  -h, --help  show this help message and exit
`},
	{Name: "csv", Pos: []string{"session"}, Opts: []pycompat.Opt{grep, from, to, {Short: "-o", Long: "--out"}, {Long: "--kinds"}}, Help: `usage: bb temporal csv [-h] [--grep GREP] [--from T0] [--to T1] [-o OUT]
                           [--kinds KINDS]
                           session

positional arguments:
  session

options:
  -h, --help     show this help message and exit
  --grep GREP
  --from T0
  --to T1
  -o, --out OUT
  --kinds KINDS  comma list of read, write, var, loop, blaze, phase, meta
`},
	{Name: "decisions", Pos: []string{"session"}, Opts: []pycompat.Opt{grep, from, to}, Help: `usage: bb temporal decisions [-h] [--grep GREP] [--from T0] [--to T1]
                                 session

positional arguments:
  session

options:
  -h, --help   show this help message and exit
  --grep GREP
  --from T0
  --to T1
`},
	{Name: "summary", Pos: []string{"session"}, Opts: []pycompat.Opt{grep}, Help: `usage: bb temporal summary [-h] [--grep GREP] session

positional arguments:
  session

options:
  -h, --help   show this help message and exit
  --grep GREP
`},
	{Name: "keys", Pos: []string{"session"}, Opts: []pycompat.Opt{grep}, Help: `usage: bb temporal keys [-h] [--grep GREP] session

positional arguments:
  session

options:
  -h, --help   show this help message and exit
  --grep GREP
`},
}}
