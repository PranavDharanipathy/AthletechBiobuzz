package simcode

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"biobuzz/gen/robot"
	"biobuzz/internal/tools/tuningpull"
	"biobuzz/jrt"
)

// TuningAnalyzer_main runs the build's analyzer (bb tuning analyze) on these paths, from the constants the robot code has right now.
// args: SESSIONS CONSTANTS REPORT TURRET DRIVE ACCEPTED FLYWHEEL SHOOTER, the repo's own for the ones left out
func TuningAnalyzer_main(args []string) {
	p := tuningpull.DefaultPaths()
	for i, path := range []*string{&p.Sessions, &p.Constants, &p.Report, &p.Turret, &p.Drive, &p.Accepted, &p.Flywheel, &p.Shooter} {
		if i < len(args) {
			*path = args[i]
		}
	}
	lines, err := tuningpull.AnalyzeFrom(p, constantsNow())
	for _, line := range lines {
		jrt.System_out.Println_String(line)
	}
	if err != nil {
		panic(jrt.NewIllegalStateException_String(err.Error()))
	}
}

// TunedConstants as Java, with today's values of the translated class
func constantsNow() string {
	var b strings.Builder
	for name, v := range robot.Vars {
		key, ok := strings.CutPrefix(name, "TunedConstants.")
		if !ok {
			continue
		}
		switch x := v.Get().(type) {
		case string:
			fmt.Fprintf(&b, "public static String %s = %q;\n", key, x)
		case float64:
			text := strconv.FormatFloat(x, 'g', -1, 64)
			if math.IsNaN(x) {
				text = "Double.NaN"
			}
			fmt.Fprintf(&b, "public static double %s = %s;\n", key, text)
		}
	}
	return b.String()
}

// the newest finished run in there, nil if there is none
func TuningAnalyzer_latestAutotune_File(dir *jrt.File) *jrt.File {
	name := tuningpull.NewestFinished(dir.GetAbsolutePath())
	if name == "" {
		return nil
	}
	return jrt.NewFile_File_String(dir, name)
}

func TuningAnalyzer_readKeyValues(file *jrt.File) *jrt.Map[string, string] {
	out := jrt.NewLinkedHashMap[string, string]()
	err := tuningpull.EachKeyValue(file.GetAbsolutePath(), func(key, value string) { out.Put(key, value) })
	if err != nil {
		panic(jrt.NewIllegalStateException_String(err.Error()))
	}
	return out
}
