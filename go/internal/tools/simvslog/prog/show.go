package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"biobuzz/sim"
)

// --show turret:131859:12.5  the rows round a moment, robot and Sim side by side
func show(recs []*rec, what string) {
	p := strings.Split(what, ":")
	if len(p) != 3 {
		fail("--show turret|drive|speeds:<run>:<seconds>")
	}
	at, err := strconv.ParseFloat(p[2], 64)
	if err != nil {
		fail("--show: %v", err)
	}
	for _, r := range recs {
		if !strings.Contains(r.name, p[1]) {
			continue
		}
		t := r.c["time.t"]
		i := 0
		for i < len(t)-1 && t[i] < at {
			i++
		}
		e := i
		for e < len(t)-1 && t[e] < at+1 {
			e++
		}
		fmt.Println(r.name)
		if l := turretOf(r); p[0] == "speeds" && l != nil {
			fmt.Printf("%8s %8s %7s %8s %8s %7s %8s\n", "t", "position", "volts", "deg/s", "Sim", "share", "battery")
			(&table{}).steadySpeed(l, plantTurret(), func(k int, volts, speed, simmed float64) {
				fmt.Printf("%8.2f %8.1f %7.2f %8.0f %8.0f %6.0f%% %8.1f\n", t[k], l.pos[k], volts, speed, simmed, 100*speed/math.Max(20, simmed), r.c["power.battery_v"][k])
			})
		}
		if l := turretOf(r); p[0] == "turret" && l != nil {
			plant := plantTurret()
			fmt.Printf("%8s %8s %8s %8s %7s %8s %8s\n", "t", "position", "Sim", "target", "volts", "deg/s", "robot w")
			for k := i; k <= e; k++ {
				_, s := l.open(plant, i, max(k, i), i)
				w := math.NaN()
				if r.has("pose.omega") {
					w = r.c["pose.omega"][k]
				}
				fmt.Printf("%8.3f %8.1f %8.1f %8.1f %7.2f %8.1f %8.1f\n", t[k], l.pos[k], s, l.target[k], l.volts[k], l.w[k], w)
			}
		}
		if d := driveOf(r); p[0] == "drive" && d != nil {
			rows := map[int]driveEnd{i: {vf: d.vf[i], vl: d.vl[i], w: d.w[i]}}
			d.replay(params().Drive(), sim.MeasuredPlant_get("drive.commandDelay"), i, e, func(k int, s driveEnd) { rows[k] = s })
			fmt.Printf("%8s | %6s %6s %6s | %7s %7s | %7s %7s | %7s %7s | %5s\n", "t", "fwd", "left", "turn", "in/s", "Sim", "left", "Sim", "deg/s", "Sim", "V")
			for k := i; k <= e; k++ {
				s := rows[k]
				fmt.Printf("%8.3f | %6.2f %6.2f %6.2f | %7.1f %7.1f | %7.1f %7.1f | %7.0f %7.0f | %5.1f\n", t[k], d.fwd[k], d.lat[k], d.tn[k], d.vf[k], s.vf, d.vl[k], s.vl, d.w[k]*180/math.Pi, s.w*180/math.Pi, d.volts[k])
			}
		}
	}
}

type bad struct {
	run  string
	at   float64
	what string
	off  float64
}
