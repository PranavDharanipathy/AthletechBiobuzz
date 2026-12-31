package simtest

import (
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
)

// the real FlywheelObserver over real Flywheel Autotuner logs: the hub's speed, the volts sent, the feed, exactly as on the robot
type FlywheelContactReplayTest struct{}

func NewFlywheelContactReplayTest() *FlywheelContactReplayTest { return &FlywheelContactReplayTest{} }

type FlywheelContactReplayTest_Log struct {
	T, Raw, Power, Supply, ObserverLogged, ContactsLogged []float64
	Feeding                                               []bool
}

func NewFlywheelContactReplayTest_Log() *FlywheelContactReplayTest_Log {
	return &FlywheelContactReplayTest_Log{}
}

func FlywheelContactReplayTest_read(run string) *FlywheelContactReplayTest_Log {
	dir := jrt.NewFile_String("../logs/RobotLog/" + jrt.Str(run))
	names := jrt.NewArrayList[string]()
	for line := range jrt.Files_readAllLines(jrt.NewFile_File_String(dir, "channels.tsv").ToPath(), jrt.StandardCharsets_UTF_8).All() {
		p := jrt.String_split_String(line, "\t")
		if !jrt.String_equals_String(p[0], "index") {
			names.Add(jrt.Str(p[1]) + "." + jrt.Str(p[2]))
		}
	}
	n := names.Size()
	at := []int32{jrt.List_indexOf(names, "time.t"), jrt.List_indexOf(names, "flywheel.raw_velocity"), jrt.List_indexOf(names, "flywheel.power"), jrt.List_indexOf(names, "flywheel.volts"), jrt.List_indexOf(names, "agent.feeding"), jrt.List_indexOf(names, "flywheel.observer"), jrt.List_indexOf(names, "flywheel.contacts")}
	for _, a := range at {
		jrt.Assert_assertTrue_String_boolean(jrt.Str(run)+" is missing a channel", a >= 0)
	}
	data := jrt.ByteBuffer_wrap(sim.Csv_readBytes(jrt.NewFile_File_String(dir, "frames.bin").ToPath())).Order(jrt.ByteOrder_LITTLE_ENDIAN)
	rows := data.Capacity() / (8 * n)
	l := NewFlywheelContactReplayTest_Log()
	l.T = make([]float64, rows)
	l.Raw = make([]float64, rows)
	l.Power = make([]float64, rows)
	l.Supply = make([]float64, rows)
	l.ObserverLogged = make([]float64, rows)
	l.ContactsLogged = make([]float64, rows)
	l.Feeding = make([]bool, rows)
	for r := range rows {
		base := r * n * 8
		l.T[r] = data.GetDouble(base + 8*at[0])
		l.Raw[r] = data.GetDouble(base + 8*at[1])
		l.Power[r] = data.GetDouble(base + 8*at[2])
		l.Supply[r] = data.GetDouble(base + 8*at[3])
		l.Feeding[r] = data.GetDouble(base+8*at[4]) > 0.5
		l.ObserverLogged[r] = data.GetDouble(base + 8*at[5])
		l.ContactsLogged[r] = data.GetDouble(base + 8*at[6])
	}
	return l
}

func FlywheelContactReplayTest_observer(accel, kv, ks, coast, lag float64) *robot.FlywheelObserver {
	// the observer as the robot ran it for this log: accel x max(volts - kv w - ks - load, -coast), load learned at any power
	o := robot.NewFlywheelObserver()
	o.Model.AccelPerVolt = accel
	o.Model.Kv = kv
	o.Model.Ks = ks - coast
	o.Model.F0 = coast
	o.Model.F1 = 0
	o.Model.F2 = 0
	o.Model.Softness = 0.001
	o.LoadPower = jrt.Double_NEGATIVE_INFINITY
	o.Lag = lag
	o.Gain = 0.35
	o.LoadGain = 0.0005
	o.MaxLoad = 1.5
	o.ContactDrop = 45
	o.ContactSeconds = 0.04
	o.SameBall = 0.12
	return o
}

// contacts the observer counts in each feed (blocker open until FLYWHEEL_CONTACT_AFTER_CLOSE after it shuts), as Flywheel feeds it
func FlywheelContactReplayTest_perBurst(l *FlywheelContactReplayTest_Log, o *robot.FlywheelObserver, loggedOut []int32) *jrt.List[jrt.Integer] {
	out := jrt.NewArrayList[jrt.Integer]()
	feedEnd := jrt.Double_NEGATIVE_INFINITY
	start := int32(-1)
	var logStart int32
	_ = logStart
	was := false
	for r := 0; r < len(l.T); r++ {
		if l.Feeding[r] {
			feedEnd = l.T[r]
		}
		opened := l.Feeding[r] && !was
		was = l.Feeding[r]
		if opened {
			if start >= 0 {
				out.Add(jrt.Integer_valueOf(o.Contacts - start))
			}
			start = o.Contacts
			logStart = jrt.D2I(l.ContactsLogged[r])
		}
		o.Update(l.T[r], l.Raw[r], l.T[r]-feedEnd <= robot.FlywheelConstants_FLYWHEEL_CONTACT_AFTER_CLOSE)
		o.SetDrive(l.Power[r], l.Supply[r])
	}
	if start >= 0 {
		out.Add(jrt.Integer_valueOf(o.Contacts - start))
	}
	if loggedOut != nil {
		loggedOut[0] = jrt.D2I(l.ContactsLogged[len(l.T)-1])
	}
	return out
}

func FlywheelContactReplayTest_counts(c *jrt.List[jrt.Integer]) string {
	hist := make([]int32, 8)
	for i := range c.Size() {
		k := c.Get(i).Unbox()
		hist[min(7, k)]++
	}
	return jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "%d bursts: 0:%d 1:%d 2:%d 3:%d 4:%d 5+:%d", c.Size(), hist[0], hist[1], hist[2], hist[3], hist[4], hist[5]+hist[6]+hist[7])
}

// robot's own per-burst counts from the logged contacts channel, so the replay can be checked against them
func FlywheelContactReplayTest_loggedPerBurst(l *FlywheelContactReplayTest_Log) *jrt.List[jrt.Integer] {
	out := jrt.NewArrayList[jrt.Integer]()
	start := int32(-1)
	was := false
	for r := 0; r < len(l.T); r++ {
		if l.Feeding[r] && !was {
			if start >= 0 {
				out.Add(jrt.Integer_valueOf(jrt.D2I(l.ContactsLogged[r]) - start))
			}
			start = jrt.D2I(l.ContactsLogged[r])
		}
		was = l.Feeding[r]
	}
	if start >= 0 {
		out.Add(jrt.Integer_valueOf(jrt.D2I(l.ContactsLogged[len(l.T)-1]) - start))
	}
	return out
}

// the replay is the robot: same observer, same inputs, same count per burst. Pranav watched all 4 balls of every burst go in
// while it counted 3: the wheel can't separate every ball (3-4 hub steps a ball, split over two readings; a threshold sweep
// found no setting right for both 2 and 3 wheels), which is why FEED now goes by the person's count
func (f *FlywheelContactReplayTest) ReplayMatchesTheRobotAndShowsTheUndercount() {
	l := FlywheelContactReplayTest_read("20280610-220149-FlywheelAutotuner")
	robot_ := FlywheelContactReplayTest_loggedPerBurst(l)
	c := FlywheelContactReplayTest_perBurst(l, FlywheelContactReplayTest_observer(111.648, 0.00466279, 0.609756, 1.05390, 0.08), nil)
	jrt.System_out.Println_String("3 wheels, 22:01: replay " + jrt.Str_Object(c) + ", robot " + jrt.Str_Object(robot_) + "; balls that went in: 4 each")
	jrt.Assert_assertEquals_Object_Object(robot_, c)
}

func runFlywheelContactReplayTest(t *testing.T, name string, test func(*FlywheelContactReplayTest)) {
	t.Helper()
	jrt.RunTest(t, "FlywheelContactReplayTest."+name, func(r *jrt.TestRun) {
		c := NewFlywheelContactReplayTest()
		r.Test(func() { test(c) })
	})
}

func TestFlywheelContactReplayTest_replayMatchesTheRobotAndShowsTheUndercount(t *testing.T) {
	runFlywheelContactReplayTest(t, "replayMatchesTheRobotAndShowsTheUndercount", (*FlywheelContactReplayTest).ReplayMatchesTheRobotAndShowsTheUndercount)
}
