package tuneloop

import "math/bits"

// numpy's default_rng(seed) (SeedSequence -> PCG64) and its integers(0, n), so the bootstrap draws the same turns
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
	pool := [4]uint32{hash(seed), hash(0), hash(0), hash(0)}
	for s := range pool {
		for d := range pool {
			if s != d {
				r := pool[d]*0xca01f9dd - hash(pool[s])*0x4973f715
				pool[d] = r ^ r>>16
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
	word := func(i int) uint64 { return uint64(words[2*i]) | uint64(words[2*i+1])<<32 }
	p := &pcg{incHi: word(2)<<1 | word(3)>>63, incLo: word(3)<<1 | 1}
	p.advance()
	var carry uint64
	p.lo, carry = bits.Add64(p.lo, word(1), 0)
	p.hi, _ = bits.Add64(p.hi, word(0), carry)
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

func (p *pcg) next32() uint32 {
	if p.has {
		p.has = false
		return p.half
	}
	p.advance()
	v := bits.RotateLeft64(p.hi^p.lo, -int(p.hi>>58))
	p.has, p.half = true, uint32(v>>32)
	return uint32(v)
}

// 0..n-1, Lemire's way. n = 1 draws nothing
func (p *pcg) below(n uint32) uint32 {
	if n <= 1 {
		return 0
	}
	m := uint64(p.next32()) * uint64(n)
	if uint32(m) < n {
		for limit := -n % n; uint32(m) < limit; {
			m = uint64(p.next32()) * uint64(n)
		}
	}
	return uint32(m >> 32)
}
