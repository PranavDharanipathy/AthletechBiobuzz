package sim

import "biobuzz/jrt"

type MotorSpec struct {
	StallTorqueNm_      float64
	StallCurrentA_      float64
	FreeSpeedRadPerSec_ float64
	FreeCurrentA_       float64
	NominalVolts_       float64
}

func NewMotorSpec(stallTorqueNm, stallCurrentA, freeSpeedRadPerSec, freeCurrentA, nominalVolts float64) *MotorSpec {
	m := &MotorSpec{}
	if !(stallTorqueNm > 0) || !(stallCurrentA > 0) || !(freeSpeedRadPerSec > 0) || !(nominalVolts > 0) {
		panic(jrt.NewIllegalArgumentException("motor spec needs positive stall torque, stall current, free speed and voltage"))
	}
	if !(freeCurrentA >= 0) || freeCurrentA >= stallCurrentA {
		panic(jrt.NewIllegalArgumentException("free current must be >= 0 and below stall current"))
	}

	m.StallTorqueNm_ = stallTorqueNm
	m.StallCurrentA_ = stallCurrentA
	m.FreeSpeedRadPerSec_ = freeSpeedRadPerSec
	m.FreeCurrentA_ = freeCurrentA
	m.NominalVolts_ = nominalVolts
	return m
}

func (m *MotorSpec) StallTorqueNm() float64 { return m.StallTorqueNm_ }

func (m *MotorSpec) StallCurrentA() float64 { return m.StallCurrentA_ }

func (m *MotorSpec) FreeSpeedRadPerSec() float64 { return m.FreeSpeedRadPerSec_ }

func (m *MotorSpec) FreeCurrentA() float64 { return m.FreeCurrentA_ }

func (m *MotorSpec) NominalVolts() float64 { return m.NominalVolts_ }

func (m *MotorSpec) Equals(other any) bool {
	if m == other {
		return true
	}
	o, ok := other.(*MotorSpec)
	if !ok {
		return false
	}
	return jrt.Double_compare(m.StallTorqueNm_, o.StallTorqueNm_) == 0 && jrt.Double_compare(m.StallCurrentA_, o.StallCurrentA_) == 0 && jrt.Double_compare(m.FreeSpeedRadPerSec_, o.FreeSpeedRadPerSec_) == 0 && jrt.Double_compare(m.FreeCurrentA_, o.FreeCurrentA_) == 0 && jrt.Double_compare(m.NominalVolts_, o.NominalVolts_) == 0
}

func (m *MotorSpec) HashCode() int32 {
	return jrt.Objects_hash(m.StallTorqueNm_, m.StallCurrentA_, m.FreeSpeedRadPerSec_, m.FreeCurrentA_, m.NominalVolts_)
}

func (m *MotorSpec) ToString() string {
	return "MotorSpec[stallTorqueNm=" + jrt.Str_double(m.StallTorqueNm_) + ", stallCurrentA=" + jrt.Str_double(m.StallCurrentA_) + ", freeSpeedRadPerSec=" + jrt.Str_double(m.FreeSpeedRadPerSec_) + ", freeCurrentA=" + jrt.Str_double(m.FreeCurrentA_) + ", nominalVolts=" + jrt.Str_double(m.NominalVolts_) + "]"
}

func MotorSpec_fromRpm(stallTorqueNm, stallCurrentA, freeSpeedRpm, freeCurrentA, nominalVolts float64) *MotorSpec {
	return NewMotorSpec(stallTorqueNm, stallCurrentA, Physics_rpmToRadPerSec(freeSpeedRpm), freeCurrentA, nominalVolts)
}

func (m *MotorSpec) Resistance() float64 {
	return m.NominalVolts_ / m.StallCurrentA_
}

func (m *MotorSpec) Kt() float64 {
	return m.StallTorqueNm_ / (m.StallCurrentA_ - m.FreeCurrentA_)
}

func (m *MotorSpec) Kv() float64 {
	return (m.NominalVolts_ - m.FreeCurrentA_*m.Resistance()) / m.FreeSpeedRadPerSec_
}

func (m *MotorSpec) FrictionTorque() float64 {
	return m.Kt() * m.FreeCurrentA_
}

func (m *MotorSpec) Geared(ratio, efficiency float64) *MotorSpec {
	return NewMotorSpec(m.StallTorqueNm_*ratio*efficiency, m.StallCurrentA_, m.FreeSpeedRadPerSec_/ratio, m.FreeCurrentA_, m.NominalVolts_)
}
