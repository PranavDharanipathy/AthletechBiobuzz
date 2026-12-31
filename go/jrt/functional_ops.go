package jrt

import (
	"iter"
	"reflect"
)

type Iterable[T any] interface{ All() iter.Seq[T] }

// any Java Collection
type Coll[T any] interface {
	Iterable[T]
	Size() int32
}

func eqBox[T comparable](a, b Box[T]) bool { return a == b }

func eqBoxDouble(a, b Box[float64]) bool {
	return a == b && (a.V != 0 || Double_doubleToLongBits(a.V) == Double_doubleToLongBits(b.V)) || a.Ok && b.Ok && a.V != a.V && b.V != b.V
}

func eqStr(a, b string) bool { return a == b }

// what isn't one of our own classes, by a nil pointer to it
func eqKnown(t any) any {
	switch t.(type) {
	case *string:
		return eqStr
	case *Box[float64]:
		return eqBoxDouble
	case *Box[int32]:
		return eqBox[int32]
	case *Box[int64]:
		return eqBox[int64]
	case *Box[bool]:
		return eqBox[bool]
	case *Box[uint16]:
		return eqBox[uint16]
	case *any:
		return Equals
	}
	return nil
}

func eqFor[T any]() func(a, b T) bool {
	if f := eqKnown((*T)(nil)); f != nil {
		return f.(func(a, b T) bool)
	}
	if !isPointer[T]() {
		return func(a, b T) bool { return Equals(a, b) }
	}
	var null T
	switch any(null).(type) {
	case equaler, dynamicer:
		return func(a, b T) bool { return eqOwn(a, b, null) }
	}
	return func(a, b T) bool { return any(a) == any(b) }
}

func eqOwn(a, b, null any) bool {
	if a == b {
		return true
	}
	if a == null || b == null {
		return false
	}
	if e, ok := a.(equaler); ok {
		return e.Equals(b)
	}
	return Equals(a, b)
}

func hashStr(s string) int32 {
	if s == NullString {
		return 0
	}
	return String_hashCode(s)
}

func hashDouble(b Box[float64]) int32 {
	if !b.Ok {
		return 0
	}
	return Double_hashCode(b.V)
}

func hashLong(b Box[int64]) int32 { return int32(b.V ^ int64(uint64(b.V)>>32)) }
func hashInt(b Box[int32]) int32  { return b.V }

func hashKnown(t any) any {
	switch t.(type) {
	case *string:
		return hashStr
	case *Box[float64]:
		return hashDouble
	case *Box[int32]:
		return hashInt
	case *Box[int64]:
		return hashLong
	case *any:
		return Objects_hashCode
	}
	return nil
}

// hashCode, 0 for null
func hashFor[T any]() func(T) int32 {
	if f := hashKnown((*T)(nil)); f != nil {
		return f.(func(T) int32)
	}
	var null T
	if _, ok := any(null).(hashCoder); !ok || !isPointer[T]() {
		return func(a T) int32 { return Objects_hashCode(a) }
	}
	return func(a T) int32 { return hashOwn(a, null) }
}

func hashOwn(a, null any) int32 {
	if a == null {
		return 0
	}
	return a.(hashCoder).HashCode()
}

func cmpBoxDouble(a, b Box[float64]) int32 { return Double_compare(a.Unbox(), b.Unbox()) }
func cmpBoxInt(a, b Box[int32]) int32      { return cmpOrdered(a.Unbox(), b.Unbox()) }
func cmpBoxLong(a, b Box[int64]) int32     { return cmpOrdered(a.Unbox(), b.Unbox()) }

func cmpStr(a, b string) int32 {
	if a == NullString || b == NullString {
		throwNull()
	}
	return String_compareTo(a, b)
}

func cmpKnown(t any) any {
	switch t.(type) {
	case *string:
		return cmpStr
	case *Box[float64]:
		return cmpBoxDouble
	case *Box[int32]:
		return cmpBoxInt
	case *Box[int64]:
		return cmpBoxLong
	case *any:
		return Compare
	}
	return nil
}

// natural order
func cmpFor[T any]() func(a, b T) int32 {
	if f := cmpKnown((*T)(nil)); f != nil {
		return f.(func(a, b T) int32)
	}
	if c := cmpOwn[T](); c != nil {
		return c
	}
	return func(a, b T) int32 { return Compare(a, b) }
}

func isPointer[T any]() bool { return reflect.TypeFor[T]().Kind() == reflect.Pointer }

type comparableTo[T any] interface{ CompareTo(T) int32 }

// our own class with its own compareTo, nil if T isn't one
func cmpOwn[T any]() func(a, b T) int32 {
	var null T
	if _, enum := any(null).(enumer); enum {
		return nil
	}
	if _, ok := any(null).(comparableTo[T]); !ok {
		return nil
	}
	return func(a, b T) int32 { return any(a).(comparableTo[T]).CompareTo(b) }
}

func nullFor[T any]() T {
	var x T
	if s, ok := any(&x).(*string); ok {
		*s = NullString
	}
	return x
}

func isNullOf[T any](x T) bool {
	if known, null := nullAt(&x); known {
		return null
	}
	return IsNull(x)
}

func nullAt(p any) (known, null bool) {
	switch v := p.(type) {
	case *string:
		return true, *v == NullString
	case *Box[float64]:
		return true, !v.Ok
	case *Box[int32]:
		return true, !v.Ok
	case *Box[int64]:
		return true, !v.Ok
	case *any:
		return true, *v == nil || IsNull(*v)
	}
	return false, false
}
