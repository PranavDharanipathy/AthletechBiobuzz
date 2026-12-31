package np

import (
	"fmt"
	"math"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
)

// what text mode writes for \n
var Newline = map[bool]string{true: "\r\n", false: "\n"}[runtime.GOOS == "windows"]

type pyFloat float64

// nan and inf print like Python's
func (v pyFloat) Format(s fmt.State, verb rune) {
	x := float64(v)
	spec := fmt.FormatString(s, verb)
	if !math.IsNaN(x) && !math.IsInf(x, 0) {
		fmt.Fprintf(s, spec, x)
		return
	}
	text := "nan"
	if math.IsInf(x, 0) {
		text = "inf"
	}
	if x < 0 {
		text = "-" + text
	} else if s.Flag('+') {
		text = "+" + text
	}
	w, _ := s.Width()
	if s.Flag('-') {
		fmt.Fprintf(s, "%-*s", w, text)
	} else {
		fmt.Fprintf(s, "%*s", w, text)
	}
}

// Python's % with floats
func Sprintf(format string, args ...any) string {
	for i, a := range args {
		if f, ok := a.(float64); ok {
			args[i] = pyFloat(f)
		}
	}
	return fmt.Sprintf(format, args...)
}

// Python's repr(float), as json writes it
func Repr(x float64) string {
	switch {
	case math.IsNaN(x):
		return "NaN"
	case math.IsInf(x, 1):
		return "Infinity"
	case math.IsInf(x, -1):
		return "-Infinity"
	}
	e := strconv.FormatFloat(x, 'e', -1, 64)
	exp, _ := strconv.Atoi(e[strings.IndexByte(e, 'e')+1:])
	if x != 0 && (exp < -4 || exp >= 16) {
		return e
	}
	f := strconv.FormatFloat(x, 'f', -1, 64)
	if !strings.Contains(f, ".") {
		f += ".0"
	}
	return f
}

// f(0..n-1) on every thread, this one too: it waits for the work, not for helpers that woke up too late to get any
func Parallel(n int, f func(i int)) {
	workers := min(runtime.GOMAXPROCS(0), n)
	if workers <= 1 {
		for i := 0; i < n; i++ {
			f(i)
		}
		return
	}
	var next, finished atomic.Int64
	done := make(chan struct{})
	work := func() {
		for i := int(next.Add(1)) - 1; i < n; i = int(next.Add(1)) - 1 {
			f(i)
			if finished.Add(1) == int64(n) {
				close(done)
			}
		}
	}
	for range workers - 1 {
		go work()
	}
	work()
	<-done
}
