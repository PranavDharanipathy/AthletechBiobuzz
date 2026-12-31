package tuningpull

import (
	"fmt"
	"strings"
	"testing"
)

// Shot Cam's table: 27 points, saved by the shot tuner's CAMERA page
func TestShotCamTableGoesInWhole(t *testing.T) {
	var d, v, dj, vj []string
	for k := range 27 {
		x := 33 + 1.5*float64(k)
		s := fmt.Sprintf("%.1f", 1430+0.55*(x-50)*(x-50))
		d, v = append(d, fmt.Sprintf("%.1f", x)), append(v, s)
		dj, vj = append(dj, fmt.Sprintf("%.1f", x)), append(vj, s)
	}
	b := newBench(t)
	b.flywheel("99990101-100000", shots(strings.Join(d, ","), strings.Join(v, ","))+"failure=\nangle=59.12\nexit_gain=0.5012\nshots=45.0:1460:0:4:0:0:0\nverify_in=11\nverify_balls=12\nwheel_run=x\nsource=shotcam\n")
	b.analyze(`FLYWHEEL_SHOT_TUNE = "99990101-100000"`)
	if got, want := b.read("ShooterConstants.java"), replace(table, "33.0, 36.0", strings.Join(dj, ", "), "1490.0, 1467.0", strings.Join(vj, ", ")); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
