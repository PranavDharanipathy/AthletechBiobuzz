package hoodfourbar

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// hood.want = tools/hood_fourbar.py's output
func TestLikePython(t *testing.T) {
	want, err := os.ReadFile("testdata/hood.want")
	if err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	if err := report(&got); err != nil || got.String() != strings.ReplaceAll(string(want), "\r\n", "\n") {
		t.Errorf("%v\n%s", err, got.String())
	}
}
