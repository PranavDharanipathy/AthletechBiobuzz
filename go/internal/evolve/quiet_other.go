//go:build !windows

package evolve

import "os/exec"

func quiet(*exec.Cmd) {}

func freeMemory() uint64 { return 0 }
