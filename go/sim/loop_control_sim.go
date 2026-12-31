package sim

import (
	"math"

	"biobuzz/jrt"
)

const LoopControlSim_PHYSICS_DT float64 = 0.0005

type LoopControlSim_StepResult struct {
	SettleS, Overshoot, EndError float64
}

func NewLoopControlSim_StepResult(settleS, overshoot, endError float64) *LoopControlSim_StepResult {
	return &LoopControlSim_StepResult{SettleS: settleS, Overshoot: overshoot, EndError: endError}
}

type LoopControlSim_Gains struct {
	Kp, Kd float64
	Tuned  bool
}

func NewLoopControlSim_Gains(kp, kd float64, tuned bool) *LoopControlSim_Gains {
	return &LoopControlSim_Gains{Kp: kp, Kd: kd, Tuned: tuned}
}

type LoopControlSim_HeldSensor struct {
	Period     float64
	Next, A, B float64
}

func NewLoopControlSim_HeldSensor(hz float64, rng *Rng) *LoopControlSim_HeldSensor {
	h := &LoopControlSim_HeldSensor{Period: either(hz > 0 && jrt.Double_isFinite(hz), 1/hz, 0)}
	if h.Period > 0 {
		h.Next = rng.Uniform() * h.Period
	} else {
		h.Next = jrt.Double_POSITIVE_INFINITY
	}
	return h
}

type LoopControlSim_DriveRun struct {
	D       *MecanumDrive
	Battery *Battery
	OtherA  float64
	Sensor  *LoopControlSim_HeldSensor
	Turn    bool
	T       float64
	History *jrt.List[[]float64]
}

func NewLoopControlSim_DriveRun(d *MecanumDrive, battery *Battery, otherA float64, sensor *LoopControlSim_HeldSensor, turn bool) *LoopControlSim_DriveRun {
	return &LoopControlSim_DriveRun{History: jrt.NewArrayList[[]float64](), D: d, Battery: battery, OtherA: otherA, Sensor: sensor, Turn: turn}
}

func (dr *LoopControlSim_DriveRun) Pos() float64 {
	if dr.Turn {
		return dr.D.Heading()
	}
	return dr.D.X()
}

func (dr *LoopControlSim_DriveRun) Vel() float64 {
	if dr.Turn {
		return dr.D.Omega()
	}
	return dr.D.Vx()
}

func (dr *LoopControlSim_DriveRun) AdvanceTo(tEnd float64) {
	for dr.T < tEnd-1e-12 {
		stop := fmin(tEnd, dr.T+LoopControlSim_PHYSICS_DT)
		if dr.Sensor.Next < stop {
			stop = fmax(dr.T+1e-9, dr.Sensor.Next)
		}
		dr.D.Step(stop-dr.T, dr.Battery, dr.OtherA)
		dr.T = stop
		if dr.T >= dr.Sensor.Next-1e-12 {
			dr.Sensor.A = dr.Pos()
			dr.Sensor.B = dr.Vel()
			dr.Sensor.Next += dr.Sensor.Period
		}
		dr.History.Add([]float64{dr.T, dr.Pos()})
	}
}

func LoopControlSim_step(p *MecanumDrive_Params, bat func() *Battery, otherA float64, loop *LoopTimingModel, kp, kd, sensorHz float64, turn bool, target, tolerance, durationS float64, rng *Rng) *LoopControlSim_StepResult {
	d := NewMecanumDrive(p)
	d.Reset(0, 0, 0)
	held := jrt.Double_isFinite(sensorHz) && sensorHz > 0
	s := NewLoopControlSim_HeldSensor(either(held, sensorHz, 0), rng)
	run := NewLoopControlSim_DriveRun(d, bat(), otherA, s, turn)
	u := 0.0
	for run.T < durationS {
		l := loop.Next(rng)
		t0 := run.T
		run.AdvanceTo(t0 + l.SenseMs/1000)
		var meas float64
		if held {
			meas = s.A
		} else {
			meas = run.Pos()
		}
		var rate float64
		if held {
			rate = s.B
		} else {
			rate = run.Vel()
		}
		cmd := kp*(target-meas) - kd*rate
		u = fmax(-1, fmin(1, cmd))
		run.AdvanceTo(t0 + l.ActMs/1000)
		if turn {
			d.Drive(0, 0, u)
		} else {
			d.Drive(u, 0, 0)
		}
		run.AdvanceTo(t0 + l.PeriodMs/1000)
	}
	return LoopControlSim_metrics(run.History, target, tolerance, durationS)
}

func LoopControlSim_metrics(h *jrt.List[[]float64], target, tol, duration float64) *LoopControlSim_StepResult {
	lastOutside, over, sq, wsum := 0.0, 0.0, 0.0, 0.0
	sign, tailStart, prevT := jrt.Math_signum(target), duration-0.5, 0.0
	for i := range h.Size() {
		q := h.Get(i)
		err := q[1] - target
		if math.Abs(err) > tol {
			lastOutside = q[0]
		}
		over = fmax(over, sign*err)
		dt := q[0] - prevT
		if q[0] > tailStart {
			sq += err * err * dt
			wsum += dt
		}
		prevT = q[0]
	}
	end := jrt.Double_NaN
	if wsum > 0 {
		end = math.Sqrt(sq / wsum)
	}
	settle := either(lastOutside >= duration-0.05, jrt.Double_NaN, lastOutside)
	return NewLoopControlSim_StepResult(settle, over, end)
}

func LoopControlSim_tune(p *MecanumDrive_Params, bat func() *Battery, otherA float64, turn bool, target, tol, sensorHz float64, rng *Rng) *LoopControlSim_Gains {
	fast := LoopTimingModel_synthetic(2, 0, 0.3, 0.3)
	var kps []float64
	if turn {
		kps = []float64{0.4, 0.7, 1.0, 1.5, 2.2, 3.0, 4.5, 6.5}
	} else {
		kps = []float64{0.8, 1.5, 2.5, 4, 6, 9, 13, 18}
	}
	var kds []float64
	if turn {
		kds = []float64{0, 0.03, 0.06, 0.1, 0.15, 0.22, 0.3}
	} else {
		kds = []float64{0, 0.15, 0.3, 0.5, 0.8, 1.2, 1.7}
	}
	best, bestKp, bestKd := jrt.Double_POSITIVE_INFINITY, kps[0], kds[0]
	fallback, fbKp, fbKd := jrt.Double_POSITIVE_INFINITY, kps[0], kds[0]
	for _, kp := range kps {
		for _, kd := range kds {
			r := LoopControlSim_step(p, bat, otherA, fast, kp, kd, sensorHz, turn, target, tol, 2.5, NewRng(7))
			if !jrt.Double_isFinite(r.SettleS) {
				continue
			}
			if r.Overshoot <= tol && r.SettleS < best {
				best = r.SettleS
				bestKp = kp
				bestKd = kd
			}
			if r.SettleS < fallback {
				fallback = r.SettleS
				fbKp = kp
				fbKd = kd
			}
		}
	}
	if jrt.Double_isFinite(best) {
		return NewLoopControlSim_Gains(bestKp, bestKd, true)
	}
	return NewLoopControlSim_Gains(fbKp, fbKd, true)
}

type LoopControlSim_FlywheelResult struct {
	Errors []float64
	BurstS float64
}

func NewLoopControlSim_FlywheelResult(errors []float64, burstS float64) *LoopControlSim_FlywheelResult {
	return &LoopControlSim_FlywheelResult{Errors: errors, BurstS: burstS}
}

func LoopControlSim_flywheelFeedErrors(fp *Flywheel_Params, targetRpm, readyTolRpm, feedIntervalS float64, balls int32, ballMassKg, exitRatio, lossFactor float64, bat func() *Battery, otherA float64, loop *LoopTimingModel, onHub bool, hubHz float64, rng *Rng) *LoopControlSim_FlywheelResult {
	f := NewFlywheel(fp)
	f.SetTargetRpm(targetRpm)
	b := bat()
	kp := fp.KpPerRpm()
	hubPeriod := either(onHub && hubHz > 0, 1/hubHz, 0)
	nextHub := jrt.Double_POSITIVE_INFINITY
	if hubPeriod > 0 {
		nextHub = rng.Uniform() * hubPeriod
	}
	t := []float64{0}
	advance := func(tEnd float64) {
		for t[0] < tEnd-1e-12 {
			stop := fmin(tEnd, t[0]+LoopControlSim_PHYSICS_DT)
			f.Step(stop-t[0], b, otherA)
			t[0] = stop
		}
	}
	errors := make([]float64, balls)
	var fired int32
	lastFeed, waitStart, firstFeed := jrt.Double_NEGATIVE_INFINITY, jrt.Double_NaN, jrt.Double_NaN
	spunUp := false
	inBand := 0.0
	maxT := 6 + float64(balls)*3.0
	f.SetManualDuty(0)
	for t[0] < maxT && fired < balls {
		l := loop.Next(rng)
		t0 := t[0]
		tEnd := t0 + l.PeriodMs/1000
		if onHub {
			for nextHub < tEnd {
				advance(nextHub)
				var busV float64
				if f.BusVolts() > 0 {
					busV = f.BusVolts()
				} else {
					busV = b.LastVolts()
				}
				f.SetManualDuty(fmax(0, fmin(1, f.FeedforwardDuty(busV)+kp*(targetRpm-f.Rpm()))))
				nextHub += hubPeriod
			}
		}
		advance(t0 + l.SenseMs/1000)
		measured := f.Rpm()
		ready := math.Abs(measured-targetRpm) <= readyTolRpm
		if !spunUp {
			inBand = either(ready, inBand+l.PeriodMs/1000, 0)
			if inBand >= 0.3 {
				spunUp = true
			}
		}
		var busV float64
		if f.BusVolts() > 0 {
			busV = f.BusVolts()
		} else {
			busV = b.LastVolts()
		}
		duty := fmax(0, fmin(1, f.FeedforwardDuty(busV)+kp*(targetRpm-measured)))
		advance(t0 + l.ActMs/1000)
		if !onHub {
			f.SetManualDuty(duty)
		}
		if spunUp {
			if waitStart != waitStart {
				waitStart = t[0]
			}
			timeUp := t[0]-waitStart > 3
			if (ready || timeUp) && t[0]-lastFeed >= feedIntervalS {
				if fired == 0 {
					firstFeed = t[0]
				}
				errors[fired] = f.Rpm() - targetRpm
				fired++
				f.Fire(ballMassKg, exitRatio, lossFactor)
				lastFeed = t[0]
				waitStart = jrt.Double_NaN
			}
		}
		advance(tEnd)
	}
	var v []float64
	if fired == balls {
		v = errors
	} else {
		v = jrt.Arrays_copyOf(errors, fired)
	}
	return NewLoopControlSim_FlywheelResult(v, either(fired > 1, lastFeed-firstFeed, jrt.Double_NaN))
}

func LoopControlSim_odometryErrorPerM(loop *LoopTimingModel, poseExponential bool, seconds float64, rng *Rng) float64 {
	v := 1.0
	phase := rng.Uniform() * 2 * jrt.Math_PI
	x, y, h := 0.0, 0.0, 0.0
	xr, yr := 0.0, 0.0
	ex, ey, eh := 0.0, 0.0, 0.0
	t, sAt, hAt, s := 0.0, 0.0, 0.0, 0.0
	fine := 0.0001
	for t < seconds {
		l := loop.Next(rng)
		tEnd := t + l.PeriodMs/1000
		tSense := t + l.SenseMs/1000
		for t < tSense-1e-12 {
			dt := fmin(fine, tSense-t)
			w := 2.0 * jrt.Math_sin(2*jrt.Math_PI*(t+dt/2)/1.7+phase)
			mid := h + w*dt/2
			x += v * dt * jrt.Math_cos(mid)
			y += v * dt * jrt.Math_sin(mid)
			h += w * dt
			s += v * dt
			t += dt
		}
		ds, dh := s-sAt, h-hAt
		if poseExponential && math.Abs(dh) > 1e-9 {
			ex += ds / dh * (jrt.Math_sin(eh+dh) - jrt.Math_sin(eh))
			ey += ds / dh * (jrt.Math_cos(eh) - jrt.Math_cos(eh+dh))
		} else {
			ex += ds * jrt.Math_cos(eh)
			ey += ds * jrt.Math_sin(eh)
		}
		eh += dh
		sAt = s
		hAt = h
		xr = x
		yr = y
		for t < tEnd-1e-12 {
			dt := fmin(fine, tEnd-t)
			w := 2.0 * jrt.Math_sin(2*jrt.Math_PI*(t+dt/2)/1.7+phase)
			mid := h + w*dt/2
			x += v * dt * jrt.Math_cos(mid)
			y += v * dt * jrt.Math_sin(mid)
			h += w * dt
			s += v * dt
			t += dt
		}
	}
	if sAt > 0 {
		return jrt.Math_hypot(ex-xr, ey-yr) / sAt
	}
	return 0
}

func LoopControlSim_poseLagMs(loop *LoopTimingModel, onDevice bool, deviceHz float64, rng *Rng, n int32) float64 {
	sum := 0.0
	devPeriodMs := either(onDevice && deviceHz > 0, 1000/deviceHz, 0)
	for range n {
		l := loop.Next(rng)
		sum += l.ActMs - l.SenseMs + rng.Uniform()*devPeriodMs
	}
	return sum / float64(n)
}
