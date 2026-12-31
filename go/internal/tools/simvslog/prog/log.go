package main

import (
	"hash/fnv"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"biobuzz/internal/logdirs"
	"biobuzz/internal/robotlog"
)

const firstComp = "20280612-111108" // LM3 (USTXCEGDM3), its first auto

type rec struct {
	name string
	rows int
	c    map[string][]float64
	meta *robotlog.Meta
	tpd  float64
}

var wanted = []string{"time.t", "loop.loop_ms", "power.battery_v", "power.current_a",
	"pose.x", "pose.y", "pose.heading", "pose.vx", "pose.vy", "pose.omega",
	"turret.sent_time", "turret.target", "turret.position", "turret.raw_velocity", "turret.target_velocity", "turret.volts", "turret.encoder_frozen",
	"flywheel.velocity", "flywheel.raw_velocity", "flywheel.power", "flywheel.volts", "flywheel.contacts", "flywheel.contact_ago", "flywheel.target", "flywheel.feeding",
	"intake_motor.velocity", "intake_motor.power", "fiarm.servo",
	"blocker.clear", "shooter.relocalizations", "shooter.locked",
	"drive.cmd_forward", "drive.cmd_strafe", "drive.cmd_turn", "drive.wheel_lf", "drive.wheel_rf", "drive.wheel_lb", "drive.wheel_rb"}

func load(name string) (*rec, error) {
	r, err := robotlog.Open(filepath.Join(logdirs.Runs(), name))
	if err != nil {
		return nil, err
	}
	m, err := r.Meta()
	if err != nil {
		return nil, err
	}
	out := &rec{name: name, rows: r.Rows, c: map[string][]float64{}, meta: m, tpd: 44.4444}
	for _, w := range wanted {
		if c := r.Col(w); c != nil {
			out.c[w] = c
		}
	}
	if v, err := strconv.ParseFloat(strings.TrimSpace(m.Get("turret_ticks_per_degree", "")), 64); err == nil && v > 0 {
		out.tpd = v
	}
	return out, nil
}

func (r *rec) has(names ...string) bool {
	for _, n := range names {
		if r.c[n] == nil {
			return false
		}
	}
	return true
}

func (r *rec) constant(name string, def float64) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(r.meta.Get(name, "")), 64)
	if err != nil {
		return def
	}
	return v
}

// about a third of the runs is only for checking. By the name alone, so a new log never moves an old one
func held(name string) bool {
	h := fnv.New32a()
	h.Write([]byte(name))
	return h.Sum32()%3 == 0
}

func twoMotors(name string) bool { return name >= "20280629" }

// the first row of each clean stretch: no pose write, no hole in the log
func (r *rec) stretches() [][2]int {
	t, x, y, h := r.c["time.t"], r.c["pose.x"], r.c["pose.y"], r.c["pose.heading"]
	var out [][2]int
	from := 0
	for i := 1; i <= r.rows; i++ {
		ok := i < r.rows
		if ok {
			dt := t[i] - t[i-1]
			ok = dt > 0 && dt < 0.2 && math.Hypot(x[i]-x[i-1], y[i]-y[i-1]) < 2.5+110*dt && math.Abs(h[i]-h[i-1]) < 12+700*dt && finite(x[i], y[i], h[i])
		}
		if !ok {
			if i-from > 20 {
				out = append(out, [2]int{from, i})
			}
			from = i
		}
	}
	return out
}

func finite(v ...float64) bool {
	for _, x := range v {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return false
		}
	}
	return true
}
