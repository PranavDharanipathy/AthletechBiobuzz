package temporallog

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"
)

func TestSortByTimeIsStable(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 1))
	for n := range 400 {
		rows := make([]Record, n)
		for i := range rows {
			rows[i] = Record{T: float64(i/3 - r.IntN(1+r.IntN(1+n%40))), Key: int32(i)}
		}
		want := slices.Clone(rows)
		slices.SortStableFunc(want, func(a, b Record) int { return cmp.Compare(a.T, b.T) })
		sortByTime(rows)
		if !slices.Equal(rows, want) {
			t.Fatalf("%d rows", n)
		}
	}
}

func TestAppendTime(t *testing.T) {
	r := rand.New(rand.NewPCG(2, 2))
	check := func(v float64) {
		if got, want := string(appendTime(nil, v)), strconv.FormatFloat(v, 'f', 6, 64); got != want {
			t.Fatalf("%v: %s, want %s", v, got, want)
		}
	}
	for _, v := range []float64{0, math.Copysign(0, -1), 0.0000005, 0.0000015, 0.9999995, 0.9999996, -1.25, 1e6, 999999.9999996, 1e12, 9.3e9, 1e300, math.Inf(1), math.NaN()} {
		check(v)
	}
	for range 2000000 {
		//ns ticks, ties included, as the log has them
		check(float64(r.Int64N(1<<uint(1+r.IntN(50)))) * 1e-9)
		check(float64(r.Int64N(1e9)*1000+500) * 1e-9)
	}
}
