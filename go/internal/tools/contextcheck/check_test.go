package contextcheck

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"biobuzz/internal/proc"
)

const (
	intake  = tc + "/Systems/Intake/Intake.java"
	devices = tc + "/Constants/DeviceConstants.java"
)

type mini struct {
	*testing.T
	root string
}

func (m mini) git(args ...string) {
	m.Helper()
	c := proc.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "core.autocrlf=false"}, args...)...)
	c.Dir = m.root
	if out, err := c.CombinedOutput(); err != nil {
		m.Fatalf("git %v: %v %s", args, err, out)
	}
}

func (m mini) write(path, text string) {
	m.Helper()
	p := m.root + "/" + path
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		m.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		m.Fatal(err)
	}
}

func (m mini) read(path string) string {
	b, err := os.ReadFile(m.root + "/" + path)
	if err != nil {
		m.Fatal(err)
	}
	return string(b)
}

func (m mini) add(path, text string) { m.write(path, m.read(path)+text) }

func (m mini) open() *tree {
	t, err := open(m.root)
	if err != nil {
		m.Fatal(err)
	}
	m.Cleanup(t.git.Close)
	return t
}

// everything but the auto clearance, which has its own tests
func (m mini) look() (errs, warns []string) {
	t := m.open()
	for _, part := range []func() report{t.unlearned, t.indexIsFresh, t.guides, t.localMds, t.systemsHaveMds, t.wipDrivesAll, t.mechanismChanges, t.safety, t.softPose} {
		r := part()
		errs, warns = append(errs, r.errs...), append(warns, r.warns...)
	}
	return errs, warns
}

// git is slow to come up on a busy PC: made once, then copied
func newMini(t *testing.T) mini {
	once.Do(func() { makeTemplate(t) })
	m := mini{t, filepath.ToSlash(t.TempDir())}
	if err := os.CopyFS(m.root, os.DirFS(template)); err != nil {
		t.Fatal(err)
	}
	return m
}

var (
	template string
	once     sync.Once
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "contextcheck")
	if err != nil {
		panic(err)
	}
	template = filepath.ToSlash(dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func makeTemplate(t *testing.T) {
	m := mini{t, template}
	m.git("init", "-q")
	for _, g := range append(slices.Clone(newGuides), "AGENTOPS.md") {
		m.write(g, "x\n")
	}
	m.write("AGENTS.md", "# a\n\n"+indexStart+"\n"+indexEnd+"\nend\n")
	m.write("EVOLUTION.md", "robot.md\n")
	m.write("CONTEXT.md", "INTAKE.md\n| the intake motor | INTAKE.md | x |\n| the turret | y | z |\n")
	m.write("evolution/robot.md", "learned-through: "+time.Now().AddDate(0, 0, 1).Format("2006-01-02")+"\nsources: tools\n")
	m.write("tools/a.py", "")
	m.write(tc+"/Systems/Intake/INTAKE.md", "x\n")
	m.write(intake, "class Intake {}\n")
	m.write(devices, "public static String limelightCameraDeviceName = \"l\";\npublic static String fiArmServoDeviceName = \"f\";\n")
	m.write(tc+"/Constants/DrivetrainConstants.java", "new SoftPoseLocalizer(new PinpointLocalizer(x))\n")
	m.write(wipTest, "new FIArm(x)\n")
	if err := m.open().writeIndex(&bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	m.git("add", "-A")
	m.git("commit", "-qm", "1")
}

func TestRules(t *testing.T) {
	old := "learned-through: 2020-01-01\nsources: tools, nowhere\n"
	for _, c := range []struct {
		name  string
		do    func(m mini)
		error bool
		says  string
	}{
		{"clean", func(m mini) {}, false, ""},
		{"broken link", func(m mini) { m.add("FTC.md", "[a](b/c.md)\n") }, true, "FTC.md: broken doc link b/c.md"},
		{"broken name", func(m mini) { m.add("FTC.md", "`gone.md`\n") }, true, "FTC.md: broken doc link gone.md"},
		{"links that work", func(m mini) {
			m.add("FTC.md", "[a](https://x/y.md) [b](#z) [c](Intake/INTAKE.md) `INTAKE.md` [d](Systems/Intake) `findings.md` [e](.../x.md)\n")
		}, false, ""},
		{"broken name, not ASCII", func(m mini) { m.add("FTC.md", "`caf\u00e9.md`\n") }, true, "FTC.md: broken doc link caf\u00e9.md"},
		{"guide gone", func(m mini) { os.Remove(m.root + "/AGENTOPS.md"); m.index() }, true, "missing guide AGENTOPS.md"},
		{"guide long", func(m mini) { m.add("FTC.md", strings.Repeat("x\n", 150)) }, false, "FTC.md: 151 lines > 150, split it"},
		{"stale index", func(m mini) { m.write("docs/new.txt", "") }, false, "AGENTS.md doc index is stale"},
		{"a doc with an awkward name", func(m mini) {
			m.write("docs/50% (a) #1.md", "x\n")
			m.index()
			if !strings.Contains(m.read("AGENTS.md"), "[50% (a) #1.md](./docs/50%25%20%28a%29%20%231.md)") {
				m.Error(m.read("AGENTS.md"))
			}
		}, false, ""},
		{"a robot log isn't a doc", func(m mini) { m.write("logs/new.txt", "") }, false, ""},
		{"Go test data isn't a doc or a mechanism", func(m mini) {
			m.write("go/x/testdata/a.txt", "")
			m.write("go/x/testdata/b.md", "")
			m.write("go/x/help.txt", "")
			m.write("go/x/testdata/Constants/TurretConstants.java", "")
		}, false, ""},
		{"a Go package's md is a doc", func(m mini) { m.write("go/x/X.md", "") }, false, "AGENTS.md doc index is stale"},
		{"no index", func(m mini) { m.write("AGENTS.md", "x\n") }, true, "AGENTS.md has no doc index markers"},
		{"unlearned", func(m mini) { m.write("evolution/robot.md", old) }, false, "evolution/robot.md: 1 unlearned in tools (a.py): read them"},
		{"unlearned after a run", func(m mini) {
			m.write("tools/b.py", "")
			m.write("evolution/robot.md", "learned-through: 2020-01-01\nsources: tools (through a.py), docs (old)\n")
		}, false, "evolution/robot.md: 1 unlearned in tools (b.py): read them"},
		{"link from the drive's root", func(m mini) { m.add("FTC.md", "[a](/AGENTS.md)\n") }, true, "FTC.md: broken doc link /AGENTS.md"},
		{"lesson header", func(m mini) { m.write("evolution/robot.md", "x\n") }, true, `evolution/robot.md needs "learned-through: YYYY-MM-DD"`},
		{"lesson not routed", func(m mini) { m.write("EVOLUTION.md", "x\n") }, false, "evolution/robot.md not indexed in EVOLUTION.md"},
		{"lesson long", func(m mini) { m.add("evolution/robot.md", strings.Repeat("x\n", 120)) }, false, "evolution/robot.md: 122 lines > 120"},
		{"local md long", func(m mini) {
			m.add(tc+"/Systems/Intake/INTAKE.md", strings.Repeat("x\n", 60))
			m.later(wipTest)
		}, false, "INTAKE.md: 61 lines > 60"},
		{"system without md", func(m mini) {
			for _, n := range []string{"A.java", "B.kt", "C.java"} {
				m.write(tc+"/Tuners/New/"+n, "")
			}
		}, false, tc + "/Tuners/New: 3 classes, no system md"},
		{"new device", func(m mini) { m.add(devices, "public static String liftDeviceName = \"\";\n"); m.touch(wipTest) }, true, "WIPTest does not drive liftDeviceName: add it"},
		{"skip expired", func(m mini) { m.write(tc+"/TeleOp/Red.java", "LimeLight\n") }, true, `WIPTest skips limelightCameraDeviceName ("vision not in WIPTest") but that is no longer true`},
		{"skip not needed", func(m mini) { m.add(wipTest, "limelightCameraDeviceName\n") }, false, "WIPTest drives limelightCameraDeviceName now"},
		{"mechanism changed", func(m mini) { m.later(intake) }, true, "mechanism code changed after WIPTest (Intake.java)"},
		{"new mechanism file", func(m mini) { m.write(tc+"/Systems/New/Lift.java", "x"); m.later(tc + "/Systems/New/Lift.java") }, true, "mechanism code changed after WIPTest (Lift.java)"},
		{"mechanism gone", func(m mini) { os.Remove(m.root + "/" + intake) }, true, "mechanism code changed after WIPTest (Intake.java)"},
		{"mechanism gone from WIPTest too", func(m mini) { os.Remove(m.root + "/" + intake); m.add(wipTest, "\n") }, false, ""},
		{"WIPTest changed with it", func(m mini) { m.later(intake); m.add(wipTest, "\n"); m.later(wipTest) }, false, ""},
		{"constants", func(m mini) { m.add(devices, "\n"); m.later(wipTest) }, false, "Constants changed (DeviceConstants.java) but REALITY.md not"},
		{"constants and reality", func(m mini) { m.add(devices, "\n"); m.later(wipTest); m.add(reality, "\n") }, false, ""},
		{"M1", func(m mini) { m.write(tc+"/Testing/A.java", "a = speed == old;\n") }, true, "safety lint: " + tc + "/Testing/A.java:1: exact == on a sensor value"},
		{"M15", func(m mini) {
			m.write(tc+"/Constants/DrivetrainConstants.java", "x")
			m.later(wipTest)
			m.add(reality, "\n")
		}, true, "must wrap the PinpointLocalizer in SoftPoseLocalizer"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			m := newMini(t)
			c.do(m)
			errs, warns := m.look()
			got, other := warns, errs
			if c.error {
				got, other = errs, warns
			}
			if c.says == "" {
				if len(errs)+len(warns) > 0 {
					t.Errorf("should be fine: %q %q", errs, warns)
				}
			} else if len(got) != 1 || len(other) != 0 || !strings.Contains(got[0], c.says) {
				t.Errorf("want only %q, got errors %q, warnings %q", c.says, errs, warns)
			}
		})
	}
}

func (m mini) index() {
	m.Helper()
	if err := m.open().writeIndex(&bytes.Buffer{}); err != nil {
		m.Fatal(err)
	}
}

func (m mini) touch(path string) {
	m.Helper()
	at := time.Now().Add(time.Minute)
	if err := os.Chtimes(m.root+"/"+path, at, at); err != nil {
		m.Fatal(err)
	}
	m.add(reality, "\n")
}

var clock = time.Now().Add(time.Hour)

// edited after everything before it
func (m mini) later(path string) {
	m.Helper()
	if !strings.HasSuffix(path, "WIPTest.java") {
		m.add(path, "//x\n")
	}
	st, err := os.Stat(m.root + "/" + path)
	if err != nil {
		m.Fatal(err)
	}
	at := clock
	if strings.HasSuffix(path, "WIPTest.java") {
		at = clock.Add(time.Hour)
	}
	if st.ModTime().Before(at) {
		if err := os.Chtimes(m.root+"/"+path, at, at); err != nil {
			m.Fatal(err)
		}
	}
}

func TestReviewCoversOnlyWhatWasReviewed(t *testing.T) {
	m := newMini(t)
	var out bytes.Buffer
	why := "the intake only got a comment, WIPTest drives it the same"
	if err := m.open().recordReview(&out, why); err == nil {
		t.Error("nothing changed, nothing to review")
	}
	m.later(intake)
	if err := m.open().recordReview(&out, "because"); err == nil {
		t.Error("too short a reason")
	}
	if err := m.open().recordReview(&out, why); err != nil {
		t.Fatal(err)
	}
	if text := m.read(wipReview); !strings.HasPrefix(text, "# WIPTEST_REVIEW.md\n") || !strings.Contains(text, "- files: Intake.java\n- why WIPTest still matches: "+why+"\n") {
		t.Errorf("wrote %q", text)
	}
	m.index()
	if errs, warns := m.look(); len(errs)+len(warns) > 0 {
		t.Errorf("reviewed: %q %q", errs, warns)
	}
	m.write(intake, strings.ReplaceAll(m.read(intake), "\n", "\r\n"))
	m.touchLater(intake)
	if errs, _ := m.look(); len(errs) > 0 {
		t.Errorf("only line endings changed: %q", errs)
	}
	m.later(intake)
	if errs, _ := m.look(); len(errs) != 1 {
		t.Errorf("changed again after the review: %q", errs)
	}
}

func (m mini) touchLater(path string) {
	if err := os.Chtimes(m.root+"/"+path, clock, clock); err != nil {
		m.Fatal(err)
	}
}

func TestNotRouted(t *testing.T) {
	m := newMini(t)
	m.write(tc+"/Systems/New/NEW.md", "x\n")
	if r := m.open().localMds(); len(r.warns) != 1 || r.warns[0] != tc+"/Systems/New/NEW.md is not routed from CONTEXT.md or AGENTS.md" {
		t.Errorf("%q", r)
	}
}

func TestRoute(t *testing.T) {
	m := newMini(t)
	for file, want := range map[string]string{
		intake:      tc + "/Systems/Intake/INTAKE.md\nCONTEXT row: the intake motor -> INTAKE.md\n",
		"README.md": "no local md: ARCHITECTURE.md + AGENTS.md\n",
	} {
		var out bytes.Buffer
		if err := m.open().route(&out, m.root+"/"+file); err != nil {
			t.Fatal(err)
		}
		if out.String() != want {
			t.Errorf("%s: %q, want %q", file, out.String(), want)
		}
	}
}
