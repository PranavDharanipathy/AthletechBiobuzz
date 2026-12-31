package sim

import "biobuzz/jrt"

type Table1D struct {
	Xs []float64
	Ys []float64
}

func NewTable1D(xs, ys []float64) *Table1D {
	td := &Table1D{}
	if len(xs) != len(ys) || len(xs) == 0 {
		panic(jrt.NewIllegalArgumentException("need matching, non-empty x/y"))
	}
	order := make([]jrt.Integer, len(xs))
	for i := range order {
		order[i] = jrt.Integer_valueOf(int32(i))
	}
	jrt.Arrays_sort_TArray_Comparator(order, func(a, b jrt.Integer) int32 { return jrt.Double_compare(xs[a.Unbox()], xs[b.Unbox()]) })
	td.Xs = make([]float64, len(xs))
	td.Ys = make([]float64, len(xs))
	for i := range order {
		td.Xs[i] = xs[order[i].Unbox()]
		td.Ys[i] = ys[order[i].Unbox()]
	}
	return td
}

func (td *Table1D) At(x float64) float64 {
	if x <= td.Xs[0] {
		return td.Ys[0]
	}
	n := int32(len(td.Xs))
	if x >= td.Xs[n-1] {
		return td.Ys[n-1]
	}
	i := jrt.Arrays_binarySearch(td.Xs, x)
	if i >= 0 {
		return td.Ys[i]
	}
	hi := -i - 1
	lo := hi - 1
	t := (x - td.Xs[lo]) / (td.Xs[hi] - td.Xs[lo])
	return td.Ys[lo] + t*(td.Ys[hi]-td.Ys[lo])
}

func (td *Table1D) MinX() float64 { return td.Xs[0] }

func (td *Table1D) MaxX() float64 { return td.Xs[len(td.Xs)-1] }

func (td *Table1D) Size() int32 { return int32(len(td.Xs)) }
