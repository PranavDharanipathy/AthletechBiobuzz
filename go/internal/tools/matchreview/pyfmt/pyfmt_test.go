package pyfmt

import (
	"encoding/json"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// testdata/python.json is what python 3.14 prints and reads; PYFMT_CASES names another file of the same kind
func TestLikePython(t *testing.T) {
	path := "testdata/python.json"
	if p := os.Getenv("PYFMT_CASES"); p != "" {
		path = p
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Floats [][5]string
		Nums   [][3]any
		Strs   [][2]string
		JSON   [][3]*string
		Rows   [][2]any
		Write  [][2]any
	}
	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Floats) < 100 || len(c.Nums) < 20 || len(c.JSON) < 20 || len(c.Rows) < 5 || len(c.Write) < 5 || len(c.Strs) < 5 {
		t.Fatal("cases are missing")
	}
	for _, x := range c.Floats {
		v, err := strconv.ParseFloat(x[0], 64)
		if err != nil {
			t.Fatal(err)
		}
		got := [5]string{x[0], Float(v), x[2], F("%.6g", v), Dumps(v, -1, false)}
		if x[2] != "" {
			got[2] = F("%.2f", v)
		}
		if got != x {
			t.Errorf("python %q go %q", x, got)
		}
	}
	for _, x := range c.Nums {
		s := x[0].(string)
		if f, ok := Num(s); ok != (x[1] != nil) || ok && Float(f) != x[1] {
			t.Errorf("float(%q) = %v, go %v %v", s, x[1], f, ok)
		}
		if n, ok := Whole(s); ok != (x[2] != nil) || ok && float64(n) != x[2] {
			t.Errorf("int(%q) = %v, go %v %v", s, x[2], n, ok)
		}
	}
	for _, x := range c.Strs {
		if got := ReprString(x[0]); got != x[1] {
			t.Errorf("repr %q, go %q", x[1], got)
		}
	}
	for _, x := range c.JSON {
		v, err := Loads(*x[0])
		if (err == nil) != (x[1] != nil) {
			t.Errorf("%q: go says %v, python %v", *x[0], err, x[1] != nil)
			continue
		}
		if err == nil && (Dumps(v, -1, false) != *x[1] || Dumps(v, 1, true) != *x[2]) {
			t.Errorf("%q: %s %s", *x[0], Dumps(v, -1, false), Dumps(v, 1, true))
		}
	}
	list := func(v any) (out []string) {
		for _, x := range v.([]any) {
			out = append(out, x.(string))
		}
		return out
	}
	for _, x := range c.Rows {
		got, want := CSVRows(x[0].(string)), x[1].([]any)
		same := len(got) == len(want)
		for i := 0; same && i < len(got); i++ {
			same = slices.Equal(got[i], list(want[i]))
		}
		if !same {
			t.Errorf("%q: python %q go %q", x[0], want, got)
		}
	}
	for _, x := range c.Write {
		var b strings.Builder
		if CSVRow(&b, list(x[0])...); b.String() != x[1] {
			t.Errorf("%q: python %q go %q", x[0], x[1], b.String())
		}
	}
}
