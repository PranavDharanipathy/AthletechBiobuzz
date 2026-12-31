package evolve

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

type Param struct {
	Name, Kind string
	Lo, Hi     float64
	Steps      int
	Log        bool
	//not a range: these values only
	List []string
	Now  string
}

type Space struct {
	Params []Param
	//what else has to be set for these values to reach the code (javaconst.go)
	Expand func(Set) (Set, error)
	//set in every candidate
	Fixed Set
}

// a..b  a..b:7  a..b:log  a..b:7:log  x0.5..x2 (times the value now)  1,2,5  true,false
func ParseParam(spec, kind, now string) (Param, error) {
	name, text, ok := strings.Cut(spec, "=")
	p := Param{Name: strings.TrimSpace(name), Kind: kind, Now: now}
	bad := func(why string) (Param, error) {
		return p, fmt.Errorf("%s: %s (NAME=a..b[:steps][:log], NAME=x0.5..x2 or NAME=1,2,3)", spec, why)
	}
	if !ok || p.Name == "" || strings.TrimSpace(text) == "" {
		return bad("no values")
	}
	span, rest, _ := strings.Cut(strings.TrimSpace(text), ":")
	from, to, isRange := strings.Cut(span, "..")
	if !isRange {
		if rest != "" {
			return bad("steps and log go with a range")
		}
		seen := map[string]bool{}
		for _, v := range strings.Split(span, ",") {
			x, err := parseValue(kind, strings.TrimSpace(v))
			if err != nil {
				return bad(err.Error())
			}
			if s := formatValue(x); !seen[s] {
				seen[s] = true
				p.List = append(p.List, s)
			}
		}
		return p, nil
	}
	if kind == "boolean" || kind == "String" {
		return bad("a " + kind + " has no range")
	}
	bound := func(s string) (float64, error) {
		s = strings.TrimSpace(s)
		if r, times := strings.CutPrefix(s, "x"); times {
			k, err := strconv.ParseFloat(r, 64)
			if err != nil {
				return 0, err
			}
			n, err := strconv.ParseFloat(now, 64)
			return k * n, err
		}
		return strconv.ParseFloat(s, 64)
	}
	var err error
	if p.Lo, err = bound(from); err != nil {
		return bad("bad low end")
	}
	if p.Hi, err = bound(to); err != nil {
		return bad("bad high end")
	}
	//x0.5..x2 of a negative value
	if p.Lo > p.Hi && strings.HasPrefix(strings.TrimSpace(from), "x") {
		p.Lo, p.Hi = p.Hi, p.Lo
	}
	if !(p.Lo < p.Hi) || math.IsInf(p.Lo, 0) || math.IsInf(p.Hi, 0) {
		return bad("the low end isn't under the high end")
	}
	for rest != "" {
		var word string
		word, rest, _ = strings.Cut(rest, ":")
		if word == "log" {
			p.Log = true
			continue
		}
		if p.Steps, err = strconv.Atoi(word); err != nil || p.Steps < 2 {
			return bad("steps is a whole number from 2")
		}
	}
	if p.Log && p.Lo <= 0 {
		return bad("log needs a low end over 0")
	}
	return p, nil
}

func (p Param) whole() bool { return p.Kind == "int" || p.Kind == "long" || p.Kind == "short" }

func clamp(x, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, x)) }

// u 0..1 -> the value, rounded to a ten-thousandth of the range so it reads like a constant somebody typed
func (p Param) At(u float64) string {
	u = clamp(u, 0, 1)
	if p.List != nil {
		return p.List[int(math.Round(u*float64(len(p.List)-1)))]
	}
	if !p.whole() && (u == 0 || u == 1) {
		return formatValue([]float64{p.Lo, p.Hi}[int(u)])
	}
	x := p.Lo + u*(p.Hi-p.Lo)
	size := p.Hi - p.Lo
	if p.Log {
		x = p.Lo * math.Pow(p.Hi/p.Lo, u)
		size = x
	}
	if p.whole() {
		return strconv.FormatInt(int64(clamp(math.Round(x), math.Ceil(p.Lo), math.Floor(p.Hi))), 10)
	}
	digits := 4 - int(math.Floor(math.Log10(size)))
	if digits >= 0 {
		x, _ = strconv.ParseFloat(strconv.FormatFloat(x, 'f', digits, 64), 64)
	}
	return strconv.FormatFloat(clamp(x, p.Lo, p.Hi), 'g', -1, 64)
}

func (p Param) Where(value string) float64 {
	if p.List != nil {
		for i, v := range p.List {
			if v == value {
				return float64(i) / math.Max(1, float64(len(p.List)-1))
			}
		}
		return 0
	}
	x, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(x) {
		return 0.5
	}
	if p.Log {
		if x <= 0 {
			return 0
		}
		return clamp(math.Log(x/p.Lo)/math.Log(p.Hi/p.Lo), 0, 1)
	}
	return clamp((x-p.Lo)/(p.Hi-p.Lo), 0, 1)
}

func (p Param) holds(value string) bool {
	if p.List != nil {
		return slices.Contains(p.List, value)
	}
	x, err := strconv.ParseFloat(value, 64)
	return err == nil && x >= p.Lo && x <= p.Hi
}

// the smallest move that changes the value
func (p Param) least() float64 {
	if p.List != nil {
		return 1 / math.Max(1, float64(len(p.List)-1))
	}
	if p.whole() {
		return 1 / (p.Hi - p.Lo)
	}
	return 1.0 / 256
}

func (p Param) atEdge(value string) bool {
	if p.List != nil {
		return false
	}
	x, err := strconv.ParseFloat(value, 64)
	return err == nil && (x <= p.Lo || x >= p.Hi)
}

func (s *Space) candidate(change Set, at []float64) (Candidate, error) {
	shown := change
	//what stays as it is isn't a change
	for _, p := range s.Params {
		if v, ok := shown.Get(p.Name); ok && v == p.Now {
			shown = shown.Without(p.Name)
		}
	}
	full := append(Set(nil), s.Fixed...)
	for _, x := range shown {
		full = full.With(x.Name, x.Value)
	}
	if s.Expand != nil {
		var err error
		if full, err = s.Expand(full); err != nil {
			return Candidate{}, err
		}
	}
	return Candidate{Name: shown.String(), Set: full, Change: shown, At: at}, nil
}

func (s *Space) At(u []float64) (Candidate, error) {
	var set Set
	at := make([]float64, len(u))
	for i, p := range s.Params {
		at[i] = clamp(u[i], 0, 1)
		v := p.At(at[i])
		//rounding isn't a change
		if at[i] == p.Where(p.Now) && p.holds(p.Now) {
			v = p.Now
		}
		set = set.With(p.Name, v)
	}
	return s.candidate(set, at)
}

func (s *Space) now() []float64 {
	u := make([]float64, len(s.Params))
	for i, p := range s.Params {
		u[i] = p.Where(p.Now)
	}
	return u
}

// every combination; most is where it says no
func (s *Space) Grid(most int) ([]Candidate, error) {
	sizes := make([]int, len(s.Params))
	total := 1
	for i, p := range s.Params {
		n := p.Steps
		if p.List != nil {
			n = len(p.List)
		} else if n == 0 {
			n = 9
		}
		if p.List == nil && p.whole() {
			n = min(n, int(p.Hi)-int(math.Ceil(p.Lo))+1)
		}
		sizes[i] = n
		if total *= n; total > most {
			return nil, fmt.Errorf("the sweep has over %d combinations: fewer steps, or bb evolve search", most)
		}
	}
	var out []Candidate
	seen := map[string]bool{}
	for k := range total {
		u := make([]float64, len(sizes))
		for i, n := range sizes {
			if n > 1 {
				u[i] = float64(k%n) / float64(n-1)
			}
			k /= n
		}
		c, err := s.At(u)
		if err != nil {
			return nil, err
		}
		if !seen[c.Set.String()] {
			seen[c.Set.String()] = true
			out = append(out, c)
		}
	}
	return out, nil
}
