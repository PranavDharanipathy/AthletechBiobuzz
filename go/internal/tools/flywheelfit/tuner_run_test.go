package flywheelfit

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"biobuzz/internal/logdirs"
)

// not the rows the Python used
func ourRows(t *testing.T) {
	everyRow = false
	t.Cleanup(func() { everyRow = true })
}

// the Autotuner turns each motor alone first, then its log goes on for minutes with the wheel standing still
func TestOnlyRowsWithBothMotorsCount(t *testing.T) {
	ourRows(t)
	d := &data{auto: true, new: true}
	for i := range 3000 {
		now := 0.03 * float64(i)
		stage, power := 0.0, 0.5
		switch {
		case now > 60:
			stage, power = 4, 0
		case now > 20:
			stage = 3
		case now > 5:
			stage = 1
		}
		if now > 40 && now <= 50 {
			power = 0
		}
		at := 0.0
		if i > 0 {
			at = d.pos[i-1]
		}
		if power > 0 {
			at += 40
		}
		d.t, d.stage, d.p, d.pos, d.good = append(d.t, now), append(d.stage, stage), append(d.p, power), append(d.pos, at), append(d.good, true)
	}
	d.leaveOut()
	for i, now := range d.t {
		if want := now > 5 && now <= 60 && !(now > 40.6 && now <= 50); d.good[i] != want && !(now > 40.4 && now < 40.7) {
			t.Fatalf("at %.2f s used = %v", now, d.good[i])
		}
	}
	if end := d.ended(); math.Abs(end-60) > 0.1 {
		t.Errorf("it ended at %.1f s", end)
	}
	//a TeleOp has no stages
	d.auto = false
	for i := range d.stage {
		d.stage[i] = math.NaN()
	}
	for i := range d.good {
		d.good[i] = true
	}
	if d.leaveOut(); !d.good[10] {
		t.Error("a run without stages lost its start")
	}
}

// the run the robot's wheel numbers come from
func TestTheRobotsOwnRun(t *testing.T) {
	const run = "20280629-185134-FlywheelAutotuner"
	ourRows(t)
	real, _ := filepath.Abs("../../../../logs")
	for from, to := range map[string]string{"RobotLog/" + run: filepath.Join(logdirs.Runs(), run), "FlywheelAgent/agent/20280629-185133": filepath.Join(logdirs.FlywheelAgent(), "agent", "20280629-185133")} {
		if err := os.CopyFS(to, os.DirFS(filepath.Join(real, from))); err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(to)
	}
	d, err := load(run)
	if err != nil {
		t.Fatal(err)
	}
	segs, _ := d.fitSegments(false)
	j := judge(d, segs)
	session, err := sessionModel(run)
	if err != nil || session == nil {
		t.Fatal(session, err)
	}
	t.Logf("%s, rms %.1f, %v", describe(&j.m), j.rms, j.why)
	if off := math.Abs(j.m.accel/session.m.accel - 1); off > 0.1 || j.rms > 30 {
		t.Errorf("accel %.0f, the Autotuner found %.0f; rms %.1f", j.m.accel, session.m.accel, j.rms)
	}
	if strings.Contains(strings.Join(j.why, ""), "did not rise") {
		t.Error("the first power step is a motor alone")
	}
	text, _, err := compareRun(run)
	if err != nil || strings.Contains(text, "nothing left") || !strings.Contains(text, "session result") {
		t.Errorf("%v\n%s", err, text)
	}
}
