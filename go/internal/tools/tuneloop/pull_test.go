package tuneloop

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// this test binary under adb's name: FAKE_ROBOT is the folder of SHT sessions "on the robot"
func fakeADB(args []string) (code int, ok bool) {
	robot := os.Getenv("FAKE_ROBOT")
	if len(args) < 2 || robot == "" {
		return 0, false
	}
	name := path.Base(args[len(args)-1])
	switch args[0] + " " + args[1] {
	case "shell ls":
		list, err := os.ReadDir(robot)
		if err != nil {
			fmt.Fprint(os.Stderr, "adb: no devices/emulators found\r\n")
			return 1, true
		}
		for _, d := range list {
			fmt.Print(d.Name() + "\r\n")
		}
		return 0, true
	case "shell stat":
		s, err := os.Stat(filepath.Join(robot, path.Base(path.Dir(args[len(args)-1])), name))
		if err != nil {
			return 1, true
		}
		fmt.Print(s.Size(), "\r\n")
		return 0, true
	}
	if args[0] == "pull" {
		name = path.Base(args[1])
		if strings.HasSuffix(name, "bad") {
			fmt.Fprint(os.Stderr, "adb: error: device offline\n")
			return 1, true
		}
		to := filepath.Join(args[2], name)
		files, _ := os.ReadDir(filepath.Join(robot, name))
		os.MkdirAll(to, 0o755)
		for _, f := range files {
			b, _ := os.ReadFile(filepath.Join(robot, name, f.Name()))
			if os.WriteFile(filepath.Join(to, f.Name()), b, 0o644) != nil {
				return 1, true
			}
		}
		return 0, true
	}
	return 0, false
}

func TestPullsOnlyNewSessions(t *testing.T) {
	sdk, robot := t.TempDir(), t.TempDir()
	exe, err := os.Executable()
	must(t, err)
	name := "adb"
	if runtime.GOOS == "windows" {
		name = "adb.exe"
	}
	b, err := os.ReadFile(exe)
	must(t, err)
	must(t, os.MkdirAll(filepath.Join(sdk, "platform-tools"), 0o755))
	must(t, os.WriteFile(filepath.Join(sdk, "platform-tools", name), b, 0o755))
	t.Setenv("ANDROID_HOME", sdk)
	t.Setenv("FAKE_ROBOT", robot)
	on := func(session, file, text string) { put(t, filepath.Join(robot, session, file), text) }
	for _, s := range []string{"20290101-000000", "20290102-000000", "20290103-bad"} {
		on(s, "loop.csv", "t,fw_vel\n1,2\n")
		on(s, "findings.md", "x")
	}
	want := func(lines ...string) {
		t.Helper()
		if got, w := stdout(t, pullSHT), strings.Join(append(lines, "couldn't pull SHT 20290103-bad (adb: error: device offline)"), "\n")+"\n"; got != w {
			t.Errorf("%q, not %q", got, w)
		}
	}
	want("pulled SHT 20290101-000000", "pulled SHT 20290102-000000")
	want()
	on("20290102-000000", "loop.csv", "t,fw_vel\n1,2\n3,4\n")
	want("pulled SHT 20290102-000000")
	if got := get(t, shtPath("20290102-000000", "loop.csv")); got != "t,fw_vel\n1,2\n3,4\n" {
		t.Error(got)
	}
	t.Setenv("FAKE_ROBOT", filepath.Join(robot, "gone"))
	if got := stdout(t, pullSHT); got != "adb: no SHT sessions pulled (adb: no devices/emulators found)\n" {
		t.Errorf("%q", got)
	}
}
