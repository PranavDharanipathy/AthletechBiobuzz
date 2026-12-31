package jrt

import (
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"unsafe"
)

// no valid UTF-8 text contains \xff
const NullString = "\xffnull\xff"

// boxed Double, Integer, Long, Boolean...: the zero value is null, V stays zero when !Ok so == works
type Box[T any] struct {
	V  T
	Ok bool
}

type (
	Double    = Box[float64]
	Float     = Box[float32]
	Integer   = Box[int32]
	Long      = Box[int64]
	Short     = Box[int16]
	Byte      = Box[int8]
	Character = Box[uint16]
	Boolean   = Box[bool]
)

var (
	Boolean_TRUE  = Boolean{true, true}
	Boolean_FALSE = Boolean{false, true}
)

func BoxOf[T any](v T) Box[T] { return Box[T]{v, true} }

func (b Box[T]) IsNull() bool { return !b.Ok }

func (b Box[T]) Unbox() T {
	if !b.Ok {
		throwNull()
	}
	return b.V
}

func (b Box[T]) Raw() any {
	if !b.Ok {
		return nil
	}
	return b.V
}

func Box_doubleValue[T any](b Box[T]) float64 { return Number_doubleValue(b.Raw()) }
func Box_intValue[T any](b Box[T]) int32      { return Number_intValue(b.Raw()) }
func Box_longValue[T any](b Box[T]) int64     { return Number_longValue(b.Raw()) }
func Box_booleanValue[T any](b Box[T]) bool   { return any(b.Unbox()).(bool) }
func Box_isNaN[T any](b Box[T]) bool          { v := Box_doubleValue(b); return v != v }
func Box_isInfinite[T any](b Box[T]) bool     { return math.IsInf(Box_doubleValue(b), 0) }
func Box_toString[T any](b Box[T]) string     { b.Unbox(); return ToString(b.V) }
func Box_hashCode[T any](b Box[T]) int32      { b.Unbox(); return HashCode(b.V) }
func Box_equals[T any](b Box[T], o any) bool  { b.Unbox(); return Equals(b.V, o) }
func Box_compareTo[T any](b Box[T], o any) int32 {
	b.Unbox()
	return Compare(b.V, o)
}

type rawer interface{ Raw() any }

// what a Java Object reference holds: null of any kind = nil, boxes = the bare value
func Obj(x any) any {
	switch v := x.(type) {
	case nil:
		return nil
	case string:
		if v == NullString {
			return nil
		}
		return x
	case float64, int32, bool, int64, uint16, float32, int16, int8:
		return x
	case rawer:
		return v.Raw()
	}
	if isNilRef(x) {
		return nil
	}
	return x
}

func IsNull(x any) bool { return Obj(x) == nil }

func isNilRef(x any) bool {
	r := reflect.ValueOf(x)
	switch r.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map, reflect.Func, reflect.Chan, reflect.UnsafePointer:
		return r.IsNil()
	}
	return false
}

func NotNull[T any](p *T) *T {
	if p == nil {
		throwNull()
	}
	return p
}

// Number, on an Object that is one
func IsNumber(x any) bool {
	switch Obj(x).(type) {
	case float64, int32, int64, float32, int16, int8, *BigDecimal:
		return true
	}
	return false
}

func Number_doubleValue(x any) float64 {
	switch v := Obj(x).(type) {
	case float64:
		return v
	case int32:
		return float64(v)
	case int64:
		return float64(v)
	case float32:
		return float64(v)
	case int16:
		return float64(v)
	case int8:
		return float64(v)
	case *BigDecimal:
		return v.DoubleValue()
	case nil:
		throwNull()
	}
	panic(classCast(x, "java.lang.Number"))
}

func Number_intValue(x any) int32 {
	switch v := Obj(x).(type) {
	case float64:
		return D2I(v)
	case int32:
		return v
	case int64:
		return int32(v)
	case float32:
		return D2I(float64(v))
	case int16:
		return int32(v)
	case int8:
		return int32(v)
	case nil:
		throwNull()
	}
	panic(classCast(x, "java.lang.Number"))
}

func Number_longValue(x any) int64 {
	switch v := Obj(x).(type) {
	case float64:
		return D2L(v)
	case int32:
		return int64(v)
	case int64:
		return v
	case float32:
		return D2L(float64(v))
	case int16:
		return int64(v)
	case int8:
		return int64(v)
	case nil:
		throwNull()
	}
	panic(classCast(x, "java.lang.Number"))
}

// (Double) o, (Integer) o, (Boolean) o ...: null stays null, a wrong type throws
func CastBox[T any](x any) Box[T] {
	o := Obj(x)
	if o == nil {
		return Box[T]{}
	}
	v, ok := o.(T)
	if !ok {
		var t T
		panic(classCast(x, ClassName(t)))
	}
	return Box[T]{v, true}
}

func CastString(x any) string {
	o := Obj(x)
	if o == nil {
		return NullString
	}
	s, ok := o.(string)
	if !ok {
		panic(classCast(x, "java.lang.String"))
	}
	return s
}

// o instanceof T for a boxed type or String (T = float64, int32, bool, string...)
func Is[T any](x any) bool {
	o := Obj(x)
	if o == nil {
		return false
	}
	_, ok := o.(T)
	return ok
}

type Object struct{ _ byte }

func NewObject() *Object { return &Object{} }

type Enum struct {
	Name_    string
	Ordinal_ int32
}

func NewEnum(name string, ordinal int32) Enum { return Enum{name, ordinal} }

func (e *Enum) Name() string     { return e.Name_ }
func (e *Enum) Ordinal() int32   { return e.Ordinal_ }
func (e *Enum) ToString() string { return e.Name_ }
func (e *Enum) HashCode() int32  { return String_hashCode(e.Name_) }
func (e *Enum) isEnum() int32    { return e.Ordinal_ }

type (
	toStringer interface{ ToString() string }
	hashCoder  interface{ HashCode() int32 }
	equaler    interface{ Equals(any) bool }
	comparer   interface{ CompareTo(any) int32 }
	enumer     interface{ isEnum() int32 }
	classNamer interface{ JavaClass() string }
)

func ToString(x any) string {
	switch v := x.(type) {
	case nil:
		return "null"
	case string:
		return Str(v)
	case float64:
		return Double_toString(v)
	case int32:
		return strconv.Itoa(int(v))
	case bool:
		return strconv.FormatBool(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case uint16:
		return Str_char(v)
	case float32:
		return Float_toString(v)
	case int16:
		return strconv.Itoa(int(v))
	case int8:
		return strconv.Itoa(int(v))
	case rawer:
		if r := v.Raw(); r != x { // an object of a class others extend gives itself
			return ToString(r)
		}
	}
	if isNilRef(x) {
		return "null"
	}
	switch v := x.(type) {
	case toStringer:
		return v.ToString()
	case dynamicer:
		return v.dyn().text()
	}
	return ClassName(x) + "@" + strconv.FormatUint(uint64(uint32(HashCode(x))), 16)
}

func HashCode(x any) int32 {
	switch v := x.(type) {
	case nil:
		throwNull()
	case string:
		return String_hashCode(v)
	case float64:
		return Double_hashCode(v)
	case int32:
		return v
	case bool:
		if v {
			return 1231
		}
		return 1237
	case int64:
		return int32(v ^ int64(uint64(v)>>32))
	case uint16:
		return int32(v)
	case float32:
		if v != v {
			return 0x7fc00000
		}
		return int32(math.Float32bits(v))
	case int16:
		return int32(v)
	case int8:
		return int32(v)
	case hashCoder:
		return v.HashCode()
	case dynamicer:
		return v.dyn().hash()
	case rawer:
		if r := v.Raw(); r != x {
			return HashCode(r)
		}
	}
	return IdentityHash(x)
}

func IdentityHash(x any) int32 {
	r := reflect.ValueOf(x)
	switch r.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map, reflect.Func, reflect.Chan, reflect.UnsafePointer:
		p := uint64(r.Pointer()) * 0x9E3779B97F4A7C15
		return int32(p>>33) & 0x7fffffff
	}
	return 0
}

// Object.equals, null on either side allowed (Objects.equals)
func Equals(a, b any) bool {
	switch v := a.(type) {
	case float64:
		w, ok := b.(float64)
		if !ok {
			w, ok = Obj(b).(float64)
		}
		return ok && Double_doubleToLongBits(v) == Double_doubleToLongBits(w)
	case string:
		if w, ok := b.(string); ok {
			return v == w
		}
		return v == NullString && Obj(b) == nil
	case int32, bool, int64, uint16, int16, int8:
		return a == Obj(b)
	case float32:
		w, ok := Obj(b).(float32)
		return ok && (v != v && w != w || math.Float32bits(v) == math.Float32bits(w))
	case rawer:
		if r := v.Raw(); r != a {
			return Equals(r, b)
		}
	}
	a, b = Obj(a), Obj(b)
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	switch v := a.(type) {
	case equaler:
		return v.Equals(b)
	case dynamicer:
		return v.dyn().equals(b)
	}
	return Same(a, b)
}

// == on references
func Same(a, b any) bool {
	a, b = Obj(a), Obj(b)
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	x, y := reflect.ValueOf(a), reflect.ValueOf(b)
	if x.Type() != y.Type() {
		return false
	}
	switch x.Kind() {
	case reflect.Slice:
		return x.Pointer() == y.Pointer() && x.Len() == y.Len()
	case reflect.Map, reflect.Chan:
		return x.Pointer() == y.Pointer()
	case reflect.Func:
		// a func value points at its closure, that is the object's identity
		return *(*unsafe.Pointer)(ifaceData(&a)) == *(*unsafe.Pointer)(ifaceData(&b))
	}
	return a == b
}

func ifaceData(x *any) unsafe.Pointer {
	return unsafe.Pointer(&(*[2]unsafe.Pointer)(unsafe.Pointer(x))[1])
}

// Comparable.compareTo
func Compare(a, b any) int32 {
	switch v := a.(type) {
	case float64:
		if w, ok := b.(float64); ok {
			return Double_compare(v, w)
		}
	case string:
		if w, ok := b.(string); ok {
			return String_compareTo(v, w)
		}
	case int32:
		if w, ok := b.(int32); ok {
			return cmpOrdered(v, w)
		}
	case int64:
		if w, ok := b.(int64); ok {
			return cmpOrdered(v, w)
		}
	}
	a, b = Obj(a), Obj(b)
	if a == nil || b == nil {
		throwNull()
	}
	switch v := a.(type) {
	case float64:
		if w, ok := b.(float64); ok {
			return Double_compare(v, w)
		}
	case int32:
		if w, ok := b.(int32); ok {
			return cmpOrdered(v, w)
		}
	case int64:
		if w, ok := b.(int64); ok {
			return cmpOrdered(v, w)
		}
	case uint16:
		if w, ok := b.(uint16); ok {
			return int32(v) - int32(w)
		}
	case int16:
		if w, ok := b.(int16); ok {
			return int32(v) - int32(w)
		}
	case int8:
		if w, ok := b.(int8); ok {
			return int32(v) - int32(w)
		}
	case float32:
		if w, ok := b.(float32); ok {
			return Double_compare(float64(v), float64(w))
		}
	case bool:
		if w, ok := b.(bool); ok {
			switch {
			case v == w:
				return 0
			case v:
				return 1
			}
			return -1
		}
	case enumer:
		if w, ok := b.(enumer); ok {
			return v.isEnum() - w.isEnum()
		}
	case comparer:
		return v.CompareTo(b)
	default:
		if m := reflect.ValueOf(a).MethodByName("CompareTo"); m.IsValid() && m.Type().NumIn() == 1 && reflect.TypeOf(b).AssignableTo(m.Type().In(0)) {
			return int32(m.Call([]reflect.Value{reflect.ValueOf(b)})[0].Int())
		}
		panic(classCast(a, "java.lang.Comparable"))
	}
	panic(classCast(b, ClassName(a)))
}

func cmpOrdered[T int32 | int64](a, b T) int32 {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func Objects_equals(a, b any) bool { return Equals(a, b) }

func Objects_hash(v ...any) int32 {
	h := int32(1)
	for _, x := range v {
		h = 31*h + Objects_hashCode(x)
	}
	return h
}

func Objects_hashCode(x any) int32 {
	switch v := x.(type) {
	case float64:
		return Double_hashCode(v)
	case string:
		if v == NullString {
			return 0
		}
		return String_hashCode(v)
	}
	if x = Obj(x); x == nil {
		return 0
	}
	return HashCode(x)
}

func Objects_toString(x any) string { return ToString(x) }

func Objects_requireNonNull[T any](x T) T {
	if IsNull(x) {
		throwNull()
	}
	return x
}

// getClass().getName()
func ClassName(x any) string {
	switch x.(type) {
	case string:
		return "java.lang.String"
	case float64:
		return "java.lang.Double"
	case int32:
		return "java.lang.Integer"
	case bool:
		return "java.lang.Boolean"
	case int64:
		return "java.lang.Long"
	case uint16:
		return "java.lang.Character"
	case float32:
		return "java.lang.Float"
	case int16:
		return "java.lang.Short"
	case int8:
		return "java.lang.Byte"
	case *Object:
		return "java.lang.Object"
	case []float64:
		return "[D"
	case []int32:
		return "[I"
	case []int64:
		return "[J"
	case []byte:
		return "[B"
	case []bool:
		return "[Z"
	case []float32:
		return "[F"
	case []uint16:
		return "[C"
	case []string:
		return "[Ljava.lang.String;"
	case []any:
		return "[Ljava.lang.Object;"
	}
	switch c := x.(type) {
	case classNamer:
		return c.JavaClass()
	case dynamicer:
		return c.dyn().class()
	}
	n := fmt.Sprintf("%T", x)
	n = n[strings.LastIndexByte(n, '.')+1:]
	return strings.ReplaceAll(n, "_", "$")
}

func Array_clone[T any](a []T) []T {
	if a == nil {
		throwNull()
	}
	c := make([]T, len(a))
	copy(c, a)
	return c
}

// the annotations of our Java that ask for it do nothing here
var RetentionPolicy_RUNTIME = "RUNTIME"
