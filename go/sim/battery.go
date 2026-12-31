package sim

import "math"

type Battery struct {
	VocFull      float64
	Resistance_  float64
	VocDropPerAh float64
	// a load that lasts sags further: SlowOhms more, building up and going away over SlowSeconds
	SlowOhms, SlowSeconds float64
	SlowDrop              float64
	UsedAh                float64
	LastVolts_            float64
	LastCurrent_          float64
}

func NewBattery(openCircuitVolts, internalOhms, vocDropPerAh float64) *Battery {
	return &Battery{VocFull: openCircuitVolts, Resistance_: fmax(0, internalOhms), VocDropPerAh: fmax(0, vocDropPerAh), LastVolts_: openCircuitVolts}
}

// the same battery, rested and unused, at these volts
func (b *Battery) Fresh(openCircuitVolts float64) *Battery {
	f := NewBattery(openCircuitVolts, b.Resistance_, b.VocDropPerAh)
	f.SlowOhms, f.SlowSeconds = b.SlowOhms, b.SlowSeconds
	return f
}

func (b *Battery) OpenCircuitVolts() float64 {
	return b.VocFull - b.VocDropPerAh*b.UsedAh - b.SlowDrop
}

func (b *Battery) Resistance() float64 { return b.Resistance_ }

func (b *Battery) LastVolts() float64 { return b.LastVolts_ }

func (b *Battery) LastCurrent() float64 { return b.LastCurrent_ }

func (b *Battery) UsedMah() float64 { return b.UsedAh * 1000 }

func (b *Battery) Solve(totalCurrent func(float64) float64) float64 {
	voc := b.OpenCircuitVolts()
	v := either(b.LastVolts_ > 0, b.LastVolts_, voc)
	for range 40 {
		next := fmax(0, voc-b.Resistance_*totalCurrent(v))
		if math.Abs(next-v) < 1e-7 {
			v = next
			break
		}
		v = 0.5 * (v + next)
	}
	b.LastVolts_ = v
	if b.Resistance_ > 0 {
		b.LastCurrent_ = (voc - v) / b.Resistance_
	} else {
		b.LastCurrent_ = totalCurrent(v)
	}
	return v
}

func (b *Battery) Drain(dt float64) {
	b.UsedAh += fmax(0, b.LastCurrent_) * dt / 3600.0
	if b.SlowOhms > 0 && b.SlowSeconds > 0 {
		b.SlowDrop += (b.SlowOhms*fmax(0, b.LastCurrent_) - b.SlowDrop) * fmin(1, dt/b.SlowSeconds)
	}
}
