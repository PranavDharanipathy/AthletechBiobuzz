package simtest

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

func boxed(v []float64) *jrt.List[jrt.Double] {
	l := jrt.NewArrayList[jrt.Double]()
	for _, x := range v {
		l.Add(jrt.Double_valueOf(x))
	}
	return l
}

func goldLines(name string) []string {
	b, err := os.ReadFile("../go/simtest/testdata/pchip/" + name)
	if err != nil {
		panic(err)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func decimals(s string) []float64 {
	var v []float64
	for _, f := range strings.Split(s, ",") {
		x, err := strconv.ParseFloat(f, 64)
		if err != nil {
			panic(err)
		}
		v = append(v, x)
	}
	return v
}

func bits(s string) []float64 {
	var v []float64
	for _, f := range strings.Split(s, ",") {
		x, err := strconv.ParseUint(f, 16, 64)
		if err != nil {
			panic(err)
		}
		v = append(v, math.Float64frombits(x))
	}
	return v
}

// scipy.txt: SciPy 1.18.1's PchipInterpolator on 100 tables of 21-40 points
func TestShotPchipTest_moreThanTwentyPointsAreScipysPchip(t *testing.T) {
	jrt.RunTest(t, "ShotPchipTest.moreThanTwentyPointsAreScipysPchip", func(run *jrt.TestRun) {
		run.Test(func() {
			lines, worst := goldLines("scipy.txt"), 0.0
			jrt.Assert_assertEquals_long_long(100, int64(len(lines)))
			for k, line := range lines {
				f := strings.Split(line, "|")
				d, v, at, want := boxed(decimals(f[0])), boxed(decimals(f[1])), decimals(f[2]), decimals(f[3])
				m := robot.NewFlywheelVelocityModel()
				for i, x := range at {
					got := m.Velocity(d, v, 6, 0.5, x)
					worst = max(worst, math.Abs(got-want[i]))
					jrt.Assert_assertEquals_String_double_double_double(fmt.Sprintf("table %d at %v", k, x), want[i], got, 1e-9)
					jrt.Assert_assertEquals_double_double_double(got, m.Evaluate(x), 0)
				}
				first, last := d.Get(0).Unbox(), d.Get(d.Size()-1).Unbox()
				for _, off := range []float64{0, 1e-9, 0.4, 3, 1000} {
					jrt.Assert_assertEquals_String_double_double_double("flat below", v.Get(0).Unbox(), m.Velocity(d, v, 6, 0.5, first-off), 0)
					jrt.Assert_assertEquals_String_double_double_double("flat above", v.Get(v.Size()-1).Unbox(), m.Evaluate(last+off), 0)
				}
				jrt.Assert_assertTrue_boolean(jrt.Double_isNaN(m.Velocity(d, v, 6, 0.5, math.NaN())))
			}
			fmt.Printf("largest difference to SciPy %.2g ticks/s\n", worst)
		})
	})
}

// before.txt: the answers of the model as it was before PCHIP (git f31722f), as bits, 1-20 points
func TestShotPchipTest_upToTwentyPointsNotABitChanged(t *testing.T) {
	jrt.RunTest(t, "ShotPchipTest.upToTwentyPointsNotABitChanged", func(run *jrt.TestRun) {
		run.Test(func() {
			same := func(what string, want, got float64) {
				if want != want && got != got {
					return
				}
				jrt.Assert_assertEquals_String_long_long(what, int64(math.Float64bits(want)), int64(math.Float64bits(got)))
			}
			twenty := 0
			for k, line := range goldLines("before.txt") {
				f := strings.Fields(line)
				degree, _ := strconv.Atoi(f[0])
				ex, d, v := bits(f[1])[0], boxed(bits(f[2])), boxed(bits(f[3]))
				if d.Size() == 20 {
					twenty++
				}
				m := robot.NewFlywheelVelocityModel()
				for i, q := range f[4:10] {
					c, what := bits(q), fmt.Sprintf("line %d, question %d", k+1, i)
					same(what+" velocity", c[3], m.Velocity(d, v, int32(degree), ex, c[0]))
					same(what+" distanceFor", c[4], m.DistanceFor_double_double(c[1], ex))
					same(what+" distanceFor near", c[5], m.DistanceFor_double_double_double(c[1], ex, c[2]))
				}
				same("rms", bits(f[10])[0], m.Rms())
				jrt.Assert_assertEquals_Object_Object(f[11], fmt.Sprint(m.Degree()))
				jrt.Assert_assertEquals_Object_Object(f[12], strings.ReplaceAll(m.Describe(), " ", "_"))
			}
			jrt.Assert_assertTrue_boolean(twenty >= 40)
		})
	})
}

// the shot math asks the other way round: which distance does this speed reach
func TestShotPchipTest_distanceForFindsTheWayBack(t *testing.T) {
	jrt.RunTest(t, "ShotPchipTest.distanceForFindsTheWayBack", func(run *jrt.TestRun) {
		run.Test(func() {
			worst := 0.0
			for k, line := range goldLines("scipy.txt")[:50] {
				f := strings.Split(line, "|")
				ds, vs := decimals(f[0]), decimals(f[1])
				d, v := boxed(ds), boxed(vs)
				m := robot.NewFlywheelVelocityModel()
				low := 0
				for i := range vs {
					if vs[i] < vs[low] {
						low = i
					}
				}
				for x := 33.0; x <= 72; x += 0.25 {
					speed := m.Velocity(d, v, 6, 0.5, x)
					flat := math.Abs(m.Evaluate(x+0.3)-m.Evaluate(x-0.3)) < 1
					if math.Abs(x-ds[low]) <= 2.5 || flat {
						continue
					}
					for _, near := range []float64{x - 0.7, x, x + 0.7} {
						// a flat stretch has no way back
						if math.Abs(m.Evaluate(near+0.3)-m.Evaluate(near-0.3)) < 1 {
							continue
						}
						back := m.DistanceFor_double_double_double(speed, 0.5, near)
						worst = max(worst, math.Abs(back-x))
						jrt.Assert_assertEquals_String_double_double_double(fmt.Sprintf("table %d at %v near %v", k, x, near), x, back, 0.5)
					}
				}
				jrt.Assert_assertTrue_boolean(jrt.Double_isNaN(m.DistanceFor_double_double_double(vs[low]*0.95, 0.5, ds[low])))
				jrt.Assert_assertTrue_boolean(jrt.Double_isNaN(m.DistanceFor_double_double_double(2400, 0.5, 50)))
			}
			fmt.Printf("farthest off %.4f in\n", worst)
		})
	})
}

func TestShotPchipTest_pointsThatDontRiseStayOnThePolynomial(t *testing.T) {
	jrt.RunTest(t, "ShotPchipTest.pointsThatDontRiseStayOnThePolynomial", func(run *jrt.TestRun) {
		run.Test(func() {
			var ds, vs []float64
			for k := range 24 {
				ds, vs = append(ds, 33+1.5*float64(k)), append(vs, 1500+4*float64(k))
			}
			ask := func(ds, vs []float64) float64 {
				m := robot.NewFlywheelVelocityModel()
				v := m.Velocity(boxed(ds), boxed(vs), 1, 0.5, 50)
				jrt.Assert_assertTrue_String_boolean(m.Describe(), strings.Contains(m.Describe(), " u"))
				return v
			}
			swapped := append([]float64{ds[1], ds[0]}, ds[2:]...)
			moved := append([]float64{vs[1], vs[0]}, vs[2:]...)
			jrt.Assert_assertEquals_double_double_double(1500+4*17/1.5, ask(swapped, moved), 1e-6)
			vs[3] = math.NaN()
			jrt.Assert_assertEquals_double_double_double(1500+4*17/1.5, ask(ds, vs), 1e-6)
		})
	})
}
