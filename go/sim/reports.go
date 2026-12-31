package sim

import (
	"math"

	"biobuzz/jrt"
)

func Reports_provenance(r *HtmlReport, rp *RobotParams, ctx *SimContext) {
	if !rp.PlaceholderInputs().IsEmpty() {
		r.Note("bad", "These results use PLACEHOLDER inputs (example numbers, not your robot): "+jrt.String_join_CharSequence_Iterable(", ", rp.PlaceholderInputs())+". Saved results are marked 'placeholder' until you set real values and rerun.")
	}
	if !rp.Assumptions().IsEmpty() {
		r.Note("warn", "Assumptions:\n"+jrt.String_join_CharSequence_Iterable("\n", rp.Assumptions()))
	}
	var v string
	if ctx.Save {
		v = "   |   results saved to " + jrt.Str_Object(ctx.Db.Path())
	} else {
		v = "   |   not saved (add --save)"
	}
	r.Note("info", "Command: "+jrt.Str(ctx.Command)+"   |   seed "+jrt.Str_long(ctx.Seed)+", "+jrt.Str_int(ctx.Trials)+" Monte Carlo trials"+v)
}

func Reports_series_String_List(name string, pts *jrt.List[[]float64]) *SvgChart_Series {
	return Reports_series_String_List_boolean(name, pts, false)
}

func Reports_series_String_List_boolean(name string, pts *jrt.List[[]float64], band bool) *SvgChart_Series {
	x := make([]float64, pts.Size())
	y := make([]float64, pts.Size())
	s := make([]float64, pts.Size())
	for i := int32(0); i < pts.Size(); i++ {
		x[i] = pts.Get(i)[0]
		y[i] = pts.Get(i)[1]
		if len(pts.Get(i)) > 2 {
			s[i] = pts.Get(i)[2]
		} else {
			s[i] = jrt.Double_NaN
		}
	}
	return NewSvgChart_Series_String_doubleArray_doubleArray_doubleArray(name, x, y, either[[]float64](band, s, nil))
}

func Reports_row(cells ...any) *jrt.List[string] {
	out := jrt.NewArrayList[string]()
	for _, c := range cells {
		var v string
		if jrt.Is[float64](c) {
			v = Csv_fmt(Reports_round(jrt.CastBox[float64](c).Unbox()))
		} else {
			v = jrt.String_valueOf_Object(c)
		}
		out.Add(v)
	}
	return out
}

func Reports_round(v float64) float64 {
	if !jrt.Double_isFinite(v) || v == 0 {
		return v
	}
	mag := jrt.Math_pow(10, 3-math.Floor(jrt.Math_log10(math.Abs(v))))
	return float64(jrt.Math_round(v*mag)) / mag
}
