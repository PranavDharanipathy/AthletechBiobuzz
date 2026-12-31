package autoclearance

import (
	"fmt"
	"io"
	"math"
	"strings"

	"biobuzz/internal/tools/fieldgeometry/py"
)

type path struct {
	from, controls, to string // controls "" = a line
	front              float64
	touch              bool
	cap                float64 // 0 = none
}

type closest struct {
	d  float64
	at string
}

func check(w io.Writer, name string, p0 pose, ctrl *[2]point, p1 pose, front float64, touch, leaves, under bool, extra []obstacle) (length, turned float64, flag string) {
	under = under && touch
	n := max(2, int(py.Hypot(p1[0]-p0[0], p1[1]-p0[1])/0.25))
	worst := closest{d: math.Inf(1)}
	// the partners' tiles are already a 6 in buffer from a partner robot (18 in max, tile 24): 1 in from them, not the turn drift
	worstTile := closest{d: math.Inf(1)}
	var last point
	dh := turn(p0[2], p1[2])
	for k := range n + 1 {
		t := float64(k) / float64(n)
		var xy point
		if ctrl != nil {
			xy = bezier(p0, *ctrl, p1, t)
		} else {
			xy = point{p0[0] + float64(t*(p1[0]-p0[0])), p0[1] + float64(t*(p1[1]-p0[1]))}
		}
		if k > 0 {
			length += py.Hypot(xy[0]-last[0], xy[1]-last[1])
		}
		last = xy
		// a touch path aims ~1 in past the contact: the first 2.5 in are the robot backing off what it touched
		if leaves && length < 2.5 {
			continue
		}
		rect := outline(xy[0], xy[1], p0[2]+float64(t*dh), front)
		off := math.Inf(1)
		for _, p := range rect {
			off = math.Min(off, min(p[0]-wall, 144-wall-p[0], p[1]-wall, 144-wall-p[1]))
		}
		if off < worst.d {
			worst = closest{off, fmt.Sprintf("wall at t %.2f", t)}
		}
		for _, o := range obstacles {
			// FIArm down: its bar slides under the FLOWERS on purpose; walls and HIVE legs still count
			if under && strings.Contains(o.name, "FLOWER") {
				continue
			}
			if c := clearance(rect, o.poly); c < worst.d {
				worst = closest{c, fmt.Sprintf("%s at t %.2f", o.name, t)}
			}
		}
		for _, o := range extra {
			if c := clearance(rect, o.poly); c < worstTile.d {
				worstTile = closest{c, fmt.Sprintf("%s at t %.2f", o.name, t)}
			}
		}
	}
	need := 1.0 + turnDriftPerDegPerIn*math.Abs(dh)/math.Max(length, 1e-9)
	switch {
	case touch:
		flag = "touch"
	case worst.d >= need:
		flag = "OK"
	case worst.d > 0:
		flag = "TIGHT"
	default:
		flag = "HIT"
	}
	tiles := ""
	if extra != nil {
		tiles = fmt.Sprintf(", partners' tiles %s (%s)", py.F("%.2f", worstTile.d), worstTile.at)
		if !touch && worstTile.d < 1.0 {
			flag = "HIT"
			if worstTile.d > 0 {
				flag = "TIGHT"
			}
		}
	}
	fmt.Fprintf(w, "  %-34s %5.1f in, turns %+4.0f deg, closest %s in (%s), needs %.1f%s  %s\n", name, length, dh, py.F("%5.2f", worst.d), worst.at, need, tiles, flag)
	return length, math.Abs(dh), flag
}

func moveTime(length, dh, cap float64) float64 {
	v := float64(maxSpeed)
	if cap != 0 {
		v = math.Min(maxSpeed, cap)
	}
	ramp := v * v / accel
	var t float64
	if length > ramp {
		t = 2*v/accel + (length-ramp)/v
	} else {
		var a float64 = accel
		t = 2 * math.Sqrt(length/a)
	}
	return math.Max(t, dh/turnRate)
}
