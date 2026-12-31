package simcode

import (
	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
)

const (
	DriveCodeScenario_IN float64 = 39.3701
	DriveCodeScenario_H  float64 = 0.001
)

type DriveCodeScenario_Sticks = func(t float64, out []float64)

type DriveCodeScenario_Shove = func(t float64, out []float64)

type DriveCodeScenario_Trace struct {
	Rows *jrt.List[[]float64]
}

func NewDriveCodeScenario_Trace() *DriveCodeScenario_Trace {
	return &DriveCodeScenario_Trace{Rows: jrt.NewArrayList[[]float64]()}
}

func (trace *DriveCodeScenario_Trace) At(t float64) []float64 {
	for i := range trace.Rows.Size() {
		r := trace.Rows.Get(i)
		if r[0] >= t {
			return r
		}
	}
	return trace.Rows.Get(trace.Rows.Size() - 1)
}

type DriveCodeScenario_Noise struct {
	PositionIn, HeadingRad, VelocityIn, OmegaRad float64
	CommandDelay                                 float64
	JumpAt, JumpX                                float64
}

func NewDriveCodeScenario_Noise() *DriveCodeScenario_Noise {
	return &DriveCodeScenario_Noise{
		PositionIn:   0.02,
		HeadingRad:   jrt.Math_toRadians(0.1),
		VelocityIn:   0.5,
		OmegaRad:     jrt.Math_toRadians(0.5),
		CommandDelay: sim.MeasuredPlant_get("drive.commandDelay"),
		JumpAt:       jrt.Double_NaN,
	}
}

func (noise *DriveCodeScenario_Noise) Scaled(scale, delay float64) *DriveCodeScenario_Noise {
	n := NewDriveCodeScenario_Noise()
	n.PositionIn = noise.PositionIn * scale
	n.HeadingRad = noise.HeadingRad * scale
	n.VelocityIn = noise.VelocityIn * scale
	n.OmegaRad = noise.OmegaRad * scale
	n.CommandDelay = delay
	return n
}

func DriveCodeScenario_maxDisplacement(tr *DriveCodeScenario_Trace, from, to float64) float64 {
	start := tr.At(from)
	m := 0.0
	for i := range tr.Rows.Size() {
		r := tr.Rows.Get(i)
		if r[0] >= from && r[0] <= to {
			m = fmax(m, jrt.Math_hypot(r[1]-start[1], r[2]-start[2]))
		}
	}
	return m
}

func DriveCodeScenario_meanForward(tr *DriveCodeScenario_Trace, from, to float64) float64 {
	sum, n := 0.0, 0.0
	for i := range tr.Rows.Size() {
		r := tr.Rows.Get(i)
		if r[0] >= from && r[0] <= to {
			sum += r[7]
			n++
		}
	}
	return either(n > 0, sum/n, jrt.Double_NaN)
}

func DriveCodeScenario_run(p *sim.MecanumDrive_Params, battery *sim.Battery, controller *robot.DriveController, sticks DriveCodeScenario_Sticks, shove DriveCodeScenario_Shove, seconds, loopSeconds float64, noise *DriveCodeScenario_Noise, seed int64) *DriveCodeScenario_Trace {
	d := sim.NewMecanumDrive(p)
	d.Reset(0, 0, 0)
	rnd := jrt.NewRandom(seed)
	loop := sim.NewCodeLoop(loopSeconds, sim.CodeLoop_SPREAD, seed+3)
	trace := NewDriveCodeScenario_Trace()
	cmd := make([]float64, 3)
	push := make([]float64, 3)
	wheels := make([]float64, 4)
	applied := make([]float64, 4)
	t, next, last := 0.0, 0.0, 0.0
	// every command still on its way: the delay is longer than a loop
	late := jrt.NewArrayDeque[[]float64]()
	if controller != nil {
		controller.Reset()
	}
	for t < seconds {
		if t >= next {
			dt := t - last
			last = t
			next += loop.Next()
			sticks(t, cmd)
			var v float64
			if t >= noise.JumpAt {
				v = noise.JumpX
			}
			x := d.X()*DriveCodeScenario_IN + noise.PositionIn*rnd.NextGaussian() + v
			y := d.Y()*DriveCodeScenario_IN + noise.PositionIn*rnd.NextGaussian()
			h := d.Heading() + noise.HeadingRad*rnd.NextGaussian()
			vx := d.Vx()*DriveCodeScenario_IN + noise.VelocityIn*rnd.NextGaussian()
			vy := d.Vy()*DriveCodeScenario_IN + noise.VelocityIn*rnd.NextGaussian()
			w := d.Omega() + noise.OmegaRad*rnd.NextGaussian()
			if controller != nil {
				var v2 float64
				if battery.LastVolts() > 1 {
					v2 = battery.LastVolts()
				} else {
					v2 = 12.5
				}
				controller.Update(dt, cmd, x, y, h, vx, vy, w, v2)
				robot.DriveController_wheels(controller.Power[0], controller.Power[1], controller.Power[2], wheels)
			} else {
				robot.DriveController_wheels(cmd[0], cmd[1], cmd[2], wheels)
			}
			late.Add([]float64{t + noise.CommandDelay, wheels[0], wheels[1], wheels[2], wheels[3]})
			c, s := jrt.Math_cos(d.Heading()), jrt.Math_sin(d.Heading())
			trace.Rows.Add([]float64{t, d.X() * DriveCodeScenario_IN, d.Y() * DriveCodeScenario_IN, d.Heading(), d.Vx() * DriveCodeScenario_IN, d.Vy() * DriveCodeScenario_IN, d.Omega(), (c*d.Vx() + s*d.Vy()) * DriveCodeScenario_IN, (-s*d.Vx() + c*d.Vy()) * DriveCodeScenario_IN})
		}
		for !late.IsEmpty() && t >= jrt.Deque_peek(late)[0] {
			jrt.System_arraycopy(jrt.Deque_poll(late), 1, applied, 0, 4)
		}
		d.SetPowers(applied[0], applied[1], applied[2], applied[3])
		shove(t, push)
		d.Push(push[0], push[1], push[2])
		d.Step(DriveCodeScenario_H, battery, 0)
		t += DriveCodeScenario_H
	}
	return trace
}

type DriveCodeScenario_Tune struct {
	Engine             *robot.DriveAutotuneEngine
	Seconds, MaxTravel float64
}

func NewDriveCodeScenario_Tune() *DriveCodeScenario_Tune { return &DriveCodeScenario_Tune{} }

func DriveCodeScenario_autotune(p *sim.MecanumDrive_Params, battery *sim.Battery, loopSeconds float64, noise *DriveCodeScenario_Noise, seed int64, maxSeconds float64) *DriveCodeScenario_Tune {
	d := sim.NewMecanumDrive(p)
	d.Reset(0, 0, 0)
	rnd := jrt.NewRandom(seed)
	loop := sim.NewCodeLoop(loopSeconds, sim.CodeLoop_SPREAD, seed+3)
	r := NewDriveCodeScenario_Tune()
	r.Engine = robot.NewDriveAutotuneEngine()
	wheels := make([]float64, 4)
	applied := make([]float64, 4)
	t, next := 0.0, 0.0
	// every command still on its way: the delay is longer than a loop
	late := jrt.NewArrayDeque[[]float64]()
	for t < maxSeconds && !r.Engine.IsDone() && !r.Engine.IsFaulted() {
		if t >= next {
			next += loop.Next()
			var v float64
			if battery.LastVolts() > 1 {
				v = battery.LastVolts()
			} else {
				v = 12.5
			}
			r.Engine.Update(t, d.X()*DriveCodeScenario_IN+noise.PositionIn*rnd.NextGaussian(), d.Y()*DriveCodeScenario_IN+noise.PositionIn*rnd.NextGaussian(), d.Heading()+noise.HeadingRad*rnd.NextGaussian(), d.Vx()*DriveCodeScenario_IN+noise.VelocityIn*rnd.NextGaussian(), d.Vy()*DriveCodeScenario_IN+noise.VelocityIn*rnd.NextGaussian(), d.Omega()+noise.OmegaRad*rnd.NextGaussian(), v)
			u := r.Engine.GetPower()
			robot.DriveController_wheels(u[0], u[1], u[2], wheels)
			late.Add([]float64{t + noise.CommandDelay, wheels[0], wheels[1], wheels[2], wheels[3]})
		}
		for !late.IsEmpty() && t >= jrt.Deque_peek(late)[0] {
			jrt.System_arraycopy(jrt.Deque_poll(late), 1, applied, 0, 4)
		}
		d.SetPowers(applied[0], applied[1], applied[2], applied[3])
		d.Step(DriveCodeScenario_H, battery, 0)
		r.MaxTravel = fmax(r.MaxTravel, jrt.Math_hypot(d.X(), d.Y())*DriveCodeScenario_IN)
		t += DriveCodeScenario_H
	}
	r.Seconds = t
	return r
}

func DriveCodeScenario_matched(p *sim.MecanumDrive_Params, battery *sim.Battery, loopSeconds float64) *robot.DriveController {
	c := robot.NewDriveController()
	m := DriveCodeScenario_DriveModel_identify(p, battery, loopSeconds)
	for a := range 3 {
		c.KS[a] = m.KS[a]
		c.KV[a] = m.KV[a]
		c.KA[a] = m.KA[a]
		c.MaxAccel[a] = m.MaxAccel[a]
		c.MaxDecel[a] = m.MaxDecel[a]
	}
	return c
}

func DriveCodeScenario_axisSpeed(d *sim.MecanumDrive, a int32) float64 {
	c, s := jrt.Math_cos(d.Heading()), jrt.Math_sin(d.Heading())
	if a == 0 {
		return (c*d.Vx() + s*d.Vy()) * DriveCodeScenario_IN
	}
	if a == 1 {
		return (-s*d.Vx() + c*d.Vy()) * DriveCodeScenario_IN
	}
	return d.Omega()
}

type DriveCodeScenario_DriveModel struct {
	KS, KV, KA, MaxAccel, MaxDecel []float64
}

func NewDriveCodeScenario_DriveModel() *DriveCodeScenario_DriveModel {
	return &DriveCodeScenario_DriveModel{KS: make([]float64, 3), KV: make([]float64, 3), KA: make([]float64, 3), MaxAccel: make([]float64, 3), MaxDecel: make([]float64, 3)}
}

func DriveCodeScenario_DriveModel_identify(p *sim.MecanumDrive_Params, battery *sim.Battery, loopSeconds float64) *DriveCodeScenario_DriveModel {
	m := NewDriveCodeScenario_DriveModel()
	for a := range int32(3) {
		powers := []float64{0.4, 0.8}
		speeds := make([]float64, 2)
		taus := make([]float64, 2)
		for k := range 2 {
			d := sim.NewMecanumDrive(p)
			d.Reset(0, 0, 0)
			wheels := make([]float64, 4)
			u := make([]float64, 3)
			u[a] = powers[k]
			robot.DriveController_wheels(u[0], u[1], u[2], wheels)
			t, tau := 0.0, jrt.Double_NaN
			speed := jrt.NewArrayList[[]float64]()
			for t < 3 {
				d.SetPowers(wheels[0], wheels[1], wheels[2], wheels[3])
				d.Step(DriveCodeScenario_H, battery, 0)
				t += DriveCodeScenario_H
				c, s := jrt.Math_cos(d.Heading()), jrt.Math_sin(d.Heading())
				var v float64
				if a == 0 {
					v = (c*d.Vx() + s*d.Vy()) * DriveCodeScenario_IN
				} else if a == 1 {
					v = (-s*d.Vx() + c*d.Vy()) * DriveCodeScenario_IN
				} else {
					v = d.Omega()
				}
				speed.Add([]float64{t, v})
			}
			speeds[k] = speed.Get(speed.Size() - 1)[1]
			for i := range speed.Size() {
				r := speed.Get(i)
				if r[1] >= 0.632*speeds[k] {
					tau = r[0]
					break
				}
			}
			taus[k] = tau
		}
		m.KV[a] = (powers[1] - powers[0]) / (speeds[1] - speeds[0])
		m.KS[a] = fmax(0, powers[0]-m.KV[a]*speeds[0])
		m.KA[a] = 0.5 * (taus[0] + taus[1]) * m.KV[a]
		d := sim.NewMecanumDrive(p)
		d.Reset(0, 0, 0)
		wheels := make([]float64, 4)
		u := make([]float64, 3)
		t, lastV, peak, cruise, braking, brakeFrom := 0.0, 0.0, 0.0, 0.7*(1-m.KS[a])/m.KV[a], jrt.Double_NaN, 0.0
		for t < 4 {
			v := DriveCodeScenario_axisSpeed(d, a)
			if braking != braking && v >= cruise {
				braking = t
				brakeFrom = v
			}
			u[a] = float64(either[int32](braking != braking, 1, -1))
			robot.DriveController_wheels(u[0], u[1], u[2], wheels)
			d.SetPowers(wheels[0], wheels[1], wheels[2], wheels[3])
			d.Step(DriveCodeScenario_H, battery, 0)
			t += DriveCodeScenario_H
			now := DriveCodeScenario_axisSpeed(d, a)
			if braking != braking {
				peak = fmax(peak, (now-lastV)/DriveCodeScenario_H)
			}
			lastV = now
			if !(braking != braking) && now <= 0 {
				m.MaxDecel[a] = brakeFrom / (t - braking)
				break
			}
		}
		m.MaxAccel[a] = peak
	}
	return m
}
