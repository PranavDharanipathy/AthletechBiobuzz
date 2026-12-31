package evolve

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/format"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"biobuzz/internal/repo"
)

// enough of a translator for testdata/mini
func miniTranslate(_ context.Context, root, out string) error {
	field := regexp.MustCompile(`(MINI_\w+) = ([^,;]+)`)
	java, err := os.ReadFile(filepath.Join(root, "org/firstinspires/ftc/teamcode/Constants/MiniConstants.java"))
	if err != nil {
		return err
	}
	name := regexp.MustCompile(`\bMINI_`)
	b := &strings.Builder{}
	b.WriteString("package robot\n\ntype Var struct {\n\tGet func() any\n\tSet func(any)\n}\n\nvar Vars = map[string]Var{}\n\n")
	vars := ""
	for _, m := range field.FindAllStringSubmatch(string(java), -1) {
		fmt.Fprintf(b, "var MiniConstants_%s float64 = %s\n", m[1], name.ReplaceAllString(m[2], "MiniConstants_MINI_"))
		vars += fmt.Sprintf("\tVars[\"MiniConstants.%s\"] = Var{func() any { return MiniConstants_%[1]s }, func(v any) { MiniConstants_%[1]s = v.(float64) }}\n", m[1])
	}
	save := func(file, text string) error {
		neat, err := format.Source([]byte(text))
		if err != nil {
			//left as it is: the build has to say what's wrong
			neat = []byte(text)
		}
		//as the real one: a file that says the same stays, or bb cycle sees a save
		if old, err := os.ReadFile(filepath.Join(out, file)); err == nil && string(old) == string(neat) {
			return nil
		}
		return os.WriteFile(filepath.Join(out, file), neat, 0o644)
	}
	if err := save("constants.go", b.String()+"\nfunc init() {\n"+vars+"}\n"); err != nil {
		return err
	}
	java, err = os.ReadFile(filepath.Join(root, "org/firstinspires/ftc/teamcode/Systems/Mini.java"))
	if err != nil {
		return err
	}
	m := regexp.MustCompile(`return ([^;]+);`).FindSubmatch(java)
	if m == nil {
		return fmt.Errorf("no return")
	}
	return save("mini.go", "package robot\n\nfunc Mini_error() float64 {\n\treturn "+name.ReplaceAllString(string(m[1]), "MiniConstants_MINI_")+"\n}\n")
}

func useMini(t *testing.T) string {
	t.Helper()
	const mini = "go/internal/evolve/testdata/mini/"
	was, wasRegenerate, wasTranslate := where, Regenerate, Translate
	where = folders{java: mini + "java", team: mini + "java/org/firstinspires/ftc/teamcode", robot: mini + "robot", sims: mini + "sims", scorers: mini + "scorers", simDir: "Sim"}
	Translate = miniTranslate
	Regenerate = func(ctx context.Context) error {
		if err := os.MkdirAll(repo.Path(where.robot), 0o755); err != nil {
			return err
		}
		return miniTranslate(ctx, repo.Path(where.java), repo.Path(where.robot))
	}
	t.Cleanup(func() { where, Regenerate, Translate = was, wasRegenerate, wasTranslate })
	return repo.Path(where.team)
}

func changed(t *testing.T, name, file, from, to string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repo.Path(where.team), file))
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(b), from, to, 1)
	if s == string(b) && from != to {
		t.Fatal("nothing to change")
	}
	dir := filepath.Join(t.TempDir(), name)
	write(t, dir, map[string]string{filepath.Base(file): s})
	return dir
}

func judgedRun(t *testing.T, args ...string) ([]savedVerdict, string) {
	t.Helper()
	var out strings.Builder
	if err := begin(context.Background(), args, parsed(t, args...), &out); err != nil {
		t.Fatal(err, out.String())
	}
	var s struct {
		Verdicts []savedVerdict `json:"verdicts"`
	}
	if err := json.Unmarshal([]byte(verdictOf(t, newest(t))), &s); err != nil {
		t.Fatal(err)
	}
	return s.Verdicts, out.String()
}

// build, workers in a test binary, BB_SET, constants that follow, the tests: with the go tool, on a robot of one line
func TestConstantsThroughARealBuild(t *testing.T) {
	useMini(t)
	v, out := judgedRun(t, "sweep", "MiniConstants.MINI_A=1..5:9", "--score", "mini", "-j", "2")
	if len(v) != 1 || v[0].Word != "BETTER" || v[0].Change["MiniConstants.MINI_A"] != "3" {
		t.Fatalf("%+v\n%s", v, out)
	}
	for _, want := range []string{"followed by DrivetrainConstants.DRIVE_KS[2]=1.5, MiniConstants.MINI_TWICE=6", "Constants/MiniConstants.java:5", "Tests with the change: 3 pass, 1 fail, 1 skipped (without it: 3, 1, 1)", "fails with and without it: TestFailsAnyway mini_test.go:35: known"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	//far better in the sim, and a test says no
	v, out = judgedRun(t, "compare", "--set", "", "--set", "MiniConstants.MINI_A=3;MiniConstants.MINI_B=3.5", "--score", "mini", "-j", "2")
	if len(v) != 1 || v[0].Word != "OUT" || len(v[0].Broke) != 1 || !strings.Contains(v[0].Broke[0], "TestSmall") {
		t.Errorf("%+v\n%s", v, out)
	}
	//nothing changed: ready without the go tool. One other file: not
	java, err := readJava(repo.Path(where.team))
	if err != nil {
		t.Fatal(err)
	}
	gone, stop := context.WithCancel(context.Background())
	stop()
	if _, err := buildSims(gone, "again", nil, java); err != nil {
		t.Error("the same sources were built again:", err)
	}
	other := filepath.Join(t.TempDir(), "mini.go")
	write(t, filepath.Dir(other), map[string]string{"mini.go": "package robot\n\nfunc Mini_error() float64 { return 0 }\n"})
	if _, err := buildSims(gone, "other", map[string]string{repo.Path(where.robot, "mini.go"): other}, java); err == nil {
		t.Error("other sources gave the old program")
	}
	for set, want := range map[string]string{"MiniConstants.MINI_WORLD=1": "moves the ruler", "MiniConstants.MINI_MAX_SPEED=1": "protects the hardware", "DrivetrainConstants.DRIVE_DAMPING=2": ""} {
		args := []string{"compare", "--set", set, "--score", "mini", "-j", "2", "--no-tests"}
		err := begin(context.Background(), args, parsed(t, args...), io.Discard)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: %v", set, err)
		}
	}
}

func TestReadingTestOutput(t *testing.T) {
	got := parseTests("TestX", "=== RUN   TestX\nsim says hi\n=== RUN   TestX/a\n    x_test.go:3: no\n=== RUN   TestX/b\n--- FAIL: TestX (0.00s)\n    --- FAIL: TestX/a (0.00s)\n    --- PASS: TestX/b (0.00s)\nFAIL\n", errors.New("exit status 1"))
	if len(got) != 3 || got["TestX/a"].said != "x_test.go:3: no\n" || got["TestX/b"].word != "PASS" {
		t.Errorf("%+v", got)
	}
	got = parseTests("TestX", "=== RUN   TestX\nsim says hi\n    x_test.go:9: after\n=== RUN   TestX/a\n--- FAIL: TestX (0.00s)\n    --- PASS: TestX/a (0.00s)\n", errors.New("exit status 1"))
	if got["TestX"].word != "FAIL" || got["TestX"].said != "x_test.go:9: after\n" || got["TestX/a"].word != "PASS" {
		t.Errorf("%+v", got)
	}
	got = parseTests("TestX", "=== RUN   TestX\n--- PASS: TestX (0.00s)\npanic: boom\n", errors.New("exit status 2"))
	if got["TestX"].word != "FAIL" || !strings.Contains(got["TestX"].said, "boom") {
		t.Errorf("%+v", got)
	}
	if got = parseTests("TestX", "", nil); got["TestX"].word != "FAIL" {
		t.Errorf("%+v", got)
	}
}

func TestCodeVariantsRunSideBySide(t *testing.T) {
	useMini(t)
	good := changed(t, "good", "Systems/Mini.java", "MINI_TWICE - 6) * (MINI_TWICE - 6)", "MINI_TWICE - 2.5) * (MINI_TWICE - 2.5)")
	bad := changed(t, "bad", "Constants/MiniConstants.java", "MINI_B = 2", "MINI_B = 2.5")
	broken := changed(t, "broken", "Systems/Mini.java", "return (", "return )(")
	same := changed(t, "same", "Systems/Mini.java", "", "")
	v, out := judgedRun(t, "code", good, bad, broken, same, "--score", "mini", "-j", "2")
	got := ""
	for _, x := range v {
		got += x.Word + " "
	}
	if got != "BETTER WORSE OUT OUT " {
		t.Fatalf("%s\n%s", got, out)
	}
	for _, want := range []string{"good: changes org/firstinspires/ftc/teamcode/Systems/Mini.java", "broken doesn't build", "changes nothing"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
}

func TestVariantsMayOnlyChangeRobotCode(t *testing.T) {
	useMini(t)
	for files, want := range map[string]string{
		"Sim/src/test/java/X.java": "is a sim or a test",
		"notes.txt":                "isn't a robot Java file",
		"Nope.java":                "matches 0 files",
	} {
		dir := t.TempDir()
		write(t, dir, map[string]string{files: "x"})
		if _, err := variantFiles(dir); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", files, err)
		}
	}
	dir := t.TempDir()
	write(t, dir, map[string]string{"org/firstinspires/ftc/teamcode/Systems/New.java": "class New {}", "Systems/Mini.java": "class Mini {}"})
	got, err := variantFiles(dir)
	if err != nil || len(got) != 2 {
		t.Error(got, err)
	}
}

func TestJavaValues(t *testing.T) {
	j, err := readJava(repo.Path(repo.TeamCode))
	if err != nil {
		t.Fatal(err)
	}
	v := j.values("DrivetrainConstants")
	for n, want := range map[string]string{"DrivetrainConstants.DRIVE_DAMPING": "1.6", "DrivetrainConstants.DRIVE_LEASH_DEGREES": "20"} {
		if v[n] != want {
			t.Errorf("%s: %q, want %q", n, v[n], want)
		}
	}
	for _, n := range []string{"DRIVE_KS", "DRIVE_KV", "DRIVE_KA", "DRIVE_BANDWIDTH", "DRIVE_MAX_ACCEL", "DRIVE_MAX_DECEL"} {
		for i := range 3 {
			if v[fmt.Sprintf("DrivetrainConstants.%s[%d]", n, i)] == "" {
				t.Error("no", n, i)
			}
		}
	}
}
