package simtest

import "biobuzz/jrt"

// new T[n][k], in one block
func array2[T any](n, k int32) [][]T {
	a, all := make([][]T, n), make([]T, int(n)*int(k))
	for i := range a {
		a[i] = all[i*int(k) : (i+1)*int(k) : (i+1)*int(k)]
	}
	return a
}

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
