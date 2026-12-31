package sim

import (
	"math"

	"biobuzz/jrt"
)

type CodeLoop struct {
	MeanSeconds, Jitter float64
	Rnd                 *jrt.Random
	last                float64
	started             bool
}

func NewCodeLoop(meanSeconds, jitter float64, seed int64) *CodeLoop {
	return &CodeLoop{MeanSeconds: meanSeconds, Jitter: fmax(0, fmin(0.9, jitter)), Rnd: jrt.NewRandom(seed)}
}

var (
	// median and lognormal spread as the logs show, plus the rare long loop
	CodeLoop_SPREAD            = MeasuredPlant_get("loop.spread")
	CodeLoop_FOLLOWS           = MeasuredPlant_get("loop.follows")
	CodeLoop_STALL_PROBABILITY = MeasuredPlant_get("loop.stallProbability")
	CodeLoop_STALL_MIN         = MeasuredPlant_get("loop.stallMin")
	CodeLoop_STALL_MAX         = MeasuredPlant_get("loop.stallMax")
)

func (c *CodeLoop) Next() float64 {
	if c.Jitter <= 0 {
		return c.MeanSeconds
	}
	stall := c.Rnd.NextDouble()
	size := c.Rnd.NextDouble()
	if stall < CodeLoop_STALL_PROBABILITY {
		return CodeLoop_STALL_MIN + size*(CodeLoop_STALL_MAX-CodeLoop_STALL_MIN)
	}
	// long loops come in clusters
	z := c.Rnd.NextGaussian()
	if c.started {
		z = CodeLoop_FOLLOWS*c.last + math.Sqrt(1-CodeLoop_FOLLOWS*CodeLoop_FOLLOWS)*z
	}
	c.last, c.started = z, true
	return fmax(0.4*c.MeanSeconds, fmin(3.5*c.MeanSeconds, c.MeanSeconds*jrt.Math_exp(c.Jitter*z)))
}

func CodeLoop_from(args *Args, rp *RobotParams, seed int64) *CodeLoop {
	var ms float64
	if args != nil && args.Has("loop-ms") {
		ms = args.Num("loop-ms", 1000*MeasuredPlant_get("loop.median"))
	} else {
		ms = 1000 * MeasuredPlant_get("loop.median")
	}
	jitter := CodeLoop_SPREAD
	if args != nil {
		jitter = args.Num("loop-jitter", CodeLoop_SPREAD)
	}
	return NewCodeLoop(ms/1000, jitter, seed)
}

func (c *CodeLoop) Describe() string {
	return jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "%.0f ms median, %.0f%% spread", 1000*c.MeanSeconds, 100*c.Jitter)
}
