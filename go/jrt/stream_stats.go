package jrt

import "math"

type DoubleSummaryStatistics struct {
	k        kahan
	min, max float64
}

func NewDoubleSummaryStatistics() *DoubleSummaryStatistics {
	return &DoubleSummaryStatistics{min: math.Inf(1), max: math.Inf(-1)}
}

func (s *DoubleSummaryStatistics) Accept(x float64) {
	s.k.add(x)
	s.min, s.max = Math_min_double_double(s.min, x), Math_max_double_double(s.max, x)
}

func (s *DoubleSummaryStatistics) Combine(o *DoubleSummaryStatistics) {
	s.k.join(&o.k)
	s.min, s.max = Math_min_double_double(s.min, o.min), Math_max_double_double(s.max, o.max)
}

func (s *DoubleSummaryStatistics) GetCount() int64 { return s.k.n }
func (s *DoubleSummaryStatistics) GetSum() float64 { return s.k.sum() }
func (s *DoubleSummaryStatistics) GetMin() float64 { return s.min }
func (s *DoubleSummaryStatistics) GetMax() float64 { return s.max }
func (s *DoubleSummaryStatistics) GetAverage() float64 {
	if s.k.n == 0 {
		return 0
	}
	return s.k.average()
}

func (s *DoubleSummaryStatistics) ToString() string {
	return String_format_String_Array("DoubleSummaryStatistics{count=%d, sum=%f, min=%f, average=%f, max=%f}", s.k.n, s.GetSum(), s.min, s.GetAverage(), s.max)
}

type wholeStats[T int32 | int64] struct {
	n, sum   int64
	min, max T
}

func (s *wholeStats[T]) add(x T) {
	s.n++
	s.sum += int64(x)
	s.min, s.max = min(s.min, x), max(s.max, x)
}

func (s *wholeStats[T]) join(o *wholeStats[T]) {
	s.n += o.n
	s.sum += o.sum
	s.min, s.max = min(s.min, o.min), max(s.max, o.max)
}

func (s *wholeStats[T]) GetCount() int64 { return s.n }
func (s *wholeStats[T]) GetSum() int64   { return s.sum }
func (s *wholeStats[T]) GetMin() T       { return s.min }
func (s *wholeStats[T]) GetMax() T       { return s.max }
func (s *wholeStats[T]) GetAverage() float64 {
	if s.n == 0 {
		return 0
	}
	return float64(s.sum) / float64(s.n)
}

func (s *wholeStats[T]) average() *OptionalDouble {
	if s.n == 0 {
		return OptionalDouble_empty()
	}
	return OptionalDouble_of(s.GetAverage())
}

func (s *wholeStats[T]) text(name string) string {
	return String_format_String_Array("%s{count=%d, sum=%d, min=%d, average=%f, max=%d}", name, s.n, s.sum, s.min, s.GetAverage(), s.max)
}

type IntSummaryStatistics struct{ wholeStats[int32] }

func NewIntSummaryStatistics() *IntSummaryStatistics {
	return &IntSummaryStatistics{wholeStats[int32]{min: math.MaxInt32, max: math.MinInt32}}
}
func (s *IntSummaryStatistics) Accept(x int32)                  { s.add(x) }
func (s *IntSummaryStatistics) Combine(o *IntSummaryStatistics) { s.join(&o.wholeStats) }
func (s *IntSummaryStatistics) ToString() string                { return s.text("IntSummaryStatistics") }

type LongSummaryStatistics struct{ wholeStats[int64] }

func NewLongSummaryStatistics() *LongSummaryStatistics {
	return &LongSummaryStatistics{wholeStats[int64]{min: math.MaxInt64, max: math.MinInt64}}
}
func (s *LongSummaryStatistics) Accept(x int64)                   { s.add(x) }
func (s *LongSummaryStatistics) Combine(o *LongSummaryStatistics) { s.join(&o.wholeStats) }
func (s *LongSummaryStatistics) ToString() string                 { return s.text("LongSummaryStatistics") }
