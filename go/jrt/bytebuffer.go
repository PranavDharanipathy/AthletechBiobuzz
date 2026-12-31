package jrt

import (
	"encoding/binary"
	"math"
)

type ByteOrder struct{ name string }

func (o *ByteOrder) ToString() string { return o.name }

var (
	ByteOrder_LITTLE_ENDIAN = &ByteOrder{"LITTLE_ENDIAN"}
	ByteOrder_BIG_ENDIAN    = &ByteOrder{"BIG_ENDIAN"}
)

// java.nio.ByteBuffer over an array, absolute reads
type ByteBuffer struct {
	b   []byte
	big bool
}

func ByteBuffer_wrap(b []byte) *ByteBuffer {
	if b == nil {
		throwNull()
	}
	return &ByteBuffer{b, true}
}

func (b *ByteBuffer) Order(o *ByteOrder) *ByteBuffer { b.big = o != ByteOrder_LITTLE_ENDIAN; return b }
func (b *ByteBuffer) Capacity() int32                { return int32(len(b.b)) }

func (b *ByteBuffer) check(i int32, n int) {
	if i < 0 || int(i) > len(b.b)-n {
		panic(NewIndexOutOfBoundsException())
	}
}

func (b *ByteBuffer) u64(i int32) uint64 {
	b.check(i, 8)
	if b.big {
		return binary.BigEndian.Uint64(b.b[i:])
	}
	return binary.LittleEndian.Uint64(b.b[i:])
}

func (b *ByteBuffer) u32(i int32) uint32 {
	b.check(i, 4)
	if b.big {
		return binary.BigEndian.Uint32(b.b[i:])
	}
	return binary.LittleEndian.Uint32(b.b[i:])
}

func (b *ByteBuffer) GetDouble(i int32) float64 { return math.Float64frombits(b.u64(i)) }
func (b *ByteBuffer) GetLong(i int32) int64     { return int64(b.u64(i)) }
func (b *ByteBuffer) GetFloat(i int32) float32  { return math.Float32frombits(b.u32(i)) }
func (b *ByteBuffer) GetInt(i int32) int32      { return int32(b.u32(i)) }
