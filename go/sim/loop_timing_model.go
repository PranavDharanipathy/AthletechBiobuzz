package sim

import (
	"math"

	"biobuzz/jrt"
)

type LoopTimingModel struct {
	P                                  *LoopTimingModel_Params
	MeanMs_, CvMs, ReadFrac, WriteFrac float64
	Synthetic                          bool
	Periods                            *Distribution
}

func NewLoopTimingModel(p *LoopTimingModel_Params, meanMs, cvMs, readFrac, writeFrac float64, synthetic bool, periods *Distribution) *LoopTimingModel {
	return &LoopTimingModel{P: p, MeanMs_: meanMs, CvMs: cvMs, ReadFrac: readFrac, WriteFrac: writeFrac, Synthetic: synthetic, Periods: periods}
}

type LoopTimingModel_Loop struct {
	PeriodMs, SenseMs, ActMs float64
}

func NewLoopTimingModel_Loop(periodMs, senseMs, actMs float64) *LoopTimingModel_Loop {
	return &LoopTimingModel_Loop{PeriodMs: periodMs, SenseMs: senseMs, ActMs: actMs}
}

type LoopTimingModel_Params struct {
	LogicMs                   float64
	MotorReadMs, MotorReads   float64
	MotorWriteMs, MotorWrites float64
	ServoWriteMs, ServoWrites float64
	SensorReadMs, SensorReads float64
	OtherReadMs, OtherReads   float64
	IoCv                      float64
	JitterMs                  *Distribution
	SpikeProb                 float64
	SpikeMs                   *Distribution
}

func NewLoopTimingModel_Params(logicMs, motorReadMs, motorReads, motorWriteMs, motorWrites, servoWriteMs, servoWrites, sensorReadMs, sensorReads, otherReadMs, otherReads, ioCv float64, jitterMs *Distribution, spikeProb float64, spikeMs *Distribution) *LoopTimingModel_Params {
	return &LoopTimingModel_Params{
		LogicMs:      logicMs,
		MotorReadMs:  motorReadMs,
		MotorReads:   motorReads,
		MotorWriteMs: motorWriteMs,
		MotorWrites:  motorWrites,
		ServoWriteMs: servoWriteMs,
		ServoWrites:  servoWrites,
		SensorReadMs: sensorReadMs,
		SensorReads:  sensorReads,
		OtherReadMs:  otherReadMs,
		OtherReads:   otherReads,
		IoCv:         ioCv,
		JitterMs:     jitterMs,
		SpikeProb:    spikeProb,
		SpikeMs:      spikeMs,
	}
}

func (p *LoopTimingModel_Params) ReadMs() float64 {
	return p.MotorReadMs*p.MotorReads + p.SensorReadMs*p.SensorReads + p.OtherReadMs*p.OtherReads
}

func (p *LoopTimingModel_Params) WriteMs() float64 {
	return p.MotorWriteMs*p.MotorWrites + p.ServoWriteMs*p.ServoWrites
}

func (p *LoopTimingModel_Params) MeanMs() float64 {
	spike := 0.0
	if p.SpikeProb > 0 && p.SpikeMs.IsKnown() {
		spike = p.SpikeProb * fmax(0, p.SpikeMs.Mean())
	}
	jitterMean := 0.0
	if p.JitterMs.IsKnown() && jrt.Double_isFinite(p.JitterMs.Mean()) {
		jitterMean = p.JitterMs.Mean()
	}
	return p.LogicMs + jitterMean + p.ReadMs() + p.WriteMs() + spike
}

func (p *LoopTimingModel_Params) WithSensorReads(n float64) *LoopTimingModel_Params {
	return NewLoopTimingModel_Params(p.LogicMs, p.MotorReadMs, p.MotorReads, p.MotorWriteMs, p.MotorWrites, p.ServoWriteMs, p.ServoWrites, p.SensorReadMs, n, p.OtherReadMs, p.OtherReads, p.IoCv, p.JitterMs, p.SpikeProb, p.SpikeMs)
}

func (p *LoopTimingModel_Params) WithMotorWrites(n float64) *LoopTimingModel_Params {
	return NewLoopTimingModel_Params(p.LogicMs, p.MotorReadMs, p.MotorReads, p.MotorWriteMs, n, p.ServoWriteMs, p.ServoWrites, p.SensorReadMs, p.SensorReads, p.OtherReadMs, p.OtherReads, p.IoCv, p.JitterMs, p.SpikeProb, p.SpikeMs)
}

func (p *LoopTimingModel_Params) Breakdown() [][]float64 {
	return [][]float64{
		{jrt.Double_NaN, p.LogicMs, p.LogicMs},
		{p.MotorReads, p.MotorReadMs, p.MotorReads * p.MotorReadMs},
		{p.SensorReads, p.SensorReadMs, p.SensorReads * p.SensorReadMs},
		{p.OtherReads, p.OtherReadMs, p.OtherReads * p.OtherReadMs},
		{p.MotorWrites, p.MotorWriteMs, p.MotorWrites * p.MotorWriteMs},
		{p.ServoWrites, p.ServoWriteMs, p.ServoWrites * p.ServoWriteMs},
	}
}

var LoopTimingModel_Params_BREAKDOWN_NAMES = []string{"your code (logic)", "motor reads", "I2C sensor reads", "other reads", "motor writes", "servo writes"}

func LoopTimingModel_of(p *LoopTimingModel_Params) *LoopTimingModel {
	return NewLoopTimingModel(p, p.MeanMs(), jrt.Double_NaN, jrt.Double_NaN, jrt.Double_NaN, false, nil)
}

func LoopTimingModel_synthetic(meanMs, stdMs, readFrac, writeFrac float64) *LoopTimingModel {
	return NewLoopTimingModel(nil, meanMs, stdMs, LoopTimingModel_clamp01(readFrac), LoopTimingModel_clamp01(writeFrac), true, nil)
}

func LoopTimingModel_fromDistribution(d *Distribution, readFrac, writeFrac float64) *LoopTimingModel {
	mean := 10.0
	if jrt.Double_isFinite(d.Mean()) {
		mean = d.Mean()
	}
	return NewLoopTimingModel(nil, mean, jrt.Double_NaN, LoopTimingModel_clamp01(readFrac), LoopTimingModel_clamp01(writeFrac), true, d)
}

func LoopTimingModel_clamp01(v float64) float64 {
	if jrt.Double_isFinite(v) {
		return fmax(0, fmin(0.95, v))
	}
	return 0.3
}

func (l *LoopTimingModel) Params() *LoopTimingModel_Params { return l.P }

func (l *LoopTimingModel) MeanMs() float64 { return l.MeanMs_ }

func (l *LoopTimingModel) ReadFraction() float64 {
	if l.Synthetic {
		return l.ReadFrac
	}
	m := l.P.MeanMs()
	if m > 0 {
		return l.P.ReadMs() / m
	}
	return 0
}

func (l *LoopTimingModel) WriteFraction() float64 {
	if l.Synthetic {
		return l.WriteFrac
	}
	m := l.P.MeanMs()
	if m > 0 {
		return l.P.WriteMs() / m
	}
	return 0
}

func (l *LoopTimingModel) Next(rng *Rng) *LoopTimingModel_Loop {
	if l.Synthetic {
		period := l.MeanMs_
		if l.Periods != nil {
			period = l.Periods.Sample(rng)
		} else if l.CvMs > 0 {
			s2 := jrt.Math_log(1 + l.CvMs*l.CvMs/(l.MeanMs_*l.MeanMs_))
			period = jrt.Math_exp(jrt.Math_log(l.MeanMs_) - s2/2 + math.Sqrt(s2)*rng.Gaussian())
		}
		period = fmax(0.2, period)
		read, write := period*l.ReadFrac, period*l.WriteFrac
		return NewLoopTimingModel_Loop(period, read, period-write/2)
	}
	read := l.Ops(rng, l.P.MotorReadMs, l.P.MotorReads) + l.Ops(rng, l.P.SensorReadMs, l.P.SensorReads) + l.Ops(rng, l.P.OtherReadMs, l.P.OtherReads)
	write := l.Ops(rng, l.P.MotorWriteMs, l.P.MotorWrites) + l.Ops(rng, l.P.ServoWriteMs, l.P.ServoWrites)
	var v float64
	if l.P.JitterMs.IsKnown() {
		v = l.P.JitterMs.Sample(rng)
	}
	logic := l.P.LogicMs + v
	if l.P.SpikeProb > 0 && rng.Uniform() < l.P.SpikeProb && l.P.SpikeMs.IsKnown() {
		logic += fmax(0, l.P.SpikeMs.Sample(rng))
	}
	logic = fmax(0.05, logic)
	period := fmax(0.2, read+logic+write)
	return NewLoopTimingModel_Loop(period, read, read+logic+write/2)
}

func (l *LoopTimingModel) Ops(rng *Rng, eachMs, count float64) float64 {
	if !(eachMs > 0) || !(count > 0) {
		return 0
	}
	n := jrt.D2I(math.Floor(count))
	if rng.Uniform() < count-float64(n) {
		n++
	}
	if n == 0 {
		return 0
	}
	cv := 0.0
	if jrt.Double_isFinite(l.P.IoCv) {
		cv = l.P.IoCv
	}
	if cv <= 0 {
		return float64(n) * eachMs
	}
	s2 := jrt.Math_log(1 + cv*cv)
	mu, s := jrt.Math_log(eachMs)-s2/2, math.Sqrt(s2)
	t := 0.0
	for range n {
		t += jrt.Math_exp(mu + s*rng.Gaussian())
	}
	return t
}

func (l *LoopTimingModel) SamplePeriods(rng *Rng, n int32) []float64 {
	out := make([]float64, n)
	for i := range n {
		out[i] = l.Next(rng).PeriodMs
	}
	return out
}
