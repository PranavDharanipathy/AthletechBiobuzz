package tuningpull

import (
	"cmp"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
)

// bits, TuningAnalyzer.fmt, String.format, fmt(round(v, line % 4)) as JDK 25 printed them. BB_JAVA_NUMBERS: a bigger file
func TestNumbersPrintLikeJava(t *testing.T) {
	b, err := os.ReadFile(cmp.Or(os.Getenv("BB_JAVA_NUMBERS"), "testdata/java-numbers.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	bad := 0
	for i, line := range strings.Split(strings.TrimSpace(strings.ReplaceAll(string(b), "\r", "")), "\n") {
		p := strings.Split(line, "\t")
		bits, _ := strconv.ParseInt(p[0], 10, 64)
		v := math.Float64frombits(uint64(bits))
		got := []string{number(v), strings.Join([]string{fixed(v, 0), fixed(v, 1), fixed(v, 2), fixed(v, 4), signed(v, 0)}, " "), number(round(v, i%4))}
		for k, g := range got {
			if g != p[k+1] && bad < 20 {
				bad++
				t.Errorf("line %d, %v: got %q, Java %q", i+1, v, g, p[k+1])
			}
		}
	}
}

func TestParseDouble(t *testing.T) {
	for s, want := range map[string]float64{" 1.5 ": 1.5, "1.5d": 1.5, "2F": 2, "-Infinity": math.Inf(-1), "1e999": math.Inf(1), ".5": 0.5, "5.": 5, "+3": 3, "0x1p3": 8} {
		if v, ok := parseDouble(s); !ok || v != want {
			t.Errorf("%q: %v %v", s, v, ok)
		}
	}
	for _, s := range []string{"", " ", "x", "inf", "nan", "infinity", "1_000", "--1", "d", "1,5", "-"} {
		if v, ok := parseDouble(s); ok {
			t.Errorf("%q is no Java number, got %v", s, v)
		}
	}
}
