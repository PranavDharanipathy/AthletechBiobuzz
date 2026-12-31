package matchreview

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScout(t *testing.T) {
	fakeScout(t)
	root := t.TempDir()
	dir := filepath.Join(root, "tuning-data", "match-reviews", "x")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "review.json"), []byte(`{"team": 1, "videos": [], "overlay": {}, "matches": {}}`), 0o644)
	var o, e bytes.Buffer
	if code := run(env{&o, &e, root}, []string{"scout", "x", "EV"}); code != 0 {
		t.Fatal(e.String())
	}
	if want := "2 matches, 2 teams saved; ours (team 1): 1\n  Quals 1  Red  start 2026-11-14T10:00:00Z\n"; o.String() != want {
		t.Fatalf("%q", o.String())
	}
	teams, _ := os.ReadFile(filepath.Join(dir, "scout-teams.json"))
	want := "[\n {\n  \"teamNumber\": 1,\n  \"stats\": {\n   \"avg\": 12.5,\n   \"name\": \"\\u00e9\"\n  }\n },\n {\n  \"teamNumber\": 2,\n  \"stats\": null\n }\n]"
	if strings.ReplaceAll(string(teams), "\r\n", "\n") != want {
		t.Fatalf("%q", teams)
	}
	review, _ := os.ReadFile(filepath.Join(dir, "review.json"))
	if code := run(env{&o, &e, root}, []string{"scout", "x", "NOPE", "--season", "2025"}); code != 1 || !strings.Contains(e.String(), "HTTP 404 from ") {
		t.Fatal(code, e.String())
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "review.json")); !bytes.Equal(after, review) || !strings.Contains(string(review), `"code": "EV"`) {
		t.Fatalf("%s", after)
	}
}
