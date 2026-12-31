package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
)

// the worn belts of 2028-06-29 and a wheel that turns freely, as new belts should
var wheelsToTry = []struct {
	name string
	free bool
}{{"draggy", false}, {"free", true}}

func (f *sentFlywheel) model(free bool) *robot.FlywheelModel {
	m := robot.FlywheelModel_fromConstants()
	if free {
		m.F0, m.F1, m.F2 = 0.3, 0.4, 0.2
	}
	return m
}

// 20280629-185540 t 253.65: one loop hung 131 ms after its bulk read. That read is too old to be dated, so the counts looked 0.1 s newer than
// they were. With shooter2's cable off the dead encoder then insisted on speed 0, and it was full power to the 2400 cut
func TestFixedBugTest_oneHungLoopWithADeadEncoderRunsAway(t *testing.T) {
	for _, wheel := range wheelsToTry {
		for dead := 0; dead <= 2; dead++ {
			name := wheel.name + either(dead == 0, "Both", either(dead == 1, "First", "Second")+"Dead")
			t.Run(name, func(t *testing.T) {
				promiseThen(t, "FixedBugTest.oneHungLoop"+name, func() {
					for seed := range 20 {
						withFlywheel(func(f *sentFlywheel) {
							model := f.model(wheel.free)
							f.SetModel(model)
							f.Hub = "hub"
							f.first.silent, f.second.silent = dead == 1, dead == 2
							speed, position := 0.0, 0.0
							run := func(seconds float64) {
								for range int(math.Round(seconds / 0.001)) {
									f.now += 0.001
									speed = math.Max(0, speed+0.001*model.Acceleration(speed, f.GetPower(), 12.5, 0))
									position += 0.001 * speed
								}
							}
							f.SetVelocity(1477, true)
							hang, worst, off := 5+0.0071*float64(seed), 0.0, 0.0
							for hung := false; f.now < 9; {
								run(0.022)
								for _, m := range []*sentMotor{f.first, f.second} {
									if !m.silent {
										m.position = position * robot.FlywheelConstants_FLYWHEEL_MOTOR_TO_WHEEL
									}
									m.speed = speed * robot.FlywheelConstants_FLYWHEEL_MOTOR_TO_WHEEL
								}
								robot.CountStamps_put("hub", f.now)
								if !hung && f.now > hang {
									hung = true
									run(0.12)
								}
								f.clock.Set(f.now)
								f.Update()
								if f.now > hang {
									worst = math.Max(worst, speed)
									off = math.Max(off, math.Abs(f.GetObserverVelocity()-speed))
								}
							}
							must(worst < 1550, "seed %d: the wheel went to %.0f of 1477, the code was off by up to %.0f", seed, worst, off)
							must(math.Abs(speed-1477) < 15 && math.Abs(f.GetObserverVelocity()-speed) < 15, "seed %d, 4 s later: wheel %.0f, the code says %.0f", seed, speed, f.GetObserverVelocity())
						})
					}
				}, robot.CountStamps_clear)
			})
		}
	}
}
