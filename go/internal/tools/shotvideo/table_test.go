package shotvideo

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

type madeBall struct {
	d, speed float64
	outcome  string
	inBurst  int
}

var rooms = map[float64][2]float64{}

// percent under / over the aim point's speed that still goes in, straight on
func room(t testing.TB, d float64) (slow, fast float64) {
	t.Helper()
	r, ok := rooms[d]
	if !ok {
		lo, hi, _, err := cellWindow(59.25, 56.23, 59.25, 56.23-d)
		if err != nil {
			t.Fatal(err)
		}
		r = [2]float64{100 * (1 - lo), 100 * (hi - 1)}
		rooms[d] = r
	}
	return r[0], r[1]
}

func madeFile(t testing.TB, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o666); err != nil {
		t.Fatal(err)
	}
}

const madeTable = `public class ShooterConstants {
    public static int FLYWHEEL_FIT_DEGREE = 6;
    public static double FLYWHEEL_FIT_EXTRAPOLATE_INCHES = 0.5;
    public static List<Double> FLYWHEEL_DISTANCES = new ArrayList<>(Arrays.asList(33.0, 36.0, 39.0, 42.0, 45.0, 48.0, 51.0, 54.0, 57.0, 60.0, 63.0, 66.0, 69.0, 72.0));
    public static List<Double> FLYWHEEL_VELOCITIES = new ArrayList<>(Arrays.asList(1966.0, 1696.0, 1570.0, 1504.0, 1468.0, 1450.0, 1440.0, 1440.0, 1445.0, 1453.0, 1464.0, 1477.0, 1492.0, 1507.0));
    public static double SHOT_MISS_TOLERANCE_INCHES = 4;
}
`

// the test's repo with the robot's table of 2026-12-29 and no review yet
func madeRepo(t testing.TB) {
	t.Helper()
	room(t, 45)
	if err := os.RemoveAll(reviews()); err != nil {
		t.Fatal(err)
	}
	was := tableNow(t)
	t.Cleanup(func() {
		os.RemoveAll(reviews())
		madeFile(t, shooterPath(), was)
	})
	madeFile(t, shooterPath(), madeTable)
}

func madeReview(t testing.TB, balls []madeBall) {
	t.Helper()
	var b strings.Builder
	b.WriteString("ball,run,log_t,in_burst,distance,slow_room,fast_room,speed_at_contact,target_minus_speed,robot_speed,turret_error,outcome,conf,note\n")
	for i, x := range balls {
		slow, fast := room(t, x.d)
		fmt.Fprintf(&b, "R1B%02d,r,%d.000,%d,%.2f,%.2f,%.2f,%.0f,0,0.0,0.1,%s,1,\n", i+1, i, max(1, x.inBurst), x.d, slow, fast, x.speed, x.outcome)
	}
	madeFile(t, inFolder("made", "shots.csv"), b.String())
}

func tableNow(t testing.TB) string {
	t.Helper()
	b, err := os.ReadFile(shooterPath())
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func robotRuns(t testing.TB) func(d float64) float64 {
	t.Helper()
	src := tableNow(t)
	list := func(name string) []float64 {
		m := regexp.MustCompile(name + ` = new ArrayList<>\(Arrays\.asList\(([^)]*)\)\)`).FindStringSubmatch(src)
		v, err := floats(m[1], 0, name)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	c, ok := NewCurve(list("FLYWHEEL_DISTANCES"), list("FLYWHEEL_VELOCITIES"), 6)
	if !ok {
		t.Fatal("no curve")
	}
	return func(d float64) float64 { return c.At(d, 0.5) }
}

func fitAndApply(t testing.TB) string {
	t.Helper()
	code, out, bad := runTool("fit", "--apply")
	if code != 0 {
		t.Fatalf("exit %d: %s%s", code, out, bad)
	}
	return out
}

func proposedLine(out string) string {
	return regexp.MustCompile(`proposed .*`).FindString(out)
}

// a wheel that comes back late hits the later balls 15-35 slow and they still go in: the table was pulled down to them, 17-19 ticks/s
func TestATableThatScoresEverythingStays(t *testing.T) {
	for _, late := range []float64{0, 28} {
		for _, places := range [][]float64{{45, 54, 66}, {36, 39, 42}, {33, 45, 66}, {48}, {54, 60}} {
			madeRepo(t)
			table := robotRuns(t)
			var balls []madeBall
			for _, d := range places {
				slow, _ := room(t, d)
				for i := range 12 {
					behind := min(late*float64(i%4)/3, 0.5*slow/100*table(d))
					balls = append(balls, madeBall{d, table(d) - behind, "score", 1 + i%4})
				}
			}
			madeReview(t, balls)
			out := fitAndApply(t)
			if tableNow(t) != madeTable {
				t.Errorf("all %d scored at %v, later ones up to %.0f slow, and it moved: %s", len(balls), places, late, proposedLine(out))
			}
		}
	}
}

// balls that say the table is wrong at 48-54 in say nothing about 33 or 70
func TestOnlyWhereSomebodyShotMoves(t *testing.T) {
	for _, off := range []float64{-40, 40} {
		madeRepo(t)
		was := robotRuns(t)
		var balls []madeBall
		for i := range 24 {
			d := []float64{48, 51, 54}[i%3]
			slow, fast := room(t, d)
			v, aim, o := was(d)+float64(i%5-2)*5, was(d)+off, "score"
			if v < aim*(1-0.5*slow/100) {
				o = "short"
			} else if v > aim*(1+0.5*fast/100) {
				o = "long"
			}
			balls = append(balls, madeBall{d, v, o, 1})
		}
		madeReview(t, balls)
		out := fitAndApply(t)
		is := robotRuns(t)
		for d := 33.0; d <= 72; d += 0.5 {
			change := is(d) - was(d)
			switch {
			case d >= 48 && d <= 54 && !(change*off > 0 && math.Abs(change) >= 8):
				t.Errorf("table %+.0f off and the balls say so, at %.1f in it moved %+.1f\n%s", -off, d, change, out)
			case (d <= 41 || d >= 61) && math.Abs(change) > 2.5:
				t.Errorf("nobody shot near %.1f in and it moved %+.1f", d, change)
			}
		}
	}
}

// made sessions on right tables and wrong ones, with luck from ball to ball: a fit may do nothing, it may not do harm
func TestTheFitHelpsOrDoesNothing(t *testing.T) {
	rnd := rand.New(rand.NewSource(9))
	right, worse, wrong, better, sick := 0, 0, 0, 0, 0
	for k := range 21 {
		off := 0.0
		if k%3 > 0 {
			off = []float64{0, -35, 35}[k%3]
		}
		gain := 0.4 + 0.4*rnd.Float64()
		places := [][]float64{{45, 54, 66}, {42, 48, 54}, {39, 45, 51, 57}}[k/3%3]
		madeRepo(t)
		table := robotRuns(t)
		aim := func(d float64) float64 {
			slow, fast := room(t, d)
			return (table(d) + off) / (1 + gain*(fast-slow)/200)
		}
		shoot := func(d, v float64) string {
			slow, fast := room(t, d)
			v += 8 * rnd.NormFloat64()
			if v < aim(d)*(1-gain*slow/100) {
				return "short"
			}
			if v > aim(d)*(1+gain*fast/100) {
				return "long"
			}
			return "score"
		}
		wheel := func(run func(float64) float64, d float64, i int) float64 {
			return run(d) + 8*rnd.NormFloat64() - 8*float64(i%4)
		}
		var balls []madeBall
		for _, d := range places {
			for i := range 12 {
				v := wheel(table, d, i)
				balls = append(balls, madeBall{d, v, shoot(d, v), 1 + i%4})
			}
		}
		score := func(run func(float64) float64) float64 {
			n := 0
			for _, d := range places {
				for i := range 1200 {
					if shoot(d, wheel(run, d, i)) == "score" {
						n++
					}
				}
			}
			return float64(n) / float64(1200*len(places))
		}
		madeReview(t, balls)
		before := score(table)
		fitAndApply(t)
		after := score(robotRuns(t))
		if after < before-0.05 {
			sick++
		}
		if off == 0 {
			right++
			if after < before-0.02 {
				worse++
			}
		} else if before < 0.7 {
			wrong++
			if after > before+0.05 {
				better++
			}
		}
	}
	t.Logf("right tables: %d of %d worse after it; ones that score under 70%%: %d of %d better; %d of 21 lost over 5 points", worse, right, better, wrong, sick)
	if worse > 0 || sick > 0 || wrong < 5 || better < wrong*4/5 {
		t.Error("that fit isn't worth applying")
	}
}

// a newer Shot Tuner table that waits for the build would go over the fit without a word
func TestTheFitWaitsForANewerShotTunerRun(t *testing.T) {
	madeRepo(t)
	tuned := constants("TunedConstants.java")
	folder := filepath.Join(testRoot, "logs", "FlywheelAgent")
	t.Cleanup(func() { os.Remove(tuned); os.RemoveAll(folder) })
	madeFile(t, tuned, `public static String FLYWHEEL_SHOT_TUNE = "20280629-185540";`)
	var balls []madeBall
	for i := range 24 {
		d := []float64{48, 51, 54}[i%3]
		balls = append(balls, madeBall{d, robotRuns(t)(d) + float64(i%5-2)*5, []string{"short", "score"}[i%2], 1})
	}
	madeReview(t, balls)
	result := "shooter=two_motor_1_2\nkind=shots\nvalid=true\ndistances=33,45,66\nvelocities=1900,1470,1480\n"
	madeFile(t, filepath.Join(folder, "agent", "20280630-100000", "result.properties"), result)
	if code, _, bad := runTool("fit", "--apply"); code == 0 || !strings.Contains(bad, "20280630-100000 goes in with the next build") || tableNow(t) != madeTable {
		t.Errorf("exit %d: %s", code, bad)
	}
	madeFile(t, filepath.Join(folder, "agent", "20280630-100000", "result.properties"), strings.Replace(result, "valid=true", "valid=false", 1))
	fitAndApply(t)
	if tableNow(t) == madeTable {
		t.Error("an invalid run held the fit back")
	}
}

// last week's misses say nothing about the table a new Shot Tuner run made after them, and the same balls twice change nothing more
func TestBallsFromBeforeTheTableAreLeftOut(t *testing.T) {
	madeRepo(t)
	tuned := constants("TunedConstants.java")
	t.Cleanup(func() { os.Remove(tuned) })
	var balls []madeBall
	for i := range 24 {
		d := []float64{48, 51, 54}[i%3]
		balls = append(balls, madeBall{d, robotRuns(t)(d) + float64(i%5-2)*5, []string{"short", "score"}[i%2], 1})
	}
	madeReview(t, balls)
	path := inFolder("made", "shots.csv")
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	madeFile(t, path, strings.ReplaceAll(string(text), ",r,", ",20280701-100000-ShooterHyperTuner,"))
	madeFile(t, tuned, `public static String FLYWHEEL_SHOT_TUNE = "20280710-100000";`)
	if code, _, bad := runTool("fit", "--apply"); code == 0 || !strings.Contains(bad, "24 marked balls are from before") || tableNow(t) != madeTable {
		t.Errorf("exit %d: %s", code, bad)
	}
	if code, out, bad := runTool("fit", "made"); code != 0 || !strings.Contains(out, "24 marked balls") || strings.Contains(out, "no change:") {
		t.Errorf("asked for by name: exit %d %s%s", code, out, bad)
	}
	madeFile(t, tuned, `public static String FLYWHEEL_SHOT_TUNE = "20280629-185540";`)
	fitAndApply(t)
	once := tableNow(t)
	if once == madeTable {
		t.Error("newer balls have to count")
	}
	if fitAndApply(t); tableNow(t) != once {
		t.Error("the same balls moved it a second time: ", tableNow(t))
	}
}
