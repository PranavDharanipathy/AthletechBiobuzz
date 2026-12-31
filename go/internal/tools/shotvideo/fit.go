package shotvideo

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"biobuzz/internal/logdirs"
	"biobuzz/internal/tools/tuningpull"
)

type flyTable struct {
	distances, velocities []float64
	degree                int
	tolerance             float64
}

func (t flyTable) obj() *obj {
	return newObj("distances", t.distances, "velocities", t.velocities, "degree", t.degree, "miss_tolerance_inches", t.tolerance)
}

func currentTable() (flyTable, error) {
	var t flyTable
	src, err := os.ReadFile(shooterPath())
	if err != nil {
		return t, err
	}
	find := func(name, rx string) (string, error) {
		m := regexp.MustCompile(rx).FindSubmatch(src)
		if m == nil {
			return "", die("no %s in %s", name, shooterPath())
		}
		return string(m[1]), nil
	}
	list := func(name string) ([]float64, error) {
		s, err := find(name, name+`\s*=\s*new ArrayList<>\(Arrays\.asList\(([^)]*)\)\)`)
		if err != nil {
			return nil, err
		}
		return floats(s, 0, name)
	}
	if t.distances, err = list("FLYWHEEL_DISTANCES"); err != nil {
		return t, err
	}
	if t.velocities, err = list("FLYWHEEL_VELOCITIES"); err != nil {
		return t, err
	}
	if len(t.distances) != len(t.velocities) {
		return t, die("FLYWHEEL_DISTANCES and FLYWHEEL_VELOCITIES have different lengths")
	}
	deg, err := find("FLYWHEEL_FIT_DEGREE", `FLYWHEEL_FIT_DEGREE\s*=\s*(\d+)`)
	if err != nil {
		return t, err
	}
	t.degree, _ = strconv.Atoi(deg)
	tol, err := find("SHOT_MISS_TOLERANCE_INCHES", `SHOT_MISS_TOLERANCE_INCHES\s*=\s*([0-9.]+)`)
	if err != nil {
		return t, err
	}
	t.tolerance, err = parseFloat(tol)
	return t, err
}

func (t flyTable) poly() (func(float64) float64, error) {
	c, ok := NewCurve(t.distances, t.velocities, t.degree)
	if !ok {
		return nil, die("the robot makes no curve out of the flywheel table")
	}
	return func(x float64) float64 { return c.At(x, 0) }, nil
}

const (
	nearBall = 3.0 // in: a ball says this much about its neighbours
	noBall   = 7.0 // and from here on nothing
	offCurve = 2.0 // ticks/s the robot's curve may miss what the balls ask for
)

// how much a ball seen at one of these distances says about x, 1 to 0
func seenNear(x float64, d []float64) float64 {
	near := math.Inf(1)
	for _, at := range d {
		near = min(near, math.Abs(x-at))
	}
	return max(0, min(1, (noBall-near)/(noBall-nearBall)))
}

// the table with this change in it. A polynomial can't change in one place only: then it gets so many points that the robot goes
// through each one
func (t flyTable) changed(change func(float64) float64) (flyTable, error) {
	line, err := t.poly()
	if err != nil {
		return t, err
	}
	want := func(x float64) float64 { return line(x) + change(x) }
	lo, hi := minMax(t.distances)
	out := t
	out.velocities = make([]float64, len(t.distances))
	for i, x := range t.distances {
		out.velocities[i] = math.RoundToEven(t.velocities[i] + change(x))
	}
	is, err := out.poly()
	if err != nil {
		return t, err
	}
	fits := true
	for x := lo; x <= hi; x += 0.5 {
		fits = fits && math.Abs(is(x)-want(x)) <= offCurve
	}
	if fits || len(t.distances) >= curvePoints || hi-lo < curvePoints {
		return out, nil
	}
	n := max(curvePoints, int(math.Ceil((hi-lo)/1.5))+1)
	out.distances, out.velocities = make([]float64, n), make([]float64, n)
	for i := range n {
		x := round(lo+(hi-lo)*float64(i)/float64(n-1), 1)
		out.distances[i], out.velocities[i] = x, round(want(x), 1)
	}
	return out, nil
}

// normal cdf; erf from Abramowitz-Stegun 7.1.26 (error < 1.5e-7), fast on big grids
func phi(x float64) float64 {
	z := x / math.Sqrt2
	// past here the curve is exactly 0 or 1 in a double
	if z > 6.5 {
		return 1
	}
	if z < -6.5 {
		return 0
	}
	t := 1 / (1 + 0.3275911*math.Abs(z))
	e := 1 - t*(0.254829592+t*(-0.284496736+t*(1.421413741+t*(-1.453152027+t*1.061405429))))*math.Exp(-z*z)
	sign := 0.0
	if z > 0 {
		sign = 1
	} else if z < 0 {
		sign = -1
	}
	return 0.5 * (1 + sign*e)
}

func conf(r row) (float64, error) {
	if r["conf"] == "" {
		return 1, nil
	}
	return num(r, "conf")
}

type povGroup struct {
	t    float64
	rows []row
}

// several videos of one run are separate reviews of the same run: their balls are the same balls (same run, same log time)
func povGroups(shots []row) ([]*povGroup, error) {
	var out []*povGroup
	at := map[string]*povGroup{}
	for _, r := range shots {
		k, err := logKey(r)
		if err != nil {
			return nil, err
		}
		g := at[k]
		if g == nil {
			t, _ := num(r, "log_t")
			g = &povGroup{t: round(t, 2)}
			at[k] = g
			out = append(out, g)
		}
		g.rows = append(g.rows, r)
	}
	return out, nil
}

// one row per ball. Views that agree add up (conf = 1 - product of (1 - conf)); views that disagree go to the surest one,
// its conf cut by the others'; unknown/none views don't count against a real call
func mergePovs(shots []row) ([]row, error) {
	groups, err := povGroups(shots)
	if err != nil {
		return nil, err
	}
	var out []row
	for _, g := range groups {
		if len(g.rows) == 1 {
			out = append(out, g.rows[0])
			continue
		}
		var order []string
		left := map[string]float64{} // product of (1 - conf)
		for _, r := range g.rows {
			o := r["outcome"]
			if o == "unknown" || o == "none" {
				continue
			}
			c, err := conf(r)
			if err != nil {
				return nil, err
			}
			if _, ok := left[o]; !ok {
				left[o] = 1
				order = append(order, o)
			}
			left[o] *= 1 - c
		}
		if len(order) == 0 {
			out = append(out, g.rows[0])
			continue
		}
		best := order[0]
		for _, o := range order[1:] {
			if 1-left[o] > 1-left[best] {
				best = o
			}
		}
		others := 1.0
		for _, o := range order {
			if o != best {
				others *= 1 - (1 - left[o])
			}
		}
		c := (1 - left[best]) * (1 - (1 - others))
		if c < 0.3 {
			continue
		}
		r := row{}
		for _, x := range g.rows {
			if x["outcome"] == best {
				for k, v := range x {
					r[k] = v
				}
				break
			}
		}
		notes := make([]string, len(g.rows))
		for i, x := range g.rows {
			notes[i] = x["review"] + ": " + x["outcome"] + " " + x["conf"] + " " + x["note"]
		}
		r["outcome"], r["conf"], r["note"] = best, ff(c, 2), strings.Join(notes, " | ")
		out = append(out, r)
	}
	return out, nil
}

// "name count, ..." of the outcomes, sorted
func tally(rows []row) string {
	counts := map[string]int{}
	for _, r := range rows {
		counts[r["outcome"]]++
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for i, k := range keys {
		keys[i] = k + " " + strconv.Itoa(counts[k])
	}
	return strings.Join(keys, ", ")
}

func cmdCompare(a *args) error {
	want := a.str("run")
	var shots []row
	for _, n := range reviewNames() {
		rows, err := readShots(n)
		if err != nil {
			return err
		}
		for _, r := range rows {
			if strings.Contains(r["run"], want) {
				r["review"] = n
				shots = append(shots, r)
			}
		}
	}
	all, err := povGroups(shots)
	if err != nil {
		return err
	}
	type seen struct {
		differ bool
		g      *povGroup
	}
	var rows []seen
	for _, g := range all {
		views := map[string]bool{}
		marked := map[string]bool{}
		for _, r := range g.rows {
			views[r["review"]] = true
			if o := r["outcome"]; o != "" && o != "unknown" && o != "none" {
				marked[o] = true
			}
		}
		if len(views) > 1 {
			rows = append(rows, seen{len(marked) > 1, g})
		}
	}
	if len(rows) == 0 {
		return die("no ball of %s is in more than one review (each POV: new NAME VIDEO RUN, then sync it)", want)
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].g.t < rows[j].g.t })
	sorted := slices.Clone(rows)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].differ != sorted[j].differ {
			return sorted[i].differ
		}
		return sorted[i].g.t < sorted[j].g.t
	})
	differ := 0
	for _, s := range sorted {
		tag := "      "
		if s.differ {
			tag = "DIFFER"
			differ++
		}
		views := make([]string, len(s.g.rows))
		for i, r := range s.g.rows {
			o := r["outcome"]
			if o == "" {
				o = "-"
			}
			views[i] = r["review"] + "=" + o + "(" + r["conf"] + ") " + r["video_t"]
		}
		printf("%s %8s s  %s\n", tag, ff(s.g.t, 2), strings.Join(views, "  "))
	}
	var called []row
	for _, s := range rows {
		for _, r := range s.g.rows {
			if r["outcome"] != "" {
				called = append(called, r)
			}
		}
	}
	merged, err := mergePovs(called)
	if err != nil {
		return err
	}
	printf("%d balls in 2+ views, %d disagree; merged: %s\n", len(rows), differ, tally(merged))
	return nil
}

type fitBall struct {
	d, v, wt   float64
	slow, fast float64 // NaN = use the fixed window
	out        string
}

func cmdFit(a *args) error {
	names := a.list
	if st, err := os.Stat(reviews()); err != nil || !st.IsDir() {
		names = nil
	} else if len(names) == 0 {
		// sht-20280515 is the old one-motor shooter: its balls say nothing about today's table
		names = slices.DeleteFunc(reviewNames(), func(n string) bool { return n == "sht-20280515" })
	}
	//balls from before the table's own run: another hood, belts or wheel. Only if they're asked for by name
	made, older := "", 0
	if len(a.list) == 0 {
		made = runStamp.FindString(shotTuneInCode())
	}
	var shots []row
	for _, n := range names {
		rows, err := readShots(n)
		if err != nil {
			return err
		}
		for _, r := range rows {
			if at := runStamp.FindString(r["run"]); r["outcome"] != "" && at != "" && at < made {
				older++
				continue
			}
			if r["outcome"] != "" {
				r["review"] = n
				shots = append(shots, r)
			}
		}
	}
	if len(shots) == 0 && older > 0 {
		return die("all %d marked balls are from before the Shot Tuner run %s that made the table: name a review to use it anyway", older, made)
	}
	if len(shots) == 0 {
		return die("no marked balls yet")
	}
	if older > 0 {
		printf("%d marked balls left out: from before the Shot Tuner run %s that made the table (name a review to use it anyway)\n", older, made)
	}
	shots, err := mergePovs(shots)
	if err != nil {
		return err
	}
	table, err := currentTable()
	if err != nil {
		return err
	}
	line, err := table.poly()
	if err != nil {
		return err
	}
	printf("%d marked balls from %d review(s): %s\n", len(shots), len(names), tally(shots))

	maxStep, minChange := a.float("max-step", 25), a.float("min-change", 3)
	fixed, oneGain := a.float("window", 0), a.float("gain", 0)
	sigma, spread, trust := a.float("sigma", 10), a.float("spread", 12), a.float("trust", 10)
	priorOffset, priorSlope := a.float("prior-offset", 25), a.float("prior-slope", 1)
	gainRange := []float64{0.3, 1.0}
	if a.has("gains") {
		if gainRange, err = floats(a.str("gains"), 0, "--gains"); err != nil {
			return err
		}
	}

	var used []fitBall
	for _, r := range shots {
		o := r["outcome"]
		if (o != "score" && o != "short" && o != "long" && o != "rim") || !finiteS(r["distance"]) || !finiteS(r["speed_at_contact"]) {
			continue
		}
		b := fitBall{out: o, slow: math.NaN(), fast: math.NaN()}
		b.d, _ = num(r, "distance")
		b.v, _ = num(r, "speed_at_contact")
		if b.wt, err = conf(r); err != nil {
			return err
		}
		if finiteS(r["robot_speed"]) {
			if s, _ := num(r, "robot_speed"); s > 4 {
				b.wt *= 0.5
			}
		}
		if fixed == 0 && finiteS(r["slow_room"]) {
			s, _ := num(r, "slow_room")
			b.slow = s / 100
		}
		if fixed == 0 && finiteS(r["fast_room"]) {
			s, _ := num(r, "fast_room")
			b.fast = s / 100
		}
		used = append(used, b)
	}
	// speed per inch of range from the table, so the scoring window in speed matches the goal's size in inches
	if len(table.distances) == 0 {
		return die("the flywheel table is empty")
	}
	lo, hi := minMax(table.distances)
	step := (hi - lo) / 49
	xs, ys := make([]float64, 50), make([]float64, 50)
	for i := range xs {
		xs[i] = lo + float64(i)*step
		if i == 49 {
			xs[i] = hi
		}
		ys[i] = line(xs[i])
	}
	grads := make([]float64, 50)
	for i := range grads {
		var g float64
		switch i {
		case 0:
			g = (ys[1] - ys[0]) / (xs[1] - xs[0])
		case 49:
			g = (ys[49] - ys[48]) / (xs[49] - xs[48])
		default:
			h1, h2 := xs[i]-xs[i-1], xs[i+1]-xs[i]
			g = (h1*h1*ys[i+1] + (h2*h2-h1*h1)*ys[i] - h2*h2*ys[i-1]) / (h1 * h2 * (h1 + h2))
		}
		grads[i] = math.Abs(g)
	}
	slope := max(1.0, median(grads))
	w := fixed
	if w == 0 {
		w = slope * table.tolerance
	}
	// each ball's own window from the CELL's shape, its distance and how far off straight-on it came in
	slows, fasts := make([]float64, len(used)), make([]float64, len(used))
	shaped := 0
	for i, b := range used {
		slows[i], fasts[i] = b.slow, b.fast
		if finite(b.slow) && finite(b.fast) {
			shaped++
		}
	}
	// exit speed per wheel speed isn't known (docs/FIELD.md): it sets how wide each window is in ticks/s, and the balls only pin
	// the fast edge, so every gain in the range is kept and weighed by how well it explains them
	var gains []float64
	if oneGain != 0 {
		gains = []float64{oneGain}
	} else if len(gainRange) >= 2 {
		gains = arange(gainRange[0], gainRange[1]+1e-9, 0.05)
	}
	if len(gains) == 0 {
		return die("--gains needs LOW,HIGH")
	}
	printf("speed table now: %s at %s in (fit degree %d), ball-to-ball spread %s ticks/s\n", reprList(table.velocities), reprList(table.distances), table.degree, ff(sigma, 0))
	if shaped > 0 {
		printf("scoring windows from the CELL shape for %d balls: %s%% slow to %s%% fast on average x exit gain %s..%s; %d balls on +-%s ticks/s\n",
			shaped, ff(100*nanMean(slows), 1), ff(100*nanMean(fasts), 1),
			ff(gains[0], 2), ff(gains[len(gains)-1], 2), len(used)-shaped, ff(w, 0))
	} else {
		printf("scoring window +-%s ticks/s for every ball\n", ff(w, 0))
	}

	if len(used) > 0 {
		if err := fitTable(a.bools["apply"], names, used, table, line, gains, fitKnobs{w, sigma, spread, trust, priorOffset, priorSlope, maxStep, minChange}); err != nil {
			return err
		}
	}
	var side []string
	for _, r := range shots {
		if r["outcome"] == "left" || r["outcome"] == "right" {
			side = append(side, r["ball"]+" "+r["turret_error"])
		}
	}
	if len(side) > 0 {
		printf("left/right misses (aim, not flywheel): %d; turret error at contact %s\n", len(side), strings.Join(side, ", "))
	}

	// flywheel tuning: is it back to speed when each ball hits?
	println("flywheel at contact (target - speed; + = slow), by ball in the burst:")
	in := make([]int, len(shots))
	for i, r := range shots {
		n, err := strconv.Atoi(strings.TrimSpace(r["in_burst"]))
		if err != nil {
			return die("ball %s: in_burst is not a number: %s", r["ball"], pyRepr(r["in_burst"]))
		}
		in[i] = n
	}
	orders := slices.Clone(in)
	slices.Sort(orders)
	for _, k := range slices.Compact(orders) {
		var gaps []float64
		var group []row
		for i, r := range shots {
			if in[i] == k && finiteS(r["target_minus_speed"]) {
				g, _ := num(r, "target_minus_speed")
				gaps = append(gaps, g)
				group = append(group, r)
			}
		}
		if len(group) == 0 {
			continue
		}
		_, worst := minMax(gaps)
		printf("  ball %d: %2d balls, slow by %s median (worst %s), %s\n", k, len(group), fp(median(gaps), 0), fp(worst, 0), tally(group))
	}
	var short, good []float64
	for _, r := range shots {
		if !finiteS(r["target_minus_speed"]) {
			continue
		}
		g, _ := num(r, "target_minus_speed")
		switch r["outcome"] {
		case "short":
			short = append(short, g)
		case "score":
			good = append(good, g)
		}
	}
	if len(short) > 0 && len(good) > 0 && median(short)-median(good) > 0.5*w {
		printf("  -> short balls hit the wheel %s ticks/s slower than scoring ones: that is the flywheel not recovering, not the table.\n", ff(median(short)-median(good), 0))
		println("     Small steps: FLYWHEEL_PRE_KICK_VOLTS +0.3 V (pushes just before each ball), or a tighter SHOT_GATE_HOLD_BAND, or longer FLYWHEEL_BALL_INTERVAL feed spacing.")
	}
	return nil
}

const (
	minBalls  = 8
	minMisses = 2    // short or long, by their conf
	minGain   = 0.02 // more balls in, or the table stays
	minSure   = 0.9
)

type fitKnobs struct {
	w, sigma, spread, trust, priorOffset, priorSlope, maxStep, minChange float64
}

// log chance of this ball's outcome, added on for every center (A offset, B slope) of the grid
func addBall(ll, A, B []float64, b fitBall, at, dd, g float64, k fitKnobs) {
	shaped := finite(b.slow) && finite(b.fast)
	slow, fast := 1-g*b.slow, 1+g*b.fast
	slopes := make([]float64, len(B))
	for bi, bv := range B {
		slopes[bi] = bv * dd
	}
	floor := math.Log(1e-12)
	for ai, av := range A {
		row := ll[ai*len(B) : (ai+1)*len(B)]
		for bi, s := range slopes {
			c := at + av + s
			low, high := c-k.w, c+k.w
			if shaped {
				low, high = c*slow, c*fast
			}
			var p float64
			switch b.out {
			case "short":
				p = phi((low - b.v) / k.sigma)
			case "long":
				p = phi((b.v - high) / k.sigma)
			default:
				below, above := phi((low-b.v)/k.sigma), phi((b.v-high)/k.sigma)
				if p = 1 - below - above; b.out == "rim" {
					p = below + above + 0.3*p
				}
			}
			switch {
			case p <= 1e-12:
				row[bi] += b.wt * floor
			case p != 1:
				row[bi] += b.wt * math.Log(p)
			}
		}
	}
}

func fitTable(apply bool, names []string, used []fitBall, table flyTable, line func(float64) float64, gains []float64, k fitKnobs) error {
	n := len(used)
	d, v, wt := make([]float64, n), make([]float64, n), make([]float64, n)
	prod := make([]float64, n)
	for i, b := range used {
		d[i], v[i], wt[i] = b.d, b.v, b.wt
		prod[i] = b.d * b.wt
	}
	total := pairwiseSum(wt)
	if total == 0 {
		return die("every ball in the fit has confidence 0")
	}
	dm := pairwiseSum(prod) / total
	atLine := make([]float64, n)
	for i := range d {
		atLine[i] = line(d[i])
	}
	A, B := arange(-80, 80.01, 0.5), arange(-4, 4.001, 0.05)
	size := len(A) * len(B)
	edges := func(c, g float64, i int) (float64, float64) {
		b := used[i]
		if finite(b.slow) && finite(b.fast) {
			return c * (1 - g*b.slow), c * (1 + g*b.fast)
		}
		return c - k.w, c + k.w
	}
	posts := make([][]float64, len(gains))
	evidence := make([]float64, len(gains))
	parallel(len(gains), func(from, to int) {
		for gi := from; gi < to; gi++ {
			g := gains[gi]
			ll := make([]float64, size)
			for ai, av := range A {
				for bi, bv := range B {
					qa, qb := av/k.priorOffset, bv/k.priorSlope
					ll[ai*len(B)+bi] = -0.5*(qa*qa) - 0.5*(qb*qb)
				}
			}
			for i := range used {
				addBall(ll, A, B, used[i], atLine[i], d[i]-dm, g, k)
			}
			_, top := minMax(ll)
			for i := range ll {
				ll[i] = math.Exp(ll[i] - top)
			}
			sum := pairwiseSum(ll)
			evidence[gi] = top + math.Log(sum)
			for i := range ll {
				ll[i] /= sum
			}
			posts[gi] = ll
		}
	})
	if hasNaN(evidence) {
		return die("the fit has no answer (not a number): check the balls' conf and --sigma, --prior-offset, --prior-slope")
	}
	_, best := minMax(evidence)
	gw := make([]float64, len(gains))
	for i := range gw {
		gw[i] = math.Exp(evidence[i] - best)
	}
	sw := pairwiseSum(gw)
	for i := range gw {
		gw[i] /= sw
	}
	post := make([]float64, size)
	for gi, p := range posts {
		for i := range post {
			post[i] += gw[gi] * p[i]
		}
	}
	tmp := make([]float64, size)
	weighted := func(p []float64, byB bool) float64 {
		for i := range p {
			x := A[i/len(B)]
			if byB {
				x = B[i%len(B)]
			}
			tmp[i] = p[i] * x
		}
		return pairwiseSum(tmp)
	}
	ma, mb := weighted(post, false), weighted(post, true)
	cdf := make([]float64, len(A))
	run := 0.0
	for ai := range A {
		run += pairwiseSum(post[ai*len(B) : (ai+1)*len(B)])
		cdf[ai] = run
	}
	lo := A[min(searchLeft(cdf, 0.1), len(A)-1)]
	hi := A[min(searchLeft(cdf, 0.9), len(A)-1)]
	dlo, dhi := minMax(d)
	printf("balls in the fit: %d (score/short/long/rim), distances %s-%s in, middle %s\n", n, ff(dlo, 1), ff(dhi, 1), ff(dm, 1))
	if len(gains) > 1 {
		printf("the speed that hits the aim point, from the table at %s in, by exit gain (how well it explains the balls):\n", ff(dm, 1))
		for gi, g := range gains {
			if math.Abs(math.RoundToEven(g/0.1)*0.1-g) < 1e-6 {
				printf("  gain %s: %6s (weight %s)\n", ff(g, 1), fp(weighted(posts[gi], false), 1), ff(gw[gi], 2))
			}
		}
	}
	printf("the speed that hits the aim point is %s ticks/s from the table at %s in (80%%: %s..%s), and changes %s ticks/s per inch more than the table\n",
		fp(ma, 1), ff(dm, 1), fp(lo, 0), fp(hi, 0), fp(mb, 2))

	// the table that scores most often over balls like these, every gain and center the balls allow, with the new controller's
	// spread; it never leaves the speeds seen to score near each distance by more than --trust (nothing says what's past them)
	const samples = 600
	rng := newRNG(1)
	gainCDF := choiceCDF(gw)
	gpick := make([]int, samples)
	for i := range gpick {
		gpick[i] = min(searchRight(gainCDF, rng.float()), len(gains)-1)
	}
	cdfs := make([][]float64, len(gains))
	sa, sb, sg := make([]float64, samples), make([]float64, samples), make([]float64, samples)
	for s, gi := range gpick {
		if cdfs[gi] == nil {
			cdfs[gi] = choiceCDF(posts[gi])
		}
		pick := min(searchRight(cdfs[gi], rng.float()), size-1)
		sa[s], sb[s], sg[s] = A[pick/len(B)], B[pick%len(B)], gains[gi]
	}
	lows, highs := make([]float64, samples*n), make([]float64, samples*n)
	for s := 0; s < samples; s++ {
		for i := range used {
			c := atLine[i] + sa[s] + sb[s]*(d[i]-dm)
			lows[s*n+i], highs[s*n+i] = edges(c, sg[s], i)
		}
	}
	type bound struct{ d, lo, hi float64 }
	var scored []int
	for i, b := range used {
		if b.out == "score" && b.wt >= 0.5 {
			scored = append(scored, i)
		}
	}
	var bounds []bound
	for _, i := range scored {
		var near []float64
		for _, j := range scored {
			if math.Abs(d[j]-d[i]) <= 3 {
				near = append(near, v[j])
			}
		}
		nlo, nhi := minMax(near)
		bounds = append(bounds, bound{d[i], nlo - k.trust, nhi + k.trust})
	}
	// a table is never pulled to the balls that scored: they show what goes in, not what doesn't
	between := func(x, now, lo, hi float64) bool { return min(now, lo) <= x && x <= max(now, hi) }
	chance := func(ta, tb float64, buf []float64) float64 {
		for i := range used {
			t := atLine[i] + ta + tb*(d[i]-dm)
			for s := 0; s < samples; s++ {
				buf[s*n+i] = phi((highs[s*n+i]-t)/k.spread) - phi((lows[s*n+i]-t)/k.spread)
			}
		}
		return pairwiseSum(buf) / float64(len(buf))
	}
	allowed := func(ta, tb float64) bool {
		for _, b := range bounds {
			x := line(b.d) + ta + tb*(b.d-dm)
			if !between(x, line(b.d), b.lo, b.hi) {
				return false
			}
		}
		return true
	}
	type cand struct{ ta, tb, p float64 }
	var cands []cand
	if !(k.maxStep <= 1000) {
		return die("--max-step is far too big")
	}
	for _, tb := range arange(-1.5, 1.501, 0.1) {
		for _, ta := range arange(-k.maxStep, k.maxStep+0.01, 1.0) {
			if allowed(ta, tb) {
				cands = append(cands, cand{ta: ta, tb: tb})
			}
		}
	}
	parallel(len(cands), func(from, to int) {
		buf := make([]float64, samples*n)
		for i := from; i < to; i++ {
			cands[i].p = chance(cands[i].ta, cands[i].tb, buf)
		}
	})
	nowBuf := make([]float64, samples*n)
	now := chance(0, 0, nowBuf)
	top := cand{p: now}
	for i, c := range cands {
		if i == 0 || c.p > top.p {
			top = c
		}
	}
	p, ta, tb := top.p, top.ta, top.tb
	if math.IsNaN(p) || math.IsNaN(now) {
		return die("the chance to score is not a number: check --spread, --trust")
	}
	printf("chance a ball like these scores (spread %s ticks/s): table now %s, best table %s (%s at %s in, %s/in)\n",
		ff(k.spread, 0), ff(now, 3), ff(p, 3), fp(ta, 0), ff(dm, 1), fp(tb, 2))
	change := func(x float64) float64 {
		return max(-k.maxStep, min(k.maxStep, ta+tb*(x-dm))) * seenNear(x, d)
	}
	moved := 0.0
	for _, x := range append(slices.Clone(table.distances), d...) {
		moved = max(moved, math.Abs(change(x)))
	}
	missed := 0.0
	for _, b := range used {
		if b.out == "short" || b.out == "long" {
			missed += b.wt
		}
	}
	// over how many of the worlds the balls allow the new table is the better one
	surer := 0
	bestBuf := make([]float64, samples*n)
	chance(ta, tb, bestBuf)
	for s := range samples {
		if pairwiseSum(bestBuf[s*n:(s+1)*n]) > pairwiseSum(nowBuf[s*n:(s+1)*n]) {
			surer++
		}
	}
	sure := float64(surer) / samples
	stay := ""
	switch {
	case n < minBalls:
		stay = "too few balls (" + strconv.Itoa(n) + ", " + strconv.Itoa(minBalls) + " needed)"
	case missed < minMisses:
		stay = "the balls went in: a table that scores isn't moved"
	case p-now < minGain:
		stay = "it would score only " + ff(100*(p-now), 1) + "% more"
	case sure < minSure:
		stay = "only " + ff(100*sure, 0) + "% sure it's the better one"
	case moved < k.minChange:
		stay = "the change is only " + ff(moved, 1) + " ticks/s"
	}
	newTable := table
	if stay == "" {
		var err error
		if newTable, err = table.changed(change); err != nil {
			return err
		}
	}
	next, was := newTable.velocities, table.velocities
	if len(next) != len(was) {
		printf("proposed FLYWHEEL_DISTANCES: %s  (%d points, so that only the distances with balls change)\n", reprList(newTable.distances), len(next))
	}
	printf("proposed FLYWHEEL_VELOCITIES: %s  (was %s)\n", intList(next), intList(was))
	poly, err := newTable.poly()
	if err != nil {
		return err
	}
	var runs []string
	for _, x := range []float64{38, 42, 46, 50, 54, 58} {
		runs = append(runs, ff(x, 0)+" in "+ff(poly(x), 0))
	}
	var far []float64
	for _, x := range table.distances {
		if seenNear(x, d) == 0 { // exact ok: no ball near it
			far = append(far, x)
		}
	}
	printf("  runs as: %s\n", strings.Join(runs, ", "))
	if len(far) > 0 {
		printf("  nobody shot near %s in: they stay\n", reprList(far))
	}
	if stay != "" {
		println("  no change:", stay)
	} else if apply {
		if err := applyTable(newTable); err != nil {
			return err
		}
		changes := filepath.Join(reviews(), "CHANGES.md")
		line := "- " + time.Now().Format("2006-01-02") + ", from " + strings.Join(names, ", ") + " (" + strconv.Itoa(n) + " balls, " + ff(dlo, 1) + "-" + ff(dhi, 1) + " in): FLYWHEEL_VELOCITIES " +
			intList(was) + " -> " + intList(next) + " (aim-point speed " + fp(ma, 1) + " ticks/s at " + ff(dm, 1) + " in, 80% " + fp(lo, 0) + ".." + fp(hi, 0) + ", slope " + fp(mb, 2) + "/in; " +
			"exit gain " + ff(gains[0], 2) + ".." + ff(gains[len(gains)-1], 2) + "; chance to score " + ff(now, 3) + " -> " + ff(p, 3) + ")\n"
		if err := appendText(changes, line); err != nil {
			return err
		}
		println("wrote", shooterPath(), "and", changes)
	}
	return nil
}

var (
	runStamp = regexp.MustCompile(`^\d{8}-\d{6}`)
	shotTune = regexp.MustCompile(`FLYWHEEL_SHOT_TUNE = "([^"]*)"`)
)

// the Shot Tuner run the table came from
func shotTuneInCode() string {
	src, err := os.ReadFile(constants("TunedConstants.java"))
	if err != nil {
		return ""
	}
	if m := shotTune.FindSubmatch(src); m != nil {
		return string(m[1])
	}
	return ""
}

// a Shot Tuner run that's pulled but not in the code yet
func tableWaiting() string {
	return tuningpull.Waiting(logdirs.FlywheelAgent(), "shots", shotTuneInCode())
}

// only the numbers between the brackets change: line endings stay what the file had
func applyTable(t flyTable) error {
	if run := tableWaiting(); run != "" {
		return die("Shot Tuner %s goes in with the next build and would replace this: build first, then fit again", run)
	}
	src, err := os.ReadFile(shooterPath())
	if err != nil {
		return err
	}
	out := string(src)
	for _, list := range []struct {
		name string
		v    []float64
	}{{"FLYWHEEL_DISTANCES", t.distances}, {"FLYWHEEL_VELOCITIES", t.velocities}} {
		body := make([]string, len(list.v))
		for i, x := range list.v {
			body[i] = ff(x, 1)
		}
		m := regexp.MustCompile(list.name + `\s*=\s*new ArrayList<>\(Arrays\.asList\(([^)]*)\)\)`).FindStringSubmatchIndex(out)
		if m == nil {
			return die("no %s in %s", list.name, shooterPath())
		}
		out = out[:m[2]] + strings.Join(body, ", ") + out[m[3]:]
	}
	return os.WriteFile(shooterPath(), []byte(out), 0o666)
}
