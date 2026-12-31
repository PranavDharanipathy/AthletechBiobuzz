package shotvideo

import (
	"encoding/binary"
	"math"
	"math/cmplx"
	"runtime"
	"slices"
	"sync"
)

var workers = min(8, runtime.NumCPU())

// f(i) for i in [0, n) on a few goroutines
func parallel(n int, f func(lo, hi int)) {
	var wg sync.WaitGroup
	chunk := (n + workers - 1) / workers
	for lo := 0; lo < n; lo += chunk {
		wg.Add(1)
		go func(lo, hi int) {
			defer wg.Done()
			f(lo, hi)
		}(lo, min(n, lo+chunk))
	}
	wg.Wait()
}

type fftPlan struct {
	n   int
	rev []int
	w   []complex128
}

func newFFT(n int) *fftPlan {
	p := &fftPlan{n: n, rev: make([]int, n), w: make([]complex128, n/2)}
	for i := 1; i < n; i++ {
		p.rev[i] = p.rev[i>>1] >> 1
		if i&1 != 0 {
			p.rev[i] |= n >> 1
		}
	}
	for k := range p.w {
		s, c := math.Sincos(-2 * math.Pi * float64(k) / float64(n))
		p.w[k] = complex(c, s)
	}
	return p
}

// |spectrum| of real samples x[i]*win[i] at the bins in band: a complex transform of half the length (p.n), odd samples as the imaginary part
func (p *fftPlan) magnitudes(x, win []float64, band []int, buf, turn []complex128, out []float64) {
	for j := range buf {
		buf[j] = complex(x[2*j]*win[2*j], x[2*j+1]*win[2*j+1])
	}
	p.run(buf)
	for j, k := range band {
		a, b := buf[k&(p.n-1)], cmplx.Conj(buf[(p.n-k)&(p.n-1)])
		d := (a - b) * turn[k]
		out[j] = cmplx.Abs(complex(real(a+b)+imag(d), imag(a+b)-real(d)) * 0.5)
	}
}

// in place, n a power of two
func (p *fftPlan) run(a []complex128) {
	for i, j := range p.rev {
		if i < j {
			a[i], a[j] = a[j], a[i]
		}
	}
	for size := 2; size <= p.n; size <<= 1 {
		half, step := size/2, p.n/size
		for start := 0; start < p.n; start += size {
			for k := 0; k < half; k++ {
				u, v := a[start+k], a[start+k+half]*p.w[k*step]
				a[start+k], a[start+k+half] = u+v, u-v
			}
		}
	}
}

type onsetPeak struct{ t, z float64 }

type soundInfo struct {
	times, z []float64
	peaks    []onsetPeak
}

const (
	rate = 16000
	hop  = 160
	size = 1024
)

func (v video) audioOnsets() (*soundInfo, error) {
	if !v.audio {
		return nil, die("this video has no sound")
	}
	raw, err := v.pipe("-v", "error", "-i", v.path, "-vn", "-ac", "1", "-ar", "16000", "-f", "f32le", "-")
	if err != nil {
		return nil, err
	}
	x := make([]float64, len(raw)/4)
	for i := range x {
		x[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:])))
	}
	return onsets(x)
}

func onsets(x []float64) (*soundInfo, error) {
	frames := (len(x) - size) / hop
	if len(x) < size || frames < 10 {
		return nil, die("no sound decoded")
	}
	window := make([]float64, size)
	for i := range window {
		window[i] = 0.5 + 0.5*math.Cos(math.Pi*float64(1-size+2*i)/float64(size-1))
	}
	var band []int
	for k := 0; k <= size/2; k++ {
		if f := float64(k) * rate / size; f > 80 && f < 5000 {
			band = append(band, k)
		}
	}
	plan := newFFT(size / 2)
	turn := make([]complex128, size/2+1)
	for k := range turn {
		s, c := math.Sincos(-2 * math.Pi * float64(k) / size)
		turn[k] = complex(c, s)
	}
	spec := make([]float64, frames*len(band))
	parallel(frames, func(lo, hi int) {
		buf := make([]complex128, size/2)
		for i := lo; i < hi; i++ {
			row := spec[i*len(band) : (i+1)*len(band)]
			plan.magnitudes(x[i*hop:i*hop+size], window, band, buf, turn, row)
			for j, m := range row {
				row[j] = math.Log1p(100 * m)
			}
		}
	})
	flux := make([]float64, frames)
	diff := make([]float64, len(band))
	for i := 1; i < frames; i++ {
		for j := range diff {
			diff[j] = max(0, spec[i*len(band)+j]-spec[(i-1)*len(band)+j])
		}
		flux[i] = pairwiseSum(diff)
	}
	times := make([]float64, frames)
	for i := range times {
		times[i] = float64(i*hop)/rate + size/2.0/rate
	}
	// judge each onset against its own surroundings (crowd, music and motors change loudness over a match)
	const k = 150 // 1.5 s
	pad := make([]float64, frames+2*k)
	for i := range pad {
		pad[i] = flux[max(0, min(frames-1, i-k))]
	}
	med, mad := make([]float64, frames), make([]float64, frames)
	parallel((frames+3)/4, func(lo, hi int) {
		s := make([]float64, 2*k+1)
		for c := lo; c < hi; c++ {
			i := c * 4
			copy(s, pad[i:i+2*k+1])
			slices.Sort(s)
			m := s[k]
			for j := range s {
				s[j] = math.Abs(s[j] - m)
			}
			slices.Sort(s)
			for j := i; j < min(frames, i+4); j++ {
				med[j], mad[j] = m, s[k]+1e-9
			}
		}
	})
	z := make([]float64, frames)
	for i := range z {
		z[i] = (flux[i] - med[i]) / (1.4826 * mad[i])
	}
	info := &soundInfo{times: times, z: z}
	const gap = 8 // 0.08 s
	for i := 1; i < frames-1; i++ {
		if z[i] > 6 && z[i] >= z[i-1] && z[i] >= z[i+1] && z[i] == slices.Max(z[max(0, i-gap):min(frames, i+gap+1)]) {
			info.peaks = append(info.peaks, onsetPeak{onset(x, times[i]), z[i]})
		}
	}
	return info, nil
}

// where the sound actually starts: the 1 ms loudness first passes half its peak within 60 ms of the spectral guess
func onset(x []float64, near float64) float64 {
	a, b := max(0, int((near-0.06)*rate)), min(len(x), int((near+0.06)*rate))
	if b-a < 32 {
		return near
	}
	const k = rate / 1000
	n := b - a
	env := make([]float64, n)
	for i := range env {
		at := i + (k-1)/2 // np.convolve 'same'
		s := 0.0
		for j := max(0, at-k+1); j <= min(n-1, at); j++ {
			s += math.Abs(x[a+j]) * (1.0 / k)
		}
		env[i] = s
	}
	base := median(env[:n/4])
	top := slices.Max(env)
	if top <= 2*base {
		return near
	}
	first := 0
	for i, e := range env {
		if e > base+0.5*(top-base) {
			first = i
			break
		}
	}
	return float64(a+first) / rate
}
