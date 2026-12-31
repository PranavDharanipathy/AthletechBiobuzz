package pollenenvelope

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// envelope.want = tools/pollen_shot_envelope.py's output
func TestLikePython(t *testing.T) {
	want, err := os.ReadFile("testdata/envelope.want")
	if err != nil {
		t.Fatal(err)
	}
	got, err := report()
	if err != nil || got+"\n" != strings.ReplaceAll(string(want), "\r\n", "\n") {
		t.Errorf("%v\n%s", err, got)
	}
	if !json.Valid([]byte(got)) {
		t.Error("not JSON")
	}
}
