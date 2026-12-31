package simtest

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"biobuzz/jrt"
)

var studyDrift = 0.0

// TUNING_STUDY=<sessions> ./bb test TuningStudy -timeout 30m: many whole sessions, what kind of tables come out. STUDY_FROM = first seed,
// STUDY_MISTAKE = what the person does (tuningMistakes), STUDY_DRIFT = in per 1000 in driven, STUDY_SAY=1 = the log of each bad one
func TestTuningStudy_howManyTablesAreWrong(t *testing.T) {
	jrt.RunTest(t, "TuningStudy.howManyTablesAreWrong", func(r *jrt.TestRun) {
		r.Test(func() {
			n, _ := strconv.Atoi(os.Getenv("TUNING_STUDY"))
			jrt.Assume_assumeTrue_String_boolean("set TUNING_STUDY=240", n > 0)
			from := 20001
			if s, err := strconv.Atoi(os.Getenv("STUDY_FROM")); err == nil {
				from = s
			}
			studyDrift, _ = strconv.ParseFloat(os.Getenv("STUDY_DRIFT"), 64)
			class := map[string]int{}
			bursts, tries, seconds, in, out := 0, 0, 0.0, 0, 0
			for _, e := range playTuning(t, from, n, func(int) string { return os.Getenv("STUDY_MISTAKE") }) {
				class[e.class]++
				bursts += e.play.bursts
				tries += e.play.shotTries
				seconds += e.play.secondsShot
				in, out = in+e.ours.in, out+e.ours.out
				if os.Getenv("STUDY_SAY") != "" && (strings.Contains(strings.ToLower(e.class), "bad") || e.class == noTable || e.play.stuck != "") {
					fmt.Printf("#%d %s: %s, off %.2f, %.2f of the best at %.0f in\n%s\n", e.play.seed, e.class, e.play.stuck, e.play.off, e.worst, e.where, strings.Join(e.play.log, "\n"))
				}
			}
			k := float64(n)
			fmt.Printf("STUDY %q drift %.1f: %v | bursts %.1f tries %.2f min %.1f match in %.1f%%\n", os.Getenv("STUDY_MISTAKE"), studyDrift, class, float64(bursts)/k, float64(tries)/k, seconds/k/60, 100*float64(in)/float64(out))
		})
	})
}
