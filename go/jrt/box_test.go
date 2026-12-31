package jrt

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"biobuzz/internal/proc"
)

type point struct{ x, y int32 }

func (p *point) ToString() string { return "p" + Str_int(p.x) }
func (p *point) HashCode() int32  { return p.x }
func (p *point) Equals(o any) bool {
	q, ok := o.(*point)
	return ok && q != nil && *p == *q
}
func (p *point) CompareTo(q *point) int32 { return Double_compare(float64(p.x), float64(q.x)) }

type Colour struct{ Enum }

type wentWrong struct {
	Throwable
	code int32
}

var wentWrong_class = NewThrowableClass("org.x.A$WentWrong", RuntimeException_class)

func failing(f func()) (t *Throwable) {
	defer func() { t = Caught(recover()) }()
	f()
	return nil
}

func TestObjectProtocol(t *testing.T) {
	var none *point
	a, b := &point{1, 2}, &point{1, 2}
	red, blue := &Colour{NewEnum("RED", 0)}, &Colour{NewEnum("BLUE", 1)}
	for i, c := range []struct{ got, want any }{
		{ToString(nil), "null"}, {ToString(none), "null"}, {ToString(NullString), "null"}, {ToString(BoxOf(1.5)), "1.5"}, {ToString(Double{}), "null"}, {ToString(a), "p1"},
		{ToString(1e10), "1.0E10"}, {ToString(uint16('x')), "x"}, {ToString(true), "true"}, {ToString(red), "RED"}, {ToString(int8(-3)), "-3"},
		{Equals(a, b), true}, {Equals(a, none), false}, {Equals(none, nil), true}, {Equals(NullString, nil), true}, {Equals(math.NaN(), math.NaN()), true}, {Equals(0.0, math.Copysign(0, -1)), false},
		{Equals(int32(1), int64(1)), false}, {Equals(BoxOf(int32(1)), int32(1)), true}, {Equals("a", "a"), true}, {Same(a, b), false}, {Same(a, a), true},
		{Objects_hash(), int32(1)}, {Objects_hash(1.5, "ab", nil, int32(3)), int32(490970981)}, {HashCode(a), int32(1)},
		{Compare(a, &point{2, 0}), int32(-1)}, {Compare(red, blue), int32(-1)}, {Compare("b", "a"), int32(1)}, {Compare(false, true), int32(-1)},
		{IsNull(Integer{}), true}, {IsNull(int32(0)), false}, {Is[float64](BoxOf(2.0)), true}, {Is[int32](2.0), false}, {CastBox[int32](nil).IsNull(), true},
		{Boolean_TRUE == BoxOf(true), true}, {D2I(math.NaN()), int32(0)}, {D2I(1e10), int32(math.MaxInt32)}, {D2L(math.Inf(-1)), int64(math.MinInt64)}, {D2I(-2147483648.9), int32(math.MinInt32)},
		{Shl_int(1, 33), int32(2)}, {Ushr_int(-1, 28), int32(15)}, {Shr_long(-8, 65), int64(-4)},
	} {
		if c.got != c.want {
			t.Errorf("%d: %v (%T), want %v (%T)", i, c.got, c.got, c.want, c.want)
		}
	}
}

func TestThrowing(t *testing.T) {
	var none *point
	var a []float64
	d := make([]float64, 3)
	i := int32(3)
	zero := int32(0)
	for _, c := range []struct {
		f    func()
		want string
	}{
		{func() { none.x = 1 }, "java.lang.NullPointerException"},
		{func() { d[i] = 1 }, "java.lang.ArrayIndexOutOfBoundsException: Index 3 out of bounds for length 3"},
		{func() { d[i-4]++ }, "java.lang.ArrayIndexOutOfBoundsException: Index -1 out of bounds"}, // Go doesn't say the length here
		{func() { *Idx(d, i-4) = 1 }, "java.lang.ArrayIndexOutOfBoundsException: Index -1 out of bounds for length 3"},
		{func() { *Idx(d, i) = 1 }, "java.lang.ArrayIndexOutOfBoundsException: Index 3 out of bounds for length 3"},
		{func() { *Idx(a, i) = 1 }, "java.lang.NullPointerException"},
		{func() { i /= zero }, "java.lang.ArithmeticException: / by zero"},
		{func() { Double{}.Unbox() }, "java.lang.NullPointerException"},
		{func() { NewArray[int32](-2) }, "java.lang.NegativeArraySizeException: -2"},
		{func() { System_arraycopy(d, 1, d, 0, 5) }, "java.lang.ArrayIndexOutOfBoundsException: arraycopy: last source index 6 out of bounds for double[3]"},
		{func() { Throw(NewIOException("gone")) }, "java.io.IOException: gone"},
		{func() { Throw(NewIllegalStateException_Throwable(NewIOException("gone"))) }, "java.lang.IllegalStateException: java.io.IOException: gone"},
		{func() { Throw(NewAssertionError(1.5)) }, "java.lang.AssertionError: 1.5"},
		{func() { String_length(NullString) }, "java.lang.NullPointerException"},
	} {
		if g := failing(c.f); g == nil || g.ToString() != c.want {
			t.Errorf("%v, want %s", g, c.want)
		}
	}
	x := &wentWrong{code: 7}
	x.Throwable.Init(x, wentWrong_class, "bad", nil)
	g := failing(func() { Throw(x) })
	if !g.Is(RuntimeException_class) || g.Is(IOException_class) || g.Self.(*wentWrong).code != 7 || g.ToString() != "org.x.A$WentWrong: bad" {
		t.Error("our own exception", g)
	}
	if !errors.Is(fmt.Errorf("x: %w", NewFileNotFoundException_String("f")), IOException_class) {
		t.Error("errors.Is")
	}
}

func TestCaptureOut(t *testing.T) {
	var w sync.WaitGroup
	var got [8]bytes.Buffer
	for k := range got {
		w.Add(1)
		go func() {
			defer w.Done()
			CaptureOut(&got[k], func() {
				var in sync.WaitGroup
				for j := 0; j < 50; j++ {
					in.Add(1)
					go func() { defer in.Done(); System_out.Printf_String_Array("%d", int32(k)) }()
				}
				in.Wait()
				System_out.Println()
			})
		}()
	}
	w.Wait()
	for k := range got {
		if g := strings.TrimSpace(got[k].String()); g != strings.Repeat(Str_int(int32(k)), 50) {
			t.Errorf("%d got %q", k, g)
		}
	}
}

func TestMathAllocatesNothing(t *testing.T) {
	r := NewRandom(1)
	if n := testing.AllocsPerRun(1000, func() {
		x := r.NextGaussian() * 1000
		sinkF += Math_sin(x*1e9) + Math_pow(math.Abs(x), 1.3) + Math_atan2(x, 3) + FastMath_atan2(x, 2) + Math_hypot(x, 1) + Mod_double(x, 7) + Math_IEEEremainder(x, 7) + Math_exp(x/200)
	}); n != 0 {
		t.Error(n, "allocations")
	}
}

// a multiply and an add rounded together (arm64: every Mac) would not be Java's result
func TestNoFusedMultiplyAdd(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil || testing.Short() {
		t.Skip("no go command here, or -short (the first cross build takes 20 s)")
	}
	c := proc.Command("go", "build", "-gcflags=-S", "biobuzz/jrt")
	c.Env = append(c.Environ(), "GOOS=darwin", "GOARCH=arm64", "CGO_ENABLED=0")
	b, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%.2000s", err, b)
	}
	n := 0
	for _, l := range strings.Split(string(b), "\n") {
		for _, op := range []string{"\tFMADD", "\tFMSUB", "\tFNMADD", "\tFNMSUB"} {
			if strings.Contains(l, op) {
				if n++; n < 10 {
					t.Error(strings.TrimSpace(l))
				}
			}
		}
	}
	if len(b) < 100000 {
		t.Error("no assembly to look at")
	}
}
