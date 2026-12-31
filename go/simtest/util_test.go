package simtest

import (
	"testing"

	"biobuzz/jrt"
	"biobuzz/sim"
)

type UtilTest struct{}

func NewUtilTest() *UtilTest { return &UtilTest{} }

func (u *UtilTest) TableInterpolatesAndClamps() {
	t := sim.NewTable1D([]float64{2, 0, 1}, []float64{4, 0, 1})
	jrt.Assert_assertEquals_double_double_double(0.5, t.At(0.5), 1e-12)
	jrt.Assert_assertEquals_double_double_double(2.5, t.At(1.5), 1e-12)
	jrt.Assert_assertEquals_double_double_double(4, t.At(9), 0)
	jrt.Assert_assertEquals_double_double_double(0, t.At(-3), 0)
}

func (u *UtilTest) StatsBasics() {
	f := sim.Stats_linearFit([]float64{0, 1, 2, 3}, []float64{1, 3, 5, 7})
	jrt.Assert_assertEquals_double_double_double(2, f.Slope(), 1e-12)
	jrt.Assert_assertEquals_double_double_double(1, f.Intercept(), 1e-12)
	jrt.Assert_assertEquals_double_double_double(0.5, sim.Stats_normalCdf(0), 1e-7)
	jrt.Assert_assertEquals_double_double_double(0.975, sim.Stats_normalCdf(1.959964), 1e-6)
	w := sim.Stats_wilson(50, 100)
	jrt.Assert_assertTrue_boolean(w[0] < 0.5 && w[1] > 0.5 && w[1]-w[0] < 0.21)
	jrt.Assert_assertEquals_double_double_double(5, sim.Stats_percentile([]float64{1, 9, 5}, 50), 0)
}

func (u *UtilTest) JsonRoundTrip() {
	m := jrt.NewLinkedHashMap[string, any]()
	m.Put("a", jrt.Arrays_asList[any](1.5, "x\"y", true))
	m.Put("b", jrt.Collections_singletonMap[string, jrt.Double]("c", jrt.Double_valueOf(jrt.Double_NaN)))
	v := sim.Json_parse(sim.Json_write_Object(m))
	jrt.Assert_assertEquals_Object_Object(1.5, jrt.List_wild(jrt.Map_wild(v).Get("a")).Get(0))
	jrt.Assert_assertEquals_Object_Object("x\"y", jrt.List_wild(jrt.Map_wild(v).Get("a")).Get(1))
	jrt.Assert_assertEquals_Object_Object(nil, sim.Json_obj(v, "b").Get("c"))
}

func (u *UtilTest) CsvQuotesAndNumbers() {
	jrt.Assert_assertEquals_Object_Object(jrt.Arrays_asList("a", "b,c", "d\"e"), sim.Csv_parseLine("a,\"b,c\",\"d\"\"e\""))
	jrt.Assert_assertEquals_Object_Object("0.1", sim.Csv_fmt(0.1))
	jrt.Assert_assertEquals_Object_Object("3", sim.Csv_fmt(3.0))
	jrt.Assert_assertEquals_Object_Object("12.3457", sim.Csv_fmt(12.345678))
	jrt.Assert_assertEquals_Object_Object("", sim.Csv_fmt(jrt.Double_NaN))
}

func runUtilTest(t *testing.T, name string, test func(*UtilTest)) {
	t.Helper()
	jrt.RunTest(t, "UtilTest."+name, func(r *jrt.TestRun) {
		c := NewUtilTest()
		r.Test(func() { test(c) })
	})
}

func TestUtilTest_csvQuotesAndNumbers(t *testing.T) {
	runUtilTest(t, "csvQuotesAndNumbers", (*UtilTest).CsvQuotesAndNumbers)
}

func TestUtilTest_statsBasics(t *testing.T) { runUtilTest(t, "statsBasics", (*UtilTest).StatsBasics) }

func TestUtilTest_jsonRoundTrip(t *testing.T) {
	runUtilTest(t, "jsonRoundTrip", (*UtilTest).JsonRoundTrip)
}

func TestUtilTest_tableInterpolatesAndClamps(t *testing.T) {
	runUtilTest(t, "tableInterpolatesAndClamps", (*UtilTest).TableInterpolatesAndClamps)
}
