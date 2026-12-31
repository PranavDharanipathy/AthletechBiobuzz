package turretfit

import "math/bits"

// numpy's default_rng(seed): SeedSequence -> PCG64, and Generator.shuffle of a list
type pcg struct {
	hi, lo, incHi, incLo uint64
	half                 uint32
	has                  bool
}

func newPCG(seed uint32) *pcg {
	hc := uint32(0x43b0d7e5)
	hash := func(v uint32) uint32 {
		v ^= hc
		hc *= 0x931e8875
		v *= hc
		return v ^ v>>16
	}
	mix := func(x, y uint32) uint32 {
		r := x*0xca01f9dd - y*0x4973f715
		return r ^ r>>16
	}
	pool := [4]uint32{hash(seed), hash(0), hash(0), hash(0)}
	for s := range pool {
		for d := range pool {
			if s != d {
				pool[d] = mix(pool[d], hash(pool[s]))
			}
		}
	}
	hc = 0x8b51f9dd
	var words [8]uint32
	for i := range words {
		v := pool[i%4] ^ hc
		hc *= 0x58f38ded
		v *= hc
		words[i] = v ^ v>>16
	}
	var s [4]uint64
	for i := range s {
		s[i] = uint64(words[2*i]) | uint64(words[2*i+1])<<32
	}
	p := &pcg{incHi: s[2]<<1 | s[3]>>63, incLo: s[3]<<1 | 1}
	p.advance()
	var carry uint64
	p.lo, carry = bits.Add64(p.lo, s[1], 0)
	p.hi, _ = bits.Add64(p.hi, s[0], carry)
	p.advance()
	return p
}

func (p *pcg) advance() {
	const mulHi, mulLo = 2549297995355413924, 4865540595714422341
	hi, lo := bits.Mul64(p.lo, mulLo)
	hi += p.hi*mulLo + p.lo*mulHi
	var carry uint64
	p.lo, carry = bits.Add64(lo, p.incLo, 0)
	p.hi, _ = bits.Add64(hi, p.incHi, carry)
}

func (p *pcg) next64() uint64 {
	p.advance()
	return bits.RotateLeft64(p.hi^p.lo, -int(p.hi>>58))
}

func (p *pcg) next32() uint32 {
	if p.has {
		p.has = false
		return p.half
	}
	v := p.next64()
	p.has, p.half = true, uint32(v>>32)
	return uint32(v)
}

// 0..max
func (p *pcg) interval(max uint32) uint32 {
	if max == 0 {
		return 0
	}
	mask := uint32(1)<<bits.Len32(max) - 1
	for {
		if v := p.next32() & mask; v <= max {
			return v
		}
	}
}

func shuffle[T any](p *pcg, x []T) {
	for i := len(x) - 1; i > 0; i-- {
		j := p.interval(uint32(i))
		x[i], x[j] = x[j], x[i]
	}
}
