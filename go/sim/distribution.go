package sim

import (
	"math"

	"biobuzz/jrt"
)

type Distribution struct {
	Name_    string
	Kind_    *Distribution_Kind
	Mean_    float64
	Std_     float64
	Min_     float64
	Max_     float64
	Mode_    float64
	Samples_ []float64
	Unit_    string
}

func NewDistribution(name string, kind *Distribution_Kind, mean, std, min_, max_, mode float64, samples []float64, unit string) *Distribution {
	return &Distribution{Name_: name, Kind_: kind, Mean_: mean, Std_: std, Min_: min_, Max_: max_, Mode_: mode, Samples_: samples, Unit_: unit}
}

func (d *Distribution) Name() string { return d.Name_ }

func (d *Distribution) Kind() *Distribution_Kind { return d.Kind_ }

func (d *Distribution) Mean() float64 { return d.Mean_ }

func (d *Distribution) Std() float64 { return d.Std_ }

func (d *Distribution) Min() float64 { return d.Min_ }

func (d *Distribution) Max() float64 { return d.Max_ }

func (d *Distribution) Mode() float64 { return d.Mode_ }

func (d *Distribution) Samples() []float64 { return d.Samples_ }

func (d *Distribution) Unit() string { return d.Unit_ }

func (d *Distribution) Equals(other any) bool {
	if d == other {
		return true
	}
	o, ok := other.(*Distribution)
	if !ok {
		return false
	}
	return jrt.Objects_equals(d.Name_, o.Name_) && jrt.Objects_equals(d.Kind_, o.Kind_) && jrt.Double_compare(d.Mean_, o.Mean_) == 0 && jrt.Double_compare(d.Std_, o.Std_) == 0 && jrt.Double_compare(d.Min_, o.Min_) == 0 && jrt.Double_compare(d.Max_, o.Max_) == 0 && jrt.Double_compare(d.Mode_, o.Mode_) == 0 && jrt.Objects_equals(d.Samples_, o.Samples_) && jrt.Objects_equals(d.Unit_, o.Unit_)
}

func (d *Distribution) HashCode() int32 {
	return jrt.Objects_hash(d.Name_, d.Kind_, d.Mean_, d.Std_, d.Min_, d.Max_, d.Mode_, d.Samples_, d.Unit_)
}

func (d *Distribution) ToString() string {
	return "Distribution[name=" + jrt.Str(d.Name_) + ", kind=" + jrt.Str_Object(d.Kind_) + ", mean=" + jrt.Str_double(d.Mean_) + ", std=" + jrt.Str_double(d.Std_) + ", min=" + jrt.Str_double(d.Min_) + ", max=" + jrt.Str_double(d.Max_) + ", mode=" + jrt.Str_double(d.Mode_) + ", samples=" + jrt.Str_Object(d.Samples_) + ", unit=" + jrt.Str(d.Unit_) + "]"
}

type Distribution_Kind struct {
	jrt.Enum
}

var (
	Distribution_Kind_NONE       = &Distribution_Kind{jrt.NewEnum("NONE", 0)}
	Distribution_Kind_CONSTANT   = &Distribution_Kind{jrt.NewEnum("CONSTANT", 1)}
	Distribution_Kind_NORMAL     = &Distribution_Kind{jrt.NewEnum("NORMAL", 2)}
	Distribution_Kind_UNIFORM    = &Distribution_Kind{jrt.NewEnum("UNIFORM", 3)}
	Distribution_Kind_TRIANGULAR = &Distribution_Kind{jrt.NewEnum("TRIANGULAR", 4)}
	Distribution_Kind_LOGNORMAL  = &Distribution_Kind{jrt.NewEnum("LOGNORMAL", 5)}
	Distribution_Kind_EMPIRICAL  = &Distribution_Kind{jrt.NewEnum("EMPIRICAL", 6)}
)

func Distribution_Kind_values() []*Distribution_Kind {
	return []*Distribution_Kind{Distribution_Kind_NONE, Distribution_Kind_CONSTANT, Distribution_Kind_NORMAL, Distribution_Kind_UNIFORM, Distribution_Kind_TRIANGULAR, Distribution_Kind_LOGNORMAL, Distribution_Kind_EMPIRICAL}
}

func Distribution_Kind_valueOf(name string) *Distribution_Kind {
	for _, e := range Distribution_Kind_values() {
		if e.Name() == name {
			return e
		}
	}
	panic(jrt.NewIllegalArgumentException("No enum constant org.athletech.sim.undeterminables.Distribution.Kind." + name))
}

func Distribution_Kind_parse(s string) *Distribution_Kind {
	if s == jrt.NullString || jrt.String_isEmpty(jrt.String_trim(s)) {
		return Distribution_Kind_NONE
	}
	return Distribution_Kind_valueOf(jrt.String_toUpperCase_Locale(jrt.String_trim(s), jrt.Locale_ROOT))
}

func Distribution_none(name, unit string) *Distribution {
	return NewDistribution(name, Distribution_Kind_NONE, 0, 0, jrt.Double_NaN, jrt.Double_NaN, jrt.Double_NaN, make([]float64, 0), unit)
}

func Distribution_normal(name string, mean, std float64, unit string) *Distribution {
	return NewDistribution(name, Distribution_Kind_NORMAL, mean, std, jrt.Double_NaN, jrt.Double_NaN, jrt.Double_NaN, make([]float64, 0), unit)
}

func (d *Distribution) IsKnown() bool {
	return d.Kind_ != Distribution_Kind_NONE
}

func Distribution_or(v, fallback float64) float64 {
	return either(v != v, fallback, v)
}

func (d *Distribution) Sample(rng *Rng) float64 {
	m, s := Distribution_or(d.Mean_, 0), Distribution_or(d.Std_, 0)
	var v float64
	switch d.Kind_ {
	case Distribution_Kind_CONSTANT:
		v = m
	case Distribution_Kind_NORMAL:
		v = rng.Gaussian_double_double(m, s)
	case Distribution_Kind_UNIFORM:
		v = rng.Uniform_double_double(Distribution_or(d.Min_, m-s*jrt.Math_sqrt(3)), Distribution_or(d.Max_, m+s*jrt.Math_sqrt(3)))
	case Distribution_Kind_TRIANGULAR:
		v = Distribution_triangular(rng, Distribution_or(d.Min_, m-s*jrt.Math_sqrt(6)), Distribution_or(d.Max_, m+s*jrt.Math_sqrt(6)), Distribution_or(d.Mode_, m))
	case Distribution_Kind_LOGNORMAL:
		variance, mm := s*s, fmax(1e-12, m)
		sigma2 := jrt.Math_log(1 + variance/(mm*mm))
		mu := jrt.Math_log(mm) - sigma2/2
		v = jrt.Math_exp(mu + math.Sqrt(sigma2)*rng.Gaussian())
	case Distribution_Kind_EMPIRICAL:
		if len(d.Samples_) == 0 {
			v = m
		} else {
			v = d.Samples_[rng.NextInt(int32(len(d.Samples_)))]
		}
	default:
		v = 0
	}
	if d.Kind_ != Distribution_Kind_UNIFORM && d.Kind_ != Distribution_Kind_TRIANGULAR {
		if !(d.Min_ != d.Min_) {
			v = fmax(d.Min_, v)
		}
		if !(d.Max_ != d.Max_) {
			v = fmin(d.Max_, v)
		}
	}
	return v
}

func Distribution_triangular(rng *Rng, a, b, c float64) float64 {
	if !(b > a) {
		return a
	}
	c = fmax(a, fmin(b, c))
	u := rng.Uniform()
	f := (c - a) / (b - a)
	if u < f {
		return a + math.Sqrt(u*(b-a)*(c-a))
	}
	return b - math.Sqrt((1-u)*(b-a)*(b-c))
}

func Distribution_f(v float64) string {
	return Csv_fmt(either(math.Abs(v) < 1e-12, 0, v))
}

func (d *Distribution) Describe() string {
	switch d.Kind_ {
	case Distribution_Kind_NONE:
		return "not set (treated as zero error)"
	case Distribution_Kind_CONSTANT:
		return "constant " + jrt.Str(Distribution_f(d.Mean_)) + " " + jrt.Str(d.Unit_)
	case Distribution_Kind_EMPIRICAL:
		return "empirical (" + jrt.Str_int(int32(len(d.Samples_))) + " samples) " + jrt.Str(d.Unit_)
	default:
		return jrt.String_toLowerCase(d.Kind_.Name(), jrt.Locale_ROOT) + "(mean " + jrt.Str(Distribution_f(d.Mean_)) + ", std " + jrt.Str(Distribution_f(d.Std_)) + " " + jrt.Str(d.Unit_) + ")"
	}
}
