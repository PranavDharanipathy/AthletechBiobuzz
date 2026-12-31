package evolve

import (
	"crypto/sha256"
	"encoding/binary"
)

func mix(x uint64) uint64 {
	x += 0x9E3779B97F4A7C15
	x = (x ^ x>>30) * 0xBF58476D1CE4E5B9
	x = (x ^ x>>27) * 0x94D049BB133111EB
	return x ^ x>>31
}

type Seeds struct {
	Train, Held []int64
}

// the held-out ones hang on everything asked for, so another search never sees them again. Spread out, because java.util.Random
// starts nearly the same from neighbouring seeds; positive ints, because some sims take an int
func NewSeeds(seed int64, asked string, train, held int) Seeds {
	h := sha256.Sum256([]byte(asked))
	used := map[int64]bool{}
	draw := func(salt uint64, n int) []int64 {
		out := make([]int64, 0, n)
		for i := uint64(0); len(out) < n; i++ {
			s := int64(mix(mix(uint64(seed)^salt)+i)>>34) + 1
			if !used[s] {
				used[s] = true
				out = append(out, s)
			}
		}
		return out
	}
	t := draw(0x7261696e, train)
	return Seeds{t, draw(0x68656c64^binary.LittleEndian.Uint64(h[:8]), held)}
}
