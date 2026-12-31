package sim

import "biobuzz/jrt"

type Recorder struct {
	Columns *jrt.List[string]
	Rows    *jrt.List[[]float64]
	Period  float64
	NextT   float64
}

func NewRecorder(periodS float64, columns ...string) *Recorder {
	return &Recorder{Rows: jrt.NewArrayList[[]float64](), NextT: jrt.Double_NEGATIVE_INFINITY, Columns: jrt.Arrays_asList(columns...), Period: periodS}
}

func (recorder *Recorder) Sample(values ...float64) {
	if int32(len(values)) != recorder.Columns.Size() {
		panic(jrt.NewIllegalArgumentException("expected " + jrt.Str_int(recorder.Columns.Size()) + " values"))
	}
	if values[0] < recorder.NextT {
		return
	}
	recorder.Rows.Add(jrt.Array_clone(values))
	recorder.NextT = values[0] + recorder.Period
}

func (recorder *Recorder) Column(name string) []float64 {
	i := jrt.List_indexOf(recorder.Columns, name)
	if i < 0 {
		panic(jrt.NewIllegalArgumentException("no column " + jrt.Str(name)))
	}
	return jrt.Stream_mapToDouble(jrt.List_stream(recorder.Rows), func(r []float64) float64 { return r[i] }).ToArray()
}

func (recorder *Recorder) Size() int32 {
	return recorder.Rows.Size()
}

func (recorder *Recorder) Write(file *jrt.Path) {
	out := jrt.NewArrayList[[]any]()
	for r := range recorder.Rows.All() {
		out.Add(jrt.Stream_toArray_(jrt.Arrays_stream_doubleArray(r).Boxed()))
	}
	Csv_write(file, recorder.Columns, out)
}
