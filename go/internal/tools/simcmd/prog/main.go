package main

import (
	"fmt"
	"os"
	"slices"

	"biobuzz/sim/simcode"
)

func main() {
	args := os.Args[1:]
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || slices.Contains(args, "--help") {
		fmt.Print(simcode.Main_HELP)
		fmt.Print("\nPaths start in the Sim folder. bb profile ... = bb sim profile ..., bb sim esd = bb sim sim esd.\n")
		return
	}
	simcode.Main_main(args)
}
