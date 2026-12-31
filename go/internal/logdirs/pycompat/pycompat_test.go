package pycompat

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"testing"
)

type failing struct{ left int }

func (f *failing) Write(b []byte) (int, error) {
	if f.left--; f.left < 0 {
		return 0, errors.New("disk full")
	}
	return len(b), nil
}

func TestInOrder(t *testing.T) {
	text := func(b []byte, from, to int) []byte {
		for ; from < to; from++ {
			b = append(strconv.AppendInt(b, int64(from), 10), '\n')
		}
		return b
	}
	for _, n := range []int{0, 1, 99, 100, 101, 60000, 60001} {
		for range 5 {
			var got bytes.Buffer
			if err := InOrder(&got, n, 100, text); err != nil || !bytes.Equal(got.Bytes(), text(nil, 0, n)) {
				t.Fatal(n, got.Len(), err)
			}
		}
	}
	if InOrder(&failing{3}, 60000, 100, text) == nil {
		t.Fatal("a failed write went unnoticed")
	}
}

func TestNumbers(t *testing.T) {
	for in, want := range map[float64]string{0: "0.0", math.Copysign(0, -1): "-0.0", 1: "1.0", 0.1: "0.1", 1e15: "1000000000000000.0", 1e16: "1e+16", 123456789012345680: "1.2345678901234568e+17",
		0.0001: "0.0001", 0.00001: "1e-05", -2.5e-300: "-2.5e-300", math.Inf(-1): "-inf"} {
		if got := Repr(in); got != want {
			t.Errorf("repr %s, want %s", got, want)
		}
	}
	for in, want := range map[string]string{" 1.5 ": "1.5", "-nan": "nan", "+NaN": "nan", "-Infinity": "-inf", "1_000.5": "1000.5", "1e999": "inf", ".5": "0.5", "5.": "5.0",
		"0x10": "bad", "1__0": "bad", "_1": "bad", "1_": "bad", "1_e5": "bad", "": "bad", "1 2": "bad", "0b1": "bad"} {
		v, err := Float(in)
		got := Repr(v)
		if err != nil {
			got = "bad"
		}
		if got != want {
			t.Errorf("float(%q) = %s, want %s", in, got, want)
		}
	}
	if s := Sum([]float64{0.1, 0.2, 0.3, 1e100, -1e100}); s != 0.6 {
		t.Errorf("sum %v", s)
	}
	if s := fmt.Sprintf("[%5.1f|%-5.1f|%+.0f|%05.1f]", F(math.NaN()), F(math.Inf(1)), F(math.Inf(1)), F(2)); s != "[  nan|inf  |+inf|002.0]" {
		t.Error(s)
	}
}

// testdata/args.json: what Python's argparse makes of each command line (scratch script argparse_cases.py)
func TestArgparse(t *testing.T) {
	raw, err := os.ReadFile("testdata/args.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Argv   []string
		Code   int
		Values map[string]string
		Err    string
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	p := &Parser{Prog: "t.py", Subs: []Sub{
		{Name: "csv", Pos: []string{"session"}, Opts: []Opt{{Long: "--grep"}, {Long: "--from", Float: true}, {Short: "-o", Long: "--out"}, {Short: "-c"}, {Long: "--kinds"}}},
		{Name: "meta", Pos: []string{"run"}, Optional: []string{"filter"}},
		{Name: "list"},
	}}
	bad := 0
	for _, c := range cases {
		var msg bytes.Buffer
		a, code := p.parse(c.Argv, io.Discard, &msg)
		values := map[string]string{}
		if a != nil {
			values = a.values
			values["cmd"] = a.Cmd
		}
		same := code == c.Code && len(values) == len(c.Values)
		for k, v := range c.Values {
			same = same && values[k] == v
		}
		got := lastLine(msg.String())
		if !same || got != c.Err {
			if bad++; bad < 15 {
				t.Errorf("%q: %d %v %q, python %d %v %q", c.Argv, code, values, got, c.Code, c.Values, c.Err)
			}
		}
	}
	if bad > 0 {
		t.Errorf("%d of %d differ", bad, len(cases))
	}
}

func lastLine(s string) string {
	b := bytes.Split(bytes.TrimSpace([]byte(s)), []byte("\n"))
	return string(b[len(b)-1])
}
