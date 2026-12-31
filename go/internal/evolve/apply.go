package evolve

import "biobuzz/internal/evolve/knobs"

type (
	Setting = knobs.Setting
	Set     = knobs.Set
	Knob    = knobs.Knob
	Knobs   = knobs.Knobs
)

var (
	ParseSet    = knobs.ParseSet
	KnobsOf     = knobs.KnobsOf
	parseValue  = knobs.Parse
	formatValue = knobs.Format
)
