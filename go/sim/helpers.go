package sim

import "biobuzz/jrt"

// new T[n][k], in one block
func array2[T any](n, k int32) [][]T {
	a, all := make([][]T, n), make([]T, int(n)*int(k))
	for i := range a {
		a[i] = all[i*int(k) : (i+1)*int(k) : (i+1)*int(k)]
	}
	return a
}

// (T) x, null stays null
func cast[T any](x any) (t T) {
	if x != nil {
		t = x.(T)
	}
	return t
}

// Object.clone
func clone[T any](p *T) *T {
	c := *p
	return &c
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

// new String[n]
func nulls(n int32) []string {
	a := make([]string, n)
	for i := range a {
		a[i] = jrt.NullString
	}
	return a
}
