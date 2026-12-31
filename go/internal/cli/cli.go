package cli

import (
	"fmt"
	"os"
	"sort"
)

type command struct {
	help string
	run  func(args []string) int
}

var commands = map[string]command{}

func Register(name, help string, run func(args []string) int) {
	if _, dup := commands[name]; dup {
		panic("two commands named " + name)
	}
	commands[name] = command{help, run}
}

func Has(name string) bool {
	_, ok := commands[name]
	return ok
}

func Main() {
	if len(os.Args) < 2 || os.Args[1] == "help" || os.Args[1] == "-h" || os.Args[1] == "--help" {
		names := make([]string, 0, len(commands))
		for n := range commands {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			fmt.Printf("  bb %-18s %s\n", n, commands[n].help)
		}
		return
	}
	c, ok := commands[os.Args[1]]
	if !ok {
		fmt.Fprintf(os.Stderr, "no command %q (bb help)\n", os.Args[1])
		os.Exit(2)
	}
	os.Exit(c.run(os.Args[2:]))
}
