package py

import (
	_ "embed"
	"encoding/json"
	"math"
	"strconv"
	"testing"
)

// CPython 3.14's own answers
//
//go:embed testdata/values.json
var values []byte

func number(t *testing.T, s any) float64 {
	t.Helper()
	v, err := strconv.ParseFloat(s.(string), 64)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestLikePython(t *testing.T) {
	var v struct {
		Hypot, Text, Sum [][]any
		Float            [][3]string
	}
	if err := json.Unmarshal(values, &v); err != nil {
		t.Fatal(err)
	}
	for _, c := range v.Hypot {
		if got := Hypot(c[0].(float64), c[1].(float64)); got != number(t, c[2]) {
			t.Errorf("hypot %v %v = %v want %v", c[0], c[1], got, number(t, c[2]))
		}
	}
	for _, c := range v.Text {
		if got := F(c[0].(string), number(t, c[1])); got != c[2] {
			t.Errorf("%v %% %v = %q want %q", c[0], c[1], got, c[2])
		}
	}
	for _, c := range v.Sum {
		var xs []float64
		for _, x := range c[0].([]any) {
			xs = append(xs, x.(float64))
		}
		if got := Sum(xs); got != number(t, c[1]) {
			t.Errorf("sum %v = %v want %v", xs, got, number(t, c[1]))
		}
	}
	for _, c := range v.Float {
		got, err := ParseFloat(c[0])
		if c[2] != "" {
			if err == nil || err.Error() != c[2] {
				t.Errorf("float(%q): %v want %s", c[0], err, c[2])
			}
		} else if err != nil || Repr(got) != c[1] {
			t.Errorf("float(%q) = %v %v want %s", c[0], got, err, c[1])
		}
	}
}

// sin(pi), 2 pi, 60 deg: Go's own are off there
func TestSinCosAreTheNearestDouble(t *testing.T) {
	for _, c := range []struct{ x, sin, cos float64 }{
		{math.Pi, 1.2246467991473532e-16, -1},
		{math.Pi / 2, 1, 6.123233995736766e-17},
		{-math.Pi / 2, -1, 6.123233995736766e-17},
		{2 * math.Pi, -2.4492935982947064e-16, 1},
		{Radians(60), 0.8660254037844386, 0.5000000000000001},
		{1, 0.8414709848078965, 0.5403023058681398},
		{0, 0, 1},
	} {
		if s, k := Sin(c.x), Cos(c.x); s != c.sin || k != c.cos {
			t.Errorf("%v: sin %v want %v, cos %v want %v", c.x, s, c.sin, k, c.cos)
		}
	}
	if !math.IsNaN(Sin(math.Inf(1))) || !math.IsNaN(Cos(math.NaN())) || !math.Signbit(Sin(math.Copysign(0, -1))) {
		t.Error("inf, nan or -0")
	}
	for x := -10.0; x < 10; x += 0.0137 {
		if math.Abs(Sin(x)-math.Sin(x)) > 1e-14 || math.Abs(Cos(x)-math.Cos(x)) > 1e-14 {
			t.Fatal(x)
		}
	}
}
