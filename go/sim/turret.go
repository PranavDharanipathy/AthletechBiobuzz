package sim

import (
	"math"

	"biobuzz/jrt"
)

type Turret struct {
	MaxSpeedDps_  float64
	MaxAccelDps2_ float64
	SettleS_      float64
	RangeDeg_     float64
}

func NewTurret(maxSpeedDps, maxAccelDps2, settleS, rangeDeg float64) *Turret {
	t := &Turret{}
	if !(maxSpeedDps > 0) || !(maxAccelDps2 > 0) {
		panic(jrt.NewIllegalArgumentException("turret speed and acceleration must be positive"))
	}

	t.MaxSpeedDps_ = maxSpeedDps
	t.MaxAccelDps2_ = maxAccelDps2
	t.SettleS_ = settleS
	t.RangeDeg_ = rangeDeg
	return t
}

func (t *Turret) MaxSpeedDps() float64 { return t.MaxSpeedDps_ }

func (t *Turret) MaxAccelDps2() float64 { return t.MaxAccelDps2_ }

func (t *Turret) SettleS() float64 { return t.SettleS_ }

func (t *Turret) RangeDeg() float64 { return t.RangeDeg_ }

func (t *Turret) Equals(other any) bool {
	if t == other {
		return true
	}
	o, ok := other.(*Turret)
	if !ok {
		return false
	}
	return jrt.Double_compare(t.MaxSpeedDps_, o.MaxSpeedDps_) == 0 && jrt.Double_compare(t.MaxAccelDps2_, o.MaxAccelDps2_) == 0 && jrt.Double_compare(t.SettleS_, o.SettleS_) == 0 && jrt.Double_compare(t.RangeDeg_, o.RangeDeg_) == 0
}

func (t *Turret) HashCode() int32 {
	return jrt.Objects_hash(t.MaxSpeedDps_, t.MaxAccelDps2_, t.SettleS_, t.RangeDeg_)
}

func (t *Turret) ToString() string {
	return "Turret[maxSpeedDps=" + jrt.Str_double(t.MaxSpeedDps_) + ", maxAccelDps2=" + jrt.Str_double(t.MaxAccelDps2_) + ", settleS=" + jrt.Str_double(t.SettleS_) + ", rangeDeg=" + jrt.Str_double(t.RangeDeg_) + "]"
}

func (t *Turret) TimeToTurn(deg float64) float64 {
	d := math.Abs(deg)
	if d == 0 {
		return 0
	}
	v, a := t.MaxSpeedDps_, t.MaxAccelDps2_
	var move float64
	if d >= v*v/a {
		move = d/v + v/a
	} else {
		move = 2 * math.Sqrt(d/a)
	}
	return move + fmax(0, t.SettleS_)
}
