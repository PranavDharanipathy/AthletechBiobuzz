package known

import (
	"strings"
	"testing"

	"biobuzz/internal/repo"
)

func TestParse(t *testing.T) {
	good := "# a comment\n\ntest: A.b\n  says: AssertionError: x   1 | 2\n  why: DEV_NOTES\n\ntest: C.d\n  says: y\n  why: z\n"
	l, err := Parse(good)
	if err != nil || len(l) != 2 || l[0].Test != "A.b" || l[0].Why != "DEV_NOTES" {
		t.Fatalf("%+v %v", l, err)
	}
	for m, want := range map[string]bool{
		"AssertionError: x   1 | 2": true, "AssertionError: x\n1 | 2": true, "AssertionError: x 1 | 3": false, "AssertionError: x": false, "": false,
		"TIMEOUT: AssertionError: x 1 | 2": false, "AssertionError: x 1 | 2 and more": false,
	} {
		if l[0].Same(m) != want {
			t.Errorf("%q: %v", m, !want)
		}
	}
	for _, bad := range []string{"test: A.b\n", "test: A.b\n says: x\n", "test: A.b\n why: x\n", "says: x\n", "test: A.b\n says:\n why: x\n", good + good, "A.b\n", "test: A.b\n says: x\n says: y\n why: z\n"} {
		if l, err := Parse(bad); err == nil {
			t.Errorf("%q went through: %+v", bad, l)
		}
	}
	other := l[0]
	other.Says += "."
	if other.Key() == l[0].Key() || !strings.HasPrefix(other.Key(), File+"::A.b@") {
		t.Error(other.Key())
	}
}

func TestOurs(t *testing.T) {
	if _, err := Read(repo.Path(File)); err != nil {
		t.Error(err)
	}
}
