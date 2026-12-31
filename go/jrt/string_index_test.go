package jrt

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestLongText(t *testing.T) {
	p := &probeRand{7}
	for c := 0; c < 3000; c++ {
		s := strings.Repeat("x", p.pick(120)) + p.str(60) + strings.Repeat("yz", p.pick(60))
		if c%3 == 0 {
			s = strings.Repeat("ab, ", p.pick(60))
		}
		u := toUTF16(s)
		if int(String_length(s)) != len(u) {
			t.Fatalf("length %d, is %d", String_length(s), len(u))
		}
		for k := 0; k < 40; k++ {
			i := p.pick(len(u) + 1)
			j := i + p.pick(len(u)-i+1)
			if i < len(u) && String_charAt(s, int32(i)) != u[i] {
				t.Fatalf("charAt(%d) of %q", i, s)
			}
			if g := toUTF16(String_substring_int_int(s, int32(i), int32(j))); !slices.Equal(g, u[i:j]) {
				t.Fatalf("substring(%d, %d) of %q", i, j, s)
			}
			if g := toUTF16(String_substring_int(s, int32(i))); !slices.Equal(g, u[i:]) {
				t.Fatalf("substring(%d) of %q", i, s)
			}
			if g := String_indexOf_int_int(s, 'y', int32(i)); g != indexUnits(u, []uint16{'y'}, i) {
				t.Fatalf("indexOf('y', %d) of %q = %d", i, s, g)
			}
		}
	}
}

func scan(s string) (n int32) {
	for i := int32(0); i < String_length(s); i++ {
		n = 31*n + int32(String_charAt(s, i))
	}
	return n
}

// charAt and length in a loop over a big file must not be quadratic
func TestScanIsLinear(t *testing.T) {
	for _, s := range []string{strings.Repeat("0123456789 {\"a\": 1.5}\n", 20000), strings.Repeat("grad \u00b0, 1.5\n", 40000)} {
		t0 := time.Now()
		h := scan(s)
		if d := time.Since(t0); d > 3*time.Second {
			t.Errorf("%d bytes took %v", len(s), d)
		}
		if h != String_hashCode(s) {
			t.Error("not the same characters")
		}
	}
}

func BenchmarkScan(b *testing.B) {
	s := strings.Repeat("0123456789 {\"a\": 1.5}\n", 5000)
	for i := 0; i < b.N; i++ {
		sinkI += int64(scan(s))
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/float64(len(s)), "ns/char")
}
