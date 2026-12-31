package main

import (
	"strconv"
	"strings"
	"sync"

	"biobuzz/gen/robot"
)

// constants a run didn't have yet: what the code of that day did
var turretBefore = map[string]float64{"PREDICT_SECONDS": 0, "PULSE_CUT_SHARE": 0, "PULSE_ENTRY_DEGREES": 8, "FEED_LEAD_MIN_DEGREES_PER_SECOND": 0, "PULSE_MAX_SCALE": 1, "PULSE_NOISE_DEGREES": 0}

var turretConstants sync.Mutex

// today's controller with the constants the run had: comparing today's constants with an old run's motion says nothing about the Sim
func controllerOf(r *rec) *robot.TurretController {
	turretConstants.Lock()
	defer turretConstants.Unlock()
	for name, v := range robot.Vars {
		key, ours := strings.CutPrefix(name, "TurretConstants.TURRET_")
		if !ours {
			continue
		}
		s := strings.TrimSpace(r.meta.Get(name, ""))
		x, err := strconv.ParseFloat(s, 64)
		if b, ok := turretBefore[key]; ok && s == "" {
			x, err = b, nil
		}
		was := v.Get()
		switch was.(type) {
		case float64:
			if err == nil && v.Set(x) == nil {
				defer v.Set(was)
			}
		case bool:
			if (s == "true" || s == "false") && v.Set(s == "true") == nil {
				defer v.Set(was)
			}
		}
	}
	c := robot.NewTurretController()
	c.ApplyConstants(r.tpd)
	//Shooter turns the controller's own rate lead off while the stick lead is on (TurretBase.rateLeadOff), in TeleOp only
	if r.meta.Get("TurretConstants.TURRET_STICK_LEAD", "") == "true" && r.meta.Get("TurretConstants.TURRET_STICK_LEAD_KEEPS_RATE_LEAD", "") != "true" && strings.Contains(r.name, "TeleOp") {
		c.FeedLead = 0
	}
	return c
}

func spinAccel(r *rec) []float64 {
	t, w := r.c["time.t"], r.c["pose.omega"]
	out := make([]float64, len(t))
	for k := 1; k < len(w)-1; k++ {
		if finite(w[k-1], w[k+1]) && t[k+1] > t[k-1] {
			out[k] = (w[k+1] - w[k-1]) / (t[k+1] - t[k-1])
		}
	}
	return out
}
