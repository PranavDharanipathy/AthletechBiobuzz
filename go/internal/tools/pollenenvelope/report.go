// Package pollenenvelope is an illustrative frontal pollen mouth-entry envelope, no robot commands or measured success rates
// (was tools/pollen_shot_envelope.py).
package pollenenvelope

import (
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"

	"biobuzz/internal/cli"
	"biobuzz/internal/tools/fieldgeometry/py"
)

func init() {
	cli.Register("pollen-envelope", "illustrative frontal pollen entry envelope over uncertainty corners (JSON)", Run)
}

type result struct {
	feet, angle    int
	speed, rpm     float64
	cases, without int
	worstInches    float64
}

func corners(feet, angle int) (result, error) {
	var metres float64 = 0.3048
	distance, deg := float64(feet)*metres, float64(angle)
	speed := solve(distance, deg)
	var margins []float64
	for _, da := range []float64{-2, 2} {
		for _, dv := range []float64{-0.05, 0.05} {
			for _, dd := range []float64{-0.05, 0.05} {
				for _, dh := range []float64{-0.0127, 0.0127} {
					for _, dy := range []float64{-0.025, 0.025} {
						for _, cd := range []float64{0.3, 0.6} {
							for _, cl := range []float64{0, 0.2} {
								m := -1.0
								if q, ok := cross(distance+dd, deg+da, speed*(1+dv), cd, cl, dh, true); ok {
									m = localMargin(distance+dd, q, dy)
								}
								margins = append(margins, m)
							}
						}
					}
				}
			}
		}
	}
	r := result{feet: feet, angle: angle, speed: py.Round(speed, 3), cases: len(margins)}
	var eta, wheel float64 = 0.45, 0.072
	r.rpm = math.RoundToEven(60 * speed / (eta * pi * wheel))
	worst := math.Inf(1)
	for _, m := range margins {
		if m <= 0 {
			r.without++
		}
		worst = math.Min(worst, m)
	}
	r.worstInches = py.Round(worst/inch, 2)
	return r, nil
}

// the drag-free closed form has to land where the integrator does
func selfCheck() error {
	for _, c := range [2][2]float64{{1.8288, 54}, {2.4384, 50}} {
		distance, angle := c[0], c[1]
		a := py.Radians(angle)
		var g float64 = 9.80665
		ca := math.Cos(a)
		speed := math.Sqrt(g * float64(distance*distance) / (2 * float64(ca*ca) * (float64(distance*math.Tan(a)) - (targetZ - release(angle)))))
		q, ok := cross(distance, angle, speed, 0, 0, 0, false)
		if !ok || !(math.Abs(q[1]-targetZ) < 4e-5) {
			return errors.New("the integrator doesn't match the drag-free closed form")
		}
	}
	return nil
}

const warning = "Hypothetical uncertainty corners; no retention/interior collision model or measured success probability. " +
	"Angle perturbations above estimated 54-degree hood range are hypothetical exit-direction errors, never servo commands."

// Run is `bb pollen-envelope`
func Run(argv []string) int {
	out, err := report()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println(out)
	return 0
}

func report() (string, error) {
	if err := selfCheck(); err != nil {
		return "", err
	}
	var results [4]result
	var errs [4]error
	var wg sync.WaitGroup
	for i, feet := range []int{6, 8} {
		for j, angle := range []int{50, 54} {
			n := i*2 + j
			wg.Go(func() { results[n], errs[n] = corners(feet, angle) })
		}
	}
	wg.Wait()
	if err := errors.Join(errs[:]...); err != nil {
		return "", err
	}
	// json.dumps(indent=2), by hand: Python writes 3.0 where encoding/json writes 3
	var list []string
	for _, r := range results {
		list = append(list, block("{", "    ", "}", []string{
			field("distance_ft", strconv.Itoa(r.feet)),
			field("nominal_angle_deg", strconv.Itoa(r.angle)),
			field("nominal_speed_mps", py.Repr(r.speed)),
			field("illustrative_rpm_eta045", strconv.FormatFloat(r.rpm, 'f', 0, 64)),
			field("uncertainty_cases", strconv.Itoa(r.cases)),
			field("cases_without_local_rim_clearance", strconv.Itoa(r.without)),
			field("worst_local_margin_in", py.Repr(r.worstInches)),
		}))
	}
	assumptions := block("{", "  ", "}", []string{
		field("angle_error_deg", "2"),
		field("speed_error_fraction", "0.05"),
		field("range_error_m", "0.05"),
		field("release_height_error_m", "0.0127"),
		field("lateral_error_m", "0.025"),
		field("cd_bounds", block("[", "    ", "]", []string{"0.3", "0.6"})),
		field("cl_bounds", block("[", "    ", "]", []string{"0", "0.2"})),
		field("extra_ball_radius_m", "0.002"),
		field("extra_rim_margin_m", "0.005"),
	})
	return block("{", "", "}", []string{
		field("warning", `"`+warning+`"`),
		field("assumptions", assumptions),
		field("results", block("[", "  ", "]", list)),
	}), nil
}

func field(name, value string) string { return `"` + name + `": ` + value }

// outer = the indent the closing bracket sits at
func block(open, outer, close string, items []string) string {
	inner := outer + "  "
	return open + "\n" + inner + strings.Join(items, ",\n"+inner) + "\n" + outer + close
}
