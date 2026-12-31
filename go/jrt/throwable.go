package jrt

import (
	"fmt"
	"os"
	"runtime"
	"strings"
)

type ThrowableClass struct {
	Name  string
	Super *ThrowableClass
}

func NewThrowableClass(name string, super *ThrowableClass) *ThrowableClass {
	return &ThrowableClass{name, super}
}

func (c *ThrowableClass) Extends(s *ThrowableClass) bool {
	for ; c != nil; c = c.Super {
		if c == s {
			return true
		}
	}
	return false
}

// every exception is this one struct; its Java class is Class. Our own exception classes embed it by value (Self = the outer object)
type Throwable struct {
	Class   *ThrowableClass
	Message string
	Cause   *Throwable
	Self    any
	n       int
	pcs     [24]uintptr
}

type Throwing interface{ AsThrowable() *Throwable }

func (t *Throwable) AsThrowable() *Throwable { return t }

// a constructor of our own exception class calls this for super(...)
func (t *Throwable) Init(self any, class *ThrowableClass, message string, cause *Throwable) {
	t.Self, t.Class, t.Message, t.Cause = self, class, message, cause
	t.n = runtime.Callers(3, t.pcs[:])
}

func newThrowable(c *ThrowableClass, message string, cause *Throwable) *Throwable {
	t := &Throwable{Class: c, Message: message, Cause: cause}
	t.n = runtime.Callers(3, t.pcs[:])
	return t
}

func NewThrown(c *ThrowableClass, message string, cause *Throwable) *Throwable {
	return newThrowable(c, message, cause)
}

// throw t
func Throw(t Throwing) {
	if t == nil {
		throwNull()
	}
	x := t.AsThrowable()
	if x == nil {
		throwNull()
	}
	panic(x)
}

func ThrowNew(c *ThrowableClass, message string) { panic(newThrowable(c, message, nil)) }

func throwNull() { panic(newThrowable(NullPointerException_class, NullString, nil)) }

func classCast(x any, to string) *Throwable {
	return newThrowable(ClassCastException_class, "class "+ClassName(Obj(x))+" cannot be cast to class "+to, nil)
}

// what recover() gave, as a Throwable: nil for nil, Go's own panics become the Java exception
func Caught(r any) *Throwable {
	switch v := r.(type) {
	case nil:
		return nil
	case *Throwable:
		return v
	case Throwing:
		return v.AsThrowable()
	case *runtime.TypeAssertionError:
		return newThrowable(ClassCastException_class, v.Error(), nil)
	case runtime.Error:
		return fromRuntime(v.Error())
	case error:
		return newThrowable(Error_class, v.Error(), nil)
	}
	return newThrowable(Error_class, fmt.Sprint(r), nil)
}

func fromRuntime(m string) *Throwable {
	m = strings.TrimPrefix(m, "runtime error: ")
	var i, n int
	switch {
	case strings.Contains(m, "nil pointer"), strings.HasPrefix(m, "invalid memory address"), strings.HasPrefix(m, "assignment to entry in nil map"):
		return newThrowable(NullPointerException_class, NullString, nil)
	case strings.HasPrefix(m, "integer divide by zero"):
		return newThrowable(ArithmeticException_class, "/ by zero", nil)
	case strings.HasPrefix(m, "makeslice"):
		return newThrowable(NegativeArraySizeException_class, m, nil)
	}
	if k, _ := fmt.Sscanf(m, "index out of range [%d] with length %d", &i, &n); k == 2 {
		return newThrowable(ArrayIndexOutOfBoundsException_class, fmt.Sprintf("Index %d out of bounds for length %d", i, n), nil)
	}
	if k, _ := fmt.Sscanf(m, "index out of range [%d]", &i); k == 1 {
		return newThrowable(ArrayIndexOutOfBoundsException_class, fmt.Sprintf("Index %d out of bounds", i), nil)
	}
	if strings.HasPrefix(m, "slice bounds out of range") {
		return newThrowable(ArrayIndexOutOfBoundsException_class, m, nil)
	}
	return newThrowable(Error_class, m, nil)
}

// c = a class; errors.Is(err, jrt.IOException_class) works too
func (t *Throwable) Is(c error) bool {
	k, ok := c.(*ThrowableClass)
	return ok && t != nil && t.Class.Extends(k)
}
func (c *ThrowableClass) Error() string { return c.Name }

func (t *Throwable) GetMessage() string { return t.Message }
func (t *Throwable) GetLocalizedMessage() string {
	return t.Message
}
func (t *Throwable) GetCause() *Throwable { return t.Cause }
func (t *Throwable) JavaClass() string    { return t.Class.Name }
func (t *Throwable) ToString() string {
	if t.Message == NullString {
		return t.Class.Name
	}
	return t.Class.Name + ": " + t.Message
}

// Go's error interface, so a Throwable reads well in a plain panic or errors.As
func (t *Throwable) Error() string { return t.ToString() }

func (t *Throwable) GetStackTrace() []string {
	var out []string
	f := runtime.CallersFrames(t.pcs[:t.n])
	for {
		fr, more := f.Next()
		if fr.Function != "" && !strings.HasPrefix(fr.Function, "runtime.") {
			out = append(out, fmt.Sprintf("%s(%s:%d)", fr.Function[strings.LastIndexByte(fr.Function, '/')+1:], fr.File[strings.LastIndexByte(fr.File, '/')+1:], fr.Line))
		}
		if !more {
			return out
		}
	}
}

func (t *Throwable) StackTrace() string {
	var b strings.Builder
	for x, pre := t, ""; x != nil; x, pre = x.Cause, "Caused by: " {
		b.WriteString(pre + x.ToString() + "\n")
		for _, l := range x.GetStackTrace() {
			b.WriteString("\tat " + l + "\n")
		}
	}
	return b.String()
}

func (t *Throwable) PrintStackTrace(out *PrintStream) { out.Print_String(t.StackTrace()) }
func (t *Throwable) PrintStackTrace_()                { fmt.Fprint(os.Stderr, t.StackTrace()) }

func causeText(c *Throwable) string {
	if c == nil {
		return NullString
	}
	return c.ToString()
}
