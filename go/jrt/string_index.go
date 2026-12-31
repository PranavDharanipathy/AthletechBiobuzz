package jrt

import (
	"sync"
	"sync/atomic"
	"unsafe"
)

// a loop over charAt(i) and length() on a long string would look at everything before i each time:
// long strings remember what that found, by address (the entry keeps the string alive, so the address stays its own)

const longText = 64

type textIndex struct {
	s     string
	ascii bool
	n     int32
	once  sync.Once
	units []uint16
	at    []int32 // byte offset of each unit, both halves of a pair give the pair's
}

var textIndexes [64]atomic.Pointer[textIndex]

func indexed(s string) *textIndex {
	p := unsafe.StringData(s)
	slot := &textIndexes[(uint64(uintptr(unsafe.Pointer(p)))^uint64(len(s))<<32)*0x9E3779B97F4A7C15>>58]
	e := slot.Load()
	if e != nil && len(e.s) == len(s) && unsafe.StringData(e.s) == p {
		return e
	}
	e = &textIndex{s: s, ascii: isASCII(s)}
	if e.n = int32(len(s)); !e.ascii {
		e.n = countUnits(s)
	}
	slot.Store(e)
	return e
}

func (e *textIndex) build() {
	e.units = make([]uint16, 0, e.n)
	e.at = make([]int32, 0, e.n+1)
	for i := 0; i < len(e.s); {
		r, w := decode(e.s[i:])
		if r >= 0x10000 {
			r -= 0x10000
			e.units = append(e.units, uint16(0xD800+r>>10), uint16(0xDC00+r&0x3FF))
			e.at = append(e.at, int32(i), int32(i))
		} else {
			e.units = append(e.units, uint16(r))
			e.at = append(e.at, int32(i))
		}
		i += w
	}
	e.at = append(e.at, int32(len(e.s)))
}

func (e *textIndex) byteAt(i int32) (int, bool) {
	e.once.Do(e.build)
	if i > e.n {
		return -1, false
	}
	return int(e.at[i]), i > 0 && i < e.n && e.at[i] == e.at[i-1]
}

// s[:i] is i ASCII characters
func plainTo(s string, i int32) bool {
	if uint(i) > uint(len(s)) || i < 0 {
		return false
	}
	if i < longText {
		return asciiLen(s[:i]) == int(i)
	}
	return indexed(s).ascii || asciiLen(s[:longText]) == longText && asciiLen(s[:i]) == int(i)
}
