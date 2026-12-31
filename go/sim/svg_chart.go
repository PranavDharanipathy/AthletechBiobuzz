package sim

import (
	"math"

	"biobuzz/jrt"
)

type SvgChart struct {
	Title, XLabel, YLabel string
	Series                *jrt.List[*SvgChart_Series]
	ZeroBased_            bool
	YMinFixed, YMaxFixed  jrt.Double
}

func NewSvgChart(title, xLabel, yLabel string) *SvgChart {
	return &SvgChart{Series: jrt.NewArrayList[*SvgChart_Series](), Title: title, XLabel: xLabel, YLabel: yLabel}
}

var SvgChart_PALETTE = []string{"#4e79a7", "#f28e2b", "#e15759", "#59a14f", "#b07aa1", "#edc948", "#76b7b2", "#ff9da7", "#9c755f", "#79706e"}

type SvgChart_Series struct {
	Name_ string
	X_    []float64
	Y_    []float64
	Band_ []float64
}

func NewSvgChart_Series_String_doubleArray_doubleArray_doubleArray(name string, x, y, band []float64) *SvgChart_Series {
	return &SvgChart_Series{Name_: name, X_: x, Y_: y, Band_: band}
}

func NewSvgChart_Series_String_doubleArray_doubleArray(name string, x, y []float64) *SvgChart_Series {
	return NewSvgChart_Series_String_doubleArray_doubleArray_doubleArray(name, x, y, nil)
}

func (s *SvgChart_Series) Name() string { return s.Name_ }

func (s *SvgChart_Series) X() []float64 { return s.X_ }

func (s *SvgChart_Series) Y() []float64 { return s.Y_ }

func (s *SvgChart_Series) Band() []float64 { return s.Band_ }

func (s *SvgChart_Series) Equals(other any) bool {
	if s == other {
		return true
	}
	o, ok := other.(*SvgChart_Series)
	if !ok {
		return false
	}
	return jrt.Objects_equals(s.Name_, o.Name_) && jrt.Objects_equals(s.X_, o.X_) && jrt.Objects_equals(s.Y_, o.Y_) && jrt.Objects_equals(s.Band_, o.Band_)
}

func (s *SvgChart_Series) HashCode() int32 {
	return jrt.Objects_hash(s.Name_, s.X_, s.Y_, s.Band_)
}

func (s *SvgChart_Series) ToString() string {
	return "Series[name=" + jrt.Str(s.Name_) + ", x=" + jrt.Str_Object(s.X_) + ", y=" + jrt.Str_Object(s.Y_) + ", band=" + jrt.Str_Object(s.Band_) + "]"
}

func (sc *SvgChart) Add(s *SvgChart_Series) *SvgChart {
	if s != nil && len(s.X()) > 0 {
		sc.Series.Add(s)
	}
	return sc
}

func (sc *SvgChart) ZeroBased() *SvgChart {
	sc.ZeroBased_ = true
	return sc
}

func (sc *SvgChart) YRange(min_, max_ float64) *SvgChart {
	sc.YMinFixed = jrt.Double_valueOf(min_)
	sc.YMaxFixed = jrt.Double_valueOf(max_)
	return sc
}

func (sc *SvgChart) IsEmpty() bool {
	return sc.Series.IsEmpty()
}

func (sc *SvgChart) Svg() string {
	legend := sc.Series.Size() > 1 || !sc.Series.IsEmpty() && !jrt.String_isEmpty(sc.Series.Get(0).Name())
	var legendRows int32
	if legend {
		legendRows = (sc.Series.Size() + 2) / 3
	}
	w, h, L, R, T, B := int32(640), 300+legendRows*15, int32(62), int32(14), 30+legendRows*15, int32(44)
	pw, ph := w-L-R, h-T-B
	xmin := jrt.Double_POSITIVE_INFINITY
	xmax, ymin, ymax := jrt.Double_NEGATIVE_INFINITY, jrt.Double_POSITIVE_INFINITY, jrt.Double_NEGATIVE_INFINITY
	for i2 := range sc.Series.Size() {
		s := sc.Series.Get(i2)
		for i := 0; i < len(s.X()); i++ {
			if !jrt.Double_isFinite(s.X()[i]) || !jrt.Double_isFinite(s.Y()[i]) {
				continue
			}
			b := 0.0
			if s.Band() != nil && jrt.Double_isFinite(s.Band()[i]) {
				b = s.Band()[i]
			}
			xmin = fmin(xmin, s.X()[i])
			xmax = fmax(xmax, s.X()[i])
			ymin = fmin(ymin, s.Y()[i]-b)
			ymax = fmax(ymax, s.Y()[i]+b)
		}
	}
	sb := jrt.NewStringBuilder()
	sb.Append_String("<svg class=\"chart\" viewBox=\"0 0 ").Append_int(w).Append_char(' ').Append_int(h).Append_String("\" role=\"img\" aria-label=\"").Append_String(SvgChart_esc(sc.Title)).Append_String("\">")
	sb.Append_String("<text x=\"").Append_int(L).Append_String("\" y=\"18\" class=\"ct\">").Append_String(SvgChart_esc(sc.Title)).Append_String("</text>")
	if !jrt.Double_isFinite(xmin) {
		sb.Append_String("<text x=\"").Append_int(w / 2).Append_String("\" y=\"").Append_int(h / 2).Append_String("\" class=\"cm\" text-anchor=\"middle\">no data</text></svg>")
		return sb.ToString()
	}
	if sc.ZeroBased_ {
		ymin = fmin(0, ymin)
	}
	if sc.YMinFixed.Ok {
		ymin = sc.YMinFixed.Unbox()
	}
	if sc.YMaxFixed.Ok {
		ymax = sc.YMaxFixed.Unbox()
	}
	if ymax-ymin <= 1e-4*fmax(math.Abs(ymax), math.Abs(ymin)) {
		d := 1.0
		if math.Abs(ymax) > 1e-12 {
			d = math.Abs(ymax) * 0.1
		}
		ymax += d
		ymin -= d
	}
	if xmax == xmin {
		xmax += 1
		xmin -= 1
	}
	if !sc.YMinFixed.Ok && !(sc.ZeroBased_ && ymin == 0) {
		ymin -= (ymax - ymin) * 0.05
	}
	if !sc.YMaxFixed.Ok {
		ymax += (ymax - ymin) * 0.05
	}
	x0, x1, y0, y1 := xmin, xmax, ymin, ymax
	X := func(v float64) float64 { return float64(L) + (v-x0)/(x1-x0)*float64(pw) }
	Y := func(v float64) float64 { return float64(T) + (1-(v-y0)/(y1-y0))*float64(ph) }

	for t_ := range SvgChart_ticks(y0, y1, 5).All() {
		t := t_.Unbox()
		yy := Y(t)
		sb.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "<line x1=\"%d\" x2=\"%d\" y1=\"%.1f\" y2=\"%.1f\" class=\"cg\"/>", L, L+pw, yy, yy))
		sb.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "<text x=\"%d\" y=\"%.1f\" class=\"cl\" text-anchor=\"end\">%s</text>", L-6, yy+4, Csv_fmt(SvgChart_round(t))))
	}
	for t_2 := range SvgChart_ticks(x0, x1, 7).All() {
		t := t_2.Unbox()
		xx := X(t)
		sb.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "<line x1=\"%.1f\" x2=\"%.1f\" y1=\"%d\" y2=\"%d\" class=\"cg\"/>", xx, xx, T, T+ph))
		sb.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "<text x=\"%.1f\" y=\"%d\" class=\"cl\" text-anchor=\"middle\">%s</text>", xx, T+ph+16, Csv_fmt(SvgChart_round(t))))
	}
	sb.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "<line x1=\"%d\" x2=\"%d\" y1=\"%d\" y2=\"%d\" class=\"ca\"/>", L, L+pw, T+ph, T+ph))
	sb.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "<line x1=\"%d\" x2=\"%d\" y1=\"%d\" y2=\"%d\" class=\"ca\"/>", L, L, T, T+ph))
	sb.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "<text x=\"%d\" y=\"%d\" class=\"cl\" text-anchor=\"middle\">%s</text>", L+pw/2, h-6, SvgChart_esc(sc.XLabel)))
	sb.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "<text transform=\"translate(14 %d) rotate(-90)\" class=\"cl\" text-anchor=\"middle\">%s</text>", T+ph/2, SvgChart_esc(sc.YLabel)))

	for si := int32(0); si < sc.Series.Size(); si++ {
		s := sc.Series.Get(si)
		col := SvgChart_PALETTE[si%int32(len(SvgChart_PALETTE))]
		if s.Band() != nil {
			up, down := jrt.NewStringBuilder(), jrt.NewStringBuilder()
			for i := 0; i < len(s.X()); i++ {
				b := 0.0
				if jrt.Double_isFinite(s.Band()[i]) {
					b = s.Band()[i]
				}
				v2 := X(s.X()[i])
				up.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "%.1f,%.1f ", v2, Y(s.Y()[i]+b)))
			}
			for i := len(s.X()) - 1; i >= 0; i-- {
				b := 0.0
				if jrt.Double_isFinite(s.Band()[i]) {
					b = s.Band()[i]
				}
				v2 := X(s.X()[i])
				down.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "%.1f,%.1f ", v2, Y(s.Y()[i]-b)))
			}
			sb.Append_String("<polygon points=\"").Append_CharSequence(up.ToString()).Append_CharSequence(down.ToString()).Append_String("\" fill=\"").Append_String(col).Append_String("\" opacity=\"0.18\"/>")
		}
		pts := jrt.NewStringBuilder()
		for i := 0; i < len(s.X()); i++ {
			if !jrt.Double_isFinite(s.Y()[i]) {
				continue
			}
			v2 := X(s.X()[i])
			pts.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "%.1f,%.1f ", v2, Y(s.Y()[i])))
		}
		sb.Append_String("<polyline points=\"").Append_CharSequence(pts.ToString()).Append_String("\" fill=\"none\" stroke=\"").Append_String(col).Append_String("\" stroke-width=\"2\"/>")
		if len(s.X()) <= 30 {
			for i := 0; i < len(s.X()); i++ {
				if !jrt.Double_isFinite(s.Y()[i]) {
					continue
				}
				v2 := X(s.X()[i])
				sb.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "<circle cx=\"%.1f\" cy=\"%.1f\" r=\"2.6\" fill=\"%s\"><title>%s: %s, %s</title></circle>", v2, Y(s.Y()[i]), col, SvgChart_esc(s.Name()), Csv_fmt(s.X()[i]), Csv_fmt(s.Y()[i])))
			}
		}
	}
	if legend {
		lx := L
		ly := int32(34)
		for si := int32(0); si < sc.Series.Size(); si++ {
			col := SvgChart_PALETTE[si%int32(len(SvgChart_PALETTE))]
			col0, row := si%3, si/3
			xx, yy := lx+col0*180, ly+row*15
			sb.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "<rect x=\"%d\" y=\"%d\" width=\"10\" height=\"3\" fill=\"%s\"/>", xx, yy-4, col))
			sb.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "<text x=\"%d\" y=\"%d\" class=\"cl\">%s</text>", xx+14, yy, SvgChart_esc(sc.Series.Get(si).Name())))
		}
	}
	sb.Append_String("</svg>")
	return sb.ToString()
}

func SvgChart_round(v float64) float64 {
	return either(math.Abs(v) < 1e-12, 0, v)
}

func SvgChart_ticks(lo, hi float64, count int32) *jrt.List[jrt.Double] {
	out := jrt.NewArrayList[jrt.Double]()
	span := hi - lo
	if !(span > 0) {
		out.Add(jrt.Double_valueOf(lo))
		return out
	}
	raw := span / float64(count)
	mag := jrt.Math_pow(10, math.Floor(jrt.Math_log10(raw)))
	f := raw / mag
	var v2 int32
	if f < 1.5 {
		v2 = 1
	} else if f < 3 {
		v2 = 2
	} else {
		v2 = either[int32](f < 7, 5, 10)
	}
	step := float64(v2) * mag
	for v := math.Ceil(lo/step) * step; v <= hi+step*1e-9; v += step {
		out.Add(jrt.Double_valueOf(v))
	}
	return out
}

func SvgChart_esc(s string) string {
	if s == jrt.NullString {
		return ""
	}
	return jrt.String_replace_CharSequence_CharSequence(jrt.String_replace_CharSequence_CharSequence(jrt.String_replace_CharSequence_CharSequence(jrt.String_replace_CharSequence_CharSequence(s, "&", "&amp;"), "<", "&lt;"), ">", "&gt;"), "\"", "&quot;")
}
