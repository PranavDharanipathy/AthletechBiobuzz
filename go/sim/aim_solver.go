package sim

import (
	"math"

	"biobuzz/jrt"
)

const (
	AimSolver_DEFAULT_SPEED_SIGMA_FRAC float64 = 0.02
	AimSolver_DEFAULT_ANGLE_SIGMA_DEG  float64 = 1.0
	AimSolver_ARC_JUMP_DEG             float64 = 6
	AimSolver_SPEED_STEPS              int32   = 160
)

type AimSolver_Spot struct {
	RobotX_       float64
	RobotY_       float64
	RobotHeading_ float64
	LaunchPoint_  *Vec3
	YawToTarget_  float64
}

func NewAimSolver_Spot(robotX, robotY, robotHeading float64, launchPoint *Vec3, yawToTarget float64) *AimSolver_Spot {
	return &AimSolver_Spot{RobotX_: robotX, RobotY_: robotY, RobotHeading_: robotHeading, LaunchPoint_: launchPoint, YawToTarget_: yawToTarget}
}

func (s *AimSolver_Spot) RobotX() float64 { return s.RobotX_ }

func (s *AimSolver_Spot) RobotY() float64 { return s.RobotY_ }

func (s *AimSolver_Spot) RobotHeading() float64 { return s.RobotHeading_ }

func (s *AimSolver_Spot) LaunchPoint() *Vec3 { return s.LaunchPoint_ }

func (s *AimSolver_Spot) YawToTarget() float64 { return s.YawToTarget_ }

func (s *AimSolver_Spot) Equals(other any) bool {
	if s == other {
		return true
	}
	o, ok := other.(*AimSolver_Spot)
	if !ok {
		return false
	}
	return jrt.Double_compare(s.RobotX_, o.RobotX_) == 0 && jrt.Double_compare(s.RobotY_, o.RobotY_) == 0 && jrt.Double_compare(s.RobotHeading_, o.RobotHeading_) == 0 && jrt.Objects_equals(s.LaunchPoint_, o.LaunchPoint_) && jrt.Double_compare(s.YawToTarget_, o.YawToTarget_) == 0
}

func (s *AimSolver_Spot) HashCode() int32 {
	return jrt.Objects_hash(s.RobotX_, s.RobotY_, s.RobotHeading_, s.LaunchPoint_, s.YawToTarget_)
}

func (s *AimSolver_Spot) ToString() string {
	return "Spot[robotX=" + jrt.Str_double(s.RobotX_) + ", robotY=" + jrt.Str_double(s.RobotY_) + ", robotHeading=" + jrt.Str_double(s.RobotHeading_) + ", launchPoint=" + jrt.Str_Object(s.LaunchPoint_) + ", yawToTarget=" + jrt.Str_double(s.YawToTarget_) + "]"
}

type AimSolver_Solution struct {
	Reachable_    bool
	DistanceM_    float64
	HoodDeg_      float64
	ExitSpeed_    float64
	Rpm_          float64
	SpeedLow_     float64
	SpeedHigh_    float64
	AngleLowDeg_  float64
	AngleHighDeg_ float64
	Score_        float64
	Nominal_      *Projectile_Result
}

func NewAimSolver_Solution(reachable bool, distanceM, hoodDeg, exitSpeed, rpm, speedLow, speedHigh, angleLowDeg, angleHighDeg, score float64, nominal *Projectile_Result) *AimSolver_Solution {
	return &AimSolver_Solution{
		Reachable_:    reachable,
		DistanceM_:    distanceM,
		HoodDeg_:      hoodDeg,
		ExitSpeed_:    exitSpeed,
		Rpm_:          rpm,
		SpeedLow_:     speedLow,
		SpeedHigh_:    speedHigh,
		AngleLowDeg_:  angleLowDeg,
		AngleHighDeg_: angleHighDeg,
		Score_:        score,
		Nominal_:      nominal,
	}
}

func (s *AimSolver_Solution) Reachable() bool { return s.Reachable_ }

func (s *AimSolver_Solution) DistanceM() float64 { return s.DistanceM_ }

func (s *AimSolver_Solution) HoodDeg() float64 { return s.HoodDeg_ }

func (s *AimSolver_Solution) ExitSpeed() float64 { return s.ExitSpeed_ }

func (s *AimSolver_Solution) Rpm() float64 { return s.Rpm_ }

func (s *AimSolver_Solution) SpeedLow() float64 { return s.SpeedLow_ }

func (s *AimSolver_Solution) SpeedHigh() float64 { return s.SpeedHigh_ }

func (s *AimSolver_Solution) AngleLowDeg() float64 { return s.AngleLowDeg_ }

func (s *AimSolver_Solution) AngleHighDeg() float64 { return s.AngleHighDeg_ }

func (s *AimSolver_Solution) Score() float64 { return s.Score_ }

func (s *AimSolver_Solution) Nominal() *Projectile_Result { return s.Nominal_ }

func (s *AimSolver_Solution) Equals(other any) bool {
	if s == other {
		return true
	}
	o, ok := other.(*AimSolver_Solution)
	if !ok {
		return false
	}
	return s.Reachable_ == o.Reachable_ && jrt.Double_compare(s.DistanceM_, o.DistanceM_) == 0 && jrt.Double_compare(s.HoodDeg_, o.HoodDeg_) == 0 && jrt.Double_compare(s.ExitSpeed_, o.ExitSpeed_) == 0 && jrt.Double_compare(s.Rpm_, o.Rpm_) == 0 && jrt.Double_compare(s.SpeedLow_, o.SpeedLow_) == 0 && jrt.Double_compare(s.SpeedHigh_, o.SpeedHigh_) == 0 && jrt.Double_compare(s.AngleLowDeg_, o.AngleLowDeg_) == 0 && jrt.Double_compare(s.AngleHighDeg_, o.AngleHighDeg_) == 0 && jrt.Double_compare(s.Score_, o.Score_) == 0 && jrt.Objects_equals(s.Nominal_, o.Nominal_)
}

func (s *AimSolver_Solution) HashCode() int32 {
	return jrt.Objects_hash(s.Reachable_, s.DistanceM_, s.HoodDeg_, s.ExitSpeed_, s.Rpm_, s.SpeedLow_, s.SpeedHigh_, s.AngleLowDeg_, s.AngleHighDeg_, s.Score_, s.Nominal_)
}

func (s *AimSolver_Solution) ToString() string {
	return "Solution[reachable=" + jrt.Str_boolean(s.Reachable_) + ", distanceM=" + jrt.Str_double(s.DistanceM_) + ", hoodDeg=" + jrt.Str_double(s.HoodDeg_) + ", exitSpeed=" + jrt.Str_double(s.ExitSpeed_) + ", rpm=" + jrt.Str_double(s.Rpm_) + ", speedLow=" + jrt.Str_double(s.SpeedLow_) + ", speedHigh=" + jrt.Str_double(s.SpeedHigh_) + ", angleLowDeg=" + jrt.Str_double(s.AngleLowDeg_) + ", angleHighDeg=" + jrt.Str_double(s.AngleHighDeg_) + ", score=" + jrt.Str_double(s.Score_) + ", nominal=" + jrt.Str_Object(s.Nominal_) + "]"
}

func (s *AimSolver_Solution) Tolerance() float64 {
	return either(s.Reachable_, (s.SpeedHigh_-s.SpeedLow_)/s.ExitSpeed_, 0)
}

func AimSolver_Solution_unreachable(d float64) *AimSolver_Solution {
	return NewAimSolver_Solution(false, d, jrt.Double_NaN, jrt.Double_NaN, jrt.Double_NaN, jrt.Double_NaN, jrt.Double_NaN, jrt.Double_NaN, jrt.Double_NaN, 0, nil)
}

type AimSolver_Candidate struct {
	Hood_  float64
	VLo_   float64
	VHi_   float64
	ALo_   float64
	AHi_   float64
	Score_ float64
}

func NewAimSolver_Candidate(hood, vLo, vHi, aLo, aHi, score float64) *AimSolver_Candidate {
	return &AimSolver_Candidate{Hood_: hood, VLo_: vLo, VHi_: vHi, ALo_: aLo, AHi_: aHi, Score_: score}
}

func (c *AimSolver_Candidate) Hood() float64 { return c.Hood_ }

func (c *AimSolver_Candidate) VLo() float64 { return c.VLo_ }

func (c *AimSolver_Candidate) VHi() float64 { return c.VHi_ }

func (c *AimSolver_Candidate) ALo() float64 { return c.ALo_ }

func (c *AimSolver_Candidate) AHi() float64 { return c.AHi_ }

func (c *AimSolver_Candidate) Score() float64 { return c.Score_ }

func (c *AimSolver_Candidate) Equals(other any) bool {
	if c == other {
		return true
	}
	o, ok := other.(*AimSolver_Candidate)
	if !ok {
		return false
	}
	return jrt.Double_compare(c.Hood_, o.Hood_) == 0 && jrt.Double_compare(c.VLo_, o.VLo_) == 0 && jrt.Double_compare(c.VHi_, o.VHi_) == 0 && jrt.Double_compare(c.ALo_, o.ALo_) == 0 && jrt.Double_compare(c.AHi_, o.AHi_) == 0 && jrt.Double_compare(c.Score_, o.Score_) == 0
}

func (c *AimSolver_Candidate) HashCode() int32 {
	return jrt.Objects_hash(c.Hood_, c.VLo_, c.VHi_, c.ALo_, c.AHi_, c.Score_)
}

func (c *AimSolver_Candidate) ToString() string {
	return "Candidate[hood=" + jrt.Str_double(c.Hood_) + ", vLo=" + jrt.Str_double(c.VLo_) + ", vHi=" + jrt.Str_double(c.VHi_) + ", aLo=" + jrt.Str_double(c.ALo_) + ", aHi=" + jrt.Str_double(c.AHi_) + ", score=" + jrt.Str_double(c.Score_) + "]"
}

func (c *AimSolver_Candidate) V() float64 { return 0.5 * (c.VLo_ + c.VHi_) }

type AimSolver_Table struct {
	Solutions_    []*AimSolver_Solution
	SwitchPoints_ *jrt.List[*AimSolver_Solution]
}

func NewAimSolver_Table(solutions []*AimSolver_Solution, switchPoints *jrt.List[*AimSolver_Solution]) *AimSolver_Table {
	return &AimSolver_Table{Solutions_: solutions, SwitchPoints_: switchPoints}
}

func (t *AimSolver_Table) Solutions() []*AimSolver_Solution { return t.Solutions_ }

func (t *AimSolver_Table) SwitchPoints() *jrt.List[*AimSolver_Solution] { return t.SwitchPoints_ }

func (t *AimSolver_Table) Equals(other any) bool {
	if t == other {
		return true
	}
	o, ok := other.(*AimSolver_Table)
	if !ok {
		return false
	}
	return jrt.Objects_equals(t.Solutions_, o.Solutions_) && jrt.Objects_equals(t.SwitchPoints_, o.SwitchPoints_)
}

func (t *AimSolver_Table) HashCode() int32 {
	return jrt.Objects_hash(t.Solutions_, t.SwitchPoints_)
}

func (t *AimSolver_Table) ToString() string {
	return "Table[solutions=" + jrt.Str_Object(t.Solutions_) + ", switchPoints=" + jrt.Str_Object(t.SwitchPoints_) + "]"
}

func (t *AimSolver_Table) Lookup() *jrt.List[*AimSolver_Solution] {
	out := jrt.NewArrayList_Collection[*AimSolver_Solution](t.SwitchPoints_)
	for _, s := range t.Solutions_ {
		if s.Reachable() {
			out.Add(s)
		}
	}
	jrt.List_sort(out, func(a, b *AimSolver_Solution) int32 { return jrt.Double_compare(a.DistanceM(), b.DistanceM()) })
	return out
}

func AimSolver_spot(lp *Launcher_Params, target *Aperture, distanceM, bearingRad float64) *AimSolver_Spot {
	n := target.Normal()
	var facing float64
	if jrt.Math_hypot(n.X(), n.Y()) > 1e-6 {
		facing = jrt.Math_atan2(n.Y(), n.X())
	} else {
		facing = jrt.Math_atan2(-target.HeightAxis().Y(), -target.HeightAxis().X())
	}
	dir := facing + bearingRad
	x := target.Center().X() + distanceM*jrt.Math_cos(dir)
	y := target.Center().Y() + distanceM*jrt.Math_sin(dir)
	heading := jrt.Math_atan2(target.Center().Y()-y, target.Center().X()-x)
	off := NewVec2(lp.OffsetForwardM(), lp.OffsetLeftM()).Rotate(heading)
	launch := NewVec3(x+off.X(), y+off.Y(), lp.ExitHeightM())
	yaw := jrt.Math_atan2(target.Center().Y()-launch.Y(), target.Center().X()-launch.X())
	return NewAimSolver_Spot(x, y, heading, launch, yaw)
}

func AimSolver_solve_Launcher_String_Aperture_double_double(launcher *Launcher, ball string, target *Aperture, distanceM, bearingRad float64) *AimSolver_Solution {
	return AimSolver_solve_Launcher_String_Aperture_double_double_DoubleUnaryOperator_double(launcher, ball, target, distanceM, bearingRad, func(v float64) float64 { return AimSolver_DEFAULT_SPEED_SIGMA_FRAC * v }, AimSolver_DEFAULT_ANGLE_SIGMA_DEG)
}

func AimSolver_solve_Launcher_String_Aperture_double_double_DoubleUnaryOperator_double(launcher *Launcher, ball string, target *Aperture, distanceM, bearingRad float64, speedSigma func(float64) float64, angleSigmaDeg float64) *AimSolver_Solution {
	lp := launcher.Params()
	cs := AimSolver_candidates(launcher, ball, target, distanceM, bearingRad, speedSigma, angleSigmaDeg, lp.HoodMinDeg(), fmax(lp.HoodMinDeg(), lp.HoodMaxDeg()))
	var best *AimSolver_Candidate
	for _, c := range cs {
		if c != nil && (best == nil || c.Score() > best.Score()) {
			best = c
		}
	}
	return AimSolver_toSolution(launcher, ball, target, distanceM, bearingRad, best)
}

func AimSolver_solveTable(launcher *Launcher, ball string, target *Aperture, distances []float64, bearingRad float64, speedSigma func(float64) float64, angleSigmaDeg float64) *AimSolver_Table {
	lp := launcher.Params()
	hMin, hMax := lp.HoodMinDeg(), fmax(lp.HoodMinDeg(), lp.HoodMaxDeg())
	all := make([][]*AimSolver_Candidate, len(distances))
	jrt.IntStream_range(0, int32(len(distances))).Parallel().ForEach(func(i int32) {
		all[i] = AimSolver_candidates(launcher, ball, target, distances[i], bearingRad, speedSigma, angleSigmaDeg, hMin, hMax)
	})
	var h int32
	if len(all) != 0 {
		h = int32(len(all[0]))
	}
	pick := make([]int32, len(distances))
	jrt.Arrays_fill_intArray_int(pick, -1)
	var i int32
	for i < int32(len(distances)) {
		if !AimSolver_anyCandidate(all[i]) {
			i++
			continue
		}
		start := i
		for i < int32(len(distances)) && AimSolver_anyCandidate(all[i]) {
			i++
		}
		end := i
		best := array2[float64](end-start, h)
		from := array2[int32](end-start, h)
		for k := range h {
			if all[start][k] == nil {
				best[0][k] = jrt.Double_NEGATIVE_INFINITY
			} else {
				best[0][k] = jrt.Math_log(all[start][k].Score())
			}
		}
		for d := int32(1); d < end-start; d++ {
			for k := range h {
				best[d][k] = jrt.Double_NEGATIVE_INFINITY
				c := all[start+d][k]
				if c == nil {
					continue
				}
				for j := range h {
					if best[d-1][j] == jrt.Double_NEGATIVE_INFINITY {
						continue
					}
					jump := math.Abs(all[start+d-1][j].Hood() - c.Hood())
					v := best[d-1][j] - 0.01*jump - 0.4*fmax(0, jump-AimSolver_ARC_JUMP_DEG) + jrt.Math_log(c.Score())
					if v > best[d][k] {
						best[d][k] = v
						from[d][k] = j
					}
				}
			}
		}
		last, k := end-start-1, int32(0)
		for j := int32(1); j < h; j++ {
			if best[last][j] > best[last][k] {
				k = j
			}
		}
		for d := last; d >= 0; d-- {
			pick[start+d] = k
			k = from[d][k]
		}
	}
	sols := make([]*AimSolver_Solution, len(distances))
	for d := range distances {
		var v2 *AimSolver_Candidate
		if !(pick[d] < 0) {
			v2 = all[d][pick[d]]
		}
		sols[d] = AimSolver_toSolution(launcher, ball, target, distances[d], bearingRad, v2)
	}
	switches := jrt.NewArrayList[*AimSolver_Solution]()
	for d := 1; d < len(distances); d++ {
		a, b := sols[d-1], sols[d]
		if !a.Reachable() || !b.Reachable() || math.Abs(a.HoodDeg()-b.HoodDeg()) <= AimSolver_ARC_JUMP_DEG {
			continue
		}
		mid := 0.5 * (a.DistanceM() + b.DistanceM())
		left := AimSolver_bestNear(launcher, ball, target, mid, bearingRad, speedSigma, angleSigmaDeg, a.HoodDeg(), hMin, hMax)
		right := AimSolver_bestNear(launcher, ball, target, mid, bearingRad, speedSigma, angleSigmaDeg, b.HoodDeg(), hMin, hMax)
		if left.Reachable() && right.Reachable() {
			switches.Add(AimSolver_at(left, mid-0.0005))
			switches.Add(AimSolver_at(right, mid+0.0005))
		}
	}
	return NewAimSolver_Table(sols, switches)
}

func AimSolver_anyCandidate(cs []*AimSolver_Candidate) bool {
	for _, c := range cs {
		if c != nil {
			return true
		}
	}
	return false
}

func AimSolver_bestNear(l *Launcher, ball string, target *Aperture, d, bearing float64, sv func(float64) float64, sa, hood, hMin, hMax float64) *AimSolver_Solution {
	cs := AimSolver_candidates(l, ball, target, d, bearing, sv, sa, fmax(hMin, hood-AimSolver_ARC_JUMP_DEG/2), fmin(hMax, hood+AimSolver_ARC_JUMP_DEG/2))
	var best *AimSolver_Candidate
	for _, c := range cs {
		if c != nil && (best == nil || c.Score() > best.Score()) {
			best = c
		}
	}
	return AimSolver_toSolution(l, ball, target, d, bearing, best)
}

func AimSolver_at(s *AimSolver_Solution, d float64) *AimSolver_Solution {
	return NewAimSolver_Solution(s.Reachable(), d, s.HoodDeg(), s.ExitSpeed(), s.Rpm(), s.SpeedLow(), s.SpeedHigh(), s.AngleLowDeg(), s.AngleHighDeg(), s.Score(), s.Nominal())
}

func AimSolver_toSolution(launcher *Launcher, ball string, target *Aperture, d, bearing float64, c *AimSolver_Candidate) *AimSolver_Solution {
	if c == nil {
		return AimSolver_Solution_unreachable(d)
	}
	v := c.V()
	rpm := launcher.RpmForExitSpeed(ball, v)
	nominal := AimSolver_fly(launcher.Params().Ball(ball).Ball(), AimSolver_spot(launcher.Params(), target, d, bearing), Physics_rad(c.Hood()), v, target)
	return NewAimSolver_Solution(jrt.Double_isFinite(rpm), d, c.Hood(), v, rpm, c.VLo(), c.VHi(), c.ALo(), c.AHi(), c.Score(), nominal)
}

func AimSolver_candidates(launcher *Launcher, ball string, target *Aperture, distanceM, bearingRad float64, speedSigma func(float64) float64, angleSigmaDeg, hoodLo, hoodHi float64) []*AimSolver_Candidate {
	lp := launcher.Params()
	b := lp.Ball(ball).Ball()
	s := AimSolver_spot(lp, target, distanceM, bearingRad)
	vMax := launcher.MaxExitSpeed(ball)
	hoodSteps := max(1, jrt.D2I(math.Ceil(hoodHi-hoodLo)))
	out := make([]*AimSolver_Candidate, hoodSteps+1)
	if !(vMax > 0.5) {
		return out
	}
	sa := either(angleSigmaDeg > 0, angleSigmaDeg, AimSolver_DEFAULT_ANGLE_SIGMA_DEG)
	step := vMax / float64(AimSolver_SPEED_STEPS)
	for hi := int32(0); hi <= hoodSteps; hi++ {
		hood := hoodLo + (hoodHi-hoodLo)*float64(hi)/float64(hoodSteps)
		el := Physics_rad(hood)
		band := AimSolver_widestBand(func(k int32) bool { return AimSolver_fly(b, s, el, step*float64(k), target).Made() }, AimSolver_SPEED_STEPS)
		if band == nil {
			continue
		}
		lo := AimSolver_edge(func(v float64) bool { return AimSolver_fly(b, s, el, v, target).Made() }, band[0]*step-step, band[0]*step)
		var hiV float64
		if band[1] >= float64(AimSolver_SPEED_STEPS) {
			hiV = vMax
		} else {
			hiV = AimSolver_edge(func(v float64) bool { return AimSolver_fly(b, s, el, v, target).Made() }, band[1]*step+step, band[1]*step)
		}
		v := 0.5 * (lo + hiV)
		aHi := AimSolver_angleReach(b, s, target, v, hood, 1)
		aLo := AimSolver_angleReach(b, s, target, v, hood, -1)
		sigV := speedSigma(v)
		if !(sigV > 0) {
			sigV = AimSolver_DEFAULT_SPEED_SIGMA_FRAC * v
		}
		pv := 2*Stats_normalCdf((hiV-lo)/2/sigV) - 1
		pa := Stats_normalCdf(aHi/sa) - Stats_normalCdf(-aLo/sa)
		score := pv * pa
		if score > 1e-9 {
			out[hi] = NewAimSolver_Candidate(hood, lo, hiV, aLo, aHi, score)
		}
	}
	return out
}

func AimSolver_widestBand(made func(int32) bool, steps int32) []float64 {
	bestLo, bestHi, cur := int32(-1), int32(-1), int32(-1)
	for k := int32(1); k <= steps+1; k++ {
		m := k <= steps && made(k)
		if m && cur < 0 {
			cur = k
		}
		if !m && cur >= 0 {
			if bestLo < 0 || k-1-cur > bestHi-bestLo {
				bestLo = cur
				bestHi = k - 1
			}
			cur = -1
		}
	}
	if bestLo < 0 {
		return nil
	}
	return []float64{float64(bestLo), float64(bestHi)}
}

func AimSolver_edge(made func(float64) bool, miss, make_ float64) float64 {
	if miss <= 0 {
		return make_
	}
	for range 25 {
		m := 0.5 * (miss + make_)
		if made(m) {
			make_ = m
		} else {
			miss = m
		}
	}
	return make_
}

func AimSolver_angleReach(b *Projectile_Ball, s *AimSolver_Spot, target *Aperture, v, hood float64, dir int32) float64 {
	step, d := 0.25, 0.0
	for d < 15 && AimSolver_fly(b, s, Physics_rad(hood+float64(dir)*(d+step)), v, target).Made() {
		d += step
	}
	lo, hi := d, d+step
	for range 12 {
		m := 0.5 * (lo + hi)
		if AimSolver_fly(b, s, Physics_rad(hood+float64(dir)*m), v, target).Made() {
			lo = m
		} else {
			hi = m
		}
	}
	return lo
}

func AimSolver_fly(b *Projectile_Ball, s *AimSolver_Spot, elevationRad, speed float64, target *Aperture) *Projectile_Result {
	v := Launcher_launchVelocity(s.YawToTarget(), elevationRad, speed, Vec2_ZERO)
	return Projectile_fly_Ball_Vec3_Vec3_Aperture(b, s.LaunchPoint(), v, target)
}
