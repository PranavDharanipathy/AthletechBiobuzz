package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

type FlywheelIdentifierTest struct{}

func NewFlywheelIdentifierTest() *FlywheelIdentifierTest { return &FlywheelIdentifierTest{} }

func FlywheelIdentifierTest_model(accel, kv, ks, f0, f2, softness float64) *robot.FlywheelModel {
	m := robot.NewFlywheelModel()
	m.AccelPerVolt = accel
	m.Kv = kv
	m.Ks = ks
	m.F0 = f0
	m.F2 = f2
	m.Softness = softness
	return m
}

func FlywheelIdentifierTest_newWheelGuess() *robot.FlywheelModel {
	return FlywheelIdentifierTest_model(105, 0.0019, 0.6, 0.4, 0.5, 1)
}

func FlywheelIdentifierTest_fit(id *robot.FlywheelIdentifier, start *robot.FlywheelModel) {
	id.Begin(start)
	var loops int32
	for !id.Step(2) {
		loops++
		jrt.Assert_assertTrue_String_boolean("never finishes", loops < 400)
	}
}

func FlywheelIdentifierTest_resource(run string) *jrt.List[[]float64] {
	rows := jrt.NewArrayList[[]float64]()
	jrt.Assert_assertNotNull(FlywheelIdentifierTest_javaClass.GetResource("/flywheel/identify-" + jrt.Str(run) + ".csv"))
	func() {
		in := jrt.NewBufferedReader(jrt.NewInputStreamReader_InputStream_String(FlywheelIdentifierTest_javaClass.GetResourceAsStream("/flywheel/identify-"+jrt.Str(run)+".csv"), "UTF-8"))
		defer in.Close()
		in.ReadLine()
		var line string
		for {
			line = in.ReadLine()
			if !(line != jrt.NullString) {
				break
			}
			c := jrt.String_split_String(line, ",")
			rows.Add([]float64{jrt.Double_parseDouble(c[0]), jrt.Double_parseDouble(c[1]), jrt.Double_parseDouble(c[2]), jrt.Double_parseDouble(c[3])})
		}
	}()
	return rows
}

func FlywheelIdentifierTest_load(rows *jrt.List[[]float64]) *robot.FlywheelIdentifier {
	id := robot.NewFlywheelIdentifier()
	for i := range rows.Size() {
		row := rows.Get(i)
		id.Add(row[0], row[1], row[2], row[3])
	}
	return id
}

// real spins: accel per volt and the volts that hold 1450, which the controller uses (kv, ks and linear friction trade with each other)
// (accel from a separate Python fit of the same model, volts from that run's HOLDS)
func FlywheelIdentifierTest_real(run string, accel, hold float64) {
	rows := FlywheelIdentifierTest_resource(run)
	id := FlywheelIdentifierTest_load(rows)
	FlywheelIdentifierTest_fit(id, FlywheelIdentifierTest_newWheelGuess())
	jrt.Assert_assertTrue_String_boolean(id.Status, id.Ok())
	m := id.Model()
	jrt.Assert_assertEquals_String_double_double_double(id.Status, 1, m.AccelPerVolt/accel, 0.08)
	jrt.Assert_assertEquals_String_double_double_double(id.Status, hold, m.HoldVolts(1450, 0), 0.25)
	ahead := id.Foresee(m, 0, rows.Get(rows.Size() - 1)[0])
	jrt.System_out.Println_String("IDENTIFY " + jrt.Str(run) + ": " + jrt.Str(id.Status) + ", a second ahead " + jrt.Str_double(ahead) + ", drag wander " + jrt.Str_double(id.ForeseenLoad))
	jrt.Assert_assertTrue_String_boolean("a second ahead "+jrt.Str_double(ahead), ahead <= 25)
}

func (f *FlywheelIdentifierTest) RealRun054720() {
	FlywheelIdentifierTest_real("20280612-054720", 117, 6.54)
}

func (f *FlywheelIdentifierTest) RealRun220149() {
	FlywheelIdentifierTest_real("20280610-220149", 122, 7.34)
}

func (f *FlywheelIdentifierTest) RealRun011056() {
	FlywheelIdentifierTest_real("20280610-011056", 152, 6.7)
}

// the new shooter's two spins the tuner refused: 5 V of drag, most of it linear in speed, wandering 0.5 V
func (f *FlywheelIdentifierTest) TheDraggingWheelOfJune29() {
	FlywheelIdentifierTest_real("20280629-175318-1", 125, 8.7)
	FlywheelIdentifierTest_real("20280629-175318-2", 125, 8.7)
}

// the tuner's spin on a made-up wheel: steps with cut-offs, counts read with jitter, power landing 6 ms later
func FlywheelIdentifierTest_spin(wheel *robot.FlywheelModel, countStep int32, seed int64) *jrt.List[[]float64] {
	power := []float64{0.30, 0, 0.60, 0, 0.90, 0, 0.55, 0.40, 0.90, 0}
	until := []float64{600, 350, 1200, 700, 1800, 1300, 0, 0, 1800, 0}
	longest := []float64{2.0, 1.5, 2.0, 1.5, 3.5, 2.0, 1.6, 2.4, 1.5, 1.5}
	random := jrt.NewRandom(seed)
	rows := jrt.NewArrayList[[]float64]()
	w := 0.0
	x := random.NextDouble()
	now, volts, sent, began, lastT, lastX, speed := 0.0, 12.8, 0.0, 0.0, 0.0, 0.0, 0.0
	var stage int32
	for stage < int32(len(power)) {
		read := now + (random.NextDouble()-0.5)*0.001
		count := math.Floor(x/float64(countStep)) * float64(countStep)
		if now > 0 {
			speed = (count - lastX) / (read - lastT)
		}
		lastT = read
		lastX = count
		command := power[stage]
		ok := until[stage] > 0
		if ok {
			var v bool
			if command > 0 {
				v = speed >= until[stage]
			} else {
				v = speed <= until[stage] && now-began > 0.4
			}
			ok = v
		}
		reached := ok
		if reached || now-began >= longest[stage] {
			stage++
			began = now
			if stage >= int32(len(power)) {
				break
			}
			command = power[stage]
		}
		if speed > 1950 {
			command = 0
		}
		rows.Add([]float64{read, command, volts + random.NextGaussian()*0.02, count})
		loop := 0.025 + 0.025*random.NextDouble()
		for done := 0.0; done < loop; done += 0.001 {
			applied := either(done < 0.006, sent, command)
			volts = 12.8 - 0.08*fmax(0, wheel.Drive(w, applied, 12.8, 0))
			w = fmax(0, w+0.001*wheel.Acceleration(w, applied, volts, 0))
			x += 0.001 * w
			now += 0.001
		}
		sent = command
	}
	return rows
}

func (f *FlywheelIdentifierTest) MadeUpWheels() {
	random := jrt.NewRandom(5)
	type truth struct {
		accel, kv float64
		wheel     *robot.FlywheelModel
	}
	wheels := make([]truth, 60)
	for i := range wheels {
		accel := 60 * jrt.Math_pow(250.0/60, random.NextDouble())
		kv := 0.0018 + 0.0027*random.NextDouble()
		friction := 0.3 + 1.7*random.NextDouble()
		share := random.NextDouble()
		wheel := FlywheelIdentifierTest_model(accel, kv, random.NextDouble(), friction*share, friction*(1-share), 0.7+0.6*random.NextDouble())
		wheels[i] = truth{accel, kv, wheel}
	}
	for range atOnce(len(wheels), func(i int32) bool {
		accel, kv, wheel := wheels[i].accel, wheels[i].kv, wheels[i].wheel
		rows := FlywheelIdentifierTest_spin(wheel, 1+i%2, int64(i))
		id := FlywheelIdentifierTest_load(rows)
		FlywheelIdentifierTest_fit(id, FlywheelIdentifierTest_newWheelGuess())
		what := "wheel " + jrt.Str_int(i) + " (" + jrt.Str(wheel.Describe()) + "): " + jrt.Str(id.Status)
		jrt.Assert_assertTrue_String_boolean(what, id.Ok())
		m := id.Model()
		jrt.Assert_assertEquals_String_double_double_double(what, 1, m.AccelPerVolt/accel, 0.10)
		jrt.Assert_assertEquals_String_double_double_double(what, 1, m.Kv/kv, 0.08)
		// the tuner measures these volts directly afterwards (HOLDS), this only has to be close
		jrt.Assert_assertEquals_String_double_double_double(what, wheel.HoldVolts(1500, 0), m.HoldVolts(1500, 0), 0.2)
		ahead := id.Foresee(m, 0, rows.Get(rows.Size() - 1)[0])
		jrt.Assert_assertTrue_String_boolean(what+" a second ahead "+jrt.Str_double(ahead), ahead <= 20)
		return true
	}) {
	}
}

func (f *FlywheelIdentifierTest) StartsTwiceOffGiveTheSameWheel() {
	wheel := FlywheelIdentifierTest_model(130, 0.0026, 0.5, 0.4, 0.6, 1)
	rows := FlywheelIdentifierTest_spin(wheel, 2, 3)
	for range atOnce(4, func(i int32) bool {
		id := FlywheelIdentifierTest_load(rows)
		FlywheelIdentifierTest_fit(id, FlywheelIdentifierTest_model(float64(either[int32](i < 2, 65, 260)), either(i%2 == 0, 0.0013, 0.0052), 0.6, 0.4, 0.5, 1))
		jrt.Assert_assertTrue_String_boolean(id.Status, id.Ok())
		jrt.Assert_assertEquals_double_double_double(1, id.Model().AccelPerVolt/130, 0.06)
		jrt.Assert_assertEquals_double_double_double(1, id.Model().Kv/0.0026, 0.04)
		return true
	}) {
	}
}

func (f *FlywheelIdentifierTest) ACountJumpDoesNotMoveTheFit() {
	rows := FlywheelIdentifierTest_resource("20280612-054720")
	for i := rows.Size() / 2; i < rows.Size(); i++ {
		rows.Get(i)[3] += 40
	}
	id := FlywheelIdentifierTest_load(rows)
	FlywheelIdentifierTest_fit(id, FlywheelIdentifierTest_newWheelGuess())
	jrt.Assert_assertTrue_String_boolean(id.Status, id.Ok())
	jrt.Assert_assertEquals_double_double_double(1, id.Model().AccelPerVolt/117, 0.08)
	jrt.Assert_assertEquals_double_double_double(6.54, id.Model().HoldVolts(1450, 0), 0.25)
}

// extra drag from one moment on: found in volts, and the free run is right again with it
func (f *FlywheelIdentifierTest) LoadOverFindsExtraDrag() {
	wheel := FlywheelIdentifierTest_model(130, 0.0026, 0.9, 0.4, 0.6, 1)
	rows := FlywheelIdentifierTest_spin(wheel, 1, 7)
	id := FlywheelIdentifierTest_load(rows)
	light := FlywheelIdentifierTest_model(130, 0.0026, 0.6, 0.4, 0.6, 1)
	end := rows.Get(rows.Size() - 1)[0]
	load := id.LoadOver(light, 0, end)
	jrt.Assert_assertEquals_double_double_double(0.3, load, 0.05)
	jrt.Assert_assertTrue_boolean(id.RmsOver_FlywheelModel_double_double_double(light, 0, end, load) < 0.3*id.RmsOver_FlywheelModel_double_double(light, 0, end))
	jrt.Assert_assertEquals_double_double_double(0, id.LoadOver(wheel, 0, end), 0.05)
}

func FlywheelIdentifierTest_refused(rows *jrt.List[[]float64], says string) {
	id := FlywheelIdentifierTest_load(rows)
	FlywheelIdentifierTest_fit(id, FlywheelIdentifierTest_newWheelGuess())
	jrt.Assert_assertFalse_String_boolean(id.Status, id.Ok())
	jrt.Assert_assertTrue_String_boolean(id.Status, jrt.String_contains(id.Status, says))
	jrt.Assert_assertEquals_String_double_double_double("a refused fit must hand back the start model", 105, id.Model().AccelPerVolt, 0)
}

func (f *FlywheelIdentifierTest) JunkIsRefusedInPlainWords() {
	rows := FlywheelIdentifierTest_resource("20280612-054720")
	FlywheelIdentifierTest_refused(jrt.NewArrayList_Collection[[]float64](jrt.List_subList(rows, 0, 50)), "not enough data")
	for i := range rows.Size() {
		row := rows.Get(i)
		row[1] = 0
	}
	FlywheelIdentifierTest_refused(rows, "never got power")

	rows = FlywheelIdentifierTest_resource("20280612-054720")
	for i := range rows.Size() {
		row := rows.Get(i)
		row[3] = 0
	}
	FlywheelIdentifierTest_refused(rows, "did not rise")

	rows = FlywheelIdentifierTest_resource("20280612-054720")
	for i := range rows.Size() {
		row := rows.Get(i)
		row[3] = -row[3]
	}
	FlywheelIdentifierTest_refused(rows, "go DOWN")

	rows = FlywheelIdentifierTest_resource("20280612-054720")
	for i := range rows.Size() {
		row := rows.Get(i)
		row[3] *= 0.4
	}
	FlywheelIdentifierTest_refused(rows, "top speed")

	rows = FlywheelIdentifierTest_resource("20280612-054720")
	for i := range rows.Size() {
		row := rows.Get(i)
		row[3] += 1300 * row[0]
	}
	FlywheelIdentifierTest_refused(rows, "already spinning")

	rows = FlywheelIdentifierTest_resource("20280612-054720")
	random := jrt.NewRandom(1)
	for row := range rows.All() {
		row[3] += float64(random.NextInt(60))
	}
	FlywheelIdentifierTest_refused(rows, "does not match")
}

func (f *FlywheelIdentifierTest) NothingIsOkBeforeItFinishes() {
	id := FlywheelIdentifierTest_load(FlywheelIdentifierTest_resource("20280612-054720"))
	jrt.Assert_assertFalse_boolean(id.Step(2))
	id.Begin(FlywheelIdentifierTest_newWheelGuess())
	jrt.Assert_assertFalse_boolean(id.Step(2))
	jrt.Assert_assertFalse_boolean(id.Ok())
	id.Clear()
	jrt.Assert_assertEquals_long_long(0, int64(id.Size()))
	jrt.Assert_assertFalse_boolean(id.Ok())
}

func runFlywheelIdentifierTest(t *testing.T, name string, test func(*FlywheelIdentifierTest)) {
	t.Helper()
	jrt.RunTest(t, "FlywheelIdentifierTest."+name, func(r *jrt.TestRun) {
		c := NewFlywheelIdentifierTest()
		r.Test(func() { test(c) })
	})
}

func TestFlywheelIdentifierTest_nothingIsOkBeforeItFinishes(t *testing.T) {
	runFlywheelIdentifierTest(t, "nothingIsOkBeforeItFinishes", (*FlywheelIdentifierTest).NothingIsOkBeforeItFinishes)
}

func TestFlywheelIdentifierTest_realRun011056(t *testing.T) {
	runFlywheelIdentifierTest(t, "realRun011056", (*FlywheelIdentifierTest).RealRun011056)
}

func TestFlywheelIdentifierTest_realRun054720(t *testing.T) {
	runFlywheelIdentifierTest(t, "realRun054720", (*FlywheelIdentifierTest).RealRun054720)
}

func TestFlywheelIdentifierTest_realRun220149(t *testing.T) {
	runFlywheelIdentifierTest(t, "realRun220149", (*FlywheelIdentifierTest).RealRun220149)
}

func TestFlywheelIdentifierTest_junkIsRefusedInPlainWords(t *testing.T) {
	runFlywheelIdentifierTest(t, "junkIsRefusedInPlainWords", (*FlywheelIdentifierTest).JunkIsRefusedInPlainWords)
}

func TestFlywheelIdentifierTest_madeUpWheels(t *testing.T) {
	runFlywheelIdentifierTest(t, "madeUpWheels", (*FlywheelIdentifierTest).MadeUpWheels)
}

func TestFlywheelIdentifierTest_theDraggingWheelOfJune29(t *testing.T) {
	runFlywheelIdentifierTest(t, "theDraggingWheelOfJune29", (*FlywheelIdentifierTest).TheDraggingWheelOfJune29)
}

func TestFlywheelIdentifierTest_startsTwiceOffGiveTheSameWheel(t *testing.T) {
	runFlywheelIdentifierTest(t, "startsTwiceOffGiveTheSameWheel", (*FlywheelIdentifierTest).StartsTwiceOffGiveTheSameWheel)
}

func TestFlywheelIdentifierTest_aCountJumpDoesNotMoveTheFit(t *testing.T) {
	runFlywheelIdentifierTest(t, "aCountJumpDoesNotMoveTheFit", (*FlywheelIdentifierTest).ACountJumpDoesNotMoveTheFit)
}

func TestFlywheelIdentifierTest_loadOverFindsExtraDrag(t *testing.T) {
	runFlywheelIdentifierTest(t, "loadOverFindsExtraDrag", (*FlywheelIdentifierTest).LoadOverFindsExtraDrag)
}

var FlywheelIdentifierTest_javaClass = jrt.NewClass("org.athletech.sim.scenarios.FlywheelIdentifierTest", nil)
