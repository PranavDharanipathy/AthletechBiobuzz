package jrt

// A collection where Java has an Object. One method per generic type instead of toString, hashCode, equals and so on in each: a type's
// methods are compiled for every element type, used or not
type dynamic interface {
	text() string
	hash() int32
	equals(o any) bool
	class() string
}

type dynamicer interface{ dyn() dynamic }

// nil if x is none, or null
func dynOf(x any) dynamic {
	d, ok := x.(dynamicer)
	if !ok || isNilRef(x) {
		return nil
	}
	return d.dyn()
}

func commas(self any, each func(yield func(any) bool)) string {
	b := []byte{'['}
	first := true
	for x := range each {
		if !first {
			b = append(b, ", "...)
		}
		first = false
		b = append(b, elemString(self, x)...)
	}
	return string(append(b, ']'))
}

func elemString(self any, x any) string {
	if _, ok := x.(dynamicer); ok && x == self {
		if _, ok := dynOf(x).(*dynMap); ok {
			return "(this Map)"
		}
		return "(this Collection)"
	}
	return ToString(x)
}

func throwIOOBE(m string)     { ThrowNew(IndexOutOfBoundsException_class, m) }
func throwUOE()               { ThrowNew(UnsupportedOperationException_class, NullString) }
func throwCME()               { ThrowNew(ConcurrentModificationException_class, NullString) }
func throwNoElement(m string) { ThrowNew(NoSuchElementException_class, m) }
