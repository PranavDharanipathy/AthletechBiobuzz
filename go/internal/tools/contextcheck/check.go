package contextcheck

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"biobuzz/internal/tools/autoclearance"
	"biobuzz/internal/tools/safetylint"
	"biobuzz/internal/tools/testguard"
	"biobuzz/internal/tools/testguard/ngit"
	"biobuzz/internal/tools/testguard/pytext"
)

const (
	wipTest   = tc + "/Testing/WIPTest.java"
	wipReview = "WIPTEST_REVIEW.md"
)

// device field -> text that shows WIPTest drives it (else the field's own name)
var wipTokens = map[string][]string{
	"leftIntakeMotorDeviceName":    {"IntakeMotor"},
	"rightIntakeMotorDeviceName":   {"IntakeMotor"},
	"flywheelMotorDeviceName":      {"flywheelMotorDeviceName", "Flywheel("},
	"blockerServoDeviceName":       {"blockerServoDeviceName", "Blocker("},
	"dropdownLeftServoDeviceName":  {"Dropdown("},
	"dropdownRightServoDeviceName": {"Dropdown("},
	"fiArmServoDeviceName":         {"FIArm("},
	"pinpointDeviceName":           {"createFollower("},
	"leftTurretCRServoDeviceName":  {"new TurretBase("},
	"rightTurretCRServoDeviceName": {"new TurretBase("},
	"turretEncoderDeviceName":      {"new TurretBase("},
}

type wipSkip struct {
	why   string
	still func(t *tree) (bool, error)
}

// devices WIPTest leaves out on purpose: why, and a check that must still hold. A skip whose check fails is an ERROR, so a skip
// can't outlive its reason (MISTAKES.md M2: the turret's "not in WIPTest yet" stayed after it was tuned, and Pranav had to ask)
var wipSkips = map[string]wipSkip{
	"limelightCameraDeviceName": {"vision not in WIPTest", func(t *tree) (bool, error) {
		for _, f := range t.code("Systems", "TeleOp") {
			if strings.Contains(f, "Vision/") {
				continue
			}
			text, err := t.text(f)
			if err != nil || strings.Contains(strings.ToLower(text), "limelight") {
				return false, err
			}
		}
		return true, nil
	}},
}

var deviceField = regexp.MustCompile(`public static String (\w+)\s*=`)

func (t *tree) wipDrivesAll() (r report) {
	if !t.isFile(wipTest) {
		r.err("missing %s", wipTest)
		return r
	}
	wip, err1 := t.text(wipTest)
	devices, err2 := t.text(tc + "/Constants/DeviceConstants.java")
	if err := errors.Join(err1, err2); err != nil {
		r.err("%v", err)
		return r
	}
	for _, m := range deviceField.FindAllStringSubmatch(devices, -1) {
		field := m[1]
		tokens := wipTokens[field]
		if tokens == nil {
			tokens = []string{field}
		}
		driven := slices.ContainsFunc(tokens, func(s string) bool { return strings.Contains(wip, s) })
		if s, skipped := wipSkips[field]; skipped {
			still, err := s.still(t)
			switch {
			case driven:
				r.warn("WIPTest drives %s now: drop its WIP_SKIP entry", field)
			case err != nil:
				r.err("%v", err)
			case !still:
				r.err(`WIPTest skips %s ("%s") but that is no longer true: add it to WIPTest (CONTEXT.md duty 1)`, field, s.why)
			}
		} else if !driven {
			r.err("WIPTest does not drive %s: add it (CONTEXT.md duty 1), or a WIP_SKIP entry with a reason AND a check that expires", field)
		}
	}
	return r
}

func (t *tree) mechanismChanges() (r report) {
	changed, err := t.changed()
	if err != nil {
		r.err("git: %v", err)
		return r
	}
	var consts, mech []string
	for _, c := range changed {
		if isMechanism(c) && strings.Contains(c, "/Constants/") && !strings.Contains(c, "TunedConstants") && !strings.Contains(c, "/Autos/") {
			consts = append(consts, path.Base(c))
		}
		if isMechanism(c) {
			mech = append(mech, c)
		}
	}
	if consts != nil && !slices.Contains(changed, reality) {
		r.warn("Constants changed (%s) but REALITY.md not: record any robot-measured value", strings.Join(consts, ", "))
	}
	if mech == nil {
		return r
	}
	st, err := os.Stat(t.root + "/" + wipTest)
	after := err == nil && st.Mode().IsRegular()
	for _, m := range mech {
		if now, err := os.Stat(t.root + "/" + m); err == nil && now.Mode().IsRegular() {
			after = after && !st.ModTime().Before(now.ModTime())
		} else { // a removed one has no time: WIPTest must have changed too
			after = after && slices.Contains(changed, wipTest)
		}
	}
	if !after && !t.reviewed(t.changeKey(mech)) {
		names := baseNames(mech)
		r.err(`mechanism code changed after WIPTest (%s): update WIPTest to match the robot, or record why it still does: %s wiptest-reviewed "<why>" (CONTEXT.md duty 1, MISTAKES.md M2)`,
			strings.Join(names[:min(6, len(names))], ", "), self)
	}
	return r
}

func baseNames(paths []string) []string {
	var out []string
	for _, p := range paths {
		out = append(out, path.Base(p))
	}
	slices.Sort(out)
	return out
}

func (t *tree) changeKey(mech []string) string {
	h := sha1.New()
	for _, m := range slices.Sorted(slices.Values(mech)) {
		io.WriteString(h, m)
		if b, err := t.bytes(m); err == nil {
			io.WriteString(h, strings.ReplaceAll(string(b), "\r\n", "\n"))
		}
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

func (t *tree) reviewed(key string) bool {
	text, err := t.text(wipReview)
	return err == nil && strings.Contains(text, "## "+key)
}

func (t *tree) recordReview(out io.Writer, why string) error {
	mech, err := t.mechanisms()
	if err != nil {
		return err
	}
	if mech == nil {
		return errors.New("no mechanism change to review")
	}
	why = pytext.Strip(why)
	if utf8.RuneCountInString(why) < 25 {
		return errors.New("say why WIPTest still matches the robot after these changes (one real sentence)")
	}
	key := t.changeKey(mech)
	head := ""
	if !t.isFile(wipReview) {
		head = "# WIPTEST_REVIEW.md\n\nMechanism changes that left WIPTest as it was, and why (CONTEXT.md duty 1; context_check reads this).\n"
	}
	f, err := os.OpenFile(t.root+"/"+wipReview, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(f, "%s\n## %s\n- %s\n- files: %s\n- why WIPTest still matches: %s\n", head, key, time.Now().Format("2006-01-02"), strings.Join(baseNames(mech), ", "), why)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	fmt.Fprintf(out, "recorded %s in %s\n", key, wipReview)
	return nil
}

func (t *tree) safety() (r report) {
	var files []safetylint.Source
	for _, f := range t.disk() {
		if strings.HasPrefix(f.Path, tc+"/") && strings.HasSuffix(f.Path, ".java") {
			files = append(files, safetylint.Source{Path: f.Path})
		}
	}
	errs := make([]error, len(files))
	ngit.Each(len(files), func(i int) { files[i].Text, errs[i] = t.text(files[i].Path) })
	if err := errors.Join(errs...); err != nil {
		r.err("safety lint: %v", err)
	}
	for _, f := range safetylint.Findings(files) {
		r.err("safety lint: %s", f)
	}
	return r
}

// MISTAKES.md M13: auto poses must clear walls, FLOWERS and the FIArm's sweep (CAD-based outline)
func autosClear() (r report) {
	if quietly(func() int { return autoclearance.Run(nil) }) != 0 {
		r.err("auto clearance: a 2 Tips path or FIArm drop is under 1 in from something it must not touch: ./bb auto-clearance (MISTAKES.md M13)")
	}
	return r
}

// nothing else prints while the check's parts run
func quietly(f func() int) (code int) {
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		return 1
	}
	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = null, null
	defer func() {
		os.Stdout, os.Stderr = stdout, stderr
		null.Close()
		if recover() != nil {
			code = 1
		}
	}()
	return f()
}

// MISTAKES.md M15: a Pinpoint setPosition is 3 unchecked I2C writes; one axis kept snapping back and the turret aimed off the
// field. The follower's localizer must be SoftPoseLocalizer (relocalizing moves a software offset, never writes the Pinpoint)
func (t *tree) softPose() (r report) {
	text, err := t.text(tc + "/Constants/DrivetrainConstants.java")
	if err != nil {
		r.err("%v", err)
	} else if !strings.Contains(text, "SoftPoseLocalizer(new PinpointLocalizer") {
		r.err("DrivetrainConstants.createFollower must wrap the PinpointLocalizer in SoftPoseLocalizer (MISTAKES.md M15)")
	}
	return r
}

func (t *tree) check(out io.Writer) int {
	var guard report
	pending := 0
	parts := []func() report{
		t.unlearned, t.indexIsFresh, t.guides, t.localMds, t.systemsHaveMds, t.wipDrivesAll, t.mechanismChanges, t.safety, autosClear, t.softPose,
		func() report {
			// TESTING.md: weakened tests need a TEST_LEDGER.md entry
			findings, err := testguard.Check(t.git, "HEAD", false)
			errs, warns, err2 := testguard.Judge(t.root, findings)
			if err := errors.Join(err, err2); err != nil {
				guard.err("test guard couldn't check: %v", err)
			}
			for _, e := range errs {
				guard.err("test guard: %s", e)
			}
			pending = len(warns)
			return guard
		},
	}
	reports := make([]report, len(parts))
	var wg sync.WaitGroup
	for i, p := range parts {
		wg.Go(func() { reports[i] = p() })
	}
	wg.Wait()
	// pending approvals are the user's to clear, one line: N separate warnings buried the real ones (MISTAKES.md M3)
	if pending > 0 {
		fmt.Fprintf(out, "note  %d TEST_LEDGER.md entries await the user's approval (tell them; agents never approve)\n", pending)
	}
	errs, warns := 0, 0
	for _, r := range reports {
		for _, e := range r.errs {
			fmt.Fprintln(out, "ERROR "+e)
			errs++
		}
	}
	for _, r := range reports {
		for _, w := range r.warns {
			fmt.Fprintln(out, "warn  "+w)
			warns++
		}
	}
	fmt.Fprintf(out, "%d errors, %d warnings\n", errs, warns)
	if errs > 0 {
		return 1
	}
	return 0
}
