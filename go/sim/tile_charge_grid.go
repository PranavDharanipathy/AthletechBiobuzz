package sim

import (
	"math"

	"biobuzz/jrt"
)

type TileChargeGrid struct {
	N          int32
	Half, Cell float64
	Q          []float64
}

func NewTileChargeGrid(fieldSizeM float64, cells int32) *TileChargeGrid {
	return &TileChargeGrid{N: cells, Half: fieldSizeM / 2, Cell: fieldSizeM / float64(cells), Q: make([]float64, cells*cells)}
}

func (tcg *TileChargeGrid) Copy() *TileChargeGrid {
	g := NewTileChargeGrid(2*tcg.Half, tcg.N)
	jrt.System_arraycopy(tcg.Q, 0, g.Q, 0, int32(len(tcg.Q)))
	return g
}

func (tcg *TileChargeGrid) Index(x, y float64) int32 {
	i, j := jrt.D2I(math.Floor((x+tcg.Half)/tcg.Cell)), jrt.D2I(math.Floor((y+tcg.Half)/tcg.Cell))
	i = max(0, min(tcg.N-1, i))
	j = max(0, min(tcg.N-1, j))
	return j*tcg.N + i
}

func (tcg *TileChargeGrid) Deposit(x, y, dq float64) {
	tcg.Q[tcg.Index(x, y)] += dq
}

func (tcg *TileChargeGrid) CellSize() float64 { return tcg.Cell }

func (tcg *TileChargeGrid) Diffuse(d, seconds float64, maxSteps int32) {
	if !(d > 0) || !(seconds > 0) {
		return
	}
	lambdaTotal := d * seconds / (tcg.Cell * tcg.Cell)
	steps := jrt.D2I(math.Ceil(lambdaTotal / 0.2))
	if steps > maxSteps {
		mean := tcg.Total() / float64(len(tcg.Q))
		jrt.Arrays_fill_doubleArray_double(tcg.Q, mean)
		return
	}
	lam := lambdaTotal / float64(steps)
	next := make([]float64, len(tcg.Q))
	for range steps {
		for j := range tcg.N {
			for i := range tcg.N {
				k := j*tcg.N + i
				flow := 0.0
				if i > 0 {
					flow += tcg.Q[k-1] - tcg.Q[k]
				}
				if i < tcg.N-1 {
					flow += tcg.Q[k+1] - tcg.Q[k]
				}
				if j > 0 {
					flow += tcg.Q[k-tcg.N] - tcg.Q[k]
				}
				if j < tcg.N-1 {
					flow += tcg.Q[k+tcg.N] - tcg.Q[k]
				}
				next[k] = tcg.Q[k] + lam*flow
			}
		}
		jrt.System_arraycopy(next, 0, tcg.Q, 0, int32(len(tcg.Q)))
	}
}

func (tcg *TileChargeGrid) MaxAbsCell() float64 {
	m := 0.0
	for _, v := range tcg.Q {
		m = fmax(m, math.Abs(v))
	}
	return m
}

func (tcg *TileChargeGrid) Decay(factor float64) {
	for k := range tcg.Q {
		tcg.Q[k] *= factor
	}
}

func (tcg *TileChargeGrid) UnderFootprint(x, y, h, length, width float64) float64 {
	c, s := jrt.Math_cos(h), jrt.Math_sin(h)
	ex := 0.5*length*math.Abs(c) + 0.5*width*math.Abs(s)
	ey := 0.5*length*math.Abs(s) + 0.5*width*math.Abs(c)
	i0 := max(0, jrt.D2I(math.Floor((x-ex+tcg.Half)/tcg.Cell)))
	i1 := min(tcg.N-1, jrt.D2I(math.Floor((x+ex+tcg.Half)/tcg.Cell)))
	j0 := max(0, jrt.D2I(math.Floor((y-ey+tcg.Half)/tcg.Cell)))
	j1 := min(tcg.N-1, jrt.D2I(math.Floor((y+ey+tcg.Half)/tcg.Cell)))
	sum := 0.0
	for j := j0; j <= j1; j++ {
		cy := -tcg.Half + (float64(j)+0.5)*tcg.Cell - y
		for i := i0; i <= i1; i++ {
			cx := -tcg.Half + (float64(i)+0.5)*tcg.Cell - x
			along, across := c*cx+s*cy, -s*cx+c*cy
			if math.Abs(along) <= 0.5*length && math.Abs(across) <= 0.5*width {
				sum += tcg.Q[j*tcg.N+i]
			}
		}
	}
	return sum
}

func (tcg *TileChargeGrid) Total() float64 {
	t := 0.0
	for _, v := range tcg.Q {
		t += v
	}
	return t
}

func (tcg *TileChargeGrid) AbsTotal() float64 {
	t := 0.0
	for _, v := range tcg.Q {
		t += math.Abs(v)
	}
	return t
}
