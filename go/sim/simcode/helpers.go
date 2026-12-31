// Package simcode is the half of the sims that runs the robot's own code, and the profile and sim commands (Main). Its own package, so the
// rest (sim) isn't compiled again for every change of the robot.
package simcode

import "biobuzz/jrt"

// c ? a : b, for sides that may both run
func either[T any](c bool, a, b T) T {
	if c {
		return a
	}
	return b
}

// Math.max, faster than Go's own on float64
func fmax(a, b float64) float64 { return jrt.Math_max_double_double(a, b) }

// Math.min
func fmin(a, b float64) float64 { return jrt.Math_min_double_double(a, b) }
