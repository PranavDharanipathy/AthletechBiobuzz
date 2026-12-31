package proc

import "os/exec"

// like exec.Command, never with a window
func Command(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	Hide(c)
	return c
}
