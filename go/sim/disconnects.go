package sim

import (
	"math"

	"biobuzz/jrt"
)

var Disconnects_CAUSES = []string{"static discharge", "brownout", "impact", "current surge", "current drop", "motor noise", "random"}

const (
	Disconnects_ESD      int32 = 0
	Disconnects_BROWNOUT int32 = 1
	Disconnects_IMPACT   int32 = 2
	Disconnects_SURGE    int32 = 3
	Disconnects_DROP     int32 = 4
	Disconnects_EMI      int32 = 5
	Disconnects_RANDOM   int32 = 6
)

type Disconnects_Mode struct {
	Id                                                                          string
	StopsRobot                                                                  bool
	Esd50J, BrownoutV, ImpactG50, Surge50, Drop50, EmiPerSecAt40A, RandomPerSec float64
	OutageS                                                                     *Distribution
}

func NewDisconnects_Mode(id string, stopsRobot bool, esd50J, brownoutV, impactG50, surge50, drop50, emiPerSecAt40A, randomPerSec float64, outageS *Distribution) *Disconnects_Mode {
	return &Disconnects_Mode{
		Id:             id,
		StopsRobot:     stopsRobot,
		Esd50J:         esd50J,
		BrownoutV:      brownoutV,
		ImpactG50:      impactG50,
		Surge50:        surge50,
		Drop50:         drop50,
		EmiPerSecAt40A: emiPerSecAt40A,
		RandomPerSec:   randomPerSec,
		OutageS:        outageS,
	}
}

type Disconnects_Stress struct {
	MatchS, ActiveS        float64
	Esd                    *jrt.List[[]float64]
	Impacts                *jrt.List[[]float64]
	BusV, Current          []float32
	Dt, HoldS, DidtWindowS float64
}

func NewDisconnects_Stress(matchS, activeS float64, esd, impacts *jrt.List[[]float64], busV, current []float32, dt, holdS, didtWindowS float64) *Disconnects_Stress {
	return &Disconnects_Stress{MatchS: matchS, ActiveS: activeS, Esd: esd, Impacts: impacts, BusV: busV, Current: current, Dt: dt, HoldS: holdS, DidtWindowS: didtWindowS}
}

type Disconnects_Result struct {
	Expected, AtLeastOne        []float64
	ByCause                     [][]float64
	AnyProb                     float64
	Timeline                    *jrt.List[[]float64]
	DowntimeS, PartialDowntimeS float64
	HazardPerBin                []float64
}

func NewDisconnects_Result(expected, atLeastOne []float64, byCause [][]float64, anyProb float64, timeline *jrt.List[[]float64], downtimeS, partialDowntimeS float64, hazardPerBin []float64) *Disconnects_Result {
	return &Disconnects_Result{
		Expected:         expected,
		AtLeastOne:       atLeastOne,
		ByCause:          byCause,
		AnyProb:          anyProb,
		Timeline:         timeline,
		DowntimeS:        downtimeS,
		PartialDowntimeS: partialDowntimeS,
		HazardPerBin:     hazardPerBin,
	}
}

const Disconnects_BIN_S float64 = 10

func Disconnects_fragility(x, x50, spread float64) float64 {
	if !(x > 0) || !(x50 > 0) || !jrt.Double_isFinite(x50) {
		return 0
	}
	return Stats_normalCdf(jrt.Math_log(x/x50) / fmax(1e-6, spread))
}

func Disconnects_slopePeaks(current []float32, dt, windowS, floor float64, rising bool) *jrt.List[[]float64] {
	out := jrt.NewArrayList[[]float64]()
	w := max(1, int32(jrt.Math_round(windowS/dt)))
	peak, tPeak := 0.0, 0.0
	in := false
	for i := w; i < int32(len(current)); i++ {
		s := float64(current[i]-current[i-w]) / (float64(w) * dt * 1000)
		if !rising {
			s = -s
		}
		if s > floor {
			if !in || s > peak {
				peak = s
				tPeak = float64(i) * dt
			}
			in = true
		} else if in && s < floor/2 {
			out.Add([]float64{tPeak, peak})
			in = false
			peak = 0
		}
	}
	if in {
		out.Add([]float64{tPeak, peak})
	}
	return out
}

func Disconnects_brownouts(busV []float32, dt, v, holdS float64) *jrt.List[jrt.Double] {
	out := jrt.NewArrayList[jrt.Double]()
	if !(v > 0) {
		return out
	}
	need, run := max(1, jrt.D2I(math.Ceil(holdS/dt))), int32(0)
	fired := false
	for i := range busV {
		if float64(busV[i]) < v {
			run++
			if run >= need && !fired {
				out.Add(jrt.Double_valueOf(float64(i) * dt))
				fired = true
			}
		} else {
			run = 0
			fired = false
		}
	}
	return out
}

func Disconnects_evaluate(modes *jrt.List[*Disconnects_Mode], s *Disconnects_Stress, spread float64, rng *Rng) *Disconnects_Result {
	nm := modes.Size()
	expected := make([]float64, nm)
	atLeast := make([]float64, nm)
	byCause := array2[float64](nm, int32(len(Disconnects_CAUSES)))
	bins := jrt.D2I(math.Ceil(s.MatchS / Disconnects_BIN_S))
	hazard := make([]float64, bins)
	candidates := jrt.NewArrayList[[]float64]()

	minSurge, minDrop := jrt.Double_POSITIVE_INFINITY, jrt.Double_POSITIVE_INFINITY
	for i2 := range modes.Size() {
		m := modes.Get(i2)
		if m.Surge50 > 0 {
			minSurge = fmin(minSurge, m.Surge50)
		}
		if m.Drop50 > 0 {
			minDrop = fmin(minDrop, m.Drop50)
		}
	}
	var surges *jrt.List[[]float64]
	if jrt.Double_isFinite(minSurge) {
		surges = Disconnects_slopePeaks(s.Current, s.Dt, s.DidtWindowS, minSurge*jrt.Math_exp(-5*spread), true)
	} else {
		surges = jrt.NewArrayList[[]float64]()
	}
	var drops *jrt.List[[]float64]
	if jrt.Double_isFinite(minDrop) {
		drops = Disconnects_slopePeaks(s.Current, s.Dt, s.DidtWindowS, minDrop*jrt.Math_exp(-5*spread), false)
	} else {
		drops = jrt.NewArrayList[[]float64]()
	}

	emiExposure := make([]float64, bins)
	for i := range s.Current {
		r := float64(s.Current[i]) / 40.0
		b := min(bins-1, jrt.D2I(float64(i)*s.Dt/Disconnects_BIN_S))
		emiExposure[b] += r * r * s.Dt
	}

	for mi := range nm {
		m := modes.Get(mi)
		logNone := 0.0
		certain := false
		for e := range s.Esd.All() {
			logNone += Disconnects_add(Disconnects_fragility(e[1], m.Esd50J, spread), e[0], mi, Disconnects_ESD, byCause, hazard, candidates, rng)
		}
		for e := range s.Impacts.All() {
			logNone += Disconnects_add(Disconnects_fragility(e[1], m.ImpactG50, spread), e[0], mi, Disconnects_IMPACT, byCause, hazard, candidates, rng)
		}
		for e := range surges.All() {
			logNone += Disconnects_add(Disconnects_fragility(e[1], m.Surge50, spread), e[0], mi, Disconnects_SURGE, byCause, hazard, candidates, rng)
		}
		for e := range drops.All() {
			logNone += Disconnects_add(Disconnects_fragility(e[1], m.Drop50, spread), e[0], mi, Disconnects_DROP, byCause, hazard, candidates, rng)
		}
		for t_ := range Disconnects_brownouts(s.BusV, s.Dt, m.BrownoutV, s.HoldS).All() {
			t := t_.Unbox()
			Disconnects_add(1, t, mi, Disconnects_BROWNOUT, byCause, hazard, candidates, rng)
			certain = true
		}
		lambda := 0.0
		for b := range bins {
			emi := 0.0
			if m.EmiPerSecAt40A > 0 {
				emi = m.EmiPerSecAt40A * emiExposure[b]
			}
			rnd := 0.0
			if m.RandomPerSec > 0 {
				rnd = m.RandomPerSec * fmin(Disconnects_BIN_S, s.MatchS-float64(b)*Disconnects_BIN_S) * s.ActiveS / s.MatchS
			}
			lambda += emi + rnd
			byCause[mi][Disconnects_EMI] += emi
			byCause[mi][Disconnects_RANDOM] += rnd
			hazard[b] += emi + rnd
			tot := emi + rnd
			u := rng.Uniform()
			pk := jrt.Math_exp(-tot)
			cum := pk
			var count int32
			for u > cum && count < 5 {
				count++
				pk *= tot / float64(count)
				cum += pk
			}
			for range count {
				candidates.Add([]float64{(float64(b) + rng.Uniform()) * Disconnects_BIN_S, float64(mi), float64(either(emi >= rnd, Disconnects_EMI, Disconnects_RANDOM))})
			}
		}
		sum := 0.0
		for _, v := range byCause[mi] {
			sum += v
		}
		expected[mi] = sum
		if certain {
			atLeast[mi] = 1
		} else {
			atLeast[mi] = 1 - jrt.Math_exp(logNone-lambda)
		}
	}
	none := 1.0
	for _, p := range atLeast {
		none *= 1 - p
	}

	jrt.Collections_sort_List_Comparator(candidates, func(a, b []float64) int32 { return jrt.Double_compare(a[0], b[0]) })
	downUntil := make([]float64, nm)
	hub := int32(-1)
	for i := range nm {
		if jrt.String_equals_String(modes.Get(i).Id, "control_hub_reboot") {
			hub = i
		}
	}
	timeline := jrt.NewArrayList[[]float64]()
	full, partial := jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64]()
	for c := range candidates.All() {
		mi := jrt.D2I(c[1])
		if c[0] > s.MatchS {
			continue
		}
		if c[0] < downUntil[mi] {
			continue
		}
		if hub >= 0 && c[0] < downUntil[hub] {
			continue
		}
		m := modes.Get(mi)
		out := 0.0
		if m.OutageS.IsKnown() {
			out = fmax(0, m.OutageS.Sample(rng))
		}
		end := fmin(s.MatchS, c[0]+out)
		downUntil[mi] = end
		timeline.Add([]float64{c[0], float64(mi), end - c[0], c[2]})
		either(m.StopsRobot, full, partial).Add([]float64{c[0], end})
	}
	fullS := Disconnects_unionLength(full)
	partialS := fmax(0, Disconnects_unionLength(Disconnects_concat(full, partial))-fullS)
	return NewDisconnects_Result(expected, atLeast, byCause, 1-none, timeline, fullS, partialS, hazard)
}

func Disconnects_add(p, t float64, mi, cause int32, byCause [][]float64, hazard []float64, cand *jrt.List[[]float64], rng *Rng) float64 {
	if p <= 0 {
		return 0
	}
	byCause[mi][cause] += p
	b := min(int32(len(hazard)-1), max(0, jrt.D2I(t/Disconnects_BIN_S)))
	hazard[b] += p
	if rng.Uniform() < p {
		cand.Add([]float64{t, float64(mi), float64(cause)})
	}
	if p >= 1 {
		return jrt.Double_NEGATIVE_INFINITY
	}
	return jrt.Math_log1p(-p)
}

func Disconnects_concat(a, b *jrt.List[[]float64]) *jrt.List[[]float64] {
	out := jrt.NewArrayList_Collection[[]float64](a)
	jrt.List_addAll(out, b)
	return out
}

func Disconnects_unionLength(intervals *jrt.List[[]float64]) float64 {
	s := jrt.NewArrayList_Collection[[]float64](intervals)
	jrt.Collections_sort_List_Comparator(s, func(a, b []float64) int32 { return jrt.Double_compare(a[0], b[0]) })
	total, curS, curE := 0.0, jrt.Double_NaN, jrt.Double_NaN
	for i := range s.Size() {
		iv := s.Get(i)
		if curS != curS || iv[0] > curE {
			if !(curS != curS) {
				total += curE - curS
			}
			curS = iv[0]
			curE = iv[1]
		} else {
			curE = fmax(curE, iv[1])
		}
	}
	if !(curS != curS) {
		total += curE - curS
	}
	return total
}
