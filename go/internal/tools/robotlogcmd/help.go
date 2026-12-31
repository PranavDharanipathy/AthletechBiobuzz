package robotlogcmd

import "biobuzz/internal/logdirs/pycompat"

const usage = `usage: bb robotlog [-h]
                    {pull,list,channels,events,summary,aim-marks,interp,meta,csv} ...
`

const help = usage + `
Read the robot's recordings (TeamCode Utility/Recording): /sdcard/FIRST/data/RobotLog/<time>-<OpMode>/
   frames.bin (float64 rows), channels.tsv (columns), events.tsv, meta.tsv.

  bb robotlog pull                 copy runs off the robot into logs/RobotLog (bb logs move does every log)
  bb robotlog list                 runs here, newest last
  bb robotlog channels RUN         the columns
  bb robotlog events RUN           swings, relocalizations, toggles, status changes
  bb robotlog meta RUN [filter]    constants, hardware, start (filter = substring)
  bb robotlog csv RUN [-c turret.error,pose.omega] [-o out.csv]
  bb robotlog summary RUN          the review: loop, shots, turret, flywheel, swings

RUN = a folder, a run name, or 'last' (newest). The build also pulls runs whenever a robot is on adb.

positional arguments:
  {pull,list,channels,events,summary,aim-marks,interp,meta,csv}

options:
  -h, --help            show this help message and exit
`

func oneRun(name string) pycompat.Sub {
	return pycompat.Sub{Name: name, Pos: []string{"run"}, Help: "usage: bb robotlog " + name + ` [-h] run

positional arguments:
  run

options:
  -h, --help  show this help message and exit
`}
}

func noArgs(name string) pycompat.Sub {
	return pycompat.Sub{Name: name, Help: "usage: bb robotlog " + name + ` [-h]

options:
  -h, --help  show this help message and exit
`}
}

var parser = &pycompat.Parser{Prog: "bb robotlog", Usage: usage, Help: help, Subs: []pycompat.Sub{
	noArgs("pull"), noArgs("list"), oneRun("channels"), oneRun("events"), oneRun("summary"), oneRun("aim-marks"), oneRun("interp"),
	{Name: "meta", Pos: []string{"run"}, Optional: []string{"filter"}, Help: `usage: bb robotlog meta [-h] run [filter]

positional arguments:
  run
  filter

options:
  -h, --help  show this help message and exit
`},
	{Name: "csv", Pos: []string{"run"}, Opts: []pycompat.Opt{{Short: "-c"}, {Short: "-o"}}, Help: `usage: bb robotlog csv [-h] [-c C] [-o O] run

positional arguments:
  run

options:
  -h, --help  show this help message and exit
  -c C
  -o O
`},
}}
