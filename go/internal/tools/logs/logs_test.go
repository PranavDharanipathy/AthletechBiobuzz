package logs

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"biobuzz/internal/logdirs"
)

func TestTopAndWords(t *testing.T) {
	for in, want := range map[string]string{
		"RobotLog/r/frames.bin":                    "RobotLog/r",
		"HardwareMonitor/index.csv":                "HardwareMonitor/index.csv",
		"HardwareMonitor/sessions/s/a.csv":         "HardwareMonitor/sessions/s",
		"FlywheelAgent/latest-wheel.properties":    "FlywheelAgent/latest-wheel.properties",
		"FlywheelAgent/agent/20280101/x/deep.json": "FlywheelAgent/agent/20280101",
	} {
		if got := top(in); got != want {
			t.Errorf("top(%s) = %s", in, got)
		}
	}
	if got := words("17  12 a b.txt ", 3); !slices.Equal(got, []string{"17", "12", "a b.txt"}) {
		t.Errorf("words %q", got)
	}
}

func TestCompressKeepsContent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "frames.bin")
	content := bytes.Repeat([]byte("frames!!"), logdirs.GzipOver/8+1)
	if err := os.WriteFile(path, content, 0o666); err != nil {
		t.Fatal(err)
	}
	to, err := compress(path, "")
	if err != nil || to != path+".gz" || logdirs.IsFile(path) {
		t.Fatal(to, err)
	}
	//readers name the plain file
	got, err := logdirs.ReadBytes(path)
	if err != nil || !bytes.Equal(got, content) || logdirs.Size(path) != int64(len(content)) {
		t.Fatal(len(got), err)
	}
}
