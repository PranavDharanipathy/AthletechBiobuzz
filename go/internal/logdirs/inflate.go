package logdirs

import (
	"encoding/binary"
	"hash/crc32"
	"math/bits"
)

// a whole .gz in memory at once, 3-4x compress/gzip. Anything it doesn't like says false and compress/gzip reads the file instead,
// so what counts as broken (and the error) stays Go's.

const (
	litBits  = 11
	distBits = 9

	// entry: value<<16 | extra bits<<8 | flags | code length
	isLit = 1 << 5
	isEnd = 1 << 6
	isSub = 1 << 7 // value = where its subtable starts, extra bits = its index bits
	lenOf = 31
)

var (
	lenBase   = [29]uint16{3, 4, 5, 6, 7, 8, 9, 10, 11, 13, 15, 17, 19, 23, 27, 31, 35, 43, 51, 59, 67, 83, 99, 115, 131, 163, 195, 227, 258}
	lenExtra  = [29]uint8{0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 2, 2, 3, 3, 3, 3, 4, 4, 4, 4, 5, 5, 5, 5, 0}
	distBase  = [30]uint16{1, 2, 3, 4, 5, 7, 9, 13, 17, 25, 33, 49, 65, 97, 129, 193, 257, 385, 513, 769, 1025, 1537, 2049, 3073, 4097, 6145, 8193, 12289, 16385, 24577}
	distExtra = [30]uint8{0, 0, 0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7, 8, 8, 9, 9, 10, 10, 11, 11, 12, 12, 13, 13}
	clOrder   = [19]uint8{16, 17, 18, 0, 8, 7, 9, 6, 10, 5, 11, 4, 12, 3, 13, 2, 14, 1, 15}

	litEntry, distEntry = symbolEntries()
)

func symbolEntries() (lit, dist [288]uint32) {
	for s := range 256 {
		lit[s] = uint32(s)<<16 | isLit
	}
	lit[256] = isEnd
	for i := range lenBase {
		lit[257+i] = uint32(lenBase[i])<<16 | uint32(lenExtra[i])<<8
	}
	for i := range distBase {
		dist[i] = uint32(distBase[i])<<16 | uint32(distExtra[i])<<8
	}
	return lit, dist
}

type inflater struct {
	src             []byte
	ip              int
	bb              uint64
	nb              uint
	lit, dist       []uint32
	litBuf, distBuf []uint32
}

// table for a complete code (or one code of one bit, which deflate allows for distances); entries of 0 are bad codes
func table(buf []uint32, lens []uint8, entry func(sym int) uint32, root uint) ([]uint32, bool) {
	var count [16]int
	for _, l := range lens {
		count[l]++
	}
	count[0] = 0
	left, used := 1, 0
	for l := 1; l <= 15; l++ {
		left = left<<1 - count[l]
		if left < 0 {
			return nil, false
		}
		used += count[l]
	}
	if left > 0 && !(used == 1 && count[1] == 1) {
		return nil, false
	}
	var next [16]uint32
	code := uint32(0)
	for l := 1; l <= 15; l++ {
		code = (code + uint32(count[l-1])) << 1
		next[l] = code
	}
	t := buf[:0]
	for range 1 << root {
		t = append(t, 0)
	}
	//the longest code under each root index sizes its subtable
	var need [1 << litBits]uint8
	long := false
	cur := next
	for _, l := range lens {
		if uint(l) > root {
			c := bits.Reverse16(uint16(cur[l]<<(16-l))) & (1<<root - 1)
			need[c] = max(need[c], l-uint8(root))
			long = true
		}
		if l > 0 {
			cur[l]++
		}
	}
	if long {
		for i, n := range need[:1<<root] {
			if n > 0 {
				t[i] = uint32(len(t))<<16 | uint32(n)<<8 | isSub | uint32(root)
				for range 1 << n {
					t = append(t, 0)
				}
			}
		}
	}
	for s, l := range lens {
		if l == 0 {
			continue
		}
		c := uint32(bits.Reverse16(uint16(next[l] << (16 - l))))
		next[l]++
		e := entry(s)
		if e == 0 {
			continue
		}
		if uint(l) <= root {
			for i := c; i < 1<<root; i += 1 << l {
				t[i] = e | uint32(l)
			}
			continue
		}
		sub := t[c&(1<<root-1)]
		at, n := sub>>16, sub>>8&255
		for i := c >> root; i < 1<<n; i += 1 << (uint(l) - root) {
			t[at+i] = e | uint32(l) - uint32(root)
		}
	}
	return t, true
}

// at least n (<= 32) bits, false at the end of the input
func (z *inflater) need(n uint) bool {
	for z.nb < n {
		if z.ip >= len(z.src) {
			return false
		}
		z.bb |= uint64(z.src[z.ip]) << z.nb
		z.ip++
		z.nb += 8
	}
	return true
}

func (z *inflater) take(n uint) uint32 {
	v := uint32(z.bb & (1<<n - 1))
	z.bb >>= n
	z.nb -= n
	return v
}

// one symbol the careful way: near the end there may be fewer bits than the table looks at
func (z *inflater) symbol(t []uint32, root uint) (uint32, bool) {
	z.need(15)
	e := t[z.bb&(1<<root-1)]
	if e&isSub != 0 {
		if z.nb < root {
			return 0, false
		}
		z.take(root)
		e = t[uint64(e>>16)+z.bb&(1<<(e>>8&255)-1)]
	}
	if n := uint(e & lenOf); e == 0 || n > z.nb {
		return 0, false
	} else {
		z.take(n)
	}
	return e, true
}

func (z *inflater) trees() bool {
	if !z.need(14) {
		return false
	}
	nlit, ndist, ncl := int(z.take(5))+257, int(z.take(5))+1, int(z.take(4))+4
	if nlit > 286 || ndist > 30 {
		return false
	}
	var cl [19]uint8
	for i := range ncl {
		if !z.need(3) {
			return false
		}
		cl[clOrder[i]] = uint8(z.take(3))
	}
	var clBuf [1 << 7]uint32
	t, ok := table(clBuf[:0], cl[:], func(s int) uint32 { return uint32(s)<<16 | isLit }, 7)
	if !ok {
		return false
	}
	var lens [286 + 30]uint8
	for i := 0; i < nlit+ndist; {
		e, ok := z.symbol(t, 7)
		if !ok {
			return false
		}
		s := e >> 16
		if s < 16 {
			lens[i] = uint8(s)
			i++
			continue
		}
		var v uint8
		var n int
		if !z.need(7) && z.nb < [3]uint{2, 3, 7}[s-16] {
			return false
		}
		switch s {
		case 16:
			if i == 0 {
				return false
			}
			v, n = lens[i-1], int(z.take(2))+3
		case 17:
			n = int(z.take(3)) + 3
		default:
			n = int(z.take(7)) + 11
		}
		if i+n > nlit+ndist {
			return false
		}
		for ; n > 0; n-- {
			lens[i] = v
			i++
		}
	}
	return z.codes(lens[:nlit], lens[nlit:nlit+ndist])
}

func (z *inflater) codes(lit, dist []uint8) bool {
	if lit[256] == 0 {
		return false
	}
	var ok bool
	if z.lit, ok = table(z.litBuf, lit, func(s int) uint32 { return litEntry[s] }, litBits); !ok {
		return false
	}
	z.litBuf = z.lit
	//no distance codes at all: only literals
	empty := true
	for _, l := range dist {
		empty = empty && l == 0
	}
	if empty {
		z.dist = make([]uint32, 1<<distBits)
		return true
	}
	if z.dist, ok = table(z.distBuf, dist, func(s int) uint32 { return distEntry[s] }, distBits); !ok {
		return false
	}
	z.distBuf = z.dist
	return true
}

func (z *inflater) fixed() bool {
	var lit [288]uint8
	var dist [32]uint8
	for i := range lit {
		switch {
		case i < 144:
			lit[i] = 8
		case i < 256:
			lit[i] = 9
		case i < 280:
			lit[i] = 7
		default:
			lit[i] = 8
		}
	}
	for i := range dist {
		dist[i] = 5
	}
	return z.codes(lit[:], dist[:])
}

// room for n more bytes past out's length, plus slop for the 8-byte copies
func grow(out []byte, n int) []byte {
	if cap(out)-len(out) >= n {
		return out
	}
	b := make([]byte, len(out), max(2*cap(out), len(out)+n))
	copy(b, out)
	return b
}

const slop = 258 + 16

// one deflate stream appended to out
func (z *inflater) stream(out []byte) ([]byte, bool) {
	start := len(out)
	for last := false; !last; {
		if !z.need(3) {
			return nil, false
		}
		last = z.take(1) == 1
		switch z.take(2) {
		case 0:
			z.take(z.nb & 7)
			if !z.need(32) {
				return nil, false
			}
			n := int(z.take(16))
			if n^0xffff != int(z.take(16)) {
				return nil, false
			}
			//whole bytes still in the bit buffer go back
			z.ip -= int(z.nb / 8)
			z.bb, z.nb = 0, 0
			if n > len(z.src)-z.ip {
				return nil, false
			}
			out = append(grow(out, n+slop), z.src[z.ip:z.ip+n]...)
			z.ip += n
			continue
		case 1:
			if !z.fixed() {
				return nil, false
			}
		case 2:
			if !z.trees() {
				return nil, false
			}
		default:
			return nil, false
		}
		for {
			if cap(out)-len(out) <= slop {
				out = grow(out, 1<<16+slop)
			}
			var done, ok bool
			if out, done, ok = z.block(out, start); !ok {
				return nil, false
			}
			if done {
				break
			}
		}
	}
	z.ip -= int(z.nb / 8)
	z.bb, z.nb = 0, 0
	return out, true
}

// symbols until the end of the block (done) or until out is full
func (z *inflater) block(out []byte, start int) (res []byte, done, ok bool) {
	op := len(out)
	b := out[:cap(out)]
	full := len(b) - slop
	src, lit, dist := z.src, z.lit, z.dist
	litT := (*[1 << litBits]uint32)(lit)
	distT := (*[1 << distBits]uint32)(dist)
	ip, bb, nb := z.ip, z.bb, z.nb

	for op < full && ip+8 <= len(src) {
		bb |= binary.LittleEndian.Uint64(src[ip:]) << (nb & 63)
		ip += int((63 - nb) >> 3)
		nb |= 56

		e := litT[bb&(1<<litBits-1)]
		if e&isLit != 0 {
			b[op] = byte(e >> 16)
			op++
			bb >>= e & lenOf
			nb -= uint(e & lenOf)
			e = litT[bb&(1<<litBits-1)]
			if e&isLit != 0 {
				b[op] = byte(e >> 16)
				op++
				bb >>= e & lenOf
				nb -= uint(e & lenOf)
				e = litT[bb&(1<<litBits-1)]
				if e&isLit != 0 {
					b[op] = byte(e >> 16)
					op++
					bb >>= e & lenOf
					nb -= uint(e & lenOf)
					continue
				}
			}
			//a length and its distance take up to 48 bits
			if nb < 48 {
				if ip+8 > len(src) {
					break
				}
				bb |= binary.LittleEndian.Uint64(src[ip:]) << (nb & 63)
				ip += int((63 - nb) >> 3)
				nb |= 56
			}
		}
		if e&isSub != 0 {
			bb >>= litBits
			nb -= litBits
			e = lit[uint64(e>>16)+bb&(1<<(e>>8&15)-1)]
		}
		if e == 0 {
			return nil, false, false
		}
		bb >>= e & lenOf
		nb -= uint(e & lenOf)
		if e&(isLit|isEnd) != 0 {
			if e&isEnd != 0 {
				z.ip, z.bb, z.nb = ip, bb&(1<<nb-1), nb
				return b[:op], true, true
			}
			b[op] = byte(e >> 16)
			op++
			continue
		}
		x := uint(e >> 8 & 15)
		n := int(e>>16) + int(bb&(1<<x-1))
		bb >>= x
		nb -= x

		d := distT[bb&(1<<distBits-1)]
		if d&isSub != 0 {
			bb >>= distBits
			nb -= distBits
			d = dist[uint64(d>>16)+bb&(1<<(d>>8&15)-1)]
		}
		if d == 0 {
			return nil, false, false
		}
		bb >>= d & lenOf
		nb -= uint(d & lenOf)
		x = uint(d >> 8 & 15)
		back := int(d>>16) + int(bb&(1<<x-1))
		bb >>= x
		nb -= x
		if back > op-start {
			return nil, false, false
		}
		from := op - back
		if back >= 8 {
			for k := 0; k < n; k += 8 {
				binary.LittleEndian.PutUint64(b[op+k:], binary.LittleEndian.Uint64(b[from+k:]))
			}
		} else {
			to := b[op : op+n]
			for k := range to {
				to[k] = b[from+k]
			}
		}
		op += n
	}
	z.ip, z.bb, z.nb = ip, bb&(1<<nb-1), nb

	//the last few bytes of the input, bit by bit
	for op < full {
		e, ok := z.symbol(lit, litBits)
		if !ok {
			return nil, false, false
		}
		if e&isEnd != 0 {
			return b[:op], true, true
		}
		if e&isLit != 0 {
			b[op] = byte(e >> 16)
			op++
			continue
		}
		x := uint(e >> 8 & 15)
		if !z.need(x) {
			return nil, false, false
		}
		n := int(e>>16) + int(z.take(x))
		d, ok := z.symbol(dist, distBits)
		if !ok {
			return nil, false, false
		}
		x = uint(d >> 8 & 15)
		if !z.need(x) {
			return nil, false, false
		}
		back := int(d>>16) + int(z.take(x))
		if back > op-start {
			return nil, false, false
		}
		for k := range n {
			b[op+k] = b[op+k-back]
		}
		op += n
	}
	return b[:op], false, true
}

// past one member's header, -1 if it isn't one
func gzipHeader(b []byte) int {
	if len(b) < 18 || b[0] != 0x1f || b[1] != 0x8b || b[2] != 8 {
		return -1
	}
	flags, i := b[3], 10
	if flags&4 != 0 {
		i += 2 + int(binary.LittleEndian.Uint16(b[10:]))
	}
	for _, f := range []byte{8, 16} {
		if flags&f == 0 {
			continue
		}
		for i < len(b) && b[i] != 0 {
			i++
		}
		i++
	}
	if flags&2 != 0 || i+8 > len(b) {
		return -1
	}
	return i
}

func gunzip(raw []byte) ([]byte, bool) { return gunzipInto(nil, raw) }

func gunzipInto(out, raw []byte) ([]byte, bool) {
	z := &inflater{src: raw}
	//the size in the trailer is a hint: garbage in a cut-off file
	hint := 0
	if len(raw) >= 4 {
		hint = int(min(uint64(binary.LittleEndian.Uint32(raw[len(raw)-4:])), uint64(len(raw))*20))
	}
	out = grow(out[:0], hint+1+slop)
	for z.ip < len(raw) {
		h := gzipHeader(raw[z.ip:])
		if h < 0 {
			return nil, false
		}
		z.ip += h
		start := len(out)
		var ok bool
		if out, ok = z.stream(out); !ok || z.ip+8 > len(raw) {
			return nil, false
		}
		if binary.LittleEndian.Uint32(raw[z.ip:]) != crc32.ChecksumIEEE(out[start:]) || binary.LittleEndian.Uint32(raw[z.ip+4:]) != uint32(len(out)-start) {
			return nil, false
		}
		z.ip += 8
	}
	return out, len(raw) > 0
}
