package jrt

import (
	"math"
	"testing"
)

var (
	sinkF float64
	sinkI int64
	sinkS string
)

func benchArgs(lo, hi float64) (a [256]float64) {
	r := NewRandom(5)
	for i := range a {
		a[i] = lo + (hi-lo)*r.NextDouble()
	}
	return a
}

func BenchmarkMath(b *testing.B) {
	one := func(name string, lo, hi float64, java, std func(float64) float64) {
		a := benchArgs(lo, hi)
		run := func(kind string, f func(float64) float64) {
			b.Run(name+"/"+kind, func(b *testing.B) {
				b.ReportAllocs()
				s := 0.0
				for i := 0; i < b.N; i++ {
					s += f(a[i&255])
				}
				sinkF = s
			})
		}
		run("jrt", java)
		run("go", std)
	}
	one("sin", -3.1, 3.1, Math_sin, math.Sin)
	one("cos", -3.1, 3.1, Math_cos, math.Cos)
	one("sin_far", -3000, 3000, Math_sin, math.Sin)
	one("tan", -1.5, 1.5, Math_tan, math.Tan)
	one("asin", -1, 1, Math_asin, math.Asin)
	one("atan", -5, 5, Math_atan, math.Atan)
	one("exp", -10, 3, Math_exp, math.Exp)
	one("expm1", -2, 2, Math_expm1, math.Expm1)
	one("log", 0.01, 50, Math_log, math.Log)
	one("log1p", 0, 3, Math_log1p, math.Log1p)
	one("tanh", -3, 3, Math_tanh, math.Tanh)
	one("rint", -50, 50, Math_rint, math.RoundToEven)
	one("round", -50, 50, func(x float64) float64 { return float64(Math_round(x)) }, math.Round)
	two := func(name string, java, std func(a, b float64) float64) {
		x, y := benchArgs(-5, 5), benchArgs(0.1, 7)
		one(name, 0, 255, func(i float64) float64 { return java(x[int(i)], y[int(i)]) }, func(i float64) float64 { return std(x[int(i)], y[int(i)]) })
	}
	two("atan2", Math_atan2, math.Atan2)
	two("fast_atan2", FastMath_atan2, math.Atan2)
	two("hypot", Math_hypot, math.Hypot)
	two("pow", func(a, b float64) float64 { return Math_pow(b, a) }, func(a, b float64) float64 { return math.Pow(b, a) })
	two("mod", Mod_double, math.Mod)
	two("rem", Math_IEEEremainder, math.Remainder)
	two("max", Math_max_double_double, math.Max)
}

func BenchmarkRandom(b *testing.B) {
	b.Run("gaussian", func(b *testing.B) {
		b.ReportAllocs()
		r := NewRandom(1)
		for i := 0; i < b.N; i++ {
			sinkF += r.NextGaussian()
		}
	})
	b.Run("double", func(b *testing.B) {
		r := NewRandom(1)
		for i := 0; i < b.N; i++ {
			sinkF += r.NextDouble()
		}
	})
	b.Run("splittable", func(b *testing.B) {
		r := NewSplittableRandom(1)
		for i := 0; i < b.N; i++ {
			sinkF += r.NextDouble()
		}
	})
}

func BenchmarkText(b *testing.B) {
	a := benchArgs(-900, 900)
	run := func(name string, f func(x float64) string) {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				sinkS = f(a[i&255])
			}
		})
	}
	run("toString17", Double_toString)
	run("toString3", func(x float64) string { return Double_toString(float64(Math_round(x*1000)) / 1000) })
	run("f2", func(x float64) string { return String_format_Locale_String_Array(Locale_US, "%.2f", x) })
	run("g4", func(x float64) string { return String_format_Locale_String_Array(Locale_US, "%.4g", x) })
	run("mixed", func(x float64) string {
		return String_format_Locale_String_Array(Locale_US, "%-12s %6.1f in %5d%n", "left", x, int32(7))
	})
	run("decimal6", func(x float64) string {
		return NewBigDecimal_double(x).Round(NewMathContext(6)).StripTrailingZeros().ToPlainString()
	})
	run("parse", func(x float64) string { sinkF = Double_parseDouble("123.456"); return "" })
	run("split", func(x float64) string { return String_split_String("1.5,2.5,3.5,4,5,6", ",")[2] })
	run("regex", func(x float64) string {
		sinkI += int64(Box_hashCode(BoxOf(String_matches("20281229-101112", "\\d{8}-\\d{6}"))))
		return ""
	})
	run("replaceAll", func(x float64) string { return String_replaceAll("12.5000", "0+$", "") })
}
