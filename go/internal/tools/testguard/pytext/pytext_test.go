package pytext

import (
	"slices"
	"testing"
)

// the answers are CPython's
func TestLikePython(t *testing.T) {
	for in, want := range map[string]string{
		"a\r\nb\rc\n":               "a\nb\nc\n",
		"\xe9x\xff\xff":             "\uFFFDx\uFFFD\uFFFD",
		"\xe2\x82x\xe2\x82":         "\uFFFDx\uFFFD",
		"\xf0\x9f\x98\xe2\x82\xac":  "\uFFFD\u20ac",
		"\xf0\x80\x80\xed\xa0\x80!": "\uFFFD\uFFFD\uFFFD\uFFFD\uFFFD\uFFFD!",
		"\ufeffok":                  "\ufeffok",
	} {
		if got := Universal([]byte(in)); got != want {
			t.Errorf("Universal(%q) = %q, want %q", in, got, want)
		}
	}
	if got := SplitLines("a\r\n\nb\x1cc\u2028d\v"); !slices.Equal(got, []string{"a", "", "b", "c", "d"}) {
		t.Errorf("SplitLines: %q", got)
	}
	if got := Strip("\u3000\x1f a b\u00a0\n"); got != "a b" {
		t.Errorf("Strip: %q", got)
	}
	if got := Cut("h\u00e9llo", 2); got != "h\u00e9" {
		t.Errorf("Cut: %q", got)
	}
}
