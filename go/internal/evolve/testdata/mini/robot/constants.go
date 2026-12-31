package robot

type Var struct {
	Get func() any
	Set func(any)
}

var Vars = map[string]Var{}

var MiniConstants_MINI_A float64 = 1
var MiniConstants_MINI_B float64 = 2
var MiniConstants_MINI_TWICE float64 = 2 * MiniConstants_MINI_A
var MiniConstants_MINI_WORLD float64 = 5
var MiniConstants_MINI_MAX_SPEED float64 = 9

func init() {
	Vars["MiniConstants.MINI_A"] = Var{func() any { return MiniConstants_MINI_A }, func(v any) { MiniConstants_MINI_A = v.(float64) }}
	Vars["MiniConstants.MINI_B"] = Var{func() any { return MiniConstants_MINI_B }, func(v any) { MiniConstants_MINI_B = v.(float64) }}
	Vars["MiniConstants.MINI_TWICE"] = Var{func() any { return MiniConstants_MINI_TWICE }, func(v any) { MiniConstants_MINI_TWICE = v.(float64) }}
	Vars["MiniConstants.MINI_WORLD"] = Var{func() any { return MiniConstants_MINI_WORLD }, func(v any) { MiniConstants_MINI_WORLD = v.(float64) }}
	Vars["MiniConstants.MINI_MAX_SPEED"] = Var{func() any { return MiniConstants_MINI_MAX_SPEED }, func(v any) { MiniConstants_MINI_MAX_SPEED = v.(float64) }}
}
