package simtest

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
)

// HardwareMonitor's own current samples of a run through the check
func intakePowerLine(session string) (line string, samples int) {
	c := robot.NewIntakePowerCheck()
	var amps, at [2]float64
	at[0], at[1] = -1, -1
	text := string(sim.Csv_readBytes(jrt.NewFile_String("../logs/HardwareMonitor/sessions/" + session + "/motors.csv").ToPath()))
	for _, row := range strings.Split(text, "\n") {
		f := strings.Split(strings.TrimSpace(row), ",")
		if len(f) < 4 || f[1] != "leftintake" && f[1] != "rightintake" {
			continue
		}
		now, _ := strconv.ParseFloat(f[0], 64)
		power, _ := strconv.ParseFloat(f[2], 64)
		if a, err := strconv.ParseFloat(f[3], 64); err == nil {
			k := either(f[1] == "leftintake", 0, 1)
			amps[k], at[k] = a, now
			samples++
		}
		//not from its one good sample on: it has to stay said while it's true
		c.Update(now, power, amps[0], at[0], amps[1], at[1])
		if c.Line() != "" && line == "" {
			line = c.Line()
		}
	}
	return line, samples
}

// 20280629-185540: the left intake motor drew 0.02 A and the right one 5 A for the whole run. In every match day run before both worked
func TestIntakePowerCheckTest_theLogsSayWhichMotorHasNoPower(t *testing.T) {
	promise(t, "IntakePowerCheckTest.theLogsSayWhichMotorHasNoPower", func() {
		sessions, err := filepath.Glob("../logs/HardwareMonitor/sessions/2028061*")
		if err != nil {
			panic(err)
		}
		if _, err := os.Stat("../logs/HardwareMonitor/sessions/20280629-185539_Flywheel-Shot-Tuner"); err != nil {
			jrt.Assume_assumeTrue_boolean(false)
		}
		line, _ := intakePowerLine("20280629-185539_Flywheel-Shot-Tuner")
		must(strings.HasPrefix(line, "LEFT"), "the run with the left motor dead says %q", line)
		judged := 0
		for _, said := range atOnce(len(sessions), func(i int32) string {
			line, n := intakePowerLine(filepath.Base(sessions[i]))
			return strconv.Itoa(n) + " " + line
		}) {
			n, line, _ := strings.Cut(said, " ")
			must(line == "", "a run with both motors working says %q", line)
			if n != "0" {
				judged++
			}
		}
		must(judged > 50, "only %d runs of June have intake currents", judged)
	})
}

func TestIntakePowerCheckTest_itNeedsMoreThanAMoment(t *testing.T) {
	promise(t, "IntakePowerCheckTest.itNeedsMoreThanAMoment", func() {
		play := func(seconds, power, left, right float64) string {
			c := robot.NewIntakePowerCheck()
			for now := 0.0; now < seconds; now += 0.03 {
				at := 0.2 * math.Floor(now/0.2)
				c.Update(now, power, left, at, right, at)
			}
			return c.Line()
		}
		must(play(2, 1, 0, 5) == "", "2 s decide it")
		must(strings.HasPrefix(play(10, 1, 0, 5), "LEFT"), "left: %q", play(10, 1, 0, 5))
		must(strings.HasPrefix(play(10, -1, 5, 0.02), "RIGHT"), "right, in reverse: %q", play(10, -1, 5, 0.02))
		must(play(60, 1, 0.5, 5) == "" && play(60, 1, 0, 0.6) == "" && play(60, 0.3, 0, 5) == "", "one loaded less, both nearly free or hardly pushed isn't a cable")
		must(play(60, 1, math.NaN(), 5) == "", "no reading isn't no current")
	})
}
