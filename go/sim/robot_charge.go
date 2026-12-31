package sim

type RobotCharge struct {
	CFrame, CElec, CCouple float64
	Pff, Pfe, Pee          float64
	Qf, Qe                 float64
}

func NewRobotCharge(cFrame, cElec, cCouple float64) *RobotCharge {
	r := &RobotCharge{CFrame: cFrame, CElec: cElec, CCouple: cCouple}
	c11, c22, c12 := cFrame+cCouple, cElec+cCouple, -cCouple
	det := c11*c22 - c12*c12
	r.Pff = c22 / det
	r.Pee = c11 / det
	r.Pfe = -c12 / det
	return r
}

func (r *RobotCharge) QFrame() float64 { return r.Qf }

func (r *RobotCharge) QElec() float64 { return r.Qe }

func (r *RobotCharge) Reset() {
	r.Qf = 0
	r.Qe = 0
}

func (r *RobotCharge) VFrame(qInd float64) float64 {
	return r.Pff*(r.Qf+qInd) + r.Pfe*r.Qe
}

func (r *RobotCharge) VElec(qInd float64) float64 {
	return r.Pfe*(r.Qf+qInd) + r.Pee*r.Qe
}

func (r *RobotCharge) AddFrame(dq float64) {
	r.Qf += dq
}

func (r *RobotCharge) Step(dt, qInd, gF, gFE float64) {
	a, b := dt*gF, dt*gFE
	d1, d2 := r.Pff-r.Pfe, r.Pee-r.Pfe
	m11, m12 := 1+a*r.Pff+b*d1, a*r.Pfe-b*d2
	m21, m22 := -b*d1, 1+b*d2
	r1, r2 := r.Qf-(a*r.Pff+b*d1)*qInd, r.Qe+b*d1*qInd
	det := m11*m22 - m12*m21
	nf := (r1*m22 - m12*r2) / det
	ne := (m11*r2 - m21*r1) / det
	r.Qf = nf
	r.Qe = ne
}

func (r *RobotCharge) EqualizeInternal(qInd float64) float64 {
	dv := r.VElec(qInd) - r.VFrame(qInd)
	denom := r.Pee + r.Pff - 2*r.Pfe
	d := dv / denom
	r.Qe -= d
	r.Qf += d
	return 0.5 * d * dv
}

func (r *RobotCharge) FrameElastance() float64 {
	return r.Pff
}
