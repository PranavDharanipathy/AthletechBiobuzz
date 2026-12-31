package main

import (
	"math"

	"biobuzz/sim"
)

const poseSys = "POSE DRIFT, the Sim's odometry on the driven path"

var corners = [2][2]float64{{134.93, 134.47}, {144 - 134.93, 134.47}}

// between two relocalizations in the GARDEN corner the pose is only the pods': how far a relocalization moved it, after the code's
// pod skew is taken out, against the Sim's odometry model on the same path (bb pod-skew finds the same stretches)
func (t *table) drift(r *rec, p *sim.OdometryErrorModel_Params, leftPerForward, forwardPerLeft float64) {
	if !r.has("time.t", "pose.x", "pose.y", "pose.heading", "shooter.relocalizations") {
		return
	}
	tm, x, y, h, n := r.c["time.t"], r.c["pose.x"], r.c["pose.y"], r.c["pose.heading"], r.c["shooter.relocalizations"]
	leftPerForward -= r.constant("DrivetrainConstants.POD_LEFT_PER_FORWARD", 0)
	forwardPerLeft -= r.constant("DrivetrainConstants.POD_FORWARD_PER_LEFT", 0)
	var ks []int
	for k := 1; k < r.rows; k++ {
		if n[k] > n[k-1] {
			ks = append(ks, k)
		}
	}
next:
	for q := 1; q < len(ks); q++ {
		a, b := ks[q-1]+4, ks[q]-1
		if b <= a || tm[b]-tm[a] < 15 {
			continue
		}
		type step struct{ f, l, w, dt, m float64 }
		var path []step
		fix := [2]float64{}
		for j := a; j < b; j++ {
			dx, dy, dt := x[j+1]-x[j], y[j+1]-y[j], tm[j+1]-tm[j]
			if !finite(dx, dy) || math.Hypot(dx, dy) > 4+110*math.Max(dt, 0.02) {
				continue next
			}
			m := (h[j+1] + h[j]) / 2 * math.Pi / 180
			s, c := math.Sin(m), math.Cos(m)
			f, l := dx*c+dy*s, -dx*s+dy*c
			// what the code's correction would have added
			ef, el := l*forwardPerLeft, f*leftPerForward
			fix[0] += ef*c - el*s
			fix[1] += ef*s + el*c
			path = append(path, step{f / inch, l / inch, (h[j+1] - h[j]) * math.Pi / 180, dt, m})
		}
		after := min(r.rows-1, ks[q]+2)
		spot := corners[0]
		if math.Hypot(x[after]-corners[1][0], y[after]-corners[1][1]) < math.Hypot(x[after]-spot[0], y[after]-spot[1]) {
			spot = corners[1]
		}
		ex, ey := spot[0]-x[b]-fix[0], spot[1]-y[b]-fix[1]
		if math.Hypot(x[after]-spot[0], y[after]-spot[1]) > 6 || math.Hypot(spot[0]-x[b], spot[1]-y[b]) > 16 {
			continue
		}
		var off []float64
		for seed := range int64(60) {
			o := sim.NewOdometryErrorModel(p, sim.NewRng(seed+1), 0, 0, path[0].m)
			tx, ty, th := 0.0, 0.0, path[0].m
			for _, s := range path {
				o.Step(s.f, s.l, s.w, s.dt, tx, ty, th)
				mid := th + s.w/2
				tx += s.f*math.Cos(mid) - s.l*math.Sin(mid)
				ty += s.f*math.Sin(mid) + s.l*math.Cos(mid)
				th += s.w
			}
			off = append(off, math.Hypot(o.EstX()-tx, o.EstY()-ty)*inch)
		}
		t.pair(r.name, poseSys, "off after 15+ s (skew taken out)", "in", math.Hypot(ex, ey), median(off))
	}
}

// the robot turning in place, how far off its turning center the pose is. Closes over a full turn, so it may be real and no drift
func (t *table) turning(r *rec) {
	if !r.has("time.t", "pose.vx", "pose.vy", "pose.omega", "pose.heading", "drive.cmd_forward", "drive.cmd_strafe") {
		return
	}
	var fw, lf []float64
	for i := range r.rows {
		w := r.c["pose.omega"][i] * math.Pi / 180
		if math.Abs(w) < 1.5 || math.Abs(r.c["drive.cmd_forward"][i])+math.Abs(r.c["drive.cmd_strafe"][i]) > 0.02 || i < 15 {
			continue
		}
		quiet := true
		for k := i - 15; k < i; k++ {
			quiet = quiet && math.Abs(r.c["drive.cmd_forward"][k])+math.Abs(r.c["drive.cmd_strafe"][k]) < 0.02
		}
		if !quiet {
			continue
		}
		h := r.c["pose.heading"][i] * math.Pi / 180
		c, s := math.Cos(h), math.Sin(h)
		vx, vy := r.c["pose.vx"][i], r.c["pose.vy"][i]
		fw = append(fw, (c*vx+s*vy)/w)
		lf = append(lf, (-s*vx+c*vy)/w)
	}
	if len(fw) < 60 {
		return
	}
	t.pair(r.name, poseSys, "turning in place moves the pose", "in/rad", math.Hypot(median(fw), median(lf)), 0)
}
