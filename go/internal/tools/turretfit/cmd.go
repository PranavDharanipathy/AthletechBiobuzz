// Package turretfit is bb turret-fit: fits the sim CR-servo turret model to every turret log, exports match aim traces.
package turretfit

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"biobuzz/internal/cli"
)

func init() {
	cli.Register("turret-fit", "fit [iterations] / export: the sim turret model of the robot before sudoxE (68.27 ticks/deg logs only; now: bb sim-vs-log)", run)
}

func run(args []string) int {
	var err error
	if len(args) > 0 && args[0] == "export" {
		err = export()
	} else {
		if len(args) > 0 && args[0] == "fit" {
			args = args[1:]
		}
		err = fit(args)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "turret-fit:", err)
		return 1
	}
	return 0
}

func iterations(args []string) (int, error) {
	if len(args) == 0 {
		return 200, nil
	}
	return strconv.Atoi(strings.TrimSpace(args[0]))
}
