package shotvideo

import (
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"sync"

	"biobuzz/internal/robotlog"
)

func openRun(folder string) (*robotlog.Run, error) {
	r, err := robotlog.Open(folder)
	if err != nil {
		return nil, die("cannot read run %s: %v", folder, err)
	}
	return r, nil
}

func column(run *robotlog.Run, name string) ([]float64, error) {
	c := run.Col(name)
	if c == nil {
		return nil, die("run %s has no channel %s", run.Folder, pyRepr(name))
	}
	return c, nil
}

func colOr(run *robotlog.Run, name string, def []float64) []float64 {
	if c := run.Col(name); c != nil {
		return c
	}
	return def
}

func filled(n int, x float64) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = x
	}
	return out
}

type ball struct {
	row, lowRow, burst, inBurst                  int
	logT, speed, raw, dip, lowest, target, probe float64
}

type window struct{ a, b int }

// each ball from the flywheel's dip: speed falls >= 40 from where it was and ends 25 below the target,
// looking from each blocker open to 0.8 s after it closes (balls still in the path land after the close)
func findBalls(run *robotlog.Run) ([]ball, error) {
	const minDip, below = 40, 25
	var cols [3][]float64
	for i, name := range []string{"time.t", "flywheel.velocity", "flywheel.target"} {
		c, err := column(run, name)
		if err != nil {
			return nil, err
		}
		cols[i] = c
	}
	t, v, target := cols[0], cols[1], cols[2]
	raw := colOr(run, "flywheel.raw_velocity", v)
	n := len(t)
	windows := []window{{1, n}}
	if clear := run.Col("blocker.clear"); clear != nil {
		windows = nil
		for i := 1; i < n; i++ {
			if clear[i] == 1 && clear[i-1] != 1 {
				j := i
				for j < n && clear[j] == 1 {
					j++
				}
				windows = append(windows, window{i, searchLeft(t, t[min(j, n-1)]+0.8)})
				i = j
			}
		}
	}
	if contacts := run.Col("flywheel.contacts"); contacts != nil && slices.ContainsFunc(contacts, func(x float64) bool { return x > 0 }) {
		return observerBalls(run, t, v, raw, target, windows)
	}
	var balls []ball
	last := -1e9
	for burst, w := range windows {
		a, b := w.a, min(w.b, n-1)
		inBurst := 0
		for k := max(a, 1); k < b; k++ {
			// a local low that is a real ball
			if !(v[k] <= v[k-1] && v[k] <= v[k+1] && target[k] > 0 && v[k] < target[k]-below) {
				continue
			}
			back := k
			for back > max(a-8, 1) && v[back-1] >= v[back] && t[k]-t[back-1] < 0.35 {
				back--
			}
			lowraw, _ := minMax(raw[back : k+1])
			_, highraw := minMax(raw[max(0, back-1) : back+1])
			if hasNaN(raw[back : k+1]) {
				lowraw = math.NaN()
			}
			if v[back]-v[k] >= minDip && lowraw <= target[k]-20 && highraw-lowraw >= 30 && t[back]-last > 0.12 {
				inBurst++
				balls = append(balls, ball{row: back, lowRow: k, burst: burst + 1, inBurst: inBurst, logT: t[back], speed: v[back],
					raw: contactSpeed(t, raw, back), dip: v[back] - v[k], lowest: v[k], target: target[back]})
				last = t[back]
			}
		}
	}
	return balls, nil
}

// newer runs: every ball the flywheel's observer saw hit (flywheel.contacts counts them), at the time and speed it put on it.
// It sees balls the dip search misses: later balls of a burst, while the wheel is still recovering.
func observerBalls(run *robotlog.Run, t, v, raw, target []float64, windows []window) ([]ball, error) {
	n := len(t)
	count := run.Col("flywheel.contacts")
	ago := colOr(run, "flywheel.contact_ago", filled(n, math.NaN()))
	speed := run.Col("flywheel.contact_speed")
	if speed == nil {
		errs, err := column(run, "flywheel.contact_error")
		if err != nil {
			return nil, err
		}
		speed = make([]float64, n)
		for i := range speed {
			speed[i] = errs[i] + target[i]
		}
	}
	probe := colOr(run, "sht.probe", filled(n, 0))
	// newer logs' contact_speed is already what the ball got (the wheel over its contact); older ones logged the wheel just before,
	// so add half its acceleration over the contact here, the same as the observer does now
	felt := run.Has("flywheel.contact_wheel_speed")
	observed := colOr(run, "flywheel.observer", v)
	tau, err := contactSeconds()
	if err != nil {
		return nil, err
	}
	var balls []ball
	seen := map[int]int{}
	for i := 1; i < n; i++ {
		if !(count[i] > count[i-1]) {
			continue
		}
		// FLYWHEEL_OBSERVER_LAG + the observer's contactEarly when older logs lack contact_ago
		back := 0.055
		if finite(ago[i]) && 0 <= ago[i] && ago[i] < 0.5 {
			back = ago[i]
		}
		at := t[i] - back
		at0 := min(max(searchLeft(t, at), 0), n-1)
		burst := 0
		for k, w := range windows {
			if w.a <= at0 && at0 <= w.b {
				burst = k + 1
				break
			}
		}
		seen[burst]++
		end := searchLeft(t, at+0.3)
		low := at0
		for j := at0; j < min(n, max(end, at0+1)); j++ {
			if math.IsNaN(v[j]) {
				low = j
				break
			}
			if v[j] < v[low] {
				low = j
			}
		}
		s := v[at0]
		if finite(speed[i]) {
			s = speed[i]
		}
		if !felt {
			before := interp(at-0.03, t, observed)
			accel := (interp(at, t, observed) - before) / 0.03
			if finite(accel) {
				s += 0.5 * tau * accel
			}
		}
		balls = append(balls, ball{row: at0, lowRow: low, burst: burst, inBurst: seen[burst], logT: at, speed: s, raw: contactSpeed(t, raw, at0),
			dip: s - v[low], lowest: v[low], target: target[at0], probe: probe[at0]})
	}
	return balls, nil
}

// FlywheelConstants.FLYWHEEL_CONTACT_SECONDS: how long a ball rides the wheel
var contactSeconds = sync.OnceValues(func() (float64, error) {
	src, err := os.ReadFile(constants("FlywheelConstants.java"))
	if err != nil {
		return 0, err
	}
	m := regexp.MustCompile(`FLYWHEEL_CONTACT_SECONDS\s*=\s*([0-9.]+)`).FindSubmatch(src)
	if m == nil {
		return 0.04, nil
	}
	return strconv.ParseFloat(string(m[1]), 64)
})

// the encoder's own speed at the contact (a line through its last 0.15 s: it steps 20 ticks/s), shown next to the filtered one
func contactSpeed(t, raw []float64, i int) float64 {
	const span = 0.15
	var x, y []float64
	for j := max(0, i-12); j <= i; j++ {
		if t[i]-t[j] <= span+1e-6 {
			x = append(x, t[j]-t[i])
			y = append(y, raw[j])
		}
	}
	if len(x) < 3 || hasNaN(y) {
		if len(x) < 3 {
			return raw[i]
		}
		return math.NaN()
	}
	c, err := polyfit(x, y, 1)
	if err != nil {
		return raw[i]
	}
	return c[1]
}

func firstMove(run *robotlog.Run) (float64, bool, error) {
	t, err := column(run, "time.t")
	if err != nil {
		return 0, false, err
	}
	s, err := column(run, "pose.speed")
	if err != nil {
		return 0, false, err
	}
	for i := range t {
		if s[i] > 3.0 {
			return t[i], true, nil
		}
	}
	return 0, false, nil
}

func opens(run *robotlog.Run) ([]float64, error) {
	t, err := column(run, "time.t")
	if err != nil {
		return nil, err
	}
	c, err := column(run, "blocker.clear")
	if err != nil {
		return nil, err
	}
	var out []float64
	for i := 1; i < len(t); i++ {
		if c[i] == 1 && c[i-1] != 1 {
			out = append(out, t[i])
		}
	}
	return out, nil
}

func runRows(r int, entry *obj) ([]row, error) {
	run, err := openRun(entry.str("folder"))
	if err != nil {
		return nil, err
	}
	balls, err := findBalls(run)
	if err != nil {
		return nil, err
	}
	offset, synced := offsetOf(entry)
	rows := make([]row, len(balls))
	for k, b := range balls {
		i := b.row
		col := func(c string) float64 { return run.At(c, i) }
		gx, gy, tx, ty := col("shooter.goal_x"), col("shooter.goal_y"), col("shooter.turret_x"), col("shooter.turret_y")
		// how much slower / faster than a center hit still goes through the CELL's pentagon from here (docs/FIELD.md)
		lo, hi, approach := math.NaN(), math.NaN(), math.NaN()
		if finite(gx) && finite(gy) && finite(tx) && finite(ty) {
			if lo, hi, approach, err = cellWindow(gx, gy, tx, ty); err != nil {
				return nil, err
			}
		}
		videoT, slow, fast, side := "", "", "", "AUDIENCE"
		if synced {
			videoT = ff(b.logT+offset, 3)
		}
		if !math.IsNaN(lo) {
			slow = ff(100*(1-lo), 2)
		}
		if !math.IsNaN(hi) {
			fast = ff(100*(hi-1), 2)
		}
		if col("pose.y") > 72 {
			side = "SCORING"
		}
		rows[k] = row{
			"ball": "R" + strconv.Itoa(r+1) + "B" + pad2(k+1), "run": entry.str("name"), "log_t": ff(b.logT, 3), "video_t": videoT,
			"burst": strconv.Itoa(b.burst), "in_burst": strconv.Itoa(b.inBurst),
			"x": ff(col("pose.x"), 1), "y": ff(col("pose.y"), 1), "heading": ff(col("pose.heading"), 0),
			"turret_x": ff(tx, 1), "turret_y": ff(ty, 1),
			"distance": ff(col("shooter.shot_distance"), 2), "goal_distance": ff(math.Hypot(gx-tx, gy-ty), 2),
			"cell": side, "goal_x": ff(gx, 2), "goal_y": ff(gy, 2), "approach": ff(approach, 0),
			"slow_room": slow, "fast_room": fast,
			"target": ff(b.target, 0), "probe": ff(b.probe, 0), "speed_at_contact": ff(b.speed, 0), "raw_at_contact": ff(b.raw, 0),
			"dip": ff(b.dip, 0), "lowest": ff(b.lowest, 0), "target_minus_speed": ff(b.target-b.speed, 0),
			"battery": ff(col("power.battery_v"), 2), "robot_speed": ff(col("pose.speed"), 1), "omega": ff(col("pose.omega"), 0),
			"turret_error": ff(col("turret.error"), 1), "aim_ready": ff(col("blocker.aim_ready"), 0),
			"outcome": "", "conf": "", "note": ""}
	}
	return rows, nil
}

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// every run at once
func ballRows(review *obj) ([]row, error) {
	entries := runEntries(review)
	rows := make([][]row, len(entries))
	errs := make([]error, len(entries))
	slots := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for r, entry := range entries {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			defer func() {
				if p := recover(); p != nil {
					errs[r] = die("run %s: %v", entry.str("folder"), p)
				}
			}()
			rows[r], errs[r] = runRows(r, entry)
		}()
	}
	wg.Wait()
	var out []row
	for r := range rows {
		if errs[r] != nil {
			return nil, errs[r]
		}
		out = append(out, rows[r]...)
	}
	return out, nil
}
