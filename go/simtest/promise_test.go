package simtest

import (
	"fmt"
	"testing"

	"biobuzz/jrt"
)

// The *_promise_test.go files: what the robot code's notes promise, by robot class. Each was seen to fail on a class with one line
// broken that every older test let through, so weakening one opens that hole again
func promise(t *testing.T, name string, test func()) {
	t.Helper()
	promiseThen(t, name, test, nil)
}

// after puts back the constants the test changed
func promiseThen(t *testing.T, name string, test, after func()) {
	t.Helper()
	jrt.RunTest(t, name, func(r *jrt.TestRun) {
		if after != nil {
			r.After(after)
		}
		r.Test(test)
	})
}

func must(ok bool, format string, args ...any) {
	if !ok {
		jrt.Assert_fail_String(fmt.Sprintf(format, args...))
	}
}
